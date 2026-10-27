# 06 — Tuần 4: Giao diện CTV + Host (plan, user DUYỆT W0-W11 2026-10-27)

> Quy trình mỗi task: B1 plan (chờ OK) -> B2 test ĐỎ -> B3 code XANH -> B4 verify -> B5 STATE.md.
> Thứ tự: TASK 1/4 backend nền -> 2/4 API đọc -> 3/4 Mini App CTV -> 4/4 admin Host.

## 0. Hiện trạng đã xác minh (2026-10-27)

- Nhánh làm việc đã chứa trọn `claude/villasync-week3-payment-a9uy08` (HEAD `21c4a42`, có 007) -> không merge.
- Route thật (grep `mux.Handle*`): `POST /api/holds`, `POST /api/holds/{id}/payment-qr`, `POST /webhooks/payos/{channel}`,
  `POST /api/bookings/{id}/checkin`, `GET|PUT /api/properties/{id}/pricing`, `PUT /api/properties/{id}/rate-overrides`,
  `DELETE /api/properties/{id}/rate-overrides/{night}`. Chưa có `cmd/`, chưa có middleware, chưa có API đọc.
- Toolchain: pnpm `12.15.0`, Node `22.22.0`; `go` hệ thống 1.24.7 -> `GOTOOLCHAIN` tự kéo 1.27 theo `go.mod`.
- `hold_locks.status` không bao giờ thành `EXPIRED` (không có job dọn) -> trạng thái phải SUY RA theo giờ (W10).

### 0a. LỖI LÕI phát hiện khi đọc code (chặn W4)

`properties.occupied_mask` **không theo đêm**. `CommitBookingTx` OR `room_mask` vào mask toàn cục; `CreateHold` lọc theo mask đó.
-> Đặt phòng 0 cho 1 đêm = phòng 0 **khóa vĩnh viễn** mọi ngày. Lịch theo đêm (W4) không thể đúng nếu giữ logic này.
Sửa đúng = tính chiếm dụng từ `bookings` giao khoảng đêm. Việc này **làm vỡ 5 test pgxmock cũ** mã hóa hành vi sai:
`booking/commit_booking_test.go`, `booking/commit_booking_tx_test.go`, `payment/hold_create_idempotency_test.go`,
`payment/hold_create_fixture_test.go`, `payment/deposit_webhook_handler_test.go` -> **cần user cho phép sửa (W0)**.

## 1. Bảng quyết định (khuyến nghị in đậm)

