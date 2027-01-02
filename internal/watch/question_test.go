package watch

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/card"
	"github.com/Huy-Hieuu/quarterdeck/internal/deck"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/tty"
)

// questioned is a stage with a matter that asks n small questions, each with two
// answers, and then one line of plain words.
func questioned(t *testing.T, n int) *stage {
	s := matterStage(t, "vi", "dem")
	s.asks()
	s.fill(n)
	s.openMatter("dana")
	s.paint(s.w, s.h)
	s.wait(time.Second)
	return s
}

// oldText is a line as it was written before questions had answers.
const oldText = "Bảng giá mới đang chờ: A giữ giá cũ thêm một mùa, B tăng nhẹ các loại bánh lớn, C đổi cả bảng; " +
	"tiệm bên sông muốn biết trước cuối tuần vì họ in thực đơn mới, còn hai tiệm kia chưa nói gì. Nhắn \"giữ giá cũ\" nếu không có gì khác."

func (s *stage) fill(n int) {
	s.feed(func(x *model.Snapshot) {
		noAsks(x)
		for i := range n {
			x.Asks = append(x.Asks, model.Ask{ID: fmt.Sprintf("dana-q%02d", i), Rev: "1", Agent: "first mate", Question: fmt.Sprintf("Câu hỏi số %d là gì?", i+1),
				Context: card.Context{Because: "Vì đó là cách ít việc nhất"}, Since: s.clock.Unix() - int64(60*(i+1)), // the newest is the first
				Options: []model.Option{{Label: "Đồng ý", Reply: "đồng ý", Rec: true, Effect: card.Effect{Does: "làm luôn hôm nay", Undo: "Hoàn tác lúc nào cũng được"}}, {Label: "Để vậy", Reply: "để vậy", Effect: card.Effect{Does: "không đổi gì"}}}})
		}
		m := &x.Matters[slices.IndexFunc(x.Matters, func(m model.Matter) bool { return m.ID == "dana" })]
		m.Match = append(m.Match, "dana-")
		m.Items = append(m.Items, model.Item{ID: "old", Kind: model.ItemYou, Text: oldText, At: s.clock.Unix() - int64(60*(n+1))})
		deck.Questions(x, "first mate")
	})
}

// noAsks takes all that waits for the person out of a snapshot.
func noAsks(x *model.Snapshot) {
	x.Asks, x.Plan = nil, nil
	for i := range x.Matters {
		x.Matters[i].Items = slices.DeleteFunc(slices.Clone(x.Matters[i].Items), func(i model.Item) bool { return i.Waits() })
	}
}

// asksOnly is a stage where one matter asks nothing but these items, on a
// screen of its own size.
func asksOnly(t *testing.T, w, h int, items ...model.Item) *stage {
	s := questioned(t, 0)
	s.w, s.h = w, h
	s.feed(func(x *model.Snapshot) {
		noAsks(x)
		m := &x.Matters[slices.IndexFunc(x.Matters, func(m model.Matter) bool { return m.ID == "dana" })]
		m.Items = items
		deck.Questions(x, "first mate")
	})
	s.openMatter("dana")
	s.paint(w, h)
	s.wait(time.Second)
	return s
}

func (s *stage) isOpen(question string) {
	s.T.Helper()
	s.paint(s.w, s.h)
	if a := s.asked(); a == nil || a.Question != question {
		s.T.Fatalf("open is %v, not %q", a, question)
	}
}

// A digit answers the question that is open on the page, and the next one
// opens. The same digit pressed twice in a row does not answer that one too.
func TestADigitAnswersOneQuestion(t *testing.T) {
	s := questioned(t, 3)
	s.isOpen("Câu hỏi số 1 là gì?")
	s.key(tty.Key{Rune: '1'})
	if !s.busy || s.held != "dana-q00" || s.chosen != 0 {
		t.Fatalf("the digit took nothing: held %q", s.held)
	}
	s.busy = false
	s.gives("dana-q00")
	s.isOpen("Câu hỏi số 2 là gì?")
	s.key(tty.Key{Rune: '1'}) // the second half of a double press
	s.wait(700 * time.Millisecond)
	s.key(tty.Key{Rune: '2'})
	if s.busy || s.held != "" || s.typing != "" {
		t.Fatalf("a digit in the same breath answered %q", s.held)
	}
	s.has(t, s.paint(s.w, s.h).String(), "Câu hỏi số 1 là gì? → Đồng ý", "hoàn tác")
	s.wait(200 * time.Millisecond)
	s.key(tty.Key{Rune: '2'})
	if !s.busy || s.held != "dana-q01" || s.chosen != 1 {
		t.Fatalf("a digit that is meant did nothing: held %q", s.held)
	}
}

