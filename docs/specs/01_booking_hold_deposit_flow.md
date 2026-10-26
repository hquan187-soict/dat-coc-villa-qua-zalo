# 01 — Booking / Hold / Deposit Flow (LÕI)

> Chống 2 CTV nhận cọc trùng 1 căn/đêm. Đây là nơi hệ thống dễ sập nhất.

## 1. Mô hình khóa 2 tầng

Redis = khóa UX nhanh (early guard). Postgres `FOR UPDATE` = khóa đúng đắn cuối cùng (source of truth). Redis sập vẫn không double-book vì Postgres chặn.

```
Tầng 1 (Redis, 15-18'): giữ chỗ tức thời khi CTV mở kèo  -> chống đua UI
Tầng 2 (Postgres txn):  SELECT ... FOR UPDATE + bitmask   -> chống double-book thật
```

## 2. Độ phân giải khóa (SỬA LỖI code hiện tại)

**Hiện tại:** [`keyFor(propertyID, date)`](../../backend/internal/holdlock/redis_dual_ttl_locker.go#L63) khóa **1 đêm / cả villa**. Sai 2 chỗ:
- Booking trải nhiều đêm `[check_in, check_out)` -> phải khóa **mọi đêm** trong range.
- Bitmask là **theo phòng** -> khóa phải gồm `room_mask`, không khóa cả villa.

**Thiết kế đúng:** key = `<env>:villasync:hold_lock:<property_id>_<night>`; value chứa `room_mask`. Lua script acquire **nhiều đêm nguyên tử** (all-or-nothing); nếu bất kỳ đêm nào conflict room-mask -> rollback toàn bộ.

```
acquireMultiNight(property_id, room_mask, [n1..nK], idem):
  -- pass 1: với mỗi đêm, nếu EXISTS và (stored_mask & room_mask) != 0 -> error CONFLICT
  -- pass 2: HSET mọi đêm, EXPIRE hard_ttl
  -- bất kỳ lỗi nào ở pass 1 -> không ghi gì (atomic trong 1 script)
```

## 3. Dual-TTL (khớp constitution)

- **Soft-TTL 900s (15')** = đồng hồ đếm ngược UI. Hết -> UI báo "hết giờ giữ".
- **Hard-TTL 1080s (18')** = khóa Redis/DB thật. 3' đệm im lặng cho webhook bank về trễ.
- Hằng số đã đúng: [`SoftTTL`/`HardTTL`](../../backend/internal/holdlock/redis_dual_ttl_locker.go#L12).

## 4. Idempotency webhook (LỖ HỔNG #1 — chưa code)

[`ErrDuplicateWebhook`](../../backend/internal/payment/sepay_payos_webhook_verifier.go#L20) khai báo nhưng **không bao giờ trả về**. Bảng [`webhook_events`](../../infra/migrations/001_init_bitmask_rls.sql#L70) có `event_id UNIQUE` nhưng chưa dùng.

**Bắt buộc:** webhook có thể trùng / mất gói / về trễ. Dedupe = INSERT-first:

```sql
INSERT INTO webhook_events (provider, event_id, payload_hash, status)
VALUES ($1, $2, $3, 'RECEIVED')
ON CONFLICT (event_id) DO NOTHING;
-- 0 rows affected => đã xử lý => return ErrDuplicateWebhook, bỏ qua an toàn
```

## 5. Sequence chuẩn

```mermaid
sequenceDiagram
  participant CTV
  participant API
  participant Redis
  participant PG as Postgres
  participant Bank
  participant WH as SePay/PayOS

  CTV->>API: reserve(property, rooms, dates)
  API->>Redis: acquireMultiNight(mask, nights) [Lua atomic]
  alt conflict
    Redis-->>API: CONFLICT -> 409 (căn đã có người giữ)
  else ok
    Redis-->>API: OK (soft 900s / hard 1080s)
    API->>PG: INSERT hold_locks (audit + recovery)
    API-->>CTV: VietQR (STK Host, Tag54 amount, Tag62 ref) + countdown
    CTV-->>Bank: Guest chuyển khoản
    Bank->>WH: biến động số dư
    WH->>API: webhook(event_id, amount, ref, sig, ts)
    API->>API: verify HMAC + timestamp 5' (TRƯỚC khi parse)
    API->>PG: INSERT webhook_events ON CONFLICT DO NOTHING
    alt duplicate
      API-->>WH: 200 (đã xử lý, bỏ qua)
    else new
      API->>PG: BEGIN; SET LOCAL app.current_host_id
      API->>PG: SELECT property FOR UPDATE
      API->>PG: check bitmask; UPDATE occupied_mask; INSERT booking CONFIRMED
      API->>PG: COMMIT
      API->>Redis: release hold (idempotency match)
      API-->>WH: 200
    end
  end
```

## 6. Ma trận failure mode

| Tình huống | Hành vi đúng |
|---|---|
| Webhook về trễ (>15', <18') | Vẫn trong hard-TTL grace -> confirm OK |
| Webhook không bao giờ về | Hard-TTL hết -> auto-release, `occupied_mask` không đổi, UI mở lại căn |
| Webhook trùng | `ON CONFLICT DO NOTHING` -> `ErrDuplicateWebhook`, trả 200, không ghi 2 lần |
| Cọc thiếu | [`ProcessDeposit`](../../backend/internal/payment/sepay_payos_webhook_verifier.go#L62) -> `PARTIAL_DEPOSIT_HOLD` + QR phần còn lại (Tag 54 remainder) |
| Redis flush mất lock | Khôi phục từ `hold_locks` (soft/hard_expires_at) khi khởi động |
| 2 webhook cùng lúc 1 property | `SELECT ... FOR UPDATE` serialize -> chỉ 1 commit, cái sau thấy mask đã chiếm |

## 7. Ranh giới transaction (khóa thật)

`SELECT property ... FOR UPDATE` trên **dòng property** = điểm serialize mutation bitmask. Redis chỉ là guard sớm cho UX. Nếu Redis và Postgres bất đồng -> **Postgres thắng**.
