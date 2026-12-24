package watch

import (
	"strings"
	"unicode"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
)

const maxText = 2000 // the server takes no more

// field is one line of typed text.
type field struct {
	text []rune
	at   int // the cursor
}

func newField(s string) field { r := []rune(s); return field{r, len(r)} }

func (f *field) String() string { return strings.TrimSpace(string(f.text)) }

func (f *field) insert(s string) {
	add := []rune(strings.Map(func(r rune) rune {
		if !unicode.IsGraphic(r) {
			return -1
		}
		return r
	}, s))
	if len(add) > maxText-len(f.text) {
		add = add[:max(0, maxText-len(f.text))]
	}
	f.text = append(f.text[:f.at:f.at], append(add, f.text[f.at:]...)...)
	f.at += len(add)
}

// before is the start of the character left of i, accents included.
func (f *field) before(i int) int {
	for i > 0 {
		if i--; !unicode.In(f.text[i], unicode.Mn, unicode.Me) {
			break
		}
	}
	return i
}

func (f *field) cut(from, to int) {
	f.text = append(f.text[:from:from], f.text[to:]...)
	f.at = from
}

// key handles the keys that edit.
func (f *field) key(name string) {
	switch name {
	case "left":
		f.at = f.before(f.at)
	case "right":
		for f.at < len(f.text) {
			if f.at++; f.at == len(f.text) || f.before(f.at+1) == f.at {
				break
			}
		}
	case "home":
		f.at = 0
	case "end":
		f.at = len(f.text)
	case "backspace":
		f.cut(f.before(f.at), f.at)
	case "ctrl-u":
		f.cut(0, f.at)
	case "ctrl-w":
		i := f.at
		for i > 0 && f.text[i-1] == ' ' {
			i--
		}
		for i > 0 && f.text[i-1] != ' ' {
			i--
		}
		f.cut(i, f.at)
	}
}

// show returns the part of the text around the cursor that fits in w cells,
// and the cell of the cursor.
func (f *field) show(w int) (string, int) {
	from := 0
	for from < f.at && cell.Width(string(f.text[from:f.at])) >= w {
		from++
	}
	for from < f.at && unicode.In(f.text[from], unicode.Mn, unicode.Me) {
		from++
	}
	to := len(f.text)
	for to > f.at && cell.Width(string(f.text[from:to])) > w {
		to--
	}
	return string(f.text[from:to]), cell.Width(string(f.text[from:f.at]))
}
