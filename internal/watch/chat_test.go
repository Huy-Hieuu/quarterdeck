package watch

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/Huy-Hieuu/quarterdeck/internal/paint"
	"github.com/Huy-Hieuu/quarterdeck/internal/tty"
)

// inked is one cell as the terminal gets it, 0 for a colour of its own.
type inked struct {
	ch     rune
	fg, bg paint.Color
}

var sgrOf = regexp.MustCompile(`^\x1b\[([0-9;]*)m`)

// inks reads what is sent for a picture.
func inks(g *grid) (out [][]inked) {
	for _, row := range strings.Split(strings.TrimSuffix(ansi(g), "\n"), "\n") {
		var line []inked
		var fg, bg paint.Color
		for row != "" {
			if m := sgrOf.FindStringSubmatch(row); m != nil {
				row, fg, bg = row[len(m[0]):], 0, 0
				p := strings.Split(m[1], ";")
				for i := 0; i+4 < len(p); i++ {
					if (p[i] != "38" && p[i] != "48") || p[i+1] != "2" {
						continue
					}
					var c uint64
					for _, part := range p[i+2 : i+5] {
						n, _ := strconv.ParseUint(part, 10, 8)
						c = c<<8 | n
					}
					if p[i] == "38" {
						fg = paint.RGB(uint32(c))
					} else {
						bg = paint.RGB(uint32(c))
					}
					i += 4
				}
				continue
			}
			r, n := utf8.DecodeRuneInString(row)
			if row = row[n:]; !unicode.Is(unicode.Mn, r) {
				line = append(line, inked{r, fg, bg})
			}
		}
		out = append(out, line)
	}
	return out
}

// The chat has a ground of its own from edge to edge, from the line above it to
// the box, and the page above it keeps the ground of the screen. Every text in
// it can be read, and the words of the person have a colour of their own.
func TestTheChatStandsOff(t *testing.T) {
	night := map[int]uint32{tty.Ground: 0x011627, tty.Ink: 0xd6deeb, 1: 0xef5350, 2: 0x22da6e, 3: 0xaddb67, 4: 0x82aaff, 5: 0xc792ea, 8: 0x575656}
	white := map[int]uint32{tty.Ground: 0xffffff, tty.Ink: 0x222222, 3: 0xc7c400, 4: 0x0225c7, 8: 0x888888}
	for _, c := range []struct {
		theme string
		own   map[int]uint32
	}{{"dem", nil}, {"giay", nil}, {"ansi", night}, {"ansi", white}} {
		for _, size := range [][2]int{{150, 44}, {45, 38}} {
			name := fmt.Sprintf("%s-%x at %d", c.theme, c.own[tty.Ground], size[0])
			s := matterStage(t, "en", c.theme)
			s.asks()
			for i, rgb := range c.own {
				s.key(tty.Key{Name: "colour", X: i, Seen: rgb})
			}
			s.paint(size[0], size[1])
			s.openMatter("shop")
			s.tell("when is it done")
			g := s.paint(size[0], size[1])
			chat, page := s.chatTheme(), paint.Named(c.theme).Bg
			if chat.Bg == page {
				t.Fatalf("%s: the chat has the ground of the screen", name)
			}
			from, to := s.middleOf(size[0])
			top, last := -1, -1
			for y := range g.H {
				if g.Ground(from, y) == chat.Bg {
					if top < 0 {
						top = y
					}
					last = y
				} else if top < 0 {
					for x := range g.W {
						if on := g.Ground(x, y); on == chat.Bg || on == chat.Panel {
							t.Fatalf("%s: row %d of the page has a ground of the chat", name, y)
						}
					}
				}
			}
			if top < 0 {
				t.Fatalf("%s: no ground\n%s", name, g)
			}
			rows := inks(g)
			mine, theirs := paint.Color(0), paint.Color(0)
			for y := top; y <= last; y++ {
				if g.Ground(from, y) != chat.Bg || g.Ground(to-1, y) != chat.Bg {
					t.Errorf("%s: row %d is not filled from edge to edge", name, y)
				}
				for x := from; x < to; x++ {
					k := rows[y][x]
					if y == top && k.ch != '─' {
						t.Errorf("%s: no line above the chat at %d", name, x)
					}
					least := 4.5
					switch {
					case k.ch == ' ' || k.ch == '▄' || k.ch == '▀':
						continue
					case k.ch >= 0x2500 && k.ch <= 0x259f:
						least = 3
					}
					if k.fg == 0 || k.bg == 0 || paint.Contrast(k.fg, k.bg) < least {
						t.Errorf("%s: %q at %d,%d has %.2f", name, k.ch, x, y, paint.Contrast(k.fg, k.bg))
					}
				}
				text := strings.Split(g.String(), "\n")[y]
				for x := from + 3; x < to-2 && theirs == 0; x++ {
					switch k := rows[y][x]; {
					case strings.Contains(text, "when is it done") && k.ch == 'w':
						mine = k.fg
					case mine != 0 && k.ch >= 'A' && k.ch <= 'z' && k.fg == chat.Ink:
						theirs = k.fg
					}
				}
			}
			if mine == 0 || theirs == 0 || mine == theirs {
				t.Errorf("%s: the person writes in %x and the agent in %x\n%s", name, mine, theirs, g)
			}
		}
	}
}

// A terminal that does not say its colours, or shows none, still has the line
// above the chat, and a thick bar for the person beside a thin one.
func TestTheChatWithoutColours(t *testing.T) {
	for _, theme := range []string{"ansi", ""} {
		s := matterStage(t, "en", theme)
		s.asks()
		s.openMatter("shop")
		s.tell("when is it done")
		g := s.paint(150, 44)
		text := g.String()
		s.has(t, text, "when is it done", "┃", "│", strings.Repeat("─", 100))
		for _, row := range inks(g) {
			for _, k := range row {
				if k.bg != 0 || k.fg != 0 {
					t.Fatalf("%q: a colour that the terminal was not asked for", theme)
				}
			}
		}
	}
}
