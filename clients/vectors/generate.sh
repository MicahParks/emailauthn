#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

printf '{"Replace": {"%s": "%s"}}\n' \
  "$root/internal/signing/sdk_vectors_test.go" \
  "$root/clients/vectors/sdk_vectors_test.go" >"$work/overlay.json"
(cd "$root" && SDK_VECTORS_OUT="$work/vectors.json" go test -overlay "$work/overlay.json" -run '^TestSDKVectors$' -count=1 ./internal/signing/)
for copy in go/testdata typescript/test python/tests kotlin/src/test/resources swift/ReadmeChecks/Tests/ReadmeChecksTests dart/test rust/tests; do
  mkdir -p "$root/clients/$copy"
  cp "$work/vectors.json" "$root/clients/$copy/vectors.json"
done
