package demo

import (
	"context"
	"errors"
	"maps"
	"slices"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/source"
)

// takesOver is how long an invented session works on before its next request
// goes to the other account.
const takesOver = 6 * time.Second

// chosen are the accounts the invented settings ask for.
type chosen struct {
	usual   string            // the default account
	folders map[string]string // folders with a choice of their own
}

// open are the invented sessions. A folder stands for the work in it.
var open = []struct {
	folder, name, mate, task, account string
	idle                              int // minutes since it wrote something
	subs                              []string
}{
	{"/demo/first-mate", "first mate", "first mate", "", "studio", 0, []string{"Link check"}},
	{"/demo/release-notes", "Release notes", "first mate", "release-notes", "studio", 0, nil},
	{"/demo/shop", "shop-api", "shop-api", "", "studio", 25, nil},
	{"/demo/order-search", "Order search", "shop-api", "order-search", "work", 0, []string{"Accent names", "Load test"}},
	{"/demo/data", "data", "data", "", "studio", 72, nil},
	{"/demo/invoice-export", "Invoice export", "data", "invoice-export", "lab", 70, nil},
	{"/demo/mobile", "mobile", "mobile", "", "work", 141, nil},
}

// sessions are the open ones as they are at now. The caller holds the lock.
func (f *Fleet) sessions(now time.Time) ([]model.Session, source.Choices) {
	if f.switched && f.asked.IsZero() {
		f.asked = now
	}
	c := source.Choices{Default: []string{f.choice.usual}, Folders: map[string][]string{}}
	for dir, id := range f.choice.folders {
		c.Folders[dir] = []string{id}
	}
	var out []model.Session
	for _, o := range open {
		want := f.choice.folders[o.folder]
		if want == "" {
			want = f.choice.usual
		}
		is, ok := f.uses[o.folder]
		if !ok {
			is.id = o.account
		}
		if o.idle == 0 && is.id != want && f.switched && now.Sub(f.asked) >= takesOver {
			is.id, is.at = want, now.Unix()
			f.uses[o.folder] = is
		}
		x := model.Session{ID: o.folder[len("/demo/"):], Folder: o.folder, Name: o.name, Mate: o.mate, Provider: "claude", Account: is.id, Moved: is.at, At: now.Unix() - int64(o.idle)*60}
		x.Model, x.Level = "opus-5", "high"
		if name := f.on[x.ID]; name != "" {
			i := slices.IndexFunc(presets, func(p model.Preset) bool { return p.Name == name })
			x.Model, x.Level, x.Preset = presets[i].Model, presets[i].Level, name
		}
		if o.task != "" {
			x.Task = o.mate + "/" + o.task
		}
		for _, s := range o.subs {
			x.Subs = append(x.Subs, model.Session{ID: x.ID + "/" + s, Folder: x.Folder, Name: s, Provider: x.Provider, Account: x.Account, At: x.At})
		}
		out = append(out, x)
	}
	return out, c
}

// use is the account a session was moved to, and when.
type use struct {
	id string
	at int64
}

var presets = []model.Preset{{Name: "light", Model: "haiku-5", Level: "low"}, {Name: "normal", Model: "sonnet-5", Level: "medium"}, {Name: "deep", Model: "opus-5", Level: "high"}}

// CanPreset is always true as well.
func (f *Fleet) CanPreset() bool { return true }

// SetPreset puts an invented session on a preset, which it takes at once.
func (f *Fleet) SetPreset(_ context.Context, x model.Session, preset string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.on == nil {
		f.on = map[string]string{}
	}
	f.on[x.ID] = preset
	return nil
}

// CanSwitch is always true: nothing real changes.
func (f *Fleet) CanSwitch() bool { return true }

// ReadSessions has nothing to read.
func (f *Fleet) ReadSessions(context.Context) {}

