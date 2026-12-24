// Command quarterdeck shows a fleet of coding agents: in the terminal, and on
// one local page.
package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf16"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/config"
	"github.com/Huy-Hieuu/quarterdeck/internal/demo"
	"github.com/Huy-Hieuu/quarterdeck/internal/live"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/say"
	"github.com/Huy-Hieuu/quarterdeck/internal/screen"
	"github.com/Huy-Hieuu/quarterdeck/internal/server"
	"github.com/Huy-Hieuu/quarterdeck/internal/state"
	"github.com/Huy-Hieuu/quarterdeck/internal/tty"
	"github.com/Huy-Hieuu/quarterdeck/internal/watch"
)

//go:embed web
var web embed.FS

const usage = `quarterdeck - the state of your AI agents, and what waits for you

  quarterdeck            print the overview and end
  quarterdeck show <n>   print decision n of the overview in full
  quarterdeck watch      the live view; answer with 1 to 9
  quarterdeck serve      the web page on http://127.0.0.1:4180/, the narrow strip on /strip
  quarterdeck snapshot   read every source now and print JSON
  quarterdeck help       this text

  --demo           an invented fleet, no config needed
  --config file    default: $QUARTERDECK_CONFIG, then ~/.config/quarterdeck/config.json
  --lang en|vi     instead of the one in the config
  --all            overview: every row, nothing is left out
  --json           overview, show: JSON instead of text
  --port n         serve: another port
  --state-dir dir  another folder for your answers

Keys in watch: j k move, 1-9 answer, z undo, / ask or reply, m show all,
PgUp PgDn scroll, q quit. On the web page q opens quota; here quota is always
on screen, so q quits.
`

func main() {
	log.SetFlags(log.Ltime)
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "quarterdeck:", err)
		os.Exit(1)
	}
}

// app is one call of the program.
type app struct {
	cfg  *config.Config
	demo bool
	all  bool
	json bool
	port int
	file state.File
}

func run(args []string) error {
	a := app{}
	fl := flag.NewFlagSet("quarterdeck", flag.ContinueOnError)
	fl.SetOutput(io.Discard) // the error comes back and is printed once
	fl.BoolVar(&a.demo, "demo", false, "")
	fl.BoolVar(&a.all, "all", false, "")
	fl.BoolVar(&a.json, "json", false, "")
	fl.IntVar(&a.port, "port", 0, "")
	path, lang, dir := fl.String("config", "", ""), fl.String("lang", "", ""), fl.String("state-dir", "", "")
	var words []string
	for { // flags may stand before and after the command
		if err := fl.Parse(args); errors.Is(err, flag.ErrHelp) {
			fmt.Print(usage)
			return nil
		} else if err != nil {
			return fmt.Errorf("%w (see quarterdeck help)", err)
		}
		if args = fl.Args(); len(args) == 0 {
			break
		}
		words, args = append(words, args[0]), args[1:]
	}
	cmd, n := "", 0
	if len(words) > 0 {
		cmd, words = words[0], words[1:]
	}
	switch cmd {
	case "", "watch", "serve", "snapshot":
	case "help":
		fmt.Print(usage)
		return nil
	case "show":
		if len(words) == 0 {
			return errors.New("show needs the number of a decision, such as: quarterdeck show 1")
		}
		var err error
		if n, err = strconv.Atoi(words[0]); err != nil {
			return fmt.Errorf("%q is not a number", words[0])
		}
		words = words[1:]
	default:
		return fmt.Errorf("unknown command %q (see quarterdeck help)", cmd)
	}
	if len(words) > 0 {
		return fmt.Errorf("unexpected argument %q (see quarterdeck help)", words[0])
	}

	a.cfg = config.Default()
	if !a.demo { // the demo shows the same thing on every machine
		var err error
		if a.cfg, err = config.Load(*path); err != nil {
			return err
		}
		if a.file.Dir = *dir; a.file.Dir == "" {
			a.file.Dir = config.StateDir()
		}
	}
	if a.port > 0 {
		a.cfg.Port = a.port
	}
	if *lang != "" {
		a.cfg.Lang = *lang
	}
	if err := a.cfg.Check(); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	switch cmd {
	case "serve":
		return a.serve(ctx, stop)
	case "watch":
		return a.watch(ctx, stop)
	case "snapshot":
		s, err := a.read(ctx)
		if err != nil {
			return err
		}
		return printJSON(s)
	}
	return a.print(ctx, n)
}

// fleet connects the sources and the optional commands.
func (a *app) fleet() server.Fleet {
	if a.demo {
		d := demo.New(a.cfg)
		return server.Fleet{Feed: d, Ask: d}
	}
	f := server.Fleet{Feed: live.New(a.cfg), File: a.file}
	if a.cfg.Ask.On() {
		f.Ask = live.Asker{Cmd: a.cfg.Ask}
	}
	if a.cfg.Deliver.On() {
		f.Send = live.Deliverer{Cmd: a.cfg.Deliver.Command}
	}
	return f
}

func pages() fs.FS {
	f, err := fs.Sub(web, "web")
	if err != nil {
		panic(err) // the folder is part of the program
	}
	return f
}

