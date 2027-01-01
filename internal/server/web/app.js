'use strict';
const $ = id => document.getElementById(id);
let lang = localStorage.lang in I18N ? localStorage.lang : 'uz';
let state = null, days = [], lost = false, sentLang = '';
const t = () => I18N[lang];

const el = (tag, props = {}, ...kids) => {
  const node = Object.assign(document.createElement(tag), props);
  node.append(...kids);
  return node;
};
const svg = (tag, attrs, text) => {
  const node = document.createElementNS('http://www.w3.org/2000/svg', tag);
  for (const [k, v] of Object.entries(attrs)) node.setAttribute(k, v);
  if (text !== undefined) node.textContent = text;
  return node;
};
const num = (v, digits = 1) => v.toLocaleString(t().locale, { maximumFractionDigits: digits });
const bytes = b => b >= 1e9 ? [num(b / 1e9), 'GB'] : [num(b / 1e6, 0), 'MB'];
const size = b => bytes(b).join(' ');
const label = d => d.name || (d.owner ? `${d.owner}: ${t()[`kind_${d.kind || 'other'}`].toLowerCase()}` : d.thisHost ? t().thisHost
  : d.kind ? t()[`kind_${d.kind}`] : d.ip || `${t().unnamed} …${d.mac.slice(-5)}`);

// Speed thresholds in Mbit/s for the one-sentence summary.
function headline() {
  const s = state.live.at(-1);
  if (!s) return t().loading;
  const total = s.down + s.up;
  let text = total < 1 ? t().quiet : total < 20 ? t().normal : t().busy;
  const top = state.devices.filter(d => d.online).sort((a, b) => b.share - a.share)[0];
  if (total >= 1 && top && top.share >= 0.4) text += ' ' + t().top(label(top));
  return text;
}

// Simple line glyphs: this computer, a phone (private address) or anything else.
const GLYPHS = {
  computer: 'M3.5 4h11v8h-11zM1.5 14.5h15',
  phone: 'M5.5 2.5h7v13h-7zM8 13.5h2',
  tv: 'M2.5 4h13v8.5h-13zM6 15.5h6M9 12.5v3',
  other: 'M2.5 7a10 10 0 0 1 13 0M5 10a6 6 0 0 1 8 0M9 13.5v.1',
};
function glyph(d) {
  const node = svg('svg', { viewBox: '0 0 18 18', class: 'glyph', 'aria-hidden': 'true' });
  node.append(svg('path', { d: GLYPHS[d.kind || (d.thisHost ? 'computer' : d.private ? 'phone' : 'other')] }));
  return node;
}

function device(d) {
  const state_ = d.pps >= 100 ? t().active : d.pps >= 5 ? t().some : t().idle;
  const meta = [];
  if (d.blocked) {
    meta.push(t().blocked);
  } else if (d.online) {
    const q = d.link >= 100 ? t().good : d.link >= 40 ? t().fair : t().weak;
    meta.push(detailed ? `${q}, ${num(d.link, 0)} Mbit` : q);
  } else {
    meta.push(t().seen(new Date(d.lastSeen * 1000).toLocaleString(t().locale, { day: 'numeric', month: '2-digit', hour: '2-digit', minute: '2-digit' })));
  }
  if (d.thisHost && d.name) meta.push(t().thisHost);
  if (detailed && d.private && !d.thisHost) meta.push(t().private);
  if (d.via) meta.push(t().viaRepeater);

  const button = el('button', { className: 'device', type: 'button' }, glyph(d), el('b', { textContent: label(d) }));
  button.dataset.mac = d.mac;
  if (d.online) {
    const fill = el('i');
    fill.style.width = `${Math.round(d.share * 100)}%`;
    button.append(el('span', { className: 'state', textContent: detailed ? `${state_}, ${num(d.share * 100, 0)}%` : state_ }),
      el('span', { className: 'bar' }, fill));
  }
  button.append(el('span', { className: 'meta', textContent: meta.join(', ') }));
  return el('li', {}, button);
}

function fill(list, items) {
  // Keep keyboard focus on the same device across live updates.
  const focused = list.contains(document.activeElement) ? document.activeElement.dataset.mac : null;
  list.replaceChildren(...(items.length ? items.map(device) : [el('li', { className: 'empty', textContent: t().none })]));
  if (focused) list.querySelector(`[data-mac="${focused}"]`)?.focus();
}

