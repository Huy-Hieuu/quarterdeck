package demo

import (
	"testing"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/config"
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
			if len(a.Options) < 2 || a.What == "" {
				t.Errorf("%d:30 card without options or context: %+v", h, a)
			}
		}
		if open != 5 || len(s.Agents) != 5 || len(s.Accounts) != 5 || len(s.Week.Effect) != 4 {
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
