//go:build darwin || linux

package main

import (
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestWatchKeys(t *testing.T) {
	p := newPlace(t, nil)
	s := terminal(t, 130, 40, p.env, "watch", "--demo")
	s.see("› Switch the backups", "Quota", "q quit (q opens quota on the web page)")
	s.press("j")
	s.see("› Send the offer to Dana?")
	s.press("\x1b[A")
	s.see("› Switch the backups")
	s.press("1")
	s.see("Copied: switch. Paste it to data", "✓ Chosen: switch", "› Send the offer to Dana?", "4 waiting for you")
	if got := p.read("clip"); got != "switch" {
		t.Errorf("copied %q", got)
	}
	s.press("z")
	s.see("Undone", "› Switch the backups", "5 waiting for you")

	// The same digit twice in a row answers one question, not two.
	s.press("1")
	s.press("1")
	s.see("4 waiting for you")
	time.Sleep(300 * time.Millisecond)
	if !strings.Contains(s.text(), "4 waiting for you") {
		t.Errorf("a double press answered two questions:\n%s", s.text())
	}
	time.Sleep(600 * time.Millisecond)

	s.press("2") // needs a value first
	s.see("Reply:")
	s.press("June 3\x7f4\r")
	s.see("Copied: ", "June 4", "3 waiting for you")
	if got := p.read("clip"); !strings.HasSuffix(got, " June 4") {
		t.Errorf("copied %q", got)
	}

	s.press("/")
	s.see("Ask:")
	s.press("what is it for")
	s.press("\r")
	s.see("? what is it for", "from ")
	s.press("/")
	s.press("\x1b[200~start\nnow, 1 j q\x1b[201~")
	s.see("Ask: start now, 1 j q")
	s.press("\r")
	s.see("Enter: use it as your reply")
	s.press("\x1b")
	s.see("Type, then Enter")
	s.press("\x1b")
	s.see("q quit")
	s.press("\x1b[200~q1\x1b[201~") // a paste outside the field does nothing
	s.press("q")
	s.back("0")
}

func TestWatchFitsEverySize(t *testing.T) {
	p := newPlace(t, nil)
	s := terminal(t, 40, 24, p.env, "watch", "--demo", "--lang", "vi")
	s.see("› Switch the backups to the new storage", "5 đợi bạn", "q thoát")
	s.press("j")
	s.see("› Send the offer")
	for _, size := range [][2]int{{120, 40}, {80, 10}, {40, 4}, {20, 2}, {10, 1}, {200, 60}, {60, 24}} {
		s.resize(size[0], size[1])
		if size[1] >= 10 {
			s.see("Send the offer", "5 đợi bạn", "q thoát")
		}
		time.Sleep(60 * time.Millisecond)
	}
	s.press("\x1b[6~\x1b[6~")
	s.see("codex")
	s.press("q")
	s.back("0")
}

// However it ends, the terminal is as before.
func TestWatchRestoresTheTerminal(t *testing.T) {
	p := newPlace(t, nil)
	for name, end := range map[string]struct {
		do     func(*session)
		status string
		says   string
	}{
		"ctrl-c":  {func(s *session) { s.press("\x03") }, "0", ""},
		"sigint":  {func(s *session) { s.signal(syscall.SIGINT) }, "0", ""},
		"sigterm": {func(s *session) { s.signal(syscall.SIGTERM) }, "0", ""},
		"sighup":  {func(s *session) { s.signal(syscall.SIGHUP) }, "0", ""},
		"crash":   {func(s *session) { s.signal(syscall.SIGQUIT) }, "2", "0x"},
		"kill -9": {func(s *session) { s.signal(syscall.SIGKILL) }, "137", ""},
	} {
		t.Run(name, func(t *testing.T) {
			s := terminal(t, 80, 24, p.env, "watch", "--demo")
			s.see("› Switch the backups")
			if s.stty() == s.before {
				t.Fatal("the terminal was never in raw mode, so this test says nothing")
			}
			end.do(s)
			s.back(end.status)
			if end.says != "" { // the guard repeats the report where it can be read
				s.see(end.says)
			}
		})
	}
}

func deliver(undo int) map[string]any {
	return map[string]any{"deliver": map[string]any{"command": []string{"/bin/sh", "-c", `cat >> "$HOME/sent"; echo >> "$HOME/sent"`}, "undo_seconds": undo}}
}

// Two views and a server show the same answers, and one reply is sent once.
func TestWatchWithAServer(t *testing.T) {
	p := newPlace(t, deliver(1))
	p.fleet()
	p.serve()
	a, b := terminal(t, 100, 30, p.env, "watch"), terminal(t, 80, 24, p.env, "watch")
	a.see("› Ship the cart?")
	b.see("› Ship the cart?")
	a.press("1")
	b.press("1")
	a.see("Sent: ship it", "1 waiting for you")
	b.see("Sent: ship it", "1 waiting for you")
	time.Sleep(1500 * time.Millisecond)
	if got := p.read("sent"); strings.Count(got, `"ship it"`) != 1 {
		t.Errorf("sent %q", got)
	}
	a.see("› Open the shop?")
	a.press("2")
	b.see("Sending: not yet")
	a.press("z")
	b.see("› Open the shop?", "1 waiting for you")
	time.Sleep(1500 * time.Millisecond)
	if got := p.read("sent"); strings.Contains(got, "not yet") {
		t.Errorf("sent after undo: %q", got)
	}
	out, _, _ := p.run()
	if !strings.Contains(out, "1 waiting for you") {
		t.Errorf("the overview disagrees:\n%s", out)
	}
	a.press("q")
	b.press("q")
	a.back("0")
	b.back("0")
}

// Without a server the first view is one. It hands over to a server that
// starts later, and a second view follows.
func TestWatchHandsOver(t *testing.T) {
	p := newPlace(t, deliver(2))
	p.fleet()
	a := terminal(t, 100, 30, p.env, "watch")
	a.see("› Ship the cart?")
	b := terminal(t, 100, 30, p.env, "watch")
	b.see("› Ship the cart?")
	b.press("1")
	a.see("Sending: ship it")
	p.serve() // waits until that reply is sent
	if got := p.read("sent"); strings.Count(got, `"ship it"`) != 1 {
		t.Errorf("sent %q", got)
	}
	a.see("Sent: ship it")
	b.see("Sent: ship it")
	time.Sleep(time.Second)
	b.press("1")
	a.see("Sent: open it", "Nothing waits for you")
	if got := p.read("sent"); strings.Count(got, `"reply"`) != 2 {
		t.Errorf("sent %q", got)
	}
	a.press("q")
	b.press("q")
	a.back("0")
	b.back("0")
}

// The view says it when leaving would lose a reply, and says what was lost.
func TestQuitWithAReplyThatWaits(t *testing.T) {
	p := newPlace(t, deliver(60))
	p.fleet()
	s := terminal(t, 100, 30, p.env, "watch")
	s.see("› Ship the cart?")
	s.press("1")
	s.see("Sending: ship it", "› Open the shop?")
	s.press("q")
	s.see("1 not sent yet. Press q again")
	s.press("q")
	s.see("Not sent: ship it")
	s.back("0")
	if out, _, _ := p.run("snapshot"); !strings.Contains(out, `"state": "failed"`) || p.read("sent") != "" {
		t.Errorf("sent %q\n%s", p.read("sent"), out)
	}
}

func TestWatchRefusesAnotherConfig(t *testing.T) {
	p := newPlace(t, nil)
	p.fleet()
	p.serve()
	p.write("other.json", `{"firstmate_homes":[],"rex":{"off":true},"quota":{"off":true},"lavish":{"off":true}}`)
	s := terminal(t, 100, 30, p.env, "watch", "--config", p.dir+"/other.json")
	s.see("runs with another config")
	s.back("1")
}
