"use strict";

function phoneDashboard({ request, recheckSession, language, showAppearance, theme, snapshot, prices, preview = false }) {
  const root = document.documentElement;
  const page = document.querySelector("#phone-dashboard");
  const node = (id) => document.querySelector("#db-" + id);
  const background = node("background");
  const vpsStack = node("vps-stack");
  const vpsCard = node("vps-card");
  const dash = "—";
  const say = (vi, en) => language?.english ? en : vi;
  const two = (n) => String(n).padStart(2, "0");
  const setText = (element, value) => {
    if (element.textContent !== value) element.textContent = value;
  };
  const put = (id, value) => setText(node(id), value);
  const sized = (value, unit, precision = 0) => Number.isFinite(value) ? value.toFixed(precision) + unit : dash;
  const count = new Intl.NumberFormat("en", { notation: "compact", maximumFractionDigits: 2 });
  const fullCount = { vi: new Intl.NumberFormat("vi"), en: new Intl.NumberFormat("en") };
  const weekdays = {
    vi: ["Chủ Nhật", "Thứ Hai", "Thứ Ba", "Thứ Tư", "Thứ Năm", "Thứ Sáu", "Thứ Bảy"],
    en: ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"],
  };
  const months = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
  let display = {};
  const clockTime = (date) => display.hour12 ? (date.getUTCHours() % 12 || 12) + ":" + two(date.getUTCMinutes()) :
    two(date.getUTCHours()) + ":" + two(date.getUTCMinutes());
  const halfDay = (date) => date.getUTCHours() < 12 ? say("SA", "AM") : say("CH", "PM");
  const hours = (date) => clockTime(date) + (display.hour12 ? " " + halfDay(date) : "");
  const degrees = (celsius) => sized(display.fahrenheit && Number.isFinite(celsius) ? celsius * 9 / 5 + 32 : celsius, "°");
  const range = (value, unit, divisor) => {
    if (!(value?.total > 0) || !Number.isFinite(value.used)) return dash;
    const show = (bytes) => String(Number((bytes / divisor).toFixed(1)));
    return show(value.used) + "/" + show(value.total) + unit;
  };
  const ratio = (space) => space?.total > 0 ? space.used / space.total * 100 : null;
  let active = false;
  let pressedBackground = false;
  let controller = null;
  let acknowledgingRevision;
  let lastPoll = 0;
  let localClock;
  let timeZone = "";
  let clockOffset;
  let clockName = "";
  let weatherLocation;
  let clockPlace = "Hà Nội";
  // The default place has a saved Vietnamese name. Other places keep theirs.
  const clockLabel = () => clockOffset === undefined ? clockName || placeLabel() : say("Giờ máy tính", "Computer time");
  const placeLabel = () => clockPlace === "Hà Nội" ? say("Hà Nội", "Hanoi") : clockPlace;

  // The clock follows the weather place unless Settings on the PC choose another zone.
  function setDashboardLocation(location, choice = display) {
    weatherLocation = location;
    display = choice;
    clockOffset = Number.isInteger(display.offsetMinutes) ? display.offsetMinutes : undefined;
    const ownZone = clockOffset === undefined && typeof display.timezone === "string" ? display.timezone : "";
    const nextZone = ownZone || (typeof location?.timezone === "string" ? location.timezone : "");
    if (timeZone !== nextZone) {
      timeZone = nextZone;
      localClock = undefined;
      if (timeZone) {
        try {
          localClock = new Intl.DateTimeFormat("en-GB", {
            timeZone, hourCycle: "h23", year: "numeric", month: "2-digit", day: "2-digit",
            hour: "2-digit", minute: "2-digit", second: "2-digit",
          });
        } catch { /* Older browsers can always use Hanoi time. */ }
      }
    }
    clockPlace = localClock && location?.name ? location.name : "Hà Nội";
    clockName = ownZone && localClock ? ownZone.split("/").pop().replaceAll("_", " ") : "";
    node("clock-location").title = clockLabel();
    node("weather-card").setAttribute("aria-label", say("Thời tiết · ", "Weather · ") + placeLabel());
    clock(Date.now());
  }

  function dashboardDate(ms) {
    if (clockOffset !== undefined) return new Date(ms + clockOffset * 60000);
    if (!localClock) return new Date(ms + 7 * 3600000);
    const parts = Object.fromEntries(localClock.formatToParts(ms).map(({ type, value }) => [type, value]));
    return new Date(Date.UTC(parts.year, parts.month - 1, parts.day, parts.hour, parts.minute, parts.second));
  }

  function gmtOffset(ms, local) {
    const minutes = Math.round((local.getTime() - ms) / 60000);
    if (minutes === 0) return "GMT";
    const magnitude = Math.abs(minutes);
    const fraction = magnitude % 60;
    return "GMT" + (minutes < 0 ? "-" : "+") + Math.floor(magnitude / 60) + (fraction ? ":" + two(fraction) : "");
  }

  function clock(now) {
    const local = dashboardDate(now);
    const hour = local.getUTCHours();
    const seconds = local.getUTCSeconds();
    const progress = Math.round((hour * 60 + local.getUTCMinutes()) / 14.4);
    put("clock-location", clockLabel() + " · " + gmtOffset(now, local));
    put("clock", clockTime(local));
    put("seconds", ":" + two(seconds));
    put("period", display.hour12 ? halfDay(local) : hour < 12 ? say("Sáng", "Morning") : hour < 18 ? say("Chiều", "Afternoon") : say("Tối", "Evening"));
    put("weekday", say(weekdays.vi, weekdays.en)[local.getUTCDay()]);
    put("date", local.getUTCDate() + say(" tháng " + (local.getUTCMonth() + 1) + ", ", " " + months[local.getUTCMonth()] + " ") + local.getUTCFullYear());
    put("day-percent", progress + "%");
    node("day").value = progress;
  }

  let focusTime = 25 * 60 * 1000;
  const timerKey = "syncvoice-pomodoro";
  const bell = node("pomodoro-bell");
  // The clip starts with silence so a tap can enable playback without ringing.
  const bellStart = 0.45;
  let bellReady = false;
  let timer = { completed: 0, remaining: focusTime, ends: 0, duration: focusTime };
  try {
    const saved = JSON.parse(localStorage.getItem(timerKey));
    const duration = saved?.duration ?? focusTime;
    if (Number.isInteger(saved?.completed) && saved.completed >= 0 && saved.completed <= 4 &&
        Number.isFinite(duration) && duration >= 60000 && duration <= 7200000 &&
        Number.isFinite(saved.remaining) && saved.remaining > 0 && saved.remaining <= duration &&
        Number.isFinite(saved.ends) && saved.ends >= 0) timer = { ...saved, duration };
  } catch { /* The timer can run without storage. */ }

  function saveTimer() {
    try { localStorage.setItem(timerKey, JSON.stringify(timer)); }
    catch { /* Keep the current timer in this page. */ }
  }

  function armPomodoroBell() {
    if (bellReady || !bell.paused) return;
    bell.currentTime = 0;
    void bell.play().then(() => {
      bellReady = true;
      if (bell.currentTime < bellStart) bell.pause();
    }, () => {});
  }

  function playPomodoroBell() {
    bell.currentTime = bellStart;
    void bell.play().then(() => { bellReady = true; }, () => { bellReady = false; });
  }

  function pomodoro(now) {
    if (timer.ends && timer.ends <= now) {
      timer = { completed: Math.min(4, timer.completed + 1), remaining: focusTime, ends: 0, duration: focusTime };
      saveTimer();
      playPomodoroBell();
    }
    const remaining = Math.ceil((timer.ends ? timer.ends - now : timer.remaining) / 1000);
    put("timer", two(Math.floor(remaining / 60)) + ":" + two(remaining % 60));
    put("completed", timer.completed + "/4");
    for (let i = 1; i <= 4; i++) node("step-" + i).dataset.status = i <= timer.completed ? "done" : "";
    let status = say("Tập trung · còn lại", "Focus · remaining");
    if (!timer.ends) {
      if (timer.remaining < timer.duration) status = say("Đã tạm dừng", "Paused");
      else if (timer.completed === 4) status = say("Đã xong 4 phiên", "4 sessions done");
      else if (timer.completed > 0) status = say("Đã xong phiên", "Session done");
    }
    put("timer-status", status);
    node("pomodoro").setAttribute("aria-label", timer.ends ? say("Tạm dừng", "Pause") : timer.remaining < timer.duration ? say("Tiếp tục", "Resume") : say("Bắt đầu phiên tập trung", "Start focus session"));
    node("play").toggleAttribute("hidden", Boolean(timer.ends));
    node("pause").toggleAttribute("hidden", !timer.ends);
  }

  if (!preview) node("pomodoro").addEventListener("click", () => {
    const now = Date.now();
    pomodoro(now);
    if (timer.ends) {
      timer.remaining = timer.ends - now;
      timer.ends = 0;
    } else {
      armPomodoroBell();
      if (timer.completed === 4) timer.completed = 0;
      timer.ends = now + timer.remaining;
    }
    saveTimer();
    pomodoro(now);
  });

  // A running timer can be restored after reloading, before audio has been enabled in this page.
  document.addEventListener("click", event => {
    if (active && timer.ends && event.isTrusted) armPomodoroBell();
  }, { capture: true });

  function weather(w) {
    put("weather-temperature", degrees(w?.temperature));
    put("weather-range", say("C", "H") + degrees(w?.high) + say(" · T", " · L") + degrees(w?.low));
    put("humidity", sized(w?.humidity, "%"));
    put("wind", sized(w?.wind, " km/h"));
    put("uv", sized(w?.uv, ""));
    const code = w?.code;
    const conditions = { 0: say("Trời quang", "Clear"), 1: say("Ít mây", "Mostly clear"), 2: say("Mây rải rác", "Partly cloudy"), 3: say("Nhiều mây", "Overcast") };
    const description = conditions[code] || (code >= 95 ? say("Dông", "Thunderstorm") : code >= 85 || code >= 71 && code <= 77 ? say("Tuyết", "Snow") :
      code >= 51 ? say("Mưa", "Rain") : code >= 45 ? say("Sương mù", "Fog") : say("Thời tiết", "Weather"));
    put("weather-status", description);
    node("weather-sun").toggleAttribute("hidden", Number.isFinite(code) && code >= 3);
  }

  function resetTime(unix, weekly, showDate) {
    if (!(unix > 0)) return dash;
    const minutes = Math.ceil((unix * 1000 - Date.now()) / 60000);
    if (minutes <= 0) return say("đang cập nhật", "updating");
    if (!weekly) {
      if (minutes >= 1440) return Math.floor(minutes / 1440) + say(" ngày", "d");
      return Math.floor(minutes / 60) + say("g ", "h ") + two(minutes % 60) + say("p", "m");
    }
    const reset = dashboardDate(unix * 1000);
    if (showDate) return say(two(reset.getUTCDate()) + "/" + two(reset.getUTCMonth() + 1), reset.getUTCDate() + " " + months[reset.getUTCMonth()]) + " " + hours(reset);
    const day = say(reset.getUTCDay() === 0 ? "CN" : "T" + (reset.getUTCDay() + 1), weekdays.en[reset.getUTCDay()].slice(0, 3));
    return day + " " + hours(reset);
  }

  function quota(provider, slot, service) {
    const tile = node(provider + "-" + slot);
    const key = slot === "week" ? "week" : "fiveHours";
    const limit = service?.[key];
    const group = service?.quotaGroup;
    const used = limit?.used;
    const remaining = Number.isFinite(used) && used >= 0 ? Math.max(0, 100 - used) : null;
    const known = remaining !== null;
    const unavailable = provider === "antigravity" && !known && service?.quotaWindows?.[key] === false;
    const label = sized(remaining, "%");
    const before = tile.dataset.level;
    let level = unavailable ? "unavailable" : "unknown";
    if (known) level = remaining < 15 ? "critical" : remaining < 30 ? "high" : "";
    if (before !== level) tile.dataset.level = level;
    setText(tile.querySelector(".dash-percent"), label);
    setText(tile.querySelector(".dash-reset"), resetTime(limit?.reset, slot === "week", provider === "antigravity"));
    const bar = tile.querySelector("progress");
    const value = remaining ?? 0;
    const wasKnown = before === "" || before === "high" || before === "critical";
    tile.toggleAttribute("data-animate-quota", known && wasKnown);
    if (bar.value !== value) {
      tile.style.setProperty("--dash-quota-width", value + "%");
      bar.value = value;
    }
    const description = known ? label + say(" còn lại", " left") : unavailable ? say("Hạn mức không áp dụng", "Limit not applicable") : say("Chưa có số liệu", "No data");
    const accessible = group ? description + " · " + group : description;
    if (bar.getAttribute("aria-valuetext") !== accessible) bar.setAttribute("aria-valuetext", accessible);
    if (tile.title !== (group || "")) tile.title = group || "";
  }

  function usage(ai) {
    const ids = ["claude", "codex", "antigravity"];
    let newest = 0;
    for (const id of ids) {
      const service = ai?.[id];
      newest = Math.max(newest, Date.parse(service?.updated) || 0);
      const group = id === "antigravity" ? service?.quotaGroup?.replace(/ Models$/, "") : "";
      const provider = node(id + "-plan").closest?.(".dash-provider");
      if (provider) {
        provider.toggleAttribute("data-usage-stale", !!service?.stale);
        provider.toggleAttribute("data-elsewhere", !!service?.elsewhere);
        provider.setAttribute("aria-label", provider.querySelector("h3").textContent + (service?.stale ? say(" · Dữ liệu cũ", " · Old data") : ""));
      }
      put(id + "-plan", service?.plan || group || dash);
      put(id + "-today", Number.isFinite(service?.today) ? count.format(service.today) : dash);
      put(id + "-session", Number.isFinite(service?.session) ? count.format(service.session) : dash);
      put(id + "-tokens", Number.isFinite(service?.weekTokens) ? count.format(service.weekTokens) : dash);
      const requests = service?.requests;
      put(id + "-requests", Number.isFinite(requests) ? (requests >= 10000 ? count : say(fullCount.vi, fullCount.en)).format(requests) : dash);
      quota(id, "short", service);
      quota(id, "week", service);
    }
    put("ai-updated", newest ? hours(dashboardDate(newest)) : dash);
  }

  function gauge(id, value, unit, detail) {
    put(id, sized(value, unit));
    put(id + "-detail", detail);
    const arc = node(id + "-arc");
    arc.toggleAttribute("hidden", !Number.isFinite(value) || value <= 0);
    arc.setAttribute("stroke-dasharray", Math.min(value || 0, 100) + " 100");
  }

  function capacity(id, space, unit) {
    put(id + "-volume", range(space, unit, 2 ** 30));
    node(id + "-bar").value = ratio(space) ?? 0;
  }

  function network(id, data) {
    for (const direction of ["down", "up"]) {
      put(id + "-" + direction, networkRate(data?.[direction]));
    }
  }

  function networkRate(rate) {
    if (!Number.isFinite(rate) || rate < 0) return dash;
    if (rate >= 1000000) return sized(rate / 1000000, " MB/s", rate >= 100000000 ? 0 : 1);
    if (rate >= 1000) return sized(rate / 1000, " kB/s", rate >= 100000 ? 0 : 1);
    return rate > 0 && rate < 1 ? "<1 B/s" : sized(rate, " B/s");
  }

  function host(identity, fallbackName, online, hostSampleAge) {
    const age = Number.isFinite(hostSampleAge) ? hostSampleAge : Date.now() - Date.parse(identity?.updated);
    const data = online && age >= 0 && age < 15000 ? identity : null;
    put("host-name", [identity?.name || !display.private && fallbackName, identity?.os].filter(Boolean).join(" · ") || dash);
    put("host-status", online ? say("Trực tuyến", "Online") : say("Mất kết nối", "Disconnected"));
    node("host-dot").dataset.status = online ? "ok" : "down";
    gauge("cpu", data?.cpu, "%", sized(data?.cpuClockGHz, " GHz", 1));
    gauge("ram", ratio(data?.memory), "%", range(data?.memory, "G", 2 ** 30));
    gauge("gpu", data?.gpu, "%", range(data?.gpuMemory, "G", 2 ** 30));
    const heatSource = data?.temperatureSource === "gpu" ? "GPU" : Number.isFinite(data?.temperature) ? "CPU pkg" : say("Chưa có số liệu", "No data");
    gauge("heat", data?.temperature, "°", heatSource);
    put("heat", degrees(data?.temperature));
    const drive = identity?.diskName;
    const driveLabel = drive === "all" ? say("Tất cả ổ", "All drives") : say("Ổ ", "Drive ") + (/^[A-Z]:$/.test(drive) ? drive : "C:");
    put("drive-name", driveLabel);
    const driveBar = node("drive-bar");
    if (driveBar.getAttribute("aria-label") !== driveLabel) driveBar.setAttribute("aria-label", driveLabel);
    capacity("drive", data?.disk, "G");
    network("host", data);
    const uptime = data?.uptimeSeconds;
    put("host-uptime", Number.isFinite(uptime) ? Math.floor(uptime / 86400) + "d " + two(Math.floor(uptime / 3600) % 24) + "h" : dash);
    put("fan-label", data?.fanSource === "gpu" ? say("Quạt GPU", "GPU fan") : data?.fanSource === "board" ? say("Quạt bo mạch", "Board fan") : say("Quạt", "Fan"));
    put("fan", Number.isFinite(data?.fanRPM) ? sized(data.fanRPM, " rpm") : say("Chưa có RPM", "No RPM"));
  }

  function service(id, name, status, warning = false) {
    const state = status === 0 ? "down" : status === 1 ? warning ? "warning" : "ok" : "";
    const dot = node(id + "-dot");
    dot.dataset.status = state;
    put(id + "-service", name);
    node(id + "-service").parentElement?.setAttribute("aria-label", name +
      (state === "down" ? say(" · ngừng hoạt động", " · down") : state === "warning" ? say(" · cảnh báo", " · warning") : state === "ok" ? say(" · hoạt động", " · running") : say(" · chưa có dữ liệu", " · no data")));
  }

  function vps(data) {
    const configured = Boolean(data);
    const fresh = configured && data.updated && !data.offline;
    const sampled = configured && data.updated;
    put("vps-name", [data?.label || data?.name, data?.os].filter(Boolean).join(" · ") || dash);
    put("vps-status", fresh ? sized(Number.isFinite(data.uptimeSeconds) ? Math.floor(data.uptimeSeconds / 86400) : null, say(" ngày", "d")) :
      sampled ? say("Đã cũ", "Outdated") : data?.offline ? say("Mất kết nối", "Disconnected") : configured ? say("Chờ dữ liệu", "Waiting for data") : say("Chưa cấu hình", "Not set up"));
    node("vps-dot").dataset.status = fresh ? "ok" : sampled ? "warning" : data?.offline ? "down" : "";
    put("vcpus", Number.isFinite(data?.vcpus) ? " · " + data.vcpus + " vCPU" : "");
    put("vps-cpu", sized(data?.cpu, "%"));
    put("vps-load", "load " + (data?.load ?? [null, null, null]).map((x) => sized(x, "", 2)).join(" · "));
    capacity("vps-ram", { used: data?.memoryUsed ?? 0, total: data?.memoryTotal }, " GB");
    capacity("vps-disk", data?.disk, " GiB");
    network("vps", data);
    put("ping", sized(data?.pingMS, "ms"));
    node("ping-label").title = data?.pingSource === "ssh" ? say("Độ trễ TCP từ máy tính tới cổng SSH của VPS", "TCP latency from the computer to the VPS SSH port") : say("Độ trễ do nguồn giám sát VPS báo về", "Latency reported by the VPS monitoring source");
    const history = data?.cpuHistory?.length ? data.cpuHistory : Number.isFinite(data?.cpu) ? [data.cpu] : [];
    const chartY = (percent) => (38 - percent * .36).toFixed(2);
    const points = history.length < 2 ? "" : history.map((p, i) =>
      (i * 170 / (history.length - 1)).toFixed(2) + "," + chartY(p)).join(" ");
    node("cpu-line").setAttribute("points", points);
    node("cpu-area").setAttribute("points", points && points + " 170,40 0,40");
    const point = node("cpu-point");
    point.setAttribute("cy", history.length === 1 ? chartY(history[0]) : "0");
    point.setAttribute("r", history.length === 1 ? "2" : "0");

    const s = fresh ? data.services : null;
    const sslDays = Number.isFinite(s?.sslExpiry) ? Math.floor((s.sslExpiry * 1000 - Date.now()) / 86400000) : null;
    service("nginx", "nginx", s?.nginx);
    service("docker", "docker", s?.docker);
    service("postgres", "postgres", s?.postgres);
    service("redis", "redis", s?.redis, s?.redisPercent >= 80);
    service("ssl", "SSL", sslDays < 0 ? 0 : s?.ssl, sslDays !== null && sslDays <= 14);
  }

  // A card for sources added on the PC. It sits below the main grid, so adding
  // one never moves or covers a widget that was placed there.
  const extras = { ai: node("extra-ai-card") };
  let hiddenExtras = [];

  function extraRow(state, title, detail, meta) {
    const row = document.createElement("li"), dot = document.createElement("span");
    const text = document.createElement("span"), name = document.createElement("strong");
    dot.className = "dash-dot";
    dot.dataset.status = state;
    name.textContent = title;
    text.className = "dash-extra-text";
    text.append(name);
    if (detail) {
      const line = document.createElement("span");
      line.className = "dash-label";
      line.textContent = detail;
      text.append(line);
    }
    row.append(dot, text);
    if (meta) {
      const end = document.createElement("span");
      end.className = "dash-label dash-mono dash-extra-meta";
      end.textContent = meta;
      row.append(end);
    }
    return row;
  }

  function extraStatus(source) {
    if (!source.updated) return source.stale ? say("Chưa đọc được", "Unavailable") : say("Đang đọc…", "Reading…");
    return source.stale ? say("Cũ · ", "Old · ") + hours(dashboardDate(Date.parse(source.updated))) : "";
  }

  function extraUsage(usage) {
    const money = value => "$" + value.toFixed(value >= 100 ? 0 : 2);
    const quota = (name, limit) => Number.isFinite(limit?.remaining) ? name + say(" còn ", " left ") + Math.round(limit.remaining) + "%" : "";
    return [
      quota("5h", usage?.fiveHours), quota(say("Tuần", "Week"), usage?.week),
      Number.isFinite(usage?.spentTodayUSD) ? say("Hôm nay ", "Today ") + money(usage.spentTodayUSD) : "",
      Number.isFinite(usage?.spentWeekUSD) ? say("Tuần này ", "This week ") + money(usage.spentWeekUSD) : "",
      Number.isFinite(usage?.remainingUSD) ? say("Còn ", "Left ") + money(usage.remainingUSD) +
        (Number.isFinite(usage.limitUSD) ? " / " + money(usage.limitUSD) : "") : "",
      Number.isFinite(usage?.todayTokens) ? count.format(usage.todayTokens) + say(" token hôm nay", " tokens today") :
        Number.isFinite(usage?.weekTokens) ? count.format(usage.weekTokens) + say(" token tuần này", " tokens this week") : "",
      Number.isFinite(usage?.requestsToday) ? count.format(usage.requestsToday) + say(" yêu cầu", " requests") : "",
    ].filter(Boolean).join(" · ");
  }

  let extraSignature = "";
  function renderExtras(data) {
    const services = Array.isArray(data?.extraAI) ? data.extraAI : [];
    const show = { ai: services.length > 0 && !hiddenExtras.includes("ai") };
    const signature = JSON.stringify([show, services, page.lang, timeZone, clockOffset, display.hour12]);
    if (signature === extraSignature) return;
    extraSignature = signature;
    for (const [key, card] of Object.entries(extras)) card.hidden = !show[key];
    const any = Object.values(show).some(Boolean);
    node("extras").hidden = !any;
    page.toggleAttribute("data-extras", any);
    if (show.ai) {
      node("extra-ai-list").replaceChildren(...services.map(service => extraRow(
        service.stale ? "warning" : service.updated ? "ok" : "", service.name + (service.usage?.plan ? " · " + service.usage.plan : ""),
        extraUsage(service.usage) || say("Chưa có số liệu", "No data"), extraStatus(service))));
    }
  }

  let servers = [];
  let selectedVPS = "";
  let vpsIndex = 0;
  let slide;

  function renderVPSDeck(list) {
    servers = list;
    if (list.length) {
      const previous = list.findIndex(item => item.id === selectedVPS);
      vpsIndex = previous < 0 ? Math.min(vpsIndex, list.length - 1) : previous;
      selectedVPS = list[vpsIndex].id;
    }
    node("vps-nav").hidden = list.length < 2;
    if (list.length > 1) {
      vpsStack.dataset.layers = String(Math.min(3, list.length));
      put("vps-index", (vpsIndex + 1) + "/" + list.length);
    } else {
      delete vpsStack.dataset.layers;
      put("vps-announcement", "");
    }
    vps(list[vpsIndex]);
  }

  // The place of the VPS card shows market prices while no VPS has data, unless
  // the layout says otherwise. The prices must have arrived first.
  const marketCard = node("market-card");
  let slotChoice = "", marketOffered = false, vpsFailed = true;
  function showSlot() {
    const wanted = marketOffered && (slotChoice === "market" || slotChoice !== "vps" && vpsFailed);
    prices?.want(wanted && active && !page.hidden, slotChoice !== "market" && servers.length ? say("VPS mất kết nối", "VPS disconnected") : "");
    const show = wanted && Boolean(prices) && (slotChoice === "market" || prices.has());
    vpsCard.hidden = show;
    marketCard.hidden = !show;
    if (show) delete vpsStack.dataset.layers;
    else if (servers.length > 1) vpsStack.dataset.layers = String(Math.min(3, servers.length));
  }

  function moveVPS(step) {
    if (!active || vpsCard.hidden || servers.length < 2) return;
    vpsIndex = (vpsIndex + step + servers.length) % servers.length;
    const next = servers[vpsIndex];
    selectedVPS = next.id;
    renderVPSDeck(servers);
    put("vps-announcement", (next.label || next.name || "VPS") + " · " + (vpsIndex + 1) + "/" + servers.length);
    slide?.cancel();
    if (!window.matchMedia?.("(prefers-reduced-motion: reduce)")?.matches) {
      slide = vpsCard.animate?.([
        { transform: "translateY(" + (step * 16) + "px) scale(.985)", opacity: .72 },
        { transform: "translateY(0) scale(1)", opacity: 1 },
      ], { duration: 200, easing: "ease-out" });
    }
  }

  node("vps-prev").addEventListener("click", () => moveVPS(-1));
  node("vps-next").addEventListener("click", () => moveVPS(1));
  node("vps-nav").addEventListener("keydown", event => {
    if (!["ArrowUp","ArrowDown"].includes(event.key)) return;
    event.preventDefault();
    moveVPS(event.key === "ArrowUp" ? -1 : 1);
  });

  let vpsTouch;
  vpsStack.addEventListener("touchstart", event => {
    vpsTouch = undefined;
    if (!active || vpsCard.hidden || servers.length < 2 || event.touches.length !== 1) return;
    const {identifier, clientX, clientY} = event.touches[0];
    vpsTouch = {identifier, clientX, clientY};
  }, {passive:true});
  vpsStack.addEventListener("touchmove", event => {
    if (!vpsTouch) return;
    const touch = event.touches[0];
    if (event.touches.length !== 1 || touch.identifier !== vpsTouch.identifier) {
      vpsTouch = undefined;
      return;
    }
    const x = Math.abs(touch.clientX - vpsTouch.clientX);
    const y = Math.abs(touch.clientY - vpsTouch.clientY);
    if (!vpsTouch.claimed && x > 20 && x > y) {
      vpsTouch = undefined;
      return;
    }
    if (event.cancelable && (vpsTouch.claimed || y >= 12 && y >= x * 1.5)) {
      event.preventDefault();
      vpsTouch.claimed = true;
    }
  }, {passive:false});
  vpsStack.addEventListener("touchcancel", () => { vpsTouch = undefined; }, {passive:true});
  vpsStack.addEventListener("touchend", event => {
    const start = vpsTouch;
    vpsTouch = undefined;
    const touch = event.changedTouches[0];
    if (!start || !active || servers.length < 2 || event.touches.length || touch?.identifier !== start.identifier) return;
    if (!start.claimed && !event.cancelable) return;
    const y = touch.clientY - start.clientY;
    const x = touch.clientX - start.clientX;
    if (Math.abs(y) < 42 || Math.abs(y) < Math.abs(x) * 1.5) return;
    if (event.cancelable) event.preventDefault();
    moveVPS(y < 0 ? 1 : -1);
  }, {passive:false});

  const slots = [
    [".dash-clock", 0, 0, 3, 2], [".dash-weather", 0, 2, 3, 1],
    [".dash-pomodoro", 0, 3, 3, 1], [".dash-ai", 3, 0, 4, 4],
    [".dash-computer", 7, 0, 5, 2], ["#db-vps-stack", 7, 2, 5, 2],
  ];
  const widgetNodes = slots.map(([selector]) => page.querySelector(selector));
  let version;
  let preferredVPS;
  let previewLayout;
  function applyLayout(draft) {
    const items = draft?.widgets ?? [];
    let custom = false;
    for (const [i, [, x, y, w, h]] of slots.entries()) {
      const item = items[i];
      const widget = widgetNodes[i];
      widget.hidden = !!item?.hidden;
      if (item) {
        const moved = item.x !== x || item.y !== y || item.w !== w || item.h !== h;
        custom ||= moved || Boolean(item.hidden);
        widget.style.setProperty("--layout-area", (item.y + 1) + " / " + (item.x + 1) + " / span " + item.h + " / span " + item.w);
        widget.style.setProperty("--layout-order", String(item.y * 12 + item.x + 1));
      } else {
        widget.style.removeProperty("--layout-area");
        widget.style.removeProperty("--layout-order");
      }
    }
    page.toggleAttribute("data-custom-layout", custom);
    node("layout-mode").hidden = !widgetNodes[4].hidden;
    page.querySelector(".dash-left").hidden = widgetNodes.slice(0, 3).every(widget => widget.hidden);
    page.querySelector(".dash-right").hidden = widgetNodes.slice(4).every(widget => widget.hidden);
    for (const [i, id] of ["claude", "codex", "antigravity"].entries()) {
      const provider = page.querySelectorAll(".dash-ai .dash-provider")[i];
      provider.hidden = Boolean(draft?.hideAI?.includes(id));
      const note = provider.querySelector(".dash-elsewhere");
      if (note) note.hidden = ["session", "tokens", "requests"].every(key => draft?.hideStats?.includes(key));
      for (const key of ["short", "week", "today", "session", "tokens", "requests"]) {
        const metric = node(id + "-" + key);
        const container = key === "short" || key === "week" ? metric : metric.parentElement;
        container.hidden = Boolean(draft?.hideStats?.includes(key));
      }
    }
    hiddenExtras = draft?.hideExtra ?? [];
    const minutes = draft?.minutes || 25;
    focusTime = minutes * 60000;
    if (!timer.ends && (timer.remaining === timer.duration || preview)) {
      timer.duration = focusTime;
      timer.remaining = focusTime;
    }
    slotChoice = draft?.slot || "";
    const nextVPS = draft?.vps || "";
    if (nextVPS !== preferredVPS) {
      selectedVPS = nextVPS;
      vpsIndex = 0;
      preferredVPS = nextVPS;
    }
  }

  let computer = "", lastAI, lastExtras, repaint = () => {};
  function render(data, online, keepUsage = false, retainLayout = false) {
    repaint = () => render(data, online, keepUsage, true);
    const nextVersion = data?.layout;
    if (!preview && !keepUsage && !retainLayout && version !== nextVersion?.revision) {
      version = nextVersion?.revision;
      applyLayout(nextVersion?.draft);
    }
    if (data || !keepUsage && !retainLayout) setDashboardLocation(data?.location, data?.display ?? {});
    host(data?.host, computer, online, data?.hostSampleAgeMs);
    weather(data?.weather);
    if (!keepUsage) lastAI = data?.ai;
    usage(lastAI);
    // A brief network failure keeps the last cards, like the AI limits above.
    if (!keepUsage) lastExtras = data;
    renderExtras(lastExtras);
    const incoming = Array.isArray(data?.vpsList) && data.vpsList.length ? data.vpsList : data?.vps ?
      [{ id: "primary", ...data.vps }] : [];
    // A brief network failure can keep the existing cards with a stale status.
    // An explicit session/permission failure clears them.
    renderVPSDeck(keepUsage ? servers.map(server => ({ ...server, offline: true })) : incoming);
    // Losing the PC says nothing about the VPS, so the card stays what it is.
    if (!keepUsage && !(retainLayout && !data)) {
      marketOffered = data?.market === true;
      vpsFailed = incoming.every(server => server.offline);
    }
    showSlot();
  }

  async function poll() {
    if (!active || document.hidden || controller) return;
    const check = new AbortController();
    controller = check;
    node("refresh").disabled = true;
    lastPoll = Date.now();
    try {
      const result = await request("/api/dashboard", undefined, check);
      if (controller !== check) return;
      if (result.status === 200) {
        showAppearance?.(result.data?.style);
        render(result.data, true);
        snapshot?.(result.data);
        const layout = result.data?.layout;
        if (layout?.revision && !layout.received && acknowledgingRevision !== layout.revision) {
          const revision = layout.revision;
          acknowledgingRevision = revision;
          void request("/api/dashboard/layout-receipt", { revision }).catch(() => {}).finally(() => {
            if (acknowledgingRevision === revision) acknowledgingRevision = undefined;
          });
        }
      } else if ([401, 403, 404].includes(result.status)) {
        render(null, false);
        void recheckSession();
      }
    } catch {
      if (controller === check) render(null, false, true);
    } finally {
      if (controller === check) {
        controller = null;
        node("refresh").disabled = false;
      }
    }
  }

  function setBackground(light) {
    if (active) root.dataset.dashboardBackground = light ? "light" : "dark";
    else delete root.dataset.dashboardBackground;
    background.setAttribute("aria-pressed", String(light));
    recolor();
  }

  // The browser bar uses the background color of the current style sheet.
  function recolor() {
    const name = active && root.dataset.dashboardBackground === "light" ? "--c-backdrop" : "--c-bg";
    theme?.setAttribute("content", getComputedStyle(root).getPropertyValue(name).trim() || "#07090c");
  }

  const labels = [...page.querySelectorAll("[data-en]")].map(element => [element, element.textContent, element.dataset.en]);
  const names = [page, ...page.querySelectorAll("[data-en-label]")].flatMap(element =>
    ["aria-label", "title"].filter(name => element.getAttribute(name)).map(name => [element, name, element.getAttribute(name), element.dataset.enLabel]));
  function translate() {
    page.lang = say("vi", "en");
    for (const [element, vi, en] of labels) setText(element, say(vi, en));
    for (const [element, name, vi, en] of names) element.setAttribute(name, say(vi, en));
    setDashboardLocation(weatherLocation);
    pomodoro(Date.now());
    repaint();
  }
  language?.onChange(translate);
  translate();

  if (!preview) node("refresh").addEventListener("click", poll);
  document.addEventListener("pointerdown", event => {
    if (event.isPrimary) pressedBackground = event.target === background;
  });
  background.addEventListener("click", event => {
    // Safari can move a click from a widget's edge to the nearest button.
    if (active && (event.detail === 0 || pressedBackground)) setBackground(root.dataset.dashboardBackground !== "light");
  });
  document.addEventListener("visibilitychange", () => {
    if (active && !document.hidden) tick();
  });

  function tick() {
    if (!active || document.hidden) return;
    const now = Date.now();
    clock(now);
    pomodoro(now);
    if (!preview && now - lastPoll >= 2000) void poll();
  }

  let ticker = null;
  let lightBackground = false;
  return {
    recolor,
    showSlot,
    // The calendar page shares this clock and its units.
    clock: {
      date: dashboardDate, hours, degrees, active: () => active, display: () => display,
      zone: () => clockOffset ?? (localClock ? timeZone : ""),
      vietnam: () => clockOffset !== undefined ? clockOffset === 420 : !localClock || /^Asia\/(Ho_Chi_Minh|Saigon)$/.test(timeZone),
    },
    preview(data, draft) {
      if (!preview) return;
      if (draft !== previewLayout) {
        applyLayout(draft);
        previewLayout = draft;
      }
      render(data, true);
    },
    // away means that another page covers the board, which keeps reading.
    update(visible, name, away = false) {
      computer = name || "";
      page.hidden = !visible || away;
      if (active === visible) return showSlot();
      if (active) lightBackground = root.dataset.dashboardBackground === "light";
      active = visible;
      pressedBackground = false;
      root.dataset.phoneDashboard = String(visible);
      setBackground(visible && lightBackground);
      if (visible) {
        lastPoll = 0;
        render(null, true, false, true);
        window.scrollTo?.(0, 0);
        tick();
        ticker = setInterval(tick, 250);
      } else {
        controller?.abort();
        controller = null;
        clearInterval(ticker);
        node("refresh").disabled = false;
        render(null, false, false, true);
      }
    },
  };
}
