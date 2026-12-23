import assert from "node:assert/strict";
import { webcrypto } from "node:crypto";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { runInNewContext } from "node:vm";

const read = path => readFileSync(new URL(path, import.meta.url), "utf8");
const markup = read("./index.html");

function element() {
  const listeners = new Map(), parts = new Map();
  return {
    value: "", dataset: {}, clientWidth: 960, clientHeight: 540, textContent: "",
    style: { setProperty(name, value) { this[name] = value; } },
    setAttribute(name, value) { this[name] = value; },
    querySelector(name) { if (!parts.has(name)) parts.set(name, element()); return parts.get(name); },
    addEventListener(type, listener) { listeners.set(type, [...listeners.get(type) ?? [], listener]); },
    removeEventListener(type, listener) { listeners.set(type, (listeners.get(type) ?? []).filter(item => item !== listener)); },
    dispatch(type, event = {}) { for (const listener of listeners.get(type) ?? []) listener({ preventDefault() {}, ...event }); },
    getBoundingClientRect: () => ({ left: 0, top: 0 }),
    setPointerCapture() {}, focus() {}, blur() { this.dispatch("blur"); },
  };
}

// A phone and the PC that it talks to. The PC side uses the same cipher.
function load({ screen = "on", input = true, english = false, answer = () => undefined, storage, direct } = {}) {
  const elements = Object.fromEntries([...markup.matchAll(/\bid="(screen-[a-z-]+)"/g)].map(([, id]) => [id, element()]));
  const drawn = [], sent = [], requests = [];
  elements["screen-canvas"].getContext = () => ({ drawImage: (image, x, y) => drawn.push([image, x, y]) });
  const more = [...markup.matchAll(/data-keys="([a-z0-9+]+)"/g)].map(([, keys]) => Object.assign(element(), { dataset: { keys } }));
  elements["screen-more"].querySelectorAll = () => more;
  const document = Object.assign(element(), { hidden: false, documentElement: { dataset: {} }, querySelector: selector => elements[selector.slice(1)] });
  let now = 1_000_000;
  const timers = new Map();
  const window = Object.assign(element(), { visualViewport: Object.assign(element(), { height: 500, offsetTop: 0 }), createImageBitmap: async blob => blob });
  const kept = new Map(direct ? [["stathop-screen-direct", "yes"]] : []);
  const localStorage = { getItem: key => kept.get(key) ?? null, setItem: (key, value) => kept.set(key, value), removeItem: key => kept.delete(key) };
  const history = { state: null, pushState(state) { this.state = state; }, back() { this.state = null; window.dispatch("popstate"); } };
  const pc = { updates: [], waiting: [], after: [], screens: [], ended: "", next: 1 };
  const scope = {
    document, window, history, localStorage, TextEncoder, TextDecoder, crypto: webcrypto, Uint8Array, DataView, Blob, AbortController, Promise,
    btoa, atob, URL, console, navigator: {}, Date: { now: () => now }, performance: { now: () => now },
    setTimeout: (run, time) => { const id = Symbol(); timers.set(id, { run, at: now + time }); return id; },
    clearTimeout: id => timers.delete(id),
    fetch: (path, options) => new Promise((resolve, reject) => {
      const body = JSON.parse(options.body);
      requests.push([path.replace("/api/screen/", ""), body]);
      options.signal?.addEventListener("abort", () => reject(new Error("aborted")));
      const json = (value, status = 200) => resolve({ status, headers: { get: () => "application/json" }, json: async () => value });
      if (pc.away) { reject(new Error("no network")); return; }
      const special = answer(path, body, json);
      if (special !== undefined) return;
      if (path.endsWith("/start")) {
        const { pair, nacl } = pc;
        pc.key = nacl.box.before(new Uint8Array(Buffer.from(body.key, "base64url")), pair.secretKey);
        const proof = body.resume && Buffer.from(nacl.hash(new Uint8Array(Buffer.concat([pc.earlier, Buffer.from(`StatHop screen resume v1\n${body.id}\n${body.key}`)])))).toString("base64url");
        if (body.resume) assert.equal(body.proof, proof);
        pc.next = 1;
        if (pc.resumed === "active") pc.ended = "";
        json({ result: pc.resumed || "pending", control: true, key: Buffer.from(pair.publicKey).toString("base64url") }, pc.resumed === "gone" ? 409 : 200);
      } else if (path.endsWith("/pictures") && body.wait) pc.allow = result => json(result);
      else if (path.endsWith("/pictures")) {
        if (pc.ended) { json({ result: pc.ended }, 409); return; }
        pc.after.push(body.after);
        pc.took = body.took;
        pc.screens.push(body.screen);
        pc.waiting.push(bytes => resolve({ status: 200, headers: { get: () => "application/octet-stream" }, arrayBuffer: async () => bytes }));
      } else if (path.endsWith("/input")) {
        const nonce = new Uint8Array(24);
        nonce[0] = 1;
        nonce[23] = body.sequence;
        if (pc.ended) { json({ result: pc.ended }, 409); return; }
        const message = pc.nacl.secretbox.open(new Uint8Array(Buffer.from(body.box, "base64")), nonce, pc.key);
        assert.ok(message, "input cannot be opened");
        assert.equal(body.sequence, pc.next++);
        sent.push(...JSON.parse(new TextDecoder().decode(message)));
        json({ result: pc.result || "sent", next: pc.next });
      } else json({ result: "stopped" });
    }),
  };
  scope.globalThis = scope;
  scope.self = scope;
  const phone = runInNewContext(`${read("./vendor/tweetnacl-1.0.3/nacl-fast.min.js")};${read("./screen.js")};({ phoneScreen, screenCipher, screenTyping, nacl: self.nacl || nacl })`, scope);
  phone.nacl.setPRNG((bytes, size) => bytes.set(webcrypto.getRandomValues(new Uint8Array(size))));
  pc.nacl = phone.nacl;
  pc.pair = phone.nacl.box.keyPair();
  let left = false;
  const signed = [];
  const view = phone.phoneScreen({
    language: { get english() { return english; }, onChange() {} }, token: () => "token", unauthorized() { left = true; },
    sign: message => { signed.push(message); return storage ? "signature" : ""; }, input: () => input,
  });
  view.update({ screen, name: "PC", usable: true });
  const settle = async () => { for (let i = 0; i < 30; i++) await new Promise(resolve => setImmediate(resolve)); };
  let number = 0;
  return {
    phone, view, pc, kept, more, sent, drawn, requests, history, window, document, signed, settle,
    get left() { return left; },
    at: name => elements["screen-" + name],
    // tick lets time pass, like the wait of a held finger.
    tick(time) { now += time; for (const [id, timer] of [...timers]) if (timer.at <= now) { timers.delete(id); timer.run(); } },
    async picture(header, pictures = [], { n = ++number, damage } = {}) {
      const patches = pictures.map(([x, y, bytes]) => [x, y, 10, 10, bytes.length]);
      const text = Buffer.from(JSON.stringify({ n, screen: 0, screens: 1, w: 1920, h: 1080, patches, ...header }));
      const size = Buffer.alloc(4);
      size.writeUInt32BE(text.length);
      const nonce = new Uint8Array(24), front = Buffer.alloc(8);
      nonce[0] = 2;
      nonce[23] = front[7] = n;
      const message = new Uint8Array(Buffer.concat([size, text, ...pictures.map(([, , bytes]) => Buffer.from(bytes))]));
      const body = new Uint8Array([...front, ...pc.nacl.secretbox(message, nonce, pc.key)]);
      if (damage) body[body.length - 1] ^= 1;
      pc.waiting.shift()(body.buffer);
      await settle();
    },
    async start(control = true) {
      view.show(true);
      elements["screen-again"].dispatch("click");
      await settle();
      pc.allow({ result: "active", control });
      await settle();
    },
    touch(type, x, y, id = 1, target = "stage") { elements["screen-" + target].dispatch(type, { pointerId: id, clientX: x, clientY: y, button: 0 }); },
    tap(x, y, target) { this.touch("pointerdown", x, y, 1, target); this.touch("pointerup", x, y, 1, target); },
  };
}

