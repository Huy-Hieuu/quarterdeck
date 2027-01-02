package server

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/config"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/say"
	"github.com/Huy-Hieuu/quarterdeck/internal/state"
)

const evil = `</script><img src=x onerror=alert(1)>`

type feed struct {
	mu      sync.Mutex
	rev     string
	bad     bool
	edit    func(a, b *model.Ask)
	matters []model.Matter
}

func (f *feed) Start(context.Context, func()) {}
func (f *feed) Snapshot(now time.Time) *model.Snapshot {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.bad {
		panic("bad record")
	}
	a, b := model.Ask{ID: "a", Question: evil, Rev: f.rev, Since: now.Unix()}, model.Ask{ID: "b", Question: "B?", Rev: "1", Since: now.Unix()}
	if f.rev != "1" {
		a.Question += f.rev
	}
	if f.edit != nil {
		f.edit(&a, &b)
	}
	return &model.Snapshot{Now: now.Unix(), Asks: []model.Ask{a, b}, Matters: slices.Clone(f.matters)}
}

func (f *feed) follow(list ...model.Matter) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.matters = list
}

func (f *feed) set(edit func(a, b *model.Ask)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.edit = edit
}

func (f *feed) change(rev string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rev = rev
}

type asker func(a model.Ask, q string) (model.Turn, error)

func (f asker) Ask(_ context.Context, a model.Ask, q, _ string) (model.Turn, error) { return f(a, q) }

type sender struct {
	mu   sync.Mutex
	got  []string
	fail bool
}

func (s *sender) Deliver(_ context.Context, a model.Ask, x model.Answer) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.got = append(s.got, strings.TrimSuffix(a.ID+"="+x.Text+" "+x.Kind, " "))
	if s.fail {
		return errors.New("no")
	}
	return nil
}

type site struct {
	*testing.T
	hub  *Hub
	h    http.Handler
	feed *feed
}

func open(t *testing.T, ask Asker, send Deliverer, file state.File) *site {
	t.Helper()
	return openFleet(t, config.Default(), Fleet{Ask: ask, Send: send, File: file})
}

func openFleet(t *testing.T, cfg *config.Config, fleet Fleet) *site {
	t.Helper()
	f := &feed{rev: "1"}
	fleet.Feed = f
	hub, err := NewHub(cfg, fleet, "secret")
	if err != nil {
		t.Fatal(err)
	}
	page := &fstest.MapFile{Data: []byte(`<meta name="token" content="{{.Token}}">`)}
	h, err := hub.Handler(fstest.MapFS{"deck.html": page, "strip.html": page, "static/a.js": {Data: []byte("1")}})
	if err != nil {
		t.Fatal(err)
	}
	hub.Publish()
	return &site{t, hub, h, f}
}

func (s *site) post(path, body string, change ...func(*http.Request)) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "http://127.0.0.1:4180"+path, strings.NewReader(body))
	r.Header.Set("Origin", "http://127.0.0.1:4180")
	r.Header.Set("X-Quarterdeck-Token", "secret")
	r.Header.Set("Content-Type", "application/json")
	for _, f := range change {
		f(r)
	}
	w := httptest.NewRecorder()
	s.h.ServeHTTP(w, r)
	return w
}

func (s *site) snap() model.Snapshot {
	r := httptest.NewRequest("GET", "http://127.0.0.1:4180/api/snapshot", nil)
	w := httptest.NewRecorder()
	s.h.ServeHTTP(w, r)
	var v model.Snapshot
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		s.Fatal(err)
	}
	return v
}

func (s *site) answer(id string) *model.Answer {
	for _, a := range s.snap().Asks {
		if a.ID == id {
			return a.Answer
		}
	}
	return nil
}

