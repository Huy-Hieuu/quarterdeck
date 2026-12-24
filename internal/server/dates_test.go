package server

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/state"
)

func TestDates(t *testing.T) {
	file := state.File{Dir: t.TempDir()}
	s := open(t, nil, nil, file)
	date := func(body string, code int) (d struct {
		model.Date
		Says string
	}) {
		t.Helper()
		w := s.post("/api/dates", body)
		if w.Code != code {
			t.Errorf("%s: %d %s", body, w.Code, w.Body)
		}
		json.Unmarshal(w.Body.Bytes(), &d)
		return d
	}
	if d := date(`{"event":"look","raw":"call Dana tomorrow 3pm"}`, 200); d.Title != "Call Dana" || !strings.Contains(d.Says, "15:00") || len(s.snap().Plan.Dates) != 0 {
		t.Errorf("a look saves nothing: %+v", d)
	}
	d := date(`{"raw":"call Dana tomorrow 3pm"}`, 200)
	date(`{"event":"edit","id":"`+d.ID+`","raw":"call Dana tomorrow 4pm"}`, 200)
	date(`{"event":"move","id":"`+d.ID+`","until":1}`, 400) // the past
	to := time.Now().Add(48 * time.Hour).Truncate(time.Minute).Unix()
	date(fmt.Sprintf(`{"event":"move","id":"%s","until":%d}`, d.ID, to), 200)
	s = open(t, nil, nil, file)
	if l := s.snap().Plan.Dates; len(l) != 1 || l[0].When != to || l[0].Title != "Call Dana" {
		t.Fatalf("after a restart: %+v", l)
	}
	date(`{"event":"done","id":"`+d.ID+`"}`, 200)
	date(`{"event":"done","id":"`+d.ID+`"}`, 409)
	date(`{"event":"back","id":"`+d.ID+`"}`, 200)
	if l := s.snap().Plan.Dates; len(l) != 1 {
		t.Errorf("not back: %+v", l)
	}
	date(`{"raw":""}`, 400)
	date(`{"raw":"`+strings.Repeat("x", 301)+`"}`, 400)
	date(`{"event":"fly","id":"`+d.ID+`"}`, 400)
}

// What was put off is out of the way until its time, or until the question
// changes.
func TestLater(t *testing.T) {
	s := open(t, nil, nil, state.File{})
	fold := func() string {
		s.hub.Publish()
		for _, a := range s.snap().Asks {
			if a.ID == "a" {
				return a.Fold
			}
		}
		return "gone"
	}
	put := func(until int64) { s.post("/api/mark", fmt.Sprintf(`{"key":%q,"until":%d}`, LaterKey("1"), until)) }
	put(time.Now().Add(time.Hour).Unix())
	if fold() != "putOff" {
		t.Error("still here")
	}
	s.hub.now = func() time.Time { return time.Now().Add(2 * time.Hour) }
	if fold() != "" {
		t.Error("its time has come")
	}
	put(-1)
	if fold() != "putOff" {
		t.Error("still here")
	}
	s.feed.change("2")
	if fold() != "" {
		t.Error("the question is another one now")
	}
}

// The first mate takes a card away when it was answered. The answer holds as
// long as the record under it says the same.
func TestAnswerOutlivesItsCard(t *testing.T) {
	x := model.Answer{Rev: "card", Base: "record"}
	for _, c := range []struct {
		a    model.Ask
		want bool
	}{
		{model.Ask{Rev: "card", Base: "record", Carded: true}, true},
		{model.Ask{Rev: "plain", Base: "record"}, true},
		{model.Ask{Rev: "card two", Base: "record", Carded: true}, false},
		{model.Ask{Rev: "plain", Base: "record two"}, false},
	} {
		if holds(x, &c.a) != c.want {
			t.Errorf("%+v", c.a)
		}
	}
}
