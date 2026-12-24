//go:build darwin || linux

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A question goes to the helper, on to the team, and the answer comes back on
// the same card, also when the view was closed in between.
func TestAQuestionGoesToTheTeam(t *testing.T) {
	p := newPlace(t, map[string]any{
		"ask":     map[string]any{"command": []string{"/bin/sh", "-c", `if grep -q "person: Is it ready"; then echo '{"known": true, "answer": "Yes, it is."}'; else echo '{"known": false, "answer": "Nobody wrote that down."}'; fi`}},
		"forward": map[string]any{"command": []string{"/bin/sh", "-c", `[ -e "$HOME/closed" ] && exit 1; cat >> "$HOME/asked"; echo >> "$HOME/asked"`}},
		"replies": "~/replies"})
	p.fleet()
	p.write("replies/.keep", "")
	p.write("closed", "")
	s := terminal(t, 110, 34, p.env, "watch")
	s.open("Ship the cart?", "/ 2")
	say := func(q string) {
		s.press("/")
		s.press(q)
		s.press("\r")
	}
	say("Is it ready?")
	s.see("Yes, it is.", "h ask the team")
	s.press("\x1b")
	if p.read("asked") != "" {
		t.Error("a question went on that had an answer")
	}
	say("Who pays?")
	s.see("Nobody wrote that down.", "The question did not get through ↻ h send again")
	s.press("\x1b")
	time.Sleep(700 * time.Millisecond)
	if err := os.Remove(filepath.Join(p.dir, "closed")); err != nil {
		t.Fatal(err)
	}
	s.press("h")
	s.see("Question passed on, waiting for the answer")
	var in map[string]string
	if err := json.Unmarshal([]byte(p.read("asked")), &in); err != nil {
		t.Fatalf("%v in %q", err, p.read("asked"))
	}
	if in["question"] != "Who pays?" || in["record_question"] != "Ship the cart?" || in["task"] != "first mate/cart" || in["question_id"] == "" || !strings.Contains(in["talk"], "helper: Nobody wrote that down.") {
		t.Errorf("sent %v", in)
	}
	s.press("h") // it has left
	s.press("\x03")
	s.back("0")

	p.write("replies/"+in["question_id"]+".json", `{"question_id": "`+in["question_id"]+`", "answer": "Dana pays.", "source": "the mail", "at": 1}`)
	s = terminal(t, 110, 34, p.env, "watch")
	s.open("Ship the cart?", "/ 2")
	s.see("Team: Dana pays.", "from the mail")
	s.press("j")
	s.open("Open the shop?", "/ 2")
	say("Who drives?") // the answer to this one comes while he is on another card
	s.see("Question passed on, waiting for the answer")
	s.press("\x1b")
	time.Sleep(100 * time.Millisecond)
	s.press("k")
	s.open("Ship the cart?", "/ 2")
	lines := strings.Split(strings.TrimSpace(p.read("asked")), "\n")
	if len(lines) != 2 {
		t.Fatalf("sent %q", lines)
	}
	json.Unmarshal([]byte(lines[1]), &in)
	p.write("replies/"+in["question_id"]+".json", `{"question_id": "`+in["question_id"]+`", "answer": "Lan drives."}`)
	s.see(" answered ")
	s.press("j")
	s.see("Team: Lan drives.")
	s.press("k")
	s.open("Ship the cart?", "/ 2")
	s.until("no mark any more", func(t string) bool { return !strings.Contains(t, " answered ") })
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
	s.see("Sending (z takes it back)", "1 waiting for you")
	if p.read("clip") != "" {
		t.Error("copied without a word")
	}
	s.see("Not sent. The reply is copied: ", "2 waiting for you")
	if got := p.read("clip"); got != "open it" && got != "ship it" {
		t.Errorf("copied %q", got)
	}
	s.press("\x03")
	s.back("0")
}
