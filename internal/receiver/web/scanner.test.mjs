import assert from "node:assert/strict";
import { test } from "node:test";
import scanner from "./scanner-worker.js";

const { detectScanCorners, transformScanPage, maskScanRim, cleanScanPage, suppressScanShowThrough } = scanner;
const width = 560, height = 420;
const frame = [{ x: 68, y: 45 }, { x: 480, y: 85 }, { x: 452, y: 360 }, { x: 52, y: 323 }];
const corners = frame.map(({ x, y }) => ({ x: x / (width - 1), y: y / (height - 1) }));

function photo(color) {
  const data = new Uint8ClampedArray(width * height * 4);
  for (let y = 0; y < height; y++) {
    for (let x = 0; x < width; x++) {
      data.set(color(x, y), 4 * (y * width + x));
    }
  }
  return { data, width, height };
}

function onPaper(x, y, outline = frame) {
  return outline.every((a, i) => {
    const b = outline[(i + 1) % outline.length];
    return (b.x - a.x) * (y - a.y) >= (b.y - a.y) * (x - a.x);
  });
}

test("finds a tilted page around the text on a contrasting surface", () => {
  const image = photo((x, y) => {
    const text = x > 100 && x < 410 && y > 105 && y < 295 && y % 18 < 2;
    const gray = onPaper(x, y) && !text ? 235 : 55 + (x + y) % 13;
    return [gray, gray, gray, 255];
  });
  const found = detectScanCorners(image)?.corners;
  assert.equal(found?.length, 4);
  for (const [i, point] of found.entries()) {
    assert.ok(Math.hypot(point.x - corners[i].x, point.y - corners[i].y) < 0.025, `corner ${i}: ${JSON.stringify(point)}`);
  }
  assert.equal(detectScanCorners(photo(() => [150, 150, 150, 255])), null);
});

test("finds and straightens a page on a pale surface under uneven light", () => {
  const image = photo((x, y) => {
    const light = 220 - Math.round(35 / (1 + Math.exp((x - 225 - y / 4) / 12)));
    const paper = onPaper(x, y);
    const line = paper && x > 110 && x < 380 && y >= 108 && y < 280 && y % 22 < 2;
    const shade = line ? light - 125 : light + (paper ? 8 : 0) + (x * 3 + y * 5) % 3;
    return [shade, shade, shade, 255];
  });
  const result = detectScanCorners(image);
  assert.equal(result?.clipped, false);
  const found = result.corners;
  assert.equal(found?.length, 4);
  for (const [i, point] of found.entries()) {
    assert.ok(Math.hypot(point.x - corners[i].x, point.y - corners[i].y) < 0.02, `corner ${i}: ${JSON.stringify(point)}`);
  }
  const flat = transformScanPage(image, found);
  assert.ok(flat.width < width * 0.85 && flat.height < height * 0.75);
});

test("aligns the visible page of an open book with a gutter and a clipped bottom", () => {
  const outline = [{ x: 46, y: 28 }, { x: 466, y: 37 }, { x: 522, y: 512 }, { x: -28, y: 512 }];
  const gutter = [{ x: -20, y: 7 }, outline[0], outline[3], { x: -50, y: 512 }];
  const image = photo((x, y) => {
    const paper = onPaper(x, y, outline);
    const ink = paper && x > 114 && x < 385 && y >= 117 && y < 200 && y % 27 < 3;
    const shade = ink ? 59 : paper ? 226 : onPaper(x, y, gutter) ? 201 : 41;
    return [shade, shade, shade, 255];
  });
  const found = detectScanCorners(image);
  assert.equal(found?.clipped, true);
  const [topLeft, topRight, bottomRight, bottomLeft] = found.corners;
  assert.ok(Math.abs(topLeft.x * (width - 1) - 46) < 6);
  assert.ok(Math.abs(topRight.x * (width - 1) - 466) < 6);
  assert.ok(Math.abs(topLeft.y * (height - 1) - 28) < 6);
  assert.ok(Math.abs(topRight.y * (height - 1) - 37) < 6);
  assert.ok(bottomLeft.x < 0);
  assert.equal(bottomLeft.y, 1);
  assert.equal(bottomRight.y, 1);
  const corrected = transformScanPage(image, found.corners);
  const lastRow = (corrected.height - 1) * corrected.width * 4;
  assert.deepEqual(Array.from(corrected.data.slice(lastRow, lastRow + 4)), [255, 255, 255, 255]);
});

test("perspective correction and rotation map the selected paper corners to the output", () => {
  const source = photo((x, y) => [Math.floor(x / 3), Math.floor(y / 2), 97, 255]);
  const flat = transformScanPage(source, corners);
  const rotated = transformScanPage(source, corners, 1);
  const pixel = (image, x, y) => Array.from(image.data.slice(4 * (y * image.width + x), 4 * (y * image.width + x) + 4));
  assert.equal(rotated.width, flat.height);
  assert.equal(rotated.height, flat.width);
  assert.deepEqual(pixel(flat, 0, 0), pixel(source, frame[0].x, frame[0].y));
  assert.deepEqual(pixel(flat, flat.width - 1, flat.height - 1), pixel(source, frame[2].x, frame[2].y));
  assert.deepEqual(pixel(rotated, 0, 0), pixel(source, frame[3].x, frame[3].y));
  assert.throws(() => transformScanPage(source, [corners[0], corners[2], corners[1], corners[3]]), /scanInvalidCorners/);
});

