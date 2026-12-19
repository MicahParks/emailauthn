# shellcheck shell=bash disable=SC2034
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
clients="$root/clients"
clone="$root"
if common="$(git -C "$root" rev-parse --path-format=absolute --git-common-dir 2>/dev/null)"; then
  clone="$(dirname "$common")"
fi
sdks="${EMAILAUTHN_SDKS_DIR:-$(dirname "$clone")}"
cache="${XDG_CACHE_HOME:-$HOME/.cache}/emailauthn-clients"
jvm_image=gradle:9.9.4-jdk21
dart_image=dart:3.14.3

repo_of() {
  case "$1" in
    typescript) echo "$sdks/emailauthn-js" ;;
    *) echo "$sdks/emailauthn-$1" ;;
  esac
}
