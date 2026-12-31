"use strict";

const draft = document.querySelector("#draft");
const sendButton = document.querySelector("#send");
const reconnectButton = document.querySelector("#reconnect");
const connection = document.querySelector("#connection");
const connectionBadge = document.querySelector("#connection-badge");
const computerName = document.querySelector("#computer-name");
const settingsConnection = document.querySelector("#settings-connection");
const connectionCard = document.querySelector("#connection-card");
const connectionTitle = document.querySelector("#connection-title");
const connectionDetail = document.querySelector("#connection-detail");
const pairingSteps = document.querySelector("#pairing-steps");
const appPair = document.querySelector("#app-pair");
const appPairLink = document.querySelector("#app-pair-link");
const appPairError = document.querySelector("#app-pair-error");
const appPairOrigin = document.querySelector("#app-pair-origin");
let appPairIssue = "";
let appPairAttempt;
const pairConfirm = document.querySelector("#pair-confirm");
const pairConfirmLabel = document.querySelector("#pair-confirm-label");
const pairConfirmCode = document.querySelector("#pair-confirm-code");
const pairConfirmError = document.querySelector("#pair-confirm-error");
// The pairing that waits for the number shown on the PC.
let pairWaiting;
let pairWrong = 0;
let pairProblem = "";
const pairedDevices = document.querySelector("#paired-devices");
const pairedComputer = document.querySelector("#paired-computer");
const pairedPhone = document.querySelector("#paired-phone");
const beginInput = document.querySelector("#begin-input");
const bookmarkSettings = document.querySelector("#bookmark-settings");
const rememberedHint = document.querySelector("#remembered-hint");
const message = document.querySelector("#message");
const feedback = document.querySelector("#text-feedback");
const feedbackTitle = document.querySelector("#feedback-title");
const sentPreview = document.querySelector("#sent-preview");
const draftCount = document.querySelector("#draft-count");
const permissionNotice = document.querySelector("#permission-notice");
const typingTarget = document.querySelector("#typing-target");
const cleanupEnabled = document.querySelector("#cleanup-enabled");
const cleanupSettings = document.querySelector("#cleanup-settings");
const speechTools = document.querySelector("#speech-tools");
const quickEditSettings = document.querySelector("#quickedit-settings");
const vocabularyReview = document.querySelector("#vocabulary-review");
const vocabularyPreview = document.querySelector("#vocabulary-preview");
const vocabularyLimit = document.querySelector("#vocabulary-limit");
const vocabularyApply = document.querySelector("#vocabulary-apply");
const vocabularyUndoButton = document.querySelector("#vocabulary-undo");
const vocabularyEntries = document.querySelector("#vocabulary-entries");
const vocabularySave = document.querySelector("#vocabulary-save");
const vocabularyStatus = document.querySelector("#vocabulary-status");
const shareSetup = document.querySelector("#share-setup");
const sharePrepare = document.querySelector("#share-prepare");
const shareSettings = document.querySelector("#share-settings");
const shareAndroid = document.querySelector("#share-android");
const shareIPhone = document.querySelector("#share-iphone");
const shareStatus = document.querySelector("#share-status");
const shareLink = document.querySelector("#share-link");
const shareURL = document.querySelector("#share-url");
const shareAuth = document.querySelector("#share-auth");
const shareDictation = document.querySelector("#share-dictation");
const shareLasting = document.querySelector("#share-lasting");
const speechOnline = document.querySelector("#speech-online");
const storageKey = "stathop-session";
const draftKey = "stathop-draft";
const vocabularyStorageKey = "stathop-vocabulary";
const cleanupStorageKey = "stathop-cleanup";
const speechToolsStorageKey = "stathop-speech-tools";
const speechOnlineStorageKey = "stathop-speech-online";
const appleMobile = /iPhone|iPad|iPod/.test(navigator.userAgent) ||
  (navigator.platform === "MacIntel" && navigator.maxTouchPoints > 1);
