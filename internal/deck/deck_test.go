package deck

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/card"
	"github.com/Huy-Hieuu/quarterdeck/internal/config"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/source"
	"github.com/Huy-Hieuu/quarterdeck/internal/words"
)

var now = time.Date(2026, 6, 10, 15, 0, 0, 0, time.Local).Unix()

// line writes a status line ago minutes before now.
func line(ago int, text string) words.Line {
	verb, rest, _ := strings.Cut(text, ":")
	name, tags, _ := strings.Cut(verb, " ")
	l, ok := words.Parse(fmt.Sprintf("%s [at=%d] %s:%s", name, now-int64(ago)*60, tags, rest))
	if !ok {
		panic(text)
	}
	return l
}

func build(homes ...*source.Home) *model.Snapshot {
	return Build(Input{Now: now, Config: config.Default(), Homes: homes})
}

func ask(id string, f func(*model.Ask)) model.Ask {
	a := model.Ask{ID: id, Since: now - hour}
	if f != nil {
		f(&a)
	}
	return a
}

// A terminal nobody knows is not the work of the first mate.
func TestATerminalIsNoTaskOfAMate(t *testing.T) {
	block := source.Block{Session: "chat", ID: "1", State: "working", Title: "Something else", Updated: time.Unix(now, 0)}
	with := Input{Now: now, Config: config.Default(), Homes: []*source.Home{{Name: "first mate"}}, Blocks: []source.Block{block}}
	for _, a := range Build(with).Agents {
		if a.Task != "" {
			t.Errorf("%s: %q", a.Name, a.Task)
		}
	}
	with.Homes = nil
	if len(Build(with).Agents) == 0 {
		t.Error("without a home the terminals are all there is")
	}
}

func ids(list []model.Ask) string {
	var s []string
	for _, a := range list {
		s = append(s, a.ID)
	}
	return strings.Join(s, " ")
}

func TestRank(t *testing.T) {
	opt := []model.Option{{Label: "Yes", Reply: "yes"}}
	list := []model.Ask{
		ask("old", func(a *model.Ask) { a.Since -= hour }),
		ask("new", nil),
		ask("blocks", func(a *model.Ask) { a.Blocks = 2 }),
		ask("holds", func(a *model.Ask) { a.Holds = true }),
		ask("prod", func(a *model.Ask) { a.Tags = []string{"PROD"} }),
		ask("pick", func(a *model.Ask) { a.Options = opt }),
		ask("next-week", func(a *model.Ask) { a.Due = now + 6*day }),
		ask("today", func(a *model.Ask) { a.Due = now + 5*hour }),
	}
	Rank(list, now)
	if got := ids(list); got != "today pick prod holds blocks new next-week old" {
		t.Fatal(got)
	}
}

func TestFoldKeepsEverythingAndShowsOneOldItem(t *testing.T) {
	var list []model.Ask
	for i := range 8 {
		list = append(list, ask(fmt.Sprint("a", i), nil))
	}
	list = append(list, ask("closed", func(a *model.Ask) { a.Fold = "closed" }))
	for i := range 3 {
		list = append(list, ask(fmt.Sprint("old", i), func(a *model.Ask) { a.Fold, a.Since = "old", now-int64(40+i)*day }))
	}
	seen := map[string]bool{}
	for d := range int64(3) {
		in := append([]model.Ask(nil), list...)
		got := Fold(in, now+d*day, false)
		if len(got) != len(list) {
			t.Fatalf("lost items: %s", ids(got))
		}
		var top []model.Ask
		for _, a := range got {
			if a.Fold == "" {
				top = append(top, a)
			}
		}
		if len(top) != 5 || !strings.HasPrefix(top[4].ID, "old") {
			t.Fatalf("top = %s", ids(top))
		}
		seen[top[4].ID] = true
	}
	if len(seen) != 3 {
		t.Errorf("each day should show another old item, got %v", seen)
	}
}

func TestFoldAnsweredRowTakesNoPlace(t *testing.T) {
	var list []model.Ask
	for i := range 7 {
		list = append(list, ask(fmt.Sprint(i), nil))
	}
	list[0].Answer = &model.Answer{Text: "yes"}
	n := 0
	for _, a := range Fold(list, now, false) {
		if a.Fold == "" {
			n++
		}
	}
	if n != 6 {
		t.Fatalf("%d rows, want five open ones and the answered one", n)
	}
}

