package source

import (
	"bytes"
	"cmp"
	"encoding/base64"
	"encoding/json"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/config"
	"github.com/Huy-Hieuu/quarterdeck/internal/words"
)

// Home is one firstmate home: the first mate itself or a second mate.
//
// The files are read directly. The snapshot command of firstmate refreshes a
// cache inside the home, and quarterdeck must never write there.
type Home struct {
	Name   string
	Path   string // "" when the home is on another machine
	Mate   bool
	Tasks  []*Task
	Report []words.Line // what a second mate told its first mate
	Busy   Busy
	Block  string
	Remote []RemoteAsk
	SeenAt int64 // age of the remote summary
	Down   bool
}

// Task is one task of a home: its backlog row, its meta file, its status lines.
type Task struct {
	ID        string
	Title     string
	Purpose   string
	Section   string // flight, queued, done, or "" without a backlog row
	Since     int64
	Ended     int64 // the day the backlog says it was done, merged or reported
	Hold      string
	HoldKind  string
	HoldSet   int64
	HoldUntil int64
	BlockedBy []string
	Kind      string
	Repo      string // from the backlog row
	Project   string // from the meta file: a folder
	Worktree  string // from the meta file: where its agent works
	Block     string // Rex block
	Lines     []words.Line
	Busy      Busy
}

// Busy is what the agent's own harness says about its turn.
type Busy struct {
	Known bool
	On    bool
	At    int64
}

// RemoteAsk is a decision listed in the cached summary of a remote home.
type RemoteAsk struct {
	ID, Title, Text string
	Since           int64
}

// Firstmate reads homes and remembers unchanged files.
type Firstmate struct {
	homes  []config.Home
	status map[string]*statusFile
	small  map[string]*smallFile
	round  int // files not seen in a round are forgotten
	now    func() time.Time
}

// NewFirstmate returns a reader for the configured homes.
func NewFirstmate(homes []config.Home) *Firstmate {
	return &Firstmate{homes: homes, status: map[string]*statusFile{}, small: map[string]*smallFile{}, now: time.Now}
}

// maxLines is how many status lines are kept in memory, over all homes.
const maxLines = 20000

// Read returns all homes and whether anything changed since the last call.
func (f *Firstmate) Read() (homes []*Home, changed bool, err error) {
	homes, changed, err = f.read()
	if f.trim(maxLines) {
		homes, _, err = f.read() // from memory: no file changed
	}
	return homes, changed, err
}

// trim forgets the oldest lines when there are more than most. The ones that
// say how a task stands now stay, however old they are.
func (f *Firstmate) trim(most int) bool {
	all := 0
	for _, s := range f.status {
		all += len(s.lines)
	}
	if all <= most {
		return false
	}
	at := make([]int64, 0, all)
	for _, s := range f.status {
		for _, l := range s.lines {
			at = append(at, l.At)
		}
	}
	slices.Sort(at)
	cutoff := at[all-most*9/10] // some room, so that not every new line trims again
	for _, s := range f.status {
		s.lines = retainLines(s.lines, cutoff)
	}
	return true
}

func (f *Firstmate) read() (homes []*Home, changed bool, err error) {
	f.round++
	for _, c := range f.homes {
		group, updated, e := f.group(c)
		homes = append(homes, group...)
		changed = changed || updated
		if e != nil {
			err = e
		}
	}
	maps.DeleteFunc(f.status, func(_ string, s *statusFile) bool { return s.round != f.round })
	maps.DeleteFunc(f.small, func(_ string, s *smallFile) bool { return s.round != f.round })
	return homes, changed, err
}

func (f *Firstmate) group(c config.Home) (homes []*Home, changed bool, err error) {
	main := &Home{Name: c.Name, Path: c.Path}
	root, err := os.OpenRoot(c.Path + "/")
	if err != nil {
		main.Down = true
		return []*Home{main}, false, err
	}
	defer root.Close()
	changed, err = f.home(main, root)
	if err != nil {
		main.Down = true
		return []*Home{main}, changed, err
	}

	mates := map[string]*Home{}
	order := []string{}
	add := func(id, path string) *Home {
		if m := mates[id]; m != nil {
			return m
		}
		m := &Home{Name: id, Path: path, Mate: true}
		mates[id], order = m, append(order, id)
		return m
	}
	for _, line := range f.lines(root, "data/secondmates.md", &changed) {
		if id, path, remote, ok := mateRow(line); ok {
			if remote {
				path = ""
			}
			add(id, path)
		}
	}
	own := main.Tasks[:0]
	for _, t := range main.Tasks {
		if m := mates[t.ID]; m != nil || t.Kind == "secondmate" {
			m = add(t.ID, "")
			m.Report, m.Busy, m.Block = t.Lines, t.Busy, t.Block
			continue
		}
		own = append(own, t)
	}
	main.Tasks = own
	for _, id := range order {
		m := mates[id]
		if m.Path == "" {
			continue
		}
		mateRoot, e := os.OpenRoot(m.Path + "/")
		if e != nil {
			m.Down = true
			continue
		}
		updated, e := f.home(m, mateRoot)
		mateRoot.Close()
		m.Down = e != nil
		changed = updated || changed
	}
	f.remote(root, mates, &changed)
	homes = append(homes, main)
	for _, id := range order {
		homes = append(homes, mates[id])
	}
	return homes, changed, nil
}

