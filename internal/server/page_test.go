package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/card"
	"github.com/Huy-Hieuu/quarterdeck/internal/config"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/words"
)

// payload leaves an attribute in either kind of quotes, then opens an element.
const payload = `~' zz-a='1' " zz-b="1"><zz-evil zz-c></zz-evil><script>zz()</script>`

// The codes below are written by quarterdeck itself and never come from a
// record. Source.State and Repeat.State are not in the list: the pages must
// hold even when one of them is a surprise. Ask.Talk is on no page: it goes
// to the clipboard. What was asked, said and done before belongs to rows of the work file, and
// only the terminal shows those as a card.
var codes = map[string]bool{"Snapshot.Run": true, "Snapshot.Demo": true, "Snapshot.Lang": true, "Ask.Fold": true, "Ask.Matter": true, "Ask.Item": true, "Option.Way": true, "Ask.Rev": true, "Ask.Home": true, "Ask.Title": true,
	"Turn.Err": true, "Turn.On": true, "Answer.State": true, "Answer.Rev": true, "Task.State": true, "Agent.State": true, "Seg.State": true, "Task.Wait": true, "Task.From": true,
	"Agent.Task": true, "Snapshot.Rest": true, "Snapshot.Config": true, "Pic.Kind": true, "Ask.Was": true, "Answer.Ask": true, "Answer.Kind": true, "Pic.ID": true, "Ask.Talk": true, "Ask.Mine": true, "Context.About": true, "Context.Needs": true, "Context.Wait": true, "Context.Because": true, "Context.Unsure": true, "Effect.Does": true, "Effect.Gain": true, "Effect.Lose": true, "Effect.Undo": true, "Ask.Says": true, "Ask.Stand": true, "Ask.Next": true, "Past.Text": true, "Date.From": true, "Job.State": true, "Piece.Key": true, "Piece.State": true, "Account.ID": true, "Account.Provider": true,
	"Item.Kind": true, "Item.Who": true, "Matter.Next": true, "Matter.With": true, "Matter.Now": true, "Matter.Group": true, "Matter.Match": true}

// poison adds the payload to every text of a snapshot and notes which fields
// had one. Equal texts stay equal, so names still match.
func poison(v reflect.Value, field string, filled map[string]bool) {
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			poison(v.Elem(), field, filled)
		}
	case reflect.Slice:
		for i := range v.Len() {
			poison(v.Index(i), field, filled)
		}
	case reflect.Map: // the picture names its parts with the keys
		if v.Type().Elem().Kind() == reflect.String {
			for _, k := range v.MapKeys() {
				x := v.MapIndex(k).String()
				v.SetMapIndex(k, reflect.Value{})
				v.SetMapIndex(reflect.ValueOf("~"+k.String()+payload), reflect.ValueOf("~"+x+payload))
				filled[field] = true
			}
		}
	case reflect.Struct:
		for i := range v.NumField() {
			f := v.Type().Name() + "." + v.Type().Field(i).Name
			if !filled[f] && holdsText(v.Field(i).Type()) {
				filled[f] = false
			}
			poison(v.Field(i), f, filled)
		}
	case reflect.String:
		if v.Len() == 0 || codes[field] {
			return
		}
		filled[field] = true
		if u, ok := strings.CutPrefix(v.String(), "https://"); ok {
			v.SetString("https://" + u + payload)
			return
		}
		v.SetString("~" + v.String() + payload)
	}
}

func holdsText(t reflect.Type) bool {
	return t.Kind() == reflect.String || t.Kind() == reflect.Slice && t.Elem().Kind() == reflect.String
}

type hostile struct {
	now    int64
	filled map[string]bool
	more   atomic.Bool
}

func (*hostile) Start(context.Context, func()) {}

