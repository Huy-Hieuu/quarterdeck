import {$, esc, project, brk, cut, cap, t, hm, span, midnight, day, stamp, when, soon, until, ending, ranked, limits, both, label, named, isOpen, effectNote, known, linkName, copy, post, listen, store, theme} from './common.js';

const touch = matchMedia('(max-width:640px) and (pointer:coarse)'), narrow = matchMedia('(max-width:640px)');
const LEVELS = t('levels'), SAY = 0, MARK = 1, QUIET = 2, NEW = 1800;
const rules = {bad: SAY, ask: MARK, stuck: MARK, done: QUIET, ...store.get('rules', {})};
let N, D, past = [], toastT, flyT, online = true;
const S = {open: null, anim: null, quota: false, rest: true, all: false, sheet: null, rail: store.get('rail', false), more: false, tight: false, toast: null, fly: null, fresh: false, shownDone: store.get('done', 0), said: '', keys: null};

/* signs: different in shape, not only in colour */
const sv = (b, c) => `<svg width="14" height="14" viewBox="0 0 14 14" fill="none" stroke="var(--${c})" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${b}</svg>`;
function pie(step, c, dash) {
  const a = step / 4 * 2 * Math.PI, x = 7 + 3 * Math.sin(a), y = 7 - 3 * Math.cos(a);
  return sv(`<circle cx="7" cy="7" r="5.6"${dash ? ' stroke-dasharray="2 2.4"' : ''}/>` + (step > 0 ? `<path d="M7 7V4A3 3 0 ${step > 2 ? 1 : 0} 1 ${x.toFixed(2)} ${y.toFixed(2)}Z" fill="var(--${c})" stroke="none"/>` : ''), c);
}
const G = {
  you: () => sv('<circle cx="7" cy="7" r="4" fill="var(--yg)" stroke="none"/>', 'yg'),
  stuck: () => sv('<circle cx="7" cy="7" r="5.6"/><path d="M4.5 7h5"/>', 'bad'),
  bad: () => sv('<path d="M7 1.8 12.8 12H1.2Z"/><path d="M7 5.6v2.8M7 10.2v.1"/>', 'bad'),
  due: () => sv('<path d="M3 1.5h8M3 12.5h8M4 1.5c0 3 6 4.5 6 8v3M10 1.5c0 3-6 4.5-6 8v3"/>', 'yg'),
  done: () => sv('<circle cx="7" cy="7" r="5.6"/><path d="m4.6 7.2 1.7 1.7 3.2-3.6"/>', 'done'),
  calm: () => sv('<path d="M3 7h8"/>', 'faint'), run: s => pie(s, 'run'), wait: s => pie(s, 'faint', 1)
};
const ico = p => `<svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${p}</svg>`;
const I = {
  fold: ico('<rect x="2" y="2.5" width="12" height="11" rx="2"/><path d="M10 2.5v11M5 6l2 2-2 2"/>'), unfold: ico('<rect x="2" y="2.5" width="12" height="11" rx="2"/><path d="M10 2.5v11M7 6 5 8l2 2"/>'),
  bell: ico('<path d="M4 11V7a4 4 0 0 1 8 0v4l1 1H3ZM6.7 14h2.6"/>'), x: ico('<path d="m4 4 8 8M12 4l-8 8"/>'), theme: ico('<circle cx="8" cy="8" r="5.5"/><path d="M8 2.5v11A5.5 5.5 0 0 0 8 2.5Z" fill="currentColor"/>'),
  deck: ico('<path d="M9.5 2.5h4v4M13.5 2.5 9 7M6.500 13.500h-4v-4M2.500 13.500 7 9"/>')
};

