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
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf16"

	"github.com/Huy-Hieuu/quarterdeck/internal/agent"
	"github.com/Huy-Hieuu/quarterdeck/internal/card"
	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/config"
	"github.com/Huy-Hieuu/quarterdeck/internal/demo"
	"github.com/Huy-Hieuu/quarterdeck/internal/first"
	"github.com/Huy-Hieuu/quarterdeck/internal/live"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/plain"
	"github.com/Huy-Hieuu/quarterdeck/internal/plan"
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

  quarterdeck            print the first page: what to decide, what to do and what is broken
  quarterdeck show <n>   print the card of question n
  quarterdeck watch      open the live view
  quarterdeck serve      open the web page on http://127.0.0.1:4180/, the narrow strip on /strip
  quarterdeck date <words>        add a date: quarterdeck date "call Ana friday 9pm"
  quarterdeck card check <file>   print what you must correct in a decision card
  quarterdeck rules      print the writing rules for every text that you read here
  quarterdeck snapshot   read every source now and print JSON
  quarterdeck fake-agent an example of the "agent" command, with invented answers
  quarterdeck help       print this text

  --demo           show an invented fleet, without a config
  --config file    default: $QUARTERDECK_CONFIG, then ~/.config/quarterdeck/config.json
  --lang en|vi     use this language, not the one in the config
  --all            first page: print every row, then the agents and the quota
  --json           first page, show, rules: print JSON, not text
  --theme name     watch: dem, tokyo, am, giay, ro or ansi
  --motion how     watch: less or full; over ssh it is less
  --port n         serve: use another port
  --state-dir dir  use another folder for your answers

Keys in watch:
  1-9          answer the question        Tab         preview a choice
  Enter        send the chosen answer     Backspace   undo
  arrows       go to another question, row or page
  y, n         accept or refuse what the assistant proposes
  ?            show all keys              Esc         close the open part
  Ctrl-C       quit

Type words to write to the agent that asks. On a page without a question, the
words go to your assistant.

Type / and a key for a command:
  /s questions   /a team         /t tasks        /q quota       /d dates
  /l work list   /n 7 days       /i notes        /v record or large picture
  /c decide in your own words    /x skip         /0 later       /z undo
  /j rows whose day has passed (the space bar closes the chosen one)
  /w ask for a new card          /h send the message again
  /+ add a date  /e edit a date  /o open the link
  /k on the team page: clear the tasks that are done
  /g colors      /r reload       /< narrower     /> wider

On the dates page, choose a day with the arrows and a line with Tab. Use PgUp
and PgDn for the month, Home for today, and /x to mark a line as done.
You can also do all of this with the mouse.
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
	cfg           *config.Config
	demo          bool
	all           bool
	json          bool
	port          int
	theme, motion string
	file          state.File
	program       watch.Program
	made          *demo.Fleet
}

// demoEnv set to "cards" shows the demo as a config without matters looks.
const demoEnv = "QUARTERDECK_DEMO"

