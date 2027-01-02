// Package server shows the snapshot on 127.0.0.1 and takes answers.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"slices"
	"sync"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/config"
	"github.com/Huy-Hieuu/quarterdeck/internal/deck"
	"github.com/Huy-Hieuu/quarterdeck/internal/first"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/plan"
	"github.com/Huy-Hieuu/quarterdeck/internal/say"
	"github.com/Huy-Hieuu/quarterdeck/internal/source"
	"github.com/Huy-Hieuu/quarterdeck/internal/state"
)

// Feed gives snapshots of a fleet, real or invented.
type Feed interface {
	Start(ctx context.Context, changed func())
	Snapshot(now time.Time) *model.Snapshot
}

// Asker answers a message about a decision. It fills the A and Src of
// the turn. a.Thread holds what was said before.
type Asker interface {
	Ask(ctx context.Context, a model.Ask, q, lang string) (model.Turn, error)
}

// Deliverer sends a chosen reply to an agent.
type Deliverer interface {
	Deliver(ctx context.Context, a model.Ask, x model.Answer) error
}

// Forwarder gives a message to the agent that owns the decision. talk is what
// was said up to it.
type Forwarder interface {
	Forward(ctx context.Context, a model.Ask, t model.Turn, talk string) error
}

// Switcher is a feed that can move sessions to another account.
type Switcher interface {
	CanSwitch() bool
	Switch(ctx context.Context, s source.Switch) error
	ReadSessions(ctx context.Context)
	CanPreset() bool
	SetPreset(ctx context.Context, x model.Session, preset string) error
}

const (
	keepAnswered = 12 * 3600  // an answered row stays in place this long
	forget       = 30 * 86400 // and an answer without its question this long
	maxStreams   = 16         // open pages at one time
	maxTurns     = 60         // kept for each decision
	maxWaiting   = 4          // messages that wait for the helper at one time
)

var (
	errStaleDecision = errors.New("decision changed")
	errAlreadySent   = errors.New("reply already sent")
	errClosed        = errors.New("this server is ending")
)

// pendingReply is a choice that waits for its undo time.
type pendingReply struct{ timer *time.Timer }

// Hub owns the current snapshot, the state file and the listeners.
type Hub struct {
	cfg   *config.Config
	feed  Feed
	ask   Asker
	send  Deliverer
	fwd   Forwarder
	file  state.File
	token string
	run   string
	key   string // of the config
	dates plan.Book
	now   func() time.Time

	mu      sync.Mutex
	state   *state.State
	snap    *model.Snapshot
	body    []byte
	clients map[chan []byte]struct{}
	pending map[string]*pendingReply
	kick    chan struct{}
	asking  sync.Mutex
	reading sync.Mutex
	ctx     context.Context

	closing bool           // takes no more replies
	closed  bool           // writes nothing any more: the folder may have a new owner
	line    []outgoing     // messages that wait for the forward command
	passing bool           // it runs
	sending int            // replies and messages that a command is sending now
	sent    sync.WaitGroup // the same, to wait for
}

// NewHub loads the state and prepares the first snapshot.
func NewHub(cfg *config.Config, f Fleet, token string) (*Hub, error) {
	st, err := f.File.Load()
	if err != nil {
		return nil, err
	}
	// A reply that waited for its undo time when the server stopped was not
	// sent. Say so instead of sending it late.
	for id, a := range st.Answers {
		if a.State == "pending" {
			a.State = "failed"
			st.Answers[id] = a
		}
	}
	// Nobody works on a message of the last run any more.
	for _, list := range st.Threads {
		for i := range list {
			if list[i].Wait {
				list[i].Wait, list[i].Err = false, "failed"
			}
			if list[i].On == "sending" { // nobody knows whether it arrived
				list[i].On = "failed"
			}
		}
	}
	h := &Hub{cfg: cfg, feed: f.Feed, ask: f.Ask, send: f.Send, fwd: f.Forward, file: f.File, token: token, run: NewToken()[:8], key: cfg.Key(), now: time.Now,
		state: st, clients: map[chan []byte]struct{}{}, pending: map[string]*pendingReply{}, kick: make(chan struct{}, 1), ctx: context.Background(), dates: plan.Book{Path: f.File.Dates()}}
	if f, ok := f.Feed.(interface{ SetRewrites(map[string]string) }); ok {
		f.SetRewrites(st.Rewrites)
	}
	return h, nil
}

