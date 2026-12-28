"use strict";

const notice = document.querySelector("#notice");
const controls = document.querySelector("#controls");
const network = document.querySelector("#network");
const pair = document.querySelector("#pair");
const qr = document.querySelector("#qr");
const qrPlaceholder = document.querySelector("#qr-placeholder");
const qrTimer = document.querySelector("#qr-timer");
const qrTime = document.querySelector("#qr-time");
const qrProgress = document.querySelector("#qr-progress");
const help = document.querySelector("#pairing-help");
const devices = document.querySelector("#devices");
const empty = document.querySelector("#empty");
const keyboard = document.querySelector("#keyboard-status");
const enable = document.querySelector("#enable");
const quit = document.querySelector("#quit");
const outputLanguage = document.querySelector("#output-language");
const outputHint = document.querySelector("#output-hint");
const imageFolderForm = document.querySelector("#image-folder-form");
const imageFolder = document.querySelector("#image-folder");
const imageFolderStatus = document.querySelector("#image-folder-status");
const saveImageFolder = document.querySelector("#save-image-folder");
const renameDialog = document.querySelector("#rename-dialog");
const renameForm = document.querySelector("#rename-form");
const deviceName = document.querySelector("#device-name");
const renameError = document.querySelector("#rename-error");
const cancelRename = document.querySelector("#cancel-rename");
const saveName = document.querySelector("#save-name");
const versionStatus = document.querySelector("#version-status");
const updatePanel = document.querySelector("#update-panel");
const updateMessage = document.querySelector("#update-message");
const updateChanges = document.querySelector("#update-changes");
const updateDownload = document.querySelector("#update-download");
const language = pageLanguage({
  fromTime: ["Từ", "From"],
  toTime: ["đến", "to"],
  night: ["Chế độ đêm", "Night mode"],
  nightHint: ["Giảm sáng, đổi sang tông đỏ nhạt, ẩn giây của đồng hồ", "Dim the display, apply a red tint and hide seconds"],
  shift: ["Chống lưu ảnh màn hình", "Burn-in protection"],
  shiftHint: ["Dịch toàn bộ bố cục vài pixel mỗi 10 phút, hợp với màn OLED", "Shift the layout a few pixels every 10 minutes for OLED displays"],
  work: ["Làm việc", "Work"],
  evening: ["Buổi tối", "Evening"],
  weekend: ["Cuối tuần", "Weekend"],
  addSlot: ["+ Thêm khung giờ", "+ Add time slot"],
  profiles: ["Tự đổi profile theo lịch", "Switch profiles on a schedule"],
  profilesHint: ["Mỗi profile là một bộ bố cục riêng", "Each profile has its own layouts"],
  connection: ["Kết nối", "Connection"],
  receiveMode: ["Cách điện thoại nhận dữ liệu", "How the phone receives data"],
  lan: ["Mạng nội bộ (LAN)", "Local network (LAN)"],
  lanHint: ["Nhanh nhất, chỉ khi cùng Wi-Fi", "Fastest, requires the same Wi-Fi"],
  relay: ["Qua Internet (relay)", "Over the internet (relay)"],
  relayHint: ["Chưa hỗ trợ", "Not supported"],
  remotePhone: ["Điều khiển từ điện thoại", "Control from phone"],
  remotePhoneHint: ["Bấm Pomodoro, làm mới, đổi trang", "Tap Pomodoro, refresh or switch pages"],
  cache: ["Lưu bản sao ngoại tuyến", "Save offline copy"],
  cacheHint: ["Hiện số liệu cuối khi mất kết nối", "Show last readings when offline"],
  sleep: ["Tắt để màn hình tự tắt theo hệ thống", "Turn off to use the system timer"],
  landscapeHint: ["Khoá ngang để dashboard không xoay khi cầm lên", "Keep the dashboard in landscape when you pick up the phone"],
  lightHint: ["Ghi đè độ sáng hệ thống khi mở dashboard", "Override system brightness on the dashboard"],

  design: ["Thiết kế", "Design"],
  layout: ["Bố cục màn hình", "Screen layout"],
  data: ["Dữ liệu", "Data"],
  sources: ["Nguồn dữ liệu", "Data sources"],
  alerts: ["Cảnh báo & tự động", "Alerts & automation"],
  control: ["Điều khiển & chia sẻ", "Control & sharing"],
  remote: ["Điều khiển từ xa", "Remote control"],
  inbox: ["Hộp nhận & chia sẻ", "Inbox & sharing"],
  system: ["Hệ thống", "System"],
  devices: ["Thiết bị", "Devices"],
  settings: ["Cài đặt", "Settings"],
  studio: ["Cấu hình dashboard", "Dashboard settings"],
  mainPhone: ["Điện thoại chính", "Primary phone"],
  online: ["Trực tuyến", "Online"],
  offline: ["Ngoại tuyến", "Offline"],
  noConnection: ["Chưa kết nối", "Not connected"],
  security: ["Bảo mật", "Security"],
  settingsHint: ["Quyền nhập liệu, ngôn ngữ đầu ra và thư mục nhận tệp trên máy tính này.", "Typing permissions, output language and receiving folder on this computer."],
  devicesHint: ["Điện thoại đã ghép đôi và quyền truy cập trên máy tính này.", "Paired phones and access permissions on this computer."],
  keyboardAccess: ["Quyền nhập liệu trên máy tính", "Typing permissions on this computer"],
  unsupported: ["Chưa hỗ trợ", "Not supported"],
  orientation: ["Hướng màn hình", "Orientation"],
  landscape: ["Ngang", "Landscape"],
  opposite: ["Ngang ngược", "Reverse landscape"],
  auto: ["Tự xoay", "Auto-rotate"],
  display: ["Hiển thị", "Display"],
  brightness: ["Độ sáng ban ngày", "Daytime brightness"],
  charging: ["Luôn sáng khi đang sạc", "Keep awake while charging"],

  quit: ["Thoát", "Quit"],
  updateTitle: ["Có phiên bản mới", "Update available"],
  updateChanges: ["Xem thay đổi", "View changes"],
  updateDownload: ["Tải cập nhật", "Download update"],
  updateManual: ["Tải bản mới, thoát StatHop rồi thay bản cũ và mở lại.", "Download the update, quit StatHop, replace the old version and reopen it."],
  updateAvailable: ["Đã có StatHop {version}.", "StatHop {version} is available."],
  updateRunning: ["Đang dùng StatHop {version}.", "Running StatHop {version}."],
  updateChecking: ["StatHop {version} · Đang kiểm tra phiên bản…", "StatHop {version} · Checking for updates…"],
  updateCurrent: ["StatHop {version} · Chưa có bản cập nhật mới.", "StatHop {version} · No newer update available."],
  updateUnavailable: ["StatHop {version} · Chưa kiểm tra được bản mới. Sẽ thử lại khi mở ứng dụng.", "StatHop {version} · Could not check for updates. Will retry next launch."],
  updateDevelopment: ["StatHop · Bản phát triển", "StatHop · Development build"],
  connecting: ["Đang kết nối với StatHop…", "Connecting to StatHop…"],
  pairing: ["Ghép đôi điện thoại", "Pair a phone"],
  network: ["Mạng máy tính", "Computer network"],
  createQR: ["Tạo mã QR", "Create QR code"],
  newQR: ["Tạo mã mới", "Create new code"],
  noNetwork: ["Chưa có mạng nội bộ", "No local network"],
  checkNetwork: ["Kiểm tra lại", "Check again"],
  qrExpired: ["Mã QR đã hết hạn", "The QR code expired"],
  qrUsed: ["Đã ghép đôi", "Paired"],
  qrValid: ["Mã còn hiệu lực", "Code expires in"],
  openCamera: ["Mở Camera trên điện thoại.", "Open the camera on your phone."],
  aimCamera: ["Hướng camera vào mã QR.", "Point the camera at the QR code."],
  openLink: ["Chạm liên kết để mở StatHop trong trình duyệt.", "Tap the link to open StatHop in your browser."],
  qrAlt: ["Mã QR ghép đôi", "Pairing QR code"],
  scanQR: [
    "Dùng camera điện thoại quét mã. Mỗi mã dùng một lần trong hai phút.",
    "Scan the code with your phone camera. Each code can be used once within two minutes.",
  ],
  typedOpen: ["Không quét được? Gõ địa chỉ này vào trình duyệt trên điện thoại", "Can’t scan? Type this address into the browser on the phone"],
  typedEnter: ["rồi nhập mã", "then enter the code"],
  nextQR: ["Bấm Tạo mã QR để ghép đôi điện thoại tiếp theo.", "Click Create QR code to pair another phone."],
  connectNetwork: [
    "Kết nối máy tính vào mạng nội bộ rồi bấm Tạo mã QR.",
    "Connect this computer to your local network, then click Create QR code.",
  ],
  privacy: ["Kết nối điện thoại và máy tính vào cùng mạng Wi-Fi hoặc mạng nội bộ tin cậy.", "Connect your phone and computer to the same trusted local network."],
  pairedPhones: ["Điện thoại đã ghép đôi", "Paired phones"],
  noPhones: ["Chưa có điện thoại nào.", "No phones paired."],
  typingHint: [
    "Đặt con trỏ vào ô bạn muốn nhập trên máy tính trước khi chạm Gửi trên điện thoại.",
    "Place the text cursor in the destination field before tapping Send on your phone.",
  ],
  disconnect: ["Ngắt kết nối", "Disconnect"],
  rename: ["Đổi tên", "Rename"],
  renamePhone: ["Đổi tên điện thoại", "Rename phone"],
  phoneName: ["Tên điện thoại", "Phone name"],
  cancel: ["Hủy", "Cancel"],
  save: ["Lưu", "Save"],
  typing: ["Nhập liệu trên máy tính", "Typing on this computer"],
  allowTyping: ["Cho phép nhập liệu", "Allow typing"],
  outputLanguage: ["Ngôn ngữ đầu ra", "Output language"],
  outputOriginal: ["Giữ nguyên", "Original"],
  outputOffline: [
    "Đang chờ LibreTranslate tại {address}.",
    "Waiting for LibreTranslate at {address}.",
  ],
  outputNoModels: ["Nạp mô hình dịch trong LibreTranslate.", "Load translation models in LibreTranslate."],
  outputMissing: ["Nạp lại mô hình cho ngôn ngữ đã chọn.", "Reload the model for the selected language."],
  outputUnavailable: [" · Chưa sẵn sàng", " · Unavailable"],
  invalidOutputLanguage: ["Chọn một ngôn ngữ đầu ra đang có.", "Select an available output language."],
  imageFolder: ["Thư mục nhận tệp", "Receiving folder"],
  imageFolderPath: ["Đường dẫn thư mục trên máy tính", "Folder path on this computer"],
  invalidImageFolder: ["Chọn đường dẫn tuyệt đối tới một thư mục đang có.", "Enter an absolute path to an existing folder."],
  imageFolderSaved: ["Đã lưu thư mục nhận tệp.", "Receiving folder saved."],
  openPanel: [
    "Mở lại StatHop để vào bảng điều khiển. Nếu chạy từ Terminal, dùng địa chỉ StatHop in ra.",
    "Open StatHop again to access the control panel. If you launched it from Terminal, use the address it printed.",
  ],
  requestFailed: ["Yêu cầu chưa hoàn tất. Hãy thử lại.", "The request could not be completed. Try again."],
  networkInUse: [
    "Ngắt các điện thoại đang ghép đôi trước khi đổi mạng.",
    "Disconnect the paired phones before switching networks.",
  ],
  networkRequired: [
    "Hãy kết nối máy tính vào mạng nội bộ rồi tạo mã mới.",
    "Connect this computer to your local network and create a new code.",
  ],
  networkChanged: ["Địa chỉ mạng đã đổi. Hãy chọn lại mạng.", "The network address has changed. Select the network again."],
  siteTLSInvalid: ["Không đọc được cấu hình HTTPS của PC.", "The HTTPS configuration on this PC could not be read."],
  networkUnavailable: [
    "Không mở được kết nối LAN. Hãy chọn lại mạng.",
    "Could not open the local network connection. Select the network again.",
  ],
  qrFailed: ["Không tạo được mã QR. Hãy thử lại.", "Could not create the QR code. Try again."],
  invalidName: ["Nhập tên trên một dòng, tối đa 40 ký tự.", "Enter a name on one line, up to 40 characters."],
  deviceMissing: ["Điện thoại này đã ngắt kết nối.", "This phone has disconnected."],
  stopped: ["StatHop đã thoát.", "StatHop has quit."],
});

