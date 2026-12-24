"use strict";

const scannerWords = {
  scanDoc: ["Tài liệu", "Doc"],
  scanBoard: ["Bảng", "Board"],
  scanCard: ["Thẻ", "Card"],
  scanDone: ["Xong", "Done"],
  scanEdit: ["Sửa", "Edit"],
  scanTranslate: ["Dịch", "Translate"],
  scanAdd: ["+ Trang", "+ Page"],
  scanRecognize: ["Nhận dạng chữ", "Recognize text"],
  scanNoText: ["Không tìm thấy chữ. Thử chỉnh mép hoặc chụp lại rõ hơn.", "No text found. Adjust the edges or retake a clearer photo."],
  scanMissingPages: ["Chưa nhận được chữ ở trang {pages}. Kiểm tra ảnh hoặc chụp lại.", "No text found on page(s) {pages}. Check the photos or retake them."],
  scanTextEditHint: ["Có thể sửa chữ trước khi sao chép hoặc gửi. Bản sửa không đổi lớp chữ trong PDF.", "Edit the text before copying or sending. Edits do not change the PDF text layer."],
  scanTextClear: ["Xóa chữ OCR", "Clear OCR text"],
  scanCancelOCR: ["Dừng nhận dạng", "Stop recognition"],
  scanOCRCancelled: ["Đã dừng nhận dạng. Ảnh vẫn được giữ.", "Recognition stopped. Your photos are kept."],
  scanTitle: ["Quét tài liệu", "Scan document"],
  scanClose: ["Đóng", "Close"],
  scanTake: ["Chụp trang", "Take photo"],
  scanImport: ["Chọn ảnh có sẵn", "Choose photos"],
  scanEdge: ["Chỉnh mép", "Adjust edges"],
  scanRotate: ["Xoay 90°", "Rotate 90°"],
  scanRetake: ["Chụp lại", "Retake"],
  scanUp: ["Lên", "Move up"],
  scanDown: ["Xuống", "Move down"],
  scanRemove: ["Bỏ trang", "Remove page"],
  scanApply: ["Áp dụng khung", "Apply crop"],
  scanCancel: ["Hủy chỉnh mép", "Cancel crop"],
  scanCreate: ["Tạo PDF", "Create PDF"],
  scanQueue: ["Đưa PDF vào danh sách gửi", "Add PDF to send queue"],
  scanPage: ["Trang {page}", "Page {page}"],
  scanCount: ["{pages} trang", "{pages} pages"],
  scanTopLeft: ["Góc trên trái", "Top left corner"],
  scanTopRight: ["Góc trên phải", "Top right corner"],
  scanBottomRight: ["Góc dưới phải", "Bottom right corner"],
  scanBottomLeft: ["Góc dưới trái", "Bottom left corner"],
  scanPageReady: ["Đã căn mép và chỉnh nghiêng.", "Page aligned and cropped."],
  scanClipped: ["Đã căn phần trang có trong ảnh. Chụp lùi lại để lấy đủ mép giấy.", "Visible page aligned. Retake from farther away to capture every edge."],
  scanCheckEdges: ["Hãy kiểm tra mép trang. Chọn Chỉnh mép để kéo bốn góc.", "Check the page edges. Choose Adjust edges to move the four corners."],
  scanEditing: ["Kéo bốn góc đến mép giấy.", "Drag the four corners to the paper edges."],
  scanProcessing: ["Đang xử lý trang…", "Processing page…"],
  scanBuilding: ["Đang ghép PDF…", "Creating PDF…"],
  scanOCR: ["Thêm lớp chữ tiếng Việt khi tạo PDF", "Add a Vietnamese text layer to the PDF"],
  scanSkipOCR: ["Tạo PDF từ ảnh", "Create image-only PDF"],
  scanOCRLoading: ["Đang tải bộ nhận dạng chữ…", "Loading text recognition…"],
  scanOCRReading: ["Đang nhận dạng chữ trang {page}/{pages}…", "Recognizing text on page {page}/{pages}…"],
  scanOCRSummary: ["Có chữ tìm kiếm được ở {count}/{pages} trang", "Searchable text on {count}/{pages} pages"],
  scanOCRFailed: ["Chưa nhận dạng được chữ. Ảnh vẫn được giữ, hãy thử lại.", "Could not recognize the text. Your photos are kept, try again."],
  scanOCRUnsupported: ["Trình duyệt này đang chặn bộ nhận dạng chữ. Hãy tắt Chế độ phong tỏa (Lockdown Mode) cho trang này rồi thử lại.", "This browser blocks text recognition. Turn off Lockdown Mode for this page, then try again."],
  scanPDFWithoutText: ["Đã tạo PDF từ ảnh. Chưa thêm được lớp chữ.", "Image PDF created. The text layer could not be added."],
  scanTextShow: ["Xem chữ OCR", "View recognized text"],
  scanTextCopy: ["Sao chép chữ", "Copy text"],
  scanTextCopied: ["Đã sao chép chữ.", "Text copied."],
  scanTextCopySelected: ["Chữ đã được bôi chọn. Chạm giữ rồi chọn Sao chép.", "Text selected. Touch and hold, then choose Copy."],
  scanTextSend: ["Gắn chữ vào ô chat", "Paste text into chat"],
  scanTextHint: ["Đặt con trỏ trong ô chat trên PC trước khi gắn chữ.", "Focus the chat composer on your PC before pasting."],
  scanTextSending: ["Đang gửi chữ…", "Sending text…"],
  scanTextCheck: ["Kiểm tra lần gửi chữ", "Check text delivery"],
  scanTextPending: ["Chạm Kiểm tra lần gửi chữ để xác nhận kết quả.", "Tap Check text delivery to confirm the result."],
  scanTextPasted: ["Đã yêu cầu dán chữ vào ô chat trên PC.", "Text paste requested in the PC composer."],
  scanTextFocus: ["Đặt lại con trỏ trong ô chat trên PC rồi thử lại.", "Refocus the chat composer on your PC, then try again."],
  scanTextUncertain: ["Hãy kiểm tra ô chat trên PC trước khi gắn chữ lần nữa.", "Check the PC composer before pasting the text again."],
  scanTextAgain: ["Bạn có thể gắn lại chữ vào ô chat.", "You can paste the text into chat again."],
  scanTextInvalid: ["Chọn phần chữ hợp lệ để gửi.", "Select valid text to send."],
  scanTextTooLarge: ["Đoạn chữ quá dài. Hãy bôi chọn một đoạn ngắn hơn để gửi.", "This text is too long. Select a shorter passage to send."],
  scanTextClipboardChanged: ["Clipboard trên PC vừa thay đổi. Kiểm tra rồi gắn chữ lại.", "The clipboard on your PC changed. Check it, then paste again."],
  scanTextBusy: ["Máy tính đang xử lý lượt gửi khác. Hãy thử lại sau một chút.", "Your computer is processing another transfer. Try again in a moment."],
  scanBadPhoto: ["Không đọc được ảnh. Hãy chụp lại hoặc chọn ảnh JPEG/PNG.", "Could not read the photo. Retake it or choose a JPEG/PNG photo."],
  scanInvalidCorners: ["Đặt bốn góc theo thứ tự quanh mép giấy.", "Place the four corners in order around the paper."],
  scanProcessingFailed: ["Chưa xử lý được bản quét. Hãy thử lại.", "Could not process the scan. Try again."],
  scanQueueBusy: ["Hãy hoàn tất lượt gửi hiện tại rồi thêm PDF.", "Finish the current transfer before adding this PDF."],
  scanTooLarge: ["Bản quét vượt {limit} MiB. Hãy bỏ bớt trang hoặc gửi thành hai tệp.", "The scan exceeds {limit} MiB. Remove some pages or send them as two files."],
};

