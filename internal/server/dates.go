package server

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/plan"
	"github.com/Huy-Hieuu/quarterdeck/internal/say"
	"github.com/Huy-Hieuu/quarterdeck/internal/state"
)

const (
	maxLine = 300 // characters of a date line
	// Every ten minutes the quota is noted, for the graph of twelve hours.
	sampleEvery = 600
	samples     = 72
)

var errBadDate = errors.New("a date needs one line of words")

// date does one thing with the dates of the person and returns the date it
// was about.
func (h *Hub) date(event, id, raw string, until int64) (model.Date, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.now()
	if h.closing {
		return model.Date{}, errClosed
	}
	if raw != "" && (!goodText(raw) || len([]rune(raw)) > maxLine) {
		return model.Date{}, errBadDate
	}
	switch event {
	case "", "look":
		if raw == "" {
			return model.Date{}, errBadDate
		}
		if event == "" {
			var err error
			if id, err = h.dates.Add(raw, h.cfg.Lang, now); err != nil {
				return model.Date{}, err
			}
		}
		l := plan.Parse(raw, now, h.cfg.Lang)
		d := model.Date{ID: id, Title: l.Title, Timed: l.Timed, From: "you", Yours: true, Raw: raw}
		if !l.When.IsZero() {
			d.When = l.When.Unix()
		}
		return d, nil
	case "back":
		return model.Date{ID: id}, h.dates.Restore(id, now)
	}
	d, ok := h.findDate(id)
	if !ok {
		return d, plan.ErrNoDate
	}
	switch event {
	case "edit":
		if raw == "" {
			return d, errBadDate
		}
		return d, h.dates.Edit(d, raw, h.cfg.Lang, now)
	case "move":
		if until < now.Unix() {
			return d, errBadDate
		}
		return d, h.dates.Move(d, time.Unix(until, 0), now)
	case "done", "gone":
		return d, h.dates.End(id, event == "done", now)
	}
	return d, errBadDate
}

// AddDate notes a date and says when it is: for a program that adds one and
// ends.
func (h *Hub) AddDate(raw string) (string, error) {
	d, err := h.date("", "", raw, 0)
	return DateLine(h.dateSays(d), d.Title), err
}

func (h *Hub) dateSays(d model.Date) string {
	return say.In(h.cfg.Lang).DateWord(d.When, h.now().Unix(), d.Timed)
}

// DateLine is a saved date in one line.
func DateLine(says, title string) string { return strings.Trim(says+" - "+title, " -") }

func (h *Hub) findDate(id string) (model.Date, bool) {
	var file []model.Date
	if h.snap != nil && h.snap.Plan != nil {
		file = h.snap.Plan.Dates
	}
	for _, d := range file {
		if d.ID == id {
			return d, true
		}
	}
	return model.Date{}, false
}

// plan puts the dates of the person next to those of the work file.
func (h *Hub) plan(s *model.Snapshot) {
	p := s.Plan
	if p == nil {
		p = &model.Plan{}
	}
	var err error
	given := p.Closed // what the source says is ticked off, until the person says otherwise here
	p.Closed = nil
	for _, d := range given {
		if h.dates.Said(d.ID) {
			d.Done = 0
			p.Dates = append(p.Dates, d)
		} else {
			p.Closed = append(p.Closed, d)
		}
	}
	p.Closed = append(p.Closed, h.dates.Closed(p.Dates, h.now())...)
	if p.Dates, err = h.dates.Merge(p.Dates, h.now()); err != nil {
		log.Print("dates: ", err)
	}
	s.Plan = p
}

// quota notes what every account has left and gives each its last hours.
func (h *Hub) quota(s *model.Snapshot, note bool) {
	known := map[string]int{}
	for _, a := range s.Accounts {
		if a.Known {
			known[a.Name] = a.Left
		}
	}
	list := h.state.Quota
	if note && len(known) > 0 && (len(list) == 0 || s.Now-list[len(list)-1].At >= sampleEvery) {
		h.state.Quota = append(list[max(0, len(list)-samples+1):len(list):len(list)], state.Sample{At: s.Now, Left: known})
		h.persist()
	}
	for i := range s.Accounts {
		a := &s.Accounts[i]
		if a.Past != nil || len(h.state.Quota) < 2 {
			continue
		}
		a.Past = make([]int, samples)
		seen := false
		for j := range a.Past {
			a.Past[j] = -1
		}
		for _, x := range h.state.Quota {
			slot := samples - 1 - int((s.Now-x.At)/sampleEvery)
			if v, ok := x.Left[a.Name]; ok && slot >= 0 && slot < samples {
				a.Past[slot], seen = v, true
			}
		}
		if !seen {
			a.Past = nil
		}
	}
}

func (h *Hub) postDate(w http.ResponseWriter, event, id, raw string, until int64) {
	d, err := h.date(event, id, raw, until)
	switch {
	case errors.Is(err, errBadDate):
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	case errors.Is(err, plan.ErrNoDate):
		http.Error(w, err.Error(), http.StatusConflict)
		return
	case err != nil:
		log.Print("dates: ", err)
		http.Error(w, "the date could not be saved", http.StatusInternalServerError)
		return
	}
	if event != "look" {
		h.Publish()
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(struct {
		model.Date
		Says string `json:"says"` // when it is, in words
	}{d, h.dateSays(d)})
}
