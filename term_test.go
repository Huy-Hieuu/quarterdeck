//go:build darwin || linux

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
)

func control(f *os.File, req uintptr, p unsafe.Pointer) error {
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), req, uintptr(p)); e != 0 {
		return e
	}
	return nil
}

// vt is a small terminal: it understands what quarterdeck sends and notes
// everything else as a mistake.
type vt struct {
	cols, rows int
	main, alt  [][]string
	full       bool // the other screen is on
	x, y       int
	modes      map[string]bool
	odd        []string
	coloured   bool
	rest       string // an unfinished sequence
	answer     func(string)
	saved      [2]int // the cursor of the shell while a view is open
}

func grid(cols, rows int) [][]string {
	g := make([][]string, rows)
	for i := range g {
		g[i] = make([]string, cols)
	}
	return g
}

func newVT(cols, rows int) *vt {
	return &vt{cols: cols, rows: rows, main: grid(cols, rows), alt: grid(cols, rows), modes: map[string]bool{"25": true, "7": true}}
}

func (v *vt) screen() [][]string {
	if v.full {
		return v.alt
	}
	return v.main
}

func (v *vt) write(s string) {
	s = v.rest + s
	v.rest = ""
	for s != "" {
		if s[0] == 0x1b {
			n := v.escape(s)
			if n == 0 {
				v.rest = s
				return
			}
			s = s[n:]
			continue
		}
		r := []rune(s[:min(len(s), 4)])[0]
		if r == 0xfffd && len(s) < 4 {
			v.rest = s
			return
		}
		c := string(r)
		s = s[len(c):]
		switch {
		case c == "\r":
			v.x = 0
		case c == "\n":
			v.down()
		case r < ' ' || r >= 0x7f && r < 0xa0:
			v.odd = append(v.odd, fmt.Sprintf("%U", r))
		default:
			v.put(c, cell.Width(c))
		}
	}
}

func (v *vt) down() {
	if v.y++; v.y == v.rows {
		g := v.screen()
		copy(g, g[1:])
		g[v.rows-1] = make([]string, v.cols)
		v.y--
	}
}

func (v *vt) put(c string, w int) {
	g := v.screen()
	if w == 0 {
		if v.x > 0 {
			g[v.y][v.x-1] += c
		}
		return
	}
	if v.x+w > v.cols {
		if !v.modes["7"] {
			v.odd = append(v.odd, "a row is too long: "+strings.Join(g[v.y], ""))
			return
		}
		v.x = 0
		v.down()
	}
	g[v.y][v.x] = c
	for i := 1; i < w; i++ {
		g[v.y][v.x+i] = "\x00"
	}
	v.x += w
}

var askedColour = regexp.MustCompile(`^\x1b\](1[01]|4;\d+);\?\x1b\\`)

// escape handles one sequence and returns its length, 0 when it is not complete.
func (v *vt) escape(s string) int {
	if len(s) < 2 {
		return 0
	}
	if m := askedColour.FindStringSubmatch(s); m != nil { // what are your own colours?
		if v.answer != nil {
			v.answer("\x1b]" + m[1] + ";rgb:0101/1616/2727\x1b\\")
		}
		return len(m[0])
	}
	if s[1] == ']' && !strings.Contains(s, "\x1b\\") && len(s) < 12 {
		return 0
	}
	if s[1] != '[' {
		v.odd = append(v.odd, fmt.Sprintf("%q", s[:min(len(s), 12)]))
		return 2
	}
	i := 2
	for i < len(s) && (s[i] < 0x40 || s[i] > 0x7e) {
		i++
	}
	if i == len(s) {
		return 0
	}
	arg, g := s[2:i], v.screen()
	switch {
	case s[i] == 'm':
		v.coloured = true
	case s[i] == 'H':
		a, b, _ := strings.Cut(arg, ";")
		y, _ := strconv.Atoi(a)
		x, _ := strconv.Atoi(b)
		v.y, v.x = min(max(y, 1), v.rows)-1, min(max(x, 1), v.cols)-1
	case s[i] == 'J' && arg == "2":
		for y := range g {
			clear(g[y])
		}
	case s[i] == 'K' && arg == "":
		clear(g[v.y][min(v.x, v.cols):])
	case s[i] == 'n' && arg == "6": // where is the cursor?
		if v.answer != nil {
			v.answer(fmt.Sprintf("\x1b[%d;%dR", v.y+1, v.x+1))
		}
	case s[i] == 'n' && arg == "?996": // light or dark? Not every terminal says it
	case (s[i] == 'h' || s[i] == 'l') && strings.HasPrefix(arg, "?"):
		on := s[i] == 'h'
		v.modes[arg[1:]] = on
		if arg == "?1049" {
			if on && !v.full {
				v.saved = [2]int{v.x, v.y}
			} else if !on && v.full {
				v.x, v.y = v.saved[0], v.saved[1]
			}
			v.full = on
		}
	default:
		v.odd = append(v.odd, fmt.Sprintf("%q", s[:i+1]))
	}
	return i + 1
}

func (v *vt) String() string {
	var b strings.Builder
	for _, row := range v.screen() {
		line := ""
		for _, c := range row {
			switch c {
			case "":
				line += " "
			case "\x00":
			default:
				line += c
			}
		}
		b.WriteString(strings.TrimRight(line, " ") + "\n")
	}
	return strings.TrimRight(b.String(), "\n") + "\n"
}

