// Package plan reads what comes next and what is done: the work file the first
// mate writes, and the dates the person adds in one line of plain words.
package plan

import (
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/say"
)

// Line is what one line of words means.
type Line struct {
	When  time.Time // zero: no date was named
	Timed bool      // a time of day was named too
	Title string
}

const (
	start = `(^|\s)`
	end   = `(?:\s|$)`
)

var (
	timeRe    = regexp.MustCompile(start + `(?:luc\s+|at\s+)?(\d{1,2})\s?(?:h|g|gio|:)\s?(\d{2})?` + end)
	ampmRe    = regexp.MustCompile(start + `(?:at\s+)?(\d{1,2})(?::(\d{2}))?\s?([ap])m` + end)
	dateRe    = regexp.MustCompile(start + `(?:ngay\s+|on\s+)?(\d{1,2})/(\d{1,2})` + end)
	nextRe    = regexp.MustCompile(start + `(?:tuan sau|next week)` + end)
	weekdayRe = regexp.MustCompile(start + `(?:thu\s?([2-7])|t([2-7])|(chu nhat|cn))` + end)
	nameRe    = regexp.MustCompile(start + `(?:on\s+|next\s+)?(sunday|monday|tuesday|wednesday|thursday|friday|saturday)` + end)
	shortRe   = regexp.MustCompile(start + `(?:on\s+|next\s+)?(sun|mon|tue|wed|thu|fri|sat)` + end)
	dayRe     = regexp.MustCompile(start + `(hom nay|ngay mai|mai|mot|today|tomorrow)` + end)
	englishRe = regexp.MustCompile(start + `(today|tomorrow|tmr)` + end)
)

var weekdays = map[string]int{"sun": 0, "mon": 1, "tue": 2, "wed": 3, "thu": 4, "fri": 5, "sat": 6}

// Parse finds the day and the time in a line. The rest is the title. The
// Vietnamese words are read in Vietnamese only, because without their accents
// they look like names and English words.
func Parse(text string, now time.Time, lang string) Line {
	src := []rune(cell.Clean(text))
	// plain has one byte for each letter of the text, so a place in it is a
	// place in src. Accents on their own belong to the letter before.
	plain, from := make([]byte, 0, len(src)), make([]int, 0, len(src)+1)
	for i, r := range src {
		if unicode.In(r, unicode.Mn, unicode.Me) {
			continue
		}
		b := byte('_')
		if s := say.Bare(string(r)); len(s) == 1 {
			b = s[0]
		}
		plain, from = append(plain, b), append(from, i)
	}
	from = append(from, len(src))
	gone := make([]bool, len(src))
	find := func(re *regexp.Regexp) []string {
		m := re.FindSubmatchIndex(plain)
		if m == nil {
			return nil
		}
		out := make([]string, len(m)/2)
		for i := range out {
			if m[2*i] >= 0 {
				out[i] = string(plain[m[2*i]:m[2*i+1]])
			}
		}
		return out
	}
	take := func(re *regexp.Regexp) {
		m := re.FindSubmatchIndex(plain)
		for i := from[m[0]]; i < from[m[1]]; i++ {
			gone[i] = true
		}
		for i := m[0]; i < m[1]; i++ {
			plain[i] = ' '
		}
	}
	num := func(s string) int { n, _ := strconv.Atoi(s); return n }

	hour, minute := -1, 0
	if m := find(ampmRe); m != nil && num(m[2]) >= 1 && num(m[2]) <= 12 && num(m[3]) < 60 {
		hour, minute = num(m[2])%12, num(m[3])
		if m[4] == "p" {
			hour += 12
		}
		take(ampmRe)
	} else if m := find(timeRe); m != nil && num(m[2]) < 24 && num(m[3]) < 60 {
		hour, minute = num(m[2]), num(m[3])
		take(timeRe)
	}
	y, mo, d := now.Date()
	today := time.Date(y, mo, d, 0, 0, 0, 0, now.Location())
	passed := hour >= 0 && hour*60+minute <= now.Hour()*60+now.Minute()
	add := 0
	if find(nextRe) != nil {
		add = 7
		take(nextRe)
	}
	var day time.Time
	in := func(n int) { day = today.AddDate(0, 0, n) }
	weekday := func(w int) {
		n := (w - int(today.Weekday()) + 7) % 7
		if n == 0 && add == 0 && (hour < 0 || passed) {
			n = 7
		}
		in(n + add)
	}
	vi := lang == "vi"
	days := englishRe
	if vi {
		days = dayRe
	}
	// "gọi Mai 15h" is a call to Mai, "gọi Lan mai 15h" is one tomorrow. A name
	// is no day, but the word after it may be one. The first letter says nothing:
	// a phone writes it large.
	for m := days.FindSubmatchIndex(plain); m != nil && m[5]-m[4] == 3 && m[4] > 0 && src[from[m[4]]] == 'M'; m = days.FindSubmatchIndex(plain) {
		plain[m[4]] = '_'
	}
	if m := find(dateRe); m != nil && real(y, num(m[3]), num(m[2])) {
		day = time.Date(y, time.Month(num(m[3])), num(m[2]), 0, 0, 0, 0, now.Location())
		if day.Before(today) {
			day = time.Date(y+1, time.Month(num(m[3])), num(m[2]), 0, 0, 0, 0, now.Location())
		}
		take(dateRe)
	} else if m := find(weekdayRe); vi && m != nil {
		weekday(max(num(m[2]+m[3])-1, 0)) // "cn" has no number: Sunday
		take(weekdayRe)
	} else if m := find(nameRe); m != nil {
		weekday(weekdays[m[2][:3]])
		take(nameRe)
	} else if m := find(shortRe); !vi && m != nil {
		weekday(weekdays[m[2]])
		take(shortRe)
	} else if m := find(days); m != nil {
		switch m[2] {
		case "hom nay", "today":
			in(add)
		case "mot":
			in(2 + add)
		default:
			in(1 + add)
		}
		take(days)
	} else if add > 0 {
		in(add)
	} else if passed {
		in(1)
	} else if hour >= 0 {
		in(0)
	}
	var out Line
	var rest strings.Builder
	for i, r := range src {
		if gone[i] {
			r = ' '
		}
		rest.WriteRune(r)
	}
	title := []rune(strings.Trim(strings.Join(strings.Fields(rest.String()), " "), " ,.-"))
	if len(title) > 0 {
		title[0] = unicode.ToUpper(title[0])
	}
	out.Title = string(title)
	if !day.IsZero() {
		out.When, out.Timed = day, hour >= 0
		if out.Timed {
			y, mo, d := day.Date()
			out.When = time.Date(y, mo, d, hour, minute, 0, 0, now.Location())
		}
	}
	return out
}

// real reports a day that is in the calendar. The year is the present one or
// the next, so 29 February counts when either has it.
func real(year, month, day int) bool {
	if month < 1 || month > 12 || day < 1 {
		return false
	}
	for _, y := range []int{year, year + 1} {
		if time.Date(y, time.Month(month), day, 0, 0, 0, 0, time.UTC).Day() == day {
			return true
		}
	}
	return false
}