func (f *hostile) Snapshot(time.Time) *model.Snapshot {
	now := f.now
	links := func(name string) []words.Link {
		return []words.Link{{Label: name, URL: "https://x.example/?" + name}, {Label: name + "2", URL: "https://git.example.com/?" + name}}
	}
	ask := func(id, fold string, o model.Ask) model.Ask {
		o.ID, o.Agent, o.Name, o.Question, o.Since, o.Rev, o.Fold = id, "shop", id+"-name", id+"-q", now-600, "1", fold
		return o
	}
	task := func(id, state string, o model.Task) model.Task {
		o.ID, o.Agent, o.Name, o.Title, o.State, o.At = id, "shop", id+"-name", id+"-title", state, now-300
		return o
	}
	s := &model.Snapshot{Lang: "en", Now: now, From: now - 6*3600,
		Sources: []model.Source{{Name: "src-ok", State: "ok", At: now, Note: "src-note"}, {Name: "src-bad", State: "down", Note: "src-down"}, {Name: "src-odd", State: "src-state"}},
		Asks: []model.Ask{
			ask("full", "", model.Ask{Project: "project", Task: "t-you", What: "what", Body: "a-body", By: "a-by", Waits: "waits", Due: now + 7200, Minutes: 5, Links: links("a-link"), Path: "path", Tags: []string{"tag"}, Raw: "raw", Cut: true,
				Pic: &card.Pic{Kind: "flow", Nodes: []card.Node{{ID: "n1", Label: "p-one", Sub: "p-sub"}, {ID: "n2", Label: "p-two"}}, Links: [][2]int{{0, 1}}, Focus: "n2",
					Choices: []card.Choice{{Say: "p-say", Add: []card.Added{{Node: card.Node{ID: "n3", Label: "p-new", Sub: "p-newsub"}, From: "n1", To: "n2"}}}, {Set: map[string]string{"n1": "p-set"}, Drop: []string{"n2"}}}},
				Options: []model.Option{{Label: "opt", Detail: "det", Reply: "reply", Rec: true, Why: "why"}, {Label: "opt2", Detail: "det2", Reply: "reply2", Input: true}}}),
			ask("plain", "", model.Ask{Recommend: "recommend", Options: []model.Option{{Label: "o1", Reply: "o1"}}, Pic: &card.Pic{Kind: "time", Focus: "n1",
				Nodes: []card.Node{{ID: "n1", Label: "p-point", Sub: "p-when"}, {ID: "n2", Label: "p-point2", Sub: "p-when2"}}, Choices: []card.Choice{{Add: []card.Added{{Node: card.Node{ID: "n3", Label: "p-late", Sub: "p-later"}, After: "n1"}}}}}}),
			ask("failed", "", model.Ask{Options: []model.Option{{Label: "o2", Reply: "o2"}},
				Pic: &card.Pic{Kind: "bars", Unit: "p-unit", Focus: "n1", Rows: []card.Bar{{ID: "n1", Label: "p-bar", Value: 8}}, Choices: []card.Choice{{To: map[string]float64{"~n1" + payload: 100}}}}}), ask("copied", "", model.Ask{Task: "t-copied"}),
			ask("flowing", "", model.Ask{Chips: []string{"chip"}, Flow: []string{"f-now", "f-same"}, Facts: []string{"fact"}, Options: []model.Option{{Label: "o3", Reply: "o3", Flow: []string{"f-same", "f-step"}, Facts: []string{"fact-a"}, End: &card.End{Text: "f-end", Tone: "f-tone"}}, {Label: "o4", Reply: "o4", Flow: []string{"f-same", "f-other"}, Facts: []string{"fact-b"}}}}),
			ask("loose", "loose", model.Ask{}), ask("old", "old", model.Ask{}), ask("older", "old", model.Ask{}), ask("closed", "closed", model.Ask{}), ask("note", "note", model.Ask{}),
		},
		Tasks: []model.Task{
			task("t-you", "you", model.Task{}), task("t-copied", "you", model.Task{Step: 1, Now: "t-now"}),
			task("t-bad", "bad", model.Task{Step: -1, Why: "t-why", Note: "t-note", Links: links("t-link"), Raw: "t-raw", Cut: true}),
			task("t-run", "run", model.Task{Step: 2, Now: "t-now2", Links: links("t-lin2")}), task("t-wait", "wait", model.Task{Wait: "until", Until: now + 20*3600}),
			task("t-done", "done", model.Task{Step: 4, Now: "t-now3"}),
		},
		Agents: []model.Agent{
			{Name: "shop", State: "bad", Segs: []model.Seg{{From: now - 20000, To: now - 12000, State: "run", Name: "seg-run", Task: "t-run"}, {From: now - 12000, To: now - 9000, State: "you", Task: "t-you"}, {From: now - 9000, To: now, State: "bad", Name: "seg-bad", Task: "t-bad", Cause: "cause"}}},
			{Name: "data", State: "run", Segs: []model.Seg{{From: now - 20000, To: now - 9000, State: "bad", Name: "seg-odd"}, {From: now - 9000, To: now, State: "run", Name: "seg-now"}}},
		},
		Quiet: []string{"quiet"}, Marks: []string{"mark"},
		Done:     []model.Finished{{Agent: "shop", Task: "t-done", Name: "f-name", Text: "f-text", At: now - 500, Links: links("f-link")}},
		Accounts: []model.Account{{Name: "acc", Org: "org", Known: true, Left: 5, Session: &model.Limit{Left: 5, Refill: now + 3600}, Week: &model.Limit{Left: 80, Refill: now + 2*86400}, Resets: 2, Expiring: 1, Expires: now + 86400, Refill: now + 2*86400, Active: true}, {Name: "acc2"}},
		Week: model.Week{Daily: "daily", Weekly: "weekly",
			Effect:    []model.Effect{{Name: "eff", Done: 3, Working: 9, Blocked: 4}, {Name: "eff2", Done: 1}},
			Repeats:   []model.Repeat{{Name: "cause", Count: 3, Why: "r-why", Fix: "r-fix", State: "run"}, {Name: "r-odd", Count: 1, State: "r-state"}},
			Frictions: []model.Repeat{{Name: "fric", Count: 2, Why: "fr-why", Fix: "fr-fix", State: "fr-state"}}},
		Away: &model.Away{From: now - 9*3600, To: now - 60},
		Plan: &model.Plan{Dates: []model.Date{{ID: "w1", Title: "d-title", When: now + 86400, Timed: true, Who: "d-who", Prep: "d-prep", Act: "d-act", Raw: "d-raw", From: "agent"}, {ID: "w2", Title: "d-some", From: "agent", Tentative: true}},
			Work: []model.Job{{Title: "job", Group: "job-group", Waits: "job-waits", Act: "job-act", Mate: "job-mate", Mine: "job-mine", Says: []string{"job-says"}, Stand: "job-stand", Next: "job-next", Past: []model.Past{{Text: "job-past"}}, ID: "job-id", Card: "job-card", Proof: &words.Link{Label: "job-link", URL: "https://x.example/?job"}, State: "running"}}},
		Matters: []model.Matter{{ID: "garden", Title: "m-title", At: now, Items: []model.Item{
			{ID: "i1", Kind: model.ItemYou, Do: "i-do", Text: "i-text", Body: "i-body", URL: "https://x.example/?item", At: now - 60},
			{ID: "i2", Kind: model.ItemYou, Do: "i-gone", Text: "i-past", Due: "i-due", Over: true, At: now - 90}}}},
		Board: []model.Lane{{Mate: "shop", Rows: []model.Piece{{Key: "shop/t-run", Title: "b-title", State: "run", Since: now - 900, At: now - 300}}}},
	}
	if f.more.Load() {
		s.Asks = append(s.Asks, ask("fresh", "", model.Ask{Due: now + 3600}))
	}
	poison(reflect.ValueOf(s).Elem(), "", f.filled)
	s.Tasks[2].Wait = "~waiton" + payload // the hub makes the labels of a task from it
	f.filled["Task.Label"], f.filled["Task.Short"] = true, true
	return s
}

