package watch

import (
	"cmp"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/agent"
	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/paint"
	"github.com/Huy-Hieuu/quarterdeck/internal/plain"
	"github.com/Huy-Hieuu/quarterdeck/internal/say"
	"github.com/Huy-Hieuu/quarterdeck/internal/words"
)

// A matter is a line of talk that goes on for days: a client, a project. The
// list on the left names the matters, and the middle says of the chosen one
// where it stands: what was said last, what waits for the person, what waits
// for somebody else, and what is next. Nothing here is a feed: a matter has
// few lines, and each one says something that still counts.

const (
	homeAll   = "*" // all questions, or all matters in one page
	homeRest  = "~" // the ones nothing happens in
	matterKey = "\x00"
	mineMost  = 3 // lines for what waits for the person in one matter of the overview
	lookFor   = 1500 * time.Millisecond
	fewSaid   = 4 // what was said before these is one line to open
)

// matters are the matters in the order of the list.
func (u *ui) matters() []*model.Matter {
	if u.snap == nil || len(u.snap.Matters) == 0 {
		return nil
	}
	if u.mlist != nil {
		return u.mlist
	}
	at := make(map[string]int, len(u.mOrder))
	for i, id := range u.mOrder {
		at[id] = i + 1
	}
	list := make([]*model.Matter, len(u.snap.Matters))
	for i := range u.snap.Matters {
		list[i] = &u.snap.Matters[i]
	}
	slices.SortStableFunc(list, func(a, b *model.Matter) int {
		x, y := at[a.ID], at[b.ID]
		switch {
		case x > 0 && y > 0:
			return x - y
		case x > 0 || y > 0: // one that is new stands after the ones the person knows
			return y - x
		}
		return cmp.Compare(b.At, a.At)
	})
	u.mlist = list
	return list
}

func (u *ui) matterBy(id string) *model.Matter {
	for _, m := range u.matters() {
		if m.ID == id {
			return m
		}
	}
	return nil
}

// matterOf is the matter a decision belongs to, or nil.
func (u *ui) matterOf(a *model.Ask) *model.Matter {
	if a == nil || u.snap == nil || u.dueOf(a) != nil {
		return nil
	}
	for i := range u.snap.Matters {
		if m := &u.snap.Matters[i]; m.Holds(a) {
			return m
		}
	}
	return nil
}

// asksOf are the decisions of a matter that wait.
func (u *ui) asksOf(m *model.Matter) (out []*model.Ask) {
	for _, a := range u.open() {
		if !a.Unread && u.matterOf(a) == m {
			out = append(out, a)
		}
	}
	return out
}

// rank says how much a matter wants to be seen: 0 has a question for the
// person, 1 has news or something to do, 2 is quiet.
func (u *ui) rank(m *model.Matter) int {
	switch {
	case len(of(u.waiting().asks, m)) > 0:
		return 0
	case m.New() || slices.ContainsFunc(u.waiting().chores, func(s stop) bool { return s.m == m }):
		return 1
	}
	return 2
}

// sortMatters puts the matters in order: what waits for the person first. All
// of them move only when nobody looks; else only new ones find their place.
func (u *ui) sortMatters() {
	u.mlist = nil
	list := u.matters()
	if len(list) == 0 {
		u.mOrder, u.mCalm = nil, nil
		return
	}
	if u.mOrder == nil {
		ranks := make(map[*model.Matter]int, len(list))
		for _, m := range list {
			ranks[m] = u.rank(m)
		}
		slices.SortStableFunc(list, func(a, b *model.Matter) int { return ranks[a] - ranks[b] })
		u.mCalm = nil
	}
	calm := make(map[string]bool, len(list))
	u.mOrder = u.mOrder[:0]
	for _, m := range list {
		u.mOrder = append(u.mOrder, m.ID)
		if was, ok := u.mCalm[m.ID]; ok {
			calm[m.ID] = was
		} else {
			calm[m.ID] = u.rank(m) == 2
		}
	}
	u.mCalm, u.mlist = calm, list
}

// tucked reports a matter that has no line of its own in the list.
func (u *ui) tucked(m *model.Matter) bool { return u.mCalm[m.ID] && u.rank(m) == 2 }

// newMatters counts the matters that changed since the person looked.
func (u *ui) newMatters() (n int) {
	for _, m := range u.matters() {
		if m.New() {
			n++
		}
	}
	return n
}

// fitMatter makes sure that the matter in the middle is still there.
func (u *ui) fitMatter() {
	if u.view != "matter" {
		return
	}
	switch {
	case len(u.matters()) == 0:
		u.view, u.matter, u.sel = "", "", -1
	case one(u.matter) && u.matterBy(u.matter) == nil:
		u.matter, u.restOn, u.sel, u.down = homeFirst, false, -1, 0
	}
}

// openMatter puts a matter in the middle.
func (u *ui) openMatter(id string) {
	if len(u.matters()) == 0 {
		return
	}
	if u.view != "matter" {
		u.show("matter")
	} else if u.typing != "" {
		u.stopTyping()
	}
	u.matter, u.down, u.fromMatter, u.upRow = id, 0, false, ""
	u.sighted, u.unshown, u.fromFind = nil, 0, false
	u.restOn, u.whyOn, u.lit, u.litAt = false, false, "", 0
	u.moved = u.now() // its first question comes under the hand: the second half of a double click answers nothing
	u.rowTo(-1)
	u.stale()
	u.stop(reading)
	if m := u.matterBy(id); m != nil {
		if u.sawAt == nil {
			u.sawAt = map[string]int64{}
		}
		u.sawAt[id] = m.Seen
		if m.New() {
			u.play(reading, id)
		}
	}
}

// hereFor is how long after a key the person is taken to be at the screen.
const hereFor = 2 * time.Minute

// attends reports that somebody looks at the screen: the window has the
// focus and a key was pressed not long ago.
func (u *ui) attends() bool { return !u.blurred && u.elapsed(u.touched) < hereFor }

// elapsed is the time that went by on the clock on the wall. The other clock
// of the computer stands still while it sleeps: a lid that was closed for
// five hours must count as five hours away.
func (u *ui) elapsed(t time.Time) time.Duration { return u.now().Round(0).Sub(t.Round(0)) }

// answerOf is the answer to a decision in the words the person saw on it.
func (u *ui) answerOf(a *model.Ask) string {
	switch a.Answer.Kind {
	case model.Skip:
		return u.words.T("kSkip")
	case model.Rewrite:
		return u.words.T("kRewrite")
	}
	for _, o := range a.Options {
		if o.Reply == a.Answer.Text && o.Label != "" {
			return o.Label
		}
	}
	return a.Answer.Text
}

// unfoldAll opens the folds of a matter, so that a row behind one is found.
func (u *ui) unfoldAll(id string) {
	if u.unfolded == nil {
		u.unfolded = map[string]bool{}
	}
	for _, k := range []string{"said", "decided", "ticked"} {
		u.unfolded[id+"/"+k] = true
	}
	u.stale()
}

// looked says that the person has read the matter that is open: it was in
// sight long enough, with every new row of it, and somebody was there.
func (u *ui) looked(id string) {
	m := u.matterBy(id)
	if m == nil || u.view != "matter" || u.matter != id || !m.New() || u.unshown > 0 || !u.attends() || u.help || u.lead {
		return // the keys or the commands lie over it: nothing under them is read
	}
	m.Seen = m.At // until the next snapshot says the same
	if u.link != nil {
		go u.link.post(u.ctx, "looked", map[string]any{"id": id, "until": m.At}, nil)
	}
}

// reread starts the time again that a look takes, when the matter that is
// open has news: something came while it was read, or the server did not
// hear that it was seen.
func (u *ui) reread() {
	if u.view != "matter" {
		return
	}
	if m := u.matterBy(u.matter); m != nil && m.New() && u.unshown == 0 && u.attends() {
		if _, on := u.moves[reading]; !on {
			u.play(reading, m.ID)
		}
	}
}

// matterNews says in a calm line that a matter has news that came while the
// person was here. The one that is open shows it by itself.
func (u *ui) matterNews(was *model.Snapshot) {
	if was == nil || len(was.Matters) == 0 || u.view == "matter" && u.matter == homeAll {
		return
	}
	before := make(map[string]int64, len(was.Matters))
	for i := range was.Matters {
		before[was.Matters[i].ID] = was.Matters[i].At
	}
	var names []string
	for _, m := range u.matters() {
		if at, known := before[m.ID]; m.New() && (!known || m.At > at) && !(u.view == "matter" && u.matter == m.ID) {
			names = append(names, m.Title)
		}
	}
	switch t := u.words.T; len(names) {
	case 0:
	case 1:
		u.say("● "+t("mNewsIn", "n", cut(names[0], 40)), toastFor)
	default:
		u.say("● "+t("mNew", "n", num(len(names))), toastFor)
	}
}

// openOverview opens the page that says where every matter stands, with the
// first one chosen that has news.
func (u *ui) openOverview() {
	u.openMatter(homeAll)
	u.restOn = true
	for _, m := range u.matters() {
		if m.New() {
			u.sel, u.rowKey = 0, matterRowKey(m.ID)
			return
		}
	}
}

// openUnread opens the first answer that was not read.
func (u *ui) openUnread() {
	for _, a := range u.open() {
		if a.Unread {
			u.hop(a.ID)
			return
		}
	}
}