// Switch changes the invented settings, or takes the last change back.
func (f *Fleet) Switch(_ context.Context, s source.Switch) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if s.Do == "undo" {
		n := len(f.before)
		if n == 0 {
			return errors.New("there is no change to undo")
		}
		f.choice, f.before = f.before[n-1], f.before[:n-1]
	} else {
		f.before = append(f.before, chosen{f.choice.usual, maps.Clone(f.choice.folders)})
		if len(s.Folders) == 0 {
			f.choice.usual = s.Account
		}
		for _, dir := range s.Folders {
			if f.choice.folders[dir] = s.Account; s.Account == "" {
				delete(f.choice.folders, dir)
			}
		}
	}
	f.switched, f.asked = true, time.Time{}
	if f.changed != nil { // the proof comes a little later
		time.AfterFunc(takesOver+time.Second, f.changed)
	}
	return nil
}

// begin is how the invented settings stand at the start: every session has the
// account it asks for.
func begin() chosen {
	c := chosen{usual: "studio", folders: map[string]string{}}
	for _, o := range open {
		if o.account != c.usual {
			c.folders[o.folder] = o.account
		}
	}
	return c
}

// pageTime is how long the invented person needs in the browser, which is not
// opened.
const pageTime = 6 * time.Second

// signing is an invented login.
type signing struct {
	account string
	at      time.Time
	timer   *time.Timer
}

// CanLogin is always true: nothing real is started.
func (f *Fleet) CanLogin() bool { return true }

// Login ends well after a moment. Only the one of work ends with another
// account, to show what the screen says then.
func (f *Fleet) Login(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if s := f.signing; s != nil && time.Since(s.at) < pageTime {
		if s.account == id {
			return nil
		}
		return errors.New("another login is waiting")
	}
	s := &signing{account: id, at: time.Now()}
	s.timer = time.AfterFunc(pageTime+100*time.Millisecond, func() {
		f.mu.Lock()
		if f.signed == nil {
			f.signed = map[string]time.Time{}
		}
		if f.signing == s && id != "work" {
			f.signed[id] = s.at
		}
		changed := f.changed
		f.mu.Unlock()
		if changed != nil {
			changed()
		}
	})
	f.signing = s
	return nil
}

// StopLogin forgets the login that waits.
func (f *Fleet) StopLogin() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if s := f.signing; s != nil && s.timer.Stop() {
		f.signing = nil
	}
}

// logins invents how the login of each account stands. The caller holds the
// lock.
func (f *Fleet) logins(list []model.Account, now time.Time) {
	ago := func(days int) int64 { return now.AddDate(0, 0, -days).Unix() }
	for i := range list {
		a := &list[i]
		s := &model.Sign{Email: a.Name + "@example.com"}
		switch a.Name {
		case "studio": // a login of a year: its end is known
			s.At, s.Ends = ago(30), now.AddDate(0, 0, 335).Unix()
		case "work":
			s.At, s.Ends, s.Guess = ago(9), ago(9-27), true
		case "lab":
			s.At, s.Ends, s.Guess = ago(24), ago(24-27), true
		case "grok": // nothing says when it ends
			s.At = ago(94)
		case "spare":
			s.At, s.Ends = ago(29), ago(1)
		}
		if at, ok := f.signed[a.Name]; ok {
			if s.At = at.Unix(); a.Name != "grok" && a.Name != "studio" {
				s.Ends, s.Guess = at.AddDate(0, 0, 27).Unix(), true
			}
			if a.Name == "spare" {
				a.NoLogin, a.Known, a.Week = false, true, &model.Limit{Left: 100}
			}
		}
		if x := f.signing; x != nil && x.account == a.Name {
			t := &model.Try{State: model.TryWait, At: x.at.Unix(), Want: s.Email}
			if a.Name == "grok" {
				t.Code = "DEMO-2412"
			}
			if now.Sub(x.at) >= pageTime {
				t.State, t.Code, t.At, t.As = model.TryDone, "", x.at.Add(pageTime).Unix(), s.Email
				if a.Name == "work" {
					t.State, t.As = model.TryOther, "home@example.com"
				}
			}
			a.Try = t
		}
		a.Sign = s
	}
}

// named gives the invented accounts the ids their sessions use.
func named(list []model.Account) {
	for i := range list {
		a := &list[i]
		if a.ID, a.Provider = a.Name, "claude"; a.Name == "grok" {
			a.Provider = "grok"
		}
	}
}
