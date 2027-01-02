package server

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/state"
)

func (s *site) matter(id string) model.Matter {
	s.Helper()
	for _, m := range s.snap().Matters {
		if m.ID == id {
			return m
		}
	}
	s.Fatalf("no matter %q", id)
	return model.Matter{}
}

func (s *site) ok(path, body string, want bool) {
	s.Helper()
	if w := s.post(path, body); (w.Code < 300) != want {
		s.Fatalf("%s %s: %d %s", path, body, w.Code, w.Body)
	}
}

// On the first day nothing is news: the person missed nothing of what was
// there before quarterdeck looked. After that a matter is new when it comes or
// changes, until the person saw it, also over a restart. An old one that was
// never opened is not news.
func TestAMatterIsNewUntilItWasSeen(t *testing.T) {
	file := state.File{Dir: t.TempDir()}
	s := open(t, nil, nil, file)
	now := time.Now().Unix()
	dana := model.Matter{ID: "dana", Title: "Dana", At: now - 60}
	old := model.Matter{ID: "old", Title: "Old", At: now - 3*86400}
	s.feed.follow(dana, old)
	s.hub.Publish()
	if m, old := s.matter("dana"), s.matter("old"); m.New() || old.New() {
		t.Fatalf("at the first look: dana new %v, old new %v", m.New(), old.New())
	}
	dana.At = now - 30
	late := model.Matter{ID: "late", Title: "Late", At: now - 20}
	stale := model.Matter{ID: "stale", Title: "Stale", At: now - 3*86400}
	s.feed.follow(dana, old, late, stale)
	s.hub.Publish()
	if m, l, st := s.matter("dana"), s.matter("late"), s.matter("stale"); !m.New() || !l.New() || st.New() {
		t.Fatalf("after a change: dana new %v, a late one %v, an old late one %v", m.New(), l.New(), st.New())
	}
	s.ok("/api/looked", fmt.Sprintf(`{"id":"dana","until":%d}`, dana.At-5), true) // an older look changes nothing
	if m := s.matter("dana"); !m.New() {
		t.Fatal("seen by a look at what it was before")
	}
	s.ok("/api/looked", fmt.Sprintf(`{"id":"dana","until":%d}`, dana.At+99999), true) // nobody saw what is not there yet
	s.ok("/api/looked", `{"id":"","until":5}`, true)
	if m := s.matter("dana"); m.New() || m.Seen != dana.At {
		t.Fatalf("after a look: new %v, seen %d of %d", m.New(), m.Seen, dana.At)
	}
	s = open(t, nil, nil, file)
	s.feed.follow(dana, old, late, stale)
	s.hub.Publish()
	if m, l := s.matter("dana"), s.matter("late"); m.New() || !l.New() {
		t.Fatalf("after a restart: dana new %v, the late one %v", m.New(), l.New())
	}
	s.ok("/api/looked", `{"id":"*"}`, true) // all of them at once
	if l := s.matter("late"); l.New() {
		t.Fatal("still new after all were seen")
	}
	dana.At = now
	s.feed.follow(dana, old, late, stale)
	s.hub.Publish()
	if m := s.matter("dana"); !m.New() {
		t.Fatal("a change is no news")
	}
}

// A matter that came on Friday and was never opened is still news on Monday:
// only a look takes the mark, the days do not.
func TestNewsWaitsForALook(t *testing.T) {
	s := open(t, nil, nil, state.File{Dir: t.TempDir()})
	now := time.Now().Unix()
	dana := model.Matter{ID: "dana", Title: "Dana", At: now - 60}
	s.feed.follow(dana)
	s.hub.Publish() // the first day
	late := model.Matter{ID: "late", Title: "A new client", At: now - 20}
	s.feed.follow(dana, late)
	s.hub.Publish()
	if m := s.matter("late"); !m.New() {
		t.Fatal("a matter that just came is no news")
	}
	s.hub.now = func() time.Time { return time.Now().Add(60 * time.Hour) }
	s.hub.Publish()
	if m := s.matter("late"); !m.New() {
		t.Error("after a weekend the matter nobody opened is no news any more")
	}
}

