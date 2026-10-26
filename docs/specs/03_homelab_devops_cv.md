# 03 — Home-lab DevOps & CV Flex

> i5-9400/16GB Linux làm Production Server $0. Mỗi mảnh = 1 gạch đầu dòng CV.

## 1. Topology

```
MacBook Air M3 (dev) ──push──► GitHub ──Actions──► GHCR image
                                                      │
                          Cloudflare Tunnel (HTTPS)   │ kubectl set image
                                   │                  ▼
   Internet ──► *.yourdomain ──────┴──► K3s (i5-9400, 16GB) single-node
                                          ├─ go-api (Deployment, 2 replica)
                                          ├─ redis:7 (StatefulSet + PVC)
                                          └─ postgres:16 (StatefulSet + PVC)
```

- **Cloudflare Tunnel** phơi API + endpoint webhook ra HTTPS public, **không mở port** router. Webhook SePay/PayOS gọi thẳng vào.
- RX570/GPU **không cần** cho villa MVP (không có OCR nặng) -> để dành, giữ cụm gọn.

## 2. CI/CD (GitHub Actions, free)

```yaml
# .github/workflows/ci.yml (phác thảo)
jobs:
  verify:
    steps:
      - run: cd backend && golangci-lint run && go test -race -v ./...
      - run: cd frontend && pnpm tsc --noEmit && pnpm test --run
  deploy:            # chỉ chạy trên main, sau verify
    runs-on: self-hosted   # runner trên home server
    steps:
      - run: docker build -t ghcr.io/.../go-api:$SHA backend/
      - run: kubectl set image deploy/go-api go-api=ghcr.io/.../go-api:$SHA
```

- Self-hosted runner trên home server -> deploy không tốn cloud.
- Gate: không merge nếu `go test -race` hoặc `tsc --noEmit` fail (khớp §4 constitution).

## 3. Observability

| Metric | Vì sao quan trọng |
|---|---|
| `webhook_verify_latency` | phát hiện SePay/PayOS chậm -> điều chỉnh grace buffer |
| `hold_lock_conflict_total` | đo tần suất đua giữ căn (nhu cầu thực) |
| `deposit_confirm_rate` | tỉ lệ cọc thành công vs bỏ kèo |
| `booking_commit_duration` | theo dõi `FOR UPDATE` contention |

Stack: Prometheus + Grafana (chạy trong K3s). Alert khi `webhook_verify_fail` tăng đột biến (nghi tấn công / rò secret).

## 4. Backup & DR

- `pg_dump` cron -> Cloudflare R2 (free tier 10GB), giữ 7 ngày.
- Redis AOF persistence + recovery hold từ bảng `hold_locks` (xem [01 §6](01_booking_hold_deposit_flow.md)).

## 5. Điểm nhấn CV (map thẳng vào JD)

| Việc trong dự án | Flex khi phỏng vấn |
|---|---|
| Dual-TTL Lua + multi-night atomic | Distributed locking, Redis scripting, race-free design |
| `FOR UPDATE` + idempotent webhook | ACID, exactly-once processing, concurrency |
| RLS `SET LOCAL` + pool safety | Multi-tenant security, biết cạm bẫy connection pool |
| AES-GCM + HMAC blind index | Applied crypto, encryption-at-rest, searchable encryption |
| K3s + Cloudflare Tunnel + CI/CD self-hosted | DevOps/Platform, GitOps, $0 infra |
| Zero-image CCCD (WASM, fill(0)) | Privacy-by-design, compliance engineering |
