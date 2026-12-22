"use strict";

const phonePresentationWords = {
  phoneDisplayTitle: ["Toàn màn hình và thanh địa chỉ", "Fullscreen and address bar"],
  phoneFullscreenOpen: ["Toàn màn hình", "Enter fullscreen"],
  phoneFullscreenTip: [
    "Xoay ngang rồi chạm Toàn màn hình nếu trình duyệt yêu cầu. Xoay dọc để hiện lại thanh địa chỉ.",
    "Turn the phone sideways and tap Enter fullscreen if the browser requires it. Turn it upright to show the address bar again.",
  ],
  phoneFullscreenSafari: [
    "Trong Safari, mở menu trang và chọn Ẩn thanh công cụ nếu có. Để mở StatHop luôn ẩn thanh địa chỉ, chọn Chia sẻ → Thêm vào MH chính, bật Mở dưới dạng ứng dụng web nếu xuất hiện, rồi mở StatHop từ biểu tượng vừa thêm.",
    "In Safari, open the page menu and choose Hide Toolbar if offered. To open StatHop without the address bar every time, choose Share → Add to Home Screen, turn on Open as Web App if shown, then open the new StatHop icon.",
  ],
  phoneFullscreenUnavailable: [
    "Trình duyệt này chưa bật toàn màn hình cho StatHop. Mở menu trình duyệt và chọn Cài đặt ứng dụng hoặc Thêm vào màn hình chính nếu có.",
    "Fullscreen is unavailable in this browser. Open the browser menu and choose Install app or Add to Home Screen if offered.",
  ],
  phoneFullscreenApp: [
    "Bạn đang mở StatHop từ màn hình chính. Xoay dọc để lấy địa chỉ mở trong trình duyệt.",
    "StatHop is open from the Home Screen. Turn the phone upright to get the address for opening in a browser.",
  ],
  phoneBrowserHelp: [
    "Sao chép địa chỉ rồi mở trong Safari hoặc Chrome để dùng thanh địa chỉ.",
    "Copy the address and open it in Safari or Chrome to use the address bar.",
  ],
  appPairLabel: ["Liên kết ghép đôi", "Pairing link"],
  appPairHelp: [
    "Ứng dụng màn hình chính cần ghép đôi một lần riêng với Safari. Tạo QR mới trên PC, dùng Camera sao chép liên kết (đừng mở), rồi dán ngay tại đây.",
    "Pair the Home Screen app once, separately from Safari. Create a new QR code on the PC, copy its link with Camera without opening it, then paste it here.",
  ],
  appPairCurrent: ["Địa chỉ biểu tượng đang mở:", "Address opened by this icon:"],
  appPairDifferentAddress: [
    "Liên kết ghép đôi có địa chỉ khác với biểu tượng này. Mở mã QR mới bằng Safari từ máy tính của bạn, thêm lại biểu tượng từ địa chỉ mới, rồi dùng một mã QR mới nữa để ghép trong app.",
    "The pairing link uses a different address from this icon. Scan your computer’s current QR in Safari and add a new icon from that address. Then generate another QR to pair in the app.",
  ],
  appPairNetwork: [
    "Chưa kết nối được. Kiểm tra PC còn mở, hai thiết bị cùng Wi-Fi, rồi bấm Kết nối để thử lại liên kết này.",
    "Could not connect. Check that the PC is awake and both devices are on the same Wi-Fi, then tap Connect to retry this link.",
  ],
  appPairExpired: [
    "Liên kết đã dùng hoặc hết hạn. Tạo QR mới trên PC, sao chép liên kết mà không mở, rồi dán lại tại đây.",
    "The link was used or expired. Generate a fresh QR on the PC, copy its link without opening it, then paste it here.",
  ],
  appPairConnect: ["Kết nối", "Connect"],
  appPairInvalid: [
    "Dán đầy đủ liên kết ghép đôi của máy tính đang mở StatHop trên điện thoại này.",
    "Paste the full pairing link for the StatHop computer open on this phone.",
  ],
};

