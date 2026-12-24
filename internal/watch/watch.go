// Package watch is the live view in the terminal. It shows what the web page
// shows, and it is a client of the same server, so both agree on the answers.
package watch

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/paint"
	"github.com/Huy-Hieuu/quarterdeck/internal/say"
	"github.com/Huy-Hieuu/quarterdeck/internal/state"
	"github.com/Huy-Hieuu/quarterdeck/internal/tty"
)

const (
	escWait   = 40 * time.Millisecond  // an Esc without more after this long is the key
	afterPick = 600 * time.Millisecond // a digit this soon after a choice is a key pressed twice
	afterMove = 800 * time.Millisecond // or it was meant for the card that just went away
	toastFor  = 6 * time.Second
)

// Run shows the view until the person quits.
func Run(ctx context.Context, o Options) error {
	before := takeOver()
	term, err := tty.Open(os.Stdin, os.Stdout)
	if err != nil {
		return fmt.Errorf("watch: %w", err)
	}
	var notes tail
	log.SetOutput(&notes) // a line in the middle of the screen would destroy it
	u := newUI(o)
	u.unpack(before)
	defer func() {
		r := recover()
		term.Close()
		log.SetOutput(os.Stderr)
		notes.print()
		if r != nil {
			panic(r)
		}
	}()
	input := make(chan []byte)
	go read(input)
	for {
		u.probe()
		err = u.loop(ctx, term, input)
		term.Close()
		if !u.restart || err != nil {
			break
		}
		// The next program takes this place. When it cannot, this one goes on.
		l := u.pack()
		failed := o.Program.start(l)
		if term, err = tty.Open(os.Stdin, os.Stdout); err != nil {
			return fmt.Errorf("watch: %w", err)
		}
		u = newUI(o)
		u.unpack(l)
		u.warn(u.words.T("newFails", "m", plain(failed).Error()), 3*toastFor)
	}
	for _, s := range u.lost {
		fmt.Println(cell.Line{cell.T(cell.Plain, u.words.T("failed")+":", s)})
	}
	return err
}

// read hands on what is typed until the terminal is gone.
func read(input chan<- []byte) {
	defer close(input)
	for {
		b := make([]byte, 4<<10)
		n, err := os.Stdin.Read(b)
		if n == 0 || err != nil {
			return
		}
		input <- b[:n]
	}
}

// tail keeps the last lines of the log for the end.
type tail struct {
	mu    sync.Mutex
	lines []string
}

func (t *tail) Write(b []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.lines = append(t.lines[max(0, len(t.lines)-9):], string(b))
	return len(b), nil
}

func (t *tail) print() {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, l := range t.lines {
		fmt.Fprintln(os.Stderr, cell.Line{cell.T(cell.Plain, l)})
	}
}

// ui is the state of the view. Only the loop touches it; work that takes time
// runs elsewhere and hands its result back as a function in do.
type ui struct {
	opt    Options
	words  *say.Words
	screen *tty.Screen
	link   *link
	ctx    context.Context
	do     chan func()
	now    func() time.Time

	// How it looks.
	p        *paint.Theme
	auto     bool // the theme follows the terminal
	sign     signs
	measured int // signs whose width the terminal has said
	less     bool
	blurred  bool // another window has the focus

	// What is shown.
	snap    *model.Snapshot
	offline bool
	due     []*model.Ask // dates whose time has come, as decisions
	dueDate map[*model.Ask]*model.Date
	dated   []model.Date    // the dates, until the snapshot changes
	fresh   map[string]bool // came in while another card was open
	known   map[string]bool // every decision seen so far

	cur    string // the open card
	all    bool   // folded decisions are shown too
	view   string // "" the panels, or a page: quota, week, dates, work, pic, read, and in one column tasks, closely
	help   bool
	pane   bool // the arrows move over the agents
	agent  int  // the open agent, or -1
	sel    int  // the chosen row of a page, or -1
	down   int  // rows a page is scrolled
	scroll int  // rows the one column is scrolled
	fleetY int  // where the agents are in it
	putOff bool // the card asks until when

	// The picture: the choice looked at with Tab, and what was drawn before.
	seen, seenNow, seenBefore int
	seenAsk                   string

	// An answer on its way.
	held     string // the decision whose choice the server does not have yet
	busy     bool
	chosen   int
	gone     *model.Ask // the card that closes
	goneOff  bool
	done     *receipt
	picked   time.Time               // last choice
	moved    time.Time               // last time the card changed without a key
	order    []string                // the open decisions, when the open card was last one of them
	past     []choice                // answered here, for undo
	settled  map[string]bool         // dates handled here, until the snapshot says the same
	answered map[string]int64        // the same for decisions, and when
	undone   map[string]model.Answer // taken back here: an older snapshot may still have it

	// The talk about a decision, and the step that ends it. Typed text is only
	// ever a message; the sentence of the final step is what decides.
	typing   string            // "", talk, final or date
	field    field             // what is typed
	target   string            // the decision it is for
	talkUp   int               // rows of the talk below the ones on the screen
	telling  string            // the decision whose message the server does not have yet
	drafts   map[string]string // messages that were not sent
	final    string            // the decision that shows its final sentence
	finals   map[string]string // that sentence, for each decision
	finalAt  time.Time         // when it was put on the screen
	rev      string            // of the question it answers
	base     string            // start of a sentence that needs a value
	boxWidth int               // cells of a row in the box
	editDate *model.Date

	moves      map[string]motion
	born       time.Time
	breathing  bool // a working agent is on the screen
	breathRows []int
	refillFrom float64

	narrow, short bool // one column; only the card
	zones         []zone
	shown         *grid
	hover         string
	pressed       string
	dragY         int
	dragged       bool

	toast  string
	bad    bool // it says that something went wrong
	until  time.Time
	warned bool // quitting was asked for while a reply waits
	quit   bool

	// The menu of the one column.
	ring         ring
	ringOn       bool // the button is on the screen
	ringUsed     bool
	trail        []spot // where the person was, the last one at the end
	tallW, tallH int    // the tallest screen of this width: a lower one has a keyboard

	// The borders between the panels.
	panes         state.Panes
	at            split // the last wide screen
	wideW, wideH  int   // its size, 0 when the screen is not wide
	grab          grab
	edge          string // the one that the keys move
	lit, litToast string // the one that was named, and while which note it is shown
	tapped        string
	tappedAt      time.Time

	// The key r.
	build, settings string // of the program and the config that run
	reloading       bool
	resumed         bool     // it was started by that key, and not all is read yet
	restart         bool     // the program starts again as soon as nothing is on its way
	newer           bool     // the one on disk is not the one that runs
	checked         int64    // when everything was read again
	lost            []string // replies that were not sent
	present         time.Time
}

