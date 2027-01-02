//go:build darwin || linux

package main

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

const (
	backups   = "Switch the backups to the new storage on PROD?"
	databases = "Delete three old test"
)

// open waits until this decision is the card with the choices, not only a row.
func (s *session) open(question, place string) {
	s.Helper()
	s.until("open: "+question, func(t string) bool {
		rows := strings.Split(t, "\n")
		for i := range min(len(rows), 7) { // the line with who asks, and the question under it
			if strings.Contains(rows[i], place) && strings.Contains(strings.Join(rows[i+1:min(i+6, len(rows))], ""), question) {
				return true
			}
			// or, over a long talk, only the question and a line
			if i < 5 && i+1 < len(rows) && strings.Contains(rows[i], question) && strings.Contains(rows[i+1], "──────────") {
				return true
			}
		}
		return false
	})
}

func TestWatchKeys(t *testing.T) {
	p := newPlace(t, nil)
	s := terminal(t, 130, 40, p.env, "watch", "--demo")
	s.open(backups, "1 / 7")
	s.press("\x1b[B")
	s.open(databases, "2 / 7")
	s.press("\x1b[A")
	s.open(backups, "1 / 7")
	s.press("\t") // what does the first choice change?
	s.see("New store", "Half the price")
	s.press("\r")
	s.see("✓ Copied: switch", "paste it to data", "↶ ⌫", "6 waiting for you")
	s.open(databases, "1 / 6")
	if got := p.read("clip"); got != "switch" {
		t.Errorf("copied %q", got)
	}
	s.press("/z")
	s.see("Undone", "7 waiting for you")
	s.open(backups, "1 / 7")

	// The same digit twice in a row answers one question, not two.
	s.press("1")
	s.press("1")
	s.see("6 waiting for you")
	time.Sleep(300 * time.Millisecond)
	if !strings.Contains(s.text(), "6 waiting for you") {
		t.Errorf("a double press answered two questions:\n%s", s.text())
	}
	time.Sleep(600 * time.Millisecond)

	s.press("what is it for?") // a letter is text at once
	s.see("┃ what is it for?", "⏎ send")
	s.press("\r")
	s.see("what is it for?", "from demo", "Write to data")
	s.press("\x1b[200~start\nnow, 1 j q\x1b[201~")
	s.see("┃ start now, 1 j q", "6 waiting for you") // text, and no key of it did anything
	s.press("\x1b")
	time.Sleep(700 * time.Millisecond)
	s.press("/c") // what he said is no sentence to decide with
	s.see("┏━ Decide", "The agent gets this sentence")
	s.press("start now, 1 j")
	s.see("┃ start now, 1 j ")
	s.press("\r") // only c takes it
	time.Sleep(100 * time.Millisecond)
	s.press("1")
	time.Sleep(700 * time.Millisecond)
	s.see("6 waiting for you", "┏━ Decide")
	s.press("c")
	s.see("✓ Copied: start now, 1 j", "5 waiting for you")
	if got := p.read("clip"); !strings.HasPrefix(got, "start now, 1 j (what I said before I decided") || !strings.Contains(got, "me: what is it for?") {
		t.Errorf("copied %q", got)
	}
	s.press("\x1b[200~q1\x1b[201~") // a paste is text, wherever it lands
	s.see("┃ q1")
	s.press("\x1b")
	time.Sleep(200 * time.Millisecond)
	s.press("\x1b") // the second one clears the box
	s.until("an empty box", func(t string) bool { return !strings.Contains(t, "q1") })
	for keys, want := range map[string]string{"/q": "q Accounts ─", "/d": "d Dates ─", "/l": "l Work list ─", "/n": "n 7 days ─", "/t": "t Tasks by mate ─", "?": "choose the one you look at"} {
		s.press(keys)
		s.see(want)
		s.press("\x1b")
		s.until("closed: "+want, func(t string) bool { return strings.Contains(t, "1-9 choose") && !strings.Contains(t, want) })
	}
	s.press("\x03")
	s.back("0")
}

