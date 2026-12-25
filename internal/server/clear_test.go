package server

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/config"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
)

type clearFeed struct {
	feed
	got []string
	err error
}

func (f *clearFeed) Snapshot(now time.Time) *model.Snapshot {
	s := f.feed.Snapshot(now)
	s.Team = []model.Crew{{Name: "shop", Tasks: []model.CrewTask{{ID: "shop/a", State: model.CrewDone, Clear: true}, {ID: "shop/b", State: model.CrewWaiting}}}}
	return s
}
func (f *clearFeed) CanClear() bool { return true }
func (f *clearFeed) Clear(_ context.Context, tasks []string) error {
	f.got = append(f.got, tasks...)
	return f.err
}

// Only tasks the screen calls safe reach the command, and its reason comes back.
func TestClearTakesOnlyWhatIsSafe(t *testing.T) {
	f := &clearFeed{feed: feed{rev: "1"}}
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
	for _, body := range []string{`{}`, `{"tasks":["shop/b"]}`, `{"tasks":["shop/a","shop/b"]}`, `{"tasks":["shop/a; rm"]}`} {
		if w := s.post("/api/clear", body); w.Code != 409 || len(f.got) != 0 {
			t.Errorf("%s: %d %q", body, w.Code, f.got)
		}
	}
	if w := s.post("/api/clear", `{"tasks":["shop/a"]}`); w.Code != 204 || !slices.Equal(f.got, []string{"shop/a"}) {
		t.Errorf("%d %q", w.Code, f.got)
	}
	f.err = errors.New("work is not saved")
	w := s.post("/api/clear", `{"tasks":["shop/a"]}`)
	var no struct{ Err string }
	if json.Unmarshal(w.Body.Bytes(), &no); w.Code != 409 || no.Err != "work is not saved" {
		t.Errorf("%d %q", w.Code, no.Err)
	}
}