func newUI(o Options) *ui {
	u := &ui{opt: o, words: say.In(o.Config.Lang), screen: &tty.Screen{Out: os.Stdout}, now: time.Now, less: o.Less, sign: fine(),
		do: make(chan func(), 16), drafts: map[string]string{}, finals: map[string]string{}, moves: map[string]motion{},
		fresh: map[string]bool{}, settled: map[string]bool{}, answered: map[string]int64{}, undone: map[string]model.Answer{}, agent: -1, sel: -1, seen: -1, seenNow: -1, seenBefore: -1, chosen: -1}
	u.born = u.now()
	u.panes = o.File.Panes()
	u.ringUsed = o.File.RingUsed()
	u.build, u.settings = o.Program.build(), o.Program.settings()
	u.p, u.auto = pickTheme(o)
	return u
}

func (u *ui) loop(ctx context.Context, term *tty.Terminal, input <-chan []byte) error {
	ctx, stop := context.WithCancel(ctx)
	u.ctx = ctx
	fatal, ended := make(chan error, 1), make(chan struct{})
	u.link = &link{Options: u.opt,
		got:  func(s *model.Snapshot) { u.later(func() { u.update(s) }) },
		lost: func() { u.later(func() { u.offline = true }) }}
	go func() {
		defer close(ended)
		if err := u.link.run(ctx); err != nil {
			fatal <- err
		}
	}()
	defer func() { // the folder is given back before the process ends
		u.lost = u.unsent()
		stop()
		<-ended
	}()

	signals := make(chan os.Signal, 4)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGWINCH, syscall.SIGCONT)
	defer signal.Stop(signals)
	var keys tty.Keys
	esc, wake := time.NewTimer(time.Hour), time.NewTimer(time.Hour)
	defer esc.Stop()
	defer wake.Stop()
	changed := true
	for !u.quit {
		if changed {
			u.settle()
			if err := u.draw(); err != nil {
				return nil // the terminal is gone
			}
		}
		next := u.now().Truncate(time.Minute).Add(time.Minute) // ages change
		if u.toast != "" && u.until.Before(next) {
			next = u.until
		}
		if u.restartNow() {
			return nil
		}
		if u.restart { // something is still on its way
			next = u.now().Add(200 * time.Millisecond)
		}
		next = u.nextFrame(next)
		wake.Reset(max(next.Sub(u.now()), 5*time.Millisecond))
		changed = true
		select {
		case <-ctx.Done():
			return nil
		case err := <-fatal:
			return err
		case f := <-u.do:
			f()
		case s := <-signals:
			switch s {
			case syscall.SIGWINCH:
				u.screen.Clear()
			case syscall.SIGCONT:
				term.Resume()
				u.screen.Clear()
			default:
				time.AfterFunc(2*time.Second, func() { os.Exit(1) }) // the guard restores the terminal
				return nil
			}
		case b, ok := <-input:
			if !ok {
				return nil
			}
			changed = false
			for _, k := range keys.Feed(b) {
				changed = u.key(k) || changed
			}
			if keys.Open() {
				esc.Reset(escWait)
			}
		case <-esc.C:
			for _, k := range keys.Flush() {
				u.key(k)
			}
		case <-wake.C:
			u.remind()
			u.lookForNewer()
		}
		if u.toast != "" && !u.now().Before(u.until) {
			u.toast, changed = "", true
		}
	}
	return nil
}

func (u *ui) draw() error {
	g := u.paint(u.size())
	u.shown = g
	return u.screen.Draw(g)
}

func (u *ui) size() (w, h int) {
	w, h = tty.Size(os.Stdout)
	return max(w, 1), max(h, 1)
}

// later runs f in the loop.
func (u *ui) later(f func()) {
	select {
	case u.do <- f:
	case <-u.ctx.Done():
	}
}

func (u *ui) say(text string, d time.Duration) {
	u.toast, u.bad, u.until = cell.Clean(text), false, u.now().Add(d)
}

func (u *ui) warn(text string, d time.Duration) {
	u.say(text, d)
	u.bad = true
}

func (u *ui) problem(code string) { u.warn(u.words.Err[code], toastFor) }

// unsent lists the replies that end with this process.
func (u *ui) unsent() (out []string) {
	if u.snap == nil || u.link.unsent() == 0 {
		return nil
	}
	for _, a := range u.snap.Asks {
		if a.Answer != nil && a.Answer.State == "pending" {
			out = append(out, a.Answer.Text)
		}
	}
	return out
}