const plain = value => JSON.parse(JSON.stringify(value));

test("the phone waits for the PC, shows only authentic pictures and asks for changes", async () => {
  const run = load({ storage: true });
  assert.equal(run.at("view").hidden, true);
  run.view.show(true);
  const page = () => run.document.documentElement.dataset.screenView;
  // Opening the tab alone does not disturb anyone at the PC.
  await run.settle();
  assert.equal(run.requests.length, 0);
  assert.equal(run.at("title").textContent, "Xem màn hình PC");
  assert.equal(run.at("again").textContent, "Bắt đầu xem");
  run.at("again").dispatch("click");
  await run.settle();
  assert.equal(run.at("title").textContent, "Bấm Cho phép trên máy tính");
  assert.equal(page(), "page");
  assert.equal(run.history.state, null);
  const [, start] = run.requests[0];
  assert.equal(start.signature, "signature");
  assert.equal(run.signed[0], `StatHop screen view v1\n${start.id}\n${start.key}`);
  run.pc.allow({ result: "active", control: true });
  await run.settle();
  assert.equal(page(), "open");
  await run.picture({ cursor: [100, 200] }, [[0, 0, [1, 2, 3]], [64, 128, [4]]]);
  assert.deepEqual(run.drawn.map(([, x, y]) => [x, y]), [[0, 0], [64, 128]]);
  assert.equal(run.at("canvas").width, 1920);
  assert.equal(run.at("cover").hidden, true);
  assert.deepEqual(run.pc.after, [0, 1]);
  // A damaged and a repeated update are dropped, and the whole screen is requested.
  await run.picture({}, [[0, 0, [9]]], { damage: true });
  await run.picture({}, [[0, 0, [9]]], { n: 1 });
  assert.equal(run.drawn.length, 2);
  assert.deepEqual(run.pc.after, [0, 1, 0, 0]);
  await run.picture({}, [[0, 0, [9]]], { n: 7 });
  assert.equal(run.drawn.length, 3);
  // Windows hides its lock screen.
  await run.picture({ blocked: true }, [], { n: 8 });
  assert.equal(run.at("title").textContent, "Windows đang che phần này");
  assert.equal(run.at("tool-keyboard").disabled, true);
  await run.picture({}, [[0, 0, [9]]], { n: 9 });
  assert.equal(run.at("cover").hidden, true);
  run.pc.ended = "idle";
  await run.picture({}, [], { n: 10 });
  assert.equal(run.at("title").textContent, "Đã dừng vì không có thao tác");
  assert.equal(run.at("again").textContent, "Xem lại");
  assert.equal(page(), "page");
  assert.equal(run.history.state, null);
  run.view.show(false);
  assert.equal(page(), undefined);
  assert.equal(run.at("view").hidden, true);
});

