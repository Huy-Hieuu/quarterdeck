package watch

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/tty"
)

const (
	contract = "Send Mia the signed contract"
	photo    = "Which photo opens the shop page?"
)

func (s *stage) titles() (out []string) {
	for _, a := range s.open() {
		out = append(out, a.Question)
	}
	return out
}

func shows(list []string, s string) bool { return slices.Contains(list, s) }

// A row of the work file that has a card is not a second item, whether it names
// the card or only says the same.
func TestOneListWithoutTwins(t *testing.T) {
	s := newStage(t, "en", "dem")
	if list := s.titles(); len(list) != 9 || shows(list, "Choose the backup storage") || !shows(list, contract) || !shows(list, photo) {
		t.Errorf("%q", list)
	}
	s.feed(func(n *model.Snapshot) {
		for i := range n.Plan.Work {
			if a := n.Plan.Work[i].Ask; a != nil && a.Question == contract {
				a.Waits = n.Asks[0].Options[0].Reply
			}
		}
	})
	if shows(s.titles(), contract) {
		t.Error("the row says what a choice of a card says")
	}
	for _, r := range s.rows() {
		if r.title == contract {
			t.Error("and the ledger has it twice")
		}
	}
}

// What comes and goes moves neither the open item nor the lines, until the
// person moves.
func TestTheListStaysUnderTheEye(t *testing.T) {
	s := newStage(t, "en", "dem")
	s.press("down", "down")
	cur, order := s.cur, slices.Clone(s.order)
	first := order[0]
	s.feed(func(n *model.Snapshot) {
		n.Asks = slices.DeleteFunc(n.Asks, func(a model.Ask) bool { return a.ID == first }) // answered elsewhere
		n.Asks = slices.Insert(n.Asks, 0, model.Ask{ID: "new", Rev: "new", Agent: "data", Project: "Storage", Question: "A new one?", Due: s.clock.Add(time.Hour).Unix()})
	})
	if s.cur != cur || !slices.Equal(s.order, order) {
		t.Fatalf("%s is open, %q", s.cur, s.order)
	}
	if text := s.paint(140, 40).String(); !strings.Contains(text, " +1") {
		t.Errorf("nothing says that one is new\n%s", text)
	}
	s.press("down")
	if s.order[0] != "new" || slices.Contains(s.order, first) {
		t.Errorf("after a move: %q", s.order)
	}
	l := &luggage{}
	*l = *s.pack()
	n := newStage(t, "en", "dem")
	n.ui = newUI(s.opt)
	n.ui.now, n.link, n.ctx = s.ui.now, s.link, s.ctx
	n.unpack(l)
	if n.cur != s.cur || !slices.Equal(n.order, s.order) {
		t.Errorf("after a restart %s is open, not %s", n.cur, s.cur)
	}
}

// An answer to read stands under the decisions and is not one of them. Only a
// key takes it off the list, never the walk through it.
func TestAnswersToRead(t *testing.T) {
	s := newStage(t, "en", "dem")
	read := s.row("New checkout page")
	if n := len(s.order); s.order[n-2] != read || len(only(s.open(), true)) != 2 {
		t.Fatalf("%q", s.titles())
	}
	for range s.order {
		s.press("down")
	}
	if len(only(s.open(), true)) != 2 {
		t.Error("read by moving over it")
	}
	s.on(read)
	text := s.paint(140, 40).String()
	for _, want := range []string{"7 waiting for you", "2 unread", "1 / 2", "Not read yet", "You asked", "on an old phone?", "Yes. Tested on three phones", "shop/pull/204", "Write to first mate"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q\n%s", want, text)
		}
	}
	if strings.Contains(text, "/x") {
		t.Errorf("nothing to skip here\n%s", text)
	}
	s.feed(func(n *model.Snapshot) { // only the answers are left
		n.Asks = nil
		for i := range n.Plan.Work {
			if a := n.Plan.Work[i].Ask; a != nil && !a.Unread {
				n.Plan.Work[i].Ask = nil
			}
		}
	})
	s.press("down")
	s.wait(undoFor)
	if text = s.paint(140, 40).String(); strings.Contains(text, "For you to decide") || !strings.Contains(text, "Not read yet") || strings.Contains(text, "waiting for you") {
		t.Errorf("no decision is left\n%s", text)
	}
}

