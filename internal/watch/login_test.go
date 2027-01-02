package watch

import (
	"context"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/server"
	"github.com/Huy-Hieuu/quarterdeck/internal/tty"
)

// served connects the stage to a real server with the same demo.
func (s *stage) served() {
	web := fstest.MapFS{"deck.html": {}, "strip.html": {}, "static/a.js": {}}
	l, err := server.Listen(context.Background(), s.opt.Config, 0, server.Fleet{Feed: s.fleet}, fs.FS(web))
	if err != nil {
		s.Fatal(err)
	}
	s.Cleanup(func() { l.Stop(true) })
	s.link.to = server.Client{URL: l.URL, Token: l.Token}
	time.Sleep(50 * time.Millisecond)
	l.Publish()
	s.clock = time.Now()
	s.feed(nil)
}

// serverSays waits for the server, and shows what it changed.
func (s *stage) serverSays() {
	s.Helper()
	for s.busy {
		select {
		case f := <-s.do:
			f()
		case <-time.After(5 * time.Second):
			s.Fatal("no answer")
		}
	}
	s.feed(nil)
	s.paint(s.w, s.h)
}

func (s *stage) clickOn(zone string) {
	s.Helper()
	g := s.paint(s.w, s.h)
	s.shown = g // the pointer meets what is on the screen
	for y := range g.H {
		for x := range g.W {
			if z, ok := s.hit(x, y); ok && z.name == zone {
				s.key(tty.Key{Name: "press", X: x, Y: y})
				s.key(tty.Key{Name: "release", X: x, Y: y})
				return
			}
		}
	}
	s.Fatalf("%q is not on the screen\n%s", zone, g)
}

func (s *stage) try(name string) *model.Try {
	for i := range s.snap.Accounts {
		if a := &s.snap.Accounts[i]; a.Name == name {
			return a.Try
		}
	}
	return nil
}

// accountRow is the number of an account on the page.
func (s *stage) accountRow(name string) string {
	for i, a := range s.accounts(0) {
		if a.Name == name {
			return num(i)
		}
	}
	return ""
}

func TestLoginByMouseAndKey(t *testing.T) {
	for _, sessions := range []bool{true, false} {
		for _, size := range [][2]int{{110, 40}, {45, 60}} {
			s := newStage(t, "en", "")
			s.w, s.h = size[0], size[1]
			s.served()
			if !sessions {
				s.bare = true
				s.feed(nil)
			}
			s.press("/q")
			s.clock = time.Now()
			s.clickOn("login:" + s.accountRow("spare"))
			s.serverSays()
			if a := s.try("spare"); a == nil || a.State != model.TryWait {
				t.Fatalf("%v: %+v", size, a)
			}
			if got := s.paint(s.w, s.h).String(); !strings.Contains(got, "browser is open") || !strings.Contains(got, "cancel") {
				t.Errorf("%v\n%s", size, got)
			}
			s.clickOn("login:" + s.accountRow("spare")) // the second click of a double click
			if s.serverSays(); s.try("spare") == nil {
				t.Error("a double click ends its own login")
			}
			s.clickOn("login:" + s.accountRow("lab")) // one at a time
			if s.busy || !strings.Contains(s.toast, "login of spare") {
				t.Errorf("%q", s.toast)
			}
			s.wait(3 * time.Second)
			s.clickOn("login:" + s.accountRow("spare"))
			if s.serverSays(); s.try("spare") != nil {
				t.Error("it was not cancelled")
			}
		}
	}
	s := newStage(t, "en", "")
	s.served()
	s.press("/q", "down", "down", "/k")
	s.serverSays()
	if a := s.try("lab"); a == nil || a.State != model.TryWait {
		t.Errorf("%+v", a)
	}
	s.wait(3 * time.Second)
	s.press("/k")
	if s.serverSays(); s.try("lab") != nil {
		t.Error("the key does not cancel")
	}
}

// The home names a login that ends, also when the matters are its first page.
func TestHomeWarnsOfALogin(t *testing.T) {
	for _, matters := range []bool{true, false} {
		for _, size := range [][2]int{{170, 50}, {130, 46}, {45, 44}, {45, 24}} {
			s := stageWith(t, "en", "", matters)
			s.w, s.h = size[0], size[1]
			if got := s.paint(s.w, s.h).String(); !strings.Contains(got, "login: spare") {
				t.Errorf("matters %v, %v\n%s", matters, size, got)
			}
		}
	}
}

func TestLoginSaysHowItWent(t *testing.T) {
	for want, try := range map[string]model.Try{
		"logged in as lab@example.com":                {State: model.TryDone, As: "lab@example.com"},
		"logged in as mia@example.com, not":           {State: model.TryOther, As: "mia@example.com", Want: "lab@example.com"},
		"Log in again as lab@example.com":             {State: model.TryOther, As: "mia@example.com", Want: "lab@example.com"},
		"login stopped with an error: access denied":  {State: model.TryFailed, Why: "access denied"},
		"login stopped: nobody completed it":          {State: model.TryLate},
		"browser is open: log in as lab@":             {State: model.TryWait, Want: "lab@example.com"},
		"code for the page: AB12-CD34":                {State: model.TryWait, Want: "lab@example.com", Code: "AB12-CD34"},
		"logged in, but omp did not name the account": {State: model.TryDone},
	} {
		s := newStage(t, "en", "")
		s.press("/q", "down", "down")
		s.feed(func(n *model.Snapshot) {
			for i := range n.Accounts {
				if n.Accounts[i].Name == "lab" {
					n.Accounts[i].Try = &try
				}
			}
		})
		s.wants(want)
	}
}
