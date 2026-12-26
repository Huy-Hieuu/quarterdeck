// The full screens behind the ring: what runs now, and all of one decision.
import {esc, brk, cap, t, span, project, linkName} from './common.js';
import {draw} from './pic.js';
import {flows, lanes, turns} from './chat.js';

const link = l => `<a class="go" href="${esc(l.url)}" target="_blank" rel="noopener noreferrer">${linkName(l)}</a>`;

export function tasks(N, ic) {
  const row = k => {
    const by = [k.agent, k.state === 'run' ? t('steps')[k.step] : k.label].filter(Boolean).join(' · ');
    return `<li class="job s-${esc(k.state)}">${ic(k.state)}<div><b>${esc(k.name)}</b><small>${esc(by)}</small>${k.why ? `<p>${t('forWhat')} ${esc(k.why)}</p>` : ''}${k.now && k.now !== k.label ? `<p>${esc(k.now)}</p>` : ''}${(k.links || []).slice(0, 1).map(link).join('')}</div></li>`;
  };
  const group = (state, title) => {
    const list = N.tasks.filter(k => k.state === state); if (!list.length && state !== 'run') return '';
    return `<h2>${t(title)}<span class="mono">${list.length}</span></h2>${list.length ? `<ul>${list.map(row).join('')}</ul>` : `<p class="sub">${t('nothingHere')}</p>`}`;
  };
  return `<div class="page jobs"><h1>${t('ringTasksLong')}</h1>${group('run', 'gRun')}${group('bad', 'gStuck')}${group('wait', 'gOthers')}
  <div class="also"><button data-v="fleet">${t('fleet')}</button><button data-v="dates">${t('dates')}</button><button data-v="week">${t('week')}</button></div></div>`;
}

// closely shows everything the record says. Nothing here can be picked.
export function closely(a, N) {
  const say = (k, s) => s ? `<p class="what"><b>${t(k)}:</b> ${esc(s)}</p>` : '', see = i => a.pic && !flows(a) ? `<div class="pic">${draw(a.pic, i)}${i >= 0 && a.pic.choices[i]?.say ? `<p class="says">${esc(a.pic.choices[i].say)}</p>` : ''}</div>` : '';
  const about = [a.name !== a.project && a.name, a.agent, a.since && t('waitsAge', {t: span(N.now - a.since)})].filter(Boolean);
  return `<div class="page closely"><p class="about">${project(a)}${about.map(s => ` · ${esc(s)}`).join('')}</p><h1>${brk(a.q)}</h1>
  ${flows(a) ? lanes(a).replaceAll('<button ', '<div ').replaceAll('</button>', '</div>') : a.pic ? `<h2>${t('asIs')}</h2>${see(-1)}` : ''}
  ${a.body ? `<p class="what body">${esc(a.body)}</p>` : ''}${a.what ? `<p class="what">${brk(a.what)}</p>` : ''}${say('onHold', a.waits)}${say('suggests', a.recommend)}
  ${a.opts?.length ? `<h2>${t('choices')}<span class="mono">${a.opts.length}</span></h2><ol>${a.opts.map((o, i) => `<li><b>${i + 1} ${esc(o.l)}</b>${o.rec ? `<small class="s-done">${t('recommended')}</small>` : ''}${o.d ? `<p>${esc(cap(o.d))}</p>` : ''}${o.why ? `<p>${esc(cap(o.why))}</p>` : ''}${a.pic?.choices[i] ? see(i) : ''}</li>`).join('')}</ol>` : ''}
  ${a.links?.length ? `<div class="goes">${a.links.map(link).join('')}</div>` : ''}
  ${a.thread?.length ? `<h2>${t('talkName')}</h2><div class="thread">${turns(a, N)}</div>` : ''}
  ${a.raw ? `<h2>${t('record')}</h2><pre class="raw">${esc(a.raw)}${a.cut ? `\n[${t('cutText')}]` : ''}</pre>` : ''}</div>`;
}