func TestDecisionCard(t *testing.T) {
	s := build(&source.Home{Name: "shop", Tasks: []*source.Task{{ID: "cart", Title: "Cart API", Section: "flight", HoldKind: "captain", HoldSet: now - 600,
		Hold:  "QUESTION: Ship the cart on PROD? ABOUT: The cart is <b>ready</b>. WAITS: The checkout page. RECOMMEND: Ship, all tests pass. ANSWER: 'ship' (ten minutes) or 'wait' DUE: 2026-06-10 LINK: https://git.example.com/1",
		Lines: []words.Line{line(20, "needs-decision: Ship the cart?")}}}})
	if len(s.Asks) != 1 {
		t.Fatalf("one hold is one card: %+v", s.Asks)
	}
	a := s.Asks[0]
	if a.Question != "Ship the cart on PROD?" || a.What != "The cart is <b>ready</b>" || a.Waits != "The checkout page" || a.Due == 0 || !a.Holds {
		t.Errorf("card: %+v", a)
	}
	if len(a.Options) != 2 || !a.Options[0].Rec || a.Options[0].Why != "all tests pass" || a.Options[0].Detail != "ten minutes" || a.Options[1].Rec {
		t.Errorf("options: %+v", a.Options)
	}
	if s.Agents[0].State != model.You {
		t.Errorf("lane state %s", s.Agents[0].State)
	}
}

func TestRecordWithoutOptionsGetsNone(t *testing.T) {
	s := build(&source.Home{Name: "shop", Tasks: []*source.Task{{ID: "x", Title: "X", Section: "flight", HoldKind: "captain", Hold: "Should the old page stay?", HoldSet: now - 60}}})
	if a := s.Asks[0]; a.Options != nil || a.Question != "Should the old page stay?" || a.Raw == "" {
		t.Fatalf("%+v", a)
	}
}

func TestQuestionWithoutARecordIsKeptApart(t *testing.T) {
	task := func(ago int) *source.Task {
		return &source.Task{ID: fmt.Sprint("t", ago), Lines: []words.Line{line(ago, fmt.Sprintf("needs-decision: Is number %d fine? ANSWER: 'yes' or 'no'", ago))}}
	}
	s := build(&source.Home{Name: "shop", Tasks: []*source.Task{task(30), task(3 * 24 * 60)}})
	got := map[string]string{}
	for _, a := range s.Asks {
		got[a.Task] = a.Fold
	}
	if got["shop/t30"] != "" || got["shop/t4320"] != "loose" || len(got) != 2 {
		t.Fatalf("%v", got)
	}
}

func TestResolvedLineClosesItsQuestion(t *testing.T) {
	s := build(&source.Home{Name: "shop", Tasks: []*source.Task{{ID: "a", Lines: []words.Line{
		line(50, "needs-decision [key=one]: First?"), line(40, "needs-decision [key=two]: Second?"), line(30, "resolved [key=one]: yes")}}}})
	if len(s.Asks) != 1 || s.Asks[0].Question != "Second?" {
		t.Fatalf("%+v", s.Asks)
	}
}

func TestTaskStates(t *testing.T) {
	idle, busy := source.Busy{Known: true, At: now}, source.Busy{Known: true, On: true, At: now}
	for _, c := range []struct {
		name   string
		busy   source.Busy
		line   words.Line
		state  string
		silent bool
	}{
		{"working and busy", busy, line(120, "working: Building."), model.Run, false},
		{"fresh line, idle terminal", idle, line(5, "working: Building."), model.Run, false},
		{"says working, terminal idle", idle, line(60, "working: Building."), model.Bad, true},
		{"no proof for hours", source.Busy{}, line(5*60, "working: Building."), model.Wait, false},
		{"blocked", idle, line(30, "blocked: VPN is down."), model.Bad, false},
		{"waits for a client", idle, line(30, "paused [wait=client]: Sent to the client."), model.Wait, false},
	} {
		s := build(&source.Home{Name: "shop", Tasks: []*source.Task{{ID: "a", Title: "A", Section: "flight", Busy: c.busy, Lines: []words.Line{c.line}}}})
		if len(s.Tasks) != 1 || s.Tasks[0].State != c.state || s.Tasks[0].Silent != c.silent {
			t.Errorf("%s: %+v", c.name, s.Tasks)
		}
	}
}

