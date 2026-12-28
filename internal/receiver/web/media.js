"use strict";

const mediaWords = {
  tabMedia: ["Media", "Media"],
  mediaTitle: ["Điều khiển media", "Media controls"],
  mediaPrevious: ["Bài trước", "Previous"],
  mediaPlayPause: ["Phát / Tạm dừng", "Play / Pause"],
  mediaNext: ["Bài sau", "Next"],
  mediaVolume: ["Âm lượng PC", "PC volume"],
  mediaVolumeDown: ["Giảm âm lượng", "Volume down"],
  mediaVolumeUp: ["Tăng âm lượng", "Volume up"],
  mediaVolumeSwipe: ["Vuốt ← / →", "Swipe ← / →"],
  mediaMute: ["Tắt tiếng", "Mute"],
  mediaUnmute: ["Bật tiếng", "Unmute"],
  mediaMuted: ["Đã tắt tiếng PC.", "PC audio muted."],
  mediaUnmuted: ["Đã bật tiếng PC.", "PC audio unmuted."],
  micMute: ["Tắt mic", "Mute mic"],
  micUnmute: ["Bật mic", "Unmute mic"],
  micMuted: ["Đã tắt mic của PC.", "PC microphone muted."],
  micUnmuted: ["Đã bật mic của PC.", "PC microphone on."],
  mediaPairFirst: ["Ghép đôi với máy Windows để điều khiển media.", "Pair with a Windows computer to control media."],
  mediaUnavailable: ["Máy tính này chưa hỗ trợ điều khiển media.", "This computer does not support media controls yet."],
  mediaLoading: ["Đang kết nối điều khiển media…", "Connecting media controls…"],
  mediaOffline: ["Chưa kết nối được với PC. Đang thử lại…", "Could not reach your PC. Reconnecting…"],
  mediaStoppedByPC: ["Điều khiển đã dừng trên PC. Bấm Cho phép lại trên PC để tiếp tục.", "Control was stopped on the PC. Allow it again on the PC to continue."],
  mediaLAN: ["Kết nối cùng mạng LAN với PC để điều khiển Media và mở ứng dụng.", "Connect to the same LAN as the PC to control media or open apps."],
  mediaConfirmRequired: ["Lối tắt vừa thay đổi. Chạm lại và xác nhận để chạy.", "The shortcut changed. Tap again and confirm to run it."],
  mediaCaptured: ["Đã chụp màn hình. Chạm Lưu ảnh chụp.", "Screenshot captured. Tap Save screenshot."],
  mediaCaptureFailed: ["Chưa tải được ảnh chụp. Hãy thử chụp lại.", "Could not load the screenshot. Try capturing again."],
  mediaShutdownCancelled: ["Đã hủy tắt máy.", "Shutdown cancelled."],
  mediaShutdownLater: ["Đã hẹn tắt máy.", "Shutdown planned."],
  mediaRequested: ["Đã gửi lệnh media tới PC.", "Media command sent to your PC."],
  mediaAppsTitle: ["Mở nhanh", "Quick launch"],
  mediaGuide: ["Sửa trong StatHop", "Edit in StatHop"],
  mediaAdd: ["Thêm", "Add"],
  mediaAppsEmpty: ["Chọn ứng dụng trong StatHop trên PC để hiển thị ở đây.", "Select apps in StatHop on your PC to show them here."],
  mediaLaunchRequested: ["Đã yêu cầu Windows mở ứng dụng.", "Windows was asked to open the app."],
  mediaAppUnavailable: ["Ứng dụng đã rời danh sách. Kiểm tra mục Ứng dụng Media trên PC.", "The app left the list. Check Media apps on your PC."],
  mediaLaunchFailed: ["Windows chưa mở được ứng dụng. Kiểm tra lối tắt trên PC.", "Windows could not open the app. Check its shortcut on your PC."],
  mediaAdjusted: ["Đã cập nhật âm lượng PC.", "PC volume updated."],
  mediaFailed: ["Windows chưa thực hiện được thao tác này.", "Windows could not perform this action."],
  mediaPending: ["Kiểm tra kết quả trước khi thao tác lại.", "Check the result before trying again."],
  mediaAgain: ["Bạn có thể thực hiện lại thao tác.", "You can try the action again."],
  mediaConflict: ["Phiên điều khiển vừa thay đổi. Hãy thử lại.", "The control session changed. Try again."],
  mediaCheck: ["Kiểm tra lần thao tác", "Check last action"],
};

