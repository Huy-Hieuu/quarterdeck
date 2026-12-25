// Package deck turns what the adapters read into one snapshot. It is a pure
// function of its input, so every rule here can be tested.
package deck

import (
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/Huy-Hieuu/quarterdeck/internal/card"
	"github.com/Huy-Hieuu/quarterdeck/internal/config"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/source"
	"github.com/Huy-Hieuu/quarterdeck/internal/words"
)

const (
	minute = 60
	hour   = 60 * minute
	day    = 24 * hour

	freshFor = 15 * minute // a "working" line this young counts as now
	runFor   = 45 * minute // how long a "working" line fills the time line
	quietFor = 3 * hour    // after this a "working" line without proof is not running
	longAgo  = 7 * day
	recent   = 2 * day // older reports of a question without a record are kept apart
	stale    = 3 * day // a task without news for so long is not on the page
)

// Input is everything the adapters know at one moment.
type Input struct {
	Now       int64
	Config    *config.Config
	Homes     []*source.Home
	Blocks    []source.Block
	Boards    []source.Board
	Accounts  []model.Account
	Sessions  []model.Session
	Choices   source.Choices
	Presets   []model.Preset
	Frictions []model.Repeat
	Cards     map[string]card.Card // by the id of the decision; nil: no folder is configured
	Plan      *model.Plan
	Rewrite   func(raw, plain string) string // optional, returns "" when not ready
	Memo      *Memo                          // optional, from the build before
}

type builder struct {
	Input
	from   int64
	blocks map[string]source.Block
	byName map[string]source.Block // fm-<task> records
	used   map[string]bool
	snap   *model.Snapshot
	lanes  []*lane
	other  map[string]string // another name of a decision to the id on its card
}

type lane struct {
	name  string
	spans []span
	live  int64 // last sign of life
	tasks []*model.Task
	marks []string // task ids already in the lane
}

type span struct {
	from, to int64
	state    string
	name     string
	task     string
	cause    string
}

// Build makes the snapshot.
func Build(in Input) *model.Snapshot {
	if in.Memo == nil {
		in.Memo = &Memo{}
	}
	in.Memo.sentences.turn()
	in.Memo.records.turn()
	b := &builder{Input: in, from: in.Now - int64(in.Config.Hours)*hour,
		blocks: map[string]source.Block{}, byName: map[string]source.Block{}, used: map[string]bool{}}
	b.snap = &model.Snapshot{Lang: in.Config.Lang, Now: in.Now, From: b.from,
		Sources: []model.Source{}, Asks: []model.Ask{}, Tasks: []model.Task{}, Agents: []model.Agent{},
		Done: []model.Finished{}, Accounts: in.Accounts, Cards: in.Cards != nil, Plan: in.Plan}
	if b.snap.Accounts == nil {
		b.snap.Accounts = []model.Account{}
	}
	for _, x := range in.Blocks {
		b.blocks[x.ID] = x
		if x.Task != "" {
			b.byName[x.Task] = x
		}
	}
	for _, h := range in.Homes {
		b.home(h)
	}
	b.terminals()
	b.boards()
	b.asks()
	b.yours()
	b.finish()
	b.week()
	b.sessions()
	return b.snap
}

// A ticket at the start of an id keeps its form: shop-812-login.
var ticketKey = regexp.MustCompile(`^([a-z]{2,5})-?(\d{3,})((?:-.*)?)$`)

func (b *builder) name(id, title string) string {
	if n := b.Config.Names[id]; n != "" {
		return n
	}
	if title == "" {
		plain := strings.NewReplacer("-", " ", "_", " ").Replace
		if m := ticketKey.FindStringSubmatch(id); m != nil {
			return strings.ToUpper(m[1]) + "-" + m[2] + plain(m[3])
		}
		return words.Upper(words.Capital(plain(id)))
	}
	return words.Short(title)
}

// alive reports whether the agent of a task is working right now.
func (b *builder) alive(bs source.Busy, block, id string) (known, on bool) {
	x, ok := b.blocks[block]
	if !ok {
		x, ok = b.byName["fm-"+id]
	}
	if ok {
		b.used[x.ID] = true
	}
	switch {
	case bs.Known && b.Now-bs.At < 12*hour:
		return true, bs.On
	case ok:
		return true, x.State == "working"
	case bs.Known:
		return true, false
	}
	return false, false
}