// open lists the decisions that wait: dates whose time has come, then the
// others in their order.
func (u *ui) open() []*model.Ask {
	if u.snap == nil {
		return nil
	}
	out := make([]*model.Ask, 0, 16)
	for _, a := range u.due {
		if !u.settled[a.ID] {
			out = append(out, a)
		}
	}
	for i := range u.snap.Asks {
		a := &u.snap.Asks[i]
		if a.ID == u.cur && a.Fold != "closed" || a.Fold == "" || u.all && a.Fold != "closed" && a.Fold != "answered" {
			if a.ID == u.held || a.Open() && u.answered[a.ID] == 0 {
				out = append(out, a)
			}
		}
	}
	return out
}

func (u *ui) current() *model.Ask {
	list := u.open()
	if i := place(list, u.cur); i >= 0 {
		return list[i]
	}
	if len(list) > 0 {
		return list[0]
	}
	return nil
}

func place(list []*model.Ask, id string) int {
	for i, a := range list {
		if a.ID == id {
			return i
		}
	}
	return -1
}

// keepOrder notes the order the person sees, as long as the open card is in it.
func (u *ui) keepOrder() {
	list := u.open()
	if u.held != "" || place(list, u.cur) < 0 {
		return
	}
	u.order = u.order[:0]
	for _, a := range list {
		u.order = append(u.order, a.ID)
	}
}

// hold keeps a decision in its place while its choice is on the way to the
// server. A snapshot may come back sooner than the word that it worked, and in
// that one a put-off decision is already the last.
func (u *ui) hold(id string, i int) {
	if u.cur == "" {
		u.cur = id
	}
	u.keepOrder()
	u.held, u.chosen, u.picked = id, i, u.now()
}

// after is the decision that opens when the open one is gone: the first one
// below it that still waits, else the nearest above it. The place comes from
// the names, so new ones and a refresh change nothing.
func (u *ui) after(id string) string {
	list, order := u.open(), u.order
	at := slices.Index(order, id)
	waits := func(b string) bool { return b != id && place(list, b) >= 0 }
	for i := at + 1; i < len(order); i++ {
		if waits(order[i]) {
			return order[i]
		}
	}
	for i := at - 1; i >= 0; i-- {
		if waits(order[i]) {
			return order[i]
		}
	}
	for _, a := range list { // only ones it has not seen
		if a.ID != id {
			return a.ID
		}
	}
	return ""
}

func (u *ui) find(id string) *model.Ask {
	for _, a := range u.due {
		if a.ID == id {
			return a
		}
	}
	if u.snap != nil {
		for i := range u.snap.Asks {
			if u.snap.Asks[i].ID == id {
				return &u.snap.Asks[i]
			}
		}
	}
	return nil
}

func (u *ui) update(s *model.Snapshot) {
	s.Lang = u.words.Lang // a server may speak another language
	say.Fill(s)
	tidy(s)
	first, was := u.snap == nil, u.snap
	if s.Reading && was != nil && len(s.Accounts) == 0 { // the next answer is on its way
		s.Accounts = was.Accounts
	}
	switch {
	case !u.resumed:
	case s.Run == was.Run: // the server did not start again, so it has to read
		u.resumed, u.reloading = false, false
		u.reload()
	case !s.Reading: // the first full picture
		u.resumed, u.reloading, u.checked = false, false, s.Now
	}
	u.lookForNewer()
	u.keepOrder()
	before, talked := u.cur, 0
	if a := u.find(u.cur); a != nil {
		talked = said(a)
	}
	u.snap, u.offline, u.dated = s, false, nil
	clear(u.settled)
	for id, at := range u.answered { // a snapshot from before the answer says nothing about it
		if a := u.find(id); a == nil || a.Answer != nil || a.Fold == "putOff" || s.Now > at {
			delete(u.answered, id)
		}
	}
	for id, x := range u.undone {
		if a := u.find(id); a != nil && a.Answer != nil && a.Answer.At == x.At && a.Answer.Text == x.Text {
			a.Answer = nil
		} else {
			delete(u.undone, id)
		}
	}
	u.remind()
	if !first {
		u.notice(was, s)
		u.bounced(was, s)
	}
	u.arrived(first)
	lost := u.final
	if place(u.open(), u.cur) < 0 { // answered elsewhere or settled: the one after it opens
		next := u.after(u.cur)
		if u.cur = ""; next != "" {
			u.turnTo(next)
			u.stop(turning)
		}
	}
	if before != "" && u.cur != before {
		if u.view == "closely" { // what was read is gone
			u.view, u.down = "", 0
		}
		if u.cur != "" {
			u.moved = u.now()
		}
	}
	if a := u.find(u.cur); a != nil && u.cur == before && said(a) > talked {
		u.play(revealing, a.ID)
	}
	waits := slices.ContainsFunc(s.Asks, func(a model.Ask) bool { return lastTurn(&a).Wait })
	if _, ok := u.moves[thinking]; waits && !ok {
		u.play(thinking, "")
	} else if !waits {
		u.stop(thinking)
	}
	// A sentence for the old question must not answer the new one.
	if lost != "" && lost != u.held {
		if a := u.find(lost); a == nil || !a.Open() || a.Rev != u.rev {
			if u.final != "" {
				u.endFinal()
			}
			u.problem("stale")
		}
	}
}

// said counts the messages the helper is done with.
func said(a *model.Ask) int {
	n := len(a.Thread)
	if n > 0 && a.Thread[n-1].Wait {
		n--
	}
	for _, t := range a.Thread {
		if t.Team != "" {
			n++
		}
	}
	return n
}

