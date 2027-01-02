package agent

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/say"
)

// Fake is an agent with invented answers. It reads nothing but the request,
// so it shows what the protocol carries: the section, the chosen row, and the
// rows on the screen. The demo and the tests use it.
type Fake struct {
	Pause time.Duration // between two pieces of an answer
	// Apply changes the invented fleet, and reports whether it did. Without it
	// nothing changes, and the answer says so.
	Apply func(act, key, arg string) bool
}

// fakeDo is the action the fake proposes, and gets back after a yes.
type fakeDo struct {
	Act   string `json:"act"` // reset, nudge or pass
	Key   string `json:"key"`
	Title string `json:"title,omitempty"`
	Mate  string `json:"mate,omitempty"`
	Text  string `json:"text,omitempty"`
}

// Run answers one request.
func (f Fake) Run(ctx context.Context, r Request, each func(Event)) error {
	t := teller{f: f, ctx: ctx, each: each, vi: r.Lang == "vi", section: r.Section, now: time.Now()}
	if at, err := time.Parse(time.RFC3339, r.Now); err == nil {
		t.now = at
	}
	if len(r.Do) > 0 {
		var d fakeDo
		if json.Unmarshal(r.Do, &d) != nil {
			t.fail(t.in("I do not know this action.", "Tôi không biết việc này."))
			return ctx.Err()
		}
		t.do(d)
		return ctx.Err()
	}
	var screen Screen
	var chosen *Row
	again(r.Screen, &screen)
	if r.Selected != nil {
		chosen = &Row{}
		again(r.Selected, chosen)
	}
	t.answer(say.Bare(strings.ToLower(r.Question)), screen.Rows, chosen)
	return ctx.Err()
}

// again reads a value the way the command would get it.
func again(v, into any) {
	if b, err := json.Marshal(v); err == nil {
		json.Unmarshal(b, into)
	}
}

type teller struct {
	f       Fake
	ctx     context.Context
	each    func(Event)
	vi      bool
	section string
	now     time.Time
}

func (t *teller) in(en, vi string) string {
	if t.vi {
		return vi
	}
	return en
}

func (t *teller) wait() {
	if t.f.Pause > 0 {
		select {
		case <-t.ctx.Done():
		case <-time.After(t.f.Pause):
		}
	}
}

func (t *teller) send(e Event) {
	if t.ctx.Err() == nil {
		t.each(e)
	}
}

func (t *teller) looks(en, vi string) {
	t.send(Event{Type: Status, Text: t.in(en, vi)})
	t.wait()
	t.wait()
}

// says gives a text word by word, as a model does.
func (t *teller) says(en, vi string) {
	for i, w := range strings.Fields(t.in(en, vi)) {
		if i > 0 {
			w = " " + w
		}
		t.send(Event{Type: Text, Text: w})
		t.wait()
	}
}

func (t *teller) fail(s string) { t.send(Event{Type: Failed, Text: s}) }

func (t *teller) propose(sayEn, sayVi string, d fakeDo) {
	b, _ := json.Marshal(d)
	t.send(Event{Type: Action, Say: t.in(sayEn, sayVi), Do: b})
}

func has(q string, words ...string) bool {
	for _, w := range words {
		if strings.Contains(q, w) {
			return true
		}
	}
	return false
}

func quote(s string) string { return "\"" + s + "\"" }

func (t *teller) list(names []string) string {
	and := t.in(" and ", " và ")
	switch n := len(names); {
	case n == 0:
		return ""
	case n == 1:
		return names[0]
	default:
		return strings.Join(names[:n-1], ", ") + and + names[n-1]
	}
}

func (t *teller) answer(q string, rows []Row, chosen *Row) {
	// What only the first mate may do is passed on, in every section.
	if has(q, "merge", "prod", "pay ", "thanh toan", "tra tien", "gui khach", "client") {
		t.says("Only the first mate does that. Shall I pass it on?", "Việc đó chỉ first mate làm. Tôi chuyển lời nhé?")
		t.propose("Pass your words on to the first mate", "Chuyển lời của bạn cho first mate", fakeDo{Act: "pass", Text: q})
		return
	}
	switch t.section {
	case "quota":
		t.quota(q, rows, chosen)
	case "tasks", "work":
		t.tasks(q, rows, chosen)
	case "dates":
		t.dates(q, rows, chosen)
	case "team":
		t.team(q, rows)
	default:
		t.home(rows)
	}
}