shareAndroid.hidden = appleMobile;
shareIPhone.hidden = !appleMobile && /Android/i.test(navigator.userAgent);
const language = pageLanguage({
  ...imageWords,
  ...scannerWords,
  ...inboxWords,
  ...trackpadWords,
  ...mediaWords,
  ...phoneNavigationWords,
  ...phonePresentationWords,
  screenAwake: ["Giữ màn hình sáng", "Keep screen awake"],
  screenAwakeTap: ["Chạm vào trang để giữ màn hình sáng.", "Tap the page to keep the screen awake."],
  screenAwakeUnavailable: ["Trình duyệt chưa thể giữ màn hình sáng trong phiên này.", "The browser could not keep the screen awake in this session."],
  connecting: ["Đang kết nối…", "Connecting…"],
  reconnecting: ["Đang kết nối lại…", "Reconnecting…"],
  connected: ["Đã kết nối", "Connected"],
  reconnect: ["Thử kết nối lại", "Reconnect"],
  pairTitle: ["Ghép với máy tính", "Pair with your computer"],
  pairIntro: ["Kết nối điện thoại và máy tính vào cùng mạng nội bộ.", "Connect your phone and computer to the same local network."],
  pairStepOpen: ["Mở StatHop trên máy tính và tạo mã QR.", "Open StatHop on your computer and create a QR code."],
  pairStepScan: ["Dùng Camera trên điện thoại để quét mã.", "Scan the code with your phone’s camera."],
  pairStepLink: ["Chạm liên kết để kết nối.", "Tap the link to connect."],
  pairComputer: ["Máy tính", "Computer"],
  pairPhone: ["Điện thoại này", "This phone"],
  beginInput: ["Bắt đầu nhập liệu", "Start typing"],
  beginFeatures: ["Mở StatHop", "Open StatHop"],
  connectionLost: ["Mất kết nối", "Connection lost"],
  rescanTitle: ["Cần quét lại mã QR", "Scan a new QR code"],
  draftKept: ["Bản nháp của bạn vẫn ở đây.", "Your draft is still here."],
  bookmarkTitle: ["Lưu để kết nối lại", "Bookmark for next time"],
  content: ["Nội dung", "Text"],
  dictation: [
    "Gõ, dán hoặc chạm micro trên bàn phím để đọc.",
    "Type, paste or tap the keyboard microphone to dictate.",
  ],
  target: [
    "Bấm vào ô cần nhập trên máy tính, rồi gõ ở đây.",
    "Click the destination field on your computer, then type here.",
  ],
  vocabularyTitle: ["Từ điển Việt–Anh", "Vietnamese–English vocabulary"],
  vocabularyHint: [
    "Thêm cách bàn phím thường nhận sai và cách viết đúng để gợi ý sửa trước khi gửi. Ví dụ: type script => TypeScript. Mỗi dòng một cặp; để trống để tắt gợi ý.",
    "Add the spelling your keyboard produces and the spelling you want to suggest corrections before sending. For example: type script => TypeScript. Use one pair per line; leave the dictionary empty to turn suggestions off.",
  ],
  vocabularyEntries: ["Chữ nhận được => Chữ mong muốn", "Recognized text => Desired spelling"],
  cleanupTitle: ["Làm sạch lời nói", "Clean up speech"],
  speechTools: ["Công cụ sửa bản nháp", "Draft editing tools"],
  speechToolsHint: ["Hiện tùy chọn làm sạch lời nói và sửa nhanh trong Nhập liệu.", "Show speech cleanup and quick edits in Text."],
  draftToolsOpen: ["Công cụ bản nháp", "Draft tools"],
  draftToolsReview: ["Xem gợi ý", "Review suggestions"],
  draftToolsRecovery: ["Kiểm tra lần sửa", "Check last edit"],
  draftToolsEnable: ["Làm sạch và sửa nhanh", "Cleanup and quick edits"],
  draftToolsEnableHint: ["Bật để dùng gợi ý làm sạch lời nói và lệnh sửa nhanh. Bạn xem trước rồi mới áp dụng.", "Enable speech cleanup suggestions and quick edit commands. Review changes before applying them."],
  draftToolsEmpty: ["Chưa có gợi ý chỉnh sửa cho bản nháp này.", "There are no suggestions for this draft yet."],
  speechTalk: ["Nói", "Dictate"],
  speechStop: ["Dừng nói", "Stop dictation"],
  speechWait: ["Đang xử lý", "Processing"],
  speechChecking: ["Đang kiểm tra nhận dạng tiếng Việt ngoại tuyến…", "Checking offline English recognition…"],
  speechStarting: ["Đang mở micro…", "Opening the microphone…"],
  speechListening: ["Đang nghe tiếng Việt. Chạm Dừng nói để kết thúc.", "Listening in English. Tap Stop dictation to finish."],
  speechFinishing: ["Đang nhận phần lời cuối…", "Finishing the transcript…"],
  speechAdded: ["Đã thêm lời nói vào bản nháp.", "Dictation added to the draft."],
  speechEmpty: ["Chưa nhận được lời nói. Hãy thử lại.", "No speech was recognized. Try again."],
  speechConsent: ["Trình duyệt sẽ gửi giọng nói tới dịch vụ của hãng (như Google hoặc Apple) để đổi thành chữ. StatHop không nhận âm thanh.", "The browser will send your voice to the service of its maker (such as Google or Apple) to turn it into text. StatHop does not receive the sound."],
  speechAllow: ["Đồng ý và nói", "Agree and dictate"],
  speechOnline: ["Nhận dạng giọng nói qua mạng", "Online speech recognition"],
  speechOnlineHint: [
    "Cho nút Nói dùng dịch vụ của trình duyệt (như Google hoặc Apple) khi điện thoại không có nhận dạng ngoại tuyến. StatHop không nhận âm thanh.",
    "Let Dictate use the browser's service (such as Google or Apple) when the phone has no offline recognition. StatHop does not receive the sound.",
  ],
  speechInsecure: ["Trang HTTP không dùng được micro. Hãy dùng micro của bàn phím hoặc ứng dụng StatHop Mic.", "A page without HTTPS cannot use the microphone. Use your keyboard microphone or the StatHop Mic app."],
  speechInsecureApple: ["Trang HTTP không dùng được micro. Trên iPhone, hãy nói bằng Phím tắt.", "A page without HTTPS cannot use the microphone. On an iPhone, dictate with a shortcut."],
  speechShortcut: ["Cài Phím tắt để nói", "Set up a dictation shortcut"],
  speechService: ["iPhone chưa cho trang này nhận dạng giọng nói. Mở trang bằng Safari, bật Đọc chính tả trong Cài đặt, hoặc nói bằng Phím tắt.", "The iPhone does not let this page recognize speech. Open it in Safari, turn on Dictation in Settings, or dictate with a shortcut."],
  speechNetwork: ["Không kết nối được dịch vụ nhận dạng. Kiểm tra Internet trên điện thoại rồi thử lại.", "The recognition service could not be reached. Check the phone's internet connection and try again."],
  speechUnsupported: ["Trình duyệt này không có nhận dạng giọng nói. Bạn có thể dùng micro của bàn phím, hoặc mở trang bằng Chrome hay Safari.", "This browser has no speech recognition. You can use your keyboard microphone, or open the page in Chrome or Safari."],
  speechLanguageMissing: ["Trình duyệt chưa có nhận dạng tiếng Việt. Bạn có thể dùng micro của bàn phím.", "The browser has no English recognition. You can use your keyboard microphone."],
  speechPermission: ["Chưa được phép dùng micro. Kiểm tra quyền micro của trang này hoặc dùng bàn phím.", "Microphone access was denied. Check this site's microphone permission or use the keyboard."],
  speechMicError: ["Không mở được micro. Kiểm tra micro trên điện thoại rồi thử lại.", "The microphone could not be opened. Check the phone microphone and try again."],
  speechFailed: ["Nhận dạng lời nói bị gián đoạn. Hãy thử lại hoặc dùng bàn phím.", "Dictation was interrupted. Try again or use the keyboard."],
  speechTooLong: ["Bản nháp sẽ vượt 2.000 ký tự. Hãy rút ngắn nội dung rồi thử lại.", "The draft would exceed 2,000 characters. Shorten it and try again."],
  speechKeyboard: ["Dùng bàn phím", "Use keyboard"],
  speechOpenApp: ["Mở StatHop Mic (thử nghiệm)", "Open StatHop Mic (experimental)"],
  cleanupHint: [
    "Gợi ý bỏ tiếng đệm, chỉnh dấu câu cơ bản và rút gọn câu tự sửa rõ ràng cùng đơn vị. Giữ nguyên câu mơ hồ để bạn kiểm tra.",
    "Suggest removing fillers, tidying basic punctuation and resolving clear self-corrections with matching units. Leave ambiguous phrasing for you to review.",
  ],
  vocabularySave: ["Lưu từ điển", "Save dictionary"],
  vocabularyStorage: [
    "Từ điển được lưu trong trình duyệt cho địa chỉ StatHop hiện tại. Từ điển chỉ gợi ý sửa bản nháp, không đổi cách nhận dạng giọng nói.",
    "The dictionary is saved in this browser for the current StatHop address. It suggests corrections to the draft and does not change speech recognition.",
  ],
  vocabularyReview: ["Bản gợi ý — xem trước khi áp dụng:", "Suggested draft — review before applying:"],
  vocabularyApply: ["Áp dụng gợi ý", "Apply suggestions"],
  vocabularyUndo: ["Hoàn tác chỉnh sửa", "Undo changes"],
  vocabularyLimit: [
    "Bản gợi ý vượt giới hạn 2.000 ký tự. Hãy rút ngắn nội dung hoặc sửa từ điển.",
    "The suggestion exceeds the 2,000-character limit. Shorten the draft or update the dictionary.",
  ],
  vocabularySaved: ["Đã lưu từ điển cho kết nối này.", "Dictionary saved for this connection."],
  vocabularyTemporary: [
    "Đã áp dụng từ điển cho trang đang mở; trình duyệt chưa lưu được.",
    "Dictionary applied to this page; browser storage is unavailable.",
  ],
  vocabularyInvalid: [
    "Mỗi dòng cần có dạng chữ nhận được => chữ mong muốn. Tối đa 100 cặp, 80 ký tự mỗi vế và không lặp vế trái.",
    "Use recognized text => desired spelling on each line. Limit: 100 unique pairs, 80 characters per side, without duplicate left-hand entries.",
  ],
  vocabularyLine: ["dòng", "line"],
  send: ["Gửi", "Send"],
  sendTo: ["Gửi tới {computer}", "Send to {computer}"],
  sending: ["Đang gửi…", "Sending…"],
  retry: ["Gửi lại", "Retry"],
  pairRequired: ["Mở Ghép đôi trên máy tính rồi quét mã QR.", "Open pairing on your computer, then scan the QR code."],
  qrExpired: [
    "Mã QR đã dùng hoặc hết hạn. Tạo mã mới trên máy tính rồi quét lại.",
    "This QR code has expired or has already been used. Create a new code on your computer and scan it.",
  ],
  pairConfirm: ["Nhập mã xác nhận", "Enter the confirmation code"],
  pairConfirmDetail: ["Nhập mã 6 số đang hiện trong StatHop trên máy tính.", "Enter the 6-digit code that StatHop shows on the computer."],
  pairConfirmLabel: ["Mã 6 số", "6-digit code"],
  pairTypedLabel: ["Không quét được? Nhập mã 6 số hiện cùng mã QR", "Can’t scan? Enter the 6-digit code shown with the QR code"],
  pairTypedExpired: ["Mã này không còn dùng được. Hãy tạo mã mới trên máy tính.", "This code no longer works. Create a new one on the computer."],
  pairConfirmSend: ["Xác nhận", "Confirm"],
  pairConfirmWrong: ["Mã chưa đúng. Còn {left} lần thử.", "That code is not right. Tries left: {left}."],
  pairConfirmNetwork: ["Chưa gửi được mã. Kiểm tra Wi-Fi rồi thử lại.", "Could not send the code. Check your Wi-Fi and try again."],
  offline: ["Chưa liên lạc được với máy tính. Kiểm tra Wi-Fi.", "Could not reach your computer. Check your Wi-Fi."],
  disconnected: ["Đã ngắt kết nối. Quét mã QR mới trên máy tính.", "Disconnected. Scan a new QR code from your computer."],
  resumeRequired: ["PC đã ngắt kết nối. Bấm Thử kết nối lại khi bạn muốn nối lại.", "The PC disconnected this phone. Tap Reconnect when you want to reconnect."],
  bookmarkHint: ["Đã ghi nhớ điện thoại. Lưu trang này làm dấu trang để mở lại lần sau.", "Phone remembered. Bookmark this page so you can open it again."],
  homeScreenHint: ["Đã ghi nhớ ứng dụng này. Mở lại bằng biểu tượng StatHop khi hai thiết bị cùng mạng.", "This app is remembered. Reopen the StatHop icon when both devices are on the same network."],
  inputDenied: ["Quyền nhập liệu của điện thoại đã tắt trên PC. Bản nháp vẫn ở đây.", "Input access was turned off on the PC. Your draft is still here."],
  sessionLost: [
    "Phiên đã ngắt khi đang gửi. Hãy kiểm tra ô trên máy tính trước khi gửi lại.",
    "The session ended during a send. Check the destination field before sending again.",
  ],
  invalidText: ["Nội dung cần có chữ hoặc ký hiệu và tối đa 2.000 ký tự.", "Enter some text, up to 2,000 characters."],
  formattedUnsupported: ["Máy tính chưa hỗ trợ giữ xuống dòng và tab. Hãy cập nhật StatHop trên máy tính.", "This computer cannot preserve line breaks and tabs. Update StatHop on your computer."],
  formattedTranslation: ["Để giữ xuống dòng và tab, hãy chọn Giữ nguyên tại Ngôn ngữ đầu ra trên máy tính rồi gửi lại.", "To preserve line breaks and tabs, select Original as the output language on your computer and send again."],
  previewOffline: ["LibreTranslate trên PC chưa sẵn sàng. Bản nháp vẫn ở đây.", "LibreTranslate on the PC is unavailable. Your draft is still here."],
  previewFailed: ["Chưa dịch được. Kiểm tra mô hình dịch trên PC rồi thử lại.", "Could not translate. Check the language models on the PC and try again."],
  previewInvalid: ["Nội dung hoặc bản dịch không hợp lệ, hoặc vượt 2.000 ký tự.", "The input or translation is invalid or exceeds 2,000 characters."],
  previewTooManySegments: ["Đoạn có quá nhiều dòng hoặc ô. Hãy chia nhỏ để dịch.", "This draft has too many lines or cells. Translate it in smaller parts."],
  previewBusy: ["PC đang dịch nội dung khác. Hãy thử lại sau một chút.", "The PC is already translating. Try again in a moment."],
  sent: ["Đã gửi tới máy tính.", "Sent to your computer."],
  sentTitle: ["Đã gửi tới máy tính", "Sent to your computer"],
  sentDetail: ["Máy tính đã nhận lệnh chèn chữ. Kiểm tra nội dung trong ứng dụng đích.", "Your computer accepted the text insertion. Check the text in the destination app."],
  textCopied: ["Đã chép vào Clipboard trên PC. Bấm Ctrl+V trên PC để dán.", "Copied to the PC clipboard. Press Ctrl+V on the PC to paste."],
  textSaved: ["Đã lưu tệp .txt. Trên PC, mở Hộp nhận & chia sẻ → Đã nhận.", "Saved a .txt file. On the PC, open Inbox and sharing → Received."],
  textClipboardBusy: ["Clipboard trên PC đang bận hoặc vừa thay đổi. Hãy thử gửi lại.", "The PC clipboard is busy or just changed. Try sending again."],
  textCopyFailed: ["PC chưa chép được văn bản. Bản nháp vẫn ở đây.", "The PC could not copy the text. Your draft is still here."],
  textSaveFailed: ["Chưa lưu được văn bản. Hãy kiểm tra thư mục nhận trên PC.", "Could not save the text. Check the receiving folder on the PC."],
  textStorageLimit: ["Đã chạm giới hạn dung lượng nhận. Hãy kiểm tra bộ nhớ và giới hạn nhận trên PC.", "The storage limit was reached. Check disk space and the receiving limit on the PC."],
  textDestinationDenied: ["PC chưa cấp quyền gửi tới đích này. Bản nháp vẫn ở đây.", "The PC has not granted access to this destination. Your draft is still here."],
  textUnconfirmed: ["Chưa xác nhận được. Chạm Gửi lại để kiểm tra lần gửi này.", "The send is unconfirmed. Tap Retry to check this send."],
  textUncertain: ["Kiểm tra Clipboard hoặc Hộp nhận trên PC trước khi gửi lại.", "Check the PC clipboard or inbox before sending again."],
  focusTitle: ["Máy tính chưa có ô nhập được chọn", "No text field is selected on your computer"],
  verifyTitle: ["Kiểm tra trên máy tính trước khi gửi lại", "Check your computer before retrying"],
  translationTitle: ["Chưa dịch được nội dung", "Could not translate the text"],
  noFocus: [
    "Bấm vào ô muốn nhập trên máy tính, thả các phím đang giữ rồi chạm Gửi.",
    "Click the destination field on your computer, release any held keys, then tap Send.",
  ],
  blocked: [
    "Máy tính chưa nhận được chữ. Kiểm tra quyền hoặc trạng thái nhập liệu của StatHop.",
    "Your computer could not accept the text. Check StatHop's typing access or status.",
  ],
  uncertain: [
    "Máy tính có thể đã chèn một phần. Hãy kiểm tra ô trước khi gửi tiếp.",
    "Your computer may have inserted part of the text. Check the destination field before sending more.",
  ],
  translationFailed: [
    "Dịch chưa thành công. Kiểm tra LibreTranslate trên máy tính rồi chạm Gửi lại hoặc sửa bản nháp.",
    "Translation failed. Check LibreTranslate on your computer, then tap Retry or edit the draft.",
  ],
  translationReady: [
    "Đã dịch xong. Đặt con trỏ vào ô đích trên máy tính rồi chạm Gửi lại để chèn bản dịch.",
    "Translation is ready. Place the cursor in the destination field, then tap Retry to insert it.",
  ],
  processing: [
    "Máy tính đang xử lý lần gửi này. Chờ một chút rồi chạm Gửi lại.",
    "Your computer is processing this send. Wait a moment, then tap Retry.",
  ],
  unconfirmed: [
    "Chưa xác nhận được. Kiểm tra ô trên máy tính rồi chạm Gửi lại để xác nhận đoạn đang chờ.",
    "Still waiting for confirmation. Check the destination field, then tap Retry to confirm the pending send.",
  ],
  shareSetup: ["Thiết lập gửi từ ứng dụng khác", "Set up sending from other apps"],
  shareHint: ["Thiết lập một lần cho phiên ghép đôi này. Giữ riêng thông tin kết nối.",
    "Set up once for this pairing session. Keep the connection details private."],
  sharePrepare: ["Hiện thông tin kết nối", "Show connection details"],
  shareAndroidGuide: [
    "Dán liên kết vào ứng dụng StatHop trên Android và chọn Lưu kết nối. Bôi đen chữ trong ứng dụng khác, chọn Chia sẻ rồi chọn Gửi tới StatHop.",
    "Paste this link into the Android StatHop app and select Save connection. Select text in another app, then choose Share → Send to StatHop.",
  ],
  shareAppleGuide: [
    "Giữ trang này mở khi chuyển sang Phím tắt. Cả hai Phím tắt bên dưới dùng chung giá trị Authorization này.",
    "Leave this page open when switching to Shortcuts. Both shortcuts below use this Authorization value.",
  ],
  shareAndroid: ["Android · Liên kết kết nối", "Android · Connection link"],
  shareURL: ["iPhone · URL cho Phím tắt", "iPhone · Shortcuts URL"],
  shareCopy: ["Sao chép", "Copy"],
  shareCopied: ["Đã sao chép.", "Copied."],
  shareSelect: ["Chạm giữ nội dung rồi chọn Sao chép.", "Touch and hold the value, then choose Copy."],
  shareLasting: ["Giữ mã dùng lâu dài", "Keep a lasting code"],
  shareLastingHint: [
    "Mã vẫn dùng được sau khi phiên kết thúc hoặc StatHop khởi động lại. Mã chỉ chèn chữ trên một dòng, không nhấn Enter. Qua HTTP, người theo dõi được mạng Wi-Fi có thể lấy mã, nên chỉ bật trong mạng bạn tin cậy. Tắt mục này thì mã hết hiệu lực, bật lại sẽ có mã mới.",
    "The code still works after the session ends or StatHop restarts. It only types text on one line and never presses Enter. Over HTTP, someone who can watch the Wi-Fi network could take the code, so use it only on a network you trust. Switch this off to end the code; switching it on again makes a new one.",
  ],
  shareDictation: ["iPhone · URL để nói", "iPhone · Dictation URL"],
  talkTitle: ["Nói vào máy tính bằng một lần bấm", "Dictate to the computer with one press"],
  talkCreate: [
    "Mở ứng dụng Phím tắt, bấm + và đặt tên “Nói vào StatHop”. Thêm tác vụ Đọc chính tả văn bản (Dictate Text), chọn Tiếng Việt và dừng nghe sau khi ngừng nói.",
    "Open Shortcuts, tap + and name the shortcut “Dictate to StatHop”. Add Dictate Text, choose your language and stop listening after a pause.",
  ],
  talkRequest: [
    "Thêm Lấy nội dung của URL (Get Contents of URL) và dán URL để nói ở trên. Trong Hiển thị thêm, chọn phương thức POST và thêm header Authorization với toàn bộ giá trị Authorization ở trên, gồm cả Bearer. Chọn nội dung yêu cầu JSON, thêm trường văn bản text, chọn kết quả đọc chính tả rồi gõ thêm một dấu cách phía sau.",
    "Add Get Contents of URL and paste the dictation URL above. Under Show More, set the method to POST and add an Authorization header with the full Authorization value above, including Bearer. Set the request body to JSON, add a text field named text, choose Dictated Text and type a space after it.",
  ],
  talkMessage: [
    "Thêm Lấy giá trị từ từ điển để đọc khóa message, rồi đưa giá trị vào Hiển thị thông báo.",
    "Add Get Dictionary Value to read messageEn, then pass it to Show Notification.",
  ],
  talkUse: [
    "Đặt con trỏ vào ô đích trên máy tính, chạy Phím tắt rồi nói. Gán Phím tắt cho nút Tác vụ, Chạm vào mặt sau hoặc Màn hình chính để chỉ cần bấm một lần. Lần đầu, cho phép Phím tắt dùng micro và mạng cục bộ.",
    "Place the cursor in the destination field on your computer, run the shortcut and speak. Assign it to the Action button, Back Tap or the Home Screen to need only one press. The first time, let Shortcuts use the microphone and the local network.",
  ],
  shareFailed: ["Chưa lấy được thông tin kết nối. Hãy thử lại.", "Could not get the connection details. Try again."],
  shortcutTitle: ["Gửi chữ từ ứng dụng khác", "Send text from other apps"],
  shortcutCreate: [
    "Mở ứng dụng Phím tắt, bấm + và đặt tên “Gửi tới StatHop”. Bật Hiển thị trong bảng chia sẻ và chỉ giữ loại đầu vào Văn bản.",
    "Open Shortcuts, tap + and name the shortcut “Send to StatHop”. Enable Show in Share Sheet and keep only Text as the input type.",
  ],
  shortcutValues: [
    "Thêm hai tác vụ Văn bản. Dán URL cho Phím tắt ở trên vào tác vụ đầu. Dán toàn bộ Authorization, gồm cả Bearer, vào tác vụ thứ hai. Dùng đầu ra của hai tác vụ làm biến URL và Authorization cho các bước sau.",
    "Add two Text actions. Paste the Shortcuts URL above into the first and the full Authorization value, including Bearer, into the second. Use their outputs as the URL and Authorization variables in the following steps.",
  ],
  shortcutRequest: [
    "Thêm Lấy nội dung của URL, chọn biến URL và phương thức POST. Trong Hiển thị thêm, thêm header Authorization với biến Authorization. Chọn nội dung yêu cầu JSON, thêm trường văn bản text với giá trị Đầu vào Phím tắt.",
    "Add Get Contents of URL, select the URL variable and set the method to POST. Under Show More, add an Authorization header using the Authorization variable. Set the request body to JSON and add a text field named text with Shortcut Input as its value.",
  ],
  shortcutMessage: [
    "Thêm Lấy giá trị từ từ điển để đọc khóa message từ kết quả POST ở bước 3, rồi đưa giá trị vào Hiển thị thông báo.",
    "Add Get Dictionary Value to read messageEn from the POST result in step 3, then pass it to Show Notification.",
  ],
  shortcutConfirm: [
    "Đọc thêm khóa receipt từ chính kết quả POST ở bước 3. Thêm Nếu receipt có giá trị. Trong nhánh này, thêm Lấy nội dung của URL với cùng URL, POST và header Authorization. Chọn JSON, thêm trường văn bản confirm với giá trị receipt để xác nhận đã nhận kết quả.",
    "Read receipt from the same POST result in step 3. Add If receipt has any value. Inside it, add Get Contents of URL with the same URL, POST and Authorization header. Set the body to JSON and add a text field named confirm with receipt as its value to acknowledge the result.",
  ],
  shortcutUse: [
    "Đặt con trỏ vào ô đích trên máy tính. Trên iPhone, bôi đen chữ trong ứng dụng rồi chọn Chia sẻ → Gửi tới StatHop.",
    "To use it, place the cursor in the destination field on your computer. On iPhone, select text in an app, then choose Share → Send to StatHop.",
  ],
  shortcutSession: [
    "Sau khi ngắt ghép đôi hoặc khởi động lại StatHop trên máy tính, quét QR mới và cập nhật hai tác vụ Văn bản trong Phím tắt. Nếu chưa có xác nhận gửi, thử lại cùng đoạn chữ trong cùng phiên ghép đôi.",
    "After disconnecting the phone or restarting StatHop on your computer, scan a new QR code and update the two Text actions in the shortcut. If the send is unconfirmed, retry the same selection within the same pairing session.",
  ],
});

