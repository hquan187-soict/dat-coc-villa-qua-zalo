# Đặt cọc villa qua Zalo

Đây là đồ án cá nhân mình làm khi học CNTT. Chủ nhà (Host) dùng VillaSync để quản lý cộng tác viên (CTV) bán phòng qua Zalo Mini App, còn khách có thể mở TrustStay để kiểm tra tài khoản nhận cọc trước khi chuyển tiền.

Khi thấy các CTV bán phòng villa qua Zalo, mình để ý khâu đặt cọc hay xảy ra nhầm lẫn. Có khách chuyển nhầm tài khoản, có người lại bị lừa chuyển cọc cho người giả danh chủ nhà. Từ đó mình muốn thử làm một hệ thống đặt phòng thật để học cách xử lý thanh toán, phân quyền và bảo vệ dữ liệu nhạy cảm của khách.

## Ảnh demo

Toàn bộ dữ liệu trong ảnh đều là giả. Đừng chuyển tiền theo mã QR trong ảnh.

### CTV trên Zalo Mini App

<table>
  <tr>
    <th>Chọn căn Host đã giao</th>
    <th>Giữ phòng 1 trong hai đêm</th>
    <th>QR cọc 200.000 đồng và đồng hồ đếm ngược</th>
  </tr>
  <tr>
    <td><img src="docs/images/miniapp-1-chon-can.png" width="240" alt="Danh sách có một villa gồm sáu phòng"></td>
    <td><img src="docs/images/miniapp-2-giu-can.png" width="240" alt="CTV chọn phòng và ngày ở, nhập tên khách trước khi bấm Giữ căn"></td>
    <td><img src="docs/images/miniapp-3-qr-coc.png" width="240" alt="Mã chuyển khoản, VietQR và nút gửi link kiểm tra cho khách"></td>
  </tr>
</table>

<table>
  <tr>
    <th>Hai khách còn chờ check-in</th>
    <th>Nhập tay khi không quét được QR</th>
  </tr>
  <tr>
    <td><img src="docs/images/miniapp-4-khach-den.png" width="240" alt="Ba khách đến hôm nay, một người đã check-in"></td>
    <td><img src="docs/images/miniapp-5-nhap-cccd.png" width="240" alt="Form có họ tên, ô số CCCD và bốn mục tùy chọn cho báo cáo lưu trú"></td>
  </tr>
</table>

### Trang quản lý của Host

Mỗi hàng trên lịch ứng với một đêm. Nhìn vào hàng 23/12, Host có thể thấy phòng 2 đang có người giữ, còn phòng 6 thì không mở bán.

![Lịch căn phân biệt phòng trống, đang giữ, đã đặt và không bán](docs/images/admin-calendar.png)

<details>
<summary>Xem lịch trên màn hình hẹp</summary>

<img src="docs/images/admin-calendar-mobile.png" width="240" alt="Lịch căn trên điện thoại với nút đổi khoảng 14 đêm và menu thu gọn">
</details>

Báo cáo cọc trong ảnh có hai giao dịch Host cần xem lại. Một khoản về trễ, còn khoản kia thì khách chuyển thừa.

![Sáu lượt giữ căn với số tiền đã nhận, tiền cần cọc và trạng thái booking](docs/images/admin-deposits.png)

<details>
<summary>Khách đến và báo cáo lưu trú</summary>

Hai trong số năm booking vẫn chưa check-in. Host có thể chọn khoảng ngày ngay trên trang này để tải file Excel ASM.

![Danh sách khách đến và bộ chọn ngày xuất báo cáo](docs/images/admin-arrivals.png)
</details>

<details>
<summary>Thiết lập căn, quản lý CTV và lấy link TrustStay</summary>

Host có thể mở hoặc khóa từng phòng ở trang quản lý căn. Trong ảnh, trang này cũng báo có một căn thiếu địa chỉ.

![Danh sách bốn căn, số phòng và nút cài giá](docs/images/admin-properties.png)

Danh sách bên dưới có ba CTV đang hoạt động và một người đã bị thu hồi quyền. Với những mã mời còn chờ, Host có thể hủy ngay tại đây.

![Danh sách CTV, nút thu hồi quyền và hai mã mời đang chờ](docs/images/admin-ctvs.png)

Với mỗi căn, Host có thể lấy link badge TrustStay hoặc thu hồi badge cũ.

![Trang quản lý badge TrustStay cho bốn căn](docs/images/admin-truststay.png)
</details>

## Từ lúc giữ căn đến khi khách nhận phòng

