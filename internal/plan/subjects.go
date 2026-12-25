package plan

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/card"
	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/words"
)

// post is one line of the log of subjects.
type post struct {
	Subject, Kind, Title, Project, Body, Mine, Now, Next, Holder, Until, Card, At string
	Proof                                                                         []string
	Options                                                                       json.RawMessage
	Urgent                                                                        bool
}

// These belong to one question or one answer: the next one starts without them,
// and a note never changes them.
var ofOne = append([]string{"body", "mine", "options", "card", "urgent"}, ofCard...)

// ofCard are the fields a question shares with a decision card.
var ofCard = []string{"about", "needs", "wait", "because", "unsure"}

type subject struct {
	last   map[string]json.RawMessage // of each field, its last value
	past   []model.Past
	at     int // which of them is the open question or answer
	asks   bool
	closed bool
}

const maxPast = 50

// Subjects reads the log of subjects: one JSON object per line, only ever
// added to. The last value of each field is how a subject stands, the older
// lines are its history. bad counts the lines that cannot be used.
func Subjects(b []byte, loc *time.Location) (out []model.Job, bad int) {
	known, order := map[string]*subject{}, []string{}
	for len(b) > 0 {
		row, rest, whole := bytes.Cut(b, []byte("\n"))
		b = rest
		if row = bytes.TrimSpace(row); len(row) == 0 {
			continue
		}
		var x post
		m := map[string]json.RawMessage{}
		if json.Unmarshal(row, &x) != nil || json.Unmarshal(row, &m) != nil || x.Subject == "" || len(x.Subject) > 80 ||
			x.Kind != "ask" && x.Kind != "result" && x.Kind != "note" {
			if whole { // the last line may still be on its way
				bad++
			}
			continue
		}
		s := known[x.Subject]
		if s == nil {
			s = &subject{last: map[string]json.RawMessage{}, at: -1}
			known[x.Subject], order = s, append(order, x.Subject)
		}
		if x.Kind == "note" {
			s.closed = true
		} else {
			for _, k := range append(ofOne, "until") {
				delete(s.last, k)
			}
			s.at, s.asks, s.closed = len(s.past), x.Kind == "ask", false
		}
		for k, v := range m {
			switch {
			case x.Kind == "note" && slices.Contains(ofOne, k):
			case string(v) == "null", string(v) == `""`:
				delete(s.last, k)
			default:
				s.last[k] = v
			}
		}
		at, _ := clock(x.At, loc)
		said := x.Body
		if said == "" {
			said = x.Title
		}
		s.past = append(s.past, model.Past{At: at, Text: short(said)})
	}
	for _, id := range order {
		out = append(out, known[id].job(id, loc))
	}
	return out, bad
}

func short(s string) string { return cell.Cut(cell.Clean(s), maxTitle) }

func (s *subject) job(id string, loc *time.Location) model.Job {
	all, _ := json.Marshal(s.last)
	var x post
	json.Unmarshal(all, &x) // each line was read this way before
	j := model.Job{ID: id, Log: true, Title: short(x.Title), Group: short(x.Project), Mine: short(x.Mine), Stand: short(x.Now), Next: short(x.Next), Urgent: x.Urgent}
	if j.Title == "" {
		j.Title = short(id)
	}
	for _, l := range x.Proof {
		if l, ok := words.SafeLink(l); ok {
			j.Proof = &l
			break
		}
	}
	j.At, _ = clock(x.At, loc)
	timed := false
	if j.When, timed = clock(x.Until, loc); j.When > 0 {
		if j.Due = j.When; !timed {
			j.Due = time.Unix(j.When, 0).In(loc).AddDate(0, 0, 1).Unix() - 1
		}
	}
	mine := x.Holder == "" || strings.EqualFold(x.Holder, "you")
	switch {
	case s.asks && mine && !s.closed:
		j.State, j.Card, j.Own = "you", x.Card, &card.Card{}
		if x.Options != nil || s.last["about"] != nil {
			in := map[string]any{"id": "work", "project": x.Project, "question": j.Title, "options": x.Options}
			for _, k := range ofCard {
				if v, ok := s.last[k]; ok {
					in[k] = v
				}
			}
			row, _ := json.Marshal(in)
			if c, _, err := card.Parse(row); err == nil {
				j.Own = &c
			}
		}
		j.Own.Why = cell.Clean(x.Body)
	case !mine:
		j.State, j.Waits, j.Act = "others", short(x.Holder), j.Stand
	case !s.asks && s.at >= 0:
		j.State = "done"
	default:
		j.State, j.Act = "running", j.Stand
	}
	if s.at >= 0 {
		j.Round = max(s.past[s.at].At, 1)
		if !s.asks {
			for r := range strings.SplitSeq(x.Body, "\n") {
				if r = short(r); r != "" && len(j.Says) < maxNews {
					j.Says = append(j.Says, r)
				}
			}
			if len(j.Says) == 0 {
				j.Says = []string{j.Title}
			}
			j.Unread = true
		}
		s.past = slices.Delete(s.past, s.at, s.at+1)
	}
	j.Past = s.past[max(0, len(s.past)-maxPast):]
	return j
}

// Join adds the subjects to what the work file says. One with the id of a row
// there is the same piece of work, and the log knows it better.
func Join(p *model.Plan, subjects []model.Job) *model.Plan {
	if len(subjects) == 0 {
		return p
	}
	all := model.Plan{File: true}
	if p != nil {
		all = *p
	}
	all.Work = slices.Clone(all.Work)
	for _, s := range subjects {
		i := slices.IndexFunc(all.Work, func(j model.Job) bool { return j.ID == s.ID })
		if i < 0 {
			all.Work = append(all.Work, s)
			continue
		}
		if s.Group == "" {
			s.Group = all.Work[i].Group
		}
		all.Work[i] = s
	}
	return &all
}
