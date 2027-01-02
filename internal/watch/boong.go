package watch

import (
	"math"
	"slices"
	"strings"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/paint"
	"github.com/Huy-Hieuu/quarterdeck/internal/say"
)

const (
	wideFrom = 96  // columns, with less it is a phone
	tallFrom = 24  // rows; with less only the open decision has room
	tabsFrom = 118 // columns; from here the agent talks beside a page
)

// paint draws the whole screen.
func (u *ui) paint(w, h int) *grid {
	u.zones, u.breathing, u.breathRows = u.zones[:0], false, u.breathRows[:0]
	u.mated = nil
	u.narrow = w < wideFrom || h < tallFrom
	u.short = u.narrow && h < tallFrom-2
	g := paint.New(w, h, u.p.Bg)
	if u.snap == nil {
		text := "…"
		if u.offline {
			text = "✕ " + u.words.T("offline")
		}
		g.Text(1, 0, "quarterdeck", u.p.Ink, look{At: bold})
		g.Text(1, 2, text, u.p.Mut, look{})
		return g
	}
	u.fitView()
	u.fitMatter()
	u.watchPicture()
	u.checkRing(w, h)
	switch {
	case u.view == "pic" || u.view == "read":
		u.whole(g)
	case u.narrow:
		u.phone(g)
	default:
		u.wide(g)
	}
	switch {
	case u.help:
		u.keysPage(g)
	case u.ring.open:
		u.openRing(g)
	case u.lead:
		u.palette(g, 1, h-1-u.footH, w-2)
	}
	// The faintest words do not carry on the ground of the strong row.
	g.Recolour(u.p.Sel, u.p.Faint, u.p.Mut)
	g.Recolour(u.p.Raise, u.p.Faint, u.p.Mut)
	if u.p.Flat && !u.ring.open { // a swapped row in many inks is a row of blocks
		g.Plain(paint.Invert, u.p.Ink)
	}
	return g
}

// fitView turns a page that only one of the two layouts has into the one that
// says the same in the other.
func (u *ui) fitView() {
	a := u.current()
	switch {
	case u.view == "closely" && a == nil:
		u.view = ""
	case !u.narrow && u.view == "closely" && a.Pic != nil:
		u.view = "pic"
	case !u.narrow && u.view == "closely":
		u.view, u.down = "read", 0
	case u.narrow && !u.short && (u.view == "pic" || u.view == "read"):
		u.view, u.down = "closely", 0
	}
}

// wide has the decision in the middle. What stands beside it is quiet, and only
// there when the screen has room to spare.
func (u *ui) wide(g *grid) {
	W, H := g.W, g.H
	u.footH = 0
	if u.view == "" || u.view == "matter" {
		u.home(g)
		return
	}
	u.listed = false
	u.status(g, 1, 0, W-2)
	cw := min(W-4, pageWide)
	x := (W - cw) / 2
	aw := u.askWidth(W) // the talk with the agent stands beside a page when there is room
	if u.askBeside = aw > 0; aw > 0 {
		cw = min(W-5-aw, pageWide)
		x = (W - cw - aw - 3) / 2
	}
	u.page(g, x, 1, cw, H-2)
	if aw > 0 { // its name stands on the line of the frame beside it
		name := u.words.T("askWho")
		if u.aboutTask() {
			name = u.words.T("taskAbout")
			if r := u.crewAt(); u.view == "fleet" && (r == nil || r.task == nil) {
				name = u.words.T("fleet")
			}
		}
		ax := g.Text(x+cw+4, 1, name, u.p.Mut, look{At: bold}) + 1
		for ; ax < x+cw+3+aw; ax++ {
			g.Set(ax, 1, "─", u.p.Line, look{})
		}
		if u.opt.Agent != nil {
			u.askPane(g, x+cw+3, 2, aw, H-4, x+cw+2, x+cw+4+aw)
		} else {
			u.detail(g, x+cw+3, 3, aw, H-6)
		}
	}
	if u.toast != "" {
		if wd(u.toast)+2 > cw { // a long one may leave the column
			x, cw = 1, W-2
		}
		u.drawToast(g, x, H-1, cw)
		return
	}
	u.keyRow(g, x, H-1, cw, u.cardKeys())
}

