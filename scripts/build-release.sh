#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
WEB_DIR="$ROOT_DIR/web"
SERVER_DIR="$ROOT_DIR/server"
EMBED_DIST="$SERVER_DIR/internal/webembed/dist"
OUT_DIR="$ROOT_DIR/dist-release"

echo "==> 1/3 Building React Web UI..."
(cd "$WEB_DIR" && pnpm install && pnpm run build)

echo "==> 2/3 Embedding Web assets into Go server..."
find "$EMBED_DIST" -mindepth 1 ! -name '.gitkeep' -exec rm -rf {} +
cp -r "$WEB_DIR/dist/." "$EMBED_DIST/"

echo "==> 3/3 Cross-compiling DropDock static binaries..."
mkdir -p "$OUT_DIR"
(
  cd "$SERVER_DIR"
  go mod tidy
  go test ./...
  CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o "$OUT_DIR/dropdock-linux-amd64" ./cmd/dropdock
  CGO_ENABLED=0 GOOS=linux   GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o "$OUT_DIR/dropdock-linux-arm64" ./cmd/dropdock
  CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o "$OUT_DIR/dropdock-windows-amd64.exe" ./cmd/dropdock
)

echo "==> Done! Binaries written to $OUT_DIR"