// niceMax returns a round axis maximum at or above v.
function niceMax(v, floor) {
  v = Math.max(v, floor);
  const step = 10 ** Math.floor(Math.log10(v));
  return [1, 2, 4, 5, 10].map(m => m * step).find(m => m >= v);
}

function frame(chart, max, unit) {
  const w = chart.clientWidth || 600, h = chart.clientHeight || 190;
  const box = { left: 44, right: w - 8, top: 28, bottom: h - 22 };
  chart.setAttribute('viewBox', `0 0 ${w} ${h}`);
  chart.replaceChildren();
  for (const f of [0, 0.5, 1]) {
    const y = box.bottom - f * (box.bottom - box.top);
    chart.append(svg('line', { x1: box.left, x2: box.right, y1: y, y2: y, class: 'grid' }),
      svg('text', { x: box.left - 6, y: y + 4, 'text-anchor': 'end' }, num(max * f, 2)));
  }
  chart.append(svg('text', { x: 0, y: 10 }, unit));
  box.y = v => box.bottom - v / max * (box.bottom - box.top);
  return box;
}

let liveHit = null;
function drawLive() {
  const chart = $('live'), data = state.live;
  const max = niceMax(Math.max(0, ...data.map(s => Math.max(s.down, s.up))), 2);
  const box = frame(chart, max, 'Mbit/s');
  const end = data.at(-1)?.at ?? 0, span = 300;
  const x = at => box.right - (end - at) / span * (box.right - box.left);
  chart.setAttribute('aria-label', t().liveCaption);
  for (const key of ['down', 'up']) {
    // Break the line where measurements are missing.
    const d = data.map((s, i) => `${i && s.at - data[i - 1].at <= 20 ? 'L' : 'M'}${x(s.at).toFixed(1)} ${box.y(s[key]).toFixed(1)}`).join('');
    if (d) {
      // A soft fill under each unbroken stretch of the line.
      for (const part of d.split('M').filter(Boolean)) {
        const points = part.split('L'), first = points[0].split(' ')[0], last = points.at(-1).split(' ')[0];
        chart.append(svg('path', { d: `M${part}L${last} ${box.bottom}L${first} ${box.bottom}Z`, fill: `var(--${key})`, opacity: 0.1 }));
      }
    }
    chart.append(svg('path', { d, fill: 'none', stroke: `var(--${key})`, 'stroke-width': 2, 'stroke-linejoin': 'round', 'stroke-linecap': 'round' }));
  }
  liveHit = { data, x };
}

let daysHit = null;
function drawDays() {
  const chart = $('days');
  const max = niceMax(Math.max(0, ...days.map(d => Math.max(d.down, d.up))) / 1e9, 0.1);
  const box = frame(chart, max, 'GB');
  chart.setAttribute('aria-label', t().historyCaption);
  const slot = (box.right - box.left) / 30, width = Math.max(2, Math.min(12, slot / 2 - 2));
  const dates = Array.from({ length: 30 }, (_, i) => { const d = new Date(); d.setDate(d.getDate() - 29 + i); return d.toLocaleDateString('sv'); });
  const byDay = new Map(days.map(d => [d.day, d]));
  dates.forEach((day, i) => {
    const mid = box.left + slot * (i + 0.5), v = byDay.get(day);
    ['down', 'up'].forEach((key, k) => {
      if (!v || !v[key]) return;
      const x = mid + (k ? 1 : -width - 1), y = box.y(v[key] / 1e9), r = Math.min(3, box.bottom - y);
      chart.append(svg('path', { d: `M${x} ${box.bottom}V${y + r}q0 ${-r} ${r} ${-r}h${width - 2 * r}q${r} 0 ${r} ${r}V${box.bottom}z`, fill: `var(--${key})` }));
    });
    if (i % 7 === 1) chart.append(svg('text', { x: mid, y: box.bottom + 16, 'text-anchor': 'middle' }, day.slice(8) + '.' + day.slice(5, 7)));
  });
  daysHit = { dates, byDay, x: i => box.left + slot * (i + 0.5) };

  const rows = days.slice().reverse().map(d => el('tr', {}, el('td', { textContent: d.day }), el('td', { textContent: size(d.down) }), el('td', { textContent: size(d.up) })));
  $('daysTable').replaceChildren(el('tr', {}, ...[t().day, t().dl, t().ul].map(h => el('th', { textContent: h }))), ...rows);
}

