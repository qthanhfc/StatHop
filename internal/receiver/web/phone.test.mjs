import assert from "node:assert/strict";
import { File } from "node:buffer";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { runInNewContext } from "node:vm";
import { webcrypto } from "node:crypto";

const scripts = ["../../locale/language.js", "./vocabulary.js", "./cleanup.js", "./quickedit.js", "./quickedit-ui.js", "./vendor/js-sha256-0.11.1/sha256.js", "./images.js", "./scanner.js", "./inbox.js", "./trackpad.js", "./media.js", "./screen.js", "./phone-navigation.js", "./dashboard.js", "./calendar.js", "./market.js", "./screen-awake.js", "./remember-phone.js", "./phone-presentation.js", "./phone.js"]
  .map((path) => readFileSync(new URL(path, import.meta.url), "utf8")).join("\n");
const markup = readFileSync(new URL("./index.html", import.meta.url), "utf8").replace(/<!-- planned -->[\s\S]*?<!-- \/planned -->/g, "");
const token = "q".repeat(32);

function pairedStorage() {
  return new Map([["stathop-session", token]]);
}

function element() {
  const listeners = new Map();
  const descendants = new Map();
  return {
    value: "",
    maxLength: 2000,
    dataset: {},
    style: { setProperty(name, value) { this[name] = value; } },
    children: [],
    getAttribute(name) { return this[name] ?? null; },
    setAttribute(name, value) { this[name] = value; },
    removeAttribute(name) { delete this[name]; },
    toggleAttribute(name, force) {
      if (force) this.setAttribute(name, "");
      else this.removeAttribute(name);
    },
    querySelector(selector) {
      if (!descendants.has(selector)) descendants.set(selector, element());
      return descendants.get(selector);
    },
    querySelectorAll() { return []; },
    replaceChildren(...children) { this.children = children; },
    append(...children) { this.children.push(...children); },
    prepend(...children) { this.children.unshift(...children); },
    addEventListener(type, listener) {
      listeners.set(type, [...(listeners.get(type) ?? []), listener]);
    },
    showModal() { this.open = true; },
    close() { this.open = false; this.dispatch("close"); },
    dispatch(type, event = {}) {
      let result;
      for (const listener of listeners.get(type) ?? []) result = listener({ preventDefault() {}, stopPropagation() {}, ...event });
      return result;
    },
  };
}

function loadPhone(fetch, storage, preferences = new Map(), browser = {}) {
  const tags = [...markup.matchAll(/<([a-z][a-z0-9]*)\b([^>]*)>/g)];
  const elements = Object.fromEntries(
    tags.filter(([, , attrs]) => /\bid="/.test(attrs)).map(([, tag, attrs]) => {
      const id = attrs.match(/\bid="([^"]+)"/)[1];
      const node = element();
      node.tagName = tag.toUpperCase();
      node.type = attrs.match(/\btype="([^"]+)"/)?.[1] ?? "";
      node.hidden = /\bhidden\b/.test(attrs);
      node.open = /\bopen\b/.test(attrs);
      return [id, node];
    }),
  );
  const styles = new Map();
  const video = elements["screen-awake-video"];
  Object.assign(video, {
    paused: true,
    duration: 20,
    async play() {
      await browser.playAwakeVideo?.();
      this.paused = false;
    },
    pause() { this.paused = true; },
  });
  if (browser.showSpeechTools) {
    elements["cleanup-settings"].hidden = false;
    elements["quickedit-settings"].hidden = false;
  }
  const documentElement = { lang: "vi", dataset: {}, style: { setProperty: (key, value) => styles.set(key, value) } };
  const translated = tags.filter(([, , attrs]) => /\bdata-text="/.test(attrs)).map(([, , attrs]) => {
    const key = attrs.match(/\bdata-text="([^"]+)"/)[1];
    const label = elements[attrs.match(/\bid="([^"]+)"/)?.[1]] ?? element();
    label.dataset.text = key;
    return label;
  });
  const editLabels = [...markup.matchAll(/data-edit-text="([^"]+)"/g)].map(([, key]) => {
    const label = element();
    label.dataset.editText = key;
    return label;
  });
  const document = Object.assign(element(), {
    documentElement,
    querySelector: (selector) => elements[selector.slice(1)],
    querySelectorAll: (selector) => selector === "[data-text]" ? translated : selector === "[data-edit-text]" ? editLabels : [],
    createElement: element,
    createElementNS: (space, name) => Object.assign(element(), { tagName: name }),
    head: element(),
    hidden: browser.initiallyHidden ?? false,
    fullscreenEnabled: browser.pageFullscreen === true,
  });
  const viewport = Object.assign(element(), { height: 844, offsetTop: 0 });
  const window = Object.assign(element(), {
    innerHeight: 844, scrollY: 0, visualViewport: viewport,
    isSecureContext: browser.isSecureContext,
    SpeechRecognition: browser.SpeechRecognition,
    scrollTo(x, y) { this.scrollY = y; },
  });
  if (browser.viewportLandscape !== undefined) {
    window.matchMedia = query => ({ matches: query === "(orientation: landscape)" && browser.viewportLandscape });
  }
  const history = {
    entries: [null], index: 0,
    get state() { return this.entries[this.index]; },
    replaceState(value) { this.entries[this.index] = value; },
    pushState(value) { this.entries.splice(++this.index); this.entries.push(value); },
    back() { if (this.index) { this.index--; window.dispatch("popstate"); } },
  };
  const fullscreenCalls = [], orientationCalls = [];
  window.screen = { orientation: {
    type: browser.screenOrientation,
    async lock(value) {
      orientationCalls.push(value);
      if (browser.lockOrientation) await browser.lockOrientation(value);
      if (browser.orientationDenied) throw new Error("Orientation locking unsupported");
    },
    unlock() { orientationCalls.push("unlock"); },
  } };
  const pageFullscreenCalls = [];
  if (browser.pageFullscreen) documentElement.requestFullscreen = async options => {
    pageFullscreenCalls.push(options);
    if (browser.enterPageFullscreen) await browser.enterPageFullscreen();
    document.fullscreenElement = documentElement;
    document.dispatch("fullscreenchange");
  };
  if (browser.orientation !== undefined) window.orientation = browser.orientation;
  document.exitFullscreen = async () => {
    fullscreenCalls.push("exit");
    document.fullscreenElement = null;
    document.dispatch("fullscreenchange");
  };
  const enterNative = () => {
    document.fullscreenElement = elements["trackpad-area"];
    document.dispatch("fullscreenchange");
  };
  if (browser.fullscreen || browser.requestFullscreen) elements["trackpad-area"].requestFullscreen = async (options) => {
    fullscreenCalls.push(options);
    if (browser.requestFullscreen) await browser.requestFullscreen();
    if (browser.fullscreen === "denied") throw new Error("Fullscreen unsupported");
    enterNative();
  };
  elements.draft.setRangeText = function (text, from, to) { this.value = this.value.slice(0, from) + text + this.value.slice(to); };
  for (const node of Object.values(elements)) {
    node.focusCount = 0;
    node.focus = () => { node.focusCount++; document.activeElement = node; document.dispatch("focusin"); };
    node.blur = () => { document.activeElement = null; document.dispatch("focusout"); };
  }
  let checkConnection;
  const ready = runInNewContext(scripts, {
    document,
    window,
    location: { origin: browser.origin ?? "http://192.168.1.90:32145", hash: browser.hash ?? "", search: browser.search ?? "",
      replace(url) { browser.moved?.push(url); } },
    history,
    navigator: { userAgent: "", platform: "", maxTouchPoints: 0, ...browser },
    sessionStorage: {
      getItem: (key) => storage.get(key) ?? null,
      setItem: (key, value) => storage.set(key, value),
      removeItem: (key) => storage.delete(key),
    },
    localStorage: {
      // Most cases check the Vietnamese copy. savedLanguage null is a first visit.
      getItem: (key) => preferences.get(key) ??
        (key === "stathop-language" && browser.savedLanguage === undefined ? "vi" : null),
      setItem: (key, value) => preferences.set(key, value),
      removeItem: (key) => preferences.delete(key),
    },
    fetch: async (...args) => fetch(...args),
    getComputedStyle: () => ({ getPropertyValue: name => browser.css?.[name] ?? "" }),
    AbortController,
    FormData,
    Date: browser.Date ?? Date,
    URL,
    URLSearchParams,
    crypto: webcrypto,
    btoa,
    atob,
    nacl: browser.nacl,
    setTimeout: browser.setTimeout ?? (() => {}),
    clearTimeout() {},
    clearInterval() {},
    setInterval(callback) {
      checkConnection = callback;
      browser.setInterval?.(callback);
    },
  }, { filename: "phone.js" });
  return {
    ...elements,
    labels: Object.fromEntries(translated.map((label) => [label.dataset.text, label])),
    editLabels: Object.fromEntries(editLabels.map((label) => [label.dataset.editText, label])),
    documentElement,
    document, window, viewport, styles, history, fullscreenCalls, orientationCalls, pageFullscreenCalls,
    ready,
    checkConnection,
    type(text) {
      elements.draft.value = text;
      elements.draft.dispatch("input");
    },
  };
}

function response(data, status = 200) {
  return { status, json: async () => data };
}

test("acknowledges a visible inbox entry and full download separately", async () => {
  const polls = [], receipts = [];
  const file = { id: "file1", name: "offline.txt", size: 3, download: "/api/inbox/file1/download/grant" };
  let payload = "ab";
  const phone = loadPhone((path, options) => {
    if (path === file.download) return { ok: true, status: 200, blob: async () => new Blob([payload]) };
    if (path.endsWith("/receipt")) {
      receipts.push(JSON.parse(options.body));
      return response({}, 204);
    }
    if (path.startsWith("/api/inbox")) return new Promise(resolve => polls.push(resolve));
    return response({ name: "PC", device: "iPhone", next: 1, inbox: true, input: false });
  }, pairedStorage());
  await phone.ready;
  polls[0](response({ version: 1, files: [file] }));
  await settle();
  assert.deepEqual(receipts, [{ state: "visible", size: 0 }]);
  const link = phone["inbox-files"].children[0].children[2];
  await link.dispatch("click");
  assert.equal(receipts.length, 1);
  payload = "abc";
  await link.dispatch("click");
  assert.deepEqual(receipts[1], { state: "received", size: 3 });
  assert.match(phone["inbox-files"].children[0].children[2].href, /^blob:/);
  polls[1](response({ error: "pair_required" }, 401));
  await settle();
});

test("two prepared inbox downloads stay independent and can be discarded separately", async () => {
  const polls = [];
  const files = ["first", "second"].map((id) => ({
    id, name: id + ".txt", size: 3, download: "/api/inbox/" + id + "/download/grant",
  }));
  const requests = [];
  const phone = loadPhone((path, options) => {
    if (path.endsWith("/download/grant")) {
      requests.push(path);
      return { ok: true, status: 200, blob: async () => new Blob(["abc"]) };
    }
    if (path.endsWith("/receipt")) return response({}, 204);
    if (path.startsWith("/api/inbox")) return new Promise(resolve => polls.push(resolve));
    return response({ name: "PC", device: "iPhone", next: 1, inbox: true, input: false });
  }, pairedStorage());
  await phone.ready;
  polls[0](response({ version: 1, files }));
  await settle();
  const rows = () => phone["inbox-files"].children;
  await rows()[0].children[2].dispatch("click");
  const firstURL = rows()[0].children[2].href;
  await rows()[1].children[2].dispatch("click");
  const secondURL = rows()[1].children[2].href;
  assert.match(firstURL, /^blob:/);
  assert.match(secondURL, /^blob:/);
  assert.notEqual(firstURL, secondURL);
  assert.equal(rows()[0].children[2].href, firstURL);
  const info = rows()[0].children[1].children[0];
  info.children.find(child => child.className === "inbox-release").dispatch("click");
  assert.equal(rows()[0].children[2].href, files[0].download);
  assert.equal(rows()[1].children[2].href, secondURL);
  assert.equal(requests.length, 2);
  polls[1](response({ error: "pair_required" }, 401));
  await settle();
  assert.equal(rows().length, 0);
});

function session(next) {
  return response({ name: "PC", device: "iPhone (1)", next });
}

function imageSession(next = 1, chat = true) {
  return response({
    name: "PC", device: "iPhone", next: 1,
    images: { chat, folder: "Ảnh dự án", folderRevision: 4, maxBytes: 20 * 2 ** 20, formats: ["image/jpeg", "image/png"], next },
  });
}

function chooseTestImage(phone, type = "image/png", name = "ảnh.png") {
  phone["image-file"].files = [new File(["example"], name, { type })];
  phone["image-file"].dispatch("change");
}

function fullscreenPhone(browser = {}, intercept) {
  const mouseCalls = [];
  const phone = loadPhone(async (path, options) => {
    if (path === "/api/session") return response({ ...await imageSession().json(), trackpad: true });
    const body = JSON.parse(options.body);
    mouseCalls.push({ path, body });
    const custom = intercept?.(path, body);
    if (custom !== undefined) return custom;
    return response(path.endsWith("/start") ? { result: "active", next: 1, leaseMs: 2500 } :
      path.endsWith("/events") ? { result: "sent", next: body.sequence + 1 } : { result: "stopped" });
  }, pairedStorage(), new Map(), browser);
  return Object.assign(phone, { mouseCalls });
}

const settle = () => new Promise(setImmediate);

test("keeps the visible phone page awake by default and remembers turning it off", async () => {
  const locks = [], preferences = new Map();
  const browser = { wakeLock: { async request(type) {
    assert.equal(type, "screen");
    const lock = Object.assign(element(), { released: false, async release() {
      this.released = true;
      this.dispatch("release");
    } });
    locks.push(lock);
    return lock;
  } } };
  const connect = async () => session(1);
  const phone = loadPhone(connect, pairedStorage(), preferences, browser);
  await phone.ready;
  assert.equal(phone["screen-awake"].checked, true);
  assert.equal(locks.length, 1);
  assert.equal(phone["screen-awake-video"].src, undefined);
  phone.document.hidden = true;
  phone.document.dispatch("visibilitychange");
  assert.equal(locks[0].released, true);
  phone.document.hidden = false;
  phone.document.dispatch("visibilitychange");
  await settle();
  assert.equal(locks.length, 2);
  phone.window.dispatch("pagehide");
  assert.equal(locks[1].released, true);
  await phone.window.dispatch("pageshow", { persisted: true });
  assert.equal(locks.length, 3);
  phone["screen-awake"].checked = false;
  phone["screen-awake"].dispatch("change");
  assert.equal(locks[2].released, true);
  const reopened = loadPhone(connect, pairedStorage(), preferences, browser);
  await reopened.ready;
  assert.equal(reopened["screen-awake"].checked, false);
  assert.equal(locks.length, 3);
});

test("releases a screen lock granted after the page was turned off", async () => {
  let grant;
  const phone = loadPhone(async () => session(1), pairedStorage(), new Map(), {
    wakeLock: { request: () => new Promise(resolve => { grant = resolve; }) },
  });
  await phone.ready;
  phone["screen-awake"].checked = false;
  phone["screen-awake"].dispatch("change");
  let released = false;
  grant({ async release() { released = true; } });
  await settle();
  assert.equal(released, true);
});

test("dashboard and Control use one screen-awake preference and keep the same lock when switching", async () => {
  const locks = [], preferences = new Map();
  const phone = loadPhone(async path => path === "/api/session" ?
    response({ name: "PC", next: 1, dashboard: true, media: true }) : response({ next: 1 }),
  pairedStorage(), preferences, { wakeLock: { async request() {
    const lock = Object.assign(element(), { async release() { this.released = true; this.dispatch("release"); } });
    locks.push(lock);
    return lock;
  } } });
  await phone.ready;
  assert.equal(phone["phone-dashboard"].hidden, false);
  phone["db-host-title"].dispatch("click");
  phone["mode-control"].dispatch("click");
  assert.equal(phone["panel-media"].hidden, false);
  assert.equal(locks.length, 1);
  assert.equal(locks[0].released, undefined);
  phone["mode-dash"].dispatch("click");
  assert.equal(phone["phone-dashboard"].hidden, false);
  phone["screen-awake"].checked = false;
  phone["screen-awake"].dispatch("change");
  assert.equal(locks[0].released, true);
  assert.equal(preferences.get("stathop-screen-awake"), "off");
});

test("a tap between the board's cards changes nothing", async () => {
  const phone = loadPhone(async (path) => path === "/api/dashboard" ? response({}) :
    response({ name: "PC", device: "iPhone", next: 1, dashboard: true }), pairedStorage());
  await phone.ready;
  const before = JSON.stringify(phone.documentElement.dataset);
  const target = phone["phone-dashboard"];
  phone.document.dispatch("pointerdown", { isPrimary: true, target });
  phone.document.dispatch("click", { target, isTrusted: true });
  target.dispatch("click", { target, detail: 1 });
  assert.equal(JSON.stringify(phone.documentElement.dataset), before);
  assert.doesNotMatch(markup, /db-background/);
});

test("dashboard uses the PC weather region for the clock without requesting phone geolocation", async () => {
  class PhoneDate extends Date { static now() { return Date.parse("2026-07-01T02:30:00Z"); } }
  const preferences = new Map();
  let requested = 0;
  let location;
  const browser = {
    Date: PhoneDate,
    isSecureContext: true,
    geolocation: { getCurrentPosition() {
      requested++;
    } },
  };
  const connect = async (path) => path === "/api/dashboard" ? response({ location }) :
    response({ name: "PC", device: "iPhone", next: 1, dashboard: true });
  const phone = loadPhone(connect, pairedStorage(), preferences, browser);
  await phone.ready;
  await settle();
  assert.equal(phone["db-location"], undefined);
  assert.equal(requested, 0);
  assert.equal(phone["db-clock-location"].textContent, "Hà Nội · GMT+7");
  assert.equal(phone["db-clock"].textContent, "09:30");

  location = {name:"New York", timezone:"America/New_York"};
  await phone["db-refresh"].dispatch("click");
  await settle();
  assert.equal(phone["db-clock-location"].textContent, "New York · GMT-4");
  assert.equal(phone["db-clock"].textContent, "22:30");
  assert.equal(phone["db-date"].textContent, "30 tháng 6, 2026");
  location = {name:"Kathmandu", timezone:"Asia/Kathmandu"};
  await phone["db-refresh"].dispatch("click");
  await settle();
  assert.equal(phone["db-clock-location"].textContent, "Kathmandu · GMT+5:45");
  assert.equal(phone["db-clock"].textContent, "08:15");
  location = {name:"Unknown", timezone:"Bad/Timezone"};
  await phone["db-refresh"].dispatch("click");
  await settle();
  assert.equal(phone["db-clock-location"].textContent, "Hà Nội · GMT+7");
  assert.equal(requested, 0);
});

test("Quick launch shows the Windows or website icon and a picture for key shortcuts", async () => {
  const id = digit => digit.repeat(32), asked = [], queued = [];
  const cloned = name => ({ content: { cloneNode: () => ({ glyph: name }) } });
  const phone = loadPhone(async path => {
    if (path === "/api/media") return response({ next: 1, apps: [
      { id: id("a"), name: "Editor", color: "blue" }, { id: id("b"), name: "Mail", glyph: "browser" }, { id: id("c"), name: "Back", glyph: "undo" },
    ] });
    if (path.endsWith("/icon")) {
      asked.push(path);
      return path.includes(id("a")) ? { ok: true, headers: { get: () => "image/png" }, blob: async () => new Blob(["png"]) } : { ok: false, headers: { get: () => "" } };
    }
    return response({ name: "PC", device: "iPhone", next: 1, media: true, apps: true, dashboard: false });
  }, pairedStorage(), new Map(), { setTimeout(callback, delay) { if (delay === 0) queued.push(callback); } });
  phone["media-icon-browser"].content = cloned("browser").content;
  phone["media-icon-undo"].content = cloned("undo").content;
  await phone.ready;
  phone["tab-media"].dispatch("click");
  await queued.shift()();
  await settle();
  await settle();
  const [editor, mail, back] = phone["media-apps"].children.slice(0, 3).map(row => row.children[0].children);
  assert.deepEqual(asked, [id("a"), id("b")].map(app => "/api/media/apps/" + app + "/icon"));
  assert.equal(editor[1].hidden, false);
  assert.equal(editor[1].dataset.color, "blue");
  assert.equal(editor[0].hidden, true);
  assert.equal(mail[1].hidden, true);
  assert.equal(mail[0].children[0].glyph, "browser");
  assert.equal(back[0].children[0].glyph, "undo");
});

test("Settings on the PC choose the clock zone, units and what a bystander can read", async () => {
  class PhoneDate extends Date { static now() { return Date.parse("2026-07-01T10:05:00Z"); } }
  const location = { name: "New York", timezone: "America/New_York" };
  let display = { hour12: true, fahrenheit: true, timezone: "Asia/Tokyo" };
  const phone = loadPhone(async path => path === "/api/dashboard" ? response({
    location, display, weather: { temperature: 30, high: 35, low: 25, code: 0 },
    host: { name: display.private ? undefined : "MAY-CUA-AN", os: "Windows 11", updated: "2026-07-01T10:05:00Z", temperature: 60 },
  }) : response({ name: "MAY-CUA-AN", device: "iPhone", next: 1, dashboard: true }), pairedStorage(), new Map(), { Date: PhoneDate });
  await phone.ready;
  const show = async () => { await phone["db-refresh"].dispatch("click"); await settle(); };
  await show();
  assert.equal(phone["db-clock-location"].textContent, "Tokyo · GMT+9");
  assert.equal(phone["db-clock"].textContent, "7:05");
  assert.equal(phone["db-period"].textContent, "CH");
  assert.equal(phone["db-weather-temperature"].textContent, "86°");
  assert.equal(phone["db-weather-range"].textContent, "C95° · T77°");
  assert.equal(phone["db-heat"].textContent, "140°");
  assert.match(phone["db-weather-card"]["aria-label"], /New York/);
  assert.match(phone["db-host-name"].textContent, /MAY-CUA-AN/);

  display = { offsetMinutes: -210, private: true };
  await show();
  assert.equal(phone["db-clock-location"].textContent, "Giờ máy tính · GMT-3:30");
  assert.equal(phone["db-clock"].textContent, "06:35");
  assert.equal(phone["db-period"].textContent, "Sáng");
  assert.equal(phone["db-heat"].textContent, "60°");
  assert.equal(phone["db-host-name"].textContent, "Windows 11");

  display = { timezone: "Bad/Zone" };
  await show();
  assert.equal(phone["db-clock-location"].textContent, "Hà Nội · GMT+7");
});

test("an open page switches to the colors chosen on the PC once they have loaded", async () => {
  let style = "aaaaaaaaaaaa";
  const css = { "--appearance": " aaaaaaaaaaaa" };
  const phone = loadPhone(async path => path === "/api/dashboard" ? response({ style }) :
    response({ name: "PC", device: "iPhone", next: 1, dashboard: true, style }), pairedStorage(), new Map(), { css });
  let removed = 0;
  phone.appearance.remove = () => { removed++; };
  await phone.ready;
  await settle();
  assert.equal(phone.document.head.children.length, 0);
  style = "bbbbbbbbbbbb";
  await phone["db-refresh"].dispatch("click");
  await phone["db-refresh"].dispatch("click");
  await settle();
  assert.equal(phone.document.head.children.length, 1);
  assert.equal(phone.document.head.children[0].href, "/appearance.css?v=bbbbbbbbbbbb");
  assert.equal(removed, 0);
  phone.document.head.children[0].dispatch("load");
  assert.equal(removed, 1);
});

test("a phone repeats the number from the PC to finish pairing", async () => {
  const claims = [];
  const answers = [
    [{ confirm: true }, 202], [{ error: "pair_code_wrong", left: 2 }, 403], "offline",
    [{ name: "PC", device: "iPhone", next: 1, input: true, remembered: true }, 200],
  ];
  const storage = new Map();
  const phone = loadPhone(async (path, options) => {
    if (path !== "/api/pair") return response({ name: "PC", device: "iPhone", next: 1, input: true });
    claims.push(JSON.parse(options.body));
    const answer = answers.shift();
    if (answer === "offline") throw new Error("offline");
    return response(...answer);
  }, storage, new Map(), { hash: "#" + "c".repeat(22) });
  await phone.ready;
  assert.equal(phone["pair-confirm"].hidden, false);
  assert.equal(phone["connection-title"].textContent, "Nhập mã xác nhận");
  assert.equal(claims[0].confirm, undefined);
  // The regular check must not disturb the number field or ask again.
  await phone.checkConnection();
  phone["pair-confirm-code"].value = "12345";
  phone["pair-confirm"].dispatch("submit");
  await settle();
  assert.equal(claims.length, 1);
  phone["pair-confirm-code"].value = "123456";
  phone["pair-confirm"].dispatch("submit");
  await settle();
  assert.match(phone["pair-confirm-error"].textContent, /Còn 2 lần/);
  phone["pair-confirm-code"].value = "654 321";
  phone["pair-confirm"].dispatch("submit");
  await settle();
  assert.equal(phone["pair-confirm"].hidden, false);
  assert.match(phone["pair-confirm-error"].textContent, /Wi-Fi/);
  phone["pair-confirm-code"].value = "654 321";
  phone["pair-confirm"].dispatch("submit");
  await settle();
  assert.equal(claims.length, 4);
  assert.equal(claims[3].confirm, "654321");
  assert.ok(claims.every(claim => claim.token === claims[0].token && claim.code === "c".repeat(22)));
  assert.equal(phone["pair-confirm"].hidden, true);
  assert.equal(storage.get("stathop-session"), claims[0].token);
});

test("Pomodoro rings once at completion and stays silent while paused", async () => {
  let now = 100000;
  const playPositions = [];
  class PhoneDate extends Date { static now() { return now; } }
  const preferences = new Map([["stathop-pomodoro", JSON.stringify({ completed: 0, remaining: 2000, ends: 0 })]]);
  const phone = loadPhone(async (path) => path === "/api/dashboard" ? response({}) :
    response({ name: "PC", device: "iPhone", next: 1, dashboard: true }), pairedStorage(), preferences, { Date: PhoneDate });
  await phone.ready;
  const button = phone["db-pomodoro"];
  const bell = phone["db-pomodoro-bell"];
  Object.assign(bell, {
    paused: true,
    async play() { this.paused = false; playPositions.push(this.currentTime); },
    pause() { this.paused = true; },
  });
  button.dispatch("click");
  await settle();
  assert.deepEqual(playPositions, [0]);
  assert.equal(bell.paused, true);

  now += 500;
  button.dispatch("click");
  now += 3000;
  phone.document.dispatch("visibilitychange");
  assert.equal(phone["db-timer-status"].textContent, "Đã tạm dừng");
  assert.deepEqual(playPositions, [0]);

  button.dispatch("click");
  now += 1499;
  phone.document.dispatch("visibilitychange");
  assert.deepEqual(playPositions, [0]);
  now++;
  phone.document.dispatch("visibilitychange");
  assert.deepEqual(playPositions, [0, 0.45]);
  assert.equal(phone["db-completed"].textContent, "1/4");
  assert.equal(phone["db-timer-status"].textContent, "Đã xong phiên");

  now += 1000;
  phone.document.dispatch("visibilitychange");
  assert.deepEqual(playPositions, [0, 0.45]);
  assert.equal(JSON.parse(preferences.get("stathop-pomodoro")).ends, 0);
});

test("dashboard reports low Windows network throughput without rounding it to zero", async () => {
  const phone = loadPhone(async (path) => path === "/api/dashboard" ? response({
    hostSampleAgeMs: 0,
    host: { name: "PC", down: 9067, up: 12581 },
  }) : response({ name: "PC", device: "iPhone", next: 1, dashboard: true }), pairedStorage());
  await phone.ready;
  await settle();
  assert.equal(phone["db-host-down"].textContent, "9.1 kB/s");
  assert.equal(phone["db-host-up"].textContent, "12.6 kB/s");
});

