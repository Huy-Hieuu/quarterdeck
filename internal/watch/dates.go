package watch

import (
	"strings"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/plan"
	"github.com/Huy-Hieuu/quarterdeck/internal/server"
)

const (
	interruptBefore = 2 * time.Hour // a decision that is due this soon rings
	interruptFor    = 12 * time.Second
	dueBefore       = 15 * 60 // seconds before a date with a time its card opens
	dueHour         = 9       // the hour at which a date without one is due
)

// remind turns the dates of the person whose time has come into cards. Such a
// card is only here: what is chosen on it changes the date and goes to nobody.
func (u *ui) remind() {
	if u.snap == nil {
		return
	}
	u.dated = nil // days change at midnight
	was, had := u.due, u.dueDate
	u.due, u.dueDate = nil, map[*model.Ask]*model.Date{}
	now, w := u.now(), u.words
	list := u.dates()
	for i := range list {
		d := &list[i]
		if d.When == 0 || !d.Yours || d.Tentative {
			continue
		}
		from := d.When - dueBefore
		if !d.Timed {
			from = time.Unix(d.When, 0).Add(dueHour * time.Hour).Unix()
		}
		if now.Unix() < from {
			continue
		}
		id := "date/" + d.ID + "/" + num(int(d.When))
		var a *model.Ask
		for _, b := range was { // the same card as before, so that it does not move
			if b.ID == id && had[b].Title == d.Title {
				a = b
			}
		}
		if a == nil {
			at := func(t int64) string { return w.DateWord(t, now.Unix(), d.Timed) }
			hour := time.Unix(d.When, 0).Add(time.Hour)
			if hour.Before(now) {
				hour = now.Add(time.Hour)
			}
			a = &model.Ask{ID: id, Rev: id, Question: d.Title, Name: w.T("dates"), Options: []model.Option{
				{Label: capital(w.T("done")), Detail: w.T("dueDone")},
				{Label: w.T("dueHour"), Detail: w.T("againAt", "t", w.When(hour.Unix(), now.Unix(), false))},
				{Label: w.T("dueDay"), Detail: w.T("againAt", "t", at(u.tomorrow(d).Unix()))}}}
			var words []string
			if d.Raw != "" {
				words = append(words, w.T("youWrote", "w", d.Raw))
			}
			if d.Who != "" {
				words = append(words, w.T("with", "n", d.Who))
			}
			if d.Prep != "" {
				words = append(words, w.T("prep")+": "+d.Prep+".")
			}
			if d.Act != "" {
				words = append(words, d.Act)
			}
			a.What = strings.Join(words, " ")
		}
		u.due = append(u.due, a)
		u.dueDate[a] = d
	}
	if u.known != nil {
		u.arrived(false)
	}
	u.interrupt()
}

// interrupt rings once for the two things that may not wait to be found: what
// is broken now, and a decision that is due within two hours. The open card
// stays open.
func (u *ui) interrupt() {
	first := u.rung == nil
	if first { // it is on the screen that just opened
		u.rung = map[string]bool{}
	}
	now := u.now()
	for _, a := range u.open() {
		by := time.Duration(a.Due-now.Unix()) * time.Second
		if u.rung[a.Rev] || !a.Urgent && (a.Unread || by <= 0 || by > interruptBefore) {
			continue
		}
		if u.rung[a.Rev] = true; first {
			continue
		}
		u.bell = true
		if a.Urgent {
			u.warn(u.words.T("brokeNow", "n", a.Question), interruptFor)
		} else {
			u.say(u.words.T("decideBy", "t", u.words.When(a.Due, now.Unix(), false), "n", a.Question), interruptFor)
		}
	}
}

func (u *ui) tomorrow(d *model.Date) time.Time {
	now, t := u.now(), time.Unix(d.When, 0)
	return time.Date(now.Year(), now.Month(), now.Day()+1, t.Hour(), t.Minute(), 0, 0, time.Local)
}

// dueOf returns the date behind a card, nil for a decision of an agent.
func (u *ui) dueOf(a *model.Ask) *model.Date {
	if a == u.gone && a != nil {
		for b, d := range u.dueDate {
			if b.ID == a.ID {
				return d
			}
		}
	}
	return u.dueDate[a]
}

func (u *ui) chooseDue(a *model.Ask, i int) {
	d := *u.dueOf(a)
	u.hold(a.ID, i)
	switch i {
	case 0:
		u.changeDate(a, d, map[string]any{"event": "done"}, u.words.T("dateDone"))
	case 1:
		to := time.Unix(d.When, 0).Add(time.Hour)
		if to.Before(u.now()) {
			to = u.now().Add(time.Hour)
		}
		u.changeDate(a, d, map[string]any{"event": "move", "until": to.Unix()}, u.words.T("dateMoved"))
	default:
		u.changeDate(a, d, map[string]any{"event": "move", "until": u.tomorrow(&d).Unix()}, u.words.T("dateMoved"))
	}
}

