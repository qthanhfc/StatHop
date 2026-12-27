"use strict";

// Until version 1.0 the app kept its settings in the browser under its old
// name. This file runs before all others that read them.
for (const area of ["localStorage", "sessionStorage"]) try {
  const storage = window[area];
  for (const old of Object.keys(storage).filter(key => key.startsWith("syncvoice-"))) {
    const key = old.replace("syncvoice-", "stathop-"), value = storage.getItem(old);
    storage.removeItem(old); // First, because the storage may be full.
    if (storage.getItem(key) === null) storage.setItem(key, value);
  }
} catch { /* A browser that stores nothing has nothing to bring along. */ }

function pageLanguage(words) {
  const button = document.querySelector("#language");
  const key = "stathop-language";
  // English unless this browser was switched to Vietnamese.
  let english = true;
  try {
    english = localStorage.getItem(key) !== "vi";
  } catch {
    // The language can still be switched for the open page.
  }

  const text = (name) => words[name]?.[english ? 1 : 0] ?? "";

  function apply() {
    document.documentElement.lang = english ? "en" : "vi";
    button.lang = english ? "vi" : "en";
    button.textContent = english ? "Tiếng Việt" : "English";
    for (const element of document.querySelectorAll("[data-text]")) {
      element.textContent = text(element.dataset.text);
    }
  }

  button.addEventListener("click", () => {
    english = !english;
    try {
      localStorage.setItem(key, english ? "en" : "vi");
    } catch {
      // Keep the selection for this page.
    }
    apply();
  });
  apply();
  return {
    text,
    get english() { return english; },
    onChange(handler) { button.addEventListener("click", handler); },
  };
}