func TestSegmentsDoNotOverlap(t *testing.T) {
	s := build(&source.Home{Name: "shop", Tasks: []*source.Task{
		{ID: "a", Title: "A", Section: "flight", Lines: []words.Line{line(300, "working: One."), line(280, "blocked: VPN is down."), line(200, "working: Two."), line(100, "paused [wait=client]: Sent.")}},
		{ID: "b", Title: "B", Section: "flight", Lines: []words.Line{line(290, "working: Three."), line(190, "working: Four.")}},
	}})
	segs := s.Agents[0].Segs
	if len(segs) == 0 {
		t.Fatal("no segments")
	}
	cause := false
	for i, x := range segs {
		if x.From >= x.To || x.From < s.From || x.To > now || i > 0 && x.From < segs[i-1].To {
			t.Fatalf("segment %d of %+v", i, segs)
		}
		cause = cause || x.State == model.Bad && x.Cause == "Network"
	}
	if !cause {
		t.Errorf("the VPN stretch lost its cause: %+v", segs)
	}
}

func TestWeekCountsReportsAndRepeats(t *testing.T) {
	s := build(&source.Home{Name: "shop", Mate: true, Report: []words.Line{
		line(9*24*60, "done: Too old."), line(600, "done: One."), line(500, "working: Two."), line(400, "blocked: VPN is down."), line(300, "blocked: DNS timed out.")}})
	if e := s.Week.Effect; len(e) != 1 || e[0].Done != 1 || e[0].Working != 1 || e[0].Blocked != 2 {
		t.Fatalf("%+v", e)
	}
	if r := s.Week.Repeats; len(r) != 1 || r[0].Name != "Network" || r[0].Count != 2 {
		t.Fatalf("%+v", r)
	}
}

func TestHasWordNeedsWholeWords(t *testing.T) {
	if hasWord("the pdns server", []string{"dns"}) || !hasWord("dns: no answer", []string{"dns"}) || !hasWord("pdns, then dns", []string{"DNS"}) {
		t.Fatal("word borders")
	}
}

func TestWaitingCommentOnABoard(t *testing.T) {
	s := Build(Input{Now: now, Config: config.Default(), Homes: []*source.Home{{Name: "main", Path: "/f"}, {Name: "shop", Path: "/s"}},
		Boards: []source.Board{{File: "/s/data/plan.html", URL: "http://127.0.0.1:1/a", Pending: 1}, {File: "/s/data/read.html", URL: "http://127.0.0.1:1/b", Pending: 1, Listening: true}}})
	if len(s.Tasks) != 1 || s.Tasks[0].Agent != "shop" || s.Tasks[0].Wait != "unread" {
		t.Fatalf("%+v", s.Tasks)
	}
}

// The hub adds tags, answers and links to a snapshot; none of it may show up
// in the next one through the remembered texts.
func TestMemoGivesTheSamePicture(t *testing.T) {
	home := func() *source.Home {
		return &source.Home{Name: "shop", Tasks: []*source.Task{{ID: "cart", Title: "Cart API", Section: "flight", HoldKind: "captain", HoldSet: now - 600,
			Hold:  "QUESTION: Ship the cart on PROD? RECOMMEND: Ship, all tests pass. ANSWER: 'ship' or 'wait' LINK: https://git.example.com/1",
			Lines: []words.Line{line(50, "done: The page works, see https://git.example.com/2"), line(20, "working: Running the tests")}}}}
	}
	in := Input{Now: now, Config: config.Default(), Homes: []*source.Home{home()}}
	want, _ := json.Marshal(Build(in))
	in.Memo = &Memo{}
	for i := range 3 {
		s := Build(in)
		if got, _ := json.Marshal(s); string(got) != string(want) {
			t.Fatalf("build %d differs:\n%s\n%s", i, got, want)
		}
		s.Asks[0].Options[0].Label = "changed"
		s.Asks[0].Tags = append(s.Asks[0].Tags, "changed")
	}
	in.Homes = nil
	Build(in)
	Build(in)
	if n := len(in.Memo.records.now) + len(in.Memo.records.last) + len(in.Memo.sentences.last); n != 0 {
		t.Errorf("%d texts kept after they are gone", n)
	}
}