// driven is the real web folder with one more script on each page.
type driven struct {
	fs.FS
	script string
}

func (d driven) Open(name string) (fs.File, error) {
	b, err := fs.ReadFile(d.FS, name)
	if name == "static/zz.js" {
		b, err = []byte(d.script), nil
	}
	if err != nil {
		return d.FS.Open(name) // a folder
	}
	if strings.HasSuffix(name, ".html") {
		b = bytes.Replace(b, []byte("</body>"), []byte(`<script type="module" src="/static/zz.js"></script></body>`), 1)
	}
	return httpFile{bytes.NewReader(b), int64(len(b)), name}, nil
}

type httpFile struct {
	*bytes.Reader
	size int64
	name string
}

func (f httpFile) Stat() (fs.FileInfo, error) { return f, nil }
func (f httpFile) Close() error               { return nil }
func (f httpFile) Name() string               { return f.name }
func (f httpFile) Size() int64                { return f.size }
func (f httpFile) Mode() fs.FileMode          { return 0o444 }
func (f httpFile) ModTime() time.Time         { return time.Time{} }
func (f httpFile) IsDir() bool                { return false }
func (f httpFile) Sys() any                   { return nil }

// driver presses every button it can find, hovers everything with details and
// watches each element the page creates.
const driver = `
const bad = new Set(), seen = new Set(), hosts = new Set(), errors = [], done = new Set();
addEventListener('error', e => errors.push(e.message)); addEventListener('unhandledrejection', e => errors.push('' + e.reason));
const check = e => {
  if (e.nodeType !== 1) return;
  for (const x of [e, ...e.querySelectorAll('*')]) {
    if (x.localName.startsWith('zz') || x.localName === 'script' && !x.src || [...x.attributes].some(a => /^(zz|on)/.test(a.name))) bad.add((x.parentElement?.className || '') + ' ' + x.outerHTML.slice(0, 200));
    if (x.matches('.host')) hosts.add(x.textContent);
    if (x.matches('a[href]') && !/^https?:$/.test(new URL(x.href).protocol)) bad.add(x.href);
  }
};
const note = () => { for (const m of document.documentElement.outerHTML.toLowerCase().matchAll(/~([\w-]+)~/g)) seen.add(m[1]); };
new MutationObserver(l => l.forEach(m => { m.addedNodes.forEach(check); if (m.type === 'attributes') check(m.target); })).observe(document, {childList: true, subtree: true, attributes: true});
const nap = ms => new Promise(r => setTimeout(r, ms));
const late = b => b.matches('[data-fold]') ? -1 : b.matches('[data-act=rail],[data-act=unrail]') ? 3 : b.matches('[data-act=ans],.use,[data-shut],.seen,[data-act=seen],[data-act=later],[data-act=fixed]') ? 2 : b.matches('[data-v],#down,[data-act=sheet],[data-act=close]') ? 1 : 0;
const where = () => (document.querySelector('.ask.open')?.dataset.ask || document.querySelector('#strip .open button')?.dataset.arg || '') + document.querySelector('[role=tab][aria-selected=true]')?.dataset.v;
const key = b => where() + JSON.stringify(b.dataset) + b.id + b.className;
async function run() {
  for (let i = 0; i < 100 && !document.querySelector('.fr,#strip .row'); i++) await nap(50);
  check(document.documentElement); note();
  let steps = 0, back = 0, idle = false;
  for (; steps < 700; steps++) {
    for (const h of document.querySelectorAll('[data-ref]')) { const k = 'h' + h.dataset.ref; if (!done.has(k)) { done.add(k); h.dispatchEvent(new MouseEvent('mouseover', {bubbles: true})); note(); } }
    const b = [...document.querySelectorAll('button:not([disabled])')].filter(b => !done.has(key(b)) && !b.matches('[data-opt],[data-way],[data-act=way],#theme,[data-act=theme]')).sort((a, b) => late(a) - late(b))[0];
    if (!b) { // this screen is done: back to the first one, as long as that opens something new
      const home = document.querySelector('[data-v=first]'); if (!home || idle || back++ > 20) break;
      home.click(); idle = true; continue;
    }
    done.add(key(b)); idle = false; b.click(); await nap(2); note();
  }
  for (const i of [1, 0]) { // pick each option of the full card; a click right after another one does not count
    document.querySelector('[data-v=first]')?.click(); document.querySelector('[data-row^="~full"]')?.click(); await nap(600);
    document.querySelector('[data-opt="' + i + '"]')?.click(); await nap(50); note();
  }
  const rail = document.querySelector('[data-act=rail]');
  if (rail) rail.click();
  await fetch('/zz/more', {method: 'POST'});
  await nap(400); note();
  await fetch('/zz/report', {method: 'POST', body: JSON.stringify({bad: [...bad], seen: [...seen], hosts: [...hosts], errors, steps, fly: !!document.querySelector('#fly')})});
}
run().catch(e => fetch('/zz/report', {method: 'POST', body: JSON.stringify({errors: ['' + e.stack]})}));
`

