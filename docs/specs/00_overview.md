# 00 — System Design Overview

> VillaSync CTV + TrustStay Verify & Vault. Non-custodial, zero-image, Home-lab-first.

## 1. Vấn đề cốt lõi (3 nỗi đau = 3 module)

| Module | Nỗi đau | Giải pháp |
|---|---|---|
| **VillaSync CTV** | 2 CTV nhận cọc trùng 1 căn/đêm lúc nửa đêm | Hold-lock 15' + sổ cái ACID |
| **TrustStay Verify** | Fanpage giả mạo villa lừa tiền cọc | QR cọc luôn resolve về STK thật của Host + badge xác thực |
| **TrustStay Vault** | Lễ tân quét CCCD -> nghĩa vụ pháp lý nặng | Decode QR/MRZ trong RAM, không lưu ảnh gốc |

## 2. Nguyên tắc bất biến (quyết định mọi thiết kế)

- **Non-custodial (NĐ 52/2024):** tiền chảy Guest -> thẳng STK Host qua VietQR. Backend chỉ đọc webhook đã ký. **Không bao giờ giữ tiền.**
- **Zero-image (NĐ 356/2025 & 330/2026):** CCCD decode trong RAM, `fill(0)` pixel buffer trong `finally`. Không ghi ảnh ra disk/cloud.
- **Compliance-by-design:** PII bị cắt/mã hóa ở tầng gần người dùng nhất (WASM browser / AES-GCM at-rest).

## 3. Thành phần hệ thống

```
┌─────────────┐   Zalo Mini App (zmp-sdk)       ┌──────────────────┐
│ CTV / Guest │──► reserve / pay / check-in ───►│  Go API (pgx/v5) │
└─────────────┘                                 │  go-redis/v9     │
┌─────────────┐   Next.js Admin (App Router)    └───┬─────────┬────┘
│    Host     │──► dashboard / lịch / báo cáo ──────┘         │
└─────────────┘                                               ▼
                                              ┌───────────┐ ┌──────────────┐
  Bank ◄── VietQR ◄── Guest                   │  Redis 7  │ │ PostgreSQL16 │
   │                                          │ hold engine│ │ ledger + RLS │
   └─► SePay/PayOS ── signed webhook ─────────► Go API ────►│ occupied_mask│
                                              └───────────┘ └──────────────┘
```

- **Frontend:** Zalo Mini App (CTV + Guest), Next.js admin (Host). `frontend/wasm/` = CCCD decode + PII strip.
- **Backend:** Go 1.27, `pgx/v5`, `go-redis/v9`. Stateless API sau Cloudflare Tunnel.
- **State:** Redis = hold engine (ephemeral, 15-18'). PostgreSQL 16 = source of truth (ledger, bitmask, RLS).
- **Hạ tầng:** Home-lab K3s (i5-9400/16GB) + Cloudflare Tunnel. Xem [03_homelab_devops_cv.md](03_homelab_devops_cv.md).

## 4. Trust boundary

| Biên | Dữ liệu qua biên | Bảo vệ |
|---|---|---|
| Browser -> API | booking, CCCD *đã decode* | TLS, CCCD chỉ gửi 12 số + tên (không ảnh) |
| SePay/PayOS -> API | webhook biến động số dư | HMAC-SHA256 constant-time + timestamp 5' + idempotency |
| API -> Postgres | ghi occupied_mask, booking | RLS `host_id` + txn `FOR UPDATE` |
| API -> Redis | hold lock | Lua atomic, namespace `<env>:villasync:*` |

## 5. Bản đồ spec

- [01_booking_hold_deposit_flow.md](01_booking_hold_deposit_flow.md) — luồng lõi chống trùng cọc (quan trọng nhất).
- [02_data_privacy_rls_cccd.md](02_data_privacy_rls_cccd.md) — RLS, mã hóa CCCD, zero-image.
- [03_homelab_devops_cv.md](03_homelab_devops_cv.md) — triển khai Home-lab + điểm nhấn CV.
- [04_roadmap_6weeks.md](04_roadmap_6weeks.md) — lộ trình code 6 tuần.
