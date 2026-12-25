package plan

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/card"
	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/words"
)

const (
	maxWork = 500
	maxNews = 4 // lines of an answer
)

// asCard gives a row of the work file as a card, so that one check reads both.
func asCard(row json.RawMessage) []byte {
	m := map[string]json.RawMessage{}
	if json.Unmarshal(row, &m) != nil {
		return row
	}
	m["project"], m["question"] = m["group"], m["title"]
	if string(m["id"]) == `""` || m["id"] == nil {
		m["id"] = json.RawMessage(`"work"`)
	}
	b, err := json.Marshal(m)
	if err != nil {
		return row
	}
	return b
}

// Check says what is wrong with the rows that have options, one line for each.
// It reports false when b is not a work file.
func Check(b []byte) (says []string, ok bool) {
	var r struct {
		Work []json.RawMessage `json:"work"`
	}
	if json.Unmarshal(b, &r) != nil || r.Work == nil {
		return nil, false
	}
	for _, raw := range r.Work {
		var x struct {
			Title   string          `json:"title"`
			State   string          `json:"state"`
			Options json.RawMessage `json:"options"`
		}
		if err := json.Unmarshal(raw, &x); err != nil {
			says = append(says, err.Error())
		} else if x.State == "you" && x.Options != nil {
			if s := card.CheckRow(asCard(raw)); s != "" {
				says = append(says, x.Title+": "+s)
			}
		}
	}
	return says, true
}

// Read reads the work file: what the first mate knows about dates and work.
// Rows without a title and unknown fields are left out. A row whose options are
// not sound stays without them, and bad counts it.
func Read(b []byte, loc *time.Location) (p *model.Plan, bad int, err error) {
	var r struct {
		Checked string `json:"checked"`
		Dates   []struct {
			When, Title, Who, Prep, Act string
			Tentative                   bool
		} `json:"dates"`
		Work []json.RawMessage `json:"work"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, 0, err
	}
	text := func(s string) string { return cell.Cut(cell.Clean(s), maxTitle) }
	p = &model.Plan{File: true}
	p.Checked, _ = clock(r.Checked, loc)
	for _, d := range r.Dates[:min(len(r.Dates), maxWork)] {
		x := model.Date{Title: text(d.Title), Prep: text(d.Prep), Act: text(d.Act), From: "agent", Tentative: d.Tentative}
		if x.Title == "" {
			continue
		}
		x.When, x.Timed = clock(d.When, loc)
		sum := sha256.Sum256([]byte(d.When + "\x00" + d.Title))
		x.ID = "w" + hex.EncodeToString(sum[:5])
		// "you" and "agent" say whose turn it is; anything else is a name.
		switch strings.ToLower(d.Who) {
		case "you":
			x.Yours = true
		case "agent", "":
		default:
			x.Who = text(d.Who)
		}
		p.Dates = append(p.Dates, x)
	}
	for _, raw := range r.Work[:min(len(r.Work), maxWork)] {
		var w struct {
			ID, Title, Group, State, At, Proof, Waits, Act, Date, Checked, Mate, Card, Ask string
			News                                                                           []string
			Unread                                                                         bool
		}
		if err := json.Unmarshal(raw, &w); err != nil {
			return nil, 0, err
		}
		x := model.Job{ID: w.ID, Title: text(w.Title), Group: text(w.Group), State: w.State, Waits: text(w.Waits), Act: text(w.Act), Mate: text(w.Mate)}
		switch w.State {
		case "done", "running", "you", "others", "planned":
		default:
			continue
		}
		if x.Title == "" {
			continue
		}
		x.Mine = text(w.Ask)
		for _, s := range w.News[:min(len(w.News), maxNews)] {
			if s = text(s); s != "" {
				x.Says = append(x.Says, s)
			}
		}
		x.Unread = w.Unread && len(x.Says) > 0
		x.At, _ = clock(w.At, loc)
		timed := false
		if x.When, timed = clock(w.Date, loc); x.When > 0 {
			if x.Due = x.When; !timed {
				x.Due = time.Unix(x.When, 0).In(loc).AddDate(0, 0, 1).Unix() - 1
			}
		}
		if w.State == "you" {
			x.Card = w.Card
			c, picture, err := card.Parse(asCard(raw))
			if err != nil || picture != nil {
				bad++
			}
			if err == nil {
				x.Own = &c
			}
		}
		if x.Checked, _ = clock(w.Checked, loc); x.Checked == 0 {
			x.Checked = p.Checked
		}
		if l, ok := words.SafeLink(w.Proof); ok && w.Proof != "" {
			x.Proof = &l
		}
		p.Work = append(p.Work, x)
	}
	Sort(p.Dates)
	return p, bad, nil
}