Sau khi thêm căn, cài giá và xác minh tài khoản nhận cọc, Host gửi mã mời cho CTV. Khi có khách hỏi phòng, CTV vào Mini App chọn phòng và những đêm khách muốn ở. Backend sẽ tính tiền cọc rồi tạo VietQR có sẵn nội dung chuyển khoản.

```mermaid
sequenceDiagram
    participant C as CTV
    participant A as VillaSync
    participant K as Khách
    participant S as payossim
    C->>A: Giữ phòng theo đêm
    A-->>C: VietQR và mã chuyển khoản
    C-->>K: Gửi QR và link TrustStay
    K->>A: Kiểm tra căn và tài khoản nhận cọc
    S->>A: Mô phỏng tiền về bằng webhook đã ký
    A->>A: Kiểm tra giao dịch và phòng trống
    A-->>C: Đủ cọc, đúng hạn, còn phòng → xác nhận booking
```

Với tiền cọc, mình chọn cách làm non-custodial (Nghị định 52/2024/NĐ-CP). VietQR trỏ thẳng đến tài khoản của Host nên VillaSync không giữ tiền của khách.

Trước khi chuyển cọc, khách mở link có chữ ký `/v/[token]` để đối chiếu tên căn, Host và tài khoản đã xác minh. Nếu CTV gửi link của lượt giữ phòng thì khách còn thấy cả số tiền cần chuyển, mã chuyển khoản và hạn thanh toán.

Phần đối chiếu của TrustStay chỉ dựa trên dữ liệu trong hệ thống. Còn căn villa ngoài đời có đúng là của Host đó hay không thì mình chưa kiểm chứng.

Khi khách đến nhận phòng, CTV quét QR trên CCCD hoặc nhập tay rồi kiểm tra lại thông tin. Để hạn chế thu thập dữ liệu căn cước (Nghị định 356/2025/NĐ-CP), mình chọn xử lý ảnh ngay trong RAM. Host có thể xuất báo cáo lưu trú ASM ra file Excel gồm 15 cột.

## Mấy chỗ mình phải cân nhắc khi làm

- Hai CTV có thể cùng chọn một phòng và chỉ cần trùng một đêm là đã có vấn đề, nên mình dùng Lua trong Redis để giữ tất cả các đêm trong một lần. Đồng hồ đếm ngược 15 phút, còn khóa được giữ tối đa 18 phút để chờ webhook đến chậm.
- Chỗ dễ bỏ sót là khóa Redis có thể vừa hết hạn khi webhook về. Để tránh đặt trùng, PostgreSQL khóa dòng của căn bằng `SELECT ... FOR UPDATE` rồi kiểm tra lại từng đêm trước khi tạo booking.
- API kiểm tra HMAC-SHA256 của webhook PayOS và mặc định chỉ cảnh báo khi thời gian lệch quá 5 phút để vẫn nhận được các lần retry. Bật `WEBHOOK_STRICT_TIME=true` thì API sẽ từ chối những webhook này, còn PostgreSQL dùng ràng buộc duy nhất trên `event_id` để tránh cộng tiền hai lần.
- Mỗi Host là một tenant nên trong từng transaction, API đặt `app.current_host_id` để PostgreSQL áp dụng Row-Level Security (RLS). Role `villasync_app` có cả `NOSUPERUSER` và `NOBYPASSRLS` để truy vấn không bỏ qua chính sách này.
- Mini App dùng `zxing-wasm` để đọc QR ngay trên máy, không lưu ảnh CCCD xuống đĩa hay gửi lên server. Trong khối `finally`, lệnh `frame.data.fill(0)` xóa dữ liệu ảnh kể cả khi giải mã lỗi.
- Mình dùng AES-256-GCM để mã hóa số CCCD và một HMAC riêng để tìm khách cũ mà không phải giải mã từng dòng. Khi đổi khóa bằng `cmd/cccdrotate`, API vẫn đọc được dữ liệu mã hóa bằng phiên bản khóa cũ.
- TrustStay dùng riêng một cặp khóa Ed25519 để ký link. Kể cả khi lộ khóa ký link, người có khóa đó cũng không thể dùng nó để ký JWT đăng nhập.

## Cấu trúc thư mục

