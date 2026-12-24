// Package records reads decision records: the text an agent writes when it
// needs a person. It finds the question, the options and the recommendation,
// and leaves a field empty when the text does not say it.
package records

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Huy-Hieuu/quarterdeck/internal/words"
)

// Option is one answer the record itself offers.
type Option struct {
	Label  string `json:"label"`
	Detail string `json:"detail,omitempty"`
	Reply  string `json:"reply"` // the exact short reply to send back
	Rec    bool   `json:"rec,omitempty"`
	Input  bool   `json:"input,omitempty"` // the reply needs a value from the person
}

// Record is a parsed decision.
type Record struct {
	Question  string
	Asks      bool   // it is a question, and not only its first sentence
	About     string // what the decision is about
	Waits     string // what stands still until the answer
	Recommend string
	Options   []Option
	Links     []words.Link
	Path      string // a local report the record points at
	Minutes   int
	Due       string
	Settled   bool // done, a duplicate, or already stopped by the reader
	Cut       bool
}

var fieldRe = regexp.MustCompile(`(?i)(?:^|[\s.])(question|about|waits|while it waits|waiting|recommend(?:ed|ation)?|answer|short answer|options|links?|due|deadline|minutes|asked|proof(?: \([^)]*\))?):\s`)

var fieldName = map[string]string{
	"question": "question", "asked": "question",
	"about": "about",
	"waits": "waits", "while it waits": "waits", "waiting": "waits",
	"recommend": "recommend", "recommended": "recommend", "recommendation": "recommend",
	"answer": "answer", "short answer": "answer",
	"options": "options",
	"link":    "link", "links": "link",
	"due": "due", "deadline": "due",
	"minutes": "minutes",
}

var (
	settledRe = regexp.MustCompile(`^(PROVEN DONE|DUPLICATE of \S+)\b`)
	stoppedRe = regexp.MustCompile(`(?i)^(?:\(\w+\) )?(?:\w+ ){0,3}(?:stopped|parked|deferred|cancell?ed) (?:per|by) \w`)
)

// Parse reads one record text.
func Parse(text string) Record {
	text = strings.TrimSpace(text)
	fields, head := split(text)
	plain := words.Plain(text)
	r := Record{Links: plain.Links, Cut: plain.Cut, Settled: settledRe.MatchString(text) || stoppedRe.MatchString(text)}

	if q := fields["question"]; q != "" {
		r.Question = words.Capital(clean(q))
	} else {
		r.Question = words.Capital(question(head, plain))
	}
	r.Asks = fields["question"] != "" || strings.HasSuffix(r.Question, "?")
	r.About = words.Capital(clean(fields["about"]))
	r.Waits = words.Capital(clean(fields["waits"]))
	r.Recommend = words.Capital(clean(fields["recommend"]))
	if r.Path = localPath(fields["link"]); r.Path == "" {
		r.Path = reportRe.FindString(text)
	}
	r.Due = strings.TrimSpace(fields["due"])
	for _, c := range fields["minutes"] {
		if c < '0' || c > '9' {
			break
		}
		r.Minutes = r.Minutes*10 + int(c-'0')
	}
	if r.Settled {
		return r
	}
	switch {
	case fields["answer"] != "":
		r.Options = answers(fields["answer"], r.Recommend)
	case fields["options"] != "":
		r.Options = listed(fields["options"], r.Recommend, r.Cut)
	default:
		r.Options = listed(text, r.Recommend, r.Cut)
	}
	return r
}

// split cuts a record into its labelled fields. head is the text before them.
func split(text string) (fields map[string]string, head string) {
	fields = map[string]string{}
	ms := fieldRe.FindAllStringSubmatchIndex(text, -1)
	ms = slices.DeleteFunc(ms, func(m []int) bool { // "(a) recommended: ..." is an option, not a field
		return strings.HasSuffix(strings.TrimSpace(text[:m[2]]), ")") && strings.HasPrefix(text[m[2]:], "rec")
	})
	head = text
	for i, m := range ms {
		end := len(text)
		if i+1 < len(ms) {
			end = ms[i+1][2]
		}
		if i == 0 {
			head = text[:m[2]]
		}
		label := strings.ToLower(text[m[2]:m[3]])
		name := fieldName[label]
		if name == "" {
			continue // a proof is on the raw text, not on the card
		}
		if _, dup := fields[name]; !dup {
			fields[name] = strings.TrimSpace(text[m[1]:end])
		}
	}
	return fields, head
}

