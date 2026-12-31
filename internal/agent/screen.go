package agent

import "github.com/Huy-Hieuu/quarterdeck/internal/card"

// Row is one line of a section, as the person sees it. Only what the line has
// is set.
type Row struct {
	Key   string `json:"key"`             // names the row in a refresh
	ID    string `json:"id,omitempty"`    // of an account: two of them may share a key
	Kind  string `json:"kind"`            // decision, mate, task, account, session, date or job
	Title string `json:"title"`           // the words on the screen
	State string `json:"state,omitempty"` // running, stuck, waiting_for_you, unread, waiting, planned, done, idle
	Mate  string `json:"mate,omitempty"`  // whose it is
	Group string `json:"group,omitempty"`
	Now   string `json:"now,omitempty"`   // what it says now
	Waits string `json:"waits,omitempty"` // what it waits for
	Since string `json:"since,omitempty"` // the times are RFC 3339
	When  string `json:"when,omitempty"`
	Who   string `json:"who,omitempty"`
	Link  string `json:"link,omitempty"`

	card.Context          // of a decision
	Choices      []Choice `json:"choices,omitempty"`
	Clearable    bool     `json:"clearable,omitempty"` // a task: it is safe to clear
	Why          string   `json:"why,omitempty"`       // and why it is, or is not

	Account string `json:"account,omitempty"` // the key of the account a session uses
	Default bool   `json:"default,omitempty"` // sessions without a choice of their own use this account

	// An account.
	Left      *int   `json:"left_percent,omitempty"` // of its tightest limit, like full_again and what is said below
	Session   *Limit `json:"session,omitempty"`      // the limit of five hours
	Week      *Limit `json:"week,omitempty"`         // the limit of seven days
	Resets    int    `json:"saved_resets,omitempty"`
	ResetEnds string `json:"saved_reset_ends,omitempty"`
	FullAgain string `json:"full_again,omitempty"`
	Forecast  string `json:"forecast,omitempty"` // in the words of the screen
	Estimate  string `json:"estimate,omitempty"` // how long it lasts at the speed of the last hours, as a sentence
	RunsOut   string `json:"runs_out,omitempty"` // the moment of that estimate, when there is one
}

// Choice is one option of a decision.
type Choice struct {
	Label       string `json:"label"`
	Recommended bool   `json:"recommended,omitempty"`
	card.Effect
}

// Limit is one limit of an account.
type Limit struct {
	Left      int    `json:"left_percent"`
	FullAgain string `json:"full_again,omitempty"`
}

// Screen is what a section shows.
type Screen struct {
	Rows []Row  `json:"rows"`
	Note string `json:"note,omitempty"` // one line about the whole, when the section has one
}

// The states of a row.
const (
	Running  = "running"
	Stuck    = "stuck"
	ForYou   = "waiting_for_you"
	Unread   = "unread" // an answer the person has not read
	Waiting  = "waiting"
	Planned  = "planned"
	Finished = "done"
	Idle     = "idle"
)
