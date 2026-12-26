// The moving pictures of the page. Each scene is plain HTML plus a timeline, and build.mjs turns the timeline
// into CSS keyframes, so the browser plays it without a library.
//
// One rule holds for all of them: a finger acts on the phone, the thing itself hops over, and the computer reacts.
// The screens themselves come from ui.mjs, which rebuilds the real app.
//
// A track is [first state, [start, end, state, easing], ...] in seconds. The state at `poster` is what people see
// without motion (reduced motion, no JavaScript, print).

import { icon, kit } from "./ui.mjs";

const u = (n) => `calc(${n}*var(--u))`;
const at = (x, y) => `translate:${u(x)} ${u(y)}`;
const ease = {
  out: "cubic-bezier(.2,.75,.25,1)",
  move: "cubic-bezier(.6,0,.2,1)",
  up: "cubic-bezier(.2,.6,.4,1)",
  down: "cubic-bezier(.6,0,.8,.4)",
  line: "linear",
  now: "step-end",
};

const HOP = 0.8;
// The hop: across at an even pace, up and over like a jump. The wrapper moves sideways, its child up and down.
const hop = (sel, start, dx, dy, height = 64) => ({
  [sel]: [`opacity:0;translate:0 0`, [start, start + 0.1, "opacity:1;translate:0 0"], [start + 0.05, start + HOP, `opacity:1;translate:${u(dx)} 0`, "line"], [start + HOP, start + HOP + 0.12, `opacity:0;translate:${u(dx)} 0`]],
  [`${sel}>*`]: ["translate:0 0", [start + 0.05, start + HOP * 0.42, `translate:0 ${u(Math.min(0, dy) - height)}`, "up"], [start + HOP * 0.42, start + HOP, `translate:0 ${u(dy)}`, "down"]],
});
// A fingertip that lands, presses and lifts.
const tap = (sel, start) => ({
  [sel]: ["opacity:0;scale:1.7", [start - 0.35, start, "opacity:1;scale:1"], [start, start + 0.14, "opacity:1;scale:.84"], [start + 0.16, start + 0.5, "opacity:0;scale:1.5"]],
});
const press = (sel, start) => ({ [sel]: ["scale:1", [start, start + 0.12, "scale:.93"], [start + 0.14, start + 0.4, "scale:1"]] });
const pop = (sel, start, from = 0.6) => ({ [sel]: [`opacity:0;scale:${from}`, [start, start + 0.38, "opacity:1;scale:1"]] });
const show = (sel, start, length = 0.3) => ({ [sel]: ["opacity:0", [start, start + length, "opacity:1", "line"]] });
const hide = (sel, start, length = 0.3) => ({ [sel]: ["opacity:1", [start, start + length, "opacity:0", "line"]] });
const type = (sel, text, start, length, stay) => ({
  [`${sel}>span`]: ["clip-path:inset(0 100% 0 0)", [start, start + length, "clip-path:inset(0 0 0 0)", `steps(${text.length})`]],
  [`${sel}>i`]: ["opacity:0;translate:0 0", [start - 0.01, start, "opacity:1;translate:0 0", "now"], [start, start + length, "opacity:1;translate:100% 0", `steps(${text.length})`], ...(stay ? [] : [[start + length, start + length + 0.05, "opacity:0;translate:100% 0", "now"]])],
});

// ---- timeline to CSS ----
export function compile(name, { length, poster, tracks }) {
  let css = "", n = 0;
  for (const [sel, [first, ...steps]] of Object.entries(tracks)) {
    const id = `${name}-${(n++).toString(36)}`;
    const points = [[0, first, "line"]];
    let state = first, still = first;
    for (const [start, end, next, how = "out"] of steps) {
      const last = points[points.length - 1];
      if (start > last[0]) points.push([start, state, ease[how] || how]);
      else last[2] = ease[how] || how;
      points.push([end, next, "line"]);
      state = next;
      if (end <= poster) still = next;
    }
    if (state !== first) points.push([length - 0.45, state, ease.move], [length, first, "line"]);
    else points.push([length, first, "line"]);
    const frames = points.map(([time, decl, how]) => `${+((time / length) * 100).toFixed(2)}%{${decl}${how === "line" || how === "linear" ? "" : `;animation-timing-function:${how}`}}`).join("");
    const target = sel.split(",").map((s) => `.m-${name} ${s.trim()}`);
    css += `${target.join(",")}{${still}}@keyframes ${id}{${frames}}${target.map((s) => `.on ${s}`).join(",")}{animation:${id} ${length}s linear infinite paused}`;
  }
  return css;
}