function showPage(settings) {
  for (const page of ["devices", "settings"]) {
    const current = (page === "settings") === settings;
    const tab = document.querySelector("#" + page + "-tab");
    if (current) tab.setAttribute("aria-current", "page");
    else tab.removeAttribute("aria-current");
    document.querySelector("#" + page + "-header").hidden = !current;
    document.querySelector("#" + page + "-page").hidden = !current;
  }
}
document.querySelector("#settings-tab").addEventListener("click", () => showPage(true));
document.querySelector("#devices-tab").addEventListener("click", () => showPage(false));

const storageKey = "stathop-desktop";
const fragment = location.hash.slice(1);
let token = fragment;
try {
  if (fragment) sessionStorage.setItem(storageKey, fragment);
  else token = sessionStorage.getItem(storageKey) || "";
} catch {
  // The active page can keep its authorization in memory.
}

let working = false;
let stopped = false;
let networksShown = "";
let devicesShown = "";
let outputShown = "";
let refreshController;
let currentState;
let noticeKey = "connecting";
let renameTarget;
let imageFolderKey = "";
let imageFolderShown;

async function request(path, body, signal) {
  const headers = { Authorization: "Bearer " + token };
  if (body !== undefined) headers["Content-Type"] = "application/json";
  const response = await fetch(path, {
    method: body === undefined ? "GET" : "POST",
    body: body === undefined ? undefined : JSON.stringify(body),
    headers,
    cache: "no-store",
    credentials: "omit",
    signal,
  });
  if (response.status === 401) throw new Error("openPanel");
  if (!response.ok) {
    if (response.headers.get("Content-Type")?.includes("application/json")) {
      throw new Error((await response.json()).error);
    }
    throw new Error("requestFailed");
  }
  if (response.status !== 204) return response.json();
}

