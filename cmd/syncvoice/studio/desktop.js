"use strict";

// These scripts run only inside the embedded Windows window. Keep drafts local
// while fresh snapshots arrive from Go, including during a connection test.
let desktopData = {}, tool = "", lastApps = "", appID = "";
let previousPins = "", priorMessage = "";
const field = (tag, text, css = "") => {
  const node = document.createElement(tag);
  if (css) node.className = css;
  node.textContent = text;
  return node;
};
function populate(select, options, selected) {
  const key = JSON.stringify(options);
  if (select.dataset.list !== key) {
    select.dataset.list = key;
    select.replaceChildren(...options.map(item => {
      const option = new Option(item.Label, item.Code);
      option.disabled = !!item.Disabled;
      return option;
    }));
  }
  if (selected != null && select.value !== selected) select.value = selected;
}
function reading(target, rows) {
  const key = JSON.stringify(rows);
  if (target.dataset.readings === key) return;
  target.dataset.readings = key;
  target.replaceChildren(...rows.flatMap(([name,value]) => [field("span",name,"lbl"),field("span",value ?? "—")]));
}

function networkRate(value) {
  if (!Number.isFinite(value) || value < 0) return "—";
  const format = number => number.toLocaleString(studioLocale(), {maximumFractionDigits:1});
  if (value >= 1e6) return format(value / 1e6) + " MB/s";
  if (value >= 1e3) return format(value / 1e3) + " kB/s";
  return value > 0 && value < 1 ? "<1 B/s" : format(value) + " B/s";
}

function pcUptime(seconds) {
  if (!Number.isFinite(seconds) || seconds < 0) return "—";
  const minutes = Math.floor(seconds / 60);
  const days = Math.floor(minutes / 1440);
  const hours = Math.floor(minutes / 60) % 24;
  return [days ? days + studioText(" ngày") : "", hours ? hours + studioText(" giờ") : "",
    (minutes % 60) + studioText(" phút")].filter(Boolean).join(" ");
}

function pcDiskLabel(id) {
  if (id === "all") return studioText("Tất cả ổ đĩa");
  return studioText("Ổ đĩa") + " " + (id || "C:");
}

function pcCapacity(space) {
  if (!(space?.total > 0)) return "—";
  const size = bytes => (bytes / 2 ** 30).toLocaleString(studioLocale(), {maximumFractionDigits:1});
  return size(space.used) + " / " + size(space.total) + " GiB";
}

function sensorReader(id) {
  return {
    amd: "AMD (ADL)",
    wmi: "LibreHardwareMonitor (WMI)",
    "hardware-monitor": "LibreHardwareMonitor",
    file: studioText("Tệp cảm biến cục bộ"),
  }[id];
}

let requestedSourcePhone;
function renderSourcePhone(data) {
  const selected = byID("picked").value;
  const phone = devices.find(item => String(item.ID) === selected);
  const options = devices.map(item => ({Code:String(item.ID), Label:item.Name}));
  for (const id of ["source-phone","source-media-phone"]) {
    const picker = byID(id);
    populate(picker, options.length ? options : [{Code:"", Label:studioText("Chưa có thiết bị")}], selected);
    picker.disabled = !options.length;
  }
  const state = phone?.ID === data.Sources?.Phone?.ID ? data.Sources?.Phone : null;
  const requestKey = generation + "/" + selected;
  const now = performance.now();
  if (phone && !state && data.Sources && (requestedSourcePhone?.key !== requestKey || now - requestedSourcePhone.at >= 2000)) {
    requestedSourcePhone = {key:requestKey, at:now};
    action("source-phone", phone.ID);
  } else if (!phone || state) {
    requestedSourcePhone = undefined;
  }
  const latency = phone?.Online && Number.isFinite(state?.LatencyMS) && state.LatencyMS >= 0 ? state.LatencyMS : null;
  setField("latency", latency === null ? "—" : latency === 0 ? "<1 ms" : latency.toLocaleString(studioLocale()) + " ms");
  setField("phoneLatencyState", studioText(!phone ? "Chưa chọn điện thoại" : !phone.Online ? "Ngoại tuyến" :
    latency === null ? "Đang chờ phản hồi từ điện thoại…" : "Khứ hồi qua phiên StatHop"));
  const title = phone?.Online && phone.Media && state?.MediaRead ? state.Title || "" : "";
  const artist = title ? state.Artist || "" : "";
  setField("mediaTitle", title);
  setField("mediaArtist", artist);
  document.querySelector('[data-field="mediaTitle"]').hidden = !title;
  document.querySelector('[data-field="mediaArtist"]').hidden = !artist;
  setField("mediaState", studioText(!phone ? "Chưa chọn điện thoại" : !phone.Media ? "Chưa cấp quyền Media" :
    !phone.Online ? "Điện thoại ngoại tuyến" : !state?.MediaRead ? "Đang đọc…" : title ?
      (state.Playback === "paused" ? "Đã tạm dừng" : state.Playback === "playing" ? "Đang phát trên Windows" : "Phiên Media trên Windows") :
      "Chưa có nội dung đang phát"));
  byID("source-media-access").disabled = !phone;
}

