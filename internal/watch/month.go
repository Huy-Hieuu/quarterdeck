package watch

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/paint"
	"github.com/Huy-Hieuu/quarterdeck/internal/plan"
	"github.com/Huy-Hieuu/quarterdeck/internal/say"
)

// The page of dates is a month, and the day that is chosen in it with all that
// stands on it: the dates, the work and the decisions that are due, what was
// done, and the events of the person's own calendar.

// How a line of a day stands. An event has nothing to tick off: it is over, it
// runs, or it comes.
const (
	itOpen = iota
	itDone
	itLate
	itMaybe // a tentative date
	itPast
	itNow
	itNext
)

const maxComing = 12 // lines of the days after today, in the list of today

// dayLine is one line of a day.
type dayLine struct {
	key   string
	day   time.Time // its day, zero when it has none yet
	at    int64
	timed bool
	title string
	state int
	note  string // at its right
	foot  string // under it when it is chosen
	near  bool   // it is within the hour
	mine  bool
	more  bool        // a later day of something that lasts
	date  *model.Date // a date: Enter and /x tick it off, /x opens one that was
	ask   string      // a decision or a row that waits: Enter opens its card
}

// almanac is every line by its day, as it stands in one minute.
type almanac struct {
	minute int64
	today  time.Time
	days   map[int64][]dayLine // by the start of the day
	first  []dayLine           // the list of today: what is overdue, today, what comes, and what has no day
	late   int                 // how many of the first are overdue
}

// dayCount says how a day stands.
type dayCount struct{ n, done, open, late int }

