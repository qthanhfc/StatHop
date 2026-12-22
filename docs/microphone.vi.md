# StatHop Mic qua Wi-Fi nội bộ (bản thử)

Có hai chế độ độc lập. Cả hai chỉ thu khi người dùng bấm nút. Không lưu âm thanh.

## 1. Dùng điện thoại làm micro Windows

1. Cài [VB-CABLE](https://vb-audio.com/Cable/) trên Windows nếu máy chưa có. Giữ thiết bị phát mặc định của Windows như cũ.
2. Trong StatHop trên Windows, mở **Điều khiển từ xa → Mic điện thoại → Tạo mã kết nối Mic**. Nếu Windows hỏi tường lửa, chỉ cho phép trên mạng riêng mà bạn tin cậy.
3. Mở **StatHop Mic → Mic cho PC** trên iPhone và chọn **Quét mã Mic**, hoặc dán liên kết vào app điện thoại. Sau đó bấm **Bật mic cho PC**. Mỗi mã dùng cho một kết nối và hết hạn sau 5 phút. Điện thoại và PC phải cùng mạng.
4. Trong ứng dụng họp hoặc ghi âm, chọn **CABLE Output** làm micro. Bộ nhận chỉ phát vào **CABLE Input**. Dùng nút **Dừng Mic** trên PC hoặc điện thoại để kết thúc. Khi muốn nối lại, tạo mã mới.

Không cần HTTPS, chứng chỉ cài trên điện thoại hay cloud. Âm thanh đi qua TCP mã hóa bằng TLS 1.3; điện thoại xác minh dấu vân tay từ QR trước khi gửi mã phiên. Không chia sẻ ảnh QR hoặc liên kết này. Android yêu cầu Android 10 trở lên cho mic trực tiếp.

## 2. Đọc vào bản nháp mà không mở bàn phím

- Trong app Android hoặc iPhone, mở mục **Văn bản** và bấm **Nói**. Micro tự bắt đầu sau khi cấp quyền; chữ xuất hiện trong bản nháp, không tự gửi. Chỉ dùng bộ nhận dạng ngoại tuyến của thiết bị; cần thiết bị có gói tiếng Việt ngoại tuyến (Android 12 trở lên).
- Để gửi, dùng **liên kết chia sẻ văn bản** được tạo trong SyncVoice, không dùng liên kết mic. Trên Android lưu liên kết ở màn hình chính của app. Trên iPhone dán liên kết vào mục Văn bản. Khi dùng HTTP LAN cho gửi chữ theo luồng chia sẻ cũ, chữ không được mã hóa như luồng mic; chỉ dùng mạng tin cậy.
- Nút **Nói** trên web dùng nhận dạng ngoại tuyến khi trình duyệt hỗ trợ. Khi thiếu hỗ trợ, **Mở StatHop Mic** đưa bạn đến mục Văn bản nếu app đã cài. Bạn có thể sao chép bản nháp từ app rồi dán lại vào tab Văn bản để dùng các công cụ chỉnh sửa trên web.

## Bản cài thử

- Windows: bản StatHop gộp có bộ nhận trực tiếp trong Điều khiển từ xa.
- Android: `StatHop-Android-debug.apk` (bản debug; không phải bản phát hành).
- iPhone: mã nguồn ở `mobile/ios`. Trên Mac có Xcode và XcodeGen, vào thư mục đó, chạy `xcodegen generate`, mở `SyncVoiceMic.xcodeproj`, chọn Signing Team và chạy trên iPhone. Chưa có IPA ký sẵn. Kiểm tra mic và nhận dạng ngoại tuyến trên thiết bị thật trước khi phát hành.

Bản thử không cài VB-CABLE, không thay thiết bị âm thanh mặc định và không tự ghi âm.
