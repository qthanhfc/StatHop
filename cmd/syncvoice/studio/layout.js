"use strict";

const layoutEditor = (() => {
  const panel = pages.get("layout");
  const within = selector => panel.querySelector(selector);
  const grid = byID("layout-grid-cells");
  const dialog = byID("layout-preview-dialog");
  const frame = byID("layout-preview-phone");
  const target = byID("layout-target");
  const initial = [
    ["clock", 0, 0, 3, 2, "Đồng hồ theo múi giờ của khu vực đã chọn."],
    ["weather", 0, 2, 3, 1, "Nhiệt độ, độ ẩm, gió và UV theo khu vực đã chọn."],
    ["pomodoro", 0, 3, 3, 1, "Bộ đếm và âm thanh chạy trên điện thoại."],
    ["ai", 3, 0, 4, 4, "Hạn mức còn lại và số liệu token theo nhà cung cấp."],
    ["computer", 7, 0, 5, 2, "CPU, RAM, GPU, nhiệt độ, ổ đĩa, mạng và quạt."],
    ["vps", 7, 2, 5, 2, "CPU, RAM, Disk, kết nối và dịch vụ của VPS. Khi VPS chưa có dữ liệu hoặc mất kết nối, ô này tự hiện Thị trường."],
  ];
  const providers = [["claude", "Claude"], ["codex", "Codex"], ["antigravity", "Antigravity"]];
  const stats = [["short", "Hạn mức 5 giờ"], ["week", "Hạn mức tuần"], ["today", "Token hôm nay"], ["session", "Token phiên này"], ["tokens", "Token tuần này"], ["requests", "Yêu cầu tuần này"]];
  const extraCards = [["ai", "AI bổ sung"]];
  const defaults = () => ({ widgets: initial.map(([kind, x, y, w, h]) => ({kind, x, y, w, h})) });
  const drafts = { work: defaults(), evening: defaults(), weekend: defaults() };
  const undo = { work: [], evening: [], weekend: [] };
  const widgetList = byID("layout-widget-list");
  const rows = [...widgetList.querySelectorAll(".row")];
  const cards = [...grid.querySelectorAll(".w")];
  const names = cards.map(card => card.getAttribute("aria-label"));
  const library = within('aside');
  const form = byID("layout-coordinates");
  let editProfile = "work", selected = 3, property = "data", seq = Date.now();
  let phoneStyle = "";
  let snapshot = {}, prices, state, initialized = false, lastReply = 0, versionsKey, targetsKey;
  let pending, importedDrafts = 0;
  let previewReady = false, portrait = false, gesture;
  const current = () => drafts[editProfile];
  const report = message => { byID("layout-status").textContent = message; };
  const devicesForLayout = () => state?.Targets || [];
  const servers = () => snapshot.vpsList?.length ? snapshot.vpsList : snapshot.vps ? [snapshot.vps] : [];
  const clone = value => JSON.parse(JSON.stringify(value));

  function submit(kind, targetKey = "") {
    if (state?.ReadOnly) return;
    report(studioText("Đang lưu bố cục…"));
    const next = ++seq;
    if (kind === "layout-apply") {
      pending = next;
      byID("layout-apply-target").disabled = true;
    }
    action(kind, 0, "", { Layout: { Seq: next, Profile: editProfile, Target: targetKey, Draft: current() } });
  }

  function fits(candidate, ignored, items) {
    const {x, y, w, h} = candidate;
    const [, , , minW, minH] = initial[ignored];
    return [x, y, w, h].every(Number.isInteger) && x >= 0 && y >= 0 && w >= minW && h >= minH &&
      x + w <= 12 && y + h <= 4 && !items.some((item, i) =>
        i !== ignored && !item.hidden && x < item.x + item.w && x + w > item.x &&
        y < item.y + item.h && y + h > item.y);
  }

  function commit(next) {
    if (state?.ReadOnly) return;
    undo[editProfile].push(current());
    if (undo[editProfile].length > 25) undo[editProfile].shift();
    drafts[editProfile] = next;
    paint();
    submit("layout-save");
  }

  function move(index, change, swap = false) {
    const next = clone(current());
    const item = next.widgets[index];
    const candidate = { ...item, ...change };
    if (!item.hidden && !fits(candidate, index, next.widgets) && swap) {
      const other = next.widgets.findIndex((widget, i) => i !== index && !widget.hidden &&
        widget.x === candidate.x && widget.y === candidate.y && widget.w === item.w && widget.h === item.h);
      if (other >= 0) Object.assign(next.widgets[other], {x:item.x, y:item.y});
    }
    if (!fits(candidate, index, next.widgets)) {
      report(studioText("Widget cần đủ chỗ trống trong lưới."));
      return;
    }
    if (JSON.stringify(item) === JSON.stringify(candidate)) return;
    next.widgets[index] = candidate;
    commit(next);
  }

  function toggle(index) {
    const next = clone(current());
    const item = next.widgets[index];
    if (!item.hidden && next.widgets.filter(widget => !widget.hidden).length === 1) {
      report(studioText("Tổng quan cần ít nhất một widget."));
      return;
    }
    if (item.hidden && !fits(item, index, next.widgets)) {
      let free;
      for (let y = 0; y < 4 && !free; y++) {
        for (let x = 0; x < 12 && !free; x++) {
          const candidate = {...item, x, y};
          if (fits(candidate, index, next.widgets)) free = candidate;
        }
      }
      if (!free) {
        report(studioText("Widget cần đủ chỗ trống trong lưới."));
        return;
      }
      Object.assign(item, free);
    }
    item.hidden = !item.hidden;
    commit(next);
  }

  function selectProperty(value) {
    property = value;
    for (const item of panel.querySelectorAll("[data-layout-property]")) {
      item.setAttribute("aria-pressed", String(item.dataset.layoutProperty === property));
    }
    for (const item of panel.querySelectorAll("[data-layout-section]")) item.hidden = item.dataset.layoutSection !== property;
  }

  function setSelect(select, options, value) {
    const signature = JSON.stringify(options);
    if (select.dataset.options !== signature) {
      select.replaceChildren(...options.map(([id, label]) => new Option(label, id)));
      select.dataset.options = signature;
    }
    if (value !== undefined && select.value !== value) select.value = value;
  }

  function paint() {
    const draft = current();
    const locked = Boolean(state?.ReadOnly);
    for (const [i, widget] of draft.widgets.entries()) {
      const card = cards[i], row = rows[i];
      card.hidden = Boolean(widget.hidden);
      card.style.gridArea = (widget.y + 1) + " / " + (widget.x + 1) + " / span " + widget.h + " / span " + widget.w;
      card.setAttribute("aria-pressed", String(i === selected));
      card.querySelector(".layout-resize").hidden = locked || i !== selected;
      row.classList.toggle("active", i === selected);
      row.querySelector(".lbl").textContent = widget.hidden ? studioText("Đã ẩn") :
        "C" + (widget.x + 1) + " R" + (widget.y + 1) + " · " + widget.w + "×" + widget.h;
      const toggleButton = row.querySelector("[data-layout-visible]");
      toggleButton.disabled = locked;
      toggleButton.setAttribute("aria-pressed", String(!widget.hidden));
      toggleButton.setAttribute("aria-label", studioText(widget.hidden ? "Hiện widget" : "Ẩn widget") + " · " + studioText(names[i]));
      const entry = library.querySelector('[data-widget="' + i + '"]');
      entry.querySelector(".mono").textContent = studioText(widget.hidden ? "Đã ẩn" : "Đã đặt");
      entry.setAttribute("aria-pressed", String(i === selected));
    }
    widgetList.querySelector(".chip").textContent = String(draft.widgets.filter(w => !w.hidden).length);
    byID("layout-widget-title").textContent = studioText(names[selected]);
    byID("layout-widget-description").textContent = studioText(initial[selected][5]);
    byID("layout-ai-options").hidden = selected !== 3;
    byID("layout-vps-option").hidden = byID("layout-slot-option").hidden = selected !== 5;
    byID("layout-slot").disabled = locked;
    if (byID("layout-slot").value !== (draft.slot || "")) byID("layout-slot").value = draft.slot || "";
    byID("layout-duration-option").hidden = selected !== 2;
    byID("layout-interaction-detail").textContent = studioText(selected === 2 ? "Thời lượng mới áp dụng cho phiên tập trung tiếp theo." :
      selected === 5 ? "Vuốt lên hoặc xuống trong thẻ VPS để chuyển máy chủ." :
      selected === 0 ? "Đổi khu vực trong Nguồn dữ liệu → Thời tiết." :
      "Tương tác theo widget trên điện thoại.");
    byID("layout-source-detail").textContent = selected === 1 ? studioText("Thời tiết") + " · " + studioText(snapshot.location?.name || "Hà Nội") : "";
    byID("layout-vps").disabled = locked;
    const vpsChoices = [["", studioText("Máy chủ đầu tiên")], ...servers().map(server => [
      server.id || "primary", (server.label || server.name || "VPS") + (server.offline ? " · " + studioText("Ngoại tuyến") : ""),
    ])];
    if (draft.vps && !vpsChoices.some(([id]) => id === draft.vps)) vpsChoices.push([draft.vps, studioText("VPS đã chọn chưa có số liệu")]);
    setSelect(byID("layout-vps"), vpsChoices, draft.vps || "");
    for (const check of panel.querySelectorAll("[data-layout-hide]")) {
      check.checked = !draft[check.dataset.layoutHide]?.includes(check.value);
      check.disabled = locked;
    }
    const widget = draft.widgets[selected];
    for (const name of ["x", "y", "w", "h"]) {
      const input = form.elements.namedItem(name);
      input.value = widget[name] + (name === "x" || name === "y" ? 1 : 0);
      input.disabled = locked || Boolean(widget.hidden);
    }
    form.querySelector("button").disabled = locked || Boolean(widget.hidden);
    byID("layout-toggle").textContent = studioText(widget.hidden ? "Hiện widget" : "Ẩn widget");
    byID("layout-toggle").disabled = locked;
    byID("layout-undo").disabled = locked || !undo[editProfile].length;
    byID("layout-backup").disabled = locked;
    byID("layout-reset").disabled = locked;
    byID("layout-apply").disabled = locked || !devicesForLayout().length;
    const duration = byID("layout-duration");
    if (document.activeElement !== duration) duration.value = draft.minutes || 25;
    duration.disabled = locked;
    byID("layout-pomodoro-preview").textContent = (draft.minutes || 25) + ":00";
    renderVersions();
    postPreview(true);
  }

  function renderVersions() {
    const versions = (state?.versions || []).filter(version => version.profile === editProfile);
    const nextKey = JSON.stringify([editProfile, versions, state?.ReadOnly]);
    if (versionsKey === nextKey) return;
    versionsKey = nextKey;
    const list = byID("layout-history");
    if (!versions.length) {
      const empty = document.createElement("span");
      empty.className = "empty-note";
      empty.textContent = studioText("Chưa có phiên bản lưu.");
      list.replaceChildren(empty);
      return;
    }
    list.replaceChildren(...versions.map(version => {
      const line = document.createElement("div");
      line.className = "layout-history-row";
      const label = document.createElement("time");
      label.textContent = new Date(version.when).toLocaleString(studioLocale(), studioHour({dateStyle:"short",timeStyle:"short"}));
      const restore = document.createElement("button");
      restore.className = "btn";
      restore.textContent = studioText("Khôi phục bản nháp");
      restore.disabled = Boolean(state?.ReadOnly);
      restore.onclick = () => commit(clone(version.draft));
      line.append(label, restore);
      return line;
    }));
  }

  function renderTargets() {
    const devices = devicesForLayout();
    const signature = JSON.stringify(devices.map(phone => [phone.Key, phone.Name, phone.Online]));
    if (targetsKey !== signature) {
      targetsKey = signature;
      const previous = target.value;
      target.replaceChildren(new Option(studioText("Chọn điện thoại"), ""), ...devices.map(phone =>
        new Option(phone.Name + (phone.Online ? "" : " · " + studioText("Ngoại tuyến")), phone.Key)));
      target.value = devices.some(phone => phone.Key === previous) ? previous : "";
    }
    const phone = devices.find(item => item.Key === target.value);
    const layout = phone?.Layout;
    byID("layout-target-status").textContent = !phone ? studioText("Chọn thiết bị đã ghép đôi có quyền xem Tổng quan.") :
      !layout ? studioText("Đang dùng bố cục mặc định") :
      layout.received ? studioText("Điện thoại đã xác nhận") : studioText("Chờ điện thoại mở Tổng quan");
    byID("layout-apply-target").disabled = !phone || Boolean(pending || state?.ReadOnly);
    byID("layout-device-status").textContent = phone && layout ? phone.Name + " · " + byID("layout-target-status").textContent : "";
  }

  function render(data) {
    snapshot = data.Snapshot || {};
    prices = data.Prices;
    phoneStyle = data.PhoneStyle || phoneStyle;
    const next = data.Layout;
    if (next && (!initialized || importedDrafts !== (next.Imported || 0))) {
      initialized = true;
      importedDrafts = next.Imported || 0;
      for (const profile of Object.keys(drafts)) { drafts[profile] = defaults(); undo[profile] = []; }
      for (const profile of Object.keys(drafts)) if (next.drafts?.[profile]) drafts[profile] = next.drafts[profile];
      paint();
    }
    if (next) {
      const oldTargets = JSON.stringify(state?.Targets);
      const oldVersions = JSON.stringify(state?.versions);
      state = next;
      if (next.Reply?.Seq && next.Reply.Seq > lastReply) {
        lastReply = next.Reply.Seq;
        if (pending && next.Reply.Seq >= pending) pending = undefined;
        report(next.Reply.Message);
      }
      if (oldTargets !== JSON.stringify(next.Targets) || oldVersions !== JSON.stringify(next.versions)) paint();
      renderTargets();
      if (state.ReadOnly) report(studioText("Không đọc được bố cục đã lưu trên PC."));
    }
    if (selected === 5) {
      const choices = [["", studioText("Máy chủ đầu tiên")], ...servers().map(server => [server.id || "primary", server.label || server.name || "VPS"])];
      if (current().vps && !choices.some(([key]) => key === current().vps)) choices.push([current().vps, studioText("VPS đã chọn chưa có số liệu")]);
      setSelect(byID("layout-vps"), choices, current().vps || "");
    }
    postPreview(false);
  }

  function postPreview(includeDraft) {
    if (!previewReady || !dialog.open) return;
    frame.contentWindow.postMessage({
      type: "stathop-layout-preview",
      english: studioEnglish,
      screen: byID("layout-preview-screen").value,
      draft: includeDraft ? current() : undefined,
      snapshot,
      market: prices,
      style: phoneStyle,
    }, "*");
  }

  function sizePreview() {
    let [width, height] = byID("layout-device-size").value.split("x").map(Number);
    if (!portrait) [width, height] = [height, width];
    const scroller = byID("layout-preview-scroll");
    const selectedZoom = byID("layout-zoom").value;
    const scale = selectedZoom === "fit" ? Math.min(1, Math.max(1, scroller.clientWidth - 20) / width,
      Math.max(160, Math.min(scroller.clientHeight - 20, innerHeight * .72)) / height) : Number(selectedZoom);
    frame.style.width = width + "px";
    frame.style.height = height + "px";
    frame.style.transform = "scale(" + scale + ")";
    const shell = byID("layout-preview-size");
    shell.style.width = Math.ceil(width * scale) + "px";
    shell.style.height = Math.ceil(height * scale) + "px";
    byID("layout-rotate").textContent = studioText(portrait ? "Xoay ngang" : "Xoay dọc");
  }

  function showPreview(screen) {
    byID("layout-preview-screen").value = screen;
    if (!dialog.open) {
      dialog.showModal();
      const bytes = Uint8Array.from(atob(byID("layout-preview-source").textContent.trim()), ch => ch.charCodeAt(0));
      // The fonts that this page has too were left out to keep it small.
      const fonts = document.querySelector("style").textContent.match(/data:font\/woff2;base64,[A-Za-z0-9+/=]+/g) || [];
      frame.srcdoc = new TextDecoder().decode(bytes).replace(/page-font:(\d+);/g, (_, place) => fonts[place]);
    }
    sizePreview();
    postPreview(true);
  }
  addEventListener("message", event => {
    if (event.source === frame.contentWindow && event.data?.type === "stathop-layout-preview-ready") {
      previewReady = true;
      postPreview(true);
    }
  });
  dialog.addEventListener("close", () => {
    previewReady = false;
    frame.removeAttribute("srcdoc");
    for (const item of panel.querySelectorAll("[data-layout-screen]")) item.setAttribute("aria-pressed", String(item.dataset.layoutScreen === "overview"));
  });
  addEventListener("resize", () => { if (dialog.open) sizePreview(); });
  for (const id of ["layout-device-size", "layout-zoom"]) byID(id).addEventListener("change", sizePreview);
  byID("layout-preview-screen").addEventListener("change", () => postPreview(true));
  byID("layout-rotate").addEventListener("click", () => { portrait = !portrait; sizePreview(); });

  for (const [i, row] of rows.entries()) {
    const label = row.querySelector("span:nth-child(2)"), button = document.createElement("button");
    button.type = "button";
    button.textContent = label.textContent;
    button.style.cssText = label.style.cssText;
    button.dataset.widget = String(i);
    label.replaceWith(button);
    row.dataset.widgetRow = String(i);
    const eye = row.querySelector("button[aria-label]");
    eye.dataset.layoutVisible = String(i);
    eye.removeAttribute("title");
    const grip = document.createElement("span");
    grip.className = "layout-resize";
    grip.setAttribute("aria-hidden", "true");
    cards[i].append(grip);
  }
  for (const [group, fields, key] of [["layout-ai-fields", providers, "hideAI"], ["layout-stat-fields", stats, "hideStats"], ["layout-extra-fields", extraCards, "hideExtra"]]) {
    for (const [value, name] of fields) {
      const label = document.createElement("label"), check = document.createElement("input");
      label.className = "row";
      check.type = "checkbox";
      check.dataset.layoutHide = key;
      check.value = value;
      label.append(check, document.createTextNode(" " + studioText(name)));
      if (key === "hideAI") {
        const status = document.createElement("span");
        status.className = "lbl layout-provider-status";
        status.dataset.field = value + "LayoutStatus";
        label.append(status);
      }
      byID(group).append(label);
      check.addEventListener("change", () => {
        const next = clone(current()), currentSet = new Set(next[key] || []);
        if (check.checked) currentSet.delete(value);
        else currentSet.add(value);
        next[key] = [...currentSet];
        commit(next);
      });
    }
  }

  const search = within("[data-search=widget]");
  search.addEventListener("input", () => {
    const normal = value => value.normalize("NFD").replace(/[\u0300-\u036f]/g, "").toLowerCase().replaceAll("đ", "d");
    const query = normal(search.value.trim());
    let count = 0;
    for (const heading of library.querySelectorAll(".sec")) {
      const group = heading.parentElement;
      let matches = 0;
      for (const item of group.querySelectorAll("button")) {
        item.hidden = !normal(item.querySelector("span")?.textContent || item.textContent).includes(query);
        matches += Number(!item.hidden);
      }
      group.hidden = matches === 0;
      count += matches;
    }
    byID("layout-search-empty").hidden = count > 0;
  });

  panel.addEventListener("click", event => {
    const item = event.target.closest("[data-widget],[data-layout-visible],[data-layout-property],[data-preview],[data-layout-screen]");
    if (!item || item.disabled) return;
    if (item.dataset.widget !== undefined) {
      selected = Number(item.dataset.widget);
      paint();
    } else if (item.dataset.layoutVisible !== undefined) {
      selected = Number(item.dataset.layoutVisible);
      toggle(selected);
    } else if (item.dataset.layoutProperty) selectProperty(item.dataset.layoutProperty);
    else if (item.dataset.layoutScreen) {
      for (const tab of panel.querySelectorAll("[data-layout-screen]")) tab.setAttribute("aria-pressed", String(tab === item));
      if (item.dataset.layoutScreen === "control") showPreview("control");
    } else if (item.dataset.preview) showPreview("overview");
  });
  byID("layout-profile").addEventListener("change", event => {
    editProfile = event.target.value;
    paint();
  });
  byID("layout-grid-toggle").addEventListener("change", event => { byID("layout-grid-lines").hidden = !event.target.checked; });
  byID("layout-toggle").addEventListener("click", () => toggle(selected));
  byID("layout-reset").addEventListener("click", () => commit(defaults()));
  byID("layout-backup").addEventListener("click", () => submit("layout-backup"));
  byID("layout-undo").addEventListener("click", () => {
    if (!undo[editProfile].length || state?.ReadOnly) return;
    drafts[editProfile] = undo[editProfile].pop();
    paint();
    submit("layout-save");
  });
  byID("layout-vps").addEventListener("change", event => commit({ ...current(), vps: event.target.value }));
  byID("layout-slot").addEventListener("change", event => commit({ ...current(), slot: event.target.value || undefined }));
  byID("layout-duration").addEventListener("change", event => {
    if (event.target.reportValidity()) commit({ ...current(), minutes: Number(event.target.value) });
  });
  form.addEventListener("submit", event => {
    event.preventDefault();
    const value = key => Number(form.elements.namedItem(key).value);
    move(selected, {x:value("x") - 1, y:value("y") - 1, w:value("w"), h:value("h")});
  });
  byID("layout-apply").addEventListener("click", () => {
    renderTargets();
    byID("layout-target-dialog").showModal();
  });
  target.addEventListener("change", renderTargets);
  byID("layout-apply-target").addEventListener("click", event => {
    event.preventDefault();
    if (target.value) submit("layout-apply", target.value);
  });
  panel.addEventListener("keydown", event => {
    if (event.target.closest("input,select,textarea,dialog,[contenteditable]")) return;
    if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === "z") {
      event.preventDefault();
      byID("layout-undo").click();
    } else if (event.key === "Delete") {
      event.preventDefault();
      if (!current().widgets[selected].hidden) toggle(selected);
    }
  });

  grid.addEventListener("pointerdown", event => {
    const card = event.target.closest(".w");
    if (!card || event.button !== 0 || state?.ReadOnly) return;
    selected = Number(card.dataset.widget);
    paint();
    const size = grid.getBoundingClientRect(), item = current().widgets[selected];
    gesture = { id:event.pointerId, card, index:selected, startX:event.clientX, startY:event.clientY,
      stepX:(size.width + 6) / 12, stepY:(size.height + 6) / 4, item, resize:event.target.closest(".layout-resize"), changed:false };
    grid.setPointerCapture(event.pointerId);
  });
  grid.addEventListener("pointermove", event => {
    if (!gesture || gesture.id !== event.pointerId) return;
    const dx = event.clientX - gesture.startX, dy = event.clientY - gesture.startY;
    if (Math.abs(dx) + Math.abs(dy) < 5 && !gesture.changed) return;
    gesture.changed = true;
    const snap = byID("layout-snap").checked;
    const x = snap ? Math.round(dx / gesture.stepX) * gesture.stepX : dx;
    const y = snap ? Math.round(dy / gesture.stepY) * gesture.stepY : dy;
    if (gesture.resize) {
      gesture.card.style.setProperty("--layout-drag-width", x + "px");
      gesture.card.style.setProperty("--layout-drag-height", y + "px");
    } else gesture.card.style.transform = "translate(" + x + "px," + y + "px)";
    gesture.card.classList.add("layout-moving");
  });
  function endGesture(event) {
    if (!gesture || gesture.id !== event.pointerId) return;
    const {card, index, item, resize, changed, startX, startY, stepX, stepY} = gesture;
    gesture = undefined;
    card.classList.remove("layout-moving");
    card.style.removeProperty("transform");
    card.style.removeProperty("--layout-drag-width");
    card.style.removeProperty("--layout-drag-height");
    if (!changed || event.type !== "pointerup") return;
    const dx = Math.round((event.clientX - startX) / stepX), dy = Math.round((event.clientY - startY) / stepY);
    move(index, resize ? {w:item.w + dx,h:item.h + dy} : {x:item.x + dx,y:item.y + dy}, !resize);
  }
  grid.addEventListener("pointerup", endGesture);
  grid.addEventListener("pointercancel", endGesture);
  selectProperty("data");
  paint();
  return {
    render,
    localize() {
      targetsKey = versionsKey = undefined;
      paint();
      renderTargets();
    },
    preferredVPS: () => current().vps,
  };
})();
