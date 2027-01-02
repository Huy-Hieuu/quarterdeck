package source

import (
	"cmp"
	"context"
	_ "embed"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/words"
)

//go:embed rex.lua
var rexScript string

// Block is one terminal that reports a program state.
type Block struct {
	Host    string    `json:"host"`
	Session string    `json:"session"`
	ID      string    `json:"block"`
	State   string    `json:"state"` // working, blocked, done, idle
	Task    string    `json:"task"`
	Title   string    `json:"title"`
	Updated time.Time `json:"updated"`
}

// Rex lists the terminals. It never starts a Rex server.
func Rex(ctx context.Context, timeout time.Duration) ([]Block, error) {
	b, err := Run(ctx, []string{"rex", "--autostart=false", "do", "-"}, rexScript, timeout, 0)
	if err != nil {
		return nil, err
	}
	return parseRex(b)
}

func parseRex(b []byte) ([]Block, error) {
	var v struct {
		Blocks json.RawMessage `json:"blocks"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return nil, errors.New("answer is not readable")
	}
	var out []Block
	if len(v.Blocks) > 0 && v.Blocks[0] == '[' { // an empty Lua list arrives as {}
		if err := json.Unmarshal(v.Blocks, &out); err != nil {
			return nil, errors.New("answer is not readable")
		}
	}
	return out, nil
}

// QuotaOptions name and hide accounts.
type QuotaOptions struct {
	Omp, Axi []string
	DB       string // of omp, for the dates of the logins
	Names    map[string]string
	Hide     []string
	Timeout  time.Duration
}

// Quota reads both quota tools and merges them. It never spends a reset.
func Quota(ctx context.Context, o QuotaOptions) ([]model.Account, []Login, error) {
	type answer struct {
		acc []account
		err error
	}
	read := func(argv []string, parse func([]byte) ([]account, error)) chan answer {
		c := make(chan answer, 1)
		go func() {
			b, err := Run(ctx, argv, "", o.Timeout, 0)
			if err != nil {
				c <- answer{nil, err}
				return
			}
			acc, err := parse(b)
			c <- answer{acc, err}
		}()
		return c
	}
	omp, axi := read(o.Omp, parseOmp), read(o.Axi, parseAxi)
	a, b := <-omp, <-axi
	if a.err != nil && b.err != nil {
		if errors.Is(a.err, ErrMissing) {
			return nil, nil, b.err
		}
		return nil, nil, a.err
	}
	if a.err == nil { // after the command, which may have renewed a token
		dated(a.acc, grants(ctx, o.DB, o.Timeout))
	}
	var logins []Login
	for _, x := range a.acc {
		if !x.NoLogin && !slices.ContainsFunc(logins, func(l Login) bool { return l.ID == x.ID }) {
			logins = append(logins, x.login)
		}
	}
	return merge(a.acc, b.acc, o), logins, nil
}

type account struct {
	model.Account
	provider, email string
	login           Login
	credential      int64 // its number in the file of omp
}

var providerName = map[string]string{
	"anthropic": "claude", "openai-codex": "codex", "openai": "codex", "xai-oauth": "grok", "xai": "grok",
}

func provider(p string) string {
	if n := providerName[p]; n != "" {
		return n
	}
	return p
}

// merge takes omp accounts first, because they carry a name and the reset
// expiry, and adds what only quota-axi knows.
func merge(omp, axi []account, o QuotaOptions) []model.Account {
	all := slices.Clone(omp)
	have := map[string]bool{}
	for _, a := range omp {
		have[a.provider] = have[a.provider] || !a.NoLogin
	}
	for _, a := range axi {
		if !have[a.provider] {
			all = append(all, a)
		}
	}
	count := map[string]int{}
	for _, a := range all {
		if !a.NoLogin {
			count[a.provider]++
		}
	}
	nth := map[string]int{}
	var out []model.Account
	for _, a := range all {
		nth[a.provider]++
		local, _, _ := strings.Cut(a.email, "@")
		switch {
		case o.Names[a.email] != "":
			a.Name = o.Names[a.email]
		case count[a.provider] == 1 && !a.NoLogin:
			a.Name = a.provider
			if n := o.Names[a.provider]; n != "" {
				a.Name = n
			}
		case local != "":
			a.Name = local
		default:
			a.Name = fmt.Sprintf("%s %d", a.provider, nth[a.provider])
		}
		if slices.Contains(o.Hide, a.provider) || slices.Contains(o.Hide, a.Name) || slices.Contains(o.Hide, a.email) {
			continue
		}
		out = append(out, a.Account)
	}
	tellApart(out)
	// Accounts with saved resets first, those without a login last.
	rank := func(a model.Account) int {
		switch {
		case a.NoLogin:
			return 2
		case a.Resets == 0:
			return 1
		}
		return 0
	}
	slices.SortStableFunc(out, func(a, b model.Account) int { return rank(a) - rank(b) })
	return out
}

// shortOrg is the last part of the name of an org: "Team-1" of "Acme - Team-1".
// It is "" for the org that only stands for the person, which has the name of
// the email or, with Codex, the id of the account.
func shortOrg(name, id, account, email string) string {
	name = strings.TrimSpace(cell.Clean(name))
	if id != "" && id == account || strings.EqualFold(name, email+"'s Organization") {
		return ""
	}
	if i := strings.LastIndex(name, " - "); i >= 0 {
		return strings.TrimSpace(name[i+3:])
	}
	return name
}

// tellApart adds to accounts that still look the same the first thing they
// differ in, at last a number.
func tellApart(list []model.Account) {
	same := map[string][]*model.Account{}
	for i := range list {
		same[list[i].Label()] = append(same[list[i].Label()], &list[i])
	}
	for _, twins := range same {
		if len(twins) < 2 {
			continue
		}
		for _, org := range []func(int, *model.Account, *model.Sign) string{
			func(_ int, a *model.Account, s *model.Sign) string {
				_, domain, _ := strings.Cut(s.Email, "@")
				return a.Org + " " + domain
			},
			func(_ int, a *model.Account, _ *model.Sign) string { return a.Org + " " + a.Provider },
			func(_ int, _ *model.Account, s *model.Sign) string { return s.Org },
			func(i int, a *model.Account, _ *model.Sign) string { return a.Org + " " + strconv.Itoa(i+1) },
		} {
			var orgs []string
			for i, a := range twins {
				if s := strings.TrimSpace(cell.Clean(org(i, a, cmp.Or(a.Sign, &model.Sign{})))); !slices.Contains(orgs, s) {
					orgs = append(orgs, s)
				}
			}
			if len(orgs) == len(twins) {
				for i, a := range twins {
					a.Org = orgs[i]
				}
				break
			}
		}
	}
}

func parseOmp(b []byte) ([]account, error) {
	var v struct {
		Reports []struct {
			Provider string `json:"provider"`
			Limits   []struct {
				Scope struct {
					Tier string `json:"tier"`
				} `json:"scope"`
				Window struct {
					ID       string `json:"id"`
					Duration int64  `json:"durationMs"`
					ResetsAt int64  `json:"resetsAt"`
				} `json:"window"`
				Amount struct {
					Remaining *float64 `json:"remainingFraction"`
				} `json:"amount"`
			} `json:"limits"`
			Metadata struct {
				Account string `json:"accountId"`
				Email   string `json:"email"`
				Org     string `json:"orgId"`
				OrgName string `json:"orgName"`
				Project string `json:"projectId"`
				ID      int64  `json:"credentialId"`
			} `json:"metadata"`
			Resets struct {
				Available int `json:"availableCount"`
				Credits   []struct {
					Remaining int       `json:"remainingCount"`
					Expires   time.Time `json:"expiresAt"`
				} `json:"credits"`
			} `json:"resetCredits"`
		} `json:"reports"`
		// The logins that can not be renewed. A report of one of them is old.
		Gone []lost `json:"disabledCredentials"`
		// The logins without a report. One that was refused has to be made again.
		Mute []lost `json:"accountsWithoutUsage"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return nil, errors.New("answer is not readable")
	}
	gone := map[int64]bool{}
	for _, g := range v.Gone {
		gone[g.ID] = g.ID != 0
	}
	type who struct{ provider, email, org string }
	have := map[who]bool{}
	var out []account
	for _, r := range v.Reports {
		if gone[r.Metadata.ID] || strings.HasPrefix(r.Provider, toolLogin) {
			continue
		}
		have[who{r.Provider, r.Metadata.Email, r.Metadata.Org}] = true
		m := r.Metadata
		a := account{provider: provider(r.Provider), email: m.Email}
		a.ID, a.Provider = pinID(r.Provider, m.Account, m.Email, m.Org, m.Project), a.provider
		a.Org = shortOrg(m.OrgName, m.Org, m.Account, m.Email)
		a.login = Login{ID: a.ID, Provider: r.Provider, Email: m.Email, Org: m.Org}
		a.credential = m.ID
		if m.Email != "" || m.Account != "" { // else it is a key
			a.Sign = &model.Sign{Provider: r.Provider, Email: m.Email, Org: m.OrgName, OrgID: m.Org}
		}
		for _, l := range r.Limits {
			if l.Scope.Tier != "" || l.Amount.Remaining == nil {
				continue // a limit of one model is not the limit of the account
			}
			a.limit(*l.Amount.Remaining*100, l.Window.ResetsAt/1000, l.Window.Duration/1000, l.Window.ID)
		}
		a.Resets = r.Resets.Available
		for _, c := range r.Resets.Credits {
			at := c.Expires.Unix()
			switch {
			case c.Remaining <= 0 || c.Expires.IsZero():
			case a.Expires == 0 || at < a.Expires:
				a.Expires, a.Expiring = at, c.Remaining
			case at == a.Expires:
				a.Expiring += c.Remaining
			}
		}
		a.Expiring = min(a.Expiring, a.Resets)
		out = append(out, a)
	}
	for _, g := range v.Mute {
		if g.Refused && g.Type == "oauth" {
			v.Gone = append(v.Gone, g)
		}
	}
	for _, g := range v.Gone {
		if strings.HasPrefix(g.Provider, toolLogin) {
			continue
		}
		if k := (who{g.Provider, g.Email, g.Org}); g.Email == "" || !have[k] { // else the person signed in again
			have[k] = true
			a := account{Account: model.Account{ID: pinID(g.Provider, g.Account, g.Email, g.Org, g.Project), Provider: provider(g.Provider), Org: shortOrg(g.OrgName, g.Org, g.Account, g.Email), NoLogin: true}, provider: provider(g.Provider), email: g.Email, credential: g.ID}
			if g.Type == "" || g.Type == "oauth" {
				a.Sign = &model.Sign{Provider: g.Provider, Email: g.Email, Org: g.OrgName, OrgID: g.Org, At: g.Since / 1000, Ends: g.Ended / 1000}
			}
			out = append(out, a)
		}
	}
	return out, nil
}

