package watch

import (
	"context"
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/Huy-Hieuu/quarterdeck/internal/agent"
	"github.com/Huy-Hieuu/quarterdeck/internal/card"
	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/config"
	"github.com/Huy-Hieuu/quarterdeck/internal/demo"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/tty"
)

var renew = flag.Bool("update", false, "write the pictures in testdata again")

func TestMain(m *testing.M) {
	time.Local = time.FixedZone("test", 7*3600)
	os.Setenv("SSH_CONNECTION", "test") // a link is shown, no browser starts
	os.Exit(m.Run())
}

// stage is a view of the demo fleet whose clock stands still.
type stage struct {
	bare bool // no config that reads the sessions
	*testing.T
	*ui
	clock time.Time
	fleet *demo.Fleet
	// matters keeps the matters of the demo in what is fed.
	matters bool
	w, h    int // the screen between two keys
}

func newStage(t *testing.T, lang, theme string) *stage { return stageWith(t, lang, theme, false) }

// matterStage is a stage whose demo also has its matters: the list is theirs.
func matterStage(t *testing.T, lang, theme string) *stage { return stageWith(t, lang, theme, true) }

func stageWith(t *testing.T, lang, theme string, matters bool) *stage {
	cfg := config.Default()
	cfg.Lang = lang
	s := &stage{T: t, clock: time.Date(2026, 12, 24, 14, 19, 0, 0, time.Local), fleet: demo.New(cfg), matters: matters, w: 110, h: 32}
	if matters { // wide enough for the list beside a middle of full width
		s.w, s.h = 170, 50
	}
	s.ui = newUI(Options{Config: cfg, Colour: theme != "", Theme: theme})
	s.ui.now = func() time.Time { return s.clock }
	s.born = s.clock
	s.link, s.ctx = &link{}, context.Background()
	s.feed(nil)
	s.paint(s.w, s.h)
	return s
}

// feed gives the view a new snapshot of the demo.
func (s *stage) feed(change func(*model.Snapshot)) {
	snap := s.fleet.Snapshot(s.clock)
	snap.Can.Ask, snap.Can.Forward, snap.Can.Switch, snap.Can.Preset, snap.Can.Clear, snap.Can.Login = true, true, true, true, true, true
	if !s.matters { // the scenes of a config that names none
		snap.Matters, snap.Pins = nil, nil
	}
	if s.bare {
		snap.Sessions = nil
	}
	if change != nil {
		change(snap)
	}
	s.update(snap)
}

// talked is a snapshot in which the first decision was talked about.
func (s *stage) talked(messages ...string) {
	s.feed(func(n *model.Snapshot) {
		for i, q := range messages {
			n.Asks[0].Thread = append(n.Asks[0].Thread, model.Turn{ID: fmt.Sprint("q", i), Q: q, At: s.clock.Unix() + int64(i), On: "sent"})
		}
	})
	s.wait(time.Second)
}

// on opens a decision and gives keys there.
func (s *stage) on(id string, keys ...string) {
	s.Helper()
	if s.find(id) == nil {
		s.Fatal("no ", id)
	}
	s.hop(id)
	s.press(keys...)
}

// row is the id of a row of the work file.
func (s *stage) row(title string) string {
	s.Helper()
	for a := range s.snap.Every() {
		if a.Work && a.Question == title {
			return a.ID
		}
	}
	s.Fatal("no row ", title)
	return ""
}

// gives answers a decision as the server says yes to it.
func (s *stage) gives(id string) {
	a := s.find(id)
	s.hold(id, 0)
	s.close(a, &receipt{what: s.words.T("chosen"), text: a.Options[0].Label, given: a.Options[0].Label, about: a.ID, name: a.Name, back: s.takeBack})
	s.answered[id] = s.clock.Unix()
}

