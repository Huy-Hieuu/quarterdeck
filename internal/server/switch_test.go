package server

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/config"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/source"
)

type switchFeed struct {
	feed
	got []source.Switch
	set []string
	err error
}

func (f *switchFeed) Snapshot(now time.Time) *model.Snapshot {
	s := f.feed.Snapshot(now)
	s.Accounts = []model.Account{{ID: "one", Known: true, Left: 50}, {ID: "out", NoLogin: true}, {ID: "dry", Known: true}}
	s.Sessions = []model.Session{{ID: "1", Folder: "/w/1", Account: "one"}}
	s.Presets = []model.Preset{{Name: "deep"}}
	return s
}
func (f *switchFeed) CanSwitch() bool { return true }
func (f *switchFeed) CanPreset() bool { return true }
func (f *switchFeed) SetPreset(_ context.Context, x model.Session, preset string) error {
	f.set = append(f.set, x.ID+" "+preset)
	return f.err
}
func (f *switchFeed) ReadSessions(context.Context) {}
func (f *switchFeed) Switch(_ context.Context, s source.Switch) error {
	f.got = append(f.got, s)
	return f.err
}

// Only what is on the screen reaches the command.
func TestSwitchTakesOnlyWhatIsShown(t *testing.T) {
	f := &switchFeed{feed: feed{rev: "1"}}
	hub, err := NewHub(config.Default(), Fleet{Feed: f}, "secret")
	if err != nil {
		t.Fatal(err)
	}
	h, err := hub.Handler(fstest.MapFS{"deck.html": {}, "strip.html": {}, "static/a.js": {}})
	if err != nil {
		t.Fatal(err)
	}
	hub.Publish()
	s := &site{T: t, hub: hub, h: h}
	for _, body := range []string{`{}`, `{"account":"else"}`, `{"account":"out"}`, `{"account":"dry"}`, `{"account":"one","folders":["/etc"]}`, `{"account":"one","folders":["/w/1","/w/2"]}`} {
		if w := s.post("/api/switch", body); w.Code != 409 || len(f.got) != 0 {
			t.Errorf("%s: %d %+v", body, w.Code, f.got)
		}
	}
	for body, want := range map[string]source.Switch{
		`{"account":"one"}`: {Do: "set", Account: "one", By: "key"},
		`{"account":"one","folders":["/w/1"],"kind":"chat"}`: {Do: "set", Account: "one", Folders: []string{"/w/1"}, By: "chat"},
		`{"folders":["/w/1"],"kind":"rm"}`:                   {Do: "set", Folders: []string{"/w/1"}, By: "key"},
		`{"event":"undo"}`:                                   {Do: "undo", By: "key"},
	} {
		f.got = nil
		w := s.post("/api/switch", body)
		a, _ := json.Marshal(f.got)
		b, _ := json.Marshal([]source.Switch{want})
		if w.Code != 204 || string(a) != string(b) {
			t.Errorf("%s: %d %s, want %s", body, w.Code, a, b)
		}
	}
	for _, body := range []string{`{}`, `{"id":"1"}`, `{"id":"1","preset":"deep; rm"}`, `{"id":"2","preset":"deep"}`} {
		if w := s.post("/api/preset", body); w.Code != 409 || len(f.set) != 0 {
			t.Errorf("%s: %d %q", body, w.Code, f.set)
		}
	}
	if w := s.post("/api/preset", `{"id":"1","preset":"deep"}`); w.Code != 204 || len(f.set) != 1 || f.set[0] != "1 deep" {
		t.Errorf("%d %q", w.Code, f.set)
	}
	f.err = errors.New("folder is gone")
	w := s.post("/api/switch", `{"account":"one"}`)
	var no struct{ Err string }
	if json.Unmarshal(w.Body.Bytes(), &no); w.Code != 409 || no.Err != "folder is gone" {
		t.Errorf("%d %q", w.Code, no.Err)
	}
}
