package watch

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/first"
	"github.com/Huy-Hieuu/quarterdeck/internal/say"
)

// The first page answers three questions on one screen: what the person must
// decide now, what the person must do now, and what is broken. It counts the
// rest and names the key that shows it. Package first has the order.

const (
	homeFirst = "!" // the first page
	homePast  = "<" // what waits for a day or an event that is over
	firstMost = 5   // rows of a group on the first page
	firstWide = 92  // cells of that page: the date stays near its words
)

// one reports a page of a single matter.
func one(id string) bool {
	return id != homeFirst && id != homeAll && id != homeRest && id != homePast
}

// onFirst reports the first page.
func (u *ui) onFirst() bool { return u.view == "matter" && u.matter == homeFirst }

// alone reports the pages that have no list beside them, so that the arrows
// walk their rows from the start.
func (u *ui) alone() bool { return u.onFirst() || u.view == "matter" && u.matter == homePast }

// place is where a stop stands in the order of the first page. What was read
// of its words is kept for a minute.
func (u *ui) place(s stop) first.Place {
	x := first.Thing{}
	if s.m != nil {
		x.Where = s.m.Title + " \n " + s.m.Group
	}
	if a := s.ask; a != nil {
		x.Text, x.Due, x.Until, x.At = a.Question, a.By, a.Due, a.Since
		if s.m == nil {
			x.Where = a.Project
		}
		if d := u.dueOf(a); d != nil { // a date that came
			x.Until = d.When
			if !d.Timed {
				x.Until = time.Unix(d.When, 0).AddDate(0, 0, 1).Unix() - 1
			}
		}
	}
	if i := s.source(); i != nil {
		x.Over = i.Over
		if s.ask == nil {
			x.Text, x.Due, x.At = cmp.Or(i.Do, i.Text), i.Due, i.At
		}
	}
	minute := u.now().Unix() / 60
	if u.places == nil || u.placed != minute {
		u.places, u.placed = map[first.Thing]first.Place{}, minute
	}
	p, ok := u.places[x]
	if !ok {
		p = first.Of(x, u.now().Unix())
		u.places[x] = p
	}
	return p
}

// inOrder sorts what waits as the first page shows it, and returns how many
// of them come before those whose day has passed.
func (u *ui) inOrder(list []stop) (now int) {
	for i := range list {
		list[i].place = u.place(list[i])
	}
	slices.SortStableFunc(list, func(a, b stop) int { return first.Compare(a.place, b.place) })
	for now < len(list) && list[now].place.Tier < first.Past {
		now++
	}
	return now
}

// openFirst opens the first page, on a row when it has that one.
func (u *ui) openFirst(row string) {
	u.openMatter(homeFirst)
	if row != "" {
		u.sel, u.rowKey = 0, row
	}
}

// showPast opens what has passed, or goes back to the first page.
func (u *ui) showPast() {
	if u.view == "matter" && u.matter == homePast {
		u.openFirst(homePast)
		return
	}
	u.openMatter(homePast)
}

// dayShort is a deadline in as few words as it needs: the day, and the hour when
// it has one. Words that name no day say less than the row, and stay away.
func (u *ui) dayShort(s stop) string {
	p := s.place
	switch {
	case p.When == 0:
		return ""
	case p.Tier == first.Later: // from when, in the words of the writer
		if x := s.source(); x != nil {
			return cell.Clean(x.Due)
		}
	}
	now := u.now().Unix()
	day := u.words.DayMonth(p.When)
	if say.DayOf(p.When, now) == 0 {
		day = u.inSentence(u.words.T("today"))
	}
	if p.Hour {
		return say.HM(p.When) + " " + day
	}
	return day
}

// words of a stop for a row: what it asks or what to do.
func (s stop) words() string {
	switch {
	case s.ask != nil:
		return cell.Clean(s.ask.Question)
	case s.item.Do != "":
		return cell.Clean(s.item.Do)
	}
	return inShort(cell.Clean(s.item.Text))
}

