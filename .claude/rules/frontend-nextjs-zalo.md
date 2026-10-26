---
paths:
  - "frontend/**/*.{ts,tsx,js,json}"
  - "frontend/wasm/**/*.{rs,go,c,ts}"
---
# Next.js TypeScript + WebAssembly + Zalo Mini App Rules

## TypeScript & UI Architecture
- Strict typing enforced: `any` and `@ts-ignore` are forbidden. Use `unknown` + `zod` validation at all boundaries.
- Keep components under 150 lines. Design mobile-first thumb-zone UI for CTVs and high-contrast 18px+ buttons with haptic feedback (`navigator.vibrate(100)`) for elderly housekeepers.

## Zero-Image CCCD/Can Cuoc Decoder & WASM Memory Safety
- Support both pre-07/2024 Chip CCCD (front QR, 7 pipe-delimited fields) and post-07/2024 Can Cuoc (Circular 16/2024/TT-BCA back QR, 7+ fields).
- NEVER use `.filter(Boolean)` when splitting QR strings by `|`; preserve empty index `[1]` (legacy 9-digit CMND) to prevent field shifting.
- Cross-validate 12-digit ID: `index 0..2` province code (`001`-`096`), `index 3` gender/century code (`0,2`=Nam, `1,3`=Nu), `index 4..5` birth year match.
- Execute `pixelBuffer.fill(0)` and clear `OffscreenCanvas` inside a `finally` block immediately after decoding.
- Format ASM Ministry of Public Security Excel export with exact 15 columns; force String type on column 7 (`idNumber`) to preserve leading zeros.

## Zalo Mini App (`zmp-sdk`) Constraints
- Guard all `zmp-sdk` native calls behind client readiness checks (`'use client'`). Never expose private MAC/Webhook keys in `NEXT_PUBLIC_*`.