test("VPS dashboard renders disk, TCP latency, low network rates and service status", async () => {
  const phone = loadPhone(async (path) => path === "/api/dashboard" ? response({ vps: {
    updated: new Date().toISOString(),
    cpu: 6, cpuHistory: [8, 13, 6],
    disk: { used: 54 * 2 ** 30, total: 157 * 2 ** 30 },
    pingMS: 19.7, pingSource: "ssh", down: 47, up: 1040,
    services: { nginx: 1, docker: 1, containers: 28, postgres: 1, redis: 1, redisMemory: 6.25 * 2 ** 20,
      ssl: 1, sslExpiry: Math.floor(Date.now() / 1000) + 61 * 86400 },
  } }) : response({ name: "PC", device: "iPhone", next: 1, dashboard: true }), pairedStorage());
  await phone.ready;
  await settle();
  assert.equal(phone["db-cpu-line"].getAttribute("points"), "0.00,35.12 85.00,33.32 170.00,35.84");
  assert.equal(phone["db-cpu-point"].getAttribute("r"), "0");
  assert.equal(phone["db-vps-disk-volume"].textContent, "54/157 GiB");
  assert.equal(phone["db-vps-down"].textContent, "47 B/s");
  assert.equal(phone["db-vps-up"].textContent, "1.0 kB/s");
  assert.equal(phone["db-ping"].textContent, "20ms");
  assert.match(phone["db-ping-label"].title, /TCP.*SSH/);
  for (const name of ["nginx", "docker", "postgres", "redis", "ssl"]) {
    assert.equal(phone["db-" + name + "-service"].textContent, name === "ssl" ? "SSL" : name);
    assert.equal(phone["db-" + name + "-dot"].dataset.status, "ok");
  }
});

test("VPS CPU shows one measured point when there is no earlier sample", async () => {
  const phone = loadPhone(async (path) => path === "/api/dashboard" ? response({ vps: {
    updated: new Date().toISOString(), cpu: 0, cpuHistory: [0],
  } }) : response({ name: "PC", device: "iPhone", next: 1, dashboard: true }), pairedStorage());
  await phone.ready;
  await settle();
  assert.equal(phone["db-cpu-line"].getAttribute("points"), "");
  assert.equal(phone["db-cpu-point"].getAttribute("cy"), "38.00");
  assert.equal(phone["db-cpu-point"].getAttribute("r"), "2");
});

test("dashboard labels GPU-sourced readings and displays a measured fan speed", async () => {
  const phone = loadPhone(async (path) => path === "/api/dashboard" ? response({
    hostSampleAgeMs: 0,
    host: { name: "PC", gpu: 31, temperature: 39, temperatureSource: "gpu", fanRPM: 962, fanSource: "gpu" },
  }) : response({ name: "PC", device: "iPhone", next: 1, dashboard: true }), pairedStorage());
  await phone.ready;
  await settle();
  assert.equal(phone["db-gpu"].textContent, "31%");
  assert.equal(phone["db-heat"].textContent, "39°");
  assert.equal(phone["db-heat-detail"].textContent, "GPU");
  assert.equal(phone["db-fan-label"].textContent, "Quạt GPU");
  assert.equal(phone["db-fan"].textContent, "962 rpm");
});

test("dashboard displays fresh Windows metrics when the iPhone clock is ahead of the PC", async () => {
  const pcTime = Date.now();
  class PhoneDate extends Date {
    static now() { return pcTime + 80000; }
  }
  const phone = loadPhone(async (path) => path === "/api/dashboard" ? response({
    hostSampleAgeMs: 1000,
    host: {
      name: "PC", updated: new Date(pcTime - 1000).toISOString(),
      cpu: 37, memory: { used: 8 * 2 ** 30, total: 16 * 2 ** 30 },
    },
  }) : response({ name: "PC", device: "iPhone", next: 1, dashboard: true }),
  pairedStorage(), new Map(), { Date: PhoneDate });
  await phone.ready;
  await settle();
  assert.equal(phone["db-host-status"].textContent, "Trực tuyến");
  assert.equal(phone["db-cpu"].textContent, "37%");
  assert.equal(phone["db-ram"].textContent, "50%");
});

test("dashboard shows remaining quota and depletion colors for all three providers", async () => {
  const phone = loadPhone(async (path) => path === "/api/dashboard" ? response({
    ai: {
      claude: { fiveHours: { used: 87 }, week: { used: 69 }, today: 12000, session: 3400, weekTokens: 46000, requests: 128 },
      codex: { fiveHours: { used: 70 }, week: { used: 85 } },
      antigravity: { fiveHours: { used: 120 } },
    },
  }) : response({ name: "PC", device: "iPhone", next: 1, dashboard: true }), pairedStorage());
  await phone.ready;
  await settle();
  for (const [slot, label, fill, level] of [
    ["claude-short", "13%", 13, "critical"],
    ["claude-week", "31%", 31, ""],
    ["codex-short", "30%", 30, ""],
    ["codex-week", "15%", 15, "high"],
    ["antigravity-short", "0%", 0, "critical"],
    ["antigravity-week", "—", 0, "unknown"],
  ]) {
    const quota = phone["db-" + slot];
    assert.equal(quota.querySelector(".dash-percent").textContent, label);
    assert.equal(quota.querySelector("progress").value, fill);
    assert.equal(quota.dataset.level, level);
  }
  assert.equal(phone["db-claude-today"].textContent, "12K");
  assert.equal(phone["db-claude-tokens"].textContent, "46K");
  assert.equal(phone["db-claude-session"].textContent, "3.4K");
  assert.equal(phone["db-claude-requests"].textContent, "128");
});

test("the LAN video fallback pauses away from the page and resumes on return", async () => {
  const phone = loadPhone(async () => session(1), pairedStorage(), new Map(), { initiallyHidden: true });
  await phone.ready;
  const video = phone["screen-awake-video"];
  assert.equal(video.src, undefined);
  phone.document.hidden = false;
  phone.document.dispatch("visibilitychange");
  await settle();
  assert.equal(video.src, "/screen-awake.mp4");
  assert.equal(video.hidden, false);
  assert.equal(video.paused, false);
  assert.equal(video.muted, true);
  assert.equal(video.loop, true);
  phone.document.hidden = true;
  phone.document.dispatch("visibilitychange");
  assert.equal(video.hidden, true);
  assert.equal(video.paused, true);
  phone.document.hidden = false;
  phone.document.dispatch("visibilitychange");
  await settle();
  assert.equal(video.paused, false);
});

test("the iPhone LAN fallback retries on a tap and restores the audio session on exit", async () => {
  const audioSession = { type: "auto" };
  let tapped = false;
  const phone = loadPhone(async () => session(1), pairedStorage(), new Map(), {
    userAgent: "iPhone", audioSession,
    playAwakeVideo() {
      if (!tapped) throw Object.assign(new Error("Tap required"), { name: "NotAllowedError" });
    },
  });
  await phone.ready;
  await settle();
  assert.match(phone["screen-awake-status"].textContent, /Chạm vào trang/);
  assert.equal(audioSession.type, "auto");
  tapped = true;
  await phone.document.dispatch("click", { isTrusted: true });
  const video = phone["screen-awake-video"];
  assert.equal(video.paused, false);
  assert.equal(video.loop, false);
  assert.equal(video.muted, false);
  assert.equal(audioSession.type, "ambient");
  video.currentTime = 19.2;
  video.dispatch("timeupdate");
  assert.equal(video.currentTime, 0);
  phone.window.dispatch("pagehide");
  assert.equal(video.paused, true);
  assert.equal(audioSession.type, "auto");
});

test("dashboard shows the iPhone activation hint until a tap starts the awake fallback", async () => {
  let tapped = false;
  const phone = loadPhone(async (path) => path === "/api/dashboard" ? response({}) :
    response({ name: "PC", device: "iPhone", next: 1, dashboard: true }),
  pairedStorage(), new Map(), {
    userAgent: "iPhone", audioSession: { type: "auto" },
    playAwakeVideo() {
      if (!tapped) throw Object.assign(new Error("Tap required"), { name: "NotAllowedError" });
    },
  });
  await phone.ready;
  await settle();
  assert.equal(phone["page-screen-awake"].hidden, false);
  assert.match(phone["page-screen-awake"].textContent, /Chạm vào trang/);
  tapped = true;
  await phone.document.dispatch("click", { isTrusted: true });
  assert.equal(phone["screen-awake-video"].paused, false);
  assert.equal(phone["page-screen-awake"].hidden, true);
});

test("iPhone LAN fallback without AudioSession keeps playing in Control and can recover from stalled playback", async () => {
  let tapped = false, attempts = 0, playbackCheck;
  const phone = loadPhone(async (path) => path === "/api/dashboard" ? response({}) :
    response({ name: "PC", device: "iPhone", next: 1, dashboard: true, media: true }),
  pairedStorage(), new Map(), {
    userAgent: "iPhone",
    playAwakeVideo() {
      attempts++;
      if (!tapped) throw Object.assign(new Error("Tap required"), { name: "NotAllowedError" });
    },
    setTimeout(callback, duration) {
      if (duration === 6000) playbackCheck = callback;
    },
  });
  await phone.ready;
  await settle();
  assert.equal(attempts, 1);
  assert.equal(phone["page-screen-awake"].hidden, false);
  tapped = true;
  await phone.document.dispatch("click", { isTrusted: true });
  assert.equal(phone["screen-awake-video"].paused, false);
  assert.equal(phone["screen-awake-video"].muted, false);
  assert.equal(phone["screen-awake-video"].loop, false);
  assert.equal(phone["page-screen-awake"].hidden, true);
  phone["db-host-title"].dispatch("click");
  phone["mode-control"].dispatch("click");
  assert.equal(phone["panel-media"].hidden, false);
  assert.equal(phone["screen-awake-video"].paused, false);
  assert.equal(attempts, 2);
  assert.equal(typeof playbackCheck, "function");
  playbackCheck();
  assert.equal(phone["screen-awake-video"].paused, true);
  assert.equal(phone["page-screen-awake"].hidden, false);
  await phone.document.dispatch("click", { isTrusted: true });
  assert.equal(phone["screen-awake-video"].paused, false);
  assert.equal(phone["page-screen-awake"].hidden, true);
});

test("expanded trackpad fallback preserves drafts and selected images and Back restores the page", async () => {
  const phone = fullscreenPhone(); await phone.ready;
  assert.equal(phone["trackpad-fullscreen"].hidden, true);
  phone.type("Giữ nguyên 12.5 giây nếu chưa xong. Hello!");
  phone["tab-images"].dispatch("click"); chooseTestImage(phone);
  const files = phone["image-file"].files, preview = phone["image-preview"].src;
  await phone["tab-mouse"].dispatch("click");
  assert.equal(phone["trackpad-fullscreen"].hidden, false);
  await phone["trackpad-fullscreen"].dispatch("click");
  assert.equal(phone.documentElement.dataset.trackpadExpanded, "true");
  assert.equal(phone.document.activeElement, phone["trackpad-area"]);
  assert.equal(phone["trackpad-area"].dataset.active, "true");
  assert.equal(phone.history.index, 1);
  assert.equal(phone.fullscreenCalls.length, 0);
  assert.equal(phone.orientationCalls.length, 0);
  phone.history.back();
  assert.equal(phone.documentElement.dataset.trackpadExpanded, "false");
  assert.equal(phone["trackpad-area"].dataset.active, "false");
  assert.equal(phone.history.index, 0);
  assert.equal(phone.draft.value, "Giữ nguyên 12.5 giây nếu chưa xong. Hello!");
  assert.equal(phone["image-file"].files, files);
  assert.equal(phone["image-preview"].src, preview);
  phone["tab-text"].dispatch("click");
  assert.equal(phone.document.activeElement, phone.draft);
  assert.equal(phone["trackpad-fullscreen"].hidden, true);
});

test("native fullscreen requests landscape and exiting unlocks and releases control", async () => {
  const phone = fullscreenPhone({ fullscreen: "native" }); await phone.ready;
  await phone["tab-mouse"].dispatch("click");
  await phone["trackpad-fullscreen"].dispatch("click");
  assert.equal(phone.document.fullscreenElement, phone["trackpad-area"]);
  assert.equal(phone.fullscreenCalls[0].navigationUI, "hide");
  assert.deepEqual(phone.orientationCalls, ["landscape"]);
  await phone.document.exitFullscreen();
  assert.equal(phone.documentElement.dataset.trackpadExpanded, "false");
  assert.deepEqual(phone.orientationCalls, ["landscape", "unlock"]);
  assert.equal(phone["trackpad-area"].dataset.active, "false");
  assert.equal(phone.history.index, 0);
  assert.equal(phone["trackpad-fullscreen"].disabled, false);
});

for (const browser of [{ fullscreen: "denied" }, { fullscreen: "native", orientationDenied: true }]) {
  test("unsupported fullscreen or orientation APIs retain a usable expanded pad: " + JSON.stringify(browser), async () => {
    const phone = fullscreenPhone(browser); await phone.ready;
    await phone["tab-mouse"].dispatch("click");
    await phone["trackpad-fullscreen"].dispatch("click");
    assert.equal(phone.documentElement.dataset.trackpadExpanded, "true");
    assert.equal(phone["trackpad-area"].dataset.active, "true");
    phone.document.dispatch("keydown", { key: "Escape" });
    assert.equal(phone.documentElement.dataset.trackpadExpanded, "false");
    assert.equal(phone.history.index, 0);
  });
}

test("exiting before fullscreen permission resolves prevents late input or orientation locking", async () => {
  let finish;
  const phone = fullscreenPhone({ requestFullscreen: () => new Promise((resolve) => { finish = resolve; }) });
  await phone.ready; await phone["tab-mouse"].dispatch("click");
  const opening = phone["trackpad-fullscreen"].dispatch("click");
  phone.document.dispatch("keydown", { key: "Escape" });
  assert.equal(phone["trackpad-fullscreen"].disabled, true);
  await phone["trackpad-fullscreen"].dispatch("click");
  assert.equal(phone.fullscreenCalls.length, 1);
  finish(); await opening; await settle();
  assert.equal(phone.documentElement.dataset.trackpadExpanded, "false");
  assert.equal(phone.document.fullscreenElement, null);
  assert.deepEqual(phone.orientationCalls, []);
  assert.equal(phone.mouseCalls.filter(({ path }) => path.endsWith("/start")).length, 1);
  assert.equal(phone["trackpad-fullscreen"].disabled, false);
});

test("a late landscape lock is undone after the user exits", async () => {
  let finish;
  const phone = fullscreenPhone({ fullscreen: "native", lockOrientation: () => new Promise((resolve) => { finish = resolve; }) });
  await phone.ready; await phone["tab-mouse"].dispatch("click");
  const opening = phone["trackpad-fullscreen"].dispatch("click");
  await settle(); phone.history.back();
  finish(); await opening; await settle();
  assert.equal(phone.documentElement.dataset.trackpadExpanded, "false");
  assert.deepEqual(phone.orientationCalls, ["landscape", "unlock"]);
  assert.equal(phone.mouseCalls.filter(({ path }) => path.endsWith("/start")).length, 1);
});

test("three fingers exit the expanded pad without clicks and release an existing drag on entry", async () => {
  const phone = fullscreenPhone(); await phone.ready;
  await phone["tab-mouse"].dispatch("click");
  phone["trackpad-drag"].dispatch("click"); await settle();
  assert.equal(phone["trackpad-drag"]["aria-pressed"], "true");
  await phone["trackpad-fullscreen"].dispatch("click");
  assert.equal(phone["trackpad-drag"]["aria-pressed"], "false");
  for (const pointerId of [1, 2, 3]) phone["trackpad-area"].dispatch("pointerdown", {
    pointerId, pointerType: "touch", button: 0, clientX: pointerId * 20, clientY: 20,
  });
  for (const pointerId of [1, 2, 3]) phone["trackpad-area"].dispatch("pointerup", {
    pointerId, pointerType: "touch", clientX: pointerId * 20, clientY: 20,
  });
  await settle();
  assert.equal(phone.documentElement.dataset.trackpadExpanded, "false");
  assert.equal(phone["trackpad-area"].dataset.active, "false");
  const input = phone.mouseCalls.filter(({ path }) => path.endsWith("/events")).flatMap(({ body }) => body.events);
  assert.deepEqual(input, [{ kind: "down", button: "left" }]);
  assert.equal(phone.mouseCalls.filter(({ path }) => path.endsWith("/stop")).length, 2);
});

test("a failed input exits fullscreen and never automatically retries mouse actions", async () => {
  const phone = fullscreenPhone({ fullscreen: "native" }, (path) => path.endsWith("/events") ? response({ result: "blocked" }, 403) : undefined);
  await phone.ready; await phone["tab-mouse"].dispatch("click");
  await phone["trackpad-fullscreen"].dispatch("click");
  phone["trackpad-area"].dispatch("keydown", { key: "Enter" }); await settle();
  assert.equal(phone.documentElement.dataset.trackpadExpanded, "false");
  assert.equal(phone.document.fullscreenElement, null);
  assert.equal(phone["trackpad-area"].dataset.active, "false");
  assert.deepEqual(phone.orientationCalls, ["landscape", "unlock"]);
  assert.equal(phone.mouseCalls.filter(({ path }) => path.endsWith("/events")).length, 1);
  assert.equal(phone.mouseCalls.filter(({ path }) => path.endsWith("/start")).length, 2);
});

for (const event of ["blur", "visibilitychange"]) {
  test("expanded control stops and restores the normal page on " + event, async () => {
    const phone = fullscreenPhone({ fullscreen: "native" }); await phone.ready;
    await phone["tab-mouse"].dispatch("click"); await phone["trackpad-fullscreen"].dispatch("click");
    if (event === "blur") phone.window.dispatch(event);
    else { phone.document.hidden = true; phone.document.dispatch(event); }
    await settle();
    assert.equal(phone.documentElement.dataset.trackpadExpanded, "false");
    assert.equal(phone.document.fullscreenElement, null);
    assert.equal(phone["trackpad-area"].dataset.active, "false");
    assert.equal(phone.history.index, 0);
  });
}

test("a new pairing confirms both devices before opening Text, while a restored pairing focuses immediately", async () => {
  for (const fresh of [false, true]) {
    const phone = loadPhone((path) => {
      assert.equal(path, fresh ? "/api/pair" : "/api/session");
      return session(1);
    }, fresh ? new Map() : pairedStorage(), new Map(), fresh ? { hash: "#" + "a".repeat(22) } : {});
    await phone.ready;
    if (fresh) {
      assert.equal(phone["paired-computer"].textContent, "PC");
      assert.equal(phone["panel-text"].hidden, true);
      assert.equal(phone.draft.focusCount, 0);
      phone["begin-input"].dispatch("click");
    }
    assert.equal(phone.document.activeElement, phone.draft);
    assert.equal(phone.draft.focusCount, 1);
    phone.type("Đừng sửa số 12.5 nếu chưa sẵn sàng.");
    phone.draft.selectionStart = 10;
    phone.draft.selectionEnd = 18;
    phone["tab-images"].dispatch("click");
    phone["tab-text"].dispatch("click");
    assert.equal(phone.document.activeElement, phone.draft);
    assert.equal(phone.draft.value, "Đừng sửa số 12.5 nếu chưa sẵn sàng.");
    assert.equal(phone.draft.selectionStart, 10);
    assert.equal(phone.draft.selectionEnd, 18);
  }
});

test("a QR connection made in the background focuses the draft when the page becomes visible", async () => {
  const phone = loadPhone(() => session(1), pairedStorage(), new Map(), { initiallyHidden: true });
  await phone.ready;
  assert.equal(phone.draft.focusCount, 0);
  phone.document.hidden = false;
  phone.document.dispatch("visibilitychange");
  await settle();
  assert.equal(phone.document.activeElement, phone.draft);
  assert.equal(phone.draft.focusCount, 1);
  phone.document.dispatch("visibilitychange"); await settle();
  assert.equal(phone.draft.focusCount, 1);
});

test("reading recent text cannot delay focus or sending after QR pairing", async () => {
  let finishRecent;
  const phone = loadPhone((path) => {
    if (path === "/api/pair") return recentSession(1);
    assert.equal(path, "/api/recent");
    return new Promise((resolve) => { finishRecent = resolve; });
  }, new Map(), new Map(), { hash: "#" + "b".repeat(22) });
  await settle();
  assert.match(phone.connection.textContent, /^Đã kết nối/);
  phone["begin-input"].dispatch("click");
  assert.equal(phone.document.activeElement, phone.draft);
  phone.type("Có thể nhập ngay khi đã ghép đôi.");
  assert.equal(phone.send.disabled, false);
  finishRecent(response({ available: false })); await phone.ready;
  assert.equal(phone.draft.focusCount, 1);
});

test("focus is retried when the browser becomes active after rejecting the initial attempt", async () => {
  const phone = loadPhone(() => session(1), pairedStorage());
  const focus = phone.draft.focus;
  let active = false;
  phone.draft.focus = () => { if (active) focus(); };
  await phone.ready;
  assert.equal(phone.draft.focusCount, 0);
  active = true; phone.window.dispatch("focus");
  assert.equal(phone.document.activeElement, phone.draft);
  assert.equal(phone.draft.focusCount, 1);
  phone.window.dispatch("pageshow");
  assert.equal(phone.draft.focusCount, 1);
});

test("switching tabs cancels deferred connection focus before returning to the foreground", async () => {
  const phone = loadPhone(() => imageSession(), pairedStorage(), new Map(), { initiallyHidden: true });
  await phone.ready;
  phone["tab-images"].dispatch("click");
  phone.document.hidden = false; phone.document.dispatch("visibilitychange");
  await settle();
  assert.equal(phone["panel-images"].hidden, false);
  assert.equal(phone.draft.focusCount, 0);
  phone["tab-text"].dispatch("click");
  assert.equal(phone.document.activeElement, phone.draft);
});

test("hidden speech tools stay hidden and cannot produce cleanup suggestions from a saved setting", async () => {
  const preferences = new Map([["stathop-cleanup", "on"]]);
  const sent = [];
  const phone = loadPhone((path, options) => {
    if (path === "/api/session") return session(1);
    sent.push(JSON.parse(options.body));
    return response({ result: "sent", next: 2 });
  }, pairedStorage(), preferences);
  await phone.ready;
  assert.equal(phone["cleanup-settings"].hidden, true);
  assert.equal(phone["cleanup-enabled"].checked, false);
  assert.equal(phone["quickedit-settings"].hidden, true);
  assert.equal(phone["recent-recovery"].hidden, true);
  const text = "Ừm, chờ ba lần, à hai lần thôi nếu chưa sẵn sàng";
  phone.type(text);
  assert.equal(phone["vocabulary-review"].hidden, true);
  phone.language.dispatch("click");
  assert.equal(phone["cleanup-settings"].hidden, true);
  assert.equal(phone["quickedit-settings"].hidden, true);
  await phone.send.dispatch("click");
  assert.equal(sent[0].text, text);
  phone.type("Ừm, dùng api");
  assert.equal(phone["vocabulary-preview"].textContent, "Ừm, dùng API");
  assert.equal(preferences.get("stathop-cleanup"), "on");
});

test("the editing tools can be enabled in settings and stay enabled after reload", async () => {
  const preferences = new Map();
  const phone = loadPhone(() => session(1), pairedStorage(), preferences);
  await phone.ready;
  phone["speech-tools"].checked = true;
  phone["speech-tools"].dispatch("change");
  assert.equal(phone["cleanup-settings"].hidden, false);
  assert.equal(phone["quickedit-settings"].hidden, false);
  phone.type("Ừm, dùng api");
  assert.match(phone["vocabulary-preview"].textContent, /API/);
  assert.doesNotMatch(phone["vocabulary-preview"].textContent, /Ừm/u);
  const reloaded = loadPhone(() => session(1), pairedStorage(), preferences);
  await reloaded.ready;
  assert.equal(reloaded["speech-tools"].checked, true);
  assert.equal(reloaded["quickedit-settings"].hidden, false);
});

test("draft tools are reachable without enabling them in general settings", async () => {
  const phone = loadPhone(() => session(1), pairedStorage());
  await phone.ready;
  phone.type("Ừm, dùng api");
  phone["sv-input"].dispatch("click");
  assert.equal(phone["draft-tools"].open, true);
  assert.equal(phone["sv-input"]["aria-expanded"], "true");
  assert.equal(phone["vocabulary-review"].hidden, false);
  phone["draft-tools-enable"].checked = true;
  phone["draft-tools-enable"].dispatch("change", {target:phone["draft-tools-enable"]});
  assert.equal(phone["speech-tools"].checked, true);
  assert.equal(phone["quickedit-settings"].hidden, false);
  assert.equal(phone["quickedit-settings"].open, true);
  assert.equal(phone.draft.value, "Ừm, dùng api");
  phone["draft-tools-close"].dispatch("click");
  assert.equal(phone["sv-input"]["aria-expanded"], "false");
  assert.equal(phone.document.activeElement, phone["sv-input"]);
});

test("connection polls and language changes never steal focus from another editor", async () => {
  const phone = loadPhone(() => session(1), pairedStorage());
  await phone.ready;
  phone["settings-open"].dispatch("click");
  phone["vocabulary-entries"].focus();
  phone.checkConnection(); await settle();
  phone.language.dispatch("click");
  assert.equal(phone.document.activeElement, phone["vocabulary-entries"]);
  assert.equal(phone.draft.focusCount, 1);
});

for (const destination of ["images", "settings"]) {
  test("connection completion does not focus the hidden draft while viewing " + destination, async () => {
    let finish;
    const phone = loadPhone(() => new Promise((resolve) => { finish = resolve; }), pairedStorage());
    phone[destination === "settings" ? "settings-open" : "tab-images"].dispatch("click");
    if (destination === "settings") phone["settings-close"].focus();
    finish(imageSession()); await phone.ready;
    assert.equal(phone.draft.focusCount, 0);
    assert.notEqual(phone.document.activeElement, phone.draft);
    if (destination === "settings") phone["settings-close"].dispatch("click");
    phone["tab-text"].dispatch("click");
    assert.equal(phone.document.activeElement, phone.draft);
  });
}

test("a draft awaiting send confirmation is not automatically focused for editing", async () => {
  const storage = pairedStorage();
  const first = loadPhone((path) => path === "/api/session" ? session(1) : new Promise(() => {}), storage);
  await first.ready;
  first.type("Giữ nguyên cho đến khi có xác nhận.");
  void first.send.dispatch("click");
  const restored = loadPhone((path) => path === "/api/session" ? session(1) : response({ result: "sent", next: 2 }), storage);
  await restored.ready;
  restored["tab-images"].dispatch("click"); restored["tab-text"].dispatch("click");
  assert.equal(restored.draft.readOnly, true);
  assert.equal(restored.draft.focusCount, 0);
  assert.equal(restored.draft.value, "Giữ nguyên cho đến khi có xác nhận.");
  await restored.send.dispatch("click");
  assert.equal(restored.draft.readOnly, false);
  assert.equal(restored.document.activeElement, restored.draft);
  assert.equal(restored.draft.focusCount, 1);
});

test("selecting Mouse before connection starts it once capabilities arrive", async () => {
  let finish;
  const paths = [];
  const phone = loadPhone((path) => {
    paths.push(path);
    if (path === "/api/session") return new Promise((resolve) => { finish = resolve; });
    return response({ result: "active", next: 1, leaseMs: 2500 });
  }, pairedStorage());
  phone["tab-mouse"].dispatch("click");
  assert.deepEqual(paths, ["/api/session"]);
  finish(response({ name: "Windows", next: 1, trackpad: true }));
  await phone.ready; await settle();
  assert.deepEqual(paths, ["/api/session", "/api/trackpad/start"]);
  assert.equal(phone["trackpad-area"].dataset.active, "true");
  assert.equal(phone.draft.focusCount, 0);
});