// toStop opens what a row of the first page stands for: a question on the page
// of all questions, and what has to be done by hand in all its words.
func (u *ui) toStop(s stop) {
	switch from := u.matter; {
	case s.ask != nil && s.ask.Chore:
		u.hop(s.ask.ID)
	case s.ask != nil || !s.item.Chore():
		u.openMatter(homeAll)
		u.sel, u.rowKey, u.upRow = 0, s.key(), from
	default:
		u.flip("first/" + s.key())()
	}
}

// stopRow is a row for something that waits. The words are one sentence, the
// number of a change stands after them, and its day at the right end.
func (b *pageBuilder) stopRow(s stop, due string, dueInk color) {
	u, p, t := b.u, b.u.p, b.u.words.T
	words, ref := first.Split(s.words())
	r := matterRow{sign: "◆", signInk: p.You, right: due, rightIn: dueInk}
	h := halt{key: s.key(), item: s.source(), open: func() { u.toStop(s) }, word: t("qAnswer"), text: words}
	if s.m != nil {
		h.matter = s.m.ID
	}
	h.tick = h.item != nil && (s.ask == nil || u.matter == homePast) // a question ends with an answer as long as its day is ahead
	if u.matter == homePast && s.ask != nil && u.dueOf(s.ask) != nil {
		h.date, h.tick = s.ask, true
	}
	if s.ask == nil && s.item.Chore() {
		r.sign, h.word, h.link = "○", t("mWhole"), s.item.URL
	} else if s.ask != nil && (s.ask.Chore || u.dueOf(s.ask) != nil) {
		r.sign, h.word = "○", t("kOpen")
	}
	before, after := b.room(&r)
	r.lines, r.part, r.partInk = b.words(strings.TrimSpace(words+" "+ref), before, after, 2, p.Ink, 0), ref, p.Mut
	if u.unfolded["first/"+h.key] && h.item != nil {
		h.word = t("mLess")
		for _, para := range strings.Split(strings.TrimSpace(cmp.Or(h.item.Body, h.item.Text)), "\n") {
			for _, s := range cell.Wrap(cell.Clean(para), max(8, b.w-3)) {
				r.lines = append(r.lines, line{text: s, ink: p.Mut})
			}
		}
	}
	r.halt = h
	b.row(r)
}

// broken is something that does not work, and what opens it.
type broken struct {
	text string
	open func()
}

// codeOnly finds a name that a program made: it says nothing to a person.
var codeOnly = regexp.MustCompile(`[0-9a-f]{12}`)

// wrongs are the things that are broken now: what cannot be read, then the
// tasks that cannot go on.
func (u *ui) wrongs() (out []broken) {
	t := u.words.T
	for _, x := range u.downs() {
		out = append(out, broken{x.text, nil})
	}
	for _, k := range u.stuck() {
		name, why := cell.Clean(k.Name), cell.Clean(cmp.Or(k.Label, k.Short))
		if codeOnly.MatchString(name) { // the name of a file, not of a task
			name = k.Agent
		}
		s := t("firstWhy", "n", name)
		if why != "" && !strings.EqualFold(why, t("stuck")) {
			s = t("firstSee", "n", name, "w", why)
		}
		out = append(out, broken{s, func() { u.toggle("tasks") }})
	}
	return out
}

// firstPage is the first page, with as many rows in each group as fit.
func (u *ui) firstPage(w int) matterPage {
	w = min(w, firstWide)
	wait, wrong := u.waiting(), u.wrongs()
	now := wait.asks[:wait.asksNow]
	asks := slices.DeleteFunc(slices.Clone(now), func(s stop) bool { return u.dueOf(s.ask) != nil })
	todo := slices.Clone(wait.chores[:wait.choresNow])
	for _, s := range now { // a date that came is something to do, and no question
		if u.dueOf(s.ask) != nil {
			todo = append(todo, s)
		}
	}
	u.inOrder(todo)
	past := len(wait.asks) + len(wait.chores) - len(asks) - len(todo)
	for most := firstMost; ; most-- {
		b := &pageBuilder{u: u, w: w}
		u.firstRows(b, asks, todo, wrong, past, most)
		if b.at <= u.midH || most == 1 {
			return b.page
		}
	}
}

