"use strict";

const phoneNavigationWords = {
  padSingle: ["1 ngón kéo để di chuyển · chạm để click", "Drag to move · tap to click"],
  padDouble: ["2 ngón cuộn · chạm 2 ngón để click phải", "Scroll or right-click with two fingers"],
  padHold: ["Giữ rồi kéo để di chuyển mục", "Hold and drag to move an item"],
  phoneTabs: ["Chức năng StatHop", "StatHop features"],
  tabText: ["Nhập liệu", "Text"],
  tabImages: ["Tệp", "Files"],
  tabMouse: ["Chuột", "Mouse"],
  phoneSettings: ["Cài đặt", "Settings"],
  trackpadFullscreen: ["Mở trackpad toàn màn hình ngang", "Open landscape fullscreen trackpad"],
  trackpadFullscreenHint: ["Toàn màn hình ngang. Chạm ba ngón hoặc dùng Quay lại/Esc để thoát.", "Landscape fullscreen. Touch with three fingers or use Back/Esc to exit."],
  settingsClose: ["Đóng", "Close"],
  settingsLanguage: ["Ngôn ngữ giao diện", "Interface language"],
  imagesPairFirst: ["Ghép đôi với máy tính để gửi tệp.", "Pair with your computer to send files."],
  imagesUnavailable: ["Bản StatHop trên máy tính chưa hỗ trợ gửi tệp. Hãy cập nhật ứng dụng trên máy tính.", "This computer's StatHop version does not support file transfers. Update the computer app."],
  fileDirections: ["Chiều gửi tệp", "File transfer direction"],
  filesToPC: ["Gửi lên PC", "Send to PC"],
  filesFromPC: ["Nhận từ PC", "From PC"],
  mousePairFirst: ["Ghép đôi với máy Windows để dùng trackpad.", "Pair with a Windows computer to use the trackpad."],
  mouseUnavailable: ["Trackpad cần máy Windows có phiên bản StatHop hỗ trợ điều khiển chuột.", "The trackpad requires a Windows computer with mouse control support in StatHop."],
  mouseOffline: ["Kết nối lại với PC để tiếp tục dùng chuột.", "Reconnect to the PC to use the trackpad again."],
};

