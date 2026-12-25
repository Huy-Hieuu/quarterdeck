package watch

import (
	"slices"
	"strings"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/agent"
	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/paint"
)

// The team, with every task its mates hold: what they do, what waits and for
// whom, and what is done and can be cleared. Every mate is one heading that
// folds. A task is cleared by its own mate, after a yes to the list of names.

const crewMost = 5 // waiting tasks an open mate shows before the rest folds away

// withCrew reports that the team command said which tasks the mates hold, so
// that the page of the team shows them.
func (u *ui) withCrew() bool { return u.snap != nil && u.snap.Team != nil }

// crewRow is a row that can be chosen: a mate, one of its tasks, or the rest
// of what waits.
type crewRow struct {
	key  string
	mate *model.Crew
	task *model.CrewTask
	more int
	head string // the name of the group that starts here
}

// crewCount says how many tasks of a mate run, wait and are done.
func crewCount(m *model.Crew) (n [3]int) {
	for i := range m.Tasks {
		n[crewPart(&m.Tasks[i])]++
	}
	return n
}

func crewPart(t *model.CrewTask) int {
	switch t.State {
	case model.CrewDoing:
		return 0
	case model.CrewWaiting:
		return 1
	}
	return 2
}

var crewParts = [3]string{"crewDoing", "crewWaiting", "crewDone"}

func restOf(mate string) string { return mate + "/+" }

// crewOpen reports whether a mate shows its tasks: as the person left it, else
// when something of it runs or is done.
func (u *ui) crewOpen(m *model.Crew) bool {
	if open, ok := u.folds[m.Name]; ok {
		return open
	}
	n := crewCount(m)
	return n[0]+n[2] > 0
}

func (u *ui) foldCrew(key string, open bool) {
	if u.folds == nil {
		u.folds = map[string]bool{}
	}
	u.folds[key] = open
}

// crewRows are the rows from top to bottom: the mates that work now first.
func (u *ui) crewRows() (out []crewRow) {
	if !u.withCrew() {
		return nil
	}
	mates := make([]*model.Crew, len(u.snap.Team))
	for i := range mates {
		mates[i] = &u.snap.Team[i]
	}
	slices.SortStableFunc(mates, func(a, b *model.Crew) int {
		return btoi(crewCount(b)[0] > 0) - btoi(crewCount(a)[0] > 0)
	})
	for _, m := range mates {
		out = append(out, crewRow{key: m.Name, mate: m})
		if !u.crewOpen(m) {
			continue
		}
		n := crewCount(m)
		for part, name := range crewParts {
			most := n[part]
			if part == 1 && most > crewMost+1 && !u.folds[restOf(m.Name)] { // one more row is no less than the line that names it
				most = crewMost
			}
			shown := 0
			for i := range m.Tasks {
				if crewPart(&m.Tasks[i]) != part || shown == most {
					continue
				}
				r := crewRow{key: m.Tasks[i].ID, mate: m, task: &m.Tasks[i]}
				if shown == 0 {
					r.head = name
				}
				out, shown = append(out, r), shown+1
			}
			if shown < n[part] {
				out = append(out, crewRow{key: restOf(m.Name), mate: m, more: n[part] - shown})
			}
		}
	}
	return out
}

// crewAt is the chosen row.
func (u *ui) crewAt() *crewRow {
	if list := u.crewRows(); u.view == "fleet" && u.sel >= 0 && u.sel < len(list) {
		return &list[u.sel]
	}
	return nil
}

// toCrew chooses the row with this key. It reports whether it is there.
func (u *ui) toCrew(key string) bool {
	i := slices.IndexFunc(u.crewRows(), func(r crewRow) bool { return r.key == key })
	if i >= 0 {
		u.sel = i
	}
	return i >= 0
}

// keepCrew remembers the chosen row. What it returns finds it again in the
// next snapshot: a key must never open another row.
func (u *ui) keepCrew() func() {
	r := u.crewAt()
	return func() {
		u.wipe = slices.DeleteFunc(u.wipe, func(id string) bool { return !slices.Contains(u.clearable(""), id) })
		if len(u.wipe) == 0 {
			u.wipe = nil
		}
		if r != nil && !u.toCrew(r.key) && !u.toCrew(r.mate.Name) {
			u.sel = -1
		}
	}
}

// clearable are the tasks of a mate that can be cleared, or with "" of all.
func (u *ui) clearable(mate string) (out []string) {
	if !u.snap.Can.Clear {
		return nil
	}
	for i := range u.snap.Team {
		m := &u.snap.Team[i]
		for k := range m.Tasks {
			if m.Tasks[k].Clear && (mate == "" || mate == m.Name) {
				out = append(out, m.Tasks[k].ID)
			}
		}
	}
	return out
}