// press gives keys: one character, a name, or "/" with the letter of a command.
func (s *stage) press(keys ...string) {
	s.wait(time.Second)
	for _, k := range keys {
		switch r := []rune(k); {
		case len(r) == 1:
			s.key(tty.Key{Rune: r[0]})
		case len(r) == 2 && r[0] == '/':
			s.key(tty.Key{Rune: '/'})
			s.key(tty.Key{Rune: r[1]})
		default:
			s.key(tty.Key{Name: k})
		}
		s.paint(s.w, s.h) // the picture belongs to the card on the screen
	}
	s.wait(time.Second)
}

// asks gives the view the invented agent and returns the view.
func (s *stage) asks() *stage {
	s.opt.Agent = agent.Fake{Apply: s.fleet.Apply}
	return s
}

// tell asks the agent and waits for all it has to say. What it changed is in
// the next snapshot.
func (s *stage) tell(q string) {
	s.wait(time.Second)
	s.write(q)
	s.key(tty.Key{Name: "enter"})
	s.hears()
}

// hears lets the agent say all it has to say. What it changed is read again,
// and its mark has begun to fade.
func (s *stage) hears() {
	for end := time.Now().Add(5 * time.Second); (s.running != nil || s.marked != "") && time.Now().Before(end); {
		select {
		case f := <-s.do:
			f()
		case <-time.After(5 * time.Millisecond):
		}
	}
	if s.running != nil || s.marked != "" {
		s.Fatal("the agent never ends")
	}
	s.feed(nil)
	s.wait(time.Second)
}

func (s *stage) write(text string) {
	for _, r := range text {
		s.key(tty.Key{Rune: r})
	}
}

func (s *stage) wait(d time.Duration) {
	s.clock = s.clock.Add(d)
	s.settle()
}

// team is what came of message i of the first decision.
func (s *stage) team(i int, is model.Turn) {
	talk := slices.Clone(s.snap.Asks[slices.IndexFunc(s.snap.Asks, func(a model.Ask) bool { return len(a.Thread) > 0 })].Thread)
	is.ID, is.Q, is.At = talk[i].ID, talk[i].Q, talk[i].At
	if is.Team != "" {
		is.TeamAt = s.clock.Unix() + 60
	}
	talk[i] = is
	s.feed(func(n *model.Snapshot) { n.Asks[0].Thread = talk })
	s.wait(time.Second)
}

