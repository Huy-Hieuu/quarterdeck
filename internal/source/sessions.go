package source

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/Huy-Hieuu/quarterdeck/internal/model"
)

// Sessions finds the omp sessions that are open now, and which account each
// one uses. omp keeps the file of a session open while it runs, and writes a
// line into it when the session gets another account. Only what was added to a
// file since the last look is read.
type Sessions struct {
	Dir   string
	Procs map[string]Proc // of the last look, by the id of the session
	files map[string]*sessionFile
}

// Proc is where a session runs.
type Proc struct {
	File string
	PID  int
}

type sessionFile struct {
	info                 os.FileInfo
	at                   int64 // read up to here, always the start of a line
	title, cwd           string
	provider             string
	model, level, preset string
	pins                 map[string]sessionPin // the last one of each provider
}

type sessionPin struct {
	id    string
	moved int64 // when it took the place of another one
}

// Read lists the open sessions, the ones a session started inside it.
func (s *Sessions) Read(ctx context.Context, timeout time.Duration) ([]model.Session, error) {
	paths, err := s.open(ctx, timeout)
	if err != nil {
		return nil, err
	}
	if s.files == nil {
		s.files = map[string]*sessionFile{}
	}
	maps.DeleteFunc(s.files, func(p string, _ *sessionFile) bool { _, ok := paths[p]; return !ok })
	s.Procs = map[string]Proc{}
	out := []model.Session{}
	subs := map[string][]model.Session{}
	for _, p := range slices.Sorted(maps.Keys(paths)) {
		f := s.files[p]
		if f == nil {
			f = &sessionFile{}
			s.files[p] = f
		}
		if f.read(p) != nil || f.cwd == "" { // gone just now, or no session
			continue
		}
		sum := sha256.Sum256([]byte(p))
		pin := f.pins[f.provider]
		x := model.Session{ID: hex.EncodeToString(sum[:8]), Folder: f.cwd, Name: f.title, Provider: provider(f.provider), Account: pin.id, Moved: pin.moved, At: f.info.ModTime().Unix(),
			Model: shortModel(f.model), Level: f.level, Preset: f.preset}
		top := ""
		for up := filepath.Dir(p) + ".jsonl"; paths[up] != 0; up = filepath.Dir(up) + ".jsonl" {
			top = up
		}
		if top == "" {
			out = append(out, x)
			s.Procs[x.ID] = Proc{p, paths[p]}
			continue
		}
		x.Name = strings.TrimSuffix(filepath.Base(p), ".jsonl")
		sum = sha256.Sum256([]byte(top))
		up := hex.EncodeToString(sum[:8])
		subs[up] = append(subs[up], x)
	}
	for i := range out {
		out[i].Subs = subs[out[i].ID]
	}
	slices.SortStableFunc(out, func(a, b model.Session) int { return cmp.Compare(b.At, a.At) })
	return out, nil
}

// open asks lsof which session files the omp processes hold open, and which
// process does.
func (s *Sessions) open(ctx context.Context, timeout time.Duration) (map[string]int, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	tool, err := exec.LookPath("lsof")
	if err != nil { // the PATH of an app that was not started in a shell is short
		tool = "/usr/sbin/lsof"
	}
	cmd := exec.CommandContext(ctx, tool, "-c", "omp", "-Fn")
	cmd.WaitDelay = time.Second
	b, err := cmd.Output()
	var no *exec.ExitError
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, ErrMissing
	case ctx.Err() != nil:
		return nil, ErrTimeout
	case err != nil && !errors.As(err, &no): // it also ends with 1 when it found nothing, or not everything
		return nil, err
	}
	dir := s.Dir
	if real, err := filepath.EvalSymlinks(dir); err == nil { // lsof names the true path
		dir = real
	}
	out, pid := map[string]int{}, 0
	for l := range strings.Lines(string(b)) {
		if n, ok := strings.CutPrefix(l, "p"); ok {
			pid, _ = strconv.Atoi(strings.TrimSpace(n))
		}
		p, ok := strings.CutPrefix(strings.TrimSpace(l), "n"+dir+string(filepath.Separator))
		if ok && strings.HasSuffix(p, ".jsonl") && filepath.Base(p) != "changes.jsonl" {
			out[filepath.Join(dir, p)] = pid
		}
	}
	return out, nil
}

