package watch

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/tty"
)

// ringAt is a cell in the middle of the drawn part of item i.
func ringAt(w, h, i int) (x, y int) {
	d := dialOf(w, h)
	n, sx, sy := 0, 0, 0
	for y := range h {
		for x := range w {
			if d.wedge(float64(x)+.5, float64(2*y+1)) == i {
				n, sx, sy = n+1, sx+x, sy+y
			}
		}
	}
	return sx / n, sy / n
}

func (s *stage) touch(name string, x, y int) {
	s.key(tty.Key{Name: name, X: x, Y: y})
	s.shown = s.paint(s.shown.W, s.shown.H)
}

func (s *stage) phoneOf(w, h int) *stage {
	s.shown = s.paint(w, h)
	return s
}

// tapItem opens the ring with a tap and taps item i.
func (s *stage) tapItem(i int) {
	w, h := s.shown.W, s.shown.H
	s.touch("press", w/2, h-2)
	s.touch("release", w/2, h-2)
	x, y := ringAt(w, h, i)
	s.touch("press", x, y)
	s.touch("release", x, y)
}

// A thumb needs a target of 9 columns and 3 rows for every item, on the
// smallest phone too.
func TestRingTargets(t *testing.T) {
	for _, size := range [][2]int{{40, 24}, {45, 38}, {60, 30}, {38, 22}} {
		w, h := size[0], size[1]
		d := dialOf(w, h)
		for i := range 6 {
			found := false
			for y := 0; y+3 <= h && !found; y++ {
				for x := 0; x+9 <= w && !found; x++ {
					found = true
					for k := range 27 {
						found = found && d.under(x+k%9, y+k/9, false) == i
					}
				}
			}
			if !found {
				t.Errorf("%dx%d: item %d has no target of 9 by 3", w, h, i)
			}
			x, y := ringAt(w, h, i)
			if got := d.under(x, y, true); got != i {
				t.Errorf("%dx%d: the middle of item %d is item %d", w, h, i, got)
			}
		}
	}
}

// Nothing of the ring lies on the card: the last row a finger can scroll to
// ends above the button.
func TestRingCoversNothing(t *testing.T) {
	s := newStage(t, "en", "dem").phoneOf(40, 24)
	s.key(tty.Key{Name: "end"})
	g := s.paint(40, 24)
	for y := range 24 {
		for x := range 40 {
			if _, z := g.At(x, y); z > 0 && y >= 21 {
				t.Fatalf("%q can be pressed at %d,%d, under the button", s.zones[z-1].name, x, y)
			}
		}
	}
	s.key(tty.Key{Rune: '/'}) // the box is above it as well
	if g := s.paint(40, 24); g.Row < 0 || g.Row >= 21 {
		t.Errorf("the cursor is in row %d", g.Row)
	}
}

func TestRingGestures(t *testing.T) {
	w, h := 45, 38
	bx, by := w/2, h-2
	qx, qy := ringAt(w, h, 3)
	start := func() *stage { return newStage(t, "en", "dem").phoneOf(w, h) }

	s := start()
	s.touch("press", bx, by)
	if !s.ring.open {
		t.Fatal("the ring does not open while the button is held")
	}
	s.touch("drag", qx, qy)
	if g := s.shown.String(); !strings.Contains(g, "■  Quota") {
		t.Errorf("the name is not shown in large:\n%s", g)
	}
	s.touch("drag", qx, 2) // far above the ring it is still that way
	if s.ring.lit != 3 {
		t.Errorf("far away item %d is lit", s.ring.lit)
	}
	s.touch("release", qx, 2)
	if s.view != "quota" || s.ring.open {
		t.Errorf("sliding opened %q, ring open %v", s.view, s.ring.open)
	}

	s = start() // to an item and back to the middle: nothing, and it closes
	s.touch("press", bx, by)
	s.touch("drag", qx, qy)
	s.touch("drag", bx, by)
	s.touch("release", bx, by)
	if s.view != "" || s.ring.open {
		t.Errorf("letting go in the middle: view %q, ring open %v", s.view, s.ring.open)
	}

	s = start() // held for long without a move, then let go: it closes
	s.touch("press", bx, by)
	s.wait(time.Second)
	s.touch("release", bx, by)
	if s.view != "" || s.ring.open {
		t.Error("a long press without a move leaves something open")
	}

	s = start() // only a press and a release, on the item
	s.touch("press", bx, by)
	s.touch("release", qx, qy)
	if s.view != "quota" {
		t.Errorf("without drags it opened %q", s.view)
	}

	s = start() // a tap at the edge of the button is a tap, not a way to an item
	s.touch("press", bx-6, by)
	s.touch("drag", bx-7, by)
	s.touch("release", bx-7, by)
	if !s.ring.open || s.view != "" {
		t.Errorf("a tap at the edge: ring open %v, view %q", s.ring.open, s.view)
	}
	s.touch("press", 3, 3) // and a tap somewhere else closes it, with nothing pressed under it
	s.touch("release", 3, 3)
	if s.ring.open || s.view != "" || s.held != "" {
		t.Error("a tap elsewhere does more than close the ring")
	}

	s = start() // two gestures before the screen is painted again
	for _, i := range []int{3, 1} {
		x, y := ringAt(w, h, i)
		s.key(tty.Key{Name: "press", X: bx, Y: by})
		s.key(tty.Key{Name: "drag", X: x, Y: y})
		s.key(tty.Key{Name: "release", X: x, Y: y})
	}
	if s.view != "tasks" {
		t.Errorf("the second of two quick gestures is lost, still on %q", s.view)
	}

	s = start() // the finger sends the wheel instead of drags
	s.touch("press", bx, by)
	for range 5 {
		s.touch("wheel-up", bx, by-2)
	}
	s.wait(time.Second)
	s.touch("release", bx, by)
	if !s.ring.open || s.view != "" || s.scroll != 0 {
		t.Errorf("wheel: ring open %v, view %q, scroll %d", s.ring.open, s.view, s.scroll)
	}
}

