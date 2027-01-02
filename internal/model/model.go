// Package model holds the snapshot the screens draw: the web page and the
// terminal. It carries facts and codes, and the screens translate them. Only the
// label of a task is text already, because the rule behind it has many cases.
package model

import (
	"encoding/json"
	"iter"
	"slices"
	"strings"

	"github.com/Huy-Hieuu/quarterdeck/internal/card"
	"github.com/Huy-Hieuu/quarterdeck/internal/words"
)

// States of a task, a lane and a stretch of time.
const (
	Run  = "run"
	You  = "you"
	Bad  = "bad"
	Wait = "wait"
	Done = "done"
	Idle = "idle"
)

// Snapshot is one full picture of the fleet. Times are Unix seconds.
type Snapshot struct {
	Run      string     `json:"run"` // changes at every start of the server
	Demo     string     `json:"demo,omitempty"`
	Lang     string     `json:"lang"`
	Now      int64      `json:"now"`
	From     int64      `json:"from"` // start of the time line
	Sources  []Source   `json:"sources"`
	Asks     []Ask      `json:"asks"`
	Tasks    []Task     `json:"tasks"`
	Agents   []Agent    `json:"agents"`
	Quiet    []string   `json:"quiet,omitempty"` // agents without a lane
	Done     []Finished `json:"done"`
	Accounts []Account  `json:"accounts"`
	Sessions []Session  `json:"sessions,omitzero"` // the open sessions, when they are read
	Presets  []Preset   `json:"presets,omitempty"` // the named sets of models of omp
	Week     Week       `json:"week"`
	Away     *Away      `json:"away,omitempty"`
	Marks    []string   `json:"marks,omitempty"` // alerts put off or handled
	Can      Can        `json:"can"`
	Rest     string     `json:"rest,omitempty"`    // word for the fleet as a whole: restOk, allOk, quietDay
	Config   string     `json:"config,omitempty"`  // which config it was read with, see config.Key
	Reading  bool       `json:"reading,omitempty"` // a source has not answered for the first time yet
	Cards    bool       `json:"cards,omitempty"`   // a card folder is read: what has no card and is not new stays folded
	Plan     *Plan      `json:"plan,omitempty"`    // dates to come and the work file
	Board    []Lane     `json:"board,omitempty"`   // the work of each mate, from its own backlog
	Team     []Crew     `json:"team,omitzero"`     // every task the mates hold, when a team command says so
	Matters  []Matter   `json:"matters,omitzero"`  // what the person follows over days, when a file or a command says so
	Pins     []Pin      `json:"pins,omitzero"`     // what the person keeps in sight on them
	First    *First     `json:"first,omitempty"`   // the first page; the server fills it in
}

// First is the first page: every row of its groups in order, in words that are
// ready to show. A page shows the first Most of each and counts the rest.
type First struct {
	Day  string     `json:"day"` // today
	Most int        `json:"most"`
	Soon []string   `json:"soon"` // what ends at an account: a saved reset, a login
	Asks []FirstRow `json:"asks"` // what to decide
	Do   []FirstRow `json:"do"`   // what to do by hand
	Bad  []FirstRow `json:"bad"`  // what is broken
	Past []FirstRow `json:"past"` // what waits for a day or an event that is over
}

// FirstRow is one row of the first page and what it stands for.
type FirstRow struct {
	Text   string `json:"text"`
	Ref    string `json:"ref,omitempty"`    // the number of a change or a ticket, after the words
	Day    string `json:"day,omitempty"`    // its deadline
	Do     bool   `json:"do,omitempty"`     // something to do by hand, no question
	Ask    string `json:"ask,omitempty"`    // the decision it opens
	Date   string `json:"date,omitempty"`   // a date of the person that came
	Matter string `json:"matter,omitempty"` // an item of this matter
	Item   string `json:"item,omitempty"`
	Task   string `json:"task,omitempty"` // a task that cannot go on
	Body   string `json:"body,omitempty"` // all the words of an item that has no card
	URL    string `json:"url,omitempty"`
}

// The states of a CrewTask.
const (
	CrewDoing    = "doing"
	CrewWaiting  = "waiting"
	CrewDone     = "done"
	CrewClearing = "clearing" // its mate was asked to clear it
)