func (b *builder) home(h *source.Home) {
	l := &lane{name: h.Name}
	b.lanes = append(b.lanes, l)
	blocks := map[string]int{}
	for _, t := range h.Tasks {
		if t.Section != "done" {
			for _, id := range t.BlockedBy {
				blocks[id]++
			}
		}
	}
	for _, t := range h.Tasks {
		try("task "+t.ID, func() { b.task(h, l, t, blocks[t.ID]) })
	}
	if h.Mate {
		try("reports of "+h.Name, func() { b.report(h, l) })
	}
}

// task reads one task of a home.
func (b *builder) task(h *source.Home, l *lane, t *source.Task, blocks int) {
	name := b.name(t.ID, t.Title)
	id := h.Name + "/" + t.ID
	var last *words.Line
	for i := range t.Lines {
		if t.Lines[i].State() != "" {
			last = &t.Lines[i]
		}
	}
	known, on := b.alive(t.Busy, t.Block, t.ID)
	inFlight := last != nil && t.Section != "done" && t.Section != "queued"

	// Decisions: a hold in the backlog, else the open lines of the task.
	held := t.Hold != "" && t.HoldKind != "external" && t.Section != "done" && t.HoldUntil <= b.Now
	if held {
		since := t.HoldSet
		if since == 0 {
			since = t.Since
		}
		b.ask(h, model.Ask{ID: id, Task: id, Name: name, Title: t.Title, What: t.Title, Since: since, Raw: t.Hold,
			Blocks: blocks, Holds: inFlight && last.State() != model.Run && last.State() != model.Done && b.Now-last.At < day})
	} else if t.Section != "done" {
		for _, o := range openLines(t.Lines) {
			b.ask(h, model.Ask{ID: id + "#" + o.Key, Task: id, Name: name, Title: t.Title, What: t.Title, Since: o.At, Due: o.Until, Raw: o.Text, Fold: loose(b.Now, o.At),
				Blocks: blocks, Holds: inFlight && last.State() == model.You && b.Now-last.At < day})
		}
	}

	b.history(h, l, t.Lines, id, name, on)
	if last == nil || t.Section == "done" && last.State() != model.Done {
		return
	}
	s := b.sentence(last.Text)
	m := model.Task{ID: id, Agent: h.Name, Name: name, State: last.State(), Now: s.Text, Note: s.Note,
		At: last.At, Wait: last.Wait, Until: last.Until, Links: s.Links, Cut: s.Cut, Raw: last.Raw, Step: step(last)}
	if m.Why = t.Purpose; m.Why == "" && t.Title != "" && !strings.EqualFold(words.Tidy(t.Title), name) {
		m.Why = words.StripNoise(t.Title)
	}
	age := b.Now - last.At
	switch m.State {
	case model.Done:
		if age > day {
			return
		}
	case model.Run:
		switch {
		case on || age <= freshFor:
		case known:
			m.State, m.Silent = model.Bad, true
		case age > quietFor:
			m.State = model.Wait
		}
	case model.Wait:
		if on && last.Wait == "" {
			m.State = model.Run
		}
	}
	if m.State != model.Run && age > stale && (m.State != model.Wait || m.Until < b.Now) {
		return // left-over files of old work; a decision about it still has its card
	}
	l.tasks = append(l.tasks, &m)
}

func (b *builder) sentence(text string) words.Sentence {
	s := b.Memo.sentence(text)
	if b.Rewrite != nil && s.Text != "" {
		if r := b.Rewrite(text, s.Text); r != "" {
			s.Text = r
		}
	}
	return s
}

// openLines returns the needs-decision lines that no resolved line closed.
func openLines(lines []words.Line) []words.Line {
	open := words.OpenDecisions(lines)
	out := make([]words.Line, 0, len(open))
	for _, i := range open {
		out = append(out, lines[i])
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].At == out[j].At {
			return out[i].Key < out[j].Key
		}
		return out[i].At > out[j].At
	})
	return out
}

var holdKey = regexp.MustCompile(`^captain-hold-(.+?)(?:-\d+)?$`)

