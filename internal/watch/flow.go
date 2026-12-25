package watch

import (
	"slices"
	"strings"

	"github.com/Huy-Hieuu/quarterdeck/internal/card"
	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/paint"
)

// The flows of a card: one lane of boxes for each choice, and one for today.
// A step that every choice has is quiet and stands in the same row in each
// lane, so what is left is what the decision is about.

const (
	laneLeast = 18 // cells of a lane beside others
	laneAir   = 2
)

type lane struct {
	choice int // or -1: how it is today
	label  string
	rec    bool
	steps  []string
	end    *card.End
	at     []int // the slot of each step
}

// flow is the lanes of one card with their steps in slots.
type flow struct {
	tight bool // the screen is low
	*ui
	lanes  []lane
	shared []bool // the slot holds a step that all choices have
}

func sameStep(a, b string) bool {
	return strings.EqualFold(strings.Join(strings.Fields(a), " "), strings.Join(strings.Fields(b), " "))
}

// common is the longest list of steps that both have in the same order.
func common(a, b []string) (out []string) {
	n := make([][]int, len(a)+1)
	for i := range n {
		n[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if n[i][j] = max(n[i+1][j], n[i][j+1]); sameStep(a[i], b[j]) {
				n[i][j] = n[i+1][j+1] + 1
			}
		}
	}
	for i, j := 0, 0; i < len(a) && j < len(b); {
		switch {
		case sameStep(a[i], b[j]):
			out = append(out, a[i])
			i, j = i+1, j+1
		case n[i+1][j] >= n[i][j+1]:
			i++
		default:
			j++
		}
	}
	return out
}

func (u *ui) flowOf(a *model.Ask) flow {
	f := flow{ui: u}
	if len(a.Flow) > 0 {
		f.lanes = append(f.lanes, lane{choice: -1, label: u.words.T("asIs"), steps: a.Flow})
	}
	var all []string
	first := true
	for i, o := range a.Options {
		if len(o.Flow) == 0 {
			continue
		}
		f.lanes = append(f.lanes, lane{choice: i, label: num(i+1) + " " + cell.Clean(o.Label), rec: o.Rec, steps: o.Flow, end: o.End})
		if first {
			all, first = o.Flow, false
		} else {
			all = common(all, o.Flow)
		}
	}
	// Between two shared steps every lane gets the room the longest one needs.
	wide := make([]int, len(all)+1)
	place := func(visit func(l *lane, i, part, in int, is bool)) {
		for k := range f.lanes {
			l := &f.lanes[k]
			has := all
			if l.choice < 0 {
				has = common(all, l.steps)
			}
			part, in, next := 0, 0, 0
			for i, s := range l.steps {
				if next < len(has) && sameStep(s, has[next]) {
					for !sameStep(all[part], s) {
						part++
						in = 0
					}
					visit(l, i, part, 0, true)
					part, in, next = part+1, 0, next+1
					continue
				}
				visit(l, i, part, in, false)
				in++
			}
		}
	}
	place(func(_ *lane, _, part, in int, is bool) {
		if !is {
			wide[part] = max(wide[part], in+1)
		}
	})
	start := make([]int, len(all)+1)
	for i := range all {
		start[i+1] = start[i] + wide[i] + 1
	}
	f.shared = make([]bool, start[len(all)]+wide[len(all)])
	for i := range all {
		f.shared[start[i]+wide[i]] = len(a.Options) > 1
	}
	place(func(l *lane, _, part, in int, is bool) {
		at := start[part] + in
		if is {
			at = start[part] + wide[part]
		}
		l.at = append(l.at, at)
	})
	return f
}

// beside is the width of a lane when all stand beside each other, 0 when they
// have no room for it. Today is the first to go under the others.
func (f *flow) beside(w int) int {
	n := len(f.lanes)
	if f.narrow || n == 0 {
		return 0
	}
	if lw := (w - (n-1)*laneAir) / n; lw >= laneLeast {
		return min(lw, 34)
	}
	return 0
}

// own reports a step that only this choice has. That is what the eye looks for.
func (f *flow) own(l *lane, i int) bool {
	if l.choice < 0 || f.shared[l.at[i]] {
		return false
	}
	for _, o := range f.lanes {
		if o.choice >= 0 && o.choice != l.choice && slices.ContainsFunc(o.steps, func(s string) bool { return sameStep(s, l.steps[i]) }) {
			return false
		}
	}
	return true
}