function hover(chart, tip, pick) {
  chart.addEventListener('pointermove', e => {
    const found = pick(e.offsetX);
    tip.hidden = !found;
    if (!found) return;
    tip.textContent = found.text;
    tip.style.left = `${Math.max(8, Math.min(found.x + 12, chart.clientWidth - tip.offsetWidth))}px`;
  });
  chart.addEventListener('pointerleave', () => { tip.hidden = true; });
}
const nearest = (xs, at) => xs.reduce((best, x, i) => Math.abs(x - at) < Math.abs(xs[best] - at) ? i : best, 0);
hover($('live'), $('liveTip'), at => {
  if (!liveHit?.data.length) return null;
  const xs = liveHit.data.map(s => liveHit.x(s.at)), i = nearest(xs, at), s = liveHit.data[i];
  return { x: xs[i], text: `${new Date(s.at * 1000).toLocaleTimeString(t().locale)}\n${t().down}: ${num(s.down)} Mbit/s\n${t().up}: ${num(s.up)} Mbit/s` };
});
hover($('days'), $('daysTip'), at => {
  if (!daysHit) return null;
  const xs = daysHit.dates.map((_, i) => daysHit.x(i)), i = nearest(xs, at), v = daysHit.byDay.get(daysHit.dates[i]);
  return v ? { x: xs[i], text: `${v.day}\n${t().dl}: ${size(v.down)}\n${t().ul}: ${size(v.up)}` } : null;
});

// Some addresses are a part of a page: the map of devices, the check of why.
const PAGES = { devices: 'devices', map: 'devices', link: 'link', why: 'link', history: 'history', alerts: 'alerts' };
const current = () => PAGES[location.hash.slice(1)] ?? 'overview';
function arrive() {
  scrollTo(0, 0);
  if (location.hash === '#why') $('why').scrollIntoView();
}
addEventListener('hashchange', () => { render(); arrive(); });

function render() {
  document.documentElement.lang = lang;
  for (const node of document.querySelectorAll('[data-t]')) node.textContent = t()[node.dataset.t];
  for (const b of $('langs').children) b.setAttribute('aria-pressed', b.dataset.lang === lang);
  renderWhy(lang, mac => label(state?.devices.find(d => d.mac === mac) ?? { mac, name: '' }));
  const view = current();
  for (const s of document.querySelectorAll('[data-view]')) s.hidden = s.dataset.view !== view;
  for (const a of document.querySelectorAll('#nav a')) a.toggleAttribute('aria-current', false);
  document.querySelector(`#nav a[href="#${view}"]`).setAttribute('aria-current', 'page');
  const asMap = location.hash === '#map';
  $('asList').hidden = asMap;
  $('asMap').hidden = !asMap;
  for (const a of document.querySelectorAll('.segments a')) a.toggleAttribute('aria-current', a.hash === (asMap ? '#map' : '#devices'));
  drawMode();
  // The Mac app's menu bar speaks the same language as the panel.
  window.webkit?.messageHandlers.lang.postMessage(lang);
  if (sentLang !== lang) { sentLang = lang; send('PUT', '/api/language', { language: lang }); }
  if (!state) { $('headline').textContent = t().loading; return; }

  const error = lost ? t().errPanel : state.error === 'login' ? t().errLogin : state.error ? t().errNet : '';
  $('alert').hidden = !error;
  $('alert').textContent = error;
  $('demo').hidden = !state.demo;
  $('demo').textContent = t().demo;

  drawStatus();
  drawPeople();
  drawNaming();
  drawReport();
  $('title24').textContent = state.groups['2.4GHz'] || (detailed ? '2.4 GHz' : t().farNet);
  $('title5').textContent = state.groups['5GHz'] || (detailed ? '5 GHz' : t().fastNet);

  const s = state.live.at(-1);
  $('headline').textContent = headline();
  $('down').textContent = s ? num(s.down) : '–';
  $('up').textContent = s ? num(s.up) : '–';
  const [value, unit] = bytes(state.today.down + state.today.up);
  $('today').textContent = value;
  $('todayUnit').textContent = unit;

  const online = state.devices.filter(d => d.online).sort((a, b) => b.share - a.share || a.mac.localeCompare(b.mac));
  const slow = online.filter(d => d.band === '2.4GHz'), fast = online.filter(d => d.band === '5GHz');
  fill($('top'), online.slice(0, 3));
  fill($('band24'), slow);
  fill($('band5'), fast);
  $('crowd').textContent = slow.length >= 5 && slow.length >= 3 * fast.length ? plain(t().crowd(slow.length, fast.length)) : '';

  const blocked = state.devices.filter(d => d.blocked);
  $('blockedBox').hidden = !blocked.length;
  fill($('blocked'), blocked);
  renderEvents();

  const offline = state.devices.filter(d => !d.online && !d.blocked);
  $('offlineBox').hidden = !offline.length;
  $('offlineTitle').textContent = t().offline(offline.length);
  fill($('offline'), offline);

  if (view === 'overview') drawLive();
  if (view === 'devices' && asMap) drawMap();
  if (view === 'link') drawLink();
  if (view !== 'history') return;
  drawDays();
  if (!days.length) $('days').append(svg('text', { x: '50%', y: '50%', 'text-anchor': 'middle' }, t().noHistory));
}

