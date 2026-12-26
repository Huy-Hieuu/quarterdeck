package watch

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/deck"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/paint"
	"github.com/Huy-Hieuu/quarterdeck/internal/say"
)

// The page of a matter asks one thing at a time. One question is open with its
// answers, and a digit takes one. The others are a line each, with the answer
// that is recommended. All else the matter keeps is one line at the foot.

const (
	askMost  = 88 // cells of a question: a longer line is no easier to read
	lineMost = 43 // cells of a folded question, before its answer
	foldMost = 6  // folded questions around the open one
	foldFew  = 4  // the same on a phone, where each has two rows
	nameWide = 17 // cells for the names beside the details
	smallAsk = 60 // with fewer cells the words of an answer go under its name
)

// stop is one thing that waits for the person: a decision with its answers, or
// a line of a matter.
type stop struct {
	ask  *model.Ask
	item *model.Item
	m    *model.Matter // nil for a decision outside the matters
}

func (s stop) key() string {
	if s.ask != nil {
		return askKey(s.ask.ID)
	}
	return itemKey(s.m.ID, s.item.ID)
}

// source is the item of the matter it comes from, or nil.
func (s stop) source() *model.Item {
	if s.item != nil || s.m == nil || s.ask.Item == "" {
		return s.item
	}
	if i := slices.IndexFunc(s.m.Items, func(x model.Item) bool { return x.ID == s.ask.Item }); i >= 0 {
		return &s.m.Items[i]
	}
	return nil
}

// pile is all that waits for the person: the questions, and apart from them
// what asks nothing and has to be done by hand.
type pile struct {
	asks, chores []stop
	in           map[string]int // how many questions each matter has
}

// waiting finds all that waits. A question whose time ends soon comes first,
// then those with any deadline, then the rest, matter by matter.
func (u *ui) waiting() (w pile) {
	w.in = map[string]int{}
	list := u.matters()
	under := make(map[*model.Matter][]*model.Ask, len(list))
	for _, a := range u.open() {
		if !a.Unread {
			m := u.matterOf(a)
			under[m] = append(under[m], a)
		}
	}
	add := func(m *model.Matter) {
		for _, a := range under[m] {
			if a.Chore {
				w.chores = append(w.chores, stop{ask: a, m: m})
			} else {
				w.asks = append(w.asks, stop{ask: a, m: m})
			}
		}
	}
	for _, m := range list {
		n := len(w.asks)
		add(m)
		for i := range m.Items {
			switch x := &m.Items[i]; {
			case x.Chore():
				w.chores = append(w.chores, stop{item: x, m: m})
			case x.Waits() && !x.Asks(): // a message that is written and says no more
				w.asks = append(w.asks, stop{item: x, m: m})
			}
		}
		w.in[m.ID] = len(w.asks) - n
	}
	add(nil)
	soon := u.now().Unix() + 24*3600
	slices.SortStableFunc(w.asks, func(a, b stop) int {
		x, y := a.due(soon), b.due(soon)
		return cmp.Compare(x, y)
	})
	return w
}

// due orders deadlines: by the hour as long as it ends soon, then any, then none.
func (s stop) due(soon int64) int64 {
	switch {
	case s.ask != nil && s.ask.Due > 0 && s.ask.Due < soon:
		return s.ask.Due
	case s.ask != nil && (s.ask.Due > 0 || s.ask.By != ""), s.item != nil && s.item.Due != "":
		return soon
	}
	return soon + 1
}

// of keeps what belongs to one matter.
func of(list []stop, m *model.Matter) (out []stop) {
	for _, s := range list {
		if s.m == m {
			out = append(out, s)
		}
	}
	return out
}

// asksPage reports a page of questions, of one matter or of all, and not what
// else the matters keep.
func (u *ui) asksPage() bool {
	return u.view == "matter" && !u.restOn && (u.matter == homeAll || u.matterBy(u.matter) != nil)
}

// allPage is the page of the questions of all matters, as long as the rest is
// folded: the first thing in sight.
func (u *ui) allPage(w int) matterPage {
	p, t := u.p, u.words.T
	b := &pageBuilder{u: u, w: w}
	wait, news, calm := u.waiting(), u.newMatters(), 0
	b.page.mark, b.page.markInk, b.page.title = "◆", p.You, t("everyAsk")
	if len(wait.asks) == 0 {
		b.page.mark, b.page.markInk = "○", p.Mut
	}
	b.old(false)
	for _, m := range u.matters() {
		calm += btoi(u.tucked(m))
	}
	for _, x := range []struct {
		word string
		n    int
	}{{"restChores", len(wait.chores)}, {"mNew", news}, {"calmMatters", calm}} {
		if x.n > 0 {
			b.page.rest = append(b.page.rest, t(x.word, "n", num(x.n)))
		}
	}
	b.page.restAll = t("allMatters")
	return u.questions(b, nil, wait.asks, func(int64) bool { return false }, nil, nil)
}

