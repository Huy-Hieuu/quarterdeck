// Package screen draws a snapshot in terminal cells: the overview that is
// printed, and one decision in full.
package screen

import (
	"slices"
	"strconv"
	"strings"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/first"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/say"
)

// Widest is the longest row that is easy to follow with the eye.
const Widest = 110

// pageWidth keeps the day of a row of the first page near its words.
const pageWidth = 92

const narrow = 60 // below this the column with the agent is left out

type lines = []cell.Line

var glyphs = map[string]cell.Span{
	model.Run: cell.T(cell.Run, "●"), model.You: cell.T(cell.You, "◆"), model.Bad: cell.T(cell.Bad, "✕"),
	model.Wait: cell.T(cell.Dim, "○"), model.Done: cell.T(cell.Done, "✓"), model.Idle: cell.T(cell.Dim, "·"),
}

// View is a snapshot with its words and the room it has.
type View struct {
	*model.Snapshot
	W     *say.Words
	Width int
	Read  int64 // the clock on the wall, for the age of the snapshot

	agents, ages, labels int // widths of the columns at the right edge
}

// New prepares a view.
func New(s *model.Snapshot, width int, now int64) *View {
	v := &View{Snapshot: s, W: say.In(s.Lang), Width: width, Read: now}
	room := func(agent string, fact cell.Span, col *int) {
		v.agents = min(max(v.agents, cell.T(cell.Plain, agent).Width()), 14)
		*col = max(*col, fact.Width())
	}
	for i := range s.Asks {
		if a := &s.Asks[i]; a.Fold == "" {
			room(a.Agent, v.age(a), &v.ages)
		}
	}
	for _, t := range s.Tasks {
		if t.State == model.Bad {
			room(t.Agent, cell.T(cell.Plain, t.Label), &v.labels)
		}
	}
	return v
}

// At is the same view with other room.
func (v *View) At(width int) *View {
	w := *v
	w.Width = width
	return &w
}

// Waiting lists the decisions `show` counts: the ones of the first page in its
// order, then the folded ones.
func (v *View) Waiting() []*model.Ask {
	at := map[string]int{}
	for _, list := range [][]model.FirstRow{v.First.Asks, v.First.Do, v.First.Past} {
		for _, r := range list {
			if r.Ask != "" {
				at[r.Ask] = len(at) + 1
			}
		}
	}
	var out []*model.Ask
	for a := range v.Every() {
		if a.Open() && a.Fold != "closed" && a.Fold != "note" && (!a.Work || at[a.ID] > 0) {
			out = append(out, a)
		}
	}
	slices.SortStableFunc(out, func(a, b *model.Ask) int {
		x, y := at[a.ID], at[b.ID]
		if x > 0 && y > 0 {
			return x - y
		}
		return min(y, 1) - min(x, 1) // what is not there stands after the others
	})
	return out
}

// Overview is the first page: what to decide, what to do and what is broken,
// each with its first rows and the count of the rest. all prints every row of
// it, and after it the folded decisions, the agents and the quota.
func (v *View) Overview(all bool) []cell.Line {
	numbers := map[string]int{}
	waits := v.Waiting()
	for i, a := range waits {
		numbers[a.ID] = i + 1
	}
	if all {
		return v.everything(waits, numbers)
	}
	v = v.At(min(v.Width, pageWidth))
	t := v.W.T
	out := lines{spread(cell.Line{cell.T(cell.Bold, t("firstTitle", "d", v.First.Day))}, v.clock(), v.Width)}
	for _, s := range first.Soon(v.Snapshot, v.Width-2, v.W) {
		out = append(out, cell.Line{cell.T(cell.You, "▲ "+s)}.Cut(v.Width))
	}
	if len(v.Agents)+len(waits)+len(v.Tasks) == 0 {
		out = append(append(out, nil), v.Fleet()...)
	}
	group := func(head, empty string, ink cell.Style, rows []model.FirstRow, lead func(r model.FirstRow) cell.Line) {
		out = append(out, nil, cell.Line{cell.T(cell.Bold|ink, t(head))})
		for _, r := range rows[:min(len(rows), v.First.Most)] {
			out = append(out, v.firstRow(lead(r), r, 2)...)
		}
		if len(rows) == 0 {
			out = append(out, cell.Line{cell.Gap(1), glyphs[model.Done], cell.Gap(1), cell.T(cell.Dim, t(empty))}.Cut(v.Width))
		}
		if n := len(rows) - v.First.Most; n > 0 {
			out = append(out, cell.Line{cell.Gap(3), cell.T(cell.Dim, t("firstRun", "n", strconv.Itoa(n), "k", allCommand))}.Cut(v.Width))
		}
	}
	bad := cell.Bad
	if len(v.First.Bad) == 0 {
		bad = cell.Dim
	}
	group("firstAsks", "firstNoAsk", cell.You, v.First.Asks, func(r model.FirstRow) cell.Line { return v.lead(r, numbers) })
	group("firstDo", "firstNoDo", cell.You, v.First.Do, func(r model.FirstRow) cell.Line { return v.lead(r, nil) })
	group("firstBad", "firstNoBad", bad, v.First.Bad, func(model.FirstRow) cell.Line { return sign(glyphs[model.Bad]) })
	if n := len(v.First.Past); n > 0 {
		key := "pastMany"
		if n == 1 {
			key = "pastOne"
		}
		out = append(out, nil)
		lead := sign(cell.T(cell.Dim, "◌"))
		for _, s := range cell.Wrap(t(key, "n", strconv.Itoa(n))+" "+t("runIt", "k", allCommand), v.Width-3) {
			out = append(out, append(lead, cell.T(cell.Dim, s)))
			lead = cell.Line{cell.Gap(3)}
		}

	}
	return out
}

