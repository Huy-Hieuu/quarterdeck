// Package agent talks to the one command that answers the person in every
// section of the view. The command gets what is on the screen and the
// question, and says in JSON lines what it finds and what it would do. It is a
// program of the person, so quarterdeck never does anything by itself: what
// cannot be taken back comes as a proposal, and only a yes runs it.
package agent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/config"
)

// Said is one question of the talk so far, with its answer.
type Said struct {
	Q string `json:"q"`
	A string `json:"a,omitempty"`
}

// Request is what the command gets on its standard input.
type Request struct {
	Section  string          `json:"section"`            // home, team, tasks, quota, dates or work
	Selected any             `json:"selected,omitempty"` // the chosen row, as it is in Screen
	Screen   any             `json:"screen,omitempty"`   // what the section shows
	Talk     []Said          `json:"talk,omitempty"`
	Question string          `json:"question,omitempty"`
	Do       json.RawMessage `json:"do,omitempty"` // an action the person said yes to, as it was proposed
	Lang     string          `json:"lang"`
	Now      string          `json:"now"`
}

// The kinds of a line the command writes.
const (
	Text    = "text"    // a piece of the answer
	Status  = "status"  // what it looks at now
	Action  = "action"  // a proposal: Say is what the person agrees to, Do comes back after a yes
	Refresh = "refresh" // it changed something: read Section again and mark the row Mark
	Moves   = "move"    // a proposal too: sessions go to another account. quarterdeck shows which ones, and moves them after a yes
	Clears  = "clear"   // the same for tasks that are done: quarterdeck names them, and their mates clear them after a yes
	Done    = "done"
	Failed  = "error" // Text says why, in the words of the person
)

// Event is one line of the command.
type Event struct {
	Type    string          `json:"type"`
	Text    string          `json:"text,omitempty"`
	Say     string          `json:"say,omitempty"`
	Do      json.RawMessage `json:"do,omitempty"`
	Section string          `json:"section,omitempty"`
	Mark    string          `json:"mark,omitempty"`
	Move    *Move           `json:"move,omitempty"`
	Tasks   []string        `json:"tasks,omitempty"` // what to clear, by the keys of the rows
}

// Move names what goes where, with the keys of rows on the page of the accounts.
type Move struct {
	Account  string   `json:"account,omitempty"`  // "": the sessions follow the default again
	Sessions []string `json:"sessions,omitempty"` // those of the same folder go with them, they share the choice
	Default  bool     `json:"default,omitempty"`  // instead of sessions: the account becomes the default
}

// Agent answers a request piece by piece. each is called in order, and never
// after Run has returned.
type Agent interface {
	Run(ctx context.Context, r Request, each func(Event)) error
}

// Errors a caller may want to tell apart.
var (
	ErrMissing = errors.New("not installed")
	ErrTimeout = errors.New("no answer in time")
)

const (
	usual   = 120 * time.Second
	maxLine = 256 << 10
	maxAll  = 4 << 20
)

// Command is the agent of the config: a program that is started for every
// question, without a shell.
type Command struct{ Cmd config.Command }

// Run starts the command and hands on its lines until it ends. The whole
// process group is killed when ctx ends or the time is up.
func (c Command) Run(ctx context.Context, r Request, each func(Event)) error {
	argv := c.Cmd.Command
	if len(argv) == 0 || argv[0] == "" {
		return ErrMissing
	}
	path, err := exec.LookPath(argv[0])
	if err != nil {
		return ErrMissing
	}
	in, err := json.Marshal(r)
	if err != nil {
		return err
	}
	limit := usual
	if c.Cmd.Timeout > 0 {
		limit = time.Duration(c.Cmd.Timeout) * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, argv[1:]...)
	cmd.Dir = os.TempDir() // no project files or settings leak into the command
	cmd.Stdin = bytes.NewReader(append(in, '\n'))
	var errOut bytes.Buffer
	cmd.Stderr = &tail{buf: &errOut, limit: 4 << 10}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	done := Read(out, each)
	io.Copy(io.Discard, out)
	err = cmd.Wait()
	switch {
	case ctx.Err() == context.DeadlineExceeded:
		return ErrTimeout
	case ctx.Err() != nil:
		return ctx.Err()
	case done:
		return nil // it said that it was done; how it ended after that says nothing
	case err != nil:
		line := strings.TrimSpace(errOut.String()) // the last line names the reason
		line = line[strings.LastIndexByte(line, '\n')+1:]
		if line == "" {
			return err
		}
		return fmt.Errorf("%w: %.160s", err, line)
	}
	return nil
}

// Read cuts what a command writes into events, and reports whether it said
// that it was done. A line that is no event is a piece of text: a command that
// only prints its answer works too.
func Read(out io.Reader, each func(Event)) (done bool) {
	rd := bufio.NewReaderSize(out, 64<<10)
	all := 0
	for all < maxAll {
		line, err := rd.ReadSlice('\n')
		if err == bufio.ErrBufferFull { // a long line: it is read to its end, and kept when it is not too long
			var whole []byte
			for ; err == bufio.ErrBufferFull && all < maxAll; line, err = rd.ReadSlice('\n') {
				all += len(line)
				if len(whole) <= maxLine {
					whole = append(whole, line...)
				}
			}
			line = append(whole, line...)
		}
		all += len(line)
		if s := bytes.TrimSpace(line); len(s) > 0 && len(line) <= maxLine {
			var e Event
			if s[0] == '{' && json.Unmarshal(s, &e) == nil && e.Type != "" {
				if e.Type == Done {
					return true
				}
				each(e)
			} else {
				each(Event{Type: Text, Text: strings.TrimRight(string(line), "\r\n") + "\n"})
			}
		}
		if err != nil {
			return false
		}
	}
	return false
}

// Serve is the other side: it reads one request and writes what a says about
// it, one event on a line, and "done" at the end.
func Serve(ctx context.Context, in io.Reader, out io.Writer, a Agent) error {
	var r Request
	if err := json.NewDecoder(io.LimitReader(in, maxAll)).Decode(&r); err != nil {
		return fmt.Errorf("the request is no JSON: %w", err)
	}
	enc := json.NewEncoder(out)
	err := a.Run(ctx, r, func(e Event) { enc.Encode(e) })
	enc.Encode(Event{Type: Done})
	return err
}

// tail keeps the first bytes of what a command says about itself.
type tail struct {
	buf   *bytes.Buffer
	limit int
}

func (t *tail) Write(p []byte) (int, error) {
	if room := t.limit - t.buf.Len(); room > 0 {
		t.buf.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}