// asked is the decision that a digit answers now, or nil.
func (u *ui) asked() *model.Ask {
	if u.view != "matter" {
		return u.current()
	}
	if !u.asksPage() {
		return nil
	}
	u.middle() // it says which one is open
	id, ok := strings.CutPrefix(u.lit, "a:")
	if !ok {
		return nil
	}
	list := u.open()
	if i := place(list, id); i >= 0 {
		return list[i]
	}
	return nil
}

// light finds the question that is open among those that wait, and returns its
// place, -1 for none. It stays the same one whatever comes and goes around it.
// When it is gone the one that stands there now opens, and a digit that was
// meant for the old one must not answer it.
func (u *ui) light(stops []stop) int {
	n := len(stops)
	if n == 0 {
		u.lit, u.litAt = "", 0
		u.sel, u.rowKey = -1, ""
		return -1
	}
	at := func(key string) int {
		return slices.IndexFunc(stops, func(s stop) bool { return s.key() == key })
	}
	k := -1
	if u.wantRow != "" { // a question that was taken back is open again
		if k = at(u.wantRow); k >= 0 {
			u.wantRow, u.stay = "", false
		}
	}
	switch {
	case k >= 0:
	case u.sel >= 0 && u.rowKey == "":
		k = min(u.sel, n-1)
	case u.sel >= 0:
		k = at(u.rowKey)
	default:
		k = at(u.lit)
	}
	if k < 0 {
		k = min(u.litAt, n-1)
	}
	if key := stops[k].key(); key != u.lit {
		if u.lit != "" && at(u.lit) < 0 {
			u.moved = u.now()
		}
		u.lit, u.whyOn = key, false
	}
	u.litAt = k
	if u.sel >= 0 {
		u.sel, u.rowKey = k, u.lit
	}
	if a := stops[k].ask; a != nil { // the commands that work on a card work on this one
		u.cur = a.ID
		delete(u.fresh, a.ID)
	}
	return k
}

// showRest opens all that the matter keeps, or goes back to its questions.
func (u *ui) showRest() {
	in := u.sel >= 0
	u.restOn = !u.restOn
	u.down, u.whyOn = 0, false
	u.rowTo(-1)
	u.stale()
	switch { // the arrows stay on the page when they were on it
	case !in:
	case u.restOn:
		u.sel = 0
	default:
		u.sel = u.litAt
	}
}

// showWhy opens the details of the question, or folds them.
func (u *ui) showWhy() {
	u.whyOn, u.stay = !u.whyOn, false
	u.stale()
}

