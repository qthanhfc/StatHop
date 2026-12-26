# Website stathop.cc

Trang tĩnh, không dùng framework. `public/` là bản đã build, đưa thẳng lên hosting được.

## Sửa nội dung

1. Sửa chữ trong `src/content.mjs` (có cả tiếng Anh `en` và tiếng Việt `vi`), giao diện trong `src/style.css`.
2. Đổi ngày `updated` ở đầu `src/content.mjs`.
3. Chạy `node website/build.mjs` (cần Node 18 trở lên, không cần cài thêm gói).

Một câu trả lời sửa ở đây sẽ tự đổi trên trang, trong dữ liệu có cấu trúc và trong `llms.txt`.

## Sửa các cảnh chuyển động

- Kịch bản và mốc thời gian (giây) nằm trong `src/scenes.mjs`, sân khấu và phần chỉ một cảnh có nằm trong `src/scenes.css`.
- Giao diện StatHop trong cảnh (điện thoại, cửa sổ trên máy tính) được dựng ở `src/ui.mjs` và `src/ui.css`, theo đúng màu, icon, kích thước của ứng dụng. Khi ứng dụng đổi giao diện, bạn sửa ở đây.
- Chữ trong cảnh nằm ở `src/words.mjs`. Nhãn nút lấy từ ứng dụng, tên người và tài liệu là dữ liệu mẫu.
- Trong hai tệp CSS đó, `14p` là 14 pixel của ứng dụng, `14u` là 14 đơn vị của sân khấu rộng 590. `build.mjs` đổi chúng thành `calc()`.
- Lúc build, mốc thời gian được đổi thành CSS nên trang không cần thư viện chuyển động nào.
- `poster` là giây được dùng làm hình tĩnh cho người đã tắt hiệu ứng trên máy của họ.

## Đưa lên Cloudflare

Trang chạy trên Cloudflare dưới dạng Worker chỉ có tệp tĩnh, tên là `stathop`. Mỗi lần nhánh `main` có thay đổi trong `website/`, Cloudflare tự build và cập nhật trang.

- Cấu hình nằm ở `wrangler.jsonc`. Tên `stathop` phải trùng với tên Worker trên Cloudflare, nếu không bản build sẽ lỗi.
- Trong **Settings**, **Builds** của Worker: nhánh `main`, Root directory `website`, Build command để trống, Deploy command `npx wrangler deploy`, Build watch paths `website/*`.
- Git không lưu thư mục `public`, vì Cloudflare tự chạy `build.mjs`. Chạy `node website/build.mjs` khi bạn muốn xem thử trên máy.
- Tên miền `stathop.cc` gắn ở **Settings**, **Domains & Routes**, loại **Custom Domain**. `www.stathop.cc` chuyển về `stathop.cc` bằng một Redirect Rule và một bản ghi DNS `A` giữ chỗ `192.0.2.1` đã bật Proxied.
- Nếu bot tìm kiếm AI bị chặn trong mục **Security** của tên miền, `robots.txt` của trang không gỡ được.

`public/_headers` đặt bộ nhớ đệm và bảo mật. Chính sách bảo mật chỉ cho chạy mã của trang và bộ đếm lượt xem Cloudflare Web Analytics, cùng một lời báo tới quangthanh.cv khi có người bấm nút tải. Muốn thêm dịch vụ khác, bạn thêm địa chỉ của nó vào `_headers` ở cuối `build.mjs`.

## Sau khi trang chạy

- Thêm `stathop.cc` vào Google Search Console và Bing Webmaster Tools, gửi `https://stathop.cc/sitemap.xml`.
- Điền `https://stathop.cc` vào mục Website của repo GitHub và vào README.

Nút tải tự tìm bản `StatHop-*-windows-x64.zip` mới nhất trên GitHub Releases, kể cả bản beta. Phát hành bản mới thì không phải sửa trang.

Lượt bấm nút tải được báo về `https://quangthanh.cv/api/stathop` và xem ở `quangthanh.cv/thong-ke`. Nếu máy chủ đó không trả lời, việc tải vẫn chạy bình thường.

Số sao trên nút GitHub được lấy trực tiếp từ GitHub khi mở trang. Nếu GitHub không trả lời, trang dùng `stars` và `release` trong `src/content.mjs`. Khi phát hành bản mới, bạn nên đổi `release` rồi build lại.
