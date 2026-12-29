// Package live runs the adapters on their own clocks and builds snapshots
// from their last good answers.
package live

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/card"
	"github.com/Huy-Hieuu/quarterdeck/internal/config"
	"github.com/Huy-Hieuu/quarterdeck/internal/deck"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/plan"
	"github.com/Huy-Hieuu/quarterdeck/internal/source"
)

const (
	homesEvery = 3 * time.Second
	proofEvery = 3 * time.Second // the sessions, while one of them is on its way to another account
	proofFor   = 3 * time.Minute

	clearsEvery = 15 * time.Second // the team, while a mate clears a task
	askedFor    = 10 * time.Minute // a session that has not taken its preset by then never got the word
)

// Feed is the real fleet.
type Feed struct {
	cfg  *config.Config
	mate *source.Firstmate
	scan sync.Mutex // held while mate, folder and work are read

	folder  *card.Folder
	work    time.Time // change time of the work file that was read
	logTime time.Time // the same of the log of subjects, and its size
	logged  int64
	noted   time.Time // the same of the file of matters
	notedN  int64

	open     source.Sessions
	opened   sync.Mutex // held while the sessions and the choices are read or changed
	switched time.Time  // the last switch, guarded by mu
	teaming  sync.Mutex // held while the team command runs

	mu         sync.Mutex
	homes      []*source.Home
	blocks     []source.Block
	boards     []source.Board
	accounts   []model.Account
	logins     []source.Login
	sessions   []model.Session
	choices    source.Choices
	friction   []model.Repeat
	cards      map[string]card.Card
	plan       *model.Plan
	subjects   []model.Job
	presets    []model.Preset
	asked      map[string]asked // by the id of the session
	team       []model.Crew
	events     []model.Event
	eventsOf   *model.Span // the days they were asked for
	matters    []model.Matter
	mattersBad int // how many matters or items of a command could not be used
	health     map[string]model.Source
	login      *login // the last one that was started here
	changed    func()
	memo       deck.Memo
	rewrites   *rewriter
}

// New prepares the adapters of cfg. Rewrites are kept in store.
func New(cfg *config.Config) *Feed {
	f := &Feed{cfg: cfg, mate: source.NewFirstmate(cfg.Homes), health: map[string]model.Source{}, folder: &card.Folder{Path: cfg.Cards}, open: source.Sessions{Dir: cfg.Accounts.Sessions}}
	if cfg.Rewrite.On() {
		f.rewrites = &rewriter{cmd: cfg.Rewrite, known: map[string]string{}, queue: make(chan [2]string, 64)}
	}
	return f
}

// Rewrites returns the rewriting cache, nil when no command is configured.
func (f *Feed) Rewrites() map[string]string {
	if f.rewrites == nil {
		return nil
	}
	return f.rewrites.copy()
}

// SetRewrites restores the cache of an earlier run.
func (f *Feed) SetRewrites(m map[string]string) {
	if f.rewrites != nil {
		f.rewrites.restore(m)
	}
}

type adapter struct {
	name  string
	off   bool
	every time.Duration
	read  func(context.Context) (func(), error) // the func stores the answer
}