test("evens out shaded paper and preserves dark, faint, and colored marks", () => {
  const source = photo((x, y) => {
    const light = 150 + 75 * x / (width - 1) + (x + y) % 3;
    if (x >= 40 && x < width - 40 && y >= 138 && y < 142) {
      const ink = light * 0.37;
      return [ink, ink, ink, 255];
    }
    if (x >= 40 && x < width - 40 && y >= 165 && y < 167) {
      const ink = light * 0.91;
      return [ink, ink, ink, 255];
    }
    if (x >= 160 && x < 185 && y >= 205 && y < 222) {
      return [light * 0.80, light * 0.23, light * 0.33, 255];
    }
    return [light + 7, light, light - 8, 255];
  });
  const pixel = (image, x, y) => image.data.subarray(4 * (y * width + x), 4 * (y * width + x + 1));
  const oldContrast = pixel(source, 71, 116)[1] - pixel(source, 71, 139)[1];
  const clean = cleanScanPage(source);
  const shadedPaper = pixel(clean, 71, 116), litPaper = pixel(clean, 483, 116);
  assert.ok(shadedPaper[1] >= 249 && litPaper[1] >= 249);
  assert.ok(Math.abs(shadedPaper[1] - litPaper[1]) <= 3);
  assert.ok(Math.abs(shadedPaper[0] - shadedPaper[2]) <= 2);
  assert.ok(shadedPaper[1] - pixel(clean, 71, 139)[1] > oldContrast + 45);
  assert.ok(Math.abs(pixel(clean, 71, 139)[1] - pixel(clean, 483, 139)[1]) <= 6);
  assert.ok(shadedPaper[1] - pixel(clean, 71, 165)[1] >= 9);
  const stamp = pixel(clean, 170, 212);
  assert.ok(stamp[0] > stamp[2] && stamp[2] > stamp[1] && stamp[0] - stamp[1] >= 70);
});

test("whitens paper beside the fill for a corner outside the photo", () => {
  const limit = (y) => 64 + Math.floor(y / 8);
  const source = photo((x, y) => x < limit(y) ? [255, 255, 255, 0] : [163, 160, 157, 255]);
  const clean = cleanScanPage(source);
  for (const y of [109, 173, 286]) {
    const padding = (y * width + limit(y) - 1) * 4;
    const paper = padding + 4;
    assert.deepEqual(Array.from(clean.data.subarray(padding, padding + 4)), [255, 255, 255, 255]);
    assert.ok(clean.data[paper + 1] >= 250);
  }
});

test("fills a chipped corner and an uneven rim while keeping printed marks at the edge", () => {
  const paper = [224, 220, 215, 255];
  const ink = [38, 37, 39, 255];
  const source = photo((x, y) => {
    if (x < 13 && height - y < 13 - x) return [255, 255, 255, 0];
    const chipped = x < 62 && y < (62 - x) * 0.33;
    const rim = x >= width - (2 + Math.floor((8 * y) / height));
    const printedRule = x >= 75 && x < 485 && y >= height - 3;
    const clippedMark = x >= 95 && x < 99 && y < 17;
    const adjacentDetail = x >= 27 && x < 30 && y < 42;
    const darkDrawing = x < 40 && y >= 140 && y < 260;
    return chipped || rim || printedRule || clippedMark || adjacentDetail || darkDrawing ? ink : paper;
  });
  const cleaned = cleanScanPage(maskScanRim(source));
  const pixel = (x, y) => Array.from(cleaned.data.subarray(4 * (y * width + x), 4 * (y * width + x + 1)));
  assert.deepEqual(pixel(6, 3), [255, 255, 255, 255]);
  assert.deepEqual(pixel(width - 2, 280), [255, 255, 255, 255]);
  assert.deepEqual(pixel(2, height - 2), [255, 255, 255, 255]);
  assert.ok(pixel(245, height - 1)[1] < 80);
  assert.ok(pixel(96, 1)[1] < 80);
  assert.ok(pixel(28, 37)[1] < 80);
  assert.ok(pixel(1, 190)[1] < 80);
});

