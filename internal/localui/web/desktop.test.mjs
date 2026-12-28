import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { runInNewContext } from "node:vm";

const markup = readFileSync(new URL("./index.html", import.meta.url), "utf8");
const scripts = ["../../locale/language.js", "./desktop.js"]
  .map((path) => readFileSync(new URL(path, import.meta.url), "utf8")).join("\n");
const releaseUrl = "https://github.com/qthanhfc/StatHop/releases/tag/v0.8.2";
const downloadUrl = "https://github.com/qthanhfc/StatHop/releases/download/v0.8.2/StatHop-v0.8.2-linux-arm64.zip";
const available = {
  state: "available", currentVersion: "v0.8.1", latestVersion: "v0.8.2", releaseUrl, downloadUrl,
};

function element(attributes = {}) {
  const listeners = new Map();
  return {
    hidden: "hidden" in attributes, disabled: "disabled" in attributes,
    value: "", textContent: "", children: [], dataset: {},
    getAttribute(name) { return attributes[name] ?? null; },
    setAttribute(name, value) { attributes[name] = value; },
    removeAttribute(name) { delete attributes[name]; },
    replaceChildren(...children) { this.children = children; },
    append(...children) { this.children.push(...children); },
    addEventListener(type, listener) {
      listeners.set(type, [...(listeners.get(type) || []), listener]);
    },
    async dispatch(type) {
      for (const listener of listeners.get(type) || []) await listener({ preventDefault() {} });
    },
  };
}

function desktopState(update) {
  return {
    networks: [{ ip: "192.168.1.90", label: "Wi-Fi" }], selected: "192.168.1.90",
    devices: [], generation: 1, qr: "", keyboard: { ready: true, message: { vi: "Sẵn sàng", en: "Ready" } },
    outputLanguage: "original", outputOptions: [], translationOnline: false,
    translationAddress: "http://127.0.0.1:5000", imageFolder: "/home/example/Pictures", update,
  };
}

