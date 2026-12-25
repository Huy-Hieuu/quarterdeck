package watch

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/paint"
	"github.com/Huy-Hieuu/quarterdeck/internal/say"
	"github.com/Huy-Hieuu/quarterdeck/internal/server"
)

// Everything that waits for the person is one list: the dates that are due, the
// decisions, and the rows of the work file. A wide screen has it on the left,
// under the matters they belong to. It keeps its order until the person moves,
// so no line goes away from under the eye because an agent wrote something.

const (
	awayFor    = 10 * time.Minute // without a key; then nobody holds a place in the list
	greetAfter = 30 * time.Minute // without a key; then the page of all matters says what is new
)

// ghost is a line of something that waits no more. It keeps its place for a while.
type ghost struct {
	ask   model.Ask
	soon  int64 // its deadline and its group in the list, as they were
	group string
	until time.Time // the end of the time to take it back; zero: until the person moves
	sent  bool
}

// soon is the deadline of what must be done within a day, else 0.
func (u *ui) soon(a *model.Ask) int64 {
	due := a.Due
	if a.Urgent {
		return 1
	}
	if d := u.dueOf(a); d != nil {
		if due = d.When; !d.Timed {
			due += 86400 - 1
		}
	}
	if due > 0 && due < u.now().Unix()+86400 {
		return due
	}
	return 0
}

// covers reports a row of the work file that is only another word for a decision.
func covers(a, row *model.Ask) bool {
	return a.Question == row.Question || row.Waits != "" && slices.ContainsFunc(a.Options, func(o model.Option) bool { return strings.TrimSpace(o.Reply) == row.Waits })
}

// arrange puts the list in order: what is due within a day first, then project
// by project, and last what is only there to be read. Only a move of the person
// calls it.
func (u *ui) arrange() {
	u.sortMatters()
	now, waits := u.now(), u.open()
	u.ghosts = slices.DeleteFunc(u.ghosts, func(l ghost) bool {
		return !now.Before(l.until) || place(waits, l.ask.ID) >= 0
	})
	list := slices.Clone(waits)
	gone := func(id string) int {
		return slices.IndexFunc(u.ghosts, func(l ghost) bool { return l.ask.ID == id })
	}
	for i, id := range u.order { // an answered line stays before the one it was before
		g := gone(id)
		if g < 0 {
			continue
		}
		at := len(list)
		for _, next := range u.order[i+1:] {
			if p := place(list, next); p >= 0 && gone(next) < 0 {
				at = p
				break
			}
		}
		list = slices.Insert(list, at, &u.ghosts[g].ask)
	}
	type line struct {
		id, group string
		soon      int64
		read      bool
	}
	lines, first := make([]line, 0, len(list)), map[string]int{}
	for i, a := range list {
		l := line{a.ID, u.group(a), u.soon(a), a.Unread && !a.Urgent}
		if g := gone(a.ID); g >= 0 {
			l.group, l.soon = u.ghosts[g].group, u.ghosts[g].soon
		}
		if l.soon == 0 {
			l.soon = math.MaxInt64
			if first[l.group] == 0 {
				first[l.group] = i + 1
			}
		}
		lines = append(lines, l)
	}
	for i, m := range u.matters() { // the decisions of a matter stand under it, the matters first
		first[matterKey+m.ID] = i - len(u.mlist)
	}
	slices.SortStableFunc(lines, func(a, b line) int {
		if a.read || b.read {
			return btoi(a.read) - btoi(b.read)
		}
		if a.soon != math.MaxInt64 || b.soon != math.MaxInt64 {
			return cmp.Compare(a.soon, b.soon)
		}
		return cmp.Compare(first[a.group], first[b.group])
	})
	order := make([]string, 0, len(lines))
	u.heads = make(map[string]string, len(lines))
	for _, l := range lines {
		order = append(order, l.id)
		if u.heads[l.id] = l.group; l.soon != math.MaxInt64 {
			u.heads[l.id] = u.words.T("dueSoon")
			if l.soon == 1 {
				u.heads[l.id] = u.words.T("urgent")
			}
		}
		if l.read {
			u.heads[l.id] = u.words.T("listNews")
		}
	}
	u.setOrder(order)
}

func (u *ui) setOrder(order []string) {
	u.order, u.at = order, make(map[string]int, len(order))
	for i, id := range order {
		u.at[id] = i
	}
}

func (u *ui) group(a *model.Ask) string {
	if m := u.matterOf(a); m != nil {
		return matterKey + m.ID
	}
	return u.plainGroup(a)
}

