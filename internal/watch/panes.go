package watch

// The wide screen has three parts: the list of what goes on, the middle where
// one thing is read and answered, and the side with the team. The middle takes
// what the two others leave. An edge can be dragged, and a press on it folds
// its side away.

import "github.com/Huy-Hieuu/quarterdeck/internal/state"

const (
	listLeast = 26
	listMost  = 64
	sideLeast = 26
	sideMost  = 56
	midLeast  = 84  // cells of the middle: a decision is read in full there; with less a side goes
	midBare   = 72  // the same without matters: the list is then the only place that shows all that waits
	midMost   = 124 // a line longer than this is hard to read
	foldAt    = 12  // a side that is dragged narrower than this folds away
	listRoomy = 44  // on a screen with room to spare the sides grow to these and no more:
	sideRoomy = 50  // wider, their short rows only move apart
)

// places is where the three parts stand. A width of 0 is a part that is not there.
type places struct {
	lx, lw       int // the list
	mx, mw       int // the room of the middle
	cx, cw       int // what is drawn in it
	sx, sw       int // the side
	lgrip, sgrip int // the columns of the two edges, -1 where there is none
}

// usual are the widths of the two sides when the person chose none.
func usual(W int) (list, side int) {
	return max(28, min(W*18/100, 40)), max(28, min(W*20/100, 46))
}

// sideOff reports that the side is folded away: by hand, or beside matters as
// long as nobody asked for it, because the questions need no company.
func (u *ui) sideOff() bool {
	return u.panes.NoSide || u.panes.Side == 0 && !u.panes.WithSide && len(u.matters()) > 0
}

// lay finds the places for a screen of W columns. What the person chose
// counts as long as the middle keeps its room: else the sides give way, the
// right one first. On a screen with more room than the middle can use the
// sides grow a little, and the rest is air on both sides of the middle.
func (u *ui) lay(W int) places {
	if u.alone() {
		cw := min(W-2, firstWide+2)
		return places{lgrip: -1, sgrip: -1, mx: 1, mw: W - 2, cx: (W - cw) / 2, cw: cw}
	}
	lw, sw := usual(W)
	if u.panes.List > 0 {
		lw = u.panes.List
	}
	if u.panes.Side > 0 {
		sw = u.panes.Side
	}
	lw, sw = max(listLeast, min(lw, listMost)), max(sideLeast, min(sw, sideMost))
	if u.panes.NoList {
		lw = 0
	}
	noSide := u.sideOff()
	if noSide {
		sw = 0
	}
	left := func() int { // the cells a side takes, with its edge
		switch {
		case lw > 0:
			return lw + 5
		case u.panes.NoList:
			return 3
		}
		return 1
	}
	right := func() int {
		switch {
		case sw > 0:
			return sw + 4
		case noSide:
			return 3
		}
		return 1
	}
	least := midLeast
	if len(u.matters()) == 0 {
		least = midBare
	}
	short := func() int { return least - (W - left() - right()) }
	wanted := lw
	if n := short(); n > 0 && sw > 0 {
		sw = max(sideLeast, sw-n)
	}
	if n := short(); n > 0 && lw > 0 {
		lw = max(listLeast, lw-n)
	}
	if short() > 0 && sw > 0 { // the side goes, and the list has what it wanted as far as that fits
		sw, lw = 0, wanted
		if n := short(); n > 0 && lw > 0 {
			lw = max(listLeast, lw-n)
		}
	}
	if short() > 0 {
		lw = 0
	}
	if spare := W - left() - right() - midMost; spare > 0 { // the right side first: its rows are the ones that are cut
		if u.panes.Side == 0 && sw > 0 {
			n := max(0, min(spare, sideRoomy-sw))
			sw, spare = sw+n, spare-n
		}
		if u.panes.List == 0 && lw > 0 {
			lw += max(0, min(spare, listRoomy-lw))
		}
	}
	l := places{lgrip: -1, sgrip: -1, lw: lw, sw: sw}
	l.mx = left()
	l.mw = W - l.mx - right()
	if lw > 0 {
		l.lx, l.lgrip = 2, lw+3
	} else if u.panes.NoList {
		l.lgrip = 1
	}
	if sw > 0 {
		l.sx, l.sgrip = W-1-sw, W-3-sw
	} else if noSide {
		l.sgrip = W - 2
	}
	l.cw = min(l.mw, midMost)
	l.cx = l.mx + (l.mw-l.cw)/2
	return l
}

