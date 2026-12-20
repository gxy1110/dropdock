# Stage 1: Build React Web UI
FROM node:22-alpine AS web-builder
RUN corepack enable && corepack prepare pnpm@11 --activate
WORKDIR /src/web
COPY web/package.json web/pnpm-lock.yaml* web/pnpm-workspace.yaml* ./
RUN pnpm install --frozen-lockfile || pnpm install
COPY web/ ./
RUN pnpm run build

# Stage 2: Build static Go binary with embedded Web UI
FROM --platform=$BUILDPLATFORM golang:1.23-alpine AS go-builder
ARG TARGETOS=linux
ARG TARGETARCH=amd64
WORKDIR /src/server
COPY server/ ./
COPY --from=web-builder /src/web/dist ./internal/webembed/dist
RUN go mod tidy && \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w" -o /out/dropdock ./cmd/dropdock

# Stage 3: Minimal runtime image (~20MB, amd64 & arm64)
FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=go-builder /out/dropdock /usr/local/bin/dropdock
RUN mkdir -p /app/data
EXPOSE 8080
ENV DROPDOCK_LISTEN=":8080" \
    DROPDOCK_DATA_DIR="/app/data"
STOPSIGNAL SIGTERM
ENTRYPOINT ["/usr/local/bin/dropdock"]
