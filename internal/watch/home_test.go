package watch

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/deck"
	"github.com/Huy-Hieuu/quarterdeck/internal/first"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/say"
	"github.com/Huy-Hieuu/quarterdeck/internal/tty"
)

// firstStage is the first page over one matter with these items.
func firstStage(t *testing.T, w, h int, items ...model.Item) *stage {
	s := stageWith(t, "vi", "dem", true)
	s.w, s.h = w, h
	s.feed(func(x *model.Snapshot) {
		noAsks(x)
		m := &x.Matters[slices.IndexFunc(x.Matters, func(m model.Matter) bool { return m.ID == "dana" })]
		m.Group, m.Items = "", items
		deck.Questions(x, "first mate")
	})
	s.openFirst("")
	s.paint(w, h)
	s.wait(time.Second)
	return s
}

func asks(id, q, due string, at int64) model.Item {
	return model.Item{ID: id, Kind: model.ItemYou, Text: q, Due: due, At: at,
		Ask: &model.Question{Kind: model.AskYesNo, Q: q, Options: []model.Choice{{Label: "Có", Reply: "có"}, {Label: "Không", Reply: "không"}}}}
}

// before reports whether these words stand on the screen in this order.
func (s *stage) before(words ...string) {
	s.T.Helper()
	text, at := s.paint(s.w, s.h).String(), 0
	for _, w := range words {
		i := strings.Index(text[at:], w)
		if i < 0 {
			s.T.Fatalf("no %q after the others\n%s", w, text)
		}
		at += i + len(w)
	}
}

// Of any number of things the first page shows five of a group and says how
// many more there are, and it never has to be scrolled.
func TestTheFirstPageFitsOnOneScreen(t *testing.T) {
	now := time.Date(2026, 12, 24, 14, 19, 0, 0, time.Local).Unix()
	var items []model.Item
	for i := range 40 {
		items = append(items, asks(fmt.Sprintf("q%d", i), fmt.Sprintf("Chọn mẫu số %d cho trang đặt bánh của tiệm bên sông?", i+1), "", now-int64(60*(i+1))),
			model.Item{ID: fmt.Sprintf("t%d", i), Kind: model.ItemYou, At: now - int64(60*(i+1)), Text: "Gọi", Do: fmt.Sprintf("Gọi cho tiệm số %d để hỏi giờ mở cửa ngày lễ", i+1)})
	}
	items = append(items, asks("late", "Gửi thiệp cho mọi người?", "20/12", now-9*24*3600), asks("soon", "Đặt hoa cho tiệm?", "trước 10:00 26/12", now-9*24*3600),
		asks("prod", "Chuyển trang mới lên PROD (1482)?", "", now-8*24*3600))
	for _, size := range [][2]int{{170, 50}, {100, 40}, {48, 40}} {
		s := firstStage(t, size[0], size[1], items...)
		if pg := s.middle(); rowsOf(pg.rows) > s.midH {
			t.Errorf("%v: %d rows, and room for %d", size, rowsOf(pg.rows), s.midH)
		}
		s.before("Cần quyết định", "Đặt hoa cho tiệm?", "10:00 26/12", "Chuyển trang mới lên PROD? 1482", "Chọn mẫu số 1 ", "Chọn mẫu số 2 ", "bấm /s",
			"Cần làm", "Gọi cho tiệm số 1 ", "Gọi cho tiệm số 2 ", "bấm . để xem", "Đang hỏng", "1 mục đã qua ngày, còn cần không? Bấm /j")
		text := s.paint(s.w, s.h).String()
		if strings.Contains(text, "Gửi thiệp") || strings.Contains(text, "mẫu số 4 ") {
			t.Errorf("%v: more is on the page than belongs there\n%s", size, text)
		}
		if size[0] > 48 {
			s.has(t, text, "còn 37, bấm /s", "còn 35, bấm . ")
		}
	}
}

// Nothing waits, and nothing is broken: the page says that in words.
func TestTheFirstPageWithNothing(t *testing.T) {
	s := firstStage(t, 100, 40)
	for i := range s.snap.Tasks {
		s.snap.Tasks[i].State = model.Wait
	}
	s.stale()
	s.before("Không có câu hỏi nào", "không có việc nào", "Không có gì hỏng")
	if text := s.paint(s.w, s.h).String(); strings.Contains(text, "đã qua ngày") {
		t.Errorf("it names an empty group\n%s", text)
	}
}

