package state

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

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