// questions is the page of a matter as long as the rest of it is folded, or
// without a matter the page of them all.
func (u *ui) questions(b *pageBuilder, m *model.Matter, stops []stop, fresh func(int64) bool, byText map[string]*model.Pin, pinOf map[string]*model.Pin) matterPage {
	p, t := u.p, u.words.T
	w, k := min(b.w, askMost), u.light(stops)
	b.page.asking = true
	if k < 0 {
		b.add(piece{1, func(g *grid, y int) {
			g.Text(1, y, "✓", p.Done, look{At: bold})
			g.Text(3, y, cut(t("qNone"), w-2), p.Ink, look{At: bold})
		}})
		s := ""
		if m != nil {
			if s = m.Now; m.Next != "" {
				s = t("qNext", "t", m.Next)
			}
		}
		if s != "" {
			b.add(gap(1))
			for _, r := range cell.Wrap(s, w-2) {
				b.add(piece{1, func(g *grid, y int) { g.Text(3, y, r, p.Mut, look{}) }})
			}
		}
		return b.page
	}

	most := foldMost
	if w < smallAsk {
		most = foldFew
	}
	from := max(0, k-2)
	if from == 1 || k-from > most {
		from = max(0, k-most)
	}
	if u.whyOn {
		from = k
	}
	open, more := u.openQuestion(stops[k], k, w, m == nil)
	others, used, shown := make(map[int]piece), open.rows, k-from
	for i := from; i < k; i++ {
		others[i] = u.foldedQuestion(stops[i], i, w, fresh)
		used += others[i].rows
	}
	to := k + 1
	for ; to < len(stops) && shown < most && !u.whyOn; to++ {
		x := u.foldedQuestion(stops[to], to, w, fresh)
		if used+x.rows+3 > max(b.u.midH, open.rows+8) { // the rest is counted
			break
		}
		others[to] = x
		used, shown = used+x.rows, shown+1
	}
	count := func(name string, n, to int) {
		b.add(piece{1, func(g *grid, y int) {
			z := u.zone("halts:"+name, func() { u.pressHalt(to) })
			ink := p.Mut
			if u.hot(z) {
				ink = p.Ink
			}
			g.Zone(1, y, w, 1, z)
			g.Text(3, y, t(name, "n", num(n)), ink, look{Zn: z})
		}})
	}
	if from > 0 {
		count("qAbove", from, from-1)
		if from == k {
			b.add(gap(1))
		}
	}
	for i, s := range stops {
		h := u.haltOf(s, byText, pinOf)
		h.top = b.at
		if x := h.item; x != nil {
			h.fresh = fresh(x.At)
		}
		q, ok := others[i]
		if i == k {
			if q, ok = open, true; !more {
				h.open = nil
			}
			if k > from {
				b.add(gap(1))
				h.top = b.at
			}
		}
		if ok {
			h.rows = q.rows
			b.add(q)
		}
		b.page.halts = append(b.page.halts, h)
		if i == k && k+1 < len(stops) {
			b.add(gap(1))
		}
	}
	if to < len(stops) {
		count("qBelow", len(stops)-to, to)
	}
	return b.page
}

// haltOf is what the keys can do with a question.
func (u *ui) haltOf(s stop, byText, pinOf map[string]*model.Pin) halt {
	t, x := u.words.T, s.source()
	h := halt{key: s.key(), item: x, open: u.showWhy, word: t("qWhy")}
	if s.m != nil {
		h.matter = s.m.ID
	}
	if x != nil {
		h.pin, h.link = pinOf[x.ID], x.URL
	}
	switch a := s.ask; {
	case a == nil:
		h.text, h.tick, h.word = cmp.Or(x.Body, x.Text), true, t("mWhole")
	case x == nil:
		h.text, h.pin = a.Question, byText[a.Question]
	default: // a line in plain words may be over without an answer
		h.text, h.tick = cmp.Or(a.Body, x.Text), deck.Raw(a)
	}
	if u.whyOn {
		h.word = t("mLess")
	}
	return h
}

// askDue is the deadline of a decision in words, "" when it has none.
func (u *ui) askDue(a *model.Ask) string {
	switch {
	case a.By != "":
		return cell.Clean(a.By)
	case a.Due == 0:
		return ""
	case say.HM(a.Due) == "23:59":
		return u.dueWord(a)
	}
	return u.words.When(a.Due, u.now().Unix(), false)
}

// foldedQuestion is a question that is not open: its words, and the answer
// that is recommended.
func (u *ui) foldedQuestion(s stop, i, w int, fresh func(int64) bool) piece {
	p, t := u.p, u.words.T
	sign, ask, answer, due, news, final := "◇", "", "", "", false, false
	room, small := w-2, w < smallAsk
	if a := s.ask; a != nil {
		ask, due, news = a.Question, u.askDue(a), a.News() || u.fresh[a.ID]
		if len(a.Options) > 0 {
			if k := recommended(a); k >= 0 {
				answer, final = a.Options[k].Label, a.Final()
			} else {
				answer = t("qNoRec")
			}
			if !small {
				room = lineMost
			}
		}
	} else {
		x := s.item
		ask, due, news = x.Text, x.Due, fresh(x.At)
		if x.Kind == model.ItemDraft {
			ask = t("mDraft") + ": " + ask
		}
	}
	if due != "" {
		sign = "◆"
		due = cut(due, rightMost(w))
		if room+wd(due)+2 > w && !small {
			room = w - wd(due) - 4
		}
	}
	lines := fold(cell.Clean(ask), room, 2)
	n := len(lines) + btoi(small && answer+due != "")
	return piece{n, func(g *grid, y int) {
		z := u.zone("halt:"+num(i), func() { u.pressHalt(i) })
		bg := p.Bg
		if u.hot(z) {
			bg = p.Raise
		}
		k := look{Zn: z}
		g.Fill(0, y, w+2, n, bg, z)
		if news {
			for j := range n {
				g.Set(0, y+j, "▎", p.Done, k)
			}
		}
		g.Text(1, y, sign, p.You, k)
		for j, r := range lines {
			g.Text(3, y+j, r, p.Ink, k)
		}
		at, row := 3+lineMost+1, y
		if small {
			at, row = 3, y+n-1
		}
		g.Right(w+1, row, due, p.You, k)
		if answer != "" {
			at = g.Text(at, row, cut("→ "+answer, w-1-at-wd(due)-2*btoi(final)), p.Mut, k)
			if final {
				g.Text(at+1, row, "!", p.Bad, look{Zn: z, At: bold})
			}
		}
	}}
}