for (const id of ["source-phone","source-media-phone"]) {
  document.getElementById(id).addEventListener("change", event => {
    const picker = byID("picked");
    picker.value = event.target.value;
    picker.dispatchEvent(new Event("change"));
    renderSourcePhone(desktopData);
  });
}

const pcFields = new Map(Array.from(document.querySelectorAll("[data-pc-setting]"), el => [el.dataset.pcSetting, el]));
for (const [key, el] of pcFields) {
  el.addEventListener("change", () => action("source-pc", 0, "", {Key:key, Value:el.value}));
}

function renderSourcePC(pc) {
  for (const el of pcFields.values()) el.disabled = !pc;
  if (!pc) return;
  pcFields.get("sampleSeconds").value = String(pc.Settings.sampleSeconds);
  populate(pcFields.get("disk"), pc.Disks, pc.Settings.disk);
  populate(pcFields.get("adapter"), pc.Adapters, pc.Settings.adapter);
  for (const el of [pcFields.get("disk"), pcFields.get("adapter")]) {
    el.title = el.selectedOptions[0]?.textContent || "";
  }
}

function renderSourceReadings(data) {
  renderSourcePhone(data);
  renderSourcePC(data.Sources?.PC);
  const host = data.Snapshot?.host;
  const fresh = host?.updated && Date.now() - Date.parse(host.updated) < 90000;
  setField("pcDiskTitle", pcDiskLabel(data.Sources?.PC?.Settings.disk || host?.diskName));
  setField("pcDisk", pcCapacity(fresh ? host.disk : null));
  setField("pcDown", networkRate(fresh ? host.down : null));
  setField("pcUp", networkRate(fresh ? host.up : null));
  setField("pcUptime", pcUptime(fresh ? host.uptimeSeconds : null));
  const readers = fresh ? Object.values(data.Sources?.Sensors || {}).map(sensorReader).filter(Boolean) : [];
  setField("pcSensorReaders", [...new Set(readers)].join(" · ") || "—");
  renderWeatherSource(data);
}

