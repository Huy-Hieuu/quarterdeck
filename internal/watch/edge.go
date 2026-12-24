package watch

import (
	"math"
	"slices"
	"strings"
	"time"
)

// The borders of the wide screen can be moved: with the pointer, or with keys.
const (
	edgeMain  = "main"  // the decision and the right column
	edgeTeam  = "team"  // Team and Quota
	edgeQuota = "quota" // Quota and Dates
	edgeQueue = "queue" // the decision and "Up next"
)

// The smallest sizes, borders included.
const (
	leastLeft  = 46
	leastRight = 30
	leastTeam  = 5
	leastQuota = 4
	leastDates = 5
	leastQueue = 2
)

const twice = 450 * time.Millisecond // two taps are one double click

// split is where the panels of the wide screen stand.
type split struct {
	left        int // columns of the decision
	shut        bool
	team, quota int // rows
	queue       int // rows of "Up next" with its line, 0 when it is empty
	most        int // rows it may take
}

// grab is a border under the pressed button.
type grab struct {
	edge  string
	x, y  int // the last cell of the pointer
	off   int // from the border to that cell
	from  split
	moved bool
}

func share(v float64, of int) int { return int(math.Round(v * float64(of))) }

func within(v, least, most int) int { return max(least, min(v, most)) }

// usual is the split without any border moved.
func (u *ui) usual(w, h int) split {
	s := split{left: min(max(w*58/100, 64), 96)}
	agents, room := len(u.snap.Agents), h-2
	s.team = max(6, min(15, agents*2+5))
	s.quota = max(5, min(8, len(u.snap.Accounts)+3))
	if agents > 5 {
		s.team = max(s.team, min(agents*2+5, room-s.quota-9))
	}
	s.team = min(s.team, room-leastQuota-leastDates)
	s.quota = min(s.quota, room-s.team-leastDates)
	u.below(&s, room, 0)
	return s
}

// below gives "Up next" its rows: a share of the room, or as many as it needs.
// The question, every choice and a box to write in stay on the screen.
func (u *ui) below(s *split, room int, part float64) {
	o := u.opening()
	n := u.queueLen(o)
	if n == 0 || o.ask == nil {
		return
	}
	w, list := s.left-4, u.optionsOf(o.ask, o.putOff)
	card := 2 + len(fold(o.ask.Question, w, 4)) + 1 + 3 + 3
	if len(list) > 0 {
		card += optionsHeight(w, list, false, 0) + 1
	}
	s.most = max(leastQueue, room-2-card)
	s.queue = min(n, max(4, room-26)) + 1 // a tall screen shows more of them
	if part > 0 {
		s.queue = share(part, room)
	}
	s.queue = within(s.queue, leastQueue, s.most)
}

// split puts the borders where the person left them, as far as they fit.
func (u *ui) split(w, h int) split {
	s, p, room := u.usual(w, h), u.panes, h-2
	if p.Decision > 0 {
		s.left = within(share(p.Decision, w), leastLeft, w-1-leastRight)
	}
	if p.Decision == 1 {
		if s.shut = u.view == "" && !u.pane; s.shut {
			s.left = w - 1
		} else { // a page needs its place
			s.left = u.usual(w, h).left
		}
	}
	end := s.team + s.quota
	if p.Team > 0 {
		s.team = within(share(p.Team, room), leastTeam, room-leastQuota-leastDates)
	}
	if p.Quota > 0 {
		end = share(p.Quota, room)
	} else {
		end = s.team + s.quota
	}
	s.quota = within(end-s.team, leastQuota, room-leastDates-s.team)
	u.below(&s, room, p.Queue)
	return s
}

// edges are the borders on the screen now.
func (u *ui) edges() []string {
	if u.wideW == 0 {
		return nil
	}
	out := []string{edgeMain}
	if u.view == "" && !u.at.shut {
		out = append(out, edgeTeam, edgeQuota)
	}
	if u.at.most > 0 {
		out = append(out, edgeQueue)
	}
	return out
}

// place is where a border stands: a column, or a row.
func (s split) place(edge string, h int) int {
	switch edge {
	case edgeMain:
		return s.left
	case edgeTeam:
		return s.team
	case edgeQuota:
		return s.team + s.quota
	}
	return h - 2 - s.queue
}