// report reads what a second mate told its first mate.
func (b *builder) report(h *source.Home, l *lane) {
	_, on := b.alive(h.Busy, h.Block, h.Name)
	remote := h.Path == "" && len(h.Tasks) == 0
	have := map[string]bool{}
	for _, r := range h.Remote {
		have[r.ID] = true
		b.ask(h, model.Ask{ID: h.Name + "/" + r.ID, Name: b.name(r.ID, r.Title), Title: r.Title, What: r.Title, Since: r.Since, Raw: r.Text})
	}
	for _, o := range openLines(h.Report) {
		if m := holdKey.FindStringSubmatch(o.Key); m != nil {
			if !remote || have[m[1]] {
				continue // the hold itself is already read from its own home
			}
		}
		b.ask(h, model.Ask{ID: h.Name + "#" + o.Key, Since: o.At, Due: o.Until, Raw: o.Text, Fold: loose(b.Now, o.At), Holds: b.Now-o.At < day/2})
	}
	b.history(h, l, h.Report, "", "", on)
	if !remote || len(h.Report) == 0 {
		return
	}
	// A remote home shows its last report as its one task.
	for i := len(h.Report) - 1; i >= 0; i-- {
		last := h.Report[i]
		st := last.State()
		if st == "" || st == model.You || st == model.Done {
			continue
		}
		if b.Now-last.At > day {
			break
		}
		if st == model.Bad && closed(h.Report[i+1:], last.Key) {
			continue
		}
		s := b.sentence(last.Text)
		if st == model.Run && b.Now-last.At > quietFor {
			st = model.Wait
		}
		name := h.Name
		if last.Key != "" {
			name = b.name(last.Key, "")
		}
		l.tasks = append(l.tasks, &model.Task{ID: h.Name + "/" + last.Key, Agent: h.Name, Name: name, State: st, Now: s.Text,
			Note: s.Note, At: last.At, Wait: last.Wait, Until: last.Until, Links: s.Links, Cut: s.Cut, Raw: last.Raw, Step: step(&last)})
		break
	}
}

// loose keeps an old question apart when it was only reported: nobody made a
// record of it, and most of them were answered without a closing line.
func loose(now, at int64) string {
	if now-at > recent {
		return "loose"
	}
	return ""
}

func closed(later []words.Line, key string) bool {
	return slices.ContainsFunc(later, func(l words.Line) bool { return l.Key == key && (l.Verb == "resolved" || l.Verb == "done") })
}

var childKey = regexp.MustCompile(`^(?:child-(?:outcome|pr|work|blocked|state)-|merged-|pr-)?(.+?)(?:-(?:done|failed|blocked))?(?:-[0-9a-f]{8,})?$`)

// history adds the time a stream of lines describes to the lane.
func (b *builder) history(h *source.Home, l *lane, lines []words.Line, id, name string, on bool) {
	mate := id == ""
	for i, x := range lines {
		l.live = max(l.live, x.At)
		st := x.State()
		if st == "" {
			if x.Verb != "resolved" {
				continue
			}
			st = model.Run
		}
		if st == model.Done {
			if x.At >= b.Now-longAgo {
				b.done(h, l, x, id, name)
			}
			continue
		}
		end := b.Now
		next := slices.IndexFunc(lines[i+1:], func(l words.Line) bool { return l.State() != "" || l.Verb == "resolved" })
		lastOne := next < 0
		if !lastOne {
			end = lines[i+1+next].At
		}
		if st == model.Run && !(lastOne && on) {
			end = min(end, x.At+runFor)
		}
		if mate && st != model.Run {
			end = min(end, x.At+2*hour) // its own tasks tell the longer story
			if st == model.You {
				continue
			}
		}
		if end <= b.from || end <= x.At {
			continue
		}
		s := span{from: max(x.At, b.from), to: end, state: st, name: name, task: id}
		if mate {
			s.name, s.task = "", ""
		}
		if (st == model.You || st == model.Wait) && b.Now-x.At > day && x.Until < b.Now {
			continue // parked, not waiting: it says nothing about these hours
		}
		if x.Wait == "time" {
			continue // an appointment holds nothing up
		}
		if st == model.Bad {
			s.cause = b.cause(x.Text)
		}
		l.spans = append(l.spans, s)
	}
	if on {
		start := b.Now - 2*minute
		if n := len(lines); n > 0 && lines[n-1].At > b.Now-2*hour {
			start = min(start, lines[n-1].At)
		}
		l.spans = append(l.spans, span{from: max(start, b.from), to: b.Now, state: model.Run, name: name, task: id})
		l.live = b.Now
	}
}

// cause names the repeated error a text is about.
func (b *builder) cause(text string) string {
	low := strings.ToLower(text)
	for _, r := range b.Config.Repeats {
		if hasWord(low, r.Words) {
			return r.Name
		}
	}
	return ""
}

func hasWord(low string, list []string) bool {
	return slices.ContainsFunc(list, func(w string) bool {
		w = strings.ToLower(w)
		for at := 0; w != ""; {
			i := strings.Index(low[at:], w)
			if i < 0 {
				return false
			}
			i += at
			if !letterAt(low, i-1) && !letterAt(low, i+len(w)) {
				return true
			}
			at = i + len(w)
		}
		return false
	})
}

func letterAt(s string, i int) bool {
	return i >= 0 && i < len(s) && (s[i] >= 'a' && s[i] <= 'z' || s[i] >= '0' && s[i] <= '9')
}

