import {$, $$, esc, project, brk, cut, cap, t, hm, dur, span, midnight, dayOf, day, stamp, dayName, when, wday, soon, resets, until, ending, ranked, limits, both, full, label, named, lang, SHAPE, isOpen, effectNote, known, linkName, copy, post, listen, store, theme} from './common.js';
import {draw} from './pic.js';
import {dates, line as dateLine} from './dates.js';
import {tasks, closely} from './phone.js';
import {flows, lanes, light, turns, side, owner, news} from './chat.js';
import {ring, sync as syncRing} from './ring.js';

const phone = () => matchMedia('(max-width:960px)').matches;
const ic = s => `<svg class="ic s-${esc(s)}" viewBox="0 0 14 14" aria-hidden="true">${SHAPE[s] || ''}</svg>`;
const line = p => `<svg viewBox="0 0 14 14" aria-hidden="true"><path d="${p}" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>`;
const OUT = line('M5 3H3v8h8V9M8 2.5h3.5V6M11.5 2.5L6.5 7.5'), SEND = line('M7 12V2.5M3 6.3l4-4 4 4');
const TALK = line('M2 3h10v7H7l-3 2.2V10H2z').replace('<svg', '<svg class="talked"'), REDO = line('M2.5 5.5h6a3 3 0 0 1 0 6H6M5 3L2.5 5.5 5 8').replace('<svg', '<svg class="re"');
const BACK = line('M11.5 7h-9M6 3.5L2.5 7 6 10.5'), NEXT = line('M2.5 7h9M8 3.5L11.5 7 8 10.5'), LOAD = line('M11.3 8.2A4.5 4.5 0 1 1 10.4 4l1.3 1.3M11.8 2.5v2.9H8.9');
const READ = line('M2.5 3.5h9M2.5 7h9M2.5 10.5h5.5'), LEFT = line('M3 11.5V8M7 11.5V5.2M11 11.5v-9'), RUNS = '<svg viewBox="0 0 14 14" aria-hidden="true"><circle cx="7" cy="7" r="5" fill="none" stroke="currentColor" stroke-width="1.5"/><circle cx="7" cy="7" r="2" fill="currentColor"/></svg>';
const CHEV = '<svg class="chev" viewBox="0 0 12 12" aria-hidden="true"><path d="M4 2l4 4-4 4" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"/></svg>';
const FOLDS = ['more', 'old', 'loose', 'putOff']; // what is left is not for the person

let N; // the last snapshot
const S = {view: 'first', ask: null, insp: null, sheet: false, raw: {}, folds: {}, awayOpen: false, just: null, past: [], fresh: true, pv: -1, date: '', says: '', back: null,
  draft: {}, sent: {}, // what is typed, and the messages on their way, by decision
  list: false, seen: new Set(), // the other decisions are listed; the answers he has read
  trail: [], // where he was before, in the phone layout
  final: null, base: '', words: {}, // the decision whose last sentence is on the screen, and the sentences
  mine: {}, order: []}; // answers and undos of this page that a snapshot may not know yet; the decisions as they stood

const home = new Set(['first', 'asks', 'do', 'past', 'live']); // the screens behind "Now"
const dec = id => N.asks.find(a => a.id === id);
const listed = () => [...N.asks.filter(a => !a.fold), ...FOLDS.flatMap(f => S.folds[f] ? N.asks.filter(a => a.fold === f) : [])]; // as they stand on the page
const pending = () => listed().filter(isOpen);
const cur = () => pending().find(a => a.id === S.ask) || pending().find(a => !a.fold);
// What opens when this decision is gone: the one after it, and after the last
// one the nearest before it. It goes by id, so new ones above change nothing.
function beside(order, id) {
  const i = order.indexOf(id), open = x => { const a = x !== id && dec(x); return a && isOpen(a) && !['closed', 'putOff', 'answered', 'note'].includes(a.fold); };
  return i < 0 ? null : order.slice(i + 1).find(open) ?? order.slice(0, i).findLast(open) ?? null;
}
const task = id => N.tasks.find(x => x.id === id);
const x = s => (s - N.from) / (N.now - N.from) * 100;
const doneIn = agent => N.done.filter(d => d.agent === agent && d.at >= N.from);
const doneKey = d => d.at + '|' + d.task;

/* one resolver: every clickable thing becomes purpose + now */
function resolve(ref) {
  const i = ref.indexOf('|'), k = ref.slice(0, i), a = ref.slice(i + 1), j = a.indexOf('|'), a1 = a.slice(0, j), a2 = a.slice(j + 1);
  if (k === 'ask') {
    const q = dec(a); if (!q) return;
    const tk = q.task && task(q.task), state = isOpen(q) ? 'you' : 'done';
    return tk ? {...fromTask(tk), state} : {title: q.name, agent: q.agent, state, now: q.what || q.q, at: q.since};
  }
  if (k === 'task') { const tk = task(a); return tk && fromTask(tk); }
  if (k === 'done') {
    const d = N.done.find(d => doneKey(d) === a); if (!d) return;
    const tk = task(d.task);
    return {title: d.name, agent: d.agent, state: 'done', why: tk?.why, now: d.text, step: 4, links: d.links, span: d.agent + ', ' + hm(d.at)};
  }
  const ag = N.agents.find(g => g.name === (k === 'lane' ? a : a2)); if (!ag) return;
  if (k === 'lane') {
    const mine = N.tasks.filter(x => x.agent === ag.name), tk = task(ag.task);
    return {...(tk ? fromTask(tk) : {now: t('others', {n: ag.name})}), title: ag.name, agent: '', state: ag.state, links: null, others: mine};
  }
  const s = ag.segs.find(s => s.f === +a1); return s && fromSeg(ag, s);
}
function fromTask(k) {
  const q = N.asks.find(q => q.task === k.id);
  return {title: k.name, agent: k.agent, state: k.state === 'you' && q && !isOpen(q) ? 'done' : k.state, why: k.why, now: k.now || (k.wait ? cap(k.label) : ''), note: k.note, step: k.step, links: k.links, at: k.at, from: k.from, raw: k.raw};
}
function fromSeg(ag, s) {
  const range = hm(s.f) + '–' + (s.t >= N.now ? hm(N.now) : hm(s.t));
  const rep = s.cause && N.week.repeats.find(r => r.name === s.cause), tk = task(s.task) || (s.s === 'you' || s.s === 'wait') && N.tasks.find(k => k.agent === ag.name && k.state === s.s);
  if (rep) return {title: rep.name, agent: ag.name, state: s.s, span: ag.name + ', ' + range, rows: [[t('because'), rep.why], [t('fix'), rep.fix], [t('repeats'), t('times', {n: rep.count})]]};
  if (tk) return {...fromTask(tk), span: ag.name + ', ' + range, state: s.s};
  return {title: s.n || ag.name, agent: '', state: s.s, span: range, now: s.n ? '' : t('noName')};
}

/* the first page: what to decide, what to do and what is broken, each row in the
   order and the words of the server */
