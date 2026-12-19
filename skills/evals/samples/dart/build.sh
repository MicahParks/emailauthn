#!/usr/bin/env bash
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
cache="${XDG_CACHE_HOME:-$HOME/.cache}/emailauthn-skill-evals/dart"
mkdir -p "$cache" "$here/build"
docker run --rm --user "$(id -u):$(id -g)" --network host \
  -e HOME=/cache -e PUB_CACHE=/cache/pub \
  -v "$cache:/cache" -v "$(dirname "$here"):$(dirname "$here")" -w "$here" \
  dart:stable sh -c 'dart pub get && dart compile exe bin/server.dart -o build/server'
