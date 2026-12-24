// Shared by the deck and the strip: times, icons, and the talk with the server.
// The words come from internal/say/words.json, which the terminal reads too.
import T from './words.js';
export const $ = (s, r = document) => r.querySelector(s), $$ = (s, r = document) => [...r.querySelectorAll(s)];
// Every text of a record passes here before it becomes HTML.
export const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({'&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'}[c]));
export const cap = s => s ? s[0].toUpperCase() + s.slice(1) : '';
export const cut = (s, n) => s.length > n ? s.slice(0, n - 1).trimEnd() + '…' : s;

const meta = n => $(`meta[name=${n}]`)?.content || '';
export const lang = meta('lang') === 'vi' ? 'vi' : 'en';
export const t = (k, v = {}) => { const s = T[k] ?? k; return typeof s === 'string' ? s.replace(/\{(\w+)\}/g, (_, n) => v[n] ?? '') : s; };

// time, as in internal/say/clock.go; a test compares the two
const U = T.units;
const two = n => String(n).padStart(2, '0'), date = s => new Date(s * 1000);
export const hm = s => { const d = date(s); return two(d.getHours()) + ':' + two(d.getMinutes()); };
export const dur = s => { const m = Math.round(s / 60); return (m >= 60 ? Math.floor(m / 60) + U.hm : '') + (m < 60 ? m + U.m : m % 60 ? two(m % 60) : ''); };
export function span(s) { // one unit, in words
  const m = Math.max(1, Math.round(s / 60)), h = Math.round(m / 60), d = Math.round(m / 1440);
  if (m < 60) return m + U.min;
  if (h < 24) return h + U.h;
  return d + (d === 1 ? U.day : U.days);
}
export const midnight = (s, add = 0) => { const d = date(s); return new Date(d.getFullYear(), d.getMonth(), d.getDate() + add) / 1000; };
export const dayOf = (s, now) => Math.round((midnight(s) - midnight(now)) / 86400); // 0 today, 1 tomorrow
export const wday = (s, long) => (long ? T.wdl : T.wd)[date(s).getDay()];
export const day = s => { const d = date(s); const name = T.mon[d.getMonth()]; return d.getDate() + (name ? ' ' + name : '/' + (d.getMonth() + 1)); };
// a limit at 23:59 or 00:00 belongs to the day that ends
export function dayName(s, now, long) {
  const n = dayOf(s, now);
  return n === 0 ? '' : n === 1 ? (long ? T.tmrLong : T.tmr) : n > 0 && n < 7 ? wday(s, long) : day(s);
}
export const when = (s, now, long = true) => (hm(s) + ' ' + dayName(s, now, long)).trim();

// icons
export const SHAPE = {
  run: '<circle cx="7" cy="7" r="6" fill="none" stroke="currentColor" stroke-width="1.5" opacity=".5"/><circle class="live-dot" cx="7" cy="7" r="3" fill="currentColor"/>',
  you: '<path d="M7 .8 13.2 7 7 13.2.8 7z" fill="currentColor"/>',
  bad: '<path d="M2.5 2.5l9 9m0-9l-9 9" stroke="currentColor" stroke-width="2.2" stroke-linecap="round"/>',
  wait: '<circle cx="7" cy="7" r="5.6" fill="none" stroke="currentColor" stroke-width="1.5"/><path d="M7 4v3.2l2 1.3" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"/>',
  done: '<path d="M2 7.6l3.3 3.2L12 3.6" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/>',
  idle: '<circle cx="7" cy="7" r="5.6" fill="none" stroke="currentColor" stroke-width="1.5" opacity=".6"/>'
};

