// The picture of a decision: how it works now, and what each choice changes.
// The server checked its shape; the words in it are as untrusted as any record.
import {esc, t} from './common.js';

const wide = (s, px) => [...s].length * px;
const round = n => Math.round(n * 10) / 10;

// draw returns the picture with choice pv looked at, -1 for how it is now.
export function draw(pic, pv) {
  const c = pic.choices[pv] || {}, dropped = id => (c.drop || []).includes(id);
  const look = id => dropped(id) ? 'drop' : id === pic.focus ? 'focus' : 'base';
  const [w, h, body] = {flow, time, bars}[pic.kind](pic, c, look, dropped);
  return `<svg viewBox="0 0 ${round(w)} ${h}" width="${round(w)}" height="${h}" aria-hidden="true"><defs>${['', 'add', 'drop'].map(k => `<marker id="tip${k}" class="tip ${k}" viewBox="0 0 8 8" refX="7" refY="4" markerWidth="7" markerHeight="7" orient="auto"><path d="M0 0L8 4L0 8z"/></marker>`).join('')}</defs>${body}</svg>`;
}

// flow: the boxes in one row, and what a choice adds in the row under it.
function flow(pic, c, look, dropped) {
  const at = id => pic.nodes.findIndex(n => n[0] === id), n = pic.nodes.length, w = Array(n).fill(0), all = pic.choices;
  const fit = (col, label, sub) => w[col] = Math.max(w[col], wide(label, 7.4) + 24, wide(sub || '', 6.4) + 24);
  const place = a => { const from = at(a[2]), to = at(a[3]); return {from, to, col: from >= 0 ? Math.min(n - 1, from + 1) : Math.max(0, to - 1)}; };
  pic.nodes.forEach((x, i) => { fit(i, x[1], x[2]); all.forEach(k => fit(i, x[1], k.set?.[x[0]])); });
  all.forEach(k => (k.add || []).forEach(a => fit(place(a).col, a[1], a[4])));
  const x = []; let end = 2;
  w.forEach((v, i) => { x[i] = end; end += v + 32; });
  const box = (col, y, label, sub, k, changed) => `<g class="p-${k}"><rect x="${round(x[col])}" y="${y}" width="${round(w[col])}" height="44" rx="7"/><text x="${round(x[col] + w[col] / 2)}" y="${y + (sub ? 19 : 27)}">${esc(label)}</text>${sub ? `<text class="sub${changed ? ' now' : ''}" x="${round(x[col] + w[col] / 2)}" y="${y + 34}">${esc(sub)}</text>` : ''}</g>`;
  const link = (d, k) => `<path class="p-link ${k}" d="${d}" marker-end="url(#tip${k})"/>`;
  let out = '';
  (pic.links || []).forEach(([a, b]) => { const i = at(a), j = at(b); out += link(`M${round(x[i] + w[i])} 24H${round(x[j] - 3)}`, dropped(a) || dropped(b) ? 'drop' : ''); });
  pic.nodes.forEach((v, i) => { const now = c.set?.[v[0]]; out += box(i, 2, v[1], now ?? v[2], look(v[0]), now != null); });
  (c.add || []).forEach(a => {
    const {from, to, col} = place(a);
    if (from >= 0) out += link(from === col ? `M${round(x[from] + 14)} 46V67` : `M${round(x[from] + 14)} 46V92H${round(x[col] - 3)}`, 'add');
    if (to >= 0) out += link(to === col ? `M${round(x[to] + w[to] - 14)} 70V49` : `M${round(x[col] + w[col])} 92H${round(x[to] + w[to] - 14)}V49`, 'add');
    out += box(col, 70, a[1], a[4], 'add');
  });
  return [end - 30, all.some(k => k.add?.length) ? 116 : 48, out];
}

// time: points on one line. A point that a choice adds has its place kept.
function time(pic, c, look) {
  const list = pic.points.map(p => ({id: p[0], when: p[1], label: p[2]}));
  pic.choices.forEach(k => (k.add || []).forEach(a => {
    if (list.some(p => p.id === a[0])) return;
    const i = list.findIndex(p => p.id === a[3]);
    list.splice(i < 0 ? list.length : i + 1, 0, {id: a[0], when: a[1], label: a[2], extra: true});
  }));
  let x = 7, out = '';
  const w = list.map(p => Math.max(64, wide(p.label, 7.2) + 14, ...[p.when, ...pic.choices.map(k => k.set?.[p.id] || '')].map(s => wide(s, 6.6) + 14)));
  const end = w.slice(0, -1).reduce((a, b) => a + b, 7);
  list.forEach((p, i) => {
    const here = !p.extra || (c.add || []).some(a => a[0] === p.id), now = c.set?.[p.id];
    if (here) out += `<g class="p-${p.extra ? 'add' : look(p.id)}"><circle cx="${round(x)}" cy="10" r="5"/><text class="sub at${now ? ' now' : ''}" x="${round(x - 5)}" y="32">${esc(now ?? p.when)}</text><text class="at" x="${round(x - 5)}" y="50">${esc(p.label)}</text></g>`;
    x += w[i];
  });
  return [end + w.at(-1), 56, `<path class="p-link" d="M7 10H${round(end)}"/>${out}`];
}

// bars: the numbers now, and next to a new one the number it was.
function bars(pic, c) {
  const left = Math.max(...pic.rows.map(r => wide(r[1], 7.4))) + 12, unit = esc(pic.unit || '');
  return [left + 290, pic.rows.length * 26, pic.rows.map(([id, label, was], i) => {
    const now = c.set?.[id] ?? was, y = i * 26, k = now !== was ? 'add' : id === pic.focus ? 'focus' : 'base';
    return `<g class="p-${k}"><text class="at" x="0" y="${y + 16}">${esc(label)}</text><rect class="room" x="${round(left)}" y="${y + 6}" width="160" height="12" rx="2"/><rect class="bar" x="${round(left)}" y="${y + 6}" width="${round(now * 1.6)}" height="12" rx="2"/>${now !== was ? `<path class="was" d="M${round(left + was * 1.6)} ${y + 3}v18"/>` : ''}<text class="at" x="${round(left + 170)}" y="${y + 16}">${round(now)}${unit}${now !== was ? `<tspan class="sub"> ${esc(t('before', {v: round(was)}))}${unit}</tspan>` : ''}</text></g>`;
  }).join('')];
}
