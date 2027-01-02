// Package watch is the live view in the terminal. It shows what the web page
// shows, and it is a client of the same server, so both agree on the answers.
package watch

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/first"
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
		u.warn(u.words.T("newFails", "m", pathless(failed).Error()), 3*toastFor)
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
	opt     Options
	words   *say.Words
	screen  *tty.Screen
	link    *link
	ctx     context.Context
	do      chan func()
	now     func() time.Time
	focused int64       // when the focus began that is on, else 0
	missed  *model.Away // what came in this time was not looked at yet
	greeted int64       // the absence that was already named
	since   int64       // the page "back" starts here
	query   string      // of the page "find"
	hits    []model.Hit
	asking  bool            // the answer is on its way
	unfold  bool            // the chosen row shows all its lines
	rung    map[string]bool // what the bell rang for
	bell    bool            // it rings with the next picture

	// How it looks.
	p        *paint.Theme
	auto     bool // the theme follows the terminal
	rich     bool // the terminal shows every colour, and may say which are its own
	own      map[int]uint32
	chat     *paint.Theme // of the place where one talks, made from chatOf
	chatOf   *paint.Theme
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
	booked  *almanac        // and every line of every day, for a minute
	day     time.Time       // the day that is chosen on the page of dates, zero for today
	fresh   map[string]bool // came in while another card was open
	known   map[string]bool // every decision seen so far

	cur    string // the open card
	all    bool   // folded decisions are shown too
	view   string // "" the panels, or a page: quota, week, dates, work, pic, read, and in one column tasks, closely
	help   bool
	agent  int  // the open agent, or -1
	sel    int  // the chosen row of a page, or -1
	down   int  // rows a page is scrolled
	scroll int  // rows the chat is scrolled
	stay   bool // it stays there; else it shows what matters now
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
	order    []string                // the list as the person saw it last
	at       map[string]int          // the place of each in it
	heads    map[string]string       // the group each line stands under
	ghosts   []ghost                 // lines of what waits no more
	listAt   int                     // rows the list is scrolled
	listed   bool                    // it is on the screen
	past     []choice                // answered here, for undo
	settled  map[string]bool         // dates handled here, until the snapshot says the same
	answered map[string]int64        // the same for decisions, and when
	undone   map[string]model.Answer // taken back here: an older snapshot may still have it

	// The talk about a decision, and the step that ends it. Typed text is only
	// ever a message; the sentence of the final step is what decides.
	typing    string              // "", talk, final, date, or ask: a question to the agent
	field     field               // what is typed
	target    string              // the decision it is for, or the section
	typedAt   time.Time           // the last key that changed the text
	lead      bool                // "/" was pressed: the next key is a command
	slip      slip                // a digit that took a choice, while it may still have been text
	rue       *rue                // such a choice on its way back
	armed     rune                // y or n to a proposal, until it is clear that no word follows
	asks      map[string][]*asked // what the agent was asked, for each section
	running   *asked              // the question it works on
	marked    string              // the row it changed, until the next snapshot shows it
	among     int                 // the chosen row beside the accounts, or -1
	going     *moving             // a switch to another account that waits for the person
	mateOpen  string              // the mate whose tasks show every row, "" for the short groups of all
	folds     map[string]bool     // the mates of the team page the person opened or closed
	wipe      []string            // the tasks that are cleared after a yes
	outOf     string              // the box that was left with Esc while words stand in it
	askBeside bool                // the talk with the agent stands beside the page, not in it
	footH     int                 // rows of the foot of a phone
	mated     *board              // the tasks by mate, until the snapshot changes
	telling   bool                // a message is on its way to the server
	outbox    []message           // what the server does not have yet, the oldest first
	drafts    map[string]string   // messages that were not sent
	final     string              // the decision that shows its final sentence
	finals    map[string]string   // that sentence, for each decision
	finalAt   time.Time           // when it was put on the screen
	rev       string              // of the question it answers
	base      string              // start of a sentence that needs a value
	boxWidth  int                 // cells of a row in the box
	editDate  *model.Date

	moves      map[string]motion
	born       time.Time
	breathing  bool // a working agent is on the screen
	breathRows []int
	refillFrom model.Account

	narrow, short bool // a phone; only the chat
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

	panes  state.Panes
	grip   string // the edge that is dragged: list or side
	sizing string // the edge the arrow keys move now, or ""

	// The matters, see matters.go.
	matter     string                      // the one in the middle, or all of them
	fromMatter bool                        // a page was opened from it, and Esc goes back to it
	upRow      string                      // the row of the page of all matters that the open one was opened from
	rowKey     string                      // what the chosen row of the page shows, so that the choice stays on it
	wantRow    string                      // a row that is chosen as soon as it is on the page again
	places     map[first.Thing]first.Place // where things stand in the order of the first page, as read in this minute
	placed     int64
	closedAt   time.Time        // when a row that has passed was closed last
	restOn     bool             // the page shows what the matter keeps, and not its questions
	whyOn      bool             // the open question shows its details
	lit        string           // the open question, by the name of its row
	litAt      int              // and its place among them
	built      *pageOf          // the page in the middle, until something changes
	ticked     []tickOf         // the lines the person ticked off here, the last one last
	touched    time.Time        // the last key or click
	helpAt     int              // how far the list of keys was moved
	sizeWas    state.Panes      // the widths before the keys began to move an edge
	soft       bool             // the line at the foot says that nothing was done
	fromFind   bool             // the matter was opened from what was found, and Esc goes back there
	foundAt    int              // on this row
	sighted    map[string]bool  // the new rows of the open matter that were in sight
	unshown    int              // and how many were not yet
	met        bool             // matters were shown once
	mlist      []*model.Matter  // in the order of the list, until the next snapshot
	mOrder     []string         // that order, as the person saw it last
	mCalm      map[string]bool  // the ones that had no line of their own then
	sawAt      map[string]int64 // what the person had seen of a matter when it was opened
	unfolded   map[string]bool  // what shows all its words
	midW, midH int              // the width of the middle and the rows of its page, as they were drawn
	pageRoom   int              // the rows of a page of matters that were in sight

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
		fresh: map[string]bool{}, settled: map[string]bool{}, answered: map[string]int64{}, undone: map[string]model.Answer{}, agent: -1, sel: -1, among: -1, seen: -1, seenNow: -1, seenBefore: -1, chosen: -1}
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
	u.stale()
	g := u.paint(u.size())
	u.shown = g
	if u.bell {
		u.bell = false
		io.WriteString(u.screen.Out, "\a")
	}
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
	u.toast, u.bad, u.soft, u.until = cell.Clean(text), false, false, u.now().Add(d)
}

