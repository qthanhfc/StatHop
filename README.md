# StatHop

**Tiếng Việt** · [English](docs/README.en.md)

SyncVoice đưa chữ bạn gõ hoặc đọc trên điện thoại vào ô đang soạn trên máy tính. Trên Windows, bạn còn có thể gửi ảnh và tài liệu hai chiều, quét nhiều trang thành PDF, hoặc dùng điện thoại để điều khiển chuột và âm lượng.

StatHop là tên mới của SyncVoice. Hướng dẫn tải dưới đây áp dụng cho bản đã phát hành SyncVoice **v0.8.3**. [Tải ZIP cho Windows](https://github.com/qthanhfc/sync-voice/releases/download/v0.8.3/SyncVoice-v0.8.3-windows-x64.zip) · [Xem các gói tải khác](https://github.com/qthanhfc/sync-voice/releases/tag/v0.8.3)

## Bắt đầu trên Windows

Bạn cần một máy Windows 10 hoặc 11 dùng bộ xử lý x64 và một điện thoại có camera. Nếu chưa biết máy thuộc loại nào, xem **Loại hệ thống** trong **Cài đặt Windows → Hệ thống → Giới thiệu**. Safari trên iPhone hoặc trình duyệt trên Android là đủ để dùng SyncVoice.

1. Trên máy tính, bấm **Tải ZIP cho Windows** ở đầu trang. Nhấp chuột phải vào tệp vừa tải, chọn **Giải nén tất cả** (*Extract All*), rồi mở thư mục đã giải nén.
2. Nhấp đúp vào **SyncVoice.exe**. Nếu vừa đổi sang bản mới, hãy nhấp phải biểu tượng SyncVoice cạnh đồng hồ và chọn **Thoát** bản đang chạy trước khi mở bản mới. Bấm mũi tên **^** cạnh đồng hồ nếu biểu tượng đang ẩn.
3. Kết nối điện thoại và máy tính vào cùng mạng nội bộ. Cách đơn giản nhất là cho cả hai dùng cùng Wi-Fi. Máy tính cắm dây mạng vào cùng bộ phát cũng có thể dùng được.
4. Mở **Camera** trên điện thoại, hướng vào mã QR trong cửa sổ SyncVoice rồi chạm vào liên kết hiện ra. Trên iPhone, mở liên kết trong Safari. Khi thấy **Đã kết nối**, kiểm tra tên máy tính rồi chạm **Bắt đầu nhập liệu**.

Nếu Windows hỏi quyền truy cập mạng, chọn **Mạng riêng** cho mạng bạn tin cậy. Nếu QR hết hạn, bấm **Tạo mã mới** trên PC rồi quét lại.

Windows cũng có thể hỏi quyền đổi DNS khi SyncVoice tự bật bộ lọc quảng cáo. [Cách bật và tắt bộ lọc](#chặn-quảng-cáo-trên-windows)

![Cửa sổ ghép đôi SyncVoice trên Windows, với mã QR ở giữa và nút Tạo mã mới ở dưới](docs/images/windows-pairing.jpg)

Khi thực hiện, hãy quét mã trong cửa sổ SyncVoice trên máy tính của bạn.

## Mở lại lần sau trên iPhone

1. Sau khi quét QR lần đầu bằng tab Safari thường, đợi dòng **Đã ghi nhớ điện thoại**. Mở menu trang của Safari, chọn **Thêm dấu trang** rồi lưu với tên **SyncVoice**. [Cách lưu và mở dấu trang trong Safari](https://support.apple.com/guide/iphone/bookmark-a-website-iph42ab2f3a7/ios)
2. Lần sau, mở dấu trang **SyncVoice** khi hai thiết bị cùng mạng. Điện thoại sẽ tự kết nối lại. SyncVoice mặc định bật **Khởi động cùng Windows** khi ghi nhớ điện thoại đầu tiên. Bạn có thể kiểm tra mục này bằng cách nhấp phải biểu tượng SyncVoice cạnh đồng hồ.

Sau khi đăng nhập Windows, SyncVoice chạy cạnh đồng hồ nếu mục trên được bật. Để ghép thêm máy, bấm **Ghép thêm điện thoại** trong cửa sổ SyncVoice rồi quét mã bằng điện thoại thứ hai. Để bỏ một máy khỏi danh sách, mở menu cạnh đồng hồ và chọn **Điện thoại đã ghi nhớ → Quên thiết bị**. Điện thoại đó sẽ cần QR mới. Nếu chỉ muốn tạm ngắt, dùng **Ngắt kết nối**.

### Mở bằng biểu tượng trên màn hình chính (bản thử StatHop)

Biểu tượng mở dưới dạng ứng dụng web không dùng chung dữ liệu ghép đôi với Safari. Sau khi thêm biểu tượng, hãy mở StatHop từ biểu tượng đó. Trên PC tạo QR mới, dùng Camera iPhone **sao chép liên kết thay vì mở liên kết**, rồi dán vào ô **Liên kết ghép đôi** trong app. Khi app báo đã ghi nhớ, những lần sau mở biểu tượng khi hai thiết bị cùng mạng.

Nếu biểu tượng không tải được trang hoặc địa chỉ hiện trong app khác địa chỉ của QR mới, mở QR hiện tại trong Safari để thêm lại biểu tượng từ đúng địa chỉ. Sau đó tạo một QR mới nữa để ghép trong app. Không dùng lại mã đã mở trong Safari. Không nhắn hoặc chia sẻ liên kết ghép đôi.

## Đưa chữ từ điện thoại vào máy tính

1. Trên máy tính, mở một ô có thể gõ chữ, chẳng hạn Notepad hoặc ô soạn chat. Bấm vào nơi bạn muốn chèn chữ.
2. Trên điện thoại, vào tab **Nhập liệu**. Chạm ô **Nội dung** rồi gõ, hoặc bấm biểu tượng micro trên bàn phím điện thoại để đọc.
3. Kiểm tra câu vừa hiện rồi bấm **Gửi tới [tên máy tính]** trên điện thoại. Chữ sẽ hiện ở con trỏ trên máy tính. Nếu đang soạn tin nhắn, bạn có thể xem lại rồi tự bấm gửi trong ứng dụng chat.

<img src="docs/images/phone-text.png" alt="Giao diện Nhập liệu trên điện thoại với nội dung mẫu và nút Gửi" width="370">

Nếu bàn phím iPhone chưa có micro, bật **Đọc chính tả** trong **Cài đặt → Cài đặt chung → Bàn phím** rồi chọn bàn phím tiếng Việt. Trên Android, dùng micro của bàn phím, chẳng hạn Gboard.

## Gửi ảnh và tài liệu hai chiều

### Từ điện thoại lên PC

Mở **Tệp → Gửi lên PC**, chạm **Chọn ảnh** hoặc **Chọn tài liệu** rồi tìm tệp cần gửi. Bạn có thể chọn ảnh JPG hoặc PNG và các tài liệu như PDF, Word, Excel hoặc PowerPoint.

| Bạn muốn | Thao tác |
| --- | --- |
| Lưu tệp trên PC | Bấm **Lưu vào …** trên điện thoại. Tên thư mục hiện ngay trên nút. Thư mục mặc định nằm trong **Ảnh → SyncVoice** trên PC. |
| Gắn vào ô chat Codex | Bấm vào ô soạn trên PC rồi chọn **Gắn vào ô chat** trên điện thoại. Kiểm tra tệp đã hiện trong bản nháp. |
| Đính kèm qua nút chọn tệp của ứng dụng | Mở hộp chọn tệp của ứng dụng trên PC và giữ hộp thoại đó ở trước. Trên điện thoại chọn **Gắn qua bộ chọn tệp**. Kiểm tra tên tệp SyncVoice đã điền rồi bấm **Mở** trên PC. Cách này dùng cho Claude, Antigravity, VS Code, Messenger và Zalo khi ứng dụng cho phép loại tệp đó. |

<img src="docs/images/phone-files.png" alt="Tab Ảnh trên điện thoại với tài liệu PDF mẫu và ba nút gửi vào chat, bộ chọn tệp hoặc thư mục" width="370">

Trên PC, mở **Đã nhận**, bấm vào tên tệp rồi chọn **Mở**, **Sao chép** hoặc **Lưu thành…**. Danh sách vẫn có khi mở lại SyncVoice và bạn có thể dùng lại tệp còn ở thư mục nhận. Để đổi nơi nhận tệp mới, mở **Cài đặt → Lưu trữ → Chọn thư mục nhận tệp…** trên Windows.

### Từ PC về điện thoại

1. Mở cửa sổ SyncVoice trên PC. Nếu có nhiều điện thoại đang kết nối, tích vào những máy cần nhận. Nếu chỉ có một máy, SyncVoice chọn sẵn máy đó.
2. Bấm **Chọn tệp…** hoặc kéo tệp vào khung **Kéo thả tệp để gửi về điện thoại**. Xem tiến độ ở tab **Đã gửi** trên PC.
3. Tệp tự xuất hiện trong **Tệp → Nhận từ PC** trên điện thoại. Để lưu tệp, chạm **Tải về**, rồi **Lưu vào Tệp** nếu nút này hiện ra. Để dọn danh sách, chạm **⋯** hoặc vuốt mục sang phải, rồi chọn **Xóa**.

![SyncVoice trên Windows với nút Chọn tệp và tài liệu PDF mẫu ở tab Đã nhận](docs/images/windows-files.jpg)

**Đã hiện trên điện thoại** nghĩa là người nhận thấy tệp trong danh sách. **Đã truyền đủ dữ liệu** nghĩa là điện thoại đã tải đủ tệp.

## Quét tài liệu thành PDF

1. Trên điện thoại, mở **Tệp → Gửi lên PC → Quét tài liệu**. Chạm **Chụp trang** để chụp từng trang hoặc **Chọn ảnh có sẵn** để nhập nhiều ảnh.
2. Kiểm tra ảnh xem trước. SyncVoice tìm mép giấy, chỉnh nghiêng và làm sáng nền để chữ dễ đọc hơn. Bạn có thể dùng **Chỉnh mép**, **Xoay 90°** hoặc **Lên / Xuống** trước khi ghép trang.
3. Chạm **Tạo PDF**. Tùy chọn **Nhận dạng chữ tiếng Việt** được bật sẵn để bạn có thể tìm kiếm và sao chép chữ trong PDF.
4. Chọn **Đưa PDF vào danh sách gửi**, sau đó lưu tệp vào PC hoặc gắn vào chat như với tài liệu khác. Nếu chỉ cần chữ, mở **Xem chữ OCR**, kiểm tra kết quả rồi chọn **Sao chép chữ** hoặc **Gắn chữ vào ô chat**. Với cách gắn chữ, đặt con trỏ trong ô soạn trên PC trước.

## Điều khiển máy tính bằng điện thoại

- **Chuột**. Rê một ngón để di chuyển con trỏ, chạm để bấm và rê hai ngón để cuộn.
- **Media**. Dùng **Phát / Tạm dừng**, **Bài trước**, **Bài sau** và nút tắt tiếng. Vuốt sang phải trong ô âm lượng để tăng tiếng, sang trái để giảm. Các nút chuyển bài phụ thuộc ứng dụng đang phát trên PC.
- **Mở ứng dụng**. Trên PC mở **Cài đặt → Ứng dụng Media → Chọn ứng dụng…**, tích các ứng dụng muốn dùng rồi **Lưu**. Trên điện thoại, mở tab **Media** và chạm tên ứng dụng để mở trên PC.
- **Giữ màn hình sáng**. Trên điện thoại, mở **Cài đặt** của SyncVoice và bật **Giữ màn hình sáng** khi muốn dùng lâu.

## Chặn quảng cáo trên Windows

Mặc định, bộ lọc tự bật khi bạn mở SyncVoice và máy đã có mạng. Nếu Windows hiện hộp xác nhận quyền đổi DNS, chọn **Có** (*Yes*). Sau đó, cứ mở trang như bình thường. SyncVoice tự lọc các tên miền quảng cáo đã biết khi trang tải.

Nhấp phải biểu tượng SyncVoice cạnh đồng hồ và chọn **Chặn quảng cáo…** để xem trạng thái. Nếu bạn đã bỏ qua hộp xác nhận quyền, bấm **Thử bật lại**.

- **Tắt** khôi phục DNS ban đầu của Windows và giữ bộ lọc ở trạng thái tắt cả khi mở lại SyncVoice. Chọn **Bật** khi bạn muốn dùng lại chế độ tự bật.
- **Tạm dừng 15 phút** giúp bạn thử một trang đang gặp lỗi. Bộ lọc tự tiếp tục sau 15 phút. Bạn cũng có thể bấm **Tiếp tục chặn** sớm hơn.
- **Danh sách cho phép** dùng cho ngoại lệ. Nhập mỗi tên miền trên một dòng, chẳng hạn `example.com`, rồi bấm **Lưu danh sách**.

SyncVoice hiển thị số truy vấn quảng cáo đã chặn trong phiên. Một số quảng cáo dùng chung tên miền với nội dung video, như trên YouTube, vẫn có thể xuất hiện.

### Chia sẻ bộ lọc qua Wi-Fi cho iPhone

Bản thử `v0.8.4-wifi-dns-dev` có thể dùng bộ lọc DNS của PC cho iPhone trong cùng mạng riêng. Bạn vẫn ghép QR như bình thường và chỉ cần chỉnh DNS cho Wi-Fi đó một lần khi địa chỉ PC giữ nguyên.

1. Trên PC, nhấp phải SyncVoice cạnh đồng hồ, chọn **Chặn quảng cáo… → Chia sẻ bộ lọc qua Wi-Fi… → Bật chia sẻ**. Nếu Windows hỏi, chọn **Có** để cho phép truy vấn DNS trong mạng riêng. Ghi lại địa chỉ DNS SyncVoice hiển thị.
2. Trên iPhone, mở **Cài đặt → Wi-Fi**, bấm **ⓘ** cạnh tên mạng đang dùng, rồi chọn **Định cấu hình DNS → Thủ công**. Nếu trước đó đã đặt DNS bằng tay, ghi lại các địa chỉ cũ.
3. Trong **Máy chủ DNS**, thay các địa chỉ hiện có bằng địa chỉ SyncVoice hiển thị rồi bấm **Lưu**. Mở Safari và tải lại trang. Hộp chia sẻ trên PC đếm riêng số truy vấn quảng cáo đã chặn qua Wi-Fi. [Hướng dẫn chỉnh DNS trên iPhone](https://developers.cloudflare.com/1.1.1.1/setup/ios/#configure-1111-manually)

Bạn có thể đóng hộp cài đặt và để SyncVoice chạy ở khay. **Tạm dừng** và **Danh sách cho phép** cũng áp dụng cho Wi-Fi. Trước khi dừng chia sẻ, thoát SyncVoice hoặc cho PC ngủ, đặt DNS iPhone về **Tự động** hoặc khôi phục địa chỉ bạn đã ghi. Nếu muốn dùng lại ngay sau khi mở SyncVoice, bật chia sẻ trước. Khi địa chỉ PC đổi, cập nhật địa chỉ trong cài đặt Wi-Fi của iPhone. Cách này áp dụng cho Wi-Fi đã cấu hình. Quảng cáo dùng chung tên miền với video YouTube vẫn có thể hiện.

### Lọc quảng cáo YouTube trong Chrome

Bản thử `v0.8.4-youtube-dev` kèm tiện ích Chrome dành riêng cho YouTube.

1. Giải nén gói Windows. Trong SyncVoice, mở **Chặn quảng cáo… → Mở thư mục tiện ích YouTube cho Chrome…** để tìm thư mục `youtube-filter`.
2. Trên Chrome, mở `chrome://extensions`, bật **Chế độ dành cho nhà phát triển**, chọn **Tải tiện ích đã giải nén**, rồi chọn thư mục `youtube-filter`. [Hướng dẫn của Chrome](https://developer.chrome.com/docs/extensions/get-started/tutorial/hello-world#load-unpacked)
3. Tải lại tab YouTube. Tiện ích ẩn các ô tài trợ đã nhận diện. Khi trình phát nhận diện một đoạn quảng cáo, tiện ích ẩn hình, tắt tiếng và bấm **Bỏ qua** lúc nút xuất hiện. Hình và tiếng trở lại khi video tiếp tục.

Với quảng cáo bắt buộc, bạn có thể vẫn phải chờ hết đoạn. Nếu YouTube phát quảng cáo như một phần của nội dung và trình phát không báo trạng thái quảng cáo, quảng cáo đó vẫn có thể xuất hiện. Bạn quản lý tiện ích trong **Tiện ích** của Chrome.

## Khi gặp lỗi

| Bạn thấy gì? | Hãy thử |
| --- | --- |
| Điện thoại không mở được trang | Kiểm tra SyncVoice đang chạy và cả hai thiết bị cùng Wi-Fi hoặc cùng bộ phát. Nếu PC có nhiều mạng, chọn đúng mạng ở **Mạng PC đang dùng**. Mạng khách có thể chặn hai thiết bị kết nối với nhau. |
| Dấu trang Safari không nối lại | Kiểm tra bạn đã đăng nhập Windows, SyncVoice đang chạy và đang mở Safari bằng tab thường. Nếu mạng không mở được địa chỉ `.local`, trên PC chọn **Điện thoại đã ghi nhớ → Chuyển sang mã QR dùng IP**. Quét mã mới và lưu lại dấu trang. Dấu trang dùng IP cần địa chỉ máy tính giữ nguyên. Nếu Safari đã xóa dữ liệu trang, hãy quét QR mới. |
| Chữ hoặc tệp chưa vào ô soạn | Bấm lại đúng ô soạn trên PC rồi kiểm tra trước khi gửi lại. Với bộ chọn tệp, nếu đường dẫn chưa được điền, dùng **Mở vị trí tệp vừa nhận** trong menu SyncVoice để tìm tệp và tự đính kèm. |
| Tệp chưa xuất hiện trên điện thoại | Kiểm tra trên PC đã chọn đúng điện thoại. Mở **Tệp → Nhận từ PC**. Nếu ứng dụng vừa khởi động lại và lượt gửi cũ còn dở, chọn tệp để gửi lại. |
| Chọn ảnh HEIC mà ứng dụng chưa nhận | Gửi bản JPG của ảnh hoặc dùng **Chọn ảnh có sẵn** trong **Quét tài liệu** nếu muốn tạo PDF. |

Bạn có thể gửi chữ và tệp qua mạng nội bộ khi mất Internet, miễn hai thiết bị vẫn kết nối được với nhau. Chế độ QR mặc định dùng HTTP, phù hợp với mạng riêng tin cậy. Việc đọc giọng nói do bàn phím điện thoại xử lý và có thể cần Internet.

## Dùng trên macOS hoặc Linux

Trên **macOS 13 trở lên**, chọn gói cho Apple Silicon hoặc Intel, giải nén và mở **SyncVoice.app**. Nếu thấy **Cho phép nhập liệu**, bấm vào đó rồi cấp quyền **Trợ năng** cho SyncVoice. Trên **Linux**, dùng gói phù hợp với máy rồi xem cách chạy và cài công cụ nhập chữ. Cả hai hệ điều hành mở bảng điều khiển để hiện QR trong trình duyệt máy tính. [Quyền Trợ năng trên macOS](https://support.apple.com/guide/mac-help/allow-accessibility-apps-to-access-your-mac-mh43185/mac) · [Thiết lập Linux](docs/advanced.md#linux-desktop-setup)

## Tìm hiểu thêm

- [Cách dùng từ điển, dịch tự động và gửi chữ từ ứng dụng khác](docs/advanced.md#optional-workflows)
- [Cách chạy từ mã nguồn, tạo APK và đóng gói](docs/advanced.md#build-from-source)
- [Ghi chú phát hành v0.8.3](docs/releases/v0.8.3.md)
- [Giấy phép MIT](LICENSE)