const rows = name => N.first[name].filter(r => { const a = r.ask && dec(r.ask); return !a || isOpen(a); }); // less what was answered here a moment ago
const rowKey = r => r.ask || r.date || r.task || r.item && r.matter + '|' + r.item || r.text;
const rowBy = key => [...N.first.asks, ...N.first.do, ...N.first.bad, ...N.first.past].find(r => rowKey(r) === key);
const unfolds = r => r.item && !r.ask; // it has no card: all its words open under it
function firstRow(r, name) {
  const key = rowKey(r), past = name === 'past', o = unfolds(r) && S.whole === key, mark = name === 'bad' ? ic('bad') : `<i class="sg${r.do ? ' by' : ''}"></i>`;
  const body = o && r.body && r.body !== r.text ? `<p>${esc(r.body)}</p>` : '', link = o && r.url ? `<a class="go" href="${esc(r.url)}" target="_blank" rel="noopener noreferrer">${linkName({url: r.url, label: t('open')})}${OUT}</a>` : '';
  return `<li><button class="fr" data-row="${esc(key)}"${unfolds(r) ? ` aria-expanded="${o}"` : ''}>${mark}<span>${esc(r.text)}${r.ref ? ` <small>${esc(r.ref)}</small>` : ''}</span>${r.day ? `<em>${esc(r.day)}</em>` : ''}</button>${past && (r.item || r.date) ? `<button class="shut" data-shut="${esc(key)}">${cap(t('close'))}</button>` : ''}${o ? `<div class="whole">${body}<div>${link}${past ? '' : `<button class="shut" data-shut="${esc(key)}">${t('dateDone')}</button>`}</div></div>` : ''}</li>`;
}
const GROUPS = {asks: ['firstAsks', 'firstNoAsk', 'S'], do: ['firstDo', 'firstNoDo', '.'], bad: ['firstBad', 'firstNoBad', 'A']};
const press = (words, key) => esc(words).replace('\0', `<kbd>${key}</kbd>`);
function first(most = S.whole && S.most || N.first.most) {
  const group = name => {
    const [head, none, key] = GROUPS[name], list = rows(name), rest = list.length - most;
    return `<section class="${name}${list.length ? '' : ' none'}"><h2>${t(head)}</h2>${list.length ? `<ul>${list.slice(0, most).map(r => firstRow(r, name)).join('')}</ul>` : `<p>${ic('done')}${t(none)}</p>`}${rest > 0 ? `<button class="rest" data-v="${name === 'bad' ? 'fleet' : name}">${press(t('firstMore', {n: rest, k: '\0'}), key)}</button>` : ''}</section>`;
  };
  const past = rows('past').length, none = !N.agents.length && !N.asks.length && !N.tasks.length;
  return `<div class="page home"><h1>${esc(t('firstTitle', {d: N.first.day}))}</h1>${N.first.soon.map(s => `<button class="near" data-v="quota">▲ ${esc(s)}</button>`).join('')}
  ${none ? `<p class="sub"><b>${t('noFleet')}.</b> ${t('noFleetHint')}</p>` : ''}${group('asks')}${group('do')}${group('bad')}
  ${past ? `<button class="passed" data-v="past"><i class="sg gone"></i><span>${t(past === 1 ? 'pastOne' : 'pastMany', {n: past})}</span><small>${press(t('press', {k: '\0'}), 'J')}</small></button>` : ''}${away()}</div>`;
}
// every row of one group; under the questions also the decisions that are folded
function group(name) {
  const list = rows(name), head = name === 'past' ? 'pastName' : GROUPS[name][0], none = name === 'past' ? 'pastNone' : GROUPS[name][1], short = twice();
  return `<div class="page home${name === 'past' ? ' gone' : ''}"><button class="back" data-v="first">${BACK}${cap(t('goBack'))}</button><h1>${t(head)}<span class="mono">${list.length || ''}</span></h1>
  ${list.length ? `<ul>${list.map(r => firstRow(r, name)).join('')}</ul>` : `<p class="sub">${t(none)}</p>`}${name === 'asks' ? `<div class="folded">${N.asks.filter(a => !a.fold && !isOpen(a)).map(a => row(a, short)).join('')}${folded(a => row(a, short))}</div>` : ''}</div>`;
}
// as many rows in each group as fit on the screen, and not fewer than three
function fit() {
  const high = () => phone() ? document.documentElement.scrollHeight > innerHeight : $('.page').scrollHeight > $('.page').clientHeight;
  if (S.whole || S.awayOpen) return; // what he opened may be longer than the screen
  for (S.most = N.first.most; S.most > 3 && high();) $('#view').innerHTML = first(--S.most);
}
function openRow(key) {
  const r = rowBy(key); if (!r) return;
  if (r.ask) return dec(r.ask) ? pick(r.ask) : undefined;
  if (r.date) return go('dates');
  if (!r.item) return r.task ? go('fleet', 'task|' + r.task) : go('week');
  S.whole = S.whole === key ? null : key; keep(); focusRow(key);
}
const focusRow = key => $$('[data-row]').find(e => e.dataset.row === key)?.focus({preventScroll: true});
// a thing to do is done, or a row whose day has passed is not needed any more
async function shut(key) {
  const r = rowBy(key); if (!r) return;
  if (r.date) return endDate(r.date);
  if (!r.item) return openRow(key); // a question ends with an answer
  const at = {id: r.matter, key: r.item}, done = await post('tick', at);
  if (!done || done.err) return toast(done?.err || t('err').net);
  took(t('dateDone') + ': ' + r.text, () => post('tick', {...at, event: 'drop'}));
}

/* live: the open decision in the middle, and nothing presses on it */
function live() {
  const n = waiting(), c = cur(), stuck = N.tasks.filter(k => k.state === 'bad'), near = ending(N.accounts, N.now);
  return `<div class="live">
  <div class="status">
    <button data-v="first">${BACK}<span>${cap(t('goBack'))}</span></button>
    ${n ? `<span>${ic('you')}<span><b class="s-you">${n}</b> ${t('waitYou')}</span></span>` : ''}
    ${stuck.length ? `<button data-stuck>${ic('bad')}<span><b class="s-bad">${stuck.length}</b> ${t('stuck')}</span></button>` : ''}
    ${N.agents.length ? `<span class="ok">${t(N.rest)}</span>` : ''}
  </div>
  ${near ? `<button class="ending" data-v="quota">${esc(near)}</button>` : ''}
  <div class="chat"><div class="stick"><button data-top>${project(c)} · ${esc(c.q)}</button></div><div class="col">${card(c)}</div></div>
  <div class="dock"><div class="col">${dock(c)}${others(c)}</div></div>
  <aside class="slim">${side(N, ic)}</aside></div>`;
}
const waiting = () => rows('asks').length;

/* the team: what every agent did in the last hours */
function fleet() {
  const sums = {};
  N.agents.forEach(a => a.segs.forEach(s => { if (s.s === 'bad' || s.s === 'you') { const k = s.s === 'you' ? t('forYou') : s.cause || t('stuck'); sums[k] = (sums[k] || 0) + s.t - s.f; } }));
  const total = Object.values(sums).reduce((p, q) => p + q, 0);
  const later = N.tasks.filter(k => k.until && dayOf(k.until, N.now) > 1).map(k => dayOf(k.until, N.now)), third = later.length && later.every(d => d === later[0]) && later[0] < 7 ? cap(dayName(midnight(N.now, later[0]), N.now, true)) : t('later');
  return `<div class="fleet${S.sheet ? ' sheet' : ''}${N.agents.length > 7 ? ' tall' : ''}">
  <div class="loss"><h1>${t('fleet')}</h1>${total ? `<button data-loss title="${esc(Object.entries(sums).map(([k, v]) => k + ' ' + dur(v)).join(', ') + ', ' + t('lostTip', {n: N.agents.length, t: hm(N.from)}))}">${N.agents.some(a => a.segs.some(s => s.s === 'bad')) ? '<i class="sw s-bad"></i>' : ''}${N.agents.some(a => a.segs.some(s => s.s === 'you')) ? '<i class="sw s-you"></i>' : ''}<span>${t('lost')} <b class="mono">${dur(total)}</b></span></button>` : ''}</div>
  <section class="lanes" aria-label="${t('timeline')}">
    <div class="axis mono"><div></div><div class="ax">${hours(2).map(h => `<span class="t" style="left:${x(h)}%">${hm(h)}</span>`).join('')}<span class="nowt">${hm(N.now)}</span></div><div class="f"></div><div class="f">${cap(t('tomorrow'))}</div><div class="f">${esc(third)}</div></div>
    <div class="rows">${N.agents.map(lane).join('') || `<div class="none"><b>${t('noFleet')}</b><p>${t('noFleetHint')}</p></div>`}${N.agents.length ? '<i class="nowline"></i>' : ''}</div>
  </section>
  ${N.accounts.length ? `<button class="qbar" data-v="quota" aria-label="${t('openQuota')}" style="--n:${Math.min(N.accounts.length, 5)}">${ranked(N.accounts, N.now).slice(0, 5).map(a => `<span class="qa${a.low ? ' low' : ''}"><span class="n">${named(a)}</span><span class="lims">${limits(a).map(limit).join('') || '<span class="mono">?</span>'}</span><span class="ex${a.noLogin || soon(a, N.now) ? ' soon' : ''}">${a.noLogin ? t('loginGone') : a.resets ? pips(a) : t('noReset')}${a.expiring ? `<span title="${esc(resets(a) + ' ' + until(a, N.now))}">${esc(until(a, N.now, true))}</span>` : ''}</span></span>`).join('')}</button>` : `<div class="qbar none">${t('noQuota')}</div>`}
  <section class="insp off" id="insp" aria-live="polite"></section>
  <svg id="wires" aria-hidden="true"></svg></div>`;
}
function hours(step) { // full hours inside the window, away from both ends
  const out = [], room = (N.now - N.from) * .09;
  for (let h = midnight(N.from); h < N.now; h += 3600) if (h > N.from && new Date(h * 1000).getHours() % step === 0 && (step === 1 || h > N.from + room / 2 && h < N.now - room)) out.push(h);
  return out;
}
const pips = a => `<span class="pips" title="${a.resets} ${t('resets')}">${Array.from({length: Math.min(a.resets, 8)}, (_, i) => `<i class="${i < a.expiring ? 'x' : ''}"></i>`).join('')}</span>`;

const awayKey = () => 'away:' + N.away.from;
const awayOn = () => N.away && !(N.marks || []).includes(awayKey());
function away() {
  if (!awayOn()) return '';
  const all = N.done.filter(d => d.at >= N.away.from), top = all.slice(0, 3).sort((a, b) => a.at - b.at);
  return `<section class="away${S.awayOpen ? ' o' : ''}" aria-label="${t('away')}"><button class="awh">${t('away')} ${span(N.away.to - N.away.from)}<span>${all.length} ${t('finished')}</span>${CHEV}</button>${top.map(d => `<button class="d" data-ref="done|${esc(doneKey(d))}">${ic('done')}<span><b>${esc(d.name)}</b> <span class="mono mut">${hm(d.at)}</span><br><span class="mut">${esc(d.text)}</span></span></button>`).join('')}${'<span></span>'.repeat(3 - top.length)}<button class="seen">${t('seen')}${all.length > 3 ? ` <span class="mut">+${all.length - 3}</span>` : ''}</button></section>`;
}

