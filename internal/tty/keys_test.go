package tty

import (
	"reflect"
	"testing"
)

func TestKeys(t *testing.T) {
	const in = "jế\x1b[A\x1bOB\x1b[5~\r\x7f\x1b[1;5C\x1bx\x1b[200~a\x1b[Ab\r\x1b[201~\x03\x1b\x1b"
	want := []Key{{Rune: 'j'}, {Rune: 'ế'}, {Name: "up"}, {Name: "down"}, {Name: "pgup"}, {Name: "enter"}, {Name: "backspace"}, {Paste: "a\x1b[Ab\r"}, {Name: "ctrl-c"}, {Name: "esc"}, {Name: "esc"}}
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
