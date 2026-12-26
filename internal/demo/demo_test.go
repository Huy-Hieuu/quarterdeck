package demo

import (
	"testing"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/config"
	"github.com/Huy-Hieuu/quarterdeck/internal/deck"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
)

// The demo is what a stranger sees first, at any hour of any day.
func TestDemoTellsItsStoryAtAnyHour(t *testing.T) {
	f := New(config.Default())
	for h := range 24 {
		s := f.Snapshot(time.Date(2026, 3, 1, h, 30, 0, 0, time.Local))
		open := 0
		for _, a := range s.Asks {
			if a.Fold == "note" {
				continue
			}
			if a.Fold == "" {
				open++
			}
			if a.Form == nil && a.What == "" || len(a.Options) < 2 && !deck.Raw(&a) {
				t.Errorf("%d:30 card without options or context: %+v", h, a)
			}
		}
		if open != 8 || len(s.Agents) != 5 || len(s.Accounts) != 5 || len(s.Week.Effect) != 4 {
			t.Errorf("%d:30 open %d, agents %d, accounts %d, effect %d", h, open, len(s.Agents), len(s.Accounts), len(s.Week.Effect))
		}
	}
}

func TestDemoEvents(t *testing.T) {
	f := New(config.Default())
	bad := func() (n int) {
		for _, x := range f.Snapshot(time.Now()).Tasks {
			if x.State == model.Bad {
				n++
			}
		}
		return n
	}
	before, asks := bad(), len(f.Snapshot(time.Now()).Asks)
	if !f.Play("outage") || bad() <= before {
		t.Error("outage does not show")
	}
	if f.Play("question"); len(f.Snapshot(time.Now()).Asks) != asks+1 {
		t.Error("question does not show")
	}
	if f.Play("calm"); len(f.Snapshot(time.Now()).Asks) != 0 {
		t.Errorf("calm still asks: %+v", f.Snapshot(time.Now()).Asks)
	}
	if f.Play("nonsense") {
		t.Error("unknown event accepted")
	}
}

// What the invented agent does shows in the next picture: a date on another
// day, an account that is full again. Nothing else is taken.
func TestApply(t *testing.T) {
	f := New(config.Default())
	now := time.Date(2026, 12, 24, 14, 19, 0, 0, time.Local) // a Thursday
	before := f.Snapshot(now)
	date := before.Plan.Dates[0]
	if !f.Apply("move", date.ID, "6") {
		t.Fatal("a date does not move")
	}
	for _, d := range f.Snapshot(now).Plan.Dates {
		if d.ID != date.ID {
			continue
		}
		was, is := time.Unix(date.When, 0), time.Unix(d.When, 0)
		if is.Weekday() != time.Saturday || is.Hour() != was.Hour() || is.Minute() != was.Minute() || !is.After(now) {
			t.Errorf("%v moved to %v", was, is)
		}
	}
	account := func(name string) model.Account {
		for _, a := range f.Snapshot(now).Accounts {
			if a.Name == name {
				return a
			}
		}
		t.Fatalf("no account %s", name)
		return model.Account{}
	}
	was := account("lab")
	for range 3 { // it has one saved reset: more yeses use no more
		f.Apply("reset", "lab", "")
	}
	if a := account("lab"); a.Left != 100 || a.Resets != was.Resets-1 || a.Resets < 0 {
		t.Errorf("after the reset: %d%%, %d saved (were %d)", a.Left, a.Resets, was.Resets)
	}
	if a := account("studio"); a.Left == 100 {
		t.Error("another account is full too")
	}
	for _, bad := range [][3]string{{"move", date.ID, "9"}, {"move", date.ID, "soon"}, {"pay", "lab", ""}, {"", "", ""}} {
		if f.Apply(bad[0], bad[1], bad[2]) {
			t.Errorf("%q is done", bad)
		}
	}
	if !f.Apply("nudge", "x", "") || !f.Apply("pass", "", "") {
		t.Error("a message is not taken")
	}
}
