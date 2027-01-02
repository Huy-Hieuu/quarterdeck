//go:build darwin || linux

package main

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
	"unicode"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
)

// The test binary is quarterdeck itself when a test starts it.
func TestMain(m *testing.M) {
	if pid := os.Getenv("QUARTERDECK_TEST_PID"); pid != "" {
		os.WriteFile(pid, []byte(strconv.Itoa(os.Getpid())), 0o600)
		main()
		return
	}
	os.Exit(m.Run())
}

// place is a home folder of its own with a config, a fleet and false tools.
type place struct {
	*testing.T
	dir string
	env []string
}

const tools = `#!/bin/sh
cat > "$HOME/clip"
`

func newPlace(t *testing.T, config map[string]any) *place {
	t.Helper()
	p := &place{T: t, dir: t.TempDir()}
	// Most tests are about a fleet that names no matters: it has to work as it always did, also in the demo.
	p.env = []string{"HOME=" + p.dir, "PATH=" + filepath.Join(p.dir, "bin") + ":/usr/bin:/bin:/usr/sbin:/sbin", "TERM=xterm-256color", "DISPLAY=:99",
		"QUARTERDECK_TEST_PID=" + filepath.Join(p.dir, "pid"), "GORACE=halt_on_error=1", demoEnv + "=cards"}
	for _, n := range []string{"pbcopy", "xclip"} {
		p.write("bin/"+n, tools)
		os.Chmod(filepath.Join(p.dir, "bin", n), 0o700)
	}
	c := map[string]any{"rex": map[string]any{"off": true}, "quota": map[string]any{"off": true}, "lavish": map[string]any{"off": true},
		"firstmate_homes": []map[string]string{{"name": "first mate", "path": filepath.Join(p.dir, "fleet")}}}
	for k, v := range config {
		c[k] = v
	}
	b, _ := json.Marshal(c)
	p.write(".config/quarterdeck/config.json", string(b))
	return p
}

func (p *place) write(name, text string) {
	p.Helper()
	path := filepath.Join(p.dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		p.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		p.Fatal(err)
	}
}

func (p *place) read(name string) string {
	b, _ := os.ReadFile(filepath.Join(p.dir, name))
	return string(b)
}

// fleet has two decisions with options and one task that is stuck.
func (p *place) fleet() {
	now := time.Now().Unix()
	p.write("fleet/data/backlog.md", "## In flight\n"+
		"- [ ] cart - Cart page (hold: Ship the cart? ANSWER: 'ship it' or 'wait') (hold-kind: captain)\n  Captain hold set: "+time.Unix(now-3600, 0).UTC().Format(time.RFC3339)+"\n"+
		"- [ ] shop - Shop page (hold: Open the shop? ANSWER: 'open it' or 'not yet') (hold-kind: captain)\n  Captain hold set: "+time.Unix(now-7200, 0).UTC().Format(time.RFC3339)+"\n")
	p.write("fleet/state/pay.status", fmt.Sprintf("blocked [at=%d]: The bank does not answer.\n", now-600))
}

func (p *place) command(args ...string) *exec.Cmd {
	c := exec.Command(os.Args[0], args...)
	c.Env = p.env
	return c
}

func (p *place) run(args ...string) (out, errs string, ok bool) {
	c := p.command(args...)
	var o, e strings.Builder
	c.Stdout, c.Stderr = &o, &e
	err := c.Run()
	return o.String(), e.String(), err == nil
}