const all = (...tracks) => Object.assign({}, ...tracks);
const flyer = (cls, body) => `<div class="fly ${cls}"><div>${body}</div></div>`;
const qr = "M0 0h7v1h-7zM10 0h3v1h-3zM16 0h1v1h-1zM18 0h7v1h-7zM0 1h1v1h-1zM6 1h1v1h-1zM11 1h3v1h-3zM15 1h2v1h-2zM18 1h1v1h-1zM24 1h1v1h-1zM0 2h1v1h-1zM2 2h3v1h-3zM6 2h1v1h-1zM8 2h2v1h-2zM14 2h1v1h-1zM18 2h1v1h-1zM20 2h3v1h-3zM24 2h1v1h-1zM0 3h1v1h-1zM2 3h3v1h-3zM6 3h1v1h-1zM8 3h1v1h-1zM11 3h2v1h-2zM15 3h1v1h-1zM18 3h1v1h-1zM20 3h3v1h-3zM24 3h1v1h-1zM0 4h1v1h-1zM2 4h3v1h-3zM6 4h1v1h-1zM8 4h2v1h-2zM11 4h1v1h-1zM13 4h1v1h-1zM16 4h1v1h-1zM18 4h1v1h-1zM20 4h3v1h-3zM24 4h1v1h-1zM0 5h1v1h-1zM6 5h1v1h-1zM8 5h8v1h-8zM18 5h1v1h-1zM24 5h1v1h-1zM0 6h7v1h-7zM8 6h1v1h-1zM10 6h1v1h-1zM12 6h1v1h-1zM14 6h1v1h-1zM16 6h1v1h-1zM18 6h7v1h-7zM8 7h1v1h-1zM10 7h2v1h-2zM13 7h1v1h-1zM16 7h1v1h-1zM0 8h1v1h-1zM2 8h5v1h-5zM9 8h1v1h-1zM11 8h2v1h-2zM14 8h1v1h-1zM18 8h5v1h-5zM1 9h4v1h-4zM7 9h2v1h-2zM10 9h1v1h-1zM17 9h1v1h-1zM19 9h1v1h-1zM23 9h1v1h-1zM2 10h1v1h-1zM6 10h2v1h-2zM9 10h4v1h-4zM15 10h1v1h-1zM17 10h5v1h-5zM23 10h2v1h-2zM0 11h3v1h-3zM4 11h1v1h-1zM7 11h3v1h-3zM12 11h1v1h-1zM14 11h2v1h-2zM18 11h1v1h-1zM24 11h1v1h-1zM0 12h1v1h-1zM2 12h2v1h-2zM6 12h1v1h-1zM8 12h1v1h-1zM10 12h2v1h-2zM15 12h6v1h-6zM22 12h3v1h-3zM0 13h1v1h-1zM7 13h4v1h-4zM12 13h3v1h-3zM16 13h1v1h-1zM19 13h1v1h-1zM21 13h1v1h-1zM23 13h1v1h-1zM0 14h1v1h-1zM2 14h1v1h-1zM5 14h2v1h-2zM9 14h2v1h-2zM13 14h4v1h-4zM18 14h4v1h-4zM23 14h2v1h-2zM0 15h1v1h-1zM2 15h1v1h-1zM5 15h1v1h-1zM7 15h4v1h-4zM12 15h2v1h-2zM16 15h5v1h-5zM24 15h1v1h-1zM0 16h1v1h-1zM3 16h1v1h-1zM5 16h2v1h-2zM9 16h1v1h-1zM12 16h1v1h-1zM14 16h1v1h-1zM16 16h5v1h-5zM22 16h1v1h-1zM8 17h1v1h-1zM15 17h2v1h-2zM20 17h2v1h-2zM0 18h7v1h-7zM9 18h4v1h-4zM16 18h1v1h-1zM18 18h1v1h-1zM20 18h1v1h-1zM22 18h3v1h-3zM0 19h1v1h-1zM6 19h1v1h-1zM8 19h1v1h-1zM11 19h1v1h-1zM14 19h1v1h-1zM16 19h1v1h-1zM20 19h2v1h-2zM0 20h1v1h-1zM2 20h3v1h-3zM6 20h1v1h-1zM8 20h1v1h-1zM10 20h2v1h-2zM15 20h6v1h-6zM22 20h1v1h-1zM24 20h1v1h-1zM0 21h1v1h-1zM2 21h3v1h-3zM6 21h1v1h-1zM8 21h3v1h-3zM12 21h4v1h-4zM17 21h2v1h-2zM20 21h5v1h-5zM0 22h1v1h-1zM2 22h3v1h-3zM6 22h1v1h-1zM8 22h1v1h-1zM13 22h5v1h-5zM21 22h2v1h-2zM24 22h1v1h-1zM0 23h1v1h-1zM6 23h1v1h-1zM12 23h2v1h-2zM15 23h7v1h-7zM24 23h1v1h-1zM0 24h7v1h-7zM8 24h2v1h-2zM12 24h1v1h-1zM14 24h1v1h-1zM18 24h7v1h-7z";
const code = `<svg class="qr" viewBox="0 0 25 25" shape-rendering="crispEdges"><path d="${qr}" fill="#07090c" stroke="none"/></svg>`;

// The page inside the phone scrolls to show its lower part.
const scroll = (start, by) => ({ ".pg": ["translate:0 0", [start, start + 0.7, `translate:0 ${-by}p`, "move"]] });