function errorText(key) {
  return language.text(key) || language.text("requestFailed");
}

function showNotice(key) {
  noticeKey = key;
  notice.textContent = key ? errorText(key) : "";
}

function render(state) {
  currentState = state;
  renderUpdate(state.update);
  const options = state.networks || [];
  const connected = state.devices || [];
  const networkKey = JSON.stringify(options);
  if (networkKey !== networksShown) {
    networksShown = networkKey;
    network.replaceChildren(...options.map(({ ip, label }) => new Option(label, ip)));
  }
  if (options.some(({ ip }) => ip === state.selected)) network.value = state.selected;
  network.disabled = connected.length > 0 || !options.length;

  if (state.qr) {
    if (qr.getAttribute("src") !== state.qr) qr.setAttribute("src", state.qr);
  } else {
    qr.removeAttribute("src");
  }
  qr.hidden = !state.qr;
  qr.alt = language.text("qrAlt");
  qrPlaceholder.hidden = Boolean(state.qr);
  qrPlaceholder.dataset.state = !options.length || state.qrExpired ? "warning" : connected.length ? "ready" : "";
  qrPlaceholder.textContent = language.text(!options.length ? "noNetwork" : state.qrExpired ? "qrExpired" : connected.length ? "qrUsed" : "pairing");
  qrTimer.hidden = !state.qr || !state.qrSeconds;
  if (!qrTimer.hidden) {
    const seconds = state.qrSeconds;
    qrProgress.value = seconds;
    qrTime.textContent = Math.floor(seconds / 60) + ":" + String(seconds % 60).padStart(2, "0");
  }
  document.querySelector("#typed").hidden = !state.typedCode;
  document.querySelector("#typed-address").textContent = state.typedAddress || "";
  document.querySelector("#typed-code").textContent = state.typedCode ? state.typedCode.slice(0, 3) + " " + state.typedCode.slice(3) : "";
  pair.textContent = language.text(!options.length ? "checkNetwork" : state.qr || state.qrExpired ? "newQR" : "createQR");
  help.textContent = language.text(state.qr ? "scanQR" : options.length ? "nextQR" : "connectNetwork");

  const primary = connected.find(phone => state.online?.[phone.ID]) || connected[0];
  const presence = document.querySelector("#presence");
  document.querySelector("#name").textContent = (language.english && primary?.LabelEN) || primary?.Label || language.text("mainPhone");
  presence.dataset.online = String(Boolean(primary && state.online?.[primary.ID]));
  presence.textContent = language.text(!primary ? "noConnection" : state.online?.[primary.ID] ? "online" : "offline");

  const deviceKey = JSON.stringify([state.generation, language.english, connected, state.access, state.online]);
  if (deviceKey !== devicesShown) {
    devicesShown = deviceKey;
    devices.replaceChildren(...connected.map(({ ID, Label, LabelEN }) => {
      const label = (language.english && LabelEN) || Label;
      const item = document.createElement("li");
      item.className = "sv-card";
      item.dataset.online = String(Boolean(state.online?.[ID]));
      const status = document.createElement("small");
      status.textContent = language.text(state.online?.[ID] ? "online" : "offline");
      const name = document.createElement("strong");
      const actions = document.createElement("div");
      name.textContent = label;
      name.dir = "auto";
      actions.className = "actions";
      const rename = document.createElement("button");
      rename.type = "button";
      rename.className = "secondary";
      rename.textContent = language.text("rename");
      rename.setAttribute("aria-label", rename.textContent + " · " + label);
      rename.addEventListener("click", () => openRename(ID, state.generation, label));
      const remove = document.createElement("button");
      remove.type = "button";
      remove.className = "secondary";
      remove.textContent = language.text("disconnect");
      remove.setAttribute("aria-label", remove.textContent + " · " + label);
      remove.addEventListener("click", () => action("/api/disconnect", { id: ID, generation: state.generation }));
      actions.append(rename, remove);
      if (state.access && state.access[ID] !== undefined) {
        const scope = document.createElement("select");
        scope.setAttribute("aria-label", (language.english ? "Phone permissions" : "Quyền điện thoại") + " · " + label);
        for (const [value,vi,en] of [[0,"Tạm khóa","Paused"],[2,"Chỉ gửi tệp vào thư mục","Files to folder only"],[4,"Chỉ nhập liệu","Text input only"],[6,"Nhập liệu và gửi tệp","Text and files"]]) scope.append(new Option(language.english ? en : vi,String(value)));
        scope.value = String(state.access[ID]);
        scope.addEventListener("change", async () => {
          scope.disabled = true;
          if (!await action("/api/access", {id:ID, generation:state.generation, access:Number(scope.value)})) {
            scope.value = String(state.access[ID]);
          }
          scope.disabled = false;
        });
        actions.append(scope);
      }
      item.append(name, status, actions);
      return item;
    }));
  }
  empty.hidden = connected.length > 0;
  const keyboardMessage = state.keyboard.message[language.english ? "en" : "vi"];
  if (keyboard.textContent !== keyboardMessage) keyboard.textContent = keyboardMessage;
  keyboard.dataset.state = state.keyboard.ready ? "ready" : "warning";
  enable.hidden = !state.canEnable || state.keyboard.ready;
  renderOutput(state);
  if (imageFolderShown !== state.imageFolder) {
    imageFolderShown = state.imageFolder;
    imageFolder.value = state.imageFolder || "";
  }
  controls.hidden = false;
  quit.disabled = false;
}

