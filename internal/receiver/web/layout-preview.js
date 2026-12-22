"use strict";

(() => {
  const root = document.documentElement;
  const byID = id => document.getElementById(id);
  const dashboard = phoneDashboard({ preview: true });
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
  let previewDraft;
  addEventListener("message", ({ source, data }) => {
    if (source !== parent || data?.type !== "stathop-layout-preview") return;
    const overview = data.screen !== "control";
    root.dataset.workspace = String(!overview);
    root.dataset.control = String(!overview);
    root.dataset.mode = overview ? "" : "control";
    trackpad.hidden = media.hidden = rail.hidden = overview;
    dashboard.update(overview);
    if (data.draft) previewDraft = data.draft;
    if (data.snapshot || !previewData) previewData = data.snapshot;
    if (overview) dashboard.preview(previewData, previewDraft);
  });
  parent.postMessage({ type: "stathop-layout-preview-ready" }, "*");
})();
