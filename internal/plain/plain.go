// Package plain holds the writing rules for every text the person reads:
// ASD-STE100 Simplified Technical English, and the same rules in Vietnamese.
// The card check, the prompts and "quarterdeck rules" all take them from here.
package plain

import (
	_ "embed"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The limits of the rules.
const (
	Sentence  = 25 // words in a sentence that describes
	Step      = 20 // words in a sentence that tells somebody what to do
	Sentences = 3  // sentences in one text
)

//go:embed rules.txt
var rules string

// Rules is the text of the rules, for a person or a model that writes.
func Rules() string {
	return strings.NewReplacer("{sentence}", strconv.Itoa(Sentence), "{step}", strconv.Itoa(Step), "{sentences}", strconv.Itoa(Sentences)).Replace(rules)
}

var quoted = regexp.MustCompile(`"[^"\n]*"|“[^”\n]*”`)

// Cut gives the sentences of a text. A sentence ends with a sign and a space,
// so a number or the name of a file is not cut. Quoted words are not cut, and
// end the sentence only when they end with a sign and a capital letter follows.
func Cut(s string) (out []string) {
	from := 0
	add := func(to int) {
		if x := strings.TrimSpace(s[from:to]); x != "" {
			out = append(out, x)
		}
		from = to
	}
	quotes := quoted.FindAllStringIndex(s, -1)
	for i := 0; i < len(s); i++ {
		if len(quotes) > 0 && i == quotes[0][0] {
			end := quotes[0][1]
			last, _ := utf8.DecodeLastRuneInString(strings.TrimRight(s[i:end], `"”`))
			rest, spaced := strings.CutPrefix(s[end:], " ")
			next, _ := utf8.DecodeRuneInString(rest)
			if i, quotes = end-1, quotes[1:]; spaced && strings.ContainsRune(".?!", last) && unicode.IsUpper(next) {
				add(end)
			}
			continue
		}
		if s[i] == '\n' || strings.IndexByte(".?!", s[i]) >= 0 && i+1 < len(s) && s[i+1] == ' ' {
			add(i + 1)
		}
	}
	add(len(s))
	return out
}

// Words counts the words of a sentence. Quoted words count as one, because the
// writer may not change them.
func Words(s string) (n int) {
	for _, w := range strings.Fields(quoted.ReplaceAllString(s, " quote ")) {
		if strings.ContainsFunc(w, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) {
			n++
		}
	}
	return n
}

// Check says what is too long in a text, with at most words in a sentence and
// at most sentences in the text. It is empty when the text is fine.
func Check(s string, words, sentences int) (out []string) {
	list := Cut(s)
	if len(list) > sentences {
		out = append(out, fmt.Sprintf("has %d sentences, at most %d", len(list), sentences))
	}
	for _, x := range list {
		if n := Words(x); n > words {
			out = append(out, fmt.Sprintf("has a sentence of %d words, at most %d", n, words))
		}
	}
	return out
}
