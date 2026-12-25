package watch

import (
	"math"
	"slices"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/paint"
)

// The ring is the menu of the one column: a round button in reach of a thumb.
// Hold it, slide to an item and let go, or tap it and then tap an item. It
// only moves between screens. It never answers a decision.
type ring struct {
	open    bool
	held    bool // a finger is down
	fresh   bool // and it is the one that opened the ring
	away    bool // it was over an item since then
	wheeled bool // the terminal sends the wheel for a finger that slides
	lit     int  // the item under the finger, or -1
	at      time.Time
	px, py  int // where the finger came down
	y       int // where it is
	w, h    int // of the screen it was drawn on
}

const (
	ringTap   = 350 * time.Millisecond // a press that ends sooner is a tap
	ringDead  = 4.5                    // no item is this near to the middle
	ringBand  = 3                      // rows of the button
	ringSlack = 4                      // a tap just outside of the ring still counts
	ringBelow = 9                      // degrees the ring reaches below the middle
)

// ringEnds are where the items end, in degrees from the left over the top. The
// ones at the sides get less of the circle, because they are wide already.
var ringEnds = [6]float64{20, 52, 90, 128, 160, 180 + ringBelow}

// dial is where the ring stands. It counts in steps as wide as a column and
// half as high as a row, which is about a square.
type dial struct{ x, y, in, out float64 }

func dialOf(w, h int) dial {
	x := float64(w/2) + .5
	return dial{x: x, y: float64(2*(h-2) + 1), in: 7, out: min(float64(w)-x-.5, 22)}
}

// polar is the distance of a point from the middle and its angle: 0 is left,
// 90 is up, 180 is right.
func (d dial) polar(x, y float64) (r, a float64) {
	dx, dy := x-d.x, d.y-y
	if a = math.Atan2(dy, -dx) * 180 / math.Pi; a < -90 {
		a += 360
	}
	return math.Hypot(dx, dy), a
}

// slot is the item of an angle.
func slot(a float64) int {
	for i, end := range ringEnds[:5] {
		if a < end {
			return i
		}
	}
	return 5
}

// under is the item in the direction of a cell, or -1. A finger that came down
// on the button may slide as far as it likes; a tap has to be near the ring.
func (d dial) under(x, y int, far bool) int {
	r, a := d.polar(float64(x)+.5, float64(2*y+1))
	if r <= ringDead || !far && r > d.out+ringSlack || a < -35 || a > 215 {
		return -1
	}
	return slot(a)
}

// wedge is the item whose part of the drawn ring holds a point, or -1.
func (d dial) wedge(x, y float64) int {
	r, a := d.polar(x, y)
	if r < d.in || r > d.out || a < -ringBelow || a > 180+ringBelow {
		return -1
	}
	i := slot(a)
	if i > 0 && r*math.Sin((a-ringEnds[i-1])*math.Pi/180) < .5 || i < 5 && r*math.Sin((ringEnds[i]-a)*math.Pi/180) < .5 {
		return -1 // the gap between two items
	}
	return i
}

type ringItem struct {
	sign, word, name string
	off              bool // it can do nothing now
	do               func()
}

// ringItems are always the same six, in the same places.
func (u *ui) ringItems() [6]ringItem {
	t := u.words.T
	page := func(view string) func() { return func() { u.show(view) } }
	return [6]ringItem{
		{"←", capital(t("goBack")), capital(t("goBack")), !u.canGoBack(), u.stepBack},
		{"●", t("ringTasks"), t("tasksTitle"), u.view == "tasks", page("tasks")},
		{"≡", t("ringRead"), t("ringReadLong"), u.view == "closely" || u.current() == nil, page("closely")},
		{u.sign.full, t("quotaName"), t("quotaName"), u.view == "quota", page("quota")},
		{"↻", capital(t("reload")), capital(t("reload")), u.reloading, u.reload},
		{"→", t("ringNext"), t("ringNextLong"), len(u.open()) < 2, u.nextCard},
	}
}