/* what the snapshot means for this page */
function derive() {
  const marked = k => (N.marks || []).includes(k), asks = N.asks.filter(a => !a.fold), all = asks.filter(isOpen), at = new Map(N.first.asks.map((r, i) => [r.ask, i]));
  // Too many for the strip: the first ones of the first page, in its order, and the rest folded.
  const open = S.tight ? [...all].sort((a, b) => (at.get(a.id) ?? 1e9) - (at.get(b.id) ?? 1e9)).slice(0, N.first.most) : all;
  const more = N.asks.filter(a => (a.fold === 'more' || !a.fold && !open.includes(a)) && isOpen(a));
  const askOf = k => asks.find(a => a.task === k.id);
  const rest = N.tasks.map(k => {
    const a = askOf(k);
    if (a && isOpen(a) || !a && k.state === 'you') return null;
    if (a && a.answer) return {...k, ask: a, state: 'wait', label: t(a.answer.state === 'copied' ? 'copied' : 'sent').toLowerCase()};
    return {...k, label: k.state === 'done' ? '' : k.label};
  }).filter(Boolean).sort((a, b) => ORDER[a.state] - ORDER[b.state]);
  const low = N.accounts.find(a => a.use), lowKey = low && `due:${low.name}:${low.expires}`;
  const alerts = [], add = (key, level, x) => level === SAY && !marked(key) && alerts.push({key, ...x});
  const down = {}; // one outage may stop several agents
  N.agents.forEach(a => { const s = a.segs.at(-1); if (s?.s === 'bad' && s.cause && s.t >= N.now - 60) (down[s.cause] ||= {names: [], f: s.f}).names.push(a.name); });
  Object.entries(down).forEach(([c, d]) => add(`bad:${c}:${d.f > N.from ? d.f : day(N.now)}`, rules.bad, {kind: 'bad', g: G.bad(), a: c, b: t('stands', {a: d.names.join(', ')}), yes: t('fixed')}));
  [...open, ...more].filter(a => a.due > N.now && a.due < N.now + 86400).forEach(a => add('askdue:' + a.id, SAY, {kind: 'ask', id: a.id, g: G.due(), a: a.q, b: t('answerBy') + ' ' + when(a.due, N.now), yes: t('openIt')}));
  if (low) add(lowKey, SAY, {kind: 'due', g: G.due(), a: t('hasLeft', {n: label(low), p: both(low)}), b: t('useReset', {d: stamp(low.expires)}), yes: t('used'), until: low.expires});
  [...open, ...more].filter(a => a.since > N.now - NEW).forEach(a => add('ask:' + a.id + ':' + a.since, rules.ask, {kind: 'ask', id: a.id, g: G.you(), a: a.q, b: a.agent, yes: t('openIt')}));
  rest.filter(k => k.state === 'bad').forEach(k => add(`stuck:${k.id}:${k.from ? 0 : k.at}`, rules.stuck, {kind: 'stuck', g: G.stuck(), a: k.name, b: cap(k.label)}));
  N.done.filter(d => d.at > N.now - NEW).slice(0, 1).forEach(d => add('done:' + d.task + d.at, rules.done, {kind: 'done', g: G.done(), a: d.name, b: d.text}));
  const news = N.away && !marked('away:' + N.away.from) ? N.done.filter(d => d.at >= N.away.from) : [];
  const stuck = rest.filter(k => k.state === 'bad');
  return {open, more, count: all.length, rest, alerts, news, low, used: low && marked(lowKey), stuck, outage: Object.keys(down), mark: rules.done < QUIET && N.done[0]?.at > Math.max(S.shownDone, N.now - NEW)};
}
const ORDER = {bad: 0, run: 1, wait: 2, done: 3}, glyph = k => G[k.state === 'bad' ? 'stuck' : k.state](k.step);
const btn = (act, arg, body, cls = '', more = '') => `<button class="${cls}" data-act="${act}" data-arg="${esc(arg)}" ${more}>${body}</button>`;
const steps = (n, extra = '') => n >= 0 ? `<div class="step">${t('steps').map((_, i) => `<i class="${i < n ? 'on' : i === n ? 'at' : ''}"></i>`).join('')}<span>${t('steps')[n]}</span>${extra ? `<span>${extra}</span>` : ''}</div>` : `<div class="step">${extra ? `<span>${extra}</span>` : ''}</div>`;
const deckLink = (id, body, cls) => `<a class="${cls}" href="/${id ? '#ask=' + encodeURIComponent(id) : ''}" target="quarterdeck">${body}</a>`;