function phoneOrientation() {
  const viewport = window.matchMedia?.("(orientation: landscape)");
  const phone = /Android|iPhone|iPad|iPod/i.test(navigator.userAgent) ||
    (navigator.platform === "MacIntel" && navigator.maxTouchPoints > 1);
  const display = window.screen?.orientation;
  return {
    landscape() {
      // A software keyboard can make a portrait viewport wider than it is tall.
      if (phone && display?.type) return display.type.startsWith("landscape");
      if (typeof window.orientation === "number") return Math.abs(window.orientation) === 90;
      return viewport?.matches === true;
    },
    onChange(listener) {
      viewport?.addEventListener?.("change", listener);
      display?.addEventListener?.("change", listener);
      window.addEventListener("orientationchange", listener);
      window.addEventListener("resize", listener);
    },
  };
}

function phonePresentation({ language, appleMobile, copyAddress, orientation }) {
  const root = document.documentElement;
  const button = document.querySelector("#phone-fullscreen-open");
  const guide = document.querySelector("#phone-display-settings");
  const tip = document.querySelector("#phone-fullscreen-tip");
  const settingsAction = document.querySelector("#phone-fullscreen-settings-action");
  const browserAddress = document.querySelector("#phone-browser-address");
  const { landscape } = orientation;
  const homeScreen = window.matchMedia?.("(display-mode: standalone)");
  const mobile = appleMobile || /Android/i.test(navigator.userAgent) ||
    Boolean(window.matchMedia?.("(pointer: coarse)")?.matches);
  const inApp = () => navigator.standalone === true || homeScreen?.matches === true;

  let ready = false;
  let dashboardVisible = false;
  let requesting = false;
  let rejected = false;
  let wasLandscape = landscape();
  const canFullscreen = () => document.fullscreenEnabled === true && typeof root.requestFullscreen === "function";
  const canOffer = () => mobile && ready && landscape() && !inApp() && !document.fullscreenElement &&
    root.dataset.trackpadExpanded !== "true";

  function render() {
    guide.hidden = !mobile;
    browserAddress.hidden = !inApp() || landscape();
    const showFullscreen = canOffer() && canFullscreen() && !rejected;
    button.hidden = !showFullscreen || !dashboardVisible;
    button.disabled = requesting;
    settingsAction.hidden = !showFullscreen;
    settingsAction.disabled = requesting;
    button.textContent = language.text("phoneFullscreenOpen");
    const hint = inApp() ? "phoneFullscreenApp" : canFullscreen() && !rejected ? "phoneFullscreenTip" :
      appleMobile ? "phoneFullscreenSafari" : "phoneFullscreenUnavailable";
    tip.textContent = language.text(hint);
  }

  function syncFullscreen() {
    // The trackpad has its own fullscreen element and exit behavior.
    if (!landscape() && document.fullscreenElement === root) {
      document.exitFullscreen?.().catch(() => {});
    }
    render();
  }

  async function enter() {
    if (!canOffer() || !canFullscreen() || requesting || rejected) return;
    requesting = true;
    try {
      await root.requestFullscreen({ navigationUI: "hide" });
      rejected = false;
    } catch {
      rejected = true;
    } finally {
      requesting = false;
      syncFullscreen();
    }
  }

  function rotate() {
    const now = landscape();
    if (now && !wasLandscape) {
      rejected = false;
      if (navigator.userActivation?.isActive && canOffer() && canFullscreen()) void enter();
    }
    wasLandscape = now;
    syncFullscreen();
  }

  button.addEventListener("click", enter);
  settingsAction.addEventListener("click", enter);
  const address = document.querySelector("#phone-address");
  address.value = location.origin ? location.origin + "/" : "";
  const status = document.querySelector("#phone-address-status");
  let copyStatus = "";
  document.querySelector("#phone-address-copy").addEventListener("click", async () => {
    if (browserAddress.hidden) return;
    copyStatus = await copyAddress(address) ? "shareCopied" : "shareSelect";
    status.textContent = language.text(copyStatus);
  });
  orientation.onChange(rotate);
  homeScreen?.addEventListener?.("change", render);
  document.addEventListener("fullscreenchange", syncFullscreen);
  language.onChange(() => { status.textContent = language.text(copyStatus); render(); });
  render();
  return {
    inApp,
    update(connected, dashboard) {
      ready = connected;
      dashboardVisible = dashboard;
      render();
    },
  };
}