// ringRoom reports whether the button has a place: one column, no keyboard of
// the phone over it, and no date that would be lost.
func (u *ui) ringRoom(w, h int) bool {
	if w != u.tallW {
		u.tallW, u.tallH = w, 0
	}
	u.tallH = max(u.tallH, h)
	keyboard := u.typing != "" && h < u.tallH-5
	return u.narrow && !u.short && !keyboard && w >= 26 && (u.typing != "date" || u.field.String() == "")
}

// ringEvent handles a finger while the ring is open, or when it comes down on
// the button. It reports whether it was for the ring.
func (u *ui) ringEvent(name string, x, y int) bool {
	r := &u.ring
	if !r.open {
		// It goes by the place: after a quick gesture the screen that shows the
		// button again may not be painted yet.
		w, h := u.shown.W, u.shown.H
		if name != "press" || !u.ringOn || u.help || y < h-ringBand || max(x-w/2, w/2-x) > 6 {
			return false
		}
		*r = ring{open: true, held: true, fresh: true, lit: -1, at: u.now(), px: x, py: y, y: y}
		u.hover, u.pressed = "", ""
		return true
	}
	d := dialOf(u.shown.W, u.shown.H)
	over := func() int {
		if r.fresh && !r.away && math.Hypot(float64(x-r.px), float64(2*(y-r.py))) < 3 {
			return -1 // a finger that only taps is never quite still
		}
		return d.under(x, y, r.fresh)
	}
	switch name {
	case "press":
		*r = ring{open: true, held: true, at: u.now(), y: y}
		r.lit = over()
	case "move":
		if !r.held {
			r.lit, r.y = over(), y
		}
	case "drag":
		if r.held {
			r.lit, r.y = over(), y
			r.away = r.away || r.lit >= 0
		}
	case "wheel-up", "wheel-down":
		r.wheeled = r.wheeled || r.held
	case "release":
		if !r.held {
			break
		}
		r.lit = over()
		if r.lit < 0 && r.fresh && !r.away && (r.wheeled || u.now().Sub(r.at) < ringTap) {
			r.held, r.fresh = false, false // a tap: it stays open for the next one
			break
		}
		u.letGo(r.lit, r.fresh)
	}
	return true
}

// letGo does what the item under the finger says.
func (u *ui) letGo(i int, slid bool) {
	if i < 0 {
		u.ring = ring{lit: -1}
		return
	}
	it := u.ringItems()[i]
	if it.off && !slid { // a tap on nothing to do: the ring waits for another
		u.ring.held, u.ring.lit = false, -1
		return
	}
	u.ring = ring{lit: -1}
	if it.off {
		return
	}
	if !u.ringUsed {
		u.ringUsed = true
		u.opt.File.SaveRing() // without it the hint only shows once more
	}
	it.do()
}

// ---- where the person was

// spot is a place to come back to.
type spot struct {
	View, Cur               string
	Scroll, Down, Sel, Seen int
	Agent                   int
	Stay, PutOff            bool
	Final, Rev, Base        string
	Mate, Row               string // of a page: the mate that is open, and the chosen row
}

func (u *ui) here() spot {
	s := spot{u.view, u.cur, u.scroll, u.down, u.sel, u.seen, u.agent, u.stay, u.putOff, u.final, u.rev, u.base, u.mateOpen, ""}
	if names := u.rowNames(); u.sel >= 0 && u.sel < len(names) {
		s.Row = names[u.sel]
	}
	return s
}

// rowNames are the rows of a page that opens decisions. A row may have moved
// when the person comes back to it.
func (u *ui) rowNames() (out []string) {
	switch u.view {
	case "work":
		for _, r := range u.rows() {
			out = append(out, r.title)
		}
	case "tasks":
		for _, r := range u.mates().rows {
			out = append(out, r.key)
		}
	case "fleet":
		for _, r := range u.crewRows() {
			out = append(out, r.key)
		}
	}
	return out
}

