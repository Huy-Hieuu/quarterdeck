package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
)

// spot is the middle of a text on the screen, counted from 0.
func (s *session) spot(text string) (x, y int) {
	s.Helper()
	s.see(text)
	rows := strings.Split(s.text(), "\n")
	for y := len(rows) - 1; y >= 0; y-- { // the ring is at the bottom
		if before, _, ok := strings.Cut(rows[y], text); ok {
			return cell.Width(before) + cell.Width(text)/2, y
		}
	}
	s.Fatalf("%q is not on the screen:\n%s", text, s.text())
	return
}

func (s *session) tap(x, y int) {
	s.mouse(0, x, y)
	s.up(x, y)
}

// ringSpots opens the ring, notes where its items are and closes it.
func (s *session) ringSpots(bx, by int) map[string][2]int {
	s.Helper()
	s.tap(bx, by)
	s.see("✕ ⢈⡇")
	at := map[string][2]int{}
	for _, word := range []string{"Back", "Tasks", "Read", "Quota", "Reload", "Next"} {
		x, y := s.spot(word)
		at[word] = [2]int{x, y}
	}
	s.tap(2, 2)
	s.until("the ring is closed", closed)
	return at
}

func closed(text string) bool { return strings.Contains(text, "● ⢈⡇") }

// A finger on the bytes a phone sends: hold, slide and let go on each item.
func TestRingSlide(t *testing.T) {
	p := newPlace(t, nil)
	s := terminal(t, 45, 38, p.env, "watch", "--demo")
	s.see("Switch the backups", "Hold and slide, or just tap")
	bx, by := 22, 36
	at := s.ringSpots(bx, by)
	slide := func(word string) { s.pull(bx, by, at[word][0], at[word][1]) }

	s.mouse(0, bx, by)
	s.mouse(32, at["Tasks"][0], at["Tasks"][1])
	s.see("●  Tasks by mate")
	if _, y := s.spot("●  Tasks by mate"); y >= at["Tasks"][1]-2 {
		t.Errorf("the large name is in row %d, under a finger in row %d", y, at["Tasks"][1])
	}
	s.up(at["Tasks"][0], at["Tasks"][1])
	s.see("╭─ Tasks by mate", "Release notes", "Work ledger")
	s.until("no hint", func(t string) bool { return !strings.Contains(t, "Hold and slide") })
	slide("Read")
	s.see("╭─ Read closely", "Background")
	for range 6 { // a page scrolls with a finger
		s.pull(20, 28, 20, 4)
	}
	s.see("RECOMMEND: Switch")
	slide("Quota")
	s.see("╭─ Accounts", "studio")
	slide("Back")
	s.see("╭─ Read closely", "RECOMMEND: Switch") // and it is where it was
	slide("Back")
	s.see("╭─ Tasks by mate")
	slide("Back")
	s.see("Storage · Backups")
	slide("Next")
	s.see(databases)
	slide("Reload")
	s.until("the ring is closed", closed)
	s.see(databases)
	slide("Back")
	s.see("Switch the backups")

	s.mouse(0, bx, by) // to an item, back to the middle: nothing
	s.mouse(32, at["Quota"][0], at["Quota"][1])
	s.see("■  Quota")
	s.mouse(32, bx, by)
	s.up(bx, by)
	s.until("the ring is closed", closed)
	s.see("Switch the backups", "7 waiting for you")
	s.press("\x03")
	s.back("0")
}