function lane(ag, i) {
  const ls = ag.state, c0 = cur(), waits = N.tasks.filter(k => k.agent === ag.name && (k.state === 'bad' || k.state === 'wait') && !N.asks.some(q => q.task === k.id && !q.fold)); // its decision already stands there
  // a neighbour lane hit by the same outage already names it
  const named = c => i > 0 && N.agents[i - 1].segs.some(s => s.s === 'bad' && s.cause === c && x(s.t) - x(s.f) > 16);
  const col = k => { const d = k.until > N.now ? dayOf(k.until, N.now) : 0; return d > 1 ? 2 : d; }, cols = ['', '', ''], by = [[], [], []];
  waits.forEach(k => by[col(k)].push(k));
  const all = N.asks.filter(q => q.agent === ag.name && (!q.fold || q === c0)), room = by[0].length ? 1 : 2;
  let asks = all.slice(0, room); if (c0?.agent === ag.name && !asks.includes(c0)) asks[asks.length - 1] = c0;
  asks.forEach((q, n) => {
    const o = isOpen(q), rest = n === asks.length - 1 ? all.length - asks.length : 0;
    cols[0] += `<button class="fi gatey${q === c0 ? ' cur' : ''} s-${o ? 'you' : 'done'}" data-n="${asks.length > 1 ? 41 - (29 - n * 24) + 1 : 0}" style="bottom:${asks.length > 1 ? 29 - n * 24 : 18}px" aria-label="${esc((q.project || t('noProject')) + ': ' + q.q)}" data-ref="ask|${esc(q.id)}">${ic(o ? 'you' : 'done')}<em>${esc(o ? span(N.now - q.since) : q.answer.text)}${rest ? ` <span class="plus">+${rest}</span>` : ''}</em></button>`;
  });
  by.forEach((list, c) => {
    const k = list[0], rest = list.length > 1 ? ` <span class="plus">+${list.length - 1}</span>` : ''; if (!k) return;
    cols[c] += c ? `<button class="fi plan" data-ref="task|${esc(k.id)}" title="${esc(list.map(k => k.name).join(', '))}"><span class="mono">${hm(k.until)}<span class="day"> ${esc(dayName(k.until, N.now, true))}</span>${rest}</span><b>${esc(k.name)}</b></button>`
      : `<button class="fi s-${esc(k.state)}" data-ref="${list.length > 1 ? 'lane|' + esc(ag.name) : 'task|' + esc(k.id)}" title="${esc(list.map(k => k.name).join(', '))}">${ic(k.state)}<b>${esc(k.name)}</b><small>${esc(k.short)}${rest}</small></button>`;
  });
  const last = ag.segs.at(-1), until = last && last.s === 'wait' && last.t >= N.now - 60 ? Math.max(0, ...waits.map(col)) : -1;
  const ticks = doneIn(ag.name);
  return `<section class="lane${S.just === ag.name ? ' just' : ''}" data-lane="${esc(ag.name)}"><button class="who" data-ref="lane|${esc(ag.name)}" title="${esc(ag.name)}">${ic(ls)}<b>${esc(ag.name)}</b></button>
  <div class="past">${hours(1).map(h => `<i class="hr" style="left:${x(h)}%"></i>`).join('')}
  ${ag.segs.map(s => {
    const live = s.t >= N.now - 60, over = s.s === 'you' && ls === 'done', w = x(s.t) - x(s.f), label = s.s === 'you' ? t('forYou') : s.n || s.cause || ag.name;
    const text = s.s === 'you' ? `${over ? t('waited') : t('forYou')} <b class="mono">${dur(s.t - s.f)}</b>` : s.s === 'bad' ? `${s.cause && named(s.cause) ? '' : esc(s.cause || s.n || t('stuck'))} <b class="mono">${dur(s.t - s.f)}</b>` : s.s === 'run' && s.n ? esc(s.n) : '';
    return `<button class="seg s-${esc(s.s)}${s.s === 'run' ? live ? ' live-now' : ' past-run' : ''}${over ? ' over' : ''}" data-ref="seg|${s.f}|${esc(ag.name)}" data-s="${esc(s.s)}" style="left:${x(s.f)}%;width:${live ? w + '%' : `max(3px,calc(${w}% - 2px))`}" aria-label="${esc(label + ', ' + hm(s.f) + ' ' + t('timeTo') + ' ' + hm(s.t))}">${text ? `<span>${text}</span>` : ''}</button>`;
  }).join('')}
  ${ticks.map(d => `<button class="tick${ag.segs.some(s => s.s !== 'wait' && s.f <= d.at && d.at <= s.t) ? ' short' : ''}" data-ref="done|${esc(doneKey(d))}" style="left:${x(d.at)}%" aria-label="${esc(t('steps')[4] + ': ' + d.name + ', ' + hm(d.at))}">${ic('done')}</button>`).join('')}</div>
  ${cols.map((c, k) => `<div class="fut${k ? '' : ' gate'}">${k < until ? '<i class="lead"></i>' : ''}${c}</div>`).join('')}</section>`;
}

const twice = () => { const m = {}; N.asks.forEach(a => m[a.name] = (m[a.name] || 0) + 1); return a => m[a.name] > 1 ? a.q.replace(/\?$/, '') : a.name; };
function row(a, short) {
  const v = a.answer, n = (a.thread || []).length, talked = n ? `<i class="said mono" title="${messages(n)}">${TALK}${n}</i>` : '';
  if (v && v.state !== 'failed') return `<button class="ask row done" data-redo="${esc(a.id)}" title="${v.state === 'sent' || v.state === 'sending' ? t('sent') : t('change')}">${ic('done')}<span>${t({sent: 'sent', sending: 'sending', pending: 'sending'}[v.state] || 'chosen')}: <b>${esc(v.text)}</b></span>${talked}<small>${project(a)} · ${esc(cut(short(a), 26))}</small>${v.state === 'copied' || v.state === 'pending' ? REDO : ''}</button>`;
  return `<button class="ask row" data-ask="${esc(a.id)}" data-ref="ask|${esc(a.id)}" title="${esc(a.q)}">${v ? ic('bad') : ''}<span>${v ? t('failed') + ': ' : ''}${project(a)} · ${esc(short(a))}</span>${talked}${news(a) ? '<i class="dot"></i>' : ''}${a.mins >= 5 ? `<span class="mono">${t('min', {n: a.mins})}</span>` : ''}</button>`;
}
const messages = n => t('messages')[n === 1 ? 0 : 1].replace('{n}', n);
// The next decision in one quiet line; an answer that came for another one goes
// first. The rest is a list that opens above it.
function others(c) {
  const list = pending().filter(a => a !== c), all = pending(), i = all.indexOf(c), next = list.find(news) || [...all.slice(i + 1), ...all.slice(0, Math.max(i, 0))][0];
  const more = N.asks.some(a => a !== c && a !== next && a.fold !== 'closed'), rest = N.asks.filter(a => a.fold === 'note').length;
  if (!next && !more) return '';
  return `${S.list ? `<div class="list" id="list">${queue(c)}</div>` : ''}<div class="next">${next ? `<button data-ask="${esc(next.id)}" data-ref="ask|${esc(next.id)}">${news(next) ? `<b class="new">${esc(t('hasAnswered', {n: next.agent}))}</b> · ` : `${t('queue')}: `}${project(next)} · ${esc(next.q)}</button>` : ''}${more ? `${rest && !S.list ? `<button class="rest" data-list="note">${t(rest === 1 ? 'noteOne' : 'noteMany', {n: rest})}</button>` : ''}<button class="all" data-list aria-expanded="${S.list}" aria-label="${t('decisions')}">${list.length > 1 ? '+' + (list.length - 1) : ''}${CHEV}</button>` : ''}</div>`;
}
function queue(c) {
  const short = twice(), one = a => a === c ? '' : row(a, short);
  return N.asks.filter(a => !a.fold).map(one).join('') + folded(one);
}
function folded(one) {
  let h = '';
  for (const f of FOLDS) {
    const g = N.asks.filter(a => a.fold === f); if (!g.length) continue;
    const o = !!S.folds[f];
    h += `<button class="ask row fold${o ? ' o' : ''}" data-fold="${f}" aria-expanded="${o}">${CHEV}<span>${g.length} ${t(f)}</span></button>${o ? g.map(one).join('') : ''}`;
  }
  return h + notes();
}

// what the agents told each other: one quiet line, and its list only when asked
function notes() {
  const g = N.asks.filter(a => a.fold === 'note'), o = !!S.folds.note; if (!g.length) return '';
  return `<button class="ask row fold${o ? ' o' : ''}" data-fold="note" aria-expanded="${o}">${CHEV}<span>${t(g.length === 1 ? 'noteOne' : 'noteMany', {n: g.length})}</span></button>${o ? `<div class="notes"><p>${t('notesWhy')}</p>${g.map(a => `<p><b>${esc(a.project || a.name)}</b> ${esc(a.q)}</p>`).join('')}</div>` : ''}`;
}

