#!/usr/bin/env bash
# Build and package one release target into dist/<target>/ (see targets.mjs for
# the list). Goes through the project's Wails Taskfiles so release builds share
# their flags with a local `wails3 task build`.
#
#   macos-arm64   Apple Silicon macOS host (codesign, hdiutil)
#   windows-x64   Windows amd64 host with NSIS, or any host for the exe alone
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/../.."

TARGET=${1:?usage: build-target.sh <target>}
APP=anyclient

case "$TARGET" in
  macos-arm64) goarch=arm64 ;;
  windows-x64) goarch=amd64 ;;
  *) echo "unsupported target: $TARGET (expected macos-arm64 or windows-x64)" >&2; exit 1 ;;
esac

VERSION=$(node scripts/release/version.mjs --check)
OUT="dist/$TARGET"
rm -rf "$OUT"
mkdir -p "$OUT"
echo "==> building $TARGET (version $VERSION)"

case "$TARGET" in
  macos-arm64)
    [ "$(uname -s)" = Darwin ] || { echo "macOS targets need a macOS host" >&2; exit 1; }
    # Builds bin/$APP, wraps it in the ad-hoc signed bin/$APP.app, then the DMG.
    wails3 task darwin:package:dmg ARCH="$goarch"
    mv "bin/$APP.dmg" "$OUT/$APP-$VERSION-$TARGET.dmg"
    # --norsrc leaves out the "._" AppleDouble sidecars that ditto would add
    # for macOS metadata: unpacking those with plain unzip breaks the seal.
    ditto -c -k --norsrc --keepParent "bin/$APP.app" "$OUT/$APP-$VERSION-$TARGET.zip"
    ;;

  windows-x64)
    wails3 task windows:package EXTRA_TAGS=purego ARCH="$goarch"
    installers=(bin/anyclient-*-installer.exe)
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
esac

echo "==> done"
find "$OUT" -type f -exec ls -lh {} +
