import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { runInNewContext } from "node:vm";
import { webcrypto } from "node:crypto";

const source = readFileSync(new URL("./trackpad.js", import.meta.url), "utf8");
const markup = readFileSync(new URL("./index.html", import.meta.url), "utf8").replace(/<!-- planned -->[\s\S]*?<!-- \/planned -->/g, "");
const settle = () => new Promise(setImmediate);
const reply = (data, status = 200) => ({ status, json: async () => data });
function deferred() {
  let resolve, reject;
  const promise = new Promise((done, fail) => { resolve = done; reject = fail; });
  return { promise, resolve, reject };
}

function node() {
  const listeners = new Map();
  return {
    textContent: "", value: "", dataset: {}, hidden: true, disabled: true, open: true,
    addEventListener(type, callback) { listeners.set(type, callback); },
    setAttribute(name, value) { this[name] = value; },
    setPointerCapture() {},
    dispatch(type, event = {}) { return listeners.get(type)?.({ preventDefault() {}, ...event }); },
  };
}

function loadTrackpad({ intercept, available = true, preferences = new Map() } = {}) {
  const elements = Object.fromEntries([...markup.matchAll(/id="(trackpad-[^"]+)"/g)].map(([, id]) => [id, node()]));
  const document = node(), window = node();
  document.hidden = false;
  document.querySelector = (selector) => elements[selector.slice(1)];
  let now = 1000, timerID = 0, english = false, currentToken = "paired-phone";
  let onLanguageChange, unauthorized = 0;
  const timers = new Map(), calls = [];
  const api = runInNewContext(source + "\n({ create: trackpadController, words: trackpadWords })", {
    document, window, crypto: webcrypto, btoa, AbortController, Date: { now: () => now },
    localStorage: { getItem: (key) => preferences.get(key), setItem: (key, value) => preferences.set(key, value) },
    setTimeout(callback, delay) { const id = ++timerID; timers.set(id, { at: now + delay, callback }); return id; },
    clearTimeout(id) { timers.delete(id); },
    setInterval(callback, delay) { const id = ++timerID; timers.set(id, { at: now + delay, callback, interval: delay }); return id; },
    clearInterval(id) { timers.delete(id); },
    fetch: async (path, options) => {
      const body = JSON.parse(options.body);
      calls.push({ path, options, body, time: now });
      const custom = intercept?.(path, options, body, calls);
      if (custom !== undefined) return custom;
      if (path.endsWith("/start")) return reply({ result: "active", next: 1, leaseMs: 2500 });
      if (path.endsWith("/events")) return reply({ result: "sent", next: body.sequence + 1 });
      return reply({ result: "stopped" });
    },
  });
  const language = {
    get english() { return english; },
    text: (key) => api.words[key]?.[english ? 1 : 0] || "",
    onChange(callback) { onLanguageChange = callback; },
  };
  const controller = api.create({ language, token: () => currentToken,
    unauthorized() { unauthorized++; controller.disconnect(); currentToken = ""; },
  });
  controller.update(available);
  const pad = elements["trackpad-area"];
  const wheel = elements["trackpad-drag"];
  return {
    ...elements, calls, preferences,
    get unauthorized() { return unauthorized; },
    start: () => controller.start(),
    down: (pointerId, clientX = 10, clientY = 10) => pad.dispatch("pointerdown", { pointerId, clientX, clientY, button: 0 }),
    move: (pointerId, clientX, clientY) => pad.dispatch("pointermove", { pointerId, clientX, clientY }),
    up: (pointerId, clientX = 10, clientY = 10) => pad.dispatch("pointerup", { pointerId, clientX, clientY }),
    wheelDown: (pointerId, clientX = 10, clientY = 50, extra = {}) => wheel.dispatch("pointerdown", { pointerId, clientX, clientY, button: 0, isPrimary: true, ...extra }),
    wheelMove: (pointerId, clientX, clientY) => wheel.dispatch("pointermove", { pointerId, clientX, clientY }),
    wheelUp: (pointerId, clientX = 10, clientY = 50) => wheel.dispatch("pointerup", { pointerId, clientX, clientY }),
    frames: () => calls.filter(({ path }) => path.endsWith("/events")).map(({ body }) => body),
    events: () => calls.filter(({ path }) => path.endsWith("/events")).flatMap(({ body }) => body.events).filter(({ kind }) => kind !== "keepalive"),
    async tick(ms) {
      const until = now + ms;
      for (;;) {
        const due = [...timers].filter(([, timer]) => timer.at <= until).sort((a, b) => a[1].at - b[1].at)[0];
        if (!due) break;
        const [id, timer] = due;
        now = timer.at;
        if (timer.interval) timer.at += timer.interval;
        else timers.delete(id);
        timer.callback();
        await settle();
      }
      now = until;
      await settle();
    },
    jump(ms) { now += ms; },
    hide() { document.hidden = true; document.dispatch("visibilitychange"); },
    show() { document.hidden = false; document.dispatch("visibilitychange"); },
    windowEvent: (type) => window.dispatch(type),
    update(supported = available, token = currentToken) { currentToken = token; controller.update(supported); },
    disconnect: () => controller.disconnect(),
    setVisible: (visible) => controller.setVisible(visible),
    flipLanguage() { english = !english; onLanguageChange(); },
  };
}

test("trackpad is hidden on unsupported computers and needs explicit activation", async () => {
  const unsupported = loadTrackpad({ available: false });
  assert.equal(unsupported["trackpad-settings"].hidden, true);
  await unsupported.start();
  assert.equal(unsupported.calls.length, 0);
  const page = loadTrackpad();
  assert.equal(page["trackpad-settings"].hidden, false);
  assert.equal(page.calls.length, 0);
  await page.start();
  assert.equal(page["trackpad-area"]["aria-disabled"], "false");
  assert.equal(page.calls[0].options.headers.Authorization, "Bearer paired-phone");
  assert.match(page.calls[0].body.id, /^[A-Za-z0-9_-]{22}$/);
});

test("the default sensitivity is 2x while a saved choice is preserved", async () => {
  const page = loadTrackpad();
  assert.equal(page["trackpad-speed"].value, "2");
  assert.equal(page["trackpad-speed-value"].textContent, "2.0×");
  const preferences = new Map([["syncvoice-trackpad-speed", "2.5"]]);
  const saved = loadTrackpad({ preferences });
  assert.equal(saved["trackpad-speed"].value, "2.5");
  await saved.start();
  saved.wheelDown(1); saved.wheelUp(1, 10, 30); await saved.tick(24);
  assert.deepEqual(saved.events(), [{ kind: "scroll", dx: 0, dy: 50 }]);
  assert.equal(loadTrackpad({ preferences: new Map([["syncvoice-trackpad-speed", "invalid"]]) })["trackpad-speed"].value, "2");
});

test("tapping the wheel toggles hold once despite the following browser click", async () => {
  const page = loadTrackpad(); await page.start();
  page.wheelDown(1); page.wheelMove(1, 12, 53); page.wheelUp(1, 12, 53);
  assert.equal(page["trackpad-drag"]["aria-pressed"], "true");
  page["trackpad-drag"].dispatch("click", { detail: 1, pointerType: "touch" });
  page["trackpad-drag"].dispatch("lostpointercapture", { pointerId: 1 });
  await settle();
  assert.equal(page["trackpad-drag"]["aria-pressed"], "true");
  assert.equal(page["trackpad-left"].disabled, false);
  page.wheelDown(2); page.wheelUp(2);
  page["trackpad-drag"].dispatch("click", { detail: 1 });
  await settle();
  assert.deepEqual(page.events(), [{ kind: "down", button: "left" }, { kind: "up", button: "left" }]);
  // Keyboard and assistive-technology clicks do not have a pointer sequence.
  page["trackpad-drag"].dispatch("click", { detail: 0 }); await settle();
  assert.equal(page["trackpad-drag"]["aria-pressed"], "true");
});

test("vertical wheel swipes scroll both ways at 2x without toggling hold", async () => {
  const page = loadTrackpad(); await page.start();
  page.wheelDown(1, 10, 100); page.wheelMove(1, 12, 80); page.wheelUp(1, 12, 70);
  page["trackpad-drag"].dispatch("click", { detail: 1 });
  await page.tick(24);
  page.wheelDown(2, 10, 40); page.wheelUp(2, 10, 80);
  page["trackpad-drag"].dispatch("click", { detail: 0, pointerType: "touch" });
  page["trackpad-drag"].dispatch("lostpointercapture", { pointerId: 2 });
  await page.tick(24);
  assert.deepEqual(page.events(), [{ kind: "scroll", dx: 0, dy: 60 }, { kind: "scroll", dx: 0, dy: -80 }]);
  assert.equal(page["trackpad-drag"]["aria-pressed"], "false");
  assert.equal(page["trackpad-left"].disabled, false);
});

test("wheel scrolling retains fractional movement at low sensitivity", async () => {
  const page = loadTrackpad({ preferences: new Map([["syncvoice-trackpad-speed", "0.5"]]) });
  await page.start(); page.wheelDown(1, 10, 100);
  for (const y of [86.5, 86, 85.5, 85]) page.wheelMove(1, 10, y);
  page.wheelUp(1, 10, 85); await page.tick(24);
  assert.deepEqual(page.events(), [{ kind: "scroll", dx: 0, dy: 7 }]);
});

test("wheel swipes release an existing drag before the first scroll", async () => {
  const page = loadTrackpad(); await page.start();
  page["trackpad-drag"].dispatch("click"); await settle();
  page.wheelDown(1); page.wheelMove(1, 10, 30); page.wheelUp(1, 10, 30);
  page["trackpad-drag"].dispatch("click", { detail: 1 });
  await settle();
  await page.tick(24);
  assert.deepEqual(page.events(), [{ kind: "down", button: "left" }, { kind: "up", button: "left" }, { kind: "scroll", dx: 0, dy: 40 }]);
  assert.equal(page["trackpad-drag"]["aria-pressed"], "false");
});

test("horizontal wheel gestures, long presses and extra fingers cannot become hold taps", async () => {
  const page = loadTrackpad(); await page.start();
  page.wheelDown(1); page.wheelMove(1, 40, 52); page.wheelUp(1, 40, 52);
  page.wheelDown(2); await page.tick(400); page.wheelUp(2);
  page.wheelDown(3); page.wheelDown(4, 12, 50, { isPrimary: false }); page.wheelUp(3); page.wheelUp(4);
  page.wheelDown(5); page.down(6); page.wheelUp(5); page.up(6);
  await page.tick(500);
  assert.deepEqual(page.events(), []);
});

for (const reason of ["pointercancel", "lostpointercapture"]) {
  test(`wheel ${reason} stops control and cannot become a late tap`, async () => {
    const page = loadTrackpad(); await page.start();
    page["trackpad-drag"].dispatch("click"); await settle();
    page.wheelDown(1);
    page["trackpad-drag"].dispatch(reason, { pointerId: 1 });
    page.wheelUp(1); page["trackpad-drag"].dispatch("click", { detail: 1 }); await settle();
    assert.equal(page["trackpad-drag"]["aria-pressed"], "false");
    assert.equal(page["trackpad-left"].disabled, true);
    assert.equal(page.calls.at(-1).path, "/api/trackpad/stop");
    assert.deepEqual(page.events(), [{ kind: "down", button: "left" }]);
  });
}

test("leaving the tab cancels an in-flight wheel gesture without replaying it", async () => {
  const pending = deferred();
  const page = loadTrackpad({ intercept(path) { if (path.endsWith("/events")) return pending.promise; } });
  page.wheelDown(1); page.wheelUp(1); assert.equal(page.calls.length, 0);
  await page.start(); page.wheelDown(2); page.wheelMove(2, 10, 30); await page.tick(24);
  page.setVisible(false); page.wheelUp(2, 10, 20); page["trackpad-drag"].dispatch("click", { detail: 1 });
  pending.resolve(reply({ result: "sent", next: 2 })); await settle();
  page.setVisible(true); await page.tick(10000);
  assert.equal(page.frames().length, 1);
  assert.deepEqual(page.events(), [{ kind: "scroll", dx: 0, dy: 40 }]);
  assert.equal(page["trackpad-area"].dataset.active, "false");
  assert.equal(page["trackpad-drag"]["aria-pressed"], "false");
});

test("movement is coalesced without losing total relative distance or emitting clicks", async () => {
  const page = loadTrackpad();
  await page.start();
  page.down(1, 0, 0);
  for (let x = 1; x <= 20; x++) page.move(1, x, 10);
  page.up(1, 20, 10);
  await page.tick(24);
  assert.equal(page.events().length, 1);
  assert.deepEqual(page.events()[0], { kind: "move", dx: 40, dy: 20 });
});

test("tap and double tap emit one ordered click per tap", async () => {
  const page = loadTrackpad();
  await page.start();
  page.down(1); page.up(1); await settle();
  page.down(2); page.up(2); await page.tick(24);
  assert.deepEqual(page.events(), [{ kind: "click", button: "left" }, { kind: "click", button: "left" }]);
  assert.deepEqual(page.frames().map(({ sequence }) => sequence), [1, 2]);
});

test("two-finger tap produces a right click without moving the cursor", async () => {
  const page = loadTrackpad();
  await page.start();
  page.down(1, 10, 10); page.down(2, 40, 10); page.up(1, 10, 10); page.up(2, 40, 10);
  await settle();
  assert.deepEqual(page.events(), [{ kind: "click", button: "right" }]);
});

test("PC trackpad settings update while connected and govern gestures", async () => {
  let changed = false;
  const options = {speed:2, speedRevision:1, acceleration:false, naturalScroll:false, vibrate:false,
    twoFinger:"left", swipeHorizontal:"switch", swipeUp:"task-view", holdDrag:false};
  const page = loadTrackpad({intercept(path, _, body) {
    if (path.endsWith("/start")) return reply({result:"active", next:1, leaseMs:2500, modifiers:true, preferences:options});
    if (path.endsWith("/events")) return reply({result:"sent", next:body.sequence+1, preferences:changed ? {...options, twoFinger:"off"} : options});
  }});
  await page.start();
  page.down(1, 10, 10); page.down(2, 40, 10); page.up(1, 10, 10); page.up(2, 40, 10);
  await settle();
  assert.deepEqual(page.events(), [{kind:"click",button:"left"}]);
  changed = true;
  await page.tick(624);
  page.down(3, 10, 10); page.down(4, 40, 10); page.up(3, 10, 10); page.up(4, 40, 10);
  await settle();
  assert.equal(page.events().length, 1);
  page.down(5, 10, 10); await page.tick(450); page.up(5, 10, 10);
  assert.equal(page.events().length, 1);
  page.down(6, 10, 10); page.down(7, 40, 10); page.down(8, 70, 10);
  page.move(6, 70, 10); page.move(7, 100, 10); page.move(8, 130, 10);
  page.up(6,70,10); page.up(7,100,10); page.up(8,130,10);
  await settle();
  assert.deepEqual(page.events().at(-1), {kind:"gesture",key:"next-window"});
});

test("two-finger scrolling does not turn into cursor movement after a finger lifts", async () => {
  const page = loadTrackpad();
  await page.start();
  page.down(1, 10, 10); page.down(2, 40, 10);
  page.move(1, 30, 30); page.move(2, 60, 30);
  page.up(1, 30, 30); page.move(2, 90, 30); page.up(2, 90, 30);
  await page.tick(24);
  assert.deepEqual(page.events(), [{ kind: "scroll", dx: -60, dy: 60 }]);
});

test("long press then drag emits down, motion and up without an extra click", async () => {
  const page = loadTrackpad();
  await page.start();
  page.down(1, 10, 10);
  await page.tick(450);
  assert.equal(page["trackpad-drag"]["aria-pressed"], "true");
  page.move(1, 50, 10); page.up(1, 50, 10);
  await page.tick(24);
  assert.deepEqual(page.events(), [{ kind: "down", button: "left" }, { kind: "move", dx: 80, dy: 0 }, { kind: "up", button: "left" }]);
});

test("drag lock stays held across finger lifts until explicitly released", async () => {
  const page = loadTrackpad();
  await page.start();
  page["trackpad-drag"].dispatch("click"); await settle();
  page.down(1, 10, 10); page.move(1, 30, 10); page.up(1, 30, 10);
  await page.tick(24);
  assert.equal(page["trackpad-drag"]["aria-pressed"], "true");
  page["trackpad-drag"].dispatch("click"); await page.tick(24);
  assert.equal(page["trackpad-drag"]["aria-pressed"], "false");
  assert.deepEqual(page.events().map(({ kind }) => kind), ["down", "move", "up"]);
});

test("two-finger gestures first release an existing drag", async () => {
  const page = loadTrackpad();
  await page.start();
  page["trackpad-drag"].dispatch("click"); await settle();
  page.down(1); page.down(2, 40, 10); page.up(1); page.up(2, 40, 10);
  await settle();
  await page.tick(24);
  assert.deepEqual(page.events().map(({ kind }) => kind), ["down", "up", "click"]);
  assert.equal(page.events()[2].button, "right");
});

for (const reason of ["pointercancel", "lostpointercapture"]) {
  test(`${reason} stops and releases an active gesture`, async () => {
    const page = loadTrackpad();
    await page.start(); page.down(1); await page.tick(450);
    page["trackpad-area"].dispatch(reason, { pointerId: 1 });
    await settle();
    assert.equal(page["trackpad-left"].disabled, true);
    assert.equal(page.calls.at(-1).path, "/api/trackpad/stop");
    assert.equal(page.calls.at(-1).options.keepalive, true);
  });
}

test("normal lost capture after pointer-up does not deactivate the trackpad", async () => {
  const page = loadTrackpad(); await page.start(); page.down(1); page.up(1);
  page["trackpad-area"].dispatch("lostpointercapture", { pointerId: 1 }); await settle();
  assert.equal(page["trackpad-left"].disabled, false);
  assert.equal(page.calls.some(({ path }) => path.endsWith("/stop")), false);
});

test("hiding the phone page releases control and showing it does not silently resume", async () => {
  const page = loadTrackpad(); await page.start();
  page["trackpad-drag"].dispatch("click"); await settle();
  page.hide(); page.show(); await page.tick(10000);
  assert.equal(page["trackpad-drag"]["aria-pressed"], "false");
  assert.equal(page["trackpad-left"].disabled, true);
  assert.equal(page.calls.filter(({ path }) => path.endsWith("/stop")).length, 1);
});

for (const reason of ["blur", "pagehide", "offline"]) {
  test(`${reason} releases mouse control immediately`, async () => {
    const page = loadTrackpad(); await page.start();
    page.windowEvent(reason); await settle();
    assert.equal(page.calls.at(-1).path, "/api/trackpad/stop");
    assert.equal(page["trackpad-left"].disabled, true);
  });
}

test("idle heartbeat renews control without pointer motion", async () => {
  const page = loadTrackpad(); await page.start(); await page.tick(3100);
  assert.equal(page["trackpad-left"].disabled, false);
  assert.ok(page.frames().length >= 4);
  assert.equal(page.events().length, 0);
});

test("slow or lost acknowledgment stops the stream and never replays queued clicks", async () => {
  const pending = deferred();
  const page = loadTrackpad({ intercept(path) { if (path.endsWith("/events")) return pending.promise; } });
  await page.start();
  page["trackpad-left"].dispatch("click"); page["trackpad-right"].dispatch("click");
  await settle();
  assert.equal(page.frames().length, 1);
  pending.reject(new Error("lost")); await settle(); await page.tick(10000);
  assert.equal(page.frames().length, 1);
  assert.equal(page["trackpad-right"].disabled, true);
  assert.match(page["trackpad-status"].textContent, /Mất liên lạc/);
});

test("request timeout releases a drag even if no acknowledgment arrives", async () => {
  const page = loadTrackpad({ intercept(path, options) {
    if (path.endsWith("/events")) return new Promise((_, reject) => options.signal.addEventListener("abort", () => reject(new Error("timeout"))));
  } });
  await page.start(); page["trackpad-drag"].dispatch("click");
  await page.tick(1200);
  assert.equal(page["trackpad-left"].disabled, true);
  assert.equal(page.calls.at(-1).path, "/api/trackpad/stop");
});

test("an expired local lease never sends a delayed click", async () => {
  const page = loadTrackpad(); await page.start(); page.jump(3000);
  page["trackpad-left"].dispatch("click"); await settle();
  assert.equal(page.frames().length, 0);
  assert.equal(page["trackpad-left"].disabled, true);
});

test("late acknowledgment from an old activation cannot change a new session", async () => {
  const old = deferred(); let first = true;
  const page = loadTrackpad({ intercept(path) {
    if (path.endsWith("/events") && first) { first = false; return old.promise; }
  } });
  await page.start(); page["trackpad-left"].dispatch("click"); await settle();
  page.setVisible(false); page.setVisible(true); await page.start();
  old.resolve(reply({ result: "sent", next: 99 })); await settle();
  page["trackpad-right"].dispatch("click"); await settle();
  assert.equal(page.frames()[1].sequence, 1);
  assert.notEqual(page.frames()[0].id, page.frames()[1].id);
});

test("revocation forgets pairing and rejected input does not retry", async () => {
  const page = loadTrackpad({ intercept(path) { if (path.endsWith("/events")) return reply({ error: "pair_required" }, 401); } });
  await page.start(); page["trackpad-left"].dispatch("click"); await settle();
  assert.equal(page.unauthorized, 1);
  assert.equal(page["trackpad-settings"].hidden, true);
  await page.tick(10000); assert.equal(page.frames().length, 1);
});

test("another phone's ownership is reported without taking over", async () => {
  const page = loadTrackpad({ intercept(path) { if (path.endsWith("/start")) return reply({ result: "busy" }, 409); } });
  await page.start();
  assert.match(page["trackpad-status"].textContent, /Một điện thoại khác/);
  assert.equal(page.frames().length, 0);
});

test("capability or pairing changes stop the active control session", async () => {
  const page = loadTrackpad(); await page.start();
  page.update(true, "new-phone-token"); await settle();
  assert.equal(page["trackpad-left"].disabled, true);
  assert.equal(page.calls.at(-1).options.headers.Authorization, "Bearer paired-phone");
  await page.start(); page.update(false); await settle();
  assert.equal(page["trackpad-settings"].hidden, true);
});

test("sensitivity and language changes preserve active control", async () => {
  const page = loadTrackpad(); await page.start();
  page["trackpad-speed"].value = "2"; page["trackpad-speed"].dispatch("input"); page.flipLanguage();
  assert.equal(page["trackpad-status"].textContent, "Trackpad is active.");
  assert.equal(page["trackpad-speed-value"].textContent, "2.0×");
  assert.equal(page.preferences.get("syncvoice-trackpad-speed"), "2");
  page.down(1, 0, 0); page.move(1, 10, 0); page.up(1, 10, 0); await page.tick(24);
  assert.equal(page.events()[0].dx, 20);
});

test("a final pointer-up position is motion rather than an accidental tap", async () => {
  const page = loadTrackpad(); await page.start(); page.down(1, 0, 0); page.up(1, 50, 0); await page.tick(24);
  assert.deepEqual(page.events(), [{ kind: "move", dx: 100, dy: 0 }]);
});

test("keyboard movement and explicit buttons use the same ordered stream", async () => {
  const page = loadTrackpad(); await page.start();
  page["trackpad-area"].dispatch("keydown", { key: "ArrowRight" });
  page["trackpad-area"].dispatch("keydown", { key: "Enter" }); await page.tick(24);
  assert.deepEqual(page.events(), [{ kind: "move", dx: 12, dy: 0 }, { kind: "click", button: "left" }]);
});

test("a large event queue is sent as bounded sequential frames", async () => {
  const pending = deferred(); let first = true;
  const page = loadTrackpad({ intercept(path) {
    if (path.endsWith("/events") && first) { first = false; return pending.promise; }
  } });
  await page.start(); page["trackpad-left"].dispatch("click");
  for (let i = 0; i < 40; i++) page["trackpad-right"].dispatch("click");
  assert.equal(page.frames().length, 1);
  pending.resolve(reply({ result: "sent", next: 2 })); await settle();
  await page.tick(100);
  assert.equal(page.events().length, 41);
  assert.ok(page.frames().every(({ events }) => events.length <= 16));
  assert.deepEqual(page.frames().map(({ sequence }) => sequence), [1, 2, 3, 4]);
});

test("excessive queued clicks stop control instead of executing a delayed burst", async () => {
  const pending = deferred();
  const page = loadTrackpad({ intercept(path) { if (path.endsWith("/events")) return pending.promise; } });
  await page.start(); page["trackpad-left"].dispatch("click");
  for (let i = 0; i < 65; i++) page["trackpad-right"].dispatch("click");
  assert.equal(page["trackpad-left"].disabled, true);
  assert.match(page["trackpad-status"].textContent, /Kết nối đang chậm/);
  pending.resolve(reply({ result: "sent", next: 2 })); await settle(); await page.tick(10000);
  assert.equal(page.frames().length, 1);
});

test("leaving the panel or hiding during activation prevents a late activation", async () => {
  const pending = deferred();
  const page = loadTrackpad({ intercept(path) { if (path.endsWith("/start")) return pending.promise; } });
  const starting = page.start(); page.hide(); pending.resolve(reply({ result: "active", next: 1, leaseMs: 2500 }));
  await starting; page.show();
  assert.equal(page["trackpad-left"].disabled, true);
  const fresh = loadTrackpad(); await fresh.start();
  fresh.setVisible(false);
  assert.equal(fresh["trackpad-left"].disabled, true);
  assert.equal(fresh.calls.at(-1).path, "/api/trackpad/stop");
});

test("a quick return waits for the previous release before starting a new owner", async () => {
  const stopped = deferred();
  const page = loadTrackpad({ intercept(path) { if (path.endsWith("/stop")) return stopped.promise; } });
  await page.start();
  page.setVisible(false); page.setVisible(true);
  const returning = page.start();
  await settle();
  assert.equal(page.calls.filter(({ path }) => path.endsWith("/start")).length, 1);
  assert.equal(page["trackpad-status"].textContent, "Đang kết nối trackpad…");
  stopped.resolve(reply({ result: "stopped" })); await returning;
  assert.deepEqual(page.calls.map(({ path }) => path), ["/api/trackpad/start", "/api/trackpad/stop", "/api/trackpad/start"]);
  assert.notEqual(page.calls[0].body.id, page.calls[2].body.id);
  assert.equal(page["trackpad-area"].dataset.active, "true");
  assert.equal(page.events().length, 0);
});

test("leaving again while waiting for release cancels the pending auto-start", async () => {
  const stopped = deferred();
  const page = loadTrackpad({ intercept(path) { if (path.endsWith("/stop")) return stopped.promise; } });
  await page.start(); page.setVisible(false); page.setVisible(true);
  const returning = page.start();
  page.setVisible(false);
  stopped.resolve(reply({ result: "stopped" })); await returning;
  assert.equal(page.calls.filter(({ path }) => path.endsWith("/start")).length, 1);
  assert.equal(page["trackpad-area"].dataset.active, "false");
});

test("an invalid activation response cannot start an unbounded control session", async () => {
  const page = loadTrackpad({ intercept(path) { if (path.endsWith("/start")) return reply({ result: "active", next: 1 }); } });
  await page.start(); await page.tick(10000);
  assert.equal(page["trackpad-left"].disabled, true);
  assert.equal(page.frames().length, 0);
});

test("the side scroll strip never clicks or toggles hold on tap and swipe", async () => {
  const page = loadTrackpad();
  await page.start();
  const strip = page["trackpad-scroll"];
  strip.getBoundingClientRect = () => ({top: 10, height: 200});
  const point = (action, id, y) => strip.dispatch(action, {
    pointerId: id, clientX: 16, clientY: y, currentTarget: strip, stopPropagation() {},
  });
  point("pointerdown", 1, 12);
  point("pointerup", 1, 12);
  await page.tick(24);
  point("pointerdown", 2, 20);
  point("pointermove", 2, 45);
  point("pointerup", 2, 60);
  await page.tick(24);
  assert.deepEqual(page.events(), [{kind:"scroll", dx:0, dy:120}, {kind:"scroll", dx:0, dy:-80}]);
  assert.equal(page["trackpad-drag"]["aria-pressed"], "false");
});

test("modifier buttons hold and release, and clear when leaving Control", async () => {
  const page = loadTrackpad({ intercept: (path) => path.endsWith("/start") ?
    reply({ result:"active", next: 1, leaseMs: 2500, modifiers:true }) : undefined });
  await page.start();
  for (const key of ["ctrl","alt","shift","win"]) {
    const button = page["trackpad-key-" + key];
    assert.equal(button.disabled, false);
    button.dispatch("click");
    assert.equal(button["aria-pressed"], "true");
    await settle();
    button.dispatch("click");
    assert.equal(button["aria-pressed"], "false");
    await settle();
  }
  assert.deepEqual(page.events().map(e => e.kind + ":" + e.key),
    ["keyDown:ctrl","keyUp:ctrl","keyDown:alt","keyUp:alt","keyDown:shift","keyUp:shift","keyDown:win","keyUp:win"]);
  page["trackpad-key-ctrl"].dispatch("click");
  await settle();
  page.setVisible(false);
  assert.equal(page["trackpad-key-ctrl"]["aria-pressed"], "false");
  assert.equal(page.calls.at(-1).path, "/api/trackpad/stop");
});

test("a pointer-only or older PC session leaves modifiers disabled", async () => {
  const page = loadTrackpad(); await page.start();
  assert.equal(page["trackpad-key-shift"].disabled, true);
  page["trackpad-key-shift"].dispatch("click");
  assert.equal(page.events().length, 0);
});