function card(a) {
  const final = S.final === a.id, links = (a.links || []).slice(0, 2), all = pending();
  return `<article class="ask open${S.fresh ? ' in' : ''}" data-ask="${esc(a.id)}" tabindex="-1" aria-label="${esc(a.q)}">
  <p class="whose">${ic('you')}<b>${esc(a.agent)}</b><span>${a.since ? t('waitsAge', {t: span(N.now - a.since)}) : ''}</span>${all.length > 1 ? `<span class="mono">${all.indexOf(a) + 1} / ${all.length}</span>` : ''}</p>
  <div class="opens"><p class="about">${project(a)}${a.name && a.name !== a.project ? ` · ${esc(a.name)}` : ''}</p><h2>${brk(a.q)}</h2>
  ${a.body ? `<p class="what body">${esc(a.body)}</p>` : ''}${a.by ? `<p class="what due">${t('answerBy')} ${esc(a.by.replace(/^(trước|before|by)\s+/i, ''))}</p>` : ''}${a.what ? `<p class="what">${brk(a.what)}</p>` : ''}${a.waits ? `<p class="what"><b>${t('onHold')}:</b> ${esc(a.waits)}</p>` : ''}
  ${a.due > N.now ? `<p class="what due">${t('answerBy')} ${esc(when(a.due, N.now))}</p>` : ''}
  ${links.length || a.raw ? `<div class="goes">${links.map(l => `<a class="go" href="${esc(l.url)}" target="_blank" rel="noopener noreferrer">${linkName({url: l.url, label: /^[#\w.-]{1,40}$/.test(l.label) || l.label.length < 30 ? l.label : t('open')})}${OUT}</a>`).join('')}${a.raw ? `<button class="go" data-raw>${S.raw[a.id] ? t('hideRecord') : t('record')}</button>` : ''}</div>` : ''}
  ${S.raw[a.id] ? `<pre class="raw">${esc(a.raw)}${a.cut ? `\n[${t('cutText')}]` : ''}</pre>` : ''}</div>
  ${flows(a) ? lanes(a, S.pv) : a.pic ? `<div class="pic">${picture(a, S.pv)}</div>` : ''}
  ${a.answer?.state === 'failed' ? `<p class="what fail">${t('failed')}: ${esc(a.answer.text)}</p>` : ''}
  ${final ? '' : choices(a)}
  ${a.recommend ? `<p class="what say"><b>${t('suggests')}:</b> ${esc(a.recommend)}</p>` : ''}
  <div class="thread" aria-live="polite">${turns(a, N, talkOf(a))}</div></article>`;
}
// The box at the bottom talks. In the last step it holds the exact sentence.
function dock(a) {
  if (S.final === a.id) return finalStep(a);
  const to = N.can.forward && a.agent, off = !N.can.ask && !N.can.forward;
  return `${a.opts?.length ? `<div class="quick">${a.opts.map((o, i) => `<button${o.rec ? ' class="rec"' : ''} data-opt="${i}" title="${esc(o.d)}"><i>${i + 1}</i>${esc(o.l)}</button>`).join('')}</div>` : ''}${off ? '' : `<div class="chips">${chips(a)}</div>`}<form class="field"><label for="talk">${to ? esc(t('writeTo', {n: a.agent})) : t('talkName')}</label>
  <textarea id="talk" class="words" name="q" rows="1" maxlength="2000" placeholder="${to ? esc(t('ownerHint', {n: a.agent})) : t('talkHint')}">${esc(S.draft[a.id] || '')}</textarea><button aria-label="${cap(t('toSend'))}">${SEND}</button></form>${off ? `<p class="offnote">${t('askOff')}</p>` : ''}`;
}
// The numbers and the way to a sentence of his own decide. The box below talks.
const choices = a => `<div class="opts">${(a.opts || []).map((o, i) => `<button class="opt${o.rec ? ' rec' : ''}" data-opt="${i}">${i < 9 ? `<kbd>${i + 1}</kbd>` : '<kbd></kbd>'}<b>${esc(o.l)}</b>${o.d ? `<span>${esc(cap(o.d))}</span>` : ''}${o.rec ? `<span class="why">${t('recommended')}${o.why ? ': ' + esc(o.why) : ''}</span>` : ''}</button>`).join('')}</div>${ways()}`;
// for a card the person does not want or does not understand
const ways = () => `<div class="ways"><button data-final><kbd>C</kbd>${t('finalRow')}</button><button data-way="skip"><kbd>X</kbd>${t('skip')}</button><button data-way="rewrite"><kbd>W</kbd>${t('rewrite')}</button></div>`;
// the last step: the exact sentence, and only its own button or key takes it
const finalStep = a => `<form class="take"><label for="final">${t('finalName')}</label>
  <textarea id="final" class="words" name="final" rows="2" maxlength="2000" placeholder="${t('finalHint')}">${esc(S.words[a.id] || '')}</textarea>
  <div class="does"><button type="button" class="takeit" data-take><kbd>C</kbd>${cap(t('takeIt'))}</button><button type="button" data-back>${cap(t('goBack'))}</button></div></form>`;
// what a choice changes stands next to how it is now
function picture(a, pv) {
  if (!a.opts?.[pv] || !a.pic.choices[pv]) pv = -1;
  return `<div class="pvs">${[{l: t('asIs')}, ...a.opts].map((o, i) => `<button data-pv="${i - 1}" aria-pressed="${i - 1 === pv}">${i ? i + ' ' : ''}${esc(o.l)}</button>`).join('')}</div>${draw(a.pic, pv)}<p class="says">${pv >= 0 ? esc(a.pic.choices[pv].say || '') : ''}</p>`;
}
function preview(pv) {
  const el = $('.pic,.flows'), a = cur(); if (!el || !a || preview.on === pv) return;
  preview.on = pv; if (flows(a)) light(el, pv); else el.innerHTML = picture(a, pv);
}
// The talk lives on the server. What is typed or on its way lives here.
// The same words can be sent twice, so each one on its way stands for one of the server.
const kept = new Set(); // messages of this page the server has
function talkOf(a) {
  if (!a) return [];
  const l = a.thread || [], used = new Set(kept);
  return [...l, ...(S.sent[a.id] || []).filter(x => { const y = l.find(y => y.q === x.q && y.at >= x.at - 2 && !used.has(y.id)); if (y) used.add(y.id); return !y; })];
}
// to start with; a talk that goes on needs none
const chips = a => (a.chips || t('chips')).filter(q => !talkOf(a).some(x => x.q === q)).slice(0, talkOf(a).length ? 0 : 3).map(q => `<button data-chip="${esc(q)}">${esc(q)}</button>`).join('');

/* the talk: words in the box are a message, never an answer */
const box = () => phone() ? document.scrollingElement : $('.chat,.page');
const atEnd = () => { const b = box(); return b && b.scrollHeight - b.scrollTop - b.clientHeight < 60; };
const toEnd = () => { const b = box(); if (b) b.scrollTop = b.scrollHeight; };
// The question stays in sight while the talk is long, and so do the choices.
function far() {
  const f = $('.opens'), k = $('.stick'), o = $('.opts'), q = $('.quick'); if (!f || !k) return;
  k.classList.toggle('on', f.getBoundingClientRect().bottom < k.getBoundingClientRect().top + 4);
  if (o && q) { const r = o.lastElementChild.getBoundingClientRect(); q.classList.toggle('on', r.bottom < k.getBoundingClientRect().top + 60 || r.top + 24 > $('.dock').getBoundingClientRect().top); }
}
function talk(a) {
  if (S.view !== 'live' || cur()?.id !== a.id) return;
  $('.thread').innerHTML = turns(a, N, talkOf(a)); if ($('.chips')) $('.chips').innerHTML = chips(a);
  toEnd(); far(); toEnd();
}
// he has the answers on his screen
function read() {
  const a = S.view === 'live' && cur(); if (!a || !news(a) || document.visibilityState !== 'visible') return;
  const key = a.id + a.thread.filter(x => x.team).length; if (S.seen.has(key)) return;
  S.seen.add(key); post('seen', {id: a.id});
}
let outbox = Promise.resolve(); // the messages leave in the order he wrote them
async function tell(a, q) {
  const id = a.id; if (!q) return;
  if (S.draft[id]?.trim() === q) { S.draft[id] = ''; const el = $('#talk'); if (el && cur()?.id === id) { el.value = ''; size(el); } }
  const x = {q, at: Math.floor(Date.now() / 1000), ...(N.can.forward ? {on: 'sending'} : {wait: true})};
  (S.sent[id] ||= []).push(x); talk(a);
  const r = await (outbox = outbox.then(() => post('ask', {id, text: q}))), now = dec(id), back = !r || r.err === 'busy';
  if (S.sent[id]) S.sent[id] = S.sent[id].filter(y => y !== x);
  if (r?.id) kept.add(r.id);
  if (back) { S.draft[id] ||= q; toast(t('err')[r?.err] || t('err').net); } // it was not kept, so he gets it back
  else if (now && !(now.thread || []).some(y => y.id === r.id)) (now.thread ||= []).push(r);
  if (!now) return;
  const el = cur()?.id === id && $('#talk'); if (back && el && !el.value) { el.value = S.draft[id]; size(el); }
  talk(now);
}
async function again(key) {
  const a = cur(), l = talkOf(a); if (!key) return tell(a, l.at(-1).q);
  const x = l.find(x => x.id === key); if (!x) return;
  x.on = 'sending'; talk(a);
  if (!await post('forward', {id: a.id, key})) { x.on = 'failed'; toast(t('err').net); talk(a); }
}
function submit() {
  const a = cur(), el = $('#talk'), q = el?.value.trim(); if (a && q) tell(a, q);
}
// as high as its text, up to eight rows
function size(el) {
  const end = atEnd(); el.style.height = ''; if (el.value && el.scrollHeight > el.clientHeight) el.style.height = Math.min(el.scrollHeight, 208) + 'px';
  if (end && talkOf(cur()).length) toEnd();
}