function showTool(key, openCalendarGuide = false, extraAIID = 0) {
  const names = {connection:studioText("Kết nối nâng cao"),pc:studioText("Máy tính này"),claude:"Claude",codex:"Codex",antigravity:"Antigravity",targets:studioText("Chọn điện thoại nhận tệp")};
  const panels = {connection:"conn",pc:"pc",targets:"target"};
  if (utilityCards.has(key)) {
    names[key] = studioText(key === "calendar" ? "Lịch" : "GitHub CI");
    panels[key] = key;
    initUtilityDialog(key, desktopData.Sources);
  }
  if (key === "weather") {
    names.weather = studioText("Thời tiết");
    panels.weather = "weather";
    initWeatherDialog(desktopData.Sources);
  }
  if (key === "market") {
    names.market = studioText("Thêm mã");
    panels.market = "market";
    openMarketSearch();
  }
  if (key === "extra-ai") {
    names[key] = studioText(extraAIID ? "Cấu hình nguồn AI" : "Thêm dịch vụ AI");
    panels[key] = key;
    initAdditionalAIDialog(desktopData.Sources, extraAIID);
  }
  tool = key;
  byID("dialog-name").textContent = names[key];
  for (const el of document.querySelectorAll("#desk-dialog section")) el.hidden = el.id !== (panels[key] || "ai")+"-tools";
  if (key === "targets") chooseTargets();
  if (key === "pc") previousPins = "";
  updateTool(desktopData);
  byID("desk-dialog").showModal();
  if (key === "calendar" && openCalendarGuide) {
    const guide = byID("calendar-guide");
    guide.open = true;
    guide.querySelector("summary").focus();
  }
}
function updateTool(data) {
  const src = data.Sources || {};
  if (utilityCards.has(tool)) {
    updateUtilityDialog(tool, src);
    return;
  }
  if (tool === "weather") {
    renderWeatherDialog(src);
    return;
  }
  if (tool === "extra-ai") {
    updateAdditionalAIDialog(src);
    return;
  }
  if (tool === "pc") {
    const host = data.Snapshot?.host || {};
    const num = (value,suffix) => Number.isFinite(value) ? value.toLocaleString(studioLocale(),{maximumFractionDigits:1})+suffix : "—";
    const readers = src.Sensors || {};
    const sensor = (value, component, reader) => [value, component, sensorReader(reader)].filter(Boolean).join(" · ");
    const tempSource = { cpu:"CPU Package", gpu:"GPU" }[host.temperatureSource];
    const fanSource = { board:studioText("Bo mạch chủ"), gpu:"GPU" }[host.fanSource];
    reading(byID("sensor-values"),[
      [studioText("Máy tính"), [data.Name,host.os].filter(Boolean).join(" · ")],["CPU",num(host.cpu,"%")],["RAM",pcCapacity(host.memory)],
      ["GPU",sensor(num(host.gpu,"%"),"",readers.GPU)],[studioText("Bộ nhớ GPU"),pcCapacity(host.gpuMemory)],[pcDiskLabel(host.diskName),pcCapacity(host.disk)],
      [studioText("Nhiệt độ"), sensor(studioDegrees(host.temperature,studioUnit(),1),tempSource,readers.Temperature)],
      [studioText("Quạt"), sensor(num(host.fanRPM," rpm"),fanSource,readers.Fan)],
      [studioText("Mạng tải xuống"),networkRate(host.down)], [studioText("Mạng tải lên"),networkRate(host.up)],
      [studioText("Thời gian chạy"),pcUptime(host.uptimeSeconds)],
      [studioText("Đọc lúc"), localTime(host.updated)]
    ]);
    const pins = src.Pins || [];
    if (previousPins !== JSON.stringify(pins)) {
      previousPins = JSON.stringify(pins);
      byID("pinned").value = pins.join(", ");
    }
    byID("running").textContent = pins.map(name => name+" · "+(src.Running == null ? "—" : src.Running[name] ? studioText("Đang chạy") : studioText("Đã dừng"))).join("   /   ");
  } else if (["claude","codex","antigravity"].includes(tool)) {
    const usage = data.Snapshot?.ai?.[tool] || {};
    const quota = (value,period) => usage.quotaWindows?.[period] === false ? studioText("Không áp dụng") :
      Number.isFinite(value?.used) ? studioText("Còn ")+Math.max(0,Math.min(100,Math.round(100-value.used)))+"%"+(value.reset ? " · "+localTime(value.reset < 1e12 ? value.reset*1000 : value.reset) : "") : "—";
    reading(byID("ai-values"),[
      [studioText("Nguồn"), {claude:studioText("Claude Desktop và Claude Code"),codex:studioText("Codex trên máy tính"),antigravity:studioText("Antigravity trên máy tính")}[tool]],
      [studioText("Gói"),usage.plan],[studioText("Hạn mức 5 giờ"),quota(usage.fiveHours,"fiveHours")],[studioText("Hạn mức tuần"),quota(usage.week,"week")],
      [studioText("Lần cuối"),localTime(usage.updated)],[studioText("Nhóm hạn mức"), usage.quotaGroup],
      [studioText("Token phiên này"),usage.session?.toLocaleString(studioLocale())],[studioText("Token hôm nay"),usage.today?.toLocaleString(studioLocale())],[studioText("Token tuần này"),usage.elsewhere ? studioText("Không chạy trên máy này · không có số token") : usage.weekTokens?.toLocaleString(studioLocale())],
      [studioText("Yêu cầu tuần này"),usage.requests?.toLocaleString(studioLocale())]
    ]);
    byID("claude-tools").hidden = tool !== "claude";
    byID("cli-mode").textContent = src.ClaudeCLI ? studioText("Tắt nhận số liệu CLI") : studioText("Bật nhận số liệu CLI");
    byID("cli-copy").hidden = byID("cli-launch").hidden = !src.ClaudeCLI;
    byID("usage-link").hidden = tool === "antigravity";
    byID("read-source").dataset.check = tool;
    const result = (src.CheckResults || []).find(item => item.Key === tool);
    const label = byID("ai-check-result");
    label.hidden = !result;
    label.textContent = result ? sourceStatusLabel(result.Status) + (result.Detail ? " · " + result.Detail : "") : "";
  }
}
function localTime(when) {
  return when && Number.isFinite(Date.parse(new Date(when))) ? new Date(when).toLocaleString(studioLocale(), studioHour({dateStyle:"short",timeStyle:"medium"})) : "—";
}
let shutdownTimer;
function renderShutdown(left, wait) {
  clearInterval(shutdownTimer);
  const waiting = wait && left <= 0;
  byID("shutdown-text").textContent = studioText(!waiting ? "Máy tính sẽ tắt sau" : wait.count ? "Máy tính sẽ tắt khi chạy xong:" : "Đã chạy xong. Máy tính sắp tắt.");
  if (waiting) {
    const names = (wait.scripts || []).map(item => item.name || item.kind).filter(Boolean);
    const more = wait.count - names.length;
    byID("shutdown-left").textContent = !names.length ? wait.count ? wait.count + " script" : "" :
      names.join(", ") + (more > 0 ? (studioEnglish ? " and " + more + " more" : " và " + more + " mục khác") : "");
    byID("shutdown-bar").hidden = false;
    return;
  }
  const ends = performance.now() + left;
  const tick = () => {
    const seconds = Math.ceil((ends - performance.now()) / 1000);
    byID("shutdown-bar").hidden = seconds <= 0;
    byID("shutdown-left").textContent = Math.max(0, seconds) + (studioEnglish ? " s" : " giây");
    if (seconds <= 0) clearInterval(shutdownTimer);
  };
  tick();
  if (left > 0) shutdownTimer = setInterval(tick, 250);
}
function showFeedback(message) {
  byID("desktop-toast").hidden = !message;
  byID("desktop-toast").querySelector("span").textContent = message || "";
}
document.addEventListener("click", event => {
  const el = event.target.closest("button");
  if (!el || el.disabled) return;
  if (el.dataset.dialog) showTool(el.dataset.dialog, el.hasAttribute("data-calendar-guide"));
  if (el.dataset.check) action("check",0,"",{Value:el.dataset.check});
  if (el.dataset.vps) {
    vpsResultMoved = false;
    if (el.dataset.vps === "vps-test") byID("server-result").textContent = studioText("Đang kiểm tra kết nối…");
    const fields = ["vps-test", "vps-save"].includes(el.dataset.vps) ? readServerForm() : undefined;
    action(el.dataset.vps,0,"",{VPS:fields, Value:selectedVPS, Key:String(desktopData.Sources?.Revision ?? 0)});
  }
});
document.getElementById("desk-dialog").addEventListener("close",()=>{tool="";});
document.getElementById("dialog-close").onclick = () => byID("desk-dialog").close();
document.querySelector("#desktop-toast button").onclick = () => {
  showFeedback("");
  if (desktopData.Feedback) action("dismiss");
};
document.getElementById("usage-link").onclick = () => {
  if (tool === "claude" || tool === "codex") action(tool+"-usage");
};
document.getElementById("save-pins").onclick = () => {
  action("pins",0,"",{Value:byID("pinned").value});
  byID("desk-dialog").close();
};

