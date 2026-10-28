# 07 — Tuần 5: Đăng nhập thật + TrustStay Verify + Check-in CCCD + Observability (plan, ĐÃ DUYỆT 2026-10-27 — V1-V12 + X1-X5 + Y1-Y7 + Z1-Z10 + C1-C8 + M1-M6 + W1-W7; TASK 1/6..6/6 XONG — TUẦN 5 HOÀN TẤT, xem STATE)

> Quy trình mỗi task: B1 plan (chờ OK) -> B2 test ĐỎ -> B3 code XANH -> B4 verify -> B5 STATE.md.
> Thứ tự theo rủi ro: 1/6 đăng nhập CTV (bảo mật) -> 2/6 mời/thu hồi CTV -> 3/6 TrustStay -> 4/6 check-in -> 5/6 metrics -> 6/6 đăng nhập Host web.

## 0. Hiện trạng & ràng buộc (đã xác minh 2026-10-27)

| Mục | Thực tế | Hệ quả |
|---|---|---|
| Phát hành token | Chỉ `cmd/devtoken` ký (khóa private ngoài repo). API **chỉ verify** | API phải có khóa ký riêng `AUTH_JWT_SIGNING_KEY` (+ xoay vòng theo `kid`) |
| `host_members` | Có bảng (008) + `GET /api/ctvs`; **không có API ghi**, middleware không tra bảng | Cần luồng mời / thu hồi + kiểm thành viên lúc đổi token (K3: trễ ≤ 15') |
| zmp-sdk 2.53.1 | `getAccessToken()` có tài liệu (từ 2.35.0 chỉ cho ra user ID, không cần xin quyền); `getIDToken`, `getAuthCode` **không có tài liệu**; `scanQRCode()` -> `{content}` (zaloOnly, không có doc) | Dùng `getAccessToken` + đổi phía server; `scanQRCode` cần user xác minh quyền |
| Mạng container | `graph.zalo.me`, `developers.zalo.me`, `mini.zalo.me`, `payos.vn` **bị chặn** | Hợp đồng Graph API = giả định, phải chạy `cmd/zaloprobe` trên máy user (giống D3 PayOS) |
| Webhook PayOS (SDK v1.0.7) | `data` có `accountNumber` (STK nhận) + `counterAccount*` | Xác minh STK bằng giao dịch nhỏ là khả thi **nếu** D3 = webhook bắn cho chuyển khoản trực tiếp |
| Check-in | `POST /api/bookings/{id}/checkin` **không kiểm role**; không lưu thời điểm check-in; không có API danh sách khách đến | Thêm role gate + `checked_in_at` + API arrivals |
| Zero-image | Pipeline `fill(0)` + `PixelDecoder` có sẵn; WASM decoder **chưa build** | Mini App dùng scanner native -> JS không chạm pixel; web WASM để W6 |
| `asmexport` | 15 cột (có ngày sinh, địa chỉ) — dữ liệu này **không bao giờ rời máy** (zero-image chỉ gửi số + tên) | Xuất lưu trú để W6 sau khi xác nhận pháp lý (V9) |
| Metrics | Chưa có | `client_golang v1.25.0` (2026-10-08, ≥ 2 tuần) |

Người dùng phải làm (container không làm được): **U1** đăng ký Zalo App + Mini App ID, lấy App Secret; **U2** chạy `cmd/zaloprobe` với access token thật; **U3** PayOS sandbox D3; **U4** xác nhận pháp lý trường lưu trú; **U5** xin quyền `scanQRCode` (nếu Zalo yêu cầu).

## 1. Bảng quyết định (khuyến nghị in đậm)

| # | Câu hỏi | Phương án | Khuyến nghị |
|---|---|---|---|
| V1 | CTV đăng nhập Mini App | (a) `getAccessToken()` -> `POST /auth/zalo/exchange` -> server gọi Graph `GET /v2.0/me?fields=id` với header `access_token` + `appsecret_proof = hex(HMAC-SHA256(app_secret, access_token))` -> JWT 15' · (b) `getIDToken` · (c) `getAuthCode` | **(a)** — duy nhất có tài liệu. Không refresh token: Mini App đổi lại bằng `getAccessToken()` mới khi JWT còn ≤ 2'. Access token Zalo **không** lưu, **không** log |
| V2 | Gán host cho user | (a) chỉ user có `host_members` còn hiệu lực · (b) tự đăng ký | **(a)**. 0 membership -> 403 `not_member`; > 1 và không gửi `hostId` -> 409 `choose_host` + `[{hostId, hostName, role}]`; gửi `hostId` không thuộc user -> 403 |
| V3 | Mời / thu hồi CTV | mã mời 1 lần | **`POST /api/ctv-invites` (Host) -> `{code, expiresAt}`**: `VI`+8 Crockford (`crypto/rand`), TTL 48h, lưu SHA-256, dùng 1 lần. `POST /auth/zalo/join {accessToken, code, displayName}` -> tạo membership + JWT. `DELETE /api/ctvs/{userId}` -> `revoked_at` (hiệu lực ≤ 15' theo K3) |
| V4 | Host đăng nhập admin web | (a) Zalo OAuth v4 + PKCE, refresh token HttpOnly cookie 7 ngày xoay vòng · (b) giữ devtoken tới W6 · (c) email magic link | **(a)** ở TASK 6/6 (làm cuối, cắt sang W6 nếu thiếu giờ). Bootstrap Host đầu tiên bằng CLI `cmd/hostctl add-host` (ops) |
| V5 | Xác minh STK Host (TrustStay) | (a) giao dịch xác minh: hệ thống sinh mã `VF`+8; Host chuyển ≥ 2.000đ **tới chính STK khai báo** với nội dung mã; webhook PayOS ký bằng channel của Host có `accountNumber` = STK + mã đúng -> `verified_at` · (b) ops duyệt tay (CLI, có audit) · (c) API tra tên NAPAS (trả phí, cần pháp nhân) | **(a) + (b) dự phòng**. (a) chứng minh Host kiểm soát kênh PayOS gắn STK đó. Phụ thuộc **D3**; nếu D3 = "chỉ payment link" -> dùng payment link 2.000đ bằng key Host |
| V6 | Badge chống fanpage giả | token ký Ed25519 khóa riêng `TRUSTSTAY_SIGNING_KEY` (khác khóa JWT) | **2 loại token**: badge property (không hết hạn, thu hồi được) + **phiếu kiểm tra từng lượt cọc** (hết hạn = hard TTL). Trang công khai `/v/{token}` (Next SSR) gọi `GET /public/truststay/{token}` (ngoài auth, rate limit) |
| V6b | Hiển thị STK trên trang công khai | đầy đủ vs che giữa | **Đầy đủ + tên chủ TK + ngân hàng**: khách cần so khớp chính xác STK fanpage đưa (STK vốn đã công khai trong VietQR). Không hiện tên khách, không số CCCD |
| V7 | Quét CCCD | (a) Mini App `scanQRCode()` native -> JS chỉ nhận chuỗi, **không có pixel** · (b) web `getUserMedia` + `zxing-wasm` + pipeline `fill(0)` | **(a)** W5; (b) W6. Chuỗi QR parse bằng `decodeCCCDQR` sẵn có, chỉ gửi `{idNumber, fullName}` |
| V8 | Ai check-in, check-in lại | | **Host + CTV** (thiếu role -> 403). Migration 009 `bookings.checked_in_at, checked_in_by`. Check-in lần 2: CTV -> 409 `already_checked_in`; Host được ghi đè (sửa sai) |
| V9 | Xuất khai báo lưu trú (`asmexport`) | W5 vs W6 | **W6**, chỉ trường luật yêu cầu (Luật Cư trú 68/2020/QH14 Điều 30 — **U4 xác nhận**: họ tên, số định danh, lý do, thời gian, địa chỉ lưu trú). Không thu thêm ngày sinh/địa chỉ thường trú |
| V10 | Metrics | | **`/metrics` trên listener nội bộ `METRICS_ADDR=127.0.0.1:9091`** (không qua Cloudflare Tunnel). Label chỉ: route pattern, status class, reason enum. Cấm id/sub/STK trong label |
| V11 | Rate limit endpoint công khai | | **Redis Lua fixed-window** theo (route, IP). IP = `CF-Connecting-IP` chỉ khi `RemoteAddr` ∈ `TRUSTED_PROXY_CIDRS`, ngược lại `RemoteAddr`. `/auth/zalo/*` 20/phút, `/public/*` 60/phút -> 429 + `Retry-After` |
| V12 | Nợ dependency | | `happy-dom` -> 21.0.4 khi đủ 2 tuần (≥ 2026-11-03), commit riêng |

## 2. TASK 1/6 — Đổi Zalo access token -> JWT (backend + Mini App)

**Backend (mới)** — mỗi file 100-200 dòng:

| File | Nội dung |
|---|---|
| `internal/zalo/graph_client.go` | `type GraphClient` (http.Client timeout 5s, base URL cấu hình được cho test); `Me(ctx, accessToken) (userID string, err)`; `appsecret_proof` HMAC-SHA256 hex; lỗi Graph -> `ErrZaloTokenInvalid` / `ErrZaloUnavailable` (không echo body) |
| `internal/auth/token_issuer.go` | `Issuer{keys signingKeySet}` đọc `AUTH_JWT_SIGNING_KEY="kid:base64seed"`; tái dùng `IssueToken` (TTL 15') |
| `internal/members/membership_store.go` | `ActiveMemberships(ctx, db, userID)` — **ngoại lệ RLS có kiểm soát**: tra theo user trước khi biết host -> hàm SQL `SECURITY DEFINER` `villasync_memberships_of(user_id)` (owner, chỉ trả `host_id, role, host_name`), app role chỉ có `EXECUTE` |
| `internal/auth/zalo_exchange_handler.go` | `POST /auth/zalo/exchange {accessToken, hostId?}` -> 200 `{token, expiresAt, hostId, role}`; 400/401 `zalo_token_invalid`/403 `not_member`/409 `choose_host`/429/503 `zalo_unavailable` |
| `cmd/zaloprobe/main.go` | Tool cho U2: đọc token từ stdin, gọi Graph thật, in **chỉ** HTTP status + có/không có `id` + độ dài id |
| `infra/migrations/009_week5_auth_checkin.sql` | hàm `villasync_memberships_of` + `REVOKE ALL ... FROM PUBLIC` + `GRANT EXECUTE` cho app role; phần check-in ở TASK 4 |

Router: `/auth/` = ngoài bearer auth, có rate limit (V11) + CORS Mini App. Env mới: `ZALO_APP_ID`, `ZALO_APP_SECRET`, `ZALO_GRAPH_BASE_URL` (mặc định `https://graph.zalo.me`), `AUTH_JWT_SIGNING_KEY`.

**Mini App**: `src/auth/zalo_session.ts` (port `getZaloAccessToken` tiêm vào, test không import zmp-sdk) + `use_zalo_session.ts` (đổi lại khi còn ≤ 2' theo giờ server, lỗi mạng backoff) + `choose_host_screen.tsx`. Dev token gate chỉ còn khi `import.meta.env.DEV`.

**Test ĐỎ**: Graph giả (`httptest.Server`): proof đúng/sai; token hết hạn -> 401; Graph 5xx/timeout -> 503 (ctx deadline); user không membership -> 403; membership bị thu hồi -> 403; 2 host -> 409 + danh sách; `hostId` lạ -> 403; JWT phát ra verify được bằng `Verifier` hiện có, `exp-iat` = 15'; **log không chứa access token / app secret / JWT**; 21 request/phút -> 429. RLS PG thật: hàm definer không lộ cột khác, app role không `SELECT` trực tiếp được bảng khác host. Frontend: đổi token -> lưu RAM; còn 2' -> tự đổi lại; `choose_host`; `not_member` -> màn "Nhờ chủ nhà gửi mã mời".

## 3. TASK 2/6 — Mời & thu hồi CTV

Migration 009 (tiếp): `ctv_invites(code_sha256 BYTEA PK CHECK 32B, host_id FK hosts, created_by TEXT, expires_at, used_by TEXT, used_at)` — **không RLS, chỉ lưu hash** (cùng mẫu `payos_channels`: tra trước khi biết host); mọi đọc theo host đi qua `WHERE host_id = $1` trong code `members` + test chéo host.

API: `POST /api/ctv-invites` (Host) · `POST /auth/zalo/join` (rate limit; dùng mã trong cùng txn `UPDATE ... SET used_at WHERE code_sha256=$1 AND used_at IS NULL AND expires_at > now() RETURNING host_id` -> chống dùng 2 lần đồng thời) · `DELETE /api/ctvs/{userId}` (Host; không tự thu hồi chính mình). Admin: nút "Tạo mã mời" (hiện mã 1 lần + hạn), nút "Thu hồi" có xác nhận. Mini App: màn nhập mã + tên hiển thị (1..80 ký tự).

**Test ĐỎ**: mã hết hạn / đã dùng / sai -> 400 `invite_invalid` (cùng 1 mã lỗi, không oracle); 2 join đồng thời cùng mã -> đúng 1 membership; user đã là thành viên -> 409; thu hồi -> lần exchange sau 403; Host B không thu hồi được CTV Host A; mã không bao giờ xuất hiện trong log.

## 4. TASK 3/6 — TrustStay Verify

Migration **011** `011_truststay.sql` (010 = `ctv_invites`, TASK 2) (theo luật 007 nếu thêm FK trên bảng FORCE RLS): `host_bank_accounts` + `verify_code_sha256 BYTEA`, `verify_expires_at`, `revoked_at`; `truststay_badges(id BIGSERIAL, host_id, property_id, created_at, revoked_at)` FORCE RLS + FK `(property_id, host_id)`.

| API | Mô tả |
|---|---|
| `POST /api/bank-accounts` (Host) | khai báo `{bankBin, accountNo, accountName}` (khớp CHECK 004) -> chưa verify |
| `POST /api/bank-accounts/{id}/verify-code` (Host) | sinh `VF`+8 (TTL 24h) + VietQR 2.000đ tới chính STK đó (tái dùng `BuildVietQR`) |
| webhook PayOS (sửa nhánh trong `applyDeposit`) | `description` chứa `VF...` + `accountNumber` = STK đang chờ + host đúng channel -> `verified_at = now()`; không tạo booking; event vẫn dedupe như cũ |
| `POST /api/properties/{id}/truststay-badge` (Host) | cấp/thu hồi badge -> URL `/v/{token}` |
| `GET /public/truststay/{token}` (công khai, V11) | verify chữ ký -> `WithHostTx(hid)` -> `{kind, propertyName, bank:{bin, name, accountNo, accountName, verifiedAt}, hold?:{paymentRef, amount, validUntil}, status: valid|revoked|expired}` |
| `GET /api/holds/{id}/truststay` (Host/CTV chủ hold) | phiếu kiểm tra cho 1 lượt cọc, hết hạn = `hard_expires_at` |

Token: `base64url(JSON{v:1,k:kind,hid,pid,hold?,iat,exp?}) "." base64url(Ed25519 sig)`, ≤ 512 byte, `kid` trong payload để xoay khóa. Frontend: route công khai `apps/host-admin/src/app/v/[token]/page.tsx` (server component, `noindex`, không cần đăng nhập, header bảo mật); Mini App màn QR thêm nút "Gửi link kiểm tra cho khách". Bảng BIN -> tên ngân hàng: file tĩnh có nguồn (NAPAS), test ghi nguồn.

**Dự phòng V5(b) — xác minh tay (Z2, khi webhook không dùng được):** ops đối chiếu sao kê/chứng từ Host cung cấp, ghi ticket (người duyệt, lý do), rồi chạy bằng role owner (không dùng app role):

```sql
BEGIN;
SELECT set_config('app.current_host_id', '<host_id>', true);
UPDATE host_bank_accounts SET verified_at = now(), verify_code_sha256 = NULL, verify_expires_at = NULL
WHERE id = <account_id> AND revoked_at IS NULL AND verified_at IS NULL;  -- phải đúng 1 dòng
COMMIT;
```

CLI `cmd/hostctl verify-bank-account` có bảng audit -> W6.

**Test ĐỎ**: chữ ký sai / đổi 1 byte payload / `kid` lạ -> `invalid`; badge bị thu hồi -> `revoked`; STK bị thu hồi -> `revoked`; phiếu hết hard TTL -> `expired`; webhook xác minh với `accountNumber` khác -> không verify; mã `VF` của host A gửi qua channel host B -> không verify; endpoint công khai không trả `host_id`, `created_by`, tên khách; 61 request/phút -> 429. Trang `/v/...` render đúng 3 trạng thái (component test) + Playwright 1 ca.

## 5. TASK 4/6 — Check-in CCCD đầu-cuối

Migration 009 (tiếp): `bookings` + `checked_in_at TIMESTAMPTZ`, `checked_in_by TEXT CHECK (^[A-Za-z0-9_-]{1,64}$)`; index `(property_id, check_in) WHERE status='CONFIRMED'` (đã có dạng gần đúng ở 008 — kiểm trước khi thêm).

API: `GET /api/bookings/arrivals?date=YYYY-MM-DD` (Host+CTV; RLS) -> `[{bookingId, propertyName, rooms[], checkIn, checkOut, guestName, checkedInAt}]` (tên khách cần để đối chiếu tại cửa; không log). Sửa `POST /api/bookings/{id}/checkin`: bắt buộc role (403), ghi `checked_in_at/by`, 409 theo V8 — **sửa test check-in cũ nếu vỡ: hỏi trước** (dự kiến không vỡ vì chỉ thêm nhánh role; nếu handler test cũ không đặt role -> cần duyệt).

Mini App `features/guest-checkin/`: danh sách khách đến hôm nay -> chọn booking -> `scanQRCode()` (port tiêm vào) -> `decodeCCCDQR` -> màn xác nhận **chỉ hiện 4 số cuối CCCD + tên** -> gửi -> "Đã check-in". Chuyển `cccd_qr_decoder.ts` + `checkin_payload_schema.ts` sang `packages/cccd-core` để Mini App dùng chung (root vẫn re-export -> **44 test cũ không đổi**).

**Test ĐỎ**: CTV không role -> 403; check-in lần 2 CTV -> 409, Host -> 204; arrivals chỉ booking CONFIRMED của tenant, đúng ngày VN; Mini App: chuỗi QR CCCD cũ (7 trường, index[1] rỗng) và Căn cước 2024 parse đúng; QR rác -> báo lỗi, **không gọi API**; payload gửi đúng 2 field; màn xác nhận không hiện đủ 12 số; scanner bị hủy -> quay lại danh sách.

## 6. TASK 5/6 — Observability

`internal/metrics/` (client_golang v1.25.0): `http_request_duration_seconds{route,method,code_class}` (route = `r.Pattern`, không path thật), `auth_rejected_total{reason}`, `webhook_verify_total{result}` + `webhook_verify_duration_seconds`, `hold_lock_conflict_total`, `deposit_outcome_total{status}`, `booking_commit_duration_seconds`, `zalo_exchange_total{result}`, `ratelimit_rejected_total{route}`. `cmd/api`: listener thứ 2 `METRICS_ADDR` (mặc định `127.0.0.1:9091`), cùng graceful shutdown (`errgroup`). `infra/observability/`: `prometheus.yml`, `alerts.yml` (webhook verify fail tăng đột biến, 5xx > 2%/5', p95 commit > 500ms), `grafana_villasync.json`.

**Test ĐỎ**: scrape `/metrics` thấy đủ tên metric; label không chứa số/ID (regex quét toàn bộ output); `/metrics` **không** có trên listener public (404); counter tăng đúng sau 1 webhook trùng / 1 xung đột giữ căn; `-race` với 50 request song song.

## 7. TASK 6/6 — Host đăng nhập web (V4a, cắt sang W6 nếu hết giờ)

Luồng: admin `/login` -> `GET /auth/zalo/web/start` (sinh `state` + `code_verifier`, lưu Redis 10', cookie `__Host-vs_oauth` HttpOnly) -> Zalo -> `GET /auth/zalo/web/callback?code&state` -> đổi code (secret phía server) -> Graph `me` -> membership role host -> refresh token (32 byte, lưu SHA-256 bảng `web_sessions`, cookie `__Host-vs_refresh` HttpOnly Secure SameSite=Strict Path=/auth, 7 ngày, **xoay vòng mỗi lần dùng, phát hiện dùng lại -> thu hồi cả chuỗi**) -> `POST /auth/session/refresh` (kiểm `Origin`) -> JWT 15' trong RAM. Logout xóa cookie + revoke. **Endpoint OAuth Zalo v4 (`oauth.zaloapp.com/v4/...`) là giả định — U2 xác minh.**

**Test ĐỎ**: `state` sai/hết hạn -> 400; dùng lại refresh token cũ -> 401 + cả chuỗi bị thu hồi; `Origin` lạ -> 403; cookie có đủ cờ; CTV đăng nhập web -> 403.

## 8. Lịch 5 ngày + Định nghĩa XONG

| Ngày | Việc |
|---|---|
| 1 | TASK 1 backend (Graph client giả, exchange, signing key, hàm definer, rate limit) |
| 2 | TASK 1 Mini App + TASK 2 (mời/thu hồi) |
| 3 | TASK 3 TrustStay (migration 010, token, public page, webhook nhánh VF) |
| 4 | TASK 4 check-in (arrivals, role gate, scanner, `packages/cccd-core`) |
| 5 | TASK 5 metrics + TASK 6 nếu còn giờ; `happy-dom` nếu đã ≥ 2026-11-03; E2E stack thật |

XONG = lint 0 + `go test -race` xanh (0 SKIP RLS) + `pnpm -r exec tsc` 0 + vitest xanh + `next build` + E2E Chromium (Mini App: exchange giả -> giữ căn -> phiếu TrustStay; admin: mời CTV, trang `/v/...`) + STATE cập nhật + không log/commit secret (App Secret, khóa ký, mã mời, access token Zalo).

## 9. Rủi ro & phương án

| Rủi ro | Ảnh hưởng | Giảm thiểu |
|---|---|---|
| Hợp đồng Graph/OAuth Zalo khác giả định | TASK 1/6 sai khi chạy thật | Adapter tách biệt + `cmd/zaloprobe` (U2) trước khi bật prod; feature flag giữ devtoken ở dev |
| D3: PayOS không bắn webhook cho chuyển khoản trực tiếp | V5(a) không chạy | Payment link 2.000đ bằng key Host; tạm thời V5(b) duyệt tay có audit |
| Hàm `SECURITY DEFINER` mở rộng quyền | Rò membership chéo host | Chỉ trả cột tối thiểu, `search_path` cố định, test RLS PG thật |
| `scanQRCode` lưu ảnh phía Zalo | Rủi ro NĐ 356/2025 | U5 xác minh; nếu có lưu -> chuyển V7(b) WASM |
| Lộ khóa ký TrustStay | Badge giả | Khóa riêng, `kid` + danh sách thu hồi, không dùng lại khóa JWT |