/* the last step: he sees the exact sentence, then takes it */
function openFinal(text, base) {
  const a = cur(); if (!a) return;
  S.words[a.id] = text || S.words[a.id] || ''; S.final = a.id; S.base = base || ''; last = Date.now();
  render();
  const el = $('.take textarea'); if (base || !S.words[a.id]) { el.focus({preventScroll: true}); el.setSelectionRange(el.value.length, el.value.length); } else ready();
}
function endFinal() {
  if (!S.final) return;
  const id = S.final, typed = S.words[id] || ''; // a half typed value goes to the box below, and is not an answer there
  if (S.base) { if (typed.trim().length > S.base.trim().length) S.draft[id] ||= typed; delete S.words[id]; }
  S.final = null; S.base = ''; render(); ready();
}
function take() {
  const a = cur(), text = (S.words[a?.id] || '').trim().replace(/\s+/g, ' '); if (!a || S.final !== a.id || Date.now() - last < 450) return;
  if (!text || S.base && text.length <= S.base.trim().length) { toast(t('needValue')); return $('.take textarea').focus(); }
  decide(a, text);
}

function inspect(ref) {
  const el = $('#insp'); if (!el) return;
  $$('[data-ref].on').forEach(e => e.classList.remove('on'));
  const d = ref && resolve(ref);
  el.classList.toggle('off', !d);
  if (!d) return;
  const old = d.at && !d.span && N.now - d.at > 900, head = [d.span || d.agent, old ? t('ago', {t: span(N.now - d.at)}) : ''].filter(Boolean).join(', ');
  const rows = d.rows || [[t('forWhat'), d.why], [t('nowRow'), d.now], [t('note'), d.note || (d.from === 'rex' ? t('perRex') : '')]];
  el.innerHTML = `<header>${ic(d.state)}<h3 title="${esc(d.title)}">${esc(d.title)}</h3>${head ? `<span class="mut">${esc(head)}</span>` : ''}<button class="closeI" aria-label="${t('close')}">${ic('bad')}</button></header>
  <dl${d.raw ? ` title="${esc(d.raw)}"` : ''}>${rows.filter(r => r[1]).slice(0, 3).map(r => `<dt>${r[0]}</dt><dd>${esc(r[1])}</dd>`).join('')}</dl>
  ${d.others ? `<div class="more">${d.others.slice(0, 6).map(k => `<button data-ref="task|${esc(k.id)}">${ic(fromTask(k).state)}${esc(k.name)}</button>`).join('')}${d.others.length > 6 ? `<span>+${d.others.length - 6}</span>` : ''}</div>`
    : `<div class="steps s-${esc(d.state)}">${d.step >= 0 ? t('steps').map((_, i) => `<i class="${i < d.step ? 'f' : i === d.step ? 'c' : ''}"></i>`).join('') + `<span>${t('steps')[d.step]}</span>` : ''}${(d.links || []).slice(0, 1).map(l => `<a class="mono" href="${esc(l.url)}" target="_blank" rel="noopener noreferrer">${linkName(l, 14)}</a>`).join('')}</div>`}`;
  $$('.lanes [data-ref]').filter(e => e.dataset.ref === ref).forEach(e => e.classList.add('on'));
}

/* wire: from the mark of a decision to the stretch it holds up */
function wires(preview) {
  const svg = $('#wires'); if (!svg) return;
  const box = svg.getBoundingClientRect(), c = preview ? dec(preview) : cur();
  let out = '';
  // one outage across neighbouring lanes reads as one block
  if (!phone()) N.agents.slice(1).forEach((ag, i) => {
    const up = $$('.lane')[i], dn = $$('.lane')[i + 1];
    N.agents[i].segs.filter(s => s.s === 'bad' && s.cause).forEach(s => ag.segs.filter(q => q.s === 'bad' && q.cause === s.cause).forEach(q => {
      const p = $(`[data-ref^="seg|${s.f}|"]`, up).getBoundingClientRect(), r = $(`[data-ref^="seg|${q.f}|"]`, dn).getBoundingClientRect(), l = Math.max(p.left, r.left), w = Math.min(p.right, r.right) - l;
      if (w > 0) out += `<rect x="${l - box.left}" y="${p.bottom - box.top}" width="${w}" height="${r.top - p.bottom}" opacity="${preview ? .2 : .6}"/>`;
    }));
  });
  $$('.lane').forEach(l => l.classList.toggle('link', !!c && l.dataset.lane === c.agent));
  $$('.gatey').forEach(g => g.classList.toggle('cur', !!c && g.dataset.ref === 'ask|' + c.id));
  const l = c && $$('.lane').find(l => l.dataset.lane === c.agent), g = l && $$('.gatey', l).find(g => g.dataset.ref === 'ask|' + c.id);
  if (l) {
    const past = $('.past', l).getBoundingClientRect(), lb = l.getBoundingClientRect(), gb = g?.getBoundingClientRect();
    const y = phone() ? past.bottom - box.top - 10 : gb ? gb.top + gb.height / 2 - box.top : lb.bottom - box.top - 30;
    const at = x(c.since), x0 = past.left - box.left + past.width * Math.max(0, at) / 100, xn = past.right - box.left;
    out += `<path d="M${x0} ${y}H${xn}" stroke-width="4"/>` + (at < 0 ? '' : `<path d="M${x0} ${y - 5}v10" stroke-width="2"/>`);
  }
  svg.innerHTML = out;
  // a cut-off name reads as noise: whole or not at all
  $$('.past-run').forEach(s => { s.classList.remove('stub'); const n = $('span', s); if (n) s.classList.toggle('stub', n.scrollWidth > n.clientWidth); });
  $$('.live-now,.seg.s-bad,.seg.s-you').forEach(s => { s.classList.remove('tight', 'stub'); s.classList.toggle('tight', s.scrollWidth > s.clientWidth); s.classList.toggle('stub', s.scrollWidth > s.clientWidth && !s.matches('.live-now')); });
  // a name above its bar gives way to the check marks on the same line
  $$('.live-now.tight span').forEach(s => { s.style.maxWidth = ''; const r = s.getBoundingClientRect(); $$('.tick', s.closest('.past')).forEach(k => { const e = k.getBoundingClientRect().right + 4; if (e > r.left && e < r.right + 20) s.style.maxWidth = Math.max(0, r.right - e) + 'px'; }); });
  const now = $('.nowt').getBoundingClientRect().left - 6; $$('.axis .t').forEach(s => s.style.visibility = s.getBoundingClientRect().right > now ? 'hidden' : '');
  const nl = $('.nowline'); if (nl) nl.style.left = $('.past').getBoundingClientRect().right - $('.rows').getBoundingClientRect().left - .75 + 'px';
}

const limit = l => `<span class="lim${l.tight ? ' tight' : ''}"><small>${l.name}</small><b class="mono">${l.left}%</b><span class="bar"><i style="width:${l.left}%"></i></span></span>`;

/* quota: same time language, days instead of minutes */
function quota() {
  const known = N.accounts.filter(a => a.known), tip = N.accounts.find(a => a.use), least = [...known].sort((a, b) => a.left - b.left)[0];
  const head = tip ? [t('useReset', {d: stamp(tip.expires)}), t('hasLeft', {n: label(tip), p: both(tip)})] : least ? [t('quotaOk'), t('lowest', {n: label(least), p: both(least)})] : [t('noQuota'), ''];
  if (least && !tip && least.left <= 15) head[0] = t('hasLeft', {n: label(least), p: both(least)}), head[1] = '';
  const far = Math.max(...N.accounts.map(a => Math.max(a.week?.refill || a.refill || 0, a.expiring ? a.expires : 0)), 0), days = Math.min(8, Math.max(4, dayOf(far, N.now))), END = midnight(N.now, days + 1), px = s => Math.min(100, Math.max(0, (s - N.now) / (END - N.now) * 100));
  const grid = lab => Array.from({length: days}, (_, i) => midnight(N.now, i + 1)).map((d, i) => `<span class="dl" style="left:${px(d)}%">${lab ? i ? cap(wday(d)) : cap(t('tomorrow')) : ''}</span>`).join('');
  return `<div class="page"><h1>${esc(head[0])}</h1><p class="sub">${esc(head[1])}</p>
  ${N.accounts.length ? `<div class="ql"><div class="r h"><span>${cap(t('left'))}</span><span>${t('saved')}</span><div class="days">${grid(1)}</div></div>
  ${ranked(N.accounts, N.now).map(a => {
    const ex = a.expiring ? px(a.expires) : 0, fill = a.week || a, re = fill.refill ? px(fill.refill) : 0, near = ex && re < ex && ex - re < 24, l = re > 70 || near && re > 20; // its words go to the side with room
    return `<div class="r${a.low ? ' low' : ''}"><div><div class="nm">${named(a)}${a.active ? `<small>${t('inUse')}</small>` : ''}</div><div class="lims">${limits(a).map(l => `<div class="lim${l.tight ? ' tight' : ''}"><small>${l.name}</small><b class="big mono">${l.left}%</b><span class="bar"><i style="width:${l.left}%"></i></span><small>${esc(full(l, N.now))}</small></div>`).join('') || '<b class="big mono">?</b>'}</div></div>
  <div class="rs">${a.noLogin ? `<em class="soon">${t('loginGone')}</em>` : a.resets ? `${pips(a)}<br>${resets(a)}${a.expiring ? `<em${soon(a, N.now) ? ' class="soon"' : ''}>${esc(until(a, N.now))}</em>` : ''}` : `<span class="mut">${t('none')}</span>`}</div>
  <div class="days">${grid(0)}<i class="ln" style="width:${Math.max(re, ex)}%"></i>${ex ? `<span class="mk x${ex > 80 ? ' l' : ''}" style="left:${ex}%">${ic('you')}<span>${t('resetEnds')}</span></span>` : ''}${fill.refill ? `<span class="mk${l ? ' l' : near ? ' up' : ''}" style="left:${re}%">${ic('done')}<span>${a.week ? t('limit:week') + ' ' : ''}${t('fullAgain')} <b class="mono">${esc(when(fill.refill, N.now, false))}</b></span></span>` : ''}</div></div>`;
  }).join('')}</div>` : ''}</div>`;
}