function phoneMedia({ language, request, token, unauthorized }) {
  const get = (name) => document.querySelector("#media-" + name);
  const notice = get("notice"), controls = get("controls"), status = get("status"), check = get("check");
  const playback = get("playback"), volume = get("volume"), level = get("volume-level");
  const volumeProgress = get("volume-progress");
  const nowPlaying = get("now-playing");
  const seek = get("seek"), position = get("position"), duration = get("duration");
  const previous = get("previous"), playPause = get("play-pause"), nextTrack = get("next");
  const volumeDown = get("volume-down"), volumeUp = get("volume-up");
  const volumeSwipe = get("volume-swipe"), mute = get("mute");
  const appsCard = get("apps-card"), appsEmpty = get("apps-empty"), appsList = get("apps");
  const add = get("add");
  const systemButtons = [["sys-lock", "system_lock"], ["sys-capture", "system_capture"], ["sys-desktop", "system_desktop"], ["sys-sleep", "system_sleep"], ["sys-shutdown", "system_shutdown"]];
  const showGuide = () => {
    appsEmpty.textContent = language.english ? "On your PC, open Remote control → Add shortcut." :
      "Trên PC, mở Điều khiển từ xa → Thêm lối tắt.";
    appsEmpty.hidden = !appsEmpty.hidden;
  };
  add.addEventListener("click", showGuide);
  get("guide").addEventListener("click", showGuide);
  const appTiles = new Map();
  let renderedApps = "", iconRequests = null;
  let connected = false, supported = false, visible = false;
  let info = null, next = 1, pending = null, busy = false;
  let generation = 0, actionVersion = 0, poll = null, loading = false;
  let message = "", messageState = "";
  let swipe = null, owner;
  let coverURL = "", coverController;
  let captureURL = "";
  let shutdownEnds = 0, shutdownTick = null;
  const shutdown = document.querySelector("#sys-shutdown");
  // What is open on the PC: asked before it sleeps or shuts down, and after it
  // was locked, because everything goes on running behind the lock screen.
  const run = name => document.querySelector("#run-" + name), sheet = run("sheet");
  let open = null, openProblem = false, asked = "", askTimer = null, reading = 0;
  // Scripts that a planned shutdown does not wait for, and the rows on show.
  const ignored = new Set(), scriptRows = new Map();
  const say = (vi, en) => language.english ? en : vi;

  async function readOpen() {
    const turn = ++reading;
    let next = null;
    try {
      const { status, data } = await request("/api/media/running");
      if (status === 200 && Array.isArray(data.apps) && Array.isArray(data.scripts)) next = data;
    } catch { /* The sheet says that the check failed. */ }
    if (turn !== reading) return;
    open = next;
    openProblem = !next;
    render();
    if (asked) askTimer = setTimeout(readOpen, 4000);
  }
  function stopReading() {
    reading++;
    clearTimeout(askTimer);
    askTimer = null;
  }
  function ask(action) {
    stopReading();
    asked = action;
    open = null;
    openProblem = false;
    ignored.clear();
    scriptRows.clear();
    renderAsk();
    sheet.showModal();
    void readOpen();
  }
  function ran(seconds) {
    const minutes = Math.floor(seconds / 60), hours = Math.floor(minutes / 60), days = Math.floor(hours / 24);
    if (!(minutes > 0)) return say("vừa chạy", "just started");
    if (days > 0) return say("đã chạy " + days + " ngày", "running for " + days + (days > 1 ? " days" : " day"));
    if (hours > 0) return say("đã chạy " + hours + " giờ", "running for " + hours + (hours > 1 ? " hours" : " hour"));
    return say("đã chạy " + minutes + " phút", "running for " + minutes + " min");
  }
  const scriptTitle = item => item.name || say("Lệnh ", "Command in ") + item.kind;
  function openRow(title, detail, unsaved) {
    const row = document.createElement("li"), text = document.createElement("span"), name = document.createElement("strong");
    name.textContent = title;
    text.append(name);
    if (detail) {
      const small = document.createElement("small");
      small.textContent = detail;
      text.append(small);
    }
    row.append(text);
    if (unsaved) {
      const mark = document.createElement("span");
      mark.className = "run-unsaved";
      mark.textContent = say("Có thể chưa lưu", "Maybe unsaved");
      row.append(mark);
    }
    return row;
  }
  // Rows are kept, so an update never takes a box away under a finger.
  function scriptRow(item) {
    const detail = [item.name ? item.kind || say("Lệnh trong terminal", "Terminal command") : "", ran(item.seconds)].filter(Boolean).join(" · ");
    if (!laterOffered() || !item.id) return openRow(scriptTitle(item), detail);
    let row = scriptRows.get(item.id);
    if (!row) {
      row = document.createElement("li");
      const label = document.createElement("label"), text = document.createElement("span"), name = document.createElement("strong"), small = document.createElement("small"), box = document.createElement("input");
      box.type = "checkbox";
      box.checked = !ignored.has(item.id);
      box.addEventListener("change", () => {
        ignored[box.checked ? "delete" : "add"](item.id);
        renderAsk();
      });
      text.append(name, small);
      label.append(box, text);
      row.append(label);
      row.name = name;
      row.small = small;
      scriptRows.set(item.id, row);
    }
    row.name.textContent = scriptTitle(item);
    row.small.textContent = detail;
    return row;
  }
  const laterOffered = () => asked === "system_shutdown" && Boolean(info?.system?.system_shutdown_later);
  function moreRow(count) {
    if (!(count > 0)) return [];
    const row = document.createElement("li");
    row.className = "run-more";
    row.textContent = say("và " + count + " mục khác", "and " + count + " more");
    return [row];
  }
  function renderAsk() {
    if (!asked) return;
    const off = asked === "system_shutdown", scripts = open?.scripts ?? [], apps = open?.apps ?? [];
    run("title").textContent = off ? say("Tắt máy tính?", "Shut down the PC?") : say("Cho máy tính ngủ?", "Put the PC to sleep?");
    run("close").setAttribute("aria-label", say("Đóng", "Close"));
    const some = scripts.length + apps.length > 0, unsaved = apps.filter(item => item.unsaved).length;
    const lead = openProblem ? say("Chưa kiểm tra được chương trình đang chạy. Hãy nhớ lưu việc đang làm.", "Could not check what is running. Remember to save your work.") :
      !open ? say("Đang kiểm tra chương trình đang chạy…", "Checking what is running…") :
      !some ? say("Không thấy ứng dụng hay script nào đang mở.", "No open apps or scripts were found.") :
      off ? say("Windows sẽ đóng tất cả mà không hỏi lưu. Việc chưa lưu sẽ mất.", "Windows will close everything without asking to save. Unsaved work will be lost.") +
        (unsaved ? say(" " + unsaved + " ứng dụng có thể có tệp chưa lưu.", " " + unsaved + (unsaved > 1 ? " apps" : " app") + " may have unsaved files.") : "") :
      say("Mọi thứ sẽ tạm dừng và chạy tiếp khi máy thức dậy.", "Everything pauses and goes on when the PC wakes up.");
    if (run("lead").textContent !== lead) run("lead").textContent = lead;
    run("lead").dataset.state = openProblem || off && some ? "warning" : "";
    run("scripts-title").hidden = !scripts.length;
    run("scripts-title").textContent = say("Script và lệnh đang chạy", "Running scripts and commands") + " (" + (scripts.length + (open?.moreScripts || 0)) + ")";
    const rows = [...scripts.map(scriptRow), ...moreRow(open?.moreScripts)], shown = [...run("scripts").children];
    if (rows.length !== shown.length || rows.some((row, at) => row !== shown[at])) run("scripts").replaceChildren(...rows);
    const later = laterOffered() && scripts.length > 0, waits = scripts.filter(item => !ignored.has(item.id)).length + (open?.moreScripts || 0);
    run("hint").hidden = !later;
    run("hint").textContent = say("Bỏ chọn những thứ chạy mãi, như máy chủ thử. Script bắt đầu sau đó cũng được chờ.",
      "Clear what never ends, such as a test server. Scripts that start later are waited for too.");
    run("later").hidden = !later;
    run("later").disabled = !waits;
    run("later").textContent = say("Tắt sau khi chạy xong", "Shut down when finished") + (later && ignored.size && waits ? " (" + waits + ")" : "");
    run("apps-title").hidden = !apps.length;
    run("apps-title").textContent = say("Ứng dụng đang mở", "Open apps") + " (" + (apps.length + (open?.moreApps || 0)) + ")";
    run("apps").replaceChildren(...apps.map(item => openRow(item.name, item.windows > 1 ? item.windows + say(" cửa sổ", " windows") : "", item.unsaved)), ...moreRow(open?.moreApps));
    run("note").hidden = !open;
    run("note").textContent = say("Danh sách không gồm dịch vụ nền của Windows. Không phải ứng dụng nào cũng báo tệp chưa lưu.",
      "Windows background services are not listed. Not every app reports unsaved files.");
    run("go").textContent = off ? later ? say("Tắt luôn", "Shut down now") : say("Tắt máy sau 30 giây", "Shut down in 30 s") : say("Cho máy ngủ", "Sleep");
    run("go").dataset.danger = String(off);
    run("go").disabled = !open && !openProblem;
    run("lock").textContent = say("Chỉ khóa máy", "Only lock");
    run("lock").hidden = !info?.system?.system_lock;
  }
  // answer closes the sheet and does what was chosen.
  function answer(action) {
    if (!asked) return;
    const running = new Set((open?.scripts ?? []).map(item => item.id));
    const except = action === "system_shutdown_later" ? [...ignored].filter(id => running.has(id)).join(",") : undefined;
    sheet.close();
    return send(action, undefined, action !== "system_lock", 0, except);
  }
  run("go").addEventListener("click", () => { if (!run("go").disabled) return answer(asked); });
  run("lock").addEventListener("click", () => answer("system_lock"));
  run("later").addEventListener("click", () => { if (!run("later").disabled) return answer("system_shutdown_later"); });
  run("close").addEventListener("click", () => sheet.close());
  sheet.addEventListener("click", event => { if (event.target === sheet) sheet.close(); });
  sheet.addEventListener("close", () => {
    asked = "";
    stopReading();
  });
  function lockedText() {
    const scripts = open?.scripts ?? [], apps = (open?.apps.length ?? 0) + (open?.moreApps ?? 0);
    const text = [say("Đã khóa máy.", "PC locked.")];
    if (scripts.length) {
      const rest = scripts.length + (open.moreScripts || 0) - 3;
      text.push(say("Vẫn đang chạy: ", "Still running: ") + scripts.slice(0, 3).map(scriptTitle).join(", ") + (rest > 0 ? say(" và " + rest + " script khác", " and " + rest + " more") : "") + ".");
    }
    if (apps) text.push(say(apps + " ứng dụng vẫn mở.", apps + (apps > 1 ? " apps stay open." : " app stays open.")));
    return text.join(" ");
  }

  function clearCapture() {
    if (captureURL) URL.revokeObjectURL(captureURL);
    captureURL = "";
    const link = document.querySelector("#sys-capture-save");
    link.hidden = true;
    link.removeAttribute("href");
  }

  async function showCapture(sequence, version) {
    const response = await fetch("/api/media/capture/" + sequence, {headers:{Authorization:"Bearer " + token()}, credentials:"omit", cache:"no-store"});
    if (!response.ok || response.headers.get("Content-Type") !== "image/png") throw new Error("capture unavailable");
    const blob = await response.blob();
    if (generation !== version || !visible) return;
    clearCapture();
    captureURL = URL.createObjectURL(blob);
    const link = document.querySelector("#sys-capture-save");
    link.href = captureURL;
    link.hidden = false;
  }

  function clearCover() {
    coverController?.abort();
    coverController = undefined;
    if (coverURL) URL.revokeObjectURL(coverURL);
    coverURL = "";
    get("cover").removeAttribute("src");
    get("cover").hidden = true;
    get("cover-fallback").hidden = false;
  }

  async function loadCover(version) {
    coverController?.abort();
    const controller = new AbortController();
    coverController = controller;
    try {
      const response = await fetch("/api/media/cover", {headers:{Authorization:"Bearer " + token()}, credentials:"omit", cache:"no-store", signal:controller.signal});
      if (!response.ok || !/^image\/(png|jpeg|gif|webp)$/.test(response.headers.get("Content-Type") || "")) {
        if (generation === version && !controller.signal.aborted) clearCover();
        return;
      }
      const blob = await response.blob();
      if (controller.signal.aborted || generation !== version || !visible) return;
      const nextURL = URL.createObjectURL(blob);
      if (coverURL) URL.revokeObjectURL(coverURL);
      coverURL = nextURL;
      get("cover").src = nextURL;
      get("cover").hidden = false;
      get("cover-fallback").hidden = true;
    } catch { if (!controller.signal.aborted && generation === version) clearCover(); }
  }

  function renderShutdown() {
    clearTimeout(shutdownTick);
    shutdownTick = null;
    const left = Math.ceil((shutdownEnds - Date.now()) / 1000);
    const plan = connected && left <= 0 ? info?.shutdownWait : null, cancel = connected && left > 0 || Boolean(plan);
    renderPlan(plan);
    shutdown.dataset.cancel = String(cancel);
    document.querySelector("#sys-shutdown-text").textContent = plan ? say("Hủy hẹn tắt máy", "Cancel planned shutdown") : cancel ? (language.english ? "Cancel shutdown · " : "Hủy tắt máy · ") + left + (language.english ? " s" : " giây") :
      language.english ? "Shut down" : "Tắt máy";
    if (cancel && !plan) shutdownTick = setTimeout(render, 1000);
    return cancel;
  }
  function renderPlan(plan) {
    const line = document.querySelector("#sys-wait"), scripts = plan?.scripts ?? [], more = (plan?.count ?? 0) - scripts.length;
    line.hidden = !plan;
    const names = scripts.map(scriptTitle).join(", ") + (more > 0 ? say(" và " + more + " mục khác", " and " + more + " more") : "");
    const text = !plan ? "" : plan.count ? say("Khi chạy xong: ", "After: ") + names : say("Đã chạy xong, máy sắp tắt", "Finished, about to shut down");
    if (line.textContent !== text) line.textContent = text;
  }

  function render() {
    const enabled = connected && supported;
    const locked = busy || pending !== null || info?.paused === true;
    notice.hidden = Boolean(enabled && info);
    notice.textContent = language.text(!connected ? "mediaPairFirst" : !supported ? "mediaUnavailable" : "mediaLoading");
    const volumeAvailable = Number.isInteger(info?.volume);
    const title = enabled && typeof info?.title === "string" ? [info.title.trim(), info.artist?.trim()].filter(Boolean).join(" · ") : "";
    controls.hidden = !enabled || !(info?.playback || volumeAvailable || title);
    nowPlaying.hidden = !title;
    if (nowPlaying.textContent !== title) {
      nowPlaying.textContent = title;
      nowPlaying.title = title;
    }
    playback.hidden = !info?.playback;
    const length = Number.isSafeInteger(info?.duration) && info.duration > 0 ? info.duration : 0;
    const hasPosition = Number.isSafeInteger(info?.position) && info.position >= 0;
    const elapsed = hasPosition ? (length ? Math.min(length, info.position) : info.position) : 0;
    const formatTime = seconds => {
      const hours = Math.floor(seconds / 3600), minutes = Math.floor(seconds / 60) % 60;
      return (hours ? hours + ":" + String(minutes).padStart(2,"0") : String(minutes)) + ":" + String(seconds % 60).padStart(2,"0");
    };
    position.textContent = hasPosition ? formatTime(elapsed) : "–:––";
    duration.textContent = length ? formatTime(length) : "–:––";
    // The browser clamps the value to the range, so the range comes first.
    seek.max = String(length);
    if (!seek.matches?.(":active")) seek.value = String(elapsed);
    seek.disabled = !enabled || !info?.canSeek || !length || locked;
    playPause.setAttribute("aria-label", info?.playbackState === "playing" ? (language.english ? "Pause" : "Tạm dừng") : info?.playbackState === "paused" ? (language.english ? "Play" : "Phát") : language.text("mediaPlayPause"));
    get("play-icon").hidden = info?.playbackState !== "paused";
    get("pause-icon").hidden = info?.playbackState === "paused";
    volume.hidden = !volumeAvailable;
    previous.disabled = playPause.disabled = nextTrack.disabled = !enabled || !info?.playback || locked;
    volumeDown.disabled = !enabled || !volumeAvailable || locked || info.volume <= 0;
    volumeUp.disabled = !enabled || !volumeAvailable || locked || info.volume >= 100;
    volumeDown.setAttribute("aria-label", language.text("mediaVolumeDown"));
    volumeUp.setAttribute("aria-label", language.text("mediaVolumeUp"));
    const percent = volumeAvailable ? info.volume + "%" : "";
    if (level.textContent !== percent) level.textContent = percent;
    get("speaker").setAttribute("aria-label", (language.text("mediaVolume") + " " + percent).trim());
    document.querySelector("#sys-capture-save").textContent = language.english ? "Save screenshot" : "Lưu ảnh chụp";
    volumeProgress.hidden = !volumeAvailable;
    if (volumeAvailable) {
      volumeProgress.value = info.volume;
      volumeSwipe.style.setProperty("--volume", percent);
    }
    const muteAvailable = volumeAvailable && typeof info.muted === "boolean";
    mute.hidden = !muteAvailable;
    mute.disabled = !enabled || !muteAvailable || locked;
    mute.dataset.muted = String(Boolean(info?.muted));
    mute.textContent = language.text(info?.muted ? "mediaUnmute" : "mediaMute");
    const shortcut = document.querySelector("#media-mute-shortcut");
    if (shortcut) {
      shortcut.disabled = mute.disabled || mute.hidden;
      shortcut.hidden = info?.muteShortcut === false;
      shortcut.textContent = mute.textContent;
    }
    const mic = document.querySelector("#mic-mute");
    mic.hidden = typeof info?.micMuted !== "boolean";
    mic.disabled = !enabled || mic.hidden || locked;
    mic.dataset.muted = String(info?.micMuted === true);
    mic.textContent = language.text(info?.micMuted ? "micUnmute" : "micMute");
    renderApps(enabled, locked);
    for (const [id, action] of systemButtons) document.querySelector("#" + id).disabled = !enabled || locked || !info?.system?.[action];
    if (renderShutdown()) shutdown.disabled = !enabled || locked;
    check.hidden = !enabled || pending === null;
    check.disabled = busy;
    renderAsk();
    const text = message === "mediaLocked" ? lockedText() : language.text(info?.paused && pending === null ? "mediaStoppedByPC" : message);
    if (status.textContent !== text) status.textContent = text;
    status.hidden = !text;
    status.dataset.state = messageState;
  }

  async function loadIcon(id, tile, signal) {
    try {
      const response = await fetch("/api/media/apps/" + id + "/icon", {
        headers: { Authorization: "Bearer " + token() }, credentials: "omit", cache: "no-store", signal,
      });
      if (!response.ok || response.headers.get("Content-Type") !== "image/png") return;
      const blob = await response.blob();
      if (signal.aborted || appTiles.get(id) !== tile) return;
      tile.url = URL.createObjectURL(blob);
      tile.image.src = tile.url;
      tile.image.hidden = false;
      tile.initial.hidden = true;
    } catch {
      // Keep the initial visible while Windows has no icon for this entry.
    }
  }

  // Use the design's shortcut glyphs until the PC supplies a Windows icon.
  const shortcuts = new Map([
    ["vs code", "code"], ["visual studio code", "code"],
    ["terminal", "terminal"], ["windows terminal", "terminal"],
    ["trình duyệt", "browser"], ["browser", "browser"],
    ["thư mục", "folder"], ["folder", "folder"],
    ["claude", "claude"], ["slack", "slack"],
    ["ghi chú", "notes"], ["notes", "notes"], ["notepad", "notes"],
  ]);
  function shortcutIcon(initial, name, known) {
    const key = known || shortcuts.get(name.trim().toLowerCase());
    if (key) initial.dataset.icon = key;
    const glyph = key && get("icon-" + key)?.content;
    if (glyph) initial.append(glyph.cloneNode(true));
    else initial.textContent = key === "code" ? "VS" : key === "slack" ? "Sl" : [...name][0]?.toUpperCase() ?? "•";
  }

  function renderApps(enabled, locked) {
    const apps = enabled && Array.isArray(info?.apps) ? info.apps : null;
    appsCard.hidden = !enabled || !info;
    get("guide").disabled = !apps;
    add.hidden = !apps;
    add.querySelector("button").disabled = !apps;
    const key = JSON.stringify(apps);
    if (key !== renderedApps) {
      renderedApps = key;
      appsEmpty.hidden = Boolean(apps?.length);
      appsEmpty.textContent = apps ? language.text("mediaAppsEmpty") :
        (language.english ? "App launch is not permitted." : "PC chưa cấp quyền mở ứng dụng.");
      iconRequests?.abort();
      iconRequests = new AbortController();
      for (const tile of appTiles.values()) {
        if (tile.url) URL.revokeObjectURL(tile.url);
      }
      appTiles.clear();
      appsList.replaceChildren(...(apps ?? []).map((app) => {
        const row = document.createElement("li");
        const button = document.createElement("button");
        const image = document.createElement("img");
        const initial = document.createElement("span");
        const label = document.createElement("span");
        button.className = "media-app";
        button.type = "button";
        image.alt = "";
        image.hidden = true;
        initial.className = "media-app-initial";
        initial.setAttribute("aria-hidden", "true");
        shortcutIcon(initial, app.name, app.glyph);
        label.textContent = app.name;
        button.append(initial, image, label);
        if (app.color) initial.dataset.color = image.dataset.color = app.color;
        button.addEventListener("click", () => {
          if (button.disabled) return;
          if (app.confirm && !window.confirm((language.english ? "Run shortcut on the PC?\n" : "Chạy lối tắt trên PC?\n") + app.name)) return;
          return send("launch_app", app.id, Boolean(app.confirm));
        });
        row.append(button);
        const tile = { button, image, initial };
        appTiles.set(app.id, tile);
        // Key shortcuts only have their built-in picture.
        if (!app.glyph || app.glyph === "browser") void loadIcon(app.id, tile, iconRequests.signal);
        return row;
      }), add);
    }
    for (const tile of appTiles.values()) tile.button.disabled = locked || !enabled;
  }

  function schedule(delay = 0) {
    clearTimeout(poll);
    poll = null;
    if (visible && !document.hidden && connected && supported && !loading) {
      poll = setTimeout(refresh, delay);
    }
  }

  async function refresh() {
    if (!visible || !connected || busy) { schedule(3000); return; }
    loading = true;
    const version = generation;
    const lastAction = actionVersion;
    try {
      const { status, data } = await request("/api/media");
      if (version !== generation) return;
      if (status === 401) { unauthorized(); return; }
      if (status === 403 && data.error === "lan_required") {
        info = null;
        message = "mediaLAN";
        messageState = "error";
        return;
      }
      if (status !== 200 || !Number.isSafeInteger(data.next)) throw new Error("media status unavailable");
      if (lastAction !== actionVersion) return;
      info = data;
      shutdownEnds = data.shutdownIn > 0 ? Date.now() + data.shutdownIn * 1000 : 0;
      if (data.title) void loadCover(version);
      else clearCover();
      next = Math.max(next, data.next);
      if (message === "mediaOffline" || message === "mediaLAN") message = messageState = "";
    } catch {
      if (version === generation && info) delete info.title;
      if (version === generation && pending === null) {
        message = "mediaOffline";
        messageState = "error";
      }
    } finally {
      if (version === generation) {
        loading = false;
        render();
        schedule(3000);
      }
    }
  }

  async function send(action, appId, confirmed = false, position = 0, except) {
    if (!connected || !supported || !visible || document.hidden || busy || (action && (pending !== null || info?.paused))) return;
    const version = generation;
    const sequence = pending ?? next;
    pending = sequence;
    busy = true;
    actionVersion++;
    message = messageState = "";
    render();
    try {
      const { status, data } = action ? await request("/api/media/actions", { sequence, action, appId, confirmed, position, except }) :
        await request("/api/media/actions/" + sequence);
      if (version !== generation) return;
      if (status === 401) { unauthorized(); return; }
      if (status === 403 && data.error === "lan_required") {
        if (action) pending = null;
        info = null;
        message = "mediaLAN";
        messageState = "error";
        return;
      }
      if (!Number.isSafeInteger(data.next)) throw new Error("media receipt unavailable");
      if (data.result === "control_paused") {
        pending = null;
        if (info) info.paused = true;
        return;
      }
      if (data.result === "confirmation_required") {
        pending = null;
        message = "mediaConfirmRequired";
        messageState = "error";
        schedule();
        return;
      }
      if (status === 403 && data.result === "unavailable") {
        pending = null;
        message = "mediaFailed";
        messageState = "error";
        schedule();
        return;
      }
      const outcomes = {
        requested: "mediaRequested", volume_changed: "mediaAdjusted", unavailable: "mediaFailed",
        mute_changed: data.muted ? "mediaMuted" : "mediaUnmuted",
        mic_changed: data.micMuted ? "micMuted" : "micUnmuted",
        not_started: "mediaAgain", conflict: "mediaConflict", processing: "mediaPending",
        launch_requested: "mediaLaunchRequested", launch_failed: "mediaLaunchFailed", app_unavailable: "mediaAppUnavailable",
        captured: "mediaCaptured",
      };
      if (!Object.hasOwn(outcomes, data.result)) throw new Error("unknown media result");
      next = Math.max(next, data.next);
      if (data.result !== "processing") pending = null;
      if (data.result === "captured") {
        try { await showCapture(sequence, version); }
        catch { message = "mediaCaptureFailed"; messageState = "error"; return; }
      }
      if (data.result === "requested" && action === "system_shutdown") shutdownEnds = Date.now() + 30000;
      if (data.result === "requested" && action === "system_shutdown_later" && info) {
        const waited = (open?.scripts ?? []).filter(item => !ignored.has(item.id));
        info.shutdownWait = { count: waited.length + (open?.moreScripts || 0), scripts: waited.slice(0, 3) };
      }
      if (data.result === "requested" && action === "system_cancel_shutdown") {
        shutdownEnds = 0;
        if (info) delete info.shutdownWait;
      }
      if (info && Number.isInteger(data.volume)) info.volume = data.volume;
      if (info && typeof data.muted === "boolean") info.muted = data.muted;
      if (info && typeof data.micMuted === "boolean") info.micMuted = data.micMuted;
      message = data.result !== "requested" ? outcomes[data.result] :
        { system_cancel_shutdown: "mediaShutdownCancelled", system_shutdown_later: "mediaShutdownLater", system_lock: "mediaLocked" }[action] || outcomes.requested;
      if (message === "mediaLocked") {
        stopReading();
        open = null;
        void readOpen();
      }
      messageState = ["unavailable", "conflict", "launch_failed", "app_unavailable"].includes(data.result) ? "error" : "ready";
    } catch {
      if (version === generation) {
        message = "mediaPending";
        messageState = "error";
      }
    } finally {
      if (version === generation) {
        busy = false;
        render();
      }
    }
  }

  for (const [button, action] of [[previous, "previous"], [playPause, "play_pause"], [nextTrack, "next"],
    [volumeDown, "volume_down"], [volumeUp, "volume_up"]]) {
    button.addEventListener("click", () => { if (!button.disabled) return send(action); });
  }
  mute.addEventListener("click", () => { if (!mute.disabled) return send(info.muted ? "unmute" : "mute"); });
  document.querySelector("#mic-mute").addEventListener("click", () => {
    if (!document.querySelector("#mic-mute").disabled) return send(info.micMuted ? "mic_unmute" : "mic_mute");
  });
  for (const [id, action] of systemButtons) document.querySelector("#" + id).addEventListener("click", () => {
    if (document.querySelector("#" + id).disabled) return;
    if (action === "system_shutdown" && shutdown.dataset.cancel === "true") return send("system_cancel_shutdown");
    if (action === "system_shutdown" || action === "system_sleep") return ask(action);
    const confirm = action === "system_capture";
    if (confirm && !window.confirm(say("Chụp các màn hình máy tính?", "Capture the PC screens?"))) return;
    return send(action, undefined, confirm);
  });
  seek.addEventListener("change", () => { if (!seek.disabled) return send("seek", undefined, false, Number(seek.value)); });
  get("speaker").addEventListener("click", () => {
    const expanded = volume.dataset.adjust !== "true";
    volume.dataset.adjust = String(expanded);
    get("speaker").setAttribute("aria-expanded", String(expanded));
  });
  volumeSwipe.addEventListener("pointerdown", (event) => {
    if (!event.isPrimary || event.button !== 0 || volumeDown.disabled && volumeUp.disabled) return;
    swipe = { id: event.pointerId, x: event.clientX, y: event.clientY };
    volumeSwipe.setPointerCapture?.(event.pointerId);
  });
  volumeSwipe.addEventListener("pointerup", (event) => {
    if (!swipe || event.pointerId !== swipe.id) return;
    const dx = event.clientX - swipe.x, dy = event.clientY - swipe.y;
    swipe = null;
    if (Math.abs(dx) < 26 || Math.abs(dx) <= Math.abs(dy) * 1.25) return;
    const button = dx > 0 ? volumeUp : volumeDown;
    if (!button.disabled) return send(dx > 0 ? "volume_up" : "volume_down");
  });
  for (const event of ["pointercancel", "lostpointercapture"]) {
    volumeSwipe.addEventListener(event, ({ pointerId }) => { if (swipe?.id === pointerId) swipe = null; });
  }
  check.addEventListener("click", () => { if (pending !== null) return send(); });
  document.addEventListener("visibilitychange", () => schedule());
  language.onChange(render);
  render();
  return {
    // An open sheet keeps the page from being swiped away.
    get asking() { return sheet.open === true; },
    update(paired, capability) {
      const session = token();
      if (connected === paired && supported === capability && owner === session) return;
      // An interrupted command may already have run. On the same pairing,
      // allow only a receipt check until its outcome is known.
      if (!session || session !== owner) pending = null;
      owner = session;
      connected = paired;
      supported = capability;
      generation++;
      if (asked) sheet.close();
      clearCover();
      clearCapture();
      info = null;
      shutdownEnds = 0;
      swipe = null;
      next = 1;
      busy = loading = false;
      message = paired && capability && pending !== null ? "mediaPending" : "";
      messageState = message ? "error" : "";
      render();
      schedule();
    },
    setVisible(value) {
      if (visible === value) return;
      visible = value;
      if (!value) clearCover();
      if (!value && asked) sheet.close();
      swipe = null;
      schedule();
    },
  };
}
