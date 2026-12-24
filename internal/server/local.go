package server

import (
	"context"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/config"
	"github.com/Huy-Hieuu/quarterdeck/internal/state"
)

// Fleet is what a hub works with.
type Fleet struct {
	Feed    Feed
	Ask     Asker     // nil: questions are off
	Send    Deliverer // nil: a reply is copied
	Forward Forwarder // nil: a question stays with the helper
	File    state.File
}

// Local is a running server on 127.0.0.1.
type Local struct {
	*Hub
	URL, Token string
	Failed     <-chan error // it stopped without being asked to
	srv        *http.Server
	cancel     context.CancelFunc
}

// Listen starts a server. Port 0 takes any free one.
func Listen(ctx context.Context, cfg *config.Config, port int, fleet Fleet, web fs.FS) (*Local, error) {
	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return nil, err
	}
	own := *cfg
	own.Port = ln.Addr().(*net.TCPAddr).Port
	l := &Local{URL: "http://" + ln.Addr().String(), Token: NewToken()}
	if l.Hub, err = NewHub(&own, fleet, l.Token); err != nil {
		ln.Close()
		return nil, err
	}
	handler, err := l.Handler(web)
	if err != nil {
		ln.Close()
		return nil, err
	}
	ctx, l.cancel = context.WithCancel(ctx)
	l.Start(ctx)
	l.srv = &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	failed := make(chan error, 1)
	l.Failed = failed
	go func() {
		if err := l.srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
			failed <- err
		}
	}()
	return l, nil
}

// Stop ends the server, see Hub.Close.
func (l *Local) Stop(force bool) bool {
	if !l.Close(force) {
		return false
	}
	l.cancel()
	end, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if l.srv.Shutdown(end) != nil {
		l.srv.Close()
	}
	return true
}
