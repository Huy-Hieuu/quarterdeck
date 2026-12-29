package plan

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/model"
)

// A Thursday, 10:40.
var now = time.Date(2026, 12, 24, 10, 40, 0, 0, time.FixedZone("test", 7*3600))

func TestParse(t *testing.T) {
	for _, c := range []struct{ lang, in, when, title string }{
		{"vi", "gọi Mia thứ 6 21h", "2026-12-25T21:00", "Gọi Mia"},
		{"vi", "họp ra mắt 28/12 9h30", "2026-12-28T09:30", "Họp ra mắt"},
		{"vi", "mai 8h chạy bộ", "2026-12-25T08:00", "Chạy bộ"},
		{"vi", "Mai 8h chạy bộ", "2026-12-25T08:00", "Chạy bộ"}, // a phone writes the first letter large
		{"vi", "gọi Mai 15h", "2026-12-24T15:00", "Gọi Mai"},
		{"vi", "gọi Mai mai 15h", "2026-12-25T15:00", "Gọi Mai"},
		{"vi", "chủ nhật ăn tối với mẹ", "2026-12-27", "Ăn tối với mẹ"},
		{"vi", "cn 9h chợ", "2026-12-27T09:00", "Chợ"},
		{"vi", "nộp báo cáo t2 tuần sau", "2027-01-04", "Nộp báo cáo"},
		{"vi", "mua hoa hôm nay", "2026-12-24", "Mua hoa"},
		{"vi", "trả sách mốt", "2026-12-26", "Trả sách"},
		{"vi", "uống thuốc 9h", "2026-12-25T09:00", "Uống thuốc"}, // nine has passed
		{"vi", "nghĩ tên cho quán", "", "Nghĩ tên cho quán"},
		{"vi", "gia hạn 5/1", "2027-01-05", "Gia hạn"}, // next year
		{"vi", "gia hạn 31/2", "", "Gia hạn 31/2"},
		{"vi", "bánh 25h", "", "Bánh 25h"},
		{"en", "call Dana friday 3pm", "2026-12-25T15:00", "Call Dana"},
		{"en", "lunch with Mai at 12:15 am tomorrow", "2026-12-25T00:15", "Lunch with Mai"},
		{"en", "send mai the plan", "", "Send mai the plan"},
		{"en", "dentist next week", "2026-12-31", "Dentist"},
		{"en", "thursday", "2026-12-31", ""},
		{"en", "sat 10:00 market", "2026-12-26T10:00", "Market"},
	} {
		l := Parse(c.in, now, c.lang)
		got := ""
		if !l.When.IsZero() {
			got = l.When.Format(dayOnly)
			if l.Timed {
				got = l.When.Format(stamp)
			}
		}
		if got != c.when || l.Title != c.title {
			t.Errorf("%s %q: %q %q, want %q %q", c.lang, c.in, got, l.Title, c.when, c.title)
		}
	}
	// Some keyboards send an accent on its own after its letter.
	if l := Parse("go\u0323i Mia thu\u031b\u0301 6 21h", now, "vi"); l.Title != "Go\u0323i Mia" || l.When.Format(stamp) != "2026-12-25T21:00" {
		t.Errorf("%+v", l)
	}
}

func TestBook(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", "dates.jsonl")
	b := &Book{Path: path}
	list := func(b *Book, file ...model.Date) string {
		all, err := b.Merge(file, now)
		if err != nil {
			t.Fatal(err)
		}
		var s []string
		for _, d := range all {
			at := "-"
			if d.When > 0 {
				at = time.Unix(d.When, 0).In(now.Location()).Format("02 15:04")
			}
			s = append(s, d.Title+" "+at)
		}
		return strings.Join(s, ", ")
	}
	id, err := b.Add("gọi Mia thứ 6 21h", "vi", now)
	if err != nil {
		t.Fatal(err)
	}
	b.Add("mua hoa", "vi", now)
	file := model.Date{ID: "w1", Title: "Launch", When: now.Add(time.Hour).Unix(), Timed: true}
	if got := list(b, file); got != "Launch 24 11:40, Gọi Mia 25 21:00, Mua hoa -" {
		t.Error(got)
	}
	d := model.Date{ID: id, Title: "Gọi Mia", Raw: "gọi Mia thứ 6 21h"}
	if err := b.Edit(d, "gọi Mia 28/12 8h", "vi", now); err != nil {
		t.Fatal(err)
	}
	b.Move(file, now.Add(2*time.Hour), now)
	if got := list(b, file); got != "Launch 24 12:40, Gọi Mia 28 08:00, Mua hoa -" {
		t.Error(got)
	}
	b.End(id, true, now)
	b.End("w1", true, now)
	if got := list(b, file); got != "Mua hoa -" {
		t.Error(got)
	}
	// What was ticked off is kept with the time of it, and with its last words.
	closed := b.Closed([]model.Date{file}, now)
	if len(closed) != 2 || closed[0].Title != "Launch" || closed[0].When != now.Add(2*time.Hour).Unix() || closed[1].Title != "Gọi Mia" ||
		closed[0].Done != now.Truncate(time.Minute).Unix() || closed[1].Done != closed[0].Done {
		t.Errorf("%+v", closed)
	}
	if !b.Said("w1") || b.Said("w2") {
		t.Error("what was said about a date of the work file")
	}
	b.Restore(id, now)
	b.Restore("w1", now)
	want := "Launch 24 11:40, Gọi Mia 28 08:00, Mua hoa -"
	if got := list(b, file); got != want {
		t.Error(got)
	}
	if closed := b.Closed([]model.Date{file}, now); len(closed) != 0 {
		t.Errorf("open again, and still ticked off: %+v", closed)
	}
	if err := b.End("dnone", true, now); err != ErrNoDate {
		t.Error(err)
	}

	// Another process reads the same. Half a line after a crash costs only itself.
	f, _ := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString(`{"id":"d9","add":"2026-12`)
	f.Close()
	c := &Book{Path: path}
	if got := list(c, file); got != want {
		t.Error(got)
	}
	if _, err := c.Add("sau sự cố", "vi", now); err != nil {
		t.Fatal(err)
	}
	if got := list(b, file); got != want+", Sau sự cố -" {
		t.Error(got)
	}
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o600 {
		t.Error(fi.Mode())
	}
}