// ---- keys

func (u *ui) crewKey(name string) bool {
	if u.wipe != nil {
		switch name {
		case "down":
			u.down++
		case "up":
			u.down = max(0, u.down-1)
		case "left":
			u.wipe = nil
		case "right", "enter": // the last step takes a y, not the key that was just pressed
		default:
			return false
		}
		return true
	}
	r := u.crewAt()
	switch name {
	case "down":
		u.step(1)
	case "up":
		u.step(-1)
	case "enter":
		u.crewEnter(max(u.sel, 0))
	case "right":
		if r == nil || r.task != nil || r.more == 0 && u.crewOpen(r.mate) {
			return false
		}
		u.crewEnter(u.sel)
	case "left":
		switch {
		case r == nil || r.key == r.mate.Name && !u.crewOpen(r.mate):
			return false
		case r.key == r.mate.Name:
			u.foldCrew(r.key, false)
		default: // from a task to its mate
			u.toCrew(r.mate.Name)
		}
	default:
		return false
	}
	return true
}

// crewEnter does what a row is for: a mate folds or opens, the rest unfolds, a
// task that is done asks whether to clear it, and any other opens its link.
func (u *ui) crewEnter(i int) {
	list := u.crewRows()
	if i >= len(list) {
		return
	}
	u.sel = i
	switch r := &list[i]; {
	case r.more > 0:
		u.foldCrew(r.key, true)
	case r.task == nil:
		u.foldCrew(r.key, !u.crewOpen(r.mate))
	case r.task.Clear:
		u.askClear([]string{r.key})
	case len(r.task.Links) > 0:
		u.browse(r.task.Links[0].URL)
	}
}

// clearRow asks for what the chosen row stands for: the task, all that is done
// of the mate, or without a row all there is.
func (u *ui) clearRow() {
	r, t := u.crewAt(), u.words.T
	switch {
	case r == nil:
		u.askClear(u.clearable(""))
	case r.task == nil:
		u.askClear(u.clearable(r.mate.Name))
	case r.task.Clear:
		u.askClear([]string{r.key})
	default:
		u.warn(t("crewCannot")+": "+r.task.Why, 2*toastFor)
	}
}

func (u *ui) askClear(tasks []string) {
	if len(tasks) == 0 || !u.snap.Can.Clear {
		u.say(u.words.T("crewNothing"), toastFor)
		return
	}
	u.wipe, u.down = tasks, 0
}

// clearNow lets the mates know. Each of them checks its tasks once more.
func (u *ui) clearNow() {
	if u.busy || u.wipe == nil {
		return
	}
	tasks, t := u.wipe, u.words.T
	u.wipe, u.down = nil, 0
	u.say(t("crewAsking"), time.Minute) // until the answer takes its place
	u.tells("clear", map[string]any{"tasks": tasks}, t("crewNot"), func() {
		u.say(t("crewAsked", "n", num(len(tasks))), 2*toastFor)
	})
}

// proposeClear shows the tasks the agent understood from plain words. It only
// names rows, and only what is safe to clear gets as far as the question.
func (u *ui) proposeClear(s *asked, tasks []string) {
	can := u.clearable("")
	ok := len(tasks) > 0
	for i, id := range tasks {
		ok = ok && slices.Contains(can, id) && !slices.Contains(tasks[:i], id)
	}
	here := u.asks[u.section()]
	switch {
	case !ok:
		s.err = u.words.T("crewBad")
	case len(here) == 0 || here[len(here)-1] != s: // the person went on: nothing opens behind the page
		s.err = u.words.T("askStopped")
	default:
		if s.text == "" {
			s.text = u.words.T("crewSeeList")
		}
		if u.view != "fleet" {
			u.show("fleet")
		}
		u.wipe, u.down = slices.Clone(tasks), 0
	}
}

// ---- how it looks

// crewWaits splits what a task waits for, and says whether it is the person.
func (u *ui) crewWaits(s string) (string, color) {
	if slices.Contains(strings.Split(s, " · "), u.words.T("crewYou")) {
		return s, u.p.You
	}
	return s, u.p.Mut
}

func (u *ui) crewSign(t *model.CrewTask) (string, color) {
	switch t.State {
	case model.CrewDoing:
		return "●", u.p.Run
	case model.CrewClearing:
		return "◌", u.p.Done
	case model.CrewDone:
		return "✓", u.p.Done
	}
	if _, ink := u.crewWaits(t.Waits); ink == u.p.You {
		return "○", ink
	}
	return "○", u.p.Mut
}