let token = storedToken();
let nextSequence = 1;
let quickEdit = null;
let restoredReference = null;
let pending = restoreDraft();
let textDestination = pending?.destination || "";
let connected = false;
let awaitingReconnect = false;
let showBookmarkHint = false;
let firstPairWelcome = false;
let submittedPreview = "";
let connectionCheck = null;
let movingToName = false;
let nameTried = false;
let sending = false;
let composing = false;
let connectionKey = "connecting";
let messageKey = "";
let sessionDetails;
let shareStatusKey = "";
let vocabularyUndo = null;
let vocabularyStatusKey = "";
let vocabularyStatusLine = 0;
const images = imageTransfer({
  language,
  token: () => token,
  unauthorized() {
    forgetSession();
    showConnection("disconnected", "error");
  },
  refreshSession: connect,
});
const scanner = documentScanner({
  language, addDocument: images.addDocument, request, copyFieldSelection,
  unauthorized() { forgetSession(); showConnection("disconnected", "error"); },
});
const trackpad = trackpadController({
  language, token: () => token,
  unauthorized() { forgetSession(); showConnection("disconnected", "error"); },
});
const media = phoneMedia({
  language, request, token: () => token,
  unauthorized() { forgetSession(); showConnection("disconnected", "error"); },
});
const screenView = phoneScreen({
  language, token: () => token, sign: rememberedPhone.sign, input: () => sessionDetails?.input !== false,
  unauthorized() { forgetSession(); showConnection("disconnected", "error"); },
});
let preferDashboard = new URLSearchParams(location.search || "").get("view") !== "features";
const orientation = phoneOrientation();
// The dashboard has the board, the calendar to its left and, when the PC has
// prices, the market to the left of that.
let homePage = "board", marketOffered = false;
const navigation = phoneNavigation({ language, trackpad, media, scanner, orientation, sheetOpen: () => calendar.busy || market.busy || media.asking, screen: screenView, setDashboard(visible, page = "board") {
  preferDashboard = visible;
  homePage = page;
  renderForm();
}});
const themeColor = document.querySelector('meta[name="theme-color"]');
let appearanceSheet = document.querySelector("#appearance");
let requestedAppearance;

// Settings on the PC choose the look of every phone. An open page loads the new
// style sheet and drops the old one only when the new one has arrived.
function showAppearance(version) {
  if (!/^[0-9a-f]{12}$/.test(version || "") || version === requestedAppearance) return;
  const shown = getComputedStyle(document.documentElement).getPropertyValue("--appearance").trim();
  requestedAppearance = version;
  if (shown === version) return;
  const next = document.createElement("link");
  next.rel = "stylesheet";
  next.href = "/appearance.css?v=" + version;
  next.addEventListener("load", () => {
    appearanceSheet?.remove();
    appearanceSheet = next;
    dashboard.recolor();
  });
  next.addEventListener("error", () => {
    next.remove();
    if (requestedAppearance === version) requestedAppearance = undefined;
  });
  document.head.append(next);
}

const dashboard = phoneDashboard({ request, recheckSession: connect, language, showAppearance, theme: themeColor,
  prices: { want: (on, text) => market.want(on, text), has: () => market.has() },
  snapshot(data) {
    calendar.snapshot(data);
    if (marketOffered === (data?.market === true)) return;
    marketOffered = !marketOffered;
    renderForm();
  } });
const calendar = phoneCalendar({ request, language, clock: { ...dashboard.clock, landscape: () => orientation.landscape() } });
const market = phoneMarket({ request, language, clock: dashboard.clock, changed: () => dashboard.showSlot() });
const presentation = phonePresentation({ language, appleMobile, copyAddress: copyFieldSelection, orientation });
const useDashboard = () => sessionDetails?.dashboard === true && (preferDashboard ||
  (sessionDetails.input === false && !sessionDetails.trackpad && !sessionDetails.media &&
    !sessionDetails.documents && !sessionDetails.images && !sessionDetails.inbox && !sessionDetails.textInbox));
keepPhoneScreenAwake({ language, appleMobile });
const inbox = phoneInbox({
  language,
  unauthorized() {
    forgetSession();
    showConnection("disconnected", "error");
  },
  received() {
    if (!draft.value.trim() && !sending && !composing && !pending && !quickEdit?.locked()) navigation.showInbox();
  },
});
vocabularyEntries.value = storedVocabulary();
let vocabularyRules = parseVocabulary(vocabularyEntries.value).rules;
restoreSpeechTools();
try { speechOnline.checked = localStorage.getItem(speechOnlineStorageKey) === "on"; } catch { /* It asks again on this visit. */ }
quickEdit = quickEditController({
  english: () => language.english,
  token: () => token,
  connected: () => connected,
  canEdit: canEditDraft,
  draft: () => draft.value,
  setDraft(value, beforeReference) {
    vocabularyUndo = { before: draft.value, after: value, beforeReference };
    draft.value = value;
    draftChanged();
  },
  clearDraft(expected) {
    if (draft.value !== expected) return;
    draft.value = "";
    vocabularyUndo = null;
    draftChanged();
  },
  request,
  supported: () => sessionDetails?.recentEditing === true,
  hasPendingSend: () => sending || pending !== null,
  changed() { saveDraft(); renderForm(); },
  unauthorized: forgetSession,
  reference: restoredReference,
});

