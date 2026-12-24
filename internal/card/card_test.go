package card

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"
)

const good = `{"id":"shop/ovens","project":"Old Bakery","question":"Buy the second oven?","why":"The queue on Saturday is an hour long.",
"options":[{"label":"Buy it","why":"It arrives on Tuesday.","recommended":true,"reply":"buy it"},{"label":"Not yet"}],
"link":"https://example.com/ovens","pic":%s}`

const (
	flow  = `{"kind":"flow","nodes":[["dough","Dough"],["oven","Oven","1 hour"],["shop","Shop"]],"links":[["dough","oven"],["oven","shop"]],"focus":"oven","choices":[{"add":[["two","Oven 2","dough","shop"]],"set":{"oven":"30 min"},"say":"Half the queue"},{"drop":["shop"]}]}`
	when  = `{"kind":"time","points":[["a","today","Order"],["b","Tuesday","Bake"]],"focus":"a","choices":[{"add":[["c","Friday","Party","b"]]},{"set":{"b":"next week"}}]}`
	bars  = `{"kind":"bars","rows":[["q","Queue",90],["c","Cost",20]],"unit":"%","focus":"q","choices":[{"set":{"q":40,"c":60}},{"say":"Nothing changes"}]}`
	empty = `null`
)

func TestParse(t *testing.T) {
	c, picture, err := Parse([]byte(fmt.Sprintf(good, flow)))
	if err != nil || picture != nil || c.ID != "shop/ovens" || len(c.Options) != 2 || !c.Options[0].Recommended || c.Options[1].Reply != "Not yet" || c.Link.URL != "https://example.com/ovens" {
		t.Fatalf("%+v %v %v", c, picture, err)
	}
	for _, p := range []string{flow, when, bars} {
		c, picture, err := Parse([]byte(fmt.Sprintf(good, p)))
		if err != nil || picture != nil || c.Pic == nil {
			t.Fatalf("%s: %v %v", p, picture, err)
		}
		if says := Check([]byte(fmt.Sprintf(good, p))); says != "" {
			t.Errorf("a good card: %s", says)
		}
		// What goes to the web page and to a second terminal is the same picture.
		b, err := json.Marshal(c.Pic)
		if err != nil {
			t.Fatal(err)
		}
		var again Pic
		if err := json.Unmarshal(b, &again); err != nil || !reflect.DeepEqual(&again, c.Pic) {
			t.Errorf("%v\n%+v\n%+v", err, c.Pic, again)
		}
	}
	if c, picture, err := Parse([]byte(fmt.Sprintf(good, empty))); err != nil || picture != nil || c.Pic != nil {
		t.Errorf("no picture: %v %v", picture, err)
	}
}

// A picture that is not sound is left out; the words of the card stay.
func TestBrokenPictures(t *testing.T) {
	for _, p := range []string{
		`7`, `[]`, `{}`, `{"kind":"pie"}`, `{"kind":"flow"}`, `{"kind":"bars","rows":[]}`,
		strings.Replace(flow, `"focus":"oven"`, `"focus":"none"`, 1),
		strings.Replace(flow, `["dough","oven"]`, `["dough","moon"]`, 1),
		strings.Replace(flow, `["dough","oven"]`, `["shop","dough"]`, 1),
		strings.Replace(flow, `["dough","Dough"]`, `["oven","Dough"]`, 1),
		strings.Replace(flow, `["dough","Dough"]`, `["dough"]`, 1),
		strings.Replace(flow, `["dough","Dough"]`, `["dough","\u200b"]`, 1),
		strings.Replace(flow, `"drop":["shop"]`, `"drop":["moon"]`, 1),
		strings.Replace(flow, `{"oven":"30 min"}`, `{"moon":"30 min"}`, 1),
		strings.Replace(flow, `{"oven":"30 min"}`, `{"oven":7}`, 1),
		strings.Replace(flow, `["two","Oven 2","dough","shop"]`, `["two","Oven 2"]`, 1),
		strings.Replace(flow, `["two","Oven 2","dough","shop"]`, `["two","Oven 2","",""]`, 1),
		strings.Replace(flow, `["two","Oven 2","dough","shop"]`, `["shop","Oven 2","dough"]`, 1),
		strings.Replace(flow, `,{"drop":["shop"]}`, ``, 1),
		strings.Replace(when, `"Party","b"`, `"Party","moon"`, 1),
		strings.Replace(bars, `90]`, `900]`, 1),
		strings.Replace(bars, `90]`, `"90"]`, 1),
		strings.Replace(bars, `"q":40`, `"q":-1`, 1),
		strings.Replace(bars, `{"set"`, `{"add":[["x","y","q"]],"set"`, 1),
		`{"kind":"bars","rows":[` + strings.Repeat(`["a","b",1],`, 5000) + `["z","b",1]],"focus":"z","choices":[{},{}]}`,
	} {
		b := []byte(fmt.Sprintf(good, p))
		c, picture, err := Parse(b)
		if err != nil || c.Pic != nil || picture == nil || c.Question == "" {
			t.Errorf("%.200s: picture %+v, %v, %v", p, c.Pic, picture, err)
		}
		if says := Check(b); !strings.Contains(says, "pic: ") || strings.Contains(says, "\n") {
			t.Errorf("check says %q", says)
		}
	}
}