function item(id, g, name, meta, body, quiet, lead = '') {
  const o = S.open === id;
  return `<div class="${o ? 'open' : ''}">${btn('open', id, `<span class="gl">${g()}</span><span class="n">${lead}${o ? brk(name) : esc(name)}</span><span class="m">${esc(meta)}</span>`, 'row' + (quiet ? ' quiet' : ''), `aria-expanded="${o}" title="${o ? '' : esc(name)}"`)}${o ? `<div class="det${S.anim === id ? ' anim' : ''}"><div>${body()}</div></div>` : ''}</div>`;
}
const direct = a => (a.opts || []).filter(o => !o.input).slice(0, 3); // an option that needs typing is answered in the deck
function askRow(a) {
  const k = N.tasks.find(k => k.id === a.task);
  return item(a.id, G.you, a.q, a.since && N.now - a.since >= 2 * 86400 && S.open !== a.id ? span(N.now - a.since) : '', () =>
    `${a.what || a.waits ? `<p class="clamp">${brk(a.what || a.waits)}</p>` : ''}${steps(k ? k.step : -1, a.mins ? t('min', {n: a.mins}) : '')}
    <div class="acts">${direct(a).map((o, i) => btn('ans', a.id + '\n' + i, `${esc(cut(o.l, 34))}<kbd>${i + 1}</kbd>`, 'btn' + (o.rec ? ' pri' : ''), `title="${esc(o.d)}"`)).join('')}${deckLink(a.id, direct(a).length ? t('more1') : t('inDeck'), 'btn')}</div>
    <div class="acts ways">${['skip', 'rewrite'].map(k => btn('way', a.id + '\n' + k, `${t(k)}<kbd>${k === 'skip' ? 'X' : 'W'}</kbd>`, 'btn')).join('')}</div>`, false, project(a) + ' · ');
}
function taskRow(k) {
  const a = k.ask, link = (k.links || [])[0];
  return item('t:' + k.id, () => glyph(k), k.name, k.label, () =>
    `${k.why ? `<p>${esc(k.why)}</p>` : ''}<p>${a ? `${t('yourChoice')}: ${esc(a.answer.text)}` : esc(k.now || cap(k.label))}</p>${steps(k.step, esc(k.agent))}${a ? `<div class="acts">${btn('again', a.id, t('copyAgain'), 'btn')}${a.answer.state === 'copied' ? btn('back', a.id, t('askAgain'), 'btn') : ''}</div>` : link ? `<div class="acts"><a class="btn" href="${esc(link.url)}" target="_blank" rel="noopener noreferrer">${linkName(link, 30)}</a></div>` : ''}`, true);
}

