# STATE — Bối cảnh & Tiến độ

> **Đọc file này đầu mỗi session.** Nguồn sự thật DUY NHẤT về "đang ở đâu, làm gì tiếp".
> Luật = [AGENTS.md](../../AGENTS.md). Thiết kế = [specs](.). File này = trạng thái.

## Resume nhanh (dán vào prompt đầu session)
> "Đọc docs/specs/STATE.md + file spec liên quan. Tiếp tục task đang DOING."

## Đang làm gì
- **Phase:** Tuần 1 — Khóa lõi **XONG** ([04_roadmap](04_roadmap_6weeks.md)). Toàn backend: `golangci-lint` 0 issues + `go test -race ./...` xanh.
- **DOING:** Tuần 2 — Bảo mật dữ liệu. Task 1/3 (RLS) + 2/3 (CCCD at-rest) XONG.
- **NEXT:** Task 3/3 — nối WASM decode CCCD -> API (12 số + tên, no image) + verify `fill(0)` trong `finally` (trình plan, chờ OK).

## Checklist (cập nhật cuối mỗi task)
### Tuần 1 — Khóa lõi
- [x] holdlock: key theo đêm + room_mask, Lua multi-night atomic
- [x] idempotency webhook: INSERT ON CONFLICT DO NOTHING
- [x] booking commit txn: SELECT FOR UPDATE + bitmask
- [x] test `-race`: 2 CTV + 2 webhook trùng -> đúng 1 booking
### Tuần 2 — Bảo mật dữ liệu
- [x] RLS SET LOCAL + test isolation host A/B (`tenant.WithHostTx` + migration 002 FORCE RLS)
- [x] AES-256-GCM + HMAC blind index CCCD (`cccdvault` + `guest.FindBookingIDsByIDHMAC` + migration 003)
- [ ] nối WASM decode (no image) + verify fill(0) finally
### Tuần 3-6
- [ ] (xem 04_roadmap)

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

## Câu hỏi mở / chờ quyết
- Chọn SePay hay PayOS làm provider chính? (ảnh hưởng format webhook)
- Prod: app kết nối bằng role nào? Phải NOSUPERUSER + NOBYPASSRLS (owner OK nhờ FORCE).
- Xoay key CCCD (rotation): AAD `v1` sẵn chỗ cho version; chưa có re-encrypt job.
- Khóa coarse (cả villa/đêm) cho MVP hay fine (room_mask) ngay? -> hiện chọn fine.
