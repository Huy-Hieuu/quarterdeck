package watch

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/say"
	"github.com/Huy-Hieuu/quarterdeck/internal/tty"
)

// Three things for somebody who was somewhere else: focus keeps what is new
// away for a while, the page "back" says what came in the meantime, and the
// page "find" looks for words.

const (
	focusFor  = 2 * time.Hour // it ends by itself, so nothing is kept away for ever
	focusMark = "focus:"      // a mark of the server, so every screen agrees
)

// focusFrom is when the focus that is on began, 0 when none is.
func (u *ui) focusFrom() int64 {
	for _, m := range u.snap.Marks {
		if s, ok := strings.CutPrefix(m, focusMark); ok {
			if at, _ := strconv.ParseInt(s, 10, 64); at > 0 && u.now().Unix() < at+int64(focusFor/time.Second) {
				return at
			}
		}
	}
	return 0
}

func (u *ui) toggleFocus() {
	from, until := u.focused, int64(0)
	if from == 0 {
		from = u.now().Unix()
		until = from + int64(focusFor/time.Second)
	}
	u.send("mark", map[string]any{"key": focusMark + strconv.FormatInt(from, 10), "until": until}, nil, func(status int) {
		switch {
		case status != 204:
			u.problem("net")
		case until == 0:
			u.focused = 0
			u.missed = &model.Away{From: from, To: u.now().Unix()}
			u.showBack()
		default:
			u.focused = from
			u.say(u.words.T("focusOn", "t", say.HM(until)), interruptFor)
		}
	})
}

// refocus notes that a focus began or ended, also on another screen.
func (u *ui) refocus() {
	was := u.focused
	if u.focused = u.focusFrom(); was > 0 && u.focused == 0 {
		u.missed = &model.Away{From: was, To: u.now().Unix()}
		u.say(u.backWords(), interruptFor)
	}
	if a := u.snap.Away; a != nil && u.greeted != a.From && !slices.Contains(u.snap.Marks, awayMark(a)) {
		if u.greeted = a.From; u.missed == nil {
			u.missed = a
			u.say(u.backWords(), interruptFor)
		}
	}
}

func awayMark(a *model.Away) string { return "away:" + strconv.FormatInt(a.From, 10) }

// keptAway reports what is kept away: it came after the focus began.
func (u *ui) keptAway(a *model.Ask) bool {
	return u.focused > 0 && a.Since >= u.focused && a.ID != u.cur && a.ID != u.held
}

// kept counts what is kept away, and what of it cannot wait.
func (u *ui) kept() (n, now int) {
	for a := range u.snap.Every() {
		if a.Fold == "" && a.Open() && u.keptAway(a) {
			n++
			now += btoi(u.cannotWait(a))
		}
	}
	return n, now
}

// cannotWait is what may interrupt: it is broken, or due very soon.
func (u *ui) cannotWait(a *model.Ask) bool {
	by := time.Duration(a.Due-u.now().Unix()) * time.Second
	return a.Urgent || !a.Unread && by > 0 && by <= interruptBefore
}

// found is a row of the pages "back" and "find".
type found struct {
	head, title, under, right string
	ask                       *model.Ask
	lines                     []string
	link                      string
}

func (u *ui) showBack() {
	if u.view == "back" {
		u.leavePage()
		return
	}
	now := u.now()
	u.since = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local).Unix() // nobody was away: today
	if a := u.missed; a != nil {
		u.since, u.missed = a.From, nil
		if u.snap.Away != nil && a.From == u.snap.Away.From {
			go u.link.post(u.ctx, "mark", map[string]any{"key": awayMark(a), "until": -1}, nil)
		}
	}
	u.show("back")
}

// cameSince is what is new since then: to decide, to read, and done.
func (u *ui) cameSince(from int64) (out []found) {
	t, now := u.words.T, u.now().Unix()
	var read, done []found
	for a := range u.snap.Every() {
		if a.Since < from || !a.Open() || a.Fold != "" {
			continue
		}
		x := found{head: t("toDecide"), title: a.Question, under: a.Project, right: u.words.When(a.Since, now, false), ask: a}
		if a.Unread {
			x.head = t("listNews")
			read = append(read, x)
		} else {
			out = append(out, x)
		}
	}
	for i := range u.snap.Done {
		if d := &u.snap.Done[i]; d.At >= from {
			x := found{head: t("gDone"), title: d.Name, under: d.Text, right: d.Agent + " · " + u.words.When(d.At, now, false), lines: []string{d.Text}}
			if len(d.Links) > 0 {
				x.link = d.Links[0].URL
			}
			done = append(done, x)
		}
	}
	return append(append(out, read...), done...)
}

func (u *ui) backWords() string {
	n := map[string]int{}
	for _, x := range u.cameSince(u.missed.From) {
		n[x.head]++
	}
	t := u.words.T
	return t("backLine", "t", u.words.Span(u.missed.To-u.missed.From), "d", num(n[t("toDecide")]), "r", num(n[t("listNews")]), "f", num(n[t("gDone")]))
}

