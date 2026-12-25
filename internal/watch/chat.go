package watch

import (
	"slices"
	"strings"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/paint"
	"github.com/Huy-Hieuu/quarterdeck/internal/say"
)

// A decision is a chat with the agent that owns it: one column in the middle
// of the screen. The first words are the agent's: the project, the question
// and why. Then come the picture, the choices and the talk. The box to write
// in stays at the bottom.

const (
	columnUsual = 84 // cells
	columnLeast = 60
	columnMost  = 120
	sideLeast   = 26 // of what stands beside the column
	pageWide    = 100
)

func (u *ui) columnWidth(w int) int {
	n := columnUsual
	if u.panes.Column > 0 {
		n = u.panes.Column
	}
	most := w - 4
	if w >= listFrom { // the list and the team keep their room
		most = w - 8 - listLeast - sideLeast
	}
	return max(columnLeast, min(n, columnMost, most))
}

// widen makes the column wider or narrower and keeps that for the next start.
func (u *ui) widen(by int) {
	if u.narrow || u.shown == nil {
		return
	}
	w := u.shown.W
	is := u.columnWidth(w)
	u.panes.Column = max(columnLeast, min(is+by*4, columnMost, w-4))
	if (is < columnUsual) != (u.panes.Column < columnUsual) || u.panes.Column == columnUsual {
		u.panes.Column = 0 // on its way it stops at the usual width
	}
	u.opt.File.SavePanes(u.panes) // without it the next start looks as usual
	u.say(u.words.T("columnIs", "n", num(u.columnWidth(w)))+" · < >", noteFor)
}

