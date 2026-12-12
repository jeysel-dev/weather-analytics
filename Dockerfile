# ─────────────────────────────────────────────────────────────────────────────
# Weather Analytics — API (Go 1.24) + frontend (web/, Vite) — spec 036
#
# Multi-stage:
#   1. node:22-slim                     -> build do frontend Vite
#   2. golang:1.24-alpine (CGO_ENABLED=0) -> binário estático com templates e assets embarcados (embed.FS)
#   3. gcr.io/distroless/static-debian12 -> imagem final mínima, non-root (1000:1000), read-only rootfs
#
# Contexto de build: RAIZ do repositório.
# ─────────────────────────────────────────────────────────────────────────────
FROM node:22-slim AS frontend-build

WORKDIR /web

COPY web/package.json web/package-lock.json ./
RUN npm ci

COPY web/ ./
# outDir do Vite é ../api/internal/web/static → /api/internal/web/static neste stage
RUN npm run build

# ─────────────────────────────────────────────────────────────────────────────
FROM golang:1.26-alpine AS api-builder

WORKDIR /src/api

COPY api/go.mod api/go.sum ./
RUN go mod download

COPY api/ ./
COPY --from=frontend-build /api/internal/web/static/ ./internal/web/static/

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/weather-api ./cmd/server

# ─────────────────────────────────────────────────────────────────────────────
FROM gcr.io/distroless/static-debian12

WORKDIR /app

COPY --from=api-builder /out/weather-api /app/weather-api

USER 1000:1000

EXPOSE 8000

HEALTHCHECK --interval=30s --timeout=10s --retries=3 \
    CMD ["/app/weather-api", "-healthcheck"]

ENTRYPOINT ["/app/weather-api"]