func TestReadWork(t *testing.T) {
	p, _, err := Read([]byte(`{"checked":"2026-12-24T10:38","extra":1,"dates":[
	{"when":"2026-12-28","title":"Launch \u001b[2J","who":"Dana"},{"when":"2026-12-25T09:30","title":"Call","who":"you"},{"when":"some day","title":"Later"},{"when":"2026-12-25"}],
	"work":[{"title":"Page","state":"done","at":"2026-12-23","proof":"https://example.com/1"},{"title":"Bad link","state":"done","proof":"javascript:1"},{"title":"Odd","state":"flying"},{"state":"done"}]}`), now.Location())
	if err != nil || len(p.Dates) != 3 || len(p.Work) != 2 {
		t.Fatalf("%+v %v", p, err)
	}
	if d := p.Dates; d[0].Title != "Call" || !d[0].Yours || !d[0].Timed || strings.Contains(d[1].Title, "\x1b") || d[1].Who != "Dana" || d[1].Timed || d[2].When != 0 {
		t.Errorf("%+v", d)
	}
	if p.Work[0].Proof == nil || p.Work[1].Proof != nil || p.Work[0].Checked != p.Checked || p.Checked != now.Unix()-120 {
		t.Errorf("%+v", p.Work)
	}
	if _, _, err := Read([]byte(`[1]`), now.Location()); err == nil {
		t.Error("a list is no work file")
	}
}

// An answer has at most four lines, and none is nothing to read.
func TestReadAnswers(t *testing.T) {
	p, _, err := Read([]byte(`{"work":[
	{"title":"Restore","state":"done","ask":"Does it\u001b[2J work?","news":["Yes.","","b","c","d"],"unread":true},
	{"title":"Empty","state":"running","news":[" "],"unread":true},
	{"title":"Old","state":"done","news":["Yes."]}]}`), now.Location())
	if err != nil || len(p.Work) != 3 {
		t.Fatalf("%+v %v", p, err)
	}
	if x := p.Work[0]; !x.Unread || strings.Contains(x.Mine, "\x1b") || !strings.HasPrefix(x.Mine, "Does it") || strings.Join(x.Says, "|") != "Yes.|b|c" {
		t.Errorf("%+v", x)
	}
	if p.Work[1].Unread || p.Work[2].Unread {
		t.Errorf("%+v", p.Work)
	}
}

// A row that waits for the person may have the fields of a card. One mistake in
// them costs the choices, never the row.
func TestReadChoicesOfARow(t *testing.T) {
	b := []byte(`{"work":[
	{"id":"photo","title":"Which photo?","group":"Shop","state":"you","card":"a/b","why":"It is missing.","about":"We sell bread.","wait":"The queue stays.","because":"Fast.","now":["Page","Photo"],"options":[{"label":"Bread","why":"fast","gain":"More bread","lose":"Money","recommended":true,"flow":["Use it","Go live"],"end":{"text":"Today","tone":"good"}},{"label":"Bakers","gain":"More bread","lose":"Money","reply":"bakers","flow":["Take it","Go live"],"end":{"text":"Later"}}]},
	{"title":"Bad","state":"you","date":"2026-12-24","options":[{"why":"no label"}]},
	{"title":"Small","state":"you","group":"Shop","about":"We sell bread.","wait":"The queue stays.","options":[{"label":"Yes","gain":"More bread","lose":"Money"},{"label":"No","gain":"More bread","lose":"Money"}]},
	{"title":"Plain","state":"you","date":"2026-12-24T15:00"}]}`)
	p, bad, err := Read(b, now.Location())
	if err != nil || bad != 1 || len(p.Work) != 4 {
		t.Fatalf("%v, %d bad, %+v", err, bad, p)
	}
	x := p.Work[0]
	if x.ID != "photo" || x.Card != "a/b" || x.Own == nil || x.Own.Why != "It is missing." || len(x.Own.Now) != 2 || x.Own.Options[0].Reply != "Bread" || x.Own.Options[0].End == nil {
		t.Errorf("%+v %+v", x, x.Own)
	}
	if x := p.Work[1]; x.Own != nil || x.Due-x.When != 86400-1 {
		t.Errorf("%+v", x)
	}
	if x := p.Work[3]; x.Due != x.When {
		t.Errorf("%+v", x)
	}
	if says, ok := Check(b); !ok || len(says) != 1 || !strings.Contains(says[0], "Bad: option 1 has no label") {
		t.Errorf("%q %v", says, ok)
	}
	if _, ok := Check([]byte(`{"id":"a/b","question":"Go?"}`)); ok {
		t.Error("a card is no work file")
	}
}