// middleOf is the middle from edge to edge, without the edges: the first
// column, and the one after the last.
func (u *ui) middleOf(W int) (from, to int) {
	if u.narrow {
		return 0, W
	}
	l := u.lay(W)
	if to = W; l.sgrip >= 0 {
		to = l.sgrip
	}
	return l.lgrip + 1, to
}

// grips draws the two edges. They say that they can be taken: a short strong
// piece in the middle, and all of it under the pointer.
func (u *ui) grips(g *grid, l places, y, h int) {
	p := u.p
	edge := func(name string, x int, folded bool, open string) {
		if x < 0 {
			return
		}
		z := u.zone("grip:"+name, nil)
		held := u.hot(z) || u.grip == name || u.sizing == name
		mid := y + h/2
		for j := y; j < y+h; j++ {
			ch, ink := "│", p.Line
			if j >= mid-1 && j <= mid+1 {
				ch, ink = "┃", p.Line2
			}
			if held {
				ch, ink = "┃", p.Key
			}
			if folded && j >= mid-1 && j <= mid+1 { // a folded side shows which way it opens
				ch = open
				if !held {
					ink = p.Key
				}
			}
			g.Set(x, j, ch, ink, look{Zn: z})
		}
		g.Zone(x-1, y, 3, h, z) // a cell on each side: the edge is easy to take
	}
	edge("list", l.lgrip, l.lw == 0, "›")
	edge("side", l.sgrip, l.sw == 0, "‹")
}

// dragTo moves the edge that is held to column x.
func (u *ui) dragTo(x int) bool {
	if u.shown == nil {
		return false
	}
	W := u.shown.W
	was := u.panes
	switch u.grip {
	case "list":
		want := x - 3
		if u.panes.NoList = want < foldAt; !u.panes.NoList {
			u.panes.List = max(listLeast, min(want, listMost))
			if l := u.lay(W); l.lw > 0 { // the middle keeps its room
				u.panes.List = l.lw
			} else {
				u.panes = was
			}
		}
	case "side":
		want := W - 3 - x
		if u.panes.NoSide = want < foldAt; !u.panes.NoSide {
			u.panes.Side = max(sideLeast, min(want, sideMost))
			if l := u.lay(W); l.sw > 0 {
				u.panes.Side = l.sw
			} else {
				u.panes = was
			}
		}
	}
	u.dragged = true
	// An edge that does not follow the hand says why.
	if u.grip == "list" && !u.panes.NoList && u.panes.List != x-3 || u.grip == "side" && !u.panes.NoSide && u.panes.Side != W-3-x {
		u.hush(u.words.T("paneEdge"))
		return true
	}
	return u.panes != was
}

// foldPart folds a side away, or brings it back.
func (u *ui) foldPart(name string) {
	if !u.paned() {
		return
	}
	switch name {
	case "list":
		u.panes.NoList = !u.panes.NoList
	case "side":
		show := u.sideOff()
		u.panes.NoSide, u.panes.WithSide = !show, show
	}
	l := u.lay(u.shown.W)
	if name == "list" && !u.panes.NoList && l.lw == 0 || name == "side" && !u.panes.NoSide && l.sw == 0 {
		u.say(u.words.T("paneNoRoom"), toastFor)
	}
	u.opt.File.SavePanes(u.panes) // without it the next start looks as usual
}

// paned reports that the three parts are on the screen now.
func (u *ui) paned() bool {
	return !u.narrow && u.shown != nil && (u.view == "" || u.view == "matter" && !u.alone())
}

