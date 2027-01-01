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
    nav: [["#features", "Only in Pro"], ["#all", "All features"], ["#compare", "Compare"], ["#price", "Price"], ["#terms", "Terms"], ["#faq", "Questions"]],
    h1: "Your PC, even when you are not at home",
    lead: "StatHop Pro puts your PC screen, trackpad, files, AI tools, calendar and streams on the phone, at home and away. One app, for up to 3 computers.",
    price: "19.9 USD",
    per: "for one year, about 1.66 USD a month",
    points: ["Every feature, on up to 3 computers and all your phones", "It does not renew by itself", "Try it for 14 days first, without a card"],
    trial: "Try it for 14 days",
    buy: "Buy Pro",
    buyLink: pay + "?lang=en",
    screenAlt: "The screen of the PC on a phone held sideways, with buttons for touch, trackpad, keyboard and zoom",
    shots: "Real screens of StatHop with sample data.",
    only: {
      h2: "Four parts that only Pro has",
      beta: "Experimental",
      items: [
        {
          h3: "Your PC from any network",
          p: "Leave home and keep working on your own PC. The phone opens the same StatHop from 4G, the office or a hotel.",
          list: ["Open pc.stathop.cc and sign in. No port to open on the router", "The PC screen, trackpad, keyboard, files, music and shutdown", "Encrypted from the phone to the PC. Our server cannot read it", "A PIN for each PC, asked once on each phone", "Installs on the home screen of iPhone and Android as StatHop Pro", "60 GB a month for each PC. There is no sound, and games and videos do not look smooth"],
          shots: ["control-wide"],
          alt: ["Trackpad, music and app shortcuts of the PC on a phone held sideways"],
        },
        {
          h3: "Answer AI tools from the phone", tag: 1,
          p: "Claude Code and the others stop to ask before a command. Read it on the phone and answer, without going back to the desk.",
          list: ["Claude Code, Claude Cowork, Codex, OpenCode and Antigravity", "The whole command, or the lines that change in a file", "<b>Allow once</b> or <b>Deny</b>. Risky commands need a long press", "Several sessions at once, each with its own name", "For Cursor, a notice and the PC screen to answer there", "StatHop never allows anything by itself"],
          shots: ["approve", "edit"],
          alt: ["Claude Code asks to run a command, with Deny and Allow once", "Claude Code on a laptop asks to change a file, with the old and the new lines"],
        },
        {
          h3: "One phone for all your computers", tag: 1,
          p: "Link the desktop, the laptop and the PC at the shop once. The phone then moves between them in two taps.",
          list: ["Up to 3 computers with Pro", "CPU, memory and battery of each one on one page", "Lock or mute a computer without going to it", "AI questions of every computer come to the page you are on", "Each computer decides what your phones may do", "Windows, macOS and Linux computers together"],
          shots: ["computers", "switch"],
          alt: ["Two computers with CPU, memory and battery, and Claude Code waiting on the laptop", "List of computers to choose from"],
        },
        {
          h3: "Stocks beside your coins", tag: 1,
          p: "Follow up to 30 symbols on a page of their own, and four of them on the board.",
          list: ["Vietnamese stocks, and the indices VN-Index, VN30 and HNX", "US stocks and funds", "Coins against USDT", "Charts over a day, a week, a month and a year", "When each market opens and closes, with its holidays", "Stock prices need your own key of DNSE or Alpaca. StatHop does not trade and gives no advice"],
          shots: ["market-wide"],
          alt: ["Market page with Vietnamese indices, Vietnamese stocks and US stocks, each with a chart"],
        },
      ],
    },
    all: {
      h2: "And everything else in StatHop",
      p: "Pro includes all of the free version. What runs on the phone also works when you are away from home.",
      shots: ["board", "calendar", "obs", "shutdown"],
      alt: ["Board with the clock, weather, Pomodoro and AI limits", "Calendar with the next meeting, reminders and countdowns", "OBS page during a live stream, with scenes and sounds", "Question before a shutdown, with running scripts and open apps"],
      groups: [
        ["Live board", ["Clock, weather and Pomodoro", "5-hour and weekly limits of Claude, Codex and Antigravity", "Tokens of the session, the day and the week", "Up to 12 more AI sources", "CPU, RAM, GPU, temperature, disk and network of the PC", "Load, ping and services of each VPS"]],
        ["Calendar and reminders", ["Google Calendar, Outlook and iCloud", "Month view and a 7-day forecast", "Reminders and countdowns", "Meet, Zoom and Teams open on the PC with one tap", "A notice before each event", "Vietnamese lunar dates and holidays"]],
        ["The PC screen", ["Tap to click, hold to right-click, drag to scroll", "Zoom with two fingers", "The phone keyboard with Ctrl, Alt, Shift, Win and F1 to F12", "Several monitors", "Less detail by itself on a slow network", "The PC asks first and always shows a Stop button"], 1],
        ["Trackpad and shortcuts", ["Trackpad, also in full screen", "Music, volume and the song that plays", "Your apps in one tap", "Lock, capture the screen and mute", "Every microphone of the PC off at once", "Sleep and shut down"]],
        ["Safe shutdown", ["Scripts that still run, and for how long", "Apps that are open", "Apps that may have unsaved files", "Shut down by itself when the scripts are done", "Cancel on the phone or the PC", "Only lock, and let everything run"]],
        ["OBS Studio", ["Scenes, recording and live streams", "Volume and level of each sound", "Sources of the current scene on and off", "A break scene that also mutes the mic", "Prepare a scene before viewers see it", "A warning on every page when the stream is in trouble"], 1],
        ["Text and paper", ["Type, paste or dictate where the cursor is", "Send to the clipboard or keep it in the inbox", "Paper found, straightened and cropped", "Several pages in one PDF", "Vietnamese and English text recognized", "PDFs that you can search"]],
        ["Files both ways", ["Photos up to 20 MB, documents up to 50 MB", "PDF, Word, Excel, PowerPoint, CSV, TXT and Markdown", "Up to 20 files at a time to the phone", "Into an open file picker on the PC", "History of what was sent and received", "No cable, and no cloud storage in between"]],
        ["Alerts on Windows", ["A disk that fills up", "A hot CPU", "AI limits that run low", "A VPS service that stops", "Your own thresholds and durations", "Quiet hours, with a history"]],
        ["Your own layout", ["Drag, resize and hide widgets", "Layouts for work, evening and weekend", "Preview for several phone sizes", "Background, accent color, number font and corners", "Time zone, 12 or 24 hours, °C or °F", "English and Vietnamese"]],
        ["Rights and safety", ["Rights for each phone", "Phones that may only send and receive files", "A 6-digit code when pairing", "The StatHop window locked while you are away", "All phones removed with one button", "Keys encrypted with your Windows account"]],
        ["Setup and updates", ["Nothing to install on the phone", "Update with one click", "The old version returns if the new one does not start", "Daily backup of the settings", "Settings exported and imported", "Runs in the tray"]],
      ],
    },
    table: {
      h2: "Free and Pro",
      cols: ["Free", "Pro"],
      feature: "Feature",
      rows: [
        ["Live board, AI limits and VPS", 1, 1],
        ["Calendar, reminders and alerts", 1, 1],
        ["Trackpad, music, shortcuts and safe shutdown", 1, 1],
        ["Text, scanner and files both ways", 1, 1],
        ["PC screen in the same Wi-Fi", 1, 1],
        ["OBS control in the same Wi-Fi", 1, 1],
        ["Symbols on the Market page", "5 coins", "30, with stocks and indices"],
        ["Everything on the phone from other networks", 0, 1],
        ["StatHop Pro as an app at pc.stathop.cc", 0, 1],
        ["AI approvals on the phone", 0, 1],
        ["Several computers on one phone", 0, "Up to 3"],
        ["All computers and their AI questions on one page", 0, 1],
      ],
    },
    start: {
      h2: "Try it for 14 days",
      steps: [
        ["Install StatHop", "Download StatHop and open it. The free part works at once. The versions for macOS and Linux are experimental."],
        ["Enter your email", "Go to <b>Settings</b>, <b>StatHop Pro</b>, enter your email and type the 6-digit code from the mail. No card is needed."],
        ["Open it from outside", "Under <b>Remote control</b>, switch on <b>Use from other networks</b> and choose a PIN. Then open pc.stathop.cc on the phone."],
      ],
    },
    terms: {
      h2: "Before you buy",
      items: [
        ["How to buy", `In StatHop, open Settings, StatHop Pro and choose Buy Pro for 1 year. Or go to <a href="${pay}?lang=en">pay.stathop.cc</a> and enter the email that you want to use for Pro. Polar sells StatHop Pro outside Vietnam, takes the payment, and may add the sales tax of your country. In Vietnam you can also scan a QR code and pay by bank transfer. Pro opens by itself when the payment arrives, and the days that are left of your trial are added. If something is wrong, write to <a href="mailto:${mail}">${mail}</a>.`],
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
        ["Which parts are experimental?", "AI approvals, several computers, the PC screen, OBS and the Market page. They work, but we still change them, and some programs behave in their own way. The 14 days show you whether they fit your setup."],
        ["Which systems does Pro need?", "Windows 10 or 11 on the computer. Pro also opens on macOS 13 or later and on Linux, where StatHop is still experimental, so use the trial there first. On the phone, Safari with iOS 15.4 or later, or a current browser on Android."],
      ],
    },
    end: { h2: "Try everything for 14 days", p: "Enter your email in StatHop to start. You need no card, and nothing is charged when the days are over." },
    home: "StatHop home page",
  },
  vi: {
    path: "/vi/pro/",
    title: "StatHop Pro: mở máy tính trên điện thoại từ mọi mạng",
    description: "Vào máy tính từ 4G hoặc Wi-Fi nơi khác, duyệt lệnh AI trên điện thoại, đổi qua lại nhiều máy. 499.000đ một năm cho 3 máy tính, dùng thử 14 ngày.",
    nav: [["#features", "Riêng Pro"], ["#all", "Mọi tính năng"], ["#compare", "So sánh"], ["#price", "Giá"], ["#terms", "Điều kiện"], ["#faq", "Hỏi đáp"]],
    h1: "Dùng máy tính ở nhà, dù bạn đang ở đâu",
    lead: "StatHop Pro đưa màn hình máy tính, trackpad, tệp, công cụ AI, lịch và buổi live lên điện thoại, cả khi ở nhà lẫn khi ra ngoài. Một ứng dụng dùng cho tối đa 3 máy tính.",
    price: "499.000đ",
    per: "cho một năm, chưa tới 42.000đ mỗi tháng",
    points: ["Đủ mọi tính năng, trên tối đa 3 máy tính và mọi điện thoại của bạn", "Không tự động gia hạn", "Dùng thử trước 14 ngày, không cần thẻ"],
    trial: "Dùng thử 14 ngày",
    buy: "Mua Pro",
    buyLink: pay + "?lang=vi",
    screenAlt: "Màn hình máy tính trên điện thoại đặt ngang, có nút chạm, trackpad, bàn phím và phóng to",
    shots: "Màn hình thật của StatHop, dùng dữ liệu mẫu.",
    only: {
      h2: "Bốn phần chỉ có ở Pro",
      beta: "Thử nghiệm",
      items: [
        {
          h3: "Vào máy tính từ mọi mạng",
          p: "Ra khỏi nhà vẫn làm việc trên chính máy tính của bạn. Điện thoại mở đúng StatHop quen thuộc từ 4G, văn phòng hay khách sạn.",
          list: ["Mở pc.stathop.cc rồi đăng nhập, không phải mở cổng trên router", "Màn hình máy tính, trackpad, gõ chữ, tệp, nhạc và tắt máy", "Mã hóa từ điện thoại tới máy tính, máy chủ của chúng tôi không đọc được", "Mỗi máy có mã PIN riêng, mỗi điện thoại chỉ hỏi một lần", "Cài lên màn hình chính của iPhone và Android với tên StatHop Pro", "60 GB mỗi tháng cho mỗi máy. Không có âm thanh, game và video không mượt"],
          shots: ["control-wide"],
          alt: ["Trackpad, nhạc và lối tắt ứng dụng của máy tính trên điện thoại đặt ngang"],
        },
        {
          h3: "Trả lời công cụ AI ngay trên điện thoại", tag: 1,
          p: "Claude Code và các công cụ khác dừng lại hỏi trước khi chạy lệnh. Bạn đọc và trả lời trên điện thoại, không phải quay lại bàn làm việc.",
          list: ["Claude Code, Claude Cowork, Codex, OpenCode và Antigravity", "Hiện toàn bộ câu lệnh, hoặc từng dòng thay đổi trong tệp", "<b>Cho phép một lần</b> hoặc <b>Từ chối</b>. Lệnh nguy hiểm phải nhấn giữ", "Nhiều phiên cùng hỏi, mỗi phiên hiện tên riêng", "Với Cursor, điện thoại báo và mở màn hình máy tính để bạn trả lời", "StatHop không bao giờ tự cho phép"],
          shots: ["approve", "edit"],
          alt: ["Claude Code xin chạy một lệnh, có nút Từ chối và Cho phép một lần", "Claude Code trên laptop xin sửa một tệp, hiện dòng cũ và dòng mới"],
        },
        {
          h3: "Một điện thoại cho mọi máy tính", tag: 1,
          p: "Liên kết máy bàn, laptop và máy ở cửa hàng một lần. Sau đó điện thoại đổi máy bằng hai lần chạm.",
          list: ["Tối đa 3 máy tính với Pro", "CPU, RAM và pin của từng máy trên một trang", "Khóa hoặc tắt tiếng một máy mà không cần chuyển sang", "Câu hỏi AI của mọi máy hiện ngay trên trang bạn đang dùng", "Mỗi máy tự quyết định điện thoại được làm gì", "Dùng chung được máy Windows, macOS và Linux"],
          shots: ["computers", "switch"],
          alt: ["Hai máy tính với CPU, RAM và pin, Claude Code đang chờ trên laptop", "Danh sách máy tính để chọn"],
        },
        {
          h3: "Chứng khoán bên cạnh coin", tag: 1,
          p: "Theo dõi tối đa 30 mã trên một trang riêng, bốn mã đầu hiện luôn trên bảng.",
          list: ["Cổ phiếu Việt Nam, cùng chỉ số VN-Index, VN30 và HNX", "Cổ phiếu và quỹ của Mỹ", "Coin giao dịch theo USDT", "Biểu đồ 1 ngày, 1 tuần, 1 tháng và 1 năm", "Giờ mở cửa, đóng cửa và ngày nghỉ của từng sàn", "Giá cổ phiếu cần khóa DNSE hoặc Alpaca của bạn. StatHop không đặt lệnh và không tư vấn đầu tư"],
          shots: ["market-wide"],
          alt: ["Trang Thị trường với chỉ số, cổ phiếu Việt Nam và cổ phiếu Mỹ, mỗi mã có biểu đồ"],
        },
      ],
    },
    all: {
      h2: "Và mọi tính năng khác của StatHop",
      p: "Pro có đủ mọi thứ của bản miễn phí. Phần nào dùng trên điện thoại thì khi ra ngoài vẫn dùng được.",
      shots: ["board", "calendar", "obs", "shutdown"],
      alt: ["Bảng với đồng hồ, thời tiết, Pomodoro và hạn mức AI", "Lịch với cuộc họp sắp tới, nhắc việc và đếm ngược", "Trang OBS khi đang live, có các cảnh và âm thanh", "Câu hỏi trước khi tắt máy, có script đang chạy và ứng dụng đang mở"],
      groups: [
        ["Bảng trực tiếp", ["Đồng hồ, thời tiết và Pomodoro", "Hạn mức 5 giờ và tuần của Claude, Codex, Antigravity", "Token theo phiên, trong ngày và trong tuần", "Thêm tối đa 12 nguồn AI khác", "CPU, RAM, GPU, nhiệt độ, ổ đĩa và mạng của máy", "Tải, độ trễ và dịch vụ của từng VPS"]],
        ["Lịch và nhắc việc", ["Google Calendar, Outlook và iCloud", "Lịch tháng và thời tiết 7 ngày", "Nhắc việc và đếm ngược", "Mở Meet, Zoom, Teams trên máy tính bằng một chạm", "Báo trước mỗi sự kiện", "Âm lịch và ngày lễ Việt Nam"]],
        ["Màn hình máy tính", ["Chạm để bấm, giữ để bấm chuột phải, kéo để cuộn", "Phóng to bằng hai ngón", "Bàn phím điện thoại có Ctrl, Alt, Shift, Win và F1 đến F12", "Chọn được từng màn hình khi máy có nhiều màn", "Tự giảm độ nét khi mạng chậm", "Máy tính hỏi trước và luôn hiện nút Dừng"], 1],
        ["Trackpad và lối tắt", ["Trackpad, có chế độ toàn màn hình", "Nhạc, âm lượng và bài đang phát", "Mở ứng dụng của bạn bằng một chạm", "Khóa máy, chụp màn hình, tắt tiếng", "Tắt mọi mic của máy cùng lúc", "Cho máy ngủ hoặc tắt máy"]],
        ["Tắt máy an toàn", ["Script nào còn chạy và đã chạy bao lâu", "Ứng dụng nào đang mở", "Ứng dụng nào có thể có tệp chưa lưu", "Tự tắt máy sau khi script chạy xong", "Hủy trên điện thoại hoặc máy tính", "Chỉ khóa máy để mọi thứ chạy tiếp"]],
        ["OBS Studio", ["Đổi cảnh, ghi hình và live", "Âm lượng và mức của từng âm thanh", "Bật tắt từng nguồn trong cảnh", "Cảnh nghỉ kèm tắt mic bằng một chạm", "Chuẩn bị cảnh trước khi người xem thấy", "Báo trên mọi trang khi đường truyền có vấn đề"], 1],
        ["Văn bản và giấy tờ", ["Gõ, dán hoặc đọc vào đúng vị trí con trỏ", "Gửi vào bộ nhớ tạm hoặc lưu vào hộp nhận", "Tự tìm mép giấy, nắn thẳng và cắt", "Nhiều trang trong một PDF", "Nhận dạng chữ tiếng Việt và tiếng Anh", "PDF tìm kiếm được chữ"]],
        ["Gửi tệp hai chiều", ["Ảnh đến 20 MB, tài liệu đến 50 MB", "PDF, Word, Excel, PowerPoint, CSV, TXT và Markdown", "Mỗi lần gửi xuống điện thoại đến 20 tệp", "Điền thẳng vào cửa sổ chọn tệp đang mở", "Lịch sử gửi và nhận", "Không cần cáp, không qua kho lưu trữ đám mây"]],
        ["Cảnh báo trên Windows", ["Ổ đĩa sắp đầy", "CPU nóng", "Sắp hết hạn mức AI", "Dịch vụ trên VPS dừng", "Tự đặt ngưỡng và thời gian", "Giờ yên lặng và lịch sử"]],
        ["Sắp xếp theo ý bạn", ["Kéo, đổi cỡ và ẩn từng ô", "Bố cục riêng cho Làm việc, Buổi tối, Cuối tuần", "Xem trước trên nhiều cỡ điện thoại", "Nền, màu nhấn, phông số và góc bo", "Múi giờ, 12 hoặc 24 giờ, °C hoặc °F", "Tiếng Việt và tiếng Anh"]],
        ["Quyền và an toàn", ["Quyền riêng cho từng điện thoại", "Ghép đôi chỉ để gửi và nhận tệp", "Mã 6 số khi ghép đôi", "Khóa cửa sổ StatHop khi rời máy", "Gỡ mọi điện thoại bằng một nút", "Khóa truy cập được mã hóa bằng tài khoản Windows"]],
        ["Cài đặt và cập nhật", ["Điện thoại không phải cài gì", "Cập nhật bằng một lần bấm", "Bản mới không mở được thì bản cũ tự quay lại", "Sao lưu cài đặt mỗi ngày", "Xuất và nhập cài đặt", "Chạy trong khay hệ thống"]],
      ],
    },
    table: {
      h2: "Bản miễn phí và bản Pro",
      cols: ["Miễn phí", "Pro"],
      feature: "Tính năng",
      rows: [
        ["Bảng trực tiếp, hạn mức AI và VPS", 1, 1],
        ["Lịch, nhắc việc và cảnh báo", 1, 1],
        ["Trackpad, nhạc, lối tắt và tắt máy an toàn", 1, 1],
        ["Văn bản, quét giấy tờ và gửi tệp hai chiều", 1, 1],
        ["Xem màn hình máy tính khi cùng Wi-Fi", 1, 1],
        ["Điều khiển OBS khi cùng Wi-Fi", 1, 1],
        ["Số mã trên trang Thị trường", "5 coin", "30 mã, có cổ phiếu và chỉ số"],
        ["Mọi thứ trên điện thoại khi khác mạng", 0, 1],
        ["Ứng dụng StatHop Pro tại pc.stathop.cc", 0, 1],
        ["Duyệt lệnh AI trên điện thoại", 0, 1],
        ["Nhiều máy tính trên một điện thoại", 0, "Tối đa 3"],
        ["Mọi máy và câu hỏi AI của chúng trên một trang", 0, 1],
      ],
    },
    start: {
      h2: "Dùng thử 14 ngày",
      steps: [
        ["Cài StatHop", "Tải StatHop rồi mở lên. Phần miễn phí dùng được ngay. Bản cho macOS và Linux đang thử nghiệm."],
        ["Nhập email", "Vào <b>Cài đặt</b>, <b>StatHop Pro</b>, nhập email rồi gõ mã 6 số trong thư. Bạn không cần thẻ."],
        ["Mở từ bên ngoài", "Ở <b>Điều khiển từ xa</b>, bật <b>Dùng khi khác mạng</b> và đặt mã PIN. Sau đó mở pc.stathop.cc trên điện thoại."],
      ],
    },
    terms: {
      h2: "Trước khi mua",
      items: [
        ["Cách mua", `Trong StatHop, mở Cài đặt, StatHop Pro, bấm Mua Pro 1 năm rồi quét mã QR bằng ứng dụng ngân hàng. Bạn cũng mua được tại <a href="${pay}?lang=vi">pay.stathop.cc</a> bằng email muốn dùng cho Pro. Tiền vào là Pro tự mở, thường trong vòng một phút, và những ngày dùng thử còn lại được cộng thêm. Ở nước ngoài, bạn trả bằng thẻ qua Polar, giá 19,9 USD, có thể cộng thêm thuế của nước bạn. Có trục trặc thì viết tới <a href="mailto:${mail}">${mail}</a>.`],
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
        ["Phần nào đang thử nghiệm?", "Duyệt AI, nhiều máy tính, xem màn hình, OBS và trang Thị trường. Các phần này dùng được, nhưng chúng tôi vẫn đang chỉnh và vài phần mềm hoạt động theo cách riêng. 14 ngày dùng thử giúp bạn biết chúng có hợp với máy của mình không."],
        ["Pro cần hệ điều hành nào?", "Máy tính dùng Windows 10 hoặc 11. Pro cũng mở được trên macOS 13 trở lên và Linux, nhưng bản StatHop ở đó đang thử nghiệm, nên bạn hãy dùng thử trước khi mua. Điện thoại dùng Safari với iOS 15.4 trở lên, hoặc trình duyệt mới trên Android."],
      ],
    },
    end: { h2: "Thử đủ mọi tính năng trong 14 ngày", p: "Nhập email trong StatHop là bắt đầu. Bạn không cần thẻ, và hết ngày dùng thử cũng không bị trừ tiền." },
    home: "Trang chủ StatHop",
  },
};