// allCommand prints every row.
const allCommand = "quarterdeck --all"

func sign(s cell.Span) cell.Line { return cell.Line{cell.Gap(1), s, cell.Gap(1)} }

// lead is the number `show` takes for a row, or a sign when it has none.
func (v *View) lead(r model.FirstRow, numbers map[string]int) cell.Line {
	switch n := numbers[r.Ask]; {
	case n > 0:
		return number(n)
	case r.Do:
		return sign(cell.T(cell.You, "○"))
	}
	return sign(glyphs[model.You])
}

// firstRow is a row of the first page in at most so many lines: its words, the
// number of a change after them, and its day at the right edge.
func (v *View) firstRow(lead cell.Line, r model.FirstRow, most int) (out lines) {
	day := cell.T(cell.You, r.Day)
	room := v.Width - lead.Width()
	if n := day.Width(); n > 0 {
		room -= min(n, v.edge()) + 2
	}
	rows := cell.Wrap(strings.TrimSpace(r.Text+" "+r.Ref), room)
	for i, s := range rows {
		if i == most {
			break
		}
		if i == most-1 && len(rows) > most {
			s = cell.Cut(strings.Join(rows[i:], " "), room)
		}
		body := cell.Line{cell.T(cell.Plain, s)}
		if words, ok := strings.CutSuffix(s, r.Ref); ok && r.Ref != "" && i == len(rows)-1 {
			body = cell.Line{cell.T(cell.Plain, strings.TrimSpace(words)), cell.Gap(1), cell.T(cell.Dim, r.Ref)}
		}
		if i > 0 {
			lead, day = cell.Line{cell.Gap(lead.Width())}, cell.Span{}
		}
		out = append(out, v.columns(lead, body, day))
	}
	return out
}

// everything is every row of every list.
func (v *View) everything(waits []*model.Ask, numbers map[string]int) []cell.Line {
	out := lines{v.Header()}
	if down := v.Down(); down != nil {
		out = append(out, down)
	}
	part := func(rows lines) {
		if len(rows) > 0 {
			out = append(append(out, nil), rows...)
		}
	}
	group := func(head string, rows lines) {
		if len(rows) > 0 {
			part(append(lines{{cell.T(cell.Bold|cell.You, v.W.T(head))}}, rows...))
		}
	}
	list := func(from []model.FirstRow) (rows lines) {
		for _, r := range from {
			rows = append(rows, v.firstRow(v.lead(r, numbers), r, 1<<30)...)
		}
		return rows
	}
	apart := map[string]bool{} // what stands in another group
	for _, r := range slices.Concat(v.First.Do, v.First.Past) {
		apart[r.Ask] = true
	}
	var asks, notes lines
	for i, a := range waits {
		if !apart[a.ID] {
			asks = append(asks, v.Row(number(i+1), a))
		}
	}
	asks = append(asks, list(slices.DeleteFunc(slices.Clone(v.First.Asks), func(r model.FirstRow) bool { return r.Ask != "" }))...)
	group("firstAsks", asks)
	group("firstDo", list(v.First.Do))
	group("pastName", list(v.First.Past))
	for i := range v.Asks {
		if a := &v.Asks[i]; a.Fold == "note" {
			notes = append(notes, cell.Line{cell.Gap(3), cell.T(cell.Dim, a.Name+": "+a.Question)}.Cut(v.Width))
		}
	}
	if len(notes) > 0 {
		part(append(lines{cell.Line{cell.Gap(3), cell.T(cell.Dim, v.W.Notes(len(notes)))}.Cut(v.Width)}, notes...))
	}
	part(v.Stuck())
	part(v.Fleet())
	part(v.Quota())
	return out
}

