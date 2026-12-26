package watch

import (
	"cmp"
	"strings"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/paint"
	"github.com/Huy-Hieuu/quarterdeck/internal/say"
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
	before, after := u.context(a)
	for _, x := range append(before, u.told(a, 0)...) {
		if x.name != "" {
			list = append(list, u.head(x.name, "", w, p.Mut))
		}
		for _, s := range x.said {
			list = append(list, u.text(s, w, p.Ink, 0))
		}
		list = append(list, gap(1))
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
		said := []string{cmp.Or(o.Does, o.Detail), o.Why}
		for _, x := range [][2]string{{"optGain", o.Gain}, {"optLose", o.Lose}, {"optUndo", o.Undo}} {
			if x[1] != "" {
				said = append(said, t(x[0])+": "+x[1])
			}
		}
		for _, s := range said {
			if s != "" {
				list = append(list, u.text(cell.Clean(s), w, p.Mut, 0))
			}
		}
		if a.Pic != nil && i < len(a.Pic.Choices) && a.Pic.Choices[i].Say != "" {
			list = append(list, u.text(u.sign.arrow+" "+a.Pic.Choices[i].Say, w, p.Run, 0))
		}
		list = append(list, gap(1))
	}
	for _, x := range after {
		list = append(list, u.head(x.name, "", w, p.Mut), u.text(x.said[0], w, p.Ink, 0), gap(1))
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
	columns, accounts := u.limitRows(w), u.accounts(0)
	top, end, n := 0, 0, 0
	for _, p := range list {
		n += p.rows
	}
	u.sel = min(u.sel, len(accounts)-1)
	for i := range accounts {
		a := &accounts[i]
		dead := down || !a.Known
		var under []line
		login := u.loginRows(a, w, num(i))
		// row draws an account that can be chosen, with its login below it.
		row := func(rows int, draw func(g *grid, y int, l look)) {
			all := rows + len(login.lines)
			if u.sel == i {
				top, end = n, n+all
			}
			n += all + 1
			list = append(list, piece{all, func(g *grid, y int) {
				l := u.ground(g, y, w, all, u.sel == i, true, "account:"+num(i), func() { u.sel = i })
				draw(g, y, l)
				if len(login.lines) > 0 {
					login.draw(g, 1, y+rows, l)
				}
			}}, gap(1))
		}
		if a.NoLogin {
			row(1, func(g *grid, y int, l look) {
				l.At = bold
				e := g.Text(1, y, cut(a.Name, w), p.Mut, l)
				l.At = 0
				g.Text(e, y, cut(address(a), w+1-e), p.Mut, l)
			})
			continue
		}
		if a.Resets > 0 {
			ink, at := u.resetInk(a)
			under = append(under, line{text: cut(u.words.Resets(a), w), ink: ink, at: at}, line{text: cut(u.words.Until(a, now), w), ink: ink, at: at})
			if a.Expiring == 0 {
				under = under[:len(under)-1]
			}
		}
		var limits []*say.Limit
		for _, l := range say.Limits(a) {
			if l != nil && !dead {
				limits = append(limits, l)
			}
		}
		row(len(limits)+len(under)+1, func(g *grid, y int, l look) {
			word, ink := u.forecast(a), p.Mut
			switch {
			case dead:
				word = t("unknown")
			case a.Low:
				ink = p.You
			}
			l.At = bold
			at := g.Text(1, y, cut(a.Name, w-wd(word)-1), p.Ink, l)
			l.At = 0
			at = g.Text(at, y, cut(address(a), w-wd(word)-at), p.Mut, l)
			g.Right(w+1, y, cut(word, w-at), ink, l)
			for i, l := range limits {
				u.limit(g, 1, y+1+i, columns, a, l)
			}
			for i, l := range under {
				g.Text(1, y+1+len(limits)+i, l.text, l.ink, look{At: l.at})
			}
		})
	}
	if u.sel >= 0 {
		u.keep(top, end, h)
	}
	u.column(g, x, y, w, h, list[:len(list)-1])
}