// plainGroup is the name a decision stands under when no matter holds it.
func (u *ui) plainGroup(a *model.Ask) string {
	if u.dueOf(a) != nil {
		return u.words.T("dates")
	}
	if a.Project == "" && !a.Work {
		return u.words.T("noGroup")
	}
	name, _ := u.project(a)
	return name
}

// arrive makes sure that the open card has a line.
func (u *ui) arrive() {
	if _, ok := u.at[u.cur]; !ok && u.cur != "" {
		u.arrange()
	}
}

// stands keeps the line of what is done for the time to take it back.
func (u *ui) stands(a *model.Ask, sent bool, long time.Duration) {
	u.ghosts = slices.DeleteFunc(u.ghosts, func(l ghost) bool { return l.ask.ID == a.ID })
	u.ghosts = append(u.ghosts, ghost{ask: *a, soon: u.soon(a), group: u.group(a), sent: sent, until: u.now().Add(long)})
}

// went keeps the lines of what was answered elsewhere until the person moves.
func (u *ui) went(was []*model.Ask) {
	list := u.open()
	for _, a := range was {
		if place(list, a.ID) < 0 && !slices.ContainsFunc(u.ghosts, func(l ghost) bool { return l.ask.ID == a.ID }) {
			u.ghosts = append(u.ghosts, ghost{ask: *a})
		}
	}
	if len(list) == 0 { // nothing to keep a place among
		u.ghosts = slices.DeleteFunc(u.ghosts, func(l ghost) bool { return l.until.IsZero() })
	}
}

// standing says what a row of the work file is now: where it belongs, the
// decision it opens, and a word when it was answered or put off here. ok is
// false when a decision on the page stands for it.
func (u *ui) standing(j *model.Job, list []*model.Ask) (state string, a *model.Ask, word string, ok bool) {
	switch a = j.Ask; {
	case a != nil && a.Unread && place(list, a.ID) >= 0:
		return j.State, a, "", true
	case j.State != "you":
		return j.State, nil, "", true
	case a == nil:
		return j.State, nil, "", j.Card == ""
	case place(list, a.ID) >= 0:
		return j.State, a, "", true
	case a.Fold == "putOff":
		return "others", nil, u.words.T("dismiss"), true
	case a.Answer != nil || u.answered[a.ID] != 0:
		return "others", nil, u.words.T("sent"), true
	}
	return "", nil, "", false
}

// ways gives a row of the work file without choices the two that always work.
// An empty reply means tomorrow.
func (u *ui) ways(a *model.Ask) {
	if !a.Work || len(a.Options) > 0 {
		return
	}
	t := u.words.T
	if a.Unread {
		a.Options = []model.Option{{Label: t("didRead"), Detail: t("didReadWhy")}}
		return
	}
	later := model.Option{Label: t("tillMorrow"), Detail: t("off1d")}
	if server.Stays(a, u.morning().Unix()) {
		later.Detail = t("tooSoon")
	}
	a.Options = []model.Option{{Label: t("didIt"), Detail: t("didItWhy", "a", a.Agent), Reply: t("didReply")}, later}
}

