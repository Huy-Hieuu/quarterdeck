package watch

import (
	"slices"
	"strings"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/paint"
)

const (
	boxRows  = 3 // rows of text the box has when there is room
	boxGrows = 8 // and with a long text; then it scrolls
)

// answerBox is where the person writes: a frame with a name, and in its lower
// border what the keys do. It has the same place whether it is used or not.
type answerBox struct {
	zone     string
	start    func()
	name     string
	hint     string // when there is no text
	text     field
	on       bool // the person types in it
	loud     bool // a heavy frame
	ink      color
	bold     bool
	foot     []string // what the keys do, the last one goes first when there is no room
	bg, base color
}

// need is how many rows of text the box would like to have.
func (b *answerBox) need(w int) int {
	rows, _, _ := b.text.rows(w - 5)
	return max(boxRows, min(len(rows), boxGrows))
}

// draw takes n rows of text and the two of the frame.
func (b *answerBox) draw(u *ui, g *grid, x, y, w, n int) int {
	p := u.p
	z := u.zone(b.zone, b.start)
	hot := u.hot(z) && !b.on
	line, bg := b.ink, b.bg
	if hot {
		line = p.Ink
	}
	h := n + 2
	g.Fill(x, y, w, h, bg, z)
	l := look{Bg: b.base, Zn: z}
	shape := []rune("╭╮╰╯─│")
	if b.loud {
		shape = []rune("┏┓┗┛━┃")
	}
	set := func(i, j int, r rune) { g.Set(x+i, y+j, string(r), line, l) }
	for i := 1; i < w-1; i++ {
		set(i, 0, shape[4])
		set(i, h-1, shape[4])
	}
	for j := 1; j < h-1; j++ {
		set(0, j, shape[5])
		set(w-1, j, shape[5])
	}
	set(0, 0, shape[0])
	set(w-1, 0, shape[1])
	set(0, h-1, shape[2])
	set(w-1, h-1, shape[3])
	l.At = bold
	g.Text(x+2, y, " "+cut(b.name, w-6)+" ", line, l)
	l.At = 0
	foot := b.foot
	for len(foot) > 0 && wd(strings.Join(foot, "   "))+6 > w {
		foot = foot[:len(foot)-1]
	}
	if len(foot) > 0 {
		s := " " + strings.Join(foot, "   ") + " "
		g.Text(x+w-2-wd(s), y+h-1, s, p.Mut, l)
	}

	in := look{Bg: bg, Zn: z}
	if len(b.text.text) == 0 {
		if b.on {
			g.Row, g.Col = y+1, x+2
		}
		for i, s := range fold(b.hint, w-5, n) {
			g.Text(x+2, y+1+i, s, p.Mut, in)
		}
		return h
	}
	if b.bold {
		in.At = bold
	}
	rows, row, col := b.text.rows(w - 5)
	from := max(0, min(row-n+1, len(rows)-n))
	if !b.on {
		from = 0
	}
	for i := range min(n, len(rows)-from) {
		r := rows[from+i]
		g.Text(x+2, y+1+i, cell.Clean(string(b.text.text[r[0]:r[1]])), p.Ink, in)
	}
	if b.on {
		u.boxWidth = w - 5
		g.Row, g.Col = y+1+row-from, x+2+min(col, w-5)
	}
	if len(rows) > n {
		u.thumb(g, x+w-2, y+1, n, len(rows), from)
	}
	return h
}

// line is the box without its frame, for the lowest windows.
func (b *answerBox) line() input {
	in := input{zone: b.zone, start: b.start, hint: b.hint, on: b.on, bg: b.bg, base: b.base}
	if text := b.text.String(); text != "" {
		in.hint = text
	}
	if len(b.foot) > 0 {
		in.enter = b.foot[0]
	}
	return in
}