// Several answers in a row: the next one opens, the answered line stays for the
// time to take it back, and the last one can be opened again there.
func TestAnswerNextUndo(t *testing.T) {
	s := newStage(t, "en", "dem")
	order := slices.Clone(s.order)
	s.gives(order[0])
	s.gives(order[1])
	if s.cur != order[2] || !slices.Equal(s.order, order) || len(s.open()) != len(order)-2 {
		t.Fatalf("%s is open, %q", s.cur, s.order)
	}
	text := s.paint(140, 40).String()
	if n := strings.Count(text, "✓ "); n < 2 {
		t.Errorf("%d answered lines\n%s", n, text)
	}
	if s.press("down", "up"); s.cur != order[2] || !slices.Equal(s.order, order) {
		t.Errorf("a move while two lines are answered: %q", s.order)
	}
	delete(s.answered, order[1])
	s.backTo(order[1])
	if s.cur != order[1] || !slices.Equal(s.order, order) {
		t.Errorf("undo opens %s, %q", s.cur, s.order)
	}
	s.gives(order[1])
	s.clock = s.clock.Add(undoFor + time.Second)
	text = s.paint(140, 40).String()
	if strings.Contains(text, "✓ Switch the") {
		t.Errorf("the line stays for ever\n%s", text)
	}
}

// Words that were not sent and the talk belong to one item.
func TestEachItemKeepsItsTalk(t *testing.T) {
	s := newStage(t, "en", "dem")
	row, card := s.row(contract), s.order[0]
	said := func(n *model.Snapshot) {
		for a := range n.Every() {
			if a.ID == row {
				a.Thread = []model.Turn{{ID: "q", Q: "Which page is it?", On: "sent", Team: "Page three, at the bottom."}}
			}
		}
	}
	s.feed(said)
	s.on(row)
	if text := s.paint(140, 40).String(); !strings.Contains(text, "Page three") {
		t.Errorf("no talk\n%s", text)
	}
	s.write("and by w")
	s.key(tty.Key{Name: "esc"})
	s.on(card)
	if text := s.paint(140, 40).String(); strings.Contains(text, "Page three") || strings.Contains(text, "and by w") {
		t.Errorf("the talk of another item\n%s", text)
	}
	s.write("half")
	s.key(tty.Key{Name: "esc"})
	s.feed(said)
	s.on(row)
	if text := s.paint(140, 40).String(); !strings.Contains(text, "and by w") || strings.Contains(text, "half") || !strings.Contains(text, "Page three") {
		t.Errorf("it is not as it was left\n%s", text)
	}
}

// Enter on a waiting row of the ledger opens it, and Esc is back on that row.
func TestFromTheLedgerAndBack(t *testing.T) {
	for _, w := range []int{45, 140} {
		s := newStage(t, "en", "dem").phoneOf(w, 38)
		s.show("work")
		s.sel = slices.IndexFunc(s.rows(), func(r row) bool { return r.title == photo })
		at := s.sel
		s.key(tty.Key{Name: "enter"})
		if s.view != "" || s.current().Question != photo {
			t.Fatalf("%d: %q on %q", w, s.current().Question, s.view)
		}
		if s.narrow {
			s.stepBack()
		} else {
			s.key(tty.Key{Name: "esc"})
		}
		if s.view != "work" || s.sel != at {
			t.Errorf("%d: back on %q, row %d, not %d", w, s.view, s.sel, at)
		}
	}
}

