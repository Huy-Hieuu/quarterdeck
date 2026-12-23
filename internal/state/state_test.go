package state

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
