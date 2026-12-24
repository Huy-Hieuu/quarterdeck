package deck

import (
	"slices"
	"sort"
	"strings"

	"github.com/Huy-Hieuu/quarterdeck/internal/model"
)

// Strength of the states when two tasks of one agent overlap: an agent that
// runs anything is running, so lost time is only time when nothing ran.
var strength = map[string]int{model.Run: 4, model.Bad: 3, model.You: 2, model.Wait: 1}

// finish turns lanes into agents and sorts everything.
func (b *builder) finish() {
	asking := map[string]int64{}
	open := map[string]bool{} // the tasks with a decision
	for _, a := range b.snap.Asks {
		if a.Fold != "closed" && a.Fold != Note {
			open[a.Task] = true
			for _, n := range names(a.ID) {
				open[n] = true
			}
		}
		if a.Holds && (asking[a.Agent] == 0 || a.Since < asking[a.Agent]) {
			asking[a.Agent] = a.Since
		}
	}
	for _, l := range b.lanes {
		// A task that asks nothing clear waits for the agents, not for the person.
		for _, t := range l.tasks {
			if t.State == model.You && !open[t.ID] {
				t.State, t.Wait = model.Wait, ""
			}
		}
		for i := range l.spans {
			if s := &l.spans[i]; s.state == model.You && s.to >= b.Now && !open[s.task] {
				s.state = model.Wait
			}
		}
		if since := asking[l.name]; since > 0 {
			l.spans = append(l.spans, span{from: max(since, l.live, b.from), to: b.Now, state: model.You})
			l.live = max(l.live, since)
		}
		sort.SliceStable(l.tasks, func(i, j int) bool {
			x, y := order(l.tasks[i].State), order(l.tasks[j].State)
			if x != y {
				return x < y
			}
			return l.tasks[i].At > l.tasks[j].At
		})
		for _, t := range l.tasks {
			b.snap.Tasks = append(b.snap.Tasks, *t)
		}
		segs := b.segments(l)
		if len(segs) == 0 && b.Now-l.live > day && len(l.tasks) == 0 {
			if l.live > 0 {
				b.snap.Quiet = append(b.snap.Quiet, l.name)
			}
			continue
		}
		b.snap.Agents = append(b.snap.Agents, model.Agent{Name: l.name, State: laneState(l, segs, b.Now), Segs: segs})
	}
	try("board", func() { b.board(open) })
	sort.SliceStable(b.snap.Done, func(i, j int) bool { return b.snap.Done[i].At > b.snap.Done[j].At })
	since := min(b.from, b.Now-day)
	if i := slices.IndexFunc(b.snap.Done, func(f model.Finished) bool { return f.At < since }); i >= 0 {
		b.snap.Done = b.snap.Done[:i]
	}
}

func order(state string) int {
	return slices.Index([]string{model.Bad, model.You, model.Run, model.Wait, model.Done}, state)
}

func laneState(l *lane, segs []model.Seg, now int64) string {
	if n := len(segs); n > 0 && segs[n-1].To >= now-minute {
		return segs[n-1].State
	}
	for _, t := range l.tasks {
		if t.State == model.Wait {
			return model.Wait
		}
	}
	return model.Idle
}

// segments flattens overlapping spans into one row, minute by minute.
func (b *builder) segments(l *lane) []model.Seg {
	n := int((b.Now - b.from) / minute)
	cells := make([]int, n) // index in spans + 1
	for i, s := range l.spans {
		lo, hi := int((s.from-b.from)/minute), int((s.to-b.from+minute-1)/minute)
		for c := max(lo, 0); c < min(hi, n); c++ {
			if o := cells[c]; o == 0 || better(s, l.spans[o-1]) {
				cells[c] = i + 1
			}
		}
	}
	segs := []model.Seg{}
	for c, i := range cells {
		if i == 0 {
			continue
		}
		s := l.spans[i-1]
		at := b.from + int64(c)*minute
		if k := len(segs) - 1; k >= 0 && segs[k].State == s.state && at-segs[k].To <= 5*minute &&
			(s.state != model.Run && segs[k].Cause == s.cause || segs[k].Name == s.name || s.name == "") {
			segs[k].To = at + minute
			continue
		}
		segs = append(segs, model.Seg{From: at, To: at + minute, State: s.state, Name: s.name, Task: s.task, Cause: s.cause})
	}
	return tidy(segs)
}

func better(a, b span) bool {
	if x, y := strength[a.state], strength[b.state]; x != y {
		return x > y
	}
	if (a.name != "") != (b.name != "") {
		return a.name != ""
	}
	return a.from >= b.from
}

const crumb = 8 * minute

// tidy joins crumbs of running time: a two-minute block says nothing.
func tidy(segs []model.Seg) []model.Seg {
	out := segs[:0]
	for _, s := range segs {
		if k := len(out) - 1; k >= 0 && s.State == model.Run && out[k].State == model.Run && s.From-out[k].To <= 5*minute {
			small, big := s, out[k]
			if small.To-small.From > big.To-big.From {
				small, big = big, small
			}
			if small.To-small.From < crumb {
				big.From, big.To = out[k].From, s.To
				out[k] = big
				continue
			}
		}
		out = append(out, s)
	}
	return out
}

// week counts seven days of reports.
func (b *builder) week() {
	w := &b.snap.Week
	w.Effect, w.Repeats, w.Frictions = []model.Effect{}, []model.Repeat{}, b.Frictions
	w.Daily, w.Weekly = b.Config.Daily, b.Config.Weekly
	if w.Frictions == nil {
		w.Frictions = []model.Repeat{}
	}
	since := b.Now - longAgo
	mates := 0
	for _, h := range b.Homes {
		if h.Mate {
			mates++
		}
	}
	counts := make([]int, len(b.Config.Repeats))
	for _, h := range b.Homes {
		// The task files of a home go away when its work is cleaned up, so
		// with second mates their reports are the only fair count.
		counted := h.Report
		all := slices.Clone(h.Report)
		for _, t := range h.Tasks {
			all = append(all, t.Lines...)
		}
		if mates == 0 {
			counted = all
		}
		e := model.Effect{Name: h.Name}
		for _, l := range counted {
			if l.At < since {
				continue
			}
			switch l.State() {
			case model.Done:
				e.Done++
			case model.Run:
				e.Working++
			case model.Bad:
				e.Blocked++
			}
		}
		last := make([]int64, len(counts))
		sort.SliceStable(all, func(i, j int) bool { return all[i].At < all[j].At })
		for _, l := range all {
			if l.At < since || l.Verb != "blocked" && l.Verb != "failed" && l.Verb != "paused" {
				continue
			}
			low := strings.ToLower(l.Text)
			for i, r := range b.Config.Repeats {
				// One outage makes one agent write many lines.
				if l.At-last[i] > 30*minute && hasWord(low, r.Words) {
					last[i] = l.At
					counts[i]++
				}
			}
		}
		if (h.Mate || mates == 0) && e.Done+e.Working+e.Blocked > 0 {
			w.Effect = append(w.Effect, e)
		}
	}
	total := func(e model.Effect) int { return e.Done + e.Working + e.Blocked }
	sort.SliceStable(w.Effect, func(i, j int) bool { return total(w.Effect[i]) > total(w.Effect[j]) })
	for i, r := range b.Config.Repeats {
		if counts[i] > 0 {
			w.Repeats = append(w.Repeats, model.Repeat{Name: r.Name, Count: counts[i], Why: r.Why, Fix: r.Fix, State: r.State})
		}
	}
	sort.SliceStable(w.Repeats, func(i, j int) bool { return w.Repeats[i].Count > w.Repeats[j].Count })
}
