# CTV Mini App static image. Build context = frontend/ (the pnpm workspace root).
#   docker build -f apps/ctv-miniapp/Dockerfile --build-arg VITE_API_ORIGIN=https://api.example.com -t villasync/miniapp .
# The real Zalo Mini App deploy still goes through zmp-cli + App ID; this image is for the
# home-lab preview behind the Tunnel.

FROM node:22-slim AS builder
WORKDIR /app
ENV CI=true
RUN corepack enable && corepack prepare pnpm@12.15.0 --activate

COPY pnpm-workspace.yaml pnpm-lock.yaml package.json ./
COPY packages/api-contract/package.json packages/api-contract/package.json
COPY packages/cccd-core/package.json packages/cccd-core/package.json
COPY packages/vi-format/package.json packages/vi-format/package.json
COPY apps/host-admin/package.json apps/host-admin/package.json
COPY apps/ctv-miniapp/package.json apps/ctv-miniapp/package.json
RUN pnpm install --frozen-lockfile

COPY . .
# Public API origin only (a secret must never enter a client bundle).
ARG VITE_API_ORIGIN=
ENV VITE_API_ORIGIN=${VITE_API_ORIGIN}
RUN pnpm --filter ctv-miniapp build

FROM nginxinc/nginx-unprivileged:1.27-alpine AS runner
COPY apps/ctv-miniapp/nginx.conf /etc/nginx/conf.d/default.conf
# zmp-vite-plugin redirects Vite's outDir to www/ (that is the folder `zmp deploy` uploads).
COPY --from=builder /app/apps/ctv-miniapp/www /usr/share/nginx/html
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s CMD wget -qO- http://127.0.0.1:8080/ >/dev/null || exit 1