// moveDue reads another day from the field of such a card.
func (u *ui) moveDue(a *model.Ask, text string) {
	l := plan.Parse(text, u.now(), u.words.Lang)
	if l.When.IsZero() || l.When.Before(u.now()) {
		u.warn(u.words.T("noDayYet"), toastFor)
		return
	}
	d := *u.dueOf(a)
	u.stopTyping()
	u.hold(a.ID, -1)
	u.changeDate(a, d, map[string]any{"event": "move", "until": l.When.Unix()}, u.words.T("dateMoved"))
}

// changeDate does something with a date. a is its card, or nil on the page.
func (u *ui) changeDate(a *model.Ask, d model.Date, body map[string]any, what string) {
	if u.busy {
		return
	}
	body["id"] = d.ID
	u.send("dates", body, nil, func(status int) {
		if status != 200 {
			u.held = ""
			u.problem("net")
			return
		}
		r := &receipt{what: what, text: d.Title, back: func() { u.restoreDate(d) }}
		if a != nil {
			u.close(a, r)
			u.settled[a.ID] = true
			return
		}
		u.sel, u.done = -1, r
		u.play(undoing, d.ID)
	})
}

// restoreDate makes a date what it was.
func (u *ui) restoreDate(d model.Date) {
	body := map[string]any{"id": d.ID, "event": "back"}
	u.send("dates", body, nil, func(status int) {
		if status != 200 {
			u.warn(u.words.T("tooLate"), toastFor)
			return
		}
		u.backTo("")
	})
}

func (u *ui) endDate(id string) {
	for _, d := range u.dates() {
		if d.ID == id && d.From != "quota" {
			u.changeDate(nil, d, map[string]any{"event": "done"}, u.words.T("dateDone"))
			return
		}
	}
}

// writeDate opens the one line for a date: a new one, or d to change it.
func (u *ui) writeDate(d *model.Date) {
	if u.snap == nil {
		return
	}
	var keep *model.Date
	text, sel := "", -1
	if d != nil {
		c := *d
		keep, text, sel = &c, c.Raw, u.sel
		if text == "" {
			text = c.Title + " " + u.dateText(&c)
		}
	}
	if u.view != "dates" {
		u.show("dates")
	}
	if u.typing != "" {
		u.stopTyping()
	}
	u.sel, u.typing, u.editDate, u.field = sel, "date", keep, newField(strings.TrimSpace(text))
}

// dateText writes the day of a date so that the line can be read again.
func (u *ui) dateText(d *model.Date) string {
	switch {
	case d.When == 0:
		return ""
	case d.Timed:
		return time.Unix(d.When, 0).Format("2/1 15:04")
	}
	return time.Unix(d.When, 0).Format("2/1")
}

func (u *ui) saveDate(text string) {
	if u.busy {
		return
	}
	old := u.editDate
	body, what := map[string]any{"raw": text}, u.words.T("dateAdded")
	if old != nil {
		body["event"], body["id"], what = "edit", old.ID, u.words.T("dateEdited")
	}
	u.stopTyping()
	var got model.Date
	u.send("dates", body, &got, func(status int) {
		if status != 200 {
			u.problem("net")
			u.typing, u.editDate, u.field = "date", old, newField(text)
			return
		}
		title := got.Title
		if old != nil {
			title = plan.Parse(text, u.now(), u.words.Lang).Title
		}
		r := &receipt{what: what, text: title}
		if old == nil {
			r.back = func() {
				u.send("dates", map[string]any{"id": got.ID, "event": "gone"}, nil, func(int) { u.backTo("") })
			}
		} else {
			r.back = func() { u.restoreDate(*old) }
		}
		u.done, u.sel = r, -1
		for i, d := range u.dates() {
			if d.ID == got.ID {
				u.sel = i
			}
		}
		u.play(undoing, got.ID)
		u.play(arriving, got.ID)
	})
}

// morning is when a decision that was put off to tomorrow comes back.
func (u *ui) morning() time.Time {
	now := u.now()
	day := now.Day() + 1
	if now.Hour() < 5 { // the night belongs to the day before
		day--
	}
	return time.Date(now.Year(), now.Month(), day, 8, 0, 0, 0, time.Local)
}

// away puts a decision off. It is a mark of the server, so the web page agrees.
// pressed is the choice on the card that did it.
func (u *ui) away(a *model.Ask, i, pressed int) {
	until := []int64{u.morning().Unix(), u.now().AddDate(0, 0, 7).Unix(), -1}[i]
	if server.Stays(a, until) {
		u.say(u.words.T("tooSoon"), toastFor)
		return
	}
	key, id := server.LaterKey(a.Rev), a.ID
	u.hold(id, pressed)
	what, label := u.words.T("dismiss"), u.inSmall(u.putOffs()[i].Label)
	if a.Unread && i == 2 { // it never comes back by itself: it is read
		what, label = u.words.T("didRead"), a.Question
	}
	u.send("mark", map[string]any{"key": key, "until": until}, nil, func(status int) {
		if status != 204 {
			u.held = ""
			u.problem("net")
			return
		}
		now := u.find(id)
		if now == nil {
			now = a
		}
		u.close(now, &receipt{what: what, text: label, back: func() {
			u.send("mark", map[string]any{"key": key, "until": 0}, nil, func(int) {
				delete(u.answered, id)
				u.backTo(id)
			})
		}})
		u.answered[id] = u.now().Unix()
	})
}