func TestChangesNeedHostOriginAndToken(t *testing.T) {
	s := open(t, nil, nil, state.File{})
	set := func(k, v string) func(*http.Request) { return func(r *http.Request) { r.Header.Set(k, v) } }
	host := func(h string) func(*http.Request) { return func(r *http.Request) { r.Host = h } }
	for name, c := range map[string]struct {
		change func(*http.Request)
		code   int
	}{
		"other host":            {host("evil.example:4180"), 421},
		"other port":            {host("127.0.0.1:9999"), 421},
		"other host and origin": {func(r *http.Request) { r.Host = "evil.example"; r.Header.Set("Origin", "http://evil.example") }, 421},
		"tls in front":          {set("Origin", "https://127.0.0.1:4180"), 403},
		"other origin":          {set("Origin", "http://evil.example"), 403},
		"null origin":           {set("Origin", "null"), 403},
		"no origin":             {func(r *http.Request) { r.Header.Del("Origin") }, 403},
		"wrong token":           {set("X-Quarterdeck-Token", "guess"), 403},
		"no token":              {func(r *http.Request) { r.Header.Del("X-Quarterdeck-Token") }, 403},
		"cross site":            {set("Sec-Fetch-Site", "cross-site"), 403},
		"form post":             {set("Content-Type", "text/plain"), 400},
	} {
		for _, p := range []string{"/api/answer", "/api/undo", "/api/mark", "/api/active", "/api/ask"} {
			if w := s.post(p, `{"id":"a","text":"yes","key":"k","until":-1}`, c.change); w.Code != c.code {
				t.Errorf("%s %s: %d, want %d", name, p, w.Code, c.code)
			}
		}
	}
	if s.answer("a") != nil || len(s.snap().Marks) != 0 {
		t.Error("a refused request changed the state")
	}
	if w := s.post("/api/answer", `{"id":"a","rev":"1","text":"yes"}`); w.Code != 204 || s.answer("a").Text != "yes" {
		t.Errorf("the page itself is refused: %d", w.Code)
	}
}

func TestReadsNeedTheHost(t *testing.T) {
	s := open(t, nil, nil, state.File{})
	for _, p := range []string{"/", "/strip", "/api/snapshot", "/api/events", "/static/a.js"} {
		r := httptest.NewRequest("GET", "http://rebound.example:4180"+p, nil)
		w := httptest.NewRecorder()
		s.h.ServeHTTP(w, r)
		if w.Code != 421 || strings.Contains(w.Body.String(), "secret") {
			t.Errorf("%s: %d", p, w.Code)
		}
	}
	r := httptest.NewRequest("GET", "http://127.0.0.1:4180/", nil)
	w := httptest.NewRecorder()
	s.h.ServeHTTP(w, r)
	if !strings.Contains(w.Body.String(), "secret") || !strings.Contains(w.Header().Get("Content-Security-Policy"), "script-src 'self';") {
		t.Errorf("page: %q, %v", w.Body, w.Header())
	}
	r = httptest.NewRequest("POST", "http://127.0.0.1:4180/api/demo", strings.NewReader("{}"))
	w = httptest.NewRecorder()
	s.h.ServeHTTP(w, r)
	if w.Code == 204 {
		t.Error("the demo switch exists outside the demo")
	}
}

func TestSnapshotEscapesRecordText(t *testing.T) {
	s := open(t, nil, nil, state.File{})
	if b := string(s.hub.body); strings.Contains(b, "<img") || strings.Contains(b, "</script>") {
		t.Fatalf("raw markup in %s", b)
	}
	if got := s.snap().Asks[0].Question; got != evil {
		t.Fatalf("text changed: %q", got)
	}
}

func TestEmptyListsAreNeverNull(t *testing.T) {
	b, err := json.Marshal(&model.Snapshot{Agents: []model.Agent{{Name: "a"}}})
	if err != nil || strings.Contains(string(b), "null") {
		t.Fatalf("a page would stop on this: %s %v", b, err)
	}
}

func TestAnswerSurvivesARestartAndANewRecordDropsIt(t *testing.T) {
	file := state.File{Dir: t.TempDir()}
	s := open(t, nil, nil, file)
	s.post("/api/answer", `{"id":"a","rev":"1","text":"yes"}`)
	s.post("/api/mark", `{"key":"k","until":-1}`)
	s = open(t, nil, nil, file)
	if x := s.answer("a"); x == nil || x.State != "copied" || len(s.snap().Marks) != 1 {
		t.Fatalf("lost after a restart: %+v", x)
	}
	s.feed.change("2")
	s.hub.Publish()
	if x := s.answer("a"); x != nil {
		t.Fatalf("an old answer stands on a new question: %+v", x)
	}
	if w := s.post("/api/answer", `{"id":"none","rev":"1","text":"yes"}`); w.Code != 409 {
		t.Errorf("unknown decision: %d", w.Code)
	}
	if w := s.post("/api/answer", `{"id":"a","rev":"2","text":"  "}`); w.Code != 409 {
		t.Errorf("empty answer: %d", w.Code)
	}
}

