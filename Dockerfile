# ==============================================================================
# Stage 1: Build Vue 3 + Vuetify 3 static frontend (runs natively on BUILDPLATFORM)
# ==============================================================================
FROM --platform=$BUILDPLATFORM node:20-alpine AS frontend
WORKDIR /app

ARG APP_VERSION=""

COPY VERSION package.json package-lock.json ./
RUN npm ci

COPY index.html vite.config.js ./
COPY public ./public
COPY src ./src
RUN VER="${APP_VERSION:-$(tr -d '[:space:]' < VERSION)}" && \
    APP_VERSION="${VER}" npm run build

# ==============================================================================
# Stage 2: Cross-compile static Go binary with embedded dist/ (zero QEMU)
# ==============================================================================
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS builder
WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY VERSION version.go embed_dist.go embed_disk.go ./
COPY cmd ./cmd
COPY server ./server
COPY --from=frontend /app/dist ./dist

ARG APP_VERSION=""
ARG TARGETOS=linux
ARG TARGETARCH=amd64
ARG TARGETVARIANT=""

RUN VER="${APP_VERSION:-$(tr -d '[:space:]' < VERSION)}" && \
    GOARM_VAL=$(echo "${TARGETVARIANT}" | sed 's/^v//') && \
    CGO_ENABLED=0 GOOS="${TARGETOS}" GOARCH="${TARGETARCH}" GOARM="${GOARM_VAL}" \
    go build -tags embed_dist -trimpath -ldflags="-s -w -X main.Version=${VER}" \
    -o /out/keewebxs ./cmd/keewebxs && \
    mkdir -p /out/data

# ==============================================================================
# Stage 3: Minimal scratch runtime (zero RUN commands -> native multi-arch)
# ==============================================================================
FROM scratch

ARG APP_VERSION=""

LABEL org.opencontainers.image.title="KeeWebXS" \
      org.opencontainers.image.description="Lightweight, 100% offline local-network KeePass (.kdbx) web password manager" \
      org.opencontainers.image.source="https://github.com/rodrmigu/keewebxs" \
      org.opencontainers.image.version="${APP_VERSION}"

WORKDIR /app

ENV PORT=3000 \
    HOST=0.0.0.0 \
    DATA_DIR=/app/data \
    GOMEMLIMIT=32MiB

COPY --from=builder --chown=1000:1000 /out/keewebxs /app/keewebxs
COPY --from=builder --chown=1000:1000 /out/data /app/data

USER 1000:1000
EXPOSE 3000
VOLUME ["/app/data"]

HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
  CMD ["/app/keewebxs", "-healthcheck"]

ENTRYPOINT ["/app/keewebxs"]
