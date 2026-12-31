// Package cell lays out text in terminal cells. Every text goes through Clean
// on its way in, so nothing a record says can reach the terminal as a command.
package cell

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Whole sequences go first, so that no harmless looking rest of them stays.
// An unfinished one only loses its control characters.
var escapes = regexp.MustCompile(strings.Join([]string{
	`(?:\x1b\[|\x{9b})[0-?]*[ -/]*[@-~]`, // CSI: colours, cursor
	`(?:\x1b[\]PX^_]|[\x{90}\x{98}\x{9d}\x{9e}\x{9f}])[^\x07\x1b\x{9c}]*(?:\x07|\x1b\\|\x{9c})`, // OSC, DCS and the like: title, clipboard, links
	`\x1b[ -/]*[0-OQ-WYZ\\` + "`" + `a-~]`,                                                      // two letters: reset, character sets
}, "|"))

const maxMarks = 4 // accents on one letter; more is not a language

// Clean returns s as one line of visible characters. Controls, escape
// sequences, marks that turn the direction of the text and joiners are gone.
func Clean(s string) string {
	if plain(s) {
		return s
	}
	s = escapes.ReplaceAllString(s, "")
	var b strings.Builder
	b.Grow(len(s))
	space, marks := true, maxMarks // no space at the start, no mark without a letter
	for _, r := range s {
		switch {
		case r == utf8.RuneError:
			continue
		case unicode.IsSpace(r) || unicode.Is(unicode.Z, r):
			if !space {
				b.WriteByte(' ')
			}
			space, marks = true, maxMarks
			continue
		case r >= 0xfe00 && r <= 0xfe0f || r >= 0xe0100 && r <= 0xe01ef || !unicode.IsGraphic(r):
			continue // variation selectors change a width without a sign of it
		case unicode.In(r, unicode.Mn, unicode.Me):
			if marks++; marks > maxMarks {
				continue
			}
		default:
			marks = 0
		}
		space = false
		b.WriteRune(r)
	}
	return strings.TrimSuffix(b.String(), " ")
}

// plain is the common case: printable ASCII without double spaces.
func plain(s string) bool {
	for i := range len(s) {
		if c := s[i]; c < ' ' || c > '~' || c == ' ' && (i == 0 || i == len(s)-1 || s[i-1] == ' ') {
			return false
		}
	}
	return true
}

// wide holds the characters that take two cells: East Asian Width W and F of
// Unicode 16, with the unassigned holes closed.
var wide = [][2]rune{
	{0x1100, 0x115F}, {0x231A, 0x231B}, {0x2329, 0x232A}, {0x23E9, 0x23EC}, {0x23F0, 0x23F0}, {0x23F3, 0x23F3},
	{0x25FD, 0x25FE}, {0x2614, 0x2615}, {0x2630, 0x2637}, {0x2648, 0x2653}, {0x267F, 0x267F}, {0x268A, 0x268F},
	{0x2693, 0x2693}, {0x26A1, 0x26A1}, {0x26AA, 0x26AB}, {0x26BD, 0x26BE}, {0x26C4, 0x26C5}, {0x26CE, 0x26CE},
	{0x26D4, 0x26D4}, {0x26EA, 0x26EA}, {0x26F2, 0x26F3}, {0x26F5, 0x26F5}, {0x26FA, 0x26FA}, {0x26FD, 0x26FD},
	{0x2705, 0x2705}, {0x270A, 0x270B}, {0x2728, 0x2728}, {0x274C, 0x274C}, {0x274E, 0x274E}, {0x2753, 0x2755},
	{0x2757, 0x2757}, {0x2795, 0x2797}, {0x27B0, 0x27B0}, {0x27BF, 0x27BF}, {0x2B1B, 0x2B1C}, {0x2B50, 0x2B50},
	{0x2B55, 0x2B55}, {0x2E80, 0x303E}, {0x3041, 0x3247}, {0x3250, 0xA4C6}, {0xA960, 0xA97C}, {0xAC00, 0xD7A3},
	{0xF900, 0xFAFF}, {0xFE10, 0xFE19}, {0xFE30, 0xFE6B}, {0xFF01, 0xFF60}, {0xFFE0, 0xFFE6}, {0x16FE0, 0x1B2FB},
	{0x1D300, 0x1D376}, {0x1F004, 0x1F004}, {0x1F0CF, 0x1F0CF}, {0x1F18E, 0x1F18E}, {0x1F191, 0x1F19A}, {0x1F200, 0x1F320},
	{0x1F32D, 0x1F335}, {0x1F337, 0x1F37C}, {0x1F37E, 0x1F393}, {0x1F3A0, 0x1F3CA}, {0x1F3CF, 0x1F3D3}, {0x1F3E0, 0x1F3F0},
	{0x1F3F4, 0x1F3F4}, {0x1F3F8, 0x1F43E}, {0x1F440, 0x1F440}, {0x1F442, 0x1F4FC}, {0x1F4FF, 0x1F53D}, {0x1F54B, 0x1F54E},
	{0x1F550, 0x1F567}, {0x1F57A, 0x1F57A}, {0x1F595, 0x1F596}, {0x1F5A4, 0x1F5A4}, {0x1F5FB, 0x1F64F}, {0x1F680, 0x1F6C5},
	{0x1F6CC, 0x1F6CC}, {0x1F6D0, 0x1F6D2}, {0x1F6D5, 0x1F6DF}, {0x1F6EB, 0x1F6EC}, {0x1F6F4, 0x1F6FC}, {0x1F7E0, 0x1F7F0},
	{0x1F90C, 0x1F93A}, {0x1F93C, 0x1F945}, {0x1F947, 0x1F9FF}, {0x1FA70, 0x1FAF8}, {0x20000, 0x3FFFD},
}

