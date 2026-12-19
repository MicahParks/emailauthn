#!/usr/bin/env bash
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
exec docker run --rm --name "skill-eval-kotlin-${PORT:-8080}" --user "$(id -u):$(id -g)" --network host \
  -e PORT -e EMAILAUTHN_API_KEY -e EMAILAUTHN_BASE_URL -e EMAILAUTHN_ISSUER \
  -v "$here:$here:ro" -w "$here" \
  gradle:9.8.2-jdk21 build/install/notes/bin/notes
