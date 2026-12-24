"use strict";

// The picture of the PC screen. Updates and input are encrypted here, because
// the default connection uses plain HTTP.
const screenCipher = (() => {
  const context = "StatHop screen view v1\n", continues = "StatHop screen resume v1\n";
  const encode = bytes => {
    let text = "";
    for (let i = 0; i < bytes.length; i += 4096) text += String.fromCharCode(...bytes.subarray(i, i + 4096));
    return btoa(text);
  };
  const encodeURL = bytes => encode(bytes).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
  const decodeURL = text => Uint8Array.from(atob(text.replace(/-/g, "+").replace(/_/g, "/")), c => c.charCodeAt(0));

  function nonce(direction, number) {
    const bytes = new Uint8Array(24);
    bytes[0] = direction;
    new DataView(bytes.buffer).setUint32(20, number);
    return bytes;
  }

  return {
    // before is an earlier view whose connection was lost. Its key proves that
    // this is the same phone, so the PC does not ask again.
    request(sign, before) {
      const pair = nacl.box.keyPair();
      const id = encodeURL(crypto.getRandomValues(new Uint8Array(16))), key = encodeURL(pair.publicKey);
      const body = { id, key };
      const signature = sign(context + id + "\n" + key);
      if (signature) body.signature = signature;
      if (before) {
        const text = new TextEncoder().encode(continues + id + "\n" + key), message = new Uint8Array(32 + text.length);
        message.set(before.key);
        message.set(text, 32);
        body.resume = before.id;
        body.proof = encodeURL(nacl.hash(message));
      }
      return { id, body, secret: pair.secretKey };
    },
    agree(secret, publicKey) {
      return nacl.box.before(decodeURL(publicKey), secret);
    },
    seal(key, number, value) {
      return encode(nacl.secretbox(new TextEncoder().encode(JSON.stringify(value)), nonce(1, number), key));
    },
    // open returns nothing for a damaged or repeated update.
    open(key, after, buffer) {
      const bytes = new Uint8Array(buffer);
      if (bytes.length < 28) return;
      const view = new DataView(buffer);
      const number = view.getUint32(4);
      if (view.getUint32(0) !== 0 || number <= after) return;
      const message = nacl.secretbox.open(bytes.subarray(8), nonce(2, number), key);
      if (!message) return;
      const size = new DataView(message.buffer, message.byteOffset).getUint32(0);
      const header = JSON.parse(new TextDecoder().decode(message.subarray(4, 4 + size)));
      let at = 4 + size;
      const patches = (header.patches || []).map(([x, y, width, height, length]) => {
        const picture = message.subarray(at, at + length);
        at += length;
        return { x, y, width, height, picture };
      });
      return { ...header, patches };
    },
  };
})();

// Two invisible characters stay in front of the typed text. Deleting one of
// them tells that Backspace was pressed in an empty field.
const screenTypingStart = "\u200b\u200b";

// What to press on the PC so that its text follows the field. This also covers
// keyboards that rewrite a word while composing it, such as Vietnamese ones.
function screenTyping(before, after) {
  const from = [...before.normalize("NFC")], to = [...after.normalize("NFC")];
  let same = 0;
  while (same < from.length && same < to.length && from[same] === to[same]) same++;
  const removed = from.slice(same);
  const start = removed.filter(letter => letter === "\u200b").length;
  return {
    backspaces: removed.length - start + (start ? 1 : 0),
    text: to.slice(same).filter(letter => letter !== "\u200b").join(""),
  };
}

