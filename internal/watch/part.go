package watch

import (
	"cmp"
	"math"
	"strconv"
	"strings"

	"github.com/Huy-Hieuu/quarterdeck/internal/card"
	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/paint"
)

type (
	look  = paint.Look
	grid  = paint.Grid
	color = paint.Color
)

const (
	bold   = paint.Bold
	under  = paint.Under
	strike = paint.Strike
)

var (
	wd  = cell.Width
	cut = cell.Cut
	num = strconv.Itoa
)

// fold wraps a text into at most n lines; 0 takes as many as it needs.
func fold(s string, w, n int) []string {
	out := cell.Wrap(s, w)
	if n > 0 && len(out) > n {
		out = out[:n]
		out[n-1] = cut(strings.TrimRight(out[n-1], " .,;:")+"…", w)
		if !strings.HasSuffix(out[n-1], "…") {
			out[n-1] += "…"
		}
	}
	return out
}

// signs are the characters that a font may draw too wide. The start of the
// view measures them, and the ones that are take a plain one instead.
type signs struct{ full, saved, right, left, up, down, arrow, dots string }

func fine() signs { return signs{"■", "□", "▸", "◂", "▴", "▾", "→", "⠿"} }

func (s *signs) each() []*string {
	return []*string{&s.full, &s.saved, &s.right, &s.left, &s.up, &s.down, &s.arrow, &s.dots}
}

var plainer = []string{"█", "#", ">", "<", "^", "v", ">", ""}

// box is a thin panel with a round border. Its name and its one number sit in
// the border.
type box struct {
	bg, line             color
	mark                 string
	markInk              color
	key, title           string
	lead                 string // stands before the title, stronger
	leadInk              color
	who                  string // stands before right when there is room
	titleZone, rightZone paint.Zone
	right, short         string // short is for when right has no room
	rightInk             color
	rightAt              paint.Attr
}

func (u *ui) box(g *grid, x, y, w, h int, b box) {
	p := u.p
	if w < 4 || h < 2 {
		return
	}
	g.Fill(x, y, w, h, p.Bg, 0)
	if b.bg != 0 {
		g.Fill(x+1, y+1, w-2, h-2, b.bg, 0)
	}
	l := look{Bg: p.Bg}
	for i := 1; i < w-1; i++ {
		g.Set(x+i, y, "─", b.line, l)
		g.Set(x+i, y+h-1, "─", b.line, l)
	}
	for j := 1; j < h-1; j++ {
		g.Set(x, y+j, "│", b.line, l)
		g.Set(x+w-1, y+j, "│", b.line, l)
	}
	g.Set(x, y, "╭", b.line, l)
	g.Set(x+w-1, y, "╮", b.line, l)
	g.Set(x, y+h-1, "╰", b.line, l)
	g.Set(x+w-1, y+h-1, "╯", b.line, l)
	tx, right := x+2, b.right
	if b.lead+b.title != "" {
		tl := look{Bg: p.Bg, At: bold, Zn: b.titleZone}
		tx = g.Text(tx, y, " ", b.line, tl)
		if b.mark != "" {
			tx = g.Text(tx, y, b.mark+" ", b.markInk, look{Bg: p.Bg, Zn: b.titleZone})
		}
		if b.key != "" && !u.narrow {
			tx = g.Text(tx, y, b.key+" ", p.Key, tl)
		}
		// The name is never cut to make room for the number: that gets shorter, then goes.
		room := x + w - 3 - tx
		need := wd(b.title)
		if b.lead != "" {
			need += wd(b.lead) + 3
		}
		for _, right = range []string{strings.TrimSuffix(b.who+b.right, " · "), b.right, b.short, ""} {
			if right == "" || need+wd(right)+5 <= room {
				break
			}
		}
		more := 0
		if right != "" {
			more = wd(right) + 5
		}
		if b.titleZone != 0 && u.hot(b.titleZone) {
			tl.At |= under
		}
		end := tx + room - more
		if b.lead != "" {
			tx = g.Text(tx, y, cut(b.lead, end-tx), b.leadInk, tl)
			if b.title != "" {
				tx = g.Text(tx, y, " · ", p.Mut, look{Bg: p.Bg})
				tx = g.Text(tx, y, cut(b.title, end-tx), p.Ink, look{Bg: p.Bg})
			}
		} else {
			tx = g.Text(tx, y, cut(b.title, end-tx), p.Ink, tl)
		}
		tx = g.Text(tx, y, " ", b.line, look{Bg: p.Bg, Zn: b.titleZone})
	}
	if right != "" && wd(right)+6 < w-(tx-x) {
		ink := b.rightInk
		if ink == 0 {
			ink = p.Mut
		}
		g.Right(x+w-2, y, " "+right+" ", ink, look{Bg: p.Bg, At: b.rightAt, Zn: b.rightZone})
	}
}

