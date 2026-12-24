"use strict";

const remotePhone = byID("remote-phone");
let remoteControl, remoteGeneration, remoteOptions;

function renderRemoteControl(state, generation) {
  renderPhoneMic(state?.Mic);
  renderScreenView(state?.Screen);
  remoteControl = state || { Phones: [], Border: true, IdleMinutes: 10 };
  const phones = remoteControl.Phones;
  const options = phones.map(phone => [phone.Key, phone.Name + (phone.Online ? "" : " · " + studioText("Ngoại tuyến"))]);
  const signature = JSON.stringify([studioEnglish, options]);
  const selected = remotePhone.value;
  if (remoteOptions !== signature || remoteGeneration !== generation) {
    const keepSelection = remoteGeneration === generation || selected.startsWith("phone:");
    remoteOptions = signature;
    remoteGeneration = generation;
    remotePhone.replaceChildren(...(options.length ? options.map(([key, label]) => new Option(label, key)) :
      [new Option(studioText("Chưa ghép thiết bị"), "")]));
    const available = phones.find(phone => keepSelection && phone.Key === selected) ||
      phones.find(phone => phone.Trackpad || phone.MediaAction || phone.Screen) || phones.find(phone => phone.Online) || phones[0];
    remotePhone.value = available?.Key || "";
  }
  remotePhone.disabled = !phones.length;
  byID("remote-border").checked = remoteControl.Border;
  byID("remote-idle").value = String(remoteControl.IdleMinutes);
  const trackpad = remoteControl.Trackpad || {speed:2, naturalScroll:true, twoFinger:"right", swipeHorizontal:"off", swipeUp:"off", holdDrag:true};
  for (const [id,key] of [["remote-track-acceleration","acceleration"],["remote-track-natural","naturalScroll"],["remote-track-vibrate","vibrate"]]) byID(id).checked = Boolean(trackpad[key]);
  for (const [id,key] of [["remote-track-two","twoFinger"],["remote-track-horizontal","swipeHorizontal"],["remote-track-up","swipeUp"],["remote-track-hold","holdDrag"]]) byID(id).value = String(trackpad[key]);
  if (document.activeElement !== byID("remote-track-speed")) byID("remote-track-speed").value = String(trackpad.speed);
  byID("remote-track-speed-value").value = Number(byID("remote-track-speed").value).toFixed(1) + "×";
  for (const [id, value, choices] of [["remote-media-source", remoteControl.MediaSource, remoteControl.MediaSources], ["remote-media-device", remoteControl.MediaDevice, remoteControl.MediaDevices]]) {
    const select = byID(id), selected = value || "";
    const entries = choices || [];
    const signature = JSON.stringify([selected, entries, studioEnglish]);
    if (select.dataset.signature !== signature) {
      select.dataset.signature = signature;
      const options = [new Option(studioText("Theo hệ thống"), ""), ...entries.map(item => new Option(item.Name, item.ID))];
      if (selected && !entries.some(item => item.ID === selected)) options.push(new Option(selected + " · " + studioText("Ngoại tuyến"), selected));
      select.replaceChildren(...options);
      select.value = selected;
    }
  }
  byID("remote-media-cover").checked = Boolean(remoteControl.MediaCover);
  for (const el of document.querySelectorAll("[data-system-setting]")) {
    const name = el.dataset.systemSetting, value = remoteControl.System?.[name];
    el.checked = ["system_mute", "system_mic"].includes(name) ? value !== false : Boolean(value);
  }
  const feedback = byID("remote-feedback");
  if (feedback.textContent !== (remoteControl.Feedback || "")) feedback.textContent = remoteControl.Feedback || "";
  feedback.hidden = !remoteControl.Feedback;
  renderRemoteSelection();
}