func wait(t *testing.T, what string, f func() bool) {
	t.Helper()
	for range 200 {
		if f() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("never happened: " + what)
}

func TestDeliverAfterUndoTime(t *testing.T) {
	out := &sender{}
	s := open(t, nil, out, state.File{})
	s.hub.cfg.Deliver.Undo = 0
	s.post("/api/answer", `{"id":"a","rev":"1","text":"yes"}`)
	wait(t, "sent", func() bool { s.hub.Publish(); return s.answer("a").State == "sent" })
	if len(out.got) != 1 || out.got[0] != "a=yes" {
		t.Fatalf("%v", out.got)
	}
	if w := s.post("/api/undo", `{"id":"a"}`); w.Code != 409 {
		t.Errorf("undo after sending: %d", w.Code)
	}
	if w := s.post("/api/answer", `{"id":"a","rev":"1","text":"no"}`); w.Code != 409 {
		t.Errorf("a second reply after sending: %d", w.Code)
	}

	s.hub.cfg.Deliver.Undo = 60
	s.post("/api/answer", `{"id":"b","rev":"1","text":"yes"}`)
	if s.answer("b").State != "pending" {
		t.Fatal("not pending")
	}
	if w := s.post("/api/undo", `{"id":"b"}`); w.Code != 204 || s.answer("b") != nil || len(s.hub.pending) != 0 {
		t.Errorf("undo: %d", w.Code)
	}
}

// The two ways out of a card are answers: sent once, taken back in time, and
// kept over a restart.
func TestSkipAndRewrite(t *testing.T) {
	file, out := state.File{Dir: t.TempDir()}, &sender{}
	s := open(t, nil, out, file)
	s.hub.cfg.Deliver.Undo = 0
	fold := func(id string) string {
		s.hub.Publish()
		for _, a := range s.snap().Asks {
			if a.ID == id {
				return a.Fold
			}
		}
		return "gone"
	}
	words := say.In("en")
	s.post("/api/answer", `{"id":"a","rev":"1","kind":"skip","text":"ignored"}`)
	s.post("/api/answer", `{"id":"b","rev":"1","kind":"rewrite"}`)
	if fold("a") != "answered" || fold("b") != "answered" {
		t.Error("they stay on the screen")
	}
	wait(t, "both sent", func() bool { s.hub.Publish(); return s.answer("a").State == "sent" && s.answer("b").State == "sent" })
	for range 2 {
		s = open(t, nil, out, file)
		s.hub.cfg.Deliver.Undo = 0
		if fold("a") != "answered" || fold("b") != "answered" {
			t.Error("back after a restart")
		}
		if w := s.post("/api/answer", `{"id":"a","rev":"1","kind":"skip"}`); w.Code != 409 {
			t.Errorf("sent a second time: %d", w.Code)
		}
	}
	slices.Sort(out.got)
	if want := []string{"a=" + words.T("skipReply") + " skip", "b=" + words.T("rewriteReply") + " rewrite"}; !slices.Equal(out.got, want) {
		t.Errorf("got  %q\nwant %q", out.got, want)
	}

	// The card is taken away and comes back as it was, then under its other id,
	// then with new words. Only the last one is worth a look.
	s.feed.set(func(a, b *model.Ask) { b.Rev, b.Question, b.Fold = "raw", "raw", "note" })
	if got := fold("b"); got != "note" {
		t.Errorf("without its card: %q", got)
	}
	s.feed.set(nil)
	if fold("b") != "answered" {
		t.Error("the same text is back")
	}
	s.feed.set(func(a, b *model.Ask) { a.ID, a.Rev, b.Rev = "a#", "2", "2" })
	if fold("a#") != "answered" {
		t.Error("a skipped question is back under another id")
	}
	if fold("b") != "" || s.answer("b") != nil {
		t.Error("the new text does not show")
	}

	s.hub.cfg.Deliver.Undo = 60
	s.post("/api/answer", `{"id":"b","rev":"2","kind":"skip"}`)
	if fold("b") != "answered" || s.answer("b").State != "pending" {
		t.Error("not on its way")
	}
	if s.post("/api/undo", `{"id":"b"}`); fold("b") != "" {
		t.Error("undo does not bring it back")
	}
	if w := s.post("/api/answer", `{"id":"b","rev":"2","kind":"other","text":"yes"}`); w.Code != 409 || s.answer("b") != nil {
		t.Errorf("an unknown kind: %d", w.Code)
	}
}

// A note between agents takes no answer, whatever asks for it.
func TestANoteIsNoDecision(t *testing.T) {
	s := open(t, nil, nil, state.File{})
	s.feed.set(func(a, b *model.Ask) { a.Fold = "note" })
	if w := s.post("/api/answer", `{"id":"a","rev":"1","text":"yes"}`); w.Code != 409 {
		t.Error(w.Code)
	}
}

func TestDeliverFailureShows(t *testing.T) {
	s := open(t, nil, &sender{fail: true}, state.File{})
	s.hub.cfg.Deliver.Undo = 0
	s.post("/api/answer", `{"id":"a","rev":"1","text":"yes"}`)
	wait(t, "failed", func() bool { s.hub.Publish(); return s.answer("a").State == "failed" })
}

func TestPendingReplyIsNotSentAfterARestart(t *testing.T) {
	file := state.File{Dir: t.TempDir()}
	s := open(t, nil, &sender{}, file)
	s.post("/api/answer", `{"id":"a","rev":"1","text":"yes"}`)
	s.hub.mu.Lock()
	s.hub.stop("a")
	s.hub.mu.Unlock()
	out := &sender{}
	s = open(t, nil, out, file)
	if x := s.answer("a"); x == nil || x.State != "failed" || len(out.got) != 0 {
		t.Fatalf("%+v, sent %v", x, out.got)
	}
}

func TestAnswerToAChangedQuestionIsRefused(t *testing.T) {
	out := &sender{}
	s := open(t, nil, out, state.File{})
	s.hub.cfg.Deliver.Undo = 60
	s.feed.change("2") // the page has not heard of it yet
	for _, body := range []string{`{"id":"a","rev":"1","text":"yes"}`, `{"id":"a","text":"yes"}`} {
		if w := s.post("/api/answer", body); w.Code != 409 || !strings.Contains(w.Body.String(), `"err":"stale"`) || s.answer("a") != nil {
			t.Errorf("%s: %d %s", body, w.Code, w.Body)
		}
	}

	// The question changes during the undo time, before the page or the timer sees it.
	if w := s.post("/api/answer", `{"id":"a","rev":"2","text":"yes"}`); w.Code != 204 {
		t.Fatal(w.Code)
	}
	s.feed.change("3")
	s.hub.mu.Lock()
	p := s.hub.pending["a"]
	s.hub.mu.Unlock()
	s.hub.deliver("a", "2", p)
	s.hub.Publish()
	if len(out.got) != 0 || s.answer("a") != nil {
		t.Fatalf("sent %v, answer %+v", out.got, s.answer("a"))
	}
}

func TestABadRecordKeepsTheLastPicture(t *testing.T) {
	s := open(t, nil, nil, state.File{})
	s.feed.mu.Lock()
	s.feed.bad = true
	s.feed.mu.Unlock()
	s.hub.Publish()
	if len(s.snap().Asks) != 2 {
		t.Fatal("the last picture is gone")
	}
}

func TestStreamsAreLimited(t *testing.T) {
	old := streamWait
	streamWait = 100 * time.Millisecond
	defer func() { streamWait = old }()
	s := open(t, nil, nil, state.File{})
	s.hub.body = []byte(strings.Repeat("x", 32<<20)) // more than the socket buffers hold
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { r.Host = "127.0.0.1:4180"; s.h.ServeHTTP(w, r) }))
	defer srv.Close()
	count := func() int { s.hub.mu.Lock(); defer s.hub.mu.Unlock(); return len(s.hub.clients) }

	res, err := http.Get(srv.URL + "/api/events") // reads the head and then nothing
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	wait(t, "a page that does not read loses its stream", func() bool { return count() == 0 })

	for range maxStreams {
		if s.hub.listen() == nil {
			t.Fatal("refused too early")
		}
	}
	full, err := http.Get(srv.URL + "/api/events")
	if err != nil {
		t.Fatal(err)
	}
	full.Body.Close()
	if full.StatusCode != 503 || count() != maxStreams {
		t.Fatalf("%d, %d streams", full.StatusCode, count())
	}
}

