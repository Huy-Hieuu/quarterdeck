//go:build darwin || linux

package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
)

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

// middle is the column between the decision and what stands beside it, or -1.
func middle(screen string) int {
	rows := strings.Split(screen, "\n")
	if len(rows) < 2 {
		return -1
	}
	for _, corner := range []string{"╮ ╭", "╮┃╭"} {
		if before, _, ok := strings.Cut(rows[1], corner); ok {
			return cell.Width(before) + 1
		}
	}
	return -1
}

// rowOf is the row of a title.
func rowOf(screen, title string) int {
	for y, row := range strings.Split(screen, "\n") {
		if strings.Contains(row, title) {
			return y
		}
	}
	return -1
}

func (s *session) middleAt(x int) {
	s.Helper()
	s.until(fmt.Sprint("the middle border at ", x), func(t string) bool { return middle(t) == x })
}

func (s *session) titleAt(title string, y int) {
	s.Helper()
	s.until(fmt.Sprint(title, " in row ", y), func(t string) bool { return rowOf(t, title) == y })
}

func TestDragTheMiddleBorder(t *testing.T) {
	p := newPlace(t, nil)
	p.fleet()
	s := terminal(t, 110, 32, p.env, "watch")
	s.open("Ship the cart?", "1 / 2")
	s.press("/")
	s.press("half a thought")
	s.see("┃ half a thought")
	const usual = 64
	s.middleAt(usual)

	// It lights up under the pointer, also one cell beside it.
	for _, x := range []int{usual - 1, usual, usual + 1} {
		s.mouse(35, x, 9)
		s.see("◂┃▸")
		s.mouse(35, 20, 3)
		s.until("dark again", func(t string) bool { return !strings.Contains(t, "◂┃▸") })
	}
	// Live: the border is there before the button is up, and does not jump.
	s.mouse(0, usual+1, 12)
	s.mouse(32, usual-9, 14)
	s.middleAt(usual - 10)
	s.mouse(32, 2, 14)
	s.middleAt(46) // the least
	s.mouse(32, usual-13, 20)
	s.up(usual-13, 20)
	s.middleAt(usual - 14)
	s.see("┃ half a thought", "2 waiting for you", "a Team", "d Dates")
	s.press(" x")
	s.see("┃ half a thought x")

	// It is a share: it holds for the next start and for another size.
	s.press("\x03")
	s.back("0")
	s = terminal(t, 110, 32, p.env, "watch")
	s.middleAt(usual - 14)
	s.resize(160, 45)
	s.middleAt(73)
	s.resize(45, 38) // one column: a drag scrolls, as ever
	s.see("2 waiting for you", "Ship the cart?")
	s.pull(20, 30, 20, 10)
	s.resize(110, 32)
	s.middleAt(usual - 14)

	// Far to the right there is nothing beside it any more.
	s.pull(usual-14, 10, 109, 10)
	s.until("one panel", func(t string) bool { return !strings.Contains(t, "a Team") && strings.Contains(t, "◂") })
	s.see("? keys")
	s.press("d") // a page needs its place
	s.see("esc close")
	s.press("\x1b")
	s.until("one panel again", func(t string) bool { return !strings.Contains(t, "esc close") && middle(t) < 0 })
	s.pull(109, 16, 70, 12)
	s.see("a Team")
	s.middleAt(70)

	// Two clicks bring the usual place back.
	for range 2 {
		s.mouse(0, 70, 20)
		s.up(70, 20)
	}
	s.middleAt(usual)
	s.press("\x03")
	s.back("0")
}

func TestDragOnlyBorders(t *testing.T) {
	p := newPlace(t, nil)
	p.fleet()
	s := terminal(t, 110, 32, p.env, "watch")
	s.open("Ship the cart?", "1 / 2")
	s.middleAt(64)
	at := rowOf(s.text(), "Ship it")
	s.pull(8, at, 64, at) // from a choice to the border
	s.pull(8, at, 8, at+6)
	s.pull(64, at, 50, at) // and from the border over a choice
	s.middleAt(50)
	s.pull(50, 10, 20, rowOf(s.text(), "Ship it"))
	time.Sleep(200 * time.Millisecond)
	s.see("2 waiting for you", "Ship the cart?")

	// The button came up outside of the window: only a move is heard.
	s.mouse(0, 46, 10)
	s.mouse(32, 60, 10)
	s.middleAt(60)
	s.mouse(35, 90, 10)
	s.mouse(35, 100, 12)
	s.mouse(32, 80, 10)
	time.Sleep(150 * time.Millisecond)
	s.middleAt(60)
	s.mouse(0, 60, 10) // or it comes up far below
	s.mouse(32, 56, 31)
	s.up(56, 200)
	s.middleAt(56)

	// The window changes its size under the button.
	s.mouse(0, 56, 10)
	s.mouse(32, 58, 10)
	s.resize(160, 45)
	s.until("the large screen", func(t string) bool { return rowOf(t, "1-9 pick") == 44 })
	s.mouse(32, 90, 10)
	s.middleAt(90)
	s.resize(60, 30)
	s.until("one column", func(t string) bool { return middle(t) < 0 && strings.Contains(t, "Later, until when?") })
	s.mouse(32, 30, 12)
	s.up(30, 12)
	s.see("Ship the cart?")
	s.resize(160, 45)
	s.middleAt(90)

	// A page beside the card moves too, and gives way.
	s.press("l")
	s.see("esc close")
	s.pull(90, 10, 100, 10)
	s.middleAt(100)
	s.pull(100, 10, 158, 10)
	s.until("one panel", func(t string) bool { return !strings.Contains(t, "esc close") && middle(t) < 0 })
	s.press("\x03")
	s.back("0")
}

