// StatHop rebuilt in HTML: the phone app and the window on the PC. Sizes, colors, icons and labels follow the app
// (internal/receiver/web, cmd/syncvoice/studio), so a scene looks like the product. ui.css holds the styles.
// Inside a phone or a window one "p" is one CSS pixel of the app; build.mjs turns 14p into calc(14*var(--p)).
import { words } from "./words.mjs";

const times = (n, f) => Array.from({ length: n }, (_, i) => f(i)).join("");
const list = (items, f) => items.map(f).join("");

// ---- icons, drawn once per page ----
const drawings = {
  board: '<path d="M3 3h7v9H3zM14 3h7v5h-7zM14 12h7v9h-7zM3 16h7v5H3z"/>',
  control: '<rect x="3" y="4" width="18" height="16" rx="2.5"/><path d="M3 14h18M12 14v6"/>',
  screen: '<path d="M3 4h18v12H3zM8 20h8M12 16v4"/>',
  text: '<path d="M4 5h16v11H9l-5 4zM8 9h8M8 12h5"/>',
  ocr: '<path d="M3 8V5a2 2 0 0 1 2-2h3M16 3h3a2 2 0 0 1 2 2v3M21 16v3a2 2 0 0 1-2 2h-3M8 21H5a2 2 0 0 1-2-2v-3M7 9h10M7 12h10M7 15h6"/>',
  files: '<path d="M3 5h6l2 2h10v11a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2zM12 16v-5M9.5 13.5 12 11l2.5 2.5"/>',
  sources: '<path d="M4 6c0-1.7 3.6-3 8-3s8 1.3 8 3-3.6 3-8 3-8-1.3-8-3zM4 6v12c0 1.7 3.6 3 8 3s8-1.3 8-3V6M4 12c0 1.7 3.6 3 8 3s8-1.3 8-3"/>',
  bell: '<path d="M6 8a6 6 0 0 1 12 0c0 7 3 9 3 9H3s3-2 3-9M10.3 21a1.9 1.9 0 0 0 3.4 0"/>',
  inbox: '<path d="M22 12h-6l-2 3h-4l-2-3H2M5.5 5h13L22 12v6a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2v-6z"/>',
  device: '<rect x="2" y="6" width="20" height="12" rx="2"/><path d="M18 12h.01"/>',
  settings: '<path d="M4 6h10M18 6h2M4 12h4M12 12h8M4 18h12M14 4v4M8 10v4M16 16v4"/>',
  tools: '<path d="M4 7h10m4 0h2M4 12h3m4 0h9M4 17h10m4 0h2M14 5v4M7 10v4m7 1v4"/>',
  paste: '<rect x="8" y="3" width="8" height="4" rx="1"/><path d="M8 5H6a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7a2 2 0 0 0-2-2h-2"/>',
  mic: '<rect x="9" y="3" width="6" height="11" rx="3"/><path d="M5 11a7 7 0 0 0 14 0M12 18v3"/>',
  frame: '<path d="M4 8V6a2 2 0 0 1 2-2h2M16 4h2a2 2 0 0 1 2 2v2M20 16v2a2 2 0 0 1-2 2h-2M8 20H6a2 2 0 0 1-2-2v-2"/>',
  trash: '<path d="M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13M10 11v5M14 11v5"/>',
  swap: '<path d="M7 7h13l-3-3M17 17H4l3 3"/>',
  send: '<path d="M21 3 10 14M21 3l-7 18-4-7-7-4z"/>',
  up: '<path d="M12 19V5M5 12l7-7 7 7"/>',
  tray: '<path d="M12 3v12M7 10l5 5 5-5M4 17v3h16v-3"/>',
  music: '<path d="M9 18V5l12-2v13"/><circle cx="6" cy="18" r="3"/><circle cx="18" cy="16" r="3"/>',
  speaker: '<path d="M11 5 6 9H2v6h4l5 4zM15.5 8.500a5 5 0 0 1 0 7"/>',
  refresh: '<path d="M20 11a8 8 0 1 0-2.3 6M20 5v6h-6"/>',
  calendar: '<rect x="3" y="4" width="18" height="17" rx="3"/><path d="M3 9h18M8 2v4M16 2v4"/>',
  agenda: '<rect x="3" y="4" width="18" height="16" rx="3"/><path d="M3 9h18M7 13h10M7 16.500h6"/>',
  before: '<path d="m15 5-7 7 7 7"/>', after: '<path d="m9 5 7 7-7 7"/>',
  raise: '<path d="m6 15 6-6 6 6"/>', lower: '<path d="m6 9 6 6 6-6"/>',
  plus: '<path d="M12 5v14M5 12h14"/>', check: '<path d="m5 12.5 4.5 4.500L19 7.5"/>', close: '<path d="m6 6 12 12M18 6 6 18"/>',
  keyboard: '<path d="M3 6h18v12H3zM7 10h.01M11 10h.01M15 10h.01M18 10h.01M8 14h8"/>',
  mouse: '<path d="M12 3a6 6 0 0 1 6 6v6a6 6 0 0 1-12 0V9a6 6 0 0 1 6-6zM12 3v7M12 10h6"/>',
  zoom: '<path d="M10.5 4a6.5 6.5 0 1 1 0 13 6.5 6.5 0 0 1 0-13zM15.5 15.5 21 21M10.5 8v5M8 10.500h5"/>',
  server: '<rect x="3" y="4" width="18" height="6.5" rx="1.5"/><rect x="3" y="13.5" width="18" height="6.5" rx="1.5"/><path d="M7 7.200h.01M7 16.700h.01"/>',
  copy: '<rect x="9" y="9" width="11" height="11" rx="2"/><path d="M15 9V6a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v7a2 2 0 0 0 2 2h3"/>',
  code: '<path d="m8 7-5 5 5 5M16 7l5 5-5 5"/>', term: '<path d="m5 7 5 5-5 5M12 18h7"/>',
  doc: '<rect x="4" y="2" width="16" height="20" rx="2" fill="currentColor" stroke="none"/><path d="M8 8h8M8 12h8M8 16h8" stroke="var(--k)"/>',
  folder: '<path d="M2 6a2 2 0 0 1 2-2h5l2 2h9a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2z" fill="currentColor" stroke="none"/>',
  chart: '<path d="M4 4v16h16M7 15l4-5 3 3 5-7"/>',
  lock: '<rect x="5" y="11" width="14" height="9" rx="2"/><path d="M8 11V8a4 4 0 0 1 8 0v3"/>',
  video: '<rect x="2.5" y="6" width="13" height="12" rx="2.5"/><path d="m15.5 11 6-3.500v9l-6-3.5"/>',
  play: '<path d="M7 4v16l13-8z" fill="currentColor" stroke="none"/>',
  pause: '<path d="M6 5h4v14H6zM14 5h4v14h-4z" fill="currentColor" stroke="none"/>',
  prev: '<path d="M6 5h2v14H6zM20 5v14L9 12z" fill="currentColor" stroke="none"/>',
  next: '<path d="M16 5h2v14h-2zM4 5v14l11-7z" fill="currentColor" stroke="none"/>',
  signal: '<path d="M3 19v-3M8.5 19v-6M14 19V9.5M19.5 19V6" stroke-width="3.4"/>',
  wifi: '<path d="M3 9.5a13 13 0 0 1 18 0M6.5 13.5a8 8 0 0 1 11 0M12 18h.01" stroke-width="2.8"/>',
  battery: '<rect x="1.5" y="6.5" width="19" height="11" rx="3.2" stroke-width="1.6"/><path d="M23 10.5v3" stroke-width="2"/><rect x="3.7" y="8.7" width="12.5" height="6.6" rx="1.4" fill="currentColor" stroke="none"/>',
  pointer: '<path d="M3 1.500v18l4.7-4.3 3 7 3.3-1.4-3-6.800h6.500z" fill="#fff" stroke="#0c131f" stroke-width="1.6"/>',
  cloudy: '<path d="M8 3v1.500M3.6 7.100l1 .9M13 7l-.9.9M2 11.500h1.500M5.6 12.400A4 4 0 1 1 11.8 8" stroke="#fbbf24"/><path d="M9.5 20h8a3.5 3.5 0 0 0 .4-7A5 5 0 0 0 8.4 14a3 3 0 0 0 1.1 6z" stroke="#c3c9d2"/>',
};
export const icon = (name, size = 16, cls = "") => `<svg${cls && ` class="${cls}"`} style="--s:${size}"><use href="#i-${name}"/></svg>`;
// Only the icons that the finished page uses are written into it.
export const sprite = (html) => `<svg class="sr" aria-hidden="true">${Object.entries(drawings).filter(([name]) => html.includes(`"#i-${name}"`)).map(([name, d]) => `<symbol id="i-${name}" viewBox="0 0 24 24">${d}</symbol>`).join("")}<symbol id="i-window" viewBox="0 0 60 10"><path d="M1 5h8M26.5 1.5h7v7h-7zM51 1l8 8M59 1l-8 8" stroke-width="1"/></symbol><symbol id="i-logo" viewBox="238 298 786 656"><path fill="currentColor" stroke="none" d="M490 300H1008Q1028 300 1019 319L919 474Q911 486 898 486H584Q566 486 551 505L451 663H327C262 663 237 607 258 565L390 356Q428 300 490 300ZM626 588H942C994 588 1017 640 998 679L858 907Q828 952 774 952H254Q234 952 242 934L346 777Q353 766 366 766H674Q692 766 704 748L755 663H578Z"/></symbol></svg>`;
const logo = (size) => icon("logo", size, "lg");

