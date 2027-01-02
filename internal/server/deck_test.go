package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/config"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
)

// line is a fleet with the decisions a to f, and new ones above them on demand.
type line struct{ more atomic.Int32 }

func (*line) Start(context.Context, func()) {}

func (f *line) Snapshot(now time.Time) *model.Snapshot {
	s := &model.Snapshot{Lang: "en", Now: now.Unix(), From: now.Unix() - 6*3600}
	put := func(id string) {
		s.Asks = append(s.Asks, model.Ask{ID: id, Name: id, Agent: "shop", Question: "Ship " + id + "?", Rev: "1", Since: now.Unix() - 600,
			Options: []model.Option{{Label: "Yes", Reply: "ship " + id}, {Label: "Until", Reply: "wait until", Input: true}}})
	}
	for i := f.more.Load(); i > 0; i-- {
		put("new" + strconv.Itoa(int(i)))
	}
	for _, id := range strings.Fields("a b c d e f") {
		put(id)
	}
	return s
}

const person = `
const errors = [], nap = ms => new Promise(r => setTimeout(r, ms)), $ = q => document.querySelector(q);
addEventListener('error', e => errors.push(e.message)); addEventListener('unhandledrejection', e => errors.push('' + e.reason));
const is = (what, got, want) => { if (got !== want) errors.push(what + ': ' + JSON.stringify(got) + ', want ' + JSON.stringify(want)); };
const at = () => $('.ask.open')?.dataset.ask, list = () => { if (!$('.list')) $('.all')?.click(); };
const done = () => { list(); return document.querySelectorAll('.ask.row.done').length; };
const key = (k, el = document.body) => el.dispatchEvent(new KeyboardEvent('keydown', {key: k, bubbles: true, cancelable: true}));
const until = async (what, f) => { for (let i = 0; i < 100; i++) { if (f()) return; await nap(30); } errors.push('never: ' + what); };
const go = id => { list(); if (!$('.list [data-ask=' + id + ']')) $('[data-fold=more]').click(); $('.list [data-ask=' + id + ']').click(); }; // it may stand behind "3 more"
const type = (q, s) => { const el = $(q); el.focus(); el.value = s; el.dispatchEvent(new Event('input', {bubbles: true})); return el; };
let news = 0;
const more = async () => { news++; await fetch('/zz/more', {method: 'POST'}); await until('a new one', () => { list(); return $('.list [data-ask=new' + news + ']') || $('[data-fold=more]')?.textContent.includes(news); }); };
const said = () => [...document.querySelectorAll('.them:not(.think)')].map(e => e.textContent);
async function run() {
  // The page opens with what to do now, five rows of a group, and the arrows walk them.
  const rows = () => [...document.querySelectorAll('.fr')].map(e => e.dataset.row).join('');
  await until('the page', () => $('.fr')); is('no card yet', at(), undefined); is('the first five', rows(), 'abcde'); is('and the count', $('.asks .rest').textContent, '1 more, press S to see them');
  key('s'); is('all of them', rows(), 'abcdef'); key('Escape'); is('and back', rows(), 'abcde');
  key('ArrowDown'); key('ArrowDown', document.activeElement); document.activeElement.click(); is('the second one', at(), 'b');
  key('Escape'); is('Esc closes the card', at(), undefined); is('on its row', document.activeElement.dataset.row, 'b'); $('.fr').click(); is('the first one', at(), 'a');
  go('c'); type('.field textarea', 'half a thought'); key('Escape', $('.field textarea'));
  key('1'); is('after c', at(), 'd');
  await more(); is('new ones above, right after the answer', at(), 'd');
  await nap(500); key('1'); is('two in a row', at(), 'e'); is('answered', done(), 2);
  key('z'); is('undo opens it again', at(), 'd'); await more(); is('and it stays', at(), 'd');
  key('z'); is('undo of the first one', at(), 'c'); is('with its text', $('.field textarea').value, 'half a thought');
  await more(); is('nothing answered', done(), 0);
  go('f'); await nap(500); key('1'); is('after the last one, the nearest before it', at(), 'e');
  await more(); is('the answered one does not come back', at(), 'e');

  // Words are a message, whatever they sound like.
  for (const q of ['ok', '1', 'ship it']) {
    const el = type('.field textarea', q); key('Enter', el);
    is('the text left the box', $('.field textarea').value, '');
    await until('the answer to ' + q, () => said().at(-1)?.includes('On e: ' + q)); is('still the card', at(), 'e');
  }
  is('no answer from words', done(), 1); is('answers', said().length, 3); is('his words', document.querySelectorAll('.me').length, 3);
  let el = type('.field textarea', 'and one'); el.setSelectionRange(4, 4); await more();
  is('a refresh keeps the text', $('.field textarea').value, 'and one'); is('and the place', document.activeElement.selectionStart, 4);
  key('Escape', document.activeElement); go('d'); is('another talk', said().length, 0); is('another text', $('.field textarea').value, '');
  go('e'); is('back in the talk', said().length, 3); is('with the text', $('.field textarea').value, 'and one');
  type('.field textarea', ''); key('Escape', $('.field textarea'));

  // Only c or the button takes a sentence.
  await nap(500); is('his own words are not offered', $('.ask.open').textContent.includes('Decide:'), false); key('c');
  is('the box is empty', $('.take textarea').value, ''); await nap(500); is('nothing taken', done(), 1); is('no digit here', $('.opt'), null);
  key('1'); await nap(500); el = $('.take textarea'); el.focus(); el.value = 'Do e on Friday'; el.dispatchEvent(new Event('input', {bubbles: true}));
  key('Enter', el); is('Enter does not take it', done(), 1); await more(); is('a refresh keeps it', $('.take textarea').value, 'Do e on Friday');
  key('c'); is('taken', done(), 2); is('and on', at(), 'd');
  key('z'); is('undo opens the sentence', $('.take textarea')?.value, 'Do e on Friday'); key('Escape'); is('back to the choices', !!$('.opt'), true);
  await nap(500); key('2'); is('a value is asked for', $('.take textarea').value, 'wait until ');
  key('Escape', $('.take textarea')); await nap(500); key('c'); is('no value, no answer', done(), 1);
  key('Escape'); is('the start does not stay', !!$('.take'), false);
  await fetch('/zz/report', {method: 'POST', body: JSON.stringify(errors)});
}
run().catch(e => fetch('/zz/report', {method: 'POST', body: JSON.stringify([...errors, '' + e.stack])}));
`

// What a person does on the page: answer, go on, take back, talk, decide.
func TestDeckInABrowser(t *testing.T) {
	bin := chrome()
	if bin == "" || testing.Short() {
		t.Skip("needs Chrome")
	}
	reports, mux := make(chan []string, 1), http.NewServeMux()
	srv := httptest.NewServer(mux)
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	cfg, f := config.Default(), &line{}
	cfg.Port, _ = strconv.Atoi(u.Port())
	hub, err := NewHub(cfg, Fleet{Feed: f, Ask: asker(func(a model.Ask, q string) (model.Turn, error) {
		time.Sleep(80 * time.Millisecond)
		return model.Turn{A: "On " + a.ID + ": " + q}, nil
	})}, "token")
	if err != nil {
		t.Fatal(err)
	}
	h, err := hub.Handler(driven{os.DirFS("../../web"), person})
	if err != nil {
		t.Fatal(err)
	}
	mux.Handle("/", h)
	mux.HandleFunc("POST /zz/more", func(http.ResponseWriter, *http.Request) { f.more.Add(1); hub.Publish() })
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
}
