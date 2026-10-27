# 04 — Lộ trình Code 6 tuần (MVP)

> Xây trên code đã có. Mỗi tuần: Deliverable -> Acceptance test -> CV artifact. TDD (Red-Green-Refactor).

## Tuần 1 — Khóa lõi đúng đắn (ưu tiên cao nhất)
**Mục tiêu:** sửa 3 lỗ hổng -> không bao giờ double-book.
- Sửa [holdlock](../../backend/internal/holdlock/redis_dual_ttl_locker.go): key theo đêm + `room_mask`, Lua acquire **multi-night atomic** (xem [01 §2](01_booking_hold_deposit_flow.md)).
- Implement idempotency webhook: `INSERT ... ON CONFLICT DO NOTHING` -> trả `ErrDuplicateWebhook` ([01 §4](01_booking_hold_deposit_flow.md)).
- Booking commit txn: `SELECT property FOR UPDATE` -> bitmask -> `UPDATE occupied_mask` -> `INSERT booking`.
- **Test:** `go test -race` mô phỏng 2 CTV + 2 webhook trùng đồng thời -> đúng 1 booking.
- **CV:** "race-free distributed booking, verified with `-race` + concurrent integration test".

## Tuần 2 — Bảo mật dữ liệu
- RLS `SET LOCAL` trong tx; test host A không đọc được data host B ([02 §1](02_data_privacy_rls_cccd.md)).
- AES-256-GCM + HMAC blind index cho CCCD ([02 §3](02_data_privacy_rls_cccd.md)); key từ env.
- Nối WASM decode CCCD -> API nhận 12 số + tên, **không ảnh**; verify `fill(0)` trong `finally`.
- **Test:** RLS isolation test; round-trip encrypt/decrypt; blind-index lookup.
- **CV:** "multi-tenant RLS + searchable encryption".

## Tuần 3 — Thanh toán VietQR phi lưu ký
- Sinh chuỗi VietQR EMVCo (Tag 54 amount, Tag 62 ref) + CRC-16, tái dùng [TLV parser](../../backend/internal/payment/vietqr_emvco_tlv_parser.go).
- Tích hợp SePay/PayOS webhook thật (verify HMAC + timestamp TRƯỚC parse — đã có).
- Partial deposit -> remainder QR ([01 §6](01_booking_hold_deposit_flow.md)).
- **Test:** generate -> parse -> CRC round-trip; partial deposit sinh đúng remainder.
- **CV:** "non-custodial payment, EMVCo QR codec, signed webhook (compliant NĐ 52/2024)".

## Tuần 4 — Giao diện CTV + Host
- Zalo Mini App (zmp-sdk): lịch CTV, nút giữ căn + countdown 15', trạng thái booking ([ctv-calendar](../../frontend/apps/ctv-miniapp/src/features/ctv-calendar/)).
- Next.js admin: Host xem lịch, báo cáo cọc, danh sách CTV.
- **Test:** `pnpm tsc --noEmit` + component test luồng reserve.
- **CV:** "Zalo Mini App + Next.js App Router, strict TS".

## Tuần 5 — TrustStay Verify + Check-in
- Badge xác thực chống fanpage giả; QR cọc chỉ resolve STK Host đã verify ([02 §4](02_data_privacy_rls_cccd.md)).
- Luồng check-in CCCD đầu-cuối ([truststay-verify](../../frontend/src/features/truststay-verify/)).
- Observability: Prometheus metrics ([03 §3](03_homelab_devops_cv.md)).
- **CV:** "anti-phishing verification + privacy-preserving check-in".

## Tuần 6 — Triển khai Home-lab + pilot
- K3s deploy + Cloudflare Tunnel + CI/CD self-hosted ([03](03_homelab_devops_cv.md)).
- Load test concurrency (k6/vegeta) vào luồng giữ căn.
- `pg_dump` -> R2 backup cron.
- Pilot **1 Host thật** (Sóc Sơn/Ba Vì) -> thu feedback.
- **CV:** "shipped to production on self-hosted K3s, load-tested, 1 paying pilot".

## Thứ tự rủi ro (làm trước cái dễ sập)
1. Khóa + idempotency (T1) — sập = mất tiền thật.
2. Bảo mật PII (T2) — sập = phạt pháp lý.
3. Thanh toán (T3) — sập = không có doanh thu.
4. UI/Deploy (T4-6) — sập = chậm, không chết người.