// body is the page between the sky-colored header and the footer. picture(name, alt)
// draws a phone around a screenshot of src/shots.
export function body(p, t, { get, block, picture, trial, buy }) {
  const cell = (value) => typeof value === "string" ? `<td class="yes">${value}</td>` : value ? `<td class="yes">${t.platforms.yes}</td>` : `<td class="no">${t.platforms.no}</td>`;
  const list = (items) => `<ul>${items.map((x) => `<li>${x}</li>`).join("")}</ul>`;
  const part = (item) => `<div class="part"><div class="say"><h3>${item.h3}</h3>${item.tag ? `<span class="tag">${p.only.beta}</span>` : ""}<p>${item.p}</p>${list(item.list)}</div><div class="see${item.shots.length > 1 ? " two-up" : ""}">${item.shots.map((name, i) => picture(name, item.alt[i])).join("")}</div></div>`;
  return `<main>
<section class="wrap section" id="features"><h2 class="head">${p.only.h2}</h2>
${p.only.items.map(part).join("\n")}</section>
<div class="field desk"><section class="wrap section" id="all"><h2 class="head">${p.all.h2}</h2><p class="under">${p.all.p}</p>
<div class="row-of-phones">${p.all.shots.map((name, i) => picture(name, p.all.alt[i])).join("")}</div>
<ul class="groups">${p.all.groups.map(([name, items, beta]) => `<li><h3>${name}${beta ? ` <span class="tag">${p.only.beta}</span>` : ""}</h3>${list(items)}</li>`).join("")}</ul></section></div>
<section class="wrap section" id="compare"><h2 class="head">${p.table.h2}</h2>
<table class="two"><thead><tr><th scope="col">${p.table.feature}</th>${p.table.cols.map((c) => `<th scope="col">${c}</th>`).join("")}</tr></thead>
<tbody>${p.table.rows.map(([name, ...values]) => `<tr><th scope="row">${name}</th>${values.map(cell).join("")}</tr>`).join("")}</tbody></table></section>
<section class="wrap section" id="start"><h2 class="head">${p.start.h2}</h2>
<ol class="steps">${p.start.steps.map((s) => `<li>${block(s)}</li>`).join("")}</ol><div class="after">${get}</div></section>
<section class="field privacy" id="terms"><div class="wrap split"><h2>${p.terms.h2}</h2><ul>${p.terms.items.map((i) => `<li>${block(i)}</li>`).join("")}</ul></div></section>
<section class="wrap section split" id="faq"><h2>${p.faq.h2}</h2>
<div>${p.faq.items.map(([q, a], i) => `<details${i ? "" : " open"}><summary><span>${q}</span></summary><p>${a}</p></details>`).join("")}</div></section>
<section class="field end"><div class="wrap"><h2>${p.end.h2}</h2><p>${p.end.p}</p><div class="actions">${get}${buy}</div></div></section>
</main>`;
}
