"use strict";

// Vietnamese lunar calendar for 1900–2199, after the astronomical method of
// Hồ Ngọc Đức. Months follow the new moon and the sun at UTC+7.
const lunarDate = (() => {
  const RAD = Math.PI / 180, ZONE = 7 / 24, EPOCH = 2415021.076998695, MONTH = 29.530588853;
  const dayNumber = (d, m, y) => Math.round(Date.UTC(y, m - 1, d) / 86400000) + 2440588;
  const moons = new Map(), winters = new Map();

  function newMoon(k) {
    if (moons.has(k)) return moons.get(k);
    const t = k / 1236.85, t2 = t * t, t3 = t2 * t, sin = degrees => Math.sin(degrees * RAD);
    const mean = 2415020.75933 + 29.53058868 * k + 0.0001178 * t2 - 0.000000155 * t3 + 0.00033 * sin(166.56 + 132.87 * t - 0.009173 * t2);
    const sun = 359.2242 + 29.10535608 * k - 0.0000333 * t2 - 0.00000347 * t3;
    const moon = 306.0253 + 385.81691806 * k + 0.0107306 * t2 + 0.00001236 * t3;
    const node = 21.2964 + 390.67050646 * k - 0.0016528 * t2 - 0.00000239 * t3;
    const shift = (0.1734 - 0.000393 * t) * sin(sun) + 0.0021 * sin(2 * sun) - 0.4068 * sin(moon) + 0.0161 * sin(2 * moon) - 0.0004 * sin(3 * moon) +
      0.0104 * sin(2 * node) - 0.0051 * sin(sun + moon) - 0.0074 * sin(sun - moon) + 0.0004 * sin(2 * node + sun) - 0.0004 * sin(2 * node - sun) -
      0.0006 * sin(2 * node + moon) + 0.001 * sin(2 * node - moon) + 0.0005 * sin(2 * moon + sun);
    const delta = -0.000278 + 0.000265 * t + 0.000262 * t2;
    const day = Math.floor(mean + shift - delta + 0.5 + ZONE);
    moons.set(k, day);
    return day;
  }

  // The sun's position in twelve parts. Part 9 starts at the winter solstice.
  function sunPart(day) {
    const t = (day - 0.5 - ZONE - 2451545) / 36525, m = (357.5291 + 35999.0503 * t - 0.0001559 * t * t) * RAD;
    const angle = 280.46645 + 36000.76983 * t + 0.0003032 * t * t + (1.9146 - 0.004817 * t) * Math.sin(m) +
      (0.019993 - 0.000101 * t) * Math.sin(2 * m) + 0.00029 * Math.sin(3 * m);
    return Math.floor((angle % 360 + 360) % 360 / 30);
  }

  // The first day of lunar month 11, which always holds the winter solstice.
  function winterMonth(year) {
    if (!winters.has(year)) {
      const k = Math.floor((dayNumber(31, 12, year) - 2415021) / MONTH), start = newMoon(k);
      winters.set(year, sunPart(start) >= 9 ? newMoon(k - 1) : start);
    }
    return winters.get(year);
  }

  // The leap month is the first one after month 11 in which the sun stays in one part.
  function leapOffset(winter) {
    const k = Math.floor(0.5 + (winter - EPOCH) / MONTH);
    let i = 1, last, part = sunPart(newMoon(k + 1));
    do {
      last = part;
      part = sunPart(newMoon(k + ++i));
    } while (part !== last && i < 14);
    return i - 1;
  }

  return (day, month, year) => {
    const number = dayNumber(day, month, year), k = Math.floor((number - EPOCH) / MONTH);
    const next = newMoon(k + 1), start = next > number ? newMoon(k) : next;
    const winter = winterMonth(year), inNewYear = winter < start;
    const from = inNewYear ? winter : winterMonth(year - 1), to = inNewYear ? winterMonth(year + 1) : winter;
    const offset = Math.floor((start - from) / 29);
    let lunarMonth = offset + 11, leap = false;
    if (to - from > 365) {
      const extra = leapOffset(from);
      if (offset >= extra) lunarMonth--;
      leap = offset === extra;
    }
    if (lunarMonth > 12) lunarMonth -= 12;
    return { day: number - start + 1, month: lunarMonth, year: (inNewYear ? year + 1 : year) - (lunarMonth >= 11 && offset < 4 ? 1 : 0), leap };
  };
})();