var needRe = regexp.MustCompile(`\bNeeds?(?: [\w.]+)?: ([^;]+)`)

// question picks the sentence that asks, then what is needed, then the first
// complete sentence. It never writes a question of its own.
func question(head string, plain words.Sentence) string {
	for _, part := range strings.SplitAfter(head, "? ") {
		if part = strings.TrimSpace(part); strings.HasSuffix(part, "?") {
			if i := strings.LastIndex(strings.TrimSuffix(part, "?"), ". "); i >= 0 {
				part = part[i+2:]
			}
			if q := clean(part); utf8.RuneCountInString(q) <= 220 {
				return q
			}
		}
	}
	if m := needRe.FindStringSubmatch(head); m != nil {
		if s := words.Plain(m[1]).Text; s != "" {
			return s
		}
	}
	return plain.Text
}

func clean(s string) string {
	s = words.StripNoise(s)
	if strings.HasSuffix(s, ".") {
		s = strings.TrimSuffix(s, ".")
		if strings.Contains(s, ". ") || strings.Contains(s, "? ") {
			s += "."
		}
	}
	return s
}

var (
	quotedRe = regexp.MustCompile(`(?:'([^']+)'|"([^"]+)")(\s+and (?:a|an|the|your) [\w ]*\w)?(?:\s*\(([^)]*)\))?`)
	blankRe  = regexp.MustCompile(`\.\.\.|…|<[^>]*>?`)
)

// answers reads an ANSWER field: quoted replies with their consequence, or
// replies split by a slash.
func answers(text, rec string) []Option {
	var out []Option
	for _, m := range quotedRe.FindAllStringSubmatchIndex(text, -1) {
		get := func(i int) string {
			if m[i] < 0 {
				return ""
			}
			return text[m[i]:m[i+1]]
		}
		o := Option{Reply: get(2) + get(4), Detail: clean(get(8))}
		if get(6) != "" || strings.HasSuffix(o.Reply, ": ...") || strings.Contains(o.Reply, "<") {
			o.Input = true
			o.Reply = blankRe.ReplaceAllString(o.Reply, "")
		}
		o.Reply = strings.Trim(o.Reply, " ,.:")
		if o.Reply != "" {
			out = append(out, o)
		}
	}
	if len(out) == 0 && !strings.ContainsAny(text, `'"`) {
		text = strings.TrimSuffix(strings.TrimSpace(text), ".")
		for _, p := range strings.Split(text, " / ") {
			if p = strings.TrimSpace(p); p != "" && len(p) <= 80 {
				out = append(out, Option{Reply: p})
			}
		}
	}
	if len(out) == 1 && rec != "" && !strings.Contains(text, " or ") {
		out[0].Rec = true // one way to say yes, and the record recommends it
	}
	return finish(out, rec)
}

// finish sets the labels and marks the recommended option.
func finish(opts []Option, rec string) []Option {
	recommended := -1
	for i, o := range opts {
		rest, match := words.CutFoldPrefix(rec, o.Reply)
		if o.Rec || o.Reply != "" && match && !startsWithLetter(rest) {
			recommended = i
			break
		}
	}
	for i := range opts {
		o := &opts[i]
		o.Rec = i == recommended
		if len(o.Reply) > 2 {
			o.Label = words.Tidy(o.Reply)
			continue
		}
		// A bare letter says nothing on a card: show what it stands for.
		text := strings.Trim(o.Detail, "'")
		if text == "" && o.Rec {
			text = rec
			if rest, ok := words.CutFoldPrefix(rec, o.Reply); ok && !startsWithLetter(rest) {
				text = strings.TrimLeft(rest, " :,")
			}
		}
		if text == "" {
			o.Label = o.Reply
			continue
		}
		o.Label, o.Detail = clause(text)
	}
	return opts
}

func startsWithLetter(s string) bool {
	return s != "" && (s[0] >= 'a' && s[0] <= 'z' || s[0] >= '0' && s[0] <= '9')
}

