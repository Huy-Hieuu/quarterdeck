package watch

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/agent"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/source"
)

func (s *stage) wants(words ...string) {
	s.Helper()
	screen := s.paint(140, 42).String()
	for _, w := range words {
		if !strings.Contains(screen, w) {
			s.Errorf("%q is not on the screen\n%s", w, screen)
		}
	}
}

func (s *stage) names() string {
	var out []string
	if s.going != nil {
		for _, x := range s.along() {
			out = append(out, x.Name)
		}
	}
	return strings.Join(out, ", ")
}

// A switch says "moved" only when the session itself wrote it down.
func TestMoveASession(t *testing.T) {
	s := newStage(t, "en", "")
	s.press("/q", "enter", "down", "enter") // the first mate, it works
	if s.names() != "first mate" || s.going.sure {
		t.Fatalf("%q %+v", s.names(), s.going)
	}
	s.press("4") // signed out
	if s.going.sure {
		t.Error("an account without a login was picked")
	}
	s.wants("needs a login")
	s.press("3")
	if !s.going.sure || s.going.to != "work" {
		t.Fatalf("%+v", s.going)
	}
	if s.press("enter"); s.going == nil || !s.going.sure {
		t.Error("the same key again must not say yes")
	}
	s.wants("Move to work? Sessions: 1", "y move")
	s.fleet.Switch(context.Background(), source.Switch{Do: "set", Folders: s.going.folders, Account: s.going.to})
	s.going = nil
	s.feed(nil)
	s.wants("moving to work")
	s.wait(10 * time.Second)
	s.feed(nil)
	if s.among >= 0 {
		t.Error("the row of a session that left is still chosen")
	}
	s.press("down", "down")
	s.wants("moved at 14:19")

	s.fleet.Switch(context.Background(), source.Switch{Do: "set", Account: "lab"})
	s.feed(nil)
	s.press("up", "up")
	s.wants("moves to lab when it goes on", "moving to lab")
	s.fleet.Switch(context.Background(), source.Switch{Do: "undo"})
	s.feed(nil)
	if screen := s.paint(140, 42).String(); strings.Contains(screen, "moves to lab") {
		t.Errorf("after undo\n%s", screen)
	}
}

func TestMakeAnAccountTheDefault(t *testing.T) {
	s := newStage(t, "en", "")
	s.press("/q", "down", "down", "enter", "enter") // lab, its first row
	if s.going == nil || !s.going.sure || len(s.going.folders) != 0 || s.names() != "data, first mate, Release notes, shop-api" {
		t.Fatalf("%+v %q", s.going, s.names())
	}
	s.wants("Make lab the default?")
	if s.press("n"); s.going != nil {
		t.Error("n leaves it")
	}
	s.feed(func(n *model.Snapshot) { n.Can.Switch = false })
	if s.press("enter"); s.going != nil {
		t.Error("without a command nothing can be moved")
	}
}

// The words of the person become the same switch, with the exact list.
func TestMoveByWords(t *testing.T) {
	s := newStage(t, "vi", "").asks()
	s.press("/q")
	s.tell("cho hết việc shop-api sang lab")
	if s.going == nil || !s.going.sure || s.going.by != "chat" || s.going.to != "lab" || s.names() != "shop-api, Order search" {
		t.Fatalf("%+v %q", s.going, s.names())
	}
	s.wants("Chuyển 2 việc sang lab?")
	s.press("n")
	s.tell("việc nào đang xài lab?")
	if s.going != nil {
		t.Error("a question moves something")
	}
	s.wants("Invoice export")
	for _, m := range []agent.Move{
		{Account: "lab"}, {Account: "nobody", Default: true}, {Account: "spare", Default: true}, {Default: true},
		{Account: "lab", Sessions: []string{"shop", "else"}}, {Account: "grok", Sessions: []string{"shop"}},
		{Account: "lab", Sessions: []string{"shop"}, Default: true},
	} {
		sec := &asked{}
		if s.proposeMove(sec, &m); s.going != nil {
			t.Errorf("%+v was taken: %+v", m, s.going)
			s.going = nil
		}
	}
}

// What is typed in the box is a message, also when it has a y in it.
func TestTypingDoesNotSayYes(t *testing.T) {
	s := newStage(t, "en", "").asks()
	s.press("/q", "down", "down", "enter", "enter")
	s.write("why")
	if s.busy || s.going == nil {
		t.Error("a letter of a message moved the sessions")
	}
}

// Sessions that were asked for and never came are named on the page, not left
// out without a word.
func TestSessionsThatCannotBeRead(t *testing.T) {
	s := newStage(t, "vi", "dem")
	for _, x := range []struct {
		src  model.Source
		want bool
	}{
		{model.Source{Name: "sessions", State: "off", Note: "missing"}, true},
		{model.Source{Name: "sessions", State: "down"}, true},
		{model.Source{Name: "sessions", State: "off"}, false},
	} {
		s.feed(func(n *model.Snapshot) { n.Sessions, n.Sources = nil, []model.Source{x.src} })
		s.show("quota")
		for _, w := range []int{140, 45} {
			if text := s.paint(w, 40).String(); strings.Contains(text, "Không đọc được các việc đang mở") != x.want {
				t.Errorf("%d %+v\n%s", w, x.src, text)
			}
		}
		s.show("")
	}
}

