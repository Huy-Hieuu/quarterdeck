package words

import (
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Sentence is what the screen shows for one raw text.
type Sentence struct {
	Text  string // first complete useful sentence, "" when nothing is usable
	Note  string // a sentence with NOTE or NOT, kept because it warns
	Links []Link
	Cut   bool // the raw text stops in the middle
}

// Link is an http or https address found in the text.
type Link struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

var (
	urlRe  = regexp.MustCompile(`https?://[^\s<>"'` + "`" + `]+`)
	hashRe = regexp.MustCompile(`\b[0-9a-f]{7,40}\b`)

	// Words that mean something to the agent's own bookkeeping only.
	noiseRe = regexp.MustCompile(`(?i)\((?:via-helper|firstmate)\)|\bcorr=\S*|\brefs/\S+|,?\s*\b(?:at |of )?(?:patch set|PS) ?\d+\b|\s*\(\s*,?\s*\)`)

	// Whole clauses that carry no news.
	deadClauseRe = regexp.MustCompile(`(?i)^(?:` + strings.Join([]string{
		`relaunch\w*( \w+)*`,
		`relaunched after [\w ]+`,
		`(state |relaunch )?reconciled`,
		`nothing repeated`,
		`no actions? repeated`,
		`worktree (is )?clean.*`,
		`inbox (is )?empty`,
		`(state reconciled )?\(?worktree clean`,
		`no outward (action|step) taken`,
		`[\w. ]*\b(ssh|dns|https?|network|api|vpn)\b[\w./ ]* (timed out|timeout|failed|fails|unreachable|not resolvable)[\w ]*`,
		`\w+ (is )?unreachable[\w ]*(\([^)]*\))?`,
		`started`, `ok`, `ready`, `done`, `understood`, `received`, `acknowledged`, `on it`,
	}, "|") + `)\.?$`)

	sentenceEnd = regexp.MustCompile(`[.!?]["')\]]*\s+`)
	noteRe      = regexp.MustCompile(`\bNOTE\b|\bNOT\b`)
	isoRe       = regexp.MustCompile(`\b\d{4}-\d\d-\d\dT\d\d:\d\d(?::\d\d)?Z`)
	spaceRe     = regexp.MustCompile(`\s+`)
	beforePunct = regexp.MustCompile(`\s+([,.;:!?])`)
)

// maxSentence is where a sentence is shortened at its next clause.
const maxSentence = 150

// Plain applies the rules to one raw text.
func Plain(text string) Sentence {
	var s Sentence
	s.Cut = looksCut(text)
	text = urlRe.ReplaceAllStringFunc(text, func(u string) string {
		tail := ""
		for u != "" && strings.ContainsRune(".,;:)]", rune(u[len(u)-1])) {
			tail = u[len(u)-1:] + tail
			u = u[:len(u)-1]
		}
		l, ok := SafeLink(u)
		if !ok {
			return tail
		}
		seen := false
		for _, x := range s.Links {
			seen = seen || x.URL == l.URL
		}
		if !seen {
			s.Links = append(s.Links, l)
		}
		return l.Label + tail
	})
	text = StripNoise(text)

	var kept []string
	parts := splitSentences(text)
	for i, p := range parts {
		if i == len(parts)-1 && s.Cut {
			p = dropOpenTail(p)
			if p == "" {
				continue
			}
		}
		if p = liveClauses(p); p != "" {
			kept = append(kept, p)
		}
	}
	s.Note = noteIn(kept)
	if len(kept) == 0 {
		return s
	}
	first := kept[0]
	if i := strings.Index(first, "NOTE"); i > 0 {
		first = first[:i]
	}
	s.Text = tidy(shorten(first))
	if s.Note == s.Text {
		s.Note = ""
	}
	return s
}

// noteIn finds the first clause that warns: one marked NOTE, or one with NOT.
func noteIn(sentences []string) string {
	for _, mark := range []string{"NOTE", "NOT"} {
		for _, p := range sentences {
			for _, c := range strings.Split(p, "; ") {
				if m := noteRe.FindString(c); m == mark {
					return tidy(strings.TrimPrefix(strings.TrimPrefix(c, "NOTE"), ":"))
				}
			}
		}
	}
	return ""
}

// StripNoise removes helper marks, refs, patch set numbers and commit hashes.
func StripNoise(t string) string {
	t = untilRe.ReplaceAllString(t, "") // shown as a time of its own
	t = isoRe.ReplaceAllStringFunc(t, func(iso string) string {
		if at := parseTime(iso); at > 0 {
			return time.Unix(at, 0).Local().Format("15:04 on 2 Jan")
		}
		return iso
	})
	t = hashRe.ReplaceAllStringFunc(t, func(h string) string {
		if strings.ContainsAny(h, "0123456789") && strings.ContainsAny(h, "abcdef") {
			return ""
		}
		return h
	})
	for {
		n := noiseRe.ReplaceAllString(t, "")
		if n == t {
			break
		}
		t = n
	}
	t = spaceRe.ReplaceAllString(t, " ")
	return strings.TrimSpace(beforePunct.ReplaceAllString(t, "$1"))
}

func splitSentences(t string) []string {
	var out []string
	start := 0
	for _, m := range sentenceEnd.FindAllStringIndex(t, -1) {
		next, _ := utf8.DecodeRuneInString(t[m[1]:])
		if unicode.IsLower(next) || isAbbrev(t[start:m[0]]) {
			continue
		}
		out = append(out, t[start:m[1]])
		start = m[1]
	}
	if start < len(t) {
		out = append(out, t[start:])
	}
	for i := range out {
		out[i] = strings.TrimSpace(out[i])
	}
	return out
}

func isAbbrev(before string) bool {
	i := strings.LastIndexAny(before, " (")
	w := strings.ToLower(before[i+1:])
	switch w {
	case "e.g", "i.e", "vs", "incl", "approx", "no", "nr", "st", "mr", "ms", "dr":
		return true
	}
	return utf8.RuneCountInString(w) == 1
}

// liveClauses keeps the clauses of a sentence that carry news.
func liveClauses(s string) string {
	var keep []string
	for _, c := range strings.Split(s, "; ") {
		c = strings.TrimSpace(c)
		parts := strings.Split(c, ", ")
		live := parts[:0:0]
		for _, p := range parts {
			if !deadClauseRe.MatchString(strings.TrimSpace(p)) {
				live = append(live, p)
			}
		}
		if len(live) > 0 {
			keep = append(keep, strings.Join(live, ", "))
		}
	}
	return strings.Join(keep, "; ")
}

// shorten keeps the first clause of a sentence, and a long clause up to its
// next comma or colon.
func shorten(s string) string {
	if i := strings.Index(s, "; "); i > 0 {
		s = s[:i]
	}
	if utf8.RuneCountInString(s) <= maxSentence {
		return s
	}
	best := -1
	for i, r := range s {
		if i > maxSentence {
			break
		}
		if (r == ',' || r == ':' || r == '(') && i > 30 && depth(s[:i]) == 0 {
			best = i
		}
	}
	if best < 0 {
		if best = strings.LastIndexByte(s[:maxSentence], ' '); best < 0 {
			return s
		}
		return s[:best] + "…"
	}
	return s[:best]
}

func depth(s string) int { return strings.Count(s, "(") - strings.Count(s, ")") }

// Tidy trims a fragment, starts it with a capital letter and drops the final full stop.
func Tidy(s string) string { return tidy(s) }

func tidy(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimLeft(s, ",;:- ")
	s = strings.TrimPrefix(s, "still ")
	s = strings.TrimRight(s, " ,;:-")
	if strings.HasSuffix(s, ".") && !strings.HasSuffix(s, "...") {
		s = s[:len(s)-1]
	}
	return Capital(s)
}

// Capital starts a text with a capital letter. Names such as "iOS" and
// "billing_api" keep their own spelling.
func Capital(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 {
		return ""
	}
	if word, _, _ := strings.Cut(s, " "); strings.ContainsAny(strings.TrimRight(word, ".,:"), "_./") || strings.ToLower(word) != word {
		return s
	}
	return string(unicode.ToUpper(r)) + s[n:]
}

// looksCut reports a text that stops in the middle of something.
func looksCut(t string) bool {
	t = strings.TrimSpace(t)
	if t == "" {
		return false
	}
	if strings.HasSuffix(t, "…") {
		return true
	}
	last := t[len(t)-1]
	if strings.IndexByte("-/(,:;", last) >= 0 {
		return true
	}
	return depth(t) > 0
}

// dropOpenTail removes the part of a cut sentence that is not complete.
func dropOpenTail(s string) string {
	for depth(s) > 0 {
		s = s[:strings.LastIndexByte(s, '(')]
	}
	s = strings.TrimSpace(strings.TrimRight(s, " -/,:;…"))
	if i := strings.LastIndex(s, "; "); i > 0 {
		return s[:i]
	}
	return s
}

// CutFoldPrefix matches a case-insensitive prefix and cuts at a byte boundary
// in the original string, even when equal runes have different byte lengths.
func CutFoldPrefix(s, prefix string) (string, bool) {
	n := 0
	for range prefix {
		if n == len(s) {
			return s, false
		}
		_, size := utf8.DecodeRuneInString(s[n:])
		n += size
	}
	if !strings.EqualFold(s[:n], prefix) {
		return s, false
	}
	return s[n:], true
}

// SafeLink accepts only http and https addresses.
func SafeLink(raw string) (Link, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return Link{}, false
	}
	return Link{Label: linkLabel(u), URL: u.String()}, true
}

