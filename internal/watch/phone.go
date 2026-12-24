package watch

import (
	"math"
	"strings"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/paint"
)

// The pages the ring opens. Each is one long column that a finger moves.

// piece is some rows of such a column.
type piece struct {
	rows int
	draw func(g *grid, y int) // from column 1
}

// column draws the part of the pieces that is in sight.
func (u *ui) column(g *grid, x, y, w, h int, list []piece) {
	all := 0
	for _, p := range list {
		all += p.rows
	}
	u.down = max(0, min(u.down, all-h))
	d, at := paint.New(w+2, max(h, 0), u.p.Bg), -u.down
	for _, p := range list {
		if at+p.rows > 0 && at < h && p.draw != nil {
			p.draw(d, at)
		}
		at += p.rows
	}
	g.Blit(d, x-1, y, 0, d.H)
	u.thumb(g, x+w, y, h, all, u.down)
}

func gap(n int) piece { return piece{rows: n} }

// text is a text in as many rows as it needs.
func (u *ui) text(s string, w int, ink color, at paint.Attr) piece {
	rows := fold(s, w, 0)
	return piece{len(rows), func(g *grid, y int) {
		for i, r := range rows {
			g.Text(1, y+i, r, ink, look{At: at})
		}
	}}
}

// head names what follows.
func (u *ui) head(s, right string, w int, ink color) piece {
	return piece{2, func(g *grid, y int) {
		end := g.Text(1, y, cut(s, w), ink, look{At: bold})
		for i := end + 1; i < w-wd(right); i++ {
			g.Set(i, y, "─", u.p.Line, look{})
		}
		g.Right(w+1, y, right, ink, look{At: bold})
	}}
}

// slab is a row to press, with half a row of air on each side. rows says what
// stands in it, and a slab without a name only shows something.
func (u *ui) slab(w, rows int, name string, do func(), draw func(g *grid, y int, l look)) piece {
	p := u.p
	return piece{rows + 2, func(g *grid, y int) {
		l := look{Bg: p.Raise}
		if do != nil {
			if l.Zn = u.zone(name, do); u.hot(l.Zn) {
				l.Bg = p.Clip
			}
		}
		for i := range w + 2 {
			up, down := "▄", "▀"
			if p.Flat {
				up, down = "─", " "
			}
			ink := l.Bg
			if p.Flat {
				ink = p.Line
			}
			g.Set(i, y, up, ink, look{Bg: p.Bg, Zn: l.Zn})
			g.Set(i, y+rows+1, down, ink, look{Bg: p.Bg, Zn: l.Zn})
		}
		g.Fill(0, y+1, w+2, rows, l.Bg, l.Zn)
		draw(g, y+1, l)
	}}
}

// tasksPage says what runs now, what is stuck and what waits. Three buttons
// under it lead to the dates, the whole ledger and the last seven days.
func (u *ui) tasksPage(g *grid, x, y, w, h int) {
	p, t := u.p, u.words.T
	var list []piece
	for _, group := range []struct{ state, title string }{{model.Run, "gRun"}, {model.Bad, "gStuck"}, {model.Wait, "gOthers"}} {
		var of []*model.Task
		for i := range u.snap.Tasks {
			if k := &u.snap.Tasks[i]; k.State == group.state {
				of = append(of, k)
			}
		}
		if len(of) == 0 && group.state != model.Run {
			continue
		}
		mark, ink := u.signOf(group.state)
		if group.state == model.Wait {
			ink = p.Mut
		}
		list = append(list, u.head(t(group.title), num(len(of)), w, ink))
		if len(of) == 0 {
			list = append(list, u.text(t("nothingHere"), w, p.Mut, 0), gap(1))
		}
		for _, k := range of {
			list = append(list, u.taskSlab(k, mark, ink, w))
		}
		list = append(list, gap(1))
	}
	for _, r := range u.quiet() {
		list = append(list, piece{2, func(g *grid, y int) {
			z := u.zone(r.zone, r.do)
			ink := p.Faint
			if u.hot(z) {
				ink = p.Mut
			}
			g.Text(1, y, cut(r.text, w), ink, look{})
			g.Zone(0, y, w+2, 2, z)
		}})
	}
	u.column(g, x, y, w, h-4, list)
	// The other lists stay in reach of the thumb.
	tiles := []struct{ mark, word, view string }{{"◆", t("dates"), "dates"}, {"✓", t("ledger"), "work"}, {"≡", t("week"), "week"}}
	tw := w / 3
	for i, k := range tiles {
		tile := paint.New(tw, 3, p.Bg)
		u.slab(tw-2, 1, "go:"+k.view, func() { u.show(k.view) }, func(g *grid, y int, l look) {
			s := k.mark + " " + k.word
			if wd(s) > tw {
				s = cut(k.word, tw)
			}
			l.At = bold
			g.Text((tw-wd(s))/2, y, s, p.Ink, l)
		}).draw(tile, 0)
		g.Blit(tile, x-1+i*(tw+1), y+h-3, 0, 3)
	}
}