// home draws the three parts: the list, what is open, and the side.
func (u *ui) home(g *grid) {
	W, H := g.W, g.H
	l := u.lay(W)
	u.listed, u.askBeside = l.lw > 0, false
	u.status(g, 1, 0, W-2)
	if l.lw > 0 {
		u.queue(g, l.lx, 2, l.lw, H-4)
	}
	if u.view == "matter" {
		y := 2
		if u.alone() && u.ending(g, l.cx, 1, l.cw, 1) > 0 && H > 30 { // it is no part of the title
			y = 3
		}
		u.matterColumn(g, l.cx, y, l.cw, H-2-y)
	} else {
		u.talkColumn(g, l.cx, 2, l.cw, H-4)
	}
	if l.sw > 0 {
		u.side(g, l.sx, 2, l.sw, H-4)
	} else if !u.alone() {
		u.ending(g, l.cx, 1, l.cw, 1)
	}
	u.grips(g, l, 2, H-4)
	if u.toast != "" {
		x, w := l.cx, l.cw
		if wd(u.toast)+2 > w { // a long one may leave the column
			x, w = 1, W-2
		}
		u.drawToast(g, x, H-1, w)
		return
	}
	u.keyRow(g, l.cx, H-1, l.cw, u.cardKeys())
}

// ending names a saved reset that is over within a day: it is seen without
// opening anything.
// The logins that end stand beside them, or below in the second of most rows.
// It returns how many rows it took.
func (u *ui) ending(g *grid, x, y, w, most int) int {
	if down, _ := u.quotaDown(); down {
		return 0
	}
	now, list := u.now().Unix(), u.snap.Accounts
	resets, logins := u.words.Ending(list, now, w-2), u.words.Logins(list, now, w-2)
	var rows []string
	switch {
	case resets == "" || logins == "":
		if s := resets + logins; s != "" {
			rows = []string{s}
		}
	case most > 1:
		rows = []string{resets, logins}
	default:
		if room := w - 5 - wd(logins); wd(u.words.Ending(list, now, room)) > room { // names without days
			logins = u.words.Logins(list, now, 0)
		}
		room := w - 5 - wd(logins)
		rows = []string{cut(u.words.Ending(list, now, room), room) + " · " + logins}
	}
	z := u.zone("ending", func() { u.toggle("quota") })
	for i, s := range rows {
		g.Text(x, y+i, "▲", u.p.You, look{Zn: z})
		g.Text(x+2, y+i, cut(s, w-2), u.p.You, look{At: bold, Zn: z})
	}
	return len(rows)
}

// phone is the same in one column, with the ring at its foot. A low window or
// a phone with its keyboard open has only the chat.
func (u *ui) phone(g *grid) {
	W, view, y := g.W, g.H-u.foot(g), 0
	if u.view == "" && u.typing == "date" { // it was written before the window got low
		u.view = "dates"
	}
	u.askBeside, u.listed, u.footH = false, false, g.H-view
	if u.view == "matter" {
		u.status(g, 1, 0, W-2)
		top := 2
		if !u.short {
			n := u.ending(g, 1, 1, W-2, 1+btoi(view > 30))
			top = max(top, 1+n+btoi(n > 0 && view > 30 && u.alone()))
		}
		u.matterColumn(g, 1, top, W-2, view-top)
		return
	}
	if u.view != "" {
		u.page(g, 0, 0, W, view)
		return
	}
	if u.short && u.toast != "" {
		view--
		u.drawToast(g, 1, view, W-2)
	}
	if !u.short || u.current() == nil {
		u.status(g, 1, 0, W-2)
		y = 1 + u.ending(g, 1, 1, W-2, 1+btoi(view > 30))
		if view > 30 {
			y = max(y, 2)
		}
	}
	u.talkColumn(g, 1, y, W-2, view-y)
}