// queue draws the list. The chosen line is always in sight.
func (u *ui) queue(g *grid, x, y, w, h int) {
	p, t, now := u.p, u.words.T, u.now()
	lines, wait := u.entries()
	news := len(u.open()) - wait
	if len(lines) == 0 && news == 0 {
		g.Text(x, y, cut(t("calm"), w), p.Mut, look{})
		return
	}
	title := t("toDecide")
	if len(u.matters()) > 0 {
		title = t("mattersName")
	} else if len(lines) > 0 && lines[0].head == t("listNews") { // nothing else waits
		title, lines = lines[0].head, lines[1:]
	}
	e := g.Text(x, y, "↑↓ ", p.Key, look{At: bold})
	g.Text(e, y, cut(title, w-8), p.Mut, look{At: bold})
	if news > 0 { // it has no line yet, because a line would move the others
		z := u.zone("new", u.toNew)
		s := " +" + num(news) + " "
		g.Right(x+w, y, s, p.You, look{Bg: p.YouBg, At: bold, Zn: z})
	}
	y, h = y+2, h-2
	if len(lines) > h { // no empty rows when they push something out
		lines = slices.DeleteFunc(lines, func(l entry) bool { return l.kind == eGap })
	}
	lines = u.roomy(lines, w, h-len(lines))
	on := max(0, slices.IndexFunc(lines, func(l entry) bool { return u.onLine(&l) }))
	top, end := on, on
	if on > 0 && (lines[on-1].kind == eHead || lines[on-1].kind == eMatter) {
		top-- // its group is seen too
	}
	for end+1 < len(lines) && (lines[end+1].kind == eMore || lines[end+1].kind == eName) {
		end++
	}
	u.listAt = max(0, min(max(min(u.listAt, top), end-h+1), len(lines)-h))
	for i, l := range lines[u.listAt:min(len(lines), u.listAt+h)] {
		yy := y + i
		switch l.kind {
		case eGap:
			continue
		case eHead:
			ink, k := p.Mut, look{}
			switch l.head {
			case t("dueSoon"), t("urgent"):
				ink = p.You
			case t("listNews"): // it begins the second part of the list
				k.At = bold
			}
			g.Text(x, yy, cut(l.head, w), ink, k)
			continue
		case eAll, eRest, eMatter, eName:
			u.matterLine(g, x, yy, w, &l)
			continue
		}
		a, in := l.ask, x
		if l.kind == eMore {
			z := u.zone("pick:"+a.ID, func() { u.hop(a.ID) })
			bg, ink, at := p.Bg, p.Mut, look{Zn: z}
			if u.view != "matter" && a.ID == u.cur {
				bg, ink, at.At = p.Sel, p.Ink, bold
				g.Fill(x-1, yy, w+2, 1, bg, z)
				g.Set(x-1, yy, "▎", p.You, look{Zn: z})
			} else {
				if u.hot(z) {
					bg, ink = p.Raise, p.Ink
				}
				g.Fill(x-1, yy, w+2, 1, bg, z)
			}
			g.Text(in+2, yy, l.text, ink, at)
			continue
		}
		if l.gone != nil {
			mark, word := "✓", ""
			if l.gone.sent {
				word = u.inSmall(t("sent"))
			}
			g.Text(in, yy, mark, p.Done, look{})
			g.Text(in+2, yy, cut(a.Question, x+w-in-3-wd(word)), p.Faint, look{})
			g.Right(x+w, yy, word, p.Done, look{})
			continue
		}
		z := u.zone("pick:"+a.ID, func() { u.hop(a.ID) })
		bg, ink, at := p.Bg, p.Mut, look{Zn: z}
		on := u.onLine(&l)
		if on {
			bg, ink, at.At = p.Sel, p.Ink, bold
		} else if u.hot(z) {
			bg, ink = p.Raise, p.Ink
		}
		g.Fill(x-1, yy, w+2, 1, bg, z)
		if on {
			g.Set(x-1, yy, "▎", p.You, look{Zn: z})
		}
		switch {
		case a.News():
			g.Text(in, yy, "●", p.Done, look{Zn: z})
		case u.isStuck(a):
			g.Text(in, yy, "✕", p.Bad, look{Zn: z})
		case u.fresh[a.ID]:
			g.Text(in, yy, "+", p.You, look{Zn: z})
		}
		right, ri := u.rowRight(a, now.Unix())
		name := l.text
		if name == "" {
			name = cut(a.Question, x+w-in-3-wd(right))
		}
		g.Text(in+2, yy, name, ink, at)
		g.Right(x+w, yy, right, ri, look{Zn: z})
	}
	u.thumb(g, x+w, y, h, len(lines), u.listAt)
}

// rowRight is what stands at the end of the line of a decision: how long it
// waits, or how soon it is due.
func (u *ui) rowRight(a *model.Ask, now int64) (string, color) {
	if due := u.soon(a); due > 0 {
		if due <= now {
			return u.words.T("passed"), u.p.You
		}
		return u.words.Span(due - now), u.p.You
	}
	return u.age(a), u.p.Faint
}

// roomy gives a name that does not fit more lines, so it is not cut off.
// Beside matters the list is an index and stays calm: a matter is one line,
// and only the chosen one says its whole name. The page in the middle has
// the rest. What is outside the matters has a second line at most.
func (u *ui) roomy(lines []entry, w, spare int) []entry {
	if spare <= 0 {
		return lines
	}
	index := len(u.matters()) > 0
	now := u.now().Unix()
	type halves struct {
		first, rest string
		w           int // the room of a line after the first
	}
	two := make([]halves, len(lines)) // of each line that needs more than one
	n := 0
	split := func(i int, s string, first, rest int) {
		if rows := fold(s, first, 0); len(rows) > 1 {
			two[i] = halves{rows[0], strings.Join(rows[1:], " "), rest}
			n += 2
		}
	}
	for i := range lines {
		if index && lines[i].kind == eMatter && !u.onLine(&lines[i]) {
			continue
		}
		switch l := &lines[i]; l.kind {
		case eMatter:
			split(i, l.matter.Title, w-3-u.matterRight(l.matter), w-3)
		case eAsk:
			right, _ := u.rowRight(l.ask, now)
			split(i, l.ask.Question, w-3-wd(right), w-3)
		}
	}
	if n == 0 {
		return lines
	}
	// Every name gets its second line before any gets a third: the last ones
	// of the list must not be the only ones that are cut.
	grant := make([]int, len(lines))
	for range 2 - btoi(index) { // three lines at most
		for i := range lines {
			if two[i].rest != "" && spare > 0 && grant[i] < len(fold(two[i].rest, two[i].w, 0)) {
				grant[i]++
				spare--
			}
		}
	}
	out := make([]entry, 0, len(lines)+n)
	for i, l := range lines {
		if grant[i] == 0 {
			out = append(out, l)
			continue
		}
		more := l
		l.text = two[i].first
		switch l.kind {
		case eAsk:
			more.kind = eMore
		case eMatter:
			more.kind = eName
		}
		out = append(out, l)
		for _, s := range fold(two[i].rest, two[i].w, grant[i]) {
			more.text = s
			out = append(out, more)
		}
	}
	return out
}

