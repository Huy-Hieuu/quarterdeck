package watch

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/deck"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/state"
	"github.com/Huy-Hieuu/quarterdeck/internal/tty"
)

// toCard opens the whole card of the first question on the page of the open
// matter.
func (s *stage) toCard() {
	s.T.Helper()
	s.paint(s.w, s.h)
	if s.asked() == nil {
		s.T.Fatal("no decision is open on the page")
	}
	s.press("/v")
}

// toRow opens the rest of the matter and chooses a row of it.
func (s *stage) toRow(key string) {
	s.T.Helper()
	if !s.restOn {
		s.press(".")
	}
	s.rowTo(0)
	for range 40 {
		if h := s.chosenHalt(); h != nil && h.key == key {
			return
		}
		s.press("down")
	}
	s.T.Fatalf("no row %q on the page", key)
}

func (s *stage) has(t *testing.T, text string, words ...string) {
	t.Helper()
	for _, w := range words {
		if !strings.Contains(text, w) {
			t.Errorf("no %q in\n%s", w, text)
		}
	}
}

// matterScenes are the screens of the matters.
var matterScenes = map[string]func(*stage){
	"matters":     func(*stage) {},
	"matter":      func(s *stage) { s.press("down") },
	"matter-row":  func(s *stage) { s.openMatter("dana"); s.press("right", "down") }, // the draft
	"matter-why":  func(s *stage) { s.openMatter("shop"); s.press("enter") },
	"matter-rest": func(s *stage) { s.openMatter("dana"); s.press(".") },
	"matter-card": func(s *stage) { s.openMatter("dana"); s.toCard() },
	"matter-calm": func(s *stage) { s.openMatter(homeRest) },
	"matter-keys": func(s *stage) { s.press("down", "?") },
}

func TestMatterScreens(t *testing.T) {
	for name, play := range matterScenes {
		for _, size := range [][2]int{{170, 50}, {100, 30}, {45, 38}} {
			s := matterStage(t, "vi", "dem")
			s.paint(size[0], size[1])
			play(s)
			same(t, fmt.Sprintf("%s-%dx%d.txt", name, size[0], size[1]), s.paint(size[0], size[1]).String())
		}
	}
	s := matterStage(t, "en", "")
	s.press("down")
	same(t, "matter-170x50-en.txt", s.paint(170, 50).String())
}

// No screen of the matters draws outside its rows, however small or wide.
func TestMattersFitEveryScreen(t *testing.T) {
	for name, play := range matterScenes {
		s := matterStage(t, "vi", "dem")
		play(s)
		for w := 1; w < 260; w += 1 + w/5 {
			for h := 1; h < 70; h += 1 + h/4 {
				s.whole(name, w, h)
			}
		}
	}
}

// Someone who comes back sees every matter at once, and in the one that is
// opened: what was said last and by whom, what was decided, what waits for the
// person, what waits for others, and what is next.
func TestMattersAnswerWhereThingsStand(t *testing.T) {
	s := matterStage(t, "vi", "dem")
	text := s.paint(170, 50).String()
	if s.view != "matter" || s.matter != homeAll {
		t.Fatalf("the start shows %q %q", s.view, s.matter)
	}
	s.has(t, text, "◆ Tất cả", "Có câu hỏi", "2 chủ đề có tin mới", "Dana Cakes", "Corner Shop", "Shop App", "Storage", "Norling", "3 chủ đề không có tin",
		"Gửi báo giá cho Dana?", "nên chọn", "Gửi Dana câu trả lời về ảnh?")
	s.press(".")
	s.has(t, s.paint(170, 50).String(), "Tổng quan", "Việc bạn tự làm 4", "Dana đã chọn sáu ảnh bánh", "Gửi báo giá cho Dana?")
	s.press(".", "down")
	if s.matter != "dana" {
		t.Fatalf("down opens %q", s.matter)
	}
	text = s.paint(170, 50).String()
	s.has(t, text, "Gửi báo giá cho Dana?", "nên chọn", "Gửi Dana câu trả lời về ảnh?", "3 vừa nói", "2 đã quyết định", "2 chờ người khác", "2 ghi nhớ")
	s.press(".")
	text = s.paint(170, 50).String()
	s.has(t, text, "Vừa nói", "Dana “Bánh chanh đứng đầu nhé, khách hỏi nó nhiều nhất.”", "bạn Hỏi ảnh nào đứng đầu",
		"Đã quyết định", "Chờ người khác", "Dana gửi giờ mở cửa của tiệm bên sông", "Ghi nhớ", "Gửi câu trả lời về ảnh, rồi hỏi giờ")
	for _, cut := range []string{"…"} { // at this width nothing of the list or of the side is cut off
		for _, row := range strings.Split(text, "\n") {
			if strings.Contains(row, cut) && !strings.Contains(row, "xem cả") {
				t.Errorf("cut off: %q", row)
			}
		}
	}
}

