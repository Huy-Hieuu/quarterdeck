package paint

import (
	"strings"
	"testing"
)

// Every colour of a text is far enough from its ground to be read: 4.5 to 1,
// as WCAG asks.
func TestThemesCanBeRead(t *testing.T) {
	for _, th := range Themes {
		if th.ID == "ansi" {
			continue
		}
		for where, bg := range map[string]Color{"the screen": th.Bg, "a panel": th.Panel, "a raised row": th.Raise, "the strong row": th.Sel} {
			inks := map[string]Color{"ink": th.Ink, "muted": th.Mut, "run": th.Run, "you": th.You, "bad": th.Bad, "done": th.Done, "dates": th.Vio, "keys": th.Key}
			if bg == th.Bg || bg == th.Panel { // on a row that stands out they are drawn like the muted ones
				inks["faint"] = th.Faint
			}
			for name, ink := range inks {
				if c := Contrast(ink, bg); c < 4.5 {
					t.Errorf("%s: %s on %s has a contrast of %.2f", th.ID, name, where, c)
				}
			}
		}
	}
}

// Every line is seen: the rules, the borders of the panels and the edges that
// can be dragged are 3 to 1 from the ground they are drawn on.
func TestThemesShowTheirLines(t *testing.T) {
	for _, th := range Themes {
		if th.ID == "ansi" {
			continue
		}
		lines := map[string]Color{"rule": th.Line, "strong rule": th.Line2, "border": th.Box, "border of what waits": th.BYou,
			"border of what runs": th.BRun, "border of what is done": th.BDone, "border of a date": th.BVio, "border of what is stuck": th.BadLn}
		for name, line := range lines {
			for where, bg := range map[string]Color{"the screen": th.Bg, "a panel": th.Panel} {
				if c := Contrast(line, bg); c < 3 {
					t.Errorf("%s: the %s on %s has a contrast of %.2f", th.ID, name, where, c)
				}
			}
		}
	}
}

// What steps back can still be read: however far it is softened, a letter
// keeps 4.5 to 1 against its ground and a line 3 to 1. This is measured on
// the cells that are drawn, not on the palette.
func TestSoftenedCanStillBeRead(t *testing.T) {
	for _, th := range Themes {
		if th.ID == "ansi" {
			continue
		}
		for where, bg := range map[string]Color{"the screen": th.Bg, "a panel": th.Panel} {
			inks := []Color{th.Ink, th.Mut, th.Faint, th.Run, th.You, th.Bad, th.Done, th.Vio, th.Key, th.Line2, th.Box}
			g := New(len(inks)*2, 1, bg)
			for i, ink := range inks {
				g.Text(i*2, 0, "a", ink, Look{Bg: bg})
				g.Text(i*2+1, 0, "│", ink, Look{Bg: bg})
			}
			was := make([]Color, len(inks))
			for i := range inks {
				was[i] = g.at(i*2, 0).fg
			}
			g.Soften(0, 0, g.W, 1, .9)
			stepped := false
			for i := range inks {
				letter, line := g.at(i*2, 0), g.at(i*2+1, 0)
				stepped = stepped || letter.fg != was[i]
				if Contrast(was[i], bg) >= 4.5 && Contrast(letter.fg, bg) < 4.5 {
					t.Errorf("%s on %s: a softened letter has %.2f", th.ID, where, Contrast(letter.fg, bg))
				}
				if Contrast(line.fg, bg) < 3 {
					t.Errorf("%s on %s: a softened line has %.2f", th.ID, where, Contrast(line.fg, bg))
				}
			}
			if !stepped {
				t.Errorf("%s on %s: nothing stepped back", th.ID, where)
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

// Also a terminal whose own colours are weak gets a chat that can be read.
func TestTheChatCanBeRead(t *testing.T) {
	list := append([]*Theme{}, Themes[:len(Themes)-1]...)
	for _, c := range [][3]uint32{{0x011627, 0xd6deeb, 0x82aaff}, {0x000000, 0xcccccc, 0x0000ee}, {0xffffff, 0x000000, 0xadd8e6}, {0x002b36, 0x839496, 0x268bd2}, {0xfdf6e3, 0x657b83, 0x268bd2}, {0x333333, 0x666666, 0x444444}} {
		own := map[int]Color{}
		for i := range 9 {
			own[i] = RGB(c[2])
		}
		list = append(list, Own(RGB(c[0]), RGB(c[1]), own), Own(RGB(c[0]), RGB(c[1]), nil))
	}
	for _, th := range list {
		c := th.Chat()
		if c.Bg == th.Bg || c.Panel == c.Bg {
			t.Errorf("%s %x: the chat does not stand off", th.ID, th.Bg)
		}
		for where, bg := range map[string]Color{"the chat": c.Bg, "a panel": c.Panel} {
			for name, ink := range map[string]Color{"ink": c.Ink, "muted": c.Mut, "faint": c.Faint, "run": c.Run, "you": c.You, "bad": c.Bad, "done": c.Done, "dates": c.Vio, "keys": c.Key} {
				if got := Contrast(ink, bg); got < 4.5 {
					t.Errorf("%s %x: %s on %s has a contrast of %.2f", th.ID, th.Bg, name, where, got)
				}
			}
			if got := Contrast(c.Box, bg); got < 3 {
				t.Errorf("%s %x: a line on %s has a contrast of %.2f", th.ID, th.Bg, where, got)
			}
		}
	}
	if a := Named("ansi"); a.Chat() != a {
		t.Error("a ground that nobody knows was blended")
	}
}
