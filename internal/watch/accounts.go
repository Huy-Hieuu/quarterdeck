package watch

import (
	"slices"
	"strings"

	"github.com/Huy-Hieuu/quarterdeck/internal/agent"
	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/say"
)

// The accounts and the sessions that use them. On the left stands every
// account with what is left of it, beside it the sessions of the chosen one by
// the name of their work. A session is moved by a choice of its folder: it
// takes the other account with its next request, and only its own record
// proves that it did.

const (
	runsFor  = 120     // a session that wrote something in the last seconds runs
	movedFor = 15 * 60 // how long a session says that it was moved
	nobody   = "?"     // stands for an account that is not signed in here
	beside   = 64      // from this width the sessions stand beside the accounts
)

// moving is a switch on its way: which sessions, then where to, then a yes.
type moving struct {
	folders  []string // none: the default changes
	provider string
	row      int    // the chosen row of the list of accounts
	to       string // the account, "" follows the default
	sure     bool   // an account was picked, a yes runs it
	by       string // key or chat
	session  string // its id, when one was chosen
	preset   string // it takes this preset, and no other account
}

// withSessions reports that the open sessions are known, so that the page of
// the quota shows them.
func (u *ui) withSessions() bool { return u.snap != nil && u.snap.Sessions != nil }

// sessionsFail reports that they were asked for and never came. A failure
// after that is named in the first line.
func (u *ui) sessionsFail() bool {
	return !u.withSessions() && slices.ContainsFunc(u.snap.Sources, func(s model.Source) bool {
		return s.Name == "sessions" && (s.State == "down" || s.Note == "missing")
	})
}

// quotaTitle names the page: with the sessions it is about the accounts.
func (u *ui) quotaTitle() string {
	if u.withSessions() {
		return u.words.T("accTitle")
	}
	return u.words.T("quotaName")
}

// accountList has the accounts, and one that stands for the sessions whose
// account is not known.
func (u *ui) accountList() []model.Account {
	list := u.accounts(0)
	for i := range u.snap.Sessions {
		if u.accountBy(u.snap.Sessions[i].Account) == nil {
			return append(slices.Clone(list), model.Account{ID: nobody, Name: u.words.T("accNobody")})
		}
	}
	return list
}

func (u *ui) accountBy(id string) *model.Account {
	for i := range u.snap.Accounts {
		if a := &u.snap.Accounts[i]; id != "" && a.ID == id {
			return a
		}
	}
	return nil
}

func (u *ui) accountName(id string) string {
	if a := u.accountBy(id); a != nil {
		return a.Label()
	}
	return u.words.T("accNobody")
}

// accountOf is the short name of the account a task uses now, or a mate when
// task is "". It is "" when no session of it is open.
func (u *ui) accountOf(mate, task string) string {
	for i := range u.snap.Sessions {
		x := &u.snap.Sessions[i]
		if task != "" && x.Task == task || task == "" && x.Task == "" && x.Mate == mate {
			if a := u.accountBy(x.Account); a != nil {
				return a.Name
			}
			return u.words.T("accNobody")
		}
	}
	return ""
}

// accountAt is the row of the account whose sessions are shown: the chosen
// one, else the default one.
func (u *ui) accountAt(list []model.Account) int {
	if u.sel >= 0 {
		return min(u.sel, len(list)-1)
	}
	return max(0, slices.IndexFunc(list, func(a model.Account) bool { return a.Default }))
}

func (u *ui) sessionsOf(a *model.Account) (out []*model.Session) {
	for i := range u.snap.Sessions {
		x := &u.snap.Sessions[i]
		if known := u.accountBy(x.Account) != nil; known && x.Account == a.ID || !known && a.ID == nobody {
			out = append(out, x)
		}
	}
	return out
}

// canDefault reports a first row above the sessions, that makes the account
// the default one.
func (u *ui) canDefault(a *model.Account) bool {
	return u.snap.Can.Switch && a.Usable() && a.ID != nobody && !a.Default
}

