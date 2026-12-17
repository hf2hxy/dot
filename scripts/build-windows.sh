#!/bin/sh
# Cross-compiles build/xynote.exe from macOS/Linux. No cgo or C toolchain
# is needed: Gio and the pen hook use only syscalls.
set -eu
cd "$(dirname "$0")/.."
# The version the app reports (and compares with new releases).
VERSION=${VERSION:-$(git describe --tags --abbrev=0 2>/dev/null | sed 's/^v//')}
VERSION=${VERSION:-0.0.0}
mkdir -p build
go run ./tools/winres -version "$VERSION" # the icon and name Windows shows
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -H windowsgui -X dot/internal/update.Version=${VERSION}" -o build/xynote.exe ./cmd/dot
GOOS=windows GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -H windowsgui -X dot/internal/update.Version=${VERSION}" -o build/xynote-arm64.exe ./cmd/dot
echo "Built build/xynote.exe and build/xynote-arm64.exe"