// A row leads to its question, and Esc leads back to the row. No digit answers
// on a page that shows no answers.
func TestARowOfTheFirstPageOpens(t *testing.T) {
	s := firstStage(t, 170, 50, asks("a", "Chọn màu xanh?", "", 30), asks("b", "Chọn màu đỏ?", "", 20),
		model.Item{ID: "c", Kind: model.ItemYou, At: 10, Do: "Gọi cho Dana", Text: "Gọi cho Dana trước 5 giờ, số máy ở cuối hợp đồng."})
	s.key(tty.Key{Rune: '1'})
	if s.busy || s.held != "" || !s.onFirst() {
		t.Fatalf("a digit answered %q on the first page", s.held)
	}
	s.press("down", "enter")
	s.isOpen("Chọn màu đỏ?")
	if s.matter != homeAll {
		t.Fatalf("the question opened on %q", s.matter)
	}
	s.press("esc")
	if h := s.chosenHalt(); !s.onFirst() || h == nil || h.text != "Chọn màu đỏ?" {
		t.Fatalf("Esc went to %q, row %v", s.matter, h)
	}
	s.press("down", "enter")
	if text := s.paint(s.w, s.h).String(); !s.onFirst() || !strings.Contains(text, "số máy ở cuối hợp đồng") {
		t.Errorf("Enter does not show the whole task\n%s", text)
	}
	s.press(".")
	if s.matter != homeAll || !s.restOn {
		t.Errorf("the key of the tasks led to %q", s.matter)
	}
	s.press("esc")
	if !s.onFirst() {
		t.Errorf("Esc on the overview led to %q", s.matter)
	}
}

// What has passed stands apart and stays there until the person closes it: one
// key for one row, and a key that is held down closes no second one.
func TestWhatHasPassedWaitsForThePerson(t *testing.T) {
	now := time.Date(2026, 12, 24, 14, 19, 0, 0, time.Local).Unix()
	s := firstStage(t, 170, 50, asks("a", "Gửi thiệp?", "20/12", now-9*24*3600),
		model.Item{ID: "b", Kind: model.ItemYou, At: now - 60, Over: true, Do: "Nhắn khi về tới nhà", Text: "Nhắn khi về tới nhà"},
		model.Item{ID: "c", Kind: model.ItemYou, At: now - 60, Due: "24/12", Do: "Gọi cho Dana", Text: "Gọi cho Dana"})
	s.before("Gọi cho Dana", "hôm nay", "2 mục đã qua ngày")
	s.press("/j")
	s.before("Đã qua ngày, còn cần không?", "Gửi thiệp?", "20/12", "Nhắn khi về tới nhà")
	if h := s.chosenHalt(); h == nil || h.item == nil || h.item.ID != "a" {
		t.Fatalf("the first row is not chosen: %v", h)
	}
	s.key(tty.Key{Rune: ' '})
	if !s.busy {
		t.Fatal("the key closed nothing")
	}
	s.busy = false
	s.key(tty.Key{Rune: ' '})
	if s.busy {
		t.Fatal("the same press closed one more")
	}
	s.press("down")
	s.key(tty.Key{Rune: ' '})
	if !s.busy {
		t.Fatal("the next row does not close")
	}
	s.busy = false
	s.press("esc")
	if h := s.chosenHalt(); !s.onFirst() || h == nil || h.key != homePast {
		t.Errorf("Esc led to %q, row %v", s.matter, h)
	}
}

// The web page and the overview take their rows from first.Page. They must
// name the same things in the same order as the live view.
func TestTheLiveViewHasTheRowsOfTheOtherPages(t *testing.T) {
	now := time.Date(2026, 12, 24, 14, 19, 0, 0, time.Local).Unix()
	check := func(s *stage, page *model.First) {
		t.Helper()
		names := func(groups ...[]model.FirstRow) (out []string) {
			for _, rows := range groups {
				for _, r := range rows[:min(len(rows), first.Most)] {
					out = append(out, r.Text)
				}
			}
			return out
		}
		shown := func(list []halt) (out []string) {
			for _, h := range list {
				if h.key != homePast {
					out = append(out, h.text)
				}
			}
			return out
		}
		s.midH = 100 // room for every row
		if got, want := shown(s.firstPage(firstWide).halts), names(page.Asks, page.Do, page.Bad); !slices.Equal(got, want) {
			t.Errorf("the live view has\n%q\nthe other pages\n%q", got, want)
		}
		if got, want := shown(s.pastPage(firstWide).halts), names(page.Past); !slices.Equal(got, want) {
			t.Errorf("passed: the live view has\n%q\nthe other pages\n%q", got, want)
		}
	}
	s, page := stageWith(t, "vi", "dem", true), (*model.First)(nil)
	s.feed(func(x *model.Snapshot) {
		say.Fill(x)
		page = first.Page(x, "", s.words)
	})
	check(s, page)
	s = firstStage(t, 170, 50, asks("late", "Gửi thiệp?", "20/12", now-9*24*3600), asks("soon", "Đặt hoa?", "trước 10:00 26/12", now-9*24*3600), asks("prod", "Chuyển lên PROD?", "", now-8*24*3600),
		model.Item{ID: "b", Kind: model.ItemYou, At: now - 60, Over: true, Do: "Nhắn khi về tới nhà", Text: "Nhắn khi về tới nhà"},
		model.Item{ID: "c", Kind: model.ItemYou, At: now - 60, Due: "24/12", Do: "Gọi cho Dana", Text: "Gọi cho Dana"},
		model.Item{ID: "d", Kind: model.ItemDraft, At: now - 30, Text: "Chào Dana. Bánh đã xong.", Body: "Chào Dana."})
	check(s, first.Page(s.snap, "", s.words))
}
