package plan

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/words"
)

const maxWork = 500

// Read reads the work file: what the first mate knows about dates and work.
// Rows without a title and unknown fields are left out.
func Read(b []byte, loc *time.Location) (*model.Plan, error) {
	var r struct {
		Checked string `json:"checked"`
		Dates   []struct {
			When, Title, Who, Prep, Act string
			Tentative                   bool
		} `json:"dates"`
		Work []struct {
			Title, Group, State, At, Proof, Waits, Act, Date, Checked, Mate string
		} `json:"work"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, err
	}
	text := func(s string) string { return cell.Cut(cell.Clean(s), maxTitle) }
	p := &model.Plan{File: true}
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
	for _, w := range r.Work[:min(len(r.Work), maxWork)] {
		x := model.Job{Title: text(w.Title), Group: text(w.Group), State: w.State, Waits: text(w.Waits), Act: text(w.Act), Mate: text(w.Mate)}
		switch w.State {
		case "done", "running", "you", "others", "planned":
		default:
			continue
		}
		if x.Title == "" {
			continue
		}
		x.At, _ = clock(w.At, loc)
		x.When, _ = clock(w.Date, loc)
		if x.Checked, _ = clock(w.Checked, loc); x.Checked == 0 {
			x.Checked = p.Checked
		}
		if l, ok := words.SafeLink(w.Proof); ok && w.Proof != "" {
			x.Proof = &l
		}
		p.Work = append(p.Work, x)
	}
	Sort(p.Dates)
	return p, nil
}