// session is quarterdeck in a real pseudo terminal, started by a shell as a
// person does it. The shell stays: when it ends, the terminal is gone.
type session struct {
	*testing.T
	master, slave *os.File
	shell         *exec.Cmd
	pid           string // file with the process id of quarterdeck
	before        string // the modes of the terminal

	mu    sync.Mutex
	vt    *vt
	all   strings.Builder // everything that was sent
	ended chan struct{}
}

func (s *session) resize(cols, rows int) {
	size := [4]uint16{uint16(rows), uint16(cols)}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.vt != nil {
		full := s.vt.full
		modes := s.vt.modes
		answer, saved := s.vt.answer, s.vt.saved
		s.vt = newVT(cols, rows)
		s.vt.answer, s.vt.saved = answer, [2]int{min(saved[0], cols-1), min(saved[1], rows-1)}
		s.vt.full, s.vt.modes = full, modes
	}
	if err := control(s.slave, syscall.TIOCSWINSZ, unsafe.Pointer(&size)); err != nil {
		s.Fatal(err)
	}
}

func (s *session) stty() string {
	c := exec.Command("stty", "-g")
	c.Stdin = s.slave
	b, err := c.Output()
	if err != nil {
		s.Fatal("stty: ", err)
	}
	return string(b)
}

func terminal(t *testing.T, cols, rows int, env []string, args ...string) *session {
	t.Helper()
	return terminalOf(t, os.Args[0], cols, rows, env, args...)
}

// terminalOf starts another build of the program.
func terminalOf(t *testing.T, program string, cols, rows int, env []string, args ...string) *session {
	t.Helper()
	master, name, err := openPTY()
	if err != nil {
		t.Skip("no pseudo terminal: ", err)
	}
	slave, err := os.OpenFile(name, os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Skip("no pseudo terminal: ", err)
	}
	s := &session{T: t, master: master, slave: slave, pid: filepath.Join(t.TempDir(), "pid"), ended: make(chan struct{})}
	s.resize(cols, rows)
	s.vt = newVT(cols, rows)
	s.vt.answer = func(text string) { master.WriteString(text) }
	s.before = s.stty()
	s.shell = exec.Command("/bin/sh", append([]string{"-c", `"$0" "$@"; echo "status $?"; exec sleep 60`, program}, args...)...)
	s.shell.Env = append(env, "QUARTERDECK_TEST_PID="+s.pid)
	s.shell.Stdin, s.shell.Stdout, s.shell.Stderr = slave, slave, slave
	s.shell.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if err := s.shell.Start(); err != nil {
		t.Fatal(err)
	}
	go func() {
		b := make([]byte, 32<<10)
		for {
			n, err := master.Read(b)
			s.mu.Lock()
			s.vt.write(string(b[:n]))
			s.all.Write(b[:n])
			s.mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	go func() { s.shell.Wait(); close(s.ended) }()
	t.Cleanup(func() {
		s.signal(syscall.SIGKILL)
		s.shell.Process.Kill()
		<-s.ended
		time.Sleep(50 * time.Millisecond) // the guard
		slave.Close()
		master.Close()
	})
	return s
}

func (s *session) signal(sig syscall.Signal) {
	b, _ := os.ReadFile(s.pid)
	if n, _ := strconv.Atoi(string(b)); n > 0 {
		syscall.Kill(n, sig)
	}
}

func (s *session) text() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.vt.String()
}

func (s *session) until(what string, f func(screen string) bool) {
	s.Helper()
	end := time.Now().Add(15 * time.Second)
	for !f(s.text()) {
		if time.Now().After(end) {
			s.Fatalf("never happened: %s\n%s", what, s.text())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (s *session) see(texts ...string) {
	s.Helper()
	for _, x := range texts {
		s.until("on screen: "+x, func(t string) bool { return strings.Contains(t, x) })
	}
}

func (s *session) press(keys string) {
	s.Helper()
	if _, err := s.master.WriteString(keys); err != nil {
		s.Fatal(err)
	}
}

// click presses and lets go in the middle of a text on the screen.
func (s *session) click(text string) {
	s.Helper()
	s.see(text)
	for y, row := range strings.Split(s.text(), "\n") {
		if before, _, ok := strings.Cut(row, text); ok {
			at := fmt.Sprintf("%d;%d", cell.Width(before)+1+cell.Width(text)/2, y+1)
			s.press("\x1b[<35;" + at + "M\x1b[<0;" + at + "M\x1b[<0;" + at + "m")
			return
		}
	}
}

// back checks that the terminal is as it was.
func (s *session) back(status string) {
	s.Helper()
	s.until("the shell is back", func(string) bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return regexp.MustCompile("status " + status + `\r?\n`).MatchString(s.all.String()) // a crash report may push it off the screen
	})
	s.until("the terminal is restored", func(string) bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		m := s.vt.modes
		for _, on := range []string{"2004", "2026", "1000", "1002", "1003", "1004", "1006", "2031"} {
			if m[on] {
				return false
			}
		}
		return !s.vt.full && m["25"] && m["7"]
	})
	s.until("the modes are restored", func(string) bool { return s.stty() == s.before })
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.vt.odd) > 0 && status == "0" { // a crash writes its report over the screen first
		s.Errorf("sent to the terminal: %q", s.vt.odd)
	}
}
