package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/config"
)

func sh(script string, seconds int) Command {
	return Command{config.Command{Command: []string{"/bin/sh", "-c", script}, Timeout: seconds}}
}

func run(t *testing.T, a Agent, r Request) (list []Event, err error) {
	t.Helper()
	err = a.Run(context.Background(), r, func(e Event) { list = append(list, e) })
	return list, err
}

func words(list []Event) string {
	var b strings.Builder
	for _, e := range list {
		if e.Type == Text {
			b.WriteString(e.Text)
		}
	}
	return b.String()
}

func one(list []Event, kind string) *Event {
	for i := range list {
		if list[i].Type == kind {
			return &list[i]
		}
	}
	return nil
}

// The command gets the request on its input, and each of its lines is an
// event. A line that is no event is a piece of the answer.
func TestCommand(t *testing.T) {
	list, err := run(t, sh(`read r; case "$r" in *'"section":"quota"'*'"question":"how long?"'*) ;; *) echo "bad request: $r"; exit 0;; esac
echo '{"type":"status","text":"reading the quota"}'
echo '{"type":"text","text":"About "}'
echo 'two hours.'
echo '{"type":"action","say":"Use 1 saved reset of lab.","do":{"n":1}}'
echo '{"type":"done"}'
echo 'never read'`, 10), Request{Section: "quota", Question: "how long?", Lang: "en"})
	if err != nil {
		t.Fatal(err)
	}
	if got := words(list); got != "About two hours.\n" {
		t.Errorf("it said %q", got)
	}
	if e := one(list, Status); e == nil || e.Text != "reading the quota" {
		t.Errorf("no status in %+v", list)
	}
	if e := one(list, Action); e == nil || e.Say != "Use 1 saved reset of lab." || string(e.Do) != `{"n":1}` {
		t.Errorf("no action in %+v", list)
	}
}

func TestCommandThatFails(t *testing.T) {
	if _, err := run(t, Command{}, Request{}); !errors.Is(err, ErrMissing) {
		t.Errorf("no command: %v", err)
	}
	if _, err := run(t, Command{config.Command{Command: []string{"quarterdeck-no-such-program"}}}, Request{}); !errors.Is(err, ErrMissing) {
		t.Errorf("a program that is not there: %v", err)
	}
	list, err := run(t, sh(`echo half; echo 'Traceback' >&2; echo 'the key is missing' >&2; exit 3`, 10), Request{})
	if err == nil || !strings.Contains(err.Error(), "the key is missing") || strings.Contains(err.Error(), "Traceback") {
		t.Errorf("a command that fails: %v", err)
	}
	if words(list) != "half\n" {
		t.Errorf("what it said before is lost: %+v", list)
	}
	// A command that said it was done is done, however it ends after that.
	if _, err := run(t, sh(`echo '{"type":"done"}'; exit 3`, 10), Request{}); err != nil {
		t.Errorf("done, then exit 3: %v", err)
	}
}

// A command that hangs is killed with all it started, when the time is up and
// when the person stops it.
func TestCommandThatHangs(t *testing.T) {
	start := time.Now()
	if _, err := run(t, sh(`sleep 30 & sleep 30`, 1), Request{}); !errors.Is(err, ErrTimeout) {
		t.Errorf("a slow command: %v", err)
	}
	ctx, stop := context.WithCancel(context.Background())
	heard := make(chan bool, 1)
	done := make(chan error, 1)
	go func() {
		done <- sh(`echo here; sleep 30 & sleep 30`, 60).Run(ctx, Request{}, func(Event) {
			select {
			case heard <- true:
			default:
			}
		})
	}()
	<-heard
	stop()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Errorf("a stopped command: %v", err)
	}
	if d := time.Since(start); d > 8*time.Second {
		t.Errorf("it took %v to kill two commands", d)
	}
}

func TestRead(t *testing.T) {
	long := strings.Repeat("x", maxLine+10)
	in := "\n" + `{"type":"text","text":"a"}` + "\r\n" + `{"no":"type"}` + "\n" + `{broken` + "\n" + long + "\n" + `{"type":"refresh","section":"dates","mark":"w1"}` + "\nlast"
	var list []Event
	if Read(strings.NewReader(in), func(e Event) { list = append(list, e) }) {
		t.Error("done without the word")
	}
	if got, want := words(list), "a"+`{"no":"type"}`+"\n{broken\nlast\n"; got != want {
		t.Errorf("read %q, not %q", got, want)
	}
	if e := one(list, Refresh); e == nil || e.Section != "dates" || e.Mark != "w1" {
		t.Errorf("no refresh in %+v", list)
	}
}

