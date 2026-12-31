package watch

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/agent"
	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/paint"
)

// The talk with the agent. Every section has one box, and the question goes
// out with what the section shows and the row that is chosen. The agent only
// ever proposes what cannot be taken back: a yes of the person runs it.

// asked is one question to the agent, and what came of it.
type asked struct {
	q, about string
	text     string       // the answer so far
	after    string       // what it said after the yes
	status   string       // what it looks at now
	act      *agent.Event // what it would do, when the person says yes
	did      string       // "", yes or no
	err      string
	stop     context.CancelFunc
}

const (
	asksKept   = 24      // questions of a section that stay
	answerMost = 8 << 10 // bytes of one answer
	talkGoes   = 6       // questions that go along with the next one
)

// askAgent sends a question about the section that is open. It reports whether
// the question left.
func (u *ui) askAgent(q string) bool {
	if u.opt.Agent == nil || u.snap == nil {
		return false
	}
	if u.running != nil {
		u.problem("busy")
		return false
	}
	sec, key := u.section(), u.askKey()
	screen, row := u.screenOf(sec)
	s := &asked{q: q}
	req := agent.Request{Section: sec, Screen: screen, Question: q, Lang: u.words.Lang, Now: u.now().Format(time.RFC3339)}
	if row != nil {
		s.about, req.Selected = row.Title, row
	}
	if p := u.proposal(); p != nil { // another question is a no
		p.did = "no"
	}
	old := u.asks[key]
	for _, x := range old[max(0, len(old)-talkGoes):] {
		req.Talk = append(req.Talk, agent.Said{Q: x.q, A: x.text})
	}
	if u.asks == nil {
		u.asks = map[string][]*asked{}
	}
	old = append(old, s)
	u.asks[key] = old[max(0, len(old)-asksKept):]
	delete(u.drafts, "§"+key)
	u.run(s, req)
	return true
}

// run starts the agent for s. What it says comes back into the loop.
func (u *ui) run(s *asked, req agent.Request) {
	ctx, stop := context.WithCancel(u.ctx)
	s.stop, s.status = stop, ""
	u.running = s
	u.play(asking, "")
	a := u.opt.Agent
	go func() {
		err := a.Run(ctx, req, func(e agent.Event) { u.later(func() { u.heard(s, e) }) })
		stopped := ctx.Err() != nil
		stop()
		u.later(func() { u.ended(s, err, stopped) })
	}()
}

func (u *ui) heard(s *asked, e agent.Event) {
	if u.running != s {
		return
	}
	switch e.Type {
	case agent.Text:
		switch {
		case len(s.text)+len(s.after) >= answerMost:
		case s.did == "yes":
			s.after += e.Text
		default:
			s.text += e.Text
		}
	case agent.Status:
		s.status = cell.Clean(e.Text)
	case agent.Action:
		if e.Say = cell.Clean(e.Say); e.Say != "" && len(e.Do) > 0 && s.did == "" {
			s.act = &e
		}
	case agent.Moves:
		if e.Move != nil && s.did == "" {
			u.proposeMove(s, e.Move)
		}
	case agent.Clears:
		if s.did == "" {
			u.proposeClear(s, e.Tasks)
		}
	case agent.Refresh:
		u.changed(e.Section, e.Mark)
	case agent.Failed:
		s.err = cell.Clean(e.Text)
	}
}

func (u *ui) ended(s *asked, err error, stopped bool) {
	if u.running == s {
		u.running = nil
		u.stop(asking)
	}
	s.status, s.stop = "", nil
	t := u.words.T
	switch {
	case stopped && !errors.Is(err, agent.ErrTimeout):
		if s.text == "" && s.err == "" {
			s.err = t("askStopped")
		}
	case errors.Is(err, agent.ErrMissing):
		s.err = t("askMissing")
	case errors.Is(err, agent.ErrTimeout):
		s.err = t("askSlow")
	case err != nil && s.err == "":
		s.err = t("askFailed")
		if _, why, ok := strings.Cut(err.Error(), ": "); ok {
			s.err += " " + cell.Clean(strings.ToValidUTF8(why, ""))
		}
	case s.text == "" && s.act == nil && s.err == "" && s.did == "":
		s.err = t("askNothing")
	}
}

