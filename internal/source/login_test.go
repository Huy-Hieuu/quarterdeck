package source

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/model"
)

func TestWhenALoginEnds(t *testing.T) {
	const at = int64(1777777000) // the day of the login
	const d = int64(86400)
	ms := func(s int64) int64 { return s * 1000 }
	for _, c := range []struct {
		name, provider string
		g              grant
		ends           int64
		guess          bool
	}{
		{"named by the provider", "anthropic", grant{At: ms(at), Updated: at + 20*d, Expires: ms(at + 20*d + 8*3600), Renew: ms(at + 28*d)}, at + 28*d, false},
		{"the login of a year", "anthropic", grant{At: ms(at), Updated: at, Expires: ms(at + 365*d)}, at + 365*d, false},
		{"only the token is known", "anthropic", grant{At: ms(at), Updated: at + 20*d, Expires: ms(at + 20*d + 8*3600)}, at + 27*d, true},
		{"no date of the login", "anthropic", grant{Updated: at, Expires: ms(at + 8*3600)}, 0, false},
		{"codex renews its token", "openai-codex", grant{At: ms(at), Updated: at, Expires: ms(at + 10*d)}, 0, false},
		{"so does xAI", "xai-oauth", grant{At: ms(at), Updated: at, Expires: ms(at + 6*3600)}, 0, false},
		{"another one that names it", "xai-oauth", grant{At: ms(at), Renew: ms(at + 90*d)}, at + 90*d, false},
	} {
		if ends, guess := c.g.ends(c.provider); ends != c.ends || guess != c.guess {
			t.Errorf("%s: %d %v, want %d %v", c.name, ends, guess, c.ends, c.guess)
		}
	}
}

// The dates come from the file of omp. A file of another shape, or none, only
// leaves them out.
func TestDatesOfTheLogins(t *testing.T) {
	if _, err := exec.LookPath("sqlite3"); err != nil {
		t.Skip("no sqlite3")
	}
	dir := t.TempDir()
	db := func(name, sql string) string {
		p := filepath.Join(dir, name)
		if out, err := exec.Command("sqlite3", p, sql).CombinedOutput(); err != nil {
			t.Fatalf("%s %v", out, err)
		}
		return p
	}
	table := "create table auth_credentials(id integer primary key, credential_type text, data text, updated_at integer, provider text not null default 'anthropic');"
	whole := db("whole.db", table+`insert into auth_credentials(id,credential_type,data,updated_at) values
	 (1,'oauth','{"access":"never-shown","refresh":"never-shown","authorizedAt":1777777000000,"expires":1777800000000}',1777777000),
	 (2,'oauth','sealed',1777777000), (3,'api_key','{"key":"never-shown"}',1777777000), (4,'oauth','{"authorizedAt":"soon"}',1777777000)`)
	got := grants(context.Background(), whole, 10*time.Second)
	if len(got) != 3 || got[1] != (grant{ID: 1, Type: "oauth", Updated: 1777777000, At: 1777777000000, Expires: 1777800000000}) || got[4].At != 0 {
		t.Errorf("%+v", got)
	}
	list := []account{{credential: 1, Account: model.Account{Sign: &model.Sign{Provider: "anthropic"}}}, {credential: 3, Account: model.Account{Sign: &model.Sign{}}}, {credential: 9, Account: model.Account{Sign: &model.Sign{}}}}
	dated(list, got)
	if s := list[0].Sign; s.At != 1777777000 || !s.Guess || list[1].Sign != nil || list[2].Sign == nil {
		t.Errorf("%+v", list)
	}
	for _, p := range []string{filepath.Join(dir, "none.db"), db("other.db", "create table x(y)"), db("older.db", "create table auth_credentials(id integer, data text)")} {
		if got := grants(context.Background(), p, 10*time.Second); len(got) != 0 {
			t.Errorf("%s: %+v", p, got)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "none.db")); err == nil {
		t.Error("the reader made a file")
	}
}

// A refused login has no report any more. It must not vanish from the page.
func TestQuotaListsEveryLoginThatEnded(t *testing.T) {
	omp, err := parseOmp([]byte(`{"reports":[{"provider":"xai-oauth","metadata":{"email":"dana@example.com"},"limits":[]},{"provider":"zai","metadata":{},"limits":[]}],
	 "disabledCredentials":[{"id":1,"provider":"anthropic","type":"oauth","email":"old@example.com","orgName":"Old","disabledAtMs":1777777000000}],
	 "accountsWithoutUsage":[{"provider":"anthropic","type":"oauth","email":"refused@example.com","authorizedAt":1777000000000,"usageAuthRejected":true},
	  {"provider":"anthropic","type":"oauth","email":"fine@example.com"},{"provider":"openai","type":"api_key","usageAuthRejected":true}]}`))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]model.Account{}
	for _, a := range merge(omp, nil, QuotaOptions{}) {
		got[a.Name] = a
	}
	if len(got) != 4 || !got["old"].NoLogin || got["old"].Sign.Ends != 1777777000 || !got["refused"].NoLogin || got["refused"].Sign.At != 1777000000 {
		t.Errorf("%+v", got)
	}
	if got["grok"].Sign == nil || got["zai"].Sign != nil {
		t.Error("a login has a button, a key has none")
	}
	if hidden := merge(omp, nil, QuotaOptions{Hide: []string{"old", "refused@example.com"}}); len(hidden) != 2 {
		t.Errorf("hidden accounts are shown: %+v", hidden)
	}
}

