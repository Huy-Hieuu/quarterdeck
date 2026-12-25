package watch

import (
	"slices"
	"strings"

	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/paint"
	"github.com/Huy-Hieuu/quarterdeck/internal/say"
)

// The tasks, one group for each mate. At rest a group is short: what truly
// runs now, what is stuck, what waits for the person and what was finished,
// three rows of each at most. What is only parked, or waits for somebody
// else, is one folded line, and so is what comes next. Enter opens one mate
// with every row. The first mate has the rows of the work file, a second mate
// the rows of its own backlog, and an open decision stands with its mate.

// The parts of a group.
const (
	partDoing = iota
	partStuck
	partYou
	partToday
	partWeek
	partWaiting
	partPlanned
	parts
)

const partMost = 3 // rows of a part in a group at rest

var (
	partNames = [parts]string{"bDoing", "bStuck", "bYou", "bToday", "bWeek", "bWaiting", "bPlanned"}
	// The order in a mate that is open: what moves, what does not, what is over, what comes.
	partOrder = [parts]int{partDoing, partStuck, partYou, partWaiting, partToday, partWeek, partPlanned}
)

// mateRow is one piece of work in the group of its mate.
type mateRow struct {
	mate, key, title string
	under, right     string
	waits, last      string // what it waits for, and its last words
	link             string
	account          string // the one its open session uses
	state            string // run, bad, wait, you, done or planned
	part             int
	since, at        int64
	ask              *model.Ask
	lead             bool   // the first row of its part
	more             int    // rows of its part that only the open mate shows
	rest             string // the folded line: what is parked and what comes next
}

// whole reports a row that is a piece of work, not a line that opens more.
func (r *mateRow) whole() bool { return r.more == 0 && r.rest == "" }

type mateLane struct {
	name     string
	from, to int // its rows
	n        [parts]int
}

type board struct {
	lanes []mateLane
	rows  []mateRow // what the page shows
	all   []mateRow // every piece of work, also what is folded
}