// A matter is new until the person has had it in sight for a moment. What is
// new behind the line at the foot is counted there, and not seen before it is
// opened. New lines keep their mark for that visit.
func TestMatterIsSeenAfterAMoment(t *testing.T) {
	s := matterStage(t, "vi", "dem")
	s.paint(170, 50)
	if n := s.newMatters(); n != 2 {
		t.Fatalf("%d new matters", n)
	}
	s.key(tty.Key{Name: "down"})
	s.paint(170, 50)
	if m := s.matterBy("dana"); !m.New() {
		t.Fatal("seen at once")
	}
	s.wait(3 * time.Second)
	if text := s.paint(170, 50).String(); !s.matterBy("dana").New() || !strings.Contains(text, "● 5 mới") {
		t.Fatalf("the news behind the foot is taken for seen\n%s", text)
	}
	s.press(".")
	s.wait(2 * time.Second)
	if m := s.matterBy("dana"); m.New() || s.newMatters() != 1 {
		t.Fatalf("still new after two seconds: %d", s.newMatters())
	}
	if text := s.paint(170, 50).String(); !strings.Contains(text, "▎‹ Dana") {
		t.Errorf("the new line lost its mark during the visit\n%s", text)
	}
	s.press(".")
	if text := s.paint(170, 50).String(); strings.Contains(text, "● 5 mới") {
		t.Errorf("what was read is still counted as new\n%s", text)
	}
	s.press("up") // all matters
	if text := s.paint(170, 50).String(); !strings.Contains(text, "1 chủ đề có tin mới") {
		t.Errorf("the count did not follow\n%s", text)
	}
}

// The list is an index of the matters: the arrows walk them and stop at the
// ends, and the whole card of a question is opened from the page of its matter.
func TestTheListIsAnIndexOfMatters(t *testing.T) {
	s := matterStage(t, "vi", "dem")
	s.paint(170, 50)
	s.press("up")
	if s.view != "matter" || s.matter != homeAll {
		t.Fatalf("up from the first line went to %q %q", s.view, s.matter)
	}
	s.press("down", "down")
	if s.view != "matter" || s.matter != "shop" {
		t.Fatalf("two steps down are %q %q", s.view, s.matter)
	}
	for range 20 {
		s.press("down")
	}
	view, last, card := s.view, s.matter, s.cur // the last line: an answer that was not read
	if s.press("down"); s.view != view || s.matter != last || s.cur != card || view != "" {
		t.Fatalf("the end of the list went on from %q %q to %q %q", view, card, s.view, s.cur)
	}
	s.openMatter("dana")
	s.toCard()
	if s.view != "" || s.current() == nil || s.current().Question != "Gửi báo giá cho Dana?" {
		t.Fatalf("the row of the decision opened %q %v", s.view, s.current())
	}
	if text := s.paint(170, 50).String(); !strings.Contains(text, "Dana Cakes · Dana: “Bánh chanh đứng đầu nhé, khách hỏi nó nhiều nhất.”") {
		t.Errorf("the card does not say where it belongs\n%s", text)
	}
	s.press("esc")
	if s.view != "matter" || s.matter != "dana" {
		t.Fatalf("Esc on the card goes to %q %q", s.view, s.matter)
	}
	s.press("esc", "esc")
	if s.view != "matter" || s.matter != homeAll {
		t.Fatalf("Esc goes up to %q %q", s.view, s.matter)
	}
	s.press("esc")
	if s.view != "matter" || s.matter != homeFirst {
		t.Fatalf("Esc goes on to %q %q", s.view, s.matter)
	}
	s.press("esc")
	if s.quit || !strings.Contains(s.toast, "Ctrl-C") {
		t.Errorf("Esc at the top: quit %v, %q", s.quit, s.toast)
	}
}

