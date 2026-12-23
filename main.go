// Command quarterdeck shows a fleet of coding agents on one local page.
package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/config"
	"github.com/Huy-Hieuu/quarterdeck/internal/demo"
	"github.com/Huy-Hieuu/quarterdeck/internal/live"
	"github.com/Huy-Hieuu/quarterdeck/internal/server"
	"github.com/Huy-Hieuu/quarterdeck/internal/state"
)

//go:embed web
var web embed.FS

const usage = `quarterdeck - the dashboard for one person who runs many AI agents

  quarterdeck serve [--demo] [--config file] [--port n] [--lang en|vi] [--state-dir dir]
        show the page on http://127.0.0.1:<port>/ and the narrow strip on /strip
  quarterdeck snapshot [--demo] [--config file]
        read every source once and print the snapshot as JSON
`

func main() {
	log.SetFlags(log.Ltime)
	if err := run(os.Args[1:]); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, "quarterdeck:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	cmd := ""
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}
	if cmd != "serve" && cmd != "snapshot" {
		fmt.Fprint(os.Stderr, usage)
		if cmd == "" || cmd == "help" || cmd == "-h" || cmd == "--help" {
			return flag.ErrHelp
		}
		return fmt.Errorf("unknown command %q", cmd)
	}
	fl := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fl.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	isDemo := fl.Bool("demo", false, "")
	path := fl.String("config", "", "")
	port := fl.Int("port", 0, "")
	lang := fl.String("lang", "", "")
	dir := fl.String("state-dir", "", "")
	if err := fl.Parse(args); err != nil {
		return err
	}
	if fl.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", fl.Arg(0))
	}

	cfg := config.Default()
	if !*isDemo { // the demo shows the same thing on every machine
		var err error
		if cfg, err = config.Load(*path); err != nil {
			return err
		}
	}
	if *port > 0 {
		cfg.Port = *port
	}
	if *lang != "" {
		cfg.Lang = *lang
	}
	if err := cfg.Check(); err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var (
		feed server.Feed
		ask  server.Asker
		send server.Deliverer
		file state.File
	)
	if *isDemo {
		d := demo.New(cfg)
		feed, ask = d, d
	} else {
		f := live.New(cfg)
		if cmd == "snapshot" {
			f.Refresh(ctx)
		}
		feed = f
		if cfg.Ask.On() {
			ask = live.Asker{Cmd: cfg.Ask}
		}
		if cfg.Deliver.On() {
			send = live.Deliverer{Cmd: cfg.Deliver.Command}
		}
		if file.Dir = *dir; file.Dir == "" {
			file.Dir = config.StateDir()
		}
	}
	if cmd == "snapshot" {
		out := json.NewEncoder(os.Stdout)
		out.SetIndent("", "  ")
		return out.Encode(feed.Snapshot(time.Now()))
	}

	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(cfg.Port))
	hub, err := server.NewHub(cfg, feed, ask, send, file, server.NewToken())
	if err != nil {
		return err
	}
	files, err := fs.Sub(web, "web")
	if err != nil {
		return err
	}
	handler, err := hub.Handler(files)
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	defer ln.Close()
	hub.Start(ctx)
	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		end, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		srv.Shutdown(end)
	}()
	fmt.Printf("quarterdeck is on http://%s/ and http://%s/strip\n", addr, addr)
	if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
