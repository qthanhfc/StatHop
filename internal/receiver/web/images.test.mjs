import assert from "node:assert/strict";
import { File } from "node:buffer";
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { runInNewContext } from "node:vm";

const source = ["./vendor/js-sha256-0.11.1/sha256.js", "./images.js"]
  .map(path => readFileSync(new URL(path, import.meta.url), "utf8")).join("\n");
const markup = readFileSync(new URL("./index.html", import.meta.url), "utf8").replace(/<!-- planned -->[\s\S]*?<!-- \/planned -->/g, "");
const image = (name, type = "image/png") => new File(["data"], name, { type });
const response = (result, next, extra = {}, status = 200) => ({ status, json: async () => ({ result, next, ...extra }) });
const settle = () => new Promise(setImmediate);
function deferred() {
  let resolve;
  const promise = new Promise((done) => { resolve = done; });
  return { promise, resolve };
}

function element() {
  const listeners = new Map();
  const attributes = new Map();
  return {
    hidden: true, disabled: false, value: "", textContent: "", children: [], dataset: {},
    setAttribute(name, value) { attributes.set(name, value); this[name] = value; },
    getAttribute(name) { return attributes.get(name); },
    removeAttribute(name) { attributes.delete(name); delete this[name]; },
    replaceChildren(...children) { this.children = children; },
    append(...children) { this.children.push(...children); },
    showModal() { this.open = true; },
    close() { this.open = false; },
    addEventListener(type, callback) { listeners.set(type, callback); },
    dispatch(type) { return listeners.get(type)?.(); },
  };
}