// Enter opens what is behind a question and folds it again, and the next
// question opens where the arrows go.
func TestMatterRowsOpen(t *testing.T) {
	s := matterStage(t, "vi", "dem")
	s.paint(170, 50)
	s.press("down", "right")
	if s.sel != 0 {
		t.Fatalf("→ chose row %d", s.sel)
	}
	const behind = "Nếu chưa chọn"
	if text := s.paint(170, 50).String(); strings.Contains(text, behind) {
		t.Fatalf("the details are open from the start\n%s", text)
	}
	s.press("enter")
	if text := s.paint(170, 50).String(); s.view != "matter" || !strings.Contains(text, behind) {
		t.Fatalf("Enter did not open the details on %q\n%s", s.view, text)
	}
	s.press("esc")
	if text := s.paint(170, 50).String(); s.view != "matter" || s.matter != "dana" || strings.Contains(text, behind) {
		t.Fatalf("Esc did not fold them on %q %q\n%s", s.view, s.matter, text)
	}
	s.press("down") // a draft is read in full before it goes
	if text := s.paint(170, 50).String(); !strings.Contains(text, "tiệm bên sông mở cửa giờ nào") {
		t.Errorf("the draft is not whole\n%s", text)
	}
}

// The order of the list stands still while someone looks at it: a matter that
// gets news keeps its place and only its mark changes.
func TestMattersKeepTheirPlace(t *testing.T) {
	s := matterStage(t, "vi", "dem")
	s.paint(170, 50)
	order := func() (out []string) {
		lines, _ := s.entries()
		for _, l := range lines {
			if l.kind == eMatter {
				out = append(out, l.matter.ID)
			}
		}
		return out
	}
	was := order()
	s.wait(time.Minute)
	s.feed(func(n *model.Snapshot) {
		m := &n.Matters[slices.IndexFunc(n.Matters, func(m model.Matter) bool { return m.ID == "norling" })]
		m.At = s.clock.Unix()
		m.Items = append(m.Items, model.Item{ID: "new", Kind: model.ItemSaid, Who: "Ana", Text: "Danh sách cây đã xong.", At: m.At})
	})
	if now := order(); !slices.Equal(was, now) {
		t.Errorf("the list moved: %v, then %v", was, now)
	}
	s.has(t, s.paint(170, 50).String(), "3 chủ đề có tin mới")
	s.press(".")
	s.has(t, s.paint(170, 50).String(), "Ana: Danh sách cây đã xong.")
}

// News never takes the screen from under the hands: only someone who was away
// is shown all matters, and never while words are in a box.
func TestMattersGreetOnlyWhoWasAway(t *testing.T) {
	news := func(s *stage) {
		s.feed(func(n *model.Snapshot) {
			m := &n.Matters[0]
			m.At = s.clock.Unix()
		})
	}
	s := matterStage(t, "vi", "dem")
	s.paint(170, 50)
	s.press("down") // a card
	s.toCard()
	s.wait(time.Minute)
	news(s)
	if s.view != "" {
		t.Fatalf("news after a minute opened %q", s.view)
	}
	s.wait(greetAfter + time.Minute)
	news(s)
	if s.view != "matter" || s.matter != homeFirst {
		t.Fatalf("someone who was away is shown %q %q", s.view, s.matter)
	}
	s.openMatter("dana")
	s.toCard()
	s.write("gần xong")
	s.wait(greetAfter + time.Minute)
	news(s)
	if s.view != "" || s.typing == "" {
		t.Fatalf("words in the box were left for %q", s.view)
	}
}

// The three parts keep their room on every width, and nothing overlaps.
func TestPanesFitEveryWidth(t *testing.T) {
	for _, p := range []state.Panes{{}, {List: 26, Side: 26}, {List: 64, Side: 56}, {List: 64}, {Side: 56}, {NoList: true}, {NoSide: true}, {NoList: true, NoSide: true}} {
		s := newStage(t, "vi", "dem")
		s.panes = p
		for W := wideFrom; W < 300; W++ {
			l := s.lay(W)
			if l.cw < min(midBare, W-2) || l.cw > midMost || l.cx < l.mx || l.cx+l.cw > l.mx+l.mw {
				t.Fatalf("%+v at %d: the middle is %+v", p, W, l)
			}
			if l.lw > 0 && (l.lw < listLeast || l.lw > listMost || l.lx+l.lw >= l.lgrip || l.lgrip >= l.mx) {
				t.Fatalf("%+v at %d: the list is %+v", p, W, l)
			}
			if l.sw > 0 && (l.sw < sideLeast || l.sw > sideMost || l.sgrip < l.mx+l.mw || l.sgrip >= l.sx || l.sx+l.sw > W-1) {
				t.Fatalf("%+v at %d: the side is %+v", p, W, l)
			}
			if p.NoList && l.lw > 0 || p.NoSide && l.sw > 0 {
				t.Fatalf("%+v at %d: a folded part is shown: %+v", p, W, l)
			}
		}
	}
}

