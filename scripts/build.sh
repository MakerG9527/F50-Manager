#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
npm --prefix web ci --no-audit --no-fund
npm --prefix web run build
export CGO_ENABLED=0
go test ./...
go vet ./...
GOOS=linux GOARCH="${1:-$(go env GOARCH)}" go build -trimpath -ldflags="-s -w" -o bin/f50-manager .
sha256sum bin/f50-manager