| # | Câu hỏi | Phương án | Khuyến nghị |
|---|---|---|---|
| **W0** | Chiếm dụng theo đêm | (a) bỏ dùng `occupied_mask`; dưới `FOR UPDATE` property: `SELECT COALESCE(bit_or(room_mask),0) FROM bookings WHERE property_id=$1 AND status='CONFIRMED' AND check_in < $3 AND check_out > $2`; sửa 5 test cũ cho khớp SQL mới · (b) giữ mask toàn cục, lịch lệch với API giữ căn · (c) hoãn T5 | **(a)** trong TASK 2/4; cột `occupied_mask` để nguyên (drop ở migration sau). Test đỏ mới: đặt đêm 1-2 rồi giữ đêm 3-4 cùng phòng -> phải 201 |
| W1 | Layout frontend | pnpm workspace trong `frontend/`: `apps/ctv-miniapp` (Vite 8 + React 19 + zmp-sdk + zmp-ui), `apps/host-admin` (Next.js 16 App Router), `packages/api-contract` (zod + client tiêm `FetchFn`). Root giữ `src/features/zero-image-checkin` (tsc + test cũ xanh) | **Như đề bài**. `features/ctv-calendar` chuyển vào `apps/ctv-miniapp/src/features/ctv-calendar/` (xóa `.gitkeep` cũ, sửa link 04). Root vào `pnpm -r` qua `includeWorkspaceRoot` (xác minh ở TASK 3) |
| W1b | TS 7 (native, không có JS API cổ điển) vs `next build` type-check | (a) `typescript.ignoreBuildErrors: true` + gate type bằng `tsc --noEmit` TS7 · (b) ghim TS 5.x riêng host-admin | **(a)**; gate tsc vẫn bắt buộc trong §6. Chỉ áp dụng nếu `next build` thật sự vỡ với TS7 (thử trước). **Kết quả: không cần** — Next 16.4 type-check qua CLI `tsc` (TS 7 chạy được) |
| W2 | Auth | K1 JWT **EdDSA (Ed25519) cố định**, `github.com/golang-jwt/jwt/v5 v5.3.1` (2026-01-28), `WithValidMethods(["EdDSA"])`. K2 claims `sub, hid(int64), role(host\|ctv), iss="villasync", aud="villasync-api", exp, iat`; `exp-iat ≤ 15'`, leeway 30s. K3 thu hồi trễ ≤ 15'. K4 `AUTH_JWT_PUBLIC_KEYS="kid:base64pub,…"`, header `kid` thiếu/lạ -> 401. K5 401 `{error:missing_token\|invalid_token}` + `WWW-Authenticate: Bearer`; `Authorization` > 4 KB -> 401; log chỉ lý do nhóm | **K1-K5 như trên**. Phát hành: `cmd/devtoken` (private key CHỈ từ env `DEVTOKEN_PRIVATE_KEY` / file ngoài repo; `.gitignore` `*.key`). Zalo login exchange = nợ Tuần 5 |
| W2b | UI biết vai trò | (a) `GET /api/me` -> `{sub, hostId, role}` · (b) client tự decode JWT | **(a)** (không tin decode phía client) |
| W3 | Cập nhật trạng thái hold | polling vs SSE | **Polling** `GET /api/holds/{id}` 5s; lỗi mạng backoff ×2 tới 30s; dừng khi `CONFIRMED`/`LATE_PAYMENT`/`EXPIRED`; tạm dừng khi tab ẩn |
| W4 | Lịch | `GET /api/properties/{id}/availability?from&to` (≤ 62 đêm, `to` loại trừ) | **`{allowedRooms:[i], nights:[{night, bookedRooms:[i], heldRooms:[i]}]}`** (allowed giống mọi đêm -> gửi 1 lần). booked = W0(a); held = Redis pipeline `HKEYS` field `r:<i>` ∪ `hold_locks` ACTIVE còn hard TTL; phòng booked thì không tính held (Postgres thắng). Probe property qua RLS TRƯỚC Redis |
| W5 | Thành viên CTV | migration 008 | **`host_members(host_id BIGINT FK hosts, user_id TEXT CHECK ^[A-Za-z0-9_-]{1,64}$, display_name TEXT NOT NULL ≤ 80, role CHECK host\|ctv, created_at, revoked_at, PK(host_id,user_id))`** + ENABLE/FORCE RLS. `GET /api/ctvs` (RoleHost) -> `{userId, displayName, role, createdAt, revokedAt}`. Middleware CHƯA tra bảng (K3, T5) |
| W5b | Ai tạo hold | thêm `hold_locks.created_by TEXT NULL` (sub JWT) ở 008, không FK (bảng FORCE RLS + member chưa bắt buộc) | **Có**: CTV chỉ xem hold của chính mình (`GET /api/holds/{id}` khác người -> 404), Host xem mọi hold |
| W6 | Báo cáo cọc | `GET /api/reports/deposits?from&to&cursor&limit` (RoleHost) | **Lọc theo ngày tạo hold (giờ VN)**, keyset `(created_at, id) DESC`, cursor opaque base64, limit 50 (≤ 200). Item: `holdId, paymentRef, propertyId, propertyName, checkIn, checkOut, rooms[], requiredAmount, receivedAmount, totalAmount, status, paymentFlag, bookingId, createdBy, createdAt`. **Không trả guestName** (tối thiểu dữ liệu; mở sau nếu cần). Index `(host_id, created_at DESC, id DESC)` ở 008 |
| W7 | Test frontend | vitest 5 + `@testing-library/react 16.3.3` + `happy-dom 21.0.1`; mock = `FetchFn` tiêm | **Như đề bài** + 1 smoke Playwright admin `@playwright/test 1.63.0` (khớp Chromium cài sẵn 1.63) |
| W8 | UI kit + font | Mini App `zmp-ui 1.11.14`; admin Tailwind `4.3.3` + `@tailwindcss/postcss 4.3.3` | **Như vậy**; font `@fontsource/be-vietnam-pro 5.3.0` (tự host, build không cần mạng Google Fonts). QR ảnh: `qrcode 1.5.4` + `@types/qrcode 1.5.6` |
| W9 | CORS / token phía client | Mini App khác origin API -> CORS allowlist env `CORS_ALLOWED_ORIGINS`, expose `Date`; admin gọi qua rewrite Next `/api/*` -> `API_ORIGIN` (env server, không `NEXT_PUBLIC`) | **Như vậy**. Token Tuần 4 = màn "dán dev token", giữ **trong RAM** (không localStorage, không trong bundle) |
| W10 | Trạng thái hold trả về | suy ra: `CONFIRMED` nếu status CONFIRMED; `LATE_PAYMENT` nếu flag LATE; `EXPIRED` nếu ACTIVE và `now ≥ hard`; còn lại `ACTIVE` (+ `payable = now < soft && còn thiếu`) | **Như vậy**; kèm `serverTime` (ms) để countdown |
| W11 | Countdown | offset = `serverTime − (t0+t1)/2` (bù RTT), cập nhật mỗi lần poll; POST dùng header `Date` | **Như vậy**; render `Asia/Ho_Chi_Minh`, `Intl.NumberFormat('vi-VN',{currency:'VND'})` |

