"use strict";

const utilityCards = new Map(Array.from(document.querySelectorAll("[data-utility]"), node => [node.dataset.utility, node]));
let utilityRevision;
let utilityEditing = false;

function utilitySource(sources, key) {
  return (key === "calendar" ? sources?.Calendar : sources?.GitHub) || {};
}

function utilityConfigured(key, item) {
  return Boolean(key === "calendar" ? item.Kind : item.Label);
}

function githubRunState(run) {
  if (run.status !== "completed") {
    return [run.status === "in_progress" ? "Đang chạy" : "Đang chờ chạy", "checking"];
  }
  return {
    success:["Thành công", "ok"], failure:["Thất bại", "failed"],
    cancelled:["Đã hủy", ""], skipped:["Bỏ qua", ""], timed_out:["Hết thời gian", "failed"],
    action_required:["Cần xử lý", "failed"],
  }[run.conclusion] || ["Đã hoàn tất", ""];
}

function renderUtilityCards(src) {
  for (const [key, card] of utilityCards) {
    const item = utilitySource(src, key);
    const configured = utilityConfigured(key, item);
    const state = card.querySelector("[data-utility-status]");
    state.textContent = configured ? sourceStatusLabel(item.Status) : studioText("Chưa cấu hình");
    state.dataset.sourceState = item.Status || "";
    const isCalendar = key === "calendar";
    const rows = isCalendar ? item.Calendar?.Events || [] : (item.Runs || []).slice(0, 3);
    const notes = [item.Label, item.Branch, item.Updated ? studioText("Đọc lúc") + " " + localTime(item.Updated) : "", item.Problem];
    if (item.Updated && !rows.length) notes.push(studioText(isCalendar ? "Lịch trống trong 30 ngày tới" : "Chưa có lượt chạy"));
    if (item.Calendar?.Partial) notes.push(studioText("Một số sự kiện chưa đọc được"));
    if (!configured) notes.push(studioText(isCalendar ? "Tệp hoặc liên kết iCalendar" : "Theo dõi GitHub Actions theo repo"));
    card.querySelector("[data-utility-note]").textContent = notes.filter(Boolean).join(" · ");
    if (isCalendar) card.querySelector(".utility-actions [data-dialog]").textContent = studioText(configured ? "Sửa" : "Kết nối");
    const list = card.querySelector("[data-utility-items]");
    const signature = JSON.stringify([rows, studioLocale()]);
    if (list.dataset.items !== signature) {
      list.dataset.items = signature;
      list.replaceChildren(...rows.map(row => {
        const node = document.createElement("li");
        if (isCalendar) {
          const when = row.Day ? new Date(row.Day + "T00:00:00").toLocaleDateString(studioLocale()) + " · " + studioText("Cả ngày") : localTime(row.Start);
          node.append(field("strong", row.Title || studioText("Sự kiện không tên")), field("span", when, "lbl"));
        } else {
          const [label, tone] = githubRunState(row);
          const link = field("button", row.name || "GitHub Actions", "more utility-run");
          link.type = "button";
          link.onclick = () => action("github-ci-run", 0, "", {Value:String(row.id)});
          const status = field("span", [studioText(label), row.head_branch, localTime(row.created_at)].filter(Boolean).join(" · "), "lbl utility-run-state");
          status.dataset.runTone = tone;
          node.append(link, status);
        }
        return node;
      }));
    }
    list.hidden = !rows.length;
  }
}

function initUtilityDialog(key, src) {
  utilityRevision = src?.UtilitySaved || 0;
  utilityEditing = false;
  byID("calendar-url").value = "";
  if (key === "calendar") byID("calendar-guide").open = false;
  if (key === "github-ci") {
    byID("github-repo").value = src?.GitHub?.Label || "";
    byID("github-branch").value = src?.GitHub?.Branch || "";
  }
}

function updateUtilityDialog(key, src) {
  const item = utilitySource(src, key);
  const configured = utilityConfigured(key, item);
  byID(key + "-remove").hidden = !configured;
  if (key === "calendar") {
    byID("calendar-configured").textContent = item.Label || studioText("Tệp hoặc liên kết iCalendar");
  }
  if (utilityRevision !== (src?.UtilitySaved || 0)) {
    utilityRevision = src.UtilitySaved;
    byID("calendar-url").value = "";
    if (key === "github-ci") {
      byID("github-repo").value = item.Label || "";
      byID("github-branch").value = item.Branch || "";
    }
  }
  const note = byID(key + "-tools").querySelector("[data-utility-message]");
  note.textContent = (utilityEditing ? src?.UtilityNotice : "") || item.Problem ||
    (configured ? sourceStatusLabel(item.Status) : "");
  note.hidden = !note.textContent;
}

function utilityAction(name, fields = {}) {
  utilityEditing = true;
  action(name, 0, "", fields);
}

document.getElementById("calendar-file").onclick = () => utilityAction("calendar-file");
document.getElementById("calendar-remove").onclick = () => utilityAction("calendar-remove");
document.getElementById("github-ci-remove").onclick = () => utilityAction("github-ci-remove");
document.getElementById("calendar-link-form").onsubmit = event => {
  event.preventDefault();
  utilityAction("calendar-link", {Value:byID("calendar-url").value});
};
document.getElementById("github-ci-form").onsubmit = event => {
  event.preventDefault();
  utilityAction("github-ci-save", {Value:byID("github-repo").value, Key:byID("github-branch").value});
};