// A preset is below the accounts, changes one session only, and takes a y.
func TestTakeAPreset(t *testing.T) {
	s := newStage(t, "en", "")
	s.press("/q", "enter", "down", "enter")
	s.wants("Which model preset?", "light", "haiku-5 · low")
	n := len(s.targets())
	s.press(num(n + 3))
	if s.names() != "first mate" || !s.going.sure || s.going.preset != "deep" {
		t.Fatalf("%q %+v", s.names(), s.going)
	}
	s.wants("Take the preset deep?", "Only this session changes", "opus-5 · high", "y move")
	s.press("left")
	if s.going == nil || s.going.preset != "" || s.going.sure {
		t.Errorf("one step back: %+v", s.going)
	}
	for range 9 {
		s.press("down")
	}
	if s.going.row != n+2 {
		t.Errorf("row %d", s.going.row)
	}
	s.feed(func(n *model.Snapshot) { n.Can.Switch = false })
	if s.press("1"); s.going.preset != "light" {
		t.Errorf("without an accounts command: %+v", s.going)
	}
	s.going = nil
	s.feed(func(n *model.Snapshot) {
		for i := range n.Sessions {
			n.Sessions[i].Asked = "light"
		}
	})
	s.wants("moving to light")
}

// One email can have a login in more than one org. The name says which one is
// meant, and a choice goes to that one.
func TestOneNameInTwoOrgs(t *testing.T) {
	login := func(org, id string, left string) string {
		return `{"provider":"anthropic","metadata":{"accountId":"p-1","email":"dana@example.com","orgId":"` + id + `","orgName":"` + org + `"},
		 "limits":[{"window":{"id":"7d","durationMs":604800000},"amount":{"remainingFraction":` + left + `}}]}`
	}
	reports := `{"reports":[` + login("Acme Corp - Team-1", "o-1", "0.9") + "," + login("Acme Corp - Team-2", "o-2", "0.4") + "," + login("dana@example.com's Organization", "o-3", "0.7") + `]}`
	list, _, err := source.Quota(context.Background(), source.QuotaOptions{Omp: []string{"printf", "%s", reports}, Axi: []string{"false"}, Timeout: 10 * time.Second})
	if err != nil || len(list) != 3 || list[0].Name != "dana" || list[1].Name != "dana" || list[0].ID == list[1].ID || list[2].Label() != "dana" {
		t.Fatalf("%+v %v", list, err)
	}
	s := newStage(t, "en", "")
	s.feed(func(n *model.Snapshot) {
		n.Accounts = list
		for i := range n.Sessions {
			n.Sessions[i].Provider, n.Sessions[i].Account = "claude", list[0].ID
		}
	})
	both := func(what, screen string) {
		t.Helper()
		if !strings.Contains(screen, "dana · Team-1") || !strings.Contains(screen, "dana · Team-2") || strings.Contains(screen, "Acme") {
			t.Errorf("%s does not tell them apart\n%s", what, screen)
		}
	}
	both("the home", s.paint(170, 50).String())
	s.press("/q")
	for _, size := range [][2]int{{140, 42}, {80, 30}, {45, 44}} {
		both("the page of the accounts", s.paint(size[0], size[1]).String())
	}
	s.press("enter", "down", "enter") // the first session of the first account
	if s.going == nil || s.going.sure {
		t.Fatalf("%+v", s.going)
	}
	for _, w := range []int{140, 45} {
		both("the picker", s.paint(w, 44).String())
	}
	s.press("2")
	if s.going.to != list[1].ID {
		t.Errorf("the second one was chosen: %+v", s.going)
	}
	s.wants("Move to dana · Team-2?")
	s.going = nil
	if rows, _ := s.screenOf("quota"); rows.Rows[1].Title != "dana · Team-2" || rows.Rows[1].ID != list[1].ID {
		t.Errorf("the agent cannot tell which one it is: %+v", rows.Rows[1])
	}
	said := &asked{}
	if s.proposeMove(said, &agent.Move{Account: "dana", Default: true}); said.err == "" || s.going != nil {
		t.Error("a name that two accounts share was taken")
	}
	if s.proposeMove(&asked{}, &agent.Move{Account: list[1].ID, Default: true}); s.going == nil || s.going.to != list[1].ID {
		t.Errorf("the second one was named: %+v", s.going)
	}
	s.going = nil
	s.bare = true // the page without the sessions
	s.feed(func(n *model.Snapshot) { n.Accounts = list })
	for _, w := range []int{140, 100, 45} {
		both("the quota page", s.paint(w, 44).String())
	}
}