function strip() {
  const A = D.open, R = D.rest, bad = D.stuck.length, n = A.length + D.more.length, mins = A.reduce((s, a) => s + (a.mins || 0), 0), v = D.alerts[0];
  const next = N.tasks.filter(k => k.until > N.now).sort((a, b) => a.until - b.until)[0];
  const tot = N.accounts.reduce((s, a) => s + a.resets, 0) - (D.used ? 1 : 0), exAcc = N.accounts.filter(a => a.expiring - (D.used && a === D.low ? 1 : 0) > 0).sort((a, b) => a.expires - b.expires);
  const near = ending(exAcc, N.now);
  const head = n ? t('tasksWait')[n > 1 ? 1 : 0].replace('{n}', n) : t('calm');
  const sub = !online ? `${t('offline')} ${t('since', {t: hm(N.now)})}` : D.news.length ? t('awayDone', {t: span(N.away.to - N.away.from), n: D.news.length}) + (bad ? `, ${bad} ${t('stuck')}` : '') : D.outage.length ? `${D.outage[0]}, ${bad} ${t('stuck')}` : bad ? t('stuckRest', {n: bad}) : n || !next ? N.agents.some(a => a.state === 'run') ? cap(t('allOk')) : cap(t('quietDay')) : t('next', {n: next.name, t: when(next.until, N.now)});
  const lim = (a, l) => l ? `<span><small>${l.name}</small><span class="bar${l.tight && lowBar(a) ? ' low' : ''}"><i style="width:${l.left}%"></i></span><b>${l.left}%</b></span>` : '<span>?</span>';
  const back = l => l.left >= 100 ? t('full') : l.refill > N.now ? when(l.refill, N.now, false) : '';
  const lowBar = a => a.low && !(a === D.low && D.used), shown = S.all ? R : R.slice(0, 9);
  return `<aside id="strip" aria-label="quarterdeck">
  <div class="top"><span>${hm(N.now)}</span>${btn('sheet', 'rules', I.bell, 'ic', `aria-label="${t('rules')}" title="${t('rules')}" aria-expanded="${S.sheet === 'rules'}"`)}${deckLink('', I.deck, 'ic').replace('<a', `<a aria-label="${t('openDeck')}" title="${t('openDeck')}"`)}${btn('rail', '', I.fold, 'ic nophone', `aria-label="${t('collapse')}" title="${t('collapse')}"`)}</div>
  <header class="head"><h1>${head}${mins ? `<small>${t('min', {n: mins})}</small>` : ''}</h1><p>${esc(sub)}</p></header>
  <div class="voice${v ? ' on' : ''}${S.fresh ? ' new' : ''}">${v ? `${v.g}<div class="tx"><b><span class="ell">${esc(v.a)}</span>${D.alerts.length > 1 ? `<span class="more">+${D.alerts.length - 1}</span>` : ''}</b><span class="ell">${esc(v.b)}</span></div>${v.yes ? btn('fixed', v.key, v.yes, 'btn') : ''}${btn('later', v.key, I.x, 'ic', `aria-label="${t('dismiss')}" title="${t('dismiss')}"`)}` : `${G.calm()}<span>${t('nothingUrgent')}</span>`}</div>
  <div class="scroll">
    ${n ? `<section class="sec" aria-label="${t('decisions')}">${A.map(askRow).join('')}${D.more.length ? btn('more', '', `<span>${D.more.length} ${t('more')}</span>`, 'lab in', `aria-expanded="${S.more}"`) + (S.more ? D.more.map(askRow).join('') : '') : ''}</section>` : ''}
    ${D.news.length ? `<section class="sec news"><div class="lab"><span>${t('whileAway')}</span>${btn('seen', '', t('seen'))}</div>${D.news.slice(0, 6).map(d => `<div class="row"><span class="gl">${G.done()}</span><span class="n">${esc(d.name)}<span>${esc(d.text)}</span></span><span class="m">${hm(d.at)}</span></div>`).join('')}${D.news.length > 6 ? `<div class="lab in">+${D.news.length - 6}</div>` : ''}</section>` : ''}
    ${R.length ? `<section class="sec">${btn('rest', '', `<span>${t('notYou')}</span><span>${D.mark ? t('justDone') : S.rest ? '' : R.length}</span>`, 'lab', `aria-expanded="${S.rest}"`)}${S.rest ? shown.map(taskRow).join('') + (shown.length < R.length ? btn('all', '', `<span>${R.length - shown.length} ${t('more')}</span>`, 'lab in') : '') : `<div class="fold">${R.map(k => `<span role="img" aria-label="${esc(k.name + ', ' + k.label)}" title="${esc(k.name + (k.label ? ', ' + k.label : ''))}">${glyph(k)}</span>`).join('')}</div>`}</section>` : ''}
  </div>
  ${N.accounts.length ? `<section class="quota">${btn('quota', '', `<span class="n">Quota</span><span class="minis">${ranked(N.accounts, N.now).slice(0, 5).map(a => `<span class="bar${lowBar(a) ? ' low' : ''}"><i style="width:${a.known ? a.left : 0}%"></i></span>`).join('')}</span><span class="m">${tot} ${t(tot === 1 ? 'reset' : 'resets')}</span>`, 'row', `aria-expanded="${S.quota}"`)}
  ${near && !S.quota ? btn('quota', '', esc(near), 'key soon') : ''}
  ${S.quota ? `<div class="qt"><span class="h"></span><span class="h">${cap(t('left').split(' ')[0])}</span><span class="h">${cap(t('reset'))}</span><span class="h">${cap(t('fullAgain'))}</span>${ranked(N.accounts, N.now).map(a => {
    if (a.noLogin) return `<span class="ell">${named(a)}</span><span class="gone">${t('loginGone')}</span>`;
    const u = a === D.low && D.used, list = limits(a), r = a.resets - (u ? 1 : 0), e = a.expiring - (u ? 1 : 0);
    return `<span class="ell">${named(a)}</span>${lim(a, list[0])}<span class="pips" role="img" aria-label="${r} ${t('resets')}">${'<i class="pip ex"></i>'.repeat(Math.min(e, 5))}${'<i class="pip"></i>'.repeat(Math.min(Math.max(r - e, 0), 5))}${r ? '' : '0'}</span><span class="f">${list[0] ? esc(back(list[0])) : ''}</span>${list.slice(1).map(l => `<span></span>${lim(a, l)}<span></span><span class="f">${esc(back(l))}</span>`).join('')}`;
  }).join('')}</div>${exAcc.map(a => `<p class="key${soon(a, N.now) ? ' soon' : ''}"><i class="pip ex"></i><span>${esc(label(a))} · ${esc(until(a, N.now))}</span></p>`).join('')}` : ''}</section>` : ''}
  <footer class="foot">${btn('sheet', 'eff', `${t('effect')}<kbd>E</kbd>`, 'link', `aria-expanded="${S.sheet === 'eff'}"`)}${btn('theme', '', I.theme, 'ic', `aria-label="${t('theme')}" title="${t('theme')}"`)}
  ${S.toast ? `<div class="toast"><span>${esc(S.toast[0])}${S.toast[1] ? `<small>${esc(S.toast[1])}</small>` : ''}</span>${past.length ? btn('undo', '', `${t('undo')}<kbd>Z</kbd>`, 'btn') : ''}</div>` : ''}</footer></aside>`;
}
function rail() {
  const n = D.open.length + D.more.length, b = (arg, g, l) => btn('unrail', arg, g, '', `aria-label="${esc(l)}" title="${esc(l)}"`);
  return `<nav id="rail" aria-label="quarterdeck">${b('', I.unfold, t('expandStrip'))}
  ${n ? btn('unrail', 'ask', n, 'num', `title="${t('tasksWait')[n > 1 ? 1 : 0].replace('{n}', n)}"`) : b('', G.calm(), t('calm'))}
  ${D.alerts.map(v => b('', v.g, v.a)).join('')}
  ${rules.stuck === MARK ? D.stuck.slice(0, 5).map(k => b('t:' + k.id, G.stuck(), k.name)).join('') : ''}
  ${rules.bad === MARK && D.outage.length ? b('', G.bad(), D.outage.join(', ')) : ''}
  ${D.mark ? b('rest', G.done(), t('justDone')) : ''}</nav>`;
}
function eff() {
  const w = N.week, max = Math.max(1, ...w.effect.map(e => e.done + e.working + e.blocked)), pos = s => (s - N.from) / (N.now - N.from) * 100;
  const ST = {you: G.you(), run: G.run(2), wait: G.wait(2), done: G.done()};
  const line = x => `<div class="rec"><span class="c">${x.count}</span><span>${esc(x.name)}</span><span class="v d" data-l="${t('because')}"><span class="cl" title="${esc(x.why)}">${esc(x.why ? cap(x.why) : t('unknownWhy'))}</span></span><span class="v fix" data-l="${t('fix')}"><span class="cl" title="${esc(x.fix)}">${esc(cap(x.fix))}</span></span><span class="st d">${known(x.state) ? ST[x.state] + cap(t('st')[x.state]) : ''}</span></div>`;
  return `<section><h3>${esc(effectNote(w.effect))}</h3><p class="sub">${t('counted')}</p>
  ${w.effect.length ? `<div class="tbl eff"><span class="h"></span><span class="h"></span><span class="h r"><i class="sw c-done"></i>${cap(t('done'))}</span><span class="h r"><i class="sw c-work"></i>${cap(t('working'))}</span><span class="h r"><i class="sw c-bad"></i>${cap(t('stuck'))}</span>${w.effect.map(e => `<span class="ell" title="${esc(e.name)}">${esc(e.name)}</span><span><span class="stack" style="width:${(e.done + e.working + e.blocked) / max * 100}%"><i class="c-done" style="flex:${e.done}"></i><i class="c-work" style="flex:${e.working}"></i><i class="c-bad" style="flex:${e.blocked}"></i></span></span><span class="r">${e.done}</span><span class="r">${e.working}</span><span class="r">${e.blocked}</span>`).join('')}</div>` : ''}</section>
  ${N.agents.length ? `<section><h3>${t('last6', {n: Math.round((N.now - N.from) / 3600)})}</h3><div class="lanes">${N.agents.map(a => `<span class="ell" title="${esc(a.name)}">${esc(a.name)}</span><div class="lane">${a.segs.map(s => { const l = s.s === 'you' ? t('forYou') : s.s === 'wait' ? '' : s.cause || s.n || ''; return `<i class="${esc(s.s)}" style="left:${pos(s.f)}%;width:${pos(s.t) - pos(s.f)}%" title="${esc((s.n || l || a.name) + ', ' + hm(s.f) + '-' + hm(s.t))}">${pos(s.t) - pos(s.f) >= (narrow.matches ? 21 : 11) ? esc(l) : ''}</i>`; }).join('')}</div>`).join('')}<div class="axis"><span>${hm(N.from)}</span><span>${hm((N.from + N.now) / 2)}</span><span>${hm(N.now)}</span></div></div></section>` : ''}
  <section><h3>${t('loopHead')}</h3>${w.daily || w.weekly ? `<p class="sub">${t('again')} ${[w.daily && t('daily', {t: w.daily}), w.weekly].filter(Boolean).map(esc).join(', ')}</p>` : ''}
  <div class="tbl loop"><span class="h">×</span><span class="h">${t('met')}</span><span class="h">→ ${t('because')}</span><span class="h">→ ${t('fix')}</span><span class="h">→ ${t('measure')}</span>${w.frictions.length ? `<span class="grp">${t('you')}</span>${w.frictions.slice(0, 8).map(line).join('')}` : ''}${w.repeats.length ? `<span class="grp">${t('agentErrors')}</span>${w.repeats.slice(0, 8).map(line).join('')}` : ''}</div></section>`;
}
function ruleSheet() {
  const b = D.stuck[0], row = (k, g, n, now, lock) => `<span class="w">${g}<span>${n}<span>${esc(now)}</span></span></span>${LEVELS.map((l, i) => `<span class="cell">${btn('rule', k + '|' + i, '<i></i>', '', `role="radio" aria-checked="${(rules[k] ?? SAY) === i}" aria-label="${n}: ${l}" ${lock ? 'disabled' : ''}`)}</span>`).join('')}`;
  return `<section><p class="sub">${t('levelsHint')}</p><div class="tbl lv"><span class="h"></span>${LEVELS.map(l => `<span class="h">${l}</span>`).join('')}
  ${row('due', G.due(), t('rDue'), D.low && !D.used ? t('useReset', {d: stamp(D.low.expires)}) : t('always'), 1)}${row('bad', G.bad(), t('rBad'), D.outage.join(', ') || t('nowNone'))}${row('ask', G.you(), t('rAsk'), t('nWait', {n: D.open.length + D.more.length}))}${row('stuck', G.stuck(), t('rStuck'), b ? b.name + ', ' + b.label : t('nowNone'))}${row('done', G.done(), t('rDone'), t('onlyNoted'))}</div></section>`;
}
const w = (...a) => a.map(x => x ? `<i style="width:${x}%"></i>` : '<i class="gap"></i>').join('');
const TERM = `<div id="term" aria-hidden="true"><div class="tbar"><i></i><i></i><i></i><i class="tab"></i><i class="tab" style="opacity:.6"></i><i class="tab" style="opacity:.6"></i></div><div class="panes"><div class="pane">${w(34, 0, 78, 71, 46, 0)}<i class="blk"></i>${w(0, 82, 64, 75, 38, 0, 28, 0, 69, 80, 52, 0)}<i class="blk" style="height:128px"></i>${w(0, 74, 58)}<i class="in"></i></div><div class="pane">${w(48, 0, 86, 70, 79, 42, 0, 64, 88, 55, 0, 81, 36)}<i class="in"></i></div></div></div>`;
const hint = () => `<div id="term" class="hint"><p>${t('narrowHint')}</p>${deckLink('', t('openDeck'), 'btn')}</div>`;