Phiên bản npm: bản ổn định mới nhất phát hành ≤ 2026-10-13 (≥ 2 tuần): `react/react-dom 19.3.0` (admin; Mini App = 18.3.1 vì zmp-ui, xem STATE), `@types/react(-dom) 19.3.0`,
`next 16.4.0`, `vite 8.3.4`, `@vitejs/plugin-react 6.1.2`, `zmp-sdk 2.53.1`. Ghim chính xác (không `^`). Context7/source tra API trước khi code.

## 2. TASK 1/4 — Backend nền

| File (mới) | Nội dung |
|---|---|
| `internal/auth/jwt_keyset.go` | parse `AUTH_JWT_PUBLIC_KEYS` -> `map[kid]ed25519.PublicKey` (32 byte, kid `^[A-Za-z0-9_-]{1,32}$`) |
| `internal/auth/jwt_verifier.go` | `Verify(ctx, raw) (Principal, error)`: EdDSA only, iss/aud/exp/iat, leeway 30s, `exp-iat ≤ 15'`, `hid > 0`, role ∈ {host,ctv} |
| `internal/auth/bearer_middleware.go` | `Require(next)`: header ≤ 4 KB, `Bearer `; ok -> `tenant.WithHostID` + `WithRole` + `WithSubject`; lỗi -> 401 + `WWW-Authenticate` |
| `internal/auth/me_handler.go` | `GET /api/me` |
| `internal/tenant/host_subject.go` | `WithSubject/SubjectFromContext` (fail closed) |
| `internal/server/router.go` | root mux: `/api/` -> auth(apiMux), `/webhooks/` -> whMux, `GET /healthz`; CORS |
| `cmd/api/main.go` | env, `pgxpool`, redis, `http.Server{ReadHeaderTimeout 5s, Read 10s, Write 15s, Idle 60s}`, `signal.NotifyContext` -> `Shutdown(20s)` |
| `cmd/devtoken/main.go` | ký token từ key env/file; in token ra stdout, không log key |

Test ĐỎ: `alg:none`, HS256 ký bằng pubkey, kid lạ/thiếu, exp quá hạn, tuổi thọ > 15', aud/iss sai, hid ≤ 0, role lạ -> 401;
header 5 KB -> 401; CTV gọi `GET /api/properties/{id}/pricing` -> 403; Host -> 200; webhook không cần token;
log buffer không chứa token. Router test qua `httptest` + router thật.

## 3. TASK 2/4 — API đọc + W0

Migration `008_host_members_hold_creator.sql`: `host_members` (W5) + `hold_locks.created_by` + index báo cáo + index
`bookings(property_id, check_in, check_out) WHERE status='CONFIRMED'`. `CreateHold` ghi `created_by` từ subject.
Package mới `internal/catalog` (properties, availability), `internal/report` (deposits), `internal/members` (ctvs);
`payment/hold_status*.go` (`GET /api/holds/{id}`). Mỗi file 100-200 dòng.
Test PG thật: host A không thấy property/hold/báo cáo/CTV host B; lịch = booking PG + hold Redis (miniredis) + PG thắng khi lệch;
báo cáo có `LATE_PAYMENT`/`OVERPAID`, keyset không trùng/sót qua 2 trang; W0: booking đêm 1-2 không chặn hold đêm 3-4.

## 4. TASK 3/4 — Zalo Mini App CTV

`apps/ctv-miniapp/src/features/ctv-calendar/`: `property_picker`, `night_calendar`, `reserve_form`, `hold_qr_screen`,
`use_hold_polling`, `server_clock` (offset), `reserve_submit` (Idempotency-Key `crypto.randomUUID()` sinh 1 lần/lần bấm, retry giữ key).
zmp-sdk chỉ gọi sau readiness; `navigator.vibrate(100)` có guard khi còn 60s. Nút ≥ 18px, vùng chạm ≥ 44px.
Test: thành công; 409 `room_held`; mất mạng -> retry cùng key (đếm 1 key duy nhất); countdown hết -> khóa nút; lệch đồng hồ ±5' vẫn đúng;
cọc thiếu -> nút "QR phần còn lại" gọi `payment-qr`.

## 5. TASK 4/4 — Next.js admin Host

Trang: `/` lịch property, `/reports/deposits` (lọc ngày, cờ LATE/OVERPAID nổi bật), `/ctvs`, `/properties/[id]/pricing`
(zod khớp DB: rate 1..1e9, deposit% 1..100, override ≤ 90 đêm). `GET /api/me` role ≠ host -> trang 403.
Test: form chặn 0 / > 1e9 / % ngoài 1..100; báo cáo hiển thị VND + giờ VN; CTV token -> 403. Smoke Playwright (tùy chọn).

## 6. Còn mở (KHÔNG tự quyết)

- **D3 PayOS sandbox**: webhook có bắn cho QR tự build (không qua `createPaymentLink`) không? + webhook test lúc `confirmWebhook`
  có bị cửa sổ 5' chặn không? -> user tự kiểm. Tuần 4 UI không phụ thuộc kết quả (chỉ đọc trạng thái hold).
- Zalo login exchange (Zalo access token -> JWT nội bộ) + tra `host_members` khi verify = Tuần 5.
