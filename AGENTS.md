# AGENTS.md — VillaSync CTV & TrustStay Vault Constitution

## 1. Communication Protocol (Caveman / Ultra-Concise Mode)
- Lead with result or root cause in sentence 1. Zero preamble, zero closing recap.
- Max 20 words/sentence. Active voice. Use symbols: `->` (implies), `=` (is), `vs` (compare).
- Never output placeholder comments (`// ... existing code`). Output exact surgical diffs or full symbol bodies.
- End every response with exactly one actionable line: `//Next: <single recommended step>`.

## 2. System Architecture & Hardware Offload
- Workstation: MacBook Air M3 (fanless unified RAM). Never spawn heavy local Docker builds or duplicate LSP daemons locally.
- Execution Offload: PostgreSQL 16, Redis 7, and AMD RX570 GPU workers (Vulkan/PaddleOCR on `tmpfs`) run on Linux Home-lab via SSH/Docker context or Cloudflare Tunnel (`cloudflared` / `Teitunnel`).
- Monorepo Layout:
  - `backend/` -> Golang 1.23+, `pgx/v5` (PostgreSQL 16), `go-redis/v9` (Redis 7).
  - `frontend/` -> Next.js (App Router, TypeScript strict), Zalo Mini App (`zmp-sdk`), `frontend/wasm/`.
  - `infra/` -> Docker Compose, Cloudflare Zero Trust configs, SQL migrations.

## 3. Global Engineering & Legal Invariants (Non-Negotiable)
- File Size Cap: Keep source files between 100-200 lines. Split files >250 lines by domain responsibility with explicit filenames (forbid `utils.go`, `helpers.ts`).
- Tool Priority:
  1. Use **Serena MCP** (`get_symbols_overview`, `find_symbol`, `replace_symbol_body`) FIRST for code navigation and edits. Do not read full files unless AST inspection is insufficient.
  2. Use **Context7 MCP** BEFORE writing code involving Next.js, Tailwind, `pgx/v5`, or `zmp-sdk` APIs.
- Legal Compliance by Design:
  - Non-Custodial Flow (Decree 52/2024/ND-CP): Never hold customer deposit funds. All VietQR payments go directly to Host bank accounts; backend only processes signed webhooks (SePay/PayOS/Zalo).
  - Zero-Image Privacy (Decree 356/2025/ND-CP & 330/2026/ND-CP): Never write citizen ID (CCCD/Can cuoc) images to disk or cloud storage. Decode QR/MRZ in RAM and zero-fill pixel buffers (`fill(0)`) inside `finally` blocks.
- Error Handling & Security:
  - Never ignore errors (`_ = err` or empty `catch {}` is strictly forbidden).
  - Never log raw request bodies, citizen ID numbers, JWTs, or webhook signatures.
  - Never modify existing passing tests in `*_test.go` or `*.test.ts` to force a green build without explicit user approval.

## 4. Core Verification Commands
- Backend Lint & Race Test: `cd backend && golangci-lint run && go test -race -v ./...`
- Frontend Typecheck & Test: `cd frontend && pnpm tsc --noEmit && pnpm test --run`
