// Package card reads the decision cards a first mate writes: a question in
// plain words, two or three choices, and a picture of what each one changes.
// The files are untrusted, like every record.
package card

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/words"
)

// Context is what the person has to know to decide without asking back. Each
// part is one or more full sentences.
type Context struct {
	About   string `json:"about,omitempty"`   // what the thing is, how it is today, one example
	Needs   string `json:"needs,omitempty"`   // why the person and not the agent
	Wait    string `json:"wait,omitempty"`    // what happens without a decision
	Because string `json:"because,omitempty"` // why the recommended choice is
	Unsure  string `json:"unsure,omitempty"`  // what was not checked
}

// Effect is what follows from one choice.
type Effect struct {
	Does string `json:"does,omitempty"` // what happens right after it, and who does it
	Gain string `json:"gain,omitempty"`
	Lose string `json:"lose,omitempty"`
	Undo string `json:"undo,omitempty"` // whether it can be changed back
}

// Card is one decision in plain words. Every part but the id may be missing.
type Card struct {
	ID       string
	Project  string // what the decision is about
	Topic    string // two or three words that name it
	Question string
	Why      string
	Options  []Option
	Link     words.Link
	Pic      *Pic
	Now      []string // how it works today, step by step
	Facts    []string // what the choices are compared by, at most three: cost, time, risk
	Context
}

// Option is one choice.
type Option struct {
	Label, Why, Reply string
	Recommended       bool
	Flow              []string // how it works with this choice
	End               *End     // what comes of it
	Facts             []string // one value for each fact of the card
	Effect
}

const (
	maxFile  = 64 << 10
	maxCards = 500
	most     = 9 // options: the keys 1 to 9
)

// Parse reads one file. A picture or a flow that is not sound is left out and
// named in the second result; every other mistake makes the card unusable.
func Parse(b []byte) (c Card, picture, err error) {
	var r struct {
		ID       string `json:"id"`
		Project  string `json:"project"`
		Topic    string `json:"topic"`
		Question string `json:"question"`
		Why      string `json:"why"`
		Options  []struct {
			Label       string          `json:"label"`
			Why         string          `json:"why"`
			Reply       string          `json:"reply"`
			Recommended bool            `json:"recommended"`
			Flow        json.RawMessage `json:"flow"`
			End         json.RawMessage `json:"end"`
			Facts       json.RawMessage `json:"facts"`
			Effect
		} `json:"options"`
		Context
		Now   json.RawMessage `json:"now"`
		Facts json.RawMessage `json:"facts"`
		Link  string          `json:"link"`
		Pic   json.RawMessage `json:"pic"`
	}
	if len(b) > maxFile {
		return c, nil, fmt.Errorf("the file is larger than %d KB", maxFile>>10)
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return c, nil, err
	}
	if c.ID = r.ID; c.ID == "" {
		return c, nil, errors.New("id is missing: use asks[].id of quarterdeck --json")
	}
	c.Project, c.Topic = short(r.Project, 40), short(r.Topic, 60)
	c.Question, c.Why = short(r.Question, 400), short(r.Why, 1200)
	c.Context = Context{short(r.About, 1000), short(r.Needs, 600), short(r.Wait, 600), short(r.Because, 600), short(r.Unsure, 600)}
	if len(r.Options) > most {
		return c, nil, fmt.Errorf("%d options, the keys go to %d", len(r.Options), most)
	}
	var steps, ends, values []json.RawMessage
	for i, o := range r.Options {
		steps, ends, values = append(steps, o.Flow), append(ends, o.End), append(values, o.Facts)
		x := Option{Label: short(o.Label, 80), Why: short(o.Why, 400), Reply: short(o.Reply, 2000), Recommended: o.Recommended,
			Effect: Effect{short(o.Does, 600), short(o.Gain, 200), short(o.Lose, 200), short(o.Undo, 200)}}
		if x.Label == "" {
			return c, nil, fmt.Errorf("option %d has no label", i+1)
		}
		if x.Reply == "" {
			x.Reply = x.Label
		}
		c.Options = append(c.Options, x)
	}
	if r.Link != "" {
		l, ok := words.SafeLink(r.Link)
		if !ok {
			return c, nil, errors.New("link must be a full http or https address")
		}
		c.Link = l
	}
	if len(r.Pic) > 0 && string(r.Pic) != "null" {
		c.Pic, picture = parsePic(r.Pic, len(c.Options))
	}
	picture = errors.Join(picture, c.flows(r.Now, steps, ends), c.facts(r.Facts, values))
	return c, picture, nil
}

const mostFacts = 3