// Start reads the fleet and publishes until ctx ends.
func (h *Hub) Start(ctx context.Context) {
	h.ctx = ctx
	h.feed.Start(ctx, h.Changed)
	h.Publish()
	go h.waitForTeam(ctx)
	go func() {
		for {
			now := h.now()
			tick := time.NewTimer(now.Truncate(time.Minute).Add(time.Minute).Sub(now) + 50*time.Millisecond)
			select {
			case <-ctx.Done():
				tick.Stop()
				return
			case <-h.kick:
				time.Sleep(300 * time.Millisecond) // files often change in pairs
			case <-tick.C:
			}
			tick.Stop()
			select {
			case <-h.kick:
			default:
			}
			h.Publish()
		}
	}()
}

// reload reads every source now and returns when all have answered. What comes
// early is shown early.
func (h *Hub) reload() {
	h.reading.Lock() // one at a time
	defer h.reading.Unlock()
	if f, ok := h.feed.(interface {
		Refresh(context.Context, func([]string))
	}); ok {
		f.Refresh(h.ctx, func([]string) { h.Changed() })
	}
}

// Changed asks for a new snapshot soon.
func (h *Hub) Changed() {
	select {
	case h.kick <- struct{}{}:
	default:
	}
}

// Publish builds a snapshot, writes it and sends it to every open page.
func (h *Hub) Publish() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	defer func() {
		if r := recover(); r != nil { // keep the last picture
			log.Print("snapshot: ", r)
		}
	}()
	h.collect()
	s := h.feed.Snapshot(h.now())
	h.overlay(s)
	h.quota(s, true)
	b, err := json.Marshal(s)
	if err != nil {
		log.Print("snapshot: ", err)
		return
	}
	h.snap, h.body = s, b
	if err := h.file.WriteSnapshot(b); err != nil {
		log.Print("snapshot: ", err)
	}
	for c := range h.clients {
		select {
		case <-c: // drop what the page has not read yet
		default:
		}
		c <- b
	}
}

// overlay adds what the person did to what the agents said.
func (h *Hub) overlay(s *model.Snapshot) {
	s.Run, s.Config = h.run, h.key
	s.Can = model.Can{Ask: h.ask != nil, Deliver: h.send != nil, Forward: h.fwd != nil}
	if f, ok := h.feed.(Switcher); ok {
		s.Can.Switch, s.Can.Preset = f.CanSwitch(), f.CanPreset()
	}
	if f, ok := h.feed.(Clearer); ok {
		s.Can.Clear = f.CanClear()
	}
	if f, ok := h.feed.(Signer); ok {
		s.Can.Login = f.CanLogin()
	}
	if h.send != nil {
		s.Can.Undo = h.cfg.Deliver.Undo
	}
	open := map[string]bool{}
	for a := range s.Every() {
		h.rename(a.ID)
		open[a.ID] = true
		h.talk(a, s.Agents)
		x, ok := h.state.Answers[a.ID]
		if !ok || a.Fold == deck.Note { // its card is gone, and may come back as it was
			continue
		}
		if !holds(x, a) { // the record is a new question now
			h.stop(a.ID)
			delete(h.state.Answers, a.ID)
			continue
		}
		x.Rev, x.Ask = a.Rev, ""
		a.Answer = &x
		if s.Now-x.At > keepAnswered || x.Kind != "" && x.State != "failed" {
			a.Fold = "answered"
		}
	}
	if len(open) > 0 {
		for id, x := range h.state.Answers {
			if !open[id] && s.Now-x.At > forget {
				delete(h.state.Answers, id)
			}
		}
		for id, t := range h.state.Threads {
			if !open[id] && (len(t) == 0 || s.Now-t[len(t)-1].At > 7*86400) {
				delete(h.state.Threads, id)
			}
		}
	}
	for a := range s.Every() {
		if a.Fold != "closed" && a.Fold != deck.Note && a.Fold != "answered" && (h.off(a, a.Rev, s.Now) || a.Was != "" && h.off(a, a.Was, s.Now)) {
			a.Fold = "putOff"
			if a.Unread { // it was read, and does not come back by itself
				a.Fold = "answered"
			}
		}
	}
	deck.Rank(s.Asks, s.Now)
	s.Asks = deck.Fold(s.Asks, s.Now, s.Cards)
	h.plan(s)
	h.matters(s)
	for k := range h.state.Marks {
		if h.away(k, s.Now) {
			s.Marks = append(s.Marks, k)
		} else {
			delete(h.state.Marks, k)
		}
	}
	slices.Sort(s.Marks)
	if s.Away == nil {
		s.Away = h.state.Away
	}
	say.Fill(s)
	s.First = first.Page(s, h.cfg.Matters.File, say.In(h.cfg.Lang))
}

