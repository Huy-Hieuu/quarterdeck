// Package paint is the canvas of the live view: a grid of coloured cells that
// also knows which part of the screen each cell belongs to.
package paint

import (
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
)

// Color is a colour of a cell. The zero value means: leave what is there.
type Color uint32

const (
	kindRGB   Color = 1 << 24
	kindIndex Color = 2 << 24 // one of the terminal's own sixteen
	kindMask  Color = 0xff << 24

	// Default is the terminal's own ink or ground.
	Default Color = 3 << 24
	// Invert as a ground swaps ink and ground, for terminals without colours.
	Invert Color = 4 << 24
)

// RGB makes a colour from 0xRRGGBB.
func RGB(hex uint32) Color { return kindRGB | Color(hex&0xffffff) }

// Index is one of the sixteen colours the terminal's own theme defines.
func Index(n int) Color { return kindIndex | Color(n&15) }

const steps = 24 // of a blend; more would only write more bytes

// Mix blends from a to b. Colours of the terminal cannot be blended, so there
// the nearer one wins.
func Mix(a, b Color, t float64) Color {
	t = math.Round(max(0, min(1, t))*steps) / steps
	if a&kindMask != kindRGB || b&kindMask != kindRGB {
		if t < .5 {
			return a
		}
		return b
	}
	part := func(shift uint) Color {
		x, y := float64(a>>shift&0xff), float64(b>>shift&0xff)
		return Color(math.Round(x+(y-x)*t)) << shift
	}
	return kindRGB | part(16) | part(8) | part(0)
}

// Attr is a set of looks a cell may have besides its colours.
type Attr uint8

// The looks can be added up.
const (
	Bold Attr = 1 << iota
	Under
	Strike
	Dim
)

// Zone is a part of the screen that can be pointed at. Zero is none.
type Zone int32

// Look is how to draw. Fields that are zero leave the cell as it is, except
// At, which is always set.
type Look struct {
	Bg Color
	At Attr
	Zn Zone
}

type box struct {
	ch     string // one character with its accents, "" for the second half of a wide one
	fg, bg Color
	at     Attr
	zn     Zone
}

// Grid is a screen, or a part of one.
type Grid struct {
	W, H  int
	Back  Color // the ground it was made with
	cells []box
	// The cursor, when Row is not negative.
	Col, Row int
}

// New makes an empty grid.
func New(w, h int, bg Color) *Grid {
	w, h = max(w, 0), max(h, 0)
	g := &Grid{W: w, H: h, Back: bg, cells: make([]box, w*h), Row: -1}
	for i := range g.cells {
		g.cells[i] = box{ch: " ", fg: Default, bg: bg}
	}
	return g
}

func (g *Grid) at(x, y int) *box {
	if x < 0 || y < 0 || x >= g.W || y >= g.H {
		return nil
	}
	return &g.cells[y*g.W+x]
}

// Set puts one character of one cell. What lies outside is left out.
func (g *Grid) Set(x, y int, ch string, fg Color, l Look) {
	c := g.at(x, y)
	if c == nil {
		return
	}
	g.split(x, y)
	c.ch, c.at = ch, l.At
	if fg != 0 {
		c.fg = fg
	}
	if l.Bg != 0 {
		c.bg = l.Bg
	}
	if l.Zn != 0 {
		c.zn = l.Zn
	}
}

// split takes the rest of a wide character away when one half is overwritten.
func (g *Grid) split(x, y int) {
	if c := g.at(x, y); c.ch == "" {
		if p := g.at(x-1, y); p != nil {
			p.ch = " "
		}
	}
	if n := g.at(x+1, y); n != nil && n.ch == "" {
		n.ch = " "
	}
}

// Text writes a text and returns the column after it. Only visible characters
// pass, whatever the text says.
func (g *Grid) Text(x, y int, s string, fg Color, l Look) int {
	last := -1
	for _, r := range s {
		if !unicode.IsGraphic(r) {
			continue
		}
		c := string(r)
		switch cell.Width(c) {
		case 0:
			if p := g.at(last, y); p != nil && last >= 0 {
				p.ch += c
			}
			continue
		case 1:
			g.Set(x, y, c, fg, l)
			last = x
			x++
		default:
			if g.at(x+1, y) == nil {
				c = " "
			}
			g.Set(x, y, c, fg, l)
			if c != " " {
				g.Set(x+1, y, "", fg, l)
			}
			last = x
			x += 2
		}
	}
	return x
}