// hush says something that is neither done nor wrong: a key has nothing to do here.
func (u *ui) hush(text string) {
	u.say(text, noteFor)
	u.soft = true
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
	for a := range u.snap.Every() {
		if a.Answer != nil && a.Answer.State == "pending" {
			out = append(out, a.Answer.Text)
		}
	}
	return out
}

// open lists what waits: dates whose time has come, the decisions and the rows
// of the work file, as the person saw them last. What is new comes after that.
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
	cards := -1 // how many are no rows of the work file
	for a := range u.snap.Every() {
		if a.Work && cards < 0 {
			cards = len(out)
		}
		if a.ID == u.cur && a.Fold != "closed" || a.Fold == "" || u.all && a.Fold != "closed" && a.Fold != "answered" {
			if u.keptAway(a) {
				continue
			}
			if (a.ID == u.held || a.Open() && u.answered[a.ID] == 0) && !(a.Work && slices.ContainsFunc(out[:cards], func(b *model.Ask) bool { return covers(b, a) })) {
				out = append(out, a)
			}
		}
	}
	line := func(a *model.Ask) int {
		if i, ok := u.at[a.ID]; ok {
			return i
		}
		return len(u.at) + btoi(a.Unread)
	}
	slices.SortStableFunc(out, func(a, b *model.Ask) int { return line(a) - line(b) })
	return out
}