// moveEdge puts a border at a column or a row, or as near as it may stand. The
// next border gives way when it is in the way; from says where it stood.
func (u *ui) moveEdge(edge string, to int, from split) {
	w, room := u.wideW, u.wideH-2
	defer func() { u.at = u.split(u.wideW, u.wideH) }() // the next key may come before the next picture
	switch edge {
	case edgeMain:
		if w-1-to < leastRight/2 && u.typing != "date" {
			u.panes.Decision = 1
			if u.view != "" || u.pane {
				u.show("")
			}
			return
		}
		u.panes.Decision = float64(within(to, leastLeft, w-1-leastRight)) / float64(w)
	case edgeTeam:
		team := within(to, leastTeam, room-leastQuota-leastDates)
		end := within(from.team+from.quota, team+leastQuota, room-leastDates)
		u.panes.Team, u.panes.Quota = float64(team)/float64(room), float64(end)/float64(room)
	case edgeQuota:
		end := within(to, leastTeam+leastQuota, room-leastDates)
		team := min(from.team, end-leastQuota)
		u.panes.Team, u.panes.Quota = float64(team)/float64(room), float64(end)/float64(room)
	case edgeQueue:
		u.panes.Queue = float64(within(room-to, leastQueue, from.most)) / float64(room)
	}
}

func (u *ui) resetEdge(edge string) {
	switch edge {
	case edgeMain:
		u.panes.Decision = 0
	case edgeTeam:
		u.panes.Team = 0
	case edgeQuota:
		u.panes.Quota = 0
	case edgeQueue:
		u.panes.Queue = 0
	}
	u.at = u.split(u.wideW, u.wideH)
	u.keepPanes()
}

// keepPanes is only for comfort: without it the next start looks as usual.
func (u *ui) keepPanes() { u.opt.File.SavePanes(u.panes) }

// ---- drawing

// lights reports whether a border is a heavy line now: the pointer is on it, it
// moves, or a key named it.
func (u *ui) lights(edge string) bool {
	return u.hover == "edge:"+edge || u.grab.edge == edge && u.grab.moved || u.named(edge)
}

func (u *ui) named(edge string) bool {
	return u.lit == edge && u.toast != "" && u.toast == u.litToast
}

// border marks the cells where an edge can be taken: its lines and the blank
// cells beside them. A title keeps its own click, and so does what the card
// has there.
func (u *ui) border(g *grid, edge string, x, y, w, h int) {
	z := u.zone("edge:"+edge, func() { u.tapEdge(edge) })
	for j := y; j < y+h; j++ {
		for i := x; i < x+w; i++ {
			ch, under := g.At(i, j)
			if ch == " " && under == 0 || ch != "" && strings.Contains("─│├┤╭╮╰╯", ch) && (under == 0 || edge != edgeQueue) {
				g.Zone(i, j, 1, 1, z)
			}
		}
	}
}

// heavy draws a border that can be moved, or moves, with the ways it can go.
func (u *ui) heavy(g *grid, x, y, w, h int) {
	line, back, on := "━", "▴", "▾"
	cx, cy, bx, by := x+w/2, y, x+w/2+1, y
	if w == 1 {
		line, back, on = "┃", "◂", "▸"
		cx, cy, bx, by = x-1, y+h/2, x+1, y+h/2
	}
	for j := y; j < y+h; j++ {
		for i := x; i < x+w; i++ {
			if ch, _ := g.At(i, j); ch == "─" || ch == " " && w == 1 {
				g.Ink(i, j, line, u.p.Run)
			}
		}
	}
	g.Ink(cx, cy, back, u.p.Run)
	g.Ink(bx, by, on, u.p.Run)
}

// borders comes after the panels.
func (u *ui) borders(g *grid) {
	s, w, h := u.at, u.wideW, u.wideH
	if s.shut { // the way back
		z := u.zone("edge:"+edgeMain, func() { u.tapEdge(edgeMain) })
		g.Zone(w-2, 1, 2, h-2, z)
		ink := u.p.Mut
		if u.lights(edgeMain) {
			ink = u.p.Run
			for j := 1; j < h-1; j++ {
				g.Ink(w-1, j, "┃", ink)
			}
		}
		g.Ink(w-1, h/2, "◂", ink)
	}
	for _, e := range u.edges() {
		x, y, w, h := s.left+2, s.place(e, h), w-s.left-3, 1
		switch {
		case e == edgeMain && s.shut:
			continue
		case e == edgeMain:
			x, y, w, h = s.left, 1, 1, u.wideH-2
			u.border(g, e, x-1, y, 3, h)
		case e == edgeQueue:
			x, w = 1, s.left-2
			u.border(g, e, x, y-1, w, 2)
		default:
			u.border(g, e, x, y, w, 2)
		}
		if u.lights(e) {
			u.heavy(g, x, y, w, h)
		}
	}
}