const serverFields = Array.from(document.querySelectorAll("[data-vps-field]"));
const vpsDrafts = new Map();
let selectedVPS = "primary";
let lastVPSSettings = "", savedVPSRevision = 0, editingVPS = false, vpsResultMoved = false;

function expandServer(open) {
  byID("more-vps").hidden = !open;
  byID("vps-more").setAttribute("aria-expanded", String(open));
}
document.getElementById("vps-more").onclick = () => expandServer(byID("more-vps").hidden);
document.getElementById("new-vps").onclick = () => selectVPS("");

function readServerForm() {
  return Object.fromEntries(serverFields.map(input => [input.dataset.vpsField,
    input.type === "checkbox" ? input.checked : input.value.trim()]));
}

function selectVPS(id, details = false) {
  const source = desktopData.Sources;
  if (!source || source.Testing) return;
  selectedVPS = id;
  lastVPSSettings = "";
  renderServer(source);
  if (details) {
    const panel = byID("vps-details");
    panel.open = true;
    panel.scrollIntoView({block: "nearest"});
    panel.querySelector("summary").focus({preventScroll:true});
    return;
  }
  const label = byID("vps-label");
  label.focus();
  label.select();
}

function serverMode(src) {
  const local = serverFields.find(n => n.dataset.vpsField === "Local").checked;
  for (const input of serverFields) {
    const key = input.dataset.vpsField;
    input.disabled = !!src.Testing || (!["Label","Mount","Local"].includes(key) && local !== (key === "LocalPort"));
  }
  byID("server-title").textContent = selectedVPS === "" ? studioText("Thêm VPS") :
    local ? studioText("Cổng chuyển tiếp trên PC") : studioText("Máy chủ SSH");
}

for (const input of serverFields) input.addEventListener("input", () => {
  editingVPS = true;
  vpsDrafts.set(selectedVPS, readServerForm());
  byID("server-result").textContent = "";
  vpsResultMoved = true;
  serverMode(desktopData.Sources || {});
});

function vpsStatus(server, sources) {
  const {ID:id, Settings:settings, Sample:sample} = server;
  const health = (sources.Health || []).find(source => source.Key === "vps:" + id);
  if (!settings.enabled) return "Đã dừng theo dõi";
  if (health ? health.Status === "ok" : sample.updated && !sample.offline) return "Trực tuyến";
  if (health?.Status === "stale") return "Dữ liệu cũ";
  if (server.Busy) return "Đang kiểm tra…";
  if (sample.offline) return "Ngoại tuyến";
  return "Chưa có dữ liệu";
}

function vpsName(server) {
  const {Settings:settings, Sample:sample} = server;
  return settings.label || sample.name || settings.connection.sshHost?.split("@").pop() || "VPS";
}

function renderVPSServerRows(servers, sources) {
  const list = byID("vps-row");
  const rows = new Map(Array.from(list.querySelectorAll("tr[data-vps-id]"), row => [row.dataset.vpsId,row]));
  for (const server of servers) {
    const {ID:id, Settings:settings, Sample:sample} = server;
    const row = rows.get(id) || byID("vps-row-template").content.firstElementChild.cloneNode(true);
    rows.delete(id);
    row.dataset.vpsId = id;
    row.classList.toggle("active-vps",selectedVPS === id);
    const conn = settings.connection;
    const status = vpsStatus(server, sources);
    const ready = status === "Trực tuyến";
    const bytes = value => (value / 1073741824).toFixed(1);
    const label = vpsName(server);
    const values = {
      name: label,
      connection: conn.localPort ? studioText("Cổng PC") + " " + conn.localPort : "SSH",
      status: studioText(status),
      cpu: ready && Number.isFinite(sample.cpu) ? Math.round(sample.cpu) + "%" : "—",
      ram: ready && sample.memoryTotal ? bytes(sample.memoryUsed) + "/" + bytes(sample.memoryTotal) + "G" : "—",
      ping: ready && Number.isFinite(sample.pingMS) ? Math.round(sample.pingMS) + " ms" : "—",
    };
    for (const cell of row.querySelectorAll("[data-vps-cell]")) {
      const value = values[cell.dataset.vpsCell];
      if (cell.textContent !== value) cell.textContent = value;
      if (cell.dataset.vpsCell === "status") cell.dataset.available = String(Boolean(ready));
    }
    const button = row.querySelector("[data-vps-edit]");
    button.textContent = studioText("Sửa");
    button.title = button.textContent + " · " + label;
    button.disabled = Boolean(sources.Testing);
    button.onclick = () => selectVPS(id);
    const details = row.querySelector("[data-vps-details]");
    details.textContent = studioText("Chi tiết");
    details.title = details.textContent + " · " + label;
    details.disabled = Boolean(sources.Testing);
    details.onclick = () => selectVPS(id, true);
    if (!row.isConnected) list.append(row);
  }
  for (const row of rows.values()) row.remove();
}