const railed = () => (S.rail || innerWidth < 160) && !touch.matches;
let lastSheet = null;
function draw() {
  if (!N) return;
  D = derive();
  const f = document.activeElement, key = f?.dataset?.act && `[data-act="${f.dataset.act}"][data-arg="${CSS.escape(f.dataset.arg)}"]`;
  const sc = $('.scroll')?.scrollTop || 0, ss = $('#sheet')?.scrollTop || 0, r = railed(), name = S.sheet === 'eff' ? t('effect') : t('rules');
  const sh = S.sheet && !r ? `<div id="sheet" class="${S.sheet}" role="dialog" aria-label="${name}" ${S.sheet === lastSheet ? 'style="animation:none"' : ''}><div class="shh"><h2>${name}</h2>${btn('close', '', I.x, 'ic', `aria-label="${t('close')}" title="${t('close')}  Esc"`)}</div>${S.sheet === 'eff' ? eff() : ruleSheet()}</div>` : '';
  const fly = r && D.alerts.find(v => v.key === S.fly);
  $('#frame').innerHTML = (N.demo ? TERM : hint()) + sh + (fly ? btn('unrail', '', `${fly.g}<b>${esc(fly.a)}</b><span>${esc(fly.b)}</span>`, '', 'id="fly" style="top:80px"') : '') + (r ? rail() : strip());
  if ($('.scroll')) $('.scroll').scrollTop = sc;
  if (sh && S.sheet === lastSheet) $('#sheet').scrollTop = ss;
  if (sh && innerWidth <= 1000) $('#strip').inert = true;
  if (sh && S.sheet !== lastSheet) $('#sheet .ic').focus({preventScroll: true});
  else if (!S.sheet && lastSheet) $(`[data-act=sheet][data-arg=${lastSheet}]`)?.focus({preventScroll: true});
  else if (key) $(key)?.focus({preventScroll: true});
  lastSheet = S.sheet; S.anim = null; S.fresh = false;
  const line = $('.sec .row')?.offsetHeight, tight = line ? D.count > N.first.most && D.count * line > Math.min($('.scroll').clientHeight, innerHeight) : S.tight;
  if (tight !== S.tight) { S.tight = tight; return draw(); }
  const y = $('#try'); y.hidden = !N.demo;
  if (N.demo) y.innerHTML = `<span>${t('try')}</span>` + [['normal', t('normal')], ['away', t('back8')], ['calm', t('nothingWaits')]].map(([k, l]) => btn('mode', k, cap(l), '', `aria-pressed="${N.demo === k}"`)).join('') + '<hr>' + [['outage', t('eNow')], ['question', t('eAsk')], ['finished', t('eDone')]].map(([k, l]) => btn('event', k, cap(l))).join('') + `<output>${esc(S.said)}</output>`;
}
const say = s => { $('#live').textContent = ''; requestAnimationFrame(() => $('#live').textContent = s); };
function toast(a, b, secs = 7) { S.toast = [a, b]; say(a); clearTimeout(toastT); toastT = setTimeout(() => { S.toast = null; $('.toast')?.remove(); }, secs * 1000); }
const focusOpen = () => { const e = S.open && $(`[data-act=open][data-arg="${CSS.escape(S.open)}"]`); if (e) { e.focus({preventScroll: true}); e.parentNode.scrollIntoView({block: 'nearest'}); } };
const reopen = a => { delete a.answer; if (a.fold === 'answered') delete a.fold; };
const ask = id => N.asks.find(a => a.id === id);
async function setMark(key, until) {
  N.marks = (N.marks || []).filter(k => k !== key); if (until) N.marks.push(key);
  draw(); if (!await post('mark', {key, until})) { toast(t('err').net); draw(); }
}

