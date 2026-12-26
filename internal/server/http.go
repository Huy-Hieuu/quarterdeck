package server

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/plan"
	"github.com/Huy-Hieuu/quarterdeck/internal/say"
	"github.com/Huy-Hieuu/quarterdeck/internal/source"
)

// NewToken makes the secret of one run.
func NewToken() string {
	var b [24]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// DemoSwitch is a feed that can play situations.
type DemoSwitch interface{ Play(event string) bool }

// Handler serves the local pages and API.
func (h *Hub) Handler(web fs.FS) (http.Handler, error) {
	pages, err := template.ParseFS(web, "*.html")
	if err != nil {
		return nil, err
	}
	static, err := fs.Sub(web, "static")
	if err != nil {
		return nil, err
	}
	view := map[string]string{"Token": h.token, "Lang": h.cfg.Lang, "TrustedLinkHosts": strings.Join(h.cfg.TrustedLinkHosts, " ")}
	page := func(name string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			pages.ExecuteTemplate(w, name, view)
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", page("deck.html"))
	mux.HandleFunc("GET /strip", page("strip.html"))
	mux.HandleFunc("GET /static/words.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Write(say.In(h.cfg.Lang).Script())
	})
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static)))
	mux.HandleFunc("GET /api/snapshot", func(w http.ResponseWriter, r *http.Request) {
		h.mu.Lock()
		b := h.body
		h.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Write(b)
	})
	mux.HandleFunc("GET /api/events", h.events)
	mux.HandleFunc("GET /api/health", health)

	type body struct {
		ID, Text, Key, Event, Rev, Raw, Kind string
		Until                                int64
		Account, Preset                      string
		Folders, Tasks                       []string
	}
	post := func(path string, f func(http.ResponseWriter, *http.Request, body)) {
		mux.HandleFunc("POST "+path, func(w http.ResponseWriter, r *http.Request) {
			if !h.trusted(r) {
				http.Error(w, "refused", http.StatusForbidden)
				return
			}
			var b body
			if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") ||
				json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&b) != nil {
				http.Error(w, "bad request", http.StatusBadRequest)
				return
			}
			if h.ending() {
				http.Error(w, errClosed.Error(), http.StatusServiceUnavailable)
				return
			}
			b.Text, b.Raw = strings.TrimSpace(b.Text), strings.TrimSpace(b.Raw)
			f(w, r, b)
		})
	}
	reply := func(w http.ResponseWriter, ok bool) {
		if !ok {
			http.Error(w, "not possible now", http.StatusConflict)
			return
		}
		h.Publish()
		w.WriteHeader(http.StatusNoContent)
	}
	post("/api/answer", func(w http.ResponseWriter, r *http.Request, b body) {
		switch b.Kind { // the words of the two ways out are ours, not of the page
		case "":
		case model.Skip, model.Rewrite:
			b.Text = say.In(h.cfg.Lang).T(b.Kind + "Reply")
		default:
			b.Text = ""
		}
		if !goodText(b.Text) {
			reply(w, false)
			return
		}
		err := h.answer(b.ID, b.Rev, b.Text, b.Kind)
		if errors.Is(err, errStaleDecision) {
			h.Changed()
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusConflict)
			w.Write([]byte("{\"err\":\"stale\",\"message\":\"This decision changed. Review it and choose again.\"}\n"))
			return
		}
		reply(w, err == nil)
	})
	post("/api/undo", func(w http.ResponseWriter, r *http.Request, b body) { reply(w, h.undo(b.ID)) })
	post("/api/mark", func(w http.ResponseWriter, r *http.Request, b body) {
		if b.Key == "" || len(b.Key) > 200 {
			reply(w, false)
			return
		}
		h.mark(b.Key, b.Until)
		reply(w, true)
	})
	post("/api/active", func(w http.ResponseWriter, r *http.Request, b body) {
		h.active()
		reply(w, true)
	})
	post("/api/reload", func(w http.ResponseWriter, r *http.Request, b body) {
		h.reload()
		reply(w, true)
	})
	post("/api/ask", func(w http.ResponseWriter, r *http.Request, b body) { h.question(w, b.ID, b.Text) })
	post("/api/forward", func(w http.ResponseWriter, r *http.Request, b body) { reply(w, h.forwardAgain(b.ID, b.Key)) })
	post("/api/seen", func(w http.ResponseWriter, r *http.Request, b body) { reply(w, h.seen(b.ID)) })
	post("/api/dates", func(w http.ResponseWriter, r *http.Request, b body) { h.postDate(w, b.Event, b.ID, b.Raw, b.Until) })
	post("/api/switch", func(w http.ResponseWriter, r *http.Request, b body) { h.move(w, b.Event, b.Folders, b.Account, b.Kind) })
	post("/api/find", func(w http.ResponseWriter, r *http.Request, b body) { h.lookFor(w, b.Text[:min(len(b.Text), 200)]) })
	post("/api/preset", func(w http.ResponseWriter, r *http.Request, b body) { h.preset(w, b.ID, b.Preset) })
	// A refusal says why, in the words of the person.
	told := func(w http.ResponseWriter, err error) {
		if err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusConflict)
			json.NewEncoder(w).Encode(map[string]string{"err": h.refusal(err)})
			return
		}
		reply(w, true)
	}
	post("/api/looked", func(w http.ResponseWriter, r *http.Request, b body) {
		if h.looked(b.ID, b.Until) {
			h.Publish()
		}
		w.WriteHeader(http.StatusNoContent) // what was seen before is seen
	})
	post("/api/pin", func(w http.ResponseWriter, r *http.Request, b body) {
		if b.Event == "drop" {
			told(w, h.unpin(b.Key))
			return
		}
		told(w, h.pin(b.ID, b.Key, b.Text))
	})
	post("/api/tick", func(w http.ResponseWriter, r *http.Request, b body) { told(w, h.tick(b.ID, b.Key, b.Event == "drop")) })
	post("/api/clear", func(w http.ResponseWriter, r *http.Request, b body) { h.clearTasks(w, b.Tasks) })
	post("/api/login", func(w http.ResponseWriter, r *http.Request, b body) { h.signIn(w, b.Event, b.ID) })
	if d, ok := h.feed.(DemoSwitch); ok {
		post("/api/demo", func(w http.ResponseWriter, r *http.Request, b body) {
			h.mu.Lock()
			for id := range h.pending {
				h.stop(id)
			}
			clear(h.state.Answers)
			clear(h.state.Threads)
			clear(h.state.Marks)
			clear(h.state.Seen)
			clear(h.state.Ticks)
			h.state.Pins = nil
			h.dates = plan.Book{}
			h.state.Away = nil
			h.mu.Unlock()
			reply(w, d.Play(b.Event))
		})
	}
	return guard(mux, strconv.Itoa(h.cfg.Port)), nil
}

