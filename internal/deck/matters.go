package deck

import (
	"regexp"
	"slices"
	"strings"

	"github.com/Huy-Hieuu/quarterdeck/internal/card"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/words"
)

// Questions makes a decision of every item of a matter that asks something, so
// that it is answered, put off and taken back like any other. mate is the one
// who gets the answers. A question that a card asks already stands on its card.
func Questions(s *model.Snapshot, mate string) {
	asked := map[string]bool{}
	for i := range s.Asks {
		if a := &s.Asks[i]; a.Fold != "closed" && a.Fold != Note {
			asked[strings.ToLower(a.Question)] = true
		}
	}
	for i := range s.Matters {
		m := &s.Matters[i]
		for k := range m.Items {
			x := &m.Items[k]
			if !x.Asks() {
				continue
			}
			a := itemAsk(m, x)
			a.Agent = mate
			if a.Rev = revision(a.Question, a.What, a.Options, a.Context, a.Form, a.Body, a.By); !asked[strings.ToLower(a.Question)] {
				s.Asks = append(s.Asks, a)
			}
		}
	}
}

func itemAsk(m *model.Matter, x *model.Item) model.Ask {
	a := model.Ask{ID: "matter/" + word(m.ID) + "/" + word(x.ID), Matter: m.ID, Item: x.ID, Name: m.Title, Project: m.Title,
		Asked: true, Since: x.At, Body: x.Body, By: x.Due, Form: x.Ask}
	if x.URL != "" {
		a.Links = []words.Link{{URL: x.URL, Label: x.URL}}
	}
	q := x.Ask
	if q == nil {
		a.Question, a.What = clause(x.Text)
		if s := toSay(x.Text); s != "" {
			a.Options = []model.Option{{Label: s, Reply: s}}
		}
		return a
	}
	a.Question, a.Stand = q.Q, q.Changed
	a.Context = card.Context{About: q.About, Because: q.Because, Unsure: q.Unsure}
	for _, s := range q.History {
		a.Past = append(a.Past, model.Past{Text: s})
	}
	for _, o := range q.Options {
		a.Options = append(a.Options, model.Option{Label: o.Label, Detail: o.Then, Reply: o.Reply, Rec: o.Recommended,
			Effect: card.Effect{Gain: o.Gain, Lose: o.Lose, Undo: q.Risk}})
	}
	return a
}

// word makes a name safe inside the id of a decision, where "#" and "/" part
// one name from the next.
func word(id string) string {
	return strings.Map(func(r rune) rune {
		if r == '#' || r == '/' || r == ' ' {
			return '-'
		}
		return r
	}, id)
}

// shortest is how many letters a clause needs to say what a line is about.
const shortest = 12

// clause parts the words of a line that was written in one piece: up to its
// first stop, and the rest.
func clause(s string) (head, rest string) {
	for i, r := range s {
		if i < shortest {
			continue
		}
		next := s[i+len(string(r)):]
		switch {
		case r == '?' && (next == "" || next[0] == ' '):
			return s[:i+1], strings.TrimSpace(next)
		case strings.ContainsRune(".:;", r) && strings.HasPrefix(next, " "):
			return s[:i], strings.TrimSpace(next)
		case r == ' ' && (strings.HasPrefix(next, "(") || strings.HasPrefix(next, "- ")):
			return s[:i], strings.TrimSpace(strings.TrimPrefix(next, "- "))
		}
	}
	return s, ""
}

var (
	sayRe = regexp.MustCompile(`(?i)(?:nhắn|trả lời|reply|answer|say|write)(?: with)?\s*:?\s*["“]([^"”]{1,80})["”]`)
	orRe  = regexp.MustCompile(`(?i)^\s*(?:,|/|hoặc|hay|or)\s*["“]`)
)

// toSay is the reply that a line names itself, as in: reply "go on". It is ""
// when the line names none, or more than one: which of them is meant is for
// the person to say.
func toSay(s string) string {
	found := sayRe.FindAllStringSubmatchIndex(s, -1)
	if len(found) != 1 || orRe.MatchString(s[found[0][1]:]) {
		return ""
	}
	return strings.TrimSpace(s[found[0][2]:found[0][3]])
}

// Raw reports a question of a matter that came in plain words, without parts.
func Raw(a *model.Ask) bool { return a.Item != "" && a.Form == nil }

// gone reports whether a decision is an item that is over.
func gone(s *model.Snapshot, a *model.Ask) bool {
	i := slices.IndexFunc(s.Matters, func(m model.Matter) bool { return m.ID == a.Matter })
	return i >= 0 && !slices.ContainsFunc(s.Matters[i].Items, func(x model.Item) bool { return x.ID == a.Item && x.Asks() })
}

// Settle closes the decisions of the items that were ticked off.
func Settle(s *model.Snapshot) {
	for i := range s.Asks {
		if a := &s.Asks[i]; a.Matter != "" && gone(s, a) {
			a.Fold = "closed"
		}
	}
}
