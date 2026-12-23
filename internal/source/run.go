// Package source reads the tools quarterdeck shows. Every adapter is optional,
// read-only, has its own time limit, and keeps its last good answer.
package source

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// Errors a caller may want to tell apart.
var (
	ErrMissing = errors.New("not installed")
	ErrTimeout = errors.New("no answer in time")
	ErrTooBig  = errors.New("answer is too long")
)

const maxOutput = 8 << 20

// Run starts argv without a shell and returns its standard output. The whole
// process group is killed when the time is up.
func Run(ctx context.Context, argv []string, stdin string, timeout time.Duration, limit int) ([]byte, error) {
	if len(argv) == 0 || argv[0] == "" {
		return nil, ErrMissing
	}
	path, err := exec.LookPath(argv[0])
	if err != nil {
		return nil, ErrMissing
	}
	if limit <= 0 {
		limit = maxOutput
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, argv[1:]...)
	cmd.Dir = os.TempDir() // no project files or settings leak into the command
	cmd.Stdin = strings.NewReader(stdin)
	out := &capped{limit: limit}
	var errOut capped
	errOut.limit = 4 << 10
	cmd.Stdout, cmd.Stderr = out, &errOut
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	err = cmd.Run()
	switch {
	case ctx.Err() == context.DeadlineExceeded:
		return nil, ErrTimeout
	case out.over:
		return nil, ErrTooBig
	case err != nil:
		// Most tools explain themselves on the error output, a few on the normal one.
		line, _, _ := strings.Cut(strings.TrimSpace(errOut.buf.String()+"\n"+out.buf.String()), "\n")
		if line == "" {
			return nil, err
		}
		return nil, fmt.Errorf("%w: %.120s", err, line)
	}
	return out.buf.Bytes(), nil
}

// capped keeps the first limit bytes and remembers that there was more.
type capped struct {
	buf   bytes.Buffer // not embedded: its ReadFrom would go around the limit
	limit int
	over  bool
}

func (c *capped) Write(p []byte) (int, error) {
	if room := c.limit - c.buf.Len(); len(p) > room {
		c.over = true
		c.buf.Write(p[:max(room, 0)])
		return len(p), nil
	}
	return c.buf.Write(p)
}