// facts puts the small table on a card: the names on the card, one value for
// each of them on every option. A table with a hole is left out as a whole.
func (c *Card) facts(names json.RawMessage, values []json.RawMessage) error {
	read := func(b json.RawMessage, what string) ([]string, error) {
		if len(b) == 0 || string(b) == "null" {
			return nil, nil
		}
		var in []string
		if json.Unmarshal(b, &in) != nil {
			return nil, fmt.Errorf("%s must be a list of short texts", what)
		}
		for i, s := range in {
			if in[i] = short(s, 24); in[i] == "" {
				return nil, fmt.Errorf("fact %d of %s is empty", i+1, what)
			}
		}
		return in, nil
	}
	head, err := read(names, "facts")
	if err == nil && len(head) > mostFacts {
		err = fmt.Errorf("%d facts, at most %d are possible", len(head), mostFacts)
	}
	rows := make([][]string, len(c.Options))
	for i := range c.Options {
		if err != nil {
			break
		}
		if rows[i], err = read(values[i], fmt.Sprintf("the facts of option %d", i+1)); err == nil && len(rows[i]) != len(head) {
			err = fmt.Errorf("option %d has %d facts, the card names %d", i+1, len(rows[i]), len(head))
		}
	}
	if err != nil {
		return fmt.Errorf("facts: %w", err)
	}
	if len(head) == 0 {
		return nil
	}
	c.Facts = head
	for i := range c.Options {
		c.Options[i].Facts = rows[i]
	}
	return nil
}

func short(s string, n int) string { return cell.Cut(cell.Clean(s), n) }

// The guide: what still reads at one glance, on a phone too.
const (
	guideQuestion = 110 // two rows
	guideWhy      = 160
	guideProject  = 20
	guideTopic    = 28
	guideSentence = 160
	guideEffect   = 90
	guideLabel    = 40
	guideDetail   = 48
	guideSmall    = 12
	guideSay      = 32
	guideStep     = 16
	guideEnd      = 22
	guideFact     = 12
)

// Check says in one line what is wrong with a file, "" when it is fine.
func Check(b []byte) string { return check(b, true) }

// CheckRow is Check for a row of the work file. A small question needs no lanes
// to compare, so a row without them is fine.
func CheckRow(b []byte) string { return check(b, false) }

func check(b []byte, lanes bool) string {
	c, picture, err := Parse(b)
	if err != nil {
		return err.Error()
	}
	var out []string
	long := func(what, s string, n int) {
		if w := cell.Width(s); w > n {
			out = append(out, fmt.Sprintf("%s has %d characters, at most %d", what, w, n))
		}
	}
	if picture != nil {
		out = append(out, strings.ReplaceAll(picture.Error(), "\n", "; "))
	}
	if c.Question == "" {
		out = append(out, "question is missing")
	}
	if c.Project == "" {
		out = append(out, "project is missing: the person sees first what a decision is about")
	}
	long("project", c.Project, guideProject)
	long("topic", c.Topic, guideTopic)
	long("question", c.Question, guideQuestion)
	long("why", c.Why, guideWhy)
	need := func(what, s string) {
		if s == "" && len(c.Options) > 1 {
			out = append(out, what+" is missing: without it the person has to ask back")
		}
	}
	said := func(what, s string, most int) {
		list := sentences(s)
		if most > 0 && len(list) > most {
			out = append(out, fmt.Sprintf("%s has %d sentences, at most %d", what, len(list), most))
		}
		for _, x := range list {
			long("a sentence of "+what, x, guideSentence)
		}
	}
	need("about", c.About)
	need("wait", c.Wait)
	said("about", c.About, 4)
	said("needs", c.Needs, 2)
	said("wait", c.Wait, 0)
	said("because", c.Because, 2)
	said("unsure", c.Unsure, 0)
	if n := len(c.Options); n < 2 || n > 3 {
		out = append(out, fmt.Sprintf("%d options, 2 or 3 are best", n))
	}
	rec := 0
	for i, o := range c.Options {
		long(fmt.Sprintf("label of option %d", i+1), o.Label, guideLabel)
		long(fmt.Sprintf("why of option %d", i+1), o.Why, guideDetail)
		if o.Recommended {
			if rec++; rec == 1 {
				need("because", c.Because)
			}
		}
		of := fmt.Sprintf(" of option %d", i+1)
		need("gain"+of, o.Gain)
		need("lose"+of, o.Lose)
		said("does"+of, o.Does, 0)
		long("gain"+of, o.Gain, guideEffect)
		long("lose"+of, o.Lose, guideEffect)
		long("undo"+of, o.Undo, guideEffect)
	}
	if rec > 1 {
		out = append(out, "more than one option is recommended")
	}
	flows := false
	for i, s := range c.Now {
		long(fmt.Sprintf("step %d of now", i+1), s, guideStep)
	}
	for i, o := range c.Options {
		flows = flows || o.Flow != nil
		for k, s := range o.Flow {
			long(fmt.Sprintf("step %d of option %d", k+1, i+1), s, guideStep)
		}
		if o.End != nil {
			long(fmt.Sprintf("end of option %d", i+1), o.End.Text, guideEnd)
		}
		for k, s := range o.Facts {
			long(fmt.Sprintf("fact %d of option %d", k+1, i+1), s, guideFact)
		}
	}
	for i, s := range c.Facts {
		long(fmt.Sprintf("fact %d", i+1), s, guideFact)
	}
	if lanes && picture == nil && len(c.Options) > 1 && !flows {
		out = append(out, `no option has a flow: give each 2 to 5 short steps, "flow": ["step", "step"], so the person can compare them`)
	}
	if p := c.Pic; p != nil {
		p.check(long, func(s string) { out = append(out, "pic: "+s) })
	}
	return strings.Join(out, "; ")
}

