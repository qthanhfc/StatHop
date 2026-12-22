"use strict";

const inboxWords = {
  inboxTitle: ["Từ máy tính gửi xuống", "Files from PC"],
  inboxEmpty: ["Chọn hoặc kéo tệp vào cửa sổ StatHop trên PC để gửi về đây.", "Choose or drop a file in StatHop on your PC to send it here."],
  inboxRetry: ["Mất kết nối với PC. Đang thử lại…", "Lost connection to the PC. Retrying…"],
  inboxDownload: ["Tải xuống", "Download"],
  inboxRelease: ["Bỏ bản tải tạm", "Clear temporary copy"],
  inboxCacheFull: ["Bộ nhớ tải tạm đã đầy. Lưu tệp cần giữ rồi chọn Bỏ bản tải tạm để tải thêm.", "Temporary downloads are full. Save the files you need, then clear a temporary copy to download more."],
  inboxDownloading: ["Đang tải…", "Downloading…"],
  inboxDownloadRetry: ["Thử tải lại", "Retry download"],
  inboxSaveFile: ["Lưu vào Tệp", "Save file"],
  inboxSwipe: ["Vuốt tệp sang phải để hiện nút Xóa.", "Swipe a file right to reveal Remove."],
  inboxActions: ["Thao tác cho", "Actions for"],
  inboxDelete: ["Xóa", "Remove"],
  inboxDeleteFailed: ["Chưa xóa được tệp. Hãy thử lại.", "Could not remove the file. Try again."],
};

