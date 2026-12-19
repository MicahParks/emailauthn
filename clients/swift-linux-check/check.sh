#!/usr/bin/env bash
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo="$(cd "${1:?usage: check.sh <path to emailauthn-swift>}" && pwd)"
cache="${EMAILAUTHN_SWIFT_CACHE:-${XDG_CACHE_HOME:-$HOME/.cache}/emailauthn-clients/swift-linux-check}"
connect="$cache/connect-swift"

mkdir -p "$cache/home"
if [ ! -d "$connect" ]; then
  git clone -q --depth 1 --branch 1.2.3 https://github.com/connectrpc/connect-swift.git "$connect"
  rm -rf "$connect/.git"
  patch -s -d "$connect" -p1 <"$here/connect-swift-1.2.3-linux.patch"
fi

swift_in_docker() {
  docker run --rm --user "$(id -u):$(id -g)" --network host \
    -e HOME=/cache/home \
    -e EMAILAUTHN_API_KEY -e EMAILAUTHN_PUBLISHABLE_KEY -e EMAILAUTHN_BASE_URL -e EMAILAUTHN_ISSUER \
    -v "$cache:/cache" -v "$repo:$repo" -w "$repo" \
    swift:6.4.3 swift "$@"
}

cleanup() {
  rm -rf "$repo/Packages" "$repo/ReadmeChecks/Packages"
}
trap cleanup EXIT

test_with_patched_connect() {
  swift_in_docker package "$@" edit connect-swift --path /cache/connect-swift 2>/dev/null || true
  swift_in_docker package "$@" update
  swift_in_docker test "$@"
  swift_in_docker package "$@" unedit connect-swift --force 2>/dev/null || true
}

test_with_patched_connect --scratch-path /cache/build
test_with_patched_connect --package-path ReadmeChecks --scratch-path /cache/build-readme