func (s *site) tell(id, text string) (t model.Turn) {
	b, _ := json.Marshal(map[string]string{"id": id, "text": text})
	json.Unmarshal(s.post("/api/ask", string(b)).Body.Bytes(), &t)
	return t
}

func (s *site) thread(id string) []model.Turn {
	for _, a := range s.snap().Asks {
		if a.ID == id {
			return a.Thread
		}
	}
	return nil
}

func TestAMessageNeverDecides(t *testing.T) {
	out := &sender{}
	s := open(t, asker(func(model.Ask, string) (model.Turn, error) { return model.Turn{A: "Noted."}, nil }), out, state.File{})
	s.hub.cfg.Deliver.Undo = 0
	for i, q := range []string{"ok", "bỏ qua đi", "1", "ship it", "Send it now, that is final."} {
		s.tell("a", q)
		wait(t, "answered", func() bool { th := s.thread("a"); return len(th) == i+1 && th[i].A == "Noted." })
	}
	if s.answer("a") != nil || len(s.hub.pending) != 0 || len(out.got) != 0 {
		t.Fatalf("a message was taken as the answer: %+v %v", s.answer("a"), out.got)
	}
}

func TestTalkGoesBackAndForth(t *testing.T) {
	release := make(chan struct{})
	var before []model.Turn
	file := state.File{Dir: t.TempDir()}
	s := open(t, asker(func(a model.Ask, q string) (model.Turn, error) {
		if a.ID == "a" {
			<-release
			before = a.Thread
		}
		return model.Turn{A: "On " + a.ID + ": " + q, Src: "record"}, nil
	}), nil, file)
	if x := s.tell("a", "Why?"); !x.Wait || x.Err != "" {
		t.Fatalf("%+v", x)
	}
	if th := s.thread("a"); len(th) != 1 || !th[0].Wait || th[0].Q != "Why?" { // the other screen sees it at once
		t.Fatalf("%+v", th)
	}
	if x := s.tell("a", "And then?"); x.Err != "busy" || len(s.thread("a")) != 1 {
		t.Errorf("a second message before the answer: %+v", x)
	}
	if x := s.tell("b", "Which one?"); !x.Wait { // it waits for its turn
		t.Errorf("a message about another decision: %+v", x)
	}
	s.hub.Publish() // a refresh during the reply
	close(release)
	wait(t, "both answers", func() bool { return len(s.thread("a")) == 1 && s.thread("a")[0].A != "" && s.thread("b")[0].A != "" })
	if a, b := s.thread("a")[0], s.thread("b")[0]; a.A != "On a: Why?" || a.Wait || b.A != "On b: Which one?" {
		t.Errorf("mixed up: %+v %+v", a, b)
	}
	s.tell("a", "And then?")
	wait(t, "the second answer", func() bool { return len(s.thread("a")) == 2 && !s.thread("a")[1].Wait })
	if len(before) != 1 || before[0].Q != "Why?" || before[0].A == "" {
		t.Errorf("the helper did not see what was said before: %+v", before)
	}
	s = open(t, nil, nil, file)
	if th := s.thread("a"); len(th) != 2 || th[1].A != "On a: And then?" {
		t.Errorf("after a restart: %+v", th)
	}
}

