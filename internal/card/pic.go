package card

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
)

// Pic is the picture of a decision: how it works now, and what each choice
// changes. It is written as short lists; in memory the parts have names. A
// picture that is not sound is never kept, so what draws it need not check.
type Pic struct {
	Kind    string   // flow, time or bars
	Nodes   []Node   // flow: the boxes from left to right. time: the points, Sub says when
	Links   [][2]int // flow: from and to, as places in Nodes
	Rows    []Bar    // bars
	Unit    string   // bars
	Focus   string   // the part the question is about
	Choices []Choice // one for each option, in the same order
}

// Node is a box of a flow or a point in time.
type Node struct{ ID, Label, Sub string }

// Bar is one number.
type Bar struct {
	ID, Label string
	Value     float64
}

// Choice is what one option changes.
type Choice struct {
	Add  []Added
	Drop []string
	Set  map[string]string  // new small words, or a new time
	To   map[string]float64 // bars: new numbers
	Say  string             // what follows from it, in one short line
}

// Added is a part that is only there with this choice.
type Added struct {
	Node
	From, To string // flow: the boxes it leaves and enters, either may be empty
	After    string // time: the point it follows
}

type rawPic struct {
	Kind    string              `json:"kind"`
	Nodes   [][]string          `json:"nodes,omitempty"`
	Links   [][]string          `json:"links,omitempty"`
	Points  [][]string          `json:"points,omitempty"`
	Rows    [][]json.RawMessage `json:"rows,omitempty"`
	Unit    string              `json:"unit,omitempty"`
	Focus   string              `json:"focus"`
	Choices []rawChoice         `json:"choices"`
}

type rawChoice struct {
	Add  [][]string                 `json:"add,omitempty"`
	Drop []string                   `json:"drop,omitempty"`
	Set  map[string]json.RawMessage `json:"set,omitempty"`
	Say  string                     `json:"say,omitempty"`
}

const (
	maxParts = 12 // of one picture; the page has no room for more
	maxWord  = 40 // cells of one word group, whatever the guide says
)

// parsePic reads a picture for a card with n options.
func parsePic(b []byte, n int) (*Pic, error) {
	var r rawPic
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, fmt.Errorf("pic: %w", err)
	}
	p := &Pic{Kind: r.Kind, Unit: word(r.Unit), Focus: r.Focus}
	ids := map[string]bool{}
	put := func(id string) error {
		if id == "" || ids[id] {
			return fmt.Errorf("pic: the id %q is empty or used twice", id)
		}
		ids[id] = true
		return nil
	}
	switch r.Kind {
	case "flow", "time":
		list, least := r.Nodes, 2
		if r.Kind == "time" {
			list, least = r.Points, 3
		}
		for _, x := range list {
			if len(x) < least {
				return nil, errors.New("pic: a part has too few words")
			}
			if err := put(x[0]); err != nil {
				return nil, err
			}
			nd := Node{ID: x[0], Label: word(x[1]), Sub: word(get(x, 2))}
			if r.Kind == "time" {
				nd.Label, nd.Sub = nd.Sub, nd.Label
			}
			if nd.Label == "" {
				return nil, fmt.Errorf("pic: %q has no words", x[0])
			}
			p.Nodes = append(p.Nodes, nd)
		}
		if len(p.Nodes) < 2 || len(p.Nodes) > maxParts {
			return nil, errors.New("pic: it needs 2 or more parts, and not too many")
		}
		for _, l := range r.Links {
			if len(l) != 2 || p.Place(l[0]) < 0 || p.Place(l[1]) < 0 {
				return nil, errors.New("pic: a link names a box that is not there")
			}
			// The boxes stand in one row, so a link joins two neighbours.
			if p.Place(l[0])+1 != p.Place(l[1]) {
				return nil, errors.New("pic: a link must go to the next box")
			}
			p.Links = append(p.Links, [2]int{p.Place(l[0]), p.Place(l[1])})
		}
		if r.Kind == "flow" && len(p.Links) == 0 {
			return nil, errors.New("pic: a flow needs links")
		}
	case "bars":
		for _, x := range r.Rows {
			var id, label string
			var v float64
			if len(x) != 3 || json.Unmarshal(x[0], &id) != nil || json.Unmarshal(x[1], &label) != nil || json.Unmarshal(x[2], &v) != nil || !amount(v) {
				return nil, errors.New("pic: a row is [id, words, number], the number from 0 to 100")
			}
			if err := put(id); err != nil {
				return nil, err
			}
			p.Rows = append(p.Rows, Bar{id, word(label), v})
		}
		if len(p.Rows) == 0 || len(p.Rows) > maxParts {
			return nil, errors.New("pic: bars need rows, and not too many")
		}
	default:
		return nil, fmt.Errorf("pic: kind must be flow, time or bars, not %q", word(r.Kind))
	}
	if !ids[r.Focus] {
		return nil, fmt.Errorf("pic: focus %q is no part of it", word(r.Focus))
	}
	if len(r.Choices) < n || n == 0 {
		return nil, fmt.Errorf("pic: %d options but %d choices", n, len(r.Choices))
	}
	extra := map[string]bool{}
	for _, c := range r.Choices[:n] {
		x, err := p.choice(c, ids, extra)
		if err != nil {
			return nil, err
		}
		p.Choices = append(p.Choices, x)
	}
	if len(ids)+len(extra) > maxParts {
		return nil, errors.New("pic: too many parts")
	}
	return p, nil
}