// recommended is the place of the choice the writer recommends, or -1.
func recommended(a *model.Ask) int {
	return slices.IndexFunc(a.Options, func(o model.Option) bool { return o.Rec })
}

// openLines are the rows of the open question, from top to bottom.
type openLines struct {
	u    *ui
	w    int
	rows []func(g *grid, x, y int, k look)
	more bool // there are details to open
}

func (l *openLines) gap() { l.rows = append(l.rows, nil) }

// put writes a text in at most so many rows, 0 for all, in cells from the left
// edge, with a mark before the first row, or before each.
func (l *openLines) put(mark, s string, in, most int, markInk, ink color, at paint.Attr, each bool) {
	for i, r := range fold(s, max(8, l.w-in), most) {
		l.rows = append(l.rows, func(g *grid, x, y int, k look) {
			if i == 0 || each {
				g.Text(x, y, mark, markInk, k)
			}
			k.At = at
			g.Text(x+in, y, r, ink, k)
		})
	}
}

// said is a paragraph with a sign before it.
func (l *openLines) said(sign, s string, most int, signInk, ink color) {
	l.put(sign, cell.Clean(s), 2, most, signInk, ink, 0, false)
}

// quote are words as they were written, with a line down their side, in at most
// so many rows for each paragraph, 0 for all.
func (l *openLines) quote(s string, most int, line color) {
	for i, para := range strings.Split(strings.TrimSpace(s), "\n") {
		if para = cell.Clean(para); para == "" && i > 0 {
			l.rows = append(l.rows, func(g *grid, x, y int, k look) { g.Text(x, y, "│", line, k) })
			continue
		}
		l.put("│", para, 2, most, line, l.u.p.Ink, 0, true)
	}
}

// head stands over the question: on the page of all matters which one asks,
// and everywhere until when.
func (l *openLines) head(s stop, all bool, name, due string) {
	p := l.u.p
	if all {
		where := ""
		switch {
		case s.m != nil:
			where = s.m.Title
		case s.ask != nil:
			where, _ = l.u.project(s.ask)
		}
		name = strings.Trim(where+" · "+name, " ·")
	}
	name, due = cell.Clean(name), cell.Clean(due)
	switch {
	case name == "":
		if due != "" {
			l.put("", due, 0, 2, 0, p.You, bold, false)
		}
	case due != "" && wd(name)+wd(due)+2 > l.w:
		l.put("", due, 0, 2, 0, p.You, bold, false)
		l.put("", name, 0, 1, 0, p.Mut, 0, false)
	default:
		l.rows = append(l.rows, func(g *grid, x, y int, k look) {
			g.Text(x, y, cut(name, l.w), p.Mut, k)
			g.Right(x+l.w, y, due, p.You, look{Zn: k.Zn, At: bold})
		})
	}
}

// part is a detail with its name beside it, over it where there is no room.
func (l *openLines) part(name, s string, ink color) {
	if s = cell.Clean(s); s == "" {
		return
	}
	p := l.u.p
	if l.w < smallAsk {
		if name != "" {
			l.put("", name, 0, 1, 0, p.Mut, bold, false)
		}
		l.put("", s, 0, 0, 0, ink, 0, false)
		return
	}
	l.put(cut(name, nameWide-2), s, nameWide, 0, p.Mut, ink, 0, false)
}

// press makes the last row one that can be pressed by itself.
func (l *openLines) press(name string, do func()) {
	n := len(l.rows) - 1
	draw := l.rows[n]
	l.rows[n] = func(g *grid, x, y int, k look) {
		k.Zn = l.u.zone(name, do)
		g.Zone(x, y, l.w, 1, k.Zn)
		if l.u.hot(k.Zn) {
			g.Fill(x, y, l.w, 1, l.u.p.Raise, k.Zn)
		}
		draw(g, x, y, k)
	}
}