// mark notes this place before another one opens. Only the one column has a
// way back; on a wide screen openRow has one, until another page opens.
func (u *ui) mark() {
	if !u.narrow {
		u.trail = nil
		return
	}
	if u.cur == "" && u.current() != nil {
		u.cur = u.current().ID
	}
	u.trail = append(u.trail[max(0, len(u.trail)-19):], u.here())
}

// before is the last place that is still there and not this one, and how much
// of the trail leads to it.
func (u *ui) before() (spot, int) {
	list := u.open()
	for n := len(u.trail); n > 0; n-- {
		s := u.trail[n-1]
		card := s.View == "" || s.View == "closely"
		switch {
		case card && s.Cur != "" && place(list, s.Cur) < 0: // it was answered
		case s.View == u.view && (!card || s.Cur == u.cur):
		default:
			return s, n
		}
	}
	return spot{}, 0
}

func (u *ui) canGoBack() bool {
	_, n := u.before()
	return n > 0 || u.view != "" || u.putOff || u.agent >= 0 || u.final != "" || u.typing != ""
}

// stepBack closes what is open over the card, or goes to the place before.
func (u *ui) stepBack() {
	switch {
	case u.typing != "":
		u.stopTyping()
		u.finalAt = u.now()
	case u.view != "":
		u.goBack()
	case u.putOff:
		u.putOff = false
	case u.agent >= 0:
		u.agent = -1
	case u.final != "":
		u.endFinal()
	default:
		u.goBack()
	}
}

// goBack opens the place before as it was left.
func (u *ui) goBack() {
	s, n := u.before()
	u.trail = u.trail[:n]
	if n == 0 {
		u.showOnly("")
		return
	}
	u.trail = u.trail[:n-1]
	from := u.view
	u.showOnly(s.View)
	if place(u.open(), s.Cur) >= 0 && s.Cur != u.cur {
		u.cur = s.Cur
		delete(u.fresh, s.Cur)
		u.seenAsk, u.seenNow, u.seenBefore = s.Cur, s.Seen, s.Seen
		u.stop(picturing)
		u.stop(turning)
	}
	u.scroll, u.down, u.sel, u.seen = s.Scroll, s.Down, s.Sel, s.Seen
	if !cardView(from) {
		u.seen = -1 // the card was off the screen: a choice that was lit before is not one Enter from being sent
	}
	u.mateOpen, u.mated = s.Mate, nil
	if i := slices.Index(u.rowNames(), s.Row); i >= 0 && s.Row != "" {
		u.sel = i
	}
	u.agent, u.stay, u.putOff = s.Agent, s.Stay, s.PutOff
	if a := u.find(s.Final); a != nil && s.Final == u.cur && a.Rev == s.Rev {
		u.final, u.rev, u.base, u.finalAt = s.Final, s.Rev, s.Base, u.now()
	}
}

// hop opens another card and leaves a way back. On a wide screen a page beside
// the card stays.
func (u *ui) hop(id string) {
	if !cardView(u.view) { // the card comes under the hand: the second half of a double click or a double Enter is no choice
		u.moved = u.now()
	}
	if u.narrow {
		u.mark()
		u.showOnly("")
	} else if u.view == "matter" {
		u.showOnly("")
		u.seen = -1 // Enter opened it: one more Enter does not send a choice that was looked at before
	}
	if !u.bad { // what was said about the place before is over
		u.toast = ""
	}
	u.turnTo(id)
	u.arrange()
}

func (u *ui) nextCard() {
	if list := u.open(); len(list) > 0 {
		at := max(place(list, u.cur), 0)
		u.hop(list[(at+1)%len(list)].ID)
	}
}

// ---- how it looks

