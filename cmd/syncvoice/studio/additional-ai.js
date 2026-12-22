"use strict";

const additionalAICards = new Map();
let extraAIID = 0;
let extraAISaved = 0;
let extraAIFileRevision = 0;
let extraAIFile = "";
let extraAIOriginal = {};
let extraAISubmitted = false;

function additionalAIKind(kind) {
  return studioText({openrouter:"OpenRouter",api:"API JSON tùy chỉnh",file:"Tệp JSON cục bộ"}[kind] || "Nguồn");
}

function aiSourceReadings(item) {
  const usage = item.Usage || {};
  const quantity = value => value.toLocaleString(studioLocale());
  const money = value => value.toLocaleString(studioLocale(), {style:"currency",currency:"USD",maximumFractionDigits:4});
  const quota = value => studioText("Còn") + " " + value.remaining.toLocaleString(studioLocale(), {maximumFractionDigits:1}) + "%" +
    (value.reset ? " · " + localTime(value.reset) : "");
  return [
    ["Gói", usage.plan || null],
    ["Hạn mức 5 giờ", usage.fiveHours?.remaining != null ? quota(usage.fiveHours) : null],
    ["Hạn mức tuần", usage.week?.remaining != null ? quota(usage.week) : null],
    ["Token hôm nay", usage.todayTokens != null ? quantity(usage.todayTokens) : null],
    ["Token tuần này", usage.weekTokens != null ? quantity(usage.weekTokens) : null],
    ["Yêu cầu hôm nay", usage.requestsToday != null ? quantity(usage.requestsToday) : null],
    ["Chi phí hôm nay", usage.spentTodayUSD != null ? money(usage.spentTodayUSD) : null],
    ["Chi phí tuần này", usage.spentWeekUSD != null ? money(usage.spentWeekUSD) : null],
    ["Ngân sách còn lại", usage.remainingUSD != null ? money(usage.remainingUSD) +
      (usage.limitUSD != null ? " / " + money(usage.limitUSD) : "") : null],
    ["Giới hạn ngân sách", usage.remainingUSD == null && usage.limitUSD != null ? money(usage.limitUSD) : null],
  ].filter(([, value]) => value !== null);
}

function renderAdditionalAI(sources) {
  const items = sources?.AdditionalAI || [];
  const add = byID("ai-source-add");
  add.disabled = items.length >= 12;
  add.title = add.disabled ? studioText("Đã đạt giới hạn 12 nguồn AI bổ sung.") : "";
  const alive = new Set();
  for (const item of items) {
    alive.add(item.ID);
    let card = additionalAICards.get(item.ID);
    if (!card) {
      const panel = field("article", "", "card utility-card extra-ai-card");
      panel.dataset.aiProvider = String(item.ID);
      const title = field("strong", "");
      const status = field("span", "", "chip source-check-state");
      const header = field("div", "", "utility-head");
      header.append(title, status);
      const note = field("div", "", "lbl utility-note");
      const readings = field("dl", "", "utility-list");
      const edit = field("button", "", "btn");
      edit.type = "button";
      edit.onclick = () => showTool("extra-ai", false, item.ID);
      const check = field("button", "", "btn");
      check.type = "button";
      check.dataset.check = "ai:" + item.ID;
      const actions = field("div", "", "utility-actions");
      actions.append(edit, check);
      panel.append(header, note, readings, actions);
      byID("ai-source-grid").append(panel);
      card = {panel,title,status,note,readings,edit};
      additionalAICards.set(item.ID, card);
    }
    card.title.textContent = item.Name;
    card.status.textContent = sourceStatusLabel(item.Status);
    card.status.dataset.sourceState = item.Status;
    card.edit.textContent = studioText("Cấu hình");
    card.note.textContent = [additionalAIKind(item.Kind), item.Updated ? studioText("Đọc lúc") + " " + localTime(item.Updated) : "", item.Problem].filter(Boolean).join(" · ");
    const readings = aiSourceReadings(item);
    const signature = JSON.stringify([readings, studioLocale()]);
    if (card.readings.dataset.value !== signature) {
      card.readings.dataset.value = signature;
      card.readings.replaceChildren(...readings.map(([label,value]) => {
        const row = field("div", "", "extra-ai-reading");
        row.append(field("dt", studioText(label), "lbl"), field("dd", value, "mono"));
        return row;
      }));
    }
    card.readings.hidden = !readings.length;
  }
  for (const [id, card] of additionalAICards) {
    if (alive.has(id)) continue;
    card.panel.remove();
    additionalAICards.delete(id);
  }
}

