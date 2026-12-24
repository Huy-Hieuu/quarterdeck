package watch

import (
	"strings"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/paint"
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
	case !u.snap.Can.Ask || u.dueOf(a) != nil:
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
		z := u.zone("chip:"+num(i), func() { u.ask(a, c) })
		ink := u.p.Mut
		if u.hot(z) {
			ink = u.p.Ink
		}
		x = g.Text(x, y, c, ink, look{At: under, Zn: z}) + 3
	}
}

// line is one row of the talk about a decision.
type line struct {
	text string
	ink  color
	at   paint.Attr
	fade float64
}

func (u *ui) talk(a *model.Ask, w int) (out []line) {
	p := u.p
	put := func(first, s string, ink color, at paint.Attr) {
		for i, l := range fold(s, w-2, 0) {
			if i > 0 {
				first = "  "
			}
			out = append(out, line{first + l, ink, at, 0})
		}
	}
	for i, t := range a.Thread {
		if i > 0 {
			out = append(out, line{})
		}
		put("› ", t.Q, p.Ink, bold)
		from := len(out)
		if t.Err != "" {
			s, ok := u.words.Err[t.Err]
			if !ok {
				s = u.words.Err["failed"]
			}
			put("  ", s, p.Bad, 0)
			continue
		}
		put("  ", t.A, p.Ink, 0)
		if t.Src != "" {
			put("  ", u.words.T("per")+" "+t.Src, p.Mut, 0)
		}
		if i == len(a.Thread)-1 && u.on(revealing, a.ID) {
			n := max(1, int(u.part(revealing)*float64(len(out)-from)+.99))
			out = out[:min(len(out), from+n)]
			out[len(out)-1].fade = .55
		}
	}
	if q, ok := u.asked[a.ID]; ok {
		if out != nil {
			out = append(out, line{})
		}
		put("› ", q, p.Ink, bold)
		dots := 2
		if m, ok := u.moves[thinking]; ok {
			dots = int(u.now().Sub(m.at)*time.Duration(m.fps)/time.Second) % 3
		}
		out = append(out, line{"  " + u.words.T("thinking") + " " + strings.Repeat("·", dots+1), p.Mut, 0, 0})
	}
	return out
}

func (u *ui) drawTalk(g *grid, x, y int, list []line, bg color) {
	for i, l := range list {
		g.Text(x, y+i, l.text, paint.Mix(l.ink, bg, l.fade), look{At: l.at})
	}
}

// story are the words under the question, one text for each paragraph.
func (u *ui) story(a *model.Ask) (out []string) {
	for _, s := range []string{a.What, a.Waits} {
		if s != "" {
			out = append(out, s)
		}
	}
	if a.Recommend != "" {
		out = append(out, u.words.T("suggests")+": "+a.Recommend)
	}
	return out
}

func wrapAll(list []string, w, most int) (out []string) {
	for _, s := range list {
		out = append(out, fold(s, w, 0)...)
	}
	if most > 0 && len(out) > most {
		out = out[:most]
		out[most-1] = cut(strings.TrimRight(out[most-1], " .,;:")+" …", w)
	}
	return out
}

// answerField is the one field of a card: ask, or answer in own words.
func (u *ui) answerField(a *model.Ask, bg, base color, pad bool) input {
	w := u.words
	in := input{zone: "field", start: func() { u.write(a, "") }, key: "/", bg: bg, base: base, pad: pad,
		on: u.typing == "reply" && u.target == a.ID, before: u.prefix, hint: w.T("fieldHint")}
	switch {
	case u.dueOf(a) != nil:
		in.hint, in.enter = w.T("dueHint"), "⏎ "+w.T("move")
	case !u.snap.Can.Ask:
		in.hint = w.T("replyHint")
	}
	if in.enter == "" {
		in.enter = "⏎ " + w.T(u.enterWord())
	}
	return in
}