// omp keeps the logins of MCP tools in the same place. They are no accounts.
func TestToolLoginsAreNoAccounts(t *testing.T) {
	const tool = "mcp_oauth:profile:default:https://tools.example.com/mcp"
	omp, err := parseOmp([]byte(`{"reports":[{"provider":"anthropic","metadata":{"email":"dana@example.com"},"limits":[]},{"provider":"` + tool + `","metadata":{},"limits":[]}],
	 "disabledCredentials":[{"id":1,"provider":"` + tool + `","type":"oauth","disabledAtMs":1777777000000},{"id":2,"provider":"anthropic","type":"oauth","email":"old@example.com"}],
	 "accountsWithoutUsage":[{"id":3,"provider":"` + tool + `","type":"oauth","usageAuthRejected":true}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := merge(omp, nil, QuotaOptions{}); len(got) != 2 || got[0].Name != "claude" || got[1].Name != "old" {
		t.Errorf("%+v", got)
	}
	if _, err := exec.LookPath("sqlite3"); err != nil {
		t.Skip("no sqlite3")
	}
	db := filepath.Join(t.TempDir(), "agent.db")
	if out, err := exec.Command("sqlite3", db, `create table auth_credentials(id integer primary key, provider text, credential_type text, data text, updated_at integer);
	 insert into auth_credentials values (1,'`+tool+`','oauth','{}',1777777000), (2,'anthropic','oauth','{}',1777777000)`).CombinedOutput(); err != nil {
		t.Fatalf("%s %v", out, err)
	}
	if got := grants(context.Background(), db, 10*time.Second); len(got) != 1 || got[2].ID != 2 {
		t.Errorf("%+v", got)
	}
}

func TestIsTheSameAccount(t *testing.T) {
	a := &model.Sign{Email: "Dana@example.com", Org: "Cakes", OrgID: "o-1"}
	for who, want := range map[Signed]bool{
		{"dana@example.com", "Cakes"}: true, {"dana@example.com", "o-1"}: true, {"dana@example.com", ""}: true,
		{"dana@example.com", "Shop"}: false, {"mia@example.com", "Cakes"}: false,
		{"", ""}: true, {"4711", ""}: true, // nobody can say
	} {
		if who.Is(a) != want {
			t.Errorf("%+v: want %v", who, want)
		}
	}
}

func signIn(ctx context.Context, script string) (Signed, []string, error) {
	var codes []string
	who, err := SignIn(ctx, []string{"/bin/sh", "-c", script, "sh"}, "anthropic", func(c string) { codes = append(codes, c) })
	return who, codes, err
}

func TestSignIn(t *testing.T) {
	who, codes, err := signIn(context.Background(), `[ "$1" = anthropic ] || exit 3
printf 'Open this URL in your browser:\nhttps://example.com/?state=x\n\033[2mEnter code: AB12-CD34\033[0m\n'
printf 'Paste the address from your browser: '
echo 'Logged in to Anthropic (Claude Pro/Max) as dana@example.com (Cakes and more)'`)
	if err != nil || who != (Signed{"dana@example.com", "Cakes and more"}) || fmt.Sprint(codes) != "[AB12-CD34]" {
		t.Errorf("%+v %q %v", who, codes, err)
	}
	if who, _, err = signIn(context.Background(), `echo 'Logged in to xAI'`); err != nil || who != (Signed{}) {
		t.Errorf("%+v %v", who, err)
	}
	for script, want := range map[string]string{
		`echo 'Login failed: access denied' >&2; exit 1`:                                              "access denied",
		`echo 'Login failed: 400 {"refresh_token":"never-shown"}' >&2; exit 1`:                        "400",
		`echo 'Login failed: bad grant abcdefghijklmnopqrstuvwxyz0123456789 from server' >&2; exit 1`: "bad grant ... from server",
		`echo 'No credentials were stored'`:                                                           "omp stored no login",
	} {
		if _, _, err := signIn(context.Background(), script); err == nil || err.Error() != want {
			t.Errorf("%v, want %q", err, want)
		}
	}
	// Its input stays open: omp gives up when that ends.
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	if _, _, err := signIn(ctx, `cat; echo 'stdin closed' >&2; exit 1`); err != context.DeadlineExceeded {
		t.Errorf("%v", err)
	}
}

// What a login started ends with it.
func TestSignInLeavesNothingRunning(t *testing.T) {
	file := filepath.Join(t.TempDir(), "pid")
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		for range 500 {
			if b, _ := os.ReadFile(file); strings.HasSuffix(string(b), "\n") {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		cancel()
	}()
	if _, _, err := signIn(ctx, `sleep 60 & echo $! > `+file+`; wait`); err != context.Canceled {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(file)
	pid := strings.TrimSpace(string(b))
	for i := 0; ; i++ {
		if exec.Command("kill", "-0", pid).Run() != nil {
			return
		}
		if i > 200 {
			t.Fatalf("process %s still runs", pid)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