// greet opens the first page: at the start, and for someone who comes back to
// news. It takes nothing from under the hands.
func (u *ui) greet(start bool) {
	if len(u.matters()) == 0 || !start && u.newMatters() == 0 || u.typing != "" || u.final != "" || u.view != "" && u.view != "matter" || u.onFirst() {
		return
	}
	if key := u.boxKey(); key != "" && u.drafts[key] != "" {
		return
	}
	u.openMatter(homeFirst)
	u.trail = nil
}

// entry is one line of the list on the left.
type entry struct {
	kind   int
	head   string
	matter *model.Matter
	ask    *model.Ask
	gone   *ghost
	n      int
	text   string // its words, when they were folded for the width
}

const (
	eGap    = iota
	eHead   // the name of a group
	eAll    // the questions of all matters
	eMatter // a matter
	eAsk    // a decision
	eGone   // one that was answered and keeps its line
	eNews   // the matters with news, in one line
	eUnread // the answers that were not read, in one line
	eRest   // the quiet matters, in one line
	eMore   // the second line of a decision whose name is long
	eName   // the second line of a matter whose name is long
)

// index are the lines of the list beside the matters: which of them ask
// something, and in one line each how many have news and how many are quiet.
// What they say and ask is in the middle, once.
func (u *ui) index() []entry {
	wait, here := u.waiting(), u.matter
	if u.view != "matter" {
		here = ""
		if m := u.matterOf(u.current()); m != nil {
			here = m.ID
		}
	}
	out := []entry{{kind: eAll, n: len(wait.asks)}, {}}
	calm := 0
	for _, m := range u.matters() {
		if n := wait.in[m.ID]; n > 0 || m.ID == here {
			out = append(out, entry{kind: eMatter, matter: m, n: n})
		}
		calm += btoi(u.tucked(m))
	}
	if len(out) > 2 {
		out = append(out, entry{})
	}
	for _, e := range []entry{{kind: eNews, n: u.newMatters()}, {kind: eUnread, n: len(only(u.open(), true))}, {kind: eRest, n: calm}} {
		if e.n > 0 {
			out = append(out, e)
		}
	}
	return out
}

// entries are the lines of the list, and how many decisions wait in it.
func (u *ui) entries() (out []entry, wait int) {
	if len(u.matters()) > 0 {
		return u.index(), 0
	}
	t, now := u.words.T, u.now()
	list := u.open()
	var soon, loose, news []entry
	for _, id := range u.order {
		var e entry
		if i := place(list, id); i >= 0 {
			wait++
			e = entry{kind: eAsk, ask: list[i]}
		} else if i := slices.IndexFunc(u.ghosts, func(l ghost) bool { return l.ask.ID == id }); i >= 0 {
			l := &u.ghosts[i]
			if !l.until.IsZero() && !now.Before(l.until) {
				continue
			}
			e = entry{kind: eGone, ask: &l.ask, gone: l}
		} else {
			continue
		}
		e.head = u.heads[id]
		switch {
		case e.head == t("dueSoon") || e.head == t("urgent"):
			soon = append(soon, e)
		case e.head == t("listNews"):
			news = append(news, e)
		case strings.HasPrefix(e.head, matterKey): // its matter is gone
			e.head = u.plainGroup(e.ask)
			loose = append(loose, e)
		default:
			loose = append(loose, e)
		}
	}
	group := func(lines []entry) {
		head := ""
		for _, e := range lines {
			if e.head != head {
				if len(out) > 0 {
					out = append(out, entry{})
				}
				out, head = append(out, entry{kind: eHead, head: e.head}), e.head
			}
			out = append(out, e)
		}
	}
	group(soon)
	group(loose)
	group(news)
	return out, wait
}

// onLine reports the line of what is in the middle: a matter, or the matter
// of the decision that is open.
func (u *ui) onLine(e *entry) bool {
	if u.view != "matter" {
		switch e.kind {
		case eAsk:
			return e.ask.ID == u.cur
		case eMatter, eName:
			return u.matterOf(u.current()) == e.matter
		case eUnread:
			a := u.current()
			return a != nil && a.Unread
		}
		return false
	}
	switch e.kind {
	case eAll:
		return u.matter == homeAll && !u.restOn
	case eNews:
		return u.matter == homeAll && u.restOn
	case eRest:
		return u.matter == homeRest
	case eMatter, eName:
		return u.matter == e.matter.ID
	}
	return false
}

// walk goes up or down the list, and stops at its ends: a step too far
// would land on something far away without a sign.
func (u *ui) walk(by int) {
	list, _ := u.entries()
	var stops []entry
	at := -1
	for _, e := range list {
		switch e.kind {
		case eAll, eMatter, eAsk, eNews, eUnread, eRest:
			if u.onLine(&e) {
				at = len(stops)
			}
			stops = append(stops, e)
		}
	}
	if len(stops) == 0 {
		return
	}
	next := min(max(at+by, 0), len(stops)-1)
	if at < 0 {
		next = 0
	}
	if next == at {
		return
	}
	switch e := stops[next]; e.kind {
	case eAll:
		u.openMatter(homeAll)
	case eNews: // the arrows stay in the list
		u.openMatter(homeAll)
		u.restOn = true
	case eUnread:
		u.openUnread()
		return
	case eRest:
		u.openMatter(homeRest)
	case eMatter:
		u.openMatter(e.matter.ID)
	default:
		u.hop(e.ask.ID)
		return
	}
	u.arrange()
}

// lastSaid is the second line of a matter in the list.
func (u *ui) lastSaid(m *model.Matter) string {
	if x := m.Last(); x != nil {
		return u.whoSaid(x) + ": " + x.Text
	}
	return m.Now
}

func (u *ui) whoSaid(x *model.Item) string {
	if x.Mine || x.Who == "" && x.Kind == model.ItemSent {
		return u.words.T("mYou")
	}
	if x.Who == "" {
		return "·"
	}
	return x.Who
}

// clock is a time as short as it reads well: the hour today, else the day.
func (u *ui) clock(at int64) string {
	if at == 0 {
		return ""
	}
	if now := u.now().Unix(); say.DayOf(at, now) != 0 {
		return u.words.DayMonth(at)
	}
	return say.HM(at)
}

func (u *ui) ago(at int64) string {
	if at == 0 {
		return ""
	}
	return u.words.Span(u.now().Unix() - at)
}

// halt is something in the middle that the keys can choose.
type halt struct {
	top, rows int
	key       string // what it is, so that the choice stays on it when rows come and go
	open      func() // what Enter does
	word      string // and its name in the row of keys
	text      string // what a copy takes
	matter    string
	item      *model.Item
	pin       *model.Pin
	link      string
	tick      bool       // the person can say that it is over
	done      bool       // and this one was ticked off: it can come back
	date      *model.Ask // the card of a date that came: closing the row ends the date
	fresh     bool       // it came since the person looked
}

// is reports whether the row shows this item, as it is or pinned.
func (h halt) is(item string) bool {
	return h.item != nil && h.item.ID == item || h.pin != nil && h.pin.Item == item
}

// The names of the rows that can be chosen, by what they show. The name of an
// item is its own only in its matter.
func itemKey(matter, id string) string { return "i:" + matter + "/" + id }
func askKey(id string) string          { return "a:" + id }
func matterRowKey(id string) string    { return "m:" + id }

// page is what the middle shows of the matters: its name, a word for the right
// end of that line, the rows, and the ones that can be chosen.
type matterPage struct {
	mark     string
	markInk  color
	title    string
	sub      string
	alarm    bool // sub says that something is wrong
	right    string
	rows     []piece
	halts    []halt
	sentence string // what the agent is told that is on the screen

	asking  bool     // the questions are on it, and the rest of the matter is counted at the foot
	rest    []string // those counts, by kind
	restAll string   // all of them in one, for a narrow screen
	unseen  int      // new lines that this page does not show
}

// pageBuilder puts rows under each other and notes where the ones to choose are.
type pageBuilder struct {
	u    *ui
	w    int
	page matterPage
	at   int
}

func (b *pageBuilder) add(p piece) {
	b.page.rows = append(b.page.rows, p)
	b.at += p.rows
}

func (b *pageBuilder) air() {
	if n := len(b.page.rows); n > 0 && b.page.rows[n-1].draw != nil {
		b.add(gap(1))
	}
}

// old says on a page that the matters cannot be read now: in its title since
// when what is shown is old, and with why in its first rows why, in whole words.
func (b *pageBuilder) old(why bool) {
	u := b.u
	bad, since := u.mattersBad()
	if bad == "" {
		return
	}
	b.page.sub, b.page.alarm = "✕ "+bad, true
	if since != "" {
		b.page.sub = "✕ " + u.words.T("mOldSince", "t", since)
	}
	if !why || wd(b.page.title)+wd("✕ "+bad)+8 <= b.w && since == "" { // the title says it all
		return
	}
	for _, s := range fold("✕ "+bad, b.w-1, 3) {
		b.add(piece{1, func(g *grid, y int) { g.Text(1, y, s, u.p.Bad, look{}) }})
	}
	b.add(gap(1))
}

// head is the name of a part.
func (b *pageBuilder) head(word string, n int, ink color) {
	b.air()
	b.add(piece{1, func(g *grid, y int) {
		x := g.Text(1, y, word, ink, look{At: bold})
		if n > 0 {
			g.Text(x+1, y, num(n), ink, look{})
		}
	}})
}