test("reselecting Mouse is idempotent and polling respects a pause from Settings", async () => {
  let finishFirst;
  const paths = [];
  const phone = loadPhone((path) => {
    if (path === "/api/session") return response({ name: "Windows", next: 1, trackpad: true });
    paths.push(path);
    if (paths.length === 1) return new Promise((resolve) => { finishFirst = resolve; });
    return response(path.endsWith("/stop") ? { result: "stopped" } : { result: "active", next: 1, leaseMs: 2500 });
  }, pairedStorage());
  await phone.ready;
  const starting = phone["tab-mouse"].dispatch("click");
  await phone["tab-mouse"].dispatch("click");
  assert.deepEqual(paths, ["/api/trackpad/start"]);
  finishFirst(response({ result: "active", next: 1, leaseMs: 2500 })); await starting;
  await phone["tab-mouse"].dispatch("click");
  assert.deepEqual(paths, ["/api/trackpad/start"]);
  phone["settings-open"].dispatch("click");
  phone["settings-close"].dispatch("click");
  phone.checkConnection(); await settle();
  assert.deepEqual(paths, ["/api/trackpad/start", "/api/trackpad/stop"]);
  assert.equal(phone["trackpad-area"].dataset.active, "false");
  await phone["tab-mouse"].dispatch("click");
  assert.deepEqual(paths, ["/api/trackpad/start", "/api/trackpad/stop", "/api/trackpad/start"]);
  assert.equal(phone["trackpad-area"].dataset.active, "true");
});

test("tabs and settings preserve the same draft, quick edit and selected image nodes", async () => {
  const paths = [];
  const phone = loadPhone((path) => { paths.push(path); return imageSession(); }, pairedStorage());
  await phone.ready;
  assert.equal(phone["panel-text"].hidden, false);
  assert.equal(phone["panel-images"].hidden, true);
  assert.equal(phone["panel-mouse"].hidden, true);
  phone.type("Giữ nguyên 3.5 giây, không gửi nếu chưa sẵn sàng.\nHello!");
  phone["quickedit-command"].value = "đổi ba giây thành năm giây";
  chooseTestImage(phone);
  const draft = phone.draft.value;
  const files = phone["image-file"].files;
  const preview = phone["image-preview"].src;
  const rows = phone["image-queue"].children;
  for (const tab of ["images", "mouse", "text", "images"]) phone["tab-" + tab].dispatch("click");
  phone["settings-open"].dispatch("click");
  assert.equal(phone["phone-settings"].open, true);
  phone["settings-close"].dispatch("click");
  assert.equal(phone["panel-images"].hidden, false);
  assert.equal(phone["tab-images"]["aria-selected"], "true");
  assert.equal(phone["tab-text"].tabIndex, -1);
  assert.equal(phone["tab-images"].tabIndex, 0);
  assert.equal(phone.draft.value, draft);
  assert.equal(phone["quickedit-command"].value, "đổi ba giây thành năm giây");
  assert.equal(phone["image-file"].files, files);
  assert.equal(phone["image-preview"].src, preview);
  assert.equal(phone["image-queue"].children, rows);
  assert.equal(phone.document.activeElement, phone["settings-open"]);
  assert.deepEqual(paths, ["/api/session"]);
});

test("a folder batch keeps uploading once per image while another tab and settings are open", async () => {
  let finishFirst;
  const uploads = [], storage = pairedStorage();
  const phone = loadPhone((path, options) => {
    if (path === "/api/session") return imageSession(1, false);
    uploads.push({ path, file: options.body.get("file").name, signal: options.signal });
    if (uploads.length === 1) return new Promise((resolve) => { finishFirst = resolve; });
    return response({ result: "saved", next: 3, filename: "hai.png" });
  }, storage);
  await phone.ready;
  phone.type("Bản nháp vẫn ở đây");
  phone["tab-images"].dispatch("click");
  phone["image-file"].files = [new File(["one"], "một.png", { type: "image/png" }), new File(["two"], "hai.png", { type: "image/png" })];
  phone["image-file"].dispatch("change");
  const sending = phone["image-save"].dispatch("click");
  await settle();
  const receipt = storage.get("stathop-pending-image");
  phone["tab-text"].dispatch("click");
  phone["settings-open"].dispatch("click");
  assert.equal(phone["image-file"].disabled, true);
  assert.equal(phone["image-stop"].hidden, false);
  assert.equal(storage.get("stathop-pending-image"), receipt);
  assert.equal(uploads[0].signal.aborted, false);
  finishFirst(response({ result: "saved", next: 2, filename: "một.png" }));
  await sending;
  assert.deepEqual(uploads.map(({ path, file }) => [path, file]), [
    ["/api/images/1?target=folder&folderRevision=4", "một.png"],
    ["/api/images/2?target=folder&folderRevision=4", "hai.png"],
  ]);
  assert.equal(phone["phone-settings"].open, true);
  assert.equal(phone.draft.value, "Bản nháp vẫn ở đây");
  phone["settings-close"].dispatch("click");
  phone["tab-images"].dispatch("click");
  assert.match(phone["image-status"].textContent, /2\/2/);
  assert.equal(phone["image-file"].disabled, false);
  assert.equal(storage.has("stathop-pending-image"), false);
});

test("an in-flight text send keeps its draft and progress through every tab until confirmation", async () => {
  let finishSend;
  const sends = [];
  const phone = loadPhone((path, options) => {
    if (path === "/api/session") return imageSession();
    assert.equal(path, "/api/send");
    sends.push(JSON.parse(options.body));
    return new Promise((resolve) => { finishSend = resolve; });
  }, pairedStorage());
  await phone.ready;
  const text = "Không thay số 12.5 nếu chưa xác nhận.";
  phone.type(text);
  const sending = phone.send.dispatch("click");
  for (const tab of ["images", "mouse", "text"]) phone["tab-" + tab].dispatch("click");
  phone["settings-open"].dispatch("click");
  phone["settings-close"].dispatch("click");
  assert.equal(phone.draft.value, text);
  assert.equal(phone.draft.readOnly, true);
  assert.equal(phone.send.textContent, "Đang gửi…");
  assert.deepEqual(sends, [{ sequence: 1, text }]);
  finishSend(response({ result: "sent", next: 2 }));
  await sending;
  assert.equal(phone.draft.value, "");
  assert.equal(phone.draft.readOnly, false);
  assert.equal(phone["feedback-title"].textContent, "Đã gửi tới máy tính");
});

for (const destination of ["text", "images", "settings"]) {
  test("leaving Mouse for " + destination + " releases a held drag and selecting Mouse starts again", async () => {
    const calls = [];
    const phone = loadPhone((path, options) => {
      if (path === "/api/session") return response({ name: "Windows", next: 1, trackpad: true });
      const body = JSON.parse(options.body);
      calls.push({ path, options, body });
      return response(path.endsWith("/start") ? { result: "active", next: 1, leaseMs: 2500 } :
        path.endsWith("/events") ? { result: "sent", next: body.sequence + 1 } : { result: "stopped" });
    }, pairedStorage());
    await phone.ready;
    // Hidden controls cannot activate even if an old click is delivered.
    phone["trackpad-left"].dispatch("click");
    phone["trackpad-drag"].dispatch("click");
    assert.equal(calls.length, 0);
    await phone["tab-mouse"].dispatch("click");
    phone["trackpad-drag"].dispatch("click");
    await settle();
    assert.equal(phone["trackpad-drag"]["aria-pressed"], "true");
    assert.deepEqual(calls[1].body.events, [{ kind: "down", button: "left" }]);
    phone[destination === "settings" ? "settings-open" : "tab-" + destination].dispatch("click");
    assert.equal(calls.at(-1).path, "/api/trackpad/stop");
    assert.equal(calls.at(-1).body.id, calls[0].body.id);
    assert.equal(calls.at(-1).options.keepalive, true);
    assert.equal(phone["trackpad-area"].dataset.active, "false");
    assert.equal(phone["trackpad-drag"]["aria-pressed"], "false");
    assert.equal(phone["trackpad-left"].disabled, true);
    if (destination === "settings") {
      phone["settings-close"].dispatch("click");
      assert.equal(calls.filter(({ path }) => path.endsWith("/start")).length, 1);
      assert.equal(phone["trackpad-area"].dataset.active, "false");
    }
    await phone["tab-mouse"].dispatch("click");
    assert.equal(calls.filter(({ path }) => path.endsWith("/start")).length, 2);
    assert.equal(phone["trackpad-area"].dataset.active, "true");
    assert.notEqual(calls.at(-1).body.id, calls[0].body.id);
  });
}

test("leaving Mouse rejects a late acknowledgment and returning starts a fresh activation", async () => {
  let finishStart;
  const calls = [];
  const phone = loadPhone((path, options) => {
    if (path === "/api/session") return response({ name: "Windows", next: 1, trackpad: true });
    calls.push({ path, options });
    if (path.endsWith("/start")) {
      if (calls.length === 1) return new Promise((resolve) => { finishStart = resolve; });
      return response({ result: "active", next: 1, leaseMs: 2500 });
    }
    return response({ result: "stopped" });
  }, pairedStorage());
  await phone.ready;
  const starting = phone["tab-mouse"].dispatch("click");
  phone["tab-images"].dispatch("click");
  assert.equal(calls[0].options.signal.aborted, true);
  finishStart(response({ result: "active", next: 1, leaseMs: 2500 }));
  await starting;
  assert.equal(phone["trackpad-left"].disabled, true);
  assert.equal(phone["trackpad-area"].dataset.active, "false");
  assert.deepEqual(calls.map(({ path }) => path), ["/api/trackpad/start", "/api/trackpad/stop"]);
  await phone["tab-mouse"].dispatch("click");
  assert.equal(phone["trackpad-area"].dataset.active, "true");
  assert.notEqual(JSON.parse(calls[0].options.body).id, JSON.parse(calls[2].options.body).id);
});

test("files from Windows open the receiving side of Files when the phone is idle", async () => {
  const polls = [];
  const phone = loadPhone((path, options) => {
    if (path.endsWith("/receipt")) return response({}, 204);
    if (!path.startsWith("/api/inbox")) return response({ name: "PC", device: "Android", next: 1, inbox: true });
    return new Promise((resolve) => { polls.push({ path, options, resolve }); });
  }, pairedStorage());
  await phone.ready;
  assert.equal(phone.labels.tabImages.textContent, "Tệp");
  assert.equal(phone["panel-images"].hidden, true);
  assert.equal(polls[0].path, "/api/inbox");
  assert.equal(polls[0].options.headers.Authorization, "Bearer " + token);
  polls[0].resolve(response({ version: 0, files: [] }));
  await settle();
  assert.equal(polls[1].path, "/api/inbox?after=0");
  const file = { id: "A", name: "Ảnh thử.png", size: 120, preview: "/api/inbox/A/preview/B", download: "/api/inbox/A/download/B" };
  const documentFile = { id: "C", name: "Báo cáo.docx", size: 12000, download: "/api/inbox/C/download/D" };
  polls[1].resolve(response({ version: 2, files: [file, documentFile] }));
  await settle();
  assert.equal(phone["panel-images"].hidden, false);
  assert.equal(phone.inbox.hidden, false);
  assert.equal(phone["images-unavailable"].hidden, true);
  assert.equal(phone["inbox-count"].textContent, "2");
  const [photoRow, documentRow] = phone["inbox-files"].children;
  const [, photo, download] = photoRow.children;
  const [, document] = documentRow.children;
  assert.equal(photo.children[0].src, file.preview);
  assert.equal(photo.children[1].children[0].textContent, file.name);
  assert.equal(download.href, file.download);
  assert.equal(download.download, file.name);
  assert.equal(document.children[0].children[0].textContent, documentFile.name);
  polls[2].resolve(response({ version: 3, files: [documentFile] }));
  await settle();
  assert.equal(phone["inbox-count"].textContent, "1");
  polls[3].resolve(response({ error: "pair_required" }, 401));
  await settle();
  assert.equal(phone.inbox.hidden, true);
  assert.equal(phone["inbox-files"].children.length, 0);
});

test("incoming files preserve typing and refresh when returning to the page", async () => {
  const polls = [];
  const phone = loadPhone((path, options) => {
    if (path.endsWith("/receipt")) return response({}, 204);
    if (!path.startsWith("/api/inbox")) return response({ name: "PC", device: "iPhone", next: 1, inbox: true });
    return new Promise((resolve) => { polls.push({ options, resolve }); });
  }, pairedStorage());
  await phone.ready;
  phone.type("Đang nhập liệu");
  phone.document.hidden = true;
  phone.document.dispatch("visibilitychange");
  assert.equal(polls[0].options.signal.aborted, true);
  phone.document.hidden = false;
  phone.document.dispatch("visibilitychange");
  const file = { id: "A", name: "Tài liệu.pdf", size: 1000, download: "/api/inbox/A/download/B" };
  polls[1].resolve(response({ version: 1, files: [file] }));
  await settle();
  assert.equal(phone.draft.value, "Đang nhập liệu");
  assert.equal(phone["panel-text"].hidden, false);
  assert.equal(phone["inbox-count"].textContent, "1");
  phone["tab-images"].dispatch("click");
  assert.equal(phone["inbox-files"].children[0].children[2].download, file.name);
});

test("swiping an inbox file right reveals removal and a failed delete can be retried", async () => {
  const polls = [];
  const deletes = [];
  const phone = loadPhone((path, options) => {
    if (path.endsWith("/receipt")) return response({}, 204);
    if (!path.startsWith("/api/inbox")) return response({ name: "PC", device: "Android", next: 1, inbox: true });
    return new Promise((resolve) => {
      const calls = options.method === "DELETE" ? deletes : polls;
      calls.push({ path, options, resolve });
    });
  }, pairedStorage());
  await phone.ready;
  const first = { id: "A", name: "Một.pdf", size: 1000, download: "/api/inbox/A/download/B" };
  const second = { id: "C", name: "Hai.docx", size: 1200, download: "/api/inbox/C/download/D" };
  polls[0].resolve(response({ version: 2, files: [first, second] }));
  await settle();
  const row = phone["inbox-files"].children[0];
  const [actions, card] = row.children;
  actions.offsetWidth = 66;
  const touch = (type, x, y, pointerId = 1) => row.dispatch(type, { pointerId, pointerType: "touch", clientX: x, clientY: y });
  touch("pointerdown", 40, 10);
  touch("pointermove", 48, 125);
  touch("pointerup", 48, 125);
  assert.notEqual(row.dataset.deleteOpen, "true");
  assert.equal(card.style.transform, undefined);
  touch("pointerdown", 40, 10);
  touch("pointermove", 52, 12);
  assert.equal(card.style.transform, "translateX(12px)");
  assert.notEqual(row.dataset.deleteOpen, "true");
  touch("pointermove", 67, 16);
  assert.equal(card.style.transform, "translateX(27px)");
  touch("pointerup", 67, 16);
  assert.equal(row.dataset.deleteOpen, "true");
  assert.equal(card.style.transform, "");
  let blocked = false;
  row.dispatch("click", { detail: 1, preventDefault() { blocked = true; } });
  assert.equal(blocked, true);
  touch("pointerdown", 140, 30);
  touch("pointermove", 111, 32);
  assert.equal(card.style.transform, "translateX(37px)");
  touch("pointercancel", 111, 32);
  assert.equal(card.style.transform, "");
  assert.equal(row.dataset.deleteOpen, "true");
  touch("pointerdown", 140, 30);
  touch("pointermove", 111, 32);
  touch("pointerup", 111, 32);
  assert.equal(row.dataset.deleteOpen, "false");
  touch("pointerdown", 40, 10);
  touch("pointermove", 88, 12);
  touch("pointerup", 88, 12);
  assert.equal(row.dataset.deleteOpen, "true");
  assert.equal(deletes.length, 0);
  const remove = actions.children[0];
  assert.equal(remove.textContent, "Xóa");
  assert.equal(remove["aria-label"], "Xóa Một.pdf");
  let pending = remove.dispatch("click");
  assert.equal(deletes[0].path, "/api/inbox/A");
  assert.equal(deletes[0].options.headers.Authorization, "Bearer " + token);
  assert.equal(remove.disabled, true);
  deletes[0].resolve(response({}, 503));
  await pending;
  assert.equal(remove.disabled, false);
  assert.equal(phone["inbox-count"].textContent, "2");
  assert.match(phone["inbox-status"].textContent, /thử lại/);
  pending = remove.dispatch("click");
  deletes[1].resolve(response({}, 204));
  await pending;
  assert.equal(polls[1].options.signal.aborted, true);
  polls[1].resolve(response({ version: 2, files: [first, second] }));
  await settle();
  assert.equal(polls[2].path, "/api/inbox");
  assert.equal(phone["inbox-count"].textContent, "1");
  const [remaining] = phone["inbox-files"].children;
  assert.equal(remaining.children[2].download, second.name);
});

test("unsupported features keep their tabs with localized explanations", async () => {
  const phone = loadPhone(() => session(1), pairedStorage());
  await phone.ready;
  phone["tab-mouse"].dispatch("click");
  assert.equal(phone["panel-mouse"].hidden, false);
  assert.equal(phone["mouse-unavailable"].hidden, false);
  assert.match(phone["mouse-unavailable"].textContent, /Windows/);
  assert.equal(phone["trackpad-settings"].hidden, true);
  phone["settings-open"].dispatch("click");
  phone.language.dispatch("click");
  assert.equal(phone.labels.tabText.textContent, "Text");
  assert.equal(phone.labels.tabImages.textContent, "Files");
  assert.equal(phone.labels.tabMouse.textContent, "Mouse");
  assert.equal(phone["phone-tabs"]["aria-label"], "StatHop features");
  assert.match(phone["mouse-unavailable"].textContent, /requires a Windows computer/);
  phone["settings-close"].dispatch("click");
  phone["tab-images"].dispatch("click");
  assert.match(phone["images-unavailable"].textContent, /Update the computer app/);
});

test("media volume swipes move one step horizontally and mute follows Windows state", async () => {
  const queued = [], actions = [];
  let volume = 52, muted = false;
  const phone = loadPhone((path, options) => {
    if (path === "/api/session") return response({ name: "PC", device: "Phone", next: 1, media: true });
    if (path === "/api/media") return response({ playback: true, next: 1, volume, muted });
    assert.equal(path, "/api/media/actions");
    const { sequence, action } = JSON.parse(options.body);
    actions.push(action);
    if (action === "volume_up") volume += 2;
    if (action === "volume_down") volume -= 2;
    if (action === "mute" || action === "unmute") muted = action === "mute";
    const result = action.endsWith("mute") ? "mute_changed" : "volume_changed";
    return response({ result, next: sequence + 1, volume, muted });
  }, pairedStorage(), new Map(), { setTimeout(callback, delay) { if (delay === 0) queued.push(callback); } });
  await phone.ready;
  phone["tab-media"].dispatch("click");
  await queued.shift()();
  const area = phone["media-volume-swipe"];
  const gesture = (dx, dy, event = "pointerup") => {
    area.dispatch("pointerdown", { pointerId: 1, isPrimary: true, button: 0, clientX: 100, clientY: 100 });
    return area.dispatch(event, { pointerId: 1, clientX: 100 + dx, clientY: 100 + dy });
  };
  await gesture(5, 0);
  await gesture(30, 60);
  await gesture(60, 0, "pointercancel");
  assert.deepEqual(actions, []);
  await gesture(52, 3);
  assert.equal(phone["media-volume-level"].textContent, "54%");
  await gesture(-52, 3);
  assert.equal(phone["media-volume-level"].textContent, "52%");
  const mute = phone["media-mute"];
  await mute.dispatch("click");
  assert.equal(mute.textContent, "Bật tiếng");
  assert.equal(mute.dataset.muted, "true");
  await mute.dispatch("click");
  assert.equal(mute.textContent, "Tắt tiếng");
  assert.equal(mute.dataset.muted, "false");
  assert.equal(phone["media-volume-level"].textContent, "52%");
  assert.deepEqual(actions, ["volume_up", "volume_down", "mute", "unmute"]);
});

test("the microphone button follows the PC and hides without a microphone", async () => {
  const queued = [], actions = [];
  let micMuted = true;
  const phone = loadPhone((path, options) => {
    if (path === "/api/session") return response({ name: "PC", device: "Phone", next: 1, media: true });
    if (path === "/api/media") return response({ playback: true, next: 1, micMuted });
    const { sequence, action } = JSON.parse(options.body);
    actions.push(action);
    micMuted = action === "mic_mute";
    return response({ result: "mic_changed", next: sequence + 1, micMuted });
  }, pairedStorage(), new Map(), { setTimeout(callback, delay) { if (delay === 0 || delay === 3000) queued.push(callback); } });
  await phone.ready;
  const mic = phone["mic-mute"];
  assert.equal(mic.hidden, true);
  phone["tab-media"].dispatch("click");
  await queued.shift()();
  assert.equal(mic.hidden, false);
  assert.equal(mic.textContent, "Bật mic");
  assert.equal(mic.dataset.muted, "true");
  await mic.dispatch("click");
  assert.equal(mic.textContent, "Tắt mic");
  assert.equal(phone["media-status"].textContent, "Đã bật mic của PC.");
  await mic.dispatch("click");
  assert.equal(mic.dataset.muted, "true");
  assert.equal(phone["media-status"].textContent, "Đã tắt mic của PC.");
  assert.deepEqual(actions, ["mic_unmute", "mic_mute"]);
  // The last microphone was unplugged.
  micMuted = undefined;
  await queued.pop()();
  assert.equal(mic.hidden, true);
  assert.equal(mic.disabled, true);
});

test("tab keyboard navigation restores scroll and stays above the software keyboard", async () => {
  const phone = loadPhone(() => imageSession(), pairedStorage());
  await phone.ready;
  phone.draft.focus();
  phone.viewport.height = 444;
  phone.viewport.dispatch("resize");
  assert.equal(phone.styles.get("--phone-keyboard-inset"), "400px");
  let keptFocus = false;
  phone.send.dispatch("pointerdown", { preventDefault() { keptFocus = true; } });
  assert.equal(keptFocus, true);
  phone.window.scrollY = 180;
  phone["tab-text"].dispatch("keydown", { key: "ArrowRight" });
  assert.equal(phone["panel-images"].hidden, false);
  assert.equal(phone.document.activeElement, phone["tab-images"]);
  assert.equal(phone.styles.get("--phone-keyboard-inset"), "0px");
  assert.equal(phone.window.scrollY, 0);
  phone.window.scrollY = 70;
  phone["tab-images"].dispatch("keydown", { key: "Home" });
  assert.equal(phone["panel-text"].hidden, false);
  assert.equal(phone.window.scrollY, 180);
  phone["tab-text"].dispatch("keydown", { key: "End" });
  assert.equal(phone["panel-media"].hidden, false);
  phone["tab-media"].dispatch("keydown", { key: "ArrowRight" });
  assert.equal(phone["panel-text"].hidden, false);
  phone.viewport.height = 780;
  phone.draft.focus();
  assert.equal(phone.styles.get("--phone-keyboard-inset"), "0px");
});

test("sending an image to the configured folder leaves the text draft intact", async () => {
  const phone = loadPhone((path, request) => {
    if (path === "/api/session") return imageSession(1, false);
    assert.equal(path, "/api/images/1?target=folder&folderRevision=4");
    assert.equal(request.method, "POST");
    assert.equal(request.headers.Authorization, "Bearer " + token);
    assert.equal(request.headers["Content-Type"], undefined);
    assert.equal(request.body.get("file").name, "ảnh.png");
    return response({ result: "saved", next: 2, folder: "Ảnh dự án", filename: "ảnh (2).png" });
  }, pairedStorage());
  await phone.ready;
  assert.equal(phone["image-chat"].hidden, true);
  assert.equal(phone["destination-folder-name"].textContent, "Lưu vào Ảnh dự án");
  phone.type("Nội dung trước khi gửi ảnh");
  chooseTestImage(phone);
  assert.match(phone["image-preview"].src, /^blob:/);
  await phone["image-save"].dispatch("click");
  assert.equal(phone.draft.value, "Nội dung trước khi gửi ảnh");
  assert.equal(phone["image-preview"].hidden, true);
  assert.match(phone["image-status"].textContent, /ảnh \(2\)\.png/);
});

test("the same image can be copied for manual paste after the chat focus check fails", async () => {
  const paths = [];
  const phone = loadPhone((path) => {
    if (path === "/api/session") return imageSession();
    paths.push(path);
    return paths.length === 1 ? response({ result: "focus_changed", next: 2 }) :
      response({ result: "clipboard_ready", next: 3 });
  }, pairedStorage());
  await phone.ready;
  chooseTestImage(phone, "image/heic", "camera.heic");
  assert.match(phone["image-status"].textContent, /HEIC/);
  assert.equal(phone["image-chat"].disabled, true);
  chooseTestImage(phone);
  phone["destination-chat"].checked = true;
  phone["destination-chat"].dispatch("change");
  await phone["image-chat"].dispatch("click");
  assert.equal(phone["image-preview"].hidden, false);
  assert.equal(phone["image-copy"].hidden, false);
  await phone["image-copy"].dispatch("click");
  assert.deepEqual(paths, ["/api/images/1?target=chat", "/api/images/2?target=chat&paste=manual"]);
  assert.match(phone["image-status"].textContent, /Ctrl\+V/);
});

test("after lost confirmation a reload checks the same image operation without reuploading", async () => {
  const storage = pairedStorage();
  const first = loadPhone((path) => {
    if (path === "/api/session") return imageSession();
    throw new Error("connection lost after write");
  }, storage);
  await first.ready;
  chooseTestImage(first);
  await first["image-chat"].dispatch("click");
  assert.equal(first["image-check"].hidden, false);
  assert.equal(first["image-save"].disabled, true);
  const second = loadPhone((path, request) => {
    if (path === "/api/session") return imageSession(2);
    assert.equal(path, "/api/images/1");
    assert.equal(request.method, "GET");
    assert.equal(request.body, undefined);
    return response({ result: "paste_requested", next: 2 });
  }, storage);
  await second.ready;
  await new Promise((resolve) => setImmediate(resolve));
  assert.equal(second["image-settings"].hidden, false);
  assert.equal(second["image-check"].hidden, true);
  assert.match(second["image-status"].textContent, /Đã yêu cầu dán/);
  assert.equal(storage.has("stathop-pending-image"), false);
});

function setCleanup(phone, enabled) {
  phone["cleanup-enabled"].checked = enabled;
  phone["cleanup-enabled"].dispatch("change");
}

function editCommand(phone, value) {
  phone["quickedit-command"].value = value;
  phone["quickedit-command"].dispatch("input");
  phone["quickedit-preview"].dispatch("click");
}

function recentSession(next = 2) {
  return response({ name: "PC", device: "iPhone (1)", next, recentEditing: true });
}

function insertion(text = "Chờ hai giây nếu chưa có kết quả.", extra = {}) {
  return { available: true, text, sequence: 1, revision: 1, editable: true, undone: false, ...extra };
}

test("a fresh pairing does not show a disconnected-edit warning", async () => {
  const phone = loadPhone((path) => {
    if (path === "/api/pair") return recentSession(1);
    assert.equal(path, "/api/recent");
    return response({ available: false });
  }, new Map(), new Map(), { hash: "#" + "a".repeat(22) });
  await phone.ready;
  assert.match(phone.connection.textContent, /^Đã kết nối/u);
  assert.equal(phone["quickedit-status"].textContent, "");
});

