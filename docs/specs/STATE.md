# STATE — Bối cảnh & Tiến độ

> **Đọc file này đầu mỗi session.** Nguồn sự thật DUY NHẤT về "đang ở đâu, làm gì tiếp".
> Luật = [AGENTS.md](../../AGENTS.md). Thiết kế = [specs](.). File này = trạng thái.

## Resume nhanh (dán vào prompt đầu session)
> "Đọc docs/specs/STATE.md + file spec liên quan. Tiếp tục task đang DOING."

## Đang làm gì
- **Phase:** Tuần 1 — Khóa lõi ([04_roadmap](04_roadmap_6weeks.md)).
- **DOING:** (chưa bắt đầu code)
- **NEXT:** test đua `go test -race` 2 CTV + 2 webhook trùng -> sửa holdlock multi-night atomic.

## Checklist (cập nhật cuối mỗi task)
### Tuần 1 — Khóa lõi
- [ ] holdlock: key theo đêm + room_mask, Lua multi-night atomic
- [ ] idempotency webhook: INSERT ON CONFLICT DO NOTHING
- [ ] booking commit txn: SELECT FOR UPDATE + bitmask
- [ ] test `-race`: 2 CTV + 2 webhook trùng -> đúng 1 booking
### Tuần 2 — Bảo mật dữ liệu
- [ ] RLS SET LOCAL + test isolation host A/B
- [ ] AES-256-GCM + HMAC blind index CCCD
- [ ] nối WASM decode (no image) + verify fill(0) finally
### Tuần 3-6
- [ ] (xem 04_roadmap)

## Nhật ký quyết định (append-only, ngắn)
- 2026-10-26: Postgres `FOR UPDATE` = khóa thật; Redis = guard UX sớm.
- 2026-10-26: Idempotency theo event_id UNIQUE, không theo thời gian.
- 2026-10-26: Hold lock theo đêm + room_mask (code cũ khóa cả villa/1 đêm = sai).

## Câu hỏi mở / chờ quyết
- Chọn SePay hay PayOS làm provider chính? (ảnh hưởng format webhook)
- Khóa coarse (cả villa/đêm) cho MVP hay fine (room_mask) ngay? -> hiện chọn fine.
