package tty

import (
	"reflect"
	"strings"
	"testing"
)

func TestKeys(t *testing.T) {
	const in = "jế\x1b[A\x1bOB\x1b[5~\r\x7f\x1b[1;5C\x1bx\x1b[200~a\x1b[Ab\r\x1b[201~\x03\x1b\x03\x1b\x1b"
	want := []Key{{Rune: 'j'}, {Rune: 'ế'}, {Name: "up"}, {Name: "down"}, {Name: "pgup"}, {Name: "enter"}, {Name: "backspace"}, {Paste: "a\x1b[Ab\r"}, {Name: "ctrl-c"}, {Name: "esc"}, {Name: "ctrl-c"}, {Name: "esc"}, {Name: "esc"}}
	for _, step := range []int{1, 2, 3, 7, 100} { // a key may arrive in pieces
		var k Keys
		var got []Key
		for i := 0; i < len(in); i += step {
			got = append(got, k.Feed([]byte(in[i:min(i+step, len(in))]))...)
		}
		if !k.Open() {
			t.Error("the last Esc is not open")
		}
		if got = append(got, k.Flush()...); !reflect.DeepEqual(got, want) {
			t.Errorf("in steps of %d:\ngot  %+v\nwant %+v", step, got, want)
		}
	}
}

// What the terminal says about its colours is never typed text, also when it
// comes in pieces with a pause between them.
func TestColours(t *testing.T) {
	const in = "\x1b]11;rgb:0101/1616/2727\x1b\\\x1b]10;rgb:ff/80/0\x07\x1b]4;12;rgb:8282/aaaa/ffff\x07\x1b]4;99;rgb:0/0/0\x07\x1b]4;1;?\x07\x1b]x1"
	want := []Key{{Name: "colour", X: Ground, Seen: 0x011627}, {Name: "colour", X: Ink, Seen: 0xff8000}, {Name: "colour", X: 12, Seen: 0x82aaff}, {Rune: 'x'}, {Rune: '1'}}
	for cut := range len(in) {
		var k Keys
		got := k.Feed([]byte(in[:cut]))
		if says(k.buf) {
			got = append(got, k.Flush()...)
		}
		if got = append(got, k.Feed([]byte(in[cut:]))...); !reflect.DeepEqual(got, want) {
			t.Fatalf("cut at %d:\ngot  %+v\nwant %+v", cut, got, want)
		}
	}
	var k Keys
	if got := k.Feed([]byte("\x1b]11;" + strings.Repeat("9", 80) + "\x07")); len(got) > 1 {
		t.Errorf("a long one gives %+v", got)
	}
}

func TestPointer(t *testing.T) {
	var k Keys
	got := k.Feed([]byte("\x1b[<0;1;1M\x1b[<32;5;6M\x1b[<0;5;6m\x1b[<35;111;32M\x1b[<64;2;3M\x1b[<65;2;3M\x1b[<2;2;3M\x1b[<0;0;0M\x1b[<;;M\x1b[<9999999999;1;1M\x1b[4;7R\x1b[?997;2n\x1b[I\x1b[O\tx"))
	want := []Key{{Name: "press"}, {Name: "drag", X: 4, Y: 5}, {Name: "release", X: 4, Y: 5}, {Name: "move", X: 110, Y: 31}, {Name: "wheel-up", X: 1, Y: 2}, {Name: "wheel-down", X: 1, Y: 2},
		{Name: "place", X: 6, Y: 3}, {Name: "light"}, {Name: "focus"}, {Name: "blur"}, {Name: "tab"}, {Rune: 'x'}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}
