package source

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
)

const (
	maxEvents     = 2000
	maxEventTitle = 200
	maxEventDays  = 366 // no event is shown on more days than this
)

// Calendar runs the calendar command and returns the events it prints, in
// their order. The command gets the days that are asked for as one JSON object
// on its input, {"from":…,"to":…}, and it only reads.
func Calendar(ctx context.Context, argv []string, from, to time.Time, timeout time.Duration) ([]model.Event, error) {
	in, err := json.Marshal(map[string]string{"from": from.Format(time.RFC3339), "to": to.Format(time.RFC3339)})
	if err != nil {
		return nil, err
	}
	b, err := Run(ctx, argv, string(in), timeout, 0)
	if err != nil {
		return nil, err
	}
	var got struct {
		Events []struct {
			Title, Start, End, Calendar string
			AllDay                      bool `json:"all_day"`
		} `json:"events"`
	}
	if json.Unmarshal(b, &got) != nil || got.Events == nil {
		return nil, errors.New("answer is not readable: " + strconv.Quote(string(b[:min(len(b), 60)])))
	}
	loc := from.Location()
	out := []model.Event{}
	for _, x := range got.Events[:min(len(got.Events), maxEvents)] {
		e := model.Event{Title: cell.Cut(cell.Clean(x.Title), maxEventTitle), Calendar: cell.Cut(cell.Clean(x.Calendar), 40), AllDay: x.AllDay}
		start, day, ok := eventTime(x.Start, loc)
		if !ok || e.Title == "" {
			continue // a line that is not sound is left out
		}
		end, _, ok := eventTime(x.End, loc)
		if !ok {
			end = start
		}
		if e.AllDay = e.AllDay || day; e.AllDay { // a whole day has no zone: it is the day as it was written
			start, end = midnight(start, loc), midnight(end, loc)
		}
		if end.Before(start) {
			end = start
		}
		if last := start.AddDate(0, 0, maxEventDays); end.After(last) {
			end = last
		}
		if !start.Before(to) || end.Before(from) {
			continue // the command answered more than it was asked for
		}
		e.Start, e.End = start.Unix(), end.Unix()
		out = append(out, e)
	}
	slices.SortStableFunc(out, func(x, y model.Event) int {
		switch {
		case x.Start != y.Start:
			return int(x.Start - y.Start)
		case x.AllDay != y.AllDay && x.AllDay:
			return -1
		case x.AllDay != y.AllDay:
			return 1
		}
		return 0
	})
	return out, nil
}

// eventTime reads a time of an event: with its zone, as a local time, or as a
// day only.
func eventTime(s string, loc *time.Location) (at time.Time, day, ok bool) {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, false, true
	}
	for _, form := range []string{"2006-01-02T15:04:05", "2006-01-02T15:04"} {
		if t, err := time.ParseInLocation(form, s, loc); err == nil {
			return t, false, true
		}
	}
	if t, err := time.ParseInLocation("2006-01-02", s, loc); err == nil {
		return t, true, true
	}
	return time.Time{}, false, false
}

// midnight is the start of the day t was written with, here.
func midnight(t time.Time, loc *time.Location) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, loc)
}