// row is one thing to choose. Its sign stands in the first cells, then its
// lines, and at the right end of the first one a word.
type matterRow struct {
	sign    string
	signInk color
	lead    string // a name before the words
	leadInk color
	lines   []line
	right   string
	rightIn color
	part    string // a few of its words that have an ink of their own
	partInk color
	fresh   bool
	pinned  bool
	panel   bool // it stands on a ground of its own
	halt    halt
}

// leadMost and rightMost are the cells a name before the words and a word at
// the right end may take of a row that is w wide: the words keep the rest.
func leadMost(w int) int  { return max(8, w*3/5) }
func rightMost(w int) int { return max(6, w/3) }

// room is what the first line of a row has for its words.
func (b *pageBuilder) room(r *matterRow) (before, after int) {
	r.lead, r.right = cut(r.lead, leadMost(b.w)), cut(r.right, rightMost(b.w))
	return 3 + wd(r.lead) + btoi(r.lead != ""), wd(r.right) + 2 + 2*btoi(r.pinned)
}

func (b *pageBuilder) row(r matterRow) {
	u, w, i := b.u, b.w, len(b.page.halts)
	n := max(1, len(r.lines))
	r.lead, r.right = cut(r.lead, leadMost(w)), cut(r.right, rightMost(w))
	h := r.halt
	h.top, h.rows, h.fresh = b.at, n, r.fresh
	b.page.halts = append(b.page.halts, h)
	b.add(piece{n, func(g *grid, y int) {
		p := u.p
		z := u.zone("halt:"+num(i), func() { u.pressHalt(i) })
		on := u.view == "matter" && u.sel == i
		bg := p.Bg
		switch {
		case on:
			bg = p.Sel
		case u.hot(z):
			bg = p.Raise
		case r.panel:
			bg = p.Panel
		}
		g.Fill(0, y, w+2, n, bg, z)
		k := look{Zn: z}
		switch {
		case on:
			for j := range n {
				g.Set(0, y+j, "▎", p.You, k)
			}
		case r.fresh: // all of what is new, down its side
			for j := range n {
				g.Set(0, y+j, "▎", p.Done, k)
			}
		}
		x := g.Text(1, y, r.sign, r.signInk, k) + 1
		if r.sign == "" {
			x = 1
		}
		if r.lead != "" {
			x = g.Text(x, y, r.lead, r.leadInk, look{At: bold, Zn: z}) + 1
		}
		end := w + 1
		if r.right != "" {
			g.Right(end, y, r.right, r.rightIn, k)
			end -= wd(r.right) + 1
		}
		if r.pinned {
			g.Right(end, y, "★", p.Key, k)
		}
		for j, l := range r.lines {
			at := x
			if j > 0 {
				at = 3
			}
			x := g.Text(at, y+j, l.text, l.ink, look{At: l.at, Zn: z})
			if i := strings.LastIndex(l.text, r.part); i >= 0 && r.part != "" {
				g.Text(x-wd(l.text[i:]), y+j, r.part, r.partInk, look{At: l.at, Zn: z})
			}
			if sign, _, ok := strings.Cut(l.text, " "); ok && l.mark != 0 {
				g.Text(at, y+j, sign, l.mark, look{Zn: z})
			}
		}
	}})
}

// words folds a text for a row: the first line is shorter by what stands
// before and after it.
func (b *pageBuilder) words(s string, before, after, most int, ink color, at paint.Attr) []line {
	w, s := b.w, strings.TrimSpace(s)
	first := max(8, w-before-after)
	rest := max(8, w-3)
	var out []line
	all := cell.Wrap(s, first)
	if len(all) > 1 { // the lines after the first one have more room
		head := all[0]
		tail := strings.TrimSpace(strings.TrimPrefix(s, head))
		all = append([]string{head}, cell.Wrap(tail, rest)...)
	}
	if most > 0 && len(all) > most {
		all = all[:most]
		all[most-1] = cut(strings.TrimRight(all[most-1], " .,;:")+" …", rest)
	}
	for _, r := range all {
		out = append(out, line{text: r, ink: ink, at: at})
	}
	return out
}

// inShort is the first sentence of a text, with a sign when there is more.
func inShort(s string) string {
	if list := plain.Cut(s); len(list) > 1 {
		return list[0] + " …"
	}
	return s
}

// chores are the rows of what the person does by hand and nobody asks about.
// On the page of all matters each says where it belongs.
func (b *pageBuilder) chores(list []stop, all bool, fresh func(int64) bool) {
	if len(list) == 0 {
		return
	}
	u, p, t := b.u, b.u.p, b.u.words.T
	b.head(t("chores"), len(list), p.You)
	for _, s := range list {
		r := matterRow{sign: "○", signInk: p.You, rightIn: p.Mut}
		text, h := "", halt{key: s.key()}
		if s.m != nil {
			h.matter = s.m.ID
		}
		if x := s.item; x != nil {
			text, r.right, r.rightIn, r.fresh = x.Do, x.Due, p.You, fresh(x.At)
			h.text, h.item, h.link, h.tick = x.Do, x, x.URL, true
			if full := cmp.Or(x.Body, x.Text); full != x.Do { // all that was written about it
				h.text, h.open, h.word = full, u.flip("chore/"+h.key), t("mWhole")
			}
			for _, pin := range u.pinsOf(s.m.ID) {
				if pin.Item == x.ID {
					h.pin, r.pinned = pin, true
				}
			}
		} else {
			text, r.right, r.rightIn = s.ask.Question, u.askDue(s.ask), p.You
			h.text, h.open, h.word = text, func() { u.hop(s.ask.ID) }, t("kOpen")
		}
		if all && r.right == "" {
			if r.rightIn = p.Mut; s.m != nil {
				r.right = s.m.Title
			} else if s.ask != nil {
				r.right, _ = u.project(s.ask)
			}
		}
		before, after := b.room(&r)
		r.lines = b.words(text, before, after, 2, p.Ink, 0)
		if h.item != nil && u.unfolded["chore/"+h.key] {
			h.word = t("mLess")
			for _, para := range strings.Split(strings.TrimSpace(h.text), "\n") {
				for _, s := range cell.Wrap(cell.Clean(para), max(8, b.w-3)) {
					r.lines = append(r.lines, line{text: s, ink: p.Mut})
				}
			}
		}
		r.halt = h
		b.row(r)
	}
}

// flip opens or folds one row by its name.
func (u *ui) flip(key string) func() {
	return func() {
		if u.unfolded == nil {
			u.unfolded = map[string]bool{}
		}
		u.unfolded[key] = !u.unfolded[key]
		u.stale()
	}
}

