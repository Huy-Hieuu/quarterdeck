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
		z := u.zone("chip:"+num(i), func() { u.tell(a, c) })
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
	name string // of its zone, when a press does something
	key  string // the key that does the same, at the start of the text
	do   func()
}

// talk is what was said about a decision, w cells wide.
func (u *ui) talk(a *model.Ask, w int) (out []line) {
	p, t := u.p, u.words.T
	put := func(first, s string, l line) {
		for i, row := range fold(s, w-2, 0) {
			if i > 0 {
				first = "  "
			}
			l.text = first + row
			out = append(out, l)
		}
	}
	// An answer of the agents stands where the talk was when it came.
	came := map[int][]int{}
	for i, x := range a.Thread {
		if x.Team != "" {
			at := i
			for at+1 < len(a.Thread) && a.Thread[at+1].At <= x.TeamAt {
				at++
			}
			came[at] = append(came[at], i)
		}
	}
	for i, x := range a.Thread {
		last := i == len(a.Thread)-1
		if i > 0 {
			out = append(out, line{})
		}
		put("› ", x.Q, line{ink: p.Ink, at: bold})
		from := len(out)
		switch {
		case x.Wait:
			dots := 2
			if m, ok := u.moves[thinking]; ok {
				dots = int(u.now().Sub(m.at)*time.Duration(m.fps)/time.Second) % 3
			}
			put("  ", t("thinking")+" "+strings.Repeat("·", dots+1), line{ink: p.Mut})
		case x.Err != "" && x.Passed(): // the agents have it
		case x.Err == "off": // nobody answers here, and that is not a mistake
			if last {
				put("  ", u.words.Err["off"], line{ink: p.Faint})
			}
		case x.Err != "":
			s, ok := u.words.Err[x.Err]
			if !ok {
				s = u.words.Err["failed"]
			}
			l := line{ink: p.Bad}
			if last {
				s += " ↻ " + t("sendAgain")
				l.name, l.do = "again", func() { u.tell(a, x.Q) }
			}
			put("  ", s, l)
		default:
			switch {
			case x.A != "":
				put("  ", x.A, line{ink: p.Ink})
			case x.Unknown:
				put("  ", t("notKnown"), line{ink: p.Mut})
			}
			if x.Src != "" {
				put("  ", t("per")+" "+x.Src, line{ink: p.Mut})
			}
		}
		if x.Team == "" && !x.Wait {
			s, l := u.words.Passing[x.On], line{ink: p.Mut}
			if x.On == "failed" {
				l.ink = p.Bad
			}
			if last && u.canForward(&x) {
				if x.On == "failed" {
					s += " ↻ h " + t("sendAgain")
				} else {
					s, l.key = "h "+t("askTeam"), "h"
				}
				l.name, l.do = "team", func() { u.askTeam(a) }
			}
			if s != "" {
				put("  ", s, l)
			}
		}
		for _, k := range came[i] {
			x := a.Thread[k]
			if k != i { // other words stand between the question and this
				out = append(out, line{}, line{text: "› " + cut(x.Q, w-2), ink: p.Faint})
			}
			put("  ", t("fleet")+": "+x.Team, line{ink: p.Ink})
			if x.TeamSrc != "" {
				put("  ", t("per")+" "+x.TeamSrc, line{ink: p.Mut})
			}
		}
		if last && !x.Wait && u.on(revealing, a.ID) {
			n := max(1, int(u.part(revealing)*float64(len(out)-from)+.99))
			out = out[:min(len(out), from+n)]
			out[len(out)-1].fade = .55
		}
	}
	return out
}

