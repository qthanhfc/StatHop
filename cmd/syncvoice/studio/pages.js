"use strict";

const pages = new Map(Array.from(document.querySelectorAll("[data-page]"), node => [node.dataset.page, node]));
const lastStage = document.querySelectorAll("[data-stage]").length;
let activePage, returnPage = "layout", stage = 1;
const pageScroll = new Map();

function navigate(name, notify = true) {
  if (!pages.has(name) && name !== "setup") return;
  if (activePage && pages.has(activePage)) {
    returnPage = activePage;
    pageScroll.set(activePage, window.scrollY);
  }
  const wizard = name === "setup";
  byID("shell").hidden = wizard;
  byID("setup").hidden = !wizard;
  for (const [id, node] of pages) node.hidden = id !== name;
  for (const item of document.querySelectorAll(".group [data-page-link]")) {
    if (item.dataset.pageLink === name) item.setAttribute("aria-current", "page");
    else item.removeAttribute("aria-current");
  }
  if (byID("desk-dialog").open) byID("desk-dialog").close();
  activePage = name;
  if (wizard) showStep(1);
  if (notify) {
    if (name==="inbox") renderTransfers(desktopData);
    action("page", 0, name);
  }
  document.title = "StatHop · " + (wizard ? studioText("Thiết lập") : pages.get(name).querySelector("h1").textContent);
  window.scrollTo(0, pageScroll.get(name) || 0);
}

function showStep(next) {
  stage = Math.max(1, Math.min(lastStage, next));
  document.querySelectorAll("[data-stage]").forEach(el => { el.hidden = Number(el.dataset.stage) !== stage; });
  for (const item of document.querySelectorAll("[data-step]")) {
    const index = Number(item.dataset.step);
    item.classList.toggle("complete", index < stage);
    item.querySelector("span").textContent = index < stage ? "✓" : index;
    if (index === stage) item.setAttribute("aria-current", "step");
    else item.removeAttribute("aria-current");
  }
  byID("step-label").textContent = studioText("Bước ") + stage + " / " + lastStage;
  document.querySelector("[data-next]").textContent = stage === lastStage ? studioText("Mở Bố cục màn hình") : studioText("Tiếp tục");
  window.scrollTo(0, 0);
}

// Times and temperatures follow the choices on the Settings page.
const studioHour = options => ({...options, hourCycle:studioOptions().hour12 ? "h12" : "h23"});
const toDegrees = celsius => studioOptions().fahrenheit ? celsius * 9 / 5 + 32 : celsius;
const fromDegrees = value => studioOptions().fahrenheit ? (value - 32) * 5 / 9 : value;
const studioUnit = () => studioOptions().fahrenheit ? "°F" : "°C";
const studioDegrees = (celsius, unit = studioUnit(), digits = 0) => Number.isFinite(celsius) ?
  toDegrees(celsius).toLocaleString(studioLocale(), {maximumFractionDigits:digits}) + unit : "—";

function setField(key, text, valid) {
  for (const el of document.querySelectorAll('[data-field="' + key + '"]')) {
    const value = String(text ?? "—");
    if (el.textContent !== value) el.textContent = value;
    if (valid !== undefined) el.dataset.available = String(valid);
  }
}