function phoneNavigation({ language, trackpad, media, scanner, orientation, sheetOpen, screen, setDashboard }) {
  const names = ["text", "images", "mouse", "media"];
  const buttons = names.map((name) => document.querySelector("#tab-" + name));
  const panels = names.map((name) => document.querySelector("#panel-" + name));
  const tabs = document.querySelector("#phone-tabs");
  const settings = document.querySelector("#phone-settings");
  const openSettings = document.querySelector("#settings-open");
  const closeSettings = document.querySelector("#settings-close");
  const imagesNotice = document.querySelector("#images-unavailable");
  const mouseNotice = document.querySelector("#mouse-unavailable");
  const outgoing = document.querySelector("#file-outbound");
  const inbox = document.querySelector("#inbox");
  const draft = document.querySelector("#draft");
  const scrollPositions = new Map();
  let current = "text";
  let state = {};
  let focusPending = false;
  const fullscreen = trackpadFullscreen({ language, trackpad });

  const rail = document.querySelector("#mode-rail");
  const shade = document.querySelector("#mode-shade");
  const trigger = document.querySelector("#db-host-title");
  const layoutTrigger = document.querySelector("#db-layout-mode");
  const calendarTrigger = document.querySelector("#cal-menu");
  const dots = document.querySelector("#page-dots");
  const marketTrigger = document.querySelector("#mk-menu");
  const pages = ["market", "calendar", "board", "control"].map(name => [name, document.querySelector("#dot-" + name)]);
  const mode = name => document.querySelector("#mode-" + name);
  const scanPage = document.querySelector("#panel-ocr");
  const root = document.documentElement;
  const tune = document.querySelector("#trackpad-tune");
  const options = document.querySelector("#trackpad-options");
  function tunePad(open) {
    options.hidden = !open;
    tune.setAttribute("aria-expanded", String(open));
    if (open) trackpad.setVisible(false);
  }
  tune.addEventListener("click", () => {
    if (!available() || !controlling() || !state.trackpad) return;
    tunePad(options.hidden);
    if (options.hidden) { trackpad.setVisible(true); void startMouse(); }
  });
  let expanded = false;
  let settingsInvoker;
  const controlling = () => current === "mouse" || current === "media";
  const available = () => !state.dashboard && !state.pairingView && state.connected && !state.offline;
  const selectedMode = () => controlling() ? "control" : current === "images" ? "files" : current;

  function renderRail() {
    const composer = available() && current === "text";
    const workspace = !state.dashboard && !state.pairingView && state.connected;
    root.dataset.workspace = String(Boolean(workspace));
    root.dataset.mode = workspace ? selectedMode() : "";
    root.dataset.pcOffline = String(Boolean(state.offline));
    document.documentElement.dataset.composer = String(Boolean(composer));
    // A portrait dashboard scrolls, so it can keep the same bar as every other
    // page. Landscape fills the screen and opens the rail from the PC card.
    const docked = state.dashboard && !orientation.landscape();
    if (!state.dashboard || docked) expanded = false;
    shade.hidden = !expanded;
    rail.hidden = !(expanded || workspace || docked);
    trigger.setAttribute("aria-expanded", String(expanded));
    layoutTrigger?.setAttribute("aria-expanded", String(expanded));
    calendarTrigger.setAttribute("aria-expanded", String(expanded));
    marketTrigger.setAttribute("aria-expanded", String(expanded));
    root.dataset.home = state.dashboard ? state.page : "";
    const active = state.dashboard ? "dash" : selectedMode();
    for (const [key, vi, en] of [["dash", "Bảng", "Board"], ["text", "Văn bản", "Text"],
      ["control", "Điều khiển", "Control"], ["screen", "Màn hình", "Screen"], ["ocr", "OCR", "OCR"], ["files", "Tệp", "Files"]]) {
      const item = mode(key);
      item.querySelector("span").textContent = language.english ? en : vi;
      if (key === active) item.setAttribute("aria-current", "page");
      else item.removeAttribute("aria-current");
    }
    mode("dash").disabled = !state.canDashboard;
    mode("text").disabled = !state.canType;
    mode("control").disabled = !(state.trackpad || state.media);
    mode("files").disabled = state.offline || !(state.images || state.inbox);
    mode("screen").disabled = !state.screen;
    mode("ocr").disabled = !state.documents;
    mode("pc").setAttribute("aria-label", language.text("phoneSettings"));
    const denied = language.english ? "Unavailable or not permitted by this computer" : "Chưa hỗ trợ hoặc PC chưa cấp quyền";
    for (const key of ["dash", "control", "screen", "text", "ocr", "files"]) {
      const button = mode(key);
      button.title = button.disabled ? denied : "";
      button.setAttribute("aria-disabled", String(button.disabled));
    }
    document.querySelector("#mode-permissions").textContent = ["dash","control","screen","text","ocr","files"]
      .filter(key => mode(key).disabled).map(key => mode(key).querySelector("span").textContent).join(", ");
    document.querySelector("#mode-limits").hidden = !document.querySelector("#mode-permissions").textContent;
    document.querySelector("#mode-reason").textContent = state.offline
      ? (language.english ? "Reconnect to use" : "Kết nối lại để dùng") : denied;
    document.querySelector("#pc-reconnect").hidden = !state.offline;
    document.querySelector("#pc-reconnect").textContent = language.text("reconnect");
    renderDots(workspace);
    document.querySelector("#rights-empty").hidden = !available() || state.canType || state.images || state.inbox || state.trackpad || state.media;
    document.querySelector("#rights-empty").textContent = language.english ? "Ask the computer to grant access in Devices." : "Mở Thiết bị trên máy tính để cấp quyền cho điện thoại.";
  }

  // The dots show the pages that a horizontal swipe reaches.
  function renderDots(workspace) {
    const here = state.dashboard ? state.page : workspace && controlling() ? "control" : "";
    dots.setAttribute("aria-label", language.english ? "Pages" : "Trang");
    dots.hidden = !here || !state.canDashboard || expanded;
    for (const [name, dot] of pages) {
      dot.hidden = name === "control" && !(state.trackpad || state.media) || name === "market" && !state.market;
      dot.setAttribute("aria-label", name === "market" ? (language.english ? "Market" : "Thị trường") : name === "calendar" ? (language.english ? "Calendar" : "Lịch") :
        name === "board" ? (language.english ? "Board" : "Bảng") : (language.english ? "Control" : "Điều khiển"));
      if (name === here) dot.setAttribute("aria-current", "page");
      else dot.removeAttribute("aria-current");
    }
  }

  function goTo(name) {
    if (name === "control") openMode("control");
    else showHome(name);
  }

  // The control on the current page that opens the features in landscape.
  function railTrigger() {
    if (state.page === "calendar") return calendarTrigger;
    if (state.page === "market") return marketTrigger;
    return layoutTrigger && !layoutTrigger.hidden ? layoutTrigger : trigger;
  }

  function closeRail() {
    expanded = false;
    renderRail();
  }

  function openRail() {
    if (!state.dashboard) return;
    expanded = true;
    renderRail();
    mode("dash").focus();
  }

  trigger.addEventListener("click", openRail);
  layoutTrigger?.addEventListener("click", openRail);
  calendarTrigger.addEventListener("click", openRail);
  marketTrigger.addEventListener("click", openRail);
  for (const [name, dot] of pages) dot.addEventListener("click", () => goTo(name));
  document.querySelector("#db-open-calendar").addEventListener("click", () => showHome("calendar"));
  document.querySelector("#mk-open").addEventListener("click", () => showHome("market"));
  trigger.addEventListener("keydown", event => {
    if (event.key === "Enter" || event.key === " ") { event.preventDefault(); openRail(); }
  });
  shade.addEventListener("click", closeRail);
  document.addEventListener("keydown", event => {
    if (expanded && event.key === "Escape") { closeRail(); railTrigger().focus(); }
  });
  function showHome(page) {
    if (state.dashboard) {
      closeRail();
      if (state.page === page || !state.canDashboard) return;
      setDashboard(true, page);
      window.scrollTo?.(0, 0);
      return;
    }
    if (!state.canDashboard) return;
    if (editing()) document.activeElement.blur();
    fullscreen.update(false);
    trackpad.setVisible(false);
    media.setVisible(false);
    setDashboard(true, page);
  }
  // Keep the bar above the keyboard until the selected action handles blur.
  rail.addEventListener("pointerdown", event => {
    if (root.dataset.draftKeyboard === "true" && event.target.closest("button:not(:disabled)")) {
      event.preventDefault();
    }
  });
  mode("dash").addEventListener("click", () => showHome("board"));

  function openMode(key) {
    if (mode(key).disabled) return;
    const target = key === "control" ? (state.trackpad ? "mouse" : "media") : key === "files" ? "images" : key;
    if (state.dashboard) {
      // Commit the destination before leaving the dashboard. Restoring a
      // previously selected trackpad here would briefly reacquire the mouse.
      current = target;
      setDashboard(false);
      window.scrollTo?.(0, scrollPositions.get(current) || 0);
    }
    return select(target, false);
  }
  for (const key of ["text", "control", "screen", "ocr", "files"]) {
    mode(key).addEventListener("click", () => openMode(key));
  }
  phonePageSwipe({
    // The page to the left follows a swipe to the right. The pages form a ring:
    // Control is left of the first page, and the first page is right of Control.
    target(sign) {
      if (expanded || settings.open || sheetOpen() || state.pairingView || !state.connected ||
          state.offline || root.dataset.trackpadExpanded === "true") return "";
      const here = state.dashboard ? state.page : controlling() && state.canDashboard ? "control" : "";
      const ring = pages.map(([name]) => name).filter(name => name !== "market" || state.market);
      const next = here && ring[(ring.indexOf(here) - sign + ring.length) % ring.length];
      return !next || next === "control" && mode("control").disabled || !state.canDashboard ? "" : next;
    },
    switchPage: goTo,
  });
  document.querySelector("#scan-open").addEventListener("click", () => {
    if (state.documents && available()) select("ocr", false);
  });
  document.querySelector("#scan-close").addEventListener("click", () => select("images", false));
  document.addEventListener("stathop-scan-queued", () => {
    if (current === "ocr" && available()) {
      select("images", false);
    }
  });
  document.querySelector("#pc-reconnect").addEventListener("click", () => {
    if (state.offline) document.querySelector("#reconnect").click();
  });
  mode("pc").addEventListener("click", () => {
    if (state.dashboard) closeRail();
    showSettings(mode("pc"));
  });

  function editing() {
    const element = document.activeElement;
    return element && !element.readOnly && (element.tagName === "TEXTAREA" || element.isContentEditable ||
      element.tagName === "INPUT" && ["text", "search", "email", "tel", "url", "number", "password"].includes(element.type));
  }

  function keyboardInset() {
    const viewport = window.visualViewport;
    const obscured = viewport && editing() ? window.innerHeight - viewport.height - viewport.offsetTop : 0;
    // Ignore changes in browser chrome height. A software keyboard needs room
    // above both the tab bar and the iPhone home indicator.
    return obscured > 120 ? Math.round(obscured) : 0;
  }

  function syncViewport() {
    const inset = keyboardInset();
    root.dataset.modeRail = orientation.landscape() ? "side" : "bottom";
    document.documentElement.style.setProperty("--phone-keyboard-inset", inset + "px");
    if (inset > 0) root.style.setProperty("--sv-keyboard-height", window.visualViewport.height + "px");
    document.documentElement.dataset.draftKeyboard = String(inset > 0 && document.activeElement === draft && current === "text" && !settings.open);
  }

  function renderFiles() {
    const canSend = Boolean(state.connected && state.images);
    const canReceive = Boolean(state.connected && state.inbox);
    outgoing.hidden = !canSend;
    document.querySelector("#upload-block").hidden = !canSend;
    document.querySelector("#file-transfers").hidden = !(canSend || canReceive);
    document.querySelector("#panel-images").dataset.receiveOnly = String(!canSend && canReceive);
    inbox.hidden = !canReceive;
    if (canReceive && current === "images" && available() && !settings.open) {
      document.dispatchEvent?.(new Event("stathop-inbox-visible"));
    }
  }

  function render() {
    renderRail();
    for (const [panel, mode] of [["draft-tools","text"], ["file-preview","images"]]) {
      const popup = document.querySelector("#" + panel);
      if (popup.open && (current !== mode || !available())) popup.close();
    }
    tabs.setAttribute("aria-label", language.text("phoneTabs"));
    tabs.hidden = true;
    scanPage.hidden = current !== "ocr" || !available() || !state.documents;
    // A short gap in the connection must not end a running view.
    screen.show(current === "screen" && Boolean(state.connected) && !state.dashboard && !state.pairingView);
    const combined = controlling() && available();
    root.dataset.control = String(Boolean(combined));
    document.querySelector("#file-outbound").inert = Boolean(state.offline);
    document.querySelector("#file-transfers").inert = Boolean(state.offline);
    for (let index = 0; index < names.length; index++) {
      const selected = names[index] === current;
      buttons[index].setAttribute("aria-selected", String(selected));
      buttons[index].tabIndex = selected ? 0 : -1;
      const control = combined && (names[index] === "mouse" || names[index] === "media");
      panels[index].hidden = (!selected && !control) || Boolean(state.pairingView || state.dashboard);
    }
    imagesNotice.hidden = Boolean(state.connected && (state.images || state.inbox));
    imagesNotice.textContent = language.text(state.connected ? "imagesUnavailable" : "imagesPairFirst");
    mouseNotice.hidden = Boolean(state.connected && state.trackpad);
    mouseNotice.textContent = language.text(state.offline ? "mouseOffline" : state.connected ? "mouseUnavailable" : "mousePairFirst");
    renderFiles();
    const live = combined && !settings.open;
    fullscreen.update(live && Boolean(state.trackpad));
    if (!live || !state.trackpad) tunePad(false);
    trackpad.setVisible(live && options.hidden && Boolean(state.trackpad));
    media.setVisible(live && Boolean(state.media));
  }

  function focusDraft(onlyIfIdle = false) {
    if (!onlyIfIdle) focusPending = current === "text" && !settings.open;
    if (current !== "text" || state.pairingView || state.dashboard || settings.open || document.hidden || draft.readOnly || draft.disabled) return;
    if (onlyIfIdle && document.activeElement !== draft && editing()) { focusPending = false; return; }
    // Keep this synchronous on tab clicks so mobile browsers can open the
    // keyboard. Native keyboard dictation still needs its microphone button.
    draft.focus();
    if (document.activeElement === draft) focusPending = false;
  }

  function retryFocus() {
    if (focusPending) focusDraft(true);
  }

  function startMouse() {
    if (available() && controlling() && options.hidden && !settings.open && state.trackpad) return trackpad.start();
  }

  function select(name, focusText = true) {
    if (!names.includes(name) && name !== "ocr" && name !== "screen") return;
    if (name === "screen" && (!available() || !state.screen)) return;
    if (name === "ocr" && (!available() || !state.documents)) return;
    if (name === "ocr") scanner.open();
    if (name === current) {
      if (focusText) focusDraft();
      return startMouse();
    }
    focusPending = false;
    // Stop before hiding the pointer surface. This also cancels an activation
    // or motion acknowledgment that is still in flight.
    if (controlling()) { fullscreen.update(false); trackpad.setVisible(false); media.setVisible(false); }
    scrollPositions.set(current, window.scrollY || 0);
    if (editing()) document.activeElement.blur();
    current = name;
    render();
    window.scrollTo?.(0, scrollPositions.get(current) || 0);
    if (focusText) focusDraft();
    syncViewport();
    return startMouse();
  }

  for (let index = 0; index < names.length; index++) {
    buttons[index].addEventListener("click", () => select(names[index]));
    buttons[index].addEventListener("keydown", (event) => {
      let target;
      if (event.key === "ArrowRight") target = (index + 1) % names.length;
      else if (event.key === "ArrowLeft") target = (index + names.length - 1) % names.length;
      else if (event.key === "Home") target = 0;
      else if (event.key === "End") target = names.length - 1;
      if (target === undefined) return;
      event.preventDefault();
      select(names[target], false);
      buttons[target].focus();
    });
  }

  function showSettings(invoker) {
    settingsInvoker = invoker;
    renderHint();
    focusPending = false;
    fullscreen.update(false);
    trackpad.setVisible(false);
    media.setVisible(false);
    if (editing()) document.activeElement.blur();
    settings.showModal();
    syncViewport();
  }
  function renderHint() {
    const hint = document.querySelector("#mode-hint");
    hint.hidden = state.dashboard;
    const tips = {
      control: ["Chạm Trackpad để chỉnh độ nhạy và mở toàn màn hình.", "Tap Trackpad for sensitivity and fullscreen."],
      screen: ["Bật hoặc tắt Xem màn hình trong Điều khiển từ xa trên máy tính.", "Switch View screen on or off under Remote control on the PC."],
      text: ["Chọn đích gửi bên dưới bản nháp. Nếu cần dịch, bật Dịch trước khi gửi và xem bản dịch.", "Choose a destination below the draft. To translate, turn on Translate before sending and review the result."],
      ocr: ["Chạm ảnh nhỏ để sửa trang. Muốn dịch, chuyển chữ sang Văn bản.", "Tap the thumbnail to edit pages. To translate, move the text to Text."],
      files: ["Chạm đích gửi để đổi cách gửi. Trình duyệt chỉ đọc tệp bạn chọn và giữ nguyên ảnh gốc.", "Tap the destination to change it. The browser only reads selected files and keeps the originals."],
    };
    hint.textContent = tips[selectedMode()]?.[language.english ? 1 : 0] || "";
  }
  openSettings.addEventListener("click", () => showSettings(openSettings));
  closeSettings.addEventListener("click", () => settings.close());
  settings.addEventListener("close", () => {
    if (state.dashboard) {
      (rail.hidden ? railTrigger() : settingsInvoker || railTrigger()).focus();
      syncViewport();
      return;
    }
    render();
    (settingsInvoker || openSettings).focus();
    syncViewport();
  });
  for (const event of ["resize", "scroll"]) window.visualViewport?.addEventListener(event, syncViewport);
  orientation.onChange(() => { syncViewport(); renderRail(); });
  for (const event of ["focus", "pageshow"]) window.addEventListener(event, retryFocus);
  document.addEventListener("visibilitychange", () => { if (!document.hidden) retryFocus(); });
  document.addEventListener("focusin", syncViewport);
  document.addEventListener("focusout", () => { void Promise.resolve().then(syncViewport); });
  language.onChange(() => { render(); renderHint(); });
  trackpad.setVisible(false);
  render();
  syncViewport();
  return {
    showSettings() { showSettings(mode("pc")); },
    beginText() {
      if (state.canType) select("text");
    },
    showInbox() {
      if (!available() || current !== "text" || settings.open || document.querySelector("#draft-tools").open || keyboardInset()) return;
      if (editing() && document.activeElement !== draft) return;
      select("images", false);
    },
    update(info) {
      const justConnected = info.connected && !state.connected;
      const mouseAvailable = info.connected && info.trackpad && !(state.connected && state.trackpad);
      const permissionChanged = info.connected && !info.offline && !info.pairingView && !info.dashboard &&
        (justConnected || state.offline || state.dashboard || state.pairingView || state.canType !== info.canType ||
         Boolean(state.images) !== Boolean(info.images) || state.inbox !== info.inbox ||
         state.media !== info.media || state.screen !== info.screen || state.documents !== info.documents || state.trackpad !== info.trackpad);
      state = info;
      if (permissionChanged) {
        const allowed = {text: info.canType, images: info.images || info.inbox, mouse: info.trackpad || info.media,
          media: info.media || info.trackpad, ocr: info.documents, screen: info.screen};
        if (!allowed[current]) {
          current = info.canType ? "text" : info.inbox ? "images" : info.trackpad ? "mouse" : info.media ? "media" : info.images ? "images" : "text";
          focusPending = false;
        }
      }
      render();
      if (!info.connected || info.dashboard) focusPending = false;
      else if (justConnected) focusPending = current === "text" && !info.pairingView && !settings.open;
      retryFocus();
      if (mouseAvailable && !info.dashboard) void startMouse();
    },
  };
}

