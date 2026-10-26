# 05 — Tuần 3: Thanh toán VietQR phi lưu ký (plan đã duyệt 2026-10-26)

> Non-custodial (NĐ 52/2024): tiền Guest -> thẳng STK Host. Backend chỉ sinh QR + đọc webhook đã ký.
> Quy trình mỗi task: B1 plan (chờ OK) -> B2 test ĐỎ -> B3 code XANH -> B4 verify -> B5 STATE.md.

## 0. Lỗi có sẵn trong `backend/internal/payment/` (sửa trong Tuần 3)

| # | Vị trí | Lỗi | Hậu quả |
|---|---|---|---|
| 1 | `vietqr_emvco_tlv_parser.go` L39-49 | `strconv.Atoi` nhận `"-1"`/`"+5"`; `"00-1AB"` -> `data[4:3]` **panic** (suy từ code, test đỏ phải chứng minh) | QR độc -> sập request |
| 2 | `vietqr_emvco_tlv_parser.go` L72-78 | `VerifyCRC16` không kiểm 8 ký tự cuối = `6304`; so hex phân biệt hoa/thường | nhận QR sai cấu trúc / từ chối CRC thường |
| 3 | `sepay_payos_webhook_verifier.go` L39-60 (đã xóa ở Task 2; file còn lại = `deposit_status.go`) | HMAC chỉ ký `RawBody`; `Timestamp` KHÔNG nằm trong phần được ký | replay body cũ + timestamp mới vẫn qua 5' |
| 4 | `infra/migrations/001` `hold_locks` | thiếu `host_id`, `payment_ref`, `required_amount` | webhook không có tenant -> không set RLS được (properties FORCE RLS) |

Không sửa test cũ (`webhook_idempotency_test.go`) để ép xanh. Nếu đổi chữ ký hàm cũ làm vỡ test cũ -> hỏi user.

## 1. Quyết định đã chốt