// Terminals differ in what they send for a finger.
func TestRingTap(t *testing.T) {
	p := newPlace(t, nil)
	s := terminal(t, 45, 38, p.env, "watch", "--demo")
	s.see("Switch the backups")
	bx, by := 22, 36
	at := s.ringSpots(bx, by)

	s.tap(bx, by) // tap, tap
	s.see("✕ ⢈⡇")
	s.tap(at["Quota"][0], at["Quota"][1])
	s.see("╭─ Accounts")
	s.mouse(0, bx, by) // a press and a release, and nothing between them
	s.up(at["Back"][0], at["Back"][1])
	s.see("Storage · Backups")

	s.tap(bx, by) // the wheel for a finger that slides: nothing at all
	s.see("✕ ⢈⡇")
	for range 6 {
		s.mouse(64, at["Read"][0], at["Read"][1])
		s.mouse(65, at["Read"][0], at["Read"][1])
	}
	time.Sleep(200 * time.Millisecond)
	s.see("✕ ⢈⡇", "Switch the backups")
	s.tap(2, 2)
	s.until("the ring is closed", closed)

	x, y := s.spot("Half the price") // over the lane of a choice a tap only closes the ring
	time.Sleep(time.Second)
	s.tap(bx, by)
	s.see("✕ ⢈⡇")
	s.tap(x, y)
	s.until("the ring is closed", closed)
	time.Sleep(300 * time.Millisecond)
	s.see("7 waiting for you", "Switch the backups")

	s.press("half a thought") // the words stay while the ring goes round
	s.see("half a thought")
	for _, word := range []string{"Next", "Tasks", "Back", "Back"} {
		s.tap(bx, by)
		s.see("✕ ⢈⡇")
		s.tap(at[word][0], at[word][1])
		s.until("the ring is closed", closed)
	}
	s.see("Switch the backups")
	s.press("\x1b[F")
	s.see("half a thought")
	s.press("\x03")
	s.back("0")
}

func TestRingOtherSize(t *testing.T) {
	p := newPlace(t, nil)
	s := terminal(t, 45, 38, p.env, "watch", "--demo", "--motion", "less")
	s.see("Switch the backups")
	s.mouse(0, 22, 36)
	s.see("✕ ⢈⡇")
	s.resize(40, 24)
	s.until("the ring on the smaller screen", func(text string) bool {
		rows := strings.Split(text, "\n")
		return len(rows) >= 23 && strings.Contains(rows[22], "✕ ⢈⡇")
	})
	s.up(22, 20)
	x, y := s.spot("Quota")
	s.tap(x, y)
	s.see("╭─ Accounts")
	s.tap(20, 22)
	s.see("✕ ⢈⡇")
	s.resize(110, 32) // no ring beside the lanes
	s.see("esc close")
	s.until("no ring", func(text string) bool { return !strings.Contains(text, "✕ ⢈⡇") })
	s.press("\x03")
	s.back("0")

	s = terminal(t, 45, 38, append(p.env, "NO_COLOR=1"), "watch", "--demo")
	s.see("Switch the backups")
	s.tap(22, 36)
	x, y = s.spot("Tasks")
	s.tap(x, y)
	s.see("╭─ Tasks by mate")
	s.press("\x03")
	s.back("0")
}

// mouse sends what a terminal sends: press 0, drag 32, move 35. x and y count
// from 0. up is the release of the button.
func (s *session) mouse(code, x, y int) { s.press(fmt.Sprintf("\x1b[<%d;%d;%dM", code, x+1, y+1)) }
func (s *session) up(x, y int)          { s.press(fmt.Sprintf("\x1b[<0;%d;%dm", x+1, y+1)) }

// pull presses at one cell, goes over every third one, and lets go at the last.
func (s *session) pull(x, y, tox, toy int) {
	s.mouse(35, x, y)
	s.mouse(0, x, y)
	for n := max(abs(tox-x), abs(toy-y)); n > 0; n -= 3 {
		s.mouse(32, tox-sign(tox-x)*min(n, abs(tox-x)), toy-sign(toy-y)*min(n, abs(toy-y)))
	}
	s.mouse(32, tox, toy)
	s.up(tox, toy)
}

func abs(n int) int { return max(n, -n) }

func sign(n int) int {
	switch {
	case n < 0:
		return -1
	case n > 0:
		return 1
	}
	return 0
}
