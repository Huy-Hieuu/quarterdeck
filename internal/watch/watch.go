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
	"github.com/Huy-Hieuu/quarterdeck/internal/say"
	"github.com/Huy-Hieuu/quarterdeck/internal/tty"
)

const (
	escWait   = 40 * time.Millisecond  // an Esc without more after this long is the key
	afterPick = 600 * time.Millisecond // a digit this soon after a choice is a key pressed twice
	afterMove = 800 * time.Millisecond // or it was meant for the card that just went away
	toastFor  = 6 * time.Second
)

// Run shows the view until the person quits. colour is off for NO_COLOR.
func Run(ctx context.Context, o Options, colour bool) error {
	term, err := tty.Open(os.Stdin, os.Stdout)
	if err != nil {
		return fmt.Errorf("watch: %w", err)
	}
	var notes tail
	log.SetOutput(&notes) // a line in the middle of the screen would destroy it
	u := &ui{opt: o, words: say.In(o.Config.Lang), screen: &tty.Screen{Out: os.Stdout, Colour: colour},
		do: make(chan func(), 16), asked: map[string]string{}, drafts: map[string]string{}, now: time.Now}
	defer func() {
		r := recover()
		term.Close()
		log.SetOutput(os.Stderr)
		notes.print()
		if r != nil {
			panic(r)
		}
	}()
	err = u.loop(ctx, term)
	term.Close()
	for _, s := range u.left {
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

	snap   *model.Snapshot
	online bool
	cur    string // id of the open card
	all    bool   // folded decisions are shown too
	scroll int
	free   bool // the person scrolled: do not bring the card back into view

	picked time.Time // last choice
	moved  time.Time // last time the card changed without a key
	busy   bool      // a choice is on its way to the server
	past   []string  // answered here, for undo
	asked  map[string]string
	drafts map[string]string

	typing  bool
	confirm bool   // the text is no question: use it as the reply?
	field   field  // what is typed
	target  string // the decision it is for
	rev     string
	prefix  string // start of the reply that needs a value

	toast   string
	until   time.Time
	warned  bool // q was pressed while a reply waits
	quit    bool
	left    []string // replies that were not sent
	present time.Time
}

func (u *ui) loop(ctx context.Context, term *tty.Terminal) error {
	ctx, stop := context.WithCancel(ctx)
	u.ctx = ctx
	fatal, ended := make(chan error, 1), make(chan struct{})
	u.link = &link{Options: u.opt,
		got:  func(s *model.Snapshot) { u.later(func() { u.update(s) }) },
		lost: func() { u.later(func() { u.online = false }) }}
	go func() {
		defer close(ended)
		if err := u.link.run(ctx); err != nil {
			fatal <- err
		}
	}()
	defer func() { // the folder is given back before the process ends
		u.left = u.unsent()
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
	for !u.quit {
		if err := u.draw(); err != nil {
			return nil // the terminal is gone
		}
		next := u.now().Truncate(time.Minute).Add(time.Minute) // ages change
		if u.toast != "" && u.until.Before(next) {
			next = u.until
		}
		wake.Reset(max(next.Sub(u.now()), 10*time.Millisecond))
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
			for _, k := range keys.Feed(b) {
				u.key(k)
			}
			if keys.Open() {
				esc.Reset(escWait)
			}
		case <-esc.C:
			for _, k := range keys.Flush() {
				u.key(k)
			}
		case <-wake.C:
		}
		if u.toast != "" && !u.now().Before(u.until) {
			u.toast = ""
		}
	}
	return nil
}

// later runs f in the loop.
func (u *ui) later(f func()) {
	select {
	case u.do <- f:
	case <-u.ctx.Done():
	}
}

func (u *ui) say(text string, d time.Duration) { u.toast, u.until = cell.Clean(text), u.now().Add(d) }

func (u *ui) problem(code string) { u.say(u.words.Err[code], toastFor) }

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

// shown lists the decisions on screen in their order.
func (u *ui) shown() (out []*model.Ask) {
	if u.snap == nil {
		return nil
	}
	for i := range u.snap.Asks {
		if a := &u.snap.Asks[i]; a.Fold == "" || u.all && a.Fold != "closed" {
			out = append(out, a)
		}
	}
	return out
}

// pending lists the ones that can be answered.
func (u *ui) pending() []*model.Ask {
	return slices.DeleteFunc(u.shown(), func(a *model.Ask) bool { return !a.Open() })
}

func (u *ui) current() *model.Ask {
	list := u.pending()
	if i := place(list, u.cur); i >= 0 {
		return list[i]
	}
	if len(list) > 0 {
		return list[0]
	}
	return nil
}

func place(list []*model.Ask, id string) int {
	return slices.IndexFunc(list, func(a *model.Ask) bool { return a.ID == id })
}

func (u *ui) update(s *model.Snapshot) {
	s.Lang = u.words.Lang // a server may speak another language
	say.Fill(s)
	list := u.pending()
	at, before := place(list, u.cur), u.cur
	u.snap, u.online = s, true
	list = u.pending()
	if i := place(list, u.cur); i < 0 && len(list) > 0 { // answered or settled: the one after it opens
		u.open(list[max(at, 0)%len(list)].ID)
	} else if i < 0 {
		u.cur = ""
	}
	if before != "" && u.cur != before {
		u.moved = u.now()
	}
	if u.typing {
		if a := u.find(u.target); a == nil || !a.Open() || a.Rev != u.rev {
			u.stopTyping()
			u.problem("stale")
		}
	}
}

func (u *ui) find(id string) *model.Ask {
	if u.snap != nil {
		for i := range u.snap.Asks {
			if u.snap.Asks[i].ID == id {
				return &u.snap.Asks[i]
			}
		}
	}
	return nil
}

func (u *ui) open(id string) { u.cur, u.free = id, false }

func (u *ui) key(k tty.Key) {
	if u.now().Sub(u.present) > time.Minute {
		u.present = u.now()
		go u.link.post(u.ctx, "active", nil, nil)
	}
	if k.Name == "ctrl-c" {
		u.quit = true
		return
	}
	if u.typing {
		u.edit(k)
		return
	}
	if k.Rune != 'q' {
		u.warned = false
	}
	page := max(u.screenRows()-6, 1)
	switch {
	case k.Rune == 'q':
		if n := len(u.unsent()); n > 0 && !u.warned {
			u.warned = true
			u.say(u.words.T("notSentYet", "n", fmt.Sprint(n)), toastFor)
			return
		}
		u.quit = true
	case k.Rune == 'j' || k.Name == "down":
		u.move(1)
	case k.Rune == 'k' || k.Name == "up":
		u.move(-1)
	case k.Name == "pgdn" || k.Rune == ' ' || k.Name == "ctrl-d":
		u.scroll, u.free = u.scroll+page, true
	case k.Name == "pgup" || k.Name == "ctrl-u":
		u.scroll, u.free = max(u.scroll-page, 0), true
	case k.Name == "home":
		u.scroll, u.free = 0, true
	case k.Name == "end":
		u.scroll, u.free = 1<<20, true
	case k.Name == "ctrl-l":
		u.screen.Clear()
	case k.Rune == 'm':
		u.all, u.free = !u.all, false
	case k.Rune == 'z':
		u.undo()
	case k.Rune == '/':
		if a := u.current(); a != nil {
			u.write(a, "")
		}
	case k.Rune >= '1' && k.Rune <= '9':
		u.choose(int(k.Rune - '1'))
	}
}

func (u *ui) move(by int) {
	list := u.pending()
	if len(list) == 0 {
		return
	}
	i := max(place(list, u.cur), 0)
	u.open(list[(i+by+len(list))%len(list)].ID)
}

func (u *ui) choose(i int) {
	a := u.current()
	if a == nil || i >= len(a.Options) || u.busy || u.now().Sub(u.picked) < afterPick || u.now().Sub(u.moved) < afterMove {
		return
	}
	if o := a.Options[i]; o.Input { // only an answer once the value is typed
		u.write(a, o.Reply)
	} else {
		u.decide(a, o.Reply)
	}
}

// decide gives the reply to the server, which sends it after the undo time.
// Without a deliver command it is copied, but only once the server has it.
func (u *ui) decide(a *model.Ask, text string) {
	u.busy, u.picked = true, u.now()
	id, agent, send, undo := a.ID, a.Agent, u.snap.Can.Deliver, u.snap.Can.Undo
	body := map[string]string{"id": id, "rev": a.Rev, "text": text}
	list := u.pending()
	next := ""
	if i := place(list, id); len(list) > 1 {
		next = list[(i+1)%len(list)].ID
	}
	go func() {
		var no struct{ Err string }
		status, err := u.link.post(u.ctx, "answer", body, &no)
		ok := err == nil && status == 204
		done := copyFailed
		if ok && !send {
			done = clipboard(u.ctx, os.Stdout, cell.Clean(text))
		}
		u.later(func() {
			u.busy = false
			switch {
			case ok:
			case no.Err != "":
				u.problem(no.Err)
				return
			case status == 409:
				u.say(u.words.T("tooLate"), toastFor)
				return
			default:
				u.problem("net")
				return
			}
			u.past = append(u.past, id)
			delete(u.drafts, id)
			if u.cur == id && next != "" {
				u.open(next)
			}
			u.moved, u.picked = time.Time{}, u.now()
			switch {
			case send:
				u.say(u.words.T("sending")+": "+text, time.Duration(undo)*time.Second)
			case done == copyDone:
				u.say(u.words.T("copied")+": "+text+". "+u.words.T("pasteTo", "a", agent), toastFor)
			case done == copyAsked:
				u.say(u.words.T("yourReply")+": "+text, 2*toastFor)
			default:
				u.say(u.words.T("copyFail")+": "+text, 5*toastFor)
			}
		})
	}()
}

func (u *ui) undo() {
	if len(u.past) == 0 || u.busy {
		return
	}
	id := u.past[len(u.past)-1]
	u.busy = true
	go func() {
		status, err := u.link.post(u.ctx, "undo", map[string]string{"id": id}, nil)
		u.later(func() {
			u.busy = false
			switch {
			case err == nil && status == 204:
				u.past = u.past[:len(u.past)-1]
				if a := u.find(id); a != nil {
					a.Answer = nil // the next snapshot says the same
					u.all = u.all || a.Fold != ""
				}
				u.open(id)
				u.picked = time.Time{}
				u.say(u.words.T("undone"), toastFor)
			case err == nil && status == 409:
				u.past = u.past[:len(u.past)-1]
				u.say(u.words.T("tooLate"), toastFor)
			default:
				u.problem("net")
			}
		})
	}()
}

// write opens the text field for a decision.
func (u *ui) write(a *model.Ask, prefix string) {
	u.typing, u.confirm, u.target, u.rev, u.prefix = true, false, a.ID, a.Rev, prefix
	u.field = newField("")
	if prefix == "" {
		u.field = newField(u.drafts[a.ID])
	}
	u.toast = ""
	u.open(a.ID)
}

func (u *ui) stopTyping() {
	if u.typing && u.prefix == "" {
		u.drafts[u.target] = u.field.String()
	}
	u.typing, u.confirm = false, false
}

func (u *ui) edit(k tty.Key) {
	a := u.find(u.target)
	if a == nil {
		u.stopTyping()
		return
	}
	text := u.field.String()
	if u.confirm {
		switch {
		case k.Name == "enter":
			u.reply(a, text)
		case k.Rune == '?':
			u.ask(a, text)
		case k.Name == "esc":
			u.confirm = false
		}
		return
	}
	switch {
	case k.Name == "esc":
		u.stopTyping()
	case k.Name == "enter" && text == "":
	case k.Name == "enter":
		question := u.words.IsQuestion(text)
		switch {
		case u.prefix != "" && !question:
			u.reply(a, u.prefix+" "+text)
		case !u.snap.Can.Ask:
			u.reply(a, text)
		case question:
			u.ask(a, text)
		default:
			u.confirm = true
		}
	case k.Paste != "":
		u.field.insert(cell.Clean(k.Paste))
	case k.Rune != 0:
		u.field.insert(string(k.Rune))
	default:
		u.field.key(k.Name)
	}
}

func (u *ui) reply(a *model.Ask, text string) {
	if u.busy {
		return
	}
	u.stopTyping()
	u.decide(a, strings.TrimSpace(text))
}

func (u *ui) ask(a *model.Ask, q string) {
	u.field = newField("")
	u.stopTyping()
	id := a.ID
	u.asked[id] = q
	go func() {
		var t model.Turn
		status, err := u.link.post(u.ctx, "ask", map[string]string{"id": id, "text": q}, &t)
		u.later(func() {
			delete(u.asked, id)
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