func (t *teller) quota(q string, rows []Row, chosen *Row) {
	t.looks("reading the quota", "đang xem quota")
	a := chosen
	if a == nil || a.Kind != "account" {
		a = nil
		for i := range rows { // the one that runs dry first
			if r := &rows[i]; r.Left != nil && (a == nil || *r.Left < *a.Left) {
				a = r
			}
		}
	}
	if a == nil {
		t.says("No account is on the screen.", "Không có tài khoản nào trên màn hình.")
		return
	}
	if !has(q, "reset") && t.sessions(q, rows, chosen) {
		return
	}
	switch {
	case has(q, "reset") && has(q, "cho minh", "dung", "use", "giup", "spend", "ngay", "now", "for me", "reset it", "please"):
		if a.Resets == 0 {
			a = nil
			for i := range rows {
				if rows[i].Resets > 0 {
					a = &rows[i]
					break
				}
			}
		}
		if a == nil {
			t.says("There are no saved resets.", "Không còn reset đã lưu nào.")
			return
		}
		t.says(a.Title+" has "+strconv.Itoa(a.Resets)+" saved resets. One reset fills it to 100% at once.", a.Title+" còn "+strconv.Itoa(a.Resets)+" reset đã lưu. Một reset đưa nó về 100% ngay.")
		t.propose("Use 1 saved reset of "+a.Title+". You cannot undo this.", "Dùng 1 reset đã lưu của "+a.Title+". Không hoàn tác được.", fakeDo{Act: "reset", Key: a.Key, Title: a.Title})
	case has(q, "reset"):
		var with []string
		for _, r := range rows {
			if r.Resets > 0 {
				with = append(with, r.Title+" "+strconv.Itoa(r.Resets))
			}
		}
		if len(with) == 0 {
			t.says("There are no saved resets.", "Không còn reset đã lưu nào.")
			return
		}
		t.says("Saved resets: "+t.list(with)+".", "Reset đã lưu: "+t.list(with)+".")
	default: // how long it lasts: the estimate of the screen, and when it is full again
		left := "?"
		if a.Left != nil {
			left = strconv.Itoa(*a.Left)
		}
		en, vi := left+"%", left+"%"
		if of := t.limits(a); len(of) > 0 {
			en, vi = strings.Join(of, " and "), strings.Join(of, " và ")
		}
		en, vi = a.Title+" has "+en+" left", a.Title+" còn "+vi
		switch {
		case a.Estimate != "":
			en, vi = en+": "+a.Estimate, vi+": "+a.Estimate
		case a.Forecast != "":
			en, vi = en+", "+a.Forecast, vi+", "+a.Forecast
		}
		en, vi = en+".", vi+"."
		if at, err := time.Parse(time.RFC3339, a.FullAgain); err == nil && at.After(t.now) && a.Session == nil && a.Week == nil {
			when := say.In(t.in("en", "vi")).DateWord(at.Unix(), t.now.Unix(), true)
			en, vi = en+" Full again "+when+".", vi+" Đầy lại "+when+"."
		}
		if a.Resets > 0 {
			n := strconv.Itoa(a.Resets)
			en, vi = en+" Saved resets: "+n+".", vi+" Reset đã lưu: "+n+"."
		}
		t.says(en, vi)
	}
}

// sessions answers what is about the open sessions: which of them use an
// account, and which go to another one. It only names rows, the yes and the
// list of what moves are on the screen.
func (t *teller) sessions(q string, rows []Row, chosen *Row) bool {
	name := func(r *Row) string { return say.Bare(strings.ToLower(r.Title)) }
	var to *Row
	at := -1
	for i := range rows { // the account that is named last is where it goes
		if r := &rows[i]; r.Kind == "account" {
			if k := strings.LastIndex(q, name(r)); k > at {
				to, at = r, k
			}
		}
	}
	switch {
	case to == nil:
		return false
	case has(q, "mac dinh", "default"):
		t.send(Event{Type: Moves, Move: &Move{Account: to.Key, Default: true}})
		return true
	case !has(q, "chuyen", "sang ", "move", "switch"):
		if !has(q, "viec nao", "phien nao", "xai", "which") {
			return false
		}
		var with []string
		for _, r := range rows {
			if r.Kind == "session" && r.Account == to.Key {
				with = append(with, r.Title)
			}
		}
		if len(with) == 0 {
			t.says("No open session uses "+to.Title+".", "Chưa có việc nào đang mở dùng "+to.Title+".")
			return true
		}
		t.says(to.Title+" is used by "+t.list(with)+".", "Đang dùng "+to.Title+": "+t.list(with)+".")
		return true
	}
	var ids []string
	for i := range rows {
		r := &rows[i]
		if r.Kind == "session" && (has(q, "tat ca", "moi viec", "everything", "all ") || strings.Contains(q[:at], name(r)) || r.Mate != "" && strings.Contains(q[:at], strings.ToLower(r.Mate))) {
			ids = append(ids, r.Key)
		}
	}
	if ids == nil && chosen != nil && chosen.Kind == "session" {
		ids = []string{chosen.Key}
	}
	if ids == nil {
		t.says("Which work? Name it, or say \"everything\".", "Việc nào? Hãy nói tên việc, hoặc nói \"tất cả\".")
		return true
	}
	t.send(Event{Type: Moves, Move: &Move{Account: to.Key, Sessions: ids}})
	return true
}