func (u *ui) runs(x *model.Session) bool {
	now := u.now().Unix()
	return now-x.At < runsFor || slices.ContainsFunc(x.Subs, func(s model.Session) bool { return now-s.At < runsFor })
}

// along are the sessions a switch takes along: all of a folder, or with the
// default all without a choice of their own.
func (u *ui) along() (out []*model.Session) {
	m := u.going
	for i := range u.snap.Sessions {
		x := &u.snap.Sessions[i]
		if m.preset != "" { // omp keeps a preset for each session, not for its folder
			if x.ID == m.session {
				out = append(out, x)
			}
			continue
		}
		if x.Provider == m.provider && (len(m.folders) == 0 && !x.Own || slices.Contains(m.folders, x.Folder)) {
			out = append(out, x)
		}
	}
	return out
}

// targets are the accounts a switch can go to, and for a folder with its own
// choice the way back to the default, as an account without an id.
func (u *ui) targets() (out []model.Account) {
	if !u.snap.Can.Switch {
		return nil
	}
	for _, a := range u.accounts(0) {
		if a.Provider == u.going.provider && a.ID != "" {
			out = append(out, a)
		}
	}
	if slices.ContainsFunc(u.along(), func(x *model.Session) bool { return x.Own }) {
		out = append(out, model.Account{Name: u.words.T("accFollow")})
	}
	return out
}

// presets are the sets of models the chosen session can take. They stand
// below the accounts.
func (u *ui) presets() []model.Preset {
	if !u.snap.Can.Preset || u.going.session == "" {
		return nil
	}
	return u.snap.Presets
}

// cannot says why no session can be moved to an account, "" when it can.
func (u *ui) cannot(a *model.Account) string {
	t, now := u.words.T, u.now().Unix()
	switch {
	case a.ID == "" || a.Usable():
		return ""
	case a.NoLogin:
		return t("accLogin")
	case a.Refill > now:
		return t("accEmpty") + " · " + t("fullAgain") + " " + u.words.DateWord(a.Refill, now, true)
	}
	return t("accEmpty")
}

// sessionAt is the chosen session, nil when a row above them is chosen.
func (u *ui) sessionAt() *model.Session {
	list := u.accountList()
	if u.among < 0 || len(list) == 0 {
		return nil
	}
	a := &list[u.accountAt(list)]
	if of, i := u.sessionsOf(a), u.among-btoi(u.canDefault(a)); i >= 0 && i < len(of) {
		return of[i]
	}
	return nil
}

// keepSession remembers the chosen account and session. What it returns finds
// them again in the next snapshot: a key must never open another row.
func (u *ui) keepSession() func() {
	if u.view != "quota" || u.sel < 0 {
		return func() {}
	}
	if !u.withSessions() {
		a := u.loginAt()
		return func() {
			u.sel = slices.IndexFunc(u.accounts(0), func(x model.Account) bool { return a != nil && x.ID == a.ID && x.Name == a.Name })
		}
	}
	list, id := u.accountList(), ""
	a := list[u.accountAt(list)]
	if x := u.sessionAt(); x != nil {
		id = x.ID
	}
	return func() {
		if !u.withSessions() {
			u.among, u.going = -1, nil
			return
		}
		list := u.accountList()
		i := slices.IndexFunc(list, func(x model.Account) bool { return x.ID == a.ID && x.Name == a.Name })
		if i < 0 {
			u.sel, u.among = -1, -1
			return
		}
		u.sel = i
		if u.among < 0 {
			return
		}
		first := btoi(u.canDefault(&list[i]))
		if id == "" { // the row that makes it the default, when that is still there
			u.among = first - 1
			return
		}
		at := slices.IndexFunc(u.sessionsOf(&list[i]), func(x *model.Session) bool { return x.ID == id })
		if u.among = first + at; at < 0 { // it went to another account
			u.among = -1
		}
	}
}

