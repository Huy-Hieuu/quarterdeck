package state

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/model"
)

// What the person saw and pinned lives in its own file: an older version that
// writes state.json again takes none of it away, and a broken file of pins
// costs no answer.
func TestPinsOutliveAnOlderVersion(t *testing.T) {
	f := File{Dir: t.TempDir()}
	s, err := f.Load()
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Save(s); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(f.Dir, matters)); err == nil {
		t.Error("a file of matters for someone who has none")
	}
	s.Answers["a"] = model.Answer{Text: "yes"}
	s.Seen["dana"], s.Pins = 5, []model.Pin{{ID: "p", Matter: "dana", Text: "Call her"}}
	if err := f.Save(s); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(f.Dir, "state.json"), []byte(`{"answers": {"a": {"text": "no"}}}`), 0o600) // the older version
	if s, err = f.Load(); err != nil || s.Answers["a"].Text != "no" || s.Seen["dana"] != 5 || len(s.Pins) != 1 || s.Pins[0].Text != "Call her" {
		t.Fatalf("after an older version: %+v %v", s, err)
	}
	s.Pins = nil
	if err := f.Save(s); err != nil {
		t.Fatal(err)
	}
	if s, _ = f.Load(); len(s.Pins) != 0 || s.Seen["dana"] != 5 {
		t.Fatalf("a pin that was taken off is back: %+v", s)
	}
	os.WriteFile(filepath.Join(f.Dir, matters), []byte(`{"pins": [`), 0o600)
	if s, err = f.Load(); err != nil || s.Answers["a"].Text != "no" || s.Seen == nil {
		t.Fatalf("with a broken file of matters: %+v %v", s, err)
	}
}

func TestStateFolderIsPrivate(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a/quarterdeck")
	f := File{Dir: dir}
	s, err := f.Load()
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Save(s); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(dir); err != nil || fi.Mode().Perm() != 0o700 {
		t.Fatalf("%v %v", fi.Mode(), err)
	}
	for _, mode := range []os.FileMode{0o770, 0o707, 0o722} {
		os.Chmod(dir, mode)
		if _, err := f.Load(); err == nil || !strings.Contains(err.Error(), "chmod 700") {
			t.Errorf("%o: load %v", mode, err)
		}
		if err := f.Save(s); err == nil {
			t.Errorf("%o: saved", mode)
		}
	}
	os.Chmod(dir, 0o755) // others may read the names in it, not change them
	if _, err := f.Load(); err != nil {
		t.Error(err)
	}
}

func TestOneOwner(t *testing.T) {
	f, ctx := File{Dir: t.TempDir()}, context.Background()
	watch, err := f.TryOwn()
	if err != nil || watch == nil {
		t.Fatal(watch, err)
	}
	if err := watch.Announce(Owner{Kind: Watch, URL: "http://127.0.0.1:1", Token: "x"}); err != nil {
		t.Fatal(err)
	}
	if l, err := f.TryOwn(); l != nil || err != nil {
		t.Fatal("two owners", err)
	}
	if o := f.Owner(); o == nil || o.Kind != Watch || o.PID != os.Getpid() {
		t.Fatalf("%+v", o)
	}
	if watch.Wanted() {
		t.Error("nobody wants it yet")
	}
	got := make(chan *Lock)
	go func() {
		l, err := f.Own(ctx, func() {})
		if err != nil {
			t.Error(err)
		}
		got <- l
	}()
	for !watch.Wanted() {
		time.Sleep(5 * time.Millisecond)
	}
	if l, _ := f.TryOwn(); l != nil {
		t.Fatal("a second watch passes the server that waits")
	}
	watch.Release()
	serve := <-got
	if err := serve.Announce(Owner{Kind: Serve, URL: "http://127.0.0.1:2"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Own(ctx, func() {}); err == nil || !strings.Contains(err.Error(), "http://127.0.0.1:2") {
		t.Errorf("a second server: %v", err)
	}
	serve.Release()
	if f.Owner() != nil {
		t.Error("the note of the last owner stays")
	}
	// A note left by a process that died says nothing.
	f.write("owner.json", []byte(`{"kind":"serve","url":"http://127.0.0.1:3","pid":2147483600}`))
	if f.Owner() != nil {
		t.Error("a dead owner is believed")
	}
}

// A file of pins that cannot be read is put aside, not written over: what the
// person wrote by hand can be found again.
func TestBrokenPinsArePutAside(t *testing.T) {
	f := File{Dir: t.TempDir()}
	s, err := f.Load()
	if err != nil {
		t.Fatal(err)
	}
	s.Pins = []model.Pin{{ID: "p1", Matter: "dana", Text: "Call her on Monday"}}
	s.Seen = map[string]int64{"dana": 5}
	if err := f.Save(s); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(f.Dir, "matters.json")
	b, _ := os.ReadFile(name)
	if err := os.WriteFile(name, b[:len(b)-3], 0o600); err != nil { // cut off
		t.Fatal(err)
	}
	s, err = f.Load()
	if err != nil || len(s.Pins) != 0 {
		t.Fatalf("a cut file: %v, %d pins", err, len(s.Pins))
	}
	s.Seen = map[string]int64{"dana": 6}
	if err := f.Save(s); err != nil {
		t.Fatal(err)
	}
	if aside, err := os.ReadFile(name + ".broken"); err != nil || !strings.Contains(string(aside), "Call her on Monday") {
		t.Errorf("the pins are gone: %v %q", err, aside)
	}
}
