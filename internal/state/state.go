// Package state keeps the files quarterdeck owns: what the person chose, asked
// and has seen, the last snapshot next to it, and who may write them.
package state

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/Huy-Hieuu/quarterdeck/internal/model"
)

// State is the content of the file.
type State struct {
	Active   int64                   `json:"active,omitempty"` // last time the person did something
	Away     *model.Away             `json:"away,omitempty"`
	Answers  map[string]model.Answer `json:"answers,omitempty"`
	Threads  map[string][]model.Turn `json:"threads,omitempty"`
	Marks    map[string]int64        `json:"marks,omitempty"` // alert to the time it may speak again, -1 for never
	Rewrites map[string]string       `json:"rewrites,omitempty"`
	Quota    []Sample                `json:"quota,omitempty"` // the last hours, oldest first

	// What belongs to the matters has a file of its own. An older version
	// that writes state.json knows nothing of it and so takes nothing away.
	Seen  map[string]int64 `json:"-"` // matter to the change of it the person saw last
	Pins  []model.Pin      `json:"-"`
	Ticks map[string]Tick  `json:"-"` // matter and item to when the person ticked it off
	file  []byte           // that file as it was read or written last
}

// Tick is an item of a matter that the person ticked off, with the words it
// had then: an item that says something else later is a new one.
type Tick struct {
	At   int64  `json:"at"`
	Text string `json:"text"`
}

// kept is the content of the file of the matters.
type kept struct {
	Seen  map[string]int64 `json:"seen,omitempty"`
	Pins  []model.Pin      `json:"pins,omitempty"`
	Ticks map[string]Tick  `json:"ticks,omitempty"`
}

const matters = "matters.json"

// Sample is what each account had left at one moment.
type Sample struct {
	At   int64          `json:"at"`
	Left map[string]int `json:"left"`
}

// File stores the state in a folder. An empty folder name keeps it in memory.
type File struct{ Dir string }

// Load reads the state. A missing file is an empty state.
func (f File) Load() (*State, error) {
	s := &State{}
	if f.Dir != "" {
		if err := f.prepare(); err != nil {
			return nil, err
		}
		b, err := os.ReadFile(filepath.Join(f.Dir, "state.json"))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		if err == nil {
			if err := json.Unmarshal(b, s); err != nil {
				return nil, err
			}
		}
		// A broken file of the matters costs the pins, not the answers. It is
		// put aside, so that what the person pinned by hand can be found again.
		var k kept
		name := filepath.Join(f.Dir, matters)
		switch b, err := os.ReadFile(name); {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return nil, err
		case json.Unmarshal(b, &k) != nil:
			if err := os.Rename(name, name+".broken"); err != nil {
				return nil, err
			}
		default:
			s.Seen, s.Pins, s.Ticks, s.file = k.Seen, k.Pins, k.Ticks, b
		}
	}
	if s.Answers == nil {
		s.Answers = map[string]model.Answer{}
	}
	if s.Threads == nil {
		s.Threads = map[string][]model.Turn{}
	}
	if s.Marks == nil {
		s.Marks = map[string]int64{}
	}
	if s.Rewrites == nil {
		s.Rewrites = map[string]string{}
	}
	if s.Seen == nil {
		s.Seen = map[string]int64{}
	}
	if s.Ticks == nil {
		s.Ticks = map[string]Tick{}
	}
	return s, nil
}

// prepare makes the folder for this user alone.
func (f File) prepare() error {
	err := f.check()
	if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(f.Dir, 0o700); err != nil {
		return err
	}
	return f.check()
}

// check refuses a folder that others can change: they could plant answers in it.
func (f File) check() error {
	fi, err := os.Stat(f.Dir)
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		return fmt.Errorf("state folder %s is not a folder", f.Dir)
	}
	if st, ok := fi.Sys().(*syscall.Stat_t); ok && int(st.Uid) != os.Getuid() {
		return fmt.Errorf("state folder %s belongs to another user", f.Dir)
	}
	if fi.Mode().Perm()&0o022 != 0 {
		return fmt.Errorf("state folder %s can be changed by other users: run chmod 700 on it", f.Dir)
	}
	return nil
}

// Save writes the state.
func (f File) Save(s *State) error {
	b, err := json.MarshalIndent(s, "", " ")
	if err != nil {
		return err
	}
	if err := f.write("state.json", b); err != nil {
		return err
	}
	k, err := json.MarshalIndent(kept{s.Seen, s.Pins, s.Ticks}, "", " ")
	if err != nil || bytes.Equal(k, s.file) || s.file == nil && len(s.Seen)+len(s.Pins)+len(s.Ticks) == 0 {
		return err
	}
	if err := f.write(matters, k); err != nil {
		return err
	}
	s.file = k
	return nil
}

// Dates is the file of the dates the person adds, "" in memory.
func (f File) Dates() string {
	if f.Dir == "" {
		return ""
	}
	return filepath.Join(f.Dir, "dates.jsonl")
}

const snapshot = "snapshot.json"

// WriteSnapshot keeps the last picture for the programs that only print it.
func (f File) WriteSnapshot(b []byte) error { return f.write(snapshot, b) }

// Snapshot returns the last picture, nil when there is none.
func (f File) Snapshot() []byte {
	if f.Dir == "" || f.check() != nil {
		return nil
	}
	b, err := os.ReadFile(filepath.Join(f.Dir, snapshot))
	if err != nil {
		return nil
	}
	return b
}

// write replaces a file in one step, so a reader never sees half of it.
func (f File) write(name string, b []byte) error {
	if f.Dir == "" {
		return nil
	}
	if err := f.prepare(); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(f.Dir, "."+name+"-*") // created with mode 0600
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(b); err == nil {
		err = tmp.Sync()
	}
	if e := tmp.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(f.Dir, name))
}

// Look returns the name of the colours chosen last, "" when there is none.
func (f File) Look() string {
	if f.Dir == "" || f.check() != nil {
		return ""
	}
	b, err := os.ReadFile(filepath.Join(f.Dir, "look"))
	if err != nil || len(b) > 32 {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// SaveLook keeps the name of the colours for the next start. The demo keeps nothing.
func (f File) SaveLook(name string) error {
	if f.Dir == "" {
		return nil
	}
	if err := f.prepare(); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(f.Dir, "look"), []byte(name+"\n"), 0o600)
}

// RingUsed reports whether the round button of the phone was used before. Then
// it needs no words.
func (f File) RingUsed() bool {
	if f.Dir == "" || f.check() != nil {
		return false
	}
	_, err := os.Lstat(filepath.Join(f.Dir, "ring"))
	return err == nil
}

// SaveRing notes that it was used.
func (f File) SaveRing() error {
	if f.Dir == "" {
		return nil
	}
	if err := f.prepare(); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(f.Dir, "ring"), []byte("used\n"), 0o600)
}
