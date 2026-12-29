package source

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestCalendar(t *testing.T) {
	sh := func(script string) []string { return []string{"/bin/sh", "-c", script} }
	loc := time.FixedZone("here", 7*3600)
	from, to := time.Date(2028, 2, 1, 0, 0, 0, 0, loc), time.Date(2028, 4, 1, 0, 0, 0, 0, loc)
	list, err := Calendar(context.Background(), sh(`cat >/dev/null; cat <<'E'
{"events":[
 {"title":"Trip","start":"2028-02-28","end":"2028-03-01","all_day":true,"calendar":"Home"},
 {"title":"Late call\u001b[31m","start":"2028-02-29T18:30:00Z","end":"2028-02-29T19:00:00Z","calendar":"Work"},
 {"title":"Lunch","start":"2028-02-29T12:00","end":"2028-02-29T13:00"},
 {"title":"Day by its date only","start":"2028-03-05"},
 {"title":"Backwards","start":"2028-03-06T10:00","end":"2028-03-06T09:00"},
 {"title":"Whole day with a zone","start":"2028-03-07T00:00:00+02:00","all_day":true},
 {"title":"","start":"2028-03-08"},{"title":"No start"},{"title":"Bad start","start":"soon"},
 {"title":"Last year","start":"2027-03-08"},{"title":"Too far","start":"2028-04-01"}]}
E`), from, to, 5*time.Second)
	if err != nil || len(list) != 6 {
		t.Fatalf("%v %+v", err, list)
	}
	at := func(y int, m time.Month, d, h, min int) int64 { return time.Date(y, m, d, h, min, 0, 0, loc).Unix() }
	for i, want := range []struct {
		title      string
		start, end int64
		all        bool
	}{
		{"Trip", at(2028, 2, 28, 0, 0), at(2028, 3, 1, 0, 0), true}, // over the leap day, the last day is in it
		{"Lunch", at(2028, 2, 29, 12, 0), at(2028, 2, 29, 13, 0), false},
		{"Late call", at(2028, 3, 1, 1, 30), at(2028, 3, 1, 2, 0), false}, // another zone: here it is the next day
		{"Day by its date only", at(2028, 3, 5, 0, 0), at(2028, 3, 5, 0, 0), true},
		{"Backwards", at(2028, 3, 6, 10, 0), at(2028, 3, 6, 10, 0), false},
		{"Whole day with a zone", at(2028, 3, 7, 0, 0), at(2028, 3, 7, 0, 0), true}, // the day as it was written
	} {
		if e := list[i]; e.Title != want.title || e.Start != want.start || e.End != want.end || e.AllDay != want.all {
			t.Errorf("%d: %+v", i, e)
		}
	}
	if list[0].Calendar != "Home" {
		t.Error(list[0].Calendar)
	}
	// The command hears which days are asked for, and it has a time limit.
	_, err = Calendar(context.Background(), sh(`read x; echo "$x" >&2; exit 1`), from, to, 5*time.Second)
	if err == nil || err.Error() != `exit status 1: {"from":"2028-02-01T00:00:00+07:00","to":"2028-04-01T00:00:00+07:00"}` {
		t.Errorf("%v", err)
	}
	if _, err = Calendar(context.Background(), sh(`sleep 5`), from, to, 200*time.Millisecond); !errors.Is(err, ErrTimeout) {
		t.Errorf("%v", err)
	}
	if _, err = Calendar(context.Background(), sh(`echo '{"evnts":[]}'`), from, to, 5*time.Second); err == nil {
		t.Error("an answer without events was taken")
	}
	if list, err = Calendar(context.Background(), sh(`echo '{"events":[]}'`), from, to, 5*time.Second); err != nil || list == nil {
		t.Errorf("an empty calendar: %v %v", list, err)
	}
}