// meter shows an amount in small squares. Every square takes its colour from
// how much is left, so a refill walks from red to green. ink, when it is set,
// is the one colour instead.
func (u *ui) meter(g *grid, x, y, w int, percent float64, ink, track color) {
	p := u.p
	v := max(0, min(100, percent)) / 100
	if track == 0 { // the empty part is a ground, not a line
		track = paint.Mix(p.Line2, p.Bg, .5)
	}
	fill := v * float64(w)
	n := max(1, math.Ceil(fill))
	for i := range w {
		part := max(0, min(1, fill-float64(i)))
		c := ink
		if c == 0 {
			c = p.Amount(v * (.78 + .22*float64(i+1)/n))
		}
		sign := u.sign.full
		if p.Flat && part < .5 {
			sign = "·"
		}
		switch {
		case part <= 0:
			c = track
		case part < 1:
			c = paint.Mix(track, c, part)
		}
		g.Set(x+i, y, sign, c, look{})
	}
}

// rest is a thin line for the time that is left, half a cell a step.
func (u *ui) rest(g *grid, x, y, w int, part float64) {
	half := int(math.Round(max(0, min(1, part)) * float64(w) * 2))
	for i := range w {
		ch, ink := "─", u.p.Line2
		switch {
		case half >= (i+1)*2:
			ch, ink = "━", u.p.You
		case half == i*2+1:
			ch, ink = "╸", u.p.You
		}
		g.Set(x+i, y, ch, ink, look{})
	}
}

// graph draws values from 0 to 1 in dots, two readings in one cell.
func (u *ui) graph(g *grid, x, y, w, h int, data []float64, ink func(v float64) color) {
	if u.sign.dots == "" {
		return // no font for it, and the numbers stand beside it
	}
	pts := make([]float64, w*2)
	copy(pts[max(0, len(pts)-len(data)):], data[max(0, len(data)-len(pts)):])
	left, right := [4]rune{0x40, 0x04, 0x02, 0x01}, [4]rune{0x80, 0x20, 0x10, 0x08}
	for i := range w {
		a, b := pts[i*2], pts[i*2+1]
		na, nb := int(math.Round(a*float64(h*4))), int(math.Round(b*float64(h*4)))
		for r := range h {
			var code rune
			for k := range 4 {
				if na > r*4+k {
					code |= left[k]
				}
				if nb > r*4+k {
					code |= right[k]
				}
			}
			c := ink(max(a, b))
			switch {
			case code == 0 && r > 0:
				continue
			case code == 0:
				code, c = 0xc0, u.p.Line2
			}
			g.Set(x+i, y+h-1-r, string(0x2800+code), c, look{})
		}
	}
}

// tint mixes a colour into a ground, but only as far as ink is still read on it.
func tint(bg, with color, t float64, ink color) color {
	for ; t > 0; t -= .04 {
		if c := paint.Mix(bg, with, t); paint.Contrast(ink, c) >= 4.5 {
			return c
		}
	}
	return bg
}

func (u *ui) keycap(g *grid, x, y int, key string, bg color, z paint.Zone) {
	s := " " + key + " "
	if u.p.Flat {
		s = "[" + key + "]"
	}
	g.Text(x, y, s, u.p.Ink, look{Bg: bg, At: bold, Zn: z})
}

// optionRows are the words under an option.
func (u *ui) optionRows(o *model.Option, w, most int) (out []optionRow) {
	if most == 0 {
		return nil
	}
	first := cmp.Or(o.Does, o.Detail)
	if o.Does == "" && o.Rec && o.Why != "" {
		first = o.Why
	}
	if first != "" {
		for _, s := range fold(cell.Clean(first), w-8, 0) {
			out = append(out, optionRow{text: s})
		}
	}
	t := u.words.T
	parts := [3][2]string{{t("optGain"), o.Gain}, {t("optLose"), o.Lose}, {t("optUndo"), o.Undo}}
	at := 0
	for _, x := range parts {
		at = max(at, wd(x[0])+2)
	}
	for _, x := range parts {
		if x[1] == "" {
			continue
		}
		for i, s := range fold(cell.Clean(x[1]), w-8-at, 0) {
			r := optionRow{text: s, at: at}
			if i == 0 {
				r.name = x[0]
			}
			out = append(out, r)
		}
	}
	return out
}

// optionRow is a row under a choice: words, or a name and the words beside it.
type optionRow struct {
	name, text string
	at         int
}

// optionLabel is the label in full, beside the word that recommends it.
func (u *ui) optionLabel(o *model.Option, w int) []string {
	if o.Rec {
		w -= wd(u.words.T("recommended")) + 2
	}
	return fold(cell.Clean(o.Label), w-8, 0)
}

