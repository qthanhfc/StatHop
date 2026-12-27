"use strict";

// Coin prices on the data source page. Rows stay in place while their numbers
// change, so a click never lands on a row that was just replaced.
const marketRows = new Map();
let marketState, marketRequest = 0, marketTimer, marketFoundKey = "";

const marketProblems = {
  offline: "Máy tính chưa kết nối được nguồn giá.", refused: "Nguồn giá từ chối mạng này.",
  busy: "Nguồn giá yêu cầu chờ một lát.", failed: "Nguồn giá đang gặp lỗi.",
  unknown: "Mã này không còn giao dịch.", full: "Đã đủ 5 mã. Hãy bỏ bớt mã cũ.",
  unsaved: "Không lưu được danh sách mã trên máy tính.", source: "Chưa lấy được dữ liệu. Hãy thử lại.",
};
const marketProblem = code => studioText(marketProblems[code] || marketProblems.source);

function marketPrice(value) {
  if (!(value > 0)) return "—";
  const places = value >= 1 ? 2 : value >= .01 ? 4 : Math.min(12, 3 - Math.floor(Math.log10(value)));
  return "$" + value.toLocaleString(studioLocale(), {minimumFractionDigits:places, maximumFractionDigits:places});
}

function marketRow(id) {
  const root = document.createElement("tr"), cells = {};
  for (const name of ["code", "price", "change", "high", "low", "card", "actions"]) {
    cells[name] = document.createElement("td");
    root.append(cells[name]);
  }
  const code = document.createElement("strong"), name = document.createElement("span");
  name.className = "lbl";
  cells.code.append(code, name);
  const actions = document.createElement("div");
  actions.className = "market-actions";
  const button = (kind, text) => {
    const item = document.createElement("button");
    item.type = "button";
    item.className = "btn";
    item.textContent = text;
    item.onclick = () => action("market-" + kind, 0, "", {Key:id});
    actions.append(item);
    return item;
  };
  const up = button("up", "↑"), down = button("down", "↓"), remove = button("remove", "×");
  cells.actions.append(actions);
  return {root, cells, code, name, up, down, remove};
}

function renderMarket(state) {
  marketState = state;
  byID("market-card").hidden = !state;
  if (!state) return;
  const items = state.View.items || [], age = state.View.ageMs, late = age > 20000;
  if (byID("market-on").checked !== state.On) byID("market-on").checked = state.On;
  byID("market-body").hidden = byID("market-open").hidden = !state.On;
  byID("market-colors").value = state.RedUp ? "red" : "green";
  const status = !state.On ? "Tắt" : !items.length ? "" : age === undefined ? state.View.problem ? "Không lấy được giá" : "Đang lấy giá…" : late ? "Giá cũ" : "Có giá";
  byID("market-status").textContent = status ? studioText(status) : "—";
  byID("market-status").classList.toggle("warn", state.On && (late || Boolean(state.View.problem)));
  const problem = state.Problem || state.On && state.View.problem;
  byID("market-problem").textContent = problem ? marketProblem(problem) : "";
  byID("market-problem").hidden = !problem;
  byID("market-empty").hidden = items.length > 0;
  byID("market-count").textContent = items.length + "/" + (state.View.max || 5) + studioText(" mã đang theo dõi");
  const table = byID("market-rows").parentElement;
  table.hidden = !items.length;
  table.dataset.redUp = String(state.RedUp);
  for (const id of marketRows.keys()) if (!items.some(item => item.id === id)) marketRows.delete(id);
  items.forEach((item, i) => {
    if (!marketRows.has(item.id)) marketRows.set(item.id, marketRow(item.id));
    const row = marketRows.get(item.id), {cells} = row;
    const percent = item.price > 0 && item.open > 0 ? (item.price / item.open - 1) * 100 : null;
    const flat = percent === null || Math.abs(percent) < .005;
    row.code.textContent = item.code;
    row.name.textContent = item.gone ? studioText("Không còn giao dịch") : item.name || "";
    cells.price.textContent = marketPrice(item.price);
    cells.change.textContent = percent === null ? "—" : (flat ? "" : percent > 0 ? "▲ +" : "▼ −") +
      Math.abs(percent).toLocaleString(studioLocale(), {minimumFractionDigits:2, maximumFractionDigits:2}) + "%";
    cells.change.dataset.trend = flat ? "flat" : percent > 0 ? "up" : "down";
    cells.high.textContent = marketPrice(item.high);
    cells.low.textContent = marketPrice(item.low);
    cells.card.textContent = i < 4 ? "✓" : "—";
    row.up.disabled = i === 0;
    row.down.disabled = i === items.length - 1;
    for (const [button, text] of [[row.up, studioText("Đưa lên")], [row.down, studioText("Đưa xuống")], [row.remove, studioText("Bỏ theo dõi")]]) {
      button.title = text;
      button.setAttribute("aria-label", text + " · " + item.code);
    }
  });
  const body = byID("market-rows"), wanted = items.map(item => marketRows.get(item.id).root);
  if (wanted.length !== body.children.length || wanted.some((root, i) => body.children[i] !== root)) body.replaceChildren(...wanted);
  renderMarketFound(state.Search);
}

function openMarketSearch() {
  byID("market-query").value = "";
  searchMarket();
}
function searchMarket() {
  clearTimeout(marketTimer);
  action("market-search", ++marketRequest, "", {Value:byID("market-query").value.trim()});
}
function renderMarketFound(search) {
  if (byID("market-tools").hidden) return;
  const current = search?.Request === marketRequest;
  const found = search?.Found || [];
  byID("market-search-status").textContent = marketState.Problem ? marketProblem(marketState.Problem) : !current || search.Busy ? studioText("Đang tìm…") :
    search.Problem ? marketProblem(search.Problem) : found.length ? "" : studioText("Không có mã phù hợp.");
  const key = JSON.stringify([found, studioLocale()]);
  if (key === marketFoundKey) return;
  marketFoundKey = key;
  byID("market-found").replaceChildren(...found.map(item => {
    const row = document.createElement("li"), title = document.createElement("span"), code = document.createElement("strong");
    const price = document.createElement("span"), button = document.createElement("button");
    code.textContent = item.code;
    title.append(code, item.name ? " " + item.name : "");
    price.className = "mono";
    price.textContent = marketPrice(item.price);
    button.type = "button";
    button.className = "btn";
    button.textContent = studioText(item.added ? "Bỏ theo dõi" : "Theo dõi");
    button.setAttribute("aria-label", button.textContent + " · " + item.code);
    button.onclick = () => action(item.added ? "market-remove" : "market-add", 0, "", {Key:item.id});
    row.append(title, price, button);
    return row;
  }));
}

document.getElementById("market-on").onchange = event => action("market-switch", 0, "", {Value:event.target.checked ? "on" : "off"});
document.getElementById("market-colors").onchange = event => action("market-colors", 0, "", {Value:event.target.value});
document.getElementById("market-query").oninput = () => {
  clearTimeout(marketTimer);
  marketTimer = setTimeout(searchMarket, 250);
};
document.getElementById("market-search-form").onsubmit = event => {
  event.preventDefault();
  searchMarket();
};
