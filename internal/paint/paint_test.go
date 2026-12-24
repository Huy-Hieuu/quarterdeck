package paint

import (
	"math"
	"strings"
	"testing"
)

func light(c Color) float64 {
	part := func(shift uint) float64 {
		v := float64(c>>shift&0xff) / 255
		if v <= .04045 {
			return v / 12.92
		}
		return math.Pow((v+.055)/1.055, 2.4)
	}
	return .2126*part(16) + .7152*part(8) + .0722*part(0)
}

func contrast(a, b Color) float64 {
	x, y := light(a), light(b)
	return (max(x, y) + .05) / (min(x, y) + .05)
}

// Every colour of a text is far enough from its ground to be read.
func TestThemesCanBeRead(t *testing.T) {
	for _, th := range Themes {
		if th.ID == "ansi" {
			continue
		}
		for _, bg := range []Color{th.Bg, th.Panel, th.Raise, th.Sel} {
			for name, ink := range map[string]Color{"ink": th.Ink, "muted": th.Mut, "run": th.Run, "you": th.You, "bad": th.Bad, "done": th.Done, "dates": th.Vio} {
				if c := contrast(ink, bg); c < 4.5 {
					t.Errorf("%s: %s has a contrast of %.1f", th.ID, name, c)
				}
			}
		}
	}
}

// Only visible characters pass, and a wide one never stays in half.
func TestText(t *testing.T) {
	g := New(8, 2, RGB(0))
	if end := g.Text(0, 0, "a\x1b[2J\u202e\tb\u200b", Default, Look{}); strings.ContainsAny(g.String(), "\x1b\t\u202e\u200b") || end > 8 {
		t.Errorf("%q", g.String())
	}
	g = New(8, 1, RGB(0))
	g.Text(0, 0, "x漢字ắ", Default, Look{})
	if got := g.String(); got != "x漢字ắ\n" {
		t.Errorf("%q", got)
	}
	g.Set(2, 0, "|", Default, Look{})
	if got := g.String(); got != "x |字ắ\n" {
		t.Errorf("half a character stays: %q", got)
	}
	g.Set(3, 0, "|", Default, Look{})
	if got := g.String(); got != "x || ắ\n" {
		t.Errorf("half a character stays: %q", got)
	}
}

// What is sent for a change and what is sent for a whole row draw the same.
func TestChanged(t *testing.T) {
	a, b := New(6, 1, RGB(0)), New(6, 1, RGB(0))
	a.Text(0, 0, "abcdef", Default, Look{})
	b.Text(0, 0, "abXdef", Default, Look{})
	if from, to := b.Changed(a, 0); from != 2 || to < 2 || to > 3 {
		t.Errorf("changed %d to %d", from, to)
	}
	if from, _ := a.Changed(a, 0); from >= 0 {
		t.Error("nothing changed")
	}
}
