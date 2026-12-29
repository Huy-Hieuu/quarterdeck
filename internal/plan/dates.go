package plan

import (
	"bytes"
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
)

const (
	stamp   = "2006-01-02T15:04"
	dayOnly = "2006-01-02"

	maxBook  = 4 << 20
	maxTitle = 200
	maxDates = 500 // open ones; no person has more
	maxDone  = 300 // ticked off ones that are still shown, the newest
)

// entry is one line of dates.jsonl. The last one of an id says what is true.
type entry struct {
	ID    string  `json:"id"`
	Add   string  `json:"add,omitempty"`
	Edit  string  `json:"edit,omitempty"`
	Done  string  `json:"done,omitempty"`
	Gone  string  `json:"gone,omitempty"`
	Raw   string  `json:"raw,omitempty"`
	When  *string `json:"when"`
	Title string  `json:"title,omitempty"`
}

// MarshalJSON leaves the date out of a line that only ends one.
func (e entry) MarshalJSON() ([]byte, error) {
	type full entry
	if e.Add != "" || e.Edit != "" {
		return json.Marshal(full(e))
	}
	return json.Marshal(struct {
		ID   string `json:"id"`
		Done string `json:"done,omitempty"`
		Gone string `json:"gone,omitempty"`
	}{e.ID, e.Done, e.Gone})
}

// Book is the file of the person's own dates. Only quarterdeck writes it, one
// line for each action, and only the owner of the state folder does. An empty
// path keeps everything in memory. It is not safe for two callers at once.
type Book struct {
	Path string

	last  map[string]entry
	words map[string]entry // the last line of each id that has its words
	ids   []string
	size  int64
	at    time.Time
	read  bool
}

// ErrNoDate says that there is no open date with this id.
var ErrNoDate = errors.New("no such date")