// Right writes a text that ends before column x and returns that column.
func (g *Grid) Right(x, y int, s string, fg Color, l Look) int {
	return g.Text(x-cell.Width(s), y, s, fg, l)
}

// Fill empties a rectangle.
func (g *Grid) Fill(x, y, w, h int, bg Color, zn Zone) {
	for j := y; j < y+h; j++ {
		for i := x; i < x+w; i++ {
			g.Set(i, j, " ", 0, Look{Bg: bg, Zn: zn})
		}
	}
}

// Zone gives a rectangle to a zone and leaves its look.
func (g *Grid) Zone(x, y, w, h int, zn Zone) {
	for j := y; j < y+h; j++ {
		for i := x; i < x+w; i++ {
			if c := g.at(i, j); c != nil {
				c.zn = zn
			}
		}
	}
}

// Fade blends a rectangle into its ground. 1 is gone.
func (g *Grid) Fade(x, y, w, h int, t float64) {
	for j := y; j < y+h; j++ {
		for i := x; i < x+w; i++ {
			c := g.at(i, j)
			if c == nil {
				continue
			}
			if c.fg&kindMask != kindRGB || c.bg&kindMask != kindRGB {
				if t > .3 {
					c.at |= Dim
				}
				continue
			}
			c.fg = Mix(c.fg, c.bg, t)
		}
	}
}

func light(c Color) float64 {
	part := func(shift uint) float64 {
		v := float64(c>>shift&0xff) / 255
		if v <= .04045 {
			return v / 12.92
		}
		return math.Pow((v+.055)/1.055, 2.4)
	}
	return .2126*part(16) + .7152*part(8) + .0722*part(0)
}

// Contrast is how far two colours are apart for the eye, from 1 to 21, as
// WCAG counts it. Colours that are not RGB have no number: they give 21.
func Contrast(a, b Color) float64 {
	if a&kindMask != kindRGB || b&kindMask != kindRGB {
		return 21
	}
	x, y := light(a), light(b)
	return (max(x, y) + .05) / (min(x, y) + .05)
}

// Soften fades like Fade, but only as far as a cell can still be read: its
// letters keep 4.5 to 1 against their ground, and its lines 3 to 1.
func (g *Grid) Soften(x, y, w, h int, t float64) {
	for j := y; j < y+h; j++ {
		for i := x; i < x+w; i++ {
			c := g.at(i, j)
			if c == nil || c.ch == "" || c.ch == " " {
				continue
			}
			if c.fg&kindMask != kindRGB || c.bg&kindMask != kindRGB {
				if t > .3 {
					c.at |= Dim
				}
				continue
			}
			least := 4.5
			if r, _ := utf8.DecodeRuneInString(c.ch); r >= 0x2500 && r <= 0x259f { // lines and blocks
				least = 3
			}
			for s := t; s > 0; s -= .1 {
				if to := Mix(c.fg, c.bg, s); Contrast(to, c.bg) >= least {
					c.fg = to
					break
				}
			}
		}
	}
}

// Recolour changes one ink into another where it stands on ground bg.
func (g *Grid) Recolour(bg, from, to Color) {
	for i := range g.cells {
		if c := &g.cells[i]; c.bg == bg && c.fg == from {
			c.fg = to
		}
	}
}

// Plain gives all that stands on one ground the same ink.
func (g *Grid) Plain(bg, ink Color) {
	for i := range g.cells {
		if c := &g.cells[i]; c.bg == bg {
			c.fg = ink
		}
	}
}

// Blit copies rows from..from+h of src to x, y.
func (g *Grid) Blit(src *Grid, x, y, from, h int) {
	for j := range h {
		if from+j < 0 || from+j >= src.H {
			continue
		}
		for i := range src.W {
			if c := g.at(x+i, y+j); c != nil {
				*c = src.cells[(from+j)*src.W+i]
			}
		}
	}
}