// send returns '' on success, else the server's error code.
async function send(method, url, body) {
  const res = await fetch(url, { method, headers: body && { 'Content-Type': 'application/json' }, body: body && JSON.stringify(body) }).catch(() => null);
  if (res?.ok) return '';
  return (await res?.json().catch(() => null))?.error ?? 'failed';
}

const eventText = e => {
  const d = e.mac && state.devices.find(d => d.mac === e.mac);
  if (e.kind === 'new_device') return t().evNew(d ? label(d) : e.mac);
  return e.kind === 'internet_up' ? t().evUp(e.minutes) : t().evDown;
};
let shownEvents = '';
function renderEvents() {
  const events = state.events.slice(0, 3);
  // Rebuild only on change, so live updates do not steal focus.
  const key = lang + events.map(e => `${e.id}:${eventText(e)}`).join();
  if (key === shownEvents) return;
  shownEvents = key;
  $('events').replaceChildren(...events.map(e => {
    const time = new Date(e.at * 1000).toLocaleString(t().locale, { day: 'numeric', month: '2-digit', hour: '2-digit', minute: '2-digit' });
    const item = el('li', { className: 'card' }, el('span', {}, el('b', { textContent: eventText(e) }), el('small', { textContent: time })));
    if (e.mac) {
      const view = el('button', { type: 'button', className: 'primary', textContent: t().review });
      view.onclick = () => openDevice(e.mac);
      item.append(view);
    }
    const close = el('button', { type: 'button', textContent: t().dismiss });
    close.onclick = async () => {
      if (await send('DELETE', `/api/events/${e.id}`)) return;
      state.events = state.events.filter(x => x.id !== e.id);
      render();
    };
    item.append(close);
    return item;
  }));
}

let opened = null;
function openDevice(mac, naming = false) {
  const d = state.devices.find(d => d.mac === mac);
  if (!d) return;
  opened = d;
  $('who').hidden = false;
  $('nameLabel').textContent = t().renameLabel;
  $('name').value = d.name;
  $('owner').value = d.owner;
  for (const r of document.querySelectorAll('[name=kind]')) r.checked = r.value === d.kind;
  $('owners').replaceChildren(...[...new Set(state.devices.map(x => x.owner).filter(Boolean))].map(value => el('option', { value })));
  $('identify').textContent = naming ? t().identify(d.ip || d.mac) : '';
  $('mac').textContent = [d.ip, d.mac].filter(Boolean).join(' · ');
  $('block').hidden = naming || !state.canBlock || d.thisHost;
  $('block').textContent = d.blocked ? t().unblock : t().block;
  $('blockHint').textContent = !naming && d.thisHost ? t().noBlockSelf : !naming && d.private ? t().randomHint : '';
  $('skip').hidden = !naming;
  $('rename').returnValue = '';
  $('rename').showModal();
}

function openGroup(key) {
  opened = { group: key };
  $('nameLabel').textContent = t().groupName;
  $('who').hidden = true;
  $('skip').hidden = true;
  $('name').value = state.groups[key] ?? '';
  $('mac').textContent = '';
  $('block').hidden = true;
  $('blockHint').textContent = '';
  $('rename').returnValue = '';
  $('rename').showModal();
}

function ask(text, yes) {
  $('askText').textContent = text;
  $('askYes').textContent = yes;
  $('askYes').hidden = !yes;
  $('ask').returnValue = '';
  if (!$('ask').open) $('ask').showModal();
  return new Promise(done => $('ask').addEventListener('close', () => done($('ask').returnValue === 'yes'), { once: true }));
}