func startOf(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

// monthOn is the same day in another month, or its last day when that month
// is shorter.
func monthOn(day time.Time, by int) time.Time {
	y, m, d := day.Date()
	first := time.Date(y, m+time.Month(by), 1, 0, 0, 0, 0, day.Location())
	return first.AddDate(0, 0, min(d, first.AddDate(0, 1, -1).Day())-1)
}

// monthWeeks is the Monday the picture of a month begins with, and how many
// weeks it has.
func monthWeeks(day time.Time) (start time.Time, weeks int) {
	first := day.AddDate(0, 0, 1-day.Day())
	lead := (int(first.Weekday()) + 6) % 7
	return first.AddDate(0, 0, -lead), (lead + first.AddDate(0, 1, -1).Day() + 6) / 7
}

// theDay is the day the list shows: today until another one is picked.
func (u *ui) theDay() time.Time {
	if u.day.IsZero() {
		return startOf(u.now())
	}
	return u.day
}

// toDay picks a day. Today is not kept: at midnight it is the next one.
func (u *ui) toDay(t time.Time) {
	day := startOf(t.In(u.now().Location()))
	if !day.Equal(u.theDay()) {
		u.sel = -1
	}
	if u.day = day; day.Equal(startOf(u.now())) {
		u.day = time.Time{}
	}
}

// toDate picks the day of a date, and its line.
func (u *ui) toDate(d model.Date) {
	if d.When != 0 {
		u.toDay(time.Unix(d.When, 0))
	} else {
		u.toDay(u.now())
	}
	u.sel = slices.IndexFunc(u.dayLines(), func(l dayLine) bool { return l.date != nil && l.key == d.ID })
}

func (u *ui) almanac() *almanac {
	now, list := u.now(), u.dates() // new dates make the old lines void
	if b := u.booked; b != nil && b.minute == now.Unix()/60 {
		return b
	}
	t, w, loc, sec := u.words.T, u.words, now.Location(), now.Unix()
	b := &almanac{minute: sec / 60, today: startOf(now), days: map[int64][]dayLine{}}
	at := func(s int64) time.Time { return time.Unix(s, 0).In(loc) }
	whole := func(s int64) bool { // a day, not a time of it
		x := at(s)
		return x.Equal(startOf(x)) || x.Hour() == 23 && x.Minute() == 59 && x.Second() == 59
	}
	join := func(parts ...string) string {
		return strings.Join(slices.DeleteFunc(parts, func(s string) bool { return s == "" }), " · ")
	}
	var loose []dayLine
	add := func(l dayLine, when int64) {
		if when == 0 {
			loose = append(loose, l)
			return
		}
		l.day = startOf(at(when))
		b.days[l.day.Unix()] = append(b.days[l.day.Unix()], l)
	}
	open := func(due int64, timed bool) int {
		if timed && due < sec || !timed && startOf(at(due)).Before(b.today) {
			return itLate
		}
		return itOpen
	}

	for i := range list {
		d := &list[i]
		l := dayLine{key: d.ID, at: d.When, timed: d.Timed, title: d.Title, date: d, mine: d.Yours}
		switch {
		case d.From == "quota":
			l.state, l.note = itNext, t("byQuota")
		case d.Tentative:
			l.state, l.note = itMaybe, t("tentative")
		case d.When == 0:
		default:
			l.state, l.note, l.near = open(d.When, d.Timed), u.left(d), u.near(d)
			switch {
			case l.state == itLate:
				l.note = t("overdue")
			case l.note == "" && !d.Yours:
				l.note = t("byAgent")
			}
		}
		add(l, d.When)
	}
	if p := u.snap.Plan; p != nil {
		for i := range p.Closed {
			d := &p.Closed[i]
			when := cmp.Or(d.When, d.Done)
			note := t("doneAt", "t", w.When(d.Done, when, false))
			add(dayLine{key: d.ID, at: when, timed: d.Timed && d.When != 0, title: d.Title, state: itDone, date: d, mine: d.Yours,
				note: note, foot: join(d.Who, note)}, when)
		}
		due := func(id string) bool { // the decision that stands for a row has its own line
			return slices.ContainsFunc(u.snap.Asks, func(a model.Ask) bool { return a.ID == id && a.Due != 0 })
		}
		for i := range p.Work {
			j := &p.Work[i]
			l := dayLine{key: "work/" + j.Title, title: j.Title, note: j.Group, foot: join(t("calWork"), j.Act, j.Waits)}
			if j.Ask != nil {
				l.ask = j.Ask.ID
			}
			switch {
			case j.State == "done" && j.At != 0: // the file says when it was done
				l.state, l.at, l.timed = itDone, j.At, !whole(j.At)
				add(l, j.At)
			case j.When == 0 || j.Card != "" && due(j.Card):
			case j.State == "done":
				l.state, l.at, l.timed = itDone, j.When, j.Due == j.When
				add(l, j.When)
			default:
				l.at, l.timed = j.When, j.Due == j.When
				if l.state = open(j.When, l.timed); l.state == itLate {
					l.note = t("overdue")
				}
				add(l, j.When)
			}
		}
		for i := range p.Events {
			e := &p.Events[i]
			first, last := startOf(at(e.Start)), startOf(at(max(e.End, e.Start)))
			end, span := max(e.End, e.Start), say.HM(e.Start)
			switch {
			case e.AllDay:
				end, span = last.AddDate(0, 0, 1).Unix(), t("allDay")
			case end > e.Start:
				if span += "-" + say.HM(end); last.After(first) && last.Unix() == end { // it ends with the day before
					last = last.AddDate(0, 0, -1)
				}
			}
			if last.After(first) {
				span += " · " + w.DayMonth(first.Unix()) + "-" + w.DayMonth(last.Unix())
			}
			l := dayLine{key: "event/" + num(i), title: e.Title, note: e.Calendar, state: itNext}
			word := t("evComing")
			switch {
			case end <= sec:
				l.state, word = itPast, t("passed")
			case e.Start <= sec:
				l.state, word = itNow, t("evNow")
			}
			l.foot = join(span, e.Calendar, word)
			for day, n := first, 0; !day.After(last) && n < 366; day, n = day.AddDate(0, 0, 1), n+1 {
				x := l
				if x.at, x.more = day.Unix(), n > 0; n == 0 && !e.AllDay {
					x.at, x.timed = e.Start, true
				}
				add(x, day.Unix())
			}
		}
	}
	for i := range u.snap.Asks {
		a := &u.snap.Asks[i]
		if a.Due == 0 || a.Fold == "note" {
			continue
		}
		l := dayLine{key: a.ID, at: a.Due, timed: !whole(a.Due), title: a.Question, note: t("calAsk"), ask: a.ID, foot: join(t("calAsk"), a.Name)}
		switch {
		case !a.Open() || a.Fold == "closed" || a.Fold == "answered":
			l.state = itDone
		case a.Due < sec:
			l.state, l.note = itLate, t("overdue")
		}
		add(l, a.Due)
	}
	for i := range u.snap.Done { // the agents say when they were done
		f := &u.snap.Done[i]
		if f.At == 0 {
			continue
		}
		add(dayLine{key: "done/" + f.Agent + "/" + f.Task + "/" + num(int(f.At)), at: f.At, timed: true, title: cmp.Or(f.Text, f.Name), state: itDone,
			note: f.Name, foot: join(t("calWork"), f.Name, t("doneAt", "t", say.HM(f.At)))}, f.At)
	}

	keys := make([]int64, 0, len(b.days))
	for k, lines := range b.days {
		keys = append(keys, k)
		slices.SortStableFunc(lines, func(x, y dayLine) int {
			if x.timed != y.timed { // what takes the whole day comes first
				return cmp.Compare(btoi(x.timed), btoi(y.timed))
			}
			return cmp.Compare(x.at, y.at)
		})
	}
	slices.Sort(keys)
	var coming []dayLine
	for _, k := range keys {
		for _, l := range b.days[k] {
			switch {
			case k < b.today.Unix() && l.state == itLate: // it stays in sight until it is done
				b.first = append(b.first, l)
				b.late++
			case k > b.today.Unix() && l.state != itDone && l.state != itPast && !l.more && len(coming) < maxComing:
				coming = append(coming, l)
			}
		}
	}
	b.first = slices.Concat(b.first, b.days[b.today.Unix()], coming, loose)
	u.booked = b
	return b
}

func (b *almanac) count(day time.Time) (c dayCount) {
	for _, l := range b.days[day.Unix()] {
		c.n++
		switch l.state {
		case itDone:
			c.done++
		case itOpen:
			c.open++
		case itLate:
			c.late++
		}
	}
	if day.Equal(b.today) {
		c.n, c.late = c.n+b.late, c.late+b.late
	}
	return c
}

// countMark is the one sign of a day. It can be read without a colour.
func (u *ui) countMark(c dayCount) (string, color) {
	switch {
	case c.late > 0:
		return "!", u.p.Bad
	case c.open > 0:
		return "○", u.p.You
	case c.done > 0:
		return "✓", u.p.Done
	case c.n > 0:
		return "·", u.p.Mut
	}
	return "", 0
}

func (u *ui) lineMark(l *dayLine) (string, color, paint.Attr) {
	p := u.p
	switch l.state {
	case itDone:
		return "✓", p.Done, 0
	case itLate:
		return "!", p.Bad, bold
	case itMaybe:
		return "◌", p.Faint, 0
	case itPast:
		return "·", p.Faint, 0
	case itNow:
		return u.sign.right, p.You, bold
	case itNext:
		return u.sign.right, p.Mut, 0
	}
	if l.mine {
		return "○", p.Vio, 0
	}
	return "○", p.Run, 0
}

// dayLines are the lines of the chosen day.
func (u *ui) dayLines() []dayLine {
	b := u.almanac()
	if day := u.theDay(); !day.Equal(b.today) {
		return b.days[day.Unix()]
	}
	return b.first
}

func (u *ui) chosenLine() *dayLine {
	if lines := u.dayLines(); u.view == "dates" && u.sel >= 0 && u.sel < len(lines) {
		return &lines[u.sel]
	}
	return nil
}

// ticks reports a line that is a date somebody can tick off or change.
func (l *dayLine) ticks() bool { return l.date != nil && l.state != itDone && l.date.From != "quota" }

func (u *ui) datesKey(name string) bool {
	day := u.theDay()
	switch name {
	case "left":
		u.toDay(day.AddDate(0, 0, -1))
	case "right":
		u.toDay(day.AddDate(0, 0, 1))
	case "up":
		u.toDay(day.AddDate(0, 0, -7))
	case "down":
		u.toDay(day.AddDate(0, 0, 7))
	case "pgup":
		u.toDay(monthOn(day, -1))
	case "pgdn":
		u.toDay(monthOn(day, 1))
	case "home":
		u.toDay(u.now())
	case "tab":
		u.step(1)
	case "back-tab":
		u.step(-1)
	case "enter":
		switch l := u.chosenLine(); {
		case l == nil:
		case l.ask != "":
			u.hop(l.ask)
		case l.ticks():
			u.endDate(l.key)
		}
	default:
		return false
	}
	return true
}

// tickLine is /x on the chosen line: a date is done, or not done after all.
func (u *ui) tickLine() {
	switch l := u.chosenLine(); {
	case l == nil:
	case l.ask != "":
		u.hush(u.words.T("tickAsk"))
	case l.ticks():
		u.endDate(l.key)
	case l.date != nil && l.state == itDone:
		d := *l.date
		u.sel = -1
		u.restoreDate(d)
	default:
		u.hush(u.words.T("tickPlain"))
	}
}

// editDateRow opens the chosen date to write it again, else a new one.
func (u *ui) editDateRow() {
	if l := u.chosenLine(); l != nil && l.ticks() {
		u.writeDate(l.date)
		return
	}
	u.writeDate(nil)
}

func (u *ui) datesPage(g *grid, x, y, w, h int) {
	p, t, now := u.p, u.words.T, u.now()
	typing := u.typing == "date"
	fh := 1
	if u.narrow && !u.short {
		fh = 3
	}
	if u.opt.Agent != nil && !typing {
		fh = 0
	}
	fy := y + h - fh
	room := fy - 1 - y // the row over the field says what a typed line becomes
	lines := u.dayLines()
	u.sel = min(u.sel, len(lines)-1)
	_, weeks := monthWeeks(u.theDay())
	if w >= 84 && room >= 4+weeks { // the month and its day side by side
		cw := max(5, min(w*9/20/7, 9))
		tall := 1 + btoi(room >= 4+2*weeks)
		u.month(g, x, y, 7*cw, room, cw, tall, false)
		u.dayList(g, x+7*cw+3, y, w-7*cw-3, room, lines)
	} else { // the day stands under the month, and the month shrinks before the day does
		cw, n := max(4, min(w/7, 9)), 0
		switch {
		case room >= 3+2*weeks+2+14:
			n = u.month(g, x, y, w, room, cw, 2, false)
		case room >= 3+weeks+2+5:
			n = u.month(g, x, y, w, room, cw, 1, false)
		default:
			n = u.month(g, x, y, w, room, cw, 1, true)
		}
		u.dayList(g, x, y+n+1, w, room-n-1, lines)
	}
	if text := u.field.String(); typing && text != "" { // what the line becomes, before Enter
		l := plan.Parse(text, now, u.words.Lang)
		xx := g.Text(x, fy-1, u.sign.arrow+" ", p.Faint, look{})
		if l.When.IsZero() {
			g.Text(xx, fy-1, cut(t("noDayYet"), w-2), p.Mut, look{})
		} else {
			d := model.Date{When: l.When.Unix(), Timed: l.Timed}
			s := u.dayWord(&d)
			if l.Timed {
				s += " " + say.HM(d.When)
			}
			title := l.Title
			if title == "" {
				title = "…"
			}
			xx = g.Text(xx, fy-1, s, p.Run, look{At: bold})
			g.Text(xx, fy-1, cut(" · "+title, x+w-xx), p.Mut, look{})
		}
	}
	if u.opt.Agent != nil && !typing { // the box of the agent stands here; "/+" opens the line
		return
	}
	u.input(g, x, fy, w, input{zone: "dfield", start: func() { u.writeDate(nil) }, hint: t("dateHint"), key: "/+", enter: "⏎ " + t("toSave"),
		on: typing, bg: p.Panel, base: p.Bg, pad: fh == 3})
}

// month draws the month of the chosen day in cells of cw columns and tall
// rows, weeks from Monday, and returns the rows it took. With strip it is only
// the week of that day.
func (u *ui) month(g *grid, x, y, w, room, cw, tall int, strip bool) int {
	p, wds, now := u.p, u.words, u.now()
	b, day := u.almanac(), u.theDay()
	ink := func(z paint.Zone, c color) color {
		if u.hot(z) {
			return p.Ink
		}
		return c
	}
	yy := y
	// Today in full, whatever month is in sight. A press goes back to it.
	z := u.zone("cal:today", func() { u.toDay(u.now()) })
	word := wds.T("today") + " · " + wds.FullDate(now.Unix())
	if wd(word) > w {
		word = capital(wds.FullDate(now.Unix()))
	}
	g.Text(x, yy, cut(word, w), p.Vio, look{At: bold, Zn: z})
	yy++
	start, weeks := monthWeeks(day)
	if strip {
		start, weeks = day.AddDate(0, 0, -(int(day.Weekday())+6)%7), 1
	} else {
		prev := u.zone("cal:prev", func() { u.toDay(monthOn(u.theDay(), -1)) })
		next := u.zone("cal:next", func() { u.toDay(monthOn(u.theDay(), 1)) })
		at := g.Text(x, yy, "‹ ", ink(prev, p.Key), look{At: bold, Zn: prev})
		at = g.Text(at, yy, cut(capital(wds.Month(day.Unix())), w-4), p.Ink, look{At: bold})
		g.Text(at, yy, " ›", ink(next, p.Key), look{At: bold, Zn: next})
		yy++
	}
	for k := range 7 {
		g.Text(x+k*cw+1, yy, cut(wds.Weekday(start.AddDate(0, 0, k).Unix()), cw-1), p.Faint, look{})
	}
	yy++
	for i := range weeks * 7 {
		d := start.AddDate(0, 0, i)
		cx, cy := x+i%7*cw, yy+i/7*tall
		c := b.count(d)
		today, on := d.Equal(b.today), d.Equal(day)
		z := u.zone("cal:"+d.Format("2006-01-02"), func() { u.toDay(d) })
		bg := color(0)
		switch {
		case on:
			bg = p.Sel
		case u.hot(z):
			bg = p.Raise
		}
		g.Fill(cx, cy, cw, tall, bg, z)
		di, da := p.Ink, paint.Attr(0)
		switch {
		case today:
			di, da = p.Vio, bold
		case d.Month() != day.Month():
			di = p.Faint
		case c.n == 0:
			di = p.Mut
		}
		if on { // the chosen day is told without a colour too
			da |= under
		}
		n := num(d.Day())
		g.Text(cx+3-len(n), cy, n, di, look{At: da})
		mark, mi := u.countMark(c)
		close := cx + 3 // where the bracket of today closes
		switch {
		case mark == "":
		case tall == 2:
			count := num(c.n)
			if c.n > 9 {
				count = "9+"
			}
			g.Text(g.Text(cx+1, cy+1, count, p.Mut, look{}), cy+1, mark, mi, look{At: bold})
		default: // one row: the sign stands right behind the number
			g.Text(cx+3, cy, mark, mi, look{At: bold})
			close++
		}
		if today { // and today is told without a colour too
			g.Text(cx, cy, "[", di, look{At: bold})
			if close < cx+cw {
				g.Text(close, cy, "]", di, look{At: bold})
			}
		}
	}
	yy += weeks * tall
	if strip {
		return yy - y
	}
	// What the signs say, as long as the rows last.
	lx, ly := x, yy
	for _, m := range []struct {
		c    dayCount
		word string
	}{{dayCount{n: 1, done: 1}, "calAllDone"}, {dayCount{n: 1, open: 1}, "calOpen"}, {dayCount{n: 1, late: 1}, "overdue"}, {dayCount{n: 1}, "calPlain"}} {
		mark, mi := u.countMark(m.c)
		if need := wd(wds.T(m.word)) + 2; lx > x && lx+need > x+w {
			lx, ly = x, ly+1
		}
		if ly >= y+room || ly > yy+1 {
			break
		}
		g.Text(lx, ly, mark, mi, look{At: bold})
		lx = g.Text(lx+2, ly, wds.T(m.word), p.Faint, look{}) + 2
	}
	return min(ly+1, y+room) - y
}

// dayList is the chosen day: its name, how it stands, and its lines in the
// order of the day.
func (u *ui) dayList(g *grid, x, y, w, h int, lines []dayLine) {
	if h < 1 {
		return
	}
	p, t, wds := u.p, u.words.T, u.words
	b, day := u.almanac(), u.theDay()
	typing, isToday := u.typing == "date", day.Equal(b.today)
	// The head names the day and counts it: done, open, overdue.
	c, rx := b.count(day), x+w
	for _, m := range []struct {
		n int
		c dayCount
	}{{c.late, dayCount{late: 1}}, {c.open, dayCount{open: 1}}, {c.done, dayCount{done: 1}}} {
		if m.n > 0 {
			mark, mi := u.countMark(m.c)
			rx -= wd(num(m.n)) + 2
			g.Text(rx, y, num(m.n)+" "+mark, mi, look{At: bold})
			rx -= 2
		}
	}
	head := capital(wds.FullDate(day.Unix()))
	switch say.DayOf(day.Unix(), b.today.Unix()) {
	case 0:
		head = t("today")
	case 1:
		head = t("tomorrow") + " · " + head
	}
	g.Text(x, y, cut(head, rx-x), p.Ink, look{At: bold})
	yy, limit := y+1+btoi(h >= 8), y+h-1 // the last row says how much did not fit
	if r := u.snap.Plan; r != nil && r.Read != nil && (day.Unix() < r.Read.From || day.Unix() >= r.Read.To) && yy < limit {
		form := "02/01/2006"
		g.Text(x, yy, cut(t("calFar", "a", time.Unix(r.Read.From, 0).Format(form), "b", time.Unix(r.Read.To-1, 0).Format(form)), w), p.Faint, look{})
		yy++
	}
	if len(lines) == 0 && yy < limit {
		if !isToday || len(b.days) > 0 {
			g.Text(x, yy, cut(t("calNone"), w), p.Mut, look{})
			return
		}
		g.Text(x, yy, cut(t("noDates"), w), p.Ink, look{At: bold})
		for i, s := range fold(t("noDatesHint"), w, 2) {
			if yy+1+i < limit {
				g.Text(x, yy+1+i, s, p.Mut, look{})
			}
		}
		return
	}
	// Today has more than its own lines, so each says its day: wide in a column,
	// narrow in a row of its own.
	labels := slices.ContainsFunc(lines, func(l dayLine) bool { return !l.day.Equal(day) })
	col := w >= 56
	dw := 0
	if labels && col {
		dw = 11
	}
	mx := x + dw + btoi(labels && !col)
	tx := mx + 8 + btoi(col)
	label := func(l *dayLine) string {
		if l.day.IsZero() {
			return t("noDay")
		}
		return u.dayWord(&model.Date{When: l.day.Unix()})
	}
	from := 0
	if rows := (limit - yy) / 2; u.sel > rows { // the list starts so that the chosen line is in it
		from = u.sel - rows
	}
	last, hidden := "", 0
	for i := from; i < len(lines); i++ {
		l := &lines[i]
		on, here := u.sel == i && !typing, l.day.Equal(b.today)
		rows := 1
		switch {
		case !on:
		case l.date != nil && l.state != itDone:
			rows = u.footRows(l.date, col)
		default:
			rows = 2
		}
		name := ""
		if labels {
			name = label(l)
		}
		if last != "" && name != last {
			yy++
		}
		need := rows + btoi(labels && !col && name != last)
		if yy+need > limit || hidden > 0 {
			hidden++
			continue
		}
		di, da := p.Mut, paint.Attr(0)
		switch {
		case here:
			di, da = p.Vio, bold
		case l.state == itLate:
			di = p.Bad
		}
		if labels && !col && name != last {
			s := name
			if !l.day.IsZero() && say.DayOf(l.day.Unix(), b.today.Unix()) == 1 {
				s = wds.DayWord(l.day.Unix(), b.today.Unix())
			}
			g.Text(x, yy, s, di, look{At: da})
			yy++
		}
		z := u.zone("date:"+num(i), func() {
			if u.sel == i {
				u.sel = -1
			} else {
				u.sel = i
			}
		})
		mark, mi, ma := u.lineMark(l)
		bg := color(0)
		if on {
			bg = p.Sel
		} else if u.hot(z) {
			bg = p.Raise
		}
		g.Fill(x-1, yy, w+2, rows, bg, z)
		if on {
			for j := range rows {
				g.Set(x-1, yy+j, "▎", mi, look{})
			}
		}
		u.markRow(g, x-1, yy, w+2, rows, l.key)
		if dw > 0 && name != last {
			g.Text(x, yy, cut(name, dw-1), di, look{At: da})
		}
		g.Text(mx, yy, mark, mi, look{At: ma})
		hm, hi := "  ·", p.Faint
		if l.timed {
			hm, hi = say.HM(l.at), p.Mut
			if here {
				hi = p.Ink
			}
		}
		g.Text(mx+2, yy, hm, hi, look{})
		ni, na := p.Faint, paint.Attr(0)
		switch {
		case l.state == itLate:
			ni = p.Bad
		case l.near:
			ni, na = p.You, bold
		case l.state == itOpen && l.date != nil && l.timed && here:
			ni = p.Vio
		}
		nw := 0
		if l.note != "" && (col || l.date != nil && (here || l.state == itDone) || l.state == itLate) && wd(l.note)+12 < x+w-tx {
			nw = wd(l.note) + 2
			g.Right(x+w, yy, l.note, ni, look{At: na})
		}
		ti, ta := p.Ink, paint.Attr(0)
		switch {
		case l.state == itDone || l.state == itPast || l.state == itMaybe || l.date != nil && l.date.From == "quota":
			ti = p.Mut
		case here:
			ta = bold
		}
		g.Text(tx, yy, cut(l.title, x+w-tx-nw), ti, look{At: ta})
		switch {
		case !on:
		case rows > 1 && l.date != nil && l.state != itDone:
			u.dateFoot(g, tx, yy, x+w, l.date, nw > 0, l.note, col)
		case rows > 1:
			u.lineFoot(g, tx, yy+1, x+w, l)
		}
		if u.on(arriving, l.key) {
			g.Fade(x-1, yy, w+2, rows, (1-u.part(arriving))*.9)
		}
		last = name
		yy += rows
	}
	if hidden > 0 {
		g.Text(tx, min(yy, limit), cut(t("moreDates", "n", num(hidden)), x+w-tx), p.Faint, look{})
	}
}

// lineFoot is the second row of a chosen line that is no open date: what it
// is, and the one thing to do with it.
func (u *ui) lineFoot(g *grid, x, y, end int, l *dayLine) {
	p, t := u.p, u.words.T
	key, word, do := "", "", func() {}
	switch {
	case l.ask != "":
		id := l.ask
		key, word, do = "⏎", t("kOpen"), func() { u.hop(id) }
	case l.date != nil:
		key, word, do = "/x", t("kUntick"), u.tickLine
	}
	text := l.foot
	if text == "" {
		text = l.note
	}
	if key == "" {
		g.Text(x, y, cut(text, end-x), p.Mut, look{})
		return
	}
	z := u.zone("dact", do)
	ink := p.Mut
	if u.hot(z) {
		ink = p.Ink
	}
	ax := end - wd(key+" "+word)
	g.Text(x, y, cut(text, ax-x-1), p.Mut, look{})
	ax = g.Text(ax, y, key, p.Key, look{At: bold, Zn: z})
	g.Text(ax, y, " "+word, ink, look{Zn: z})
}
