package server

import (
	"cmp"
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/say"
)

const mostHits = 40

// lookFor looks for words in what is known now: decisions, work, dates, what was
// said and what was finished. Accents and capitals do not matter, and every
// word has to be there.
func (h *Hub) lookFor(w http.ResponseWriter, text string) {
	h.mu.Lock()
	snap := h.snap
	answers := make(map[string]model.Answer, len(h.state.Answers))
	for id, a := range h.state.Answers {
		answers[id] = a
	}
	h.mu.Unlock()
	hits := []model.Hit{}
	if snap != nil {
		hits = find(snap, answers, text)
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"hits": hits})
}

func find(s *model.Snapshot, answers map[string]model.Answer, text string) []model.Hit {
	out := []model.Hit{}
	need := strings.Fields(say.Bare(text))
	if len(need) == 0 {
		return out
	}
	all := func(s string) bool {
		s = say.Bare(s)
		return !slices.ContainsFunc(need, func(n string) bool { return !strings.Contains(s, n) })
	}
	add := func(x model.Hit, lines ...string) {
		x.Lines = slices.DeleteFunc(lines, func(l string) bool { return strings.TrimSpace(l) == "" })
		for i, l := range x.Lines {
			x.Lines[i] = cell.Clean(l)
		}
		if !all(x.Title + "\n" + x.Group + "\n" + strings.Join(x.Lines, "\n")) {
			return
		}
		// The line that has the words is the one to show.
		x.Line = slices.IndexFunc(x.Lines, all)
		if x.Line < 0 {
			x.Line = max(0, slices.IndexFunc(x.Lines, func(l string) bool {
				l = say.Bare(l)
				return slices.ContainsFunc(need, func(n string) bool { return strings.Contains(l, n) })
			}))
		}
		out = append(out, x)
	}
	past := func(list []model.Past) (out []string) {
		for _, p := range slices.Backward(list) {
			out = append(out, p.Text)
		}
		return out
	}
	known := map[string]bool{}
	for a := range s.Every() {
		known[a.ID] = true
		x := model.Hit{ID: a.ID, Kind: "card", Title: a.Question, Group: a.Project, At: a.Since, Open: a.Open() && a.Fold != "closed" && a.Fold != "answered"}
		if len(a.Links) > 0 {
			x.Link = a.Links[0].URL
		}
		lines := append(append([]string{a.What, a.Mine, a.About, a.Needs, a.Wait, a.Because, a.Unsure}, a.Says...), a.Stand, a.Next)
		if a.Answer != nil {
			lines = append(lines, a.Answer.Text)
		}
		for _, t := range a.Thread {
			lines = append(lines, t.Q, t.A, t.Team)
		}
		add(x, append(append(lines, past(a.Past)...), a.Raw)...)
	}
	if s.Plan != nil {
		for i := range s.Plan.Work {
			j := &s.Plan.Work[i]
			if j.Ask != nil { // it was looked at above
				continue
			}
			x := model.Hit{Title: j.Title, Group: j.Group, At: cmp.Or(j.Round, j.At)}
			if j.Proof != nil {
				x.Link = j.Proof.URL
			}
			add(x, append(append(append([]string{j.Mine}, j.Says...), j.Act, j.Waits, j.Next), past(j.Past)...)...)
		}
		for i := range s.Plan.Dates {
			d := &s.Plan.Dates[i]
			add(model.Hit{Kind: model.ItemDate, Title: d.Title, Group: d.Who, At: d.When}, d.Prep, d.Act)
		}
	}
	for i := range s.Done {
		d := &s.Done[i]
		x := model.Hit{Title: d.Name, Group: d.Agent, At: d.At}
		if len(d.Links) > 0 {
			x.Link = d.Links[0].URL
		}
		add(x, d.Text)
	}
	there := map[string]string{} // an item that is in the file, to the name of its matter
	for i := range s.Matters {
		m := &s.Matters[i]
		add(model.Hit{Matter: m.ID, Kind: "matter", Title: m.Title, Group: m.Group, At: m.At}, m.With, m.Now, m.Next)
		for k := range m.Items { // also what is over: an old thing is what one looks for
			x := &m.Items[k]
			add(model.Hit{Matter: m.ID, Item: x.ID, Kind: x.Kind, Title: x.Text, Group: m.Title, At: x.At, Open: x.Waits(), Link: x.URL}, x.Who, x.Body, x.Due)
			there[tickKey(m.ID, x.ID)] = m.Title
		}
		there[m.ID] = m.Title
	}
	for _, p := range s.Pins { // a pin of an item that is still there is found as that item
		if _, ok := there[tickKey(p.Matter, p.Item)]; !ok || p.Item == "" {
			add(model.Hit{Matter: p.Matter, Item: p.Item, Kind: "pin", Title: p.Text, Group: there[p.Matter], At: max(p.Was, p.At), Link: p.URL}, p.Body)
		}
	}
	for id, a := range answers { // to a question that is gone
		if !known[id] && a.Ask != "" {
			add(model.Hit{Title: a.Ask, At: a.At}, a.Text)
		}
	}
	// What still waits is first, then the newest.
	slices.SortStableFunc(out, func(a, b model.Hit) int {
		if a.Open != b.Open {
			if a.Open {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(b.At, a.At), cmp.Compare(a.Title, b.Title))
	})
	return out[:min(len(out), mostHits)]
}
