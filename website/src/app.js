(() => {
  const d = document;
  const by = (id) => d.getElementById(id);
  const set = (id, value) => { const el = by(id); if (el && el.textContent !== value) el.textContent = value; };
  const lang = d.documentElement.lang;
  const demo = by("demo");
  const pad = (n) => String(n).padStart(2, "0");

  // Clock: the visitor's own time and place.
  const zone = Intl.DateTimeFormat().resolvedOptions().timeZone || "";
  const offset = -new Date().getTimezoneOffset();
  const hours = Math.floor(Math.abs(offset) / 60);
  const minutes = Math.abs(offset) % 60;
  set("c-zone", "GMT" + (offset ? (offset < 0 ? "-" : "+") + hours + (minutes ? ":" + pad(minutes) : "") : ""));
  if (/Saigon|Ho_Chi_Minh/.test(zone)) set("c-place", lang === "vi" ? "Việt Nam" : "Vietnam");
  else if (zone.includes("/") && !zone.startsWith("Etc/")) set("c-place", zone.split("/").pop().replace(/_/g, " "));
  const periods = demo.dataset.periods.split("|");
  const weekday = new Intl.DateTimeFormat(lang === "vi" ? "vi" : "en-GB", { weekday: "long" });
  const date = new Intl.DateTimeFormat(lang === "vi" ? "vi" : "en-GB", { day: "numeric", month: "long", year: "numeric" });

  // Pomodoro: starts, pauses and counts down for real.
  const button = by("p-button");
  let left = 1500, endsAt = 0;
  button.addEventListener("click", () => {
    if (endsAt) { left = Math.max(0, Math.round((endsAt - Date.now()) / 1000)); endsAt = 0; }
    else { if (!left) left = 1500; endsAt = Date.now() + left * 1000; }
    button.dataset.on = endsAt ? "1" : "";
    button.setAttribute("aria-label", endsAt ? demo.dataset.pause : demo.dataset.start);
    tick();
  });

  function tick() {
    const now = new Date(), h = now.getHours(), m = now.getMinutes(), s = now.getSeconds();
    set("c-time", pad(h) + ":" + pad(m));
    set("c-sec", ":" + pad(s));
    set("c-period", periods[h < 11 ? 0 : h < 13 ? 1 : h < 18 ? 2 : 3]);
    set("c-weekday", weekday.format(now));
    set("c-date", date.format(now));
    set("c-updated", pad(h) + ":" + pad(m));
    const day = Math.floor((h * 60 + m) / 14.4);
    set("c-day", day + "%");
    by("c-bar").style.setProperty("--v", day);
    if (endsAt) {
      const rest = Math.max(0, Math.round((endsAt - Date.now()) / 1000));
      if (!rest) { endsAt = 0; left = 0; button.dataset.on = ""; button.setAttribute("aria-label", demo.dataset.start); }
      set("p-time", pad(Math.floor(rest / 60)) + ":" + pad(rest % 60));
    }
  }
  tick();

  // Scenes play only while they are on screen. One button pauses or plays all of them.
  const root = d.documentElement;
  const seen = new Set();
  const moving = () => root.classList.contains("moving");
  const play = () => {
    for (const el of d.querySelectorAll("[data-scene]")) el.classList.toggle("go", moving() && seen.has(el));
    for (const el of d.querySelectorAll(".hush")) el.setAttribute("aria-label", moving() ? root.dataset.pause : root.dataset.play);
  };
  if ("IntersectionObserver" in window) {
    const watch = new IntersectionObserver((entries) => {
      for (const e of entries) seen[e.isIntersecting ? "add" : "delete"](e.target);
      play();
    }, { threshold: 0.3 });
    for (const el of d.querySelectorAll("[data-scene]")) watch.observe(el);
  } else root.classList.remove("on", "moving");
  for (const el of d.querySelectorAll(".hush")) el.addEventListener("click", () => {
    if (root.classList.toggle("moving")) root.classList.add("on");
    play();
  });

  // Sensors drift every two seconds, only while the phone is on screen.
  const gauges = [["cpu", 23, 9, "%"], ["ram", 44, 2, "%"], ["gpu", 37, 7, "%"], ["heat", 58, 3, "°"]];
  let visible = true, beat = 0;
  if ("IntersectionObserver" in window) new IntersectionObserver((e) => { visible = e[0].isIntersecting; }).observe(demo);
  setInterval(() => {
    if (d.hidden) return;
    if (visible || endsAt) tick();
    if (!visible || !moving() || ++beat % 2) return;
    for (const [id, base, range, unit] of gauges) {
      const value = Math.round(base + (Math.random() * 2 - 1) * range);
      set("g-" + id, value + unit);
      by("r-" + id).style.setProperty("--v", value);
    }
    set("n-down", (2.6 + Math.random() * 1.6).toFixed(1) + " MB/s");
    set("n-up", Math.round(560 + Math.random() * 120) + " kB/s");
  }, 1000);

  // On a phone, offer to send the page to the computer, where StatHop is installed.
  const share = by("share");
  if (share && navigator.share) share.addEventListener("click", () => navigator.share({ title: d.title, url: location.href }).catch(() => {}));

  // Opened from a folder, "vi/" would list its files, so name the page itself.
  if (location.protocol === "file:") addEventListener("click", (e) => {
    const link = e.target.closest("a[href]");
    if (link && link.protocol === "file:" && link.pathname.endsWith("/")) link.pathname += "index.html";
  }, true);

  // The download buttons start the download at once. Point them at the newest Windows ZIP.
  // Test versions are only for people who choose them on GitHub or in the app.
  const find = () => fetch("https://api.github.com/repos/qthanhfc/StatHop/releases?per_page=20")
    .then((r) => (r.ok ? r.json() : []))
    .then((list) => {
      for (const release of list) {
        if (release.prerelease) continue;
        const zip = release.assets.find((a) => /^StatHop-.*windows-x64\.zip$/.test(a.name));
        if (!zip) continue;
        for (const link of d.querySelectorAll("[data-get]")) link.href = zip.browser_download_url;
        for (const el of d.querySelectorAll("[data-version]")) el.textContent = release.tag_name + ", " + Math.round(zip.size / 1048576) + " MB";
        return;
      }
    })
    .catch(() => {});

  // Count clicks on the download buttons. Sends no data about the visitor, and the download never waits for it.
  for (const link of d.querySelectorAll("[data-get]")) link.addEventListener("click", () => {
    if (navigator.sendBeacon && !navigator.webdriver) navigator.sendBeacon("https://quangthanh.cv/api/stathop");
  });

  // The number of stars on the GitHub button. If GitHub does not answer, the number from the last build stays.
  const count = () => fetch("https://api.github.com/repos/qthanhfc/StatHop")
    .then((r) => (r.ok ? r.json() : {}))
    .then((repo) => {
      if (!Number.isInteger(repo.stargazers_count)) return;
      const stars = new Intl.NumberFormat("en", { notation: "compact" }).format(repo.stargazers_count);
      for (const el of d.querySelectorAll("[data-stars]")) el.textContent = stars;
    })
    .catch(() => {});
  addEventListener("load", () => (window.requestIdleCallback || setTimeout)(() => { find(); count(); }));
})();
