package watch

import (
	"math"
	"slices"
	"strings"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/paint"
	"github.com/Huy-Hieuu/quarterdeck/internal/say"
)

const (
	wideFrom = 96 // columns, for two panels beside each other
	tallFrom = 24 // rows; with less only the open decision has room
)

// paint draws the whole screen.
func (u *ui) paint(w, h int) *grid {
	u.zones, u.breathing, u.breathRows = u.zones[:0], false, u.breathRows[:0]
	u.wideW = 0 // only the wide screen has borders to move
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
	u.watchPicture()
	u.checkRing(w, h)
	switch {
	case u.view == "pic" || u.view == "read":
		u.whole(g)
	case u.short && u.view == "":
		u.compact(g)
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
	}
	// The faintest words do not carry on the ground of the strong row.
	g.Recolour(u.p.Sel, u.p.Faint, u.p.Mut)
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
	case !u.narrow && u.view == "tasks":
		u.view, u.down, u.sel = "work", 0, -1
	case u.narrow && !u.short && (u.view == "pic" || u.view == "read"):
		u.view, u.down = "closely", 0
	}
}

func (u *ui) wide(g *grid) {
	W, H := g.W, g.H
	u.wideW, u.wideH = W, H
	usual := u.usual(W, H).left
	u.at = u.split(W, H)
	lw := u.at.left
	rx, rw := lw+1, W-lw-1
	u.status(g, 1, 0, W-2)
	u.decision(g, 0, 1, lw, H-2)
	switch fh, qh := u.at.team, u.at.quota; {
	case u.at.shut:
	case u.view != "":
		u.page(g, rx, 1, rw, H-2)
	default:
		u.fleetPanel(g, rx, 1, rw, fh)
		u.quotaPanel(g, rx, 1+fh, rw, qh)
		u.nextPanel(g, rx, 1+fh+qh, rw, H-2-fh-qh)
	}
	u.borders(g)
	if u.toast != "" {
		u.drawToast(g, 1, H-1, W-2)
		return
	}
	t := u.words.T
	end := u.keyRow(g, 1, H-1, usual-2, u.cardKeys()) // this row stays when a border moves
	from, all := max(end, usual+2), []hint{
		{"l", strings.ToLower(t("ledger")), "work", func() { u.toggle("work") }},
		{"r", t("reload"), "reload", u.reload},
		{"?", t("kKeys"), "help", func() { u.help = !u.help }},
		{"n", t("week"), "week", func() { u.toggle("week") }},
		{"t", t("kTheme"), "theme", u.nextTheme}}
	u.keyRow(g, from, H-1, W-from-1, all)
}

// cardKeys says what the keys do now: while a message is written, in the final
// step, and else.
func (u *ui) cardKeys() []hint {
	t := u.words.T
	switch {
	case u.typing == "talk" && u.dueOf(u.find(u.target)) != nil:
		return []hint{{"⏎", t("move"), "", nil}, {"Esc", t("goBack"), "", nil}}
	case u.typing == "talk":
		return []hint{{"⏎", t("toSend"), "", nil}, {"Esc", t("kPick"), "", nil}}
	case u.typing == "final":
		return []hint{{"⏎", t("finish"), "", nil}}
	case u.final != "":
		return []hint{{"c", t("takeIt"), "", nil}, {"/", t("editIt"), "", nil}, {"Esc", t("goBack"), "", nil}}
	}
	return []hint{
		{"1-9", t("kPick"), "", nil},
		{"/", t("kTalk"), "ask", u.start},
		{"x", t("kSkip"), "skip", func() { u.wayOut(model.Skip) }},
		{"w", t("kRewrite"), "rewrite", func() { u.wayOut(model.Rewrite) }},
		{"0", t("kLater"), "later", u.toggleLater},
		{"c", t("kFinal"), "final", func() { u.openFinal("", "") }},
		{"← →", t("kCard"), "turn", func() { u.move(1) }},
		{"Tab", t("tryIt"), "pv", func() { u.look(u.seen + 1) }},
		{"z", t("kUndo"), "undo", u.undo}}
}

