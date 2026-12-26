package tty

import (
	"bytes"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Key is one key press, one paste, or one thing the pointer or the terminal says.
type Key struct {
	Rune  rune   // a character
	Name  string // or a key without one: up, enter, esc, ctrl-c
	Paste string // or pasted text
	X, Y  int    // the cell of press, release, move, drag and wheel, from 0. The column of place
	Seen  uint32 // of colour: what the terminal shows for number X, 0 to 15, or for Ink or Ground
}

// The numbers of the terminal's own ink and ground, after its sixteen colours.
const (
	Ink    = 16
	Ground = 17
)

// AskColours asks the terminal what its own colours are. A terminal that knows
// answers with a colour key for each one.
func AskColours() string {
	s := "\x1b]10;?\x1b\\\x1b]11;?\x1b\\"
	for _, i := range []string{"1", "2", "3", "4", "5", "8"} { // those that a theme uses
		s += "\x1b]4;" + i + ";?\x1b\\"
	}
	return s
}

// Keys cuts the input into keys.
type Keys struct{ buf []byte }

var (
	pasteStart = []byte("\x1b[200~")
	pasteEnd   = []byte("\x1b[201~")
)

const maxPaste = 64 << 10

var sequences = map[string]string{
	"[A": "up", "[B": "down", "[C": "right", "[D": "left", "OA": "up", "OB": "down", "OC": "right", "OD": "left",
	"[H": "home", "[F": "end", "OH": "home", "OF": "end", "[1~": "home", "[4~": "end", "[7~": "home", "[8~": "end",
	"[3~": "delete", "[5~": "pgup", "[6~": "pgdn", "OM": "enter",
	"[Z": "back-tab", "[I": "focus", "[O": "blur", "[?997;1n": "dark", "[?997;2n": "light",
}

var controls = map[byte]string{'\r': "enter", '\n': "enter", '\t': "tab", 0x7f: "backspace", 0x08: "backspace",
	0x01: "home", 0x02: "left", 0x03: "ctrl-c", 0x04: "ctrl-d", 0x05: "end", 0x06: "right", 0x0c: "ctrl-l", 0x15: "ctrl-u", 0x17: "ctrl-w"}

// Feed adds input and returns the keys that are complete.
func (k *Keys) Feed(b []byte) (out []Key) {
	k.buf = append(k.buf, b...)
	for {
		key, n := next(k.buf)
		if n == 0 {
			return out
		}
		if key != (Key{}) {
			out = append(out, key)
		}
		k.buf = k.buf[:copy(k.buf, k.buf[n:])]
	}
}

// Open reports whether the input ends in the middle of a key. After a moment
// without more input Flush takes it for what it is: often the Esc key.
func (k *Keys) Open() bool {
	return len(k.buf) > 0 && !bytes.HasPrefix(k.buf, pasteStart) && !says(k.buf)
}

// Flush ends an open key.
func (k *Keys) Flush() (out []Key) {
	if !k.Open() {
		return nil
	}
	if k.buf[0] == 0x1b && len(k.buf) == 1 {
		out = []Key{{Name: "esc"}}
	}
	k.buf = k.buf[:0]
	return out
}

// next returns the first key and its length, 0 when more input is needed. An
// empty key is input without a meaning here.
func next(b []byte) (Key, int) {
	if len(b) == 0 {
		return Key{}, 0
	}
	c := b[0]
	switch {
	case c == 0x1b:
		return escape(b)
	case c < ' ' || c == 0x7f:
		return Key{Name: controls[c]}, 1
	case !utf8.FullRune(b):
		return Key{}, 0
	}
	r, n := utf8.DecodeRune(b)
	if r == utf8.RuneError {
		return Key{}, n
	}
	return Key{Rune: r}, n
}

func escape(b []byte) (Key, int) {
	if len(b) == 1 {
		return Key{}, 0
	}
	if bytes.HasPrefix(b, pasteStart) {
		i := bytes.Index(b, pasteEnd)
		if i < 0 {
			if len(b) > maxPaste {
				return Key{}, len(b)
			}
			return Key{}, 0
		}
		return Key{Paste: string(b[len(pasteStart):i])}, i + len(pasteEnd)
	}
	switch b[1] {
	case 0x1b, 0x03: // Esc twice, and Ctrl-C right after it
		return Key{Name: "esc"}, 1
	case '[':
		for i := 2; i < len(b); i++ {
			if b[i] >= 0x40 && b[i] <= 0x7e {
				if k, ok := numbers(b[2:i], b[i]); ok {
					return k, i + 1
				}
				return Key{Name: sequences[string(b[1:i+1])]}, i + 1
			}
		}
		if len(b) > 32 {
			return Key{}, len(b)
		}
		return Key{}, 0
	case ']':
		if len(b) == 2 {
			return Key{}, 0
		}
		if b[2] < '0' || b[2] > '9' { // Alt with ]
			return Key{}, 2
		}
		for i := 2; i < len(b); i++ {
			if b[i] == 0x07 {
				return colour(string(b[2:i])), i + 1
			}
			if b[i] == 0x1b {
				if i+1 == len(b) {
					return Key{}, 0
				}
				if b[i+1] == '\\' {
					return colour(string(b[2:i])), i + 2
				}
				return Key{}, i
			}
		}
		if len(b) > 64 {
			return Key{}, len(b)
		}
		return Key{}, 0
	case 'O':
		if len(b) < 3 {
			return Key{}, 0
		}
		return Key{Name: sequences[string(b[1:3])]}, 3
	}
	if !utf8.FullRune(b[1:]) {
		return Key{}, 0
	}
	_, n := utf8.DecodeRune(b[1:]) // Alt with a character does nothing
	return Key{}, 1 + n
}

// says reports whether b starts like an answer about a colour. Its rest may
// come late, and must not be taken for typed keys.
func says(b []byte) bool {
	for _, s := range []string{"\x1b]4;", "\x1b]10;", "\x1b]11;"} {
		if bytes.HasPrefix(b, []byte(s)) {
			return true
		}
	}
	return false
}

// colour reads 10;rgb:rrrr/gggg/bbbb for the ink, 11 for the ground, and
// 4;n;rgb:... for one of the sixteen. Each part has one to four digits.
func colour(s string) Key {
	k := Key{Name: "colour"}
	what, rgb, ok := strings.Cut(s, ";rgb:")
	switch n, isOne := strings.CutPrefix(what, "4;"); {
	case !ok:
		return Key{}
	case what == "10":
		k.X = Ink
	case what == "11":
		k.X = Ground
	case isOne:
		i, err := strconv.Atoi(n)
		if err != nil || i < 0 || i > 15 {
			return Key{}
		}
		k.X = i
	default:
		return Key{}
	}
	parts := strings.Split(rgb, "/")
	if len(parts) != 3 {
		return Key{}
	}
	for _, p := range parts {
		v, err := strconv.ParseUint(p, 16, 16)
		if err != nil {
			return Key{}
		}
		most := uint64(1)<<(4*len(p)) - 1
		k.Seen = k.Seen<<8 | uint32((v*255+most/2)/most)
	}
	return k
}

// numbers reads what carries numbers: the pointer, <button;column;rowM or m,
// and the place of the cursor, row;columnR, which the terminal says when asked.
func numbers(b []byte, end byte) (Key, bool) {
	pointer := len(b) > 0 && b[0] == '<' && (end == 'M' || end == 'm')
	if !pointer && end != 'R' {
		return Key{}, false
	}
	if pointer {
		b = b[1:]
	}
	var n [3]int
	at := 0
	for _, c := range b {
		switch {
		case c == ';' && at < 2:
			at++
		case c >= '0' && c <= '9' && n[at] < 1<<16:
			n[at] = n[at]*10 + int(c-'0')
		default:
			return Key{}, false
		}
	}
	if !pointer {
		return Key{Name: "place", X: n[1] - 1, Y: n[0] - 1}, at == 1
	}
	if at != 2 || n[1] < 1 || n[2] < 1 {
		return Key{}, true
	}
	k := Key{X: n[1] - 1, Y: n[2] - 1}
	button := n[0] &^ (4 | 8 | 16) // shift, alt, ctrl
	switch {
	case button == 64:
		k.Name = "wheel-up"
	case button == 65:
		k.Name = "wheel-down"
	case button == 0 && end == 'M':
		k.Name = "press"
	case button == 0:
		k.Name = "release"
	case button == 32:
		k.Name = "drag"
	case button&32 != 0 && button < 64:
		k.Name = "move"
	default:
		return Key{}, true // another button
	}
	return k, true
}