// Lower case and upper case of these letters differ in length.
func TestDecisionWithLettersThatChangeLength(t *testing.T) {
	for _, raw := range []string{
		"QUESTION: Go? RECOMMEND: \u212a. ANSWER: 'k' or 'no'",
		"QUESTION: Go? RECOMMEND: \u0130\u0130\u0130: yes. ANSWER: '\u0130\u0130\u0130' or 'no'",
		"QUESTION: Go? RECOMMEND: \u023a\u023a, because. ANSWER: '\u2c65\u2c65' or 'no'",
	} {
		s := build(&source.Home{Name: "shop", Tasks: []*source.Task{{ID: "x", Title: "X", Section: "flight", Hold: raw, HoldKind: "captain", HoldSet: now}}})
		if len(s.Asks) != 1 || len(s.Asks[0].Options) != 2 || s.Asks[0].Question != "Go?" {
			t.Errorf("%q: %+v", raw, s.Asks)
		}
	}
}

func TestABadRecordDoesNotHideTheOthers(t *testing.T) {
	in := Input{Now: now, Config: config.Default(), Homes: []*source.Home{{Name: "shop", Tasks: []*source.Task{
		{ID: "bad", Title: "Bad", Section: "flight", Lines: []words.Line{line(5, "working: Breaks the reader.")}},
		{ID: "good", Title: "Good", Section: "flight", Lines: []words.Line{line(5, "working: Building the page.")}},
	}}}, Rewrite: func(raw, _ string) string {
		if strings.HasPrefix(raw, "Breaks") {
			panic("bad record")
		}
		return ""
	}}
	if s := Build(in); len(s.Tasks) != 1 || s.Tasks[0].Name != "Good" {
		t.Fatalf("%+v", s.Tasks)
	}
}

func TestRevisionFollowsQuestionAndOptions(t *testing.T) {
	rev := func(raw string) string {
		s := build(&source.Home{Name: "shop", Tasks: []*source.Task{{ID: "x", Title: "X", Section: "flight", Hold: raw, HoldKind: "captain", HoldSet: now}}})
		return s.Asks[0].Rev
	}
	a := rev("QUESTION: Ship it? ANSWER: 'yes' or 'no'")
	if a == "" || a != rev("QUESTION: Ship it? ANSWER: 'yes' or 'no'") || a == rev("QUESTION: Drop it? ANSWER: 'yes' or 'no'") || a == rev("QUESTION: Ship it? ANSWER: 'yes' or 'later'") {
		t.Fatal(a)
	}
}

func TestAHugeRecordTakesNoTime(t *testing.T) {
	huge, start := strings.Repeat("(", 64<<10), time.Now() // the longest line the reader gives
	s := build(&source.Home{Name: "shop", Tasks: []*source.Task{{ID: "x", Title: huge, Section: "flight", Hold: "QUESTION: Go? ANSWER: 'yes' or 'no' " + huge, HoldKind: "captain", HoldSet: now,
		Lines: []words.Line{line(5, "working: "+huge)}}}})
	if d := time.Since(start); d > 20*time.Second || len(s.Asks) != 1 || s.Asks[0].Question != "Go?" {
		t.Fatalf("%v, %d decisions", d, len(s.Asks))
	}
}

