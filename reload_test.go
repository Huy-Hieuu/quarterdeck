//go:build darwin || linux

package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// installed starts watch through a link, the way a daily tool is installed.
// next puts another file behind that link.
func (p *place) installed(cols, rows int, args ...string) (s *session, next func(path string)) {
	p.Helper()
	link := filepath.Join(p.dir, "bin", "qd")
	next = func(path string) {
		p.Helper()
		os.Remove(link)
		if err := os.Symlink(path, link); err != nil {
			p.Fatal(err)
		}
	}
	next(os.Args[0])
	return terminalOf(p.T, link, cols, rows, p.env, append([]string{"watch"}, args...)...), next
}

// build is another file with the same program.
func (p *place) build() string {
	p.Helper()
	b, err := os.ReadFile(os.Args[0])
	if err != nil {
		p.Fatal(err)
	}
	path := filepath.Join(p.dir, "build-"+strconv.FormatInt(time.Now().UnixNano(), 36))
	if err := os.WriteFile(path, b, 0o700); err != nil {
		p.Fatal(err)
	}
	return path
}

func (s *session) process() string {
	b, _ := os.ReadFile(s.pid)
	return string(b)
}

// restarted waits until the program has started again in the same process.
func (s *session) restarted(pid string) {
	s.Helper()
	s.until("a new start in process "+pid, func(string) bool { return s.process() == pid })
}

func TestReloadReadsAgain(t *testing.T) {
	quota := func(left int) string {
		return `#!/bin/sh
echo "$@" >> "$HOME/asked"
echo '{"generatedAt":"2030-01-01T00:00:00Z","providers":[{"provider":"codex","state":{"status":"fresh"},"windows":[{"id":"w","label":"Weekly","percentRemaining":` + strconv.Itoa(left) + `,"windowSeconds":604800}]}]}'
`
	}
	p := newPlace(t, map[string]any{"quota": map[string]any{"every_seconds": 3600}})
	tool := func(left int) {
		p.write("bin/quota-axi", quota(left))
		os.Chmod(filepath.Join(p.dir, "bin", "quota-axi"), 0o700)
	}
	tool(81)
	p.fleet()
	s, _ := p.installed(150, 36) // with the quota beside the chat
	s.see("Ship the cart?", "81%")
	pid := s.process()
	os.Remove(s.pid)
	tool(44)
	s.press("/r")
	s.see("44%", "checked "+time.Now().Format("15:"))
	if s.process() != "" {
		t.Error("the program started again without a reason")
	}
	asked := strings.Split(strings.TrimSpace(p.read("asked")), "\n")
	if len(asked) != 2 || !strings.Contains(asked[0], "--max-age") || strings.Contains(asked[1], "--max-age") {
		t.Errorf("quota-axi was asked with %q", asked)
	}

	// The settings changed: they are read by a new start.
	c := p.read(".config/quarterdeck/config.json")
	p.write(".config/quarterdeck/config.json", strings.Replace(c, "{", `{"lang":"vi",`, 1))
	s.press("/r")
	s.see("2 chờ bạn", "44%")
	s.restarted(pid)
	s.until("all is read", func(t string) bool { return !strings.Contains(t, "đang tải lại") })

	p.write(".config/quarterdeck/config.json", `{"lang":7}`)
	s.press("/r")
	s.see("Cấu hình mới có lỗi", "lang", "2 chờ bạn")
	s.press("\x03")
	s.back("0")
}