// slot is how many rows a step with h rows of words takes. On a low screen
// what the choices share is only its words, so the boxes are what differs.
func (f *flow) slot(s, h int) int {
	if f.tight && f.shared[s] {
		return h
	}
	return h + 2
}

// heights are the rows of words in each slot, and of the ends.
func (f *flow) heights(lw int) (slots []int, end int) {
	slots = make([]int, len(f.shared))
	for _, l := range f.lanes {
		for i, s := range l.steps {
			slots[l.at[i]] = max(slots[l.at[i]], len(fold(s, lw-4, 2)))
		}
		if l.end != nil {
			end = max(end, len(fold(l.end.Text, lw-2, 2)))
		}
	}
	return slots, end
}

// titles is how many rows the names of lanes that stand beside each other take:
// a long one goes on in the next row.
func (f *flow) titles(w int) (n int) {
	for i := range f.lanes {
		n = max(n, len(f.label(&f.lanes[i], w)))
	}
	return n
}

func (f *flow) label(l *lane, w int) []string { return fold(l.label, w-2-2*btoi(l.rec), 0) }

func (f *flow) rows(w int) (n int) {
	if lw := f.beside(w); lw > 0 {
		slots, end := f.heights(lw)
		for s, h := range slots {
			n += f.slot(s, h)
		}
		return n + f.titles(lw) + end
	}
	for i, l := range f.lanes {
		_, h := f.inRow(&l, w)
		if n += h; i > 0 {
			n++
		}
	}
	return n
}

func (f *flow) draw(g *grid, x, y, w int, seen int, bg color) {
	if lw := f.beside(w); lw > 0 {
		slots, _ := f.heights(lw)
		x += (w - len(f.lanes)*lw - (len(f.lanes)-1)*laneAir) / 2
		for i := range f.lanes {
			f.down(g, x+i*(lw+laneAir), y, lw, &f.lanes[i], slots, seen, bg)
		}
		return
	}
	for i := range f.lanes {
		y += f.across(g, x, y, w, &f.lanes[i], seen, bg) + 1
	}
}

// title names a lane. A press shows it alone, it never picks.
func (f *flow) title(g *grid, x, y, w int, l *lane, seen int, bg color) paint.Zone {
	p := f.p
	z := f.zone("lane:"+num(l.choice+1), func() {
		if f.seen == l.choice {
			f.look(len(f.lanes) + 9)
		} else {
			f.look(l.choice)
		}
	})
	k, ink := look{Bg: bg, Zn: z, At: bold}, p.Ink
	on := seen >= 0 && seen == l.choice
	switch {
	case on:
		k.Bg = p.Sel
		if p.Flat {
			k.Bg = paint.Invert
		}
		g.Fill(x, y, w, len(f.label(l, w)), k.Bg, z)
	case l.choice < 0:
		k.At, ink = 0, p.Mut
	case f.hot(z):
		k.At |= under
	}
	best := ""
	if l.rec {
		best = strings.ToLower(f.words.T("recommended"))
		if wd(l.label)+wd(best)+4 > w {
			best = "✓"
		}
	}
	end := 0
	for i, s := range f.label(l, w) {
		if e := g.Text(x+1, y+i, s, ink, k); i == 0 {
			end = e
		}
	}
	if best != "" {
		c := p.Done
		if on && p.Flat {
			c = ink
		}
		g.Text(max(end+1, 0), y, best, c, look{Bg: k.Bg, Zn: z})
	}
	return z
}

func (f *flow) ends(l *lane) (sign string, ink color) {
	switch l.end.Tone {
	case "good":
		return "✓", f.p.Done
	case "warn":
		return "▲", f.p.You
	case "bad":
		return "✕", f.p.Bad
	}
	return "○", f.p.Mut
}