// A row without choices has two that always work. Tomorrow is no way out when
// the deadline is before that.
func TestTomorrowWithANearDeadline(t *testing.T) {
	s := newStage(t, "en", "dem")
	id := s.row(contract)
	if o := s.find(id).Options; len(o) != 2 || o[0].Reply == "" || o[1].Reply != "" {
		t.Fatalf("%+v", o)
	}
	s.feed(func(n *model.Snapshot) {
		for a := range n.Every() {
			if a.ID == id {
				a.Due = s.clock.Add(5 * time.Hour).Unix()
			}
		}
	})
	s.on(id)
	s.choose(1)
	if s.held != "" || s.cur != id || !strings.Contains(s.toast, "before tomorrow") {
		t.Errorf("held %q, open %q, %q", s.held, s.cur, s.toast)
	}
	s.press("down", "up")
	if s.order[0] != id {
		t.Errorf("what is due today is not the first: %q", s.order)
	}
}

// The bell rings once for what is broken and for what is due within two hours,
// and never for what was there when the view opened.
func TestOnlyTwoThingsInterrupt(t *testing.T) {
	s := newStage(t, "en", "dem")
	cur, due, broken := s.cur, s.clock.Add(3*time.Hour).Unix(), false
	add := func(n *model.Snapshot) {
		n.Asks = append(n.Asks, model.Ask{ID: "d", Rev: "d", Agent: "data", Question: "In time?", Due: due}, model.Ask{ID: "e", Rev: "e", Agent: "data", Question: "Any day?"})
		if broken {
			n.Asks = append(n.Asks, model.Ask{ID: "u", Rev: "u", Work: true, Unread: true, Urgent: true, Question: "The shop is down", Says: []string{"Since 14:10."}})
		}
	}
	rang := func(want bool, toast string) {
		t.Helper()
		if s.bell != want || want && !strings.Contains(s.toast, toast) || s.cur != cur {
			t.Errorf("bell %v, %q, %s is open", s.bell, s.toast, s.cur)
		}
		s.bell, s.toast = false, ""
	}
	s.feed(add)
	rang(false, "")
	s.clock = s.clock.Add(61 * time.Minute)
	s.remind()
	rang(true, "Decide before 17:19: In time?")
	s.feed(add)
	rang(false, "")
	broken = true
	s.feed(add)
	rang(true, "Urgent: The shop is down")
	s.press("down")
	if s.order[0] != "u" {
		t.Errorf("what is broken is not the first: %q", s.order)
	}
	if text := s.paint(140, 40).String(); !strings.Contains(text, " Urgent") {
		t.Errorf("no name over it\n%s", text)
	}
	n := newStage(t, "en", "dem")
	n.ui = newUI(s.opt)
	n.ui.now, n.link, n.ctx = s.ui.now, s.link, s.ctx
	n.feed(add)
	if n.bell {
		t.Error("it rings when the view opens")
	}
}

// What was said before is under the answer, two lines of it, and all of it in
// the record.
func TestStoryOfASubject(t *testing.T) {
	s := newStage(t, "en", "dem")
	s.on(s.row("Trial restore from the new storage"))
	text := s.paint(140, 40).String()
	for _, want := range []string{"Now", "beside the old one", "Next", "switch off the old one", "Earlier · 3", "Second try"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q\n%s", want, text)
		}
	}
	if strings.Contains(text, "is ready") {
		t.Errorf("too much\n%s", text)
	}
	s.press("/v")
	if text = s.paint(140, 40).String(); !strings.Contains(text, "The new storage is ready.") || !strings.Contains(text, "All 1,204 files") {
		t.Errorf("not all of it\n%s", text)
	}
	s.phoneOf(45, 60).show("closely")
	if text = s.paint(45, 60).String(); !strings.Contains(text, "is ready.") {
		t.Errorf("not on a phone\n%s", text)
	}
}