// An edge is dragged with the pointer, a press on it folds the part away and
// another brings it back, and the keys do the same.
func TestPanesAreDragged(t *testing.T) {
	s := matterStage(t, "vi", "dem")
	s.shown = s.paint(170, 50)
	l := s.lay(170)
	drag := func(from, to, y int) {
		s.touch("press", from, y)
		for x := from; x != to; {
			if x < to {
				x++
			} else {
				x--
			}
			s.touch("drag", x, y)
		}
		s.touch("release", to, y)
	}
	if l.sw != 0 {
		t.Fatalf("beside matters the side is there before anybody asked: %+v", l)
	}
	s.press("/]")
	l = s.lay(170)
	s.shown = s.paint(170, 50)
	drag(l.lgrip, l.lgrip+2, 20)
	if now := s.lay(170); now.lw != l.lw+2 || s.panes.List != l.lw+2 {
		t.Fatalf("the list is %d after a drag of 2 from %d", now.lw, l.lw)
	}
	drag(l.sgrip, l.sgrip-4, 20)
	if now := s.lay(170); now.sw != l.sw+4 || now.lw != l.lw+2 {
		t.Fatalf("the side is %d after a drag of 4 from %d, the list %d", now.sw, l.sw, now.lw)
	}
	drag(s.lay(170).lgrip, 160, 20) // far too wide: the middle keeps its room
	if now := s.lay(170); now.cw < midLeast || now.lw > listMost || now.sw == 0 {
		t.Fatalf("a wild drag gave %+v", now)
	}
	at := s.lay(170).lgrip
	s.touch("press", at, 20)
	s.touch("release", at, 20)
	if now := s.lay(170); now.lw != 0 || !s.panes.NoList {
		t.Fatalf("a press on the edge did not fold the list: %+v", now)
	}
	if text := s.shown.String(); !strings.Contains(text, "◆ Tất cả") {
		t.Errorf("without the list the page is gone\n%s", text)
	}
	at = s.lay(170).lgrip
	s.touch("press", at, 20)
	s.touch("release", at, 20)
	if now := s.lay(170); now.lw == 0 {
		t.Fatalf("a press on the folded edge did not bring the list back: %+v", now)
	}
	drag(s.lay(170).sgrip, 168, 20) // to the very end: it folds
	if now := s.lay(170); now.sw != 0 || !s.panes.NoSide {
		t.Fatalf("dragged to the end the side is %+v", now)
	}
	s.press("/]")
	if now := s.lay(170); now.sw == 0 {
		t.Fatalf("/] did not bring the side back: %+v", now)
	}
	was := s.lay(170)
	s.press("/>")
	if now := s.lay(170); now.cw <= was.cw {
		t.Errorf("/> did not give the middle more room: %d, then %d", was.cw, now.cw)
	}
}

// After /< or /> the arrows move one edge: the other part keeps its width,
// Tab takes the other edge, and 0 gives the usual widths back.
func TestPanesAreSizedWithKeys(t *testing.T) {
	s := matterStage(t, "vi", "dem")
	s.w, s.h = 200, 50
	s.shown = s.paint(200, 50)
	s.press("/]")
	usual := s.lay(200)
	s.press("/>")
	was := s.lay(200)
	if s.sizing != "list" || was.lw >= usual.lw || was.sw >= usual.sw {
		t.Fatalf("/> gave the edge %q and %+v", s.sizing, was)
	}
	if text := s.paint(200, 50).String(); !strings.Contains(text, "← →") || !strings.Contains(text, "Tab") {
		t.Errorf("the keys of the edges are not named\n%s", text)
	}
	s.press("left")
	if now := s.lay(200); now.lw != was.lw-2 || now.sw != was.sw {
		t.Fatalf("← on the edge of the list gave %+v after %+v", now, was)
	}
	s.press("tab", "left", "left")
	if now := s.lay(200); s.sizing != "side" || now.sw != was.sw+4 || now.lw != was.lw-2 {
		t.Fatalf("← ← on the edge of the side gave %q %+v after %+v", s.sizing, now, was)
	}
	s.press("0")
	if now := s.lay(200); now != usual {
		t.Fatalf("0 gave %+v, and the usual is %+v", now, usual)
	}
	s.press("enter")
	if s.sizing != "" || s.view != "matter" {
		t.Fatalf("Enter left %q on %q", s.sizing, s.view)
	}
	s.press("down")
	if s.matter != "dana" {
		t.Errorf("after the edges the arrows walk the list again: %q", s.matter)
	}
}

