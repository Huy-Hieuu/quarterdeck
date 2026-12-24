package watch

import (
	"strings"
	"testing"

	"github.com/Huy-Hieuu/quarterdeck/internal/state"
)

// The box someone writes in has its frame and the last words, and no choice
// and no name is lost for it, wherever the borders are.
func TestWritingKeepsItsBox(t *testing.T) {
	for _, panes := range []state.Panes{{}, {Decision: .3, Queue: .9}, {Decision: 1}, {Decision: .8, Team: .9, Quota: .95}} {
		s := newStage(t, "vi", "dem")
		s.panes = panes
		s.press("/")
		s.write(strings.Repeat("một câu dài hơn một dòng, ", 14) + "hết")
		for w := wideFrom; w < 200; w += 34 {
			for h := tallFrom; h < 60; h += 1 + h/12 {
				s.whole("writing", w, h)
				text := s.shown.String()
				for _, want := range []string{" 1 ", " 2 ", " c ", "hết", "Kế tiếp", "┏", "┗", "Chuyển", "Chưa"} {
					if !strings.Contains(text, want) {
						t.Fatalf("%+v %dx%d: no %q\n%s", panes, w, h, want, text)
					}
				}
			}
		}
	}
}

// Wherever the borders are, every panel keeps its least and they fill the window.
func TestSplitFits(t *testing.T) {
	s := newStage(t, "en", "dem")
	parts := []float64{0, .01, .2, .5, .77, .99}
	for _, d := range append(parts, 1) {
		for _, q := range parts {
			for _, team := range parts {
				s.panes = state.Panes{Decision: d, Team: team, Quota: q, Queue: team}
				for w := wideFrom; w < 260; w += 23 {
					for h := tallFrom; h < 90; h += 7 {
						at := s.split(w, h)
						dates, right := h-2-at.team-at.quota, w-1-at.left
						if at.team < leastTeam || at.quota < leastQuota || dates < leastDates || at.left < leastLeft || at.shut != (d == 1) || !at.shut && right < leastRight || at.queue < leastQueue || at.queue > at.most {
							t.Fatalf("%+v %dx%d: %+v", s.panes, w, h, at)
						}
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