// only are the answers of a list that wait to be read, or all the others.
func only(list []*model.Ask, unread bool) (out []*model.Ask) {
	for _, a := range list {
		if a.Unread == unread {
			out = append(out, a)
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

// hold keeps a decision in its place while its choice is on the way to the
// server. A snapshot may come back sooner than the word that it worked, and in
// that one a put-off decision is already the last.
func (u *ui) hold(id string, i int) {
	if u.cur == "" {
		u.cur = id
	}
	u.arrive()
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
		for a := range u.snap.Every() {
			if a.ID == id {
				return a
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
	listed := u.open()
	before, talked := u.cur, 0
	if a := u.find(u.cur); a != nil {
		talked = said(a)
	}
	for a := range s.Every() {
		u.ways(a)
	}
	again := u.keepSession()
	if u.view == "fleet" {
		again = u.keepCrew()
	}
	u.snap, u.offline, u.dated, u.mated, u.mlist = s, false, nil, nil, nil
	u.stale()
	again()
	u.toMarked()
	clear(u.settled)
	for id, at := range u.answered { // a snapshot from before the answer says nothing about it
		if a := u.find(id); a == nil || a.Answer != nil || a.Fold == "putOff" || a.Fold == "answered" || s.Now > at {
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
		if u.focused == 0 {
			u.notice(was, s)
		}
		u.bounced(was, s)
	}
	u.arrived(first)
	u.went(listed)
	met := !u.met && len(u.matters()) > 0 && u.present.IsZero() // a slow source: the matters come after the first picture
	u.met = u.met || len(u.matters()) > 0
	if first && len(u.order) == 0 || met || u.elapsed(u.present) > awayFor && u.elapsed(u.born) > awayFor {
		u.mOrder = nil // nobody looks: the matters find their places again
		u.arrange()
		if first || met || u.elapsed(u.present) > greetAfter {
			u.greet(first || met)
		}
	}
	if !first {
		u.matterNews(was)
	}
	u.reread()
	lost := u.final
	if place(u.open(), u.cur) < 0 { // answered elsewhere or settled: the one after it opens
		next := u.after(u.cur)
		// A card of a matter leads back to its page, where the next question
		// is open.
		var home *model.Matter
		if was := u.find(u.cur); was != nil && u.view == "" && u.typing == "" {
			home = u.matterOf(was)
		}
		switch gone := u.cur; {
		case home != nil:
			if u.cur = next; next != "" {
				delete(u.fresh, next)
			}
			u.openMatter(home.ID)
			u.sel, u.rowKey = 0, "d:"+gone
		case next == "":
			u.cur = ""
		case u.view == "matter": // the card is not in sight: the page keeps its place and what is written on it
			u.cur, u.putOff, u.scroll = next, false, 0
			delete(u.fresh, next)
		default:
			u.turnTo(next)
			u.stop(turning)
			u.arrive()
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
	waits := waiting(s)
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

// waiting reports a question that a helper still works on.
func waiting(s *model.Snapshot) bool {
	for a := range s.Every() {
		if lastTurn(a).Wait {
			return true
		}
	}
	return false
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
	for old := range was.Every() {
		x, id := old.Answer, old.ID
		if x == nil || x.State != "pending" && x.State != "sending" || !slices.ContainsFunc(u.past, func(c choice) bool { return c.id == id }) {
			continue
		}
		// The question may have changed before the reply left. Then the answer is gone.
		if a := u.find(id); a == nil || a.Answer != nil && a.Answer.State != "failed" || a.Answer == nil && a.Rev == old.Rev {
			continue
		}
		copied := withTalk(x.Text, old.Talk)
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
			u.arrange()
			u.play(rising, a.ID)
			continue
		}
		u.fresh[a.ID] = true
		u.play(arriving, a.ID)
	}
	for a := range u.snap.Every() { // a folded one is not new when it is unfolded
		u.known[a.ID] = true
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
	before := map[string]model.Account{}
	for _, a := range was.Accounts {
		if a.Known {
			before[a.Label()] = a
		}
	}
	for _, a := range is.Accounts {
		if old, ok := before[a.Label()]; ok && a.Known && a.Left >= old.Left+20 {
			u.refillFrom = old
			u.play(refilling, a.Label())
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
			u.view, u.fromMatter = "", false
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
	u.cur, u.putOff, u.scroll, u.down, u.stay = id, false, 0, 0, false
	delete(u.fresh, id)
}

// pageful is how far PgDn goes: nearly all that is in sight, so that one
// press shows what comes next and a few rows stay to hold the place.
func (u *ui) pageful() int {
	switch {
	case u.view == "matter":
		return max(10, u.midH-3)
	case u.view == "" && u.shown != nil:
		return max(10, u.shown.H/2)
	}
	return 10
}

// move goes to the card before or after this one. Beside matters it stops at
// the ends, as their list does; without them it goes round, as it always did.
func (u *ui) move(by int) {
	list := u.open()
	if len(list) == 0 {
		return
	}
	i := max(place(list, u.cur), 0)
	if len(u.matters()) == 0 {
		u.turnTo(list[(i+by+len(list))%len(list)].ID)
		u.arrange()
		return
	}
	to := min(max(i+by, 0), len(list)-1)
	if to == i && list[i].ID == u.cur {
		u.hush(u.words.T(map[bool]string{true: "lastCard", false: "firstCard"}[by > 0]))
		return
	}
	u.turnTo(list[to].ID)
	u.arrange()
}

// ---- the picture

func (u *ui) seenIn(a *model.Ask) int {
	if !pictured(a) || u.putOff {
		return -1
	}
	i := u.over("opt")
	if i < 0 {
		i = u.seen
	}
	if i >= len(a.Options) || !a.Flows() && i >= len(a.Pic.Choices) {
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
	if a == nil || !pictured(a) || u.putOff {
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
	if view != "" && view != u.view && (u.narrow || view != "pic" && view != "read") {
		u.mark()
	}
	if view != "matter" {
		u.fromMatter = u.view == "matter" && view != "" || u.fromMatter && view != ""
	}
	u.showOnly(view)
}

func (u *ui) showOnly(view string) {
	if u.typing != "" {
		u.stopTyping()
	}
	if u.mateOpen != "" { // the tasks are short again the next time
		u.mateOpen, u.mated = "", nil
	}
	if !cardView(view) || !cardView(u.view) {
		u.seen = -1 // the card is off the screen: a choice that was lit is not one Enter from being sent later
	}
	if view != u.view { // the page of dates opens on today
		u.day = time.Time{}
	}
	u.view, u.sel, u.down, u.putOff, u.agent, u.final = view, -1, 0, false, -1, ""
	u.among, u.going, u.wipe = -1, nil, nil
	if view == "find" { // its line says what was looked for, also on the way back from a hit
		u.typing, u.field = "find", newField(u.query)
	}
}

// cardView reports a view that shows the open decision.
func cardView(view string) bool {
	return view == "" || view == "pic" || view == "read" || view == "closely"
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
	switch {
	case u.narrow:
		u.goBack()
	case u.fromMatter && u.view != "matter" && len(u.matters()) > 0: // the matter it was opened from
		u.showOnly("matter")
		u.fromMatter = false
	default:
		u.show("")
	}
}

func (u *ui) toFleet() {
	u.toggle("fleet")
	if u.view != "fleet" || u.withCrew() {
		return
	}
	for i, a := range u.snap.Agents {
		if u.agent < 0 || a.State == model.Run {
			if u.agent = i; a.State == model.Run {
				break
			}
		}
	}
}

// step moves the chosen row of a page.
func (u *ui) step(by int) {
	n := 0
	switch u.view {
	case "dates":
		n = len(u.dayLines())
	case "work":
		n = len(u.rows())
	case "tasks":
		n = len(u.mates().rows)
	case "fleet":
		n = len(u.crewRows())
	case "quota":
		n = len(u.accounts(0))
	case "back", "find":
		n, u.unfold = len(u.foundRows()), false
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
	case "colour":
		return u.learn(k.X, k.Seen)
	case "dark", "light":
		u.askColours()
		return u.follow(k.Name == "light")
	case "focus", "blur":
		u.blurred = k.Name == "blur"
		if u.blurred {
			u.hover = ""
		} else {
			u.askColours() // they may be others now
		}
		u.reread()
		return true
	}
	if u.soft && u.toast != "" { // it answered the key before this one
		u.toast = ""
	}
	defer u.saw()
	u.stale()
	if k.Name != "move" { // a pointer that passes is no sign that somebody reads
		u.touched = u.now()
		if u.elapsed(u.present) > time.Minute {
			u.present = u.now()
			if u.link != nil {
				go u.link.post(u.ctx, "active", nil, nil)
			}
		}
	}
	defer u.reread() // somebody is here: what is open is read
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
	if k.Name != "esc" {
		u.warned = false
	}
	if u.armed != 0 && k.Rune == 0 && k.Paste == "" { // another key: it was neither a yes nor a word
		u.armed = 0
		u.stop(arming)
	}
	if u.sizing != "" && u.sizeKey(k.Name, k.Rune) {
		return true
	}
	switch {
	case u.rue != nil: // a choice is on its way back: what is typed now belongs to it
		if k.Rune != 0 {
			u.rue.text += string(k.Rune)
		}
		return true
	case u.view == "find":
		if u.typing == "" { // something else ended the typing while the page stayed
			u.typing, u.field = "find", newField(u.query)
		}
		u.findKey(k)
		return true
	case u.typing != "":
		u.edit(k)
		return true
	case u.lead:
		u.lead = false
		if k.Rune != 0 {
			u.command(bare(k.Rune))
		}
		return true
	case u.help:
		switch k.Name { // a list that is longer than the screen moves
		case "down", "pgdn":
			u.helpAt += 1 + 7*btoi(k.Name == "pgdn")
		case "up", "pgup":
			u.helpAt = max(0, u.helpAt-1-7*btoi(k.Name == "pgup"))
		default:
			u.help, u.helpAt = false, 0
		}
		return true
	case k.Rune != 0 || k.Paste != "":
		u.typed(k)
		return true
	}
	u.slip = slip{}
	switch {
	case u.view == "matter" && u.matterKeys(k.Name), u.view == "dates" && u.datesKey(k.Name), u.view == "work" && u.workKey(k.Name), u.view == "fleet" && u.fleetKey(k.Name),
		u.view == "back" && u.foundKey(k.Name), u.view == "tasks" && u.tasksKey(k.Name), u.view == "quota" && u.quotaKey(k.Name):
		return true
	}
	card := u.view == "" || u.view == "pic"
	text := u.view == "read" || u.view == "closely" || u.view == "notes" || u.view == "week"
	switch name := k.Name; {
	case u.final != "" && u.finalKey(0, name):
	case name == "esc":
		u.esc()
	case name == "tab" && (card || u.view == "closely") && u.current() != nil:
		u.look(u.seen + 1)
	case name == "back-tab" && (card || u.view == "closely") && u.current() != nil:
		u.look(u.seen - 1)
	case name == "enter" && card && !u.putOff && u.current() != nil && u.current().Unread:
		u.choose(0)
	case name == "enter" && card && u.seen >= 0:
		if u.now().Sub(u.typedAt) > afterPick { // not the Enter that was meant for a message
			u.choose(u.seen)
		}
	case (name == "pgdn" || name == "ctrl-d") && u.atHome():
		u.turn(1)
	case (name == "pgup" || name == "ctrl-u") && u.atHome():
		u.turn(-1)
	case name == "pgdn" || name == "ctrl-d":
		u.wheel(u.pageful())
	case name == "pgup" || name == "ctrl-u":
		u.wheel(-u.pageful())
	case name == "home":
		u.wheel(-1 << 20)
	case name == "end":
		u.wheel(1 << 20)
	case text && name == "down":
		u.wheel(1)
	case text && name == "up":
		u.wheel(-1)
	case (name == "down" || name == "up") && u.view == "" && len(u.matters()) > 0 && u.current() != nil:
		// With matters ← → go from card to card, and ↑ ↓ read the open one: no
		// arrow takes it off the screen.
		u.wheel(map[string]int{"down": 3, "up": -3}[name])
	case (name == "down" || name == "right") && card:
		u.move(1)
	case (name == "up" || name == "left") && card:
		u.move(-1)
	case name == "right" || name == "tab":
		u.nextSection(1)
	case name == "left" || name == "back-tab":
		u.nextSection(-1)
	case name == "backspace":
		if u.now().Sub(u.typedAt) > afterMove { // not the end of a held key that emptied the box
			u.undo()
		}
	}
	return true
}

// bare is a letter without the accent an input method may have put on it.
func bare(r rune) rune {
	if s := []rune(say.Bare(string(r))); len(s) == 1 {
		return s[0]
	}
	return r
}

func (u *ui) workKey(name string) bool {
	switch name {
	case "down":
		u.step(1)
	case "up":
		u.step(-1)
	case "enter":
		if list := u.rows(); u.sel >= 0 && u.sel < len(list) {
			u.openRow(&list[u.sel])
		}
	default:
		return false
	}
	return true
}

func (u *ui) fleetKey(name string) bool {
	if u.withCrew() {
		return u.crewKey(name)
	}
	switch name {
	case "down":
		u.agent = min(u.agent+1, len(u.snap.Agents)-1)
	case "up":
		u.agent = max(u.agent-1, 0)
	default:
		return false
	}
	return true
}

func (u *ui) quotaKey(name string) bool {
	if u.withSessions() {
		return u.accountsKey(name)
	}
	switch name {
	case "down":
		u.step(1)
	case "up":
		u.step(-1)
	default:
		return false
	}
	return true
}

// esc peels one thing off: words that were written, a question on its way,
// then what is open.
func (u *ui) esc() {
	switch key := u.boxKey(); {
	case key != "" && u.drafts[key] != "":
		delete(u.drafts, key)
	case u.running != nil:
		u.stopAsking()
	default:
		u.back()
	}
}

// back closes the last thing that was opened. When nothing is, it names the
// key that leaves: Esc is pressed too often beside the box to end the view.
func (u *ui) back() {
	switch {
	case u.view == "pic":
		u.show("")
	case u.seen >= 0 && u.view == "":
		u.seen = -1
	case u.putOff:
		u.putOff = false
	case u.view == "matter" && u.fromFind: // back to what was found
		at := u.foundAt
		u.fromFind = false
		u.showFind()
		u.sel = at
	case u.view == "matter" && u.matter == homeAll && u.restOn && (u.upRow == homeFirst || u.upRow == homePast):
		u.openMatter(u.upRow)
	case u.view == "matter" && u.restOn:
		u.showRest()
	case u.view == "matter" && u.whyOn:
		u.showWhy()
	case u.view == "matter" && u.matter == homeAll && (u.upRow == homeFirst || u.upRow == homePast): // back to the row it was opened from
		to, row := u.upRow, u.lit
		u.openMatter(to)
		u.sel, u.rowKey = 0, row
	case u.view == "matter" && u.matter == homePast:
		u.showPast()
	case u.view == "matter" && u.sel >= 0 && u.listed && u.upRow == "":
		u.rowTo(-1)
	case u.view == "matter" && u.matter == homeAll:
		u.openFirst("")
	case u.view == "matter" && u.matter != homeFirst: // up to all of them, on the row it was opened from
		row := u.upRow
		u.openMatter(homeAll)
		if row != "" {
			u.restOn, u.sel, u.rowKey = true, 0, matterRowKey(row)
		}
	case u.view == "matter":
		u.hush(u.words.T("quitHow"))
	case u.view == "" && u.seen < 0 && (u.narrow || len(u.trail) == 0) && u.matterOf(u.current()) != nil: // up to the matter of the card
		a, at := u.current(), u.matter
		if one(at) || at == homeRest { // from the questions of all matters it goes back there
			at = u.matterOf(a).ID
		}
		u.openMatter(at)
		u.sel, u.rowKey = 0, askKey(a.ID)
	case u.view == "" && len(u.matters()) > 0 && len(u.trail) == 0:
		u.openFirst("")
	case u.agent >= 0:
		u.agent = -1
	case u.view == "tasks" && u.mateOpen != "":
		u.toMate("")
	case u.going != nil:
		u.moveBack()
	case u.wipe != nil:
		u.wipe, u.down = nil, 0
	case u.among >= 0:
		u.among, u.down = -1, 0
	case u.view != "":
		u.leavePage()
	case !u.narrow && len(u.trail) > 0: // it was opened from a page
		u.goBack()
	default:
		u.hush(u.words.T("quitHow"))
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
	case a.Pic != nil || a.Flows() && !u.narrow: // the picture alone: the lanes of a flow as boxes
		seen := u.seen
		u.show("pic")
		u.seen = seen
	default:
		u.show("read")
	}
}

// ---- answers

func (u *ui) choose(i int) {
	a := u.asked()
	if a == nil || u.busy || u.now().Sub(u.picked) < afterPick || u.now().Sub(u.moved) < afterMove {
		return
	}
	switch {
	case u.putOff:
		if i < 3 {
			u.away(a, i, i)
		}
	case i >= len(a.Options) || u.final != "":
	case u.dueOf(a) != nil:
		u.chooseDue(a, i)
	case a.Options[i].Way != "":
		u.wayOut(a.Options[i].Way)
	case a.Options[i].Input: // only an answer once the value is typed
		u.openFinal(a.Options[i].Reply+" ", a.Options[i].Reply)
	case a.Unread:
		u.away(a, 2, i)
	case a.Work && a.Options[i].Reply == "":
		u.away(a, 0, i)
	default:
		u.decide(a, i, a.Options[i].Reply, a.Options[i].Label, "")
	}
}

// wayOut puts a decision away without a choice: the first mate handles it, or
// writes its card again. It is an answer like the others, so z takes it back.
func (u *ui) wayOut(kind string) {
	a := u.asked()
	if a == nil || a.Unread || u.busy || u.final != "" || u.dueOf(a) != nil || u.now().Sub(u.picked) < afterPick || u.now().Sub(u.moved) < afterMove {
		return
	}
	u.putOff = false
	u.decide(a, -1, u.words.T(kind+"Reply"), u.words.T(kind+"Done"), kind)
}

// close lets the card go and opens the one after it. The card is still held
// here, so it has its place in the list.
func (u *ui) close(a *model.Ask, r *receipt) {
	u.done = r
	long := undoFor
	if r.leaves { // the server waits this long
		long = time.Duration(a.Undoing(u.snap.Can.Undo)) * time.Second
	}
	u.stands(a, r.leaves, long)
	defer func() {
		m := u.moves[undoing]
		m.long = long
		u.moves[undoing] = m
	}()
	delete(u.drafts, a.ID)
	delete(u.finals, a.ID)
	if u.cur != a.ID && u.cur != "" { // the person went on to another card, or a refresh did
		u.held = ""
		u.play(undoing, a.ID)
		return
	}
	if !cardView(u.view) { // the person left the card before the answer was through: they stay where they are
		u.held, u.cur = "", u.after(a.ID)
		if u.asksPage() { // the next question opens where this one was
			u.moved, u.picked, u.whyOn, u.stay = u.now(), u.now(), false, false
			u.stale()
		}
		u.play(undoing, a.ID)
		return
	}
	next := u.after(a.ID)
	// A decision of a matter leads to the page of that matter, where the next
	// question is open and the answer can be taken back: an answer must not
	// carry the person into another matter. The page of all questions is the
	// one place where the next one may be of another.
	home := ""
	if m := u.matterOf(a); m != nil {
		home = m.ID
	}
	if u.matter == homeAll && len(u.matters()) > 0 {
		home = homeAll
	}
	was := *a
	u.gone, u.goneOff = &was, u.putOff
	delete(u.fresh, next)
	u.held, u.final, u.cur, u.putOff, u.scroll, u.stay, u.seen = "", "", next, false, 0, false, -1
	u.moved, u.picked = time.Time{}, u.now()
	if home != "" {
		stops := u.waiting().asks
		if m := u.matterBy(home); m != nil {
			stops = of(stops, m)
		}
		at := slices.IndexFunc(stops, func(s stop) bool { return s.ask != nil && s.ask.ID == a.ID })
		u.openMatter(home)
		u.sel, u.rowKey, u.litAt = 0, "d:"+a.ID, max(at, 0)
	} else {
		u.arrive()
	}
	if u.view == "pic" || u.view == "read" {
		u.view = ""
	}
	u.stop(turning)
	u.play(leaving, a.ID)
	u.play(undoing, a.ID)
}

// choice is an answer of this window with the words its card had, for undo.
type choice struct{ id, draft, final string }

// decide gives the reply to the server, which sends it after the undo time.
// Without a deliver command it is copied, but only once the server has it.
func (u *ui) decide(a *model.Ask, i int, text, label, kind string) {
	u.busy = true
	u.hold(a.ID, i)
	id, agent, send := a.ID, a.Agent, u.snap.Can.Deliver
	mine := choice{id: id, draft: u.drafts[id]}
	if i < 0 && kind == "" {
		mine.final = text
	}
	copied := withTalk(text, a.Talk)
	body := map[string]any{"id": id, "rev": a.Rev, "text": text, "kind": kind}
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
			defer u.settleRue(id)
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
			} else {
				r.given = label
			}
			u.close(now, r)
			u.answered[id] = u.now().Unix()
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
	// What was done last goes first: the line at the foot names it. An answer
	// that is still on its way out, or a line that was ticked off on this
	// page a moment ago.
	var tick *tickOf
	if u.view == "matter" {
		tick = u.lastTick()
	}
	switch {
	case tick != nil && (!u.canBack() || tick.at.After(u.moves[undoing].at)):
		u.untick()
	case u.canBack():
		u.done.back()
	default:
		u.takeBack()
	}
}

// canBack reports that the last thing done still shows its way back.
func (u *ui) canBack() bool {
	_, ok := u.moves[undoing]
	return ok && u.done != nil && u.done.back != nil
}

// backTo says that it was taken back, and opens the card again.
func (u *ui) backTo(id string) {
	u.done, u.gone = nil, nil
	u.stop(undoing)
	u.stop(leaving)
	if a := u.find(id); a != nil && a.Open() && a.Fold != "closed" {
		switch m := u.matterOf(a); {
		case u.view != "matter" || u.matter == homeRest:
		case u.onFirst() || u.matter == homePast || u.matter == homeAll && u.restOn:
			u.openMatter(homeAll)
		case one(u.matter) && m != nil && (m.ID != u.matter || u.restOn):
			u.openMatter(m.ID)
		}
		u.turnTo(id)
		if u.view == "matter" { // its row is back on the page
			u.wantRow = askKey(id)
			u.stale()
		}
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
		defer u.giveRue()
		switch status {
		case 204:
			u.past = u.past[:len(u.past)-1]
			delete(u.answered, id)
			if a := u.find(id); a != nil {
				if a.Answer != nil {
					u.undone[id] = *a.Answer
					a.Answer = nil // the next snapshot says the same
				}
				if a.Fold == "answered" {
					a.Fold = ""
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
	u.putOff, u.scroll, u.stay = on, 0, false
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
	scroll, kept := u.scroll, u.stay && a.ID == u.cur
	u.turnTo(a.ID)
	u.typing, u.target, u.final, u.toast = "talk", a.ID, "", ""
	if u.stay = kept; kept { // what the person scrolled to stays under the eyes while the words are written
		u.scroll = scroll
	}
	u.field = newField(u.drafts[a.ID])
}

func (u *ui) stopTyping() {
	text := u.field.String()
	switch u.typing {
	case "ask":
		if u.drafts["§"+u.target] = text; text == "" {
			delete(u.drafts, "§"+u.target)
		}
	case "talk":
		if text != u.drafts[u.target] {
			delete(u.finals, u.target) // these are the last words now
		}
		u.drafts[u.target] = text
	case "final":
		u.finals[u.target] = text
	case "pin":
		if u.drafts[pinDraft+u.target] = text; text == "" {
			delete(u.drafts, pinDraft+u.target)
		}
	}
	u.typing, u.editDate = "", nil
	u.field = newField("")
}

func (u *ui) edit(k tty.Key) {
	a := u.find(u.target)
	if u.typing == "pin" {
		switch {
		case k.Name == "enter":
			u.savePin(u.field.String())
		case k.Name == "esc": // the words wait, as in the other boxes
			u.stopTyping()
		case k.Paste != "":
			u.field.insert(cell.Clean(k.Paste))
		case k.Rune != 0:
			u.field.insert(string(k.Rune))
		default:
			u.field.key(k.Name)
		}
		return
	}
	if u.typing != "date" && u.typing != "ask" && a == nil {
		u.stopTyping()
		return
	}
	u.typedAt = u.now()
	defer func() { // an empty box is no mode: the keys are keys again
		if (u.typing == "talk" || u.typing == "ask") && len(u.field.text) == 0 {
			u.stopTyping()
		}
	}()
	text := u.field.String()
	switch {
	case k.Name == "enter" && u.typing == "ask":
		if text != "" && u.askAgent(text) { // a question that could not go stays in the box
			u.field = newField("")
		}
	case k.Name == "esc" || k.Name == "enter" && u.typing == "final":
		final := u.typing == "final"
		if k.Name == "esc" {
			u.outOf = u.boxKey() // left on purpose: the keys are keys again
		}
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
		if t := lastTurn(a); text == "" && u.canForward(&t) {
			u.sendAgain(a, t.ID)
		} else if text == "" && failed(t) {
			text = t.Q
		}
		if text != "" {
			u.tell(a, text)
		}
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

// message is what the person wrote about a decision.
type message struct{ ask, text string }

// tell sends a message about a decision. The box stays open for the next one,
// and the text comes back when the server did not take it.
func (u *ui) tell(a *model.Ask, q string) {
	if lastTurn(a).Wait || u.telling && !u.snap.Can.Forward {
		u.problem("busy")
		return
	}
	if u.typing == "talk" {
		u.field = newField("")
	}
	delete(u.drafts, a.ID)
	delete(u.finals, a.ID)
	u.stay = false
	u.outbox = append(u.outbox, message{a.ID, q})
	u.post()
}

// post sends the oldest message that waits. They go one by one, so they arrive
// in the order they were written.
func (u *ui) post() {
	if u.telling || len(u.outbox) == 0 {
		return
	}
	u.telling = true
	m := u.outbox[0]
	go func() {
		var t model.Turn
		status, err := u.link.post(u.ctx, "ask", map[string]any{"id": m.ask, "text": m.text}, &t)
		u.later(func() {
			u.telling = false
			switch {
			case err != nil || status != 200:
				u.problem("net")
			case t.Err == "busy":
				u.problem("busy")
			default:
				u.outbox = u.outbox[1:]
				u.post()
				return
			}
			back := u.outbox
			u.outbox = nil
			for _, m := range slices.Backward(back) { // before what stands there now
				if u.typing == "talk" && u.target == m.ask {
					u.field = newField(strings.TrimSpace(m.text + " " + u.field.String()))
				} else {
					u.drafts[m.ask] = strings.TrimSpace(m.text + " " + u.drafts[m.ask])
				}
			}
		})
	}()
}

// canForward reports a message that did not reach the agent.
func (u *ui) canForward(t *model.Turn) bool {
	return u.snap.Can.Forward && t.ID != "" && t.Team == "" && t.On == "failed"
}

// sendAgain gives a message to the agent once more.
func (u *ui) sendAgain(a *model.Ask, turn string) {
	if u.busy {
		return
	}
	u.send("forward", map[string]any{"id": a.ID, "key": turn}, nil, func(status int) {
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

// openFinal shows the sentence that would be taken. Nothing is taken yet: that
// is a second press of c. base is the start of a sentence that needs a value.
func (u *ui) openFinal(text, base string) {
	a := u.current()
	if u.busy || a == nil || u.dueOf(a) != nil {
		return
	}
	u.show("") // keeps what is typed
	if text == "" {
		text = u.finals[a.ID]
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
	case name == "esc":
		u.endFinal()
	default:
		return r >= '1' && r <= '9' || name == "enter" || name == "tab" || name == "back-tab"
	}
	return true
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
	u.decide(a, -1, text, text, "")
}