// ---- keys

func (u *ui) accountsKey(name string) bool {
	list := u.accountList()
	if len(list) == 0 {
		return false
	}
	if m := u.going; m != nil {
		switch name {
		case "down":
			m.row = max(0, min(m.row+1, len(u.targets())+len(u.presets())-1))
		case "up":
			m.row = max(m.row-1, 0)
		case "enter":
			if !m.sure { // the last step takes a y, not the key that was just pressed
				u.moveTo(m.row)
			}
		case "left":
			u.moveBack()
		case "right":
		default:
			return false
		}
		return true
	}
	at := u.accountAt(list)
	rows := len(u.sessionsOf(&list[at])) + btoi(u.canDefault(&list[at]))
	switch name {
	case "down", "up":
		by := 1
		if name == "up" {
			by = -1
		}
		if u.among >= 0 {
			u.among = max(0, min(u.among+by, rows-1))
			break
		}
		if u.sel < 0 { // the first press takes the one that is lit already
			by = 0
		}
		u.sel, u.down = max(0, min(at+by, len(list)-1)), 0
	case "enter", "right":
		switch {
		case u.among < 0 && (rows > 0 || u.narrow):
			u.sel, u.among, u.down = at, 0, 0
		case u.among >= 0 && name == "enter":
			u.openSession(u.among)
		}
	case "left":
		if u.among < 0 {
			return false
		}
		u.among, u.down = -1, 0
	default:
		return false
	}
	return true
}

// openSession asks where the chosen session, or the default, goes.
func (u *ui) openSession(i int) {
	list := u.accountList()
	a := &list[u.accountAt(list)]
	if !u.snap.Can.Switch && (!u.snap.Can.Preset || len(u.snap.Presets) == 0) {
		u.say(u.words.T("accReadOnly"), toastFor)
		return
	}
	if u.canDefault(a) {
		if i == 0 {
			u.going = &moving{provider: a.Provider, to: a.ID, sure: true, by: "key"}
			return
		}
		i--
	}
	if of := u.sessionsOf(a); i >= 0 && i < len(of) {
		x := of[i]
		u.going = &moving{folders: []string{x.Folder}, provider: x.Provider, by: "key", session: x.ID}
		// The first one that would change something is lit.
		u.going.row = max(0, slices.IndexFunc(u.targets(), func(a model.Account) bool { return a.ID != x.Account && u.cannot(&a) == "" }))
	}
}

func (u *ui) moveTo(i int) {
	list, sets := u.targets(), u.presets()
	if i < 0 || i >= len(list)+len(sets) {
		return
	}
	u.going.row = i
	if i >= len(list) {
		u.going.preset, u.going.sure = sets[i-len(list)].Name, true
		return
	}
	if why := u.cannot(&list[i]); why != "" {
		u.warn(list[i].Label()+": "+why, toastFor)
		return
	}
	u.going.to, u.going.sure = list[i].ID, true
}

// moveBack takes one step back.
func (u *ui) moveBack() {
	if m := u.going; m.sure && m.by == "key" && len(m.folders) > 0 {
		m.sure, m.to, m.preset = false, "", ""
		return
	}
	u.going = nil
}

// moveNow writes the choice. The sessions follow by themselves.
func (u *ui) moveNow() {
	m := u.going
	if u.busy || m == nil || !m.sure {
		return
	}
	if m.preset != "" {
		what := u.moveWhat() + " → " + m.preset
		u.going = nil
		u.switches("preset", map[string]any{"id": m.session, "preset": m.preset}, func() { u.say(u.words.T("accSet")+": "+what, toastFor) })
		return
	}
	what := u.moveWhat() + " → " + u.targetName()
	u.going = nil
	u.switches("switch", map[string]any{"folders": m.folders, "account": m.to, "kind": m.by}, func() {
		u.done = &receipt{what: u.words.T("accSet"), text: what, back: func() {
			u.switches("switch", map[string]any{"event": "undo"}, func() { u.backTo("") })
		}}
		u.play(undoing, "")
	})
}