function storedCleanupEnabled() {
  try {
    return localStorage.getItem(cleanupStorageKey) !== "off";
  } catch {
    return true;
  }
}

function restoreSpeechTools() {
  try {
    if (localStorage.getItem(speechToolsStorageKey) === "on") cleanupSettings.hidden = quickEditSettings.hidden = false;
  } catch {
    // Use the current page defaults when storage is unavailable.
  }
  speechTools.checked = !cleanupSettings.hidden;
  document.querySelector("#draft-tools-enable").checked = speechTools.checked;
  cleanupEnabled.checked = speechTools.checked && storedCleanupEnabled();
}

function setSpeechTools(enabled) {
  speechTools.checked = document.querySelector("#draft-tools-enable").checked = enabled;
  cleanupSettings.hidden = quickEditSettings.hidden = !enabled;
  cleanupEnabled.checked = enabled && storedCleanupEnabled();
  try {
    localStorage.setItem(speechToolsStorageKey, enabled ? "on" : "off");
  } catch {
    // The visible choice still applies to the current page.
  }
  renderVocabulary();
}
speechTools.addEventListener("change", () => setSpeechTools(speechTools.checked));

function setSpeechOnline(enabled) {
  speechOnline.checked = enabled;
  try {
    localStorage.setItem(speechOnlineStorageKey, enabled ? "on" : "off");
  } catch {
    // The visible choice still applies to the current page.
  }
}
speechOnline.addEventListener("change", () => setSpeechOnline(speechOnline.checked));

function changeCleanup() {
  try {
    localStorage.setItem(cleanupStorageKey, cleanupEnabled.checked ? "on" : "off");
  } catch {
    // The choice still applies to this page when browser storage is unavailable.
  }
  renderVocabulary();
}

function draftSuggestion() {
  const corrected = suggestVocabulary(draft.value, vocabularyRules).text;
  return !cleanupSettings.hidden && cleanupEnabled.checked ? cleanSpeechText(corrected) : corrected;
}

function storedVocabulary() {
  try {
    const saved = localStorage.getItem(vocabularyStorageKey);
    if (saved !== null && !parseVocabulary(saved).error) return saved;
  } catch {
    // Suggestions still work when browser storage is unavailable.
  }
  return defaultVocabularyText;
}

function canEditDraft() {
  return !sending && !composing && (!pending || messageKey === "translationFailed");
}

function canCorrectDraft() {
  return canEditDraft() && !quickEdit?.locked();
}

function updateToolsButton() {
  const hasReview = !vocabularyReview.hidden || !vocabularyUndoButton.hidden;
  const recovery = !document.querySelector("#recent-recovery").hidden;
  const button = composerNode("input");
  const label = recovery ? "draftToolsRecovery" : hasReview ? "draftToolsReview" : "draftToolsOpen";
  composerNode("tools-label").textContent = language.text(label);
  button.dataset.review = String(hasReview || recovery);
  document.querySelector("#draft-tools-empty").hidden = hasReview || recovery || speechTools.checked;
}

function renderVocabulary() {
  const editable = canCorrectDraft();
  vocabularyUndoButton.hidden = !editable || !vocabularyUndo || draft.value !== vocabularyUndo.after;
  vocabularyReview.hidden = true;
  vocabularyApply.disabled = true;
  updateToolsButton();
  if (!editable) return;
  const suggestion = draftSuggestion();
  if (suggestion === draft.value) return;
  const tooLong = suggestion.length > (draft.maxLength > 0 ? draft.maxLength : 2000);
  vocabularyPreview.textContent = suggestion;
  vocabularyLimit.hidden = !tooLong;
  vocabularyReview.hidden = false;
  vocabularyApply.disabled = tooLong;
  updateToolsButton();
}

function renderVocabularyStatus() {
  vocabularyStatus.textContent = language.text(vocabularyStatusKey);
  if (vocabularyStatusLine) vocabularyStatus.textContent += ` (${language.text("vocabularyLine")} ${vocabularyStatusLine})`;
  vocabularyStatus.dataset.state = vocabularyStatusKey === "vocabularyInvalid" ? "error" : "ready";
}

function saveVocabulary() {
  const parsed = parseVocabulary(vocabularyEntries.value);
  vocabularyStatusLine = parsed.line ?? 0;
  if (parsed.error) {
    vocabularyStatusKey = "vocabularyInvalid";
  } else {
    vocabularyRules = parsed.rules;
    try {
      localStorage.setItem(vocabularyStorageKey, vocabularyEntries.value);
      vocabularyStatusKey = "vocabularySaved";
    } catch {
      vocabularyStatusKey = "vocabularyTemporary";
    }
    renderVocabulary();
  }
  renderVocabularyStatus();
}

function applyVocabulary() {
  if (!canCorrectDraft()) return;
  const suggestion = draftSuggestion();
  if (suggestion === draft.value || suggestion.length > (draft.maxLength > 0 ? draft.maxLength : 2000)) return;
  vocabularyUndo = { before: draft.value, after: suggestion, beforeReference: quickEdit.reference() };
  draft.value = suggestion;
  draftChanged();
}

function undoVocabulary() {
  if (!canCorrectDraft() || !vocabularyUndo || draft.value !== vocabularyUndo.after) return;
  draft.value = vocabularyUndo.before;
  quickEdit.setReference(vocabularyUndo.beforeReference ?? null);
  vocabularyUndo = null;
  draftChanged();
}

function draftChanged() {
  cancelSpeech();
  clearTextPreview();
  quickEdit?.draftChanged();
  if (messageKey === "translationFailed") pending = null;
  if (!pending) showMessage("");
  if (vocabularyUndo && draft.value !== vocabularyUndo.after) vocabularyUndo = null;
  saveDraft();
  renderForm();
}

function storedToken() {
  try {
    return sessionStorage.getItem(storageKey) || "";
  } catch {
    return "";
  }
}

function saveToken(value) {
  token = value;
  try {
    if (value) sessionStorage.setItem(storageKey, value);
    else sessionStorage.removeItem(storageKey);
  } catch {
    // This tab can still hold the session in memory.
  }
}

function restoreDraft() {
  try {
    const saved = JSON.parse(sessionStorage.getItem(draftKey));
    if (typeof saved?.text !== "string") return null;
    draft.value = typeof saved.originalDraft === "string" ? saved.originalDraft : saved.text;
    if (saved.reference?.token === token && Number.isSafeInteger(saved.reference.sequence) &&
        saved.reference.sequence > 0 && Number.isSafeInteger(saved.reference.revision) && saved.reference.revision > 0) {
      restoredReference = saved.reference;
    }
    if (token && saved.token === token && Number.isSafeInteger(saved.sequence) && saved.sequence > 0) {
      const restored = { sequence: saved.sequence, text: saved.text };
      if (saved.preserveWhitespace === true) restored.preserveWhitespace = true;
      if (saved.explicitText === true) restored.explicitText = true;
      if (saved.destination === "clipboard" || saved.destination === "inbox") restored.destination = saved.destination;
      return restored;
    }
  } catch {
    // The page can still be used when tab storage is unavailable.
  }
  return null;
}

function saveDraft() {
  try {
    const text = pending?.text ?? draft.value;
    if (text) {
      sessionStorage.setItem(draftKey, JSON.stringify({
        text,
        originalDraft: pending && pending.text !== draft.value ? draft.value : undefined,
        sequence: pending?.sequence,
        destination: pending?.destination,
        explicitText: pending?.explicitText,
        preserveWhitespace: pending?.preserveWhitespace,
        token: pending ? token : undefined,
        reference: quickEdit?.reference() ?? undefined,
      }));
    } else {
      sessionStorage.removeItem(draftKey);
    }
  } catch {
    // Keep the draft and pending send in memory for this page.
  }
}