// brief is the page of one matter.
func (u *ui) brief(m *model.Matter, w int) matterPage {
	p, t := u.p, u.words.T
	b := &pageBuilder{u: u, w: w}
	b.page.mark, b.page.markInk, b.page.title = "◆", p.You, m.Title
	if u.rank(m) > 0 {
		b.page.mark, b.page.markInk = "○", p.Mut
	}
	b.page.sub = strings.Trim(m.Group+" · "+m.With, " ·")
	if m.At > 0 {
		b.page.right = t("mChanged", "t", u.ago(m.At))
	}
	b.old(false)
	saw, seen := u.sawAt[m.ID]
	fresh := func(at int64) bool { return seen && saw > 0 && at > saw } // on a first look everything is new, so nothing is marked
	open := func(key string) bool { return u.unfolded[m.ID+"/"+key] }
	flip := func(key string) func() { return u.flip(m.ID + "/" + key) }

	// A pinned item stays where it belongs, with a star. Under the pins stand
	// the words of the person and what is not on the page any more.
	pinOf, byText := map[string]*model.Pin{}, map[string]*model.Pin{}
	var pins []*model.Pin
	for _, x := range u.pinsOf(m.ID) {
		if k := slices.IndexFunc(m.Items, func(i model.Item) bool { return i.ID == x.Item }); x.Item != "" && k >= 0 && !m.Items[k].Done {
			pinOf[x.Item] = x
		} else {
			pins = append(pins, x)
			if x.Item == "" {
				byText[x.Text] = x
			}
		}
	}
	var said, decided, others, dates, notes, links, ticks []*model.Item
	for i := range m.Items {
		x := &m.Items[i]
		asks := x.Waits() && !x.Chore()
		if !x.Done && asks == u.restOn && fresh(x.At) && !u.sighted[itemKey(m.ID, x.ID)] { // it stands on the other page
			b.page.unseen++
		}
		switch {
		case x.Ticked:
			ticks = append(ticks, x)
		case x.Done, x.Waits():
		case x.Kind == model.ItemSaid || x.Kind == model.ItemSent:
			said = append(said, x)
		case x.Kind == model.ItemDecided:
			decided = append(decided, x)
		case x.Kind == model.ItemOthers:
			others = append(others, x)
		case x.Kind == model.ItemDate:
			dates = append(dates, x)
		case x.Kind == model.ItemLink:
			links = append(links, x)
		default:
			notes = append(notes, x)
		}
	}
	newest := func(a, b *model.Item) int { return cmp.Compare(b.At, a.At) }
	slices.SortStableFunc(said, newest)
	slices.SortStableFunc(decided, newest)
	slices.SortStableFunc(notes, newest)
	slices.SortStableFunc(others, func(a, b *model.Item) int { return cmp.Compare(a.At, b.At) })
	// What the person answered on the cards of this matter is decided too.
	type done struct {
		text string
		at   int64
		item *model.Item
		key  string
	}
	var chosen []done
	for _, x := range decided {
		chosen = append(chosen, done{x.Text, x.At, x, ""})
	}
	if u.snap != nil {
		for a := range u.snap.Every() {
			if a.Answer != nil && a.Answer.State != "failed" && u.matterOf(a) == m {
				chosen = append(chosen, done{a.Question + " → " + u.answerOf(a), a.Answer.At, nil, "d:" + a.ID})
			}
		}
	}
	slices.SortStableFunc(chosen, func(a, b done) int { return cmp.Compare(b.at, a.at) })

	b.page.sentence = m.Now
	wait := u.waiting()
	stops, chores := of(wait.asks, m), of(wait.chores, m)
	if !u.restOn {
		all := 0
		for _, x := range []struct {
			word string
			n    int
		}{{"restChores", len(chores)}, {"restSaid", len(said)}, {"restDecided", len(chosen)}, {"restOthers", len(others)}, {"restKeep", len(dates) + len(notes) + len(links)}, {"restPins", len(pins)}, {"mTicked", len(ticks)}} {
			if x.n > 0 {
				b.page.rest = append(b.page.rest, t(x.word, "n", num(x.n)))
				all += x.n
			}
		}
		if all > 0 {
			b.page.restAll = t("restAll", "n", num(all))
		}
		return u.questions(b, m, stops, fresh, byText, pinOf)
	}

	// Where it stands, and what is next.
	if m.Now != "" {
		for _, r := range cell.Wrap(m.Now, w) {
			b.add(piece{1, func(g *grid, y int) { g.Text(1, y, r, p.Ink, look{At: bold}) }})
		}
	}
	if m.Next != "" {
		for i, r := range cell.Wrap(m.Next, w-2) {
			b.add(piece{1, func(g *grid, y int) {
				if i == 0 {
					g.Text(1, y, "→", p.Run, look{At: bold})
				}
				g.Text(3, y, r, p.Ink, look{})
			}})
		}
	}
	// What waits stands on the page of the questions. A pin on one of them is
	// kept in sight here, as every pin.
	for _, s := range stops {
		if x := s.source(); x != nil && pinOf[x.ID] != nil {
			pins = append(pins, pinOf[x.ID])
		}
	}
	b.chores(chores, false, fresh)

	// body are all the words of an item, when it is open.
	body := func(text string) (out []line) {
		for _, para := range strings.Split(strings.TrimSpace(text), "\n") {
			para = cell.Clean(para)
			if para == "" {
				if len(out) > 0 && out[len(out)-1].text != "" {
					out = append(out, line{})
				}
				continue
			}
			for _, r := range cell.Wrap(para, max(8, w-3)) {
				out = append(out, line{text: r, ink: p.Ink})
			}
		}
		return out
	}
	// put is the row of an item: its words in most lines, all of them when it
	// is open, and what the keys can do with it.
	put := func(r matterRow, x *model.Item, most int) {
		r.fresh, r.pinned = fresh(x.At), pinOf[x.ID] != nil
		// A long day or name is not cut to fit beside the words: it gets
		// rows of its own, the name before them and the day after them.
		lead, right := "", ""
		if wd(r.lead) > max(24, w/3) {
			lead, r.lead = r.lead, ""
		}
		if wd(r.right) > rightMost(w) {
			right, r.right = r.right, ""
		}
		before, after := b.room(&r)
		key := itemKey(m.ID, x.ID)
		begin := x.Text
		if x.URL == "" { // a link opens the page it leads to, so its words have no other place
			begin = inShort(x.Text)
		}
		whole, short := b.words(x.Text, before, after, 0, p.Ink, 0), b.words(begin, before, after, most, p.Ink, 0)
		more := len(short) < len(whole) || begin != x.Text
		if r.lines = short; open(key) && x.URL == "" {
			r.lines = whole
		}
		if lead != "" {
			r.lines = append(b.words(lead, before, after, 2, r.leadInk, bold), r.lines...)
		}
		if right != "" {
			r.lines = append(r.lines, b.words(right, 3, 0, 2, r.rightIn, 0)...)
		}
		h := halt{key: key, text: x.Text, matter: m.ID, item: x, pin: pinOf[x.ID], link: x.URL,
			tick: x.Kind == model.ItemOthers}
		switch {
		case x.URL != "":
			h.open, h.word, h.text = func() { u.browse(x.URL) }, t("kLink"), x.URL
		case x.Body != "" || more:
			h.open, h.word, h.text = flip(key), t("mWhole"), cmp.Or(x.Body, x.Text)
			if open(key) {
				h.word = t("mLess")
			}
		}
		if x.Body != "" && open(key) {
			r.lines = append(r.lines, body(x.Body)...)
		}
		r.halt = h
		b.row(r)
	}
	// few are the first of a list, and after them the pinned ones and the
	// new ones: a pin is never folded away, and a line that came while the
	// person was away is not seen by being counted in a fold.
	few := func(list []*model.Item, key string) (show []*model.Item, hidden int) {
		if len(list) <= fewSaid+1 || open(key) {
			return list, 0
		}
		for i, x := range list {
			if i < fewSaid || pinOf[x.ID] != nil || fresh(x.At) {
				show = append(show, x)
			}
		}
		return show, len(list) - len(show)
	}
	fold := func(key, word string, hidden, all int) {
		if hidden == 0 && !(open(key) && all > fewSaid+1) {
			return
		}
		if hidden == 0 {
			word = t("mLess")
		}
		r := matterRow{sign: "…", signInk: p.Mut, lines: []line{{text: word, ink: p.Mut}}}
		r.halt = halt{key: "f:" + key, open: flip(key), word: t("kOpen"), matter: m.ID}
		b.row(r)
	}

	if len(pins) > 0 {
		b.head(t("mPins"), 0, p.Mut)
		for _, x := range pins {
			r := matterRow{sign: "★", signInk: p.Key, right: u.ago(cmp.Or(x.Was, x.At)), rightIn: p.Faint}
			before, after := b.room(&r)
			r.lines = b.words(x.Text, before, after, 0, p.Ink, 0)
			h := halt{key: "p:" + x.ID, text: x.Text, matter: m.ID, pin: x, link: x.URL}
			if x.Body != "" {
				h.text = x.Body
				h.open, h.word = flip("pin:"+x.ID), t("mWhole")
				if open("pin:" + x.ID) {
					h.word = t("mLess")
					r.lines = append(r.lines, body(x.Body)...)
				}
			}
			if x.URL != "" {
				h.open, h.word = func() { u.browse(x.URL) }, t("kLink")
			}
			r.halt = h
			b.row(r)
		}
	}
	if u.link != nil { // where to write a line by hand: in sight, so nobody has to know the key
		if len(pins) == 0 {
			b.air()
		}
		r := matterRow{sign: "+", signInk: p.Key, lines: []line{{text: cut(t("mNoteRow"), w-3), ink: p.Mut}}}
		r.halt = halt{key: noteRow, open: u.pinIt, word: t("kNote"), matter: m.ID}
		b.row(r)
	}

	if len(said) > 0 {
		b.head(t("mSaid"), 0, p.Mut)
		show, hidden := few(said, "said")
		for _, x := range show {
			r := matterRow{sign: "‹", signInk: p.Vio, lead: u.whoSaid(x), leadInk: p.Vio, right: u.ago(x.At), rightIn: p.Faint}
			if x.Mine || x.Kind == model.ItemSent {
				r.sign, r.signInk, r.leadInk = "›", p.Run, p.Run
			}
			if x.Kind == model.ItemSent {
				r.right = strings.TrimSuffix("✓ "+r.right, " ") // before the age: the ages stay in one line
			}
			most := 2
			if x.Body == "" || len(show) == 1 {
				most = 4
			}
			put(r, x, most)
		}
		fold("said", t("mOlder", "n", num(hidden)), hidden, len(said))
	}

	if len(chosen) > 0 {
		b.head(t("mDecided"), 0, p.Mut)
		hidden := 0
		for i, x := range chosen {
			if len(chosen) > fewSaid+1 && !open("decided") && i >= fewSaid && (x.item == nil || pinOf[x.item.ID] == nil) && !fresh(x.at) {
				hidden++
				continue
			}
			r := matterRow{sign: "✓", signInk: p.Done, right: u.ago(x.at), rightIn: p.Faint}
			if x.item != nil {
				put(r, x.item, 3)
				continue
			}
			r.fresh = fresh(x.at)
			before, after := b.room(&r)
			r.lines = b.words(x.text, before, after, 3, p.Ink, 0)
			r.halt = halt{key: x.key, text: x.text, matter: m.ID}
			b.row(r)
		}
		fold("decided", t("mMore", "n", num(hidden)), hidden, len(chosen))
	}

	if len(others) > 0 {
		b.head(t("mOthers"), 0, p.Mut)
		for _, x := range others {
			r := matterRow{sign: "◌", signInk: p.Run, lead: x.Who, leadInk: p.Ink, right: u.ago(x.At), rightIn: p.Faint}
			if x.Due != "" {
				r.right, r.rightIn = x.Due, p.Mut
			}
			put(r, x, 3)
		}
	}

	// Days first, then what was noted, then where things are.
	if len(dates)+len(notes)+len(links) > 0 {
		b.head(t("mKeep"), 0, p.Mut)
		for _, x := range dates {
			r := matterRow{sign: "▪", signInk: p.Vio, right: u.ago(x.At), rightIn: p.Faint}
			if x.Due != "" { // the day says when: the hour it was noted would be a second time in the row
				r.lead, r.leadInk, r.right = x.Due, p.Vio, ""
			}
			put(r, x, 3)
		}
		for _, x := range notes {
			put(matterRow{sign: "·", signInk: p.Mut, right: u.ago(x.At), rightIn: p.Faint}, x, 3)
		}
		for _, x := range links { // where it leads says more than when it was noted
			r := matterRow{sign: "↗", signInk: p.Run}
			if _, ok := words.SafeLink(x.URL); ok {
				host, _, _ := strings.Cut(shortURL(x.URL), "/")
				r.right, r.rightIn = cut(host, 28), p.Mut
			}
			put(r, x, 3)
		}
	}
	// What the person ticked off by hand is one row, and comes back from there.
	if n := len(ticks); n > 0 {
		b.air()
		r := matterRow{sign: "✓", signInk: p.Mut, lines: []line{{text: t("mTicked", "n", num(n)), ink: p.Mut}}}
		r.halt = halt{key: "f:ticked", open: flip("ticked"), word: t("kOpen"), matter: m.ID}
		if open("ticked") {
			r.halt.word = t("mLess")
		}
		b.row(r)
		if open("ticked") {
			for _, x := range ticks {
				r := matterRow{sign: "✓", signInk: p.Mut, right: u.ago(x.At), rightIn: p.Faint}
				before, after := b.room(&r)
				r.lines = b.words(x.Text, before, after, 2, p.Mut, 0)
				r.halt = halt{key: itemKey(m.ID, x.ID), text: x.Text, matter: m.ID, item: x, done: true}
				b.row(r)
			}
		}
	}
	if len(b.page.halts) == 0 && m.Now == "" && m.Next == "" {
		b.add(piece{1, func(g *grid, y int) { g.Text(1, y, cut(t("mEmpty"), w), p.Mut, look{}) }})
	}
	return b.page
}

