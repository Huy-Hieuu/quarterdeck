package deck

import (
	"strings"
	"testing"

	"github.com/Huy-Hieuu/quarterdeck/internal/card"
	"github.com/Huy-Hieuu/quarterdeck/internal/config"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/source"
	"github.com/Huy-Hieuu/quarterdeck/internal/words"
)

// Every way a record can say its project, the strongest first.
func TestProjectOfADecision(t *testing.T) {
	hold := func(id, title, repo, folder, text string) *source.Task {
		return &source.Task{ID: id, Title: title, Repo: repo, Project: folder, Section: "queued", Hold: text, HoldKind: "captain", HoldSet: now - hour}
	}
	main := &source.Home{Name: "first mate", Path: "/f", Tasks: []*source.Task{
		hold("flour", "Flour order", "bakery", "/f/projects/other", "Order more flour?"),
		hold("till", "Till", "", "/f/projects/till-app", "Buy a second till?"),
		hold("van", "Van", "", "/f/projects/van-app", "Buy a second van?"),
		hold("own", "Own", "", "/f", "Tidy up the notes?"),
		hold("carded", "Carded", "bakery", "", "Anything?"),
		hold("ck-party", "Party", "", "", "Bake for the party?"),
	}}
	mate := &source.Home{Name: "oven-mate", Mate: true, Tasks: []*source.Task{{ID: "oven", Repo: "bakery", Section: "flight"}, {ID: "deep", Repo: "everything", Section: "flight"}},
		Report: []words.Line{
			line(30, "needs-decision [key=captain-hold-oven-1]: Captain hold oven: Waits for the baker to say yes"),
			line(29, "needs-decision [key=oven-second-door]: The door is too small, take it out or not"),
			line(28, "needs-decision [key=captain-hold-ck-cakes-2]: Captain hold ck-cakes: Which cake goes first"),
			line(27, "needs-decision [key=lost]: Nobody knows what this one is about"),
			line(26, "needs-decision [key=deep-fryer]: Fry or bake?"), // its repo holds everything, so the agent says more
		}, Remote: nil}
	mate.Path = "" // on another machine, so its holds are read from what it reports
	remote := &source.Home{Name: "far", Mate: true, Report: mate.Report}
	c := config.Default()
	c.Projects = map[string]string{"bakery": "Old Bakery", "ck-": "Cake House", "ck-c": "wrong", "till": "Till App", "oven-mate": "The Oven"}
	s := Build(Input{Now: now, Config: c, Homes: []*source.Home{main, mate, remote},
		Cards: map[string]card.Card{"first mate/carded": {ID: "first mate/carded", Project: "Party Van", Topic: "Paint", Question: "Party Van: red or blue?"}}})
	got := map[string]model.Ask{}
	for _, a := range s.Asks {
		got[a.ID] = a
	}
	for id, want := range map[string][3]string{
		"first mate/flour":           {"Old Bakery", "Flour order", "Order more flour?"},
		"first mate/till":            {"Till App", "Till", "Buy a second till?"},
		"first mate/own":             {"", "Own", "Tidy up the notes?"},
		"first mate/van":             {"van-app", "Van", "Buy a second van?"},
		"oven-mate#deep-fryer":       {"The Oven", "Deep fryer", "Fry or bake?"},
		"first mate/carded":          {"Party Van", "Paint", "Red or blue?"},
		"first mate/ck-party":        {"Cake House", "Party", "Bake for the party?"},
		"oven-mate#oven-second-door": {"Old Bakery", "Oven second door", "The door is too small, take it out or not"},
		"oven-mate#lost":             {"The Oven", "Lost", "Nobody knows what this one is about"},
	} {
		a, ok := got[id]
		if !ok {
			t.Errorf("no %s", id)
			continue
		}
		if a.Project != want[0] || a.Name != want[1] || a.Question != want[2] {
			t.Errorf("%s: %q | %q | %q, want %q", id, a.Project, a.Name, a.Question, want)
		}
	}
	for _, a := range s.Asks {
		if strings.Contains(a.Question+a.Name+a.What, "Captain hold") {
			t.Errorf("%s: a record word is left: %q %q", a.ID, a.Name, a.Question)
		}
	}
}

// A hold on another machine is known only from the report.
func TestProjectOfAFarHold(t *testing.T) {
	c := config.Default()
	c.Projects = map[string]string{"ck-": "Cake House"}
	far := &source.Home{Name: "far", Mate: true, Remote: []source.RemoteAsk{{ID: "ck-other", Title: "Other", Text: "Other one?", Since: now - hour}}, Report: []words.Line{
		line(28, "needs-decision [key=captain-hold-ck-cakes-2]: Captain hold ck-cakes: which cake goes first")}}
	b := &builder{Input: Input{Now: now, Config: c, Homes: []*source.Home{far}, Memo: &Memo{}}}
	b.Memo.records.turn()
	b.Memo.sentences.turn()
	b.snap = &model.Snapshot{}
	raw := "Captain hold ck-cakes: which cake goes first"
	b.ask(far, model.Ask{ID: "far#captain-hold-ck-cakes-2", Since: now, Raw: raw})
	a := b.snap.Asks[0]
	if a.Project != "Cake House" || a.Name != "Cakes" || a.Question != "Which cake goes first" || a.Raw != raw {
		t.Errorf("%q | %q | %q", a.Project, a.Name, a.Question)
	}
}

// What the project line changes must not make an old answer invalid.
func TestProjectKeepsTheRevision(t *testing.T) {
	home := func() *source.Home {
		return &source.Home{Name: "m", Tasks: []*source.Task{{ID: "ck-a", Title: "A", Section: "queued", Hold: "Cake House: open on Sunday?", HoldKind: "captain", HoldSet: now - hour}}}
	}
	before := build(home()).Asks[0]
	c := config.Default()
	c.Projects = map[string]string{"ck-": "Cake House"}
	after := Build(Input{Now: now, Config: c, Homes: []*source.Home{home()}}).Asks[0]
	if after.Question != "Open on Sunday?" || before.Rev != after.Rev || before.Base != after.Base {
		t.Errorf("%q %q, %s %s", before.Question, after.Question, before.Rev, after.Rev)
	}
}

func TestRepeats(t *testing.T) {
	for _, c := range []struct {
		name, question string
		want           bool
	}{
		{"Backups", "Switch the backups tonight?", false},
		{"Send the offer to Dana", "Send the offer to Dana?", true},
		{"Send Dana the offer", "Dana: send the offer today?", true},
		{"Delete", "Delete?", true},
		{"Gửi báo giá cho Dana", "Dana: gửi báo giá cho khách?", true},
		{"Old test databases", "Delete three old test databases?", false},
	} {
		if got := repeats(c.name, c.question); got != c.want {
			t.Errorf("%q in %q: %v", c.name, c.question, got)
		}
	}
}
