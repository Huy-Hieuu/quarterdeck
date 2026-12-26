package watch

import (
	"slices"
	"strings"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/say"
)

// opening says which card to draw, and how open it is.
type opening struct {
	ask    *model.Ask
	putOff bool
	press  int
	phase  int     // 0 rests, 1 closes, 2 opens after an answer, 3 is another card, 4 is new on an empty screen
	part   float64 // of the phase
}

func (u *ui) opening() opening {
	o := opening{ask: u.current(), putOff: u.putOff, press: -1, part: 1}
	if u.held != "" { // the choice is on its way to the server
		o.press = u.chosen
	}
	switch p := u.part(leaving); {
	case p < .45 && u.gone != nil:
		o = opening{ask: u.gone, putOff: u.goneOff, press: -1, phase: 1, part: p / .45}
		if p < .22 {
			o.press = u.chosen
		}
	case p < 1:
		o.phase, o.part = 2, (p-.45)/.55
	case u.part(turning) < 1:
		o.phase, o.part = 3, u.part(turning)
	case u.part(rising) < 1:
		o.phase, o.part = 4, u.part(rising)
	}
	return o
}

// putOffs are the choices of "later".
func (u *ui) putOffs() []model.Option {
	w := u.words
	return []model.Option{
		{Label: w.T("off1"), Detail: w.T("off1d")},
		{Label: w.T("off2"), Detail: w.T("off2d", "d", w.DayMonth(u.now().Unix()+7*86400))},
		{Label: w.T("off3"), Detail: w.T("off3d")},
	}
}

func (u *ui) optionsOf(a *model.Ask, putOff bool) []model.Option {
	if putOff {
		return u.putOffs()
	}
	return a.Options
}

func (u *ui) chips(a *model.Ask) []string {
	switch {
	case !u.snap.Can.Ask && !u.snap.Can.Forward || u.dueOf(a) != nil:
		return nil
	case len(a.Chips) > 0:
		return a.Chips
	}
	return u.words.Chips
}

func (u *ui) drawChips(g *grid, x, y, w int, a *model.Ask) {
	end := x + w
	for i, c := range u.chips(a) {
		if x+wd(c) > end {
			continue
		}
		z := u.zone("chip:"+num(i), func() { u.tell(a, c) })
		ink := u.p.Mut
		if u.hot(z) {
			ink = u.p.Ink
		}
		x = g.Text(x, y, c, ink, look{At: under, Zn: z}) + 3
	}
}

// story are the words under the question, one text for each paragraph.
func (u *ui) story(a *model.Ask) (out []string) {
	todo := a.Waits
	if a.Work && todo != "" {
		todo = u.words.T("toDo") + ": " + todo
	}
	what := a.What
	if a.About != "" { // it says the same in full
		what = ""
	}
	for _, s := range []string{what, todo} {
		if s != "" {
			out = append(out, s)
		}
	}
	if a.Recommend != "" {
		out = append(out, u.words.T("suggests")+": "+a.Recommend)
	}
	return out
}

// context are the parts of a card that let the person decide without asking
// back: what stands before the choices, and what after them.
func (u *ui) context(a *model.Ask) (before, after []told) {
	add := func(to *[]told, name string, said ...string) {
		if said = slices.DeleteFunc(said, func(s string) bool { return s == "" }); len(said) > 0 {
			*to = append(*to, told{name: u.words.T(name), said: said})
		}
	}
	add(&before, "ctxAbout", a.About, a.Needs)
	add(&after, "ctxBecause", a.Because)
	add(&after, "ctxWait", a.Wait)
	add(&after, "ctxUnsure", a.Unsure)
	return before, after
}

// thin reports a decision whose card does not say enough to decide on.
func (u *ui) thin(a *model.Ask) bool {
	return len(a.Options) > 1 && a.About == "" && !a.Unread && u.dueOf(a) == nil
}

// told is what a piece of work says for itself, under the name of each part:
// the question of the person, the answer, how it stands, and what was before.
// most is how many of the older lines are given, 0 for all.
type told struct {
	name string // "" when each line says it
	said []string
	old  bool
}

func (u *ui) told(a *model.Ask, most int) (out []told) {
	t := u.words.T
	if a.Mine != "" {
		out = append(out, told{name: t("youAsked"), said: []string{a.Mine}})
	}
	if len(a.Says) > 0 {
		out = append(out, told{name: t("theAnswer"), said: a.Says})
	}
	var now []string
	if a.Stand != "" {
		now = append(now, t("standNow")+": "+a.Stand)
	}
	if a.Next != "" {
		now = append(now, t("upNext")+": "+a.Next)
	}
	if now != nil {
		out = append(out, told{said: now})
	}
	if n := len(a.Past); n > 0 {
		name, past := t("earlier"), a.Past
		if most > 0 && n > most {
			name, past = name+" · "+num(n), past[n-most:]
		}
		list := told{name: name, old: true}
		for _, x := range past {
			s := x.Text
			if x.At > 0 {
				s = u.words.When(x.At, u.now().Unix(), false) + "  " + s
			}
			list.said = append(list.said, s)
		}
		out = append(out, list)
	}
	return out
}

// shortURL is a link without what every link has.
func shortURL(s string) string {
	s = cell.Clean(s)
	for _, p := range []string{"https://", "http://"} {
		s = strings.TrimPrefix(s, p)
	}
	return strings.TrimSuffix(s, "/")
}

