package watch

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/Huy-Hieuu/quarterdeck/internal/card"
	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/paint"
)

// The picture of a decision: how it works now, and what each choice changes.
// Its data comes with the card. Without data there is no picture; nothing here
// makes one up. The words in it were cleaned when the card was read.

// picture draws one of them. A change from one choice to another is a motion:
// first the colours turn, then a light runs along the new way.
type picture struct {
	*ui
	g        *grid
	pic      *card.Pic
	bg       color
	from, to int     // the choices, -1 is how it is now
	turn     float64 // how far the colours are
	run      float64 // how far the light is
	all      float64 // both, for numbers
	way      [][2]int
}

func (u *ui) picture(g *grid, a *model.Ask, seen int, bg color) *picture {
	p := &picture{ui: u, g: g, pic: a.Pic, bg: bg, from: seen, to: seen, turn: 1, run: 1, all: 1}
	if u.on(picturing, a.ID) {
		p.from, p.all = u.seenBefore, u.part(picturing)
		p.turn, p.run = ease(min(1, p.all/.34)), max(0, (p.all-.34)/.66)
	}
	return p
}

func (p *picture) choice(i int) card.Choice {
	if i < 0 || i >= len(p.pic.Choices) {
		return card.Choice{}
	}
	return p.pic.Choices[i]
}

type part int

const (
	base part = iota
	focus
	added
	dropped
	none
)

func (p *picture) state(id string, i int, extra bool) part {
	c := p.choice(i)
	switch {
	case extra && slices.ContainsFunc(c.Add, func(a card.Added) bool { return a.ID == id }):
		return added
	case extra:
		return none
	case slices.Contains(c.Drop, id):
		return dropped
	case id == p.pic.Focus:
		return focus
	}
	return base
}

// inks are the colours of the line, the words and the small words. The part in
// question is the only one with colour until a choice is looked at.
func (p *picture) inks(s part) [3]color {
	t := p.p
	switch s {
	case focus:
		return [3]color{t.You, t.Ink, t.You}
	case added:
		return [3]color{t.Run, t.Ink, t.Run}
	case dropped:
		return [3]color{t.Line, t.Faint, t.Faint}
	case none:
		return [3]color{p.bg, p.bg, p.bg}
	}
	return [3]color{t.Line2, t.Mut, t.Faint}
}

// shade is one part on its way from one choice to the next.
type shade struct {
	was, is, kind    part
	line, ink, small color
	at               int // the choice its words are from
}

func (p *picture) shade(id string, extra bool) (s shade, ok bool) {
	s.was, s.is, s.at = p.state(id, p.from, extra), p.state(id, p.to, extra), p.to
	a, b := p.inks(s.was), p.inks(s.is)
	s.line, s.ink, s.small = paint.Mix(a[0], b[0], p.turn), paint.Mix(a[1], b[1], p.turn), paint.Mix(a[2], b[2], p.turn)
	s.kind = s.is
	if s.is == none {
		s.kind, s.at = s.was, p.from
	}
	gone := s.is == none && (s.was == none || p.p.Flat || p.turn >= 1)
	return s, !gone
}

func (s shade) attr() paint.Attr {
	switch s.is {
	case focus, added:
		return bold
	case dropped:
		return strike
	}
	return 0
}

// small are the small words of a box or the time of a point with choice i.
func (p *picture) small(id, plain string, i int) (string, bool) {
	c := p.choice(i)
	if s, ok := c.Set[id]; ok {
		return s, true
	}
	for _, a := range c.Add {
		if a.ID == id {
			return a.Sub, false
		}
	}
	return plain, false
}

func (p *picture) smallInk(s shade, changed bool) (color, paint.Attr) {
	if changed {
		return paint.Mix(s.small, p.p.Run, p.turn), bold
	}
	return s.small, 0
}

func (p *picture) set(x, y int, ch string, ink color) { p.g.Set(x, y, ch, ink, look{Bg: p.bg}) }

func (p *picture) text(x, y int, s string, ink color, at paint.Attr) int {
	return p.g.Text(x, y, s, ink, look{Bg: p.bg, At: at})
}

// light runs along the way that is new, once.
func (p *picture) light() {
	if p.run <= 0 || p.run >= 1 || len(p.way) == 0 {
		return
	}
	k := min(len(p.way)-1, int(p.run*float64(len(p.way))))
	for _, c := range p.way[max(0, k-1) : k+1] {
		ch, _ := p.g.At(c[0], c[1])
		if ch == "─" {
			ch = "━"
		}
		p.g.Ink(c[0], c[1], ch, p.p.Ink)
	}
}