// talk puts what was said about a decision on it.
func (h *Hub) talk(a *model.Ask, agents []model.Agent) {
	a.Thread = h.state.Threads[a.ID]
	a.Talk = say.In(h.cfg.Lang).Context(a.Thread)
	at := slices.IndexFunc(agents, func(x model.Agent) bool { return x.Name == a.Agent })
	if at < 0 || agents[at].State != model.Run || len(agents[at].Segs) == 0 {
		return
	}
	// It works, and it did something after the message came: it is on it.
	segs := agents[at].Segs
	last := segs[len(segs)-1].To
	for i, t := range a.Thread {
		if t.On == "sent" && t.Team == "" && last > t.At {
			a.Thread = slices.Clone(a.Thread)
			a.Thread[i].Busy = true
		}
	}
}

// LaterKey is the mark of a decision that was put off. It belongs to one
// version of the question: when that changes, the question is back.
func LaterKey(rev string) string { return "later/" + rev[:min(len(rev), 32)] }

// Stays reports a row of the work file whose deadline is before the time it was
// put off to. It is not hidden: it would come back too late.
func Stays(a *model.Ask, until int64) bool {
	return a.Work && a.Due > 0 && (until < 0 || a.Due < until)
}

func (h *Hub) off(a *model.Ask, rev string, now int64) bool {
	key := LaterKey(rev)
	return h.away(key, now) && !Stays(a, h.state.Marks[key])
}

func (h *Hub) away(key string, now int64) bool {
	until, ok := h.state.Marks[key]
	return ok && (until < 0 || until > now)
}

// holds reports an answer that still belongs to its question. An answered
// question does not come back because the words around it changed; a card that
// was not understood comes back with any new word, and so does a row of the work
// file: its title stays while what the person has to do changes.
func holds(x model.Answer, a *model.Ask) bool {
	return x.Rev == a.Rev || a.Was != "" && x.Rev == a.Was || !a.Work && x.Kind != model.Rewrite && x.Ask != "" && x.Ask == a.Question
}

// rename keeps what the person did when a decision goes by its other id now.
func (h *Hub) rename(id string) {
	if _, ok := h.state.Answers[id]; !ok {
		for k, x := range h.state.Answers {
			if deck.Same(k, id) && h.pending[k] == nil && x.State != "sending" {
				h.state.Answers[id] = x
				delete(h.state.Answers, k)
				break
			}
		}
	}
	if _, ok := h.state.Threads[id]; !ok {
		for k, list := range h.state.Threads {
			if deck.Same(k, id) {
				h.state.Threads[id] = list
				delete(h.state.Threads, k)
				break
			}
		}
	}
}

// Once builds one snapshot with the answers of the person in it and publishes
// nothing: for a program that prints and ends.
func (h *Hub) Once() *model.Snapshot {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := h.feed.Snapshot(h.now())
	h.overlay(s)
	h.quota(s, false)
	s.Run = ""
	return s
}

