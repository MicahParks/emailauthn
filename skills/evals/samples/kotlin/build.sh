#!/usr/bin/env bash
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
cache="${XDG_CACHE_HOME:-$HOME/.cache}/emailauthn-skill-evals/gradle"
mkdir -p "$cache"
docker run --rm --user "$(id -u):$(id -g)" --network host \
  -e GRADLE_USER_HOME=/cache -e HOME=/tmp \
  -v "$cache:/cache" -v "$(dirname "$here"):$(dirname "$here")" -w "$here" \
  gradle:9.8.2-jdk21 gradle --no-daemon --console=plain installDist