test("a stream of damaged updates ends the view", async () => {
  const run = load();
  await run.start();
  for (let i = 0; i < 4; i++) await run.picture({}, [], { n: 1 + i, damage: true });
  assert.equal(run.at("title").textContent, "Mất kết nối với máy tính");
});

test("touches turn into clicks, scrolling and dragging at the right place", async () => {
  const run = load();
  await run.start();
  await run.picture({ cursor: [0, 0] });
  const events = async () => { await run.settle(); return plain(run.sent.splice(0)).filter(event => event.kind !== "touch"); };
  const middle = { at: true, x: 32785, y: 32798 };
  run.tap(480, 270);
  assert.deepEqual(await events(), [{ kind: "click", button: "left", ...middle }]);
  // The second tap lands beside the first one. Windows still gets a double-click.
  run.tick(100);
  run.tap(488, 276);
  assert.deepEqual(await events(), [{ kind: "click", button: "left", ...middle }]);
  run.tick(1000);
  run.touch("pointerdown", 480, 270);
  run.tick(500);
  run.touch("pointerup", 480, 270);
  assert.deepEqual(await events(), [{ kind: "click", button: "right", ...middle }]);
  run.at("tool-right").dispatch("click");
  run.tick(1000);
  run.tap(480, 270);
  run.tick(1000);
  run.tap(480, 270);
  assert.deepEqual((await events()).map(event => event.button), ["right", "left"]);
  run.tick(1000);
  run.touch("pointerdown", 480, 270);
  run.touch("pointermove", 480, 220);
  run.touch("pointerup", 480, 220);
  assert.deepEqual(await events(), [{ kind: "scroll", dx: 0, dy: -120, ...middle }]);
  // Tap, then press and move: drag on the PC.
  run.tick(1000);
  run.tap(480, 270);
  run.tick(100);
  run.touch("pointerdown", 480, 270);
  run.touch("pointermove", 960, 540);
  run.touch("pointerup", 960, 540);
  const drag = await events();
  assert.deepEqual(drag.map(event => event.kind), ["click", "down", "point", "up"]);
  assert.deepEqual([drag[1].x, drag[2].x, drag[2].y], [32785, 65535, 65535]);
  // Two fingers that move apart zoom, and nothing reaches the PC.
  run.tick(1000);
  run.touch("pointerdown", 400, 270, 1);
  run.touch("pointerdown", 560, 270, 2);
  run.touch("pointermove", 320, 270, 1);
  run.touch("pointermove", 640, 270, 2);
  run.touch("pointerup", 320, 270, 1);
  run.touch("pointerup", 640, 270, 2);
  assert.deepEqual(await events(), []);
  assert.equal(run.at("map").hidden, false);
  assert.match(run.at("tool-zoom").querySelector("span").textContent, /^Phóng 2/);
  // The pad moves the pointer from where it is and clicks there.
  run.at("tool-monitor").dispatch("click");
  run.tick(1000);
  run.touch("pointerdown", 10, 10, 1, "pad");
  run.touch("pointermove", 40, 10, 1, "pad");
  run.touch("pointerup", 40, 10, 1, "pad");
  run.tap(10, 10, "pad");
  const pad = await events();
  assert.deepEqual(pad.map(event => event.kind), ["point", "click"]);
  assert.equal(pad[0].x, pad[1].x);
});