function newToken() {
  const bytes = crypto.getRandomValues(new Uint8Array(24));
  return btoa(String.fromCharCode(...bytes)).replace(/\+/g, "-").replace(/\//g, "_");
}

const composerNode = name => document.querySelector("#sv-" + name);
const composerButtons = ["paste", "ocr", "clear"];
const destinationButtons = [["", "focus"], ["clipboard", "clipboard"], ["inbox", "inbox"]];
let translateOnPhone = false, sourceLanguage = "auto", targetLanguage = "";
let previewRequest = null, previewText = "", previewProblem = "";

function canSendTo(destination) {
  if (destination === "clipboard") return sessionDetails?.textClipboard === true && sessionDetails.input !== false;
  if (destination === "inbox") return sessionDetails?.textInbox === true;
  return sessionDetails?.input !== false;
}

function canComposeText() {
  return canSendTo("") || canSendTo("clipboard") || canSendTo("inbox");
}

function shouldTranslate() {
  if (sessionDetails?.translation) return translateOnPhone;
  return !textDestination && Boolean(sessionDetails?.output && sessionDetails.output !== "original");
}

function clearTextPreview() {
  previewRequest?.abort();
  previewRequest = null;
  previewText = previewProblem = "";
}

function translationTargets(source) {
  const catalog = sessionDetails?.translation;
  const allowed = catalog?.sources?.find(option => option.code === source)?.targets;
  return (catalog?.targets || []).filter(option => !option.unavailable && (source === "auto" || allowed?.includes(option.code)));
}

function renderLanguageChoices(node, choices, selected) {
  const rows = choices.map(option => [option.code, !language.english && option.nameVi || option.name]);
  const key = JSON.stringify(rows);
  if (node.dataset.options !== key) {
    node.replaceChildren(...rows.map(([code, name]) => {
      const option = document.createElement("option");
      option.value = code;
      option.textContent = name;
      return option;
    }));
    node.dataset.options = key;
  }
  node.value = selected;
}

function renderTextPreview(usable, word) {
  const catalog = sessionDetails?.translation;
  const active = Boolean(catalog && translateOnPhone);
  const editable = usable && canSendTo(textDestination) && !sending && !pending && !quickEdit?.locked();
  const sources = catalog?.sources || [];
  if (sourceLanguage !== "auto" && !sources.some(option => option.code === sourceLanguage)) {
    sourceLanguage = "auto";
    clearTextPreview();
  }
  const targets = translationTargets(sourceLanguage);
  if (catalog?.online && !targets.some(option => option.code === targetLanguage)) {
    targetLanguage = targets.find(option => option.code === sessionDetails.output)?.code || targets[0]?.code || "";
    clearTextPreview();
  }
  const source = composerNode("source-choice"), target = composerNode("output-choice");
  composerNode("legacy-source").hidden = composerNode("legacy-output").hidden = Boolean(catalog);
  source.hidden = target.hidden = !catalog;
  source.disabled = target.disabled = !(active && editable && catalog.online);
  source.setAttribute("aria-label", word("Ngôn ngữ nguồn", "Source language"));
  target.setAttribute("aria-label", word("Ngôn ngữ đích", "Target language"));
  renderLanguageChoices(source, [{code:"auto",name:word("Tự động","Auto")}, ...sources], sourceLanguage);
  // Without a translator on the PC there is no target to list. Say what happens
  // to the text instead of showing an empty box.
  if (targets.some(option => option.code === targetLanguage)) renderLanguageChoices(target, targets, targetLanguage);
  else renderLanguageChoices(target, [{code: "", name: active ? word("Chưa có", "None") : word("Giữ nguyên", "Original")}], "");
  const swap = composerNode("swap");
  swap.disabled = source.disabled || !translationTargets(targetLanguage).some(option => option.code === sourceLanguage);
  swap.setAttribute("aria-label", word("Đổi chiều dịch", "Swap languages"));
  composerNode("toggle").disabled = !catalog || !editable;
  const preview = composerNode("preview-button");
  preview.hidden = !active;
  preview.disabled = !active || !editable || !catalog.online || !targetLanguage || !draft.value.trim() ||
    composing || speechSession !== null || Boolean(previewRequest);
  preview.textContent = previewRequest ? word("Đang dịch…", "Translating…") : word("Xem bản dịch", "Preview translation");
  const result = composerNode("preview-result");
  result.hidden = !active || !previewText;
  result.textContent = previewText;
}

async function requestTextPreview() {
  if (composerNode("preview-button").disabled) return;
  if (document.activeElement === draft) draft.blur();
  const controller = new AbortController();
  clearTextPreview();
  previewRequest = controller;
  showMessage("");
  renderForm();
  try {
    const {status, data} = await request("/api/text/preview", {
      text: draft.value, source: sourceLanguage, target: targetLanguage, destination: textDestination,
    }, controller);
    if (previewRequest !== controller) return;
    if (status === 401) {
      forgetSession();
      showConnection("disconnected", "error");
      renderForm();
      return;
    }
    if (status === 200 && typeof data.text === "string" && data.text.trim() && data.text.length <= 2000) {
      previewText = data.text;
    } else {
      const problems = {
        translation_offline: "previewOffline", translation_busy: "previewBusy",
        too_many_segments: "previewTooManySegments", invalid_text: "previewInvalid", invalid_translation: "previewInvalid",
        permission_denied: "textDestinationDenied", unsupported_format: "formattedUnsupported",
      };
      previewProblem = problems[data.error] || "previewFailed";
    }
  } catch {
    if (previewRequest === controller) previewProblem = "previewFailed";
  } finally {
    if (previewRequest === controller) {
      previewRequest = null;
      renderForm();
    }
  }
}

function renderComposer(usable) {
  const word = (vi, en) => language.english ? en : vi;
  const enabled = usable && canComposeText() && canCorrectDraft();
  document.querySelector("#mode-rail").setAttribute("aria-label", word("Chế độ","Modes"));
  document.querySelector("#scan-thumb").setAttribute("aria-label", word("Chỉnh các trang","Edit pages"));
  document.querySelector("#page-screen-awake").title = word("Đóng thông báo","Dismiss");
  document.querySelector("#sys-lock").textContent = word("Khóa máy","Lock PC");
  document.querySelector("#sys-capture").textContent = word("Chụp MH","Capture");
  document.querySelector("#sys-sleep").textContent = word("Ngủ","Sleep");
  document.querySelector("#media-seek").setAttribute("aria-label", word("Tua bài","Seek"));
  document.querySelector("#trackpad-scroll").setAttribute("aria-label", word("Thanh cuộn","Scroll strip"));
  document.querySelector("#sv-delivery").setAttribute("aria-label", word("Dịch và gửi","Translate and send"));
  document.querySelector("#sv-destinations").setAttribute("aria-label", word("Khi tới máy tính","When it reaches the computer"));
  const computer = sessionDetails?.name || "PC";
  document.querySelector("#media-host").textContent = computer;
  const output = sessionDetails?.output;
  const translate = shouldTranslate();
  composerNode("toggle").checked = translate;
  composerNode("toggle").title = sessionDetails?.translation ? "" : word("Chọn ngôn ngữ đầu ra trên máy tính.", "Choose the output language on the computer.");
  composerNode("output").textContent = translate ? ({vi: "Tiếng Việt", en: "English"}[output] || output) : word("Giữ nguyên", "Original");
  composerNode("source").textContent = word("Tự động","Auto");
  composerNode("target").textContent = sessionDetails?.name ? word("tới ", "to ") + sessionDetails.name : "";
  composerNode("translate").textContent = word("Dịch trước khi gửi", "Translate before sending");

  composerNode("preview-title").textContent = textDestination && !translate
    ? word("Gửi bản gốc", "Send original")
    : word("Bản dịch · xem trước", "Translation · preview");
  composerNode("provider").textContent = translate ? "LibreTranslate" : word("Không dịch", "Original");
  composerNode("focus").textContent = word("Gõ vào ô đang trỏ","Type at cursor");
  for (const [destination, id] of destinationButtons) {
    const button = composerNode(id);
    button.disabled = !usable || !canSendTo(destination) || sending || pending !== null;
    button.setAttribute("aria-pressed", String(destination === textDestination));
  }
  document.querySelector("#ocr-to-text").disabled = !enabled || !sessionDetails?.documents || !document.querySelector("#scan-text").value;
  document.querySelector("#scan-edit").disabled = document.querySelector("#ocr-to-text").disabled;
  document.querySelector("#ocr-to-text").textContent = word("Văn bản", "Text");
  composerNode("inbox").textContent = word("Hộp nhận","Inbox");
  document.querySelector("#content-label").textContent = word("Gửi văn bản", "Text");
  const translationHint = document.querySelector("#sv-translation-hint");
  translationHint.hidden = !(translate || textDestination) || !usable || !feedback.hidden;
  translationHint.textContent = textDestination === "clipboard"
    ? word("Chép văn bản để dán trên PC.", "Copy text to paste on the PC.")
    : textDestination === "inbox" ? word("Lưu văn bản thành tệp .txt trong Hộp nhận trên PC.", "Save the text as a .txt file in the PC inbox.")
    : word("PC sẽ dịch khi bạn gửi. Chưa hỗ trợ xem trước bản dịch.", "Translation runs on the PC when you send. Preview is unavailable.");
  if (sessionDetails?.translation && translate) {
    const problem = previewProblem || (!sessionDetails.translation.online ? "previewOffline" : "");
    translationHint.textContent = problem ? language.text(problem) : "";
    translationHint.hidden = !usable || !problem;
  }
  translationHint.dataset.state = previewProblem ? "error" : "";
  renderTextPreview(usable, word);
  typingTarget.hidden = Boolean(textDestination) || translate || !usable || sessionDetails?.input === false || !feedback.hidden;
  const labels = [word("Dán","Paste"), word("Từ OCR","From OCR"), word("Xóa nội dung","Clear draft")];
  composerButtons.forEach((key, index) => {
    const action = composerNode(key);
    action.disabled = !enabled || (key === "clear" && !draft.value) ||
      (key === "ocr" && !sessionDetails?.documents && !document.querySelector("#scan-text").value);
    action.setAttribute("aria-label", labels[index]);
    action.querySelector("span").textContent = labels[index];
  });
}

let tipTimer;
function composerTip(text) {
  const tip = composerNode("tip");
  clearTimeout(tipTimer);
  tip.textContent = text;
  tip.hidden = !text;
  if (text) tipTimer = setTimeout(() => { tip.hidden = true; }, 4200);
}

function insertDraft(text, focus = true) {
  if (!canCorrectDraft() || !text || !canComposeText()) return;
  const from = draft.selectionStart ?? draft.value.length;
  const to = draft.selectionEnd ?? from;
  if (draft.value.length - to + from + text.length > draft.maxLength) {
    composerTip(language.english ? "The draft would exceed 2,000 characters." : "Bản nháp sẽ vượt 2.000 ký tự.");
    return;
  }
  draft.setRangeText(text, from, to, "end");
  draftChanged();
  if (focus) draft.focus();
}

document.querySelector("#media-mute-shortcut").addEventListener("click", () => {
  const control = document.querySelector("#media-mute");
  if (connected && connectionKey === "connected" && !control.disabled) control.click();
});
document.addEventListener("stathop-ocr-result", () => renderComposer(connected && connectionKey === "connected"));
document.querySelector("#scan-edit").addEventListener("click", () => document.querySelector("#ocr-to-text").click());
document.querySelector("#ocr-to-text").addEventListener("click", () => {
  if (document.querySelector("#ocr-to-text").disabled || !canCorrectDraft()) return;
  const value = document.querySelector("#scan-text").value;
  if (!value || (draft.value && !window.confirm(language.english ? "Insert OCR text at the cursor?" : "Chèn chữ OCR vào bản nháp tại con trỏ?"))) return;
  document.querySelector("#mode-text").click();
  insertDraft(value);
});
const toolsPanel = document.querySelector("#draft-tools");
composerNode("input").addEventListener("click", () => {
  if (composerNode("input").disabled || toolsPanel.open) return;
  cancelSpeech();
  if (document.activeElement === draft) draft.blur();
  toolsPanel.showModal();
  composerNode("input").setAttribute("aria-expanded", "true");
  renderForm();
});
document.querySelector("#draft-tools-enable").addEventListener("change", event => {
  setSpeechTools(event.target.checked);
  quickEditSettings.open = event.target.checked;
});
document.querySelector("#draft-tools-close").addEventListener("click", () => toolsPanel.close());
toolsPanel.addEventListener("close", () => {
  composerNode("input").setAttribute("aria-expanded", "false");
  renderSpeech();
  if (speechVisible() && !document.querySelector("#phone-settings").open) composerNode("input").focus();
});
for (const [destination, id] of destinationButtons) {
  const button = composerNode(id);
  button.addEventListener("click", () => {
    if (button.disabled) return;
    textDestination = destination;
    clearTextPreview();
    showMessage("");
    renderForm();
    if (!destination) draft.focus();
  });
}
composerNode("toggle").addEventListener("change", event => {
  translateOnPhone = event.target.checked;
  clearTextPreview();
  showMessage("");
  renderForm();
});
composerNode("source-choice").addEventListener("change", event => {
  sourceLanguage = event.target.value;
  clearTextPreview();
  renderForm();
});
composerNode("output-choice").addEventListener("change", event => {
  targetLanguage = event.target.value;
  clearTextPreview();
  renderForm();
});
composerNode("swap").addEventListener("click", () => {
  if (composerNode("swap").disabled) return;
  [sourceLanguage, targetLanguage] = [targetLanguage, sourceLanguage];
  clearTextPreview();
  renderForm();
});
composerNode("preview-button").addEventListener("click", requestTextPreview);
const talk = composerNode("talk");
let speechSession = null;
let speechStatus = "";
const speechVisible = () => !document.hidden && document.documentElement.dataset.composer === "true";
const canDictate = () => speechVisible() && !toolsPanel.open && !document.querySelector("#phone-settings").open &&
  connected && connectionKey === "connected" && canComposeText() && canCorrectDraft();
const speechAway = ["speechUnsupported", "speechLanguageMissing", "speechInsecure", "speechService"]; // The page cannot listen here.
const speechFallbacks = [...speechAway, "speechConsent", "speechPermission", "speechMicError", "speechNetwork", "speechFailed"];
const speechWords = composerNode("speech-words");
const speechAllow = composerNode("speech-allow");
const speechShortcut = composerNode("speech-shortcut");

function renderSpeech() {
  const mayStop = Boolean(speechSession?.recognizer) && speechStatus !== "speechFinishing";
  const label = mayStop ? "speechStop" : speechSession ? "speechWait" : "speechTalk";
  const status = composerNode("speech-status");
  const keyboard = composerNode("speech-keyboard");
  const app = composerNode("speech-app");
  talk.disabled = !canDictate() || (speechSession !== null && !mayStop);
  talk.setAttribute("aria-label", language.text(label));
  talk.setAttribute("aria-pressed", String(speechStatus === "speechListening"));
  talk.querySelector("span").textContent = language.text(label);
  const message = language.text(speechStatus === "speechInsecure" && appleMobile ? "speechInsecureApple" : speechStatus);
  if (status.textContent !== message) status.textContent = message;
  // Screen readers skip these words, or the microphone would hear them again.
  speechWords.textContent = speechSession?.transcript || "";
  speechWords.hidden = !speechWords.textContent;
  speechAllow.hidden = speechStatus !== "speechConsent";
  speechAllow.disabled = !canDictate();
  speechAllow.textContent = language.text("speechAllow");
  const feedback = composerNode("speech-feedback");
  const offered = keyboard.hidden && speechFallbacks.includes(speechStatus);
  feedback.hidden = !speechStatus;
  keyboard.hidden = !speechFallbacks.includes(speechStatus);
  keyboard.disabled = !canDictate();
  keyboard.textContent = language.text("speechKeyboard");
  app.hidden = appleMobile || !speechAway.includes(speechStatus);
  app.textContent = language.text("speechOpenApp");
  speechShortcut.hidden = !appleMobile || shareSetup.hidden || !speechAway.includes(speechStatus);
  speechShortcut.textContent = language.text("speechShortcut");
  if (offered) feedback.scrollIntoView?.({ block: "nearest" }); // On a small screen, the card scrolls.
}

function cancelSpeech() {
  const previous = speechSession;
  speechSession = null;
  speechStatus = "";
  try { previous?.recognizer?.abort(); } catch { /* The browser already ended the session. */ }
}

function stopSpeechWhenAway() {
  if (!speechSession || (speechSession.token === token && canDictate())) return;
  cancelSpeech();
  renderForm();
}

document.addEventListener("visibilitychange", stopSpeechWhenAway);
document.querySelector("#settings-open").addEventListener("click", stopSpeechWhenAway);
window.addEventListener("pagehide", cancelSpeech);
if (window.MutationObserver) {
  new window.MutationObserver(stopSpeechWhenAway).observe(document.documentElement,
    { attributes: true, attributeFilter: ["data-composer"] });
}

function speechError(error) {
  if (error === "not-allowed" || error === "service-not-allowed" || error === "NotAllowedError") {
    if (window.isSecureContext === false) return "speechInsecure";
    return error === "service-not-allowed" && appleMobile ? "speechService" : "speechPermission";
  }
  if (error === "network") return "speechNetwork";
  if (error === "audio-capture") return "speechMicError";
  if (error === "language-not-supported") return "speechLanguageMissing";
  if (error === "no-speech") return "speechEmpty";
  return "speechFailed";
}

function finishSpeech(session, status = "") {
  if (speechSession !== session) return;
  speechSession = null;
  if (!canDictate() || session.token !== token || draft.value !== session.draft) {
    speechStatus = "";
    renderForm();
    return;
  }
  const text = session.transcript;
  if (text) {
    const before = draft.value.slice(0, session.start);
    const after = draft.value.slice(session.end);
    const spaceBefore = /[^\s]$/u.test(before) && /^[\p{L}\p{N}]/u.test(text) ? " " : "";
    const spaceAfter = /^[\p{L}\p{N}]/u.test(after) ? " " : "";
    const inserted = spaceBefore + text + spaceAfter;
    if (before.length + inserted.length + after.length <= draft.maxLength) {
      draft.setRangeText(inserted, session.start, session.end, "end");
      draftChanged();
      status = "speechAdded";
    } else {
      status = "speechTooLong";
    }
  }
  speechStatus = status || "speechEmpty";
  renderForm();
}

// Some versions of Chrome on Android repeat all the words so far in every result.
function spokenText(results) {
  const parts = [];
  for (const result of Array.from(results)) {
    const text = result[0].transcript.trim();
    if (!text) continue;
    if (parts.length && text.toLowerCase().startsWith(parts.at(-1).toLowerCase())) parts.pop();
    parts.push(text);
  }
  return parts.join(" ");
}

// This says whether the phone can recognize the language without the internet.
async function offlineSpeech(Speech, lang) {
  try {
    return await Speech.available({ langs: [lang], processLocally: true }) === "available";
  } catch {
    return false;
  }
}

function openRecognizer(Speech, local) {
  const recognizer = new Speech();
  if (!local) return recognizer;
  if (!("processLocally" in recognizer)) return null;
  recognizer.processLocally = true;
  return recognizer.processLocally === true ? recognizer : null;
}

// Safari opens the microphone only in the same turn as the tap, so nothing may
// wait before start() there.
async function startSpeech() {
  const Speech = window.SpeechRecognition || window.webkitSpeechRecognition;
  const start = draft.selectionStart ?? draft.value.length;
  const speechLanguage = language.english ? "en-US" : "vi-VN";
  const session = { token, draft: draft.value, start, end: draft.selectionEnd ?? start, transcript: "" };
  speechSession = session;
  if (document.activeElement === draft) draft.blur();
  if (typeof Speech !== "function") {
    finishSpeech(session, "speechUnsupported");
    return;
  }
  // Chrome never opens the microphone for a page without HTTPS. Safari answers
  // for itself when the recognition starts.
  if (window.isSecureContext === false && !appleMobile) {
    finishSpeech(session, "speechInsecure");
    return;
  }
  let recognizer = null;
  try {
    if (typeof Speech.available === "function") {
      speechStatus = "speechChecking";
      renderForm();
      const local = await offlineSpeech(Speech, speechLanguage);
      if (speechSession !== session) return;
      if (!canDictate() || session.token !== token) { cancelSpeech(); renderForm(); return; }
      if (local) recognizer = openRecognizer(Speech, true);
    }
    if (!recognizer) {
      if (!speechOnline.checked) { finishSpeech(session, "speechConsent"); return; }
      recognizer = openRecognizer(Speech, false);
    }
    recognizer.lang = speechLanguage;
    recognizer.continuous = false;
    recognizer.interimResults = true;
    recognizer.onstart = () => {
      if (speechSession !== session || speechStatus === "speechFinishing") return;
      speechStatus = "speechListening";
      renderForm();
    };
    recognizer.onresult = event => {
      if (speechSession !== session || !canDictate()) return;
      session.transcript = spokenText(event.results);
      renderSpeech();
    };
    recognizer.onend = () => finishSpeech(session);
    recognizer.onerror = event => finishSpeech(session, speechError(event.error));
    session.recognizer = recognizer;
    speechStatus = "speechStarting";
    recognizer.start();
    renderForm();
  } catch (error) { finishSpeech(session, speechError(error.name)); }
}

function stopSpeech() {
  const session = speechSession;
  speechStatus = "speechFinishing";
  renderForm();
  try { session.recognizer.stop(); }
  catch (error) { finishSpeech(session, speechError(error.name)); return; }
  // Safari sometimes never says that it has stopped. Keep the words so far.
  setTimeout(() => {
    if (speechSession !== session) return;
    finishSpeech(session);
    try { session.recognizer.abort(); } catch { /* It had ended. */ }
  }, 4000);
}

talk.addEventListener("click", () => {
  if (talk.disabled || !canDictate()) return;
  if (speechSession?.recognizer) return stopSpeech();
  return startSpeech();
});
speechAllow.addEventListener("click", () => {
  if (speechAllow.disabled || !canDictate() || speechSession) return;
  setSpeechOnline(true);
  return startSpeech();
});
speechShortcut.addEventListener("click", () => {
  if (shareSetup.hidden) return;
  navigation.showSettings();
  shareSetup.open = true;
  shareSetup.scrollIntoView?.({ block: "start" });
  return prepareShare();
});
composerNode("speech-keyboard").addEventListener("click", () => {
  if (composerNode("speech-keyboard").disabled) return;
  cancelSpeech();
  draft.focus();
  renderForm();
});
composerNode("clear").addEventListener("click", () => {
  if (!canCorrectDraft()) return;
  draft.value = "";
  draftChanged();
});
composerNode("paste").addEventListener("click", async () => {
  const before = draft.value, currentToken = token;
  try {
    const text = await navigator.clipboard.readText();
    if (currentToken === token && before === draft.value && !composerNode("paste").disabled) insertDraft(text);
  } catch {
    draft.focus();
    composerTip(language.english ? "Press and hold the editor and select Paste." : "Chạm giữ trong ô soạn rồi chọn Dán.");
  }
});
composerNode("ocr").addEventListener("click", () => {
  const text = document.querySelector("#scan-text").value;
  if (!text) return document.querySelector("#mode-ocr").click();
  if (!draft.value || window.confirm(language.english ? "Insert OCR text at the cursor?" : "Chèn chữ OCR vào bản nháp tại con trỏ?")) insertDraft(text);
});

function renderForm() {
  const usable = connected && connectionKey === "connected";
  const showingDashboard = usable && useDashboard();
  if (homePage === "market" && !marketOffered) homePage = "board";
  const canCompose = canComposeText();
  if (usable && !pending && !draft.value && !canSendTo(textDestination)) {
    textDestination = destinationButtons.find(([destination]) => canSendTo(destination))?.[0] || "";
  }
  renderComposer(usable);
  draft.readOnly = (usable && !canCompose) || sending || quickEdit?.locked() || (pending !== null && messageKey !== "translationFailed");
  const awaitingPreview = Boolean(sessionDetails?.translation && translateOnPhone && !previewText);
  sendButton.disabled = !usable || (!pending && (!canSendTo(textDestination) || awaitingPreview)) ||
    sending || composing || speechSession !== null || quickEdit?.locked() || !draft.value.trim();
  sendButton.dataset.sending = String(sending);
  const sendKey = sending ? "sending" : pending ? "retry" : sessionDetails?.name ? "sendTo" : "send";
  const action = textDestination === "clipboard" ? (shouldTranslate() ? ["Chép bản dịch", "Copy translation"] : ["Chép vào Clipboard", "Copy to clipboard"])
    : textDestination === "inbox" ? (shouldTranslate() ? ["Lưu bản dịch vào Hộp nhận", "Save translation to inbox"] : ["Gửi vào Hộp nhận", "Send to inbox"])
    : shouldTranslate() ? ["Gửi bản dịch lên máy tính", "Send translation to PC"] : null;
  sendButton.textContent = action && !pending && !sending
    ? action[language.english ? 1 : 0]
    : language.text(sendKey).replace("{computer}", () => sessionDetails?.name || "");
  const number = new Intl.NumberFormat(language.english ? "en" : "vi");
  draftCount.textContent = number.format(draft.value.length) + (language.english ? " characters" : " ký tự");
  draft.placeholder = language.text("dictation");
  permissionNotice.hidden = !(usable && !canCompose && messageKey !== "inputDenied");
  reconnectButton.disabled = connectionCheck !== null;
  shareSetup.hidden = !usable || sessionDetails?.input === false;
  if (shareSetup.hidden && (!shareSettings.hidden || sharePrepare.disabled)) clearShareDetails();
  trackpad.update(Boolean(usable && sessionDetails?.trackpad));
  media.update(usable, Boolean(sessionDetails?.media));
  screenView.update({ usable, screen: sessionDetails?.screen, name: sessionDetails?.name });
  navigation.update({
    connected, images: sessionDetails?.images || sessionDetails?.documents,
    inbox: connected && sessionDetails?.inbox, trackpad: usable && sessionDetails?.trackpad, offline: connected && !usable,
    dashboard: showingDashboard, page: homePage, market: marketOffered, canDashboard: usable && sessionDetails?.dashboard,
    canType: usable && canCompose, media: usable && sessionDetails?.media,
    documents: usable && Boolean(sessionDetails?.documents),
    screen: usable && sessionDetails?.screen,
    pairingView: firstPairWelcome || (!sessionDetails && !draft.value && !pending && !usable),
  });
  if (speechSession && (!canDictate() || speechSession.token !== token)) {
    stopSpeechWhenAway();
    return;
  }
  dashboard.update(showingDashboard, sessionDetails?.name, homePage !== "board");
  calendar.update({ visible: showingDashboard && homePage === "calendar", ready: Boolean(usable && sessionDetails?.dashboard), paired: Boolean(sessionDetails) });
  market.update({ visible: showingDashboard && homePage === "market", ready: Boolean(usable && sessionDetails?.dashboard), paired: Boolean(sessionDetails) });
  presentation.update(usable, showingDashboard);
  renderVocabulary();
  quickEdit?.render();
  updateToolsButton();
  renderSpeech();
}

function renderConnection() {
  let text = language.text(connectionKey);
  const device = (language.english && sessionDetails?.deviceEn) || sessionDetails?.device || "";
  const computer = sessionDetails?.name || "";
  if (connectionKey === "connected" && sessionDetails) {
    text += " · " + computer + " · " + device;
    if (sessionDetails.input === false) text += language.english ? " · PC input disabled" : " · PC chưa cấp quyền nhập liệu";
  }
  if (connection.textContent !== text) connection.textContent = text;
  const confirming = connectionKey === "pairConfirm";
  const landing = connectionKey === "pairRequired" || (!sessionDetails && connectionKey === "connecting");
  const rescan = connectionKey === "qrExpired" || connectionKey === "disconnected";
  const lost = connectionKey === "offline" || connectionKey === "resumeRequired";
  const shortKey = landing ? "pairTitle" : rescan ? "rescanTitle" : lost ? "connectionLost" : connectionKey;
  connectionBadge.textContent = language.text(shortKey);
  connectionBadge.dataset.state = connectionKey === "connected" ? "ready" : lost || rescan ? "error" : "checking";
  computerName.textContent = computer;
  computerName.hidden = !computer;
  settingsConnection.textContent = text;
  settingsConnection.hidden = !computer;
  connectionCard.hidden = connectionKey === "connected" && !firstPairWelcome;
  connectionCard.dataset.state = firstPairWelcome ? "ready" : lost || rescan ? "error" : "";
  connectionTitle.textContent = language.text(connectionKey === "connecting" ? "connecting" : shortKey);
  const savedHint = presentation.inApp() ? "homeScreenHint" : "bookmarkHint";
  connectionDetail.textContent = connectionKey === "connected" ? language.text(showBookmarkHint ? savedHint : "target") :
    confirming ? language.text("pairConfirmDetail") :
    (landing && connectionKey !== "connecting" ? language.text("pairIntro") : lost || rescan ? text : "") +
    ((lost || rescan) && draft.value ? " " + language.text("draftKept") : "");
  const appNeedsPairing = presentation.inApp() && (connectionKey === "pairRequired" || rescan ||
    connectionKey === "offline" || connectionKey === "resumeRequired");
  appPairOrigin.textContent = location.origin;
  pairingSteps.hidden = connectionKey !== "pairRequired" || appNeedsPairing;
  appPair.hidden = !appNeedsPairing;
  pairConfirm.hidden = !confirming && connectionKey !== "pairRequired" && !rescan;
  pairConfirmLabel.textContent = language.text(confirming ? "pairConfirmLabel" : "pairTypedLabel");
  pairedDevices.hidden = !firstPairWelcome;
  pairedComputer.textContent = computer;
  pairedPhone.textContent = device;
  beginInput.hidden = !firstPairWelcome;
  beginInput.textContent = language.text(sessionDetails?.input === false ? "beginFeatures" : "beginInput");
  bookmarkSettings.hidden = !showBookmarkHint;
  rememberedHint.textContent = language.text(savedHint);
}

function showConnection(key, state, retry = false) {
  connectionKey = key;
  renderConnection();
  connection.dataset.state = state;
  reconnectButton.hidden = !retry;
}

function showMessage(key, state = "") {
  messageKey = key;
  message.dataset.state = state;
  renderMessage();
}

function renderMessage() {
  const key = messageKey;
  const title = {
    sent: "sentTitle", noFocus: "focusTitle", unconfirmed: "verifyTitle", uncertain: "verifyTitle",
    translationFailed: "translationTitle",
  }[key];
  feedback.hidden = !key;
  feedback.dataset.state = ["noFocus", "unconfirmed", "uncertain", "translationFailed", "translationReady"].includes(key)
    ? "warning" : message.dataset.state;
  feedbackTitle.hidden = !title;
  feedbackTitle.textContent = language.text(title);
  message.textContent = key === "sent" ? language.text("sentDetail") : language.text(key);
  sentPreview.hidden = key !== "sent" || !submittedPreview;
  sentPreview.textContent = key === "sent" ? submittedPreview : "";
}

function forgetSession() {
  connected = false;
  cancelSpeech();
  clearTextPreview();
  firstPairWelcome = false;
  inbox.update("");
  images.disconnect();
  scanner.update(0);
  trackpad.disconnect();
  screenView.show(false);
  saveToken("");
  quickEdit?.disconnect();
  clearShareDetails();
  if (pending) {
    if (!pending.explicitText) draft.value = pending.text;
    pending = null;
    saveDraft();
    showMessage("sessionLost", "error");
  }
  renderForm();
}

async function request(path, payload, controller = new AbortController()) {
  const sendingText = path === "/api/send" || path === "/api/recent/edit" || path.startsWith("/api/scan-text/");
  const timeout = setTimeout(() => controller.abort(), sendingText ? 25000 : 5000);
  const headers = {};
  const textBody = typeof payload === "string";
  if (token) headers.Authorization = "Bearer " + token;
  if (payload) headers["Content-Type"] = textBody ? "text/plain; charset=utf-8" : "application/json";
  try {
    const response = await fetch(path, {
      method: payload ? "POST" : "GET",
      body: textBody ? payload : payload ? JSON.stringify(payload) : undefined,
      headers,
      cache: "no-store",
      credentials: "omit",
      signal: controller.signal,
    });
    return { status: response.status, data: await response.json() };
  } finally {
    clearTimeout(timeout);
  }
}

function showShareStatus(key) {
  shareStatusKey = key;
  shareStatus.textContent = language.text(key);
}

let shareRevision = 0;
function clearShareDetails() {
  shareRevision++;
  shareSettings.hidden = true;
  shareLink.value = shareURL.value = shareDictation.value = shareAuth.value = "";
  showShareStatus("");
}

// Without a choice, this shows the code that the phone has.
async function prepareShare(lasting) {
  const pairedToken = token;
  if (!pairedToken || sharePrepare.disabled || shareSetup.hidden) return;
  const revision = shareRevision;
  sharePrepare.disabled = shareLasting.disabled = true;
  showShareStatus("");
  try {
    const { status, data } = await request("/api/share/link", lasting === undefined ? {} : { lasting });
    if (revision !== shareRevision || token !== pairedToken || shareSetup.hidden) return;
    if (status !== 200 || typeof data.link !== "string" || typeof data.url !== "string" ||
        typeof data.dictation !== "string" || typeof data.authorization !== "string") throw new Error("Share setup failed");
    shareLink.value = data.link;
    shareURL.value = data.url;
    shareDictation.value = data.dictation;
    shareAuth.value = data.authorization;
    shareLasting.checked = data.lasting === true;
    document.querySelector("#share-lasting-setting").hidden = data.canLast !== true;
    document.querySelector("#share-session-hint").hidden = data.lasting === true;
    shareSettings.hidden = false;
  } catch {
    if (revision === shareRevision && token === pairedToken) {
      if (lasting !== undefined) shareLasting.checked = !lasting; // The old code still works.
      showShareStatus("shareFailed");
    }
  } finally {
    sharePrepare.disabled = shareLasting.disabled = false;
  }
}

async function copyFieldSelection(input, start = 0, end = input.value.length) {
  input.focus();
  if (start === 0 && end === input.value.length) input.select();
  else input.setSelectionRange(start, end);
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(input.value.slice(start, end));
      return true;
    }
  } catch {
    // Leave the selection available for the browser's copy command.
  }
  try {
    return document.execCommand?.("copy") === true;
  } catch {
    return false;
  }
}