var scenes = map[string]func(*stage){
	"now":     func(*stage) {},
	"look":    func(s *stage) { s.press("tab") },
	"time":    func(s *stage) { s.on("first mate/offer-dana", "tab", "tab") },
	"bars":    func(s *stage) { s.on("data/old-databases", "tab") },
	"picture": func(s *stage) { s.on("shop-api/order-search", "tab", "/v") },
	"job":     func(s *stage) { s.on(s.row("Gửi Mia hợp đồng đã ký")) },
	"list": func(s *stage) { // one is answered, one is due soon, one is new
		s.feed(func(n *model.Snapshot) { n.Plan.Work[len(n.Plan.Work)-1].Ask.Due = s.clock.Add(3 * time.Hour).Unix() })
		s.on("mobile/store-beta")
		s.gives("mobile/store-beta")
		s.feed(func(n *model.Snapshot) {
			n.Plan.Work[len(n.Plan.Work)-1].Ask.Due = s.clock.Add(3 * time.Hour).Unix()
			n.Asks = append(n.Asks, model.Ask{ID: "another", Rev: "another", Agent: "data", Question: "Đăng ghi chú phát hành hôm nay?"})
		})
		s.wait(2 * time.Second)
		s.look(0)
	},
	"later":  func(s *stage) { s.press("/0") },
	"type":   func(s *stage) { s.write("Có rủi ro gì không?") },
	"orders": func(s *stage) { s.press("/") },
	"talk": func(s *stage) {
		s.talked("Dana cần trước ngày nào?", "Còn thiếu gì trong bản báo giá không?")
		s.team(0, model.Turn{On: "sent", Team: "Trước chủ nhật. Cô ấy đi vắng từ thứ hai."})
		s.team(1, model.Turn{On: "sent", Busy: true})
		s.begin()
	},
	"sent": func(s *stage) { s.talked("Dana cần trước ngày nào?", "Dana trả bằng gì?") },
	"asked": func(s *stage) { // the helper of an older version did not know it
		s.talked("Dana cần trước ngày nào?")
		s.team(0, model.Turn{Unknown: true, On: "sent"})
	},
	"failed": func(s *stage) {
		s.talked("Dana cần trước ngày nào?", "Dana trả bằng gì?")
		s.team(1, model.Turn{On: "failed"})
	},
	"reply": func(s *stage) { // it comes while he reads another card
		s.talked("Dana trả bằng gì?", "Dana cần trước ngày nào?")
		s.on("first mate/offer-dana")
		s.team(0, model.Turn{On: "sent", Team: "Dana chuyển khoản, trong 7 ngày sau khi nhận trang."})
		s.press("up", "down")
		s.team(0, model.Turn{On: "sent", Team: "Dana chuyển khoản, trong 7 ngày sau khi nhận trang."})
	},
	"final": func(s *stage) { s.talked("Dana cần trước ngày nào?"); s.press("/c") },
	"edit": func(s *stage) {
		s.press("/c")
		s.write("Gửi ngay hôm nay, nhưng ghi rõ là giá chưa gồm tiền tên miền và tiền ảnh, và Dana có thể đổi ý trong vòng 14 ngày.")
	},
	"quota": func(s *stage) { s.press("/q") },
	"week":  func(s *stage) { s.press("/n") },
	"dates": func(s *stage) { s.press("/d", "down") },
	"add":   func(s *stage) { s.press("/+"); s.write("họp với Mia thứ 6 21h") },
	"work":  func(s *stage) { s.press("/l", "down") },
	"team":  func(s *stage) { s.press("/a", "down", "down") },
	"clear": func(s *stage) { s.press("/a", "/k") },
	"mates": func(s *stage) { s.press("/t", "down", "down", "down") },
	"mate": func(s *stage) {
		s.asks().press("/t")
		s.to("Tìm kiếm đơn")
		s.press("enter")
	},
	// The agent, in every section the same box.
	"ask": func(s *stage) {
		s.asks().press("/q", "down")
		s.tell("bao lâu nữa hết")
	},
	"propose": func(s *stage) {
		s.asks().press("/q", "down")
		s.tell("reset cho mình")
	},
	"agreed": func(s *stage) {
		s.asks().press("/q", "down")
		s.tell("reset cho mình")
		s.press("y")
		s.hears()
	},
	"moved": func(s *stage) {
		s.asks().press("/d", "down", "down")
		s.tell("dời việc này sang thứ 6")
	},
	"nudge": func(s *stage) {
		s.asks().press("/t")
		s.to("Refunds")
		s.tell("việc này kẹt ở đâu")
		s.tell("nhắc bạn ấy làm tiếp")
	},
	"idle": func(s *stage) {
		s.asks().press("/a")
		s.tell("ai đang rảnh")
	},
	"calmly": func(s *stage) {
		s.fleet.Play("calm")
		s.asks().feed(nil)
		s.tell("hôm nay có gì")
	},
	"ring": func(s *stage) {
		s.phoneOf(45, 38)
		s.touch("press", 22, 36)
		s.touch("drag", 17, 30)
	},
	"tasks":   func(s *stage) { s.phoneOf(45, 38).tapItem(1) },
	"closely": func(s *stage) { s.phoneOf(45, 38).tapItem(2) },
	"keys":    func(s *stage) { s.press("?") },
	"answer": func(s *stage) {
		s.gives(s.current().ID)
		s.wait(2 * time.Second)
	},
	"due": func(s *stage) {
		s.feed(func(n *model.Snapshot) { n.Plan.Dates[0].When = s.clock.Add(-5 * time.Minute).Unix() })
		s.wait(time.Second)
	},
	"new": func(s *stage) {
		s.feed(func(n *model.Snapshot) {
			a := n.Asks[1]
			a.ID, a.Rev, a.Question = "another", "another", "Đăng ghi chú phát hành hôm nay?"
			n.Asks = append(n.Asks, a)
		})
		s.wait(time.Second)
	},
	"quiet": func(s *stage) {
		s.fleet.Play("calm")
		s.feed(nil)
		s.wait(time.Second)
	},
	"evening": func(s *stage) {
		s.fleet.Play("calm")
		s.clock = time.Date(2026, 12, 24, 21, 5, 0, 0, time.Local)
		s.feed(func(n *model.Snapshot) {
			for i := range n.Agents {
				n.Agents[i].State = model.Idle
			}
			n.Tasks = nil
			n.Plan.Dates = n.Plan.Dates[1:]
		})
	},
	"down": func(s *stage) {
		s.feed(func(n *model.Snapshot) {
			for i := range n.Sources {
				if n.Sources[i].Name == "quota" {
					n.Sources[i].State, n.Sources[i].At = "down", s.clock.Add(-4*time.Hour).Unix()
				}
			}
		})
	},
	"nobody": func(s *stage) {
		s.feed(func(n *model.Snapshot) {
			*n = model.Snapshot{Lang: n.Lang, Now: n.Now, From: n.From, Sources: n.Sources}
		})
	},
	"many": func(s *stage) {
		s.feed(func(n *model.Snapshot) {
			for i := range 80 {
				a := n.Asks[i%5]
				a.ID, a.Rev, a.Name, a.Question = fmt.Sprint("n", i), "r", fmt.Sprint("Việc ", i), fmt.Sprintf("Câu hỏi thứ %d?", i)
				n.Asks = append(n.Asks, a)
				if i < 20 {
					b := n.Agents[i%5]
					b.Name = fmt.Sprint("agent-", i)
					n.Agents = append(n.Agents, b)
				}
			}
			n.Cards = true
			for i := 20; i < len(n.Asks); i++ {
				n.Asks[i].Fold = "rest"
			}
		})
	},
}