// talkColumn draws the open decision in the middle of the screen.
func (u *ui) talkColumn(g *grid, x, y, w, h int) {
	if !u.receiptHere() {
		n := u.drawReceipt(g, x-1, y, w+2)
		y, h = y+n, h-n
	}
	o := u.opening()
	if next := h >= 14 && u.nextLine(g, x, y+h-1, w, o); next {
		h--
	}
	if o.ask == nil {
		u.calm(g, x, y+max(1, min(h/3, 8)), w)
		if u.opt.Agent != nil && h >= 12 { // nothing to decide: the box is the agent's
			top := y + max(1, min(h/3, 8)) + 5
			u.askPane(g, x-1, top, w+2, y+h-top)
		}
		return
	}
	a, p, t := o.ask, u.p, u.words.T
	final := u.final == a.ID && !o.putOff
	list := u.optionsOf(a, o.putOff)
	if final {
		list = nil
	}
	seen := -1
	if pictured(a) && !o.putOff && !final {
		seen = u.seenIn(a)
		if u.gone == a && o.phase == 1 && u.chosen < len(a.Options) {
			seen = u.chosen
		}
	}
	own := !final && !o.putOff && u.dueOf(a) == nil && !a.Unread

	// The foot: the box and what belongs to it.
	bottom := y + h
	if final && h > 6 {
		u.finalButtons(g, x, bottom-1, w, p.Bg)
		bottom -= 2
		if h < 16 {
			bottom++
		}
	}
	if !o.putOff {
		box := u.boxOf(a, p.Panel, p.Bg)
		if h >= 11 {
			rows, _, _ := box.text.rows(w - 5)
			n := max(1, min(len(rows), boxGrows, (h-6)/2))
			bottom -= n + 2
			box.draw(u, g, x, bottom, w, n)
		} else {
			bottom--
			u.input(g, x, bottom, w, box.line())
		}
		if box.on && !final && len(box.text.text) == 0 && len(a.Thread) == 0 && h >= 11 && len(u.chips(a)) > 0 {
			bottom--
			u.drawChips(g, x+2, bottom, w-2, a)
		}
	}

	all, from, to := u.column0(a, w, 1<<10, o, list, seen, own)
	tall := to + 2
	if final { // the choices are gone for now, and the picture stays as it was
		tall += u.optionsHeight(w, a.Options, u.narrow, 2) + 1
	}
	if a.Flows() && tall > h-4 { // whether the box has grown or not
		all, from, to = u.column0(a, w, 0, o, list, seen, own)
	}
	total := 0
	for _, k := range all {
		total += k.rows
	}
	room := max(0, bottom-y)
	at := 0
	place := func() {
		most := max(0, total-room)
		switch {
		case u.stay && (u.scroll < most || len(a.Thread) == 0):
			at = min(max(u.scroll, 0), most)
		case o.putOff:
			at = min(most, max(0, to-room))
		case room < 4 && u.frame(a).lead != "": // so low that the question comes first
			at, u.stay = min(most, 2), false
		case len(a.Thread) > 0:
			at, u.stay = most, false
		}
	}
	place()
	more := false // there is a free row to say that it goes on
	if len(list) > 0 && !o.putOff && (from < at || to > at+room) && room > 2 {
		// The choices stay in reach while their own rows are not all in sight.
		u.optionChips(g, x, bottom-1, w, list, seen, own)
		bottom, room = bottom-1, room-1
		if room > 6 {
			room-- // some air
			more = true
		} else if u.short && own && room > 4 {
			u.keyRow(g, x+1, bottom-1, w-1, append(u.waysOut(), hint{"0", u.words.T("later0"), "later", u.toggleLater}))
			room--
		}
		place()
	}
	if !more && total > room && room > 6 {
		room, more = room-1, true
		place()
	}
	if o.phase == 0 || o.phase == 3 {
		u.scroll = at
	}
	d, yy := paint.New(w+2, max(room, 1), p.Bg), -at
	for _, k := range all {
		if yy+k.rows > 0 && yy < room && k.draw != nil {
			k.draw(d, yy)
		}
		yy += k.rows
	}
	switch o.phase { // the answered one goes, the next one comes
	case 0:
	case 1:
		d.Fade(0, 0, w+2, room, ease(o.part))
	default:
		d.Fade(0, 0, w+2, room, (1-o.part)*.7)
	}
	g.Blit(d, x-1, y, 0, room)
	if at > 1 && room > 6 { // what it is about stays in sight
		z := u.zone("top", func() { u.scroll, u.stay = 0, true })
		name, _ := u.project(a)
		if u.dueOf(a) != nil {
			name = t("dates")
		}
		most := 2
		if room < 12 {
			most = 1
		}
		name = cut(name, w/3)
		head := fold(name+" · "+cell.Clean(a.Question), w, most)
		g.Fill(x-1, y, w+1, len(head)+1, p.Bg, z)
		for i, s := range head {
			if i == 0 && strings.HasPrefix(s, name) {
				xx := g.Text(x, y, name, p.You, look{At: bold, Zn: z})
				g.Text(xx, y, s[len(name):], p.Ink, look{At: bold, Zn: z})
				continue
			}
			g.Text(x, y+i, s, p.Ink, look{At: bold, Zn: z})
		}
		for i := range w {
			g.Set(x+i, y+len(head), "─", p.Line, look{Zn: z})
		}
	}
	if more && at+room < total {
		g.Right(x+w, y+room, t("moreBelow"), p.Mut, look{Zn: u.zone("below", func() { u.wheel(max(room-3, 1)) })})
	}
	u.thumb(g, x+w, y, room, total, at)
}