for (const button of document.querySelectorAll("[data-copy]")) {
  button.addEventListener("click", async () => {
    const input = document.getElementById(button.dataset.copy);
    showShareStatus(await copyFieldSelection(input) ? "shareCopied" : "shareSelect");
  });
}

function showAppPairIssue(key = "") {
  appPairIssue = key;
  appPairError.textContent = key ? language.text(key) : "";
}

function showPairWrong(left, key = left ? "pairConfirmWrong" : "") {
  pairWrong = left;
  pairProblem = key;
  pairConfirmError.textContent = key ? language.text(key).replace("{left}", left) : "";
}

// The form takes the number that confirms a scan, or the digits next to the QR
// code on a phone that opened this address by hand.
async function sendPairCode() {
  const digits = pairConfirmCode.value.replaceAll(" ", "");
  if (pairConfirm.hidden || connectionCheck || !/^\d{6}$/.test(digits)) return;
  if (pairWaiting) await connect(true, pairWaiting.appPairCode, digits);
  else await connect(true, "", "", digits);
}

const numericAddress = /^http:\/\/\d+(\.\d+){3}(:\d+)?$/;
const namedAddress = /^http:\/\/[a-z0-9-]+\.local(:\d+)?$/;

async function readAddresses(origin = "") {
  const controller = new AbortController();
  const timeout = setTimeout(() => controller.abort(), 2500);
  try {
    const response = await fetch(origin + "/api/address", { cache: "no-store", credentials: "omit", signal: controller.signal });
    return response.status === 200 && await response.json() || {};
  } catch {
    return {};
  } finally {
    clearTimeout(timeout);
  }
}

