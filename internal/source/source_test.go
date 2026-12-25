package source

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/config"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/words"
)

func TestRunKillsTheWholeGroupAtTheTimeout(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "pid")
	start := time.Now()
	// The child of the command holds the output pipe open, as real tools do.
	_, err := Run(context.Background(), []string{"sh", "-c", `sleep 30 & echo $! > "$0"; wait`, pidFile}, "", 300*time.Millisecond, 0)
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("err = %v, want ErrTimeout", err)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("took %v", d)
	}
	b, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	p, _ := os.FindProcess(pid)
	for i := 0; i < 50; i++ {
		if p.Signal(syscall.Signal(0)) != nil {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("child %d still runs", pid)
}

func TestRunPassesArgumentsWithoutAShell(t *testing.T) {
	hostile := "$(touch pwned); `id` && 'x'"
	b, err := Run(context.Background(), []string{"printf", "%s", hostile}, "", 5*time.Second, 0)
	if err != nil || string(b) != hostile {
		t.Fatalf("got %q, %v", b, err)
	}
	b, err = Run(context.Background(), []string{"cat"}, hostile, 5*time.Second, 0)
	if err != nil || string(b) != hostile {
		t.Fatalf("stdin: got %q, %v", b, err)
	}
}

func TestRunErrors(t *testing.T) {
	ctx := context.Background()
	if _, err := Run(ctx, []string{"quarterdeck-no-such-tool"}, "", time.Second, 0); !errors.Is(err, ErrMissing) {
		t.Errorf("missing tool: %v", err)
	}
	if _, err := Run(ctx, nil, "", time.Second, 0); !errors.Is(err, ErrMissing) {
		t.Errorf("empty command: %v", err)
	}
	if _, err := Run(ctx, []string{"echo", "0123456789"}, "", 5*time.Second, 4); !errors.Is(err, ErrTooBig) {
		t.Errorf("long output: %v", err)
	}
	if _, err := Run(ctx, []string{"sh", "-c", "echo not signed in >&2; exit 3"}, "", 5*time.Second, 0); err == nil || !strings.Contains(err.Error(), "not signed in") {
		t.Errorf("failure lost its reason: %v", err)
	}
}

func write(t *testing.T, root, name, text string) string {
	t.Helper()
	p := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func find(homes []*Home, home, task string) *Task {
	for _, h := range homes {
		for _, x := range h.Tasks {
			if h.Name == home && x.ID == task {
				return x
			}
		}
	}
	return nil
}

func TestFirstmateHome(t *testing.T) {
	root, mate := t.TempDir(), t.TempDir()
	hold := base64.StdEncoding.EncodeToString([]byte("Ship it (now)? ANSWER: 'ship' or 'wait'"))
	write(t, root, "data/backlog.md", "# Backlog\n\n## In flight\n"+
		"- [ ] cart-api - Cart API (v2) (repo: shop) (since 2026-05-02)\n  Purpose: Faster cart for customers.\n"+
		"- [ ] cart-ui - Cart page blocked-by: cart-api (hold: fm-hold-v1:"+hold+") (hold-kind: captain) (since 2026-05-02)\n  Captain hold set: 2026-05-03T08:00:00Z\n"+
		"- [ ] plain-hold - Plain (hold: Keep the (old one) (hold-kind: captain)\n"+
		"## Done\n- [x] old - Old work (merged 2026-05-01)\n")
	write(t, root, "data/secondmates.md", "- shop - shop work (home: "+mate+"; scope: shop)\n- laptop-2 - far work (host: laptop-2; home: ~/fleet/laptop-2)\n")
	status := write(t, root, "state/cart-api.status", "working [at=1777777000]: Building the cart.\nworking [at=17777")
	write(t, root, "state/cart-api.busy-state", "state=busy ts=1777777100\n")
	write(t, root, "state/shop.status", "done [at=1777777000] [key=child-outcome-x-done]: Shop is ready.\n")
	write(t, root, "state/shop.meta", "kind=secondmate\n")
	write(t, root, "state/secondmate-summary-cache/laptop-2.json", `{"id":"laptop-2","home":"/x/laptop-2","generated_epoch":1777777000,"decisions_open":[{"id":"q1","summary":"Move the data…","reason":"Move the data now?","hold_age_days":2}]}`)
	write(t, mate, "state/shop-1.status", "blocked [at=1777777000]: VPN is down.\n")

	f := NewFirstmate([]config.Home{{Name: "first mate", Path: root}})
	f.now = func() time.Time { return time.Unix(1777778000, 0) }
	homes, changed, err := f.Read()
	if err != nil || !changed || len(homes) != 3 {
		t.Fatalf("homes %d, changed %v, err %v", len(homes), changed, err)
	}
	api := find(homes, "first mate", "cart-api")
	if api == nil || api.Title != "Cart API (v2)" || api.Section != "flight" || api.Purpose == "" || !api.Busy.On || api.Since == 0 {
		t.Fatalf("cart-api = %+v", api)
	}
	if len(api.Lines) != 1 {
		t.Fatalf("a half-written line must wait, got %d lines", len(api.Lines))
	}
	ui := find(homes, "first mate", "cart-ui")
	if ui.Hold != "Ship it (now)? ANSWER: 'ship' or 'wait'" || ui.HoldKind != "captain" || ui.HoldSet == 0 || len(ui.BlockedBy) != 1 {
		t.Fatalf("cart-ui = %+v", ui)
	}
	if p := find(homes, "first mate", "plain-hold"); p.Hold != "Keep the (old one" || p.HoldKind != "captain" {
		t.Fatalf("plain-hold = %+v", p)
	}
	if old := find(homes, "first mate", "old"); old.Section != "done" {
		t.Fatalf("old = %+v", old)
	}
	if find(homes, "first mate", "shop") != nil || find(homes, "shop", "shop-1") == nil {
		t.Fatal("a second mate must be a home, not a task")
	}
	var far *Home
	for _, h := range homes {
		if h.Name == "laptop-2" {
			far = h
		}
	}
	if far == nil || far.Path != "" || len(far.Remote) != 1 || far.Remote[0].Text != "Move the data now?" {
		t.Fatalf("remote home = %+v", far)
	}

	if _, changed, _ = f.Read(); changed {
		t.Error("nothing changed, but Read says so")
	}
	out, _ := os.OpenFile(status, os.O_APPEND|os.O_WRONLY, 0)
	out.WriteString("77200]: Testing the cart.\n")
	out.Close()
	homes, changed, _ = f.Read()
	if api = find(homes, "first mate", "cart-api"); !changed || len(api.Lines) != 2 || api.Lines[1].At != 1777777200 {
		t.Fatalf("appended line: changed %v, %+v", changed, api.Lines)
	}
	os.WriteFile(status, []byte("done [at=1777777300]: Built.\n"), 0o644)
	if homes, _, _ = f.Read(); len(find(homes, "first mate", "cart-api").Lines) != 1 {
		t.Error("a rewritten file must be read from its start")
	}
}

// A pipe, a folder, a link that leads out or a huge file in a home must not
// block the reader, leave the home or fill the memory.
func TestFirstmateReadsOnlyPlainFilesOfTheHome(t *testing.T) {
	root, out := t.TempDir(), t.TempDir()
	secret := write(t, out, "secret.status", "working [at=1777777000]: Secret.\n")
	write(t, out, "backlog.md", "- [ ] secret - Secret work\n")
	write(t, root, "state/ok.status", "working [at=1777777000]: Fine.\n")
	write(t, root, "state/dir.status/x", "")
	os.Symlink(secret, filepath.Join(root, "state/link.status"))
	os.Symlink(out, filepath.Join(root, "data"))
	os.Symlink("ok.status", filepath.Join(root, "state/alias.status"))
	pipe := filepath.Join(root, "state/pipe.status")
	if err := syscall.Mkfifo(pipe, 0o644); err != nil {
		t.Fatal(err)
	}
	write(t, root, "state/big.status", strings.Repeat("x", maxFile)+"\nworking [at=1777777000]: The end of a long file.\n")
	if x := backlog([]string{"## In flight", "- [ ] long - " + strings.Repeat("(", maxFile)}); len(x) != 1 || len(x[0].Title) > maxLine {
		t.Error("a huge backlog line is not cut")
	}
	write(t, root, "state/big.meta", "kind=ship\n"+strings.Repeat("x", maxFile))

	f := NewFirstmate([]config.Home{{Name: "main", Path: root}, {Name: "pipe", Path: pipe}})
	f.now = func() time.Time { return time.Unix(1777778000, 0) }
	type result struct {
		homes   []*Home
		changed bool
	}
	read := func() result {
		done := make(chan result, 1)
		go func() { h, c, _ := f.Read(); done <- result{h, c} }()
		select {
		case r := <-done:
			return r
		case <-time.After(10 * time.Second):
			t.Fatal("the reader hangs")
			return result{}
		}
	}
	got := read()
	for id, want := range map[string]int{"ok": 1, "alias": 1, "link": 0, "pipe": 0, "big": 1} {
		if x := find(got.homes, "main", id); x == nil || len(x.Lines) != want {
			t.Errorf("%s: %+v, want %d lines", id, x, want)
		}
	}
	if find(got.homes, "main", "secret") != nil || find(got.homes, "main", "big").Kind != "" || !got.homes[1].Down {
		t.Error("read more than the plain files of the home")
	}
	if read().changed {
		t.Error("nothing changed, but Read says so")
	}

	// A file swapped for a link after the first read is refused too.
	os.Remove(filepath.Join(root, "state/ok.status"))
	os.Symlink(secret, filepath.Join(root, "state/ok.status"))
	if x := find(read().homes, "main", "ok"); len(x.Lines) != 0 {
		t.Errorf("followed a swapped link: %+v", x.Lines)
	}

	// Much new text at once: only the end is read.
	big, _ := os.OpenFile(filepath.Join(root, "state/big.status"), os.O_APPEND|os.O_WRONLY, 0)
	big.WriteString("working [at=1777777100]: Skipped.\n" + strings.Repeat("y", maxFile) + "\nworking [at=1777777200]: Newest.\n")
	big.Close()
	if l := find(read().homes, "main", "big").Lines; len(l) != 2 || l[1].Text != "Newest." {
		t.Errorf("%d lines", len(l))
	}
}

func TestOldLinesAreForgotten(t *testing.T) {
	line := func(at int64, s string) words.Line {
		verb, rest, _ := strings.Cut(s, ":")
		verb, tag, _ := strings.Cut(verb, " ")
		l, ok := words.Parse(verb + " [at=" + strconv.FormatInt(at, 10) + "] " + tag + ":" + rest)
		if !ok {
			t.Fatal(s)
		}
		return l
	}
	lines := []words.Line{
		line(1, "needs-decision [key=a]: Old and open?"), line(2, "needs-decision [key=b]: Old and closed?"),
		line(3, "resolved [key=b]: Yes."), line(4, "working: Old."), line(5, "blocked: The state before the week."),
		line(100, "working: New."), line(101, "done: New too."),
	}
	var got []int64
	for _, l := range retainLines(lines, 50) {
		got = append(got, l.At)
	}
	if !slices.Equal(got, []int64{1, 5, 100, 101}) {
		t.Errorf("kept %v", got)
	}
	if got := retainLines(lines[:5], 50); len(got) != 2 || len(words.OpenDecisions(got)) != 1 {
		t.Errorf("an idle task keeps its question and its last state: %+v", got)
	}
}

func TestFrictionStateIsOneOfFour(t *testing.T) {
	head := "| Friction | Count | Fix | State |\n|---|---|---|---|\n"
	for cell, want := range map[string]string{"Wait": "wait", "done": "done", "is fixed": "done", `"><img src=x onerror=alert(1)>`: "run"} {
		if got := Frictions(strings.Split(head+"| x | 1 | a fix | "+cell+" |", "\n")); len(got) != 1 || got[0].State != want {
			t.Errorf("%s: %+v, want %s", cell, got, want)
		}
	}
}

func TestFirstmateMissingHome(t *testing.T) {
	homes, _, err := NewFirstmate([]config.Home{{Name: "gone", Path: filepath.Join(t.TempDir(), "no")}}).Read()
	if err == nil || len(homes) != 1 || !homes[0].Down {
		t.Fatalf("homes %+v, err %v", homes, err)
	}
}

const ompJSON = `{"reports":[
 {"provider":"anthropic","metadata":{"email":"studio@example.com"},
  "limits":[{"window":{"resetsAt":1777777000000},"amount":{"remainingFraction":0.9}},
            {"window":{"resetsAt":1777999000000},"amount":{"remainingFraction":0.104}},
            {"scope":{"tier":"big"},"window":{"resetsAt":1},"amount":{"remainingFraction":0.01}}],
  "resetCredits":{"availableCount":3,"credits":[
   {"remainingCount":2,"expiresAt":"2026-06-20T00:00:00Z"},{"remainingCount":1,"expiresAt":"2026-06-10T00:00:00Z"},{"remainingCount":0,"expiresAt":"2026-06-01T00:00:00Z"}]}},
 {"provider":"anthropic","metadata":{"email":"work@example.com"},"limits":[],"resetCredits":{"availableCount":0}},
 {"provider":"openai-codex","metadata":{"email":"studio@example.com"},"limits":[{"window":{"resetsAt":1777777000000},"amount":{"remainingFraction":0.4}}]}]}`

const axiJSON = `{"providers":[
 {"provider":"claude","windows":[{"kind":"week","percentRemaining":55}]},
 {"provider":"grok","windows":[{"kind":"model","percentRemaining":2},{"kind":"week","percentRemaining":80,"resetsAt":"2026-06-10T00:00:00Z"}],"resetBank":{"available":1}},
 {"provider":"off","windows":[]}]}`

func TestQuotaMerge(t *testing.T) {
	omp, err := parseOmp([]byte(ompJSON))
	if err != nil {
		t.Fatal(err)
	}
	axi, err := parseAxi([]byte(axiJSON))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]model.Account{}
	for _, a := range merge(omp, axi, QuotaOptions{Names: map[string]string{"work@example.com": "office"}}) {
		got[a.Name] = a
	}
	if len(got) != 4 {
		t.Fatalf("accounts: %+v", got)
	}
	s := got["studio"]
	if s.Left != 10 || s.Refill != 1777999000 || s.Resets != 3 || s.Expiring != 1 || time.Unix(s.Expires, 0).UTC().Day() != 10 {
		t.Errorf("studio keeps its tightest window and its next expiry: %+v", s)
	}
	if o, ok := got["office"]; !ok || o.Known {
		t.Errorf("an account without limits is unknown, not empty: %+v", o)
	}
	if g := got["grok"]; g.Left != 80 || g.Resets != 1 {
		t.Errorf("grok: %+v", g)
	}
	if hidden := merge(omp, axi, QuotaOptions{Hide: []string{"claude", "grok"}}); len(hidden) != 1 {
		t.Errorf("hide: %+v", hidden)
	}
	if _, err := parseOmp([]byte("not json")); err == nil {
		t.Error("broken answer accepted")
	}
}

// A login that can not be renewed: its old numbers are worth nothing. A login of
// the same person that works again takes its place.
func TestQuotaOfALoginThatExpired(t *testing.T) {
	report := func(id int, who string) string {
		return fmt.Sprintf(`{"provider":"anthropic","metadata":{"credentialId":%d,"email":"%s@example.com"},"limits":[{"amount":{"remainingFraction":0.5}}],"resetCredits":{"availableCount":1}}`, id, who)
	}
	omp, err := parseOmp([]byte(`{"reports":[` + report(1, "old") + `,` + report(3, "back") + `],"disabledCredentials":[
	 {"id":1,"provider":"anthropic","email":"old@example.com"},{"id":2,"provider":"anthropic","email":"back@example.com"},{"id":4,"provider":"anthropic","email":"quiet@example.com"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]model.Account{}
	for _, a := range merge(omp, nil, QuotaOptions{}) {
		got[a.Name] = a
	}
	if len(got) != 3 || !got["old"].NoLogin || got["old"].Known || got["old"].Resets != 0 || !got["quiet"].NoLogin || got["claude"].Left != 50 {
		t.Errorf("%+v", got)
	}
}

// The session and the week stay apart, in the answers of both tools.
func TestQuotaKeepsTheLimitsApart(t *testing.T) {
	const at = 1777777000
	omp := func(limits string) string {
		return `{"reports":[{"provider":"anthropic","metadata":{"email":"a@example.com"},"limits":[` + limits + `]}]}`
	}
	axi := func(windows string) string {
		return `{"providers":[{"provider":"claude","windows":[` + windows + `]}]}`
	}
	limit := func(id string, ms int64, left float64, tier string) string {
		return fmt.Sprintf(`{"scope":{"tier":%q},"window":{"id":%q,"durationMs":%d,"resetsAt":%d},"amount":{"remainingFraction":%g}}`, tier, id, ms, int64(at)*1000, left)
	}
	window := func(id, kind string, left int) string {
		return fmt.Sprintf(`{"id":%q,"kind":%q,"percentRemaining":%d,"resetsAt":%q}`, id, kind, left, time.Unix(at, 0).UTC().Format(time.RFC3339))
	}
	const hours, days = 5 * 3600 * 1000, 7 * 86400 * 1000
	is := func(left int) *model.Limit { return &model.Limit{Left: left, Refill: at} }
	for _, c := range []struct {
		name          string
		parse         func([]byte) ([]account, error)
		json          string
		session, week *model.Limit
		left          int
	}{
		{"both", parseOmp, omp(limit("5h", hours, .96, "") + "," + limit("7d", days, .18, "")), is(96), is(18), 18},
		{"both without a length", parseOmp, omp(limit("5h", 0, .2, "") + "," + limit("7d", 0, .4, "")), is(20), is(40), 20},
		{"week only", parseOmp, omp(limit("1w", days, .8, "")), nil, is(80), 80},
		{"the week is missing", parseOmp, omp(limit("5h", hours, .7, "") + `,{"window":{"id":"7d","durationMs":604800000},"amount":{}}`), is(70), nil, 70},
		{"one model", parseOmp, omp(limit("5h", hours, .9, "") + "," + limit("7d", days, .6, "") + "," + limit("7d", days, .03, "big")), is(90), is(60), 60},
		{"nothing was used", parseOmp, omp(limit("5h", hours, 1, "") + "," + limit("7d", days, .5, "")), &model.Limit{Left: 100}, is(50), 50},
		{"a month", parseOmp, omp(limit("5h", hours, .9, "") + "," + limit("30d", 30*days/7, .05, "")), is(90), nil, 5},
		{"axi, both", parseAxi, axi(window("five_hour", "session", 33) + "," + window("seven_day", "weekly", 44)), is(33), is(44), 33},
		{"axi, week only", parseAxi, axi(window("weekly", "weekly", 44)), nil, is(44), 44},
		{"axi, one model", parseAxi, axi(window("seven_day", "weekly", 44) + "," + window("model:big", "model", 1)), nil, is(44), 44},
		{"axi, one kind of work", parseAxi, axi(window("weekly", "weekly", 44) + "," + window("code_review_weekly", "weekly", 2)), nil, is(44), 44},
	} {
		acc, err := c.parse([]byte(c.json))
		if err != nil || len(acc) != 1 {
			t.Fatalf("%s: %v, %v", c.name, acc, err)
		}
		if a := acc[0]; !reflect.DeepEqual(a.Session, c.session) || !reflect.DeepEqual(a.Week, c.week) || a.Left != c.left || !a.Known {
			t.Errorf("%s: session %+v, week %+v, left %d", c.name, a.Session, a.Week, a.Left)
		}
	}
}

func TestQuotaWithOneTool(t *testing.T) {
	o := QuotaOptions{Omp: []string{"quarterdeck-no-such-tool"}, Axi: []string{"echo", axiJSON}, Timeout: 5 * time.Second}
	acc, _, err := Quota(context.Background(), o)
	if err != nil || len(acc) != 2 {
		t.Fatalf("%+v, %v", acc, err)
	}
	o.Axi = o.Omp
	if _, _, err := Quota(context.Background(), o); !errors.Is(err, ErrMissing) {
		t.Fatalf("no tool at all: %v", err)
	}
}

func TestParseRex(t *testing.T) {
	b, err := parseRex([]byte(`{"blocks":[{"block":"b1","state":"working","task":"fm-cart","title":"Cart","updated":"2026-06-01T10:00:00Z"}]}`))
	if err != nil || len(b) != 1 || b[0].ID != "b1" || b[0].Updated.IsZero() {
		t.Fatalf("%+v, %v", b, err)
	}
	if b, err := parseRex([]byte(`{"blocks":{}}`)); err != nil || b != nil {
		t.Fatalf("empty list: %+v, %v", b, err)
	}
}

func TestParseBoards(t *testing.T) {
	got := parseBoards("sessions[3]{file,status,url,pending,listener}:\n" +
		"  \"/work/a, b.html\",open,\"http://127.0.0.1:4387/s/1\",2,none\n" +
		"  /work/c.html,open,http://127.0.0.1:4387/s/2,0,poll\n" +
		"  /work/d.html,open,javascript:alert(1),1,none\nhelp[1]:\n  Run something\n")
	if len(got) != 2 || got[0].File != "/work/a, b.html" || got[0].Pending != 2 || got[0].Listening || !got[1].Listening {
		t.Fatalf("%+v", got)
	}
}

func TestFrictions(t *testing.T) {
	got := Frictions(strings.Split("# Log\n\n| Friction | Count (week) | Root cause | Fix | Result |\n|---|---|---|---|---|\n"+
		"| Slow tests | 4 | no cache | add a cache | fixed, no new case |\n| VPN | 12 times | sleep | asked: keep it awake? | |\n| Login | 7 | token | rotate | waits for ops |\n", "\n"))
	if len(got) != 3 || got[0].Name != "VPN" || got[0].Count != 12 || got[0].State != model.You ||
		got[1].State != model.Wait || got[2].State != model.Done || got[2].Why != "no cache" {
		t.Fatalf("%+v", got)
	}
}

// A status file that grows without end must not fill the memory, and an old
// question must survive that.
func TestStatusLinesAreCapped(t *testing.T) {
	root := t.TempDir()
	now := int64(1777778000)
	var noisy strings.Builder
	for i := range maxLines + 500 {
		noisy.WriteString("working [at=" + strconv.FormatInt(now-90000+int64(i), 10) + "]: Step.\n")
	}
	write(t, root, "state/noisy.status", noisy.String())
	write(t, root, "state/old.status", "needs-decision [at="+strconv.FormatInt(now-99000, 10)+"]: Keep the old page?\n")
	f := NewFirstmate([]config.Home{{Name: "main", Path: root}})
	f.now = func() time.Time { return time.Unix(now, 0) }
	homes, changed, err := f.Read()
	if err != nil || !changed {
		t.Fatal(changed, err)
	}
	n := find(homes, "main", "noisy").Lines
	if len(n) > maxLines*9/10+1 || len(n) < maxLines*8/10 || n[len(n)-1].At != now-90000+maxLines+499 {
		t.Errorf("%d lines", len(n))
	}
	if l := find(homes, "main", "old").Lines; len(l) != 1 {
		t.Errorf("the open question is gone: %v", l)
	}
	if _, changed, _ = f.Read(); changed {
		t.Error("nothing changed, but Read says so")
	}
}