// mates builds the groups from the snapshot. It is kept until something
// changes.
func (u *ui) mates() *board {
	if u.mated != nil {
		return u.mated
	}
	t, w, now := u.words.T, u.words, u.now().Unix()
	type lane struct {
		name string
		in   [parts][]mateRow
	}
	var lanes []*lane
	by := map[string]*lane{}
	get := func(name string) *lane {
		l := by[name]
		if l == nil {
			l = &lane{name: name}
			by[name], lanes = l, append(lanes, l)
		}
		return l
	}
	for _, l := range u.snap.Board {
		get(l.Mate)
	}
	first := t("ledger")
	if len(lanes) > 0 {
		first = lanes[0].name
	}
	put := func(r mateRow) { l := get(r.mate); l.in[r.part] = append(l.in[r.part], r) }
	// done files a finished row under today or this week. What is older is not
	// on this page.
	done := func(r *mateRow, at int64) bool {
		day := say.DayOf(at, now)
		if at <= 0 || day > 0 || day < -6 {
			return false
		}
		r.state, r.at, r.part, r.right = model.Done, at, partWeek, w.Weekday(at)
		if day == 0 {
			r.part, r.right = partToday, ""
			if hm := say.HM(at); hm != "00:00" { // a backlog only knows the day
				r.right = hm
			}
		}
		return true
	}
	open := u.open()
	asked := map[string]bool{}
	for _, a := range open {
		asked[a.Task] = a.Task != ""
	}
	filed := false // the work file has the rows of the first mate
	if pl := u.snap.Plan; pl != nil {
		for i := range pl.Work {
			j := &pl.Work[i]
			r := mateRow{mate: j.Mate, key: j.Title, title: j.Title, since: j.At, waits: j.Waits, last: j.Act}
			if r.mate == "" {
				r.mate, filed = first, true
			}
			var about []string
			for _, s := range []string{j.Group, j.Waits, j.Act} {
				if s != "" {
					about = append(about, s)
				}
			}
			r.under = strings.Join(about, " · ")
			if j.Proof != nil {
				r.link = j.Proof.URL
			}
			state, ask, word, ok := u.standing(j, open)
			if !ok {
				continue
			}
			r.ask = ask
			switch state {
			case "running":
				r.state, r.right = model.Run, j.Group
			case "others":
				r.state, r.part, r.right = model.Wait, partWaiting, cut(j.Waits, 16)
				if j.At > 0 {
					r.right = strings.TrimPrefix(r.right+" · "+w.Span(now-j.At), " · ")
				}
				if word != "" {
					r.right = u.inSmall(word)
				}
			case "you":
				r.state, r.part, r.right = model.You, partYou, j.Group
			case "planned":
				r.state, r.part = model.Planned, partPlanned
				if j.When > 0 {
					r.right = w.DayMonth(j.When)
				}
			case "done":
				if !done(&r, j.At) {
					continue
				}
			default:
				continue
			}
			put(r)
		}
	}
	for _, l := range u.snap.Board {
		if filed && l.Mate == first {
			continue
		}
		for _, p := range l.Rows {
			r := mateRow{mate: l.Mate, key: p.Key, title: p.Title, since: p.Since, at: p.At, state: p.State}
			r.account = u.accountOf(l.Mate, p.Key)
			k := u.task(p.Key)
			if k != nil {
				r.under, r.last, r.waits = k.Now, k.Now, k.Label
				if len(k.Links) > 0 {
					r.link = k.Links[0].URL
				}
			}
			switch p.State {
			case model.Done:
				if !done(&r, p.At) {
					continue
				}
			case model.You:
				if asked[p.Key] {
					continue
				}
				r.part = partYou
			case model.Planned:
				r.part = partPlanned
			default:
				switch p.State {
				case model.Run:
				case model.Bad:
					r.part = partStuck
				default: // parked, or it waits for somebody else
					r.state, r.part = model.Wait, partWaiting
				}
				if p.Since > 0 && now > p.Since {
					r.right = w.Span(now - p.Since)
				}
				if k != nil && k.Label != "" && p.State != model.Run {
					r.right = strings.TrimSuffix(k.Label+" · "+r.right, " · ")
				}
			}
			put(r)
		}
	}
	for _, a := range open {
		if u.dueOf(a) != nil || a.Work { // a row of the work file is there already
			continue
		}
		r := mateRow{mate: a.Agent, key: a.ID, title: a.Question, state: model.You, part: partYou, ask: a, since: a.Since, last: a.What}
		if r.mate == "" {
			r.mate = first
		}
		if s := u.age(a); s != "" {
			r.right = t("waitsAge", "t", s)
		}
		r.under, _ = u.project(a)
		put(r)
	}
	// The mate that needs the person comes first, then the one with the most
	// that runs.
	slices.SortStableFunc(lanes, func(a, b *lane) int {
		if d := len(b.in[partYou]) - len(a.in[partYou]); d != 0 {
			return d
		}
		return len(b.in[partDoing]) - len(a.in[partDoing])
	})
	if by[u.mateOpen] == nil {
		u.mateOpen = ""
	}
	b := &board{}
	for _, l := range lanes {
		ml := mateLane{name: l.name, from: len(b.rows)}
		for k := range l.in {
			list := l.in[k]
			ml.n[k] = len(list)
			switch k {
			case partYou: // the decisions first
				slices.SortStableFunc(list, func(a, b mateRow) int { return btoi(a.ask == nil) - btoi(b.ask == nil) })
			case partToday, partWeek, partDoing, partStuck: // what moved last comes first
				slices.SortStableFunc(list, func(a, b mateRow) int { return int(b.at - a.at) })
			}
			b.all = append(b.all, list...)
		}
		show := func(k, most int) int {
			list := l.in[k]
			for i, r := range list[:min(len(list), most)] {
				r.lead = i == 0
				b.rows = append(b.rows, r)
			}
			return min(len(list), most)
		}
		switch {
		case u.mateOpen == l.name:
			for _, k := range partOrder {
				show(k, len(l.in[k]))
			}
		case u.mateOpen != "":
			continue
		default:
			for _, k := range []int{partDoing, partStuck, partYou} {
				if n := show(k, partMost); n < len(l.in[k]) {
					b.rows = append(b.rows, mateRow{mate: l.name, part: k, more: len(l.in[k]) - n})
				}
			}
			n := show(partToday, partMost) // what was finished is one part of three rows
			n += show(partWeek, partMost-n)
			if more := ml.n[partToday] + ml.n[partWeek] - n; more > 0 {
				b.rows = append(b.rows, mateRow{mate: l.name, part: partWeek, more: more})
			}
			var rest []string
			for _, k := range []int{partWaiting, partPlanned} {
				if ml.n[k] > 0 {
					rest = append(rest, t(partNames[k])+" "+num(ml.n[k]))
				}
			}
			if len(rest) > 0 {
				b.rows = append(b.rows, mateRow{mate: l.name, part: partWaiting, rest: strings.Join(rest, "  ·  ")})
			}
		}
		ml.to = len(b.rows)
		b.lanes = append(b.lanes, ml)
	}
	u.mated = b
	return b
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// rowsSay reports a page whose chosen row has more to say than fits in it.
func (u *ui) rowsSay() bool { return u.view == "tasks" || u.view == "fleet" && u.withCrew() }

// aboutTask reports that the pane beside such a page says what the chosen row
// is about: there is no talk with the agent in it yet.
func (u *ui) aboutTask() bool {
	return u.rowsSay() && u.askBeside && len(u.asks[u.section()]) == 0 && u.running == nil
}

// detail is what the pane says then. It returns the rows it took.
func (u *ui) detail(g *grid, x, y, w, h int) int {
	if u.view == "fleet" {
		return u.crewDetail(g, x, y, w, h)
	}
	return u.taskDetail(g, x, y, w, h)
}

// mateRowAt is the chosen row of the tasks.
func (u *ui) mateRowAt() *mateRow {
	if b := u.mates(); u.view == "tasks" && u.sel >= 0 && u.sel < len(b.rows) {
		return &b.rows[u.sel]
	}
	return nil
}

func (u *ui) tasksKey(name string) bool {
	switch name {
	case "down":
		u.step(1)
	case "up":
		u.step(-1)
	case "enter":
		u.openMate(u.sel)
	case "right":
		if r := u.mateRowAt(); r != nil && u.mateOpen == "" {
			u.toMate(r.mate)
		}
	case "left":
		if u.mateOpen == "" {
			return false
		}
		u.toMate("")
	default:
		return false
	}
	return true
}

// toMate opens one mate with all its rows, or with "" goes back to all of
// them. The chosen row stays the chosen one when it is still there.
func (u *ui) toMate(name string) {
	was, key, part := u.mateOpen, "", -1
	if r := u.mateRowAt(); r != nil {
		key, part = r.key, r.part
		if name == "" {
			name, was = "", r.mate
		}
	}
	u.mateOpen, u.mated, u.down = name, nil, 0
	b := u.mates()
	u.sel = -1
	for i := range b.rows {
		r := &b.rows[i]
		switch {
		case r.mate != was && r.mate != name:
		case key != "" && r.key == key && r.whole():
			u.sel = i
			return
		case u.sel < 0 || r.part == part && b.rows[u.sel].part != part: // else the first row of the same part, else of the mate
			u.sel = i
		}
	}
}

// openMate opens what a row stands for: its mate with all rows, and in an
// open mate the decision or the link of the row.
func (u *ui) openMate(i int) {
	list := u.mates().rows
	if i < 0 || i >= len(list) {
		return
	}
	u.sel = i
	switch r := list[i]; {
	case u.mateOpen == "":
		u.toMate(r.mate)
	case r.ask != nil, r.link != "":
		u.openRow(&row{ask: r.ask, link: r.link})
	}
}

// partSign is the mark of a row, and its colour.
func (u *ui) partSign(r *mateRow) (string, color) {
	switch r.state {
	case model.Planned:
		return "·", u.p.Faint
	case model.Wait:
		return "○", u.p.Mut
	}
	return u.signOf(r.state)
}

// matesPage draws the groups. The chosen row shows one line more where no
// pane beside the page says it.
func (u *ui) matesPage(g *grid, x, y, w, h int) {
	p, t := u.p, u.words.T
	b := u.mates()
	if u.narrow && len(u.asks["tasks"]) == 0 && u.typing != "ask" { // the other lists stay in reach of the thumb, until the talk needs the rows
		h -= 4
		u.tiles(g, x, y+h+1, w)
	}
	if len(b.rows) == 0 && u.mateOpen == "" {
		g.Text(x, y, cut(t("noTasks"), w), p.Mut, look{})
		return
	}
	u.sel = min(u.sel, len(b.rows)-1)
	gw := 0
	for _, n := range partNames {
		gw = max(gw, wd(t(n)))
	}
	gw += 2
	if w < 56 { // the names of the parts stand above their rows
		gw = 0
	}
	var list []piece
	top, end, at := -1, -1, 0
	add := func(k piece) { list, at = append(list, k), at+k.rows }
	if u.mateOpen != "" { // the way back to all of them
		add(piece{2, func(g *grid, y int) {
			z := u.zone("mates:all", func() { u.toMate("") })
			g.Zone(0, y, wd(t("allMates"))+5, 1, z)
			e := g.Text(1, y, "←", p.Key, look{At: bold, Zn: z})
			g.Text(e+1, y, t("allMates"), p.Mut, look{At: under0(u.hot(z)), Zn: z})
		}})
	}
	for _, l := range b.lanes {
		if u.mateOpen != "" && l.name != u.mateOpen {
			continue
		}
		add(piece{1, func(g *grid, y int) {
			right := paint.New(w, 1, p.Bg)
			rx := 0
			for _, c := range []struct {
				n    int
				mark string
				ink  color
			}{{l.n[partDoing], "●", p.Run}, {l.n[partStuck], "✕", p.Bad}, {l.n[partYou], "◆", p.You}, {l.n[partToday] + l.n[partWeek], "✓", p.Done}} {
				if c.n == 0 {
					continue
				}
				rx = right.Text(rx, 0, c.mark+" ", c.ink, look{})
				rx = right.Text(rx, 0, num(c.n), p.Mut, look{}) + 2
			}
			rx = max(rx-2, 0)
			if l.from == l.to {
				rx = right.Text(0, 0, t("idleMate"), p.Faint, look{})
			}
			z := u.zone("mate:"+l.name, func() {
				if u.mateOpen == "" {
					u.sel = l.from
					u.toMate(l.name)
				}
			})
			g.Zone(0, y, w+2, 1, z)
			e := g.Text(1, y, cut(l.name, w-rx-4), p.Ink, look{At: bold | under0(u.hot(z) && u.mateOpen == ""), Zn: z})
			if s := u.accountOf(l.name, ""); s != "" && w-rx-4-e > 6 {
				e = g.Text(e, y, cut(" · "+s, w-rx-4-e), p.Mut, look{Zn: z})
			}
			for i := e + 1; i < w-rx; i++ {
				g.Set(i, y, "─", p.Line, look{Zn: z})
			}
			g.Blit(right, w+1-rx, y, 0, 1)
		}})
		for i := l.from; i < l.to; i++ {
			r, on := &b.rows[i], u.sel == i
			if r.lead && gw == 0 {
				name, ink := t(partNames[r.part]), p.Mut
				if r.part == partYou {
					ink = p.You
				}
				add(piece{1, func(g *grid, y int) { g.Text(2, y, name, ink, look{}) }})
			}
			under := fold(r.under, w-gw-4, 2)
			if !on || r.under == "" || !r.whole() || u.askBeside {
				under = nil
			}
			if on {
				top, end = at, at+1+len(under)
			}
			add(piece{1 + len(under), func(g *grid, y int) {
				z := u.zone("mate:"+num(i), func() {
					if u.sel == i || !r.whole() {
						u.openMate(i)
					} else {
						u.sel = i
					}
				})
				rows := 1 + len(under)
				switch {
				case on:
					g.Fill(0, y, w+2, rows, p.Sel, z)
					for j := range rows {
						g.Set(0, y+j, "▎", p.Run, look{})
					}
				case u.hot(z):
					g.Fill(0, y, w+2, rows, p.Raise, z)
				default:
					g.Zone(0, y, w+2, rows, z)
				}
				u.markRow(g, 0, y, w+2, rows, r.key)
				if r.lead && gw > 0 {
					ink := p.Mut
					switch r.part {
					case partYou:
						ink = p.You
					case partStuck:
						ink = p.Bad
					}
					g.Text(2, y, t(partNames[r.part]), ink, look{})
				}
				tx := 2 + gw
				if gw == 0 {
					tx = 3
				}
				switch {
				case r.more != 0:
					g.Text(tx+2, y, t("moreRows", "n", num(r.more)), p.Mut, look{At: under0(u.hot(z) || on)})
					return
				case r.rest != "":
					g.Text(tx, y, "○", p.Faint, look{})
					g.Text(tx+2, y, cut(r.rest, w-tx-2), p.Mut, look{At: under0(u.hot(z))})
					return
				}
				mark, mi := u.partSign(r)
				ti, at := p.Ink, paint.Attr(0)
				switch r.state {
				case model.Done, model.Planned, model.Wait:
					ti = p.Mut
				case model.You:
					at = bold
				}
				right := cut(r.right, max(0, min(max(w/3, 26), w-tx-18)))
				if r.account != "" {
					right = strings.TrimSuffix(cut(r.account, 14)+" · "+right, " · ")
				}
				g.Text(tx, y, mark, mi, look{})
				g.Text(tx+2, y, cut(r.title, w-tx-2-wd(right)-1), ti, look{At: at})
				ri := p.Mut
				if r.state == model.Bad {
					ri = p.Bad
				}
				g.Right(w+1, y, right, ri, look{})
				for j, s := range under {
					g.Text(tx+2, y+1+j, s, p.Mut, look{})
				}
			}})
		}
		add(gap(1))
	}
	if top >= 0 { // the chosen row stays in sight, with the name of its mate when that fits
		u.down = max(min(u.down, top-1), end-h)
	}
	u.column(g, x, y, w, h, list[:len(list)-1])
}

// taskDetail says all there is about the chosen row, in the pane beside the
// tasks: how it stands, what it waits for, its last words and its link. It
// returns the rows it took.
func (u *ui) taskDetail(g *grid, x, y, w, h int) int {
	p, t, now := u.p, u.words.T, u.now().Unix()
	r := u.mateRowAt()
	if r == nil || h < 3 || w < 20 {
		return 0
	}
	type row struct {
		label, text string
		in          int // where the text starts
		ink         color
		at          paint.Attr
		do          func()
	}
	var list []row
	say := func(label, text string, ink color, most int) {
		in := wd(label) + btoi(label != "")
		for i, s := range fold(text, w-2-in, most) {
			l := row{text: s, ink: ink, in: in}
			if i == 0 {
				l.label = label
			}
			list = append(list, l)
		}
	}
	if !r.whole() { // a line that stands for more: what its mate has
		say("", r.mate, p.Ink, 1)
		list[0].at = bold
		for _, l := range u.mates().lanes {
			if l.name != r.mate {
				continue
			}
			for _, k := range partOrder {
				if l.n[k] > 0 {
					say("", t(partNames[k])+" "+num(l.n[k]), p.Mut, 1)
				}
			}
		}
		say("", "⏎ "+t("openMate"), p.Faint, 1)
	} else {
		say("", r.title, p.Ink, 3)
		for i := range list {
			list[i].at = bold
		}
		mark, mi := u.partSign(r)
		state := t(partNames[r.part])
		switch {
		case r.state == model.Done && r.at > 0:
			state = t("done") + " " + u.words.DateWord(r.at, now, true)
		case r.since > 0 && now > r.since:
			state += " · " + u.words.Span(now-r.since)
		}
		list = append(list, row{label: mark, text: cut(state, w-4), ink: mi, in: 2})
		say("", r.mate, p.Mut, 1)
		list = append(list, row{})
		lw := max(wd(t("dWaits")), wd(t("dLast")), wd(t("dLink")), wd(t("dAccount")))
		pad := func(s string) string { return s + strings.Repeat(" ", lw-wd(s)) }
		if r.waits != "" && r.state != model.Done && r.state != model.Run {
			say(pad(t("dWaits")), r.waits, p.Ink, 2)
		}
		switch {
		case r.last == "" || r.last == r.waits:
		case r.ask != nil: // what the decision is about, in the words of its card
			say("", r.last, p.Ink, 6)
		default:
			say(pad(t("dLast")), r.last, p.Ink, 5)
		}
		if r.account != "" {
			say(pad(t("dAccount")), r.account, p.Ink, 1)
		}
		if r.link != "" {
			say(pad(t("dLink")), "↗ "+cut(shortURL(r.link), w-5-lw), p.Run, 1)
			list[len(list)-1].do = func() { u.browse(r.link) }
		}
		if r.ask != nil {
			list = append(list, row{}, row{text: "⏎ " + t("openAsk"), ink: p.Faint})
		}
	}
	list = list[:min(len(list), h)]
	for i, l := range list {
		k := look{At: l.at}
		if l.do != nil {
			k.Zn = u.zone("detail:"+num(i), l.do)
			k.At |= under0(u.hot(k.Zn))
			g.Zone(x, y+i, w, 1, k.Zn)
		}
		if l.label != "" {
			ink := p.Mut
			if wd(l.label) == 1 { // the sign of its state
				ink = l.ink
			}
			g.Text(x+1, y+i, l.label, ink, look{})
		}
		g.Text(x+1+l.in, y+i, l.text, l.ink, k)
	}
	return len(list)
}

func under0(on bool) paint.Attr {
	if on {
		return under
	}
	return 0
}

// tiles are the other lists, at the foot of the page of a phone.
func (u *ui) tiles(g *grid, x, y, w int) {
	p, t := u.p, u.words.T
	tiles := []struct{ mark, word, view string }{{"◆", t("dates"), "dates"}, {"✓", t("ledger"), "work"}, {"≡", t("week"), "week"}}
	tw := w / 3
	for i, k := range tiles {
		tile := paint.New(tw, 3, p.Bg)
		u.slab(tw-2, 1, "go:"+k.view, func() { u.show(k.view) }, func(g *grid, y int, l look) {
			s := k.mark + " " + k.word
			if wd(s) > tw {
				s = cut(k.word, tw)
			}
			l.At = bold
			g.Text((tw-wd(s))/2, y, s, p.Ink, l)
		}).draw(tile, 0)
		g.Blit(tile, x-1+i*(tw+1), y, 0, 3)
	}
}