// The middle keeps the width a decision needs: a narrow screen has it alone,
// then the list comes, then the side. A very wide one does not make the lines
// longer than a person reads well: the middle stands in the air that is left.
func TestPartsComeWithTheWidth(t *testing.T) {
	s := matterStage(t, "vi", "dem")
	for _, c := range []struct {
		W          int
		list, side bool
	}{{100, false, false}, {118, true, false}, {140, true, false}, {170, true, true}, {240, true, true}} {
		s.panes.WithSide = false
		if l := s.lay(c.W); l.sw > 0 {
			t.Errorf("at %d the side is there before anybody asked: %+v", c.W, l)
		}
		s.panes.WithSide = true
		l := s.lay(c.W)
		if (l.lw > 0) != c.list || (l.sw > 0) != c.side || l.cw < min(midLeast, c.W-2) {
			t.Errorf("at %d: %+v", c.W, l)
		}
	}
	if l := s.lay(240); l.cw != midMost || l.lw > listRoomy || l.sw > sideRoomy || l.cx-l.mx != (l.mw-l.cw)/2 {
		t.Errorf("at 240: %+v", l)
	}
	bare := newStage(t, "vi", "dem") // without matters the list is the only place that shows all that waits
	if l := bare.lay(110); l.lw == 0 {
		t.Errorf("at 110 without matters: %+v", l)
	}
}

// The choice stays on its row when a snapshot puts rows above it.
func TestTheChoiceStaysOnItsRow(t *testing.T) {
	s := matterStage(t, "vi", "dem")
	for _, rest := range []bool{false, true} {
		s.openMatter("dana")
		kind := model.ItemYou
		if s.press("right", "down"); rest {
			kind = model.ItemSaid
			s.toRow(itemKey("dana", "d-wait-1"))
		}
		h := s.chosenHalt()
		if h == nil || h.key == "" {
			t.Fatalf("no row is chosen: %d", s.sel)
		}
		key, at := h.key, s.sel
		s.feed(func(n *model.Snapshot) {
			m := &n.Matters[slices.IndexFunc(n.Matters, func(m model.Matter) bool { return m.ID == "dana" })]
			m.Items = append([]model.Item{{ID: "more", Kind: kind, Text: "Một dòng mới", At: s.clock.Unix()}}, m.Items...)
			n.Asks = slices.DeleteFunc(n.Asks, func(a model.Ask) bool { return a.Matter != "" })
			deck.Questions(n, "first mate")
		})
		s.paint(s.w, s.h)
		if h := s.chosenHalt(); h == nil || h.key != key || s.sel != at+1 {
			t.Fatalf("the choice was on %q at %d, and is at %d", key, at, s.sel)
		}
	}
}

// A name of any length leaves the time of its row in sight.
func TestLongNamesAreCut(t *testing.T) {
	s := matterStage(t, "vi", "dem")
	long := strings.Repeat("Tên rất dài ", 30)
	change := func(n *model.Snapshot) {
		m := &n.Matters[slices.IndexFunc(n.Matters, func(m model.Matter) bool { return m.ID == "dana" })]
		m.Title, m.With, m.Group = long, long, long
		m.Items = slices.Clone(m.Items)
		for i := range m.Items {
			if m.Items[i].Kind == model.ItemSaid || m.Items[i].Kind == model.ItemOthers {
				m.Items[i].Who = long
			}
		}
	}
	timed := func(text, what string) {
		t.Helper()
		for _, row := range strings.Split(text, "\n") {
			if strings.Contains(row, "Tên rất dài") && strings.Contains(row, " phút") {
				return
			}
		}
		t.Errorf("%s: no row has the long name and its time\n%s", what, text)
	}
	for _, size := range [][2]int{{170, 50}, {100, 30}, {45, 38}} {
		s.feed(change)
		s.openMatter(homeAll)
		s.restOn = true
		s.stale()
		timed(s.paint(size[0], size[1]).String(), "all matters")
		s.whole("long names", size[0], size[1])
		s.openMatter("dana")
		s.press(".")
		timed(s.paint(size[0], size[1]).String(), "one matter")
		s.whole("long names", size[0], size[1])
	}
}