/* week */
function week() {
  const w = N.week, tot = e => e.done + e.working + e.blocked, all = w.effect.reduce((s, e) => s + tot(e), 0) || 1, max = Math.max(1, ...w.effect.map(tot)), even = w.effect.length ? all / w.effect.length / max * 100 : 0;
  const every = [...w.repeats, ...w.frictions], top = Math.max(1, ...every.map(r => r.count));
  const list = (title, rows) => `<section><h2>${title}</h2>${rows.length ? `<div class="fx h"><span>${t('met')}</span><span>${t('count')}</span><span>${rows.some(r => r.fix) ? t('fix') : ''}</span><span></span></div>` : `<p class="sub">${t('nothing')}</p>`}${rows.slice(0, 8).map(r => `<div class="fx"><span>${esc(r.name)}${r.why ? `<small title="${esc(r.why)}">${esc(r.why)}</small>` : ''}</span><span class="ct"><i style="width:${r.count / top * 76}px"></i><b class="mono">${r.count}</b></span><span title="${esc(r.fix)}"><span class="cl">${esc(r.fix)}</span></span><span class="stt s-${known(r.state) || 'wait'}">${known(r.state) ? ic(r.state) + t('st')[r.state] : ''}</span></div>`).join('')}</section>`;
  const src = N.sources || [];
  return `<div class="page"><h1>${esc(effectNote(w.effect))}</h1><p class="sub">${t('counted')}</p>
  ${w.effect.length ? `<div class="ef"><span class="hd"></span><div class="hd" style="position:relative;height:22px"><span class="el" style="left:${even}%">${t('even')}</span></div><span class="hd rt">${t('share')}</span><span class="hd rt">${t('stuck')}</span>
  ${w.effect.map(e => `<b title="${esc(e.name)}">${esc(e.name)}</b><div class="eb" style="padding:0"><div class="in" style="width:${tot(e) / max * 100}%" title="${e.done} ${t('done')}, ${e.working} ${t('working')}, ${e.blocked} ${t('stuck')}"><i class="k-d" style="flex:${e.done}"></i><i class="k-w" style="flex:${e.working}"></i><i class="k-b" style="flex:${e.blocked}"></i></div><i class="even" style="left:${even}%"></i></div><span class="mono rt">${Math.round(tot(e) / all * 100)}%</span><span class="mono rt" style="color:var(--${e.blocked ? 'bad' : 'mut'})">${e.blocked}</span>`).join('')}
  <div class="lg"><span><i class="k-d"></i>${t('done')}</span><span><i class="k-w"></i>${t('working')}</span><span><i class="k-b"></i>${t('stuck')}</span></div></div>` : ''}
  <div class="two">${list(t('repeated'), w.repeats)}${list(t('frictions'), w.frictions)}</div>
  ${every.some(r => r.state) || w.daily || w.weekly ? `<div class="beat"><h2>${t('loop')}</h2>${['you', 'wait', 'run', 'done'].map(s => `<span>${ic(s)}<b class="mono">${every.filter(r => r.state === s).length}</b>${t('st')[s]}</span>`).join(CHEV)}${w.daily || w.weekly ? `<span class="ms">${t('again')} ${[w.daily && t('daily', {t: w.daily}), w.weekly].filter(Boolean).map(esc).join(', ')}</span>` : ''}</div>` : ''}
  <p class="srcs"><b>${t('sources')}</b>${src.map(s => `<span class="${esc(s.state)}" title="${esc(s.note)}">${s.state === 'ok' ? ic('done') : s.state === 'down' ? ic('bad') : ic('idle')}${esc(s.name)} <span class="mut">${s.state === 'ok' ? hm(s.at) : esc(t(s.state)) + (s.at ? ', ' + t('since', {t: hm(s.at)}) : '')}</span></span>`).join('')}${N.quiet?.length ? `<span class="mut">${t('quietNames')}: ${esc(N.quiet.join(', '))}</span>` : ''}</p></div>`;
}

let online = true;
function chrome() {
  $('.tabs').innerHTML = [['first', t('now')], ['fleet', t('fleet')], ['dates', t('dates')], ['quota', 'Quota'], ['week', t('week')]].map(([v, l]) => `<button role="tab" data-v="${v}" aria-selected="${v === S.view || v === 'first' && home.has(S.view)}">${l}</button>`).join('');
  $('.tabs').setAttribute('aria-label', t('screens')); $('#theme').title = t('theme'); $('#theme').setAttribute('aria-label', t('theme'));
  const bad = online ? (N?.sources || []).filter(s => s.state === 'down') : [], d = $('#down');
  d.hidden = online && (!bad.length || S.view === 'first'); // the first page says it itself
  d.innerHTML = online ? bad.length ? `${ic('bad')}<span>${esc(bad.map(s => s.name).join(', '))}: ${t('down')}</span>` : '' : `${ic('bad')}<span>${t('offline')}${N ? ' ' + t('since', {t: hm(N.now)}) : ''}</span>`;
  d.title = bad.map(s => `${s.name}: ${s.note || ''}`).join('\n');
  syncRing();
  const demo = $('.try'); demo.hidden = !N?.demo; document.body.classList.toggle('demo', !!N?.demo);
  if (N?.demo) demo.innerHTML = `<span>${t('try')}</span>` + [['normal', t('normal')], ['away', t('back8')], ['calm', t('nothingWaits')]].map(([m, l]) => `<button data-mode="${m}" aria-pressed="${N.demo === m}">${l}</button>`).join('');
}
function render() {
  if (!N) return;
  const v = $('#view'), c = cur(); if ((S.view === 'closely' || S.view === 'live') && !c) S.view = 'first'; S.ask = c ? c.id : null; S.order = pending().map(a => a.id);
  if (S.final !== S.ask) S.final = null, S.base = '';
  preview.on = S.pv;
  v.innerHTML = {first: () => first(), asks: () => group('asks'), do: () => group('do'), past: () => group('past'), live, fleet, quota, week, dates: () => dates(N.plan?.dates || [], N.now, S.date, S.says), tasks: () => tasks(N, ic), closely: () => closely(c, N)}[S.view](); chrome();
  const fresh = S.fresh; over.ref = over.ask = undefined; S.just = null; S.fresh = false;
  if (S.view === 'live') {
    const el = $('.words'); if (el) size(el);
    if (fresh) place(); far(); read();
  } else if (S.view === 'fleet') { wires(); inspect(S.insp); }
  else if (S.view === 'first') fit();
}
// A talk opens at its last words, a new decision at its question.
function place() { const c = cur(), b = box(); if (!b) return; if (c && talkOf(c).length) toEnd(); else b.scrollTop = 0; }
// an answer that was taken back, or that the server did not take
function reopen(a) { if (!a) return; delete a.answer; if (a.fold === 'answered') delete a.fold; }
/* a new snapshot must not disturb what the person is doing */
function update(s) {
  const start = !N, before = N; N = s;
  // The rows of the work file that wait are decisions like the others here, and
  // all of them stand in the order of the first page.
  const at = new Map([...s.first.asks, ...s.first.do, ...s.first.past].filter(r => r.ask).map((r, i) => [r.ask, i]));
  for (const {ask} of s.plan?.work || []) if (ask && at.has(ask.id)) s.asks.push(ask.chore ? {...ask, opts: [{l: t('didIt'), d: t('didItWhy', {a: ask.agent}), reply: t('didReply')}]} : ask);
  s.asks.sort((a, b) => (at.get(a.id) ?? 1e9) - (at.get(b.id) ?? 1e9));
  // What was done here a moment ago wins over a snapshot from before it.
  for (const [id, m] of Object.entries(S.mine)) {
    const a = dec(id); if (!a || s.now > m.at || a.rev !== m.rev) delete S.mine[id];
    else if (m.answer) { a.answer ||= m.answer; if (m.answer.kind) a.fold = 'answered'; } else reopen(a);
  }
  if (start) return render(), hash();
  const open = S.ask && dec(S.ask);
  if (!open || !isOpen(open)) { // answered somewhere else, or gone
    S.ask = beside(S.order, S.ask); if (S.view === 'closely') S.view = 'live';
  }
  const now = S.ask && dec(S.ask);
  if (now?.fold && !['closed', 'putOff', 'answered', 'note'].includes(now.fold)) S.folds[now.fold] = true; // a refresh never takes the card away
  // What was typed or picked for the old text must not answer the new one.
  const moved = before.asks.filter(a => dec(a.id) && dec(a.id).rev !== a.rev);
  if (moved.some(a => a.id === S.ask)) last = Date.now();
  if (moved.some(a => a.answer?.state === 'pending' || a.id === S.final)) toast(t('err').stale);
  if (moved.some(a => a.id === S.final)) S.final = null;
  const f = document.activeElement, dated = f?.matches?.('.add input'), typing = f?.matches?.('.words') && f.id, sel = (typing || dated) && [f.selectionStart, f.selectionEnd], ref = f?.dataset?.ref, held = f?.dataset?.row, card = f?.classList.contains('open');
  const chat = box()?.scrollTop, end = S.view === 'live' && atEnd(), page = $('.page')?.scrollTop, raw = $('.raw')?.scrollTop, low = $('.words')?.scrollTop, id = open && isOpen(open) ? S.ask : null, hover = over.ref;
  render();
  const same = S.ask === id;
  if (S.view === 'live') { if (!same) place(); else if (end && talkOf(cur()).length) toEnd(); else if (chat != null) box().scrollTop = chat; far(); }
  if ($('.raw') && raw) $('.raw').scrollTop = raw;
  if ($('.page') && page) $('.page').scrollTop = page;
  if (typing && same && $('#' + typing)) { const e = $('#' + typing); e.focus({preventScroll: true}); e.setSelectionRange(...sel); e.scrollTop = low; }
  else if (dated) { const e = $('.add input'); e.focus({preventScroll: true}); e.setSelectionRange(...sel); }
  else if (card || typing) ready();
  else if (held) focusRow(held);
  else if (ref) $$('[data-ref]').find(e => e.dataset.ref === ref)?.focus({preventScroll: true});
  if (S.view === 'fleet') { if (hover) { over.ref = hover; inspect(hover); } wires(); }
}
const ready = () => $('.ask.open')?.focus({preventScroll: true});