// limits says what is left of the session and of the week, and when each is
// full again.
func (t *teller) limits(a *Row) (out []string) {
	for _, l := range []struct {
		*Limit
		en, vi string
	}{{a.Session, "of the session", "của phiên"}, {a.Week, "of the week", "của tuần"}} {
		if l.Limit == nil {
			continue
		}
		s := strconv.Itoa(l.Left) + "% " + t.in(l.en, l.vi)
		if at, err := time.Parse(time.RFC3339, l.FullAgain); err == nil && at.After(t.now) {
			s += " (" + t.in("full again ", "đầy lại ") + say.In(t.in("en", "vi")).DateWord(at.Unix(), t.now.Unix(), true) + ")"
		}
		out = append(out, s)
	}
	return out
}

func stateWords(state string, vi bool) string {
	en, v := map[string][2]string{
		Running: {"is running", "đang chạy"}, Stuck: {"is stuck", "đang kẹt"}, ForYou: {"waits for you", "đang chờ bạn"},
		Waiting: {"waits", "đang chờ"}, Planned: {"is planned", "chưa bắt đầu"}, Finished: {"is done", "đã xong"}, Idle: {"is free", "đang rảnh"},
	}[state], ""
	if v = en[1]; !vi {
		v = en[0]
	}
	return v
}

func (t *teller) tasks(q string, rows []Row, chosen *Row) {
	t.looks("reading the tasks", "đang xem các việc")
	if chosen == nil {
		var stuck []string
		for _, r := range rows {
			if r.State == Stuck {
				stuck = append(stuck, quote(r.Title))
			}
		}
		if len(stuck) == 0 {
			t.says("Nothing is stuck. Choose a row to ask about it.", "Không có việc nào kẹt. Hãy chọn một dòng để hỏi về nó.")
			return
		}
		t.says("Stuck: "+t.list(stuck)+".", "Đang kẹt: "+t.list(stuck)+".")
		return
	}
	if has(q, "nhac", "nudge", "remind", "lam tiep", "giuc", "go on") {
		if chosen.Mate == "" {
			t.says("This row has no mate to write to.", "Dòng này không có mate nào để nhắn.")
			return
		}
		t.propose("Write to "+chosen.Mate+": go on with "+quote(chosen.Title), "Nhắn "+chosen.Mate+": làm tiếp "+quote(chosen.Title),
			fakeDo{Act: "nudge", Key: chosen.Key, Title: chosen.Title, Mate: chosen.Mate})
		return
	}
	s, v := quote(chosen.Title)+" "+stateWords(chosen.State, false), quote(chosen.Title)+" "+stateWords(chosen.State, true)
	for _, more := range []string{chosen.Waits, chosen.Now} {
		if more != "" {
			s, v = s+". "+more, v+". "+more
			break
		}
	}
	t.says(strings.TrimRight(s, ".")+".", strings.TrimRight(v, ".")+".")
}

// days are the words for a day of the week, without their marks.
var days = []struct {
	day   time.Weekday
	words []string
}{
	{time.Monday, []string{"thu 2", "thu hai", "monday"}}, {time.Tuesday, []string{"thu 3", "thu ba", "tuesday"}},
	{time.Wednesday, []string{"thu 4", "thu tu", "wednesday"}}, {time.Thursday, []string{"thu 5", "thu nam", "thursday"}},
	{time.Friday, []string{"thu 6", "thu sau", "friday"}}, {time.Saturday, []string{"thu 7", "thu bay", "saturday"}},
	{time.Sunday, []string{"chu nhat", "sunday"}},
}

func (t *teller) dates(q string, rows []Row, chosen *Row) {
	t.looks("reading the dates", "đang xem lịch")
	if !has(q, "doi", "move", "chuyen", "sang ", " to ") {
		n := strconv.Itoa(len(rows))
		t.says(n+" dates are on the list. Choose one and say where it goes.", "Lịch có "+n+" hẹn. Hãy chọn một dòng, rồi nói dời sang ngày nào.")
		return
	}
	if chosen == nil {
		t.says("First choose a row.", "Hãy chọn một dòng trước.")
		return
	}
	for _, d := range days {
		if !has(q, d.words...) {
			continue
		}
		name := say.In(t.in("en", "vi")).Weekday(nextDay(t.now, d.day).Unix())
		if t.f.Apply == nil || !t.f.Apply("move", chosen.Key, strconv.Itoa(int(d.day))) {
			t.says("I would move "+quote(chosen.Title)+" to "+name+". This agent is only an example, so nothing changed.",
				"Tôi sẽ dời "+quote(chosen.Title)+" sang "+name+". Đây chỉ là trợ lý mẫu nên chưa có gì đổi.")
			return
		}
		t.says("Moved "+quote(chosen.Title)+" to "+name+".", "Đã dời "+quote(chosen.Title)+" sang "+name+".")
		t.send(Event{Type: Refresh, Section: "dates", Mark: chosen.Key})
		return
	}
	t.says("Which day? Say it like: to Friday.", "Sang ngày nào? Ví dụ: sang thứ 6.")
}

