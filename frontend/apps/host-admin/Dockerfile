# Host admin (Next.js) image. Build context = frontend/ (the pnpm workspace root).
#   docker build -f apps/host-admin/Dockerfile --build-arg API_ORIGIN=https://api.example.com -t villasync/admin .
# Multi-stage: pnpm install + next build (standalone) -> node:22-slim non-root runtime.

FROM node:22-slim AS builder
WORKDIR /app
ENV PNPM_HOME=/pnpm CI=true
RUN corepack enable && corepack prepare pnpm@12.15.0 --activate

# Manifests first for a cached install (lockfile is authoritative).
COPY pnpm-workspace.yaml pnpm-lock.yaml package.json ./
COPY packages/api-contract/package.json packages/api-contract/package.json
COPY packages/cccd-core/package.json packages/cccd-core/package.json
COPY packages/vi-format/package.json packages/vi-format/package.json
COPY apps/host-admin/package.json apps/host-admin/package.json
COPY apps/ctv-miniapp/package.json apps/ctv-miniapp/package.json
RUN pnpm install --frozen-lockfile

COPY . .
# API_ORIGIN is baked into the rewrites at build time (next.config.ts); never a secret.
ARG API_ORIGIN=http://127.0.0.1:8080
ENV API_ORIGIN=${API_ORIGIN}
ARG NEXT_PUBLIC_DISABLE_DEV_TOKEN=true
ENV NEXT_PUBLIC_DISABLE_DEV_TOKEN=$NEXT_PUBLIC_DISABLE_DEV_TOKEN
RUN pnpm --filter host-admin build

FROM node:22-slim AS runner
WORKDIR /app
ENV NODE_ENV=production PORT=3000 HOSTNAME=0.0.0.0
# The /v/[token] page calls the API from the server at REQUEST time (load_public_check.ts), so the
# origin baked into the rewrites must also exist at runtime, or it falls back to 127.0.0.1 (no API).
ARG API_ORIGIN=http://127.0.0.1:8080
ENV API_ORIGIN=${API_ORIGIN}
# standalone bundles the server + only the traced node_modules; static assets are copied beside it.
COPY --from=builder --chown=node:node /app/apps/host-admin/.next/standalone ./
COPY --from=builder --chown=node:node /app/apps/host-admin/.next/static ./apps/host-admin/.next/static

USER node
EXPOSE 3000
HEALTHCHECK --interval=30s --timeout=3s CMD node -e "fetch('http://127.0.0.1:3000/').then(r=>process.exit(r.ok?0:1)).catch(()=>process.exit(1))"
ENTRYPOINT ["node", "apps/host-admin/server.js"]