function renderUpdate(update) {
  const messages = {
    checking: "updateChecking", current: "updateCurrent", unavailable: "updateUnavailable",
    development: "updateDevelopment", available: "updateRunning",
  };
  const key = messages[update?.state];
  versionStatus.textContent = key ? language.text(key).replace("{version}", update.currentVersion) : "";
  versionStatus.hidden = !key;
  const available = update?.state === "available" && update.releaseUrl && update.downloadUrl;
  updatePanel.hidden = !available;
  if (available) {
    updateMessage.textContent = language.text("updateAvailable").replace("{version}", update.latestVersion);
    updateChanges.setAttribute("href", update.releaseUrl);
    updateDownload.setAttribute("href", update.downloadUrl);
  } else {
    updateMessage.textContent = "";
    updateChanges.removeAttribute("href");
    updateDownload.removeAttribute("href");
  }
}

function renderOutput(state) {
  const options = state.outputOptions || [];
  const key = JSON.stringify([language.english, options]);
  if (outputShown !== key) {
    outputShown = key;
    outputLanguage.replaceChildren(
      new Option(language.text("outputOriginal"), "original"),
      ...options.map(({ code, name, nameVi, unavailable }) => {
        let label = (!language.english && nameVi) || name;
        if (unavailable) label += language.text("outputUnavailable");
        const option = new Option(label, code);
        option.disabled = Boolean(unavailable);
        return option;
      }),
    );
  }
  outputLanguage.value = state.outputLanguage;
  let hint = "";
  if (!state.translationOnline) hint = "outputOffline";
  else if (options.some(({ unavailable }) => unavailable)) hint = "outputMissing";
  else if (options.length === 0) hint = "outputNoModels";
  const text = language.text(hint).replace("{address}", state.translationAddress);
  if (outputHint.textContent !== text) outputHint.textContent = text;
  outputHint.hidden = !hint;
}

