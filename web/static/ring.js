// The menu of the phone layout: a round button in reach of a thumb. Hold it,
// slide to an item and let go, or tap it and then tap an item. It only moves
// between screens. It never answers a decision.
import {$, $$, esc, t, store} from './common.js';

const ENDS = [24, 57, 90, 123, 156, 189]; // where the items end, in degrees from the left over the top
const BELOW = 9; // degrees the ring reaches below the middle
const DEAD = 36, INNER = 60, SLACK = 28, TAP = 350;
const still = (e, r) => Math.hypot(e.clientX - r.x, e.clientY - r.y) < 12; // a finger that only taps is never quite still

let items = () => []; // always the same six: {icon, word, name, off, run}
let r = null; // the open ring: middle, size, the item under the finger, and the finger
let up = -1e9; // when a finger last left the button

const at = (deg, d) => { const a = deg * Math.PI / 180; return [r.cx - d * Math.cos(a), r.cy - d * Math.sin(a)]; };

// the item in the direction of a point, or -1
function under(e, far) {
  const dx = e.clientX - r.cx, dy = r.cy - e.clientY, d = Math.hypot(dx, dy);
  let a = Math.atan2(dy, -dx) * 180 / Math.PI; if (a < -90) a += 360;
  if (d <= DEAD || !far && d > r.out + SLACK || a < -35 || a > 215) return -1;
  const i = ENDS.findIndex(end => a < end); return i < 0 ? 5 : i;
}

function wedge(i) {
  const gap = 5, from = i ? ENDS[i - 1] : -BELOW, to = ENDS[i], off = d => Math.asin(gap / d) * 180 / Math.PI, p = (a, d) => at(a, d).map(n => n.toFixed(1)).join(' ');
  const o = r.out - 3, n = INNER + 3;
  return `M${p(from + off(o), o)}A${o} ${o} 0 0 1 ${p(to - off(o), o)}L${p(to - off(n), n)}A${n} ${n} 0 0 0 ${p(from + off(n), n)}Z`;
}

function draw() {
  const b = $('#ring').getBoundingClientRect(), list = items();
  r.cx = b.left + b.width / 2; r.cy = b.top + b.height / 2; r.out = Math.min(168, innerWidth / 2 - 8);
  const dial = $('.dial');
  dial.innerHTML = `<svg aria-hidden="true">${list.map((_, i) => `<path d="${wedge(i)}"/>`).join('')}</svg>${list.map((it, i) => {
    const [x, y] = at((ENDS[i] + (i ? ENDS[i - 1] : -BELOW)) / 2, (r.out + INNER) / 2 + 4);
    return `<button role="menuitem" tabindex="-1" data-ring="${i}" aria-label="${esc(it.name)}" style="left:${x.toFixed(1)}px;top:${y.toFixed(1)}px">${it.icon}<span>${esc(it.word)}</span></button>`;
  }).join('')}<p class="named" aria-hidden="true" hidden></p>`;
  dial.style.setProperty('--at', `${r.cx}px ${r.cy}px`);
  dial.hidden = false; sync(); light(r.lit);
}

// what cannot be done now is dim and keeps its place
export function sync() {
  if (r) items().forEach((it, i) => { $(`[data-ring="${i}"]`)?.setAttribute('aria-disabled', !!it.off); $$('.dial>svg path')[i]?.classList.toggle('off', !!it.off); });
}

function light(i, e) {
  r.lit = i;
  $$('.dial>svg path').forEach((p, k) => p.classList.toggle('on', k === i));
  $$('.dial button').forEach((p, k) => p.classList.toggle('on', k === i));
  const el = $('.named'), it = items()[i]; el.hidden = !it || !e; if (el.hidden) return;
  el.innerHTML = it.icon + `<span>${esc(it.name)}</span>`; el.classList.toggle('off', !!it.off);
  // above the finger, and never over the ring
  const top = r.cy - r.out - 16, y = Math.min(top, e.clientY - 56);
  el.style.top = (y < 64 ? top : y) + 'px';
}