func (u *ui) stopAsking() {
	if s := u.running; s != nil && s.stop != nil {
		s.stop()
	}
}

// proposal is what the agent would do in this section and waits for a yes.
func (u *ui) proposal() *asked {
	if u.running != nil || u.boxKey() != "§"+u.askKey() {
		return nil
	}
	if list := u.asks[u.askKey()]; len(list) > 0 {
		if s := list[len(list)-1]; s.act != nil && s.did == "" {
			return s
		}
	}
	return nil
}

// confirm answers the proposal. After a yes the same action goes back to the
// agent, as it was proposed.
func (u *ui) confirm(yes bool) {
	s := u.proposal()
	if s == nil {
		return
	}
	if !yes {
		s.did = "no"
		return
	}
	s.did = "yes"
	u.run(s, agent.Request{Section: u.section(), Do: s.act.Do, Lang: u.words.Lang, Now: u.now().Format(time.RFC3339)})
}

// changed reads everything again after the agent changed something, and marks
// the row it names until the person has seen it.
func (u *ui) changed(section, mark string) {
	mark = cell.Clean(mark)
	u.marked = mark
	if u.link == nil {
		return
	}
	go func() { // the sources are read again; the program itself stays as it is
		u.link.post(u.ctx, "reload", nil, nil)
		u.later(func() {
			if u.marked == mark && mark != "" { // the row is on the screen now: its mark fades
				u.marked = ""
				u.play(marking, mark)
			}
		})
	}()
}

// toMarked keeps the chosen row on what the agent changed, wherever it stands
// in the new snapshot.
func (u *ui) toMarked() {
	key := u.marked
	if m, ok := u.moves[marking]; ok && key == "" {
		key = m.about
	}
	if key == "" {
		return
	}
	switch u.view {
	case "quota":
		for i, a := range u.accounts(0) {
			if a.Name == key {
				u.sel = i
			}
		}
	case "dates":
		for _, d := range u.dates() {
			if d.ID == key {
				u.toDate(d)
			}
		}
	case "work":
		for i, r := range u.rows() {
			if r.title == key {
				u.sel = i
			}
		}
	case "tasks":
		find := func() bool {
			for i, r := range u.mates().rows {
				if r.key == key && r.whole() {
					u.sel = i
					return true
				}
			}
			return false
		}
		if find() {
			break
		}
		for _, r := range u.mates().all { // it is folded away: its mate opens
			if r.key == key {
				u.mateOpen, u.mated, u.down = r.mate, nil, 0
				find()
				break
			}
		}
	case "fleet":
		if u.withCrew() {
			u.toCrew(key)
			break
		}
		for i, a := range u.snap.Agents {
			if a.Name == key {
				u.agent = i
			}
		}
	}
}

// isMarked reports a row the agent changed just now, and how far the mark has
// faded.
func (u *ui) isMarked(key string) (float64, bool) {
	if key == "" {
		return 0, false
	}
	if u.marked == key {
		return 0, true
	}
	if u.on(marking, key) {
		return u.part(marking), true
	}
	return 0, false
}

// markRow draws the ground of a changed row.
func (u *ui) markRow(g *grid, x, y, w, h int, key string) {
	part, ok := u.isMarked(key)
	if !ok {
		return
	}
	bg := paint.Mix(u.p.YouBg, u.p.Bg, ease(part))
	_, z := g.At(x+1, y)
	g.Fill(x, y, w, h, bg, z)
	for j := range h {
		g.Set(x, y+j, "▎", paint.Mix(u.p.You, u.p.Bg, ease(part)), look{Bg: bg})
	}
}

// ---- what the agent gets