// A question that goes away by itself leaves its place to another one: a digit
// that was on its way to the first must not answer the second.
func TestAQuestionThatChangesTakesNoDigit(t *testing.T) {
	s := questioned(t, 3)
	s.feed(func(x *model.Snapshot) {})
	s.fill(3)
	s.paint(s.w, s.h)
	s.wait(time.Second)
	s.snap.Asks[0].Fold = "closed"
	s.stale()
	s.isOpen("Câu hỏi số 2 là gì?")
	s.key(tty.Key{Rune: '1'})
	if s.busy {
		t.Fatal("the digit answered the question that came in its place")
	}
}

// Backspace on the page brings the question back where it was.
func TestTheLastAnswerIsTakenBackOnThePage(t *testing.T) {
	s := questioned(t, 3)
	s.press("right", "down")
	s.isOpen("Câu hỏi số 2 là gì?")
	s.gives("dana-q01")
	s.isOpen("Câu hỏi số 3 là gì?")
	s.done.back = func() {
		delete(s.answered, "dana-q01")
		s.backTo("dana-q01")
	}
	s.press("backspace")
	s.isOpen("Câu hỏi số 2 là gì?")
	if s.view != "matter" || s.matter != "dana" || s.canBack() {
		t.Fatalf("undo went to %q %q", s.view, s.matter)
	}
}

// A digit with letters after it is a message, and Enter answers nothing.
func TestLettersAndEnterAnswerNothing(t *testing.T) {
	s := questioned(t, 2)
	s.press("enter", "enter", "enter")
	if s.busy || s.held != "" {
		t.Fatal("Enter answered")
	}
	s.wait(time.Second)
	s.key(tty.Key{Rune: '1'})
	s.wait(100 * time.Millisecond)
	s.key(tty.Key{Rune: ' '})
	if s.rue == nil && s.typing == "" {
		t.Fatal("the digit of a message was kept as an answer")
	}

	for r := 'a'; r <= 'z'+3; r++ {
		k := r
		if r > 'z' {
			k = []rune("đăơ")[r-'z'-1]
		}
		s := questioned(t, 1)
		s.key(tty.Key{Rune: k})
		if s.typing != "ask" || string(s.field.text) != string(k) || s.busy {
			t.Errorf("%q opened %q with %q", k, s.typing, string(s.field.text))
		}
		s.has(t, s.paint(s.w, s.h).String(), "Câu hỏi số 1 là gì?")
	}
}

// Of many questions only a few are on the screen, the others are counted, and
// the arrows reach every one of them.
func TestThirtyQuestions(t *testing.T) {
	for _, size := range [][2]int{{150, 45}, {45, 45}} {
		s := questioned(t, 30)
		s.w, s.h = size[0], size[1]
		text := s.paint(s.w, s.h).String()
		if n := strings.Count(text, "Câu hỏi số"); n > foldMost+1 || n < 4 {
			t.Errorf("%v: %d questions are on the screen\n%s", size, n, text)
		}
		s.has(t, text, "câu hỏi nữa")
		s.press("right")
		for i := range 30 {
			s.isOpen(fmt.Sprintf("Câu hỏi số %d là gì?", i+1))
			text = s.paint(s.w, s.h).String()
			s.has(t, text, fmt.Sprintf("Câu hỏi số %d là gì?", i+1), "Để vậy")
			s.press("down")
		}
		s.isOpen("Bảng giá mới đang chờ")
	}
}

