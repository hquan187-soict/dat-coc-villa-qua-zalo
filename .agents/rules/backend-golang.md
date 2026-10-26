---
trigger: glob
globs:
  - "backend/**/*.go"
  - "backend/**/*.sql"
  - "infra/migrations/**/*.sql"
description: Enforces Golang 1.23+, PostgreSQL 16 Bitmask/RLS, Redis 7 Dual-TTL, and Webhook HMAC security standards.
---
@[backend-rules](.claude/rules/backend-golang.md)