// taskSlab is one task: its name, who has it and how far it is, and the words
// of the agent.
func (u *ui) taskSlab(k *model.Task, mark string, ink color, w int) piece {
	p, t := u.p, u.words.T
	name, by := fold(k.Name, w-3, 2), k.Agent
	if k.Step >= 0 && k.Step < len(u.words.Steps) && k.State == model.Run {
		by += " · " + u.words.Steps[k.Step]
	}
	if k.Label != "" && k.State != model.Run {
		by += " · " + k.Label
	}
	var more []string
	if k.Why != "" {
		more = append(more, fold(t("forWhat")+" "+k.Why, w-3, 2)...)
	}
	if k.Now != "" && k.Now != k.Label {
		more = append(more, fold(k.Now, w-3, 3)...)
	}
	rows, do := len(name)+1+len(more), (func())(nil)
	if len(k.Links) > 0 {
		url := k.Links[0].URL
		rows, do = rows+1, func() { u.browse(url) }
	}
	return u.slab(w, rows, "task:"+k.ID, do, func(g *grid, y int, l look) {
		g.Text(1, y, mark, ink, l)
		l.At = bold
		for i, s := range name {
			g.Text(3, y+i, s, p.Ink, l)
		}
		l.At = 0
		y += len(name)
		g.Text(3, y, cut(by, w-2), p.Mut, l)
		for i, s := range more {
			g.Text(3, y+1+i, s, p.Mut, l)
		}
		if do != nil {
			l.At = under
			g.Text(3, y+1+len(more), cut("↗ "+shortURL(k.Links[0].URL), w-2), p.Run, l)
		}
	})
}