// A line the person ticked off is over until its words change or the tick is
// taken back. That is kept over a restart, and it is refused for a line that
// is not there.
func TestALineIsTickedOff(t *testing.T) {
	file := state.File{Dir: t.TempDir()}
	s := open(t, nil, nil, file)
	now := time.Now().Unix()
	dana := model.Matter{ID: "dana", Title: "Dana", At: now, Items: []model.Item{
		{ID: "pay", Kind: model.ItemYou, Text: "Order the flour", At: now},
		{ID: "call", Kind: model.ItemOthers, Who: "Dana", Text: "Calls back", At: now}}}
	s.feed.follow(dana)
	s.hub.Publish()
	if m := s.matter("dana"); !m.Items[0].Waits() {
		t.Fatalf("at the start: %+v", m.Items[0])
	}
	s.ok("/api/tick", `{"id":"dana","key":"nothing"}`, false)
	s.ok("/api/tick", `{"id":"nobody","key":"pay"}`, false)
	s.ok("/api/tick", `{"id":"dana","key":"pay"}`, true)
	if m := s.matter("dana"); m.Items[0].Waits() || !m.Items[0].Done || !m.Items[0].Ticked || m.Items[1].Done {
		t.Fatalf("after the tick: %+v", m.Items)
	}
	if dana.Items[0].Done {
		t.Fatal("the tick wrote into the list of the feed")
	}
	s = open(t, nil, nil, file)
	s.feed.follow(dana)
	s.hub.Publish()
	if m := s.matter("dana"); !m.Items[0].Done {
		t.Fatal("the tick is gone after a restart")
	}
	s.ok("/api/tick", `{"id":"dana","key":"pay","event":"drop"}`, true)
	if m := s.matter("dana"); m.Items[0].Done || !m.Items[0].Waits() {
		t.Fatalf("after it was taken back: %+v", m.Items[0])
	}
	s.ok("/api/tick", `{"id":"dana","key":"pay"}`, true)
	dana.Items = []model.Item{{ID: "pay", Kind: model.ItemYou, Text: "Order the flour and the sugar", At: now}}
	s.feed.follow(dana)
	s.hub.Publish()
	if m := s.matter("dana"); m.Items[0].Done {
		t.Fatal("a line with other words is still ticked off")
	}
}