function phoneInbox({ language, unauthorized, received }) {
  const panel = document.querySelector("#inbox");
  const list = document.querySelector("#inbox-files");
  const count = document.querySelector("#inbox-count");
  const sectionCount = document.querySelector("#inbox-section-count");
  const status = document.querySelector("#inbox-status");
  let token = "";
  let version;
  let files = [];
  let controller = null;
  let retry;
  let offline = false;
  let openRow = null;
  let deleting = null;
  let failedRemoval = "";
  const rowMenus = new WeakMap();

  function renderStatus() {
    const removalFailed = failedRemoval && files.some((file) => file.id === failedRemoval);
    const key = removalFailed ? "inboxDeleteFailed" : offline ? "inboxRetry" : files.length ? "inboxSwipe" : "inboxEmpty";
    const text = language.text(key);
    if (status.textContent !== text) status.textContent = text;
    status.dataset.swipeHint = String(key === "inboxSwipe");
  }

  function revealDelete(row, show) {
    if (openRow && openRow !== row) {
      openRow.dataset.deleteOpen = "false";
      rowMenus.get(openRow)?.setAttribute("aria-expanded", "false");
    }
    openRow = show ? row : null;
    row.dataset.deleteOpen = String(show);
    rowMenus.get(row)?.setAttribute("aria-expanded", String(show));
  }

  function swipeToReveal(row, card, actions, remove) {
    let start;
    let blockClick = false;
    row.addEventListener("pointerdown", (event) => {
      if (start || event.isPrimary === false) return;
      blockClick = false;
      if (event.target === remove || event.target?.className === "inbox-more" || (event.pointerType !== "touch" && event.pointerType !== "pen") ||
        window.matchMedia?.("(hover: hover) and (pointer: fine)")?.matches) return;
      start = { id: event.pointerId, x: event.clientX, y: event.clientY, wasOpen: openRow === row, width: 0 };
    });
    row.addEventListener("pointermove", (event) => {
      if (!start || start.id !== event.pointerId) return;
      const dx = event.clientX - start.x;
      if (!start.width) {
        const dy = Math.abs(event.clientY - start.y);
        if (Math.abs(dx) < 8 && dy < 8) return;
        if (dy >= Math.abs(dx) || (dx < 0 && !start.wasOpen)) {
          start = undefined;
          return;
        }
        start.width = actions.offsetWidth;
        if (!start.width) return;
        if (openRow && openRow !== row) revealDelete(openRow, false);
        row.dataset.swiping = "true";
        blockClick = true;
        try { row.setPointerCapture?.(event.pointerId); } catch { /* The pointer may already be cancelled. */ }
      }
      const offset = Math.max(0, Math.min(start.width, (start.wasOpen ? start.width : 0) + dx));
      card.style.transform = `translateX(${offset}px)`;
    });

    function finish(event, cancelled) {
      if (!start || start.id !== event.pointerId) return;
      const { width, wasOpen } = start;
      const dx = event.clientX - start.x;
      start = undefined;
      if (!width) return;
      const open = wasOpen ? dx > -width / 3 : dx >= width / 3;
      revealDelete(row, cancelled ? wasOpen : open);
      delete row.dataset.swiping;
      card.style.transform = "";
    }

    row.addEventListener("pointerup", (event) => finish(event, false));
    row.addEventListener("pointercancel", (event) => finish(event, true));
    row.addEventListener("lostpointercapture", (event) => {
      if (event.target === row) finish(event, true);
    });
    row.addEventListener("click", (event) => {
      if (blockClick && event.detail !== 0) {
        event.preventDefault();
        event.stopPropagation();
      }
      blockClick = false;
    }, true);
  }

  const prepared = new Map();
  const failedDownloads = new Map();
  const maxPreparedBytes = 128 * 2 ** 20;
  const maxPreparedFiles = 12;
  let downloadRequest;
  const acknowledged = new Map();
  const pendingReceipts = new Map();
  let posting = false;

  function discardDownload(id) {
    const saved = prepared.get(id);
    if (saved) URL.revokeObjectURL(saved.url);
    prepared.delete(id);
  }

  async function postReceipts() {
    if (posting || !token) return;
    posting = true;
    const session = token;
    try {
      for (const [id, receipt] of pendingReceipts) {
        const client = new AbortController();
        const timeout = setTimeout(() => client.abort(), 5000);
        let res;
        try { res = await fetch("/api/inbox/" + encodeURIComponent(id) + "/receipt", {
          method: "POST", headers: { Authorization: "Bearer " + session, "Content-Type": "application/json" },
          body: JSON.stringify(receipt), credentials: "omit", cache: "no-store", signal: client.signal,
        }); } finally { clearTimeout(timeout); }
        if (session !== token) break;
        if (res.status !== 204 && res.status !== 404) break;
        if (pendingReceipts.get(id) === receipt) pendingReceipts.delete(id);
        acknowledged.set(id, receipt.state);
      }
    } catch { /* The next inbox poll retries an unconfirmed receipt. */ }
    finally { posting = false; }
  }

  function visibleReceipts() {
    if (!token || panel.hidden || document.hidden || document.querySelector("#panel-images").hidden || document.querySelector("#phone-settings").open) return;
    for (const file of files) {
      if (!acknowledged.has(file.id) && !pendingReceipts.has(file.id)) pendingReceipts.set(file.id, {state:"visible",size:0});
    }
    void postReceipts();
  }

  async function fetchFile(event, file) {
    if (prepared.has(file.id)) return;
    event.preventDefault();
    if (downloadRequest) return;
    const used = Array.from(prepared.values()).reduce((sum, entry) => sum + entry.size, 0);
    if (prepared.size >= maxPreparedFiles || used + file.size > maxPreparedBytes) {
      failedDownloads.set(file.id, "inboxCacheFull");
      renderFiles();
      return;
    }
    const session = token;
    const controller = new AbortController();
    const current = { controller, id: file.id, loaded: 0, progress: null };
    downloadRequest = current;
    failedDownloads.delete(file.id);
    const timeout = setTimeout(() => controller.abort(), 185000);
    renderFiles();
    try {
      const response = await fetch(file.download, { signal: controller.signal, credentials:"omit", cache:"no-store", referrerPolicy:"no-referrer" });
      if (!response.ok || response.status !== 200) throw new Error("download");
      const reader = response.body?.getReader();
      let blob;
      if (reader) {
        const chunks = [];
        try {
          for (;;) {
            const { value, done } = await reader.read();
            if (done) break;
            current.loaded += value.byteLength;
            if (current.loaded > file.size) {
              controller.abort();
              throw new Error("size");
            }
            chunks.push(value);
            if (current.progress) current.progress.value = current.loaded;
          }
        } finally {
          reader.releaseLock();
        }
        blob = new Blob(chunks, { type: response.headers.get("Content-Type") || "application/octet-stream" });
      } else {
        blob = await response.blob();
      }
      if (blob.size !== file.size) throw new Error("size");
      if (session !== token || !files.some(item => item.id === file.id)) return;
      prepared.set(file.id, { url: URL.createObjectURL(blob), size: blob.size });
      pendingReceipts.set(file.id,{state:"received",size:blob.size});
      void postReceipts();
    } catch {
      if (session === token && files.some(item => item.id === file.id)) failedDownloads.set(file.id, "inboxDownloadRetry");
    } finally {
      clearTimeout(timeout);
      if (downloadRequest === current) {
        downloadRequest = undefined;
        renderFiles();
      }
    }
  }

  document.addEventListener("syncvoice-inbox-visible",visibleReceipts);

  function fileRow(file) {
    const row = document.createElement("li");
    row.dataset.inboxRow = file.id;
    const actions = document.createElement("div");
    actions.className = "inbox-file-actions";
    const remove = document.createElement("button");
    remove.type = "button";
    remove.className = "inbox-delete";
    remove.textContent = language.text("inboxDelete");
    remove.setAttribute("aria-label", remove.textContent + " " + file.name);
    remove.addEventListener("focus", () => revealDelete(row, true));
    remove.addEventListener("click", () => removeFile(file, remove));
    actions.append(remove);
    const card = document.createElement("div");
    card.className = "inbox-file";
    const info = document.createElement("div");
    info.className = "inbox-file-info";
    const name = document.createElement("strong");
    name.textContent = file.name;
    name.dir = "auto";
    const size = document.createElement("small");
    const unit = file.size >= 1024 ** 2 ? ["MiB", 1024 ** 2] : file.size >= 1024 ? ["KiB", 1024] : ["B", 1];
    size.textContent = (file.size / unit[1]).toLocaleString(language.english ? "en" : "vi", { maximumFractionDigits: 1 }) + " " + unit[0];
    if (file.preview) {
      const preview = document.createElement("img");
      preview.alt = "";
      preview.loading = "lazy";
      preview.referrerPolicy = "no-referrer";
      preview.src = file.preview;
      preview.addEventListener("error", () => { preview.hidden = true; });
      card.append(preview);
    } else {
      card.dataset.extension = file.name.match(/\.([A-Za-z0-9]{1,5})$/)?.[1].toUpperCase() || "FILE";
    }
    info.append(name, size);
    const saved = prepared.get(file.id);
    if (saved) {
      const receipt = document.createElement("small");
      receipt.className = "inbox-receipt";
      receipt.textContent = language.english ? "✓ Fully downloaded" : "✓ Đã tải đủ";
      info.append(receipt);
      const release = document.createElement("button");
      release.type = "button";
      release.className = "inbox-release";
      release.textContent = language.text("inboxRelease");
      release.setAttribute("aria-label", release.textContent + " " + file.name);
      release.addEventListener("click", () => {
        discardDownload(file.id);
        for (const [id, reason] of failedDownloads) if (reason === "inboxCacheFull") failedDownloads.delete(id);
        renderFiles();
        Array.from(list.children).find((item) => item.dataset.inboxRow === file.id)?.querySelector("a")?.focus?.();
      });
      info.append(release);
    } else if (failedDownloads.get(file.id) === "inboxCacheFull") {
      const hint = document.createElement("small");
      hint.textContent = language.text("inboxCacheFull");
      hint.className = "inbox-receipt";
      info.append(hint);
    }
    const download = document.createElement("a");
    download.href = saved ? saved.url : file.download;
    download.download = file.name;
    download.referrerPolicy = "no-referrer";
    const isDownloading = downloadRequest?.id === file.id;
    download.textContent = language.text(saved ? "inboxSaveFile" :
      isDownloading ? "inboxDownloading" : failedDownloads.get(file.id) === "inboxDownloadRetry" ? "inboxDownloadRetry" : "inboxDownload");
    if (isDownloading) download.setAttribute("aria-disabled", "true");
    download.addEventListener("click", event => fetchFile(event, file));
    download.setAttribute("aria-label", download.textContent + " " + file.name);
    const more = document.createElement("button");
    more.type = "button";
    more.className = "inbox-more reconnect";
    more.textContent = "⋯";
    more.setAttribute("aria-label", language.text("inboxActions") + " " + file.name);
    more.setAttribute("aria-expanded", "false");
    rowMenus.set(row, more);
    more.addEventListener("click", () => {
      if (openRow === row) revealDelete(row, false);
      else { revealDelete(row, true); remove.focus?.(); }
    });
    row.addEventListener("keydown", (event) => {
      if (event.key === "Escape" && openRow === row) {
        event.preventDefault();
        revealDelete(row, false);
        more.focus();
      }
    });
    card.append(info);
    swipeToReveal(row, card, actions, remove);
    row.append(actions, card, download, more);
    if (isDownloading) {
      const bar = document.createElement("progress");
      bar.max = Math.max(1, file.size);
      bar.value = downloadRequest.loaded;
      bar.setAttribute("aria-label", download.textContent + " " + file.name);
      downloadRequest.progress = bar;
      row.append(bar);
    }
    return row;
  }

  function renderFiles() {
    openRow = null;
    list.replaceChildren(...files.map(fileRow));
    count.textContent = sectionCount.textContent = String(files.length);
    count.hidden = sectionCount.hidden = files.length === 0;
    renderStatus();
  }

  async function removeFile(file, button) {
    if (!token || deleting) return;
    const request = new AbortController();
    deleting = request;
    button.disabled = true;
    failedRemoval = "";
    renderStatus();
    const timeout = setTimeout(() => request.abort(), 5000);
    try {
      const response = await fetch("/api/inbox/" + encodeURIComponent(file.id), {
        method: "DELETE", headers: { Authorization: "Bearer " + token },
        cache: "no-store", credentials: "omit", signal: request.signal,
      });
      if (request !== deleting) return;
      if (response.status === 401) {
        unauthorized();
        return;
      }
      if (response.status !== 204) throw new Error("Could not remove inbox file");
      // Discard any inbox response that could still include the removed file.
      pause();
      version = undefined;
      offline = false;
      files = files.filter((entry) => entry.id !== file.id);
      if (downloadRequest?.id === file.id) downloadRequest.controller.abort();
      discardDownload(file.id);
      failedDownloads.delete(file.id);
      renderFiles();
      poll();
    } catch {
      if (request === deleting) {
        failedRemoval = file.id;
        renderStatus();
      }
    } finally {
      clearTimeout(timeout);
      if (request === deleting) deleting = null;
      button.disabled = false;
    }
  }

  function pause() {
    controller?.abort();
    controller = null;
    clearTimeout(retry);
    retry = undefined;
  }

  function poll() {
    if (!token || document.hidden || controller || retry !== undefined) return;
    controller = new AbortController();
    void refresh(controller);
  }

  async function refresh(request) {
    const timeout = setTimeout(() => request.abort(), 24000);
    let failed = false;
    try {
      const path = "/api/inbox" + (version === undefined ? "" : "?after=" + version);
      const response = await fetch(path, {
        headers: { Authorization: "Bearer " + token },
        cache: "no-store", credentials: "omit", signal: request.signal,
      });
      if (request !== controller) return;
      if (response.status === 401) {
        unauthorized();
        return;
      }
      if (response.status !== 200) throw new Error("Inbox unavailable");
      const data = await response.json();
      if (request !== controller) return;
      if (!Number.isSafeInteger(data.version) || !Array.isArray(data.files)) throw new Error("Invalid inbox");
      offline = false;
      if (version !== data.version) {
        const old = new Set(files.map((file) => file.id));
        version = data.version;
        files = data.files;
        const present = new Set(files.map(file=>file.id));
        for (const id of prepared.keys()) if (!present.has(id)) discardDownload(id);
        for (const id of failedDownloads.keys()) if (!present.has(id)) failedDownloads.delete(id);
        if (downloadRequest && !present.has(downloadRequest.id)) downloadRequest.controller.abort();
        for (const id of acknowledged.keys()) if (!present.has(id)) acknowledged.delete(id);
        for (const id of pendingReceipts.keys()) if (!present.has(id)) pendingReceipts.delete(id);
        renderFiles();
        if (files.some((file) => !old.has(file.id))) received();
      } else {
        renderStatus();
      }
      visibleReceipts();
      void postReceipts();
    } catch {
      if (request === controller) {
        failed = offline = true;
        renderStatus();
      }
    } finally {
      clearTimeout(timeout);
      if (request === controller) {
        controller = null;
        if (failed) {
          retry = setTimeout(() => { retry = undefined; poll(); }, 2000);
        } else {
          poll();
        }
      }
    }
  }

  document.addEventListener("visibilitychange", () => {
    if (document.hidden) pause();
    else poll();
  });
  window.addEventListener("online", () => { pause(); poll(); });
  language.onChange(renderFiles);

  return {
    update(session) {
      if (token !== session) {
        downloadRequest?.controller.abort();
        downloadRequest = undefined;
        for (const id of prepared.keys()) discardDownload(id);
        failedDownloads.clear();
        acknowledged.clear();
        pendingReceipts.clear();
        pause();
        deleting?.abort();
        deleting = null;
        failedRemoval = "";
        token = session;
        version = undefined;
        files = [];
        offline = false;
        renderFiles();
      }
      poll();
    },
  };
}
