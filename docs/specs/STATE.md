# STATE — Bối cảnh & Tiến độ

> **Đọc file này đầu mỗi session.** Nguồn sự thật DUY NHẤT về "đang ở đâu, làm gì tiếp".
> Luật = [AGENTS.md](../../AGENTS.md). Thiết kế = [specs](.). File này = trạng thái.

## Resume nhanh (dán vào prompt đầu session)
> "Đọc docs/specs/STATE.md + file spec liên quan. Tiếp tục task đang DOING."

## Đang làm gì
- **Phase:** Tuần 1 — Khóa lõi **XONG** ([04_roadmap](04_roadmap_6weeks.md)). Toàn backend: `golangci-lint` 0 issues + `go test -race ./...` xanh.
- **Phase:** Tuần 2 — Bảo mật dữ liệu **XONG**. Backend lint 0 + `go test -race` xanh (RLS test chạy PG thật); frontend `tsc` 0 + vitest xanh.
- **Phase:** Tuần 3 — Thanh toán VietQR phi lưu ký **XONG** (3/3). Backend lint 0 + `go test -race` xanh, 179 PASS, 0 SKIP. API tạo hold `POST /api/holds` + `Idempotency-Key` + báo giá cọc phía server (006) + FK tổng hợp tenant (007) + API Host nhập giá/override xong.
- **Phase:** Tuần 4 — Giao diện CTV + Host **XONG** (4/4, plan [06](06_week4_ui_plan.md)). Backend lint 0, `go test -race` 240 PASS 0 SKIP; frontend `pnpm -r exec tsc` 0 lỗi, vitest 44 (cũ) + 44 + 6 + 28 + 19 PASS; `next build` OK; Playwright smoke admin 3/3 + E2E Mini App trên stack thật.
- **DOING:** Tuần 5 — plan [07_week5_plan.md](07_week5_plan.md) ĐÃ DUYỆT (V1-V12 + X1-X5 + Y1-Y7 + Z1-Z10). TASK 1/6..5/6 **XONG**: backend lint 0, `go test -race` 388 PASS 0 SKIP; frontend `tsc` 0, vitest 274 PASS (không đổi); 2 build OK; E2E 5 stack thật (`/metrics` public=404 / internal=200; auth_rejected + http metric emit; label không chứa số; route = pattern không path) OK.
- **NEXT:** TASK 6/6 — Host đăng nhập web (V4a OAuth Zalo v4 + PKCE + refresh cookie), B1 chờ user OK; 07 §7 cho cắt sang W6 nếu hết giờ. User: U1-U6 (U2 `cmd/zaloprobe` xác minh cả endpoint OAuth v4).

## Checklist (cập nhật cuối mỗi task)
### Tuần 1 — Khóa lõi
- [x] holdlock: key theo đêm + room_mask, Lua multi-night atomic
- [x] idempotency webhook: INSERT ON CONFLICT DO NOTHING
- [x] booking commit txn: SELECT FOR UPDATE + bitmask
- [x] test `-race`: 2 CTV + 2 webhook trùng -> đúng 1 booking
### Tuần 2 — Bảo mật dữ liệu
- [x] RLS SET LOCAL + test isolation host A/B (`tenant.WithHostTx` + migration 002 FORCE RLS)
- [x] AES-256-GCM + HMAC blind index CCCD (`cccdvault` + `guest.FindBookingIDsByIDHMAC` + migration 003)
- [x] nối WASM decode (no image) + verify fill(0) finally (`checkin` API + `checkin_scan_pipeline.ts`; WASM decoder tiêm qua `PixelDecoder`)
### Tuần 3-6
- [x] T3: VietQR builder + parser/CRC cứng + FuzzParseTLV (`payment.BuildVietQR`, `ExtractNestedTag`)
- [x] T3: webhook PayOS ký số (timestamp trong phần ký) end-to-end + migration 004 (`payment.DepositWebhookHandler`, test PG thật: 2 webhook trùng -> 1 booking, ref chéo host -> không ghi)
- [x] T3: cọc thiếu -> remainder QR + `POST /api/holds/{id}/payment-qr` (`payment.HoldPaymentQRHandler`, `NewPaymentRef`, `httpjson.DecodeStrict`)
- [x] T4 1/4: `cmd/api` (router, timeouts, graceful shutdown) + middleware JWT EdDSA (K1-K5) + `GET /api/me` + CORS + `cmd/devtoken`
- [x] T4 2/4: W0 chiếm dụng theo đêm + migration 008 + `GET /api/properties`, `/api/properties/{id}/availability`, `/api/holds/{id}`, `/api/ctvs`, `/api/reports/deposits`
- [x] T4 3/4: Zalo Mini App CTV (`frontend/apps/ctv-miniapp` + `frontend/packages/api-contract`)
- [x] T4 4/4: Next.js admin Host (`frontend/apps/host-admin`: lịch, báo cáo cọc, CTV, giá + giá theo ngày; 403 cho CTV)
- [x] T5 1/6: đổi Zalo access token -> JWT (`POST /auth/zalo/exchange`, `zalo.GraphClient`, `auth.SessionIssuer`, `ratelimit`, migration 009, Mini App `ZaloSessionGate`, `cmd/zaloprobe`)
- [x] T5 2/6: mời & thu hồi CTV (migration 010 `ctv_invites`, `POST /api/ctv-invites`, `POST /auth/zalo/join`, `DELETE /api/ctvs/{userId}`, admin `InvitePanel`/`RevokeCtvButton`, Mini App `InviteJoinForm`)
- [x] T5 3a/6: STK + xác minh bằng giao dịch VF (migration 011, `bankaccount` API, nhánh VF webhook, QR loại STK thu hồi, admin "Tài khoản nhận tiền")
- [x] T5 3b/6: badge + phiếu kiểm tra + `GET /public/truststay/{token}` + trang công khai `/v/[token]` (Next SSR) + admin "TrustStay" + Mini App "Gửi link kiểm tra cho khách"
- [x] T5 4/6: check-in CCCD đầu-cuối (migration 012, role gate + `checked_in_at/by` + cửa sổ VN, `GET /api/bookings/arrivals`, `packages/cccd-core`, Mini App tab "Khách đến")
- [x] T5 5/6: Observability (`internal/metrics` registry riêng + Go/process collectors; listener nội bộ `METRICS_ADDR`; `infra/observability/*`)
- [ ] T5 6/6 (xem 07 §7) + Tuần 6 (xem 04_roadmap)