function initAdditionalAIDialog(sources, id) {
  const item = sources?.AdditionalAI?.find(source => source.ID === id);
  extraAIID = item?.ID || 0;
  extraAIOriginal = item || {};
  extraAISaved = sources?.AISaved || 0;
  extraAIFileRevision = sources?.AIFileRevision || 0;
  extraAIFile = item?.Kind === "file" ? item.Source : "";
  extraAISubmitted = false;
  byID("extra-ai-kind").value = item?.Kind || "openrouter";
  byID("extra-ai-name").value = item?.Name || "OpenRouter";
  byID("extra-ai-url").value = item?.Kind === "api" ? item.Source : "";
  byID("extra-ai-token").value = "";
  byID("extra-ai-clear").checked = false;
  byID("extra-ai-schema").open = false;
  byID("extra-ai-remove").hidden = !item;
  byID("extra-ai-confirm").hidden = true;
  paintAdditionalAIForm();
}

function paintAdditionalAIForm() {
  const kind = byID("extra-ai-kind").value;
  const api = kind === "api";
  const file = kind === "file";
  const sameSource = kind === extraAIOriginal.Kind && (!api || byID("extra-ai-url").value.trim() === extraAIOriginal.Source);
  const hasToken = sameSource && extraAIOriginal.HasToken;
  byID("extra-ai-url-row").hidden = !api;
  byID("extra-ai-url").required = api;
  byID("extra-ai-file-row").hidden = !file;
  byID("extra-ai-file-name").textContent = extraAIFile.split(/[\\/]/).at(-1) || studioText("Chưa chọn tệp");
  byID("extra-ai-token-row").hidden = file;
  byID("extra-ai-token").required = kind === "openrouter" && !hasToken;
  byID("extra-ai-clear-row").hidden = !api || !hasToken;
  byID("extra-ai-schema").hidden = kind === "openrouter";
  byID("extra-ai-url-note").hidden = !api;
  byID("extra-ai-token-state").textContent = studioText(hasToken ? "Đã lưu khóa. Để trống nếu giữ khóa hiện tại." :
    api ? "Tùy chọn nếu API cần xác thực." : "Nhập khóa OpenRouter dùng để đọc số liệu.");
}

function updateAdditionalAIDialog(sources) {
  if (extraAISaved !== (sources?.AISaved || 0)) {
    byID("extra-ai-token").value = "";
    byID("desk-dialog").close();
    return;
  }
  if (extraAIFileRevision !== (sources?.AIFileRevision || 0)) {
    extraAIFileRevision = sources.AIFileRevision;
    extraAIFile = sources.AIFile || "";
    paintAdditionalAIForm();
  }
  const note = byID("extra-ai-notice");
  note.textContent = extraAISubmitted ? sources?.AINotice || "" : "";
  note.hidden = !note.textContent;
}

document.getElementById("extra-ai-kind").onchange = () => {
  const kind = byID("extra-ai-kind").value;
  const name = byID("extra-ai-name");
  if (!extraAIID && name.value === "OpenRouter" && kind !== "openrouter") name.value = "";
  if (!name.value && kind === "openrouter") name.value = "OpenRouter";
  byID("extra-ai-token").value = "";
  byID("extra-ai-clear").checked = false;
  paintAdditionalAIForm();
};
document.getElementById("extra-ai-url").oninput = paintAdditionalAIForm;
document.getElementById("extra-ai-file").onclick = () => {
  extraAISubmitted = true;
  action("ai-source-file");
};
document.getElementById("extra-ai-form").onsubmit = event => {
  event.preventDefault();
  const Kind = byID("extra-ai-kind").value;
  if (Kind === "file" && !extraAIFile) {
    const note = byID("extra-ai-notice");
    note.textContent = studioText("Chọn tệp JSON trước khi lưu.");
    note.hidden = false;
    return;
  }
  extraAISubmitted = true;
  action("ai-source-save", extraAIID, "", {AISource:{
    Name:byID("extra-ai-name").value, Kind, Source:Kind === "file" ? extraAIFile : Kind === "api" ? byID("extra-ai-url").value : "",
    Token:Kind === "file" ? "" : byID("extra-ai-token").value, RemoveToken:byID("extra-ai-clear").checked,
  }});
};
document.getElementById("extra-ai-remove").onclick = () => {
  byID("extra-ai-confirm").hidden = false;
  byID("extra-ai-cancel-remove").focus();
};
document.getElementById("extra-ai-cancel-remove").onclick = () => {
  byID("extra-ai-confirm").hidden = true;
  byID("extra-ai-remove").focus();
};
document.getElementById("extra-ai-confirm-remove").onclick = () => {
  extraAISubmitted = true;
  action("ai-source-remove", extraAIID);
};