// cardKeys says what the keys do now: while a message is written, in the final
// step, and else.
func (u *ui) cardKeys() []hint {
	t := u.words.T
	switch {
	case u.sizing != "" && u.paned():
		return u.sizeHints()
	case u.view == "find":
		return []hint{{"↑ ↓", t("kRow"), "", nil}, {"⏎", t("kOpen"), "", nil}, {"Esc", t("goBack"), "back", u.back}}
	case u.typing == "talk" && u.dueOf(u.find(u.target)) != nil:
		return []hint{{"⏎", t("move"), "", nil}, {"Esc", t("goBack"), "", nil}}
	case u.typing == "talk":
		return []hint{{"⏎", t("toSend"), "", nil}, {"Esc", t("kToPick"), "", nil}}
	case u.typing == "ask":
		return []hint{{"⏎", t("toSend"), "", nil}, {"Esc", t("goBack"), "", nil}}
	case u.typing == "date":
		return []hint{{"⏎", t("toSave"), "", nil}, {"Esc", t("goBack"), "", nil}}
	case u.typing == "final":
		return []hint{{"⏎", t("finish"), "", nil}}
	case u.final != "":
		return []hint{{"c", t("takeIt"), "", nil}, {"/", t("editIt"), "", nil}, {"Esc", t("goBack"), "", nil}}
	}
	lead := hint{"/", t("kCmd"), "lead", func() { u.lead = !u.lead }}
	help := hint{"?", t("kKeys"), "help", func() { u.help = !u.help }}
	if u.view == "matter" {
		return u.matterHints(lead, help)
	}
	if u.view != "" { // a page: rows to choose, and the sections beside it
		list := []hint{{"↑ ↓", t("kRow"), "", nil}, {"← →", t("kSection"), "next", func() { u.nextSection(1) }}}
		switch {
		case u.view == "dates": // the arrows walk through the month, so the sections are a command away
			list = []hint{{"←↑↓→", t("kDay"), "", nil}, {"Tab", t("kRow"), "cal:line", func() { u.step(1) }},
				{"PgUp PgDn", t("kMonth"), "cal:month", func() { u.datesKey("pgdn") }}, {"Home", strings.ToLower(t("today")), "cal:home", func() { u.datesKey("home") }}}
		case u.view == "tasks" && u.mateOpen != "":
			list[1] = hint{"←", t("allMates"), "mates:back", func() { u.toMate("") }}
		case u.view == "tasks":
			list = []hint{list[0], {"⏎", t("kMate"), "mates:open", func() { u.openMate(max(u.sel, 0)) }}, list[1]}
		}
		if u.view == "back" {
			list[1] = hint{"⏎", t("kOpen"), "", nil}
		}
		if u.view == "quota" && u.withSessions() {
			switch m := u.going; {
			case m != nil && m.sure:
				return []hint{{"y", t("accYes"), "move:yes", u.moveNow}, {"n", t("no"), "move:no", u.moveBack}}
			case m != nil:
				return []hint{list[0], {"1-9 ⏎", t("kPick"), "", nil}, {"Esc", t("goBack"), "back", u.back}}
			case u.among >= 0:
				list = []hint{list[0], {"⏎", t("accMove"), "move:open", func() { u.openSession(u.among) }}, {"←", t("accAll"), "accounts:back", u.back}}
			default:
				list = []hint{list[0], {"⏎", t("accOpen"), "accounts:open", func() { u.accountsKey("enter") }}, list[1]}
			}
		}
		if u.view == "quota" {
			if a := u.loginAt(); a != nil && u.canLogin(a) {
				list = slices.Insert(list, 1, hint{"/k", u.loginWord(a), "login", func() { u.login(u.loginAt()) }})
			}
		}
		if u.view == "fleet" && u.withCrew() {
			if u.wipe != nil {
				return []hint{{"y", t("clearIt"), "move:yes", u.clearNow}, {"n", t("no"), "move:no", u.back}}
			}
			word := t("crewUnfold")
			switch r := u.crewAt(); {
			case r != nil && r.task == nil && r.more == 0 && u.crewOpen(r.mate):
				word = t("crewFold")
			case r == nil || r.task == nil:
			case r.task.Clear:
				word = t("clearIt")
			case len(r.task.Links) > 0:
				word = t("kLink")
			default:
				word = ""
			}
			rest := list[1]
			if list = list[:1]; word != "" {
				list = append(list, hint{"⏎", word, "crew:enter", func() { u.crewEnter(max(u.sel, 0)) }})
			}
			if len(u.clearable("")) > 0 {
				list = append(list, hint{"/k", t("clearIt"), "crew:clear", u.clearRow})
			}
			list = append(list, rest)
		}
		if u.proposal() != nil {
			list = append([]hint{{"y", t("yes"), "yes", func() { u.confirm(true) }}, {"n", t("no"), "no", func() { u.confirm(false) }}}, list...)
		} else if u.asksHere() {
			list = append([]hint{{"a-z", t("kAsk"), "", nil}}, list...)
		}
		return append(list, lead, help, hint{"Esc", t("goBack"), "back", u.back})
	}
	if u.current() == nil {
		list := []hint{{"← →", t("kSection"), "next", func() { u.nextSection(1) }}, lead, help}
		switch {
		case u.proposal() != nil:
			list = append([]hint{{"y", t("yes"), "yes", func() { u.confirm(true) }}, {"n", t("no"), "no", func() { u.confirm(false) }}}, list...)
		case u.opt.Agent != nil:
			list = append([]hint{{"a-z", t("kAsk"), "", nil}}, list...)
		}
		return list
	}
	list := []hint{
		{"1-9", t("kPick"), "", nil},
		{"a-z", t("kTalk"), "ask", u.start},
		{"Tab", t("tryIt"), "pv", func() { u.look(u.seen + 1) }},
		{"← →", t("kCard"), "turn", func() { u.move(1) }},
		{"⌫", t("kUndo"), "undo", u.undo},
		lead, help}
	if u.listed && len(u.matters()) == 0 { // the list is the cards themselves
		list[3].key = "↑ ↓"
	}
	if u.current().Unread {
		list[0] = hint{"⏎", t("didRead"), "didRead", func() { u.choose(0) }}
		list = slices.Delete(list, 2, 3) // there is nothing to compare
	}
	switch {
	case len(u.trail) > 0:
		list = append(list, hint{"Esc", t("goBack"), "back", u.back})
	case u.matterOf(u.current()) != nil: // the way back to where the card belongs
		list = append(list, hint{"Esc", t("kToMatter"), "back", u.back})
	case len(u.matters()) > 0:
		list = append(list, hint{"Esc", small(t("allMatters")), "back", u.back})
	}
	return list
}

