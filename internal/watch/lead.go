package watch

import (
	"slices"
	"strings"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/tty"
)

// The box is always there: a letter is text at once, in every section. Only
// with an empty box a few characters are keys: the digits take a choice, "/"
// opens the commands, "?" the keys, the space bar turns the page. They are
// keys too after Esc left a box with words in it, until a letter goes on
// writing.

// slip is a digit that took a choice while it may have been the start of a
// message, as in "1 day more".
type slip struct {
	id   string
	at   time.Time
	text string
}

// rue is such a choice on its way back. What is typed meanwhile waits here
// and goes into the box of the card when it is open again.
type rue struct{ id, text string }

const (
	slipFor = afterMove + 100*time.Millisecond
	armFor  = 350 * time.Millisecond // a yes waits this long for a second letter
)

// fire gives the yes or the no that no letter followed.
func (u *ui) fire() {
	if r := u.armed; r != 0 {
		u.armed = 0
		yes := bare(r) == 'y'
		switch m := u.going; {
		case m != nil && m.sure && yes:
			u.moveNow()
		case m != nil && m.sure:
			u.moveBack()
		case u.wipe != nil && yes:
			u.clearNow()
		case u.wipe != nil:
			u.wipe, u.down = nil, 0
		default:
			u.confirm(yes)
		}
	}
}

// sections are the pages the arrow keys walk through, home first.
var sections = []string{"", "fleet", "tasks", "work", "quota", "dates"}

// family are the pages of the team and its work: one place, seen five ways.
// The list of commands has one line for it, and each page names the others.
var family = []string{"fleet", "tasks", "work", "week", "notes"}

// habits are the keys that go straight to one of them, as they always did.
var habits = map[rune]string{'t': "tasks", 'l': "work", 'n': "week", 'i': "notes"}

// section is the name the agent knows the page by.
func (u *ui) section() string {
	switch u.view {
	case "fleet":
		return "team"
	case "tasks", "quota", "dates", "work", "week", "notes":
		return u.view
	case "matter":
		return "matters"
	}
	return "home"
}

// askKey names the talk with the agent that is on the screen: each matter has
// its own, so an answer about one client is not found under another.
func (u *ui) askKey() string {
	if u.view == "matter" && one(u.matter) {
		return "matters/" + u.matter
	}
	return u.section()
}

func (u *ui) nextSection(by int) {
	i := 0
	for k, s := range sections {
		if s == u.view {
			i = k
		}
	}
	u.toSection(sections[(i+by+len(sections))%len(sections)])
}

func (u *ui) toSection(view string) {
	switch {
	case view == u.view:
	case view == "fleet":
		u.toFleet()
	default:
		u.show(view)
	}
}

// boxKey names the box a character goes to now: the decision that is open,
// else the agent of this section. It is "" when nothing can be written.
func (u *ui) boxKey() string {
	switch {
	case u.final != "" || u.putOff || u.view == "pic" || u.view == "read" || u.view == "closely":
		return ""
	case u.view == "":
		if a := u.current(); a != nil {
			return a.ID
		}
	}
	if u.opt.Agent == nil {
		return ""
	}
	return "§" + u.askKey()
}

// begin opens the box for what is typed now.
func (u *ui) begin() bool {
	key := u.boxKey()
	switch {
	case key == "":
		if a := u.asked(); a != nil && u.view == "matter" { // nobody to ask here: the words go to the one who asks
			u.hop(a.ID)
			u.write(a)
			return true
		}
		if u.opt.Agent == nil && u.view != "" && u.boxKeyless() {
			u.say(u.words.T("noAgent"), toastFor)
		}
		return false
	case strings.HasPrefix(key, "§"):
		if u.typing != "" {
			u.stopTyping()
		}
		u.outOf = ""
		u.typing, u.target, u.toast = "ask", u.askKey(), ""
		u.field = newField(u.drafts[key])
	default:
		u.outOf = ""
		u.write(u.current())
	}
	return true
}

// boxKeyless reports a page that would have a box with an agent.
func (u *ui) boxKeyless() bool {
	return u.view != "pic" && u.view != "read" && u.view != "closely" && u.final == "" && !u.putOff
}

// picks reports whether a digit takes a choice now.
func (u *ui) picks(i int) bool {
	a := u.asked()
	switch {
	case a == nil || u.view != "" && u.view != "pic" && u.view != "matter":
		return false
	case u.putOff:
		return i < 3
	}
	return i < len(a.Options)
}

