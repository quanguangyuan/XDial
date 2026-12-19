#!/usr/bin/env bash
# Check selected shared APIs and patched dependencies without building the OHOS host.
set -euo pipefail
cd "$(dirname "$0")/.."
export GOFLAGS= GOTOOLCHAIN="go$(awk '$1 == "go" { print $2; exit }' go.mod)"
GOWORK=off bash scripts/prepare-patched-go-mod.sh --check || GOWORK=off bash scripts/prepare-patched-go-mod.sh
mkdir -p build/harmony
work=$(mktemp -d "$PWD/build/harmony/compat.XXXXXX")
trap 'rm -rf "$work"' EXIT
GOWORK=off bash scripts/prepare-patched-go-mod.sh --harmony "$work"
export GOWORK="$work/go.work"
# Run the actual patched probe on macOS too, without the Linux-only endpoint.
fd="$work/gvisor/pkg/tcpip/link/fdbased"
go test -count=1 "$fd/harmony_fd.go" "$fd/harmony_fd_test.go"
tags=harmony,with_gvisor,with_utls,mobile_no_tailscale,http2legacy,netgo,osusergo
go test -count=1 -tags "$tags" \
	-run '^Test(AndroidSwitch|PacketIngress|PacketSwitch|TUNCompatibility)' ./core/libbox
# HarmonyOS uses the Android arm64 sources. The patched packet endpoint is
# excluded from macOS builds, so compile it for the target on every host.
CGO_ENABLED=0 GOOS=android GOARCH=arm64 go build -tags "$tags" ./core/libbox
