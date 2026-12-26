package paint

// Own is a set of colours made of what the terminal says it has: its ground,
// its ink, and those of its sixteen that it named. The rest are blends.
func Own(bg, ink Color, sixteen map[int]Color) *Theme {
	t := *Named("ansi")
	of := func(c Color) Color {
		if own, ok := sixteen[int(c&15)]; ok {
			return own
		}
		return ink
	}
	t.Flat, t.Light = false, light(bg) > light(ink)
	t.Bg, t.Ink, t.Panel = bg, ink, Mix(bg, ink, .05)
	t.Raise, t.Clip, t.Mut = Mix(bg, ink, .12), Mix(bg, ink, .25), Mix(ink, bg, .25)
	for _, c := range []*Color{&t.Line, &t.Line2, &t.Box, &t.Faint, &t.Run, &t.You, &t.Bad, &t.Done, &t.Vio, &t.Key, &t.BadLn,
		&t.BYou, &t.BRun, &t.BDone, &t.BVio, &t.Low, &t.Mid, &t.Full} {
		*c = of(*c)
	}
	t.Sel, t.YouBg = Mix(bg, t.Run, .25), Mix(bg, t.You, .25)
	return &t
}

// Chat is the theme for the place where one talks: a ground of its own, which
// stands off from the screen, and every text and line strong enough on it. A
// theme that does not know its ground stays as it is.
func (t *Theme) Chat() *Theme {
	if t.Bg&kindMask != kindRGB {
		return t
	}
	c := *t
	end := RGB(0xffffff)
	if t.Light {
		end = RGB(0)
	}
	c.Bg = Mix(t.Bg, t.Run, .125)
	c.Panel = Mix(c.Bg, t.Ink, .08)
	c.Raise, c.Clip = Mix(c.Bg, t.Ink, .125), Mix(c.Bg, t.Ink, .2)
	c.Ink = Readable(t.Ink, end, 4.5, c.Bg, c.Panel, c.Raise, c.Clip)
	for _, ink := range []*Color{&c.Mut, &c.Faint, &c.Run, &c.You, &c.Bad, &c.Done, &c.Vio, &c.Key} {
		*ink = Readable(*ink, c.Ink, 4.5, c.Bg, c.Panel)
	}
	for _, line := range []*Color{&c.Line, &c.Line2, &c.Box, &c.BYou, &c.BRun, &c.BDone, &c.BVio, &c.BadLn} {
		*line = Readable(*line, c.Ink, 3, c.Bg, c.Panel)
	}
	return &c
}

// Readable moves an ink toward another one until it has the contrast on every
// ground. Colours that only the terminal knows stay as they are.
func Readable(ink, to Color, least float64, grounds ...Color) Color {
	for _, bg := range grounds {
		for i := 0; i <= steps && Contrast(ink, bg) < least; i++ {
			ink = Mix(ink, to, float64(i)/steps)
		}
	}
	return ink
}