var numRe = regexp.MustCompile(`^\d+$`)

// linkLabel names a link by the change number, ticket id or file it points at.
func linkLabel(u *url.URL) string {
	parts := strings.FieldsFunc(u.Path, func(r rune) bool { return r == '/' })
	for i := len(parts) - 1; i >= 0; i-- {
		p := parts[i]
		if numRe.MatchString(p) {
			if i > 0 && (parts[i-1] == "pull" || parts[i-1] == "issues") {
				return "#" + p
			}
			return p
		}
	}
	if n := len(parts); n > 0 && len(parts[n-1]) <= 24 && !hashRe.MatchString(parts[n-1]) {
		return parts[n-1]
	}
	return u.Host
}

var (
	ticketRe   = regexp.MustCompile(`\(?\b[A-Z][A-Z0-9]+-\d+\b\)?:?`)
	parenRe    = regexp.MustCompile(`\s*\([^)]*\)?`)
	genericRe  = regexp.MustCompile(`(?i)^(decide|optional|fix|bug|task|draft|review|scout|todo|follow-up|temporary)$`)
	tailWordRe = regexp.MustCompile(`(?i)[\s,/+-]+(for|on|in|to|of|the|a|an|and|or|with|from|after|by|at|via|vs|into|so)?$`)
)

// Short makes a short name for a lane block out of a backlog title.
func Short(title string) string {
	t := parenRe.ReplaceAllString(title, "")
	t = strings.TrimSpace(spaceRe.ReplaceAllString(ticketRe.ReplaceAllString(t, ""), " "))
	if t == "" {
		t = title
	}
	if head, rest, ok := strings.Cut(t, ": "); ok {
		if genericRe.MatchString(head) {
			t = rest
		} else if len(head) >= 4 {
			t = head
		}
	}
	const limit = 28
	if utf8.RuneCountInString(t) > limit {
		r := []rune(t)[:limit+1]
		s := string(r)
		if i := strings.LastIndexByte(s, ' '); i > 0 {
			s = s[:i]
		}
		for {
			n := tailWordRe.ReplaceAllString(s, "")
			if n == s {
				break
			}
			s = n
		}
		t = s
	}
	return Upper(strings.Trim(tidy(t), "*`"))
}

var shortRe = regexp.MustCompile(`(?i)\b(?:ai|api|ui|ci|cd|pr|sql|qa|uat|vpn|pdf)\b`)

// Upper writes common abbreviations in capitals, as in "AI platform".
func Upper(s string) string { return shortRe.ReplaceAllStringFunc(s, strings.ToUpper) }