test("a spoken edit needs preview and apply, and draft undo restores every character", async () => {
  const phone = loadPhone(() => session(1), pairedStorage());
  await phone.ready;
  const original = " Không gửi nếu chưa chờ 2 giây; giữ 12.5 ms. ";
  phone.type(original);
  editCommand(phone, "đổi hai giây thành năm giây");
  assert.equal(phone.draft.value, original);
  assert.equal(phone["quickedit-text"].textContent, " Không gửi nếu chưa chờ năm giây; giữ 12.5 ms. ");
  phone["quickedit-apply"].dispatch("click");
  assert.match(phone.draft.value, /năm giây/u);
  phone["vocabulary-undo"].dispatch("click");
  assert.equal(phone.draft.value, original);
});

test("ambiguous spoken edits require selecting an occurrence and stale previews are discarded", async () => {
  const phone = loadPhone(() => session(1), pairedStorage());
  await phone.ready;
  phone.type("Chờ hai giây rồi chờ hai giây.");
  editCommand(phone, "đổi hai giây thành năm giây");
  assert.equal(phone["quickedit-apply"].disabled, true);
  assert.equal(phone["quickedit-occurrence"].children.length, 3);
  phone["quickedit-occurrence"].value = phone["quickedit-occurrence"].children[2].value;
  phone["quickedit-occurrence"].dispatch("change");
  assert.equal(phone["quickedit-text"].textContent, "Chờ hai giây rồi chờ năm giây.");
  phone.type("Chờ hai giây rồi không gửi.");
  phone["quickedit-apply"].dispatch("click");
  assert.equal(phone.draft.value, "Chờ hai giây rồi không gửi.");
});

test("quick editing respects composition and a pending send", async () => {
  const phone = loadPhone((path) => path === "/api/session" ? session(1) : new Promise(() => {}), pairedStorage());
  await phone.ready;
  phone.type("Chờ hai giây.");
  phone["quickedit-command"].dispatch("compositionstart");
  editCommand(phone, "đổi hai giây thành năm giây");
  assert.equal(phone["quickedit-preview"].disabled, true);
  assert.equal(phone["quickedit-apply"].disabled, true);
  phone["quickedit-command"].dispatch("compositionend");
  phone.send.dispatch("click");
  editCommand(phone, "đổi hai giây thành năm giây");
  assert.equal(phone["quickedit-command"].readOnly, true);
  assert.equal(phone["quickedit-apply"].disabled, true);
  assert.equal(phone.draft.value, "Chờ hai giây.");
});

test("the most recent sent text survives clearing, reloading and draft restore undo", async () => {
  const storage = pairedStorage();
  const fetch = (path) => path === "/api/session" ? session(1) : response({ result: "sent", next: 2 });
  const phone = loadPhone(fetch, storage);
  await phone.ready;
  const original = " Không gửi nếu thiếu API key. ";
  phone.type(original);
  await phone.send.dispatch("click");
  assert.equal(phone.draft.value, "");
  const reloaded = loadPhone(fetch, storage);
  await reloaded.ready;
  assert.equal(reloaded["recent-text"].textContent, original);
  assert.equal(reloaded["recent-undo"].disabled, true);
  reloaded.type("Bản đang viết dở");
  reloaded["recent-restore"].dispatch("click");
  assert.equal(reloaded.draft.value, original);
  reloaded["vocabulary-undo"].dispatch("click");
  assert.equal(reloaded.draft.value, "Bản đang viết dở");
});

test("keyboard edits update the verified insertion and undo keeps its latest version for recovery", async () => {
  let current = insertion("Wait two seconds unless it has finished.");
  const edits = [];
  const phone = loadPhone((path, options) => {
    if (path === "/api/session") return recentSession();
    if (path === "/api/recent") return response(current);
    assert.equal(path, "/api/recent/edit");
    const edit = JSON.parse(options.body);
    edits.push(edit);
    current = { ...current, revision: current.revision + 1,
      text: edit.action === "replace" ? edit.text : current.text,
      undone: edit.action === "undo", editable: edit.action !== "undo" };
    return response({ result: "applied", ...current });
  }, pairedStorage());
  await phone.ready;
  phone["recent-restore"].dispatch("click");
  phone.type("Wait five seconds unless it has finished.");
  assert.equal(phone["recent-update"].disabled, false);
  await phone["recent-update"].dispatch("click");
  assert.equal(phone.draft.value, "");
  assert.equal(phone["recent-text"].textContent, "Wait five seconds unless it has finished.");
  await phone["recent-undo"].dispatch("click");
  assert.deepEqual(edits.map(({ action, revision }) => ({ action, revision })), [
    { action: "replace", revision: 1 }, { action: "undo", revision: 2 },
  ]);
  assert.equal(phone["recent-undo"].disabled, true);
  phone["recent-restore"].dispatch("click");
  assert.equal(phone.draft.value, "Wait five seconds unless it has finished.");
});

test("a spoken edit can start with the actual last insertion while the draft is empty", async () => {
  const phone = loadPhone((path) => path === "/api/session" ? recentSession() : response(insertion()), pairedStorage());
  await phone.ready;
  editCommand(phone, "đổi hai giây thành năm giây");
  phone["quickedit-apply"].dispatch("click");
  assert.equal(phone.draft.value, "Chờ năm giây nếu chưa có kết quả.");
  assert.equal(phone["recent-update"].hidden, false);
  assert.equal(phone["recent-update"].disabled, false);
  phone["vocabulary-undo"].dispatch("click");
  assert.equal(phone.draft.value, "");
  assert.equal(phone["recent-update"].hidden, true);
});

test("an unconfirmed native edit locks the draft and replays the same operation after reload", async () => {
  const storage = pairedStorage();
  const edits = [];
  const fetch = (path, options) => {
    if (path === "/api/session") return recentSession();
    if (path === "/api/recent") return response(insertion());
    edits.push(JSON.parse(options.body));
    if (edits.length === 1) return Promise.reject(new Error("network lost"));
    return response({ result: "applied", ...insertion(edits[0].text, { revision: 2 }) });
  };
  const phone = loadPhone(fetch, storage);
  await phone.ready;
  phone["recent-restore"].dispatch("click");
  phone.type("Chờ năm giây nếu chưa có kết quả.");
  await phone["recent-update"].dispatch("click");
  assert.equal(phone.send.disabled, true);
  assert.equal(phone.draft.readOnly, true);
  const reloaded = loadPhone(fetch, storage);
  await reloaded.ready;
  assert.equal(reloaded.send.disabled, true);
  assert.equal(reloaded["recent-retry"].hidden, false);
  assert.equal(reloaded["quickedit-settings"].hidden, true);
  assert.equal(reloaded["recent-recovery"].hidden, false);
  await reloaded["recent-retry"].dispatch("click");
  assert.deepEqual(edits[0], edits[1]);
  assert.equal(reloaded["recent-retry"].hidden, true);
  assert.equal(reloaded["recent-recovery"].hidden, true);
  assert.equal(reloaded.draft.value, "");
});

test("a safe focus refusal allows a new revision, while changed content preserves the draft", async () => {
  const edits = [];
  const phone = loadPhone((path, options) => {
    if (path === "/api/session") return recentSession();
    if (path === "/api/recent") return response(insertion());
    edits.push(JSON.parse(options.body));
    return response({ result: edits.length === 1 ? "no_focus" : "changed",
      ...insertion(undefined, { revision: edits.length + 1, editable: edits.length === 1 }) });
  }, pairedStorage());
  await phone.ready;
  phone["recent-restore"].dispatch("click");
  phone.type("Chờ năm giây nếu chưa có kết quả.");
  await phone["recent-update"].dispatch("click");
  assert.equal(phone["recent-update"].disabled, false);
  await phone["recent-update"].dispatch("click");
  assert.equal(edits[1].revision, 2);
  assert.notEqual(edits[1].operation, edits[0].operation);
  assert.equal(phone["recent-update"].disabled, true);
  assert.equal(phone.draft.value, "Chờ năm giây nếu chưa có kết quả.");
});

test("a late recent-text refresh cannot replace a newer successful send", async () => {
  let recentReads = 0;
  let resolveOld;
  const phone = loadPhone((path) => {
    if (path === "/api/session") return recentSession();
    if (path === "/api/send") return response({ result: "sent", next: 3 });
    if (++recentReads === 2) return new Promise((resolve) => { resolveOld = resolve; });
    return response(insertion(recentReads === 1 ? "Đoạn cũ" : "Đoạn mới", { sequence: recentReads === 1 ? 1 : 2 }));
  }, pairedStorage());
  await phone.ready;
  phone.checkConnection();
  await new Promise(setImmediate);
  phone.type("Đoạn mới");
  await phone.send.dispatch("click");
  resolveOld(response(insertion("Đoạn cũ")));
  await new Promise(setImmediate);
  assert.equal(phone["recent-text"].textContent, "Đoạn mới");
});

test("a revoked native edit session keeps recoverable text and disconnects the main form", async () => {
  const phone = loadPhone((path) => {
    if (path === "/api/session") return recentSession();
    if (path === "/api/recent") return response(insertion());
    return response({ error: "pair_required" }, 401);
  }, pairedStorage());
  await phone.ready;
  await phone["recent-undo"].dispatch("click");
  assert.equal(phone.send.disabled, true);
  assert.equal(phone["recent-undo"].disabled, true);
  phone["recent-restore"].dispatch("click");
  assert.equal(phone.draft.value, "Chờ hai giây nếu chưa có kết quả.");
  phone.language.dispatch("click");
  assert.equal(phone.editLabels.title.textContent, "Quick edit draft");
  assert.equal(phone["quickedit-occurrence"]["aria-label"], "Choose an occurrence");
});

test("a paired phone can send during a connection check and ignores its stale sequence", async () => {
  let finishCheck;
  let checks = 0;
  const sends = [];
  const phone = loadPhone((path, options) => {
    if (path === "/api/session") {
      if (++checks === 1) return session(1);
      return new Promise((resolve) => { finishCheck = resolve; });
    }
    assert.equal(path, "/api/send");
    sends.push(JSON.parse(options.body));
    return response({ result: "sent", next: sends.length + 1 });
  }, pairedStorage());

  await phone.ready;
  phone.type("Xin chào Việt Nam");
  phone.checkConnection();
  assert.equal(checks, 2);
  assert.equal(phone.send.disabled, false);
  await phone.send.dispatch("click");

  finishCheck(session(1));
  await new Promise(setImmediate);
  phone.type("Câu tiếp theo");
  await phone.send.dispatch("click");
  assert.deepEqual(sends, [
    { sequence: 1, text: "Xin chào Việt Nam" },
    { sequence: 2, text: "Câu tiếp theo" },
  ]);
});

test("reloading a paired tab restores the unsent draft verbatim", async () => {
  const storage = pairedStorage();
  const draft = " Hẹn ở Đà Nẵng\nlúc 8 giờ 🌱 ";
  const phone = loadPhone(() => session(1), storage);
  await phone.ready;
  phone.type(draft);

  const reloaded = loadPhone(() => session(1), storage);
  await reloaded.ready;
  assert.equal(reloaded.draft.value, draft);
  assert.equal(reloaded.draft.readOnly, false);
  assert.equal(reloaded.send.textContent, "Gửi tới PC");
  assert.equal(reloaded.send.disabled, false);
});

test("retry after reloading during a send replays the original request", async () => {
  const storage = pairedStorage();
  const text = " Hẹn gặp ở Hà Nội 🌱 ";
  const sends = [];
  const inserted = [];
  const fetch = (path, options) => {
    const next = inserted.length + 1;
    if (path === "/api/session") return session(next);
    assert.equal(path, "/api/send");
    const send = JSON.parse(options.body);
    sends.push({ ...send, authorization: options.headers.Authorization });
    if (send.sequence === next) inserted.push(send.text);
    if (sends.length === 1) return new Promise(() => {});
    return response({ result: "sent", next: inserted.length + 1 });
  };

  const phone = loadPhone(fetch, storage);
  await phone.ready;
  phone.type(text);
  phone.send.dispatch("click");
  assert.deepEqual(inserted, [text]);

  const reloaded = loadPhone(fetch, storage);
  await reloaded.ready;
  assert.equal(reloaded.draft.value, text);
  assert.equal(reloaded.draft.readOnly, true);
  assert.equal(reloaded.send.textContent, "Gửi lại");
  await reloaded.send.dispatch("click");
  assert.deepEqual(sends, [
    { sequence: 1, text, authorization: "Bearer " + token },
    { sequence: 1, text, authorization: "Bearer " + token },
  ]);
  assert.deepEqual(inserted, [text]);
  assert.equal(reloaded["feedback-title"].textContent, "Đã gửi tới máy tính");

  const reopened = loadPhone(fetch, storage);
  await reopened.ready;
  assert.equal(reopened.draft.value, "");
  assert.equal(reopened.send.disabled, true);
});

test("formatted text keeps line breaks and tabs when a lost send is retried", async () => {
  const storage = pairedStorage(), sends = [];
  const text = "Dòng đầu\n\tDòng hai 🌱";
  const fetch = (path, options) => {
    if (path === "/api/session") return response({name:"PC",next:1,formattedText:true});
    if (path === "/api/recent") return response({});
    if (path === "/api/send") {
      sends.push(JSON.parse(options.body));
      if (sends.length === 1) return new Promise(() => {});
      return response({result:"sent",next:2});
    }
    return response({},404);
  };
  const first = loadPhone(fetch, storage);
  await first.ready;
  first.type(text);
  first.send.dispatch("click");
  const reloaded = loadPhone(fetch, storage);
  await reloaded.ready;
  assert.equal(reloaded.draft.value,text);
  await reloaded.send.dispatch("click");
  assert.deepEqual(sends,[{sequence:1,text,preserveWhitespace:true},{sequence:1,text,preserveWhitespace:true}]);
});

test("formatted text is not silently flattened by an older PC or translation", async () => {
  for (const details of [{}, {formattedText:true,output:"en"}]) {
    let sends=0;
    const phone=loadPhone((path) => {
      if (path === "/api/session") return response({name:"PC",next:1,...details});
      if (path === "/api/send") sends++;
      return response({},404);
    },pairedStorage());
    await phone.ready;
    phone.type("Một\n\tHai");
    await phone.send.dispatch("click");
    assert.equal(sends,0);
    assert.equal(phone.draft.value,"Một\n\tHai");
    assert.match(phone.message.textContent,details.output ? /Giữ nguyên/ : /cập nhật/);
  }
});

test("text destination is preserved on retry and inbox works with file permission alone", async () => {
  const storage = pairedStorage();
  const text = "Một\n\tHai 🌱";
  const sends = [];
  const fetch = (path, options) => {
    if (path === "/api/session") return response({name:"PC",next:1,input:false,textInbox:true});
    if (path === "/api/send") {
      sends.push(JSON.parse(options.body));
      if (sends.length === 1) return new Promise(() => {});
      return response({result:"text_saved",next:2});
    }
    return response({},404);
  };
  const first = loadPhone(fetch, storage);
  await first.ready;
  assert.equal(first["sv-inbox"]["aria-pressed"], "true");
  assert.equal(first["sv-focus"].disabled, true);
  first.type(text);
  first.send.dispatch("click");
  const reopened = loadPhone(fetch, storage);
  await reopened.ready;
  assert.equal(reopened.draft.value, text);
  assert.equal(reopened["sv-inbox"].disabled, true);
  await reopened.send.dispatch("click");
  assert.deepEqual(sends, [
    {sequence:1,text,destination:"inbox"},
    {sequence:1,text,destination:"inbox"},
  ]);
  assert.equal(reopened.draft.value, "");
  assert.match(reopened.message.textContent, /\.txt/);
});

test("the target language is never an empty box", async () => {
  const en = { code: "en", name: "English" }, vi = { code: "vi", name: "Vietnamese", nameVi: "Tiếng Việt" };
  const shown = phone => phone["sv-output-choice"].children.map(option => option.textContent).join();
  const load = async translation => {
    const phone = loadPhone(async path => response(path === "/api/session" ? { name: "PC", next: 1, output: "original", translation } : {}), pairedStorage());
    await phone.ready;
    return phone;
  };
  const toggle = (phone, checked) => phone["sv-toggle"].dispatch("change", { target: { checked } });
  // No translator, and one whose saved language is gone.
  for (const catalog of [{ online: false }, { online: false, targets: [{ ...en, unavailable: true }] }]) {
    const phone = await load(catalog);
    assert.equal(shown(phone), "Giữ nguyên");
    assert.equal(phone["sv-output-choice"].disabled, true);
    toggle(phone, true);
    assert.equal(shown(phone), "Chưa có");
    toggle(phone, false);
    phone.language.dispatch("click");
    assert.equal(shown(phone), "Original");
    toggle(phone, true);
    assert.equal(shown(phone), "None");
    assert.equal(phone["sv-preview-button"].disabled, true);
  }
  const phone = await load({ online: true, targets: [en, vi], sources: [{ ...vi, targets: ["en"] }, { ...en, targets: ["vi"] }] });
  assert.equal(shown(phone), "English,Tiếng Việt");
  assert.equal(phone["sv-output-choice"].value, "en");
});

test("translation preview has no send side effect and retry keeps the approved text", async () => {
  const storage = pairedStorage(), previews = [], sends = [];
  const original = "Xin chào\n\tCảm ơn", translated = "Hello\n\tThank you";
  const en = {code:"en",name:"English"}, vi = {code:"vi",name:"Vietnamese"};
  const translation = {online:true,targets:[en,vi],sources:[{...vi,targets:["en"]},{...en,targets:["vi"]}]};
  const fetch = (path, options) => {
    if (path === "/api/session") return response({name:"PC",next:1,formattedText:true,translation,output:"en"});
    if (path === "/api/text/preview") {
      previews.push(JSON.parse(options.body));
      return response({text:translated});
    }
    if (path === "/api/send") {
      sends.push(JSON.parse(options.body));
      return sends.length === 1 ? new Promise(() => {}) : response({result:"sent",next:2});
    }
    return response({},404);
  };
  const phone = loadPhone(fetch, storage);
  await phone.ready;
  phone.type(original);
  phone["sv-toggle"].checked = true;
  phone["sv-toggle"].dispatch("change", {target:phone["sv-toggle"]});
  phone["sv-source-choice"].value = "vi";
  phone["sv-source-choice"].dispatch("change", {target:phone["sv-source-choice"]});
  assert.equal(phone.send.disabled, true);
  await phone["sv-preview-button"].dispatch("click");
  assert.deepEqual(previews, [{text:original,source:"vi",target:"en",destination:""}]);
  assert.equal(phone["sv-preview-result"].textContent, translated);
  assert.equal(sends.length, 0);
  assert.equal(phone["sv-swap"].disabled, false);
  phone["sv-swap"].dispatch("click");
  assert.equal(phone["sv-source-choice"].value, "en");
  assert.equal(phone["sv-output-choice"].value, "vi");
  phone["sv-swap"].dispatch("click");
  phone.type(original + " bạn");
  assert.equal(phone["sv-preview-result"].hidden, true);
  assert.equal(phone.send.disabled, true);
  phone.type(original);
  await phone["sv-preview-button"].dispatch("click");
  phone.send.dispatch("click");
  const reopened = loadPhone(fetch, storage);
  await reopened.ready;
  assert.equal(reopened.draft.value, original);
  await reopened.send.dispatch("click");
  const approved = {sequence:1,text:translated,preserveWhitespace:true,explicitText:true};
  assert.deepEqual(sends, [approved, approved]);
});

test("a revoked pairing keeps the draft and clears its pending retry", async () => {
  const storage = pairedStorage();
  const fetch = (path) => {
    if (path === "/api/session") return session(1);
    throw new TypeError("Response lost");
  };
  const phone = loadPhone(fetch, storage);
  await phone.ready;
  phone.type("Câu đang đợi");
  await phone.send.dispatch("click");
  assert.equal(phone.send.textContent, "Gửi lại");

  const reloaded = loadPhone(() => response({}, 401), storage);
  await reloaded.ready;
  assert.equal(reloaded.draft.value, "Câu đang đợi");
  assert.equal(reloaded.draft.readOnly, false);
  assert.equal(reloaded.send.textContent, "Gửi");
  assert.equal(reloaded.send.disabled, true);
  assert.match(reloaded.message.textContent, /Phiên đã ngắt/);
});

test("a first visit is in English, has no Vietnamese labels and remembers a switch to Vietnamese", async () => {
  const vietnamese = /[ăâđêôơưĂÂĐÊÔƠƯ\u00c0-\u00c3\u00c8-\u00ca\u00cc\u00cd\u00d2-\u00d5\u00d9\u00da\u00dd\u00e0-\u00e3\u00e8-\u00ea\u00ec\u00ed\u00f2-\u00f5\u00f9\u00fa\u00fd\u1ea0-\u1ef9]/;
  const preferences = new Map();
  const fetch = () => response({ name: "PC", next: 1, device: "Điện thoại (1)", deviceEn: "Phone (1)" });
  const phone = loadPhone(fetch, pairedStorage(), preferences, { savedLanguage: null });
  await phone.ready;
  assert.equal(phone.documentElement.lang, "en");
  assert.equal(phone.connection.textContent, "Connected · PC · Phone (1)");
  for (const [, id] of markup.matchAll(/\bid="([^"]+)"/g)) {
    const node = phone[id];
    if (!node || id === "language") continue;
    for (const text of [node.textContent, node["aria-label"], node.title]) {
      assert.doesNotMatch(String(text ?? ""), vietnamese, id);
    }
  }
  phone.language.dispatch("click");
  assert.equal(phone.documentElement.lang, "vi");
  assert.equal(phone.send.textContent, "Gửi tới PC");

  const reloaded = loadPhone(fetch, pairedStorage(), preferences, { savedLanguage: null });
  await reloaded.ready;
  assert.equal(reloaded.documentElement.lang, "vi");
});

test("Talk listens in English on the English page", async () => {
  let engine, checked;
  class Speech {
    processLocally = false;
    static async available(opts) { checked = opts; return "available"; }
    start() { engine = this; this.onstart(); }
    stop() { this.onend(); }
    abort() {}
  }
  const phone = loadPhone(async () => response({ name: "PC", next: 1 }), pairedStorage(), new Map(),
    { SpeechRecognition: Speech, savedLanguage: null });
  await phone.ready;
  await phone["sv-talk"].dispatch("click");
  assert.equal(checked.langs[0], "en-US");
  assert.equal(engine.lang, "en-US");
  assert.match(phone["sv-speech-status"].textContent, /Listening in English/);
});

test("English selection updates both the form and the paired device name without losing the draft", async () => {
  const storage = pairedStorage();
  const preferences = new Map();
  let device = { device: "Điện thoại (1)", deviceEn: "Phone (1)" };
  const fetch = () => response({ name: "PC", next: 1, ...device });
  const phone = loadPhone(fetch, storage, preferences);
  await phone.ready;
  phone.type("Bản nháp");
  assert.equal(phone.connection.textContent, "Đã kết nối · PC · Điện thoại (1)");

  phone.language.dispatch("click");
  assert.equal(phone.documentElement.lang, "en");
  assert.equal(phone["content-label"].textContent, "Text");
  assert.equal(phone.send.textContent, "Send to PC");
  assert.equal(phone.connection.textContent, "Connected · PC · Phone (1)");

  device = { device: "Máy công việc 🌱" };
  phone.checkConnection();
  await new Promise(setImmediate);
  assert.equal(phone.connection.textContent, "Connected · PC · Máy công việc 🌱");

  const reloaded = loadPhone(fetch, storage, preferences);
  await reloaded.ready;
  assert.equal(reloaded.documentElement.lang, "en");
  assert.equal(reloaded.draft.value, "Bản nháp");
  assert.equal(reloaded.send.textContent, "Send to PC");
});

test("translation failure preserves the original draft and retries the same send after reload", async () => {
  const storage = pairedStorage();
  const text = "Tôi sẽ gửi tài liệu.";
  const sends = [];
  const fetch = (path, options) => {
    if (path === "/api/session") return session(1);
    sends.push(JSON.parse(options.body));
    switch (sends.length) {
      case 1: return response({ result: "translation_failed", next: 1 });
      case 2: return response({ result: "translation_ready", next: 1 });
      default: return response({ result: "sent", next: 2 });
    }
  };
  const phone = loadPhone(fetch, storage);
  await phone.ready;
  phone.type(text);
  await phone.send.dispatch("click");
  assert.equal(phone.draft.value, text);
  assert.equal(phone.draft.readOnly, false);
  assert.equal(phone.send.textContent, "Gửi lại");
  assert.match(phone.message.textContent, /LibreTranslate/);

  const reloaded = loadPhone(fetch, storage);
  await reloaded.ready;
  assert.equal(reloaded.draft.value, text);
  await reloaded.send.dispatch("click");
  assert.equal(reloaded.draft.readOnly, true);
  assert.equal(reloaded.send.textContent, "Gửi lại");
  assert.match(reloaded.message.textContent, /Đã dịch xong/);
  await reloaded.send.dispatch("click");
  assert.equal(reloaded.draft.value, "");
  assert.deepEqual(sends, Array.from({ length: 3 }, () => ({ sequence: 1, text })));
});

test("editing a draft after a confirmed translation failure replaces the uninserted text", async () => {
  const sends = [];
  const phone = loadPhone((path, options) => {
    if (path === "/api/session") return session(1);
    sends.push(JSON.parse(options.body));
    return response(sends.length === 1
      ? { result: "translation_failed", next: 1 }
      : { result: "sent", next: 2 });
  }, pairedStorage());
  await phone.ready;
  phone.type("Câu thử");
  await phone.send.dispatch("click");
  phone.type("Câu đã sửa");
  assert.equal(phone.send.textContent, "Gửi tới PC");
  await phone.send.dispatch("click");
  assert.deepEqual(sends, [
    { sequence: 1, text: "Câu thử" },
    { sequence: 1, text: "Câu đã sửa" },
  ]);
});

test("share setup uses the paired session and clears credentials after disconnection", async () => {
  let active = true;
  const details = {
    link: "http://192.168.1.90:32145/#svs_share",
    url: "http://192.168.1.90:32145/api/share",
    dictation: "http://192.168.1.90:32145/api/share/dictation",
    authorization: "Bearer svs_share",
  };
  const phone = loadPhone((path, options) => {
    if (path === "/api/session") return active ? session(1) : response({}, 401);
    assert.equal(path, "/api/share/link");
    assert.equal(options.method, "POST");
    assert.equal(options.headers.Authorization, "Bearer " + token);
    return response(details);
  }, pairedStorage());

  await phone.ready;
  phone.type("Bản nháp hiện tại");
  assert.equal(phone["share-setup"].hidden, false);
  await phone["share-prepare"].dispatch("click");
  assert.equal(phone["share-settings"].hidden, false);
  assert.equal(phone["share-link"].value, details.link);
  assert.equal(phone["share-url"].value, details.url);
  assert.equal(phone["share-dictation"].value, details.dictation);
  assert.equal(phone["share-auth"].value, details.authorization);
  assert.equal(phone["share-lasting-setting"].hidden, true, "A phone that is not remembered cannot have a lasting code");

  active = false;
  phone.checkConnection();
  await new Promise(setImmediate);
  assert.equal(phone["share-setup"].hidden, true);
  assert.equal(phone["share-auth"].value, "");
  assert.equal(phone.draft.value, "Bản nháp hiện tại");
});

test("closing PC settings clears sharing details even if a pending response arrives later", async () => {
  let finish;
  const phone = loadPhone(path => path === "/api/session" ? session(1) :
    new Promise(resolve => { finish = resolve; }), pairedStorage());
  await phone.ready;
  const pending = phone["share-prepare"].dispatch("click");
  await phone["phone-settings"].dispatch("close");
  finish(response({ link:"test", url:"test", authorization:"test" }));
  await pending;
  assert.equal(phone["share-settings"].hidden, true);
  assert.equal(phone["share-auth"].value, "");
  assert.equal(phone["share-prepare"].disabled, false);
});