// The QR code opens the IP address, which every phone can reach. A phone that
// can also look up the PC's .local name moves there before it pairs, because a
// bookmark of the name still works after the router gives the PC another IP.
// Android 11 and older cannot, and stay here.
async function moveToName() {
  if (!numericAddress.test(location.origin) || rememberedPhone.available()) return false;
  const { name } = await readAddresses();
  if (!namedAddress.test(name)) return false;
  const { direct } = await readAddresses(name);
  if (direct !== location.origin) return false;
  movingToName = true;
  location.replace(name + "/" + (location.search || "") + location.hash);
  return true;
}

async function connect(interactive = false, appPairCode = "", digits = "", typedCode = "") {
  if (connectionCheck || movingToName || sending || (awaitingReconnect && !interactive)) return false;
  if (pairWaiting && !digits) {
    if (!interactive) return false;
    pairWaiting = undefined; // A new link replaces the pairing that was waiting.
    showPairWrong(0);
  }
  const check = new AbortController();
  connectionCheck = check;
  if (interactive && (connectionKey === "offline" || connectionKey === "resumeRequired")) showConnection("reconnecting", "", true);
  renderForm();
  try {
    const code = pairWaiting?.code || appPairCode || typedCode || location.hash.slice(1);
    const hasCode = Boolean(pairWaiting || typedCode) || /^[A-Za-z0-9_-]{22}$/.test(code);
    let pairedByQR = false;
    // A link explicitly pasted into the installed app must be tried, not
    // discarded behind an old session check that can fail while reconnecting.
    let result = token && !appPairCode && !pairWaiting ? await request("/api/session", undefined, check) : null;
    if (connectionCheck !== check) return;
    if (!result || result.status === 401) {
      if (!appPairCode && !pairWaiting) forgetSession();
      if (hasCode && !appPairCode && !typedCode && !pairWaiting && await moveToName()) return false;
      if (connectionCheck !== check) return false;
      if (hasCode) {
        const rememberKey = rememberedPhone.pairingKey();
        if (appPairCode && appPairAttempt?.code !== code) appPairAttempt = { code, token: newToken() };
        const pairToken = pairWaiting?.token || (appPairCode ? appPairAttempt.token : newToken());
        if (!appPairCode) saveToken(pairToken);
        const claim = { code, token: pairToken };
        if (rememberKey) claim.rememberKey = rememberKey;
        if (digits) claim.confirm = digits;
        result = await request("/api/pair", claim, check);
        if (connectionCheck !== check) return false;
        if (typedCode && result.status === 403 && result.data.error === "pair_code_wrong") {
          saveToken("");
          pairConfirmCode.value = "";
          showPairWrong(result.data.left);
          return false;
        }
        if (result.status === 202 || result.status === 403 && result.data.error === "pair_code_wrong") {
          pairWaiting = { code, token: pairToken, appPairCode };
          showPairWrong(result.status === 403 ? result.data.left : 0);
          pairConfirmCode.value = "";
          showConnection("pairConfirm", "");
          pairConfirmCode.focus?.();
          return false;
        }
        const waited = pairWaiting;
        pairWaiting = undefined;
        showPairWrong(0);
        pairedByQR = result.status === 200;
        if (pairedByQR && appPairCode) {
          forgetSession();
          saveToken(pairToken);
        }
        if (result.status === 410 && rememberKey && !waited) {
          if (!appPairCode) saveToken("");
          const retry = await rememberedPhone.reconnect(request, interactive, check);
          if (retry?.status === 200) result = retry;
          if (retry?.status === 401 && retry.data.error === "device_unknown") rememberedPhone.clear();
          if (retry?.status === 409 && retry.data.error === "resume_required") {
            awaitingReconnect = true;
            showConnection("resumeRequired", "", true);
            return false;
          }
        }
      } else {
        result = await rememberedPhone.reconnect(request, interactive, check);
        if (result?.status === 409 && result.data.error === "resume_required") {
          awaitingReconnect = true;
          showConnection("resumeRequired", "", true);
          return;
        }
        if (result?.status === 401 && result.data.error === "device_unknown") rememberedPhone.clear();
        if (!result || result.status === 401 || result.status === 404) {
          // Somebody typed the IP address. The name may know this phone already.
          // A Home Screen icon cannot leave its own address.
          if (!nameTried && !presentation.inApp()) {
            nameTried = true;
            if (await moveToName()) return false;
            if (connectionCheck !== check) return false;
          }
          showConnection("pairRequired", "");
          return;
        }
      }
    }

    if (result.status === 410) {
      if (appPairCode) {
        appPairAttempt = undefined;
        showAppPairIssue("appPairExpired");
      }
      forgetSession();
      if (typedCode) {
        pairConfirmCode.value = "";
        showPairWrong(0, "pairTypedExpired");
        showConnection("pairRequired", "");
        return false;
      }
      showConnection("qrExpired", "error");
      return false;
    }
    if (result.status !== 200) throw new Error("Connection check failed");
    if (connectionCheck !== check) return;
    if (typeof result.data.token === "string") saveToken(result.data.token);
    if (!token) throw new Error("Missing session token");
    if (Number.isSafeInteger(result.data.latencyProbe) && result.data.latencyProbe > 0) {
      void request("/api/session/latency", {probe: result.data.latencyProbe}).catch(() => {});
    }

    const firstConnection = !connected;
    connected = true;
    awaitingReconnect = false;
    showBookmarkHint = result.data.remembered === true;
    nextSequence = result.data.next;
    sessionDetails = result.data;
    showAppearance(result.data.style);
    if (pairedByQR && !useDashboard() && sessionDetails.input !== false && !draft.value && !pending) firstPairWelcome = true;
    images.update(sessionDetails.images, sessionDetails.documents);
    scanner.update(sessionDetails.documents?.maxBytes, sessionDetails.scanText);
    showConnection("connected", "ready");
    if (typedCode) pairConfirmCode.value = "";
    if (appPairCode) {
      appPairAttempt = undefined;
      appPairLink.value = "";
      showAppPairIssue();
    }
    if (location.hash) history.replaceState(null, "", "/" + (location.search || ""));
    // The main input is ready as soon as pairing succeeds. Optional recent-text
    // inspection must not delay focus or enablement of the send button.
    renderForm();
    inbox.update(sessionDetails.inbox ? token : "");
    if (firstConnection && sessionDetails.input === false && sessionDetails.inbox) navigation.showInbox();
    await quickEdit.refresh();
    return true;
  } catch {
    if (connectionCheck === check) {
      if (pairWaiting) {
        // Keep the number field: the pairing is still open on the PC.
        showPairWrong(0, "pairConfirmNetwork");
        showConnection("pairConfirm", "");
        return false;
      }
      if (typedCode) {
        showPairWrong(0, "pairConfirmNetwork");
        showConnection("pairRequired", "");
        return false;
      }
      if (appPairCode) showAppPairIssue("appPairNetwork");
      showConnection("offline", "error", true);
    }
    return false;
  } finally {
    if (connectionCheck === check) {
      connectionCheck = null;
      renderForm();
    }
  }
}