// Only a question with a choice is a decision. With a card folder it has to be
// a written card; what the agents tell each other is counted, and no more.
func TestOnlyClearDecisions(t *testing.T) {
	hold := func(id string, ago int, text string) *source.Task {
		return &source.Task{ID: id, Title: id, Section: "queued", HoldKind: "captain", HoldSet: now - int64(ago)*hour, Hold: text}
	}
	h := &source.Home{Name: "shop", Tasks: []*source.Task{
		hold("fresh", 3, "QUESTION: Open on Monday? ANSWER: 'yes' or 'no'"),
		hold("carded", 60*24, "QUESTION: Second oven, PROD? ANSWER: 'yes' or 'no'"),
		hold("answered", 2, "The oven agent answered A (mark only)"),
		hold("proven", 2, "PROVEN, not an incident: the old timer is the cause"),
		hold("open", 2, "QUESTION: What about the door?"),
		hold("empty", 2, "QUESTION: Paint the wall?"),
	}}
	oven := card.Card{ID: "shop/carded", Question: "Buy an oven?", Why: "The queue is long.", Options: []card.Option{{Label: "Buy", Reply: "buy it", Recommended: true}, {Label: "Wait", Reply: "wait"}}}
	cards := map[string]card.Card{oven.ID: oven, "shop/none": {ID: "shop/none"}, "shop/empty": {ID: "shop/empty", Question: "Paint it?"}}
	read := func(cards map[string]card.Card) (*model.Snapshot, string) {
		s := Build(Input{Now: now, Config: config.Default(), Homes: []*source.Home{h}, Cards: cards})
		out := ""
		for _, a := range s.Asks {
			out += " " + strings.TrimPrefix(a.ID, "shop/") + ":" + a.Fold
		}
		return s, out
	}
	s, got := read(cards)
	if got != " carded: empty:note fresh:note answered:note proven:note open:note" {
		t.Error(got)
	}
	a := s.Asks[0]
	if a.Question != "Buy an oven?" || a.What != "The queue is long." || a.Options[0].Reply != "buy it" || !a.Options[0].Rec || !a.Carded || !strings.Contains(a.Raw, "Second oven") {
		t.Errorf("%+v", a)
	}
	if _, got = read(nil); got != " fresh: carded: answered:note proven:note open:note empty:note" {
		t.Errorf("without a folder a question needs its choices: %s", got)
	}
	if _, got = read(map[string]card.Card{}); strings.Contains(got, ": ") {
		t.Errorf("an empty folder: %s", got)
	}
	h.Tasks[1].Hold = "The oven shop called again."
	if again, _ := read(cards); again.Asks[0].Rev != a.Rev {
		t.Error("the card says the same, so it is the same question")
	}
	oven.Why = "The queue is shorter now."
	if again, _ := read(map[string]card.Card{oven.ID: oven}); again.Asks[0].Rev == a.Rev {
		t.Error("the card has new words")
	}
}

// A second mate reports a hold of its own, and a task and its report share a
// key: one decision, one card, whichever id the card was written for.
func TestOneDecisionUnderTwoIds(t *testing.T) {
	const ask = "QUESTION: Buy flour? ANSWER: 'yes' or 'no'"
	for _, c := range []struct{ card, want string }{
		{"shop#captain-hold-flour-1", "shop#captain-hold-flour-1"},
		{"shop/flour", "shop/flour"},
		{"shop#flour", "shop#flour"},
		{"", "shop/flour"},
	} {
		h := &source.Home{Name: "shop", Mate: true, Path: "/shop", Tasks: []*source.Task{
			{ID: "flour", Title: "Flour", Section: "queued", HoldKind: "captain", HoldSet: now - hour, Hold: ask}},
			Report: []words.Line{line(5, "needs-decision [key=captain-hold-flour-1]: captain hold flour: "+ask), line(4, "needs-decision [key=flour]: Flour or no flour? ANSWER: 'flour' or 'none'")}}
		in := Input{Now: now, Config: config.Default(), Homes: []*source.Home{h}}
		if c.card != "" {
			in.Cards = map[string]card.Card{c.card: {ID: c.card, Question: "Flour today?", Options: []card.Option{{Label: "Yes", Reply: "yes"}}}}
		}
		s := Build(in)
		if len(s.Asks) != 1 || s.Asks[0].ID != c.want || s.Asks[0].Fold != "" {
			t.Errorf("%q: %+v", c.card, s.Asks)
		}
	}
	for _, c := range [][2]string{{"shop/a#k", "shop#k"}, {"shop/a#", "shop/a"}, {"shop#captain-hold-a-b-2", "shop/a-b"}} {
		if !Same(c[0], c[1]) || !Same(c[1], c[0]) {
			t.Error(c)
		}
	}
	for _, c := range [][2]string{{"shop/a#k", "shop/a#l"}, {"shop/a", "shop/b"}, {"shop/a", "mill/a"}} {
		if Same(c[0], c[1]) {
			t.Error(c)
		}
	}
}

