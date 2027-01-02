package watch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/paint"
	"github.com/Huy-Hieuu/quarterdeck/internal/state"
)

// Program is how the person started this process, so that it can start again in
// the same place. Without a path it only reads again.
type Program struct {
	Name   string // as it was typed
	Path   string // a link stays a link, so it leads to the newest build
	Args   []string
	Config string // the file with the settings
}

// Launched finds the program this process was started with.
func Launched(config string) Program {
	p := Program{Name: os.Args[0], Args: os.Args[1:], Config: config}
	path, err := exec.LookPath(os.Args[0])
	if err == nil {
		path, err = filepath.Abs(path)
	}
	if err != nil {
		path, _ = os.Executable()
	}
	p.Path = path
	return p
}

// build tells two files at the path of the program apart.
func (p Program) build() string {
	fi, err := os.Stat(p.Path)
	if p.Path == "" || err != nil || !fi.Mode().IsRegular() {
		return ""
	}
	var file any
	if s, ok := fi.Sys().(*syscall.Stat_t); ok {
		file = s.Ino
	}
	return fmt.Sprint(file, fi.Size(), fi.ModTime().UnixNano())
}

func (p Program) settings() string {
	b, _ := os.ReadFile(p.Config) // no file is an answer too
	return string(b)
}

// CheckFlag asks a program whether it could start with the other arguments.
const CheckFlag = "check-start"

// check runs the program that would take over. It returns the key of the
// config it would use, or what it says is wrong.
func (p Program) check(ctx context.Context) (key string, err error) {
	ctx, stop := context.WithTimeout(ctx, 15*time.Second)
	defer stop()
	c := exec.CommandContext(ctx, p.Path, append(slices.Clone(p.Args), "--"+CheckFlag)...)
	c.WaitDelay = time.Second
	b, err := c.CombinedOutput()
	says, _, _ := strings.Cut(strings.TrimSpace(string(b[:min(len(b), 4<<10)])), "\n")
	key, ok := strings.CutPrefix(says, "ready ")
	switch {
	case ctx.Err() != nil:
		return "", errors.New("no answer")
	case err != nil && says == "":
		return "", pathless(err)
	case err != nil || !ok:
		says = strings.TrimPrefix(says, "quarterdeck: ")
		if p.Config != "" { // one line has no room for the folder
			says = strings.ReplaceAll(says, p.Config, filepath.Base(p.Config))
		}
		return "", errors.New(says)
	}
	return key, nil
}

// pathless is an error without the path, which the person knows.
func pathless(err error) error {
	var p *os.PathError
	if errors.As(err, &p) {
		return p.Err
	}
	return err
}

const luggageEnv = "QUARTERDECK_LUGGAGE" // the open file with what the next process takes over

// luggage is what a restart must not lose.
type luggage struct {
	Snap                        *model.Snapshot
	Cur, View, Theme            string
	Order                       []string
	Heads                       map[string]string
	All, Stay                   bool
	Agent, Sel, Down, Seen      int
	Scroll                      int
	Typing, Target, Text, Final string
	At                          int
	Rev, Base                   string
	Date                        *model.Date
	Drafts, Finals              map[string]string
	Past                        [][3]string
	Answered                    map[string]int64
	Undone                      map[string]model.Answer
	Checked                     int64
	Panes                       state.Panes
	Trail                       []spot
	Folds                       map[string]bool
	Matter, Row                 string // the matter in the middle, and its chosen row
	Unfolded                    map[string]bool
	SawAt                       map[string]int64 // what was seen of a matter when it was opened: the marks of news stay
	Lit                         string           // the open question of the matter
	Rest                        bool             // or the rest of it is open
}

func (u *ui) pack() *luggage {
	l := &luggage{Snap: u.snap, Cur: u.cur, View: u.view, Order: u.order, Heads: u.heads, All: u.all, Stay: u.stay, Agent: u.agent, Sel: u.sel, Down: u.down, Seen: u.seen, Scroll: u.scroll,
		Typing: u.typing, Target: u.target, Text: string(u.field.text), At: u.field.at, Final: u.final, Rev: u.rev, Base: u.base, Date: u.editDate,
		Drafts: u.drafts, Finals: u.finals, Answered: u.answered, Undone: u.undone, Checked: u.checked, Panes: u.panes, Trail: u.trail, Folds: u.folds,
		Matter: u.matter, Row: u.rowKey, Unfolded: u.unfolded, SawAt: u.sawAt, Lit: u.lit, Rest: u.restOn}
	if !u.auto {
		l.Theme = u.p.ID
	}
	for _, c := range u.past {
		l.Past = append(l.Past, [3]string{c.id, c.draft, c.final})
	}
	return l
}

