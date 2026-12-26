"use strict";

(() => {
  const root = document.documentElement;
  const byID = id => document.getElementById(id);
  const relabel = [];
  const language = { english: true, onChange(handler) { relabel.push(handler); } };
  let market;
  const dashboard = phoneDashboard({ preview: true, language, prices: { want: (on, text) => market?.want(on, text), has: () => Boolean(market?.has()) } });
  market = phoneMarket({ preview: true, language, clock: dashboard.clock, changed: () => dashboard.showSlot() });
  function size() {
    root.style.setProperty("--sv-height", innerHeight + "px");
    root.dataset.modeRail = innerWidth > innerHeight ? "side" : "bottom";
  }
  size();
  addEventListener("resize", size);
  const trackpad = byID("panel-mouse");
  const media = byID("panel-media");
  const rail = byID("mode-rail");
  byID("mode-control").setAttribute("aria-current", "page");
  byID("trackpad-settings").hidden = false;
  byID("mouse-unavailable").hidden = true;
  byID("phone-header").hidden = true;
  byID("panel-text").hidden = true;
  byID("connection-card").hidden = true;
  byID("db-pomodoro").disabled = true;
  for (const control of document.querySelectorAll("input, textarea, select")) control.disabled = true;
  let previewData;
  const appearance = document.head.appendChild(document.createElement("style"));
  let previewDraft;
  addEventListener("message", ({ source, data }) => {
    if (source !== parent || data?.type !== "stathop-layout-preview") return;
    if (typeof data.english === "boolean" && data.english !== language.english) {
      language.english = data.english;
      for (const handler of relabel) handler();
    }
    const overview = data.screen !== "control";
    root.dataset.workspace = String(!overview);
    root.dataset.control = String(!overview);
    root.dataset.mode = overview ? "" : "control";
    trackpad.hidden = media.hidden = overview;
    rail.hidden = overview && root.dataset.modeRail === "side";
    byID(overview ? "mode-dash" : "mode-control").setAttribute("aria-current", "page");
    byID(overview ? "mode-control" : "mode-dash").removeAttribute("aria-current");
    dashboard.update(overview);
    if (typeof data.style === "string" && data.style !== appearance.textContent) appearance.textContent = data.style;
    if (data.draft) previewDraft = data.draft;
    if (data.snapshot || !previewData) previewData = data.snapshot;
    if (data.snapshot) market.preview(data.market);
    if (overview) dashboard.preview(previewData, previewDraft);
  });
  parent.postMessage({ type: "stathop-layout-preview-ready" }, "*");
})();