func (f *Feed) adapters(now bool) []adapter {
	c, axi := f.cfg, f.cfg.Quota.QuotaAxi
	if i := slices.Index(axi, "--max-age"); now && i >= 0 && i+1 < len(axi) { // no reading from before
		axi = slices.Delete(slices.Clone(axi), i, i+2)
	}
	sec := func(n int) time.Duration { return time.Duration(n) * time.Second }
	list := []adapter{
		{"Rex", c.Rex.Off, sec(c.Rex.Every), func(ctx context.Context) (func(), error) {
			v, err := source.Rex(ctx, sec(c.Rex.Timeout))
			return func() { f.blocks = v }, err
		}},
		{"quota", c.Quota.Off, sec(c.Quota.Every), func(ctx context.Context) (func(), error) {
			v, logins, err := source.Quota(ctx, source.QuotaOptions{Omp: c.Quota.OmpUsage, Axi: axi,
				DB: c.Quota.OmpDB, Names: c.Quota.Names, Hide: c.Quota.Hide, Timeout: sec(c.Quota.Timeout)})
			return func() { f.accounts, f.logins = v, logins }, err
		}},
		{"Lavish", c.Lavish.Off, sec(c.Lavish.Every), func(ctx context.Context) (func(), error) {
			v, err := source.Boards(ctx, c.Lavish.Command, sec(c.Lavish.Timeout))
			return func() { f.boards = v }, err
		}},
		{"sessions", c.Accounts.Sessions == "", sec(c.Accounts.Every), f.readSessions},
		{"presets", !f.CanPreset(), 5 * time.Minute, func(ctx context.Context) (func(), error) {
			v, err := source.Presets(ctx, sec(c.Accounts.Timeout))
			return func() { f.presets = v }, err
		}},
		{"team", !f.CanClear(), sec(c.Team.Every), func(ctx context.Context) (func(), error) {
			f.teaming.Lock()
			defer f.teaming.Unlock()
			v, err := source.Team(ctx, c.Team.Command, nil, sec(c.Team.Timeout))
			return func() { f.team = v }, err
		}},
		{"calendar", len(c.Calendar.Command) == 0, sec(c.Calendar.Every), func(ctx context.Context) (func(), error) {
			from, to := calendarSpan(time.Now())
			v, err := source.Calendar(ctx, c.Calendar.Command, from, to, sec(c.Calendar.Timeout))
			return func() { f.events, f.eventsOf = v, &model.Span{From: from.Unix(), To: to.Unix()} }, err
		}},
	}
	if len(c.Matters.Command) > 0 { // a file of matters is read with the notes, and says there how it is
		list = append(list, adapter{"matters", false, sec(c.Matters.Every), func(ctx context.Context) (func(), error) {
			v, bad, err := source.MattersFrom(ctx, c.Matters.Command, sec(c.Matters.Timeout))
			if errors.Is(err, source.ErrMissing) { // the person asked for it in the config: it is down, not off
				err = errors.New(model.NoMattersCommand)
			}
			return func() { f.matters, f.mattersBad = v, bad }, err
		}})
	}
	return list
}

// calendarSpan are the days the calendar command is asked for: the month
// before this one, this one and the three after it.
func calendarSpan(now time.Time) (from, to time.Time) {
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	return first.AddDate(0, -1, 0), first.AddDate(0, 4, 0)
}

// CanClear reports whether a command is configured that knows the tasks of the
// mates.
func (f *Feed) CanClear() bool { return len(f.cfg.Team.Command) > 0 }

// Clear asks the mates to clear tasks that are done. The command checks each
// one again before it does.
func (f *Feed) Clear(ctx context.Context, tasks []string) error {
	f.teaming.Lock()
	defer f.teaming.Unlock()
	v, err := source.Team(ctx, f.cfg.Team.Command, tasks, time.Duration(f.cfg.Team.Timeout)*time.Second)
	if err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.team = v
	return nil
}

// readSessions finds the open sessions, and what the settings ask for.
func (f *Feed) readSessions(ctx context.Context) (func(), error) {
	f.opened.Lock()
	defer f.opened.Unlock()
	limit := time.Duration(f.cfg.Accounts.Timeout) * time.Second
	list, err := f.open.Read(ctx, limit)
	if err != nil || len(f.cfg.Accounts.Command) == 0 {
		return func() { f.sessions = list }, err
	}
	s := source.Switch{Do: "read"}
	for _, x := range list {
		if !slices.Contains(s.Folders, x.Folder) {
			s.Folders = append(s.Folders, x.Folder)
		}
	}
	f.mu.Lock()
	s.Accounts = f.logins
	f.mu.Unlock()
	choices, err := source.Switches(ctx, f.cfg.Accounts.Command, s, limit)
	if err != nil { // the sessions are known all the same
		f.mu.Lock()
		f.sessions = list
		f.mu.Unlock()
	}
	return func() { f.sessions, f.choices = list, choices }, err
}

// Switch changes which account folders use, or takes the last change back. The
// sessions follow by themselves, with their next request.
func (f *Feed) Switch(ctx context.Context, s source.Switch) error {
	f.opened.Lock()
	defer f.opened.Unlock()
	f.mu.Lock()
	s.Accounts = f.logins
	f.mu.Unlock()
	if _, err := source.Switches(ctx, f.cfg.Accounts.Command, s, time.Duration(f.cfg.Accounts.Timeout)*time.Second); err != nil {
		return err
	}
	f.mu.Lock()
	f.switched = time.Now()
	f.mu.Unlock()
	return nil
}

// CanSwitch reports whether a command is configured for that.
func (f *Feed) CanSwitch() bool {
	return f.cfg.Accounts.Sessions != "" && len(f.cfg.Accounts.Command) > 0
}

// CanPreset reports whether a command is configured that puts a session on a
// preset.
func (f *Feed) CanPreset() bool {
	return f.cfg.Accounts.Sessions != "" && len(f.cfg.Accounts.Presets) > 0
}