// News is seen only by somebody who is there. A page that stands open while
// the person is away, or in a window without the focus, keeps its mark.
func TestNewsWaitsForWhoIsThere(t *testing.T) {
	for _, blur := range []bool{false, true} {
		s := matterStage(t, "vi", "dem")
		s.paint(170, 50)
		s.press("down", ".")
		s.paint(170, 50)
		s.wait(2 * time.Second)
		if s.matterBy("dana").New() {
			t.Fatal("not seen by somebody who looks")
		}
		if blur {
			s.key(tty.Key{Name: "blur"})
		} else {
			s.wait(20 * time.Minute)
		}
		m := s.matterBy("dana")
		m.At = s.clock.Unix()
		m.Items = append(m.Items, model.Item{ID: "fresh", Kind: model.ItemSaid, Who: "Dana", Text: "Came while nobody looked", At: m.At})
		s.stale()
		s.paint(170, 50)
		s.wait(3 * time.Second)
		s.paint(170, 50)
		if !s.matterBy("dana").New() {
			t.Fatalf("blur %v: seen with nobody there", blur)
		}
		if blur {
			s.key(tty.Key{Name: "focus"})
		}
		s.press("right") // the person is back
		s.paint(170, 50)
		s.wait(2 * time.Second)
		s.paint(170, 50)
		if s.matterBy("dana").New() {
			t.Errorf("blur %v: still new for somebody who looks at it", blur)
		}
	}
}

// Backspace takes back the answer that was just given, not a line that was
// ticked off some time before.
func TestUndoTakesTheAnswerFirst(t *testing.T) {
	s := matterStage(t, "vi", "dem")
	var a *model.Ask
	var m *model.Matter
	for _, x := range s.open() {
		if mm := s.matterOf(x); mm != nil && !x.Unread && len(x.Options) > 0 {
			a, m = x, mm
			break
		}
	}
	if a == nil {
		t.Fatal("no card under a matter")
	}
	s.openMatter(m.ID)
	s.paint(170, 50)
	s.ticked = append(s.ticked, tickOf{matter: m.ID, item: "x", text: "a line ticked just now", at: s.clock})
	s.hop(a.ID)
	s.paint(170, 50)
	s.wait(2 * time.Second)
	s.gives(a.ID)
	back := false
	s.done.back = func() { back = true }
	s.paint(170, 50)
	if !s.canBack() {
		t.Fatal("the answer cannot be taken back")
	}
	s.openMatter(m.ID)
	s.paint(170, 50)
	s.key(tty.Key{Name: "backspace"})
	if !back || s.busy || len(s.ticked) != 1 {
		t.Errorf("Backspace: the answer was taken back %v, a tick was taken back %v, %d ticks left", back, s.busy, len(s.ticked))
	}
	// And a tick of hours ago is not undone by a slip of the finger.
	s.wait(3 * time.Hour)
	if s.lastTick() != nil {
		t.Error("Backspace would still take back a tick of three hours ago")
	}
}

// Backspace takes back what was done last: a line that was ticked off after
// an answer goes before that answer, as the line at the foot says.
func TestUndoTakesTheLastThingFirst(t *testing.T) {
	s := matterStage(t, "vi", "dem")
	s.press("down")
	s.toCard()
	a := s.current()
	s.gives(a.ID)
	back := false
	s.done.back = func() { back = true }
	s.paint(170, 50)
	if s.view != "matter" || s.matter != "dana" || !s.canBack() {
		t.Fatalf("after the answer: %q %q, can go back %v", s.view, s.matter, s.canBack())
	}
	s.wait(time.Second)
	s.ticked = append(s.ticked, tickOf{matter: "dana", item: "x", text: "ticked after the answer", at: s.clock})
	s.key(tty.Key{Name: "backspace"})
	if back || !s.busy {
		t.Errorf("Backspace: the answer was taken back %v, the tick was taken back %v", back, s.busy)
	}
}

// An answer leaves the person in the matter of its card: on its page, where
// the next question is open and the answer stands with its way back.
func TestAnAnswerStaysInItsMatter(t *testing.T) {
	s := matterStage(t, "vi", "dem")
	s.openMatter("shop")
	s.paint(170, 50)
	s.toCard()
	gone := map[string]bool{}
	for n := len(of(s.waiting().asks, s.matterBy("shop"))); n > 1; n-- {
		a := s.asked()
		s.gives(a.ID)
		gone[a.ID] = true
		s.feed(func(snap *model.Snapshot) { // what was answered waits no more
			snap.Asks = slices.DeleteFunc(snap.Asks, func(x model.Ask) bool { return gone[x.ID] })
		})
		s.paint(170, 50)
		if next := s.asked(); s.view != "matter" || next == nil || next.ID == a.ID || s.matterOf(next) == nil || s.matterOf(next).ID != "shop" {
			t.Fatalf("after an answer with %d left: %q %v", n-1, s.view, next)
		}
	}
	a := s.asked()
	s.gives(a.ID)
	text := s.paint(170, 50).String()
	if s.view != "matter" || s.matter != "shop" {
		t.Fatalf("after the last answer to %q: %q %q, %d left, on %q", a.ID, s.view, s.matter, len(s.asksOf(s.matterBy("shop"))), s.cur)
	}
	s.has(t, text, a.Options[0].Label, "⌫")
}

