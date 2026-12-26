package watch

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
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

// stop is one thing that waits for the person in a matter: a decision with its
// answers, or a line of the file.
type stop struct {
	ask  *model.Ask
	item *model.Item
}

func (s stop) key() string {
	if s.ask != nil {
		return askKey(s.ask.ID)
	}
	return itemKey(s.item.ID)
}

// stopsOf is what waits for the person in a matter: the decisions, which have
// their answers ready, then what is written and not sent, then the rest.
func (u *ui) stopsOf(m *model.Matter) (out []stop) {
	for _, a := range u.asksOf(m) {
		out = append(out, stop{ask: a})
	}
	for _, draft := range []bool{true, false} {
		for i := range m.Items {
			if x := &m.Items[i]; x.Waits() && (x.Kind == model.ItemDraft) == draft {
				out = append(out, stop{item: x})
			}
		}
	}
	return out
}

// asksPage reports the page of one matter with its questions, and not all
// that the matter keeps.
func (u *ui) asksPage() bool {
	return u.view == "matter" && !u.restOn && u.matterBy(u.matter) != nil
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

// questions is the page of a matter as long as the rest of it is folded.
func (u *ui) questions(b *pageBuilder, m *model.Matter, stops []stop, fresh func(int64) bool, byText map[string]*model.Pin, pinOf map[string]*model.Pin) matterPage {
	p, t := u.p, u.words.T
	w, k := min(b.w, askMost), u.light(stops)
	b.page.asking = true
	if k < 0 {
		b.add(piece{1, func(g *grid, y int) {
			g.Text(1, y, "✓", p.Done, look{At: bold})
			g.Text(3, y, cut(t("qNone"), w-2), p.Ink, look{At: bold})
		}})
		if s := cmp.Or(m.Next, m.Now); s != "" {
			if m.Next != "" {
				s = t("qNext", "t", s)
			}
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
	open, more := u.openQuestion(stops[k], k, w)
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
		h := u.haltOf(m, s, byText, pinOf)
		h.top = b.at
		if x := s.item; x != nil {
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
func (u *ui) haltOf(m *model.Matter, s stop, byText, pinOf map[string]*model.Pin) halt {
	t := u.words.T
	h := halt{key: s.key(), matter: m.ID, open: u.showWhy, word: t("qWhy")}
	switch x := s.item; {
	case s.ask != nil:
		h.text, h.pin = s.ask.Question, byText[s.ask.Question]
	default:
		h.text, h.item, h.pin, h.link, h.tick, h.word = cmp.Or(x.Body, x.Text), x, pinOf[x.ID], x.URL, true, t("mWhole")
	}
	if u.whyOn {
		h.word = t("mLess")
	}
	return h
}

// askDue is the deadline of a decision in words, "" when it has none.
func (u *ui) askDue(a *model.Ask) string {
	switch {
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
	sign, ask, answer, due, news := "◇", "", "", "", false
	room, small := w-2, w < smallAsk
	if a := s.ask; a != nil {
		ask, due, news = a.Question, u.askDue(a), a.News() || u.fresh[a.ID]
		if len(a.Options) > 0 {
			if k := recommended(a); k >= 0 {
				answer = a.Options[k].Label
			} else if !a.Work { // a row of the work file is something to do: nobody recommends a way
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
		if small {
			if answer != "" {
				g.Text(3, y+n-1, cut("→ "+answer, w-4-wd(due)), p.Mut, k)
			}
			g.Right(w+1, y+n-1, due, p.You, k)
			return
		}
		g.Right(w+1, y, due, p.You, k)
		if answer != "" {
			g.Text(3+lineMost+1, y, cut("→ "+answer, w-lineMost-5-wd(due)), p.Mut, k)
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

// quote are words as they were written, with a line down their side.
func (l *openLines) quote(s string, line color) {
	for i, para := range strings.Split(strings.TrimSpace(s), "\n") {
		if para = cell.Clean(para); para == "" && i > 0 {
			l.rows = append(l.rows, func(g *grid, x, y int, k look) { g.Text(x, y, "│", line, k) })
			continue
		}
		l.put("│", para, 2, 0, line, l.u.p.Ink, 0, true)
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
func (u *ui) openQuestion(s stop, i, w int) (open piece, more bool) {
	p, x := u.p, 3
	l := &openLines{u: u, w: w - 4}
	if w < smallAsk {
		l.w, x = w-2, 2
	}
	if s.ask != nil {
		l.more = true
		l.ask(s.ask)
	} else {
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
	if x := a.Answer; x != nil && x.State == "failed" {
		l.said("✕", t("failed")+": "+x.Text, 3, p.Bad, p.Bad)
	}
	if s := u.askDue(a); s != "" {
		l.put("", s, 0, 1, 0, p.You, bold, false)
	}
	l.put("", cell.Clean(a.Question), 0, 0, 0, p.Ink, bold, false)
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
	var words []string
	for i := range a.Options {
		if s := cell.Clean(a.Options[i].Undo); s != "" && !slices.Contains(words, s) {
			words = append(words, s)
		}
	}
	switch {
	case len(words) == 0 && (a.Work || len(a.Options) == 0): // a row of the work file is something to do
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
	for i := range a.Options {
		o := &a.Options[i]
		then := cell.Clean(cmp.Or(o.Does, o.Detail))
		end := l.w - (wd(word)+2)*btoi(o.Rec)
		labels, at, room := []string{cell.Clean(o.Label)}, 5+name+3, 0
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
			})
		}
	}
}

// why are all the words behind a decision.
func (l *openLines) why(a *model.Ask, clipped []bool) {
	u, p, t := l.u, l.u.p, l.u.words.T
	name := t("dWhat")
	for _, s := range append([]string{a.About, a.Needs}, u.story(a)...) {
		if s != "" {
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

// item is a line of the file that waits: its words, and all of a message that
// is written and not sent.
func (l *openLines) item(x *model.Item) {
	u, p, t := l.u, l.u.p, l.u.words.T
	draft := x.Kind == model.ItemDraft
	head := x.Due
	if draft {
		head = strings.TrimSuffix(t("mDraft")+" · "+x.Due, " · ")
	}
	if head != "" {
		l.put("", cell.Clean(head), 0, 2, 0, p.You, bold, false)
	}
	text := cell.Clean(x.Text)
	l.put("", text, 0, 2*btoi(!u.whyOn), 0, p.Ink, bold, false)
	l.more = len(cell.Wrap(text, l.w)) > 2
	if x.Body != "" {
		if l.more = l.more || !draft; draft || u.whyOn { // what is to be sent is read before it goes
			l.gap()
			l.quote(x.Body, p.Vio)
		}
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
	return append(list, hint{".", t("qRest"), "rest", u.showRest}, lead, help)
}
