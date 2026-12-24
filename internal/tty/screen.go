package tty

import (
	"io"
	"strconv"
	"strings"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
)

// Screen writes only the rows that changed.
type Screen struct {
	Out        io.Writer
	Colour     bool
	cols, rows int
	shown      []string
	cursor     string
}

// Clear forgets what is shown, after a resize.
func (s *Screen) Clear() { s.shown, s.cursor = nil, "" }

// Draw shows the lines. The cursor is hidden when its row is negative.
func (s *Screen) Draw(cols, rows int, lines []cell.Line, row, col int) error {
	var b strings.Builder
	if cols != s.cols || rows != s.rows || s.shown == nil {
		s.cols, s.rows, s.shown, s.cursor = cols, rows, make([]string, rows), ""
		b.WriteString("\x1b[0m\x1b[2J")
	}
	var one strings.Builder
	for i := range rows {
		var l cell.Line
		if i < len(lines) {
			l = lines[i].Cut(cols)
		}
		one.Reset()
		l.Write(&one, s.Colour)
		text := one.String()
		if text == s.shown[i] {
			continue
		}
		s.shown[i] = text
		b.WriteString("\x1b[" + strconv.Itoa(i+1) + ";1H" + text)
		if l.Width() < cols { // at the edge it would take the last character away
			b.WriteString("\x1b[K")
		}
	}
	cursor := "\x1b[?25l"
	if row >= 0 {
		cursor = "\x1b[" + strconv.Itoa(row+1) + ";" + strconv.Itoa(col+1) + "H\x1b[?25h"
	}
	if b.Len() == 0 && cursor == s.cursor {
		return nil
	}
	s.cursor = cursor
	// Between the two marks a terminal that knows them shows nothing half drawn.
	_, err := io.WriteString(s.Out, "\x1b[?2026h\x1b[?25l"+b.String()+cursor+"\x1b[?2026l")
	return err
}
