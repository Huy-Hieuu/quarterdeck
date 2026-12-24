// Package tty drives the terminal: raw mode, keys, and a screen that is always
// given back as it was.
package tty

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime/debug"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

func ioctl(f *os.File, req uintptr, p unsafe.Pointer) error {
	for {
		_, _, e := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), req, uintptr(p))
		if e == 0 {
			return nil
		}
		if e != syscall.EINTR {
			return e
		}
	}
}

func attributes(f *os.File) (*syscall.Termios, error) {
	t := &syscall.Termios{}
	return t, ioctl(f, getAttr, unsafe.Pointer(t))
}

// Is reports whether f is a terminal.
func Is(f *os.File) bool {
	_, err := attributes(f)
	return err == nil
}

// Size is the room of the terminal, 0 when it does not say.
func Size(f *os.File) (cols, rows int) {
	var w struct{ rows, cols, x, y uint16 }
	if ioctl(f, syscall.TIOCGWINSZ, unsafe.Pointer(&w)) != nil {
		return 0, 0
	}
	return int(w.cols), int(w.rows)
}

const (
	// Another screen, no line wrap at the edge, pasted text is marked, no cursor.
	// The pointer: clicks, drags, moves, in cells. Then focus, and light or dark.
	enter = "\x1b[?1049h\x1b[?7l\x1b[?2004h\x1b[?25l\x1b[2J" +
		"\x1b[?1000h\x1b[?1002h\x1b[?1003h\x1b[?1006h\x1b[?1004h\x1b[?2031h\x1b[?996n"
	leave = "\x1b[?2031l\x1b[?1004l\x1b[?1006l\x1b[?1003l\x1b[?1002l\x1b[?1000l\x1b[0m\x1b[?2026l\x1b[?25h\x1b[?2004l\x1b[?7h\x1b[?1049l"
)

// Terminal is a terminal in full-screen use.
type Terminal struct {
	in, out *os.File
	before  *syscall.Termios
	guard   *exec.Cmd
	alive   *os.File // the guard waits for its end
	once    sync.Once
}

// Open takes the terminal over. Close must be called at the end; when the
// process dies without it, a guard gives the terminal back.
func Open(in, out *os.File) (*Terminal, error) {
	before, err := attributes(in)
	if err != nil {
		return nil, fmt.Errorf("not a terminal: %w", err)
	}
	t := &Terminal{in: in, out: out, before: before}
	if err := t.startGuard(); err != nil {
		return nil, err
	}
	if err := t.Resume(); err != nil {
		t.Close()
		return nil, err
	}
	return t, nil
}

// Resume sets the modes, also after the process was stopped and continued.
func (t *Terminal) Resume() error {
	raw := *t.before
	raw.Iflag &^= syscall.IGNBRK | syscall.BRKINT | syscall.PARMRK | syscall.ISTRIP | syscall.INLCR | syscall.IGNCR | syscall.ICRNL | syscall.IXON
	raw.Oflag &^= syscall.OPOST
	raw.Lflag &^= syscall.ECHO | syscall.ECHONL | syscall.ICANON | syscall.ISIG | syscall.IEXTEN
	raw.Cflag &^= syscall.CSIZE | syscall.PARENB
	raw.Cflag |= syscall.CS8
	raw.Cc[syscall.VMIN], raw.Cc[syscall.VTIME] = 1, 0
	if err := ioctl(t.in, setAttr, unsafe.Pointer(&raw)); err != nil {
		return err
	}
	_, err := io.WriteString(t.out, enter)
	return err
}

// The guard is a small shell that outlives a crash or a kill -9: it reads until
// the pipe closes. Without the last word it restores the terminal and prints
// what the crash said. That text may quote a record, so only plain ASCII passes.
const guardScript = `trap '' INT QUIT TERM HUP TSTP TTOU TTIN PIPE
text=
while IFS= read -r line; do
  [ "$line" = "$2" ] && exit 0
  text="$text$line
"
done
stty "$1" <&3
printf '\033[?2031l\033[?1004l\033[?1006l\033[?1003l\033[?1002l\033[?1000l\033[0m\033[?2026l\033[?25h\033[?2004l\033[?7h\033[?1049l' >&4
printf '%s' "$text" | LC_ALL=C tr -cd '\11\12\40-\176' >&4
`

const lastWord = "quarterdeck: the terminal is restored"

func (t *Terminal) startGuard() error {
	stty := exec.Command("stty", "-g")
	stty.Stdin = t.in
	mode, err := stty.Output()
	if err != nil {
		return fmt.Errorf("stty: %w", err)
	}
	r, w, err := os.Pipe()
	if err != nil {
		return err
	}
	defer r.Close()
	t.guard = exec.Command("/bin/sh", "-c", guardScript, "quarterdeck-guard", strings.TrimSpace(string(mode)), lastWord)
	t.guard.Stdin, t.guard.ExtraFiles = r, []*os.File{t.in, t.out}
	t.guard.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} // a signal for our group is not for it
	if err := t.guard.Start(); err != nil {
		w.Close()
		return err
	}
	t.alive = w
	return debug.SetCrashOutput(w, debug.CrashOptions{})
}

// Close gives the terminal back. It may be called more than once.
func (t *Terminal) Close() {
	t.once.Do(func() {
		io.WriteString(t.out, leave)
		// What the pointer did in the last moment must not reach the shell.
		ioctl(t.in, setAttrFlush, unsafe.Pointer(t.before))
		debug.SetCrashOutput(nil, debug.CrashOptions{})
		io.WriteString(t.alive, lastWord+"\n")
		t.alive.Close()
		t.guard.Wait()
	})
}
