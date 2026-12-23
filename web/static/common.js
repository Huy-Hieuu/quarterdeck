// Shared by the deck and the strip: words, times, icons, and the talk with the server.
export const $ = (s, r = document) => r.querySelector(s), $$ = (s, r = document) => [...r.querySelectorAll(s)];
// Every text of a record passes here before it becomes HTML.
export const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({'&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'}[c]));
export const cap = s => s ? s[0].toUpperCase() + s.slice(1) : '';
export const cut = (s, n) => s.length > n ? s.slice(0, n - 1).trimEnd() + '…' : s;

const meta = n => $(`meta[name=${n}]`)?.content || '';
export const lang = meta('lang') === 'vi' ? 'vi' : 'en';
const vi = lang === 'vi';

const EN = {
  now: 'Now', week: '7 days', theme: 'Light / dark (T)', close: 'Close', screens: 'Screens',
  waitYou: 'waiting for you', forYou: 'waiting for you', waited: 'waited', stuck: 'stuck', restOk: 'rest ok', allOk: 'all ok', quietNames: 'no news for a day', quietDay: 'no agent is running',
  lost: 'Lost', lostTip: 'added up over {n} agents since {t}', decisions: 'Decisions', timeline: 'Time line', later: 'Later', tomorrow: 'Tomorrow',
  calm: 'Nothing waits for you', chosen: 'Chosen', change: 'Click to change', sending: 'Sending', sent: 'Sent', failed: 'Not sent',
  recommended: 'Recommended', suggests: 'The agent suggests', onHold: 'On hold', answerBy: 'Answer by', open: 'Open', record: 'Full record', hideRecord: 'Hide record', cutText: 'the text was cut',
  askHint: 'Ask about this', replyHint: 'Type your reply', askOff: 'Questions are off: no ask command in the config', ask: 'Ask', reply: 'Reply', thenEnter: 'Type, then Enter', yourReply: 'Reply', drop: 'Cancel',
  thinking: 'Looking it up', per: 'from', useIt: 'Use this as the reply', asking: 'It is a question',
  chips: ['What is this about?', 'What if I wait?', 'What could go wrong?'],
  err: {off: 'Questions are off.', busy: 'Another question is still running. Try again in a moment.', timeout: 'No answer in time.', failed: 'The ask command failed.', net: 'The server does not answer.', stale: 'The question changed. Do not send this reply, read the card again.'},
  copied: 'Copied', undo: 'Undo', undone: 'Undone', copyFail: 'Could not copy. The reply is',
  more: 'more', old: 'older than 30 days', loose: 'reported without a record', closed: 'already settled', answered: 'answered, still open',
  away: 'You were away', finished: 'finished', seen: 'Seen', whileAway: 'Finished while you were away', openQuota: 'Open quota',
  steps: ['Learn', 'Build', 'Test', 'Review', 'Done'],
  forWhat: 'For', nowRow: 'Now', note: 'Note', because: 'Why', fix: 'Fix', repeats: 'Repeats', times: '{n} times / 7 days', noName: 'The log does not name the task', perRex: 'seen in the terminal only', ago: '{t} ago',
  waits: {job: 'running job', client: 'client', customer: 'client', review: 'review', captain: 'you', decision: 'a decision', access: 'access', window: 'time window', 'dev-window': 'time window', lock: 'another job', external: 'someone else', firstmate: 'first mate', vpn: 'VPN', time: 'the time'},
  waitsFor: 'waits for {w}', waitsShort: 'for {w}', waiting: 'waiting', silent: 'silent {t}', unread: 'your comment is not read', running: 'running', done: 'done',
  left: 'left', reset: 'reset', resets: 'resets', noReset: '0 resets', ends: 'ends', end: 'end', useBefore: 'use before', saved: 'Saved resets', none: 'none', inUse: 'in use', resetEnds: 'reset ends', fullAgain: 'full again', expire: '{n} {e} {d}',
  useReset: 'Use 1 reset before {d}', hasLeft: '{n} has {p}% left', quotaOk: 'Enough for now', lowest: '{n} is the lowest, {p}%', noQuota: 'No quota yet', unknown: 'unknown',
  counted: 'Counted from the logs, roughly', even: 'even split', share: 'share', working: 'working', noWeek: 'Nothing to count yet',
  evenOk: 'The work is split evenly', mostOf: '{a} does most of the work', idle: '{a} is almost idle', mostStuck: '{a} is stuck most',
  repeated: 'Repeated errors', frictions: 'What slows you down', met: 'What', count: 'Count', loop: 'Improvement loop', again: 'Measured again', daily: '{t} every day', nothing: 'Nothing found',
  st: {you: 'needs you', wait: 'waiting', run: 'being fixed', done: 'fixed'}, sources: 'Sources', on: 'ok', off: 'not set up', down: 'no answer',
  offline: 'No connection', since: 'since {t}', noFleet: 'No agents yet', noFleetHint: 'Add a firstmate home to the config, or start with --demo.', others: 'No work: {n}',
  try: 'Try:', normal: 'normal', back8: 'back after 8 hours', nothingWaits: 'nothing waits for you',
  // strip
  tasksWait: ['1 thing waits for you', '{n} things wait for you'], min: '{n} min', stuckRest: '{n} stuck, rest ok', awayDone: 'Away {t}: {n} finished', next: 'Next: {n}, {t}', nothingUrgent: 'Nothing urgent',
  notYou: 'Does not need you', justDone: '1 just finished', effect: 'Effectiveness', rules: 'When it may interrupt you', collapse: 'Collapse  [', expandStrip: 'Open the strip', openDeck: 'Open the deck', dismiss: 'Later',
  used: 'Used', fixed: 'Fixed', openIt: 'Open', stands: '{a} stopped', noted: 'Noted', laterUntil: 'Asked again tomorrow', copyAgain: 'Copy again', askAgain: 'Ask again', pasteTo: 'Paste it to {a}', yourChoice: 'You chose',
  last6: 'Last {n} hours', loopHead: 'Improvement loop', you: 'You', agentErrors: 'Agents, repeated errors', measure: 'Now', unknownWhy: 'not known yet',
  levels: ['Say', 'Mark', 'Quiet'], levelsHint: 'Say: one line appears. Mark: only a number or a sign changes.', rDue: 'Has a deadline', rBad: 'Broken, only you can fix it', rAsk: 'New question', rStuck: 'Stuck on someone else', rDone: 'Something finished', always: 'Always said', nowNone: 'None now', onlyNoted: 'Only noted', nWait: '{n} waiting',
  narrowHint: 'This is the narrow strip. Keep it open next to your terminal.', eNow: 'something breaks', eAsk: 'a question comes', eDone: 'a task finishes', eRule: 'Rule', more1: 'More', timeTo: 'to', inDeck: 'Answer in the deck'
};
const VI = {
  now: 'Bây giờ', week: '7 ngày', theme: 'Sáng / tối (T)', close: 'Đóng', screens: 'Màn hình',
  waitYou: 'đợi bạn', forYou: 'đợi bạn', waited: 'đã đợi', stuck: 'kẹt', restOk: 'còn lại ổn', allOk: 'tất cả ổn', quietNames: 'im lặng hơn 1 ngày', quietDay: 'không có agent nào chạy',
  lost: 'Mất', lostTip: 'cộng cả {n} agent từ {t}', decisions: 'Quyết định', timeline: 'Dòng thời gian', later: 'Sau đó', tomorrow: 'Mai',
  calm: 'Không còn gì đợi bạn', chosen: 'Đã chọn', change: 'Bấm để đổi', sending: 'Đang gửi', sent: 'Đã gửi', failed: 'Chưa gửi được',
  recommended: 'Nên chọn', suggests: 'Agent đề nghị', onHold: 'Đang dừng', answerBy: 'Trả lời trước', open: 'Mở', record: 'Bản ghi gốc', hideRecord: 'Ẩn bản ghi', cutText: 'chữ gốc bị cắt',
  askHint: 'Hỏi về việc này', replyHint: 'Gõ câu trả lời', askOff: 'Hỏi đáp đang tắt: chưa có lệnh ask trong config', ask: 'Hỏi', reply: 'Trả lời', thenEnter: 'Gõ rồi Enter', yourReply: 'Trả lời', drop: 'Bỏ',
  thinking: 'Đang tra', per: 'theo', useIt: 'Dùng câu này làm trả lời', asking: 'Tôi đang hỏi',
  chips: ['Việc này là gì?', 'Để đó thì sao?', 'Có rủi ro gì?'],
  err: {off: 'Hỏi đáp đang tắt.', busy: 'Đang trả lời một câu khác. Thử lại sau chút nữa.', timeout: 'Quá lâu, chưa có câu trả lời.', failed: 'Lệnh ask bị lỗi.', net: 'Server không trả lời.', stale: 'Câu hỏi đã đổi. Đừng gửi câu trả lời này, đọc lại thẻ.'},
  copied: 'Đã chép', undo: 'Hoàn tác', undone: 'Đã hoàn tác', copyFail: 'Không chép được. Câu trả lời là',
  more: 'việc nữa', old: 'cũ hơn 30 ngày', loose: 'chỉ báo, không có bản ghi', closed: 'đã ngã ngũ', answered: 'đã trả lời, chưa đóng',
  away: 'Bạn vắng', finished: 'việc xong', seen: 'Đã xem', whileAway: 'Xong khi bạn vắng', openQuota: 'Mở quota',
  steps: ['Hiểu', 'Làm', 'Thử', 'Duyệt', 'Xong'],
  forWhat: 'Để', nowRow: 'Giờ', note: 'Còn', because: 'Vì', fix: 'Sửa', repeats: 'Lặp', times: '{n} lần / 7 ngày', noName: 'Log không ghi tên việc', perRex: 'chỉ thấy trong terminal', ago: '{t} trước',
  waits: {job: 'job đang chạy', client: 'khách', customer: 'khách', review: 'review', captain: 'bạn', decision: 'quyết định', access: 'quyền truy cập', window: 'khung giờ', 'dev-window': 'khung giờ', lock: 'việc khác', external: 'người khác', firstmate: 'first mate', vpn: 'VPN', time: 'đến giờ'},
  waitsFor: 'chờ {w}', waitsShort: 'chờ {w}', waiting: 'đang chờ', silent: 'im {t}', unread: 'chưa đọc comment của bạn', running: 'đang chạy', done: 'xong',
  left: 'Còn lại', reset: 'reset', resets: 'reset', noReset: '0 reset', ends: 'hết', end: 'hết', useBefore: 'dùng trước', saved: 'Reset để dành', none: 'không có', inUse: 'đang dùng', resetEnds: 'hạn reset', fullAgain: 'đầy lại', expire: '{n} {e} {d}',
  useReset: 'Dùng 1 reset trước {d}', hasLeft: '{n} còn {p}%', quotaOk: 'Còn đủ dùng', lowest: '{n} thấp nhất, {p}%', noQuota: 'Chưa có số quota', unknown: 'chưa rõ',
  counted: 'Đếm từ log, gần đúng', even: 'chia đều', share: 'phần', working: 'đang làm', noWeek: 'Chưa có gì để đếm',
  evenOk: 'Việc chia khá đều', mostOf: '{a} làm phần lớn việc', idle: '{a} gần như trống', mostStuck: '{a} kẹt nhiều nhất',
  repeated: 'Lỗi lặp lại', frictions: 'Bạn hay vướng', met: 'Gặp', count: 'Số lần', loop: 'Vòng cải tiến', again: 'Đo lại', daily: '{t} mỗi ngày', nothing: 'Không thấy gì',
  st: {you: 'cần bạn', wait: 'đang chờ', run: 'đang sửa', done: 'đã sửa'}, sources: 'Nguồn', on: 'ổn', off: 'chưa bật', down: 'không trả lời',
  offline: 'Mất kết nối', since: 'từ {t}', noFleet: 'Chưa có agent nào', noFleetHint: 'Thêm một firstmate home vào config, hoặc chạy với --demo.', others: 'Không có việc: {n}',
  try: 'Thử:', normal: 'bình thường', back8: 'về sau 8 giờ', nothingWaits: 'không còn gì đợi bạn',
  tasksWait: ['1 việc đợi bạn', '{n} việc đợi bạn'], min: '{n} phút', stuckRest: '{n} kẹt, còn lại ổn', awayDone: 'Vắng {t}: {n} xong', next: 'Tiếp theo: {n}, {t}', nothingUrgent: 'Không có gì gấp',
  notYou: 'Không cần bạn', justDone: '1 vừa xong', effect: 'Hiệu quả', rules: 'Khi nào được ngắt bạn', collapse: 'Thu gọn  [', expandStrip: 'Mở thanh', openDeck: 'Mở trạm điều khiển', dismiss: 'Để sau',
  used: 'Đã dùng', fixed: 'Đã sửa', openIt: 'Mở', stands: '{a} đứng', noted: 'Đã ghi', laterUntil: 'Mai nhắc lại', copyAgain: 'Chép lại', askAgain: 'Hỏi lại', pasteTo: 'Dán cho {a}', yourChoice: 'Bạn chọn',
  last6: '{n} giờ qua', loopHead: 'Vòng cải thiện', you: 'Bạn', agentErrors: 'Agent, lỗi lặp lại', measure: 'Đo', unknownWhy: 'Chưa rõ',
  levels: ['Nói', 'Dấu', 'Im'], levelsHint: 'Nói: hiện một dòng. Dấu: chỉ đổi số hoặc ký hiệu.', rDue: 'Có hạn', rBad: 'Hỏng, chỉ bạn sửa được', rAsk: 'Câu hỏi mới', rStuck: 'Kẹt vì người khác', rDone: 'Có việc xong', always: 'Luôn nói', nowNone: 'Đang không có', onlyNoted: 'Chỉ ghi lại', nWait: '{n} đang đợi',
  narrowHint: 'Đây là thanh bên hẹp. Mở nó cạnh terminal của bạn.', eNow: 'có sự cố', eAsk: 'có câu hỏi', eDone: 'có việc xong', eRule: 'Luật', more1: 'Thêm', timeTo: 'đến', inDeck: 'Trả lời ở trạm điều khiển'
};
const T = vi ? VI : EN;
export const t = (k, v = {}) => { const s = T[k] ?? k; return typeof s === 'string' ? s.replace(/\{(\w+)\}/g, (_, n) => v[n] ?? '') : s; };

