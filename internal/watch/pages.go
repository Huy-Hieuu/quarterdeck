package watch

import (
	"slices"
	"strings"

	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/paint"
	"github.com/Huy-Hieuu/quarterdeck/internal/plan"
	"github.com/Huy-Hieuu/quarterdeck/internal/say"
	"github.com/Huy-Hieuu/quarterdeck/internal/tty"
)

// page draws one of the pages in a panel of its own.
func (u *ui) page(g *grid, x, y, w, h int) {
	p, t := u.p, u.words.T
	titles := map[string]string{"quota": u.quotaTitle(), "week": t("week"), "dates": t("dates"), "work": t("ledger"), "tasks": t("tasksTitle"), "notes": t("notesName"), "fleet": t("fleet"), "closely": t("ringReadLong"), "back": t("backTitle", "t", u.words.When(u.since, u.now().Unix(), false)), "find": t("findTitle")}
	keys := map[string]string{"quota": "/q", "week": "/n", "dates": "/d", "work": "/l", "notes": "/i", "fleet": "/a", "tasks": "/t", "back": "/b", "find": "//"}
	z := u.zone("close", func() { u.toggle(u.view) })
	b := box{line: p.Vio, title: titles[u.view], key: keys[u.view], right: "esc " + strings.ToLower(t("close")), rightZone: z}
	switch u.view {
	case "quota":
		b.line = p.Done
	case "tasks", "fleet":
		b.line = p.Run
	case "closely":
		b.line = p.You
	}
	if u.narrow {
		b.right = "✕ " + strings.ToLower(t("close"))
	}
	if u.hot(z) {
		b.rightInk = p.Ink
	}
	// The pages of the team and its work are one place: each names the others
	// and the key that opens it, so that no key has to be known by heart.
	names := []string{t("fleet"), t("tasksName"), t("ledger"), t("week"), t("notesName")}
	var whole []string
	for i, name := range names {
		whole = append(whole, keys[family[i]]+" "+name)
	}
	kin := slices.Contains(family, u.view) && !u.narrow && w >= wd(strings.Join(whole, " · "))+22
	if kin {
		b.title, b.key = strings.Join(whole, " · "), ""
	}
	u.box(g, x, y, w, h, b)
	if kin {
		at := x + 3
		for i, name := range names {
			view := family[i]
			z := u.zone("kin:"+view, func() { u.toSection(view) })
			l, ink := look{Bg: p.Bg, Zn: z}, p.Mut
			switch {
			case view == u.view:
				l.At, ink = bold, p.Ink
			case u.hot(z):
				ink = p.Ink
			}
			at = g.Text(at, y, keys[view]+" ", p.Key, l)
			if at = g.Text(at, y, name, ink, l); i < len(names)-1 {
				at = g.Text(at, y, " · ", p.Faint, look{Bg: p.Bg})
			}
		}
	}
	if u.narrow {
		g.Zone(x+w-12, y, 12, 2, z)
	}
	room := h - 3
	if u.narrow || u.receiptHere() {
		room -= u.drawReceipt(g, x+1, y+h-3, w-2)
	}
	ix, iw := x+2, w-4
	if u.asksHere() && !u.askBeside && !(u.view == "dates" && u.typing == "date") { // the talk with the agent, at the foot
		n := u.askRows(iw, room)
		u.askPane(g, ix-1, y+2+room-n, iw+2, n, x+1, x+w-1)
		if room -= n; n > 1 {
			room--
		}
	}
	switch u.view {
	case "back", "find":
		u.foundPage(g, ix, y+2, iw, room)
	case "notes":
		u.notesPage(g, ix, y+2, iw, room)
	case "fleet":
		if u.withCrew() {
			u.crewPage(g, ix, y+2, iw, room)
			break
		}
		if len(u.snap.Agents) == 0 {
			g.Text(ix, y+2, cut(t("noFleet"), iw), p.Mut, look{})
			break
		}
		u.fleet(g, ix, y+2, iw, room)
	case "tasks":
		u.matesPage(g, ix, y+2, iw, room)
	case "closely":
		u.closelyPage(g, ix, y+2, iw, room)
	case "quota":
		if u.sessionsFail() {
			g.Text(ix, y+2, "✕", p.Bad, look{})
			g.Text(ix+2, y+2, cut(t("noSessions"), iw-2), p.Ink, look{})
			y, room = y+2, room-2
		}
		if u.withSessions() {
			u.accountsPage(g, ix, y+2, iw, room)
		} else if u.narrow {
			u.quotaColumn(g, ix, y+2, iw, room)
		} else {
			u.quotaPage(g, ix, y+2, iw, room)
		}
	case "week":
		u.weekPage(g, ix, y+2, iw, room)
	case "dates":
		u.datesPage(g, ix, y+2, iw, room)
	case "work":
		u.workPage(g, ix, y+2, iw, room)
	}
}

// notesPage lists what the agents told each other. Nothing on it can be picked.
func (u *ui) notesPage(g *grid, x, y, w, h int) {
	p := u.p
	list := []piece{u.text(u.words.T("notesWhy"), w, p.Mut, 0), gap(1)}
	for _, a := range u.notes() {
		list = append(list, piece{1, func(g *grid, y int) {
			name, _ := u.project(a)
			if a.Project == "" {
				name = a.Name
			}
			at := g.Text(1, y, cut(name, w/3), p.Mut, look{})
			at = g.Text(at, y, " · ", p.Faint, look{})
			g.Text(at, y, cut(a.Question, w+1-at), p.Faint, look{})
		}})
	}
	u.column(g, x, y, w, h, list)
}

// receiptHere reports whether the last receipt stands on the page of dates, next
// to the date it is about, and not above the open card.
func (u *ui) receiptHere() bool {
	return (u.view == "dates" || u.view == "quota") && u.done != nil && u.done.about == ""
}

// taken is how much of an account each slice of the last twelve hours took,
// 0 to 1, in n slices.
func taken(a *model.Account, n int) []float64 {
	out := make([]float64, n)
	if len(a.Past) == 0 {
		return out
	}
	last := -1
	for i, v := range a.Past {
		if v < 0 {
			continue
		}
		if last > v {
			out[i*n/len(a.Past)] += float64(last-v) / 8
		}
		last = v
	}
	for i := range out {
		out[i] = min(out[i], 1)
	}
	return out
}

// burn is how fast an account goes, measured on what was noted of it.
type burn struct {
	known bool  // two readings far enough apart say something
	over  int64 // the seconds it was measured over
	ends  int64 // when it is empty at this speed, 0 when it did not go down
}