func (u *ui) switches(path string, body map[string]any, then func()) {
	u.tells(path, body, u.words.T("accNot"), then)
}

// tells runs one of the person's commands. When it refuses, its reason is
// shown after not.
func (u *ui) tells(path string, body map[string]any, not string, then func()) {
	no := new(struct{ Err string })
	u.send(path, body, no, func(status int) {
		switch {
		case status == 204:
			then()
		case no.Err != "":
			u.warn(not+": "+cell.Clean(no.Err), 2*toastFor)
		default:
			u.problem("net")
		}
	})
}

func (u *ui) targetName() string {
	if u.going.to == "" {
		return u.words.T("accFollow")
	}
	return u.accountName(u.going.to)
}

// moveWhat names what a switch moves.
func (u *ui) moveWhat() string {
	list := u.along()
	switch {
	case len(u.going.folders) == 0:
		return u.words.T("accDefault")
	case len(list) == 1:
		return list[0].Name
	}
	return u.words.T("accSessions", "n", num(len(list)))
}

// proposeMove shows a switch the agent understood from plain words. The agent
// only names rows of the screen. What moves is worked out here, so the person
// says yes to what truly happens.
func (u *ui) proposeMove(s *asked, v *agent.Move) {
	m := &moving{sure: true, by: "chat"}
	ok := u.withSessions() && u.snap.Can.Switch && v.Default == (len(v.Sessions) == 0)
	for _, id := range v.Sessions {
		i := slices.IndexFunc(u.snap.Sessions, func(x model.Session) bool { return x.ID == id })
		if i < 0 {
			ok = false
			break
		}
		x := &u.snap.Sessions[i]
		if m.provider == "" {
			m.provider = x.Provider
		}
		ok = ok && x.Provider == m.provider
		if !slices.Contains(m.folders, x.Folder) {
			m.folders = append(m.folders, x.Folder)
		}
	}
	var a *model.Account
	for i := range u.snap.Accounts {
		if x := &u.snap.Accounts[i]; x.ID != "" && (x.Name == v.Account || x.ID == v.Account) && (m.provider == "" || x.Provider == m.provider) {
			ok = ok && a == nil // two of one name: which one is meant is not clear
			a, m.to, m.provider = x, x.ID, x.Provider
		}
	}
	switch {
	case !ok || a == nil && (v.Account != "" || v.Default):
		s.err = u.words.T("accBad")
	case a != nil && u.cannot(a) != "":
		s.err = a.Label() + ": " + u.cannot(a)
	case u.view != "quota": // the person went on: nothing opens behind the page
		s.err = u.words.T("askStopped")
	default:
		if u.going, u.down = m, 0; s.text == "" {
			s.text = u.words.T("accSeeList")
		}
	}
}

// ---- how it looks

// moveWord says how far a session is on its way to another account.
func (u *ui) moveWord(x *model.Session) (string, color) {
	t := u.words.T
	if x.Asked != "" {
		return t("accMoving", "n", x.Asked), u.p.You
	}
	if x.Want != "" && x.Want != x.Account {
		to := u.accountName(x.Want)
		if a := u.accountBy(x.Want); a != nil && u.cannot(a) != "" {
			return to + ": " + u.cannot(a), u.p.Bad
		}
		if u.runs(x) {
			return t("accMoving", "n", to), u.p.You
		}
		return t("accNext", "n", to), u.p.You
	}
	if x.Moved > 0 && u.now().Unix()-x.Moved < movedFor {
		return t("accMoved", "t", say.HM(x.Moved)), u.p.Done
	}
	return "", 0
}

// modelWords names a model, how much it thinks, and the preset both came from.
func modelWords(parts ...string) string {
	return strings.Join(slices.DeleteFunc(parts, func(s string) bool { return s == "" }), " · ")
}