// closelyPage is all there is to know about the open decision. The choices are
// only words here: picking one stays on its card.
func (u *ui) closelyPage(g *grid, x, y, w, h int) {
	a, p, t := u.current(), u.p, u.words.T
	if a == nil {
		return
	}
	name, _ := u.project(a)
	if a.Name != "" && !strings.EqualFold(a.Name, name) {
		name += " · " + a.Name
	}
	if a.Agent != "" {
		name += " · " + a.Agent
	}
	if s := u.age(a); s != "" {
		name += " · " + t("waitsAge", "t", s)
	}
	list := []piece{u.text(name, w, p.Mut, 0), u.text(a.Question, w, p.Ink, bold), gap(1)}
	if k, ok := u.drawn(a, w, 1<<10, u.seenIn(a), p.Bg); ok {
		list = append(list, k, gap(1))
	}
	for _, s := range u.story(a) {
		list = append(list, u.text(s, w, p.Mut, 0), gap(1))
	}
	if len(a.Options) > 0 {
		list = append(list, gap(1), u.head(t("choices"), num(len(a.Options)), w, p.You))
	}
	for i, o := range a.Options {
		label := num(i+1) + "  " + cell.Clean(o.Label)
		if o.Rec {
			label += " · " + strings.ToLower(t("recommended"))
		}
		ink := p.Ink
		if o.Rec {
			ink = p.Done
		}
		list = append(list, u.text(label, w, ink, bold))
		for _, s := range []string{o.Detail, o.Why} {
			if s != "" {
				list = append(list, u.text(cell.Clean(s), w, p.Mut, 0))
			}
		}
		if a.Pic != nil && i < len(a.Pic.Choices) && a.Pic.Choices[i].Say != "" {
			list = append(list, u.text(u.sign.arrow+" "+a.Pic.Choices[i].Say, w, p.Run, 0))
		}
		list = append(list, gap(1))
	}
	for i, l := range a.Links {
		list = append(list, piece{2, func(g *grid, y int) {
			z := u.zone("clink:"+num(i), func() { u.browse(l.URL) })
			g.Text(1, y, cut("↗ "+shortURL(l.URL), w), p.Run, look{At: under})
			g.Zone(0, y, w+2, 2, z)
		}})
	}
	if talk := u.talk(a, w); len(talk) > 0 {
		list = append(append(list, gap(1), u.head(t("talkName"), num(len(a.Thread)), w, p.Mut)), talk...)
	}
	if a.Raw != "" {
		list = append(list, gap(1), u.head(t("record"), "", w, p.Mut), u.text(a.Raw, w, p.Mut, 0))
	}
	u.column(g, x, y, w, h, list)
}

// quotaColumn gives every account the whole width.
func (u *ui) quotaColumn(g *grid, x, y, w, h int) {
	p, t, now := u.p, u.words.T, u.now().Unix()
	if len(u.snap.Accounts) == 0 {
		g.Text(x, y, cut(t("noQuota"), w), p.Mut, look{})
		return
	}
	var list []piece
	down, since := u.quotaDown()
	if down {
		s := "✕ " + t("sourceDown", "n", "quota")
		if since > 0 {
			s += " " + t("since", "t", u.words.When(since, now, false))
		}
		list = append(list, u.text(s, w, p.Ink, 0), gap(1))
	}
	for i := range u.snap.Accounts {
		a := &u.snap.Accounts[i]
		dead := down || !a.Known
		var under []line
		add := func(s string, ink color) {
			if s != "" {
				under = append(under, line{text: cut(s, w), ink: ink})
			}
		}
		switch {
		case dead:
		case a.Low:
			add(u.forecast(a), p.You)
			if a.Refill > now {
				add(t("fullAgain")+" "+u.words.DateWord(a.Refill, now, true), p.Mut)
			}
		default:
			add(u.forecast(a), p.Mut)
		}
		if a.NoLogin {
			list = append(list, piece{2, func(g *grid, y int) {
				end := g.Text(1, y, cut(a.Name, w/2), p.Mut, look{At: bold})
				g.Right(w+1, y, cut(t("loginGone"), w-end), p.You, look{})
			}})
			continue
		}
		if a.Resets > 0 {
			ink, at := u.resetInk(a)
			under = append(under, line{text: cut(u.words.Resets(a), w), ink: ink, at: at}, line{text: cut(u.words.Until(a, now), w), ink: ink, at: at})
			if a.Expiring == 0 {
				under = under[:len(under)-1]
			}
		}
		list = append(list, piece{len(under) + 3, func(g *grid, y int) {
			value, ink := t("unknown"), p.Mut
			if !dead {
				value, ink = num(int(math.Round(u.leftOf(a))))+"%", p.Amount(u.leftOf(a)/100)
			}
			g.Text(1, y, cut(a.Name, w-wd(value)-1), p.Ink, look{At: bold})
			g.Right(w+1, y, value, ink, look{At: bold})
			u.accountMeter(g, 1, y+1, w, a, dead)
			for i, l := range under {
				g.Text(1, y+2+i, l.text, l.ink, look{At: l.at})
			}
		}})
	}
	u.column(g, x, y, w, h, list)
}
