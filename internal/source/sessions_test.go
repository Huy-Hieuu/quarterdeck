package source

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The file of a session says which account it uses. It grows while it is read,
// and only the last word counts.
func TestSessions(t *testing.T) {
	dir := t.TempDir()
	bin, logs := filepath.Join(dir, "bin"), filepath.Join(dir, "logs")
	main, sub := filepath.Join(logs, "shop", "a.jsonl"), filepath.Join(logs, "shop", "a", "Tests.jsonl")
	deep := filepath.Join(logs, "shop", "a", "Tests", "More.jsonl")
	write := func(path, text string) {
		t.Helper()
		os.MkdirAll(filepath.Dir(path), 0o700)
		if err := os.WriteFile(path, []byte(text), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	more := func(path, text string) {
		t.Helper()
		f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
		if err == nil {
			_, err = f.WriteString(text)
			f.Close()
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	// It ends with 1, as lsof does when it cannot look at everything.
	write(filepath.Join(bin, "lsof"), "#!/bin/sh\nprintf 'p7\\nn"+main+"\\nn"+sub+"\\nn"+deep+"\\nn"+logs+"/x.txt\\nn/else/b.jsonl\\n'\nexit 1\n")
	t.Setenv("PATH", bin+":/bin:/usr/bin")
	pin := func(who, at string) string {
		return `{"type":"credential_pin","timestamp":"` + at + `","provider":"anthropic","hash":"` + who + `"}` + "\n"
	}
	write(main, `{"type":"title","title":"Shop","pad":"   "}`+"\n"+`{"type":"session","cwd":"/work/shop"}`+"\n"+
		`{"type":"model_change","model":"anthropic/big"}`+"\n"+pin("one", "2026-12-24T10:00:00Z")+
		`{"type":"message","text":"`+strings.Repeat("x", 200<<10)+`{\"type\":\"credential_pin\"}"}`+"\n")
	write(sub, `{"type":"session","cwd":"/work/shop"}`+"\n"+pin("one", "2026-12-24T10:00:00Z"))
	write(deep, `{"type":"session","cwd":"/work/shop"}`+"\n")
	s := Sessions{Dir: logs}
	read := func() (x struct {
		Name, Account string
		Moved         int64
		Subs          int
	}) {
		t.Helper()
		list, err := s.Read(context.Background(), 5*time.Second)
		if err != nil || len(list) != 1 || list[0].Folder != "/work/shop" || list[0].Provider != "claude" {
			t.Fatalf("%v %+v", err, list)
		}
		x.Name, x.Account, x.Moved, x.Subs = list[0].Name, list[0].Account, list[0].Moved, len(list[0].Subs)
		return x
	}
	if x := read(); x.Name != "Shop" || x.Account != "one" || x.Moved != 0 || x.Subs != 2 {
		t.Errorf("at first %+v", x)
	}
	line := pin("two", "2026-12-24T11:00:00Z")
	more(main, line[:30])
	if x := read(); x.Account != "one" {
		t.Errorf("half a line counts: %+v", x)
	}
	more(main, line[30:])
	at := time.Date(2026, 12, 24, 11, 0, 0, 0, time.UTC).Unix()
	if x := read(); x.Account != "two" || x.Moved != at {
		t.Errorf("after the switch %+v", x)
	}
	more(main, pin("two", "2026-12-24T12:00:00Z"))
	if x := read(); x.Moved != at {
		t.Errorf("the same account again is no move: %+v", x)
	}
	write(main, `{"type":"session","cwd":"/work/shop","title":"New"}`+"\n"+pin("one", "2026-12-24T13:00:00Z"))
	if x := read(); x.Name != "New" || x.Account != "one" || x.Moved != 0 {
		t.Errorf("written again from the start %+v", x)
	}
}
