// Package demo is an invented fleet. Its raw records go through the same rules
// as real ones, so the demo shows what the program does, not a drawing of it.
package demo

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/config"
	"github.com/Huy-Hieuu/quarterdeck/internal/deck"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/plan"
	"github.com/Huy-Hieuu/quarterdeck/internal/source"
	"github.com/Huy-Hieuu/quarterdeck/internal/words"
)

// Fleet is the invented feed. It answers questions too.
type Fleet struct {
	cfg *config.Config

	mu    sync.Mutex
	mode  string // normal, away, calm
	extra map[string]time.Time
	said  map[string]answer       // to a message, by its id
	moved map[string]time.Weekday // dates the invented agent moved, by their id
	reset map[string]int          // saved resets it used, by account

	choice   chosen
	before   []chosen       // for undo
	uses     map[string]use // sessions that were moved, by their folder
	switched bool
	on       map[string]string // the presets that were picked, by session
	asked    time.Time         // when the screen first knew of the last switch
	changed  func()
	signing  *signing             // the invented login that was started last
	signed   map[string]time.Time // the accounts that were logged in to again, and when
	cleared  map[string]time.Time // the tasks a mate was asked to clear, and when
	born     time.Time            // the first picture: what was said to the person does not get younger
}

// answer is what the owner of a decision says, and when.
type answer struct {
	model.Turn
	at time.Time
}

// New makes a demo and fills in the parts of cfg it shows.
func New(cfg *config.Config) *Fleet {
	cfg.Names = map[string]string{"move-backups": "Backups", "store-beta": "Store beta", "photo-import": "Photos", "old-databases": "Old test databases", "norling-start": "Norling kickoff", "refunds": "Refunds"}
	cfg.Projects = map[string]string{"dana-cakes": "Dana Cakes", "shop": "Corner Shop", "shop-app": "Shop App", "storage": "Storage", "notes": "Newsletter"}
	cfg.Repeats = []config.Repeat{
		{Name: "Registry down", Words: []string{"registry"}, Why: "every build uses the same mirror", Fix: "pay for a second mirror", State: model.You},
		{Name: "Flaky login test", Words: []string{"login test"}, Why: "the clock of the test is wrong", Fix: "rewrite the test", State: model.Run},
		{Name: "Disk full", Words: []string{"disk is full"}, Fix: "asked the hosting team", State: model.Wait},
	}
	cfg.TrustedLinkHosts = []string{"git.example.com", "example.com"}
	cfg.Daily, cfg.Weekly = "20:00", "Fri 16:00"
	return &Fleet{cfg: cfg, mode: "normal", extra: map[string]time.Time{}, moved: map[string]time.Weekday{}, reset: map[string]int{}, choice: begin(), uses: map[string]use{}}
}

// Apply does what the invented agent was told to do, and reports whether
// anything changed: it moves a date to a day of the week, or uses a saved
// reset. A word to a mate goes nowhere, and counts as sent.
func (f *Fleet) Apply(act, key, arg string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch act {
	case "move":
		day, err := strconv.Atoi(arg)
		if err != nil || day < 0 || day > 6 {
			return false
		}
		f.moved[key] = time.Weekday(day)
	case "reset":
		f.reset[key]++
	case "nudge", "pass":
	default:
		return false
	}
	return true
}

// Start has nothing to read. A switch calls changed when a session took it.
func (f *Fleet) Start(_ context.Context, changed func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.changed = changed
}

// Play switches the situation, or lets one thing happen.
func (f *Fleet) Play(event string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch event {
	case "normal", "away", "calm":
		f.mode = event
		clear(f.extra)
	case "outage", "question", "finished":
		f.mode = "normal"
		clear(f.extra)
		f.extra[event] = time.Now()
	default:
		return false
	}
	return true
}

