package server

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/config"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
)

type loginFeed struct {
	feed
	got []string
	err error
}

func (f *loginFeed) Snapshot(now time.Time) *model.Snapshot {
	s := f.feed.Snapshot(now)
	s.Accounts = []model.Account{{ID: "one", Sign: &model.Sign{}}, {ID: "key", Known: true}}
	return s
}
func (f *loginFeed) CanLogin() bool { return true }
func (f *loginFeed) Login(_ context.Context, id string) error {
	f.got = append(f.got, id)
	return f.err
}
func (f *loginFeed) StopLogin() { f.got = append(f.got, "stop") }

// Only an account on the screen that has a login starts one, and the end of the
// server ends it.
func TestLoginTakesOnlyWhatIsShown(t *testing.T) {
	f := &loginFeed{feed: feed{rev: "1"}}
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
	for _, body := range []string{`{}`, `{"id":"else"}`, `{"id":"key"}`, `{"id":"--help"}`} {
		if w := s.post("/api/login", body); w.Code != 409 || len(f.got) != 0 {
			t.Errorf("%s: %d %q", body, w.Code, f.got)
		}
	}
	for _, body := range []string{`{"id":"one"}`, `{"id":"one","event":"cancel"}`} {
		if w := s.post("/api/login", body); w.Code != 204 {
			t.Errorf("%s: %d", body, w.Code)
		}
	}
	f.err = errors.New("another login is waiting in the browser")
	if w := s.post("/api/login", `{"id":"one"}`); w.Code != 409 {
		t.Error(w.Code)
	}
	hub.Close(true)
	if want := []string{"one", "stop", "one", "stop"}; !slices.Equal(f.got, want) {
		t.Errorf("%q, want %q", f.got, want)
	}
}
