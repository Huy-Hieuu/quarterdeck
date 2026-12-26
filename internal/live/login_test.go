package live

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/config"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
)

// signer is a feed with one account and an invented omp. The script is what
// `omp login` does; it finds the folder of the test in $dir.
func signer(t *testing.T, script string) (*Feed, string, string) {
	t.Helper()
	dir := t.TempDir()
	usage := `cat <<END
{"reports":[{"provider":"anthropic","metadata":{"credentialId":1,"email":"$(cat "$0/who")"},"limits":[{"amount":{"remainingFraction":0.5}}]}]}
END`
	os.WriteFile(filepath.Join(dir, "who"), []byte("dana@example.com"), 0o600)
	c := config.Default()
	c.Quota.OmpUsage = []string{"/bin/sh", "-c", usage, dir}
	c.Quota.QuotaAxi = []string{"quarterdeck-none"}
	c.Quota.OmpDB = filepath.Join(dir, "none.db")
	c.Quota.OmpLogin = []string{"/bin/sh", "-c", `dir="$0"; echo started >> "$dir/starts"; ` + script, dir}
	f := New(c)
	for _, a := range f.adapters(false) {
		if a.name == "quota" {
			f.read(context.Background(), a)
		}
	}
	list := f.Snapshot(time.Now()).Accounts
	if len(list) != 1 || list[0].Sign == nil {
		t.Fatalf("%+v", list)
	}
	return f, list[0].ID, dir
}

// becomes waits until the login on the row has this state.
func becomes(t *testing.T, f *Feed, state string) model.Account {
	t.Helper()
	var a model.Account
	for range 1000 {
		a = f.Snapshot(time.Now()).Accounts[0]
		if a.Try == nil && state == "" || a.Try != nil && a.Try.State == state {
			return a
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("never %q: %+v", state, a.Try)
	return a
}

func starts(dir string) int {
	b, _ := os.ReadFile(filepath.Join(dir, "starts"))
	return strings.Count(string(b), "\n")
}

func TestLoginReadsTheQuotaAgain(t *testing.T) {
	f, id, dir := signer(t, `echo "Enter code: AB12-CD34"; while [ ! -e "$dir/go" ]; do sleep 0.02; done; echo mia@example.com > "$dir/who"; echo "Logged in to Anthropic as Dana@Example.com (Cakes)"`)
	if err := f.Login(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if a := becomes(t, f, model.TryWait); a.Try.Want != "dana@example.com" {
		t.Errorf("%+v", a.Try)
	}
	if err := f.Login(context.Background(), id); err != nil { // a second click
		t.Error(err)
	}
	if f.Login(context.Background(), "another") == nil {
		t.Error("two logins at a time")
	}
	os.WriteFile(filepath.Join(dir, "go"), nil, 0o600)
	for range 1000 {
		if f.Snapshot(time.Now()).Accounts[0].Sign.Email == "mia@example.com" {
			if n := starts(dir); n != 1 {
				t.Errorf("started %d times", n)
			}
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the accounts were not read again")
}

func TestHowALoginEnds(t *testing.T) {
	for script, want := range map[string]model.Try{
		`echo "Logged in to Anthropic as dana@example.com (Cakes)"`: {State: model.TryDone, As: "dana@example.com"},
		`echo "Logged in to Anthropic as mia@example.com (Cakes)"`:  {State: model.TryOther, As: "mia@example.com"},
		`echo "Logged in to Anthropic"`:                             {State: model.TryDone},
		`echo "Login failed: access denied" >&2; exit 1`:            {State: model.TryFailed, Why: "access denied"},
	} {
		f, id, _ := signer(t, script)
		if err := f.Login(context.Background(), id); err != nil {
			t.Fatal(err)
		}
		got := *becomes(t, f, want.State).Try
		if want.Want = "dana@example.com"; got.At == 0 {
			t.Error("no time")
		}
		if got.At = 0; got != want {
			t.Errorf("%s\n%+v, want %+v", script, got, want)
		}
		if list := f.Snapshot(time.Now().Add(time.Hour)).Accounts; list[0].Try != nil {
			t.Error("an old login is still on the row")
		}
		f.StopLogin()
	}
}

func TestLoginStops(t *testing.T) {
	f, id, dir := signer(t, `sleep 60`)
	ctx, quit := context.WithCancel(context.Background())
	for _, stop := range []func(){f.StopLogin, quit} {
		if err := f.Login(ctx, id); err != nil {
			t.Fatal(err)
		}
		becomes(t, f, model.TryWait)
		stop()
		becomes(t, f, "")
	}
	f.StopLogin() // nothing waits
	loginFor = 100 * time.Millisecond
	defer func() { loginFor = 10 * time.Minute }()
	if err := f.Login(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	becomes(t, f, model.TryLate)
	if n := starts(dir); n > 3 {
		t.Errorf("started %d times", n)
	}
}
