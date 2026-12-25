package watch

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/Huy-Hieuu/quarterdeck/internal/model"
)

func (s *stage) crewKeyAt() string {
	if r := s.crewAt(); r != nil {
		return r.key
	}
	return ""
}

func TestCrewFoldsAndOpens(t *testing.T) {
	s := newStage(t, "en", "")
	s.press("/a")
	if s.toCrew("data/move-backups") {
		t.Error("a mate that only waits is open before anyone opened it")
	}
	s.toCrew("data")
	s.press("right")
	if !s.toCrew("data/move-backups") {
		t.Fatal("the mate does not open")
	}
	s.press("left")
	if s.crewKeyAt() != "data" {
		t.Errorf("left goes to %q", s.crewKeyAt())
	}
	s.press("left")
	if s.toCrew("data/move-backups") {
		t.Error("the mate does not fold")
	}
}

// A mate with much work shows a few rows of what waits, and all when asked.
func TestCrewKeepsRoomForTheOthers(t *testing.T) {
	s := newStage(t, "en", "")
	s.press("/a")
	s.feed(func(m *model.Snapshot) {
		one := m.Team[0].Tasks[1]
		for _, c := range "abcdefghijklmnopqrst" {
			one.ID = "shop-api/" + string(c)
			m.Team[0].Tasks = append(m.Team[0].Tasks, one)
		}
	})
	n := len(s.crewRows())
	if !s.toCrew(restOf("shop-api")) {
		t.Fatal("no row for the rest")
	}
	if left := s.crewAt().more; left != 17 {
		t.Errorf("%d more, want 17", left)
	}
	s.press("enter")
	if got := len(s.crewRows()); got != n+16 { // the row that named the rest is gone
		t.Errorf("%d rows, want %d", got, n+16)
	}
}

// Only a y to the list of names clears anything.
func TestCrewClearsAfterAYes(t *testing.T) {
	s := newStage(t, "en", "")
	s.press("/a")
	s.toCrew("shop-api/refunds")
	s.press("/k")
	if s.wipe != nil {
		t.Fatalf("a task that waits is offered: %q", s.wipe)
	}
	s.toCrew("shop-api")
	s.press("/k")
	if want := []string{"shop-api/order-index", "shop-api/old-endpoints"}; !slices.Equal(s.wipe, want) {
		t.Fatalf("%q, want %q", s.wipe, want)
	}
	s.wants("Clear these tasks? Total: 2", "Smaller search index", "Remove unused endpoints")
	if s.press("enter"); s.wipe == nil {
		t.Error("Enter must not say yes")
	}
	if s.press("n"); s.wipe != nil {
		t.Error("n does not go back")
	}
	s.toCrew("shop-api/order-index")
	s.press("enter")
	if !slices.Equal(s.wipe, []string{"shop-api/order-index"}) {
		t.Errorf("%q", s.wipe)
	}
	// What is no longer safe leaves the question while it is open.
	s.feed(func(m *model.Snapshot) {
		for i := range m.Team[0].Tasks {
			m.Team[0].Tasks[i].Clear = false
		}
	})
	if s.wipe != nil {
		t.Errorf("still asks for %q", s.wipe)
	}
}

func TestCrewKeepsTheChosenRow(t *testing.T) {
	s := newStage(t, "en", "")
	s.press("/a")
	s.toCrew("mobile/dark-icons")
	s.feed(func(m *model.Snapshot) { m.Team[0].Tasks = m.Team[0].Tasks[:2] })
	if s.crewKeyAt() != "mobile/dark-icons" {
		t.Errorf("the row moved to %q", s.crewKeyAt())
	}
	s.feed(func(m *model.Snapshot) { m.Team[2].Tasks = m.Team[2].Tasks[:1] })
	if s.crewKeyAt() != "mobile" {
		t.Errorf("the task is gone, and the row is %q", s.crewKeyAt())
	}
}

// While its mate clears it, a task says so and cannot be cleared again.
func TestCrewSaysWhatIsCleared(t *testing.T) {
	s := newStage(t, "en", "")
	s.press("/a")
	s.fleet.Clear(context.Background(), []string{"mobile/dark-icons"})
	s.feed(nil)
	s.toCrew("mobile/dark-icons")
	s.wants("Clearing: the mate checks it once more")
	if s.press("/k"); s.wipe != nil {
		t.Errorf("%q is offered again", s.wipe)
	}
}

func TestChatClears(t *testing.T) {
	s := newStage(t, "vi", "").asks()
	s.press("/a")
	s.tell("việc nào dọn được?")
	if s.wipe != nil {
		t.Fatalf("a question opened the list: %q", s.wipe)
	}
	s.tell("dọn việc xong của mobile")
	if !slices.Equal(s.wipe, []string{"mobile/dark-icons"}) {
		t.Fatalf("%q", s.wipe)
	}
	s.press("n")
	s.tell("dọn hết việc đã xong")
	if len(s.wipe) != 3 {
		t.Errorf("%q", s.wipe)
	}
	x := &asked{}
	s.wipe = nil
	s.ui.asks["team"] = append(s.ui.asks["team"], x)
	if s.proposeClear(x, []string{"shop-api/refunds"}); s.wipe != nil || x.err == "" {
		t.Error("the agent named a task that waits, and it is offered")
	}
}

// Nothing that matters is cut, from a phone to a wide window.
func TestCrewFitsEveryWidth(t *testing.T) {
	for _, w := range []int{45, 100, 150, 170} {
		s := newStage(t, "vi", "")
		s.press("/a")
		s.toCrew("mobile/store-beta")
		screen := s.paint(w, 60).String()
		for _, word := range []string{"shop-api", "laptop-2", "Danh sách đơn nhanh hơn", "reviewer", "XONG - DỌN ĐƯỢC", "dọn được", "Chưa dọn được"} {
			if !strings.Contains(screen, word) {
				t.Errorf("%d columns: no %q\n%s", w, word, screen)
			}
		}
	}
}