type hint struct {
	key, word, zone string
	do              func()
}

// keyRow is the foot of a wide screen: the key, and what it does beside it.
func (u *ui) keyRow(g *grid, x, y, w int, list []hint) int {
	end := x + w
	fits := func() bool {
		n := -3
		for _, h := range list {
			n += wd(h.key) + 1 + wd(h.word) + 3
		}
		return n <= w
	}
	for len(list) > 2 && !fits() { // the last two lead to everything else: they stay
		list = slices.Delete(slices.Clone(list), len(list)-3, len(list)-2)
	}
	for _, h := range list {
		need := wd(h.key) + 1 + wd(h.word)
		if x+need > end {
			break
		}
		var z paint.Zone
		ink := u.p.Mut
		if h.do != nil {
			z = u.zone("nav:"+h.zone, h.do)
			g.Zone(x-1, y, need+2, 1, z)
			if u.hot(z) {
				ink = u.p.Ink
			}
		}
		g.Text(x, y, h.key, u.p.Key, look{At: bold})
		g.Text(x+wd(h.key)+1, y, h.word, ink, look{})
		x += need + 3
	}
	return x
}

func (u *ui) drawToast(g *grid, x, y, w int) {
	mark, ink := "✓", u.p.Done
	if u.bad {
		mark, ink = "✕", u.p.Bad
	}
	text := u.toast
	if rest, ok := strings.CutPrefix(text, "● "); ok && !u.bad { // news has its own mark
		mark, text = "●", rest
	}
	if u.soft && !u.bad { // nothing was done
		mark, ink = "·", u.p.Mut
	}
	g.Text(x, y, mark, ink, look{})
	g.Text(x+2, y, cut(text, w-2), u.p.Ink, look{})
}

// downOf is something that cannot be read now. hurt says that the page is
// wrong because of it.
type downOf struct {
	text string
	hurt bool
}

// downs are the sources that cannot be read, in the words of the person.
func (u *ui) downs() (out []downOf) {
	t := u.words.T
	if u.offline {
		out = append(out, downOf{t("offline"), true})
	}
	for _, src := range u.snap.Sources {
		if src.State != "down" {
			continue
		}
		switch src.Name {
		case "cards":
			out = append(out, downOf{t("cardsBad"), false})
		case "subjects":
			out = append(out, downOf{t("subjectsBad"), false})
		case "work file":
			out = append(out, downOf{t("workBad"), false})
		case "matters":
			if why, since := u.mattersBad(); why != "" { // it is the home: this is said loud
				if since != "" {
					why += " · " + t("mOldSince", "t", since)
				}
				out = append(out, downOf{why, true})
			}
		default:
			out = append(out, downOf{src.Name + " " + t("down"), true})
		}
	}
	if k := u.opt.Config.Odd; k != "" {
		out = append(out, downOf{t("oddKey", "k", cell.Clean(k)), false})
	}
	return out
}