// overview is the page of all matters, or of the quiet ones. Every matter says
// the same things in the same order, and a long sentence folds: the page
// scrolls when there are many, and the list beside it keeps all in sight.
func (u *ui) overview(calm bool, w int) matterPage {
	p, t := u.p, u.words.T
	b := &pageBuilder{u: u, w: w}
	b.page.mark, b.page.markInk, b.page.title = "≡", p.Key, t("allMatters")
	var list, rest []*model.Matter
	fresh := 0
	for _, m := range u.matters() {
		if u.tucked(m) != calm {
			rest = append(rest, m)
			continue
		}
		if list = append(list, m); m.New() {
			fresh++
		}
	}
	switch bad, _ := u.mattersBad(); {
	case calm:
		b.page.title, b.page.sub = t("calmName"), t("calmWhy")
	case bad != "": // what is on the page is from before
		b.old(true)
	case fresh > 0:
		b.page.sub = t("mNew", "n", num(fresh))
	default:
		b.page.sub = t("mNoNews")
	}
	if !calm {
		b.page.right = t("mLegend")
	}

	// What there is to say of one matter.
	type facts struct {
		m      *model.Matter
		mine   []string // what waits for the person, the decisions first
		theirs []string
		said   string
		kept   []string // what the person pinned or wrote down by hand
	}
	all, wait := make([]facts, len(list)), u.waiting()
	if !calm {
		if b.chores(wait.chores, true, func(int64) bool { return false }); len(wait.chores) > 0 {
			b.add(gap(1))
		}
	}
	for i, m := range list {
		f := facts{m: m}
		for _, s := range of(wait.asks, m) {
			if s.ask != nil {
				f.mine = append(f.mine, s.ask.Question)
			} else {
				f.mine = append(f.mine, inShort(s.item.Text))
			}
		}
		for k := range m.Items {
			if x := &m.Items[k]; x.Kind == model.ItemOthers && !x.Done {
				f.theirs = append(f.theirs, strings.TrimSpace(x.Who+": "+inShort(x.Text)))
			}
		}
		if x := m.Last(); x != nil {
			f.said = u.whoSaid(x) + ": " + inShort(x.Text)
		}
		for _, x := range u.pinsOf(m.ID) {
			f.kept = append(f.kept, x.Text)
		}
		all[i] = f
	}

	// block is a matter in short, always in the same order: where it stands,
	// who spoke last, what waits for the person, what was kept by hand, what
	// waits for others and the next step. A part that is empty takes no row, and
	// each part is its first sentence: the page of the matter has all of it.
	block := func(f *facts) matterRow {
		m := f.m
		r := matterRow{sign: "○", signInk: p.Mut, right: u.ago(m.At), rightIn: p.Faint, fresh: m.New()}
		if len(f.mine) > 0 {
			r.sign, r.signInk = "◆", p.You
		}
		ink := p.Mut
		if m.New() {
			ink = p.Ink
		}
		// A line has its sign in a colour and its words in plain ink: a page
		// of coloured lines has nothing that stands out. The lines after the
		// first stand under the words.
		hang := func(sign string, text string, most int, mark, ink color) {
			for i, s := range fold(text, w-5, most) {
				if i == 0 {
					r.lines = append(r.lines, line{text: sign + " " + s, ink: ink, mark: mark})
					continue
				}
				r.lines = append(r.lines, line{text: "  " + s, ink: ink})
			}
		}
		// The name, with whom it is, and when it changed. A long name folds.
		if head := w - 3 - wd(r.right) - 2; wd(m.Title) > min(head, leadMost(w)) {
			r.lines = b.words(m.Title, 3, wd(r.right)+2, 2, p.Ink, bold)
		} else {
			r.lead, r.leadInk, r.lines = m.Title, p.Ink, []line{{}}
			if with := "· " + m.With; m.With != "" && wd(m.Title)+1+wd(with) <= head {
				r.lines[0] = line{text: with, ink: p.Mut}
			}
		}
		for _, s := range fold(inShort(m.Now), w-3, 3) {
			r.lines = append(r.lines, line{text: s, ink: ink})
		}
		if f.said != "" {
			hang("‹", f.said, 2, p.Vio, p.Mut)
		}
		show := len(f.mine)
		if show > 4 {
			show = 3 // the last line counts the rest
		}
		for _, s := range f.mine[:show] {
			hang("◆", s, 2, p.You, p.Ink)
		}
		if n := len(f.mine) - show; n > 0 {
			r.lines = append(r.lines, line{text: "  " + t("moreRows", "n", num(n)), ink: p.Mut})
		}
		for i, s := range f.kept {
			if i == 2 {
				r.lines = append(r.lines, line{text: "  +" + num(len(f.kept)-i), ink: p.Key})
				break
			}
			hang("★", s, 2, p.Key, p.Ink)
		}
		if len(f.theirs) > 0 {
			hang("◌", strings.Join(f.theirs, " · "), 2, p.Run, p.Mut)
		}
		if m.Next != "" {
			hang("→", inShort(m.Next), 2, p.Key, p.Mut)
		}
		return r
	}

	// What waits outside the matters stands on this page too: the decisions
	// that belong to none, and the answers that were not read. They come
	// before the matters where nothing waits.
	var loose, unread []*model.Ask
	if !calm {
		for _, a := range u.open() {
			switch {
			case a.Unread:
				unread = append(unread, a)
			case u.matterOf(a) == nil && !a.Chore:
				loose = append(loose, a)
			}
		}
	}
	outside := func() {
		if len(loose) > 0 {
			b.head(t("mOutside"), len(loose), p.You)
		}
		for _, a := range loose {
			r := matterRow{sign: "◇", signInk: p.You, right: u.age(a), rightIn: p.Faint, fresh: a.News() || u.fresh[a.ID]}
			r.lines = b.words(a.Question, 3, wd(r.right)+2, 2, p.Ink, 0)
			r.halt = halt{key: askKey(a.ID), open: func() { u.hop(a.ID) }, word: t("mCard"), text: a.Question}
			b.row(r)
		}
		if len(unread) > 0 {
			b.head(t("listNews"), len(unread), p.Done)
		}
		for _, a := range unread {
			r := matterRow{sign: "●", signInk: p.Done, right: u.age(a), rightIn: p.Faint}
			r.lines = b.words(a.Question, 3, wd(r.right)+2, 2, p.Ink, 0)
			r.halt = halt{key: askKey(a.ID), open: func() { u.hop(a.ID) }, word: t("kOpen"), text: a.Question}
			b.row(r)
		}
		if len(loose)+len(unread) > 0 {
			b.add(gap(1))
		}
		loose, unread = nil, nil
	}
	for i := range all {
		f := &all[i]
		if len(f.mine) == 0 && !f.m.New() {
			outside()
		}
		r := block(f)
		r.halt = halt{key: matterRowKey(f.m.ID), open: func() { u.openMatter(f.m.ID); u.upRow, u.sel = f.m.ID, 0 }, word: t("kOpen"), text: f.m.Now, matter: f.m.ID}
		b.row(r)
		b.add(gap(1))
	}
	outside()
	if len(rest) > 0 && !calm { // the quiet ones are one line, as in the list
		var names []string
		for _, m := range rest {
			names = append(names, m.Title)
		}
		word := t("calmMatters", "n", num(len(rest)))
		r := matterRow{sign: "○", signInk: p.Mut, lead: word, leadInk: p.Mut}
		r.lines = []line{{text: cut(strings.Join(names, ", "), max(0, w-5-wd(word))), ink: p.Faint}}
		r.halt = halt{key: matterRowKey(homeRest), open: func() { u.openMatter(homeRest); u.upRow = homeRest }, word: t("kOpen"), matter: homeRest}
		b.row(r)
	}
	if len(list) == 0 {
		b.add(piece{1, func(g *grid, y int) { g.Text(1, y, cut(t("mNothing"), w), p.Mut, look{}) }})
	}
	return b.page
}