function renderStudio(data) {
  if (data.Jump) {
    navigate(data.Jump,false);
    if (data.Jump === "devices") {
      showComputerTab("phones");
      byID("qr").parentElement.scrollIntoView({block:"nearest"});
    }
  }
  if (!activePage) navigate(data.Page || "devices", false);
  const paired = data.Phones.filter(phone => phone.Online).length;
  setField("pairing", paired ? paired + studioText(" thiết bị trực tuyến") : studioText("Đang chờ điện thoại…"), !!paired);
  setField("notice", data.Notice || "");
  setField("version", data.Version || "—");
  byID("startup-status").checked = Boolean(data.Startup);
  byID("language-status").selectedIndex = data.English ? 1 : 0;
  renderDesktop(data);
  if (activePage === "settings") renderSettings(data);
  renderRemoteControl(data.Remote, data.Generation);
  renderAlerts(data.Alerts);
  layoutEditor.render(data);
  const {ai, host, vps, vpsList} = data.Snapshot || {};
  const providers = ["claude", "codex", "antigravity"];
  const bars = document.querySelectorAll(".w .usage-fill");
  providers.forEach((id,index) => {
    const usage = ai?.[id];
    const time = usage?.updated && new Date(usage.updated);
    const valid = Boolean(time && !usage.stale && Date.now() - time < 900000);
    setField(id + "Plan", usage?.plan || "—");
    const periods = [usage?.fiveHours?.used != null && "5h", usage?.week?.used != null && studioText("Tuần")].filter(Boolean);
    setField(id + "Quota", periods.join(" · ") || "—");
    setField(id + "Status", valid ? studioText("Có dữ liệu") : time ? studioText("Dữ liệu cũ") : studioText("Chưa có dữ liệu"), valid);
    setField(id + "Time", time ? time.toLocaleString(studioLocale(), studioHour({dateStyle:"short",timeStyle:"short"})) : "—");
    setField(id + "LayoutStatus", valid ? studioText("Có dữ liệu") : time ? studioText("Dữ liệu cũ") +
      " · " + time.toLocaleTimeString(studioLocale(), studioHour({hour:"2-digit",minute:"2-digit"})) : studioText("Chưa có dữ liệu"));
    for (const [j,limit] of [usage?.fiveHours, usage?.week].entries()) {
      const bar = bars[index*2+j];
      if (!bar) continue;
      const remaining = Number.isFinite(limit?.used) ? Math.min(100, Math.max(0,100-limit.used)) : null;
      const status = remaining !== null ? studioText("Còn") + " " + remaining + "%" :
        usage?.quotaWindows?.[j === 0 ? "fiveHours" : "week"] === false ? studioText("Không áp dụng") : studioText("Chưa có dữ liệu");
      bar.style.width = (remaining ?? 0) + "%";
      // The provider color is set inline in the markup, so clearing the style would hide the bar.
      bar.dataset.color ??= bar.style.backgroundColor;
      bar.style.backgroundColor = remaining === null || remaining >= 30 ? bar.dataset.color : remaining < 15 ? "#ff7474" : "#ffc42a";
      bar.parentElement.title = status + (time && !valid ? " · " + studioText("Dữ liệu cũ") : "") +
        (time ? " · " + time.toLocaleString(studioLocale(), studioHour({dateStyle:"short",timeStyle:"short"})) : "");
      bar.parentElement.setAttribute("aria-label", bar.parentElement.title);
      bar.parentElement.classList.toggle("layout-stale", Boolean(time && !valid));
    }
  });
  const fresh = item => Boolean(item?.updated && Date.now() - Date.parse(item.updated) < 90000);
  const pcOK = fresh(host);
  const servers = vpsList?.length ? vpsList : vps ? [vps] : [];
  const chosen = servers.find(server => server.id === layoutEditor.preferredVPS()) || servers[0];
  const vpsOK = fresh(chosen) && !chosen.offline;
  const sensors = [host?.cpu,host?.memory,host?.gpu,host?.temperature,host?.disk,host?.down ?? host?.up,host?.fanRPM];
  document.querySelectorAll("[data-page=sources] input.tg[type=checkbox]:disabled").forEach((el, i) => {
    el.checked = pcOK && sensors[i] != null;
  });
  setField("computer", [data.Name, host?.os].filter(Boolean).join(" · ") || "—");
  const health = data.Sources?.Health || [];
  const pcStatus = health.find(source => source.Key === "computer")?.Status;
  setField("hostStatus", pcStatus ? sourceStatusLabel(pcStatus) : pcOK ? studioText("Có dữ liệu") : studioText("Chưa có dữ liệu"),
    pcStatus ? pcStatus === "ok" : pcOK);
  const weatherStatus = data.Sources?.WeatherBusy ? "checking" : health.find(source => source.Key === "weather")?.Status;
  setField("weatherSourceStatus", weatherStatus ? sourceStatusLabel(weatherStatus) : "—", weatherStatus === "ok");
  const updated = new Date();
  const zone = data.Options?.timeZone || data.Snapshot?.location?.timezone || "Asia/Ho_Chi_Minh";
  const timeZone = zone === "system" ? undefined : zone;
  const clock = updated.toLocaleTimeString(studioLocale(),studioHour({hour:"2-digit",minute:"2-digit",timeZone}));
  setField("clockPreview",clock);
  setField("datePreview",updated.toLocaleDateString(studioLocale(),{weekday:"long",month:"numeric",day:"numeric",timeZone}));
  setField("weatherPreviewCity", studioText(data.Snapshot?.location?.name || "Hà Nội"));
  const weather = data.Snapshot?.weather;
  setField("tempPreview",studioDegrees(weather?.temperature, "°"));
  setField("hostPreview",data.Name ? studioText("Máy tính · ")+data.Name : studioText("Máy tính"));
  setField("vpsPreview",chosen?.label || chosen?.name ? "VPS · " + (chosen.label || chosen.name) : "VPS");
  setField("layoutVPSStatus", !chosen ? studioText("Chưa cấu hình") : chosen.offline ? studioText("Ngoại tuyến") :
    vpsOK ? studioText("Trực tuyến") : chosen.updated ? studioText("Dữ liệu cũ") : studioText("Chưa có dữ liệu"));
  setField("interval", "60s");
  const pct = value => Number.isFinite(value) ? Math.round(value)+"%" : "—";
  const space = value => value?.total ? pct(value.used * 100 / value.total) : "—";
  setField("pcCPU","CPU " + pct(pcOK ? host.cpu : null));
  setField("pcRAM","RAM " + space(pcOK ? host.memory : null));
  setField("pcGPU","GPU " + pct(pcOK ? host.gpu : null));
  setField("pcTemp",studioDegrees(pcOK ? host.temperature : null, "°"));
  setField("serverCPU","CPU " + pct(vpsOK ? chosen.cpu : null));
  setField("serverRAM","RAM " + pct(vpsOK && chosen.memoryTotal ? chosen.memoryUsed*100/chosen.memoryTotal : null));
  setField("serverDisk","Disk " + space(vpsOK ? chosen.disk : null));
}

document.addEventListener("click", event => {
  const el = event.target.closest("button,[data-widget]");
  if (!el || el.disabled) return;
  const data = el.dataset;
  if (data.pageLink) navigate(data.pageLink);
  if (data.step) showStep(Number(data.step));
  if ("exitSetup" in data) navigate(returnPage);
  if ("prev" in data) stage === 1 ? navigate(returnPage) : showStep(stage-1);
  if ("next" in data) stage === lastStage ? navigate("layout") : showStep(stage+1);
  if (data.filter) {
    for (const btn of document.querySelectorAll("[data-filter]")) btn.setAttribute("aria-pressed", String(btn === el));
    for (const row of document.querySelectorAll("[data-category]")) row.hidden = data.filter !== "all" && data.filter !== row.dataset.category;
  }
});

document.addEventListener("keydown", event => {
  if (event.key === "Escape" && activePage === "setup" && !byID("desk-dialog").open) navigate(returnPage);
  if (event.target.matches(".w[data-widget]") && ["Enter"," "].includes(event.key)) {
    event.preventDefault();
    event.target.click();
  }
});
