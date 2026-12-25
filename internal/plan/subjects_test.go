package plan

import (
	"strings"
	"testing"

	"github.com/Huy-Hieuu/quarterdeck/internal/model"
)

// The last value of each field is how a subject stands. What belongs to one
// question does not go over to the next one.
func TestSubjects(t *testing.T) {
	log := []string{
		`{"subject":"plan","project":"Shop","kind":"ask","title":"Which plan?","body":"A is ready.\nB is cheaper.","next":"start it","holder":"you","until":"2026-12-24T17:00:00+07:00","options":[{"label":"A"},{"label":"B"}],"urgent":true,"at":"2026-12-24T14:19:00+07:00"}`,
		`{"subject":"plan","kind":"note","body":"Plan A it is.","holder":"first mate","next":null,"at":"2026-12-24T14:25:00+07:00"}`,
		`{"subject":"plan","kind":"result","title":"Plan A runs","body":"1\n\n2\n3\n4\n5","holder":"you","proof":["javascript:1","http://127.0.0.1:8765"],"at":"2026-12-24T16:02:00+07:00"}`,
		`{"subject":"plan","kind":"note","body":"The tests ran again.","at":"2026-12-24T16:30:00+07:00"}`,
		`{"subject":"plan","kind":"ask","title":"And now?","at":"2026-12-24T17:00:00+07:00"}`,
	}
	after := func(n int) model.Job {
		t.Helper()
		l, bad := Subjects([]byte(strings.Join(log[:n], "\n")+"\n"), now.Location())
		if len(l) != 1 || bad != 0 {
			t.Fatalf("%d: %+v, %d bad", n, l, bad)
		}
		return l[0]
	}
	if j := after(1); j.State != "you" || j.Title != "Which plan?" || j.Group != "Shop" || j.Own == nil || j.Own.Why != "A is ready. B is cheaper." || len(j.Own.Options) != 2 || j.Due == 0 || !j.Urgent || j.Unread || len(j.Past) != 0 {
		t.Errorf("asked: %+v", j)
	}
	if j := after(2); j.State != "others" || j.Waits != "first mate" || j.Next != "" || j.Unread || len(j.Past) != 1 || j.Past[0].Text != "Plan A it is." {
		t.Errorf("picked: %+v", j)
	}
	if j := after(3); j.State != "done" || !j.Unread || strings.Join(j.Says, "|") != "1|2|3|4" || j.Proof == nil || j.Proof.URL != "http://127.0.0.1:8765" || j.Urgent || j.Due != 0 || len(j.Past) != 2 {
		t.Errorf("answered: %+v", j)
	}
	if was, j := after(3), after(4); !j.Unread || j.Round != was.Round || strings.Join(j.Says, "|") != "1|2|3|4" || len(j.Past) != 3 {
		t.Errorf("a note changes no answer: %+v", j)
	}
	if j := after(5); j.State != "you" || len(j.Own.Options) != 0 || j.Own.Why != "" || j.Group != "Shop" || len(j.Past) != 4 {
		t.Errorf("asked again: %+v", j)
	}
}

func TestSubjectsWithBadLines(t *testing.T) {
	good := `{"subject":"a","kind":"result","title":"\u001b[2JFine","body":"yes"}` + "\n"
	l, bad := Subjects([]byte("no\n[1]\n"+`{"subject":"b","kind":"shout"}`+"\n"+`{"kind":"ask"}`+"\n"+`{"subject":"c","kind":"ask","proof":"x"}`+"\n\n"+good+`{"subject":"a","kind":"res`), now.Location())
	if bad != 5 || len(l) != 1 || !l[0].Unread || strings.Contains(l[0].Title, "\x1b") {
		t.Errorf("%d bad, %+v", bad, l)
	}
}

func TestJoinSubjects(t *testing.T) {
	p := &model.Plan{Checked: 5, Work: []model.Job{{ID: "a", Title: "old", Group: "Shop"}, {Title: "x"}}}
	all := Join(p, []model.Job{{ID: "a", Title: "new"}, {ID: "b", Title: "more"}})
	if len(all.Work) != 3 || all.Work[0].Title != "new" || all.Work[0].Group != "Shop" || all.Checked != 5 || p.Work[0].Title != "old" {
		t.Errorf("%+v, from %+v", all, p)
	}
	if Join(nil, nil) != nil || len(Join(nil, all.Work).Work) != 3 {
		t.Error("without a work file")
	}
}

// A question of the log has the fields of a card, and they go with it.
func TestSubjectHasContext(t *testing.T) {
	out, bad := Subjects([]byte(`{"subject":"a","kind":"ask","title":"Move?","about":"We move.","wait":"It costs.","options":[{"label":"Yes","gain":"Cheap"},{"label":"No"}]}
{"subject":"b","kind":"ask","title":"Move?","about":"Old."}
{"subject":"b","kind":"ask","title":"And now?"}
`), now.Location())
	if bad != 0 || len(out) != 2 || out[0].Own.About != "We move." || out[0].Own.Wait != "It costs." || out[0].Own.Options[0].Gain != "Cheap" || out[1].Own.About != "" {
		t.Fatalf("%d bad, %+v", bad, out)
	}
}