// A task whose record asks nothing clear does not wait for the person.
func TestATaskWithoutADecisionWaitsForTheAgents(t *testing.T) {
	for text, want := range map[string]string{"The oven agent answered A": model.Wait, "QUESTION: Buy it? ANSWER: 'yes' or 'no'": model.You} {
		s := build(&source.Home{Name: "shop", Tasks: []*source.Task{{ID: "x", Title: "Oven", Section: "flight", Lines: []words.Line{line(20, "needs-decision: "+text)}}}})
		if s.Tasks[0].State != want || s.Agents[0].State != want {
			t.Errorf("%s: %s %s", text, s.Tasks[0].State, s.Agents[0].State)
		}
	}
}

// The board has a lane for every mate, in the order of the homes, and a row
// says what a person would say about it: no ids, no files, no links.
func TestBoard(t *testing.T) {
	old := now - 9*day
	s := build(
		&source.Home{Name: "first mate", Tasks: []*source.Task{
			{ID: "cart-fix", Title: "Cart: fix the total docs/cart.md https://example.com/pr/4 -", Section: "flight", Since: now - 2*day, Busy: source.Busy{Known: true, On: true, At: now}, Lines: []words.Line{line(5, "working: Building.")}},
			{ID: "pay", Title: "Pay", Section: "flight", Lines: []words.Line{line(30, "blocked: The bank does not answer.")}},
			{ID: "oven", Title: "Oven", Section: "flight", Lines: []words.Line{line(20, "needs-decision: QUESTION: Buy it? ANSWER: 'yes' or 'no'")}},
			{ID: "later", Title: "", Section: "queued"},
			{ID: "shipped", Title: "Shipped", Section: "done", Ended: now - day, Lines: []words.Line{line(60, "done: It is online.")}},
			{ID: "long-ago", Title: "Long ago", Section: "done", Ended: old},
			{ID: "stray", Title: "Only files"},
		}},
		&source.Home{Name: "shop"},
	)
	if len(s.Board) != 2 || s.Board[0].Mate != "first mate" || s.Board[1].Mate != "shop" || s.Board[1].Rows == nil || len(s.Board[1].Rows) != 0 {
		t.Fatalf("lanes: %+v", s.Board)
	}
	var got []string
	for _, p := range s.Board[0].Rows {
		got = append(got, p.Title+"="+p.State)
		if strings.Contains(p.Title, "/") || strings.Contains(p.Title, "http") {
			t.Errorf("a title with a file or a link: %q", p.Title)
		}
	}
	want := []string{"Cart: fix the total=" + model.Run, "Pay=" + model.Bad, "Oven=" + model.You, "Later=" + model.Planned, "Shipped=" + model.Done}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("rows\n%q, want\n%q", got, want)
	}
	if r := s.Board[0].Rows; r[0].Since != now-2*day || r[4].At != now-60*60 {
		t.Errorf("since %d, done at %d", r[0].Since-now, r[4].At-now)
	}
}