func stamp(at int64) string {
	if at <= 0 {
		return ""
	}
	return time.Unix(at, 0).Format(time.RFC3339)
}

func rowState(s string) string {
	switch s {
	case model.Run, "running":
		return agent.Running
	case model.Bad, "stuck":
		return agent.Stuck
	case model.You:
		return agent.ForYou
	case model.Wait, "others":
		return agent.Waiting
	case model.Planned:
		return agent.Planned
	case model.Done:
		return agent.Finished
	}
	return agent.Idle
}

func limitRow(l *model.Limit) *agent.Limit {
	if l == nil {
		return nil
	}
	return &agent.Limit{Left: l.Left, FullAgain: stamp(l.Refill)}
}

func choices(a *model.Ask) (out []agent.Choice) {
	for _, o := range a.Options {
		out = append(out, agent.Choice{Label: o.Label, Recommended: o.Rec, Effect: o.Effect})
	}
	return out
}

// screenOf is what a section shows, and the row that is chosen in it.
func (u *ui) screenOf(sec string) (s agent.Screen, chosen *agent.Row) {
	s.Rows = []agent.Row{}
	pick := -1
	switch sec {
	case "matters":
		return u.matterScreen()
	case "quota":
		list := u.accounts(0)
		for i := range list {
			a := &list[i]
			r := agent.Row{Key: a.Name, ID: a.ID, Kind: "account", Title: a.Label(), Resets: a.Resets, ResetEnds: stamp(a.Expires), FullAgain: stamp(a.Refill), Forecast: u.forecast(a),
				Estimate: u.estimate(a), RunsOut: stamp(runsOut(a, u.now().Unix()))}
			if a.Known && !a.NoLogin {
				left := a.Left
				r.Left = &left
				r.Session, r.Week = limitRow(a.Session), limitRow(a.Week)
			}
			if a.NoLogin {
				r.Now = "login expired"
			}
			r.Default = a.Default
			s.Rows = append(s.Rows, r)
		}
		if pick = u.sel; pick >= len(list) { // the row of the sessions without a known account
			pick = -1
		}
		at := u.sessionAt()
		for i := range u.snap.Sessions {
			x := &u.snap.Sessions[i]
			if x == at {
				pick = len(s.Rows)
			}
			r := agent.Row{Key: x.ID, Kind: "session", Title: x.Name, State: agent.Idle, Mate: x.Mate, When: stamp(x.At)}
			if u.runs(x) {
				r.State = agent.Running
			}
			if a := u.accountBy(x.Account); a != nil {
				r.Account = a.Name
			}
			s.Rows = append(s.Rows, r)
		}
	case "team":
		for _, a := range u.snap.Agents {
			r := agent.Row{Key: a.Name, Kind: "mate", Title: a.Name, State: rowState(a.State)}
			if k := u.task(a.Task); k != nil {
				r.Now = strings.TrimSpace(k.Name + ": " + k.Now)
			}
			s.Rows = append(s.Rows, r)
		}
		for _, n := range u.snap.Quiet {
			s.Rows = append(s.Rows, agent.Row{Key: n, Kind: "mate", Title: n, State: agent.Idle})
		}
		pick = u.agent
		if u.withCrew() {
			s.Rows, pick = u.crewScreen(s.Rows)
		}
	case "tasks": // every piece of work, also what the page folds away
		at := u.mateRowAt()
		for _, r := range u.mates().all {
			if at != nil && at.whole() && at.key == r.key && at.mate == r.mate && at.part == r.part {
				pick = len(s.Rows)
			}
			s.Rows = append(s.Rows, agent.Row{Key: r.key, Kind: "task", Title: r.title, State: rowState(r.state), Mate: r.mate, Now: r.under, Waits: r.waits, Since: stamp(r.since), When: stamp(r.at), Link: r.link})
		}
	case "dates":
		l := u.chosenLine()
		for i, d := range u.dates() {
			r := agent.Row{Key: d.ID, Kind: "date", Title: d.Title, When: stamp(d.When), Who: d.Who, Now: d.Prep}
			if d.Yours {
				r.State = agent.ForYou
			}
			if l != nil && l.ticks() && l.key == d.ID { // the chosen line of the day, when it is a date
				pick = i
			}
			s.Rows = append(s.Rows, r)
		}
	case "work":
		for _, r := range u.rows() {
			if r.fold {
				s.Rows = append(s.Rows, agent.Row{Kind: "more"})
				continue
			}
			x := agent.Row{Key: r.title, Kind: "job", Title: r.title, State: rowState(r.state), Now: r.under, Link: r.link}
			if r.ask != nil && !r.ask.Unread {
				x.Context, x.Choices = r.ask.Context, choices(r.ask)
				x.Key, x.Kind, x.Mate = r.ask.ID, "decision", r.ask.Agent
			}
			s.Rows = append(s.Rows, x)
		}
		pick = u.sel
	default:
		for i, a := range u.open() {
			name, _ := u.project(a)
			r := agent.Row{Key: a.ID, Kind: "decision", Title: a.Question, State: agent.ForYou, Mate: a.Agent, Group: name, Now: a.What, Since: stamp(a.Since), Context: a.Context, Choices: choices(a)}
			if a.Unread {
				r.Kind, r.State, r.Now = "job", agent.Unread, strings.Join(a.Says, " ")
			}
			s.Rows = append(s.Rows, r)
			if a.ID == u.cur {
				pick = i
			}
		}
		if n := len(u.stuck()); n > 0 {
			s.Note = num(n) + " stuck"
		}
	}
	if pick >= 0 && pick < len(s.Rows) && s.Rows[pick].Kind != "more" {
		r := s.Rows[pick]
		chosen = &r
	}
	return s, chosen
}

