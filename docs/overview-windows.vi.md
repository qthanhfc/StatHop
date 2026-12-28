# StatHop Windows: Tổng quan

Màn hình Tổng quan hiển thị giờ của Windows, số điện thoại đang kết nối, mức dùng AI và trạng thái các ứng dụng Windows được ghim. Nút **Ghép điện thoại** và **Ảnh và tệp** vẫn mở luồng cũ.

- **Codex:** mở màn hình **Tổng quan** (hoặc bấm **Làm mới ngay**). StatHop đọc hạn mức và số token mà Codex App Server chính thức trả về cho tài khoản đang đăng nhập trên Codex CLI. Sau lần đọc thành công, khi Tổng quan đang mở, ứng dụng thử đọc lại mỗi 60 giây. Không tạo phiên AI hay gửi prompt. Nếu CLI cũ, chưa đăng nhập hoặc mất kết nối, dùng **Mở trang Usage**. Không dùng token này để suy ra credit, chi phí API hoặc hạn mức còn lại.
- **Claude Code:** bấm **Mở Claude Code có theo dõi** và chọn thư mục làm việc. StatHop mở một phiên CLI riêng; số liệu được gửi về máy khoảng mỗi 15 giây khi có hoạt động. Hoặc bật bộ nhận và sao chép lệnh sang một cửa sổ PowerShell mới nếu muốn kết nối thủ công. Không đổi cấu hình Claude Desktop hay các phiên khác. Trình thu chỉ nhận số liệu qua loopback, giữ tổng trong RAM và xóa khi tắt; không nhận nhật ký/prompt. Nếu tổ chức đã quản lý nơi xuất telemetry, dùng dashboard do tổ chức cung cấp, không thay cấu hình. Hạn mức gói xem ở trang Usage.
- **Ứng dụng Windows:** nhập tối đa tám tên tệp có đuôi .exe, ngăn cách bằng dấu phẩy, rồi bấm **Lưu danh sách .exe**. Trạng thái cho biết tiến trình có tồn tại, không đo thời gian anh thực sự dùng app. Mặc định: Code.exe, Docker Desktop.exe, Zalo.exe.

## Tổng quan trên điện thoại

Điện thoại có quyền **Xem Tổng quan** sẽ mở trang này sau khi ghép với StatHop trên Windows. Xoay ngang để xem bố cục ba cột. Đồng hồ, thời tiết và việc tính ngày dùng giờ Hà Nội. Pomodoro bắt đầu ở 25 phút, lưu tiến độ trên trình duyệt của điện thoại và đếm tối đa bốn phiên mỗi vòng. Có thể mở giao diện chức năng cũ bằng cách thêm `?view=features` vào địa chỉ StatHop.

Tổng quan yêu cầu trình duyệt giữ màn hình sáng khi đang hiển thị. Trên iPhone mở qua HTTP trong mạng nội bộ, chạm vào trang nếu Safari hiện lời nhắc. Chức năng tạm dừng khi bạn rời trang hoặc khóa điện thoại.

