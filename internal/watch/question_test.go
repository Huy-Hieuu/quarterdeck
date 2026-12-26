package watch

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/card"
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
		x.Asks = nil
		for i := range n {
			x.Asks = append(x.Asks, model.Ask{ID: fmt.Sprintf("dana-q%02d", i), Rev: "1", Agent: "first mate", Question: fmt.Sprintf("Câu hỏi số %d là gì?", i+1),
				Context: card.Context{Because: "Vì đó là cách ít việc nhất"}, Since: s.clock.Unix() - int64(60*(n-i)),
				Options: []model.Option{{Label: "Đồng ý", Reply: "đồng ý", Rec: true, Effect: card.Effect{Does: "làm luôn hôm nay", Undo: "Đổi lại lúc nào cũng được"}}, {Label: "Để vậy", Reply: "để vậy", Effect: card.Effect{Does: "không đổi gì"}}}})
		}
		m := &x.Matters[slices.IndexFunc(x.Matters, func(m model.Matter) bool { return m.ID == "dana" })]
		m.Match = append(m.Match, "dana-")
		m.Items = slices.DeleteFunc(slices.Clone(m.Items), func(i model.Item) bool { return i.Waits() })
		m.Items = append(m.Items, model.Item{ID: "old", Kind: model.ItemYou, Text: oldText, At: s.clock.Unix() - 60})
	})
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
	s.has(t, s.paint(s.w, s.h).String(), "Câu hỏi số 1 là gì? → Đồng ý", "lấy lại")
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
		s.has(t, text, "câu nữa")
		s.press("right")
		for i := range 30 {
			s.isOpen(fmt.Sprintf("Câu hỏi số %d là gì?", i+1))
			text = s.paint(s.w, s.h).String()
			s.has(t, text, fmt.Sprintf("Câu hỏi số %d là gì?", i+1), "Để vậy")
			s.press("down")
		}
		if h := s.chosenHalt(); h.key != itemKey("old") {
			t.Errorf("the last one is %q", h.key)
		}
	}
}

// Words written before questions had answers take two lines and are whole
// behind Enter. Nothing is made up for them: no digit answers them.
func TestOldWordsAreFolded(t *testing.T) {
	for _, size := range [][2]int{{150, 45}, {45, 60}} {
		s := questioned(t, 0)
		s.w, s.h = size[0], size[1]
		text := s.paint(s.w, s.h).String()
		s.has(t, text, "Bảng giá mới đang chờ", "… xem cả")
		if strings.Contains(text, "giữ giá cũ\" nếu") || strings.Contains(text, "nên chọn") {
			t.Errorf("the words are not folded\n%s", text)
		}
		s.press("1")
		if s.busy || s.typing != "" && string(s.field.text) != "1" {
			t.Error("a digit answered plain words")
		}
		s.press("esc", "backspace")
		s.stopTyping()
		s.whyOn = false
		s.press("enter")
		text = s.paint(s.w, s.h).String()
		s.has(t, strings.Join(strings.Fields(text), " "), "không có gì khác")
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
	s.has(t, s.paint(s.w, s.h).String(), "↶ Đổi lại lúc nào cũng được")
	for i := range s.snap.Asks[0].Options {
		s.snap.Asks[0].Options[i].Undo = ""
	}
	s.stale()
	s.has(t, s.paint(s.w, s.h).String(), "Người viết chưa nói có lấy lại được không")
}
