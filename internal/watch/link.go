package watch

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"sync"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/agent"
	"github.com/Huy-Hieuu/quarterdeck/internal/config"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/server"
	"github.com/Huy-Hieuu/quarterdeck/internal/state"
)

// Options say what to watch.
type Options struct {
	Config *config.Config
	Fleet  func() server.Fleet // a fresh one each time this process becomes the owner
	File   state.File          // an empty folder: a demo, nobody else can see it
	Web    fs.FS
	Agent  agent.Agent // answers the person in every section, nil without one

	Colour bool   // NO_COLOR is not set
	Theme  string // the colours to start with, "" for the last ones
	Less   bool   // things change without moving

	Program Program
}

// link keeps a connection to the one server that owns the answers. When no
// process owns the state folder, it starts that server inside this process. So
// there is only ever one place that takes and sends replies.
type link struct {
	Options
	got  func(*model.Snapshot)
	lost func()

	mu    sync.Mutex
	to    server.Client
	local *server.Local
}

// run returns when ctx ends, or with an error that trying again cannot fix.
func (l *link) run(ctx context.Context) error {
	for ctx.Err() == nil {
		if l.File.Dir == "" {
			return l.own(ctx, nil)
		}
		lock, err := l.File.TryOwn()
		if err != nil {
			return err
		}
		if lock != nil {
			err = l.own(ctx, lock)
			lock.Release()
			if err != nil {
				return err
			}
		} else if o := l.File.Owner(); o != nil {
			if !l.joins(o, l.Config.Key()) {
				return fmt.Errorf("%s runs with another config and the same state folder: use --state-dir", o.URL)
			}
			c := server.Client{URL: o.URL, Token: o.Token}
			l.set(c, nil)
			c.Events(ctx, l.got)
		}
		l.lost()
		pause(ctx, 200*time.Millisecond)
	}
	return nil
}

// joins reports whether a watch with this config may show what the owner of the
// state folder reads. The same file with other words in it is no other config:
// the owner only has not read it again yet.
func (l *link) joins(o *state.Owner, key string) bool {
	return o == nil || o.Config == key || o.File != "" && o.File == l.Program.Config
}

// own is the server until ctx ends or a `serve` wants to take over.
func (l *link) own(ctx context.Context, lock *state.Lock) error {
	local, err := server.Listen(ctx, l.Config, 0, l.Fleet(), l.Web)
	if err != nil {
		return err
	}
	c := server.Client{URL: local.URL, Token: local.Token}
	l.set(c, local)
	defer l.set(server.Client{}, nil)
	defer local.Stop(true)
	if lock != nil {
		if err := lock.Announce(state.Owner{Kind: state.Watch, URL: local.URL, Token: local.Token, Config: l.Config.Key(), File: l.Program.Config}); err != nil {
			return err
		}
	}
	reading, stop := context.WithCancel(ctx)
	defer stop()
	go func() {
		for reading.Err() == nil {
			c.Events(reading, l.got)
			pause(reading, 200*time.Millisecond)
		}
	}()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-local.Failed:
			return err
		case <-tick.C:
			if lock != nil && lock.Wanted() && local.Stop(false) {
				return nil
			}
		}
	}
}

func (l *link) set(c server.Client, local *server.Local) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.to, l.local = c, local
}

// unsent counts the replies that are lost when this process ends now. A server
// in another process sends them without us.
func (l *link) unsent() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.local == nil {
		return 0
	}
	return l.local.Unsent()
}

var errNet = errors.New("net")

// post sends a request to the owner.
func (l *link) post(ctx context.Context, path string, body map[string]any, out any) (int, error) {
	for wait := 0; ; wait++ {
		l.mu.Lock()
		c := l.to
		l.mu.Unlock()
		if c.URL != "" {
			return c.Post(ctx, path, body, out)
		}
		if l.got == nil || wait == 50 || ctx.Err() != nil {
			return 0, errNet
		}
		pause(ctx, 100*time.Millisecond) // it starts at this moment
	}
}

// mine reports whether the server is in this process.
func (l *link) mine() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.local != nil
}

func pause(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}