// A row of the work file that waits for the person is something to answer, or
// it names the decision that is. The file itself is shared, so it stays as it is.
func TestRowsOfTheWorkFileWait(t *testing.T) {
	home := &source.Home{Name: "first mate", Tasks: []*source.Task{{ID: "cart", Lines: []words.Line{line(5, "needs-decision [key=ship]: Ship the cart? ANSWER: 'ship it' or 'wait'")}}}}
	first := Build(Input{Now: now, Homes: []*source.Home{home}, Config: config.Default()})
	if len(first.Asks) != 1 {
		t.Fatalf("%d decisions", len(first.Asks))
	}
	id := first.Asks[0].ID
	pl := &model.Plan{File: true, Work: []model.Job{
		{Title: "The cart", State: "you", Card: id},
		{Title: "Sign it", State: "you", Act: "page 3", Group: "Shop", Due: now + 60},
		{Title: "Sign it", State: "you", Act: "page 3", Group: "Shop"},
		{Title: "Pick one", State: "you", ID: "pick", Card: "nobody/knows-it", Own: &card.Card{Why: "why", Options: []card.Option{{Label: "A", Reply: "a"}}}},
		{Title: "Build", State: "running"},
	}}
	s := Build(Input{Now: now, Homes: []*source.Home{home}, Config: config.Default(), Plan: pl})
	w := s.Plan.Work
	if w[0].Ask != nil || w[0].Card != id || w[2].Ask != nil || w[4].Ask != nil {
		t.Errorf("twins: %+v", w)
	}
	if a := w[1].Ask; a == nil || !a.Work || a.Agent != "first mate" || a.Waits != "page 3" || a.Due != now+60 || a.Project != "Shop" {
		t.Errorf("%+v", a)
	}
	if a := w[3].Ask; a == nil || w[3].Card != "" || len(a.Options) != 1 || a.What != "why" || a.Question != "Pick one" {
		t.Errorf("%+v", a)
	}
	if pl.Work[1].Ask != nil {
		t.Error("the file that is shared changed")
	}
	was := *w[3].Ask
	pl.Work[3].Title = "Pick the other one"
	if a := Build(Input{Now: now, Homes: []*source.Home{home}, Config: config.Default(), Plan: pl}).Plan.Work[3].Ask; a.ID != was.ID || a.Rev == was.Rev {
		t.Error("a row with an id is the same row under another title, with a new question")
	}
}

// An answer is a new one only when it says something new.
func TestAnswersToRead(t *testing.T) {
	row := func(change func(*model.Job)) *model.Ask {
		j := model.Job{ID: "restore", Title: "Restore", State: "done", Mine: "Does it work?", Says: []string{"Yes."}, Unread: true}
		change(&j)
		return Build(Input{Now: now, Config: config.Default(), Plan: &model.Plan{File: true, Work: []model.Job{j}}}).Plan.Work[0].Ask
	}
	was := row(func(*model.Job) {})
	if was == nil || !was.Unread || was.Mine != "Does it work?" || len(was.Says) != 1 {
		t.Fatalf("%+v", was)
	}
	if a := row(func(j *model.Job) { j.Title, j.State, j.Due = "Trial restore", "running", now+60 }); a.Rev != was.Rev || a.Due != 0 {
		t.Errorf("it says the same: %+v", a)
	}
	if a := row(func(j *model.Job) { j.Says = append(j.Says, "In 40 minutes.") }); a.ID != was.ID || a.Rev == was.Rev {
		t.Errorf("it says more: %+v", a)
	}
	if a := row(func(j *model.Job) { j.State = "you" }); a.Unread {
		t.Error("a decision is a decision")
	}
	if a := row(func(j *model.Job) { j.Unread = false }); a != nil {
		t.Errorf("%+v", a)
	}
}

// What an agent holds runs, and what somebody else holds waits. A subject that
// is said again is new, also in the same words.
func TestSubjectsInTheList(t *testing.T) {
	home := &source.Home{Name: "first mate"}
	row := func(j model.Job) model.Job {
		j.ID, j.Log, j.Title = "plan", true, "Plan"
		return Build(Input{Now: now, Homes: []*source.Home{home}, Config: config.Default(), Plan: &model.Plan{Work: []model.Job{j}}}).Plan.Work[0]
	}
	if j := row(model.Job{State: "others", Waits: "First mate"}); j.State != "running" || j.Waits != "" || j.Ask != nil {
		t.Errorf("%+v", j)
	}
	if j := row(model.Job{State: "others", Waits: "Mia"}); j.State != "others" || j.Waits != "Mia" {
		t.Errorf("%+v", j)
	}
	a := row(model.Job{State: "done", Unread: true, Says: []string{"Yes."}, Round: 5, At: 9}).Ask
	b := row(model.Job{State: "done", Unread: true, Says: []string{"Yes."}, Round: 7}).Ask
	c := row(model.Job{State: "done", Unread: true, Says: []string{"Yes."}, Round: 5, Next: "x"}).Ask
	if a.Task != "plan" || a.Since != 5 || a.ID != b.ID || a.Rev == b.Rev || a.Rev != c.Rev {
		t.Errorf("%+v %+v", a, b)
	}
}
