//go:build darwin || linux

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// What a person writes goes straight to the agent that owns the decision, and
// its answer comes back on the same card, also when the view was closed.
func TestATalkWithTheOwner(t *testing.T) {
	p := newPlace(t, map[string]any{
		"ask":     map[string]any{"command": []string{"/bin/sh", "-c", `touch "$HOME/helper"; echo '{"known": false, "answer": ""}'`}},
		"forward": map[string]any{"command": []string{"/bin/sh", "-c", `[ -e "$HOME/closed" ] && exit 1; cat >> "$HOME/asked"; echo >> "$HOME/asked"`}},
		"replies": "~/replies"})
	p.fleet()
	p.write("replies/.keep", "")
	p.write("closed", "")
	s := terminal(t, 110, 34, p.env, "watch")
	s.open("Ship the cart?", "/ 2")
	say := func(q string) {
		s.press(q)
		s.press("\r")
	}
	sent := func(n int) (in map[string]string) {
		t.Helper()
		lines := strings.Split(strings.TrimSpace(p.read("asked")), "\n")
		if len(lines) != n {
			t.Fatalf("sent %q", lines)
		}
		if err := json.Unmarshal([]byte(lines[n-1]), &in); err != nil {
			t.Fatal(err)
		}
		return
	}
	say("Who pays?")
	s.see("Not sent to first mate", "send again")
	s.press("\x1b")
	time.Sleep(700 * time.Millisecond)
	if err := os.Remove(filepath.Join(p.dir, "closed")); err != nil {
		t.Fatal(err)
	}
	s.press("/h")
	s.see("Sent to first mate")
	in := sent(1)
	if in["question"] != "Who pays?" || in["record_question"] != "Ship the cart?" || in["task"] != "first mate/cart" || in["owner"] != "first mate" || in["question_id"] == "" {
		t.Errorf("sent %v", in)
	}
	s.press("/h")                         // it has left
	s.press("And when?\rkeep it short\r") // several in a row, without waiting
	s.see("Who pays?", "And when?", "keep it short")
	s.until("all are sent", func(t string) bool {
		return !strings.Contains(t, "Sending to") && strings.Count(p.read("asked"), "\n") == 3
	})
	if last := sent(3); last["question"] != "keep it short" || !strings.Contains(last["talk"], "me: And when?") {
		t.Errorf("sent %v", last)
	}
	s.press("\x03")
	s.back("0")
	if _, err := os.Stat(filepath.Join(p.dir, "helper")); err == nil {
		t.Error("the helper was asked")
	}

	p.write("replies/"+in["question_id"]+".json", `{"question_id": "`+in["question_id"]+`", "answer": "Dana pays.", "source": "the mail", "at": 1}`)
	s = terminal(t, 110, 34, p.env, "watch")
	s.open("Ship the cart?", "/ 2")
	s.see("Dana pays.", "from the mail", "keep it short")
	s.press("\x1b[B")
	s.open("Open the shop?", "/ 2")
	say("Who drives?") // the answer to this one comes while he is on another card
	s.see("Sent to first mate")
	s.press("\x1b")
	time.Sleep(100 * time.Millisecond)
	s.press("\x1b[A")
	s.open("Ship the cart?", "/ 2")
	in = sent(4)
	p.write("replies/"+in["question_id"]+".json", `{"question_id": "`+in["question_id"]+`", "answer": "Mia drives."}`)
	s.see("● Open the shop?") // the list is beside the card at this width: the mark is on its line
	s.press("\x1b[B")
	s.see("Mia drives.")
	s.press("\x1b[A")
	s.open("Ship the cart?", "/ 2")
	s.until("no mark any more", func(t string) bool { return !strings.Contains(t, "● Open the shop?") })
	s.press("\x03")
	s.back("0")
}