// status is the first line: does anything need the person?
func (u *ui) status(g *grid, x, y, w int) {
	p, t, s := u.p, u.words.T, u.snap
	list, end := u.open(), x+w
	news := only(list, true)
	n, stuck, now := len(list)-len(news), len(u.stuck()), u.now().Unix()
	index := len(u.matters()) > 0
	b := look{At: bold}
	if w >= 60 {
		z := look{At: bold}
		if index && !u.onFirst() { // the way home, for a finger too
			z.Zn = u.zone("home", func() { u.openFirst("") })
		}
		x = g.Text(x, y, "quarterdeck", p.Ink, z) + 3
	}
	// What only counts steps aside where the line is short: the clock and
	// what is stuck keep their room, and no word runs into them.
	limit := end - wd(say.HM(now)) - 2
	if stuck > 0 {
		limit -= wd("✕ "+num(stuck)+" "+t("stuck")) + 3
	}
	down, hurt := "", true // what is wrong with what is read
	if list := u.downs(); len(list) > 0 {
		down, hurt = list[0].text, list[0].hurt
	}
	if u.onFirst() { // the page says what waits and what is broken, once
		if w < 60 {
			x = g.Text(x, y, "quarterdeck", p.Ink, b) + 3
		}
		stuck, down, news = 0, "", nil
	}
	// This line says how things stand, and nothing else: the pages are one key
	// away, and a press on a number opens what it counts.
	switch l := (look{}); {
	case u.onFirst():
	case index: // the questions, and apart from them what asks nothing
		wait := u.waiting()
		l.Zn = u.zone("all", func() { u.openMatter(homeAll) })
		if n = len(wait.asks); n > 0 {
			x = g.Text(x, y, "◆ ", p.You, l)
			x = g.Text(x, y, num(n), p.You, look{Zn: l.Zn, At: bold})
			x = g.Text(x, y, " "+t(map[bool]string{true: "askOne", false: "askMany"}[n == 1]), p.Ink, l) + 3
		} else {
			x = g.Text(x, y, "✓ ", p.Done, l)
			x = g.Text(x, y, t("askNone"), p.Ink, l) + 3
		}
		if k := len(wait.chores); k > 0 && w >= 60 {
			s := "○ " + t(map[bool]string{true: "choreOne", false: "choreMany"}[k == 1], "n", num(k))
			if x+wd(s) <= limit {
				x = g.Text(x, y, s, p.Mut, look{Zn: u.zone("todo", func() { u.openMatter(homeAll); u.showRest() })}) + 3
			}
		}
	case n > 0:
		switch {
		case !u.narrow && u.view != "":
			l.Zn = u.zone("all", func() { u.toSection("") })
		default: // there is no list beside the card: this opens it
			l.Zn = u.zone("all", func() { u.toggle("work") })
		}
		x = g.Text(x, y, "◆ ", p.You, l)
		x = g.Text(x, y, num(n), p.You, look{Zn: l.Zn, At: bold})
		x = g.Text(x, y, " "+t("waitYou"), p.Ink, l) + 3
	}
	if len(news) > 0 && !index && (w >= 60 || u.countNew() == 0) && x+wd(t("nUnread", "n", num(len(news)))) <= limit { // nothing waits for it, so it is quiet
		z := u.zone("unread", func() { u.hop(news[0].ID) })
		ink := p.Mut
		if u.hot(z) {
			ink = p.Ink
		}
		x = g.Text(x, y, t("nUnread", "n", num(len(news))), ink, look{Zn: z}) + 3
	}
	if u.focused > 0 {
		z := u.zone("focus", u.toggleFocus)
		k, now := u.kept()
		x = g.Text(x, y, "◐ "+say.HM(u.focused+int64(focusFor/time.Second)), p.Run, look{At: bold, Zn: z}) + 1
		if k > 0 {
			x = g.Text(x, y, t("focusKept", "n", num(k)), p.Mut, look{Zn: z}) + 1
		}
		if now > 0 { // it does not ring and does not say what: the screen may be shared
			x = g.Text(x, y, t("focusNow", "n", num(now)), p.Bad, look{At: bold, Zn: z}) + 1
		}
		x += 2
	}
	// What arrives never takes the place of the open card. It is one badge here.
	if k := u.countNew(); k > 0 && !u.listed && !index {
		z := u.zone("new", u.toNew)
		fade := 1 - u.part(arriving)
		x = g.Text(x-1, y, " "+num(k)+" "+t("newOnes")+" ", paint.Mix(p.You, p.Bg, fade), look{Bg: paint.Mix(p.YouBg, p.Bg, fade), At: bold, Zn: z}) + 2
	}
	if stuck > 0 {
		z := u.zone("stuck", func() {
			u.toggle("tasks")
		})
		x = g.Text(x, y, "✕ ", p.Bad, look{Zn: z})
		x = g.Text(x, y, num(stuck)+" "+t("stuck"), p.Ink, look{At: bold, Zn: z}) + 3
	}
	clock := say.HM(now)
	right := end - wd(clock)
	g.Right(end, y, clock, p.Mut, look{})
	g.Zone(right-1, y, wd(clock)+1, 2, u.zone("help", func() { u.help = true })) // a finger has no "?" key
	// The time of the last look is there only where it has room.
	if c, ink, do := u.checkedText(now); c != "" && (w >= 60 && !index || u.reloading || u.newer) && right-wd(c)-2 >= x-1 {
		l := look{}
		if do != nil {
			if l.Zn = u.zone("reload", do); u.hot(l.Zn) {
				ink = p.Ink
			}
		}
		right -= wd(c) + 2
		g.Text(right, y, c, ink, l)
	}
	switch room := right - 2 - x; {
	case down != "" && hurt && room > 12:
		x = g.Text(x, y, "✕ ", p.Bad, look{})
		g.Text(x, y, cut(down, room-2), p.Mut, look{})
	case down != "" && room >= wd(down)+2:
		x = g.Text(x, y, "◌ ", p.Faint, look{})
		g.Text(x, y, down, p.Faint, look{})
	case index: // the first words said how it stands
	case n+stuck > 0 && w >= 60 && room >= wd(t("restOk")):
		g.Text(x, y, t("restOk"), p.Mut, look{})
	case n+stuck == 0 && len(s.Agents) > 0:
		word := t("calm")
		if u.evening() {
			word = t("inHand")
		}
		x = g.Text(x, y, "✓ ", p.Done, look{})
		g.Text(x, y, cut(word, room-2), p.Ink, b)
	}
}