// crewSays is one line on the whole team: how much there is, and whether
// something can be cleared. m is one mate, or nil for all of them.
func (u *ui) crewSays(m *model.Crew) (much, can string) {
	t, all, going := u.words.T, [3]int{}, 0
	for i := range u.snap.Team {
		if x := &u.snap.Team[i]; m == nil || x == m {
			for k := range x.Tasks {
				all[crewPart(&x.Tasks[k])]++
				going += btoi(x.Tasks[k].State == model.CrewClearing)
			}
		}
	}
	much = t("crewAll", "n", num(all[0]+all[1]+all[2]), "a", num(all[0]), "b", num(all[1]))
	name := ""
	if m != nil {
		name = m.Name
	}
	if n := len(u.clearable(name)); n > 0 {
		return much, t("crewSome", "n", num(n))
	}
	if going > 0 {
		return much, t("crewGoing", "n", num(going))
	}
	return much, t("crewNone")
}

// crewPage draws the mates and their tasks. The chosen task says the rest
// under its row, where no pane beside the page does.
func (u *ui) crewPage(g *grid, x, y, w, h int) {
	p, t, now := u.p, u.words.T, u.now().Unix()
	if u.wipe != nil {
		u.wipePane(g, x, y, w, h)
		return
	}
	rows := u.crewRows()
	u.sel = min(u.sel, len(rows)-1)
	wide := w >= 56
	aside := 0 // the column that says for whom a task waits
	if wide {
		for _, r := range rows {
			if r.task != nil && r.task.State == model.CrewWaiting {
				aside = max(aside, wd(r.task.Waits))
			}
		}
		aside = max(min(aside, w/3), wd(t("crewClearing")), wd(t("crewCan")))
	}
	ages := 0
	for _, r := range rows {
		if r.task != nil && r.task.At > 0 {
			ages = max(ages, wd(u.words.Span(now-r.task.At)))
		}
	}
	var list []piece
	at, top, end := 0, -1, -1
	add := func(k piece) { list, at = append(list, k), at+k.rows }
	much, can := u.crewSays(nil)
	last := line{text: can, ink: p.Mut}
	if len(u.clearable("")) > 0 { // a press asks for all of them
		last = line{text: can, ink: p.Done, name: "crew:all", do: func() { u.askClear(u.clearable("")) }}
	}
	if from := wd(much) + 2; from+wd(can) <= w+1 {
		add(piece{1, func(g *grid, y int) {
			g.Text(1, y, much, p.Mut, look{})
			u.crewLine(g, from, y, wd(can), last, look{})
		}})
	} else {
		add(u.text(much, w, p.Mut, 0))
		add(piece{1, func(g *grid, y int) { u.crewLine(g, 1, y, wd(can), last, look{}) }})
	}
	add(gap(1))
	for i := range rows {
		r, on := &rows[i], u.sel == i
		press := func() {
			if u.sel == i || r.task == nil {
				u.crewEnter(i)
			} else {
				u.sel = i
			}
		}
		switch {
		case r.more > 0:
			if on {
				top, end = at, at+1
			}
			add(piece{1, func(g *grid, y int) {
				l := u.ground(g, y, w, 1, on, true, "crew:"+r.key, press)
				g.Text(5, y, t("moreRows", "n", num(r.more)), p.Key, look{Zn: l.Zn, At: under0(on || u.hot(l.Zn))})
			}})
		case r.task == nil:
			if i > 0 {
				add(gap(1))
			}
			if on {
				top, end = at, at+1
			}
			add(piece{1, func(g *grid, y int) { u.crewHead(g, y, w, r.mate, on, wide, press) }})
		default:
			if r.head != "" {
				ink := p.Mut
				if r.head == crewParts[2] {
					ink = p.Done
				}
				add(piece{1, func(g *grid, y int) { g.Text(3, y, t(r.head), ink, look{}) }})
			}
			k := r.task
			waits, wi := u.crewWaits(k.Waits)
			switch k.State {
			case model.CrewClearing:
				waits, wi = t("crewClearing"), p.Done
			case model.CrewDone:
				waits, wi = t("crewCan"), p.Done
			case model.CrewDoing:
				waits = ""
			}
			tw := w - 4 - ages - 2
			var side []string
			if wide {
				tw -= aside + 2
				side = fold(waits, aside, 0)
			}
			title := fold(k.Title, tw, 0)
			var under []line
			if !wide && waits != "" {
				for _, s := range fold(waits, w-5, 0) {
					under = append(under, line{text: s, ink: wi})
				}
			}
			if on && !u.aboutTask() {
				under = append(under, u.crewSaid(k, w-5)...)
			}
			tall := max(len(title), len(side))
			if on {
				top, end = at, at+tall+len(under)
			}
			add(piece{tall + len(under), func(g *grid, y int) {
				l := u.ground(g, y, w, tall+len(under), on, true, "crew:"+r.key, press)
				u.markRow(g, 0, y, w+2, tall+len(under), k.ID)
				mark, mi := u.crewSign(k)
				g.Text(3, y, mark, mi, l)
				for j, s := range title {
					g.Text(5, y+j, s, p.Ink, l)
				}
				for j, s := range side {
					g.Text(w+1-ages-2-aside, y+j, s, wi, l)
				}
				if k.At > 0 {
					g.Right(w+1, y, u.words.Span(now-k.At), p.Mut, l)
				}
				for j, s := range under {
					u.crewLine(g, 5, y+tall+j, w-5, s, l)
				}
			}})
		}
	}
	if top >= 0 {
		if end-top > h { // its first rows say what it is
			end = top + h
		}
		if u.sel == 0 { // what is said about all of them comes back with the first row
			top = 0
		}
		u.keep(top, end, h)
	}
	u.column(g, x, y, w, h, list)
}

