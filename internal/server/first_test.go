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

// garden is the line of decisions beside one matter with things to do.
type garden struct {
	line
	asks int // so many decisions more
}

func (f *garden) Snapshot(now time.Time) *model.Snapshot {
	f.more.Store(int32(f.asks))
	s := f.line.Snapshot(now)
	s.Asks[len(s.Asks)-1].Due = now.Unix() + 3600 // the last one is the first to end
	s.Matters = []model.Matter{{ID: "garden", Title: "Garden", At: s.Now, Items: []model.Item{
		{ID: "roses", Kind: model.ItemYou, Do: "Water the roses", Text: "Water the roses before noon.", Body: "The can stands behind the shed.", URL: "https://example.com/roses", At: s.Now - 60},
		{ID: "seeds", Kind: model.ItemYou, Do: "Buy seeds", Text: "Buy seeds", At: s.Now - 90},
		{ID: "fair", Kind: model.ItemYou, Do: "Ask the fair for a table", Text: "Ask the fair for a table", Over: true, At: s.Now - 90},
	}}}
	return s
}

const asked = `
const errors = [], nap = ms => new Promise(r => setTimeout(r, ms)), $ = q => document.querySelector(q), $$ = q => [...document.querySelectorAll(q)];
addEventListener('error', e => errors.push(e.message)); addEventListener('unhandledrejection', e => errors.push('' + e.reason));
const is = (what, got, want) => { if (got !== want) errors.push(what + ': ' + JSON.stringify(got) + ', want ' + JSON.stringify(want)); };
const until = async (what, f) => { for (let i = 0; i < 100; i++) { if (f()) return; await nap(30); } errors.push('never: ' + what); };
const key = k => (document.activeElement || document.body).dispatchEvent(new KeyboardEvent('keydown', {key: k, bubbles: true, cancelable: true}));
const words = q => $$(q).map(e => e.textContent).join();
run().catch(e => errors.push('' + e.stack)).then(() => fetch('/zz/report', {method: 'POST', body: JSON.stringify(errors)}));
`

const gardener = asked + `
async function run() {
  await until('the page', () => $('.fr'));
  is('the decision that ends first stands first', $('.asks .fr').dataset.row, 'f'); is('the tasks', words('.do .fr>span'), 'Water the roses,Buy seeds');
  is('no word of what has passed but its count', $('.passed span').textContent, '1 row has passed its day. Is it still needed?');

  // A task opens all its words under it, and is done there.
  $('.do .fr').click(); is('its words', $('.whole p').textContent, 'The can stands behind the shed.'); is('its link', $('.whole a').href, 'https://example.com/roses');
  $('.whole .shut').click(); await until('it is gone', () => words('.do .fr>span') === 'Buy seeds');
  key('z'); await until('undo brings it back', () => words('.do .fr>span') === 'Water the roses,Buy seeds');

  // What has passed goes with the space bar, one row at a time.
  key('j'); is('what has passed', words('.fr>span'), 'Ask the fair for a table'); key('ArrowDown'); key(' ');
  await until('it is closed', () => !$('.fr')); is('nothing is left', $('.page .sub').textContent, 'No row has passed its day');
  key('Escape'); is('no count', $('.passed'), null);
}
`

// Few decisions stand on the strip as they are. Too many make it the first page.
const narrowly = asked + `
async function run() {
  await until('the strip', () => $('#strip .row')); await nap(100);
  const open = () => $$('#strip [data-act=open]').map(e => e.dataset.arg).filter(a => !a.startsWith('t:'));
  is('the first five', open().length, 5); is('in the order of the page', open()[0], 'f'); is('all are counted', $('h1').textContent, '46 things wait for you');
  is('the rest', $('[data-act=more]').textContent, '41 more'); $('[data-act=more]').click(); is('and they open', open().length, 46);
}
`

func drive(t *testing.T, path, script string, f Feed) {
	t.Helper()
	bin := chrome()
	if bin == "" || testing.Short() {
		t.Skip("needs Chrome")
	}
	reports, mux := make(chan []string, 1), http.NewServeMux()
	srv := httptest.NewServer(mux)
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	cfg := config.Default()
	cfg.Port, _ = strconv.Atoi(u.Port())
	hub, err := NewHub(cfg, Fleet{Feed: f}, "token")
	if err != nil {
		t.Fatal(err)
	}
	h, err := hub.Handler(driven{os.DirFS("../../web"), script})
	if err != nil {
		t.Fatal(err)
	}
	mux.Handle("/", h)
	mux.HandleFunc("POST /zz/report", func(_ http.ResponseWriter, r *http.Request) {
		var x []string
		json.NewDecoder(r.Body).Decode(&x)
		reports <- x
	})
	hub.Publish()
	if !browse(t, bin, srv.URL+path, func() bool {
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

func TestFirstPageInABrowser(t *testing.T) { drive(t, "/", gardener, &garden{}) }

func TestALongStripInABrowser(t *testing.T) { drive(t, "/strip", narrowly, &garden{asks: 40}) }
