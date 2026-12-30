#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
export CGO_ENABLED=0 GOOS=linux
if (( $# == 0 )); then set -- "$(go env GOARCH)"; fi
go mod verify
for arch in "$@"; do
  unset GOARM
  case "$arch" in
    amd64|arm64|riscv64) export GOARCH="$arch" ;;
    armv7|arm) export GOARCH=arm GOARM=7; arch=armv7 ;;
    *) echo 'Expected amd64, arm64, armv7, or riscv64' >&2; exit 1 ;;
  esac
  dir="build/linux-$arch"
  mkdir -p "$dir"
  go build -mod=readonly -trimpath -buildvcs=false -ldflags="-s -w" -o "$dir/jhmail" ./cmd/jhmail
done
