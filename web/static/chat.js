// A decision as a chat with the agent that owns it: the flows of its choices,
// what was said, and what stands beside it.
import {esc, cut, cap, t, hm, day, dayOf, dayName, when, soon, ending, ranked, limits} from './common.js';

// Without a forward command a helper answers, and it says so.
export const owner = (a, N) => !N.can.forward && N.can.ask ? t('helper') : a.agent || t('fleet');
// an answer of the agent that he has not seen
export const news = a => (a.thread || []).some(x => x.team && !x.seen);

/* the flows: one lane for each choice, and one for how it is now */
export const flows = a => (a.opts || []).some(o => o.flow?.length);
const same = (a, b) => a.trim().toLowerCase() === b.trim().toLowerCase();
function common(a, b) { // the longest list of steps that both have, in order
  const n = Array.from({length: a.length + 1}, () => Array(b.length + 1).fill(0)), out = [];
  for (let i = a.length - 1; i >= 0; i--) for (let j = b.length - 1; j >= 0; j--) n[i][j] = same(a[i], b[j]) ? n[i + 1][j + 1] + 1 : Math.max(n[i + 1][j], n[i][j + 1]);
  for (let i = 0, j = 0; i < a.length && j < b.length;) if (same(a[i], b[j])) { out.push(a[i]); i++; j++; } else if (n[i + 1][j] >= n[i][j + 1]) i++; else j++;
  return out;
}
const SIGN = {good: '✓', warn: '▲', bad: '✕'};
// Shared steps are quiet and stand in the same row of every lane. What only
// one choice has is what the eye looks for.
export function lanes(a, pv = -1) {
  const own = a.opts.map((o, i) => ({i, l: o.l, rec: o.rec, steps: o.flow || [], end: o.end})).filter(l => l.steps.length);
  const all = own.map(l => l.steps).reduce(common), list = [...(a.now?.length ? [{i: -1, l: t('asIs'), steps: a.now}] : []), ...own];
  const spots = list.map(l => {
    const has = l.i < 0 ? common(all, l.steps) : all; let part = 0, n = 0, next = 0;
    return l.steps.map(s => {
      if (next >= has.length || !same(s, has[next])) return {part, n: n++};
      while (!same(all[part], s)) part++;
      n = 0; next++;
      return {part: part++, shared: true};
    });
  });
  const room = Array(all.length + 1).fill(0), start = [0];
  spots.flat().forEach(s => { if (!s.shared) room[s.part] = Math.max(room[s.part], s.n + 1); });
  all.forEach((_, i) => start.push(start[i] + room[i] + 1));
  const rows = start.at(-1) + room.at(-1), row = s => start[s.part] + (s.shared ? room[s.part] : s.n);
  const mine = (l, s) => own.length > 1 && l.i >= 0 && !own.some(o => o !== l && o.steps.some(x => same(x, s)));
  return `<div class="flows${pv >= 0 ? ' lit' : ''}" style="--n:${list.length}">${list.map((l, k) => {
    const at = spots[k].map(row); let body = '';
    for (let r = 0; r < rows; r++) {
      const i = at.indexOf(r);
      body += i >= 0 ? `<span class="fs${i ? '' : ' start'}${mine(l, l.steps[i]) ? ' own' : ''}">${esc(l.steps[i])}</span>` : `<span class="fg${r > at[0] && (r < at.at(-1) || l.end) ? ' on' : ''}"></span>`;
    }
    const tone = SIGN[l.end?.tone] ? l.end.tone : '';
    return `<button class="fl${l.i < 0 ? ' is' : ''}${l.i === pv && pv >= 0 ? ' on' : ''}" data-pv="${l.i}" aria-pressed="${l.i === pv && pv >= 0}"><b>${l.i < 0 ? '' : l.i + 1 + ' '}${esc(l.l)}${l.rec ? ` <em>${t('recommended').toLowerCase()}</em>` : ''}</b>${body}${l.end ? `<span class="fe ${tone}"><i>${SIGN[tone] || '○'}</i> ${esc(l.end.text)}</span>` : ''}</button>`;
  }).join('')}</div>`;
}
// light shows one lane and leaves the others in the back
export function light(el, pv) {
  el.classList.toggle('lit', pv >= 0);
  for (const l of el.children) { const on = pv >= 0 && +l.dataset.pv === pv; l.classList.toggle('on', on); l.setAttribute('aria-pressed', on); }
}