// SetPreset asks an open session to take a preset of omp.
func (f *Feed) SetPreset(ctx context.Context, x model.Session, preset string) error {
	f.opened.Lock()
	at, ok := f.open.Procs[x.ID]
	f.opened.Unlock()
	if !ok {
		return errors.New("this session is closed")
	}
	_, id, _ := strings.Cut(strings.TrimSuffix(filepath.Base(at.File), ".jsonl"), "_")
	err := source.SetPreset{Preset: preset, Session: id, File: at.File, PID: at.PID, Folder: x.Folder, Mate: x.Mate, Task: x.Task}.
		Tell(ctx, f.cfg.Accounts.Presets, time.Duration(f.cfg.Accounts.Timeout)*time.Second)
	if err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.asked == nil {
		f.asked = map[string]asked{}
	}
	f.switched = time.Now()
	f.asked[x.ID] = asked{preset, f.switched}
	return nil
}

// asked is the preset a session was told to take.
type asked struct {
	preset string
	at     time.Time
}

// told are the sessions, with the presets they have not taken yet. The caller
// holds the lock.
func (f *Feed) told(now time.Time) []model.Session {
	if len(f.asked) == 0 || f.sessions == nil {
		return f.sessions
	}
	list := slices.Clone(f.sessions)
	for i := range list {
		if a, ok := f.asked[list[i].ID]; ok && a.preset != list[i].Preset && now.Sub(a.at) < askedFor {
			list[i].Asked = a.preset
		} else {
			delete(f.asked, list[i].ID)
		}
	}
	return list
}

// ReadSessions reads the sessions now.
func (f *Feed) ReadSessions(ctx context.Context) {
	for _, a := range f.adapters(false) {
		if a.name == "sessions" {
			f.read(ctx, a)
		}
	}
}

// wait is how long an adapter rests before it reads again.
func (f *Feed) wait(a adapter) time.Duration {
	f.mu.Lock()
	defer f.mu.Unlock()
	if a.name == "sessions" && time.Since(f.switched) < proofFor {
		return min(proofEvery, a.every)
	}
	if a.name == "team" && slices.ContainsFunc(f.team, func(m model.Crew) bool {
		return slices.ContainsFunc(m.Tasks, func(t model.CrewTask) bool { return t.State == model.CrewClearing })
	}) {
		return min(clearsEvery, a.every)
	}
	return a.every
}

// Refresh reads everything once, also what a tool would answer from memory,
// and waits for it. progress, when it is not
// nil, hears which sources have not answered yet.
func (f *Feed) Refresh(ctx context.Context, progress func(open []string)) {
	if progress == nil {
		progress = func([]string) {}
	}
	open := []string{"firstmate"}
	list := f.adapters(true)
	for _, a := range list {
		if !a.off {
			open = append(open, a.name)
		}
	}
	progress(open)
	done := make(chan string)
	for _, a := range list {
		go func() { f.read(ctx, a); done <- a.name }()
	}
	go func() { f.readHomes(); f.readFriction(); done <- "firstmate" }()
	for range len(list) + 1 {
		name := <-done
		open = slices.DeleteFunc(open, func(s string) bool { return s == name })
		progress(open)
	}
}

// Start keeps reading until ctx ends and calls changed after new facts.
func (f *Feed) Start(ctx context.Context, changed func()) {
	f.mu.Lock()
	f.changed = changed
	f.mu.Unlock()
	f.readHomes()
	f.readFriction()
	for _, a := range f.adapters(false) {
		go func() {
			for {
				if f.read(ctx, a) {
					changed()
				}
				if a.off || !sleep(ctx, f.wait(a)) {
					return
				}
			}
		}()
	}
	go func() {
		for sleep(ctx, homesEvery) {
			if f.readHomes() {
				changed()
			}
		}
	}()
	go func() {
		for sleep(ctx, time.Minute) {
			f.readFriction()
		}
	}()
	if f.rewrites != nil {
		go f.rewrites.work(ctx, changed)
	}
}