const ACT = {
  open(id) { S.open = S.open === id ? null : id; S.anim = S.open; draw(); focusOpen(); },
  ans(x) { const [id, i] = x.split('\n'), a = ask(id), o = a && direct(a)[i]; if (o) return ACT.give(a, o.reply); },
  way(x) { const [id, kind] = x.split('\n'), a = ask(id); if (a) return ACT.give(a, t(kind + 'Reply'), kind); },
  async give(a, reply, kind) {
    const id = a.id;
    const A = [...D.open, ...(S.more ? D.more : [])], at = A.indexOf(a), n = A[at + 1] || A[at - 1], send = N.can.deliver, ok = send || await copy(reply);
    a.answer = {text: reply, at: N.now, state: send ? 'pending' : 'copied', kind}; if (kind) a.fold = 'answered'; past.push({id});
    S.open = S.anim = n ? n.id : null;
    toast(kind && ok ? t(kind + 'Done') : (send ? t('sending') : ok ? t('copied') : t('copyFail')) + ': ' + cut(reply, 30), send ? '' : t('pasteTo', {a: a.agent}), send ? N.can.undo * (a.form?.undo === 'no' ? 3 : 1) : 7); draw(); focusOpen();
    const r = await post('answer', {id, rev: a.rev, text: reply, kind});
    if (!r || r.err) { reopen(a); past = past.filter(p => p.id !== id); if (r?.err) S.open = null; toast(t('err')[r?.err] || t('err').net); draw(); }
  },
  async again(id) { const a = ask(id); await copy(a.answer.text); toast(t('copied') + ': ' + cut(a.answer.text, 30), t('pasteTo', {a: a.agent})); draw(); },
  async back(id) { const a = ask(id); if (!a?.answer) return; reopen(a); past = past.filter(p => p.id !== id); S.open = S.anim = id; draw(); focusOpen(); if (!await post('undo', {id})) { toast(t('err').net); draw(); } },
  undo() { const p = past.pop(); if (!p) return; S.toast = null; say(t('undone')); if (p.id) ACT.back(p.id); else setMark(p.key, 0); },
  fixed(key) {
    const v = D.alerts.find(v => v.key === key); if (!v) return;
    if (v.kind === 'ask') { S.open = S.anim = v.id; if (D.more.some(a => a.id === v.id)) S.more = true; draw(); focusOpen(); return setMark(key, -1); }
    past.push({key}); toast(t('noted')); setMark(key, -1);
  },
  later(key) {
    const v = D.alerts.find(v => v.key === key); if (!v) return;
    const until = Math.min(midnight(N.now, 1) + 8 * 3600, v.until ? v.until - 6 * 3600 : Infinity);
    past.push({key}); toast(t('dismiss'), t('laterUntil')); setMark(key, until > N.now ? until : N.now + 3600);
  },
  seen() { const key = 'away:' + N.away.from; past.push({key}); toast(t('seen')); setMark(key, -1); },
  rest() { S.rest = !S.rest; if (S.rest) seenDone(); draw(); },
  all() { S.all = true; draw(); },
  more() { S.more = !S.more; draw(); },
  quota() { S.quota = !S.quota; draw(); },
  sheet(k) { S.sheet = S.sheet === k ? null : k; draw(); },
  close() { S.sheet = null; draw(); },
  rail() { S.rail = true; store.set('rail', true); S.sheet = null; draw(); $('#rail button').focus(); },
  unrail(x) {
    S.rail = false; store.set('rail', false); S.fly = null;
    if (x === 'ask') S.open = S.anim = D.open[0]?.id; else if (x === 'rest') { S.rest = true; seenDone(); } else if (x) { S.rest = S.all = true; S.open = S.anim = x; }
    draw(); S.open ? focusOpen() : $('[data-act=rail]')?.focus();
  },
  theme,
  rule(x) { const [k, i] = x.split('|'); rules[k] = +i; store.set('rules', rules); S.keys = null; draw(); },
  async mode(m) { Object.assign(S, {open: null, quota: false, rest: m === 'normal', all: false, more: false, sheet: null, toast: null, fly: null, said: ''}); past = []; await post('demo', {event: m}); draw(); },
  async event(k) { await post('demo', {event: k}); S.said = `${t('eRule')}: ${LEVELS[rules[{outage: 'bad', question: 'ask', finished: 'done'}[k]]]}`; draw(); }
};
function seenDone() { S.shownDone = N.done[0]?.at || 0; store.set('done', S.shownDone); }
document.addEventListener('click', e => { const b = e.target.closest('[data-act]'); if (b && N) ACT[b.dataset.act](b.dataset.arg); });
document.addEventListener('keydown', e => {
  if (!N || e.metaKey || e.ctrlKey || e.altKey) return;
  const k = e.key.toLowerCase(), go = f => { e.preventDefault(); f(); };
  if (k === 'escape') return go(() => { if (S.sheet) ACT.close(); else if (S.open) { const o = S.open; ACT.open(o); $(`[data-act=open][data-arg="${CSS.escape(o)}"]`)?.focus(); } });
  if (k === 'z') return go(ACT.undo);
  if (k === 't') return go(theme);
  if (k === 'e') return go(() => ACT.sheet('eff'));
  if (k === '[') return go(() => S.rail ? ACT.unrail('') : ACT.rail());
  if (railed() || S.sheet) return;
  if (k === 'q') return go(ACT.quota);
  if (/^[1-3]$/.test(k) && ask(S.open) && isOpen(ask(S.open)) && direct(ask(S.open))[k - 1]) return go(() => ACT.ans(S.open + '\n' + (k - 1)));
  if ((k === 'x' || k === 'w') && ask(S.open) && isOpen(ask(S.open))) return go(() => ACT.way(S.open + '\n' + (k === 'x' ? 'skip' : 'rewrite')));
  const d = {j: 1, arrowdown: 1, k: -1, arrowup: -1}[k];
  if (d) go(() => { const R = [...document.querySelectorAll('#strip .scroll [data-act=open]')], i = R.indexOf(document.activeElement); R[i < 0 ? (d > 0 ? 0 : R.length - 1) : Math.max(0, Math.min(R.length - 1, i + d))]?.focus(); });
});
for (const m of [touch, narrow]) m.addEventListener('change', draw);
addEventListener('resize', () => { if (N) draw(); });
listen(s => {
  // An open card whose text changed closes: a pick for the old text must not answer the new one.
  const moved = N ? N.asks.filter(a => s.asks.some(b => b.id === a.id && b.rev !== a.rev)) : [];
  if (moved.some(a => a.id === S.open)) S.open = null;
  if (moved.some(a => a.answer?.state === 'pending')) toast(t('err').stale);
  const old = S.keys; N = s; D = derive(); S.keys = D.alerts.map(v => v.key);
  const fresh = old && D.alerts.find(v => !old.includes(v.key));
  if (fresh) { S.fresh = D.alerts[0] === fresh; S.fly = fresh.key; clearTimeout(flyT); flyT = setTimeout(() => { S.fly = null; $('#fly')?.remove(); }, 8000); say(fresh.a + '. ' + fresh.b); }
  draw();
}, on => { if (on !== online) { online = on; draw(); } });