// print shows the overview, or decision n.
func (a *app) print(ctx context.Context, n int) error {
	s := a.recent()
	if s == nil {
		var err error
		if s, err = a.read(ctx); err != nil {
			return err
		}
	}
	s.Lang = a.cfg.Lang // the file may be from a server in another language
	say.Fill(s)
	v := screen.New(s, width(), time.Now().Unix())
	var rows []cell.Line
	if n == 0 {
		if a.json {
			return printJSON(s)
		}
		rows = v.Overview(a.all)
	} else {
		list := v.Waiting()
		if n < 1 || n > len(list) {
			return errors.New(v.W.T("noSuch", "n", strconv.Itoa(n), "m", strconv.Itoa(len(list))))
		}
		if a.json {
			return printJSON(list[n-1])
		}
		rows = v.Card(list[n-1])
	}
	var b strings.Builder
	colour := tty.Is(os.Stdout) && colourful()
	for _, r := range rows {
		r.Write(&b, colour)
		b.WriteByte('\n')
	}
	_, err := os.Stdout.WriteString(b.String())
	return err
}

// fresh is how old a snapshot may be. A running server writes one each minute.
const fresh = 2 * time.Minute

// recent returns the last snapshot of the same config, when it is good enough.
func (a *app) recent() *model.Snapshot {
	b := a.file.Snapshot()
	if b == nil {
		return nil
	}
	s := &model.Snapshot{}
	if json.Unmarshal(b, s) != nil || s.Config != a.cfg.Key() {
		return nil
	}
	if age := time.Since(time.Unix(s.Now, 0)); age > fresh || age < -time.Minute {
		return nil
	}
	return s
}

// read asks every source and says on the terminal what it waits for.
func (a *app) read(ctx context.Context) (*model.Snapshot, error) {
	f := a.fleet()
	if feed, ok := f.Feed.(*live.Feed); ok {
		var progress func([]string)
		if tty.Is(os.Stderr) {
			progress = func(open []string) {
				line := ""
				if len(open) > 0 {
					cols, _ := tty.Size(os.Stderr)
					line = cell.Cut(say.In(a.cfg.Lang).T("reading", "n", strings.Join(open, ", ")), max(cols-1, 20))
				}
				fmt.Fprint(os.Stderr, "\r\x1b[K", line)
			}
		}
		feed.Refresh(ctx, progress)
	}
	if ctx.Err() != nil {
		return nil, errors.New("interrupted")
	}
	hub, err := server.NewHub(a.cfg, f.Feed, f.Ask, f.Send, f.File, "")
	if err != nil {
		return nil, err
	}
	s := hub.Once()
	if a.demo {
		return s, nil
	}
	// The next call can use it, unless a server keeps a better one there.
	lock, err := a.file.TryOwn()
	if err != nil {
		return nil, err
	}
	if lock != nil {
		defer lock.Release()
		if b, err := json.Marshal(s); err == nil {
			if err := a.file.WriteSnapshot(b); err != nil {
				return nil, err
			}
		}
	}
	return s, nil
}

func (a *app) serve(ctx context.Context, stop func()) error {
	var lock *state.Lock
	if !a.demo {
		var err error
		lock, err = a.file.Own(ctx, func() { log.Print("waiting for the open watch view to hand over") })
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			return err
		}
		defer lock.Release()
	}
	l, err := server.Listen(ctx, a.cfg, a.cfg.Port, a.fleet(), pages())
	if err != nil {
		return err
	}
	if lock != nil {
		if err := lock.Announce(state.Owner{Kind: state.Serve, URL: l.URL, Token: l.Token, Config: a.cfg.Key()}); err != nil {
			return err
		}
	}
	fmt.Printf("quarterdeck is on %s/ and %s/strip\n", l.URL, l.URL)
	select {
	case err := <-l.Failed:
		return err
	case <-ctx.Done():
		stop() // a second Ctrl-C ends it at once
		l.Stop(true)
		return nil
	}
}

func (a *app) watch(ctx context.Context, stop func()) error {
	if !tty.Is(os.Stdin) || !tty.Is(os.Stdout) {
		return errors.New("watch needs a terminal; quarterdeck alone also prints to a pipe")
	}
	stop() // the view handles the signals itself
	return watch.Run(context.WithoutCancel(ctx), watch.Options{Config: a.cfg, Fleet: a.fleet, File: a.file, Web: pages()}, colourful())
}

func colourful() bool { return os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb" }

func width() int {
	cols, _ := tty.Size(os.Stdout)
	if cols <= 0 {
		cols, _ = strconv.Atoi(os.Getenv("COLUMNS"))
	}
	if cols <= 0 {
		cols = 80
	}
	return min(max(cols, 24), screen.Widest)
}

// printJSON writes v with every invisible character as an escape: a terminal
// may read some of them as commands.
func printJSON(v any) error {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return err
	}
	var out strings.Builder
	for _, r := range b.String() {
		switch {
		case r == '\n' || unicode.IsGraphic(r):
			out.WriteRune(r)
		case r > 0xffff:
			hi, lo := utf16.EncodeRune(r)
			fmt.Fprintf(&out, `\u%04x\u%04x`, hi, lo)
		default:
			fmt.Fprintf(&out, `\u%04x`, r)
		}
	}
	_, err := os.Stdout.WriteString(out.String())
	return err
}