// nextDay is the next day with this name, never today.
func nextDay(now time.Time, day time.Weekday) time.Time {
	by := (int(day) - int(now.Weekday()) + 7) % 7
	if by == 0 {
		by = 7
	}
	return now.AddDate(0, 0, by)
}

func (t *teller) team(q string, rows []Row) {
	t.looks("reading the team", "đang xem đội")
	if has(q, "don ", "clear") {
		t.clears(q, rows)
		return
	}
	var free, busy []string
	for _, r := range rows {
		if r.Kind != "mate" {
			continue
		}
		if r.State == Running {
			busy = append(busy, r.Title)
		} else if r.State != Stuck {
			free = append(free, r.Title)
		}
	}
	if has(q, "dang lam", "busy", "working", "ban") && !has(q, "ranh", "free") {
		if len(busy) == 0 {
			t.says("Nobody is working now.", "Không ai đang làm việc.")
			return
		}
		t.says("Working now: "+t.list(busy)+".", "Đang làm: "+t.list(busy)+".")
		return
	}
	if len(free) == 0 {
		t.says("Nobody is free now.", "Không ai rảnh lúc này.")
		return
	}
	t.says("Free now: "+t.list(free)+".", "Đang rảnh: "+t.list(free)+".")
}

// clears answers what can be cleared, or names it so that it is cleared after
// a yes: of the mates that are named, else all there is.
func (t *teller) clears(q string, rows []Row) {
	named := false
	for _, r := range rows {
		named = named || r.Kind == "mate" && strings.Contains(q, strings.ToLower(r.Title))
	}
	var keys, titles []string
	for _, r := range rows {
		if r.Clearable && (!named || strings.Contains(q, strings.ToLower(r.Mate))) {
			keys, titles = append(keys, r.Key), append(titles, quote(r.Title))
		}
	}
	switch {
	case len(keys) == 0:
		t.says("Nothing there is safe to clear yet.", "Chưa có việc nào dọn được ở đó.")
	case has(q, "nao", "which"):
		t.says("Safe to clear: "+t.list(titles)+".", "Dọn được: "+t.list(titles)+".")
	default:
		t.send(Event{Type: Clears, Tasks: keys})
	}
}

func (t *teller) home(rows []Row) {
	t.looks("reading what is open", "đang xem những gì đang mở")
	n := 0
	first := ""
	for _, r := range rows {
		if r.State == ForYou {
			if n++; first == "" {
				first = r.Title
			}
		}
	}
	if n == 0 {
		t.says("Nothing waits for you.", "Không có gì chờ bạn.")
		return
	}
	c := strconv.Itoa(n)
	t.says(c+" wait for you. The first: "+quote(first)+".", c+" việc chờ bạn. Việc đầu tiên: "+quote(first)+".")
}

// do runs an action the person said yes to.
func (t *teller) do(d fakeDo) {
	if d.Act != "reset" && d.Act != "nudge" && d.Act != "pass" { // only what it proposed itself
		t.fail(t.in("I do not know this action.", "Tôi không biết việc này."))
		return
	}
	changed := t.f.Apply != nil && t.f.Apply(d.Act, d.Key, "")
	example := t.in(" This agent is only an example, so nothing changed.", " Đây chỉ là trợ lý mẫu nên chưa có gì đổi.")
	if changed {
		example = ""
	}
	switch d.Act {
	case "reset":
		t.looks("using the saved reset", "đang dùng reset đã lưu")
		t.says("Done: "+d.Title+" is full again."+example, "Xong: "+d.Title+" đã đầy lại."+example)
		t.send(Event{Type: Refresh, Section: "quota", Mark: d.Key})
	case "nudge":
		t.looks("writing to "+d.Mate, "đang nhắn "+d.Mate)
		t.says("Sent to "+d.Mate+"."+example, "Đã nhắn "+d.Mate+"."+example)
		t.send(Event{Type: Refresh, Section: "tasks", Mark: d.Key})
	case "pass":
		t.says("Passed on to the first mate."+example, "Đã chuyển lời cho first mate."+example)
	}
}