// accountsPage draws the accounts and the sessions, side by side when there is
// room, else one after the other.
func (u *ui) accountsPage(g *grid, x, y, w, h int) {
	list := u.accountList()
	if len(list) == 0 {
		g.Text(x, y, cut(u.words.T("noQuota"), w), u.p.Mut, look{})
		return
	}
	at := u.accountAt(list)
	inside := u.among >= 0 || u.going != nil // the keys belong to the sessions
	if w < beside {
		if inside {
			u.sessionPane(g, x, y, w, h, &list[at])
		} else {
			u.accountPane(g, x, y, w, h, list, at)
		}
		return
	}
	lw := max(30, min(w*2/5, 40))
	// Only the side with the keys is scrolled by them.
	down := u.down
	u.accountPane(g, x, y, lw, h, list, at)
	if inside {
		u.down = down
	} else {
		down, u.down = u.down, 0
	}
	for i := range h {
		g.Set(x+lw+2, y+i, "│", u.p.Line, look{})
	}
	u.sessionPane(g, x+lw+5, y, w-lw-5, h, &list[at])
	if !inside {
		u.down = down
	}
}

// ground draws a row that can be chosen.
func (u *ui) ground(g *grid, y, w, rows int, lit, here bool, zone string, do func()) look {
	z := u.zone(zone, do)
	switch {
	case lit:
		g.Fill(0, y, w+2, rows, u.p.Sel, z)
		for j := range rows {
			if here {
				g.Set(0, y+j, "▎", u.p.Run, look{})
			}
		}
	case u.hot(z):
		g.Fill(0, y, w+2, rows, u.p.Raise, z)
	default:
		g.Zone(0, y, w+2, rows, z)
	}
	return look{Zn: z}
}

// keep scrolls so that the rows from top to end are in sight.
func (u *ui) keep(top, end, h int) { u.down = max(min(u.down, top), end-h) }

func (u *ui) accountPane(g *grid, x, y, w, h int, list []model.Account, at int) {
	p, t := u.p, u.words.T
	down, _ := u.quotaDown()
	columns := u.limitRows(w)
	var out []piece
	top, end, n := 0, 0, 0
	for i := range list {
		a := &list[i]
		var limits []*say.Limit
		for _, l := range say.Limits(a) {
			if l != nil && a.Known && !down && !a.NoLogin {
				limits = append(limits, l)
			}
		}
		under := ""
		switch {
		case a.ID == nobody:
			under = t("accNobodyWhy")
		case !a.NoLogin && len(limits) == 0:
			under = t("unknown")
		}
		login := u.loginRows(a, w, num(i))
		rows := 1 + len(limits) + btoi(under != "") + len(login.lines)
		if i == at {
			top, end = n, n+rows
		}
		n += rows + 1
		out = append(out, piece{rows, func(g *grid, y int) {
			l := u.ground(g, y, w, rows, i == at, u.among < 0 && u.going == nil && u.sel >= 0, "account:"+num(i), func() {
				u.sel, u.going, u.among, u.down = i, nil, -1, 0
				if u.narrow {
					u.among = 0
				}
			})
			u.markRow(g, 0, y, w+2, rows, a.Name)
			right, star, ink := "", "", p.Ink
			if k := len(u.sessionsOf(a)); k > 0 {
				right = t("accSessions", "n", num(k))
			}
			if a.NoLogin || a.ID == nobody {
				ink = p.Mut
			}
			if a.Default {
				star = " ★"
			}
			l.At = bold
			e := u.nameText(g, 1, y, w-wd(right)-wd(star)-1, a, ink, l)
			l.At = 0
			e = g.Text(e, y, address(a, w-e-wd(right)-wd(star)), p.Mut, l)
			g.Text(e, y, star, p.Done, l)
			g.Right(w+1, y, right, p.Mut, l)
			for j, x := range limits {
				u.limit(g, 1, y+1+j, columns, a, x)
			}
			if under != "" {
				g.Text(1, y+1, cut(under, w), p.Mut, l)
			}
			if len(login.lines) > 0 {
				login.draw(g, 1, y+rows-len(login.lines), l)
			}
		}}, gap(1))
	}
	u.keep(top, end, h)
	u.column(g, x, y, w, h, out[:len(out)-1])
}