// openQuestion is the open one, on a ground of its own. more says that it has
// details.
func (u *ui) openQuestion(s stop, i, w int, all bool) (open piece, more bool) {
	p, x := u.p, 3
	l := &openLines{u: u, w: w - 4}
	if w < smallAsk {
		l.w, x = w-2, 2
	}
	if a := s.ask; a != nil {
		l.more = true
		if x := a.Answer; x != nil && x.State == "failed" {
			l.said("✕", u.words.T("failed")+": "+x.Text, 3, p.Bad, p.Bad)
		}
		l.head(s, all, "", u.askDue(a))
		l.ask(a)
	} else {
		l.head(s, all, u.words.T("mDraft"), s.item.Due)
		l.item(s.item)
	}
	n := len(l.rows)
	return piece{n, func(g *grid, y int) {
		z := u.zone("halt:"+num(i), func() { u.pressHalt(i) })
		g.Fill(0, y, w+2, n, p.Panel, z)
		k := look{Zn: z}
		for j, draw := range l.rows {
			g.Set(0, y+j, "▎", p.You, k)
			if draw != nil {
				draw(g, x, y+j, k)
			}
		}
	}}, l.more
}

// ask is a decision: the question, its answers and what comes of them, why one
// is recommended, and whether it can be undone. The rest are details.
func (l *openLines) ask(a *model.Ask) {
	u, p, t := l.u, l.u.p, l.u.words.T
	l.put("", cell.Clean(a.Question), 0, 0, 0, p.Ink, bold, false)
	switch {
	case deck.Raw(a) && a.What != "":
		l.gap()
		l.quote(a.What, 2, p.Line2) // all of it is one of the details
	case a.Form != nil && a.Form.Kind == model.AskSend: // what goes out is read before it goes
		l.gap()
		if a.Form.To != "" {
			l.put("", t("qTo", "t", cell.Clean(a.Form.To)), 0, 2, 0, p.Mut, 0, false)
		}
		l.quote(a.Body, 0, p.Vio)
	}
	clipped := make([]bool, len(a.Options))
	if len(a.Options) > 0 {
		l.gap()
		l.choices(a, clipped)
	}
	rec, because := recommended(a), a.Because
	if because == "" && rec >= 0 {
		because = a.Options[rec].Why
	}
	l.gap()
	if because != "" {
		l.said("★", because, 2*btoi(!u.whyOn), p.Done, p.Ink)
	}
	l.undo(a, rec)
	if n := len(a.Thread); n > 0 {
		ink := p.Mut
		if a.News() {
			ink = p.Done
		}
		l.said("›", t("qTalk", "n", num(n), "a", a.Agent)+" · /v", 1, ink, ink)
		l.press("ask:card", func() { u.hop(a.ID) })
	}
	if l.rows[len(l.rows)-1] == nil {
		l.rows = l.rows[:len(l.rows)-1]
	}
	if u.whyOn {
		l.gap()
		l.why(a, clipped)
	}
}

// undo says whether the answer can be taken back later, in the words of the
// writer. When they are missing that is said: nothing is taken for safe.
func (l *openLines) undo(a *model.Ask, rec int) {
	p, t := l.u.p, l.u.words.T
	if l.u.dueOf(a) != nil { // a date asks nothing that has to be undone
		return
	}
	if f := a.Form; f != nil && f.Undo != "" {
		sign, word, ink := "↶", t("qCan"), p.Mut
		if a.Final() {
			sign, word, ink = "!", t("qCannot"), p.Bad
		}
		if f.Risk != "" {
			word += ": " + f.Risk
		}
		l.said(sign, word, 0, ink, ink)
		return
	}
	if a.Item != "" {
		l.said("?", t("qUnsaid"), 0, p.You, p.You)
		return
	}
	var words []string
	for i := range a.Options {
		if s := cell.Clean(a.Options[i].Undo); s != "" && !slices.Contains(words, s) {
			words = append(words, s)
		}
	}
	switch {
	case len(words) == 0 && len(a.Options) == 0:
	case len(words) == 0:
		l.said("?", t("qUnsaid"), 0, p.You, p.You)
	case len(words) == 1:
		l.said("↶", words[0], 2, p.Mut, p.Mut)
	case rec >= 0 && a.Options[rec].Undo != "":
		l.said("↶", a.Options[rec].Label+": "+a.Options[rec].Undo, 2, p.Mut, p.Mut)
	default: // they differ and none is recommended: each says its own
		for i := range a.Options {
			if s := a.Options[i].Undo; s != "" {
				l.said("↶", num(i+1)+": "+s, 1, p.Mut, p.Mut)
			}
		}
	}
}