function renderPhoneMic(mic) {
  const status = mic?.Status || "";
  const active = ["starting", "waiting", "live", "reconnecting"].includes(status);
  const labels = {
    starting: "Đang chuẩn bị bộ nhận Mic…",
    waiting: "Quét mã hoặc dán liên kết vào StatHop Mic. Mã dùng cho một điện thoại và hết hạn sau 5 phút.",
    live: "Đang nhận âm thanh từ điện thoại.",
    reconnecting: "Mất kết nối với điện thoại. Mic sẽ tự nối lại nếu điện thoại quay lại trong 2 phút.",
    network: "Chưa mở được bộ nhận Mic. Kiểm tra kết nối LAN của PC.",
    cable: "PC chưa có CABLE Input của VB-CABLE.",
    audio: "Không mở được CABLE Input. Kiểm tra thiết bị âm thanh trên PC.",
    expired: "Mã kết nối Mic đã hết hạn.",
    ended: "Điện thoại đã ngắt Mic.",
    error: "Kết nối Mic bị gián đoạn. Hãy tạo mã mới.",
  };
  byID("remote-mic-start").hidden = active;
  byID("remote-mic-stop").hidden = !active;
  byID("remote-mic-status").textContent = labels[status] ? studioText(labels[status]) : "";
  const qr = byID("remote-mic-qr");
  if (status === "waiting" && mic.QR) {
    const url = "data:image/png;base64," + mic.QR;
    if (qr.getAttribute("src") !== url) qr.src = url;
    byID("remote-mic-pair").hidden = false;
  } else {
    qr.removeAttribute("src");
    byID("remote-mic-pair").hidden = true;
  }
  byID("remote-mic-copy").textContent = studioText(mic?.Copied ? "Đã sao chép liên kết Mic" : "Sao chép liên kết Mic");
}

const screenChoices = [["remote-screen-rights", "viewOnly"], ["remote-screen-ask", "alwaysAsk"], ["remote-screen-idle", "idle"], ["remote-screen-detail", "detail"]];
let screenView = {};

function renderScreenView(state) {
  screenView = state || { idleMinutes: 5 };
  const on = Boolean(screenView.enabled), trusted = screenView.Trusted || [];
  byID("remote-screen-enabled").checked = on;
  byID("remote-screen-options").dataset.off = String(!on);
  byID("remote-screen-note").textContent = studioText(on ?
    "Hình được mã hóa và chỉ đi trong mạng của bạn. Viền xanh và nút Dừng hiện trên màn hình khi có điện thoại đang xem." :
    "Đang tắt. Không điện thoại nào xem được màn hình máy tính này.");
  const values = { viewOnly: String(Boolean(screenView.viewOnly)), alwaysAsk: String(Boolean(screenView.alwaysAsk)),
    idle: String(screenView.idleMinutes), detail: screenView.detail || "" };
  for (const [id, key] of screenChoices) {
    byID(id).value = values[key];
    byID(id).disabled = !on;
  }
  byID("remote-screen-trusted").textContent = trusted.length ? trusted.join(", ") : studioText("Chưa có điện thoại nào");
  byID("remote-screen-forget").disabled = !trusted.length;
  const viewer = byID("remote-screen-viewer");
  viewer.textContent = screenView.Viewer ? screenView.Viewer + studioText(" đang xem") : "";
  viewer.hidden = byID("remote-screen-stop").hidden = !screenView.Viewer;
}

function selectedRemotePhone() {
  return remoteControl?.Phones.find(phone => phone.Key === remotePhone.value);
}