// column0 are the parts of the chat from top to bottom, and the rows between
// which the choices stand. lanes are the rows its flows may take.
func (u *ui) column0(a *model.Ask, w, lanes int, o opening, list []model.Option, seen int, own bool) (all []piece, from, to int) {
	p, t := u.p, u.words.T
	put := func(k ...piece) { all = append(all, k...) }
	rows := func() (n int) {
		for _, k := range all {
			n += k.rows
		}
		return n
	}
	put(u.openingWords(a, w), gap(1))
	if a.Answer != nil && a.Answer.State == "failed" {
		put(u.text("✕ "+t("failed")+": "+a.Answer.Text, w, p.Bad, 0), gap(1))
	}
	if !o.putOff {
		if !a.Flows() {
			lanes = 16
		}
		if k, ok := u.drawn(a, w, lanes, seen, p.Bg); ok {
			put(k, gap(1))
		}
		if k, ok := u.facts(a, w); ok {
			put(k, gap(1))
		}
	}
	from = rows()
	if o.putOff {
		put(piece{2, func(g *grid, y int) {
			g.Text(1, y, t("offUntil"), p.Ink, look{At: bold})
			if !u.narrow {
				g.Right(w+1, y, "esc", p.Faint, look{})
			}
		}})
	}
	if len(list) > 0 {
		most := 2
		put(piece{u.optionsHeight(w, list, u.narrow, most), func(g *grid, y int) {
			u.options(g, 1, y, w, list, u.narrow, most, o.press, seen, p.Bg)
		}}, gap(1))
	}
	to = max(from, rows()-1)
	if !o.putOff && len(list) > 0 {
		_, after := u.context(a)
		for _, x := range after {
			put(u.text(x.name, w, p.Mut, bold))
			for _, s := range x.said {
				put(u.text(s, w, p.Ink, 0))
			}
			put(gap(1))
		}
	}
	if a.About != "" && !o.putOff && len(a.Links) > 0 {
		for i, l := range a.Links {
			put(piece{1, func(g *grid, y int) {
				z := u.zone("link:"+num(i), func() { u.browse(l.URL) })
				g.Text(1, y, cut("↗ "+shortURL(l.URL), w), p.Run, look{Zn: z})
			}})
		}
		put(gap(1))
	}
	switch {
	case own && u.narrow:
		put(piece{6, func(g *grid, y int) {
			u.finalRow(g, 1, y, w, p.Bg)
			u.awayRows(g, 1, y+2, w, p.Bg)
		}})
	}
	if !o.putOff {
		put(u.talk(a, w)...)
	}
	return all, from, to
}

// owner is who answers about a decision.
func (u *ui) owner(a *model.Ask) string {
	switch {
	case !u.snap.Can.Forward && u.snap.Can.Ask:
		return u.words.T("helper")
	case a.Agent == "":
		return u.words.T("fleet")
	}
	return a.Agent
}

// openingWords are the first words of the chat.
func (u *ui) openingWords(a *model.Ask, w int) piece {
	p := u.p
	f := u.frame(a)
	head := []line{}
	add := func(s string, ink color, at paint.Attr, most int) {
		for _, r := range fold(s, w-4, most) {
			head = append(head, line{text: r, ink: ink, at: at})
		}
	}
	if f.lead != "" {
		head = append(head, line{text: cut(f.lead, w-4), ink: p.You, at: bold})
	}
	add(a.Question, p.Ink, bold, 0)
	for _, s := range u.story(a) {
		add(s, p.Mut, 0, 0)
	}
	before, _ := u.context(a)
	for _, x := range before {
		head = append(head, line{}, line{text: x.name, ink: p.Mut, at: bold})
		for _, s := range x.said {
			add(s, p.Ink, 0, 0)
		}
	}
	if u.thin(a) {
		add(u.words.T("ctxThin"), p.Mut, 0, 0)
	}
	link := func() {
		if len(a.Links) > 0 && a.About == "" { // else it stands at the end
			head = append(head, line{text: cut("↗ "+shortURL(a.Links[0].URL), w-4), ink: p.Run, name: "link", do: func() { u.browse(a.Links[0].URL) }})
		}
	}
	parts := u.told(a, 2)
	answer := len(parts) // the link belongs to what was asked and answered, not to what comes after
	for i, x := range slices.Backward(parts) {
		if x.name == "" || x.old {
			answer = i
		}
	}
	for i, x := range parts {
		if i == answer {
			link()
		}
		head = append(head, line{})
		if x.name != "" {
			head = append(head, line{text: x.name, ink: p.Mut, at: bold})
		}
		for _, s := range x.said {
			switch {
			case x.old: // it was read before
				head = append(head, line{text: cut(s, w-4), ink: p.Mut, name: "past", do: u.toggleWhole})
			case x.name == "":
				add(s, p.Mut, 0, 0)
			default:
				add(s, p.Ink, 0, 0)
			}
		}
	}
	if answer == len(parts) {
		link()
	}
	words := u.bubble(head, w, w, false)
	return piece{words.rows + 1, func(g *grid, y int) {
		x := g.Text(1, y, f.mark+" ", f.markInk, look{})
		who := a.Agent
		if u.dueOf(a) != nil || who == "" {
			who = f.title
		}
		x = g.Text(x, y, cut(who, w/2), p.Mut, look{At: bold})
		right := ""
		if list := only(u.open(), a.Unread); len(list) > 1 && place(list, a.ID) >= 0 {
			right = num(place(list, a.ID)+1) + " / " + num(len(list))
		}
		if f.right != "" {
			ink := p.Faint
			if f.rightInk != 0 {
				ink = f.rightInk
			}
			g.Text(x, y, cut(" · "+f.right, w-x-wd(right)), ink, look{})
		}
		g.Right(w+1, y, right, p.Faint, look{})
		words.draw(g, y+1)
		// The topic is a quiet word beside the project.
		if f.lead != "" && f.title != "" {
			at := 3 + wd(cut(f.lead, w-4))
			bg := p.Panel
			g.Text(at, y+2-u.flat(), cut(" · "+f.title, w-at-1), p.Mut, look{Bg: bg})
		}
	}}
}

