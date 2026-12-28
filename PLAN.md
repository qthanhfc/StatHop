# Kế hoạch StatHop v0.1

StatHop cho phép người dùng đặt con trỏ nhập liệu trên máy tính, đọc một câu trên điện thoại, sửa nếu cần rồi chạm **Gửi** để chèn câu đó. Luồng đã chọn là mở trang web bằng QR trên Android và iPhone. Đề xuất làm bản máy tính đầu tiên cho Windows 11 x64.

## Trải nghiệm người dùng

1. Mở `StatHop.exe` trên PC. Ứng dụng hiện mã QR để ghép đôi. PC và điện thoại cần ở cùng mạng nội bộ và có thể kết nối trực tiếp với nhau.
2. Dùng camera điện thoại quét QR. Trang mở trong trình duyệt và hiện tên PC. Sau khi ghép đôi, cửa sổ QR trên PC thu về khay hệ thống.
3. Bấm vào vị trí muốn chèn chữ trên PC. Trên điện thoại, chạm ô soạn thảo, bật micro của bàn phím và đọc. Người dùng có thể sửa tên riêng hoặc dấu câu ngay tại đây. [Hướng dẫn Gboard](https://support.google.com/gboard/answer/2781851?co=GENIE.Platform%3DAndroid&hl=vi) · [Hướng dẫn Đọc chính tả trên iPhone](https://support.apple.com/guide/iphone/dictate-text-iph2c0651d2/ios)
4. Chạm **Gửi**. Ví dụ, nếu con trỏ đang nhấp nháy trong ô soạn email, câu sẽ được chèn vào thư nháp. Việc gửi email vẫn do người dùng quyết định. Điện thoại giữ kết nối để đọc tiếp câu sau.

## Thiết kế tối thiểu

| Phần | Cách thực hiện |
| --- | --- |
| Điện thoại | Một trang HTML/CSS/JavaScript với tên PC, trạng thái kết nối, ô soạn và nút **Gửi**. Bàn phím của điện thoại đảm nhiệm nhận dạng giọng nói. StatHop chỉ tiếp nhận văn bản người dùng chốt. Khả năng đọc ngoại tuyến tùy thiết bị, ngôn ngữ và cấu hình bàn phím. |
| Máy tính | Viết bằng Go, nhúng trang web vào một tệp thực thi. Menu ở khay hệ thống gồm **Ghép đôi**, **Ngắt kết nối**, **Thoát**. Khi nhận chữ, ứng dụng chạy nền để giữ nguyên tiêu điểm nhập liệu. [Go embed](https://pkg.go.dev/embed) |
| Kết nối | PC phục vụ trang web và nhận một yêu cầu HTTP cho mỗi lần bấm Gửi. QR chứa địa chỉ LAN và mã ghép đôi ngẫu nhiên, dùng một lần, hết hạn sau hai phút. Chỉ một điện thoại được kết nối tại một thời điểm. Ngắt kết nối hoặc thoát ứng dụng sẽ thu hồi phiên. |
| Chèn văn bản | Dùng Windows `SendInput` ở chế độ Unicode để chèn vào vị trí đang nhận bàn phím và giữ nguyên clipboard. Bản đầu gửi từng đoạn một dòng, chuẩn hóa ký tự xuống dòng thành khoảng trắng để tránh kích hoạt thao tác gửi trong ứng dụng chat. Phạm vi kiểm thử là ứng dụng chạy với quyền người dùng thông thường. [Microsoft KEYBDINPUT](https://learn.microsoft.com/en-us/windows/win32/api/winuser/ns-winuser-keybdinput) · [Microsoft SendInput](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-sendinput) |

### Quyền riêng tư và xử lý khi gửi lỗi

- Phạm vi v0.1 là Wi-Fi riêng đáng tin cậy. HTTP nội bộ giúp điện thoại mở QR trực tiếp, nhưng nội dung và thông tin phiên có thể bị đọc hoặc sửa trên đường truyền. Ghi rõ giới hạn này ở màn hình ghép đôi và README. PC chỉ mở dịch vụ trên giao diện mạng đã chọn. Mọi yêu cầu chèn chữ đều phải có phiên hợp lệ.
- StatHop xử lý bản nháp trong bộ nhớ và bỏ qua nội dung câu khi ghi log. Dịch vụ đọc chính tả của bàn phím có thể cần Internet tùy cấu hình. Quyền truy cập micro thuộc về bàn phím.
- Mỗi lần gửi có mã riêng. PC ghi nhận mã trong phiên trước khi chèn, để hai lần chạm hoặc một lần gửi lại cùng mã chỉ tạo một lần chèn. Điện thoại xóa bản nháp khi PC xác nhận Windows đã tiếp nhận đầy đủ thao tác nhập.
- Nếu mất Wi-Fi hoặc Windows chỉ tiếp nhận một phần thao tác nhập, điện thoại giữ nguyên câu. Khi kết quả chưa rõ, giao diện nhắc người dùng kiểm tra ô trên PC trước khi gửi tiếp. Ứng dụng không tự phát lại câu sau khi đổi phiên.

## Lộ trình và tiêu chí nghiệm thu

Ước tính 5 ngày làm việc cho một lập trình viên có sẵn máy Windows, Android và iPhone để kiểm thử.

| Mốc | Kết quả để chuyển sang bước tiếp theo |
| --- | --- |
| Ngày 1 · Kiểm tra đường đi của chữ | Dùng một nút thử trên điện thoại gửi câu “Tôi hẹn Hà lúc 8 giờ ở Đà Nẵng.” đến PC. Chèn đúng dấu và đúng vị trí giữa hai từ trong Notepad và ô nhập Chrome. |
| Ngày 2 · Hoàn tất luồng đọc và gửi | Quét QR bằng Android/Chrome và iPhone/Safari. Trên từng máy, đọc tiếng Việt, sửa một từ, chạm Gửi, rồi đọc câu tiếp theo. Không phải chạm lại vào PC giữa hai câu khi đích nhập vẫn giữ tiêu điểm. |
| Ngày 3 · Hoàn thiện ghép đôi và khôi phục | Kiểm tra QR hết hạn, thiết bị thứ hai, ngắt phiên, gửi hai lần, mất Wi-Fi ngay sau khi bấm Gửi. Thiết bị chưa ghép đôi bị từ chối, câu không bị chèn trùng và người dùng còn bản nháp khi kết quả chưa rõ. |
| Ngày 4 · Thử như người dùng mới | Tải và chạy tệp trên máy Windows sạch. Kiểm tra với Notepad, Word và ô soạn tin trên trình duyệt. Thử chuyển ô trước khi gửi. Mục tiêu là ghép đôi trong một phút và chèn câu ngắn trong một giây sau khi bấm Gửi trên Wi-Fi riêng. Ghi nhận kích thước tệp phát hành và RAM lúc chờ. |
| Ngày 5 · Đóng gói v0.1.0 | Chạy kiểm thử, tạo gói Windows x64 và hướng dẫn tải. Nhờ một người làm theo README từ lúc mở ứng dụng đến khi chèn được câu đầu tiên. |

## Chuẩn bị mã nguồn mở

- Đề xuất giấy phép MIT. Khi chủ dự án chốt giấy phép, đặt `LICENSE` ở thư mục gốc và giữ thông báo giấy phép cần thiết của các thư viện đi kèm. [Hướng dẫn cấp phép của GitHub](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/customizing-your-repository/licensing-a-repository)
- README nên bắt đầu bằng một GIF quay toàn bộ thao tác và nút tải bản Windows. Bên dưới là hướng dẫn ghép đôi, bật bàn phím tiếng Việt, xử lý khi hai thiết bị không nhìn thấy nhau, giới hạn quyền riêng tư và cách tự build.
- Dùng GitHub Actions để kiểm thử khi có pull request và đóng gói bản phát hành khi gắn thẻ phiên bản. GitHub Releases cung cấp tệp ZIP chứa `StatHop.exe` cùng mã SHA-256. GitHub phục vụ việc phân phối phần mềm, còn phiên nhập liệu diễn ra giữa điện thoại và PC.
