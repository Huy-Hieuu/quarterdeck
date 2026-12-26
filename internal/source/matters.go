package source

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/words"
)

// What a matters file may hold. More than this is cut and counted, not
// refused.
const (
	maxMatters = 200
	maxItems   = 400
	maxWords   = 400  // runes of a title, a sentence, one line of an item
	maxBody    = 8000 // runes of all the words of an item
)

// stamp is a time in a matters file: seconds since 1970, or RFC 3339 words.
// A time that cannot be read is no time: one odd date must not cost the file.
type stamp int64

// lastStamp is the year 3000: what says more is not a time in seconds.
const lastStamp = 32503680000

func (s *stamp) UnmarshalJSON(b []byte) error {
	*s = 0
	if n, err := strconv.ParseFloat(string(b), 64); err == nil { // also 1798096380.5
		if n > 0 && n < lastStamp {
			*s = stamp(n)
		}
		return nil
	}
	var text string
	if json.Unmarshal(b, &text) != nil {
		return nil
	}
	if t, err := time.Parse(time.RFC3339, text); err == nil && t.Unix() > 0 && t.Unix() < lastStamp {
		*s = stamp(t.Unix())
	} else if n, err := strconv.ParseFloat(strings.TrimSpace(text), 64); err == nil && n > 0 && n < lastStamp { // "1798096380"
		*s = stamp(n)
	}
	return nil
}

type matterFile struct {
	Matters []struct {
		model.Matter
		At    stamp `json:"at"`
		Items []struct {
			model.Item
			At  stamp           `json:"at"`
			Ask json.RawMessage `json:"ask"` // read apart: one odd question must not cost the file
		} `json:"items"`
	} `json:"matters"`
}

// MattersFrom runs a command that prints a matters file.
func MattersFrom(ctx context.Context, argv []string, timeout time.Duration) ([]model.Matter, int, error) {
	b, err := Run(ctx, argv, "", timeout, maxFile)
	if err != nil {
		return nil, 0, err
	}
	return Matters(b)
}

// Matters reads a matters file. bad counts the matters and items it left out:
// they have no id or no words, or they are more than a matter may hold.
//
// A writer that failed politely is a failed read: valid JSON without the list
// (an error object, a mistyped key, null), or a list of which nothing can be
// used. What was read before must stay on the screen then. Only an empty list
// says that there are no matters.
func Matters(b []byte) (list []model.Matter, bad int, err error) {
	var f matterFile
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, 0, errors.New("not readable: " + err.Error())
	}
	if f.Matters == nil {
		return nil, 0, errors.New(`no "matters" list in it`)
	}
	seen := map[string]bool{}
	for _, in := range f.Matters {
		m := in.Matter
		m.ID, m.Title = cell.Clean(m.ID), oneLine(m.Title)
		if m.ID == "" || m.ID == "*" || m.ID == "~" || m.Title == "" || seen[m.ID] || len(list) == maxMatters { // the two signs name pages of quarterdeck
			bad++
			continue
		}
		seen[m.ID] = true
		m.At, m.Seen = int64(in.At), 0
		m.Group, m.With, m.Now, m.Next = oneLine(m.Group), oneLine(m.With), oneLine(m.Now), oneLine(m.Next)
		m.Match = slices.DeleteFunc(m.Match, func(s string) bool { return strings.TrimSpace(s) == "" })
		m.Items = nil
		ids := map[string]bool{}
		for _, raw := range in.Items {
			x := raw.Item
			x.At = int64(raw.At)
			asks := len(raw.Ask) > 0 && string(raw.Ask) != "null"
			if q := new(model.Question); asks && json.Unmarshal(raw.Ask, q) == nil {
				x.Ask = q
			}
			if !item(&x) || ids[x.ID] {
				bad++
				continue
			}
			if asks && x.Ask == nil && x.Waits() { // its words stay, as a line without answers
				bad++
			}
			ids[x.ID] = true
			m.Items = append(m.Items, x)
			m.At = max(m.At, x.At)
		}
		if n := len(m.Items) - maxItems; n > 0 {
			m.Items, bad = most(m.Items, maxItems), bad+n
		}
		list = append(list, m)
	}
	if len(list) == 0 && bad > 0 {
		return nil, bad, errors.New("no matter in it has an id and a title")
	}
	return list, bad, nil
}

// most keeps the n items that are worth the most, in the order they came:
// what is over goes first, what waits for the person last, and of two alike
// the older one.
func most(items []model.Item, n int) []model.Item {
	worth := func(x *model.Item) int {
		switch {
		case x.Done:
			return 0
		case x.Waits():
			return 2
		}
		return 1
	}
	order := make([]int, len(items))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		x, y := &items[a], &items[b]
		return cmp.Or(cmp.Compare(worth(y), worth(x)), cmp.Compare(y.At, x.At))
	})
	keep := order[:n]
	slices.Sort(keep)
	out := make([]model.Item, 0, n)
	for _, i := range keep {
		out = append(out, items[i])
	}
	return out
}