// typed handles a character.
func (u *ui) typed(k tty.Key) {
	r, now := bare(k.Rune), u.now()
	if u.final != "" { // the step that decides has keys of its own
		u.slip = slip{}
		u.finalKey(r, "")
		return
	}
	key := u.boxKey()
	if k.Rune == ' ' && u.view == "" && u.armed == 0 && u.current() != nil { // no message begins with it
		u.wheel(10)
		return
	}
	if first := u.armed; first != 0 { // "yes" was the first letter of a word
		u.armed = 0
		u.stop(arming)
		if u.begin() {
			u.field.insert(string(first))
		}
	} else if k.Paste == "" && (key == "" || u.drafts[key] == "" || u.outOf == key) {
		slipped := u.slip.id != "" && now.Sub(u.slip.at) < slipFor
		switch {
		case r == '/':
			u.lead, u.slip = true, slip{}
			return
		case r == '?':
			u.help, u.slip = true, slip{}
			return
		case slipped && r >= '0' && r <= '9': // "10 days": no word yet, and no second choice either
			u.slip.text += string(r)
			return
		case slipped: // the digit was the first letter of a message
			u.rue, u.slip = &rue{u.slip.id, u.slip.text + string(k.Rune)}, slip{}
			if !u.busy {
				u.settleRue(u.rue.id)
			}
			return
		case r == ' ':
			if !u.closeRow() {
				u.wheel(10)
			}
			return
		case r == '.' && u.view == "matter" && u.matter != homeRest:
			u.showRest()
			return
		case u.going != nil && !u.going.sure && r >= '1' && r <= '9':
			u.moveTo(int(r - '1'))
			return
		case (r == 'y' || r == 'n') && (u.proposal() != nil || u.going != nil && u.going.sure || u.wipe != nil):
			u.armed = k.Rune
			u.play(arming, "")
			return
		case r >= '1' && r <= '9' && u.picks(int(r-'1')):
			a := u.asked()
			u.choose(int(r - '1'))
			if u.busy && u.held == a.ID {
				u.slip = slip{a.ID, now, string(r)}
			}
			return
		}
	}
	u.slip = slip{}
	if !u.begin() {
		return
	}
	if k.Paste != "" {
		u.field.insert(cell.Clean(k.Paste))
	} else {
		u.field.insert(string(k.Rune))
	}
	u.typedAt = now
	if len(u.field.text) == 0 { // nothing that can be seen came of it
		u.stopTyping()
	}
}

// settleRue takes the choice back that was a typed digit, once the server
// has it. When there is nothing to take back the words go into the box as
// they are.
func (u *ui) settleRue(id string) {
	switch n := len(u.past); {
	case u.rue == nil:
	case u.rue.id == id && n > 0 && u.past[n-1].id == id:
		u.takeBack()
	default:
		u.giveRue()
	}
}

// giveRue puts the words that were typed into the box that is open now.
func (u *ui) giveRue() {
	r := u.rue
	if r == nil {
		return
	}
	u.rue = nil
	if u.begin() {
		u.field.insert(r.text)
		u.typedAt = u.now()
	}
}

// order is one command: the key after "/", and what it does.
type order struct {
	key  rune
	word string
	do   func()
	off  bool // nothing to do with it now
}

