import {$, $$, esc, brk, cut, cap, t, hm, dur, span, midnight, dayOf, day, dayName, when, wday, lang, SHAPE, isOpen, effectNote, known, linkName, isQuestion, copy, post, listen, store, theme} from './common.js';
import {draw} from './pic.js';
import {dates, line as dateLine} from './dates.js';

const phone = () => matchMedia('(max-width:960px)').matches;
const ic = s => `<svg class="ic s-${esc(s)}" viewBox="0 0 14 14" aria-hidden="true">${SHAPE[s] || ''}</svg>`;
const line = p => `<svg viewBox="0 0 14 14" aria-hidden="true"><path d="${p}" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>`;
const OUT = line('M5 3H3v8h8V9M8 2.5h3.5V6M11.5 2.5L6.5 7.5'), SEND = line('M7 12V2.5M3 6.3l4-4 4 4');
const TALK = line('M2 3h10v7H7l-3 2.2V10H2z').replace('<svg', '<svg class="talked"'), REDO = line('M2.5 5.5h6a3 3 0 0 1 0 6H6M5 3L2.5 5.5 5 8').replace('<svg', '<svg class="re"');
const CHEV = '<svg class="chev" viewBox="0 0 12 12" aria-hidden="true"><path d="M4 2l4 4-4 4" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"/></svg>';
const FOLDS = ['more', 'old', 'loose', 'rest', 'putOff', 'closed', 'answered'];

let N; // the last snapshot
const S = {view: 'live', ask: null, insp: null, sheet: false, need: null, draft: {}, talk: {}, raw: {}, folds: {}, awayOpen: false, just: null, past: [], fresh: true, pv: -1, date: '', says: '', back: null};

const dec = id => N.asks.find(a => a.id === id);
const listed = () => N.asks.filter(a => !a.fold || S.folds[a.fold]);
const pending = () => listed().filter(isOpen);
const cur = () => pending().find(a => a.id === S.ask) || pending().find(a => !a.fold);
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