// Header says how it stands in one row.
func (v *View) Header() cell.Line {
	n, stuck := len(v.First.Asks), 0
	for _, t := range v.Tasks {
		if t.State == model.Bad {
			stuck++
		}
	}
	var l cell.Line
	add := func(s ...cell.Span) {
		if len(l) > 0 {
			l = append(l, cell.Gap(2))
		}
		l = append(l, s...)
	}
	if n > 0 {
		add(glyphs[model.You], cell.Gap(1), cell.T(cell.Bold|cell.You, strconv.Itoa(n)), cell.Gap(1), cell.T(cell.Bold, v.W.T("waitYou")))
	} else {
		add(glyphs[model.Done], cell.Gap(1), cell.T(cell.Bold, v.W.T("calm")))
	}
	if stuck > 0 {
		add(glyphs[model.Bad], cell.Gap(1), cell.T(cell.Bold|cell.Bad, strconv.Itoa(stuck)), cell.Gap(1), cell.T(cell.Bold, v.W.T("stuck")))
	}
	if v.Rest != "" {
		add(cell.T(cell.Dim, v.W.T(v.Rest)))
	}
	return spread(l, v.clock(), v.Width)
}

// clock is when the snapshot was made, and how old it is.
func (v *View) clock() cell.Line {
	at := cell.Line{cell.T(cell.Dim, say.HM(v.Now))}
	if old := v.Read - v.Now; old >= 60 {
		ago := cell.T(cell.You, v.W.T("ago", "t", v.W.Span(old)))
		if at = append(at, cell.Gap(1), ago); v.Width < narrow {
			at = cell.Line{ago}
		}
	}
	return at
}

// Down names the sources that gave no answer, nil when all did.
func (v *View) Down() cell.Line {
	var names []string
	for _, s := range v.Sources {
		if s.State == "down" {
			names = append(names, s.Name)
		}
	}
	if names == nil {
		return nil
	}
	return cell.Line{glyphs[model.Bad], cell.Gap(1), cell.T(cell.Dim, strings.Join(names, ", ")+":", v.W.T("down"))}.Cut(v.Width)
}

// Row is one decision in short.
func (v *View) Row(lead cell.Line, a *model.Ask) cell.Line {
	if a.Open() {
		return v.row(lead, v.title(a), a.Agent, v.age(a), v.ages)
	}
	body := cell.Line{cell.T(cell.Dim, v.W.T(State(a.Answer))+":"), cell.Gap(1), cell.T(cell.Plain, a.Answer.Text), cell.Gap(2), v.project(a), dot[0], dot[1], dot[2], cell.T(cell.Dim, a.Question)}
	return v.columns(append(cell.Line{glyphs[model.Done]}, cell.Gap(lead.Width()-1)), body, cell.Span{})
}

// title is the project and the question, with a warning when the last answer did not arrive.
func (v *View) title(a *model.Ask) cell.Line {
	l := cell.Line{v.project(a), dot[0], dot[1], dot[2], cell.T(cell.Plain, a.Question)}
	if a.Answer != nil {
		return append(cell.Line{cell.T(cell.Bad, v.W.T("failed")+":"), cell.Gap(1)}, l...)
	}
	return l
}

var dot = cell.Line{cell.Gap(1), cell.T(cell.Dim, "·"), cell.Gap(1)}

// project is what a decision is about, or in a warning colour that nobody said it.
func (v *View) project(a *model.Ask) cell.Span {
	if a.Project == "" {
		return cell.T(cell.You, v.W.T("noProject"))
	}
	return cell.T(cell.Bold, a.Project)
}

// age is the deadline of a decision, or how long it waits.
func (v *View) age(a *model.Ask) cell.Span {
	if a.Due > v.Now {
		return cell.T(cell.You, v.W.T("by", "t", v.W.When(a.Due, v.Now, false)))
	}
	if a.Since == 0 { // its record does not say when it came
		return cell.Span{}
	}
	return cell.T(cell.Dim, v.W.Span(v.Now-a.Since))
}

// Stuck lists the tasks that cannot go on.
func (v *View) Stuck() []cell.Line {
	var out lines
	for i := range v.Tasks {
		t := &v.Tasks[i]
		if t.State == model.Bad {
			out = append(out, v.row(cell.Line{glyphs[model.Bad], cell.Gap(2)}, v.about(t.Name, cell.Bold, t.Now, true), t.Agent, cell.T(cell.Bad, t.Label), v.labels))
		}
	}
	return out
}