func TestAHelperThatFailsKeepsTheMessage(t *testing.T) {
	bad := true
	s := open(t, asker(func(model.Ask, string) (model.Turn, error) {
		if bad {
			return model.Turn{}, errors.New("no")
		}
		return model.Turn{A: "Yes."}, nil
	}), nil, state.File{})
	s.tell("a", "Is it safe?")
	wait(t, "the error", func() bool { return s.thread("a")[0].Err == "failed" })
	if th := s.thread("a"); th[0].Q != "Is it safe?" || s.answer("a") != nil {
		t.Fatalf("%+v", th)
	}
	bad = false
	s.tell("a", "Is it safe?") // once more: it takes the place of the one that failed
	wait(t, "the answer", func() bool { th := s.thread("a"); return len(th) == 1 && th[0].A == "Yes." })
}

func TestAMessageOnItsWaySurvivesARestart(t *testing.T) {
	file, never := state.File{Dir: t.TempDir()}, make(chan struct{})
	defer close(never)
	s := open(t, asker(func(model.Ask, string) (model.Turn, error) { <-never; return model.Turn{}, nil }), nil, file)
	s.tell("a", "Why?")
	s.hub.Close(true)
	s = open(t, nil, nil, file)
	if th := s.thread("a"); len(th) != 1 || th[0].Q != "Why?" || th[0].Wait || th[0].Err != "failed" {
		t.Fatalf("%+v", th)
	}
}

func TestTalkWithoutAHelper(t *testing.T) {
	s := open(t, nil, nil, state.File{})
	if x := s.tell("a", "I would wait."); x.Err != "off" || s.snap().Can.Ask {
		t.Fatalf("%+v", x)
	}
	if th := s.thread("a"); len(th) != 1 || th[0].Q != "I would wait." || s.answer("a") != nil {
		t.Errorf("the note is kept and decides nothing: %+v", th)
	}
}