// folded is the number of decisions that are not on the screen.
func (u *ui) folded() (n int) {
	if u.all {
		return 0
	}
	for i := range u.snap.Asks {
		switch u.snap.Asks[i].Fold {
		case "more", "old", "loose":
			n++
		}
	}
	return n
}

func (u *ui) foldedWords(n int) string { return u.words.T("moreOnes", "n", num(n)) }

// quiet are the rows under the decisions: what is folded, and in one line what
// the agents only told each other.
func (u *ui) quiet() (out []quietRow) {
	if u.missed != nil {
		out = append(out, quietRow{"back", u.backWords(), u.showBack})
	}
	if n := u.folded(); n > 0 {
		out = append(out, quietRow{"rest", u.foldedWords(n), func() { u.toggle("work") }})
	}
	if n := len(u.notes()); n > 0 {
		out = append(out, quietRow{"notes", u.words.Notes(n), func() { u.toggle("notes") }})
	}
	return out
}

type quietRow struct {
	zone, text string
	do         func()
}

// notes are the records that ask the person nothing.
func (u *ui) notes() (out []*model.Ask) {
	for i := range u.snap.Asks {
		if a := &u.snap.Asks[i]; a.Fold == "note" {
			out = append(out, a)
		}
	}
	return out
}

// calm is what the decision panel says when nothing waits.
func (u *ui) calm(g *grid, x, y, w int) {
	p, t := u.p, u.words.T
	if len(u.snap.Agents) == 0 && len(u.snap.Quiet) == 0 {
		g.Text(x, y, t("noFleet"), p.Ink, look{At: bold})
		for i, s := range fold(t("noFleetHint"), w, 3) {
			g.Text(x, y+2+i, s, p.Mut, look{})
		}
		return
	}
	if u.evening() {
		for i, s := range u.eveningWords() {
			ink := p.Ink
			if i > 0 {
				ink = p.Mut
			}
			g.Text(x, y+i, cut(s, w), ink, look{})
		}
		return
	}
	d := u.nextDate()
	if d == nil {
		g.Text(x, y, t("noNext"), p.Mut, look{})
		return
	}
	xx := g.Text(x, y, t("upNext"), p.Vio, look{At: bold}) + 2
	g.Text(xx, y, cut(d.Title+", "+u.inSentence(u.words.DateWord(d.When, u.now().Unix(), d.Timed)), x+w-xx), p.Ink, look{})
}

// inSentence makes the first letter small in Vietnamese, where the names of
// days are no names.
func (u *ui) inSentence(s string) string {
	if u.words.Lang == "vi" && (strings.HasPrefix(s, u.words.T("tomorrow")) || strings.HasPrefix(s, u.words.T("today"))) {
		return strings.ToLower(s)
	}
	return s
}

// agentRow is one agent in two rows: who and what, then what it does now.
func (u *ui) agentRow(g *grid, x, y, w int, a *model.Agent, bg color, lane int, on bool) {
	p := u.p
	mark, ink := u.signOf(a.State)
	markInk := ink
	if a.State == model.Run {
		markInk = u.breathInk(bg)
		u.breathRows = append(u.breathRows, y)
	}
	g.Text(x, y, mark, markInk, look{})
	nw := min(11, w-16)
	word := u.agentWord(a.State)
	if s := cut(u.accountOf(a.Name, a.Task), 14); s != "" && w >= 50 { // the account its work uses
		word = s + " · " + word
	}
	g.Text(x+2, y, cut(a.Name, nw), p.Ink, look{At: bold})
	g.Right(x+w, y, word, ink, look{})
	t := u.task(a.Task)
	tx, name, now := x+3+nw, "", ""
	if t != nil {
		name, now = t.Name, t.Now
		if now == "" {
			now = cell.Clean(strings.TrimSpace(t.Label))
		}
	}
	ti := p.Mut
	if a.State == model.Run || on {
		ti = p.Ink
	}
	g.Text(tx, y, cut(name, x+w-wd(word)-2-tx), ti, look{})
	if now != "" {
		g.Text(x+2, y+1, "└─", p.Line2, look{})
	}
	ni := p.Faint
	switch a.State {
	case model.Bad:
		ni = p.Bad
	case model.Run:
		ni = p.Mut
	}
	room := w - 5
	if lane > 0 {
		room -= lane + 2
		u.lane(g, x+w-lane, y+1, lane, a, bg)
	}
	g.Text(x+5, y+1, cut(now, room), ni, look{})
}