// ---- scenes ----
export function scenes(t) {
  const m = t.motion, ui = kit(t), { w, times, list, bar, btn, chip, ends, finger, pointer, typed, photo, phone, dots, pc, studio, win } = ui;
  const count = w.draft.join(" ").length;
  const device = (cls, name, state, on) => `<div class="kd pd ${cls}"><div class="nm"><i></i><span><b>${name}</b><br>${w.remembered}</span>${chip(state, on ? "ok1 grn" : "ok1 off")}</div><div class="inf">${ends(w.permissions, `<b>${w.full}</b>`)}${ends(w.session, '<b class="n">7:42</b>')}</div><div class="two">${btn(w.access)}${btn(w.disconnect, "bad")}</div></div>`;
  const inboxRow = (cls, kind, name, note, down, action) => `<div class="ir ${cls}"><span class="ft ${kind.toLowerCase()}">${kind}</span><span><b>${name}</b><br>${note}</span>${chip(down ? `↓ ${w.down}` : `↑ ${w.up}`, down ? "" : "blu")}${btn(action)}</div>`;
  const widget = (name, body, cls) => `<div class="${cls}"><small>${name}</small>${body}</div>`;
  const pair = (name, color, a, b) => `<div class="mk" style="--c:${color}"><span class="nm"><i></i><b>${name}</b></span>${bar("", a)}${bar("dimd", b)}</div>`;

  return {
    connect: {
      label: m.connect, length: 11, poster: 9,
      html: pc(studio("device", w.devices, "", `<div class="dvs"><div>${device("new", "iPhone", w.connected, true)}${device("old", "Pixel 9", w.offline)}</div><div class="kd qrc"><div class="en"><b class="t2">${w.pair}</b>${chip("01:30", "n")}</div><span>${w.accessFor}</span><div class="sg"><span class="on1">${w.full}</span><span>${w.filesOnly}</span></div><div class="qrb">${code}</div><ol>${list(w.how, (s) => `<li>${s}</li>`)}</ol>${btn(w.newCode)}</div></div>`))
        + phone("board", ui.clock() + ui.weather + ui.pomodoro() + ui.usage, `${dots(2)}<div class="cam"><div class="see"><div>${w.pair}<div class="qrb">${code}<svg class="frame" viewBox="0 0 132 132" ><path d="M4 36V24A20 20 0 0 1 24 4H36M96 4h12a20 20 0 0 1 20 20v12M128 96v12a20 20 0 0 1-20 20H96M36 128H24a20 20 0 0 1-20-20V96"/></svg></div></div></div><span class="link">${icon("logo", 18)}${w.openLink}</span><i class="sht"></i></div>${finger("f1", 207, 632)}`),
      tracks: {
        ".ph": ["opacity:0;scale:.9", [0.3, 0.9, "opacity:1;scale:1"]],
        ".see": ["scale:.86;rotate:-5deg", [1, 2, "scale:1;rotate:0deg", "move"]],
        ".frame": ["opacity:0;scale:1.35", [1.7, 2.2, "opacity:1;scale:1"]],
        ".link": ["opacity:0;scale:.7", [2.4, 2.75, "opacity:1;scale:1"]],
        ...tap(".f1", 3.5),
        ".cam": ["opacity:1", [3.8, 4.05, "opacity:0", "line"]],
        ".ui>.pg": ["translate:0 40p", [3.8, 4.3, "translate:0 0"]],
        ...all(...["b1", "b2", "b3", "b4", "b5", "b6"].map((b, i) => ({ [`.${b} i`]: ["scale:0 1", [4.2 + i * 0.08, 5.2 + i * 0.08, `scale:${[0.62, 0.46, 0.78, 0.59, 0.37, 0.28][i]} 1`]] }))),
        ...pop(".new", 4.6, 0.92),
        ".old": ["translate:0 -176p", [4.4, 4.9, "translate:0 0"]],
      },
    },

    calendar: {
      label: t.calendar.alt, length: 9, poster: 7,
      html: pc(`${ui.sheet}<div class="wd web"><div class="wt"><span class="tab1"><i></i>${w.meeting}</span>${icon("window", 20)}</div><div class="url"><span>meet.google.com</span></div><div class="meet"><div class="faces">${list(w.people, (name, i) => `<div class="face a${i}"><i>${name[0]}</i><span>${name}</span></div>`)}</div><div class="call"><i>${icon("mic", 18)}</i><i>${icon("video", 18)}</i><i>${icon("screen", 18)}</i><i class="leave"></i></div></div></div>`, "", t.lang === "vi" ? "13:25" : "18:25")
        + phone("board", ui.month + ui.nextMeeting + ui.agenda + ui.countdown, dots(1) + finger("f1", 326, w.lunar ? 434 : 419), w.lunar ? "13:25" : "18:25")
        + flyer("j", `<span class="tile">${icon("video", 24)}</span>`),
      tracks: {
        ...tap(".f1", 1.3), ...press(".opn", 1.3), ...hop(".j", 1.5, 214, -20),
        ".web": ["opacity:0;scale:.4", [2.25, 2.7, "opacity:1;scale:1"]],
        ...pop(".a0", 2.8), ...pop(".a1", 2.95), ...pop(".a2", 3.1), ...pop(".a3", 3.25),
        ".a0": ["opacity:0;scale:.6;outline-color:#7dd3fc00", [2.8, 3.18, "opacity:1;scale:1;outline-color:#7dd3fc00"], [4, 4.2, "opacity:1;scale:1;outline-color:#7dd3fcff"], [5.3, 5.5, "opacity:1;scale:1;outline-color:#7dd3fc00"]],
        ".a2": ["opacity:0;scale:.6;outline-color:#7dd3fc00", [3.1, 3.48, "opacity:1;scale:1;outline-color:#7dd3fc00"], [5.6, 5.8, "opacity:1;scale:1;outline-color:#7dd3fcff"], [7.4, 7.6, "opacity:1;scale:1;outline-color:#7dd3fc00"]],
      },
    },

    market: {
      label: t.market.alt, length: 11, poster: 6.2,
      html: pc(studio("sources", w.data, "", ui.marketTable))
        + phone("board", ui.market, `${dots(0)}${ui.coinSheet}${finger("f1", 100, 228)}${finger("f2", 112, 794)}${finger("f3", 380, 312)}`)
        + flyer("j", `<span class="tile">${icon("up", 22)}</span>`),
      tracks: {
        ...tap(".f1", 1.1),
        ".mdl": ["opacity:0", [1.3, 1.6, "opacity:1", "line"], [8.1, 8.4, "opacity:0", "line"]],
        ".sht1": ["translate:0 102%", [1.3, 1.8, "translate:0 0"], [8.1, 8.5, "translate:0 102%", "down"]],
        ".li1": ["stroke-dasharray:100;stroke-dashoffset:100", [1.8, 3.4, "stroke-dasharray:100;stroke-dashoffset:0", "move"]],
        ".ar1": ["opacity:0", [3, 3.6, "opacity:.14", "line"]],
        ...tap(".f2", 4.4), ...press(".top1", 4.4), ...hop(".j", 4.6, 262, -205, 40),
        ".k1,.x1": ["translate:0 0", [5.4, 5.8, "translate:0 -100%"]], ".k0,.x0": ["translate:0 0", [5.4, 5.8, "translate:0 100%"]],
        ".x1": ["translate:0 0;background-color:#7dd3fc00", [5.4, 5.8, "translate:0 -100%;background-color:#7dd3fc24"], [6.8, 7.4, "translate:0 -100%;background-color:#7dd3fc00"]],
        ...tap(".f3", 8),
      },
    },

    scan: {
      label: t.send.scanAlt, length: 14, poster: 12,
      html: pc(`${studio("inbox", w.inbox, "", `<div class="dz">${icon("tray", 24, "ac")}<span><b>${w.drop}</b><br>${w.sendTo}</span>${btn(w.choose, "pri")}</div><div class="kd lst"><div class="flt">${list(w.filters, (s) => btn(s))}</div><div class="irs">${inboxRow("r0", "PDF", w.pdf, "318 KiB · iPhone", false, w.open)}${inboxRow("r1", "IMG", w.shots[0][0], `${w.shots[0][1]} · iPhone`, false, w.folder)}${inboxRow("r2", "IMG", w.shots[1][0], `${w.shots[1][1]} · iPhone`, false, w.folder)}</div></div>`)}${win("pdfw", w.pdf, "#c2343a", `<div class="tb2"><span>1 / 1</span><i></i><span>100%</span></div><div class="dk1"><div class="pap">${ui.paper}<i class="mark"></i></div></div>`)}${pointer}`)
        + phone("ocr", ui.viewer + ui.scanned, finger("f1", 207, 403) + finger("f2", 299, 764))
        + flyer("j", '<span class="tile pdf1">PDF</span>'),
      tracks: {
        ".vw>.pap": ["rotate:-8deg;scale:.9", [2, 2.7, "rotate:0deg;scale:1", "move"]],
        ".vw>.pap .edg": ["opacity:0;scale:1.12", [0.6, 1.1, "opacity:1;scale:1"], [2.8, 3, "opacity:0;scale:1"]],
        ...tap(".f1", 1.5), ...press(".vw .sht", 1.5),
        ".fls": ["opacity:0", [1.6, 1.68, "opacity:.9", "line"], [1.7, 2, "opacity:0", "line"]],
        ".c0": ["opacity:1", [1.6, 1.8, "opacity:0"]], ".c1,.c2": ["opacity:0", [1.8, 2.1, "opacity:1"]],
        ...pop(".thb", 2.5, 0.4),
        ".z0": ["color:#9aa2ad", [2, 2.1, "color:#6ee7b7"]], ".z0 .ck": ["width:0p;opacity:0", [2, 2.2, "width:14p;opacity:1"]],
        ".z1": ["color:#9aa2ad", [2.7, 2.8, "color:#6ee7b7"]], ".z1 .ck": ["width:0p;opacity:0", [2.7, 2.9, "width:14p;opacity:1"]],
        ".z2": ["color:#9aa2ad", [5, 5.1, "color:#6ee7b7"]], ".z2 .ck": ["width:0p;opacity:0", [5, 5.2, "width:14p;opacity:1"]],
        ...scroll(3, 72),
        ...all(...[0, 1, 2, 3, 4].map((i) => ({ [`.y${i}`]: ["clip-path:inset(0 100% 0 0)", [3.7 + i * 0.25, 4.05 + i * 0.25, "clip-path:inset(0 0 0 0)", "line"]] }))),
        ...tap(".f2", 6), ...press(".mkp", 6), ...hop(".j", 6.2, 110, -180, 40),
        ".r1,.r2": ["translate:0 -64p", [6.95, 7.3, "translate:0 0p"]], ".r0": ["opacity:0;translate:0 -40p", [6.95, 7.3, "opacity:1;translate:0 0p"]],
        ".pdfw": ["opacity:0;scale:.4", [8.3, 8.7, "opacity:1;scale:1"]],
        ".ptr": [at(300, 226), [7.4, 8.1, at(362, 142), "move"], [8.15, 8.25, `${at(362, 142)};scale:.86`], [8.3, 8.5, at(362, 142)], [8.8, 9.4, at(175, 125), "move"], [9.6, 10.6, at(298, 125), "move"]],
        ".mark": ["scale:0 1", [9.6, 10.6, "scale:1 1", "move"]],
      },
    },

    text: {
      label: t.send.textAlt, length: 9.8, poster: 8,
      html: pc(`${win("chat", w.chat, "#6b4fd0", `<div class="who"><i>${w.chatWith[0]}</i><b>${w.chatWith}</b></div><div class="talk">${list(w.asks, (s) => `<p>${s}</p>`)}</div><div class="field1"><span class="ph0">${w.chatField}</span><span class="yy">${list(w.draft, (s, i) => typed(`y${i}`, s))}</span><i class="car"></i></div>`)}`)
        + phone("text", ui.draft + ui.translate, finger("f1", 124, 385) + finger("f2", 207, 770))
        + flyer("j", `<span class="tile">${icon("send", 24)}</span>`),
      tracks: {
        ...tap(".f1", 0.7), ...press(".tkb", 0.7),
        ".tkb": ["scale:1;border-color:#262c35", [0.7, 0.82, "scale:.93;border-color:#262c35"], [0.84, 1.1, "scale:1;border-color:#395268"], [3.4, 3.5, "scale:1;border-color:#262c35"]],
        ".d1": ["opacity:1", [0.85, 0.95, "opacity:0", "now"], [3.35, 3.45, "opacity:1", "now"]],
        ".d2": ["opacity:0", [0.85, 0.95, "opacity:1", "now"], [3.35, 3.45, "opacity:0", "now"]],
        ...type(".q0t", w.draft[0], 1.1, 0.75), ...type(".q1t", w.draft[1], 1.9, 0.75), ...type(".q2t", w.draft[2], 2.7, 0.45),
        ".cht": ["--n:0", [1.1, 3.15, `--n:${count}`, "line"]],
        ...tap(".f2", 4.1), ...press(".snd", 4.1), ...hop(".j", 4.3, 265, -137, 40),
        ".ph0": ["opacity:1", [5.1, 5.12, "opacity:0"]],
        ".car": ["opacity:1", [1.4, 1.42, "opacity:0"], [2, 2.02, "opacity:1"], [2.6, 2.62, "opacity:0"], [3.2, 3.22, "opacity:1"], [3.8, 3.82, "opacity:0"], [4.4, 4.42, "opacity:1"], [5.1, 5.12, "opacity:0"]],
        ...type(".y0", w.draft[0], 5.15, 0.5), ...type(".y1", w.draft[1], 5.65, 0.5), ...type(".y2", w.draft[2], 6.15, 0.35, true),
      },
    },

    files: {
      label: t.send.filesAlt, length: 12.5, poster: 11,
      html: pc(studio("inbox", w.inbox, "", `<div class="dz">${icon("tray", 24, "ac")}<span><b>${w.drop}</b><br>${w.sendTo}</span>${btn(w.choose, "pri")}</div><div class="kd lst"><div class="flt">${list(w.filters, (s) => btn(s))}</div><div class="irs">${inboxRow("r9", "PDF", w.quote, "95 KiB · iPhone", true, w.resend)}${list([2, 1, 0], (i) => inboxRow(`r${i}`, "IMG", w.shots[i][0], `${w.shots[i][1]} · iPhone`, false, w.folder))}${inboxRow("r8", "PDF", w.notes, "318 KiB · iPhone", true, w.resend)}</div></div>`) + `<div class="held"><span class="tile pdf1">PDF</span><span>${w.quote}</span></div>${pointer}`, "", "10:16")
        + phone("files", ui.album + ui.queue, finger("f1", 321, 498), "10:16")
        + times(3, (i) => flyer(`j${i}`, photo(i))) + flyer("j5", '<span class="tile pdf1">PDF</span>'),
      tracks: {
        ...tap(".f1", 1), ...press(".upl", 1),
        ...all(...[0, 1, 2].map((i) => hop(`.j${i}`, 1.2 + i * 0.35, [231, 162, 92][i], 155, 44))),
        ".r0": ["opacity:0;translate:0 -256p", [2, 2.3, "opacity:1;translate:0 -192p"], [2.35, 2.6, "opacity:1;translate:0 -128p"], [2.7, 2.95, "opacity:1;translate:0 -64p"], [5.3, 5.6, "opacity:1;translate:0 0p"]],
        ".r1": ["opacity:0;translate:0 -192p", [2.35, 2.65, "opacity:1;translate:0 -128p"], [2.7, 2.95, "opacity:1;translate:0 -64p"], [5.3, 5.6, "opacity:1;translate:0 0p"]],
        ".r2": ["opacity:0;translate:0 -128p", [2.7, 3, "opacity:1;translate:0 -64p"], [5.3, 5.6, "opacity:1;translate:0 0p"]],
        ".r8": ["translate:0 -256p", [2, 2.3, "translate:0 -192p"], [2.35, 2.6, "translate:0 -128p"], [2.7, 2.95, "translate:0 -64p"], [5.3, 5.6, "translate:0 0p"]],
        ".e2 .o0": ["opacity:1", [2, 2.1, "opacity:0"]], ".e2 .o1": ["opacity:0", [2, 2.1, "opacity:1"]], ".e3 .o0": ["opacity:1", [2.4, 2.5, "opacity:0"]], ".e3 .o1": ["opacity:0", [2.4, 2.5, "opacity:1"]],
        ".r9": ["opacity:0;translate:0 -64p", [5.3, 5.6, "opacity:1;translate:0 0p"]],
        ".h0 i": ["scale:0 1", [1.3, 2, "scale:1 1", "line"]], ".h1 i": ["scale:0 1", [1.7, 2.4, "scale:1 1", "line"]],
        ".ptr": [at(330, 228), [3.4, 4, at(342, 192), "move"], [4.1, 5, at(256, 74), "move"]],
        ".held": [`opacity:0;${at(330, 178)}`, [3.9, 4.05, `opacity:1;${at(330, 178)}`], [4.1, 5, `opacity:1;${at(244, 56)}`, "move"], [5.05, 5.2, `opacity:0;${at(244, 56)}`]],
        ".dz": ["border-color:#2b4256;background-color:#0d131a", [4.6, 4.8, "border-color:#7dd3fc;background-color:#13202c"], [5.3, 5.6, "border-color:#2b4256;background-color:#0d131a"]],
        ...hop(".j5", 5.4, -391, 229, 40),
        ".old": ["translate:0 -45p", [6.1, 6.4, "translate:0 0p"]],
        ".fr.new": ["opacity:0;translate:0 -20p", [6.15, 6.5, "opacity:1;translate:0 0p"]],
      },
    },

    pad: {
      label: t.control.padAlt, length: 10.8, poster: 6.6,
      html: pc(`${win("play1", w.player, "#7a55d6", `<div class="now1"><div class="art">${icon("music", 40)}</div><div><b>${w.playlist}</b><span>${w.band}</span><div class="pp">${icon("play", 18, "pl")}${icon("pause", 18, "pa")}</div></div><div class="eq">${times(7, (i) => `<i class="v${i % 5}"></i>`)}</div></div><div class="trk">${list(w.tracks, (s, i) => `<div class="${i ? "" : "sel"}"><span class="n">${i + 1}</span><b>${s}</b><span class="n">${["3:32", "4:05", "2:48"][i]}</span></div>`)}</div>`)}<div class="vol">${icon("speaker", 18)}<span class="sl s2"><i></i><u></u></span><b class="n cnt"></b></div><i class="rip"></i>${pointer}`)
        + phone("control", ui.trackpad + ui.media + ui.quick, `${dots(3)}<i class="tap f0"></i>`),
      tracks: {
        ".f0": ["opacity:0;scale:1.6;translate:215p 290p", [0.9, 1.3, "opacity:1;scale:1;translate:215p 290p"], [1.4, 2.1, "opacity:1;scale:1;translate:250p 238p", "move"], [2.2, 2.9, "opacity:1;scale:1;translate:285p 196p", "move"], [3, 3.2, "opacity:0;scale:1.3;translate:285p 196p"], [3.3, 3.45, "opacity:1;scale:.85;translate:285p 196p"], [3.5, 3.8, "opacity:0;scale:1.5;translate:285p 196p"],
          [5, 5.01, "opacity:0;scale:1.5;translate:338p 600p", "now"], [5.1, 5.4, "opacity:1;scale:1;translate:338p 600p"], [5.5, 6.6, "opacity:1;scale:1;translate:272p 600p", "move"], [6.8, 7.6, "opacity:1;scale:1;translate:305p 600p", "move"], [7.8, 8.1, "opacity:0;scale:1.5;translate:305p 600p"]],
        ".ptr": [at(150, 226), [1.4, 2.1, at(180, 152), "move"], [2.2, 2.9, at(213, 82), "move"]],
        ".rip": [`opacity:0;scale:.3;${at(215, 84)}`, [3.4, 3.45, `opacity:1;scale:.3;${at(215, 84)}`], [3.45, 3.9, `opacity:0;scale:1.6;${at(215, 84)}`]],
        ".pl": ["opacity:1", [3.45, 3.5, "opacity:0", "now"]], ".pa": ["opacity:0", [3.45, 3.5, "opacity:1", "now"]],
        ".eq": ["opacity:.25", [3.45, 3.7, "opacity:1"]],
        ".s1 i": ["scale:.434 1", [3.5, 10.3, "scale:.47 1", "line"]], ".s1 u": ["left:43.4%", [3.5, 10.3, "left:47%", "line"]],
        ".s2 i": ["scale:.7 1", [5.5, 6.6, "scale:.3 1", "move"], [6.8, 7.6, "scale:.5 1", "move"]], ".s2 u": ["left:70%", [5.5, 6.6, "left:30%", "move"], [6.8, 7.6, "left:50%", "move"]],
        ".vol .cnt": ["--n:70", [5.5, 6.6, "--n:30", "move"], [6.8, 7.6, "--n:50", "move"]],
        ".vol": ["opacity:0;translate:0 40p", [5.3, 5.6, "opacity:1;translate:0 0p"], [8.8, 9.2, "opacity:0;translate:0 40p"]],
      },
    },

    screen: {
      label: t.control.screenAlt, length: 11, poster: 6.2,
      html: `<div class="pc"><div class="scr">${ui.desk}<div class="lvb"><i></i><b>${w.controlling}</b><span class="n">0:42</span><em>${w.stop}</em></div></div></div>`
        + `<div class="ph land"><div class="ui">${ui.screenPage}${finger("f1", 98, 66)}<i class="tap z1"></i><i class="tap z2"></i></div></div>`,
      tracks: {
        ...tap(".f1", 1.3),
        ".ptr": ["translate:300p 180p", [1.25, 1.4, "translate:80p 48p", "move"]],
        ".rip": ["opacity:0;scale:.3;translate:82p 50p", [1.35, 1.4, "opacity:1;scale:.3;translate:82p 50p"], [1.4, 1.8, "opacity:0;scale:1.6;translate:82p 50p"]],
        ".rows": ["opacity:1", [1.5, 1.7, "opacity:0", "line"]],
        ".ta": ["background-color:#d5eddf;color:#14532d", [1.5, 1.6, "background-color:#d5eddf00;color:#1f2937", "line"]],
        ".tc": ["background-color:#d5eddf00;color:#1f2937", [1.5, 1.6, "background-color:#d5eddf;color:#14532d", "line"]],
        // The bars start as the small chart under the table and grow into the whole sheet.
        ".cols": ["scale:1 .45", [1.6, 2.3, "scale:1 1"]],
        ".cols u,.cols s": ["opacity:0", [2.1, 2.4, "opacity:1"]],
        ".z1": ["opacity:0;translate:208p 228p", [4.3, 4.6, "opacity:1;translate:208p 228p"], [4.7, 5.7, "opacity:1;translate:133p 268p", "move"], [5.8, 6, "opacity:0;translate:133p 268p"], [8, 8.2, "opacity:1;translate:133p 268p"], [8.3, 9.1, "opacity:1;translate:208p 228p", "move"], [9.2, 9.4, "opacity:0;translate:208p 228p"]],
        ".z2": ["opacity:0;translate:251p 202p", [4.3, 4.6, "opacity:1;translate:251p 202p"], [4.7, 5.7, "opacity:1;translate:325p 162p", "move"], [5.8, 6, "opacity:0;translate:325p 162p"], [8, 8.2, "opacity:1;translate:325p 162p"], [8.3, 9.1, "opacity:1;translate:251p 202p", "move"], [9.2, 9.4, "opacity:0;translate:251p 202p"]],
        ".lens": ["scale:1", [4.7, 5.7, "scale:1.8", "move"], [8.3, 9.1, "scale:1", "move"]],
        ".zo": ["opacity:1", [5, 5.1, "opacity:0"], [8.8, 8.9, "opacity:1"]], ".zi": ["opacity:0", [5, 5.1, "opacity:1"], [8.8, 8.9, "opacity:0"]],
        ".u2": ["border-color:#262c35;background-color:#171b21", [5, 5.2, "border-color:#395268;background-color:#1a2330"], [8.8, 9, "border-color:#262c35;background-color:#171b21"]],
      },
    },

    shutdown: {
      label: t.control.shutdownAlt, length: 11.5, poster: 5.2,
      html: pc(`${win("term", w.console, "#2a303a", `<p>${w.consoleLines[0]}</p><p>${w.consoleLines[1]}</p><p><i class="cn1"></i> ${w.done}</p>`)}${win("note1", w.editor, "#d99a1c", list(w.editorLines, (s) => `<p>${s}</p>`))}<div class="lok"><b>22:05</b><span>${w.lockDate}</span>${icon("lock", 26)}</div>`)
        + phone("control", ui.trackpad + ui.media + ui.system, `${dots(3)}${ui.askOff}${finger("f1", 336, 0)}${finger("f2", 112, 824)}`)
        + flyer("j", `<span class="tile">${icon("lock", 22)}</span>`),
      tracks: {
        ...tap(".f1", 1.1), ...press(".s6", 1.1),
        ".mdl": ["opacity:0", [1.3, 1.6, "opacity:1", "line"], [6.3, 6.6, "opacity:0", "line"]],
        ".sht1": ["translate:0 102%", [1.3, 1.8, "translate:0 0"], [6.3, 6.7, "translate:0 102%", "down"]],
        ".or1 em": ["scale:1", [2.6, 2.85, "scale:1.14"], [2.9, 3.2, "scale:1"]],
        ".note1": ["outline-color:#fbbf2400", [2.6, 2.9, "outline-color:#fbbf24ff"], [5.4, 5.8, "outline-color:#fbbf2400"]],
        ".cn1": ["--n:840", [0, 7.2, "--n:884", "line"]],
        ...tap(".f2", 6.1), ...press(".lk1", 6.1), ...hop(".j", 6.4, 270, -222, 40),
        ".lok": ["translate:0 -101%", [7.2, 7.7, "translate:0 0"]],
      },
    },

    layout: {
      label: t.arrange.alt, length: 11.5, poster: 9.5,
      html: pc(`${studio("board", w.layout, btn(icon("up", 16) + w.apply, "pri apl"), `<div class="edt"><div class="kd lib"><b class="t1">${w.library}</b>${btn(w.find, "fnd")}${list(w.groups, ([name, items], g) => `<small>${name}</small>${list(items, (s) => `<span class="wi${g === 1 ? " src" : ""}"><u></u>${s}${g === 1 ? `<em class="n"><i class="e0">4×4</i><i class="e1">${w.added}</i></em>` : `<em class="n">${w.added}</em>`}</span>`)}`)}</div><div class="kd cnv"><div class="nm">${chip(w.mode, "n")}${chip(w.grid)}<i class="tog on2"></i>${w.snap}</div><div class="fak"><div>
${widget(w.groups[0][1][0], `<b class="n">22:05</b><span>${w.shortDate}</span>`, "w1")}${widget(w.weather, `<span><b class="n">29°</b> ${t.demo.place}</span>`, "w2")}${widget("Pomodoro", '<b class="n">25:00</b>', "w3")}<i class="drop"></i>${widget(t.demo.ai, pair("Claude", "#e5865c", 62, 46) + pair("Codex", "#3dd6a3", 78, 59) + pair("Antigravity", "#8ea8ff", 37, 28), "w4")}${widget(`${t.demo.computer} · DESKTOP-DEMO`, '<span class="n"><i>CPU 23%</i> <i>RAM 44%</i> <i>GPU 37%</i> <i>58°</i></span>', "w5")}${widget("VPS · web-prod", `<span>${w.online}</span><span class="n"><i>CPU 18%</i> <i>RAM 38%</i> <i>Disk 26%</i></span>`, "w6")}</div></div><p>${w.dragHint}</p></div></div>`)}<div class="wi drag"><u></u>${t.demo.ai}</div>${pointer}`)
        + `<div class="ph land"><div class="ui"><div class="bd"><div>${ui.clock()}${ui.weather}${ui.pomodoro()}</div><div class="slot1">${ui.usage}</div><div>${ui.computer()}${ui.vps()}</div></div></div></div>`
        + flyer("j", `<span class="tile">${icon("board", 24)}</span>`),
      tracks: {
        ".ptr": [at(300, 240), [0.5, 1.3, at(192, 196), "move"], [1.6, 2.7, at(392, 170), "move"], [3.7, 4.5, at(505, 44), "move"], [4.7, 4.8, `${at(505, 44)};scale:.86`], [4.85, 5.05, at(505, 44)]],
        ".drag": [`opacity:0;${at(149, 185)}`, [1.4, 1.55, `opacity:1;${at(149, 185)}`], [1.6, 2.7, `opacity:1;${at(349, 159)}`, "move"], [2.8, 2.95, `opacity:0;${at(349, 159)}`]],
        ".src": ["opacity:1", [1.4, 1.6, "opacity:.45"], [2.8, 3, "opacity:1"]],
        ".e0": ["opacity:1", [2.8, 2.85, "opacity:0", "now"]], ".e1": ["opacity:0", [2.8, 2.85, "opacity:1", "now"]],
        ".drop": ["opacity:0", [2.1, 2.4, "opacity:1"], [2.8, 3, "opacity:0"]],
        ".w4": ["opacity:0;scale:.85", [2.8, 3.2, "opacity:1;scale:1"]],
        ...press(".apl", 4.7), ...hop(".j", 5, -266, 375, 10),
        ".slot1>.kd": ["opacity:0;scale:.85", [5.8, 6.2, "opacity:1;scale:1"]],
        ...all(...["b1", "b2", "b3", "b4", "b5", "b6"].map((b, i) => ({ [`.${b} i`]: ["scale:0 1", [6 + i * 0.08, 7 + i * 0.08, `scale:${[0.62, 0.46, 0.78, 0.59, 0.37, 0.28][i]} 1`]] }))),
      },
    },

    alerts: {
      label: m.alertsAlt, length: 9.5, poster: 7.5,
      html: pc(`${studio("bell", w.alerts, btn(w.newRule, "pri"), `<div class="kd rls"><b class="t2">${w.rules}</b><div class="flt">${list(w.ruleTabs, (s, i) => btn(s, i ? "" : "act1"))}</div><div class="hr2">${list(w.head, (s) => `<small>${s}</small>`)}</div>${list(w.ruleList, ([name, limit, last], i) => `<div class="rl rl${i}"><i class="tog on2"></i><span><b>${name}</b><br>${limit}</span>${i ? `<span>${last}</span>` : `<span class="ls"><span class="l0">${last}</span><span class="l1">${w.justNow}</span></span>`}</div>`)}</div>`)}<div class="toast"><div class="nm">${icon("logo", 14, "lg")}StatHop${icon("close", 14)}</div><b>${w.ruleList[0][0]}</b><span>${w.measured}</span></div>`)
        + phone("board", ui.computer('<span class="n"><i class="gb"></i>/931G</span>', null) + ui.vps() + ui.clock() + ui.pomodoro() + ui.weather, dots(2)),
      tracks: {
        ".dc i": ["scale:.82 1", [0.8, 3.6, "scale:.904 1", "line"]],
        ".gb": ["--n:763", [0.8, 3.6, "--n:842", "line"]],
        ".rl0": ["background-color:#7dd3fc00", [3.7, 3.9, "background-color:#7dd3fc1f"], [5.6, 6.2, "background-color:#7dd3fc00"]],
        ".l0": ["opacity:1", [3.8, 3.9, "opacity:0"]], ".l1": ["opacity:0", [3.8, 4, "opacity:1"]],
        ".toast": ["opacity:0;translate:110% 0", [4, 4.5, "opacity:1;translate:0 0"]],
      },
    },

    // Three cards of the board under the live phone.
    glance: {
      length: 12, poster: 9.6,
      items: [
        ui.pomodoro(`<b class="mid n roll"><span class="strip">${times(12, (i) => `<i>${i ? `24:${60 - i}` : "25:00"}</i>`)}</span></b>`, icon("pause", 18)),
        `<div class="kd ai1">${ui.claude(true)}</div>`,
        ui.vps(list(["nginx", "docker", "postgres", "redis"], (s, i) => chip(s, `ok1${i ? "" : " ng"}`))),
      ].map((s) => `<div class="kk">${s}</div>`),
      tracks: {
        ".strip": ["translate:0 0", [0, 11, "translate:0 -91.667%", "steps(11)"]],
        ".b1 i": ["scale:.62 1;background-color:#e5865c", [0.8, 5.2, "scale:.2 1;background-color:#e5865c", "line"], [5.2, 5.4, "scale:.18 1;background-color:#fbbf24", "line"], [5.4, 6.4, "scale:.09 1;background-color:#fbbf24", "line"], [6.4, 6.6, "scale:.07 1;background-color:#f87171", "line"], [6.6, 7.2, "scale:.04 1;background-color:#f87171", "line"], [8.2, 8.8, "scale:1 1;background-color:#e5865c", "move"], [8.8, 11.4, "scale:.94 1;background-color:#e5865c", "line"]],
        ".cnt": ["--n:62", [0.8, 7.2, "--n:4", "line"], [8.2, 8.8, "--n:100", "move"], [8.8, 11.4, "--n:94", "line"]],
        ".li": ["stroke-dasharray:100;stroke-dashoffset:100", [0.4, 6.5, "stroke-dasharray:100;stroke-dashoffset:0", "line"]],
        ".ar": ["opacity:0", [5.6, 6.8, "opacity:.16", "line"]],
        ".ng": ["color:#c3c9d2;background-color:#1c2129;--dot:#4ade80", [6.3, 6.4, "color:#fecaca;background-color:#512627;--dot:#f87171"], [9.2, 9.5, "color:#c3c9d2;background-color:#1c2129;--dot:#4ade80"]],
      },
    },

    // Things cross from one half of the logo to the other, and nothing stands between them.
    halves: {
      length: 7, poster: 0,
      tracks: {
        ".h1": ["opacity:0;translate:0 0", [0.3, 0.6, "opacity:1;translate:0 0"], [0.7, 1.9, "opacity:1;translate:456px 86px", "move"], [2.1, 2.4, "opacity:0;translate:456px 86px"]],
        ".h2": ["opacity:0;translate:0 0", [1.9, 2.2, "opacity:1;translate:0 0"], [2.3, 3.5, "opacity:1;translate:456px 86px", "move"], [3.7, 4, "opacity:0;translate:456px 86px"]],
        ".h3": ["opacity:0;translate:0 0", [3.9, 4.2, "opacity:1;translate:0 0"], [4.3, 5.5, "opacity:1;translate:-456px -86px", "move"], [5.7, 6, "opacity:0;translate:-456px -86px"]],
      },
    },
  };
}
