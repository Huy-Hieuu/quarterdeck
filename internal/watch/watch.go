// Package watch is the live view in the terminal. It shows what the web page
// shows, and it is a client of the same server, so both agree on the answers.
package watch

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/paint"
	"github.com/Huy-Hieuu/quarterdeck/internal/say"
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
	term, err := tty.Open(os.Stdin, os.Stdout)
	if err != nil {
		return fmt.Errorf("watch: %w", err)
	}
	var notes tail
	log.SetOutput(&notes) // a line in the middle of the screen would destroy it
	u := newUI(o)
	defer func() {
		r := recover()
		term.Close()
		log.SetOutput(os.Stderr)
		notes.print()
		if r != nil {
			panic(r)
		}
	}()
	u.probe()
	err = u.loop(ctx, term)
	term.Close()
	for _, s := range u.lost {
		fmt.Println(cell.Line{cell.T(cell.Plain, u.words.T("failed")+":", s)})
	}
	return err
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
	view   string // "" the panels, or a page: quota, week, dates, work, pic, read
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
	picked   time.Time // last choice
	moved    time.Time // last time the card changed without a key
	past     []string  // answered here, for undo
	asked    map[string]string
	drafts   map[string]string
	settled  map[string]bool // dates handled here, until the snapshot says the same
	answered map[string]bool // the same for decisions

	typing   string // "", reply or date
	field    field  // what is typed
	mode     int    // what Enter does: 0 as the words say, 1 ask, 2 reply
	target   string // the decision it is for
	rev      string
	prefix   string // start of the reply that needs a value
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

	toast   string
	bad     bool // it says that something went wrong
	until   time.Time
	warned  bool // quitting was asked for while a reply waits
	quit    bool
	lost    []string // replies that were not sent
	present time.Time
}

func newUI(o Options) *ui {
	u := &ui{opt: o, words: say.In(o.Config.Lang), screen: &tty.Screen{Out: os.Stdout}, now: time.Now, less: o.Less, sign: fine(),
		do: make(chan func(), 16), asked: map[string]string{}, drafts: map[string]string{}, moves: map[string]motion{},
		fresh: map[string]bool{}, settled: map[string]bool{}, answered: map[string]bool{}, agent: -1, sel: -1, seen: -1, seenNow: -1, seenBefore: -1, chosen: -1}
	u.born = u.now()
	u.p, u.auto = pickTheme(o)
	return u
}

func (u *ui) loop(ctx context.Context, term *tty.Terminal) error {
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
	input := make(chan []byte)
	go func() {
		defer close(input)
		for {
			b := make([]byte, 4<<10)
			n, err := os.Stdin.Read(b)
			if n == 0 || err != nil {
				return
			}
			select {
			case input <- b[:n]:
			case <-ctx.Done():
				return
			}
		}
	}()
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
			if a.ID == u.held || a.Open() && !u.answered[a.ID] {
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
	list := u.open()
	at, before, talked := place(list, u.cur), u.cur, 0
	if a := u.find(u.cur); a != nil {
		talked = len(a.Thread)
	}
	u.snap, u.offline, u.dated = s, false, nil
	clear(u.settled)
	for id := range u.answered {
		if a := u.find(id); a == nil || a.Answer != nil || a.Fold == "putOff" {
			delete(u.answered, id)
		}
	}
	u.remind()
	if !first {
		u.notice(was, s)
	}
	u.arrived(first)
	list = u.open()
	if place(list, u.cur) < 0 {
		u.cur = ""
		if len(list) > 0 { // answered elsewhere or settled: the one after it opens
			u.turnTo(list[max(at, 0)%len(list)].ID)
			u.stop(turning)
		}
	}
	if before != "" && u.cur != before && u.cur != "" {
		u.moved = u.now()
	}
	if a := u.find(u.cur); a != nil && u.cur == before && len(a.Thread) > talked {
		u.play(revealing, a.ID)
	}
	if u.typing == "reply" {
		if a := u.find(u.target); a == nil || !a.Open() || a.Rev != u.rev {
			u.stopTyping()
			u.problem("stale")
		}
	}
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
			u.view = ""
			u.turnTo(a.ID)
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
	}
	u.cur, u.putOff, u.scroll, u.down = id, false, 0, 0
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
	if u.typing != "" {
		u.stopTyping()
	}
	u.view, u.sel, u.down, u.putOff, u.pane, u.agent = view, -1, 0, false, false, -1
}