// bounced copies a reply of this window that did not arrive, and says so.
func (u *ui) bounced(was, is *model.Snapshot) {
	for i := range was.Asks {
		x := was.Asks[i].Answer
		id := was.Asks[i].ID
		if x == nil || x.State != "pending" && x.State != "sending" || !slices.ContainsFunc(u.past, func(c choice) bool { return c.id == id }) {
			continue
		}
		at := slices.IndexFunc(is.Asks, func(a model.Ask) bool { return a.ID == id })
		if at < 0 {
			continue
		}
		// The question may have changed before the reply left. Then the answer is gone.
		if a := &is.Asks[at]; a.Answer != nil && a.Answer.State != "failed" || a.Answer == nil && a.Rev == was.Asks[i].Rev {
			continue
		}
		copied := withTalk(x.Text, was.Asks[i].Context)
		if u.done != nil && u.done.about == id {
			u.done = nil
			u.stop(undoing)
		}
		go func() {
			done := clipboard(u.ctx, os.Stdout, copied)
			u.later(func() {
				word := "failed"
				if done == copyDone {
					word = "bounced"
				}
				u.warn(u.words.T(word)+": "+x.Text, 5*toastFor)
			})
		}()
	}
}

// withTalk is a reply for the clipboard with the talk behind it, so the agent
// knows what it is about.
func withTalk(text, context string) string {
	text = cell.Clean(text)
	if context != "" {
		text += " (" + cell.Clean(context) + ")"
	}
	return text
}

// arrived notes what is new. It never takes the place of the open card.
func (u *ui) arrived(first bool) {
	if first {
		u.known = map[string]bool{}
	}
	list := u.open()
	empty := true
	for _, a := range list {
		empty = empty && !u.known[a.ID]
	}
	for _, a := range list {
		if u.known[a.ID] {
			continue
		}
		u.known[a.ID] = true
		if first {
			continue
		}
		if empty {
			u.cur, empty = a.ID, false
			u.play(rising, a.ID)
			continue
		}
		u.fresh[a.ID] = true
		u.play(arriving, a.ID)
	}
	for i := range u.snap.Asks { // a folded one is not new when it is unfolded
		u.known[u.snap.Asks[i].ID] = true
	}
	for id := range u.fresh {
		if place(list, id) < 0 {
			delete(u.fresh, id)
		}
	}
	delete(u.fresh, u.cur)
}

// notice plays what changed between two snapshots: a refill, a new date.
func (u *ui) notice(was, is *model.Snapshot) {
	left := map[string]int{}
	for _, a := range was.Accounts {
		if a.Known {
			left[a.Name] = a.Left
		}
	}
	for _, a := range is.Accounts {
		if n, ok := left[a.Name]; ok && a.Known && a.Left >= n+20 {
			u.refillFrom = float64(n)
			u.play(refilling, a.Name)
		}
	}
	if was.Plan == nil || is.Plan == nil {
		return
	}
	old := map[string]bool{}
	for _, d := range was.Plan.Dates {
		old[d.ID] = true
	}
	for _, d := range is.Plan.Dates {
		if !old[d.ID] {
			u.play(arriving, d.ID)
		}
	}
}

func (u *ui) countNew() (n int) {
	for id := range u.fresh {
		if id != u.cur {
			n++
		}
	}
	return n
}

func (u *ui) toNew() {
	for _, a := range u.open() {
		if u.fresh[a.ID] {
			u.hop(a.ID)
			u.view = ""
			return
		}
	}
}

// turnTo opens another card.
func (u *ui) turnTo(id string) {
	if u.typing != "" {
		u.stopTyping()
	}
	if id != u.cur {
		u.play(turning, id)
		u.final = ""
	}
	u.cur, u.putOff, u.scroll, u.down, u.talkUp = id, false, 0, 0, 0
	delete(u.fresh, id)
}

func (u *ui) move(by int) {
	list := u.open()
	if len(list) == 0 {
		return
	}
	i := max(place(list, u.cur), 0)
	u.turnTo(list[(i+by+len(list))%len(list)].ID)
}

// ---- the picture

func (u *ui) seenIn(a *model.Ask) int {
	if a.Pic == nil || u.putOff {
		return -1
	}
	i := u.over("opt")
	if i < 0 {
		i = u.seen
	}
	if i >= len(a.Options) || i >= len(a.Pic.Choices) {
		return -1
	}
	return i
}

// watchPicture starts the motion when another choice is looked at.
func (u *ui) watchPicture() {
	a := u.current()
	id, seen := "", -1
	if a != nil {
		id, seen = a.ID, u.seenIn(a)
	}
	if id != u.seenAsk {
		u.seenAsk, u.seen, u.seenNow, u.seenBefore = id, -1, -1, -1
		u.stop(picturing)
		if u.view == "pic" && (a == nil || a.Pic == nil) {
			u.view = ""
		}
		return
	}
	if seen != u.seenNow {
		u.seenBefore, u.seenNow = u.seenNow, seen
		u.play(picturing, id)
	}
}

// look shows what choice i changes; past the last one comes how it is now.
func (u *ui) look(i int) {
	a := u.current()
	if a == nil || a.Pic == nil || u.putOff {
		return
	}
	u.hover = ""
	switch n := len(a.Options); {
	case i >= n:
		u.seen = -1
	case i < -1:
		u.seen = n - 1
	default:
		u.seen = i
	}
}

// ---- pages

