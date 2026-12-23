package records

import (
	"reflect"
	"testing"
	"unicode/utf8"
)

func TestParseUpperFields(t *testing.T) {
	r := Parse("QUESTION: Which of the 4 old report jobs may go? WAITS: The jobs keep running at night. No customer sees them. RECOMMEND: A: stop all 4 this week. ANSWER: 'A', 'B' (keep the billing one, stop the other 3) or 'C' (leave). LINK: data/old-jobs/report.md")
	if r.Question != "Which of the 4 old report jobs may go?" || r.Path != "data/old-jobs/report.md" {
		t.Errorf("got %+v", r)
	}
	if r.Waits != "The jobs keep running at night. No customer sees them." {
		t.Errorf("waits %q", r.Waits)
	}
	want := []Option{
		{Label: "Stop all 4 this week", Reply: "A", Rec: true},
		{Label: "Keep the billing one, stop the other 3", Reply: "B"},
		{Label: "Leave", Reply: "C"},
	}
	if !reflect.DeepEqual(r.Options, want) {
		t.Errorf("options\n got %+v\nwant %+v", r.Options, want)
	}
}

func TestParseLineFields(t *testing.T) {
	r := Parse("Question: Import the missing week again?\nWhile it waits: The chart has a gap in May.\nRecommended: Skip it unless the gap hurts.\nShort answer: leave the gap / import\nLink: https://example.com/runs/12")
	if len(r.Options) != 2 || r.Options[0].Reply != "leave the gap" || r.Options[1].Reply != "import" || r.Options[0].Rec || r.Options[1].Rec {
		t.Errorf("options %+v", r.Options)
	}
	if len(r.Links) != 1 || r.Links[0].URL != "https://example.com/runs/12" {
		t.Errorf("links %+v", r.Links)
	}
	if r.Recommend != "Skip it unless the gap hurts" {
		t.Errorf("recommend %q", r.Recommend)
	}
}

func TestParseOptionLists(t *testing.T) {
	tests := []struct {
		text    string
		replies []string
		rec     int // -1: none
	}{
		{"0 of 5 jobs rolled out. Options: (a) recommended: remove all 5 jobs, frees their disks (9/7/4); (b) kee", []string{"a"}, 0},
		{"Which store? Options: a - keep the file; b - use the new table. Recommended: b", []string{"a", "b"}, 1},
		{"Two laptops have old tools. A (rec) save the settings, then update both; B wait for the new ones.", []string{"A", "B"}, 0},
		{"Clean the photo folder? Options: yes (start now) / later / no. Recommended: yes.", []string{"yes", "later", "no"}, 0},
		{"Question: stop the old newsletter? Short answer: \"stop\", or name a reader.", []string{"stop"}, -1},
		{"QUESTION: Print the long menu? RECOMMEND: A: print it. ANSWER: 'A' and a page count, or 'D' (keep the short one).", []string{"A", "D"}, 0},
		{"QUESTION: Will you taste the sample? RECOMMEND: Taste it today. ANSWER: Your verdict, or 'drop it'.", []string{"drop it"}, -1},
		{"Question: Paint the sign green? Recommended: Yes, green. Short answer: yes", []string{"yes"}, 0},
		{"QUESTION: Is the poster good? RECOMMEND: Drop it. ANSWER: 'print', 'edits: ...' or 'drop'.", []string{"print", "edits", "drop"}, 2},
		{"Waiting for the printer of the poster, all other work goes on.", nil, -1},
		{"A board is ready and B is not.", nil, -1},
	}
	for _, tt := range tests {
		r := Parse(tt.text)
		var got []string
		rec := -1
		for i, o := range r.Options {
			got = append(got, o.Reply)
			if o.Rec {
				rec = i
			}
			if o.Label == "" {
				t.Errorf("%q: option %q has no label", tt.text, o.Reply)
			}
		}
		if !reflect.DeepEqual(got, tt.replies) || rec != tt.rec {
			t.Errorf("%q\n got %v rec %d\nwant %v rec %d", tt.text, got, rec, tt.replies, tt.rec)
		}
	}
	r := Parse("QUESTION: Print the long menu? RECOMMEND: A: print it. ANSWER: 'A' and a page count, or 'D' (keep the short one).")
	if !r.Options[0].Input || r.Options[1].Input {
		t.Errorf("only the first option needs a value: %+v", r.Options)
	}
}

func TestParseSettled(t *testing.T) {
	r := Parse("PROVEN DONE, a yes ends it. Asked: Cancel the double orders. Proof (checked 2026-05-23): all 6 are cancelled. Link: https://example.com/c/9")
	if !r.Settled || r.Question != "Cancel the double orders" || r.Options != nil {
		t.Errorf("got %+v", r)
	}
}

func TestParseNeed(t *testing.T) {
	r := Parse("The import stopped at the first file. No row, no copy. Need: Hosting lets kim read that folder (mail is written: data/import-")
	if r.Question != "Hosting lets kim read that folder" || !r.Cut || r.Options != nil {
		t.Errorf("got %+v", r)
	}
}

func TestParseAboutAndStopped(t *testing.T) {
	r := Parse("QUESTION: Send it? ABOUT: Dana waits for a price. ANSWER: 'send' or 'change the price to' and a number (the PDF is updated first)")
	if r.About != "Dana waits for a price" || len(r.Options) != 2 || r.Options[0].Input || !r.Options[1].Input || r.Options[1].Detail == "" {
		t.Errorf("%+v", r)
	}
	for text, want := range map[string]bool{
		"Work stopped by Dana, nothing to publish": true, "parked per Dana 2026-05-02": true, "Should the job be stopped by noon?": false,
	} {
		if Parse(text).Settled != want {
			t.Errorf("%q: settled is not %v", text, want)
		}
	}
	if r := Parse("Who adds the key? A (suggested): Dana adds it by hand; B: the platform team adds it encrypted."); len(r.Options) != 2 || !r.Options[0].Rec || r.Options[0].Label != "Dana adds it by hand" {
		t.Errorf("%+v", r.Options)
	}
}

// Any text may stand in a record: the parser must not stop on it or cut a
// letter in half.
func FuzzParse(f *testing.F) {
	for _, s := range []string{
		"QUESTION: Go? WAITS: x RECOMMEND: \u212a: yes. ANSWER: 'k' or 'no' DUE: 2026-06-10 MINUTES: 5 LINK: data/x.md",
		"QUESTION: Go? RECOMMEND: \u0130\u0130. ANSWER: '\u0130\u0130' or 'B' (keep)",
		"Who adds it? A (suggested): Dana; B: the team (or nobody",
		"Options: (a) one, (b) two. Recommended: (a)", "' ' ( : ? A: B:",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		r := Parse(s)
		if !utf8.ValidString(s) {
			return
		}
		all := []string{r.Question, r.About, r.Waits, r.Recommend, r.Path, r.Due}
		for _, o := range r.Options {
			all = append(all, o.Label, o.Detail, o.Reply)
		}
		for _, v := range all {
			if !utf8.ValidString(v) {
				t.Errorf("%q cuts a letter of %q", v, s)
			}
		}
	})
}