export const kit = (t) => {
  const w = words[t.lang], d = t.demo;

  // ---- small parts ----
  const bar = (cls, value, color = "") => `<span class="br ${cls}"${color && ` style="--c:${color}"`}><i${value === null ? "" : ` style="scale:${value / 100} 1"`}></i></span>`;
  const btn = (html, cls = "") => `<span class="bt ${cls}">${html}</span>`;
  const chip = (html, cls = "") => `<span class="tg ${cls}">${html}</span>`;
  const ends = (a, b, cls = "") => `<div class="en ${cls}"><span>${a}</span><span>${b}</span></div>`;
  const finger = (cls, x, y) => `<i class="tap ${cls}" style="--x:${x};--y:${y}"></i>`;
  const pointer = '<i class="ptr">' + icon("pointer", 22) + "</i>";
  const typed = (cls, text) => `<span class="ty ${cls}"><span>${text}</span><i></i></span>`;
  const photo = (n) => `<div class="pic p${n}"><i></i><b></b><u></u></div>`;

  // ---- the phone ----
  const tabs = (active) => `<div class="nav">${list(["board", "control", "screen", "text", "ocr", "files"], (name, i) => `<span${name === active ? ' class="on1"' : ""}>${icon(name, 20)}${w.tabs[i]}</span>`)}<span class="pcok"><i></i>PC</span></div>`;
  const phone = (tab, page, over = "", time = "22:05") => `<div class="ph"><div class="ui"><div class="pg">${page}</div>${tabs(tab)}${over}<div class="sbar"><b>${time}</b>${icon("signal", 17)}${icon("wifi", 17)}${icon("battery", 22)}</div><i class="hm"></i></div></div>`;
  const dots = (n) => `<div class="dots">${times(4, (i) => `<i${i === n ? ' class="on1"' : ""}></i>`)}</div>`; // Market, Calendar, Board, Control

  // Cards of the board
  const clock = (time = "22:05", day = 92) => `<div class="kd clock">${ends(`${d.place} · ${d.zone}`, chip(d.periods[day > 75 ? 3 : 2], "n"))}<div class="big n">${time}<small>:38</small></div><div class="en"><span><b class="t2">${d.weekday}</b><br>${d.date}</span>${icon("calendar", 18, "ac")}</div><div>${ends(d.day, `<span class="n">${day}%</span>`)}${bar("", day)}</div></div>`;
  const weather = `<div class="kd wx"><div class="en"><span class="deg n">${icon("cloudy", 28)}29°</span><span class="r"><b>${d.sky}</b><br><span class="n">${d.high} · ${d.low}</span></span></div><div class="en"><span>${d.humidity} <b>74%</b></span><span>${d.wind} <b>11 km/h</b></span><span>UV <b>6</b></span></div></div>`;
  const pomodoro = (time = '<b class="mid n">25:00</b>', play = icon("play", 18)) => `<div class="kd pm">${ends("Pomodoro", `<span class="four"><i></i><i></i><i></i><i></i></span><span class="n">0/4</span>`)}<div class="en"><div>${time}<span>${d.focus}</span></div><span class="go1">${play}</span></div></div>`;
  const limit = (name, left, reset, cls, color) => `<div><div class="en"><span>${name}</span><span>${d.left} <em class="n"${color ? ` style="color:${color}"` : ""}>${left === null ? '<i class="cnt"></i>' : left + "%"}</em> · ${d.reset} ${reset}</span></div>${bar(cls, left, color)}</div>`;
  const maker = (name, plan, color, today, rows, sums) => `<div class="mk" style="--c:${color}"><div class="en"><span class="nm"><i></i><b>${name}</b>${chip(plan)}</span><span>${w.tokens} <b class="n">${today}</b></span></div>${rows}${sums ? `<div class="en">${list(sums, ([k, v]) => `<span>${k} <b class="n">${v}</b></span>`)}</div>` : ""}</div>`;
  const r = d.resets, sums = (a, b, c) => [[d.session, a], [d.weekShort, b], [d.requests, c]];
  const claude = (live, long = true) => maker("Claude", "Max 5×", "#e5865c", "184.2K", limit(d.five, live ? null : 62, r[0], "b1") + limit(d.week, 46, r[1], "b2"), long && sums("73.68K", "2.14M", "312"));
  const codex = (long = true) => maker("Codex", "Plus", "#3dd6a3", "96.4K", limit(d.five, 78, r[2], "b3") + limit(d.week, 59, r[3], "b4"), long && sums("38.56K", "880K", "147"));
  const antigravity = maker("Antigravity", "Pro", "#8ea8ff", "–", limit(d.five, 37, r[4], "b5") + limit(d.week, 28, r[5], "b6", "#fbbf24"));
  const usage = `<div class="kd ai1"><div class="en"><b class="t1">${d.ai}</b><span>${d.updated} <span class="n">22:05</span> ${icon("refresh", 14)}</span></div>${claude()}${codex()}${antigravity}</div>`;
  const ring = (cls, name, value, unit, color, note) => `<div><div class="rg"><svg viewBox="0 0 64 64"><circle cx="32" cy="32" r="28"/><circle class="${cls}" cx="32" cy="32" r="28" pathLength="100" stroke="${color}" stroke-dasharray="${value} 100"/></svg><b class="n">${value}${unit}</b></div><b>${name}</b><span class="n">${note}</span></div>`;
  const computer = (used = '<span class="n">412/931G</span>', fill = 44) => `<div class="kd cp"><div class="en"><span class="nm">${icon("screen", 16)}<b>${d.computer}</b>DESKTOP-DEMO</span><span class="ok1">${d.online}</span></div><div class="rgs">${ring("q1", "CPU", 23, "%", "#7dd3fc", "4.2 GHz")}${ring("q2", "RAM", 44, "%", "#a78bfa", "14/32G")}${ring("q3", "GPU", 37, "%", "#4ade80", "5/12G")}${ring("q4", d.temp, 58, "°", "#fbbf24", "CPU")}</div><div class="tri"><div>${ends(d.drive, used)}${bar("dc", fill)}</div><div>${d.network}<br><b class="n"><i class="dn">↓</i> 3.4 MB/s<br><i class="un">↑</i> 620 kB/s</b></div><div>${d.uptime}<br><b class="n">2d 04h</b></div></div></div>`;
  const line = "M0 24 15 23 32 25 50 21 65 19 80 20 97 22 112 17 127 19 145 21 170 19";
  const vps = (chips = list(["nginx", "docker", "postgres", "redis", "SSL"], (s) => chip(s, "ok1"))) => `<div class="kd vp"><div class="en"><span class="nm">${icon("server", 16)}<b>VPS</b>web-prod · Ubuntu 24.04</span><span class="ok1 n">${d.days}</span></div><div class="duo2"><div>${ends("CPU · 4 vCPU", '<b class="n ac">18%</b>')}<svg class="ln" viewBox="0 0 170 34" preserveAspectRatio="none"><path class="ar" d="${line}V34H0Z" fill="#7dd3fc" stroke="none" opacity=".16"/><path class="li" pathLength="100" d="${line}" stroke="#7dd3fc" stroke-width="1.6"/></svg><span class="n">0.42 0.38 0.31</span></div><div class="st">${ends("RAM", '<span class="n">3/8 GB</span>')}${bar("", 38, "#a78bfa")}${ends(d.disk, '<span class="n">42/160 GB</span>')}${bar("", 26, "#4ade80")}${ends(w.ping, '<b class="n">24ms</b>')}</div></div><div class="cps">${chips}</div></div>`;

  // Calendar page
  const lunar = [22, 23, 24, 25, 26, 27, 28, 29, 30, "1/11", ...Array.from({ length: 25 }, (_, i) => i + 2)];
  const marks = { 10: "a", 16: "a", 23: "k k", 24: "a", 25: "r", 29: "y", 30: "a", 31: "a" };
  const month = `<div class="kd cal"><div class="en"><span class="t3"><b>${w.month}</b> 2026</span><span class="ics">${icon("agenda", 20)}${icon("before", 20)}${icon("after", 20)}</span></div><div class="wk">${list(w.weekdays, (name) => `<span>${name}</span>`)}</div><div class="dy">${times(35, (i) => {
    const day = i < 1 ? 30 : i > 31 ? i - 31 : i, inside = i > 0 && i < 32;
    return `<span class="${inside ? "" : "o"}${day === 23 ? " now" : ""}">${day}${w.lunar ? `<small>${day === 23 ? "Rằm" : lunar[i]}</small>` : ""}${inside && marks[day] ? `<i>${list(marks[day].split(" "), (m) => `<u class="${m}"></u>`)}</i>` : ""}</span>`;
  })}</div></div>`;
  const nextMeeting = `<div class="kd nx"><div><span class="ac">${w.soon}</span><b>${w.meeting}</b><span>${w.when}</span></div>${btn(icon("screen", 18) + w.openPc, "pri opn")}</div>`;
  const agenda = `<div class="kd ag"><div class="en"><b class="t2">${w.today}</b><span class="nm">${icon("cloudy", 20)}<span class="n">24°–31°</span>${icon("plus", 20, "ac")}</span></div>${list(w.agenda, ([name, place, at], i) => `<div class="it k${i}"><i>${i ? "" : icon("check", 12)}</i><span><b>${name}</b>${place && `<br>${place}`}</span><span class="n">${at}</span></div>`)}</div>`;
  const countdown = `<div class="two">${list(w.countdown, ([n, left, name, date]) => `<div class="kd cd"><span><b class="n">${n}</b> ${left}</span><b>${name}</b><span>${date}</span></div>`)}</div>`;

  // Control page
  const trackpad = `<div class="kd tk"><div class="en"><b class="t1">Trackpad</b><span class="ks">${list(w.keys, (k) => btn(k))}</span></div><div class="pad"><div>${list(w.pad, (s) => `<p>${s}</p>`)}</div><span>${icon("raise", 16)}<i></i>${icon("lower", 16)}</span></div><div class="lr">${btn(w.left)}${btn("<i></i>")}${btn(w.right)}</div></div>`;
  const media = `<div class="kd md"><div class="nm"><span class="mu">${icon("music", 22)}</span><span><b class="t1">${w.media}</b><br>DESKTOP-DEMO</span></div><b>${w.song}</b><div class="sk"><span class="n">1:32</span><span class="sl s1"><i></i><u></u></span><span class="n">3:32</span></div><div class="mc">${icon("prev", 20)}<span class="pp">${icon("play", 18, "pl")}${icon("pause", 18, "pa")}</span>${icon("next", 20)}<span class="sp">${icon("speaker", 16)}</span><span class="sl s2"><i></i><u></u></span></div></div>`;
  const tile = ["code", "term", "doc", "folder", "doc", "music", "copy", "screen"];
  const quick = `<div class="kd qk"><div class="en"><b class="t1">${w.quick}</b><span>${w.editApps}</span></div><div class="aps">${list(w.apps, (name, i) => `<span><i class="a${i}"><u>${icon(tile[i], 19)}</u></i>${name}</span>`)}</div></div>`;

  // The end of the Control page, with the buttons for Windows itself
  const system = quick.replace(/<\/div><\/div>$/, `</div><div class="wsy">${list(w.system, (s, i) => btn(s, `s${i}`))}</div></div>`);
  const openRow = ([name, note, warn]) => `<div class="or1"><span><b>${name}</b>${note && `<br>${note}`}</span>${warn ? `<em>${w.unsaved}</em>` : ""}</div>`;
  const askOff = `<div class="mdl"></div><div class="sht1"><div class="en"><b class="t4">${w.askOff}</b>${icon("close", 20)}</div><p class="war">${w.offLead}</p><b class="h3">${w.scripts}</b>${list(w.scriptList, openRow)}<b class="h3">${w.openApps}</b>${list(w.appList, openRow)}<p class="mut">${w.offNote}</p><div class="two">${btn(w.onlyLock, "lk1")}${btn(w.offIn, "off1")}</div></div>`;

  // Market page
  const sparks = ["M0 25 6 23 12 26 18 20 24 22 30 12 34 17 40 8 46 15 52 10 58 19 64 13 70 16 76 9 82 11 90 5 100 3", "M0 6 5 11 10 5 16 14 22 10 27 17 32 8 38 13 44 9 50 20 56 14 62 24 68 18 75 26 82 22 90 28 100 25", "M0 26 7 21 13 24 20 15 26 20 32 12 38 17 44 11 50 16 57 8 64 12 72 5 80 9 88 4 100 6", "M0 20 7 23 14 15 20 18 26 9 32 14 38 5 44 20 50 27 57 18 64 22 72 12 80 16 90 8 100 6", "M0 25 8 22 15 26 22 16 28 21 35 13 42 18 48 6 55 15 62 10 70 17 78 9 86 13 100 7"];
  const change = ([, , , percent], i) => `<span class="n ${i === 1 ? "lo" : "hi"}">${i === 1 ? "−" : "+"}${percent}</span>`;
  const coin = (c, i) => `<div class="mr k${i}"><span><b>${c[0]}</b>${c[1] && `<br>${c[1]}`}</span><svg viewBox="0 0 100 30" preserveAspectRatio="none" class="${i === 1 ? "lo" : "hi"}"><path d="${sparks[i]}" vector-effect="non-scaling-stroke"/></svg><span class="r"><b class="n">${c[2]}</b><br>${change(c, i)}</span></div>`;
  const market = `<div class="mh"><div><b>${w.market}</b><br>${w.readAt}</div>${btn(icon("plus", 16) + w.addSymbol)}</div><div class="kd mg">${ends("<b>Coin</b>", w.open24, "gh1")}${list(w.coins, coin)}</div><p class="mn1">${w.marketNote}</p>`;
  const curve = "M0 22 12 34 22 28 34 46 46 38 56 58 68 50 80 30 92 40 104 24 116 52 128 78 140 66 152 88 164 72 176 96 188 84 200 104 212 90 224 98 236 80 248 92 262 86 276 100 288 94 300 97";
  const coinSheet = `<div class="mdl"></div><div class="sht1 cs1"><div class="en"><span class="t4"><b>ETH</b> Ethereum</span>${icon("close", 20)}</div><div class="now2"><b class="n">${w.coins[1][2]}</b><span class="lo">${change(w.coins[1], 1)} ${w.in24}</span></div><svg class="big1 lo" viewBox="0 0 300 120" preserveAspectRatio="none"><path class="dsh" d="M0 22H300"/><path class="ar1" d="${curve}V120H0Z" fill="currentColor" stroke="none"/><path class="li1" pathLength="100" d="${curve}"/></svg><div class="en ft1"><span class="n">22:05</span><b>${w.spans[0]}: ${change(w.coins[1], 1)}</b><span>${w.now}</span></div><div class="sp4">${list(w.spans, (s, i) => btn(s, i ? "" : "on3"))}</div><div class="cf">${list(w.coinFacts, ([k, v]) => ends(k, `<b class="n">${v}</b>`))}</div><div class="two">${btn(w.toTop, "top1")}${btn(w.unwatch)}</div><p class="mut">${w.firstFour}</p></div>`;
  // The same list in the window on the PC
  const marketTable = `<div class="kd mkt"><div class="nm">${icon("chart", 20)}<b class="t2">${w.market}</b>${chip(w.pricesReady)}<span class="sw3">${w.onPhones}</span><i class="tog on2"></i>${btn(w.addSymbol)}</div><div class="mt hd3">${list(w.marketHead, (s) => `<small>${s}</small>`)}<small></small></div><div class="mts">${list(w.coins, (c, i) => `<div class="mt x${i}"><span><b>${c[0]}</b> ${c[1]}</span><span class="n">${c[2]}</span>${change(c, i)}<span>${i < 4 ? icon("check", 14) : "–"}</span><span class="act2">${btn(icon("up", 14))}${btn(icon("up", 14, "dw"))}${btn(icon("close", 13))}</span></div>`)}</div><div class="en"><span>${w.watched}</span>${btn(w.upDown)}</div></div>`;

  // Text page
  const draft = `<div class="kd dr"><div class="en"><b class="t1">${w.text}</b>${btn(icon("tools", 16) + w.draftTools)}</div><div class="bx">${list(w.draft, (s, i) => typed(`q${i}t`, s))}</div><div class="tl">${btn(icon("paste", 16))}${btn(`<span class="d1">${icon("mic", 16)}${w.dictate}</span><span class="d2"><em>${times(4, (i) => `<i class="v${i}"></i>`)}</em>${w.stopDictation}</span>`, "tkb")}${btn(icon("frame", 16))}${btn(icon("trash", 16))}<span class="n"><i class="cht"></i> ${w.chars}</span></div></div>`;
  const translate = `<div class="kd tr1"><div class="en"><b class="t1">${w.translate}</b><i class="tog"></i></div><div class="sw">${btn(w.auto)}${btn(icon("swap", 16))}${btn(w.original)}</div><div class="pv"><div class="en"><span>${w.preview}</span>${chip(w.noTranslate, "blu")}</div><p>${w.hint}</p></div><div class="sg">${list(w.ways, (s, i) => `<span${i ? "" : ' class="on1"'}>${s}</span>`)}</div>${btn(icon("send", 18) + w.send, "pri snd")}</div>`;

  // OCR page
  const [title, sub, h1, a, b, h2, c, e] = w.paper;
  const paper = `<b>${title}</b><small>${sub}</small><b class="hh">${h1}</b><p>${a}</p><p>${b}</p><b class="hh">${h2}</b><p>${c}</p><p>${e}</p>`;
  const viewer = `<div class="kd vw"><div class="pap">${paper}<i class="edg"></i></div><i class="fls"></i><div class="cps">${chip(w.scanTitle, "c0")}${chip(w.edges, "c1 blu ok1")}${chip(w.page, "c2")}</div><div class="thb"><div class="pap">${paper}</div></div><i class="sht"></i></div>`;
  const scanned = `<div class="kd rs"><div class="cps">${list(w.steps, (s, i) => chip(`<span class="ck">${icon("check", 11)}</span>${s}`, `z${i}`))}</div><b class="t1">${w.result}</b><div class="bx">${list([title, sub, h1, `- ${a}`, `- ${b}`], (s, i) => `<p class="y${i}">${s}</p>`)}</div><div class="cx"><i>${icon("check", 12)}</i>${w.layer}</div><div class="two">${btn(w.edit)}${btn(w.addPage)}</div><div class="sg s2x"><span>${w.kinds[0]}</span><span class="on1">${w.kinds[1]}</span></div><div class="two">${btn(w.read, "pri dim")}${btn(w.create, "pri mkp")}</div></div>`;

  // Files page
  const album = `<div class="kd ab"><div class="en"><div class="sg"><span class="on1">${w.photos}</span><span>${w.files}</span></div><span class="ac">${w.addPhotos}</span></div><div class="gr">${times(3, (i) => `<div class="g${i}">${photo(i)}<em>${i + 1}</em></div>`)}</div><div class="pk"><b>${w.picked}</b><span class="n">${w.pickedSize}</span></div><div class="fs">${btn(w.saveTo)}${btn(icon("up", 16) + w.sendPc, "pri upl")}</div></div>`;
  const fileRow = (cls, name, size) => `<div class="fr ${cls}"><span class="ft n">PDF</span><span><b>${name}</b><br>${size}</span>${btn(w.download)}<span class="mo">···</span></div>`;
  const queue = `<div class="kd qu"><b class="t1">${w.queue}</b>${list(w.shots.slice(0, 2), ([name, size], i) => `<div class="qr1 e${i + 2}"><div class="en"><b>${name}</b><span class="n">${size}</span><span class="n sw2"><i class="o0">${w.queued}</i><i class="o1">${w.received}</i></span></div>${bar(`h${i}`, null)}</div>`)}<b class="t1 sep">${w.fromPc}</b><div class="ins">${fileRow("new", w.quote, "95 KiB")}${fileRow("old", w.notes, "318 KiB")}</div></div>`;

  // Screen page, always in landscape
  const sheet = `<div class="wd sheet"><div class="wt"><i></i>${w.sheet}${icon("window", 20)}</div><div class="tb"><b class="ta">${w.sheetTabs[0]}</b><b class="tc">${w.sheetTabs[1]}</b><span>${w.save}</span></div><div class="rows"><div class="hr1"><i></i>${list(w.cols, (s) => `<b>${s}</b>`)}</div>${list(w.shops, (row, i) => `<div><i>${i + 1}</i>${list(row, (v, k) => `<span${i === 2 && k === 2 ? ' class="sel"' : ""}>${v}</span>`)}</div>`)}<div><i></i><b>${w.total}</b><b>${w.thousand[0]}</b><b>${w.thousand[1]}</b><b>124</b></div></div><div class="cols">${list(w.shops, (row, i) => `<i class="c${i}"><u>${row[2]}</u><s>${row[0]}</s></i>`)}</div></div>`;
  const desk = `<div class="dk">${sheet}<div class="wd memo"><div class="wt"><i></i>${w.memo}</div><b>${w.memoLines[0]}</b>${list(w.memoLines.slice(1), (s) => `<p>${s}</p>`)}</div><div class="tsk"><i></i><i></i><i></i><i></i><span>15:48</span></div><i class="rip"></i>${pointer}</div>`;
  const screenPage = `<div class="shw"><div class="lens">${desk}</div></div><div class="sd"><div class="kd"><span><b>${w.host}</b><br><span class="ok1">${w.viewing}</span></span>${btn(icon("frame", 18))}</div><div class="sg"><span class="on1">${w.touch}</span><span>Trackpad</span></div><div class="tls">${list(["keyboard", "mouse", "zoom", "screen"], (name, i) => btn(`${icon(name, 22)}${i === 2 ? `<span class="zz"><span class="zo">${w.tools[2]}</span><span class="zi">${w.zoomed}</span></span>` : w.tools[i]}`, `u${i}`))}</div>${btn(w.stopView, "red")}</div>`;

  // ---- the computer ----
  const menuIcons = [["board"], ["sources", "bell"], ["control", "inbox"], ["device", "settings"]];
  const pc = (body, cls = "", time = "22:05") => `<div class="pc ${cls}"><div class="scr">${body}<div class="tsk"><i></i><i></i><i></i><i></i><span>${time}</span></div></div></div>`;
  // The StatHop window. `active` is the page in the side menu.
  const studio = (active, [h, sub], action, body) => `<div class="sh"><div class="wt">${logo(15)}StatHop${icon("window", 20)}</div><div class="sb"><div class="nm">${`<span class="lgb">${logo(18)}</span>`}<span><b>StatHop</b><br>${w.subtitle}</span></div><div class="dv">${icon("device", 18)}<span><b>iPhone</b><br><span class="ok1">${w.linked}</span></span></div>${list(w.menu, ([group, items], g) => `<small>${group}</small>${list(items, (name, i) => `<span${menuIcons[g][i] === active ? ' class="on1"' : ""}>${icon(menuIcons[g][i], 18)}${name}</span>`)}`)}</div><div class="mn"><div class="en hd1"><div><b>${h}</b><br>${sub}</div>${action}</div>${body}</div></div>`;
  const win = (cls, title, color, body) => `<div class="wd ${cls}"><div class="wt"><i style="background:${color}"></i>${title}${icon("window", 20)}</div>${body}</div>`;

  return {
    w, times, list, icon, logo, bar, btn, chip, ends, finger, pointer, typed, photo, phone, dots, tabs, pc, studio, win, sheet, desk, paper,
    clock, weather, pomodoro, claude, codex, usage, computer, vps, month, nextMeeting, agenda, countdown, trackpad, media, quick, system, askOff, market, coinSheet, marketTable, draft, translate, viewer, scanned, album, queue, screenPage,
  };
};