async function refresh() {
  if (working || stopped || refreshController) return;
  const controller = new AbortController();
  refreshController = controller;
  try {
    const state = await request("/api/state", undefined, controller.signal);
    if (controller.signal.aborted) return;
    render(state);
    if (noticeKey === "connecting" || noticeKey === "requestFailed") showNotice("");
    if (fragment && location.hash) history.replaceState(null, "", "/");
  } catch (error) {
    if (!controller.signal.aborted) showNotice(error.message);
  } finally {
    refreshController = undefined;
  }
}

async function action(path, body = {}, onError = showNotice) {
  if (working || stopped) return false;
  working = true;
  refreshController?.abort();
  pair.disabled = true;
  enable.disabled = true;
  outputLanguage.disabled = true;
  quit.disabled = true;
  showNotice("");
  try {
    await request(path, body);
    if (path === "/api/quit") {
      stopped = true;
      controls.hidden = true;
      network.disabled = true;
      showNotice("stopped");
      return true;
    }
    render(await request("/api/state"));
    return true;
  } catch (error) {
    onError(error.message);
    return false;
  } finally {
    working = false;
    pair.disabled = false;
    enable.disabled = false;
    outputLanguage.disabled = stopped;
    quit.disabled = stopped;
  }
}

function openRename(id, generation, name) {
  renameTarget = { id, generation };
  renameError.textContent = "";
  deviceName.value = name;
  renameDialog.showModal();
  deviceName.select();
}