function renderVPSDetails(server, sources) {
  const panel = byID("vps-details");
  panel.hidden = !server;
  if (!server) return;
  const {Settings:settings, Sample:sample} = server;
  const status = vpsStatus(server, sources);
  const fresh = status === "Trực tuyến";
  const number = new Intl.NumberFormat(studioLocale(), {maximumFractionDigits:1});
  const disk = sample.disk;
  const diskKnown = Number.isFinite(disk?.total) && disk.total > 0 &&
    Number.isFinite(disk.used) && disk.used >= 0 && disk.used <= disk.total;
  const values = {
    mount: settings.connection.mount || "/",
    disk: diskKnown ? number.format(disk.used / 2 ** 30) + " / " + number.format(disk.total / 2 ** 30) +
      " GiB · " + Math.round(disk.used * 100 / disk.total) + "%" : "—",
    down: networkRate(sample.down),
    up: networkRate(sample.up),
    ping: Number.isFinite(sample.pingMS) && sample.pingMS >= 0 ? number.format(sample.pingMS) + " ms" : "—",
  };
  byID("vps-detail-name").textContent = vpsName(server);
  const history = sample.updated ? studioText(fresh ? "Đọc lúc" : "Mẫu cuối") + " " + localTime(sample.updated) : "";
  byID("vps-detail-sample").textContent = [studioText(status), history, server.Problem].filter(Boolean).join(" · ");
  for (const item of panel.querySelectorAll("[data-vps-value]")) item.textContent = values[item.dataset.vpsValue];
  panel.querySelector('[data-vps-value="ping"]').title = sample.pingSource === "ssh" ?
    studioText("Độ trễ TCP tới cổng SSH") : "";
  for (const item of panel.querySelectorAll("[data-vps-service]")) {
    const id = item.dataset.vpsService;
    const services = sample.services;
    const value = services?.[id];
    const remainingDays = id === "ssl" && Number.isFinite(services?.sslExpiry) ?
      Math.floor((services.sslExpiry * 1000 - Date.now()) / 86400000) : null;
    let state = "unknown";
    if (value === 0 || value === 1 || remainingDays !== null) {
      if (!fresh) state = "stale";
      else if (value === 0 || remainingDays !== null && remainingDays < 0) state = "down";
      else if (value === 1) state = (id === "redis" && services.redisPercent >= 80 ||
        remainingDays !== null && remainingDays <= 14) ? "warning" : "ok";
    }
    item.dataset.state = state;
    item.textContent = studioText({
      unknown: "Chưa có dữ liệu", stale: "Dữ liệu cũ", down: "Ngừng hoạt động", warning: "Cảnh báo", ok: "Hoạt động",
    }[state]);
  }
}

function sourceStatusLabel(status) {
  const labels = {
    ok: "Có dữ liệu", failed: "Kiểm tra không thành công", stale: "Dữ liệu cũ",
    waiting: "Đang chờ dữ liệu", checking: "Đang kiểm tra…",
    paused: "Đã dừng theo dõi", skipped: "Bỏ qua lần kiểm tra",
  };
  return studioText(labels[status] || "Chưa có dữ liệu");
}

let sourceCheckSignature = "";
function renderSourceChecks(sources) {
  const health = sources.Health || [];
  const active = health.filter(source => source.Status === "ok").length;
  const paused = health.filter(source => source.Status === "paused").length;
  const waiting = health.filter(source => source.Status === "waiting").length;
  const issues = health.filter(source => source.Status === "failed" || source.Status === "stale").length;
  const total = health.length - paused;
  setField("count", health.length ? active : "—");
  setField("sourceTotal", health.length ? "/ " + studioCount(total, " nguồn") : "");
  setField("issues", health.length ? studioCount(issues, " nguồn") : "—");
  setField("sourceExcluded", [
    paused ? paused + " · " + studioText("Đã dừng theo dõi") : "",
    waiting ? waiting + " · " + studioText("Đang chờ dữ liệu") : "",
  ].filter(Boolean).join("  /  "));
  setField("summary", health.length ? active + " / " + total + studioText(" nguồn có dữ liệu gần đây") : studioText("Đang chờ dữ liệu"), active > 0);

  const rows = sources.CheckResults || [];
  const key = JSON.stringify([rows, studioLocale(), sources.CheckBusy]);
  if (key === sourceCheckSignature) return;
  sourceCheckSignature = key;
  byID("source-check-results").hidden = !rows.length;
  const running = rows.filter(row => row.Status === "checking").length;
  const checked = rows.filter(row => row.CheckedAt && row.Status !== "skipped").length;
  byID("source-check-progress").textContent = !rows.length ? "" : running ? running + " · " + studioText("Đang kiểm tra…") :
    checked + " · " + studioText("Đã kiểm tra");
  byID("source-check-list").replaceChildren(...rows.map(row => {
    const item = document.createElement("li");
    item.dataset.sourceResult = row.Key;
    const name = document.createElement("strong");
    name.textContent = row.Name;
    const detail = document.createElement("span");
    detail.className = "source-check-detail lbl";
    detail.textContent = row.Detail || "";
    const status = document.createElement("span");
    status.className = "source-check-state";
    status.dataset.sourceState = row.Status;
    status.textContent = sourceStatusLabel(row.Status);
    if (row.CheckedAt) status.title = localTime(row.CheckedAt);
    item.append(name, detail, status);
    return item;
  }));
}

