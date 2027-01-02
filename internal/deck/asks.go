package deck

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/card"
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

// ask adds a record that may be a decision. It is one when it asks something in
// plain words and offers at least one choice; with a card folder the first mate
// says so by writing a card. All else is a note between agents: it is kept and
// counted, and never put in front of the person.
func (b *builder) ask(h *source.Home, a model.Ask) {
	a.Agent, a.Home = h.Name, h.Path
	out := a
	if !try("decision "+a.ID, func() { out = b.card(a) }) {
		if out.Name == "" {
			out.Name = h.Name
		}
		out.Question = out.Name
	}
	c, ok := b.cardOf(a.ID)
	if ok && out.Fold != "closed" {
		written(&out, c)
	}
	out.Rev = revision(out.Raw, out.Question, out.Options)
	if out.Carded { // the words the person read; the record under them may go on
		out.Was, out.Rev = out.Rev, revision(out.Question, out.What, out.Waits, out.Options, out.Flow)
		if out.Context != (card.Context{}) { // a card without it counts as before
			out.Rev = revision(out.Rev, out.Context)
		}
	}
	try("project of "+a.ID, func() { b.belongs(h, &out, c) })
	clear := out.Asked && len(out.Options) > 0 && (out.Carded || b.Cards == nil)
	if !clear && out.Fold != "closed" {
		out.Fold, out.Holds = Note, false
	}
	b.snap.Asks = append(b.snap.Asks, out)
}

// Note is the fold of a record that asks the person nothing.
const Note = "note"

