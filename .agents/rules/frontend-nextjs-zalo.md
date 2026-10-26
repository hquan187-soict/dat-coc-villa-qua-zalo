---
trigger: glob
globs:
  - "frontend/**/*.{ts,tsx,js,json}"
  - "frontend/wasm/**/*.{rs,go,c,ts}"
description: Enforces Next.js TypeScript, Zero-Image CCCD QR/WASM memory wipe, ASM 15-column export, and Zalo Mini App rules.
---
@[frontend-rules](.claude/rules/frontend-nextjs-zalo.md)