func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// read asks one adapter and reports whether the picture may have changed. A
// failing adapter keeps its last answer and says since when it is old.
func (f *Feed) read(ctx context.Context, a adapter) bool {
	if a.off {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.health[a.name] = model.Source{Name: a.name, State: "off"}
		return true
	}
	store, err := a.read(ctx)
	if ctx.Err() != nil {
		return false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	h := f.health[a.name]
	h.Name = a.name
	switch {
	case err == nil:
		store()
		h = model.Source{Name: a.name, State: "ok", At: time.Now().Unix()}
		if a.name == "matters" && f.mattersBad > 0 { // what was left out is said, as for a file
			h.State, h.Note = "down", fmt.Sprintf("cannot use %d of the matters or items", f.mattersBad)
		}
	case errors.Is(err, source.ErrMissing):
		h = model.Source{Name: a.name, State: "off", Note: "missing"}
	default:
		h.State, h.Note = "down", err.Error()
	}
	f.health[a.name] = h
	return true
}

// RefreshDecisions reads the homes now, so a reply is never matched against
// an older text. It reports whether they could be read.
func (f *Feed) RefreshDecisions() bool {
	_, err := f.scanHomes()
	f.readNotes()
	return err == nil
}

func (f *Feed) readHomes() bool {
	changed, _ := f.scanHomes()
	return f.readNotes() || changed
}

// mates reads the homes. A record that breaks the reader makes the source
// "down", it does not stop the server.
func (f *Feed) mates() (homes []*source.Home, changed bool, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("a record cannot be read: %v", r)
		}
	}()
	return f.mate.Read()
}

func (f *Feed) scanHomes() (bool, error) {
	f.scan.Lock() // the timer and a reply may both ask for a read
	defer f.scan.Unlock()
	const name = "firstmate"
	if len(f.cfg.Homes) == 0 {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.health[name] = model.Source{Name: name, State: "off", Note: "no home in the config"}
		return false, nil
	}
	homes, changed, err := f.mates()
	f.mu.Lock()
	defer f.mu.Unlock()
	before := f.health[name]
	h := model.Source{Name: name, State: "ok", At: time.Now().Unix()}
	if err != nil {
		h = model.Source{Name: name, State: "down", At: before.At, Note: err.Error()}
		if f.homes == nil {
			f.homes = homes
		}
	} else {
		var lost []string
		for _, x := range homes {
			if x.Down {
				lost = append(lost, x.Name)
			}
		}
		if lost != nil {
			h.State, h.Note = "down", "cannot read "+strings.Join(lost, ", ")
		}
		f.homes = homes
	}
	f.health[name] = h
	return changed || h.State != before.State, err
}