// home fills the tasks of one home folder.
func (f *Firstmate) home(h *Home, root *os.Root) (changed bool, err error) {
	entries, err := readDir(root, "state")
	if err != nil {
		return false, err
	}
	byID := map[string]*Task{}
	get := func(id string) *Task {
		t := byID[id]
		if t == nil {
			t = &Task{ID: id}
			byID[id] = t
			h.Tasks = append(h.Tasks, t)
		}
		return t
	}
	for _, t := range backlog(f.lines(root, "data/backlog.md", &changed)) {
		if byID[t.ID] == nil {
			byID[t.ID] = t
			h.Tasks = append(h.Tasks, t)
		}
	}
	cutoff := f.now().Add(-7 * 24 * time.Hour).Unix()
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		path := filepath.Join("state", name)
		if id, ok := strings.CutSuffix(name, ".status"); ok {
			key := filepath.Join(root.Name(), path)
			s := f.status[key]
			if s == nil {
				s = &statusFile{}
				f.status[key] = s
			}
			changed = s.read(root, path, cutoff) || changed
			s.round = f.round
			get(id).Lines = s.lines
		} else if id, ok := strings.CutSuffix(name, ".meta"); ok {
			t := get(id)
			for _, l := range f.lines(root, path, &changed) {
				k, v, _ := strings.Cut(l, "=")
				switch k {
				case "kind":
					t.Kind = v
				case "project":
					t.Project = v
				case "worktree":
					t.Worktree = v
				case "rex_block_id":
					t.Block = v
				}
			}
		} else if id, ok := strings.CutSuffix(name, ".busy-state"); ok {
			for _, l := range f.lines(root, path, &changed) {
				get(id).Busy = busy(l)
			}
		}
	}
	return changed, nil
}

func busy(l string) (b Busy) {
	for _, w := range strings.Fields(l) {
		k, v, _ := strings.Cut(w, "=")
		switch k {
		case "state":
			b.Known, b.On = v == "busy" || v == "idle", v == "busy"
		case "ts":
			b.At, _ = strconv.ParseInt(v, 10, 64)
		}
	}
	return b
}

// statusFile keeps the parsed lines of an append-only file and reads only
// what is new.
type statusFile struct {
	round   int
	info    os.FileInfo
	off     int64
	discard bool
	lines   []words.Line
}

const maxLine = 64 << 10