// ---- how it looks

// askWidth is the room the talk takes beside a page, 0 when it stands at the
// foot of the page instead.
func (u *ui) askWidth(W int) int {
	if u.narrow || W < tabsFrom || !u.asksHere() && !u.rowsSay() {
		return 0
	}
	return max(38, min(W/3, 54))
}

// asksHere reports a page that has the box of the agent.
func (u *ui) asksHere() bool {
	switch u.view {
	case "fleet", "tasks", "quota", "dates", "work", "week", "notes", "matter":
		return u.opt.Agent != nil
	}
	return false
}

// askBox is the box of the agent in this section.
func (u *ui) askBox(p *paint.Theme) answerBox {
	t := u.words.T
	sec, key := u.section(), u.askKey()
	b := answerBox{zone: "askbox", start: func() { u.begin() }, name: t("askName"), hint: t("askHint:" + sec), text: newField(u.drafts["§"+key]),
		ink: p.Mut, bg: p.Panel, base: p.Bg}
	if u.typing == "pin" { // words of the person, kept on the matter
		b.name, b.hint = t("pinName"), t("pinHint")
		if m := u.matterBy(u.target); m != nil {
			b.name = t("pinTo", "n", cut(m.Title, max(30, u.midW-16)))
		}
		b.on, b.loud, b.ink, b.text = true, true, p.Key, u.field
		b.foot = []string{"⏎ " + t("kPin"), "Esc"}
		return b
	}
	if sec == "quota" && u.withSessions() && u.snap.Can.Switch {
		b.hint = t("askHint:accounts")
	}
	if sec == "team" && u.withCrew() {
		b.hint = t("askHint:crew")
	}
	_, row := u.screenOf(sec)
	if u.view == "matter" && u.matterBy(u.matter) == nil && row == nil { // all of them, not one
		b.hint = t("askHint:overview")
	}
	if b.hint == "askHint:"+sec {
		b.hint = t("askHint")
	}
	if row != nil {
		b.name = t("askAbout", "n", cut(row.Title, max(30, u.midW-16)))
	}
	switch {
	case u.typing == "ask" && u.target == key:
		b.on, b.loud, b.ink, b.text = true, true, p.Run, u.field
		b.foot = []string{"⏎ " + t("toSend"), "Esc"}
	case u.running != nil:
		b.foot = []string{"Esc " + t("askStop")}
	case u.proposal() != nil:
		b.ink = p.You
	}
	if u.narrow {
		b.foot = nil
	}
	return b
}

