package deck

import (
	"cmp"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"github.com/Huy-Hieuu/quarterdeck/internal/card"
	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/source"
	"github.com/Huy-Hieuu/quarterdeck/internal/words"
)

// captainHold is how a second mate reports a hold: words for the first mate,
// not for the person.
var captainHold = regexp.MustCompile(`(?i)^captain hold [\w.-]+\s*:\s*`)

const topicWidth = 44 // a longer name is a sentence, not a topic

// belongs says which project a decision is about and gives it a short name.
// It runs after the revision was taken: what it changes is only how the record
// reads, so an answer to it stays valid.
func (b *builder) belongs(h *source.Home, a *model.Ask, c card.Card) {
	id := strings.TrimPrefix(a.ID, h.Name)
	id, _, _ = strings.Cut(strings.TrimPrefix(id, "/"), "#")
	reported := id == ""
	if reported { // only a line of a second mate: its key may name the task
		id = strings.TrimPrefix(a.ID, h.Name+"#")
		if m := holdKey.FindStringSubmatch(id); m != nil {
			id = m[1]
		}
	}
	a.Project = b.project(h, id, c.Project)
	for _, other := range b.Homes { // a report may lie in another of his homes
		if other.Path != "" && strings.HasPrefix(a.Path, other.Path+"/data/") {
			a.Home = other.Path
		}
	}

	plain := func(s string) string { return words.Capital(captainHold.ReplaceAllString(s, "")) }
	a.Question, a.What, a.Name = plain(a.Question), plain(a.What), strings.TrimSuffix(plain(a.Name), "?")
	switch {
	case c.Topic != "":
		a.Name = c.Topic
	case cell.Width(a.Name) > topicWidth || repeats(a.Name, a.Question):
		key, _ := match(b.Config.Projects, id)
		rest := strings.TrimLeft(id[len(key):], "-_.")
		if rest == "" {
			rest = id
		}
		a.Name = b.name(rest, "")
	}
	// A question that starts with the project would say it twice.
	if rest, ok := words.CutFoldPrefix(a.Question, a.Project); ok && a.Project != "" {
		if rest, ok = strings.CutPrefix(rest, ":"); ok && strings.TrimSpace(rest) != "" {
			a.Question = words.Capital(strings.TrimSpace(rest))
		}
	}
}

// project takes the card first, then the names in the config: for the start of
// the task, the repo, the agent. They win over the bare repo, because one repo
// may hold many projects. "" means that nobody said it, and then the person must
// see that.
func (b *builder) project(h *source.Home, id, carded string) string {
	named := func(key string) string {
		for k, v := range b.Config.Projects {
			if key != "" && strings.EqualFold(k, key) {
				return cell.Clean(v)
			}
		}
		return ""
	}
	if carded != "" {
		return cmp.Or(named(carded), carded)
	}
	repo := b.repo(h, id)
	_, start := match(b.Config.Projects, id)
	return cmp.Or(cell.Clean(start), named(repo), named(h.Name), repo)
}

// repo is the project the files of a home name for a task.
func (b *builder) repo(h *source.Home, id string) string {
	best, from := "", 0
	for _, home := range append([]*source.Home{h}, b.Homes...) {
		for _, t := range home.Tasks {
			r := t.Repo
			if r == "" && t.Project != "" && filepath.Clean(t.Project) != filepath.Clean(home.Path) {
				r = filepath.Base(filepath.Clean(t.Project))
			}
			if r = cell.Cut(cell.Clean(r), 40); r == "" {
				continue
			}
			if t.ID == id {
				return r
			}
			// page-text-review is a question of the task page-text
			if home == h && len(t.ID) > from && strings.HasPrefix(id, t.ID+"-") {
				best, from = r, len(t.ID)
			}
		}
	}
	return best
}

// match finds the longest name in the config that id is or begins with.
func match(names map[string]string, id string) (key, name string) {
	for k, v := range names {
		if len(k) <= len(key) || len(k) > len(id) || !strings.EqualFold(id[:len(k)], k) {
			continue
		}
		if len(k) == len(id) || strings.ContainsAny(k[len(k)-1:]+id[len(k):len(k)+1], "-_.") {
			key, name = k, v
		}
	}
	return key, name
}

// repeats reports whether a name only says the question again.
func repeats(name, question string) bool {
	split := func(s string) []string {
		return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r) })
	}
	in, all := map[string]bool{}, split(question)
	for _, w := range all {
		in[w] = true
	}
	list, same := split(name), 0
	for _, w := range list {
		if in[w] {
			same++
		}
	}
	return same == len(list) && (len(list) > 3 || len(list) == len(all))
}
