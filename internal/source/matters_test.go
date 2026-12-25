package source

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/Huy-Hieuu/quarterdeck/internal/model"
)

// A matters file is read as the README says. What has no id or no words is
// left out and counted, and nothing in it can command a terminal.
func TestMatters(t *testing.T) {
	list, bad, err := Matters([]byte(`{"matters": [
	  {"id": "dana", "title": "Dana\u001b[2J Cakes", "group": "Clients", "with": "Dana", "now": "It waits.", "match": ["Dana Cakes", " "],
	   "at": "2026-12-24T14:13:00+07:00", "seen": 99,
	   "items": [
	    {"id": "a", "kind": "draft", "text": "Answer", "body": "Line one\r\nLine\ttwo\u0007", "at": 1798096380},
	    {"id": "b", "kind": "link", "text": "", "url": "https://docs.example.com/offer"},
	    {"id": "c", "kind": "link", "text": "bad", "url": "javascript:alert(1)"},
	    {"id": "d", "kind": "a kind of tomorrow", "text": "still worth reading"},
	    {"id": "a", "kind": "said", "text": "the same id again"},
	    {"id": "", "kind": "said", "text": "no id"},
	    {"id": "e", "kind": "said", "text": "  "}
	   ]},
	  {"id": "dana", "title": "Twice"},
	  {"id": "none", "title": ""},
	  {"id": "plain", "title": "Plain", "at": 5}
	]}`))
	if err != nil || bad != 5 || len(list) != 2 {
		t.Fatalf("%d matters, %d left out, %v", len(list), bad, err)
	}
	m := list[0]
	if m.Title != "Dana Cakes" && m.Title != "Dana[2J Cakes" || strings.ContainsRune(m.Title, 0x1b) || m.Seen != 0 || len(m.Match) != 1 || m.At != 1798096380 {
		t.Fatalf("the matter is %+v", m)
	}
	if len(m.Items) != 4 || m.Items[0].Body != "Line one\nLine two" || m.Items[0].At != 1798096380 {
		t.Fatalf("the items are %+v", m.Items)
	}
	if x := m.Items[1]; x.Text != "https://docs.example.com/offer" || x.URL != x.Text {
		t.Errorf("a link without words: %+v", x)
	}
	if x := m.Items[2]; x.URL != "" || x.Text != "bad" {
		t.Errorf("an address that is no web address: %+v", x)
	}
	if x := m.Items[3]; x.Kind != "note" {
		t.Errorf("a kind nobody knows is %q", x.Kind)
	}
	if list[1].At != 5 {
		t.Errorf("seconds are read as %d", list[1].At)
	}

	for _, broken := range []string{"", "{", `{"matters": 5}`} {
		if _, _, err := Matters([]byte(broken)); err == nil {
			t.Errorf("%q is read without a word", broken)
		}
	}
	// A time nobody can read costs the time, not the file: the writer may be
	// a script, or a model that writes a number its own way.
	odd := `{"matters": [{"id": "a", "title": "A", "at": "yesterday", "items": [
		{"id": "f", "text": "seconds with a point", "at": 1798096380.75},
		{"id": "s", "text": "a number in a string", "at": "1798096380"},
		{"id": "n", "text": "no time at all", "at": null},
		{"id": "x", "text": "far too large", "at": 99999999999999999999}]}]}`
	list, bad, err = Matters([]byte(odd))
	if err != nil || bad != 0 || len(list) != 1 || list[0].At != 1798096380 || len(list[0].Items) != 4 {
		t.Fatalf("odd times: %v, %d left out, %+v", err, bad, list)
	}
	for i, want := range []int64{1798096380, 1798096380, 0, 0} {
		if at := list[0].Items[i].At; at != want {
			t.Errorf("item %s is at %d, want %d", list[0].Items[i].ID, at, want)
		}
	}
	if list, bad, err := Matters([]byte(`{"matters": []}`)); err != nil || bad != 0 || len(list) != 0 {
		t.Errorf("an empty list: %v %d %v", list, bad, err)
	}
	// A writer that failed politely is a failed read, so that what was read
	// before stays: only an empty list says that there are no matters.
	for _, polite := range []string{`{}`, `null`, `{"error": "no token"}`, `{"matter": []}`, `{"matters": [{"title": "no id"}]}`} {
		if list, _, err := Matters([]byte(polite)); err == nil {
			t.Errorf("%s reads as %d matters without an error", polite, len(list))
		}
	}
}

// What is cut from a matter with too many items is what matters least: what
// waits stays, however old it is, and what is over goes first.
func TestWhatWaitsIsNotCut(t *testing.T) {
	var b strings.Builder
	b.WriteString(`{"matters": [{"id": "m", "title": "M", "items": [`)
	b.WriteString(`{"id": "old-todo", "kind": "you", "text": "sign it", "at": 5},{"id": "old-draft", "kind": "draft", "text": "a reply", "at": 6},{"id": "over", "kind": "you", "text": "done long ago", "at": 99999, "done": true}`)
	for i := range maxItems {
		fmt.Fprintf(&b, `,{"id": "n%d", "kind": "note", "text": "a note", "at": %d}`, i, 1000+i)
	}
	b.WriteString(`]}]}`)
	list, bad, err := Matters([]byte(b.String()))
	if err != nil || len(list) != 1 || len(list[0].Items) != maxItems || bad != 3 {
		t.Fatalf("%v, %d left out, %d items", err, bad, len(list[0].Items))
	}
	has := func(id string) bool {
		return slices.ContainsFunc(list[0].Items, func(x model.Item) bool { return x.ID == id })
	}
	if !has("old-todo") || !has("old-draft") || has("over") || has("n0") || !has("n2") {
		t.Errorf("kept: todo %v, draft %v, what is over %v, the oldest note %v, a newer one %v", has("old-todo"), has("old-draft"), has("over"), has("n0"), has("n2"))
	}
}

// More than the view can show is cut, the newest stay.
func TestMattersAreCut(t *testing.T) {
	var b strings.Builder
	b.WriteString(`{"matters": [{"id": "m", "title": "M", "items": [`)
	for i := range maxItems + 50 {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"id": "i%d", "kind": "note", "text": "%s", "at": %d}`, i, strings.Repeat("w", maxWords+30), 1000+i)
	}
	b.WriteString(`]}]}`)
	list, bad, err := Matters([]byte(b.String()))
	if err != nil || bad != 50 || len(list) != 1 || len(list[0].Items) != maxItems || list[0].Items[0].ID != "i50" {
		t.Fatalf("%v, %d left out, %d items from %s", err, bad, len(list[0].Items), list[0].Items[0].ID)
	}
	if x := list[0].Items[0]; len([]rune(x.Text)) != maxWords || !strings.HasSuffix(x.Text, "…") {
		t.Errorf("a line of %d runes", len([]rune(x.Text)))
	}
}