// With the ring open no choice under it can be picked, by a finger or a key.
func TestRingNeverAnswers(t *testing.T) {
	w, h := 45, 38
	for y := range h {
		for x := y % 6; x < w; x += 6 {
			s := newStage(t, "en", "dem").phoneOf(w, h)
			s.wait(time.Minute)
			s.touch("press", w/2, h-2)
			s.touch("release", w/2, h-2)
			s.touch("press", x, y)
			s.touch("release", x, y)
			if s.busy || s.held != "" || s.final != "" || s.putOff {
				t.Fatalf("a tap at %d,%d with the ring open answers", x, y)
			}
		}
	}
	s := newStage(t, "en", "dem").phoneOf(w, h)
	s.wait(time.Minute)
	s.touch("press", w/2, h-2)
	s.key(tty.Key{Rune: '1'})
	if s.busy || s.held != "" || s.ring.open {
		t.Error("a key under the ring answers")
	}
}

// What an item cannot do now is dim, keeps its place and does nothing.
func TestRingDim(t *testing.T) {
	s := newStage(t, "en", "dem").phoneOf(45, 38)
	if !s.ringItems()[0].off {
		t.Error("back is possible at the start")
	}
	s.tapItem(0)
	if !s.ring.open {
		t.Error("a tap on a dim item closes the ring")
	}
	s.key(tty.Key{Name: "esc"})
	s.phoneOf(45, 38)
	s.tapItem(1)
	if s.view != "tasks" || !s.ringItems()[1].off || s.ringItems()[0].off {
		t.Errorf("on %q: tasks dim %v, back dim %v", s.view, s.ringItems()[1].off, s.ringItems()[0].off)
	}
	s.feed(func(n *model.Snapshot) { n.Asks = n.Asks[:1] })
	if !s.ringItems()[5].off {
		t.Error("next is possible with one decision")
	}
}

// Back leads to the same decision, the same rows and the same words.
func TestRingBack(t *testing.T) {
	s := newStage(t, "en", "dem").phoneOf(45, 38)
	s.key(tty.Key{Rune: '/'})
	s.write("half a thought")
	s.tapItem(5) // the next decision
	first, second := s.snap.Asks[0].ID, s.snap.Asks[1].ID
	if s.cur != second || s.typing != "" {
		t.Fatalf("%s is open", s.cur)
	}
	s.key(tty.Key{Name: "pgdn"})
	s.shown = s.paint(45, 38)
	at := s.scroll
	if at == 0 {
		t.Fatal("nothing to scroll")
	}
	for _, i := range []int{2, 1, 3} { // read closely, tasks, quota
		s.tapItem(i)
	}
	views := []string{s.view}
	s.key(tty.Key{Name: "wheel-down"})
	for range 3 {
		s.tapItem(0)
		views = append(views, s.view)
	}
	if want := []string{"quota", "tasks", "closely", ""}; !slices.Equal(views, want) {
		t.Fatalf("the way back is %q, not %q", views, want)
	}
	if s.cur != second || s.scroll != at {
		t.Errorf("back at %s row %d, not %s row %d", s.cur, s.scroll, second, at)
	}
	s.tapItem(0)
	if s.cur != first || s.drafts[first] != "half a thought" {
		t.Errorf("back at %s with %q", s.cur, s.drafts[first])
	}
	// A decision that is gone is not a place to go back to.
	s.tapItem(5)
	s.feed(func(n *model.Snapshot) { n.Asks = n.Asks[1:] })
	if !s.ringItems()[0].off {
		t.Error("back leads to a decision that is answered")
	}
}