// The invented agent on the other side of a pipe: what a yes sends back is
// what it proposed, and only then something changes.
func TestFakeBehindThePipe(t *testing.T) {
	left := 8
	screen := Screen{Rows: []Row{
		{Key: "studio", Kind: "account", Title: "studio", Resets: 2},
		{Key: "lab", Kind: "account", Title: "lab", Left: &left, Resets: 1, Forecast: "empty in 1 hour"},
	}}
	var applied []string
	fake := Fake{Apply: func(act, key, arg string) bool {
		applied = append(applied, act+" "+key)
		return true
	}}
	ask := func(r Request) []Event {
		t.Helper()
		in, _ := json.Marshal(r)
		var out bytes.Buffer
		if err := Serve(context.Background(), bytes.NewReader(in), &out, fake); err != nil {
			t.Fatal(err)
		}
		var list []Event
		if !Read(&out, func(e Event) { list = append(list, e) }) {
			t.Fatalf("no done in %s", out.String())
		}
		return list
	}

	list := ask(Request{Section: "quota", Screen: screen, Selected: screen.Rows[1], Question: "how long does it last?", Lang: "en"})
	if got := words(list); !strings.Contains(got, "lab") || !strings.Contains(got, "8%") || one(list, Action) != nil {
		t.Errorf("a question about the chosen row: %q, %+v", got, list)
	}
	if one(list, Status) == nil {
		t.Error("it never says what it looks at")
	}

	list = ask(Request{Section: "quota", Screen: screen, Selected: screen.Rows[1], Question: "reset cho mình", Lang: "vi"})
	act := one(list, Action)
	if act == nil || !strings.Contains(act.Say, "lab") || len(applied) > 0 {
		t.Fatalf("a reset is proposed first: %+v, applied %v", list, applied)
	}
	list = ask(Request{Section: "quota", Do: act.Do, Lang: "vi"})
	if e := one(list, Refresh); e == nil || e.Section != "quota" || e.Mark != "lab" || len(applied) != 1 || applied[0] != "reset lab" {
		t.Errorf("after the yes: %+v, applied %v", list, applied)
	}

	if err := Serve(context.Background(), strings.NewReader("no json"), &bytes.Buffer{}, fake); err == nil {
		t.Error("a request that is no JSON is fine")
	}
	list = ask(Request{Section: "quota", Do: json.RawMessage(`{"act":"pay"}`), Lang: "en"})
	if one(list, Failed) == nil || len(applied) != 1 {
		t.Errorf("an action it never proposed: %+v, applied %v", list, applied)
	}
}

// Reading never asks: only a reset, a message and a word to the first mate
// come as a proposal. A date moves at once, and the row is named.
func TestFakeAsksOnlyBeforeItActs(t *testing.T) {
	rows := map[string]Screen{
		"quota": {Rows: []Row{{Key: "studio", Kind: "account", Title: "studio", Resets: 2}}},
		"tasks": {Rows: []Row{{Key: "t1", Kind: "task", Title: "Refunds", State: Stuck, Mate: "shop-api", Waits: "the bank"}, {Key: "t2", Kind: "task", Title: "Photos", State: Running, Mate: "laptop-2"}}},
		"team":  {Rows: []Row{{Key: "data", Kind: "mate", Title: "data", State: Idle}, {Key: "shop-api", Kind: "mate", Title: "shop-api", State: Running}}},
		"dates": {Rows: []Row{{Key: "w1", Kind: "date", Title: "Call with Dana", When: "2026-12-24T16:00:00+07:00"}}},
	}
	var applied []string
	fake := Fake{Apply: func(act, key, arg string) bool {
		applied = append(applied, strings.TrimSpace(act+" "+key+" "+arg))
		return true
	}}
	for _, c := range []struct {
		section, q string
		proposes   bool
		says       string
	}{
		{"quota", "are there resets left?", false, "studio 2"},
		{"quota", "còn lần reset nào không", false, "studio 2"},
		{"quota", "reset it for me", true, ""},
		{"tasks", "where is this stuck?", false, "the bank"},
		{"tasks", "việc này kẹt ở đâu", false, "the bank"},
		{"tasks", "remind them to go on", true, ""},
		{"tasks", "nhắc bạn ấy làm tiếp", true, ""},
		{"team", "who is free?", false, "data"},
		{"team", "ai đang rảnh", false, "data"},
		{"tasks", "merge the pull request", true, ""}, // the first mate has to: it is passed on, after a yes
	} {
		s := rows[c.section]
		list, err := run(t, fake, Request{Section: c.section, Screen: s, Selected: s.Rows[0], Question: c.q, Lang: "en", Now: "2026-12-24T14:19:00+07:00"})
		if err != nil {
			t.Fatal(err)
		}
		if got := one(list, Action) != nil; got != c.proposes || !strings.Contains(words(list), c.says) {
			t.Errorf("%s, %q: proposal %v, says %q", c.section, c.q, got, words(list))
		}
	}
	if len(applied) > 0 {
		t.Fatalf("something was done without a yes: %v", applied)
	}
	for _, q := range []string{"move this to Friday", "dời việc này sang thứ 6"} {
		applied = nil
		s := rows["dates"]
		list, _ := run(t, fake, Request{Section: "dates", Screen: s, Selected: s.Rows[0], Question: q, Lang: "en", Now: "2026-12-24T14:19:00+07:00"})
		if e := one(list, Refresh); e == nil || e.Mark != "w1" || len(applied) != 1 || applied[0] != "move w1 5" {
			t.Errorf("%q: %+v, applied %v", q, list, applied)
		}
	}
}
