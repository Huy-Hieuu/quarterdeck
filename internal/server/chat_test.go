package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/config"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
)

const writer = `
const errors = [], nap = ms => new Promise(r => setTimeout(r, ms)), $ = q => document.querySelector(q), $$ = q => [...document.querySelectorAll(q)];
addEventListener('error', e => errors.push(e.message)); addEventListener('unhandledrejection', e => errors.push('' + e.reason));
const is = (what, got, want) => { if (got !== want) errors.push(what + ': ' + JSON.stringify(got) + ', want ' + JSON.stringify(want)); };
const until = async (what, f) => { for (let i = 0; i < 100; i++) { if (f()) return; await nap(30); } errors.push('never: ' + what); };
const say = q => { const el = $('#talk'); el.value = q; el.dispatchEvent(new Event('input', {bubbles: true})); $('.field').requestSubmit(); };
const at = () => $('.ask.open')?.dataset.ask, me = () => $$('.me>p').map(e => e.textContent).join(), state = () => $$('.me').at(-1)?.querySelector('small')?.textContent || '';
const act = (what, id = '') => fetch('/zz/' + what + '?id=' + id, {method: 'POST'});
async function run() {
  await until('the page', () => $('.fr')); $('.fr').click(); await until('the card', () => at() === 'a');
  is('who gets it', $('.field label').textContent, 'Write to shop');
  say('Why now?'); say('keep it short'); say('keep it short');
  is('all three stand there', me(), 'Why now?,keep it short,keep it short'); is('honest', state().startsWith('Sending to shop'), true);
  await until('sent', () => state().startsWith('Sent to shop')); is('in order, once each', me(), 'Why now?,keep it short,keep it short');
  is('nobody else answers', $$('.them').length, 0);

  // The answer comes while he is on another card.
  $('.next [data-ref]').click(); is('the next one', at(), 'b'); is('no mark yet', $('.next .new'), null);
  await act('reply', 'a'); await until('the mark', () => $('.next .new')); is('it says who', $('.next').textContent.includes('shop answered'), true);
  $('.next [data-ref]').click(); is('back', at(), 'a'); is('the answer', $('.them p')?.textContent, 'It saves half.');
  await until('it is read', () => !$('.next .new')); is('the talk opens at its end', $('.chat').scrollHeight - $('.chat').scrollTop - $('.chat').clientHeight < 3, true);

  // A long talk keeps the question and the choices in sight.
  for (let i = 0; i < 12; i++) say('word ' + i); await until('all sent', () => state().startsWith('Sent to')); await nap(60);
  is('the question', getComputedStyle($('.stick')).visibility, 'visible'); is('with its words', $('.stick').textContent.includes('Ship a?'), true);
  is('the choices', getComputedStyle($('.quick')).display, 'flex'); is('no picture of two choices', $$('.quick button').length, 2);
  $('.chat').scrollTop = 0; await nap(60); is('not twice', getComputedStyle($('.stick')).visibility + getComputedStyle($('.quick')).display, 'hiddennone');

  await act('fail'); say('And this?'); await until('it did not leave', () => state().startsWith('Not sent to shop'));
  await act('fail'); $('.use').click(); await until('it left', () => state().startsWith('Sent to shop')); is('once', $$('.me').length, 16);
  $('[data-opt="0"]').dispatchEvent(new MouseEvent('mouseover', {bubbles: true})); is('its lane', $('.fl.on')?.dataset.pv, '0');
  is('steps only it has', $$('.fl.on .own').map(e => e.textContent).join(), 'New <b>cart</b>'); $('.fl[data-pv="1"]').click(); is('a look', $('.fl.on')?.dataset.pv, '1'); await nap(100); is('answers nothing', at(), 'a');
  await fetch('/zz/report', {method: 'POST', body: JSON.stringify(errors)});
}
run().catch(e => fetch('/zz/report', {method: 'POST', body: JSON.stringify([...errors, '' + e.stack])}));
`

// compared is the line of decisions with a flow on every choice.
type compared struct{ line }

func (f *compared) Snapshot(now time.Time) *model.Snapshot {
	s := f.line.Snapshot(now)
	for i := range s.Asks {
		s.Asks[i].Options[0].Flow = []string{"App", "New <b>cart</b>", "Bank"}
		s.Asks[i].Options[1].Flow = []string{"App", "Old cart", "Bank"}
	}
	return s
}

// With a forward command the page is a chat with the agent that owns the decision.
func TestOwnerChatInABrowser(t *testing.T) {
	bin := chrome()
	if bin == "" || testing.Short() {
		t.Skip("needs Chrome")
	}
	reports, mux := make(chan []string, 1), http.NewServeMux()
	srv := httptest.NewServer(mux)
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	p, f, cfg := newPlace(t), &team{}, config.Default()
	cfg.Replies = p.replies
	cfg.Port, _ = strconv.Atoi(u.Port())
	hub, err := NewHub(cfg, Fleet{Feed: &compared{}, Ask: record, Forward: f, File: p.file}, "token")
	if err != nil {
		t.Fatal(err)
	}
	h, err := hub.Handler(driven{os.DirFS("../../web"), writer})
	if err != nil {
		t.Fatal(err)
	}
	mux.Handle("/", h)
	mux.HandleFunc("POST /zz/reply", func(_ http.ResponseWriter, r *http.Request) {
		hub.mu.Lock()
		id := hub.state.Threads[r.FormValue("id")][0].ID
		hub.mu.Unlock()
		p.reply(t, id, map[string]any{"question_id": id, "answer": "It saves half."})
		hub.Publish()
	})
	mux.HandleFunc("POST /zz/fail", func(http.ResponseWriter, *http.Request) { f.mu.Lock(); f.fail = !f.fail; f.mu.Unlock() })
	mux.HandleFunc("POST /zz/report", func(_ http.ResponseWriter, r *http.Request) {
		var x []string
		json.NewDecoder(r.Body).Decode(&x)
		reports <- x
	})
	hub.Publish()
	if !browse(t, bin, srv.URL, func() bool {
		select {
		case got := <-reports:
			for _, s := range got {
				t.Error(s)
			}
			return true
		case <-time.After(60 * time.Second):
			return false
		}
	}) {
		t.Error("the browser gave no report")
	}
	srv.CloseClientConnections()
	hub.mu.Lock()
	defer hub.mu.Unlock()
	if !hub.state.Threads["a"][0].Seen || len(hub.state.Answers) != 0 {
		t.Errorf("seen %v, answers %v", hub.state.Threads["a"][0].Seen, hub.state.Answers)
	}
}