func TestBrokenCards(t *testing.T) {
	for in, want := range map[string]string{
		``:                 "unexpected end",
		`[]`:               "cannot unmarshal",
		`{"id":7}`:         "cannot unmarshal",
		`{"question":"?"}`: "id is missing",
		`{"id":"a","link":"javascript:alert(1)"}`:                   "link must be",
		`{"id":"a","link":"file:///etc/hosts"}`:                     "link must be",
		`{"id":"a","options":[{"why":"x"}]}`:                        "option 1 has no label",
		`{"id":"a","options":[` + strings.Repeat(`{},`, 9) + `{}]}`: "10 options",
		`{"id":"a","why":"` + strings.Repeat("x", maxFile) + `"}`:   "larger than",
	} {
		if _, _, err := Parse([]byte(in)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%.80q: %v, want %q", in, err, want)
		}
	}
}

func TestCheckNamesWhatIsTooLong(t *testing.T) {
	in := `{"id":"a","project":"` + strings.Repeat("p", 21) + `","topic":"` + strings.Repeat("t", 29) + `","question":"` + strings.Repeat("q", 61) + `","why":"` + strings.Repeat("w", 161) + `","options":[{"label":"` + strings.Repeat("l", 19) + `","why":"` + strings.Repeat("d", 49) + `"}]}`
	says := Check([]byte(in))
	for _, want := range []string{"project has 21", "topic has 29", "question has 61 characters, at most 60", "why has 161", "1 options, 2 or 3 are best", "label of option 1 has 19", "why of option 1 has 49"} {
		if !strings.Contains(says, want) {
			t.Errorf("no %q in %q", want, says)
		}
	}
	if says := Check([]byte(`{"id":"a","question":"Buy it?","options":[{"label":"Yes"},{"label":"No"}]}`)); !strings.Contains(says, "project is missing") {
		t.Error(says)
	}
	// Vietnamese letters count as one, however they are written.
	if says := Check([]byte(`{"id":"a","project":"Tiệm bánh","question":"` + strings.Repeat("ế", 59) + `?","options":[{"label":"Có"},{"label":"Không"}]}`)); says != "" {
		t.Error(says)
	}
}

func TestTextsAreCleaned(t *testing.T) {
	c, _, err := Parse([]byte(`{"id":"a","question":"a\u001b[2J\u202eb\nc","options":[{"label":"x\u0007","reply":"y\u009b"}]}`))
	if err != nil || strings.ContainsAny(c.Question+c.Options[0].Label+c.Options[0].Reply, "\x1b\u202e\n\x07\u009b") {
		t.Errorf("%+v %v", c, err)
	}
}

func TestFolder(t *testing.T) {
	dir := t.TempDir()
	put := func(name, text string, at time.Time) {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		os.Chtimes(p, at, at)
	}
	now := time.Now()
	put("one.json", `{"id":"a","question":"Old?"}`, now.Add(-time.Hour))
	put("two.json", `{"id":"a","question":"New?"}`, now)
	put("bad.json", `{`, now)
	put(".hidden.json", `{"id":"h"}`, now)
	put("notes.txt", `{"id":"n"}`, now)
	secret := filepath.Join(t.TempDir(), "secret.json")
	os.WriteFile(secret, []byte(`{"id":"secret"}`), 0o600)
	os.Symlink(secret, filepath.Join(dir, "out.json"))
	os.Mkdir(filepath.Join(dir, "dir.json"), 0o700)
	syscall.Mkfifo(filepath.Join(dir, "pipe.json"), 0o600)

	f := &Folder{Path: dir}
	cards, bad, changed, err := f.Read()
	if err != nil || !changed || bad != 1 || len(cards) != 1 || cards["a"].Question != "New?" {
		t.Fatalf("%+v, bad %d, changed %v, %v", cards, bad, changed, err)
	}
	if _, _, changed, _ := f.Read(); changed {
		t.Error("nothing changed")
	}
	os.Remove(filepath.Join(dir, "two.json"))
	if cards, _, changed, _ = f.Read(); !changed || cards["a"].Question != "Old?" {
		t.Errorf("%+v %v", cards, changed)
	}
	f.Path = filepath.Join(dir, "none")
	if cards, _, _, err = f.Read(); err == nil || len(cards) != 1 {
		t.Errorf("a folder that is away for a moment: %+v %v", cards, err)
	}
}