function renderServer(src) {
  const servers = src.Servers || [];
  if (src.Saved && src.Saved !== savedVPSRevision) {
    savedVPSRevision = src.Saved;
    if (!src.KeepVPSDraft) {
      vpsDrafts.delete(selectedVPS);
      selectedVPS = src.SavedVPS;
      vpsDrafts.delete(selectedVPS);
    }
    lastVPSSettings = "";
  }
  const selected = servers.find(item => item.ID === selectedVPS);
  const settings = selected?.Settings;
  const conn = settings?.connection || {};
  const signature = JSON.stringify([selectedVPS, settings]);
  if (signature !== lastVPSSettings) {
    lastVPSSettings = signature;
    const [host,user] = (conn.sshHost || "").split("@").reverse();
    const draft = vpsDrafts.get(selectedVPS);
    editingVPS = Boolean(draft);
    const values = draft || {Label:settings?.label,Host:host,User:user,Local:!!conn.localPort,LocalPort:conn.localPort,SSHPort:conn.sshPort,
      Mount:conn.mount,PrometheusHost:conn.prometheusHost,PrometheusPort:conn.prometheusPort,Nginx:conn.checks?.nginxContainer,
      Postgres:conn.checks?.postgresContainer,Redis:conn.checks?.redisContainer,TLSHost:conn.checks?.tlsHost};
    for (const input of serverFields) {
      const value = values[input.dataset.vpsField];
      if (input.type === "checkbox") input.checked = Boolean(value);
      else input.value = value || "";
    }
    expandServer(Boolean(values.Local));
  }
  renderVPSServerRows(servers, src);
  renderVPSDetails(selected, src);
  byID("vps-row").hidden = !servers.length;
  setField("vpsCount", servers.length ? studioCount(servers.length, " máy chủ") : studioText("Chưa cấu hình"));
  byID("new-vps").disabled = Boolean(src.Testing || src.ConfigError);
  byID("disconnect-vps").hidden = !settings?.enabled;
  byID("resume-vps").hidden = !settings || settings.enabled;
  byID("remove-vps").hidden = !selected;
  byID("vps-config-error").hidden = !src.ConfigError;
  byID("vps-config-error").textContent = src.ConfigError || "";
  byID("server-result").textContent = !vpsResultMoved && src.ResultTarget === selectedVPS && src.Result ? src.Result :
    editingVPS ? "" : selected?.Problem || "";
  for (const el of document.querySelectorAll("[data-vps]")) el.disabled = Boolean(src.Testing);
  serverMode(src);
}

