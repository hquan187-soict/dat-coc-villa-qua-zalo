# 02 — Data Privacy, RLS & CCCD Vault

> RLS theo tenant + mã hóa CCCD + zero-image. Sai ở đây = phạt 20-80tr (NĐ 330/2026) tới 1.5-3 tỷ.

## 1. Row-Level Security theo `host_id` (LỖ HỔNG #3)

[Migration](../../infra/migrations/001_init_bitmask_rls.sql#L30) dùng `current_setting('app.current_host_id')`. **Cạm bẫy pgx pool:** pool tái dùng connection -> `SET` thường rò `host_id` sang request/tenant sau.

**Bắt buộc:** tenant set *bên trong* transaction bằng `set_config(..., true)` (= `SET LOCAL`, chết theo tx). Đã code: [`tenant.WithHostTx`](../../backend/internal/tenant/host_scoped_tx.go).

```go
// SET LOCAL không bind $1 được -> dùng set_config(..., is_local=true)
err := tenant.WithHostTx(ctx, pool, hostID, func(ctx context.Context, tx pgx.Tx) error {
    // ... mọi query trong tx đã được RLS lọc theo host_id
    return nil
}) // lỗi/panic -> Rollback; ok -> Commit
```

- [Migration 002](../../infra/migrations/002_rls_force_tenant.sql) `FORCE ROW LEVEL SECURITY`: owner cũng bị lọc. App role phải NOSUPERUSER + NOBYPASSRLS.
- **Không** dùng pool.Exec cho query nghiệp vụ mà không set tenant trước.
- Test (Postgres thật, `TEST_DATABASE_URL`): host A **không** đọc/ghi được booking host B; không rò host qua pool; owner vẫn bị lọc.

## 2. CCCD Vault — zero-image (NĐ 356/2025 & 330/2026)

**Decode phía client, không bao giờ upload ảnh.**

```
camera frame (RAM) ──► decode QR/MRZ (WASM) ──► {12 số CCCD, họ tên}
      │                                                │
      └──► finally { pixelBuffer.fill(0) }             ▼
                                              gửi API (TLS) — KHÔNG gửi ảnh
```

Code frontend: [`cccd_qr_decoder.ts`](../../frontend/src/features/zero-image-checkin/cccd_qr_decoder.ts), [`ram_frame_wiper.ts`](../../frontend/src/features/zero-image-checkin/ram_frame_wiper.ts), [`checkin_scan_pipeline.ts`](../../frontend/src/features/zero-image-checkin/checkin_scan_pipeline.ts). `fill(0)` nằm trong `finally` (có test cả khi decode throw); pixel đã về 0 **trước** khi gọi mạng (có test).

API: [`POST /api/bookings/{id}/checkin`](../../backend/internal/checkin/checkin_handler.go) chỉ nhận JSON `{idNumber, fullName}` (≤ 1 KB, cấm field lạ, non-JSON -> 415) -> validate tỉnh/giới tính -> `cccdvault` -> `UPDATE` trong `tenant.WithHostTx`.

## 3. CCCD at-rest — AES-256-GCM + blind index

Schema đã có [`id_number_enc BYTEA, id_number_hmac BYTEA`](../../infra/migrations/001_init_bitmask_rls.sql#L39).

| Cột | Mục đích | Thuật toán |
|---|---|---|
| `id_number_enc` | lưu số CCCD mã hóa | AES-256-GCM (nonce ngẫu nhiên / bản ghi) |
| `id_number_hmac` | blind index để tra cứu không giải mã | HMAC-SHA256(key2, cccd) |

- Đã code: [`cccdvault`](../../backend/internal/cccdvault/) — blob `nonce(12)‖ciphertext‖tag(16)`, AAD `villasync:cccd:v1`; [`guest.FindBookingIDsByIDHMAC`](../../backend/internal/guest/guest_hmac_lookup.go) chạy trong `tenant.WithHostTx`; index [migration 003](../../infra/migrations/003_bookings_id_hmac_index.sql).
- Key từ env/KMS (`CCCD_ENC_KEY`, `CCCD_HMAC_KEY`, base64 32 byte, phải khác nhau), **không hardcode**, không log.
- Tra khách cũ: tính `hmac` rồi `WHERE id_number_hmac = $1` (không giải mã hàng loạt).
- GCM auth tag chống sửa đổi ciphertext.

## 4. TrustStay Verify — chống fanpage giả

Nguyên tắc: **QR cọc luôn resolve về STK thật đã đăng ký của Host.**

- Host đăng ký STK 1 lần -> backend ký (HMAC/khóa) 1 "verification token" cho property.
- Guest app quét -> hiển thị **badge xác thực** + tên chủ STK khớp property. Fanpage giả không ký được token hợp lệ.
- VietQR sinh server-side từ STK đã verify, **không** nhận STK tùy ý từ input CTV -> kẻ giả không chèn được STK của mình.

## 5. Quy tắc log (tuyệt đối)

Không log: raw request body, số CCCD, JWT, chữ ký webhook. Log event_id + trạng thái, không log payload.

## 6. Bản đồ pháp lý

| Quy định | Ràng buộc | Nơi thực thi |
|---|---|---|
| NĐ 52/2024 | không giữ tiền hộ | VietQR -> STK Host (§01) |
| NĐ 356/2025 | ảnh CCCD = dữ liệu nhạy cảm | decode RAM, không lưu ảnh (§2) |
| NĐ 330/2026 | phạt 20-80tr rò PII | AES-GCM + RLS + no-log (§1,§3,§5) |
| NĐ 13/2023 | mẫu sinh trắc = nhạy cảm | **không** làm nhận diện khuôn mặt ở MVP |