// sessionPane has what is known about the account, and its sessions. While a
// switch is open it asks the next question instead.
func (u *ui) sessionPane(g *grid, x, y, w, h int, a *model.Account) {
	p, t, now := u.p, u.words.T, u.now().Unix()
	if u.going != nil {
		u.movePane(g, x, y, w, h)
		return
	}
	var out []piece
	top, end, n := 0, 0, 0
	add := func(k piece) { out, n = append(out, k), n+k.rows }
	if u.narrow {
		add(piece{2, func(g *grid, y int) {
			z := u.zone("accounts:all", func() { u.among, u.down = -1, 0 })
			g.Zone(0, y, w, 1, z)
			g.Text(g.Text(1, y, "← ", p.Key, look{At: bold, Zn: z}), y, t("accAll"), p.Mut, look{Zn: z})
		}})
	}
	add(piece{1, func(g *grid, y int) {
		e := u.nameText(g, 1, y, w, a, p.Ink, look{At: bold})
		if a.Default {
			g.Text(e, y, cut(" ★ "+t("accIsDefault"), w-e), p.Done, look{})
		}
	}})
	if a.NoLogin {
		add(u.text(t("accLoginLong"), w, p.Mut, 0))
	} else if a.Known {
		ink := p.Mut
		if a.Low {
			ink = p.Bad
		}
		if s := u.forecast(a); s != "" {
			add(u.text(s, w, ink, 0))
		}
		if a.Resets > 0 {
			ink, at := u.resetInk(a)
			add(u.text(u.words.Resets(a), w, ink, at))
			if a.Expiring > 0 {
				add(u.text(u.words.Until(a, now), w, ink, at))
			}
		}
	}
	if login := u.loginRows(a, min(w, 60), "pane"); len(login.lines) > 0 {
		add(gap(1))
		if u.canLogin(a) && a.Sign.Email != "" && !waits(a) { // who is expected, before the page opens
			add(piece{1, func(g *grid, y int) {
				e := g.Text(1, y, "/k ", p.Key, look{At: bold})
				g.Text(e, y, cut(t("login")+" "+t("loginAs", "e", a.Sign.Email), w+1-e), p.Ink, look{})
			}})
		}
		add(piece{len(login.lines), func(g *grid, y int) { login.draw(g, 1, y, look{}) }})
		if s := a.Sign; s != nil && !a.NoLogin && !waits(a) {
			if s.Guess {
				add(u.text(t("loginGuess"), w, p.Faint, 0))
			} else if s.Ends == 0 {
				add(u.text(t("loginSilent"), w, p.Faint, 0))
			}
		}
	}
	add(gap(1))
	first := 0
	if u.canDefault(a) {
		first = 1
		add(piece{2, func(g *grid, y int) {
			l := u.ground(g, y, w, 1, u.among == 0, true, "session:0", func() { u.among = 0; u.openSession(0) })
			g.Text(g.Text(1, y, "★ ", p.Key, l), y, cut(t("accMakeDefault"), w-3), p.Ink, l)
		}})
	}
	list := u.sessionsOf(a)
	if len(list) == 0 {
		add(u.text(t("accNone"), w, p.Mut, 0))
	}
	for k, s := range list {
		i := first + k
		var under []line
		if word, ink := u.moveWord(s); word != "" {
			under = append(under, line{text: cut(word, w-2), ink: ink})
		}
		about := ""
		if s.Task != "" { // else it is the mate itself
			about = s.Mate
		}
		if s.Own {
			about = strings.TrimPrefix(about+" · "+t("accOwn"), " · ")
		}
		if s := modelWords(s.Model, s.Level, s.Preset); s != "" {
			about = strings.TrimPrefix(about+" · "+s, " · ")
		}
		if about != "" {
			under = append(under, line{text: cut(about, w-2), ink: p.Mut})
		}
		if len(s.Subs) > 0 {
			var names []string
			for _, x := range s.Subs {
				if x.Account != s.Account {
					x.Name += " (" + u.accountName(x.Account) + ")"
				}
				names = append(names, x.Name)
			}
			under = append(under, line{text: cut("↳ "+t("accSubs", "n", num(len(names)))+": "+strings.Join(names, ", "), w-2), ink: p.Mut})
		}
		rows := 1 + len(under)
		if u.among == i {
			top, end = n, n+rows
		}
		add(piece{rows + 1, func(g *grid, y int) {
			l := u.ground(g, y, w, rows, u.among == i, true, "session:"+num(i), func() {
				if u.sel = max(u.sel, 0); u.among == i {
					u.openSession(i)
				}
				u.among = i
			})
			mark, ink, right := "○", p.Mut, t("accIdle", "t", u.words.Span(max(0, now-s.At)))
			if u.runs(s) {
				mark, ink, right = "●", p.Run, t("accRuns")
			}
			g.Text(1, y, mark, ink, l)
			g.Right(w+1, y, right, p.Mut, l)
			g.Text(3, y, cut(s.Name, w-3-wd(right)), p.Ink, look{Zn: l.Zn, At: bold})
			for j, r := range under {
				g.Text(3, y+1+j, r.text, r.ink, l)
			}
		}})
	}
	if u.among == 0 { // what is said about the account comes back with the first row
		top = 0
	}
	if u.among >= 0 {
		u.keep(top, end, h)
	}
	u.column(g, x, y, w, h, out)
}

