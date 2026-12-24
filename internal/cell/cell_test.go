package cell

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestCleanTakesEveryCommandOut(t *testing.T) {
	for in, want := range map[string]string{
		"plain text":                              "plain text",
		"  two\n\tlines  ":                        "two lines",
		"a\x1b[31mred\x1b[0mb":                    "aredb",
		"a\x1b]0;title\x07b\x1b]52;c;QQ==\x1b\\c": "abc",
		"a\u009b2Jb\u009d8;;x\u009cc":             "abc",
		"a\x1bP1$q\x1b\\b\x1bcc\x1b(Bd":           "abcd",
		"x\x1b[?1049h\x1b[6ny":                    "xy",
		"open \x1b]0;never ends":                  "open ]0;never ends",
		"a\rb\bc\x7fd\x00e":                       "a bcde",
		"left\u202eright\u2066x\u200bz":           "leftrightxz",
		"bad \xff\xfe bytes":                      "bad bytes",
		"\u0301\u0301alone":                       "alone",
		"Tiếng Việt, ế":                           "Tiếng Việt, ế",
		"日本\u3000語":                               "日本 語",
		"o" + strings.Repeat("\u0301", 50):        "o" + strings.Repeat("\u0301", 4),
		"👩\u200d💻 \U000e0041x":                    "👩💻 x",
	} {
		if got := Clean(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func FuzzClean(f *testing.F) {
	for _, s := range []string{"a", "\x1b[31m", "\x1b\x1b[31m[31m", "\u009b", "ế\u0301", "\xe2\x80", "\x1b]\x1b]0;\x07"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		c := Clean(s)
		if !utf8.ValidString(c) || Clean(c) != c {
			t.Fatalf("%q -> %q -> %q", s, c, Clean(c))
		}
		for _, r := range c {
			if r < ' ' || r >= 0x7f && r < 0xa0 {
				t.Fatalf("%q keeps %U", s, r)
			}
		}
		for w := range 12 {
			if n := Width(Cut(c, w)); n > w {
				t.Fatalf("%q cut to %d is %d wide", c, w, n)
			}
			for _, l := range Wrap(c, w) {
				if Width(l) > max(w, 2) {
					t.Fatalf("%q wrapped at %d: %q", c, w, l)
				}
			}
		}
	})
}

func TestWidth(t *testing.T) {
	for s, want := range map[string]int{"abc": 3, "Đợi bạn": 7, "Đo\u031b\u0323i ba\u0323n": 7, "日本語": 6, "한국": 4, "\u1112\u1161\u11ab": 2, "✅ ok": 5, "✓ ◆": 3, "🚀": 2, "ｆ": 2} {
		if Width(s) != want {
			t.Errorf("%q: %d, want %d", s, Width(s), want)
		}
	}
}

func TestCutAndWrap(t *testing.T) {
	for _, x := range []struct {
		in   string
		w    int
		want string
	}{{"hello", 5, "hello"}, {"hello you", 7, "hello…"}, {"日本語", 5, "日本…"}, {"日本語", 4, "日…"}, {"ế\u0323a", 1, "…"}, {"abc", 0, ""}} {
		if got := Cut(x.in, x.w); got != x.want {
			t.Errorf("cut %q to %d: %q, want %q", x.in, x.w, got, x.want)
		}
	}
	if got := strings.Join(Wrap("one three abcdefghij 日本語", 5), "|"); got != "one|three|abcde|fghij|日本|語" {
		t.Error(got)
	}
	l := Line{T(You, "ab"), Gap(1), T(Bold, "cdef")}
	if got := l.Cut(5).String(); got != "ab c…" {
		t.Error(got)
	}
	if got := l.Pad(9); got.Width() != 9 || got.String() != "ab cdef" {
		t.Errorf("%q", got)
	}
	var b strings.Builder
	if l.Write(&b, true); b.String() != "\x1b[33mab\x1b[0m \x1b[1mcdef\x1b[0m" {
		t.Errorf("%q", b.String())
	}
}