// clause splits a text in a short head and the rest.
func clause(s string) (head, rest string) {
	s = strings.TrimSpace(s)
	for _, sep := range []string{"; ", ". ", ": ", ", then ", ", "} {
		if i := strings.Index(s, sep); i >= 8 && len(s) > 60 {
			return words.Tidy(s[:i]), words.Tidy(s[i+len(sep):])
		}
	}
	return words.Tidy(s), ""
}

var (
	itemRe = regexp.MustCompile(`(?:^|[\s:;,])(?:\(([a-d])\)|\(([a-d]),? rec(?:ommended)?\)|([A-D]) \((rec|recommended|suggested)\):?|([a-d]) - |([A-D])[:)] )|(?:^|[:;.] )([A-D]) `)
	recRe  = regexp.MustCompile(`(?i)^\s*(?:\[?\(?(?:rec(?:ommended)?|suggested)\b\)?\]?:?)\s*|\s*[\[(]rec(?:ommended)?[\])]`)
)

// listed reads options written as a list: "(a) ...; (b) ...", "a - ...; b - ..."
// or "A (rec) ...; B ...". They must start at the first letter and be in order.
func listed(text, rec string, cut bool) []Option {
	ms := itemRe.FindAllStringSubmatchIndex(text, -1)
	var out []Option
	var ends []int
	want := byte('a')
	for _, m := range ms {
		letter, marked := "", false
		for g := 1; g <= 7; g++ {
			if m[2*g] < 0 {
				continue
			}
			if g == 4 {
				marked = true
				continue
			}
			letter = text[m[2*g]:m[2*g+1]]
			marked = marked || g == 2
		}
		if letter == "" || strings.ToLower(letter)[0] != want {
			continue
		}
		want++
		if len(ends) > 0 {
			ends[len(ends)-1] = m[0]
		}
		ends = append(ends, len(text))
		out = append(out, Option{Reply: letter, Rec: marked, Detail: text[m[1]:]})
	}
	if len(out) < 2 {
		return slashed(text, rec)
	}
	for i := range out {
		body := out[i].Detail[:len(out[i].Detail)-(len(text)-ends[i])]
		if i == len(out)-1 {
			// The last option ends with its sentence.
			if j := strings.Index(body, ". "); j > 0 {
				body = body[:j]
			}
		}
		if recRe.MatchString(body) {
			out[i].Rec = true
			body = recRe.ReplaceAllString(body, "")
		}
		out[i].Detail = strings.Trim(clean(body), " ;,.")
	}
	last := strings.TrimSpace(text)
	if cut || !strings.ContainsAny(last[len(last)-1:], ".?!)") && !strings.Contains(out[len(out)-1].Detail, " ") {
		out = out[:len(out)-1] // the last one is not complete, so it is not offered
	}
	for _, o := range out {
		if o.Detail == "" || len(o.Detail) > 400 {
			return nil
		}
	}
	return finish(out, rec)
}

// slashed reads "yes (start now) / later / no".
func slashed(text, rec string) []Option {
	text, _, _ = strings.Cut(text, ". ")
	parts := strings.Split(strings.TrimSuffix(strings.TrimSpace(text), "."), " / ")
	if len(parts) < 2 || len(text) > 200 {
		return nil
	}
	var out []Option
	for _, p := range parts {
		p = strings.TrimSpace(p)
		reply, detail, _ := strings.Cut(p, " (")
		if reply == "" || len(reply) > 40 {
			return nil
		}
		out = append(out, Option{Reply: reply, Detail: strings.TrimSuffix(detail, ")")})
	}
	return finish(out, rec)
}

// reportRe finds a report named inside a sentence.
var reportRe = regexp.MustCompile(`(?:/[\w.-]+)*\bdata/[\w./-]+\.(?:md|txt)\b`)

// localPath returns the first token of a LINK field when it is a file path.
func localPath(s string) string {
	for _, f := range strings.Fields(s) {
		f = strings.TrimRight(f, ",.;")
		if strings.Contains(f, "://") {
			continue
		}
		if strings.HasSuffix(f, ".md") || strings.HasSuffix(f, ".html") || strings.HasSuffix(f, ".txt") {
			return f
		}
	}
	return ""
}