test("a remembered phone can switch its lasting code on and off", async () => {
  const asked = [];
  let fail = false;
  const phone = loadPhone((path, options) => {
    if (path === "/api/session") return session(1);
    const input = JSON.parse(options.body);
    asked.push(input);
    if (fail) return response({ error: "share_unavailable" }, 500);
    const code = input.lasting ? "svs_lasting" : "svs_session";
    return response({ link: "l", url: "u", dictation: "d", authorization: "Bearer " + code, canLast: true, lasting: input.lasting === true });
  }, pairedStorage());
  await phone.ready;
  await phone["share-prepare"].dispatch("click");
  assert.equal(phone["share-lasting-setting"].hidden, false);
  assert.equal(phone["share-lasting"].checked, false);
  assert.equal(phone["share-session-hint"].hidden, false);
  phone["share-lasting"].checked = true;
  await phone["share-lasting"].dispatch("change");
  assert.equal(phone["share-auth"].value, "Bearer svs_lasting");
  assert.equal(phone["share-session-hint"].hidden, true);
  fail = true;
  phone["share-lasting"].checked = false;
  await phone["share-lasting"].dispatch("change");
  assert.equal(phone["share-lasting"].checked, true, "The code still works when the PC could not end it");
  assert.match(phone["share-status"].textContent, /Hãy thử lại/);
  fail = false;
  phone["share-lasting"].checked = false;
  await phone["share-lasting"].dispatch("change");
  assert.equal(phone["share-auth"].value, "Bearer svs_session");
  assert.deepEqual(asked, [{}, { lasting: true }, { lasting: false }, { lasting: false }]);
});