// orders are the commands, in the rows the list shows them in: where to go,
// what to do with the open decision, and the rest.
func (u *ui) orders() [][]order {
	t := u.words.T
	low := func(k string) string { return strings.ToLower(t(k)) }
	a := u.asked()
	card := (u.view == "" || u.view == "pic" || u.view == "matter") && a != nil
	home := order{'s', low("homeName"), func() { u.toSection("") }, false}
	if len(u.matters()) > 0 { // home is the first page, and Esc goes there
		home = order{'s', low("everyAsk"), func() { u.openMatter(homeAll) }, false}
	}
	item := u.chosenHalt()
	inMatter := u.view == "matter" && one(u.matter)
	noPanes := !u.paned()
	rows := [][]order{{
		home,
		{'a', t("kWork"), u.toFleet, false},
		{'q', low("quotaName"), func() { u.toggle("quota") }, false},
		{'d', low("dates"), func() { u.toggle("dates") }, false},
		{'b', t("kBack"), u.showBack, false},
		{'/', t("kFind"), u.newFind, false},
	}, {
		{'c', t("kOwn"), func() { u.openFinal("", "") }, !card},
		{'x', t("kSkip"), func() { u.wayOut(model.Skip) }, !card},
		{'w', t("kRewrite"), func() { u.wayOut(model.Rewrite) }, !card},
		{'0', strings.ToLower(t("later0")), u.toggleLater, !card},
		{'v', t("kDetail"), u.toggleWhole, a == nil},
		{'o', t("kLink"), u.openLink, a == nil || len(a.Links) == 0},
		{'h', t("sendAgain"), u.again, !card},
		{'m', t("newOnes"), u.toNew, u.countNew() == 0},
	}, {
		{'z', t("kUndo"), u.undo, len(u.past) == 0 && !u.canBack()},
		{'+', t("kAddDate"), func() { u.writeDate(nil) }, false},
		{'e', t("kEditDate"), u.editDateRow, u.view != "dates" || u.sel < 0},
		{'r', t("reload"), u.reload, false},
		{'f', t(map[bool]string{false: "kFocus", true: "kUnfocus"}[u.focused > 0]), u.toggleFocus, false},
		{'g', t("kTheme"), u.nextTheme, false},
		{'<', t("kNarrow"), func() { u.widen(-1) }, noPanes},
		{'>', t("kWide"), func() { u.widen(1) }, noPanes},
		{'[', t("kFoldList"), func() { u.foldPart("list") }, noPanes},
		{']', t("kFoldSide"), func() { u.foldPart("side") }, noPanes},
		{'|', t("kUsual"), u.usualPanes, noPanes},
		{'?', t("kKeys"), func() { u.help = true }, false},
	}}
	if len(u.matters()) > 0 {
		wait := u.waiting()
		rows[0] = slices.Insert(rows[0], 1, order{'j', low("pastName"), u.showPast, len(wait.asks)+len(wait.chores) == wait.asksNow+wait.choresNow})
		rows[2] = slices.Insert(rows[2], 1, order{'u', t("kSeeAll"), u.seeAll, u.newMatters() == 0})
	}
	if u.view == "fleet" && u.withCrew() {
		rows[1] = append(rows[1], order{'k', t("clearIt"), u.clearRow, len(u.clearable("")) == 0})
	}
	if u.view == "quota" && u.snap.Can.Login {
		rows[1] = append(rows[1], order{'k', t("login"), func() { u.login(u.loginAt()) }, u.going != nil})
	}
	if u.view == "dates" { // a line of the chosen day is ticked off, or opened again
		l := u.chosenLine()
		i := slices.IndexFunc(rows[1], func(o order) bool { return o.key == 'x' })
		rows[1][i] = order{'x', t(map[bool]string{false: "kTick", true: "kUntick"}[l != nil && l.state == itDone && l.date != nil]), u.tickLine, l == nil}
	}
	if u.view == "matter" { // the keys act on the chosen line of the matter, not on a card that is not in sight
		link := item != nil && item.link != ""
		if card { // a question is open: only its card is not in sight
			i := slices.IndexFunc(rows[1], func(o order) bool { return o.key == 'v' })
			rows[1][i] = order{'v', t("mCard"), func() { u.hop(a.ID) }, false}
			if item != nil && item.tick { // in plain words nobody knows what a "no" is: the line is over
				i = slices.IndexFunc(rows[1], func(o order) bool { return o.key == 'x' })
				rows[1][i] = order{'x', t("kTick"), u.tickIt, false}
			}
		} else {
			rows[1] = slices.DeleteFunc(rows[1], func(o order) bool { return strings.ContainsRune("xvo", o.key) })
			rows[1] = append(rows[1],
				order{'x', t(map[bool]string{false: "kTick", true: "kUntick"}[item != nil && item.done]), u.tickIt, item == nil || !item.tick && !item.done},
				order{'v', t("mWhole"), func() { item.open() }, item == nil || item.open == nil || link && !u.asksPage()},
				order{'o', t("kLink"), func() { u.browse(item.link) }, !link})
		}
		rows[1] = append(rows[1],
			order{'p', t(map[bool]string{false: "kPin", true: "kUnpin"}[item != nil && item.pin != nil]), u.pinIt, !inMatter && !(u.asksPage() && item != nil && item.matter != "")},
			order{'y', t("kCopy"), u.copyHalt, item == nil || item.text == ""})
		rows[2][0].off = rows[2][0].off && u.lastTick() == nil // a tick can be taken back
	}
	return rows
}