test("a phone that may only watch sends no clicks", async () => {
  const run = load({ english: true });
  await run.start(false);
  await run.picture({});
  assert.equal(run.at("status").textContent, "View only");
  assert.equal(run.at("tool-keyboard").disabled, true);
  run.tick(30000);
  run.tap(100, 100);
  run.tick(1000);
  run.tap(100, 100);
  await run.settle();
  assert.deepEqual(plain(run.sent), [{ kind: "touch" }]);
  assert.equal(run.at("tip").textContent, "The PC allows viewing only");
});

test("typed text follows keyboards that rewrite words", () => {
  const { phone } = load();
  const start = "\u200b\u200b";
  const steps = values => values.slice(1).map((value, index) => plain(phone.screenTyping(start + values[index], start + value)));
  assert.deepEqual(steps(["", "t", "ti", "tie", "tiê", "tiêng", "tiếng", "tiếng "]), [
    { backspaces: 0, text: "t" }, { backspaces: 0, text: "i" }, { backspaces: 0, text: "e" }, { backspaces: 1, text: "ê" },
    { backspaces: 0, text: "ng" }, { backspaces: 3, text: "ếng" }, { backspaces: 0, text: " " }]);
  assert.deepEqual(steps(["teh", "the "]), [{ backspaces: 2, text: "he " }]);
  assert.deepEqual(steps(["ok 👋", "ok "]), [{ backspaces: 1, text: "" }]);
  // Letters with separate accents count as one, like in the text on the PC.
  assert.deepEqual(steps(["ấ".normalize("NFD"), ""]), [{ backspaces: 1, text: "" }]);
  assert.deepEqual(plain(phone.screenTyping(start, "\u200b")), { backspaces: 1, text: "" });
  assert.deepEqual(plain(phone.screenTyping(start, "")), { backspaces: 1, text: "" });
});

test("the keyboard sends text, keys and combinations", async () => {
  const run = load();
  await run.start();
  await run.picture({});
  run.at("tool-keyboard").dispatch("click");
  assert.equal(run.document.documentElement.dataset.screenView, "typing");
  const field = run.at("field");
  const type = value => { field.value = value; field.dispatch("input", {}); };
  type("\u200b\u200bXin");
  type("\u200b\u200bXinh");
  field.dispatch("keydown", { key: "Enter" });
  assert.equal(field.value, "\u200b\u200b");
  type("\u200b");
  run.at("mod-ctrl").dispatch("click");
  type("\u200b\u200bA");
  run.at("mod-win").dispatch("click");
  run.at("mod-win").dispatch("click");
  run.at("key-paste").dispatch("click");
  await run.settle();
  assert.deepEqual(plain(run.sent), [{ kind: "text", text: "Xin" }, { kind: "text", text: "h" }, { kind: "key", key: "enter" },
    { kind: "key", key: "backspace" }, { kind: "key", key: "a", mods: ["ctrl"] }, { kind: "key", key: "win" }, { kind: "key", key: "v", mods: ["ctrl"] }]);
  field.dispatch("blur");
  assert.equal(run.document.documentElement.dataset.screenView, "open");
  // The PC did not grant typing.
  const locked = load({ input: false });
  await locked.start();
  await locked.picture({});
  locked.at("tool-keyboard").dispatch("click");
  assert.equal(locked.document.documentElement.dataset.screenView, "open");
});

