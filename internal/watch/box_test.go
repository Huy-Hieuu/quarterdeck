package watch

import (
	"strings"
	"testing"

	"github.com/Huy-Hieuu/quarterdeck/internal/state"
)

// The box someone writes in has its frame and the last words, and no choice
// and no name is lost for it, however wide the sides are.
func TestWritingKeepsItsBox(t *testing.T) {
	for _, panes := range []state.Panes{{}, {List: 26, Side: 26}, {List: 64, Side: 56}, {NoList: true}, {NoSide: true}} {
		s := newStage(t, "vi", "dem")
		s.panes = panes
		s.write(strings.Repeat("một câu dài hơn một dòng, ", 14) + "hết")
		for w := wideFrom; w < 200; w += 34 {
			for h := tallFrom; h < 60; h += 1 + h/12 {
				s.whole("writing", w, h)
				text := s.shown.String()
				next := "Tiếp theo"
				if s.lay(w).lw > 0 {
					next = "Chờ bạn quyết định" // the whole list
				}
				for _, want := range []string{" 1 ", " 2 ", "hết", next, "┏", "┗", "Chuyển", "Chưa"} {
					if !strings.Contains(text, want) {
						t.Fatalf("%+v %dx%d: no %q\n%s", panes, w, h, want, text)
					}
				}
			}
		}
	}
}

func TestRowsOfAField(t *testing.T) {
	for _, c := range []struct {
		text string
		w    int
		want string
	}{
		{"", 5, ""},
		{"one two", 5, "one |two"},
		{"abcdefgh", 3, "abc|def|gh"},
		{"tiếng việt", 5, "tiếng |việt"},
		{"người", 2, "ng|ườ|i"},
		{"日本語", 4, "日本|語"},
		{"a  日", 1, "a  |日"},
	} {
		f := field{text: []rune(c.text), at: len([]rune(c.text))}
		rows, row, _ := f.rows(c.w)
		var got []string
		for _, r := range rows {
			got = append(got, string(f.text[r[0]:r[1]]))
		}
		if strings.Join(got, "|") != c.want || row != len(rows)-1 {
			t.Errorf("%q in %d: %q, row %d", c.text, c.w, got, row)
		}
	}
}