const (
	pastSlot  = 600 // seconds between two readings of an account
	burnLeast = 3   // readings closer than these slots say nothing yet
)

// burnOf reads the speed of an account from its last hours: three of them,
// and more when so little went in those that the number would be a guess.
// What was before the last refill does not count.
func burnOf(a *model.Account, now int64) (b burn) {
	if !a.Known || a.NoLogin {
		return b
	}
	age, used := 0, 0
	prev := a.Left
	for i, n := len(a.Past)-1, len(a.Past); i >= 0; i-- {
		v := a.Past[i]
		if v < 0 {
			continue
		}
		if v < prev {
			break // it was filled after this
		}
		if n-1-i > 18 && used >= 2 {
			break // three hours said enough
		}
		age, used, prev = n-1-i, v-a.Left, v
	}
	if age < burnLeast {
		return b
	}
	b.known, b.over = true, int64(age)*pastSlot
	if used > 0 {
		b.ends = now + int64(float64(a.Left)/float64(used)*float64(b.over))
	}
	return b
}

// forecast says in a few words whether an account lasts until it is full again.
func (u *ui) forecast(a *model.Account) string {
	t, now := u.words.T, u.now().Unix()
	switch b := burnOf(a, now); {
	case a.Known && !a.NoLogin && a.Left <= 0:
		return t("burnOut")
	case b.ends > 0 && a.Refill > now && b.ends > a.Refill:
		if say.DayOf(a.Refill, now) == 0 {
			return t("lasts", "d", say.HM(a.Refill))
		}
		return t("lasts", "d", u.words.Weekday(a.Refill))
	case b.ends > 0 && (b.ends-now < 48*3600 || a.Low):
		return t("dryIn", "t", u.words.Span(b.ends-now))
	case a.Low:
		return t("dry")
	}
	return ""
}

// runsOut is the moment an account is empty at the speed of its last hours, 0
// when it is full again before that or when nobody can tell.
func runsOut(a *model.Account, now int64) int64 {
	b := burnOf(a, now)
	if a.Refill > now && b.ends > a.Refill {
		return 0
	}
	return b.ends
}

// estimate answers "how long does it last" in one sentence: the time that is
// left at the speed of the last hours, or what is missing to say it.
func (u *ui) estimate(a *model.Account) string {
	t, now := u.words.T, u.now().Unix()
	if !a.Known || a.NoLogin {
		return ""
	}
	switch b := burnOf(a, now); {
	case a.Left <= 0:
		return t("burnOut")
	case !b.known:
		return t("burnWait")
	case b.ends == 0:
		return t("burnNone", "h", u.words.Span(b.over))
	case a.Refill > now && b.ends > a.Refill: // it is full again before it is empty
		return t("burnLasts", "h", u.words.Span(b.over))
	default:
		return t("burnIn", "t", u.words.Span(b.ends-now), "h", u.words.Span(b.over))
	}
}

func (u *ui) quotaPage(g *grid, x, y, w, h int) {
	p, t, now := u.p, u.words.T, u.now().Unix()
	if len(u.snap.Accounts) == 0 {
		g.Text(x, y, cut(t("noQuota"), w), p.Mut, look{})
		return
	}
	var out []piece
	top, end, n := 0, 0, 0
	add := func(k piece) { out, n = append(out, k), n+k.rows }
	down, since := u.quotaDown()
	if down {
		s := t("sourceDown", "n", "quota")
		if since > 0 {
			s += " " + t("since", "t", u.words.When(since, now, false))
		}
		add(piece{2, func(g *grid, y int) {
			g.Text(1, y, "✕", p.Bad, look{})
			g.Text(3, y, cut(s, w-2), p.Ink, look{})
		}})
	}
	// The session, the week, and on the right how fast it went and whether it
	// lasts. The names of the columns stand once, above them.
	const aside = 17
	nw := u.accountNames(13) + 1
	cw := max(14, min(34, (w-nw-aside-6)/2))
	at := [2]int{1 + nw, 1 + nw + cw + 3}
	gx := at[1] + cw + 3
	add(piece{1, func(g *grid, y int) {
		for i, key := range []string{"session", "week"} {
			g.Text(at[i], y, t("limit:"+key), p.Mut, look{})
		}
		g.Text(gx, y, cut(t("lastHours", "n", "12"), 1+w-gx), p.Faint, look{})
	}})
	list := u.accounts(0)
	u.sel = min(u.sel, len(list)-1)
	for i := range list {
		a := &list[i]
		rows, limits := 3, say.Limits(a)
		switch {
		case a.NoLogin:
			rows = 0
		case limits[2] != nil:
			rows = 4
		}
		login := u.loginRows(a, w-nw, num(i))
		own := rows
		rows += len(login.lines)
		if u.sel == i {
			top, end = n, n+rows
		}
		add(piece{rows, func(g *grid, y int) {
			l := u.ground(g, y, w, rows, u.sel == i, true, "account:"+num(i), func() {
				if u.sel == i {
					u.sel = -1
				} else {
					u.sel = i
				}
			})
			u.markRow(g, 0, y, w+2, rows, a.Name)
			if len(login.lines) > 0 {
				login.draw(g, at[0], y+own, l)
				if a.Sign != nil && !waits(a) { // who is expected, before the page opens
					e := max(at[1], at[0]+wd(login.lines[0].text)+2)
					g.Text(e, y+own, cut(a.Sign.Email, gx-2-e), p.Mut, l)
				}
			}
			ink := p.Ink
			if a.NoLogin {
				ink = p.Mut
			}
			g.Text(1, y, cut(a.Name, nw-1), ink, look{At: bold})
			if !a.NoLogin {
				u.quotaRow(g, y, w, a, limits, at, gx, cw, down)
			}
		}})
		add(gap(1))
	}
	if u.sel >= 0 {
		u.keep(top, end, h)
	}
	u.column(g, x, y, w, h, out[:len(out)-1])
}