func (u *ui) toggle(view string) {
	if u.view == view {
		view = ""
	}
	u.show(view)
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
	u.hover = "" // the keyboard has it now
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
	switch {
	case k.Name == "esc":
		u.back()
	case r >= '1' && r <= '9':
		if card {
			u.choose(int(r - '1'))
		}
	case k.Name == "tab" && card:
		u.look(u.seen + 1)
	case k.Name == "back-tab" && card:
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
	case u.view == "read" && (r == 'j' || k.Name == "down"):
		u.wheel(1)
	case u.view == "read" && (r == 'k' || k.Name == "up"):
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
		u.show("")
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
	case u.view == "pic" || u.view == "read":
		u.show("")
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
	case i >= len(a.Options):
	case u.dueOf(a) != nil:
		u.chooseDue(a, i)
	case a.Options[i].Input: // only an answer once the value is typed
		u.write(a, a.Options[i].Reply)
	default:
		u.decide(a, i, a.Options[i].Reply, a.Options[i].Label)
	}
}

// close lets the card go and opens the next one: a new one first, else the one
// that stood after it.
func (u *ui) close(a *model.Ask, r *receipt) {
	list := u.open()
	at := max(place(list, a.ID), 0)
	next := ""
	rest := make([]*model.Ask, 0, len(list))
	for _, b := range list {
		if b.ID != a.ID {
			rest = append(rest, b)
			if next == "" && u.fresh[b.ID] {
				next = b.ID
			}
		}
	}
	if next == "" && len(rest) > 0 {
		next = rest[min(at, len(rest)-1)].ID
	}
	was := *a
	u.gone, u.goneOff = &was, u.putOff
	delete(u.drafts, a.ID)
	delete(u.fresh, next)
	u.held, u.cur, u.putOff, u.scroll, u.seen, u.done = "", next, false, 0, -1, r
	if u.view == "pic" || u.view == "read" {
		u.view = ""
	}
	u.stop(turning)
	u.play(leaving, a.ID)
	u.play(undoing, a.ID)
	u.moved, u.picked = time.Time{}, u.now()
}