// The first page holds the questions of all matters, the one whose time ends
// first on top, each with its matter. An answer goes on to the next one, of
// whatever matter it is.
func TestAllQuestionsAreOnOnePage(t *testing.T) {
	for _, size := range [][2]int{{150, 45}, {45, 45}} {
		s := questioned(t, 30)
		x := *s.snap
		x.Matters[slices.IndexFunc(x.Matters, func(m model.Matter) bool { return m.ID == "dana" })].Match = []string{"dana-q0", "dana-q1"}
		x.Matters[slices.IndexFunc(x.Matters, func(m model.Matter) bool { return m.ID == "storage" })].Match = []string{"dana-q2"}
		x.Asks[29].Due = s.clock.Unix() + 3600
		s.update(&x)
		s.w, s.h = size[0], size[1]
		s.openMatter(homeAll)
		text := s.paint(s.w, s.h).String()
		s.wait(time.Second)
		s.isOpen("Câu hỏi số 30 là gì?")
		s.has(t, text, "◆ 31 câu hỏi chờ bạn", "◆ Tất cả", "Storage", "câu hỏi nữa")
		if s.w > 100 {
			s.has(t, text, "Có câu hỏi", "≡ Tất cả")
		}
		if n := strings.Count(text, "Câu hỏi số"); n > foldMost+2 || n < 4 { // one more in the line that tells of its time
			t.Errorf("%v: %d questions are on the screen\n%s", size, n, text)
		}
		s.key(tty.Key{Rune: '1'})
		s.key(tty.Key{Rune: '1'})
		if !s.busy || s.held != "dana-q29" {
			t.Fatalf("%v: 1 1 answered %q", size, s.held)
		}
		s.busy = false
		s.gives("dana-q29")
		s.isOpen("Câu hỏi số 1 là gì?")
		if s.matter != homeAll || s.view != "matter" {
			t.Errorf("%v: the answer led to %q %q", size, s.view, s.matter)
		}
		s.press("/v")
		if s.view != "" || s.cur != "dana-q00" {
			t.Fatalf("%v: /v shows %q %q", size, s.view, s.cur)
		}
		s.press("esc")
		s.isOpen("Câu hỏi số 1 là gì?")
		if s.matter != homeAll {
			t.Errorf("%v: Esc on the card led to %q", size, s.matter)
		}
		s.press(".")
		s.has(t, s.paint(s.w, s.h).String(), "Tổng quan")
		s.press("esc")
		s.isOpen("Câu hỏi số 1 là gì?")
	}
}

// What the person does by hand is no question: it is counted apart, has no
// answers, and /x ticks it off.
func TestAChoreIsNoQuestion(t *testing.T) {
	s := asksOnly(t, 150, 45,
		model.Item{ID: "q", Kind: model.ItemYou, Text: "Close it?"},
		model.Item{ID: "sign", Kind: model.ItemYou, Text: "Print page 3, sign it and send a photo of it", Do: "Sign page 3", Due: "Friday"})
	text := s.paint(s.w, s.h).String()
	s.has(t, text, "◆ 1 câu hỏi chờ bạn", "○ 1 việc bạn tự làm", ". 1 việc tự làm")
	if strings.Contains(text, "Sign page 3") {
		t.Errorf("the chore stands between the questions\n%s", text)
	}
	s.press(".")
	s.rowTo(0)
	s.has(t, s.paint(s.w, s.h).String(), "Việc bạn tự làm 1", "○ Sign page 3", "Friday")
	s.press("enter")
	s.has(t, s.paint(s.w, s.h).String(), "Print page 3, sign it and send a photo of it")
	if h := s.chosenHalt(); h == nil || !h.tick || h.item == nil || h.item.ID != "sign" {
		t.Fatalf("the chosen row is %+v", h)
	}
	s.press("/x")
	if !s.busy && len(s.ticked) == 0 {
		t.Error("/x did not tick the chore off")
	}
	s.busy = false
	s.press("1")
	if s.busy {
		t.Error("a digit answered a chore")
	}
}

// Bars stand only beside numbers that have a need to be measured against, and
// every bar marks it.
func TestBarsNeedANeed(t *testing.T) {
	num := func(n float64) *float64 { return &n }
	q := model.Question{Kind: model.AskChoose, Q: "Which plan?", Undo: model.UndoYes, Risk: "takes 10 minutes", Measure: "orders a day", Need: 2500, Options: []model.Choice{
		{Label: "Middle", Then: "$45 a month", Value: num(5000), Recommended: true}, {Label: "Small", Then: "$20 a month", Value: num(2000)}}}
	for _, w := range []int{150, 45} {
		s := asksOnly(t, w, 45, model.Item{ID: "q", Kind: model.ItemYou, Text: "Which plan?", Ask: &q})
		text := s.paint(s.w, s.h).String()
		s.has(t, text, "5.000", "2.000", "cần 2.500 orders a day", "$45 a month", "↶ Hoàn tác được: takes 10 minutes")
		if marks := strings.Count(text, "┃━") + strings.Count(text, "┃─"); w == 150 && marks != 2 {
			t.Errorf("%d bars mark what is needed\n%s", marks, text)
		}
		bare := q
		bare.Need, bare.Options = 0, []model.Choice{{Label: "Middle", Then: "$45 a month"}, {Label: "Small"}}
		s = asksOnly(t, w, 45, model.Item{ID: "q", Kind: model.ItemYou, Text: "Which plan?", Ask: &bare})
		if text := s.paint(s.w, s.h).String(); strings.Contains(text, "━") || strings.Contains(text, "cần") {
			t.Errorf("a bar without a number\n%s", text)
		}
	}
}