// Vietnamese input methods take letters back and send others: an accent often
// arrives after its letter.
func TestWatchTypesVietnamese(t *testing.T) {
	p := newPlace(t, nil)
	s := terminal(t, 110, 32, p.env, "watch", "--demo", "--lang", "vi")
	s.see("7 chờ bạn")
	s.press("/+")
	s.see("esc đóng")
	s.press("goi\x7f\x7f\x7fgọi Mia thu\x7f\x7fhứ 6 21")
	s.press("h")
	s.see("gọi Mia thứ 6 21h", "21:00 · Gọi Mia")
	s.press("\r")
	s.see("✓ Thêm: Gọi Mia", "21:00 Gọi Mia")
	s.press("\x1b")
	s.see("1-9 chọn")
	s.press("/đ") // d and a mark is still the key d
	s.see("esc đóng")
	s.press("/q") // one page instead of the other
	s.see("q Tài khoản ─")
	s.press("\x1b")
	s.see("1-9 chọn")
	s.press("\x03")
	s.back("0")
}

// Everything can be done with the pointer, on a wide screen and on a phone.
func TestWatchPointer(t *testing.T) {
	p := newPlace(t, nil)
	s := terminal(t, 110, 32, p.env, "watch", "--demo")
	s.open(backups, "1 / 7")
	s.press("/[") // without the list one line says what is next
	s.click("Next: Storage")
	s.open(databases, "2 / 7")
	time.Sleep(900 * time.Millisecond)
	s.click("[2]  Show me first")
	s.see("6 waiting for you", "✓ Copied")
	s.click("↶ ⌫")
	s.see("7 waiting for you", "Undone")
	s.click("/ commands")
	s.click("q quota")
	s.see("esc close")
	s.click("esc close")
	s.see("1-9 choose")
	s.press("\x03")
	s.back("0")

	s = terminal(t, 45, 38, p.env, "watch", "--demo")
	s.see("7 waiting for you", "Switch the backups")
	s.press(strings.Repeat("\x1b[<65;20;20M", 40)) // the wheel, down to the end of the card
	s.click("Later")
	s.see("Tomorrow morning")
	time.Sleep(time.Second)
	s.click("Tomorrow morning")
	s.see("6 waiting for you", databases)
	s.pull(22, 36, 10, 32)
	s.see("Tasks by mate")
	s.click("Dates")
	s.see("New product photos", "close")
	s.press("\x03")
	s.back("0")
}

func TestWatchFitsEverySize(t *testing.T) {
	p := newPlace(t, nil)
	s := terminal(t, 45, 24, p.env, "watch", "--demo", "--lang", "vi")
	s.see("7 chờ bạn", "Chuyển sao lưu")
	s.press("\x1b[B")
	s.see("Xóa ba database thử")
	for _, size := range [][2]int{{120, 40}, {80, 10}, {40, 4}, {20, 2}, {10, 1}, {200, 60}, {60, 24}, {45, 19}, {45, 38}} {
		s.resize(size[0], size[1])
		if size[0] >= 40 {
			s.see("Xóa ba database thử")
		}
		time.Sleep(60 * time.Millisecond)
	}
	s.press("\x1b[6~\x1b[6~\x1b[6~\x1b[6~")
	s.see("Chưa hiểu: viết lại")
	s.press("/q")
	s.see("grok")
	s.press("\x03")
	s.back("0")
}