function loadUploader(fetch, storage = new Map(), initial = {}) {
  const elements = Object.fromEntries([...markup.matchAll(/id="((?:image|destination|file-|pick-)[^"]*)"/g)].map(([, id]) => [id, element()]));
  let now = 1000;
  let timerID = 0;
  let english = false;
  let languageChanged;
  let activeToken = initial.token || "phone-token";
  const timers = new Map();
  const urls = new Set();
  let urlID = 0;
  let refreshes = 0;
  let unauthorized = 0;
  const calls = [];
  const api = runInNewContext(source + "\n({ create: imageTransfer, words: imageWords })", {
    window: {},
    document: { querySelector: (selector) => elements[selector.slice(1)], createElement: element },
    sessionStorage: { getItem: (key) => storage.get(key), setItem: (key, value) => storage.set(key, value), removeItem: (key) => storage.delete(key) },
    URL: { createObjectURL() { const url = "blob:test-" + ++urlID; urls.add(url); return url; }, revokeObjectURL(url) { urls.delete(url); } },
    FormData, AbortController, Date: { now: () => now },
    setTimeout(callback, delay) { const id = ++timerID; timers.set(id, { at: now + delay, callback }); return id; },
    clearTimeout(id) { timers.delete(id); },
    fetch: (path, options) => { calls.push({ path, options, time: now }); return fetch(path, options); },
  });
  const language = {
    get english() { return english; }, text: (key) => api.words[key]?.[english ? 1 : 0] || "",
    onChange(callback) { languageChanged = callback; },
  };
  const capabilities = { chat: true, folder: "Ảnh", folderRevision: 4, maxBytes: 20 * 2 ** 20, formats: ["image/jpeg", "image/png"], next: 1, ...initial };
  const documents = initial.documents;
  const uploader = api.create({
    language, token: () => activeToken,
    unauthorized() { unauthorized++; uploader.disconnect(); activeToken = ""; },
    refreshSession() { refreshes++; },
  });
  uploader.update(capabilities, documents);
  return {
    ...elements, calls, storage, urls,
    get refreshes() { return refreshes; }, get unauthorized() { return unauthorized; },
    choose(...files) { elements["image-file"].files = files; elements["image-file"].dispatch("change"); },
    chooseDocuments(...files) {
      elements["image-document-file"].files = files;
      elements["image-document-file"].dispatch("change");
    },
    addDocument(file) { return uploader.addDocument(file); },
    async tick(ms) {
      const until = now + ms;
      for (;;) {
        const due = [...timers].filter(([, timer]) => timer.at <= until).sort((a, b) => a[1].at - b[1].at)[0];
        if (!due) break;
        now = due[1].at;
        timers.delete(due[0]);
        due[1].callback();
        await settle();
      }
      now = until;
      await settle();
    },
    flipLanguage() { english = !english; languageChanged(); },
    disconnect() { uploader.disconnect(); },
    update(changes = {}, newToken = activeToken) { activeToken = newToken; uploader.update({ ...capabilities, ...changes }, documents); },
  };
}

const documentSession = { chat: true, folder: "Tài liệu", folderRevision: 5, maxBytes: 50 * 2 ** 20,
  formats: [".pdf", ".docx", ".xlsx", ".pptx", ".csv", ".txt", ".md"], next: 7 };

test("a scanned PDF joins the document queue without replacing waiting images or documents", async () => {
  const page = loadUploader((path, options) => {
    const sequence = Number(path.match(/\/(\d+)/)[1]);
    return response("saved", sequence + 1, { filename: options.body.get("file").name });
  }, new Map(), { documents: documentSession });
  const scan = new File(["scanned PDF"], "Bản quét.pdf", { type: "application/pdf" });
  page.choose(image("Ảnh đang chờ.png"));
  page.chooseDocuments(new File(["document"], "Tệp đang chờ.pdf", { type: "application/pdf" }));
  page["pick-photos"].dispatch("click");
  assert.equal(page["file-grid"].children[0].title, "Ảnh đang chờ.png");
  assert.equal(page.addDocument(scan), "");
  assert.match(page["pick-photos"].textContent, /\(1\)/);
  await page["image-save"].dispatch("click");
  page["pick-photos"].dispatch("click");
  assert.equal(page["file-grid"].children[0].title, "Ảnh đang chờ.png");
  await page["image-save"].dispatch("click");
  assert.deepEqual(page.calls.map(({ options }) => options.body.get("file").name), ["Tệp đang chờ.pdf", "Bản quét.pdf", "Ảnh đang chờ.png"]);
});

test("a new scan can be queued after the last PDF was attached to chat", async () => {
  const page = loadUploader((path, options) => {
    const sequence = Number(path.match(/documents\/(\d+)/)[1]);
    return response(sequence === 7 ? "paste_requested" : "saved", sequence + 1, { filename: options.body.get("file").name });
  }, new Map(), { documents: documentSession });
  const first = new File(["first"], "Bản quét đầu.pdf", { type: "application/pdf" });
  const second = new File(["second"], "Bản quét tiếp theo.pdf", { type: "application/pdf" });
  assert.equal(page.addDocument(first), "");
  await page["image-chat"].dispatch("click");
  assert.equal(page["image-continue"].hidden, true);
  assert.equal(page.addDocument(second), "");
  assert.equal(page["image-save"].disabled, false);
  await page["image-save"].dispatch("click");
  assert.deepEqual(page.calls.map(({ options }) => options.body.get("file").name), [first.name, second.name]);
});

test("the file picker accepts images and documents and waits between attachments", async () => {
  const page = loadUploader((path, options) => {
    const sequence = Number(path.match(/\/(\d+)\?/)[1]);
    const file = options.body.get("file");
    const result = file.type === "image/png" ? "picker_filled" : "picker_ready";
    return response(result, sequence + 1, { filename: file.name, folder: "Tệp nhận" });
  }, new Map(), { picker: true, documents: { ...documentSession, picker: true } });
  const send = page["image-picker-send"];
  page.choose(image("ảnh.png"), image("ảnh tiếp.png"));
  page["destination-picker"].checked = true;
  page["destination-picker"].dispatch("change");
  assert.equal(send.hidden, false);
  assert.match(page["image-picker-hint"].textContent, /giữ hộp thoại ở trước/);
  await send.dispatch("click");
  assert.match(page["image-status"].textContent, /Đã điền ảnh.png/);
  assert.equal(page.calls.length, 1);
  assert.equal(page["image-continue"].hidden, false);
  await page["image-continue"].dispatch("click");
  assert.equal(page.calls.length, 2);

  page.chooseDocuments(new File(["data"], "Tài liệu.docx"));
  assert.match(page["image-picker-hint"].textContent, /Antigravity.*Add Context → Files/);
  page.flipLanguage();
  assert.match(page["image-picker-hint"].textContent, /DOCX in Antigravity.*Add Context → Files/);
  page.flipLanguage();
  page["image-queue"].children[0].children[1].dispatch("click");
  page.chooseDocuments(new File(["data"], "Tài liệu.pdf", { type: "application/pdf" }));
  assert.doesNotMatch(page["image-picker-hint"].textContent, /Antigravity/);
  page["destination-picker"].checked = true;
  page["destination-picker"].dispatch("change");
  await send.dispatch("click");
  assert.match(page["image-status"].textContent, /Mở vị trí tệp vừa nhận/);
  assert.deepEqual(page.calls.map(({ path }) => path), [
    "/api/images/1?target=picker&folderRevision=4",
    "/api/images/2?target=picker&folderRevision=4",
    "/api/documents/7?target=picker&folderRevision=5",
  ]);
});

test("a lost picker response can be checked without filling a second time", async () => {
  const page = loadUploader((path, options) => {
    if (options.method === "POST") throw new Error("reply lost");
    assert.equal(path, "/api/images/1");
    return response("picker_filled", 2, { filename: "ảnh.png" });
  }, new Map(), { picker: true });
  page.choose(image("ảnh.png"), image("ảnh tiếp.png"));
  await page["image-picker-send"].dispatch("click");
  await page["image-check"].dispatch("click");
  assert.equal(page.calls.length, 2);
  assert.equal(page["image-continue"].hidden, false);
});

test("documents save in order with their own sequence, size and filenames", async () => {
  const page = loadUploader((path, options) => {
    const filename = options.body.get("file").name;
    const sequence = Number(path.match(/documents\/(\d+)/)[1]);
    assert.match(path, /target=folder&folderRevision=5$/);
    return response("saved", sequence + 1, { filename, folder: "Tài liệu" });
  }, new Map(), { documents: { ...documentSession, chat: false } });
  page.chooseDocuments(new File(["test"], "Báo cáo.PDF"), new File(["test"], "Biên bản.docx"));
  assert.match(page["image-document-limit"].textContent, /50 MiB/);
  assert.equal(page["image-queue"].children[0].children[0].children[2].textContent, "4 B");
  assert.equal(page["image-chat"].hidden, true);
  assert.equal(page.urls.size, 0);
  await page["image-save"].dispatch("click");
  assert.deepEqual(page.calls.map(({ path }) => path), [
    "/api/documents/7?target=folder&folderRevision=5", "/api/documents/8?target=folder&folderRevision=5",
  ]);
  assert.match(page["image-count"].textContent, /2\/2/);
  assert.match(page["image-queue"].children[1].children[0].children[1].textContent, /Biên bản.docx/);
});

test("chat documents pause for the user after requesting paste or saving for manual attachment", async () => {
  const page = loadUploader((path, options) => {
    const sequence = Number(path.match(/documents\/(\d+)/)[1]);
    assert.match(path, /target=chat&folderRevision=5$/);
    const result = sequence === 7 ? "paste_requested" : "document_ready";
    return response(result, sequence + 1, { filename: options.body.get("file").name, folder: "Tài liệu" });
  }, new Map(), { documents: documentSession });
  page.chooseDocuments(new File(["PDF"], "Báo cáo.pdf"), new File(["word"], "Biên bản.docx"));
  await page["image-chat"].dispatch("click");
  assert.equal(page.calls.length, 1);
  assert.match(page["image-status"].textContent, /Đã yêu cầu dán Báo cáo.pdf/);
  assert.equal(page["image-continue"].hidden, false);
  assert.equal(page["image-chat"].disabled, true);
  const next = page["image-continue"].dispatch("click");
  await page.tick(2300);
  await next;
  assert.equal(page.calls.length, 2);
  assert.match(page["image-status"].textContent, /Mở vị trí tệp vừa nhận/);
  assert.match(page["image-count"].textContent, /2\/2/);
});

test("after reloading, the pending document is checked through its own status route", async () => {
  const storage = new Map();
  const initial = { documents: documentSession };
  const first = loadUploader(() => { throw new Error("response lost"); }, storage, initial);
  first.chooseDocuments(new File(["PDF"], "Báo cáo.pdf"), new File(["word"], "Biên bản.docx"));
  await first["image-chat"].dispatch("click");
  const second = loadUploader((path, options) => {
    assert.equal(path, "/api/documents/7");
    assert.equal(options.method, "GET");
    return response("document_ready", 8, { filename: "Báo cáo.pdf", folder: "Tài liệu" });
  }, storage, initial);
  await settle();
  assert.equal(second.calls.length, 1);
  assert.match(second["image-status"].textContent, /Đã nhận Báo cáo.pdf/);
  assert.match(second["image-status"].textContent, /chọn lại/);
});

test("the gallery shares one URL per image with the preview and revokes removed entries", () => {
  assert.match(markup, /<input[^>]*id="image-file"[^>]*\bmultiple\b/);
  const page = loadUploader(() => { throw new Error("must not upload while choosing"); });
  page.choose(image("a.png"), image("b.png"), image("c.png"));
  assert.equal(page["image-queue"].children.length, 3);
  assert.match(page["image-count"].textContent, /3/);
  assert.equal(page.urls.size, 3);
  page["image-queue"].children[1].children[0].children[0].dispatch("click");
  assert.match(page["image-preview"].alt, /b.png/);
  assert.equal(page.urls.size, 3);
  page["image-queue"].children[1].children[1].dispatch("click");
  assert.equal(page["image-queue"].children.length, 2);
  assert.equal(page.urls.size, 2);
  assert.equal(page["file-preview"].open, false);
  assert.equal(page.calls.length, 0);
});

test("one click uploads all valid files in order with individual receipts", async () => {
  const names = [];
  const page = loadUploader((path, options) => {
    const sequence = names.length + 1;
    assert.equal(path, "/api/images/" + sequence + "?target=folder&folderRevision=4");
    assert.equal(options.headers["Content-Type"], undefined);
    names.push(options.body.get("file").name);
    return response("saved", sequence + 1, { filename: "saved-" + sequence + ".png", folder: "Ảnh" });
  });
  page.choose(image("a.png"), image("b.png"), image("c.png"));
  await page["image-save"].dispatch("click");
  assert.deepEqual(names, ["a.png", "b.png", "c.png"]);
  assert.match(page["image-count"].textContent, /3\/3/);
  assert.match(page["image-status"].textContent, /3\/3/);
  assert.equal(page["image-save"].disabled, true);
  assert.equal(page.urls.size, 0);
  assert.match(page["image-queue"].children[1].children[0].children[1].textContent, /saved-2.png/);
});

test("a slow upload and repeated clicks cannot send later images or duplicate requests", async () => {
  const first = deferred();
  const page = loadUploader((path) => path.includes("/1?") ? first.promise : response("saved", 3));
  page.choose(image("a.png"), image("b.png"));
  const sending = page["image-save"].dispatch("click");
  await settle();
  await page["image-save"].dispatch("click");
  await page["image-chat"].dispatch("click");
  assert.equal(page.calls.length, 1);
  assert.equal(page["image-file"].disabled, true);
  first.resolve(response("saved", 2));
  await sending;
  assert.equal(page.calls.length, 2);
});

test("invalid entries are explained individually and do not block valid images", async () => {
  const page = loadUploader(() => response("saved", 2));
  page.choose(image("valid.png"), image("camera.heic", "image/heic"),
    { name: "large.png", type: "image/png", size: 21 * 2 ** 20 }, new File([], "empty.png", { type: "image/png" }));
  assert.match(page["image-queue"].children[1].children[0].children[1].textContent, /HEIC/);
  assert.match(page["image-queue"].children[2].children[0].children[1].textContent, /20 MiB/);
  await page["image-save"].dispatch("click");
  assert.equal(page.calls.length, 1);
  assert.match(page["image-count"].textContent, /1\/4/);
});

test("more than twenty files is rejected without silently dropping selected files", () => {
  const page = loadUploader(() => { throw new Error("must not upload"); });
  page.choose(...Array.from({ length: 21 }, (_, i) => image(i + ".png")));
  assert.equal(page["image-queue"].children.length, 0);
  assert.match(page["image-status"].textContent, /20/);
  assert.equal(page["image-save"].disabled, true);
  assert.equal(page.urls.size, 0);
});

test("retry after a confirmed failure skips successful images and continues the rest", async () => {
  const names = [];
  const page = loadUploader((path, options) => {
    names.push(options.body.get("file").name);
    return response(names.length === 2 ? "folder_unavailable" : "saved", names.length + 1);
  });
  page.choose(image("a.png"), image("b.png"), image("c.png"));
  await page["image-save"].dispatch("click");
  assert.deepEqual(names, ["a.png", "b.png"]);
  assert.match(page["image-count"].textContent, /1\/3/);
  await page["image-save"].dispatch("click");
  assert.deepEqual(names, ["a.png", "b.png", "b.png", "c.png"]);
  assert.deepEqual(page.calls.map(({ path }) => path.match(/images\/(\d+)/)[1]), ["1", "2", "3", "4"]);
});

test("lost confirmation stops the batch and checking resumes without reposting the image", async () => {
  let checks = 0;
  const posts = [];
  const page = loadUploader((path, options) => {
    if (options.method === "GET") return ++checks === 1 ? response("processing", 2, {}, 202) : response("saved", 3);
    posts.push(options.body.get("file").name);
    if (posts.length === 2) throw new Error("response lost after save");
    return response("saved", posts.length === 1 ? 2 : 4);
  });
  page.choose(image("a.png"), image("b.png"), image("c.png"));
  await page["image-save"].dispatch("click");
  assert.deepEqual(posts, ["a.png", "b.png"]);
  assert.equal(page["image-save"].disabled, true);
  await page["image-check"].dispatch("click");
  assert.equal(page["image-check"].hidden, false);
  assert.equal(posts.length, 2);
  await page["image-check"].dispatch("click");
  assert.deepEqual(posts, ["a.png", "b.png", "c.png"]);
  assert.match(page["image-count"].textContent, /3\/3/);
  assert.equal(page.storage.has("syncvoice-pending-image"), false);
});

test("a local HTTP page hashes the file and resumes at the confirmed byte offset", async () => {
  const contents = "ten bytes!";
  const digest = createHash("sha256").update(contents).digest("hex");
  let confirmed = 0;
  let interrupt = true;
  const page = loadUploader(async (path, options) => {
    if (path.includes("/parts?")) {
      assert.deepEqual(JSON.parse(options.body), { name: "photo.png", size: 10, digest });
      return response("partial", 1, { id: "upload", offset: confirmed });
    }
    if (options.method === "PATCH") {
      assert.match(path, new RegExp("offset=" + confirmed + "$"));
      if (confirmed === 4 && interrupt) {
        interrupt = false;
        throw new Error("Wi-Fi interrupted");
      }
      assert.equal(await options.body.text(), contents.slice(confirmed, confirmed + 4));
      confirmed += options.body.size;
      return response("partial", 1, { id: "upload", offset: confirmed });
    }
    assert.match(path, /\/parts\/upload\/finish$/);
    assert.equal(confirmed, 10);
    return response("saved", 2, { filename: "photo.png" });
  }, new Map(), { chunkBytes: 4 });
  page.choose(new File([contents], "photo.png", { type: "image/png" }));
  await page["image-save"].dispatch("click");
  assert.equal(confirmed, 4);
  assert.equal(page["image-check"].hidden, false);
  await page["image-check"].dispatch("click");
  assert.equal(confirmed, 10);
  assert.equal(page.calls.filter(({ path }) => path.endsWith("offset=0")).length, 1);
  assert.equal(page.storage.has("syncvoice-pending-image"), false);
});

test("reloading checks the pending image and explains that remaining files need reselecting", async () => {
  const storage = new Map();
  const first = loadUploader(() => { throw new Error("lost"); }, storage);
  first.choose(image("a.png"), image("b.png"));
  await first["image-save"].dispatch("click");
  const second = loadUploader((path, options) => {
    assert.equal(options.method, "GET");
    assert.equal(path, "/api/images/1");
    return response("saved", 2, { filename: "a.png" });
  }, storage, { next: 2 });
  await settle();
  assert.equal(second.calls.length, 1);
  assert.match(second["image-status"].textContent, /chọn lại/);
  assert.equal(second["image-save"].disabled, true);
});

test("chat uploads wait for clipboard consumption between images", async () => {
  const page = loadUploader((path) => response("paste_requested", Number(path.match(/images\/(\d+)/)[1]) + 1));
  page.choose(image("a.png"), image("b.png"), image("c.png"));
  const sending = page["image-chat"].dispatch("click");
  await settle();
  assert.equal(page.calls.length, 1);
  await page.tick(2199);
  assert.equal(page.calls.length, 1);
  await page.tick(1);
  assert.equal(page.calls.length, 2);
  await page.tick(2200);
  await sending;
  assert.equal(page.calls.length, 3);
  assert.ok(page.calls[1].time - page.calls[0].time >= 2200);
});

test("manual paste handles one image at a time and waits for explicit confirmation", async () => {
  const page = loadUploader((path) => response(path.includes("paste=manual") ? "clipboard_ready" : "focus_changed", page.calls.length + 1));
  page.choose(image("a.png"), image("b.png"), image("c.png"));
  page["destination-chat"].checked = true;
  page["destination-chat"].dispatch("change");
  await page["image-chat"].dispatch("click");
  assert.equal(page.calls.length, 1);
  assert.equal(page["image-copy"].hidden, false);
  await page["image-copy"].dispatch("click");
  assert.equal(page.calls.length, 2);
  assert.equal(page["image-continue"].hidden, false);
  assert.equal(page["image-chat"].disabled, true);
  await page.tick(10000);
  assert.equal(page.calls.length, 2);
  await page["image-continue"].dispatch("click");
  assert.equal(page.calls.length, 3);
  assert.equal(page.calls[2].options.body.get("file").name, "b.png");
  assert.match(page.calls[2].path, /paste=manual/);
  await page["image-continue"].dispatch("click");
  assert.equal(page.calls[3].options.body.get("file").name, "c.png");
  assert.equal(page["image-continue"].hidden, true);
});

test("an uncertain paste is never replayed and pauses before replacing the clipboard", async () => {
  const page = loadUploader(() => response(page.calls.length === 1 ? "paste_uncertain" : "paste_requested", page.calls.length + 1));
  page.choose(image("a.png"), image("b.png"));
  await page["image-chat"].dispatch("click");
  await page.tick(5000);
  assert.equal(page.calls.length, 1);
  assert.equal(page["image-continue"].hidden, false);
  await page["image-continue"].dispatch("click");
  assert.equal(page.calls[1].options.body.get("file").name, "b.png");
});

test("stop during an upload finishes only that image and allows resuming the remainder", async () => {
  const first = deferred();
  const page = loadUploader(() => page.calls.length === 1 ? first.promise : response("saved", 3));
  page.choose(image("a.png"), image("b.png"));
  const sending = page["image-save"].dispatch("click");
  await page["image-stop"].dispatch("click");
  first.resolve(response("saved", 2));
  await sending;
  assert.equal(page.calls.length, 1);
  assert.match(page["image-status"].textContent, /Đã dừng/);
  await page["image-save"].dispatch("click");
  assert.equal(page.calls[1].options.body.get("file").name, "b.png");
});

test("stop while waiting for the clipboard cancels the wait without sending another image", async () => {
  const page = loadUploader(() => response("paste_requested", page.calls.length + 1));
  page.choose(image("a.png"), image("b.png"));
  const sending = page["image-chat"].dispatch("click");
  await settle();
  await page["image-stop"].dispatch("click");
  await sending;
  await page.tick(5000);
  assert.equal(page.calls.length, 1);
  assert.equal(page["image-file"].disabled, false);
});

test("disconnect ignores late results and never retries the unconfirmed file in a new session", async () => {
  const first = deferred();
  const page = loadUploader(() => page.calls.length === 1 ? first.promise : response("saved", 2));
  page.choose(image("a.png"), image("b.png"));
  const sending = page["image-save"].dispatch("click");
  page.disconnect();
  first.resolve(response("saved", 2));
  await sending;
  assert.equal(page.calls.length, 1);
  assert.match(page["image-status"].textContent, /Phiên đã ngắt/);
  page.update({}, "new-token");
  await page["image-save"].dispatch("click");
  assert.equal(page.calls[1].options.body.get("file").name, "b.png");
  assert.equal(page.calls[1].options.headers.Authorization, "Bearer new-token");
});

test("a batch does not silently follow a changed destination folder", async () => {
  const first = deferred();
  const page = loadUploader(() => page.calls.length === 1 ? first.promise : response("folder_changed", 2));
  page.choose(image("a.png"), image("b.png"), image("c.png"));
  const sending = page["image-save"].dispatch("click");
  page.update({ folderRevision: 5, folder: "Mới" });
  first.resolve(response("saved", 2));
  await sending;
  assert.equal(page.calls.length, 2);
  assert.match(page.calls[1].path, /folderRevision=4/);
  assert.equal(page.refreshes, 1);
  assert.equal(page["destination-folder-name"].textContent, "Lưu vào Mới");
});

test("switching language preserves the selected files and their progress", async () => {
  const page = loadUploader(() => response("saved", page.calls.length + 1));
  page.choose(image("a.png"), image("b.png"));
  page.flipLanguage();
  assert.match(page["image-count"].textContent, /2 images selected/);
  assert.equal(page["image-queue"].children[0].children[0].children[1].textContent, "Queued");
  await page["image-save"].dispatch("click");
  assert.match(page["image-status"].textContent, /Processed 2\/2/);
});

test("an incomplete success receipt blocks the queue until its sequence can be checked", async () => {
  const page = loadUploader(() => response("saved", undefined));
  page.choose(image("a.png"), image("b.png"));
  await page["image-save"].dispatch("click");
  assert.equal(page.calls.length, 1);
  assert.equal(page["image-check"].hidden, false);
  assert.equal(page["image-save"].disabled, true);
});

test("switching file categories preserves selections and independent destinations", () => {
  const page = loadUploader(() => { throw new Error("unexpected upload"); }, new Map(),
    { picker: true, documents: { ...documentSession, picker: true } });
  page.choose(image("a.png"));
  page["destination-copy"].checked = true;
  page["destination-copy"].dispatch("change");
  page["pick-documents"].dispatch("click");
  page.chooseDocuments(new File(["data"], "a.txt"));
  assert.equal(page["destination-folder"].checked, true);
  page["destination-picker"].checked = true;
  page["destination-picker"].dispatch("change");
  page["pick-photos"].dispatch("click");
  assert.equal(page["destination-copy"].checked, true);
  assert.equal(page["image-queue"].children[0].children[0].children[0].textContent, "a.png");
  page["pick-documents"].dispatch("click");
  assert.equal(page["destination-picker"].checked, true);
  assert.equal(page["image-queue"].children[0].children[0].children[0].textContent, "a.txt");
  assert.equal(page.calls.length, 0);
});

test("an unresolved upload locks both file category switches", async () => {
  const page = loadUploader(async () => { throw new Error("ack lost"); }, new Map(), { documents: documentSession });
  page.choose(image("waiting.png"));
  await page["image-save"].dispatch("click");
  page["pick-documents"].dispatch("click");
  assert.equal(page["pick-documents"].disabled, true);
  assert.equal(page["image-queue"].children[0].children[0].children[0].textContent, "waiting.png");
  assert.equal(page["image-check"].hidden, false);
  assert.equal(page.addDocument(new File(["data"], "scan.pdf")), "scanQueueBusy");
});

test("adding more images keeps the first selection and respects the combined batch limit", () => {
  const page = loadUploader(() => { throw new Error("unexpected upload"); });
  page.choose(image("a.png"));
  const picker = page["file-add"];
  picker.click = () => {};
  page["file-source-toggle"].dispatch("click");
  picker.files = [image("b.png")];
  picker.dispatch("change");
  assert.equal(page["file-grid"].children.length, 2);
  assert.equal(page["file-grid"].children[0].title, "a.png");
  assert.equal(page["file-grid"].children[1].dataset.order, "2");
  picker.files = Array.from({length:19}, () => image("c.png"));
  picker.dispatch("change");
  assert.equal(page["file-grid"].children.length, 2);
  assert.equal(page.urls.size, 2);
  assert.equal(page.calls.length, 0);
});