func (u *ui) show(view string) {
	if view != "" && view != u.view {
		u.mark()
	}
	u.showOnly(view)
}

func (u *ui) showOnly(view string) {
	if u.typing != "" {
		u.stopTyping()
	}
	u.view, u.sel, u.down, u.putOff, u.pane, u.agent, u.final = view, -1, 0, false, false, -1, ""
}

func (u *ui) toggle(view string) {
	if u.view == view {
		u.leavePage()
		return
	}
	u.show(view)
}

// leavePage goes back to what was open before the page.
func (u *ui) leavePage() {
	if u.narrow {
		u.goBack()
	} else {
		u.show("")
	}
}

func (u *ui) toFleet() {
	on := !u.pane
	u.show("")
	if !on || len(u.snap.Agents) == 0 {
		return
	}
	u.pane, u.agent = true, 0
	for i, a := range u.snap.Agents {
		if a.State == model.Run {
			u.agent = i
			break
		}
	}
	if u.narrow {
		u.scroll = max(u.fleetY-1, 0)
	}
}

// step moves the chosen row of a page.
func (u *ui) step(by int) {
	n := len(u.dates())
	if u.view == "work" {
		n = len(u.rows())
	}
	u.sel = max(-1, min(u.sel+by, n-1))
}

// ---- keys

// key handles one key or one move of the pointer. It reports whether the
// screen may look different now.
func (u *ui) key(k tty.Key) bool {
	switch k.Name {
	case "place":
		return u.measure(k.X)
	case "dark", "light":
		return u.follow(k.Name == "light")
	case "focus", "blur":
		u.blurred = k.Name == "blur"
		if u.blurred {
			u.hover = ""
		}
		return true
	}
	defer u.saw()
	if u.now().Sub(u.present) > time.Minute {
		u.present = u.now()
		if u.link != nil {
			go u.link.post(u.ctx, "active", nil, nil)
		}
	}
	switch k.Name {
	case "move", "press", "drag", "release", "wheel-up", "wheel-down":
		return u.snap != nil && u.pointer(k.Name, k.X, k.Y)
	case "ctrl-c":
		u.leave()
		return true
	case "ctrl-l":
		u.screen.Clear()
		return true
	}
	if k == (tty.Key{}) {
		return false
	}
	u.hover = ""     // the keyboard has it now
	if u.ring.open { // a key only closes it, so none can pick an answer under it
		u.ring = ring{lit: -1}
		return true
	}
	if u.snap == nil {
		if k.Name == "esc" {
			u.quit = true
		}
		return true
	}
	if u.typing != "" {
		u.edit(k)
		return true
	}
	// An input method may have put an accent on the letter already.
	r := k.Rune
	if s := []rune(say.Bare(string(r))); r != 0 && len(s) == 1 {
		r = s[0]
	}
	if k.Name != "esc" {
		u.warned = false
	}
	switch {
	case u.help:
		u.help = false
		return true
	case u.view == "dates" && u.datesKey(r, k.Name), u.view == "work" && u.workKey(r, k.Name), u.pane && u.fleetKey(r, k.Name):
		return true
	}
	card := u.view == "" || u.view == "pic"
	text := u.view == "read" || u.view == "closely" || u.view == "tasks" || u.view == "quota"
	switch {
	case u.final != "" && u.finalKey(r, k.Name):
	case k.Name == "esc":
		u.back()
	case r >= '1' && r <= '9':
		if card {
			u.choose(int(r - '1'))
		}
	case k.Name == "tab" && (card || u.view == "closely"):
		u.look(u.seen + 1)
	case k.Name == "back-tab" && (card || u.view == "closely"):
		u.look(u.seen - 1)
	case k.Name == "enter" && card && u.seen >= 0:
		u.choose(u.seen)
	case k.Name == "pgdn" || r == ' ' || k.Name == "ctrl-d":
		u.wheel(10)
	case k.Name == "pgup" || k.Name == "ctrl-u":
		u.wheel(-10)
	case k.Name == "home":
		u.wheel(-1 << 20)
	case k.Name == "end":
		u.wheel(1 << 20)
	case text && (r == 'j' || k.Name == "down"):
		u.wheel(1)
	case text && (r == 'k' || k.Name == "up"):
		u.wheel(-1)
	case (r == 'j' || k.Name == "down" || k.Name == "right") && card:
		u.move(1)
	case (r == 'k' || k.Name == "up" || k.Name == "left") && card:
		u.move(-1)
	case r == 'v':
		u.toggleWhole()
	case r == '0':
		u.toggleLater()
	case r == 'z' || k.Name == "backspace":
		u.undo()
	case r == '/':
		if card {
			u.start()
		}
	case r == 'c':
		if card {
			u.openFinal("", "")
		}
	case r == 'h':
		if a := u.current(); card && a != nil {
			u.askTeam(a)
		}
	case r == '+' || r == '=':
		u.writeDate(nil)
	case r == 'd':
		u.toggle("dates")
	case r == 'l':
		u.toggle("work")
	case r == 'a':
		u.toFleet()
	case r == 'q':
		u.toggle("quota")
	case r == 'n':
		u.toggle("week")
	case r == 't':
		u.nextTheme()
	case r == 'r':
		u.reload()
	case r == '<' || r == ',':
		u.nudge(-1)
	case r == '>' || r == '.':
		u.nudge(1)
	case r == 's':
		u.nextEdge()
	case r == '?':
		u.help = true
	case r == 'o':
		if a := u.current(); a != nil && len(a.Links) > 0 {
			u.browse(a.Links[0].URL)
		}
	case r == 'm':
		u.toNew()
	}
	return true
}