let timer;
function toast(text, undo, secs = 6) {
  const el = $('#toast'); el.innerHTML = `<span>${esc(text)}</span>${undo ? `<button data-undo>${t('undo')}<kbd>Z</kbd></button>` : ''}`; el.hidden = false;
  clearTimeout(timer); timer = setTimeout(() => el.hidden = true, secs * 1000);
}
let last = 0;
function choose(i) {
  const a = cur(), o = a?.opts?.[i]; if (!o) return;
  // the next card opens under the pointer: the second half of a double click must not answer it
  if (Date.now() - last < 450) return;
  if (o.input) return openFinal(o.reply + ' ', o.reply); // only an answer once the value is typed
  decide(a, o.reply);
}
// An undo must not reach the server before the answer it takes back.
let turn = Promise.resolve();
const inTurn = (what, body) => turn = turn.then(() => post(what, body));
// a way out is an answer like the others, so it can be taken back
function wayOut(kind) {
  const a = cur(); if (!a || S.final || Date.now() - last < 450) return;
  decide(a, t(kind + 'Reply'), kind);
}
async function decide(a, text, kind) {
  last = Date.now(); S.back = null;
  const id = a.id, order = pending().map(a => a.id), send = N.can.deliver, before = {id, draft: S.draft[id], words: S.final === id && S.words[id]};
  // The copy starts here, while the press still allows it. The page does not
  // wait for it: a refresh in between would change what "next" means.
  const copied = send || copy(text + (a.context ? ` (${a.context.replace(/\s+/g, ' ')})` : ''));
  a.answer = {text, at: N.now, state: send ? 'pending' : 'copied', kind}; if (kind) a.fold = 'answered'; S.mine[id] = {rev: a.rev, answer: a.answer, at: Infinity};
  S.past.push(before); S.draft[id] = ''; delete S.words[id]; S.just = a.agent; S.final = null; S.base = '';
  const next = S.ask = beside(order, id); S.pv = -1; S.insp = null; S.sheet = false; S.fresh = true;
  render(); ready();
  inTurn('answer', {id, rev: a.rev, text, kind}).then(r => {
    if (r && !r.err) { if (S.mine[id]?.answer) S.mine[id].at = Math.floor(Date.now() / 1000); return; }
    delete S.mine[id]; reopen(dec(id)); restore(before);
    if (r?.err && S.ask === next) S.ask = id;
    render(); toast(t('err')[r?.err] || t('err').net);
  });
  if (!await copied) toast(t('copyFail') + ': ' + cut(text, 60), true);
  else if (S.mine[id]?.answer || dec(id)?.answer) toast(kind ? t(kind + 'Done') + (send ? '' : '. ' + t('copied')) : (send ? t('sending') : t('copied')) + ': ' + cut(text, 28), true, send ? N.can.undo * (dec(id)?.form?.undo === 'no' ? 3 : 1) : 6);
}
// a card comes back as it was left
function restore(b) {
  S.past = S.past.filter(x => x !== b);
  if (b.draft) S.draft[b.id] ||= b.draft;
  if (b.words) S.words[b.id] = b.words;
}
async function undo(id) {
  $('#toast').hidden = true; last = 0;
  if (!id && S.back) { const f = S.back; S.back = null; return f(); }
  id ||= S.past.at(-1)?.id;
  const a = id && dec(id), was = S.past.findLast(x => x.id === id); if (!a?.answer || a.answer.state === 'sent' || a.answer.state === 'sending') return;
  if (was) restore(was);
  const mine = S.mine[id] = {rev: a.rev, answer: null, at: Infinity}; reopen(a); if (a.fold) S.folds[a.fold] = true;
  S.ask = id; S.final = was?.words ? id : null; S.base = ''; S.insp = null; S.view = 'live'; S.fresh = true; render(); ready();
  if (await inTurn('undo', {id})) mine.at = Math.floor(Date.now() / 1000);
  else { if (S.mine[id] === mine) delete S.mine[id]; toast(t('err').net); }
}
function pick(id) {
  if (S.view !== 'live' || id !== cur()?.id) mark();
  S.view = 'live'; S.ask = id; S.pv = -1; S.insp = null; S.final = null; S.sheet = false; S.list = false; S.fresh = true; render(); ready();
}
// dates: the server reads the line, so the terminal and the page mean the same
let looking;
function look() {
  const raw = S.date.trim(); clearTimeout(looking);
  looking = setTimeout(async () => {
    const d = raw && await post('dates', {event: 'look', raw});
    if (raw !== S.date.trim()) return;
    S.says = d ? dateLine(d) : ''; const el = $('.dates>.says'); if (el) el.innerHTML = S.says;
  }, 120);
}
async function addDate() {
  const raw = S.date.trim(); if (!raw) return;
  const d = await post('dates', {raw}); if (!d) return toast(t('err').net);
  if (S.date.trim() === raw) { S.date = S.says = ''; const e = $('.add input'); if (e) e.value = ''; $('.dates>.says')?.replaceChildren(); }
  took(t('dateAdded') + ': ' + d.title, () => post('dates', {event: 'gone', id: d.id}));
}
async function endDate(id) {
  const d = (N.plan?.dates || []).find(d => d.id === id);
  if (!d || !await post('dates', {event: 'done', id})) return toast(t('err').net);
  took(t('dateDone') + ': ' + d.title, () => post('dates', {event: 'back', id}));
}
const HOLD = 8; // seconds to take a date back
function took(text, back) { S.back = back; toast(cut(text, 60), true, HOLD); setTimeout(() => { if (S.back === back) S.back = null; }, HOLD * 1000); }
function go(v, insp = null) {
  if (v !== S.view) mark();
  S.view = v; S.insp = insp; S.sheet = !!insp; S.list = false; S.fresh = true; scrollTo(0, 0); render();
}

/* the ring of the phone layout, and the way back it needs */
function mark() { // beside each other the card and a page are both in sight, so only the phone has a way back
  if (phone()) S.trail = [...S.trail.slice(-19), {view: S.view, ask: S.ask, final: S.final, base: S.base, y: scrollY}];
}
// the last place that is still there and not this one
function before() {
  const open = pending();
  return S.trail.findLastIndex(s => {
    const card = s.view === 'live' || s.view === 'closely';
    return !(card && s.ask && !open.some(a => a.id === s.ask)) && (s.view !== S.view || card && s.ask !== S.ask);
  });
}
function back() {
  if (S.view === 'live' && S.final) return endFinal();
  if (S.view === 'fleet' && S.insp) { S.insp = null; return sheet(); }
  const i = before(), s = S.trail[i] || {view: 'first', ask: S.ask, y: 0};
  S.trail = S.trail.slice(0, Math.max(0, i));
  Object.assign(S, {view: s.view, ask: s.ask || S.ask, final: s.final && S.words[s.final] != null ? s.final : null, base: s.base || '', pv: -1, insp: null, sheet: false, fresh: false});
  render(); scrollTo(0, s.y);
}
ring(() => {
  const open = v => () => go(v), p = N ? pending() : [], c = N && cur();
  return [
    {icon: BACK, word: cap(t('goBack')), name: cap(t('goBack')), off: !N || S.view === 'first' && before() < 0, run: back},
    {icon: RUNS, word: t('ringTasks'), name: t('ringTasksLong'), off: !N || S.view === 'tasks', run: open('tasks')},
    {icon: READ, word: t('ringRead'), name: t('ringReadLong'), off: !c || S.view === 'closely', run: open('closely')},
    {icon: LEFT, word: t('quotaName'), name: t('quotaName'), off: !N || S.view === 'quota', run: open('quota')},
    {icon: LOAD, word: cap(t('reload')), name: cap(t('reload')), off: !online, run: async () => toast(await post('reload') ? cap(t('reloading')) : t('err').net, false, 2)},
    {icon: NEXT, word: t('ringNext'), name: t('ringNextLong'), off: p.length < (S.view === 'live' ? 2 : 1), run: () => pick(S.view === 'live' ? p[(p.indexOf(c) + 1) % p.length].id : c.id)}];
});