// What somebody has not seen is not seen for them: a pointer that passes is
// no key, the page of keys hides what is under it, and lines that came while
// nobody was there are not folded away into a number.
func TestSeenNeedsSomebodyWhoReads(t *testing.T) {
	away := func(t *testing.T, n int) *stage {
		s := matterStage(t, "vi", "dem")
		s.press("down", ".")
		s.wait(2 * time.Second)
		s.paint(170, 50)
		if s.matterBy("dana").New() {
			t.Fatal("not seen by somebody who looks")
		}
		s.wait(20 * time.Minute)
		m := s.matterBy("dana")
		m.At = s.clock.Unix()
		for i := range n {
			m.Items = append(m.Items, model.Item{ID: "fresh" + num(i), Kind: model.ItemSaid, Who: "Dana", Text: "Came while nobody looked, line " + num(i), At: m.At})
		}
		s.stale()
		s.paint(170, 50)
		return s
	}
	s := away(t, 1)
	s.key(tty.Key{Name: "move", X: 80, Y: 20})
	s.paint(170, 50)
	s.wait(3 * time.Second)
	s.paint(170, 50)
	if !s.matterBy("dana").New() {
		t.Error("a pointer that passed made the matter read")
	}

	s = away(t, 1)
	s.key(tty.Key{Rune: '?'})
	s.paint(170, 50)
	s.wait(3 * time.Second)
	s.paint(170, 50)
	if !s.help || !s.matterBy("dana").New() {
		t.Errorf("under the page of keys (%v) the matter was read", s.help)
	}

	s = away(t, 9)
	text := s.paint(170, 80).String()
	for i := range 9 {
		if !strings.Contains(text, "Came while nobody looked, line "+num(i)) {
			t.Errorf("new line %d is folded away\n%s", i, text)
			break
		}
	}
}

// A choice that was lit with Tab goes out when its card leaves the screen:
// Enter after a visit to another page sends nothing.
func TestALitChoiceEndsWithItsCard(t *testing.T) {
	s := newStage(t, "vi", "dem")
	s.press("tab")
	if s.seen < 0 {
		t.Fatal("Tab lit nothing")
	}
	s.press("/a")
	s.wait(20 * time.Minute)
	s.press("/a")
	if s.view != "" || s.seen >= 0 {
		t.Fatalf("back on the card: %q, choice %d still lit", s.view, s.seen)
	}
	s.press("enter")
	if s.busy || s.held != "" {
		t.Errorf("Enter sent a choice: %q is on its way", s.held)
	}
}

// What opens a card never also answers it: the second half of a double click
// lands where the choices of the card have come to stand, and a second Enter
// on an answer nobody read would mark it as read.
func TestOpeningACardIsNoAnswer(t *testing.T) {
	s := matterStage(t, "vi", "dem")
	s.openMatter("dana")
	s.paint(170, 50)
	s.openMatter(homeAll)
	s.press(".")
	y := s.rowOf([2]int{170, 50}, "Dana đã chọn sáu ảnh bánh")
	if y < 0 {
		t.Fatal("Dana Cakes is not on the page of all matters")
	}
	click := func(y int) {
		s.shown = s.paint(170, 50) // the pointer meets what is on the screen
		s.key(tty.Key{Name: "press", X: 60, Y: y})
		s.key(tty.Key{Name: "release", X: 60, Y: y})
		s.clock = s.clock.Add(20 * time.Millisecond)
	}
	click(y)
	if s.matter != "dana" {
		t.Fatalf("the click on row %d opened %q", y, s.matter)
	}
	for at := 4; at < 40; at++ { // the second click of a double click, wherever the choices came to stand
		click(at)
	}
	if s.busy || s.held != "" || s.done != nil {
		t.Errorf("a click in the same breath answered the card: %q", s.held)
	}
	s.openMatter("dana")
	s.wait(2 * time.Second)
	for at := 4; at < 40 && !s.busy; at++ { // and a click that is meant does answer
		click(at)
	}
	if !s.busy {
		t.Error("no click on a choice answers the card: the test looks at nothing")
	}

	s = matterStage(t, "vi", "dem")
	s.paint(170, 50)
	var unread *model.Ask
	for _, a := range s.open() {
		if a.Unread {
			unread = a
			break
		}
	}
	if unread == nil {
		t.Fatal("the demo has no answer that is not read")
	}
	s.press(".")
	at := slices.IndexFunc(s.middle().halts, func(h halt) bool { return h.key == askKey(unread.ID) })
	if at < 0 {
		t.Fatal("the answer is not on the page of all matters")
	}
	s.rowTo(at)
	s.press("enter", "enter")
	if s.view != "" || s.cur != unread.ID {
		t.Fatalf("Enter opened %q %q", s.view, s.cur)
	}
	if s.busy || s.held != "" || s.done != nil {
		t.Error("the second Enter marked the answer as read")
	}
}