## Nhật ký quyết định (append-only, ngắn)
- 2026-10-26: Postgres `FOR UPDATE` = khóa thật; Redis = guard UX sớm.
- 2026-10-26: Idempotency theo event_id UNIQUE, không theo thời gian.
- 2026-10-26: Hold lock theo đêm + room_mask (code cũ khóa cả villa/1 đêm = sai).
- 2026-10-26: Redis Lua 5.1 không AND 64-bit tin cậy -> lưu mỗi bit phòng = field thưa `r:<idx>`. API Go vẫn nhận `roomMask uint64`.
- 2026-10-26: Release model A — xóa bit theo chính idem; chủ quyền thật do Postgres `FOR UPDATE` (§7), Redis = guard sớm.
- 2026-10-26: Dedupe webhook = INSERT-first (RowsAffected==0 -> trùng), không SELECT-then-INSERT (đua). Body chỉ lưu SHA-256, không log raw.
- 2026-10-26: Ghim `pgx/v5 v5.7.4` khớp `pgxmock/v4 v4.9.0` (v5.11 đổi interface `Rows.TypeMap`).
- 2026-10-26: RLS host set qua `SELECT set_config('app.current_host_id',$1,true)` — `SET LOCAL` không bind param được.
- 2026-10-26: Rollback trong defer chỉ khi `err != nil`; bỏ qua đúng `pgx.ErrTxClosed`, lỗi khác `errors.Join`. Không nuốt lỗi.

- 2026-10-26: Mọi query nghiệp vụ đi qua `tenant.WithHostTx` (Begin -> set_config local -> fn(tx) -> Commit). Code nghiệp vụ chỉ nhận `pgx.Tx`, không nhận pool.
- 2026-10-26: `ENABLE RLS` miễn trừ table owner -> thêm `002` `FORCE ROW LEVEL SECURITY`. App role phải NOSUPERUSER + NOBYPASSRLS.
- 2026-10-26: Test RLS = Postgres thật qua `TEST_DATABASE_URL` (superuser cluster test riêng), không mock. Không có DSN -> `t.Skip`.
- 2026-10-26: CCCD blob = `nonce(12)‖ct‖tag(16)` qua `cipher.NewGCMWithRandomNonce`, AAD `villasync:cccd:v1`. 2 key env `CCCD_ENC_KEY`/`CCCD_HMAC_KEY` (base64 32B), cấm trùng nhau.
- 2026-10-26: Tra khách cũ ở package `guest` (không phải `booking`) -> tránh import cycle với tenant test. Index `(host_id, id_number_hmac)` partial.
- 2026-10-26: API check-in chỉ nhận JSON `{idNumber, fullName}`: 1 KB cap, `DisallowUnknownFields`, chặn trailing JSON, non-JSON -> 415. Host lấy từ `tenant.HostIDFromContext` (thiếu -> 401).
- 2026-10-26: `withRAMWipe` cũ đưa ctx cho decoder -> bản sao `getImageData` không bị xóa. Nay tự lấy ImageData, `fill(0)` chính buffer đó trong `finally`.
- 2026-10-26: Lỗi CCCD = mã cố định (`CccdValidationError.code`), message không chèn chữ số. Thêm kiểm năm sinh index 3..5 vs DOB.
- 2026-10-26: Frontend toolchain: TypeScript 7 (strict + `noUncheckedIndexedAccess`), vitest 5, zod 4.
- 2026-10-26: Tuần 3 chốt: provider chính PayOS (xác minh docs trước Task 2); ref `VS`+8 Crockford base32; tiền về sau 18' -> cờ `LATE_PAYMENT`, trả thừa -> `OVERPAID` (không tự hoàn); fuzz seed chạy trong `go test`.

- 2026-10-26: TLV tag + length phải đúng 2 chữ số ASCII (`twoDigits`, bỏ `strconv.Atoi` nhận `-1`/`+5`). `"00-1AB"` panic `[4:3]` đã chứng minh bằng test đỏ.
- 2026-10-26: `VerifyCRC16` bắt buộc `6304` trước CRC, so hoa/thường như nhau; lỗi không echo CRC. Builder luôn xuất CRC HOA.
- 2026-10-26: Đọc tag lồng (38/62) qua `ExtractNestedTag(ctx, fields, path...)` tái dùng `ParseTLV`. Builder chỉ nhận ASCII qua regex -> độ dài TLV = byte.

