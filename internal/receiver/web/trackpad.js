"use strict";

const trackpadWords = {
  trackpadTitle: ["Trackpad · Điều khiển chuột", "Trackpad · Mouse control"],
  trackpadStarting: ["Đang kết nối trackpad…", "Connecting trackpad…"],
  trackpadArea: ["Bàn rê chuột", "Mouse touchpad"],
  trackpadTouch: ["Rê ngón tay tại đây", "Move your finger here"],
  trackpadHelp: [
    "Rê một ngón để di chuyển; chạm để bấm, chạm hai lần để mở. Rê hai ngón để cuộn, chạm hai ngón để bấm chuột phải. Giữ rồi rê để kéo thả.",
    "Move one finger to point; tap to click, double-tap to open. Move two fingers to scroll, tap two fingers to right-click. Hold then move to drag.",
  ],
  trackpadLeft: ["Click trái", "Left"],
  trackpadRight: ["Click phải", "Right"],
  trackpadDrag: ["Giữ chuột trái để kéo", "Hold left button to drag"],
  trackpadDrop: ["Thả chuột trái", "Release left button"],
  trackpadWheelHint: ["Vuốt lên/xuống để cuộn; chạm để giữ/thả chuột trái.", "Swipe up/down to scroll; tap to hold or release the left button."],
  trackpadSpeed: ["Độ nhạy", "Sensitivity"],
  trackpadOff: ["Chọn tab Chuột để điều khiển máy tính đã ghép đôi.", "Select Mouse to control your paired computer."],
  trackpadActive: ["Trackpad đang bật.", "Trackpad is active."],
  trackpadDragging: ["Đang giữ chuột trái. Chạm con lăn hoặc rời tab Chuột để nhả.", "Left button held. Tap the wheel or leave Mouse to release it."],
  trackpadPaused: ["Trackpad đã tắt và nhả chuột. Chọn lại tab Chuột để tiếp tục.", "Trackpad stopped and released the mouse. Select Mouse again to continue."],
  trackpadBusy: ["Một điện thoại khác đang điều khiển chuột. Rời tab Chuột trên thiết bị đó hoặc chờ vài giây.", "Another phone is controlling the mouse. Leave Mouse on that phone or wait a few seconds."],
  trackpadLost: ["Mất liên lạc với trackpad. Kiểm tra màn hình máy tính rồi chọn lại tab Chuột; thao tác chưa xác nhận sẽ không tự gửi lại.", "Trackpad connection lost. Check your computer, then select Mouse again; unconfirmed actions are not replayed."],
  trackpadBlocked: ["Windows chưa nhận được thao tác chuột. Kiểm tra cửa sổ đang mở rồi chọn lại tab Chuột.", "Windows could not accept the mouse action. Check the open window, then select Mouse again."],
  trackpadExpired: ["Phiên điều khiển đã dừng. Chọn lại tab Chuột để tiếp tục.", "Mouse control has stopped. Select Mouse again to continue."],
  trackpadIdle: ["Trackpad đã tự ngắt vì không hoạt động. Chọn lại tab Chuột để tiếp tục.", "The trackpad stopped due to inactivity. Select Mouse again to continue."],
  trackpadStoppedByPC: ["Điều khiển đã dừng trên PC. Bấm Cho phép lại trên PC rồi chọn lại tab Chuột.", "Control was stopped on the PC. Allow it again on the PC, then select Mouse again."],
  trackpadLAN: ["Kết nối cùng mạng LAN với PC để dùng trackpad.", "Connect to the same LAN as the PC to use the trackpad."],
  trackpadLagged: ["Kết nối đang chậm. Trackpad đã dừng; chọn lại tab Chuột để tiếp tục.", "The connection is slow. Trackpad stopped; select Mouse again to continue."],
};