test("choosing the other screen does not wait for a change on the first one", async () => {
  const run = load();
  await run.start();
  await run.picture({ screens: 2 }, [[0, 0, [1]]]);
  run.at("tool-monitor").dispatch("click");
  await run.settle();
  assert.deepEqual(run.pc.screens.slice(-1), [1]);
  assert.deepEqual(run.pc.after.slice(-1), [0]);
  run.pc.waiting.splice(0, run.pc.waiting.length - 1);
  await run.picture({ screens: 2, screen: 1 }, [[0, 0, [2]]]);
  assert.equal(run.drawn.length, 2);
  assert.equal(run.at("tool-monitor").querySelector("span").textContent, "Màn hình 2");
});

test("stopping and going back return to the start page", async () => {
  const run = load();
  for (const leave of [() => run.at("stop").dispatch("click"), () => run.history.back()]) {
    await run.start();
    await run.picture({}, [], { n: 1 });
    leave();
    await run.settle();
    assert.equal(run.requests.at(-1)[0], "stop");
    assert.equal(run.document.documentElement.dataset.screenView, "page");
    assert.equal(run.at("again").textContent, "Bắt đầu xem");
    assert.equal(run.history.state, null);
    run.view.show(false);
    run.pc.waiting.length = 0;
  }
});

test("a phone that the PC trusts starts with the tab", async () => {
  const active = (path, body, json) => {
    if (!path.endsWith("/start")) return undefined;
    json({ result: "active", control: true, key: body.key });
    return true;
  };
  const first = load({ answer: active });
  first.view.show(true);
  first.at("again").dispatch("click");
  await first.settle();
  assert.equal(first.kept.get("stathop-screen-direct"), "yes");
  // The PC asks again, so the next visit waits for a tap.
  const run = load({ direct: true });
  run.view.show(true);
  await run.settle();
  assert.deepEqual(run.requests.map(([path]) => path), ["start", "pictures"]);
  assert.equal(run.kept.size, 0);
  // Another tab withdraws the question.
  run.view.show(false);
  await run.settle();
  assert.equal(run.requests.at(-1)[0], "stop");
  assert.equal(load({ direct: true, screen: "off" }).requests.length, 0);
});

test("refusals and lost sessions are explained", async () => {
  const off = load({ screen: "off", english: true });
  off.view.show(true);
  assert.equal(off.at("title").textContent, "Screen viewing is off");
  assert.equal(off.at("again").hidden, true);
  off.view.update({ screen: "on", name: "PC", usable: true });
  assert.equal(off.at("again").textContent, "Start viewing");
  assert.equal(off.at("again").hidden, false);
  // A gap in the connection does not change the page.
  off.view.update({ screen: undefined, name: "PC", usable: false });
  assert.equal(off.at("again").hidden, false);
  off.view.update({ screen: undefined, name: "PC", usable: true });
  assert.equal(off.at("title").textContent, "The PC does not allow pointer control");
  assert.equal(off.requests.length, 0);

  const refused = load();
  refused.view.show(true);
  refused.at("again").dispatch("click");
  await refused.settle();
  refused.pc.allow({ result: "denied" });
  await refused.settle();
  assert.equal(refused.at("again").textContent, "Hỏi lại");
  refused.at("again").dispatch("click");
  await refused.settle();
  assert.equal(refused.requests.filter(([path]) => path === "start").length, 2);
  // Cancelling withdraws the question on the PC.
  refused.at("again").dispatch("click");
  await refused.settle();
  assert.equal(refused.requests.at(-1)[0], "stop");
  assert.equal(refused.at("again").textContent, "Bắt đầu xem");

  const gone = load({ answer: (path, body, json) => path.endsWith("/start") ? (json({ error: "pair_required" }, 401), true) : undefined });
  gone.view.show(true);
  gone.at("again").dispatch("click");
  await gone.settle();
  assert.equal(gone.left, true);
  assert.equal(gone.at("view").hidden, true);
});