const scanTextOutcomes = {
  paste_requested: ["scanTextPasted", "ready"],
  paste_uncertain: ["scanTextUncertain", "error"],
  focus_changed: ["scanTextFocus", "error"],
  paste_blocked: ["blocked", "error"],
  clipboard_busy: ["clipboard_busy", "error"],
  clipboard_changed: ["scanTextClipboardChanged", "error"],
  image_conflict: ["scanTextUncertain", "error"],
  not_started: ["scanTextAgain", "ready"],
  busy: ["scanTextBusy", "error"],
  invalid_scan_text: ["scanTextInvalid", "error"],
  scan_text_too_large: ["scanTextTooLarge", "error"],
};

function documentScanner({ language, addDocument, request, copyFieldSelection, unauthorized }) {
  const find = (name) => document.querySelector("#scan-" + name);
  const progressBar = find("progress");
  const skipOCR = find("skip-ocr"), recognize = find("recognize"), cancelOCR = find("cancel-ocr");
  const panel = find("panel"), open = find("open"), close = find("close");
  const camera = find("camera"), gallery = find("file"), take = find("take"), importFiles = find("import");
  const list = find("pages"), editor = find("editor"), preview = find("preview"), crop = find("crop");
  const canvas = find("canvas"), guides = find("guides");
  const pageActions = find("page-actions"), cropActions = find("crop-actions"), pdfActions = find("pdf-actions");
  const edge = find("edge"), rotate = find("rotate"), retake = find("retake"), remove = find("remove");
  const up = find("up"), down = find("down"), apply = find("apply"), cancel = find("cancel");
  const create = find("create"), enqueue = find("queue"), summary = find("summary"), status = find("status");
  const ocr = find("ocr"), ocrOption = find("ocr-option");
  const textPanel = find("text-panel"), textField = find("text"), textCopy = find("copy-text"), textSend = find("send-text");
  const textHint = find("text-hint"), textStatus = find("text-status");
  const corners = ["scanTopLeft", "scanTopRight", "scanBottomRight", "scanBottomLeft"].map((label, index) => ({
    label, button: find("corner-" + index),
  }));
  const tools = find("tools"), thumb = find("thumb"), currentPage = find("current");
  const word = (vi, en) => language.english ? en : vi;
  function showTools(visible) {
    tools.hidden = !visible;
    thumb.setAttribute("aria-expanded", String(visible));
    currentPage.setAttribute("aria-expanded", String(visible));
  }
  for (const button of [thumb, currentPage]) button.addEventListener("click", () => showTools(true));
  find("done").addEventListener("click", () => showTools(false));
  find("add").addEventListener("click", () => { if (paired && !editing && !busy) gallery.click(); });
  find("format").addEventListener("click", () => { if (!ocr.disabled) ocr.click(); });
  preview.addEventListener("click", () => { if (!busy && !editing) edge.click(); });
  panel.addEventListener("keydown", event => {
    if (event.key === "Escape") {
      if (editing && !busy) cancel.click();
      else showTools(false);
    }
  });
  const fullPage = () => [{ x: 0, y: 0 }, { x: 1, y: 0 }, { x: 1, y: 1 }, { x: 0, y: 1 }];
  const text = (key, fields = {}) => language.text(key).replace(/\{(\w+)\}/g, (_, name) => String(fields[name] ?? ""));
  const pages = [];
  const imageEdge = 2200;
  let selected = -1;
  let active = false;
  let paired = false;
  let busy = false;
  let maxBytes = 0;
  let pdf;
  let pdfTextPages = null;
  let recognition = null;
  let revision = 0;
  let ocrPage = 0;
  let recognizing = "";
  let useImagesOnly = false;
  let scanText;
  let pendingText = null;
  let sendingText = false;
  let textEpoch = 0;
  let textMessage = "";
  let textMessageState = "";
  let editing;
  let capturingReplacement = null;
  let message = "";
  let messageState = "";
  let messageDetail = "";
  let ocrProgress = 0;
  let worker;
  let engine;
  let nextJob = 0;
  const jobs = new Map();

  const failure = (key, detail = "") => Object.assign(new Error(key), { detail });

  function stopEngine() {
    engine?.runner.terminate();
    engine = undefined;
  }

  // Run the text recognition worker for scanner-worker.js, which cannot start
  // a worker by itself in every browser.
  function runEngine({ engine: id, url, message, stop }) {
    if (url) {
      stopEngine();
      const owner = worker;
      const reply = (details) => {
        if (engine?.id === id) owner.postMessage({ engine: id, ...details });
      };
      try {
        engine = { id, runner: new Worker(url) };
        engine.runner.addEventListener("message", ({ data }) => reply({ message: data }));
        engine.runner.addEventListener("error", (event) => reply({ error: event.message || "worker crashed" }));
      } catch (error) {
        owner.postMessage({ engine: id, error: error.message || "worker blocked" });
      }
    } else if (engine?.id === id) {
      if (stop) stopEngine();
      else engine.runner.postMessage(message);
    }
  }

  function stopWorker(key, detail) {
    worker?.terminate();
    worker = undefined;
    stopEngine();
    for (const job of jobs.values()) {
      clearTimeout(job.timeout);
      job.reject(failure(key, detail));
    }
    jobs.clear();
  }

  function resetOCRTimeout(job) {
    if (!job.progress) return;
    clearTimeout(job.timeout);
    job.timeout = setTimeout(() => stopWorker("scanOCRFailed", "no response"), 75000);
  }

  async function provideOCRSample(currentWorker, id, file, { maxSide, highContrast, bands }) {
    let canvas, image;
    try {
      // Use the page's Canvas so WebKit can retry without worker canvas support.
      canvas = await photoCanvas(file, maxSide, "high");
      if (bands) {
        const context = canvas.getContext("2d");
        context.fillStyle = "#fff";
        let row = 0;
        for (const [top, bottom] of bands) {
          const start = Math.floor(top * canvas.height);
          if (start > row) context.fillRect(0, row, canvas.width, start - row);
          row = Math.max(row, Math.ceil(bottom * canvas.height));
        }
        context.fillRect(0, row, canvas.width, canvas.height - row);
      }
      if (highContrast) {
        const context = canvas.getContext("2d");
        const pixels = context.getImageData(0, 0, canvas.width, canvas.height);
        for (let i = 0; i < pixels.data.length; i += 4) {
          const light = 77 * pixels.data[i] + 150 * pixels.data[i + 1] + 29 * pixels.data[i + 2];
          const value = light > 180 * 256 ? 255 : 0;
          pixels.data[i] = pixels.data[i + 1] = pixels.data[i + 2] = value;
        }
        context.putImageData(pixels, 0, 0);
      }
      const sample = bands ? await canvasBlob(canvas, "image/png") : await canvasBlob(canvas, "image/jpeg", 0.94);
      image = await sample.arrayBuffer();
    } catch {
      // The worker can keep its first recognition when a retry image fails.
    } finally {
      if (canvas) canvas.width = canvas.height = 1;
    }
    if (currentWorker === worker && jobs.has(id)) {
      currentWorker.postMessage({ id, type: "ocrSample", image }, image ? [image] : []);
    }
  }

  function runWorker(type, details, transfer = [], progress, photos) {
    if (!worker) {
      worker = new Worker("/scanner-worker.js");
      worker.addEventListener("message", ({ data }) => {
        if (data.engine) {
          runEngine(data);
          return;
        }
        const job = jobs.get(data.id);
        if (!job) return;
        if (data.ocrSample) {
          resetOCRTimeout(job);
          void provideOCRSample(worker, data.id, job.photos[data.ocrSample.index], data.ocrSample);
          return;
        }
        if (Number.isInteger(data.ocrPage)) {
          resetOCRTimeout(job);
          job.progress?.(data.ocrPage, data.progress);
          return;
        }
        if (data.error === "scanOCRFailed") {
          stopWorker(data.error, data.detail);
          return;
        }
        clearTimeout(job.timeout);
        jobs.delete(data.id);
        if (data.error) job.reject(failure(data.error, data.detail));
        else job.resolve(data.result);
      });
      worker.addEventListener("error", (event) => stopWorker("scanProcessingFailed", event.message));
    }
    return new Promise((resolve, reject) => {
      const id = ++nextJob;
      const job = { resolve, reject, progress, photos };
      jobs.set(id, job);
      resetOCRTimeout(job);
      try {
        worker.postMessage({ id, type, ...details }, transfer);
      } catch (error) {
        clearTimeout(job.timeout);
        jobs.delete(id);
        reject(error);
      }
    });
  }

  function makeCanvas(width, height) {
    const image = document.createElement("canvas");
    image.width = width;
    image.height = height;
    return image;
  }

  async function photoCanvas(file, maxSide, smoothing) {
    const url = URL.createObjectURL(file);
    try {
      const image = new Image();
      await new Promise((resolve, reject) => {
        image.onload = resolve;
        image.onerror = () => reject(new Error("scanBadPhoto"));
        image.src = url;
      });
      if (image.naturalWidth < 2 || image.naturalHeight < 2) throw new Error("scanBadPhoto");
      const scale = Math.min(1, maxSide / Math.max(image.naturalWidth, image.naturalHeight));
      const result = makeCanvas(Math.max(2, Math.round(image.naturalWidth * scale)),
        Math.max(2, Math.round(image.naturalHeight * scale)));
      const context = result.getContext("2d");
      if (smoothing) context.imageSmoothingQuality = smoothing;
      context.fillStyle = "#fff";
      context.fillRect(0, 0, result.width, result.height);
      context.drawImage(image, 0, 0, result.width, result.height);
      return result;
    } finally {
      URL.revokeObjectURL(url);
    }
  }

  function canvasBlob(image, type = "image/jpeg", quality = 0.9) {
    return new Promise((resolve, reject) => {
      image.toBlob((blob) => {
        if (blob) resolve(blob);
        else reject(new Error("scanProcessingFailed"));
      }, type, quality);
    });
  }

  function imageJob(type, canvas, details = {}) {
    const image = canvas.getContext("2d").getImageData(0, 0, canvas.width, canvas.height);
    return runWorker(type, { image: { width: image.width, height: image.height, data: image.data }, ...details },
      [image.data.buffer]);
  }

  async function encodePage(source) {
    const scale = Math.min(1, 144 / Math.max(source.width, source.height));
    const thumbnail = makeCanvas(Math.max(1, Math.round(source.width * scale)),
      Math.max(1, Math.round(source.height * scale)));
    try {
      thumbnail.getContext("2d").drawImage(source, 0, 0, thumbnail.width, thumbnail.height);
      return { photo: await canvasBlob(source), thumbnail: await canvasBlob(thumbnail), width: source.width, height: source.height };
    } finally {
      thumbnail.width = thumbnail.height = 1;
    }
  }

  async function preparePagePhoto(source, frame, rotation) {
    const pixels = await imageJob("prepare", source, { corners: frame, rotation });
    const output = makeCanvas(pixels.width, pixels.height);
    try {
      output.getContext("2d").putImageData(new ImageData(pixels.data, pixels.width, pixels.height), 0, 0);
      return await encodePage(output);
    } finally {
      output.width = output.height = 1;
    }
  }

  async function readPage(file) {
    const source = await photoCanvas(file, imageEdge);
    const scale = Math.min(1, 640 / Math.max(source.width, source.height));
    const small = makeCanvas(Math.max(2, Math.round(source.width * scale)), Math.max(2, Math.round(source.height * scale)));
    try {
      small.getContext("2d").drawImage(source, 0, 0, small.width, small.height);
      const detected = await imageJob("detect", small);
      const frame = detected?.corners ?? fullPage();
      const original = await canvasBlob(source);
      const images = await preparePagePhoto(source, detected?.corners, 0);
      return { page: { original, frame, rotation: 0, review: !detected, clipped: detected?.clipped }, images };
    } finally {
      source.width = source.height = small.width = small.height = 1;
    }
  }

  function setMessage(key, state = "", detail = "") {
    message = key;
    messageState = state;
    messageDetail = detail;
  }

  function renderStatus() {
    const page = pages[selected];
    const pageStatus = page?.review ? "scanCheckEdges" : page?.clipped ? "scanClipped" : page ? "scanPageReady" : "";
    const statusKey = message || (editing ? "scanEditing" : pageStatus);
    const statusText = text(statusKey, { limit: maxBytes / 2 ** 20, page: ocrPage, pages: pages.length }) +
      (messageDetail ? ` (${messageDetail})` : "");
    if (status.textContent !== statusText) status.textContent = statusText;
    status.dataset.state = messageState;
    progressBar.hidden = !recognizing;
    progressBar.max = Math.max(pages.length, 1);
    if (ocrPage) progressBar.value = ocrPage - 1 + ocrProgress;
    else progressBar.removeAttribute("value");
  }

  function renderText() {
    const hasText = Boolean(textField.value.trim());
    const canEdit = hasText || Boolean(recognition?.recognizedText);
    textPanel.hidden = !canEdit && pendingText === null;
    textField.hidden = find("text-edit-hint").hidden = find("clear-text").hidden = !canEdit;
    textCopy.hidden = !hasText;
    textField.readOnly = busy;
    recognize.disabled = busy || !pages.length || Boolean(editing) || !paired || Boolean(recognition?.recognizedText && hasText);
    find("clear-text").disabled = busy || pendingText !== null || sendingText;
    textSend.hidden = textHint.hidden = !scanText || textPanel.hidden;
    textSend.disabled = sendingText || busy || !scanText || textPanel.hidden;
    textSend.textContent = language.text(sendingText ? "scanTextSending" : pendingText !== null ? "scanTextCheck" : "scanTextSend");
    const status = language.text(textMessage);
    if (textStatus.textContent !== status) textStatus.textContent = status;
    textStatus.hidden = !status;
    textStatus.dataset.state = textMessageState;
  }

  function setTextMessage(key, state = "") {
    textMessage = key;
    textMessageState = state;
    renderText();
  }

  function textSelection() {
    const start = textField.selectionStart;
    const end = textField.selectionEnd;
    if (end > start) return { start, end, value: textField.value.slice(start, end) };
    return { start: 0, end: textField.value.length, value: textField.value };
  }

  async function sendScanText() {
    if (textSend.disabled || textSend.hidden) return;
    const checking = pendingText !== null;
    const sequence = pendingText ?? scanText.next;
    const value = checking ? undefined : textSelection().value;
    if (!checking && !value.trim()) {
      setTextMessage("scanTextInvalid", "error");
      return;
    }
    if (!checking && new TextEncoder().encode(value).length > scanText.maxBytes) {
      setTextMessage("scanTextTooLarge", "error");
      return;
    }
    const epoch = textEpoch;
    pendingText = sequence;
    sendingText = true;
    setTextMessage("");
    try {
      const { status, data } = await request("/api/scan-text/" + sequence, value);
      if (epoch !== textEpoch) return;
      if (status === 401) {
        unauthorized();
        return;
      }
      if (data.result === "processing") {
        setTextMessage("scanTextPending", "ready");
        return;
      }
      const pasteRequested = data.result === "paste_requested" || data.result === "paste_uncertain";
      const validNext = Number.isSafeInteger(data.next);
      if (!Object.hasOwn(scanTextOutcomes, data.result) || (pasteRequested && (!validNext || data.next <= sequence))) {
        throw new Error("Scan text outcome unknown");
      }
      if (validNext) scanText.next = Math.max(scanText.next, data.next);
      pendingText = null;
      setTextMessage(...scanTextOutcomes[data.result]);
    } catch {
      if (epoch === textEpoch) setTextMessage("scanTextPending", "error");
    } finally {
      if (epoch === textEpoch) {
        sendingText = false;
        renderText();
      }
    }
  }

  function clearPDF() {
    pdf = undefined;
    pdfTextPages = null;
  }

  function publishText(value) {
    textField.value = value;
    document.dispatchEvent?.(new Event("syncvoice-ocr-result"));
  }

  function clearScanOutput(keepText = false) {
    clearPDF();
    revision++;
    recognition = null;
    worker?.postMessage({ type: "forget" });
    if (!keepText) publishText("");
    if (pendingText === null) setTextMessage("");
  }

  function applyRecognition(result, replace = false) {
    if (recognition && !replace) return; // Preserve edits when encoding the same pages as PDF.
    recognition = result;
    publishText(result.recognizedText);
  }

  function render() {
    const page = pages[selected], revising = Boolean(editing);
    panel.hidden = !active;
    open.disabled = !paired;
    if (!page || revising || !active) showTools(false);
    take.disabled = importFiles.disabled = find("add").disabled = !paired || busy || revising;
    thumb.hidden = currentPage.hidden = !page;
    currentPage.disabled = thumb.disabled = busy || revising;
    currentPage.textContent = page ? text("scanPage", { page: selected + 1 }) : "";
    importFiles.hidden = Boolean(page);
    if (page) find("thumb-image").src = page.thumbnailURL;
    else find("thumb-image").removeAttribute("src");
    find("edge-status").textContent = !page ? text("scanTitle") : revising || page.review || page.clipped ?
      word("Kiểm tra mép", "Check edges") : word("Đã nhận mép tài liệu", "Edges found");
    find("result-label").textContent = word("Kết quả", "Result") + (page ? " · " + (selected + 1) + "/" + pages.length : "");
    const textPDF = pdf ? pdfTextPages > 0 : ocr.checked;
    find("format").textContent = textPDF ? word("PDF có chữ", "Text PDF") : word("PDF ảnh", "Image PDF");
    find("format").setAttribute("aria-pressed", String(textPDF));
    find("format").disabled = busy || revising || !page;
    for (const [index, label, complete] of [
      [1, word("Chụp","Capture"), page],
      [2, word("Cắt, làm phẳng","Crop"), page && !revising && !page.review],
      [3, word("Nhận dạng","Read"), Boolean(recognition?.recognizedText) || (!page && Boolean(textField.value.trim()))]
    ]) {
      const chip = document.querySelector("#ocr-steps").querySelector("span:nth-child(" + index + ")");
      chip.textContent = (complete ? "✓ " : "") + label;
      chip.dataset.done = String(Boolean(complete));
    }
    editor.hidden = !page;
    list.hidden = !pages.length;
    preview.hidden = revising;
    crop.hidden = !revising;
    pageActions.hidden = revising;
    cropActions.hidden = !revising;
    pdfActions.hidden = revising;
    ocrOption.hidden = revising;
    ocr.disabled = busy || !page || revising;
    create.hidden = Boolean(pdf);
    enqueue.hidden = !pdf;
    summary.hidden = !pdf;
    create.disabled = busy || !page || !paired;
    recognize.hidden = revising;
    cancelOCR.hidden = recognizing !== "text";
    skipOCR.hidden = recognizing !== "pdf" && message !== "scanOCRFailed";
    skipOCR.disabled = useImagesOnly;
    enqueue.disabled = busy || !paired;
    edge.disabled = rotate.disabled = retake.disabled = remove.disabled = apply.disabled = cancel.disabled = busy;
    up.disabled = busy || selected <= 0;
    down.disabled = busy || selected >= pages.length - 1;
    if (page) {
      if (preview.getAttribute("src") !== page.url) preview.src = page.url;
      preview.alt = text("scanPage", { page: selected + 1 });
    } else {
      preview.removeAttribute("src");
    }
    const ocrSummary = pdfTextPages === null ? "" : ` · ${text("scanOCRSummary", { count: pdfTextPages, pages: pages.length })}`;
    const missing = recognition?.missingPages ?? [];
    const resultNote = find("ocr-note");
    resultNote.hidden = !missing.length;
    resultNote.textContent = !missing.length ? "" : !recognition.recognizedText
      ? text("scanNoText") : text("scanMissingPages", { pages: missing.join(", ") });
    summary.textContent = pdf ? `${pdf.name} · ${text("scanCount", { pages: pages.length })} · ${(pdf.size / 1024).toLocaleString(language.english ? "en" : "vi", { maximumFractionDigits: 0 })} KiB${ocrSummary}` : "";
    renderStatus();
    renderText();
    for (const corner of corners) corner.button.setAttribute("aria-label", language.text(corner.label));
    list.replaceChildren(...pages.map((entry, index) => {
      const row = document.createElement("li");
      const button = document.createElement("button");
      button.type = "button";
      button.disabled = busy || revising;
      button.setAttribute("aria-pressed", String(index === selected));
      const image = document.createElement("img");
      image.alt = "";
      image.src = entry.thumbnailURL;
      const label = document.createElement("span");
      label.textContent = text("scanPage", { page: index + 1 });
      button.append(image, label);
      button.addEventListener("click", () => {
        selected = index;
        setMessage("");
        render();
      });
      row.append(button);
      return row;
    }));
  }

  async function perform(key, task) {
    if (busy) return;
    busy = true;
    setMessage(key, "ready");
    render();
    try {
      const note = await task();
      setMessage(note?.key ?? "", note ? "ready" : "", note?.detail);
    } catch (error) {
      const known = Boolean(language.text(error.message));
      setMessage(known ? error.message : "scanProcessingFailed", "error", known ? error.detail : error.message);
    } finally {
      busy = false;
      render();
    }
  }

  function releasePageImages(page) {
    URL.revokeObjectURL(page.url);
    URL.revokeObjectURL(page.thumbnailURL);
  }

  function updatePagePhoto(page, { photo, thumbnail, width, height }, existing) {
    const total = pages.reduce((sum, entry) => sum + (entry === existing ? 0 : entry.photo.size), photo.size);
    if (total >= maxBytes) throw new Error("scanTooLarge");
    if (existing) releasePageImages(existing);
    Object.assign(page, { photo, width, height });
    page.url = URL.createObjectURL(photo);
    page.thumbnailURL = URL.createObjectURL(thumbnail);
    clearScanOutput();
  }

  async function readFiles(input, replacement) {
    const files = Array.from(input.files || []);
    input.value = "";
    if (!files.length) return;
    showTools(false);
    await perform("scanProcessing", async () => {
      let unreadable;
      for (const file of files) {
        let scan;
        try {
          scan = await readPage(file);
        } catch (error) {
          if (replacement || error.message !== "scanBadPhoto") throw error;
          unreadable = error;
          continue;
        }
        if (!paired) return;
        const { page, images } = scan;
        updatePagePhoto(page, images, replacement);
        if (replacement) {
          pages[pages.indexOf(replacement)] = page;
          return;
        }
        selected = pages.push(page) - 1;
      }
      if (unreadable) throw unreadable;
    });
  }

  async function changePage(frame, rotation) {
    const page = pages[selected];
    await perform("scanProcessing", async () => {
      const source = await photoCanvas(page.original, imageEdge);
      try {
        const images = await preparePagePhoto(source, frame, rotation);
        updatePagePhoto(page, images, page);
        page.frame = frame;
        page.rotation = rotation;
        if (editing) page.review = false;
        editing = undefined;
        canvas.width = canvas.height = guides.width = guides.height = 1;
      } finally {
        source.width = source.height = 1;
      }
    });
  }

  function showFrame() {
    const context = guides.getContext("2d");
    context.clearRect(0, 0, guides.width, guides.height);
    context.beginPath();
    for (const [index, point] of editing.entries()) {
      const x = point.x * guides.width, y = point.y * guides.height;
      if (index === 0) context.moveTo(x, y);
      else context.lineTo(x, y);
      const button = corners[index].button;
      button.style.left = `${Math.max(0, Math.min(1, point.x)) * 100}%`;
      button.style.top = `${Math.max(0, Math.min(1, point.y)) * 100}%`;
    }
    context.closePath();
    context.lineWidth = 6;
    context.strokeStyle = "#fff";
    context.stroke();
    context.lineWidth = 3;
    context.strokeStyle = "#7dd3fc";
    context.stroke();
  }

  function moveCorner(index, x, y) {
    const clamp = (value) => Math.max(0, Math.min(1, value));
    editing[index] = { x: clamp(x), y: clamp(y) };
    showFrame();
  }

  for (const [index, { button }] of corners.entries()) {
    let pointer;
    button.addEventListener("pointerdown", (event) => {
      if (!editing || pointer !== undefined) return;
      pointer = event.pointerId;
      button.setPointerCapture(pointer);
    });
    button.addEventListener("pointermove", (event) => {
      if (!editing || pointer !== event.pointerId) return;
      const bounds = guides.getBoundingClientRect();
      moveCorner(index, (event.clientX - bounds.left) / bounds.width, (event.clientY - bounds.top) / bounds.height);
    });
    button.addEventListener("lostpointercapture", () => { pointer = undefined; });
    button.addEventListener("keydown", (event) => {
      const arrows = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] };
      const delta = arrows[event.key];
      if (!editing || !delta) return;
      event.preventDefault();
      const { x, y } = editing[index];
      const step = event.shiftKey ? 0.05 : 0.01;
      moveCorner(index, x + delta[0] * step, y + delta[1] * step);
    });
  }

  function movePage(step) {
    const next = selected + step;
    if (next < 0 || next >= pages.length) return;
    [pages[selected], pages[next]] = [pages[next], pages[selected]];
    selected = next;
    clearScanOutput();
    render();
  }

  open.addEventListener("click", () => { active = true; render(); });
  close.addEventListener("click", () => { active = false; render(); });
  camera.addEventListener("cancel", () => {
    capturingReplacement = null;
    if (!busy && !pages.length) {
      status.textContent = word("Bạn có thể chọn ảnh có sẵn ở góc dưới bên trái.", "Choose an existing photo at the bottom left.");
    }
  });
  take.addEventListener("click", () => { capturingReplacement = null; camera.click(); });
  importFiles.addEventListener("click", () => gallery.click());
  retake.addEventListener("click", () => { capturingReplacement = pages[selected]; camera.click(); });
  camera.addEventListener("change", () => readFiles(camera, capturingReplacement));
  gallery.addEventListener("change", () => readFiles(gallery));
  up.addEventListener("click", () => movePage(-1));
  down.addEventListener("click", () => movePage(1));
  rotate.addEventListener("click", () => {
    const page = pages[selected];
    return changePage(page.frame, (page.rotation + 1) % 4);
  });
  remove.addEventListener("click", () => {
    releasePageImages(pages[selected]);
    pages.splice(selected, 1);
    selected = Math.min(selected, pages.length - 1);
    clearScanOutput();
    setMessage("");
    render();
  });
  edge.addEventListener("click", () => perform("scanProcessing", async () => {
    const page = pages[selected];
    const image = await photoCanvas(page.original, 900);
    canvas.width = guides.width = image.width;
    canvas.height = guides.height = image.height;
    crop.style.setProperty("--photo-ratio", image.width / image.height);
    canvas.getContext("2d").drawImage(image, 0, 0);
    image.width = image.height = 1;
    editing = page.frame.map((point) => ({ ...point }));
    showFrame();
  }));
  cancel.addEventListener("click", () => {
    editing = undefined;
    canvas.width = canvas.height = guides.width = guides.height = 1;
    setMessage("");
    render();
  });
  apply.addEventListener("click", () => changePage(editing, pages[selected].rotation));
  ocr.addEventListener("change", () => {
    clearPDF();
    setMessage("");
    render();
  });

  async function scanJob(type, searchable = true) {
    const photos = pages.map((page) => page.photo);
    const sizes = pages.map(({ width, height }) => ({ width, height }));
    const files = await Promise.all(photos.map((photo) => photo.arrayBuffer()));
    return runWorker(type, { pages: files, sizes, searchable, revision }, files, searchable ? (page, progress = 0) => {
      ocrProgress = progress;
      if (page === ocrPage && message !== "scanBuilding") {
        renderStatus();
        return;
      }
      ocrPage = page;
      setMessage(page ? "scanOCRReading" : "scanOCRLoading", "ready");
      renderStatus();
    } : undefined, photos);
  }

  recognize.addEventListener("click", () => perform("scanOCRLoading", async () => {
    const current = revision;
    ocrPage = 0;
    recognizing = "text";
    render();
    try {
      const result = await scanJob("read");
      if (paired && revision === current) applyRecognition(result, true);
    } finally {
      recognizing = "";
    }
  }));
  cancelOCR.addEventListener("click", () => {
    if (recognizing === "text") stopWorker("scanOCRCancelled");
  });

  create.addEventListener("click", () => perform("scanBuilding", async () => {
    const current = revision;
    let searchable = ocr.checked;
    ocrPage = 0;
    recognizing = searchable ? "pdf" : "";
    render();
    let result, note;
    try {
      result = await scanJob("pdf", searchable);
    } catch (error) {
      const unread = searchable && (error.message === "scanOCRFailed" || error.message === "scanOCRUnsupported");
      if (!unread || !paired || revision !== current) throw error;
      // A PDF of the photos is still useful when the text cannot be read.
      if (useImagesOnly) ocr.checked = false;
      else note = { key: "scanPDFWithoutText", detail: error.detail };
      searchable = false;
      recognizing = "";
      setMessage("scanBuilding", "ready");
      render();
      result = await scanJob("pdf", false);
    } finally {
      recognizing = "";
      useImagesOnly = false;
    }
    if (!paired || revision !== current) return;
    const { bytes, textPages, summary: recognized } = result;
    if (recognized) applyRecognition(recognized);
    if (bytes.byteLength > maxBytes) throw new Error("scanTooLarge");
    const date = new Date().toISOString().replace(/[-:]/g, "").slice(0, 15).replace("T", "-");
    pdf = new File([bytes], "Ban-quet-" + date + ".pdf", { type: "application/pdf" });
    pdfTextPages = searchable ? textPages : null;
    return note;
  }));
  skipOCR.addEventListener("click", () => {
    if (recognizing === "pdf" && !useImagesOnly) {
      useImagesOnly = true;
      skipOCR.disabled = true;
      stopWorker("scanOCRFailed");
    } else if (!busy) {
      ocr.checked = false;
      create.click();
    }
  });
  enqueue.addEventListener("click", () => {
    if (!pdf || busy || !paired) return;
    const error = addDocument(pdf);
    if (error) {
      setMessage(error, "error");
    } else {
      for (const page of pages) releasePageImages(page);
      pages.length = 0;
      selected = -1;
      clearScanOutput(true);
      active = false;
      document.dispatchEvent?.(new Event("syncvoice-scan-queued"));
      setMessage("");
      document.querySelector("#image-queue").scrollIntoView?.({ block: "nearest" });
    }
    render();
  });
  textField.addEventListener("input", () => {
    document.dispatchEvent?.(new Event("syncvoice-ocr-result"));
    if (pendingText === null) setTextMessage("");
    renderText();
  });
  find("clear-text").addEventListener("click", () => {
    publishText("");
    if (pendingText === null) setTextMessage("");
    renderText();
  });
  textCopy.addEventListener("click", async () => {
    const { start, end } = textSelection();
    const copied = await copyFieldSelection(textField, start, end);
    setTextMessage(copied ? "scanTextCopied" : "scanTextCopySelected", copied ? "ready" : "error");
  });
  textSend.addEventListener("click", sendScanText);
  language.onChange(render);
  render();
  return {
    open() { if (paired) { active = true; render(); } },
    update(limit, capability) {
      const revoked = paired && !limit;
      paired = Boolean(limit);
      if (paired) maxBytes = limit;
      if (revoked) {
        stopWorker("scanOCRCancelled");
        for (const page of pages) releasePageImages(page);
        pages.length = 0;
        selected = -1;
        editing = capturingReplacement = undefined;
        clearScanOutput();
      }
      if (paired && capability?.chat) {
        scanText = { ...capability, next: Math.max(capability.next, scanText?.next ?? 1) };
      } else if (scanText) {
        scanText = undefined;
        textEpoch++;
        sendingText = false;
        if (pendingText !== null) setTextMessage("scanTextUncertain", "error");
        pendingText = null;
      }
      render();
    },
  };
}