// Fleet has one row per agent.
func (v *View) Fleet() []cell.Line {
	if len(v.Agents) == 0 {
		return lines{{cell.T(cell.Bold, v.W.T("noFleet"))}, cell.Line{cell.T(cell.Dim, v.W.T("noFleetHint"))}.Cut(v.Width)}
	}
	names := 0
	for _, a := range v.Agents {
		names = max(names, cell.T(cell.Plain, a.Name).Width())
	}
	names = min(names, v.Width/4)
	var out lines
	for _, a := range v.Agents {
		lead := append(cell.Line{glyph(a.State), cell.Gap(2)}, append(cell.Line{cell.T(cell.Bold, a.Name)}.Pad(names), cell.Gap(2))...)
		body, right := cell.Line{cell.T(cell.Dim, v.W.T("noAgents"))}, cell.Span{}
		for j := range v.Tasks {
			if t := &v.Tasks[j]; t.ID == a.Task {
				still := t.State == model.Wait || t.State == model.Bad
				if still {
					right = cell.T(cell.Dim, t.Label)
				}
				body = v.about(t.Name, cell.Plain, t.Now, still)
				break
			}
		}
		out = append(out, v.columns(lead, body, right))
	}
	return out
}

// Quota shows every account: what is left of the session and of the week, when
// each is full again, the saved resets and their end. The limits stand side by
// side when there is room, else below each other.
func (v *View) Quota() []cell.Line {
	head := cell.T(cell.Bold, "Quota")
	if len(v.Accounts) == 0 {
		word := "notRead"
		for _, s := range v.Sources {
			if s.Name == "quota" {
				word = "noQuota"
			}
		}
		if word == "noQuota" {
			return lines{{cell.T(cell.Dim, v.W.T(word))}}
		}
		return lines{{head, cell.Gap(1), cell.T(cell.Dim, v.W.T(word))}}
	}
	names, label, saved := 0, 0, 0
	for i := range v.Accounts {
		a := &v.Accounts[i]
		names = max(names, cell.Width(a.Label()))
		for _, l := range say.Limits(a) {
			if l != nil {
				label = max(label, cell.Width(v.W.LimitName(l)))
			}
		}
		if !a.NoLogin {
			saved = max(saved, cell.Width(v.W.Resets(a)), cell.Width(v.W.Until(a, v.Now)))
		}
	}
	indent, gap := 3, 2
	names = min(names, v.Width/4)
	if v.Width < narrow { // the numbers are worth more than a long name
		indent, gap, names = 1, 1, min(names, 7)
	}
	at := indent + names + gap
	col := min(34, (v.Width-at-saved-6)/2)
	beside := col-label-6 >= 8 // cells for the bar
	out := lines{{head}}
	for i := range v.Accounts {
		a := &v.Accounts[i]
		var rows lines
		switch {
		case a.NoLogin:
			rows = lines{{cell.T(cell.You, v.W.T("loginGone"))}}
		case beside:
			rows = v.beside(a, label, col)
		default:
			rows = v.below(a, label, v.Width-at)
		}
		name, org := say.Named(a, names)
		under := ""
		if org == "" && a.Org != "" { // no room beside the name: it stands below it
			under = cell.CutStart(a.Org, names)
			if len(rows) == 1 {
				rows = append(rows, cell.Line{})
			}
		}
		for j, r := range rows {
			first := cell.Line{}
			switch j {
			case 0:
				first = cell.Line{cell.T(cell.Bold, name), cell.T(cell.Dim, org)}
			case 1:
				first = cell.Line{cell.T(cell.Dim, under)}
			}
			out = append(out, append(append(cell.Line{cell.Gap(indent)}, first.Pad(names+gap)...), r...).Cut(v.Width))
		}
	}
	return out
}

// beside has the limits next to each other, and the saved resets after them.
func (v *View) beside(a *model.Account, label, col int) lines {
	list := say.Limits(a)
	var one, two cell.Line
	for _, l := range list[:2] {
		var bar, full cell.Line
		if l != nil {
			bar, full = v.limit(l, label, col-label-6), cell.Line{cell.T(cell.Dim, v.W.Full(l, v.Now))}
			if long := cell.T(cell.Dim, v.W.T("fullAgain"), v.W.When(l.Refill, v.Now, false)); l.Refill > v.Now && long.Width() <= col {
				full = cell.Line{long}
			}
		}
		one, two = append(one, bar.Pad(col+3)...), append(two, full.Pad(col+3)...)
	}
	if !a.Known {
		one = cell.Line{cell.T(cell.Dim, "?")}.Pad(2 * (col + 3))
	}
	out := lines{append(one, cell.T(v.count(a), v.W.Resets(a))), append(two, cell.T(v.ends(a), v.W.Until(a, v.Now)))}
	if l := list[2]; l != nil {
		out = append(out, append(v.limit(l, label, col-label-6), cell.Gap(3), cell.T(cell.Dim, v.W.Full(l, v.Now))))
	}
	return out
}