// quotaRow is what is left of an account, beside its name.
func (u *ui) quotaRow(g *grid, y, w int, a *model.Account, limits [3]*say.Limit, at [2]int, gx, cw int, down bool) {
	p, t, now := u.p, u.words.T, u.now().Unix()
	if down || !a.Known {
		u.meter(g, at[0], y, cw-5, 0, p.Line2, 0)
		g.Text(at[0]+cw-4, y, t("unknown"), p.Mut, look{})
	} else {
		for i, l := range limits[:2] {
			if l == nil {
				g.Text(at[i], y, "-", p.Faint, look{})
				continue
			}
			u.meter(g, at[i], y, cw-5, u.limitLeft(a, l), 0, 0)
			s, ink, strong := u.limitValue(a, l)
			g.Right(at[i]+cw, y, s, ink, look{At: strong})
			g.Text(at[i], y+1, cut(u.fullAgain(l, cw), cw), p.Mut, look{})
		}
		if l := limits[2]; l != nil {
			s, ink, strong := u.limitValue(a, l)
			g.Text(g.Text(at[0], y+3, t("limit:other")+" "+s, ink, look{At: strong}), y+3, "  "+u.fullAgain(l, cw), p.Mut, look{})
		}
		u.graph(g, gx, y, 14, 2, taken(a, 28), func(v float64) color { return p.Amount(1 - v) })
		ink, at := p.Ink, paint.Attr(0)
		if a.Low {
			ink, at = p.Bad, bold
		}
		g.Text(gx, y+2, cut(u.forecast(a), 1+w-gx), ink, look{At: at})
	}
	n, until := u.words.Saved(a, now, gx-2-at[0])
	ink, strong := u.resetInk(a)
	if a.Resets == 0 {
		ink = p.Faint
	}
	g.Text(at[0], y+2, cut(strings.TrimSpace(n+" "+until), gx-2-at[0]), ink, look{At: strong})
}

// fullAgain says when a limit is full again, in w cells when that is possible.
func (u *ui) fullAgain(l *say.Limit, w int) string {
	now := u.now().Unix()
	if l.Refill > now {
		if s := u.words.T("fullAgain") + " " + u.words.DateWord(l.Refill, now, true); wd(s) <= w {
			return s
		}
	}
	return u.words.Full(l, now)
}

func (u *ui) weekPage(g *grid, x, y, w, h int) {
	p, t := u.p, u.words.T
	end, wk := y+h, u.snap.Week
	if len(wk.Effect)+len(wk.Repeats)+len(wk.Frictions) == 0 {
		g.Text(x, y, cut(t("noWeek"), w), p.Mut, look{})
		return
	}
	if len(wk.Effect) > 0 {
		g.Text(x, y, cut(t("doneWeek"), w), p.Mut, look{})
		y += 2
		most, bw := 1, max(8, min(36, w-20))
		for _, e := range wk.Effect {
			most = max(most, e.Done)
		}
		for _, e := range wk.Effect {
			if y >= end-4 {
				break
			}
			g.Text(x, y, cut(e.Name, 10), p.Ink, look{})
			u.meter(g, x+11, y, bw, float64(e.Done)/float64(most)*100, paint.Mix(p.BRun, p.Run, .75), p.Line)
			g.Right(x+11+bw+4, y, num(e.Done), p.Ink, look{At: bold})
			if s := t("nStuck", "n", num(e.Blocked)); e.Blocked > 8 && 11+bw+6+wd(s) <= w {
				g.Text(x+11+bw+6, y, s, p.Bad, look{})
			}
			y++
		}
		y++
	}
	for _, part := range []struct {
		title string
		list  []model.Repeat
	}{{t("repeated"), wk.Repeats}, {t("frictions"), wk.Frictions}} {
		if len(part.list) == 0 || y+4 > end {
			continue
		}
		g.Text(x, y, cut(part.title, w), p.Mut, look{})
		y += 2
		for _, r := range part.list {
			if y+2 > end {
				break
			}
			n := t("nTimes", "n", num(r.Count))
			g.Text(x, y, cut(r.Name, w-wd(n)-2), p.Ink, look{At: bold})
			g.Right(x+w, y, n, p.Mut, look{})
			if r.Why != "" {
				g.Text(x, y+1, cut(strings.ToLower(t("because"))+" "+r.Why, w), p.Mut, look{})
				y++
			}
			y += 2
		}
	}
}

// ---- dates

// dates are those of the snapshot, with the ends of saved resets that matter.
func (u *ui) dates() []model.Date {
	if u.dated != nil {
		return u.dated
	}
	out := []model.Date{}
	if u.snap.Plan != nil {
		out = append(out, u.snap.Plan.Dates...)
	}
	for _, a := range u.snap.Accounts {
		if a.Use && a.Expires > u.now().Unix() {
			out = append(out, model.Date{ID: "quota/" + a.Name, When: a.Expires - 1, Title: u.words.T("useFirst", "n", a.Name), From: "quota"})
		}
	}
	plan.Sort(out)
	u.dated = out
	return out
}

func (u *ui) nextDate() *model.Date {
	now := u.now().Unix()
	for i, d := range u.dates() {
		if d.When != 0 && (d.Timed && d.When >= now || !d.Timed && say.DayOf(d.When, now) >= 0) {
			return &u.dates()[i]
		}
	}
	return nil
}

// dayWord names the day of a date in a few cells.
func (u *ui) dayWord(d *model.Date) string {
	w, now := u.words, u.now().Unix()
	if d.When == 0 {
		return w.T("noDay")
	}
	switch say.DayOf(d.When, now) {
	case 0:
		return w.T("today")
	case 1:
		return w.T("tomorrow")
	}
	if w.Lang == "vi" {
		return w.Weekday(d.When) + " " + w.DayMonth(d.When)
	}
	return w.DayMonth(d.When)
}

// left is the time until a date of today or this night.
func (u *ui) left(d *model.Date) string {
	if d.When == 0 || !d.Timed {
		return ""
	}
	switch s := d.When - u.now().Unix(); {
	case s < 0:
		return u.words.T("passed")
	case s < 86400:
		return u.words.T("inTime", "t", u.words.Span(s))
	}
	return ""
}

func (u *ui) near(d *model.Date) bool {
	s := d.When - u.now().Unix()
	return d.Timed && s >= 0 && s < 3600
}

// markOf says whose date it is.
func (u *ui) markOf(d *model.Date) (string, color) {
	switch {
	case d.Tentative:
		return "◌", u.p.Faint
	case d.From == "quota":
		return u.sign.full, u.p.You
	case d.Yours:
		return "●", u.p.Vio
	}
	return "●", u.p.Run
}

