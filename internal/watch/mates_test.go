package watch

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Huy-Hieuu/quarterdeck/internal/model"
)

// to chooses the row of the tasks with this title, when there is one.
func (s *stage) to(title string) {
	s.Helper()
	for range 60 {
		if r := s.mateRowAt(); r != nil && r.title == title {
			return
		}
		s.press("down")
	}
}

// crowd is a snapshot in which the first mate has a lot of everything.
func (s *stage) crowd() {
	s.feed(func(n *model.Snapshot) {
		now := s.clock.Unix()
		for i := range 5 {
			n.Plan.Work = append(n.Plan.Work,
				model.Job{Title: fmt.Sprint("Runs ", i), State: "running", At: now - 600},
				model.Job{Title: fmt.Sprint("Parked ", i), State: "others", Waits: "review", At: now - 7200},
				model.Job{Title: fmt.Sprint("Yours ", i), State: "you", Act: "look at it"},
				model.Job{Title: fmt.Sprint("Over ", i), State: "done", At: now - int64(i+1)*3600})
		}
	})
}

func TestTasksAtRestAreShort(t *testing.T) {
	s := newStage(t, "en", "")
	s.crowd()
	s.press("/t", "down")
	b := s.mates()
	if len(b.lanes) < 3 {
		t.Fatalf("%d mates", len(b.lanes))
	}
	for i, l := range b.lanes {
		var shown [parts]int
		done, folded := 0, 0
		for _, r := range b.rows[l.from:l.to] {
			switch {
			case r.rest != "":
				folded++
			case r.more > 0:
			case r.state == model.Wait || r.state == model.Planned:
				t.Errorf("%s: %q is %s and takes a row at rest", l.name, r.title, r.state)
			case r.state == model.Done:
				done++
			default:
				shown[r.part]++
			}
			if r.part == partDoing && r.whole() && r.state != model.Run {
				t.Errorf("%s: %q does not run and stands under doing", l.name, r.title)
			}
		}
		for k, n := range shown {
			if n > partMost {
				t.Errorf("%s: %d rows of part %d", l.name, n, k)
			}
		}
		if done > partMost {
			t.Errorf("%s: %d finished rows", l.name, done)
		}
		if quiet := l.n[partWaiting] + l.n[partPlanned]; folded != btoi(quiet > 0) {
			t.Errorf("%s: %d folded lines for %d quiet rows", l.name, folded, quiet)
		}
		if i == 0 {
			continue
		}
		before := b.lanes[i-1]
		if before.n[partYou] < l.n[partYou] || before.n[partYou] == l.n[partYou] && before.n[partDoing] < l.n[partDoing] {
			t.Errorf("%s (%d for you, %d running) stands before %s (%d, %d)", before.name, before.n[partYou], before.n[partDoing], l.name, l.n[partYou], l.n[partDoing])
		}
	}
	first := b.lanes[0]
	if first.n[partDoing] < 5 || first.n[partWaiting] < 5 {
		t.Fatalf("the crowd is not with the first group: %+v", first.n)
	}
	screen := s.paint(150, 42).String()
	for _, want := range []string{"waiting " + num(first.n[partWaiting]), "+" + num(first.n[partDoing]-partMost) + " more", "This task"} {
		if !strings.Contains(screen, want) {
			t.Errorf("not on the screen: %q\n%s", want, screen)
		}
	}
	if strings.Contains(screen, "Parked 1") {
		t.Errorf("a parked row is on the screen at rest\n%s", screen)
	}
}

func TestOneMateOpensInFull(t *testing.T) {
	s := newStage(t, "en", "")
	s.crowd()
	s.press("/t")
	s.to("Runs 0")
	name := s.mateRowAt().mate
	s.press("enter")
	b := s.mates()
	if s.mateOpen != name || s.view != "tasks" {
		t.Fatalf("open: %q on %q, want %q", s.mateOpen, s.view, name)
	}
	if r := s.mateRowAt(); r == nil || r.title != "Runs 0" {
		t.Fatalf("the chosen row moved: %+v", r)
	}
	seen := map[string]bool{}
	for _, r := range b.rows {
		if r.mate != name || !r.whole() {
			t.Errorf("in the open mate: %+v", r)
		}
		seen[r.title] = true
	}
	for _, want := range []string{"Runs 4", "Parked 4", "Yours 4", "Over 4"} {
		if !seen[want] {
			t.Errorf("the open mate hides %q", want)
		}
	}
	s.to("Parked 2")
	if screen := s.paint(150, 42).String(); !strings.Contains(screen, " waits for ") {
		t.Errorf("the pane does not say what the row waits for\n%s", screen)
	}
	for _, back := range []string{"left", "esc"} {
		s.press(back)
		if s.mateOpen != "" || s.view != "tasks" {
			t.Fatalf("%s: open %q on %q", back, s.mateOpen, s.view)
		}
		if r := s.mateRowAt(); r == nil || r.mate != name {
			t.Fatalf("%s: the chosen row left its mate: %+v", back, r)
		}
		s.press("right")
		if s.mateOpen != name {
			t.Fatalf("→ did not open %q", name)
		}
	}
}

