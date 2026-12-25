package watch

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/say"
	"github.com/Huy-Hieuu/quarterdeck/internal/server"
)

// Everything that waits for the person is one list: the dates that are due, the
// decisions, and the rows of the work file. A wide screen has it on the left.
// It keeps its order until the person moves, so no line goes away from under
// the eye because an agent wrote something.

const (
	listFrom  = 130 // columns; with less, one line under the talk says what is next
	listLeast = 30
	listWell  = 36
	listMost  = 48
	awayFor   = 10 * time.Minute // without a key; then nobody holds a place in the list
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
	list := u.open()
	type line struct {
		head string
		ask  *model.Ask
		gone *ghost
	}
	var lines []line
	head, wait, news := "", 0, 0
	add := func(id string, l line) {
		if h := u.heads[id]; h != head {
			if len(lines) > 0 {
				lines = append(lines, line{})
			}
			lines, head = append(lines, line{head: h}), h
		}
		lines = append(lines, l)
	}
	for _, id := range u.order {
		if i := place(list, id); i >= 0 {
			wait++
			add(id, line{ask: list[i]})
		} else if i := slices.IndexFunc(u.ghosts, func(l ghost) bool { return l.ask.ID == id }); i >= 0 {
			if l := &u.ghosts[i]; l.until.IsZero() || now.Before(l.until) {
				add(id, line{ask: &l.ask, gone: l})
			}
		}
	}
	news = len(list) - wait
	if len(lines) == 0 && news == 0 {
		g.Text(x, y, cut(t("calm"), w), p.Faint, look{})
		return
	}
	title := t("toDecide")
	if len(lines) > 0 && lines[0].head == t("listNews") { // nothing else waits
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
		lines = slices.DeleteFunc(lines, func(l line) bool { return l.ask == nil && l.head == "" })
	}
	on := max(0, slices.IndexFunc(lines, func(l line) bool { return l.ask != nil && l.gone == nil && l.ask.ID == u.cur }))
	top := on
	if on > 0 && lines[on-1].ask == nil {
		top-- // its group is seen too
	}
	u.listAt = max(0, min(max(min(u.listAt, top), on-h+1), len(lines)-h))
	for i, l := range lines[u.listAt:min(len(lines), u.listAt+h)] {
		yy := y + i
		if l.ask == nil {
			ink, k := p.Faint, look{}
			switch l.head {
			case t("dueSoon"), t("urgent"):
				ink = p.You
			case t("listNews"): // it begins the second part of the list
				ink, k.At = p.Mut, bold
			}
			g.Text(x, yy, cut(l.head, w), ink, k)
			continue
		}
		a := l.ask
		if l.gone != nil {
			mark, word := "✓", ""
			if l.gone.sent {
				word = u.inSmall(t("sent"))
			}
			g.Text(x, yy, mark, p.Done, look{})
			g.Text(x+2, yy, cut(a.Question, w-3-wd(word)), p.Faint, look{})
			g.Right(x+w, yy, word, p.Done, look{})
			continue
		}
		z := u.zone("pick:"+a.ID, func() { u.hop(a.ID) })
		bg, ink, at := p.Bg, p.Mut, look{Zn: z}
		if a.ID == u.cur {
			bg, ink, at.At = p.Sel, p.Ink, bold
		} else if u.hot(z) {
			bg, ink = p.Raise, p.Ink
		}
		g.Fill(x-1, yy, w+2, 1, bg, z)
		if a.ID == u.cur {
			g.Set(x-1, yy, "▎", p.You, look{Zn: z})
		}
		switch {
		case a.News():
			g.Text(x, yy, "●", p.Done, look{Zn: z})
		case u.isStuck(a):
			g.Text(x, yy, "✕", p.Bad, look{Zn: z})
		case u.fresh[a.ID]:
			g.Text(x, yy, "+", p.You, look{Zn: z})
		}
		right, ri := u.age(a), p.Faint
		if due := u.soon(a); due > 0 {
			right, ri = u.words.Span(due-now.Unix()), p.You
			if due <= now.Unix() {
				right = t("passed")
			}
		}
		g.Text(x+2, yy, cut(a.Question, w-3-wd(right)), ink, at)
		g.Right(x+w, yy, right, ri, look{Zn: z})
	}
	u.thumb(g, x+w+1, y, h, len(lines), u.listAt)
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