// The whole card can be read on every screen: nothing of it is cut, it scrolls,
// and the keys of the choices work before the end is reached.
func TestCardGivesItsBackground(t *testing.T) {
	for _, size := range [][2]int{{45, 38}, {100, 30}, {170, 50}} {
		s := newStage(t, "en", "dark")
		s.paint(size[0], size[1])
		a := s.current()
		a.Options[0].Label = "Switch all nightly copies to the new one"
		a.Options[0].Undo = strings.Repeat("undone ", 11) + "lastundo"
		a.About = strings.Repeat("Words about it. ", 20) + "Lastword."
		seen, before := "", -1
		for s.scroll != before {
			before = s.scroll
			seen += s.paint(size[0], size[1]).String()
			s.wheel(4)
			s.paint(size[0], size[1])
		}
		for _, want := range []string{"Background", "Lastword.", "Gain", "Lose", "lastundo", "Why this choice", "If you do nothing", "Not known yet", "when the shop is busy.", "git.example.com/data/pull/91", "more ↓"} {
			if !strings.Contains(seen, want) {
				t.Errorf("%v: no %q", size, want)
			}
		}
		s.scroll, s.stay = 0, true
		s.key(tty.Key{Rune: ' '})
		s.paint(size[0], size[1])
		if s.typing != "" || s.scroll == 0 {
			t.Errorf("%v: a space does not scroll, typing %q", size, s.typing)
		}
	}
}

func TestOldCardSaysWhatItLacks(t *testing.T) {
	s := newStage(t, "en", "dark")
	s.paint(170, 50)
	a := s.current()
	a.About, a.Project, a.Name = "", "Shop · Storage", "Storage"
	text := s.paint(170, 50).String()
	if !strings.Contains(text, "This card does not have enough background") || strings.Contains(text, "Storage · Storage") {
		t.Error(text)
	}
}

// What comes in a focus is kept away and silent, and the page names it after.
func TestFocusKeepsNewThingsAway(t *testing.T) {
	s := newStage(t, "en", "dark")
	from := s.now().Unix() - 60
	snap := s.snap
	snap.Marks = append(snap.Marks, focusMark+strconv.FormatInt(from, 10))
	s.update(snap)
	before := len(s.open())
	a := snap.Asks[0]
	a.ID, a.Rev, a.Question, a.Since, a.Urgent, a.Fold, a.Answer = "new", "new1", "Stop the press?", from+30, true, "", nil
	snap.Asks = append(snap.Asks, a)
	s.bell = false
	s.update(snap)
	text := s.paint(140, 40).String()
	if len(s.open()) != before || s.bell || strings.Contains(text, "Stop the press?") {
		t.Fatalf("it came through: %d of %d, bell %v", len(s.open()), before, s.bell)
	}
	hasAll(t, text, " · 1 hidden", "· 1 urgent")
	snap.Marks = nil
	s.update(snap)
	if len(s.open()) != before+1 || !s.bell {
		t.Fatalf("it does not come after the focus: %d of %d, bell %v", len(s.open()), before, s.bell)
	}
	s.showBack()
	hasAll(t, s.paint(140, 40).String(), "New since", "Stop the press?")
}

// The box of the search takes every key, on a phone as well.
func TestFindOnBothScreens(t *testing.T) {
	for _, w := range []int{45, 140} {
		s := newStage(t, "en", "dark")
		s.paint(w, 38)
		s.showFind()
		s.key(tty.Key{Rune: 'q'})
		s.asking, s.hits = false, []model.Hit{{Title: "Old story", Lines: []string{"first line", "second line"}, Line: 1}}
		hasAll(t, s.paint(w, 38).String(), "› q", "Old story", "second line")
		s.key(tty.Key{Name: "down"})
		s.key(tty.Key{Name: "enter"})
		hasAll(t, s.paint(w, 38).String(), "first line")
		s.key(tty.Key{Name: "esc"})
		if s.view != "" || s.typing != "" {
			t.Fatalf("Esc leaves %q open, typing %q", s.view, s.typing)
		}
	}
}

func hasAll(t *testing.T, text string, list ...string) {
	t.Helper()
	for _, w := range list {
		if !strings.Contains(text, w) {
			t.Fatalf("no %q in\n%s", w, text)
		}
	}
}
