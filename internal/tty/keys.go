package tty

import (
	"bytes"
	"unicode/utf8"
)

// Key is one key press or one paste.
type Key struct {
	Rune  rune   // a character
	Name  string // or a key without one: up, enter, esc, ctrl-c
	Paste string // or pasted text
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
func (k *Keys) Open() bool { return len(k.buf) > 0 && !bytes.HasPrefix(k.buf, pasteStart) }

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
	case 0x1b: // Esc twice
		return Key{Name: "esc"}, 1
	case '[':
		for i := 2; i < len(b); i++ {
			if b[i] >= 0x40 && b[i] <= 0x7e {
				return Key{Name: sequences[string(b[1:i+1])]}, i + 1
			}
		}
		if len(b) > 32 {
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
