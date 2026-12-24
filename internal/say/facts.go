package say

import (
	"regexp"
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
	useFirst(s)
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