// NO_COLOR has no colour at all, and the choice made with the key g stays.
func TestWatchColours(t *testing.T) {
	p := newPlace(t, nil)
	p.fleet()
	run := func(env ...string) *session {
		s := terminal(t, 110, 32, append(slices.Clone(p.env), env...), "watch")
		s.see("Ship the cart?")
		return s
	}
	all := func(s *session) string {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.all.String()
	}
	ground := func(s *session) string { return regexp.MustCompile(`;48;2;[0-9;]+`).FindString(all(s)) }
	s := run("NO_COLOR=1")
	if m := regexp.MustCompile(`\x1b\[[0-9;]*\b(3[0-8]|4[0-8]|9[0-7])\b[0-9;]*m`).FindString(all(s)); m != "" {
		t.Errorf("a colour: %q", m)
	}
	s.press("\x03")
	s.back("0")
	s = run("COLORTERM=truecolor")
	first := ground(s)
	s.press("/g")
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
	a.press("/z")
	b.see("Open the shop?", "1 waiting for you")
	time.Sleep(1500 * time.Millisecond)
	if got := p.read("sent"); strings.Contains(got, "not yet") {
		t.Errorf("sent after undo: %q", got)
	}
	out, _, _ := p.run("--all")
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
	s.see("◌ Sending (⌫ takes it back): Ship it", "Open the shop?")
	s.press("\x03")
	s.see("Not sent yet: 1. Press the same key again")
	s.press("\x1b[B") // it was not meant: the next one asks again
	s.press("\x03")
	s.see("Not sent yet: 1. Press the same key again")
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

var ships = []string{"Apple", "Berry", "Cherry", "Dates", "Elder", "Figs"}

// six is a fleet with six decisions, the first one the newest.
func (p *place) six(cards bool) {
	list := "## In flight\n"
	for i, n := range ships {
		id := strings.ToLower(n)
		list += "- [ ] " + id + " - " + n + " page (hold: Ship the " + n + " page? ANSWER: 'ship " + id + "' or 'wait') (hold-kind: captain)\n" +
			"  Captain hold set: " + time.Now().Add(-time.Duration(i+1)*time.Hour).UTC().Format(time.RFC3339) + "\n"
		if cards {
			p.write("cards/"+id+".json", `{"id": "first mate/`+id+`", "question": "Ship the `+n+` page?", "options": [{"label": "Ship", "reply": "ship `+id+`"}, {"label": "Wait", "reply": "wait"}]}`)
		}
	}
	p.write("fleet/data/backlog.md", list)
	p.write("fleet/state/.keep", "")
}

func shipping(name string) string { return "Ship the " + name + " page?" }

// The decision after the answered one opens, whatever arrives in between.
func TestAnAnswerGoesOn(t *testing.T) {
	for _, cards := range []bool{false, true} {
		config := map[string]any{}
		p := newPlace(t, config)
		if cards {
			p = newPlace(t, map[string]any{"cards": "~/cards"})
		}
		p.six(cards)
		p.write("bin/pbcopy", "#!/bin/sh\nsleep 0.3\ncat > \"$HOME/clip\"\n") // the refresh is faster than the clipboard
		s := terminal(t, 110, 36, p.env, "watch")
		s.open(shipping("Apple"), "1 / ")
		s.press("\x1b[B")
		s.open(shipping("Berry"), "2 / ")
		s.press("\x1b[B")
		s.open(shipping("Cherry"), "3 / ")
		s.press("1")
		s.see("✓ Copied: ship cherry")
		s.open(shipping("Dates"), "3 / ") // the count grows when the server fills the free place
		s.press("\x03")
		s.back("0")
	}
}

// What a person writes is a message. It decides nothing, whatever it says.
func TestWordsDecideNothing(t *testing.T) {
	p := newPlace(t, map[string]any{"cards": "~/cards", "ask": map[string]any{"command": []string{"/bin/sh", "-c",
		`cat > "$HOME/asked"; sleep 0.4; [ -e "$HOME/broken" ] && exit 1; echo '{"answer":"Noted.","source":"the record","offer":"Ship it on Friday"}'`}}})
	p.six(true)
	p.serve()
	a, b := terminal(t, 110, 36, p.env, "watch"), terminal(t, 110, 36, p.env, "watch")
	a.open(shipping("Apple"), "1 / ")
	b.open(shipping("Apple"), "1 / ")
	a.press("\x1b[B")
	a.open(shipping("Berry"), "2 / ")
	for i, q := range []string{"ok", "bỏ qua đi", "yes 1"} {
		a.press(q + "\r")
		a.see(q)
		p.write("fleet/state/"+strconv.Itoa(i)+".status", "working: a refresh during the reply\n")
		a.until("the answer", func(s string) bool { return strings.Count(s, "Noted.") == i+1 && !strings.Contains(s, "is answering") })
		a.press("\x1b")
		time.Sleep(100 * time.Millisecond) // Esc and a letter at once would be Alt with that letter
	}
	a.see("6 waiting for you")
	a.open(shipping("Berry"), "2 / ")
	if in := p.read("asked"); !strings.Contains(in, "bỏ qua đi") || !strings.Contains(in, `"you": "Noted."`) {
		t.Errorf("the helper does not know what was said:\n%s", in)
	}
	b.press("\x1b[B")
	b.open(shipping("Berry"), "2 / ")
	b.see("Noted.", "bỏ qua đi") // the other window has it too

	p.write("broken", "")
	a.press("why?\r")
	a.see("The \"ask\" command stopped with an error.", "send again", "6 waiting for you")
	a.press("\x1b")
	a.see("1-9 choose")
	a.press("\x1b[B")
	a.open(shipping("Cherry"), "3 / ")
	if strings.Contains(a.text(), "Noted.") {
		t.Errorf("a talk of another decision:\n%s", a.text())
	}
	a.press("\x1b[A")
	a.open(shipping("Berry"), "2 / ")

	// The last step shows the sentence, and only c takes it.
	b.see("The \"ask\" command stopped with an error.")
	b.press("/c")
	b.see("┏━ Decide", "decide with this sentence")
	b.press("\t")
	time.Sleep(700 * time.Millisecond)
	b.press("/ now\r")
	b.see("6 waiting for you", " now", "decide with this sentence    / edit")
	time.Sleep(700 * time.Millisecond) // a c that follows at once may still be meant as text
	b.press("c")
	b.see("5 waiting for you")
	b.open(shipping("Cherry"), "2 / 5")
	a.open(shipping("Cherry"), "2 / 5") // answered there, so this one goes on too
	b.press("/z")
	b.see("6 waiting for you", "┏━ Decide", " now")
	b.press("\x03")
	b.back("0")
	b = terminal(t, 110, 36, p.env, "watch") // the talk is still there
	b.open(shipping("Apple"), "1 / ")
	b.press("\x1b[B")
	b.see("why?")
	a.press("\x03")
	b.press("\x03")
	a.back("0")
	b.back("0")
}

// The last one goes back to the nearest one before it, two in a row go on, and
// undo comes back.
func TestAnswersInARow(t *testing.T) {
	p := newPlace(t, map[string]any{"cards": "~/cards"})
	p.six(true)
	s := terminal(t, 110, 36, p.env, "watch")
	s.open(shipping("Apple"), "1 / ")
	s.press("\x1b[B")
	s.open(shipping("Berry"), "2 / ")
	s.press("1")
	s.open(shipping("Cherry"), "2 / 5")
	time.Sleep(900 * time.Millisecond)
	s.press("1")
	s.open(shipping("Dates"), "2 / 4")
	s.press("/z")
	s.open(shipping("Cherry"), "2 / 5")
	s.press("\x1b[A")
	s.open(shipping("Apple"), "1 / 5")
	s.press("\x1b[A") // round to the last one
	s.open(shipping("Figs"), "5 / 5")
	time.Sleep(900 * time.Millisecond)
	s.press("1")
	s.open(shipping("Elder"), "4 / 4")
	time.Sleep(6500 * time.Millisecond) // the server looks again
	s.open(shipping("Elder"), "4 / 4")
	s.press("\x03")
	s.back("0")
}

// The rows of the work file that wait for the person are in the same list as the
// decisions. A pick there goes to the first mate, and can be taken back.
func TestRowsOfTheWorkFileInTheList(t *testing.T) {
	c := deliver(2)
	c["cards"], c["work"] = "~/cards", "~/work.json"
	p := newPlace(t, c)
	p.six(true)
	p.write("work.json", `{"checked":"2026-12-24T10:00","work":[
		{"title":"Look at the apple page","state":"you","group":"Shop","card":"first mate/apple"},
		{"id":"photo","title":"Which photo is first?","state":"you","group":"Shop","options":[{"label":"Bread","reply":"take the bread"},{"label":"Bakers","reply":"take the bakers"}]},
		{"title":"Sign the contract","state":"you","group":"Shop","act":"page three","date":"`+time.Now().Add(time.Hour).Format("2006-01-02T15:04")+`"}]}`)
	s := terminal(t, 140, 40, p.env, "watch")
	s.open("Sign the contract", "1 / 8") // it is due first
	s.see("8 waiting for you", "To do: page three", "Within 24 hours", shipping("Apple"), "Which photo is first?")
	if strings.Contains(s.text(), "Look at the apple") {
		t.Errorf("one item twice:\n%s", s.text())
	}
	s.press("2")
	s.see("so this stays")
	s.press("1")
	s.open(shipping("Apple"), "1 / 7")
	s.see("✓ Sign the contract")
	s.press("/z")
	s.open("Sign the contract", "1 / 8")
	s.click("Which photo is first?")
	s.open("Which photo is first?", "8 / 8")
	time.Sleep(900 * time.Millisecond)
	s.press("2")
	s.see("7 waiting for you")
	s.until("the reply", func(string) bool { return strings.Contains(p.read("sent"), "take the bakers") })
	s.see("✓ Sent: Bakers") // before that ctrl-c asks first
	if sent := p.read("sent"); strings.Contains(sent, "I have done") || !strings.Contains(sent, `"agent":"first mate"`) {
		t.Errorf("sent %s", sent)
	}
	s.press("\x03")
	s.back("0")

	// The same title with something new to do is a new question.
	p.write("work.json", `{"work":[{"id":"photo","title":"Which photo is first?","state":"you","group":"Shop","act":"send me another one"}]}`)
	s = terminal(t, 140, 40, p.env, "watch")
	s.see("7 waiting for you")
	s.click("Which photo is first?")
	s.open("Which photo is first?", "7 / 7")
	s.see("To do: send me another one")
	time.Sleep(900 * time.Millisecond)
	s.press("2") // tomorrow
	s.see("6 waiting for you")
	s.press("\x03")
	s.back("0")
	s = terminal(t, 140, 40, p.env, "watch")
	s.see("6 waiting for you")
	s.press("\x03")
	s.back("0")
}

// An answer is read on this computer with one key, for good, until it says
// something new. Nothing is sent for it.
func TestReadAnAnswer(t *testing.T) {
	c := deliver(0)
	c["work"] = "~/work.json"
	p := newPlace(t, c)
	p.fleet()
	news := func(more string) {
		p.write("work.json", `{"work":[{"id":"restore","title":"Trial restore","state":"done","at":"2026-12-24","unread":true,"ask":"Does the restore work?","news":["Yes, in 40 minutes."`+more+`]}]}`)
	}
	news("")
	s := terminal(t, 140, 40, p.env, "watch")
	s.click("Trial restore")
	s.see("1 unread", "Does the restore work?", "Yes, in 40 minutes.")
	time.Sleep(900 * time.Millisecond)
	s.press("\r")
	gone := func(text string) bool { return !strings.Contains(text, "unread") }
	s.until("it is read", gone)
	s.press("/z")
	s.see("1 unread")
	time.Sleep(900 * time.Millisecond)
	s.press("1")
	s.until("it is read", gone)
	s.press("\x03")
	s.back("0")
	s = terminal(t, 140, 40, p.env, "watch")
	s.see("waiting for you")
	if !gone(s.text()) {
		t.Errorf("back after a restart\n%s", s.text())
	}
	news(`,"Twice now."`)
	s.see("1 unread")
	if sent := p.read("sent"); sent != "" {
		t.Errorf("sent %s", sent)
	}
	s.press("\x03")
	s.back("0")
}

// The log of subjects gives what waits and what is to read. The reply names the
// subject, and the next line of the log goes on from there.
func TestLogOfSubjects(t *testing.T) {
	c := deliver(0)
	c["subjects"] = "~/subjects.jsonl"
	p := newPlace(t, c)
	p.fleet()
	// An hour ago, whatever the day is: the age of the row must not decide whether its name fits on one line.
	log := `{"subject":"plan","project":"Shop","kind":"ask","title":"Which plan do we take?","options":[{"label":"The first","reply":"take the first"},{"label":"The second"}],"at":"` + time.Now().Add(-time.Hour).Format(time.RFC3339) + `"}` + "\n"
	p.write("subjects.jsonl", log)
	s := terminal(t, 140, 40, p.env, "watch")
	s.click("Which plan do we take?")
	s.see("The first", "The second")
	time.Sleep(900 * time.Millisecond)
	s.press("1")
	s.until("the reply", func(string) bool {
		return strings.Contains(p.read("sent"), "take the first") && strings.Contains(p.read("sent"), `"task":"plan"`)
	})
	p.write("subjects.jsonl", log+`{"subject":"plan","kind":"result","title":"The first plan runs","body":"All is green.","at":"`+time.Now().Format(time.RFC3339)+`"}`+"\n")
	s.see("1 unread", "The first plan runs")
	p.write("subjects.jsonl", log+"broken\n")
	s.see("The subjects file has an error in a line")
	s.press("\x03")
	s.back("0")
}
