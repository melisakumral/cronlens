/* cronlens dashboard: hash-routed pages over /api/state with live SSE updates. */
(() => {
  'use strict';

  const $ = (sel, root = document) => root.querySelector(sel);
  const $$ = (sel, root = document) => Array.from(root.querySelectorAll(sel));
  const ESC = { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' };
  const esc = (s) => String(s == null ? '' : s).replace(/[&<>"']/g, (c) => ESC[c]);
  const reduced = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  const DOW = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];
  const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
  const pad = (n) => String(n).padStart(2, '0');

  /* ---------- token and theme ---------- */
  const qs = new URLSearchParams(location.search);
  let token = qs.get('token') || sessionStorage.getItem('cronlens.token') || '';
  if (qs.get('token')) sessionStorage.setItem('cronlens.token', token);

  const root = document.documentElement;
  root.dataset.theme = localStorage.getItem('cronlens.theme') ||
    (window.matchMedia('(prefers-color-scheme: light)').matches ? 'light' : 'dark');
  $('#theme').addEventListener('click', () => {
    root.dataset.theme = root.dataset.theme === 'dark' ? 'light' : 'dark';
    localStorage.setItem('cronlens.theme', root.dataset.theme);
    render();
  });

  /* ---------- state ---------- */
  let S = null;
  let skew = 0; // server clock minus browser clock, in ms
  let metric = 'load';
  let selHour = null;
  let selDay = null;
  let jobFilter = 'all';
  let jobQuery = '';
  let hideLow = true;
  const jobsById = () => Object.fromEntries((S ? S.jobs : []).map((j) => [j.id, j]));

  /* ---------- time helpers (server zone, from ISO strings) ---------- */
  const hm = (iso) => iso.slice(11, 16);
  const ymd = (iso) => iso.slice(0, 10);
  const minuteOfDay = (iso) => Number(iso.slice(11, 13)) * 60 + Number(iso.slice(14, 16));
  const dowOf = (date) => new Date(date + 'T00:00:00Z').getUTCDay();
  const nowMs = () => Date.now() + skew;
  function wall() {
    const d = new Date(nowMs() + (S ? S.offset : 0) * 1000);
    return { h: d.getUTCHours(), m: d.getUTCMinutes(), s: d.getUTCSeconds(), date: d.toISOString().slice(0, 10), dow: d.getUTCDay() };
  }
  function rel(iso) {
    let s = Math.round((Date.parse(iso) - nowMs()) / 1000);
    if (s <= 0) return 'now';
    const d = Math.floor(s / 86400); s -= d * 86400;
    const h = Math.floor(s / 3600); s -= h * 3600;
    const m = Math.floor(s / 60); s -= m * 60;
    if (d > 0) return `in ${d}d ${h}h`;
    if (h > 0) return `in ${h}h ${pad(m)}m`;
    if (m > 0) return `in ${m}m ${pad(s)}s`;
    return `in ${s}s`;
  }
  const fmtDate = (date) => `${DOW[dowOf(date)]} ${Number(date.slice(8, 10))} ${MONTHS[Number(date.slice(5, 7)) - 1]}`;
  function fmtMin(m) {
    m = Math.round(m);
    if (m >= 60) return `${Math.floor(m / 60)}h ${pad(m % 60)}m`;
    return `${m}m`;
  }

  /* ---------- heat scale ---------- */
  function hexToRgb(h) {
    h = h.trim().replace('#', '');
    return [parseInt(h.slice(0, 2), 16), parseInt(h.slice(2, 4), 16), parseInt(h.slice(4, 6), 16)];
  }
  let stops = [];
  function readStops() {
    const cs = getComputedStyle(root);
    stops = ['--h0', '--h1', '--h2', '--h3', '--h4', '--h5', '--h6'].map((v) => hexToRgb(cs.getPropertyValue(v) || '#000000'));
  }
  // heat maps 0..1 onto the idle-to-hot scale. A gentle curve keeps
  // quiet hours distinguishable next to one very busy hour.
  function heat(t) {
    if (!(t > 0)) return `rgb(${stops[0].join(',')})`;
    t = Math.min(1, Math.pow(t, 0.85));
    const x = t * (stops.length - 1);
    const i = Math.min(stops.length - 2, Math.floor(x));
    const f = x - i;
    const c = stops[i].map((v, k) => Math.round(v + (stops[i + 1][k] - v) * f));
    return `rgb(${c.join(',')})`;
  }

  /* ---------- api ---------- */
  class AuthError extends Error {}
  async function api(path) {
    const r = await fetch(path, { headers: { 'X-Cronlens-Token': token }, cache: 'no-store' });
    if (r.status === 401) throw new AuthError('unauthorized');
    if (!r.ok) throw new Error(`HTTP ${r.status}`);
    return r.json();
  }
  async function refresh() {
    try {
      S = await api('/api/state');
      skew = Date.parse(S.generated) - Date.now();
      render();
    } catch (e) {
      showBanner(e instanceof AuthError
        ? 'This dashboard needs its access token. Open the URL printed by "cronlens serve" (it ends in ?token=...).'
        : `Could not load the schedule: ${e.message}`);
    }
  }
  function showBanner(text) {
    const b = $('#banner');
    b.textContent = text;
    b.hidden = !text;
  }
  function setLive(state) {
    const el = $('#live');
    el.className = 'live ' + (state ? 'on' : 'off');
    el.querySelector('span').textContent = state ? 'live' : 'reconnecting';
  }
  function connect() {
    const es = new EventSource('/api/events?token=' + encodeURIComponent(token));
    es.addEventListener('open', () => setLive(true));
    es.addEventListener('error', () => setLive(false));
    es.addEventListener('state', (e) => {
      setLive(true);
      const v = JSON.parse(e.data).version;
      if (!S || v !== S.version) refresh();
    });
    es.addEventListener('tick', (e) => {
      skew = Date.parse(JSON.parse(e.data).now) - Date.now();
      if (S && wall().date !== S.day) refresh();
    });
  }

  /* ---------- svg helpers ---------- */
  const TAU = Math.PI * 2;
  const angle = (minute) => (minute / 1440) * TAU - Math.PI / 2;
  const pt = (r, a) => [+(r * Math.cos(a)).toFixed(2), +(r * Math.sin(a)).toFixed(2)];
  function ring(r1, r2, a0, a1) {
    const large = a1 - a0 > Math.PI ? 1 : 0;
    const [x0, y0] = pt(r2, a0), [x1, y1] = pt(r2, a1), [x2, y2] = pt(r1, a1), [x3, y3] = pt(r1, a0);
    return `M${x0} ${y0}A${r2} ${r2} 0 ${large} 1 ${x1} ${y1}L${x2} ${y2}A${r1} ${r1} 0 ${large} 0 ${x3} ${y3}Z`;
  }
  function arc(r, a0, a1) {
    const large = a1 - a0 > Math.PI ? 1 : 0;
    const [x0, y0] = pt(r, a0), [x1, y1] = pt(r, a1);
    return `M${x0} ${y0}A${r} ${r} 0 ${large} 1 ${x1} ${y1}`;
  }

  /* ---------- signature: the 24-hour clock ---------- */
  function hourValue(h) { return metric === 'runs' ? h.runs : h.load; }

  function clockSVG(id, mini) {
    const hours = S.hours;
    const max = Math.max(1, ...hours.map(hourValue));
    const R1 = 172, R2 = 252;
    const gap = 0.012;
    let out = `<svg class="clock${mini ? ' mini' : ''}" viewBox="-320 -320 640 640" role="img" aria-label="24-hour clock of job load">
      <defs>
        <radialGradient id="disc-grad"><stop offset="0" stop-color="var(--disc)"/><stop offset="1" stop-color="var(--disc-2)"/></radialGradient>
        <linearGradient id="sweep-${id}" gradientUnits="userSpaceOnUse" x1="-140" y1="-200" x2="0" y2="-200">
          <stop offset="0" stop-color="#ffb347" stop-opacity="0"/><stop offset="1" stop-color="#ffb347" stop-opacity=".28"/>
        </linearGradient>
      </defs>
      <circle class="disc" r="300"/>
      <circle class="ring-track" r="${R2 + 8}"/><circle class="ring-track" r="${R1 - 6}"/>`;

    for (let q = 0; q < 96; q++) {
      const a = angle(q * 15);
      const major = q % 4 === 0;
      const [x0, y0] = pt(major ? 258 : 262, a), [x1, y1] = pt(major ? 272 : 268, a);
      out += `<line class="tick${major ? ' major' : ''}" x1="${x0}" y1="${y0}" x2="${x1}" y2="${y1}"/>`;
    }
    for (let h = 0; h < 24; h++) {
      const major = h % 6 === 0;
      if (mini && !major && h % 3 !== 0) continue;
      const [x, y] = pt(288, angle(h * 60));
      out += `<text class="hour-label${major ? ' major' : ''}" x="${x}" y="${y}">${pad(h)}</text>`;
    }

    const hot = hours.map(hourValue).slice().sort((a, b) => b - a)[2] || 0;
    hours.forEach((h, i) => {
      const v = hourValue(h);
      const a0 = angle(i * 60) + gap, a1 = angle((i + 1) * 60) - gap;
      const cls = ['wedge'];
      if (v > 0 && v >= hot && v / max > 0.5) cls.push('hot');
      if (selHour === i && !mini) cls.push('sel');
      out += `<path class="${cls.join(' ')}" data-hour="${i}" d="${ring(R1, R2, a0, a1)}" fill="${heat(v / max)}" style="animation-delay:${i * 28}ms"/>`;
    });

    // Run ticks: every start today, long jobs drawn brighter.
    const byId = jobsById();
    for (const r of S.today) {
      const j = byId[r.job];
      const a = angle(minuteOfDay(r.start));
      const long = j && j.minutes >= 10;
      const [x0, y0] = pt(long ? 146 : 152, a), [x1, y1] = pt(162, a);
      out += `<line class="run" x1="${x0}" y1="${y0}" x2="${x1}" y2="${y1}" stroke="${long ? '#ffb347' : 'rgba(111,182,255,.55)'}" stroke-width="${long ? 2.4 : 1.2}"/>`;
    }

    // Duration arcs on inner lanes for runs of five minutes or more.
    const lanes = [];
    const long = S.today.filter((r) => (byId[r.job] || {}).minutes >= 5)
      .map((r) => ({ r, s: minuteOfDay(r.start), e: Math.min(1440, minuteOfDay(r.start) + byId[r.job].minutes) }));
    for (const x of long) {
      let lane = lanes.findIndex((end) => end <= x.s);
      if (lane < 0) { lane = lanes.length; lanes.push(0); }
      lanes[lane] = x.e;
      x.lane = lane;
    }
    const laneR = (l) => 132 - l * 11;
    for (let l = 0; l < Math.min(lanes.length, 4); l++) out += `<circle class="lane-track" r="${laneR(l)}"/>`;
    for (const x of long) {
      if (x.lane > 3) continue;
      const m = byId[x.r.job].minutes;
      out += `<path class="arc" d="${arc(laneR(x.lane), angle(x.s), angle(Math.max(x.e, x.s + 4)))}" stroke="${heat(Math.min(1, m / 60))}"><title>${esc(x.r.job)} ${hm(x.r.start)} (${fmtMin(m)})</title></path>`;
    }

    // Hand with a trailing sweep, rotated to the current time.
    const w = wall();
    const deg = ((w.h * 60 + w.m + w.s / 60) / 1440) * 360;
    out += `<g class="hand" data-hand style="transform:rotate(${deg.toFixed(2)}deg)">
        <path class="sweep" d="${ring(86, 256, -Math.PI / 2 - 0.5, -Math.PI / 2)}" fill="url(#sweep-${id})"/>
        <line class="hand-line" x1="0" y1="-90" x2="0" y2="-262"/>
        <circle class="hand-tip" cy="-272" r="6"/>
      </g>
      <circle class="hub" r="84"/>`;

    const next = S.upcoming[0];
    out += `<text class="center-time" y="${mini ? 4 : 6}" data-clock-time>${pad(w.h)}:${pad(w.m)}</text>
      <text class="center-sub" y="30">${esc(fmtDate(w.date))} · ${esc(S.zone)}</text>`;
    if (next) out += `<text class="center-next" y="52">${esc(next.job)} <tspan data-rel="${esc(next.start)}">${rel(next.start)}</tspan></text>`;
    else out += `<text class="center-sub" y="52">nothing scheduled</text>`;
    return out + '</svg>';
  }

  function mountClock(host, id, mini) {
    host.innerHTML = clockSVG(id, mini);
    const tip = $('#tip');
    $$('.wedge', host).forEach((el) => {
      const h = S.hours[Number(el.dataset.hour)];
      el.addEventListener('mousemove', (e) => {
        tip.innerHTML = `<b>${pad(h.hour)}:00 - ${pad(h.hour)}:59</b><span>${h.runs} runs · ${fmtMin(h.load)} of job time</span><br><span>${esc(h.jobs.slice(0, 6).join(', ') || 'no jobs start')}</span>`;
        tip.hidden = false;
        tip.style.left = Math.min(innerWidth - 300, e.clientX + 14) + 'px';
        tip.style.top = e.clientY + 14 + 'px';
      });
      el.addEventListener('mouseleave', () => { tip.hidden = true; });
      el.addEventListener('click', () => {
        selHour = h.hour;
        if (mini) location.hash = '#/clock';
        else renderClockPage();
      });
    });
  }

  /* ---------- small charts ---------- */
  function spark(values, color) {
    const w = 120, hgt = 44, max = Math.max(1, ...values);
    const step = w / (values.length - 1);
    const pts = values.map((v, i) => [+(i * step).toFixed(1), +(hgt - (v / max) * (hgt - 4) - 2).toFixed(1)]);
    const line = pts.map((p, i) => (i ? 'L' : 'M') + p.join(' ')).join('');
    const id = 'sp' + Math.random().toString(36).slice(2, 8);
    return `<svg class="spark" viewBox="0 0 ${w} ${hgt}" aria-hidden="true"><defs><linearGradient id="${id}" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="${color}" stop-opacity=".45"/><stop offset="1" stop-color="${color}" stop-opacity="0"/></linearGradient></defs>
      <path d="${line}L${w} ${hgt}L0 ${hgt}Z" fill="url(#${id})"/><path d="${line}" fill="none" stroke="${color}" stroke-width="2" stroke-linejoin="round"/></svg>`;
  }
  function donut(parts) {
    const total = parts.reduce((a, p) => a + p.v, 0) || 1;
    let a = -Math.PI / 2;
    let out = '<svg class="spark" viewBox="-24 -24 48 48" style="width:58px;height:58px" aria-hidden="true"><circle r="18" fill="none" stroke="var(--line)" stroke-width="6"/>';
    for (const p of parts) {
      if (!p.v) continue;
      const b = a + (p.v / total) * TAU - 0.0001;
      out += `<path d="${arc(18, a, b)}" fill="none" stroke="${p.c}" stroke-width="6" stroke-linecap="butt"/>`;
      a = b;
    }
    return out + '</svg>';
  }
  function bars(values, colorFn) {
    const w = 120, hgt = 44, max = Math.max(1, ...values), bw = w / values.length;
    let out = `<svg class="spark" viewBox="0 0 ${w} ${hgt}" aria-hidden="true">`;
    values.forEach((v, i) => {
      const bh = Math.max(2, (v / max) * hgt);
      out += `<rect x="${(i * bw + 0.6).toFixed(1)}" y="${(hgt - bh).toFixed(1)}" width="${(bw - 1.2).toFixed(1)}" height="${bh.toFixed(1)}" rx="1.5" fill="${colorFn(v / max, i)}"/>`;
    });
    return out + '</svg>';
  }
  function emptyArt(title, text) {
    return `<div class="empty"><svg viewBox="0 0 120 90" aria-hidden="true">
      <circle cx="60" cy="50" r="30" fill="none" stroke="var(--line-2)" stroke-width="2" stroke-dasharray="4 5"/>
      <path d="M60 50V32M60 50l12 7" stroke="var(--muted)" stroke-width="3" stroke-linecap="round"/>
      <circle cx="60" cy="50" r="3" fill="var(--amber)"/>
      <path d="M96 14a10 10 0 1 0 10 13 8 8 0 0 1-10-13z" fill="var(--amber)" opacity=".85"/>
      <circle cx="22" cy="20" r="1.6" fill="var(--muted)"/><circle cx="14" cy="44" r="1.2" fill="var(--muted)"/><circle cx="102" cy="64" r="1.4" fill="var(--muted)"/>
    </svg><b>${esc(title)}</b><p>${esc(text)}</p></div>`;
  }
  const sevIcon = (s) => `<svg><use href="#i-${s === 'info' ? 'about' : 'alert'}"/></svg>`;

  /* ---------- pages ---------- */
  const titles = {
    overview: ['cron schedules, readable', 'Overview'],
    clock: ['where the day gets crowded', 'Clock map'],
    jobs: ['every line of the crontab', 'Jobs'],
    job: ['job detail', 'Job'],
    overlaps: ['jobs that run at the same time', 'Overlaps'],
    calendar: ['the next six weeks', 'Calendar'],
    about: ['how to read this', 'About'],
  };

  function renderOverview() {
    const s = S.summary;
    const ok = s.jobs - s.errors - s.warnings;
    const sevCount = { high: 0, medium: 0, low: 0 };
    S.overlaps.pairs.forEach((p) => { sevCount[p.severity]++; });
    const loads = S.hours.map((h) => h.load);
    $('#kpis').innerHTML = `
      <article class="card kpi"><i class="glow" style="background:#6fb6ff"></i><span class="label">Scheduled jobs</span>
        <span class="value">${s.valid}<small>/ ${s.jobs}</small></span>${donut([{ v: Math.max(0, ok), c: '#4fd6a8' }, { v: s.warnings, c: '#ffb347' }, { v: s.errors, c: '#ff4d5e' }])}
        <span class="sub"><b>${s.warnings}</b> warning${s.warnings === 1 ? "" : "s"} · <b>${s.errors}</b> error${s.errors === 1 ? "" : "s"}</span></article>
      <article class="card kpi"><i class="glow" style="background:#ffb347"></i><span class="label">Runs today</span>
        <span class="value">${s.runsToday}</span>${spark(S.hours.map((h) => h.runs), '#ffb347')}
        <span class="sub">across <b>${S.jobs.filter((j) => j.runsToday > 0).length}</b> jobs</span></article>
      <article class="card kpi"><i class="glow" style="background:#ff4d5e"></i><span class="label">Overlapping pairs</span>
        <span class="value">${s.overlaps}</span>${bars([sevCount.low, sevCount.medium, sevCount.high], (t, i) => ['#6fb6ff', '#ffb347', '#ff4d5e'][i])}
        <span class="sub"><b>${s.highOverlaps}</b> high severity · 7 days</span></article>
      <article class="card kpi"><i class="glow" style="background:#ff7a3d"></i><span class="label">Busiest hour</span>
        <span class="value">${pad(s.busiestHour)}:00</span>${bars(loads, (t) => heat(t))}
        <span class="sub"><b>${fmtMin(s.busiestLoad)}</b> of job time vs ${fmtMin(loads.reduce((a, b) => a + b, 0) / 24)} average</span></article>`;

    mountClock($('#mini-clock'), 'mini', true);

    const byId = jobsById();
    const up = S.upcoming.slice(0, 7);
    $('#next-hint').textContent = up.length ? `${S.upcoming.length} upcoming` : '';
    $('#upcoming').innerHTML = up.length ? up.map((r) => {
      const j = byId[r.job] || {};
      const day = ymd(r.start) === S.day ? '' : DOW[dowOf(ymd(r.start))] + ' ';
      return `<li><span class="t">${day ? `<small class="hint">${day}</small>` : ''}${hm(r.start)}</span>
        <span><a class="n" href="#/jobs/${encodeURIComponent(r.job)}">${esc(r.job)}</a><span class="d">${esc(j.description || '')}</span></span>
        <span class="in" data-rel="${esc(r.start)}">${rel(r.start)}</span></li>`;
    }).join('') : `<li class="blank">${emptyArt('Nothing scheduled', 'No job in this crontab has a future run.')}</li>`;

    const rank = { error: 0, warn: 1, info: 2 };
    const items = [];
    for (const j of S.jobs) for (const i of j.issues) items.push({ j, i });
    items.sort((a, b) => rank[a.i.severity] - rank[b.i.severity]);
    const serious = items.filter((x) => x.i.severity !== 'info');
    $('#attn-hint').textContent = serious.length ? `${serious.length} to fix` : 'all clear';
    const shown = items.slice(0, 5);
    $('#attention').innerHTML = shown.length ? shown.map(({ j, i }) => `<li class="${i.severity}">${sevIcon(i.severity)}
        <div><a href="#/jobs/${encodeURIComponent(j.id)}">${esc(j.name)}</a> <span class="expr">${esc(j.expr)}</span><p>${esc(i.message)}</p></div></li>`).join('')
      : `<li class="blank">${emptyArt('All schedules look healthy', 'No impossible dates, leap-day surprises or uneven steps.')}</li>`;
  }

  function renderClockPage() {
    mountClock($('#big-clock'), 'big', false);
    const w = wall();
    const h = S.hours[selHour == null ? w.h : selHour];
    const max = Math.max(1, ...S.hours.map(hourValue));
    const byId = jobsById();
    const start = h.hour * 60, end = start + 60;
    const running = new Set();
    for (const r of S.today) {
      const s = minuteOfDay(r.start), e = s + ((byId[r.job] || {}).minutes || 1);
      if (s < end && e > start) running.add(r.job);
    }
    const carried = [...running].filter((id) => !h.jobs.includes(id));
    $('#hour-card').innerHTML = `
      <header class="card-head"><h2>${selHour == null ? 'This hour' : 'Selected hour'}</h2><span class="hint">click a slice to inspect</span></header>
      <div class="big">${pad(h.hour)}:00<span class="hint"> - ${pad(h.hour)}:59</span></div>
      <div class="meter"><i style="width:${(hourValue(h) / max) * 100}%;background:${heat(hourValue(h) / max)}"></i></div>
      <div class="facts"><span><b>${h.runs}</b>runs start</span><span><b>${fmtMin(h.load)}</b>job time</span><span><b>${running.size}</b>jobs active</span></div>
      <div class="chips">${h.jobs.map((id) => `<a class="chip" href="#/jobs/${encodeURIComponent(id)}"><i style="background:${heat(Math.min(1, ((byId[id] || {}).minutes || 1) / 60))}"></i>${esc(id)}</a>`).join('') || '<span class="hint">no job starts in this hour</span>'}</div>
      ${carried.length ? `<p class="hint">Still running from earlier: ${carried.map(esc).join(', ')}</p>` : ''}`;
    const top = S.hours.slice().sort((a, b) => hourValue(b) - hourValue(a)).slice(0, 6);
    $('#hot-list').innerHTML = top.map((x) => `<li><span>${pad(x.hour)}:00</span><span class="bar"><i style="width:${(hourValue(x) / max) * 100}%;background:${heat(hourValue(x) / max)}"></i></span><span class="num">${metric === 'runs' ? x.runs + ' runs' : fmtMin(x.load)}</span></li>`).join('');
  }

  function stripHTML(hours) {
    const max = 6; // shared scale: six starts in an hour is hot
    return `<span class="strip" aria-hidden="true">${hours.map((v) => `<i style="background:${heat(v / max)}"></i>`).join('')}</span>`;
  }
  function badge(sev) {
    if (!sev) return '<span class="badge ok">ok</span>';
    return `<span class="badge ${sev}">${sev === 'warn' ? 'warning' : sev}</span>`;
  }

  function renderJobs() {
    const q = jobQuery.toLowerCase();
    const list = S.jobs.filter((j) => {
      if (jobFilter === 'warn' && j.severity !== 'warn') return false;
      if (jobFilter === 'error' && j.severity !== 'error') return false;
      return !q || [j.name, j.command, j.expr, j.description, j.comment].join(' ').toLowerCase().includes(q);
    });
    $('#job-list').innerHTML = list.length ? list.map((j, i) => {
      const next = j.next[0];
      return `<a class="job" href="#/jobs/${encodeURIComponent(j.id)}" style="animation-delay:${Math.min(i, 12) * 30}ms">
        <span><span class="name">${esc(j.name)}</span><span class="cmt">${esc(j.comment || j.command)}</span></span>
        <span class="expr">${esc(j.expr)}</span>
        <span class="desc">${esc(j.description || j.error)}</span>
        <span class="when">${next ? `<b>${esc(fmtDate(ymd(next)))} ${hm(next)}</b><span data-rel="${esc(next)}">${rel(next)}</span>` : '<b>never</b>no future run'}</span>
        ${stripHTML(j.hours)}
        <span class="sev">${badge(j.severity)}</span></a>`;
    }).join('') : `<div class="card">${emptyArt('No matching jobs', 'Try a different filter or search term.')}</div>`;
  }

  let tryTimer = 0;
  async function runTry() {
    const expr = $('#try-input').value.trim();
    const out = $('#try-out');
    if (!expr) { out.innerHTML = '<span class="hint">Type an expression.</span>'; return; }
    try {
      const e = await api('/api/explain?expr=' + encodeURIComponent(expr));
      if (e.error) { out.innerHTML = `<div class="err">${esc(e.error)}</div>`; return; }
      out.innerHTML = `<div class="sentence">${esc(e.description)}</div>
        ${e.issues.map((i) => `<div>${badge(i.severity)} <span class="hint">${esc(i.message)}</span></div>`).join('')}
        <div class="chips">${e.next.slice(0, 6).map((t) => `<span class="chip">${esc(fmtDate(ymd(t)))} ${hm(t)}</span>`).join('') || '<span class="hint">no future run</span>'}</div>`;
    } catch (err) {
      out.innerHTML = `<div class="err">${esc(err.message)}</div>`;
    }
  }

  function dialSVG(j) {
    const max = Math.max(1, ...j.hours);
    let out = '<svg class="dial" viewBox="-80 -80 160 160" aria-hidden="true"><circle r="76" fill="var(--panel-solid)" stroke="var(--line)"/>';
    j.hours.forEach((v, i) => {
      out += `<path d="${ring(46, 70, angle(i * 60) + 0.02, angle((i + 1) * 60) - 0.02)}" fill="${heat(v / max)}"/>`;
    });
    const nxt = j.next[0];
    if (nxt) {
      const a = angle(minuteOfDay(nxt));
      const [x, y] = pt(58, a);
      out += `<line x1="0" y1="0" x2="${x}" y2="${y}" stroke="#ffb347" stroke-width="3" stroke-linecap="round"/>`;
    }
    out += `<circle r="5" fill="#ffb347"/><text y="30" text-anchor="middle" fill="var(--muted)" font-size="10">${j.runsToday} today</text></svg>`;
    return out;
  }

  function renderJob(id) {
    const j = jobsById()[id];
    const host = $('#job-detail');
    if (!j) {
      host.innerHTML = `<a class="back" href="#/jobs"><svg><use href="#i-back"/></svg>All jobs</a><div class="card">${emptyArt('No such job', 'It may have been removed from the crontab.')}</div>`;
      return;
    }
    $('#title').textContent = j.name;
    const week = j.week;
    const wmax = Math.max(1, ...week.flat());
    const order = [1, 2, 3, 4, 5, 6, 0];
    let grid = '<span></span>' + Array.from({ length: 24 }, (_, h) => `<span class="hh">${h % 3 === 0 ? pad(h) : ''}</span>`).join('');
    for (const d of order) grid += `<span>${DOW[d]}</span>` + week[d].map((v, h) => `<i title="${DOW[d]} ${pad(h)}:00 - ${v} runs" style="background:${heat(v / wmax)}"></i>`).join('');
    const runs = j.next.map((t) => `<li><span class="day">${DOW[dowOf(ymd(t))]}</span><span>${esc(ymd(t))}</span><span class="tm">${hm(t)}</span></li>`).join('');
    host.innerHTML = `
      <a class="back" href="#/jobs"><svg><use href="#i-back"/></svg>All jobs</a>
      <article class="card detail-hero">
        <div><div class="expr-big">${esc(j.expr)}</div>
          <div class="sentence">${esc(j.description || 'Does not parse')}</div>
          <div class="cmt">${esc(j.comment)}</div></div>
        ${dialSVG(j)}
      </article>
      <div class="detail-grid">
        <article class="card"><header class="card-head"><h2>Next ${j.next.length || ''} runs</h2>${j.next[0] ? `<span class="hint" data-rel="${esc(j.next[0])}">${rel(j.next[0])}</span>` : ''}</header>
          ${runs ? `<ol class="runs">${runs}</ol>` : emptyArt('Never runs', j.error || (j.issues[0] || {}).message || 'This schedule has no clock time.')}</article>
        <div class="stack">
          <article class="card"><header class="card-head"><h2>Week at a glance</h2><span class="hint">runs per hour, next 7 days</span></header><div class="week">${grid}</div></article>
          <article class="card"><header class="card-head"><h2>Findings</h2>${badge(j.severity)}</header>
            <ul class="issues">${j.issues.length ? j.issues.map((i) => `<li class="${i.severity}">${sevIcon(i.severity)}<div><b>${esc(i.code)}</b><p>${esc(i.message)}</p></div></li>`).join('') : `<li class="blank">${emptyArt('Nothing to report', 'The schedule is valid and fires regularly.')}</li>`}</ul></article>
          <article class="card"><header class="card-head"><h2>Command</h2><span class="hint">line ${j.line}</span></header>
            <pre class="cmd">${esc(j.command)}</pre>
            <div class="meta"><div><b>${fmtMin(j.minutes)}</b>expected run</div><div><b>${j.runsToday}</b>runs today</div><div><b>${esc(j.user || '-')}</b>user</div><div><b>${esc(j.id)}</b>id</div></div></article>
        </div>
      </div>`;
  }

  function renderOverlaps() {
    const ov = S.overlaps;
    const pairs = ov.pairs.filter((p) => !hideLow || p.severity !== 'low');
    const shared = ov.pairs.reduce((a, p) => a + p.minutes, 0);
    const sev = { high: 0, medium: 0, low: 0 };
    ov.pairs.forEach((p) => { sev[p.severity]++; });
    const peakAt = ov.peak.at && ov.peak.jobs.length ? `${fmtDate(ymd(ov.peak.at))} ${hm(ov.peak.at)}` : '-';
    $('#ov-kpis').innerHTML = `
      <article class="card kpi"><i class="glow" style="background:#ff4d5e"></i><span class="label">Peak concurrency</span><span class="value">${ov.peak.jobs.length}<small>jobs at once</small></span>
        <span class="sub"><b>${esc(peakAt)}</b> · ${esc(ov.peak.jobs.join(', '))}</span></article>
      <article class="card kpi"><i class="glow" style="background:#ffb347"></i><span class="label">Colliding pairs</span><span class="value">${ov.pairs.length}</span>
        ${bars([sev.low, sev.medium, sev.high], (t, i) => ['#6fb6ff', '#ffb347', '#ff4d5e'][i])}
        <span class="sub"><b>${sev.high}</b> high · <b>${sev.medium}</b> medium · <b>${sev.low}</b> low</span></article>
      <article class="card kpi"><i class="glow" style="background:#6fb6ff"></i><span class="label">Shared run time</span><span class="value">${fmtMin(shared)}</span>
        <span class="sub">summed over all pairs, next 7 days</span></article>`;

    renderTimeline(pairs);

    const maxM = Math.max(1, ...pairs.map((p) => p.minutes));
    $('#pairs').innerHTML = pairs.length ? pairs.map((p, i) => `
      <div class="pair" style="animation-delay:${Math.min(i, 12) * 35}ms">
        <div class="who">${badge(p.severity)}<a href="#/jobs/${encodeURIComponent(p.a)}">${esc(p.a)}</a>
          <svg class="x" viewBox="0 0 22 14" aria-hidden="true"><circle cx="7" cy="7" r="5.5" fill="none" stroke="var(--amber)" stroke-width="1.6"/><circle cx="15" cy="7" r="5.5" fill="none" stroke="var(--ember)" stroke-width="1.6"/></svg>
          <a href="#/jobs/${encodeURIComponent(p.b)}">${esc(p.b)}</a></div>
        <div class="facts"><span><b>${p.count}</b> times</span><span><b>${fmtMin(p.minutes)}</b> shared</span><span>first <b>${esc(fmtDate(ymd(p.first)))} ${hm(p.first)}-${hm(p.firstEnd)}</b></span></div>
        <div class="bar"><i style="width:${Math.max(3, (p.minutes / maxM) * 100)}%"></i></div>
      </div>`).join('') : emptyArt('No collisions', hideLow ? 'Nothing above low severity. Untick the filter to see brief overlaps.' : 'No two jobs run at the same time this week.');
  }

  function renderTimeline(pairs) {
    const host = $('#timeline');
    const byId = jobsById();
    const runsOf = {};
    for (const r of S.today) (runsOf[r.job] = runsOf[r.job] || []).push(minuteOfDay(r.start));
    const ids = [];
    for (const p of pairs) for (const id of [p.a, p.b]) if (!ids.includes(id) && runsOf[id]) ids.push(id);
    if (!ids.length) { host.innerHTML = emptyArt('A quiet day', 'No overlapping jobs run today.'); return; }
    ids.sort((a, b) => ((byId[b] || {}).minutes || 0) - ((byId[a] || {}).minutes || 0));
    const dur = (id) => (byId[id] || {}).minutes || 1;

    // Concurrency per minute among the drawn jobs.
    const conc = new Array(1440).fill(0);
    for (const id of ids) for (const s of runsOf[id]) for (let m = s; m < Math.min(1440, s + dur(id)); m++) conc[m]++;

    // Zoom to the hours where jobs collide, at least six hours wide.
    let first = conc.findIndex((c) => c >= 2), last = 1439 - conc.slice().reverse().findIndex((c) => c >= 2);
    if (first < 0) { first = 0; last = 1439; }
    let h0 = Math.max(0, Math.floor(first / 60) - 1), h1 = Math.min(24, Math.ceil((last + 1) / 60) + 1);
    while (h1 - h0 < 6) { if (h1 < 24) h1++; else h0--; }
    const m0 = h0 * 60, m1 = h1 * 60;

    const W = 1000, L = 130, lane = 24, top = 76, H = top + ids.length * lane + 26;
    const x = (m) => L + ((Math.min(m1, Math.max(m0, m)) - m0) / (m1 - m0)) * (W - L);
    let blocks = '';
    ids.forEach((id, li) => {
      const y = top + li * lane;
      blocks += `<rect class="lane-bg" x="${L}" y="${y + 2}" width="${W - L}" height="${lane - 4}" rx="4" opacity="${li % 2 ? 0.5 : 0.9}"/>
        <text class="lane-name" x="${L - 10}" y="${y + lane / 2 + 4}" text-anchor="end">${esc(id)}</text>`;
      for (const s of runsOf[id]) {
        const e = Math.min(1440, s + dur(id));
        if (e <= m0 || s >= m1) continue;
        blocks += `<rect class="blk" x="${x(s).toFixed(1)}" y="${y + 5}" width="${Math.max(2.5, x(e) - x(s)).toFixed(1)}" height="${lane - 10}" fill="${heat(Math.min(1, dur(id) / 60))}"><title>${esc(id)} ${pad(Math.floor(s / 60))}:${pad(s % 60)} (${fmtMin(dur(id))})</title></rect>`;
      }
    });
    const cmax = Math.max(2, ...conc);
    let clash = '';
    for (let m = m0; m < m1; m++) {
      if (conc[m] < 2) continue;
      let e = m;
      while (e < m1 && conc[e] >= 2) e++;
      clash += `<rect class="clash" x="${x(m).toFixed(1)}" y="${top}" width="${Math.max(2, x(e) - x(m)).toFixed(1)}" height="${ids.length * lane}"/>`;
      m = e;
    }
    const base = top - 10;
    const yOf = (c) => (base - (c / cmax) * 52).toFixed(1);
    let line = '';
    for (let m = m0; m <= m1 && m < 1440; m++) line += (m === m0 ? 'M' : 'L') + x(m).toFixed(1) + ' ' + yOf(conc[m]);
    const area = `${line}L${W} ${base}L${L} ${base}Z`;
    let axis = '';
    const step = h1 - h0 > 12 ? 3 : 1;
    for (let h = h0; h <= h1; h += step) axis += `<line class="grid" x1="${x(h * 60)}" y1="${top - 66}" x2="${x(h * 60)}" y2="${H - 20}"/><text class="axis" x="${x(h * 60)}" y="${H - 4}">${pad(h % 24)}:00</text>`;
    const w = wall();
    const nowM = w.h * 60 + w.m;
    const nowLine = nowM >= m0 && nowM <= m1 ? `<line class="nowline" x1="${x(nowM)}" y1="${top - 66}" x2="${x(nowM)}" y2="${H - 20}"/>` : '';
    host.innerHTML = `<svg viewBox="0 0 ${W} ${H}" role="img" aria-label="Timeline of overlapping jobs today">
      <defs>
        <pattern id="hatch" width="6" height="6" patternUnits="userSpaceOnUse" patternTransform="rotate(45)"><rect width="6" height="6" fill="rgba(255,77,94,.07)"/><line x1="0" y1="0" x2="0" y2="6" stroke="rgba(255,77,94,.4)" stroke-width="1.6"/></pattern>
        <linearGradient id="area-grad" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#ff7a3d" stop-opacity=".55"/><stop offset="1" stop-color="#ffb347" stop-opacity=".04"/></linearGradient>
      </defs>
      ${axis}
      <text class="lane-name" x="${L - 10}" y="${base - 18}" text-anchor="end">jobs running</text>
      <text class="axis" x="${L - 10}" y="${base - 2}" text-anchor="end">peak ${cmax}</text>
      <path class="area" d="${area}"/><path class="area-line" d="${line}"/>
      ${clash}${blocks}
      ${nowLine}
    </svg>`;
  }

  function renderCalendar() {
    const cal = S.calendar;
    const totals = {};
    cal.forEach((d) => { for (const [id, n] of Object.entries(d.jobs)) totals[id] = (totals[id] || 0) + n; });
    const rare = (id) => totals[id] <= 12;
    const runs = cal.map((d) => d.runs);
    const lo = Math.min(...runs), hi = Math.max(...runs);
    if (!selDay) selDay = S.day;
    let html = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'].map((d) => `<span class="dow">${d}</span>`).join('');
    cal.forEach((d, i) => {
      const day = Number(d.date.slice(8, 10));
      const tags = Object.keys(d.jobs).filter(rare).sort();
      const cls = [d.date === S.day ? 'today' : '', d.date < S.day ? 'past' : '', d.date === selDay ? 'sel' : ''].join(' ');
      const t = hi > lo ? (d.runs - lo) / (hi - lo) : 0;
      html += `<button type="button" class="${cls}" data-date="${d.date}">
        <span><span class="num">${day}</span>${day === 1 || i === 0 ? `<span class="month">${MONTHS[Number(d.date.slice(5, 7)) - 1]}</span>` : ''}</span>
        <span class="cnt">${d.runs} runs</span>
        <span class="tags">${tags.slice(0, 3).map((id) => `<span>${esc(id)}</span>`).join('')}${tags.length > 3 ? `<span>+${tags.length - 3}</span>` : ''}</span>
        <i class="heat" style="background:${heat(0.15 + t * 0.85)}"></i></button>`;
    });
    $('#cal').innerHTML = html;
    $('#cal-title').textContent = `${fmtDate(cal[0].date)} - ${fmtDate(cal[cal.length - 1].date)}`;
    $$('#cal button').forEach((b) => b.addEventListener('click', () => { selDay = b.dataset.date; renderCalendar(); }));

    const d = cal.find((x) => x.date === selDay) || cal[0];
    const entries = Object.entries(d.jobs).sort((a, b) => a[1] - b[1] || a[0].localeCompare(b[0]));
    $('#day-card').innerHTML = `<header class="card-head"><h2>${esc(fmtDate(d.date))}</h2><span class="hint">${d.runs} runs</span></header>
      ${entries.length ? `<ul class="day-list">${entries.map(([id, n]) => `<li><a href="#/jobs/${encodeURIComponent(id)}">${esc(id)}</a><span>${n === 1 ? 'once' : n + ' runs'}</span></li>`).join('')}</ul>`
        : emptyArt('Nothing runs', 'No job fires on this day.')}`;

    const never = S.jobs.filter((j) => j.issues.some((i) => ['never-runs', 'invalid', 'leap-year-only', 'reboot'].includes(i.code)));
    $('#never').innerHTML = never.length ? `<ul class="issues">${never.map((j) => {
      const i = j.issues.find((x) => ['never-runs', 'invalid', 'leap-year-only', 'reboot'].includes(x.code));
      const extra = i.code === 'leap-year-only' && j.next[0] ? ` Next: ${ymd(j.next[0])}.` : '';
      return `<li class="${i.severity}">${sevIcon(i.severity)}<div><a href="#/jobs/${encodeURIComponent(j.id)}">${esc(j.name)}</a> <span class="expr">${esc(j.expr)}</span><p>${esc(i.message + '.' + extra)}</p></div></li>`;
    }).join('')}</ul>` : emptyArt('Every job has a date', 'No impossible or startup-only schedules.');
  }

  function renderAbout() {
    const vars = S.vars.map((v) => `<span>${esc(v.name)}</span><span>${esc(v.value)}</span>`).join('');
    $('#about').innerHTML = `
      <div class="stack">
        <article class="card"><header class="card-head"><h2>What cronlens does</h2></header>
          <p>Servers run routine work with cron: <b>back up every night at 03:00</b>, <b>send a report every Monday</b>. The schedules are written as five terse fields such as <code>0 3 * * 1</code>, so it is hard to see what runs when, or which jobs pile up at the same minute.</p>
          <p>cronlens reads a crontab, turns every schedule into a sentence, computes the next runs, finds jobs whose runs overlap and flags schedules that can never fire, such as <b>February 31</b>.</p>
          <p>The <b>clock map</b> is a 24-hour dial. Each slice is an hour and warms from blue to amber to red as more job time lands in it; the hand follows the current time.</p></article>
        <article class="card"><header class="card-head"><h2>Commands</h2></header>
          <table><tbody>
            <tr><td>explain</td><td>Describe expressions or a whole crontab, with findings.</td></tr>
            <tr><td>next</td><td>List the next run times (20 by default).</td></tr>
            <tr><td>overlap</td><td>Find colliding jobs and the busiest hours.</td></tr>
            <tr><td>serve</td><td>This dashboard, on 127.0.0.1, reloading when the file changes.</td></tr>
          </tbody></table></article>
        <article class="card"><header class="card-head"><h2>Annotations</h2></header>
          <p>Put <code># cronlens: name=db-backup duration=40m</code> on the line above a job to name it and declare how long it usually runs. Overlaps use that duration; jobs without one count as one minute.</p></article>
      </div>
      <div class="stack">
        <article class="card"><header class="card-head"><h2>Syntax</h2></header>
          <table><thead><tr><th>Field</th><th>Values</th></tr></thead><tbody>
            <tr><td>minute</td><td>0-59</td></tr><tr><td>hour</td><td>0-23</td></tr><tr><td>day of month</td><td>1-31</td></tr>
            <tr><td>month</td><td>1-12 or JAN-DEC</td></tr><tr><td>day of week</td><td>0-7 or SUN-SAT (0 and 7 are Sunday)</td></tr>
            <tr><td>* , - /</td><td>any value, lists, ranges, steps: <code>*/15</code>, <code>1-5</code>, <code>0,30</code>, <code>9-17/2</code></td></tr>
            <tr><td>@macros</td><td>@yearly @monthly @weekly @daily @hourly @reboot</td></tr>
          </tbody></table></article>
        <article class="card"><header class="card-head"><h2>The day rule</h2></header>
          <p>When <b>both</b> day of month and day of week are restricted, cron runs on days matching <b>either</b> one: <code>0 9 1 * 5</code> fires on the 1st and on every Friday. If either field starts with <code>*</code>, both must match.</p></article>
        <article class="card"><header class="card-head"><h2>This crontab</h2><span class="hint">${esc(S.source || '-')}</span></header>
          ${vars ? `<div class="vars">${vars}</div>` : '<p>No environment variables.</p>'}
          <p class="hint">Times are shown in ${esc(S.zone)} (UTC${S.offset >= 0 ? '+' : '-'}${pad(Math.floor(Math.abs(S.offset) / 3600))}:${pad(Math.abs(S.offset) % 3600 / 60)}).</p></article>
      </div>`;
  }

  /* ---------- router ---------- */
  let current = 'overview';
  function route() {
    const parts = location.hash.replace(/^#\/?/, '').split('/');
    let name = parts[0] || 'overview';
    const arg = parts[1] ? decodeURIComponent(parts[1]) : '';
    if (name === 'jobs' && arg) name = 'job';
    if (!titles[name]) name = 'overview';
    current = name;
    $$('.page').forEach((p) => { p.hidden = p.dataset.page !== name; });
    $$('.nav a').forEach((a) => a.classList.toggle('active', a.dataset.route === (name === 'job' ? 'jobs' : name)));
    $('#eyebrow').textContent = titles[name][0];
    $('#title').textContent = titles[name][1];
    $('#tip').hidden = true;
    const page = $(`.page[data-page="${name}"]`);
    if (page && !reduced) { page.style.animation = 'none'; void page.offsetWidth; page.style.animation = ''; }
    if (S) renderPage(name, arg);
    window.scrollTo(0, 0);
  }
  function renderPage(name, arg) {
    switch (name) {
      case 'overview': renderOverview(); break;
      case 'clock': renderClockPage(); break;
      case 'jobs': renderJobs(); break;
      case 'job': renderJob(arg); break;
      case 'overlaps': renderOverlaps(); break;
      case 'calendar': renderCalendar(); break;
      case 'about': renderAbout(); break;
    }
  }
  function render() {
    if (!S) return;
    readStops();
    showBanner(S.error ? `Reload failed, showing the last good version: ${S.error}` : '');
    $('#source').textContent = S.source || '-';
    $('#source').title = S.source || '';
    $('#nav-jobs').textContent = S.summary.jobs;
    const nav = $('#nav-overlaps');
    nav.textContent = S.summary.highOverlaps || '';
    nav.classList.toggle('hot', S.summary.highOverlaps > 0);
    const parts = location.hash.replace(/^#\/?/, '').split('/');
    renderPage(current, parts[1] ? decodeURIComponent(parts[1]) : '');
    tick();
  }

  /* ---------- per-second updates ---------- */
  function tick() {
    if (!S) return;
    const w = wall();
    $('#now-time').textContent = `${pad(w.h)}:${pad(w.m)}`;
    $('#now-meta').textContent = `${fmtDate(w.date)} · ${S.zone}`;
    const deg = ((w.h * 60 + w.m + w.s / 60) / 1440) * 360;
    $$('[data-hand]').forEach((g) => { g.style.transform = `rotate(${deg.toFixed(2)}deg)`; });
    $$('[data-clock-time]').forEach((t) => { t.textContent = `${pad(w.h)}:${pad(w.m)}`; });
    $$('[data-rel]').forEach((el) => { el.textContent = rel(el.dataset.rel); });
  }

  /* ---------- wiring ---------- */
  $$('[data-metric]').forEach((b) => b.addEventListener('click', () => {
    metric = b.dataset.metric;
    $$('[data-metric]').forEach((x) => x.classList.toggle('on', x === b));
    renderClockPage();
  }));
  $('#job-search').addEventListener('input', (e) => { jobQuery = e.target.value; renderJobs(); });
  $$('#job-filter button').forEach((b) => b.addEventListener('click', () => {
    jobFilter = b.dataset.f;
    $$('#job-filter button').forEach((x) => x.classList.toggle('on', x === b));
    renderJobs();
  }));
  $('#try-input').addEventListener('input', () => { clearTimeout(tryTimer); tryTimer = setTimeout(runTry, 250); });
  $('#hide-low').addEventListener('change', (e) => { hideLow = e.target.checked; renderOverlaps(); });
  window.addEventListener('hashchange', route);

  route();
  refresh().then(() => { connect(); runTry(); });
  setInterval(tick, 1000);
  setInterval(refresh, 60000);
})();