// mattersBad says in the words of the person why the matters cannot be read
// now, and since when what is shown is old. Both are "" when all is well.
func (u *ui) mattersBad() (why, since string) {
	if u.snap == nil {
		return "", ""
	}
	for _, src := range u.snap.Sources {
		if src.Name != "matters" || src.State != "down" {
			continue
		}
		t := u.words.T
		switch {
		case src.Note == model.NoMatters:
			why = t("mNoFile")
			if f := u.opt.Config.Matters.File; f != "" { // where it is looked for
				if home, _ := os.UserHomeDir(); home != "" && strings.HasPrefix(f, home+"/") {
					f = "~" + f[len(home):]
				}
				why = t("mattersFile", "f", f)
			}
		case src.Note == model.NoMattersCommand:
			why = t("mNoCommand")
		case strings.HasPrefix(src.Note, "cannot use"): // some of it could not be used: the rest is as new as it gets
			return "", ""
		default:
			why = t("mattersBad")
		}
		if src.At > 0 {
			since = u.clock(src.At)
		}
	}
	return why, since
}

// pinsOf are the pins of a matter, the newest first.
func (u *ui) pinsOf(id string) (out []*model.Pin) {
	if u.snap == nil {
		return nil
	}
	for i := range u.snap.Pins {
		if x := &u.snap.Pins[i]; x.Matter == id {
			out = append(out, x)
		}
	}
	slices.SortStableFunc(out, func(a, b *model.Pin) int { return cmp.Compare(b.At, a.At) })
	return out
}

// pageOf is a page as it was built last, and what it was built for.
type pageOf struct {
	matter string
	w, h   int
	page   matterPage
}

// stale says that the page in the middle has to be built again: something it
// shows has changed.
func (u *ui) stale() { u.built = nil }

// middle is the page of what is open now, as wide and as high as it was drawn
// last. It is built once for all that ask between two changes.
func (u *ui) middle() matterPage {
	w := max(u.midW, 20)
	if b := u.built; b == nil || b.matter != u.matter || b.w != w || b.h != u.midH {
		b = &pageOf{matter: u.matter, w: w, h: u.midH}
		switch m := u.matterBy(u.matter); {
		case u.matter == homeFirst:
			b.page = u.firstPage(w)
		case u.matter == homePast:
			b.page = u.pastPage(w)
		case u.asksPage() && m == nil:
			b.page = u.allPage(w)
		case u.matter == homeAll:
			b.page = u.overview(false, w)
		case u.matter == homeRest:
			b.page = u.overview(true, w)
		case m != nil:
			b.page = u.brief(m, w)
		}
		u.built = b
	}
	pg := u.built.page
	if u.wantRow != "" { // a row that was brought back is chosen as soon as it is there
		if i := slices.IndexFunc(pg.halts, func(h halt) bool { return h.key == u.wantRow }); i >= 0 {
			u.sel, u.stay, u.rowKey, u.wantRow = i, false, u.wantRow, ""
		}
	}
	// The choice stays on its row when rows come and go around it.
	switch n := len(pg.halts); {
	case u.view != "matter" || u.sel < 0 || n == 0:
	case u.rowKey != "" && (u.sel >= n || pg.halts[u.sel].key != u.rowKey):
		if i := slices.IndexFunc(pg.halts, func(h halt) bool { return h.key == u.rowKey }); i >= 0 {
			u.sel, u.stay = i, false
		} else { // it is gone: the row that stands there now
			u.sel = min(u.sel, n-1)
			u.rowKey = pg.halts[u.sel].key
		}
	case u.rowKey == "":
		u.sel = min(u.sel, n-1)
		u.rowKey = pg.halts[u.sel].key
	}
	return pg
}

// rowTo chooses a row of the page, or none with -1.
func (u *ui) rowTo(i int) {
	u.sel, u.stay, u.rowKey, u.wantRow = i, false, "", ""
	if u.asksPage() { // another question opens
		u.stale()
	}
}

// chosenHalt is the row the keys are on, or nil. A question is open also while
// the arrows walk the list of matters.
func (u *ui) chosenHalt() *halt {
	if u.view != "matter" {
		return nil
	}
	pg := u.middle()
	list, i := pg.halts, u.sel
	if pg.asking {
		i = u.litAt
	}
	if i < 0 || i >= len(list) {
		return nil
	}
	return &list[i]
}

func (u *ui) pressHalt(i int) {
	pg := u.middle()
	list := pg.halts
	if i < 0 || i >= len(list) {
		return
	}
	if pg.asking {
		if u.rowTo(i); i != u.litAt {
			u.moved = u.now() // the next press lands on a question that was not there before
			return
		}
		if list[i].open != nil {
			list[i].open()
		}
		return
	}
	u.rowTo(i)
	u.stay = true
	if list[i].open != nil {
		list[i].open()
	}
}

// atHome reports the page that says where all matters stand, or the quiet ones.
func (u *ui) atHome() bool {
	return u.view == "matter" && (u.matter == homeAll && u.restOn || u.matter == homeRest)
}

// turn goes one screen on or back on the page of all matters. A screen starts
// where a matter starts, so that none stands there without its name.
func (u *ui) turn(by int) {
	list, room, to := u.middle().halts, max(u.pageRoom, 4), -1
	if by > 0 {
		for i, h := range list { // the first one that is not whole in sight
			if h.top+h.rows > u.down+room && h.top-1 > u.down {
				to = i
				break
			}
		}
		if to < 0 { // the rest is one matter that is taller than the screen, or the end
			u.down, u.stay = u.down+room-1, true
			return
		}
	} else {
		for i, h := range list { // the first one a screen before
			if h.top-1 >= u.down-room {
				to = i
				break
			}
		}
		if to < 0 || list[to].top-1 >= u.down { // none starts there: the one before the first in sight
			to = -1
			for i, h := range list {
				if h.top-1 < u.down {
					to = i
				}
			}
		}
		if to < 0 {
			u.down, u.stay = 0, true
			return
		}
	}
	u.down, u.stay = max(list[to].top-1, 0), true
	if to == 0 {
		u.down = 0
	}
	if u.sel >= 0 { // the choice comes along
		u.sel, u.rowKey = to, list[to].key
	}
}

// matterKeys takes a key of the page of a matter. Letters are not here: they
// go to the box.
func (u *ui) matterKeys(name string) bool {
	pg := u.middle()
	n := len(pg.halts)
	in := u.sel >= 0
	if pg.asking && n > 0 {
		switch {
		case name == "enter": // it opens the details and never takes an answer
			if u.rowTo(u.litAt); pg.halts[u.litAt].open != nil {
				u.showWhy()
			}
			return true
		case !in && (name == "right" || name == "tab"):
			u.rowTo(u.litAt)
			return true
		}
	}
	step := func(by int) { u.rowTo(max(0, min(u.sel+by, n-1))) }
	switch {
	case name == "down" && in:
		step(1)
	case name == "up" && in: // the first row is an end: the way out to the list is ← and is said below
		step(-1)
	case name == "down":
		u.walk(1)
	case name == "up":
		u.walk(-1)
	case (name == "right" || name == "tab") && n > 0:
		switch h := u.chosenHalt(); {
		case in && name == "tab":
			u.rowTo((u.sel + 1) % n)
		case !in:
			u.rowTo(0)
		case h != nil && h.open != nil && !one(u.matter): // → goes on into the chosen one
			h.open()
		}
	case name == "back-tab" && n > 0:
		u.rowTo((max(u.sel, 0) + n - 1) % n)
	case name == "left" && in && u.listed:
		u.rowTo(-1)
	case name == "enter" && in:
		if h := u.chosenHalt(); h != nil && h.open != nil {
			h.open()
		}
	case name == "enter" && n > 0:
		u.rowTo(0)
	case name == "right" || name == "left" || name == "tab" || name == "back-tab" || name == "enter":
	default:
		return false
	}
	return true
}

