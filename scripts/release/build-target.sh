#!/usr/bin/env bash
# Build and package one release target into dist/<target>/ (see targets.mjs for
# the list). Goes through the project's Wails Taskfiles so release builds share
# their flags with a local `wails3 task build`.
#
#   macos-arm64 | macos-x64      macOS host (codesign, hdiutil)
#   windows-x64 | windows-arm64  Windows host with NSIS, or any host for the exe alone
#   linux-x64   | linux-arm64    any host
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/../.."

TARGET=${1:?usage: build-target.sh <target>}
APP=LocalDevTool

case "$TARGET" in
  macos-arm64 | linux-arm64 | windows-arm64) goarch=arm64 ;;
  macos-x64 | linux-x64 | windows-x64) goarch=amd64 ;;
  *) echo "unknown target: $TARGET" >&2; exit 1 ;;
esac

VERSION=$(node scripts/release/version.mjs --check)
OUT="dist/$TARGET"
rm -rf "$OUT"
mkdir -p "$OUT"
echo "==> building $TARGET (version $VERSION)"

case "$TARGET" in
  macos-*)
    [ "$(uname -s)" = Darwin ] || { echo "macOS targets need a macOS host" >&2; exit 1; }
    # Builds bin/$APP, wraps it in the ad-hoc signed bin/$APP.app, then the DMG.
    wails3 task darwin:package:dmg ARCH="$goarch"
    mv "bin/$APP.dmg" "$OUT/$APP-$VERSION-$TARGET.dmg"
    # --norsrc leaves out the "._" AppleDouble sidecars that ditto would add
    # for macOS metadata: unpacking those with plain unzip breaks the seal.
    ditto -c -k --norsrc --keepParent "bin/$APP.app" "$OUT/$APP-$VERSION-$TARGET.zip"
    ;;

  windows-*)
    wails3 task windows:package EXTRA_TAGS=purego ARCH="$goarch"
    installers=(bin/localdevtool-*-installer.exe)
    [ -e "${installers[0]}" ] || { echo "NSIS installer not found under bin/" >&2; exit 1; }
    mv "${installers[0]}" "$OUT/$APP-$VERSION-$TARGET-setup.exe"
    mkdir -p "$OUT/payload"
    cp "bin/$APP.exe" "$OUT/payload/$APP.exe"
    zip_dest="$OUT/$APP-$VERSION-$TARGET-portable.zip"
    if command -v powershell.exe >/dev/null 2>&1; then
      out_win=$(cd "$OUT" && pwd -W)
      powershell.exe -NoProfile -NonInteractive -Command \
        "Compress-Archive -Path '$out_win/payload/$APP.exe' -DestinationPath '$out_win/$APP-$VERSION-$TARGET-portable.zip'"
    else
      zip -q -j "$zip_dest" "$OUT/payload/$APP.exe"
    fi
    ;;

  linux-*)
    # CGO-free build (-tags purego): GTK4 / WebKitGTK are loaded at runtime,
    # so no development packages are needed on the build host.
    wails3 task linux:build EXTRA_TAGS=purego ARCH="$goarch"
    export GOARCH="$goarch"
    export GIT_COMMITTER_NAME="${GIT_COMMITTER_NAME:-brein}"
    export GIT_COMMITTER_EMAIL="${GIT_COMMITTER_EMAIL:-brein@users.noreply.github.com}"
    for format in deb rpm; do
      # wails3 names the result "<out>/<name>.<format>", without version or arch.
      wails3 tool package -name "$APP" -format "$format" \
        -config build/linux/nfpm/nfpm.yaml -out "$OUT"
      mv "$OUT/$APP.$format" "$OUT/$APP-$VERSION-$TARGET.$format"
    done
    mkdir -p "$OUT/payload"
    cp "bin/$APP" "$OUT/payload/localdevtool"
    ;;
esac

echo "==> done"
find "$OUT" -type f -exec ls -lh {} +