| Câu hỏi | Chốt |
|---|---|
| Provider chính | **PayOS** (webhook có `signature` HMAC-SHA256 trên field `data` sort theo key). SePay = adapter phụ (API key header, cần IP allowlist). **Xác minh format chính xác từ docs chính thức PayOS trước khi code Task 2**, ghi nguồn vào spec này. |
| Mã tham chiếu (Tag 62.08) | `VS` + 8 ký tự Crockford base32 (bảng `0-9A-Z` bỏ I/L/O/U), vd `VS7K3M9QX2`. Sinh bằng `crypto/rand`; regex nhận diện `VS[0-9A-HJKMNP-TV-Z]{8}`. |
| Tiền về sau hard-TTL (18') | KHÔNG auto-confirm. Gắn cờ `LATE_PAYMENT`, báo Host xử lý tay (không tự hoàn — không giữ tiền). |
| Trả thừa | Confirm + cờ `OVERPAID`, Host tự xử lý. |
| Fuzz | Seed corpus chạy trong `go test` thường; `-fuzz` dài chạy tay / CI đêm. |

### 1a. PayOS — định dạng đã xác minh (Task 2, 2026-10-26)

Nguồn: `payos.vn` bị network policy của container chặn (`CONNECT 403`) -> đọc **SDK Go chính thức**
`github.com/payoshq/payos-lib-golang@v1.0.7` (tải qua `proxy.golang.org`): `signature.go` (`SortObjByKey`, `convertToString`),
`types.go` (`WebhookType`, `WebhookDataType`), `payos.go` (`VerifyPaymentWebhookData`). Cần đối chiếu lại với
https://payos.vn/docs/ từ máy user.

| Điểm | Thực tế | Hệ quả thiết kế (D1-D3 user duyệt) |
|---|---|---|
| Chữ ký | `signature` = hex HMAC-SHA256(checksumKey, `k=v&...` các key của `data` sort tăng, `null`->rỗng) | `payos_signature.go`; so `hmac.Equal` trên byte MAC |
| Timestamp | Không header, không timestamp gửi đi; chỉ `data.transactionDateTime` (nằm TRONG phần ký) | 5' window kiểm trên `transactionDateTime` (giả định `YYYY-MM-DD HH:mm:ss` UTC+7); `LATE_PAYMENT` = `transactionDateTime > hard_expires_at` |
| Key | checksumKey theo channel; phi lưu ký -> mỗi Host 1 channel | D1: URL `POST /webhooks/payos/{channelToken}` -> `payos_channels` (SHA-256 token, key AES-256-GCM AAD `villasync:payos:v1`, env `PAYMENT_KEY_ENC_KEY`) |
| Event id | Không có; có `data.reference` (mã GD ngân hàng) | dedupe key `payos:<host_id>:<reference>` |
| Phạm vi webhook | `orderCode`/`paymentLinkId` bắt buộc -> có vẻ chỉ bắn cho payment link | D3: **mở** — kiểm sandbox trước Task 3; nếu đúng: `createPaymentLink` bằng key Host hoặc đổi chính sang SePay |

## 2. TASK 1/3 — VietQR builder + làm cứng parser (Go thuần, không DB)

**File mới** `payment/vietqr_emvco_builder.go` (+ tách `vietqr_emvco_fields.go` nếu > 200 dòng): `BuildVietQR(p VietQRParams) (string, error)`.

| Tag | Giá trị | Ghi chú |
|---|---|---|
| `00` | `01` | Payload Format Indicator |
| `01` | `12` | Dynamic (có amount); `11` = static |
| `38` | `00`=`A000000727` · `01`=(`00` BIN 6 số + `01` STK) · `02`=`QRIBFTTA` | NAPAS Merchant Account Info (chuyển tới tài khoản) |
| `53` | `704` | VND (ISO 4217) |
| `54` | amount, chữ số, ≤ 13 ký tự | Transaction Amount |
| `58` | `VN` | ISO 3166-1 |
| `62` | `08` = ref ≤ 25 ký tự | Purpose of Transaction |
| `63` | `04` + CRC HOA | CRC-16/CCITT-FALSE: poly `0x1021`, init `0xFFFF`, tính trên payload gồm cả `6304` |

- ASCII-only toàn chuỗi (độ dài TLV = byte). Validate: BIN `^\d{6}$`, STK `^[0-9A-Z]{1,19}$`, ref `^[A-Z0-9]{1,25}$`, amount > 0 và ≤ 13 chữ số, mỗi value ≤ 99 ký tự.
- **Sửa** `ParseTLV`: length phải đúng 2 chữ số ASCII. Thêm parse lồng cho value tag `38`/`62` (tái dùng `ParseTLV`).
- **Sửa** `VerifyCRC16`: kiểm `data[len-8:len-4] == "6304"`, so CRC không phân biệt hoa/thường; message lỗi không cần echo CRC.

**Test ĐỎ:**
- CRC known-answer: `"123456789"` -> `0x29B1`.
- build -> `ParseTLV` -> `VerifyCRC16` round-trip; rút đúng BIN/STK (38.01), amount (54), ref (62.08).
- Sửa 1 ký tự -> `ErrCRCMismatch`; thiếu `6304` cuối -> lỗi.
- `"00-1AB"`, `"00+2AB"`, `"0A01X"` -> trả lỗi, KHÔNG panic.
- Input builder sai (BIN 5 số, ref có dấu/chữ thường, amount 0/âm/14 chữ số, STK có dấu cách) -> lỗi.
- `FuzzParseTLV` (`testing.F`): không panic; nếu parse OK thì tổng độ dài field khớp input.

## 3. TASK 2/3 — Webhook ký số, end-to-end

- **Migration 004** `infra/migrations/004_payment_hold_ref_bank.sql`:
  - `hold_locks` thêm `host_id BIGINT NOT NULL REFERENCES hosts(id)`, `payment_ref TEXT UNIQUE`, `required_amount BIGINT`, `received_amount BIGINT NOT NULL DEFAULT 0`, `payment_flag TEXT` (`LATE_PAYMENT`/`OVERPAID`).
  - Bảng `host_bank_accounts` (host_id, bank_bin, account_no, account_name, verified_at) + `ENABLE` + `FORCE ROW LEVEL SECURITY` + policy `host_id = current_setting('app.current_host_id')::BIGINT`.
- **Mới** `payment/provider_verifier.go`: interface verify trên raw bytes + headers TRƯỚC khi parse domain. Body cap 64 KB. Timestamp phải thuộc phần được ký (sửa lỗi #3). So sánh `hmac.Equal`.
- **Mới** `payment/deposit_webhook_handler.go` (theo [01 §5](01_booking_hold_deposit_flow.md)):
  verify -> `RecordWebhookEvent` (dedupe) -> regex tìm `VS[0-9A-HJKMNP-TV-Z]{8}` trong nội dung CK -> tra `hold_locks` theo `payment_ref` lấy `host_id` -> `tenant.WithHostTx(host)` -> `ProcessDeposit` -> đủ tiền: `booking.CommitBooking` + release Redis hold.
- HTTP: sai chữ ký/timestamp -> 401; trùng -> 200 bỏ qua; đã ghi nhận nhưng lỗi nghiệp vụ -> 200 + status (tránh retry storm). Log chỉ event_id + status (không body, không chữ ký).
- **Test ĐỎ:**
  - mock (pgxmock + miniredis): đổi timestamp giữ chữ ký cũ -> 401; webhook trễ 15'-18' -> confirm; sau 18' -> không confirm, cờ `LATE_PAYMENT`.
  - Postgres thật (`TEST_DATABASE_URL`): 2 webhook trùng -> đúng 1 booking; hold host A không ghi sang host B.

## 4. TASK 3/3 — Cọc thiếu -> QR phần còn lại + API lấy QR

- **Mới** `POST /api/holds/{id}/payment-qr`: QR sinh server-side từ STK Host **đã verify** (`host_bank_accounts.verified_at IS NOT NULL`), KHÔNG nhận STK từ input CTV. Host lấy từ `tenant.HostIDFromContext` (thiếu -> 401). Body strict như checkin handler.
- Cọc thiếu: `UPDATE hold_locks SET received_amount = received_amount + $1 WHERE ... RETURNING received_amount, required_amount` (cộng dồn atomic). remainder = required - received.
- **Test ĐỎ:** cọc 300k/500k -> QR remainder Tag 54 = `200000`, parse round-trip OK; 2 lần cọc thiếu đủ tổng -> confirm; trả thừa -> confirm + `OVERPAID`; body có field `accountNo` lạ -> 400.

## 5. Tiêu chuẩn tham chiếu (tra bản gốc)

- EMVCo QR Code Specification for Payment Systems — Merchant-Presented Mode (MPM).
- ISO/IEC 13239 (CRC-16 EMVCo dẫn chiếu). ISO 4217 (`704`), ISO 3166-1 (`VN`).
- TCCS 03:2018/NHNN (QĐ 1928/QĐ-NHNN) — đặc tả QR thanh toán VN; NAPAS VietQR AID `A000000727`.
- NĐ 52/2024/NĐ-CP — thanh toán không dùng tiền mặt (lý do non-custodial).
