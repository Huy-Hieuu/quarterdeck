// Package words turns the raw status lines agents write into short plain
// sentences. It only removes and selects words, it never invents any.
package words

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Line is one parsed status line: `verb [key=x] [wait=y] [at=epoch]: text`.
type Line struct {
	Verb  string
	Key   string
	Wait  string
	At    int64
	Until int64
	Text  string
	Raw   string
}

var (
	verbRe  = regexp.MustCompile(`^[a-z][a-z-]*`)
	tagRe   = regexp.MustCompile(`^\[([a-z_-]+)=([^\]]*)\]`)
	untilRe = regexp.MustCompile(`\buntil (\d{4}-\d\d-\d\dT\d\d:\d\d(?::\d\d)?Z)`)
	corrRe  = regexp.MustCompile(`^corr=\S+\s*`)
)

// Parse reads one status line. ok is false when the line has no verb or no
// time, because a line without a time could be shown as fresh by mistake.
func Parse(raw string) (l Line, ok bool) {
	raw = strings.TrimSpace(raw)
	l.Raw = raw
	l.Verb = verbRe.FindString(raw)
	if l.Verb == "" {
		return l, false
	}
	rest := raw[len(l.Verb):]
	if rest != "" && rest[0] != ' ' && rest[0] != ':' {
		return l, false
	}
	for {
		rest = strings.TrimLeft(rest, " :")
		if m := tagRe.FindStringSubmatch(rest); m != nil {
			switch m[1] {
			case "key":
				l.Key = m[2]
			case "wait":
				l.Wait = m[2]
			case "at":
				l.At, _ = strconv.ParseInt(m[2], 10, 64)
			case "until":
				l.Until = parseTime(m[2])
			}
			rest = rest[len(m[0]):]
			continue
		}
		if m := untilRe.FindStringSubmatchIndex(rest); m != nil && m[0] == 0 {
			l.Until = parseTime(rest[m[2]:m[3]])
			rest = rest[m[1]:]
			continue
		}
		break
	}
	l.Text = corrRe.ReplaceAllString(rest, "")
	if m := untilRe.FindAllStringSubmatch(l.Text, -1); m != nil {
		l.Until = parseTime(m[len(m)-1][1])
	}
	return l, l.At > 0
}

func parseTime(s string) int64 {
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04Z"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Unix()
		}
	}
	return 0
}

// OpenDecisions returns the index of the last unresolved question for each key.
func OpenDecisions(lines []Line) map[string]int {
	var open map[string]int
	for i, l := range lines {
		switch {
		case l.Verb == "needs-decision" || l.Verb == "needs-review" ||
			l.Verb == "paused" && l.Wait == "captain" && i == len(lines)-1 && len(open) == 0:
			if open == nil {
				open = make(map[string]int)
			}
			open[l.Key] = i
		case l.Verb == "resolved":
			delete(open, l.Key)
		case l.Key == "" && l.State() != "":
			delete(open, "")
		}
	}
	return open
}

// State maps a status verb to the five states on screen, or "" when the verb
// does not change the state of a task.
func (l Line) State() string {
	switch l.Verb {
	case "working":
		return "run"
	case "needs-decision", "needs-review":
		return "you"
	case "blocked", "failed":
		return "bad"
	case "paused", "waiting":
		if l.Wait == "captain" {
			return "you"
		}
		return "wait"
	case "done":
		return "done"
	}
	return ""
}
