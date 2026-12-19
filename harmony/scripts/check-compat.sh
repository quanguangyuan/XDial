#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."
target="${1:?pass an explicit hdc target}"
ndk="${ANDROID_NDK_HOME:-$HOME/Library/Android/sdk/ndk/27.1.12297006}"
compiler="$ndk/toolchains/llvm/prebuilt/darwin-x86_64/bin/aarch64-linux-android26-clang"
export GOFLAGS= GOTOOLCHAIN="go$(awk '$1 == "go" { print $2; exit }' go.mod)" GOWORK=off
bash scripts/prepare-patched-go-mod.sh --check || bash scripts/prepare-patched-go-mod.sh
out="$PWD/build/harmony"
mkdir -p "$out"
work=$(mktemp -d "$out/control.XXXXXX")
trap 'rm -rf "$work"' EXIT
export GOWORK="$PWD/build/patched-go/xdial.work"
# Mirror scripts/build-android-core.sh (API 26, its build tags) so the control covers the shipped Android paths.
android_control() {
    GOOS=android GOARCH=arm64 CGO_ENABLED=1 CC="'$compiler'" go test -c -trimpath -buildvcs=false \
        -tags with_gvisor,with_utls -o "$work/$1.test" ./core/libbox
}
go test -tags with_gvisor,with_utls,xdial_omit_tailssh -count=1 \
    -run '^Test(INV|GenerateNEMode|GenerateMacOSModeUnchanged|TUNCompatibility|SocketProtection|PlatformNetworkInterfaces|TUNHandover|Picker|ManualOverride|AutomaticBounce|HostInterfaceFacts|VPNOutboundDoesNotFallBack)' \
    ./core/config ./core/mobile ./core/libbox
android_control before
bash harmony/scripts/check-device.sh "$target"
android_control after
cmp "$work/before.test" "$work/after.test"
shasum -a 256 "$work/after.test"
echo 'PASS: Android arm64 libbox test binaries match'