// foundRows are the rows of the open page.
func (u *ui) foundRows() []found {
	if u.view == "back" {
		return u.cameSince(u.since)
	}
	out := make([]found, len(u.hits))
	for i, h := range u.hits {
		out[i] = found{title: h.Title, right: h.Group, link: h.Link, lines: h.Lines}
		if h.At > 0 {
			out[i].right = strings.TrimPrefix(h.Group+" · "+u.words.When(h.At, u.now().Unix(), false), " · ")
		}
		if h.Line < len(h.Lines) {
			out[i].under = h.Lines[h.Line]
		}
		if h.Open {
			out[i].ask = u.find(h.ID)
		}
	}
	return out
}

func (u *ui) foundKey(name string) bool {
	switch name {
	case "down":
		u.step(1)
	case "up":
		u.step(-1)
	case "enter":
		u.openFound(u.sel)
	default:
		return false
	}
	return true
}

// openFound opens a decision, else it shows all lines of the row.
func (u *ui) openFound(i int) {
	list := u.foundRows()
	switch {
	case i < 0 || i >= len(list):
	case list[i].ask != nil:
		u.openRow(&row{ask: list[i].ask})
	default:
		u.unfold = !u.unfold || u.sel != i
		u.sel = i
	}
}

func (u *ui) foundPage(g *grid, x, y, w, h int) {
	p, t := u.p, u.words.T
	if u.view == "find" {
		text, at := u.field.show(w - 3)
		g.Text(x, y, "› ", p.Key, look{At: bold})
		if len(u.field.text) == 0 {
			g.Text(x+2, y, cut(t("findHint"), w-2), p.Mut, look{})
		}
		g.Text(x+2, y, text, p.Ink, look{})
		if u.typing == "find" {
			g.Row, g.Col = y, x+2+at
		}
		y, h = y+2, h-2
	}
	list := u.foundRows()
	if len(list) == 0 {
		s := t("backNone")
		if u.view == "find" {
			if s = t("findNone"); u.query == "" || u.asking {
				s = ""
			}
		}
		g.Text(x, y, cut(s, w), p.Mut, look{})
		return
	}
	u.sel = min(u.sel, len(list)-1)
	var out []piece
	top, end, n, head := 0, 0, 0, ""
	for i := range list {
		r, on := &list[i], u.sel == i
		if r.head != head {
			if head = r.head; i > 0 {
				out, n = append(out, gap(1)), n+1
			}
			out, n = append(out, u.text(head, w, p.Mut, bold)), n+1
		}
		var under []string
		switch {
		case on && u.unfold && r.ask == nil:
			for _, l := range r.lines {
				under = append(under, fold(l, w-2, 0)...)
			}
			if r.link != "" {
				under = append(under, cut("↗ "+shortURL(r.link), w-2))
			}
		case r.under != "" && r.under != r.title:
			under = []string{cut(r.under, w-2)}
		}
		rows := 1 + len(under)
		if on {
			top, end = n, n+rows
		}
		n += rows
		out = append(out, piece{rows, func(g *grid, y int) {
			l := u.ground(g, y, w, rows, on, true, "found:"+num(i), func() {
				if u.sel != i {
					u.sel, u.unfold = i, false
				}
				u.openFound(i)
			})
			right := r.right
			if i := strings.LastIndex(right, " · "); i >= 0 && wd(right) > w/2 { // the time says more than the name
				right = right[i+len(" · "):]
			}
			right = cut(right, w/2)
			l.At = bold
			g.Text(1, y, cut(r.title, w-wd(right)-1), p.Ink, l)
			l.At = 0
			g.Right(w+1, y, right, p.Mut, l)
			for j, s := range under {
				g.Text(3, y+1+j, s, p.Mut, l)
			}
		}})
	}
	if u.sel == 0 {
		top = 0
	}
	if u.sel >= 0 {
		u.keep(top, min(end, top+h), h)
	}
	u.column(g, x, y, w, h, out)
}

// ---- find

func (u *ui) showFind() {
	u.show("find")
	u.typing, u.field, u.toast = "find", newField(u.query), ""
}

// findKey has every key while the page is open: what is typed is looked for.
func (u *ui) findKey(k tty.Key) {
	switch {
	case k.Name == "esc":
		u.leavePage()
		return
	case u.foundKey(k.Name):
		return
	case k.Name == "tab", k.Name == "back-tab":
		return
	case k.Name == "pgdn":
		u.step(8)
		return
	case k.Name == "pgup":
		u.step(-8)
		return
	case k.Paste != "":
		u.field.insert(cell.Clean(k.Paste))
	case k.Rune != 0:
		u.field.insert(string(k.Rune))
	default:
		u.field.key(k.Name)
	}
	text := u.field.String()
	if text == u.query {
		return
	}
	u.query, u.sel, u.down, u.unfold = text, -1, 0, false
	if text == "" {
		u.hits, u.asking = nil, false
		return
	}
	u.asking = true
	go func() {
		var got struct{ Hits []model.Hit }
		status, err := u.link.post(u.ctx, "find", map[string]any{"text": text}, &got)
		u.later(func() {
			if text != u.query { // an older question: its answer is of no use
				return
			}
			if u.asking = false; err != nil || status != 200 {
				u.problem("net")
				return
			}
			u.hits = got.Hits
		})
	}()
}
