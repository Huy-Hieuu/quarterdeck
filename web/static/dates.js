// The page of coming dates: a list by day, and one line to add the next one.
import {esc, t, hm, day, dayOf, wday, cap, span} from './common.js';

const dayWord = (s, now) => {
  const n = dayOf(s, now);
  return n === 0 ? t('today') : n < 0 ? t('passed') : (n === 1 ? cap(t('tomorrow')) + ', ' : '') + cap(wday(s, true)) + ' ' + day(s);
};

// says is when a date will be, in the words of the server.
export const line = d => `<b>${esc(d.says)}</b>${d.title ? ' ' + esc(d.title) : ''}`;

export function dates(list, now, draft, preview) {
  let last = '';
  const row = d => {
    const word = d.when ? dayWord(d.when, now) : t('noDay'), head = word === last ? '' : `<h2 class="${d.when && dayOf(d.when, now) === 0 ? 'on' : ''}">${esc(word)}</h2>`, left = d.when - now;
    last = word;
    const about = [d.who && t('with', {n: d.who}), d.prep && t('prep') + ': ' + d.prep].filter(Boolean).join(' ');
    return `${head}<div class="dt${d.tentative ? ' maybe' : ''}"><span class="mono">${d.timed ? hm(d.when) : '·'}</span><div><b>${esc(d.title)}</b>${about ? `<small>${esc(about)}</small>` : ''}</div><span class="note">${d.tentative ? t('tentative') : d.timed && left > 0 && left < 86400 && dayOf(d.when, now) === 0 ? t('inTime', {t: span(left)}) : ''}</span><button data-ends="${esc(d.id)}">${t('dateDone')}</button></div>`;
  };
  return `<div class="page dates"><h1>${t('dates')}</h1><p class="sub">${list.length ? t('nDates', {n: list.length}) : t('noDatesHint')}</p>
  <form class="field add"><input name="date" maxlength="300" autocomplete="off" aria-label="${t('dateHint')}" placeholder="${t('dateHint')}" value="${esc(draft)}"><button aria-label="${t('kAdd')}">+</button></form><p class="says" aria-live="polite">${preview}</p>
  ${list.map(row).join('')}</div>`;
}