let shortcutKind = "app", shortcutColor = "gray", editingShortcut = null;
const shortcutLabels = {app:"Ứng dụng", website:"Trang web", command:"Lệnh", keys:"Tổ hợp phím"};
function showShortcut(item) {
  editingShortcut = item || null;
  appID = item?.ID || "";
  shortcutKind = item?.Kind || "app";
  shortcutColor = item?.Color || "gray";
  byID("shortcut-title").textContent = studioText(item ? "Sửa lối tắt" : "Thêm lối tắt");
  byID("app-title").value = item?.Name || "";
  byID("shortcut-target").value = shortcutKind === "website" ? item?.Target || "" : "";
  byID("shortcut-keys").value = ["keys","command"].includes(shortcutKind) ? item?.Target || "switch-window" : "switch-window";
  byID("shortcut-confirm").checked = !!item?.Confirm;
  byID("shortcut-dir").value = item?.WorkingDir || "";
  byID("shortcut-args").value = item?.Arguments || "";
  updateShortcutForm();
}
function updateShortcutForm() {
  for (const button of document.querySelectorAll("[data-shortcut-kind]")) {
    button.setAttribute("aria-pressed", String(button.dataset.shortcutKind === shortcutKind));
    button.disabled = !!editingShortcut && button.dataset.shortcutKind !== shortcutKind;
  }
  for (const button of document.querySelectorAll(".shortcut-colors [data-color]")) button.setAttribute("aria-pressed", String(button.dataset.color === shortcutColor));
  byID("shortcut-target-label").hidden = shortcutKind !== "website";
  byID("shortcut-keys-label").hidden = !["command","keys"].includes(shortcutKind);
  byID("app-title").disabled = shortcutKind === "app" && !editingShortcut;
  byID("shortcut-save").disabled = shortcutKind === "app" && !editingShortcut;
  for (const id of ["shortcut-dir", "shortcut-args"]) {
    byID(id).disabled = shortcutKind !== "app" || !editingShortcut || editingShortcut.Packaged;
    byID(id).title = editingShortcut?.Packaged ? studioText("Ứng dụng đóng gói không hỗ trợ tùy chọn này") : "";
  }
  const list = desktopData.Shortcuts || [];
  const index = list.findIndex(item => item.ID === appID);
  byID("app-delete").disabled = index < 0;
  byID("shortcut-up").disabled = index <= 0;
  byID("shortcut-down").disabled = index < 0 || index === list.length - 1;
  for (const tile of byID("shortcuts").querySelectorAll("[data-shortcut]")) tile.setAttribute("aria-pressed", String(tile.dataset.shortcut === appID));
}
// Go sends the icons only after they changed. Until then the built-in picture shows.
let shortcutIcons = {}, shortcutIconVersion = 0;
function shortcutSymbol(item) {
  const symbol = field("span", "", "shortcut-symbol");
  if (item.Color) symbol.dataset.color = item.Color;
  const glyph = item.Glyph && document.getElementById("media-icon-" + item.Glyph)?.content;
  if (shortcutIcons[item.ID]) {
    const image = document.createElement("img");
    image.alt = "";
    image.src = "data:image/png;base64," + shortcutIcons[item.ID];
    symbol.dataset.icon = "image";
    symbol.append(image);
  } else if (glyph) {
    symbol.append(glyph.cloneNode(true));
  } else {
    symbol.textContent = [...item.Name].slice(0,2).join("").toUpperCase();
  }
  return symbol;
}
function renderApps(data) {
  const apps = data.Shortcuts || [];
  if (data.ShortcutIcons) { shortcutIcons = data.ShortcutIcons; shortcutIconVersion++; }
  const signature = JSON.stringify([apps,studioEnglish,shortcutIconVersion]);
  if (signature === lastApps) return;
  lastApps = signature;
  const list = byID("shortcuts"), add = byID("shortcut-add");
  const tiles = apps.map(item => {
    const tile = field("button", "", "shortcut");
    tile.dataset.shortcut = item.ID;
    tile.title = item.Name;
    const label = field("span", "");
    label.append(field("strong", item.Name),field("span",studioText(shortcutLabels[item.Kind] || "Ứng dụng"),"lbl"));
    tile.append(shortcutSymbol(item),label);
    tile.onclick = () => showShortcut(item);
    return tile;
  });
  list.replaceChildren(...tiles,add);
  if (editingShortcut && !apps.some(item => item.ID === appID)) showShortcut(null);
  else updateShortcutForm();
  setField("appCount",studioCount(apps.length, " lối tắt"));
}
document.getElementById("shortcut-add").onclick = () => showShortcut(null);
for (const button of document.querySelectorAll("#shortcut-kinds [data-shortcut-kind]")) button.onclick = () => { shortcutKind = button.dataset.shortcutKind; updateShortcutForm(); };
for (const button of document.querySelectorAll(".shortcut-colors [data-color]")) button.onclick = () => { shortcutColor = button.dataset.color; updateShortcutForm(); };
document.getElementById("shortcut-save").onclick = () => {
  const target = shortcutKind === "website" ? byID("shortcut-target").value.trim() : ["keys","command"].includes(shortcutKind) ? byID("shortcut-keys").value : "";
  const item = {ID:appID, Name:byID("app-title").value, Kind:shortcutKind, Target:target, Color:shortcutColor, Confirm:byID("shortcut-confirm").checked, WorkingDir:shortcutKind === "app" ? byID("shortcut-dir").value.trim() : "", Arguments:shortcutKind === "app" ? byID("shortcut-args").value : ""};
  action("shortcut-save",0,"",{Key:appID, Shortcut:item});
};
document.getElementById("app-delete").onclick = () => { if (appID) action("unpin",0,"",{Key:appID}); };
document.getElementById("shortcut-up").onclick = () => action("shortcut-move",0,"",{Key:appID,Value:"up"});
document.getElementById("shortcut-down").onclick = () => action("shortcut-move",0,"",{Key:appID,Value:"down"});
for (const [id,cmd,value] of [
  ["startup-status","startup",el=>el.checked?"on":"off"],
  ["language-status","language",el=>el.selectedIndex ? "en":"vi"],
  ["output","output",el=>el.value], ["networks","network",el=>el.value]
]) document.getElementById(id).onchange = event=>action(cmd,0,"",{Value:value(event.target)});

let lastReceipt = "", receiptTimer;
function renderReceipt(file) {
  const card = byID("received-notice");
  if (!file?.Key) {
    card.hidden = true;
    return;
  }
  if (file.Key === lastReceipt) return;
  lastReceipt = file.Key;
  clearTimeout(receiptTimer);
  byID("notice-source").textContent = ["StatHop", file.From].filter(Boolean).join(" · ");
  byID("notice-size").textContent = file.Size;
  const dismiss = () => { card.hidden = true; };
  byID("dismiss-receipt").onclick = dismiss;
  byID("locate-receipt").onclick = () => {
    dismiss();
    action("locate-receipt", 0, "", {Key:file.Key});
  };
  card.hidden = false;
  receiptTimer = setTimeout(dismiss, 12000);
}