// Crew is one mate and every task it holds, as the team command says it.
type Crew struct {
	Name  string     `json:"name"`
	Old   int64      `json:"old,omitempty"`  // when this was read, when the mate does not answer now
	Down  bool       `json:"down,omitempty"` // it never answered
	Tasks []CrewTask `json:"tasks"`
}

// CrewTask is one task of a mate.
type CrewTask struct {
	ID    string       `json:"id"` // mate/task
	Title string       `json:"title"`
	State string       `json:"state"`
	Waits string       `json:"waits,omitempty"` // for whom or what
	Note  string       `json:"note,omitempty"`  // the last words of the mate
	At    int64        `json:"at,omitempty"`    // and when it said them
	Links []words.Link `json:"links,omitempty"`
	Clear bool         `json:"clear,omitempty"` // it is proven that nothing is lost with it
	Why   string       `json:"why,omitempty"`   // why it can or cannot be cleared
}

// MarshalJSON writes an empty list as [], never as null: the pages loop over
// every list without asking whether it is there.
func (s Snapshot) MarshalJSON() ([]byte, error) {
	type plain Snapshot
	s.Sources, s.Asks, s.Tasks = list(s.Sources), list(s.Asks), list(s.Tasks)
	s.Agents, s.Done, s.Accounts = slices.Clone(list(s.Agents)), list(s.Done), list(s.Accounts)
	for i := range s.Agents {
		s.Agents[i].Segs = list(s.Agents[i].Segs)
	}
	s.Week.Effect, s.Week.Repeats, s.Week.Frictions = list(s.Week.Effect), list(s.Week.Repeats), list(s.Week.Frictions)
	return json.Marshal(plain(s))
}

func list[T any](v []T) []T {
	if v == nil {
		return []T{}
	}
	return v
}

// Can says which optional commands are configured.
type Can struct {
	Switch  bool `json:"switch,omitempty"` // move sessions to another account
	Preset  bool `json:"preset,omitempty"` // put a session on a preset of omp
	Clear   bool `json:"clear,omitempty"`  // ask the mates to clear tasks that are done
	Login   bool `json:"login,omitempty"`  // log in to an account again
	Ask     bool `json:"ask"`
	Deliver bool `json:"deliver"`
	Undo    int  `json:"undo"`    // seconds before a reply is delivered
	Forward bool `json:"forward"` // a message goes to the agent that owns the decision
}

// Away is the last long absence that was not acknowledged.
type Away struct {
	From int64 `json:"from"`
	To   int64 `json:"to"`
}

// Source is the health of one adapter.
type Source struct {
	Name  string `json:"name"`
	State string `json:"state"` // ok, off, down
	At    int64  `json:"at,omitempty"`
	Note  string `json:"note,omitempty"`
}

// Ask is one decision that waits for the person.
type Ask struct {
	ID        string       `json:"id"`
	Agent     string       `json:"agent"`
	Task      string       `json:"task,omitempty"`
	Name      string       `json:"name"`
	Project   string       `json:"project,omitempty"` // "" when no record names it
	Question  string       `json:"q"`
	What      string       `json:"what,omitempty"`
	Waits     string       `json:"waits,omitempty"`
	Recommend string       `json:"recommend,omitempty"` // when it matches no option
	Options   []Option     `json:"opts,omitempty"`
	Links     []words.Link `json:"links,omitempty"`
	Path      string       `json:"path,omitempty"`
	Tags      []string     `json:"tags,omitempty"`
	Since     int64        `json:"since"`
	Due       int64        `json:"due,omitempty"`
	Minutes   int          `json:"mins,omitempty"`
	Holds     bool         `json:"holds,omitempty"` // work stands still for it now
	Fold      string       `json:"fold,omitempty"`  // "", more, old, loose, putOff, closed, answered, note: not for the person
	Cut       bool         `json:"cut,omitempty"`
	Raw       string       `json:"raw,omitempty"`
	Chips     []string     `json:"chips,omitempty"`
	Answer    *Answer      `json:"answer,omitempty"`
	Thread    []Turn       `json:"thread,omitempty"`
	Talk      string       `json:"context,omitempty"` // the talk in one line, it goes along with the reply
	Carded    bool         `json:"card,omitempty"`    // the words and the picture are from a card file
	Work      bool         `json:"work,omitempty"`    // a row of the work file, not a decision of an agent
	Unread    bool         `json:"unread,omitempty"`  // nothing to decide: an answer the person has not read
	Mine      string       `json:"mine,omitempty"`    // what the person asked, in a row of the work file
	Says      []string     `json:"says,omitempty"`    // and the answer
	Stand     string       `json:"stand,omitempty"`   // how it stands now, in one line
	Next      string       `json:"next,omitempty"`    // and what comes after it
	Past      []Past       `json:"past,omitempty"`    // what was said about it before
	Urgent    bool         `json:"urgent,omitempty"`  // it may interrupt: something is broken
	Pic       *card.Pic    `json:"pic,omitempty"`
	Matter    string       `json:"matter,omitempty"` // it is an item of this matter
	Item      string       `json:"item,omitempty"`   // and this is the item
	Form      *Question    `json:"form,omitempty"`   // its parts as they were written, nil when it has only plain words
	Body      string       `json:"body,omitempty"`   // all the words of the item, or the message to send
	By        string       `json:"by,omitempty"`     // its deadline in the words of the writer
	card.Context
	Flow  []string `json:"now,omitempty"`   // how it works today, step by step
	Facts []string `json:"facts,omitempty"` // what the choices are compared by: cost, time, risk

	Rev    string `json:"rev"` // changes when the words the person reads change
	Was    string `json:"-"`   // the same as an older version counted it
	Asked  bool   `json:"-"`   // the record or the card asks a question
	Blocks int    `json:"-"`
	Home   string `json:"-"`               // folder local links are read from
	Title  string `json:"-"`               // of its task, in full
	Chore  bool   `json:"chore,omitempty"` // it asks nothing: something to do by hand
}