// choices are the answers, one under the other: the digit, the name, what
// follows, and a word at the one that is recommended. It notes in clipped which
// of them say more than fits.
func (l *openLines) choices(a *model.Ask, clipped []bool) {
	u, p := l.u, l.u.p
	word := u.inSmall(u.words.T("recommended"))
	name := 12
	for i := range a.Options {
		name = max(name, wd(cell.Clean(a.Options[i].Label)))
	}
	under := l.w < smallAsk || name > l.w/3 // what follows goes under the name
	bars := l.scale(a, name, under)
	if bars == nil && a.Form != nil && a.Form.Need > 0 { // no room to draw it: in words
		l.put("", l.need(a.Form), 0, 2, 0, p.You, 0, false)
	}
	for i := range a.Options {
		o := &a.Options[i]
		then := cell.Clean(cmp.Or(o.Does, o.Detail))
		if bars == nil && a.Form != nil && a.Form.Need > 0 {
			then = strings.TrimSuffix(u.amount(*a.Form.Options[i].Value)+" · "+then, " · ")
		}
		end := l.w - (wd(word)+2)*btoi(o.Rec)
		labels, at, room := []string{cell.Clean(o.Label)}, 5+name+3, 0
		if bars != nil {
			at += bars.wide + 3
		}
		if under {
			labels, at, room = fold(labels[0], max(8, end-5), 0), 5, l.w-5
		} else {
			room = l.w - wd(word) - 2 - at
		}
		lines := cell.Wrap(then, max(8, room))
		if then == "" {
			lines = nil
		}
		if clipped[i] = len(lines) > 2; clipped[i] {
			lines = fold(then, max(8, room), 2)
		}
		shift := len(labels) * btoi(under)
		for j := range max(len(labels), shift+len(lines)) {
			l.rows = append(l.rows, func(g *grid, x, y int, k look) {
				pressed := u.held == a.ID && u.chosen == i
				z := u.zone("opt:"+num(i), func() { u.choose(i) })
				k.Zn = z
				bg := p.Panel
				if u.hot(z) || pressed {
					bg = p.Raise
				}
				g.Fill(x, y, l.w, 1, bg, z)
				if j == 0 {
					cap := p.Raise
					if o.Rec || pressed {
						cap = paint.Mix(p.Raise, p.Done, .34)
					}
					u.keycap(g, x, y, num(i+1), cap, z)
					if o.Rec {
						g.Right(x+l.w, y, word, p.Done, k)
					}
				}
				if j < len(labels) {
					b := k
					if o.Rec {
						b.At = bold
					}
					g.Text(x+5, y, labels[j], p.Ink, b)
				}
				if r := j - shift; r >= 0 && r < len(lines) {
					g.Text(x+at, y, lines[r], p.Mut, k)
				}
				if bars != nil {
					bars.draw(g, x+5+name+3, y, i, j == 0, o.Rec, k)
				}
			})
		}
	}
	if bars != nil {
		l.rows = append(l.rows, func(g *grid, x, y int, k look) {
			x += 5 + name + 3
			g.Text(x, y, "┃", p.You, k)
			g.Text(x+2, y, cut(l.need(a.Form), l.w-10-name), p.You, k)
		})
	}
}

// barWide are the cells of a bar.
const barWide = 20

// bars show how much each answer gives, next to how much is needed.
type bars struct {
	u      *ui
	values []float64
	words  []string
	most   float64
	mark   int // the cell of what is needed
	wide   int // all it takes: the bar, two cells of air and the longest number
}

// scale is there for a number that something is needed of, when every answer
// has one and the row has the room.
func (l *openLines) scale(a *model.Ask, name int, under bool) *bars {
	if a.Form == nil || a.Form.Need <= 0 || under || l.w < barLeast {
		return nil
	}
	b := &bars{u: l.u, most: a.Form.Need}
	n := 0
	for _, o := range a.Form.Options {
		b.values, b.words = append(b.values, *o.Value), append(b.words, l.u.amount(*o.Value))
		b.most, n = max(b.most, *o.Value), max(n, wd(b.words[len(b.words)-1]))
	}
	b.mark = min(barWide-1, int(a.Form.Need/b.most*barWide+.5))
	b.wide = barWide + 2 + n
	if 5+name+3+b.wide+3 > l.w*2/3 { // the words need their part
		return nil
	}
	return b
}

