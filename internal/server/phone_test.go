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
)

// thumb plays a finger on the ring of the phone layout and notes what is wrong.
const thumb = `
const wrong = [], $ = s => document.querySelector(s), nap = ms => new Promise(r => setTimeout(r, ms));
const ok = (x, what) => { if (!x) wrong.push(what); };
addEventListener('error', e => wrong.push(e.message));
Element.prototype.setPointerCapture = () => {}; // there is no real finger to hold
const send = (el, type, [x, y]) => el.dispatchEvent(new PointerEvent(type, {pointerId: 7, isPrimary: true, pointerType: 'touch', clientX: x, clientY: y, bubbles: true}));
const mid = el => { const b = el.getBoundingClientRect(); return [b.left + b.width / 2, b.top + b.height / 2]; };
const click = (el, [x, y]) => el.dispatchEvent(new MouseEvent('click', {detail: 1, clientX: x, clientY: y, bubbles: true}));
const view = () => $('.page.home') ? 'first' : $('.jobs') ? 'tasks' : $('.closely') ? 'closely' : $('.ql') ? 'quota' : $('.live') ? 'live' : '';
const open = () => !$('.dial').hidden, card = () => $('.ask.open')?.dataset.ask;
async function run() {
  for (let i = 0; i < 100 && !$('.fr'); i++) await nap(50);
  ok(view() === 'first' && document.documentElement.scrollWidth <= innerWidth, 'the page starts with ' + view()); $('.fr').click();
  const b = $('#ring'), dial = $('.dial'), home = mid(b), first = card();
  const slide = to => { send(b, 'pointerdown', home); send(b, 'pointermove', to); send(b, 'pointerup', to); };
  const tap = (el, at) => { send(el, 'pointerdown', at); send(el, 'pointerup', at); click(el, at); };
  tap(b, home); ok(open(), 'a tap does not open the ring');
  const at = [0, 1, 2, 3, 4, 5].map(i => mid($('[data-ring="' + i + '"]')));
  click(dial, at[3]); ok(open() && view() === 'live', 'a click whose finger came down before the ring counts');
  tap(dial, [30, 60]); ok(!open() && view() === 'live', 'a tap elsewhere does not only close the ring');
  send(b, 'pointerdown', home); send(b, 'pointermove', at[3]); ok($('.named').textContent === $('[data-ring="3"]').getAttribute('aria-label'), 'no large name');
  send(b, 'pointermove', home); send(b, 'pointerup', home); ok(!open() && view() === 'live', 'letting go in the middle does something');
  send(b, 'pointerdown', home); send(b, 'pointercancel', at[3]); ok(!open() && view() === 'live', 'a finger that is taken away does something');
  send(b, 'pointerdown', home); send(b, 'pointerup', at[3]); ok(view() === 'quota', 'a press and a release open ' + view());
  slide(at[0]); ok(view() === 'live' && card() === first, 'no way back from quota');

  const box = $('.field textarea'); box.value = 'half a thought'; box.dispatchEvent(new Event('input', {bubbles: true}));
  scrollTo(0, 120); const y = scrollY; ok(y > 0, 'nothing to scroll');
  for (const [i, v] of [[1, 'tasks'], [2, 'closely']]) { slide(at[i]); ok(view() === v && !$('.page [data-opt]'), i + ' opens ' + view()); }
  slide(at[0]); slide(at[0]); ok(view() === 'live' && card() === first && Math.abs(scrollY - y) < 2, 'back at ' + view() + ' ' + card() + ' ' + scrollY + ', not ' + y);
  slide(at[5]); const second = card(); ok(second !== first, 'next stays here');
  slide(at[0]); ok(card() === first && $('.field textarea').value === 'half a thought', 'the typed words are lost');
  slide(at[0]); ok(view() === 'first', 'back from the first card leads to ' + view());
  tap(b, home); ok($('[data-ring="0"]').getAttribute('aria-disabled') === 'true', 'back is possible at the start');
  tap(dial, at[0]); ok(open(), 'a dim item closes the ring'); tap(dial, home);
  $('.fr').click(); $('.field textarea').focus(); ok(!b.offsetParent, 'the button is there over the keyboard');
  await fetch('/zz/report', {method: 'POST', body: JSON.stringify(wrong)});
}
if (innerWidth < 960) run().catch(e => fetch('/zz/report', {method: 'POST', body: JSON.stringify([...wrong, '' + e.stack])}));
`

// framed lets a page stand in a frame, which quarterdeck itself forbids.
type framed struct{ http.ResponseWriter }

func (w framed) Write(b []byte) (int, error) {
	w.Header().Del("Content-Security-Policy")
	w.Header().Del("X-Frame-Options")
	return w.ResponseWriter.Write(b)
}

// The ring goes where a finger slides, comes back to the same place and never
// answers. The page stands in a frame as large as a phone.
func TestPhoneRing(t *testing.T) {
	bin := chrome()
	if bin == "" || testing.Short() {
		t.Skip("needs Chrome")
	}
	reports := make(chan []string, 1)
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	cfg := config.Default()
	cfg.Port, _ = strconv.Atoi(u.Port())
	hub, err := NewHub(cfg, Fleet{Feed: &hostile{now: time.Now().Unix(), filled: map[string]bool{}}}, "token")
	if err != nil {
		t.Fatal(err)
	}
	h, err := hub.Handler(driven{os.DirFS("../../web"), thumb})
	if err != nil {
		t.Fatal(err)
	}
	mux.Handle("/", h)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) { h.ServeHTTP(framed{w}, r) })
	mux.HandleFunc("GET /zz/phone", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(`<!doctype html><iframe src="/" style="width:390px;height:700px;border:0"></iframe>`))
	})
	mux.HandleFunc("POST /zz/report", func(_ http.ResponseWriter, r *http.Request) {
		var wrong []string
		json.NewDecoder(r.Body).Decode(&wrong)
		reports <- wrong
	})
	hub.Publish()
	if !browse(t, bin, srv.URL+"/zz/phone", func() bool {
		select {
		case wrong := <-reports:
			for _, s := range wrong {
				t.Error(s)
			}
			return true
		case <-time.After(30 * time.Second):
			return false
		}
	}) {
		t.Error("the browser gave no report")
	}
	srv.CloseClientConnections()
	if n := len(hub.state.Answers); n != 0 {
		t.Errorf("the ring answered %d decisions", n)
	}
}