// time
const two = n => String(n).padStart(2, '0'), date = s => new Date(s * 1000);
export const hm = s => { const d = date(s); return two(d.getHours()) + ':' + two(d.getMinutes()); };
export const dur = s => { const m = Math.round(s / 60); return (m >= 60 ? Math.floor(m / 60) + (vi ? 'g' : 'h') : '') + (m < 60 ? m + (vi ? 'p' : 'm') : m % 60 ? two(m % 60) : ''); };
export function span(s) { // one unit, in words
  const m = Math.max(1, Math.round(s / 60)), h = Math.round(m / 60), d = Math.round(m / 1440);
  if (m < 60) return m + (vi ? ' phút' : ' min');
  if (h < 24) return h + (vi ? ' giờ' : ' h');
  return d + (vi ? ' ngày' : d === 1 ? ' day' : ' days');
}
export const midnight = (s, add = 0) => { const d = date(s); return new Date(d.getFullYear(), d.getMonth(), d.getDate() + add) / 1000; };
export const dayOf = (s, now) => Math.round((midnight(s) - midnight(now)) / 86400); // 0 today, 1 tomorrow
const WD = vi ? ['CN', 'T2', 'T3', 'T4', 'T5', 'T6', 'T7'] : ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];
const WDL = vi ? ['Chủ Nhật', 'thứ Hai', 'thứ Ba', 'thứ Tư', 'thứ Năm', 'thứ Sáu', 'thứ Bảy'] : ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];
const MON = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
export const wday = (s, long) => (long ? WDL : WD)[date(s).getDay()];
export const day = s => { const d = date(s); return vi ? d.getDate() + '/' + (d.getMonth() + 1) : d.getDate() + ' ' + MON[d.getMonth()]; };
// a limit at 23:59 or 00:00 belongs to the day that ends
export function dayName(s, now, long) {
  const n = dayOf(s, now);
  return n === 0 ? '' : n === 1 ? (vi ? 'mai' : long ? 'tomorrow' : 'tmr') : n > 0 && n < 7 ? wday(s, long) : day(s);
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
export function waitWord(x, now, short) { // why a task does not move, in two or three words
  if (x.wait === 'unread') return t('unread');
  if (x.silent) return t('silent', {t: span(now - x.at)});
  if (x.until > now) return when(x.until, now);
  if (x.wait) return t(short ? 'waitsShort' : 'waitsFor', {w: t('waits')[x.wait] || x.wait.replace(/-/g, ' ').replace(/\b(uat|prod|dev|api|pr|qa)\b/g, m => m.toUpperCase())});
  return x.state === 'bad' ? t('stuck') : x.state === 'run' ? t('running') : x.state === 'done' ? t('done') : x.state === 'you' ? t('forYou') : t('waiting');
}
export function lowAccount(accounts, now) { // an account that runs dry while it still has a reset that ends soon
  return accounts.filter(a => a.known && a.left <= 15 && a.expiring && a.expires > now && a.expires < now + 7 * 86400).sort((a, b) => a.expires - b.expires || a.left - b.left)[0];
}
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
export function isQuestion(s) {
  const w = (bare(s).toLowerCase().match(/[\p{L}\p{N}]+/gu) || []).join(' ');
  return /\?\s*$/.test(s) || /^(what|why|how|when|where|who|which|is|are|was|were|does|do|did|can|could|should|will|would|has|have)\b/.test(w) ||
    /\b(sao|gi|nao|bao nhieu|bao lau|bao gio|o dau|la ai|may gio)\b/.test(w) || /\b(khong|ko|k|chua|ha|nhi)$/.test(w);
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