- 2026-10-26: PayOS: chữ ký trên `data` (sort key), không có timestamp riêng -> 5' kiểm `transactionDateTime` đã ký. Nguồn = SDK Go chính thức v1.0.7 (payos.vn bị chặn trong container).
- 2026-10-26: Key PayOS theo Host: URL `/webhooks/payos/{channelToken}` -> `payos_channels` (SHA-256 token, key AES-GCM). Host biết TRƯỚC khi đọc body -> `hold_locks` FORCE RLS được.
- 2026-10-26: Dedupe + cộng tiền + booking trong 1 `WithHostTx` (`booking.CommitBookingTx` tách từ `CommitBooking`, chữ ký cũ giữ). Lỗi hạ tầng -> rollback cả dedupe -> 500 -> PayOS retry; kết quả nghiệp vụ -> 200 + status.
- 2026-10-26: Xóa `VerifyHMACSHA256` (lỗi #3, không ai gọi); `ProcessDeposit` giữ ở `deposit_status.go`. Event id `payos:<host>:<reference>`.
- 2026-10-26: Migration 004 NOT NULL trên `hold_locks` -> deploy khi bảng trống (hold sống ≤ 18').

- 2026-10-26: Body JSON strict dùng chung `httpjson.DecodeStrict` (tách từ checkin; test checkin cũ không đổi, vẫn xanh).
- 2026-10-26: `POST /api/holds/{id}/payment-qr` body `{bankAccountId?}`: chỉ CHỌN trong STK Host đã verify (RLS + `verified_at IS NOT NULL`); field lạ -> 400. Cấp QR khi `ACTIVE` + còn thiếu > 0 + trước soft TTL, ngược lại 409.
- 2026-10-26: (user chốt) Chặn cấp QR từ mốc soft TTL 15' (`now < soft_expires_at`); 3' grace tới hard TTL chỉ để nhận webhook trễ. Response thêm `softExpiresAt` cho countdown UI.
- 2026-10-26: `NewPaymentRef`: 5 byte `crypto/rand` = 8 ký hiệu 5-bit Crockford, không modulo bias.

- 2026-10-26: `POST /api/holds` (F1-F4 user duyệt): host từ ctx; `rooms:[idx]` (không nhận uint64 mask, JS mất chính xác > 2^53); `depositAmount` từ body (MVP, chờ bảng giá); idem key server sinh.
- 2026-10-26: Tạo hold kiểm property qua RLS + STK verify TRƯỚC Redis Acquire: key Redis không chứa host -> chặn khóa chéo property host khác. Lỗi sau Acquire -> Release bù (ctx `WithoutCancel` + timeout 5s, lỗi `errors.Join`).
- 2026-10-26: Trùng `payment_ref` -> `INSERT ... ON CONFLICT (payment_ref) DO NOTHING RETURNING id`, hết dòng -> ref mới (tối đa 3), cùng txn (unique_violation sẽ abort txn).

- 2026-10-26: `Idempotency-Key` cho `POST /api/holds` (G1-G3 user duyệt): tùy chọn; `^[A-Za-z0-9_-]{8,64}$`, theo Host, không hết hạn (migration 005: `client_idempotency_key` + `request_hash`, UNIQUE (host_id, key)). Cùng key+payload -> 201 + `Idempotent-Replayed: true`; payload khác -> 422; hold hết payable -> 409.
- 2026-10-26: Đồng thời cùng key -> `pg_advisory_xact_lock(sha256(host,key)[:8])` trong txn: request sau thấy hold đã commit -> replay, không chạm Redis (tránh Release bù nhả nhầm lock của request đầu). Replay QR = số còn thiếu (không gây trả thừa).

- 2026-10-26: Migration 006 (H1-H5 user duyệt): `property_pricing` (giá/phòng/đêm thường + cuối tuần = đêm T6/T7, `deposit_percent`) + `property_rate_overrides` (theo ngày, ưu tiên nhất), FORCE RLS; giá ≤ 1e9 -> tổng ≤ 13 chữ số. `hold_locks.total_amount`.
- 2026-10-26: Cọc do server tính: `ceil(total × % / 100)` làm tròn lên 1.000 VND, không vượt total. Body gửi `depositAmount` -> 400. Chưa có giá -> 409 `pricing_not_configured` (trước Redis). Hash `Idempotency-Key` bỏ deposit.
- 2026-10-26: FK tổng hợp `(property_id, host_id) -> properties(id, host_id)` cho bảng giá: RLS WITH CHECK chỉ chứng minh host_id = người gọi, FK chứng minh property thuộc host đó (chặn Host A định giá property Host B).

- 2026-10-26: Migration 007 (I1-I2 user duyệt): FK tổng hợp `bookings(property_id, host_id)`, `hold_locks(property_id, host_id)`, `hold_locks(booking_id, host_id) -> bookings(id, host_id)`; FK đơn cũ xóa theo tra `pg_constraint`.
- 2026-10-26: Thêm FK có validate trên bảng FORCE RLS: owner chạy join validate BỊ RLS lọc (và `app.current_host_id` chưa set -> lỗi). Set host giả = chỉ validate 1 host -> SAI. Cách đúng: `NO FORCE` -> ADD FK -> `FORCE` lại trong CÙNG txn (DDL giữ ACCESS EXCLUSIVE tới COMMIT). Test: dữ liệu chéo host cũ -> 007 abort `23503`, FORCE còn nguyên. Áp dụng cho mọi migration FK sau này.

- 2026-10-26: API giá Host (J1-J4 user duyệt), package `pricing`: `GET|PUT /api/properties/{id}/pricing`, `PUT /api/properties/{id}/rate-overrides` (lô ≤ 90 đêm, hôm nay..+730, upsert 1 câu `unnest($n::text[], $m::bigint[])`), `DELETE .../rate-overrides/{night}`. Probe property qua RLS trước -> 404 ổn định.
- 2026-10-26: `tenant.Role` (`RoleHost`/`RoleCTV`) qua `WithRole`/`RoleFromContext`; thiếu/lạ -> không có role (fail closed). API giá bắt buộc `RoleHost` (403) vì CTV dùng chung tenant của Host cho hold.

- 2026-10-27: Tuần 4 (W0-W11 user duyệt): xem bảng 06 §1. W0 = chiếm dụng tính từ `bookings` giao khoảng đêm (bỏ `occupied_mask` toàn cục).
- 2026-10-27: Auth: `golang-jwt/jwt/v5 v5.3.1`, chỉ `EdDSA` (`WithValidMethods` kiểm alg TRƯỚC keyfunc -> `none`/HS256-pubkey không chạm key). `hid` giải mã thẳng `int64` (chuỗi/thập phân -> 401). `exp-iat` ≤ 15', leeway 30s, iss `villasync`, aud `villasync-api`. Log chỉ `reason` nhóm (`missing/oversize/scheme/unknown_key/signature/expired/claims/malformed`).
- 2026-10-27: Router: `/api/` = CORS -> auth -> timeout 10s ctx; `/webhooks/` ngoài auth; `GET /healthz`. Preflight trả TRƯỚC auth; origin chính xác (prod chỉ https), không Allow-Credentials, expose `Date, Idempotent-Replayed`.
- 2026-10-27: Graceful: `errgroup` Serve + Shutdown(20s); request ctx tách khỏi tín hiệu (`WithoutCancel`) để drain không bị cắt. Server timeouts 5/10/15/60s, header ≤ 64 KB, Authorization ≤ 4 KB.
- 2026-10-27: `cmd/devtoken`: `-gen-key` tạo seed 0600 `O_EXCL` (không ghi đè) chỉ in `kid:pub`; ký từ `-key-file`/`DEVTOKEN_PRIVATE_KEY`. `.gitignore` `*.key`.
- 2026-10-27: W0 làm: `booking.BookedMask` = `bit_or(room_mask)` bookings CONFIRMED giao `[in,out)`; `CommitBookingTx` = `SELECT allowed_mask ... FOR UPDATE` rồi câu RIÊNG đọc chiếm dụng (READ COMMITTED: subquery trong câu FOR UPDATE dùng snapshot cũ sau khi chờ lock -> double-book). Bỏ ghi `occupied_mask` (cột còn, drop sau). Test PG thật: 8 commit chồng đêm đồng thời -> đúng 1.
- 2026-10-27: Sửa 5 test pgxmock cũ cho W0 (user duyệt): `commit_booking_test.go`, `commit_booking_tx_test.go`, `hold_create_fixture_test.go`, `hold_create_idempotency_test.go`, `deposit_webhook_handler_test.go` — chỉ đổi kỳ vọng SQL (mask theo đêm) + thêm arg `created_by`.
- 2026-10-27: Migration 008: `host_members` (FORCE RLS, PK host_id+user_id), `hold_locks.created_by` (sub JWT, không FK), index báo cáo + lịch. `holdRequestHash` gồm creator -> CTV khác dùng lại key = 422, không replay hold người khác.
- 2026-10-27: `GET /api/holds/{id}`: trạng thái suy ra CONFIRMED > LATE_PAYMENT > EXPIRED (hard TTL) > ACTIVE; `payable` = ACTIVE + trước soft + còn thiếu; `serverTime`. CTV chỉ hold của mình (khác -> 404 như host khác).
- 2026-10-27: Lịch: probe property qua RLS TRƯỚC Redis; held = Redis (bit còn trong hard TTL của CHÍNH nó, đọc `s:<i>`) ∪ hold_locks ACTIVE còn hard TTL, trừ booked. Redis lỗi -> trả từ Postgres + log degraded.
- 2026-10-27: Báo cáo cọc: ngày VN bao gồm 2 đầu (≤ 366 ngày), keyset `(created_at,id) DESC`, cursor base64url, limit 1..200; không có guestName.
- 2026-10-27: (user duyệt) Lua acquire: owner KHÁC idem chỉ chặn khi còn trong hard TTL của chính nó (`s:<i>` - soft + hard > now); EXPIRE key-đêm bị hold sau làm mới không còn kéo dài khóa phòng cũ. Release vẫn theo idem -> hold cũ không xóa được bit đã bị ghi đè.
- 2026-10-27: (user duyệt) `payment-qr`: CTV dùng `selectPayableOwnHoldSQL` (`AND created_by = $2`) -> hold CTV khác = 404; Host giữ SQL cũ (test QR cũ không đổi).
- 2026-10-27: Frontend = pnpm workspace trong `frontend/` (W1): root (`src/features/zero-image-checkin`, `includeWorkspaceRoot`, vitest chỉ `src/`), `apps/ctv-miniapp`, `packages/api-contract`. Version ghim chính xác qua `catalog:` (phát hành ≤ 2026-10-13); `overrides: vite 8.3.4`.
- 2026-10-27: Mini App dùng **React 18.3.1** (`catalog:react18`): zmp-ui 1.11.14 build cho React 18 (`react-is ^18`, `@react-spring 9.5.5`). Admin Next.js vẫn React 19.
- 2026-10-27: Context7 lỗi mạng -> tra API zmp-ui/zmp-sdk từ `node_modules` (typings + ESM). zmp-ui `Page` cần Router -> feature không dùng `Page`, shell bọc `ZMPRouter`. zmp-ui Input label là `<span>` -> thêm `aria-label`.
- 2026-10-27: zmp-sdk tự gọi `login` khi import và để rejection không bắt ngoài Zalo -> chỉ `import("zmp-sdk")` khi UA chứa `zalo` (giống `appEnv/getEnv` của SDK). Rung = `navigator.vibrate(100)` có guard (zmp `vibrate` cần xin quyền).
- 2026-10-27: Countdown: header `Date` chỉ chính xác tới giây (E2E thấy `15:01`) -> `POST /api/holds` + `payment-qr` trả thêm `serverTime` (ms, cùng `now` tính expiry); client ưu tiên `serverTime` body, fallback `Date`+500ms; offset bù nửa RTT.
- 2026-10-27: Idempotency-Key = `crypto.randomUUID()` (fallback 16 byte `getRandomValues` hex), 1 key/lần bấm; giữ khi lỗi mạng/5xx với CÙNG input, bỏ khi 4xx/đổi input; bấm khi đang gửi bị bỏ qua.
- 2026-10-27: QR render = SVG từ `qrcode` (không canvas). Token dev chỉ trong RAM (`useRef`), xóa ô nhập sau khi gửi, không localStorage.
- 2026-10-27: Admin = Next.js App Router, mọi màn client component; token dev chỉ trong RAM (`AuthProvider` ref), `/api/*` rewrite tới `API_ORIGIN` (env server, lúc build). `GET /api/me` role ≠ host -> trang 403. Header bảo mật (DENY frame, nosniff, no-referrer), `poweredByHeader: false`, `images.unoptimized` (không dùng next/image).
- 2026-10-27: W1b: Next 16.4 mặc định `useTypeScriptCli` -> build type-check bằng CLI `tsc` của TS 7; KHÔNG cần `ignoreBuildErrors`. `next-env.d.ts` gitignore (import `.next/types`, vỡ tsc trên checkout sạch).
- 2026-10-27: **Ngoại lệ bảo mật**: `next 16.4.1` (13 ngày, thiếu 1 ngày so với quy tắc ≥ 2 tuần) vì 16.4.0 dính GHSA-2464-fhr4-w9xw + GHSA-673q-mjm6-r5xr (critical RCE) + GHSA-p3m5-59mp-jv5r (DoS) — xác minh qua npm advisory bulk API, không theo lời nhắc tự động của `next build`.
- 2026-10-27: Formatter VN dùng chung -> `packages/vi-format` (chuyển từ Mini App, thêm `formatVnDateTime`). Form giá/override validate bằng schema hợp đồng (= DB CHECK) trước khi gọi API; override gửi 1 lô ≤ 90 đêm.
- 2026-10-27: (user duyệt) giữ `next 16.4.1` làm ngoại lệ bảo mật; `happy-dom` nâng 21.0.4 khi đủ 2 tuần (≥ 2026-11-03); advisory moderate bắc cầu từ zmp-ui/zmp-sdk chờ thư viện Zalo cập nhật.
- 2026-10-27: Plan Tuần 5 (07): đăng nhập CTV = `getAccessToken()` -> server đổi qua Graph `me` + `appsecret_proof` (API duy nhất có tài liệu trong zmp-sdk 2.53.1). Domain Zalo bị chặn trong container -> hợp đồng xác minh bằng `cmd/zaloprobe` trên máy user (U2).

- 2026-10-27: (user duyệt) Tuần 5 V1-V12 theo 07; X1-X5 theo khuyến nghị; U1-U5 chưa có -> code theo giả định, ghi "GIẢ ĐỊNH chờ Ux".
- 2026-10-27: X1: tra membership trước khi biết host = policy `host_members_self_lookup FOR SELECT USING (user_id = current_setting('app.current_user_id', true))` (009), KHÔNG dùng SECURITY DEFINER: owner NOBYPASSRLS + FORCE RLS -> hàm definer vẫn bị lọc. `tenant.WithUserTx` set `app.current_user_id` + `app.current_host_id='0'` (host 0 không sở hữu dòng nào; giữ cast `::BIGINT` của policy host hợp lệ trên session tái dùng). Ghi/sửa vẫn chỉ qua policy host.
- 2026-10-27: X2: `POST /auth/zalo/exchange {accessToken, hostId?}` -> 200 union `{kind:"session", token, expiresAt, serverTime, hostId, role}` | `{kind:"choose_host", hosts:[{hostId, hostName, role}]}`; 400 `invalid_body` (token ASCII in được 1..2048, body ≤ 4 KB), 401 `zalo_token_invalid`, 403 `not_member` (cả khi `hostId` không thuộc user — không oracle), 503 `zalo_unavailable`, `Cache-Control: no-store`. Membership kiểm mỗi lần đổi -> thu hồi có hiệu lực ≤ 15' (K3). Log chỉ `result` + `host_id`, không Zalo id/token/JWT.
- 2026-10-27: X3: `ZALO_APP_SECRET` (≥ 16 ký tự) + `AUTH_JWT_SIGNING_KEY` (`kid:seed`, public phải có trong `AUTH_JWT_PUBLIC_KEYS` cùng kid, so constant-time) cùng có hoặc cùng không; thiếu cả 2 -> exchange tắt (dev/staging); prod bắt buộc. `ZALO_APP_ID` để TASK 6 (exchange Mini App không cần). `ZALO_GRAPH_BASE_URL` scheme://host, prod chỉ https.
- 2026-10-27: X4 (GIẢ ĐỊNH chờ U2): Graph `GET /v2.0/me?fields=id`, header `access_token` + `appsecret_proof`; HTTP 4xx hoặc `error ≠ 0` -> token sai; 5xx/timeout/body lạ/id không phải chữ số -> 503. Client timeout 5s, body ≤ 64 KB, KHÔNG theo redirect (header `access_token` tự đặt sẽ bị gửi lại sang host đích — Go chỉ bỏ Authorization/Cookie).
- 2026-10-27: X5/V11: `ratelimit.FixedWindow` Lua INCR+PEXPIRE, key `<env>:villasync:ratelimit:<route>:<sha256(ip)[:8] hex>` (không lưu IP thô). IP = `CF-Connecting-IP` chỉ khi peer ∈ `TRUSTED_PROXY_CIDRS` (CIDR bắt buộc, IP trần bị từ chối). `/auth/*` 20/phút -> 429 + `Retry-After`. Redis lỗi -> **fail closed 503** `rate_limit_unavailable`. Router: `/auth/` = CORS -> guard -> timeout 10s; thiếu guard -> không mount (404).
- 2026-10-27: Mini App: `ZaloSessionGate` + `useZaloSession` — JWT trong ref (RAM), đổi lại bằng token Zalo MỚI khi còn 2' theo giờ server; lỗi mạng/5xx/429 -> backoff 1..30s (đang dùng thì giữ app), 401/SDK lỗi -> nút Thử lại, 403 -> màn mã mời. `pickLoginMode`: trong Zalo = exchange thật; bản build ngoài Zalo = "Mở trong Zalo" (DevTokenGate bị loại khỏi bundle prod nhờ guard `import.meta.env.DEV` literal — đã grep `dist/`); dev ngoài Zalo + `VITE_DEV_ZALO_ACCESS_TOKEN` (token GIẢ cho Graph giả) = luồng exchange cho E2E.
- 2026-10-27: `cmd/zaloprobe` (U2): token qua stdin, secret qua env; in `http_status/error_code/has_id/id_len/verdict`, không in token/id/tên.
- 2026-10-27: `tenant.WithHostTx` tách vòng đời txn sang `withScopedTx` dùng chung với `WithUserTx` (SQL + thứ tự không đổi, test cũ xanh).
- 2026-10-27: (user duyệt) TASK 2/6 Y1-Y7 theo khuyến nghị. Migration đánh số **010** (009 đã ship); TrustStay (07 §4) -> **011**.
- 2026-10-27: Y1/Y2: mã mời `VI` + 10 Crockford (50 bit, 7 byte `crypto/rand` lấy 50 bit thấp, không modulo bias), hiển thị `VI-XXXXX-XXXXX`, TTL 48h, lưu SHA-256 (không pepper). Chuẩn hóa giống nhau ở Go + TS: bỏ khoảng trắng/`-`, hoa, sau `VI` thì O->0, I/L->1; ký tự khác -> sai.
- 2026-10-27: Y3: `ctv_invites` FORCE RLS: `host_isolation` (FOR ALL) + `redeem_select`/`redeem_update` theo `app.invite_code_sha256` (hex). `tenant.WithRedeemTx` = 1 txn: set user + host 0 + hash -> UPDATE tiêu mã RETURNING host_id -> `enterHost` -> upsert `host_members` -> COMMIT; lỗi bất kỳ -> rollback, mã KHÔNG bị tiêu. `withScopedTx` nhận nhiều arg.
- 2026-10-27: Y4: upsert `ON CONFLICT DO UPDATE ... WHERE role='ctv' AND revoked_at IS NOT NULL` -> CTV bị thu hồi dùng mã mới = kích hoạt lại + đổi tên; dòng đang hoạt động (CTV hoặc Host) -> 409 `already_member`, mã còn nguyên. 2 join đồng thời cùng mã: UPDATE ... `used_at IS NULL` chờ row lock -> đúng 1 thành công (test PG thật 6 goroutine).
- 2026-10-27: Y5: ≤ 20 mã chưa dùng còn hạn/Host -> 409 `too_many_invites`; `pg_advisory_xact_lock(hashtextextended('villasync:ctv_invites:'||host,0))` tuần tự hóa tạo mã cùng Host. Mã chỉ trong response 201 (`no-store`), không log.
- 2026-10-27: Y6: `DELETE /api/ctvs/{userId}` chỉ Host, chỉ dòng `role='ctv'`, `revoked_at = COALESCE(revoked_at, now())` (idempotent 204), không có/host khác/dòng Host -> 404, id sai -> 400. Log theo route pattern (path chứa Zalo id). Hold của CTV giữ nguyên; JWT cũ sống ≤ 15' (K3).
- 2026-10-27: Y7: `POST /auth/zalo/join {accessToken, code, displayName}` -> 200 session (cùng `writeSession` với exchange); mã sai dạng -> 400 `invite_invalid` TRƯỚC Graph (không tốn call); sai/hết hạn/đã dùng -> cùng 400 `invite_invalid`; tên trim 1..80 rune, không ký tự điều khiển. Log không có mã/hash/tên/Zalo id.
- 2026-10-27: Admin: `InvitePanel` (mã 1 lần + hạn giờ VN + sao chép, khóa nút khi đang tạo), `RevokeCtvButton` 2 bước (Thu hồi -> Xác nhận/Hủy) rồi tải lại danh sách. Mini App: `NotMemberScreen` + `InviteJoinForm` (kiểm cục bộ trước khi gửi); `useZaloSession.join` dùng token Zalo MỚI; 409 -> exchange thường.
- 2026-10-27: Sửa test do session viết: `session_gate.test.tsx` 2 chỗ `findByText(/mã mời/)` -> tiêu đề "Chưa có quyền vào lịch" (regex khớp thêm nút "Vào bằng mã mời"); `session_test_server.ts` định tuyến thêm `/auth/zalo/join` (cùng hàng đợi, thêm `joinBodies`).
- 2026-10-27: (user duyệt) TASK 3 Z1-Z10 theo khuyến nghị; tách 3a (STK + xác minh) / 3b (badge, phiếu, trang công khai).
- 2026-10-27: Migration 011: `host_bank_accounts` + `verify_code_sha256` (32B) / `verify_expires_at` (cặp cùng NULL) / `revoked_at`, unique partial index hash; `truststay_badges` (FORCE RLS, FK `(property_id, host_id)`, 1 badge sống/property). Cột mới nullable, không CHECK lên dòng cũ -> không cần validate trên bảng FORCE RLS.
- 2026-10-27: Z3: STK thu hồi bị loại khỏi QR — `selectVerifiedBankAccountSQL` thêm `AND revoked_at IS NULL` (test pgxmock cũ dùng chính hằng này -> vẫn xanh). Khai báo lại STK đã thu hồi = cùng dòng, về `pending`, phải xác minh lại; STK đang dùng -> 409 `already_exists`; ≤ 10 STK sống/Host (advisory lock) -> 409 `too_many_accounts`.
- 2026-10-27: Z4: `VF`+8 Crockford (40 bit), 24h, SHA-256, 1 mã sống/STK (mã mới ghi đè). Webhook: `applyDeposit` thấy `VF…` -> `applyBankVerify` (trước `VS…`): 1 câu UPDATE khớp hash + `account_no` = `data.accountNumber` (đã ký) + `verify_expires_at > transactionDateTime` + chưa verify + chưa thu hồi, RLS theo channel Host -> `BANK_VERIFIED`; ngược lại (kể cả < 2.000đ) -> `VERIFY_REJECTED`; dedupe như cũ. Không hoàn tiền/không booking (tiền của Host). **GIẢ ĐỊNH chờ U3**: PayOS bắn webhook chuyển khoản trực tiếp và `accountNumber` = STK thật.
- 2026-10-27: API `bankaccount` (chỉ Host, `no-store`): `GET/POST /api/bank-accounts`, `POST /api/bank-accounts/{id}/verify-code` (201 `{code, amount 2000, expiresAt, qr}`), `DELETE /api/bank-accounts/{id}` (idempotent 204). Log theo route pattern + account_id; không bao giờ log STK/mã VF/tên chủ TK. QR qua `payment.BuildTransferQR` tiêm vào (tránh vòng import).
- 2026-10-27: Admin `/bank-accounts`: form thêm STK (kiểm cục bộ), mã VF + QR 2.000đ + hạn giờ VN, thu hồi 2 bước (`TwoStepConfirmButton`). Admin thêm dep `qrcode` (cùng version catalog với Mini App).
- 2026-10-27: gofmt 2 test của session (`rls_zalo_exchange_integration_test.go`, `rls_zalo_join_integration_test.go`) — chỉ khoảng trắng. `internal/asmexport/asm_15col_excel_builder.go` (cũ) chưa gofmt — ngoài phạm vi, chưa sửa.
- 2026-10-27: 3b token: `base64url(JSON{v,k,kid,hid,pid,bid|hold,iat,exp?}) "." base64url(Ed25519(phần 1))`, base64 Strict không padding, ≤ 512 byte, JSON strict 1 giá trị; mọi lỗi (sửa 1 ký tự, khóa lạ, kid lạ, field lạ, sai hình dạng) = 1 lỗi -> 404 `not_found`. Badge: `iat = created_at` -> token tất định; phiếu: `exp = hard_expires_at`.
- 2026-10-27: Z5: `TRUSTSTAY_SIGNING_KEY` + `TRUSTSTAY_PUBLIC_KEYS` (xoay khóa) + `TRUSTSTAY_PUBLIC_BASE_URL` cùng có/không; prod bắt buộc; mọi khóa TrustStay phải KHÁC mọi khóa JWT (so byte). Test TASK 1 `TestLoadConfig_ProdRequiresZaloLogin` (session viết) sửa ca prod hợp lệ sang `trustEnv` vì prod giờ cần cả TrustStay.
- 2026-10-27: Z6/Z10 API: `POST|DELETE /api/properties/{id}/truststay-badge` (Host; POST create-or-get 200 `{url, token, createdAt}`, cần ≥ 1 STK xác minh -> else 409 `no_verified_bank_account`), `GET /api/holds/{id}/truststay` (Host hoặc CTV tạo hold; CTV khác -> 404; quá soft TTL/không ACTIVE -> 409 `hold_not_payable`), `GET /public/truststay/{token}` -> `{status valid|revoked|expired, kind badge|hold, propertyName, hostName, banks[≤5 {bin, bankName, bankFullName, accountNo, accountName, verifiedAt}], hold{paymentRef, amount còn thiếu, payBefore=soft}|null, checkedAt}`. Chỉ `valid` mới có STK/phiếu; không STK xác minh nào -> `revoked`. Không có host_id/created_by/tên khách.
- 2026-10-27: Router `/public/` = header `Cache-Control: no-store` + `X-Robots-Tag: noindex` (cả 429/503) -> guard 60/phút -> timeout, không bearer, không CORS (Next SSR gọi server-to-server). Z7: trang `/v/[token]` gửi `CF-Connecting-IP` của khách (chỉ khi dạng IP), API tin khi Next ∈ `TRUSTED_PROXY_CIDRS`.
- 2026-10-27: **Sửa lộ token vào log** (E2E phát hiện): `ratelimit.Middleware` (TASK 1) và `httpjson.Error/Write` (cũ) ghi `r.URL.Path` -> `/public/truststay/{token}` lộ token khi 429/lỗi ghi. Nay ghi `limiter` (tên route giới hạn) / `route` = `r.Pattern`. Test: `ratelimit_log_test.go` (đỏ trước), `json_response_log_test.go` (xác nhận đỏ trên code cũ bằng stash). Không test cũ nào phụ thuộc field `path`.
- 2026-10-27: Z8: bảng BIN -> tên ngân hàng sinh từ `vietnam-qr-pay@1.5.1` (npm, MIT, sha512 khớp registry) bằng `infra/scripts/gen_vietqr_bank_names.py` (regex, không chạy JS gói) -> `truststay/bank_names_vietqr.go` (58 BIN; 3 BIN đổi tên giữ cả 2 tên "A / B": 970406, 970414, 970449). BIN lạ -> "Ngân hàng (BIN …)". **U6**: đối chiếu với danh sách NAPAS.
- 2026-10-27: Admin: route group `(admin)` (nav + AuthProvider) tách khỏi root layout -> `/v/[token]` công khai không có nav; URL cũ giữ nguyên. Trang `/truststay` (lấy/chép/thu hồi badge). `TwoStepConfirmButton` chuyển sang `features/shared/`. `trustLinkSchema`: link phải https, riêng loopback dev được http (E2E phát hiện base dev là http).
- 2026-10-27: Mini App: `ShareCheckLinkButton` trên màn QR (chỉ khi còn hạn) -> `getHoldTicket` -> chép clipboard; webview chặn clipboard -> hiện link để giữ-chép (Z9).
- 2026-10-27: (user duyệt) TASK 4 C1-C8 theo khuyến nghị. C1 = duyệt sửa test cũ tối thiểu: `checkin_handler_test.go` helper `do` thêm `hostCtx` (role Host + subject); `checkin_store_test.go` viết lại theo SQL mới (SELECT FOR UPDATE + cột audit) — chỉ đổi kỳ vọng SQL/args, giữ tên + ý định.
- 2026-10-27: Migration 012: `bookings.checked_in_at/checked_in_by` (sub, không FK; nullable, không CHECK dòng cũ -> không cần validate trên bảng FORCE RLS), index `(host_id, check_in) WHERE status='CONFIRMED'`.
- 2026-10-27: C2 cửa sổ check-in: chỉ CONFIRMED và hôm nay (giờ VN) ∈ [check_in−1, check_out). Kiểm trong SQL `(now() AT TIME ZONE 'Asia/Ho_Chi_Minh')::date` (Postgres có tzdata riêng). Ngoài -> 409 `checkin_not_allowed`.
- 2026-10-27: C3 ghi đè (V8): store `SELECT … FOR UPDATE` đọc (in_window, already) rồi quyết; CTV đã check-in -> 409 `already_checked_in`, Host (`AllowOverwrite`) ghi đè -> 204. Khóa dòng -> 4 CTV đồng thời: đúng 1 thành công (test PG thật).
- 2026-10-27: Handler check-in: role gate Host|CTV (thiếu/lạ -> 403 TRƯỚC khi parse booking); `AllowOverwrite = role Host`; `CheckedInBy = sub`. Map lỗi: 404 `booking_not_found`, 409 `already_checked_in`/`checkin_not_allowed`. Log chỉ booking_id+status (không CCCD/tên).
- 2026-10-27: C4 `GET /api/bookings/arrivals?date=` (Host|CTV): date mặc định hôm nay VN, chỉ [hôm qua, mai] (ngoài -> 400); arrivals = booking CONFIRMED có `check_in = date`; trả `{bookingId, propertyId, propertyName, rooms[], checkIn, checkOut, guestName, checkedInAt}` — KHÔNG CCCD/checked_in_by. (Lưu ý: check-in ghi đè guest_name bằng tên CCCD.)
- 2026-10-27: C5 `packages/cccd-core`: `git mv` decoder + payload schema (và 44 test cũ: 27 vào cccd-core, 17 ở root) -> package; root 2 file `export * from "@villasync/cccd-core"` nên 44 test cũ KHÔNG đổi nội dung. api-contract + ctv-miniapp thêm dep workspace.
- 2026-10-27: Mini App: tab bar 2 tab (`MainTabs` + zmp-ui `BottomNavigation`): "Giữ căn" | "Khách đến". `GuestCheckinScreen`: danh sách -> chọn -> "Quét CCCD" (`scanQRCode` qua port, GIẢ ĐỊNH chờ U5 Zalo không lưu ảnh) hoặc "Nhập tay" -> `ConfirmCard` chỉ 4 số cuối (`maskCccd`) -> gửi `{idNumber,fullName}` -> rung + "Đã check-in" + tải lại. CCCD giải mã chỉ ở `pending`, xóa khi gửi/hủy. Màn xác nhận lift thanh nút trên BottomNavigation. Port quét prod = `zmpScanPort`; dev `VITE_DEV_CCCD_QR` cho E2E (loại khỏi bundle prod).
- 2026-10-27: api-contract `checkin_api.ts`: `listArrivals(date?)`, `submitCheckin(bookingId, idNumber, fullName)` (validate qua `buildCheckinPayload` của cccd-core trước khi gửi).
- 2026-10-28: (user duyệt) TASK 5 M1-M6 theo khuyến nghị. `internal/metrics`: registry RIÊNG (không `DefaultRegisterer`), `prometheus/client_golang v1.25.0` (ghim; kéo theo x/sync 0.23.0, x/text 0.42.0, protobuf 1.36.12, prometheus/common|client_model|procfs, beorn7/perks, munnerz/goautoneg, klauspost/cpuid — indirect, không trong danh sách ghim nhưng là phụ thuộc bắc cầu của prometheus).
- 2026-10-28: Metric: `http_request_duration_seconds{route,method,code_class}` + `auth_rejected_total{reason}` + `zalo_exchange_total{result}` + `webhook_verify_total{result}` + `webhook_verify_duration_seconds` + `deposit_outcome_total{status}` + `hold_lock_conflict_total` + `booking_commit_duration_seconds` + `ratelimit_rejected_total{route}` + Go/process collectors. M3: mọi label là enum (route pattern, method, code_class 2xx..5xx, reason, result, status); test regex chặn chữ số trong label (trừ code_class/le bucket).
- 2026-10-28: M1 tiêm metrics: `ratelimit.Observer`/`auth.Observer` (variadic Middleware/Require), functional option `WithExchangeMetrics`/`WithHoldConflictMetrics`/`WithWebhookMetrics`, `RouterConfig.AuthObserver`. Tất cả nil-safe -> test cũ không đổi. M2: `Metrics.Middleware` bọc ngoài router, `route = r.Pattern` đọc SAU next (rỗng -> "unmatched"); 401 trước inner mux -> route="/api/" (không lộ id).
- 2026-10-28: M5: listener thứ 2 `METRICS_ADDR` (mặc định `127.0.0.1:9091`, `off` = tắt) chạy cùng `errgroup` với API, graceful chung; `/metrics` + `/healthz`. `/metrics` KHÔNG mount trên router public (test 404). M6: `infra/observability/{prometheus.yml,alerts.yml,grafana_villasync.json}` (mẫu Home-lab).
- 2026-10-28: **Sửa lỗi lộ path trong log** (đã nêu ở Câu hỏi mở): `auth.Require` reject bỏ `r.URL.Path` (chứa Zalo id ở `/api/ctvs/{userId}`), chỉ log method+reason. Test cũ không phụ thuộc field path.
- 2026-10-28: (user duyệt) **TASK 6/6 XONG — Host đăng nhập web, W1-W7 theo khuyến nghị**. Luồng: `GET /auth/zalo/web/start` -> state + PKCE verifier (verifier vào Redis, state vào cookie Lax) -> 302 tới Zalo `/v4/permission` (S256 challenge); `GET /auth/zalo/web/callback` -> state khớp cookie + store (one-time `GetDel`) -> `ExchangeCode` (`/v4/access_token`, secret ở header `secret_key`) -> Graph `me` -> `ActiveMemberships` -> yêu cầu membership `host` (CTV -> 403 `not_host`) -> tạo phiên -> set refresh cookie -> 302 về `ADMIN_BASE_URL`.
- 2026-10-28: W3 PKCE RFC 7636 S256: `auth/pkce.go` `NewCodeVerifier` (32 byte base64url), `CodeChallenge`=base64url(sha256), `NewOAuthState`. Đổi tên tránh đụng `NewVerifier` của jwt_verifier.
- 2026-10-28: W5 refresh token XOAY VÒNG, chống tái dùng: `web_sessions` (013, KHÔNG RLS — tra trước khi biết host; chỉ lưu `token_sha256`, `chain_id`). `Rotate` SELECT ... FOR UPDATE: token đã `rotated` quay lại = trộm -> revoke CẢ chain rồi raise `ErrReuseDetected` SAU khi commit (revoke phải commit); `revoked`/hết hạn -> `ErrSessionInvalid`. TTL chain 7 ngày.
- 2026-10-28: W4 cookie theo env: prod `__Host-vs_oauth`/`__Host-vs_refresh` (cần https), dev `vs_oauth`/`vs_refresh`. Refresh cookie `HttpOnly`, `SameSite=Strict`, `Path=/auth/`, `Secure` trừ dev http. `secure = env==prod || hasHTTPS(ADMIN_BASE_URL)`.
- 2026-10-28: W6 same-origin: `/auth/session/refresh` + `/logout` đòi header `Origin` ∈ allowlist `[ADMIN_BASE_URL]` (thiếu/ngoài -> 403 `forbidden_origin`), lớp 2 sau `SameSite=Strict`. Refresh tái kiểm membership (host đổi -> mất quyền trong 1 vòng refresh, K3). Mã lỗi cố định: `session_reuse`/`no_session`/`not_host`/`zalo_unavailable`/`zalo_token_invalid` (không oracle).
- 2026-10-28: W2 bootstrap `cmd/hostctl add-host -name -email -user-id` chèn `hosts` + `host_members role=host` 1 txn (set `app.current_host_id` cho RLS member). W7 FE: `AuthProvider` tự refresh cookie lúc mount -> JWT trong RAM (ref) -> `getMe`; thất bại = chưa đăng nhập (không báo lỗi). `LoginForm` thêm link "Đăng nhập bằng Zalo" -> `/auth/zalo/web/start`. `next.config.ts` proxy thêm `/auth/:path*` (ngoài `/api/:path*`) để redirect + Set-Cookie về cùng origin. `api-contract`: `refreshSession`/`logoutSession` (`credentials:"include"`, không bearer).
- 2026-10-28: Config: `ZALO_APP_ID` + `ADMIN_BASE_URL` (+ tùy chọn `ZALO_OAUTH_BASE_URL`, mặc định `https://oauth.zaloapp.com`) bật web login; cần `ZALO_APP_SECRET`+`AUTH_JWT_SIGNING_KEY` sẵn; prod (ZaloLogin bật) BẮT BUỘC có. `trustEnv` test thêm 2 biến này để env prod-đủ.
- 2026-10-28: B4 TASK 6 XANH thật: backend `golangci-lint` 0 + `go test -race` toàn bộ ok (0 fail/0 race); FE `tsc` sạch, vitest api-contract + host-admin 43 + ctv-miniapp 73 pass, build cả 3 package. **E2E stack thật** (PG role `e2e_app` NOSUPERUSER NOBYPASSRLS + Redis :6390 + Zalo giả `/v4/permission`+`/v4/access_token`+`/v2.0/me` + Next + Go API + Playwright): cold -> màn đăng nhập -> click Zalo -> OAuth -> cookie refresh (HttpOnly, Path=/auth/, SameSite=Strict, 43B) -> trang quản trị KHÔNG cần dev token; reload -> XOAY cookie; logout 204 -> revoke -> về đăng nhập. Access token Zalo KHÔNG lọt ra browser, KHÔNG có secret/token/mật khẩu trong log API. Bí mật shred sau chạy.

## Câu hỏi mở / chờ quyết
- (T5, user làm) U1 đăng ký Zalo App/Mini App + App Secret; U2 chạy `cmd/zaloprobe`; U3 PayOS D3; U4 xác nhận trường khai báo lưu trú (Luật Cư trú 68/2020/QH14 Điều 30); U5 quyền + hành vi lưu ảnh của `scanQRCode`.
- (T4 audit) `happy-dom 21.0.1` (dev/test) dính advisory high (bản vá 21.0.4 mới 7 ngày) -> nâng khi đủ 2 tuần (≥ 2026-11-03) hoặc user duyệt ngoại lệ.
- (T4 audit) Moderate bắc cầu từ thư viện Zalo: `react-router` < 7.18 (qua zmp-ui) và `@sentry/browser` < 7.119.1 (qua zmp-sdk). App không dùng SSR/`<Link>` react-router; chờ zmp-ui/zmp-sdk cập nhật hoặc `overrides` sau khi kiểm tương thích.
- (T4) `app-config.json` của Mini App mới có `title`; deploy thật cần `zmp-cli` + App ID (user làm trên máy có quyền Zalo).
- (T4 nợ) Chưa có API ghi `host_members` (seed bằng SQL); Week 5 cùng Zalo login.
- (T5 1/6) U2: chạy `ZALO_APP_SECRET=... go run ./cmd/zaloprobe < token.txt` trên máy có token Mini App thật; `verdict=unexpected_shape` -> sửa adapter `internal/zalo` trước khi bật prod.
- (T5 1/6) Token Zalo của Mini App có lưu/thu hồi phía Zalo không (getAccessToken mỗi 13')? Nếu Zalo rate-limit Graph `me` -> cân nhắc cache theo hash token ≤ TTL JWT.
- (T5 3a) U3 thêm: `data.accountNumber` của PayOS là STK thật hay số tài khoản ảo (VA)? Nếu VA -> mọi xác minh VF bị REJECTED (fail closed) -> dùng runbook V5(b) trong 07 §4.
- (T5 4) U5: `scanQRCode` của Zalo có xin quyền / có lưu ảnh không? Nếu CÓ lưu ảnh -> tắt nút "Quét CCCD", chỉ giữ "Nhập tay", chuyển WASM (V7b) ở W6.
- (T5 3b) U6: đối chiếu `backend/internal/truststay/bank_names_vietqr.go` với danh sách thành viên NAPAS; sửa qua script, không sửa tay.
- (T6 6/6) **GIẢ ĐỊNH chờ Ux**: hợp đồng Zalo OAuth web (`/v4/permission` query `app_id`/`redirect_uri`/`state`/`code_challenge`/`code_challenge_method=S256`; `/v4/access_token` form `grant_type=authorization_code`+`app_id`+`code`+`code_verifier`, secret ở header `secret_key`, body `{access_token}`) CHƯA xác minh với Zalo thật — đã test bằng server giả. User cần chạy `cmd/zaloprobe`/đối chiếu doc v4; nếu khác -> sửa `internal/zalo/oauth_client.go` + `web_oauth_handler.go` trước prod. `redirect_uri` phải khớp whitelist trong Zalo App console (U1).
- (T6 6/6) Thu hồi tức thì: chain revoke chỉ chặn ở vòng refresh kế (≤ 15' theo TTL JWT); JWT đang sống không bị huỷ -> nếu cần kill-switch < 15' dùng denylist Redis theo `sub` (chung hạng mục với K3, chưa làm).
- (T5 2/6 nợ W6) Xem/hủy mã mời đang chờ; deep link Mini App kèm mã (`getRouteParams`); denylist Redis nếu cần thu hồi tức thì (< 15').
- Prod: app kết nối bằng role nào? Phải NOSUPERUSER + NOBYPASSRLS (owner OK nhờ FORCE).
- Auth: middleware chỉ verify JWT; membership kiểm lúc exchange (K3 ≤ 15'). Nếu cần thu hồi tức thì -> denylist Redis theo sub (chưa làm).
- WASM QR decoder: zxing-wasm hay tự build (Rust/zbar)? Interface `PixelDecoder<string>` đã sẵn.
- Xoay key CCCD (rotation): AAD `v1` sẵn chỗ cho version; chưa có re-encrypt job.
- PayOS chỉ bắn webhook cho payment link? (05 §1a D3) -> quyết nguồn QR trước Task 3. PayOS gửi webhook test lúc `confirmWebhook` có `transactionDateTime` cũ -> bị 401 bởi cửa sổ 5'? cần thử sandbox.
- Khóa coarse (cả villa/đêm) cho MVP hay fine (room_mask) ngay? -> hiện chọn fine.