// sure is a question before something happens: what it is about by name, how it
// goes, and the word for a yes.
type sure struct {
	title, how, yes string
	names           []piece
	do, back        func()
}

func rowsOf(list []piece) (n int) {
	for _, k := range list {
		n += k.rows
	}
	return n
}

// surePane asks it. Every name is there to be read, with the wheel when it has
// to be. The question and its answers stay where they are.
func (u *ui) surePane(g *grid, x, y, w, h int, s sure) {
	p := u.p
	head := []piece{u.text(s.title, w, p.You, bold), gap(1)}
	foot := []piece{gap(1), u.text(s.how, w, p.Mut, 0), gap(1), {1, func(g *grid, y int) {
		xx := 1
		for _, k := range []struct {
			key, word string
			do        func()
		}{{"y", s.yes, s.do}, {"n", u.words.T("no"), s.back}} {
			z := u.zone("move:"+k.key, k.do)
			g.Zone(xx-1, y, wd(k.word)+4, 1, z)
			xx = g.Text(xx, y, k.key, p.Key, look{At: bold, Zn: z}) + 1
			xx = g.Text(xx, y, k.word, p.Ink, look{At: under0(u.hot(z)), Zn: z}) + 3
		}
	}}}
	room := max(1, h-rowsOf(head)-rowsOf(foot))
	at := y + rowsOf(head) + min(room, rowsOf(s.names))
	down := u.down
	u.down = 0
	u.column(g, x, y, w, rowsOf(head), head)
	u.down = 0
	u.column(g, x, at, w, h-(at-y), foot)
	u.down = down
	u.column(g, x, y+rowsOf(head), w, min(room, rowsOf(s.names)), s.names)
}

