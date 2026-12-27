"use strict";

// Settings page. Every control sends one choice to Go, and the next snapshot
// shows what was saved.
const studioOptions = () => desktopData.Options || {};
const optionControls = Array.from(document.querySelectorAll("[data-option]"));

function sendOption(key, value) {
  action("option", 0, "", {Key:key, Value:String(value)});
}

function optionValue(options, key) {
  switch (key) {
    case "tray": return options.closeQuits ? "off" : "on";
    case "backup": return options.backupOff ? "off" : "on";
    case "background": case "accent": case "numberFont": case "density": case "radius": return String(options.appearance?.[key] ?? "");
    case "lunar": return options.lunar || "auto";
    default: return options[key] ? "on" : "off";
  }
}

for (const control of optionControls) {
  const key = control.dataset.option;
  if (control.tagName === "BUTTON") {
    control.addEventListener("click", () => sendOption(key, control.dataset.value));
  } else if (control.type === "checkbox") {
    control.addEventListener("change", () => sendOption(key, control.checked ? "on" : "off"));
  } else {
    control.addEventListener("change", () => sendOption(key, control.value));
  }
}
// The number follows the slider while it moves; the phones change when it stops.
document.getElementById("widget-radius").addEventListener("input", event => showRadius(event.target.value));
document.getElementById("time-zone").addEventListener("change", event => action("option", 0, "", {Key:"timeZone", Value:event.target.value}));
document.getElementById("lock-after").addEventListener("change", event => {
  const value = event.target.value;
  event.target.value = String(studioOptions().lockMinutes || 0); // Go changes it after Windows confirms the owner.
  action("lock", 0, "", {Value:value});
});
document.getElementById("unlock").addEventListener("click", () => action("unlock"));

function showRadius(value) {
  byID("widget-radius-value").textContent = value + " px";
}

function zoneOffset(zone) {
  try {
    return new Intl.DateTimeFormat("en", {timeZone:zone, timeZoneName:"shortOffset"}).formatToParts().find(part => part.type === "timeZoneName").value;
  } catch { return ""; }
}

let zoneGroups;
function zoneOptions() {
  if (zoneGroups) return zoneGroups;
  let zones = [];
  try { zones = Intl.supportedValuesOf("timeZone"); } catch { /* The two automatic choices still work. */ }
  const groups = new Map();
  for (const zone of zones) {
    const [region, ...place] = zone.split("/");
    if (!place.length) continue;
    if (!groups.has(region)) groups.set(region, []);
    groups.get(region).push([zone, place.join(" · ").replaceAll("_", " ") + " (" + zoneOffset(zone) + ")"]);
  }
  return zoneGroups = [...groups];
}

function renderTimeZone(selected) {
  const picker = byID("time-zone");
  const key = document.documentElement.lang + "/" + selected;
  if (picker.dataset.key === key) return;
  picker.dataset.key = key;
  const choices = [new Option(studioText("Theo nơi xem thời tiết"), ""), new Option(studioText("Theo máy tính này"), "system")];
  let known = !selected || selected === "system";
  for (const [region, zones] of zoneOptions()) {
    const group = document.createElement("optgroup");
    group.label = region;
    for (const [zone, label] of zones) {
      known ||= zone === selected;
      group.append(new Option(label, zone));
    }
    choices.push(group);
  }
  if (!known) choices.splice(2, 0, new Option(selected.replaceAll("_", " "), selected));
  picker.replaceChildren(...choices);
  picker.value = selected;
}

function renderSettings(data) {
  const options = data.Options, state = data.Settings;
  if (!options || !state) return;
  for (const control of optionControls) {
    const value = optionValue(options, control.dataset.option);
    if (control.tagName === "BUTTON") control.setAttribute("aria-pressed", String(control.dataset.value === value));
    else if (control.type === "checkbox") control.checked = value === "on";
    else if (document.activeElement !== control || control.type !== "range") control.value = value;
  }
  showRadius(byID("widget-radius").value);
  renderTimeZone(options.timeZone || "");
  const lock = byID("lock-after");
  lock.value = String(options.lockMinutes || 0);
  lock.disabled = !!data.Unlocking;
  const status = byID("secrets-status");
  status.dataset.ready = String(state.SecretsReady);
  status.textContent = state.SecretsReady ? studioText("Đang bảo vệ") + " " + state.Secrets : studioText("Không dùng được");
  byID("secrets-note").textContent = studioText(state.SecretsReady
    ? "Khóa API và liên kết lịch được Windows mã hóa. Chỉ tài khoản Windows này mở được."
    : "Windows không mã hóa được dữ liệu của tài khoản này, nên StatHop chưa lưu được khóa mới.");
  byID("backup-folder").textContent = state.BackupDir || "—";
  const last = byID("backup-last");
  last.dataset.failed = String(state.BackupFailed);
  last.textContent = state.BackupFailed ? studioText("Lần gần nhất không ghi được. Hãy chọn thư mục khác.") :
    state.BackupLast ? studioText("Lần gần nhất:") + " " + localTime(state.BackupLast) : studioText("Chưa có bản sao nào.");
}

// While locked, Go sends no data at all. The page stays hidden behind the lock.
let lockShown = false;
function renderLock(data) {
  const locked = !!data.Locked;
  if (locked !== lockShown) {
    lockShown = locked;
    byID("lock-screen").hidden = !locked;
    byID("shell").inert = byID("setup").inert = locked;
    if (locked) {
      for (const dialog of document.querySelectorAll("dialog[open]")) dialog.close();
      byID("unlock").focus();
    }
  }
  if (!locked) return false;
  byID("unlock").disabled = !!data.Unlocking;
  byID("lock-note").textContent = data.Unlocking ? studioText("Đang chờ Windows xác nhận…") : data.Feedback || "";
  renderShutdown(data.ShutdownIn || 0, data.ShutdownWait);
  return true;
}
