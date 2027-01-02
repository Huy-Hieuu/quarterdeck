package say

import (
	"strings"
	"testing"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/model"
)

func TestLoginSaysWhatIsKnown(t *testing.T) {
	now := time.Date(2026, 12, 24, 14, 0, 0, 0, time.Local)
	in := func(days int) int64 { return now.AddDate(0, 0, days).Unix() }
	for _, c := range []struct {
		name string
		a    model.Account
		want string
		soon bool
	}{
		{"known", model.Account{Sign: &model.Sign{At: in(-3), Ends: in(20)}}, "login expires 13 Jan", false},
		{"known, next year", model.Account{Sign: &model.Sign{Ends: in(300)}}, "login expires 20 Oct 2027", false},
		{"known, soon", model.Account{Sign: &model.Sign{Ends: in(2)}}, "login expires 26 Dec", true},
		{"estimated", model.Account{Sign: &model.Sign{At: in(-7), Ends: in(20), Guess: true}}, "login expires ~13 Jan | estimate, logged in 17 Dec", false},
		{"estimated, over it", model.Account{Sign: &model.Sign{At: in(-30), Ends: in(-3), Guess: true}}, "login may expire any day | estimate, logged in 24 Nov", true},
		{"unknown", model.Account{Sign: &model.Sign{At: in(-94)}}, "logged in 94 days ago", false},
		{"nothing at all", model.Account{Sign: &model.Sign{}}, "login date not known", false},
		{"ended", model.Account{NoLogin: true, Sign: &model.Sign{At: in(-30), Ends: in(-1)}}, "login expired 23 Dec", true},
		{"ended, nobody knows when", model.Account{NoLogin: true, Sign: &model.Sign{}}, "login has expired", true},
		{"no login of omp", model.Account{Known: true}, "", false},
	} {
		if got := strings.Join(In("en").Login(&c.a, now.Unix()), " | "); got != c.want || LoginSoon(&c.a, now.Unix()) != c.soon {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	list := []model.Account{
		{Name: "far", Sign: &model.Sign{Ends: in(20)}}, {Name: "lab", Sign: &model.Sign{Ends: in(3), Guess: true}},
		{Name: "gone", NoLogin: true, Sign: &model.Sign{Ends: in(-1)}}, {Name: "forgotten", NoLogin: true, Sign: &model.Sign{Ends: in(-60)}},
	}
	for room, want := range map[int]string{60: "login: gone has ended, lab ~27 Dec", 20: "login: gone, lab"} {
		if got := In("en").Logins(list, now.Unix(), room); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
	if got := In("en").Logins(list[:1], now.Unix(), 60); got != "" {
		t.Errorf("%q", got)
	}
}
