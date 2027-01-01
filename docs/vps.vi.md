# Theo dõi VPS

[English](vps.md)

StatHop trên Windows hiện CPU, RAM, ổ đĩa, tốc độ mạng và độ trễ của các máy chủ, trên máy tính và trên điện thoại. Chỉ nhập địa chỉ IP thì chưa đủ. Cần chuẩn bị hai thứ:

- **Khóa SSH.** StatHop đăng nhập bằng khóa trên máy tính của bạn và không có ô nhập mật khẩu.
- **Prometheus và Node Exporter trên VPS.** Node Exporter đo máy chủ, Prometheus lưu số liệu, còn StatHop đọc số liệu đó qua SSH.

| Bước | Làm ở đâu | Việc cần làm |
| --- | --- | --- |
| [1](#1-đưa-khóa-ssh-lên-vps) | PowerShell trên máy tính | Đưa khóa SSH lên VPS |
| [2](#2-cài-bộ-đo-trên-vps) | VPS | Cài bộ đo |
| [3](#3-thêm-vps-vào-stathop) | StatHop | Thêm VPS |

Trong mọi lệnh, thay `USER` bằng tài khoản trên VPS, thường là `root`, và `SERVER_IP` bằng địa chỉ IP của VPS. Nếu SSH không dùng cổng 22, viết `ssh -p CỔNG` thay cho `ssh`.

## 1. Đưa khóa SSH lên VPS

Mở **PowerShell** trên máy tính và tạo khóa. Nếu bạn đã có khóa, lệnh này không làm gì cả.

```powershell
if (!(Test-Path "$env:USERPROFILE\.ssh\id_ed25519.pub")) { ssh-keygen -t ed25519 }
```

Bấm Enter ở mọi câu hỏi. Để trống mật khẩu của khóa (passphrase), vì StatHop không gõ thay bạn được. Ai dùng được khóa này đều đăng nhập được vào VPS, nên hãy giữ tệp khóa trên máy của bạn. Nếu muốn đặt mật khẩu cho khóa, hãy thêm khóa vào `ssh-agent`.

Gửi khóa lên VPS:

```powershell
type $env:USERPROFILE\.ssh\id_ed25519.pub | ssh USER@SERVER_IP "mkdir -p ~/.ssh && chmod 700 ~/.ssh && (echo; tr -d '\r') >> ~/.ssh/authorized_keys && chmod 600 ~/.ssh/authorized_keys"
```

Lần đầu, SSH hỏi bạn có tin máy chủ này không. So dấu vân tay với trang quản lý VPS, nếu nhà cung cấp có hiện. Gõ `yes`, rồi nhập mật khẩu của VPS.

Kiểm tra lại:

```powershell
ssh -o BatchMode=yes USER@SERVER_IP "echo OK"
```

Phải hiện `OK` mà không hỏi gì. Khi bước này chưa được thì StatHop cũng chưa kết nối được.

## 2. Cài bộ đo trên VPS

Các bước này dành cho **Ubuntu và Debian**. Nếu VPS đã chạy Prometheus, hãy xem [VPS đã có Prometheus](#vps-đã-có-prometheus).

Đăng nhập vào VPS:

```powershell
ssh USER@SERVER_IP
```

Sao chép cả khối dưới đây, dán vào rồi bấm Enter:

```bash
(
set -e
if [ -e /etc/prometheus ] || sudo ss -ltn | grep -qE ':(9090|9100)\s'; then
  echo "Stopped: Prometheus, or a program on port 9090 or 9100, is already here."; exit 1
fi
sudo apt-get update
sudo mkdir -p /etc/prometheus
sudo tee /etc/prometheus/prometheus.yml >/dev/null <<'EOF'
global:
  scrape_interval: 15s
scrape_configs:
  - job_name: node-exporter
    static_configs:
      - targets: ['127.0.0.1:9100']
EOF
echo 'ARGS="--web.listen-address=127.0.0.1:9090"' | sudo tee /etc/default/prometheus >/dev/null
echo 'ARGS="--web.listen-address=127.0.0.1:9100"' | sudo tee /etc/default/prometheus-node-exporter >/dev/null
sudo env NEEDRESTART_MODE=l apt-get install -y --no-install-recommends \
  -o Dpkg::Options::=--force-confold prometheus prometheus-node-exporter
echo "Done. Wait one minute, then check."
)
```

Khối lệnh tự dừng và không thay đổi gì nếu thấy VPS đã có Prometheus, hoặc có chương trình đang dùng cổng 9090 hay 9100. Khi đó màn hình hiện dòng `Stopped: …`.

Chờ một phút rồi kiểm tra:

```bash
promtool query instant http://127.0.0.1:9090 up
sudo ss -ltn | grep -E ':(9090|9100)'
```

- Dòng đầu phải có `job="node-exporter"` và `=> 1`.
- Cả hai cổng phải bắt đầu bằng `127.0.0.1`, nghĩa là chỉ chính VPS mở được. Nếu thấy `*:9090` hoặc `0.0.0.0:9090`, chạy `sudo systemctl restart prometheus prometheus-node-exporter` rồi kiểm tra lại.

### Có ảnh hưởng tới ứng dụng đang chạy không?

Khối lệnh thêm hai dịch vụ nhỏ, không sửa ứng dụng, cơ sở dữ liệu, container hay máy chủ web của bạn. Nó cũng yêu cầu Ubuntu không tự khởi động lại dịch vụ khác trong lúc cài. Khi chạy thử trên Ubuntu 24.04, hai dịch vụ dùng khoảng 66 MB RAM lúc mới chạy. Bạn nên có khoảng 200 MB RAM và vài trăm MB ổ đĩa trống. Prometheus tự xóa số liệu sau 15 ngày.

Với VPS quan trọng, hãy tạo snapshot trước khi cài.

## 3. Thêm VPS vào StatHop

1. Mở **Nguồn dữ liệu** và tìm mục **VPS từ xa**.
2. Bấm **Thêm VPS** trước tiên. Biểu mẫu có thể đang hiện một VPS bạn đã lưu, và khi lưu lại, bạn sẽ ghi đè lên VPS cũ đó.
3. Nhập **Host / IP** và **Người dùng**. Để trống **Cổng SSH** nếu là 22, và không cần mở **Tùy chọn nâng cao**.
4. Bấm **Kiểm tra kết nối**, rồi **Lưu và kết nối**.

![Biểu mẫu Thêm VPS với tên hiển thị, địa chỉ IP và người dùng root](images/vps/form-vi.png)

VPS đã sẵn sàng khi trạng thái là **Trực tuyến**:

![Danh sách máy chủ có một VPS đang trực tuyến, kèm CPU, RAM và ping](images/vps/connected-vi.png)

StatHop đọc số liệu mỗi phút. Làm lại ba bước này cho mỗi VPS mới. Khóa ở bước 1 dùng chung được cho mọi VPS.

## Nếu chưa kết nối được

StatHop hiện lý do ngay dưới biểu mẫu.

| StatHop báo | Cần làm |
| --- | --- |
| Cài OpenSSH Client… | Trong Windows, mở **Cài đặt**, tìm **Tính năng tùy chọn** và thêm **OpenSSH Client** |
| Xác minh khóa máy chủ… | Chạy `ssh USER@SERVER_IP` một lần trong PowerShell và gõ `yes`. Nếu SSH cảnh báo khóa **đã thay đổi** mà bạn không cài lại VPS, hãy hỏi nhà cung cấp trước |
| SSH chưa nhận khóa đăng nhập… | Kiểm tra ô **Người dùng**, rồi làm lại [bước 1](#1-đưa-khóa-ssh-lên-vps) |
| OpenSSH từ chối quyền trên tệp khóa riêng… | Tài khoản Windows khác đọc được tệp khóa. Bỏ quyền của họ trong **Properties → Security** của tệp |
| Không kết nối được SSH… | Kiểm tra IP, cổng SSH, tường lửa, và VPS có đang bật không |
| Kiểm tra Prometheus trên VPS tại 127.0.0.1:9090… | Làm [bước 2](#2-cài-bộ-đo-trên-vps). Nếu đã làm, kiểm tra SSH trên VPS có cho phép `AllowTcpForwarding` không |
| Kiểm tra Prometheus trên VPS tại **địa chỉ khác**… | Có thể bạn đang sửa một VPS khác. Bấm **Thêm VPS**, hoặc xóa ô **Máy Prometheus** trong **Tùy chọn nâng cao** |
| Đã tới Prometheus. Kiểm tra có đúng một Node Exporter… | Chờ một phút. Sau đó kiểm tra job có tên `node-exporter` và chỉ đo một máy chủ |

## VPS đã có Prometheus

StatHop dùng được Prometheus có sẵn khi:

- Job của Node Exporter tên là `node-exporter`. Các gói cài sẵn thường đặt là `node`. Hãy sửa `job_name` trong `prometheus.yml` rồi khởi động lại Prometheus.
- Job này chỉ đo đúng một máy chủ.
- Chính VPS mở được Prometheus tại `127.0.0.1:9090`. Nếu là địa chỉ hoặc cổng khác, điền **Máy Prometheus** và **Cổng Prometheus** trong **Tùy chọn nâng cao**.

Nếu Prometheus chạy trong Docker, hãy mở cổng cho riêng VPS bằng `127.0.0.1:9090:9090`. Địa chỉ của container, ví dụ `172.18.0.3`, có thể đổi khi container khởi động lại. Đừng mở Prometheus ra Internet, vì mặc định nó không có mật khẩu.

## Chỉ đăng nhập được bằng mật khẩu

Tạo đường chuyển tiếp trong PowerShell, nhập mật khẩu và giữ cửa sổ mở:

```powershell
ssh -N -L 127.0.0.1:19090:127.0.0.1:9090 USER@SERVER_IP
```

Trong StatHop, chọn **Thêm VPS → Tùy chọn nâng cao → Dùng cổng chuyển tiếp trên PC** và nhập `19090` vào **Cổng trên PC**. Khi bạn đóng cửa sổ, số liệu ngừng cập nhật.

## Gỡ bộ đo

```bash
sudo apt purge prometheus prometheus-node-exporter
```

Lệnh này xóa cả số liệu đã lưu. Trong StatHop, bấm **Sửa** ở dòng của VPS, rồi **Xóa VPS**.