- **Thời tiết:** StatHop lấy dữ liệu Hà Nội từ [Open-Meteo](https://open-meteo.com/en/docs) trên máy tính khi điện thoại đang xem Tổng quan. UV là giá trị dự báo theo giờ. Dữ liệu được cung cấp theo CC BY 4.0. Điểm cuối miễn phí dành cho sử dụng phi thương mại.
- **GPU, nhiệt độ và quạt.** StatHop đọc tải GPU và VRAM từ driver AMD nếu có, đồng thời hỗ trợ các bản LibreHardwareMonitor có WMI. Nhiệt độ ưu tiên CPU Package cao nhất trong các CPU đọc được. Khi chỉ có cảm biến nhiệt độ GPU, thẻ ghi rõ nguồn. Tốc độ quạt là RPM cao nhất trong các cảm biến được đọc.
- **AI:** StatHop tự lấy thông tin Codex từ App Server. Với Claude, StatHop đọc gói và mốc đặt lại từ Claude Code CLI đã đăng nhập vào cùng tổ chức với Claude Desktop. Token và số yêu cầu được cộng từ nhật ký phiên trên máy này: Claude Code, Claude Desktop (`local-agent-mode-sessions`) và Codex (`~/.codex/sessions`). StatHop chỉ lấy số token và thời điểm, không lưu hay gửi nội dung. **Phiên** là phiên 5 giờ hiện tại, **Tuần** và **Yêu cầu** tính từ thứ Hai theo giờ Việt Nam. Mỗi lượt trả lời của model là một yêu cầu, và token gồm cả phần đọc từ bộ nhớ đệm. Nếu hạn mức cho thấy đã dùng nhưng máy này không có nhật ký trong tuần, bảng ghi **Không chạy trên máy này** thay vì hiện 0. Tổng token của Codex lấy số lớn hơn giữa tài khoản và nhật ký máy này. Hai thanh hạn mức hiển thị phần trăm còn lại trong cửa sổ 5 giờ và tuần. Thanh chuyển vàng dưới 30% và đỏ dưới 15%.

Các trường AI bổ sung có thể được ghi vào `%APPDATA%\StatHop\phone-ai-usage.json` bằng trình xuất số liệu trên PC. Tệp nhận ba khóa `claude`, `codex` và `antigravity`. Mỗi khóa nhận những trường sau:

| Trường | Giá trị |
| --- | --- |
| `updated` | Thời điểm lấy mẫu theo RFC 3339. Mẫu hết hạn sau 15 phút. |
| `plan` | Tên gói thực tế, ví dụ `Max 5×`, `Plus` hoặc `Pro`. |
| `fiveHours`, `week` | Đối tượng có `used` là phần trăm **đã dùng**, và `reset` là thời điểm đặt lại theo Unix giây. |
| `session`, `today`, `weekTokens`, `requests` | Token của phiên 5 giờ hiện tại, token hôm nay, token và số yêu cầu từ thứ Hai. |

Có thể bỏ qua trường chưa đo được. StatHop ưu tiên gói, quota và token có sẵn từ Codex App Server. Với Claude Code, trình xuất có thể lấy phần trăm đã dùng và thời điểm reset từ `rate_limits.five_hour` và `rate_limits.seven_day`. [Tài liệu Status Line của Claude Code](https://code.claude.com/docs/en/statusline#rate-limit-usage).

Với Antigravity, dùng cùng một nhóm model cho cả hai cửa sổ khi xuất số liệu. Tệp này chỉ chứa số liệu hiển thị. [Lệnh `/usage` của Antigravity](https://antigravity.google/docs/cli/commands/usage/).

## Số liệu hệ thống

- **CPU và RAM:** tải CPU lấy từ chênh lệch bộ đếm thời gian Windows; RAM là bộ nhớ vật lý đang dùng trên tổng bộ nhớ Windows báo.
- **Ổ đĩa:** dung lượng còn trống của từng ổ cục bộ loại fixed. Không hỏi ổ mạng hoặc ổ tháo rời.
- **Mạng:** nhận/gửi theo bộ đếm của card vật lý đang hoạt động. Đây là lưu lượng quan sát được, không phải tốc độ gói Internet và không chạy speed test.
- **Thời gian máy chạy và pin:** hiển thị pin khi Windows cung cấp số liệu; máy bàn không thấy dòng pin là bình thường.

Khi mở Tổng quan trên Windows hoặc trên điện thoại, CPU/RAM/mạng được lấy mẫu khoảng mỗi 2 giây và dung lượng ổ khoảng mỗi 10 giây. CPU và tốc độ mạng cần hai mẫu liên tiếp nên có thể chưa hiện ngay hoặc tạm trống lúc đổi mạng.

### Nhiệt độ CPU và RPM với LibreHardwareMonitor mới

Tải `LibreHardwareMonitor.zip` từ [LibreHardwareMonitor 0.9.6](https://github.com/LibreHardwareMonitor/LibreHardwareMonitor/releases/tag/v0.9.6) và cài [PawnIO bản chính thức](https://github.com/namazso/PawnIO.Setup/releases). Mở Windows PowerShell với quyền quản trị bằng tài khoản đang chạy StatHop, rồi cài bộ đọc.

```powershell
.\scripts\install-windows-hardware-sensors.ps1 `
  -ReleaseZip "$env:USERPROFILE\Downloads\LibreHardwareMonitor.zip" `
  -UserSid ([Security.Principal.WindowsIdentity]::GetCurrent().User.Value)
```

Bộ đọc tự chạy khi tài khoản đó đăng nhập Windows và cập nhật tệp cục bộ mỗi năm giây. Có thể dừng và tắt tác vụ **StatHop Hardware Monitor** trong Task Scheduler. Bộ đọc cài từ bản 1.0 trở về trước tên là **SyncVoice Hardware Monitor** và vẫn dùng được.

## Kết nối VPS

1. Trong StatHop trên Windows, vào **Tổng quan → VPS**.
2. Nhập `user@host` hoặc bí danh SSH đang dùng, ví dụ `vmass`.
3. Bấm **Lưu và kết nối**. Khi thẻ hiện **Đã kết nối**, số liệu cũng xuất hiện trên điện thoại đã ghép đôi.

StatHop dùng OpenSSH Client của Windows và khóa có sẵn trong cấu hình SSH hoặc `ssh-agent`. Nếu đây là lần đầu kết nối, đối chiếu dấu vân tay của máy chủ khi SSH trong Windows Terminal, sau đó quay lại StatHop. Ứng dụng lưu địa chỉ SSH, địa chỉ Prometheus và tùy chọn ổ đĩa trên PC. Cấu hình đang bật được dùng lại ngay khi mở StatHop. Bấm **Ngắt** để dừng cập nhật. [OpenSSH trên Windows](https://learn.microsoft.com/en-us/windows/terminal/tutorials/ssh), [xác minh khóa máy chủ của OpenSSH](https://man.openbsd.org/ssh_config#StrictHostKeyChecking).

### Chuẩn bị nguồn và dùng tùy chọn

- **Trên VPS:** Prometheus cần đọc được từ `127.0.0.1:9090` của VPS và có đúng một Node Exporter đang gửi dữ liệu trong job `node-exporter`. Tài khoản SSH cần quyền chuyển tiếp đến cổng này. Nếu Prometheus chạy trong Docker và chưa có cổng trên host, quản trị viên có thể cấu hình ánh xạ loopback `127.0.0.1:9090:9090` cho dịch vụ Prometheus. Giữ Prometheus trong mạng riêng. [Ánh xạ cổng Docker](https://docs.docker.com/engine/network/port-publishing/), [mô hình bảo mật của Prometheus](https://prometheus.io/docs/operating/security/).
- **Prometheus trên địa chỉ nội bộ khác hoặc ổ đĩa VPS:** Mở **Tùy chọn** để nhập địa chỉ và cổng Prometheus mà máy chủ SSH truy cập được, hoặc điểm gắn như `/` hay `/data`. Địa chỉ và cổng Prometheus mặc định là `127.0.0.1:9090`. Cổng SSH trống dùng cấu hình OpenSSH. Nếu địa chỉ IP của container thay đổi, cập nhật lại địa chỉ Prometheus đã lưu.
- **Có đường chuyển tiếp hoặc chỉ có mật khẩu SSH:** Chọn **Tùy chọn → Dùng cổng chuyển tiếp có sẵn trên PC**, nhập cổng rồi bấm **Lưu và kết nối**. Để tạo đường chuyển tiếp bằng Windows Terminal, sau khi xác minh khóa máy chủ, có thể chạy `ssh -N -L 127.0.0.1:19090:127.0.0.1:9090 user@host`. Giữ Terminal mở, rồi nhập `19090` trong StatHop. [Cú pháp chuyển tiếp OpenSSH](https://man.openbsd.org/ssh#L).

StatHop đọc mỗi phút khi Tổng quan mở. CPU và tốc độ mạng dùng cửa sổ hai phút. Biểu đồ tải tối đa 18 mẫu CPU gần nhất từ Prometheus, mỗi phút một mẫu. Thẻ hiển thị lần đọc cuối kèm trạng thái **Đã cũ** khi nguồn mất kết nối.

Khi để trống điểm gắn ổ đĩa, StatHop đọc ổ gốc `/`. Nếu Prometheus không có số liệu ping và SSH kết nối trực tiếp, StatHop đo thời gian mở kết nối TCP từ PC tới cổng SSH của VPS.

Trong chế độ SSH, có thể điền tên container nginx, Postgres, Redis và tên miền HTTPS trong **Tùy chọn**. StatHop dùng Python 3 trên VPS để đọc trạng thái Docker, kiểm tra PostgreSQL và Redis, và xác minh chứng chỉ TLS của tên miền qua cổng 443 trên chính VPS. Thẻ VPS hiển thị tên dịch vụ kèm chấm màu trạng thái. Tài khoản SSH cần có sẵn quyền đọc trạng thái các container này.

Với ping và chip dịch vụ, cấu hình nguồn đo trên VPS để ghi các gauge dưới đây vào một tệp `.prom` cho [Node Exporter textfile collector](https://github.com/prometheus/node_exporter#textfile-collector). Cập nhật tệp mỗi phút. StatHop bỏ qua probe quá ba phút tuổi.

| Gauge | Giá trị |
| --- | --- |
| `stathop_vps_probe_timestamp_seconds` | Thời điểm chạy bộ đo theo Unix giây. |
| `stathop_vps_ping_seconds` | Độ trễ của phép đo sang đích do quản trị viên chọn, theo giây. |
| `stathop_vps_nginx_up`, `stathop_vps_docker_up`, `stathop_vps_postgres_up`, `stathop_vps_redis_up` | 1 nếu kiểm tra dịch vụ thành công, 0 nếu thất bại. |
| `stathop_vps_docker_running_containers`, `stathop_vps_redis_memory_percent` | Số container đang chạy và phần trăm RAM Redis đã dùng so với giới hạn được cấu hình. |
| `stathop_vps_ssl_valid`, `stathop_vps_ssl_expiry_timestamp_seconds` | Kết quả kiểm tra chứng chỉ (1/0) và thời điểm hết hạn theo Unix giây. |

Bộ đo đã cài từ trước với tên `syncvoice_vps_…` vẫn đọc được, không cần sửa trên VPS.