func TestBurn(t *testing.T) {
	const now = 1_800_000_000
	past := func(set func(age int) int) []int {
		p := make([]int, 72)
		for i := range p {
			p[i] = set(71 - i)
		}
		return p
	}
	hours := func(sec int64) float64 { return float64(sec) / 3600 }
	for _, c := range []struct {
		name       string
		left       int
		past       []int
		known      bool
		over, ends float64 // hours
	}{
		{"one reading", 40, past(func(age int) int { return map[bool]int{true: 40, false: -1}[age == 0] }), false, 0, 0},
		{"twenty minutes", 40, past(func(age int) int { return map[bool]int{true: 41, false: -1}[age <= 2] }), false, 0, 0},
		{"three points an hour", 40, past(func(age int) int { return 40 + age/2 }), true, 3, 40.0 / 9 * 3},
		{"filled an hour ago", 94, past(func(age int) int {
			if age > 6 {
				return 5
			}
			return 94 + age
		}), true, 1, 94.0 / 6},
		{"did not move", 40, past(func(int) int { return 40 }), true, 71.0 / 6, 0},
		{"one point in twelve hours", 40, past(func(age int) int { return 40 + btoi(age > 60) }), true, 71.0 / 6, 40 * 71.0 / 6},
	} {
		b := burnOf(&model.Account{Name: "a", Known: true, Left: c.left, Past: c.past}, now)
		ends := 0.0
		if b.ends > 0 {
			ends = hours(b.ends - now)
		}
		if b.known != c.known || !near(hours(b.over), c.over) || !near(ends, c.ends) {
			t.Errorf("%s: known %v over %.2fh ends in %.2fh, want %v %.2fh %.2fh", c.name, b.known, hours(b.over), ends, c.known, c.over, c.ends)
		}
	}
}

func near(a, b float64) bool { return a-b < .02 && b-a < .02 }

// Words in the box are no trap: after Esc the digits choose again, and a
// letter goes on with what was written.
func TestKeysAfterEscWithWordsInTheBox(t *testing.T) {
	s := newStage(t, "en", "")
	id := s.current().ID
	s.write("half a thought")
	s.press("esc")
	if s.typing != "" || s.drafts[id] != "half a thought" {
		t.Fatalf("after Esc: typing %q, kept %q", s.typing, s.drafts[id])
	}
	s.press("/")
	if !s.lead {
		t.Fatal("/ is a letter after Esc")
	}
	s.press("esc", "x")
	if got := s.field.String(); s.typing != "talk" || got != "half a thoughtx" {
		t.Fatalf("a letter does not go on: typing %q, %q", s.typing, got)
	}
	s.press("esc", "1")
	if s.held != id && len(s.past) == 0 || s.typing != "" {
		t.Fatalf("the digit chose nothing: held %q, typing %q, box %q", s.held, s.typing, s.field.String())
	}
}

func TestHowLongItLasts(t *testing.T) {
	s := newStage(t, "vi", "")
	s.asks()
	s.feed(func(n *model.Snapshot) {
		for i := range n.Accounts {
			a := &n.Accounts[i]
			a.Known, a.NoLogin, a.Low, a.Refill, a.Left, a.Past = true, false, false, 0, 60, make([]int, 72)
			a.Session, a.Week = nil, &model.Limit{Left: 60}
			for k := range a.Past {
				a.Past[k] = 60 + (71-k)/2 // three points an hour
			}
			if i == 1 {
				a.Past = nil // just seen for the first time
			}
		}
	})
	s.press("/q", "down")
	rows, _ := s.screenOf("quota")
	if len(rows.Rows) < 2 {
		t.Fatalf("%d accounts", len(rows.Rows))
	}
	got := map[bool]string{}
	for _, r := range rows.Rows {
		if r.Kind != "account" {
			continue
		}
		got[r.RunsOut != ""] = r.Estimate
	}
	if want := "hết sau khoảng 20 giờ, theo tốc độ 3 giờ qua"; got[true] != want {
		t.Errorf("with readings: %q, want %q", got[true], want)
	}
	if want := "chưa đủ số đo, hãy chờ khoảng một giờ nữa"; got[false] != want {
		t.Errorf("without readings: %q, want %q", got[false], want)
	}
	if screen := s.paint(150, 42).String(); !strings.Contains(screen, "hết trong 20 giờ") {
		t.Errorf("the row of the account does not say the estimate\n%s", screen)
	}
	s.feed(func(n *model.Snapshot) { // full again in two hours: it does not run out
		a := &n.Accounts[0]
		a.Known, a.NoLogin, a.Left, a.Refill, a.Past = true, false, 60, s.clock.Unix()+7200, make([]int, 72)
		for k := range a.Past {
			a.Past[k] = 60 + (71-k)/2
		}
	})
	rows, _ = s.screenOf("quota")
	for _, r := range rows.Rows {
		if want := "đủ dùng đến lúc đầy lại, theo tốc độ 3 giờ qua"; r.Key == s.snap.Accounts[0].Name && (r.Estimate != want || r.RunsOut != "") {
			t.Errorf("before a refill: %q until %q, want %q", r.Estimate, r.RunsOut, want)
		}
	}
}