func TestTheTalkGoesAlongWithTheReply(t *testing.T) {
	got := make(chan model.Ask, 1)
	s := open(t, asker(func(model.Ask, string) (model.Turn, error) { return model.Turn{A: "Friday\nnight."}, nil }), taker(func(a model.Ask, _ string) { got <- a }), state.File{})
	s.hub.cfg.Deliver.Undo = 0
	s.tell("a", "When is it quiet?")
	wait(t, "answered", func() bool { return s.thread("a")[0].A != "" })
	s.post("/api/answer", `{"id":"a","rev":"1","text":"Ship it on Friday night"}`)
	if a := <-got; !strings.Contains(a.Talk, "me: When is it quiet? / assistant: Friday night.") {
		t.Errorf("%q", a.Talk)
	}
	wait(t, "sent", func() bool { s.hub.Publish(); return s.answer("a").State == "sent" })
	if x := s.answer("a"); x.Text != "Ship it on Friday night" {
		t.Errorf("the answer is the sentence alone: %q", x.Text)
	}
}

type taker func(model.Ask, string)

func (f taker) Deliver(_ context.Context, a model.Ask, x model.Answer) error {
	f(a, x.Text)
	return nil
}

func TestLongAbsenceIsRemembered(t *testing.T) {
	s := open(t, nil, nil, state.File{})
	at := time.Now()
	s.hub.now = func() time.Time { return at }
	s.post("/api/active", `{}`)
	at = at.Add(time.Hour)
	s.post("/api/active", `{}`)
	if s.snap().Away != nil {
		t.Fatal("one hour is not away")
	}
	from := at.Unix()
	at = at.Add(8 * time.Hour)
	s.post("/api/active", `{}`)
	if a := s.snap().Away; a == nil || a.From != from || a.To != at.Unix() {
		t.Fatalf("%+v", a)
	}
}

func TestEventsPushEverySnapshot(t *testing.T) {
	s := open(t, nil, nil, state.File{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { r.Host = "127.0.0.1:4180"; s.h.ServeHTTP(w, r) }))
	defer srv.Close()
	res, err := http.Get(srv.URL + "/api/events")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	in := bufio.NewReader(res.Body)
	next := func() string {
		for {
			l, err := in.ReadString('\n')
			if err != nil && err != io.EOF {
				t.Fatal(err)
			}
			if strings.HasPrefix(l, "data: ") {
				return l
			}
		}
	}
	next()
	s.post("/api/answer", `{"id":"a","rev":"1","text":"pushed"}`)
	if l := next(); !strings.Contains(l, `"pushed"`) {
		t.Fatal(l)
	}
}

// slow is a deliver command that takes a while.
type slow struct{ start, end chan struct{} }

func (s slow) Deliver(ctx context.Context, _ model.Ask, _ model.Answer) error {
	close(s.start)
	<-s.end
	return ctx.Err()
}

func TestCloseLosesNoReply(t *testing.T) {
	file := state.File{Dir: t.TempDir()}
	out := slow{make(chan struct{}), make(chan struct{})}
	ctx, cancel := context.WithCancel(context.Background())
	s := open(t, nil, out, file)
	s.hub.ctx = ctx
	s.hub.cfg.Deliver.Undo = 60
	s.post("/api/answer", `{"id":"b","rev":"1","text":"late"}`)
	if s.hub.Close(false) {
		t.Fatal("it closed over a reply that waits for its undo time")
	}
	s.hub.cfg.Deliver.Undo = 0
	s.post("/api/answer", `{"id":"a","rev":"1","text":"yes"}`)
	<-out.start
	cancel()
	closed := make(chan bool)
	go func() { closed <- s.hub.Close(true) }()
	select {
	case <-closed:
		t.Fatal("it closed while a reply was on its way")
	case <-time.After(50 * time.Millisecond):
	}
	if w := s.post("/api/answer", `{"id":"b","rev":"1","text":"now"}`); w.Code != 503 {
		t.Errorf("a reply after the end: %d", w.Code)
	}
	close(out.end)
	<-closed
	s.hub.mark("late", -1) // the folder may have a new owner now
	st, err := file.Load()
	if err != nil || st.Answers["a"].State != "sent" || st.Answers["b"].State != "pending" || len(st.Marks) != 0 {
		t.Errorf("%+v %v", st, err)
	}
}
