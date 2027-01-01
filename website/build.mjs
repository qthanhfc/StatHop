// Builds the site into website/public. Needs Node 18 or later and no packages:
//   node website/build.mjs
import { createHash } from "node:crypto";
import { mkdirSync, readFileSync, readdirSync, rmSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { site, en, vi } from "./src/content.mjs";
import { body as proBody, pro } from "./src/pro.mjs";
import { compile, scenes } from "./src/scenes.mjs";
import { sprite } from "./src/ui.mjs";

const here = dirname(fileURLToPath(import.meta.url));
const src = join(here, "src");
const out = join(here, "public");
const releases = `${site.repo}/releases`;
const zip = `${releases}/download/${site.release.tag}/StatHop-${site.release.tag}-windows-x64.zip`;

const write = (path, data) => {
  const file = join(out, path);
  mkdirSync(dirname(file), { recursive: true });
  writeFileSync(file, data);
};

// Copy the fonts under a name that changes with their content, so browsers can keep them forever.
const assets = {};
for (const name of readdirSync(join(src, "fonts"))) {
  if (!name.endsWith(".woff2")) continue;
  const data = readFileSync(join(src, "fonts", name));
  const hash = createHash("sha256").update(data).digest("hex").slice(0, 8);
  assets[name] = `assets/${name.replace(/(\.\w+)$/, `.${hash}$1`)}`;
  write(assets[name], data);
}
for (const name of readdirSync(join(out, "assets"))) {
  if (!Object.values(assets).includes(`assets/${name}`)) rmSync(join(out, "assets", name));
}
// The screenshots of stathop.cc/pro, under names of the same kind.
const shots = {};
for (const name of readdirSync(join(src, "shots"))) {
  const data = readFileSync(join(src, "shots", name));
  shots[name.replace(".webp", "")] = `img/${name.replace(".webp", "")}.${createHash("sha256").update(data).digest("hex").slice(0, 8)}.webp`;
  write(shots[name.replace(".webp", "")], data);
}
for (const name of readdirSync(join(out, "img"))) if (!Object.values(shots).includes(`img/${name}`)) rmSync(join(out, "img", name));
for (const name of readdirSync(join(src, "static"))) write(name, readFileSync(join(src, "static", name)));

const plain = (html) => html.replace(/<[^>]+>/g, "");
const attr = (text) => plain(text).replace(/&/g, "&amp;").replace(/"/g, "&quot;");
const minify = (css) => css.replace(/\/\*[\s\S]*?\*\//g, "").replace(/\s+/g, " ").replace(/ ?([{};,]) ?/g, "$1").replace(/;}/g, "}").trim();
// In the scenes 14p is 14 pixels of the app and 14u is 14 units of the stage. See src/ui.css.
const units = (css) => css.replace(/(-?\d*\.?\d+)([pu])\b/g, "calc($1*var(--$2))");
const script = readFileSync(join(src, "app.js"), "utf8").replace(/^\s*\/\/.*$/gm, "").replace(/^\s+/gm, "").trim();
const early = `document.documentElement.classList.add("js",...(matchMedia("(prefers-reduced-motion: reduce)").matches?[]:["on","moving"]));if(navigator.share&&matchMedia("(pointer:coarse)").matches)document.documentElement.classList.add("can-share")`;

// Browsers that know these rules load the other language when the pointer reaches the button, so it opens at once.
const rules = JSON.stringify({ prerender: [{ where: { selector_matches: ".lang" }, eagerness: "moderate" }] });

const upper = "M490 300H1008Q1028 300 1019 319L919 474Q911 486 898 486H584Q566 486 551 505L451 663H327C262 663 237 607 258 565L390 356Q428 300 490 300Z";
const lower = "M626 588H942C994 588 1017 640 998 679L858 907Q828 952 774 952H254Q234 952 242 934L346 777Q353 766 366 766H674Q692 766 704 748L755 663H578Z";

// Drawn here because Windows has no flag emoji.
const flags = {
  vi: '<svg viewBox="0 0 45 30" aria-hidden="true"><path fill="#da251d" d="M0 0h45v30H0z"/><path fill="#ff0" d="m22.500 6 2.020 6.220h6.540l-5.290 3.840 2.020 6.220-5.290-3.840-5.290 3.840 2.020-6.220-5.290-3.840h6.540z"/></svg>',
  en: '<svg viewBox="0 0 45 30" aria-hidden="true"><clipPath id="jack"><path d="M22.500 15H45v15zv15H0zH0V0zV0h22.500z"/></clipPath><path fill="#012169" d="M0 0h45v30H0z"/><path stroke="#fff" stroke-width="6" d="m0 0 45 30M45 0 0 30"/><path stroke="#c8102e" stroke-width="4" clip-path="url(#jack)" d="m0 0 45 30M45 0 0 30"/><path stroke="#fff" stroke-width="10" d="M22.500 0v30M0 15h45"/><path stroke="#c8102e" stroke-width="6" d="M22.500 0v30M0 15h45"/></svg>',
};

function fonts(t, base) {
  const face = (family, file, weight, extra = "") =>
    `@font-face{font-family:${family};src:url(${base}${assets[file]}) format("woff2");font-weight:${weight};font-display:swap${extra}}`;
  return [
    face("Head", `saira-${t.lang}.woff2`, 700),
    face("Body", `bvp-400-${t.lang}.woff2`, 400),
    face("Body", `bvp-600-${t.lang}.woff2`, 600),
    face("App", `inter-${t.lang}.woff2`, "400 600"),
    face("Mono", "mono.woff2", "400 600"),
    // Local fonts sized like the real ones, so text does not jump when the fonts arrive.
    `@font-face{font-family:"Head Fallback";src:local("Arial Bold"),local("Arial");size-adjust:101.8%;ascent-override:111.5%;descent-override:43.1%;line-gap-override:0%}`,
    `@font-face{font-family:"Body Fallback";src:local("Arial");size-adjust:108%;ascent-override:92.6%;descent-override:24.5%;line-gap-override:0%}`,
  ].join("");
}

function board(t) {
  const c = t.demo;
  const ring = (id, name, value, unit, color, detail) =>
    `<div><div class="ring num" style="--c:var(--${color})"><svg viewBox="0 0 64 64"><circle cx="32" cy="32" r="28"/><circle id="r-${id}" cx="32" cy="32" r="28" pathLength="100" style="--v:${value}"/></svg><span id="g-${id}">${value}${unit}</span></div><b>${name}</b><span class="num">${detail}</span></div>`;
  const limit = (name, left, reset, color = "") =>
    `<div${color ? ` style="--c:var(--${color})"` : ""}><div class="row"><span>${name}</span><span>${c.left} <em>${left}%</em> · ${c.reset} ${reset}</span></div><span class="bar" style="--v:${left}"></span></div>`;
  const maker = (name, plan, color, today, a, b, session, week, requests) =>
    `<div class="maker" style="--c:${color}"><div class="row"><span class="name"><i></i><b class="t">${name}</b><span class="chip">${plan}</span></span><span>${c.today} <b class="num">${today}</b></span></div>${a}${b}<div class="row"><span>${c.session} <b class="num">${session}</b></span><span>${c.weekShort} <b class="num">${week}</b></span><span>${c.requests} <b class="num">${requests}</b></span></div></div>`;
  const r = c.resets;
  return `<figure class="stage" id="demo" data-nosnippet role="group" aria-label="${attr(c.label)}" data-periods="${c.periods.join("|")}" data-start="${c.start}" data-pause="${c.pause}"><div class="phone"><div class="board">
<div class="col">
<div class="card" aria-hidden="true"><div class="row"><span><span id="c-place">${c.place}</span> · <span id="c-zone">${c.zone}</span></span><span class="chip" id="c-period">${c.periods[0]}</span></div><div class="time num"><span id="c-time">10:08</span><small id="c-sec">:24</small></div><div><b class="t" id="c-weekday">${c.weekday}</b><div class="row"><span id="c-date">${c.date}</span></div></div><div><div class="row"><span>${c.day}</span><span class="num" id="c-day">42%</span></div><span class="bar" id="c-bar" style="--v:42"></span></div></div>
<div class="card" aria-hidden="true"><div class="row"><span class="sky num"><svg viewBox="0 0 24 24" fill="none" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path stroke="#fbbf24" d="M9 2.5v1.6M3.6 4.7l1.1 1.1M2 10h1.6M14.4 4.7l-1.1 1.1M5.4 12.4A4 4 0 1 1 12.7 8"/><path stroke="#c3c9d2" d="M9.5 20.5a4 4 0 1 1 .8-7.9 5 5 0 0 1 9.5 1.7 3.2 3.2 0 0 1-.8 6.2z"/></svg>29°</span><span class="sky-text"><b>${c.sky}</b><span class="num">${c.high} · ${c.low}</span></span></div><div class="row"><span>${c.humidity} <b>74%</b></span><span>${c.wind} <b>11 km/h</b></span><span>UV <b>6</b></span></div></div>
<div class="card"><div class="row" aria-hidden="true"><span>${c.pomodoro}</span><span class="num">0/4</span></div><div class="row"><div><div class="pomo num" id="p-time" role="timer">25:00</div><span>${c.focus}</span></div><button class="play" id="p-button" type="button" aria-label="${c.start}"><svg data-i="play" viewBox="0 0 24 24"><path d="M6 3.5v17l14-8.500z"/></svg><svg data-i="pause" viewBox="0 0 24 24"><path d="M5 3h5v18H5zM14 3h5v18h-5z"/></svg></button></div></div>
</div>
<div class="col" aria-hidden="true"><div class="card ai"><div class="row"><b class="t">${c.ai}</b><span>${c.updated} <span class="num" id="c-updated">10:08</span></span></div>
${maker("Claude", "Max 5×", "#e5865c", "184.2K", limit(c.five, 62, r[0]), limit(c.week, 46, r[1]), "73.68K", "2.14M", "312")}
${maker("Codex", "Plus", "#3dd6a3", "96.4K", limit(c.five, 78, r[2]), limit(c.week, 59, r[3]), "38.56K", "880K", "147")}
${maker("Antigravity", "Pro", "#8ea8ff", "–", limit(c.five, 37, r[4]), limit(c.week, 28, r[5], "amber"), "–", "–", "–")}
</div></div>
<div class="col" aria-hidden="true">
<div class="card"><div class="row"><span><b class="t">${c.computer}</b> &nbsp;DESKTOP-DEMO · Windows 11</span><span class="ok">${c.online}</span></div><div class="rings">${ring("cpu", "CPU", 23, "%", "blue", "4.2 GHz")}${ring("ram", "RAM", 44, "%", "purple", "14/32G")}${ring("gpu", "GPU", 37, "%", "green", "5/12G")}${ring("heat", c.temp, 58, "°", "amber", "CPU")}</div><div class="trio"><div><div class="row"><span>${c.drive}</span><span class="num">412/931G</span></div><span class="bar" style="--v:44"></span></div><div>${c.network}<br><span class="num"><span class="down">↓</span> <span id="n-down">3.4 MB/s</span><br><span class="up">↑</span> <span id="n-up">620 kB/s</span></span></div><div>${c.uptime}<br><span class="num">2d 04h</span></div></div></div>
<div class="card"><div class="row"><span><b class="t">VPS</b> &nbsp;web-prod · Ubuntu 24.04</span><span class="ok">${c.days}</span></div><div class="vps"><div><div class="row"><span>CPU · 4 vCPU</span><b class="num" style="color:var(--blue);font-size:calc(16*var(--u))">18%</b></div><svg viewBox="0 0 170 34" preserveAspectRatio="none"><path d="M0 24 15 23 32 25 50 21 65 19 80 20 97 22 112 17 127 19 145 21 170 19V34H0Z" fill="#7dd3fc" opacity=".16"/><path d="M0 24 15 23 32 25 50 21 65 19 80 20 97 22 112 17 127 19 145 21 170 19" fill="none" stroke="#7dd3fc" stroke-width="1.6"/></svg><span class="num" style="color:#9aa2ad">0.42 0.38 0.31</span></div><div class="stack"><div><div class="row"><span>RAM</span><span class="num">3/8 GB</span></div><span class="bar" style="--v:38;--c:var(--purple)"></span></div><div><div class="row"><span>${c.disk}</span><span class="num">42/160 GB</span></div><span class="bar" style="--v:26;--c:var(--green)"></span></div><div class="row"><span>Ping</span><span class="num">24ms</span></div></div></div><div class="chips">${["nginx", "docker", "postgres", "redis", "SSL"].map((s) => `<span class="chip ok">${s}</span>`).join("")}</div></div>
</div>
</div></div></figure>`;
}

function data(t) {
  const page = site.url + t.path;
  const app = `${site.url}/#app`;
  const publisher = `${site.url}/#publisher`;
  return {
    "@context": "https://schema.org",
    "@graph": [
      { "@type": "Organization", "@id": publisher, name: "StatHop", url: `${site.url}/`, logo: { "@type": "ImageObject", url: `${site.url}/icon-512.png`, width: 512, height: 512 }, sameAs: [site.repo] },
      { "@type": "WebSite", "@id": `${site.url}/#website`, name: "StatHop", url: `${site.url}/`, inLanguage: ["en", "vi"], publisher: { "@id": publisher } },
      {
        "@type": "WebPage", "@id": `${page}#page`, url: page, name: t.title, description: t.description, inLanguage: t.lang, dateModified: site.updated,
        isPartOf: { "@id": `${site.url}/#website` }, about: { "@id": app }, primaryImageOfPage: `${site.url}/og-${t.lang}.jpg`,
      },
      {
        "@type": "SoftwareApplication", "@id": app, name: "StatHop", alternateName: "SyncVoice", url: page, description: t.what.answer,
        applicationCategory: "UtilitiesApplication", operatingSystem: "Windows 10, Windows 11, macOS 13 or later, Linux", inLanguage: ["en", "vi"],
        isAccessibleForFree: true, offers: { "@type": "Offer", price: "0", priceCurrency: "USD" },
        license: `${site.repo}/blob/main/LICENSE`, downloadUrl: releases, sameAs: site.repo, publisher: { "@id": publisher },
        screenshot: `${site.url}/og-${t.lang}.jpg`,
        featureList: [...t.glance.items.map((i) => i[0]), t.calendar.h2, t.market.h2, t.send.scan[0], t.send.text[0], t.send.files[0], t.control.pad[0], t.control.screen[0], t.control.shutdown[0], t.arrange.alertsTitle],
      },
      { "@type": "FAQPage", "@id": `${page}#faq`, inLanguage: t.lang, isPartOf: { "@id": `${page}#page` }, mainEntity: [[t.what.h2, t.what.answer], ...t.faq.items].map(([q, a]) => ({ "@type": "Question", name: q, acceptedAnswer: { "@type": "Answer", text: plain(a) } })) },
    ],
  };
}

function page(t) {
  const base = t.path === "/" ? "" : "../";
  const other = t.lang === "en" ? "vi/" : "../";
  const canonical = site.url + t.path;
  const film = scenes(t);
  const read = (f) => readFileSync(join(src, f), "utf8");
  const css = fonts(t, base) + minify(read("style.css")) + units(minify(read("ui.css") + read("scenes.css")) + Object.entries(film).map(([name, s]) => compile(name, s)).join(""));
  const scene = (name) => `<figure class="scene" data-scene data-nosnippet><div class="set m-${name}" role="img" aria-label="${attr(film[name].label)}"><div class="rig">${film[name].html}</div></div><button class="hush" type="button" aria-label="${t.motion.pause}"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M7 4v16l13-8z"/></svg><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M5 4h5v16H5zM14 4h5v16h-5z"/></svg></button></figure>`;
  const mark = `<svg viewBox="238 298 786 656" aria-hidden="true" fill="currentColor"><path d="${upper}"/><path d="${lower}"/></svg>`;
  const get = `<a class="button get" data-get href="${zip}">${t.hero.download}</a>`;
  const block = ([title, text]) => `<h3>${title}</h3><p>${text}</p>`;
  return `<!DOCTYPE html>
<html lang="${t.lang}" data-pause="${t.motion.pause}" data-play="${t.motion.play}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>${t.title}</title>
<meta name="description" content="${attr(t.description)}">
<link rel="canonical" href="${canonical}">
<link rel="alternate" hreflang="en" href="${site.url}/">
<link rel="alternate" hreflang="vi" href="${site.url}/vi/">
<link rel="alternate" hreflang="x-default" href="${site.url}/">
<meta name="robots" content="index, follow, max-image-preview:large, max-snippet:-1">
<meta name="theme-color" content="#6fd0ff">
${["saira", "bvp-400", "bvp-600"].map((f) => `<link rel="preload" href="${base}${assets[`${f}-${t.lang}.woff2`]}" as="font" type="font/woff2" crossorigin>`).join("\n")}
<link rel="icon" href="${base}favicon.ico" sizes="48x48">
<link rel="icon" href="${base}favicon.svg" type="image/svg+xml">
<link rel="apple-touch-icon" href="${base}apple-touch-icon.png">
<meta property="og:type" content="website">
<meta property="og:site_name" content="StatHop">
<meta property="og:title" content="${attr(t.title)}">
<meta property="og:description" content="${attr(t.description)}">
<meta property="og:url" content="${canonical}">
<meta property="og:image" content="${site.url}/og-${t.lang}.jpg">
<meta property="og:image:width" content="1200">
<meta property="og:image:height" content="630">
<meta property="og:image:alt" content="${attr(t.demo.label)}">
<meta property="og:locale" content="${t.locale}">
<meta property="og:locale:alternate" content="${t.lang === "en" ? vi.locale : en.locale}">
<meta name="twitter:card" content="summary_large_image">
<style>${css}</style>
<script>${early}</script>
<script type="speculationrules">${rules}</script>
<script type="application/ld+json">${JSON.stringify(data(t)).replace(/</g, "\\u003c")}</script>
</head>
<body>
${sprite(Object.values(film).map((s) => s.html || (s.items || []).join("")).join(""))}
<a class="skip" href="#main">${t.skip}</a>
<div class="hero">
<header class="wrap top">
<a class="brand" href="./">${mark}StatHop</a>
<nav aria-label="${t.navLabel}"><ul>${t.nav.map(([href, name]) => `<li><a href="${href}">${name}</a></li>`).join("")}</ul></nav>
<a class="lang" href="${other}" hreflang="${t.other.code}" lang="${t.other.code}" aria-label="${t.lang.toUpperCase()}: ${t.other.aria}" title="${t.other.aria}">${flags[t.lang]}${t.lang.toUpperCase()}</a>
<a class="price-top" href="pro/#price">${t.hero.price}</a>
<a class="get-top" data-get href="${zip}">${t.hero.downloadShort}</a>
<a class="gh" href="${site.repo}"><b>GitHub</b><i><svg viewBox="0 0 24 24" aria-hidden="true"><path d="m12 2.500 2.900 6.200 6.800.800-5 4.600 1.300 6.700L12 17.500l-6 3.300 1.300-6.700-5-4.600 6.800-.800z"/></svg><span data-stars>${site.stars}</span><span class="sr"> ${t.hero.stars}</span></i></a>
</header>
<div class="wrap" id="main">
<div class="pitch">
<h1>${t.hero.h1}</h1>
<div class="offer">
<p class="lead">${t.hero.lead}</p>
<div>
<div class="actions"><button class="button share" id="share" type="button">${t.hero.share}</button>${get}</div>
<p class="needs">${t.hero.needs}<br>${t.hero.note}<span class="version" data-version>${site.release.tag}, ${site.release.mb} MB</span></p>
</div>
</div>
</div>
${board(t)}
</div>
</div>
<main>
<section class="wrap glance" id="features">
<p class="caption">${t.demo.caption}</p>
<h2>${t.glance.h2}</h2>
<ul class="m-glance" data-scene>${t.glance.items.map((item, i) => `<li><div aria-hidden="true" data-nosnippet>${film.glance.items[i]}</div>${block(item)}${i === 2 ? `<p class="note">${t.glance.note}</p>` : ""}</li>`).join("")}</ul>
</section>
<section class="wrap section split" id="what">
<div class="aside"><h2>${t.what.h2}</h2>${scene("connect")}</div>
<div><p class="answer">${t.what.answer}</p>
<dl class="facts">${t.what.facts.map(([k, v]) => `<div><dt>${k}</dt><dd>${v}</dd></div>`).join("")}</dl></div>
</section>
<div class="field desk">
<section class="wrap section duo" id="calendar">
<div><h2>${t.calendar.h2}</h2>${t.calendar.p.map((p) => `<p>${p}</p>`).join("")}</div>
${scene("calendar")}
</section>
<section class="wrap section duo" id="market">
<div><h2>${t.market.h2}</h2>${t.market.p.map((p) => `<p>${p}</p>`).join("")}</div>
${scene("market")}
</section>
<section class="wrap section" id="send">
<h2 class="head">${t.send.h2}</h2>
<div class="duo"><div class="block">${block(t.send.scan)}</div>${scene("scan")}</div>
<div class="pair">
<div class="block">${scene("text")}${block(t.send.text)}</div>
<div class="block">${scene("files")}${block(t.send.files)}</div>
</div>
</section>
<section class="wrap section" id="control">
<h2 class="head">${t.control.h2}</h2>
<div class="pair first">
<div class="block">${scene("pad")}${block(t.control.pad)}</div>
<div class="block">${scene("screen")}${block(t.control.screen)}</div>
</div>
<div class="duo later"><div class="block">${block(t.control.shutdown)}</div>${scene("shutdown")}</div>
</section>
<section class="wrap section" id="layout">
<h2 class="head">${t.arrange.h2}</h2>
<div class="pair first">
<div class="block">${scene("layout")}${block([t.arrange.layoutTitle, t.arrange.layout])}</div>
<div class="block">${scene("alerts")}${block([t.arrange.alertsTitle, t.arrange.alerts])}</div>
</div>
</section>
</div>
<section class="wrap section" id="install">
<h2 class="head">${t.install.h2}</h2>
<ol class="steps">${t.install.steps.map((s) => `<li>${block(s)}</li>`).join("")}</ol>
<div class="after">${get}<a href="${releases}">${t.install.mac}</a><a href="${site.repo}#readme">${t.install.guide}</a></div>
</section>
<section class="wrap section" id="platforms">
<h2 class="head">${t.platforms.h2}</h2>
<table><thead><tr><th scope="col">${t.platforms.feature}</th>${t.platforms.cols.map((c) => `<th scope="col">${c}</th>`).join("")}</tr></thead><tbody>${t.platforms.rows
    .map(([name, ...v]) => `<tr><th scope="row">${name}</th>${v.map((x) => (x ? `<td class="yes">${t.platforms.yes}</td>` : `<td class="no">${t.platforms.no}</td>`)).join("")}</tr>`)
    .join("")}</tbody></table>
<p class="note">${t.platforms.note}</p>
</section>
<section class="field privacy" id="privacy">
<div class="wrap split">
<div><h2>${t.privacy.h2}</h2>
<svg class="halves m-halves" data-scene viewBox="238 298 786 656" role="img" aria-label="${attr(t.privacy.diagram)}"><g fill="#6fd0ff"><path d="${upper}"/><path d="${lower}"/></g><text x="452" y="422">${t.privacy.top}</text><text x="346" y="888">${t.privacy.bottom}</text><path class="pass h1" d="M368 546h84l-48 74h-84z"/><path class="pass h2" d="M368 546h84l-48 74h-84z"/><path class="pass h3" d="M824 632h84l-48 74h-84z"/></svg></div>
<ul>${t.privacy.items.map((i) => `<li>${block(i)}</li>`).join("")}</ul>
</div>
</section>
<section class="wrap section split" id="faq">
<h2>${t.faq.h2}</h2>
<div>${t.faq.items.map(([q, a], i) => `<details${i ? "" : " open"}><summary><span>${q}</span></summary><p>${a}</p></details>`).join("")}</div>
</section>
<section class="field end">
<div class="wrap"><h2>${t.end.h2}</h2><p>${t.end.p}</p><div class="actions">${get}<a class="button plain" href="${site.repo}">${t.hero.source}</a></div></div>
</section>
</main>
<footer class="foot"><div class="wrap">
<nav aria-label="${t.footer.label}"><ul>${t.footer.links.map(([href, name]) => `<li><a href="${href}">${name}</a></li>`).join("")}</ul></nav>
<p>${t.footer.marks}</p>
</div></footer>
${up(t)}
<script>${script}</script>
</body>
</html>
`;
}

// The way back to the top. It waits below the first screen and then follows along,
// which needs no script.
const up = (t) => `<div class="up"><a href="#top" aria-label="${t.hero.up}" title="${t.hero.up}"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 19V5M5.500 11.500 12 5l6.500 6.500"/></svg></a></div>`;

// stathop.cc/pro. It has the header, the colors and the footer of the home page, and no script.
function proPage(t) {
  const p = pro[t.lang];
  const picture = (name, alt, now) => {
    const wide = name.endsWith("-wide"), [w, h] = wide ? [1400, 647] : [640, 1385];
    return `<figure class="device${wide ? " lying" : ""}"><img src="${base}${shots[`${t.lang}-${name}`]}" width="${w}" height="${h}" alt="${attr(alt)}"${now ? ' fetchpriority="high"' : ' loading="lazy" decoding="async"'}></figure>`;
  };
  const base = t.lang === "en" ? "../" : "../../", home = "../";
  const buy = `<a class="button plain" href="${attr(p.buyLink)}">${p.buy}</a>`;
  const other = t.lang === "en" ? "../vi/pro/" : "../../pro/", canonical = site.url + p.path;
  const css = fonts(t, base) + minify(readFileSync(join(src, "style.css"), "utf8") + readFileSync(join(src, "pro.css"), "utf8"));
  const mark = `<svg viewBox="238 298 786 656" aria-hidden="true" fill="currentColor"><path d="${upper}"/><path d="${lower}"/></svg>`;
  const get = `<a class="button get" href="${releases}/latest">${t.hero.download}</a>`;
  const block = ([title, text]) => `<h3>${title}</h3><p>${text}</p>`;
  const graph = {
    "@context": "https://schema.org",
    "@graph": [
      { "@type": "WebPage", "@id": `${canonical}#page`, url: canonical, name: p.title, description: p.description, inLanguage: t.lang, dateModified: site.updated, isPartOf: { "@id": `${site.url}/#website` } },
      {
        "@type": "SoftwareApplication", "@id": `${canonical}#app`, name: "StatHop Pro", url: canonical, description: p.description, applicationCategory: "UtilitiesApplication", operatingSystem: "Windows 10, Windows 11, macOS 13 or later, Linux", inLanguage: ["en", "vi"],
        offers: [{ "@type": "Offer", price: "19.90", priceCurrency: "USD", url: "https://pay.stathop.cc/" }, { "@type": "Offer", price: "499000", priceCurrency: "VND", url: "https://pay.stathop.cc/" }],
        featureList: [...p.only.items.map((i) => i.h3), ...p.all.groups.map((g) => g[0])],
      },
      { "@type": "FAQPage", "@id": `${canonical}#faq`, inLanguage: t.lang, mainEntity: p.faq.items.map(([q, a]) => ({ "@type": "Question", name: q, acceptedAnswer: { "@type": "Answer", text: plain(a) } })) },
    ],
  };
  return `<!DOCTYPE html>
<html lang="${t.lang}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>${p.title}</title>
<meta name="description" content="${attr(p.description)}">
<link rel="canonical" href="${canonical}">
<link rel="alternate" hreflang="en" href="${site.url}${pro.en.path}">
<link rel="alternate" hreflang="vi" href="${site.url}${pro.vi.path}">
<link rel="alternate" hreflang="x-default" href="${site.url}${pro.en.path}">
<meta name="robots" content="index, follow, max-image-preview:large, max-snippet:-1">
<meta name="theme-color" content="#6fd0ff">
${["saira", "bvp-400", "bvp-600"].map((f) => `<link rel="preload" href="${base}${assets[`${f}-${t.lang}.woff2`]}" as="font" type="font/woff2" crossorigin>`).join("\n")}
<link rel="icon" href="${base}favicon.ico" sizes="48x48">
<link rel="icon" href="${base}favicon.svg" type="image/svg+xml">
<link rel="apple-touch-icon" href="${base}apple-touch-icon.png">
<meta property="og:type" content="website">
<meta property="og:site_name" content="StatHop">
<meta property="og:title" content="${attr(p.title)}">
<meta property="og:description" content="${attr(p.description)}">
<meta property="og:url" content="${canonical}">
<meta property="og:image" content="${site.url}/og-${t.lang}.jpg">
<meta property="og:locale" content="${t.locale}">
<meta name="twitter:card" content="summary_large_image">
<style>${css}</style>
<script type="application/ld+json">${JSON.stringify(graph).replace(/</g, "\\u003c")}</script>
</head>
<body>
<a class="skip" href="#main">${t.skip}</a>
<div class="hero">
<header class="wrap top">
<a class="brand" href="${home}" aria-label="${p.home}">${mark}StatHop</a>
<nav aria-label="${t.navLabel}"><ul>${p.nav.map(([href, name]) => `<li><a href="${href}">${name}</a></li>`).join("")}</ul></nav>
<a class="lang" href="${other}" hreflang="${t.other.code}" lang="${t.other.code}" aria-label="${t.lang.toUpperCase()}: ${t.other.aria}" title="${t.other.aria}">${flags[t.lang]}${t.lang.toUpperCase()}</a>
</header>
<div class="wrap offerings" id="main">
<div><h1>${p.h1}</h1><p class="lead">${p.lead}</p></div>
<div class="price" id="price"><p class="sum">${p.price}</p><p>${p.per}</p><ul>${p.points.map((x) => `<li>${x}</li>`).join("")}</ul><div class="actions"><a class="button" href="#start">${p.trial}</a>${buy}</div></div>
</div>
<div class="wrap show">${picture("screen-wide", p.screenAlt, true)}${picture("market", p.only.items[3].alt[0], true)}<p class="caption">${p.shots}</p></div>
</div>
${proBody(p, t, { get, block, picture, buy })}
<footer class="foot"><div class="wrap">
<nav aria-label="${t.footer.label}"><ul><li><a href="${home}">${p.home}</a></li>${t.footer.links.filter(([href]) => /^https/.test(href)).map(([href, name]) => `<li><a href="${href}">${name}</a></li>`).join("")}</ul></nav>
<p>${t.footer.marks}</p>
</div></footer>
${up(t)}
</body>
</html>
`;
}

// Keep "Wi-Fi" on one line everywhere, and Vietnamese compounds on one line in headings.
const compounds = /(điện thoại|máy tính|điều khiển|giấy tờ|cửa sổ|cuộc họp|làm việc|ngăn kéo|bàn phím|con trỏ|ba bước)/gi;
const polish = (html) => {
  const [head, body, tail = ""] = html.split(/(?<=<body>)|(?=<script>\(\(\))/);
  return head + body
    .replace(/<(h[123])>.*?<\/\1>/gs, (h) => h.replace(compounds, (w) => w.replace(" ", "\u00a0")))
    .replace(/Wi-Fi(?=[^<>]*<)/g, '<span class="nb">Wi-Fi</span>') + tail;
};
for (const t of [en, vi]) {
  write(join(t.path.slice(1), "index.html"), polish(page(t)));
  write(join(pro[t.lang].path.slice(1), "index.html"), polish(proPage(t)));
}

write("404.html", `<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>${en.notFound[0]} | StatHop</title><meta name="robots" content="noindex"><link rel="icon" href="/favicon.svg" type="image/svg+xml"><style>body{margin:0;min-height:100vh;display:grid;align-content:center;gap:40px;padding:8vw;box-sizing:border-box;background:#6fd0ff;color:#0c131f;font:400 1.125rem/1.6 system-ui,sans-serif}h1{margin:0 0 6px;font-size:clamp(1.8rem,5vw,3rem);line-height:1.15}p{margin:0 0 12px}a{color:inherit;font-weight:600}svg{width:96px}</style></head><body><svg viewBox="238 298 786 656" aria-hidden="true"><path d="${upper}"/><path d="${lower}"/></svg>${[en, vi]
  .map((t) => `<div lang="${t.lang}"><h1>${t.notFound[0]}</h1><p>${t.notFound[1]}</p><a href="${t.path}">${t.notFound[2]}</a></div>`)
  .join("")}</body></html>\n`);

const links = `<xhtml:link rel="alternate" hreflang="en" href="${site.url}/"/><xhtml:link rel="alternate" hreflang="vi" href="${site.url}/vi/"/><xhtml:link rel="alternate" hreflang="x-default" href="${site.url}/"/>`;
write("sitemap.xml", `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:xhtml="http://www.w3.org/1999/xhtml">
${[en, vi].map((t) => `<url><loc>${site.url}${t.path}</loc><lastmod>${site.updated}</lastmod>${links}</url>`).join("\n")}
${[en, vi].map((t) => `<url><loc>${site.url}${pro[t.lang].path}</loc><lastmod>${site.updated}</lastmod>${links.replaceAll(`href="${site.url}/vi/"`, `href="${site.url}${pro.vi.path}"`).replaceAll(`href="${site.url}/"`, `href="${site.url}${pro.en.path}"`)}</url>`).join("\n")}
</urlset>
`);

write("robots.txt", `# Every crawler may read this site, including the ones behind AI search and assistants.
User-agent: *
Allow: /

Sitemap: ${site.url}/sitemap.xml
`);

const mark = (html) => html.replace(/<b>(.*?)<\/b>/g, "**$1**");
write("llms.txt", `# StatHop

> ${en.what.answer}

${en.what.facts.map(([k, v]) => `- ${k}: ${v}`).join("\n")}

## Features

${[...en.glance.items, [en.calendar.h2, en.calendar.p.join(" ")], [en.market.h2, en.market.p.join(" ")], en.send.scan, en.send.text, en.send.files, en.control.pad, en.control.screen, en.control.shutdown, [en.arrange.h2, en.arrange.layout], [en.arrange.alertsTitle, en.arrange.alerts]].map(([k, v]) => `- **${k}.** ${mark(v)}`).join("\n")}

## Platform support

| ${[en.platforms.feature, ...en.platforms.cols].join(" | ")} |
| --- | --- | --- | --- |
${en.platforms.rows.map(([n, ...v]) => `| ${n} | ${v.map((x) => (x ? en.platforms.yes : en.platforms.no)).join(" | ")} |`).join("\n")}

${en.platforms.note}

## Install on Windows

${en.install.steps.map(([k, v], i) => `${i + 1}. **${k}.** ${mark(v)}`).join("\n")}

## Privacy

${en.privacy.items.map(([k, v]) => `- **${k}.** ${v}`).join("\n")}

## Questions

${en.faq.items.map(([q, a]) => `### ${q}\n\n${a}`).join("\n\n")}

## StatHop Pro

${pro.en.lead} ${pro.en.price} ${pro.en.per}. ${pro.en.points.join(". ")}.

## Links

- [StatHop Pro](${site.url}${pro.en.path}): price, trial and terms
- [Website](${site.url}/): English home page
- [Trang tiếng Việt](${site.url}/vi/): the same page in Vietnamese
- [Downloads](${releases}): Windows, macOS and Linux builds
- [User guide](${site.repo}#readme): full guide with screenshots
- [Source code](${site.repo}): MIT License
`);

// Read by Cloudflare (Workers and Pages) and Netlify. Other hosts ignore this file.
const hash = (code) => `'sha256-${createHash("sha256").update(code).digest("base64")}'`;
// Cloudflare adds its visitor counter (cloudflareinsights.com) to the page when Web Analytics is on, so the policy lets it run.
write("_headers", `/*
  Content-Security-Policy: default-src 'none'; script-src ${hash(early)} ${hash(script)} ${hash(rules)} https://static.cloudflareinsights.com; style-src 'unsafe-inline'; img-src 'self'; font-src 'self'; connect-src 'self' https://api.github.com https://cloudflareinsights.com https://quangthanh.cv; base-uri 'none'; form-action 'none'; frame-ancestors 'none'
  Permissions-Policy: camera=(), microphone=(), geolocation=()
  Referrer-Policy: strict-origin-when-cross-origin
  Strict-Transport-Security: max-age=31536000
  X-Content-Type-Options: nosniff

/assets/*
  Cache-Control: public, max-age=31536000, immutable
  Content-Type: font/woff2

/img/*
  Cache-Control: public, max-age=31536000, immutable

/llms.txt
  Content-Type: text/markdown; charset=utf-8
`);

console.log(`Built ${out}`);