// Final reports an answer that cannot be taken back once it is sent.
func (a *Ask) Final() bool { return a.Form != nil && a.Form.Undo == UndoNo }

// Undoing is how many seconds an answer waits before it is sent, out of those
// that are usual: one that cannot be taken back later waits longer.
func (a *Ask) Undoing(usual int) int {
	if a.Final() {
		return 3 * usual
	}
	return usual
}

// Hit is something that has the words the person looks for.
type Hit struct {
	ID     string   `json:"id,omitempty"`     // of the decision
	Matter string   `json:"matter,omitempty"` // or of the matter it is in
	Item   string   `json:"item,omitempty"`   // and of the item, when it is one
	Kind   string   `json:"kind,omitempty"`   // what it is: card, matter, pin, or the kind of the item
	Open   bool     `json:"open,omitempty"`
	Title  string   `json:"title"`
	Group  string   `json:"group,omitempty"`
	At     int64    `json:"at,omitempty"`
	Lines  []string `json:"lines,omitempty"`
	Line   int      `json:"line"` // the one of them that has the words
	Link   string   `json:"link,omitempty"`
}

// Past is an older line about a piece of work.
type Past struct {
	At   int64  `json:"at,omitempty"`
	Text string `json:"text"`
}

// Open reports whether the decision still waits for the person.
func (a *Ask) Open() bool { return a.Answer == nil || a.Answer.State == "failed" }

// Option is one answer on a card.
type Option struct {
	Flow   []string  `json:"flow,omitempty"`  // how it works with this choice, step by step
	End    *card.End `json:"end,omitempty"`   // and what comes of it
	Facts  []string  `json:"facts,omitempty"` // one value for each fact of the card
	Label  string    `json:"l"`
	Detail string    `json:"d,omitempty"`
	Reply  string    `json:"reply"`
	Rec    bool      `json:"rec,omitempty"`
	Why    string    `json:"why,omitempty"`
	Input  bool      `json:"input,omitempty"`
	Way    string    `json:"way,omitempty"` // it is a way out and no answer: Skip or Rewrite
	card.Effect
}

// Answer is what the person chose.
type Answer struct {
	Text  string `json:"text"`
	At    int64  `json:"at"`
	State string `json:"state"` // copied, pending, sending, sent, failed
	Rev   string `json:"rev,omitempty"`
	Ask   string `json:"ask,omitempty"`  // the question it was given to
	Kind  string `json:"kind,omitempty"` // "" a choice, or one of the two ways out
}

// The two ways out of every decision.
const (
	Skip    = "skip"    // the first mate closes or handles it
	Rewrite = "rewrite" // the person did not understand the card
)