// matterLine draws a line of the list that names a matter, or all of them.
func (u *ui) matterLine(g *grid, x, y, w int, l *entry) {
	p, t := u.p, u.words.T
	var z paint.Zone
	switch l.kind {
	case eAll:
		z = u.zone("matter:"+homeAll, func() { u.openMatter(homeAll) })
	case eRest:
		z = u.zone("matter:"+homeRest, func() { u.openMatter(homeRest) })
	default:
		id := l.matter.ID
		z = u.zone("matter:"+id, func() { u.openMatter(id); u.arrange() })
	}
	on := u.onLine(l)
	inside := on && (u.sel >= 0 || u.view != "matter") // the keys are on a row of the page or on a card: the strong mark is there
	bg, ink := p.Bg, p.Mut
	k := look{Zn: z}
	switch {
	case inside:
		bg, ink = p.Raise, p.Ink
	case on:
		bg, ink = p.Sel, p.Ink
	case u.hot(z):
		bg, ink = p.Raise, p.Ink
	}
	g.Fill(x-1, y, w+2, 1, bg, z)
	if on && !inside {
		g.Set(x-1, y, "▎", p.You, k)
	}
	switch l.kind {
	case eAll:
		g.Text(x, y, "≡", p.Key, k)
		g.Text(x+2, y, cut(t("allMatters"), w-10), ink, look{At: bold, Zn: z})
		if n := u.newMatters(); n > 0 {
			e := g.Right(x+w, y, num(n), p.Done, look{At: bold, Zn: z})
			g.Text(e-wd(num(n))-2, y, "●", p.Done, k)
		}
	case eRest:
		g.Text(x, y, "○", p.Faint, k)
		g.Text(x+2, y, cut(t("calmMatters", "n", num(l.n)), w-3), ink, k)
	case eName:
		if m := l.matter; m.Waits()+len(u.asksOf(m)) > 0 || m.New() || on {
			ink = p.Ink
		}
		g.Text(x+2, y, l.text, ink, look{At: bold, Zn: z})
	case eMatter:
		m := l.matter
		n := m.Waits() + len(u.asksOf(m))
		sign, si := "○", p.Faint
		switch {
		case m.New():
			sign, si = "●", p.Done
		case n > 0:
			sign, si = "◆", p.You
		}
		if n > 0 || m.New() || on {
			ink = p.Ink
		}
		g.Text(x, y, sign, si, k)
		right := u.ago(m.At)
		e := g.Right(x+w, y, right, p.Faint, k) - wd(right)
		if n > 0 { // the count stands clear of the age: they are two numbers
			e = g.Right(e-2, y, num(n), p.You, look{At: bold, Zn: z}) - wd(num(n))
		}
		name := l.text
		if name == "" {
			name = cut(m.Title, e-x-3)
		}
		g.Text(x+2, y, name, ink, look{At: bold, Zn: z})
	}
}

// matterRight are the cells that the count and the age take at the end of
// the line of a matter, with the air before them.
func (u *ui) matterRight(m *model.Matter) int {
	n := wd(u.ago(m.At)) + 1
	if k := m.Waits() + len(u.asksOf(m)); k > 0 {
		n += wd(num(k)) + 2
	}
	return n
}

// dueWord is the deadline of a row in the frame of the card.
func (u *ui) dueWord(a *model.Ask) string {
	now := u.now().Unix()
	s := u.words.T("by", "t", u.words.When(a.Due, now, false))
	if say.HM(a.Due) == "23:59" { // a day without an hour
		s = u.words.T("by", "t", u.inSentence(u.words.DateWord(a.Due, now, false)))
	}
	return s
}
