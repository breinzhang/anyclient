#!/usr/bin/env bash
# Install the launcher from distribution/npm through a throwaway local registry
# and run it, to prove the npm channel works before anything reaches npmjs.org.
# The launcher must find the platform package of this machine, accept its
# checksum and start; a tampered payload must be refused.
#
#   scripts/release/smoke-test.sh [port]
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/../.."

DIR=distribution/npm
[ -f "$DIR/packages.json" ] || { echo "missing $DIR: run scripts/release/assemble.mjs first" >&2; exit 1; }
PORT=${1:-4873}
VERSION=$(node scripts/release/version.mjs --check)
LAUNCHER=$(node -e 'const p = require("./distribution/npm/packages.json"); console.log(p.at(-1).name)')
PREFIX=$(mktemp -d)
REGISTRY_PID=""

cleanup() {
  [ -z "$REGISTRY_PID" ] || kill "$REGISTRY_PID" 2>/dev/null || true
  rm -rf "$PREFIX"
}
trap cleanup EXIT

node scripts/test-registry.js "$DIR" "$PORT" &
REGISTRY_PID=$!
disown "$REGISTRY_PID" 2>/dev/null || true
for _ in $(seq 1 50); do
  curl -fsS -o /dev/null "http://localhost:$PORT/$LAUNCHER" 2>/dev/null && break
  sleep 0.2
done

echo "==> npm install -g $LAUNCHER (registry http://localhost:$PORT)"
npm install -g --prefix "$PREFIX" --registry "http://localhost:$PORT" --loglevel=error "$LAUNCHER"
BIN="$PREFIX/bin/localdevtool"
[ -x "$BIN" ] || { echo "launcher was not installed into $PREFIX/bin" >&2; exit 1; }

echo "==> launcher resolves the platform package"
OUTPUT=$("$BIN" --version)
echo "$OUTPUT"
grep -qx "localdevtool $VERSION" <<< "$OUTPUT" || { echo "unexpected --version output" >&2; exit 1; }

PLATFORM_PACKAGE="$LAUNCHER-$(node -e 'console.log(`${process.platform}-${process.arch}`)')"
# npm nests the dependencies of a global install below the launcher package.
PAYLOAD_FILE=$(node -e '
  const fs = require("fs"), path = require("path");
  const dir = path.dirname(require.resolve(`${process.argv[1]}/package.json`, { paths: [process.argv[2]] }));
  const payload = path.join(dir, "payload");
  const [file] = fs.readdirSync(payload);
  console.log(path.join(payload, file));
' "$PLATFORM_PACKAGE" "$PREFIX/lib/node_modules/$LAUNCHER")

echo "==> a tampered payload is refused"
printf '\0' >> "$PAYLOAD_FILE"
MESSAGE=$("$BIN" --version 2>&1 || true)
echo "$MESSAGE"
grep -q "does not match its SHA-256 checksum" <<< "$MESSAGE" || {
  echo "the launcher did not report the checksum mismatch" >&2
  exit 1
}

echo "==> ok"
