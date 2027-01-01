'use strict';
// The connection view: delay and loss over time, and how busy the air is.

let link = [], scan = null, scanState = '';
const HOPS = [['modem', 'down'], ['internet', 'up']];

async function loadLink() {
  const res = await fetch('/api/link').catch(() => null);
  if (res?.ok) { link = await res.json(); if (state) render(); }
}

// linkVerdict names the worse hop over the last five minutes.
function linkVerdict() {
  const recent = link.slice(-30);
  if (recent.length < 3) return t().linkWait;
  const avg = (hop, key) => {
    const v = recent.map(s => s[hop]).filter(p => key === 'loss' || p.loss < 100).map(p => p[key]);
    return v.length ? v.reduce((a, b) => a + b, 0) / v.length : 0;
  };
  const m = [num(avg('modem', 'ms'), 0), num(avg('modem', 'loss'))];
  if (avg('modem', 'loss') > 2 || avg('modem', 'ms') > 30) return t().linkNear(...m);
  const i = [num(avg('internet', 'ms'), 0), num(avg('internet', 'loss'))];
  if (avg('internet', 'loss') > 2 || avg('internet', 'ms') > 150) return t().linkFar(...i);
  return t().linkGood(m[0], i[0]);
}

const linkHits = {};
function drawHops(id, key, unit, floor, top) {
  const chart = $(id);
  const value = p => key === 'ms' && p.loss >= 100 ? null : p[key];
  const max = top ?? niceMax(Math.max(0, ...link.flatMap(s => HOPS.map(([h]) => value(s[h]) ?? 0))), floor);
  const box = frame(chart, max, unit);
  const end = link.at(-1)?.at ?? 0, span = Math.max(300, end - (link[0]?.at ?? end));
  const x = at => box.right - (end - at) / span * (box.right - box.left);
  for (const f of [0, 0.5, 1]) {
    chart.append(svg('text', { x: box.left + f * (box.right - box.left), y: box.bottom + 16, 'text-anchor': ['start', 'middle', 'end'][f * 2] },
      f === 1 ? t().now : t().minutesAgo(num(span * (1 - f) / 60, 0))));
  }
  for (const [hop, color] of HOPS) {
    let d = '', last = null;
    for (const s of link) {
      const v = value(s[hop]);
      if (v === null) { last = null; continue; }
      d += `${last !== null && s.at - last <= 30 ? 'L' : 'M'}${x(s.at).toFixed(1)} ${box.y(v).toFixed(1)}`;
      last = s.at;
    }
    chart.append(svg('path', { d, fill: 'none', stroke: `var(--${color})`, 'stroke-width': 2, 'stroke-linejoin': 'round', 'stroke-linecap': 'round' }));
  }
  linkHits[id] = { x };
}

function drawLink() {
  $('linkVerdict').textContent = plain(linkVerdict());
  if ($('graphs').open) {
    drawHops('delay', 'ms', 'ms', 20);
    drawHops('loss', 'loss', '%', 10);
  }
  $('delay').setAttribute('aria-label', t().delayTitle);
  $('loss').setAttribute('aria-label', t().lossTitle);
  drawScan();
}

function drawScan() {
  $('scan').textContent = scanState === 'busy' ? t().scanning : t().scanRun;
  $('scan').disabled = scanState === 'busy';
  $('scanError').hidden = scanState !== 'failed';
  $('scanResult').hidden = !scan;
  if (!scan) return;
  const most = Math.max(1, ...scan.choices.map(c => c.load));
  $('choices').replaceChildren(...scan.choices.map(c => {
    const bar = el('i');
    bar.style.width = `${Math.round(c.load / most * 100)}%`;
    return el('li', { className: 'row' }, el('b', { textContent: t().channel(c.channel) }), el('span', { className: 'bar' }, bar),
      el('span', { className: 'note', textContent: c.channel === scan.best ? t().quietest : detailed ? num(c.load) : t().busyChannel }));
  }));
  const near = scan.networks.filter(n => !n.ghz5), five = scan.networks.length - near.length;
  const lines = [t().heard(near.length, five)];
  if (scan.current) lines.push(t().yourChannel(scan.current));
  const open = scan.networks.filter(n => n.open).map(n => n.channel);
  if (open.length) lines.push(t().openSeen(open.join(', ')));
  lines.push(t().scanNote);
  $('scanNotes').replaceChildren(...lines.map(textContent => el('li', { textContent })));
}

function initLink() {
  for (const [id, key, unit] of [['delay', 'ms', 'ms'], ['loss', 'loss', '%']]) {
    hover($(id), $(`${id}Tip`), at => {
      if (!link.length || !linkHits[id]) return null;
      const xs = link.map(s => linkHits[id].x(s.at)), i = nearest(xs, at), s = link[i];
      const show = p => key === 'ms' && p.loss >= 100 ? t().noAnswer : `${num(p[key])} ${unit}`;
      return { x: xs[i], text: `${new Date(s.at * 1000).toLocaleTimeString(t().locale)}\n${t().toModem}: ${show(s.modem)}\n${t().toInternet}: ${show(s.internet)}` };
    });
  }
  $('scan').addEventListener('click', async () => {
    scanState = 'busy'; drawScan();
    const res = await fetch('/api/channels').catch(() => null);
    if (res?.ok) { scan = await res.json(); scanState = ''; } else scanState = 'failed';
    drawScan();
  });
  loadLink();
  setInterval(loadLink, 10_000);
}
