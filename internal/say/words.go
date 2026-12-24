// Package say puts facts into words, in English and Vietnamese. The words are
// in one file, words.json: the web page and the terminal both read it.
package say

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"sync"
)

//go:embed words.json
var file []byte

// Units are the endings of a length of time.
type Units struct{ Min, H, Day, Days string }

// Words is one language.
type Words struct {
	Lang                      string
	raw                       json.RawMessage
	text                      map[string]string // the plain entries of the file
	Waits, Err                map[string]string
	Steps, Chips              []string
	units                     Units
	weekday, weekdayLong, mon []string
	question                  []*regexp.Regexp
}

var languages = sync.OnceValue(func() map[string]*Words {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(file, &raw); err != nil {
		panic(err) // the file is part of the program
	}
	out := map[string]*Words{}
	for lang, b := range raw {
		var all map[string]json.RawMessage
		var x struct {
			Waits, Err                           map[string]string
			Steps, Chips, Wd, Wdl, Mon, Question []string
			Units                                Units
		}
		if err := json.Unmarshal(b, &all); err != nil {
			panic(err)
		}
		if err := json.Unmarshal(b, &x); err != nil {
			panic(err)
		}
		w := &Words{Lang: lang, raw: b, text: map[string]string{}, Waits: x.Waits, Err: x.Err, Steps: x.Steps, Chips: x.Chips,
			units: x.Units, weekday: x.Wd, weekdayLong: x.Wdl, mon: x.Mon}
		for k, v := range all {
			var s string
			if json.Unmarshal(v, &s) == nil {
				w.text[k] = s
			}
		}
		for _, p := range x.Question {
			w.question = append(w.question, regexp.MustCompile(p))
		}
		out[lang] = w
	}
	return out
})

// In returns the words of a language, English when it is not known.
func In(lang string) *Words {
	if w := languages()[lang]; w != nil {
		return w
	}
	return languages()["en"]
}

// Script is the file as a module for the web page.
func (w *Words) Script() []byte { return fmt.Appendf(nil, "export default %s;\n", w.raw) }

// T returns the words for key. The pairs fill its {places}.
func (w *Words) T(key string, pairs ...string) string {
	s, ok := w.text[key]
	if !ok {
		return key
	}
	for i := 0; i+1 < len(pairs); i += 2 {
		s = strings.ReplaceAll(s, "{"+pairs[i]+"}", pairs[i+1])
	}
	return s
}

var wordRe = regexp.MustCompile(`[\p{L}\p{N}]+`)

// IsQuestion tells a question from a reply, with and without accents.
func (w *Words) IsQuestion(s string) bool {
	if strings.HasSuffix(strings.TrimSpace(s), "?") {
		return true
	}
	plain := strings.Join(wordRe.FindAllString(strings.ToLower(bare(s)), -1), " ")
	for _, p := range w.question {
		if p.MatchString(plain) {
			return true
		}
	}
	return false
}

var accents = func() map[rune]rune {
	m := map[rune]rune{}
	for base, list := range map[rune]string{
		'a': "àáảãạăằắẳẵặâầấẩẫậ", 'e': "èéẻẽẹêềếểễệ", 'i': "ìíỉĩị", 'o': "òóỏõọôồốổỗộơờớởỡợ",
		'u': "ùúủũụưừứửữự", 'y': "ỳýỷỹỵ", 'd': "đ",
	} {
		for _, r := range list {
			m[r] = base
		}
	}
	return m
}()

// bare takes the accents off Vietnamese letters, composed or not.
func bare(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 0x300 && r <= 0x36f {
			return -1
		}
		if b, ok := accents[r]; ok {
			return b
		}
		return r
	}, strings.ToLower(s))
}