// extras are the parts that some choice adds, each once.
func extras(pic *card.Pic) (out []card.Added) {
	for _, c := range pic.Choices {
		for _, a := range c.Add {
			if !slices.ContainsFunc(out, func(b card.Added) bool { return a.ID == b.ID }) {
				out = append(out, a)
			}
		}
	}
	return out
}

// columns gives every box its width, and the room between them; nil when the
// flow is too wide.
func (p *picture) columns(w int) (cols []int, gap int) {
	all := 0
	for _, n := range p.pic.Nodes {
		need := wd(n.Label) + 4
		for i := -1; i < len(p.pic.Choices); i++ {
			if s, _ := p.small(n.ID, n.Sub, i); s != "" {
				need = max(need, wd(s)+7)
			}
		}
		cols, all = append(cols, need), all+need
	}
	for gap = 6; gap >= 3; gap-- {
		if all+gap*(len(cols)-1) <= w {
			return cols, gap
		}
	}
	return nil, 0
}

// boxes draws a flow from left to right.
func (p *picture) boxes(x, y, w int) {
	cols, gap := p.columns(w)
	left, right := x, x+w
	at := make([]int, len(cols))
	for i, c := range cols {
		at[i] = x
		x += c + gap
	}
	more := extras(p.pic)
	any := slices.ContainsFunc(more, func(a card.Added) bool { return p.state(a.ID, p.to, true) == added })
	for i, n := range p.pic.Nodes {
		s, _ := p.shade(n.ID, false)
		bx, bw, line := at[i], cols[i], "─"
		if s.is == dropped {
			line = "╌"
		}
		for j := 1; j < bw-1; j++ {
			p.set(bx+j, y, line, s.line)
			p.set(bx+j, y+2, line, s.line)
		}
		p.set(bx, y, "╭", s.line)
		p.set(bx+bw-1, y, "╮", s.line)
		p.set(bx, y+2, "╰", s.line)
		p.set(bx+bw-1, y+2, "╯", s.line)
		p.set(bx, y+1, "│", s.line)
		p.set(bx+bw-1, y+1, "│", s.line)
		p.text(bx+2, y+1, n.Label, s.ink, s.attr())
		if words, changed := p.small(n.ID, n.Sub, s.at); words != "" {
			ink, attr := p.smallInk(s, changed)
			p.text(bx+2, y+2, " "+words+" ", ink, attr)
		}
	}
	for _, l := range p.pic.Links {
		a, b := p.pic.Nodes[l[0]].ID, p.pic.Nodes[l[1]].ID
		off := p.state(a, p.to, false) == dropped || p.state(b, p.to, false) == dropped
		was := p.state(a, p.from, false) == dropped || p.state(b, p.from, false) == dropped
		ink := paint.Mix(p.wire(was), p.wire(off), p.turn)
		end := at[l[1]] - 1
		for i := at[l[0]] + cols[l[0]]; i < end; i++ {
			p.set(i, y+1, "─", ink)
			if !off && !any {
				p.way = append(p.way, [2]int{i, y + 1})
			}
		}
		p.set(end, y+1, p.sign.right, ink)
	}
	// What a choice adds is one row under the flow. It leaves the right foot of
	// one box and enters the left foot of another.
	for _, e := range more {
		s, ok := p.shade(e.ID, true)
		if !ok {
			continue
		}
		ry, on := y+3, s.is != none
		walk := func(x int) {
			if on {
				p.way = append(p.way, [2]int{x, ry})
			}
		}
		words, _ := p.small(e.ID, "", s.at)
		if words != "" {
			words = " · " + words
		}
		from, to, end := -1, -1, right
		if e.From != "" {
			i := p.pic.Place(e.From)
			from = at[i] + cols[i] - 2
		}
		if e.To != "" {
			to = at[p.pic.Place(e.To)] + 1
			end = to - 1
		}
		lx := from + 4
		if from < 0 {
			lx = max(left+2, end-wd(e.Label+words)-1)
		}
		if lx+wd(e.Label+words) > end {
			words = ""
		}
		if from >= 0 {
			p.set(from, y+2, "┬", s.line)
			p.set(from, ry, "└", s.line)
			p.set(from+1, ry, "─", s.line)
			p.set(from+2, ry, p.sign.right, s.line)
			walk(from)
			walk(from + 1)
			walk(from + 2)
		} else {
			p.set(lx-2, ry, "●", s.line)
		}
		lx = p.text(lx, ry, cut(e.Label, max(3, end-lx)), s.ink, bold)
		if words != "" {
			lx = p.text(lx, ry, words, s.small, 0)
		}
		if to >= 0 {
			for i := lx + 1; i < to; i++ {
				p.set(i, ry, "─", s.line)
				walk(i)
			}
			p.set(to, ry, "┘", s.line)
			p.set(to, y+2, p.sign.up, s.line)
			walk(to)
		}
	}
	p.light()
}