function renderRemoteSelection() {
  const phone = selectedRemotePhone();
  const active = phone?.Trackpad || phone?.MediaAction || phone?.Screen;
  const granted = Number(!!phone?.Pointer) + Number(!!phone?.Media) + Number(!!phone?.Apps);
  const status = !phone ? "Chưa chọn điện thoại" : phone.Paused ? "Đã dừng trên PC" :
    active ? "Đang điều khiển" : !phone.Online ? "Ngoại tuyến" : !granted ? "Chưa cấp quyền điều khiển" :
    phone.IdleStopped ? "Trackpad đã tự ngắt" : "Sẵn sàng điều khiển";
  setField("controlStatus", studioText(status), Boolean(active || phone?.Online && granted && !phone.Paused && !phone.IdleStopped));
  const expiry = byID("remote-expiry");
  const session = phone?.ID ? studioText("Phiên ghép đôi còn ") + phone.Expires : "";
  if (expiry.textContent !== session) expiry.textContent = session;
  byID("device-access").disabled = !phone?.ID;
  byID("device-access").title = phone?.Name || "";
  byID("access-dot").dataset.level = granted === 3 ? "full" : granted ? "some" : "none";
  byID("remote-stop").hidden = !!phone?.Paused;
  byID("remote-stop").disabled = !phone?.ID || !granted;
  byID("remote-resume").hidden = !phone?.Paused;
  byID("remote-resume").disabled = !phone?.ID;
  byID("remote-permissions").hidden = !phone;
  for (const [id, label, allowed] of [["remote-pointer", "Chuột", phone?.Pointer], ["remote-media", "Media", phone?.Media], ["remote-apps", "Mở ứng dụng", phone?.Apps]]) {
    const chip = byID(id);
    const value = studioText(label) + " · " + studioText(allowed ? "Đã cấp" : "Chưa cấp");
    if (chip.textContent !== value) chip.textContent = value;
    chip.dataset.available = String(Boolean(allowed));
  }
  const others = remoteControl.Phones.filter(item => item.Key !== phone?.Key && (item.Trackpad || item.MediaAction || item.Screen));
  const otherStatus = byID("remote-active");
  const otherText = others.length ? studioText("Đang điều khiển · ") + others.map(item => item.Name).join(", ") : "";
  if (otherStatus.textContent !== otherText) otherStatus.textContent = otherText;
  otherStatus.hidden = !otherText;
  byID("remote-detail").hidden = !phone && !otherText;
}

remotePhone.addEventListener("change", renderRemoteSelection);
for (const command of ["mic-start", "mic-stop", "mic-copy"]) {
  byID("remote-" + command).addEventListener("click", () => action(command));
}
for (const [id, command] of [["device-access", "access"], ["remote-stop", "remote-pause"], ["remote-resume", "remote-resume"]]) {
  byID(id).addEventListener("click", () => {
    const phone = selectedRemotePhone();
    if (phone?.ID) action(command, phone.ID);
  });
}
byID("remote-screen-stop").addEventListener("click", () => action("screen-stop"));
byID("remote-screen-forget").addEventListener("click", () => action("screen-forget"));
byID("remote-screen-enabled").addEventListener("change", event => {
  const value = event.target.checked;
  event.target.checked = Boolean(screenView.enabled);
  action("screen-setting", 0, "", { Key: "enabled", Value: String(value) });
});
for (const [id, key] of screenChoices) {
  byID(id).addEventListener("change", event => action("screen-setting", 0, "", { Key: key, Value: event.target.value }));
}
byID("remote-border").addEventListener("change", event => {
  const el = event.target;
  const value = el.checked ? "on" : "off";
  el.checked = remoteControl.Border;
  action("remote-border", 0, "", { Value: value });
});
byID("remote-idle").addEventListener("change", event => {
  const el = event.target;
  const value = el.value;
  el.value = String(remoteControl.IdleMinutes);
  action("remote-idle", 0, "", { Value: value });
});
for (const [id,key] of [["remote-track-speed","speed"],["remote-track-acceleration","acceleration"],["remote-track-natural","naturalScroll"],["remote-track-vibrate","vibrate"],["remote-track-two","twoFinger"],["remote-track-horizontal","swipeHorizontal"],["remote-track-up","swipeUp"],["remote-track-hold","holdDrag"]]) {
  const el = byID(id);
  el.addEventListener("change", () => action("trackpad-setting", 0, "", {Key:key, Value:el.type === "checkbox" ? String(el.checked) : el.value}));
}
byID("remote-track-speed").addEventListener("input", event => { byID("remote-track-speed-value").value = Number(event.target.value).toFixed(1) + "×"; });
for (const [id,key] of [["remote-media-source","source"],["remote-media-device","device"]]) {
  byID(id).addEventListener("change", event => action("media-setting", 0, "", {Key:key, Value:event.target.value}));
}
byID("remote-media-cover").addEventListener("change", event => action("media-setting", 0, "", {Key:"cover", Value:String(event.target.checked)}));
for (const el of document.querySelectorAll("[data-system-setting]")) el.addEventListener("change", () => action("system-setting", 0, "", {Key:el.dataset.systemSetting, Value:String(el.checked)}));

// Last script on the page: every label exists and the saved language shows before the first Go snapshot.
const applyStudioLanguage = bindStudioLabels();
applyStudioLanguage(document.documentElement.lang === "en");