type hint struct {
	key, word, zone string
	do              func()
}

// keyRow is the foot of a wide screen: the key, and what it does beside it.
func (u *ui) keyRow(g *grid, x, y, w int, list []hint) int {
	end := x + w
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
	g.Text(x, y, mark, ink, look{})
	g.Text(x+2, y, cut(u.toast, w-2), u.p.Ink, look{})
}

// status is the first line: does anything need the person?
func (u *ui) status(g *grid, x, y, w int) {
	p, t, s := u.p, u.words.T, u.snap
	list, end := u.open(), x+w
	n, stuck, now := len(list), len(u.stuck()), u.now().Unix()
	b := look{At: bold}
	if w >= 60 {
		x = g.Text(x, y, "quarterdeck", p.Ink, b) + 3
	}
	if n > 0 {
		x = g.Text(x, y, "◆ ", p.You, look{})
		x = g.Text(x, y, num(n), p.You, b)
		x = g.Text(x, y, " "+t("waitYou"), p.Ink, b) + 3
	}
	// What arrives never takes the place of the open card. It is one badge here.
	if k := u.countNew(); k > 0 {
		z := u.zone("new", u.toNew)
		fade := 1 - u.part(arriving)
		x = g.Text(x-1, y, " "+num(k)+" "+t("newOnes")+" ", paint.Mix(p.You, p.Bg, fade), look{Bg: paint.Mix(p.YouBg, p.Bg, fade), At: bold, Zn: z}) + 2
	}
	if stuck > 0 {
		z := u.zone("stuck", func() {
			if u.narrow {
				u.toggle("tasks")
			} else {
				u.toggle("work")
			}
		})
		x = g.Text(x, y, "✕ ", p.Bad, look{Zn: z})
		x = g.Text(x, y, num(stuck)+" "+t("stuck"), p.Ink, look{At: bold, Zn: z}) + 3
	}
	clock := say.HM(now)
	right := end - wd(clock)
	g.Right(end, y, clock, p.Mut, look{})
	g.Zone(right-1, y, wd(clock)+1, 2, u.zone("help", func() { u.help = true })) // a finger has no "?" key
	if c, ink, do := u.checkedText(now); c != "" && (w >= 60 || (u.reloading || u.newer) && right-wd(c)-2 > x) {
		l := look{}
		if do != nil {
			if l.Zn = u.zone("reload", do); u.hot(l.Zn) {
				ink = p.Ink
			}
		}
		right -= wd(c) + 2
		g.Text(right, y, c, ink, l)
	}
	down, hurt := "", true
	if u.offline {
		down = t("offline")
	}
	for _, src := range s.Sources {
		if down == "" && src.State == "down" {
			switch src.Name {
			case "cards":
				down, hurt = t("cardsBad"), false
			case "work file":
				down, hurt = t("workBad"), false
			default:
				down = src.Name + " " + t("down")
			}
		}
	}
	if down == "" && u.opt.Config.Odd != "" {
		down, hurt = t("oddKey", "k", cell.Clean(u.opt.Config.Odd)), false
	}
	switch room := right - 2 - x; {
	case down != "" && hurt && room > 12:
		x = g.Text(x, y, "✕ ", p.Bad, look{})
		g.Text(x, y, cut(down, room-2), p.Mut, look{})
	case down != "" && room >= wd(down)+2:
		x = g.Text(x, y, "◌ ", p.Faint, look{})
		g.Text(x, y, down, p.Faint, look{})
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

// queue lists the decisions after the open one.
func (u *ui) queue(g *grid, x, y, w, h int, o opening) {
	p, list, rest := u.p, u.open(), u.quiet()
	skip := o.ask
	if o.phase == 1 {
		skip = nil
	}
	// The window follows the open card: what opens next is on top, then what
	// stands above it, the nearest first.
	open := u.cur
	if skip != nil {
		open = skip.ID
	}
	at := max(place(list, open), 0)
	var after []*model.Ask
	for i := range list {
		if at+i >= len(list) {
			i = len(list) - 1 - i // the ones above, from the nearest up
		} else {
			i += at
		}
		if a := list[i]; skip == nil || a.ID != skip.ID {
			after = append(after, a)
		}
	}
	if n := len(rest); n > 0 && rest[n-1].zone == "notes" && len(after)+n > h {
		rest = rest[:n-1] // a decision is worth more than the count of the notes
	}
	rest = rest[:min(len(rest), h)]
	rows := h - len(rest)
	if rows > 0 && len(after) > rows { // an answer of the agents is never below the edge
		news := func(a *model.Ask) bool { return a.News() }
		if i := slices.IndexFunc(after[rows:], news); i >= 0 && !slices.ContainsFunc(after[:rows], news) {
			after[rows-1] = after[rows+i]
		}
	}
	for i, a := range after {
		if i >= rows {
			break
		}
		yy := y + i
		z := u.zone("row:"+a.ID, func() { u.hop(a.ID) })
		bg, ink := color(0), p.Mut
		if u.hot(z) {
			bg, ink = p.Raise, p.Ink
		}
		g.Fill(x, yy, w, 1, bg, z)
		mark, mi := "◆", p.You
		if u.dueOf(a) != nil {
			mi = p.Vio
		} else if u.isStuck(a) {
			mark, mi = "✕", p.Bad
		}
		g.Text(x+1, yy, mark, mi, look{})
		age, end := u.age(a), x+w-1
		g.Right(end, yy, age, p.Faint, look{})
		end -= wd(age) + 1
		if u.fresh[a.ID] {
			g.Right(end-1, yy, u.words.T("newOne"), p.You, look{At: bold})
			end -= wd(u.words.T("newOne")) + 2
		}
		if a.News() { // the agents answered a question of the person
			s := u.words.T("replied")
			g.Right(end-1, yy, s, p.Done, look{At: bold})
			end -= wd(s) + 2
		} else if n := len(a.Thread); n > 0 { // there is a talk about it
			s := "›" + num(n)
			g.Right(end-1, yy, s, p.Run, look{})
			end -= wd(s) + 2
		}
		name, ni := u.project(a)
		xx := g.Text(x+3, yy, cut(name, min(20, (end-x)/2)), ni, look{At: bold})
		xx = g.Text(xx, yy, " · ", p.Faint, look{})
		g.Text(xx, yy, cut(a.Question, end-xx-1), ink, look{})
		if u.on(arriving, a.ID) {
			g.Fade(x, yy, w, 1, (1-u.part(arriving))*.9)
		}
	}
	for i, r := range rest {
		z := u.zone(r.zone, r.do)
		ink := p.Faint
		if u.hot(z) {
			ink = p.Mut
		}
		g.Text(x+3, y+min(len(after), rows)+i, cut(r.text, w-5), ink, look{Zn: z})
	}
}

func (u *ui) queueLen(o opening) int {
	n := len(u.open())
	if o.phase != 1 && n > 0 {
		n--
	}
	return n + len(u.quiet())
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

func (u *ui) emptyFrame() box {
	b := box{bg: u.p.Panel, line: u.p.BDone, mark: "✓", markInk: u.p.Done, title: u.words.T("decisions")}
	if len(u.snap.Agents) > 0 {
		b.right = u.words.T("noneLeft")
	}
	return b
}

// decision is the largest panel: the open card, the last answer above it, the
// other cards below it.
func (u *ui) decision(g *grid, x, y, w, h int) {
	p, o := u.p, u.opening()
	ix, iw := x+2, w-4
	b := u.emptyFrame()
	if o.ask != nil {
		b = u.frame(o.ask)
		if list := u.open(); len(list) > 1 && o.phase != 1 {
			b.right = strings.TrimSuffix(num(max(place(list, o.ask.ID), 0)+1)+" / "+num(len(list))+" · "+b.right, " · ")
		}
	}
	u.box(g, x, y, w, h, b)
	yy := y + 1
	if !u.receiptHere() {
		yy += u.drawReceipt(g, x+1, yy, w-2)
	}
	if o.ask == nil {
		u.calm(g, ix, yy+1, iw)
		if n := len(u.quiet()); n > 0 {
			u.queue(g, x+1, y+h-1-n, w-2, n, o)
		}
		return
	}
	qh := u.at.queue
	c, rows := u.card(o.ask, iw, y+h-1-yy-qh, o, p.Panel, p.Bg, false)
	full := rows
	switch o.phase { // the card closes row by row, then the next one opens
	case 1:
		rows = int(math.Round(float64(rows) * (1 - ease(o.part))))
	case 2:
		rows = max(1, int(math.Round(float64(rows)*ease(o.part))))
	}
	rows = min(rows, y+h-1-qh-yy)
	g.Blit(c, ix, yy, 0, rows)
	if o.phase > 1 {
		g.Fade(ix, yy, iw, rows, (1-o.part)*.6)
	}
	if c.Row >= 0 && c.Row < rows && full > 0 {
		g.Row, g.Col = yy+c.Row, ix+c.Col
	}
	if qh == 0 {
		return
	}
	qy := y + h - 1 - qh
	l := look{Bg: p.Bg}
	g.Set(x, qy, "├", b.line, l)
	g.Set(x+w-1, qy, "┤", b.line, l)
	for i := 1; i < w-1; i++ {
		g.Set(x+i, qy, "─", p.Line, look{Bg: p.Panel})
	}
	g.Text(x+2, qy, " "+u.words.T("queue")+" ", p.Mut, look{})
	u.queue(g, x+1, qy+1, w-2, qh-1, o)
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

func (u *ui) fleetPanel(g *grid, x, y, w, h int) {
	p, t := u.p, u.words.T
	run, bad := 0, 0
	for _, a := range u.snap.Agents {
		switch a.State {
		case model.Run:
			run++
		case model.Bad:
			bad++
		}
	}
	z := u.zone("crew", u.toFleet)
	b := box{line: p.BRun, title: t("fleet"), key: "a", titleZone: z, right: num(run) + " " + t("working")}
	switch {
	case bad > 0:
		b.right, b.rightInk = num(bad)+" "+t("stuck")+" · "+b.right, p.Bad
	case run > 0:
		b.rightInk = p.Run
	}
	if u.pane {
		b.line = p.Run
	}
	if len(u.snap.Agents) == 0 {
		b.right = ""
	}
	u.box(g, x, y, w, h, b)
	if len(u.snap.Agents) == 0 {
		g.Text(x+2, y+2, cut(t("noFleet"), w-4), p.Mut, look{})
		return
	}
	u.fleet(g, x+2, y+1, w-4, h-2)
}

func (u *ui) quotaPanel(g *grid, x, y, w, h int) {
	p, t, now := u.p, u.words.T, u.now().Unix()
	z := u.zone("quota", func() { u.toggle("quota") })
	bg, edge := p.Bg, p.BDone
	if u.hot(z) {
		bg, edge = p.Panel, p.Done
	}
	down, since := u.quotaDown()
	b := box{bg: bg, line: edge, title: t("quotaName"), key: "q", titleZone: z}
	var low *model.Account
	known := false
	for i := range u.snap.Accounts {
		a := &u.snap.Accounts[i]
		known = known || a.Known
		if a.Low && a.Known && low == nil {
			low = a
		}
	}
	switch {
	case down:
		b.right = t("unknown")
	case low != nil:
		b.right, b.rightInk, b.rightAt = low.Name+" "+num(low.Left)+"%", p.Amount(float64(low.Left)/100), bold
	case known:
		b.right = t("enough")
	}
	u.box(g, x, y, w, h, b)
	ix, iw := x+2, w-4
	nw := u.accountNames(iw / 5)
	bw := max(8, iw-nw-18)
	for i, a := range u.accounts(h - 3) {
		if i >= h-3 {
			break
		}
		yy := y + 1 + i
		ink, at := p.Mut, paint.Attr(0)
		if a.Low {
			ink, at = p.Ink, bold
		}
		g.Text(ix, yy, cut(a.Name, nw), ink, look{At: at})
		u.accountMeter(g, ix+nw+1, yy, bw, &a, down)
		if a.NoLogin {
			g.Fill(ix+nw+1, yy, iw-nw-1, 1, bg, 0)
			g.Text(ix+nw+1, yy, cut(t("loginGone"), iw-nw-1), p.You, look{})
			continue
		}
		value, vi := num(int(math.Round(u.leftOf(&a))))+"%", p.Amount(u.leftOf(&a)/100)
		if down || !a.Known {
			value, vi = "?", p.Mut
		}
		g.Right(ix+nw+bw+6, yy, value, vi, look{At: bold})
		px := u.pips(g, ix+nw+bw+8, yy, &a, 1, max(0, min(5, ix+iw-(ix+nw+bw+8))), p.Faint)
		if a.Expiring > 0 {
			di, at := u.resetInk(&a)
			for _, d := range []string{u.words.Day(a.Expires) + " " + say.HM(a.Expires), u.words.Day(a.Expires)} {
				if di == p.Mut {
					di = p.Faint
				}
				if px+1+wd(d) <= ix+iw {
					g.Text(px+1, yy, d, di, look{At: at})
					break
				}
			}
		}
	}
	ending := u.words.Ending(u.snap.Accounts, now, iw)
	ly := min(y+h-2, y+1+max(1, len(u.snap.Accounts))) // right below them, also in a tall panel
	switch {
	case down:
		g.Text(ix, ly, "✕", p.Bad, look{})
		s := t("sourceDown", "n", "quota")
		if since > 0 {
			s += " " + t("since", "t", u.words.When(since, now, false))
		}
		g.Text(ix+2, ly, cut(s, iw-2), p.Mut, look{})
	case ending != "":
		g.Text(ix, ly, cut(ending, iw), p.You, look{At: bold})
	case low != nil:
		g.Text(ix, ly, cut(low.Name+" "+u.forecast(low), iw), p.You, look{})
	case known:
		g.Text(ix, ly, cut(t("noneLow"), iw), p.Faint, look{})
	default:
		g.Text(ix, y+1, cut(t("noQuota"), iw), p.Mut, look{})
	}
	g.Zone(x, y, w, h, z)
}

func (u *ui) quotaDown() (bool, int64) {
	for _, s := range u.snap.Sources {
		if s.Name == "quota" && s.State == "down" {
			return true, s.At
		}
	}
	return false, 0
}

// accountNames is the room for the names: what the longest one needs, up to most.
func (u *ui) accountNames(most int) int {
	n := 7
	for _, a := range u.snap.Accounts {
		n = max(n, min(wd(a.Name), most))
	}
	return n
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

// leftOf is what an account has left, on its way when it was filled just now.
func (u *ui) leftOf(a *model.Account) float64 {
	if u.on(refilling, a.Name) {
		return u.refillFrom + (float64(a.Left)-u.refillFrom)*ease(u.part(refilling))
	}
	return float64(a.Left)
}

func (u *ui) accountMeter(g *grid, x, y, w int, a *model.Account, down bool) {
	v, ink := u.leftOf(a), color(0)
	if down || !a.Known {
		v, ink = 0, u.p.Line2
	}
	u.meter(g, x, y, w, v, ink, 0)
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

// nextPanel is what comes, and one line that says whether the work is in hand.
func (u *ui) nextPanel(g *grid, x, y, w, h int) {
	p, t, now := u.p, u.words.T, u.now().Unix()
	z, wz := u.zone("next", func() { u.toggle("dates") }), u.zone("nav:work", func() { u.toggle("work") })
	bg, edge := p.Bg, p.BVio
	if u.hot(z) {
		bg, edge = p.Panel, p.Vio
	}
	all := u.dates()
	b := box{bg: bg, line: edge, title: t("dates"), key: "d", titleZone: z}
	if len(all) > 0 {
		b.right = t("nDates", "n", num(len(all)))
	}
	u.box(g, x, y, w, h, b)
	ix, iw, yy := x+2, w-4, y+1
	last := ""
	coming := 0
	for i := range all {
		d := &all[i]
		if d.When == 0 || d.Timed && d.When < now || say.DayOf(d.When, now) < 0 {
			continue
		}
		coming++
		if yy >= y+h-3 {
			break
		}
		day, today := u.dayWord(d), say.DayOf(d.When, now) == 0
		ink, at := p.Mut, paint.Attr(0)
		if today {
			ink, at = p.Vio, bold
		}
		if day != last {
			g.Text(ix, yy, cut(day, 8), ink, look{At: at})
		}
		last = day
		clock, ci := "  ·", p.Faint
		if d.Timed {
			clock, ci = say.HM(d.When), p.Mut
			if today {
				ci = p.Ink
			}
		}
		g.Text(ix+9, yy, clock, ci, look{})
		left, end := "", ix+iw
		if today {
			left = u.left(d)
		}
		if left != "" {
			g.Right(end, yy, left, p.Vio, look{})
			end -= wd(left) + 1
		}
		ti := p.Ink
		if d.Tentative || d.From == "quota" {
			ti = p.Mut
		}
		g.Text(ix+15, yy, cut(d.Title, end-ix-15), ti, look{})
		if u.on(arriving, d.ID) {
			g.Fade(ix, yy, iw, 1, (1-u.part(arriving))*.9)
		}
		yy++
	}
	if coming == 0 && h > 3 {
		g.Text(ix, y+1, cut(t("noNext"), iw), p.Faint, look{})
	}
	g.Zone(x, y, w, h-2, z)
	ly := y + h - 2
	hb := bg
	wi := p.Mut
	if u.hot(wz) {
		hb, wi = p.Raise, p.Ink
	}
	g.Fill(x+1, ly, w-2, 1, hb, wz)
	xx := ix
	if !u.narrow {
		xx = g.Text(xx, ly, "l", p.Key, look{At: bold}) + 1
	}
	xx = g.Text(xx, ly, t("ledger"), wi, look{}) + 2
	n, stale := u.tally()
	if stale > 0 {
		s := t("nStale", "n", num(stale))
		g.Text(xx, ly, "◌ ", p.Mut, look{})
		g.Text(xx+2, ly, cut(s, ix+iw-xx-2), p.Ink, look{})
		return
	}
	for _, c := range []struct {
		sign string
		ink  color
		n    int
		word string
	}{{"✓", p.Done, n["done"], t("done")}, {"●", p.Run, n["running"], t("nRun")}, {"○", p.Mut, n["others"], t("nOthers")}} {
		if xx+4+wd(c.word)+wd(num(c.n)) > ix+iw {
			break
		}
		g.Text(xx, ly, c.sign, c.ink, look{})
		xx = g.Text(xx+2, ly, num(c.n), p.Ink, look{At: bold})
		xx = g.Text(xx+1, ly, c.word, p.Mut, look{}) + 2
	}
}

// compact is for a phone with its keyboard open: only the card.
func (u *ui) compact(g *grid) {
	if u.typing == "date" {
		u.datesPage(g, 1, 0, g.W-2, g.H)
		return
	}
	o := u.opening()
	if o.ask == nil {
		u.status(g, 1, 0, g.W-2)
		n := u.drawReceipt(g, 0, 2, g.W)
		u.calm(g, 1, 2+n, g.W-2)
		return
	}
	h := g.H
	if u.toast != "" || u.done != nil && u.part(undoing) < 1 {
		h--
	}
	c, rows := u.card(o.ask, g.W-2, h, o, u.p.Bg, u.p.Panel, false)
	g.Blit(c, 1, 0, 0, min(rows, h))
	if c.Row >= 0 && c.Row < h {
		g.Row, g.Col = c.Row, c.Col+1
	}
	switch {
	case u.toast != "":
		u.drawToast(g, 1, g.H-1, g.W-2)
	case h < g.H:
		last := paint.New(g.W, 3, u.p.Bg)
		u.drawReceipt(last, 0, 0, g.W)
		g.Blit(last, 0, h, 0, 1)
	}
}

// phone shows the same panels in one column, the decision first.
func (u *ui) phone(g *grid) {
	p, W := u.p, g.W
	view := g.H - u.foot(g) // the foot stays, in reach of a thumb
	if u.view != "" {
		u.page(g, 0, 0, W, view)
		return
	}
	o := u.opening()
	// The last column is for the thumb of the scroll bar.
	d, bw := paint.New(W, 160+len(u.open())+len(u.snap.Agents)*2, p.Bg), W-1
	u.status(d, 1, 0, W-2)
	if down, _ := u.quotaDown(); !down { // a reset that ends today is seen without a scroll
		if s := u.words.Ending(u.snap.Accounts, u.now().Unix(), W-4); s != "" {
			z := u.zone("ending", func() { u.toggle("quota") })
			d.Text(1, 1, "▲", p.You, look{Zn: z})
			d.Text(3, 1, cut(s, W-4), p.You, look{At: bold, Zn: z})
		}
	}
	y := 2
	y += u.drawReceipt(d, 0, y, bw)
	if o.ask != nil {
		c, rows := u.card(o.ask, bw-4, 70, o, p.Panel, p.Bg, true)
		rows--
		switch o.phase {
		case 1:
			rows = int(math.Round(float64(rows) * (1 - ease(o.part))))
		case 2:
			rows = max(1, int(math.Round(float64(rows)*ease(o.part))))
		}
		u.box(d, 0, y, bw, rows+2, u.frame(o.ask))
		d.Blit(c, 2, y+1, 0, rows)
		if o.phase > 1 {
			d.Fade(1, y+1, bw-2, rows, (1-o.part)*.6)
		}
		if c.Row >= 0 && c.Row < rows {
			d.Row, d.Col = y+1+c.Row, 2+c.Col
		}
		y += rows + 2
	} else {
		u.box(d, 0, y, bw, 7, u.emptyFrame())
		u.calm(d, 2, y+2, bw-4)
		y += 7
	}
	if n := u.queueLen(o); n > 0 {
		b := box{line: p.Box, title: u.words.T("queue"), right: num(n)}
		if len(u.quiet()) > 0 {
			b.right = ""
		}
		n = min(n, 12)
		u.box(d, 0, y, bw, n+2, b)
		u.queue(d, 1, y+1, bw-2, n, o)
		y += n + 2
	}
	if n := len(u.snap.Agents); n > 0 {
		h := n*2 + 5
		if u.agent >= 0 {
			h += 3
		}
		u.fleetY = y
		u.fleetPanel(d, 0, y, bw, h)
		y += h
	}
	if n := min(len(u.snap.Accounts), 8); n > 0 {
		u.quotaPanel(d, 0, y, bw, n+3)
		y += n + 3
	}
	if n := min(4, max(1, len(u.dates()))); len(u.snap.Agents) > 0 || len(u.dates()) > 0 {
		u.nextPanel(d, 0, y, bw, n+4)
		y += n + 4
	}
	most := max(0, y-view)
	if d.Row >= 0 { // what is typed stays in sight
		u.scroll = max(min(u.scroll, max(d.Row-2, 0)), d.Row+3-view)
	}
	u.scroll = max(0, min(u.scroll, most))
	if o.phase == 1 || o.phase == 2 {
		u.scroll = 0
	}
	g.Blit(d, 0, 0, u.scroll, view)
	u.breathing = false
	for _, r := range u.breathRows {
		u.breathing = u.breathing || r >= u.scroll && r < u.scroll+view
	}
	if d.Row >= u.scroll && d.Row < u.scroll+view {
		g.Row, g.Col = d.Row-u.scroll, d.Col
	}
	u.thumb(g, W-1, 0, view, y, u.scroll)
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