func (u *ui) enterWord() string {
	switch {
	case u.isQuestion():
		return "toAsk"
	case u.snap.Can.Deliver:
		return "toSend"
	}
	return "toCopy"
}

// card draws a decision on a grid of its own and returns how many rows it
// takes. h is the room; the choices are never pushed out of it.
func (u *ui) card(a *model.Ask, w, h int, o opening, bg, fieldBg color, pad bool) (*grid, int) {
	p := u.p
	g := paint.New(w, max(h, 1)+40, bg)
	list := u.optionsOf(a, o.putOff)
	seen := -1
	if a.Pic != nil && !o.putOff {
		seen = u.seenIn(a)
		if u.gone == a && o.phase == 1 && u.chosen < len(a.Pic.Choices) {
			seen = u.chosen
		}
	}
	talk := u.talk(a, w)
	story := u.story(a)
	room := func(s string, n int) []string { return fold(s, w, n) }
	if u.short {
		y := 0
		for _, s := range room(a.Question, 2) {
			g.Text(0, y, s, p.Ink, look{At: bold})
			y++
		}
		if a.Pic != nil && !o.putOff {
			u.picture(g, a, seen, bg).draw(0, y, w, a, size{form: "short", rows: 1})
			y++
		}
		y++
		free := max(1, h-y-4)
		if len(talk) > 0 {
			talk = talk[max(0, len(talk)-free):]
			u.drawTalk(g, 0, y, talk, bg)
			y += len(talk)
		} else if o.putOff {
			g.Text(0, y, u.words.T("offUntil"), p.Ink, look{At: bold})
			y++
		} else {
			for _, s := range wrapAll(story, w, min(3, free)) {
				g.Text(0, y, s, p.Mut, look{})
				y++
			}
		}
		y = max(y+1, h-4)
		u.optionChips(g, 0, y, w, list, seen)
		in := u.answerField(a, p.Panel, bg, false)
		u.input(g, 0, y+2, w, in)
		if in.on && u.field.String() == "" {
			u.drawChips(g, 0, y+3, w, a)
		}
		return g, y + 4
	}

	y := 1
	if pad {
		y = 0
	}
	question := room(a.Question, 4)
	most := 2 // rows of words under a choice
	bottom := func() int {
		n := 1 + 1 + 1 // a blank row, the field, its suggestions
		if pad {
			n += 2
		}
		if len(list) > 0 {
			n += optionsHeight(w, list, pad, most) + 1
		}
		if o.putOff {
			n += 2
		}
		return n
	}
	head := y + len(question)
	for most > 0 && h-head-bottom() < min(4, len(story)*2) { // many choices: their words go first
		most--
	}
	limit := 0
	if a.Pic != nil && !o.putOff {
		limit = 3
	} else if pad {
		limit = 6
	}
	what := wrapAll(story, w, limit)
	hasLink := len(a.Links) > 0 && !pad && len(talk) == 0
	links := func() int {
		if hasLink {
			return 2
		}
		return 0
	}
	fit := func() size {
		if a.Pic == nil || o.putOff {
			return size{}
		}
		return u.fit(a, w, h-head-1-bottom()-len(what)-1-links(), len(talk) > 0)
	}
	// The picture says more than the link, so the link gives way first (o still
	// opens it), and then the words get shorter.
	sz := fit()
	if sz.form != "" && sz.rank() < 2 && len(talk) == 0 {
		if hasLink {
			hasLink = false
			if n := fit(); n.rank() > sz.rank() {
				sz = n
			} else {
				hasLink = true
			}
		}
		if was := what; sz.rank() < 2 && len(what) > 2 {
			what = wrapAll(story, w, 2)
			if n := fit(); n.rank() > sz.rank() {
				sz = n
			} else {
				what = was
			}
		}
	}
	free := h - head - 1 - bottom() - links()
	if sz.rows > 0 {
		free -= sz.rows + 1
	}
	if len(talk) > 0 {
		if len(what)+1+len(talk) > free {
			what = wrapAll(story, w, 1)
		}
		if n := max(2, free-len(what)-1); len(talk) > n {
			talk = talk[len(talk)-n:]
		}
	} else if len(what) > free {
		what = wrapAll(story, w, max(1, free))
	}

	for _, s := range question {
		g.Text(0, y, s, p.Ink, look{At: bold})
		y++
	}
	if a.Answer != nil && a.Answer.State == "failed" {
		g.Text(0, y, cut("✕ "+u.words.T("failed")+": "+a.Answer.Text, w), p.Bad, look{})
	}
	y++
	if sz.rows > 0 {
		u.picture(g, a, seen, bg).draw(0, y, w, a, sz)
		y += sz.rows + 1
	}
	for _, s := range what {
		g.Text(0, y, s, p.Mut, look{})
		y++
	}
	if hasLink {
		if len(what) > 0 {
			y++
		}
		z := u.zone("link", func() { u.browse(a.Links[0].URL) })
		ink := p.Mut
		if u.hot(z) {
			ink = p.Run
		}
		g.Text(0, y, "↗ ", ink, look{Zn: z})
		g.Text(2, y, cut(shortURL(a.Links[0].URL), w-2), ink, look{At: under, Zn: z})
		y++
	}
	if len(talk) > 0 {
		y++
		u.drawTalk(g, 0, y, talk, bg)
		y += len(talk)
	}
	if y > head+1 {
		y++
	}
	if o.putOff {
		g.Text(0, y, u.words.T("offUntil"), p.Ink, look{At: bold})
		if !u.narrow {
			g.Right(w, y, "esc", p.Faint, look{})
		}
		y += 2
	}
	if len(list) > 0 {
		y += u.options(g, 0, y, w, list, pad, most, o.press, seen, bg) + 1
	}
	in := u.answerField(a, fieldBg, bg, pad)
	y += u.input(g, 0, y, w, in)
	if in.on && u.field.String() == "" {
		u.drawChips(g, 0, y, w, a)
	}
	return g, y + 1
}

