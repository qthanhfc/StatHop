"use strict";

function quickEditController(options) {
  const byID = (id) => document.querySelector("#" + id);
  const command = byID("quickedit-command");
  const previewButton = byID("quickedit-preview");
  const occurrence = byID("quickedit-occurrence");
  const review = byID("quickedit-review");
  const preview = byID("quickedit-text");
  const apply = byID("quickedit-apply");
  const status = byID("quickedit-status");
  const recentPanel = byID("recent-panel");
  const recentText = byID("recent-text");
  const recentHint = byID("recent-hint");
  const restore = byID("recent-restore");
  const undo = byID("recent-undo");
  const update = byID("recent-update");
  const retry = byID("recent-retry");
  const recovery = byID("recent-recovery");
  const storageKey = "syncvoice-recent";
  const operationKey = "syncvoice-recent-operation";
  const words = {
    title: ["Sửa nhanh bản nháp", "Quick edit draft"],
    help: ["Đọc hoặc gõ lệnh vào ô bên dưới, ví dụ: đổi hai giây thành năm giây. Lệnh chỉ tạo bản xem trước.", "Dictate or type a command below, for example: replace two seconds with five seconds. The command only creates a preview."],
    command: ["Lệnh sửa", "Edit command"],
    preview: ["Xem bản sửa", "Preview edit"],
    apply: ["Áp dụng vào bản nháp", "Apply to draft"],
    recent: ["Đoạn gần nhất", "Most recent text"],
    restore: ["Khôi phục vào ô Nội dung", "Restore to the Text field"],
    undo: ["Hoàn tác đoạn trên máy tính", "Undo insertion on computer"],
    update: ["Cập nhật đoạn trên máy tính", "Update insertion on computer"],
    retry: ["Kiểm tra / thử lại thao tác", "Check / retry operation"],
    choose: ["Chọn vị trí cần đổi", "Choose an occurrence"],
    occurrence: ["Lần", "Occurrence"],
    syntax: ["Dùng lệnh “đổi X thành Y” hoặc “thay X bằng Y”. Đặt cụm từ trong dấu nháy nếu chứa từ “thành” hoặc “bằng”.", "Use “replace X with Y”. Quote phrases that contain a separator word."],
    notFound: ["Không tìm thấy đoạn cần đổi. Kiểm tra chữ đang có trong bản nháp hoặc đoạn gần nhất.", "The phrase was not found. Check the wording in the draft or most recent text."],
    ambiguous: ["Có nhiều vị trí khớp. Chọn đúng vị trí trước khi áp dụng.", "Several occurrences match. Choose one before applying."],
    stale: ["Nội dung đã thay đổi. Bấm Xem bản sửa để tạo lại gợi ý.", "The text changed. Preview the edit again."],
    tooLong: ["Bản sửa vượt giới hạn 2.000 ký tự.", "The edited text exceeds 2,000 characters."],
    empty: ["Nhập nội dung hoặc khôi phục đoạn gần nhất trước khi sửa.", "Enter text or restore the most recent text first."],
    editing: ["Đang sửa bản của đoạn đã chèn. Dùng Cập nhật đoạn trên máy tính để thay đoạn cũ; nút Gửi sẽ chèn theo vị trí con trỏ hiện tại.", "You are editing a copy of an insertion. Use Update insertion on computer to replace it; Send inserts at the current cursor."],
    supported: ["Có thể sửa hoặc hoàn tác nếu ô đích và nội dung vẫn khớp. Đặt con trỏ vào đúng ô trên máy tính trước khi thao tác.", "Editing or undo is available while the target and its contents still match. Focus the original input on your computer first."],
    unsupported: ["Chưa xác minh được khả năng sửa ô đích. Bạn vẫn có thể khôi phục, sửa bản nháp rồi bôi đen đoạn cũ trên máy tính trước khi Gửi.", "The target cannot be edited automatically. You can still restore and edit the draft, then select the old text on your computer before sending."],
    restored: ["Đã khôi phục đoạn gần nhất. Bản nháp trước đó có thể khôi phục bằng Hoàn tác chỉnh sửa.", "Most recent text restored. Undo changes restores the previous draft."],
    updated: ["Đã cập nhật đúng đoạn trên máy tính.", "The insertion was updated on your computer."],
    undone: ["Đã hoàn tác đoạn trên máy tính. Bản gần nhất vẫn được giữ để khôi phục.", "The insertion was undone. The most recent text is kept for recovery."],
    changed: ["Đích hoặc nội dung đã đổi. Đã dừng để giữ nguyên phần bạn vừa nhập thêm.", "The target or its contents changed. The operation stopped to preserve your edits."],
    no_focus: ["Đặt con trỏ vào ô đích ban đầu, thả các phím đang giữ rồi thử lại.", "Focus the original input, release held keys and try again."],
    blocked: ["Máy tính chưa thực hiện được thao tác. Kiểm tra quyền nhập liệu rồi thử lại.", "The computer could not perform the operation. Check typing access and retry."],
    uncertain: ["Chưa xác minh được kết quả sửa. Kiểm tra ô trên máy tính trước khi thao tác tiếp.", "The edit outcome could not be verified. Check the computer before continuing."],
    waiting: ["Chưa nhận được kết quả. Dùng Kiểm tra / thử lại thao tác để xác nhận cùng một lần sửa.", "The result was not received. Check / retry operation confirms the same edit."],
    disconnected: ["Phiên kết nối đã kết thúc. Bản gần nhất vẫn được giữ để khôi phục.", "The connection ended. The most recent text is kept for recovery."],
  };
  const text = (key) => words[key]?.[options.english() ? 1 : 0] ?? "";
  let recent = null;
  let pending = null;
  let reference = options.reference ?? null;
  let suggestion = null;
  let busy = false;
  let composing = false;
  let message = "";
  let version = 0;
  try {
    const saved = JSON.parse(sessionStorage.getItem(storageKey));
    if (typeof saved?.text === "string" && saved.text.length <= 2000) recent = { ...saved, editable: false };
    const savedOperation = JSON.parse(sessionStorage.getItem(operationKey));
    const payload = savedOperation?.payload;
    if (savedOperation?.token === options.token() && options.token() &&
        /^[A-Za-z0-9_-]{16,64}$/.test(payload?.operation ?? "") &&
        Number.isSafeInteger(payload.sequence) && payload.sequence > 0 &&
        Number.isSafeInteger(payload.revision) && payload.revision > 0 &&
        (payload.action === "undo" || (payload.action === "replace" && typeof payload.text === "string" &&
          payload.text.trim() && payload.text.length <= 2000))) pending = savedOperation;
  } catch {
    // Recovery remains available for the open page when storage is unavailable.
  }

  function persist() {
    try {
      if (recent) sessionStorage.setItem(storageKey, JSON.stringify(recent));
      if (pending) sessionStorage.setItem(operationKey, JSON.stringify(pending));
      else sessionStorage.removeItem(operationKey);
    } catch {
      // Keep the draft, recent text and operation in memory.
    }
  }
  function currentReference() {
    return recent?.token === options.token() && recent.sequence > 0 && recent.revision > 0 && !recent.undone
      ? { token: recent.token, sequence: recent.sequence, revision: recent.revision } : null;
  }
  function sameReference(value) {
    const current = currentReference();
    return value && current && value.token === current.token && value.sequence === current.sequence && value.revision === current.revision;
  }
  function locked() { return busy || pending !== null; }
  function render() {
    for (const label of document.querySelectorAll("[data-edit-text]")) label.textContent = text(label.dataset.editText);
    const editable = options.canEdit() && !locked();
    command.readOnly = !editable;
    previewButton.disabled = !editable || composing;
    apply.disabled = !editable || !suggestion?.text || composing;
    occurrence.disabled = !editable || composing;
    occurrence.setAttribute("aria-label", text("choose"));
    recentPanel.hidden = !recent;
    recentText.textContent = recent?.text ?? "";
    recentHint.textContent = reference ? text("editing") : text(recent?.editable ? "supported" : "unsupported");
    restore.disabled = !editable || !recent;
    undo.disabled = !editable || !options.connected() || !recent?.editable || recent.undone;
    update.hidden = !reference;
    update.disabled = !editable || !options.connected() || !recent?.editable || !sameReference(reference) || !options.draft().trim() || options.draft().length > 2000;
    retry.hidden = pending === null;
    recovery.hidden = pending === null;
    retry.disabled = busy || !options.connected();
    status.textContent = text(message || (pending ? "waiting" : ""));
  }
  function invalidate() {
    suggestion = null;
    review.hidden = true;
    occurrence.hidden = true;
  }
  function setDraft(value, nextReference) {
    const beforeReference = reference;
    reference = nextReference;
    options.setDraft(value, beforeReference);
  }
  function showPreview(selected) {
    if (!options.canEdit() || locked() || composing) return;
    const draft = options.draft();
    const base = draft.trim() ? draft : recent?.text ?? "";
    if (!base) { message = "empty"; render(); return; }
    const result = previewQuickEdit(base, command.value, selected);
    message = result.error ?? "";
    suggestion = { ...result, base, draft, reference: draft.trim() ? reference : currentReference() };
    if (result.error === "ambiguous") {
      const placeholder = document.createElement("option");
      placeholder.value = "";
      placeholder.textContent = text("choose");
      occurrence.replaceChildren(placeholder);
      result.matches.forEach((match, index) => {
        const option = document.createElement("option");
        option.value = String(match.start);
        option.textContent = `${text("occurrence")} ${index + 1}: ${base.slice(Math.max(0, match.start - 18), match.end + 18)}`;
        occurrence.append(option);
      });
      occurrence.value = "";
      occurrence.hidden = false;
    } else if (!result.error) {
      preview.textContent = result.text;
      review.hidden = false;
    } else review.hidden = true;
    render();
  }
  function applyPreview() {
    if (!options.canEdit() || locked() || !suggestion?.text) return;
    if (options.draft() !== suggestion.draft || (!suggestion.draft.trim() && recent?.text !== suggestion.base)) {
      invalidate(); message = "stale"; render(); return;
    }
    const value = suggestion.text;
    const target = suggestion.reference;
    invalidate();
    setDraft(value, target);
    render();
  }
  async function refresh() {
    if (!options.supported() || !options.token() || busy || pending || options.hasPendingSend()) return;
    const token = options.token();
    const requestVersion = ++version;
    try {
      const result = await options.request("/api/recent");
      if (requestVersion !== version || token !== options.token() || busy || pending || options.hasPendingSend()) return;
      if (result.status === 401) { options.unauthorized(); return; }
      if (result.status === 200 && message === "disconnected") message = "";
      if (result.status === 200 && result.data.available && typeof result.data.text === "string" && result.data.text.length <= 2000) {
        recent = { ...result.data, token };
      } else if (recent) recent.editable = false;
      persist();
      options.changed();
    } catch {
      if (requestVersion !== version || token !== options.token()) return;
      if (recent) recent.editable = false;
      render();
    }
  }
  async function perform(action) {
    if (busy || !options.connected()) return;
    if (!pending) {
      if (!options.canEdit() || !recent?.editable || recent.undone ||
          (action === "replace" && (!sameReference(reference) || !options.draft().trim() || options.draft().length > 2000))) return;
      const bytes = crypto.getRandomValues(new Uint8Array(24));
      const operation = btoa(String.fromCharCode(...bytes)).replace(/\+/g, "-").replace(/\//g, "_");
      pending = { token: options.token(), payload: {
        sequence: recent.sequence, revision: recent.revision, operation, action,
        ...(action === "replace" ? { text: options.draft() } : {}),
      } };
      persist();
    }
    if (pending.token !== options.token()) { disconnect(); return; }
    busy = true;
    version++;
    options.changed();
    const operation = pending;
    try {
      const result = await options.request("/api/recent/edit", operation.payload);
      if (operation.token !== options.token()) return;
      if (result.status === 401) { options.unauthorized(); return; }
      if (result.status !== 200 && result.status !== 409 && result.status !== 400) throw new Error("Unconfirmed edit");
      if (result.status === 200 && !["applied", "changed", "unsupported", "no_focus", "blocked", "uncertain"].includes(result.data.result)) {
        throw new Error("Unconfirmed edit");
      }
      pending = null;
      const data = result.data;
      if (data.available && typeof data.text === "string" && data.text.length <= 2000) recent = { ...data, token: operation.token };
      if (data.result === "applied") {
        reference = null;
        message = operation.payload.action === "undo" ? "undone" : "updated";
        if (operation.payload.action === "replace") options.clearDraft(operation.payload.text);
      } else {
        message = result.status === 400 ? "tooLong" : data.result || "changed";
        if (recent && !["no_focus", "blocked"].includes(message)) recent.editable = false;
        if (["no_focus", "blocked"].includes(message) && reference?.sequence === operation.payload.sequence &&
            reference?.revision === operation.payload.revision) reference = currentReference();
      }
      persist();
      invalidate();
    } catch {
      message = "waiting";
    } finally {
      busy = false;
      options.changed();
    }
  }
  function disconnect() {
    version++;
    if (recent) recent.editable = false;
    reference = null;
    pending = null;
    message = recent || pending ? "disconnected" : "";
    persist();
    invalidate();
    render();
  }
  previewButton.addEventListener("click", () => { invalidate(); showPreview(); });
  occurrence.addEventListener("change", () => {
    if (occurrence.value !== "") showPreview(Number(occurrence.value));
  });
  command.addEventListener("input", () => { invalidate(); message = ""; render(); });
  command.addEventListener("compositionstart", () => { composing = true; render(); });
  command.addEventListener("compositionend", () => { composing = false; render(); });
  apply.addEventListener("click", applyPreview);
  restore.addEventListener("click", () => {
    if (!recent || !options.canEdit() || locked()) return;
    setDraft(recent.text, currentReference());
    message = "restored";
    render();
  });
  undo.addEventListener("click", () => perform("undo"));
  update.addEventListener("click", () => perform("replace"));
  retry.addEventListener("click", () => perform());
  render();
  return {
    locked, render, refresh, disconnect,
    reference: () => reference,
    setReference: (value) => { reference = value; },
    draftChanged: invalidate,
    sent(value, sequence) {
      version++;
      recent = { text: value, token: options.token(), sequence, revision: 1, editable: false, undone: false };
      reference = null;
      message = "";
      persist();
      invalidate();
    },
  };
}