func (u *ui) datesKey(r rune, name string) bool {
	list := u.dates()
	switch {
	case r == 'j' || name == "down":
		u.step(1)
	case r == 'k' || name == "up":
		u.step(-1)
	case name == "enter":
		if u.sel >= 0 {
			u.endDate(list[u.sel].ID)
		}
	case r == '/':
		if u.sel >= 0 && list[u.sel].From != "quota" {
			u.writeDate(&list[u.sel])
		} else {
			u.writeDate(nil)
		}
	default:
		return r >= '0' && r <= '9' || r == 'o'
	}
	return true
}

func (u *ui) workKey(r rune, name string) bool {
	switch {
	case r == 'j' || name == "down":
		u.step(1)
	case r == 'k' || name == "up":
		u.step(-1)
	case name == "enter" || r == 'o':
		if list := u.rows(); u.sel >= 0 && u.sel < len(list) {
			u.openRow(&list[u.sel])
		}
	default:
		return r >= '0' && r <= '9' || r == '/'
	}
	return true
}

func (u *ui) fleetKey(r rune, name string) bool {
	switch {
	case r == 'j' || name == "down":
		u.agent = min(u.agent+1, len(u.snap.Agents)-1)
	case r == 'k' || name == "up":
		u.agent = max(u.agent-1, 0)
	case name == "esc" || name == "left":
		u.pane, u.agent = false, -1
	default:
		return false
	}
	return true
}

// back closes the last thing that was opened. When nothing is, it leaves.
func (u *ui) back() {
	switch {
	case u.view == "pic":
		u.show("")
	case u.seen >= 0 && u.view == "":
		u.seen = -1
	case u.putOff:
		u.putOff = false
	case u.agent >= 0:
		u.agent = -1
	case u.view != "":
		u.leavePage()
	default:
		u.leave()
	}
}

// leave ends the view. A reply that would be lost asks for a second press.
func (u *ui) leave() {
	if n := len(u.unsent()); n > 0 && !u.warned {
		u.warned = true
		u.warn(u.words.T("notSentYet", "n", num(n)), toastFor)
		return
	}
	u.quit = true
}

// toggleWhole opens the picture in full, or the record when there is no picture.
func (u *ui) toggleWhole() {
	a := u.current()
	switch {
	case a == nil:
	case u.view == "pic" || u.view == "read" || u.view == "closely":
		u.leavePage()
	case a.Pic != nil:
		seen := u.seen
		u.show("pic")
		u.seen = seen
	default:
		u.show("read")
	}
}

// ---- answers

func (u *ui) choose(i int) {
	a := u.current()
	if a == nil || u.busy || u.now().Sub(u.picked) < afterPick || u.now().Sub(u.moved) < afterMove {
		return
	}
	switch {
	case u.putOff:
		if i < 3 {
			u.away(a, i)
		}
	case i >= len(a.Options) || u.final != "":
	case u.dueOf(a) != nil:
		u.chooseDue(a, i)
	case a.Options[i].Input: // only an answer once the value is typed
		u.openFinal(a.Options[i].Reply+" ", a.Options[i].Reply)
	default:
		u.decide(a, i, a.Options[i].Reply, a.Options[i].Label)
	}
}

// close lets the card go and opens the one after it. The card is still held
// here, so it has its place in the list.
func (u *ui) close(a *model.Ask, r *receipt) {
	u.done = r
	delete(u.drafts, a.ID)
	delete(u.finals, a.ID)
	if u.cur != a.ID && u.cur != "" { // the person went on to another card, or a refresh did
		u.held = ""
		u.play(undoing, a.ID)
		return
	}
	next := u.after(a.ID)
	was := *a
	u.gone, u.goneOff = &was, u.putOff
	delete(u.fresh, next)
	u.held, u.final, u.cur, u.putOff, u.scroll, u.seen = "", "", next, false, 0, -1
	if u.view == "pic" || u.view == "read" {
		u.view = ""
	}
	u.stop(turning)
	u.play(leaving, a.ID)
	u.play(undoing, a.ID)
	u.moved, u.picked = time.Time{}, u.now()
}

// choice is an answer of this window with the words its card had, for undo.
type choice struct{ id, draft, final string }

// decide gives the reply to the server, which sends it after the undo time.
// Without a deliver command it is copied, but only once the server has it.
func (u *ui) decide(a *model.Ask, i int, text, label string) {
	u.busy = true
	u.hold(a.ID, i)
	id, agent, send := a.ID, a.Agent, u.snap.Can.Deliver
	mine := choice{id: id, draft: u.drafts[id]}
	if i < 0 {
		mine.final = text
	}
	copied := withTalk(text, a.Context)
	body := map[string]any{"id": id, "rev": a.Rev, "text": text}
	go func() {
		var no struct{ Err string }
		status, err := u.link.post(u.ctx, "answer", body, &no)
		ok := err == nil && status == 204
		done := copyFailed
		if ok && !send {
			done = clipboard(u.ctx, os.Stdout, copied)
		}
		u.later(func() {
			u.busy = false
			if !ok {
				u.held = ""
			}
			switch {
			case ok:
			case no.Err != "":
				u.problem(no.Err)
				return
			case status == 409:
				u.warn(u.words.T("tooLate"), toastFor)
				return
			default:
				u.problem("net")
				return
			}
			u.past = append(u.past, mine)
			delete(u.undone, id)
			now := u.find(id)
			if now == nil {
				now = a
			}
			r := &receipt{what: u.words.T("sending"), leaves: send, text: label, about: id, name: u.about(now), back: u.takeBack}
			if !send {
				r.what = u.words.T("copied")
				r.text = cell.Clean(text) + " · " + u.inSmall(u.words.T("pasteTo", "a", agent))
			}
			u.close(now, r)
			u.answered[id] = u.now().Unix()
			if m, ok := u.moves[undoing]; ok && send { // the server waits this long
				m.long = time.Duration(u.snap.Can.Undo) * time.Second
				u.moves[undoing] = m
			}
			r.text = strings.TrimSpace(r.text)
			if !send && done != copyDone {
				u.done = nil
				u.stop(undoing)
				if done == copyAsked {
					u.say(u.words.T("yourReply")+": "+text, 2*toastFor)
				} else {
					u.warn(u.words.T("copyFail")+": "+text, 5*toastFor)
				}
			}
		})
	}()
}