// widen gives the middle more room, or less: the two sides share the change.
// After it the arrow keys move one edge, see sizeKey.
func (u *ui) widen(by int) {
	if !u.paned() {
		return
	}
	W := u.shown.W
	l := u.lay(W)
	if u.sizing == "" { // Esc brings back what was before the first step
		u.sizeWas = u.panes
	}
	lw, sw := max(listLeast, min(l.lw-2*by, listMost)), max(sideLeast, min(l.sw-2*by, sideMost))
	if l.lw > 0 && l.sw > 0 { // a side that is at its end leaves its half to the other one: a step is a step
		if got := l.lw - lw; got != 2*by {
			sw = max(sideLeast, min(sw-(2*by-got), sideMost))
		} else if got := l.sw - sw; got != 2*by {
			lw = max(listLeast, min(lw-(2*by-got), listMost))
		}
	}
	if l.lw > 0 {
		u.panes.List = lw
	}
	if l.sw > 0 {
		u.panes.Side = sw
	}
	if now := u.lay(W); now.lw > 0 && now.sw > 0 || l.sw == 0 || l.lw == 0 { // what is kept is what is shown
		if now.lw > 0 {
			u.panes.List = now.lw
		}
		if now.sw > 0 {
			u.panes.Side = now.sw
		}
	} else { // the side would go: it stays as it was
		u.panes.List, u.panes.Side = l.lw, l.sw
	}
	if now := u.lay(W); now.lw == l.lw && now.sw == l.sw { // nothing moved
		u.hush(u.words.T("paneEdge"))
	}
	u.opt.File.SavePanes(u.panes)
	if u.sizing == "" {
		u.sizing = "list"
		if u.lay(W).lw == 0 {
			u.sizing = "side"
		}
	}
}

// sizeKey takes a key while the edges are moved with the keyboard: the arrows
// move the one that is lit, Tab takes the other one, 0 gives both sides their
// usual width. Any other key ends it and is a key again.
func (u *ui) sizeKey(name string, r rune) bool {
	if !u.paned() {
		u.sizing = ""
		return false
	}
	W := u.shown.W
	l := u.lay(W)
	move := func(by int) {
		was := u.panes
		switch u.sizing {
		case "list":
			if l.lw == 0 {
				return
			}
			u.panes.List = max(listLeast, min(l.lw+by, listMost))
			if now := u.lay(W); now.lw != u.panes.List || now.sw != l.sw { // the middle keeps its room, and the other side its width
				u.panes = was
			}
		case "side":
			if l.sw == 0 {
				return
			}
			u.panes.Side = max(sideLeast, min(l.sw-by, sideMost))
			if now := u.lay(W); now.sw != u.panes.Side || now.lw != l.lw {
				u.panes = was
			}
		}
		if u.panes != was {
			u.opt.File.SavePanes(u.panes)
		} else { // the edge does not go further
			u.hush(u.words.T("paneEdge"))
		}
	}
	switch {
	case name == "left":
		move(-2)
	case name == "right":
		move(2)
	case name == "tab" || name == "back-tab" || name == "up" || name == "down":
		if u.sizing = map[string]string{"list": "side", "side": "list"}[u.sizing]; u.sizing == "list" && l.lw == 0 || u.sizing == "side" && l.sw == 0 {
			u.sizing = map[string]string{"list": "side", "side": "list"}[u.sizing]
		}
	case r == '0':
		u.usualPanes()
		u.sizing, u.toast = "list", "" // the keys of the mode stay in sight
	case name == "esc": // as it was before
		u.panes, u.sizing = u.sizeWas, ""
		u.opt.File.SavePanes(u.panes)
	case name == "enter":
		u.sizing = ""
	default:
		u.sizing = ""
		return false
	}
	return true
}

// sizeHints are the keys while the edges are moved.
func (u *ui) sizeHints() []hint {
	t := u.words.T
	l := u.lay(u.shown.W)
	edge := t("paneLeft")
	if u.sizing == "side" {
		edge = t("paneRight")
	}
	return []hint{
		{"← →", edge + " · " + t("midIs", "n", num(l.mw)), "", nil},
		{"Tab", t("paneOther"), "size:other", func() { u.sizeKey("tab", 0) }},
		{"0", t("kUsual"), "size:usual", func() { u.sizeKey("", '0') }},
		{"⏎", t("paneDone"), "size:done", func() { u.sizing = "" }},
		{"Esc", t("paneAsWas"), "size:back", func() { u.sizeKey("esc", 0) }},
	}
}

// usualPanes gives the two sides the widths they have when nobody chose any,
// and brings back a side that was folded away.
func (u *ui) usualPanes() {
	if !u.paned() {
		return
	}
	u.panes = state.Panes{WithSide: u.panes.WithSide} // a side that is there stays
	u.opt.File.SavePanes(u.panes)
	u.say(u.words.T("paneUsual"), noteFor)
}