// barLeast are the cells an answer needs for a bar beside its words.
const barLeast = 74

// draw puts the bar of an answer in its first row, and only the mark of what
// is needed in the rows after it.
func (b *bars) draw(g *grid, x, y, i int, first, best bool, k look) {
	p := b.u.p
	if first {
		full, ink := int(b.values[i]/b.most*barWide+.5), p.Mut
		if best {
			ink = p.Done
		}
		if full == 0 && b.values[i] > 0 {
			full = 1
		}
		for j := range barWide {
			if j < full {
				g.Set(x+j, y, "━", ink, k)
			} else {
				g.Set(x+j, y, "─", p.Line2, k)
			}
		}
		g.Right(x+b.wide, y, b.words[i], p.Ink, k)
	}
	g.Set(x+b.mark, y, "┃", p.You, k)
}

// need says how much is needed, and of what.
func (l *openLines) need(q *model.Question) string {
	return l.u.words.T("qNeed", "n", l.u.amount(q.Need), "m", cell.Clean(q.Measure))
}

// amount is a number as the person writes it.
func (u *ui) amount(v float64) string {
	s := strconv.FormatFloat(v, 'f', -1, 64)
	whole, part, _ := strings.Cut(s, ".")
	thousand, point := u.words.T("thousand"), u.words.T("point")
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + thousand + whole[i:]
	}
	if part != "" {
		whole += point + part
	}
	return whole
}

// why are all the words behind a decision.
func (l *openLines) why(a *model.Ask, clipped []bool) {
	u, p, t := l.u, l.u.p, l.u.words.T
	name := t("dWhat")
	for _, s := range append([]string{a.About, a.Needs}, u.story(a)...) {
		if s != "" && !(deck.Raw(a) && s == a.What && len(cell.Wrap(cell.Clean(s), max(8, l.w-2))) <= 2) { // the quote above has all of it
			l.part(name, s, p.Ink)
			name = ""
		}
	}
	for i := range a.Options {
		o := &a.Options[i]
		name := t("dIf", "n", num(i+1))
		for _, x := range []struct {
			sign, text string
			ink        color
		}{{"", map[bool]string{true: cmp.Or(o.Does, o.Detail)}[clipped[i]], p.Ink}, {"+ ", o.Gain, p.Ink}, {"- ", o.Lose, p.Mut}, {"↶ ", o.Undo, p.Mut}} {
			if x.text != "" {
				l.part(name, x.sign+x.text, x.ink)
				name = ""
			}
		}
	}
	if a.Body != "" && (a.Form == nil || a.Form.Kind != model.AskSend) { // a message that is sent stands above
		name := t("dWords")
		for _, s := range strings.Split(a.Body, "\n") {
			if s = cell.Clean(s); s != "" {
				l.part(name, s, p.Ink)
				name = ""
			}
		}
	}
	l.part(t("ctxWait"), a.Wait, p.Ink)
	l.part(t("ctxUnsure"), a.Unsure, p.Ink)
	for _, x := range u.told(a, 0) {
		name := x.name
		for _, s := range x.said {
			l.part(name, s, p.Ink)
			name = ""
		}
	}
	from := a.Agent
	if s := u.age(a); s != "" {
		from += " · " + t("waitsAge", "t", s)
	}
	l.part(t("dFrom"), from, p.Mut)
	for i, x := range a.Links {
		l.part("", "↗ "+shortURL(x.URL), p.Run)
		l.press("ask:link:"+num(i), func() { u.browse(x.URL) })
	}
	l.part("/v", t("qCard"), p.Mut)
	l.press("ask:whole", func() { u.hop(a.ID) })
}

// item is a message that is written and not sent, all of it: what is to be
// sent is read before it goes.
func (l *openLines) item(x *model.Item) {
	u, p, t := l.u, l.u.p, l.u.words.T
	text := cell.Clean(x.Text)
	l.put("", text, 0, 2*btoi(!u.whyOn), 0, p.Ink, bold, false)
	l.more = len(cell.Wrap(text, l.w)) > 2
	if x.Body != "" {
		l.gap()
		l.quote(x.Body, 0, p.Vio)
	}
	if l.more && !u.whyOn {
		l.put("", "… "+t("mWhole"), 0, 1, 0, p.Mut, 0, false)
	}
	if x.URL != "" {
		l.gap()
		l.said("↗", shortURL(x.URL), 2, p.Run, p.Run)
		l.press("ask:link", func() { u.browse(x.URL) })
	}
}

