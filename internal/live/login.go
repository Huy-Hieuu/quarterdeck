package live

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/source"
)

const loginSeen = 10 * time.Minute // how long the screen says how a login went

var loginFor = 10 * time.Minute // a page that nobody finishes in that time is forgotten

// login is one that was started here. There is one at a time: the provider
// sends the browser back to a fixed port of this computer.
type login struct {
	account string // its id
	try     model.Try
	stop    context.CancelFunc
	ended   chan struct{} // closed when its program is gone
}

// CanLogin reports whether a login can be started here.
func (f *Feed) CanLogin() bool { return !f.cfg.Quota.Off && len(f.cfg.Quota.OmpLogin) > 0 }

// Login starts a login for the provider of an account. A second call for the
// same account while it waits changes nothing.
func (f *Feed) Login(ctx context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if l := f.login; l != nil && l.try.State == model.TryWait {
		if l.account == id {
			return nil
		}
		return errors.New("another login is waiting in the browser")
	}
	i := slices.IndexFunc(f.accounts, func(a model.Account) bool { return a.ID == id && a.Sign != nil })
	if i < 0 {
		return errors.New("this account has no login")
	}
	limited, stop := context.WithTimeout(ctx, loginFor)
	l := &login{account: id, stop: stop, ended: make(chan struct{}),
		try: model.Try{State: model.TryWait, At: time.Now().Unix(), Want: f.accounts[i].Sign.Email}}
	f.login = l
	go f.signIn(ctx, limited, l, f.accounts[i].Sign)
	return nil
}

func (f *Feed) signIn(ctx, limited context.Context, l *login, a *model.Sign) {
	defer l.stop()
	who, err := source.SignIn(limited, f.cfg.Quota.OmpLogin, a.Provider, func(code string) {
		f.mu.Lock()
		l.try.Code = code
		f.mu.Unlock()
		f.tell()
	})
	f.mu.Lock()
	l.try = went(who, err, a)
	if errors.Is(err, context.Canceled) { // the person knows: the row is as before
		f.login = nil
	}
	f.mu.Unlock()
	close(l.ended)
	f.tell()
	if err != nil {
		return
	}
	for _, a := range f.adapters(true) { // the new login and its quota, now
		if a.name == "quota" {
			f.read(ctx, a)
		}
	}
	f.ReadSessions(ctx)
	f.tell()
}

// went says how a login ended that was meant for an account.
func went(who source.Signed, err error, a *model.Sign) model.Try {
	t := model.Try{State: model.TryDone, At: time.Now().Unix(), As: who.Email, Want: a.Email}
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		t.State = model.TryLate
	case err != nil:
		t.State, t.Why = model.TryFailed, err.Error()
	case !who.Is(a):
		t.State = model.TryOther
		if strings.EqualFold(who.Email, a.Email) { // one address can be in two teams
			t.As, t.Want = who.Email+" ("+who.Org+")", a.Email+" ("+a.Org+")"
		}
	}
	if !strings.Contains(t.As, "@") { // a number says nothing to a person
		t.As = ""
	}
	return t
}

func (f *Feed) tell() {
	f.mu.Lock()
	changed := f.changed
	f.mu.Unlock()
	if changed != nil {
		changed()
	}
}

// StopLogin ends the login that waits, and its program with it.
func (f *Feed) StopLogin() {
	f.mu.Lock()
	l := f.login
	f.mu.Unlock()
	if l != nil {
		l.stop()
		<-l.ended
	}
}

// tried are the accounts, with the login that was started here on its row. The
// caller holds the lock.
func (f *Feed) tried(now time.Time) []model.Account {
	list := slices.Clone(f.accounts)
	l := f.login
	if l == nil || l.try.State != model.TryWait && now.Unix()-l.try.At > int64(loginSeen/time.Second) {
		return list
	}
	for i := range list {
		if list[i].ID == l.account && list[i].Sign != nil {
			t := l.try
			list[i].Try = &t
		}
	}
	return list
}