func (p *picture) wire(off bool) color {
	if off {
		return p.p.Line
	}
	return p.p.Line2
}

// steps draws the same flow from top to bottom, one row for a step. What a
// choice adds takes a row of its own where it joins.
func (p *picture) steps(x, y, w int) {
	type row struct {
		n     int // the box, or
		extra *card.Added
	}
	var rows []row
	for i := range p.pic.Nodes {
		rows = append(rows, row{n: i})
	}
	for _, e := range extras(p.pic) {
		if _, ok := p.shade(e.ID, true); !ok {
			continue
		}
		at := len(rows)
		if e.To != "" {
			to := p.pic.Place(e.To)
			at = slices.IndexFunc(rows, func(r row) bool { return r.extra == nil && r.n == to })
		}
		rows = slices.Insert(rows, at, row{extra: &e})
	}
	for k, r := range rows {
		yy := y + k
		var id, label, small string
		var s shade
		changed, lx := false, x+2
		if r.extra == nil {
			n := p.pic.Nodes[r.n]
			id, label = n.ID, n.Label
			s, _ = p.shade(id, false)
			small, changed = p.small(id, n.Sub, s.at)
			sign, off := p.sign.down, s.is == dropped
			if r.n == 0 {
				sign = "●"
			} else if !off {
				p.way = append(p.way, [2]int{x, yy})
			}
			p.set(x, yy, sign, paint.Mix(p.wire(s.was == dropped), p.wire(off), p.turn))
		} else {
			id, label, lx = r.extra.ID, r.extra.Label, x+3
			s, _ = p.shade(id, true)
			small, _ = p.small(id, "", s.at)
			sign := "└"
			if r.extra.From == "" {
				sign = "●"
			} else if r.extra.To != "" {
				sign = "├"
			}
			p.set(x, yy, sign, s.line)
			p.set(x+1, yy, p.sign.right, s.line)
			if s.is != none {
				p.way = append(p.way, [2]int{x, yy}, [2]int{x + 1, yy})
			}
		}
		end := p.text(lx, yy, cut(label, x+w-lx), s.ink, s.attr())
		if small != "" && end+6 <= x+w {
			ink, attr := p.smallInk(s, changed)
			p.text(end, yy, cut(" · "+small, x+w-end), ink, attr)
		}
	}
	p.light()
}

// point is one of a time line. after is set for one that a choice adds.
type point struct {
	card.Node
	extra bool
}

func points(pic *card.Pic) (out []point) {
	for _, n := range pic.Nodes {
		out = append(out, point{Node: n})
	}
	for _, e := range extras(pic) {
		at := 0
		if e.After != "" {
			at = slices.IndexFunc(out, func(p point) bool { return p.ID == e.After }) + 1
		}
		out = slices.Insert(out, at, point{e.Node, true})
	}
	return out
}

// axis gives every point its place on one line; nil when they do not fit.
func (p *picture) axis(w int) (at []int) {
	list := points(p.pic)
	need := make([]int, len(list))
	for k, n := range list {
		need[k] = wd(n.Label)
		for i := -1; i < len(p.pic.Choices); i++ {
			s, _ := p.small(n.ID, n.Sub, i)
			need[k] = max(need[k], wd(s))
		}
	}
	last := len(list) - 1
	step := (w - need[last]) / last
	if step < slices.Max(need[:last])+2 {
		return nil
	}
	for k := range list {
		at = append(at, k*step)
	}
	return at
}

func (p *picture) mark(s shade) (sign string, ink, words color) {
	sign, ink, words = "○", s.line, s.small
	switch s.kind {
	case focus:
		sign = "◆"
	case added:
		sign = "●"
	}
	if s.was == base && s.is == base {
		ink, words = p.p.Mut, p.p.Mut
	}
	return sign, ink, words
}