for (const { name, browser, android, iphone } of [
  { name: "iPhone Safari", browser: { userAgent: "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X)" }, android: false, iphone: true },
  { name: "iPad Safari", browser: { userAgent: "Mozilla/5.0 (iPad; CPU OS 18_0 like Mac OS X)" }, android: false, iphone: true },
  { name: "iPad desktop mode", browser: { userAgent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15)", platform: "MacIntel", maxTouchPoints: 5 }, android: false, iphone: true },
  { name: "Android Chrome", browser: { userAgent: "Mozilla/5.0 (Linux; Android 15) Chrome/130.0 Mobile" }, android: true, iphone: false },
  { name: "desktop Safari", browser: { userAgent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15)", platform: "MacIntel" }, android: true, iphone: true },
]) {
  test(`share setup shows the appropriate connection details on ${name}`, async () => {
    const phone = loadPhone(() => session(1), pairedStorage(), new Map(), browser);
    await phone.ready;
    assert.equal(phone["share-setup"].hidden, false);
    assert.equal(phone["share-android"].hidden, !android);
    assert.equal(phone["share-iphone"].hidden, !iphone);
  });
}

test("switching language updates the iPhone guide while keeping credentials and the draft", async () => {
  const details = {
    link: "http://192.168.1.90:32145/#svs_share",
    url: "http://192.168.1.90:32145/api/share",
    dictation: "http://192.168.1.90:32145/api/share/dictation",
    authorization: "Bearer svs_share",
  };
  const phone = loadPhone((path) => path === "/api/session" ? session(1) : response(details),
    pairedStorage(), new Map(), { userAgent: "iPhone" });
  await phone.ready;
  phone.type("Bản nháp đang soạn");
  await phone["share-prepare"].dispatch("click");
  assert.match(phone.labels.shortcutMessage.textContent, /khóa message /);

  phone.language.dispatch("click");
  assert.equal(phone.labels.shareSetup.textContent, "Set up sending from other apps");
  assert.match(phone.labels.shortcutMessage.textContent, /messageEn/);
  assert.match(phone.labels.shortcutConfirm.textContent, /confirm/);
  assert.equal(phone["share-android"].hidden, true);
  assert.equal(phone["share-iphone"].hidden, false);
  assert.equal(phone["share-settings"].hidden, false);
  assert.equal(phone["share-url"].value, details.url);
  assert.equal(phone["share-auth"].value, details.authorization);
  assert.equal(phone.draft.value, "Bản nháp đang soạn");
  for (const [key, label] of Object.entries(phone.labels)) {
    assert.ok(label.textContent, `missing English text for ${key}`);
  }

  phone.language.dispatch("click");
  assert.equal(phone.labels.shareSetup.textContent, "Thiết lập gửi từ ứng dụng khác");
  assert.match(phone.labels.shortcutMessage.textContent, /khóa message /);
});

test("terminology is previewed and only changes the draft when explicitly applied", async () => {
  const sends = [];
  const phone = loadPhone((path, options) => {
    if (path === "/api/session") return session(sends.length + 1);
    sends.push(JSON.parse(options.body));
    return response({ result: "sent", next: sends.length + 1 });
  }, pairedStorage());
  await phone.ready;
  setCleanup(phone, false);
  const text = "Thêm api bằng type script";
  phone.type(text);
  assert.equal(phone["vocabulary-review"].hidden, false);
  assert.equal(phone["vocabulary-preview"].textContent, "Thêm API bằng TypeScript");
  assert.equal(phone.draft.value, text);
  await phone.send.dispatch("click");
  assert.equal(sends[0].text, text);

  phone.type(text);
  phone["vocabulary-apply"].dispatch("click");
  assert.equal(phone.draft.value, "Thêm API bằng TypeScript");
  assert.equal(phone["vocabulary-review"].hidden, true);
  assert.equal(phone["vocabulary-undo"].hidden, false);
  await phone.send.dispatch("click");
  assert.equal(sends[1].text, "Thêm API bằng TypeScript");
});

test("term corrections can be undone verbatim and manual edits invalidate undo", async () => {
  const storage = pairedStorage();
  const phone = loadPhone(() => session(1), storage);
  await phone.ready;
  setCleanup(phone, false);
  const text = " Giữ nguyên 2 lần, không sửa số.\nThêm api 🌱 ";
  phone.type(text);
  phone["vocabulary-apply"].dispatch("click");
  phone["vocabulary-undo"].dispatch("click");
  assert.equal(phone.draft.value, text);
  assert.equal(phone["vocabulary-undo"].hidden, true);
  const reloaded = loadPhone(() => session(1), storage);
  await reloaded.ready;
  assert.equal(reloaded.draft.value, text);

  phone["vocabulary-apply"].dispatch("click");
  phone.type("Nội dung tôi vừa sửa tay");
  assert.equal(phone["vocabulary-undo"].hidden, true);
  phone["vocabulary-undo"].dispatch("click");
  assert.equal(phone.draft.value, "Nội dung tôi vừa sửa tay");
});

test("dictation composition is never rewritten by term corrections", async () => {
  const phone = loadPhone(() => session(1), pairedStorage());
  await phone.ready;
  setCleanup(phone, false);
  phone.draft.dispatch("compositionstart");
  phone.type("Thêm api");
  assert.equal(phone["vocabulary-review"].hidden, true);
  assert.equal(phone["vocabulary-apply"].disabled, true);
  phone["vocabulary-apply"].dispatch("click");
  assert.equal(phone.draft.value, "Thêm api");
  phone.draft.dispatch("compositionend");
  assert.equal(phone["vocabulary-preview"].textContent, "Thêm API");
});

test("a custom Vietnamese-English vocabulary persists and can be disabled", async () => {
  const storage = pairedStorage();
  const preferences = new Map();
  const phone = loadPhone(() => session(1), storage, preferences);
  await phone.ready;
  setCleanup(phone, false);
  phone["vocabulary-entries"].value = "ây pi ai => API\ngi hắp => GitHub";
  phone["vocabulary-save"].dispatch("click");
  assert.match(phone["vocabulary-status"].textContent, /Đã lưu/);
  phone.type("Thêm ây pi ai lên gi hắp");
  assert.equal(phone["vocabulary-preview"].textContent, "Thêm API lên GitHub");
  const reloaded = loadPhone(() => session(1), storage, preferences);
  await reloaded.ready;
  assert.equal(reloaded["vocabulary-preview"].textContent, "Thêm API lên GitHub");

  reloaded["vocabulary-entries"].value = "";
  reloaded["vocabulary-save"].dispatch("click");
  assert.equal(reloaded["vocabulary-review"].hidden, true);
  const disabled = loadPhone(() => session(1), storage, preferences);
  await disabled.ready;
  assert.equal(disabled["vocabulary-entries"].value, "");
  disabled.type("api và type script");
  assert.equal(disabled["vocabulary-review"].hidden, true);
});

test("an invalid dictionary leaves the last valid corrections in use", async () => {
  const preferences = new Map();
  const phone = loadPhone(() => session(1), pairedStorage(), preferences);
  await phone.ready;
  setCleanup(phone, false);
  phone["vocabulary-entries"].value = "từ bị sai => CorrectTerm";
  phone["vocabulary-save"].dispatch("click");
  phone["vocabulary-entries"].value = "thiếu dấu phân cách";
  phone["vocabulary-save"].dispatch("click");
  assert.equal(phone["vocabulary-status"].dataset.state, "error");
  phone.type("Dùng từ bị sai");
  assert.equal(phone["vocabulary-preview"].textContent, "Dùng CorrectTerm");
  assert.equal(preferences.get("stathop-vocabulary"), "từ bị sai => CorrectTerm");
});

test("an unconfirmed send remains immutable after the dictionary changes and the page reloads", async () => {
  const storage = pairedStorage();
  const preferences = new Map();
  const sends = [];
  const fetch = (path, options) => {
    if (path === "/api/session") return session(1);
    sends.push(JSON.parse(options.body));
    if (sends.length === 1) throw new TypeError("Response lost");
    return response({ result: "sent", next: 2 });
  };
  const phone = loadPhone(fetch, storage, preferences);
  await phone.ready;
  setCleanup(phone, false);
  phone.type("Thêm api");
  phone["vocabulary-apply"].dispatch("click");
  await phone.send.dispatch("click");
  phone["vocabulary-entries"].value = "api => Endpoint";
  phone["vocabulary-save"].dispatch("click");
  assert.equal(phone["vocabulary-review"].hidden, true);
  phone["vocabulary-apply"].dispatch("click");
  assert.equal(phone.draft.value, "Thêm API");

  const reloaded = loadPhone(fetch, storage, preferences);
  await reloaded.ready;
  assert.equal(reloaded["vocabulary-review"].hidden, true);
  await reloaded.send.dispatch("click");
  assert.deepEqual(sends, [
    { sequence: 1, text: "Thêm API" },
    { sequence: 1, text: "Thêm API" },
  ]);
  reloaded.type("Thêm api");
  assert.equal(reloaded["vocabulary-preview"].textContent, "Thêm Endpoint");
});

test("term corrections can replace text after a confirmed translation failure", async () => {
  const sends = [];
  const phone = loadPhone((path, options) => {
    if (path === "/api/session") return session(1);
    sends.push(JSON.parse(options.body));
    return response(sends.length === 1
      ? { result: "translation_failed", next: 1 }
      : { result: "sent", next: 2 });
  }, pairedStorage());
  await phone.ready;
  setCleanup(phone, false);
  phone.type("Thêm api");
  await phone.send.dispatch("click");
  assert.equal(phone["vocabulary-review"].hidden, false);
  phone["vocabulary-apply"].dispatch("click");
  await phone.send.dispatch("click");
  assert.deepEqual(sends, [
    { sequence: 1, text: "Thêm api" },
    { sequence: 1, text: "Thêm API" },
  ]);
});

test("an oversized correction cannot bypass the draft length limit", async () => {
  const phone = loadPhone(() => session(1), pairedStorage());
  await phone.ready;
  setCleanup(phone, false);
  phone["vocabulary-entries"].value = "api => " + "A".repeat(80);
  phone["vocabulary-save"].dispatch("click");
  const text = "x".repeat(1950) + " api";
  phone.type(text);
  assert.equal(phone["vocabulary-review"].hidden, false);
  assert.equal(phone["vocabulary-limit"].hidden, false);
  assert.equal(phone["vocabulary-apply"].disabled, true);
  phone["vocabulary-apply"].dispatch("click");
  assert.equal(phone.draft.value, text);
});

test("dictionary editing still works when browser storage is unavailable", async () => {
  const preferences = new Map();
  preferences.set = () => { throw new Error("Storage disabled"); };
  const phone = loadPhone(() => session(1), pairedStorage(), preferences);
  await phone.ready;
  setCleanup(phone, false);
  phone["vocabulary-entries"].value = "ây pi ai => API";
  phone["vocabulary-save"].dispatch("click");
  assert.match(phone["vocabulary-status"].textContent, /chưa lưu được/);
  phone.type("Thêm ây pi ai");
  assert.equal(phone["vocabulary-preview"].textContent, "Thêm API");
});

// Keep regression coverage for the preserved pipeline while its public UI is hidden.
function loadPhoneWithCleanup(fetch, storage, preferences = new Map(), browser = {}) {
  return loadPhone(fetch, storage, preferences, { ...browser, showSpeechTools: true });
}

test("restoring the cleanup UI honors its default and previews an intent-preserving draft", async () => {
  const sends = [];
  const phone = loadPhoneWithCleanup((path, options) => {
    if (path === "/api/session") return session(sends.length + 1);
    sends.push(JSON.parse(options.body));
    return response({ result: "sent", next: sends.length + 1 });
  }, pairedStorage());
  await phone.ready;
  assert.equal(phone["cleanup-enabled"].checked, true);
  const text = "Ừm, thử lại ba lần, à hai lần thôi, chỉ khi timeout và không retry lỗi 400";
  const cleaned = "thử lại hai lần, chỉ khi timeout và không retry lỗi 400.";
  phone.type(text);
  assert.equal(phone["vocabulary-preview"].textContent, cleaned);
  assert.equal(phone.draft.value, text);
  await phone.send.dispatch("click");
  assert.equal(sends[0].text, text, "Send must not silently clean the draft");
  phone.type(text);
  phone["vocabulary-apply"].dispatch("click");
  assert.equal(phone.draft.value, cleaned);
  assert.equal(phone["vocabulary-review"].hidden, true);
  await phone.send.dispatch("click");
  assert.equal(sends[1].text, cleaned);
});

test("one preview combines vocabulary and speech cleanup with exact undo", async () => {
  const storage = pairedStorage();
  const phone = loadPhoneWithCleanup(() => session(1), storage);
  await phone.ready;
  const text = " Ừm, dùng type script và api nếu mã lỗi khác 400 ";
  phone.type(text);
  assert.equal(phone["vocabulary-preview"].textContent, "dùng TypeScript và API nếu mã lỗi khác 400.");
  phone["vocabulary-apply"].dispatch("click");
  phone["vocabulary-undo"].dispatch("click");
  assert.equal(phone.draft.value, text);
  const reloaded = loadPhoneWithCleanup(() => session(1), storage);
  await reloaded.ready;
  assert.equal(reloaded.draft.value, text);
});

test("cleanup preference persists and changing it only changes the preview", async () => {
  const storage = pairedStorage();
  const preferences = new Map();
  const phone = loadPhoneWithCleanup(() => session(1), storage, preferences);
  await phone.ready;
  phone.type("ừm, thêm api");
  assert.equal(phone["vocabulary-preview"].textContent, "thêm API.");
  setCleanup(phone, false);
  assert.equal(phone.draft.value, "ừm, thêm api");
  assert.equal(phone["vocabulary-preview"].textContent, "ừm, thêm API");
  const reloaded = loadPhoneWithCleanup(() => session(1), storage, preferences);
  await reloaded.ready;
  assert.equal(reloaded["cleanup-enabled"].checked, false);
  assert.equal(reloaded["vocabulary-preview"].textContent, "ừm, thêm API");
  setCleanup(reloaded, true);
  assert.equal(reloaded["vocabulary-preview"].textContent, "thêm API.");
});

test("cleanup never changes dictation during composition", async () => {
  const phone = loadPhoneWithCleanup(() => session(1), pairedStorage());
  await phone.ready;
  phone.draft.dispatch("compositionstart");
  const text = "ừm, thử ba lần, à hai lần thôi";
  phone.type(text);
  assert.equal(phone["vocabulary-review"].hidden, true);
  phone["vocabulary-apply"].dispatch("click");
  assert.equal(phone.draft.value, text);
  phone.draft.dispatch("compositionend");
  assert.equal(phone["vocabulary-preview"].textContent, "thử hai lần.");
});

test("cleanup configuration cannot rewrite an unconfirmed send, including after reload", async () => {
  const storage = pairedStorage();
  const preferences = new Map();
  const sends = [];
  const fetch = (path, options) => {
    if (path === "/api/session") return session(1);
    sends.push(JSON.parse(options.body));
    if (sends.length === 1) throw new TypeError("Response lost");
    return response({ result: "sent", next: 2 });
  };
  const phone = loadPhoneWithCleanup(fetch, storage, preferences);
  await phone.ready;
  phone.type("ừm, thử ba lần, à hai lần thôi nếu timeout");
  phone["vocabulary-apply"].dispatch("click");
  await phone.send.dispatch("click");
  setCleanup(phone, false);
  phone["vocabulary-apply"].dispatch("click");
  assert.equal(phone["vocabulary-review"].hidden, true);
  const reloaded = loadPhoneWithCleanup(fetch, storage, preferences);
  await reloaded.ready;
  assert.equal(reloaded["cleanup-enabled"].checked, false);
  assert.equal(reloaded["vocabulary-review"].hidden, true);
  await reloaded.send.dispatch("click");
  assert.deepEqual(sends, [
    { sequence: 1, text: "thử hai lần nếu timeout." },
    { sequence: 1, text: "thử hai lần nếu timeout." },
  ]);
});

test("cleanup is allowed after a confirmed translation failure", async () => {
  const sends = [];
  const phone = loadPhoneWithCleanup((path, options) => {
    if (path === "/api/session") return session(1);
    sends.push(JSON.parse(options.body));
    return response(sends.length === 1
      ? { result: "translation_failed", next: 1 }
      : { result: "sent", next: 2 });
  }, pairedStorage());
  await phone.ready;
  phone.type("ừm, thử ba lần, à hai lần thôi");
  await phone.send.dispatch("click");
  phone["vocabulary-apply"].dispatch("click");
  await phone.send.dispatch("click");
  assert.equal(sends[0].sequence, sends[1].sequence);
  assert.equal(sends[1].text, "thử hai lần.");
});

test("cleanup punctuation cannot exceed the input limit", async () => {
  const phone = loadPhoneWithCleanup(() => session(1), pairedStorage());
  await phone.ready;
  const text = "Thêm " + "a".repeat(1995);
  assert.equal(text.length, 2000);
  phone.type(text);
  assert.equal(phone["vocabulary-limit"].hidden, false);
  assert.equal(phone["vocabulary-apply"].disabled, true);
  phone["vocabulary-apply"].dispatch("click");
  assert.equal(phone.draft.value, text);
});

test("cleanup respects a custom alias before treating a spelling as a filler", async () => {
  const phone = loadPhoneWithCleanup(() => session(1), pairedStorage());
  await phone.ready;
  phone["vocabulary-entries"].value = "ờm => ORM";
  phone["vocabulary-save"].dispatch("click");
  phone.type("Dùng ờm nếu cần");
  assert.equal(phone["vocabulary-preview"].textContent, "Dùng ORM nếu cần.");
});

test("switching language keeps cleanup configuration, the draft and its suggestion", async () => {
  const phone = loadPhoneWithCleanup(() => session(1), pairedStorage());
  await phone.ready;
  const text = "ừm, thêm api";
  phone.type(text);
  const suggestion = phone["vocabulary-preview"].textContent;
  phone.language.dispatch("click");
  assert.equal(phone.labels.cleanupTitle.textContent, "Clean up speech");
  assert.equal(phone["cleanup-enabled"].checked, true);
  assert.equal(phone["vocabulary-preview"].textContent, suggestion);
  assert.equal(phone.draft.value, text);
});

test("the dashboard rail opens and preserves the text draft", async () => {
  const phone = loadPhone(async path => path === "/api/dashboard" ? response({}) :
    response({name: "PC", next: 1, dashboard: true, input: true, output: "en"}), pairedStorage(), new Map(), { orientation: 90 });
  await phone.ready;
  assert.equal(phone["mode-rail"].hidden, true);
  phone["db-host-title"].dispatch("click");
  assert.equal(phone["mode-rail"].hidden, false);
  assert.equal(phone["mode-shade"].hidden, false);
  phone["mode-shade"].dispatch("click");
  assert.equal(phone["mode-rail"].hidden, true);
  phone["db-host-title"].dispatch("click");
  phone["mode-pc"].dispatch("click");
  assert.equal(phone["phone-settings"].open, true);
  assert.equal(phone["mode-rail"].hidden, true);
  phone["settings-close"].dispatch("click");
  assert.equal(phone["phone-dashboard"].hidden, false);
  assert.equal(phone.document.activeElement, phone["db-host-title"]);
  phone["db-host-title"].dispatch("click");
  phone["mode-text"].dispatch("click");
  assert.equal(phone["phone-dashboard"].hidden, true);
  assert.equal(phone.documentElement.dataset.composer, "true");
  assert.equal(phone["sv-toggle"].checked, true);
  assert.equal(phone["sv-output"].textContent, "English");
  phone.type("Bản nháp đang nhập");
  phone["mode-dash"].dispatch("click");
  assert.equal(phone["mode-rail"].hidden, true);
  assert.equal(phone["phone-dashboard"].hidden, false);
  phone["db-host-title"].dispatch("click");
  phone["mode-text"].dispatch("click");
  assert.equal(phone.draft.value, "Bản nháp đang nhập");
  assert.equal(phone["mode-ocr"].disabled, true);
  phone["sv-clear"].dispatch("click");
  assert.equal(phone.draft.value, "");
  assert.equal(phone.send.disabled, true);
});

test("a portrait dashboard always shows the feature bar", async () => {
  const phone = loadPhone(async path => path === "/api/dashboard" ? response({}) :
    response({name: "PC", next: 1, dashboard: true, input: true}), pairedStorage(), new Map(), { orientation: 0 });
  await phone.ready;
  const shown = () => assert.deepEqual([phone["phone-dashboard"].hidden, phone["mode-rail"].hidden, phone["mode-shade"].hidden], [false, false, true]);
  shown();
  assert.equal(phone["mode-dash"].getAttribute("aria-current"), "page");
  phone["mode-pc"].dispatch("click");
  assert.equal(phone["phone-settings"].open, true);
  phone["settings-close"].dispatch("click");
  shown();
  assert.equal(phone.document.activeElement, phone["mode-pc"]);
  phone["mode-text"].dispatch("click");
  assert.equal(phone["phone-dashboard"].hidden, true);
  assert.equal(phone["mode-text"].getAttribute("aria-current"), "page");
  phone["mode-dash"].dispatch("click");
  shown();
  phone.window.orientation = 90;
  phone.window.dispatch("orientationchange");
  assert.equal(phone["mode-rail"].hidden, true);
  phone["db-host-title"].dispatch("click");
  assert.equal(phone["mode-shade"].hidden, false);
  phone.window.orientation = 0;
  phone.window.dispatch("orientationchange");
  shown();
});

test("an unsupported screen-awake browser is announced once on this phone", async () => {
  const preferences = new Map(), session = path => path === "/api/dashboard" ? response({}) : response({ name: "PC", next: 1, dashboard: true });
  const timers = [];
  const browser = {
    userAgent: "Android", playAwakeVideo() { throw new Error("Unsupported"); },
    setTimeout(callback, duration) { if (duration === 10000) timers.push(callback); return timers.length; },
  };
  const phone = loadPhone(session, pairedStorage(), preferences, browser);
  await phone.ready; await settle();
  assert.equal(phone["page-screen-awake"].hidden, false);
  assert.match(phone["page-screen-awake"].textContent, /chưa thể giữ màn hình sáng/);
  phone["page-screen-awake"].dispatch("click");
  await phone.document.dispatch("click", { isTrusted: true });
  assert.equal(phone["page-screen-awake"].hidden, true);
  assert.equal(phone["screen-awake-status"].hidden, false);

  const reopened = loadPhone(session, pairedStorage(), preferences, browser);
  await reopened.ready; await settle();
  assert.equal(reopened["page-screen-awake"].hidden, true);
  assert.equal(reopened["screen-awake-status"].hidden, false);

  const other = loadPhone(session, pairedStorage(), new Map(), browser);
  await other.ready; await settle();
  assert.equal(other["page-screen-awake"].hidden, false);
  timers.at(-1)();
  assert.equal(other["page-screen-awake"].hidden, true);
});

test("Overview follows the interface language without waiting for new data", async () => {
  const phone = loadPhone(async path => path === "/api/dashboard" ? response({ weather: { code: 3 }, hostSampleAgeMs: 0, host: { fanSource: "gpu" }, vps: { offline: true } }) :
    response({name: "PC", next: 1, dashboard: true}), pairedStorage());
  await phone.ready; await settle();
  const read = () => ["host-status", "weather-status", "fan-label", "vps-status", "timer-status"].map(id => phone["db-" + id].textContent);
  assert.deepEqual(read(), ["Trực tuyến", "Nhiều mây", "Quạt GPU", "Mất kết nối", "Tập trung · còn lại"]);
  phone.language.dispatch("click");
  assert.deepEqual(read(), ["Online", "Overcast", "GPU fan", "Disconnected", "Focus · remaining"]);
  assert.equal(phone["phone-dashboard"].lang, "en");
  phone.language.dispatch("click");
  assert.equal(phone["db-host-status"].textContent, "Trực tuyến");
});

test("additional AI sources appear below the widgets, without the calendar and CI", async () => {
  const start = new Date(Date.now() + 2 * 86400000).toISOString();
  let data = {};
  const phone = loadPhone(async path => path === "/api/dashboard" ? response(data) :
    response({name: "PC", next: 1, dashboard: true}), pairedStorage());
  await phone.ready; await settle();
  const refresh = async next => { data = next; await phone["db-refresh"].dispatch("click"); await settle(); };
  const cards = () => ["db-extras", "db-extra-ai-card"].map(id => phone[id].hidden);
  assert.deepEqual(cards(), [true, true]);
  await refresh({ extraAI: [{ name: "<img src=x>", updated: start, usage: { spentTodayUSD: 1.5, remainingUSD: 8, limitUSD: 10 } }] });
  assert.deepEqual(cards(), [false, false]);
  assert.ok(words(phone["db-extra-ai-list"]).includes("<img src=x>"));
  assert.ok(words(phone["db-extra-ai-list"]).includes("Hôm nay $1.50 · Còn $8.00 / $10.00"));
  phone.language.dispatch("click");
  assert.ok(words(phone["db-extra-ai-list"]).includes("Today $1.50 · Left $8.00 / $10.00"));
  await refresh({});
  assert.deepEqual(cards(), [true, true]);
  assert.doesNotMatch(markup, /db-ci-|db-calendar-card/);
});

const words = node => [node.textContent, ...(node.children || []).flatMap(words)].filter(Boolean);

// calendarPhone opens a phone on the calendar page at 09:42 on 23 December 2026 in Vietnam.
async function calendarPhone(agenda = {}, browser = {}) {
  const pc = {
    now: Date.parse("2026-12-23T02:42:00Z"), revision: 1, posts: [], reads: 0, answer: null, offline: false, display: {}, session: {},
    agenda: { linked: true, updated: "2026-12-23T02:40:00Z", events: [], reminders: [], countdowns: [], lead: 10, canOpen: true, ...agenda },
    weather: { temperature: 28, code: 2, days: [{ day: "2026-12-23", low: 23, high: 31, code: 2 }, { day: "2026-12-25", low: 22, high: 30, code: 61 }] },
  };
  class PhoneDate extends Date {
    constructor(...args) { super(...(args.length ? args : [pc.now])); }
    static now() { return pc.now; }
  }
  const page = () => ({ ...pc.agenda, revision: "r" + pc.revision });
  const ticks = [];
  const phone = loadPhone(async (path, options) => {
    if (pc.offline) throw new Error("offline");
    if (path === "/api/session") return response({ name: "PC", device: "iPhone", next: 1, dashboard: true, trackpad: true, media: true, ...pc.session });
    if (path === "/api/dashboard") return response({ agenda: "r" + pc.revision, weather: pc.weather, display: pc.display });
    if (path === "/api/calendar") { pc.reads++; return response(page()); }
    if (path.startsWith("/api/calendar/")) {
      pc.posts.push([path.slice(14), JSON.parse(options.body)]);
      if (pc.answer) return response(...pc.answer);
      pc.revision++;
      return response(path.endsWith("/meeting") ? { opened: true } : page());
    }
    return response({ result: "stopped" });
  }, pairedStorage(), browser.preferences, { Date: PhoneDate, setInterval(callback) { ticks.push(callback); }, ...browser });
  await phone.ready;
  await settle();
  const cal = name => phone["cal-" + name];
  cal("sheet").open = false;
  const refresh = async () => { await phone["db-refresh"].dispatch("click"); await settle(); };
  const tick = () => { for (const run of ticks) run(); };
  await refresh();
  phone["dot-calendar"].dispatch("click");
  await settle();
  const cells = () => cal("days").children.filter(cell => !cell.hidden);
  const day = number => cells().find(cell => cell.dataset.outside === "false" && cell.children[0].textContent === String(number));
  const rows = () => cal("list").children.map(row => words(row).join("|"));
  return { phone, pc, cal, refresh, tick, cells, day, rows };
}

test("the lunar calendar matches known new years, holidays and leap months", () => {
  const lunarDate = runInNewContext(readFileSync(new URL("./calendar.js", import.meta.url), "utf8") + "\nlunarDate", {});
  const at = (day, month, year) => { const l = lunarDate(day, month, year); return `${l.day}/${l.month}${l.leap ? "n" : ""}/${l.year}`; };
  for (const [solar, lunar] of [
    [[22, 1, 2023], "1/1/2023"], [[10, 2, 2024], "1/1/2024"], [[29, 1, 2025], "1/1/2025"], [[17, 2, 2026], "1/1/2026"], [[6, 2, 2027], "1/1/2027"],
    [[26, 4, 2026], "10/3/2026"], [[25, 9, 2026], "15/8/2026"], [[23, 12, 2026], "15/11/2026"], [[5, 2, 2027], "29/12/2026"],
    [[22, 3, 2023], "1/2n/2023"], [[25, 7, 2025], "1/6n/2025"], [[22, 12, 2033], "1/11n/2033"], [[17, 2, 2007], "1/1/2007"], [[21, 1, 1985], "1/1/1985"],
  ]) assert.equal(at(...solar), lunar, solar.join("/"));
});

test("the month always shows, with lunar dates and holidays, before a calendar is connected", async () => {
  const { phone, cal, cells, day, rows } = await calendarPhone({ linked: false });
  assert.equal(phone["phone-calendar"].hidden, false);
  assert.equal(phone["phone-dashboard"].hidden, true);
  assert.equal(phone.documentElement.dataset.home, "calendar");
  assert.equal(cal("month").textContent + " " + cal("year").textContent, "Tháng 12 2026");
  assert.equal(cells().length, 35);
  assert.deepEqual(cells()[0].children.slice(0, 2).map(part => part.textContent), ["30", "22"]);
  assert.equal(day(9).children[1].textContent, "1/11");
  assert.equal(day(23).children[1].textContent, "Rằm");
  assert.equal(day(23)["aria-pressed"], "true");
  assert.equal(day(25)["aria-label"], "Thứ Sáu, 25 tháng 12, Giáng sinh");
  assert.equal(cal("day-title").textContent, "Hôm nay, 23 tháng 12");
  assert.equal(cal("day-lunar").textContent, "Âm lịch 15/11 Bính Ngọ");
  assert.equal(cal("weather-range").textContent, "23°–31°");
  assert.equal(cal("link-note").hidden, false);
  assert.equal(cal("empty").hidden, true);
  assert.deepEqual(cal("countdowns").children.map(item => words(item).join("|")),
    ["9| ngày nữa|Tết Dương lịch|Thứ Sáu, 1/1/2027", "45| ngày nữa|Tết Đinh Mùi|Thứ Bảy, 6/2/2027"]);

  day(25).dispatch("click");
  assert.deepEqual(rows(), ["Giáng sinh|Ngày lễ"]);
  assert.equal(cal("today").hidden, false);
  cal("next-page").dispatch("click");
  cal("next-page").dispatch("click");
  assert.equal(cal("month").textContent, "Tháng 2");
  assert.equal(cells().length, 28);
  day(5).dispatch("click");
  assert.deepEqual(rows(), ["Giao thừa|Ngày lễ"]);
  assert.equal(cal("weather").hidden, true);
  cal("today").dispatch("click");
  assert.equal(cal("day-title").textContent, "Hôm nay, 23 tháng 12");
  assert.equal(cal("today").hidden, true);

  cal("fold").dispatch("click");
  assert.deepEqual(cells().map(cell => cell.children[0].textContent), ["21", "22", "23", "24", "25", "26", "27"]);
  cal("next-page").dispatch("click");
  assert.equal(cal("day-title").textContent, "Thứ Tư, 30 tháng 12");
});

test("lunar dates follow the language unless the PC chooses", async () => {
  const { phone, pc, cal, day, refresh } = await calendarPhone();
  pc.display = { timezone: "Europe/London" };
  await refresh();
  assert.equal(day(9).children[1].textContent, "1/11");
  phone.language.dispatch("click");
  assert.equal(cal("month").textContent, "December");
  assert.equal(day(9).children[1].textContent, "");
  assert.equal(cal("day-lunar").hidden, true);
  assert.deepEqual(cal("countdowns").children.map(item => item.children[0].children[1].textContent), ["Christmas Day", "New Year's Day"]);
  pc.display = { timezone: "Europe/London", lunar: "on" };
  await refresh();
  assert.equal(cal("day-lunar").textContent, "Lunar 15/11 Bính Ngọ");
  phone.language.dispatch("click");
  pc.display = { lunar: "off" };
  await refresh();
  assert.equal(day(9).children[1].textContent, "");
});

const meeting = { id: "00000000000000aa", title: "Giao ban", start: "2026-12-23T03:30:00Z", end: "2026-12-23T04:15:00Z", meeting: "Google Meet", lead: 10 };

test("events, all-day trips and reminders appear on their days in the clock of the phone", async () => {
  const { pc, cal, day, rows, refresh, tick } = await calendarPhone({
    events: [
      { id: "00000000000000cc", title: "<b>Đã họp</b>", start: "2026-12-23T01:00:00Z", end: "2026-12-23T02:00:00Z", place: "Phòng 2", lead: 10 }, meeting,
      { id: "00000000000000dd", title: "Ca đêm", start: "2026-12-26T15:00:00Z", end: "2026-12-26T23:00:00Z", lead: 0 },
      { id: "00000000000000bb", title: "Nghỉ lễ", start: "2026-12-30T17:00:00Z", day: "2026-12-31", days: 3, lead: 10 },
    ],
    reminders: [{ id: "1111111111111111", title: "Gửi báo giá", date: "2026-12-23", time: "16:30" }, { id: "2222222222222222", title: "Sao lưu", date: "2026-12-23", time: "08:30", done: true }],
  });
  assert.deepEqual(rows(), ["<b>Đã họp</b>|Phòng 2|08:00", "Sao lưu|08:30", "Giao ban|Google Meet|10:30", "Gửi báo giá|16:30"]);
  assert.deepEqual(cal("list").children.map(row => row.dataset.past ?? row.dataset.done), ["true", "true", "false", "false"]);
  assert.equal(cal("next-left").textContent, "Còn 48 phút");
  assert.equal(cal("next-detail").textContent, "10:30–11:15 · Google Meet");
  assert.equal(day(23)["aria-label"], "Hôm nay, 23 tháng 12, 2 sự kiện, 1 việc cần nhắc");
  assert.deepEqual(day(23).children[2].children.map(mark => mark.dataset.kind), ["event", "task"]);
  day(26).dispatch("click");
  assert.deepEqual(rows(), ["Ca đêm|22:00"]);
  assert.equal(cal("next").hidden, true);
  day(27).dispatch("click");
  assert.deepEqual(rows(), ["Ca đêm|đến 06:00"]);
  cal("next-page").dispatch("click");
  day(2).dispatch("click");
  assert.deepEqual(rows(), ["Nghỉ lễ|Cả ngày"]);
  day(3).dispatch("click");
  assert.deepEqual(rows(), []);
  assert.equal(cal("empty").hidden, false);
  cal("today").dispatch("click");

  pc.now = Date.parse("2026-12-23T03:40:00Z");
  tick();
  assert.equal(cal("next-left").textContent, "Đang diễn ra");
  const reads = pc.reads;
  await refresh();
  assert.equal(pc.reads, reads); // The board names the same revision.
  pc.display = { private: true, timezone: "Asia/Tokyo" };
  pc.agenda.events = [{ ...meeting, title: "" }];
  pc.agenda.reminders = [{ id: "1111111111111111", title: "", date: "2026-12-23", time: "16:30" }];
  pc.revision++;
  await refresh();
  await settle();
  assert.equal(pc.reads, reads + 1);
  assert.deepEqual(rows(), ["Bận|Google Meet|12:30", "Nhắc việc|16:30"]);
  // At midnight a phone on the desk moves on by itself.
  pc.now = Date.parse("2026-12-23T15:00:05Z");
  tick();
  assert.equal(cal("day-title").textContent, "Hôm nay, 24 tháng 12");
});

test("reminders and countdowns are saved on the PC, and a failure stays visible", async () => {
  const { pc, cal, rows, day } = await calendarPhone({ reminders: [{ id: "1111111111111111", title: "Gửi báo giá", date: "2026-12-23", time: "16:30" }] });
  const submit = async () => { await cal("form").dispatch("submit"); await settle(); };
  day(29).dispatch("click");
  cal("add").dispatch("click");
  assert.equal(cal("sheet").open, true);
  assert.deepEqual([cal("form-title").value, cal("form-date").value, cal("form-time").value], ["", "2026-12-29", "09:00"]);
  await submit();
  assert.equal(pc.posts.length, 0);
  assert.equal(cal("sheet-problem").hidden, false);
  cal("form-title").value = "  Gia hạn tên miền ";
  cal("times").children[1].dispatch("click");
  pc.answer = [{ error: "agenda_full" }, 409];
  await submit();
  assert.match(cal("sheet-problem").textContent, /xóa bớt/);
  assert.equal(cal("sheet").open, true);
  pc.answer = null;
  pc.agenda.reminders = [...pc.agenda.reminders, { id: "3333333333333333", title: "Gia hạn tên miền", date: "2026-12-29", time: "14:00" }];
  await submit();
  assert.deepEqual(pc.posts.at(-1), ["changes", { action: "reminder_save", id: "", title: "Gia hạn tên miền", date: "2026-12-29", time: "14:00" }]);
  assert.equal(cal("sheet").open, false);
  assert.deepEqual(rows(), ["Gia hạn tên miền|14:00"]);

  cal("add").dispatch("click");
  cal("kinds").children[1].dispatch("click");
  assert.equal(cal("form-times").hidden, true);
  cal("form-title").value = "Sinh nhật";
  cal("form-date").value = "2026-12-31";
  pc.agenda.countdowns = [{ id: "4444444444444444", title: "Sinh nhật", date: "2026-12-31" }, { id: "5555555555555555", title: "Đã qua", date: "2026-12-01" }];
  await submit();
  assert.deepEqual(pc.posts.at(-1)[1], { action: "countdown_save", id: "", title: "Sinh nhật", date: "2026-12-31" });
  assert.deepEqual(cal("countdowns").children.map(item => item.children[0].children[1].textContent), ["Sinh nhật", "Tết Dương lịch", "Tết Đinh Mùi"]);
  cal("countdowns").children[0].children[0].dispatch("click");
  assert.equal(cal("form-title").value, "Sinh nhật");
  pc.agenda.countdowns = [];
  await cal("form-delete").dispatch("click"); await settle();
  assert.deepEqual(pc.posts.at(-1)[1], { action: "countdown_delete", id: "4444444444444444" });
  assert.equal(cal("countdowns").children.length, 2);

  // A tick that the PC did not save goes back.
  cal("today").dispatch("click");
  const box = () => cal("list").children[0].children[0];
  pc.offline = true;
  box().dispatch("click");
  await settle();
  assert.equal(cal("list").children[0].dataset.done, "false");
  assert.match(cal("notice-text").textContent, /Kiểm tra kết nối/);
  pc.offline = false;
  pc.agenda.reminders = pc.agenda.reminders.map(item => ({ ...item, done: true }));
  box().dispatch("click");
  await settle();
  assert.deepEqual(pc.posts.at(-1)[1], { action: "reminder_done", id: "1111111111111111", done: true });
  assert.equal(cal("list").children[0].dataset.done, "true");
});

test("a meeting opens on the PC only with permission, and the notice can change", async () => {
  const { pc, cal, refresh } = await calendarPhone({ events: [meeting, { ...meeting, id: "00000000000000ee", title: "Không có link", meeting: undefined, start: "2026-12-23T07:00:00Z", end: "2026-12-23T08:00:00Z" }] });
  assert.equal(cal("next-open").hidden, false);
  await cal("next-open").dispatch("click");
  assert.deepEqual(pc.posts, [["meeting", { id: meeting.id }]]);
  assert.match(cal("notice-text").textContent, /Đã mở/);
  assert.equal(cal("next-open").disabled, true);
  await cal("next-open").dispatch("click");
  assert.equal(pc.posts.length, 1);
  cal("next-open").disabled = false;
  pc.answer = [{ error: "control_paused" }, 403];
  await cal("next-open").dispatch("click");
  assert.match(cal("notice-text").textContent, /tạm dừng/);
  pc.answer = null;

  cal("list").children[0].children[0].dispatch("click");
  assert.equal(cal("sheet-title").textContent, "Giao ban");
  assert.equal(cal("event-when").textContent, "Hôm nay, 23 tháng 12 · 10:30–11:15");
  assert.deepEqual(cal("leads").children.map(chip => [chip.textContent, chip["aria-pressed"]]), [["Không", "false"], ["5 phút", "false"], ["10 phút", "true"], ["30 phút", "false"]]);
  assert.equal(cal("lead-all").hidden, true);
  pc.agenda.events = [{ ...meeting, lead: 30 }];
  await cal("leads").children[3].dispatch("click"); await settle();
  assert.deepEqual(pc.posts.at(-1), ["changes", { action: "lead", id: meeting.id, minutes: 30 }]);
  assert.equal(cal("lead-all").hidden, false);
  await cal("lead-all").dispatch("click"); await settle();
  assert.deepEqual(pc.posts.at(-1), ["changes", { action: "lead", minutes: 30 }]);
  // The PC can remove the event while its sheet is open.
  pc.agenda = { ...pc.agenda, events: [], canOpen: false };
  pc.revision++;
  await refresh(); await settle();
  await cal("lead-all").dispatch("click"); await settle();
  assert.equal(cal("next").hidden, true);
  pc.agenda.events = [meeting];
  pc.revision++;
  await refresh(); await settle();
  assert.equal(cal("next").hidden, false);
  assert.equal(cal("next-open").hidden, true);
});

test("due reminders and events show once on an open phone", async () => {
  const { pc, cal, tick } = await calendarPhone({ events: [meeting], reminders: [
    { id: "1111111111111111", title: "Gọi khách", date: "2026-12-23", time: "10:00" }, { id: "2222222222222222", title: "Cũ", date: "2026-12-23", time: "09:00" }, { id: "3333333333333333", title: "Xong", date: "2026-12-23", time: "10:00", done: true }] });
  const shown = [];
  for (let minute = 0; minute < 60; minute++) {
    pc.now += 60000;
    cal("notice").hidden = true;
    tick();
    tick();
    if (!cal("notice").hidden) shown.push(cal("notice-title").textContent + "|" + cal("notice-text").textContent);
  }
  assert.deepEqual(shown, ["Gọi khách|Nhắc việc lúc 10:00", "Giao ban|10:30 · còn 10 phút · Google Meet"]);
});

test("calendar, board and control are three pages with matching dots", async () => {
  const { phone, cal } = await calendarPhone();
  const here = () => ["calendar", "board", "control"].filter(name => phone["dot-" + name].getAttribute("aria-current") === "page").join();
  const page = () => phone["phone-calendar"].hidden ? phone["phone-dashboard"].hidden ? phone.documentElement.dataset.mode : "board" : "calendar";
  assert.equal(phone["page-dots"].hidden, false);
  assert.deepEqual([page(), here()], ["calendar", "calendar"]);
  // The pages form a ring, so a swipe goes on in either direction.
  for (const [dx, want] of [[-110, "board"], [-110, "control"], [-110, "calendar"], [-110, "board"],
    [110, "calendar"], [110, "control"], [110, "board"], [110, "calendar"]]) {
    pageSwipe(phone, dx);
    await settle();
    assert.deepEqual([page(), here()], [want, want]);
  }
  phone["mode-dash"].dispatch("click");
  assert.equal(page(), "board");
  phone["db-open-calendar"].dispatch("click");
  assert.equal(page(), "calendar");
  cal("add").dispatch("click");
  pageSwipe(phone, -110);
  assert.equal(page(), "calendar"); // An open sheet keeps the page.
  cal("sheet").close();
  phone["dot-control"].dispatch("click");
  await settle();
  assert.equal(page(), "control");
  phone["mode-text"].dispatch("click");
  assert.equal(phone["page-dots"].hidden, true);
});

test("without control rights only the calendar and the board remain", async () => {
  const phone = loadPhone(async path => response(path === "/api/session" ? { name: "PC", next: 1, dashboard: true, input: false } : {}), pairedStorage());
  await phone.ready;
  assert.equal(phone["dot-control"].hidden, true);
  assert.equal(pageSwipe(phone, -110), false);
  assert.equal(phone["phone-dashboard"].hidden, false);
  pageSwipe(phone, 110);
  assert.equal(phone["phone-calendar"].hidden, false);
  assert.equal(pageSwipe(phone, 110), false); // The ring needs all three pages.
  assert.equal(phone["phone-calendar"].hidden, false);
});

test("the standard layout from the PC keeps the standard grid", async () => {
  // Go leaves out hidden when it is false.
  const widgets = [[0,0,3,2],[0,2,3,1],[0,3,3,1],[3,0,4,4],[7,0,5,2],[7,2,5,2]].map(([x, y, w, h]) => ({ x, y, w, h }));
  let layout = { revision: 1, draft: { widgets } };
  const phone = loadPhone(async path => path === "/api/dashboard" ? response({ layout }) :
    response(path === "/api/session" ? { name: "PC", next: 1, dashboard: true } : { received: true }), pairedStorage());
  const forced = [];
  phone["phone-dashboard"].toggleAttribute = (name, force) => { if (name === "data-custom-layout") forced.push(force); };
  await phone.ready; await settle();
  const apply = async draft => { layout = { revision: layout.revision + 1, draft }; await phone["db-refresh"].dispatch("click"); await settle(); };
  await apply({ widgets });
  await apply({ widgets: widgets.map((item, index) => index === 1 ? { ...item, hidden: true } : item) });
  await apply({ widgets: widgets.map((item, index) => index === 2 ? { ...item, x: 1 } : item) });
  assert.deepEqual(forced.slice(-3), [false, true, true]);
  assert.ok(forced.every(force => typeof force === "boolean"));
});

test("a dashboard-only session cannot open a restricted mode", async () => {
  const phone = loadPhone(async path => path === "/api/dashboard" ? response({}) :
    response({name:"PC", next:1, dashboard:true, input:false}), pairedStorage());
  await phone.ready;
  phone["db-host-title"].dispatch("click");
  for (const key of ["text","control","screen","ocr","files"]) {
    assert.equal(phone["mode-" + key].disabled, true);
    phone["mode-" + key].dispatch("click");
  }
  assert.equal(phone["phone-dashboard"].hidden, false);
  assert.equal(phone.send.disabled, true);
});

test("phone fullscreen is offered in landscape and exits when turned upright", async () => {
  const phone = loadPhone(path => path === "/api/dashboard" ? response({}) :
    response({ name: "PC", next: 1, dashboard: true, input: true }),
  pairedStorage(), new Map(), { userAgent: "Android", orientation: 0, pageFullscreen: true });
  await phone.ready;
  const button = phone["phone-fullscreen-open"];
  assert.equal(button.hidden, true);
  phone.window.orientation = 90;
  phone.window.dispatch("orientationchange");
  assert.equal(button.hidden, false);
  assert.equal(phone.pageFullscreenCalls.length, 0);
  button.dispatch("click");
  await settle();
  assert.equal(phone.document.fullscreenElement, phone.documentElement);
  assert.equal(phone.pageFullscreenCalls[0].navigationUI, "hide");
  assert.equal(button.hidden, true);
  phone.window.orientation = 0;
  phone.window.dispatch("orientationchange");
  assert.equal(phone.document.fullscreenElement, null);
  assert.equal(phone.fullscreenCalls.at(-1), "exit");
  assert.equal(button.hidden, true);
  assert.equal(phone["phone-dashboard"].hidden, false);
  phone["db-host-title"].dispatch("click");
  phone["mode-text"].dispatch("click");
  phone.window.orientation = 90;
  phone.window.dispatch("orientationchange");
  assert.equal(button.hidden, true);
  assert.equal(phone["phone-fullscreen-settings-action"].hidden, false);
});

for (const supported of [false, true]) {
  test(supported ? "dashboard fullscreen rejection removes the button" : "dashboard has no address-bar help button on iPhone", async () => {
    const phone = loadPhone(path => path === "/api/dashboard" ? response({}) :
      response({ name: "PC", next: 1, dashboard: true }),
    pairedStorage(), new Map(), {
      userAgent: supported ? "Android" : "iPhone", orientation: 90, pageFullscreen: supported,
      enterPageFullscreen: async () => { throw new Error("Fullscreen denied"); },
    });
    await phone.ready;
    const button = phone["phone-fullscreen-open"];
    assert.equal(phone["phone-dashboard"].hidden, false);
    assert.equal(button.hidden, !supported);
    if (supported) {
      button.dispatch("click");
      await settle();
      assert.equal(phone.pageFullscreenCalls.length, 1);
    }
    assert.equal(button.hidden, true);
    assert.equal(phone["phone-dashboard"].hidden, false);
    assert.equal(phone["phone-display-settings"].hidden, false);
  });
}

test("the workspace follows phone orientation and keeps the bottom bar when a portrait keyboard opens", async () => {
  const phone = loadPhone(path => path === "/api/dashboard" ? response({}) :
    response({name:"PC",next:1,dashboard:true,media:true,input:true}),
  pairedStorage(), new Map(), {
    userAgent: "Android", screenOrientation: "portrait-primary", viewportLandscape: true,
  });
  await phone.ready;
  assert.equal(phone["mode-rail"].hidden, false);
  phone["db-host-title"].dispatch("click");
  phone["mode-control"].dispatch("click");
  assert.equal(phone.documentElement.dataset.mode, "control");
  assert.equal(phone.documentElement.dataset.modeRail, "bottom");
  phone.window.screen.orientation.type = "landscape-primary";
  phone.window.dispatch("orientationchange");
  assert.equal(phone.documentElement.dataset.modeRail, "side");
  assert.equal(phone.documentElement.dataset.mode, "control");
  phone["mode-text"].dispatch("click");
  phone.type("Bản nháp khi xoay");
  phone.draft.focus();
  phone.window.screen.orientation.type = "portrait-primary";
  phone.viewport.height = 310;
  phone.viewport.dispatch("resize");
  assert.equal(phone.documentElement.dataset.draftKeyboard, "true");
  assert.equal(phone.documentElement.dataset.modeRail, "bottom");
  assert.equal(phone.draft.value, "Bản nháp khi xoay");
});

test("returning upright while fullscreen permission is pending exits as soon as it is granted", async () => {
  let grant;
  const activation = { isActive: true };
  const phone = loadPhone(path => path === "/api/dashboard" ? response({}) :
    response({ name: "PC", next: 1, dashboard: true }),
  pairedStorage(), new Map(), {
    userAgent: "Android", orientation: 0, pageFullscreen: true, userActivation: activation,
    enterPageFullscreen: () => new Promise(resolve => { grant = resolve; }),
  });
  await phone.ready;
  phone.window.orientation = 90;
  phone.window.dispatch("orientationchange");
  assert.equal(phone.pageFullscreenCalls.length, 1);
  phone.window.orientation = 0;
  phone.window.dispatch("orientationchange");
  grant();
  await settle();
  assert.equal(phone.document.fullscreenElement, null);
  assert.equal(phone["phone-fullscreen-open"].hidden, true);
});

test("installed iPhone web app offers the browser address in portrait and can pair with a copied link", async () => {
  const code = "S".repeat(22);
  const calls = [];
  const phone = loadPhone((path, request) => {
    calls.push(path);
    if (path === "/api/pair") assert.equal(JSON.parse(request.body).code, code);
    return response({ name: "PC", next: 1, dashboard: true });
  }, new Map(), new Map(), { userAgent: "iPhone", standalone: true, orientation: 90 });
  await phone.ready;
  assert.equal(phone["phone-fullscreen-open"].hidden, true);
  assert.equal(phone["phone-browser-address"].hidden, true);
  assert.equal(phone["app-pair"].hidden, false);
  for (const link of [
    "http://other.invalid/#" + code,
    "http://192.168.1.90:32145/?code=unsafe#" + code,
    "http://user:password@192.168.1.90:32145/#" + code,
  ]) {
    phone["app-pair-link"].value = link;
    await phone["app-pair"].dispatch("submit");
    assert.match(phone["app-pair-error"].textContent, /ghép đôi/);
    assert.deepEqual(calls, []);
  }
  phone["app-pair-link"].value = "http://192.168.1.90:32145/#" + code;
  await phone["app-pair"].dispatch("submit");
  assert.ok(calls.includes("/api/pair"));
  assert.equal(phone["app-pair-link"].value, "");
  assert.equal(phone["app-pair"].hidden, true);
  assert.equal(phone["phone-dashboard"].hidden, false);
  phone.window.orientation = 0;
  phone.window.dispatch("resize");
  assert.equal(phone["phone-browser-address"].hidden, false);
  assert.equal(phone["phone-address"].value, "http://192.168.1.90:32145/");
});

const enter = async (phone, digits) => {
  phone["pair-confirm-code"].value = digits;
  phone["pair-confirm"].dispatch("submit");
  await settle();
};

test("a phone that opened the address by hand pairs with the six digits", async () => {
  const claims = [], storage = new Map();
  const answers = [
    [{ error: "pair_code_wrong", left: 4 }, 403], "offline", [{ error: "pair_expired" }, 410],
    [{ name: "PC", device: "Android", next: 1, remembered: true }, 200],
  ];
  const phone = loadPhone(async (path, request) => {
    if (path === "/api/session") return response({ error: "unauthorized" }, 401);
    if (path !== "/api/pair") return response({});
    claims.push(JSON.parse(request.body));
    const answer = answers.shift();
    if (answer === "offline") throw new Error("offline");
    return response(...answer);
  }, storage, new Map(), { userAgent: "Android" });
  await phone.ready;
  assert.equal(phone.connection.dataset.state, "");
  assert.equal(phone["pair-confirm"].hidden, false);
  assert.match(phone["pair-confirm-label"].textContent, /Không quét được/);
  await enter(phone, "12 34");
  assert.equal(claims.length, 0);
  for (const [digits, problem] of [["111 111", /Còn 4 lần/], ["222222", /Wi-Fi/], ["333333", /không còn dùng được/]]) {
    await enter(phone, digits);
    assert.match(phone["pair-confirm-error"].textContent, problem);
    assert.equal(phone["pair-confirm"].hidden, false);
    // After a lost answer the phone keeps its token, because the PC may have accepted it.
    assert.equal(Boolean(storage.get("stathop-session")), digits === "222222");
  }
  await enter(phone, "482 913");
  assert.deepEqual(claims.map(claim => claim.code), ["111111", "222222", "333333", "482913"]);
  assert.equal(phone.connection.dataset.state, "ready");
  assert.equal(phone["pair-confirm"].hidden, true);
  assert.equal(phone["pair-confirm-error"].textContent, "");
  assert.equal(storage.get("stathop-session"), claims[3].token);
});

test("typed digits still lead to the confirmation when the PC asks for it", async () => {
  const claims = [];
  const phone = loadPhone(async (path, request) => {
    if (path !== "/api/pair") return response({});
    claims.push(JSON.parse(request.body));
    return claims.length === 1 ? response({ confirm: true }, 202) : response({ name: "PC", device: "Android", next: 1 });
  }, new Map(), new Map(), { userAgent: "Android" });
  await phone.ready;
  await enter(phone, "482913");
  assert.equal(phone["connection-title"].textContent, "Nhập mã xác nhận");
  await enter(phone, "654321");
  assert.deepEqual(claims.map(claim => [claim.code, claim.confirm]), [["482913", undefined], ["482913", "654321"]]);
  assert.equal(claims[0].token, claims[1].token);
  assert.equal(phone.connection.dataset.state, "ready");
});

test("an address typed by hand moves to the PC's name before it asks for digits", async () => {
  const moved = [];
  const phone = loadPhone(() => response(addresses), new Map(), new Map(), { userAgent: "iPhone", moved });
  await phone.ready;
  assert.deepEqual(moved, [addresses.name + "/"]);
  const icon = [];
  await loadPhone(() => response(addresses), new Map(), new Map(), { userAgent: "iPhone", standalone: true, moved: icon }).ready;
  assert.deepEqual(icon, [], "a Home Screen icon left its own address");
});

const addresses = { name: "http://stathop-0123456789abcdef.local:32145", direct: "http://192.168.1.90:32145" };

test("a phone that can look up the PC's name moves there with its unused pairing code", async () => {
  const code = "M".repeat(22), calls = [], moved = [];
  const phone = loadPhone(path => {
    calls.push(path);
    return response(addresses);
  }, new Map(), new Map(), { userAgent: "iPhone", hash: "#" + code, search: "?view=features", moved });
  await phone.ready;
  assert.deepEqual(moved, [addresses.name + "/?view=features#" + code]);
  assert.deepEqual(calls, ["/api/address", addresses.name + "/api/address"]);
  // A check that starts while the browser leaves must not use the code here.
  phone.document.dispatch("visibilitychange");
  await settle();
  assert.equal(calls.length, 2);
});

test("a phone that cannot use the PC's name pairs at the IP address", async () => {
  for (const [atName, about] of [
    [() => { throw new Error("name not resolved"); }, "Android 11 and older"],
    [() => response({ name: addresses.name, direct: "http://192.168.1.77:32145" }), "another PC answers"],
    [() => response(null), "a page that is not StatHop"],
  ]) {
    const code = "N".repeat(22), pairs = [], moved = [];
    const phone = loadPhone((path, request) => {
      if (path === "/api/address") return response(addresses);
      if (path.startsWith(addresses.name)) return atName();
      if (path === "/api/pair") pairs.push(JSON.parse(request.body).code);
      return response({ name: "PC", device: "Android", next: 1, remembered: true });
    }, new Map(), new Map(), { userAgent: "Android", hash: "#" + code, moved });
    await phone.ready;
    assert.deepEqual(pairs, [code], about);
    assert.deepEqual(moved, [], about);
    assert.equal(phone.connection.dataset.state, "ready", about);
  }
});

test("a phone remembered at the IP address stays there when it scans a new code", async () => {
  const nacl = { sign: { keyPair: { fromSeed: () => ({ publicKey: new Uint8Array(32), secretKey: new Uint8Array(64) }) } } };
  const calls = [], moved = [];
  const phone = loadPhone(path => {
    calls.push(path);
    return response({ name: "PC", device: "Android", next: 1, remembered: true });
  }, new Map(), new Map([["stathop-remembered-key-v1", "A".repeat(43)]]), { userAgent: "Android", hash: "#" + "R".repeat(22), moved, nacl });
  await phone.ready;
  assert.ok(calls.includes("/api/pair"));
  assert.ok(!calls.includes("/api/address"));
  assert.deepEqual(moved, []);
});

test("Home Screen opened at the PC's name accepts a link with the IP address of the same PC", async () => {
  const code = "K".repeat(22), pairs = [];
  let known = { ...addresses, direct: "http://192.168.1.12:32145" };
  const phone = loadPhone((path, request) => {
    if (path === "/api/address") return response(known);
    if (path === "/api/pair") pairs.push(JSON.parse(request.body).code);
    return response({ name: "PC", next: 1, remembered: true });
  }, new Map(), new Map(), { userAgent: "iPhone", standalone: true, origin: addresses.name });
  await phone.ready;
  phone["app-pair-link"].value = addresses.direct + "/#" + code;
  await phone["app-pair"].dispatch("submit");
  assert.deepEqual(pairs, []);
  assert.match(phone["app-pair-error"].textContent, /địa chỉ khác/);
  known = addresses;
  await phone["app-pair"].dispatch("submit");
  assert.deepEqual(pairs, [code]);
  assert.equal(phone["app-pair"].hidden, true);
});

test("Home Screen can retry a copied QR after a lost response without replacing its pairing attempt", async () => {
  const code = "H".repeat(22);
  const link = "http://192.168.1.90:32145/#" + code;
  const attempts = [];
  const phone = loadPhone((path, request) => {
    if (path === "/api/session") throw new Error("previous connection unavailable");
    if (path === "/api/pair") {
      const input = JSON.parse(request.body);
      attempts.push(input);
      if (attempts.length === 1) throw new Error("pairing acknowledgement lost");
      return response({ name: "PC", next: 1, remembered: true });
    }
    return response({});
  }, pairedStorage(), new Map(), { userAgent: "iPhone", standalone: true });
  await phone.ready;
  assert.equal(phone["app-pair"].hidden, false);
  assert.equal(phone["app-pair-origin"].textContent, "http://192.168.1.90:32145");
  phone["app-pair-link"].value = link;
  await phone["app-pair"].dispatch("submit");
  assert.equal(phone["app-pair"].hidden, false);
  assert.equal(phone["app-pair-link"].value, link);
  assert.match(phone["app-pair-error"].textContent, /thử lại/);
  await phone["app-pair"].dispatch("submit");
  assert.equal(attempts.length, 2);
  assert.equal(attempts[0].code, code);
  assert.equal(attempts[0].token, attempts[1].token);
  assert.equal(phone["app-pair"].hidden, true);
  assert.equal(phone["app-pair-link"].value, "");
  assert.match(phone["remembered-hint"].textContent, /biểu tượng StatHop/);
});

test("Home Screen distinguishes a changed address and a used QR without hiding the form", async () => {
  const code = "J".repeat(22);
  let pairs = 0;
  const phone = loadPhone((path) => {
    if (path === "/api/pair") pairs++;
    return response({ error: "pair_expired" }, 410);
  }, new Map(), new Map(), { userAgent: "iPhone", standalone: true });
  await phone.ready;
  phone["app-pair-link"].value = "http://192.168.1.91:32145/#" + code;
  await phone["app-pair"].dispatch("submit");
  assert.equal(pairs, 0);
  assert.match(phone["app-pair-error"].textContent, /địa chỉ khác/);
  phone["app-pair-link"].value = "http://192.168.1.90:32145/#" + code;
  await phone["app-pair"].dispatch("submit");
  assert.equal(pairs, 1);
  assert.equal(phone["app-pair"].hidden, false);
  assert.match(phone["app-pair-error"].textContent, /đã dùng hoặc hết hạn/);
});

function pageSwipe(phone, dx, dy = 0, { target = phone["phone-dashboard"], cancel, pinch, afterStart } = {}) {
  const start = { identifier: 1, clientX: 260, clientY: 160 };
  const end = { ...start, clientX: start.clientX + dx, clientY: start.clientY + dy };
  phone.document.dispatch("touchstart", { target, touches: [start] });
  afterStart?.();
  if (pinch) phone.document.dispatch("touchstart", { target, touches: [start, { identifier: 2 }] });
  if (cancel) phone.document.dispatch("touchcancel", { target, touches: [] });
  phone.document.dispatch("touchmove", { target, touches: [end] });
  let prevented = false;
  phone.document.dispatch("touchend", {
    target, cancelable: true, touches: [], changedTouches: [end], preventDefault() { prevented = true; },
  });
  return prevented;
}

test("the VPS stack picks a server by ID, keeps its readings separate, and handles both swipe directions", async () => {
  const updated = new Date().toISOString();
  const alpha = {id:"alpha", label:"Máy sản xuất", updated, cpu:24, cpuHistory:[20,24], pingMS:11, services:{nginx:1}};
  const beta = {id:"beta", label:"Máy thử", updated, cpu:68, cpuHistory:[63,68], pingMS:44, services:{nginx:0}};
  const gamma = {id:"gamma", label:"Máy sao lưu", updated, cpu:17, cpuHistory:[22,17]};
  let snapshot = {vps:alpha, vpsList:[alpha,beta,gamma]};
  let unavailable = false;
  const phone = loadPhone(path => {
    if (path === "/api/dashboard") {
      if (unavailable) throw new Error("network");
      return response(snapshot);
    }
    return response({name:"PC",next:1,dashboard:true,input:true,media:true});
  }, pairedStorage());
  await phone.ready;
  await settle();
  const el = name => phone["db-" + name];
  const stack = el("vps-stack");
  function stroke(dx, dy, cancel = false) {
    const start = {identifier:1, clientX:200, clientY:140};
    const end = {...start, clientX:start.clientX + dx, clientY:start.clientY + dy};
    stack.dispatch("touchstart", {touches:[start]});
    if (cancel) stack.dispatch("touchcancel");
    stack.dispatch("touchmove", {touches:[end],cancelable:true});
    stack.dispatch("touchend", {touches:[],changedTouches:[end],cancelable:true});
  }
  assert.equal(stack.dataset.layers, "3");
  assert.equal(el("vps-index").textContent, "1/3");
  const before = el("cpu-line").points;
  stroke(-100, 4);
  stroke(0, -20);
  stroke(0, -60, true);
  assert.equal(el("vps-index").textContent, "1/3");
  stroke(5, -60);
  assert.equal(el("vps-index").textContent, "2/3");
  assert.equal(el("vps-name").textContent, "Máy thử");
  assert.equal(el("vps-cpu").textContent, "68%");
  assert.equal(el("ping").textContent, "44ms");
  assert.notEqual(el("cpu-line").points, before);
  assert.equal(el("nginx-dot").dataset.status, "down");
  snapshot.vpsList = [gamma, alpha, {...beta,cpu:71}];
  await el("refresh").dispatch("click");
  assert.equal(el("vps-index").textContent, "3/3");
  assert.equal(el("vps-cpu").textContent, "71%");
  unavailable = true;
  await el("refresh").dispatch("click");
  assert.equal(el("vps-name").textContent, "Máy thử");
  assert.equal(el("vps-status").textContent, "Đã cũ");
  stroke(0, 66);
  assert.equal(el("vps-name").textContent, "Máy sản xuất");
  unavailable = false;
  snapshot = {vps:alpha};
  await el("refresh").dispatch("click");
  assert.equal(el("vps-nav").hidden, true);
  assert.equal(stack.dataset.layers, undefined);
  assert.equal(el("vps-cpu").textContent, "24%");
});

test("horizontal swipes switch between Dashboard and Control and release the trackpad on return", async () => {
  const actions = [];
  const phone = loadPhone(async path => {
    if (path === "/api/session") {
      return response({ name: "PC", next: 1, input: true, dashboard: true, trackpad: true });
    }
    if (path === "/api/dashboard") return response({});
    actions.push(path);
    return response(path.endsWith("/start") ? { result: "active", next: 1, leaseMs: 2500 } : { result: "stopped" });
  }, pairedStorage());
  await phone.ready;
  phone.type("Giữ bản nháp");
  for (const [x,y,options] of [[-35,0], [35,0], [-90,85], [-120,0,{ pinch: true }], [-120,0,{ cancel: true }]]) {
    assert.equal(pageSwipe(phone,x,y,options), false);
    assert.equal(phone["phone-dashboard"].hidden, false);
  }
  assert.equal(pageSwipe(phone,-110), true);
  await settle();
  assert.equal(phone.documentElement.dataset.mode, "control");
  assert.equal(phone["phone-dashboard"].hidden, true);
  assert.equal(phone["trackpad-area"].dataset.active, "true");
  assert.equal(actions.at(-1), "/api/trackpad/start");
  const reserved = selector => ({ closest: selectors => selectors.includes(selector) });
  for (const surface of ["#trackpad-area", "#media-volume", "#trackpad-options"]) {
    assert.equal(pageSwipe(phone,110,0,{ target: reserved(surface) }), false);
    assert.equal(phone["trackpad-area"].dataset.active, "true");
  }
  assert.equal(pageSwipe(phone,110,0,{ target: reserved("#mode-rail") }), true);
  await settle();
  assert.equal(phone["phone-dashboard"].hidden, false);
  assert.equal(phone["mode-dash"].getAttribute("aria-current"), "page");
  assert.equal(phone["trackpad-area"].dataset.active, "false");
  assert.equal(actions.at(-1), "/api/trackpad/stop");
  assert.equal(phone.draft.value, "Giữ bản nháp");
  // Going on from Control to the calendar also releases the trackpad.
  pageSwipe(phone,-110);
  await settle();
  assert.equal(phone["trackpad-area"].dataset.active, "true");
  for (const surface of ["#trackpad-area", "#media-volume"]) {
    assert.equal(pageSwipe(phone,-110,0,{ target: reserved(surface) }), false);
  }
  assert.equal(pageSwipe(phone,-110,0,{ target: reserved("#mode-rail") }), true);
  await settle();
  assert.equal(phone["phone-calendar"].hidden, false);
  assert.equal(phone["trackpad-area"].dataset.active, "false");
  assert.equal(actions.at(-1), "/api/trackpad/stop");
});

test("swipes honor media-only access, open dialogs and a connection lost mid-gesture", async () => {
  for (const media of [false, true]) {
    const phone = loadPhone(async path => {
      if (path === "/api/session") return response({ name: "PC", next: 1, dashboard: true, input: false, media });
      return response({});
    }, pairedStorage());
    await phone.ready;
    assert.equal(pageSwipe(phone,-100), media);
    assert.equal(phone["phone-dashboard"].hidden, media);
    if (!media) continue;
    phone["mode-pc"].dispatch("click");
    assert.equal(pageSwipe(phone,100), false);
    phone["settings-close"].dispatch("click");
    assert.equal(pageSwipe(phone,100), true);
    assert.equal(pageSwipe(phone,-100,0,{ afterStart: () => phone.window.dispatch("offline") }), false);
    assert.equal(phone.documentElement.dataset.control, "false");
  }
});

test("rail separates OCR from files and keeps the draft and selected batch across settings", async () => {
  const capabilities = {name:"PC", next:1, input:true, dashboard:true,
    documents:{maxBytes: 20971520, formats:[".pdf"], next:1},
    images:{maxBytes: 20971520, formats:["image/png"], next:1}};
  const phone = loadPhone(async path => path === "/api/dashboard" ? response({}) : response(capabilities), pairedStorage());
  await phone.ready;
  phone["db-host-title"].dispatch("click");
  phone["mode-text"].dispatch("click");
  phone.type("Giữ bản nháp");
  phone["mode-files"].dispatch("click");
  chooseTestImage(phone);
  const rows = phone["image-queue"].children;
  phone["mode-ocr"].dispatch("click");
  assert.equal(phone["panel-images"].hidden, true);
  assert.equal(phone["panel-ocr"].hidden, false);
  assert.equal(phone["scan-panel"].hidden, false);
  assert.equal(phone["mode-ocr"]["aria-current"], "page");
  phone["mode-pc"].dispatch("click");
  phone["settings-close"].dispatch("click");
  assert.equal(phone.document.activeElement, phone["mode-pc"]);
  phone["mode-files"].dispatch("click");
  assert.equal(phone["image-queue"].children, rows);
  assert.equal(phone["panel-ocr"].hidden, true);
  assert.equal(phone["mode-rail"].hidden, false);
  assert.equal(phone["phone-tabs"].hidden, true);
  phone["mode-text"].dispatch("click");
  assert.equal(phone.draft.value, "Giữ bản nháp");
});

test("offline rail locks actions and re-evaluates permissions when reconnecting", async () => {
  const requests = [];
  let rights = {input:true, documents:{maxBytes:20971520, next:1, formats:[".pdf"]}};
  const phone = loadPhone(async path => {
    requests.push(path);
    return response({name:"PC", next:1, ...rights});
  }, pairedStorage());
  await phone.ready;
  phone.type("Bản nháp chưa gửi");
  phone.window.dispatch("offline");
  assert.equal(phone["pc-reconnect"].hidden, false);
  assert.equal(phone.send.disabled, true);
  for (const item of ["ocr","control","screen","files","text","dash"]) {
    assert.equal(phone["mode-" + item].disabled, true);
    phone["mode-" + item].dispatch("click");
  }
  assert.deepEqual(requests, ["/api/session"]);
  rights = {input:false, images:{maxBytes:20971520, next:1, formats:["image/png"]}};
  await phone.window.dispatch("online");
  assert.equal(phone["panel-images"].hidden, false);
  assert.equal(phone["mode-text"].disabled, true);
  assert.equal(phone["pc-reconnect"].hidden, true);
  assert.equal(phone.draft.value, "Bản nháp chưa gửi");
  assert.equal(phone.send.disabled, true);
});

test("the screen tab opens from the board and rests the trackpad", async () => {
  const phone = loadPhone(async path => path === "/api/dashboard" ? response({}) :
    response({name:"PC", next:1, dashboard:true, input:true, trackpad:true, screen:"off"}), pairedStorage());
  await phone.ready;
  phone["db-host-title"].dispatch("click");
  assert.equal(phone["screen-view"].hidden, true);
  assert.equal(phone["mode-screen"].disabled, false);
  phone["mode-screen"].dispatch("click");
  await settle();
  assert.equal(phone["screen-view"].hidden, false);
  assert.equal(phone["panel-mouse"].hidden, true);
  assert.equal(phone["trackpad-area"].dataset.active, "false");
  assert.equal(phone["mode-screen"]["aria-current"], "page");
  // The page tells where to switch it on instead of offering a view.
  assert.equal(phone["screen-again"].hidden, true);
  phone.window.dispatch("offline");
  assert.equal(phone["screen-view"].hidden, false);
  await phone.window.dispatch("online");
  phone["mode-control"].dispatch("click");
  await settle();
  assert.equal(phone["screen-view"].hidden, true);
  assert.equal(phone["panel-mouse"].hidden, false);
});

test("trackpad options release an active mouse and only restart it on closing", async () => {
  const page = fullscreenPhone();
  await page.ready;
  await page["mode-control"].dispatch("click");
  await settle();
  page["trackpad-tune"].dispatch("click");
  await settle();
  assert.equal(page["trackpad-options"].hidden, false);
  assert.equal(page["trackpad-area"].dataset.active, "false");
  assert.equal(page.mouseCalls.at(-1).path, "/api/trackpad/stop");
  page["trackpad-tune"].dispatch("click");
  await settle();
  assert.equal(page["trackpad-options"].hidden, true);
  assert.equal(page.mouseCalls.at(-1).path, "/api/trackpad/start");
});

test("the transfer panel exposes both directions and respects receive-only sessions", async () => {
  for (const send of [false, true]) {
    const phone = loadPhone(async path => {
      if (path === "/api/inbox") return new Promise(() => {});
      const session = await imageSession().json();
      return response({next:1, name:"PC", input:false, inbox:true, images:send ? session.images : undefined});
    }, pairedStorage());
    await phone.ready;
    phone["mode-files"].dispatch("click");
    assert.equal(phone["panel-images"].hidden, false);
    assert.equal(phone.inbox.hidden, false);
    assert.equal(phone["file-outbound"].hidden, !send);
    assert.equal(phone["upload-block"].hidden, !send);
    assert.equal(phone["panel-images"].dataset.receiveOnly, String(!send));
    assert.equal(phone["mode-ocr"].disabled, true);
  }
});

test("closing draft tools and re-opening Text preserves the draft and PC output choice", async () => {
  const phone = loadPhone(async () => response({name:"PC", next:1, output:"en", input:true}),
    pairedStorage(), new Map([["stathop-speech-tools", "on"]]));
  await phone.ready;
  phone.type("Văn bản để kiểm tra");
  assert.equal(phone["sv-toggle"].checked, true);
  assert.equal(phone["sv-output"].textContent, "English");
  assert.equal(phone["sv-translation-hint"].hidden, false);
  phone["sv-input"].dispatch("click");
  assert.equal(phone["draft-tools"].open, true);
  phone["draft-tools-close"].dispatch("click");
  assert.equal(phone.draft.value, "Văn bản để kiểm tra");
});

test("a lost media reply allows a receipt check on reconnect without replay", async () => {
  const queued = [], actions = [];
  const phone = loadPhone(async (path, options) => {
    if (path === "/api/session") return response({name:"PC", next:1, media:true});
    if (path === "/api/media") return response({playback:true, next:1});
    actions.push([path, options.method || "GET"]);
    if (path === "/api/media/actions") throw new Error("lost");
    return response({result:"requested",next:2});
  }, pairedStorage(), new Map(), {setTimeout(fn, delay) { if (delay === 0) queued.push(fn); }});
  await phone.ready;
  phone["mode-control"].dispatch("click");
  await queued.shift()();
  await phone["media-play-pause"].dispatch("click");
  assert.equal(phone["media-check"].hidden, false);
  phone.window.dispatch("offline");
  await phone["reconnect"].dispatch("click");
  await settle();
  while (queued.length) await queued.shift()();
  assert.equal(phone["media-play-pause"].disabled, true);
  await phone["media-check"].dispatch("click");
  assert.deepEqual(actions, [["/api/media/actions","POST"], ["/api/media/actions/1","GET"]]);
  assert.equal(phone["media-check"].hidden, true);
});

test("media title updates and disappears when Windows no longer has a title", async () => {
  const polls = [];
  let title = "<b>Test track</b>";
  const phone = loadPhone(async path => path === "/api/session" ?
    response({ name:"PC", next:1, media:true }) : response({ next:1, playback:true, title }),
  pairedStorage(), new Map(), {setTimeout(fn,delay){ if (delay===0 || delay===3000) polls.push(fn); }});
  await phone.ready;
  phone["mode-control"].dispatch("click");
  await polls.shift()();
  const name=phone["media-now-playing"];
  assert.equal(name.hidden,false);
  assert.equal(name.textContent,"<b>Test track</b>");
  title="Next title";
  await polls.shift()();
  assert.equal(name.textContent,"Next title");
  title=undefined;
  await polls.shift()();
  assert.equal(name.hidden,true);
  assert.equal(name.textContent,"");
});

test("media shows track details and sends seek only when supported", async () => {
  const polls = [], actions = [];
  let canSeek = true;
  const phone = loadPhone(async (path, options) => {
    if (path === "/api/session") return response({name:"PC",next:1,media:true});
    if (path === "/api/media") return response({next:1,playback:true,title:"Song",artist:"Artist",playbackState:"paused",duration:180,position:65,canSeek});
    if (path === "/api/media/cover") return response({}, 404);
    if (path === "/api/media/actions") { actions.push(JSON.parse(options.body)); return response({result:"requested",next:2}); }
    throw new Error(path);
  }, pairedStorage(), new Map(), {setTimeout(fn,delay){ if (delay===0 || delay===3000) polls.push(fn); }});
  await phone.ready;
  phone["mode-control"].dispatch("click");
  await polls.shift()();
  assert.equal(phone["media-now-playing"].textContent,"Song · Artist");
  assert.equal(phone["media-position"].textContent,"1:05");
  assert.equal(phone["media-duration"].textContent,"3:00");
  assert.equal(phone["media-play-icon"].hidden,false);
  phone["media-seek"].value="90";
  await phone["media-seek"].dispatch("change");
  assert.equal(actions[0].action,"seek");
  assert.equal(actions[0].position,90);
  canSeek=false;
  await polls.shift()();
  assert.equal(phone["media-seek"].disabled,true);
});

test("media displays available timeline values independently", async () => {
  const polls = [];
  let timeline = {position: 75};
  const phone = loadPhone(async path => {
    if (path === "/api/session") return response({name:"PC",next:1,media:true});
    if (path === "/api/media") return response({next:1,playback:true,...timeline});
    return response({},404);
  }, pairedStorage(), new Map(), {setTimeout(fn,delay){ if (delay===0 || delay===3000) polls.push(fn); }});
  await phone.ready;
  phone["mode-control"].dispatch("click");
  await polls.shift()();
  assert.equal(phone["media-position"].textContent,"1:15");
  assert.equal(phone["media-duration"].textContent,"–:––");
  timeline = {position:0,duration:3661};
  await polls.shift()();
  assert.equal(phone["media-position"].textContent,"0:00");
  assert.equal(phone["media-duration"].textContent,"1:01:01");
  timeline = {duration:240};
  await polls.shift()();
  assert.equal(phone["media-position"].textContent,"–:––");
  assert.equal(phone["media-duration"].textContent,"4:00");
});

test("system controls respect PC settings and ask before shutdown", async () => {
  const polls = [], actions = [], checks = [];
  let allowLock = false, running = [{apps:[],scripts:[]}];
  const phone = loadPhone(async (path, options) => {
    if (path === "/api/session") return response({name:"PC",next:1,media:true});
    if (path === "/api/media") return response({next:1,playback:true,system:{system_lock:allowLock,system_shutdown:true}});
    if (path === "/api/media/running") return response(...running);
    if (path === "/api/media/actions") {
      actions.push(JSON.parse(options.body));
      return response({result:"requested",next:actions.length+1});
    }
    throw new Error(path);
  }, pairedStorage(), new Map(), {setTimeout(fn,delay){ if (delay===0 || delay===3000) polls.push(fn); if (delay===4000) checks.push(fn); }});
  phone.window.confirm = () => { throw new Error("The sheet asks"); };
  await phone.ready;
  phone["mode-control"].dispatch("click");
  await polls.shift()();
  assert.equal(phone["sys-lock"].disabled,true);
  await phone["sys-shutdown"].dispatch("click");
  const run = name => phone["run-" + name];
  assert.equal(run("sheet").open, true);
  assert.equal(run("go").disabled, true, "The answer waits for the check");
  await settle();
  assert.equal(run("lead").textContent, "Không thấy ứng dụng hay script nào đang mở.");
  assert.equal(run("lock").hidden, true);
  assert.equal(run("scripts-title").hidden, true);
  // Something starts while the sheet is open.
  running = [{apps:[{name:"Word",windows:2,unsaved:true},{name:"Zalo",windows:1}],scripts:[{name:"npm run dev",kind:"Node.js",seconds:7300},{name:"ffmpeg",seconds:59},{kind:"PowerShell",seconds:180}],moreScripts:4}];
  await checks.shift()();
  assert.match(run("lead").textContent, /không hỏi lưu.* 1 ứng dụng có thể có tệp chưa lưu\.$/);
  assert.equal(run("lead").dataset.state, "warning");
  assert.equal(run("scripts-title").textContent, "Script và lệnh đang chạy (7)");
  assert.deepEqual(run("scripts").children.map(row => words(row).join("|")), ["npm run dev|Node.js · đã chạy 2 giờ","ffmpeg|Lệnh trong terminal · vừa chạy","Lệnh PowerShell|đã chạy 3 phút","và 4 mục khác"]);
  assert.deepEqual(run("apps").children.map(row => words(row).join("|")), ["Word|2 cửa sổ|Có thể chưa lưu","Zalo"]);
  await run("close").dispatch("click");
  assert.equal(run("sheet").open, false);
  const before = checks.length;
  await checks.shift()?.();
  assert.equal(checks.length, Math.max(0, before - 1), "A closed sheet stops checking");
  assert.equal(actions.length,0);
  await phone["sys-shutdown"].dispatch("click");
  await settle();
  await run("go").dispatch("click");
  assert.equal(run("sheet").open, false);
  assert.equal(actions[0].action,"system_shutdown");
  assert.equal(actions[0].confirmed,true);
  allowLock = true;
  await polls.shift()();
  assert.equal(phone["sys-lock"].disabled,false);
  await phone["sys-lock"].dispatch("click");
  await settle();
  assert.equal(actions[1].action,"system_lock");
  assert.equal(phone["media-status"].textContent, "Đã khóa máy. Vẫn đang chạy: npm run dev, ffmpeg, Lệnh PowerShell và 4 script khác. 2 ứng dụng vẫn mở.");
});

test("a failed check still lets the PC sleep, and locking is offered instead", async () => {
  const polls = [], actions = [];
  const phone = loadPhone(async (path, options) => {
    if (path === "/api/session") return response({name:"PC",next:1,media:true});
    if (path === "/api/media") return response({next:actions.length+1,playback:true,system:{system_lock:true,system_sleep:true}});
    if (path === "/api/media/running") return response({error:"running_unavailable"}, 503);
    if (path === "/api/media/actions") { actions.push(JSON.parse(options.body)); return response({result:"requested",next:actions.length+1}); }
    throw new Error(path);
  }, pairedStorage(), new Map(), {setTimeout(fn,delay){ if (delay===0 || delay===3000) polls.push(fn); }});
  await phone.ready;
  phone["mode-control"].dispatch("click");
  await polls.shift()();
  await phone["sys-sleep"].dispatch("click");
  await settle();
  assert.match(phone["run-lead"].textContent, /Chưa kiểm tra được/);
  assert.equal(phone["run-go"].textContent, "Cho máy ngủ");
  assert.equal(phone["run-lock"].hidden, false);
  await phone["run-lock"].dispatch("click");
  await settle();
  assert.deepEqual(actions.map(item => item.action), ["system_lock"]);
  assert.equal(phone["media-status"].textContent, "Đã khóa máy.");
  await phone["sys-sleep"].dispatch("click");
  await settle();
  await phone["run-go"].dispatch("click");
  assert.deepEqual([actions[1].action, actions[1].confirmed], ["system_sleep", true]);
});

test("a shutdown can wait for the running scripts", async () => {
  const actions = [], polls = [], checks = [];
  let wait = null, left = 0, later = true;
  let scripts = [{id:"a1-1",name:"npm run dev",kind:"Node.js",seconds:7300},{id:"b2-2",name:"resize.py",kind:"Python",seconds:90}];
  const phone = loadPhone(async (path, options) => {
    if (path === "/api/session") return response({name:"PC",next:1,media:true});
    if (path === "/api/media") return response({next:actions.length+1,playback:true,shutdownIn:left,shutdownWait:wait || undefined,system:{system_shutdown:true,system_shutdown_later:later,system_cancel_shutdown:Boolean(wait)}});
    if (path === "/api/media/running") return response({apps:[],scripts});
    if (path === "/api/media/actions") {
      actions.push(JSON.parse(options.body));
      return response({result:"requested",next:actions.length+1});
    }
    throw new Error(path);
  }, pairedStorage(), new Map(), {setTimeout(fn,delay){ if (delay===0 || delay===3000) polls.push(fn); if (delay===4000) checks.push(fn); }});
  await phone.ready;
  phone["mode-control"].dispatch("click");
  await polls.shift()();
  const run = name => phone["run-" + name], button = phone["sys-shutdown"], text = phone["sys-shutdown-text"], line = phone["sys-wait"];
  await button.dispatch("click");
  await settle();
  assert.equal(run("later").hidden, false);
  assert.equal(run("later").textContent, "Tắt sau khi chạy xong");
  assert.equal(run("go").textContent, "Tắt luôn");
  const rows = [...run("scripts").children], box = row => row.children[0].children[0];
  assert.equal(rows.length, 2);
  assert.ok(rows.every(row => box(row).checked), "Everything is waited for at first");
  for (const row of rows) { box(row).checked = false; await box(row).dispatch("change"); }
  assert.equal(run("later").disabled, true, "Nothing is left to wait for");
  box(rows[1]).checked = true;
  await box(rows[1]).dispatch("change");
  assert.equal(run("later").textContent, "Tắt sau khi chạy xong (1)");
  // An update keeps the rows and the choice.
  scripts = [{...scripts[0],seconds:7400},{...scripts[1],seconds:180}];
  await checks.shift()();
  assert.ok([...run("scripts").children].every((row, at) => row === rows[at]));
  assert.equal(box(rows[0]).checked, false);
  await run("later").dispatch("click");
  assert.equal(run("sheet").open, false);
  assert.deepEqual([actions[0].action, actions[0].confirmed, actions[0].except], ["system_shutdown_later", true, "a1-1"]);
  assert.equal(text.textContent, "Hủy hẹn tắt máy");
  assert.equal(line.hidden, false);
  assert.equal(line.textContent, "Khi chạy xong: resize.py");
  assert.equal(phone["media-status"].textContent, "Đã hẹn tắt máy.");
  // The PC knows best, also after a phone was away.
  wait = {count:5,scripts:[{name:"resize.py",kind:"Python"},{kind:"PowerShell"}]};
  await polls.shift()();
  assert.equal(line.textContent, "Khi chạy xong: resize.py, Lệnh PowerShell và 3 mục khác");
  wait = {count:0};
  await polls.shift()();
  assert.equal(line.textContent, "Đã chạy xong, máy sắp tắt");
  wait = null; left = 60;
  await polls.shift()();
  assert.equal(line.hidden, true);
  assert.match(text.textContent, /^Hủy tắt máy · 60 giây$/);
  left = 0; wait = {count:1,scripts:[{name:"resize.py"}]};
  await polls.shift()();
  await button.dispatch("click");
  assert.equal(actions[1].action, "system_cancel_shutdown");
  assert.equal(line.hidden, true);
  assert.equal(text.textContent, "Tắt máy");
  // An older PC cannot wait.
  later = false; wait = null;
  await polls.shift()();
  await button.dispatch("click");
  await settle();
  assert.equal(run("later").hidden, true);
  assert.equal(run("go").textContent, "Tắt máy sau 30 giây");
});

test("a requested shutdown can be cancelled from the same button", async () => {
  const polls = [], actions = []; let left = 0;
  const phone = loadPhone(async (path, options) => {
    if (path === "/api/session") return response({name:"PC",next:1,media:true});
    if (path === "/api/media/running") return response({apps:[],scripts:[]});
    if (path === "/api/media") return response({next:actions.length+1,playback:true,shutdownIn:left,system:{system_shutdown:true,system_cancel_shutdown:left>0}});
    if (path === "/api/media/actions") {
      actions.push(JSON.parse(options.body));
      return response({result:"requested",next:actions.length+1});
    }
    throw new Error(path);
  }, pairedStorage(), new Map(), {setTimeout(fn,delay){ if (delay===0 || delay===3000) polls.push(fn); }});
  await phone.ready;
  phone["mode-control"].dispatch("click");
  await polls.shift()();
  const button = phone["sys-shutdown"], text = phone["sys-shutdown-text"];
  assert.equal(text.textContent, "Tắt máy");
  await button.dispatch("click");
  await settle();
  await phone["run-go"].dispatch("click");
  assert.match(text.textContent, /^Hủy tắt máy · 30 giây$/);
  left = 12;
  await polls.shift()();
  assert.match(text.textContent, /^Hủy tắt máy · 12 giây$/);
  assert.equal(button.disabled, false);
  await button.dispatch("click");
  assert.equal(phone["run-sheet"].open, false, "Cancelling should not ask");
  assert.deepEqual(actions.map(item => item.action), ["system_shutdown", "system_cancel_shutdown"]);
  assert.equal(text.textContent, "Tắt máy");
  assert.match(phone["media-status"].textContent, /Đã hủy tắt máy/);
  // Another phone or the PC can cancel as well.
  left = 8; await polls.shift()();
  assert.equal(button.dataset.cancel, "true");
  left = 0; await polls.shift()();
  assert.equal(button.dataset.cancel, "false");
});

test("Talk starts only offline Vietnamese recognition and keeps the keyboard closed", async () => {
  let engine, checked;
  class Speech {
    processLocally = false;
    static async available(opts) { checked=opts; return "available"; }
    start() { engine=this; this.onstart(); }
    stop() { this.onend(); }
    abort() {}
  }
  const phone=loadPhone(async()=>response({name:"PC",next:1}),pairedStorage(),new Map(),{SpeechRecognition:Speech});
  await phone.ready;
  phone.type("Xin ở đây");
  phone.draft.selectionStart = 4;
  phone.draft.selectionEnd = 6;
  const initialFocus = phone.draft.focusCount;
  await phone["sv-talk"].dispatch("click");
  assert.equal(checked.processLocally,true);
  assert.equal(checked.langs[0],"vi-VN");
  assert.equal(engine.processLocally,true);
  assert.equal(phone["sv-talk"]["aria-pressed"],"true");
  assert.match(phone["sv-speech-status"].textContent,/Đang nghe/);
  assert.equal(phone.send.disabled,true);
  assert.equal(phone.draft.focusCount,initialFocus);
  assert.notEqual(phone.document.activeElement,phone.draft);
  const result = {results:[Object.assign([{transcript:"chào"}],{isFinal:true})]};
  engine.onresult(result);
  engine.onresult(result);
  assert.equal(phone.draft.value,"Xin ở đây");
  assert.equal(phone.draft.focusCount,initialFocus);
  assert.notEqual(phone.document.activeElement,phone.draft);
  await phone["sv-talk"].dispatch("click");
  assert.equal(phone.draft.value,"Xin chào đây");
  assert.equal(phone.send.disabled,false);
  assert.equal(phone["sv-talk"]["aria-pressed"],"false");
});

test("Talk asks once before it uses online recognition, and does not pop open the keyboard", async () => {
  const engines = [], preferences = new Map();
  // Safari has no available() and only listens when start() comes in the turn of the tap.
  class Speech {
    constructor() { engines.push(this); }
    start() { this.started = true; this.onstart(); }
    stop() { this.onend(); }
    abort() {}
  }
  const browser = { SpeechRecognition: Speech, isSecureContext: true, userAgent: "iPhone" };
  const phone = loadPhone(async () => response({ name: "PC", next: 1 }), pairedStorage(), preferences, browser);
  await phone.ready;
  const initialFocus = phone.draft.focusCount;
  await phone["sv-talk"].dispatch("click");
  assert.equal(engines.length, 0, "No voice may leave the phone before the person agrees");
  assert.match(phone["sv-speech-status"].textContent, /Google hoặc Apple/);
  assert.equal(phone["sv-speech-allow"].hidden, false);
  assert.equal(phone["sv-speech-keyboard"].hidden, false);
  assert.equal(phone["sv-speech-shortcut"].hidden, true);
  assert.equal(phone.draft.focusCount, initialFocus);

  phone["sv-speech-allow"].dispatch("click");
  assert.equal(engines[0]?.started, true, "Listening must start in the same turn as the tap");
  assert.equal(engines[0].lang, "vi-VN");
  assert.equal(engines[0].processLocally, undefined);
  assert.equal(phone["sv-speech-allow"].hidden, true);
  assert.equal(phone["speech-online"].checked, true);
  engines[0].onresult({ results: [Object.assign([{ transcript: "xin chào" }], { isFinal: false })] });
  assert.equal(phone["sv-speech-words"].textContent, "xin chào");
  assert.equal(phone.draft.value, "");
  engines[0].onend();
  assert.equal(phone.draft.value, "xin chào");
  assert.equal(phone["sv-speech-words"].hidden, true);
  assert.equal(phone.draft.focusCount, initialFocus);

  const again = loadPhone(async () => response({ name: "PC", next: 1 }), pairedStorage(), preferences, browser);
  await again.ready;
  again["sv-talk"].dispatch("click");
  assert.equal(engines[1]?.started, true, "The next visit needs only one tap");
  again["speech-online"].checked = false;
  again["speech-online"].dispatch("change");
  engines[1].onend();
  await again["sv-talk"].dispatch("click");
  assert.equal(engines.length, 2, "Switching it off asks again");
  again["sv-speech-keyboard"].dispatch("click");
  assert.equal(again.document.activeElement, again.draft);
});

test("Talk asks before it goes online when only the offline language is missing", async () => {
  const engines = [];
  class Speech {
    constructor() { engines.push(this); }
    processLocally = false;
    static async available() { return "downloadable"; }
    start() { this.onstart(); }
  }
  const phone = loadPhone(() => session(1), pairedStorage(), new Map(), { SpeechRecognition: Speech });
  await phone.ready;
  await phone["sv-talk"].dispatch("click");
  assert.equal(engines.length, 0);
  await phone["sv-speech-allow"].dispatch("click");
  assert.equal(engines.length, 1);
  assert.equal(engines[0].processLocally, false);
  assert.match(phone["sv-speech-status"].textContent, /Đang nghe/);
});

test("Talk on an HTTP page names what works there instead of opening the keyboard", async () => {
  class Speech {
    start() { this.onerror({ error: "not-allowed" }); }
    abort() {}
  }
  const agreed = () => new Map([["stathop-speech-online", "on"]]);
  const android = loadPhone(() => session(1), pairedStorage(), agreed(), {
    SpeechRecognition: class { constructor() { assert.fail("Chrome cannot listen on this page"); } },
    isSecureContext: false, userAgent: "Mozilla/5.0 (Linux; Android 15) Chrome/130.0 Mobile" });
  await android.ready;
  const initialFocus = android.draft.focusCount;
  await android["sv-talk"].dispatch("click");
  assert.match(android["sv-speech-status"].textContent, /Trang HTTP/);
  assert.equal(android["sv-speech-app"].hidden, false);
  assert.equal(android["sv-speech-shortcut"].hidden, true);
  assert.equal(android.draft.focusCount, initialFocus);

  const paths = [];
  const iphone = loadPhone(path => {
    paths.push(path);
    return path === "/api/session" ? session(1) :
      response({ link: "l", url: "u", dictation: "d", authorization: "Bearer a", canLast: true });
  }, pairedStorage(), agreed(), { SpeechRecognition: Speech, isSecureContext: false, userAgent: "iPhone" });
  await iphone.ready;
  await iphone["sv-talk"].dispatch("click");
  assert.match(iphone["sv-speech-status"].textContent, /Phím tắt/);
  assert.equal(iphone["sv-speech-app"].hidden, true);
  assert.equal(iphone["sv-speech-shortcut"].hidden, false);
  await iphone["sv-speech-shortcut"].dispatch("click");
  assert.equal(iphone["phone-settings"].open, true);
  assert.equal(iphone["share-setup"].open, true);
  assert.equal(iphone["share-dictation"].value, "d");
  assert.equal(paths.at(-1), "/api/share/link");
});

test("Talk joins what the browser repeats and keeps the words when it never says that it stopped", async () => {
  let engine, late, aborts = 0;
  class Speech {
    start() { engine = this; this.onstart(); }
    stop() {}
    abort() { aborts++; }
  }
  const phone = loadPhone(() => session(1), pairedStorage(), new Map([["stathop-speech-online", "on"]]),
    { SpeechRecognition: Speech, setTimeout: (callback, wait) => { if (wait === 4000) late = callback; } });
  await phone.ready;
  await phone["sv-talk"].dispatch("click");
  const said = text => Object.assign([{ transcript: text }], { isFinal: true });
  engine.onresult({ results: [said("mở"), said("Mở tệp"), said("mở tệp này"), said("rồi lưu")] });
  await phone["sv-talk"].dispatch("click");
  assert.equal(phone.draft.value, "");
  late();
  assert.equal(phone.draft.value, "mở tệp này rồi lưu");
  assert.equal(aborts, 1);
  assert.equal(phone["sv-talk"].disabled, false);
  late();
  assert.equal(phone.draft.value, "mở tệp này rồi lưu");
});

test("Talk explains denied microphone access and ignores a transcript after leaving the page", async () => {
  let recognizer, aborts = 0;
  class Speech {
    static async available() { return "available"; }
    processLocally = false;
    start() { recognizer = this; this.onstart(); }
    abort() { aborts++; this.onend(); }
  }
  const phone = loadPhone(() => session(1), pairedStorage(), new Map(), {SpeechRecognition:Speech});
  await phone.ready;
  phone.type("Bản nháp");
  await phone["sv-talk"].dispatch("click");
  recognizer.onerror({error:"not-allowed"});
  assert.match(phone["sv-speech-status"].textContent,/quyền micro/);
  assert.equal(phone.draft.value,"Bản nháp");
  await phone["sv-talk"].dispatch("click");
  phone.document.hidden = true;
  phone.document.dispatch("visibilitychange");
  recognizer.onresult({results:[Object.assign([{transcript:"Lời đến muộn"}],{isFinal:true})]});
  recognizer.onend();
  assert.equal(aborts,1);
  assert.equal(phone.draft.value,"Bản nháp");
  assert.equal(phone["sv-talk"]["aria-pressed"],"false");
});

// marketPhone opens a phone at 09:42 in Vietnam on a PC with coin prices.
async function marketPhone(options = {}) {
  const pc = {
    now: Date.parse("2026-12-26T02:42:08Z"), board: { market: true, ...options.board }, asked: [], posts: [], offline: false, answer: null,
    items: [["BTC", "Bitcoin", 50284.76, 48266.76], ["ETH", "Ethereum", 1564.07, 1609.11], ["SHIB", "Shiba Inu", 0.0000081234, 0.0000081234],
      ["SOL", "Solana", 62.36, 60.49], ["DOGE", "Dogecoin", 0.0911, 0.09]].map(([code, name, price, open]) => ({ id: code + "USDT", code, name, price, open, high: price, low: open, volume: 1728826703, line: [open, price] })),
    age: 500, problem: undefined, session: {}, ...options.pc,
  };
  class PhoneDate extends Date {
    constructor(...args) { super(...(args.length ? args : [pc.now])); }
    static now() { return pc.now; }
  }
  const view = top => ({ items: pc.items.slice(0, top), count: pc.items.length, max: 5, ageMs: pc.age, problem: pc.problem });
  const ticks = [];
  const phone = loadPhone(async (path, init) => {
    if (path === "/api/session") return response({ name: "PC", device: "iPhone", next: 1, dashboard: true, trackpad: true, media: true, ...pc.session });
    if (path === "/api/dashboard") return response(pc.board);
    if (!path.startsWith("/api/market")) return response({ result: "stopped" });
    pc.asked.push(path);
    if (pc.offline) throw new Error("offline");
    if (path === "/api/market") return response(view());
    if (path === "/api/market?view=card") return response(view(4));
    if (path.startsWith("/api/market/chart")) return response({ points: [[1798111235, 40000], [1798197635, 50000]] });
    if (path.startsWith("/api/market/search")) return response({ found: [{ id: "BTCUSDT", code: "BTC", name: "Bitcoin", price: 50284.76, added: true }, { id: "XRPUSDT", code: "XRP", name: "XRP", price: 1.2 }] });
    const change = JSON.parse(init.body);
    pc.posts.push(change);
    if (pc.answer) return response(...pc.answer);
    if (change.action === "remove") pc.items = pc.items.filter(item => item.id !== change.id);
    if (change.action === "top") pc.items.sort((a, b) => (b.id === change.id) - (a.id === change.id));
    return response(view());
  }, pairedStorage(), undefined, { Date: PhoneDate, setInterval(callback) { ticks.push(callback); } });
  await phone.ready;
  await settle();
  for (const name of ["sheet", "finder"]) phone["mk-" + name].open = false;
  const refresh = async board => { if (board) pc.board = { market: true, ...board }; await phone["db-refresh"].dispatch("click"); await settle(); };
  const pass = async ms => { pc.now += ms; for (const run of ticks) run(); await settle(); };
  await refresh();
  await pass(1000);
  const rows = id => phone["mk-" + id].children.map(row => words(row).join("|"));
  const card = () => phone["db-market-card"].hidden ? phone["db-vps-card"].hidden ? "none" : "vps" : "market";
  return { phone, pc, refresh, pass, rows, card, mk: name => phone["mk-" + name] };
}

test("market prices take the VPS slot only while no VPS has data", async () => {
  const { phone, pc, refresh, pass, rows, card, mk } = await marketPhone();
  assert.equal(card(), "market");
  assert.deepEqual(rows("card-list"), ["BTC|Bitcoin|$50.285|▲ +4,18%", "ETH|Ethereum|$1.564,07|▼ −2,80%", "SHIB|Shiba Inu|$0,000008123|0,00%", "SOL|Solana|$62,36|▲ +3,09%"]);
  assert.equal(mk("card-note").hidden, true);
  assert.equal(mk("card-dot").dataset.status, "ok");
  assert.ok(pc.asked.every(path => path === "/api/market?view=card"));
  const good = { id: "a", label: "Web", updated: "2026-12-26T02:42:00Z", cpu: 10 };
  await refresh({ vpsList: [good] });
  assert.equal(card(), "vps");
  pc.asked = [];
  await pass(10000);
  assert.deepEqual(pc.asked, [], "Prices nobody sees must not be read");
  // Waiting for the first data is not a fault. One working VPS keeps the card.
  await refresh({ vpsList: [{ id: "a", label: "Web" }] });
  assert.equal(card(), "vps");
  await refresh({ vpsList: [{ ...good, offline: true }, { ...good, id: "b" }] });
  assert.equal(card(), "vps");
  await refresh({ vpsList: [{ ...good, offline: true }, { id: "b", offline: true }] });
  assert.equal(card(), "market");
  assert.equal(mk("card-note").textContent, "VPS mất kết nối");
  assert.equal(phone["db-vps-stack"].dataset.layers, undefined);
  await refresh({ vpsList: [good, { ...good, id: "b" }] });
  assert.equal(card(), "vps");
  assert.equal(phone["db-vps-stack"].dataset.layers, "2");
  await refresh({ market: false });
  assert.equal(card(), "vps");
  assert.equal(phone["dot-market"].hidden, true);
});

test("without a price the VPS slot keeps its own card", async () => {
  const { pc, refresh, pass, card } = await marketPhone({ pc: { items: [{ id: "BTCUSDT", code: "BTC" }], age: undefined, problem: "offline" } });
  assert.equal(card(), "vps");
  pc.items = [{ id: "BTCUSDT", code: "BTC", price: 5, open: 4 }];
  pc.age = 0;
  await pass(3000);
  assert.equal(card(), "market");
  await refresh();
  assert.equal(card(), "market");
});

test("losing the PC keeps the card and marks the prices as old", async () => {
  const { phone, pc, pass, card, mk } = await marketPhone();
  pc.offline = true;
  await pass(3000);
  assert.equal(card(), "market");
  assert.equal(mk("card-status").textContent, "Giá lúc 09:42");
  assert.equal(mk("card-dot").dataset.status, "warning");
  phone["mk-open"].dispatch("click");
  await settle();
  assert.equal(mk("status").textContent, "Mất kết nối tới máy tính.");
  pc.offline = false;
  await pass(1000);
  assert.equal(mk("status").hidden, true);
  // The PC answers, but its source has been silent for a while.
  pc.age = 780000;
  pc.problem = "offline";
  await pass(3000);
  assert.equal(mk("updated").textContent, "Giá lúc 09:29");
  assert.equal(mk("status").textContent, "Máy tính chưa kết nối được nguồn giá.");
});

test("the market page is left of the calendar and shows every symbol", async () => {
  const { phone, pc, rows, mk } = await marketPhone();
  const here = () => ["market", "calendar", "board", "control"].filter(name => phone["dot-" + name].getAttribute("aria-current") === "page").join();
  mk("open").dispatch("click");
  await settle();
  assert.equal(here(), "market");
  assert.equal(phone["phone-market"].hidden, false);
  assert.equal(phone["phone-dashboard"].hidden, true);
  assert.equal(pc.asked[pc.asked.length - 1], "/api/market");
  assert.equal(rows("list").length, 5);
  assert.equal(rows("list")[4], "DOGE|Dogecoin|$0,0911|▲ +1,22%");
  for (const [dx, want] of [[-110, "calendar"], [-110, "board"], [-110, "control"], [-110, "market"], [110, "control"], [110, "board"], [110, "calendar"], [110, "market"]]) {
    pageSwipe(phone, dx);
    await settle();
    assert.equal(here(), want);
  }
  phone.language.dispatch("click");
  assert.equal(rows("list")[1], "ETH|Ethereum|$1,564.07|▼ −2.80%");
  assert.equal(phone["phone-market"].lang, "en");
});

test("a row keeps its place in the page while its price changes", async () => {
  const { pc, pass, rows, mk } = await marketPhone();
  mk("open").dispatch("click");
  await settle();
  const before = mk("list").children[0];
  pc.items[0].price = 50300;
  await pass(3000);
  assert.equal(mk("list").children[0], before);
  assert.match(rows("list")[0], /\$50\.300/);
});

test("a symbol opens with its chart, moves to the top and leaves the list", async () => {
  const { phone, pc, rows, mk } = await marketPhone();
  mk("open").dispatch("click");
  await settle();
  mk("list").children[3].children[0].dispatch("click");
  await settle();
  assert.equal(mk("sheet").open, true);
  assert.equal(mk("sheet-price").textContent, "$62,36");
  assert.equal(mk("volume").textContent, "$1,7 tỷ");
  assert.equal(pc.asked[pc.asked.length - 1], "/api/market/chart?id=SOLUSDT&span=day");
  assert.match(mk("chart-line").getAttribute("d"), /^M0\.00 /);
  mk("spans").children[3].dispatch("click");
  await settle();
  assert.equal(pc.asked[pc.asked.length - 1], "/api/market/chart?id=SOLUSDT&span=year");
  assert.equal(pageSwipe(phone, -110), false); // An open sheet keeps the page.
  mk("top").dispatch("click");
  await settle();
  assert.match(rows("list")[0], /^SOL/);
  assert.equal(mk("top").disabled, true);
  pc.answer = [{ error: "market_not_saved" }, 503];
  mk("remove").dispatch("click");
  await settle();
  assert.equal(mk("sheet-problem").textContent, "Máy tính không lưu được. Hãy thử lại.");
  pc.answer = null;
  mk("remove").dispatch("click");
  await settle();
  assert.equal(mk("sheet").open, false);
  assert.equal(rows("list").length, 4);
  assert.deepEqual(pc.posts.map(post => post.action + " " + post.id), ["top SOLUSDT", "remove SOLUSDT", "remove SOLUSDT"]);
});

test("search adds a symbol and says when the list is full", async () => {
  const { pc, mk } = await marketPhone();
  mk("open").dispatch("click");
  mk("add").dispatch("click");
  await settle();
  const found = () => mk("found").children.map(row => row.children[0].getAttribute("aria-pressed"));
  assert.deepEqual(found(), ["true", "false"]);
  pc.answer = [{ error: "market_full" }, 409];
  mk("found").children[1].children[0].dispatch("click");
  await settle();
  assert.equal(mk("found-status").textContent, "Đã đủ 5 mã. Hãy bỏ bớt mã cũ.");
  pc.answer = null;
  mk("found").children[1].children[0].dispatch("click");
  await settle();
  assert.deepEqual(found(), ["true", "true"]);
  assert.deepEqual(pc.posts, [{ action: "add", id: "XRPUSDT" }, { action: "add", id: "XRPUSDT" }]);
});