function open(finger) {
  r = {lit: -1, finger}; document.body.classList.add('ringing'); $('#ring').setAttribute('aria-expanded', true); draw();
}
export function close() {
  if (!r) return;
  const inside = $('.dial').contains(document.activeElement); r = null;
  document.body.classList.remove('ringing'); $('#ring').setAttribute('aria-expanded', false);
  $('.dial').hidden = true; $('.dial').innerHTML = '';
  if (inside) $('#ring').focus({preventScroll: true});
}
function run(i, slid) {
  const it = items()[i];
  if (it?.off && !slid) return light(-1); // nothing to do: the ring waits for another tap
  close(); if (!it || it.off) return;
  store.set('ring', '1'); document.body.classList.remove('hint');
  it.run();
}
const step = by => {
  const l = $$('.dial button'), on = l.filter(b => b.getAttribute('aria-disabled') !== 'true'), i = on.indexOf(document.activeElement);
  on[i < 0 ? by > 0 ? 0 : on.length - 1 : (i + by + on.length) % on.length]?.focus({preventScroll: true});
};

export function ring(list) {
  items = list;
  const nav = document.createElement('nav'); nav.className = 'thumb'; nav.setAttribute('aria-label', t('ringMenu'));
  nav.innerHTML = `<div class="dial" role="menu" aria-label="${t('ringMenu')}" hidden></div><p class="first">${t('ringHint')}</p><button id="ring" aria-haspopup="menu" aria-expanded="false" aria-label="${t('ringMenu')}"><svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="4.5"/><path d="M7 7l10 10M17 7L7 17"/></svg></button>`;
  document.body.append(nav); document.body.classList.toggle('hint', !store.get('ring'));
  const b = $('#ring'), dial = $('.dial');

  // a finger on the button keeps it until it lets go
  b.addEventListener('pointerdown', e => {
    if (!e.isPrimary || e.button) return;
    const fresh = !r; if (fresh) open();
    r.finger = {id: e.pointerId, x: e.clientX, y: e.clientY, t: e.timeStamp, fresh, away: false};
    b.setPointerCapture(e.pointerId);
  });
  const mine = e => r?.finger?.id === e.pointerId && r.finger;
  const over = (e, f) => !f.away && still(e, f) ? -1 : under(e, true);
  b.addEventListener('pointermove', e => {
    const f = mine(e); if (!f) return;
    const i = over(e, f); f.away ||= i >= 0; if (i !== r.lit || i >= 0) light(i, e);
  });
  b.addEventListener('pointerup', e => {
    up = e.timeStamp;
    const f = mine(e); if (!f) return;
    const i = over(e, f); r.finger = null;
    if (i < 0 && f.fresh && !f.away && e.timeStamp - f.t < TAP) return light(-1); // a tap: it stays open for the next one
    run(i, true);
  });
  b.addEventListener('pointercancel', e => { if (mine(e)) close(); });
  // keys and screen readers send a click without a finger
  b.addEventListener('click', e => {
    e.stopPropagation(); if (e.timeStamp - up < 700) return;
    if (r) return close();
    open(); step(1);
  });

  // a tap on the open ring. The click counts only when its finger came down
  // here too, and nothing under the ring gets it.
  let down = false;
  dial.addEventListener('pointerdown', e => { down = !!r && !r.finger; if (down) light(under(e), e); });
  dial.addEventListener('pointercancel', () => { down = false; if (r) light(-1); });
  dial.addEventListener('click', e => {
    e.stopPropagation(); if (!r || r.finger) return;
    const item = e.target.closest('[data-ring]');
    if (!e.detail) { if (item) run(+item.dataset.ring); return; } // a key or a screen reader
    if (!down) return;
    down = false; const i = under(e); i < 0 ? close() : run(i);
  });
  nav.addEventListener('contextmenu', e => e.preventDefault());
  addEventListener('keydown', e => {
    if (!r) return;
    const by = {ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1}[e.key];
    if (by) { e.preventDefault(); step(by); }
    else if (e.key === 'Escape' || e.key === 'Tab') { e.preventDefault(); close(); }
    else if (e.key !== 'Enter' && e.key !== ' ') return e.stopPropagation(); // no key reaches the card under it
    e.stopPropagation();
  }, true);
  addEventListener('resize', () => { if (!r) return; if (!b.offsetParent) return close(); r.finger = null; r.lit = -1; draw(); });

  // While the keyboard of the phone is open the button is gone (deck.css).
  // Some phones close the keyboard and leave the cursor in the box.
  let low = 0; const vv = window.visualViewport;
  vv?.addEventListener('resize', () => {
    const box = document.activeElement?.matches?.('textarea,.add input') && document.activeElement, h = vv.height * vv.scale;
    if (!box) { low = 0; return; }
    if (innerHeight - h > 120) low = h;
    else if (low && h - low > 120) { low = 0; box.blur(); }
  });
}
