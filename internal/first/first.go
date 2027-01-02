// Package first says what stands on the first page: what the person must
// decide and do now, in an order that is fixed in code. The words of the rule
// are in the writing rules, internal/plain/rules.txt, and the tests hold both
// together.
package first

import (
	"cmp"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Thing is what waits for the person, as far as the order looks at it.
type Thing struct {
	Text  string // what the row says
	Where string // the client or the project it belongs to
	Due   string // until when, in the words of the writer
	Until int64  // or as a time, when a program wrote it
	At    int64  // when it was noted
	Over  bool   // what it waited for is over
}

// Tier is the group a thing stands in. The lowest comes first.
type Tier int

const (
	Dated Tier = iota // it has a date that is still ahead
	Heavy             // it names money, a client or PROD
	Plain             // the rest
	Later             // it cannot start yet
	Past              // its day has passed, or what it waited for is over
)

// Place is where a thing stands in the order.
type Place struct {
	Tier Tier
	When int64 // its deadline, 0 when it has none or when that is no day
	Hour bool  // the deadline names an hour
	at   int64
}

// Of finds the place of a thing. It asks no model and no clock but now.
func Of(x Thing, now int64) Place {
	d := day{end: x.Until, hour: x.Until > 0 && time.Unix(x.Until, 0).Format("15:04") != "23:59"}
	if d.end == 0 {
		d = read(x.Due, x.At)
	}
	p := Place{Tier: Plain, When: d.end, Hour: d.hour, at: x.At}
	switch {
	case x.Over, d.end > 0 && !d.starts && night(d.end) <= now:
		p.Tier = Past
	case d.starts && d.end > now:
		p.Tier = Later
	case d.end > 0 && !d.starts:
		p.Tier = Dated
	case heavy.MatchString(x.Text + " \n " + x.Where + " \n " + x.Due):
		p.Tier = Heavy
	}
	return p
}

// Compare puts the nearest deadline first, and without one the newest. What
// has passed stands with the newest day first.
func Compare(a, b Place) int {
	if a.Tier != b.Tier {
		return cmp.Compare(a.Tier, b.Tier)
	}
	switch a.Tier {
	case Dated, Later:
		return cmp.Or(cmp.Compare(a.When, b.When), cmp.Compare(b.at, a.at))
	case Past:
		return cmp.Or(cmp.Compare(b.When, a.When), cmp.Compare(b.at, a.at))
	}
	return cmp.Compare(b.at, a.at)
}

// edge and tail stand around a word: \b knows no letters with an accent.
const edge, tail = `(?:^|[^\pL\pN])`, `(?:$|[^\pL\pN])`

// heavy finds the words for money, a client and PROD.
var heavy = regexp.MustCompile(`(?i)` + edge + `(?:prod|production` +
	`|clients?|customers?|khách(?: hàng)?` +
	`|money|pay|paid|payments?|price|prices|cost|costs|invoices?|refunds?|budget|usd|vnd` +
	`|tiền|trả góp|thanh toán|hóa đơn|chi phí|báo giá|ngân sách)` + tail + `|\$ ?\d|\d ?\$`)

var (
	dmy      = regexp.MustCompile(`\b(\d{1,2})/(\d{1,2})(?:/(\d{4}))?\b`)
	ymd      = regexp.MustCompile(`\b(\d{4})-(\d{2})-(\d{2})\b`)
	hour     = regexp.MustCompile(`\b([01]?\d|2[0-4]):([0-5]\d)\b`)
	starting = regexp.MustCompile(`(?i)^\s*(?:sau|từ|after|from)\s+(?:ngày\s+|lúc\s+)?\d`)
	inDays   = regexp.MustCompile(`(?i)\b(\d{1,2}) (?:ngày nữa|ngày tới)|\bin (\d{1,2}) days?\b`)
	near     = regexp.MustCompile(`(?i)` + edge + `(?:(nay|today|tonight)|(mai|tomorrow))` + tail)
	weekday  = regexp.MustCompile(`(?i)` + edge + `(?:(chủ nhật|sunday)|(thứ hai|monday)|(thứ ba|tuesday)|(thứ tư|wednesday)|(thứ năm|thursday)|(thứ sáu|friday)|(thứ bảy|saturday))` + tail)
)

// day is a deadline as it was read.
type day struct {
	end    int64
	hour   bool
	starts bool // it says from when, not until when
}

// read finds the day in words such as "trước 13:30 30/12", "31/12" or "in 2
// days, 17:00". at is when they were written: a day without a year is the
// nearest one. Words without a day, such as "before the next deploy", give none.
func read(s string, at int64) (d day) {
	if s == "" {
		return d
	}
	from := time.Unix(at, 0)
	var on time.Time
	take := func(y, m, d int) { // the last day it names
		if t := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.Local); t.Day() == d && int(t.Month()) == m && t.After(on) {
			on = t
		}
	}
	num := func(s string) int { n, _ := strconv.Atoi(s); return n }
	for _, x := range ymd.FindAllStringSubmatch(s, -1) {
		take(num(x[1]), num(x[2]), num(x[3]))
	}
	for _, x := range dmy.FindAllStringSubmatch(s, -1) {
		y := num(x[3])
		if y == 0 {
			y = from.Year()
			switch far := time.Date(y, time.Month(num(x[2])), num(x[1]), 0, 0, 0, 0, time.Local).Sub(from); {
			case far < -183*24*time.Hour:
				y++
			case far > 183*24*time.Hour:
				y--
			}
		}
		take(y, num(x[2]), num(x[1]))
	}
	if on.IsZero() {
		next := func(n int) { take(from.Year(), int(from.Month()), from.Day()); on = on.AddDate(0, 0, n) }
		if x := inDays.FindStringSubmatch(s); x != nil {
			next(num(x[1] + x[2]))
		} else if x := near.FindStringSubmatch(s); x != nil {
			next(min(len(x[2]), 1))
		} else if x := weekday.FindStringSubmatch(s); x != nil {
			for i, name := range x[1:] {
				if name != "" {
					next((i - int(from.Weekday()) + 7) % 7)
				}
			}
		} else {
			return d
		}
	}
	d.starts = starting.MatchString(s)
	y, m, dd := on.Date()
	if x := hour.FindAllStringSubmatch(s, -1); x != nil {
		last := x[len(x)-1]
		d.hour = true
		d.end = time.Date(y, m, dd, num(last[1]), num(last[2]), 0, 0, time.Local).Unix()
		return d
	}
	d.end = time.Date(y, m, dd+1, 0, 0, 0, 0, time.Local).Unix() - 1
	return d
}

// night is the end of the day of a deadline. A deadline at midnight belongs to
// the day before it.
func night(s int64) int64 {
	y, m, d := time.Unix(s-1, 0).Date()
	return time.Date(y, m, d+1, 0, 0, 0, 0, time.Local).Unix()
}

var number = regexp.MustCompile(`^(.*\S)\s*\(((?:\p{Lu}+ )?[^()\s]*\d[^()]*)\)\s*([?!.]?)$`)

// Split takes the number of a change or a ticket off the end of a row, where
// the rules put it: "Merge the new menu (1482)?". ref is "" when there is none.
func Split(s string) (words, ref string) {
	if x := number.FindStringSubmatch(strings.TrimSpace(s)); x != nil {
		return x[1] + x[3], x[2]
	}
	return s, ""
}
