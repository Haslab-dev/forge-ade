#!/bin/sh
# Render ForgeADE Blood views to evidence/blood using the UI host headless path.
set -eu
ROOT="$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)"
BIN="${FORGE_ADE_BIN:-$ROOT/build/forge-ade-blood}"
WS="${1:-$ROOT}"
OUT="$ROOT/evidence/blood"
mkdir -p "$OUT"
if [ ! -x "$BIN" ]; then
  echo "missing binary: $BIN" >&2
  exit 1
fi
for view in agent agent-chat board git bots editor studio settings; do
  FORGE_BLOOD_VIEW="$view" "$BIN" --headless-render "$OUT/${view}.png" --frames 8 "$WS"
done