// A half typed value of a choice is kept, but not as an answer.
func TestRingKeepsValue(t *testing.T) {
	s := newStage(t, "en", "dem").phoneOf(45, 38)
	s.feed(func(n *model.Snapshot) {
		n.Asks[0].Options = []model.Option{{Label: "Other", Reply: "pay", Input: true}}
	})
	id := s.snap.Asks[0].ID
	s.wait(time.Minute)
	s.key(tty.Key{Rune: '1'})
	s.write("40 euros")
	s.tapItem(1)
	s.tapItem(0)
	if s.view != "" || s.final != id || s.finals[id] != "pay 40 euros" {
		t.Errorf("back at %q with %q", s.final, s.finals[id])
	}
	s.tapItem(0)
	if s.final != "" || s.drafts[id] != "pay 40 euros" {
		t.Errorf("after the last step %q, the box has %q", s.final, s.drafts[id])
	}
}

// A new version that starts in the same place still knows the way back.
func TestRingSurvivesRestart(t *testing.T) {
	s := newStage(t, "en", "dem").phoneOf(45, 38)
	s.tapItem(5)
	s.tapItem(3)
	b, err := json.Marshal(s.pack())
	if err != nil {
		t.Fatal(err)
	}
	l, first := &luggage{}, s.snap.Asks[0].ID
	if err := json.Unmarshal(b, l); err != nil {
		t.Fatal(err)
	}
	s = newStage(t, "en", "dem").phoneOf(45, 38)
	s.unpack(l)
	s.phoneOf(45, 38).tapItem(0)
	s.tapItem(0)
	if s.view != "" || s.cur != first {
		t.Errorf("back at %q, %s", s.view, s.cur)
	}
}

// Who reads a decision that is answered elsewhere does not end up in the text
// of another one.
func TestRingReadingEnds(t *testing.T) {
	s := newStage(t, "en", "dem").phoneOf(45, 38)
	s.tapItem(2)
	s.feed(func(n *model.Snapshot) { n.Asks = n.Asks[1:] })
	if s.view != "" {
		t.Errorf("still on %q", s.view)
	}
}

// While the keyboard of the phone is open the button is gone, and it comes
// back with the room. A half typed date is not lost to it either.
func TestRingAndKeyboard(t *testing.T) {
	s := newStage(t, "en", "dem").phoneOf(45, 38)
	s.key(tty.Key{Rune: '/'})
	s.write("half")
	for _, h := range []int{19, 25} {
		if s.paint(45, h); s.ringOn {
			t.Errorf("the button is there with %d rows and a keyboard", h)
		}
	}
	if s.paint(45, 38); !s.ringOn {
		t.Error("the button does not come back")
	}
	s = newStage(t, "en", "dem").phoneOf(45, 38)
	s.key(tty.Key{Rune: '+'})
	if s.paint(45, 38); !s.ringOn {
		t.Error("no button on the page of dates")
	}
	s.write("call Ana")
	if s.paint(45, 38); s.ringOn {
		t.Error("the ring could throw a half typed date away")
	}
}

// Another size leaves the ring open for a tap, and a wide screen has none.
func TestRingResize(t *testing.T) {
	s := newStage(t, "en", "dem").phoneOf(45, 38)
	s.touch("press", 22, 36)
	s.shown = s.paint(40, 24)
	x, y := ringAt(40, 24, 3)
	s.touch("release", x, y) // of a finger that came down on the old screen
	if !s.ring.open || s.view != "" {
		t.Errorf("after another size: ring open %v, view %q", s.ring.open, s.view)
	}
	s.touch("press", x, y)
	s.touch("release", x, y)
	if s.view != "quota" {
		t.Errorf("a tap after another size opened %q", s.view)
	}
	s.touch("press", 20, 22)
	if s.paint(110, 32); s.ring.open || s.ringOn {
		t.Error("a ring on a wide screen")
	}
	// The pages of the one column have a twin beside the card.
	for i, want := range map[int]string{1: "work", 2: "pic"} {
		s := newStage(t, "en", "dem").phoneOf(45, 38)
		s.tapItem(i)
		if s.paint(110, 32); s.view != want {
			t.Errorf("item %d is %q on a wide screen", i, s.view)
		}
	}
}
