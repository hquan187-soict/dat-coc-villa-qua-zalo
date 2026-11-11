# VillaSync API image. Build context = repo root (needs backend/ + infra/migrations).
#   docker build -f backend/Dockerfile -t villasync/api .
# Multi-stage: static CGO-free binaries -> distroless/static:nonroot (no shell, runs as uid 65532).
# The one image ships six binaries; compose runs /api (default) or /migrate (run-once service);
# /cccdrotate is the manual CCCD key-rotation ops job and /hostctl seeds the first Host of a
# tenant and its PayOS channel. They run as the compose services of the same name (profile "ops"),
# because the machine that runs the stack may have no Go toolchain to build them on the spot.
# /payossim is a TEST tool: it signs a PayOS-shaped webhook and posts it to loopback or
# api:8080 only, and refuses to start unless APP_ENV is dev or staging.

FROM golang:1.27 AS builder
WORKDIR /src

# Cache module downloads: copy manifests first.
COPY backend/go.mod backend/go.sum ./
RUN go mod download

COPY backend/ ./
# CGO off + trimmed paths -> reproducible static binaries that run on distroless/static.
ENV CGO_ENABLED=0 GOOS=linux GOFLAGS=-trimpath
RUN go build -ldflags="-s -w" -o /out/api ./cmd/api \
 && go build -ldflags="-s -w" -o /out/migrate ./cmd/migrate \
 && go build -ldflags="-s -w" -o /out/healthcheck ./cmd/healthcheck \
 && go build -ldflags="-s -w" -o /out/cccdrotate ./cmd/cccdrotate \
 && go build -ldflags="-s -w" -o /out/hostctl ./cmd/hostctl \
 && go build -ldflags="-s -w" -o /out/payossim ./cmd/payossim

FROM gcr.io/distroless/static:nonroot
WORKDIR /
COPY --from=builder /out/api /api
COPY --from=builder /out/migrate /migrate
COPY --from=builder /out/healthcheck /healthcheck
COPY --from=builder /out/cccdrotate /cccdrotate
COPY --from=builder /out/hostctl /hostctl
COPY --from=builder /out/payossim /payossim
# Migrations travel with the image so the run-once `migrate` service needs no bind mount.
COPY infra/migrations /migrations

USER nonroot:nonroot
EXPOSE 8080
# distroless has no curl; the static /healthcheck probes /healthz itself.
HEALTHCHECK --interval=15s --timeout=5s --start-period=10s --retries=3 CMD ["/healthcheck"]
ENTRYPOINT ["/api"]