function loadDesktop(update, authorized = true, savedLanguage = "vi") {
  const elements = {};
  const translated = [];
  for (const match of markup.matchAll(/<[a-z][\w-]*\b([^>]*)>/g)) {
    const attributes = Object.fromEntries([...match[1].matchAll(/([\w-]+)(?:="([^"]*)")?/g)]
      .map(([, name, value]) => [name, value ?? ""]));
    const node = element(attributes);
    if (attributes.id) elements[attributes.id] = node;
    if (attributes["data-text"]) {
      node.dataset.text = attributes["data-text"];
      translated.push(node);
    }
  }
  const calls = [];
  let state = desktopState(update);
  let poll;
  const location = { hash: authorized ? "#desktop-token" : "" };
  runInNewContext(scripts, {
    document: {
      documentElement: {}, hidden: false,
      querySelector: (selector) => elements[selector.slice(1)],
      querySelectorAll: () => translated,
      createElement: () => element(), addEventListener() {},
    },
    location, history: { replaceState() { location.hash = ""; } },
    sessionStorage: { getItem() { return null; }, setItem() {} },
    localStorage: { getItem: (key) => key === "stathop-language" ? savedLanguage : null, setItem() {} },
    Option: function (text, value) { return { text, value }; },
    AbortController,
    setInterval(callback) { poll = callback; },
    fetch: async (path, options) => {
      calls.push({ path, options });
      assert.ok(path.startsWith("/api/"), "the browser must only call the local desktop API");
      return { status: options.method === "POST" ? 204 : 200, ok: true, json: async () => state };
    },
  });
  const settle = () => new Promise(setImmediate);
  return {
    elements, calls, ready: settle(),
    async next(update, more) {
      state = { ...desktopState(update), ...more };
      poll();
      await settle();
    },
    label(key) { return translated.find((node) => node.dataset.text === key)?.textContent; },
  };
}

test("a new release shows the current version and both actions without leaving the panel", async () => {
  const page = loadDesktop(available);
  await page.ready;
  const nodes = page.elements;
  assert.equal(nodes["update-panel"].hidden, false);
  assert.equal(nodes["update-message"].textContent, "Đã có StatHop v0.8.2.");
  assert.equal(nodes["version-status"].textContent, "Đang dùng StatHop v0.8.1.");
  assert.equal(page.label("updateChanges"), "Xem thay đổi");
  assert.equal(page.label("updateDownload"), "Tải cập nhật");
  for (const [id, href] of [["update-changes", releaseUrl], ["update-download", downloadUrl]]) {
    assert.equal(nodes[id].getAttribute("href"), href);
    assert.equal(nodes[id].getAttribute("target"), "_blank");
    assert.equal(nodes[id].getAttribute("rel"), "noopener noreferrer");
  }
  assert.equal(nodes.controls.hidden, false);
  assert.equal(page.calls.length, 1);
});

test("the control panel opens in English until Vietnamese is selected", async () => {
  const page = loadDesktop(available, true, null);
  await page.ready;
  assert.equal(page.label("updateDownload"), "Download update");
  assert.equal(page.elements["update-message"].textContent, "StatHop v0.8.2 is available.");
  assert.equal(page.elements.language.textContent, "Tiếng Việt");
  await page.elements.language.dispatch("click");
  assert.equal(page.label("updateDownload"), "Tải cập nhật");
  assert.equal(page.elements.language.textContent, "English");
});

test("release information and action labels follow the selected UI language", async () => {
  const page = loadDesktop(available);
  await page.ready;
  await page.elements.language.dispatch("click");
  assert.equal(page.elements["update-message"].textContent, "StatHop v0.8.2 is available.");
  assert.equal(page.label("updateChanges"), "View changes");
  assert.equal(page.label("updateDownload"), "Download update");
  assert.match(page.label("updateManual"), /quit StatHop/);
  assert.equal(page.elements["update-download"].getAttribute("href"), downloadUrl);
});

for (const state of ["checking", "current", "unavailable", "development"]) {
  test(`${state} keeps pairing usable and removes stale update links`, async () => {
    const page = loadDesktop(available);
    await page.ready;
    await page.next({ state, currentVersion: state === "development" ? "dev" : "v0.8.1" });
    const nodes = page.elements;
    assert.equal(nodes["update-panel"].hidden, true);
    assert.equal(nodes["update-changes"].getAttribute("href"), null);
    assert.equal(nodes["update-download"].getAttribute("href"), null);
    assert.equal(nodes["version-status"].hidden, false);
    assert.equal(nodes.controls.hidden, false);
    assert.equal(nodes.pair.disabled, false);
    await nodes.pair.dispatch("click");
    assert.ok(page.calls.some(({ path }) => path === "/api/pair"));
    assert.ok(page.calls.every(({ options }) => options.headers.Authorization === "Bearer desktop-token"));
  });
}

test("polling uses the cached update result from the local API", async () => {
  const page = loadDesktop({ state: "checking", currentVersion: "v0.8.1" });
  await page.ready;
  assert.match(page.elements["version-status"].textContent, /Đang kiểm tra/);
  await page.next(available);
  await page.next(available);
  assert.equal(page.elements["update-panel"].hidden, false);
  assert.deepEqual(page.calls.map(({ path }) => path), ["/api/state", "/api/state", "/api/state"]);
});

test("an unauthorized page does not fetch version information or show update actions", async () => {
  const page = loadDesktop(available, false);
  await page.ready;
  assert.equal(page.calls.length, 0);
  assert.equal(page.elements.controls.hidden, true);
  assert.equal(page.elements["update-panel"].hidden, true);
  assert.equal(page.elements["version-status"].hidden, true);
});

test("switching control panel sections and languages preserves an unsaved receiving folder", async () => {
  const page = loadDesktop();
  await page.ready;
  const el = page.elements;
  await el["settings-tab"].dispatch("click");
  assert.equal(el["settings-tab"].getAttribute("aria-current"), "page");
  assert.equal(el["devices-page"].hidden, true);
  assert.equal(el["settings-page"].hidden, false);
  el["image-folder"].value = "/tmp/unsaved";
  await el.language.dispatch("click");
  assert.equal(page.label("security"), "Security");
  await page.next();
  assert.equal(el["image-folder"].value, "/tmp/unsaved");
  await el["devices-tab"].dispatch("click");
  assert.equal(el["devices-tab"].getAttribute("aria-current"), "page");
  assert.equal(el["settings-page"].hidden, true);
  assert.equal(el["devices-page"].hidden, false);
  assert.ok(page.calls.every(call => call.options.method === "GET"));
});

test("all local panel labels have both languages and unsupported controls remain disabled", async () => {
  const page = loadDesktop();
  await page.ready;
  for (const code of ["vi", "en"]) {
    for (const [, key] of markup.matchAll(/data-text="([^"]+)"/g)) {
      assert.ok(page.label(key), code + " label missing for " + key);
    }
    await page.elements.language.dispatch("click");
  }
  assert.equal((markup.match(/<button disabled><svg/g) || []).length, 5);
  assert.equal(page.elements.charging.disabled, true);
  assert.equal(page.elements.brightness.disabled, true);
  assert.equal(markup.includes("style="), false);
});

test("the address and digits for a phone that cannot scan show only while they work", async () => {
  const page = loadDesktop();
  await page.ready;
  const el = page.elements;
  assert.equal(el.typed.hidden, true);
  await page.next(undefined, { typedAddress: "192.168.1.90:47745", typedCode: "048213" });
  assert.equal(el.typed.hidden, false);
  assert.equal(el["typed-address"].textContent, "192.168.1.90:47745");
  assert.equal(el["typed-code"].textContent, "048 213");
  await page.next();
  assert.equal(el.typed.hidden, true);
  assert.equal(el["typed-code"].textContent, "");
});