function phonePageSwipe({ target, switchPage }) {
  const surfaces = { board: "#phone-dashboard", calendar: "#phone-calendar", market: "#phone-market", control: "body > main:first-of-type" };
  for (const name in surfaces) surfaces[name] = document.querySelector(surfaces[name]);
  const reserved = "#trackpad-area, .trackpad-buttons, #trackpad-options, #media-volume, dialog, input, textarea, select, [contenteditable]";
  let swipe, animation;

  document.addEventListener("touchstart", event => {
    swipe = undefined;
    if (!target(1) && !target(-1) || event.touches.length !== 1 || event.target.closest?.(reserved)) return;
    const { identifier, clientX, clientY } = event.touches[0];
    swipe = { identifier, clientX, clientY };
  }, { passive: true });

  document.addEventListener("touchmove", event => {
    if (!swipe) return;
    const touch = event.touches[0];
    if (event.touches.length !== 1 || touch.identifier !== swipe.identifier) {
      swipe = undefined;
      return;
    }
    const x = touch.clientX - swipe.clientX;
    const y = touch.clientY - swipe.clientY;
    if (Math.abs(y) > 20 && Math.abs(y) > Math.abs(x)) {
      swipe = undefined;
      return;
    }
    // Claim only horizontal movement toward an available page. Chromium can
    // make touchend non-cancelable once it starts handling a gesture itself.
    const horizontal = Math.abs(x) >= 12 && Math.abs(x) >= Math.abs(y) * 1.5 && target(Math.sign(x));
    if (event.cancelable && (swipe.claimed || horizontal)) {
      event.preventDefault();
      swipe.claimed = true;
    }
  }, { passive: false });

  document.addEventListener("touchcancel", () => { swipe = undefined; }, { passive: true });
  document.addEventListener("touchend", event => {
    const start = swipe;
    swipe = undefined;
    if (!start || event.touches.length) return;
    if (!start.claimed && !event.cancelable) return;
    const touch = event.changedTouches[0];
    if (!touch || touch.identifier !== start.identifier) return;
    const x = touch.clientX - start.clientX, sign = Math.sign(x), next = sign && target(sign);
    if (!next || Math.abs(x) < 56 || Math.abs(x) < Math.abs(touch.clientY - start.clientY) * 1.5) return;

    // The horizontal swipe owns this gesture. Do not let its final touch also tap a button.
    if (event.cancelable) event.preventDefault();
    switchPage(next);
    animation?.cancel();
    if (window.matchMedia?.("(prefers-reduced-motion: reduce)")?.matches) return;
    animation = surfaces[next]?.animate?.([
      { transform: `translateX(${-sign * 30}px)`, opacity: .85 },
      { transform: "translateX(0)", opacity: 1 },
    ], { duration: 190, easing: "ease-out" });
  }, { passive: false });
}

