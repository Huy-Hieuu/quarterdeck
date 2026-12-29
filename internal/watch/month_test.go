package watch

import (
	"strings"
	"testing"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/model"
)

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.Local) }

func TestMonthEndsAndLeapDay(t *testing.T) {
	for _, c := range []struct {
		from time.Time
		by   int
		want time.Time
	}{
		{day(2028, 1, 31), 1, day(2028, 2, 29)}, // a leap year
		{day(2027, 1, 31), 1, day(2027, 2, 28)},
		{day(2028, 2, 29), 12, day(2029, 2, 28)},
		{day(2026, 3, 31), -1, day(2026, 2, 28)},
		{day(2026, 12, 15), 1, day(2027, 1, 15)},
		{day(2027, 1, 15), -1, day(2026, 12, 15)},
	} {
		if got := monthOn(c.from, c.by); !got.Equal(c.want) {
			t.Errorf("%s by %d is %s", c.from.Format("2006-01-02"), c.by, got.Format("2006-01-02"))
		}
	}
	for _, c := range []struct {
		in    time.Time
		start time.Time
		weeks int
	}{
		{day(2027, 2, 14), day(2027, 2, 1), 4},  // 28 days from a Monday
		{day(2026, 8, 31), day(2026, 7, 27), 6}, // 31 days from a Saturday
		{day(2028, 2, 29), day(2028, 1, 31), 5},
		{day(2026, 12, 24), day(2026, 11, 30), 5},
	} {
		start, weeks := monthWeeks(c.in)
		if !start.Equal(c.start) || weeks != c.weeks || start.Weekday() != time.Monday {
			t.Errorf("%s: from %s, %d weeks", c.in.Format("2006-01-02"), start.Format("2006-01-02"), weeks)
		}
	}
}

// screen is what the stage shows now.
func (s *stage) screen() string { return s.paint(s.w, s.h).String() }

func TestADayOfTheMonth(t *testing.T) {
	s := newStage(t, "en", "")
	s.press("/d")
	s.has(t, s.screen(), "Today · Thursday 24 December 2026", "December 2026", "[24]", "Mon", "Sun", "all done", "overdue")
	b := s.almanac()
	for d, want := range map[int]dayCount{
		22: {n: 2, done: 2},          // a date that was ticked off, and work that was done
		23: {n: 4, done: 2, late: 1}, // and one row whose day has passed
		24: {n: 9, done: 5, open: 1, late: 1},
		27: {n: 1}, // only an event of the calendar: nothing to tick
		28: {n: 2, open: 1},
	} {
		if got := b.count(day(2026, 12, d)); got != want {
			t.Errorf("the %d.: %+v", d, got)
		}
	}
	// What is overdue stays in sight on today, before the lines of today.
	lines := s.dayLines()
	if l := lines[0]; l.state != itLate || !l.day.Equal(day(2026, 12, 23)) || l.title != "New product photos" {
		t.Errorf("%+v", lines[0])
	}
	// An event has no done state: it is over, it runs, or it comes.
	states := map[string]int{}
	for _, l := range lines {
		states[l.title] = l.state
	}
	if states["Breakfast with the team"] != itPast || states["Winter market"] != itNow || states["Dentist"] != itNext || states["Call Mia about the contract"] != itOpen {
		t.Errorf("%v", states)
	}
	s.press("tab", "tab", "tab") // the breakfast
	if l := s.chosenLine(); l == nil || l.title != "Breakfast with the team" {
		t.Fatalf("%+v", l)
	}
	s.has(t, s.screen(), "08:00-09:00 · Work · passed")
	s.press("/x")
	if s.toast != s.words.T("tickPlain") {
		t.Errorf("an event was ticked off: %q", s.toast)
	}

	// The arrows choose a day, and two keys the month. One key is today again.
	for _, c := range []struct {
		key  string
		want time.Time
	}{
		{"right", day(2026, 12, 25)}, {"down", day(2027, 1, 1)}, {"left", day(2026, 12, 31)}, {"pgup", day(2026, 11, 30)},
		{"up", day(2026, 11, 23)}, {"pgdn", day(2026, 12, 23)}, {"pgdn", day(2027, 1, 23)}, {"home", day(2026, 12, 24)},
	} {
		if s.press(c.key); !s.theDay().Equal(c.want) {
			t.Fatalf("%s: %s", c.key, s.theDay().Format("2006-01-02"))
		}
	}
	s.clickOn("cal:2026-12-22")
	s.has(t, s.screen(), "Tuesday 22 December 2026", "Send the invoice to the baker", "done 16:40")
	if n := len(s.dayLines()); n != 2 || s.sel != -1 {
		t.Errorf("%d lines, row %d", n, s.sel)
	}
	s.clickOn("cal:next")
	s.has(t, s.screen(), "January 2027", "Friday 22 January 2027", "Nothing on this day")
	s.clickOn("cal:today")
	if !s.day.IsZero() {
		t.Error("today is kept as a day: at midnight it would be yesterday")
	}
	s.wait(10 * time.Hour) // past midnight
	if !s.theDay().Equal(day(2026, 12, 25)) {
		t.Error(s.theDay())
	}
}

func TestLeapDayAndZone(t *testing.T) {
	s := newStage(t, "en", "")
	s.clock = time.Date(2028, 2, 29, 23, 30, 0, 0, time.Local)
	s.feed(func(n *model.Snapshot) {
		n.Plan.Events = []model.Event{ // written in another zone: here it is half an hour into the next day
			{Title: "Night train", Start: time.Date(2028, 2, 29, 17, 0, 0, 0, time.UTC).Unix(), End: time.Date(2028, 2, 29, 18, 0, 0, 0, time.UTC).Unix()},
			{Title: "Until midnight", Start: day(2028, 2, 29).Add(22 * time.Hour).Unix(), End: day(2028, 3, 1).Unix()},
		}
	})
	s.press("/d")
	s.has(t, s.screen(), "Tuesday 29 February 2028", "[29]", "February 2028")
	titles := func(d time.Time) string {
		var out []string
		for _, l := range s.almanac().days[d.Unix()] {
			if strings.HasPrefix(l.key, "event/") {
				out = append(out, l.title)
			}
		}
		return strings.Join(out, ", ")
	}
	if got := titles(day(2028, 2, 29)); got != "Until midnight" {
		t.Error(got)
	}
	if got := titles(day(2028, 3, 1)); got != "Night train" {
		t.Error(got)
	}
	s.press("right")
	s.has(t, s.screen(), "March 2028", "Tomorrow · Wednesday 1 March 2028", "Night train")
}

// The month gets smaller before the day does, and at no size one lies on the
// other.
func TestMonthShrinks(t *testing.T) {
	s := newStage(t, "en", "")
	s.press("/d")
	for _, size := range [][2]int{{200, 50}, {110, 32}, {80, 30}, {45, 38}, {45, 19}, {30, 16}} {
		g := s.paint(size[0], size[1]).String()
		if !strings.Contains(g, "24") || !strings.Contains(g, "Today") {
			t.Errorf("%v has no today:\n%s", size, g)
		}
		for _, row := range strings.Split(g, "\n") {
			if strings.Contains(row, "Mon") && strings.Contains(row, "New product photos") && size[0] < 84 {
				t.Errorf("%v: the day lies on the month:\n%s", size, g)
			}
		}
	}
}