// askTalk is what was asked in this section, from top to bottom.
func (u *ui) askTalk(sec string, w int) (out []piece) {
	p, t := u.p, u.words.T
	most := w * 5 / 6
	if w < 50 {
		most = w - 2
	}
	rows := func(s string, w int, ink color) (out []line) {
		for _, para := range strings.Split(strings.TrimSpace(s), "\n") {
			for _, r := range fold(cell.Clean(para), w, 0) {
				out = append(out, line{text: r, ink: ink})
			}
		}
		return out
	}
	// quiet is a line outside the bubbles: its sign, and the words beside it.
	quiet := func(mark, s string, ink color, at paint.Attr) piece {
		in := wd(mark)
		if in > 0 {
			in++
		}
		list := fold(s, w-2-in, 6) // a proposal is read whole
		return piece{len(list), func(g *grid, y int) {
			g.Text(1, y, mark, ink, look{At: at})
			for i, r := range list {
				g.Text(1+in, y+i, r, ink, look{At: at})
			}
		}}
	}
	for _, s := range u.asks[sec] {
		mine := rows(s.q, most-4, p.Ink)
		if s.about != "" {
			mine = append(mine, line{text: cut("↳ "+s.about, most-4), ink: p.Mut})
		}
		out = append(out, u.bubble(mine, w, 0, true))
		if s.text != "" {
			out = append(out, u.bubble(rows(s.text, most-4, p.Ink), w, 0, false))
		}
		if a := s.act; a != nil {
			switch s.did {
			case "":
				out = append(out, quiet("▲", a.Say, p.You, bold), u.yesNo(w))
			case "yes":
				out = append(out, quiet("✓", a.Say, p.Mut, 0))
			default:
				out = append(out, quiet("·", a.Say+" · "+t("askNo"), p.Faint, 0))
			}
		}
		if s.after != "" {
			out = append(out, u.bubble(rows(s.after, most-4, p.Ink), w, 0, false))
		}
		switch {
		case u.running == s:
			dots := "···"
			if m, ok := u.moves[asking]; ok {
				dots = dots[:2*(1+int(u.now().Sub(m.at)/(300*time.Millisecond))%3)]
			}
			word := s.status
			if word == "" && s.text == "" {
				word = t("askThinks")
			}
			out = append(out, quiet("", strings.TrimSpace(word+" "+dots), p.Mut, 0))
		case s.err != "":
			out = append(out, quiet("✕", s.err, p.Bad, 0))
		}
		out = append(out, gap(1))
	}
	if n := len(out); n > 0 {
		out = out[:n-1]
	}
	return out
}

// yesNo are the two answers to a proposal.
func (u *ui) yesNo(w int) piece {
	p, t := u.p, u.words.T
	return piece{1, func(g *grid, y int) {
		x := 3
		for _, k := range []struct {
			key, word string
			yes       bool
		}{{"y", t("yes"), true}, {"n", t("no"), false}} {
			z := u.zone("confirm:"+k.key, func() { u.confirm(k.yes) })
			ink := p.Ink
			if u.hot(z) {
				ink = p.You
			}
			g.Zone(x-1, y, wd(k.word)+4, 1, z)
			x = g.Text(x, y, k.key, p.Key, look{At: bold, Zn: z}) + 1
			x = g.Text(x, y, k.word, ink, look{Zn: z}) + 3
		}
	}}
}

// askChips are questions that work in this section: a press asks one.
func (u *ui) askChips(sec string) []string {
	if sec == "team" && u.withCrew() {
		sec = "crew"
	}
	s := u.words.T("askChips:" + sec)
	if s == "" || s == "askChips:"+sec {
		return nil
	}
	return strings.Split(s, "|")
}