func TestReloadStartsTheNewProgram(t *testing.T) {
	p := newPlace(t, deliver(1))
	p.fleet()
	s, next := p.installed(130, 36)
	s.open("Ship the cart?", "1 / 2")
	pid := s.process()
	s.press("\x1b[B")
	s.open("Open the shop?", "2 / 2")
	s.press("half a rr thought\x1b[D\x1b[D")
	s.see("┃ half a rr thought")

	next(p.build())
	os.Remove(s.pid)
	s.press("\x1b[I") // back in this window: it looks at the disk
	s.see("new version · /r")
	s.press("r") // in the box it is a letter
	s.see("half a rr thougrht")
	if s.process() != "" {
		t.Fatal("a letter in the box started the program again")
	}
	s.click("new version · /r")
	s.restarted(pid)
	s.open("Open the shop?", "2 / 2")
	s.see("┃ half a rr thougrht", "checked "+time.Now().Format("15:"))
	s.press("!") // the cursor is where it was
	s.see("thougr!ht")
	if strings.Contains(s.text(), "new version") {
		t.Errorf("it still runs the old one:\n%s", s.text())
	}

	// A reply in its undo time goes out before the new start, and once.
	s.press("\x1b") // out of the box: a digit is a choice again
	time.Sleep(700 * time.Millisecond)
	s.press("1")
	s.see("1 waiting for you")
	next(p.build())
	os.Remove(s.pid)
	s.press("/r")
	s.see("reloading")
	s.restarted(pid)
	s.until("the reply is out", func(string) bool { return strings.Contains(p.read("sent"), "open it") })
	s.see("1 waiting for you")
	if n := strings.Count(p.read("sent"), "open it"); n != 1 {
		t.Errorf("sent %d times", n)
	}
	s.press("\x03")
	s.back("0")
}

func TestReloadStaysWhenTheNewProgramIsBroken(t *testing.T) {
	p := newPlace(t, nil)
	p.fleet()
	s, next := p.installed(130, 36)
	s.open("Ship the cart?", "1 / 2")
	os.Remove(s.pid)
	p.write("broken", "#!/bin/sh\necho 'the library is missing'\nexit 3\n")
	os.Chmod(filepath.Join(p.dir, "broken"), 0o700)
	next(filepath.Join(p.dir, "broken"))
	s.press("/r")
	s.see("The new version does not start", "the library is missing", "Ship the cart?")
	p.write("noise", "not a program")
	next(filepath.Join(p.dir, "noise"))
	time.Sleep(200 * time.Millisecond)
	s.press("/r")
	s.see("permission denied")
	if s.process() != "" {
		t.Error("something started")
	}
	s.press("\x1b[B")
	s.open("Open the shop?", "2 / 2")
	s.press("\x03")
	s.back("0")
}

// A watch beside "serve" is a guest: the other process reads.
func TestReloadBesideServe(t *testing.T) {
	p := newPlace(t, nil)
	p.fleet()
	p.serve()
	s, next := p.installed(130, 36)
	s.open("Ship the cart?", "1 / 2")
	pid := s.process()
	s.press("/r")
	s.see("checked " + time.Now().Format("15:"))
	next(p.build())
	os.Remove(s.pid)
	s.press("/r")
	s.restarted(pid)
	s.see("Ship the cart?", "checked "+time.Now().Format("15:"))
	c := p.read(".config/quarterdeck/config.json")
	p.write(".config/quarterdeck/config.json", strings.Replace(c, "first mate", "second mate", 1))
	s.press("/r")
	s.see("Another open quarterdeck has an old version or config")
	s.press("\x03")
	s.back("0")
}

// The same file with other words in it is not another config.
func TestReloadAfterTheConfigChanged(t *testing.T) {
	p := newPlace(t, nil)
	p.fleet()
	one, _ := p.installed(130, 36)
	one.see("first mate · waited 1 h")
	c := p.read(".config/quarterdeck/config.json")
	p.write(".config/quarterdeck/config.json", strings.Replace(c, "first mate", "second mate", 1))
	two := terminal(t, 130, 36, p.env, "watch")
	two.see("first mate · waited 1 h") // the first one still reads for both
	one.press("/r")
	one.see("second mate · waited 1 h")
	two.see("second mate · waited 1 h")
	two.press("/r")
	two.see("checked " + time.Now().Format("15:"))

	// A key of a later version is named, and nothing stops.
	p.write(".config/quarterdeck/config.json", strings.Replace(c, "{", `{"later_key":[1],`, 1))
	one.until("all is read", func(t string) bool { return !strings.Contains(t, "reloading") })
	one.press("/r")
	one.see("first mate · waited 1 h", "later_key")
	if out, errs, ok := p.run("--all"); !ok || !strings.Contains(out, "2 waiting for you") || !strings.Contains(errs, "later_key") {
		t.Errorf("%v\n%s\n%s", ok, out, errs)
	}
	for _, s := range []*session{one, two} {
		s.press("\x03")
		s.back("0")
	}
}