func (u *ui) drawTalk(g *grid, x, y int, list []line, bg color) {
	for i, l := range list {
		k := look{At: l.at}
		if l.do != nil {
			k.Zn = u.zone(l.name, l.do)
			if u.hot(k.Zn) {
				k.At |= under
			}
		}
		g.Text(x, y+i, l.text, paint.Mix(l.ink, bg, l.fade), k)
		if l.key != "" {
			k.At |= bold
			g.Text(x+2, y+i, l.key, paint.Mix(u.p.You, bg, l.fade), k)
		}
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

// layout is how the rows of a card are shared.
type layout struct {
	n      int  // rows of text in the box
	framed bool // the box has its frame; without it, it is one line
	most   int  // rows of words under a choice
	pic    size
	what   []string
	link   bool
	talk   int // rows of the talk
	loss   int // what had to go for it
}

// card draws a decision on a grid of its own and returns how many rows it
// takes. h is the room; the choices are never pushed out of it.
func (u *ui) card(a *model.Ask, w, h int, o opening, bg, fieldBg color, pad bool) (*grid, int) {
	p := u.p
	g := paint.New(w, max(h, 1)+40, bg)
	final := u.final == a.ID && !o.putOff
	list := u.optionsOf(a, o.putOff)
	if final {
		list = nil
	}
	seen := -1
	if a.Pic != nil && !o.putOff && !final {
		seen = u.seenIn(a)
		if u.gone == a && o.phase == 1 && u.chosen < len(a.Pic.Choices) {
			seen = u.chosen
		}
	}
	talk := u.talk(a, w-2)
	story := u.story(a)
	box := u.boxOf(a, fieldBg, bg)
	own := !final && !o.putOff && u.dueOf(a) == nil // the row that leads to the final step
	if u.short {
		return g, u.shortCard(g, a, w, h, o, list, seen, talk, story, box, own)
	}

	y := 1
	if pad {
		y = 0
	}
	question := fold(a.Question, w, 4)
	head := y + len(question)
	chips := box.on && !final && len(box.text.text) == 0 && len(talk) == 0 && len(u.chips(a)) > 0
	l := layout{n: box.need(w), framed: true, most: 2}
	bottom := func() int {
		n := 1 // a blank row
		if len(list) > 0 {
			n += optionsHeight(w, list, pad, l.most) + 1
		}
		switch {
		case o.putOff:
			return n + 2
		case l.framed:
			n += l.n + 2
		default:
			n++
		}
		if own {
			n++
			if u.narrow {
				n += 5 // the rows that put it away, and air for a finger
			}
		}
		if chips {
			n++
		}
		if final {
			n += 2
		}
		return n
	}
	// When there is little room the box gets smaller first, then the choices
	// lose their words. Their names always stay.
	least := min(4, len(story)*2)
	if box.on { // who writes has read them, and needs to see the sentence
		least = 0
	}
	if a.Pic != nil && !o.putOff {
		least += 2
	}
	lack := func() bool { return h-head-bottom() < least }
	for l.n > boxRows && lack() {
		l.n--
	}
	if lack() {
		l.most = 1
	}
	for l.n > 1 && lack() {
		l.n--
	}
	if lack() && box.on && l.most > 0 { // the frame says where the keys go
		for l.most, l.n = 0, box.need(w); l.n > 1 && lack(); {
			l.n--
		}
	}
	if lack() {
		l.framed = false
	}
	if lack() || box.on && !pad && 1+len(talk) > h-head-1-bottom() { // who writes, reads the talk
		l.most = 0
	}
	// Rows that would only be empty do not cost the picture or the words anything.
	rows, _, _ := box.text.rows(w - 5)
	for {
		u.share(&l, a, story, len(talk), w, h-head-1-bottom(), o.putOff, pad)
		if l.n == min(max(len(rows), 1), boxGrows) || !l.framed {
			break
		}
		small := l
		small.n = 1
		n := bottom() - l.n + 1
		u.share(&small, a, story, len(talk), w, h-head-1-n, o.putOff, pad)
		if l.loss <= small.loss {
			break
		}
		l.n--
	}
	all, from := len(talk), 0
	if n := all - l.talk; n > 0 { // the wheel shows what came before
		u.talkUp = max(0, min(u.talkUp, n))
		from = n - u.talkUp
		talk = talk[from : from+l.talk]
	}

	for _, s := range question {
		g.Text(0, y, s, p.Ink, look{At: bold})
		y++
	}
	if a.Answer != nil && a.Answer.State == "failed" {
		g.Text(0, y, cut("✕ "+u.words.T("failed")+": "+a.Answer.Text, w), p.Bad, look{})
	}
	y++
	if l.pic.rows > 0 {
		u.picture(g, a, seen, bg).draw(0, y, w, a, l.pic)
		y += l.pic.rows
		if len(l.what) > 0 || l.link || len(talk) > 0 {
			y++
		}
	}
	for _, s := range l.what {
		g.Text(0, y, s, p.Mut, look{})
		y++
	}
	if l.link {
		if len(l.what) > 0 {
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
		u.thumb(g, w-1, y, len(talk), all, from)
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
		y += u.options(g, 0, y, w, list, pad, l.most, o.press, seen, bg) + 1
	}
	if o.putOff {
		return g, y
	}
	if own {
		u.finalRow(g, 0, y, w, bg)
		y++
		if u.narrow {
			u.awayRows(g, 0, y+1, w, bg)
			y += 5
		}
	}
	if l.framed {
		y += box.draw(u, g, 0, y, w, l.n)
	} else {
		y += u.input(g, 0, y, w, box.line())
	}
	if final {
		u.finalButtons(g, 0, y+1, w, bg)
		y += 2
	}
	if chips {
		u.drawChips(g, 0, y, w, a)
	}
	return g, y + 1
}

// share gives the rows between the question and the choices to the picture, the
// words, the link and the talk.
func (u *ui) share(l *layout, a *model.Ask, story []string, talk, w, room int, putOff, pad bool) {
	pic, limit := a.Pic != nil && !putOff, 0
	switch {
	case pic:
		limit = 3
	case pad:
		limit = 6
	}
	l.what, l.talk, l.pic = wrapAll(story, w, limit), 0, size{}
	l.link = len(a.Links) > 0 && !pad && talk == 0
	most, wants := len(l.what), l.link
	links := func() int {
		if l.link {
			return 2
		}
		return 0
	}
	fit := func() size { return u.fit(a, w, room-len(l.what)-1-links(), talk > 0) }
	if pic {
		l.pic = fit()
	}
	// The picture says more than the link, so the link gives way first (o still
	// opens it), and then the words get shorter.
	if pic && l.pic.rank() < 2 && talk == 0 {
		if l.link {
			l.link = false
			if n := fit(); n.rank() > l.pic.rank() {
				l.pic = n
			} else {
				l.link = true
			}
		}
		if was := l.what; l.pic.rank() < 2 && len(was) > 2 {
			l.what = wrapAll(story, w, 2)
			if n := fit(); n.rank() > l.pic.rank() {
				l.pic = n
			} else {
				l.what = was
			}
		}
	}
	free := room
	if l.pic.rows > 0 {
		free -= l.pic.rows + 1
	}
	l.link = l.link && free-2 >= len(l.what)
	free -= links()
	if talk > 0 {
		if len(l.what)+1+talk > free {
			l.what = wrapAll(story, w, 1)
		}
		l.talk = min(talk, max(2, free-len(l.what)-1))
	} else if free <= 0 {
		l.what = nil
	} else if len(l.what) > free {
		l.what = wrapAll(story, w, free)
	}
	l.loss = most - len(l.what) + talk - l.talk
	if pic {
		l.loss += 100 * (2 - l.pic.rank())
	}
	if wants && !l.link {
		l.loss++
	}
}

// shortCard is a card where a keyboard takes most of a phone, or in a low
// window: the choices are one row.
func (u *ui) shortCard(g *grid, a *model.Ask, w, h int, o opening, list []model.Option, seen int, talk []line, story []string, box answerBox, own bool) int {
	p, y := u.p, 0
	for _, s := range fold(a.Question, w, 2) {
		g.Text(0, y, s, p.Ink, look{At: bold})
		y++
	}
	if a.Pic != nil && !o.putOff {
		u.picture(g, a, seen, p.Bg).draw(0, y, w, a, size{form: "short", rows: 1})
		y++
	}
	y++
	rows, _, _ := box.text.rows(w - 5)
	n, foot, framed := 1, 3, false // the choices, a blank row, one line
	if h-y >= 7 {
		n, framed = max(1, min(len(rows), h-y-6, boxGrows)), true
		foot = n + 3
	}
	if o.putOff {
		foot = 1
	} else if own {
		foot++ // the ways out
	}
	free := max(1, h-y-foot-1)
	switch {
	case len(talk) > 0:
		talk = talk[max(0, len(talk)-free):]
		u.drawTalk(g, 0, y, talk, p.Bg)
		y += len(talk)
	case o.putOff:
		g.Text(0, y, u.words.T("offUntil"), p.Ink, look{At: bold})
		y++
	default:
		for _, s := range wrapAll(story, w, min(3, free)) {
			g.Text(0, y, s, p.Mut, look{})
			y++
		}
	}
	y = max(y+1, h-foot)
	if u.final == a.ID && !o.putOff {
		if framed {
			y += box.draw(u, g, 0, y, w, n)
		} else {
			y += u.input(g, 0, y, w, box.line()) + 1
		}
		u.finalButtons(g, 0, y, w, p.Bg)
		return y + 1
	}
	u.optionChips(g, 0, y, w, list, seen, own)
	y++
	if own {
		u.keyRow(g, 1, y, w-1, append(u.waysOut(), hint{"0", u.words.T("later0"), "later", u.toggleLater}))
		y++
	}
	switch {
	case o.putOff:
	case framed:
		y += box.draw(u, g, 0, y, w, n)
	default:
		y += 1 + u.input(g, 0, y+1, w, box.line())
	}
	return y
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
	if !strings.EqualFold(a.Name, a.Project) {
		b.title = a.Name
	}
	b.who = a.Agent + " · "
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
	leaves     bool   // it is sent when the time to take it back is over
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