renameForm.addEventListener("submit", async (event) => {
  event.preventDefault();
  if (working) return;
  renameError.textContent = "";
  saveName.disabled = true;
  const saved = await action("/api/rename", { ...renameTarget, name: deviceName.value }, (key) => {
    renameError.textContent = errorText(key);
  });
  saveName.disabled = false;
  if (saved) renameDialog.close();
});
cancelRename.addEventListener("click", () => renameDialog.close());
imageFolderForm.addEventListener("submit", async (event) => {
  event.preventDefault();
  if (working) return;
  saveImageFolder.disabled = true;
  imageFolderKey = "";
  imageFolderStatus.textContent = "";
  const saved = await action("/api/image-folder", { path: imageFolder.value }, (key) => {
    imageFolderKey = key;
  });
  if (saved) {
    imageFolder.value = currentState.imageFolder;
    imageFolderKey = "imageFolderSaved";
  }
  imageFolderStatus.textContent = errorText(imageFolderKey);
  saveImageFolder.disabled = false;
});
pair.addEventListener("click", () => action("/api/pair", { ip: "" }));
network.addEventListener("change", () => action("/api/pair", { ip: network.value }));
enable.addEventListener("click", () => action("/api/enable"));
outputLanguage.addEventListener("change", async () => {
  if (!await action("/api/output-language", { language: outputLanguage.value })) {
    outputLanguage.value = currentState.outputLanguage;
  }
});
quit.addEventListener("click", () => action("/api/quit"));
language.onChange(() => {
  showNotice(noticeKey);
  imageFolderStatus.textContent = imageFolderKey ? errorText(imageFolderKey) : "";
  if (currentState && !stopped) render(currentState);
});

if (token) {
  showNotice("connecting");
  refresh();
  setInterval(() => { if (!document.hidden) refresh(); }, 2000);
  document.addEventListener("visibilitychange", () => { if (!document.hidden) refresh(); });
} else {
  showNotice("openPanel");
}