// step draws one box with its words in the middle. in and out are the places
// of the arrow in its frame, or -1.
func (f *flow) step(g *grid, x, y, w int, words []string, rows int, own, on, enters, leaves bool, bg color, z paint.Zone) {
	p := f.p
	line, ink, at, shape := p.Line2, p.Mut, paint.Attr(0), []rune("╭╮╰╯─│┬")
	if own {
		line, ink, at, shape = p.Run, p.Ink, bold, []rune("┏┓┗┛━┃┳")
	}
	if on && !own {
		line, ink = p.Mut, p.Ink
	}
	l := look{Bg: bg, Zn: z}
	for i := range w {
		g.Set(x+i, y, string(shape[4]), line, l)
		g.Set(x+i, y+rows+1, string(shape[4]), line, l)
	}
	for j := range rows {
		g.Fill(x+1, y+1+j, w-2, 1, bg, z)
		g.Set(x, y+1+j, string(shape[5]), line, l)
		g.Set(x+w-1, y+1+j, string(shape[5]), line, l)
	}
	g.Set(x, y, string(shape[0]), line, l)
	g.Set(x+w-1, y, string(shape[1]), line, l)
	g.Set(x, y+rows+1, string(shape[2]), line, l)
	g.Set(x+w-1, y+rows+1, string(shape[3]), line, l)
	if enters {
		g.Set(x+w/2, y, f.sign.down, ink, l)
	}
	if leaves {
		g.Set(x+w/2, y+rows+1, string(shape[6]), line, l)
	}
	l.At = at
	top := y + 1 + (rows-len(words))/2
	for i, s := range words {
		g.Text(x+(w-wd(s))/2, top+i, s, ink, l)
	}
}

// down draws a lane from top to bottom, beside the others.
func (f *flow) down(g *grid, x, y, w int, l *lane, slots []int, seen int, bg color) {
	p, top := f.p, y
	z := f.title(g, x, y, w, l, seen, bg)
	y += f.titles(w)
	i := 0
	for s, h := range slots {
		switch {
		case i < len(l.steps) && l.at[i] == s:
			own := f.own(l, i)
			if f.tight && f.shared[s] {
				ink := p.Mut
				if seen >= 0 && seen == l.choice {
					ink = p.Ink
				}
				for j, r := range fold(l.steps[i], w-4, 2) {
					at := x + (w-wd(r))/2
					if j == 0 && i > 0 {
						g.Text(at-2, y, f.sign.down, p.Mut, look{Bg: bg, Zn: z})
					}
					g.Text(at, y+j, r, ink, look{Bg: bg, Zn: z})
				}
				i++
				break
			}
			f.step(g, x, y, w, fold(l.steps[i], w-4, 2), h, own, seen >= 0 && seen == l.choice, i > 0, i < len(l.steps)-1 || l.end != nil, bg, z)
			i++
		case i > 0 && (i < len(l.steps) || l.end != nil): // the way passes by a step of another lane
			for j := range f.slot(s, h) {
				g.Set(x+w/2, y+j, "│", p.Line2, look{Bg: bg, Zn: z})
			}
		}
		y += f.slot(s, h)
	}
	if l.end != nil {
		sign, ink := f.ends(l)
		for i, s := range fold(l.end.Text, w-2, 2) {
			at := x + (w-wd(s)-2)/2
			if i == 0 {
				g.Text(at, y, sign, ink, look{Bg: bg, Zn: z})
			}
			g.Text(at+2, y+i, s, ink, look{Bg: bg, At: bold, Zn: z})
		}
		y += 2
	}
	if seen >= 0 && seen != l.choice {
		g.Fade(x, top, w, y-top, .55)
	}
}

type spotOf struct {
	x, y, w int
	words   string
}

// inRow places the steps of a lane from left to right, and says how many rows
// the lane takes with its title and its end.
func (f *flow) inRow(l *lane, w int) (at []spotOf, rows int) {
	x, y := 0, 1
	for i, s := range l.steps {
		s = cut(s, w-6)
		n := wd(s) + 4
		if i > 0 {
			if x+2+n > w {
				x, y = 2, y+3
			} else {
				x += 2
			}
		}
		at = append(at, spotOf{x, y, n, s})
		x += n
	}
	rows = y + 3
	if l.end != nil {
		rows++
	}
	return at, rows
}

// across draws a lane from left to right, under the others.
func (f *flow) across(g *grid, x, y, w int, l *lane, seen int, bg color) int {
	p := f.p
	z := f.title(g, x, y, w, l, seen, bg)
	at, rows := f.inRow(l, w)
	for i, s := range at {
		own := f.own(l, i)
		f.step(g, x+s.x, y+s.y, s.w, []string{s.words}, 1, own, seen >= 0 && seen == l.choice, false, false, bg, z)
		if i > 0 {
			g.Text(x+s.x-2, y+s.y+1, "─"+f.sign.right, p.Mut, look{Bg: bg, Zn: z})
		}
	}
	if l.end != nil {
		sign, ink := f.ends(l)
		g.Text(x+1, y+rows-1, sign, ink, look{Bg: bg, Zn: z})
		g.Text(x+3, y+rows-1, cut(l.end.Text, w-4), ink, look{Bg: bg, At: bold, Zn: z})
	}
	if seen >= 0 && seen != l.choice {
		g.Fade(x, y, w, rows, .55)
	}
	return rows
}