func (u *ui) unpack(l *luggage) {
	if l == nil {
		return
	}
	if t := paint.Named(l.Theme); t != nil && u.p != paint.Mono {
		u.p, u.auto = t, false
	}
	for to, from := range map[*map[string]string]map[string]string{&u.drafts: l.Drafts, &u.finals: l.Finals} {
		if from != nil {
			*to = from
		}
	}
	if l.Answered != nil {
		u.answered = l.Answered
	}
	if l.Undone != nil {
		u.undone = l.Undone
	}
	for _, c := range l.Past {
		u.past = append(u.past, choice{c[0], c[1], c[2]})
	}
	u.checked, u.panes, u.folds = l.Checked, l.Panes, l.Folds
	if l.Snap == nil {
		return
	}
	u.cur, u.all = l.Cur, l.All
	u.setOrder(l.Order)
	u.heads = l.Heads
	u.update(l.Snap)
	u.cur = l.Cur
	u.view, u.stay, u.agent, u.sel, u.down, u.seen, u.scroll = l.View, l.Stay, l.Agent, l.Sel, l.Down, l.Seen, l.Scroll
	u.trail, u.final, u.rev, u.base, u.finalAt = l.Trail, l.Final, l.Rev, l.Base, u.now()
	u.typing, u.target, u.editDate, u.field = l.Typing, l.Target, l.Date, newField(l.Text)
	u.field.at = max(0, min(l.At, len(u.field.text)))
	u.matter, u.rowKey, u.unfolded, u.sawAt = l.Matter, l.Row, l.Unfolded, l.SawAt
	u.lit, u.restOn = l.Lit, l.Rest
	u.stale()
	u.fitMatter()
	u.reloading, u.resumed = true, true // until the sources that take long have answered
}

// takeOver reads what the process before this one left, if there was one.
func takeOver() *luggage {
	s := os.Getenv(luggageEnv)
	if s == "" {
		return nil
	}
	os.Unsetenv(luggageEnv) // it is not for the commands this process starts
	fd, err := strconv.Atoi(s)
	if err != nil || fd < 3 {
		return nil
	}
	f := os.NewFile(uintptr(fd), "luggage")
	defer f.Close()
	l := &luggage{}
	if json.NewDecoder(io.NewSectionReader(f, 0, 64<<20)).Decode(l) != nil {
		return nil // from another version: a plain start
	}
	return l
}

// start puts the program on disk in the place of this process. It returns only
// when that failed. What it hands over is a file without a name, so nothing
// stays behind.
func (p Program) start(l *luggage) error {
	f, err := os.CreateTemp("", "quarterdeck-*")
	if err != nil {
		return err
	}
	defer f.Close()
	os.Remove(f.Name())
	if err := json.NewEncoder(f).Encode(l); err != nil {
		return err
	}
	fd, err := syscall.Dup(int(f.Fd())) // a copy stays open in the next program
	if err != nil {
		return err
	}
	defer syscall.Close(fd)
	return syscall.Exec(p.Path, append([]string{p.Name}, p.Args...), append(os.Environ(), luggageEnv+"="+strconv.Itoa(fd)))
}

// ---- the key r

// reload reads every source again. When the program or the settings on disk
// are not the ones that run, the program starts again in the same place.
func (u *ui) reload() {
	if u.reloading || u.snap == nil {
		return
	}
	u.reloading = true
	p, build, settings := u.opt.Program, u.build, u.settings
	go func() {
		problem := ""
		if now := p.build(); now != "" && (now != build || p.settings() != settings) {
			key, err := p.check(u.ctx)
			switch {
			case err != nil && now != build:
				problem = u.words.T("newFails", "m", err.Error())
			case err != nil:
				problem = u.words.T("setFails", "m", err.Error())
			case !u.link.mine() && !u.link.joins(u.link.File.Owner(), key):
				problem = u.words.T("ownerOld")
			default:
				u.later(func() { u.restart = true })
				return
			}
		}
		status, err := u.link.post(u.ctx, "reload", nil, nil)
		u.later(func() {
			u.reloading = false
			switch {
			case problem != "":
				u.warn(problem, 3*toastFor)
			case err != nil:
				u.problem("net")
			case status == 404:
				u.warn(u.words.T("ownerOld"), 3*toastFor)
			case status != 204:
				u.problem("net")
			case !u.link.mine() && u.snap.Config != u.opt.Config.Key():
				u.warn(u.words.T("ownerOld"), 3*toastFor)
			}
			if problem == "" && err == nil && status == 204 {
				u.checked = u.now().Unix()
			}
		})
	}()
}

// restartNow reports whether nothing would be lost by a restart: no reply waits
// for its undo time, no message waits for the helper.
func (u *ui) restartNow() bool {
	if !u.restart || u.busy || u.telling {
		return false
	}
	if !u.link.mine() {
		return true // the other process goes on with them
	}
	if u.snap != nil && slices.ContainsFunc(u.snap.Accounts, func(a model.Account) bool { return waits(&a) }) {
		return false // the login in the browser would end with this process
	}
	return u.link.unsent() == 0 && !waiting(u.snap)
}

// lookForNewer notes a newer program on disk.
func (u *ui) lookForNewer() {
	now := u.opt.Program.build()
	u.newer = now != "" && u.build != "" && now != u.build
}

// checkedText is the right part of the first line, before the clock.
func (u *ui) checkedText(now int64) (string, color, func()) {
	t := u.words.T
	if u.reloading {
		return t("reloading"), u.p.Run, nil
	}
	if u.newer {
		return t("newer") + " · /r", u.p.Mut, u.reload
	}
	at := u.checked
	if p := u.snap.Plan; p != nil && p.File {
		at = max(at, p.Checked)
	}
	if at == 0 {
		return "", 0, nil
	}
	return cell.Clean(t("checked", "t", u.words.When(at, now, false))), u.p.Faint, nil
}