async function send() {
  if (sendButton.disabled) return;
  const destination = pending ? pending.destination || "" : textDestination;
  const explicit = pending ? pending.explicitText === true : Boolean(sessionDetails?.translation);
  const text = explicit && translateOnPhone ? previewText : draft.value;
  const formatted = !destination && (pending ? pending.preserveWhitespace === true : /[\r\n\t]/.test(text));
  if (formatted && !sessionDetails?.formattedText) {
    showMessage("formattedUnsupported", "error");
    return;
  }
  if (!pending && !explicit && formatted && sessionDetails?.output && sessionDetails.output !== "original") {
    showMessage("formattedTranslation", "error");
    return;
  }
  vocabularyUndo = null;
  if (!pending) {
    pending = { sequence: nextSequence, text };
    if (formatted) pending.preserveWhitespace = true;
    if (destination) pending.destination = destination;
    if (explicit) pending.explicitText = true;
  }
  saveDraft();
  sending = true;
  const check = connectionCheck;
  connectionCheck = null;
  check?.abort();
  renderForm();
  showMessage("");
  try {
    const submitted = pending;
    const { status, data } = await request("/api/send", pending);
    if (status === 401) {
      forgetSession();
      showConnection("disconnected", "error");
      return;
    }
    if (status === 403) {
      pending = null;
      if (destination === "clipboard") sessionDetails.textClipboard = false;
      else if (destination === "inbox") sessionDetails.textInbox = false;
      else sessionDetails.input = false;
      showMessage(destination ? "textDestinationDenied" : "inputDenied", "error");
      return;
    }
    if (status === 400) {
      pending = null;
      showMessage("invalidText", "error");
      return;
    }
    if (status !== 200 && status !== 409) throw new Error("Send outcome unknown");

    switch (data.result) {
      case "formatted_translation_unavailable":
        pending = null;
        showMessage("formattedTranslation", "error");
        return;
      case "translation_failed":
        showMessage("translationFailed", "error");
        return;
      case "translation_ready":
        showMessage("translationReady", "ready");
        return;
      case "processing":
        showMessage("processing", "ready");
        return;
    }
    pending = null;
    nextSequence = data.next;
    switch (data.result) {
      case "sent":
        quickEdit.sent(submitted.text, submitted.sequence);
        submittedPreview = submitted.text;
        draft.value = "";
        clearTextPreview();
        showMessage("sent", "ready");
        break;
      case "text_copied":
      case "text_saved":
        draft.value = "";
        clearTextPreview();
        quickEdit.draftChanged();
        showMessage(data.result === "text_copied" ? "textCopied" : "textSaved", "ready");
        break;
      case "text_clipboard_busy":
      case "text_copy_failed":
      case "text_save_failed":
      case "text_storage_limit": {
        const errors = {
          text_clipboard_busy: "textClipboardBusy", text_copy_failed: "textCopyFailed",
          text_save_failed: "textSaveFailed", text_storage_limit: "textStorageLimit",
        };
        showMessage(errors[data.result], "error");
        break;
      }
      case "no_focus":
        showMessage("noFocus", "error");
        break;
      case "blocked":
        showMessage("blocked", "error");
        break;
      default:
        showMessage(destination ? "textUncertain" : "uncertain", "error");
    }
  } catch {
    showMessage(destination ? "textUnconfirmed" : "unconfirmed", "error");
  } finally {
    sending = false;
    saveDraft();
    renderForm();
    await quickEdit.refresh();
  }
}

draft.addEventListener("input", draftChanged);
draft.addEventListener("compositionstart", () => {
  composing = true;
  cancelSpeech();
  clearTextPreview();
  renderForm();
});
draft.addEventListener("compositionend", () => {
  composing = false;
  renderForm();
});
sendButton.addEventListener("pointerdown", (event) => {
  // Keep the dock in place until the tap reaches the send button.
  if (document.activeElement === draft && document.documentElement.dataset.draftKeyboard === "true") event.preventDefault();
});
sendButton.addEventListener("click", send);
vocabularyApply.addEventListener("click", applyVocabulary);
vocabularyUndoButton.addEventListener("click", undoVocabulary);
vocabularySave.addEventListener("click", saveVocabulary);
cleanupEnabled.addEventListener("change", changeCleanup);
sharePrepare.addEventListener("click", () => prepareShare());
shareLasting.addEventListener("change", () => prepareShare(shareLasting.checked));
shareSetup.addEventListener("toggle", () => { if (!shareSetup.open) clearShareDetails(); });
document.querySelector("#phone-settings").addEventListener("close", clearShareDetails);
document.querySelector("#phone-settings").addEventListener("close", renderSpeech);
reconnectButton.addEventListener("click", () => connect(true));
pairConfirm.addEventListener("submit", event => {
  event.preventDefault();
  void sendPairCode();
});
appPair.addEventListener("submit", async event => {
  event.preventDefault();
  if (appPair.hidden || connectionCheck) return;
  let link;
  try { link = new URL(appPairLink.value.trim()); } catch { /* A complete QR link is required. */ }
  if (!link || !["http:", "https:"].includes(link.protocol) || link.pathname !== "/" || link.search ||
      link.username || link.password || !/^#[A-Za-z0-9_-]{22}$/.test(link.hash)) {
    showAppPairIssue("appPairInvalid");
    return;
  }
  if (link.origin !== location.origin) {
    // The icon can hold the name of this PC while the link has its IP address.
    const known = [link.origin, location.origin].every(origin => numericAddress.test(origin) || namedAddress.test(origin)) ?
      Object.values(await readAddresses()) : [];
    if (!known.includes(link.origin) || !known.includes(location.origin)) {
      showAppPairIssue("appPairDifferentAddress");
      return;
    }
  }
  showAppPairIssue();
  // Don't clear the link on network errors or copy it into the launch URL.
  await connect(true, link.hash.slice(1));
});
beginInput.addEventListener("click", () => {
  firstPairWelcome = false;
  renderConnection();
  renderForm();
  if (sessionDetails?.input === false && sessionDetails.inbox) navigation.showInbox();
  else navigation.beginText();
});
window.addEventListener("offline", () => {
  if (!connected) return;
  showConnection("offline", "error", true);
  renderForm();
});
window.addEventListener("online", () => connect());
window.addEventListener("hashchange", () => connect(true));
document.addEventListener("visibilitychange", () => {
  if (!document.hidden) connect();
});
setInterval(() => {
  if (!document.hidden && !awaitingReconnect && (connected || rememberedPhone.available())) connect();
}, 8000);
language.onChange(() => {
  renderForm();
  renderConnection();
  renderMessage();
  shareStatus.textContent = language.text(shareStatusKey);
  if (appPairIssue) showAppPairIssue(appPairIssue);
  showPairWrong(pairWrong, pairProblem);
  renderVocabularyStatus();
});
dashboard.recolor();
renderConnection();
if (pending) showMessage("unconfirmed", "error");
connect(true);