// load reads the file again when somebody else changed it.
func (b *Book) load() error {
	if b.last == nil {
		b.empty()
	}
	if b.Path == "" {
		return nil
	}
	f, err := os.OpenFile(b.Path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if errors.Is(err, os.ErrNotExist) {
		if b.read {
			b.empty()
		}
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() || fi.Size() > maxBook {
		return errors.New(b.Path + ": not a small regular file")
	}
	if b.read && fi.Size() == b.size && fi.ModTime().Equal(b.at) {
		return nil
	}
	all, err := io.ReadAll(io.LimitReader(f, maxBook))
	if err != nil {
		return err
	}
	b.empty()
	for line := range bytes.Lines(all) {
		var e entry
		if json.Unmarshal(line, &e) == nil && e.ID != "" { // half a line after a crash is lost, nothing else
			b.put(e)
		}
	}
	b.size, b.at, b.read = fi.Size(), fi.ModTime(), true
	return nil
}

func (b *Book) empty() {
	b.last, b.words, b.ids, b.size, b.read = map[string]entry{}, map[string]entry{}, nil, 0, false
}

func (b *Book) put(e entry) {
	switch {
	case e.Title != "":
		b.words[e.ID] = e
	case e.Gone != "" && fromFile(e.ID): // what was said here about it is taken back
		delete(b.words, e.ID)
	}
	if _, ok := b.last[e.ID]; !ok {
		b.ids = append(b.ids, e.ID)
	}
	b.last[e.ID] = e
}

func (b *Book) write(e entry) error {
	if b.Path != "" {
		line, err := json.Marshal(e)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(b.Path), 0o700); err != nil {
			return err
		}
		f, err := os.OpenFile(b.Path, os.O_RDWR|os.O_CREATE|os.O_APPEND|syscall.O_NOFOLLOW, 0o600)
		if err != nil {
			return err
		}
		defer f.Close()
		// A crash may have left half a line. It must not swallow this one.
		if fi, err := f.Stat(); err == nil && fi.Size() > 0 {
			var c [1]byte
			if _, err := f.ReadAt(c[:], fi.Size()-1); err == nil && c[0] != '\n' {
				line = append([]byte("\n"), line...)
			}
		}
		if _, err := f.Write(append(line, '\n')); err != nil {
			return err
		}
		if err := f.Sync(); err != nil {
			return err
		}
		b.read = false // the next load takes the new size
	}
	b.put(e)
	return nil
}

func when(l Line) *string {
	if l.When.IsZero() {
		return nil
	}
	s := l.When.Format(dayOnly)
	if l.Timed {
		s = l.When.Format(stamp)
	}
	return &s
}

// Add keeps a line of words as a new date and returns its id.
func (b *Book) Add(raw, lang string, now time.Time) (string, error) {
	if err := b.load(); err != nil {
		return "", err
	}
	if len(b.open(now)) >= maxDates {
		return "", errors.New("too many dates")
	}
	id := make([]byte, 5)
	rand.Read(id)
	e := entry{ID: "d" + hex.EncodeToString(id), Add: now.Format(stamp), Raw: cell.Clean(raw)}
	e.words(raw, lang, now)
	return e.ID, b.write(e)
}

func (e *entry) words(raw, lang string, now time.Time) {
	l := Parse(raw, now, lang)
	if e.When, e.Title = when(l), l.Title; e.Title == "" {
		e.Title = cell.Clean(raw)
	}
	e.Title = cell.Cut(e.Title, maxTitle)
}

// Edit gives an open date new words. The date may come from the work file: that
// file is not ours, so what changed is noted here.
func (b *Book) Edit(d model.Date, raw, lang string, now time.Time) error {
	e := entry{ID: d.ID, Edit: now.Format(stamp), Raw: cell.Clean(raw)}
	e.words(raw, lang, now)
	return b.write(e)
}

// Move gives an open date a new time and keeps its words.
func (b *Book) Move(d model.Date, to, now time.Time) error {
	return b.write(entry{ID: d.ID, Edit: now.Format(stamp), Raw: d.Raw, When: when(Line{When: to, Timed: true}), Title: d.Title})
}

// End closes a date: done, or gone when it was a mistake. For a date of the
// work file gone takes back what was said here, so it shows again.
func (b *Book) End(id string, done bool, now time.Time) error {
	if err := b.load(); err != nil {
		return err
	}
	if _, ok := b.last[id]; !ok && !fromFile(id) {
		return ErrNoDate
	}
	e := entry{ID: id, Gone: now.Format(stamp)}
	if done {
		e.Gone, e.Done = "", e.Gone
	}
	return b.write(e)
}

// Restore opens a closed date again, as it was.
func (b *Book) Restore(id string, now time.Time) error {
	if err := b.load(); err != nil {
		return err
	}
	if fromFile(id) {
		return b.End(id, false, now)
	}
	e, ok := b.words[id]
	if !ok {
		return ErrNoDate
	}
	e.Add, e.Edit = "", now.Format(stamp)
	return b.write(e)
}

// ours are the ids this file made; those of the work file start with "w".
func ours(id string) bool { return strings.HasPrefix(id, "d") }

func fromFile(id string) bool { return strings.HasPrefix(id, "w") }

func (b *Book) open(now time.Time) (out []model.Date) {
	for _, id := range b.ids {
		if e := b.last[id]; ours(id) && e.Done == "" && e.Gone == "" {
			out = append(out, e.date(now))
		}
	}
	return out
}

func (e entry) date(now time.Time) model.Date {
	d := model.Date{ID: e.ID, Title: cell.Cut(cell.Clean(e.Title), maxTitle), From: "you", Yours: true, Raw: cell.Clean(e.Raw)}
	if e.When != nil {
		d.When, d.Timed = clock(*e.When, now.Location())
	}
	return d
}

// Merge returns the dates of the work file with what was said about them
// here, and the person's own, in their order.
func (b *Book) Merge(file []model.Date, now time.Time) ([]model.Date, error) {
	err := b.load()
	var out []model.Date
	for _, d := range file {
		e, ok := b.last[d.ID]
		switch {
		case !ok || e.Gone != "":
		case e.Done != "":
			continue
		case e.Edit != "":
			x := e.date(now)
			d.When, d.Timed, d.Title, d.Raw = x.When, x.Timed, x.Title, x.Raw
		}
		out = append(out, d)
	}
	out = append(out, b.open(now)...)
	Sort(out)
	return out, err
}

// Said reports whether something was said here about the date with this id.
func (b *Book) Said(id string) bool {
	if b.load() != nil {
		return false
	}
	_, ok := b.last[id]
	return ok
}

// Closed returns the dates that were ticked off, each with the time that was
// noted then: the person's own, and those of the work file that still stand in
// it. Only the newest are kept.
func (b *Book) Closed(file []model.Date, now time.Time) []model.Date {
	if b.load() != nil {
		return nil
	}
	var out []model.Date
	add := func(d model.Date, e entry) {
		if d.Done, _ = clock(e.Done, now.Location()); d.Done != 0 {
			out = append(out, d)
		}
	}
	for _, d := range file {
		e := b.last[d.ID]
		if w, ok := b.words[d.ID]; ok && e.Done != "" { // it was changed here before
			x := w.date(now)
			d.When, d.Timed, d.Title, d.Raw = x.When, x.Timed, x.Title, x.Raw
		}
		add(d, e)
	}
	for _, id := range b.ids {
		if w, ok := b.words[id]; ok && ours(id) {
			add(w.date(now), b.last[id])
		}
	}
	slices.SortStableFunc(out, func(x, y model.Date) int { return cmp.Compare(x.Done, y.Done) })
	out = out[max(0, len(out)-maxDone):]
	Sort(out)
	return out
}

// Sort puts dates in their order: by day, all-day ones first, those without a
// date at the end.
func Sort(list []model.Date) {
	slices.SortStableFunc(list, func(x, y model.Date) int {
		switch {
		case x.When == y.When:
			return 0
		case x.When == 0:
			return 1
		case y.When == 0 || x.When < y.When:
			return -1
		}
		return 1
	})
}

// clock reads a local time, 0 when it is none.
func clock(s string, loc *time.Location) (at int64, timed bool) {
	if t, err := time.ParseInLocation(stamp, s, loc); err == nil {
		return t.Unix(), true
	}
	if t, err := time.ParseInLocation(time.RFC3339, s, loc); err == nil {
		return t.Unix(), true
	}
	if t, err := time.ParseInLocation(dayOnly, s, loc); err == nil {
		return t.Unix(), false
	}
	return 0, false
}