function phoneScreen({ language, token, unauthorized, sign, input }) {
  const node = name => document.querySelector("#screen-" + name);
  const root = document.documentElement;
  const view = node("view"), stage = node("stage"), canvas = node("canvas"), cursor = node("cursor"), pad = node("pad");
  const field = node("field"), ring = node("ring"), map = node("map"), mapView = node("map-view"), tip = node("tip");
  const word = (vi, en) => language.english ? en : vi;
  const context = canvas.getContext?.("2d");
  const historyKey = "stathopScreen", directKey = "stathop-screen-direct", modeKey = "stathop-screen-mode";
  const picture = { width: 0, height: 0, screen: 0, screens: 1 };

  // closed: another page is shown. page: ready to start. ended: explains why.
  let state = "closed"; // closed, page, asking, live or ended
  let reason = "", computer = "", available = "";
  let session, generation = 0;
  // lost: the connection is gone, and the last picture stays while the phone tries again.
  let control = false, blocked = false, waiting = false, lost = false;
  let mode = saved(modeKey) === "pad" ? "pad" : "touch", more = false, rightNext = false, typing = false;
  let zoom = 1, offsetX = 0, offsetY = 0, scale = 1;
  let pointer = { x: 0, y: 0, moved: 0 };
  const modifiers = new Set();
  const usable = () => state === "live" && !blocked && !lost;

  function saved(key) {
    try { return localStorage.getItem(key) || ""; } catch { return ""; }
  }
  function save(key, value) {
    try { value ? localStorage.setItem(key, value) : localStorage.removeItem(key); } catch { /* It only applies to this visit. */ }
  }

  // Connection.

  async function post(path, body, controller, timeout) {
    const timer = setTimeout(() => controller.abort(), timeout);
    try {
      const response = await fetch("/api/screen/" + path, {
        method: "POST", body: JSON.stringify(body), cache: "no-store", credentials: "omit", signal: controller.signal,
        headers: { Authorization: "Bearer " + token(), "Content-Type": "application/json" },
      });
      if (response.status === 200 && response.headers.get("Content-Type") === "application/octet-stream") {
        const started = performance.now(), buffer = await response.arrayBuffer();
        return { status: 200, buffer, took: Math.round(performance.now() - started) };
      }
      return { status: response.status, data: await response.json() };
    } finally {
      clearTimeout(timer);
    }
  }

  const pause = time => new Promise(resolve => setTimeout(resolve, time));

  function finish(why) {
    if (state === "closed") return;
    leave();
    state = "ended";
    reason = why;
    render();
  }

  // refused handles the answers that end a view. It returns true for them.
  function refused({ status, data }) {
    if (status === 200) return false;
    if (status === 401) {
      show(false);
      unauthorized();
      return true;
    }
    finish(data?.result || data?.error || "failed");
    return true;
  }

  async function start() {
    const run = ++generation;
    session?.controller.abort();
    session?.poll?.abort();
    const { id, body, secret } = screenCipher.request(sign);
    const current = session = { id, controller: new AbortController(), sequence: 1, queue: [], sending: false, damaged: 0 };
    state = "asking";
    lastSeen = Date.now();
    picture.width = picture.height = picture.screen = 0;
    picture.screens = 1;
    waiting = blocked = control = lost = false;
    zoom = 1;
    offsetX = offsetY = 0;
    rightNext = false;
    render();
    try {
      let answer = await post("start", body, current.controller, 8000);
      if (run !== generation || refused(answer)) return;
      current.key = screenCipher.agree(secret, answer.data.key);
      save(directKey, answer.data.result === "active" ? "yes" : "");
      while (answer.data.result === "pending") {
        waiting = true;
        render();
        answer = await post("pictures", { id, wait: true }, current.controller, 15000);
        if (run !== generation || refused(answer)) return;
      }
      if (answer.data.result !== "active") {
        finish(answer.data.result);
        return;
      }
      control = answer.data.control === true;
      state = "live";
      if (history.state?.[historyKey] !== true) history.pushState({ ...history.state, [historyKey]: true }, "");
      render();
      await receive(run, current);
    } catch {
      if (run === generation) finish("connection");
    }
  }

  // While the page is hidden, phones stop its timers and its connections.
  function visible() {
    if (!document.hidden) return Promise.resolve();
    return new Promise(resolve => document.addEventListener("visibilitychange", function shown() {
      if (document.hidden) return;
      document.removeEventListener("visibilitychange", shown);
      resolve();
    }));
  }

  function setLost(next) {
    if (lost === next) return;
    lost = next;
    if (lost) {
      stopTyping();
      release();
      clearTimeout(tipTimer);
      tip.textContent = word("Mất kết nối. Đang nối lại…", "Connection lost. Reconnecting…");
    }
    tip.hidden = !lost;
    render();
  }

  // How long to try while someone is looking. The PC allows two minutes.
  const tryTime = 60000;

  // resume continues a view that the PC ended because the phone was silent.
  async function resume(run, old) {
    const { id, body, secret } = screenCipher.request(sign, old);
    let until = Date.now() + tryTime;
    while (run === generation) {
      if (document.hidden) {
        await visible();
        until = Date.now() + tryTime;
      }
      const controller = new AbortController();
      let answer;
      try {
        answer = await post("start", body, controller, 5000);
      } catch (error) {
        if (Date.now() > until) throw error;
        await pause(1000);
        continue;
      }
      if (run !== generation || refused(answer)) return;
      if (answer.data.result !== "active") {
        finish(answer.data.result);
        return;
      }
      control = answer.data.control === true;
      return session = { id, controller, key: screenCipher.agree(secret, answer.data.key), sequence: 1, queue: [], sending: false, damaged: 0 };
    }
  }

  async function receive(run, current) {
    let after = 0, number = 0, took = 0, failing = 0, resumed = false;
    let drawing = Promise.resolve(true);
    while (run === generation) {
      let answer;
      const poll = current.poll = new AbortController();
      poll.screen = picture.screen;
      try {
        if (!current.broken) answer = await post("pictures", { id: current.id, after, screen: picture.screen, took }, poll, 14000);
      } catch (error) {
        if (run !== generation) return;
        after = took = 0;
        // The other screen was chosen while this request waited for a change.
        if (poll.screen !== picture.screen) continue;
        const now = Date.now();
        failing ||= now;
        if (document.hidden) {
          await visible();
          failing = Date.now();
        } else if (now - failing > tryTime) throw error;
        else if (now - failing > 1200) setLost(true);
        // Short gaps are normal on Wi-Fi. The PC keeps the view for a while.
        await pause(300);
        continue;
      }
      if (run !== generation) return;
      if (!answer || answer.status === 409 && ["gone", "inactive"].includes(answer.data?.result)) {
        setLost(true);
        if (resumed) await pause(1000); // The last try brought no picture.
        const next = await resume(run, current);
        if (!next) return;
        resumed = true;
        current = next;
        after = number = took = failing = 0;
        continue;
      }
      if (answer.buffer === undefined) {
        if (refused(answer)) return;
        continue;
      }
      failing = 0;
      resumed = false;
      setLost(false);
      const update = screenCipher.open(current.key, number, answer.buffer);
      if (!update) {
        after = 0;
        if (++current.damaged > 3) throw new Error("Damaged update");
        continue;
      }
      current.damaged = 0;
      after = number = update.n;
      took = answer.took;
      // Ask for the next picture while this one is being decoded, but never
      // get more than one ahead of what the phone can draw.
      if (!await drawing) after = 0;
      if (run !== generation) return;
      drawing = draw(update, run).catch(() => false);
    }
  }

  async function decode({ picture: bytes }) {
    const blob = new Blob([bytes], { type: "image/jpeg" });
    if (window.createImageBitmap) return window.createImageBitmap(blob);
    const image = new Image(), url = URL.createObjectURL(blob);
    try {
      image.src = url;
      await image.decode();
      return image;
    } finally {
      URL.revokeObjectURL(url);
    }
  }

  async function draw(update, run) {
    const images = await Promise.all(update.patches.map(decode));
    if (run !== generation) return true;
    const other = picture.screens !== update.screens;
    picture.screens = update.screens || 1;
    // The PC answers with a screen that exists, for example after one was unplugged.
    if (picture.screen >= picture.screens) picture.screen = update.screen;
    if (Boolean(update.blocked) !== blocked) {
      blocked = Boolean(update.blocked);
      render();
    }
    if (!update.blocked && (update.w !== picture.width || update.h !== picture.height)) {
      if (picture.width) {
        // A lower resolution must not move what the person is looking at.
        pointer.x *= update.w / picture.width;
        pointer.y *= update.h / picture.height;
        offsetX *= update.w / picture.width;
        offsetY *= update.h / picture.height;
      }
      canvas.width = picture.width = update.w;
      canvas.height = picture.height = update.h;
      stage.style.setProperty("--screen-ratio", update.w + " / " + update.h);
    }
    if (update.screen !== picture.screen) return false; // The other screen was chosen meanwhile.
    images.forEach((image, index) => {
      context.drawImage(image, update.patches[index].x, update.patches[index].y);
      image.close?.();
    });
    if (Date.now() - pointer.moved > 500) {
      pointer.shown = Boolean(update.cursor);
      if (update.cursor) [pointer.x, pointer.y] = update.cursor;
    }
    if (other) renderTools();
    place();
    return true;
  }

  // Input. One request at a time keeps clicks and letters in order.

  function send(...events) {
    if (state !== "live" || !session || lost) return;
    for (const event of events) {
      const last = session.queue[session.queue.length - 1];
      if (last && last.kind === event.kind && (event.kind === "point" || event.kind === "scroll" && last.at === event.at)) {
        if (event.kind === "point") Object.assign(last, event);
        else {
          last.dx = Math.max(-4000, Math.min(4000, (last.dx || 0) + (event.dx || 0)));
          last.dy = Math.max(-4000, Math.min(4000, (last.dy || 0) + (event.dy || 0)));
        }
        continue;
      }
      session.queue.push(event);
    }
    void flush(session);
  }

  async function flush(current) {
    if (current.sending) return;
    current.sending = true;
    try {
      while (current.queue.length && current === session) {
        const events = current.queue.splice(0, 20);
        const body = { id: current.id, sequence: current.sequence, box: screenCipher.seal(current.key, current.sequence, events) };
        let answer;
        for (let attempt = 0; !answer; attempt++) {
          try {
            answer = await post("input", body, new AbortController(), 5000);
          } catch (error) {
            // The PC recognizes a repeated number and does not act twice.
            if (attempt === 2 || current !== session) throw error;
            await pause(250);
          }
        }
        if (current !== session) return;
        if (answer.status === 409 && ["gone", "inactive"].includes(answer.data?.result)) throw new Error("The view ended");
        if (refused(answer)) return;
        current.sequence = answer.data.next || current.sequence + 1;
        report(answer.data.result);
      }
    } catch {
      // Taps from before a gap must not arrive later. A new connection starts.
      current.queue.length = 0;
      current.broken = true;
      if (current === session) current.poll?.abort();
    } finally {
      current.sending = false;
    }
  }

  function report(result) {
    if (result === "sent") return;
    if (result === "elevated") showTip(word("Cửa sổ này chạy quyền quản trị nên không nhận thao tác từ điện thoại", "This window runs as administrator and ignores the phone"), 4000);
    else if (result === "blocked") showTip(word("Windows không nhận thao tác ở đây", "Windows does not accept input here"));
    else if (result === "permission_denied") showTip(word("Máy tính chưa cho phép thao tác này", "The PC does not allow this"));
    else if (result === "view_only") showTip(word("Máy tính chỉ cho xem", "The PC allows viewing only"));
  }

  const position = (x, y) => ({
    at: true,
    x: Math.round(Math.max(0, Math.min(1, x / Math.max(1, picture.width - 1))) * 65535),
    y: Math.round(Math.max(0, Math.min(1, y / Math.max(1, picture.height - 1))) * 65535),
  });

  let lastSeen = 0;
  function stillHere() {
    if (Date.now() - lastSeen < 20000) return;
    lastSeen = Date.now();
    send({ kind: "touch" });
  }

  // Picture position. Offsets are the picture point in the top left corner.

  function area() {
    return { width: stage.clientWidth || 1, height: stage.clientHeight || 1 };
  }

  function place() {
    if (!picture.width) return;
    const { width, height } = area();
    const fit = Math.min(width / picture.width, height / picture.height);
    // Typing needs readable text even when the keyboard leaves little room.
    scale = Math.max(fit * zoom, typing ? width / picture.width / .6 : 0);
    const shownWidth = width / scale, shownHeight = height / scale;
    const limit = (offset, shown, size) => shown >= size ? (size - shown) / 2 : Math.max(0, Math.min(size - shown, offset));
    offsetX = limit(offsetX, shownWidth, picture.width);
    offsetY = limit(offsetY, shownHeight, picture.height);
    canvas.style.transform = `scale(${scale}) translate(${-offsetX}px, ${-offsetY}px)`;
    cursor.hidden = state !== "live" || blocked || pointer.shown === false && mode === "touch" && !pad.contains?.(document.activeElement);
    cursor.style.transform = `translate(${(pointer.x - offsetX) * scale}px, ${(pointer.y - offsetY) * scale}px)`;
    const zoomed = shownWidth < picture.width * .98 || shownHeight < picture.height * .98;
    map.hidden = !zoomed || typing || state !== "live" || blocked;
    map.style.aspectRatio = picture.width + " / " + picture.height;
    mapView.style.left = 100 * Math.max(0, offsetX) / picture.width + "%";
    mapView.style.top = 100 * Math.max(0, offsetY) / picture.height + "%";
    mapView.style.width = 100 * Math.min(1, shownWidth / picture.width) + "%";
    mapView.style.height = 100 * Math.min(1, shownHeight / picture.height) + "%";
  }

  // Keep the pointer, or the place of the last tap, in view.
  function follow(margin = .12) {
    const { width, height } = area();
    const shownWidth = width / scale, shownHeight = height / scale;
    const near = (offset, shown, at) => at < offset + shown * margin ? at - shown * margin :
      at > offset + shown * (1 - margin) ? at - shown * (1 - margin) : offset;
    offsetX = near(offsetX, shownWidth, pointer.x);
    offsetY = near(offsetY, shownHeight, pointer.y);
    place();
  }

  function zoomAt(next, x, y) {
    const { width, height } = area();
    const fit = Math.min(width / picture.width, height / picture.height);
    const pictureX = offsetX + x / scale, pictureY = offsetY + y / scale;
    zoom = Math.max(1, Math.min(6, next));
    offsetX = pictureX - x / (fit * zoom);
    offsetY = pictureY - y / (fit * zoom);
    place();
    renderTools();
  }

  function movePointer(dx, dy) {
    pointer.x = Math.max(0, Math.min(picture.width - 1, pointer.x + dx));
    pointer.y = Math.max(0, Math.min(picture.height - 1, pointer.y + dy));
    pointer.moved = Date.now();
    pointer.shown = true;
    follow();
  }

  let tipTimer, ringTimer;
  function showTip(text, time = 1800) {
    if (lost) return; // The message about the connection stays.
    clearTimeout(tipTimer);
    tip.textContent = text;
    tip.hidden = !text;
    if (text) tipTimer = setTimeout(() => { tip.hidden = true; }, time);
  }

  function showRing() {
    clearTimeout(ringTimer);
    ring.hidden = false;
    ring.style.transform = `translate(${(pointer.x - offsetX) * scale}px, ${(pointer.y - offsetY) * scale}px)`;
    ringTimer = setTimeout(() => { ring.hidden = true; }, 500);
  }

  function click(button) {
    if (!control) { stillHere(); report("view_only"); return; }
    if (rightNext) {
      button = "right";
      rightNext = false;
      renderTools();
    }
    pointer.moved = Date.now();
    pointer.shown = true;
    send({ kind: "click", button, ...position(pointer.x, pointer.y) });
    place();
    showRing();
    if (button === "right") navigator.vibrate?.(12);
  }

  // Gestures. A surface is the picture itself or the pad below it.
  //   Touch: tap clicks there, holding right-clicks, dragging scrolls or, when
  //   zoomed in, moves the picture. Tapping and dragging again drags on the PC.
  //   Pad: dragging moves the pointer from wherever it is.
  function surface(target, direct) {
    const points = new Map();
    let gesture, holdTimer, lastTap = { time: 0 }, dragging = false;

    const local = event => {
      const box = stage.getBoundingClientRect();
      return { x: event.clientX - box.left, y: event.clientY - box.top };
    };
    const relative = () => !direct() || mode === "pad";
    const middle = () => {
      const list = [...points.values()];
      return { x: list.reduce((sum, p) => sum + p.x, 0) / list.length, y: list.reduce((sum, p) => sum + p.y, 0) / list.length,
        spread: list.length < 2 ? 0 : Math.hypot(list[0].x - list[1].x, list[0].y - list[1].y) };
    };
    const aim = point => {
      pointer.x = Math.max(0, Math.min(picture.width - 1, offsetX + point.x / scale));
      pointer.y = Math.max(0, Math.min(picture.height - 1, offsetY + point.y / scale));
      pointer.moved = Date.now();
    };
    function letGo() {
      if (!dragging) return;
      dragging = false;
      send({ kind: "up", button: "left" });
    }

    target.addEventListener("pointerdown", event => {
      if (!usable() || event.button > 0) return;
      event.preventDefault();
      try { target.setPointerCapture(event.pointerId); } catch { /* The gesture still ends with pointerup. */ }
      points.set(event.pointerId, local(event));
      clearTimeout(holdTimer);
      const now = Date.now(), at = middle();
      if (points.size === 1) {
        const again = now - lastTap.time < 350 && Math.hypot(at.x - lastTap.x, at.y - lastTap.y) < 28;
        gesture = { start: now, from: at, last: at, fingers: 1, moved: false, again, kind: "" };
        holdTimer = setTimeout(() => {
          if (!gesture || gesture.moved || gesture.fingers > 1 || again) return;
          gesture.kind = "held";
          if (!relative()) aim(gesture.from);
          else if (control) {
            // On the pad, holding still starts a drag, like on the trackpad page.
            dragging = true;
            send({ kind: "down", button: "left", ...position(pointer.x, pointer.y) });
            navigator.vibrate?.(12);
            return;
          }
          click("right");
        }, 480);
      } else if (gesture) {
        letGo();
        gesture = { ...gesture, fingers: Math.max(gesture.fingers, points.size), last: at, from: at, zoom, kind: gesture.kind === "held" ? "held" : "" };
      }
    });

    target.addEventListener("pointermove", event => {
      if (!points.has(event.pointerId) || !gesture) return;
      event.preventDefault();
      points.set(event.pointerId, local(event));
      const at = middle(), dx = at.x - gesture.last.x, dy = at.y - gesture.last.y;
      if (!gesture.moved && Math.hypot(at.x - gesture.from.x, at.y - gesture.from.y) < 8 && Math.abs(at.spread - gesture.from.spread) < 12) return;
      if (!gesture.moved) {
        gesture.moved = true;
        clearTimeout(holdTimer);
      }
      gesture.last = at;
      stillHere();
      if (gesture.fingers === 2 && points.size === 2) {
        if (!gesture.kind) gesture.kind = Math.abs(at.spread - gesture.from.spread) > Math.hypot(at.x - gesture.from.x, at.y - gesture.from.y) ? "zoom" : "scroll";
        if (gesture.kind === "zoom") {
          offsetX -= dx / scale;
          offsetY -= dy / scale;
          zoomAt(gesture.zoom * at.spread / Math.max(20, gesture.from.spread), at.x, at.y);
        } else if (gesture.kind === "scroll") scroll(dx, dy);
        return;
      }
      if (gesture.fingers !== 1 || gesture.kind === "held" && !dragging) return;
      if (relative()) {
        if (gesture.again && !dragging && control) {
          dragging = true;
          send({ kind: "down", button: "left", ...position(pointer.x, pointer.y) });
        }
        movePointer(dx * 1.5 / Math.max(scale, .25), dy * 1.5 / Math.max(scale, .25));
        if (control) send({ kind: "point", ...position(pointer.x, pointer.y) });
        return;
      }
      if (gesture.again && control) {
        if (!dragging) {
          aim(gesture.from);
          dragging = true;
          send({ kind: "down", button: "left", ...position(pointer.x, pointer.y) });
        }
        aim(at);
        pointer.shown = true;
        place();
        send({ kind: "point", ...position(pointer.x, pointer.y) });
        return;
      }
      if (map.hidden === false) {
        offsetX -= dx / scale;
        offsetY -= dy / scale;
        place();
      } else {
        if (!gesture.kind) { gesture.kind = "scroll"; aim(gesture.from); }
        scroll(dx, dy);
      }
    });

    let restX = 0, restY = 0;
    function scroll(dx, dy) {
      if (!control) return;
      restX -= dx * 2.4;
      restY += dy * 2.4;
      const x = Math.trunc(restX), y = Math.trunc(restY);
      restX -= x;
      restY -= y;
      if (x || y) send({ kind: "scroll", dx: x, dy: y, ...position(pointer.x, pointer.y) });
    }

    function up(event, cancelled) {
      if (!points.delete(event.pointerId) || !gesture || points.size) return;
      clearTimeout(holdTimer);
      const done = gesture, now = Date.now();
      gesture = undefined;
      if (dragging) { letGo(); return; }
      if (cancelled || done.moved || done.kind === "held" || now - done.start > 480) return;
      stillHere();
      if (done.fingers === 2) { if (relative()) click("right"); return; }
      if (done.fingers > 2) return;
      if (!relative() && !done.again) aim(done.from);
      // The second tap of a double tap stays exactly where the first one was,
      // because Windows does not accept a double-click that moved.
      lastTap = done.again ? { time: 0 } : { time: now, x: done.from.x, y: done.from.y };
      click("left");
    }
    target.addEventListener("pointerup", event => up(event, false));
    for (const type of ["pointercancel", "lostpointercapture"]) target.addEventListener(type, event => up(event, true));
    target.addEventListener("contextmenu", event => event.preventDefault());
    return () => { points.clear(); gesture = undefined; clearTimeout(holdTimer); dragging = false; };
  }
  const releases = [surface(stage, () => true), surface(pad, () => false)];
  function release() { for (const reset of releases) reset(); }

  // Keyboard.

  let shadow = screenTypingStart;
  function resetField() { field.value = shadow = screenTypingStart; }

  function startTyping() {
    if (!control || !input()) { report(control ? "permission_denied" : "view_only"); return; }
    typing = true;
    more = false;
    resetField();
    // Keep this synchronous, or phones do not open their keyboard.
    field.focus();
    render();
    follow(.3);
  }

  function stopTyping() {
    if (!typing) return;
    typing = false;
    modifiers.clear();
    field.blur();
    render();
  }

  function press(key, mods = [...modifiers]) {
    send(mods.length ? { kind: "key", key, mods } : { kind: "key", key });
    if (modifiers.size) { modifiers.clear(); renderKeys(); }
  }

  field.addEventListener("input", event => {
    if (!typing) return;
    const change = screenTyping(shadow, field.value);
    shadow = field.value;
    for (let i = 0; i < Math.min(change.backspaces, 200); i++) send({ kind: "key", key: "backspace" });
    const letter = change.text.toLowerCase();
    if (modifiers.size && /^[a-z0-9]$/.test(letter)) press(letter);
    else {
      const letters = [...change.text];
      for (let i = 0; i < letters.length; i += 200) send({ kind: "text", text: letters.slice(i, i + 200).join("") });
      if (letters.length && modifiers.size) { modifiers.clear(); renderKeys(); }
    }
    // Changing the field while the keyboard composes a word would confuse it.
    if (!event.isComposing && (field.value.length > 80 || !field.value.startsWith(screenTypingStart))) resetField();
  });
  field.addEventListener("compositionend", () => {
    if (!field.value.startsWith(screenTypingStart)) resetField();
  });
  field.addEventListener("keydown", event => {
    if (event.isComposing) return;
    // Keyboards that are connected to the phone have these keys as well.
    const held = [event.ctrlKey && "ctrl", event.altKey && "alt", event.shiftKey && "shift", event.metaKey && "win"].filter(Boolean);
    let key = { Enter: "enter", Tab: "tab", Escape: "esc", ArrowLeft: "left", ArrowRight: "right", ArrowUp: "up", ArrowDown: "down",
      Delete: "delete", Home: "home", End: "end", PageUp: "pageup", PageDown: "pagedown" }[event.key];
    if (/^F([1-9]|1[0-2])$/.test(event.key)) key = event.key.toLowerCase();
    if (!key && (event.ctrlKey !== event.altKey || event.metaKey) && /^[a-z0-9]$/i.test(event.key)) key = event.key.toLowerCase();
    if (!key) return;
    event.preventDefault();
    resetField();
    press(key, [...new Set([...modifiers, ...held])]);
  });
  field.addEventListener("blur", stopTyping);

  const keyNames = { esc: ["Esc", "Esc"], tab: ["Tab", "Tab"], left: ["Mũi tên trái", "Left arrow"], up: ["Mũi tên lên", "Up arrow"],
    down: ["Mũi tên xuống", "Down arrow"], right: ["Mũi tên phải", "Right arrow"], delete: ["Xóa", "Delete"], copy: ["Sao chép", "Copy"], paste: ["Dán", "Paste"] };
  const keyButtons = [...["esc", "tab", "left", "up", "down", "right", "delete", "copy", "paste"].map(name => [name, node("key-" + name)])];
  const comboNames = { "alt+tab": ["Đổi cửa sổ", "Switch window"], "win+d": ["Hiện desktop", "Show desktop"], "ctrl+z": ["Hoàn tác", "Undo"],
    "ctrl+a": ["Chọn hết", "Select all"], "ctrl+s": ["Lưu", "Save"], "alt+f4": ["Đóng cửa sổ", "Close window"] };
  // The second page of keys. The name of each button is what it presses.
  const moreButtons = [...node("more").querySelectorAll("button[data-keys]")];
  for (const button of moreButtons) button.addEventListener("click", () => {
    const keys = button.dataset.keys.split("+"), key = keys.pop();
    resetField();
    press(key, keys.length ? keys : undefined);
  });
  node("key-more").addEventListener("click", () => { more = !more; render(); });
  node("key-back").addEventListener("click", () => { more = !more; render(); });
  const modifierButtons = ["ctrl", "alt", "shift", "win"].map(name => [name, node("mod-" + name)]);
  for (const [name, button] of keyButtons) button.addEventListener("click", () => {
    resetField();
    if (name === "copy" || name === "paste") press(name === "copy" ? "c" : "v", ["ctrl"]);
    else press(name);
  });
  for (const [name, button] of modifierButtons) button.addEventListener("click", () => {
    if (name === "win" && modifiers.has("win") && modifiers.size === 1) press("win", []);
    else if (modifiers.has(name)) modifiers.delete(name);
    else modifiers.add(name);
    renderKeys();
  });
  // A tap on these buttons must not take the focus and close the keyboard.
  node("keys").addEventListener("pointerdown", event => event.preventDefault());

  // Page.

  function reasonText() {
    const at = computer || "PC";
    switch (reason) {
      case "off": return [word("Xem màn hình đang tắt", "Screen viewing is off"),
        word(`Trên ${at}, mở StatHop → Điều khiển từ xa và bật Xem màn hình.`, `On ${at}, open StatHop → Remote control and switch on View screen.`)];
      case "denied": return [word("Máy tính đã từ chối", "The PC refused"), word("Bạn có thể hỏi lại nếu bấm nhầm.", "You can ask again if that was a mistake.")];
      case "expired": return [word("Không ai trả lời trên máy tính", "Nobody answered on the PC"), word("Hãy đến gần máy tính, rồi hỏi lại và bấm Cho phép.", "Go to the PC, ask again and choose Allow.")];
      case "idle": return [word("Đã dừng vì không có thao tác", "Stopped because nobody touched it"), word("Bạn đổi thời gian này trong Điều khiển từ xa trên máy tính.", "Change this time under Remote control on the PC.")];
      case "stopped": case "control_paused": return [word("Máy tính đã dừng xem", "The PC stopped the view"), ""];
      case "busy": return [word("Điện thoại khác đang xem", "Another phone is viewing"), word("Mỗi lúc chỉ một điện thoại xem được màn hình.", "Only one phone can view the screen at a time.")];
      case "invalid_proof": return [word("Cần ghép đôi lại", "Pair this phone again"), word("Máy tính không xác nhận được điện thoại này. Hãy quét mã QR mới.", "The PC could not verify this phone. Scan a new QR code.")];
      case "permission_denied": return [word("Máy tính chưa cấp quyền chuột", "The PC does not allow pointer control"), word("Cấp quyền cho điện thoại này trong mục Thiết bị trên máy tính.", "Allow it for this phone under Devices on the PC.")];
      case "lan_required": return [word("Hãy dùng cùng Wi-Fi với máy tính", "Use the same Wi-Fi as the PC"), ""];
      case "failed": return [word("Máy tính không gửi được hình", "The PC could not send the picture"), ""];
      default: return [word("Mất kết nối với máy tính", "Lost the connection to the PC"), word("Kiểm tra Wi-Fi rồi xem lại.", "Check the Wi-Fi and view again.")];
    }
  }

  function renderTools() {
    const live = usable();
    const pressed = { keyboard: typing, right: rightNext, zoom: zoom > 1.02 };
    const labels = {
      keyboard: word("Bàn phím", "Keyboard"), right: word("Chuột phải", "Right click"),
      zoom: zoom > 1.02 ? word("Phóng ", "Zoom ") + (Math.round(zoom * 10) / 10).toLocaleString(language.english ? "en" : "vi") + "×" : word("Phóng to", "Zoom in"),
      monitor: word("Màn hình ", "Screen ") + (picture.screen + 1),
    };
    for (const name of ["keyboard", "right", "zoom", "monitor"]) {
      const button = node("tool-" + name);
      button.querySelector("span").textContent = labels[name];
      if (name in pressed) button.setAttribute("aria-pressed", String(pressed[name]));
      button.disabled = !live || (name === "keyboard" || name === "right") && !control || name === "monitor" && picture.screens < 2;
    }
    for (const name of ["touch", "pad"]) {
      const button = node("mode-" + name);
      button.textContent = name === "touch" ? word("Chạm", "Touch") : "Trackpad";
      button.setAttribute("aria-pressed", String(mode === name));
      button.disabled = !live || !control;
    }
    for (const [name, vi, en] of [["left", "Click trái", "Left click"], ["second", "Click phải", "Right click"]]) {
      node("click-" + name).textContent = word(vi, en);
      node("click-" + name).disabled = !live || !control;
    }
  }

  function renderKeys() {
    for (const [name, button] of keyButtons) button.setAttribute("aria-label", word(...keyNames[name]));
    node("key-copy").textContent = word("Chép", "Copy");
    node("key-paste").textContent = word("Dán", "Paste");
    for (const [name, button] of modifierButtons) button.setAttribute("aria-pressed", String(modifiers.has(name)));
    for (const name of ["keys-done", "more-done"]) node(name).textContent = word("Xong", "Done");
    node("key-more").textContent = word("Thêm", "More");
    node("key-more").setAttribute("aria-label", word("Phím F1 đến F12 và tổ hợp phím", "F1 to F12 and shortcuts"));
    node("key-back").textContent = word("Quay lại", "Back");
    node("keys-main").hidden = more;
    node("more").hidden = !more;
    for (const button of moreButtons) {
      const names = comboNames[button.dataset.keys];
      if (names) button.querySelector("small").textContent = word(...names);
    }
    node("keys").setAttribute("aria-label", word("Phím máy tính", "PC keys"));
    field.setAttribute("aria-label", word("Gõ vào máy tính", "Type on the PC"));
  }

  function render() {
    view.hidden = state === "closed";
    if (state === "closed") {
      delete root.dataset.screenView;
      return;
    }
    // Only a running view covers the whole page. Otherwise the tabs stay.
    root.dataset.screenView = state !== "live" ? "page" : typing ? "typing" : "open";
    const live = usable(), at = computer || "PC";
    view.dataset.state = live ? "live" : state !== "live" ? state : blocked ? "blocked" : "lost";
    view.setAttribute("aria-label", word("Màn hình ", "Screen of ") + at);
    node("name").textContent = at;
    node("status").textContent = live ? control ? word("Đang xem", "Viewing") : word("Chỉ xem", "View only") : lost ? word("Đang nối lại", "Reconnecting") : word("Tạm dừng", "Paused");
    node("detail").textContent = live ? word("Đã mã hóa", "Encrypted") : "";
    node("stop").textContent = word("Dừng xem", "Stop viewing");
    node("pad-help").textContent = word("1 ngón để di chuyển, chạm để bấm. 2 ngón để cuộn, chạm 2 ngón để bấm chuột phải.",
      "Move with one finger, tap to click. Scroll with two fingers, tap with two to right-click.");
    pad.setAttribute("aria-label", "Trackpad");
    stage.setAttribute("aria-label", word("Hình màn hình máy tính", "Picture of the PC screen"));
    node("cover").hidden = live || state === "live" && !blocked;
    let title = "", text = "", action = "";
    if (state === "page" && available !== "on") reason = available === "off" ? "off" : "permission_denied";
    if (state === "page" && available === "on") {
      title = word(`Xem màn hình ${at}`, `View the screen of ${at}`);
      text = word("Máy tính sẽ hỏi trước khi cho điện thoại này xem.", "The PC asks before this phone can view it.");
      action = word("Bắt đầu xem", "Start viewing");
    } else if (state === "asking") {
      title = waiting ? word("Bấm Cho phép trên máy tính", "Choose Allow on the PC") : word("Đang kết nối…", "Connecting…");
      if (waiting) text = word(`${at} đang hỏi có cho điện thoại này xem màn hình không. Yêu cầu tự hết hạn sau 30 giây.`,
        `${at} asks whether this phone may view the screen. The request ends after 30 seconds.`);
      action = word("Hủy", "Cancel");
    } else if (state === "live") {
      title = word("Windows đang che phần này", "Windows hides this part");
      text = word("Máy tính đang khóa hoặc đang hỏi quyền quản trị. Hãy xử lý trên máy tính. Hình sẽ tự hiện lại khi xong.",
        "The PC is locked or asks for administrator rights. Continue on the PC. The picture returns by itself.");
    } else {
      [title, text] = reasonText();
      if (reason === "denied" || reason === "expired") action = word("Hỏi lại", "Ask again");
      else if (reason !== "off" && reason !== "invalid_proof" && reason !== "permission_denied") action = word("Xem lại", "View again");
    }
    node("title").textContent = title;
    node("text").textContent = text;
    node("again").textContent = action;
    node("again").hidden = !action;
    node("guide").textContent = state === "page" && action ? word("Chạm để bấm · Giữ để bấm chuột phải · Kéo để cuộn · Chụm hai ngón để phóng to",
      "Tap to click · Hold to right-click · Drag to scroll · Pinch to zoom") : "";
    node("full").hidden = !canFill();
    node("full").setAttribute("aria-label", word("Toàn màn hình", "Fullscreen"));
    renderTools();
    renderKeys();
    place();
  }

  // Android hides its address bar on request, which leaves more room sideways.
  // Turning the phone upright ends it.
  function canFill() {
    return state === "live" && document.fullscreenEnabled === true && typeof root.requestFullscreen === "function" &&
      !document.fullscreenElement && root.dataset.modeRail === "side";
  }
  node("full").addEventListener("click", () => root.requestFullscreen({ navigationUI: "hide" }).catch(() => {}));
  document.addEventListener("fullscreenchange", render);

  // A phone that needs no question on the PC starts as soon as the page opens.
  // The others wait for a tap, so that a wrong tap shows nothing on the PC.
  const startsDirectly = () => saved(directKey) === "yes";

  // leave ends the connection of the current view without telling the PC.
  function leave() {
    const current = session;
    generation++;
    session = undefined;
    if (lost) tip.hidden = true;
    lost = false;
    current?.controller.abort();
    current?.poll?.abort();
    stopTyping();
    release();
    if (history.state?.[historyKey]) history.back();
    return current;
  }

  function stop() {
    const current = leave();
    if (current) void post("stop", { id: current.id }, new AbortController(), 4000).catch(() => {});
    state = "page";
    render();
  }

  function show(visible) {
    if (visible === (state !== "closed")) return;
    if (!visible) {
      stop();
      state = "closed";
      render();
      return;
    }
    state = "page";
    if (available === "on" && startsDirectly()) void start();
    else render();
  }

  node("stop").addEventListener("click", stop);
  node("again").addEventListener("click", () => {
    if (state === "asking") stop();
    else if (available === "on") void start();
    else render();
  });
  node("tool-keyboard").addEventListener("click", () => typing ? stopTyping() : startTyping());
  for (const name of ["keys-done", "more-done"]) node(name).addEventListener("click", stopTyping);
  node("tool-right").addEventListener("click", () => {
    rightNext = !rightNext;
    renderTools();
    showTip(rightNext ? word("Lần chạm tới là chuột phải", "The next tap right-clicks") : "");
  });
  node("tool-zoom").addEventListener("click", () => {
    const { width, height } = area();
    const next = zoom < 1.5 ? 2 : zoom < 2.5 ? 3 : 1;
    zoomAt(next, width / 2, height / 2);
    if (next > 1) follow(.4);
  });
  node("tool-monitor").addEventListener("click", () => {
    picture.screen = (picture.screen + 1) % picture.screens;
    zoom = 1;
    session?.poll?.abort();
    renderTools();
    place();
    showTip(word("Đang xem màn hình ", "Viewing screen ") + (picture.screen + 1));
  });
  for (const name of ["touch", "pad"]) node("mode-" + name).addEventListener("click", () => {
    mode = name;
    save(modeKey, name === "pad" ? name : "");
    renderTools();
    showTip(name === "touch" ? word("Chạm đâu bấm đó", "Tap where you want to click") : word("Kéo để di chuyển chuột", "Drag to move the pointer"));
  });
  node("click-left").addEventListener("click", () => click("left"));
  node("click-second").addEventListener("click", () => click("right"));
  // Tell the PC at once when the page goes away, so its border disappears.
  window.addEventListener("pagehide", () => {
    if (!session) return;
    void fetch("/api/screen/stop", { method: "POST", keepalive: true, body: JSON.stringify({ id: session.id }),
      headers: { Authorization: "Bearer " + token(), "Content-Type": "application/json" } }).catch(() => {});
    finish("connection");
  });
  window.addEventListener("popstate", () => { if (session && state === "live" && !history.state?.[historyKey]) stop(); });

  // Phones cut the connection of a hidden page without telling it. Waiting for
  // that request would only cost time.
  let hiddenAt = 0;
  document.addEventListener("visibilitychange", () => {
    if (document.hidden) hiddenAt = Date.now();
    else if (session && state === "live" && Date.now() - hiddenAt > 2000) session.poll?.abort();
  });

  window.addEventListener("offline", () => { if (state === "live") session?.poll?.abort(); });

  function resize() {
    if (state === "closed") return;
    node("full").hidden = !canFill();
    const viewport = window.visualViewport;
    // The keyboard covers the page on iPhones instead of shrinking it.
    view.style.setProperty("--screen-top", (typing && viewport ? viewport.offsetTop : 0) + "px");
    view.style.setProperty("--screen-height", typing && viewport ? viewport.height + "px" : "100%");
    place();
    if (typing) follow(.3);
  }
  for (const type of ["resize", "scroll"]) window.visualViewport?.addEventListener(type, resize);
  window.addEventListener("resize", resize);
  if (window.ResizeObserver) new ResizeObserver(resize).observe(stage);
  language.onChange(render);
  render();

  return {
    show,
    update({ screen, name, usable }) {
      if (computer !== (name || "")) {
        computer = name || "";
        render();
      }
      const next = usable ? screen || "" : available;
      if (next === available) return;
      available = next;
      // The PC changed its setting while this page explains the earlier one.
      if (state === "ended" && (reason === "off" || reason === "permission_denied")) state = "page";
      render();
    },
  };
}