// lost is a login that does not work any more, in the words of omp.
type lost struct {
	ID       int64  `json:"id"`
	Provider string `json:"provider"`
	Type     string `json:"type"`
	Account  string `json:"accountId"`
	Email    string `json:"email"`
	Org      string `json:"orgId"`
	OrgName  string `json:"orgName"`
	Project  string `json:"projectId"`
	Ended    int64  `json:"disabledAtMs"`
	Since    int64  `json:"authorizedAt"`
	Refused  bool   `json:"usageAuthRejected"`
}

// limit notes one limit of the whole account: the session or the week it is,
// and the tightest of all. A limit of another length, a month for example, is
// only seen when it is the tightest.
func (a *account) limit(left float64, refill, seconds int64, name string) {
	l := model.Limit{Left: int(math.Round(left)), Refill: refill}
	if l.Left >= 100 {
		l.Refill = 0 // nothing was used, so nothing comes back
	}
	tighter := func(than model.Limit) bool {
		return l.Left < than.Left || l.Left == than.Left && l.Refill > than.Refill
	}
	if !a.Known || tighter(model.Limit{Left: a.Left, Refill: a.Refill}) {
		a.Left, a.Refill, a.Known = l.Left, l.Refill, true
	}
	var of **model.Limit
	switch {
	case seconds == 5*3600, seconds == 0 && (name == "session" || name == "5h"):
		of = &a.Session
	case seconds == 7*86400, seconds == 0 && (name == "weekly" || name == "week" || name == "7d" || name == "1w"):
		of = &a.Week
	default:
		return
	}
	if *of == nil || tighter(**of) {
		*of = &l
	}
}

