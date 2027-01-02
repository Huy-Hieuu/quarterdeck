package say

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// The clock of web/static/common.js in Go. A test runs both and compares.

func date(s int64) time.Time { return time.Unix(s, 0) }

// HM is the time of day.
func HM(s int64) string { return date(s).Format("15:04") }

// Span is a length of time in one unit.
func (w *Words) Span(seconds int64) string {
	round := func(x float64) int { return int(math.Floor(x + .5)) }
	m := max(1, round(float64(seconds)/60))
	h, d := round(float64(m)/60), round(float64(m)/1440)
	switch {
	case m < 60:
		return strconv.Itoa(m) + w.units.Min
	case h < 24:
		return strconv.Itoa(h) + w.units.H
	case d == 1:
		return "1" + w.units.Day
	}
	return strconv.Itoa(d) + w.units.Days
}

// Day is a date without a year.
func (w *Words) Day(s int64) string {
	d := date(s)
	if len(w.mon) < 12 {
		return fmt.Sprintf("%d/%d", d.Day(), d.Month())
	}
	return fmt.Sprintf("%d %s", d.Day(), w.mon[d.Month()-1])
}

// dayOf counts days: 0 is today, 1 is tomorrow.
func dayOf(s, now int64) int {
	midnight := func(s int64) int64 {
		y, m, d := date(s).Date()
		return time.Date(y, m, d, 0, 0, 0, 0, time.Local).Unix()
	}
	return int(math.Round(float64(midnight(s)-midnight(now)) / 86400))
}

func (w *Words) dayName(s, now int64, long bool) string {
	switch n := dayOf(s, now); {
	case n == 0:
		return ""
	case n == 1 && long:
		return w.text["tmrLong"]
	case n == 1:
		return w.text["tmr"]
	case n > 1 && n < 7 && long:
		return w.weekdayLong[date(s).Weekday()]
	case n > 1 && n < 7:
		return w.weekday[date(s).Weekday()]
	}
	return w.Day(s)
}

// When is a time of day, with its day when that is not today.
func (w *Words) When(s, now int64, long bool) string {
	return strings.TrimSpace(HM(s) + " " + w.dayName(s, now, long))
}

// DayWord names a day: today, tomorrow with its date, else the weekday and
// the date.
func (w *Words) DayWord(s, now int64) string {
	d := date(s)
	n := dayOf(s, now)
	if n == 0 {
		return w.text["today"]
	}
	out := w.weekday[d.Weekday()] + " " + w.DayMonth(s)
	if n == 1 {
		return w.text["tomorrow"] + " · " + out
	}
	return out
}

// DayMonth is a date, the day first.
func (w *Words) DayMonth(s int64) string {
	if len(w.mon) < 12 {
		return date(s).Format("02/01")
	}
	return w.Day(s)
}

// Clock is the hour of something of today, and else its day.
func (w *Words) Clock(s, now int64) string {
	if dayOf(s, now) != 0 {
		return w.DayMonth(s)
	}
	return HM(s)
}

// Month is a month with its year, for the head of a calendar.
func (w *Words) Month(s int64) string {
	d := date(s)
	return fmt.Sprintf("%s %d", w.monthLong[d.Month()-1], d.Year())
}

// FullDate is a day with all that names it: the weekday, the day, the month
// and the year.
func (w *Words) FullDate(s int64) string {
	d := date(s)
	return fmt.Sprintf("%s %d %s", w.weekdayLong[d.Weekday()], d.Day(), w.Month(s))
}

// Weekday is the short name of the day.
func (w *Words) Weekday(s int64) string { return w.weekday[date(s).Weekday()] }

// DateWord is a day with its time, in as few words as it needs.
func (w *Words) DateWord(s, now int64, timed bool) string {
	if s == 0 {
		return w.text["noDay"]
	}
	day := w.Weekday(s) + " " + w.DayMonth(s)
	switch dayOf(s, now) {
	case 0:
		if timed {
			return HM(s)
		}
		return w.text["today"]
	case 1:
		day = w.text["tomorrow"]
	}
	if timed {
		day += " " + HM(s)
	}
	return day
}

// DayOf counts days: 0 is today, 1 is tomorrow.
func DayOf(s, now int64) int { return dayOf(s, now) }