// crewLine draws a line of a task, which may be a link.
func (u *ui) crewLine(g *grid, x, y, w int, s line, l look) {
	if s.do != nil {
		l.Zn = u.zone(s.name, s.do)
		g.Zone(x, y, w, 1, l.Zn)
		s.at |= under0(u.hot(l.Zn))
	}
	l.At = s.at
	g.Text(x, y, s.text, s.ink, l)
}

// crewHead is the heading of a mate: its name, how old the answer is, and how
// many tasks run, wait and are done.
func (u *ui) crewHead(g *grid, y, w int, m *model.Crew, on, wide bool, press func()) {
	p, t := u.p, u.words.T
	l := u.ground(g, y, w, 1, on, true, "crew:"+m.Name, press)
	sign := "▸"
	if u.crewOpen(m) {
		sign = "▾"
	}
	var right []line
	rx, n := 0, crewCount(m)
	for k, c := range []line{{text: "● ", ink: p.Run}, {text: "○ ", ink: p.Mut}, {text: "✓ ", ink: p.Done}} {
		if n[k] == 0 {
			continue
		}
		s := num(n[k])
		if wide {
			s += " " + t(crewParts[k]+"N")
		}
		if len(right) > 0 {
			c.text = "  " + c.text
		}
		right = append(right, c, line{text: s, ink: p.Ink})
	}
	switch {
	case m.Down:
		right = []line{{text: t("crewDown"), ink: p.Bad}}
	case len(m.Tasks) == 0:
		right = []line{{text: t("idleMate"), ink: p.Mut}}
	}
	for _, s := range right {
		rx += wd(s.text)
	}
	g.Text(1, y, sign, p.Key, l)
	l.At = bold
	e := g.Text(3, y, cut(m.Name, w-rx-4), p.Ink, l)
	l.At = 0
	if m.Old > 0 {
		s := t("crewOld", "t", u.words.Span(u.now().Unix()-m.Old))
		if e+3+wd(s) < w-rx {
			e = g.Text(e, y, " · "+s, p.You, l)
		}
	}
	for i := e + 1; i < w-rx; i++ {
		g.Set(i, y, "─", p.Line, l)
	}
	at := w + 1 - rx
	for _, s := range right {
		at = g.Text(at, y, s.text, s.ink, l)
	}
}

// crewSaid is what a task has to say beside its title: why it can or cannot
// be cleared, the last words of its mate, and the links.
func (u *ui) crewSaid(k *model.CrewTask, w int) (out []line) {
	p, t := u.p, u.words.T
	add := func(s string, ink color, at paint.Attr) {
		for _, r := range fold(s, w, 0) {
			out = append(out, line{text: r, ink: ink, at: at})
		}
	}
	word, ink := t("crewCannot"), p.Ink
	switch k.State {
	case model.CrewDone:
		word, ink = t("crewCanLong"), p.Done
	case model.CrewClearing:
		word, ink = t("crewClearingLong"), p.Done
	}
	if k.Why != "" {
		word += ": " + k.Why
	}
	add(word, ink, 0)
	if k.Note != "" {
		add(t("crewNote")+": "+k.Note, p.Mut, 0)
	}
	for i, l := range k.Links {
		s := "↗ " + l.Label
		if room := w - wd(s) - 2; room > 12 {
			s += "  " + cut(shortURL(l.URL), room)
		}
		out = append(out, line{text: cut(s, w), ink: p.Run, name: "crewlink:" + num(i), do: func() { u.browse(l.URL) }})
	}
	return out
}