// strip is the next seven days in one look: which of them are busy.
func (u *ui) strip(g *grid, x, y, w int, list []model.Date) {
	p, now := u.p, u.now()
	cw := min(11, w/7)
	for k := range 7 {
		day := now.AddDate(0, 0, k)
		var mine []int
		for i, d := range list {
			if d.When != 0 && say.DayOf(d.When, now.Unix()) == k {
				mine = append(mine, i)
			}
		}
		z := u.zone("day:"+num(k), func() {
			if len(mine) > 0 {
				u.sel = mine[0]
			}
		})
		bg := color(0)
		on := false
		for _, i := range mine {
			on = on || i == u.sel
		}
		if k == 0 {
			bg = p.Sel
		} else if on || u.hot(z) && len(mine) > 0 {
			bg = p.Raise
		}
		cx := x + k*cw
		g.Fill(cx, y, cw-1, 2, bg, z)
		word, ink, at := u.words.Weekday(day.Unix()), p.Faint, paint.Attr(0)
		if len(mine) > 0 {
			ink = p.Mut
		}
		if k == 0 {
			ink, at = p.Vio, bold
			if cw >= 9 {
				word = u.words.T("today")
			}
		}
		g.Text(cx+1, y, word, ink, look{At: at})
		ink, at = p.Faint, 0
		if k == 0 || len(mine) > 0 {
			ink = p.Ink
		}
		if len(mine) > 0 {
			at = bold
		}
		g.Text(cx+1, y+1, day.Format("02"), ink, look{At: at})
		for j, i := range mine[:min(len(mine), max(0, cw-5))] {
			mark, c := u.markOf(&list[i])
			g.Set(cx+4+j, y+1, mark, c, look{})
		}
	}
}