// Turn is one message about a decision and what was said to it. It never
// decides anything.
type Turn struct {
	ID   string `json:"id,omitempty"`
	Q    string `json:"q"`
	A    string `json:"a,omitempty"`
	Src  string `json:"src,omitempty"`
	Wait bool   `json:"wait,omitempty"` // the helper still works on it
	Err  string `json:"err,omitempty"`  // off, busy, timeout, failed
	At   int64  `json:"at"`

	Unknown bool `json:"unknown,omitempty"` // the helper found no answer in the record

	// With a forward command the message goes to the agent that owns the decision.
	On      string `json:"on,omitempty"`   // sending, sent, failed
	Busy    bool   `json:"busy,omitempty"` // that agent did something after it had the message
	Team    string `json:"team,omitempty"` // its answer
	TeamSrc string `json:"teamSrc,omitempty"`
	TeamAt  int64  `json:"teamAt,omitempty"`
	Seen    bool   `json:"seen,omitempty"` // the person had it on the screen
}

// Passed reports a message that the agent has now.
func (t *Turn) Passed() bool { return t.On == "sending" || t.On == "sent" || t.Team != "" }

// News reports an answer of the agent that the person has not seen.
func (a *Ask) News() bool {
	return slices.ContainsFunc(a.Thread, func(t Turn) bool { return t.Team != "" && !t.Seen })
}

// Flows reports a card that says step by step how a choice works.
func (a *Ask) Flows() bool {
	return slices.ContainsFunc(a.Options, func(o Option) bool { return len(o.Flow) > 0 })
}

// Task is one piece of work.
type Task struct {
	ID     string       `json:"id"`
	Agent  string       `json:"agent"`
	Name   string       `json:"name"`
	Title  string       `json:"title,omitempty"`
	State  string       `json:"state"`
	Silent bool         `json:"silent,omitempty"` // says working, but its terminal is idle
	Step   int          `json:"step"`             // -1: the agent did not say
	Label  string       `json:"label,omitempty"`  // why it does not move, in two or three words
	Short  string       `json:"short,omitempty"`  // the same for a narrow place
	Why    string       `json:"why,omitempty"`
	Now    string       `json:"now,omitempty"`
	Note   string       `json:"note,omitempty"`
	At     int64        `json:"at"`
	Wait   string       `json:"wait,omitempty"`
	Until  int64        `json:"until,omitempty"`
	Links  []words.Link `json:"links,omitempty"`
	Cut    bool         `json:"cut,omitempty"`
	Raw    string       `json:"raw,omitempty"`
	From   string       `json:"from,omitempty"` // "" status line, rex, board
}

// Agent is one lane.
type Agent struct {
	Name  string `json:"name"`
	State string `json:"state"`
	Task  string `json:"task,omitempty"` // the task that stands for it now
	Segs  []Seg  `json:"segs"`
}

// Seg is a stretch of one state in a lane.
type Seg struct {
	From  int64  `json:"f"`
	To    int64  `json:"t"`
	State string `json:"s"`
	Name  string `json:"n,omitempty"`
	Task  string `json:"task,omitempty"`
	Cause string `json:"cause,omitempty"` // name of the repeated error behind it
}

// Finished is a piece of work that was reported done.
type Finished struct {
	Agent string       `json:"agent"`
	Task  string       `json:"task,omitempty"`
	Name  string       `json:"name"`
	Text  string       `json:"text"`
	At    int64        `json:"at"`
	Links []words.Link `json:"links,omitempty"`
}

// Limit is one limit of an account.
type Limit struct {
	Left   int   `json:"left"`
	Refill int64 `json:"refill,omitempty"` // when it is full again
}

// Account is one quota account. Left and Refill are those of its tightest limit.
type Account struct {
	ID       string `json:"id,omitempty"` // as the sessions name it
	Provider string `json:"provider,omitempty"`
	Default  bool   `json:"default,omitempty"` // sessions without a choice of their own use it
	Name     string `json:"name"`
	Org      string `json:"org,omitempty"` // its org in short, else what tells it from another of the same name
	Left     int    `json:"left"`
	Known    bool   `json:"known"`
	Resets   int    `json:"resets"`   // saved resets
	Expiring int    `json:"expiring"` // of them, how many end first
	Expires  int64  `json:"expires,omitempty"`
	Refill   int64  `json:"refill,omitempty"`
	Session  *Limit `json:"session,omitempty"` // the five hours
	Week     *Limit `json:"week,omitempty"`    // the seven days
	Active   bool   `json:"active,omitempty"`
	Low      bool   `json:"low,omitempty"`     // it runs dry
	Use      bool   `json:"use,omitempty"`     // runs dry while it still has a reset that ends soon: use that first
	NoLogin  bool   `json:"noLogin,omitempty"` // its login has expired, so nothing about it is known
	Past     []int  `json:"past,omitempty"`    // what was left, one number for each ten minutes, -1: not known
	Sign     *Sign  `json:"sign,omitempty"`    // nil when no login of omp stands behind it
	Try      *Try   `json:"try,omitempty"`     // the last login that was started here, for a while
}