// foot is the band at the bottom of the one column: the button, and over it
// what there is to say. It returns the rows it takes.
func (u *ui) foot(g *grid) int {
	p, W, H := u.p, g.W, g.H
	n := 0
	if u.ringOn {
		n = ringBand
	}
	var note []string
	switch {
	case u.toast != "":
		note = fold(u.toast, W-6, 3)
	case u.ringOn && !u.ringUsed:
		note = []string{cut(u.words.T("ringHint"), W-2)}
	}
	n += len(note)
	top := H - n
	g.Fill(0, top, W, n, p.Panel, 0)
	if u.toast != "" {
		mark, ink := "✓", p.Done
		if u.bad {
			mark, ink = "✕", p.Bad
		}
		g.Text(2, top, mark, ink, look{})
		for i, s := range note {
			g.Text(4, top+i, s, p.Ink, look{})
		}
	} else if len(note) > 0 {
		g.Text((W-wd(note[0]))/2, top, note[0], p.Mut, look{})
	}
	if u.ringOn {
		u.ringButton(g, "")
	}
	return n
}

// checkRing ends what the last screen left of the ring. After another size it
// stays open, but the finger that was down means nothing any more.
func (u *ui) checkRing(w, h int) {
	u.ringOn = u.ringRoom(w, h)
	r := &u.ring
	switch {
	case !r.open:
	case !u.ringOn || u.help:
		*r = ring{lit: -1}
	case r.w != 0 && (r.w != w || r.h != h):
		*r = ring{open: true, lit: -1}
	}
	r.w, r.h = w, h
}

// ringButton draws the button, or the middle of the open ring with a sign in it.
func (u *ui) ringButton(g *grid, sign string) {
	p, d := u.p, dialOf(g.W, g.H)
	cx, row := g.W/2, g.H-2
	switch {
	case !p.Flat:
		disc := paint.Mix(p.Raise, p.Ink, .3)
		u.pixels(g, cx-4, row-1, 9, 3, func(x, y float64, c color) color {
			if r, _ := d.polar(x, y); r > 3 {
				return c
			}
			return disc
		})
		if sign == "" {
			sign = "●"
		}
		g.Text(cx, row, sign, p.Ink, look{Bg: disc, At: bold})
		return
	case u.sign.dots == "":
		for i, s := range []string{"╭───╮", "│   │", "╰───╯"} {
			g.Text(cx-2, row-1+i, s, p.Ink, look{})
		}
	default:
		u.dots(g, cx-4, row-1, 9, 3, p.Ink, func(x, y float64) bool {
			r, _ := d.polar(x, y)
			return math.Abs(r-2.6) < .32
		})
	}
	if sign == "" {
		sign = "●"
	}
	g.Text(cx, row, sign, p.Ink, look{At: bold})
}