// fleet lists the agents, and draws the last hours under them.
func (u *ui) fleet(g *grid, x, y, w, h int) {
	p := u.p
	lane := 0
	if w >= 60 {
		lane = 30
	}
	gh := 3
	if h < len(u.snap.Agents)*2+3 || u.sign.dots == "" {
		gh = 0
	}
	yy, end := y, y+h-gh
	from := 0
	if fits := (end - y) / 2; u.agent >= fits {
		from = min(u.agent, u.agent-fits+2) // the open one takes more rows
	}
	for i := from; i < len(u.snap.Agents); i++ {
		a := &u.snap.Agents[i]
		if yy+2 > end {
			if left := len(u.snap.Agents) - i; yy < end {
				g.Text(x+2, yy, u.words.T("moreAgents", "n", num(left)), p.Faint, look{})
			}
			break
		}
		z := u.zone("agent:"+num(i), func() {
			if u.agent == i {
				u.agent = -1
			} else {
				u.agent = i
			}
		})
		on, bg, rows := u.agent == i, p.Bg, 2
		if on {
			bg = p.Sel
			if yy+5 <= y+h {
				rows, gh = 5, min(gh, y+h-yy-5)
			}
		} else if u.hot(z) {
			bg = p.Raise
		}
		g.Fill(x-1, yy, w+2, rows, bg, z)
		_, edge := u.signOf(a.State)
		if on {
			for j := range rows {
				g.Set(x-1, yy+j, "▎", edge, look{})
			}
		}
		u.agentRow(g, x, yy, w, a, bg, lane, on)
		g.Zone(x-1, yy, w+2, rows, z)
		yy += 2
		if rows == 5 {
			why, step := "", -1
			if t := u.task(a.Task); t != nil {
				why, step = t.Why, t.Step
			}
			if why == "" {
				why = "-"
			}
			g.Text(x+5, yy, cut(u.words.T("forWhat")+" "+why, w-6), p.Mut, look{})
			u.steps(g, x+5, yy+1, w-6, step, edge)
			yy += 3
			end = y + h - max(gh, 0)
		}
	}
	if gh < 3 || yy > y+h-2 {
		return
	}
	gy := max(yy, y+h-2)
	gw := max(8, w-22)
	data, peak := u.together(gw * 2)
	if peak == 0 {
		return
	}
	u.graph(g, x, gy, gw, 2, data, func(v float64) color { return paint.Mix(p.BRun, p.Run, .35+v*.65) })
	hours := num(int((u.now().Unix() - u.snap.From + 1800) / 3600))
	g.Text(x+gw+2, gy, cut(u.words.T("lastHours", "n", hours), w-gw-2), p.Faint, look{})
	g.Text(x+gw+2, gy+1, cut(u.words.T("peak", "n", num(peak)), w-gw-2), p.Mut, look{})
}

// steps shows how far a task is.
func (u *ui) steps(g *grid, x, y, w, step int, ink color) {
	p := u.p
	if step < 0 || step >= len(u.words.Steps) {
		return
	}
	for k, name := range u.words.Steps {
		c, long := p.Line2, 5
		switch {
		case k < step:
			c = p.Mut
		case k == step:
			c, long = ink, 6+wd(name)
		}
		if w -= long; w < 0 {
			return
		}
		g.Text(x, y, "━━━━", c, look{})
		if k == step {
			g.Text(x+5, y, name, p.Ink, look{})
		}
		x += long
	}
}

// together counts how many agents worked in each slice of the last hours.
func (u *ui) together(n int) (out []float64, peak int) {
	from, now := u.snap.From, u.now().Unix()
	all := float64(max(1, len(u.snap.Agents)))
	for k := range n {
		at := from + int64((float64(k)+.5)*float64(now-from)/float64(n))
		c := 0
		for _, a := range u.snap.Agents {
			for _, s := range a.Segs {
				if s.State == model.Run && s.From <= at && at <= s.To+60 {
					c++
					break
				}
			}
		}
		out, peak = append(out, float64(c)/all), max(peak, c)
	}
	return out, peak
}

func (u *ui) quotaDown() (bool, int64) {
	for _, s := range u.snap.Sources {
		if s.Name == "quota" && s.State == "down" {
			return true, s.At
		}
	}
	return false, 0
}