func (u *ui) flat() int {
	if u.p.Flat {
		return 1
	}
	return 0
}

// line is one row of words.
type line struct {
	text string
	ink  color
	at   paint.Attr
	name string // of its zone, when a press does something
	do   func()
}

// bubble is what somebody said: the agent on the left, the person on the right.
// It is as wide as its words, at least least. Without colours a bar stands for
// its ground.
func (u *ui) bubble(rows []line, w, least int, mine bool) piece {
	p, n := u.p, least
	for _, l := range rows {
		n = max(n, wd(l.text)+4)
	}
	n = min(n, w)
	x, bg, bar, ink := 1, p.Panel, 1, p.Mut
	if mine {
		x, bg, ink = w+1-n, paint.Mix(p.Panel, p.Run, .22), p.Run
		bar = w
	}
	air := 1
	if p.Flat {
		air = 0
	}
	return piece{len(rows) + 2*air, func(g *grid, y int) {
		for i := range n * air {
			g.Set(x+i, y, "▄", bg, look{Bg: p.Bg})
			g.Set(x+i, y+len(rows)+1, "▀", bg, look{Bg: p.Bg})
		}
		y += air
		g.Fill(x, y, n, len(rows), bg, 0)
		for i, l := range rows {
			k := look{Bg: bg, At: l.at}
			if l.do != nil {
				k.Zn = u.zone(l.name, l.do)
				if u.hot(k.Zn) {
					k.At |= under
				}
			}
			g.Text(x+2, y+i, l.text, l.ink, k)
			if p.Flat {
				g.Set(bar, y+i, "┃", ink, look{})
			}
		}
	}}
}

