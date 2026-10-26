# 02 — Data Privacy, RLS & CCCD Vault

> RLS theo tenant + mã hóa CCCD + zero-image. Sai ở đây = phạt 20-80tr (NĐ 330/2026) tới 1.5-3 tỷ.

## 1. Row-Level Security theo `host_id` (LỖ HỔNG #3)

[Migration](../../infra/migrations/001_init_bitmask_rls.sql#L30) dùng `current_setting('app.current_host_id')`. **Cạm bẫy pgx pool:** pool tái dùng connection -> `SET` thường rò `host_id` sang request/tenant sau.

**Bắt buộc:** `SET LOCAL` *bên trong* transaction; reset khi release connection.

```go
tx, err := pool.Begin(ctx)
if err != nil { return fmt.Errorf("begin tx: %w", err) }
defer tx.Rollback(ctx)
// SET LOCAL chỉ sống trong tx này -> không rò qua pool
if _, err = tx.Exec(ctx, "SET LOCAL app.current_host_id = $1", hostID); err != nil {
    return fmt.Errorf("set tenant: %w", err)
}
// ... mọi query trong tx đã được RLS lọc theo host_id
return tx.Commit(ctx)
```

- **Không** dùng pool.Exec cho query nghiệp vụ mà không set tenant trước.
- Thêm test: host A **không** đọc được booking host B (RLS enforced, không phải filter ở app).

## 2. CCCD Vault — zero-image (NĐ 356/2025 & 330/2026)

**Decode phía client, không bao giờ upload ảnh.**

```
camera frame (RAM) ──► decode QR/MRZ (WASM) ──► {12 số CCCD, họ tên}
      │                                                │
      └──► finally { pixelBuffer.fill(0) }             ▼
                                              gửi API (TLS) — KHÔNG gửi ảnh
```

Code frontend đã có: [`cccd_qr_decoder.ts`](../../frontend/src/features/zero-image-checkin/cccd_qr_decoder.ts), [`ram_frame_wiper.ts`](../../frontend/src/features/zero-image-checkin/ram_frame_wiper.ts). Kiểm: `fill(0)` phải nằm trong `finally` để chạy cả khi decode throw.

## 3. CCCD at-rest — AES-256-GCM + blind index (chưa code)

Schema đã có [`id_number_enc BYTEA, id_number_hmac BYTEA`](../../infra/migrations/001_init_bitmask_rls.sql#L39).

| Cột | Mục đích | Thuật toán |
|---|---|---|
| `id_number_enc` | lưu số CCCD mã hóa | AES-256-GCM (nonce ngẫu nhiên / bản ghi) |
| `id_number_hmac` | blind index để tra cứu không giải mã | HMAC-SHA256(key2, cccd) |

- Key từ env/KMS, **không hardcode**, không log.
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