func (f *sessionFile) read(path string) error {
	if fi, err := os.Stat(path); err == nil && sameVersion(f.info, fi) {
		return nil
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	fi, err := file.Stat()
	if err != nil {
		return err
	}
	if f.info != nil && (!os.SameFile(f.info, fi) || fi.Size() < f.at) { // written again from the start
		*f = sessionFile{}
	}
	if f.at > 0 { // the title stands in the first line, and is changed in its place
		head := make([]byte, 1<<10)
		n, _ := file.ReadAt(head, 0)
		if l, _, ok := bytes.Cut(head[:n], []byte("\n")); ok {
			f.line(l)
		}
	}
	if _, err := file.Seek(f.at, io.SeekStart); err != nil {
		return err
	}
	rd := bufio.NewReaderSize(file, 64<<10)
	start := true // of a line; what does not fit in the buffer is talk, and no line of ours
	n := f.at
	for {
		b, err := rd.ReadSlice('\n')
		n += int64(len(b))
		if err != nil && err != bufio.ErrBufferFull {
			break // the end, or half a line that is still being written
		}
		if start && err == nil {
			f.line(b)
		}
		if start = err == nil; start {
			f.at = n
		}
	}
	f.info = fi
	return nil
}

var sessionLines = [][]byte{[]byte(`{"type":"title"`), []byte(`{"type":"session"`), []byte(`{"type":"model_change"`), []byte(`{"type":"credential_pin"`), []byte(`{"type":"model_preset"`), []byte(`{"type":"thinking_level_change"`)}

func (f *sessionFile) line(b []byte) {
	if !slices.ContainsFunc(sessionLines, func(p []byte) bool { return bytes.HasPrefix(b, p) }) {
		return
	}
	var v struct {
		Type, Title, Cwd, Model, Provider, Hash, Preset, ThinkingLevel, Configured string
		Timestamp                                                                  time.Time
	}
	if json.Unmarshal(b, &v) != nil {
		return
	}
	switch v.Type {
	case "title":
		f.title = v.Title
	case "session":
		f.cwd = v.Cwd
		if f.title == "" {
			f.title = v.Title
		}
	case "model_preset": // null when it left the preset
		f.preset = v.Preset
	case "thinking_level_change": // auto stays auto, whatever it picks
		f.level = cmp.Or(v.Configured, v.ThinkingLevel)
	case "model_change":
		f.model = v.Model
		if p, _, ok := strings.Cut(v.Model, "/"); ok {
			f.provider = p
		}
	case "credential_pin":
		if f.pins == nil {
			f.pins = map[string]sessionPin{}
		}
		p := sessionPin{id: v.Hash}
		if was, ok := f.pins[v.Provider]; ok {
			if p.moved = was.moved; was.id != v.Hash {
				p.moved = v.Timestamp.Unix()
			}
		}
		f.pins[v.Provider] = p
		if f.provider == "" {
			f.provider = v.Provider
		}
	}
}

// PlainTitle is a title without the signs in front of it.
func PlainTitle(s string) string {
	return strings.TrimLeftFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// Login is a signed-in account as omp knows it. The command that switches gets
// it, the screen never does.
type Login struct {
	ID       string `json:"id"`
	Provider string `json:"provider"`
	Email    string `json:"email,omitempty"`
	Org      string `json:"org,omitempty"`
}

// pinID is the name omp gives an account in the file of a session.
func pinID(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])
}

// Choices are the accounts the settings ask for: the default ones, and those
// of the folders that have their own.
type Choices struct {
	Default []string            `json:"default"`
	Folders map[string][]string `json:"folders"`
}

// Switch is what the switch command gets on its standard input.
type Switch struct {
	Do       string   `json:"do"`                // read, set or undo
	Folders  []string `json:"folders,omitempty"` // set without a folder changes the default
	Account  string   `json:"account,omitempty"` // "": the folders follow the default again
	By       string   `json:"by,omitempty"`
	Accounts []Login  `json:"accounts"`
}

// Switches runs the switch command. It answers with the choices as they are
// after it.
func Switches(ctx context.Context, argv []string, s Switch, timeout time.Duration) (Choices, error) {
	var c Choices
	in, err := json.Marshal(s)
	if err != nil {
		return c, err
	}
	b, err := Run(ctx, argv, string(in), timeout, 0)
	if err != nil {
		return c, err
	}
	if json.Unmarshal(b, &c) != nil {
		return c, errors.New("answer is not readable: " + strconv.Quote(string(b[:min(len(b), 60)])))
	}
	return c, nil
}