func ansi(g *grid) string {
	var b strings.Builder
	for y := range g.H {
		g.Write(&b, y, 0, g.W)
		b.WriteByte('\n')
	}
	return b.String()
}

func same(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *renew {
		os.MkdirAll("testdata", 0o755)
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, _ := os.ReadFile(path)
	if got == string(want) {
		return
	}
	a, b := strings.Split(string(want), "\n"), strings.Split(got, "\n")
	for i := range min(len(a), len(b)) {
		if a[i] != b[i] {
			t.Errorf("%s, row %d, is new (go test ./internal/watch -update, then look at it)\n%s\n%s", path, i+1, a[i], b[i])
			return
		}
	}
	t.Errorf("%s has another height", path)
}

// The pictures in testdata are what a person sees: `cat` shows the .ansi ones.
func TestScreens(t *testing.T) {
	for _, theme := range []string{"dem", "giay"} {
		for _, name := range []string{"now", "look"} {
			for _, size := range [][2]int{{110, 32}, {45, 38}, {45, 19}} {
				s := newStage(t, "vi", theme)
				scenes[name](s)
				same(t, fmt.Sprintf("%s-%dx%d-%s.ansi", name, size[0], size[1], theme), ansi(s.paint(size[0], size[1])))
			}
		}
	}
	for name, play := range scenes {
		for _, size := range [][2]int{{110, 32}, {45, 38}} {
			if roomy[name] && size[0] > 100 { // the talk stands beside the section
				size = [2]int{150, 42}
			}
			s := newStage(t, "vi", "dem")
			play(s)
			same(t, fmt.Sprintf("%s-%dx%d.txt", name, size[0], size[1]), s.paint(size[0], size[1]).String())
		}
	}
	s := newStage(t, "en", "")
	same(t, "now-110x32-en.txt", s.paint(110, 32).String())
	if strings.Contains(ansi(s.paint(110, 32)), "38;") {
		t.Error("colours without colours")
	}
}

// roomy are the scenes that are kept on a wide screen.
var roomy = map[string]bool{"mates": true, "mate": true, "ask": true, "propose": true, "agreed": true, "moved": true, "nudge": true, "idle": true, "calmly": true, "list": true, "job": true}

// whole checks what every screen keeps: each row fills the screen, and no
// character is one a terminal could take for a command.
func (s *stage) whole(what string, w, h int) {
	s.Helper()
	g := s.paint(w, h)
	s.shown = g
	rows := strings.Split(strings.TrimSuffix(g.String(), "\n"), "\n")
	if g.W != w || g.H != h || len(rows) != h {
		s.Fatalf("%s: %dx%d gave %dx%d, %d rows", what, w, h, g.W, g.H, len(rows))
	}
	for _, r := range rows {
		if cell.Width(r) > w {
			s.Fatalf("%s: %dx%d has a row of %d: %q", what, w, h, cell.Width(r), r)
		}
		for _, c := range r {
			if !unicode.IsGraphic(c) {
				s.Fatalf("%s: %U in %q", what, c, r)
			}
		}
	}
}

func TestEverySizeHasAScreen(t *testing.T) {
	for name, play := range scenes {
		s := newStage(t, "vi", "dem")
		play(s)
		for w := 1; w < 230; w += 1 + w/5 {
			for h := 1; h < 70; h += 1 + h/4 {
				s.whole(name, w, h)
			}
		}
	}
}

// The snapshot without a put-off decision may come before the word that it was
// put off. The one after it opens all the same.
func TestTheNextOneOpensWhateverComesFirst(t *testing.T) {
	s := newStage(t, "en", "dem")
	a, next := s.current(), s.order[1]
	s.hold(a.ID, 0)
	for range 3 {
		s.feed(func(n *model.Snapshot) {
			off := n.Asks[0]
			off.Fold = "putOff"
			n.Asks = append(n.Asks[1:], off)
		})
	}
	s.close(s.find(a.ID), &receipt{})
	if s.cur != next {
		t.Errorf("%s is open, not %s", s.cur, next)
	}
}

// Any key and any touch at any time leaves a screen, and only motions that end.
func TestAnyKeyAnyTime(t *testing.T) {
	names := []string{"tab", "back-tab", "enter", "esc", "up", "down", "left", "right", "pgup", "pgdn", "home", "end", "backspace", "delete", "ctrl-u", "ctrl-w", "focus", "blur"}
	runes := []rune("123456790/+=dlaqnzvmt?jkho eđcc/r<>,.iixw")
	for seed := range uint64(12) {
		r := rand.New(rand.NewPCG(seed, 1))
		s := stageWith(t, []string{"en", "vi"}[seed%2], "dem", seed%4 >= 2) // half of them on the pages of the matters
		if seed%3 == 0 {
			s.asks()
		}
		w, h := s.w, s.h
		s.whole("start", w, h)
		for range 300 {
			what := ""
			switch n := r.IntN(10); {
			case n < 4:
				k := runes[r.IntN(len(runes))]
				what = string(k)
				s.key(tty.Key{Rune: k})
			case n < 6:
				what = names[r.IntN(len(names))]
				s.key(tty.Key{Name: what})
			case n < 9:
				x, y := r.IntN(w), r.IntN(h)
				what = fmt.Sprint("click ", x, ",", y)
				s.key(tty.Key{Name: "move", X: x, Y: y})
				s.whole(what, w, h)
				s.key(tty.Key{Name: "press", X: x, Y: y})
				for range r.IntN(4) {
					s.key(tty.Key{Name: "drag", X: r.IntN(w + 3), Y: y + r.IntN(9)})
					s.whole("drag from "+what, w, h)
				}
				s.key(tty.Key{Name: "release", X: x, Y: y})
				s.key(tty.Key{Name: "wheel-down", X: x, Y: y})
			default:
				w, h = 20+r.IntN(140), 5+r.IntN(50)
				if r.IntN(3) == 0 {
					s.feed(nil)
				}
			}
			for len(s.do) > 0 {
				(<-s.do)()
			}
			s.whole(what, w, h)
			s.wait(time.Duration(r.IntN(900)) * time.Millisecond)
			s.quit, s.busy = false, false
		}
		s.stop(thinking)
		if s.running != nil {
			s.hears()
		}
		s.wait(time.Minute)
		if len(s.moves) > 0 {
			t.Errorf("still moving: %v", s.moves)
		}
	}
}

// A screen where nothing moves asks for no frame.
func TestNoFrameWithoutMotion(t *testing.T) {
	s := newStage(t, "en", "dem")
	s.wait(time.Minute)
	s.paint(160, 40)
	end := s.clock.Add(time.Hour)
	if next := s.nextFrame(end); next.Sub(s.clock) > time.Second/breathFps {
		t.Error("the mark of a working agent does not breathe")
	}
	s.key(tty.Key{Name: "blur"})
	s.paint(160, 40)
	if next := s.nextFrame(end); next != end {
		t.Errorf("a frame after %v in a window nobody looks at", next.Sub(s.clock))
	}
	s.key(tty.Key{Name: "focus"})
	s.feed(func(n *model.Snapshot) {
		for i := range n.Agents {
			n.Agents[i].State = model.Idle
		}
	})
	s.paint(160, 40)
	if next := s.nextFrame(end); next != end {
		t.Errorf("a frame after %v while nobody works", next.Sub(s.clock))
	}
	s = newStage(t, "en", "dem")
	s.less = true
	s.press("down", "tab")
	s.paint(160, 40)
	if next := s.nextFrame(end); next != end || len(s.moves) > 0 {
		t.Errorf("less motion still moves: %v", s.moves)
	}
}

// What a card or a record says cannot reach the terminal, whatever draws it.
func TestHostileTexts(t *testing.T) {
	evil := "\x1b]52;c;aGk=\x07\u202e\u200b\r\n\x1b[2J" + strings.Repeat("ẹ̃", 60) + "漢字"
	for name, play := range scenes {
		s := newStage(t, "vi", "dem")
		s.feed(func(n *model.Snapshot) {
			for i := range n.Asks {
				a := &n.Asks[i]
				a.Question, a.What, a.Name, a.Agent = evil+a.Question, evil, evil, evil
				a.Flow = []string{evil, evil}
				for j := range a.Options {
					a.Options[j].Label, a.Options[j].Detail = evil, evil
					a.Options[j].Flow, a.Options[j].End = []string{evil, evil, evil}, &card.End{Text: evil}
				}
				if a.Pic == nil {
					continue
				}
				for j := range a.Pic.Nodes {
					a.Pic.Nodes[j].Label, a.Pic.Nodes[j].Sub = evil, evil
				}
				for j := range a.Pic.Rows {
					a.Pic.Rows[j].Label = evil
				}
				for j := range a.Pic.Choices {
					a.Pic.Choices[j].Say = evil
				}
			}
			for i := range n.Agents {
				n.Agents[i].Name = evil
			}
			for i := range n.Accounts {
				n.Accounts[i].Name = evil
			}
			for i := range n.Plan.Dates {
				n.Plan.Dates[i].Title, n.Plan.Dates[i].Who, n.Plan.Dates[i].Prep = evil, evil, evil
			}
			for i := range n.Plan.Work {
				n.Plan.Work[i].Title = evil
			}
		})
		if name != "answer" && name != "nobody" {
			play(s)
		}
		for _, size := range [][2]int{{110, 32}, {45, 38}, {45, 19}, {20, 9}} {
			s.whole(name, size[0], size[1])
		}
	}
}

// A picture never changes where the choices are: a click that was aimed at one
// must not hit another.
func TestLookingMovesNothing(t *testing.T) {
	for _, size := range [][2]int{{110, 32}, {160, 45}, {45, 38}, {45, 19}} {
		s := newStage(t, "vi", "dem")
		for range 5 {
			before := s.rowOf(size, "[1]")
			for range len(s.current().Options) {
				s.press("tab")
				if at := s.rowOf(size, "[1]"); at != before {
					t.Errorf("%v %s: the first choice moved from row %d to %d", size, s.cur, before, at)
				}
			}
			s.press("tab", "down")
		}
	}
}

func (s *stage) rowOf(size [2]int, text string) int {
	for i, r := range strings.Split(s.paint(size[0], size[1]).String(), "\n") {
		if strings.Contains(r, text) {
			return i
		}
	}
	return -1
}