// matterHints are the keys of the page of a matter.
func (u *ui) matterHints(lead, help hint) []hint {
	t := u.words.T
	var list []hint
	switch {
	case u.typing == "pin":
		return []hint{{"⏎", t("kPin"), "", nil}, {"Esc", t("goBack"), "", nil}}
	case u.proposal() != nil:
		list = []hint{{"y", t("yes"), "yes", func() { u.confirm(true) }}, {"n", t("no"), "no", func() { u.confirm(false) }}}
	case u.opt.Agent != nil:
		list = []hint{{"a-z", t("kAsk"), "", nil}}
	}
	if u.asksPage() && u.proposal() == nil {
		return u.questionHints(lead, help)
	}
	h := u.chosenHalt()
	if u.alone() { // few words: the page says the rest
		list = list[:len(list)*btoi(u.proposal() != nil)]
		if h != nil {
			list = append(list, hint{"↑ ↓", t("kRow"), "", nil})
			if h.open != nil {
				list = append(list, hint{"⏎", h.word, "halt:enter", func() { u.matterKeys("enter") }})
			}
			if h.tick && u.matter == homePast {
				list = append(list, hint{t("kSpace"), t("pastClose"), "halt:tick", func() { u.closeRow() }})
			} else if h.tick {
				list = append(list, hint{"/x", t("kTick"), "halt:tick", u.tickIt})
			}
		}
		if u.matter == homePast {
			list = append(list, hint{"Esc", t("goBack"), "halt:up", u.back})
		}
		return append(list, lead, help)
	}
	if h == nil {
		list = append(list, hint{"↑ ↓", t("kList"), "", nil})
		if len(u.middle().halts) > 0 {
			list = append(list, hint{"→", t("kInside"), "inside", func() { u.matterKeys("right") }})
		}
		if u.matterBy(u.matter) != nil && u.link != nil {
			list = append(list, hint{"/p", t("kNote"), "note", u.pinIt})
		}
		return append(list, lead, help)
	}
	list = append(list, hint{"↑ ↓", t("kRow"), "", nil})
	if h.open != nil {
		list = append(list, hint{"⏎", h.word, "halt:enter", func() { u.matterKeys("enter") }})
	}
	if h.tick {
		list = append(list, hint{"/x", t("kTick"), "halt:tick", u.tickIt})
	}
	if one(u.matter) && h.key != noteRow {
		word := t("kPin")
		if h.pin != nil {
			word = t("kUnpin")
		}
		list = append(list, hint{"/p", word, "halt:pin", u.pinIt})
	}
	if h.text != "" {
		list = append(list, hint{"/y", t("kCopy"), "halt:copy", u.copyHalt})
	}
	if u.restOn {
		return append(list, hint{".", t("mLess"), "rest", u.showRest}, lead, help)
	}
	if u.listed {
		list = append(list, hint{"←", t("kList"), "halt:out", func() { u.rowTo(-1) }})
	} else if u.matter != homeAll { // without a list the page of all matters is the way around
		word := "everyAsk"
		if u.upRow != "" {
			word = "allMatters"
		}
		list = append(list, hint{"Esc", t(word), "halt:up", u.back})
	}
	return append(list, lead, help)
}

// tickOf is a line the person said is over, so that it can come back.
type tickOf struct {
	matter, item, text string
	row                string // the key of its row
	at                 time.Time
}

// lastTick is the line that Backspace brings back: ticked off on the matter
// in sight, a moment ago. Later it comes back from the rows that are done.
func (u *ui) lastTick() *tickOf {
	n := len(u.ticked)
	if n == 0 || u.ticked[n-1].matter != u.matter && one(u.matter) || u.now().Sub(u.ticked[n-1].at) > toastFor+undoFor {
		return nil
	}
	return &u.ticked[n-1]
}

// tickIt says that the chosen line is over: something to do that was done by
// hand, a draft that was sent, an answer that came. Nothing is sent anywhere.
func (u *ui) tickIt() {
	h, t := u.chosenHalt(), u.words.T
	if h != nil && h.date != nil {
		u.chooseDue(h.date, 0)
		return
	}
	if h != nil && h.done && h.item != nil && u.link != nil { // it was not over: back to where it was
		id, item, text, row := h.matter, h.item.ID, h.item.Text, h.key
		u.tells("tick", map[string]any{"id": id, "key": item, "event": "drop"}, t("tickNot"), func() {
			if u.view == "matter" && u.matter == id {
				u.wantRow = row
			}
			u.say(t("unticked", "t", cut(text, 40)), noteFor)
		})
		return
	}
	if h == nil || !h.tick || h.item == nil || u.link == nil {
		return
	}
	x := tickOf{h.matter, h.item.ID, h.item.Text, h.key, u.now()}
	u.tells("tick", map[string]any{"id": x.matter, "key": x.item}, t("tickNot"), func() {
		u.ticked = append(u.ticked, x)
		u.say(t("ticked", "t", cut(x.text, 40)), toastFor)
	})
}

// untick brings back the line that was ticked off last.
func (u *ui) untick() {
	n := len(u.ticked)
	if n == 0 || u.link == nil {
		return
	}
	x := u.ticked[n-1]
	u.tells("tick", map[string]any{"id": x.matter, "key": x.item, "event": "drop"}, u.words.T("tickNot"), func() {
		u.ticked = slices.DeleteFunc(u.ticked, func(y tickOf) bool { return y.item == x.item && y.matter == x.matter })
		if u.view == "matter" && (u.matter == x.matter || !one(u.matter)) {
			u.wantRow = x.row
			u.stale()
		}
		u.say(u.words.T("unticked", "t", cut(x.text, 40)), noteFor)
	})
}

// seeAll says that everything was seen: no matter is new any more.
func (u *ui) seeAll() {
	if u.snap == nil || u.newMatters() == 0 {
		return
	}
	for _, m := range u.matters() {
		m.Seen = max(m.Seen, m.At) // until the next snapshot says the same
	}
	u.stale()
	if u.link != nil {
		go u.link.post(u.ctx, "looked", map[string]any{"id": "*"}, nil)
	}
	u.say(u.words.T("sawAll"), noteFor)
}

// pinIt keeps the chosen row in sight, or takes it away again. Without a row
// it opens the box for words of the person.
func (u *ui) pinIt() {
	h, t := u.chosenHalt(), u.words.T
	m := u.matterBy(u.matter)
	if h != nil && u.asksPage() { // on the page of all of them the question knows its matter
		m = u.matterBy(h.matter)
	}
	if u.view != "matter" || m == nil || u.link == nil {
		return
	}
	pinned := func() { u.say(t("pinned"), noteFor) }
	switch {
	case h != nil && h.pin != nil:
		id, own, words := m.ID, strings.HasPrefix(h.key, "p:") && h.pin.Item == "", h.pin.Text
		u.tells("pin", map[string]any{"event": "drop", "key": h.pin.ID}, t("pinNot"), func() {
			if own && u.drafts[pinDraft+id] == "" { // words of the person are not lost: they wait where they were written
				u.drafts[pinDraft+id] = words
				u.say(t("unpinnedKept"), toastFor)
				return
			}
			u.say(t("unpinned"), noteFor)
		})
	case h != nil && h.item != nil:
		u.tells("pin", map[string]any{"id": m.ID, "key": h.item.ID}, t("pinNot"), pinned)
	case h != nil && h.text != "":
		for _, x := range u.pinsOf(m.ID) { // the same words twice are one pin: the key takes it away again
			if x.Item == "" && x.Text == h.text {
				u.tells("pin", map[string]any{"event": "drop", "key": x.ID}, t("pinNot"), func() { u.say(t("unpinned"), noteFor) })
				return
			}
		}
		u.tells("pin", map[string]any{"id": m.ID, "text": h.text}, t("pinNot"), pinned)
	default:
		if u.typing != "" {
			u.stopTyping()
		}
		u.typing, u.target, u.field = "pin", m.ID, newField(u.drafts[pinDraft+m.ID])
	}
}

// pinDraft goes before the name of a matter where the words are kept that
// the person began to write for it.
const pinDraft = "★"

// noteRow is the row of a matter that opens the box for a line by hand.
const noteRow = "note"

// savePin keeps words of the person on the matter.
func (u *ui) savePin(text string) {
	id := u.target
	u.stopTyping() // the words wait as a draft until they are kept
	if text = strings.TrimSpace(text); text == "" || u.link == nil {
		delete(u.drafts, pinDraft+id)
		return
	}
	u.tells("pin", map[string]any{"id": id, "text": text}, u.words.T("pinNot"), func() {
		delete(u.drafts, pinDraft+id)
		u.say(u.words.T("pinned"), noteFor)
	})
}

// copyHalt copies the words of the chosen row: a draft to send by hand, a link.
func (u *ui) copyHalt() {
	h := u.chosenHalt()
	if h == nil || h.text == "" {
		return
	}
	text := h.text
	go func() {
		done := clipboard(u.ctx, os.Stdout, text)
		u.later(func() {
			if done == copyFailed {
				u.warn(u.words.T("copyFail")+": "+cut(text, 60), toastFor)
				return
			}
			u.say(u.words.T("copied")+": "+cut(strings.Join(strings.Fields(text), " "), 48), noteFor)
		})
	}()
}