// shortURL is a link without what every link has.
func shortURL(s string) string {
	s = cell.Clean(s)
	for _, p := range []string{"https://", "http://"} {
		s = strings.TrimPrefix(s, p)
	}
	return strings.TrimSuffix(s, "/")
}

// frame is the border of a decision: who asks on the left, how long it has
// waited on the right.
func (u *ui) frame(a *model.Ask) box {
	p, w, now := u.p, u.words, u.now().Unix()
	b := box{bg: p.Panel, line: p.BYou, mark: "◆", markInk: p.You, title: a.Agent}
	if a.Name != "" && a.Name != a.Agent && a.Name != a.Question {
		b.title += " · " + a.Name
	}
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
	if a.Since > 0 {
		b.short = w.Span(now - a.Since)
		b.right = w.T("waitsAge", "t", b.short)
	}
	if a.Due > 0 {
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
	about      string // the decision it answered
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
		word := "z"
		if u.narrow {
			word = strings.ToLower(u.words.T("undo"))
		}
		tail := "↶ " + word + " " + num(int((left+time.Second-1)/time.Second)) + "s"
		g.Text(x+1, y, "✓", p.Done, l)
		xx := g.Text(x+3, y, r.what+": ", p.Mut, l)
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
	what := r.what
	if a := u.find(r.about); a != nil && a.Answer != nil {
		if s := map[string]string{"sending": "sending", "pending": "sending", "sent": "sent", "copied": "copied"}[a.Answer.State]; s != "" {
			what = u.words.T(s)
		} else {
			return 0 // it did not arrive, and the card says so
		}
	}
	text := what + ": " + r.text
	if r.name != "" {
		text += " · " + r.name
	}
	g.Text(x+1, y, "✓", p.Faint, look{})
	g.Text(x+3, y, cut(text, w-4), p.Faint, look{})
	return 2
}
