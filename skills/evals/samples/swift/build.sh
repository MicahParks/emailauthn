#!/usr/bin/env bash
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
cache="${XDG_CACHE_HOME:-$HOME/.cache}"
patched="$cache/emailauthn-clients/swift-linux-check/connect-swift"
if [ ! -d "$patched" ]; then
  echo "missing $patched: run clients/swift-linux-check/check.sh once" >&2
  exit 1
fi
mkdir -p "$cache/emailauthn-skill-evals/swift"
docker run --rm --user "$(id -u):$(id -g)" --network host -e HOME=/cache \
  -v "$cache/emailauthn-skill-evals/swift:/cache" -v "$patched:/patched/connect-swift:ro" \
  -v "$(dirname "$here"):$(dirname "$here")" -w "$here" \
  swift:6.4.2 sh -c 'swift package resolve && { swift package edit connect-swift --path /patched/connect-swift >/dev/null 2>&1 || true; } && swift build'