// A row that is taller than the page opens at its head.
func TestTallRowShowsItsHead(t *testing.T) {
	s := matterStage(t, "vi", "dem")
	var lines []string
	for i := range 90 {
		lines = append(lines, fmt.Sprintf("BODYLINE%02d of the long draft", i))
	}
	s.feed(func(x *model.Snapshot) {
		m := &x.Matters[0]
		m.Items = append([]model.Item{{ID: "long", Kind: model.ItemDraft, Text: "LONGDRAFT head", Body: strings.Join(lines, "\n"), At: s.clock.Unix()}}, m.Items...)
	})
	s.openMatter(s.ui.matters()[0].ID)
	s.paint(170, 50)
	s.press("right")
	for range 30 {
		if h := s.chosenHalt(); h != nil && h.item != nil && h.item.ID == "long" {
			break
		}
		s.press("down")
		s.paint(170, 50)
	}
	s.press("enter")
	s.has(t, s.paint(170, 50).String(), "LONGDRAFT head", "BODYLINE00")
}

// Enter opens and folds the details of a question, however often it is
// pressed, also when a choice of its card was looked at before.
func TestSecondEnterSendsNothing(t *testing.T) {
	s := matterStage(t, "vi", "dem")
	var a *model.Ask
	var m *model.Matter
	for _, x := range s.open() {
		if mm := s.matterOf(x); mm != nil && !x.Unread && len(x.Options) > 0 && pictured(x) {
			a, m = x, mm
			break
		}
	}
	if a == nil {
		t.Fatal("no pictured card under a matter")
	}
	s.hop(a.ID)
	s.paint(170, 50)
	s.press("tab") // a choice is looked at, and then left
	s.wait(5 * time.Second)
	s.openMatter(m.ID)
	s.paint(170, 50)
	s.press("right")
	for range 3 {
		s.wait(5 * time.Second)
		s.press("enter")
		if s.view != "matter" || s.busy || s.canBack() || s.gone != nil {
			t.Fatalf("Enter gave an answer, or left the page for %q", s.view)
		}
	}
	if !s.whyOn {
		t.Error("the third Enter did not open the details")
	}
}

// What the file of matters says cannot reach the terminal, on no page and at
// no size, and no key on such a page leaves a broken screen.
func TestHostileMatters(t *testing.T) {
	evil := "\x1b]52;c;aGk=\x07\u202e\u200b\r\n\x1b[2J" + strings.Repeat("ẹ̃", 60) + "漢字"
	s := matterStage(t, "vi", "dem")
	s.feed(func(n *model.Snapshot) {
		for i := range n.Matters {
			m := &n.Matters[i]
			m.Title, m.Now, m.Next, m.With, m.Group = evil+m.Title, evil, evil, evil, evil
			for j := range m.Items {
				x := &m.Items[j]
				x.Text, x.Body, x.Who, x.Due, x.URL = evil, evil+"\n"+evil, evil, evil, evil
			}
		}
		for i := range n.Pins {
			n.Pins[i].Text, n.Pins[i].Body = evil, evil
		}
	})
	sizes := [][2]int{{170, 50}, {110, 32}, {45, 38}, {20, 9}}
	for _, keys := range [][]string{nil, {"down"}, {"right"}, {"enter"}, {"down", "enter"}, {"?"}, {"esc", "/"}, {"esc", "esc", "esc"}} {
		s.press(keys...)
		for _, size := range sizes {
			s.whole(fmt.Sprint("hostile matters after ", keys), size[0], size[1])
		}
	}
}
