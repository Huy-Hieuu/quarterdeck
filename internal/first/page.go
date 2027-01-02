package first

import (
	"cmp"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/plain"
	"github.com/Huy-Hieuu/quarterdeck/internal/say"
)

// Most is how many rows of a group the first page shows.
const Most = 5

const (
	dueBefore = 15 * 60 // seconds before a date with a time it is there to be done
	dueHour   = 9       // the hour at which a date without one is
)

// Came reports a date of the person whose time has come.
func Came(d *model.Date, now time.Time) bool {
	if d.When == 0 || !d.Yours || d.Tentative {
		return false
	}
	from := d.When - dueBefore
	if !d.Timed {
		from = time.Unix(d.When, 0).Add(dueHour * time.Hour).Unix()
	}
	return now.Unix() >= from
}

// About is what the order looks at in something that waits: a decision, an
// item of a matter, or a date that came. What does not apply is nil.
func About(m *model.Matter, a *model.Ask, item *model.Item, d *model.Date) (x Thing) {
	if m != nil {
		x.Where = m.Title + " \n " + m.Group
	}
	if a != nil {
		x.Text, x.Due, x.Until, x.At = a.Question, a.By, a.Due, a.Since
		if m == nil {
			x.Where = a.Project
		}
	}
	if d != nil {
		if x.Text, x.Until = d.Title, d.When; !d.Timed {
			x.Until = time.Unix(d.When, 0).AddDate(0, 0, 1).Unix() - 1
		}
	}
	if item != nil {
		x.Over = item.Over
		if a == nil {
			x.Text, x.Due, x.At = cmp.Or(item.Do, item.Text), item.Due, item.At
		}
	}
	return x
}

// Day is a deadline in as few words as it needs: the day, and the hour when it
// has one. due is how its writer put it. Words that name no day say less than
// the row, and stay away.
func (p Place) Day(due string, now int64, w *say.Words) string {
	switch {
	case p.When == 0:
		return ""
	case p.Tier == Later: // from when, in the words of the writer
		return cell.Clean(due)
	}
	day := w.DayMonth(p.When)
	if say.DayOf(p.When, now) == 0 {
		day = w.T("bToday")
	}
	if p.Hour {
		return say.HM(p.When) + " " + day
	}
	return day
}

// Passed is the day of something whose day has passed.
func (p Place) Passed(due string, w *say.Words) string {
	if due == "" && p.When > 0 {
		return w.DayMonth(p.When)
	}
	return cell.Clean(due)
}

// Words are what an item asks or tells to do, in one sentence.
func Words(x *model.Item) string {
	if x.Do != "" {
		return cell.Clean(x.Do)
	}
	return Short(cell.Clean(x.Text))
}

// Short is the first sentence of a text, with a mark when there is more.
func Short(s string) string {
	if list := plain.Cut(s); len(list) > 1 {
		return list[0] + " …"
	}
	return s
}

// codeOnly finds a name that a program made: it says nothing to a person.
var codeOnly = regexp.MustCompile(`[0-9a-f]{12}`)

// Stuck says what to check about a task that cannot go on.
func Stuck(k *model.Task, w *say.Words) string {
	name, why := cell.Clean(k.Name), cell.Clean(cmp.Or(k.Label, k.Short))
	if codeOnly.MatchString(name) { // the name of a file, not of a task
		name = k.Agent
	}
	if why != "" && !strings.EqualFold(why, w.T("stuck")) {
		return w.T("firstSee", "n", name, "w", why)
	}
	return w.T("firstWhy", "n", name)
}

// Down says that a source cannot be read, in the words of the person, and ""
// when nothing is missing because of it. hurt says that the page is wrong then.
// file is where the matters are looked for.
func Down(src *model.Source, file string, now int64, w *say.Words) (text string, hurt bool) {
	if src.State != "down" {
		return "", false
	}
	switch src.Name {
	case "cards":
		return w.T("cardsBad"), false
	case "subjects":
		return w.T("subjectsBad"), false
	case "work file":
		return w.T("workBad"), false
	case "matters":
		why, since := MattersDown(src, file, now, w)
		if why != "" && since != "" {
			why += " · " + w.T("mOldSince", "t", since)
		}
		return why, why != ""
	}
	return cell.Clean(src.Name) + " " + w.T("down"), true
}

// MattersDown says why the matters cannot be read, and since when what is on
// the screen is old.
func MattersDown(src *model.Source, file string, now int64, w *say.Words) (why, since string) {
	switch {
	case src.Note == model.NoMatters:
		why = w.T("mNoFile")
		if file != "" { // where it is looked for
			if home, _ := os.UserHomeDir(); home != "" && strings.HasPrefix(file, home+"/") {
				file = "~" + file[len(home):]
			}
			why = w.T("mattersFile", "f", file)
		}
	case src.Note == model.NoMattersCommand:
		why = w.T("mNoCommand")
	case strings.HasPrefix(src.Note, "cannot use"): // some of it could not be used: the rest is as new as it gets
		return "", ""
	default:
		why = w.T("mattersBad")
	}
	if src.At > 0 {
		since = w.Clock(src.At, now)
	}
	return why, since
}

