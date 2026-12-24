package screen

import (
	"net/url"
	"strconv"
	"strings"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
)

// card collects the rows of one decision.
type card struct {
	*View
	out lines
}

// text wraps a text under an indent. The first row may start with a lead.
func (c *card) text(style cell.Style, lead cell.Line, indent int, s string) {
	for i, row := range cell.Wrap(cell.Clean(s), c.Width-indent) {
		if i == 0 && lead != nil {
			c.out = append(c.out, append(lead.Pad(indent), cell.T(style, row)))
			continue
		}
		c.out = append(c.out, cell.Line{cell.Gap(indent), cell.T(style, row)})
	}
}

func (c *card) blank() { c.out = append(c.out, nil) }

// Card is one decision in full: what it is, the options with the
// recommendation, the links, and what was asked about it.
func (v *View) Card(a *model.Ask) []cell.Line {
	c := &card{View: v}
	w := v.W
	head := cell.Line{v.project(a)}
	if a.Name != "" && !strings.EqualFold(a.Name, a.Project) {
		head = append(append(head, dot...), cell.T(cell.Dim, a.Name))
	}
	c.out = append(c.out, head.Cut(c.Width))
	c.text(cell.Bold, nil, 0, a.Question)
	c.text(cell.Dim, nil, 0, a.Agent+", "+w.T("waited")+" "+w.Span(v.Now-a.Since))
	if a.What != "" {
		c.text(cell.Plain, nil, 0, a.What)
	}
	if a.Waits != "" {
		c.text(cell.Plain, nil, 0, w.T("onHold")+": "+a.Waits)
	}
	if a.Due > v.Now {
		c.text(cell.You, nil, 0, w.T("answerBy")+" "+w.When(a.Due, v.Now, true))
	}
	if a.Answer != nil {
		word, style := State(a.Answer), cell.Done
		if a.Open() {
			style = cell.Bad
		}
		c.text(style, nil, 0, w.T(word)+": "+a.Answer.Text)
	}
	if len(a.Options) > 0 {
		c.blank()
	}
	for i, o := range a.Options {
		lead, style := cell.Line{cell.Gap(3)}, cell.Bold
		if i < 9 {
			lead = cell.Line{cell.Gap(1), cell.T(cell.You, strconv.Itoa(i+1))}
		}
		c.text(style, lead, 4, o.Label)
		if o.Rec {
			c.text(cell.Done, nil, 4, w.T("recommended")+colon(o.Why))
		}
		if o.Detail != "" {
			c.text(cell.Dim, nil, 4, capital(o.Detail))
		}
	}
	if a.Recommend != "" {
		c.blank()
		c.text(cell.Plain, nil, 0, w.T("suggests")+": "+a.Recommend)
	}
	if len(a.Options) == 0 && a.Raw != "" {
		c.blank()
		c.text(cell.Dim, nil, 0, w.T("record")+": "+a.Raw)
		if a.Cut {
			c.text(cell.Dim, nil, 0, "["+w.T("cutText")+"]")
		}
	}
	if len(a.Links) > 0 {
		c.blank()
	}
	for _, l := range a.Links {
		if u, err := url.Parse(l.URL); err == nil { // an address is never cut, so it can be clicked
			c.out = append(c.out, cell.Line{cell.T(cell.Run, u.String())})
		}
	}
	for _, t := range a.Thread {
		c.turn(t)
	}
	return c.out
}

func (c *card) turn(t model.Turn) {
	c.blank()
	c.text(cell.Bold, cell.Line{cell.T(cell.Dim, "?")}, 2, t.Q)
	defer c.team(t)
	if t.Err != "" && t.Passed() {
		return
	}
	if t.Err != "" {
		word := c.W.Err[t.Err]
		if word == "" {
			word = c.W.Err["failed"]
		}
		c.text(cell.Bad, nil, 2, word)
		return
	}
	if t.A == "" && t.Unknown {
		t.A = c.W.T("notKnown")
	}
	for row := range strings.SplitSeq(t.A, "\n") {
		c.text(cell.Plain, nil, 2, row)
	}
	if t.Src != "" {
		c.text(cell.Dim, nil, 2, c.W.T("per")+" "+t.Src)
	}
}

// team is what came of a question that went on to the agents.
func (c *card) team(t model.Turn) {
	switch {
	case t.Team != "":
		c.text(cell.Plain, nil, 2, c.W.T("fleet")+": "+t.Team)
		if t.TeamSrc != "" {
			c.text(cell.Dim, nil, 2, c.W.T("per")+" "+t.TeamSrc)
		}
	case t.On != "":
		c.text(cell.Dim, nil, 2, c.W.Passing[t.On])
	}
}

// State is the word for an answer, as on the web page.
func State(a *model.Answer) string {
	switch a.State {
	case "failed", "sent", "sending":
		return a.State
	case "pending":
		return "sending"
	}
	return "chosen"
}

func colon(s string) string {
	if s == "" {
		return ""
	}
	return ": " + s
}

func capital(s string) string {
	r := []rune(s)
	return strings.ToUpper(string(r[:1])) + string(r[1:])
}