func TestDragThePanels(t *testing.T) {
	p := newPlace(t, nil)
	p.six(false)
	s := terminal(t, 110, 40, p.env, "watch")
	s.see("5 waiting for you", "q Quota", "d Dates", "Up next")
	text := s.text()
	quota, dates, next := rowOf(text, "q Quota"), rowOf(text, "d Dates"), rowOf(text, "Up next")
	s.mouse(35, 90, quota-1)
	s.see("▴▾")
	s.pull(90, quota-1, 90, quota+1) // Team grows, Quota gives its rows
	s.titleAt("q Quota", quota+2)
	s.titleAt("d Dates", max(dates, quota+6))
	s.pull(95, quota+2, 95, quota+12) // the title row is the border too, and Dates give way
	s.titleAt("q Quota", quota+12)
	s.titleAt("d Dates", quota+16)
	s.pull(90, quota+16, 90, 2) // up, as far as both keep their least
	s.titleAt("d Dates", 10)
	s.titleAt("q Quota", 6)
	s.pull(30, next, 30, next-6)
	s.titleAt("Up next", next-6)
	s.see("Ship the Apple page?", "[c]", "Talk")
	s.pull(30, next-6, 30, 1) // the question, every choice and the box stay
	s.until("as far as it goes", func(t string) bool { return rowOf(t, "Up next") < next-6 })
	s.see("Ship the Apple page?", "[1]", "[2]", "[c]", "Talk")
	s.see("5 waiting for you")

	s.press("\x03")
	s.back("0")
	if b := p.read(".local/state/quarterdeck/panes.json"); !strings.Contains(b, `"team":0.`) || !strings.Contains(b, `"queue":0.`) {
		t.Errorf("kept %q", b)
	}
	s = terminal(t, 110, 40, p.env, "watch")
	s.titleAt("d Dates", 10)
	s.titleAt("q Quota", 6)
	s.click("q Quota") // a title is still a title
	s.see("esc close")
	s.press("\x1b")
	s.see("a Team")
	for _, y := range []int{9, 5} { // Dates, then Quota
		for range 2 {
			s.mouse(0, 100, y)
			s.up(100, y)
		}
		time.Sleep(100 * time.Millisecond)
	}
	s.titleAt("q Quota", quota)
	s.titleAt("d Dates", dates)
	s.press("\x03")
	s.back("0")

	p.write(".local/state/quarterdeck/panes.json", `{"decision":7,"team":-1,"queue":"x"}`)
	s = terminal(t, 110, 40, p.env, "watch")
	s.middleAt(64)
	s.press("\x03")
	s.back("0")
}

func TestMoveBordersWithKeys(t *testing.T) {
	p := newPlace(t, nil)
	p.six(false)
	s, next := p.installed(110, 40)
	s.see("5 waiting for you", "Up next")
	s.middleAt(64)
	dates := rowOf(s.text(), "d Dates")
	s.press("<")
	s.middleAt(60)
	s.see("Border: Decisions │ Team")
	s.press("<")
	s.middleAt(56)
	s.press("s")
	s.see("Border: Team │ Quota")
	s.press("s")
	s.see("Border: Quota │ Dates", "▴▾")
	s.press(">>")
	s.titleAt("d Dates", dates+2)
	s.press("/")
	s.press("a < b, s.")
	s.see("┃ a < b, s.")
	s.middleAt(56)

	// The new start has the same borders and the same words.
	next(p.build())
	s.press("\x1b")
	time.Sleep(100 * time.Millisecond)
	pid := s.process()
	s.press("r")
	s.restarted(pid)
	s.see("seen "+time.Now().Format("15:"), "a < b, s.")
	s.middleAt(56)
	s.titleAt("d Dates", dates+2)
	for range 12 {
		s.press(">")
	}
	s.press("s")
	s.press("\x03")
	s.back("0")
}
