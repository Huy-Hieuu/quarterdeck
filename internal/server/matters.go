package server

import (
	"errors"
	"slices"

	"github.com/Huy-Hieuu/quarterdeck/internal/deck"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/say"
	"github.com/Huy-Hieuu/quarterdeck/internal/state"
)

const (
	maxPins  = 300
	maxSeen  = 1000 // matters whose last look is kept
	maxTicks = 2000
)

// oldNews is how long a matter that was never opened counts as news.
const oldNews = 24 * 3600

// firstLook is the key in what was seen under which the first sight of any
// matter is kept. No matter can have it as its id: a file has no such name.
const firstLook = "*"

// matters writes on each matter what the person saw of it and what the person
// ticked off, and adds the pins.
func (h *Hub) matters(s *model.Snapshot) {
	if len(s.Matters) == 0 {
		return // a matter that is gone for a while keeps its marks: its writer may only have failed
	}
	now, changed := h.now().Unix(), false
	// On the first day with matters nothing is news: the person did not miss
	// what was there before quarterdeck looked. The demo comes with what was seen.
	if _, ok := h.state.Seen[firstLook]; !ok {
		told := slices.ContainsFunc(s.Matters, func(m model.Matter) bool { return m.Seen != 0 })
		for i := range s.Matters {
			if m := &s.Matters[i]; !told && h.state.Seen[m.ID] == 0 {
				h.state.Seen[m.ID] = m.At
			}
		}
		h.state.Seen[firstLook], changed = now, true
	}
	here := map[string]bool{}
	for i := range s.Matters {
		m := &s.Matters[i]
		if at, ok := h.state.Seen[m.ID]; ok {
			m.Seen = at
		} else if m.Seen == 0 {
			if m.At < now-oldNews { // it came old: that is no news
				m.Seen = m.At
			}
			// The first sight is kept: from now on only a look moves it, and
			// a matter nobody opened does not lose its mark with the days.
			h.state.Seen[m.ID], changed = m.Seen, true
		}
		copied := false
		for k := range m.Items {
			key := tickKey(m.ID, m.Items[k].ID)
			if t, ok := h.state.Ticks[key]; ok && t.Text == m.Items[k].Text && !m.Items[k].Done {
				if !copied { // the list belongs to the feed
					m.Items, copied = slices.Clone(m.Items), true
				}
				m.Items[k].Done, m.Items[k].Ticked = true, true
			}
			here[key] = true
		}
		here[m.ID] = true
	}
	// What a full store holds of matters and items that are gone makes room.
	if len(h.state.Seen) > maxSeen {
		for id := range h.state.Seen {
			if id != firstLook && !here[id] {
				delete(h.state.Seen, id)
				changed = true
			}
		}
	}
	if len(h.state.Ticks) > maxTicks/2 { // only when they are many: then the tick of an item that is gone, also for one read, goes
		for key := range h.state.Ticks {
			if !here[key] {
				delete(h.state.Ticks, key)
				changed = true
			}
		}
	}
	deck.Settle(s) // and what was ticked off asks nothing any more
	s.Pins = slices.Clone(h.state.Pins)
	if changed {
		h.persist()
	}
}

func tickKey(matter, item string) string { return matter + "\x00" + item }

// matterIn finds a matter in the last picture.
func (h *Hub) matterIn(id string) *model.Matter {
	if h.snap == nil {
		return nil
	}
	for i := range h.snap.Matters {
		if h.snap.Matters[i].ID == id {
			return &h.snap.Matters[i]
		}
	}
	return nil
}

// looked notes that the person saw a matter as it was at a time, or with
// firstLook as the id all of them as they are.
func (h *Hub) looked(id string, at int64) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.snap == nil {
		return false
	}
	changed := false
	for i := range h.snap.Matters {
		m := &h.snap.Matters[i]
		if id != firstLook && id != m.ID {
			continue
		}
		seen := m.At
		if id != firstLook {
			seen = min(at, m.At) // nobody saw what is not there yet
		}
		if seen > h.state.Seen[m.ID] {
			h.state.Seen[m.ID], changed = seen, true
		}
	}
	if changed {
		h.persist()
	}
	return changed
}

// The reasons a pin or a tick is refused, as keys of the words.
var (
	errGone = errors.New("rowGone")
	errFull = errors.New("pinFull")
)

// refusal says a reason in the language of the person.
func (h *Hub) refusal(err error) string { return say.In(h.cfg.Lang).T(err.Error()) }

// pin keeps an item of a matter, or words of the person, in sight. The item is
// copied: its writer may change it or take it away later.
func (h *Hub) pin(matter, item, text string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	m := h.matterIn(matter)
	if m == nil {
		return errGone
	}
	p := model.Pin{ID: NewToken()[:12], Matter: matter, Text: text, At: h.now().Unix()}
	if item != "" {
		k := slices.IndexFunc(m.Items, func(x model.Item) bool { return x.ID == item })
		if k < 0 {
			return errGone
		}
		if slices.ContainsFunc(h.state.Pins, func(p model.Pin) bool { return p.Matter == matter && p.Item == item }) {
			return nil // it is pinned: that is what was asked for
		}
		x := m.Items[k]
		p.Item, p.Text, p.Body, p.URL, p.Was = x.ID, x.Text, x.Body, x.URL, x.At
		if x.Who != "" && (x.Kind == model.ItemSaid || x.Kind == model.ItemOthers) {
			p.Text = x.Who + ": " + x.Text
		}
	} else if slices.ContainsFunc(h.state.Pins, func(p model.Pin) bool { return p.Matter == matter && p.Item == "" && p.Text == text }) {
		return nil // the same words twice are one note
	}
	if !goodText(p.Text) {
		return errGone
	}
	if len(h.state.Pins) >= maxPins {
		return errFull
	}
	h.state.Pins = append(slices.Clone(h.state.Pins), p) // a new list: the pictures that were sent keep theirs
	h.persist()
	return nil
}

// unpin takes a pin away.
func (h *Hub) unpin(id string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	at := slices.IndexFunc(h.state.Pins, func(p model.Pin) bool { return p.ID == id })
	if at < 0 {
		return nil // it is gone: that is what was asked for
	}
	h.state.Pins = slices.Delete(slices.Clone(h.state.Pins), at, at+1)
	h.persist()
	return nil
}

// tick notes that an item is over for the person: it was sent by hand, done
// somewhere else, or it does not matter any more. The file of the matters is
// not written, so the tick holds for as long as the item keeps its words.
// With back it takes the tick away.
func (h *Hub) tick(matter, item string, back bool) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	key := tickKey(matter, item)
	if back {
		delete(h.state.Ticks, key)
		h.persist()
		return nil
	}
	m := h.matterIn(matter)
	if m == nil {
		return errGone
	}
	k := slices.IndexFunc(m.Items, func(x model.Item) bool { return x.ID == item })
	if k < 0 {
		return errGone
	}
	if len(h.state.Ticks) >= maxTicks { // the oldest one makes room
		oldest := ""
		for k, t := range h.state.Ticks {
			if oldest == "" || t.At < h.state.Ticks[oldest].At {
				oldest = k
			}
		}
		delete(h.state.Ticks, oldest)
	}
	h.state.Ticks[key] = state.Tick{At: h.now().Unix(), Text: m.Items[k].Text}
	h.persist()
	return nil
}