// timeline draws the points beside each other.
func (p *picture) timeline(x, y, w int) {
	at := p.axis(w)
	for i := x; i <= x+at[len(at)-1]; i++ {
		p.set(i, y, "─", p.p.Line2)
		p.way = append(p.way, [2]int{i, y})
	}
	for k, n := range points(p.pic) {
		s, ok := p.shade(n.ID, n.extra)
		if !ok {
			continue
		}
		sign, ink, small := p.mark(s)
		p.set(x+at[k], y, sign, ink)
		words, changed := p.small(n.ID, n.Sub, s.at)
		var attr paint.Attr
		if changed {
			small, attr = p.smallInk(s, true)
		}
		p.text(x+at[k], y+1, words, small, attr)
		p.text(x+at[k], y+2, n.Label, s.ink, s.attr())
	}
	p.way = slices.DeleteFunc(p.way, func(c [2]int) bool { ch, _ := p.g.At(c[0], c[1]); return ch != "─" })
	p.light()
}

// list draws the points under each other.
func (p *picture) list(x, y, w int) {
	all, ww := points(p.pic), 0
	for _, n := range all {
		for i := -1; i < len(p.pic.Choices); i++ {
			s, _ := p.small(n.ID, n.Sub, i)
			ww = max(ww, wd(s))
		}
	}
	ww = min(ww, w/2)
	for _, n := range all {
		s, ok := p.shade(n.ID, n.extra)
		if !ok {
			continue
		}
		sign, ink, small := p.mark(s)
		words, changed := p.small(n.ID, n.Sub, s.at)
		var attr paint.Attr
		if changed {
			small, attr = p.smallInk(s, true)
		}
		words = cut(words, ww)
		p.text(x+ww-wd(words), y, words, small, attr)
		p.set(x+ww+2, y, sign, ink)
		p.text(x+ww+4, y, cut(n.Label, w-ww-4), s.ink, s.attr())
		y++
	}
}

func (p *picture) value(b card.Bar, i int) float64 {
	if v, ok := p.choice(i).To[b.ID]; ok {
		return v
	}
	return b.Value
}

// bars draws numbers and how a choice changes them.
func (p *picture) bars(x, y, w int) {
	lw := 0
	for _, b := range p.pic.Rows {
		lw = max(lw, min(10, wd(b.Label)))
	}
	bw := max(8, min(28, w-lw-22))
	for k, b := range p.pic.Rows {
		from, to := p.value(b, p.from), p.value(b, p.to)
		v := from + (to-from)*ease(p.all)
		changed, asked := to != b.Value, b.ID == p.pic.Focus
		ink, small, attr := p.p.Mut, p.p.Mut, paint.Attr(0)
		if asked {
			ink, small, attr = p.p.Ink, p.p.You, bold
		}
		p.text(x, y+k, cut(b.Label, lw), ink, attr)
		one := p.p.Mut
		if changed || asked {
			one = 0
		}
		if changed {
			small, attr = p.p.Run, bold
		}
		p.meter(p.g, x+lw+1, y+k, bw, v, one, 0)
		end := p.g.Right(x+lw+1+bw+6, y+k, number(math.Round(v))+p.pic.Unit, small, look{Bg: p.bg, At: attr})
		if was := p.words.T("before", "v", number(b.Value)+p.pic.Unit); changed && end+2+wd(was) <= x+w {
			p.text(end+2, y+k, was, paint.Mix(p.bg, p.p.Faint, p.turn), 0)
		}
	}
}

func number(v float64) string {
	if v == math.Trunc(v) {
		return num(int(v))
	}
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", v), "0"), ".")
}

// size is one way to show a picture: big has boxes or an axis, tall goes from
// top to bottom, short is one line.
type size struct {
	form   string // big, tall, short, "" is none
	rows   int
	inside bool // the words of a choice stand behind the tabs
}

func (s size) rank() int { return map[string]int{"big": 2, "tall": 1}[s.form] }

func (p *picture) rows(w int, form string) int {
	switch {
	case p.pic.Kind == "bars":
		return len(p.pic.Rows)
	case p.pic.Kind == "time" && form == "big":
		if p.axis(w) == nil {
			return 0
		}
		return 3
	case p.pic.Kind == "time":
		return len(points(p.pic))
	}
	more := min(1, len(extras(p.pic)))
	if form != "big" {
		return len(p.pic.Nodes) + more
	}
	if cols, _ := p.columns(w); cols == nil || w < 50 {
		return 0
	}
	return 3 + more
}

func tabLabel(a *model.Ask, i int) string { return num(i+1) + " " + cell.Clean(a.Options[i].Label) }