// askRows is how many rows the talk wants at the foot of a page that has room
// rows: the box, and what was asked above it.
func (u *ui) askRows(w, room int) int {
	if room < 8 {
		return min(room, 1)
	}
	b := u.askBox(u.p) // it may build the page, so before the colours are others
	defer u.inChat()()
	rows, _, _ := b.text.rows(w - 5)
	n := max(1, min(len(rows), boxGrows, room/4)) + 2
	talk := 0
	for _, k := range u.askTalk(u.askKey(), w) {
		talk += k.rows
	}
	if talk > 0 {
		talk = min(talk+2, max(room/2-n+1, 4)) // the line above it, and air above the box
	}
	return n + talk
}

// askPane draws the talk with the agent: the box at the bottom, and above it
// what was asked, the last words in sight. It has a ground of its own from
// column from to column to, with a line where the page ends.
func (u *ui) askPane(g *grid, x, y, w, h, from, to int) {
	if h < 1 || w < 16 {
		return
	}
	b := u.askBox(u.chatTheme())
	defer u.inChat()()
	p, sec, end := u.p, u.section(), y+h
	ground := func(top int, line bool) {
		if u.askBeside { // a column of its own
			top, line = y, false
		}
		g.Fill(from, top, to-from, end-top, p.Bg, 0)
		for i := from; line && i < to; i++ {
			g.Set(i, top, "─", p.Box, look{Bg: p.Bg})
		}
	}
	bottom := y + h
	if h < 5 && (h < 3 || u.view != "matter") { // the page of a matter is where one talks: its box is whole
		bottom--
		ground(bottom, false)
		u.input(g, x, bottom, w, b.line())
		return
	}
	rows, _, _ := b.text.rows(w - 5)
	n := max(1, min(len(rows), boxGrows, (h-3)/2))
	bottom -= n + 2
	list := u.askTalk(u.askKey(), w-2)
	room := bottom - y
	box := func(top int, line bool) {
		ground(top, line)
		b.draw(u, g, x, bottom, w, n)
	}
	if len(list) == 0 {
		chips := u.askChips(sec)
		if u.running != nil || len(b.text.text) > 0 {
			chips = nil
		}
		if room < len(chips)+1 {
			chips = nil
		}
		if len(chips) > 0 {
			box(bottom-len(chips)-1, true)
		} else {
			box(bottom, false)
		}
		if u.aboutTask() { // before the first question the pane says what the chosen row is about
			if room -= u.detail(g, x, y+1, w, room-len(chips)-3) + 1; room < len(chips)+1 {
				return
			}
		}
		for i, c := range chips { // one under the other, the last one next to the box
			z := u.zone("ask:"+num(i), func() { u.askAgent(c) })
			ink := p.Mut
			if u.hot(z) {
				ink = p.Ink
			}
			yy := bottom - len(chips) + i
			g.Zone(x+1, yy, w-2, 1, z)
			g.Text(x+2, yy, cut(c, w-4), ink, look{At: under, Zn: z})
		}
		return
	}
	total, line := 0, btoi(room > 2 && !u.askBeside)
	for _, k := range list {
		total += k.rows
	}
	if room -= line; room > 3 { // a row of air above the box
		room--
	}
	if room < 1 {
		box(bottom, false)
		return
	}
	for len(list) > 1 && total > room { // what is older goes, piece by piece: half a bubble says nothing
		total -= list[0].rows
		list = list[1:]
	}
	for len(list) > 1 && list[0].draw == nil {
		total -= list[0].rows
		list = list[1:]
	}
	d, yy := paint.New(w, room, p.Bg), min(0, room-total)
	if total < room {
		yy = room - total
	}
	skip := max(yy, 0)
	box(y+skip, line > 0)
	y += line
	for _, k := range list {
		if yy+k.rows > 0 && yy < room && k.draw != nil {
			k.draw(d, yy)
		}
		yy += k.rows
	}
	g.Blit(d, x, y+skip, skip, room-skip)
}
