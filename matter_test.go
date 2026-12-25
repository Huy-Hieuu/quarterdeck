package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// withMatters is a place whose demo shows the matters too.
func withMatters(p *place) *place {
	p.env = slices.DeleteFunc(p.env, func(e string) bool { return strings.HasPrefix(e, demoEnv+"=") })
	return p
}

func mattersFile(now int64, extra string) string {
	return fmt.Sprintf(`{"matters": [
  {"id": "bakery", "title": "Bakery", "group": "Clients", "with": "Dana", "at": %d,
   "now": "Dana chose six cake photos. An answer is written and not sent.",
   "next": "Send the answer.",
   "items": [
    {"id": "d1", "kind": "draft", "text": "Answer about the photos", "body": "Thank you, Dana. The lemon cake is at the top now.", "at": %d},
    {"id": "s1", "kind": "said", "who": "Dana", "text": "The lemon cake goes first.", "at": %d},
    {"id": "o1", "kind": "others", "who": "Dana", "text": "sends the opening hours", "at": %d},
    {"id": "c1", "kind": "decided", "text": "Six cakes on the page.", "at": %d},
    {"id": "l1", "kind": "link", "text": "The offer", "url": "https://docs.example.com/offer", "at": %d}%s
   ]},
  {"id": "garden", "title": "Garden", "at": %d, "now": "Nothing is open."}
]}`, now-300, now-300, now-400, now-500, now-900, now-1000, extra, now-90000)
}

// A fleet with a matters file. Someone who comes back sees where every matter
// stands, opens one, pins a line, ticks one off and drags an edge. All of it
// is there again after a restart, and what the file says next comes by itself.
func TestWatchMatters(t *testing.T) {
	p := newPlace(t, nil)
	p.fleet()
	now := time.Now().Unix()
	p.write("matters.json", mattersFile(now, ""))
	var c map[string]any
	if err := json.Unmarshal([]byte(p.read(".config/quarterdeck/config.json")), &c); err != nil {
		t.Fatal(err)
	}
	c["matters"] = map[string]any{"file": filepath.Join(p.dir, "matters.json")}
	b, _ := json.Marshal(c)
	p.write(".config/quarterdeck/config.json", string(b))
	s := terminal(t, 170, 50, p.env, "watch")
	// The first look is where "new" starts from: nothing shouts on day one.
	s.see("Overview", "nothing new since you looked", "Bakery", "Dana chose six cake photos.", "Garden", "Ship the cart?")
	s.press("\x1b[B") // the first matter
	s.see("Waiting for you 1", "Draft, not sent", "Said last", "Dana The lemon cake goes first.", "Decided", "Six cakes on the page.",
		"Waiting for others", "Dana sends the opening hours", "→ Send the answer.", "↗ The offer", "docs.example.com")

	starred := func(t string) bool {
		return slices.ContainsFunc(strings.Split(t, "\n"), func(r string) bool {
			return strings.Contains(r, "✓ Six cakes on the page.") && strings.Contains(r, "★")
		})
	}
	s.press("\x1b[C\x1b[B\x1b[B\x1b[B/p") // into the page, past the row for a note, to what was decided, and pin it
	s.see("Pinned")
	s.until("the pin stands on its row", starred)
	s.press("/p") // the same key takes it away again, and there is one row for it all the time
	s.see("Not pinned any more")
	s.until("the pin is gone", func(t string) bool { return !starred(t) })
	s.press("/p")
	s.until("the pin stands on its row again", starred)
	s.press("\x1b[A\x1b[A\x1b[A/x") // the draft was sent by hand: off the list of what waits
	s.see("Done: Answer about the photos")
	s.until("it waits no more", func(t string) bool { return !strings.Contains(t, "Waiting for you 1") })
	s.press("\x7f")
	s.see("Back: Answer about the photos", "Waiting for you 1")
	s.press("/x")
	s.until("it is off again", func(t string) bool { return !strings.Contains(t, "Waiting for you 1") })
	x, y := s.spot("Bakery · Clients")
	edge, _ := s.spot("┃")
	s.mouse(0, edge, 20)
	for i := 1; i <= 8; i++ {
		s.mouse(32, edge+i, 20)
	}
	s.up(edge+8, 20)
	s.until("the list is wider", func(string) bool { nx, _ := s.spot("Bakery · Clients"); return nx == x+8 })
	s.press("\x03")
	s.back("0")

	p.write("matters.json", mattersFile(now, fmt.Sprintf(`,
    {"id": "s2", "kind": "said", "who": "Dana", "text": "Great, send it over.", "at": %d}`, now)))
	p.write("matters.json", strings.Replace(p.read("matters.json"), fmt.Sprintf(`"with": "Dana", "at": %d`, now-300), fmt.Sprintf(`"with": "Dana", "at": %d`, now), 1))
	s = terminal(t, 170, 50, p.env, "watch")
	s.see("Overview", "1 with news", "Dana: Great, send it over.")
	s.press("\x1b[B")
	s.see("★", "Dana Great, send it over.")
	if text := s.text(); strings.Contains(text, "Waiting for you 1") {
		t.Errorf("what was ticked off waits again after a restart\n%s", text)
	}
	if nx, ny := s.spot("Bakery · Clients"); nx != x+8 || ny != y {
		t.Errorf("the edge was at %d, and is at %d after a restart", x+8, nx)
	}
	p.write("matters.json", "{") // a broken file takes nothing away, and says so
	s.see("The matters cannot be read", "Dana Great, send it over.")
	p.write("matters.json", mattersFile(now, ""))
	s.until("a good file is read again", func(t string) bool { return !strings.Contains(t, "The matters cannot be read") })
	s.press("\x03")
	s.back("0")
}

// The demo opens on the matters, and a decision is still answered the old way.
func TestWatchDemoMatters(t *testing.T) {
	p := withMatters(newPlace(t, nil))
	s := terminal(t, 170, 50, p.env, "watch", "--demo")
	s.see("Overview", "2 with news", "Dana Cakes", "Corner Shop", "3 quiet")
	s.press("\x1b[B\x1b[C\r") // Dana Cakes, into its page, and its first row is its decision
	s.open("Send the offer to Dana?", "Dana Cakes")
	s.see("Dana Cakes · Dana: “The lemon cake goes first")
	time.Sleep(900 * time.Millisecond) // the key that opens a card is never also its answer
	s.press("1")
	s.see("6 waiting for you  +1 to do", "Waiting for you 1", "Said last") // the answer leaves the person in the matter
	s.press("\x7f")
	s.see("7 waiting for you  +1 to do")
	s.open("Send the offer to Dana?", "Dana Cakes")
	s.press("\x1b") // back to where it belongs
	s.see("Waiting for you 2", "Said last")
	s.press("\x1b")
	s.see("Overview")
	s.press("\x03")
	s.back("0")
}
