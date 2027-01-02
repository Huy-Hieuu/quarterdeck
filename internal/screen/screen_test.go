package screen

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/say"
)

func text(rows []cell.Line) string {
	var b strings.Builder
	for _, r := range rows {
		b.WriteString(r.String() + "\n")
	}
	return b.String()
}

func busy() *model.Snapshot {
	const now = 1_777_777_000
	s := &model.Snapshot{Lang: "en", Now: now, Sources: []model.Source{{Name: "Rex", State: "down"}, {Name: "quota", State: "ok"}}}
	for i := range 8 {
		fold := ""
		switch {
		case i == 7:
			fold = "old"
		case i > 4:
			fold = "more"
		}
		project := "Bakery"
		if i == 7 {
			project = ""
		}
		s.Asks = append(s.Asks, model.Ask{ID: fmt.Sprint(i), Agent: "shop", Project: project, Question: fmt.Sprintf("Question %d?", i+1), Since: now - 3600, Fold: fold})
		s.Tasks = append(s.Tasks, model.Task{ID: fmt.Sprint("t", i), Agent: "shop", Name: fmt.Sprint("Broken ", i), State: model.Bad})
	}
	s.Asks = append(s.Asks, model.Ask{ID: "c", Question: "Closed?", Fold: "closed"}, model.Ask{ID: "d", Question: "Answered?", Answer: &model.Answer{State: "sent"}})
	for i := range 12 {
		a := model.Agent{Name: fmt.Sprint("agent-", i), State: model.Idle}
		if i > 8 {
			a.State = model.Run
		}
		s.Agents = append(s.Agents, a)
		s.Accounts = append(s.Accounts, model.Account{Name: fmt.Sprint("account-", i), Known: true, Left: 50})
	}
	say.Fill(s)
	return s
}

func TestLongListsEndWithTheirCount(t *testing.T) {
	v := New(busy(), 100, 1_777_777_000)
	got := text(v.Overview(false))
	for _, want := range []string{"7 waiting for you", "8 stuck", "Rex: no answer", " 5 Bakery · Question 5?", "   +2 more, 1 older than 30 days\n", "   +5 more\n", "   +7 more\n", "agent-9", "agent-11"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	for _, no := range []string{"Question 6?", "Closed?", "Answered?", "agent-5", "account-5"} {
		if strings.Contains(got, no) {
			t.Errorf("%q in\n%s", no, got)
		}
	}
	got = text(v.Overview(true))
	if strings.Contains(got, "+") || !strings.Contains(got, " 8 project unknown · Question 8?") || !strings.Contains(got, "account-11") {
		t.Errorf("--all leaves something out:\n%s", got)
	}
	// The number on screen is the number `show` takes.
	if a := v.Waiting()[7]; a.Question != "Question 8?" {
		t.Errorf("show 8 is %q", a.Question)
	}
}

func TestAWideNameKeepsItsColumns(t *testing.T) {
	s := busy()
	s.Agents = []model.Agent{{Name: "日本語", State: model.Run}, {Name: "Đợi", State: model.Run}, {Name: "abcdef", State: model.Run}}
	var at []int
	for _, r := range New(s, 80, s.Now).Fleet(9) {
		l := r.String()
		at = append(at, cell.Width(l[:strings.Index(l, "no news")]))
	}
	if len(at) != 3 || at[0] != at[1] || at[1] != at[2] {
		t.Errorf("columns start at %v", at)
	}
}

func TestCardShowsTheRecordWhenThereIsNothingToChoose(t *testing.T) {
	s := busy()
	a := &model.Ask{Question: "Fine?", Agent: "shop", Since: s.Now - 60, Raw: "needs-decision: Is it fine?", Cut: true, Recommend: "yes",
		Thread: []model.Turn{{Q: "Why?", A: "Two\nlines", Src: "the report"}, {Q: "And?", Err: "timeout"}}, Answer: &model.Answer{State: "failed", Text: "ok"}}
	got := text(New(s, 60, s.Now).Card(a))
	for _, want := range []string{"Fine?\nshop, waited 1 min\n", "Not sent: ok\n", "The agent recommends: yes", "Full record: needs-decision: Is it fine?\n[the record is cut short]",
		"? Why?\n  Two\n  lines\n  from the report\n", "? And?\n  The agent did not answer in time. Ask again.\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
}

func TestTheEndOfAResetIsNeverCut(t *testing.T) {
	s := busy()
	ends := s.Now + 86400
	s.Accounts = []model.Account{
		{Name: "a-very-long-account", Known: true, Left: 8, Session: &model.Limit{Left: 64, Refill: s.Now + 3600}, Week: &model.Limit{Left: 8, Refill: ends}, Resets: 1, Expiring: 1, Expires: ends},
		{Name: "studio", Known: true, Left: 100, Week: &model.Limit{Left: 100}, Resets: 3, Expiring: 2, Expires: ends},
	}
	for _, lang := range []string{"en", "vi"} {
		s.Lang = lang
		say.Fill(s)
		v := New(s, 40, s.Now)
		var all string
		for _, r := range v.Quota(5)[1:] {
			if all += r.String() + "\n"; cell.Width(r.String()) > 40 {
				t.Errorf("%q is too wide", r)
			}
		}
		if strings.Count(all, v.W.Day(ends)+" "+say.HM(ends)) != 2 {
			t.Errorf("not both ends in\n%s", all)
		}
		for _, n := range []string{" 64%", " 8%", " 100%"} {
			if strings.Count(all, n) != 1 {
				t.Errorf("no %q in\n%s", n, all)
			}
		}
	}
}
