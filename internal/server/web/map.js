'use strict';
// The network drawn as a tree: internet, modem, then each band or repeater
// with its devices.

// picture places a render so that its base stands on (x, y). The renders come
// from design/render.py, which puts the base 73.5% down the square.
const picture = (kind, x, y, size = 96) =>
  svg('image', { href: `img/${kind}.png`, x: x - size / 2, y: y - size * .735, width: size, height: size });

function kindOf(d) {
  if (d.kind) return d.kind;
  const name = d.name.toLowerCase();
  if (/tv|televi|телев|телик/.test(name)) return 'tv';
  if (/repeat|extender|kengayt|репит|_plus|_ext| ext/.test(name)) return 'repeater';
  if (d.thisHost || /mac|noutbuk|laptop|komp|pc|ноут|комп/.test(name)) return 'computer';
  if (d.private || /phone|iphone|telefon|android|телефон|samsung|redmi/.test(name)) return 'phone';
  return 'other';
}

// groups sorts online devices into the branches that hang off the modem.
function groups(devices) {
  const online = devices.filter(d => d.online).sort((a, b) => a.mac.localeCompare(b.mac));
  const repeaters = [...new Set(online.map(d => d.via).filter(Boolean))].sort();
  return [
    { key: '5GHz', hub: null, title: state.groups['5GHz'] || '5 GHz', band: '5', list: online.filter(d => !d.via && d.band === '5GHz') },
    { key: '2.4GHz', hub: null, title: state.groups['2.4GHz'] || '2.4 GHz', band: '24', list: online.filter(d => !d.via && d.band === '2.4GHz') },
    ...repeaters.map((via, i) => {
      const list = online.filter(d => d.via === via);
      return { key: via, hub: 'repeater', title: state.groups[via] || `${t().repeater}${repeaters.length > 1 ? ` ${i + 1}` : ''}`, band: list[0].band === '5GHz' ? '5' : '24', list };
    }),
  ].filter(g => g.list.length);
}

let drawnMap = '';
function drawMap() {
  const chart = $('map'), branches = groups(state.devices);
  const busy = d => d.pps >= 100 ? 2 : d.pps >= 5 ? 1 : 0;
  // Redraw only on a visible change, so the animation runs smoothly.
  const key = lang + JSON.stringify(branches.map(g => [g.key, g.title, g.list.map(d => [d.mac, label(d), kindOf(d), busy(d)])]));
  if (key === drawnMap) return;
  drawnMap = key;
  const focused = chart.contains(document.activeElement) ? document.activeElement.dataset.mac : null;

  const CELL = 118, ROW = 124, GAP = 30, HUB = 330;
  for (const g of branches) {
    g.cols = Math.min(3, Math.ceil(Math.sqrt(g.list.length)));
    g.width = Math.max(150, g.cols * CELL);
  }
  const width = Math.max(420, branches.reduce((sum, g) => sum + g.width + GAP, -GAP));
  const height = HUB + 60 + Math.max(1, ...branches.map(g => Math.ceil(g.list.length / g.cols))) * ROW;
  chart.setAttribute('viewBox', `-12 0 ${width + 24} ${height}`);
  chart.style.maxWidth = `${(width + 24) * 1.15}px`;
  chart.style.minWidth = `${Math.min(width, 900) * .75}px`;

  const links = [], nodes = [];
  const link = (d, band, speed) => links.push(svg('path', { d, class: `link b${band}` }), svg('path', { d, class: `flow b${band} s${speed}` }));
  const text = (x, y, value, cls) => svg('text', { x, y, 'text-anchor': 'middle', class: cls }, value);
  const mid = width / 2;
  link(`M${mid} 88V140`, '0', 2);
  nodes.push(picture('internet', mid, 78), text(mid + 70, 48, 'Internet', 'title'),
    picture('modem', mid, 196, 120), text(mid + 88, 178, t().modem, 'title'));

  let x = Math.max(0, (width - branches.reduce((sum, g) => sum + g.width + GAP, -GAP)) / 2);
  for (const g of branches) {
    const cx = x + g.width / 2;
    const speed = Math.max(...g.list.map(busy));
    link(`M${mid} 200C${mid} 250 ${cx} 225 ${cx} 272`, g.band, speed);
    const hub = svg('g', { class: 'node group', tabindex: 0, role: 'button', 'data-group': g.key, 'aria-label': `${g.title}: ${t().groupName}` });
    const wide = Math.max(76, g.title.length * 8 + 24);
    if (g.hub) hub.append(picture('repeater', cx, HUB, 104), text(cx, HUB + 24, g.title, 'title'));
    else hub.append(svg('rect', { x: cx - wide / 2, y: 272, width: wide, height: 28, rx: 14, class: `pill b${g.band}` }), text(cx, 291, g.title, 'pilltext'));
    nodes.push(hub);

    const from = g.hub ? HUB + 34 : 300;
    const left = cx - g.cols * CELL / 2;
    g.list.forEach((d, i) => {
      const col = i % g.cols, row = Math.floor(i / g.cols);
      const dx = left + CELL * (col + .5), dy = HUB + 110 + row * ROW;
      link(`M${cx} ${from}C${cx} ${from + 30} ${dx} ${from + 5} ${dx} ${from + 40}V${dy - 40}`, g.band, busy(d));
      const name = label(d);
      const node = svg('g', { class: 'node device', tabindex: 0, role: 'button', 'data-mac': d.mac, 'aria-label': `${name}, ${g.title}` });
      node.append(svg('rect', { x: dx - CELL / 2 + 4, y: dy - 40, width: CELL - 8, height: 74, rx: 12, class: 'hit' }),
        picture(kindOf(d), dx, dy), text(dx, dy + 24, name.length > 17 ? `${name.slice(0, 16)}…` : name, 'label'),
        svg('title', {}, `${name}\n${d.ip || d.mac}\n${detailed ? `${num(d.link, 0)} Mbit` : ''}`));
      nodes.push(node);
    });
    x += g.width + GAP;
  }
  chart.replaceChildren(...links, ...nodes);
  chart.setAttribute('aria-label', t().map);
  $('mapNote').textContent = branches.some(g => g.hub) ? t().repeaterNote : t().noRepeater;
  if (focused) chart.querySelector(`[data-mac="${focused}"]`)?.focus();
}
