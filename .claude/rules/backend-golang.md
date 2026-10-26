---
paths:
  - "backend/**/*.go"
  - "backend/**/go.mod"
  - "backend/**/*.sql"
  - "infra/migrations/**/*.sql"
---
# Golang + PostgreSQL 16 + Redis 7 Domain Rules

## Concurrency & Context
- First parameter of every I/O function MUST be `ctx context.Context`.
- Never spawn bare `go func()` without `errgroup.WithContext(ctx)` or explicit lifecycle cancellation and panic recovery.
- Bound all channels and worker pools. Enforce explicit timeouts on external HTTP and DB calls.

## Parent-Child Inventory & PostgreSQL 16 (`pgx/v5`)
- Use 64-bit `BIGINT` bitmask (`occupied_mask`, `allowed_mask`) for Whole-Villa / Combo / Single-Room availability: `PopCount(allowed_mask & (~occupied_mask)) >= required_units`.
- Use parameterized queries (`$1`, `$2`) exclusively. `fmt.Sprintf` in SQL strings = CRITICAL SECURITY FAILURE.
- Enforce PostgreSQL Row-Level Security (RLS) by tenant `host_id` and encrypt 12-digit citizen ID numbers with `AES-256-GCM` + `HMAC-SHA256` blind index.

## Redis 7 (`go-redis/v9`) & Dual-TTL Hold Engine
- Enforce key namespaces: `<env>:villasync:<entity>:<id>` (e.g., `prod:villasync:hold_lock:villa_101_20261030`).
- Implement Dual-TTL for room holds: Soft-TTL = 900s (15m UI countdown) vs Hard-TTL = 1080s (18m Redis/DB lock with 3m silent grace buffer for late bank webhooks).
- Use atomic Lua scripts (`redis.NewScript`) for check-and-set hold locks and webhook idempotency keys.

## Webhook & VietQR EMVCo Security (SePay / PayOS / Zalo)
- Verify `HMAC-SHA256` signatures via `hmac.Equal` (constant-time) and validate 5-minute timestamp window BEFORE parsing payload.
- For Zalo Checkout SDK `/callback`: sort `data` keys alphabetically -> join `key=value` with `&` -> HMAC-SHA256 with `CHECKOUT_SDK_PRIVATE_KEY` -> extract internal order ID by URL-decoding `data.extradata`.
- Handle partial deposits (`amountReceived < requiredDeposit`) by transitioning state to `PARTIAL_DEPOSIT_HOLD` and generating a remainder VietQR (Tag 54).