// Unsent counts the replies that wait for their undo time or are on their way.
func (h *Hub) Unsent() (n int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.pending) + h.sending
}

// Close ends the hub, so that another process can take over. A reply that
// still waits for its undo time is not sent, and the next owner says so; one
// that is on its way is waited for. Without force it does nothing and returns
// false while there is such a reply.
func (h *Hub) Close(force bool) bool {
	h.mu.Lock()
	if !force && len(h.pending)+h.sending > 0 {
		h.mu.Unlock()
		return false
	}
	h.closing = true
	for id := range h.pending {
		h.stop(id)
	}
	h.mu.Unlock()
	if f, ok := h.feed.(Signer); ok { // nothing of it stays behind
		f.StopLogin()
	}
	h.sent.Wait()
	h.mu.Lock()
	h.closed = true
	h.mu.Unlock()
	return true
}

func (h *Hub) ending() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.closing
}

// save must be called with the lock held.
func (h *Hub) save() error {
	if h.closed {
		return nil
	}
	if f, ok := h.feed.(interface{ Rewrites() map[string]string }); ok {
		h.state.Rewrites = f.Rewrites()
	}
	return h.file.Save(h.state)
}

func (h *Hub) listen() chan []byte {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.clients) >= maxStreams {
		return nil
	}
	c := make(chan []byte, 1)
	h.clients[c] = struct{}{}
	if h.body != nil {
		c <- h.body
	}
	return c
}

func (h *Hub) leave(c chan []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.clients, c)
}

// find returns the open decision with this id.
func (h *Hub) find(id string) (model.Ask, bool) {
	if h.snap != nil {
		for a := range h.snap.Every() {
			if a.ID == id {
				return *a, true
			}
		}
	}
	return model.Ask{}, false
}

// currentDecision checks fresh records, not the last snapshot sent to the page.
func (h *Hub) currentDecision(id, rev string) (model.Ask, bool) {
	if rev == "" {
		return model.Ask{}, false
	}
	if f, ok := h.feed.(interface{ RefreshDecisions() bool }); ok && !f.RefreshDecisions() {
		return model.Ask{}, false
	}
	for a := range h.feed.Snapshot(h.now()).Every() {
		if a.ID == id && a.Rev == rev && a.Fold != "closed" && a.Fold != deck.Note {
			return *a, true
		}
	}
	return model.Ask{}, false
}

// answer records a choice. With a deliver command it is sent after the undo
// time; without one the page copies it. kind is one of the two ways out, or "".
func (h *Hub) answer(id, rev, text, kind string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closing {
		return errClosed
	}
	a, ok := h.currentDecision(id, rev)
	if !ok {
		return errStaleDecision
	}
	if x, ok := h.state.Answers[id]; ok && holds(x, &a) && (x.State == "sending" || x.State == "sent") {
		return errAlreadySent
	}
	h.stop(id)
	x := model.Answer{Text: text, At: h.now().Unix(), State: "copied", Rev: a.Rev, Ask: a.Question, Kind: kind}
	if h.send != nil {
		x.State = "pending"
		p := &pendingReply{}
		h.pending[id] = p
		p.timer = time.AfterFunc(time.Duration(a.Undoing(h.cfg.Deliver.Undo))*time.Second, func() { h.deliver(id, rev, p) })
	}
	h.state.Answers[id] = x
	h.persist()
	return nil
}

func (h *Hub) stop(id string) {
	if p := h.pending[id]; p != nil {
		p.timer.Stop()
		delete(h.pending, id)
	}
}

