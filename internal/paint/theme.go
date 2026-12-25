package paint

// Theme is one set of colours. The names say what a colour is for.
type Theme struct {
	ID    string
	Light bool
	Flat  bool // the terminal's own colours: no grounds, no blends

	Bg, Panel, Raise        Color // the screen, a panel, something to press
	Line, Line2, Box        Color // rules, stronger rules, the border of a plain panel
	Ink, Mut, Faint         Color // text by weight
	Clip                    Color // something to press under the pointer
	Run, You, Bad, Done     Color // works, waits for the person, stuck, finished
	Vio, Key                Color // dates, key letters
	YouBg, BadLn, Sel       Color // a badge, the border of a stuck card, the one strong row
	BYou, BRun, BDone, BVio Color // borders of the panels
	Low, Mid, Full          Color // a meter from empty to full
}

func theme(id string, light bool, c [26]uint32) *Theme {
	return &Theme{ID: id, Light: light,
		Bg: RGB(c[0]), Panel: RGB(c[1]), Raise: RGB(c[2]), Line: RGB(c[3]), Line2: RGB(c[4]), Ink: RGB(c[5]), Mut: RGB(c[6]), Faint: RGB(c[7]), Clip: RGB(c[8]),
		Run: RGB(c[9]), You: RGB(c[10]), Bad: RGB(c[11]), Done: RGB(c[12]), Vio: RGB(c[13]), YouBg: RGB(c[14]), BadLn: RGB(c[15]),
		Sel: RGB(c[16]), Key: RGB(c[17]), Box: RGB(c[18]), BYou: RGB(c[19]), BRun: RGB(c[20]), BDone: RGB(c[21]), BVio: RGB(c[22]),
		Low: RGB(c[23]), Mid: RGB(c[24]), Full: RGB(c[25])}
}

// Themes are the ones the key goes through, in its order.
var Themes = []*Theme{
	// Every line is 3 to 1 from the screen and from a panel, and every text
	// 4.5 to 1 from its ground: a test measures it.
	theme("dem", false, [26]uint32{0x101114, 0x16181d, 0x20232a, 0x5f657a, 0x6f7688, 0xeceef2, 0xa3a8b3, 0x818793, 0x333742,
		0x7fb4ff, 0xf2b54a, 0xff8273, 0x6fd39a, 0xb9a2f7, 0x4a3713, 0xa04c40,
		0x253a5e, 0xf2b54a, 0x646b7d, 0x9a7426, 0x3766a4, 0x2f7f5d, 0x6c58ab, 0xff6b5e, 0xf2c14e, 0x5fd38d}),
	theme("tokyo", false, [26]uint32{0x1a1b26, 0x1f2233, 0x292e42, 0x606c95, 0x747da8, 0xc8d3f5, 0xa3adce, 0x8088ad, 0x3b4261,
		0x7aa2f7, 0xe0af68, 0xf7768e, 0x9ece6a, 0xbb9af7, 0x49391f, 0xaa516c,
		0x28355c, 0xbb9af7, 0x6671a2, 0x94743f, 0x4b6ab9, 0x2f7f86, 0x7562b3, 0xf7768e, 0xe0af68, 0x9ece6a}),
	theme("am", false, [26]uint32{0x1d2021, 0x242625, 0x32302f, 0x766e6a, 0x8d7f74, 0xebdbb2, 0xbdae93, 0x9a8b7b, 0x504945,
		0x93bdb0, 0xfabd2f, 0xfc8a77, 0xb8bb26, 0xde9db0, 0x4d3b0d, 0xc04939,
		0x33402f, 0xfe8725, 0x7e736d, 0x98761c, 0x4b7a85, 0x70791f, 0x975f7e, 0xfb4934, 0xfabd2f, 0xb8bb26}),
	theme("giay", true, [26]uint32{0xfbfaf7, 0xf2efe7, 0xe9e6dd, 0x8e856c, 0x847d6b, 0x1c1d21, 0x575b66, 0x696d78, 0xdcd9d1,
		0x1c5fc4, 0x8a5200, 0xb42a1e, 0x17703f, 0x6b4fc4, 0xf8e2b3, 0xd2604f,
		0xdbe7fb, 0xa83f0c, 0x918975, 0xb07c1e, 0x5584d2, 0x3f946a, 0x8f79d0, 0xc93a2c, 0xb97a00, 0x2c8a55}),
	// Made for eyes that do not tell red from green: blue to yellow, and every
	// state has its own sign besides.
	theme("ro", false, [26]uint32{0x0e1114, 0x151a1f, 0x1f262d, 0x576879, 0x6c7989, 0xf0f2f4, 0xa8b0ba, 0x858e99, 0x333c46,
		0x56b4e9, 0xf0e442, 0xe8743b, 0x2fb894, 0xd58fb8, 0x3f3c12, 0xa44e0b,
		0x1c3042, 0xd58fb8, 0x5e6d7d, 0x8f8829, 0x306c91, 0x1a7a63, 0x925a79, 0xd55e00, 0xf0e442, 0x56b4e9}),
	flat("ansi", Index(4), Index(3), Index(1), Index(2), Index(5), Index(8)),
}

// Mono has no colour at all, for NO_COLOR.
var Mono = flat("mono", Default, Default, Default, Default, Default, Default)

func flat(id string, run, you, bad, done, vio, faint Color) *Theme {
	return &Theme{ID: id, Flat: true, Bg: Default, Panel: Default, Raise: Default, Clip: Invert, Sel: Invert, YouBg: Default,
		Line: faint, Line2: faint, Box: faint, Ink: Default, Mut: Default, Faint: faint,
		Run: run, You: you, Bad: bad, Done: done, Vio: vio, Key: you, BadLn: bad,
		BYou: you, BRun: run, BDone: done, BVio: vio, Low: bad, Mid: you, Full: done}
}

// Named returns a theme of the list, nil when there is none.
func Named(id string) *Theme {
	for _, t := range Themes {
		if t.ID == id {
			return t
		}
	}
	return nil
}

// Amount is the colour of a meter that is t full, 0 to 1.
func (t *Theme) Amount(v float64) Color {
	if v = max(0, min(1, v)); v < .5 {
		return Mix(t.Low, t.Mid, v*2)
	}
	return Mix(t.Mid, t.Full, (v-.5)*2)
}
