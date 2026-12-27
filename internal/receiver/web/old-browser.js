// Runs first and explains why StatHop does not work in an old browser, such as
// Safari on an iPhone 6. Write it in the JavaScript of 2009: a browser that
// cannot read the other scripts must be able to read this one.
(function () {
  "use strict";
  var current = "replaceChildren" in document.documentElement;
  if (current && window.HTMLDialogElement && Array.prototype.at) return;

  var agent = navigator.userAgent;
  var apple = /(iPhone|iPad|iPod).* OS (\d+)_(\d+)/.exec(agent);
  var android = /Android/.test(agent);
  var saved = null;
  try { saved = localStorage.getItem("stathop-language") || localStorage.getItem("syncvoice-language"); } catch (error) { saved = null; }
  var vietnamese = (saved || navigator.language || "").toLowerCase().indexOf("vi") === 0;
  function text(vi, en) { return vietnamese ? vi : en; }

  var lines = [];
  if (apple) {
    var device = apple[1], version = apple[2] + "." + apple[3];
    lines.push(text(device + " này đang dùng iOS " + version + ". StatHop cần iOS 15.4 trở lên.",
      "This " + device + " has iOS " + version + ". StatHop needs iOS 15.4 or later."));
    lines.push(text("Hãy vào Cài đặt → Cài đặt chung → Cập nhật phần mềm.", "Go to Settings → General → Software Update."));
    if (Number(apple[2]) < 13) {
      lines.push(device === "iPad"
        ? text("iPad Air đời đầu, iPad mini 2 và mini 3 không lên được iOS 15. Hãy dùng thiết bị khác.",
          "The first iPad Air, iPad mini 2 and mini 3 cannot get iOS 15. Use another device.")
        : text("iPhone 6, 6 Plus, 5s và cũ hơn không lên được iOS 15. Hãy dùng điện thoại khác.",
          "iPhone 6, 6 Plus, 5s and older cannot get iOS 15. Use another phone."));
    }
  } else if (android) {
    lines.push(text("Trình duyệt này quá cũ. Hãy cập nhật Chrome trong CH Play rồi mở lại StatHop.",
      "This browser is too old. Update Chrome in the Play Store, then open StatHop again."));
  } else {
    lines.push(text("Trình duyệt này quá cũ. Hãy cập nhật rồi mở lại StatHop.",
      "This browser is too old. Update it, then open StatHop again."));
  }

  var notice = document.createElement("div");
  notice.id = "old-browser";
  notice.setAttribute("role", "alert");
  function add(tag, content) {
    var element = document.createElement(tag);
    element.appendChild(document.createTextNode(content));
    notice.appendChild(element);
    return element;
  }
  add("h1", text("StatHop chưa chạy được trên trình duyệt này", "StatHop does not work in this browser"));
  for (var i = 0; i < lines.length; i++) add("p", lines[i]);
  if (current) {
    var open = add("button", text("Vẫn mở, một số phần có thể lỗi", "Open anyway, some parts may fail"));
    open.type = "button";
    open.onclick = function () { notice.parentNode.removeChild(notice); };
  }
  document.body.appendChild(notice);
})();