// Sign is what is known about the login of an account. Nobody changes one that
// was handed out.
type Sign struct {
	Email string `json:"email,omitempty"`
	At    int64  `json:"at,omitempty"`    // when the person logged in
	Ends  int64  `json:"ends,omitempty"`  // when only a new login helps, or since when; 0: nothing says so
	Guess bool   `json:"guess,omitempty"` // Ends is worked out from At

	Provider string `json:"-"` // as omp names it
	Org      string `json:"-"`
	OrgID    string `json:"-"`
}

// How a login that was started here goes.
const (
	TryWait   = "wait"   // for the person, in the browser
	TryDone   = "done"   // signed in
	TryOther  = "other"  // signed in, but to another account
	TryFailed = "failed" // Why says it
	TryLate   = "late"   // nobody finished it in time
)

// Try is one such login.
type Try struct {
	State string `json:"state"`
	At    int64  `json:"at"`             // when it got this state
	Code  string `json:"code,omitempty"` // what the page in the browser asks for
	As    string `json:"as,omitempty"`   // the account it ended with, "" when omp named none
	Want  string `json:"want,omitempty"` // and the one it was meant for
	Why   string `json:"why,omitempty"`
}

// Label is the name with the org after it. No two accounts share one.
func (a *Account) Label() string {
	if a.Org == "" {
		return a.Name
	}
	return a.Name + " · " + a.Org
}

// Usable reports whether a session can be moved to the account.
func (a *Account) Usable() bool { return a.ID != "" && !a.NoLogin && (!a.Known || a.Left > 0) }

// Session is an agent program that is open now.
type Session struct {
	ID       string    `json:"id"`
	Folder   string    `json:"folder"` // sessions of one folder always move together
	Name     string    `json:"name"`   // of its work, else its own title
	Mate     string    `json:"mate,omitempty"`
	Task     string    `json:"task,omitempty"`
	Provider string    `json:"provider"`
	Account  string    `json:"account,omitempty"` // the id of the account its last request went to
	Want     string    `json:"want,omitempty"`    // the id of the account the settings ask for
	Own      bool      `json:"own,omitempty"`     // its folder has its own choice
	At       int64     `json:"at"`                // the last time it wrote something
	Moved    int64     `json:"moved,omitempty"`   // when it got this account in place of another
	Model    string    `json:"model,omitempty"`   // the model it uses
	Level    string    `json:"level,omitempty"`   // and how much it thinks
	Preset   string    `json:"preset,omitempty"`  // the preset it is on
	Asked    string    `json:"asked,omitempty"`   // the preset it was told to take, until it wrote that down
	Subs     []Session `json:"subs,omitempty"`    // what it started inside itself
}

// Preset is a named set of models of omp.
type Preset struct {
	Name  string `json:"name"`
	Model string `json:"model,omitempty"` // the one that talks
	Level string `json:"level,omitempty"`
}

// Week is the seven-day page.
type Week struct {
	Effect    []Effect `json:"effect"`
	Repeats   []Repeat `json:"repeats"`
	Frictions []Repeat `json:"frictions"`
	Daily     string   `json:"daily,omitempty"`
	Weekly    string   `json:"weekly,omitempty"`
}

// Effect counts the reports of one agent.
type Effect struct {
	Name    string `json:"name"`
	Done    int    `json:"done"`
	Working int    `json:"working"`
	Blocked int    `json:"blocked"`
}

// Repeat is an error or a friction that comes back.
type Repeat struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
	Why   string `json:"why,omitempty"`
	Fix   string `json:"fix,omitempty"`
	State string `json:"state,omitempty"`
}

