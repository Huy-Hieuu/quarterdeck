package server

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/model"
)

// Client talks to a running server the way the page does.
type Client struct{ URL, Token string }

// No proxy: the address is always this machine.
var direct = &http.Client{Transport: &http.Transport{Proxy: nil, MaxIdleConnsPerHost: 2, IdleConnTimeout: time.Minute}}

// silence is how long a stream may say nothing. The server beats every 25 seconds.
const silence = 70 * time.Second

// Events calls got with every snapshot until the stream ends.
func (c Client) Events(ctx context.Context, got func(*model.Snapshot)) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/api/events", nil)
	if err != nil {
		return err
	}
	res, err := direct.Do(r)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("the server says %s", res.Status)
	}
	quiet := time.AfterFunc(silence, cancel)
	defer quiet.Stop()
	in := bufio.NewReaderSize(res.Body, 64<<10)
	var line []byte
	for {
		part, err := in.ReadSlice('\n')
		line = append(line, part...)
		if err == bufio.ErrBufferFull {
			continue
		}
		if err != nil {
			return err
		}
		quiet.Reset(silence)
		if data, ok := bytes.CutPrefix(line, []byte("data: ")); ok {
			s := &model.Snapshot{}
			if err := json.Unmarshal(data, s); err != nil {
				return err
			}
			got(s)
		}
		line = line[:0]
	}
}

// Post sends one request that changes something. A JSON answer goes to out.
func (c Client) Post(ctx context.Context, path string, body map[string]string, out any) (status int, err error) {
	b, err := json.Marshal(body)
	if err != nil {
		return 0, err
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL+"/api/"+path, bytes.NewReader(b))
	if err != nil {
		return 0, err
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", c.URL)
	r.Header.Set("X-Quarterdeck-Token", c.Token)
	res, err := direct.Do(r)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	b, err = io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err == nil && out != nil && res.Header.Get("Content-Type") == "application/json" {
		err = json.Unmarshal(b, out)
	}
	return res.StatusCode, err
}
