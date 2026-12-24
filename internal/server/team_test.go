package server

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/Huy-Hieuu/quarterdeck/internal/config"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/state"
)

// team notes the questions that reach it.
type team struct {
	mu   sync.Mutex
	got  []model.Turn
	talk []string
	fail bool
}

func (f *team) Forward(_ context.Context, _ model.Ask, t model.Turn, talk string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.got, f.talk = append(f.got, t), append(f.talk, talk)
	if f.fail {
		return errors.New("no")
	}
	return nil
}

func (f *team) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.got)
}

// record is a helper that knows the answer to everything.
var record = asker(func(model.Ask, string) (model.Turn, error) { return model.Turn{A: "Yes, it is."}, nil })

type place struct {
	file    state.File
	replies string
}

func (p place) open(t *testing.T, ask Asker, f Forwarder) *site {
	cfg := config.Default()
	cfg.Replies = p.replies
	return openFleet(t, cfg, Fleet{Ask: ask, Forward: f, File: p.file})
}

func (p place) reply(t *testing.T, name string, v any) {
	t.Helper()
	b, ok := v.([]byte)
	if !ok {
		b, _ = json.Marshal(v)
	}
	if err := os.WriteFile(filepath.Join(p.replies, name+".json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func newPlace(t *testing.T) place {
	return place{state.File{Dir: t.TempDir()}, t.TempDir()}
}

// said waits until message i of a decision has this state.
func (s *site) said(id string, i int, on string) model.Turn {
	s.Helper()
	wait(s.T, id+" is "+on, func() bool { th := s.thread(id); return len(th) > i && !th[i].Wait && th[i].On == on })
	return s.thread(id)[i]
}

func (s *site) press(path, id, key string) int {
	b, _ := json.Marshal(map[string]string{"id": id, "key": key})
	return s.post(path, string(b)).Code
}

// The words go straight to the agent that owns the decision, each one once and
// in the order they were written. The helper is not asked.
func TestEveryMessageGoesToTheOwner(t *testing.T) {
	p, f := newPlace(t), &team{}
	helper := 0
	s := p.open(t, asker(func(model.Ask, string) (model.Turn, error) { helper++; return model.Turn{A: "I know."}, nil }), f)
	words := []string{"Who pays?", "keep it short", "keep it short", "And when?"}
	for _, q := range words {
		s.tell("a", q)
	}
	for i := range words {
		s.said("a", i, "sent")
	}
	if helper != 0 || f.count() != len(words) {
		t.Fatalf("helper %d, sent %d", helper, f.count())
	}
	for i, x := range s.thread("a") {
		if x.A != "" || x.Q != words[i] || f.got[i].Q != words[i] || f.got[i].ID != x.ID {
			t.Errorf("%d: %+v, sent %+v", i, x, f.got[i])
		}
	}
	if !strings.Contains(f.talk[3], "me: keep it short / me: And when?") {
		t.Errorf("%q", f.talk[3])
	}
	if c := s.press("/api/forward", "a", s.thread("a")[0].ID); c != 409 || f.count() != len(words) {
		t.Errorf("sent twice: %d %d", c, f.count())
	}
	if c := s.press("/api/forward", "a", "nothing"); c != 409 {
		t.Error(c)
	}
	if s = p.open(t, nil, f); len(s.thread("a")) != len(words) || f.count() != len(words) {
		t.Errorf("after a restart: %+v, sent %d", s.thread("a"), f.count())
	}
}

// "Is answering" is said only when the agent works and did something after the
// message came, never because a message was sent.
func TestAnOwnerIsAnsweringOnlyWithAReason(t *testing.T) {
	h := &Hub{cfg: config.Default(), state: &state.State{}}
	h.state.Threads = map[string][]model.Turn{"a": {{On: "sent", At: 100}, {On: "failed", At: 110}, {On: "sent", At: 120, Team: "Yes."}, {On: "sent", At: 300}}}
	busy := func(state string, to int64) (out []bool) {
		a := model.Ask{ID: "a", Agent: "shop"}
		h.talk(&a, []model.Agent{{Name: "data", State: model.Run, Segs: []model.Seg{{To: 999}}}, {Name: "shop", State: state, Segs: []model.Seg{{To: to}}}})
		for _, x := range a.Thread {
			out = append(out, x.Busy)
		}
		return
	}
	for _, x := range []struct {
		state string
		to    int64
		want  []bool
	}{
		{model.Run, 200, []bool{true, false, false, false}},
		{model.Run, 100, []bool{false, false, false, false}},
		{"wait", 200, []bool{false, false, false, false}},
	} {
		if got := busy(x.state, x.to); !slices.Equal(got, x.want) {
			t.Errorf("%s until %d: %v", x.state, x.to, got)
		}
	}
	if h.state.Threads["a"][0].Busy {
		t.Error("the guess is kept")
	}
}

func TestWithoutAHelperTheTeamIsAsked(t *testing.T) {
	p, f := newPlace(t), &team{}
	s := p.open(t, nil, f)
	s.tell("a", "Who pays?")
	if x := s.said("a", 0, "sent"); x.Err != "" || f.count() != 1 {
		t.Errorf("%+v", x)
	}
}

func TestAQuestionThatDoesNotLeave(t *testing.T) {
	p, f := newPlace(t), &team{fail: true}
	s := p.open(t, record, f)
	s.tell("a", "Who pays?")
	x := s.said("a", 0, "failed")
	s = p.open(t, record, f) // a restart does not try again by itself
	if f.count() != 1 || s.thread("a")[0].On != "failed" {
		t.Fatalf("%d %+v", f.count(), s.thread("a"))
	}
	f.fail = false
	s.press("/api/forward", "a", x.ID)
	if y := s.said("a", 0, "sent"); y.ID != x.ID || f.got[1].ID != x.ID {
		t.Errorf("another id: %+v", y)
	}
}

func TestAnswersOfTheTeam(t *testing.T) {
	p, f := newPlace(t), &team{}
	s := p.open(t, record, f)
	s.tell("a", "Who pays?")
	one := s.said("a", 0, "sent")
	s.tell("a", "And when?")
	two := s.said("a", 1, "sent")

	// None of these is an answer to a question that was sent.
	p.reply(t, "unknown0id00", map[string]any{"question_id": "unknown0id00", "answer": "x"})
	p.reply(t, one.ID, map[string]any{"question_id": two.ID, "answer": "x"})
	p.reply(t, two.ID, []byte(`{"question_id": "`+two.ID+`", "answer": "Half`))
	s.hub.Publish()
	for _, x := range s.thread("a") {
		if x.Team != "" {
			t.Fatalf("taken: %+v", x)
		}
	}
	p.reply(t, two.ID, map[string]any{"question_id": two.ID, "answer": " \n"})
	s.hub.Publish()
	if x := s.thread("a")[1]; x.Team != "" {
		t.Fatalf("an empty answer: %+v", x)
	}

	// The second one is answered while nothing runs, and stays without its file.
	p.reply(t, two.ID, map[string]any{"question_id": two.ID, "answer": "On\x1b[2J Friday.\nAt \u202enoon.", "source": "the mail", "at": "2020-01-01T00:00:00Z"})
	s = p.open(t, record, f)
	th := s.thread("a")
	if x := th[1]; !strings.HasPrefix(x.Team, "On") || !strings.HasSuffix(x.Team, "Friday. At noon.") || strings.ContainsAny(x.Team, "\x1b\n\u202e") || x.TeamSrc != "the mail" || x.TeamAt < x.At || th[0].Team != "" {
		t.Fatalf("%+v", th)
	}
	os.Remove(filepath.Join(p.replies, two.ID+".json"))
	p.reply(t, one.ID, map[string]any{"question_id": one.ID, "answer": "Dana."})
	s = p.open(t, record, f)
	if th = s.thread("a"); th[0].Team != "Dana." || !strings.Contains(th[1].Team, "noon") || f.count() != 2 {
		t.Fatalf("%+v, sent %d", th, f.count())
	}
	p.reply(t, one.ID, map[string]any{"question_id": one.ID, "answer": "Somebody else."})
	s.hub.Publish()
	if th = s.thread("a"); th[0].Team != "Dana." || th[0].Seen {
		t.Errorf("%+v", th[0])
	}
	if s.press("/api/seen", "a", "") != 204 || !s.thread("a")[0].Seen || !s.thread("a")[1].Seen {
		t.Errorf("not seen: %+v", s.thread("a"))
	}
	if s.answer("a") != nil {
		t.Error("an answer of the team decided")
	}
}

// Nobody knows whether a question arrived that was on its way when the last
// run died.
func TestAQuestionOnItsWayAtTheEnd(t *testing.T) {
	p, f := newPlace(t), &team{}
	if err := p.file.Save(&state.State{Threads: map[string][]model.Turn{"a": {{ID: "q1", Q: "Who pays?", Unknown: true, On: "sending", At: 1}}}}); err != nil {
		t.Fatal(err)
	}
	s := p.open(t, record, f)
	if x := s.thread("a")[0]; x.On != "failed" || f.count() != 0 {
		t.Fatalf("%+v", x)
	}
	p.reply(t, "q1", map[string]any{"question_id": "q1", "answer": "It did arrive."})
	s.hub.Publish()
	if x := s.thread("a")[0]; x.Team != "It did arrive." {
		t.Errorf("%+v", x)
	}
}
