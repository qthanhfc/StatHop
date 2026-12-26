"use strict";

// phoneMarket shows coin prices: on the board card that takes the place of a
// VPS without data, and on a page of its own. The PC reads the prices, and it
// does so only while a phone asks here.
function phoneMarket({ request, language, clock, changed, preview = false }) {
  const page = document.querySelector("#phone-market");
  const node = id => document.querySelector("#mk-" + id);
  const say = (vi, en) => language.english ? en : vi;
  const setText = (element, value) => { if (element.textContent !== value) element.textContent = value; };
  const put = (id, value) => setText(node(id), value);
  const EVERY = 3000, OLD = 20000;

  let view = null, readAt = 0, lost = false;
  let visible = false, ready = false, card = false, note = "";
  let loading = null, lastLoad = 0;
  let detail = null, busy = false, searching = 0;

  function digits(value) {
    if (value >= 10000) return [0, 0];
    if (value >= 1) return [2, 2];
    if (value >= 0.01) return [4, 4];
    // A very small price needs its first digits, not a row of zeros.
    const places = Math.min(12, 3 - Math.floor(Math.log10(value)));
    return [places, places];
  }
  const locale = () => say("vi-VN", "en-US");
  function price(value, exact = false) {
    if (!(value > 0)) return "—";
    const [least, most] = exact && value >= 10000 ? [2, 2] : digits(value);
    return "$" + value.toLocaleString(locale(), { minimumFractionDigits: least, maximumFractionDigits: most });
  }
  function amount(value) {
    if (!(value > 0)) return "—";
    for (const [size, vi, en] of [[1e9, " tỷ", "B"], [1e6, " triệu", "M"], [1e3, " nghìn", "K"]]) {
      if (value >= size) return "$" + (value / size).toLocaleString(locale(), { maximumFractionDigits: 1 }) + say(vi, en);
    }
    return "$" + Math.round(value);
  }
  const share = (now, before) => now > 0 && before > 0 ? (now / before - 1) * 100 : null;
  function trend(percent) {
    if (percent === null || Math.abs(percent) < .005) return "flat";
    return percent > 0 ? "up" : "down";
  }
  // The arrow and the sign carry the meaning for people who cannot tell the colors apart.
  function percentText(percent) {
    if (percent === null) return "—";
    const text = Math.abs(percent).toLocaleString(locale(), { minimumFractionDigits: 2, maximumFractionDigits: 2 }) + "%";
    return { up: "▲ +", down: "▼ −", flat: "" }[trend(percent)] + text;
  }
  const time = ms => clock.hours(clock.date(ms));
  const old = () => lost || !readAt || Date.now() - readAt > OLD;

  function drawing(className) {
    const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
    const area = document.createElementNS("http://www.w3.org/2000/svg", "path"), line = document.createElementNS("http://www.w3.org/2000/svg", "path");
    svg.setAttribute("class", className);
    svg.setAttribute("viewBox", "0 0 100 30");
    svg.setAttribute("preserveAspectRatio", "none");
    svg.setAttribute("aria-hidden", "true");
    area.setAttribute("class", "mk-area");
    line.setAttribute("class", "mk-line");
    svg.append(area, line);
    return { svg, area, line };
  }
  // draw fits the values into a box and returns the height of the first one.
  function draw({ area, line }, values, width, height) {
    let path = "", start = height;
    if (values.length > 1) {
      const low = Math.min(...values), high = Math.max(...values), span = high - low;
      const y = value => span ? height - 1.5 - (value - low) / span * (height - 3) : height / 2;
      path = values.map((value, i) => (i ? "L" : "M") + (i * width / (values.length - 1)).toFixed(2) + " " + y(value).toFixed(2)).join("");
      start = y(values[0]);
    }
    line.setAttribute("d", path);
    area.setAttribute("d", path && path + "V" + height + "H0Z");
    return start;
  }

  function makeRow(tag) {
    const root = document.createElement("li"), body = document.createElement(tag);
    const part = (name, text) => {
      const element = document.createElement(text);
      element.className = name;
      return element;
    };
    const title = part("mk-title", "span"), code = document.createElement("strong"), name = document.createElement("span");
    const value = part("mk-price", "span"), change = part("mk-change", "span"), chart = drawing("mk-spark");
    title.append(code, name);
    body.className = "mk-row";
    if (tag === "button") body.type = "button";
    body.append(title, chart.svg, value, change);
    root.append(body);
    return { root, body, code, name, value, change, chart, drawn: null };
  }
  function fillRow(row, item) {
    const percent = share(item.price, item.open);
    setText(row.code, item.code);
    setText(row.name, item.gone ? say("Không còn giao dịch", "No longer traded") : item.name || "");
    setText(row.value, price(item.price));
    setText(row.change, item.gone ? "" : percentText(percent));
    row.body.dataset.trend = trend(percent);
    const values = item.line?.length > 1 && item.price > 0 ? [...item.line, item.price] : [];
    const signature = values.join();
    if (row.drawn !== signature) {
      row.drawn = signature;
      draw(row.chart, values, 100, 30);
    }
  }
  // Rows stay in the page while their numbers change, so a tap is never lost.
  function list(host, rows, items, make) {
    for (const id of rows.keys()) if (!items.some(item => item.id === id)) rows.delete(id);
    for (const item of items) {
      if (!rows.has(item.id)) rows.set(item.id, make(item.id));
      fillRow(rows.get(item.id), item);
    }
    const wanted = items.map(item => rows.get(item.id).root);
    if (wanted.length !== host.children.length || wanted.some((root, i) => host.children[i] !== root)) host.replaceChildren(...wanted);
  }
  const cardRows = new Map(), pageRows = new Map();

  const problems = {
    offline: ["Máy tính chưa kết nối được nguồn giá.", "The computer cannot reach the price source."],
    refused: ["Nguồn giá từ chối mạng này.", "The price source refuses this network."],
    busy: ["Nguồn giá yêu cầu chờ một lát.", "The price source asked to wait a moment."],
    failed: ["Nguồn giá đang gặp lỗi.", "The price source has a problem."],
    market_symbol_unknown: ["Mã này không còn giao dịch.", "This symbol is no longer traded."],
    market_full: ["Đã đủ 5 mã. Hãy bỏ bớt mã cũ.", "The list has 5 symbols. Remove an old one first."],
    market_not_saved: ["Máy tính không lưu được. Hãy thử lại.", "The computer could not save it. Try again."],
    market_source_failed: ["Chưa lấy được dữ liệu. Hãy thử lại.", "Could not read the data. Try again."],
    connection: ["Mất kết nối tới máy tính.", "The connection to the computer was lost."],
  };
  const problemText = code => say(...(problems[code] || problems.market_source_failed));

  function status() {
    if (lost) return problemText("connection");
    if (view?.problem) return problemText(view.problem);
    return "";
  }

  function render() {
    const items = view?.items ?? [], late = old();
    page.toggleAttribute("data-red-up", Boolean(view?.redUp));
    node("card-list").toggleAttribute("data-red-up", Boolean(view?.redUp));
    list(node("card-list"), cardRows, items.slice(0, 4), () => makeRow("div"));
    const when = !view ? say("Đang lấy giá…", "Reading prices…") : !readAt ? (status() ? say("Chưa có giá", "No prices") : say("Đang lấy giá…", "Reading prices…")) :
      late ? say("Giá lúc ", "Prices at ") + time(readAt) : say("Cập nhật ", "Updated ") + time(readAt);
    put("card-status", readAt && !late ? time(readAt) : when);
    node("card-dot").dataset.status = !readAt ? "" : late ? "warning" : "ok";
    put("card-note", note);
    node("card-note").hidden = !note;
    put("updated", when);
    node("updated").dataset.late = String(late && readAt > 0);
    if (visible || !page.hidden) {
      list(node("list"), pageRows, items, id => {
        const row = makeRow("button");
        row.body.addEventListener("click", () => openDetail(id));
        return row;
      });
      node("group").hidden = !items.length;
      node("empty").hidden = !view || items.length > 0;
      put("status", status());
      node("status").hidden = !status();
    }
    renderDetail();
  }

  function accept(next) {
    view = next;
    if (Number.isFinite(next.ageMs)) readAt = Date.now() - next.ageMs;
    else readAt = 0;
    lost = false;
    render();
    changed?.();
  }

  async function load() {
    if (loading) return;
    const check = loading = new AbortController();
    lastLoad = Date.now();
    try {
      const { status, data } = await request(visible ? "/api/market" : "/api/market?view=card", undefined, check);
      if (loading !== check) return;
      if (status === 200 && Array.isArray(data.items)) accept(data);
      else if ([401, 403, 404].includes(status)) clear();
    } catch {
      if (loading === check) {
        lost = true;
        render();
      }
    } finally {
      if (loading === check) loading = null;
    }
  }
  function clear() {
    view = null;
    readAt = 0;
    render();
    changed?.();
  }

  // send returns a problem code, or an empty text when it worked.
  async function send(change) {
    if (busy) return "busy";
    busy = true;
    try {
      const { status, data } = await request("/api/market/changes", change);
      if (status !== 200) return data?.error || "market_source_failed";
      loading?.abort();
      loading = null;
      accept(data);
      return "";
    } catch {
      return "connection";
    } finally {
      busy = false;
    }
  }

  // One symbol, with a chart.
  const sheet = node("sheet"), big = { area: node("chart-area"), line: node("chart-line") };
  const spans = [["day", "1 ngày", "1 day"], ["week", "1 tuần", "1 week"], ["month", "1 tháng", "1 month"], ["year", "1 năm", "1 year"]];
  function openDetail(id) {
    detail = { id, span: detail?.span || "day", points: null, failure: "", at: 0 };
    renderDetail();
    sheet.showModal();
    void loadChart();
  }
  async function loadChart() {
    const wanted = detail;
    if (!wanted) return;
    wanted.at = Date.now();
    const span = wanted.span;
    let points = null;
    try {
      const { status, data } = await request("/api/market/chart?id=" + encodeURIComponent(wanted.id) + "&span=" + span);
      if (status === 200 && Array.isArray(data.points)) points = data.points;
    } catch { /* The old chart, or a message, stays. */ }
    if (detail !== wanted || wanted.span !== span) return;
    if (points) wanted.points = points;
    wanted.chartFailed = !points && !wanted.points;
    renderDetail();
  }
  function chartDay(seconds, span) {
    const date = clock.date(seconds * 1000);
    if (span === "day") return clock.hours(date);
    const day = String(date.getUTCDate()).padStart(2, "0") + "/" + String(date.getUTCMonth() + 1).padStart(2, "0");
    return span === "year" ? day + "/" + date.getUTCFullYear() : day;
  }
  function renderDetail() {
    if (!detail) return;
    const item = view?.items.find(candidate => candidate.id === detail.id);
    if (!item) {
      if (sheet.open && view && visible && view.items.length === view.count) sheet.close();
      return;
    }
    const percent = share(item.price, item.open);
    put("sheet-title", item.code);
    put("sheet-name", item.name || "");
    put("sheet-price", price(item.price, true));
    put("sheet-change", percentText(percent) + say(" trong 24 giờ", " in 24 hours"));
    node("sheet-change").dataset.trend = trend(percent);
    sheet.toggleAttribute("data-red-up", Boolean(view.redUp));
    const known = detail.points?.length > 1;
    const values = known ? detail.points.map(point => point[1]) : [];
    if (known && item.price > 0) values.push(item.price);
    const start = draw(big, values, 300, 120), change = known ? share(values[values.length - 1], values[0]) : null;
    node("chart-start").setAttribute("d", known ? "M0 " + start.toFixed(2) + "H300" : "");
    node("chart").dataset.trend = trend(change);
    const label = spans.find(([key]) => key === detail.span);
    put("chart-note", known ? say(label[1], label[2]) + ": " + percentText(change) : detail.chartFailed ? problemText("market_source_failed") : say("Đang tải biểu đồ…", "Loading the chart…"));
    put("chart-from", known ? chartDay(detail.points[0][0], detail.span) : "");
    put("chart-to", known ? say("Bây giờ", "Now") : "");
    if (known) node("chart").setAttribute("aria-label", item.code + " · " + say(label[1], label[2]) + " · " + percentText(change));
    node("spans").replaceChildren(...spans.map(([key, vi, en]) => {
      const button = document.createElement("button");
      button.type = "button";
      button.textContent = say(vi, en);
      button.setAttribute("aria-pressed", String(key === detail.span));
      button.addEventListener("click", () => {
        if (!detail || detail.span === key) return;
        Object.assign(detail, { span: key, points: null, chartFailed: false });
        renderDetail();
        void loadChart();
      });
      return button;
    }));
    put("open-price", price(item.open));
    put("volume", amount(item.volume));
    put("high", price(item.high));
    put("low", price(item.low));
    node("top").disabled = busy || view.items[0]?.id === item.id;
    node("remove").disabled = busy;
    put("sheet-problem", detail.failure);
    node("sheet-problem").hidden = !detail.failure;
  }
  async function edit(action) {
    const wanted = detail;
    if (!wanted || busy) return;
    const failure = await send({ action, id: wanted.id });
    if (detail !== wanted) return;
    wanted.failure = failure ? problemText(failure) : "";
    if (!failure && action === "remove") sheet.close();
    else renderDetail();
  }
  node("top").addEventListener("click", () => edit("top"));
  node("remove").addEventListener("click", () => edit("remove"));
  node("sheet-close").addEventListener("click", () => sheet.close());
  sheet.addEventListener("click", event => { if (event.target === sheet) sheet.close(); });
  sheet.addEventListener("close", () => { detail = detail && { span: detail.span }; });

  // Search the coins of the source. An empty search lists the busiest.
  const finder = node("finder"), query = node("query");
  let found = [], searchTimer, searchState = "";
  function renderFound() {
    put("found-status", searchState === "busy" ? say("Đang tìm…", "Searching…") : searchState ? problemText(searchState) :
      found.length ? "" : say("Không tìm thấy mã phù hợp.", "No matching symbol."));
    node("found-status").hidden = !node("found-status").textContent;
    node("found").replaceChildren(...found.map(item => {
      const row = document.createElement("li"), button = document.createElement("button");
      const title = document.createElement("span"), code = document.createElement("strong"), name = document.createElement("span");
      const value = document.createElement("span"), mark = document.createElement("i");
      button.type = "button";
      button.className = "mk-found";
      title.className = "mk-title";
      value.className = "mk-price";
      code.textContent = item.code;
      name.textContent = item.name || "";
      value.textContent = price(item.price);
      mark.textContent = item.added ? "✓" : "+";
      mark.setAttribute("aria-hidden", "true");
      button.setAttribute("aria-pressed", String(Boolean(item.added)));
      button.setAttribute("aria-label", item.code + (item.name ? " · " + item.name : "") + " · " + (item.added ? say("Đang theo dõi, chạm để bỏ", "Watched, tap to remove") : say("Theo dõi", "Watch")));
      button.addEventListener("click", async () => {
        if (busy) return;
        const failure = await send({ action: item.added ? "remove" : "add", id: item.id });
        if (failure) searchState = failure;
        else {
          searchState = "";
          item.added = !item.added;
        }
        renderFound();
      });
      title.append(code, name);
      button.append(title, value, mark);
      row.append(button);
      return row;
    }));
  }
  async function search() {
    const turn = ++searching;
    searchState = "busy";
    renderFound();
    let next = [], problem = "";
    try {
      const { status, data } = await request("/api/market/search?text=" + encodeURIComponent(query.value.trim().slice(0, 30)));
      if (status === 200 && Array.isArray(data.found)) next = data.found;
      else problem = data?.error || "market_source_failed";
    } catch {
      problem = "connection";
    }
    if (turn !== searching) return;
    found = next;
    searchState = problem;
    renderFound();
  }
  node("add").addEventListener("click", () => {
    query.value = "";
    found = [];
    finder.showModal();
    void search();
  });
  query.addEventListener("input", () => {
    clearTimeout(searchTimer);
    searchTimer = setTimeout(search, 250);
  });
  node("finder-form").addEventListener("submit", event => {
    event.preventDefault();
    clearTimeout(searchTimer);
    query.blur();
    void search();
  });
  node("finder-close").addEventListener("click", () => finder.close());
  finder.addEventListener("click", event => { if (event.target === finder) finder.close(); });
  finder.addEventListener("close", () => { searching++; clearTimeout(searchTimer); });

  const labels = [page, sheet, finder].flatMap(host => [...host.querySelectorAll("[data-en]")]).map(element => [element, element.textContent, element.dataset.en]);
  const names = [page, sheet, finder].flatMap(host => [host, ...host.querySelectorAll("[data-en-label]")])
    .map(element => [element, element.getAttribute("aria-label"), element.dataset.enLabel]);
  function translate() {
    page.lang = sheet.lang = finder.lang = say("vi", "en");
    for (const [element, vi, en] of labels) setText(element, say(vi, en));
    for (const [element, vi, en] of names) if (en) element.setAttribute("aria-label", say(vi, en));
    query.placeholder = say("Ví dụ: BTC, Solana", "For example: BTC, Solana");
    render();
    if (finder.open) renderFound();
  }
  language.onChange(translate);
  translate();

  function tick() {
    if (!ready || document.hidden || !visible && !card) return;
    const now = Date.now();
    // The first prices follow a moment after the first question.
    if (now - lastLoad >= (readAt && !lost ? EVERY : 1000)) void load();
    if (detail?.id && sheet.open && detail.span === "day" && now - detail.at >= 60000) void loadChart();
    if (readAt && old()) render();
  }
  if (!preview) {
    setInterval(tick, 500);
    document.addEventListener("visibilitychange", tick);
  }

  return {
    // The board asks for the card. The text tells why the VPS is not there.
    want(on, text = "") {
      if (note !== text) {
        note = text;
        render();
      }
      if (card === on) return;
      card = on;
      if (on) tick();
    },
    has: () => Boolean(view?.items.some(item => item.price > 0)),
    preview(next) {
      if (preview && next?.items) accept(next);
      else if (preview) clear();
    },
    update({ visible: show, ready: usable, paired }) {
      ready = usable;
      if (!paired && view) clear();
      if (visible === show) return;
      visible = show;
      page.hidden = !show;
      if (show) {
        lastLoad = 0;
        render();
        tick();
      } else {
        if (sheet.open) sheet.close();
        if (finder.open) finder.close();
      }
    },
    get busy() { return sheet.open === true || finder.open === true; },
  };
}
