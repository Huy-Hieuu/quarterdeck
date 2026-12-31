package watch

import (
	"slices"
	"strings"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/say"
)

// cancelAfter keeps the second press of a double click from ending the login
// that the first one started: cancel stands where login stood.
const cancelAfter = 2 // seconds

func waits(a *model.Account) bool { return a.Try != nil && a.Try.State == model.TryWait }

// canLogin reports whether the account has a login that can be made again here.
func (u *ui) canLogin(a *model.Account) bool { return u.snap.Can.Login && a.Sign != nil }

// loginAt is the account the key acts on, nil when no row is chosen.
func (u *ui) loginAt() *model.Account {
	list, i := u.accounts(0), u.sel
	if u.withSessions() {
		list = u.accountList()
		if len(list) > 0 {
			i = u.accountAt(list)
		}
	}
	if i < 0 || i >= len(list) {
		return nil
	}
	return &list[i]
}

func (u *ui) loginWord(a *model.Account) string {
	if waits(a) {
		return u.words.T("cancel")
	}
	return u.words.T("login")
}

// login starts the login of an account, or ends the one that waits. The page
// opens in the browser, and how it goes is shown on the row.
func (u *ui) login(a *model.Account) {
	t := u.words.T
	switch {
	case u.busy:
		return
	case a == nil:
		u.hush(t("loginPick"))
		return
	case !u.canLogin(a):
		u.hush(t("loginNone"))
		return
	case waits(a):
		if u.now().Unix()-a.Try.At >= cancelAfter {
			u.tells("login", map[string]any{"id": a.ID, "event": "cancel"}, t("loginNot"), func() { u.say(t("loginCancelled"), toastFor) })
		}
		return
	}
	if i := slices.IndexFunc(u.snap.Accounts, func(x model.Account) bool { return waits(&x) }); i >= 0 {
		u.warn(t("loginBusy", "n", u.snap.Accounts[i].Label()), toastFor)
		return
	}
	u.tells("login", map[string]any{"id": a.ID}, t("loginNot"), func() {})
}

// loginLines say how the login of an account stands.
func (u *ui) loginLines(a *model.Account) (out []line) {
	p, t, now := u.p, u.words.T, u.now().Unix()
	if r := a.Try; r != nil {
		word, ink := "", p.Bad
		switch r.State {
		case model.TryWait:
			ink = p.Run
			if word = t("loginWaitAny"); r.Want != "" {
				word = t("loginWait", "e", r.Want)
			}
			if r.Code != "" {
				out = append(out, line{text: t("loginCode", "c", r.Code), ink: p.You, at: bold})
			}
		case model.TryDone:
			ink = p.Done
			if word = t("loginDoneAny"); r.As != "" {
				word = t("loginDone", "e", r.As)
			}
		case model.TryOther:
			word = t("loginOther", "e", r.As, "w", r.Want)
		case model.TryLate:
			word = t("loginLate")
		default:
			word = t("loginFailed") + ": " + r.Why
		}
		out = append(out, line{text: cell.Clean(word), ink: ink})
		if r.State == model.TryWait {
			return out
		}
	}
	ink := p.Mut
	if say.LoginSoon(a, now) {
		ink = p.You
	}
	for i, s := range u.words.Login(a, now) {
		if i > 0 {
			ink = p.Mut
		}
		out = append(out, line{text: s, ink: ink})
	}
	return out
}

// loginRows are these lines with the button at the right of the first one. The
// button is loud when the login has ended or ends soon.
type loginRows struct {
	lines []line
	draw  func(g *grid, x, y int, l look)
}

func (u *ui) loginRows(a *model.Account, w int, zone string) (r loginRows) {
	if a.Sign == nil && !a.NoLogin {
		return r
	}
	word, room := "", w
	if u.canLogin(a) {
		word = " " + u.loginWord(a) + " "
		if u.p.Flat {
			word = "[" + u.loginWord(a) + "]"
		}
		room -= wd(word) + 1
	}
	for _, x := range u.loginLines(a) {
		text := x.text
		if len(r.lines) == 0 && wd(text) > room { // the button stands beside the first row only
			first := fold(text, room, 0)[0]
			r.lines = append(r.lines, line{text: first, ink: x.ink, at: x.at})
			text = strings.TrimSpace(strings.TrimPrefix(text, first))
		}
		for _, s := range fold(text, w, 3) {
			r.lines = append(r.lines, line{text: s, ink: x.ink, at: x.at})
		}
	}
	r.draw = func(g *grid, x, y int, l look) {
		for i, s := range r.lines {
			l.At = s.at
			g.Text(x, y+i, s.text, s.ink, l)
		}
		if word == "" {
			return
		}
		b, ink := look{Bg: u.p.Clip, Zn: u.zone("login:"+zone, func() { u.login(a) })}, u.p.Ink
		if say.LoginSoon(a, u.now().Unix()) && !waits(a) {
			b.Bg, b.At, ink = u.p.YouBg, bold, u.p.You
		}
		if u.hot(b.Zn) {
			b.At |= under
		}
		g.Right(x+w, y, word, ink, b)
	}
	return r
}

// nameText writes the name of an account in w cells, and its org after it, dimmer.
func (u *ui) nameText(g *grid, x, y, w int, a *model.Account, ink color, l look) int {
	name, org := say.Named(a, w)
	x = g.Text(x, y, name, ink, l)
	dim := u.p.Mut
	if ink == dim {
		dim = u.p.Faint
	}
	l.At = 0
	return g.Text(x, y, org, dim, l)
}

// address is what stands beside the name of an account in w cells: whose login
// it is. After an org it stands whole or not at all.
func address(a *model.Account, w int) string {
	if a.Sign == nil || a.Sign.Email == "" {
		return ""
	}
	if a.Org != "" {
		if wd(a.Sign.Email) < w {
			return " " + a.Sign.Email
		}
		return ""
	}
	if rest, ok := strings.CutPrefix(a.Sign.Email, a.Name+"@"); ok {
		return cut("@"+rest, w)
	}
	return cut(" "+a.Sign.Email, w)
}
