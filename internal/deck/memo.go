package deck

import (
	"strings"

	"github.com/Huy-Hieuu/quarterdeck/internal/records"
	"github.com/Huy-Hieuu/quarterdeck/internal/words"
)

// Memo keeps what was read out of a text, because almost every text is the
// same in the next snapshot. A text that is gone is forgotten one build later.
// The zero value is ready. It is not safe for two builds at once, and what it
// returns is shared: do not change the lists inside.
type Memo struct {
	sentences memo[words.Sentence]
	records   memo[records.Record]
}

type memo[V any] struct{ last, now map[string]V }

func (m *memo[V]) turn() { m.last, m.now = m.now, make(map[string]V, len(m.now)) }

func (m *memo[V]) get(text string, read func(string) V) V {
	v, ok := m.now[text]
	if ok {
		return v
	}
	if v, ok = m.last[text]; !ok {
		v = read(text)
	}
	m.now[text] = v
	return v
}

func (m *Memo) sentence(text string) words.Sentence { return m.sentences.get(clip(text), words.Plain) }
func (m *Memo) record(text string) records.Record   { return m.records.get(clip(text), records.Parse) }

// clip keeps the part of a text that is worth parsing: the time the parsers
// take grows faster than the text, and no real record is this long.
func clip(s string) string {
	const longest = 16 << 10
	if len(s) <= longest {
		return s
	}
	return strings.ToValidUTF8(s[:longest], "")
}
