"use strict";

const { webview } = window.chrome;
const nonce = document.currentScript.nonce;
const byID = id => document.getElementById(id);
let generation = 0;
let expires = 0;
let devices = [];

const pairProfiles = {
  full: "Cho điện thoại của bạn: gõ chữ, điều khiển, xem Tổng quan và gửi nhận tệp.",
  view: "Xem Tổng quan, sửa được lịch và danh sách coin. Không gõ chữ, điều khiển hay gửi tệp.",
  remote: "Di chuột và điều khiển nhạc. Muốn xem màn hình phải hỏi trên PC. Không gõ chữ, mở ứng dụng, gửi tệp hay tắt máy.",
  files: "Cho điện thoại của người khác. Không gõ chữ, điều khiển hay xem Tổng quan, và không được ghi nhớ.",
};

function action(Action, ID = 0, Page = "", extra = {}, files) {
  const message = JSON.stringify({...extra, Nonce: nonce, Action, ID, Page, Generation: generation});
  if (files) webview.postMessageWithAdditionalObjects(message, files);
  else webview.postMessage(message);
}

function selectedDevice() {
  const current = byID("picked").value;
  const device = devices.find(phone => String(phone.ID) === current);
  byID("name").textContent = device?.Name || studioText("Chưa ghép thiết bị");
  byID("presence").textContent = device?.Online ? studioText("Đã kết nối · LAN") : studioText("Chưa kết nối");
  byID("presence").dataset.online = String(!!device?.Online);
  for (const card of document.querySelectorAll(".device")) {
    card.classList.toggle("selected", card.dataset.id === current);
  }
}

function renderDevices(phones) {
  const picker = byID("picked");
  const selected = picker.value;
  if (picker.dataset.lang === document.documentElement.lang && JSON.stringify(devices) === JSON.stringify(phones)) return;
  picker.dataset.lang = document.documentElement.lang;
  const list = byID("devices");
  const template = byID("device");
  const rows = new Map(Array.from(list.querySelectorAll(".device"), node => [node.dataset.id, node]));
  devices = phones;
  if (!phones.length) {
    picker.replaceChildren(new Option(studioText("Chưa có thiết bị"), ""));
    picker.disabled = true;
  } else {
    picker.disabled = false;
    picker.replaceChildren(...phones.map(phone => new Option(phone.Name, phone.ID)));
    if (phones.some(phone => String(phone.ID) === selected)) picker.value = selected;
  }
  byID("empty").hidden = !!phones.length;
  for (const phone of phones) {
    const key = String(phone.ID);
    const card = rows.get(key) || template.content.firstElementChild.cloneNode(true);
    rows.delete(key);
    card.dataset.id = key;
    card.dataset.online = String(phone.Online);
    const values = {
      name: phone.Name, model: phone.Model, status: phone.Online ? studioText("Đang kết nối") : studioText("Ngoại tuyến"),
      ip: "—", battery: "—", profile: phone.Profile, cfg: phone.Expires, primary: studioText("Quyền và phiên")
    };
    for (const field of card.querySelectorAll("[data-value]")) field.textContent = values[field.dataset.value];
    if (!card.isConnected) list.append(card);
  }
  for (const node of rows.values()) node.remove();
  selectedDevice();
}

function countdown() {
  const left = Math.max(0, Math.ceil((expires - Date.now()) / 1000));
  byID("clock").textContent = left ? [Math.floor(left/60), left%60].map(x => String(x).padStart(2,"0")).join(":") : "—";
  byID("setup-clock").textContent = byID("clock").textContent;
  if (!left && expires) {
    byID("qr").removeAttribute("src");
    byID("qr").hidden = true;
    byID("qr-hint").hidden = false;
    byID("qr-hint").textContent = studioText("Mã QR đã hết hạn");
    byID("setup-qr").removeAttribute("src");
    byID("setup-qr").hidden = true;
    byID("setup-hint").hidden = false;
    byID("setup-hint").textContent = studioText("Mã QR đã hết hạn");
    expires = 0;
  }
}
setInterval(countdown, 500);

webview.addEventListener("message", ({data}) => {
  if (typeof data === "string") data = JSON.parse(data);
  applyStudioLanguage(!!data.English);
  if (generation !== data.Generation) {
    devices = [];
    clearTargets();
    byID("picked").replaceChildren();
  }
  generation = data.Generation;
  if (renderLock(data)) return;
  byID("notice").textContent = data.Notice;
  byID("notice").hidden = !data.Notice;
  byID("port").value = data.Port || "—";
  expires = data.Expires;
  const profile = data.PairProfile || "full";
  for (const button of document.querySelectorAll("[data-pair-access]")) {
    button.setAttribute("aria-pressed", String(button.dataset.pairAccess === profile));
  }
  byID("pair-access-hint").textContent = studioText(pairProfiles[profile]);
  byID("pair-network").textContent = studioText(data.Tailnet ? "Bật Tailscale trên điện thoại, cùng tài khoản với PC" : "Kết nối điện thoại cùng mạng với PC");
  for (const image of [byID("qr"), byID("setup-qr")]) {
    const value = data.QR && "data:image/png;base64," + data.QR;
    if (value && image.getAttribute("src") !== value) image.src = value;
    if (!value) image.removeAttribute("src");
  }
  for (const box of document.querySelectorAll("[data-pair-digits]")) {
    box.hidden = !data.PairDigits;
    box.querySelector("strong").textContent = data.PairDigits ? data.PairDigits.slice(0, 3) + " " + data.PairDigits.slice(3) : "";
    box.querySelector("[data-pair-device]").textContent = data.PairDevice || "";
  }
  for (const box of document.querySelectorAll("[data-pair-typed]")) {
    box.hidden = !data.TypedCode;
    box.querySelector("b").textContent = data.TypedAddress || "";
    box.querySelector("strong").textContent = data.TypedCode ? data.TypedCode.slice(0, 3) + " " + data.TypedCode.slice(3) : "";
  }
  byID("qr").parentElement.hidden = byID("setup-qr").parentElement.hidden = !!data.PairDigits;
  byID("qr").hidden = !data.QR;
  byID("qr-hint").hidden = !!data.QR;
  byID("qr-hint").textContent = data.Expired ? studioText("Mã QR đã hết hạn") : data.NoNetwork ? studioText("Không có mạng nội bộ") : studioText("Tạo mã để ghép điện thoại");
  byID("setup-qr").hidden = !data.QR;
  byID("setup-hint").hidden = !!data.QR;
  byID("setup-hint").textContent = byID("qr-hint").textContent;
  countdown();
  renderDevices(data.Phones);
  renderStudio(data);
});
byID("picked").addEventListener("change", () => { selectedDevice(); resetTargets(); });
document.addEventListener("click", event => {
  const card = event.target.closest(".device");
  if (card) { byID("picked").value = card.dataset.id; selectedDevice(); resetTargets(); }
  const access = event.target.closest("button[data-pair-access]");
  if (access) return action("pair-access", 0, "", {Value:access.dataset.pairAccess});
  const button = event.target.closest("button[data-act]");
  if (!button || button.disabled) return;
  if (button.id === "source-media-access") return action("access", Number(byID("picked").value));
  if (button.dataset.act === "pair") byID("qr").parentElement.scrollIntoView({block:"nearest"});
  action(button.dataset.act, Number(card?.dataset.id || 0));
});
action("ready");