test("suppresses diffuse show-through and keeps fine strokes at a similar brightness", () => {
  const source = photo((x, y) => {
    if (x >= 145 && x < 405 && y >= 72 && y < 85) return [65, 65, 65, 255];
    if (x >= 125 && x < 420 && y === 112) return [178, 178, 178, 255];
    if (x >= 125 && x < 420 && y === 241) return [238, 238, 238, 255];
    if (x >= 177 && x < 194 && y >= 268 && y < 280) return [245, 215, 244, 255];
    const distance = (y - 199) / 8;
    const shade = 255 - (x >= 120 && x < 420 ? 19 * Math.exp(-(distance * distance)) : 0);
    return [shade, shade, shade, 255];
  });
  const clean = suppressScanShowThrough(source);
  const pixel = (x, y) => clean.data.subarray(4 * (y * width + x), 4 * (y * width + x + 1));
  assert.ok(pixel(227, 199)[1] >= 252);
  assert.equal(pixel(227, 112)[1], 178);
  assert.ok(pixel(227, 241)[1] <= 240);
  assert.ok(pixel(183, 273)[1] <= 218);
});

test("leaves faint detail on a page without clearly darker reference print", () => {
  const source = photo((x, y) => x > 160 && x < 410 && y % 12 < 2 ? [240, 240, 240, 255] : [255, 255, 255, 255]);
  const before = source.data.slice();
  assert.deepEqual(suppressScanShowThrough(source).data, before);
});

test("PDF keeps visual pages in order and layers OCR only on pages with text", async () => {
  const calls = [];
  const fakePDF = {
    setCreator() {},
    async embedJpg(bytes) { return { width: 200, height: 100, id: bytes[0] }; },
    addPage() {
      let id;
      return {
        drawImage(image) { id = image.id; calls.push(["image", id]); },
        drawPage(layer) { calls.push(["text", id, layer]); },
      };
    },
    async embedPdf(input) { return [input]; },
    async save() { return new Uint8Array([42]); },
  };
  const photos = [new Blob([Uint8Array.of(1)]), new Blob([Uint8Array.of(2)])];
  const result = await scanner.createScanPDF({ create: async () => fakePDF }, photos,
    (_, index) => index === 1 ? { text: "Trang hai", pdf: "layer-of-two" } : { text: " " });
  assert.deepEqual(calls, [["image", 1], ["image", 2], ["text", 2, "layer-of-two"]]);
  assert.equal(result.textPages, 1);
  assert.equal(result.recognizedText, "Trang hai");
});

test("OCR reports original blank-page positions without adding fake text", () => {
  assert.deepEqual(scanner.summarizeScanRecognition([
    { text: "  Chữ thứ nhất\f\n" }, null, { text: "  Trang ba  " }, { text: "  " }
  ]), { recognizedText: "Chữ thứ nhất\n\nTrang ba", missingPages: [2, 4] });
  assert.deepEqual(scanner.summarizeScanRecognition([{ text: "" }]),
    { recognizedText: "", missingPages: [1] });
});

test("OCR starts again in a new worker with the plain build and keeps pages already read", async () => {
  const started = [], stopped = [], read = [];
  const start = async (core, watch) => {
    started.push(core);
    watch.own({ terminate() { stopped.push(core); } });
    return core;
  };
  const results = await scanner.readScanPages(3, start, async (core, index) => {
    read.push(index);
    if (core === "fast" && index === 1) throw "RuntimeError: Out of bounds memory access";
    return "page " + index;
  }, ["fast", "plain"]);
  assert.deepEqual(results, ["page 0", "page 1", "page 2"]);
  assert.deepEqual(read, [0, 1, 1, 2]);
  assert.deepEqual(started, ["fast", "plain"]);
  assert.deepEqual(stopped, ["fast", "plain"]);
});

test("OCR gives up after the last build, stops its workers and says where it failed", async () => {
  const stopped = [];
  const start = (core, watch) => {
    watch.own({ terminate() { stopped.push(core); } });
    if (core === "fast") return new Promise(() => watch.failed(new Error("worker crashed")));
    return Promise.reject("Error: Network error while fetching vie.traineddata");
  };
  await assert.rejects(scanner.readScanPages(1, start, async () => "unused", ["fast", "plain"]),
    { message: "start: Error: Network error while fetching vie.traineddata" });
  assert.deepEqual(stopped, ["fast", "plain"]);
});

test("the page runs the recognition worker for the scanner", () => {
  const sent = [], failures = [];
  globalThis.self = { postMessage: (message) => sent.push(message) };
  try {
    const engine = scanner.startScanEngine("/worker.js", (error) => failures.push(error.message));
    const received = [];
    engine.onmessage = ({ data }) => received.push(data);
    engine.postMessage("load");
    const id = sent[0].engine;
    scanner.scanEngineMessage({ engine: id, message: "ready" });
    scanner.scanEngineMessage({ engine: id, error: "out of memory" });
    engine.terminate();
    engine.terminate();
    scanner.scanEngineMessage({ engine: id, message: "late" });
    assert.deepEqual(sent, [{ engine: id, url: "/worker.js" }, { engine: id, message: "load" }, { engine: id, stop: true }]);
    assert.deepEqual(received, ["ready"]);
    assert.deepEqual(failures, ["out of memory"]);
  } finally {
    delete globalThis.self;
  }
});
