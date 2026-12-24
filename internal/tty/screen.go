package tty

import (
	"io"
	"strconv"
	"strings"

	"github.com/Huy-Hieuu/quarterdeck/internal/paint"
)

// Screen writes only the cells that changed.
type Screen struct {
	Out    io.Writer
	shown  *paint.Grid
	cursor string
}

// Clear forgets what is shown, after a resize.
func (s *Screen) Clear() { s.shown, s.cursor = nil, "" }

// Draw shows a grid as large as the terminal and keeps it.
func (s *Screen) Draw(g *paint.Grid) error {
	var b strings.Builder
	if s.shown == nil || s.shown.W != g.W || s.shown.H != g.H {
		s.shown, s.cursor = nil, ""
		b.WriteString("\x1b[0m\x1b[2J")
	}
	for y := range g.H {
		from, to := g.Changed(s.shown, y)
		if from < 0 {
			continue
		}
		b.WriteString("\x1b[" + strconv.Itoa(y+1) + ";" + strconv.Itoa(from+1) + "H")
		g.Write(&b, y, from, to)
	}
	s.shown = g
	cursor := "\x1b[?25l"
	if g.Row >= 0 {
		cursor = "\x1b[" + strconv.Itoa(g.Row+1) + ";" + strconv.Itoa(g.Col+1) + "H\x1b[?25h"
	}
	if b.Len() == 0 && cursor == s.cursor {
		return nil
	}
	s.cursor = cursor
	// Between the two marks a terminal that knows them shows nothing half drawn.
	_, err := io.WriteString(s.Out, "\x1b[?2026h\x1b[?25l"+b.String()+cursor+"\x1b[?2026l")
	return err
}
