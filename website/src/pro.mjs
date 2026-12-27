// StatHop Pro: the wording of stathop.cc/pro and stathop.cc/vi/pro, and their layout.
// The price also stands in the app and in the mails of the licence server.
const mail = "support@stathop.cc";
// The page to pay, on the licence server.
const pay = "https://pay.stathop.cc/";

export const pro = {
  en: {
    path: "/pro/",
    title: "StatHop Pro: your PC on the phone, from any network",
    description: "Open your PC from 4G or another Wi-Fi, allow AI commands on the phone and switch between computers. 19.9 USD a year for 3 computers, 14 days to try it.",
    nav: [["#features", "Features"], ["#price", "Price"], ["#terms", "Terms"], ["#faq", "Questions"]],
    h1: "Your PC, even when you are not at home",
    lead: "StatHop Pro opens your computer from 4G or another Wi-Fi. It also lets you answer Claude Code and Codex from the phone, and brings all your computers onto one page.",
    price: "19.9 USD",
    per: "for one year",
    points: ["Up to 3 computers, with all your phones", "It does not renew by itself", "Try it for 14 days first, without a card"],
    trial: "Try it for 14 days",
    buy: "Buy Pro",
    buyLink: pay + "?lang=en",
    features: {
      h2: "What Pro adds",
      items: [
        ["Your PC from any network", "Open pc.stathop.cc on the phone, sign in and type the PIN of the computer. The dashboard, trackpad, files and the PC screen then work as they do at home."],
        ["AI approvals on the phone", "When Claude Code, Codex or another tool asks before it runs a command, the question comes to the phone. You allow or refuse it there."],
        ["One phone, several computers", "Change the computer in two taps, and see the state of all of them on one page."],
        ["Stocks and 30 symbols", "Follow stocks from Vietnam and the US beside your coins. Stock prices need a free key of DNSE or Alpaca, which you create yourself."],
      ],
    },
    table: {
      h2: "Free and Pro",
      cols: ["Free", "Pro"],
      feature: "Feature",
      rows: [
        ["Dashboard, calendar and alerts", 1, 1],
        ["Trackpad, files, text and scanner", 1, 1],
        ["PC screen and OBS control in the same Wi-Fi", 1, 1],
        ["Symbols on the Market page", "5 coins", "30, with stocks"],
        ["Everything above from other networks", 0, 1],
        ["AI approvals on the phone", 0, 1],
        ["Several computers on one phone", 0, 1],
      ],
    },
    start: {
      h2: "Try it for 14 days",
      steps: [
        ["Install StatHop", "Download StatHop for Windows 10 or 11 and open it. The free part works at once."],
        ["Enter your email", "Go to <b>Settings</b>, <b>StatHop Pro</b>, enter your email and type the 6-digit code from the mail. No card is needed."],
        ["Open it from outside", "Under <b>Remote control</b>, switch on <b>Use from other networks</b> and choose a PIN. Then open pc.stathop.cc on the phone."],
      ],
    },
    terms: {
      h2: "Before you buy",
      items: [
        ["How to buy", `At <a href="${pay}?lang=en">pay.stathop.cc</a>, enter the email that you want to use for Pro and pay by card. Polar sells StatHop Pro outside Vietnam, takes the payment, and may add the sales tax of your country. In Vietnam you can also scan a QR code and pay by bank transfer. Pro opens by itself when the payment arrives, and the days that are left of your trial are added. If something is wrong, write to <a href="mailto:${mail}">${mail}</a>.`],
        ["No refunds", "We do not give money back after a purchase. That is why you can try everything for 14 days first. Rights that the law of your country gives to buyers stay as they are, and Polar can refund a card payment under its own rules. Pro ends when a payment is refunded."],
        ["When the year ends", "Pro works for 7 more days, then the Pro features stop. The free part, your settings and your linked computers stay. Nothing is charged again."],
        ["Fair use", "From other networks, each computer can move 60 GB a month. In the same Wi-Fi there is no limit."],
      ],
    },
    faq: {
      h2: "Questions about Pro",
      items: [
        ["Can StatHop see my screen or my files?", "No. The phone and the computer encrypt everything between them, and our server only passes it on. It cannot read the screen, files, text or your PIN."],
        ["What do you store about me?", "Your email, your orders and payments, the names and systems of your computers, the names of the phones that signed in, and when they were last used. We never see your card number."],
        ["What happens after the 14 days?", "The Pro features stop on that day and StatHop goes on working for free. Each email and each computer can have one trial."],
        ["Can I use it on a new computer?", "Yes. Sign in there with the same email. If all 3 places are taken, choose the computer that it replaces."],
        ["Does the computer have to be on?", "Yes. It must be on, connected to the Internet, and StatHop must be running. Pro cannot wake a sleeping computer yet."],
        ["Which systems does Pro need?", "Windows 10 or 11 on the computer. On the phone, Safari with iOS 15.4 or later, or a current browser on Android."],
      ],
    },
    home: "StatHop home page",
  },
  vi: {
    path: "/vi/pro/",
    title: "StatHop Pro: mở máy tính trên điện thoại từ mọi mạng",
    description: "Vào máy tính từ 4G hoặc Wi-Fi nơi khác, duyệt lệnh AI trên điện thoại, đổi qua lại nhiều máy. 499.000đ một năm cho 3 máy tính, dùng thử 14 ngày.",
    nav: [["#features", "Tính năng"], ["#price", "Giá"], ["#terms", "Điều kiện"], ["#faq", "Hỏi đáp"]],
    h1: "Dùng máy tính ở nhà, dù bạn đang ở đâu",
    lead: "StatHop Pro mở máy tính của bạn từ 4G hoặc Wi-Fi nơi khác. Bạn còn trả lời được Claude Code và Codex ngay trên điện thoại, và xem mọi máy tính trên một trang.",
    price: "499.000đ",
    per: "cho một năm",
    points: ["Tối đa 3 máy tính, dùng trên mọi điện thoại của bạn", "Không tự động gia hạn", "Dùng thử trước 14 ngày, không cần thẻ"],
    trial: "Dùng thử 14 ngày",
    buy: "Mua Pro",
    buyLink: pay + "?lang=vi",
    features: {
      h2: "Pro có thêm những gì",
      items: [
        ["Vào máy tính từ mọi mạng", "Mở pc.stathop.cc trên điện thoại, đăng nhập rồi nhập mã PIN của máy. Bảng, trackpad, tệp và màn hình máy tính chạy như khi ở nhà."],
        ["Duyệt AI trên điện thoại", "Khi Claude Code, Codex hoặc công cụ khác hỏi trước khi chạy lệnh, câu hỏi hiện trên điện thoại. Bạn cho phép hoặc từ chối ngay tại đó."],
        ["Một điện thoại, nhiều máy tính", "Đổi máy bằng hai lần chạm và xem tình trạng mọi máy trên một trang."],
        ["Chứng khoán và 30 mã", "Theo dõi cổ phiếu Việt Nam và Mỹ bên cạnh coin. Giá cổ phiếu cần khóa miễn phí của DNSE hoặc Alpaca, bạn tự tạo."],
      ],
    },
    table: {
      h2: "Bản miễn phí và bản Pro",
      cols: ["Miễn phí", "Pro"],
      feature: "Tính năng",
      rows: [
        ["Bảng, lịch và cảnh báo", 1, 1],
        ["Trackpad, gửi tệp, gõ chữ và quét giấy tờ", 1, 1],
        ["Xem màn hình và điều khiển OBS khi cùng Wi-Fi", 1, 1],
        ["Số mã trên trang Thị trường", "5 coin", "30 mã, có cổ phiếu"],
        ["Mọi thứ ở trên khi khác mạng", 0, 1],
        ["Duyệt AI trên điện thoại", 0, 1],
        ["Nhiều máy tính trên một điện thoại", 0, 1],
      ],
    },
    start: {
      h2: "Dùng thử 14 ngày",
      steps: [
        ["Cài StatHop", "Tải StatHop cho Windows 10 hoặc 11 rồi mở lên. Phần miễn phí dùng được ngay."],
        ["Nhập email", "Vào <b>Cài đặt</b>, <b>StatHop Pro</b>, nhập email rồi gõ mã 6 số trong thư. Bạn không cần thẻ."],
        ["Mở từ bên ngoài", "Ở <b>Điều khiển từ xa</b>, bật <b>Dùng khi khác mạng</b> và đặt mã PIN. Sau đó mở pc.stathop.cc trên điện thoại."],
      ],
    },
    terms: {
      h2: "Trước khi mua",
      items: [
        ["Cách mua", `Vào <a href="${pay}?lang=vi">pay.stathop.cc</a>, nhập email muốn dùng cho Pro rồi quét mã QR bằng ứng dụng ngân hàng. Tiền vào là Pro tự mở, thường trong vòng một phút, và những ngày dùng thử còn lại được cộng thêm. Ở nước ngoài, bạn trả bằng thẻ qua Polar, giá 19,9 USD, có thể cộng thêm thuế của nước bạn. Có trục trặc thì viết tới <a href="mailto:${mail}">${mail}</a>.`],
        ["Không hoàn tiền", "Chúng tôi không hoàn tiền sau khi mua. Vì vậy bạn được dùng thử đủ mọi tính năng trong 14 ngày trước khi quyết định. Các quyền mà pháp luật dành cho người mua vẫn giữ nguyên, và Polar có thể hoàn tiền thẻ theo quy định riêng của họ. Khoản nào đã hoàn thì phần Pro của khoản đó dừng."],
        ["Khi hết một năm", "Pro chạy thêm 7 ngày rồi các tính năng Pro tắt. Phần miễn phí, cài đặt và máy đã liên kết vẫn còn. Bạn không bị trừ tiền thêm."],
        ["Mức dùng hợp lý", "Khi khác mạng, mỗi máy tính truyền được 60 GB mỗi tháng. Khi cùng Wi-Fi thì không giới hạn."],
      ],
    },
    faq: {
      h2: "Hỏi đáp về Pro",
      items: [
        ["StatHop có xem được màn hình hay tệp của tôi không?", "Không. Điện thoại và máy tính mã hóa mọi thứ gửi cho nhau, máy chủ của chúng tôi chỉ chuyển tiếp. Máy chủ không đọc được màn hình, tệp, chữ bạn gõ hay mã PIN."],
        ["Các bạn lưu gì về tôi?", "Email, đơn hàng và các khoản chuyển tiền cho StatHop, tên và hệ điều hành của máy tính, tên điện thoại đã đăng nhập và thời điểm dùng gần nhất. Chúng tôi không bao giờ thấy số thẻ của bạn."],
        ["Hết 14 ngày thì sao?", "Các tính năng Pro tắt đúng ngày đó, StatHop vẫn chạy miễn phí. Mỗi email và mỗi máy tính được dùng thử một lần."],
        ["Tôi đổi máy tính mới thì sao?", "Bạn đăng nhập trên máy mới bằng cùng email. Nếu đã đủ 3 máy, bạn chọn máy cũ để thay."],
        ["Máy tính có phải bật không?", "Có. Máy phải đang bật, có Internet và StatHop đang chạy. Pro chưa đánh thức được máy đang ngủ."],
        ["Pro cần hệ điều hành nào?", "Máy tính dùng Windows 10 hoặc 11. Điện thoại dùng Safari với iOS 15.4 trở lên, hoặc trình duyệt mới trên Android."],
      ],
    },
    home: "Trang chủ StatHop",
  },
};

