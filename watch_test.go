//go:build darwin || linux

package main

import (
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

const (
	backups = "Switch the backups to the new storage on PROD?"
	offer   = "Send the offer to Dana?"
)

// open waits until this decision is the card with the choices, not only a row.
func (s *session) open(question, place string) {
	s.Helper()
	s.until("open: "+question, func(t string) bool {
		rows := strings.Split(t, "\n")
		return len(rows) > 6 && strings.Contains(rows[1], place) && strings.Contains(strings.Join(rows[2:7], ""), question)
	})
}

func TestWatchKeys(t *testing.T) {
	p := newPlace(t, nil)
	s := terminal(t, 130, 40, p.env, "watch", "--demo")
	s.open(backups, "1 / 5")
	s.press("j")
	s.open(offer, "2 / 5")
	s.press("\x1b[A")
	s.open(backups, "1 / 5")
	s.press("\t") // what does the first choice change?
	s.see("New store", "The old store stays 30 days")
	s.press("\r")
	s.see("✓ Copied: switch", "paste it to data", "↶ z", "4 waiting for you")
	s.open(offer, "1 / 4")
	if got := p.read("clip"); got != "switch" {
		t.Errorf("copied %q", got)
	}
	s.press("z")
	s.see("Undone", "5 waiting for you")
	s.open(backups, "1 / 5")

	// The same digit twice in a row answers one question, not two.
	s.press("1")
	s.press("1")
	s.see("4 waiting for you")
	time.Sleep(300 * time.Millisecond)
	if !strings.Contains(s.text(), "4 waiting for you") {
		t.Errorf("a double press answered two questions:\n%s", s.text())
	}
	time.Sleep(600 * time.Millisecond)

	s.press("/")
	s.press("what is it for?")
	s.see("▎ what is it for?", "⏎ ask")
	s.press("\t")
	s.see("⏎ copy")
	s.press("\t\r")
	s.see("› what is it for?", "from demo")
	s.press("/")
	s.press("\x1b[200~start\nnow, 1 j q\x1b[201~")
	s.see("▎ start now, 1 j q", "⏎ copy")
	s.press("\x7f\x7f\r")
	s.see("✓ Copied: start now, 1 j", "3 waiting for you")
	if got := p.read("clip"); got != "start now, 1 j" {
		t.Errorf("copied %q", got)
	}
	s.press("\x1b[200~q1\x1b[201~") // a paste outside the field does nothing
	for keys, want := range map[string]string{"q": "full again Sun", "d": "Add a line", "l": "l Work ledger ─", "n": "n 7 days ─", "?": "take the previewed one"} {
		s.press(keys)
		s.see(want)
		s.press("\x1b")
		s.until("closed: "+want, func(t string) bool { return strings.Contains(t, "a Team") && !strings.Contains(t, want) })
	}
	s.press("\x03")
	s.back("0")
}

// Vietnamese input methods take letters back and send others: an accent often
// arrives after its letter.
func TestWatchTypesVietnamese(t *testing.T) {
	p := newPlace(t, nil)
	s := terminal(t, 110, 32, p.env, "watch", "--demo", "--lang", "vi")
	s.see("5 đợi bạn")
	s.press("+")
	s.see("esc đóng")
	s.press("goi\x7f\x7f\x7fgọi Lan thu\x7f\x7fhứ 6 21")
	s.press("h")
	s.see("gọi Lan thứ 6 21h", "21:00 · Gọi Lan")
	s.press("\r")
	s.see("✓ Thêm: Gọi Lan", "21:00 Gọi Lan")
	s.press("\x1b")
	s.see("a Đội", "7 hẹn")
	s.press("đ") // d and a mark is still the key d
	s.see("esc đóng")
	s.press("q") // one page instead of the other
	s.see("đầy lại")
	s.press("\x1b")
	s.see("a Đội")
	s.press("\x03")
	s.back("0")
}

// Everything can be done with the pointer, on a wide screen and on a phone.
func TestWatchPointer(t *testing.T) {
	p := newPlace(t, nil)
	s := terminal(t, 110, 32, p.env, "watch", "--demo")
	s.open(backups, "1 / 5")
	s.click(offer)
	s.open(offer, "2 / 5")
	time.Sleep(900 * time.Millisecond)
	s.click("Start later")
	s.see("4 waiting for you", "✓ Copied")
	s.click("↶ z")
	s.see("5 waiting for you", "Undone")
	s.click("q Quota")
	s.see("esc close")
	s.click("esc close")
	s.see("a Team")
	s.press("\x03")
	s.back("0")

	s = terminal(t, 45, 38, p.env, "watch", "--demo")
	s.see("5 waiting for you", "Switch the backups")
	s.press("\x1b[<65;20;20M")
	s.press("\x1b[<64;20;20M\x1b[<64;20;20M")
	s.click("Later")
	s.see("Tomorrow morning")
	time.Sleep(time.Second)
	s.click("Tomorrow morning")
	s.see("4 waiting for you", offer)
	s.click("Dates")
	s.see("Call Lan about", "close")
	s.press("\x03")
	s.back("0")
}

func TestWatchFitsEverySize(t *testing.T) {
	p := newPlace(t, nil)
	s := terminal(t, 45, 24, p.env, "watch", "--demo", "--lang", "vi")
	s.see("5 đợi bạn", "Chuyển bản sao lưu")
	s.press("j")
	s.see("Gửi báo giá cho Dana?")
	for _, size := range [][2]int{{120, 40}, {80, 10}, {40, 4}, {20, 2}, {10, 1}, {200, 60}, {60, 24}, {45, 19}, {45, 38}} {
		s.resize(size[0], size[1])
		if size[0] >= 40 {
			s.see("Gửi báo giá cho Dana?")
		}
		time.Sleep(60 * time.Millisecond)
	}
	s.press("\x1b[6~\x1b[6~\x1b[6~")
	s.see("codex")
	s.press("\x03")
	s.back("0")
}

// NO_COLOR has no colour at all, and the choice made with the key t stays.
func TestWatchColours(t *testing.T) {
	p := newPlace(t, nil)
	p.fleet()
	run := func(env ...string) *session {
		s := terminal(t, 110, 32, append(slices.Clone(p.env), env...), "watch")
		s.see("Ship the cart?")
		return s
	}
	ground := func(s *session) string {
		s.mu.Lock()
		defer s.mu.Unlock()
		return regexp.MustCompile(`;48;2;[0-9;]+`).FindString(s.all.String())
	}
	s := run("NO_COLOR=1")
	if m := regexp.MustCompile(`\x1b\[[0-9;]*\b(3[0-8]|4[0-8]|9[0-7])\b[0-9;]*m`).FindString(s.all.String()); m != "" {
		t.Errorf("a colour: %q", m)
	}
	s.press("\x03")
	s.back("0")
	s = run("COLORTERM=truecolor")
	first := ground(s)
	s.press("t")
	s.see("Colors: ")
	s.press("\x03")
	s.back("0")
	s = run("COLORTERM=truecolor")
	if again := ground(s); first == "" || again == "" || again == first {
		t.Errorf("the chosen colours are forgotten: %q %q", first, again)
	}
	s.press("\x03")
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
			s.see(backups)
			s.press("\x1b[<35;20;5M\t") // with the pointer in use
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
	a, b := terminal(t, 100, 30, p.env, "watch"), terminal(t, 80, 30, p.env, "watch")
	a.see("1 / 2", "Ship the cart?")
	b.see("Ship the cart?")
	a.press("1")
	b.press("1")
	a.see("1 waiting for you")
	b.see("1 waiting for you")
	time.Sleep(1500 * time.Millisecond)
	if got := p.read("sent"); strings.Count(got, `"ship it"`) != 1 {
		t.Errorf("sent %q", got)
	}
	a.see("Open the shop?")
	a.press("2")
	b.until("no more questions", func(t string) bool { return !strings.Contains(t, "waiting for you") })
	a.press("z")
	b.see("Open the shop?", "1 waiting for you")
	time.Sleep(1500 * time.Millisecond)
	if got := p.read("sent"); strings.Contains(got, "not yet") {
		t.Errorf("sent after undo: %q", got)
	}
	out, _, _ := p.run()
	if !strings.Contains(out, "1 waiting for you") {
		t.Errorf("the overview disagrees:\n%s", out)
	}
	a.press("\x03")
	b.press("\x03")
	a.back("0")
	b.back("0")
}

// Without a server the first view is one. It hands over to a server that
// starts later, and a second view follows.
func TestWatchHandsOver(t *testing.T) {
	p := newPlace(t, deliver(2))
	p.fleet()
	a := terminal(t, 100, 30, p.env, "watch")
	a.see("1 / 2", "Ship the cart?")
	b := terminal(t, 100, 30, p.env, "watch")
	b.see("Ship the cart?")
	b.press("1")
	a.see("1 waiting for you")
	p.serve() // waits until that reply is sent
	if got := p.read("sent"); strings.Count(got, `"ship it"`) != 1 {
		t.Errorf("sent %q", got)
	}
	b.see("✓ Sent: Ship it")
	time.Sleep(time.Second)
	b.press("1")
	a.until("no more questions", func(t string) bool { return !strings.Contains(t, "waiting for you") })
	b.see("✓ Sent: Open")
	if got := p.read("sent"); strings.Count(got, `"reply"`) != 2 {
		t.Errorf("sent %q", got)
	}
	a.press("\x03")
	b.press("\x03")
	a.back("0")
	b.back("0")
}

// The view says it when leaving would lose a reply, and says what was lost.
func TestQuitWithAReplyThatWaits(t *testing.T) {
	p := newPlace(t, deliver(60))
	p.fleet()
	s := terminal(t, 100, 30, p.env, "watch")
	s.see("1 / 2", "Ship the cart?")
	s.press("1")
	s.see("✓ Chosen: Ship it", "↶ z", "Open the shop?")
	s.press("\x03")
	s.see("1 not sent yet. The same key again")
	s.press("j") // it was not meant: the next one asks again
	s.press("\x03")
	s.see("1 not sent yet. The same key again")
	s.press("\x03")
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