// facts is the small table of a card: what each choice costs, how long it
// takes, what can go wrong. A value stands under the lane of its choice when
// the lanes stand beside each other, and only what differs is bright.
func (u *ui) facts(a *model.Ask, w int) (piece, bool) {
	if len(a.Facts) == 0 || w < 24 {
		return piece{}, false
	}
	p := u.p
	type col struct {
		x, w   int
		choice int
	}
	var cols []col
	name, nameAt, head := 0, 1, true
	for _, s := range a.Facts {
		name = max(name, wd(s))
	}
	if a.Flows() {
		f := u.flowOf(a)
		if lw := f.beside(w); lw > 0 {
			x := 1 + (w-len(f.lanes)*lw-(len(f.lanes)-1)*laneAir)/2
			for i, l := range f.lanes {
				if l.choice >= 0 {
					cols = append(cols, col{x + i*(lw+laneAir), lw, l.choice})
				}
			}
			if len(cols) > 0 && cols[0].x-nameAt >= name+2 { // the names have the room left of the choices
				head, nameAt = false, max(nameAt, x+1)
				if cols[0].x-nameAt < name+2 {
					nameAt = cols[0].x - name - 2
				}
			} else {
				cols = nil
			}
		}
	}
	if cols == nil {
		n := 0
		for i := range a.Options {
			if len(a.Options[i].Facts) == len(a.Facts) {
				n++
			}
		}
		if n == 0 {
			return piece{}, false
		}
		name = min(name, w/3)
		cw := min((w-name-2)/n, 26)
		if cw < 6 {
			return piece{}, false
		}
		x := 1 + name + 2
		for i := range a.Options {
			if len(a.Options[i].Facts) == len(a.Facts) {
				cols = append(cols, col{x, cw - 1, i})
				x += cw
			}
		}
	}
	differs := make([]bool, len(a.Facts))
	for k := range a.Facts {
		for _, c := range cols[1:] {
			if o := a.Options[c.choice]; k < len(o.Facts) && a.Options[cols[0].choice].Facts[k] != o.Facts[k] {
				differs[k] = true
			}
		}
	}
	rows := len(a.Facts)
	if head {
		rows++
	}
	return piece{rows, func(g *grid, y int) {
		// Under the lanes a value is in the middle, as the words above it are.
		put := func(c col, y int, s string, ink color, at paint.Attr) {
			s = cut(s, c.w)
			x := c.x
			if !head {
				x += (c.w - wd(s)) / 2
			}
			g.Text(x, y, s, ink, look{At: at})
		}
		if head {
			for _, c := range cols {
				put(c, y, num(c.choice+1)+" "+a.Options[c.choice].Label, p.Mut, 0)
			}
			y++
		}
		for k, s := range a.Facts {
			g.Text(nameAt, y+k, cut(s, name), p.Mut, look{})
			for _, c := range cols {
				o := a.Options[c.choice]
				if k >= len(o.Facts) {
					continue
				}
				ink := p.Mut
				if differs[k] {
					ink = p.Ink
				}
				put(c, y+k, o.Facts[k], ink, 0)
			}
		}
	}}, true
}

// pictured reports a card that shows what each choice changes.
func pictured(a *model.Ask) bool { return a.Pic != nil || a.Flows() }

// drawn is the picture of a decision as rows of a column: its flows, or
// without them the picture of the card.
func (u *ui) drawn(a *model.Ask, w, room, seen int, bg color) (piece, bool) {
	if a.Flows() {
		f := u.flowOf(a)
		f.tight = f.rows(w) > room
		return piece{f.rows(w), func(g *grid, y int) { f.draw(g, 1, y, w, seen, bg) }}, true
	}
	if a.Pic == nil {
		return piece{}, false
	}
	sz := u.fit(a, w, room, false)
	return piece{sz.rows, func(g *grid, y int) { u.picture(g, a, seen, bg).draw(1, y, w, a, sz) }}, true
}