// openRing draws the ring over a screen that steps back.
func (u *ui) openRing(g *grid) {
	p, d, items := u.p, dialOf(g.W, g.H), u.ringItems()
	g.Soften(0, 0, g.W, g.H, .7)
	g.Zone(0, 0, g.W, g.H, 0) // nothing under it can be pressed
	g.Row = -1
	lit := u.ring.lit
	wide := int(d.out) + 2
	top := g.H - 2 - (wide+1)/2
	ground := func(i int) color {
		switch {
		case i == lit && p.Flat && !items[i].off:
			return paint.Invert
		case p.Flat:
			return p.Bg
		case i == lit && !items[i].off:
			return p.Run
		case i == lit:
			return p.Clip
		}
		return paint.Mix(p.Raise, p.Ink, .07)
	}
	x, w, h := g.W/2-wide, 2*wide+1, g.H-top
	if p.Flat {
		u.outline(g, d, x, top, w, h, ground)
	} else {
		u.pixels(g, x, top, w, h, func(x, y float64, c color) color {
			if i := d.wedge(x, y); i >= 0 {
				return ground(i)
			}
			if r, _ := d.polar(x, y); r <= d.out+1 {
				return p.Bg
			}
			return c
		})
	}
	u.ringButton(g, "✕")
	mid := (d.in + d.out) / 2
	for i, it := range items {
		at := [6]float64{5, 36, 70, 110, 144, 175}[i] * math.Pi / 180
		// The words stand where their part of the ring is widest.
		r := mid + [6]float64{0, .6, 1.4, 1.4, .6, 0}[i]
		cx, cy := d.x-r*math.Cos(at), int(d.y-r*math.Sin(at))/2
		ink, l := p.Ink, look{Bg: ground(i), At: bold}
		si := p.Mut
		switch {
		case it.off:
			ink, l.At = paint.Mix(p.Faint, p.Raise, .35), 0
			if p.Flat {
				ink = p.Faint
			}
			if p == paint.Mono {
				l.At = paint.Dim
			}
			si = ink
		case i == lit && p.Flat:
			ink, si = p.Run, p.Run
		case i == lit:
			ink, si = p.Bg, p.Bg
		}
		text := func(s string, y int, ink color) {
			g.Text(int(math.Round(cx-float64(wd(s))/2)), y, s, ink, l)
		}
		if g.W < 36 {
			text(it.sign, cy, si)
			continue
		}
		text(it.sign, cy-1, si)
		text(it.word, cy, ink)
	}
	if lit >= 0 {
		u.ringName(g, items[lit], min(g.H-2-int(d.out)/2-5, u.ring.y-6))
	}
}

// ringName says in large what the finger is on, above the finger.
func (u *ui) ringName(g *grid, it ringItem, y int) {
	p := u.p
	s := it.sign + "  " + it.name
	w := min(wd(s)+8, g.W)
	x, y := g.W/2-w/2, max(y, 0)
	bg, ink := p.Run, p.Bg
	switch {
	case it.off:
		bg, ink = p.Raise, p.Mut
	case p.Flat:
		bg, ink = paint.Invert, p.Run
	}
	if it.off && p.Flat {
		bg = p.Bg
	}
	for i := range w {
		for j := range 3 {
			g.Set(x+i, y+j, " ", ink, look{Bg: bg})
		}
		if !p.Flat {
			g.Set(x+i, y, "▄", bg, look{Bg: p.Bg})
			g.Set(x+i, y+2, "▀", bg, look{Bg: p.Bg})
		}
	}
	g.Text(x+(w-wd(s))/2, y+1, cut(s, w), ink, look{Bg: bg, At: bold})
}

// pixels paints cells as four quarters. of says the colour of a point, and gets
// the one that is there; soft edges come from many points. A cell can hold two
// colours, so the quarters that are alike share one.
func (u *ui) pixels(g *grid, x, y, w, h int, of func(x, y float64, was color) color) {
	const n = 4 // points on a side of a cell that is one wide and two high
	type rgb [3]float64
	mean := func(list []rgb) (m rgb) {
		for _, c := range list {
			for k := range m {
				m[k] += c[k] / float64(len(list))
			}
		}
		return m
	}
	for j := max(y, 0); j < min(y+h, g.H); j++ {
		for i := max(x, 0); i < min(x+w, g.W); i++ {
			was := g.Ground(i, j)
			var part [4][]rgb
			mine, one, first := false, true, color(0)
			for k := range n * n * 2 {
				px, py := float64(i)+(float64(k%n)+.5)/n, float64(2*j)+(float64(k/n)+.5)/n
				c := of(px, py, 0)
				if c != 0 {
					mine = true
				} else {
					c = was
				}
				if k == 0 {
					first = c
				}
				one = one && c == first
				q := k%n*2/n + k/n/n*2
				part[q] = append(part[q], rgb{float64(c >> 16 & 255), float64(c >> 8 & 255), float64(c & 255)})
			}
			if !mine {
				continue
			}
			if one {
				g.Set(i, j, " ", paint.Default, look{Bg: first})
				continue
			}
			var quarter [4]rgb
			for q := range quarter {
				quarter[q] = mean(part[q])
			}
			best, ink, ground, least := 0, rgb{}, rgb{}, math.Inf(1)
			for shape := range 8 { // the other eight are the same with the colours changed
				var in, out []rgb
				for q, c := range quarter {
					if shape>>q&1 == 1 {
						in = append(in, c)
					} else {
						out = append(out, c)
					}
				}
				a, b, off := mean(in), mean(out), 0.
				for q, c := range quarter {
					m := b
					if shape>>q&1 == 1 {
						m = a
					}
					for k := range c {
						off += (c[k] - m[k]) * (c[k] - m[k])
					}
				}
				if off < least-1 {
					best, ink, ground, least = shape, a, b, off
				}
			}
			solid := func(c rgb) color {
				return paint.RGB(uint32(c[0]+.5)<<16 | uint32(c[1]+.5)<<8 | uint32(c[2]+.5))
			}
			g.Set(i, j, []string{" ", "▘", "▝", "▀", "▖", "▌", "▞", "▛"}[best], solid(ink), look{Bg: solid(ground)})
		}
	}
}

