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

// A draft that only the person can send is a chore, as a page to sign is.
func TestADraftCanBeAChore(t *testing.T) {
	x := model.Item{ID: "a", Kind: model.ItemDraft, Text: "Tell the bank", Body: "Hello", Do: "Send it from your mailbox"}
	if !item(&x) || !x.Chore() {
		t.Errorf("no chore: %+v", x)
	}
	x = model.Item{ID: "a", Kind: model.ItemNote, Text: "A fact", Do: "Sign"}
	if !item(&x) || x.Do != "" {
		t.Errorf("a note is nothing to do: %+v", x)
	}
}

// A question is shown with its parts only when a person can answer it. Else its
// words stay as they were written, and nothing is made up for what is missing.
func TestQuestionsOfAMatter(t *testing.T) {
	read := func(kind, more, parts string) (model.Item, int) {
		t.Helper()
		list, bad, err := Matters([]byte(`{"matters": [{"id": "m", "title": "M", "items": [{"id": "x", "kind": "` + kind + `", "text": "All of the words"` + more + `, "ask": ` + parts + `}]}]}`))
		if err != nil || len(list) != 1 || len(list[0].Items) != 1 {
			t.Fatalf("%s: %v, %+v", parts, err, list)
		}
		return list[0].Items[0], bad
	}
	good, bad := read("you", "", `{"kind": "choose", "q": "Which plan?\u001b[2J", "because": "Enough.", "undo": "yes", "measure": "orders", "need": 25,
		"options": [{"label": "Small", "value": 20}, {"label": "Middle", "reply": "take the middle one", "recommended": true, "value": 50}]}`)
	if q := good.Ask; bad != 0 || q == nil || strings.ContainsRune(q.Q, 0x1b) || q.Options[0].Label != "Middle" || !q.Options[0].Recommended || q.Options[1].Reply != "Small" || q.Options[1].Value == nil || q.Need != 25 {
		t.Fatalf("a good one: %+v, %d left out", good.Ask, bad)
	}
	for name, c := range map[string]struct{ kind, more, parts string }{
		"no answers":            {"you", "", `{"q": "Which?"}`},
		"no question":           {"you", "", `{"options": [{"label": "A"}]}`},
		"two that say the same": {"you", "", `{"q": "Which?", "options": [{"label": "A", "reply": "x"}, {"label": "B", "reply": "x"}]}`},
		"an answer of no words": {"you", "", `{"q": "Which?", "options": [{"label": " "}]}`},
		"a message not shown":   {"draft", "", `{"kind": "send", "q": "Send it?", "options": [{"label": "Send"}]}`},
	} {
		if x, bad := read(c.kind, c.more, c.parts); x.Ask != nil || x.Text != "All of the words" || bad != 1 || !x.Asks() && c.kind == "you" {
			t.Errorf("%s: %+v, %d left out", name, x, bad)
		}
	}
	if x, bad := read("draft", `, "body": "Hello"`, `{"kind": "send", "q": "Send it?", "options": [{"label": "Send"}]}`); x.Ask == nil || bad != 0 {
		t.Errorf("a message that is shown: %+v", x)
	}
	x, _ := read("you", "", `{"q": "Which?", "undo": "maybe", "because": "Both.", "measure": "orders", "need": 5, "options": [{"label": "A", "recommended": true, "value": 1}, {"label": "B", "recommended": true}]}`)
	if q := x.Ask; q == nil || q.Options[0].Recommended || q.Options[1].Recommended || q.Because != "" || q.Undo != "" || q.Options[0].Value != nil || q.Need != 0 {
		t.Errorf("two recommended, an undo nobody knows and a number alone: %+v", q)
	}
	for _, odd := range []string{`"words"`, `5`, `null`, `[]`, `{"q": "Which?", "need": "many", "options": [{"label": "A"}]}`} {
		if x, _ := read("you", "", odd); x.Ask != nil || !x.Asks() {
			t.Errorf("%s: %+v", odd, x)
		}
	}
}