func run(args []string) error {
	a := app{}
	fl := flag.NewFlagSet("quarterdeck", flag.ContinueOnError)
	fl.SetOutput(io.Discard) // the error comes back and is printed once
	fl.BoolVar(&a.demo, "demo", false, "")
	fl.BoolVar(&a.all, "all", false, "")
	fl.BoolVar(&a.json, "json", false, "")
	fl.IntVar(&a.port, "port", 0, "")
	check := fl.Bool(watch.CheckFlag, false, "") // a running watch asks before it starts this program in its place
	fl.StringVar(&a.theme, "theme", "", "")
	fl.StringVar(&a.motion, "motion", "", "")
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
	cmd, line, n := "", "", 0
	if len(words) > 0 {
		cmd, words = words[0], words[1:]
	}
	switch cmd {
	case "", "watch", "serve", "snapshot":
	case "fake-agent": // the example of the agent command: it answers from the request alone
		return agent.Serve(context.Background(), os.Stdin, os.Stdout, agent.Fake{Pause: 40 * time.Millisecond})
	case "help":
		fmt.Print(usage)
		return nil
	case "show":
		if len(words) == 0 {
			return errors.New("give the number of a question, such as: quarterdeck show 1")
		}
		var err error
		if n, err = strconv.Atoi(words[0]); err != nil {
			return fmt.Errorf("%q is not a number", words[0])
		}
		words = words[1:]
	case "rules": // a script that writes texts takes the rules and the limits from here
		if a.json {
			return printJSON(map[string]any{"text": plain.Rules(), "sentence": plain.Sentence, "step": plain.Step, "sentences": plain.Sentences})
		}
		fmt.Print(plain.Rules())
		return nil
	case "card":
		if len(words) < 2 || words[0] != "check" {
			return errors.New("give a file to check, such as: quarterdeck card check offer.json")
		}
		return checkCards(words[1:])
	case "date":
		if len(words) == 0 {
			return errors.New(`give the words of the date, such as: quarterdeck date "call Ana friday 9pm"`)
		}
		if a.demo {
			return errors.New("the demo cannot keep a date: use this command without --demo")
		}
		line, words = strings.Join(words, " "), nil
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
	if a.demo && os.Getenv(demoEnv) == "cards" {
		a.cfg.Matters.Off = true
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
	if *check {
		fmt.Println("ready", a.cfg.Key())
		return nil
	}
	a.program = watch.Launched("")
	if !a.demo {
		a.program.Config = config.Path(*path)
		if full, err := filepath.Abs(a.program.Config); err == nil {
			a.program.Config = full
		}
		if a.cfg.Odd != "" && cmd != "watch" { // watch says it on the screen
			fmt.Fprintf(os.Stderr, "quarterdeck: %s: the key %q is not known, so quarterdeck does not use it\n", a.program.Config, a.cfg.Odd)
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	switch cmd {
	case "serve":
		return a.serve(ctx, stop)
	case "watch":
		return a.watch(ctx, stop)
	case "date":
		return a.date(ctx, line)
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
		d := a.invented()
		return server.Fleet{Feed: d, Forward: d}
	}
	f := server.Fleet{Feed: live.New(a.cfg), File: a.file}
	if a.cfg.Ask.On() {
		f.Ask = live.Asker{Cmd: a.cfg.Ask}
	}
	if a.cfg.Deliver.On() {
		f.Send = live.Deliverer{Cmd: a.cfg.Deliver.Command}
	}
	if a.cfg.Forward.On() {
		f.Forward = live.Forwarder{Cmd: a.cfg.Forward}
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
	s.First = first.Page(s, a.cfg.Matters.File, say.In(s.Lang))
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
	hub, err := server.NewHub(a.cfg, f, "")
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
		lock, err = a.file.Own(ctx, func() { log.Print("waiting for the open watch view to give up the state folder") })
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
		if err := lock.Announce(state.Owner{Kind: state.Serve, URL: l.URL, Token: l.Token, Config: a.cfg.Key(), File: a.program.Config}); err != nil {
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

// invented is the one demo fleet of this run: what its agent changes stays.
func (a *app) invented() *demo.Fleet {
	if a.made == nil {
		a.made = demo.New(a.cfg)
	}
	return a.made
}

// asked is the agent that answers in every section, or nil.
func (a *app) asked() agent.Agent {
	switch {
	case a.demo:
		return agent.Fake{Pause: 40 * time.Millisecond, Apply: a.invented().Apply}
	case a.cfg.Agent.On():
		return agent.Command{Cmd: a.cfg.Agent}
	}
	return nil
}

func (a *app) watch(ctx context.Context, stop func()) error {
	if !tty.Is(os.Stdin) || !tty.Is(os.Stdout) {
		return errors.New("watch needs a terminal: to print to a pipe, use quarterdeck without watch")
	}
	stop() // the view handles the signals itself
	return watch.Run(context.WithoutCancel(ctx), watch.Options{Config: a.cfg, Fleet: a.fleet, File: a.file, Web: pages(), Agent: a.asked(),
		Colour: colourful(), Theme: a.theme, Less: still(a.motion), Program: a.program})
}

// checkCards says one line about each file.
func checkCards(files []string) error {
	bad := 0
	for _, name := range files {
		b, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		says := ""
		if rows, ok := plan.Check(b); ok { // the work file: its rows have options too
			says = strings.Join(rows, "; ")
		} else {
			says = card.Check(b)
		}
		if says == "" {
			says = "ok"
		} else {
			bad++
		}
		fmt.Printf("%s: %s\n", cell.Clean(name), cell.Clean(says))
	}
	if bad > 0 {
		return fmt.Errorf("%d of %d cards need a change", bad, len(files))
	}
	return nil
}

// date notes one date of the person. Only the owner of the state folder writes
// there: a server that runs, or this process for a moment.
func (a *app) date(ctx context.Context, line string) error {
	for try := 0; ; try++ {
		lock, err := a.file.TryOwn()
		if err != nil {
			return err
		}
		if lock != nil {
			defer lock.Release()
			hub, err := server.NewHub(a.cfg, server.Fleet{Feed: live.New(a.cfg), File: a.file}, "")
			if err != nil {
				return err
			}
			says, err := hub.AddDate(line)
			if err != nil {
				return err
			}
			fmt.Println(says)
			return nil
		}
		if o := a.file.Owner(); o != nil {
			var out struct{ Title, Says string }
			code, err := server.Client{URL: o.URL, Token: o.Token}.Post(ctx, "dates", map[string]any{"raw": line}, &out)
			switch {
			case err != nil:
				return err
			case code == http.StatusNotFound:
				return errors.New("the running quarterdeck is an older version: start it again")
			case code != http.StatusOK:
				return fmt.Errorf("the date was not saved (%d)", code)
			}
			fmt.Println(server.DateLine(out.Says, out.Title))
			return nil
		}
		if try == 20 { // it holds the folder but does not answer yet
			return errors.New("another quarterdeck is starting or ending: try again")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// still tells whether the view keeps its motion to a minimum: on request, and
// over ssh, where every frame travels.
func still(motion string) bool {
	switch motion {
	case "less":
		return true
	case "full":
		return false
	}
	return os.Getenv("REDUCE_MOTION") == "1" || os.Getenv("SSH_CONNECTION") != ""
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