// A message is read before it goes, all of it, and a question whose answer
// cannot be taken back says so where it is open and where it is folded.
func TestAMessageIsReadBeforeItGoes(t *testing.T) {
	send := model.Item{ID: "mail", Kind: model.ItemDraft, Text: "Answer to Dana", Body: "First line.\n\nLast line.", Ask: &model.Question{Kind: model.AskSend, Q: "Send Dana the answer?", To: "Dana",
		Undo: model.UndoNo, Risk: "it stays sent", Options: []model.Choice{{Label: "Send", Reply: "send it", Recommended: true}, {Label: "Wait", Reply: "wait"}}}}
	for _, w := range []int{150, 45} {
		s := asksOnly(t, w, 45, send, model.Item{ID: "q", Kind: model.ItemYou, Text: "Close it?"})
		s.has(t, s.paint(s.w, s.h).String(), "Send Dana the answer?", "Gửi cho Dana", "│ First line.", "│ Last line.", "! Không hoàn tác được: it stays sent")
		s.press("right", "down")
		s.isOpen("Close it?")
		s.has(t, s.paint(s.w, s.h).String(), "→ Send !")
	}
}

// Words written before questions had answers take two lines and are whole
// behind Enter. Nothing is made up for them: the only answers are the reply
// they name themselves, and to have it written again.
func TestOldWordsAreFolded(t *testing.T) {
	for _, size := range [][2]int{{150, 45}, {45, 60}} {
		s := questioned(t, 0)
		s.w, s.h = size[0], size[1]
		text := s.paint(s.w, s.h).String()
		s.has(t, text, "Bảng giá mới đang chờ", "Đồng ý", "gửi \"giữ giá cũ\"", "Viết lại cho rõ", "Người viết chưa nói có hoàn tác")
		if strings.Contains(text, "nếu không có gì khác") || strings.Contains(text, "nên chọn") {
			t.Errorf("the words are not folded\n%s", text)
		}
		a := s.asked()
		s.press("1")
		if !s.busy || s.held != a.ID || s.chosen != 0 {
			t.Errorf("1 gave %q %d", s.held, s.chosen)
		}
		s = questioned(t, 0)
		s.w, s.h = size[0], size[1]
		s.press("2")
		if !s.busy || s.held != a.ID {
			t.Errorf("2 gave %q", s.held)
		}
		s = questioned(t, 0)
		s.w, s.h = size[0], size[1]
		s.press("enter")
		text = s.paint(s.w, s.h).String()
		s.has(t, strings.Join(strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune(" │▎▐┃‹\n", r) }), " "), "không có gì khác")
	}
}

// A press answers, opens another question, opens the details and the rest.
func TestQuestionsArePressed(t *testing.T) {
	for _, size := range [][2]int{{170, 50}, {45, 45}} {
		s := questioned(t, 3)
		s.w, s.h = size[0], size[1]
		press := func(words string) {
			t.Helper()
			s.wait(time.Second)
			y := s.rowOf(size, words)
			if y < 0 {
				t.Fatalf("%v: no %q on the screen\n%s", size, words, s.paint(s.w, s.h).String())
			}
			row := []rune(strings.Split(s.paint(s.w, s.h).String(), "\n")[y])
			x := strings.Index(string(row), words)
			x = wd(string(row)[:x]) + 1
			s.shown = s.paint(s.w, s.h)
			s.touch("press", x, y)
			s.touch("release", x, y)
		}
		press("Câu hỏi số 3")
		s.isOpen("Câu hỏi số 3 là gì?")
		press("Câu hỏi số 3")
		if !s.whyOn || s.busy {
			t.Fatalf("%v: a press on the open question did not open its details", size)
		}
		press("mới · ")
		if !s.restOn {
			t.Fatalf("%v: a press on the foot did not open the rest", size)
		}
		press("thu gọn")
		if s.restOn {
			t.Fatalf("%v: a press on the foot did not fold the rest", size)
		}
		s.isOpen("Câu hỏi số 3 là gì?")
		press("Để vậy")
		if !s.busy || s.held != "dana-q02" || s.chosen != 1 {
			t.Fatalf("%v: a press on an answer took %q %d", size, s.held, s.chosen)
		}
	}
}

// When nothing says that an answer can be undone, the page says that.
func TestAMissingUndoIsSaid(t *testing.T) {
	s := questioned(t, 1)
	s.has(t, s.paint(s.w, s.h).String(), "↶ Hoàn tác lúc nào cũng được")
	for i := range s.snap.Asks[0].Options {
		s.snap.Asks[0].Options[i].Undo = ""
	}
	s.stale()
	s.has(t, s.paint(s.w, s.h).String(), "Người viết chưa nói có hoàn tác được không")
}