// accounts are sorted when not all of them fit: in sight are those with a reset
// that ends within a day, then those that run dry. Without a login is last.
func (u *ui) accounts(fits int) []model.Account {
	if len(u.snap.Accounts) <= min(4, fits) {
		return u.snap.Accounts // all of them are, so none has to move
	}
	rank := func(a model.Account) int {
		switch {
		case say.Soon(&a, u.now().Unix()):
			return 0
		case a.Low:
			return 1
		case a.NoLogin:
			return 3
		}
		return 2
	}
	out := slices.Clone(u.snap.Accounts)
	slices.SortStableFunc(out, func(a, b model.Account) int { return rank(a) - rank(b) })
	return out
}

// resetInk makes the end of a saved reset stand out when it is near, or when
// the account runs dry and that reset helps.
func (u *ui) resetInk(a *model.Account) (color, paint.Attr) {
	switch {
	case say.Soon(a, u.now().Unix()):
		return u.p.You, bold
	case a.Use:
		return u.p.You, 0
	}
	return u.p.Mut, 0
}

// limitLeft is what is left of a limit, on its way when it was filled just now.
func (u *ui) limitLeft(a *model.Account, l *say.Limit) float64 {
	if u.on(refilling, a.Label()) {
		for _, was := range say.Limits(&u.refillFrom) {
			if was != nil && was.Key == l.Key && was.Left < l.Left {
				return float64(was.Left) + float64(l.Left-was.Left)*ease(u.part(refilling))
			}
		}
	}
	return float64(l.Left)
}

// limitValue is the number of a limit and its look. Only the one that lets the
// account run dry has a colour.
func (u *ui) limitValue(a *model.Account, l *say.Limit) (string, color, paint.Attr) {
	v := u.limitLeft(a, l)
	ink := u.p.Ink
	if l.Tight {
		ink = u.p.Amount(v / 100)
	}
	return num(int(math.Round(v))) + "%", ink, bold
}

// limitRows is how the limits stand below each other in w cells: the same
// columns for every account.
type limitRows struct {
	name, bar, gap int
	when           func(*say.Limit) string
}

func (u *ui) limitRows(w int) (r limitRows) {
	now := u.now().Unix()
	for i, when := range []func(*say.Limit) string{
		func(l *say.Limit) string { return u.words.Full(l, now) },
		func(l *say.Limit) string {
			if l.Refill > now {
				return u.words.When(l.Refill, now, false)
			}
			return u.words.Full(l, now)
		},
	} {
		room := 0
		for i := range u.snap.Accounts {
			for _, l := range say.Limits(&u.snap.Accounts[i]) {
				if l != nil {
					r.name, room = max(r.name, wd(u.words.LimitName(l))), max(room, wd(when(l)))
				}
			}
		}
		r.gap, r.when = 2-i, when
		if r.bar = max(3, w-r.name-6-r.gap-room); r.bar >= 6 {
			break
		}
	}
	return r
}

// limit draws one row of them.
func (u *ui) limit(g *grid, x, y int, r limitRows, a *model.Account, l *say.Limit) {
	g.Text(x, y, u.words.LimitName(l), u.p.Mut, look{})
	x += r.name + 1
	u.meter(g, x, y, r.bar, u.limitLeft(a, l), 0, 0)
	s, ink, at := u.limitValue(a, l)
	g.Right(x+r.bar+5, y, s, ink, look{At: at})
	g.Text(x+r.bar+5+r.gap, y, r.when(l), u.p.Mut, look{})
}

// small is the same with a small first letter, for a word in a row of words.
func small(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return s
	}
	return strings.ToLower(string(r[0])) + string(r[1:])
}

func capital(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return s
	}
	return strings.ToUpper(string(r[0])) + string(r[1:])
}

// thumb shows where the view of h rows is in all of them.
func (u *ui) thumb(g *grid, x, y, h, all, at int) {
	if all <= h {
		return
	}
	n := min(h, max(2, h*h/all))
	top := y + int(math.Round(float64(at)/float64(all-h)*float64(h-n)))
	for j := range n {
		g.Set(x, top+j, "▐", u.p.Line2, look{})
	}
}

// accountNames is the room for the names with their orgs: what the longest one needs, up to most.
func (u *ui) accountNames(most int) int {
	n := 7
	for _, a := range u.snap.Accounts {
		n = max(n, min(wd(a.Label()), most))
	}
	return n
}

// pips are the saved resets, the ones that end first in front.
func (u *ui) pips(g *grid, x, y int, a *model.Account, step, most int, ink color) int {
	for k := range min(a.Resets, most) {
		sign, c := u.sign.full, ink
		if k < a.Expiring {
			sign, c = u.sign.saved, u.p.You
		}
		g.Set(x, y, sign, c, look{})
		x += step
	}
	return x
}