// talk is what was said about a decision.
func (u *ui) talk(a *model.Ask, w int) (out []piece) {
	p, t, now := u.p, u.words.T, u.now().Unix()
	most, who := w*3/4, u.owner(a)
	// What the helper did not know is no answer, and with an agent to ask
	// there is nothing to say about it.
	silent := func(x *model.Turn) bool { return x.A == "" && (!x.Unknown || u.snap.Can.Forward) }
	if u.narrow {
		most = w - 4
	}
	said := func(s string, mine bool, more ...line) piece {
		var rows []line
		for _, r := range fold(s, most-4, 0) {
			rows = append(rows, line{text: r, ink: p.Ink})
		}
		return u.bubble(append(rows, more...), w, 0, mine)
	}
	// quiet is a small line at the side of who said something.
	quiet := func(s string, ink color, mine bool, do func()) piece {
		return piece{1, func(g *grid, y int) {
			l := look{}
			if do != nil {
				l.Zn = u.zone("again", do)
				l.At = under
			}
			s := cut(s, w)
			if mine {
				g.Right(w+1, y, s, ink, l)
			} else {
				g.Text(1, y, s, ink, l)
			}
		}}
	}
	answer := func(name, s, src string, at int64, more ...line) {
		if at > 0 {
			name += " · " + u.words.When(at, now, false)
		}
		if src != "" {
			more = append(more, line{text: cut(t("per")+" "+src, most-4), ink: p.Mut})
		}
		out = append(out, gap(1), quiet(name, p.Mut, false, nil), said(s, false, more...))
	}
	// An answer stands where the talk was when it came.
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
	busy, fresh := false, 0
	for i, x := range a.Thread {
		last := i == len(a.Thread)-1
		if i == 0 || x.At-a.Thread[i-1].At > 60 || len(came[i-1]) > 0 || !silent(&a.Thread[i-1]) {
			out = append(out, gap(1))
		}
		out = append(out, said(x.Q, true))
		busy = busy || x.Busy && x.Team == ""
		state, ink, do := u.words.When(x.At, now, false), p.Faint, (func())(nil)
		word := ""
		switch {
		case x.Team != "" || x.Wait || !silent(&x):
		case x.On == "sending":
			word = t("sendingTo", "n", who)
		case x.On == "sent" && !x.Busy:
			word = t("sentTo", "n", who)
		case x.On == "failed":
			word, ink = "✕ "+t("notSentTo", "n", who), p.Bad
			if u.canForward(&x) {
				word += " ↻ " + t("sendAgain")
				do = func() { u.sendAgain(a, x.ID) }
			}
		case x.Err == "off": // nobody answers here, and that is not a mistake
			if word = u.words.Err["off"]; !last {
				word = ""
			}
		case x.Err != "":
			s, ok := u.words.Err[x.Err]
			if !ok {
				s = u.words.Err["failed"]
			}
			word, ink = s, p.Bad
			if last {
				word += " ↻ " + t("sendAgain")
				do = func() { u.tell(a, x.Q) }
			}
		}
		if word != "" {
			state = word + " · " + state
		}
		// One line for several messages in a row that are all as far.
		if last || do != nil || ink == p.Bad || len(came[i]) > 0 || !silent(&x) || a.Thread[i+1].On != x.On || a.Thread[i+1].At-x.At > 60 {
			out = append(out, quiet(state, ink, true, do))
		}
		fresh = len(out)
		if !silent(&x) {
			s := x.A
			if s == "" {
				s = t("notKnown")
			}
			answer(t("helper"), s, x.Src, 0)
		}
		if x.Wait {
			dots := 2
			if m, ok := u.moves[thinking]; ok {
				dots = int(u.now().Sub(m.at)*time.Duration(m.fps)/time.Second) % 3
			}
			out = append(out, gap(1), quiet(t("replying", "n", t("helper"))+" "+strings.Repeat("·", dots+1), p.Mut, false, nil))
		}
		for _, k := range came[i] {
			y := a.Thread[k]
			s := y.Team
			if k != i { // other words stand between the message and this
				answer(a.Agent, s, y.TeamSrc, y.TeamAt, line{text: cut("› "+cell.Clean(y.Q), most-4), ink: p.Faint})
				continue
			}
			answer(a.Agent, s, y.TeamSrc, y.TeamAt)
		}
	}
	if busy {
		out = append(out, gap(1), quiet("● "+t("replying", "n", who)+" ···", p.Run, false, nil))
	}
	if n := len(out); n > fresh && fresh > 0 && u.on(revealing, a.ID) {
		was := out[n-1]
		out[n-1].draw = func(g *grid, y int) {
			was.draw(g, y)
			g.Fade(0, y, w+2, was.rows, (1-u.part(revealing))*.7)
		}
	}
	if len(out) > 0 {
		out = append(out, gap(1))
	}
	return out
}