const calendarHolidays = {
  // Every year on the same date.
  fixed: { "1-1": ["Tết Dương lịch", "New Year's Day", true], "25-12": ["Giáng sinh", "Christmas Day"] },
  vietnam: {
    "14-2": ["Lễ Tình nhân", "Valentine's Day"], "8-3": ["Quốc tế Phụ nữ", "Women's Day"], "30-4": ["Giải phóng miền Nam", "Reunification Day", true],
    "1-5": ["Quốc tế Lao động", "Labour Day", true], "1-6": ["Quốc tế Thiếu nhi", "Children's Day"], "2-9": ["Quốc khánh", "National Day", true],
    "20-10": ["Phụ nữ Việt Nam", "Vietnamese Women's Day"], "20-11": ["Nhà giáo Việt Nam", "Teachers' Day"],
  },
  lunar: {
    "1-1": ["Mùng 1 Tết", "Lunar New Year", true], "2-1": ["Mùng 2 Tết", "Lunar New Year, day 2"], "3-1": ["Mùng 3 Tết", "Lunar New Year, day 3"],
    "15-1": ["Rằm tháng Giêng", "First Full Moon"], "10-3": ["Giỗ Tổ Hùng Vương", "Hùng Kings' Day", true], "5-5": ["Tết Đoan Ngọ", "Đoan Ngọ"],
    "15-7": ["Vu Lan", "Vu Lan"], "15-8": ["Tết Trung thu", "Mid-Autumn Festival"], "23-12": ["Ông Công Ông Táo", "Kitchen Gods' Day"],
  },
  stems: ["Canh", "Tân", "Nhâm", "Quý", "Giáp", "Ất", "Bính", "Đinh", "Mậu", "Kỷ"],
  branches: ["Thân", "Dậu", "Tuất", "Hợi", "Tý", "Sửu", "Dần", "Mão", "Thìn", "Tỵ", "Ngọ", "Mùi"],
};

