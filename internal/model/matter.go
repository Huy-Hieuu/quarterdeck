package model

import "strings"

// NoMatters is the note of the source of matters when its file is not there,
// NoMattersCommand when the program that should write them is not installed.
const (
	NoMatters        = "no file"
	NoMattersCommand = "no command"
)

// The kinds of an Item.
const (
	ItemSaid    = "said"    // somebody said it
	ItemSent    = "sent"    // it was sent for the person
	ItemDraft   = "draft"   // written and not sent: it waits for the person
	ItemYou     = "you"     // it waits for the person
	ItemOthers  = "others"  // it waits for somebody else
	ItemDecided = "decided" // it was decided, or the person gave this answer
	ItemDate    = "date"    // a day or an hour to remember
	ItemLink    = "link"    // an address
	ItemNote    = "note"    // anything else worth keeping
)

// Matter is one line of talk the person follows over days: a client, a
// project. A program outside quarterdeck writes the matters, see the README.
type Matter struct {
	ID    string   `json:"id"`
	Title string   `json:"title"`
	Group string   `json:"group,omitempty"` // what it belongs to, such as "Clients"
	With  string   `json:"with,omitempty"`  // who is on the other side
	Now   string   `json:"now,omitempty"`   // one sentence: where it stands
	Next  string   `json:"next,omitempty"`  // the next step
	Match []string `json:"match,omitempty"` // names of projects and starts of decision ids that belong to it
	At    int64    `json:"at,omitempty"`    // when it changed last
	Items []Item   `json:"items,omitempty"`
	Seen  int64    `json:"seen,omitempty"` // the At the person saw last; the server sets it
}

// Item is one thing a matter keeps.
type Item struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Text string `json:"text"`           // one line
	Who  string `json:"who,omitempty"`  // who said it, or who it waits for
	Mine bool   `json:"mine,omitempty"` // the person said it
	At   int64  `json:"at,omitempty"`   // when it was said or noted
	Body string `json:"body,omitempty"` // all the words: a draft, a message
	URL  string `json:"url,omitempty"`
	Due  string `json:"due,omitempty"`  // a day in words, as the writer wants it read
	Done bool   `json:"done,omitempty"` // it is over; it stays to be found

	Ask *Question `json:"ask,omitempty"` // the words are a question with answers, for what waits for the person
	Do  string    `json:"do,omitempty"`  // it is no question: something to do by hand, in a few words

	Over bool `json:"over,omitempty"` // what it waited for is over, and nobody said if it is still needed

	Ticked bool `json:"ticked,omitempty"` // the person said that it is over; the server sets it
}

// The kinds of a Question.
const (
	AskChoose  = "choose"
	AskYesNo   = "yesno"
	AskApprove = "approve"
	AskSend    = "send" // the message in the body of the item goes out
)

// What a Question says about taking its answer back. Any other word, and none,
// means that nobody said it: that counts as not to be undone.
const (
	UndoYes = "yes"
	UndoNo  = "no"
)

// Question is what an item of a matter asks, in the parts a page can show. The
// writer of the file fills them: what is missing is shown as missing.
type Question struct {
	Kind    string   `json:"kind"`
	Q       string   `json:"q"`       // one question, short
	Options []Choice `json:"options"` // the recommended one first
	Because string   `json:"because,omitempty"`
	Undo    string   `json:"undo,omitempty"`
	Risk    string   `json:"risk,omitempty"`    // how it is undone, or what cannot be
	Measure string   `json:"measure,omitempty"` // what the values count, such as "orders a day"
	Need    float64  `json:"need,omitempty"`    // how much of it is needed
	To      string   `json:"to,omitempty"`      // who gets the message

	// What stands behind the question, for the one who wants to know.
	Changed string   `json:"changed,omitempty"`
	About   string   `json:"about,omitempty"`
	Unsure  string   `json:"unsure,omitempty"`
	History []string `json:"history,omitempty"`
}

// Choice is one answer to a Question.
type Choice struct {
	Label       string   `json:"label"`
	Then        string   `json:"then,omitempty"`  // what follows
	Reply       string   `json:"reply,omitempty"` // what is sent; without it the label
	Recommended bool     `json:"recommended,omitempty"`
	Value       *float64 `json:"value,omitempty"`
	Gain        string   `json:"gain,omitempty"`
	Lose        string   `json:"lose,omitempty"`
}

// Pin is something the person keeps in sight on a matter: an item as it was
// when it was pinned, or words of the person.
type Pin struct {
	ID     string `json:"id"`
	Matter string `json:"matter"`
	Item   string `json:"item,omitempty"` // the item it was taken from
	Text   string `json:"text"`
	Body   string `json:"body,omitempty"`
	URL    string `json:"url,omitempty"`
	At     int64  `json:"at"`
	Was    int64  `json:"was,omitempty"` // when the item was said or noted
}

// Waits reports whether an item waits for the person.
func (x *Item) Waits() bool { return !x.Done && (x.Kind == ItemYou || x.Kind == ItemDraft) }

// Chore reports an item that waits for the hands of the person and asks nothing.
func (x *Item) Chore() bool { return x.Waits() && x.Do != "" }

// Asks reports an item that is a question. A line that waits in plain words is
// one too: only its writer knows what it asks.
func (x *Item) Asks() bool {
	return x.Waits() && x.Do == "" && (x.Ask != nil || x.Kind == ItemYou)
}

// New reports whether the matter changed after the person saw it.
func (m *Matter) New() bool { return m.At > m.Seen }

// Last is the newest thing that was said or sent, or nil.
func (m *Matter) Last() (last *Item) {
	for i := range m.Items {
		if x := &m.Items[i]; (x.Kind == ItemSaid || x.Kind == ItemSent) && (last == nil || x.At > last.At) {
			last = x
		}
	}
	return last
}

// Holds reports whether a decision belongs to the matter.
func (m *Matter) Holds(a *Ask) bool {
	if a.Matter != "" {
		return a.Matter == m.ID
	}
	for _, s := range m.Match {
		if s == "" {
			continue
		}
		// "Shop" also holds what the cards call "Shop · Orders".
		if p := a.Project; strings.EqualFold(s, p) || len(p) > len(s)+len(part) && strings.EqualFold(s+part, p[:len(s)+len(part)]) || strings.HasPrefix(a.ID, s) {
			return true
		}
	}
	return false
}

// part stands between a project and what it is about in the name on a card.
const part = " · "