// nextLine says in one quiet row what waits behind the open decision. An answer
// that came for another one has the first place.
func (u *ui) nextLine(g *grid, x, y, w int, o opening) bool {
	p, t, list := u.p, u.words.T, u.open()
	rest := u.quiet()
	if u.narrow {
		rest = nil // they stand on the page of the tasks
	}
	open := u.cur
	if o.phase == 1 && u.gone != nil {
		open = u.gone.ID
	} else if o.ask != nil {
		open = o.ask.ID
	}
	at := max(place(list, open), 0)
	var after []*model.Ask
	for i := range list {
		if a := list[(at+i)%len(list)]; a.ID != open {
			after = append(after, a)
		}
	}
	if u.listed { // they stand beside it
		after = nil
	}
	if len(after)+len(rest) == 0 {
		return false
	}
	end := x + w
	for i, r := range slices.Backward(rest) {
		if end-wd(r.text) < x+w/3 && len(after) > 0 || end-wd(r.text) < x {
			continue
		}
		z := u.zone(r.zone, r.do)
		ink := p.Faint
		if u.hot(z) {
			ink = p.Mut
		}
		g.Right(end, y, r.text, ink, look{Zn: z})
		if end -= wd(r.text); i > 0 {
			end -= 3
		}
	}
	if len(after) == 0 {
		return true
	}
	if len(rest) > 0 {
		end -= 3
	}
	more := ""
	if n := len(after) - 1; n > 0 {
		more = " +" + num(n)
	}
	a, xx := after[0], x
	if i := slices.IndexFunc(after, func(a *model.Ask) bool { return a.News() }); i >= 0 {
		a = after[i]
	}
	z := u.zone("row:"+a.ID, func() { u.hop(a.ID) })
	name, _ := u.project(a)
	if u.dueOf(a) != nil {
		name = t("dates")
	}
	ink := p.Mut
	if u.hot(z) {
		ink = p.Ink
	}
	if a.News() {
		xx = g.Text(xx, y, "● ", p.Done, look{Zn: z})
		xx = g.Text(xx, y, cut(t("hasAnswered", "n", a.Agent), end-xx-wd(more)), p.Done, look{At: bold, Zn: z})
		xx = g.Text(xx, y, cut(" · "+name+" · "+a.Question, end-xx-wd(more)), ink, look{Zn: z})
	} else {
		xx = g.Text(xx, y, t("queue")+": ", p.Faint, look{Zn: z})
		xx = g.Text(xx, y, cut(name+" · "+a.Question, end-xx-wd(more)), ink, look{Zn: z})
	}
	if more != "" { // all of them are a page, which one touch opens
		zm := u.zone("more", func() { u.toggle("work") })
		mi := p.Faint
		if u.hot(zm) {
			mi = p.Ink
		}
		g.Text(xx, y, more, mi, look{Zn: zm})
	}
	if u.on(arriving, a.ID) {
		g.Fade(x, y, xx-x, 1, (1-u.part(arriving))*.9)
	}
	return true
}

// side is what stands beside the column when the screen has the room: the
// team, the quota and the dates, in plain rows.
func (u *ui) side(g *grid, x, y, w, h int) {
	p, t, now, end := u.p, u.words.T, u.now().Unix(), y+h
	head := func(zone, key, word, right string, ink color, do func()) {
		z := u.zone(zone, do)
		wi := p.Mut
		if u.hot(z) {
			wi = p.Ink
		}
		g.Zone(x, y, w, 1, z)
		at := g.Text(x, y, key+" ", p.Key, look{At: bold})
		at = g.Text(at, y, word, wi, look{At: bold})
		g.Right(x+w, y, cut(right, x+w-at-1), ink, look{})
		y++
	}
	run, bad := 0, 0
	for _, a := range u.snap.Agents {
		switch a.State {
		case model.Run:
			run++
		case model.Bad:
			bad++
		}
	}
	if len(u.snap.Agents) > 0 && y+3 < end {
		right, ink := num(run)+" "+t("working"), p.Mut
		if bad > 0 {
			right, ink = num(bad)+" "+t("stuck"), p.Bad
		}
		head("crew", "a", t("fleet"), right, ink, u.toFleet)
		for i, a := range u.snap.Agents {
			if y+1 >= end || i == 7 {
				g.Text(x+2, y, u.words.T("moreAgents", "n", num(len(u.snap.Agents)-i)), p.Faint, look{})
				y++
				break
			}
			mark, ink := u.signOf(a.State)
			if a.State == model.Run {
				ink = u.breathInk(p.Bg)
			}
			g.Text(x, y, mark, ink, look{})
			at, right := g.Text(x+2, y, cut(a.Name, w/2), p.Mut, look{}), x+w
			if s := cut(u.accountOf(a.Name, a.Task), 12); s != "" {
				g.Right(right, y, s, p.Mut, look{})
				right -= wd(s) + 1
			}
			if k := u.task(a.Task); k != nil {
				g.Text(at, y, cut(" "+k.Name, right-at), p.Faint, look{})
			}
			y++
		}
		y++
	}
	if len(u.snap.Accounts) > 0 && y+3 < end {
		down, _ := u.quotaDown()
		right := ""
		if down {
			right = t("unknown")
		}
		y = u.sideQuota(g, x, y, w, end, down, func(names string) {
			if right == "" {
				right = names
			}
			head("quota", "q", t("quotaName"), right, p.Mut, func() { u.toggle("quota") })
		})
		for _, s := range fold(u.words.Ending(u.snap.Accounts, now, w), w, 2) {
			if s != "" && y+1 < end {
				g.Text(x, y, s, p.You, look{At: bold})
				y++
			}
		}
		y++
	}
	if y+2 >= end {
		return
	}
	head("next", "d", t("dates"), "", p.Mut, func() { u.toggle("dates") })
	n := 0
	for _, d := range u.dates() {
		if d.When == 0 || d.Timed && d.When < now || say.DayOf(d.When, now) < 0 {
			continue
		}
		if n++; n > 4 || y >= end {
			break
		}
		when, ink := u.dayWord(&d), p.Faint
		if say.DayOf(d.When, now) == 0 {
			ink = p.Vio
			if d.Timed {
				when = say.HM(d.When)
			}
		}
		at := g.Text(x, y, cut(when, 9), ink, look{})
		g.Text(max(at+1, x+10), y, cut(d.Title, x+w-max(at+1, x+10)), p.Mut, look{})
		y++
	}
	if n == 0 {
		g.Text(x, y, cut(t("noNext"), w), p.Faint, look{})
	}
}