```text
backend/
  cmd/                     # api, migrate, hostctl, devtoken, payossim, cccdrotate và các lệnh khác
  internal/
    auth/, tenant/         # Đăng nhập và tách dữ liệu theo Host
    catalog/, pricing/     # Căn, phòng và giá theo đêm
    holdlock/, booking/    # Giữ phòng tạm và chốt lịch
    payment/, truststay/   # Đối soát cọc và xác minh link
    checkin/, cccdvault/   # Nhận và mã hóa thông tin khách
    asmexport/             # Xuất Excel lưu trú
frontend/
  apps/host-admin/         # Web cho Host và trang kiểm tra cho khách
  apps/ctv-miniapp/        # Mini App cho CTV
  packages/api-contract/   # HTTP client và schema dùng chung
  packages/cccd-core/      # Đọc nội dung QR và kiểm tra dữ liệu nhập tay
  packages/vi-format/      # Định dạng ngày và tiền
infra/                     # Docker Compose, migrations, monitoring và backup
scripts/                   # Chạy demo và kiểm tra luồng đặt phòng
```

## Tech stack

Backend viết bằng Go 1.27, dùng `pgx/v5` để kết nối với PostgreSQL 16 và `go-redis/v9` để kết nối với Redis 7. Các service chạy bằng Docker Compose, còn CI chạy trên GitHub Actions.

Ở frontend, mình gom hai app và ba package dùng chung vào một pnpm workspace. Trang admin dùng App Router của Next.js 16.4.6, còn Zalo Mini App dùng `zmp-sdk` 2.53.1 và Vite 8.3.4.

## Chạy thử trên máy

Môi trường mình dùng là macOS, với Node.js 22 (cụ thể là 22.19.0) và pnpm 12.15.0 cho frontend. Mỗi nhóm lệnh bên dưới đều bắt đầu từ thư mục gốc của repo.

### Bản demo online

