package screen

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/first"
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
	s.First = first.Page(s, "", say.In(s.Lang))
	return s
}

// The page names what to do now and nothing more. --all names everything, under
// the same numbers.
func TestTheFirstPageIsShortAndAllIsWhole(t *testing.T) {
	s := busy()
	now := time.Unix(s.Now, 0)
	s.Plan = &model.Plan{Dates: []model.Date{{ID: "d1", Title: "Call Ana", When: s.Now - 60, Timed: true, From: "you", Yours: true}}}
	s.Matters = []model.Matter{{ID: "m", Title: "Garden", At: s.Now, Items: []model.Item{
		{ID: "i1", Kind: model.ItemYou, Do: "Water the roses (1482)", Text: "Water the roses (1482)", Due: now.AddDate(0, 0, 2).Format("2006-01-02"), At: s.Now - 60},
		{ID: "i2", Kind: model.ItemYou, Do: "Buy seeds", Text: "Buy seeds", Due: now.AddDate(0, 0, -3).Format("2006-01-02"), At: s.Now - 9*86400},
	}}}
	s.First = first.Page(s, "", say.In(s.Lang))
	v := New(s, 100, s.Now)
	got := text(v.Overview(false))
	for _, want := range []string{"Today, ", "Decide now\n 1 Question 1?\n", " 5 Question 5?\n   2 more, run quarterdeck --all to see them\n", "Do now\n ○ Call Ana", "\n ○ Water the roses 1482 ", "\n ✕ Rex no answer", "1 row has passed its day. Is it still needed? Run quarterdeck --all\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	for _, no := range []string{"Question 6?", "Closed?", "Answered?", "Buy seeds", "agent-9", "account-0"} {
		if strings.Contains(got, no) {
			t.Errorf("%q in\n%s", no, got)
		}
	}
	all := text(v.Overview(true))
	for _, want := range []string{"7 waiting for you", "8 stuck", "Rex: no answer", " 5 Bakery · Question 5?", " 8 project unknown · Question 8?", " ○ Call Ana", "\n ○ Water the roses 1482 ", "Is it still needed?\n ○ Buy seeds ", "Broken 7", "agent-0", "account-11"} {
		if !strings.Contains(all, want) {
			t.Errorf("--all: no %q in\n%s", want, all)
		}
	}
	s.Asks[7].Since = 0 // its record does not say when it came
	if all := text(v.Overview(true)) + text(v.Card(&s.Asks[7])); strings.Contains(all, "20") && strings.Contains(all, " days") {
		t.Errorf("an age without a start:\n%s", all)
	}
	// The number on screen is the number `show` takes.
	if a := v.Waiting()[7]; a.Question != "Question 8?" {
		t.Errorf("show 8 is %q", a.Question)
	}
	for _, r := range New(s, 40, s.Now).Overview(false) {
		if cell.Width(r.String()) > 40 {
			t.Errorf("%q is too wide", r)
		}
	}
}

func TestAWideNameKeepsItsColumns(t *testing.T) {
	s := busy()
	s.Agents = []model.Agent{{Name: "日本語", State: model.Run}, {Name: "Đợi", State: model.Run}, {Name: "abcdef", State: model.Run}}
	var at []int
	for _, r := range New(s, 80, s.Now).Fleet() {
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
		for _, r := range v.Quota()[1:] {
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