// options draws the choices, one under the other. pad gives each half a cell
// of air above and below, for a finger. most is how many rows of words an
// option may have; 0 leaves only the labels.
func (u *ui) options(g *grid, x, y, w int, list []model.Option, pad bool, most, press, seen int, base color) int {
	p, yy := u.p, y
	for i := range list {
		o := &list[i]
		z := u.zone("opt:"+num(i), func() { u.choose(i) })
		pressed, looked := press == i, press != i && seen == i
		bg, ink, mut := p.Raise, p.Ink, p.Mut
		switch {
		case pressed:
			bg, ink, mut = p.Ink, p.Bg, paint.Mix(p.Bg, p.Ink, .3)
			if p.Flat {
				bg, ink, mut = paint.Invert, p.Ink, p.Ink
			}
		case looked:
			bg = p.Sel
		case u.hot(z):
			bg = p.Clip
		}
		if pressed || looked || p.Light {
			if looked {
				mut = p.Mut
			}
		}
		l := look{Bg: bg, Zn: z}
		rows, label := u.optionRows(o, w, most), u.optionLabel(o, w)
		h := len(label) + len(rows)
		air := func(ch string) {
			for j := range w {
				if p.Flat {
					ch = " "
				}
				g.Set(x+j, yy, ch, bg, look{Bg: base, Zn: z})
			}
			yy++
		}
		if pad {
			air("▄")
		}
		g.Fill(x, yy, w, h, bg, z)
		capBg := paint.Mix(bg, p.Ink, .16)
		switch {
		case p.Flat:
			capBg = bg
		case pressed:
			capBg = p.Bg
		case o.Rec:
			capBg = tint(bg, p.Done, .34, p.Ink)
		}
		u.keycap(g, x+1, yy, num(i+1), capBg, z)
		best := ""
		if o.Rec {
			best = strings.ToLower(u.words.T("recommended"))
			ink := p.Done
			if pressed {
				ink = p.Bg
			}
			g.Right(x+w-2, yy, best, ink, l)
		}
		l.At = bold
		for j, s := range label {
			g.Text(x+6, yy+j, s, ink, l)
		}
		l.At = 0
		for j, s := range rows {
			words := mut
			if o.Effect != (card.Effect{}) { // they are read, not glanced at
				words = ink
			}
			g.Text(x+6, yy+len(label)+j, s.name, mut, l)
			g.Text(x+6+s.at, yy+len(label)+j, s.text, words, l)
		}
		if looked || o.Rec && !pressed {
			c := p.Done
			if looked {
				c = p.Run
			}
			for j := range h {
				g.Set(x, yy+j, "▎", c, l)
			}
		}
		yy += h
		switch {
		case pad:
			air("▀")
		case i < len(list)-1 && most > 0:
			yy++
		}
	}
	return yy - y
}

func (u *ui) optionsHeight(w int, list []model.Option, pad bool, most int) (h int) {
	for i := range list {
		h += len(u.optionLabel(&list[i], w)) + len(u.optionRows(&list[i], w, most))
		switch {
		case pad:
			h += 2
		case i < len(list)-1 && most > 0:
			h++
		}
	}
	return h
}

// optionChips draws the choices in one row, for a short screen. All of them
// stay: the labels get shorter together, and in the end only numbers are left.
func (u *ui) optionChips(g *grid, x, y, w int, list []model.Option, seen int, own bool) {
	last := ""
	if own { // the way to answer in own words stands with them
		last = " /c " + u.words.T("finalName") + " "
		w -= wd(last) + 1
	}
	label := func(i, n int) string {
		s := " " + num(i+1) + " "
		if n > 0 {
			s += cut(cell.Clean(list[i].Label), n) + " "
		}
		return s
	}
	n := 12 // the names in full where the row has the cells for them
	for i := range list {
		n = max(n, min(wd(cell.Clean(list[i].Label)), 48))
	}
	for ; n > 0; n-- {
		all := -1
		for i := range list {
			all += wd(label(i, n)) + 1
		}
		if all <= w {
			break
		}
		if n <= 4 {
			n = 0
			break
		}
	}
	p := u.p
	for i := range list {
		z := u.zone("opt:"+num(i), func() { u.choose(i) })
		l := look{Bg: p.Raise, Zn: z}
		if list[i].Rec {
			l.Bg, l.At = paint.Mix(p.Raise, p.Done, .22), bold
			if p.Flat {
				l.Bg = p.Raise
			}
		}
		if u.hot(z) {
			l.Bg = p.Clip
		}
		if seen == i {
			l.Bg = p.Sel
		}
		x = g.Text(x, y, label(i, n), p.Ink, l) + 1
	}
	if own {
		z := u.zone("take", func() { u.openFinal("", "") })
		l := look{Bg: p.Raise, Zn: z}
		if u.hot(z) {
			l.Bg = p.Clip
		}
		g.Text(x, y, last, p.You, l)
	}
}

