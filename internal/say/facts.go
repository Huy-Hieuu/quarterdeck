package say

import (
	"cmp"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
)

// Fill adds what every screen says about a snapshot, after the answers of the
// person are in it. It may run again on a snapshot that was already filled.
func Fill(s *model.Snapshot) {
	w := In(s.Lang)
	stuck, running := false, false
	for i := range s.Tasks {
		t := &s.Tasks[i]
		t.Label, t.Short = w.waitWord(t, s.Now, "waitsFor"), w.waitWord(t, s.Now, "waitsShort")
		stuck = stuck || t.State == model.Bad
	}
	for i := range s.Agents {
		a := &s.Agents[i]
		if a.State == model.You && answered(s.Asks, a.Name) {
			a.State = model.Done
		}
		running = running || a.State == model.Run
		a.Task = ""
		for _, t := range s.Tasks {
			if t.Agent != a.Name {
				continue
			}
			if a.Task == "" {
				a.Task = t.ID
			}
			if t.State == a.State {
				a.Task = t.ID
				break
			}
		}
	}
	switch s.Rest = ""; {
	case len(s.Agents) == 0:
	case stuck:
		s.Rest = "restOk"
	case running:
		s.Rest = "allOk"
	default:
		s.Rest = "quietDay"
	}
	quota(s)
	useFirst(s)
}

// quota forgets the resets that ended since the tools were read, and puts the
// accounts first whose reset ends within a day. The rest keep their order.
func quota(s *model.Snapshot) {
	for i := range s.Accounts {
		if a := &s.Accounts[i]; a.Expires != 0 && a.Expires <= s.Now {
			a.Resets, a.Expiring, a.Expires = max(0, a.Resets-a.Expiring), 0, 0
		}
	}
	rank := func(a model.Account) int64 {
		if Soon(&a, s.Now) {
			return a.Expires
		}
		return math.MaxInt64
	}
	slices.SortStableFunc(s.Accounts, func(a, b model.Account) int { return cmp.Compare(rank(a), rank(b)) })
}

// Soon reports whether a saved reset ends within a day.
func Soon(a *model.Account, now int64) bool {
	return a.Expiring > 0 && a.Expires > now && a.Expires-now < 86400
}

// Resets is the number of saved resets. Until goes on with the time when the
// first of them ends.
func (w *Words) Resets(a *model.Account) string {
	s := w.count(a.Resets)
	switch {
	case a.Expiring == 0:
		return s
	case a.Resets == 1:
		return s + ", " + w.T("expires")
	}
	return s + ", " + w.T("soonest")
}

func (w *Words) count(n int) string {
	if n == 1 {
		return "1 " + w.T("reset")
	}
	return strconv.Itoa(n) + " " + w.T("resets")
}

// Until is the exact end of the saved reset that ends first, and the time left.
func (w *Words) Until(a *model.Account, now int64) string {
	if a.Expiring == 0 {
		return ""
	}
	return w.Weekday(a.Expires) + " " + w.Day(a.Expires) + " " + HM(a.Expires) + w.timeLeft(a.Expires, now)
}

func (w *Words) timeLeft(at, now int64) string {
	if at <= now {
		return ""
	}
	return ", " + w.T("timeLeft", "t", w.Span(at-now))
}

// Ending says in one line of at most room cells which resets end within a day:
// how many end first, when, and whose they are. It is empty without one.
func (w *Words) Ending(list []model.Account, now int64, room int) string {
	n, first, names := 0, int64(0), []string{}
	for i := range list {
		a := &list[i]
		switch {
		case !Soon(a, now) || first != 0 && a.Expires > first:
			continue
		case a.Expires != first:
			n, first, names = 0, a.Expires, nil
		}
		n, names = n+a.Expiring, append(names, a.Name)
	}
	if n == 0 {
		return ""
	}
	verb, whose, out := "expires", " · "+strings.Join(names, ", "), ""
	if n > 1 {
		verb = "expireMany"
	}
	for _, day := range []string{w.Weekday(first) + " " + w.Day(first) + " ", w.Weekday(first) + " ", ""} {
		out = w.count(n) + " " + w.T(verb) + " " + day + HM(first) + w.timeLeft(first, now) + whose
		if cell.Width(out) <= room {
			break
		}
	}
	return out
}

// Context is the end of the talk about a decision in one line. It goes along
// with the reply, so the agent knows how the person came to it.
func (w *Words) Context(talk []model.Turn) string {
	if s := w.Talk(talk); s != "" {
		return w.T("talkBefore") + " - " + s
	}
	return ""
}

// Talk is the end of a talk in one line.
func (w *Words) Talk(talk []model.Turn) string {
	var parts []string
	say := func(who, s string, most int) {
		if s = cell.Clean(s); s != "" {
			parts = append(parts, w.T(who)+": "+cell.Cut(s, most))
		}
	}
	for _, t := range talk[max(0, len(talk)-3):] {
		say("me", t.Q, 160)
		say("helper", t.A, 240)
		say("team", t.Team, 240)
	}
	return strings.Join(parts, " / ")
}

// answered reports an agent whose questions on screen all have their answer.
func answered(asks []model.Ask, agent string) bool {
	done := false
	for i := range asks {
		a := &asks[i]
		switch {
		case a.Agent != agent:
		case !a.Open():
			done = true
		case a.Fold == "":
			return false
		}
	}
	return done
}

var short = regexp.MustCompile(`\b(uat|prod|dev|api|pr|qa)\b`)

// waitWord says why a task does not move, in two or three words.
func (w *Words) waitWord(t *model.Task, now int64, waits string) string {
	switch {
	case t.Wait == "unread":
		return w.T("unread")
	case t.Silent:
		return w.T("silent", "t", w.Span(now-t.At))
	case t.Until > now:
		return w.When(t.Until, now, true)
	case t.Wait != "":
		on := w.Waits[t.Wait]
		if on == "" {
			on = short.ReplaceAllStringFunc(strings.ReplaceAll(t.Wait, "-", " "), strings.ToUpper)
		}
		return w.T(waits, "w", on)
	}
	switch t.State {
	case model.Bad:
		return w.T("stuck")
	case model.Run:
		return w.T("running")
	case model.Done:
		return w.T("done")
	case model.You:
		return w.T("forYou")
	}
	return w.T("waiting")
}

// useFirst marks the accounts that run dry, and the one of them that still has
// a reset that ends soon.
func useFirst(s *model.Snapshot) {
	best := -1
	for i, a := range s.Accounts {
		low := a.Known && a.Left <= Low
		s.Accounts[i].Low, s.Accounts[i].Use = low, false
		if !low || a.Expiring == 0 || a.Expires <= s.Now || a.Expires >= s.Now+7*86400 {
			continue
		}
		if best < 0 || a.Expires < s.Accounts[best].Expires || a.Expires == s.Accounts[best].Expires && a.Left < s.Accounts[best].Left {
			best = i
		}
	}
	if best >= 0 {
		s.Accounts[best].Use = true
	}
}

// Low is the percentage from which an account is marked.
const Low = 15
