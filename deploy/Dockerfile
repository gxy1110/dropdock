# Stage 1: Build React Web UI
FROM --platform=$BUILDPLATFORM node:22-alpine AS web-builder
RUN corepack enable && corepack prepare pnpm@11 --activate
WORKDIR /src/web
COPY web/package.json web/pnpm-lock.yaml* web/pnpm-workspace.yaml* ./
RUN pnpm install --frozen-lockfile || pnpm install
COPY web/ ./
RUN pnpm run build

# Stage 2: Build static Go 1.24 binary with embedded Web UI (zero CGO)
FROM --platform=$BUILDPLATFORM golang:1.24-alpine AS go-builder
ARG TARGETOS=linux
ARG TARGETARCH=amd64
WORKDIR /src/server
COPY server/ ./
COPY --from=web-builder /src/web/dist ./internal/webembed/dist
RUN go mod tidy && \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w" -o /out/dropdock ./cmd/dropdock

# Stage 3: Multi-arch runtime with ffmpeg + yt-dlp + nodejs (amd64 & arm64)
FROM alpine:3.21
RUN apk add --no-cache \
      ffmpeg \
      python3 \
      py3-pip \
      nodejs \
      ca-certificates \
      tzdata \
      curl \
    && pip3 install --no-cache-dir --break-system-packages yt-dlp \
    && mkdir -p /app/data /app/temp /data/uploads /data/downloads

WORKDIR /app
COPY --from=go-builder /out/dropdock /usr/local/bin/dropdock

EXPOSE 8080
ENV TZ=Asia/Shanghai \
    DROPDOCK_LISTEN=":8080" \
    DROPDOCK_DATA_DIR="/app/data" \
    DROPDOCK_TEMP_DIR="/app/temp"

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD curl -fsS http://127.0.0.1:8080/api/health || exit 1

STOPSIGNAL SIGTERM
ENTRYPOINT ["/usr/local/bin/dropdock"]
