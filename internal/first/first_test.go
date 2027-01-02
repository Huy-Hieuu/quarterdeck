package first

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/plain"
)

func at(s string) int64 {
	t, err := time.ParseInLocation("2006-01-02 15:04", s, time.Local)
	if err != nil {
		panic(err)
	}
	return t.Unix()
}

// The day stands in words that a person wrote. What is no day must not become one.
func TestRead(t *testing.T) {
	const wrote = "2026-12-30 09:00" // a Wednesday
	for _, x := range []struct {
		words, end   string
		hour, starts bool
	}{
		{"trước 13:30 30/12", "2026-12-30 13:30", true, false},
		{"sáng 31/12", "2026-12-31 23:59", false, false},
		{"trong ngày 02/01/2027", "2027-01-02 23:59", false, false},
		{"trước 07:00 07/01", "2027-01-07 07:00", true, false}, // the year after
		{"2027-01-05", "2027-01-05 23:59", false, false},
		{"30/12 hoặc 02/01", "2027-01-02 23:59", false, false}, // the last one it names
		{"sau 20:12 05/01/2027", "2027-01-05 20:12", true, true},
		{"sau cuộc gọi 31/12", "2026-12-31 23:59", false, false}, // the day of the call, not a start
		{"in 2 days, 17:00", "2027-01-01 17:00", true, false},
		{"2 ngày nữa", "2027-01-01 23:59", false, false},
		{"tối nay", "2026-12-30 23:59", false, false},
		{"tomorrow 9:00", "2026-12-31 09:00", true, false},
		{"Friday", "2027-01-01 23:59", false, false},
		{"thứ Tư", "2026-12-30 23:59", false, false}, // the same day
		{"trước lần deploy tới", "", false, false},
		{"khi rảnh", "", false, false},
		{"45/13", "", false, false},
		{"", "", false, false},
	} {
		d := read(x.words, at(wrote))
		end := ""
		if d.end > 0 {
			end = time.Unix(d.end, 0).Format("2006-01-02 15:04")
		}
		if end != x.end || d.hour != x.hour || d.starts != x.starts {
			t.Errorf("%q: %q hour %v starts %v, want %q %v %v", x.words, end, d.hour, d.starts, x.end, x.hour, x.starts)
		}
	}
	if d := read("sáng 31/12", at("2027-01-02 08:00")); time.Unix(d.end, 0).Year() != 2026 {
		t.Error("a day just before it was written is not of the year before")
	}
}

// The order is the one the rules name, and each of its lines has a thing here.
func TestOrder(t *testing.T) {
	now := at("2027-01-02 17:00")
	old, new := at("2026-12-29 10:00"), at("2027-01-02 09:00")
	want := []Thing{
		{Text: "a date today", Due: "trước 13:30 02/01", At: old}, // its hour passed, its day did not
		{Text: "the nearest date", Due: "03/01", At: old},
		{Text: "a far date", Until: at("2027-01-08 23:59"), At: old},
		{Text: "a client", Where: "Khách hàng", At: new},
		{Text: "Trả 45 $ cho gói mới?", At: new - 1},
		{Text: "Deploy to PROD?", At: old},
		{Text: "new", At: new},
		{Text: "old, but production is not producer", Due: "khi rảnh", At: old - 1, Where: "producers"},
		{Text: "starts later on PROD", Due: "sau 20:12 05/01", At: new},
		{Text: "what it waited for is over", Over: true, Due: "after the 04/01 call", At: new},
		{Text: "its day passed", Due: "31/12", At: old},
		{Text: "its day passed before", Due: "sáng 30/12", At: new, Where: "Clients"},
	}
	want[7].Text = "old"
	tiers := []Tier{Dated, Dated, Dated, Heavy, Heavy, Heavy, Plain, Plain, Later, Past, Past, Past}
	got := slices.Clone(want)
	slices.Reverse(got)
	slices.SortStableFunc(got, func(a, b Thing) int { return Compare(Of(a, now), Of(b, now)) })
	for i := range want {
		if got[i].Text != want[i].Text {
			t.Errorf("place %d: %q, want %q", i, got[i].Text, want[i].Text)
		}
		if p := Of(want[i], now); p.Tier != tiers[i] {
			t.Errorf("%q is in group %d, want %d", want[i].Text, p.Tier, tiers[i])
		}
	}
	if Of(Thing{Due: "trước 00:00 03/01", At: old}, at("2027-01-03 00:00")).Tier != Past {
		t.Error("midnight belongs to the day before it")
	}
	// Nobody changes one without the other.
	rule := plain.Rules()
	last := -1
	for _, s := range []string{"a date that is still ahead", "money, a client or PROD", "the newest first", "cannot start yet", "passed"} {
		i := strings.Index(rule, s)
		if i <= last {
			t.Errorf("the rules do not name %q in this order", s)
		}
		last = i
	}
}

func TestSplit(t *testing.T) {
	for _, x := range [][3]string{
		{"Merge the new menu (1482)?", "Merge the new menu?", "1482"},
		{"Close the login ticket (SHOP-12, SHOP-14)", "Close the login ticket", "SHOP-12, SHOP-14"},
		{"Merge the installer (PR 40)?", "Merge the installer?", "PR 40"},
		{"Submit 1482", "Submit 1482", ""},
		{"Send the table (new)", "Send the table (new)", ""},
		{"Call Ana (the one from 3 to 4) today", "Call Ana (the one from 3 to 4) today", ""},
	} {
		if w, r := Split(x[0]); w != x[1] || r != x[2] {
			t.Errorf("%q: %q and %q", x[0], w, r)
		}
	}
}