// item makes one item fit to be shown and reports whether it says anything.
func item(x *model.Item) bool {
	x.ID, x.Text, x.Who, x.Due, x.Ticked = cell.Clean(x.ID), oneLine(x.Text), oneLine(x.Who), oneLine(x.Due), false
	x.Body = body(x.Body)
	switch x.Kind {
	case model.ItemSaid, model.ItemSent, model.ItemDraft, model.ItemYou, model.ItemOthers, model.ItemDecided, model.ItemDate, model.ItemLink:
	default:
		x.Kind = model.ItemNote // a kind this version does not know is still worth reading
	}
	if x.URL != "" {
		safe, ok := words.SafeLink(x.URL)
		if x.URL = safe.URL; !ok {
			x.URL = ""
		}
	}
	if x.Text == "" {
		x.Text = x.URL
	}
	x.Do = oneLine(x.Do)
	if x.Ask != nil && (!x.Waits() || !question(x.Ask, x.Body)) {
		x.Ask = nil
	}
	if x.Ask != nil || x.Kind != model.ItemYou {
		x.Do = ""
	}
	if x.Text == "" && x.Ask != nil {
		x.Text = x.Ask.Q
	}
	if x.Text == "" {
		x.Text = x.Do
	}
	return x.ID != "" && x.Text != ""
}

// maxChoices is how many answers have a digit.
const maxChoices = 9

// question makes the parts of a question fit to be shown, and reports whether
// a person can answer it. Nothing is guessed: two that are recommended are
// none, a number without the others is none, and a message nobody can read is
// not one to send.
func question(q *model.Question, message string) bool {
	q.Q, q.Because, q.Risk, q.Measure, q.To = oneLine(q.Q), oneLine(q.Because), oneLine(q.Risk), oneLine(q.Measure), oneLine(q.To)
	q.Changed, q.About, q.Unsure = oneLine(q.Changed), oneLine(q.About), oneLine(q.Unsure)
	history := q.History
	q.History = nil
	for _, s := range history[:min(len(history), maxItems)] {
		if s = oneLine(s); s != "" {
			q.History = append(q.History, s)
		}
	}
	switch q.Kind {
	case model.AskChoose, model.AskYesNo, model.AskApprove, model.AskSend:
	default:
		q.Kind = model.AskChoose
	}
	if q.Undo != model.UndoYes && q.Undo != model.UndoNo {
		q.Undo = ""
	}
	if q.Q == "" || len(q.Options) == 0 || len(q.Options) > maxChoices || q.Kind == model.AskSend && message == "" {
		return false
	}
	first, best, counted := -1, 0, q.Need > 0 && q.Measure != ""
	replies := map[string]bool{}
	for i := range q.Options {
		o := &q.Options[i]
		o.Label, o.Then, o.Reply, o.Gain, o.Lose = oneLine(o.Label), oneLine(o.Then), body(o.Reply), oneLine(o.Gain), oneLine(o.Lose)
		if o.Reply == "" {
			o.Reply = o.Label
		}
		if o.Label == "" || replies[o.Reply] { // two answers that say the same cannot be told apart
			return false
		}
		replies[o.Reply] = true
		if o.Recommended {
			best++
			first = i
		}
		counted = counted && o.Value != nil && *o.Value >= 0
	}
	if best > 1 {
		first = -1
	}
	for i := range q.Options {
		q.Options[i].Recommended = i == first
		if !counted {
			q.Options[i].Value = nil
		}
	}
	if first > 0 { // its digit is always the 1
		o := q.Options[first]
		q.Options = slices.Insert(slices.Delete(q.Options, first, first+1), 0, o)
	}
	if first < 0 {
		q.Because = ""
	}
	if !counted {
		q.Need, q.Measure = 0, ""
	}
	return true
}

func oneLine(s string) string {
	s = cell.Clean(s)
	if utf8.RuneCountInString(s) > maxWords {
		s = string([]rune(s)[:maxWords-1]) + "…"
	}
	return s
}

// body keeps the lines of a long text and nothing a terminal could act on.
func body(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case r == '\n':
			return r
		case r == '\t':
			return ' '
		case unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == utf8.RuneError: // also what turns the reading order
			return -1
		}
		return r
	}, strings.ReplaceAll(s, "\r\n", "\n"))
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > maxBody {
		s = string([]rune(s)[:maxBody-1]) + "…"
	}
	return s
}