func chrome() string {
	for _, p := range []string{os.Getenv("CHROME"), "google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"} {
		if p != "" {
			if p, err := exec.LookPath(p); err == nil {
				return p
			}
		}
	}
	return ""
}

// browse shows a page in Chrome until done returns.
func browse(t *testing.T, bin, address string, done func() bool) bool {
	t.Helper()
	dir, err := os.MkdirTemp("", "quarterdeck-chrome")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "--headless=new", "--no-sandbox", "--disable-gpu", "--no-first-run", "--no-default-browser-check", "--use-mock-keychain", "--disable-background-networking",
		"--window-size=1440,900", "--remote-debugging-port=0", "--user-data-dir="+dir, address)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ok := done()
	syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	cmd.Wait()
	os.RemoveAll(dir) // Chrome may still write to it for a moment
	return ok
}

// No text of a record may become an element or an attribute, on no screen.
func TestRecordTextNeverBecomesHTML(t *testing.T) {
	bin := chrome()
	if bin == "" || testing.Short() {
		t.Skip("needs Chrome")
	}
	type report struct {
		Bad, Seen, Hosts, Errors []string
		Steps                    int
		Fly                      bool
	}
	seen, filled := map[string]bool{}, map[string]bool{}
	for _, page := range []string{"/", "/strip"} {
		reports := make(chan report, 1)
		mux := http.NewServeMux()
		srv := httptest.NewServer(mux)
		defer srv.Close()
		u, _ := url.Parse(srv.URL)
		cfg, f := config.Default(), &hostile{now: time.Now().Unix(), filled: filled}
		cfg.Port, _ = strconv.Atoi(u.Port())
		cfg.TrustedLinkHosts = []string{"git.example.com"}
		hub, err := NewHub(cfg, Fleet{Feed: f, Ask: asker(func(model.Ask, string) (model.Turn, error) {
			return model.Turn{A: "~asked" + payload, Src: "~by" + payload}, nil
		})}, "token")
		if err != nil {
			t.Fatal(err)
		}
		text := func(s string) string { return "~" + s + payload }
		at := time.Now().Unix()
		hub.state.Answers = map[string]model.Answer{text("failed"): {Text: text("ans-f"), State: "failed", At: at, Rev: "1"}, text("copied"): {Text: text("ans-c"), State: "copied", At: at, Rev: "1"}}
		hub.state.Threads = map[string][]model.Turn{text("full"): {{Q: text("turn-q"), A: text("turn-a"), Src: text("turn-src"), On: "sent", Team: text("turn-team"), TeamSrc: text("turn-from"), At: at}, {Q: text("turn-q2"), Err: "failed", On: "failed", At: at}},
			text("plain"): {{Q: text("turn-q"), A: text("turn-a"), Src: text("turn-src"), At: at}}}
		h, err := hub.Handler(driven{os.DirFS("../../web"), driver})
		if err != nil {
			t.Fatal(err)
		}
		mux.Handle("/", h)
		mux.HandleFunc("POST /zz/more", func(http.ResponseWriter, *http.Request) { f.more.Store(true); hub.Publish() })
		mux.HandleFunc("POST /zz/report", func(_ http.ResponseWriter, r *http.Request) {
			var x report
			json.NewDecoder(r.Body).Decode(&x)
			reports <- x
		})
		hub.Publish()

		var got report
		if !browse(t, bin, srv.URL+page, func() bool {
			select {
			case got = <-reports:
				return true
			case <-time.After(60 * time.Second):
				return false
			}
		}) {
			t.Errorf("%s: the browser gave no report", page)
		}
		srv.CloseClientConnections()

		for _, x := range got.Bad {
			t.Errorf("%s: record text became HTML: %s", page, x)
		}
		if len(got.Errors) != 0 || got.Steps < 30 || got.Steps == 700 {
			t.Errorf("%s: %d steps, errors %v", page, got.Steps, got.Errors)
		}
		if !slices.Equal(got.Hosts, []string{"x.example"}) {
			t.Errorf("%s: hosts shown next to a link: %v, want only the one that is not trusted", page, got.Hosts)
		}
		if page == "/strip" && !got.Fly {
			t.Error("the narrow strip announced nothing")
		}
		for _, s := range got.Seen {
			seen[s] = true
		}
		t.Logf("%s: %d steps, %d texts", page, got.Steps, len(got.Seen))
	}
	for f, ok := range filled {
		if !ok && !codes[f] {
			t.Errorf("no hostile text in %s: add one to the snapshot", f)
		}
	}
	for _, s := range strings.Fields("full full-name full-q shop data what waits raw chip opt det reply why opt2 det2 reply2 recommend failed ans-f ans-c turn-q turn-a turn-src turn-q2 asked by " +
		"plain-q loose-q old-q note-q t-you t-copied t-bad t-bad-name t-why t-note t-link t-raw t-run-name t-now2 t-wait-name seg-run seg-bad seg-odd seg-now cause " +
		"waiton f-name f-text src-ok src-note src-bad src-down src-odd src-state quiet acc org eff daily weekly r-why r-fix r-odd fric fr-why fr-fix fresh-q " +
		"p-one p-sub p-two p-say p-new p-newsub p-set p-point p-when p-late p-later p-bar p-unit i-do i-body i-due i-gone f-now f-same f-step f-end f-other flowing-q d-title d-who d-prep d-some") {
		if !seen[s] {
			t.Errorf("the text %q was on no screen, so this test says nothing about it", s)
		}
	}
}