// At returns what is drawn in a cell and the zone it belongs to.
func (g *Grid) At(x, y int) (ch string, zn Zone) {
	if c := g.at(x, y); c != nil {
		return c.ch, c.zn
	}
	return "", 0
}

// Ink changes the character and the colour of a cell that is already drawn.
func (g *Grid) Ink(x, y int, ch string, fg Color) {
	if c := g.at(x, y); c != nil {
		c.ch, c.fg = ch, fg
	}
}

// Ground returns the ground of a cell.
func (g *Grid) Ground(x, y int) Color {
	if c := g.at(x, y); c != nil {
		return c.bg
	}
	return g.Back
}

// String is the text without its looks, one line a row.
func (g *Grid) String() string {
	var b strings.Builder
	for y := range g.H {
		row := ""
		for x := range g.W {
			row += g.cells[y*g.W+x].ch
		}
		b.WriteString(strings.TrimRight(row, " ") + "\n")
	}
	return b.String()
}

// Changed returns the columns of row y that differ from old: from is negative
// when none does. A grid of another size differs everywhere.
func (g *Grid) Changed(old *Grid, y int) (from, to int) {
	if old == nil || old.W != g.W || old.H != g.H {
		return 0, g.W
	}
	from = -1
	for x := range g.W {
		a, b := &g.cells[y*g.W+x], &old.cells[y*g.W+x]
		if a.ch != b.ch || a.fg != b.fg || a.bg != b.bg || a.at != b.at {
			if from < 0 {
				from = x
			}
			to = x + 1
		}
	}
	if from < 0 {
		return -1, 0
	}
	// Never start or end inside a wide character, of the new row or the old one.
	for from > 0 && (g.cells[y*g.W+from].ch == "" || old.cells[y*g.W+from].ch == "") {
		from--
	}
	for to < g.W && (g.cells[y*g.W+to].ch == "" || old.cells[y*g.W+to].ch == "") {
		to++
	}
	return from, to
}

// Write adds the cells from..to of row y as text with colours. Without
// colours the attributes stay: they are no colours, and they carry a meaning.
func (g *Grid) Write(b *strings.Builder, y, from, to int) {
	var fg, bg Color = Default, Default
	var at Attr
	for x := from; x < to; x++ {
		c := &g.cells[y*g.W+x]
		if c.ch == "" {
			continue
		}
		f, k := c.fg, c.bg
		if strings.Trim(c.ch, " ") == "" && c.at&(Under|Strike) == 0 && k != Invert {
			f = fg // the ink of a blank cannot be seen, unless it is turned over
		}
		if f != fg || k != bg || c.at != at {
			sgr(b, f, k, c.at)
			fg, bg, at = f, k, c.at
		}
		b.WriteString(c.ch)
	}
	if fg != Default || bg != Default || at != 0 {
		b.WriteString("\x1b[0m")
	}
}

func sgr(b *strings.Builder, fg, bg Color, at Attr) {
	b.WriteString("\x1b[0")
	for _, a := range []struct {
		at   Attr
		code string
	}{{Bold, ";1"}, {Dim, ";2"}, {Under, ";4"}, {Strike, ";9"}} {
		if at&a.at != 0 {
			b.WriteString(a.code)
		}
	}
	if bg == Invert {
		b.WriteString(";7")
	}
	colour(b, fg, 30)
	colour(b, bg, 40)
	b.WriteByte('m')
}

func colour(b *strings.Builder, c Color, base int) {
	switch c & kindMask {
	case kindRGB:
		b.WriteString(";" + strconv.Itoa(base+8) + ";2;" + strconv.Itoa(int(c>>16&0xff)) + ";" + strconv.Itoa(int(c>>8&0xff)) + ";" + strconv.Itoa(int(c&0xff)))
	case kindIndex:
		n := int(c & 15)
		if n > 7 {
			n += 60 - 8
		}
		b.WriteString(";" + strconv.Itoa(base+n))
	}
}