// boxOf is the box of a card: the talk, or the sentence that ends it.
func (u *ui) boxOf(a *model.Ask, bg, base color) answerBox {
	p, t := u.p, u.words.T
	mine := u.target == a.ID
	if u.final == a.ID {
		b := answerBox{zone: "final", start: u.editFinal, name: t("finalName"), hint: t("finalHint"), text: newField(u.finals[a.ID]),
			loud: true, ink: p.You, bold: true, bg: bg, base: base}
		if u.typing == "final" && mine {
			b.on, b.text, b.foot = true, u.field, []string{"⏎ " + t("finish")}
		}
		return b
	}
	b := answerBox{zone: "field", start: func() { u.write(a) }, name: t("talkName"), hint: t("talkHint"), text: newField(u.drafts[a.ID]),
		ink: p.Mut, bg: bg, base: base, foot: []string{"/ " + t("kTalk")}}
	if n := len(a.Thread); n > 0 {
		b.name += " · " + u.words.Messages(n)
	}
	due := u.dueOf(a) != nil
	if due {
		b.name, b.hint, b.foot = capital(t("move")), t("dueHint"), []string{"/ " + t("move")}
	}
	if u.typing == "talk" && mine {
		b.on, b.loud, b.ink, b.text = true, true, p.Run, u.field
		switch {
		case due:
			b.foot = []string{"⏎ " + t("move"), "Esc"}
		case len(u.field.text) == 0 && failed(lastTurn(a)):
			b.foot = []string{"⏎ " + t("sendAgain"), "Esc"}
		default:
			b.foot = []string{"⏎ " + t("toSend"), "Esc"}
		}
	}
	if u.narrow { // a finger has none of these keys
		b.foot = nil
	}
	return b
}

// finalRow is the way to answer in own words. It stands with the choices, away
// from the box, and never shows what was only said in the talk: a question of
// the person is no decision.
func (u *ui) finalRow(g *grid, x, y, w int, base color) {
	rows := 1
	if u.narrow { // the row of air under it belongs to it, for a finger
		rows = 2
	}
	u.wayRow(g, x, y, w, rows, base, hint{"c", u.words.T("finalRow"), "take", func() { u.openFinal("", "") }})
}

// awayRows put the decision away. They stand with the choices of a phone; with
// a keyboard the foot of the screen names their keys.
func (u *ui) awayRows(g *grid, x, y, w int, base color) {
	list := u.waysOut()
	half := w / 2
	u.wayRow(g, x, y, half, 2, base, list[0])
	u.wayRow(g, x+half, y, w-half, 2, base, hint{"0", u.words.T("later0"), "later", u.toggleLater})
	list[1].word = u.words.T("rewrite")
	u.wayRow(g, x, y+2, w, 2, base, list[1])
}

// waysOut are for a card the person does not want or does not understand.
func (u *ui) waysOut() []hint {
	return []hint{
		{"x", u.words.T("skip"), "skip", func() { u.wayOut(model.Skip) }},
		{"w", u.words.T("rewrite"), "rewrite", func() { u.wayOut(model.Rewrite) }}}
}

func (u *ui) wayRow(g *grid, x, y, w, rows int, base color, h hint) {
	p := u.p
	z := u.zone(h.zone, h.do)
	ink, l := p.Mut, look{Bg: base, Zn: z}
	if u.hot(z) {
		ink, l.Bg = p.Ink, p.Raise
		g.Fill(x, y, w, 1, p.Raise, z)
	}
	g.Zone(x, y, w, rows, z)
	u.keycap(g, x+1, y, h.key, paint.Mix(p.Raise, p.Ink, .16), z)
	g.Text(x+6, y, cut(h.word, w-8), ink, l)
}

// finalButtons says what can be done with the sentence. c takes it, never
// Enter: that key sends messages.
func (u *ui) finalButtons(g *grid, x, y, w int, base color) {
	p, t := u.p, u.words.T
	if u.typing == "final" {
		g.Text(x+1, y, cut("⏎ "+t("finish")+", c "+t("takeIt"), w-1), p.Mut, look{Bg: base})
		return
	}
	list := []hint{{"c", t("takeIt"), "take", u.take}, {"/", t("editIt"), "edit", u.editFinal}, {"Esc", t("goBack"), "back", u.endFinal}}
	size := func() (n int) {
		for _, h := range list {
			n += wd(h.key) + wd(h.word) + 6
		}
		return n - 1
	}
	if size() > w && len(list) > 3 {
		list = slices.Delete(list, 2, 3)
	}
	short := size() > w
	for i, h := range list {
		z := u.zone("final:"+h.zone, h.do)
		l := look{Bg: p.Raise, Zn: z}
		ink := p.Ink
		switch {
		case i == 0 && p.Flat:
			l.Bg, l.At = paint.Invert, bold
		case i == 0:
			l.Bg, ink, l.At = p.You, p.Bg, bold
		case u.hot(z):
			l.Bg = p.Clip
		}
		s := " " + h.key + " " + h.word + " "
		if short && i > 0 {
			s = " " + h.key + " "
			if u.narrow {
				s = " " + h.word + " "
			}
		}
		if x+wd(s) > g.W {
			return
		}
		x = g.Text(x, y, s, ink, l) + 2
	}
}
