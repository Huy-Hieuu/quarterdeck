package deck

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/source"
	"github.com/Huy-Hieuu/quarterdeck/internal/words"
)

const (
	shown  = 5        // decisions on screen; the rest is folded with its count
	oldAge = 30 * day // older ones go to their own fold
)

var (
	prodRe    = regexp.MustCompile(`\bPROD\b|\b[Pp]roduction\b`)
	clientRe  = regexp.MustCompile(`(?i)\b(client|customer)\b`)
	reasonRe  = regexp.MustCompile(`^(?:[,;:.]\s*|\s+-\s+|\s+)(?:because|since|as)\s+|^(?:[,;:.]\s*|\s+-\s+)`)
	nothingRe = regexp.MustCompile(`(?i)^(nothing|none|no current work)\b`)
)

// ask adds a decision. A record that breaks a rule is still a decision: it is
// shown with its name and its raw text.
func (b *builder) ask(h *source.Home, a model.Ask) {
	a.Agent, a.Home = h.Name, h.Path
	card := a
	if !try("decision "+a.ID, func() { card = b.card(a) }) {
		if card.Name == "" {
			card.Name = h.Name
		}
		card.Question = card.Name
	}
	content, _ := json.Marshal([]any{card.Raw, card.Question, card.Options})
	sum := sha256.Sum256(content)
	card.Rev = hex.EncodeToString(sum[:])
	b.snap.Asks = append(b.snap.Asks, card)
}

// try runs f and reports false when it panics: one bad record must not stop
// the server or hide the other records.
func try(what string, f func()) (ok bool) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("%s: %v", what, r)
		}
	}()
	f()
	return true
}

// card reads the raw text of a decision.
func (b *builder) card(a model.Ask) model.Ask {
	r := b.Memo.record(a.Raw)
	a.Question, a.Waits, a.Recommend = r.Question, r.Waits, r.Recommend
	a.Links, a.Path, a.Minutes, a.Cut = r.Links, r.Path, r.Minutes, r.Cut
	if a.Question == "" {
		a.Question = a.Name
	}
	if a.What = words.StripNoise(a.What); r.About != "" {
		a.What = r.About
	}
	if a.Name == "" { // only reported, without a task that has a title
		a.Name = strings.TrimSuffix(a.Question, "?")
	}
	if strings.EqualFold(a.What, a.Question) || strings.EqualFold(words.Tidy(a.What), a.Name) && a.Waits != "" {
		a.What = ""
	}
	if a.What == "" && a.Waits == "" {
		if s := b.Memo.sentence(a.Raw).Text; !strings.EqualFold(s, a.Question) {
			a.What = s
		}
	}
	if r.Due != "" {
		if t, err := time.ParseInLocation("2006-01-02", strings.Fields(r.Due)[0], time.Local); err == nil {
			a.Due = t.Unix() + day - 1
		}
	}
	for _, o := range r.Options {
		m := model.Option{Label: o.Label, Detail: o.Detail, Reply: o.Reply, Rec: o.Rec, Input: o.Input}
		if o.Rec {
			why := a.Recommend
			if rest, ok := words.CutFoldPrefix(why, o.Label); ok {
				if m := reasonRe.FindString(rest); m != "" || rest == "" {
					why = rest[len(m):] // the label already stands above it
				}
			}
			if len(o.Reply) > 2 {
				m.Why = why
			}
			a.Recommend = "" // it stands on its option now
		}
		a.Options = append(a.Options, m)
	}
	text := a.Question + " " + a.What + " " + a.Waits
	if clientRe.MatchString(text) {
		a.Tags = append(a.Tags, "client")
	}
	if prodRe.MatchString(text) {
		a.Tags = append(a.Tags, "PROD")
	}
	switch {
	case r.Settled:
		a.Fold = "closed"
		a.Holds = false
	case a.Fold == "" && b.Now-a.Since > oldAge:
		a.Fold = "old"
	}
	if nothingRe.MatchString(a.Waits) {
		a.Holds = false
	}
	return a
}

// asks removes duplicates, ranks, and folds what does not fit.
func (b *builder) asks() {
	seen := map[string]bool{}
	// Records come before loose reports, so a duplicate keeps its record.
	sort.SliceStable(b.snap.Asks, func(i, j int) bool { return b.snap.Asks[i].Fold == "" && b.snap.Asks[j].Fold != "" })
	list := slices.DeleteFunc(b.snap.Asks, func(a model.Ask) bool {
		k := strings.ToLower(a.Question)
		dup := seen[a.ID] || seen["q:"+k]
		seen[a.ID], seen["q:"+k] = true, true
		return dup
	})
	Rank(list, b.Now)
	b.snap.Asks = Fold(list, b.Now)
}

// Rank orders decisions: due today first, then those that can be answered with
// one pick, then PROD or client, then what blocks other work, then the newest.
func Rank(list []model.Ask, now int64) {
	due := func(a model.Ask) int64 {
		if a.Due > 0 && a.Due < now+day {
			return a.Due
		}
		return 1 << 62
	}
	sort.SliceStable(list, func(i, j int) bool {
		x, y := list[i], list[j]
		if dx, dy := due(x), due(y); dx != dy {
			return dx < dy
		}
		if len(x.Options) > 0 != (len(y.Options) > 0) {
			return len(x.Options) > 0
		}
		if len(x.Tags) > 0 != (len(y.Tags) > 0) {
			return len(x.Tags) > 0
		}
		if x.Holds != y.Holds {
			return x.Holds
		}
		if x.Blocks != y.Blocks {
			return x.Blocks > y.Blocks
		}
		return x.Since > y.Since
	})
}

// Fold keeps the first decisions on screen. One old decision a day takes the
// last place, so old ones are not forgotten; the others stay in counted folds.
func Fold(list []model.Ask, now int64) []model.Ask {
	var top, old, closed []model.Ask
	for _, a := range list {
		switch a.Fold {
		case "":
			top = append(top, a)
		case "old":
			old = append(old, a)
		default:
			closed = append(closed, a)
		}
	}
	if len(old) > 0 {
		sort.SliceStable(old, func(i, j int) bool { return old[i].Since < old[j].Since })
		_, zone := time.Unix(now, 0).Zone()
		i := int((now+int64(zone))/day) % len(old)
		today := old[i]
		today.Fold = ""
		old = slices.Delete(old, i, i+1)
		at := min(len(top), shown-1)
		top = slices.Insert(top, at, today)
	}
	open := 0
	for i := range top {
		if top[i].Answer != nil {
			continue // an answered row stays where it was and takes no place
		}
		if open++; open > shown {
			top[i].Fold = "more"
		}
	}
	return slices.Concat(top, old, closed)
}