func (h *Hub) deliver(id, rev string, p *pendingReply) {
	h.mu.Lock()
	if h.pending[id] != p {
		h.mu.Unlock()
		return
	}
	delete(h.pending, id)
	x := h.state.Answers[id]
	a, ok := h.currentDecision(id, rev)
	if !ok {
		log.Print("deliver: the question changed, the reply was not sent")
		x.State = "failed"
		h.state.Answers[id] = x
		h.persist()
		h.mu.Unlock()
		h.Changed()
		return
	}
	h.talk(&a, nil)
	x.State = "sending"
	h.state.Answers[id] = x
	h.sending++
	h.sent.Add(1)
	defer h.sent.Done()
	h.persist()
	h.mu.Unlock()
	h.Changed()

	x.State = "sent"
	// It has its own time limit. Stopping it half way would leave open whether
	// the reply arrived.
	if err := h.send.Deliver(context.WithoutCancel(h.ctx), a, x); err != nil {
		log.Print("deliver: ", err)
		x.State = "failed"
	}
	h.mu.Lock()
	h.sending--
	if h.state.Answers[id].State == "sending" && h.state.Answers[id].Rev == rev {
		h.state.Answers[id] = x
		h.persist()
	}
	h.mu.Unlock()
	h.Changed()
}

// undo takes a choice back, unless it already left.
func (h *Hub) undo(id string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	x, ok := h.state.Answers[id]
	if !ok || x.State == "sending" || x.State == "sent" {
		return false
	}
	h.stop(id)
	delete(h.state.Answers, id)
	h.persist()
	return true
}

func (h *Hub) persist() {
	if err := h.save(); err != nil {
		log.Print("state: ", err)
	}
}

// message keeps what the person says about a decision, before anybody sees it.
// With a forward command it goes straight to the agent that owns the decision;
// only without one a helper answers. The decision it returns holds the talk up
// to this message.
func (h *Hub) message(id, q string) (model.Ask, model.Turn, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	t := model.Turn{ID: NewToken()[:12], Q: q, At: h.now().Unix(), Wait: h.ask != nil && h.fwd == nil}
	a, ok := h.find(id)
	if !ok {
		return a, t, false
	}
	waiting := 0
	for _, list := range h.state.Threads {
		for _, x := range list {
			if x.Wait {
				waiting++
			}
		}
	}
	// A new list each time: the helper still reads the old one.
	list := slices.Clone(h.state.Threads[id])
	n := len(list)
	if n > 0 && list[n-1].Wait || t.Wait && waiting >= maxWaiting {
		t.Wait, t.Err = false, "busy"
		return a, t, true
	}
	if n > 0 && list[n-1].Q == q && list[n-1].A == "" && list[n-1].Err != "off" && list[n-1].On == "" { // the same once more
		list = list[:n-1]
	}
	if !t.Wait && !h.handOn(&t) {
		t.Err = "off"
	}
	a.Thread = list
	list = append(slices.Clone(list), t)
	h.state.Threads[id] = list[max(0, len(list)-maxTurns):]
	h.persist()
	if t.On == "sending" {
		h.pass(a, t)
	}
	return a, t, true
}

// answered puts what the helper said to its message.
func (h *Hub) answered(id string, t model.Turn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.turn(id, t.ID, func(x *model.Turn) { *x = t })
	h.persist()
}

// turn changes one message. A new list each time: a snapshot has the old one.
func (h *Hub) turn(id, turn string, change func(*model.Turn)) {
	list := slices.Clone(h.state.Threads[id])
	for i := range list {
		if list[i].ID == turn {
			change(&list[i])
			h.state.Threads[id] = list
			return
		}
	}
}

// mark puts an alert away: until -1 means for good, 0 brings it back.
func (h *Hub) mark(key string, until int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if until == 0 {
		delete(h.state.Marks, key)
	} else if len(h.state.Marks) < 500 {
		h.state.Marks[key] = until
	}
	h.persist()
}

// active notes that the person is here, and remembers a long absence.
func (h *Hub) active() {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.now().Unix()
	last := h.state.Active
	if now-last < 30 {
		return
	}
	if last > 0 && now-last > int64(h.cfg.AwayAfter)*60 {
		h.state.Away = &model.Away{From: last, To: now}
	}
	h.state.Active = now
	h.persist()
}