// matterColumn draws the middle for a matter: its name, where it stands, and
// at the foot the box to ask about it.
func (u *ui) matterColumn(g *grid, x, y, w, h int) {
	p, asking := u.p, u.asksPage()
	if !asking {
		if n := u.drawReceipt(g, x-1, y, w+2); n > 0 { // an answer given from here can be taken back here
			y, h = y+n, h-n
		}
	}
	top, room := y+3, h-3
	if h < 12 {
		top, room = y+2, h-2
	}
	if asking { // under the name, so that the questions keep their rows when its time is over
		n := u.drawGiven(g, x, top, w)
		if n == 0 {
			n = u.drawReceipt(g, x-1, top, w+2)
		}
		top, room = top+n, room-n
	}
	foot := 0
	if (asking || u.restOn) && room >= 8 { // the line that opens the rest, or folds it
		foot = 2
		room -= foot
	}
	// The box at the foot, and over it questions that work here: those only
	// where the page leaves the rows for them.
	box, chips := 0, 0
	if u.opt.Agent != nil || u.typing == "pin" {
		box = max(0, min(u.askRows(w, room), room-3))
		if len(u.asks[u.askKey()]) == 0 && u.running == nil && u.typing == "" && u.drafts["§"+u.askKey()] == "" && room > 16 {
			chips = len(u.askChips(u.section())) + 1
		}
		if key := u.askKey(); (asking || u.alone()) && len(u.asks[key]) == 0 && u.running == nil && u.typing == "" && u.drafts["§"+key] == "" { // a letter opens it
			box, chips = 0, 0
		}
	}
	u.midW, u.midH = w-2, max(room-box-btoi(box > 0), 0)
	pg := u.middle()
	if !u.listed && u.sel < 0 && len(pg.halts) > 0 { // without a list the keys walk the rows of the page
		u.rowTo(max(0, u.litAt*btoi(asking)))
		pg = u.middle()
	}
	if rowsOf(pg.rows)+chips > u.midH {
		chips = 0
	}
	if n := box + chips; box > 0 {
		from, to := u.middleOf(g.W)
		u.askPane(g, x, top+room+foot-n, w, n, from, to)
		room -= n + 1
	}
	if foot > 0 {
		u.drawFoot(g, x, top+room+1, w, &pg)
	}
	// The name, and what belongs to it. What is wrong goes before the words
	// that only explain the signs.
	at := x
	if !u.listed && u.matter != homeFirst { // the way up, for a finger too
		z := u.zone("up", u.back)
		ink := p.Mut
		if u.hot(z) {
			ink = p.Ink
		}
		at = g.Text(at, y, "‹ ", ink, look{Zn: z})
	}
	at = g.Text(at, y, pg.mark+" ", pg.markInk, look{})
	right, sub := pg.right, p.Mut
	if pg.alarm {
		sub = p.Bad
	}
	if wd(pg.title)+wd(right)+6 > w || pg.alarm && wd(pg.title)+wd(pg.sub)+wd(right)+10 > w {
		right = ""
	}
	at = g.Text(at, y, cut(pg.title, x+w-at-1-wd(right)), p.Ink, look{At: bold})
	if pg.sub != "" && at+3+wd(pg.sub)+wd(right)+2 <= x+w {
		g.Text(at, y, " · "+pg.sub, sub, look{})
	} else if pg.alarm && x+w-at-3 > 8 {
		g.Text(at, y, " · "+cut(pg.sub, x+w-at-3), sub, look{})
	} else if pg.sub != "" && right != "" && at+3+wd(pg.sub) <= x+w { // the words of the page before the legend
		right = ""
		g.Text(at, y, " · "+pg.sub, sub, look{})
	}
	g.Right(x+w, y, right, p.Faint, look{})
	for i := range w {
		g.Set(x+i, y+1, "─", p.Line, look{})
	}
	if room < 1 {
		return
	}
	all := rowsOf(pg.rows)
	if all > room && room > 6 {
		room-- // a row to say that it goes on
	}
	if u.sel >= len(pg.halts) {
		u.sel = len(pg.halts) - 1
	}
	on := u.sel
	if asking {
		on = min(u.litAt, len(pg.halts)-1)
	}
	if on >= 0 && !u.stay { // the chosen row is in sight, with a line of air where there is one
		h := pg.halts[on]
		if u.atHome() && h.top+h.rows-room > u.down {
			u.down = h.top - 1 // a matter that would be cut at the foot goes to the top, so that none stands there without its name
		}
		u.down = min(max(u.down, h.top+h.rows-room), max(h.top-1, 0)) // of a row that is too tall the head is in sight
		if on == 0 {
			u.down = 0
		}
	}
	most := all - room
	if u.atHome() { // the last screen starts where a matter starts, as every screen does
		for _, h := range pg.halts {
			if h.top-1 >= most {
				most = h.top - 1
				break
			}
		}
	}
	u.down, u.pageRoom = max(0, min(u.down, most)), room
	// A new row counts as seen when it was in sight: those below wait, and say so.
	left, below := pg.unseen, 0
	if one(u.matter) {
		for i := range pg.halts {
			h := &pg.halts[i]
			key := h.key
			if h.item != nil {
				key = itemKey(h.matter, h.item.ID)
			}
			switch {
			case !h.fresh || u.sighted[key] || strings.HasPrefix(key, "a:"): // the news of a card is read on the card
			case h.rows > 0 && h.top >= u.down && h.top < u.down+room:
				if u.sighted == nil {
					u.sighted = map[string]bool{}
				}
				u.sighted[key] = true
			default:
				left++
				below += btoi(h.rows > 0 && h.top >= u.down+room)
			}
		}
		if u.unshown > 0 && left == 0 { // the last of them came in sight: the time of a look starts
			u.unshown = 0
			u.reread()
		}
		u.unshown = left
	}
	if u.down+room < all && room > 6 {
		word, ink := u.words.T("moreBelow"), p.Mut
		if below > 0 {
			word, ink = u.words.T("mNewBelow", "n", num(below)), p.Done
		} else if u.matter == homeAll { // how many matters are not in sight yet
			n := 0
			for i := range pg.halts {
				h := &pg.halts[i]
				n += btoi(h.top >= u.down+room && strings.HasPrefix(h.key, "m:") && h.key != matterRowKey(homeRest))
			}
			if n > 0 {
				word = u.words.T("mMoreMatters", "n", num(n))
			}
		}
		g.Right(x+w, top+room, word, ink, look{Zn: u.zone("below", func() { u.wheel(max(room-3, 1)) })})
	}
	u.column(g, x, top, w-1, room, pg.rows)
}

// matterScreen is what the agent is told that the person looks at.
func (u *ui) matterScreen() (s agent.Screen, chosen *agent.Row) {
	s.Rows = []agent.Row{}
	state := func(m *model.Matter) string {
		if u.rank(m) == 0 {
			return agent.ForYou
		}
		return agent.Waiting
	}
	rowOf := func(m *model.Matter) agent.Row {
		r := agent.Row{Key: m.ID, Kind: "matter", Title: m.Title, Group: m.Group, Who: m.With, Now: m.Now, Waits: m.Next, State: state(m)}
		if m.At > 0 {
			r.Since = stamp(m.At)
		}
		return r
	}
	m := u.matterBy(u.matter)
	if m == nil {
		for _, m := range u.matters() {
			s.Rows = append(s.Rows, rowOf(m))
		}
		if a := u.asked(); a != nil {
			group := ""
			if m := u.matterOf(a); m != nil {
				group = m.Title
			}
			return s, askRow(a, group)
		}
		if h := u.chosenHalt(); h != nil {
			if id, ok := strings.CutPrefix(h.key, "a:"); ok && u.find(id) != nil { // a question of the first page
				return s, askRow(u.find(id), "")
			}
			if m := u.matterBy(h.matter); m != nil {
				r := rowOf(m)
				chosen = &r
			}
		}
		return s, chosen
	}
	s.Note = strings.TrimSpace(m.Title + ": " + m.Now)
	for i := range m.Items {
		x := &m.Items[i]
		if x.Done || x.Asks() { // a question stands with the decisions
			continue
		}
		r := agent.Row{Key: x.ID, Kind: x.Kind, Title: x.Text, Who: x.Who, Group: m.Title, Now: cell.Cut(x.Body, 1200), Link: x.URL, When: x.Due}
		if x.At > 0 {
			r.Since = stamp(x.At)
		}
		if x.Waits() {
			r.State = agent.ForYou
		}
		s.Rows = append(s.Rows, r)
	}
	for _, a := range u.asksOf(m) {
		s.Rows = append(s.Rows, agent.Row{Key: a.ID, Kind: "decision", Title: a.Question, Group: m.Title, State: agent.ForYou})
	}
	if a := u.asked(); a != nil { // the question that is open on its page
		return s, askRow(a, m.Title)
	}
	r := rowOf(m)
	return s, &r
}

// askRow is an open question for the agent, with all that it says.
func askRow(a *model.Ask, group string) *agent.Row {
	return &agent.Row{Key: a.ID, Kind: "decision", Title: a.Question, Group: group, State: agent.ForYou, Mate: a.Agent, Context: a.Context, Choices: choices(a)}
}

// matterStrip is the line above a card that says which matter it belongs to
// and what was said there last. A press on it opens the matter.
func (u *ui) matterStrip(g *grid, x, y, w int, a *model.Ask) bool {
	m := u.matterOf(a)
	if m == nil {
		return false
	}
	p := u.p
	z := u.zone("strip", func() { u.openMatter(m.ID) })
	ink, name := p.Mut, p.Ink
	if u.hot(z) {
		ink = p.Ink
	}
	g.Zone(x, y, w, 1, z)
	k := look{Zn: z}
	at := g.Text(x, y, "‹ ", p.Key, look{At: bold, Zn: z})
	if m.New() {
		at = g.Text(at, y, "● ", p.Done, k)
	}
	at = g.Text(at, y, cut(m.Title, w/2), name, look{At: bold, Zn: z})
	right := "Esc"
	if s := u.lastSaid(m); s != "" && x+w-at-wd(right)-5 >= 12 {
		g.Text(at, y, " · "+cut(s, x+w-at-wd(right)-5), ink, k)
	}
	g.Right(x+w, y, right, p.Faint, k)
	return true
}