/* live */
function live() {
  const n = N.asks.filter(a => (!a.fold || a.fold === 'more') && isOpen(a)).length, stuck = N.tasks.filter(k => k.state === 'bad'), sums = {};
  N.agents.forEach(a => a.segs.forEach(s => { if (s.s === 'bad' || s.s === 'you') { const k = s.s === 'you' ? t('forYou') : s.cause || t('stuck'); sums[k] = (sums[k] || 0) + s.t - s.f; } }));
  const total = Object.values(sums).reduce((p, q) => p + q, 0), running = N.agents.some(a => a.state === 'run');
  const later = N.tasks.filter(k => k.until && dayOf(k.until, N.now) > 1).map(k => dayOf(k.until, N.now)), third = later.length && later.every(d => d === later[0]) && later[0] < 7 ? cap(dayName(midnight(N.now, later[0]), N.now, true)) : t('later');
  const quota = N.accounts.length > 0;
  return `<div class="live${S.sheet ? ' sheet' : ''}${N.agents.length > 7 ? ' tall' : ''}">
  <div class="status">
    ${n ? `<span class="m">${ic('you')}<span><b class="s-you">${n}</b> ${t('waitYou')}</span></span>` : ''}
    ${stuck.length ? `<button data-stuck>${ic('bad')}<span><b class="s-bad">${stuck.length}</b> ${t('stuck')}</span></button>` : ''}
    ${N.agents.length ? running || stuck.length ? `<span class="ok">${ic('done')}${t(N.rest)}</span>` : `<span class="ok">${ic('wait')}${t(N.rest)}</span>` : ''}
  </div>
  ${away()}
  <aside class="side" aria-label="${t('decisions')}">${queue(n)}</aside>
  <div class="loss">${total ? `<button data-loss title="${esc(Object.entries(sums).map(([k, v]) => k + ' ' + dur(v)).join(', ') + ', ' + t('lostTip', {n: N.agents.length, t: hm(N.from)}))}">${N.agents.some(a => a.segs.some(s => s.s === 'bad')) ? '<i class="sw s-bad"></i>' : ''}${N.agents.some(a => a.segs.some(s => s.s === 'you')) ? '<i class="sw s-you"></i>' : ''}<span>${t('lost')} <b class="mono">${dur(total)}</b></span></button>` : ''}</div>
  <section class="lanes" aria-label="${t('timeline')}">
    <div class="axis mono"><div></div><div class="ax">${hours(2).map(h => `<span class="t" style="left:${x(h)}%">${hm(h)}</span>`).join('')}<span class="nowt">${hm(N.now)}</span></div><div class="f"></div><div class="f">${cap(t('tomorrow'))}</div><div class="f">${esc(third)}</div></div>
    <div class="rows">${N.agents.map(lane).join('') || `<div class="none"><b>${t('noFleet')}</b><p>${t('noFleetHint')}</p></div>`}${N.agents.length ? '<i class="nowline"></i>' : ''}</div>
  </section>
  ${quota ? `<button class="qbar" data-v="quota" aria-label="${t('openQuota')}" style="--n:${Math.min(N.accounts.length, 5)}">${N.accounts.slice(0, 5).map(a => `<span class="qa${a.low ? ' low' : ''}"><span class="n">${esc(a.name)}</span><span class="mono">${a.known ? a.left + '%' : '?'}</span><span class="bar"><i style="width:${a.known ? a.left : 0}%"></i></span><span class="ex">${a.resets ? pips(a) : t('noReset')}${a.expiring ? `<span>${t(a.low ? 'useBefore' : 'ends')} ${day(a.expires - 1)}</span>` : ''}</span></span>`).join('')}</button>` : `<div class="qbar none">${t('noQuota')}</div>`}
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
  return `<section class="away${S.awayOpen ? ' o' : ''}" aria-label="${t('away')}"><button class="awh">${t('away')}<br class="b"> ${span(N.away.to - N.away.from)}<span>${all.length} ${t('finished')}</span>${CHEV}</button>${top.map(d => `<button class="d" data-ref="done|${esc(doneKey(d))}">${ic('done')}<span><b>${esc(d.name)}</b> <span class="mono mut">${hm(d.at)}</span><br><span class="mut">${esc(d.text)}</span></span></button>`).join('')}${'<span></span>'.repeat(3 - top.length)}<button class="seen">${t('seen')}${all.length > 3 ? ` <span class="mut">+${all.length - 3}</span>` : ''}</button></section>`;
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
    cols[0] += `<button class="fi gatey${q === c0 ? ' cur' : ''} s-${o ? 'you' : 'done'}" data-n="${asks.length > 1 ? 41 - (29 - n * 24) + 1 : 0}" style="bottom:${asks.length > 1 ? 29 - n * 24 : 18}px" aria-label="${esc(q.q)}" data-ref="ask|${esc(q.id)}">${ic(o ? 'you' : 'done')}<em>${esc(o ? span(N.now - q.since) : q.answer.text)}${rest ? ` <span class="plus">+${rest}</span>` : ''}</em></button>`;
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
  const v = a.answer, talked = (a.thread || []).length ? TALK : '';
  if (v && v.state !== 'failed') return `<button class="ask row done" data-redo="${esc(a.id)}" title="${v.state === 'sent' || v.state === 'sending' ? t('sent') : t('change')}">${ic('done')}<span>${t({sent: 'sent', sending: 'sending', pending: 'sending'}[v.state] || 'chosen')}: <b>${esc(v.text)}</b></span>${talked}<small>${esc(cut(short(a), 26))}</small>${v.state === 'copied' || v.state === 'pending' ? REDO : ''}</button>`;
  return `<button class="ask row" data-ask="${esc(a.id)}" data-ref="ask|${esc(a.id)}" title="${esc(a.q)}">${v ? ic('bad') : ''}<span>${v ? t('failed') + ': ' : ''}${esc(short(a))}</span>${talked}${a.mins >= 5 ? `<span class="mono">${t('min', {n: a.mins})}</span>` : ''}</button>`;
}
function queue(n) {
  const c = cur(), short = twice(), list = N.asks.filter(a => !a.fold);
  let h = n ? `<div class="sh">${ic('you')}<span><b>${n}</b> ${t('waitYou')}</span>${n > 1 ? '<kbd>↑ ↓</kbd>' : ''}</div>` : '';
  if (!n) {
    const next = N.tasks.filter(k => k.until > N.now).sort((a, b) => a.until - b.until).slice(0, 5);
    h += `<div class="calm">${ic('done')}<h2>${t('calm')}</h2>${next.map(k => `<button class="nx" data-ref="task|${esc(k.id)}"><span class="mono">${esc(when(k.until, N.now))}</span><b>${esc(k.name)}</b></button>`).join('')}</div>`;
  }
  const one = a => a === c ? card(a) : row(a, short);
  h += list.map(one).join('');
  for (const f of FOLDS) {
    const g = N.asks.filter(a => a.fold === f); if (!g.length) continue;
    const o = !!S.folds[f];
    h += `<button class="ask row fold${o ? ' o' : ''}" data-fold="${f}" aria-expanded="${o}">${CHEV}<span>${g.length} ${t(f)}</span></button>${o ? g.map(one).join('') : ''}`;
  }
  return h;
}

function card(a) {
  const off = !N.can.ask, links = (a.links || []).slice(0, 2);
  return `<article class="ask open${S.fresh ? ' in' : ''}" data-ask="${esc(a.id)}" tabindex="-1" aria-label="${esc(a.q)}"><h2>${brk(a.q)}</h2>
  ${a.pic ? `<div class="pic">${picture(a, S.pv)}</div>` : ''}
  ${a.what ? `<p class="what">${brk(a.what)}</p>` : ''}${a.waits ? `<p class="what"><b>${t('onHold')}:</b> ${esc(a.waits)}</p>` : ''}
  ${a.due > N.now ? `<p class="what due">${t('answerBy')} ${esc(when(a.due, N.now))}</p>` : ''}
  ${a.answer?.state === 'failed' ? `<p class="what fail">${t('failed')}: ${esc(a.answer.text)}</p>` : ''}
  ${a.opts ? `<div class="opts">${a.opts.map((o, i) => `<button class="opt${o.rec ? ' rec' : ''}" data-opt="${i}">${i < 9 ? `<kbd>${i + 1}</kbd>` : '<kbd></kbd>'}<b>${esc(o.l)}</b>${o.d ? `<span>${esc(cap(o.d))}</span>` : ''}${o.rec ? `<span class="why">${t('recommended')}${o.why ? ': ' + esc(o.why) : ''}</span>` : ''}</button>`).join('')}</div>` : ''}
  ${a.recommend ? `<p class="what say"><b>${t('suggests')}:</b> ${esc(a.recommend)}</p>` : ''}
  <div class="goes">${links.map(l => `<a class="go" href="${esc(l.url)}" target="_blank" rel="noopener noreferrer">${linkName({url: l.url, label: /^[#\w.-]{1,40}$/.test(l.label) || l.label.length < 30 ? l.label : t('open')})}${OUT}</a>`).join('')}${a.raw ? `<button class="go" data-raw>${S.raw[a.id] ? t('hideRecord') : t('record')}</button>` : ''}</div>
  ${S.raw[a.id] ? `<pre class="raw">${esc(a.raw)}${a.cut ? `\n[${t('cutText')}]` : ''}</pre>` : ''}
  <div class="thread" aria-live="polite">${turns(a)}</div>
  <div class="need" hidden></div>
  <form class="field"><textarea name="q" rows="1" maxlength="2000" aria-label="${off ? t('replyHint') : t('askHint')}" placeholder="${off ? t('replyHint') : t('askHint')}">${esc(S.draft[a.id] || '')}</textarea><kbd>/</kbd><button aria-label="${off ? t('reply') : t('ask')}">${SEND}</button></form>
  ${off ? `<p class="offnote">${t('askOff')}</p>` : `<div class="chips">${chips(a)}</div>`}</article>`;
}
// what a choice changes stands next to how it is now
function picture(a, pv) {
  if (!a.opts?.[pv] || !a.pic.choices[pv]) pv = -1;
  return `<div class="pvs">${[{l: t('asIs')}, ...a.opts].map((o, i) => `<button data-pv="${i - 1}" aria-pressed="${i - 1 === pv}">${i ? i + ' ' : ''}${esc(o.l)}</button>`).join('')}</div>${draw(a.pic, pv)}<p class="says">${pv >= 0 ? esc(a.pic.choices[pv].say || '') : ''}</p>`;
}
function preview(pv) {
  const el = $('.pic'), a = cur(); if (!el || !a?.pic || preview.on === pv) return;
  preview.on = pv; el.innerHTML = picture(a, pv);
}
// The answers live on the server. What is typed or on its way lives here.
const talkOf = a => [...(a.thread || []).map(x => ({...x, kind: x.err ? 'err' : 'qa'})), ...(S.talk[a.id] || [])];
// two at a time: the next suggestion takes the place of the one just used
const chips = a => (a.chips || t('chips')).filter(q => !talkOf(a).some(x => x.q === q)).slice(0, 2).map(q => `<button data-chip="${esc(q)}">${esc(q)}</button>`).join('');
function turns(a) {
  const T = talkOf(a);
  return T.map((x, i) => {
    const old = i < T.length - 1 && !(S.turn === a.id + i) && x.kind !== 'wait';
    const body = old ? '' : {
      wait: () => `<p class="think">${t('thinking')}<i></i><i></i><i></i></p>`,
      qa: () => `<p>${esc(x.a)}</p>${x.src ? `<small>${t('per')} ${esc(x.src)}</small>` : ''}`,
      err: () => `<p class="mut">${t('err')[x.err] || t('err').failed}</p><button class="use quiet" data-use="${i}">${t('useIt')}</button>`,
      cmd: () => `<button class="use" data-use="${i}">${t('useIt')}</button><button class="asq" data-asq="${i}">${t('asking')}</button>`
    }[x.kind]();
    return `<div class="turn${old ? ' old' : ''}"><button class="me" data-turn="${i}">${esc(x.q)}</button>${body}</div>`;
  }).join('');
}

/* the ask field */
function talk(a, jump) {
  if (S.view !== 'live' || cur()?.id !== a.id) return;
  const el = $('.thread'); el.innerHTML = turns(a); if ($('.chips')) $('.chips').innerHTML = chips(a);
  const sd = $('.side'), over = $('.ask.open').getBoundingClientRect().bottom - sd.getBoundingClientRect().bottom;
  if (!phone() && over > 0) sd.scrollTop += over;
  if (jump !== false) tail(el);
  wires();
}
const tail = el => { if (el?.lastElementChild) el.scrollTop = el.lastElementChild.offsetTop - el.offsetTop - 5; };
async function ask(a, q) {
  const mine = {q, kind: 'wait'}, id = a.id;
  S.talk[id] = [...(S.talk[id] || []).filter(x => x.kind === 'wait'), mine]; S.turn = null; talk(a);
  const r = await post('ask', {id, text: q}), now = dec(id);
  if (r && r.err !== 'off' && r.err !== 'busy') { // the server kept it
    S.talk[id] = S.talk[id].filter(x => x !== mine);
    if (now && !(now.thread || []).some(x => x.at === r.at && x.q === r.q)) (now.thread ||= []).push(r);
  } else Object.assign(mine, {kind: 'err', err: r?.err || 'net'});
  if (now) talk(now);
}
function submit() {
  const a = cur(), el = $('.field textarea'), q = el?.value.trim(); if (!a || !q) return;
  if (S.need && !isQuestion(q)) return decide(a, S.need + ' ' + q);
  if (!N.can.ask) return decide(a, q);
  el.value = S.draft[a.id] = ''; size(el);
  if (isQuestion(q)) return ask(a, q);
  (S.talk[a.id] ||= []).push({q, kind: 'cmd'}); S.turn = null; talk(a);
}
function size(el) { el.style.height = ''; if (el.scrollHeight > el.clientHeight) el.style.height = Math.min(el.scrollHeight, 92) + 'px'; }
function need(reply, focus) {
  S.need = reply; const n = $('.need'); if (!n) return;
  n.hidden = !reply; n.innerHTML = reply ? `<span>${t('yourReply')}: <b>${esc(reply)}</b></span><button data-unneed>${t('drop')}</button>` : '';
  const f = $('.field textarea'); f.placeholder = reply ? t('thenEnter') : N.can.ask ? t('askHint') : t('replyHint');
  const a = cur(); $$('.opt').forEach((b, i) => b.classList.toggle('on', !!reply && a.opts[i].reply === reply));
  if (reply && focus) f.focus();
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

/* wire: out of the card, down the gutter, under the lane's name, to the stretch it holds up */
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
    const past = $('.past', l).getBoundingClientRect(), lb = l.getBoundingClientRect(), small = phone(), gb = g?.getBoundingClientRect();
    const y = small ? past.bottom - box.top - 10 : gb ? gb.top + gb.height / 2 - box.top : lb.bottom - box.top - 30;
    const at = x(c.since), x0 = past.left - box.left + past.width * Math.max(0, at) / 100, xn = past.right - box.left;
    if (!small) {
      const side = $('.side').getBoundingClientRect(), k = $$('[data-ask]').find(e => e.dataset.ask === c.id)?.getBoundingClientRect();
      if (k) {
        const yc = Math.min(Math.max(k.top + (c === cur() ? 30 : k.height / 2), side.top + 8), side.bottom - 8) - box.top;
        out += `<path d="M${side.right - box.left} ${yc}H${lb.left - box.left - 9}V${y}H${x0}" stroke-width="1.5"/>`;
      }
    }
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

/* quota: same time language, days instead of minutes */
function quota() {
  const known = N.accounts.filter(a => a.known), tip = N.accounts.find(a => a.use), least = [...known].sort((a, b) => a.left - b.left)[0];
  const head = tip ? [t('useReset', {d: day(tip.expires - 1)}), t('hasLeft', {n: tip.name, p: tip.left})] : least ? [t('quotaOk'), t('lowest', {n: least.name, p: least.left})] : [t('noQuota'), ''];
  if (least && !tip && least.left <= 15) head[0] = t('hasLeft', {n: least.name, p: least.left}), head[1] = '';
  const far = Math.max(...N.accounts.map(a => Math.max(a.refill || 0, a.expiring ? a.expires : 0)), 0), days = Math.min(8, Math.max(4, dayOf(far, N.now))), END = midnight(N.now, days + 1), px = s => Math.min(100, Math.max(0, (s - N.now) / (END - N.now) * 100));
  const grid = lab => Array.from({length: days}, (_, i) => midnight(N.now, i + 1)).map((d, i) => `<span class="dl" style="left:${px(d)}%">${lab ? i ? cap(wday(d)) : cap(t('tomorrow')) : ''}</span>`).join('');
  return `<div class="page"><h1>${esc(head[0])}</h1><p class="sub">${esc(head[1])}</p>
  ${N.accounts.length ? `<div class="ql"><div class="r h"><span>${cap(t('left'))}</span><span>${t('saved')}</span><div class="days">${grid(1)}</div></div>
  ${N.accounts.map(a => {
    const ex = a.expiring ? px(a.expires) : 0, re = a.refill ? px(a.refill) : 0, l = re > 70 || ex && re < ex;
    return `<div class="r${a.low ? ' low' : ''}"><div><div class="nm">${esc(a.name)}${a.active ? `<small>${t('inUse')}</small>` : ''}</div><div class="big mono">${a.known ? a.left + '%' : '?'}</div><span class="bar"><i style="width:${a.known ? a.left : 0}%"></i></span></div>
  <div class="rs">${a.resets ? `${pips(a)}<br>${a.resets} ${t(a.resets === 1 ? 'reset' : 'resets')}${a.expiring ? `<em>${t('expire', {n: a.expiring, e: t(a.expiring === 1 ? 'ends' : 'end'), d: day(a.expires - 1)})}</em>` : ''}` : `<span class="mut">${t('none')}</span>`}</div>
  <div class="days">${grid(0)}<i class="ln" style="width:${Math.max(re, ex)}%"></i>${ex ? `<span class="mk x${ex > 80 ? ' l' : ''}" style="left:${ex}%">${ic('you')}<span>${t('resetEnds')}</span></span>` : ''}${a.refill ? `<span class="mk${l ? ' l' : ''}" style="left:${re}%">${ic('done')}<span>${t('fullAgain')} <b class="mono">${esc(when(a.refill, N.now, false))}</b></span></span>` : ''}</div></div>`;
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
  $('.tabs').innerHTML = [['live', t('now')], ['dates', t('dates')], ['quota', 'Quota'], ['week', t('week')]].map(([v, l]) => `<button role="tab" data-v="${v}" aria-selected="${v === S.view}">${l}</button>`).join('');
  $('.tabs').setAttribute('aria-label', t('screens')); $('#theme').title = t('theme'); $('#theme').setAttribute('aria-label', t('theme'));
  const bad = online ? (N?.sources || []).filter(s => s.state === 'down') : [], d = $('#down');
  d.hidden = online && !bad.length;
  d.innerHTML = online ? bad.length ? `${ic('bad')}<span>${esc(bad.map(s => s.name).join(', '))}: ${t('down')}</span>` : '' : `${ic('bad')}<span>${t('offline')}${N ? ' ' + t('since', {t: hm(N.now)}) : ''}</span>`;
  d.title = bad.map(s => `${s.name}: ${s.note || ''}`).join('\n');
  const demo = $('.try'); demo.hidden = !N?.demo; document.body.classList.toggle('demo', !!N?.demo);
  if (N?.demo) demo.innerHTML = `<span>${t('try')}</span>` + [['normal', t('normal')], ['away', t('back8')], ['calm', t('nothingWaits')]].map(([m, l]) => `<button data-mode="${m}" aria-pressed="${N.demo === m}">${l}</button>`).join('');
}
function render() {
  if (!N) return;
  const v = $('#view'), c = cur(); S.ask = c ? c.id : null;
  preview.on = S.pv;
  v.innerHTML = {live, quota, week, dates: () => dates(N.plan?.dates || [], N.now, S.date, S.says)}[S.view](); chrome();
  over.ref = over.ask = undefined; S.just = null; S.fresh = false;
  if (S.view === 'live') {
    const el = $('.field textarea'); if (el) size(el);
    tail($('.thread'));
    const o = $('.ask.open'), sd = $('.side');
    if (o && !phone() && o.getBoundingClientRect().bottom > sd.getBoundingClientRect().bottom) sd.scrollTop = Math.min(o.offsetTop - sd.offsetTop - 45, o.offsetTop + o.offsetHeight - sd.offsetTop - sd.clientHeight + 45);
    wires(); inspect(S.insp); need(S.need);
  }
}
/* a new snapshot must not disturb what the person is doing */
function update(s) {
  const first = !N, before = N; N = s; if (first) return render(), hash();
  // What was typed or picked for the old text must not answer the new one.
  const moved = before.asks.filter(a => dec(a.id) && dec(a.id).rev !== a.rev);
  if (moved.some(a => a.id === S.ask)) last = Date.now();
  if (moved.some(a => a.answer?.state === 'pending' || a.id === S.ask && (S.need || S.draft[a.id]))) toast(t('err').stale);
  if (moved.some(a => a.id === S.ask)) S.need = null;
  const f = document.activeElement, dated = f?.matches?.('.add input'), typing = f?.matches?.('.field textarea'), sel = (typing || dated) && [f.selectionStart, f.selectionEnd], ref = f?.dataset?.ref, card = f?.classList.contains('open');
  const side = $('.side')?.scrollTop, th = $('.thread')?.scrollTop, page = $('.page')?.scrollTop, raw = $('.raw')?.scrollTop, id = S.ask, hover = over.ref;
  render();
  const same = S.ask === id;
  if (!same) S.need = null, need(null);
  if ($('.side') && side != null) $('.side').scrollTop = side;
  if (same && $('.thread') && th != null) $('.thread').scrollTop = th;
  if ($('.raw') && raw) $('.raw').scrollTop = raw;
  if ($('.page') && page) $('.page').scrollTop = page;
  if (typing && same) { const e = $('.field textarea'); e.focus({preventScroll: true}); e.setSelectionRange(...sel); }
  else if (dated) { const e = $('.add input'); e.focus({preventScroll: true}); e.setSelectionRange(...sel); }
  else if (card || typing) ready();
  else if (ref) $$('[data-ref]').find(e => e.dataset.ref === ref)?.focus({preventScroll: true});
  if (hover && S.view === 'live') { over.ref = hover; inspect(hover); }
  wires();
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
  if (o.input) return need(o.reply, true); // only an answer once the value is typed
  decide(a, o.reply);
}
async function decide(a, text) {
  last = Date.now(); S.back = null;
  const p = pending(), next = p[p.indexOf(a) + 1] || p[0], send = N.can.deliver;
  const ok = send || await copy(text);
  a.answer = {text, at: N.now, state: send ? 'pending' : 'copied'}; S.past.push(a.id);
  S.draft[a.id] = ''; delete S.talk[a.id]; S.just = a.agent; S.need = null;
  S.ask = next === a ? null : next.id; S.pv = -1; S.insp = null; S.sheet = false; S.fresh = true;
  render(); ready(); show();
  toast(ok ? (send ? t('sending') : t('copied')) + ': ' + cut(text, 28) : t('copyFail') + ': ' + cut(text, 60), true, send ? N.can.undo : 6);
  const r = await post('answer', {id: a.id, rev: a.rev, text});
  if (!r || r.err) { delete a.answer; S.past = S.past.filter(x => x !== a.id); if (r?.err) S.ask = a.id; render(); toast(t('err')[r?.err] || t('err').net); }
}
async function undo(id) {
  $('#toast').hidden = true; last = 0;
  if (!id && S.back) { const f = S.back; S.back = null; return f(); }
  id ||= S.past.at(-1);
  const a = id && dec(id); if (!a?.answer || a.answer.state === 'sent' || a.answer.state === 'sending') return;
  S.past = S.past.filter(x => x !== id); delete a.answer; if (a.fold) S.folds[a.fold] = true;
  S.ask = id; S.insp = null; S.need = null; S.view = 'live'; S.fresh = true; render(); ready(); show();
  if (!await post('undo', {id})) toast(t('err').net);
}
function pick(id) { S.ask = id; S.pv = -1; S.insp = null; S.need = null; S.sheet = false; S.fresh = true; render(); ready(); show(); }
function show() {
  const o = $('.ask.open'); if (!o) return;
  if (phone()) o.scrollIntoView({block: 'start'});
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
function go(v) { S.view = v; S.sheet = false; S.insp = null; S.fresh = true; render(); scrollTo(0, 0); }

document.addEventListener('click', async e => {
  const b = e.target.closest('button'); if (!b || !N) return;
  const d = b.dataset;
  if (d.v) go(d.v);
  else if (d.mode) { Object.assign(S, {ask: null, insp: null, sheet: false, need: null, draft: {}, talk: {}, past: [], awayOpen: false, folds: {}}); $('#toast').hidden = true; await post('demo', {event: d.mode}); go('live'); }
  else if (b.id === 'theme') theme();
  else if (b.id === 'down') go('week');
  else if (d.opt) choose(+d.opt);
  else if (d.pv) { S.pv = +d.pv; preview(S.pv); $(`[data-pv="${S.pv}"]`)?.focus({preventScroll: true}); }
  else if ('ends' in d) endDate(d.ends);
  else if (d.chip) ask(cur(), d.chip);
  else if (d.use) decide(cur(), talkOf(cur())[d.use].q);
  else if (d.asq) { const a = cur(), q = talkOf(a)[d.asq].q; S.talk[a.id] = S.talk[a.id].filter(x => x.q !== q); ask(a, q); }
  else if (d.turn) { const k = cur().id + d.turn; S.turn = S.turn === k ? null : k; talk(cur(), false); }
  else if ('raw' in d) { const a = cur(); S.raw[a.id] = !S.raw[a.id]; const y = $('.side').scrollTop; render(); if (!phone()) $('.side').scrollTop = y; wires(); }
  else if ('unneed' in d) need(null);
  else if (d.redo) undo(d.redo);
  else if (d.fold) { S.folds[d.fold] = !S.folds[d.fold]; const y = $('.side').scrollTop; render(); $('.side').scrollTop = y; wires(); }
  else if ('undo' in d) undo();
  else if ('stuck' in d) { // each click shows the next one
    const l = N.tasks.filter(k => k.state === 'bad'), i = l.findIndex(k => S.insp === 'task|' + k.id);
    S.insp = i + 1 < l.length ? 'task|' + l[i + 1].id : null; sheet();
  }
  else if (b.classList.contains('awh')) { S.awayOpen = !S.awayOpen; b.parentNode.classList.toggle('o', S.awayOpen); }
  else if (b.classList.contains('seen')) { const key = awayKey(); (N.marks ||= []).push(key); render(); post('mark', {key, until: -1}); }
  else if (b.classList.contains('closeI')) { S.insp = null; sheet(); }
  else if (d.ref) {
    const id = d.ref.startsWith('ask|') && d.ref.slice(4), q = id && dec(id);
    if (q && isOpen(q) && id !== cur()?.id) return pick(id);
    if (q && isOpen(q)) return show();
    S.insp = S.insp === d.ref ? null : d.ref; sheet();
  }
});
function sheet() { S.sheet = !!S.insp; $('.live')?.classList.toggle('sheet', S.sheet); over.ref = undefined; inspect(S.insp); }
const over = e => {
  if (!N || S.view !== 'live') return;
  const o = e.target.closest?.('.opt'); if (o) preview(+o.dataset.opt); else if (!e.target.closest?.('.pic')) preview(S.pv);
  if (phone()) return;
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
document.addEventListener('submit', e => { e.preventDefault(); if (e.target.matches('.add')) addDate(); else submit(); });
document.addEventListener('input', e => { if (e.target.matches('.add input')) { S.date = e.target.value; look(); } else if (e.target.matches('.field textarea')) { S.draft[cur().id] = e.target.value; size(e.target); wires(); } });
document.addEventListener('keydown', e => {
  if (!N) return;
  if (e.target.matches?.('.add input')) { if (e.key === 'Escape') e.target.blur(); return; }
  if (e.target.matches?.('textarea')) {
    if (e.key === 'Escape') { need(null); ready(); }
    // Enter also ends an input method composition; only a finished word may send
    else if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) { e.preventDefault(); submit(); }
    return;
  }
  if (e.metaKey || e.ctrlKey || e.altKey || e.repeat && !/^Arrow/.test(e.key)) return;
  const k = e.key.toLowerCase(), v = {b: 'live', d: 'dates', q: 'quota', n: 'week'}[k];
  if (v) return go(v);
  if (k === 't') return theme();
  if (k === 'z') return undo();
  if (k === '+' || k === '=') { e.preventDefault(); go('dates'); return $('.add input').focus(); }
  if (S.view !== 'live') return;
  if (k === 'escape') { S.insp = null; sheet(); }
  const p = pending(); if (!p.length) return;
  const mv = {arrowdown: 1, j: 1, arrowup: -1, k: -1}[k];
  if (mv) { e.preventDefault(); const i = p.indexOf(cur()); pick(p[(i + mv + p.length) % p.length].id); }
  // choosing can move focus into the field; the digit must not land there
  else if (/^[1-9]$/.test(k)) { e.preventDefault(); choose(k - 1); }
  else if (k === '/') { e.preventDefault(); $('.field textarea')?.focus(); }
});
addEventListener('resize', () => N && S.view === 'live' && wires());
document.addEventListener('scroll', e => { if (e.target.classList?.contains('side')) wires(); }, true);
// a link from the strip opens one decision
function hash() {
  const m = location.hash.match(/^#ask=(.+)$/); if (!m) return;
  const id = decodeURIComponent(m[1]), a = N && dec(id); history.replaceState(null, '', '/');
  if (a && isOpen(a)) { S.view = 'live'; if (a.fold) S.folds[a.fold] = true; pick(id); }
}
addEventListener('hashchange', hash);
listen(update, on => { if (on !== online) { online = on; chrome(); } });
document.fonts?.ready.then(() => N && S.view === 'live' && wires());
chrome();