// Skip and "write it again" are answers for the agent, and both can be undone.
// The lines agents write to each other are no decision.
func TestSkipRewriteAndNotes(t *testing.T) {
	p := newPlace(t, deliver(1))
	p.fleet()
	p.write("fleet/state/swap.status", fmt.Sprintf("needs-decision [at=%d]: A and B swap two cards\n", time.Now().Unix()-600))
	s := terminal(t, 110, 34, p.env, "watch")
	s.open("Ship the cart?", "1 / 2")
	s.see("1 note between agents. No action for you")
	s.press("/i")
	s.see("Notes between agents", "A and B swap two cards")
	s.press("\x1b")
	s.open("Ship the cart?", "1 / 2")
	s.press("/w")
	s.open("Open the shop?", "waited 2 h")
	s.press("\x7f") // on an empty box the key that deletes takes the last answer back
	s.open("Ship the cart?", "1 / 2")
	time.Sleep(1500 * time.Millisecond)
	if got := p.read("sent"); got != "" {
		t.Errorf("sent after undo: %q", got)
	}
	s.press("/w")
	s.open("Open the shop?", "waited 2 h")
	time.Sleep(900 * time.Millisecond)
	s.press("/x")
	s.until("both are sent", func(string) bool { return strings.Count(p.read("sent"), "\n") == 2 })
	got := strings.Split(p.read("sent"), "\n")
	if !strings.Contains(got[0], `"kind":"rewrite"`) || !strings.Contains(got[0], "REWRITE:") || !strings.Contains(got[1], `"kind":"skip"`) || !strings.Contains(got[1], "SKIP:") {
		t.Errorf("sent %q", got)
	}
	s.until("nothing to decide", func(t string) bool { return !strings.Contains(t, "waiting for you") })
	s.see("✓ Sent: Skipped") // before that ctrl-c asks first
	s.press("\x03")
	s.back("0")
}

// The width of the chat is kept, also over a new start of the program.
func TestWidthOfTheChat(t *testing.T) {
	p := newPlace(t, nil)
	p.fleet()
	s, next := p.installed(160, 36)
	s.open("Ship the cart?", "1 / 2")
	wide := func() int {
		for _, l := range strings.Split(s.text(), "\n") {
			if _, l, ok := strings.Cut(l, "─ Talk ─"); ok {
				return strings.Count(l, "─")
			}
			if _, l, ok := strings.Cut(l, "━ Talk ━"); ok { // he writes
				return strings.Count(l, "━")
			}
		}
		return 0
	}
	before := wide()
	s.press("/>")
	s.press("/>")
	s.until("wider", func(string) bool { return wide() == before+8 })
	s.press("/<")
	s.until("a step back", func(string) bool { return wide() == before+4 })
	s.press("half a thought")
	s.see("┃ half a thought")
	pid := s.process()
	next(p.build())
	os.Remove(s.pid)
	s.press("\x1b[I")
	s.see("new version · /r")
	s.click("new version · /r")
	s.restarted(pid)
	s.see("┃ half a thought")
	if wide() != before+4 {
		t.Errorf("%d after the start, %d before", wide(), before+4)
	}
	s.press("\x03")
	s.back("0")
	s = terminal(t, 160, 36, p.env, "watch")
	s.until("the same width", func(string) bool { return wide() == before+4 })
	s.press("\x03")
	s.back("0")
}

// A reply that does not arrive is copied, and the view says both.
func TestAReplyThatDoesNotArrive(t *testing.T) {
	p := newPlace(t, map[string]any{"deliver": map[string]any{"command": []string{"/bin/sh", "-c", "exit 1"}, "undo_seconds": 2}})
	p.fleet()
	s := terminal(t, 110, 34, p.env, "watch")
	s.see("Ship the cart?")
	s.press("1")
	s.see("Sending (⌫ takes it back)", "1 waiting for you")
	if p.read("clip") != "" {
		t.Error("copied without a word")
	}
	s.see("Not sent. Quarterdeck copied the answer: ", "2 waiting for you")
	if got := p.read("clip"); got != "open it" && got != "ship it" {
		t.Errorf("copied %q", got)
	}
	s.press("\x03")
	s.back("0")
}
