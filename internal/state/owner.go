package state

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// Only one process at a time owns a state folder: it alone writes the answers
// and sends the replies. The others are its clients. Two locks do it, so a
// process that dies gives everything back:
//
//	owner.lock  is held by the owner
//	next.lock   is held by a server that wants to be the owner; a `watch` that
//	            owns the folder sees it and hands over
//
// owner.json says where the owner answers. It counts only while the lock is held.

// Kinds of owners.
const (
	Serve = "serve"
	Watch = "watch"
)

// Owner is the content of owner.json.
type Owner struct {
	Kind   string `json:"kind"`
	URL    string `json:"url"`
	Token  string `json:"token"`
	Config string `json:"config"` // see config.Key
	File   string `json:"config_file,omitempty"`
	PID    int    `json:"pid"`
}

// Lock is the right to own the folder.
type Lock struct {
	file File
	own  *os.File
}

func (f File) lock(name string) (*os.File, error) {
	l, err := os.OpenFile(filepath.Join(f.Dir, name), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	for {
		err = syscall.Flock(int(l.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err != syscall.EINTR {
			break
		}
	}
	if err != nil {
		l.Close()
		if err == syscall.EWOULDBLOCK {
			return nil, errHeld
		}
		return nil, fmt.Errorf("lock %s: %w", l.Name(), err)
	}
	return l, nil
}

var errHeld = errors.New("another process holds the lock")

// TryOwn returns nil when another process owns the folder or waits for it.
func (f File) TryOwn() (*Lock, error) {
	if err := f.prepare(); err != nil {
		return nil, err
	}
	next, err := f.lock("next.lock")
	if err == nil {
		defer next.Close()
		var own *os.File
		if own, err = f.lock("owner.lock"); err == nil {
			return &Lock{file: f, own: own}, nil
		}
	}
	if err == errHeld {
		return nil, nil
	}
	return nil, err
}

// Own waits until the folder is free. It fails at once when a server owns it,
// because a server does not hand over. waiting is called once when that takes a while.
func (f File) Own(ctx context.Context, waiting func()) (*Lock, error) {
	if err := f.prepare(); err != nil {
		return nil, err
	}
	var next *os.File
	for n := 0; ; n++ {
		var err error
		if next == nil {
			if next, err = f.lock("next.lock"); err == nil {
				defer next.Close()
			}
		}
		if next != nil {
			var own *os.File
			if own, err = f.lock("owner.lock"); err == nil {
				return &Lock{file: f, own: own}, nil
			}
		}
		if err != errHeld {
			return nil, err
		}
		if o := f.Owner(); o != nil && o.Kind == Serve {
			return nil, fmt.Errorf("a server with the same state folder already runs on %s", o.URL)
		}
		if n == 5 { // a program that only prints is done by now
			waiting()
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// Owner reads who owns the folder, nil when nobody says so.
func (f File) Owner() *Owner {
	if f.check() != nil {
		return nil
	}
	b, err := os.ReadFile(filepath.Join(f.Dir, "owner.json"))
	if err != nil {
		return nil
	}
	o := &Owner{}
	if json.Unmarshal(b, o) != nil || o.URL == "" || syscall.Kill(o.PID, 0) == syscall.ESRCH {
		return nil // half a story, or the one that wrote it is dead
	}
	return o
}

// Announce tells the others where the owner answers.
func (l *Lock) Announce(o Owner) error {
	o.PID = os.Getpid()
	b, err := json.Marshal(o)
	if err != nil {
		return err
	}
	return l.file.write("owner.json", b)
}

// Wanted reports whether a server waits for the folder.
func (l *Lock) Wanted() bool {
	next, err := l.file.lock("next.lock")
	if err == nil {
		next.Close()
	}
	return err == errHeld
}

// Release gives the folder back.
func (l *Lock) Release() {
	os.Remove(filepath.Join(l.file.Dir, "owner.json"))
	l.own.Close() // the lock goes with it
}