func (u *ui) firstRows(b *pageBuilder, asks, todo []stop, wrong []broken, past, most int) {
	p, t := u.p, u.words.T
	b.page.mark, b.page.markInk = "≡", p.Key
	b.page.title = t("firstTitle", "d", u.words.DayMonth(u.now().Unix()))
	more := func(n int, key string, do func()) {
		if n <= 0 {
			return
		}
		b.add(piece{1, func(g *grid, y int) {
			z := u.zone("first:"+key, do)
			ink := p.Mut
			if u.hot(z) {
				ink = p.Ink
			}
			k := look{Zn: z}
			g.Zone(1, y, b.w, 1, z)
			before, after, _ := strings.Cut(t("firstMore", "n", num(n), "k", "\x00"), "\x00")
			x := g.Text(3, y, before, ink, k)
			x = g.Text(x, y, key, p.Key, look{At: bold, Zn: z})
			g.Text(x, y, after, ink, k)
		}})
	}
	none := func(key string) {
		b.add(piece{1, func(g *grid, y int) {
			g.Text(1, y, "✓", p.Done, look{})
			g.Text(3, y, cut(t(key), b.w-2), p.Mut, look{})
		}})
	}
	group := func(head, empty, key string, list []stop, do func()) {
		b.head(t(head), 0, p.You)
		for _, s := range list[:min(len(list), most)] {
			b.stopRow(s, u.dayShort(s), p.You)
		}
		if len(list) == 0 {
			none(empty)
		}
		more(len(list)-most, key, do)
	}
	group("firstAsks", "firstNoAsk", "/s", asks, func() { u.openMatter(homeAll); u.upRow = homeFirst })
	group("firstDo", "firstNoDo", ".", todo, u.showRest)
	b.head(t("firstBad"), 0, map[bool]color{true: p.Bad, false: p.Mut}[len(wrong) > 0])
	if len(wrong) == 0 {
		none("firstNoBad")
	}
	for i, x := range wrong[:min(len(wrong), most)] {
		r := matterRow{sign: "✕", signInk: p.Bad, lines: b.words(x.text, 3, 0, 2, p.Ink, 0)}
		r.halt = halt{key: "bad:" + num(i), text: x.text, open: x.open, word: t("kOpen")}
		b.row(r)
	}
	more(len(wrong)-most, "/t", func() { u.toggle("tasks") })
	if past > 0 {
		b.air()
		r := matterRow{sign: "◌", signInk: p.Mut, lines: b.words(t(map[bool]string{true: "pastOne", false: "pastMany"}[past == 1], "n", num(past)), 3, 0, 2, p.Mut, 0), part: "/j", partInk: p.Key}
		r.halt = halt{key: homePast, open: u.showPast, word: t("kOpen")}
		b.row(r)
	}
}

// pastPage are the questions and the tasks whose day has passed, or that
// waited for something that is over. Each goes only when the person closes it.
func (u *ui) pastPage(w int) matterPage {
	p, t := u.p, u.words.T
	b := &pageBuilder{u: u, w: w}
	b.page.mark, b.page.markInk, b.page.title = "◌", p.Key, t("pastName")
	wait := u.waiting()
	list := slices.Concat(wait.asks[wait.asksNow:], wait.chores[wait.choresNow:])
	u.inOrder(list)
	for _, s := range list {
		due := ""
		switch x := s.source(); {
		case x != nil:
			due = x.Due
		case s.place.When > 0:
			due = u.words.DayMonth(s.place.When)
		}
		b.stopRow(s, cell.Clean(due), p.Mut)
	}
	if len(list) == 0 {
		b.add(piece{1, func(g *grid, y int) {
			g.Text(1, y, "✓", p.Done, look{})
			g.Text(3, y, cut(t("pastNone"), w-2), p.Ink, look{})
		}})
	}
	return b.page
}

// closeRow is the one key that closes a row of what has passed.
func (u *ui) closeRow() bool {
	h := u.chosenHalt()
	if u.view != "matter" || u.matter != homePast || h == nil || u.now().Sub(u.closedAt) < 300*time.Millisecond {
		return false // the last one: a held key closes one row, not all
	}
	u.closedAt = u.now()
	if !h.tick {
		u.hush(u.words.T("tickAsk"))
		return true
	}
	u.tickIt()
	return true
}