// dots draws a line in fine dots.
func (u *ui) dots(g *grid, x, y, w, h int, ink color, on func(x, y float64) bool) {
	bits := [4][2]rune{{0x01, 0x08}, {0x02, 0x10}, {0x04, 0x20}, {0x40, 0x80}}
	for j := y; j < y+h; j++ {
		for i := x; i < x+w; i++ {
			var code rune
			for r := range 4 {
				for c := range 2 {
					if on(float64(i)+.25+float64(c)*.5, float64(2*j)+.25+float64(r)*.5) {
						code |= bits[r][c]
					}
				}
			}
			if code != 0 && g.Ground(i, j) != paint.Invert {
				g.Set(i, j, string(0x2800+code), ink, look{})
			}
		}
	}
}

// outline is the ring for terminals without shades: thin lines, and the item
// under the finger is turned over.
func (u *ui) outline(g *grid, d dial, x, y, w, h int, ground func(int) color) {
	line := func(px, py float64) bool {
		r, a := d.polar(px, py)
		if a < -ringBelow-1 || a > 181+ringBelow || r < d.in-.3 || r > d.out+.3 {
			return false
		}
		if math.Abs(r-d.out) < .3 || math.Abs(r-d.in) < .3 {
			return true
		}
		for i := -1; i < 6; i++ {
			end := float64(-ringBelow)
			if i >= 0 {
				end = ringEnds[i]
			}
			if off := r * math.Sin((a-end)*math.Pi/180); off > -.24 && off < .26 && math.Abs(a-end) < 90 {
				return true
			}
		}
		return false
	}
	for j := y; j < y+h; j++ {
		for i := max(x, 0); i < min(x+w, g.W); i++ {
			px, py := float64(i)+.5, float64(2*j+1)
			if r, _ := d.polar(px, py); r > d.out+.5 {
				continue
			}
			g.Set(i, j, " ", u.p.Ink, look{Bg: u.p.Bg})
			// A cell is turned over only when no line runs through its middle.
			if k := d.wedge(px, py); k >= 0 && k == d.wedge(px-.4, py-.6) && k == d.wedge(px+.4, py-.6) && k == d.wedge(px-.4, py+.6) && k == d.wedge(px+.4, py+.6) {
				g.Set(i, j, " ", u.p.Run, look{Bg: ground(k)})
			}
		}
	}
	if u.sign.dots != "" {
		u.dots(g, x, y, w, h, u.p.Mut, line)
		return
	}
	for j := y; j < y+h; j++ { // no font for the dots
		for i := x; i < x+w; i++ {
			if r, a := d.polar(float64(i)+.5, float64(2*j+1)); math.Abs(r-d.out) < .7 && a > -ringBelow && a < 180+ringBelow {
				g.Set(i, j, "·", u.p.Mut, look{})
			}
		}
	}
}