func parseAxi(b []byte) ([]account, error) {
	var v struct {
		Providers []struct {
			Provider string `json:"provider"`
			Windows  []struct {
				ID       string    `json:"id"`
				Kind     string    `json:"kind"`
				Seconds  int64     `json:"windowSeconds"`
				Left     *float64  `json:"percentRemaining"`
				ResetsAt time.Time `json:"resetsAt"`
			} `json:"windows"`
			ResetBank *struct {
				Available int `json:"available"`
			} `json:"resetBank"`
		} `json:"providers"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return nil, errors.New("answer is not readable")
	}
	var out []account
	for _, p := range v.Providers {
		a := account{provider: provider(p.Provider)}
		for _, w := range p.Windows {
			if w.Kind == "model" || strings.HasPrefix(w.ID, "code_review") || w.Left == nil {
				continue // of one model, or of one kind of work
			}
			var at int64
			if !w.ResetsAt.IsZero() {
				at = w.ResetsAt.Unix()
			}
			a.limit(*w.Left, at, w.Seconds, w.Kind)
		}
		if !a.Known {
			continue // not signed in
		}
		if p.ResetBank != nil {
			a.Resets = p.ResetBank.Available
		}
		out = append(out, a)
	}
	return out, nil
}

// Board is one Lavish review page.
type Board struct {
	File, Status, URL string
	Pending           int
	Listening         bool
}

// Boards lists the review pages.
func Boards(ctx context.Context, argv []string, timeout time.Duration) ([]Board, error) {
	b, err := Run(ctx, argv, "", timeout, 0)
	if err != nil {
		return nil, err
	}
	return parseBoards(string(b)), nil
}

func parseBoards(s string) []Board {
	var out []Board
	in := false
	for _, l := range strings.Split(s, "\n") {
		if strings.HasPrefix(l, "sessions[") {
			in = true
			continue
		}
		if !in {
			continue
		}
		if !strings.HasPrefix(l, "  ") {
			break
		}
		f, err := csv.NewReader(strings.NewReader(strings.TrimSpace(l))).Read()
		if err != nil || len(f) < 5 {
			continue
		}
		link, ok := words.SafeLink(f[2])
		if !ok {
			continue
		}
		n, _ := strconv.Atoi(f[3])
		out = append(out, Board{File: f[0], Status: f[1], URL: link.URL, Pending: n, Listening: f[4] != "none"})
	}
	return out
}

var firstNumber = regexp.MustCompile(`\d+`)

// Frictions reads a Markdown table with the columns Friction, Count, Root
// cause, Fix and Result. Column names decide, not their order.
func Frictions(lines []string) []model.Repeat {
	var head map[string]int
	var out []model.Repeat
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if !strings.HasPrefix(l, "|") {
			head = nil
			continue
		}
		cells := strings.Split(strings.Trim(l, "|"), "|")
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		if head == nil {
			head = map[string]int{}
			for i, c := range cells {
				w, _, _ := strings.Cut(strings.ToLower(c), " ")
				head[w] = i + 1
			}
			continue
		}
		get := func(names ...string) string {
			for _, n := range names {
				if i := head[n]; i > 0 && i <= len(cells) {
					return cells[i-1]
				}
			}
			return ""
		}
		name := get("friction", "problem")
		if head["friction"]+head["problem"] == 0 || strings.Trim(name, "-: ") == "" {
			continue
		}
		r := model.Repeat{Name: name, Why: get("root", "cause"), Fix: get("fix"), State: strings.ToLower(get("state"))}
		r.Count, _ = strconv.Atoi(firstNumber.FindString(get("count", "times")))
		switch r.State {
		case model.You, model.Wait, model.Run, model.Done:
		default: // free text says it in its own words
			r.State = frictionState(r.Fix, get("result")+" "+r.State)
		}
		out = append(out, r)
	}
	slices.SortStableFunc(out, func(a, b model.Repeat) int { return b.Count - a.Count })
	return out
}

var (
	fixedRe = regexp.MustCompile(`(?i)\b(fixed|done|closed|solved|gone|no new)\b`)
	laterRe = regexp.MustCompile(`(?i)\b(wait|waits|waiting|follow|open|blocked)\b`)
	askedRe = regexp.MustCompile(`(?i)\basked\b|\?`)
)

// frictionState reads the state from the words of the row.
func frictionState(fix, result string) string {
	switch {
	case fix == "" || askedRe.MatchString(fix):
		return model.You
	case laterRe.MatchString(result):
		return model.Wait
	case fixedRe.MatchString(result):
		return model.Done
	}
	return model.Run
}