func revision(parts ...any) string {
	content, _ := json.Marshal(parts)
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

// names are the names one decision goes by. A second mate reports a hold of
// its own under a second id, and so is an open line of a task.
func names(id string) []string {
	id = strings.TrimSuffix(id, "#")
	at, key, ok := strings.Cut(id, "#")
	if !ok {
		return []string{id}
	}
	home, _, task := strings.Cut(at, "/")
	if task { // home/task#key, and the same key in the report of its home
		return []string{id, home + "#" + key}
	}
	if m := holdKey.FindStringSubmatch(key); m != nil {
		key = m[1]
	}
	return []string{at + "/" + key, at + "#" + key}
}

// Same reports two ids of one decision.
func Same(a, b string) bool {
	return a == b || slices.ContainsFunc(names(a), func(n string) bool { return slices.Contains(names(b), n) })
}

// cardOf finds the card of a decision, also when it was written for its other id.
func (b *builder) cardOf(id string) (card.Card, bool) {
	if c, ok := b.Cards[id]; ok {
		return c, true
	}
	if b.other == nil {
		b.other = map[string]string{}
		for _, id := range slices.Sorted(maps.Keys(b.Cards)) {
			for _, n := range names(id) {
				b.other[n] = id
			}
		}
	}
	for _, n := range names(id) {
		if c, ok := b.Cards[b.other[n]]; ok {
			return c, true
		}
	}
	return card.Card{}, false
}

// written puts the words of a card in the place of the record. A part the card
// does not have keeps what the record says.
func written(a *model.Ask, c card.Card) {
	a.ID = c.ID // the id the first mate knows its card by
	a.Carded, a.Pic, a.Flow, a.Facts, a.Fold = true, c.Pic, c.Now, c.Facts, ""
	a.Context = c.Context
	if c.Question != "" {
		a.Question, a.Asked, a.Cut = c.Question, true, false
	}
	if c.Why != "" {
		a.What, a.Waits = c.Why, ""
	}
	if c.Link.URL != "" {
		a.Links = []words.Link{c.Link}
	}
	if len(c.Options) == 0 {
		return
	}
	a.Options, a.Recommend = nil, ""
	for _, o := range c.Options {
		a.Options = append(a.Options, model.Option{Label: o.Label, Detail: o.Why, Reply: o.Reply, Rec: o.Recommended, Flow: o.Flow, End: o.End, Facts: o.Facts, Effect: o.Effect})
	}
}

// yours makes each row of the work file that waits for the person something to
// answer, like a decision, and each answer that was not read something to read.
// A row that names a decision which is here stays without: nothing waits twice.
func (b *builder) yours() {
	if b.snap.Plan == nil {
		return
	}
	p := *b.snap.Plan // the file is read once, and shared by every snapshot
	p.Work = slices.Clone(p.Work)
	b.snap.Plan = &p
	mate := ""
	if len(b.Homes) > 0 { // the first mate wrote the row, so the reply goes there
		mate = b.Homes[0].Name
	}
	seen := map[string]bool{}
	for i := range p.Work {
		j := &p.Work[i]
		if j.Log && j.State == "others" { // what an agent holds is not with other people
			switch {
			case strings.EqualFold(j.Waits, mate) || strings.EqualFold(j.Waits, "first mate"):
				j.State, j.Waits = "running", ""
			case slices.ContainsFunc(b.lanes, func(l *lane) bool { return strings.EqualFold(l.name, j.Waits) }):
				j.State, j.Mate, j.Waits = "running", j.Waits, ""
			}
		}
		if j.State != "you" && !j.Unread {
			continue
		}
		if at := slices.IndexFunc(b.snap.Asks, func(a model.Ask) bool {
			return j.Card != "" && a.Fold != "closed" && a.Fold != Note && Same(a.ID, j.Card)
		}); at >= 0 {
			j.Card = b.snap.Asks[at].ID
			continue
		}
		key := revision(j.Group, j.Title)
		if j.ID != "" {
			key = revision(j.ID)
		}
		if j.Card = ""; seen[key] { // the same row again
			continue
		}
		seen[key] = true
		a := model.Ask{}
		if j.Own != nil {
			written(&a, *j.Own)
		}
		a.ID, a.Work, a.Carded, a.Asked = "work/"+key[:12], true, false, false
		a.Agent, a.Name, a.Project, a.Question = mate, j.Group, j.Group, j.Title
		a.Since, a.Mine, a.Says = j.At, j.Mine, j.Says
		a.Stand, a.Next, a.Past, a.Urgent = j.Stand, j.Next, j.Past, j.Urgent
		if j.Log {
			a.Task, a.Since = j.ID, j.Round // the name under which the first mate goes on
		}
		if j.State == "you" {
			a.Waits, a.Due, a.Chore = j.Act, j.Due, len(a.Options) == 0
		} else {
			a.Unread = true
		}
		if len(a.Links) == 0 && j.Proof != nil {
			a.Links = []words.Link{*j.Proof}
		}
		switch a.Rev = revision(a.Question, a.What, a.Waits, a.Options, a.Flow, a.Due); {
		case a.Unread: // read is read, until it says something new
			a.Rev = revision(a.ID, a.Says)
		case len(a.Says) > 0:
			a.Rev = revision(a.Rev, a.Says)
		}
		if !a.Unread && a.Context != (card.Context{}) {
			a.Rev = revision(a.Rev, a.Context)
		}
		if j.Log { // asked or said again is new, also in the same words
			a.Rev = revision(a.Rev, j.Round)
		}
		j.Ask = &a
	}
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
	a.Links, a.Path, a.Minutes, a.Cut, a.Asked = r.Links, r.Path, r.Minutes, r.Cut, r.Asks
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
	// Cards come first, then records, so a duplicate keeps the better one.
	first := func(a *model.Ask) int {
		switch {
		case a.Carded:
			return 0
		case a.Fold == "":
			return 1
		case a.Fold != Note:
			return 2
		}
		return 3
	}
	sort.SliceStable(b.snap.Asks, func(i, j int) bool { return first(&b.snap.Asks[i]) < first(&b.snap.Asks[j]) })
	list := slices.DeleteFunc(b.snap.Asks, func(a model.Ask) bool {
		list := append(names(a.ID), "q:"+strings.ToLower(a.Question))
		dup := slices.ContainsFunc(list, func(n string) bool { return seen[n] })
		for _, n := range list {
			seen[n] = true
		}
		return dup
	})
	Rank(list, b.Now)
	b.snap.Asks = Fold(list, b.Now, b.Cards != nil)
}

// Rank orders decisions: those with a card first, then due today, then those
// that can be answered with one pick, then PROD or client, then what blocks
// other work, then the newest.
func Rank(list []model.Ask, now int64) {
	due := func(a model.Ask) int64 {
		if a.Due > 0 && a.Due < now+day {
			return a.Due
		}
		return 1 << 62
	}
	sort.SliceStable(list, func(i, j int) bool {
		x, y := list[i], list[j]
		if x.Carded != y.Carded {
			return x.Carded
		}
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
// With a card folder the first mate says what matters: every card is on screen.
func Fold(list []model.Ask, now int64, cards bool) []model.Ask {
	if cards {
		sort.SliceStable(list, func(i, j int) bool { return list[i].Fold == "" && list[j].Fold != "" })
		return list
	}
	var own, top, old, closed []model.Ask
	for _, a := range list {
		switch a.Fold {
		case "":
			if a.Matter != "" { // it stands in its matter, however many there are
				own = append(own, a)
				continue
			}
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
	return slices.Concat(top, own, old, closed)
}
