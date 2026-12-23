"use strict";

function weatherPlaceLabel(place) {
  return [...new Set([place?.name, place?.admin1, place?.country].filter(Boolean).map(studioText))].join(" · ");
}

function renderWeatherSource(data) {
  const sources = data.Sources;
  const place = sources?.WeatherPlace;
  const zone = place?.timezone || "Asia/Ho_Chi_Minh";
  const offset = new Intl.DateTimeFormat("en", {timeZone:zone,timeZoneName:"shortOffset"})
    .formatToParts(new Date()).find(part => part.type === "timeZoneName")?.value;
  setField("weatherCity", [weatherPlaceLabel(place) || studioText("Hà Nội"), offset].filter(Boolean).join(" · "));
  const when = sources?.WeatherUpdated || data.Snapshot?.weather?.updated;
  setField("weatherTime", when && Number.isFinite(Date.parse(when)) ? studioText("Số liệu lúc ") +
    new Date(when).toLocaleString(studioLocale(), studioHour({dateStyle:"short",timeStyle:"short",timeZone:zone})) : studioText("Chưa có giờ cập nhật"));
}

let weatherRequest = 0, visibleWeatherRequest = 0, weatherSaved = 0, savingWeather = false;

function initWeatherDialog(sources) {
  visibleWeatherRequest = 0;
  savingWeather = false;
  weatherSaved = sources?.WeatherSaved || 0;
  byID("weather-query").value = "";
  byID("weather-results").replaceChildren();
  delete byID("weather-results").dataset.list;
}

function renderWeatherDialog(sources) {
  const result = sources?.WeatherSearch;
  const saved = sources?.WeatherSaved || 0;
  const current = sources?.WeatherPlace;
  if (weatherSaved !== saved) {
    weatherSaved = saved;
    byID("desk-dialog").close();
    return;
  }
  byID("weather-current").textContent = weatherPlaceLabel(current) || studioText("Hà Nội");
  const hasResult = visibleWeatherRequest !== 0 && result?.Request === visibleWeatherRequest;
  const places = hasResult ? result.Places || [] : [];
  const select = byID("weather-results");
  populate(select, places.map(place => ({Code:String(place.id),Label:weatherPlaceLabel(place) + " · " + place.timezone})));
  byID("weather-matches").hidden = !places.length;
  byID("weather-save").disabled = !places.length;
  byID("weather-search-status").textContent = savingWeather && sources?.WeatherNotice ? sources.WeatherNotice :
    !visibleWeatherRequest ? "" : !hasResult || result.Busy ? studioText("Đang tìm khu vực…") :
      result.Failed ? studioText("Không tìm được khu vực. Hãy thử lại.") : places.length ? "" : studioText("Không có kết quả phù hợp.");
}

document.getElementById("weather-search-form").onsubmit = event => {
  event.preventDefault();
  const value = byID("weather-query").value.trim();
  if (Array.from(value).length < 2) {
    byID("weather-search-status").textContent = studioText("Nhập ít nhất 2 ký tự.");
    return;
  }
  visibleWeatherRequest = ++weatherRequest;
  savingWeather = false;
  renderWeatherDialog(desktopData.Sources);
  action("weather-search", visibleWeatherRequest, "", {Value:value});
};
document.getElementById("weather-save").onclick = () => {
  savingWeather = true;
  action("weather-save", Number(byID("weather-results").value));
};
document.getElementById("weather-default").onclick = () => {
  savingWeather = true;
  action("weather-default");
};