func (p *Pic) choice(c rawChoice, ids, extra map[string]bool) (Choice, error) {
	out := Choice{Say: word(c.Say)}
	no := func(id string) (Choice, error) {
		return Choice{}, fmt.Errorf("pic: a choice names %q, which is not there", word(id))
	}
	for _, id := range c.Drop {
		if !ids[id] {
			return no(id)
		}
		out.Drop = append(out.Drop, id)
	}
	for id, v := range c.Set {
		if !ids[id] {
			return no(id)
		}
		if p.Kind == "bars" {
			var n float64
			if json.Unmarshal(v, &n) != nil || !amount(n) {
				return Choice{}, errors.New("pic: set needs a number from 0 to 100")
			}
			if out.To == nil {
				out.To = map[string]float64{}
			}
			out.To[id] = n
			continue
		}
		var s string
		if json.Unmarshal(v, &s) != nil {
			return Choice{}, errors.New("pic: set needs words")
		}
		if out.Set == nil {
			out.Set = map[string]string{}
		}
		out.Set[id] = word(s)
	}
	if p.Kind == "bars" && len(c.Add)+len(c.Drop) > 0 {
		return Choice{}, errors.New("pic: bars know only set")
	}
	for _, x := range c.Add {
		if len(x) < 3 || x[0] == "" || ids[x[0]] || word(x[1]) == "" {
			return Choice{}, errors.New("pic: an added part needs its own id and words")
		}
		extra[x[0]] = true
		a := Added{Node: Node{ID: x[0]}}
		if p.Kind == "time" {
			a.Sub, a.Label, a.After = word(x[1]), word(x[2]), get(x, 3)
			if a.Label == "" {
				return Choice{}, errors.New("pic: an added point needs words")
			}
			if a.After != "" && !ids[a.After] {
				return no(a.After)
			}
		} else {
			a.Label, a.From, a.To, a.Sub = word(x[1]), x[2], get(x, 3), word(get(x, 4))
			for _, id := range []string{a.From, a.To} {
				if id != "" && !ids[id] {
					return no(id)
				}
			}
			if a.From == "" && a.To == "" {
				return Choice{}, errors.New("pic: an added box needs a box it leaves or enters")
			}
		}
		out.Add = append(out.Add, a)
	}
	return out, nil
}

func amount(v float64) bool { return !math.IsNaN(v) && v >= 0 && v <= 100 }

func get(l []string, i int) string {
	if i < len(l) {
		return l[i]
	}
	return ""
}

func word(s string) string { return cell.Cut(cell.Clean(s), maxWord) }

// Place is the position of a part, -1 when it is not there.
func (p *Pic) Place(id string) int {
	return slices.IndexFunc(p.Nodes, func(n Node) bool { return n.ID == id })
}

// UnmarshalJSON reads what MarshalJSON writes: the short form of the file.
func (p *Pic) UnmarshalJSON(b []byte) error {
	var r struct {
		Choices []json.RawMessage `json:"choices"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return err
	}
	x, err := parsePic(b, len(r.Choices))
	if err == nil {
		*p = *x
	}
	return err
}

// MarshalJSON writes the short form, cleaned.
func (p *Pic) MarshalJSON() ([]byte, error) {
	r := rawPic{Kind: p.Kind, Unit: p.Unit, Focus: p.Focus}
	raw := func(v any) json.RawMessage { b, _ := json.Marshal(v); return b } // only strings and numbers
	for _, n := range p.Nodes {
		if p.Kind == "time" {
			r.Points = append(r.Points, []string{n.ID, n.Sub, n.Label})
		} else {
			r.Nodes = append(r.Nodes, []string{n.ID, n.Label, n.Sub})
		}
	}
	for _, l := range p.Links {
		r.Links = append(r.Links, []string{p.Nodes[l[0]].ID, p.Nodes[l[1]].ID})
	}
	for _, b := range p.Rows {
		r.Rows = append(r.Rows, []json.RawMessage{raw(b.ID), raw(b.Label), raw(b.Value)})
	}
	for _, c := range p.Choices {
		x := rawChoice{Drop: c.Drop, Say: c.Say}
		for _, a := range c.Add {
			if p.Kind == "time" {
				x.Add = append(x.Add, []string{a.ID, a.Sub, a.Label, a.After})
			} else {
				x.Add = append(x.Add, []string{a.ID, a.Label, a.From, a.To, a.Sub})
			}
		}
		if len(c.Set)+len(c.To) > 0 {
			x.Set = map[string]json.RawMessage{}
		}
		for id, v := range c.Set {
			x.Set[id] = raw(v)
		}
		for id, v := range c.To {
			x.Set[id] = raw(v)
		}
		r.Choices = append(r.Choices, x)
	}
	return json.Marshal(r)
}
