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
	if p := s.snap().Plan; len(p.Dates) != 0 || len(p.Closed) != 1 || p.Closed[0].Title != "Call Dana" || p.Closed[0].When != to || time.Now().Unix()-p.Closed[0].Done > 120 {
		t.Errorf("ticked off: %+v", p)
	}
	date(`{"event":"back","id":"`+d.ID+`"}`, 200)
	if p := s.snap().Plan; len(p.Dates) != 1 || len(p.Closed) != 0 {
		t.Errorf("not back: %+v", p)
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

// An answered question stays answered when the text around it changes. A card
// that was not understood is back with any new word of it.
func TestWhatBringsAQuestionBack(t *testing.T) {
	picked := model.Answer{Rev: "1", Ask: "Go?"}
	for _, c := range []struct {
		x    model.Answer
		a    model.Ask
		want bool
	}{
		{picked, model.Ask{Rev: "1", Question: "Go?"}, true},
		{picked, model.Ask{Rev: "2", Question: "Go?"}, true},
		{picked, model.Ask{Rev: "2", Question: "Stop?"}, false},
		{model.Answer{Rev: "1"}, model.Ask{Rev: "2", Was: "1", Question: "Go?"}, true}, // kept by an older version
		{model.Answer{Rev: "1", Ask: "Go?", Kind: model.Skip}, model.Ask{Rev: "2", Question: "Go?"}, true},
		{model.Answer{Rev: "1", Ask: "Go?", Kind: model.Rewrite}, model.Ask{Rev: "1", Question: "Go?"}, true},
		{model.Answer{Rev: "1", Ask: "Go?", Kind: model.Rewrite}, model.Ask{Rev: "2", Question: "Go?"}, false},
	} {
		if holds(c.x, &c.a) != c.want {
			t.Errorf("%+v %+v", c.x, c.a)
		}
	}
}