func tabsWidth(a *model.Ask, now string) int {
	n := wd(now) + 2
	for i := range a.Options {
		n += wd(tabLabel(a, i)) + 3
	}
	return n
}

// fit picks the largest size that has room.
func (u *ui) fit(a *model.Ask, w, room int, short bool) size {
	if a.Pic == nil {
		return size{}
	}
	if short || room < 3 {
		return size{form: "short", rows: 1}
	}
	says := 0
	for _, c := range a.Pic.Choices {
		says = max(says, wd(c.Say))
	}
	inside, more := tabsWidth(a, u.words.T("asIs"))+says+4 <= w, 2
	if inside {
		more = 1
	}
	p := &picture{ui: u, pic: a.Pic}
	for _, form := range []string{"big", "tall"} {
		if n := p.rows(w, form); n > 0 && n+more <= room {
			return size{form, n + more, inside}
		}
	}
	return size{form: "short", rows: 1}
}

func (p *picture) focusWords() string {
	for _, b := range p.pic.Rows {
		if b.ID == p.pic.Focus {
			return b.Label
		}
	}
	return p.pic.Nodes[p.pic.Place(p.pic.Focus)].Label
}

// tabs name what is shown: how it is now, or one of the choices.
func (p *picture) tabs(x, y, w int, a *model.Ask) int {
	now := p.words.T("asIs")
	full := tabsWidth(a, now) <= w
	for i := -1; i < len(a.Options); i++ {
		s := now
		switch {
		case i < 0:
		case full || i == p.to:
			s = cut(tabLabel(a, i), max(4, w-wd(now)-4-len(a.Options)*3))
		default:
			s = num(i + 1)
		}
		z := p.zone("pv:"+num(i), func() { p.look(i) })
		l, ink := look{Bg: p.bg, Zn: z}, p.p.Mut
		if i == p.to {
			l.Bg, l.At, ink = p.p.Sel, bold, p.p.Ink
		} else if p.hot(z) {
			ink = p.p.Ink
		}
		x = p.g.Text(x, y, " "+s+" ", ink, l)
		if full {
			x++
		}
	}
	return x
}

// draw shows the picture in one of its sizes.
func (p *picture) draw(x, y, w int, a *model.Ask, sz size) {
	say := p.choice(p.to).Say
	t := p.p
	if sz.form == "short" {
		z := p.zone("pic", func() { p.show("pic") })
		l := look{Bg: p.bg, Zn: z}
		p.g.Fill(x, y, w, 1, p.bg, z)
		p.g.Set(x, y, "◆", t.You, l)
		l.At = bold
		end := p.g.Text(x+2, y, cut(p.focusWords(), w-14), t.Ink, l)
		l.At = 0
		if say != "" {
			p.g.Set(end+1, y, p.sign.right, t.Run, l)
			p.g.Text(end+3, y, cut(say, x+w-end-3), paint.Mix(p.bg, t.Run, p.turn), l)
			return
		}
		ink, words := t.Faint, "v "+p.words.T("pic")
		if p.hot(z) {
			ink = t.Ink
		}
		if p.narrow {
			words = p.words.T("seePic") + " ›"
		}
		p.g.Right(x+w, y, words, ink, l)
		return
	}
	end := p.tabs(x, y, w, a)
	switch {
	case !sz.inside && say != "":
		p.set(x, y+sz.rows-1, p.sign.arrow, t.Run)
		p.text(x+2, y+sz.rows-1, cut(say, w-2), paint.Mix(p.bg, t.Ink, p.turn), 0)
	case say != "":
		p.set(end+2, y, p.sign.arrow, t.Run)
		p.text(end+4, y, cut(say, x+w-end-4), paint.Mix(p.bg, t.Ink, p.turn), 0)
	case !p.narrow && p.to < 0:
		hint := p.words.T("tryIt")
		if end+wd(hint)+6 <= x+w {
			p.text(x+w-wd(hint)-4, y, "Tab", t.Key, bold)
			p.text(x+w-wd(hint), y, hint, t.Faint, 0)
		}
	}
	y++
	switch {
	case p.pic.Kind == "bars":
		p.bars(x, y, w)
	case p.pic.Kind == "time" && sz.form == "big":
		p.timeline(x, y, w)
	case p.pic.Kind == "time":
		p.list(x, y, w)
	case sz.form == "big":
		p.boxes(x, y, w)
	default:
		p.steps(x, y, w)
	}
}