// below has one limit in a row, and the saved resets in the last one.
func (v *View) below(a *model.Account, label, room int) lines {
	var out lines
	full := 0
	for i := range v.Accounts {
		for _, l := range say.Limits(&v.Accounts[i]) {
			if l != nil {
				full = max(full, cell.Width(v.W.Full(l, v.Now)))
			}
		}
	}
	bar := max(3, min(14, room-label-6-2-full))
	for _, l := range say.Limits(a) {
		if l != nil {
			out = append(out, append(v.limit(l, label, bar), cell.Gap(2), cell.T(cell.Dim, v.W.Full(l, v.Now))))
		}
	}
	if !a.Known {
		out = lines{{cell.T(cell.Dim, "?")}}
	}
	if a.Resets > 0 {
		n, end := v.W.Saved(a, v.Now, room)
		out = append(out, cell.Line{cell.T(v.count(a), n), cell.Gap(1), cell.T(v.ends(a), end)})
	}
	return out
}

// limit is the name of a limit, a bar of so many cells, and what is left.
func (v *View) limit(l *say.Limit, label, bar int) cell.Line {
	style := cell.Plain
	if l.Tight {
		style = cell.You
	}
	n := (max(0, min(l.Left, 100))*bar + 50) / 100
	if n == 0 && l.Left > 0 {
		n = 1
	}
	left := strconv.Itoa(l.Left) + "%"
	return append(cell.Line{cell.T(cell.Dim, v.W.LimitName(l))}.Pad(label+1), cell.T(style, strings.Repeat("■", n)), cell.T(cell.Dim, strings.Repeat("·", bar-n)),
		cell.Gap(5-cell.Width(left)), cell.T(style, left))
}

// count and ends are the looks of the saved resets and of their end.
func (v *View) count(a *model.Account) cell.Style {
	if a.Resets == 0 {
		return cell.Dim
	}
	return cell.Plain
}

func (v *View) ends(a *model.Account) cell.Style {
	if a.Use || say.Soon(a, v.Now) {
		return cell.You
	}
	return cell.Dim
}

func glyph(state string) cell.Span {
	if g, ok := glyphs[state]; ok {
		return g
	}
	return glyphs[model.Idle]
}

// about is a name and what is going on with it. In a narrow row the name
// stands alone when a word at the right edge already says why nothing moves.
func (v *View) about(name string, style cell.Style, now string, label bool) cell.Line {
	if now == "" || label && v.Width < narrow {
		return cell.Line{cell.T(style, name)}
	}
	return cell.Line{cell.T(style, name+":"), cell.Gap(1), cell.T(cell.Dim, now)}
}

func number(n int) cell.Line {
	s := cell.T(cell.You, strconv.Itoa(n))
	return cell.Line{cell.Gap(2 - s.Width()), s, cell.Gap(1)}
}

// row has a fixed start, a text that takes the free room, the agent, and a
// short fact at the right edge, in a column of col cells.
func (v *View) row(lead, body cell.Line, agent string, right cell.Span, col int) cell.Line {
	if v.Width >= narrow {
		body = append(body.Pad(v.Width-lead.Width()-v.agents-min(col, v.edge())-4), cell.Gap(2))
		body = append(body, cell.Line{cell.T(cell.Dim, agent)}.Pad(v.agents)...)
	}
	return v.columns(lead, body, right)
}

// edge is the most room for the fact at the right edge.
func (v *View) edge() int {
	if v.Width < narrow {
		return v.Width / 2
	}
	return v.Width / 3
}

// columns puts right at the right edge.
func (v *View) columns(lead, body cell.Line, right cell.Span) cell.Line {
	r := cell.Line{right}.Cut(v.edge())
	room := v.Width - lead.Width()
	if n := r.Width(); n > 0 {
		room -= n + 2
		return append(append(append(lead[:len(lead):len(lead)], body.Pad(room)...), cell.Gap(2)), r...)
	}
	return append(lead[:len(lead):len(lead)], body.Cut(room)...)
}

// spread puts one part at each edge. The left one gives way.
func spread(left, right cell.Line, w int) cell.Line {
	return append(append(left.Pad(w-right.Width()-1), cell.Gap(1)), right...)
}