// Plan is what comes next and what is done.
type Plan struct {
	Dates   []Date `json:"dates,omitempty"`
	Closed  []Date `json:"closed,omitempty"` // those that were ticked off, each with when
	Work    []Job  `json:"work,omitempty"`
	Checked int64  `json:"checked,omitempty"` // when the first mate looked at the work file last
	File    bool   `json:"file,omitempty"`    // there is a work file

	Events []Event `json:"events,omitempty"` // of the person's own calendar, when a command reads it
	Read   *Span   `json:"read,omitempty"`   // the days that command was asked for
}

// Span is a stretch of time, the end not included.
type Span struct {
	From int64 `json:"from"`
	To   int64 `json:"to"`
}

// Event is something in the person's own calendar. Nobody ticks it off: it is
// over, or it is still to come.
type Event struct {
	Title    string `json:"title"`
	Start    int64  `json:"start"`
	End      int64  `json:"end,omitempty"` // of a whole day: the start of its last day
	AllDay   bool   `json:"allDay,omitempty"`
	Calendar string `json:"calendar,omitempty"`
}

// Date is something at a day, or at a time of it.
type Date struct {
	ID        string `json:"id"`
	When      int64  `json:"when,omitempty"` // 0: no day yet
	Timed     bool   `json:"timed,omitempty"`
	Title     string `json:"title"`
	Who       string `json:"who,omitempty"`
	Prep      string `json:"prep,omitempty"`
	Act       string `json:"act,omitempty"`
	From      string `json:"from"`            // you: written here, agent: from the work file
	Yours     bool   `json:"yours,omitempty"` // it is the person's turn, not an agent's
	Tentative bool   `json:"tentative,omitempty"`
	Raw       string `json:"raw,omitempty"`  // the words it was written with
	Done      int64  `json:"done,omitempty"` // when it was ticked off, only in Plan.Closed
}

// Job is one row of the work file.
type Job struct {
	Title   string      `json:"title"`
	Group   string      `json:"group,omitempty"`
	State   string      `json:"state"` // done, running, you, others, planned
	At      int64       `json:"at,omitempty"`
	When    int64       `json:"when,omitempty"`
	Proof   *words.Link `json:"proof,omitempty"`
	Waits   string      `json:"waits,omitempty"`
	Act     string      `json:"act,omitempty"`
	Checked int64       `json:"checked,omitempty"`
	Mate    string      `json:"mate,omitempty"` // whose work it is; "" is the first mate
	Card    string      `json:"card,omitempty"` // the decision that stands for a row that waits for the person
	Ask     *Ask        `json:"ask,omitempty"`  // or the row itself as something to answer

	ID  string     `json:"-"` // keeps the talk and the answer when the title changes
	Due int64      `json:"-"` // When, or the end of that day when it has no hour
	Own *card.Card `json:"-"` // what the row says in the fields of a card

	Mine   string   `json:"-"` // see Ask
	Says   []string `json:"-"`
	Unread bool     `json:"-"`
	Stand  string   `json:"-"`
	Next   string   `json:"-"`
	Past   []Past   `json:"-"`
	Urgent bool     `json:"-"`
	Log    bool     `json:"-"` // it is from the log of subjects
	Round  int64    `json:"-"` // when its question or answer was written there
}

// Covers reports a row of the work file that is only another word for this decision.
func (a *Ask) Covers(row *Ask) bool {
	return a.Question == row.Question || row.Waits != "" && slices.ContainsFunc(a.Options, func(o Option) bool { return strings.TrimSpace(o.Reply) == row.Waits })
}

// Every goes through all that may wait for the person: the decisions, then the
// rows of the work file.
func (s *Snapshot) Every() iter.Seq[*Ask] {
	return func(yield func(*Ask) bool) {
		for i := range s.Asks {
			if !yield(&s.Asks[i]) {
				return
			}
		}
		if s.Plan == nil {
			return
		}
		for i := range s.Plan.Work {
			if a := s.Plan.Work[i].Ask; a != nil && !yield(a) {
				return
			}
		}
	}
}

// Lane is the work of one mate as its own records have it.
type Lane struct {
	Mate string  `json:"mate"`
	Rows []Piece `json:"rows"`
}

// Piece is one piece of work of a mate.
type Piece struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	State string `json:"state"`           // run, you, bad, wait, done, or planned
	Since int64  `json:"since,omitempty"` // when it started
	At    int64  `json:"at,omitempty"`    // the last word about it, or when it was done
}

// Planned is the state of work that has not started.
const Planned = "planned"