// decide gives the reply to the server, which sends it after the undo time.
// Without a deliver command it is copied, but only once the server has it.
func (u *ui) decide(a *model.Ask, i int, text, label string) {
	u.busy, u.picked, u.held, u.chosen = true, u.now(), a.ID, i
	id, agent, send := a.ID, a.Agent, u.snap.Can.Deliver
	body := map[string]any{"id": id, "rev": a.Rev, "text": text}
	go func() {
		var no struct{ Err string }
		status, err := u.link.post(u.ctx, "answer", body, &no)
		ok := err == nil && status == 204
		done := copyFailed
		if ok && !send {
			done = clipboard(u.ctx, os.Stdout, cell.Clean(text))
		}
		u.later(func() {
			u.busy, u.held = false, ""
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
			u.past = append(u.past, id)
			now := u.find(id)
			if now == nil {
				now = a
			}
			r := &receipt{what: u.words.T("chosen"), text: label, about: id, name: now.Name, back: u.takeBack}
			if !send {
				r.what = u.words.T("copied")
				r.text = cell.Clean(text) + " · " + u.inSmall(u.words.T("pasteTo", "a", agent))
			}
			u.close(now, r)
			u.answered[id] = true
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

// undone says so and puts the card back.
func (u *ui) undone(id string) {
	u.done, u.gone = nil, nil
	u.stop(undoing)
	u.stop(leaving)
	if id != "" {
		u.turnTo(id)
	}
	u.picked, u.moved = time.Time{}, time.Time{}
	u.say(u.words.T("undone"), 1500*time.Millisecond)
}

func (u *ui) takeBack() {
	if len(u.past) == 0 {
		return
	}
	id := u.past[len(u.past)-1]
	u.send("undo", map[string]any{"id": id}, nil, func(status int) {
		switch status {
		case 204:
			u.past = u.past[:len(u.past)-1]
			delete(u.answered, id)
			if a := u.find(id); a != nil {
				a.Answer = nil // the next snapshot says the same
				u.all = u.all || a.Fold != ""
			}
			u.undone(id)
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

// ---- typing

func (u *ui) start() {
	if a := u.current(); a != nil {
		u.write(a, "")
	}
}

// write opens the text field for a decision.
func (u *ui) write(a *model.Ask, prefix string) {
	if u.typing != "" {
		u.stopTyping()
	}
	u.turnTo(a.ID)
	u.typing, u.mode, u.target, u.rev, u.prefix = "reply", 0, a.ID, a.Rev, prefix
	u.field = newField("")
	if prefix == "" {
		u.field = newField(u.drafts[a.ID])
	}
	u.toast = ""
}

func (u *ui) stopTyping() {
	if u.typing == "reply" && u.prefix == "" {
		u.drafts[u.target] = u.field.String()
	}
	u.typing, u.prefix, u.editDate = "", "", nil
	u.field = newField("")
}

// isQuestion says what Enter does with the text: ask it, or give it as the
// reply. The field shows it all the time, and Tab changes it.
func (u *ui) isQuestion() bool {
	text := u.field.String()
	switch {
	case !u.snap.Can.Ask:
		return false
	case u.mode > 0:
		return u.mode == 1
	case u.prefix != "":
		return strings.HasSuffix(text, "?")
	}
	return u.words.IsQuestion(text)
}

func (u *ui) edit(k tty.Key) {
	a := u.find(u.target)
	if u.typing == "reply" && a == nil {
		u.stopTyping()
		return
	}
	text := u.field.String()
	switch {
	case k.Name == "esc":
		u.stopTyping()
	case k.Name == "enter" && text == "":
	case k.Name == "enter" && u.typing == "date":
		u.saveDate(text)
	case k.Name == "enter" && u.dueOf(a) != nil:
		u.moveDue(a, text)
	case k.Name == "enter" && u.isQuestion():
		u.ask(a, text)
	case k.Name == "enter":
		if u.busy {
			return
		}
		reply := strings.TrimSpace(u.prefix + " " + text)
		u.stopTyping()
		u.decide(a, -1, reply, reply)
	case (k.Name == "tab" || k.Name == "back-tab") && u.typing == "reply":
		if u.snap.Can.Ask && u.dueOf(a) == nil {
			u.mode = map[bool]int{true: 2, false: 1}[u.isQuestion()]
		}
	case k.Paste != "":
		u.field.insert(cell.Clean(k.Paste))
	case k.Rune != 0:
		u.field.insert(string(k.Rune))
	default:
		u.field.key(k.Name)
	}
}

func (u *ui) ask(a *model.Ask, q string) {
	u.field = newField("")
	u.stopTyping()
	id := a.ID
	if _, ok := u.asked[id]; ok {
		return
	}
	delete(u.drafts, id)
	u.asked[id] = q
	u.play(thinking, id)
	go func() {
		var t model.Turn
		status, err := u.link.post(u.ctx, "ask", map[string]any{"id": id, "text": q}, &t)
		u.later(func() {
			delete(u.asked, id)
			if len(u.asked) == 0 {
				u.stop(thinking)
			}
			switch {
			case err != nil || status != 200:
				u.drafts[id] = q
				u.problem("net")
			case t.Err == "off" || t.Err == "busy": // the server did not keep it
				u.drafts[id] = q
				u.problem(t.Err)
			}
		})
	}()
}
