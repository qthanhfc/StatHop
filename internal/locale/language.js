"use strict";

function pageLanguage(words) {
  const button = document.querySelector("#language");
  const key = "syncvoice-language";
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
