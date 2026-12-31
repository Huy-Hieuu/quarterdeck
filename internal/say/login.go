package say

import (
	"cmp"
	"slices"
	"strings"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
)

const (
	loginSoon = 5 * 86400 // before the end: time enough to log in again on a working day
	loginNews = 7 * 86400 // an end that is older than this is no news on the home screen
)

// LoginSoon reports whether the login of an account has ended or ends soon.
func LoginSoon(a *model.Account, now int64) bool {
	return a.NoLogin || a.Sign != nil && a.Sign.Ends > 0 && a.Sign.Ends-now < loginSoon
}

// far is a date, with its year when that is not clear.
func (w *Words) far(s, now int64) string {
	switch d := dayOf(s, now); {
	case d > -180 && d < 180:
		return w.Day(s)
	case len(w.mon) < 12:
		return w.Day(s) + date(s).Format("/2006")
	}
	return w.Day(s) + date(s).Format(" 2006")
}

// Login says when the login of an account ends, and what an estimate is made
// from. Without a date it says how long ago the login was.
func (w *Words) Login(a *model.Account, now int64) []string {
	s := a.Sign
	switch {
	case s == nil && a.NoLogin:
		return []string{w.T("loginGone")}
	case s == nil:
		return nil
	case a.NoLogin && s.Ends == 0:
		return []string{w.T("loginOver")}
	case a.NoLogin, s.Ends > 0 && s.Ends <= now && !s.Guess:
		return []string{w.T("loginEnded", "d", w.far(s.Ends, now))}
	case s.Ends > 0 && !s.Guess:
		return []string{w.T("loginEnds", "d", w.far(s.Ends, now))}
	case s.Ends > 0:
		end := w.T("loginAbout", "d", w.far(s.Ends, now))
		if s.Ends <= now { // it went on for longer than others did
			end = w.T("loginAnyDay")
		}
		return []string{end, w.T("loginFrom", "d", w.far(s.At, now))}
	case s.At > 0:
		return []string{w.T("loginSince", "t", w.Span(max(now-s.At, 60)))}
	}
	return []string{w.T("loginNoDate")}
}

// Logins says in one line of at most room cells which logins ended these days
// or end soon. It is empty without one.
func (w *Words) Logins(list []model.Account, now int64, room int) string {
	var due []*model.Account
	for i := range list {
		if a := &list[i]; a.Sign != nil && LoginSoon(a, now) && (!a.NoLogin || a.Sign.Ends == 0 || now-a.Sign.Ends < loginNews) {
			due = append(due, a)
		}
	}
	if len(due) == 0 {
		return ""
	}
	slices.SortStableFunc(due, func(a, b *model.Account) int { return cmp.Compare(a.Sign.Ends, b.Sign.Ends) })
	var long, short []string
	for _, a := range due {
		when := w.T("loginNoteOver")
		switch {
		case a.NoLogin || a.Sign.Ends <= now && !a.Sign.Guess:
		case a.Sign.Ends <= now:
			when = w.T("loginNoteAny")
		case a.Sign.Guess:
			when = "~" + w.Day(a.Sign.Ends)
		default:
			when = w.Day(a.Sign.Ends)
		}
		long, short = append(long, a.Label()+" "+when), append(short, a.Label())
	}
	if s := w.T("loginNote") + " " + strings.Join(long, ", "); cell.Width(s) <= room {
		return s
	}
	return w.T("loginNote") + " " + strings.Join(short, ", ")
}