// serve starts a server and returns its address.
func (p *place) serve() string {
	p.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		p.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	c := p.command("serve", "--port", strconv.Itoa(port))
	c.Stderr = os.Stderr
	if err := c.Start(); err != nil {
		p.Fatal(err)
	}
	p.Cleanup(func() { c.Process.Signal(syscall.SIGTERM); c.Wait() })
	at := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	for range 1500 {
		if c, err := net.Dial("tcp", at); err == nil {
			c.Close()
			if strings.Contains(p.read(".local/state/quarterdeck/owner.json"), at) {
				return at
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	p.Fatal("the server does not start")
	return ""
}

// clean fails when a text has anything a terminal could read as a command.
func clean(t *testing.T, what, s string) {
	t.Helper()
	for _, r := range s {
		if r != '\n' && !unicode.IsGraphic(r) {
			t.Errorf("%s has %U:\n%q", what, r, s)
			return
		}
	}
}

func TestOverview(t *testing.T) {
	p := newPlace(t, nil)
	for _, lang := range []string{"en", "vi"} {
		for _, cols := range []int{40, 80, 120} {
			p.env = append(p.env, "COLUMNS="+strconv.Itoa(cols))
			out, errs, ok := p.run("--demo", "--lang", lang)
			clean(t, "overview", out)
			rows := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
			if !ok || errs != "" || len(rows) > 28 { // it fits on one screen
				t.Errorf("%s %d: %d rows, ok %v, %s\n%s", lang, cols, len(rows), ok, errs, out)
			}
			for _, r := range rows {
				if n := cell.Width(r); n > cols {
					t.Errorf("%s %d: a row of %d cells: %q", lang, cols, n, r)
				}
			}
			for _, want := range map[string][]string{"en": {"Today, ", "▲ 1 reset expires Sun", "▲ login: spare has ended", "Decide now", " 1 Send the offer to Dana?", "1 more, run quarterdeck --all", "Do now", "✕ Check Refunds: waits for bank"},
				"vi": {"Hôm nay, ", "▲ 1 reset hết hạn CN", "▲ đăng nhập: spare đã hết hạn", "Cần quyết định", " 1 Gửi báo giá cho Dana?", "còn 1, chạy quarterdeck --all", "Cần làm", "✕ Kiểm tra Refunds: chờ bank"}}[lang] {
				if !strings.Contains(out, want) {
					t.Errorf("%s %d: no %q in\n%s", lang, cols, want, out)
				}
			}
		}
	}
	if _, err := os.Stat(filepath.Join(p.dir, ".local")); err == nil {
		t.Error("the demo writes to the state folder")
	}
}

func TestShow(t *testing.T) {
	p := newPlace(t, nil)
	out, _, ok := p.run("show", "2", "--demo")
	if !ok || !strings.HasPrefix(out, "Storage · Backups\nSwitch the backups to the new storage on PROD?\n") || !strings.Contains(out, "\n    Recommended\n") || !strings.Contains(out, "\nhttps://git.example.com/data/pull/91\n") {
		t.Errorf("ok %v\n%s", ok, out)
	}
	for args, want := range map[string]string{"show 99 --demo": "There is no question 99. 7 wait for you.", "show": "give the number", "show x": `"x" is not a number`,
		"fly": `unknown command "fly"`, "--fly": "not defined", "show 1 2": `unexpected argument "2"`, "watch --demo": "needs a terminal"} {
		out, errs, ok := p.run(strings.Fields(args)...)
		if ok || out != "" || !strings.Contains(errs, want) {
			t.Errorf("%s: ok %v, %q, %q", args, ok, out, errs)
		}
	}
	for _, args := range []string{"help", "--help", "-h", "watch --help"} {
		if out, _, ok := p.run(strings.Fields(args)...); !ok || !strings.Contains(out, "quarterdeck show <n>") {
			t.Errorf("%s: %v %q", args, ok, out)
		}
	}
}

func TestEmptyFleet(t *testing.T) {
	p := newPlace(t, map[string]any{"firstmate_homes": []string{}})
	for args, want := range map[string]string{"": "No question waits for you", "--all": "No quota data yet"} {
		out, _, ok := p.run(strings.Fields(args)...)
		if !ok || !strings.Contains(out, want) || !strings.Contains(out, "No agents yet") {
			t.Errorf("%q: ok %v\n%s", args, ok, out)
		}
	}
}

func TestMissingConfigIsSaid(t *testing.T) {
	p := newPlace(t, nil)
	p.env = append(p.env, "QUARTERDECK_CONFIG="+filepath.Join(p.dir, "none.json"))
	if _, errs, ok := p.run(); ok || !strings.Contains(errs, "none.json") {
		t.Errorf("ok %v, %q", ok, errs)
	}
	p.write("other.json", `{"lang":"vi","firstmate_homes":[],"rex":{"off":true},"quota":{"off":true},"lavish":{"off":true}}`)
	p.env = append(p.env, "QUARTERDECK_CONFIG="+filepath.Join(p.dir, "other.json"))
	if out, _, ok := p.run(); !ok || !strings.Contains(out, "Không có câu hỏi nào chờ bạn") {
		t.Errorf("ok %v\n%s", ok, out)
	}
}

// hostile is a record that tries to clear the screen, set the title, write
// the clipboard, turn the text around and look like more rows.
const hostile = "\x1b[2J\x1b]0;owned\x07\x1b]52;c;b3duZWQ=\x1b\\\u009b31mSafe\u202e?\u200b \x1b[999;1HNext\x7f\x08\r"

func (p *place) hostileFleet() {
	now := time.Now().Unix()
	p.write("fleet/data/backlog.md", "## In flight\n- [ ] cart - Cart"+hostile+" (hold: Ship"+hostile+" it? ANSWER: 'yes"+hostile+"' or 'no"+hostile+"') (hold-kind: captain)\n")
	p.write("fleet/state/pay.status", fmt.Sprintf("blocked [at=%d]: The bank%s does not answer.\n", now-600, hostile))
	p.write("fleet/state/ask.status", fmt.Sprintf("needs-decision [at=%d]: Is%s number one fine?\n", now-500, hostile))
	p.write("fleet/state/run.status", fmt.Sprintf("working [at=%d]: Building%s it.\n", now-400, hostile))
}

func TestRecordsCannotCommandTheTerminal(t *testing.T) {
	p := newPlace(t, nil)
	p.hostileFleet()
	for _, args := range [][]string{{}, {"--all"}, {"show", "1"}, {"--json"}, {"snapshot"}, {"show", "1", "--json"}} {
		out, errs, ok := p.run(args...)
		clean(t, fmt.Sprint(args), out)
		if !ok || !strings.Contains(out, "Safe") || strings.Contains(out, "owned") && !strings.Contains(out, `"`) {
			t.Errorf("%v: ok %v %s\n%s", args, ok, errs, out)
		}
		if strings.Contains(strings.Join(args, " "), "json") {
			if v := (any)(nil); json.Unmarshal([]byte(out), &v) != nil {
				t.Errorf("%v is not JSON", args)
			}
		}
	}
	s := terminal(t, 100, 40, p.env, "watch")
	s.see("Safe", "1 waiting for you", "stuck")
	s.press("/i") // what the agents ask each other is only a note
	s.see("number one fine?")
	s.press("\x1b")
	s.see("yesSafe? Next")
	s.press("\x1b[B\x1b[B1")
	s.see("Copied")
	s.press("\x03")
	s.back("0")
	clean(t, "the clipboard", p.read("clip"))
}

func TestColourOnlyOnATerminal(t *testing.T) {
	p := newPlace(t, nil)
	for env, want := range map[string]bool{"A=1": true, "NO_COLOR=1": false, "TERM=dumb": false} {
		s := terminal(t, 90, 30, append(p.env, env), "--demo")
		s.see("Refunds", "status 0")
		s.back("0")
		s.mu.Lock()
		if got := s.vt.coloured; got != want {
			t.Errorf("%s: colour %v", env, got)
		}
		s.mu.Unlock()
	}
}

// The answer of the default command must not wait for a slow source when a
// server already has one.
func TestTheSnapshotOfAServerIsUsed(t *testing.T) {
	p := newPlace(t, map[string]any{"quota": map[string]any{"omp_usage": []string{"sleep", "20"}, "quota_axi": []string{"sleep", "20"}}})
	p.fleet()
	p.serve()
	start := time.Now()
	out, errs, ok := p.run("--all")
	if took := time.Since(start); !ok || took > 5*time.Second {
		t.Errorf("%v, ok %v, %s", took, ok, errs)
	}
	if !strings.Contains(out, "2 waiting for you") || !strings.Contains(out, "Quota not read yet") {
		t.Errorf("\n%s", out)
	}
	if _, errs, ok := p.run("serve", "--port", "1"); ok || !strings.Contains(errs, "already runs on http://127.0.0.1:") {
		t.Errorf("a second server: ok %v, %q", ok, errs)
	}
}

func TestASnapshotIsUsedOnlyWhileItIsNew(t *testing.T) {
	p := newPlace(t, nil)
	p.fleet()
	if out, _, _ := p.run("--all"); !strings.Contains(out, "2 waiting for you") {
		t.Fatalf("\n%s", out)
	}
	os.RemoveAll(filepath.Join(p.dir, "fleet/data"))
	if out, _, _ := p.run("--all"); !strings.Contains(out, "2 waiting for you") {
		t.Errorf("a call a moment later reads everything again:\n%s", out)
	}
	const file = ".local/state/quarterdeck/snapshot.json"
	change := func(f func(*model.Snapshot)) {
		s := &model.Snapshot{}
		if err := json.Unmarshal([]byte(p.read(file)), s); err != nil {
			t.Fatal(err)
		}
		f(s)
		b, _ := json.Marshal(s)
		p.write(file, string(b))
	}
	change(func(s *model.Snapshot) { s.Now -= 70 })
	if out, _, _ := p.run("--all"); !strings.Contains(out, "2 waiting for you") || !strings.Contains(out, "1 min ago") {
		t.Errorf("the age is missing:\n%s", out)
	}
	change(func(s *model.Snapshot) { s.Now -= 70 })
	if out, _, _ := p.run("--all"); !strings.Contains(out, "Nothing waits for you") {
		t.Errorf("an old snapshot is still used:\n%s", out)
	}
	p.fleet()
	change(func(s *model.Snapshot) { s.Config = "other" })
	if out, _, _ := p.run("--all"); !strings.Contains(out, "2 waiting for you") {
		t.Errorf("the snapshot of another config is used:\n%s", out)
	}
}

func TestProgress(t *testing.T) {
	p := newPlace(t, map[string]any{"quota": map[string]any{"omp_usage": []string{"sleep", "1"}, "quota_axi": []string{"sleep", "1"}}})
	p.fleet()
	s := terminal(t, 60, 40, p.env)
	s.see("Reading quota")
	s.see("Ship the cart?")
	if strings.Contains(s.text(), "Reading") {
		t.Errorf("the progress line stays:\n%s", s.text())
	}
	s.back("0")
}
