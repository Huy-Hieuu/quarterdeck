package source

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
)

// ---- when a login ends

const (
	day = 24 * time.Hour
	// omp says a login of Anthropic ends about 30 days after it. Two that were
	// seen to end did so after 27.6 and 27.9 days, so the estimate is not later
	// than those.
	anthropicLasts = 27 * day
	// An access token of Anthropic that is good for longer than this is not
	// renewed at all: it is the login of a year, and its end is known.
	yearly = 30 * day
)

// grant is what omp keeps about one login, without its secrets.
type grant struct {
	ID      int64  `json:"id"`
	Type    string `json:"type"`
	Updated int64  `json:"updated"` // seconds, the others are milliseconds
	At      int64  `json:"at"`
	Renew   int64  `json:"renew"`
	Expires int64  `json:"expires"`
}

// omp keeps the logins of MCP tools with those of the AI accounts. They have
// no quota, and their provider is this with the address of the tool.
const toolLogin = "mcp_oauth:"

// Only these fields leave the file: the tokens stand in the same column. The
// cast makes a number of whatever a later omp keeps there.
const grantsQuery = `select id, credential_type as type, cast(updated_at as integer) as updated,
 ifnull(cast(json_extract(data,'$.authorizedAt') as integer),0) as at,
 ifnull(cast(json_extract(data,'$.refreshExpires') as integer),0) as renew,
 ifnull(cast(json_extract(data,'$.expires') as integer),0) as expires
 from auth_credentials where json_valid(data) and provider not glob '` + toolLogin + `*'`

// grants reads the dates of the logins of omp. Without the file, the sqlite3
// program or the fields there are no dates, and nothing else is missing.
func grants(ctx context.Context, db string, timeout time.Duration) map[int64]grant {
	if _, err := os.Stat(db); err != nil {
		return nil
	}
	b, err := Run(ctx, []string{"sqlite3", "-init", os.DevNull, "-readonly", "-json", db, grantsQuery}, "", timeout, 0)
	var list []grant
	if err != nil || json.Unmarshal(b, &list) != nil {
		return nil
	}
	out := map[int64]grant{}
	for _, g := range list {
		out[g.ID] = g
	}
	return out
}

// ends says when only a new login helps, and whether that is an estimate. It
// is 0 when nothing says so: the end of an access token alone is no end of the
// login, omp renews it.
func (g grant) ends(provider string) (at int64, guess bool) {
	at = g.Renew / 1000
	if provider != "anthropic" {
		return at, false
	}
	if token := g.Expires / 1000; token-g.Updated > int64(yearly/time.Second) {
		at = max(at, token)
	}
	if at == 0 && g.At > 0 {
		return g.At/1000 + int64(anthropicLasts/time.Second), true
	}
	return at, false
}

// dated writes on the accounts what the file says about their logins.
func dated(list []account, known map[int64]grant) {
	for i := range list {
		a := &list[i]
		g, ok := known[a.credential]
		if !ok || a.Sign == nil {
			continue
		}
		if g.Type != "" && g.Type != "oauth" { // a key has no login
			a.Sign = nil
			continue
		}
		a.Sign.At = max(a.Sign.At, g.At/1000)
		if !a.NoLogin {
			a.Sign.Ends, a.Sign.Guess = g.ends(a.Sign.Provider)
		}
	}
}

// ---- a new login

// Signed is the account a login ended with, as omp names it.
type Signed struct{ Email, Org string }

var (
	codeRe   = regexp.MustCompile(`^Enter code: ([A-Za-z0-9-]{4,20})$`)
	signedRe = regexp.MustCompile(`Logged in to .+?(?: as (\S+)(?: \((.+)\))?)?$`) // it may follow a question on the same line
	secretRe = regexp.MustCompile(`[A-Za-z0-9_\-.~+/=%]{24,}`)
)

// SignIn runs the login of one provider. omp opens the page in the browser and
// hears by itself when the person is done there. code gets the code the page
// asks for, if it does. When ctx ends, so does the login with all it started.
//
// shortcut: a code that has to be brought back from the browser cannot be
// typed here. Neither Anthropic, Codex nor xAI needs that on this computer; add
// a field when a provider does.
func SignIn(ctx context.Context, argv []string, provider string, code func(string)) (Signed, error) {
	if len(argv) == 0 {
		return Signed{}, ErrMissing
	}
	path, err := exec.LookPath(argv[0])
	if err != nil {
		return Signed{}, ErrMissing
	}
	cmd := exec.CommandContext(ctx, path, append(slices.Clone(argv[1:]), provider)...)
	cmd.Dir = os.TempDir() // as in Run
	// omp gives up when its input ends. It stays open until the login is over,
	// and closes by itself when this program dies.
	if _, err := cmd.StdinPipe(); err != nil {
		return Signed{}, err
	}
	var who *Signed
	// What it prints is read here and goes nowhere else: the address of the
	// page belongs to this one login.
	cmd.Stdout = &lines{each: func(s string) {
		if m := codeRe.FindStringSubmatch(s); m != nil {
			code(m[1])
		} else if m := signedRe.FindStringSubmatch(s); m != nil {
			who = &Signed{Email: m[1], Org: m[2]}
		}
	}}
	errOut := capped{limit: 4 << 10}
	cmd.Stderr = &errOut
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	err = cmd.Run()
	switch {
	case err == nil && who != nil:
		return *who, nil
	case ctx.Err() != nil:
		return Signed{}, ctx.Err()
	case err != nil:
		if why := loginWhy(errOut.buf.String()); why != "" {
			err = errors.New(why)
		}
		return Signed{}, err
	}
	return Signed{}, errors.New("omp stored no login")
}

// loginWhy is the reason in the error output, without anything that could be
// a secret: a server may repeat in its answer what it was sent.
func loginWhy(s string) string {
	for l := range strings.Lines(s) {
		if l = cell.Clean(strings.TrimSpace(l)); l == "" {
			continue
		}
		l, _, _ = strings.Cut(strings.TrimPrefix(l, "Login failed: "), "{")
		l = strings.TrimSpace(secretRe.ReplaceAllString(l, "..."))
		if r := []rune(l); len(r) > 120 {
			l = string(r[:120]) + "..."
		}
		return l
	}
	return ""
}

// Is reports whether the login was the one of the account. Without a name on
// one side nobody can say, and that is no difference.
func (s Signed) Is(a *model.Sign) bool {
	switch {
	case !strings.Contains(s.Email, "@") || a.Email == "":
		return true
	case !strings.EqualFold(s.Email, a.Email):
		return false
	}
	return s.Org == "" || a.Org == "" || s.Org == a.Org || s.Org == a.OrgID
}

// lines hands on what is written to it, line by line.
type lines struct {
	each func(string)
	rest []byte
}

func (l *lines) Write(p []byte) (int, error) {
	for _, c := range p {
		switch {
		case c == '\n':
			l.each(cell.Clean(strings.TrimSpace(string(l.rest))))
			l.rest = l.rest[:0]
		case len(l.rest) < 4<<10:
			l.rest = append(l.rest, c)
		}
	}
	return len(p), nil
}
