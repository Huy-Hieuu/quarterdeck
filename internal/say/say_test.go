package say

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/model"
)

func TestBothLanguagesHaveTheSameKeys(t *testing.T) {
	en, vi := In("en"), In("vi")
	for k := range en.text {
		if vi.text[k] == "" {
			t.Errorf("vi lacks %q", k)
		}
	}
	for k := range vi.text {
		if en.text[k] == "" {
			t.Errorf("en lacks %q", k)
		}
	}
	if len(en.Err) != len(vi.Err) || len(en.Waits) != len(vi.Waits) {
		t.Error("err, waits or passing differ")
	}
}

// The page and the terminal must say the same time and take the same text for
// a question. This runs the script of the page itself.
func TestClockAgreesWithThePage(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("needs node")
	}
	t.Setenv("TZ", "Asia/Ho_Chi_Minh")
	saved := time.Local
	defer func() { time.Local = saved }()
	if time.Local, err = time.LoadLocation("Asia/Ho_Chi_Minh"); err != nil {
		t.Skip(err)
	}
	page, err := os.ReadFile("../../web/static/common.js")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2030, 12, 27, 22, 40, 0, 0, time.Local).Unix()
	var at []int64
	for _, d := range []int64{-400 * 86400, -86400, -7200, -60, 0, 29, 31, 4799, 4800, 5400, 79 * 60, 80 * 60, 86399, 86400, 36 * 3600, 2 * 86400, 5 * 86400, 6*86400 + 4000, 7 * 86400, 40 * 86400} {
		at = append(at, now+d)
	}
	for _, lang := range []string{"en", "vi"} {
		dir := t.TempDir()
		w := In(lang)
		var lists [][]model.Account
		for _, s := range at { // two that end together, one later, one without a login
			lists = append(lists, []model.Account{{Name: "a", Resets: 1, Expiring: 1, Expires: s}, {Name: "b", Resets: 3, Expiring: 2, Expires: s}, {Name: "c", Resets: 2, Expiring: 1, Expires: s + 60}, {Name: "d", NoLogin: true}},
				[]model.Account{{Name: "a", Resets: 1, Expiring: 1, Expires: s}, {Name: "none"}},
				[]model.Account{{Name: "both", Known: true, Low: true, Left: 8, Session: &model.Limit{Left: 64, Refill: s}, Week: &model.Limit{Left: 8, Refill: s}},
					{Name: "week", Known: true, Left: 62, Week: &model.Limit{Left: 62, Refill: s}}, {Name: "full", Known: true, Left: 100, Session: &model.Limit{Left: 100}},
					{Name: "month", Known: true, Low: true, Left: 5, Refill: s, Session: &model.Limit{Left: 90, Refill: s}}})
		}
		js, _ := json.Marshal(map[string]any{"now": now, "at": at, "lists": lists})
		for name, b := range map[string][]byte{"package.json": []byte(`{"type":"module"}`), "common.js": page, "words.js": w.Script(), "run.js": []byte(`
globalThis.document = {querySelector: () => null, querySelectorAll: () => []};
const c = await import('./common.js'), x = ` + string(js) + `;
console.log(JSON.stringify([...x.at.map(s => [c.hm(s), c.span(s - x.now), c.day(s), c.when(s, x.now, true), c.when(s, x.now, false)]),
  ...x.lists.map(l => [c.ending(l, x.now), ...l.flatMap(a => [c.resets(a), c.until(a, x.now), String(c.soon(a, x.now)), c.both(a), ...c.limits(a).map(m => c.full(m, x.now) + m.tight)])])]));`)} {
			if err := os.WriteFile(filepath.Join(dir, name), b, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		out, err := exec.Command(node, filepath.Join(dir, "run.js")).CombinedOutput()
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		var times [][]string
		if err := json.Unmarshal(out, &times); err != nil {
			t.Fatal(err)
		}
		for i, s := range at {
			if got := []string{HM(s), w.Span(s - now), w.Day(s), w.When(s, now, true), w.When(s, now, false)}; !reflect.DeepEqual(got, times[i]) {
				t.Errorf("%s %d: %q, the page says %q", lang, s-now, got, times[i])
			}
		}
		for i, l := range lists {
			got := []string{w.Ending(l, now, 200)}
			for j := range l {
				got = append(got, w.Resets(&l[j]), w.Until(&l[j], now), strconv.FormatBool(Soon(&l[j], now)), w.Both(&l[j]))
				for _, m := range Limits(&l[j]) {
					if m != nil {
						got = append(got, w.Full(m, now)+strconv.FormatBool(m.Tight))
					}
				}
			}
			if page := times[len(at)+i]; !reflect.DeepEqual(got, page) {
				t.Errorf("%s resets: %q, the page says %q", lang, got, page)
			}
		}
	}
}

func TestLabelsAndLanes(t *testing.T) {
	now := time.Date(2030, 5, 6, 10, 0, 0, 0, time.Local).Unix()
	s := &model.Snapshot{Lang: "en", Now: now,
		Tasks: []model.Task{
			{ID: "a", Agent: "one", State: model.Wait, Wait: "client"},
			{ID: "b", Agent: "one", State: model.Bad, Wait: "uat-deploy"},
			{ID: "c", Agent: "two", State: model.You, Wait: "unread"},
			{ID: "d", Agent: "two", State: model.Done},
			{ID: "e", Agent: "three", State: model.Wait, Until: now + 3600, Wait: "window"},
			{ID: "f", Agent: "three", State: model.Run, Silent: true, At: now - 7200},
		},
		Agents: []model.Agent{{Name: "one", State: model.Bad}, {Name: "two", State: model.You}, {Name: "three", State: model.Wait}, {Name: "four", State: model.Idle}},
		Asks:   []model.Ask{{ID: "x", Agent: "two", Answer: &model.Answer{State: "sent"}}},
		Accounts: []model.Account{{Name: "low", Known: true, Left: 4}, {Name: "late", Known: true, Left: 9, Expiring: 1, Expires: now + 2*86400},
			{Name: "first", Known: true, Left: 15, Expiring: 1, Expires: now + 86400}, {Name: "full", Known: true, Left: 90, Expiring: 1, Expires: now + 60}},
	}
	for range 2 { // a second time changes nothing
		Fill(s)
		var labels, tasks, states []string
		for _, x := range s.Tasks {
			labels = append(labels, x.Label+"/"+x.Short)
		}
		for _, a := range s.Agents {
			tasks, states = append(tasks, a.Task), append(states, a.State)
		}
		for want, got := range map[string][]string{
			"waits for client/for client, waits for UAT deploy/for UAT deploy, your comment is not read/your comment is not read, done/done, 11:00/11:00, no news for 2 h/no news for 2 h": labels,
			"b, d, e, ": tasks, "bad, done, wait, idle": states,
		} {
			if strings.Join(got, ", ") != want {
				t.Errorf("got  %q\nwant %q", strings.Join(got, ", "), want)
			}
		}
		if s.Rest != "restOk" || s.Accounts[0].Name != "full" || s.Accounts[1].Use || s.Accounts[2].Use || !s.Accounts[3].Use {
			t.Errorf("rest %q, accounts %+v", s.Rest, s.Accounts)
		}
	}
	s.Asks[0].Answer = nil
	s.Agents[1].State = model.You
	if Fill(s); s.Agents[1].State != model.You {
		t.Error("an open question does not make its agent done")
	}
}