function trackpadFullscreen({ language, trackpad }) {
  const button = document.querySelector("#trackpad-fullscreen");
  const pad = document.querySelector("#trackpad-area");
  const panel = document.querySelector("#panel-mouse");
  const root = document.documentElement;
  const historyKey = "stathopTrackpadFullscreen";
  const touches = new Set();
  const touchOrigins = new Map();
  let threeFingerTap, threeFingerMoved = false;
  let eligible = false;
  let expanded = false;
  let generation = 0;
  let nativeObserved = false;
  let locked = false;
  let backPending = false;
  let entering = false;
  let scrollY = 0;
  let panelTabIndex;

  function render() {
    button.hidden = !eligible;
    button.disabled = backPending || entering;
    button.setAttribute("aria-label", language.text("trackpadFullscreen"));
    button.setAttribute("title", language.text("trackpadFullscreenHint"));
  }

  function exitNative() {
    if (document.fullscreenElement === pad) void document.exitFullscreen?.().catch(() => {});
  }

  function close(fromHistory = false) {
    if (!expanded) return;
    expanded = false;
    const marker = generation++;
    // Stop input before resizing the surface, including a captured drag.
    trackpad.setVisible(false);
    touches.clear();
    touchOrigins.clear();
    threeFingerTap = undefined;
    root.dataset.trackpadExpanded = "false";
    panel.tabIndex = panelTabIndex;
    if (locked) { window.screen?.orientation?.unlock?.(); locked = false; }
    exitNative();
    if (!fromHistory && history.state?.[historyKey] === marker) {
      backPending = true;
      history.back();
    }
    trackpad.setVisible(eligible);
    render();
    if (eligible && !document.hidden) button.focus();
    window.scrollTo?.(0, scrollY);
  }

  async function open() {
    if (!eligible || expanded || entering || backPending || document.hidden) return;
    trackpad.setVisible(false);
    document.querySelector("#trackpad-options").hidden = true;
    document.querySelector("#trackpad-tune").setAttribute("aria-expanded", "false");
    expanded = true;
    entering = true;
    const epoch = ++generation;
    nativeObserved = false;
    scrollY = window.scrollY || 0;
    panelTabIndex = panel.tabIndex;
    panel.tabIndex = -1;
    root.dataset.trackpadExpanded = "true";
    history.pushState({ ...history.state, [historyKey]: epoch }, "");
    pad.focus();
    render();
    try {
      try {
        // Request synchronously from the click, before its user activation ends.
        await pad.requestFullscreen?.({ navigationUI: "hide" });
      } catch { /* iPhone and denied requests use the same viewport-filling layout. */ }
      if (generation !== epoch || !expanded) { exitNative(); return; }
      nativeObserved = document.fullscreenElement === pad;
      const orientation = window.screen?.orientation;
      if (nativeObserved && orientation?.lock) {
        try {
          await orientation.lock("landscape");
          if (generation !== epoch || !expanded) { orientation.unlock?.(); return; }
          locked = true;
        } catch { /* Safari uses the phone's physical orientation. */ }
      }
      if (generation !== epoch || !expanded) return;
      trackpad.setVisible(true);
      await trackpad.start();
    } finally {
      entering = false;
      render();
    }
  }

  button.addEventListener("click", open);
  pad.addEventListener("pointerdown", (event) => {
    if (!expanded || event.pointerType !== "touch") return;
    touches.add(event.pointerId);
    touchOrigins.set(event.pointerId, {x:event.clientX,y:event.clientY});
    if (touches.size === 3) { threeFingerTap = true; threeFingerMoved = false; }
  });
  pad.addEventListener("pointermove", event => {
    const origin = touchOrigins.get(event.pointerId);
    if (threeFingerTap && origin && Math.hypot(event.clientX - origin.x, event.clientY - origin.y) > 12) threeFingerMoved = true;
  });
  for (const event of ["pointerup", "pointercancel", "lostpointercapture"]) {
    pad.addEventListener(event, (e) => {
      touches.delete(e.pointerId);
      touchOrigins.delete(e.pointerId);
      if (!touches.size && threeFingerTap) {
        const shouldClose = event === "pointerup" && !threeFingerMoved;
        threeFingerTap = undefined;
        if (shouldClose) close();
      }
    });
  }
  document.addEventListener("keydown", (event) => {
    if (expanded && event.key === "Escape") { event.preventDefault(); close(); }
  });
  document.addEventListener("fullscreenchange", () => {
    if (!expanded) return;
    if (document.fullscreenElement === pad) nativeObserved = true;
    else if (nativeObserved) close();
  });
  window.addEventListener("popstate", () => {
    backPending = false;
    close(true);
    render();
  });
  trackpad.onStop(() => close());
  language.onChange(render);
  render();
  return { update(value) { eligible = value; if (!eligible) close(); render(); } };
}