// drawGiven is the answer that was given here last, with the time left to take
// it back. It returns the rows it took.
func (u *ui) drawGiven(g *grid, x, y, w int) int {
	r, p, t := u.done, u.p, u.words.T
	m, on := u.moves[undoing]
	if r == nil || r.given == "" || !on {
		return 0
	}
	z := u.zone("undo", u.undo)
	k := look{Zn: z}
	if u.hot(z) {
		g.Fill(x-1, y, w+2, 1, p.Clip, z)
	}
	g.Zone(x-1, y, w+2, 1, z)
	left := m.long - u.now().Sub(m.at)
	tail := t("qBack", "n", num(int((left+time.Second-1)/time.Second)))
	if w < smallAsk {
		tail = strings.TrimSpace(tail[strings.LastIndex(tail, "·")+len("·"):])
	}
	text, room := r.given, w-wd(tail)-7
	if a := u.find(r.about); a != nil {
		if n := room - wd(text) - 3; n >= 8 {
			text = cut(cell.Clean(a.Question), n) + " → " + text
		}
	}
	g.Text(x, y, "✓", p.Done, k)
	g.Text(x+2, y, cut(text, room), p.Ink, k)
	g.Right(x+w, y, tail, p.Mut, k)
	g.Right(x+w-wd(tail)-1, y, "⌫", p.Key, look{Zn: z, At: bold})
	return 2
}

// drawFoot is the line under the questions that counts what is folded, and
// under the rest the way back.
func (u *ui) drawFoot(g *grid, x, y, w int, pg *matterPage) {
	p, t := u.p, u.words.T
	z := u.zone("rest", u.showRest)
	ink := p.Mut
	if u.hot(z) {
		ink = p.Ink
	}
	k := look{Zn: z}
	g.Zone(x, y, w, 1, z)
	at := g.Text(x, y, ".", p.Key, look{Zn: z, At: bold}) + 1
	if u.restOn {
		g.Text(at, y, t("mLess"), ink, k)
		return
	}
	if pg.unseen > 0 {
		at = g.Text(at, y, "● "+t("restNew", "n", num(pg.unseen)), p.Done, k)
		at = g.Text(at, y, " · ", ink, k)
	}
	text, all := strings.Join(pg.rest, " · "), pg.restAll
	if at+wd(text) > x+w && all != "" {
		text = all
	}
	g.Text(at, y, cut(cmp.Or(text, t("qRest")), x+w-at), ink, k)
}

// questionHints are the keys of the page of a matter with its questions.
func (u *ui) questionHints(lead, help hint) []hint {
	t := u.words.T
	var list []hint
	if u.canBack() {
		list = append(list, hint{"⌫", t("qTake"), "undo", u.undo})
	}
	in, h := u.sel >= 0, u.chosenHalt()
	if a := u.asked(); a != nil && len(a.Options) > 0 {
		keys := make([]string, min(len(a.Options), 9))
		for i := range keys {
			keys[i] = num(i + 1)
		}
		list = append(list, hint{strings.Join(keys, " "), t("qAnswer"), "", nil})
	} else if h != nil && h.tick {
		list = append(list, hint{"/x", t("kTick"), "halt:tick", u.tickIt})
	}
	if h != nil {
		if h.open != nil {
			list = append(list, hint{"⏎", h.word, "halt:enter", func() { u.matterKeys("enter") }})
		}
		switch {
		case in:
			list = append(list, hint{"↑ ↓", t("qOther"), "", nil})
			if u.listed {
				list = append(list, hint{"←", t("kList"), "halt:out", func() { u.rowTo(-1) }})
			}
		default:
			list = append(list, hint{"→", t("qOther"), "inside", func() { u.matterKeys("right") }}, hint{"↑ ↓", t("kList"), "", nil})
		}
	} else {
		list = append(list, hint{"↑ ↓", t("kList"), "", nil})
	}
	if u.opt.Agent != nil {
		list = append(list, hint{"a-z", t("kAsk"), "", nil})
	}
	word := "qRest"
	if u.matter == homeAll {
		word = "allMatters"
	}
	return append(list, hint{".", strings.ToLower(t(word)), "rest", u.showRest}, lead, help)
}