function renderDesktop(data) {
  renderReceipt(data.Received);
  desktopData = data;
  renderApps(data);
  if (activePage === "sources") {
    renderSourceReadings(data);
    renderUtilityCards(data.Sources);
    renderAdditionalAI(data.Sources);
    renderMarket(data.Sources?.Market);
  }
  else requestedSourcePhone = undefined;
  if (data.Sources && activePage === "sources") renderServer(data.Sources);
  if (data.Sources) renderSourceChecks(data.Sources);
  if (!data.Sources) for (const btn of document.querySelectorAll("[data-vps]")) btn.disabled=true;
  if (tool) updateTool(data);
  renderShutdown(data.ShutdownIn || 0, data.ShutdownWait);
  const message = data.Feedback || data.Notice || "";
  if (priorMessage !== message || message && activePage !== "devices" && byID("desktop-toast").dataset.page !== activePage) {
    priorMessage = message;
    byID("desktop-toast").dataset.page = activePage;
    showFeedback(activePage === "devices" || activePage === "setup" ? "" : message);
  }
  renderUpdateCard(data);
  byID("release").hidden = !data.UpdateAvailable || !!data.Updating;
  byID("install-update").hidden = !data.UpdateInstall;
  byID("install-update").disabled = !!data.Updating;
  byID("install-update").textContent = data.Updating ? studioText("Đang cập nhật…") : studioText("Cập nhật ngay");
  byID("check-updates").hidden = !!data.UpdateInstall;
  byID("check-updates").disabled = !!data.Checking;
  byID("check-updates").textContent = data.Checking ? studioText("Đang kiểm tra…") : studioText("Kiểm tra cập nhật");
  byID("youtube-row").hidden = !data.Extension;
  setField("versionStatus", data.UpdateText || studioText("Phiên bản Windows"));
  const networks = data.Networks || [];
  populate(byID("networks"),networks,networks[data.Network]?.Code);
  byID("networks").disabled = !networks.length || !!devices.length;
  byID("network-info").textContent = devices.length ? studioText("Chỉ đổi mạng sau khi ngắt các phiên điện thoại.") : data.Origin || studioText("Đang chờ mạng");
  byID("address-mode").disabled = !data.CanChangeAddress;
  byID("address-mode").textContent = data.IP ? studioText("Chuyển sang .local") : studioText("Dùng địa chỉ IP");
  if (data.Outputs) populate(byID("output"),data.Outputs,data.Output);
  byID("output").disabled = !data.Outputs?.length;
  byID("output").title = data.OutputHint || studioText("Ngôn ngữ đầu ra");
  byID("output-hint").textContent = data.OutputHint || "";
  byID("output-hint").hidden = !data.OutputHint;
  byID("receive-folder").textContent = data.Folder || studioText("Chọn thư mục");
  byID("receive-folder").title = data.Folder || "";
  byID("settings-folder").textContent = data.Folder || "—";
  renderTransfers(data);
  for (const el of document.querySelectorAll("[data-check]")) {
    const key = el.dataset.check;
    const source = data.Sources;
    const checkingAll = source?.CheckBusy && source.CheckScope === "all";
    const checkingProvider = key !== "all" && (source?.ReadingAI?.[key] || source?.AdditionalAI?.some(row => "ai:" + row.ID === key && row.Status === "checking") ||
      source?.CheckResults?.some(row => row.Key === key && row.Status === "checking"));
    const utility = utilityCards.has(key) ? utilitySource(source, key) : null;
    const checkingUtility = utility?.Status === "checking";
    const checkingWeather = key === "weather" && source?.WeatherBusy;
    el.disabled = !!(checkingAll || checkingProvider || checkingUtility || checkingWeather || utility && !utilityConfigured(key, utility));
    const caption = el.querySelector("span") || el;
    const showProgress = key === "all" ? checkingAll : checkingProvider || checkingUtility || checkingWeather;
    caption.textContent = showProgress ? studioText("Đang kiểm tra…") : key === "all" ? studioText("Kiểm tra tất cả") : studioText("Kiểm tra");
  }
}

// The card in the sidebar shows a new version on every page. It stays small, so
// it does not cover the menu. Settings has the details.
function renderUpdateCard(data) {
  byID("update-card").hidden = !data.UpdateAvailable;
  if (!data.UpdateAvailable) return;
  const updating = !!data.Updating, percent = data.UpdatePercent || 0;
  const install = data.UpdateInstall && !data.UpdateBlocked;
  const title = updating ? studioText("Đang cập nhật") : data.UpdateProblem ? studioText("Chưa cập nhật được") : studioText("Có bản mới");
  if (byID("update-title").textContent !== title) byID("update-title").textContent = title;
  byID("update-version").textContent = data.UpdateVersion || "";
  byID("update-version").hidden = !!data.UpdateProblem && !updating;
  byID("update-bar").hidden = byID("update-text").hidden = !updating;
  byID("update-bar").firstElementChild.style.width = percent + "%";
  byID("update-text").textContent = percent < 100 ? percent + "%" : studioText("StatHop sẽ tự mở lại.");
  byID("update-go").hidden = updating;
  byID("update-go").dataset.act = install ? "install-update" : "download";
  byID("update-go").textContent = !install ? studioText("Tải cập nhật") : data.UpdateProblem ? studioText("Thử lại") : studioText("Cập nhật ngay");
  byID("update-go").title = data.UpdateText || "";
}