func (u *ui) inSmall(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return s
	}
	return strings.ToLower(string(r[0])) + string(r[1:])
}

func (u *ui) undo() {
	if u.busy {
		return
	}
	if _, ok := u.moves[undoing]; ok && u.done != nil && u.done.back != nil {
		u.done.back()
		return
	}
	u.takeBack()
}

// backTo says that it was taken back, and opens the card again.
func (u *ui) backTo(id string) {
	u.done, u.gone = nil, nil
	u.stop(undoing)
	u.stop(leaving)
	if a := u.find(id); a != nil && a.Open() && a.Fold != "closed" {
		u.turnTo(id)
	}
	u.picked, u.moved = time.Time{}, time.Time{}
	u.say(u.words.T("undone"), 1500*time.Millisecond)
}

func (u *ui) takeBack() {
	if len(u.past) == 0 {
		return
	}
	mine := u.past[len(u.past)-1]
	id := mine.id
	u.send("undo", map[string]any{"id": id}, nil, func(status int) {
		switch status {
		case 204:
			u.past = u.past[:len(u.past)-1]
			delete(u.answered, id)
			if a := u.find(id); a != nil {
				if a.Answer != nil {
					u.undone[id] = *a.Answer
					a.Answer = nil // the next snapshot says the same
				}
				u.all = u.all || a.Fold != ""
			}
			u.backTo(id)
			// The card is as it was, with the words that were on it.
			if mine.draft != "" {
				u.drafts[id] = mine.draft
			}
			if mine.final != "" && u.cur == id {
				u.openFinal(mine.final, "")
				u.finalAt = time.Time{}
			}
		case 409:
			u.past, u.done = u.past[:len(u.past)-1], nil
			u.stop(undoing)
			u.warn(u.words.T("tooLate"), toastFor)
		default:
			u.problem("net")
		}
	})
}

// send posts something small. One at a time; status is 0 without an answer.
func (u *ui) send(path string, body map[string]any, out any, then func(status int)) {
	u.busy = true
	go func() {
		status, err := u.link.post(u.ctx, path, body, out)
		if err != nil {
			status = 0
		}
		u.later(func() {
			u.busy = false
			then(status)
		})
	}()
}

func (u *ui) toggleLater() {
	a := u.current()
	if a == nil || u.dueOf(a) != nil || u.typing != "" {
		return
	}
	on := !u.putOff
	u.show("")
	u.putOff, u.scroll = on, 0
}

// ---- talking

func (u *ui) start() {
	if a := u.current(); a != nil {
		u.write(a)
	}
}

// write opens the box for a message about a decision.
func (u *ui) write(a *model.Ask) {
	if u.typing != "" {
		u.stopTyping()
	}
	u.turnTo(a.ID)
	u.typing, u.target, u.final, u.toast = "talk", a.ID, "", ""
	u.field = newField(u.drafts[a.ID])
}

func (u *ui) stopTyping() {
	text := u.field.String()
	switch u.typing {
	case "talk":
		if text != u.drafts[u.target] {
			delete(u.finals, u.target) // these are the last words now
		}
		u.drafts[u.target] = text
	case "final":
		u.finals[u.target] = text
	}
	u.typing, u.editDate = "", nil
	u.field = newField("")
}

func (u *ui) edit(k tty.Key) {
	a := u.find(u.target)
	if u.typing != "date" && a == nil {
		u.stopTyping()
		return
	}
	text := u.field.String()
	switch {
	case k.Name == "esc" || k.Name == "enter" && u.typing == "final":
		final := u.typing == "final"
		u.stopTyping()
		u.finalAt = u.now()
		if final && text == "" { // nothing to decide with
			u.endFinal()
		}
	case k.Name == "enter" && u.typing == "date":
		if text != "" {
			u.saveDate(text)
		}
	case k.Name == "enter" && u.dueOf(a) != nil:
		if text != "" {
			u.moveDue(a, text)
		}
	case k.Name == "enter":
		if t := lastTurn(a); text == "" && failed(t) {
			text = t.Q
		}
		if text != "" {
			u.tell(a, text)
		}
	case k.Name == "tab" && u.typing == "talk":
		u.openFinal("", "")
	case k.Name == "pgup" || k.Name == "pgdn":
		u.wheel(map[string]int{"pgup": -5, "pgdn": 5}[k.Name])
	case (k.Name == "up" || k.Name == "down") && u.typing != "date":
		u.field.climb(map[string]int{"up": -1, "down": 1}[k.Name], u.boxWidth)
	case k.Paste != "":
		u.field.insert(cell.Clean(k.Paste))
	case k.Rune != 0:
		u.field.insert(string(k.Rune))
	default:
		u.field.key(k.Name)
	}
}

