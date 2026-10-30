# 09 — Tuần 6: Productionization (Home-lab deploy) + đóng nợ kỹ thuật (plan — DỰ THẢO, chờ user DUYỆT)

> Quy trình mỗi task giữ nguyên Tuần 5: **B1** plan (chờ OK) → **B2** test ĐỎ → **B3** code XANH → **B4** verify (lint + `go test -race` + `tsc` + vitest + build + E2E/stack thật) → **B5** cập nhật `STATE.md` (append-only) + commit (kèm attribution) + push.
> Thứ tự theo rủi ro (sập = mất gì): 1/6 schema drift khi deploy → login hỏng · 2/6 không thu hồi được token bị lộ · 3/6 pháp lý ảnh CCCD · 4/6 deploy không tái lập · 5/6 mất dữ liệu / sập dưới tải · 6/6 nợ UX + audit.
> Căn cứ: roadmap `04_roadmap_6weeks.md` §Tuần 6 (K3s/Tunnel/CI/load/backup/pilot) + các mục "nợ W6" trong `STATE.md` (WASM decoder, denylist kill-switch, Host quản lý mã mời, ASM export, happy-dom).

---

## 0. Hiện trạng & ràng buộc (đã xác minh 2026-10-30)

| Mục | Thực tế (đã kiểm) | Hệ quả cho Tuần 6 |
|---|---|---|
| **Migration** | `infra/migrations/001..013_*.sql`; chỉ áp qua `postgres` image `/docker-entrypoint-initdb.d` — **chỉ chạy khi data dir RỖNG** | Volume home-lab đang chạy sẽ **KHÔNG** nhận `009..013` → `web_sessions` thiếu → web login 500. Cần **migration engine** có versioning (TASK 1) |
| **CI/CD** | **Không** có `.github/` hay runner config | Mọi gate (lint/race/tsc/vitest/build/vuln) đang thủ công → cần pipeline (TASK 4) |
| **Container** | `infra/docker-compose.homelab.yml` chỉ có `postgres`, `redis`, `gpu-worker`; **không** Dockerfile cho `api`/`admin`/`miniapp` | Chưa có cách đóng gói & chạy API/Next trên home-lab (TASK 4) |
| **Thu hồi token** | Middleware chỉ `verify` JWT; membership tra lúc exchange/refresh (K3 ≤ 15'); **chưa** có denylist | Token bị lộ sống tối đa 15' → cần kill-switch Redis theo `sub` (TASK 2) |
| **Zero-image CCCD** | `frontend/src/features/zero-image-checkin/{checkin_scan_pipeline,ram_frame_wiper}.ts` + `apps/ctv-miniapp/src/features/guest-checkin/scan_port.ts` có interface `PixelDecoder`; **chưa** có bộ giải mã QR thật; `manual_entry_form.tsx` đã có | Nối WASM decode trong RAM (NĐ 356/2025 + 330/2026 + TT 16/2024/TT-BCA) (TASK 3) |
| **ASM export** | `backend/internal/asmexport/asm_15col_excel_builder.go` (builder, **[no test files]**); **không** route tải | Thêm handler + test + nút tải (TASK 6) |
| **Mã mời (invite)** | Backend `members.NewInviteHandler`/`NewRevokeHandler` có; CTV join có (`invite_join_form.tsx`); **thiếu** Host xem/hủy mã đang chờ | TASK 6 |
| **Backup / Load test** | **Không** có script `pg_dump`/restore, **không** k6/vegeta | TASK 5 |
| **happy-dom** | `21.0.1` (advisory high); bản vá `21.0.4` đủ chín ≥ 2026-11-03 | Nâng trong tuần, commit riêng (TASK 6) |

### Việc của user (U-tasks — phần cứng/tài khoản, session không làm thay)
- **U2** (còn nợ T5): chạy `ZALO_APP_SECRET=... go run ./cmd/zaloprobe < token.txt` trên máy có token Zalo thật → xác minh hợp đồng Graph `me` + OAuth v4 (`web_oauth`/`oauth_client`) trước prod.
- **U5** (còn nợ T5): `scanQRCode` của zmp-sdk có xin quyền / **có lưu ảnh** không? CÓ → tắt nút "Quét CCCD", chỉ "Nhập tay" + WASM (ảnh hưởng TASK 3).
- **U7**: Cloudflare account + domain + **Tunnel token** + Zero Trust Access policy (TASK 4 chỉ soạn config, token nằm ở máy user).
- **U8**: Cloudflare **R2 bucket** + credentials (hoặc S3 tương đương) cho backup (TASK 5).
- **U9**: Home-lab host (Linux + Docker/K3s) để `docker compose up` / `kubectl apply` thật; session chỉ build + smoke trong cloud container.
- **U10**: 1 Host thật (Sóc Sơn/Ba Vì) để pilot + thu feedback.
- Mục U chưa có → code theo **giả định** đánh dấu `GIẢ ĐỊNH chờ Ux` trong comment + STATE, không tự quyết thay user.

---

## 1. QUYẾT ĐỊNH TOÀN CỤC (Global — ký hiệu **D**, duyệt "D1-D6 theo khuyến nghị")

| # | Câu hỏi | Lựa chọn | **Khuyến nghị** |
|---|---|---|---|
| **D1** | Target deploy MVP | (a) `docker compose` trên 1 host · (b) K3s ngay | **(a)** compose trước (đơn giản, fanless M3/home-lab); K3s manifest để tuần sau. Roadmap ghi K3s nhưng MVP 1-host compose đủ, ít rủi ro |
| **D2** | Migration chạy khi nào | (a) service `migrate` run-once trong compose, `depends_on: postgres healthy` · (b) initContainer (K3s) | **(a)** — khớp D1; cùng binary `cmd/migrate` |
| **D3** | Secrets lúc deploy | (a) `.env` + `docker compose --env-file` (gitignore) · (b) Docker/K8s secrets · (c) SOPS | **(a)** cho MVP 1-host; **cấm** commit secret; tài liệu hoá đường nâng (b/c) |
| **D4** | Base image API | (a) `gcr.io/distroless/static` (CGO off, non-root) · (b) alpine | **(a)** — binary Go tĩnh, bề mặt tấn công nhỏ nhất (CIS Docker Benchmark) |
| **D5** | CI host | (a) GitHub Actions `.github/workflows` · (b) self-hosted runner trên home-lab | **(a)** soạn trước (chuẩn, review PR); self-hosted để U9 sau. Mạng cloud chặn Zalo nên job E2E-Zalo dùng server giả như T5/T6 |
| **D6** | Phạm vi "deploy thật" trong session | Session **build + smoke trong cloud container**; `docker compose up` thật là U9 | Session không có home-lab/K3s/domain → verify bằng build + stack thật local; đánh dấu bước cần U9 |

---

## 2. TASK 1/6 — Migration engine an toàn (schema versioning) — ký hiệu **N**

**Mục tiêu:** một lệnh `migrate up` áp dụng mọi `infra/migrations/*.sql` còn thiếu lên DB đang chạy, idempotent, phát hiện drift, chống chạy song song.

**Vì sao / rủi ro:** `docker-entrypoint-initdb.d` chỉ chạy lần đầu → `009..013` không bao giờ áp lên volume home-lab hiện có → `web_sessions`/RLS policy thiếu → **web login (TASK 6 T5) 500 ngay**. Đây là lỗ hổng deploy nghiêm trọng nhất.

**Quyết định (N):**

| # | Câu hỏi | **Khuyến nghị** |
|---|---|---|
| **N1** | Tự viết hay dùng lib (golang-migrate/goose) | **Tự viết `cmd/migrate`** tối giản (pgx đã có) — tránh thêm dep lớn; migration của repo là SQL thuần, 1 chiều (up-only cho MVP) |
| **N2** | Bảng theo dõi | `schema_migrations(version TEXT PRIMARY KEY, checksum BYTEA, applied_at TIMESTAMPTZ DEFAULT now())`; `version` = tên file (vd `013_web_sessions`) |
| **N3** | Drift | Lưu `sha256` nội dung file đã áp; lần sau file đó đổi checksum → **ABORT** (không tự re-apply), in version lỗi, không lộ nội dung |
| **N4** | Song song | `pg_advisory_lock(<hằng số>)` quanh toàn bộ run → 2 instance migrate không đua; nhả lock ở `defer` |
| **N5** | Txn | Mỗi file 1 txn (BEGIN/COMMIT trong file giữ nguyên; `cmd/migrate` bọc file **không** tự chứa BEGIN). Rà: file nào đã có BEGIN/COMMIT → chạy nguyên; cấm lồng txn |

**Files tạo/sửa:**
- `backend/cmd/migrate/main.go` (+ chia `runner.go` nếu > 200 dòng): `migrate up`, `migrate status`; đọc thư mục qua `-dir` (mặc định `infra/migrations`), `DATABASE_URL` từ env.
- `backend/cmd/migrate/runner_test.go` (**real PG**, như các integration test hiện có).
- `infra/docker-compose.homelab.yml`: thêm service `migrate` (TASK 4 wire).

**B2 test ĐỎ (hành vi):** real PG tạm → `up` lần 1 áp đủ 13 file, `schema_migrations` có 13 hàng; `up` lần 2 = no-op (0 áp mới); sửa checksum 1 hàng rồi `up` → trả lỗi drift (không áp); 2 goroutine `up` đồng thời → đúng 1 chạy phần áp (advisory lock), cái kia thấy đã áp.

**Chuẩn liên quan:** SemVer (đánh version tăng dần theo tên file); PostgreSQL 16 `pg_advisory_lock` (session-level advisory lock). **XONG** = 4 test xanh + `migrate up` chạy sạch trên stack T5.

---

## 3. TASK 2/6 — Redis denylist kill-switch (< 15') — ký hiệu **R**

**Mục tiêu:** thu hồi tức thì một `sub` (CTV/Host bị lộ hoặc bị đuổi) mà không đợi JWT 15' hết hạn.

**Vì sao / rủi ro:** hiện token bị lộ sống tối đa `MaxTokenLifetime` (15'); logout web chỉ revoke refresh chain, JWT đang sống vẫn dùng được. Cần lớp denylist tra ở `Require`.

**Quyết định (R):**

| # | Câu hỏi | **Khuyến nghị** |
|---|---|---|
| **R1** | Khoá Redis | `<env>:villasync:denylist:sub:<sub>` = "1", `EX = số giây còn lại tới token exp` (tối đa 15') — tự hết hạn, không rác |
| **R2** | Tra ở đâu | Trong `auth.Require`, **sau** verify JWT (có `sub`, `exp`): nếu denylisted → 401 `invalid_token` (cùng mã, không oracle) |
| **R3** | Redis down | **Fail-open** + log `reason=denylist_unavailable` + metric: JWT vẫn ngắn hạn 15' nên rủi ro bị chặn; fail-closed sẽ sập toàn API khi Redis rớt. (Ghi rõ trade-off trong STATE) |
| **R4** | Ai được thu hồi | `POST /api/sessions/revoke` **host-only**, body `{userId}` phải là member của host gọi (tra `host_members` trong `WithHostTx`) → set denylist cho sub đó; cấm thu hồi chéo tenant |
| **R5** | Web logout | Logout web **cũng** set denylist cho sub hiện tại (ngoài revoke chain) → kill JWT ngay |

**Files tạo/sửa:**
- `backend/internal/auth/session_denylist.go` (store: `Deny(ctx, sub, ttl)`, `IsDenied(ctx, sub) (bool, error)`).
- `backend/internal/auth/bearer_middleware.go`: tiêm denylist (tùy chọn, nil-safe như Observer) → tra sau verify.
- `backend/internal/auth/session_revoke_handler.go` + route `POST /api/sessions/revoke`.
- `web_session_handler.go` logout: thêm `Deny`.
- Test: `session_denylist_test.go` (miniredis), middleware test denied→401, handler test (host-only + cross-tenant 403), race.

**Chuẩn liên quan:** OWASP ASVS v4 §3 (Session Management — token revocation); RFC 8725 (JWT BCP — bù hạn chế stateless bằng denylist ngắn hạn). **XONG** = test xanh + `-race` + E2E: thu hồi 1 CTV → request kế 401.

---

## 4. TASK 3/6 — WASM zero-image CCCD decoder (nối thật) — ký hiệu **Q**

**Mục tiêu:** giải mã QR mặt sau CCCD/Căn cước **trong RAM**, không ảnh chạm đĩa/cloud, lấp `PixelDecoder` đang để trống.

**Vì sao / rủi ro (pháp lý):** NĐ 356/2025/NĐ-CP + 330/2026/NĐ-CP (zero-image) + TT 16/2024/TT-BCA (QR Căn cước 7+ trường). zmp `scanQRCode` (U5) có thể lưu ảnh → cần đường WASM in-app không qua native scan.

**Quyết định (Q):**

| # | Câu hỏi | **Khuyến nghị** |
|---|---|---|
| **Q1** | Thư viện | **`zxing-wasm`** (ghim version phát hành ≥ 2 tuần) — decode QR từ `ImageData`, không phụ thuộc DOM; tự build zbar/Rust tốn công, để sau |
| **Q2** | Nguồn khung hình | `getUserMedia` → `OffscreenCanvas` → `ImageData` **trong RAM**; KHÔNG `<img src>`, KHÔNG blob URL, KHÔNG lưu |
| **Q3** | Xoá bộ đệm | `pixelBuffer.fill(0)` + clear `OffscreenCanvas` (ctx.clearRect + width=0) trong `finally` ngay sau decode (đã có `ram_frame_wiper.ts` → tái dùng) |
| **Q4** | Parse | Tách 7 trường theo `|`, **GIỮ** index rỗng `[1]` (CMND 9 số) — cấm `.filter(Boolean)`; cross-validate 12 số (tỉnh 001-096, mã giới tính/thế kỷ 0/2=Nam 1/3=Nữ, năm sinh) bằng validator `cccd-core` sẵn có |
| **Q5** | Nút "Quét CCCD" | Nếu **U5 xác nhận scanQRCode lưu ảnh** → ẩn nút native, chỉ "Nhập tay" + WASM camera; nếu không lưu → giữ cả hai. Mặc định code đường WASM, gắn cờ |

**Files tạo/sửa:**
- `frontend/apps/ctv-miniapp/src/features/guest-checkin/wasm_qr_decoder.ts` (adapter `PixelDecoder`, tiêm được để test không nạp WASM).
- Nối vào `checkin_scan_pipeline.ts`; `frontend/pnpm-workspace.yaml` thêm `zxing-wasm` qua `catalog:`.
- Test: `wasm_qr_decoder.test.ts` (fake decode port → chuỗi QR cố định, **không** ảnh thật), test "pixel buffer bị zero trong finally", test parse giữ index rỗng + cross-validate (có thể đã có ở cccd-core → không trùng lặp).

**Chuẩn liên quan:** NĐ 356/2025 + 330/2026 + TT 16/2024/TT-BCA; ISO/IEC 18004 (QR Code symbology). **XONG** = test xanh + `tsc` + build miniapp + chứng minh không có đường lưu ảnh (grep `toDataURL`/`toBlob`/`URL.createObjectURL` trong luồng = 0).

---

## 5. TASK 4/6 — Dockerize + CI/CD gates + Cloudflare Tunnel config — ký hiệu **I**

**Mục tiêu:** đóng gói tái lập + cổng chất lượng tự động + đường vào Zero-Trust.

**Quyết định (I):**

| # | Câu hỏi | **Khuyến nghị** |
|---|---|---|
| **I1** | Dockerfile API | Multi-stage: builder `golang:1.27` (CGO_ENABLED=0) → `distroless/static:nonroot`; healthcheck gọi `/healthz` |
| **I2** | Admin (Next) | `next build` **standalone** → runtime `node:22-slim` non-root; `API_ORIGIN` lúc build (rewrite `/api`+`/auth`) |
| **I3** | Miniapp | `vite build` → `nginx:alpine` tĩnh (deploy Mini App thật vẫn qua `zmp-cli` + App ID = U-task) |
| **I4** | CI jobs | `backend` (golangci-lint + `go test -race` + `govulncheck`), `frontend` (`tsc` + vitest + build + `pnpm audit`), `docker` (build 3 image). Cache go/pnpm. Mạng CI chặn Zalo → E2E-Zalo dùng server giả (T6) |
| **I5** | Tunnel | `infra/cloudflared/config.yml` ingress `admin.<domain>`→admin:3000, `api.<domain>`→api:8080; Access policy (email allowlist) tài liệu hoá; **token = U7** |
| **I6** | Compose | Thêm `api`, `migrate`(run-once), `admin`, `cloudflared` vào `docker-compose.homelab.yml`; `.dockerignore`; secrets qua `--env-file .env` (D3) |

**Files tạo/sửa:** `backend/Dockerfile`, `frontend/apps/host-admin/Dockerfile`, `frontend/apps/ctv-miniapp/Dockerfile`, `.dockerignore`, `.github/workflows/ci.yml`, `infra/cloudflared/config.yml`, cập nhật `infra/docker-compose.homelab.yml`, `infra/README_deploy.md` (runbook).

**B4 verify (D6 — trong cloud container):** `docker build` thật nếu daemon sẵn (nếu không: `go build` + `next build` standalone + `vite build` smoke); validate YAML workflow (chạy đúng các lệnh gate local một lượt); `govulncheck ./...`. Đánh dấu `docker compose up` đầu-cuối + Tunnel = **U9**.

**Chuẩn liên quan:** OCI Image Spec; CIS Docker Benchmark (non-root, read-only, no-new-privileges); SLSA (build provenance — ghi chú hướng nâng). **XONG** = image build được (hoặc smoke build) + CI chạy đủ gate local xanh + runbook.

---

## 6. TASK 5/6 — Backup/restore (pg_dump → R2) + load test (k6) — ký hiệu **L**

**Mục tiêu:** sao lưu có kiểm chứng phục hồi + đo ngưỡng chịu tải luồng giữ căn.

**Quyết định (L):**

| # | Câu hỏi | **Khuyến nghị** |
|---|---|---|
| **L1** | Dump | `pg_dump -Fc` (custom, nén) → tên theo UTC ISO-8601; gửi R2 bằng `rclone`/`aws s3` (U8 cấp credential) |
| **L2** | Kiểm chứng | **Round-trip test**: dump → `pg_restore` vào DB tạm → so `COUNT`/checksum bảng chính → xoá DB tạm. Backup không restore được = không phải backup |
| **L3** | Retention / lịch | Giữ 7 ngày + 4 tuần; `systemd timer` (hoặc cron) 02:00 ICT; 3-2-1 rule |
| **L4** | Load test | k6 `hold_flow.js`: N VU reserve→QR đồng thời; thresholds `http_req_duration p(95)<500ms`, `http_req_failed<1%`; chạy vào stack local thật |
| **L5** | Bí mật | Script **không** in DSN/credential; `set -euo pipefail`; trap dọn file tạm |

**Files tạo/sửa:** `infra/scripts/backup_pg.sh`, `infra/scripts/restore_verify.sh`, `infra/loadtest/hold_flow.js`, `infra/systemd/villasync-backup.{service,timer}`, cập nhật `infra/README_deploy.md`.

**B4 verify:** chạy `backup_pg.sh` + `restore_verify.sh` round-trip thật trên PG local (báo "rows khớp"); chạy k6 (nếu binary sẵn; nếu không, tải bản ghim qua proxy) vào stack T5 → dán p95/error. **XONG** = round-trip xanh + số k6 + thresholds đạt (hoặc nêu nghẽn).

**Chuẩn liên quan:** ISO/IEC 27001:2022 A.8.13 (Information backup); nguyên tắc 3-2-1.

---

## 7. TASK 6/6 — Đóng nợ UX + audit — ký hiệu **H**

**Mục tiêu:** Host quản lý mã mời đang chờ + tải báo cáo ASM + nâng happy-dom.

**Quyết định (H):**

| # | Câu hỏi | **Khuyến nghị** |
|---|---|---|
| **H1** | List invite | `GET /api/invites` trả mã **đang chờ** của host (hash/last-4, hạn, người tạo) — **không** trả mã thô; revoke dùng handler sẵn có |
| **H2** | ASM export | `GET /api/checkins/export?from=&to=` host-only → stream `.xlsx` từ `asm_15col_excel_builder`; **cột 7 `idNumber` ép kiểu String** giữ số 0 đầu; file **không** lưu server; log không chứa số CCCD/tên |
| **H3** | Cảnh báo PII | Nút tải có xác nhận "chứa dữ liệu cá nhân, chỉ dùng khai báo lưu trú (Luật Cư trú 68/2020/QH14 Điều 30)" |
| **H4** | happy-dom | Nâng `21.0.4` (đủ chín ≥ 2026-11-03) **commit riêng**; chạy lại toàn bộ vitest |

**Files tạo/sửa:** `backend/internal/members/invite_list_handler.go` + route; `backend/internal/checkin/asm_export_handler.go` + route; admin UI `features/ctvs` (list + hủy mã) + nút Export; `frontend/pnpm-workspace.yaml` (happy-dom). Test đỏ tương ứng (handler + RLS host-only + UI).

**Chuẩn liên quan:** Luật Cư trú 68/2020/QH14 Điều 30 (khai báo lưu trú); định dạng ASM 15 cột (Bộ Công an). **XONG** = test xanh + export mở được bằng trình đọc xlsx (kiểm 15 cột, cột 7 là text) + happy-dom xanh.

---

## 8. Lịch & định nghĩa XONG

- Thứ tự bắt buộc: **1 → 2 → 3 → 4 → 5 → 6** (deploy an toàn trước, nợ UX sau). TASK 4 phụ thuộc TASK 1 (service `migrate`).
- **XONG mỗi task** = `golangci-lint` 0 + `go test -race` xanh (0 SKIP test RLS) + `tsc` 0 + vitest xanh + build xanh + E2E/stack thật khi có endpoint/UI + `STATE.md` cập nhật + **không** sửa test cũ + **không** log/commit secret.
- **XONG Tuần 6** = 6 task XONG + `docker build` (hoặc smoke) xanh + CI gate xanh local + backup round-trip xanh + k6 có số + runbook `infra/README_deploy.md`. Bước cần phần cứng (U7-U10) ghi rõ "chờ user".

## 9. Rủi ro & giảm thiểu
- **Migration drift (TASK 1):** checksum guard + advisory lock; **không** auto-fix file đã áp.
- **Fail-open denylist (TASK 2):** chấp nhận vì JWT 15'; ghi trade-off; để ngỏ nâng fail-closed khi có Redis HA.
- **Ảnh CCCD (TASK 3):** grep chặn mọi API tạo ảnh/blob; test "zero trong finally".
- **Secret khi deploy (TASK 4/5):** `--env-file` gitignore; script không in giá trị; CI dùng server giả cho Zalo (mạng chặn).
- **Tải (TASK 5):** k6 thresholds là cổng; nghẽn → tối ưu trước pilot (U10).
- **Phạm vi cloud (D6):** session build+smoke; `compose up`/Tunnel/R2/K3s/pilot là U7-U10 — không báo "đã deploy" khi mới build.

## 10. Câu hỏi mở chuyển tiếp từ Tuần 5 (vẫn treo)
- U2 `zaloprobe` (hợp đồng Zalo v4/Graph) · U5 `scanQRCode` lưu ảnh? · U3 PayOS VA vs STK thật · xoay khoá CCCD (re-encrypt job — có thể thành TASK phụ nếu user muốn) · react-router/@sentry moderate bắc cầu qua zmp (chờ upstream hoặc `overrides`).