// Snapshot builds the picture for now.
func (f *Fleet) Snapshot(now time.Time) *model.Snapshot {
	f.mu.Lock()
	if f.born.IsZero() {
		f.born = now
	}
	mode, extra, born := f.mode, f.extra, f.born
	outage, question, finished := !extra["outage"].IsZero(), !extra["question"].IsZero(), !extra["finished"].IsZero()
	moved, reset := maps.Clone(f.moved), maps.Clone(f.reset)
	sessions, choices := f.sessions(now)
	crew := f.crew(now)
	f.mu.Unlock()

	n := now.Unix()
	clock := func(days, h, m int) time.Time {
		return time.Date(now.Year(), now.Month(), now.Day()+days, h, m, 0, 0, now.Location())
	}
	iso := func(t time.Time) string { return t.UTC().Format("2006-01-02T15:04Z") }
	line := func(ago int, verb, tags, text string) words.Line {
		l, ok := words.Parse(fmt.Sprintf("%s %s [at=%d]: %s", verb, tags, n-int64(ago)*60, text))
		if !ok {
			panic("demo: bad line " + text)
		}
		return l
	}
	busy := source.Busy{Known: true, On: true, At: n}
	idle := source.Busy{Known: true, At: n}

	first := &source.Home{Name: "first mate", Tasks: []*source.Task{
		{ID: "price-page", Title: "Price page", Section: "done", Lines: []words.Line{
			line(296, "working", "", "Writing the price page."),
			line(251, "working", "", "Checking every link on the price page."),
			line(214, "done", "", "The price page is checked and online."),
		}},
		{ID: "offer-dana", Title: "Offer for Dana", Repo: "dana-cakes", Purpose: "Dana can say yes or no before the weekend", Section: "flight", Busy: idle, Lines: []words.Line{
			line(171, "working", "", "Reading the call notes for the offer."),
			line(133, "working", "", "Writing the offer, two pages."),
			line(98, "working", "", "Checking the dates in the offer."),
			line(63, "paused", "[wait=review]", "The two-page offer is ready for review."),
		}},
		{ID: "release-notes", Title: "Release notes", Purpose: "Say in plain words what changed this week", Section: "flight", Busy: busy, Lines: []words.Line{
			line(56, "working", "", "Writing the release notes from 23 merged changes."),
			line(11, "working", "", "Writing the last section of the release notes."),
		}},
		{ID: "norling-start", Title: "Kickoff with Norling", Purpose: "Agree on the goals of the first month", Section: "flight", Busy: idle, Lines: []words.Line{
			line(410, "paused", "[wait=time]", "Kickoff call booked, the questions are ready until "+iso(clock(2, 15, 0))),
		}},
	}}
	shop := &source.Home{Name: "shop-api", Mate: true, Path: "", Busy: busy,
		Report: append(week(now, 88, 71, 9, 5, 3, 0),
			line(352, "working", "", "Removing unused endpoints."),
			line(326, "done", "", "Unused endpoints are gone."),
			line(311, "working", "", "Reading the slow request log."),
			line(287, "done", "", "The slow requests are listed.")),
		Tasks: []*source.Task{
			{ID: "order-search", Title: "Order search", Repo: "shop", Purpose: "Find an old order in one second", Section: "flight", Busy: busy, Lines: []words.Line{
				line(274, "working", "", "Building the search index."),
				line(207, "blocked", "", "The package registry is down, no build starts."),
				line(122, "working", "", "Builds run again. Testing the search with one million orders."),
				line(84, "working", "", "Testing names with accents."),
				line(45, "working", "", "Testing orders that were cancelled."),
				line(8, "working", "", "Fixing one result in the wrong order; every other test passes https://git.example.com/shop/pull/214"),
			}},
			{ID: "order-index", Title: "Order search: smaller index", Section: "done", Lines: []words.Line{
				line(91, "done", "", "The search index takes half the space."),
			}},
			{ID: "refunds", Title: "Refunds on staging", Purpose: "Pay back an order without a phone call", Section: "flight", Busy: idle, Lines: []words.Line{
				line(103, "blocked", "[wait=bank]", "The bank has not opened its refund sandbox."),
			}},
		}}
	data := &source.Home{Name: "data", Mate: true, Path: "", Busy: idle,
		Report: week(now, 23, 12, 2, 1, 0, 1),
		Tasks: []*source.Task{
			{ID: "invoice-export", Title: "Invoice export", Purpose: "The accountant gets one file a month", Section: "flight", Busy: idle, Lines: []words.Line{
				line(262, "working", "", "Writing the export of the invoices."),
				line(219, "blocked", "", "The package registry is down, the build stops."),
				line(121, "working", "", "Comparing the export with the invoices of May."),
				line(72, "paused", "[wait=test-window]", "The tax office opens its test system from 07:30 to 08:30 https://git.example.com/data/pull/88 until "+iso(clock(1, 7, 30))),
			}},
			{ID: "move-backups", Title: "Move the backups", Repo: "storage", Purpose: "Half the cost, and a restore that is tested", Section: "flight", Lines: []words.Line{
				line(130, "done", "", "The first full copy is in the new storage and a restore works."),
			}},
		}}
	mobile := &source.Home{Name: "mobile", Mate: true, Path: "", Busy: idle,
		Report: week(now, 64, 52, 4, 1, 2, 0),
		Tasks: []*source.Task{
			{ID: "store-beta", Title: "Send the beta to the app store", Repo: "shop-app", Purpose: "Fifty testers use the app before the launch", Section: "flight", Busy: idle, Lines: []words.Line{
				line(338, "working", "", "Testing the beta on six phones."),
				line(292, "working", "", "Fixing the dark icons."),
				line(243, "working", "", "Taking the store screenshots."),
				line(141, "paused", "[wait=captain]", "The upload on the store needs your own account."),
			}},
		}}
	laptop := &source.Home{Name: "laptop-2", Mate: true, Path: "", Busy: idle,
		Report: append(week(now, 57, 38, 12, 3, 2, 6),
			line(66, "done", "[key=child-outcome-photo-import-done]", "All 600 photos have the right size.")),
		Tasks: []*source.Task{
			{ID: "photo-import", Title: "Import the product photos", Purpose: "600 products with a photo and a short text", Section: "flight", Busy: idle, Lines: []words.Line{
				line(196, "working", "", "Cutting 600 photos to one size."),
				line(139, "working", "", "Matching the photos with the products."),
				line(58, "paused", "[wait=client]", "Nine photos have no product, the list is with the client."),
			}},
		}}

	if mode == "calm" {
		mobile.Tasks[0].Lines[3] = line(141, "paused", "[wait=time]", "The upload on the store is planned until "+iso(clock(1, 9, 30)))
	} else {
		// What agents write to each other asks the person nothing, and is no card.
		shop.Report = append(shop.Report, line(82, "needs-decision", "[key=index-order]", "The index job answered A, mark only."),
			line(47, "needs-decision", "[key=slow-page]", "Proven: the slow page came from the old search."))
		data.Report = append(data.Report, line(125, "needs-decision", "[key=copy-count]", "Waits for the second full copy, then it goes on alone."))
		hold := func(h *source.Home, id, title, repo string, ago int, record string) {
			for _, t := range h.Tasks {
				if t.ID == id {
					t.Hold, t.HoldKind, t.HoldSet = record, "captain", n-int64(ago)*60
					return
				}
			}
			h.Tasks = append(h.Tasks, &source.Task{ID: id, Title: title, Repo: repo, Section: "queued", Hold: record, HoldKind: "captain", HoldSet: n - int64(ago)*60})
		}
		hold(first, "offer-dana", "", "", 35, "QUESTION: Send the offer to Dana? ABOUT: Dana runs three bakeries and wants an order page for her cakes. She decides before the weekend. "+
			"RECOMMEND: Send, the dates still fit. ANSWER: 'send' ($1,900, four weeks, a two-page PDF), 'move the start to' and a date (the PDF is updated first, then you see it again) or 'read it first' (opens the PDF, nothing is sent). "+
			"MINUTES: 1 DUE: "+clock(2, 12, 0).Format("2006-01-02")+" LINK: https://example.com/offer-dana")
		hold(data, "move-backups", "", "", 19*60, "QUESTION: Switch the backups to the new storage on PROD? ABOUT: Every night a copy of all data is saved. The new storage costs half, and a full restore from it worked. "+
			"RECOMMEND: Switch, the restore took 12 minutes. ANSWER: 'switch' (starts tonight, the old copies stay for 30 days) or 'not now' (both run side by side, asked again in a week). "+
			"MINUTES: 1 LINK: https://git.example.com/data/pull/91")
		hold(shop, "order-search", "", "", 95, "QUESTION: Who gets the new order search first? ABOUT: The search is ready behind a switch. The old one stays for everybody else. "+
			"RECOMMEND: Staff, they search all day. ANSWER: 'staff' (eleven people, from today), 'a share of customers' and a number (in percent, chosen at random) or 'everyone' (the old search is switched off). "+
			"MINUTES: 2 LINK: https://example.com/order-search")
		hold(mobile, "store-beta", "", "", 3*24*60, "QUESTION: When will you upload the beta to the store? ABOUT: The app is tested and the store page is written. The upload needs a login with your account. "+
			"RECOMMEND: Tomorrow morning, the review takes a day. ANSWER: 'now' (opens the guide, the first step is the login), 'tomorrow morning' (asked again after 09:00) or 'later' (the mobile agent stays idle). "+
			"MINUTES: 10 LINK: https://example.com/store-guide")
		hold(data, "old-databases", "Delete old test databases", "storage", 44*60, "QUESTION: Delete three old test databases? ABOUT: Nobody has opened them since spring, and they fill a third of the disk. "+
			"RECOMMEND: Delete, a last copy is saved. ANSWER: 'delete' (frees 40 GB, the copy stays for a month) or 'show me first' (opens the list with the last use of each). MINUTES: 1")
	}
	if question {
		first.Tasks = append(first.Tasks, &source.Task{ID: "publish-notes", Title: "Publish the notes", Repo: "notes", Section: "queued", HoldKind: "captain", HoldSet: extra["question"].Unix(),
			Hold: "QUESTION: Publish the release notes today? ABOUT: The notes for this week are written and list six changes. RECOMMEND: Today, two clients asked for them. " +
				"ANSWER: 'today' (they go out at 09:00) or 'monday' (together with the next release). MINUTES: 1"})
	}
	if outage {
		at := extra["outage"].Unix()
		ago := int(max(n-at, 0)/60) + 1
		for _, h := range []*source.Home{shop, data} {
			t := h.Tasks[0]
			h.Busy, t.Busy = idle, idle
			t.Lines = append(t.Lines, line(ago, "blocked", "", "The package registry is down, no build starts."))
		}
	}
	if finished {
		first.Tasks = append(first.Tasks, &source.Task{ID: "opening-hours", Title: "Opening hours", Section: "done",
			Lines: []words.Line{line(0, "done", "", "The holiday opening hours are online.")}})
	}

	dates := upcoming(now, f.cfg.Lang, mode != "calm")
	for i := range dates.Dates {
		d := &dates.Dates[i]
		if day, ok := moved[d.ID]; ok { // the next day with that name, at the same hour
			by, was := (int(day)-int(now.Weekday())+7)%7, time.Unix(d.When, 0).In(now.Location())
			if by == 0 {
				by = 7
			}
			d.When = clock(by, was.Hour(), was.Minute()).Unix()
		}
	}
	plan.Sort(dates.Dates)
	limit := func(left int, refill time.Time) *model.Limit {
		l := &model.Limit{Left: left}
		if left < 100 {
			l.Refill = refill.Unix()
		}
		return l
	}
	accounts := []model.Account{
		{Name: "studio", Known: true, Resets: 2, Expiring: 1, Expires: now.Add(16*time.Hour).Truncate(time.Hour).Unix() - 60, Session: limit(71, now.Add(140*time.Minute).Truncate(10*time.Minute)), Week: limit(88, clock(2, 16, 0)), Active: true, Past: past(71, .2, "112100123211001221123221")},
		{Name: "work", Known: true, Resets: 3, Expiring: 2, Expires: clock(4, 0, 0).Unix(), Session: limit(100, time.Time{}), Week: limit(36, clock(1, 11, 0)), Past: past(36, .3, "233221000123432211001122")},
		{Name: "lab", Known: true, Resets: 1, Expiring: 1, Expires: clock(2, 0, 0).Unix(), Session: limit(64, now.Add(230*time.Minute).Truncate(10*time.Minute)), Week: limit(8, clock(4, 6, 0)), Past: past(8, .5, "122344554566567677878878")},
		{Name: "grok", Known: true, Week: limit(62, clock(3, 9, 0)), // it has no session
			Past: past(62, .2, "001100022100001121000110")},
		{Name: "spare", NoLogin: true},
	}
	named(accounts)
	f.logins(accounts, now)
	for i := range accounts {
		a := &accounts[i]
		if used := min(reset[a.Name], a.Resets); used > 0 { // a saved reset fills it at once
			a.Session, a.Week = limit(100, now), limit(100, now)
			a.Resets, a.Expiring = a.Resets-used, max(0, a.Expiring-used)
			a.Past[len(a.Past)-1] = 100
		}
		if a.Known {
			tight := a.Week
			if a.Session != nil && a.Session.Left < tight.Left {
				tight = a.Session
			}
			a.Left, a.Refill = tight.Left, tight.Refill
		}
	}
	s := deck.Build(deck.Input{Now: n, Config: f.cfg, Cards: cards(f.cfg.Lang), Plan: dates, Homes: []*source.Home{first, shop, data, mobile, laptop},
		Accounts: accounts, Sessions: sessions, Choices: choices, Presets: presets,
		Frictions: []model.Repeat{
			{Name: "Tests pass, the page is broken", Count: 14, Why: "nobody opened the page", Fix: "a screenshot with every change", State: model.Run},
			{Name: "Two agents edit one file", Count: 9, Why: "no folder has an owner", Fix: "one owner per folder", State: model.Done},
			{Name: "The same question twice", Count: 6, Why: "the first answer was not saved", Fix: "keep answers with the task", State: model.Run},
		}})
	for i := range s.Asks {
		for _, x := range f.known(s.Asks[i].ID) {
			s.Asks[i].Chips = append(s.Asks[i].Chips, x.q)
		}
	}
	s.Demo, s.Team = mode, crew
	if !f.cfg.Matters.Off {
		s.Matters = matters(born, f.cfg.Lang, mode == "calm")
		deck.Questions(s, first.Name)
	}
	for _, name := range []string{"firstmate", "Rex", "quota", "Lavish"} {
		s.Sources = append(s.Sources, model.Source{Name: name, State: "ok", At: n, Note: "invented"})
	}
	if mode == "away" {
		s.Away = &model.Away{From: n - 8*3600, To: n}
	}
	return s
}