/* what was said: his words on the right, the agent's on the left */
export function turns(a, N, list = a.thread || []) {
  const who = owner(a, N), came = {}; let out = '', busy = false;
  list.forEach((x, i) => { // an answer stands where the talk was when it came
    if (!x.team) return;
    let at = i; while (list[at + 1]?.at <= x.teamAt) at++;
    (came[at] ||= []).push(i);
  });
  // What the helper did not know is no answer when there is an agent to ask.
  const silent = x => !x.a && (!x.unknown || N.can.forward);
  const them = (name, text, src, at, about) => `<div class="them"><small>${esc(name)}${at ? ' · ' + esc(when(at, N.now)) : ''}</small><div><p>${esc(text)}</p>${about ? `<small>› ${esc(cut(about, 80))}</small>` : ''}${src ? `<small>${t('per')} ${esc(src)}</small>` : ''}</div></div>`;
  const think = name => `<div class="them think"><small>${esc(t('replying', {n: name}))}<i></i><i></i><i></i></small></div>`;
  list.forEach((x, i) => {
    const last = i === list.length - 1, n = {n: who}; let word = '', bad = false, again = null;
    if (x.team || x.wait || !silent(x)) word = '';
    else if (x.on === 'sending') word = t('sendingTo', n);
    else if (x.on === 'sent') word = x.busy ? '' : t('sentTo', n);
    else if (x.on === 'failed') { word = t('notSentTo', n); bad = true; again = x.id; }
    else if (x.err === 'off') word = last ? t('err').off : '';
    else if (x.err) { word = t('err')[x.err] || t('err').failed; bad = true; again = last ? '' : null; }
    busy ||= x.busy && !x.team;
    const next = list[i + 1], shown = last || bad || came[i] || !silent(x) || next.on !== x.on || next.at - x.at > 60;
    out += `<div class="me"><p>${esc(x.q)}</p>${shown ? `<small${bad ? ' class="s-bad"' : ''}>${esc([word, when(x.at, N.now)].filter(Boolean).join(' · '))}${again != null ? ` <button class="use" data-again="${esc(again)}">${t('sendAgain')}</button>` : ''}</small>` : ''}</div>`;
    if (!silent(x)) out += them(t('helper'), x.a || t('notKnown'), x.src);
    if (x.wait) out += think(t('helper'));
    (came[i] || []).forEach(k => { const y = list[k]; out += them(a.agent, y.team, y.teamSrc, y.teamAt, k === i ? '' : y.q); });
  });
  return out + (busy ? think(who) : '');
}

/* what stands beside the chat when the screen has the room */
export function side(N, ic) {
  const count = s => N.agents.filter(a => a.state === s).length, bad = count('bad'), run = count('run');
  const team = N.agents.slice(0, 7).map(a => { const k = N.tasks.find(k => k.id === a.task); return `<li>${ic(a.state)}<span>${esc(a.name)}</span><small>${esc(k?.name)}</small></li>`; }).join('');
  const quota = ranked(N.accounts, N.now).slice(0, 6).map(a => `<li><span>${esc(a.name)}</span>${a.noLogin ? `<em class="s-you">${t('loginGone')}</em>` : `${a.expiring ? `<small class="mono${soon(a, N.now) ? ' s-you' : ''}">${esc(day(a.expires))}</small>` : ''}${a.known ? ['session', 'week', 'other'].map(k => limits(a).find(l => l.key === k)).map((l, i) => l || i < 2 ? `<em class="mono pc${l?.tight ? ' s-bad' : ''}">${l ? l.left + '%' : ''}</em>` : '').join('') : '<em>?</em>'}`}</li>`).join('');
  const near = ending(N.accounts, N.now), dates = (N.plan?.dates || []).filter(d => d.when && dayOf(d.when, N.now) >= 0 && !(d.timed && d.when < N.now)).slice(0, 4);
  const head = (view, key, name, right, cls = '') => `<button class="hd" data-v="${view}"><kbd>${key}</kbd>${name}<span class="${cls}">${right}</span></button>`;
  return `${N.agents.length ? `<section>${head('fleet', 'A', t('fleet'), bad ? `${bad} ${t('stuck')}` : `${run} ${t('working')}`, bad ? 's-bad' : '')}<ul>${team}</ul>${N.agents.length > 7 ? `<p>${t('moreAgents', {n: N.agents.length - 7})}</p>` : ''}</section>` : ''}
  ${N.accounts.length ? `<section>${head('quota', 'Q', t('quotaName'), `<i>${t('limit:session')}</i><i>${t('limit:week')}</i>`, 'pcs')}<ul>${quota}</ul>${near ? `<p class="s-you">${esc(near)}</p>` : ''}</section>` : ''}
  <section>${head('dates', 'D', t('dates'), '')}${dates.length ? `<ul class="when">${dates.map(d => `<li><small>${dayOf(d.when, N.now) ? esc(cap(dayName(d.when, N.now))) : d.timed ? hm(d.when) : t('today')}</small><span>${esc(d.title)}</span></li>`).join('')}</ul>` : `<p>${t('noNext')}</p>`}</section>`;
}