// whyNot says why a command does nothing here, and names the place where it works.
func (u *ui) whyNot(o order) string {
	t, k := u.words.T, "/"+string(o.key)
	item := u.chosenHalt()
	switch {
	case o.key == 'x' && u.view == "matter" && item != nil && strings.HasPrefix(item.key, "a:"):
		return t("tickAsk")
	case o.key == 'x' && u.view == "matter":
		return t("tickNot")
	case o.key == 'x' && u.view == "dates":
		return t("tickDate", "k", k+" "+o.word)
	case strings.ContainsRune("cxw0h", o.key):
		return t("onCardOnly", "k", k+" "+o.word)
	case o.key == 'e':
		return t("onDateOnly", "k", k+" "+o.word)
	case o.key == 'm':
		return t("noNewCards")
	}
	return t("notHere", "k", k+" "+o.word)
}

// command runs the key after "/". An unknown one does nothing.
func (u *ui) command(r rune) {
	switch r { // the same key without Shift
	case '=':
		r = '+'
	case ',':
		r = '<'
	case '.':
		r = '>'
	case '\\':
		r = '|'
	}
	for _, row := range u.orders() {
		for _, o := range row {
			if o.key == r {
				if !o.off {
					o.do()
				} else { // a key that does nothing says why, and where it does something
					u.hush(u.whyNot(o))
				}
				return
			}
		}
	}
	if view, ok := habits[r]; ok {
		u.toggle(view)
		return
	}
	if r > ' ' { // no such command here: said, so that the next letters are not typed into a box by mistake
		u.hush(u.words.T("noOrder", "k", "/"+string(r)))
	}
}

func (u *ui) openLink() {
	if a := u.current(); a != nil && len(a.Links) > 0 {
		u.browse(a.Links[0].URL)
	}
}

// again sends what did not leave once more.
func (u *ui) again() {
	a := u.current()
	if a == nil {
		return
	}
	for i := range a.Thread {
		if u.canForward(&a.Thread[i]) {
			u.sendAgain(a, a.Thread[i].ID)
			return
		}
	}
	if t := lastTurn(a); failed(t) {
		u.tell(a, t.Q)
	}
}

// palette lists the commands above the foot while "/" waits for its key.
func (u *ui) palette(g *grid, x, y, w int) {
	p := u.p
	rows := u.orders()
	cols := 0
	for i, r := range rows { // only what works now: a key that does nothing here still says so when pressed
		rows[i] = slices.DeleteFunc(r, func(o order) bool { return o.off })
		cols = max(cols, len(rows[i]))
	}
	each := 0
	for _, r := range rows {
		for _, o := range r {
			each = max(each, wd(o.word)+4)
		}
	}
	// Each group says what it is: where to go, what to do with what is chosen, the rest.
	names, nw := []string{u.words.T("pGo"), u.words.T("pThis"), u.words.T("pRest")}, 0
	if w >= 70 {
		for _, n := range names {
			nw = max(nw, wd(n)+2)
		}
	}
	per := max(1, min(cols, (w-4-nw)/each))
	var flat [][]order
	var name []string
	for i, r := range rows {
		for first := true; len(r) > 0; first = false {
			n := min(per, len(r))
			flat, r = append(flat, r[:n]), r[n:]
			if first && i < len(names) && nw > 0 {
				name = append(name, names[i])
			} else {
				name = append(name, "")
			}
		}
	}
	bw, h := min(w, per*each+4+nw), len(flat)+2
	if u.narrow { // nothing of what is under it shows beside it
		bw = w
	}
	x, y = x+(w-bw)/2, y-h
	if y < 1 {
		return
	}
	// What is behind steps back, and nothing of it stands beside the box:
	// a few letters at its edges would read as part of it.
	g.Soften(0, 0, g.W, g.H, .6)
	g.Fill(0, y, g.W, h, p.Bg, 0)
	g.Fill(x, y, bw, h, p.Panel, 0)
	u.box(g, x, y, bw, h, box{line: p.Line2, title: "/", right: "esc", bg: p.Panel})
	for j, r := range flat {
		g.Text(x+2, y+1+j, name[j], p.Mut, look{Bg: p.Panel})
		for i, o := range r {
			o := o
			at := x + 2 + nw + i*each
			key, ink := p.Key, p.Ink
			l := look{Bg: p.Panel}
			if o.off {
				key, ink = p.Faint, p.Faint
			} else {
				l.Zn = u.zone("order:"+string(o.key), func() { u.lead = false; o.do() })
				g.Zone(at, y+1+j, each, 1, l.Zn)
			}
			g.Text(at, y+1+j, string(o.key), key, look{Bg: p.Panel, At: bold, Zn: l.Zn})
			g.Text(at+2, y+1+j, cut(o.word, each-3), ink, l)
		}
	}
}