func (b *builder) done(h *source.Home, l *lane, x words.Line, id, name string) {
	if id == "" {
		m := childKey.FindStringSubmatch(x.Key)
		if m == nil {
			return
		}
		id, name = h.Name+"/"+m[1], b.name(m[1], "")
		for _, t := range h.Tasks {
			if t.ID == m[1] {
				name = b.name(t.ID, t.Title)
			}
		}
	}
	s := b.Memo.sentence(x.Text)
	if s.Text == "" {
		return
	}
	f := model.Finished{Agent: h.Name, Task: id, Name: name, Text: s.Text, At: x.At, Links: s.Links}
	for i := range b.snap.Done { // one row for one piece of work, the newest word wins
		if o := &b.snap.Done[i]; o.Task == id {
			if o.At < f.At {
				*o = f
			}
			return
		}
	}
	b.snap.Done = append(b.snap.Done, f)
}

// Words an agent uses at each step. Without one of them the step stays empty.
var stepWords = []struct {
	step  int
	words []string
}{
	{3, []string{"review", "published", "pr ready", "green", "merge", "approved", "submit"}},
	{2, []string{"test", "tests", "e2e", "verify", "verifying", "proof", "checked", "checking", "check", "validation", "smoke"}},
	{0, []string{"reading", "investigating", "investigation", "understanding", "planning", "design", "scouting", "research"}},
	{1, []string{"building", "implementing", "writing", "implemented", "coding", "fixing", "build", "deploy", "deploying", "rebasing", "refactoring"}},
}

func step(l *words.Line) int {
	if l.State() == model.Done {
		return 4
	}
	low := strings.ToLower(l.Text)
	for _, s := range stepWords {
		if hasWord(low, s.words) {
			return s.step
		}
	}
	return -1
}

var titleNoise = regexp.MustCompile(`^[^\p{L}\p{N}]*(?:π\s*\S*\s*)?[^\p{L}\p{N}]*(?:[A-Z]{3,}: )?`)

// terminals adds Rex terminals that belong to no known task.
func (b *builder) terminals() {
	for _, x := range b.Blocks {
		if b.used[x.ID] || x.Title == "" || x.State == "idle" {
			continue
		}
		var l *lane
		if len(b.Homes) == 0 {
			for _, o := range b.lanes {
				if o.name == x.Session {
					l = o
				}
			}
			if l == nil {
				l = &lane{name: x.Session}
				b.lanes = append(b.lanes, l)
			}
		} else {
			l = b.lanes[0]
		}
		title := strings.TrimSpace(titleNoise.ReplaceAllString(x.Title, ""))
		if title == "" {
			continue
		}
		at := x.Updated.Unix()
		m := &model.Task{ID: "rex/" + x.ID, Agent: l.name, Name: words.Short(title), Now: words.Tidy(title), At: at, Step: -1, From: "rex"}
		switch {
		case x.State == "working":
			m.State = model.Run
			l.spans = append(l.spans, span{from: max(min(at, b.Now-2*minute), b.from), to: b.Now, state: model.Run, name: m.Name, task: m.ID})
			l.live = b.Now
		case x.State == "blocked" && b.Now-at < day:
			m.State = model.You // the terminal waits for an answer
			l.spans = append(l.spans, span{from: max(at, b.from), to: b.Now, state: model.You, name: m.Name, task: m.ID})
			l.live = max(l.live, at)
		default:
			continue
		}
		l.tasks = append(l.tasks, m)
	}
}

// boards adds review pages where a comment waits and no agent listens.
func (b *builder) boards() {
	if len(b.lanes) == 0 {
		if len(b.Boards) == 0 {
			return
		}
		b.lanes = append(b.lanes, &lane{name: "Lavish"})
	}
	for _, x := range b.Boards {
		if x.Pending == 0 || x.Listening {
			continue
		}
		l := b.lanes[0]
		for i, h := range b.Homes {
			if h.Path != "" && strings.HasPrefix(x.File, h.Path+"/") && i < len(b.lanes) {
				l = b.lanes[i]
			}
		}
		title := strings.TrimSuffix(filepath.Base(x.File), filepath.Ext(x.File))
		link, _ := words.SafeLink(x.URL)
		link.Label = title
		l.live = b.Now
		l.tasks = append(l.tasks, &model.Task{ID: "board/" + x.URL, Agent: l.name, Name: b.name(title, ""), State: model.Bad,
			At: b.Now, Wait: "unread", Step: -1, From: "board", Links: []words.Link{link}})
	}
}