// phoneCalendar is the page to the left of the board. The month needs no
// connection. Events, reminders and countdowns come from the PC.
function phoneCalendar({ request, language, clock }) {
  const page = document.querySelector("#phone-calendar");
  const node = id => document.querySelector("#cal-" + id);
  const say = (vi, en) => language.english ? en : vi;
  const two = n => String(n).padStart(2, "0");
  const setText = (element, value) => { if (element.textContent !== value) element.textContent = value; };
  const put = (id, value) => setText(node(id), value);
  const weekdays = {
    vi: ["Chủ nhật", "Thứ Hai", "Thứ Ba", "Thứ Tư", "Thứ Năm", "Thứ Sáu", "Thứ Bảy"],
    en: ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"],
  };
  const months = ["January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"];
  const DAY = 86400000;

  // Days are UTC midnights, so no local clock change can move them.
  const keyOf = date => date.toISOString().slice(0, 10);
  const dateOf = key => new Date(key + "T00:00:00Z");
  const addDays = (key, days) => keyOf(new Date(dateOf(key).getTime() + days * DAY));
  const daysBetween = (from, to) => Math.round((dateOf(to) - dateOf(from)) / DAY);
  const validKey = key => /^\d{4}-\d{2}-\d{2}$/.test(key ?? "") && !Number.isNaN(dateOf(key).getTime());

  let data = null, weather = null;
  let visible = false, ready = false, loading = false, lastLoad = 0;
  let today = keyOf(clock.date(Date.now()));
  let selected = today, shownMonth = today.slice(0, 7), folded = false;
  let sheet = null, busy = false;
  const foldKey = "stathop-calendar-week";
  try { folded = localStorage.getItem(foldKey) === "on"; } catch { /* The month is the default. */ }

  const lunarShown = () => {
    const choice = clock.display().lunar;
    return choice === "on" || choice !== "off" && (!language.english || clock.vietnam());
  };
  const lunarOf = key => {
    const [year, month, day] = key.split("-").map(Number);
    return lunarDate(day, month, year);
  };
  const zodiacYear = year => calendarHolidays.stems[year % 10] + " " + calendarHolidays.branches[year % 12];

  function holidayOf(key) {
    const [year, month, day] = key.split("-").map(Number), solar = day + "-" + month;
    let found = calendarHolidays.fixed[solar];
    if (!found && lunarShown()) {
      const lunar = lunarDate(day, month, year);
      // The last day of the lunar year is the 29th or the 30th.
      found = calendarHolidays.vietnam[solar] || !lunar.leap && calendarHolidays.lunar[lunar.day + "-" + lunar.month] ||
        lunar.month === 12 && lunarOf(addDays(key, 1)).month === 1 && ["Giao thừa", "Lunar New Year's Eve"];
    }
    return found ? { name: say(found[0], found[1]), major: found[2] === true } : null;
  }

  // Events by day, for the clock that the phone shows.
  let byDay = new Map(), byDayFor = "";
  function eventsOn(key) {
    const zone = JSON.stringify([data?.revision, clock.zone()]);
    if (byDayFor !== zone) {
      byDayFor = zone;
      byDay = new Map();
      for (const event of data?.events ?? []) {
        let first, last;
        if (event.day) {
          first = event.day;
          last = addDays(first, Math.min(60, Math.max(1, event.days || 1)) - 1);
        } else {
          const start = Date.parse(event.start), end = Math.max(start, Date.parse(event.end) || start);
          first = keyOf(clock.date(start));
          last = keyOf(clock.date(Math.max(start, end - 1)));
          if (daysBetween(first, last) > 60) last = addDays(first, 60);
        }
        for (let day = first; day <= last; day = addDays(day, 1)) {
          if (!byDay.has(day)) byDay.set(day, []);
          byDay.get(day).push(event);
        }
      }
    }
    return byDay.get(key) ?? [];
  }
  const remindersOn = key => (data?.reminders ?? []).filter(reminder => reminder.date === key);

  const eventTitle = event => event.title || (clock.display().private ? say("Bận", "Busy") : say("Không có tiêu đề", "Untitled"));
  const reminderTitle = reminder => reminder.title || say("Nhắc việc", "Reminder");
  const timeText = text => clock.hours(new Date("2000-01-01T" + text + ":00Z"));
  const startText = event => clock.hours(clock.date(Date.parse(event.start)));
  const hasEnd = event => !event.day && Date.parse(event.end) > Date.parse(event.start);

  function eventRange(event) {
    if (event.day) return say("Cả ngày", "All day");
    if (!hasEnd(event)) return startText(event);
    const start = clock.date(Date.parse(event.start)), end = clock.date(Date.parse(event.end));
    return clock.hours(start) + "–" + clock.hours(end) + (keyOf(start) === keyOf(end) ? "" : " (" + shortDay(keyOf(end)) + ")");
  }

  function shortDay(key) {
    const [, month, day] = key.split("-").map(Number);
    return say(day + "/" + month, day + " " + months[month - 1].slice(0, 3));
  }

  function longDay(key, short = false) {
    const [, month, day] = key.split("-").map(Number);
    const name = key === today ? say("Hôm nay", "Today") : say(weekdays.vi, weekdays.en)[dateOf(key).getUTCDay()];
    return name + ", " + (short ? shortDay(key) : say(day + " tháng " + month, day + " " + months[month - 1]));
  }

  // The day buttons stay in place, so a redraw keeps the focus.
  const cells = Array.from({ length: 42 }, (_, index) => {
    const button = document.createElement("button"), number = document.createElement("span");
    const lunar = document.createElement("span"), marks = document.createElement("span");
    button.type = "button";
    button.className = "cal-cell";
    number.className = "cal-number";
    lunar.className = "cal-lunar";
    marks.className = "cal-marks";
    button.append(number, lunar, marks);
    button.addEventListener("click", () => choose(cells[index].key));
    return { button, number, lunar, marks, key: "", signature: "" };
  });
  node("days").replaceChildren(...cells.map(cell => cell.button));

  function choose(key) {
    selected = key;
    shownMonth = key.slice(0, 7);
    render();
  }

  function step(direction) {
    if (folded && !clock.landscape()) return choose(addDays(selected, 7 * direction));
    const [year, month] = shownMonth.split("-").map(Number);
    shownMonth = keyOf(new Date(Date.UTC(year, month - 1 + direction, 1))).slice(0, 7);
    render();
  }

  function renderMonth() {
    const week = folded && !clock.landscape(), lunarOn = lunarShown();
    const [year, month] = shownMonth.split("-").map(Number);
    put("month", say("Tháng " + month, months[month - 1]));
    put("year", String(year));
    node("today").hidden = selected === today && shownMonth === today.slice(0, 7);
    node("fold").setAttribute("aria-pressed", String(folded));
    node("fold").setAttribute("aria-label", folded ? say("Xem cả tháng", "Show the whole month") : say("Thu gọn còn một tuần", "Show one week"));
    node("prev").setAttribute("aria-label", week ? say("Tuần trước", "Previous week") : say("Tháng trước", "Previous month"));
    node("next-page").setAttribute("aria-label", week ? say("Tuần sau", "Next week") : say("Tháng sau", "Next month"));
    const from = week ? selected : shownMonth + "-01";
    const first = addDays(from, -((dateOf(from).getUTCDay() + 6) % 7));
    const length = new Date(Date.UTC(year, month, 0)).getUTCDate();
    const count = week ? 7 : Math.ceil((daysBetween(first, from) + length) / 7) * 7;
    page.dataset.weeks = String(count / 7);
    for (const [index, cell] of cells.entries()) {
      cell.button.hidden = index >= count;
      if (index >= count) continue;
      const key = addDays(first, index), day = Number(key.slice(8)), outside = !week && !key.startsWith(shownMonth);
      const events = eventsOn(key).length, tasks = remindersOn(key).filter(reminder => !reminder.done).length;
      const holiday = holidayOf(key), lunar = lunarOn ? lunarOf(key) : null, weekday = dateOf(key).getUTCDay();
      const lunarText = !lunar ? "" : lunar.day === 1 ? "1/" + lunar.month + (lunar.leap ? "n" : "") : lunar.day === 15 ? say("Rằm", "15") : String(lunar.day);
      const tone = holiday?.major || weekday === 0 ? "rest" : weekday === 6 ? "saturday" : "";
      const signature = JSON.stringify([key, outside, events > 0, tasks > 0, holiday?.name, lunarText, key === selected, key === today, tone, language.english]);
      cell.key = key;
      if (cell.signature === signature) continue;
      cell.signature = signature;
      setText(cell.number, String(day));
      setText(cell.lunar, lunarText);
      Object.assign(cell.button.dataset, { outside: String(outside), today: String(key === today), tone, moon: String(lunar?.day === 1 || lunar?.day === 15) });
      cell.button.setAttribute("aria-pressed", String(key === selected));
      cell.button.setAttribute("aria-label", [longDay(key), holiday?.name, events && events + say(" sự kiện", events > 1 ? " events" : " event"),
        tasks && tasks + say(" việc cần nhắc", tasks > 1 ? " reminders" : " reminder")].filter(Boolean).join(", "));
      cell.marks.replaceChildren(...[holiday && "holiday", events && "event", tasks && "task"].filter(Boolean).map(kind => {
        const mark = document.createElement("i");
        mark.dataset.kind = kind;
        return mark;
      }));
    }
  }

  function row(kind, title, detail, time, open) {
    const item = document.createElement("li"), body = document.createElement(open ? "button" : "div");
    const text = document.createElement("span"), name = document.createElement("strong"), end = document.createElement("span");
    item.dataset.kind = kind;
    body.className = "cal-row";
    text.className = "cal-text";
    name.textContent = title;
    text.append(name);
    if (detail) {
      const line = document.createElement("span");
      line.textContent = detail;
      text.append(line);
    }
    end.className = "cal-time";
    end.textContent = time;
    if (open) {
      body.type = "button";
      body.addEventListener("click", open);
    }
    if (kind !== "task") {
      const mark = document.createElement("i");
      mark.dataset.kind = kind;
      body.append(mark);
    }
    body.append(text, end);
    item.append(body);
    return item;
  }

  function taskRow(reminder) {
    const item = row("task", reminderTitle(reminder), "", timeText(reminder.time), clock.display().private ? null : () => openForm("reminder", reminder));
    const check = document.createElement("button"), box = document.createElement("span");
    check.type = "button";
    check.className = "cal-check";
    check.setAttribute("role", "checkbox");
    check.setAttribute("aria-checked", String(Boolean(reminder.done)));
    check.setAttribute("aria-label", say("Đã xong: ", "Done: ") + reminderTitle(reminder));
    check.append(box);
    check.addEventListener("click", () => void toggle(reminder));
    item.dataset.done = String(Boolean(reminder.done));
    item.prepend(check);
    return item;
  }

  function dayRows(key, now) {
    const holiday = holidayOf(key), timed = [], whole = [];
    for (const event of eventsOn(key)) {
      const starts = event.day ? key : keyOf(clock.date(Date.parse(event.start)));
      const detail = [event.place, event.meeting].filter(Boolean).join(" · ");
      if (event.day || starts !== key) {
        const until = !event.day && keyOf(clock.date(Date.parse(event.end))) === key ? say("đến ", "until ") + clock.hours(clock.date(Date.parse(event.end))) : say("Cả ngày", "All day");
        whole.push(row("event", eventTitle(event), detail, until, () => openEvent(event)));
        continue;
      }
      const item = row("event", eventTitle(event), detail, startText(event), () => openEvent(event));
      item.dataset.past = String((Date.parse(event.end) || Date.parse(event.start)) <= now);
      timed.push([clock.date(Date.parse(event.start)).toISOString().slice(11, 16), item]);
    }
    for (const reminder of remindersOn(key)) timed.push([reminder.time, taskRow(reminder)]);
    timed.sort(([a], [b]) => a < b ? -1 : a > b ? 1 : 0);
    return [...(holiday ? [row("holiday", holiday.name, "", say("Ngày lễ", "Holiday"))] : []), ...whole, ...timed.map(([, item]) => item)];
  }

  const weatherIcons = {
    sun: ["M12 7a5 5 0 1 0 0 10 5 5 0 0 0 0-10zM12 2v1.5M12 20.5V22M2 12h1.5M20.5 12H22M5 5l1 1M18 18l1 1M5 19l1-1M18 6l1-1", ""],
    part: ["M8 4V2.5M3.5 8.5H2M4.5 5l-1-1M11.5 5l1-1M4.8 10.5a3.6 3.6 0 1 1 6.5-3", "M8.5 20a4 4 0 0 1-.3-8 5.2 5.2 0 0 1 9.9 1.3A3.4 3.4 0 0 1 17.5 20z"],
    cloud: ["", "M8 18a4.3 4.3 0 0 1-.3-8.6 5.6 5.6 0 0 1 10.7 1.4A3.7 3.7 0 0 1 17.8 18z"],
    rain: ["", "M7.5 15a4 4 0 0 1-.3-8 5.2 5.2 0 0 1 9.9 1.3A3.4 3.4 0 0 1 16.5 15zM8 18.5 7 21M12.5 18.5l-1 2.5M17 18.5 16 21"],
  };
  function weatherLook(code) {
    if (!Number.isFinite(code)) return ["part", say("Thời tiết", "Weather")];
    if (code >= 95) return ["rain", say("Dông", "Thunderstorm")];
    if (code >= 85 || code >= 71 && code <= 77) return ["rain", say("Tuyết", "Snow")];
    if (code >= 51) return ["rain", say("Mưa", "Rain")];
    if (code >= 45) return ["cloud", say("Sương mù", "Fog")];
    return code === 0 ? ["sun", say("Trời quang", "Clear")] : code <= 2 ? ["part", say("Có mây", "Partly cloudy")] : ["cloud", say("Nhiều mây", "Overcast")];
  }

  function renderWeather() {
    const forecast = (weather?.days ?? []).find(day => day.day === selected);
    const known = Number.isFinite(forecast?.low) && Number.isFinite(forecast?.high);
    node("weather").hidden = !known;
    if (!known) return;
    const [icon, name] = weatherLook(forecast.code);
    node("weather-sun").setAttribute("d", weatherIcons[icon][0]);
    node("weather-cloud").setAttribute("d", weatherIcons[icon][1]);
    put("weather-range", clock.degrees(forecast.low) + "–" + clock.degrees(forecast.high));
    node("weather").setAttribute("aria-label", name + ", " + clock.degrees(forecast.low) + "–" + clock.degrees(forecast.high));
  }

  function span(minutes) {
    if (minutes < 60) return minutes + say(" phút", " min");
    const rest = minutes % 60;
    return Math.floor(minutes / 60) + say(" giờ", " h") + (rest ? " " + rest + say(" phút", " min") : "");
  }

  let upcoming = null;
  function renderNext(now) {
    upcoming = selected !== today ? null : eventsOn(today).filter(event => !event.day && Math.max(Date.parse(event.end) || 0, Date.parse(event.start) + 1) > now)
      .sort((a, b) => Date.parse(a.start) - Date.parse(b.start))[0] ?? null;
    node("next").hidden = !upcoming;
    if (!upcoming) return;
    const start = Date.parse(upcoming.start);
    put("next-left", start <= now ? say("Đang diễn ra", "Happening now") : say("Còn ", "In ") + span(Math.ceil((start - now) / 60000)));
    put("next-title", eventTitle(upcoming));
    put("next-detail", [eventRange(upcoming), upcoming.meeting || upcoming.place].filter(Boolean).join(" · "));
    node("next-open").hidden = !(upcoming.meeting && data?.canOpen);
  }

  // The nearest public holidays are found once a day.
  let builtIn = [], builtInFor = "";
  function nextHolidays() {
    const signature = today + lunarShown() + language.english;
    if (builtInFor !== signature) {
      builtInFor = signature;
      builtIn = [];
      for (let days = 1; days <= 400 && builtIn.length < 2; days++) {
        const key = addDays(today, days), holiday = holidayOf(key);
        if (!holiday || !holiday.major && lunarShown()) continue;
        const lunar = lunarShown() && lunarOf(key), tet = lunar && lunar.day === 1 && lunar.month === 1;
        builtIn.push({ title: tet ? say("Tết ", "Lunar New Year ") + (language.english ? "" : zodiacYear(lunar.year)) : holiday.name, date: key });
      }
    }
    return builtIn;
  }

  let countdownSignature = "";
  function renderCountdowns() {
    const own = (data?.countdowns ?? []).filter(item => validKey(item.date) && item.date >= today);
    const items = [...own, ...nextHolidays()].sort((a, b) => a.date < b.date ? -1 : a.date > b.date ? 1 : 0);
    const signature = JSON.stringify([items, today, language.english, clock.display().private]);
    if (signature === countdownSignature) return;
    countdownSignature = signature;
    node("countdowns").replaceChildren(...items.map(item => {
      const line = document.createElement("li"), editable = item.id && !clock.display().private;
      const card = document.createElement(editable ? "button" : "div");
      const left = document.createElement("span"), number = document.createElement("b"), unit = document.createElement("span");
      const name = document.createElement("strong"), date = document.createElement("span");
      const days = daysBetween(today, item.date);
      card.className = "cal-countdown";
      left.className = "cal-left";
      number.textContent = days ? String(days) : say("Hôm nay", "Today");
      unit.textContent = days ? say(" ngày nữa", days > 1 ? " days left" : " day left") : "";
      left.append(number, unit);
      name.textContent = item.title.trim() || say("Ngày đã đặt", "Saved date");
      date.className = "cal-when";
      date.textContent = say(weekdays.vi, weekdays.en)[dateOf(item.date).getUTCDay()] + ", " + shortDay(item.date) + say("/", " ") + item.date.slice(0, 4);
      card.append(left, name, date);
      if (editable) {
        card.type = "button";
        card.addEventListener("click", () => openForm("countdown", item));
      }
      line.append(card);
      return line;
    }));
  }

  let daySignature = "";
  function renderDay(now) {
    put("day-title", longDay(selected, clock.landscape()));
    const lunar = lunarShown() ? lunarOf(selected) : null;
    node("day-lunar").hidden = !lunar;
    if (lunar) put("day-lunar", say("Âm lịch ", "Lunar ") + lunar.day + "/" + lunar.month + (lunar.leap ? say(" nhuận", " (leap)") : "") + " " + zodiacYear(lunar.year));
    renderWeather();
    // Rebuild the list only for a visible change, so that a tap or the focus is not lost.
    const signature = JSON.stringify([selected, data?.revision, clock.zone(), clock.display(), language.english,
      eventsOn(selected).map(event => (Date.parse(event.end) || Date.parse(event.start)) <= now), remindersOn(selected)]);
    if (signature !== daySignature) {
      daySignature = signature;
      const rows = dayRows(selected, now);
      node("list").replaceChildren(...rows);
      node("empty").hidden = rows.length > 0 || !data?.linked;
    }
    node("link-note").hidden = !data || data.linked;
    const problem = data?.linked && (data.stale ? data.updated ?
      say("Chưa đọc được lịch mới. Đang hiện bản lúc ", "The calendar could not be read. Showing the copy from ") + clock.hours(clock.date(Date.parse(data.updated))) + "." :
      say("Chưa đọc được lịch. Kiểm tra Nguồn dữ liệu trên máy tính.", "The calendar could not be read. Check Data sources on the computer.") :
      data.partial ? say("Một số sự kiện trong lịch chưa đọc được.", "Some events in the calendar could not be read.") : "");
    node("status").hidden = !problem;
    put("status", problem || "");
  }

  function renderClock(now) {
    const local = clock.date(now);
    put("clock", clock.hours(local));
    const known = Number.isFinite(weather?.temperature);
    node("now").hidden = !known;
    if (known) put("now", clock.degrees(weather.temperature) + " · " + weatherLook(weather.code)[1]);
  }

  function render() {
    if (!visible) return;
    const now = Date.now();
    renderMonth();
    renderNext(now);
    renderDay(now);
    renderCountdowns();
    renderClock(now);
  }

  // Connection to the PC.
  const failures = {
    agenda_full: ["Đã đủ số mục có thể lưu. Hãy xóa bớt mục cũ.", "The list is full. Remove some old items."],
    agenda_item_missing: ["Mục này đã bị xóa trên thiết bị khác.", "This item was removed on another device."],
    agenda_not_saved: ["Máy tính không lưu được. Hãy thử lại.", "The computer could not save it. Try again."],
    control_paused: ["Máy tính đang tạm dừng điều khiển từ xa.", "Remote control is paused on the computer."],
    lan_required: ["Chỉ mở được khi điện thoại cùng mạng với máy tính.", "The phone must be on the same network as the computer."],
    permission_denied: ["Máy tính chưa cấp quyền mở ứng dụng.", "The computer has not allowed opening apps."],
    meeting_unavailable: ["Không mở được cuộc họp này trên máy tính.", "The computer could not open this meeting."],
  };
  const failureText = code => say(...(failures[code] ?? ["Chưa gửi được. Kiểm tra kết nối với máy tính.", "Not sent. Check the connection to the computer."]));

  async function load() {
    if (loading || !ready || document.hidden) return;
    loading = true;
    lastLoad = Date.now();
    try {
      const { status, data: next } = await request("/api/calendar");
      if (ready && status === 200) accept(next);
      else if (status === 404 || status === 403) accept(null);
    } catch { /* The last calendar stays. The next look at the board tries again. */ }
    finally { loading = false; }
  }

  function accept(next) {
    data = next && Array.isArray(next.events) ? next : null;
    render();
  }

  async function change(body) {
    if (busy) return "busy";
    busy = true;
    renderSheet();
    try {
      const { status, data: next } = await request("/api/calendar/changes", body);
      if (status === 200) { accept(next); return ""; }
      return next?.error || "failed";
    } catch {
      return "offline";
    } finally {
      busy = false;
      renderSheet();
    }
  }

  async function toggle(reminder) {
    const done = !reminder.done, before = data;
    if (busy) return;
    // Show the tick at once and take it back if the PC did not save it.
    accept({ ...data, reminders: data.reminders.map(item => item.id === reminder.id ? { ...item, done } : item) });
    const failure = await change({ action: "reminder_done", id: reminder.id, done });
    if (failure) {
      accept(before);
      showNotice(failureText(failure));
    }
  }

  async function openMeeting(event, button) {
    if (!event || button.disabled) return;
    button.disabled = true;
    let failure = "offline";
    try {
      const { status, data: result } = await request("/api/calendar/meeting", { id: event.id });
      failure = status === 200 ? "" : result?.error || "failed";
    } catch { /* The message below covers it. */ }
    showNotice(failure ? failureText(failure) : say("Đã mở cuộc họp trên máy tính.", "The meeting is open on the computer."));
    // One more tap during the start would open a second window.
    setTimeout(() => { button.disabled = false; }, failure ? 0 : 3000);
  }

  // A short message, and the reminders that come due while this page is open.
  let noticeTimer;
  function showNotice(text, title = "", lasting = false) {
    put("notice-title", title);
    node("notice-title").hidden = !title;
    put("notice-text", text);
    node("notice").hidden = false;
    clearTimeout(noticeTimer);
    noticeTimer = setTimeout(() => { node("notice").hidden = true; }, lasting ? 60000 : 5000);
  }
  node("notice").addEventListener("click", () => { node("notice").hidden = true; });

  const told = new Set();
  function tellDue(now) {
    const recent = moment => moment <= now && now - moment < 90000;
    const local = clock.date(now).getTime();
    for (const reminder of data?.reminders ?? []) {
      const id = reminder.id + reminder.date + reminder.time;
      if (reminder.done || told.has(id) || !recent(now - local + Date.parse(reminder.date + "T" + reminder.time + ":00Z"))) continue;
      told.add(id);
      showNotice(say("Nhắc việc lúc ", "Reminder for ") + timeText(reminder.time), reminderTitle(reminder), true);
      navigator.vibrate?.([200, 100, 200]);
    }
    for (const event of data?.events ?? []) {
      const start = Date.parse(event.start), id = event.id + event.lead;
      if (event.day || !event.lead || told.has(id) || start <= now || !recent(start - event.lead * 60000)) continue;
      told.add(id);
      showNotice([startText(event), say("còn ", "in ") + span(Math.ceil((start - now) / 60000)), event.meeting || event.place].filter(Boolean).join(" · "), eventTitle(event), true);
      navigator.vibrate?.([200, 100, 200]);
    }
  }

  // The sheet shows one event, or the form for a reminder or a countdown.
  const dialog = node("sheet"), form = node("form"), titleInput = node("form-title"), dateInput = node("form-date"), timeInput = node("form-time");
  const chips = (host, choices, current, pick) => host.replaceChildren(...choices.map(([value, text]) => {
    const button = document.createElement("button");
    button.type = "button";
    button.textContent = text;
    button.disabled = busy;
    button.setAttribute("aria-pressed", String(value === current));
    button.addEventListener("click", () => pick(value));
    return button;
  }));

  function openEvent(event) {
    sheet = { kind: "event", id: event.id, failure: "" };
    renderSheet();
    dialog.showModal();
  }

  function openForm(kind, item) {
    sheet = { kind, id: item?.id ?? "", failure: "" };
    titleInput.value = item?.title ?? "";
    dateInput.value = item?.date ?? selected;
    timeInput.value = item?.time ?? "09:00";
    renderSheet();
    dialog.showModal();
    // Opening the keyboard for an existing item would hide its other fields.
    if (!item) titleInput.focus();
  }

  function renderSheet() {
    if (!sheet) return;
    const event = sheet.kind === "event" ? (data?.events ?? []).find(item => item.id === sheet.id) : null;
    if (sheet.kind === "event" && !event) return dialog.close();
    node("event").hidden = !event;
    form.hidden = Boolean(event);
    if (event) {
      put("sheet-title", eventTitle(event));
      const key = event.day || keyOf(clock.date(Date.parse(event.start)));
      const last = event.day && event.days > 1 ? addDays(key, event.days - 1) : key;
      put("event-when", longDay(key) + (last === key ? "" : " – " + longDay(last)) + " · " + eventRange(event));
      put("event-where", [event.place, event.meeting].filter(Boolean).join(" · "));
      node("event-where").hidden = !(event.place || event.meeting);
      node("event-open").hidden = !(event.meeting && data.canOpen);
      node("event-lead").hidden = Boolean(event.day);
      const lead = minutes => change({ action: "lead", id: event.id, minutes }).then(report);
      const choices = [0, 5, 10, 30];
      if (!choices.includes(event.lead)) choices.push(event.lead);
      chips(node("leads"), choices.map(minutes => [minutes, minutes ? minutes + say(" phút", " min") : say("Không", "None")]), event.lead, lead);
      node("lead-all").hidden = event.lead === data.lead;
      node("lead-all").disabled = busy;
    } else {
      const countdown = sheet.kind === "countdown";
      put("sheet-title", sheet.id ? countdown ? say("Sửa đếm ngược", "Edit countdown") : say("Sửa nhắc việc", "Edit reminder") : say("Thêm vào lịch", "Add to calendar"));
      node("kinds").hidden = Boolean(sheet.id);
      chips(node("kinds"), [["reminder", say("Nhắc việc", "Reminder")], ["countdown", say("Đếm ngược", "Countdown")]], sheet.kind, kind => {
        sheet.kind = kind;
        renderSheet();
      });
      put("form-title-label", countdown ? say("Tên ngày", "Name") : say("Việc cần nhắc", "What to remember"));
      titleInput.placeholder = countdown ? say("Ví dụ: Sinh nhật mẹ", "For example: Mum's birthday") : say("Ví dụ: Gọi lại cho khách", "For example: Call the client back");
      node("form-times").hidden = countdown;
      chips(node("times"), ["09:00", "14:00", "18:00"].map(time => [time, timeText(time)]), timeInput.value, time => {
        timeInput.value = time;
        renderSheet();
      });
      node("form-delete").hidden = !sheet.id;
      node("form-delete").disabled = node("form-save").disabled = busy;
    }
    put("sheet-problem", sheet.failure);
    node("sheet-problem").hidden = !sheet.failure;
  }

  function report(failure) {
    if (sheet && failure !== "busy") sheet.failure = failure ? failureText(failure) : "";
    renderSheet();
    return !failure;
  }

  form.addEventListener("submit", async event => {
    event.preventDefault();
    if (!sheet || busy) return;
    const title = titleInput.value.trim(), date = dateInput.value, time = timeInput.value.slice(0, 5);
    const countdown = sheet.kind === "countdown";
    if (!title || !validKey(date) || !countdown && !/^\d{2}:\d{2}$/.test(time)) {
      sheet.failure = countdown ? say("Nhập tên và ngày.", "Enter a name and a date.") : say("Nhập việc cần nhắc, ngày và giờ.", "Enter the reminder, a date and a time.");
      renderSheet();
      return;
    }
    if (report(await change({ action: sheet.kind + "_save", id: sheet.id, title, date, ...(countdown ? {} : { time }) }))) {
      dialog.close();
      if (!countdown) choose(date);
    }
  });
  timeInput.addEventListener("change", renderSheet);
  node("form-delete").addEventListener("click", async () => {
    if (sheet && report(await change({ action: sheet.kind + "_delete", id: sheet.id }))) dialog.close();
  });
  node("lead-all").addEventListener("click", () => {
    const event = (data?.events ?? []).find(item => item.id === sheet?.id);
    if (event) void change({ action: "lead", minutes: event.lead }).then(report);
  });
  node("event-open").addEventListener("click", () => {
    const event = (data?.events ?? []).find(item => item.id === sheet?.id);
    dialog.close();
    void openMeeting(event, node("event-open"));
  });
  node("next-open").addEventListener("click", () => openMeeting(upcoming, node("next-open")));
  node("next-info").addEventListener("click", () => { if (upcoming) openEvent(upcoming); });
  node("sheet-close").addEventListener("click", () => dialog.close());
  // A tap on the dark area outside the sheet closes it.
  dialog.addEventListener("click", event => { if (event.target === dialog) dialog.close(); });
  dialog.addEventListener("close", () => { sheet = null; });

  node("add").addEventListener("click", () => openForm("reminder"));
  node("today").addEventListener("click", () => choose(today));
  node("prev").addEventListener("click", () => step(-1));
  node("next-page").addEventListener("click", () => step(1));
  node("fold").addEventListener("click", () => {
    folded = !folded;
    shownMonth = selected.slice(0, 7);
    try { localStorage.setItem(foldKey, folded ? "on" : "off"); } catch { /* The choice lasts for this page. */ }
    render();
  });

  const labels = [...page.querySelectorAll("[data-en]"), ...dialog.querySelectorAll("[data-en]")].map(element => [element, element.textContent, element.dataset.en]);
  const names = [page, ...page.querySelectorAll("[data-en-label]"), ...dialog.querySelectorAll("[data-en-label]")]
    .map(element => [element, element.getAttribute("aria-label"), element.dataset.enLabel]);
  function translate() {
    page.lang = dialog.lang = say("vi", "en");
    for (const [element, vi, en] of labels) setText(element, say(vi, en));
    for (const [element, vi, en] of names) if (en) element.setAttribute("aria-label", say(vi, en));
    node("weekdays").replaceChildren(...[1, 2, 3, 4, 5, 6, 0].map(day => {
      const name = document.createElement("span");
      name.textContent = say(day ? "T" + (day + 1) : "CN", weekdays.en[day].slice(0, 3));
      name.dataset.tone = day === 0 ? "rest" : day === 6 ? "saturday" : "";
      return name;
    }));
    countdownSignature = daySignature = "";
    render();
    renderSheet();
  }
  language.onChange(translate);
  translate();

  setInterval(() => {
    if (!ready || document.hidden) return;
    const now = Date.now(), current = keyOf(clock.date(now));
    if (current !== today) {
      // A phone that stays on the desk follows the day.
      if (selected === today) { selected = current; shownMonth = current.slice(0, 7); }
      today = current;
    }
    tellDue(now);
    render();
    // The board says when something changed. Elsewhere, look once a minute.
    if (now - lastLoad >= 60000 && !clock.active()) void load();
  }, 1000);

  return {
    snapshot(next) {
      weather = next?.weather ?? null;
      if (next?.agenda && next.agenda !== data?.revision) void load();
      render();
    },
    update({ visible: show, ready: usable, paired }) {
      ready = usable;
      if (!paired && data) accept(null);
      if (usable && !data && !lastLoad) void load();
      if (!paired) lastLoad = 0;
      if (visible === show) return;
      visible = show;
      page.hidden = !show;
      if (show) {
        today = keyOf(clock.date(Date.now()));
        choose(today);
      } else if (dialog.open) {
        dialog.close();
      }
    },
    render,
    get busy() { return dialog.open === true; },
  };
}