// body is the page between the sky-colored header and the footer.
export function body(p, t, { get, block }) {
  const cell = (value) => typeof value === "string" ? `<td class="yes">${value}</td>` : value ? `<td class="yes">${t.platforms.yes}</td>` : `<td class="no">${t.platforms.no}</td>`;
  return `<main>
<section class="wrap section" id="features"><h2 class="head">${p.features.h2}</h2>
<ul class="gains">${p.features.items.map((item) => `<li>${block(item)}</li>`).join("")}</ul></section>
<section class="wrap section" id="compare"><h2 class="head">${p.table.h2}</h2>
<table class="two"><thead><tr><th scope="col">${p.table.feature}</th>${p.table.cols.map((c) => `<th scope="col">${c}</th>`).join("")}</tr></thead>
<tbody>${p.table.rows.map(([name, ...values]) => `<tr><th scope="row">${name}</th>${values.map(cell).join("")}</tr>`).join("")}</tbody></table></section>
<section class="wrap section" id="start"><h2 class="head">${p.start.h2}</h2>
<ol class="steps">${p.start.steps.map((s) => `<li>${block(s)}</li>`).join("")}</ol><div class="after">${get}</div></section>
<section class="field privacy" id="terms"><div class="wrap split"><h2>${p.terms.h2}</h2><ul>${p.terms.items.map((i) => `<li>${block(i)}</li>`).join("")}</ul></div></section>
<section class="wrap section split last" id="faq"><h2>${p.faq.h2}</h2>
<div>${p.faq.items.map(([q, a], i) => `<details${i ? "" : " open"}><summary><span>${q}</span></summary><p>${a}</p></details>`).join("")}</div></section>
</main>`;
}