// facts both pages need
export const known = s => ['you', 'wait', 'run', 'done'].includes(s) ? s : ''; // states of a repeated problem
const trusted = ['github.com', ...meta('trusted-link-hosts').toLowerCase().split(/\s+/)];
export function linkName(l, n = 40) { // a short label can hide where a link goes, so an unknown host stands next to it
  const label = cut(l.label, n); let u;
  try { u = new URL(l.url); } catch { return esc(label); }
  if (trusted.includes(u.hostname) || label === u.host) return esc(label);
  return `${esc(label)} <small class="host" title="${esc(u.host)}">${esc(u.host.length > 30 ? '...' + u.host.slice(-27) : u.host)}</small>`; // its end says who owns it
}
export const isOpen = a => !a.answer || a.answer.state === 'failed';
export function effectNote(rows) {
  const tot = e => e.done + e.working + e.blocked, all = rows.reduce((s, e) => s + tot(e), 0);
  if (!all) return t('noWeek');
  const even = all / rows.length, out = [], by = [...rows].sort((a, b) => tot(b) - tot(a));
  if (rows.length > 1 && tot(by.at(-1)) < even * .4) out.push(t('idle', {a: by.at(-1).name}));
  else if (rows.length > 2 && tot(by[0]) > even * 1.8) out.push(t('mostOf', {a: by[0].name}));
  const stuck = [...rows].sort((a, b) => b.blocked - a.blocked)[0];
  if (stuck.blocked >= 3) out.push(t('mostStuck', {a: stuck.name}));
  return out.join(', ') || t('evenOk');
}
// long identifiers break after an underscore, not before the question mark
export const brk = s => esc(s).replace(/_/g, '_<wbr>');

// The question or the reply? Works for English and Vietnamese, with and without accents.
const bare = s => s.normalize('NFD').replace(/[\u0300-\u036f]/g, '').replace(/đ/g, 'd').replace(/Đ/g, 'D');
const asks = T.question.map(p => new RegExp(p));
export function isQuestion(s) {
  const w = (bare(s).toLowerCase().match(/[\p{L}\p{N}]+/gu) || []).join(' ');
  return /\?\s*$/.test(s) || asks.some(p => p.test(w));
}

export function copy(text) {
  const old = () => { const a = document.createElement('textarea'); a.value = text; a.style.position = 'fixed'; a.style.opacity = 0; document.body.append(a); const f = document.activeElement; a.select(); const ok = document.execCommand('copy'); a.remove(); f?.focus?.({preventScroll: true}); return ok; };
  return navigator.clipboard ? navigator.clipboard.writeText(text).then(() => true, old) : Promise.resolve(old());
}

// server
export async function post(path, body = {}) {
  try {
    const r = await fetch('/api/' + path, {method: 'POST', headers: {'Content-Type': 'application/json', 'X-Quarterdeck-Token': meta('token')}, body: JSON.stringify(body)});
    if (r.status === 403) location.reload(); // the server started again with a new token
    return r.headers.get('Content-Type')?.startsWith('application/json') ? await r.json() : r.ok ? {} : null;
  } catch { return null; }
}
export function listen(got, link) {
  let run, composing = false, late;
  addEventListener('compositionstart', () => composing = true);
  addEventListener('compositionend', () => { composing = false; if (late) { const s = late; late = null; setTimeout(() => got(s)); } });
  const es = new EventSource('/api/events');
  es.onmessage = e => {
    const s = JSON.parse(e.data);
    if (run && run !== s.run) return location.reload();
    run = s.run; link(true);
    if (composing) late = s; else got(s); // never touch the field while a word is being composed
  };
  es.onerror = () => { link(false); if (es.readyState === 2) setTimeout(() => location.reload(), 5000); };
  let said = 0;
  const here = () => { if (document.visibilityState === 'visible' && Date.now() - said > 60000) { said = Date.now(); post('active'); } };
  for (const e of ['pointerdown', 'pointermove', 'keydown', 'focus']) addEventListener(e, here, {passive: true});
}
export const store = {
  get(k, d) { try { return JSON.parse(localStorage.getItem('quarterdeck.' + k)) ?? d; } catch { return d; } },
  set(k, v) { try { localStorage.setItem('quarterdeck.' + k, JSON.stringify(v)); } catch { /* private window: it is forgotten */ } }
};
export function theme() {
  const r = document.documentElement; r.dataset.theme = r.dataset.theme === 'dark' ? 'light' : 'dark'; store.set('theme', r.dataset.theme);
}