test("a view continues after a gap without a new question", async () => {
  const run = load();
  await run.start();
  await run.picture({}, [[0, 0, [1]]], { n: 1 });
  const lose = async () => {
    // The page was hidden, and the PC ended the view meanwhile.
    run.pc.earlier = run.pc.key;
    run.pc.waiting.length = 0;
    run.document.hidden = true;
    run.document.dispatch("visibilitychange");
    run.tick(30000);
    await run.settle();
    run.pc.ended = "gone";
    run.document.hidden = false;
    run.document.dispatch("visibilitychange");
    await run.settle();
    run.pc.resumed = "active";
    run.tick(300);
    await run.settle();
  };
  await lose();
  assert.equal(run.at("view").dataset.state, "lost");
  assert.equal(run.at("tip").textContent, "Mất kết nối. Đang nối lại…");
  assert.equal(run.at("cover").hidden, true);
  assert.equal(run.document.documentElement.dataset.screenView, "open");
  const starts = run.requests.filter(([path]) => path === "start");
  assert.equal(starts.length, 2);
  assert.equal(starts[1][1].resume, starts[0][1].id);
  // Taps during the gap are not sent later.
  run.tap(480, 270);
  run.tick(1000);
  await run.settle();
  run.pc.waiting.splice(0, run.pc.waiting.length - 1);
  await run.picture({}, [[0, 0, [2]]], { n: 1 });
  assert.equal(run.at("view").dataset.state, "live");
  assert.equal(run.at("tip").hidden, true);
  assert.equal(run.drawn.length, 2);
  assert.equal(run.sent.length, 0);
  run.tick(1000);
  run.tap(480, 270);
  await run.settle();
  assert.deepEqual(plain(run.sent).map(event => event.kind).filter(kind => kind !== "touch"), ["click"]);
});

test("a long gap ends the view and does not disturb the PC", async () => {
  const run = load();
  await run.start();
  await run.picture({}, [[0, 0, [1]]], { n: 1 });
  run.pc.earlier = run.pc.key;
  run.pc.away = true;
  run.at("tool-keyboard").dispatch("click");
  // A tap notices the gap before the waiting request does.
  run.tick(1000);
  run.tap(480, 270);
  for (let i = 0; i < 6; i++) { await run.settle(); run.tick(400); }
  await run.settle();
  assert.equal(run.at("view").dataset.state, "lost");
  assert.equal(run.document.documentElement.dataset.screenView, "open");
  run.pc.away = false;
  run.pc.resumed = "gone";
  run.tick(1000);
  await run.settle();
  assert.equal(run.at("title").textContent, "Mất kết nối với máy tính");
  assert.equal(run.at("again").textContent, "Xem lại");
  // Without any network the phone gives up after a minute.
  const cut = load();
  await cut.start();
  await cut.picture({}, [], { n: 1 });
  cut.pc.away = true;
  cut.pc.waiting.length = 0;
  cut.window.dispatch("nothing");
  cut.tick(14000);
  for (let i = 0; i < 80 && cut.at("view").dataset.state !== "ended"; i++) { await cut.settle(); cut.tick(1000); }
  assert.equal(cut.at("title").textContent, "Mất kết nối với máy tính");
});

test("the second page of keys and connected keyboards send combinations", async () => {
  const run = load();
  await run.start();
  await run.picture({}, [], { n: 1 });
  run.at("tool-keyboard").dispatch("click");
  assert.equal(run.at("more").hidden, true);
  run.at("mod-shift").dispatch("click");
  run.at("key-more").dispatch("click");
  assert.equal(run.at("more").hidden, false);
  assert.equal(run.at("keys-main").hidden, true);
  const press = keys => run.more.find(button => button.dataset.keys === keys).dispatch("click");
  press("f10");
  press("alt+tab");
  press("pagedown");
  const field = run.at("field"), key = (name, held = {}) => field.dispatch("keydown", { key: name, ...held });
  key("F5");
  key("c", { ctrlKey: true });
  key("ArrowLeft", { shiftKey: true });
  key("@", { ctrlKey: true, altKey: true });
  key("q", { ctrlKey: true, altKey: true });
  key("a");
  await run.settle();
  assert.deepEqual(plain(run.sent), [{ kind: "key", key: "f10", mods: ["shift"] }, { kind: "key", key: "tab", mods: ["alt"] }, { kind: "key", key: "pagedown" },
    { kind: "key", key: "f5" }, { kind: "key", key: "c", mods: ["ctrl"] }, { kind: "key", key: "left", mods: ["shift"] }]);
  run.pc.result = "elevated";
  key("Enter");
  await run.settle();
  assert.match(run.at("tip").textContent, /quyền quản trị/);
  // The trackpad mode is kept for the next visit.
  run.at("mode-pad").dispatch("click");
  assert.equal(run.kept.get("stathop-screen-mode"), "pad");
});