func (f *Feed) readFriction() {
	if f.cfg.FrictionLog == "" {
		return
	}
	b, err := source.ReadLocalFile(f.cfg.FrictionLog)
	h := model.Source{Name: "friction log", State: "ok", At: time.Now().Unix()}
	var list []model.Repeat
	if err != nil {
		h.State, h.Note = "down", "cannot read the file"
	} else {
		list = source.Frictions(strings.Split(string(b), "\n"))
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.health[h.Name] = h
	if err == nil {
		f.friction = list
	}
}

// Snapshot builds a new picture. The caller owns it.
func (f *Feed) Snapshot(now time.Time) *model.Snapshot {
	f.mu.Lock()
	defer f.mu.Unlock()
	in := deck.Input{Now: now.Unix(), Config: f.cfg, Homes: f.homes, Blocks: f.blocks, Boards: f.boards,
		Accounts: f.tried(now), Sessions: f.told(now), Presets: f.presets, Choices: f.choices, Frictions: f.friction, Cards: f.cards, Memo: &f.memo}
	if f.rewrites != nil {
		in.Rewrite = f.rewrites.get
	}
	if joined := plan.Join(f.plan, f.subjects); joined != nil { // the caller adds the dates of the person to it
		p := *joined
		in.Plan = &p
	}
	s := deck.Build(in)
	s.Team = f.team
	if f.eventsOf != nil {
		if s.Plan == nil {
			s.Plan = &model.Plan{}
		}
		s.Plan.Events, s.Plan.Read = f.events, f.eventsOf
	}
	s.Matters = slices.Clone(f.matters) // the server writes on each what the person saw
	mate := "first mate"
	if len(f.homes) > 0 {
		mate = f.homes[0].Name
	}
	deck.Questions(s, mate)
	for _, name := range []string{"firstmate", "Rex", "quota", "Lavish", "sessions", "presets", "team", "calendar", "friction log", "cards", "work file", "subjects", "matters"} {
		if h, ok := f.health[name]; ok {
			s.Sources = append(s.Sources, h)
		} else if name == "Rex" || name == "quota" || name == "Lavish" {
			s.Reading = true
		}
	}
	return s
}

// readSubjects reads the log of subjects when it changed.
func (f *Feed) readSubjects(note func(name, err string)) bool {
	if f.cfg.Subjects == "" {
		return false
	}
	fi, err := os.Stat(f.cfg.Subjects)
	if err == nil && fi.Size() == f.logged && fi.ModTime().Equal(f.logTime) {
		return false
	}
	var b []byte
	size, at := int64(0), time.Time{}
	if err == nil {
		size, at = fi.Size(), fi.ModTime()
		b, err = source.ReadTail(f.cfg.Subjects)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) { // without a file nothing was said yet
		note("subjects", "cannot read the file")
		return false
	}
	f.logged, f.logTime = size, at
	list, bad := plan.Subjects(b, time.Local)
	f.mu.Lock()
	changed := len(list)+len(f.subjects) > 0
	f.subjects = list
	f.mu.Unlock()
	if bad > 0 {
		note("subjects", fmt.Sprintf("cannot use %d of the lines", bad))
	} else {
		note("subjects", "")
	}
	return changed
}

// readMatters reads the file of matters when it changed. What cannot be read
// is said, and what was read before stays: a writer that is half way must not
// take the page from under the person.
func (f *Feed) readMatters(note func(name, err string)) bool {
	path := f.cfg.Matters.File
	if path == "" {
		return false
	}
	fi, err := os.Stat(path)
	if err == nil && fi.Size() == f.notedN && fi.ModTime().Equal(f.noted) {
		return false
	}
	if errors.Is(err, fs.ErrNotExist) {
		f.noted, f.notedN = time.Time{}, 0
		note("matters", model.NoMatters)
		return false
	}
	var b []byte
	if err == nil {
		b, err = source.ReadLocalFile(path)
	}
	if err != nil {
		note("matters", "cannot read the file")
		return false
	}
	f.noted, f.notedN = fi.ModTime(), fi.Size() // a broken file is read once, not every few seconds
	list, bad, err := source.Matters(b)
	if err != nil { // half written, or not what the README says
		note("matters", err.Error())
		return false
	}
	f.mu.Lock()
	f.matters = list
	f.mu.Unlock()
	if bad > 0 {
		note("matters", fmt.Sprintf("cannot use %d of the matters or items", bad))
	} else {
		note("matters", "")
	}
	return true
}

// readNotes reads what the first mate writes for the person: the cards and the
// work file. It reports whether something changed.
func (f *Feed) readNotes() bool {
	f.scan.Lock()
	defer f.scan.Unlock()
	changed := false
	note := func(name, problem string) {
		f.mu.Lock()
		defer f.mu.Unlock()
		before := f.health[name]
		h := model.Source{Name: name, State: "ok", At: time.Now().Unix(), Note: problem}
		if problem != "" {
			h.State, h.At = "down", before.At
		}
		f.health[name] = h
		changed = changed || h.State != before.State || h.Note != before.Note
	}
	if f.cfg.Cards != "" {
		cards, bad, new, err := f.folder.Read()
		if cards == nil {
			cards = map[string]card.Card{} // configured, so what has no card stays folded
		}
		f.mu.Lock()
		f.cards = cards
		f.mu.Unlock()
		changed = changed || new
		switch {
		case err != nil:
			note("cards", "cannot read the folder")
		case bad > 0:
			note("cards", fmt.Sprintf("cannot use %d of the files, see quarterdeck card check", bad))
		default:
			note("cards", "")
		}
	}
	changed = f.readSubjects(note) || changed
	changed = f.readMatters(note) || changed
	if f.cfg.Work != "" {
		fi, err := os.Stat(f.cfg.Work)
		if errors.Is(err, fs.ErrNotExist) { // not written yet
			f.mu.Lock()
			changed = changed || f.plan != nil
			f.plan, f.work = nil, time.Time{}
			delete(f.health, "work file")
			f.mu.Unlock()
			return changed
		}
		if err == nil && fi.ModTime().Equal(f.work) {
			return changed
		}
		var p *model.Plan
		var b []byte
		bad := 0
		if err == nil {
			f.work = fi.ModTime()
			if b, err = source.ReadLocalFile(f.cfg.Work); err == nil {
				p, bad, err = plan.Read(b, time.Local)
			}
		}
		if err != nil {
			note("work file", "cannot read the file")
			return changed
		}
		f.mu.Lock()
		f.plan = p
		f.mu.Unlock()
		changed = true
		if bad > 0 {
			note("work file", fmt.Sprintf("cannot use the options of %d rows, see quarterdeck card check", bad))
		} else {
			note("work file", "")
		}
	}
	return changed
}