document.addEventListener('click', async e => {
  const b = e.target.closest('button'); if (!b || !N) return;
  const d = b.dataset;
  if (d.v) go(d.v);
  else if (d.mode) { Object.assign(S, {ask: null, insp: null, sheet: false, final: null, draft: {}, words: {}, sent: {}, mine: {}, past: [], awayOpen: false, folds: {}}); $('#toast').hidden = true; await post('demo', {event: d.mode}); go('first'); }
  else if (b.id === 'theme') theme();
  else if (b.id === 'down') go('week');
  else if (d.opt) choose(+d.opt);
  else if (d.pv) { S.pv = b.matches('.fl.on') && S.pv === +d.pv ? -1 : +d.pv; preview.on = null; preview(S.pv); $(`[data-pv="${d.pv}"]`)?.focus({preventScroll: true}); }
  else if ('list' in d) { if (d.list) { S.folds[d.list] = !S.list || !S.folds[d.list]; S.list = S.folds[d.list]; } else S.list = !S.list; keep(); }
  else if ('top' in d) box().scrollTo({top: 0, behavior: 'smooth'});
  else if ('ends' in d) endDate(d.ends);
  else if (d.row) openRow(d.row);
  else if (d.shut) shut(d.shut);
  else if (d.chip) tell(cur(), d.chip);
  else if ('again' in d) again(d.again);
  else if (d.way) wayOut(d.way);
  else if ('final' in d) openFinal();
  else if ('take' in d) take();
  else if ('back' in d) endFinal();
  else if ('raw' in d) { const a = cur(); S.raw[a.id] = !S.raw[a.id]; keep(); }
  else if (d.redo) undo(d.redo);
  else if (d.fold) { S.folds[d.fold] = !S.folds[d.fold]; keep(); }
  else if ('undo' in d) undo();
  else if ('stuck' in d) go('fleet', 'task|' + N.tasks.find(k => k.state === 'bad').id);
  else if (b.classList.contains('awh')) { S.awayOpen = !S.awayOpen; b.parentNode.classList.toggle('o', S.awayOpen); }
  else if (b.classList.contains('seen')) { const key = awayKey(); (N.marks ||= []).push(key); render(); post('mark', {key, until: -1}); }
  else if (b.classList.contains('closeI')) { S.insp = null; sheet(); }
  else if (d.ref) {
    const id = d.ref.startsWith('ask|') && d.ref.slice(4), q = id && dec(id);
    if (q && isOpen(q) && id !== cur()?.id) return pick(id);
    if (q && isOpen(q)) return pick(id);
    if (S.view === 'live') return go('fleet', d.ref);
    S.insp = S.insp === d.ref ? null : d.ref; sheet();
  }
});
// draw again, and stay where he reads
function keep() { const y = box()?.scrollTop; render(); if (y != null && box()) box().scrollTop = y; far(); }
function sheet() { S.sheet = !!S.insp; $('.fleet')?.classList.toggle('sheet', S.sheet); over.ref = undefined; inspect(S.insp); }
// the card closes, and its row is there again
function leave() { const id = S.ask; go('first'); focusRow(id); }
// The arrows walk the rows of a page, and the space bar closes one whose day has passed.
function onRows(e, k) {
  const list = $$('.fr'), i = list.indexOf(document.activeElement), by = {arrowdown: 1, arrowup: -1}[k];
  if (k === 'j') return go('past');
  if (k === 'escape') return S.view === 'first' ? undefined : go('first');
  if (by && list.length) { e.preventDefault(); list[i < 0 ? by > 0 ? 0 : list.length - 1 : Math.min(Math.max(i + by, 0), list.length - 1)].focus(); }
  else if (k === ' ' && S.view === 'past' && i >= 0) { e.preventDefault(); shut(list[i].dataset.row); }
}
const over = e => {
  if (N && S.view === 'live') { const o = e.target.closest?.('.opt'); if (o) preview(+o.dataset.opt); else if (!e.target.closest?.('.pic,.flows')) preview(S.pv); }
  if (!N || S.view !== 'fleet' || phone()) return;
  const b = e.target.closest?.('[data-ref]'), l = e.target.closest?.('[data-loss]'), rows = $('.rows');
  const id = b?.dataset.ref.startsWith('ask|') ? b.dataset.ref.slice(4) : null, q = id && dec(id), on = q && isOpen(q) ? id : null;
  $$('.seg').forEach(s => s.classList.toggle('flash', !!l && /bad|you/.test(s.dataset.s)));
  rows.classList.toggle('dimming', !!on && N.agents.some(a => a.name === q.agent));
  $$('.lane').forEach(x => x.classList.toggle('hot', !!on && x.dataset.lane === q.agent));
  if (over.ask !== on) { over.ask = on; wires(on); }
  if (e.target.closest?.('.insp')) return; // the pointer may travel into the details
  const ref = b && !on ? b.dataset.ref : S.insp;
  if (over.ref !== ref) { over.ref = ref; inspect(ref); }
};
document.addEventListener('mouseover', over);
document.addEventListener('focusin', e => { if (e.target.matches(':focus-visible')) over(e); });
document.addEventListener('submit', e => { e.preventDefault(); if (e.target.matches('.add')) addDate(); else if (e.target.matches('.field')) submit(); });
document.addEventListener('input', e => { if (e.target.matches('.add input')) { S.date = e.target.value; look(); } else if (e.target.matches('.words')) { S[e.target.id === 'final' ? 'words' : 'draft'][cur().id] = e.target.value; size(e.target); } });
document.addEventListener('keydown', e => {
  if (!N) return;
  if (e.target.matches?.('.add input')) { if (e.key === 'Escape') e.target.blur(); return; }
  if (e.target.matches?.('textarea')) {
    if (e.key === 'Escape') ready();
    // Enter also ends an input method composition; only a finished word may send
    else if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) { e.preventDefault(); if (e.target.id === 'final') ready(); else submit(); } // Enter never takes the sentence
    return;
  }
  if (e.metaKey || e.ctrlKey || e.altKey || e.repeat && !/^Arrow/.test(e.key)) return;
  const k = e.key.toLowerCase(), v = {b: 'first', s: 'asks', '.': 'do', a: 'fleet', d: 'dates', q: 'quota', n: 'week'}[k];
  if (v) return go(v);
  if (k === 't') return theme();
  if (k === 'z') return undo();
  if (k === '+' || k === '=') { e.preventDefault(); go('dates'); return $('.add input').focus(); }
  if (S.view === 'fleet' && k === 'escape') { S.insp = null; sheet(); }
  if (S.view !== 'live') return onRows(e, k);
  if (k === 'escape') { if (S.final) return endFinal(); if (!S.list) return leave(); S.list = false; keep(); }
  const p = pending(); if (!p.length) return;
  const mv = {arrowdown: 1, j: 1, arrowup: -1, k: -1}[k];
  if (mv) { e.preventDefault(); const i = p.indexOf(cur()); pick(p[(i + mv + p.length) % p.length].id); }
  // choosing can move focus into the field; the digit must not land there
  else if (/^[1-9]$/.test(k)) { e.preventDefault(); if (!S.final) choose(k - 1); }
  else if (k === 'c') { e.preventDefault(); if (S.final) take(); else openFinal(); }
  else if (k === 'x' || k === 'w') { e.preventDefault(); wayOut(k === 'x' ? 'skip' : 'rewrite'); }
  else if (k === '/') { e.preventDefault(); $('.words')?.focus(); }
});
addEventListener('resize', () => {
  if (!N) return;
  if (S.view === 'first' && (!phone() || innerWidth !== S.wide)) render(); // the bar of a phone comes and goes while he scrolls
  S.wide = innerWidth;
  if (!phone()) { S.trail = []; if (S.view === 'tasks' || S.view === 'closely') go('first'); } // they are screens of the phone layout
  if (S.view === 'fleet') wires();
});
document.addEventListener('scroll', far, true);
document.addEventListener('visibilitychange', () => N && read());
// a link from the strip opens one decision
function hash() {
  const m = location.hash.match(/^#ask=(.+)$/); if (!m) return;
  const id = decodeURIComponent(m[1]), a = N && dec(id); history.replaceState(null, '', '/');
  if (a && isOpen(a)) { S.view = 'live'; if (a.fold) S.folds[a.fold] = true; pick(id); }
}
addEventListener('hashchange', hash);
listen(update, on => { if (on !== online) { online = on; chrome(); } });
document.fonts?.ready.then(() => N && S.view === 'fleet' && wires());
chrome();