// week makes seven days of reports that add up to the given counts. The
// numbers of the errors are part of blocked.
func week(now time.Time, done, working, blocked, registry, login, disk int) []words.Line {
	var out []words.Line
	total := done + working + blocked
	span := 132 * time.Hour
	at := func(i int) int64 { return now.Add(-30*time.Hour - span*time.Duration(i)/time.Duration(total+1)).Unix() }
	for i := range total {
		l := words.Line{At: at(i), Verb: "done"}
		switch {
		case i >= done && i < done+working:
			l.Verb = "working"
		case i >= done+working:
			k := i - done - working
			// Spread over the days, so each outage counts once.
			l.Verb, l.At = "blocked", now.Add(-30*time.Hour-span*time.Duration(k)/time.Duration(blocked+1)).Unix()
			switch {
			case k < registry:
				l.Text = "The package registry is down."
			case k < registry+login:
				l.Text = "The login test fails again."
			case k < registry+login+disk:
				l.Text = "The disk is full."
			default:
				l.Text = "Waiting for another team."
			}
		}
		out = append(out, l)
	}
	slices.SortStableFunc(out, func(a, b words.Line) int { return int(a.At - b.At) })
	return out
}

type qa struct{ q, a, src string }

var canned = map[string][]qa{
	"offer-dana": {
		{"What is in it?", "An order page for cakes, a calendar for the pick-up, and one month of support.", "the offer"},
		{"Why four weeks?", "Her photos arrive in week two, and the calendar is built after that.", "call notes"},
		{"Can I change it after sending?", "Yes. The offer is open for 14 days and says that both sides may change it.", "the offer"},
	},
	"move-backups": {
		{"What is the risk?", "The risk is low. The old backups run until the new storage has a full week of copies.", "the plan"},
		{"How do I undo it?", "Turn the switch off. The old storage still has every copy of the last 30 days.", "the plan"},
	},
	"order-search": {
		{"What changes for them?", "They can search by name, street or cake, and the result comes in one second.", "the task"},
		{"Can I stop it?", "Yes. One switch brings back the old search at once.", "the task"},
	},
	"store-beta": {
		{"Why can the agent not do it?", "The store asks for a login with your own account and your phone.", "the store guide"},
	},
	"old-databases": {
		{"What is in them?", "Test orders from three projects that ended in spring. No customer data.", "the list"},
		{"Can I get them back?", "Yes, for a month. A last copy of each is in the backup storage.", "the list"},
	},
}