// input is a one-line text field.
type input struct {
	zone      string
	start     func()
	hint, key string
	enter     string // what Enter does with the text
	on        bool   // the person types in it
	bg, base  color
	pad       bool
}

func (u *ui) input(g *grid, x, y, w int, in input) int {
	p, yy := u.p, y
	z := u.zone(in.zone, in.start)
	bg := in.bg
	if in.on || u.hot(z) {
		bg = p.Raise
	}
	air := func(ch string) {
		if p.Flat {
			ch = " "
		}
		for i := range w {
			g.Set(x+i, yy, ch, bg, look{Bg: in.base, Zn: z})
		}
		yy++
	}
	if in.pad {
		air("▄")
	}
	g.Fill(x, yy, w, 1, bg, z)
	edge := p.Line2
	if in.on {
		edge = p.Run
	}
	l := look{Bg: bg, Zn: z}
	g.Set(x, yy, "▎", edge, l)
	if in.on {
		tx := x + 2
		enter := in.enter
		if u.field.String() == "" {
			enter = "esc"
		}
		room := x + w - tx - wd(enter) - 2
		if room < 8 {
			enter, room = "", x+w-tx-1
		}
		text, at := u.field.show(max(room, 1))
		g.Text(tx, yy, text, p.Ink, l)
		g.Row, g.Col = yy, tx+at
		g.Right(x+w-1, yy, enter, p.Faint, l)
	} else {
		more := 0
		if !u.narrow {
			g.Right(x+w-1, yy, in.key, p.Faint, l)
			more = 2
		}
		g.Text(x+2, yy, cut(in.hint, w-3-more), p.Mut, l)
	}
	yy++
	if in.pad {
		air("▀")
	}
	return yy - y
}

// signOf is the mark and the colour of a state.
func (u *ui) signOf(state string) (string, color) {
	p := u.p
	switch state {
	case model.Run:
		return "●", p.Run
	case model.You:
		return "◆", p.You
	case model.Bad:
		return "✕", p.Bad
	case model.Done:
		return "✓", p.Done
	case "lost":
		return "◌", p.Faint
	}
	return "○", p.Faint
}

func (u *ui) agentWord(state string) string {
	key := "waiting"
	switch state {
	case model.Run:
		key = "working"
	case model.You:
		key = "forYou"
	case model.Bad:
		key = "stuck"
	case model.Done:
		key = "done"
	case model.Idle:
		key = "resting"
	}
	return u.words.T(key)
}

func (u *ui) breathInk(bg color) color {
	if u.p.Flat {
		return u.p.Run // no shades to breathe with
	}
	u.breathing = true
	return paint.Mix(bg, u.p.Run, u.breath())
}

// lane shows the last hours of an agent as stretches of colour.
func (u *ui) lane(g *grid, x, y, w int, a *model.Agent, bg color) {
	p := u.p
	for i := range w {
		g.Set(x+i, y, "─", p.Line, look{Bg: bg})
	}
	from, now := u.snap.From, u.now().Unix()
	if now <= from {
		return
	}
	col := func(t int64) int { return int(math.Round(float64(t-from) / float64(now-from) * float64(w))) }
	for _, s := range a.Segs {
		a, b := max(col(s.From), 0), min(col(s.To), w)
		if b <= a {
			b = a + 1
		}
		if s.State == model.Wait || s.State == model.Idle {
			for i := a; i < b; i++ {
				g.Set(x+i, y, "╌", p.Line2, look{Bg: bg})
			}
			continue
		}
		live := s.State == model.Run && b >= w
		ground, ink, ch := p.Clip, p.Mut, " "
		switch {
		case p.Flat:
			ground, ch = bg, "━"
			_, ink = u.signOf(s.State)
		case s.State == model.You:
			ground, ink = p.YouBg, p.You
		case s.State == model.Bad:
			ground, ink, ch = paint.Mix(p.Panel, p.Bad, .22), p.Bad, "╱"
		case live:
			ground, ink = paint.Mix(p.Panel, p.Run, .28), p.Ink
		}
		for i := a; i < b; i++ {
			c := p.BadLn
			if p.Flat {
				c = ink
			}
			g.Set(x+i, y, ch, c, look{Bg: ground})
		}
		if name := cell.Clean(s.Name); name != "" && wd(name)+2 <= b-a {
			g.Text(x+a, y, " "+name+" ", ink, look{Bg: ground})
		}
		if live && !p.Flat {
			g.Set(x+b-1, y, "▐", paint.Mix(ground, p.Run, u.breath()), look{Bg: ground})
		}
	}
}