// sideQuota has a row for each limit when there is room for that and for the
// dates below, else both numbers in the row of the account. title draws the
// row above, with the names of the columns when there are any.
func (u *ui) sideQuota(g *grid, x, y, w, end int, down bool, title func(names string)) int {
	p, t, list := u.p, u.words.T, u.accounts(6)
	rows, odd := 1, false
	for i := range list {
		rows++
		for k, l := range say.Limits(&list[i]) {
			if l != nil && !down {
				rows, odd = rows+1, odd || k == 2
			}
		}
	}
	tall, columns := y+rows+8 <= end, u.limitRows(w)
	airy := y+rows+len(list)+8 <= end // one empty row between two accounts
	// The columns of the short form, from the right edge.
	keys, edges, edge, names := []string{"week", "session"}, []int{}, w, ""
	if odd {
		keys = append(keys, "other")
	}
	for _, k := range keys {
		name := t("limit:" + k)
		n := max(4, wd(name))
		names = strings.Repeat(" ", n-wd(name)) + name + "  " + names
		edges, edge = append(edges, edge), edge-n-2
	}
	if names = strings.TrimSpace(names); tall {
		names = ""
	}
	title(names)
	y++
	for i := range list {
		a := &list[i]
		if y+1 >= end {
			break
		}
		limits, room := say.Limits(a), w
		right := func(s string, ink color, at paint.Attr) {
			g.Right(x+room, y, s, ink, look{At: at})
			room -= wd(s) + 1
		}
		switch {
		case a.NoLogin:
			right(t("loginGone"), p.You, 0)
		case down || !a.Known:
			right("?", p.Mut, 0)
		case !tall:
			for k, key := range keys {
				for _, l := range limits {
					if l != nil && l.Key == key {
						s, ink, at := u.limitValue(a, l)
						if !l.Tight {
							ink, at = p.Mut, 0
						}
						g.Right(x+edges[k], y, s, ink, look{At: at})
					}
				}
			}
			room = edges[len(edges)-1] - 5
		}
		name := p.Mut
		if tall {
			name = p.Ink
		}
		at := g.Text(x, y, cut(a.Name, room), name, look{})
		if a.Expiring > 0 && !a.NoLogin {
			ink, strong := u.resetInk(a)
			if ink == p.Mut {
				ink = p.Faint
			}
			day := " " + u.sign.saved + " " + u.words.Day(a.Expires)
			for _, d := range []string{day + " " + say.HM(a.Expires), day} {
				if at-x+wd(d) > room {
					continue
				}
				if tall {
					at = x + room - wd(d)
				}
				g.Text(at, y, d, ink, look{At: strong})
				break
			}
		}
		y++
		if tall && !down {
			for _, l := range limits {
				if l != nil {
					u.limit(g, x, y, columns, a, l)
					y++
				}
			}
		}
		if airy && i < len(list)-1 {
			y++
		}
	}
	return y
}
