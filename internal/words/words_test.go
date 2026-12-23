package words

import "testing"

// Invented lines in the shapes that agents really write.
func TestPlainExamples(t *testing.T) {
	tests := []struct {
		name  string
		raw   string
		state string
		wait  string
		until int64
		want  Sentence
	}{
		{
			name:  "running, filler and helper mark dropped",
			raw:   "working [corr=0a1b2c] [at=1780000500]: Started. Step 1 (index and names on dev) goes through its last test; the page follows today. DEV only. (via-helper)",
			state: "run",
			want:  Sentence{Text: "Step 1 (index and names on dev) goes through its last test"},
		},
		{
			name:  "waiting, bookkeeping clauses dropped, link becomes a chip",
			raw:   "paused [at=1780001000]: relaunched by the night job; worktree clean at 0123456789a (SHOP-31), inbox empty, Git ssh timed out on the train; still waiting for a second look at https://git.example.com/c/shop/+/2050 patch set 2 by ana/ben/kim",
			state: "wait",
			want: Sentence{Text: "Waiting for a second look at 2050 by ana/ben/kim",
				Links: []Link{{"2050", "https://git.example.com/c/shop/+/2050"}}},
		},
		{
			name:  "waiting for a time",
			raw:   "paused [wait=dev-window] [at=1780002000]: Load test of PS5 booked for 2 Jun 07:30-08:30, needs a word from the first mate until 2026-06-02T00:30Z",
			state: "wait", wait: "dev-window", until: 1780360200,
			want: Sentence{Text: "Load test booked for 2 Jun 07:30-08:30, needs a word from the first mate"},
		},
		{
			name:  "decision, cut in the options",
			raw:   "needs-decision [key=old-jobs] [at=1780003000]: 2 of 5 night jobs still fail, the shop is not touched. Options: (a) recommended: remove all 5 jobs, frees their disks (9/7/4); (b) kee",
			state: "you",
			want:  Sentence{Text: "2 of 5 night jobs still fail, the shop is not touched"},
		},
		{
			name:  "finished, the warning is kept",
			raw:   "done [at=1780004000]: PR https://git.example.com/shop/pull/77 published for review, patch set 3 (refs/changes/77/77/3, abcdef01234) with both cart fixes, every test green; NOTE staging sends real mail: empty_cart writes to the customer.",
			state: "done",
			want: Sentence{Text: "PR #77 published for review with both cart fixes, every test green",
				Note:  "Staging sends real mail: empty_cart writes to the customer",
				Links: []Link{{"#77", "https://git.example.com/shop/pull/77"}}},
		},
		{
			name:  "waiting for a go",
			raw:   "paused [wait=uat-go] [at=1780005000]: SHOP-42 waiting for a yes to the new address (option B). The old one stays until then.",
			state: "wait", wait: "uat-go",
			want: Sentence{Text: "SHOP-42 waiting for a yes to the new address (option B)"},
		},
		{
			name:  "cut in the middle of a word",
			raw:   "needs-decision [key=sync-right] [at=1780006000]: The import stopped at the first file: no right to read it. No row, no copy. Need: Hosting lets kim read that folder (mail is written: data/import-",
			state: "you",
			want:  Sentence{Text: "The import stopped at the first file: no right to read it", Cut: true},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l, ok := Parse(tt.raw)
			if !ok {
				t.Fatal("line not parsed")
			}
			if l.State() != tt.state || l.Wait != tt.wait || l.Until != tt.until {
				t.Errorf("state %q wait %q until %d, want %q %q %d", l.State(), l.Wait, l.Until, tt.state, tt.wait, tt.until)
			}
			got := Plain(l.Text)
			if got.Text != tt.want.Text {
				t.Errorf("text\n got %q\nwant %q", got.Text, tt.want.Text)
			}
			if got.Note != tt.want.Note {
				t.Errorf("note\n got %q\nwant %q", got.Note, tt.want.Note)
			}
			if got.Cut != tt.want.Cut && tt.want.Cut {
				t.Error("cut text not marked")
			}
			if len(got.Links) != len(tt.want.Links) || len(got.Links) > 0 && got.Links[0] != tt.want.Links[0] {
				t.Errorf("links %v, want %v", got.Links, tt.want.Links)
			}
		})
	}
	// Example eight has no status line at all.
	if _, ok := Parse(""); ok {
		t.Error("an empty line must not parse")
	}
}

func TestParseTagOrder(t *testing.T) {
	for _, raw := range []string{
		"blocked [key=vpn] [at=100]: no route",
		"blocked [at=100] [key=vpn]: no route",
		"blocked: [key=vpn] [at=100]: no route",
	} {
		l, ok := Parse(raw)
		if !ok || l.Verb != "blocked" || l.Key != "vpn" || l.At != 100 || l.Text != "no route" {
			t.Errorf("%q parsed as %+v ok=%v", raw, l, ok)
		}
	}
	for _, raw := range []string{"- a list item", "Working on it", "working: no time", "note"} {
		if _, ok := Parse(raw); ok {
			t.Errorf("%q must not parse", raw)
		}
	}
}

func TestSafeLink(t *testing.T) {
	for _, bad := range []string{"javascript:alert(1)", "file:///etc/passwd", "data:text/html,x", "//host/x", "https://user:pw@host/x", "/data/report.md"} {
		if l, ok := SafeLink(bad); ok {
			t.Errorf("%q accepted as %v", bad, l)
		}
	}
	if l, ok := SafeLink("https://example.com/a/pull/12"); !ok || l.Label != "#12" {
		t.Errorf("got %v %v", l, ok)
	}
}

func TestShort(t *testing.T) {
	for in, want := range map[string]string{
		"Order search: names with accents on DEV (SHOP-43)": "Order search",
		"Decide: delete the old price list":                 "Delete the old price list",
		"SHOP-44 Cart page shows empty rows on DEV or UAT":  "Cart page shows empty rows",
		"Read the invoice":                                  "Read the invoice",
	} {
		if got := Short(in); got != want {
			t.Errorf("Short(%q) = %q, want %q", in, got, want)
		}
	}
}