func goodText(s string) bool {
	return s != "" && utf8.ValidString(s) && utf8.RuneCountInString(s) <= 2000
}

// guard checks the host name of every request, reads included: a page on the
// internet must not reach the fleet through a name that points at 127.0.0.1.
func guard(next http.Handler, port string) http.Handler {
	local, loopback := "localhost:"+port, "127.0.0.1:"+port
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := strings.ToLower(r.Host)
		if host != local && host != loopback {
			http.Error(w, "unknown host", http.StatusMisdirectedRequest)
			return
		}
		if s := r.Header.Get("Sec-Fetch-Site"); s != "" && s != "same-origin" && s != "none" && strings.HasPrefix(r.URL.Path, "/api/") {
			http.Error(w, "refused", http.StatusForbidden)
			return
		}
		hd := w.Header()
		hd.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; connect-src 'self'; img-src 'self' data:; form-action 'none'; base-uri 'none'; frame-ancestors 'none'")
		hd.Set("X-Content-Type-Options", "nosniff")
		hd.Set("Referrer-Policy", "no-referrer")
		hd.Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

// trusted checks a request that changes something: it must come from our own
// page (origin) and carry the token of this run.
func (h *Hub) trusted(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o != "http://"+r.Host {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Quarterdeck-Token")), []byte(h.token)) == 1
}

// streamWait is how long one event may take. A page that stops reading for
// longer loses its stream and connects again.
var streamWait = 5 * time.Second

func (h *Hub) events(w http.ResponseWriter, r *http.Request) {
	c := h.listen()
	if c == nil {
		http.Error(w, "too many open event streams", http.StatusServiceUnavailable)
		return
	}
	defer h.leave(c)
	rc := http.NewResponseController(w)
	w.Header().Set("Content-Type", "text/event-stream")
	beat := time.NewTicker(25 * time.Second)
	defer beat.Stop()
	write := func(parts ...[]byte) bool {
		if rc.SetWriteDeadline(time.Now().Add(streamWait)) != nil {
			return false
		}
		for _, p := range parts {
			if _, err := w.Write(p); err != nil {
				return false
			}
		}
		return rc.Flush() == nil && rc.SetWriteDeadline(time.Time{}) == nil
	}
	for {
		select {
		case <-r.Context().Done():
			return
		case <-h.ctx.Done():
			return
		case b := <-c:
			if !write([]byte("data: "), b, []byte("\n\n")) {
				return
			}
		case <-beat.C:
			if !write([]byte(": here\n\n")) {
				return
			}
		}
	}
}

// question takes a message about a decision. Whatever it says, the decision
// stays open. The answer comes with a later snapshot.
func (h *Hub) question(w http.ResponseWriter, id, q string) {
	if !goodText(q) {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	a, t, ok := h.message(id, q)
	if !ok {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if t.Err != "busy" {
		h.Publish()
	}
	if t.Wait {
		go h.help(a, t)
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(t)
}

// help runs the ask command on a message, one at a time.
func (h *Hub) help(a model.Ask, t model.Turn) {
	h.asking.Lock()
	got, err := h.ask.Ask(h.ctx, a, t.Q, h.cfg.Lang)
	h.asking.Unlock()
	if err != nil {
		log.Print("ask: ", err)
	}
	t.A, t.Src, t.Wait = got.A, got.Src, false
	switch {
	case errors.Is(err, source.ErrTimeout):
		t.Err = "timeout"
	case err != nil || t.A == "" && !got.Unknown:
		t.Err = "failed"
	}
	t.Unknown = got.Unknown
	h.answered(a.ID, t)
	h.Publish()
}

// health reports the processor time used so far, by the server and by the
// commands it started.
func health(w http.ResponseWriter, _ *http.Request) {
	use := func(who int) float64 {
		var u syscall.Rusage
		if syscall.Getrusage(who, &u) != nil {
			return 0
		}
		return float64(u.Utime.Sec+u.Stime.Sec) + float64(u.Utime.Usec+u.Stime.Usec)/1e6
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]float64{"cpu_seconds": use(syscall.RUSAGE_SELF), "commands_cpu_seconds": use(syscall.RUSAGE_CHILDREN)})
}