func lastTurn(a *model.Ask) model.Turn {
	if n := len(a.Thread); n > 0 {
		return a.Thread[n-1]
	}
	return model.Turn{}
}

// failed reports a message that has no answer and can be sent again.
func failed(t model.Turn) bool { return t.Err != "" && t.Err != "off" && !t.Passed() }

// tell sends a message about a decision. The box stays open for the next one,
// and the text comes back when the server did not take it.
func (u *ui) tell(a *model.Ask, q string) {
	id := a.ID
	if u.telling != "" || lastTurn(a).Wait {
		u.problem("busy")
		return
	}
	if u.typing == "talk" {
		u.field = newField("")
	}
	delete(u.drafts, id)
	delete(u.finals, id)
	u.telling, u.talkUp = id, 0
	go func() {
		var t model.Turn
		status, err := u.link.post(u.ctx, "ask", map[string]any{"id": id, "text": q}, &t)
		u.later(func() {
			u.telling = ""
			switch {
			case err != nil || status != 200:
				u.problem("net")
			case t.Err == "busy":
				u.problem("busy")
			default:
				return
			}
			switch {
			case u.typing != "talk" || u.target != id:
				u.drafts[id] = q
			case u.field.String() == "":
				u.field = newField(q)
			}
		})
	}()
}

// canForward reports a question that the agents do not have yet.
func (u *ui) canForward(t *model.Turn) bool {
	return u.snap.Can.Forward && t.ID != "" && !t.Wait && t.Team == "" && (t.On == "" || t.On == "failed")
}

// askTeam sends the last question on to the agents.
func (u *ui) askTeam(a *model.Ask) {
	t := lastTurn(a)
	if u.busy || !u.canForward(&t) {
		return
	}
	u.send("forward", map[string]any{"id": a.ID, "key": t.ID}, nil, func(status int) {
		if status != 204 && status != 409 { // 409: it has left already, and the card says so
			u.problem("net")
		}
	})
}

// saw tells the server that the answers on the open card were on the screen
// while the person did something.
func (u *ui) saw() {
	if u.link == nil || u.snap == nil || u.view != "" {
		return
	}
	a := u.current()
	if a == nil || !a.News() {
		return
	}
	for i := range a.Thread { // until the next snapshot says the same
		a.Thread[i].Seen = true
	}
	go u.link.post(u.ctx, "seen", map[string]any{"id": a.ID}, nil)
}

// ---- deciding in own words

// lastWords are the sentences that could end the talk, the newest first: what
// was written for it, what stands in the box, what the helper offers, and what
// was said last.
func (u *ui) lastWords(a *model.Ask) (out []string) {
	t := lastTurn(a)
	if t.Unknown || t.Passed() { // a question for the agents is no decision
		t.Q = ""
	}
	for _, s := range []string{u.finals[a.ID], u.drafts[a.ID], t.Offer, t.Q} {
		if s = cell.Clean(s); s != "" && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

// openFinal shows the sentence that would be taken. Nothing is taken yet: that
// is a second press of c. base is the start of a sentence that needs a value.
func (u *ui) openFinal(text, base string) {
	a := u.current()
	if u.busy || a == nil || u.dueOf(a) != nil {
		return
	}
	u.show("") // keeps what is typed
	if text == "" {
		if list := u.lastWords(a); len(list) > 0 {
			text = list[0]
		}
	}
	u.turnTo(a.ID)
	u.final, u.rev, u.base, u.finalAt, u.toast = a.ID, a.Rev, base, u.now(), ""
	u.finals[a.ID] = text
	if text == "" || base != "" {
		u.editFinal()
	}
}

func (u *ui) editFinal() {
	u.typing, u.target = "final", u.final
	u.field = newField(u.finals[u.final])
}

func (u *ui) endFinal() {
	if u.typing == "final" {
		u.stopTyping()
	}
	// A half typed value goes to the box of the talk, where it is no answer.
	if typed := strings.TrimSpace(u.finals[u.final]); u.base != "" && len(typed) > len(strings.TrimSpace(u.base)) && u.drafts[u.final] == "" {
		u.drafts[u.final] = typed
	}
	if u.finals[u.final] == "" || u.base != "" {
		delete(u.finals, u.final)
	}
	u.final, u.base = "", ""
}

// finalKey handles the keys of the final step. Enter is not one of them: what
// is typed is sent with it, so a habit must not decide.
func (u *ui) finalKey(r rune, name string) bool {
	switch {
	case r == 'c':
		u.take()
	case r == '/':
		u.editFinal()
	case name == "tab":
		u.otherWords()
	case name == "esc":
		u.endFinal()
	default:
		return r >= '1' && r <= '9' || name == "enter" || name == "back-tab"
	}
	return true
}

// otherWords puts the next sentence that could be meant.
func (u *ui) otherWords() {
	a := u.current()
	if a == nil {
		return
	}
	now := u.finals[a.ID]
	delete(u.finals, a.ID)
	list := u.lastWords(a)
	if len(list) == 0 {
		list = []string{now}
	}
	u.finals[a.ID] = list[(slices.Index(list, now)+1)%len(list)]
	u.finalAt = u.now()
}

// take decides with the sentence on the screen.
func (u *ui) take() {
	a := u.find(u.final)
	if a == nil || u.busy || u.now().Sub(u.finalAt) < afterPick || u.now().Sub(u.moved) < afterMove {
		return
	}
	text := strings.TrimSpace(u.finals[a.ID])
	if text == "" || text == strings.TrimSpace(u.base) {
		u.warn(u.words.T("needValue"), toastFor)
		u.editFinal()
		return
	}
	u.decide(a, -1, text, text)
}