func short(id string) string { return id[strings.IndexByte(id, '/')+1:] }

var wordRe = regexp.MustCompile(`[\p{L}\p{N}$]+`)

var common = strings.Fields("what is the a an it to do does can i me my of in on for and or are was be if this that how why when with not no so will would")

// thinks is how long the owner of a decision takes for an answer.
const thinks = 6 * time.Second

// Forward gives a message to the owner of the decision, who is part of the demo.
func (f *Fleet) Forward(_ context.Context, a model.Ask, t model.Turn, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.said == nil {
		f.said = map[string]answer{}
	}
	f.said[t.ID] = answer{f.find(a, t.Q), time.Now().Add(thinks)}
	return nil
}

// Reply is its answer, once it had the time for it.
func (f *Fleet) Reply(question string) (text, from string, at int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	x, ok := f.said[question]
	if !ok || time.Now().Before(x.at) {
		return "", "", 0
	}
	return x.A, x.Src, x.at.Unix()
}

// find takes the prepared answer that shares the most words with the message.
func (f *Fleet) find(a model.Ask, q string) model.Turn {
	best, found := 0, model.Turn{}
	all := wordRe.FindAllString(strings.ToLower(q), -1)
	for _, x := range f.known(a.ID) {
		if strings.EqualFold(x.q, q) {
			return model.Turn{A: x.a, Src: x.src}
		}
		score := 0
		in, out := wordRe.FindAllString(strings.ToLower(x.q), -1), wordRe.FindAllString(strings.ToLower(x.a), -1)
		for _, w := range all {
			switch {
			case slices.Contains(common, w):
			case slices.Contains(in, w):
				score += 3
			case slices.Contains(out, w):
				score++
			}
		}
		if score > best {
			best, found = score, model.Turn{A: x.a, Src: x.src}
		}
	}
	if best >= 2 {
		return found
	}
	if f.cfg.Lang == "vi" {
		return model.Turn{A: "Bản demo chỉ biết vài câu trả lời. Khi bạn đặt lệnh forward, lời của bạn tới thẳng agent giữ việc này, và nó trả lời ở đây.", Src: "demo"}
	}
	return model.Turn{A: "The demo knows only a few answers. With your own forward command the message goes to the agent that owns the card, and its answer comes here.", Src: "demo"}
}