// A pin is a copy: it stays as it was when its item changes or goes away, and
// over a restart. It is found, and so is every item.
func TestPinsStay(t *testing.T) {
	file := state.File{Dir: t.TempDir()}
	s := open(t, nil, nil, file)
	now := time.Now().Unix()
	dana := model.Matter{ID: "dana", Title: "Dana Cakes", At: now, Items: []model.Item{
		{ID: "x", Kind: model.ItemSaid, Who: "Dana", Text: "The lemon cake first.", At: now},
		{ID: "old", Kind: model.ItemDecided, Text: "Four weeks, a fixed price.", At: now - 9000, Done: true}}}
	s.feed.follow(dana)
	s.hub.Publish()
	s.ok("/api/pin", `{"id":"dana","key":"x"}`, true)
	s.ok("/api/pin", `{"id":"dana","key":"x"}`, true) // once is enough, and a second time is no mistake
	if w := s.post("/api/pin", `{"id":"dana","key":"nothing"}`); w.Code != 409 || !strings.Contains(w.Body.String(), "This line does not exist now") {
		t.Fatalf("a pin of nothing: %d %s", w.Code, w.Body)
	}
	s.ok("/api/pin", `{"id":"nobody","text":"call her"}`, false)
	s.ok("/api/pin", `{"id":"dana","text":"  "}`, false)
	s.ok("/api/pin", `{"id":"dana","text":"Call her on Monday"}`, true)
	pins := s.snap().Pins
	if len(pins) != 2 || pins[0].Text != "Dana: The lemon cake first." || pins[0].Item != "x" || pins[0].Was != now || pins[1].Text != "Call her on Monday" || pins[1].Matter != "dana" {
		t.Fatalf("pins %+v", pins)
	}

	dana.Items = nil
	s = open(t, nil, nil, file)
	s.feed.follow(dana)
	s.hub.Publish()
	if pins = s.snap().Pins; len(pins) != 2 || pins[0].Text != "Dana: The lemon cake first." {
		t.Fatalf("after a restart without the item: %+v", pins)
	}
	hits := find(&model.Snapshot{Matters: []model.Matter{{ID: "dana", Title: "Dana Cakes", Items: []model.Item{
		{ID: "old", Kind: model.ItemDecided, Text: "Four weeks, a fixed price.", Done: true}}}}, Pins: pins}, nil, "fixed price")
	if len(hits) != 1 || hits[0].Matter != "dana" || hits[0].Item != "old" {
		t.Fatalf("what is over is not found: %+v", hits)
	}
	if hits = find(&model.Snapshot{Pins: pins}, nil, "monday"); len(hits) != 1 || hits[0].Matter != "dana" {
		t.Fatalf("a pin is not found: %+v", hits)
	}
	s.ok("/api/pin", `{"event":"drop","key":"`+pins[0].ID+`"}`, true)
	s.ok("/api/pin", `{"event":"drop","key":"`+pins[0].ID+`"}`, true) // it is off: that is what was asked for
	if pins = s.snap().Pins; len(pins) != 1 || pins[0].Text != "Call her on Monday" {
		t.Fatalf("after one was taken off: %+v", pins)
	}
}

// A question of a matter that was ticked off waits no more, and comes back
// with the tick.
func TestATickClosesItsQuestion(t *testing.T) {
	s := open(t, nil, nil, state.File{Dir: t.TempDir()})
	s.feed.follow(model.Matter{ID: "dana", Title: "Dana", At: 5, Items: []model.Item{{ID: "pay", Kind: model.ItemYou, Text: "Order the flour?", At: 5}}})
	s.feed.set(func(a, _ *model.Ask) { a.Matter, a.Item = "dana", "pay" })
	fold := func() string {
		s.hub.Publish()
		for _, a := range s.snap().Asks {
			if a.ID == "a" {
				return a.Fold
			}
		}
		return "gone"
	}
	if f := fold(); f == "closed" || f == "gone" {
		t.Fatalf("at the start: %q", f)
	}
	s.ok("/api/tick", `{"id":"dana","key":"pay"}`, true)
	if f := fold(); f != "closed" {
		t.Errorf("after the tick: %q", f)
	}
	s.ok("/api/tick", `{"id":"dana","key":"pay","event":"drop"}`, true)
	if f := fold(); f == "closed" {
		t.Error("the tick was taken back and the question did not come back")
	}
}

// An answer that nobody can undo later waits longer before it is sent.
func TestAFinalAnswerWaitsLonger(t *testing.T) {
	out := &sender{}
	s := open(t, nil, out, state.File{})
	s.hub.cfg.Deliver.Undo = 1
	s.feed.set(func(a, _ *model.Ask) { a.Form = &model.Question{Undo: model.UndoNo} })
	s.hub.Publish()
	s.post("/api/answer", `{"id":"a","rev":"1","text":"send it"}`)
	s.post("/api/answer", `{"id":"b","rev":"1","text":"yes"}`)
	wait(t, "the usual one is sent", func() bool { s.hub.Publish(); return s.answer("b").State == "sent" })
	if s.answer("a").State != "pending" {
		t.Errorf("the final one is %q already", s.answer("a").State)
	}
	if w := s.post("/api/undo", `{"id":"a"}`); w.Code != 204 {
		t.Errorf("undo: %d", w.Code)
	}
}