async function toggleBlock(d) {
  const block = !d.blocked;
  if (!await ask((block ? t().askBlock : t().askUnblock)(label(d)) + (block && state.relayed ? ' ' + t().relayHint : ''), block ? t().block : t().unblock)) return;
  $('busy').hidden = false;
  $('busy').textContent = t().working;
  const code = await send('PUT', `/api/devices/${d.mac}/blocked`, { blocked: block });
  $('busy').hidden = true;
  if (code) await ask(t().blockErr[code] ?? t().blockErr.block_failed, '');
}

document.addEventListener('click', e => {
  const l = e.target.closest('[data-lang]');
  if (l) { lang = localStorage.lang = l.dataset.lang; render(); return; }
  const g = e.target.closest('[data-group]');
  if (g) return openGroup(g.dataset.group);
  const b = e.target.closest('.device');
  if (b) openDevice(b.dataset.mac);
});
// Not a submit button, so that Enter in the name field can never block.
$('block').addEventListener('click', () => $('rename').close('block'));
$('rename').addEventListener('close', async () => {
  const action = $('rename').returnValue, d = opened;
  if (action === 'block') return toggleBlock(d);
  if (action === 'skip') return nextToName();
  if (action !== 'save') { queue = []; return; }
  const name = $('name').value.trim();
  if (d.group) {
    if (await send('PUT', `/api/groups/${d.group}`, { name })) lost = true;
    else state.groups[d.group] = name;
    return render();
  }
  const said = { name, owner: $('owner').value.trim(), kind: document.querySelector('[name=kind]:checked')?.value ?? '' };
  if (await send('PUT', `/api/devices/${d.mac}`, said)) lost = true;
  else Object.assign(state.devices.find(x => x.mac === d.mac) ?? {}, said);
  render();
  nextToName();
});
$('skip').addEventListener('click', () => $('rename').close('skip'));
$('startNaming').addEventListener('click', startNaming);
$('details').addEventListener('click', () => {
  detailed = !detailed;
  localStorage.details = detailed ? '1' : '';
  $('graphs').open = detailed;
  drawnMap = shownEvents = '';
  render();
});
$('graphs').addEventListener('toggle', () => { if ($('graphs').open && current() === 'link') drawLink(); });

async function loadTelegram() {
  const res = await fetch('/api/telegram').catch(() => null);
  if (!res?.ok) return;
  const { connected } = await res.json();
  $('tgOn').hidden = !connected;
  $('tgOff').hidden = connected;
}
const tgResult = code => { $('tgStatus').textContent = code ? t().tgErr[code] ?? t().tgErr.telegram_failed : ''; };
$('tgForm').addEventListener('submit', async e => {
  e.preventDefault();
  const res = await fetch('/api/telegram', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ token: $('tgToken').value }) }).catch(() => null);
  const body = await res?.json().catch(() => null);
  if (!res?.ok) return tgResult(body?.error ?? 'telegram_failed');
  tgResult('');
  $('tgToken').value = '';
  $('tgCodeText').textContent = t().tgCodeText(body.bot);
  $('tgCode').textContent = body.code;
  $('tgCodeBox').hidden = false;
});
$('tgConfirm').addEventListener('click', async () => {
  const code = await send('POST', '/api/telegram/confirm', {});
  tgResult(code);
  if (!code) { $('tgCodeBox').hidden = true; loadTelegram(); }
});
$('tgForget').addEventListener('click', async () => { tgResult(await send('DELETE', '/api/telegram')); loadTelegram(); });

async function loadDays() {
  const res = await fetch('/api/days').catch(() => null);
  if (res?.ok) { days = await res.json(); render(); }
}

const stream = new EventSource('/api/stream');
stream.onmessage = e => { state = JSON.parse(e.data); lost = false; render(); };
stream.onerror = () => { lost = true; render(); };
addEventListener('resize', () => state && render());
render();
$('map').addEventListener('keydown', e => {
  const { mac, group } = e.target.dataset;
  if ((e.key === 'Enter' || e.key === ' ') && (mac || group)) { e.preventDefault(); mac ? openDevice(mac) : openGroup(group); }
});
initWhy(render);
initLink();
$('graphs').open = detailed;
arrive();
loadReport();
setInterval(loadReport, 60_000);
loadDays();
loadTelegram();
setInterval(loadDays, 30_000);