func (u *ui) datesPage(g *grid, x, y, w, h int) {
	p, t, now := u.p, u.words.T, u.now()
	typing, list := u.typing == "date", u.dates()
	fh := 1
	if u.narrow && !u.short {
		fh = 3
	}
	if u.opt.Agent != nil && !typing {
		fh = 0
	}
	fy := y + h - fh
	// Wide: the day is a column. Narrow: it is a row of its own, so the title
	// keeps the width.
	col := w >= 60
	dw, clock := 0, 9
	if col {
		dw = 11
	}
	tx := x + dw + clock
	yy, bottom := y, fy-2
	switch {
	case len(list) == 0:
		g.Text(x, yy, t("noDates"), p.Ink, look{At: bold})
		for i, s := range fold(t("noDatesHint"), w, 2) {
			g.Text(x, yy+1+i, s, p.Mut, look{})
		}
	case h >= 20:
		u.strip(g, x, yy, w, list)
		yy += 3
	}
	u.sel = min(u.sel, len(list)-1)
	// The list starts so that the chosen row is in it.
	from := 0
	if rows := (bottom - yy) / 2; u.sel > rows {
		from = u.sel - rows
	}
	last, hidden := "", 0
	for i := from; i < len(list); i++ {
		d := &list[i]
		day, on := u.dayWord(d), u.sel == i && !typing
		today := d.When != 0 && say.DayOf(d.When, now.Unix()) == 0
		rows := 1
		if on {
			rows = u.footRows(d, col)
		}
		if last != "" && day != last {
			yy++
		}
		need := rows
		if !col && day != last {
			need++
		}
		if yy+need > bottom || hidden > 0 {
			hidden++
			continue
		}
		di, da := p.Mut, paint.Attr(0)
		if today {
			di, da = p.Vio, bold
		}
		if !col && day != last {
			s := day
			if d.When != 0 && say.DayOf(d.When, now.Unix()) == 1 {
				s = u.words.DayWord(d.When, now.Unix())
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
		mark, mi := u.markOf(d)
		bg := color(0)
		if on {
			bg = p.Sel
		} else if u.hot(z) {
			bg = p.Raise
		}
		g.Fill(x-1, yy, w+2, rows, bg, z)
		if on {
			edge := mi
			if d.Tentative {
				edge = p.Mut
			}
			for j := range rows {
				g.Set(x-1, yy+j, "▎", edge, look{})
			}
		}
		u.markRow(g, x-1, yy, w+2, rows, d.ID)
		if col && day != last {
			g.Text(x, yy, day, di, look{At: da})
		}
		mx := x + dw + 1
		if col {
			mx--
		}
		g.Text(mx, yy, mark, mi, look{})
		hm, hi := "  ·", p.Faint
		if d.Timed {
			hm, hi = say.HM(d.When), p.Mut
			if today {
				hi = p.Ink
			}
		}
		g.Text(mx+2, yy, hm, hi, look{})
		left := u.left(d)
		note, ni, na := left, p.Vio, paint.Attr(0)
		switch {
		case d.Tentative:
			note, ni = t("tentative"), p.Faint
		case d.From == "quota":
			note, ni = t("byQuota"), p.Faint
		case u.near(d):
			ni, na = p.You, bold
		}
		nw := 0
		if note != "" && (col || today) {
			nw = wd(note) + 2
			g.Right(x+w, yy, note, ni, look{At: na})
		}
		ti, ta := p.Ink, paint.Attr(0)
		if d.Tentative || d.From == "quota" {
			ti = p.Mut
		} else if today {
			ta = bold
		}
		g.Text(tx, yy, cut(d.Title, w-dw-clock-nw), ti, look{At: ta})
		if on {
			u.dateFoot(g, tx, yy, x+w, d, nw > 0, note, col)
		}
		if u.on(arriving, d.ID) {
			g.Fade(x-1, yy, w+2, rows, (1-u.part(arriving))*.9)
		}
		last = day
		yy += rows
	}
	if hidden > 0 {
		g.Text(tx, min(yy, bottom), cut(t("moreDates", "n", num(hidden)), w-dw-clock), p.Faint, look{})
	}
	switch text := u.field.String(); {
	case typing && text != "": // what the line becomes, before Enter
		l := plan.Parse(text, now, u.words.Lang)
		xx := g.Text(x, fy-1, u.sign.arrow+" ", p.Faint, look{})
		if l.When.IsZero() {
			g.Text(xx, fy-1, cut(t("noDayYet"), w-2), p.Mut, look{})
			break
		}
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
	case len(list) > 0 && h >= 20 && hidden == 0: // what the marks mean
		lx := x
		for _, m := range []struct {
			d    model.Date
			word string
		}{{model.Date{Yours: true}, "byYou"}, {model.Date{}, "byAgent"}, {model.Date{From: "quota"}, "byQuota"}, {model.Date{Tentative: true}, "tentative"}} {
			mark, ink := u.markOf(&m.d)
			if lx+wd(t(m.word))+2 > x+w {
				break
			}
			g.Text(lx, fy-1, mark, ink, look{})
			lx = g.Text(lx+2, fy-1, t(m.word), p.Faint, look{}) + 2
			if col {
				lx++
			}
		}
	}
	if u.opt.Agent != nil && !typing { // the box of the agent stands here; "/+" opens the line
		return
	}
	bg, base := p.Panel, p.Bg
	u.input(g, x, fy, w, input{zone: "dfield", start: func() { u.writeDate(nil) }, hint: t("dateHint"), key: "/+", enter: "⏎ " + t("toSave"),
		on: typing, bg: bg, base: base, pad: fh == 3})
}

// footRows is the height of the chosen date.
func (u *ui) footRows(d *model.Date, col bool) int {
	switch {
	case d.From == "quota" || col && !u.narrow:
		return 2
	case u.narrow:
		return 4
	}
	return 3
}

// dateFoot is the second row of the chosen date: who, what to prepare, and the
// two things to do with it.
func (u *ui) dateFoot(g *grid, x, y, end int, d *model.Date, noted bool, note string, col bool) {
	p, t := u.p, u.words.T
	prep := d.Prep
	if prep != "" {
		prep = t("prep") + ": " + prep
	}
	var bits []string
	for _, s := range []string{d.Who, prep, d.Act} {
		if s != "" {
			bits = append(bits, s)
		}
	}
	if !noted && note != "" {
		bits = append(bits, note)
	}
	if bits == nil {
		switch {
		case d.From == "quota":
			bits = []string{t("ownDate")}
		case d.Yours:
			bits = []string{t("byYou")}
		default:
			bits = []string{t("byAgent")}
		}
	}
	text := strings.Join(bits, " · ")
	if d.From == "quota" { // it goes away by itself
		g.Text(x, y+1, cut(text, end-x), p.Mut, look{})
		return
	}
	id := d.ID
	done := u.zone("ddone", func() { u.endDate(id) })
	edit := u.zone("dedit", func() { u.writeDate(d) })
	if u.narrow { // two targets, two cells high
		g.Text(x, y+1, cut(text, end-x), p.Mut, look{})
		for _, b := range []struct {
			word string
			z    paint.Zone
			at   paint.Attr
		}{{capital(t("done")), done, bold}, {t("edit"), edit, 0}} {
			n := wd(b.word) + 2
			for k := range n {
				if !p.Flat {
					g.Set(x+k, y+2, "▄", p.Clip, look{Zn: b.z})
				}
			}
			g.Text(x, y+3, " "+b.word+" ", p.Ink, look{Bg: p.Clip, At: b.at, Zn: b.z})
			g.Zone(x, y+2, n, 2, b.z)
			x += n + 2
		}
		return
	}
	ink := func(z paint.Zone, c color) color {
		if u.hot(z) {
			return p.Ink
		}
		return c
	}
	if !col { // the words keep a row of their own
		g.Text(x, y+1, cut(text, end-x), p.Mut, look{})
		text, y = "", y+1
	}
	ax := end - wd("⏎ "+t("done")+"   / "+strings.ToLower(t("edit")))
	g.Text(x, y+1, cut(text, ax-x-1), p.Mut, look{})
	ax = g.Text(ax, y+1, "⏎", ink(done, p.Key), look{At: bold, Zn: done})
	ax = g.Text(ax, y+1, " "+t("done"), ink(done, p.Mut), look{Zn: done}) + 3
	ax = g.Text(ax, y+1, "/", ink(edit, p.Key), look{At: bold, Zn: edit})
	g.Text(ax, y+1, " "+strings.ToLower(t("edit")), ink(edit, p.Mut), look{Zn: edit})
}

// ---- the ledger

const oldCheck = 30 * 60 // seconds after which a check of the work counts as old

// row is one line of the ledger.
type row struct {
	state, title, right, under string
	stale                      int64 // when it was looked at last, if that is long ago
	bad                        bool
	ask                        *model.Ask
	link                       string
	fold                       bool // it opens the decisions that are not shown
}

var ledger = []struct{ state, title string }{{"you", "gYou"}, {"stuck", "gStuck"}, {"running", "gRun"}, {"others", "gOthers"}, {"planned", "gPlan"}, {"done", "gDone"}}

func (u *ui) groupMark(state string) (string, color) {
	p := u.p
	switch state {
	case "you":
		return "◆", p.You
	case "stuck":
		return "✕", p.Bad
	case "running":
		return "●", p.Run
	case "others":
		return "○", p.Vio
	case "planned":
		return "·", p.Faint
	}
	return "✓", p.Done
}

// rows are the whole ledger. What waits for the person is not a second list:
// it is the open decisions themselves, so the two can never disagree.
func (u *ui) rows() (out []row) {
	t, w, now := u.words.T, u.words, u.now().Unix()
	open := u.open()
	for _, a := range open {
		if u.dueOf(a) != nil || a.Work {
			continue
		}
		name, _ := u.project(a)
		r := row{state: "you", title: name + " · " + a.Question, under: t("asks", "a", a.Agent), bad: u.isStuck(a), ask: a}
		if s := u.age(a); s != "" {
			r.right = t("waitsAge", "t", s)
		}
		out = append(out, r)
	}
	var work []model.Job
	file := false
	if u.snap.Plan != nil {
		work, file = u.snap.Plan.Work, u.snap.Plan.File
	}
	checked := int64(0)
	if file {
		checked = u.snap.Plan.Checked
	}
	for _, g := range ledger {
		if g.state == "stuck" {
			for _, k := range u.stuck() {
				r := row{state: "stuck", title: k.Name, right: k.Agent, under: k.Now}
				if k.Label != "" {
					r.right += " · " + k.Label
				}
				if len(k.Links) > 0 {
					r.link = k.Links[0].URL
				}
				out = append(out, r)
			}
			continue
		}
		if g.state == "running" && !file { // without a work file: what the agents say
			for _, k := range u.snap.Tasks {
				if k.State != model.Run {
					continue
				}
				r := row{state: "running", title: k.Name, right: k.Agent, under: k.Now}
				if k.Step >= 0 && k.Step < len(w.Steps) {
					r.right += " · " + w.Steps[k.Step]
				}
				if k.Why != "" {
					r.under = t("forWhat") + " " + k.Why
				}
				out = append(out, r)
			}
		}
		for i := range work {
			j := &work[i]
			state, ask, word, ok := u.standing(j, open)
			if !ok || state != g.state {
				continue
			}
			r := row{state: g.state, title: j.Title, ask: ask}
			at := j.Checked
			if at == 0 {
				at = checked
			}
			if at > 0 && now-at > oldCheck && g.state != "done" {
				r.stale = at
			}
			parts := []string{}
			for _, s := range []string{j.Group, j.Waits, j.Act} {
				if s != "" {
					parts = append(parts, s)
				}
			}
			r.under = strings.Join(parts, " · ")
			switch g.state {
			case "you", "running":
				r.right = j.Group
			case "others":
				r.right = j.Group
				if j.Waits != "" {
					r.right = j.Waits
				}
				if j.At > 0 {
					r.right = cut(r.right, 18) + " · " + t("since", "t", w.DayMonth(j.At))
				}
				if word != "" {
					r.right = u.inSmall(word)
				}
			case "planned":
				r.right = strings.ToLower(t("noDay"))
				if j.When > 0 {
					r.right = u.words.DayMonth(j.When)
				}
			case "done":
				if j.At > 0 {
					r.right = w.DateWord(j.At, now, false)
					if say.DayOf(j.At, now) == 0 {
						r.right = u.inSentence(t("today")) + " " + say.HM(j.At)
					} else if say.DayOf(j.At, now) < 0 {
						r.right = w.DayMonth(j.At)
					}
				}
				if j.Proof != nil {
					r.right, r.link = strings.TrimSpace(r.right+" ↗"), j.Proof.URL
				}
			}
			out = append(out, r)
		}
		if g.state == "you" {
			if n := u.folded(); n > 0 || u.all {
				r := row{state: "you", title: u.foldedWords(n), fold: true}
				if u.all {
					r.title = t("foldAgain")
				}
				out = append(out, r)
			}
		}
	}
	return out
}

// stuck are the tasks that cannot go on.
func (u *ui) stuck() (out []*model.Task) {
	for i := range u.snap.Tasks {
		if k := &u.snap.Tasks[i]; k.State == model.Bad {
			out = append(out, k)
		}
	}
	return out
}

// tally counts the rows of each state, and those nobody looked at for long.
func (u *ui) tally() (n map[string]int, stale int) {
	n = map[string]int{}
	for _, r := range u.rows() {
		if r.fold { // its own row says how many
			continue
		}
		n[r.state]++
		if r.stale > 0 {
			stale++
		}
	}
	return n, stale
}

func (u *ui) evening() bool {
	if u.now().Hour() < 18 || len(u.open()) > 0 || len(u.stuck()) > 0 {
		return false
	}
	for _, a := range u.snap.Agents {
		if a.State == model.Run {
			return false
		}
	}
	return u.doneToday() > 0
}

func (u *ui) doneToday() (n int) {
	if u.snap.Plan == nil {
		return 0
	}
	for _, j := range u.snap.Plan.Work {
		if j.State == "done" && j.At > 0 && say.DayOf(j.At, u.now().Unix()) == 0 {
			n++
		}
	}
	return n
}

func (u *ui) eveningWords() []string {
	n, _ := u.tally()
	t, now := u.words.T, u.now().Unix()
	out := []string{t("doneToday", "n", num(u.doneToday()), "m", num(n["others"]))}
	for _, d := range u.dates() {
		if d.When != 0 && say.DayOf(d.When, now) == 1 {
			s := d.Title
			if d.Timed {
				s += ", " + say.HM(d.When)
			}
			return append(out, t("startsWith", "n", s))
		}
	}
	return append(out, t("freeDay"))
}

// openRow is Enter on a row of the ledger.
func (u *ui) openRow(r *row) {
	switch {
	case r.fold:
		u.all, u.down = !u.all, 0
		u.dated = nil
		u.arrange()
	case r.ask != nil:
		from := u.here()
		u.hop(r.ask.ID)
		if !u.narrow { // Esc goes back to this row, with the decision that was opened
			u.showOnly("")
			from.Cur, u.trail = "", []spot{from}
		}
	case r.link != "":
		u.browse(r.link)
	}
}

func (u *ui) workPage(g *grid, x, y, w, h int) {
	p, t, now := u.p, u.words.T, u.now().Unix()
	list := u.rows()
	n, _ := u.tally()
	d := paint.New(w+2, len(list)*2+30, p.Bg)
	yy := 0
	if u.evening() {
		d.Text(1, yy, t("inHand"), p.Ink, look{At: bold})
		for _, s := range u.eveningWords() {
			yy++
			d.Text(1, yy, cut(s, w), p.Mut, look{})
		}
		yy += 2
	}
	switch pl := u.snap.Plan; {
	case pl == nil || !pl.File:
		d.Text(1, yy, cut(t("noLedger"), w), p.Mut, look{})
	default:
		mark, ink, s := "●", p.Done, t("checkedAt", "t", u.words.When(pl.Checked, now, false), "ago", t("ago", "t", u.words.Span(now-pl.Checked)))
		if now-pl.Checked > oldCheck || pl.Checked == 0 {
			mark, ink = "◌", p.Mut
		}
		if pl.Checked == 0 {
			s = t("neverChecked")
		}
		d.Text(1, yy, mark, ink, look{})
		d.Text(3, yy, cut(s, w-2), p.Mut, look{})
	}
	yy += 2
	if h >= 16 { // the whole ledger in one row; the rows below are the proof
		cx := 1
		for _, gr := range ledger {
			label := ""
			if w >= 60 {
				label = " " + strings.ToLower(t(gr.title))
			}
			long := 4 + len(num(n[gr.state])) + wd(label)
			if n[gr.state] == 0 || cx+long > w+1 {
				continue
			}
			mark, ink := u.groupMark(gr.state)
			d.Fill(cx, yy, long, 1, p.Raise, 0)
			d.Text(cx+1, yy, mark, ink, look{})
			e := d.Text(cx+3, yy, num(n[gr.state]), p.Ink, look{At: bold})
			d.Text(e, yy, label+" ", p.Mut, look{})
			cx += long + 1
		}
		yy += 2
	}
	selTop, selEnd := -1, -1
	u.sel = min(u.sel, len(list)-1)
	at := 0
	for _, gr := range ledger {
		mark, ink := u.groupMark(gr.state)
		first := at
		for at < len(list) && list[at].state == gr.state {
			at++
		}
		if first == at && gr.state != "you" {
			continue
		}
		hi := ink
		if gr.state == "planned" {
			hi = p.Mut
		}
		c := num(n[gr.state])
		e := d.Text(1, yy, t(gr.title), hi, look{At: bold})
		for k := e + 1; k < w-wd(c); k++ {
			d.Set(k, yy, "─", p.Line, look{})
		}
		d.Right(w+1, yy, c, hi, look{At: bold})
		yy++
		if first == at {
			d.Text(3, yy, t("nothingHere"), p.Faint, look{})
			yy++
		}
		for i := first; i < at; i++ {
			r, on := &list[i], u.sel == i
			rows := 1
			if on && !r.fold {
				rows = 2
			}
			z := u.zone("work:"+num(i), func() {
				switch {
				case r.fold, r.ask != nil && u.sel == i:
					u.openRow(r)
				case u.sel == i:
					u.sel = -1
				default:
					u.sel = i
				}
			})
			bg := color(0)
			if on {
				bg = p.Sel
				selTop, selEnd = yy, yy+rows
			} else if u.hot(z) {
				bg = p.Raise
			}
			d.Fill(0, yy, w+2, rows, bg, z)
			if on {
				for j := range rows {
					d.Set(0, yy+j, "▎", hi, look{})
				}
			}
			u.markRow(d, 0, yy, w+2, rows, r.title)
			if r.fold {
				d.Text(3, yy, cut(r.title, w-3), p.Faint, look{})
				yy++
				continue
			}
			// An old check is drawn as old: no sign of its state, no colour, and
			// the time somebody looked last.
			m, mi, ti, ri, right := mark, ink, p.Ink, p.Mut, r.right
			switch {
			case r.stale > 0:
				m, mi, ti, ri, right = "◌", p.Mut, p.Mut, p.Ink, t("checked", "t", u.words.When(r.stale, now, false))
			case r.bad:
				m, mi = "✕", p.Bad
			case r.state == "done":
				ti = p.Mut
			case r.state == "planned":
				ri = p.Faint
			}
			right = cut(right, w*2/5)
			d.Text(1, yy, m, mi, look{})
			d.Text(3, yy, cut(r.title, w-4-wd(right)-1), ti, look{})
			d.Right(w+1, yy, right, ri, look{})
			if on {
				u.rowFoot(d, 3, yy+1, w-3, r)
			}
			yy += rows
		}
		yy++
	}
	all := yy - 1
	if selTop >= 0 {
		u.down = max(min(u.down, selTop), selEnd-h)
		if selTop < h && u.sel == 0 {
			u.down = 0
		}
	}
	u.down = max(0, min(u.down, all-h))
	g.Blit(d, x-1, y, u.down, min(h, all))
	u.thumb(g, x+w, y, h, all, u.down)
}

func (u *ui) rowFoot(d *grid, x, y, w int, r *row) {
	p, t := u.p, u.words.T
	switch {
	case r.link != "":
		z := u.zone("wlink", func() { u.openRow(r) })
		ink := p.Run
		if u.hot(z) {
			ink = p.Ink
		}
		d.Text(x, y, "↗ ", p.Run, look{Zn: z})
		d.Text(x+2, y, cut(shortURL(r.link), w-2), ink, look{At: under, Zn: z})
	case r.ask != nil:
		z := u.zone("wopen", func() { u.openRow(r) })
		word := "⏎ " + t("openCard")
		if u.narrow {
			word = capital(t("openCard")) + " ›"
		}
		ink := p.Key
		if u.hot(z) {
			ink = p.Ink
		}
		e := d.Text(x, y, cut(r.under+" · ", w-wd(word)), p.Mut, look{})
		d.Text(e, y, word, ink, look{At: bold, Zn: z})
	default:
		d.Text(x, y, cut(r.under, w), p.Mut, look{})
	}
}

// ---- the whole screen for one thing

// whole shows the picture alone, or without one the whole record.
func (u *ui) whole(g *grid) {
	a, p, t := u.current(), u.p, u.words.T
	if a == nil {
		u.view = ""
		u.phone(g)
		return
	}
	w := min(g.W-4, 88)
	if a.Flows() && u.view == "pic" {
		w = min(g.W-4, 110)
	}
	x := (g.W - w) / 2
	z := u.zone("picx", func() { u.show("") })
	b := u.frame(a)
	b.bg, b.rightInk, b.short, b.rightZone, b.lead, b.who = p.Bg, p.Mut, "", z, "", ""
	b.title, b.right = t("pic"), "v "+strings.ToLower(t("close"))
	if u.view == "read" {
		b.title = t("record")
	}
	b.title = capital(b.title)
	if u.narrow {
		b.right = "✕ " + strings.ToLower(t("close"))
	}
	u.box(g, x-2, 0, w+4, g.H, b)
	g.Zone(x+w-10, 0, 12, 2, z)
	y := 2
	for _, s := range fold(a.Question, w, 2) {
		g.Text(x, y, s, p.Ink, look{At: bold})
		y++
	}
	y++
	if u.view == "read" {
		var all []string
		for _, s := range u.story(a) {
			all = append(append(all, fold(s, w, 0)...), "")
		}
		before, after := u.context(a)
		for _, x := range append(append(before, after...), u.told(a, 0)...) {
			if x.name != "" {
				all = append(all, x.name)
			}
			for _, s := range x.said {
				all = append(all, fold(s, w, 0)...)
			}
			all = append(all, "")
		}
		for i, o := range a.Options {
			all = append(all, fold(num(i+1)+" "+o.Label, w, 0)...)
			for _, s := range []string{o.Detail, o.Why, o.Does, o.Gain, o.Lose, o.Undo} {
				if s != "" {
					all = append(all, fold(s, w, 0)...)
				}
			}
			all = append(all, "")
		}
		for _, l := range a.Links {
			all = append(all, cut("↗ "+shortURL(l.URL), w))
		}
		all = append(all, fold(a.Raw, w, 0)...)
		h := g.H - y - 2
		u.down = max(0, min(u.down, len(all)-h))
		for i, s := range all[u.down:min(len(all), u.down+max(h, 0))] {
			g.Text(x, y+i, s, p.Mut, look{})
		}
		u.thumb(g, x+w+1, y, h, len(all), u.down)
		return
	}
	seen := u.seenIn(a)
	if a.Flows() { // each choice as a lane of boxes, with the facts under them
		f := u.flowOf(a)
		f.tight = f.beside(w) == 0
		tight := f.tight
		list := []piece{{f.rows(w), func(d *grid, y int) {
			f.tight = tight
			f.draw(d, 1, y, w, seen, p.Bg)
		}}}
		if k, ok := u.facts(a, w, !f.tight); ok {
			list = append(list, gap(1), k)
		}
		u.column(g, x, y, w, g.H-y-4, list)
		u.optionChips(g, x, g.H-3, w, a.Options, seen, false)
		return
	}
	if sz := u.fit(a, w, g.H-y-5, false); sz.form != "short" {
		u.picture(g, a, seen, p.Bg).draw(x, y, w, a, sz)
	} else {
		pc := u.picture(g, a, seen, p.Bg)
		if n := pc.rows(w, "tall"); n > 0 && n <= g.H-y-4 {
			pc.draw(x, y, w, a, size{"tall", n + 1, true})
		}
	}
	u.optionChips(g, x, g.H-3, w, a.Options, seen, false)
}

func (u *ui) keysPage(g *grid) {
	p, t := u.p, u.words.T
	type row struct {
		keys, word string
		do         func() // what a tap on the row does
	}
	named := func(n string) func() { return func() { u.key(tty.Key{Name: n}) } }
	order := func(r rune) func() { return func() { u.command(r) } }
	// The keys stand in groups by where they work. A row without keys names a group.
	card := []row{{"", "hCard", nil}, {"1-9", "kPick", nil}, {"a-z", "kType", nil}, {"Tab", "kTry", named("tab")}, {"⏎", "kTake", nil},
		{"← →", "kCards", named("right")}, {"⌫  /z", "kUndo", order('z')}, {"PgDn PgUp", "kScroll", nil}, {"y  n", "kYesNo", nil},
		{"/v", "kPic", order('v')}, {"/0", "kLater", order('0')}, {"/c", "kFinalKey", order('c')}, {"/x", "kSkipKey", order('x')}, {"/w", "kRewriteKey", order('w')},
		{"/o", "kLink", order('o')}, {"/m", "kNew", order('m')}}
	if u.snap.Can.Forward {
		i := slices.IndexFunc(card, func(k row) bool { return k.word == "kFinalKey" })
		card = slices.Insert(card, i, row{"/h", "kAgain", order('h')})
	}
	var matter []row
	if len(u.matters()) > 0 {
		matter = []row{{"", "hMatter", nil}, {"1-9", "kAnswerKey", nil}, {"⏎", "kWhyKey", nil}, {".", "kRestKey", func() { u.typed(tty.Key{Rune: '.'}) }},
			{"/s", "kMatters", order('s')}, {"↑ ↓", "kRows", nil}, {"→  ←", "kInto", nil}, {"Esc", "kUp", nil},
			{"/p", "kPinKey", order('p')}, {"/y", "kCopyKey", order('y')}, {"/x", "kTickKey", order('x')}, {"/u", "kSeeAllKey", order('u')}}
	}
	places := []row{{"", "hPlaces", nil}, {"/a", "kWorkKey", order('a')}, {"/q", "quotaName", order('q')}, {"/d", "dates", order('d')}, {"/+  /e", "kAdd", order('+')},
		{"/b", "kBack", order('b')}, {"//", "kFind", order('/')}, {"/", "kLead", func() { u.lead = true }}}
	if u.view == "fleet" && u.withCrew() {
		places = slices.Insert(places, 2, row{"/k", "crewClearKey", order('k')})
	}
	if u.view == "quota" && u.snap.Can.Login {
		places = slices.Insert(places, 3, row{"/k", "loginKey", order('k')})
	}
	screen := []row{{"", "hScreen", nil}}
	if !u.narrow { // a phone has one width
		screen = append(screen, row{"/<  />", "kColumn", order('>')}, row{"/[  /]", "kFoldKey", order('[')}, row{"/|", "kUsual", order('|')})
	}
	screen = append(screen, row{"/f", "kFocusKey", order('f')}, row{"/g", "kTheme2", order('g')}, row{"/r", "kReload", order('r')}, row{"Esc", "kLeave", nil}, row{"Ctrl-C", "kQuit", named("ctrl-c")})
	groups := [][]row{card, matter, places, screen}
	if u.view == "matter" { // the keys of the page in sight come first
		groups[0], groups[1] = matter, card
	}

	// The box is as wide as its longest line, where the screen has the room.
	// On a narrower one the words take a second line: none is cut.
	const keysW = 13
	col, n := 0, 0
	for _, list := range groups {
		for _, k := range list {
			col = max(col, keysW+wd(t(k.word))+3)
		}
		n += len(list) + btoi(len(list) > 0)
	}
	cols := 1
	if !u.narrow {
		cols = max(1, min(3, (g.W-4)/min(col, 46)))
		if n+3 <= g.H-2 && g.W < 140 { // one column is enough
			cols = 1
		}
	}
	cw := min(col, (g.W-4)/cols)
	type put struct {
		row
		lines []string
	}
	var all []put
	total := 0
	for _, list := range groups {
		for _, k := range list {
			r := put{row: k, lines: fold(small(t(k.word)), max(8, cw-keysW-2), 2)}
			if k.keys == "" {
				r.lines = []string{t(k.word)}
			}
			all = append(all, r)
			total += len(r.lines) + btoi(k.keys == "")
		}
	}
	high := (total + cols - 1) / cols
	// Fill the columns: a group name never stands last in one.
	type spot struct{ c, y int }
	at := make([]spot, len(all))
	c, yy, tallest := 0, 0, 0
	for i, r := range all {
		head := r.keys == ""
		need := len(r.lines)
		if head {
			need += 2 + btoi(yy > 0)
		}
		if c < cols-1 && yy > 0 && yy+need > high+btoi(head) {
			c, yy = c+1, 0
		}
		if head && yy > 0 {
			yy++
		}
		at[i] = spot{c, yy}
		yy += len(r.lines)
		tallest = max(tallest, yy)
	}
	w, h := min(g.W-2, cols*cw+2), min(g.H, tallest+4)
	x, y := (g.W-w)/2, max(0, (g.H-h)/2)
	room := h - 4
	u.helpAt = max(0, min(u.helpAt, tallest-room))
	z := u.zone("shut", func() { u.help = false })
	g.Soften(0, 0, g.W, g.H, .6)
	g.Fill(0, y, g.W, h, p.Bg, z) // nothing of what is behind stands beside the box
	g.Fill(x, y, w, h, p.Panel, z)
	g.Zone(0, 0, g.W, g.H, z)
	b := box{bg: p.Panel, line: p.BVio, title: capital(t("kKeys")), right: t("kMouse"), short: t("kTouch"), rightInk: p.Faint}
	u.box(g, x, y, w, h, b)
	for i, k := range all {
		x, row := x+1+at[i].c*cw, at[i].y-u.helpAt
		if row < 0 || row+len(k.lines) > room {
			continue
		}
		if k.keys == "" {
			g.Text(x+2, y+2+row, cut(k.lines[0], cw-3), p.Ink, look{At: bold, Bg: p.Panel})
			continue
		}
		ink := p.Mut
		if k.do != nil {
			z := u.zone("key:"+k.word, func() {
				u.help = false
				k.do()
			})
			g.Zone(x, y+2+row, cw-1, len(k.lines), z)
			if u.hot(z) {
				ink = p.Ink
			}
		}
		g.Text(x+2, y+2+row, k.keys, p.Key, look{At: bold, Bg: p.Panel})
		for j, s := range k.lines {
			g.Text(x+keysW, y+2+row+j, s, ink, look{Bg: p.Panel})
		}
	}
	if tallest > room { // it goes on: the arrows move it
		g.Right(x+w-2, y+h-2, t("moreBelow")+"  ↑ ↓", p.Faint, look{Bg: p.Panel})
	}
	g.Row = -1
}