// ---- the pointer

// edgeAt finds the border at a cell, also under a title, which can be pulled too.
func (u *ui) edgeAt(at zone, x, y int) string {
	if e, ok := strings.CutPrefix(at.name, "edge:"); ok {
		return e
	}
	if u.help {
		return ""
	}
	for _, e := range u.edges() {
		if e != edgeMain && e != edgeQueue && x > u.at.left+1 && x < u.wideW-1 && y == u.at.place(e, u.wideH)+1 {
			return e
		}
	}
	return ""
}

func (u *ui) takeEdge(at zone, x, y int) {
	u.dropEdge()
	e := u.edgeAt(at, x, y)
	if e == "" {
		return
	}
	u.grab = grab{edge: e, x: x, y: y, from: u.at}
	if u.grab.off = y - u.at.place(e, u.wideH); e == edgeMain {
		u.grab.off = x - u.at.left
	}
}

// pull moves the border that was taken to the pointer.
func (u *ui) pull(x, y int) bool {
	k := &u.grab
	if u.wideW == 0 || x == k.x && y == k.y {
		return false
	}
	k.x, k.y, k.moved = x, y, true
	to := y - k.off
	if k.edge == edgeMain {
		to = x - k.off
	}
	u.moveEdge(k.edge, to, k.from)
	return true
}

// dropEdge lets the border go where it is. It reports whether it was moved.
func (u *ui) dropEdge() bool {
	moved := u.grab.moved
	u.grab = grab{}
	if moved {
		u.tapped = ""
		u.keepPanes()
	}
	return moved
}

func (u *ui) tapEdge(edge string) {
	if u.tapped == edge && u.now().Sub(u.tappedAt) < twice {
		u.tapped = ""
		u.resetEdge(edge)
		return
	}
	u.tapped, u.tappedAt = edge, u.now()
}

// ---- the keys

// nextEdge picks the border that the keys move.
func (u *ui) nextEdge() {
	list := u.edges()
	if len(list) == 0 {
		return
	}
	i := 0
	for j, e := range list {
		if e == u.edge {
			if i = j; u.named(e) {
				i = (j + 1) % len(list)
			}
		}
	}
	u.edge = list[i]
	u.light(u.edge)
}

// light names a border and shows it for a moment.
func (u *ui) light(edge string) {
	t := u.words.T
	name := map[string]string{edgeMain: t("decisions") + " │ " + t("fleet"), edgeTeam: t("fleet") + " │ " + t("quotaName"),
		edgeQuota: t("quotaName") + " │ " + t("dates"), edgeQueue: t("decisions") + " │ " + t("queue")}[edge]
	u.say(t("edge")+": "+name+" · < >", noteFor)
	u.lit, u.litToast = edge, u.toast
}

// nudge moves the picked border one step. On its way it stops at the usual place.
func (u *ui) nudge(by int) {
	if u.wideW == 0 {
		return
	}
	if !slices.Contains(u.edges(), u.edge) {
		u.edge = edgeMain
	}
	h := u.wideH
	usual := u.usual(u.wideW, h)
	is, home := u.at.place(u.edge, h), usual.place(u.edge, h)
	switch {
	case u.edge != edgeMain:
	case u.at.shut && by < 0:
		is = u.wideW - 1 - leastRight + 4 // it opens at its smallest
	case by > 0 && is >= u.wideW-1-leastRight:
		is = u.wideW
	}
	if u.edge == edgeMain {
		by *= 4
	}
	to := is + by
	if is < home && to >= home || is > home && to <= home {
		u.resetEdge(u.edge)
	} else {
		u.moveEdge(u.edge, to, u.at)
		u.keepPanes()
	}
	u.light(u.edge)
}