function trackpadController({ language, token, unauthorized }) {
  const panel = document.querySelector("#trackpad-settings");
  const pad = document.querySelector("#trackpad-area");
  const left = document.querySelector("#trackpad-left");
  const right = document.querySelector("#trackpad-right");
  const drag = document.querySelector("#trackpad-drag");
  const speed = document.querySelector("#trackpad-speed");
  const modifiers = ["ctrl", "alt", "shift", "win"].map(key => [key, document.querySelector("#trackpad-key-" + key)]);
  const heldKeys = new Set();
  let canUseModifiers = false;
  const speedValue = document.querySelector("#trackpad-speed-value");
  const status = document.querySelector("#trackpad-status");
  const points = new Map();
  const speedKey = "syncvoice-trackpad-speed";
  let supported = false;
  let visible = true;
  let pairedToken = "";
  let id = "";
  let active = false;
  let opening = false;
  let generation = 0;
  let sequence = 1;
  let leaseMs = 2500;
  let lastAck = 0;
  let queue = [];
  let inFlight = false;
  let requestController;
  let releasePending;
  let onStopped;
  let flushTimer;
  let heartbeat;
  let holdTimer;
  let gesture;
  let wheelGesture;
  let heldByGesture = false;
  let dragLocked = false;
  let remainderX = 0;
  let remainderY = 0;
  let messageKey = "trackpadOff";
  let sensitivity = 2;
  let settings = { acceleration:false, naturalScroll:true, vibrate:false, twoFinger:"right", swipeHorizontal:"off", swipeUp:"off", holdDrag:true };
  const speedRevisionKey = "syncvoice-trackpad-speed-revision:" + (typeof location === "undefined" ? "" : location.origin);
  function applyPreferences(next) {
    if (!next || typeof next !== "object") return;
    settings = {...settings, ...next};
    if (!settings.holdDrag && heldByGesture) releaseDrag();
    if (Number.isSafeInteger(next.speedRevision) && next.speedRevision > 0 && Number.isFinite(next.speed) && next.speed >= 0.5 && next.speed <= 3) {
      let previous = 0;
      try { previous = Number(localStorage.getItem(speedRevisionKey)) || 0; } catch { /* Apply the current PC value. */ }
      if (previous !== next.speedRevision) {
        sensitivity = next.speed;
        speed.value = String(sensitivity);
        try { localStorage.setItem(speedKey, String(sensitivity)); localStorage.setItem(speedRevisionKey, String(next.speedRevision)); } catch { /* Keep the value for this page. */ }
      }
    }
    render();
  }
  try {
    const saved = Number(localStorage.getItem(speedKey));
    if (saved >= 0.5 && saved <= 3) sensitivity = saved;
  } catch { /* Use the default sensitivity. */ }
  speed.value = String(sensitivity);

  function render() {
    panel.hidden = !supported;
    if (!active) touchPoint.hidden = true;
    pad.setAttribute("aria-label", language.text("trackpadArea"));
    pad.setAttribute("aria-disabled", String(!active));
    pad.dataset.active = String(active);
    left.disabled = right.disabled = drag.disabled = !active;
    for (const [key, button] of modifiers) {
      button.disabled = !active || !canUseModifiers;
      button.setAttribute("aria-pressed", String(heldKeys.has(key)));
    }
    const dragAction = language.text(dragLocked || heldByGesture ? "trackpadDrop" : "trackpadDrag");
    drag.setAttribute("aria-label", dragAction);
    drag.setAttribute("title", dragAction);
    drag.setAttribute("aria-pressed", String(dragLocked || heldByGesture));
    speedValue.textContent = sensitivity.toFixed(1) + "×";
    const text = language.text(messageKey);
    if (status.textContent !== text) status.textContent = text;
    status.dataset.state = active ? "ready" : ["trackpadOff", "trackpadPaused", "trackpadStarting"].includes(messageKey) ? "" : "error";
  }

  function releaseRemote(oldID, oldToken) {
    if (!oldID || !oldToken) return;
    // A small independent keepalive request can release a drag even when the
    // page is hiding or its last motion request has not returned yet.
    const release = fetch("/api/trackpad/stop", {
      method: "POST", headers: { "Content-Type": "application/json", Authorization: "Bearer " + oldToken },
      body: JSON.stringify({ id: oldID }), cache: "no-store", credentials: "omit", keepalive: true,
    }).catch(() => {});
    const pending = releasePending ? Promise.all([releasePending, release]) : release;
    releasePending = pending;
    void pending.then(() => { if (releasePending === pending) releasePending = undefined; });
  }

  function deactivate(key = "trackpadPaused") {
    const oldID = id;
    const oldToken = pairedToken;
    generation++;
    active = opening = inFlight = false;
    id = "";
    queue = [];
    requestController?.abort();
    requestController = undefined;
    clearTimeout(flushTimer);
    flushTimer = undefined;
    clearTimeout(holdTimer);
    clearInterval(heartbeat);
    points.clear();
    gesture = undefined;
    wheelGesture = undefined;
    heldByGesture = dragLocked = false;
    canUseModifiers = false;
    heldKeys.clear();
    remainderX = remainderY = 0;
    messageKey = key;
    render();
    releaseRemote(oldID, oldToken);
    onStopped?.();
  }

  async function request(path, body) {
    const controller = new AbortController();
    requestController = controller;
    const timeout = setTimeout(() => controller.abort(), 1200);
    try {
      const response = await fetch(path, {
        method: "POST", headers: { "Content-Type": "application/json", Authorization: "Bearer " + pairedToken },
        body: JSON.stringify(body), cache: "no-store", credentials: "omit", signal: controller.signal,
      });
      return { status: response.status, data: await response.json() };
    } finally {
      clearTimeout(timeout);
      if (requestController === controller) requestController = undefined;
    }
  }

  function failure(response) {
    if (response.status === 401) {
      deactivate("trackpadExpired");
      unauthorized();
      return;
    }
    const outcomes = { busy: "trackpadBusy", blocked: "trackpadBlocked", uncertain: "trackpadBlocked",
      idle: "trackpadIdle", control_paused: "trackpadStoppedByPC", lan_required: "trackpadLAN" };
    deactivate(Object.hasOwn(outcomes, response.data.result) ? outcomes[response.data.result] : "trackpadExpired");
  }

  async function activate() {
    if (!supported || !visible || active || opening || !pairedToken || document.hidden) return;
    const bytes = crypto.getRandomValues(new Uint8Array(16));
    id = btoa(String.fromCharCode(...bytes)).replaceAll("+", "-").replaceAll("/", "_").replaceAll("=", "");
    const epoch = ++generation;
    opening = true;
    messageKey = "trackpadStarting";
    render();
    try {
      // Auto-starting on a quick tab return must not overtake the previous
      // stop request. A lost response still leaves the server lease fallback.
      const release = releasePending;
      if (release) {
        let timeout;
        try {
          await Promise.race([release, new Promise((resolve) => { timeout = setTimeout(resolve, 1200); })]);
        } finally { clearTimeout(timeout); }
        if (releasePending === release) releasePending = undefined;
        if (generation !== epoch) return;
      }
      const response = await request("/api/trackpad/start", { id });
      if (generation !== epoch) return;
      if (response.status !== 200 || response.data.result !== "active" ||
          !Number.isSafeInteger(response.data.next) || response.data.next < 1 ||
          !Number.isSafeInteger(response.data.leaseMs) ||
          response.data.leaseMs < 1500 || response.data.leaseMs > 10000) {
        failure(response);
        return;
      }
      active = true;
      canUseModifiers = response.data.modifiers === true;
      applyPreferences(response.data.preferences);
      sequence = response.data.next;
      leaseMs = response.data.leaseMs;
      lastAck = Date.now();
      messageKey = "trackpadActive";
      heartbeat = setInterval(() => {
        if (!active) return;
        if (document.hidden) { deactivate(); return; }
        if (!inFlight && !queue.length) enqueue({ kind: "keepalive" });
      }, 600);
    } catch {
      if (generation === epoch) deactivate("trackpadLost");
    } finally {
      if (generation === epoch) { opening = false; render(); }
    }
  }

  function schedule() {
    if (!active || inFlight || flushTimer !== undefined || !queue.length) return;
    flushTimer = setTimeout(() => { flushTimer = undefined; void flush(); }, 24);
  }

  function enqueue(event, immediate = false) {
    if (!active) return;
    if (document.hidden || Date.now() - lastAck >= leaseMs) { deactivate("trackpadExpired"); return; }
    const previous = queue[queue.length - 1];
    if ((event.kind === "move" || event.kind === "scroll") && previous?.kind === event.kind &&
        Math.abs(previous.dx + event.dx) <= 4096 && Math.abs(previous.dy + event.dy) <= 4096) {
      previous.dx += event.dx;
      previous.dy += event.dy;
    } else {
      if (queue.length >= 64) { deactivate("trackpadLagged"); return; }
      queue.push(event);
    }
    if (immediate && !inFlight) void flush();
    else schedule();
  }

  async function flush() {
    if (!active || inFlight || !queue.length) return;
    clearTimeout(flushTimer);
    flushTimer = undefined;
    const epoch = generation;
    const frame = { id, sequence, events: queue.splice(0, 16) };
    inFlight = true;
    try {
      const response = await request("/api/trackpad/events", frame);
      if (generation !== epoch) return;
      if (response.status !== 200 || response.data.result !== "sent" || response.data.next !== frame.sequence + 1) {
        failure(response);
        return;
      }
      sequence = response.data.next;
      lastAck = Date.now();
      applyPreferences(response.data.preferences);
    } catch {
      if (generation === epoch) deactivate("trackpadLost");
    } finally {
      if (generation === epoch) { inFlight = false; schedule(); }
    }
  }

  function motion(kind, dx, dy) {
    dx = Math.max(-4096, Math.min(4096, Math.round(dx)));
    dy = Math.max(-4096, Math.min(4096, Math.round(dy)));
    if (Number.isFinite(dx) && Number.isFinite(dy) && (dx || dy)) enqueue({ kind, dx, dy });
  }

  for (const [key, button] of modifiers) {
    button.addEventListener("click", () => {
      if (!active || !canUseModifiers) return;
      const down = !heldKeys.has(key);
      if (down) heldKeys.add(key);
      else heldKeys.delete(key);
      enqueue({ kind: down ? "keyDown" : "keyUp", key }, true);
      render();
    });
  }

  function releaseDrag() {
    if (!heldByGesture && !dragLocked) return;
    heldByGesture = dragLocked = false;
    enqueue({ kind: "up", button: "left" }, true);
    if (!active) return;
    messageKey = "trackpadActive";
    render();
  }

  function click(button) {
    if (dragLocked || heldByGesture) releaseDrag();
    else {
      enqueue({ kind: "click", button }, true);
      if (settings.vibrate && typeof navigator !== "undefined" && typeof navigator.vibrate === "function") {
        try { navigator.vibrate(10); } catch { /* The browser can decline vibration. */ }
      }
    }
  }

  function toggleDrag() {
    if (!active || wheelGesture) return;
    if (dragLocked || heldByGesture) releaseDrag();
    else {
      dragLocked = true;
      enqueue({ kind: "down", button: "left" }, true);
      if (!active) return;
      messageKey = "trackpadDragging";
      render();
    }
  }

  const scrollStrip = document.querySelector("#trackpad-scroll");
  const touchPoint = document.querySelector("#trackpad-touch");
  function wheelDown(event) {
    if (!active || (event.button !== undefined && event.button !== 0)) return;
    event.preventDefault();
    if (event.isPrimary === false || wheelGesture || points.size) {
      if (wheelGesture) wheelGesture.cancelled = true;
      return;
    }
    try { (event.currentTarget || drag).setPointerCapture(event.pointerId); } catch { /* Cancellation still stops control. */ }
    wheelGesture = { pointerId: event.pointerId, startX: event.clientX, startY: event.clientY,
      y: event.clientY, start: Date.now(), moved: false, cancelled: false, remainder: 0 };
  }

  function wheelMove(event) {
    const current = wheelGesture;
    if (!active || !current || current.pointerId !== event.pointerId) return;
    event.preventDefault();
    if (current.cancelled) return;
    const totalX = event.clientX - current.startX;
    const totalY = event.clientY - current.startY;
    let dy = event.clientY - current.y;
    current.y = event.clientY;
    if (!current.moved) {
      if (Math.hypot(totalX, totalY) <= 6) return;
      current.moved = true;
      if (Math.abs(totalX) > Math.abs(totalY)) { current.cancelled = true; return; }
      dy = totalY;
      // Scrolling must not select or drag content with a held left button.
      releaseDrag();
      if (!active) return;
    }
    // Like a physical mouse wheel, upward strokes scroll upward. Keep sub-unit
    // movement so slow strokes also work at fractional sensitivity settings.
    current.remainder -= dy * sensitivity;
    const delta = Math.trunc(current.remainder);
    current.remainder -= delta;
    motion("scroll", 0, delta);
  }

  function wheelUp(event) {
    const current = wheelGesture;
    if (!current || current.pointerId !== event.pointerId) return;
    wheelMove(event);
    if (wheelGesture !== current) return;
    wheelGesture = undefined;
    if (!current.cancelled && !current.moved && Date.now() - current.start < 300) {
      if (event.currentTarget === scrollStrip) {
        releaseDrag();
        const rect = scrollStrip.getBoundingClientRect();
        motion("scroll", 0, event.clientY - rect.top < rect.height / 2 ? 120 : -120);
      } else toggleDrag();
    }
  }

  function pointerDown(event) {
    if (!active || (event.button !== undefined && event.button !== 0)) return;
    event.preventDefault();
    if (wheelGesture) { wheelGesture.cancelled = true; return; }
    try { pad.setPointerCapture(event.pointerId); } catch { /* Pointer cancellation still releases the drag. */ }
    points.set(event.pointerId, { x: event.clientX, y: event.clientY, startX: event.clientX, startY: event.clientY });
    clearTimeout(holdTimer);
    if (points.size === 1) {
      remainderX = remainderY = 0;
      gesture = { start: Date.now(), moved: false, fingers: 1, dx:0, dy:0 };
      holdTimer = setTimeout(() => {
        if (active && settings.holdDrag && points.size === 1 && gesture && !gesture.moved && !dragLocked) {
          heldByGesture = true;
          enqueue({ kind: "down", button: "left" }, true);
          if (!active) return;
          messageKey = "trackpadDragging";
          render();
        }
      }, 450);
    } else {
      gesture.fingers = Math.max(gesture.fingers, points.size);
      if (heldByGesture || dragLocked) releaseDrag();
      if (points.size > 3) gesture.cancelled = true;
    }
  }

  function pointerMove(event) {
    const point = points.get(event.pointerId);
    if (!active || !point || !gesture) return;
    event.preventDefault();
    const dx = event.clientX - point.x;
    const dy = event.clientY - point.y;
    point.x = event.clientX;
    point.y = event.clientY;
    if (Math.hypot(point.x - point.startX, point.y - point.startY) > 6) {
      gesture.moved = true;
      clearTimeout(holdTimer);
    }
    if (gesture.cancelled) return;
    if (gesture.fingers === 1) {
      const boost = settings.acceleration ? 1 + Math.min(1, Math.hypot(dx, dy) / 30) : 1;
      remainderX += dx * sensitivity * boost;
      remainderY += dy * sensitivity * boost;
      const x = Math.trunc(remainderX), y = Math.trunc(remainderY);
      remainderX -= x;
      remainderY -= y;
      motion("move", x, y);
    } else if (points.size === 2) {
      // Each pointer event contributes half the two-finger centroid movement.
      // Natural scrolling follows the fingers; horizontal wheel sign differs.
      const direction = settings.naturalScroll ? 1 : -1;
      motion("scroll", -dx * 1.5 * direction, dy * 1.5 * direction);
    } else if (gesture.fingers === 3 && points.size === 3) {
      gesture.dx += dx / 3;
      gesture.dy += dy / 3;
    }
  }

  function pointerUp(event) {
    if (!points.has(event.pointerId) || !gesture) return;
    pointerMove(event);
    event.preventDefault();
    clearTimeout(holdTimer);
    points.delete(event.pointerId);
    if (points.size) return;
    if (heldByGesture) releaseDrag();
    else if (!gesture.cancelled && gesture.fingers === 3 && canUseModifiers) {
      if (settings.swipeHorizontal === "switch" && Math.abs(gesture.dx) >= 40 && Math.abs(gesture.dx) > Math.abs(gesture.dy) * 1.5) enqueue({kind:"gesture", key:gesture.dx < 0 ? "previous-window" : "next-window"}, true);
      else if (settings.swipeUp === "task-view" && gesture.dy <= -40 && Math.abs(gesture.dy) > Math.abs(gesture.dx) * 1.5) enqueue({kind:"gesture", key:"task-view"}, true);
    } else if (!gesture.cancelled && !gesture.moved && Date.now() - gesture.start < 300) {
      if (gesture.fingers === 1) click("left");
      else if (gesture.fingers === 2 && settings.twoFinger !== "off") click(settings.twoFinger);
    }
    gesture = undefined;
  }

  left.addEventListener("click", () => click("left"));
  right.addEventListener("click", () => click("right"));
  drag.addEventListener("click", (event) => {
    // Pointer taps are handled on release. Ignore their synthesized click,
    // including one after a swipe; keyboard and assistive clicks still work.
    if (event.detail || event.pointerType) { event.preventDefault(); return; }
    toggleDrag();
  });
  drag.addEventListener("pointerdown", wheelDown);
  drag.addEventListener("pointermove", wheelMove);
  drag.addEventListener("pointerup", wheelUp);
  for (const event of ["pointercancel", "lostpointercapture"]) drag.addEventListener(event, (e) => {
    if (wheelGesture && wheelGesture.pointerId === e.pointerId) deactivate();
  });
  drag.addEventListener("contextmenu", (event) => event.preventDefault());
  speed.addEventListener("input", () => {
    const value = Number(speed.value);
    if (!Number.isFinite(value) || value < 0.5 || value > 3) return;
    sensitivity = value;
    try { localStorage.setItem(speedKey, String(value)); } catch { /* Keep it for this page. */ }
    render();
  });
  // Swiping the dedicated strip must never turn into a click on the pad.
  for (const [name, run] of [["pointerdown", wheelDown], ["pointermove", wheelMove], ["pointerup", wheelUp]]) {
    scrollStrip.addEventListener(name, event => { event.stopPropagation(); run(event); });
  }
  for (const name of ["pointercancel", "lostpointercapture"]) {
    scrollStrip.addEventListener(name, event => {
      if (wheelGesture?.pointerId === event.pointerId) deactivate();
    });
  }
  let touchID;
  for (const name of ["pointerdown", "pointermove"]) {
    pad.addEventListener(name, event => {
      if (!active || !pad.getBoundingClientRect || !event.isPrimary) return;
      if (name === "pointerdown") touchID = event.pointerId;
      if (touchID !== event.pointerId) return;
      const bounds = pad.getBoundingClientRect();
      touchPoint.style.left = (event.clientX - bounds.left) + "px";
      touchPoint.style.top = (event.clientY - bounds.top) + "px";
      touchPoint.hidden = false;
    });
  }
  for (const name of ["pointerup", "pointercancel", "lostpointercapture"]) {
    pad.addEventListener(name, event => {
      if (event.pointerId === touchID) { touchPoint.hidden = true; touchID = undefined; }
    });
  }
  pad.addEventListener("pointerdown", pointerDown);
  pad.addEventListener("pointermove", pointerMove);
  pad.addEventListener("pointerup", pointerUp);
  for (const event of ["pointercancel", "lostpointercapture"]) pad.addEventListener(event, (e) => {
    if (points.has(e.pointerId)) deactivate();
  });
  pad.addEventListener("contextmenu", (event) => event.preventDefault());
  pad.addEventListener("keydown", (event) => {
    if (!active) return;
    const moves = { ArrowLeft: [-12, 0], ArrowRight: [12, 0], ArrowUp: [0, -12], ArrowDown: [0, 12] };
    if (moves[event.key]) { event.preventDefault(); motion("move", ...moves[event.key]); }
    else if (event.key === "Enter" || event.key === " ") { event.preventDefault(); click("left"); }
  });
  document.addEventListener("visibilitychange", () => { if (document.hidden && (active || opening)) deactivate(); });
  for (const event of ["pagehide", "blur", "offline"]) window.addEventListener(event, () => { if (active || opening) deactivate(); });
  language.onChange(render);

  return {
    start: activate,
    onStop(callback) { onStopped = callback; },
    setVisible(value) {
      visible = Boolean(value);
      if (!visible && (active || opening)) deactivate();
    },
    update(available) {
      const currentToken = token();
      if ((currentToken !== pairedToken || !available) && (active || opening)) deactivate();
      pairedToken = currentToken;
      supported = Boolean(available);
      render();
    },
    disconnect() { deactivate(); supported = false; pairedToken = ""; render(); },
  };
}