// sentences cuts a text where a sentence ends: a sign and a space after it, so
// a number or the name of a file is not cut.
func sentences(s string) (out []string) {
	for s = strings.TrimSpace(s); s != ""; {
		end := len(s)
		for i := range len(s) - 1 {
			if strings.IndexByte(".?!", s[i]) >= 0 && s[i+1] == ' ' {
				end = i + 1
				break
			}
		}
		out, s = append(out, s[:end]), strings.TrimSpace(s[end:])
	}
	return out
}

func (p *Pic) check(long func(string, string, int), say func(string)) {
	label := 12 // of one box: three wide ones, or four narrow ones
	switch {
	case p.Kind == "bars":
		label = 8
		if len(p.Rows) > 4 {
			say("more than 4 bars")
		}
		for _, r := range p.Rows {
			long("pic: "+r.ID, r.Label, label)
		}
	case p.Kind == "time":
		if len(p.Nodes) > 4 {
			label = 10
		}
		if len(p.Nodes) > 5 {
			say("more than 5 points")
		}
	default:
		if len(p.Nodes) > 3 {
			label = 8
		}
		if len(p.Nodes) > 4 {
			say("more than 4 boxes")
		}
	}
	for _, n := range p.Nodes {
		long("pic: "+n.ID, n.Label, label)
		long("pic: small words of "+n.ID, n.Sub, guideSmall)
	}
	total := map[string]bool{}
	for i, c := range p.Choices {
		long(fmt.Sprintf("pic: say of choice %d", i+1), c.Say, guideSay)
		if len(c.Add) > 1 {
			say(fmt.Sprintf("choice %d adds more than one part", i+1))
		}
		for _, a := range c.Add {
			total[a.ID] = true
			long("pic: "+a.ID, a.Label, 12)
			long("pic: small words of "+a.ID, a.Sub, guideSmall)
		}
		for id, s := range c.Set {
			long("pic: small words of "+id, s, guideSmall)
		}
	}
	if len(p.Nodes)+len(total) > 6 {
		say("more than 6 parts with what the choices add")
	}
}

// Folder keeps the cards of a folder in memory. It reads a file again only
// when it changed. It is not safe for two callers at once.
type Folder struct {
	Path  string
	known map[string]kept
	cards map[string]Card
}

type kept struct {
	size int64
	at   time.Time
	card *Card // nil: not usable
}

// Read returns the cards by the id of their decision, and whether they
// changed. A file that cannot be used is skipped and counted.
func (f *Folder) Read() (cards map[string]Card, bad int, changed bool, err error) {
	root, err := os.OpenRoot(f.Path)
	if err != nil {
		return f.cards, 0, false, err
	}
	defer root.Close()
	d, err := root.OpenFile(".", os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return f.cards, 0, false, err
	}
	list, err := d.ReadDir(4 * maxCards)
	d.Close()
	if err != nil && err != io.EOF {
		return f.cards, 0, false, err
	}
	next := map[string]kept{}
	for _, e := range list {
		name := e.Name()
		if !strings.EqualFold(filepath.Ext(name), ".json") || strings.HasPrefix(name, ".") || len(next) >= maxCards {
			continue
		}
		fi, err := root.Stat(name)
		if err != nil || !fi.Mode().IsRegular() {
			continue
		}
		k, ok := f.known[name]
		if !ok || k.size != fi.Size() || !k.at.Equal(fi.ModTime()) {
			changed = true
			k = kept{size: fi.Size(), at: fi.ModTime()}
			if b, err := small(root, name); err == nil {
				if c, _, err := Parse(b); err == nil {
					k.card = &c
				}
			}
		}
		next[name] = k
	}
	if changed = changed || len(next) != len(f.known); changed || f.cards == nil {
		f.known, f.cards = next, map[string]Card{}
		at := map[string]time.Time{}
		for _, name := range slices.Sorted(maps.Keys(next)) {
			k := next[name]
			// Two files for one decision: the newer one is meant.
			if k.card != nil && !k.at.Before(at[k.card.ID]) {
				f.cards[k.card.ID], at[k.card.ID] = *k.card, k.at
			}
		}
	}
	for _, k := range f.known {
		if k.card == nil {
			bad++
		}
	}
	return f.cards, bad, changed, nil
}

func small(root *os.Root, name string) ([]byte, error) {
	f, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() {
		return nil, fs.ErrInvalid
	}
	return io.ReadAll(io.LimitReader(f, maxFile+1))
}