Mình dùng mock API cho [bản demo trang quản lý](https://dat-coc-villa-qua-zalo.onrender.com). Dữ liệu giả dùng chung, bạn đừng nhập thông tin thật nhé.
Máy chủ miễn phí của Render sẽ ngủ khi không có ai truy cập. Lần đầu mở lại có thể mất khoảng một phút.

### Xem admin với dữ liệu giả, không cần Docker

Để chạy bản này, máy cần có `sh`, `curl`, `lsof` và Perl. Nhớ kiểm tra hai cổng 3100 và 8181 trước khi chạy vì script sẽ dừng tiến trình đang nghe trên hai cổng đó.

```sh
(cd frontend && pnpm install --frozen-lockfile)
sh scripts/dev/mock_admin_serve.sh
```

Mở [trang quản lý](http://127.0.0.1:3100/) rồi chọn **Đăng nhập bằng Zalo** để vào lịch căn. Mock API mô phỏng đăng nhập ngay trên máy, không cần tài khoản Zalo. Khi xem xong, chạy `sh scripts/dev/mock_admin_serve.sh stop` để tắt cả admin và mock API.

### Chạy cả backend và admin

Phần này cần Docker có Compose, Go 1.27, OpenSSL và zsh. Nên chạy trong thư mục vừa clone để tránh ghi đè cấu hình cũ.

```sh
cp .env.example .env
mkdir -p "$HOME/.villasync"
(cd backend && go run ./cmd/devtoken -gen-key "$HOME/.villasync/dev.key" -kid dev1)
(cd backend && go run ./cmd/devtoken -gen-key "$HOME/.villasync/trust.key" -kid trust1)
```

Mỗi lệnh Go ở trên in ra một dòng public key và lưu seed vào một file riêng. Giữ cả hai file chứa seed ở ngoài repo.

1. Mở `.env` rồi dán nguyên dòng `dev1:…` vào `AUTH_JWT_PUBLIC_KEYS` và nguyên dòng `trust1:…` vào `TRUSTSTAY_PUBLIC_KEYS`.
2. Với cả hai biến `*_SIGNING_KEY`, giữ nguyên tiền tố và dấu `:`, chỉ thay `change-me` bằng seed trong file tương ứng.
3. Với từng mật khẩu và `ZALO_APP_SECRET` giả, chạy `openssl rand -hex 32` mỗi mục một lần. Tương tự, chạy `openssl rand -base64 32` riêng cho từng khóa `CCCD_ENC_KEY`, `CCCD_HMAC_KEY` và `PAYMENT_KEY_ENC_KEY`.

Các mục còn lại cứ giữ nguyên vì Compose tự ghép `DATABASE_URL` và `REDIS_URL`. Chỉ bật đăng nhập bằng dev token trên máy local.

```sh
docker compose --env-file .env -f infra/docker-compose.homelab.yml -f infra/docker-compose.local.yml up -d --build postgres redis migrate app-role api admin
```

Sau khi các service khởi động, kiểm tra [API health](http://127.0.0.1:8080/healthz). Database mới chưa có Host nào nên cần chạy lệnh dưới đây một lần để tạo Host giả.

```sh
docker compose --env-file .env -f infra/docker-compose.homelab.yml -f infra/docker-compose.local.yml run --rm -T hostctl add-host -name Demo -email demo-local -user-id host_1
```

Ví dụ bên dưới giả sử lệnh vừa rồi trả về `host_id=1`. Nếu nhận được ID khác thì dùng ID đó trong các lệnh tiếp theo. Trong zsh, mình dùng `pbcopy` của macOS để chép thẳng token vào clipboard mà không in ra terminal. Token có hiệu lực trong 15 phút.

```zsh
export DEV_REPO="$PWD"
source scripts/dev/dev_token.sh
mint_dev_token host_1 1 host && printf '%s' "$DEV_TOKEN" | pbcopy
```

Dán token vào ô kiểm thử trên [admin](http://127.0.0.1:3000) rồi thêm căn, cài giá và thêm một tài khoản ngân hàng giả.

### Chạy Mini App bằng Vite

Sau khi cài workspace như ở phần chạy mock, mở một terminal khác và chạy lệnh dưới đây để Mini App gọi API local.

```sh
(cd frontend && VITE_API_ORIGIN=http://127.0.0.1:8080 pnpm --filter ctv-miniapp dev --host 127.0.0.1 --port 5173 --strictPort)
```

Mở [Mini App](http://127.0.0.1:5173) trong trình duyệt ngoài Zalo. Quay lại phiên zsh vừa dùng để tạo token cho CTV rồi dán token vào ô Dev token.

```zsh
mint_dev_token ctv_demo 1 ctv && printf '%s' "$DEV_TOKEN" | pbcopy
```

Nếu chỉ muốn xem giao diện thì trên cùng Vite server có sẵn [bản dùng API giả](http://127.0.0.1:5173/e2e/layout_harness.html). Bản này không cần Docker và cũng không tạo booking trong database.

### Giả lập một khoản cọc

Để thử luồng cọc, mình dùng script bên dưới gọi `cmd/payossim`. Đừng chuyển tiền thật, kể cả khi màn hình yêu cầu xác minh tài khoản.

Lệnh đầu tạo kênh webhook local cho Host và chỉ cần chạy một lần. Trước khi chạy lệnh thứ hai, vào admin lấy mã xác minh bắt đầu bằng `VF` rồi thay `STK_GIA` bằng số tài khoản giả và `MA_VF` bằng toàn bộ mã vừa nhận.

```zsh
zsh scripts/dev/payossim.sh setup 1
zsh scripts/dev/payossim.sh -amount 2000 -account STK_GIA -description MA_VF
```

Khi thấy `BANK_VERIFIED`, tải lại admin để kiểm tra tài khoản. Tiếp theo, vào Mini App chọn ngày, chọn phòng, nhập tên khách giả rồi bấm **Giữ căn**.

Trong lệnh dưới đây, điền số tiền cọc theo đơn vị đồng (số nguyên), số tài khoản giả và mã chuyển khoản bắt đầu bằng `VS`.

```zsh
zsh scripts/dev/payossim.sh -amount SO_TIEN -account STK_GIA -description MA_VS
```

Script sẽ gửi một webhook giả có chữ ký tới API local. Nếu tiền cọc về đủ, đúng hạn và phòng vẫn còn trống thì API trả về `DEPOSIT_CONFIRMED`. Lúc này có thể mở **Báo cáo cọc** để xem booking.

## Test

Lần mình chạy test hôm 20/12/2026, cả 650 test backend và 489 test frontend đều pass.

Để chạy test backend, cần có `golangci-lint` v2 và C toolchain cho race detector. Muốn chạy đủ integration test thì đặt `TEST_DATABASE_URL` và `TEST_REDIS_URL` trỏ tới môi trường test riêng vì một số test cần quyền tạo và xóa database tạm.

```sh
cd backend
gofmt -l cmd internal
go vet ./...
golangci-lint run
go test -race ./...
```

Các lệnh test frontend dùng lại workspace đã cài ở trên. Lệnh cuối kiểm tra layout Mini App trong Google Chrome ở hai chiều rộng 390 và 1440 px.

```sh
(cd frontend && pnpm -r typecheck && pnpm -r test --run && pnpm -r build)
node frontend/apps/ctv-miniapp/e2e/layout_check.mjs
```

## Giới hạn

Mình chưa có tài khoản PayOS thật nên chưa đối chiếu được webhook với giao dịch thực tế. Mini App thì mới thử trên vài điện thoại, riêng phần camera trong Zalo vẫn cần thử thêm trên nhiều máy.

Trong `infra/` có sẵn cấu hình Cloudflare Tunnel, backup R2 và systemd. Mình chưa chạy những phần này trên production.

## License

[MIT](LICENSE) © 2026 hquan187