// project is what a decision is about, or in a warning colour that no record
// says it.
func (u *ui) project(a *model.Ask) (string, color) {
	if a.Project == "" && a.Work {
		return u.words.T("ledger"), u.p.Ink
	}
	if a.Project == "" {
		return u.words.T("noProject"), u.p.You
	}
	return a.Project, u.p.Ink
}

// frame is the border of a decision: the project and the topic on the left, who
// asks and how long it has waited on the right.
func (u *ui) frame(a *model.Ask) box {
	p, w, now := u.p, u.words, u.now().Unix()
	b := box{bg: p.Panel, line: p.BYou, mark: "◆", markInk: p.You}
	if d := u.dueOf(a); d != nil {
		b.line, b.markInk, b.title = p.BVio, p.Vio, w.T("dates")
		b.right = w.DateWord(d.When, now, d.Timed)
		if say.DayOf(d.When, now) == 0 && d.Timed {
			b.right = strings.ToLower(w.T("today")) + " " + b.right
			if left := u.left(d); left != "" {
				b.short = left
				b.right += " · " + left
			}
		}
		return b
	}
	b.lead, b.leadInk = u.project(a)
	if !slices.ContainsFunc(strings.Split(a.Project, " · "), func(s string) bool { return strings.EqualFold(s, a.Name) }) { // it says so already
		b.title = a.Name
	}
	b.who = a.Agent + " · "
	if a.Unread {
		b.line, b.mark, b.markInk = p.Line, "○", p.Mut
		if a.Since > 0 {
			b.short = w.Span(now - a.Since)
			b.right = w.When(a.Since, now, false)
		}
		return b
	}
	if a.Since > 0 {
		b.short = w.Span(now - a.Since)
		b.right = w.T("waitsAge", "t", b.short)
	}
	switch {
	case a.Due > 0 && a.Work:
		b.right = u.dueWord(a)
	case a.Due > 0:
		b.right = w.T("by", "t", w.When(a.Due, now, false))
	}
	if u.isStuck(a) {
		b.line, b.mark, b.markInk, b.rightInk = p.BadLn, "✕", p.Bad, p.Bad
	}
	return b
}

// isStuck reports a decision whose task cannot go on.
func (u *ui) isStuck(a *model.Ask) bool {
	t := u.task(a.Task)
	return a.Task != "" && t != nil && t.State == model.Bad
}

func (u *ui) task(id string) *model.Task {
	for i := range u.snap.Tasks {
		if u.snap.Tasks[i].ID == id {
			return &u.snap.Tasks[i]
		}
	}
	return nil
}

func (u *ui) age(a *model.Ask) string {
	if a.Since == 0 {
		return ""
	}
	return u.words.Span(u.now().Unix() - a.Since)
}

// receipt is the last thing the person did, with the time left to take it back.
type receipt struct {
	what, text string
	leaves     bool   // it is sent when the time to take it back is over
	about      string // the decision it answered
	given      string // and the answer, when it goes out by itself: the page of its matter shows both in one line
	name       string
	back       func()
}

// drawReceipt returns the rows it took.
func (u *ui) drawReceipt(g *grid, x, y, w int) int {
	r, p := u.done, u.p
	if r == nil {
		return 0
	}
	if m, ok := u.moves[undoing]; ok {
		z := u.zone("undo", u.undo)
		l := look{Zn: z}
		if u.hot(z) {
			l.Bg = p.Clip
			g.Fill(x, y, w, 2, p.Clip, z)
		}
		g.Zone(x, y, w, 2, z)
		left := m.long - u.now().Sub(m.at)
		word := "⌫"
		if u.narrow {
			word = strings.ToLower(u.words.T("undo"))
		}
		tail := num(int((left+time.Second-1)/time.Second)) + "s"
		what, mark, mi := r.what, "✓", p.Done
		if r.leaves {
			mark, mi = "◌", p.You
		}
		if r.leaves && !u.narrow {
			what += " (" + u.words.T("takesBack") + ")"
		} else {
			tail = "↶ " + word + " " + tail
		}
		g.Text(x+1, y, mark, mi, l)
		xx := g.Text(x+3, y, what+": ", p.Mut, l)
		l.At = bold
		g.Text(xx, y, cut(r.text, x+w-xx-wd(tail)-3), p.Ink, l)
		l.At = 0
		g.Right(x+w-1, y, tail, p.Mut, l)
		u.rest(g, x+1, y+1, w-2, float64(left)/float64(m.long))
		return 3
	}
	if r.about == "" {
		return 0 // nothing more to say about it
	}
	what, mark := r.what, "✓"
	if a := u.find(r.about); a != nil && a.Answer != nil {
		if s := map[string]string{"sending": "sending", "pending": "sending", "sent": "sent", "copied": "copied"}[a.Answer.State]; s != "" {
			what = u.words.T(s)
			if s == "sending" {
				mark = "◌"
			}
		} else {
			return 0 // it did not arrive, and the card says so
		}
	}
	text := what + ": " + r.text
	if r.name != "" {
		text += " · " + r.name
	}
	g.Text(x+1, y, mark, p.Faint, look{})
	g.Text(x+3, y, cut(text, w-4), p.Faint, look{})
	return 2
}

// about names a decision in a few words, for a line outside its card.
func (u *ui) about(a *model.Ask) string {
	name, _ := u.project(a)
	if a.Name != "" && a.Name != name {
		name += " · " + a.Name
	}
	return name
}
