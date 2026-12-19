#!/usr/bin/env bash
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
exec docker run --rm --name "skill-eval-swift-${PORT:-8080}" --user "$(id -u):$(id -g)" --network host \
  -e PORT -e EMAILAUTHN_API_KEY -e EMAILAUTHN_BASE_URL -e EMAILAUTHN_ISSUER \
  -v "$here:$here:ro" -w "$here" \
  swift:6.4.2 .build/debug/Notes