func runeWidth(r rune) int {
	switch {
	case r < 0x300:
		return 1
	case unicode.In(r, unicode.Mn, unicode.Me) || r >= 0x1160 && r <= 0x11ff: // accents, the later parts of a Hangul syllable
		return 0
	case r < wide[0][0]:
		return 1
	}
	lo, hi := 0, len(wide)
	for lo < hi {
		if m := (lo + hi) / 2; r > wide[m][1] {
			lo = m + 1
		} else {
			hi = m
		}
	}
	if lo < len(wide) && r >= wide[lo][0] {
		return 2
	}
	return 1
}

// Width counts the cells of a clean text.
func Width(s string) int {
	n := 0
	for _, r := range s {
		n += runeWidth(r)
	}
	return n
}

// prefix returns the longest start of s that fits in w cells. It never leaves
// a letter without its accents.
func prefix(s string, w int) string {
	n := 0
	for i, r := range s {
		c := runeWidth(r)
		if n+c > w {
			return s[:i]
		}
		n += c
	}
	return s
}

// Cut shortens a clean text to w cells and marks that with "…".
func Cut(s string, w int) string {
	if Width(s) <= w {
		return s
	}
	if w <= 0 {
		return ""
	}
	return strings.TrimRight(prefix(s, w-1), " ") + "…"
}

// CutStart is Cut that keeps the end of s.
func CutStart(s string, w int) string {
	if Width(s) <= w {
		return s
	}
	if w <= 0 {
		return ""
	}
	for i := range s {
		if Width(s[i:]) < w {
			return "…" + strings.TrimLeft(s[i:], " ")
		}
	}
	return "…"
}

// Wrap breaks a clean text into lines of at most w cells, between words when it can.
func Wrap(s string, w int) []string {
	w = max(w, 2) // a wide character needs two
	var out []string
	line, used := "", 0
	for word := range strings.SplitSeq(s, " ") {
		n := Width(word)
		if line != "" && used+1+n <= w {
			line, used = line+" "+word, used+1+n
			continue
		}
		if line != "" {
			out = append(out, line)
		}
		for n > w {
			p := prefix(word, w)
			out, word, n = append(out, p), word[len(p):], n-Width(p)
		}
		line, used = word, n
	}
	if line != "" {
		out = append(out, line)
	}
	return out
}

// Style is how a text looks. The colours are those of the terminal's own theme.
type Style uint8

// Styles can be added up.
const (
	Plain Style = 0
	Bold  Style = 1 << iota
	Dim
	You  // waits for the person
	Bad  // stuck
	Run  // works
	Done // finished
)

var sgr = []struct {
	style Style
	code  string
}{{Bold, "1"}, {Dim, "2"}, {You, "33"}, {Bad, "31"}, {Run, "34"}, {Done, "32"}}

// Span is a text in one style. Only T makes one, so its text is always clean.
type Span struct {
	text  string
	style Style
}

// T makes a span. The parts are cleaned, and one space stands between them.
func T(style Style, parts ...string) Span {
	out := ""
	for _, p := range parts {
		if p = Clean(p); p != "" && out != "" {
			out += " "
		}
		out += p
	}
	return Span{out, style}
}

// Typed makes a span of what the person types, or of our own words: the
// spaces stay as they are.
func Typed(style Style, s string) Span {
	return Span{strings.Map(func(r rune) rune {
		if !unicode.IsGraphic(r) {
			return -1
		}
		return r
	}, s), style}
}

// Width counts the cells of a span.
func (s Span) Width() int { return Width(s.text) }

// Gap is n empty cells.
func Gap(n int) Span { return Span{strings.Repeat(" ", max(n, 0)), Plain} }

// Line is one row.
type Line []Span

// Width counts its cells.
func (l Line) Width() (n int) {
	for _, s := range l {
		n += s.Width()
	}
	return n
}

// Cut shortens a line to w cells.
func (l Line) Cut(w int) Line {
	if l.Width() <= w {
		return l
	}
	out := make(Line, 0, len(l))
	for _, s := range l {
		n := s.Width()
		if n < w {
			out, w = append(out, s), w-n
			continue
		}
		// The next span does not fit, so this one ends with the mark.
		return append(out, Span{strings.TrimRight(prefix(s.text, w-1), " ") + "…", s.style})
	}
	return out
}

// Pad cuts a line or fills it up to exactly w cells.
func (l Line) Pad(w int) Line {
	l = l.Cut(w)
	if n := w - l.Width(); n > 0 {
		l = append(l[:len(l):len(l)], Gap(n))
	}
	return l
}

// Write adds the line to b. Without colour it is plain text and nothing else.
func (l Line) Write(b *strings.Builder, colour bool) {
	last := len(l)
	for last > 0 && strings.Trim(l[last-1].text, " ") == "" {
		last-- // no blanks at the end of a row
	}
	for _, s := range l[:last] {
		if s.text == "" {
			continue
		}
		if !colour || s.style == Plain {
			b.WriteString(s.text)
			continue
		}
		b.WriteString("\x1b[")
		sep := ""
		for _, c := range sgr {
			if s.style&c.style != 0 {
				b.WriteString(sep + c.code)
				sep = ";"
			}
		}
		b.WriteString("m" + s.text + "\x1b[0m")
	}
}

// String is the line without colour.
func (l Line) String() string {
	var b strings.Builder
	l.Write(&b, false)
	return b.String()
}