// Soon says what ends at the accounts, each in one line of at most so many cells.
func Soon(s *model.Snapshot, room int, w *say.Words) []string {
	out := []string{}
	if slices.ContainsFunc(s.Sources, func(x model.Source) bool { return x.Name == "quota" && x.State == "down" }) {
		return out
	}
	for _, line := range []string{w.Ending(s.Accounts, s.Now, room), w.Logins(s.Accounts, s.Now, room)} {
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

// Page is the first page of a snapshot: every row, in order, and ready to show.
// The web page and the overview show it as it is. The live view has the same
// rows, and a test holds them together.
func Page(s *model.Snapshot, file string, w *say.Words) *model.First {
	type row struct {
		model.FirstRow
		place Place
		due   string
	}
	var asks, todo []row
	add := func(list *[]row, r model.FirstRow, text string, x Thing) {
		r.Text, r.Ref = Split(text)
		*list = append(*list, row{r, Of(x, s.Now), x.Due})
	}
	now := time.Unix(s.Now, 0)
	if s.Plan != nil {
		for i := range s.Plan.Dates {
			if d := &s.Plan.Dates[i]; Came(d, now) {
				add(&todo, model.FirstRow{Date: d.ID, Do: true}, cell.Clean(d.Title), About(nil, nil, nil, d))
			}
		}
	}
	matters := make([]*model.Matter, len(s.Matters))
	for i := range s.Matters {
		matters[i] = &s.Matters[i]
	}
	slices.SortStableFunc(matters, func(a, b *model.Matter) int { return cmp.Compare(b.At, a.At) })
	under := map[*model.Matter][]*model.Ask{}
	var cards []*model.Ask // those that are no rows of the work file
	for a := range s.Every() {
		if a.Unread || !a.Open() || a.Fold != "" && a.Fold != "more" {
			continue
		}
		if !a.Work {
			cards = append(cards, a)
		} else if slices.ContainsFunc(cards, func(b *model.Ask) bool { return b.Covers(a) }) {
			continue
		}
		var m *model.Matter
		if i := slices.IndexFunc(s.Matters, func(m model.Matter) bool { return m.Holds(a) }); i >= 0 {
			m = &s.Matters[i]
		}
		under[m] = append(under[m], a)
	}
	for _, m := range append(matters, nil) {
		for _, a := range under[m] {
			r, list := model.FirstRow{Ask: a.ID, Do: a.Chore}, &asks
			var item *model.Item
			if m != nil && a.Item != "" {
				if i := slices.IndexFunc(m.Items, func(x model.Item) bool { return x.ID == a.Item }); i >= 0 {
					item, r.Matter, r.Item = &m.Items[i], m.ID, a.Item
				}
			}
			if a.Chore {
				list = &todo
			}
			add(list, r, cell.Clean(a.Question), About(m, a, item, nil))
		}
		if m == nil {
			break
		}
		for i := range m.Items {
			x, list := &m.Items[i], &asks
			if x.Chore() {
				list = &todo
			} else if !x.Waits() || x.Asks() { // what asks has its own decision
				continue
			}
			add(list, model.FirstRow{Matter: m.ID, Item: x.ID, Do: x.Chore(), Body: cmp.Or(x.Body, x.Text), URL: x.URL}, Words(x), About(m, nil, x, nil))
		}
	}

	out := &model.First{Day: w.DayMonth(s.Now), Most: Most, Soon: Soon(s, 100, w), Asks: []model.FirstRow{}, Do: []model.FirstRow{}, Bad: []model.FirstRow{}, Past: []model.FirstRow{}}
	order := func(a, b row) int { return Compare(a.place, b.place) }
	split := func(list []row, to *[]model.FirstRow) (past []row) {
		slices.SortStableFunc(list, order)
		for i, r := range list {
			if r.place.Tier == Past {
				return list[i:]
			}
			r.Day = r.place.Day(r.due, s.Now, w)
			*to = append(*to, r.FirstRow)
		}
		return nil
	}
	past := slices.Concat(split(asks, &out.Asks), split(todo, &out.Do))
	slices.SortStableFunc(past, order)
	for _, r := range past {
		r.Day = r.place.Passed(r.due, w)
		out.Past = append(out.Past, r.FirstRow)
	}
	for i := range s.Sources {
		if text, _ := Down(&s.Sources[i], file, s.Now, w); text != "" {
			out.Bad = append(out.Bad, model.FirstRow{Text: text})
		}
	}
	for i := range s.Tasks {
		if k := &s.Tasks[i]; k.State == model.Bad {
			out.Bad = append(out.Bad, model.FirstRow{Text: Stuck(k, w), Task: k.ID})
		}
	}
	return out
}
