package plain_test

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/config"
	"github.com/Huy-Hieuu/quarterdeck/internal/demo"
	"github.com/Huy-Hieuu/quarterdeck/internal/plain"
)

func TestSentencesAndWords(t *testing.T) {
	for in, want := range map[string]int{
		"":                                 0,
		"One.":                             1,
		"Version 1.5 of a.go is out. Go?":  2,
		"Dòng một\nDòng hai.":              2,
		`Nhắn "Được. Làm đi!" cho Minh.`:   1,
		"“One. Two.” she said. Then left.": 2,
		`An open "quote. Two.`:             2,
		`Dana asked "When?" Say Friday.`:   2,
		`An empty "" quote, then “”`:       1,
	} {
		if got := plain.Cut(in); len(got) != want {
			t.Errorf("%q: %q, want %d", in, got, want)
		}
	}
	for in, want := range map[string]int{"Nếu test lỗi, hãy dừng deploy.": 6, `Nhắn "Được rồi, làm đi" cho Minh`: 4, "40 $ / tháng - 12%": 3} {
		if got := plain.Words(in); got != want {
			t.Errorf("%q: %d words, want %d", in, got, want)
		}
	}
	at := strings.TrimSpace(strings.Repeat("chữ ", plain.Sentence))
	if bad := plain.Check(at+". "+at, plain.Sentence, 2); bad != nil {
		t.Error(bad)
	}
	if bad := plain.Check(at+" nữa. Hai. Ba.", plain.Sentence, 2); len(bad) != 2 {
		t.Error(bad)
	}
}

func TestRulesAreFilledIn(t *testing.T) {
	if r := plain.Rules(); strings.ContainsAny(r, "{}") || !strings.Contains(r, "at most 25 words") || !strings.Contains(r, "at most 20 words") {
		t.Error(r)
	}
}

// wrong are the words that the rules replace in a language: "- wait, not stand by".
func wrong(t *testing.T, lang string) *regexp.Regexp {
	var list []string
	en, vi, _ := strings.Cut(plain.Rules(), "In Vietnamese:\n")
	if lang == "vi" {
		en = vi
	}
	for l := range strings.Lines(en) {
		_, words, ok := strings.Cut(strings.TrimSpace(l), ", not ")
		if strings.HasPrefix(l, "- ") && ok {
			for w := range strings.SplitSeq(words, " or ") {
				list = append(list, regexp.QuoteMeta(w))
			}
		}
	}
	if len(list) < 5 {
		t.Fatalf("read only %q from the word list", list)
	}
	return regexp.MustCompile(`(?i)(?:^|[^\p{L}])(` + strings.Join(list, "|") + `)(?:$|[^\p{L}])`)
}

// texts gives every text in a JSON value with the key it stands under.
func texts(key string, v any, each func(key, s string)) {
	switch x := v.(type) {
	case string:
		each(key, x)
	case []any:
		for _, y := range x {
			texts(key, y, each)
		}
	case map[string]any:
		for k, y := range x {
			texts(k, y, each)
		}
	}
}

// The words of the program and the texts of the demo obey the rules they ask
// others to obey.
func TestOurOwnTextsObey(t *testing.T) {
	quoted := regexp.MustCompile(`"[^"]*"|“[^”]*”`)
	look := func(lang, from, key, s string, words int) {
		for _, bad := range plain.Check(s, words, plain.Sentences) {
			t.Errorf("%s %s %s %s: %s", from, lang, key, bad, s)
		}
		if m := wrong(t, lang).FindStringSubmatch(quoted.ReplaceAllString(s, "")); m != nil {
			t.Errorf("%s %s %s: the word list replaces %q: %s", from, lang, key, m[1], s)
		}
	}
	b, err := os.ReadFile("../say/words.json")
	if err != nil {
		t.Fatal(err)
	}
	var all map[string]map[string]any
	if err := json.Unmarshal(b, &all); err != nil {
		t.Fatal(err)
	}
	for lang, w := range all {
		for k, v := range w {
			texts(k, v, func(_, s string) {
				if strings.Contains(s, "|") { // ready questions for the assistant
					return
				}
				look(lang, "words.json", k, s, plain.Step)
			})
		}
	}
	read := strings.Fields("question about needs wait because unsure does gain lose undo now next text then risk why recommend title topic label")
	for lang := range all {
		c := config.Default()
		c.Lang = lang
		b, err := json.Marshal(demo.New(c).Snapshot(time.Now()))
		if err != nil {
			t.Fatal(err)
		}
		var s struct{ Asks, Matters, Plan any }
		if err := json.Unmarshal(b, &s); err != nil {
			t.Fatal(err)
		}
		for _, v := range []any{s.Asks, s.Matters, s.Plan} {
			texts("", v, func(key, s string) {
				if slices.Contains(read, key) {
					look(lang, "demo", key, s, plain.Sentence)
				}
			})
		}
	}
}