// crewDetail says all there is about the chosen row, in the pane beside the
// page. It returns the rows it took.
func (u *ui) crewDetail(g *grid, x, y, w, h int) int {
	p, t := u.p, u.words.T
	if h < 3 || w < 20 {
		return 0
	}
	var out []line
	add := func(s string, ink color, at paint.Attr) {
		for _, r := range fold(s, w-2, 0) {
			out = append(out, line{text: r, ink: ink, at: at})
		}
	}
	says := func(m *model.Crew) {
		much, can := u.crewSays(m)
		add(much, p.Ink, 0)
		add(can, p.Mut, 0)
	}
	switch r := u.crewAt(); {
	case r == nil:
		says(nil)
	case r.task == nil:
		add(r.mate.Name, p.Ink, bold)
		says(r.mate)
		if r.mate.Down {
			add(t("crewDown"), p.Bad, 0)
		} else if r.mate.Old > 0 {
			add(t("crewOld", "t", u.words.Span(u.now().Unix()-r.mate.Old)), p.You, 0)
		}
	default:
		k := r.task
		add(k.Title, p.Ink, bold)
		mark, ink := u.crewSign(k)
		state := t(map[string]string{model.CrewDoing: "crewDoingN", model.CrewWaiting: "crewWaitingN", model.CrewDone: "crewDoneN", model.CrewClearing: "crewClearing"}[k.State])
		if k.State == model.CrewWaiting {
			state += " " + k.Waits
		}
		if k.At > 0 {
			state += " · " + u.words.Span(u.now().Unix()-k.At)
		}
		add(mark+" "+state, ink, 0)
		add(r.mate.Name, p.Mut, 0)
		out = append(out, line{})
		out = append(out, u.crewSaid(k, w-2)...)
	}
	out = out[:min(len(out), h)]
	for i, s := range out {
		u.crewLine(g, x+1, y+i, w-1, s, look{})
	}
	return len(out)
}

// wipePane names every task that would be cleared, and waits for a yes.
func (u *ui) wipePane(g *grid, x, y, w, h int) {
	p, t := u.p, u.words.T
	var names []piece
	for i := range u.snap.Team {
		m := &u.snap.Team[i]
		for k := range m.Tasks {
			task := &m.Tasks[k]
			if !slices.Contains(u.wipe, task.ID) {
				continue
			}
			title := fold(task.Title, w-4-wd(m.Name), 0)
			names = append(names, piece{len(title), func(g *grid, y int) {
				g.Text(1, y, "✓", p.Done, look{})
				g.Right(w+1, y, m.Name, p.Mut, look{})
				for j, s := range title {
					g.Text(3, y+j, s, p.Ink, look{})
				}
			}})
		}
	}
	u.surePane(g, x, y, w, h, sure{t("crewSure", "n", num(len(u.wipe))), t("crewHow"), t("clearIt"), names, u.clearNow, func() { u.wipe = nil }})
}

// crewScreen adds the tasks to the mates the agent gets, also what is folded
// away, and says which row is the chosen one.
func (u *ui) crewScreen(out []agent.Row) ([]agent.Row, int) {
	pick, r := -1, u.crewAt()
	for i := range u.snap.Team {
		m := &u.snap.Team[i]
		at := slices.IndexFunc(out, func(x agent.Row) bool { return x.Kind == "mate" && x.Key == m.Name })
		if at < 0 {
			at, out = len(out), append(out, agent.Row{Key: m.Name, Kind: "mate", Title: m.Name})
		}
		if r != nil && r.task == nil && r.mate == m {
			pick = at
		}
		for k := range m.Tasks {
			x := &m.Tasks[k]
			if r != nil && r.key == x.ID {
				pick = len(out)
			}
			row := agent.Row{Key: x.ID, Kind: "task", Title: x.Title, Mate: m.Name, Now: cell.Cut(x.Note, 240), Waits: x.Waits, When: stamp(x.At), Clearable: x.Clear && u.snap.Can.Clear, Why: x.Why}
			row.State = map[string]string{model.CrewDoing: agent.Running, model.CrewWaiting: agent.Waiting, model.CrewDone: agent.Finished, model.CrewClearing: "clearing"}[x.State]
			if len(x.Links) > 0 {
				row.Link = x.Links[0].URL
			}
			out = append(out, row)
		}
	}
	return out, pick
}