func sameVersion(a, b os.FileInfo) bool {
	return a != nil && b != nil && os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

func (s *statusFile) read(root *os.Root, path string, cutoff int64) bool {
	// Stat is only a cache hint. Every actual read validates the descriptor.
	if hint, err := root.Stat(path); err == nil && sameVersion(s.info, hint) {
		return false
	}
	f, fi, err := OpenRegular(root, path)
	if err != nil {
		changed := len(s.lines) != 0
		*s = statusFile{}
		return changed
	}
	defer f.Close()
	off, discard, old := s.off, s.discard, s.lines
	reset := s.info == nil || !os.SameFile(s.info, fi) || fi.Size() <= s.info.Size()
	if reset {
		off, discard, old = 0, false, nil
	}
	if fi.Size()-off > maxFile {
		off, discard = fi.Size()-maxFile, true
	}
	b, err := io.ReadAll(io.NewSectionReader(f, off, fi.Size()-off))
	if err != nil {
		return false
	}
	fresh := old[:len(old):len(old)] // readers may hold the old slice
	changed := reset && len(s.lines) > 0
	for len(b) > 0 {
		raw, rest, complete := bytes.Cut(b, []byte{'\n'})
		if !complete {
			// A normal partial line waits; an oversized one is discarded
			// through its next newline, even across reads.
			if discard || len(raw) > maxLine {
				off += int64(len(raw))
				discard = true
			}
			break
		}
		off += int64(len(raw) + 1)
		if !discard && len(raw) <= maxLine {
			if l, ok := words.Parse(string(raw)); ok {
				fresh = append(fresh, l)
				changed = true
			}
		}
		discard, b = false, rest
	}
	if changed {
		fresh = retainLines(fresh, cutoff)
	}
	*s = statusFile{info: fi, off: off, discard: discard, lines: fresh}
	return changed
}

// Keep the week, the state entering that window, and unresolved questions.
// Keep the last line too: a captain pause is open only if it is the last word.
func retainLines(lines []words.Line, cutoff int64) []words.Line {
	if len(lines) == 0 {
		return lines
	}
	boundary, state := -1, -1
	for i, l := range lines {
		if l.State() != "" {
			state = i
		}
		if l.At < cutoff && (l.State() != "" || l.Verb == "resolved") {
			boundary = i
		}
	}
	open := words.OpenDecisions(lines)
	keep := func(i int, l words.Line) bool {
		openAt, ok := open[l.Key]
		return l.At >= cutoff || i == boundary || i == state || i == len(lines)-1 || ok && i == openAt
	}
	n := 0
	for i, l := range lines {
		if keep(i, l) {
			n++
		}
	}
	if n == len(lines) {
		return lines
	}
	out := make([]words.Line, 0, n)
	for i, l := range lines {
		if keep(i, l) {
			out = append(out, l)
		}
	}
	return out
}

type smallFile struct {
	round int
	info  os.FileInfo
	lines []string
}

// lines returns the lines of a file, read again only when it changed.
func (f *Firstmate) lines(root *os.Root, path string, changed *bool) []string {
	key := filepath.Join(root.Name(), path)
	s := f.small[key]
	if s != nil {
		if hint, err := root.Stat(path); err == nil && sameVersion(s.info, hint) {
			s.round = f.round
			return s.lines
		}
		delete(f.small, key)
		*changed = true
	}
	file, fi, err := OpenRegular(root, path)
	if err != nil {
		return nil
	}
	defer file.Close()
	b, err := readSmall(file, fi)
	if err != nil {
		return nil
	}
	s = &smallFile{round: f.round, info: fi, lines: strings.Split(strings.TrimRight(string(b), "\n"), "\n")}
	f.small[key] = s
	*changed = true
	return s.lines
}

var mateFields = regexp.MustCompile(`(?:^|[;(]\s*)(host|home): ([^;)]+)`)

func mateRow(l string) (id, path string, remote, ok bool) {
	rest, ok := strings.CutPrefix(l, "- ")
	if !ok {
		return
	}
	id, _, ok = strings.Cut(rest, " - ")
	if !ok || strings.ContainsAny(id, " /") {
		return "", "", false, false
	}
	// The fields are in the last bracket of the row.
	if i := strings.LastIndex(rest, "(home: "); i >= 0 {
		rest = rest[i:]
	} else if i := strings.LastIndex(rest, "(host: "); i >= 0 {
		rest = rest[i:]
	}
	for _, m := range mateFields.FindAllStringSubmatch(rest, -1) {
		if m[1] == "host" {
			remote = true
		} else if path == "" {
			path = config.Expand(strings.TrimSpace(m[2]))
		}
	}
	return id, path, remote, true
}

func backlog(lines []string) []*Task {
	var out []*Task
	section := ""
	for _, l := range lines {
		if len(l) > maxLine {
			l = strings.ToValidUTF8(l[:maxLine], "")
		}
		if h, ok := strings.CutPrefix(l, "## "); ok {
			switch h = strings.ToLower(h); {
			case strings.HasPrefix(h, "in flight"):
				section = "flight"
			case strings.HasPrefix(h, "queued"):
				section = "queued"
			case strings.HasPrefix(h, "done"):
				section = "done"
			default:
				section = "other"
			}
			continue
		}
		if t := backlogRow(l); t != nil {
			t.Section = section
			if strings.HasPrefix(l, "- [x]") {
				t.Section = "done"
			}
			out = append(out, t)
			continue
		}
		if len(out) == 0 || !strings.HasPrefix(l, "  ") {
			continue
		}
		t := out[len(out)-1]
		if v, ok := strings.CutPrefix(l, "  Captain hold set: "); ok {
			if at, err := time.Parse(time.RFC3339, strings.TrimSpace(v)); err == nil {
				t.HoldSet = at.Unix()
			}
		} else if v, ok := strings.CutPrefix(l, "  Purpose: "); ok && t.Purpose == "" {
			t.Purpose = words.Plain(v).Text
		}
	}
	return out
}

var (
	rowRe     = regexp.MustCompile(`^- \[[ x]\] ([\w.-]+) - (.+)$`)
	blockedRe = regexp.MustCompile(`blocked-by: ([^\s)]+)`)
)

func backlogRow(l string) *Task {
	m := rowRe.FindStringSubmatch(l)
	if m == nil {
		return nil
	}
	t := &Task{ID: m[1]}
	rest := m[2]
	for _, b := range blockedRe.FindAllStringSubmatch(rest, -1) {
		t.BlockedBy = append(t.BlockedBy, b[1])
	}
	rest = blockedRe.ReplaceAllString(rest, "")
	var title strings.Builder
	for rest != "" {
		i := strings.IndexByte(rest, '(')
		if i < 0 {
			title.WriteString(rest)
			break
		}
		end := closing(rest[i:])
		body := rest[i+1 : i+end]
		if !t.field(body) {
			title.WriteString(rest[:min(i+end+1, len(rest))])
		} else {
			title.WriteString(rest[:i])
		}
		rest = rest[min(i+end+1, len(rest)):]
	}
	t.Title = strings.Join(strings.Fields(title.String()), " ")
	return t
}

// closing finds the end of the bracket s starts with. A hold may have open
// brackets of its own, so it ends where the next field starts.
func closing(s string) int {
	if strings.HasPrefix(s, "(hold: ") {
		if i := strings.Index(s, ") (hold-kind: "); i > 0 {
			return i
		}
	}
	depth := 0
	for i, r := range s {
		switch r {
		case '(':
			depth++
		case ')':
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return len(s)
}

func (t *Task) field(body string) bool {
	k, v, ok := strings.Cut(body, " ")
	if !ok {
		return false
	}
	day := func() int64 {
		at, err := time.ParseInLocation("2006-01-02", v, time.Local)
		if err != nil {
			return 0
		}
		return at.Unix()
	}
	switch k {
	case "priority:":
	case "repo:":
		t.Repo = v
	case "kind:":
		t.Kind = v
	case "since":
		t.Since = day()
		return t.Since > 0
	case "merged", "reported", "done":
		t.Ended = day()
		return t.Ended > 0
	case "hold:":
		t.Hold = v
		if enc, ok := strings.CutPrefix(v, "fm-hold-v1:"); ok {
			if b, err := base64.StdEncoding.DecodeString(enc); err == nil {
				t.Hold = string(b)
			}
		}
	case "hold-kind:":
		t.HoldKind = v
	case "hold-until:":
		t.HoldUntil = day()
	default:
		return false
	}
	return true
}

// remote reads the summaries firstmate keeps of homes on other machines.
func (f *Firstmate) remote(root *os.Root, mates map[string]*Home, changed *bool) {
	const dir = "state/secondmate-summary-cache"
	entries, _ := readDir(root, dir)
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		var s struct {
			ID        string `json:"id"`
			Home      string `json:"home"`
			Generated int64  `json:"generated_epoch"`
			Decisions []struct {
				ID       string  `json:"id"`
				Summary  string  `json:"summary"`
				Question string  `json:"question"`
				Reason   string  `json:"reason"`
				Age      float64 `json:"hold_age_days"`
			} `json:"decisions_open"`
		}
		text := strings.Join(f.lines(root, filepath.Join(dir, e.Name()), changed), "\n")
		if json.Unmarshal([]byte(text), &s) != nil {
			continue
		}
		var m *Home
		for id, h := range mates {
			if h.Path == "" && (id == s.ID || strings.HasSuffix(strings.TrimRight(s.Home, "/"), "/"+id)) {
				m = h
			}
		}
		if m == nil || m.SeenAt >= s.Generated {
			continue
		}
		m.SeenAt, m.Remote = s.Generated, nil
		for _, d := range s.Decisions {
			text := cmp.Or(d.Reason, d.Question, d.Summary)
			if text != "" {
				m.Remote = append(m.Remote, RemoteAsk{ID: d.ID, Title: strings.TrimSuffix(d.Summary, "…"), Text: text, Since: s.Generated - int64(d.Age*86400)})
			}
		}
		sort.SliceStable(m.Remote, func(i, j int) bool { return m.Remote[i].Since > m.Remote[j].Since })
	}
}
