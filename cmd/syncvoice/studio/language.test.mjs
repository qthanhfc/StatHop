import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import test from "node:test";
import { runInNewContext } from "node:vm";

const folder = new URL("./", import.meta.url);
const read = name => readFileSync(new URL(name, folder), "utf8");
const labels = runInNewContext(read("language.js") + ";studioEnglishLabels");
const vietnamese = /[ăâđêôơưĂÂĐÊÔƠƯ\u00c0-\u00c3\u00c8-\u00ca\u00cc\u00cd\u00d2-\u00d5\u00d9\u00da\u00dd\u00e0-\u00e3\u00e8-\u00ea\u00ec\u00ed\u00f2-\u00f5\u00f9\u00fa\u00fd\u1ea0-\u1ef9]/;
const has = label => Object.hasOwn(labels, label);

test("every Vietnamese label in the desktop pages has English", () => {
  for (const name of readdirSync(folder).filter(file => file.endsWith(".html"))) {
    const page = read(name).replace(/<!-- planned -->[\s\S]*?<!-- \/planned -->|<!--[\s\S]*?-->/g, "");
    const found = [...page.matchAll(/>([^<]+)</g), ...page.matchAll(/ (?:aria-label|title|placeholder|alt)="([^"]*)"/g)];
    for (const [, raw] of found) {
      const label = raw.trim().replaceAll("&amp;", "&");
      // The language picker names each language in that language.
      if (vietnamese.test(label) && label !== "Tiếng Việt") assert.ok(has(label), name + ": " + label);
    }
  }
});

test("every Vietnamese label passed to studioText has English", () => {
  for (const name of readdirSync(folder).filter(file => file.endsWith(".js") && file !== "language.js")) {
    for (const line of read(name).split("\n").filter(text => text.match(/studio(Text|Count)\(/))) {
      for (const [, label] of line.matchAll(/"((?:[^"\\]|\\.)*)"/g)) {
        if (vietnamese.test(label)) assert.ok(has(label), name + ": " + label);
      }
    }
  }
});

test("no English label is empty or still Vietnamese", () => {
  for (const [label, english] of Object.entries(labels)) {
    assert.ok(english.trim(), label);
    assert.doesNotMatch(english, vietnamese, label);
  }
});

test("the market texts have English", () => {
  const source = read("market.js");
  for (const [, label] of source.replace(/\/\/.*$/gm, "").matchAll(/"((?:[^"\\]|\\.)*)"/g)) {
    if (vietnamese.test(label)) assert.ok(has(label), label);
  }
});
