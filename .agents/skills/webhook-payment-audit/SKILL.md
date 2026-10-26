---
name: webhook-payment-audit
description: >
  Audits webhook verification logic for SePay, PayOS, and Zalo Checkout SDK.
  Validates HMAC-SHA256 signatures, timestamp windows, Dual-TTL hold lock
  correctness, and partial deposit state transitions.
---
# Webhook & Payment Audit Skill

## Scope
- `backend/internal/payment/sepay_payos_webhook_verifier.go`
- `backend/internal/holdlock/redis_dual_ttl_locker.go`
- `infra/migrations/**/*.sql` (hold lock and payment tables)

## Audit Steps

### 1. HMAC-SHA256 Verification
- [ ] Signature comparison uses `hmac.Equal` (constant-time), NOT `==`.
- [ ] Timestamp validated within 5-minute window BEFORE payload parsing.
- [ ] Raw request body captured before JSON unmarshalling (signature computed on raw bytes).

### 2. Zalo Checkout SDK Callback
- [ ] `data` keys sorted alphabetically before HMAC computation.
- [ ] Key-value pairs joined with `&` separator.
- [ ] `data.extradata` URL-decoded to extract internal order ID.
- [ ] Uses `CHECKOUT_SDK_PRIVATE_KEY`, not public key.

### 3. Dual-TTL Hold Lock
- [ ] Soft-TTL = 900s (15 min) for UI countdown.
- [ ] Hard-TTL = 1080s (18 min) for Redis/DB lock.
- [ ] 3-minute silent grace buffer handles late bank webhooks.
- [ ] Lua script is atomic (single `EVAL`, no multi-step `GET`/`SET`).
- [ ] Idempotency key prevents duplicate webhook processing.

### 4. Partial Deposit Handling
- [ ] `amountReceived < requiredDeposit` -> state = `PARTIAL_DEPOSIT_HOLD`.
- [ ] Remainder VietQR generated with correct Tag 54 (amount) value.
- [ ] Original hold lock NOT released on partial payment.

## Output
Report findings as `[PASS/FAIL] check — detail`.
End with `//Next: <recommended action>`.
