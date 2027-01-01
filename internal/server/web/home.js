'use strict';
// The one-glance status, who is home, the weekly report, quick naming and the
// plain-words mode.

let detailed = localStorage.details === '1';
let report7 = null;
const KINDS = ['phone', 'computer', 'tv', 'other'];

const clock = at => new Date(at * 1000).toLocaleTimeString(t().locale, { hour: '2-digit', minute: '2-digit' });
const online = () => state.devices.filter(d => d.online);
const unnamed = d => !d.name && !d.owner && !d.kind && !d.thisHost;

// plain drops the technical figures from a sentence and calls the bands by the
// names the user gave them.
function plain(text) {
  if (detailed) return text;
  return text
    .replace(/ \([^()]*\d\s?(ms|мс|dBm|дБм)[^()]*\)/g, '')
    .replace(/: -?[\d.,]+ (ms|мс), [^.]*%[^.]*/g, '')
    .replaceAll('2.4 GHz', state?.groups['2.4GHz'] || '2.4 GHz').replaceAll('2.4 ГГц', state?.groups['2.4GHz'] || '2.4 ГГц')
    .replaceAll('5 GHz', state?.groups['5GHz'] || '5 GHz').replaceAll('5 ГГц', state?.groups['5GHz'] || '5 ГГц');
}

// situation is the single most important thing to tell right now.
function situation() {
  const s = t();
  if (lost) return ['bad', s.stPanel, s.errPanel];
  if (state.error === 'login') return ['bad', s.stLogin, s.errLogin];
  if (state.error) return ['bad', s.stModem, s.stModemDo];
  const recent = link.slice(-6);
  if (recent.length < 2) return ['wait', s.stWait, s.linkWait];
  const most = test => recent.filter(test).length > recent.length / 2;
  if (most(x => x.internet.loss >= 100 && x.modem.loss < 100)) return ['bad', s.stDown, s.stDownDo];
  if (most(x => x.modem.loss > 2 || x.modem.ms > 30)) {
    const me = state.devices.find(d => d.thisHost && d.online);
    return me?.via ? ['warn', s.stRoom, s.stRoomDo(state.groups[me.via] || s.repeater)] : ['warn', s.stSignal, s.stSignalDo];
  }
  if (most(x => x.internet.loss > 2 || x.internet.ms > 150)) return ['warn', s.stSlow, s.stSlowDo];
  const now = state.live.at(-1), top = online().sort((a, b) => b.share - a.share)[0];
  if (now && now.down + now.up >= 20 && top?.share >= 0.4) return ['warn', s.stBusy(label(top)), s.stBusyDo];
  return ['ok', s.stOk, s.stOkDo];
}

function drawStatus() {
  const [level, title, advice] = situation();
  $('status').className = `card status ${level}`;
  $('statusTitle').textContent = title;
  $('statusAdvice').textContent = advice;
}

// people groups devices by owner. A person is home when their phone, or any of
// their devices if they have no phone listed, was here in the last ten minutes.
function people() {
  const byOwner = new Map();
  for (const d of state.devices) {
    if (d.owner && !d.blocked) byOwner.set(d.owner, [...(byOwner.get(d.owner) ?? []), d]);
  }
  const now = Date.now() / 1000;
  return [...byOwner].map(([name, all]) => {
    const phones = all.filter(d => d.kind === 'phone'), list = phones.length ? phones : all;
    const here = list.filter(d => now - d.lastSeen < 600);
    const since = here.length && here.every(d => d.since) ? Math.min(...here.map(d => d.since)) : 0;
    return { name, home: here.length > 0, since, last: Math.max(...list.map(d => d.lastSeen)) };
  }).sort((a, b) => b.home - a.home || a.name.localeCompare(b.name));
}

function drawPeople() {
  const list = people();
  $('peopleHint').hidden = list.length > 0;
  $('people').replaceChildren(...list.map(p => {
    const when = p.home ? (p.since ? t().homeSince(clock(p.since)) : t().home)
      : t().gone(new Date(p.last * 1000).toLocaleString(t().locale, { day: 'numeric', month: '2-digit', hour: '2-digit', minute: '2-digit' }));
    return el('li', { className: p.home ? 'person here' : 'person' },
      el('span', { className: 'face', textContent: [...p.name][0].toUpperCase() }),
      el('span', {}, el('b', { textContent: p.name }), el('small', { textContent: when })));
  }));
}

async function loadReport() {
  const res = await fetch('/api/report').catch(() => null);
  if (res?.ok) { report7 = await res.json(); if (state) drawReport(); }
}

function drawReport() {
  const r = report7;
  $('week').hidden = !r;
  if (!r) return;
  const s = t(), lines = [[s.wTraffic, size(r.down + r.up)]];
  if (r.busiestDay) lines.push([s.wBusiest, r.busiestDay.split('-').reverse().slice(0, 2).join('.')]);
  lines.push([s.wOutages, r.outages ? s.wOutageValue(r.outages, r.outageMinutes) : s.wNone]);
  if (r.hours) {
    const percent = v => `${num(v, v < 10 ? 1 : 0)}%`;
    lines.push([s.wNear, percent(r.near)], [s.wFar, percent(r.far)],
      [s.wWorst, r.worstHour < 0 ? s.wNone : `${String(r.worstHour).padStart(2, '0')}:00 – ${String((r.worstHour + 1) % 24).padStart(2, '0')}:00`]);
  }
  $('weekList').replaceChildren(...lines.map(([k, v]) => el('li', { className: 'row' }, el('span', { textContent: k }), el('b', { textContent: v }))));
  $('weekNote').textContent = s.wNote(r.hours);
}

// Quick naming walks through the unnamed devices one after another.
let queue = [];
function drawNaming() {
  const n = online().filter(unnamed).length;
  $('naming').hidden = !n;
  $('namingText').textContent = t().namingText(n);
}
function nextToName() {
  const mac = queue.shift();
  if (mac) openDevice(mac, true);
}
function startNaming() {
  queue = online().filter(unnamed).sort((a, b) => b.share - a.share).map(d => d.mac);
  nextToName();
}

function drawMode() {
  document.documentElement.classList.toggle('plain', !detailed);
  $('details').textContent = detailed ? t().simpleMode : t().detailMode;
  $('details').setAttribute('aria-pressed', detailed);
}