// movePane asks where to, and then shows every session that moves and waits
// for a yes.
func (u *ui) movePane(g *grid, x, y, w, h int) {
	p, t, m, list := u.p, u.words.T, u.going, u.along()
	names := func(most int) (out []piece) {
		if len(list) == 0 {
			return []piece{u.text(t("accNoneMoves"), w, p.Mut, 0)}
		}
		for _, s := range list[:min(len(list), most)] {
			out = append(out, piece{1, func(g *grid, y int) {
				right, name := u.words.T("accNobody"), s.Name
				if a := u.accountBy(s.Account); a != nil {
					is, org := say.Named(a, w/2)
					right = is + org
				}
				if m.preset != "" {
					right = modelWords(s.Model, s.Level, s.Preset)
				}
				if n := len(s.Subs); n > 0 {
					name += " · " + t("accSubs", "n", num(n))
				}
				g.Text(1, y, "·", p.Faint, look{})
				g.Right(w+1, y, right, p.Mut, look{})
				g.Text(3, y, cut(name, w-3-wd(right)), p.Ink, look{})
			}})
		}
		if n := len(list) - most; n > 0 {
			out = append(out, u.text(t("moreRows", "n", num(n)), w, p.Mut, 0))
		}
		return out
	}
	if m.sure {
		title := t("accSure", "n", num(len(list)), "a", u.targetName())
		if len(m.folders) == 0 {
			title = t("accSureDefault", "a", u.targetName())
		}
		how := t("accHow")
		if m.preset != "" {
			title, how = t("accSurePreset", "a", m.preset), t("accHowPreset")
		}
		u.surePane(g, x, y, w, h, sure{title, how, t("accYes"), names(1 << 10), u.moveNow, u.moveBack})
		return
	}
	ask := t("accWhere")
	if !u.snap.Can.Switch {
		ask = t("accPreset")
	}
	out := append([]piece{u.text(ask, w, p.Ink, bold), gap(1)}, names(4)...)
	out = append(out, gap(1))
	n, top, end := rowsOf(out), 0, 0
	for i, a := range u.targets() {
		why, right := u.cannot(&a), ""
		switch {
		case a.ID != "" && !slices.ContainsFunc(list, func(s *model.Session) bool { return s.Account != a.ID }):
			right = t("accNow")
		case a.Known && why == "":
			right = t("accLeft", "n", num(a.Left))
		}
		tall := 1 + btoi(why != "")
		if m.row == i {
			top, end = n, n+tall
		}
		n += tall
		out = append(out, piece{tall, func(g *grid, y int) {
			l := u.ground(g, y, w, tall, m.row == i, true, "to:"+num(i), func() { u.moveTo(i) })
			ink := p.Ink
			if why != "" {
				ink = p.Mut
			}
			e := g.Text(1, y, num(i+1)+"  ", p.Key, look{Zn: l.Zn, At: bold})
			g.Right(w+1, y, right, p.Mut, l)
			u.nameText(g, e, y, w-wd(right)-e, &a, ink, l)
			if why != "" {
				g.Text(e, y+1, cut(why, w-e), p.You, l)
			}
		}})
	}
	for k, s := range u.presets() {
		i := len(u.targets()) + k
		if k == 0 && i > 0 {
			out, n = append(out, gap(1), u.text(t("accPreset"), w, p.Ink, bold)), n+2
		}
		if m.row == i {
			top, end = n, n+1
		}
		n++
		out = append(out, piece{1, func(g *grid, y int) {
			l := u.ground(g, y, w, 1, m.row == i, true, "to:"+num(i), func() { u.moveTo(i) })
			right := modelWords(s.Model, s.Level, "")
			if slices.ContainsFunc(list, func(x *model.Session) bool { return x.ID == m.session && x.Preset == s.Name }) {
				right += " · " + t("accNow")
			}
			e := g.Text(1, y, num(i+1)+"  ", p.Key, look{Zn: l.Zn, At: bold})
			g.Right(w+1, y, right, p.Mut, l)
			g.Text(e, y, cut(s.Name, w-wd(right)-e), p.Ink, l)
		}})
	}
	if m.row == 0 {
		top = 0
	}
	u.keep(top, end, h)
	u.column(g, x, y, w, h, out)
}
