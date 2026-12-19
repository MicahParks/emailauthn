#!/usr/bin/env bash
set -euo pipefail

# A token the caller exported stays a shell variable: only the process it is for gets it.
export -n NPM_TOKEN UV_PUBLISH_TOKEN CARGO_REGISTRY_TOKEN MAVEN_CENTRAL_USERNAME MAVEN_CENTRAL_PASSWORD \
  MAVEN_SIGNING_KEY_FILE MAVEN_SIGNING_KEY_PASSPHRASE
unset EMAILAUTHN_API_KEY EMAILAUTHN_PUBLISHABLE_KEY EMAILAUTHN_BASE_URL EMAILAUTHN_ISSUER

source "$(dirname "${BASH_SOURCE[0]}")/common.sh"
env_file="$clone/.env"
signing_key=22485886C63305AFF0DBBF0769A7444A2C52862A
central=https://central.sonatype.com/api/v1/publisher

usage() {
  echo "usage: publish.sh <go|typescript|python|kotlin|swift|dart|rust|web|react> [--dry-run]" >&2
  exit 2
}

fail() {
  echo "publish: $*" >&2
  exit 1
}

refuse() {
  if ! $dry_run; then
    fail "$@"
  fi
  echo "publish: without --dry-run this is refused: $*" >&2
}

package=""
dry_run=false
for argument in "$@"; do
  case "$argument" in
    --dry-run) dry_run=true ;;
    go | typescript | python | kotlin | swift | dart | rust | web | react) package="$argument" ;;
    *) usage ;;
  esac
done
[ -n "$package" ] || usage

work="$(mktemp -d)"
cleanup() {
  if [ -d "$work/gnupg" ]; then
    GNUPGHOME="$work/gnupg" gpgconf --kill all
  fi
  rm -rf "$work"
}
trap cleanup EXIT

secret() (
  set +eu
  unset "$1"
  # shellcheck disable=SC1090
  source "$env_file" >/dev/null
  [ -n "${!1:-}" ] || fail "$1 is not set in $env_file"
  printf '%s' "${!1}"
)

exists() {
  local status
  status="$(curl -sSL -o /dev/null -w '%{http_code}' -A emailauthn-publish "$1")" || true
  case "$status" in
    200) return 0 ;;
    404) return 1 ;;
    *) fail "$1 answered $status, neither 200 nor 404" ;;
  esac
}

on_npm() {
  exists "https://registry.npmjs.org/${1/\//%2F}/$2"
}

has_tag() {
  local found
  found="$(git ls-remote --tags origin "refs/tags/$1")"
  [ -n "$found" ]
}

version_in() {
  local version
  version="$(sed -nE "s|^$2.*|\1|p" "$1" | head -n 1)"
  [[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+ ]] || fail "$PWD/$1 names no version"
  echo "$version"
}

clean=true
check_checkout() {
  if [ -n "$(git status --porcelain)" ]; then
    clean=false
    refuse "$PWD has uncommitted changes"
  fi
  git fetch --quiet origin main
  git merge-base --is-ancestor HEAD origin/main || refuse "$PWD's commit is not on origin/main"
  exists "https://github.com/MicahParks/$1" || refuse "github.com/MicahParks/$1 is not public"
}

# npm ci in a worktree would empty the node_modules its link shares with the main checkout.
node_install() {
  [ -L node_modules ] || npm ci
}

in_docker() {
  local image="$1" cache_name="$2"
  shift 2
  mkdir -p "$cache/$cache_name/home/.config/dart"
  docker run --rm --user "$(id -u):$(id -g)" -e HOME=/cache/home -e PUB_CACHE=/cache/pub \
    -e GRADLE_USER_HOME=/cache/gradle-home -v "$cache/$cache_name:/cache" -v "$PWD:$PWD" -w "$PWD" \
    "${docker_options[@]}" "$image" "$@"
}
docker_options=()

test_go() {
  go mod tidy -diff
  go vet -tags integration ./...
  go test ./...
}

test_typescript() {
  node_install
  npm run typecheck
  npm run format:check
  npm test
}

test_web() {
  test_typescript
}

test_react() {
  (cd ../web && node_install && npm run build)
  test_typescript
}

test_python() {
  uv run pytest
  uv run ruff check
  uv run ruff format --check
}

test_rust() {
  cargo fmt --check
  cargo clippy --locked --all-targets -- -D warnings
  cargo test --locked
}

test_kotlin() {
  in_docker "$jvm_image" kotlin ./gradlew --no-daemon build
}

test_dart() {
  in_docker "$dart_image" dart sh -c 'dart pub get && dart analyze && dart test'
}

test_swift() {
  "$clients/swift-linux-check/check.sh" .
}

publish_npm() {
  local tarball token npmrc="$work/npmrc"
  npm pack --pack-destination "$work"
  tarball="$(echo "$work"/*.tgz)"
  : >"$npmrc"
  if $dry_run; then
    npm publish "$tarball" --userconfig "$npmrc" --dry-run
    return
  fi
  token="$(secret NPM_TOKEN)"
  # shellcheck disable=SC2016
  echo '//registry.npmjs.org/:_authToken=${NPM_TOKEN}' >"$npmrc"
  NPM_TOKEN="$token" npm publish "$tarball" --userconfig "$npmrc"
}

publish_python() {
  local token
  uv build --out-dir "$work/dist"
  uvx twine check --strict "$work"/dist/*
  if $dry_run; then
    return
  fi
  token="$(secret UV_PUBLISH_TOKEN)"
  UV_PUBLISH_TOKEN="$token" uv publish "$work"/dist/*
}

publish_rust() {
  local token options=(--locked)
  $clean || options+=(--allow-dirty)
  cargo publish "${options[@]}" --dry-run
  if $dry_run; then
    return
  fi
  token="$(secret CARGO_REGISTRY_TOKEN)"
  CARGO_REGISTRY_TOKEN="$token" cargo publish --locked --no-verify
}

publish_dart() {
  local options=(--dry-run)
  $clean || options+=(--ignore-warnings)
  in_docker "$dart_image" dart dart pub publish "${options[@]}"
  if $dry_run; then
    return
  fi
  [ -f "$HOME/.config/dart/pub-credentials.json" ] || fail "no pub.dev login: run dart pub login"
  docker_options=(-v "$HOME/.config/dart:/cache/home/.config/dart")
  in_docker "$dart_image" dart dart pub publish --force
}

publish_tag() {
  if $dry_run; then
    echo "would tag $(git rev-parse --short HEAD) as $1 and push the tag"
    return
  fi
  git tag -a "$1" -m "$(basename "$PWD") $1"
  if ! git push origin "refs/tags/$1"; then
    git tag -d "$1"
    exit 1
  fi
}

publish_go() {
  publish_tag "v$version"
  if ! $dry_run; then
    (cd "$work" && env -u GOPRIVATE -u GONOPROXY -u GONOSUMDB GOENV=off GOWORK=off GOPROXY=https://proxy.golang.org go list -m "github.com/MicahParks/emailauthn-go@v$version")
  fi
}

publish_kotlin() {
  local key="${MAVEN_SIGNING_KEY_FILE:-}" passphrase="${MAVEN_SIGNING_KEY_PASSPHRASE:-}" fingerprint="$signing_key"
  export GNUPGHOME="$work/gnupg"
  mkdir -m 700 "$GNUPGHOME"
  if $dry_run; then
    key="$work/signing-key.asc"
    passphrase=throwaway
    gpg --batch --quiet --pinentry-mode loopback --passphrase "$passphrase" \
      --quick-generate-key "EmailAuthn publish.sh --dry-run" default default 1d
    gpg --batch --pinentry-mode loopback --passphrase "$passphrase" --armor --export-secret-keys >"$key"
    fingerprint="$(gpg --batch --with-colons --list-secret-keys | awk -F: '$1 == "fpr" { print $10; exit }')"
  else
    [ -n "$key" ] || key="$(secret MAVEN_SIGNING_KEY_FILE)"
    [ -n "$passphrase" ] || passphrase="$(secret MAVEN_SIGNING_KEY_PASSPHRASE)"
    gpg --batch --quiet --import "$key"
    gpg --batch --list-secret-keys "$fingerprint" >/dev/null || fail "$key does not hold the key $fingerprint"
  fi

  docker_options=(-v "$(realpath "$key"):/signing-key.asc:ro" -e MAVEN_SIGNING_KEY_FILE=/signing-key.asc -e MAVEN_SIGNING_KEY_PASSPHRASE)
  MAVEN_SIGNING_KEY_PASSPHRASE="$passphrase" in_docker "$jvm_image" kotlin ./gradlew --no-daemon centralBundle
  check_bundle build/central-bundle.zip "$fingerprint"
  if ! $dry_run; then
    upload_bundle build/central-bundle.zip
  fi
}

check_bundle() {
  local bundle="$work/bundle" directory="com/emailauthn/emailauthn/$version" file sum expected=() element verdict
  unzip -q "$1" -d "$bundle"
  for file in .jar -javadoc.jar -sources.jar .module .pom; do
    file="$directory/emailauthn-$version$file"
    expected+=("$file" "$file.asc")
    for sum in md5 sha1 sha256 sha512; do
      expected+=("$file.$sum")
      [ "$(cat "$bundle/$file.$sum")" = "$("${sum}sum" <"$bundle/$file" | cut -d ' ' -f 1)" ] || fail "$file.$sum does not match"
    done
    verdict="$(gpg --batch --status-fd 1 --verify "$bundle/$file.asc" "$bundle/$file" 2>/dev/null)" || true
    grep -q "^\[GNUPG:\] VALIDSIG .*$2" <<<"$verdict" || fail "$file.asc is not a signature by $2"
  done
  diff <(printf '%s\n' "${expected[@]}" | sort) <(cd "$bundle" && find . -type f -printf '%P\n' | sort) || fail "the bundle's files are not the expected ones"
  for element in name description url licenses developers scm; do
    grep -q "<$element>" "$bundle/$directory/emailauthn-$version.pom" || fail "the POM has no <$element>"
  done
  echo "bundle: ${#expected[@]} files, every checksum right, every signature by $2"
}

upload_bundle() {
  local username password authorization deployment status
  username="$(secret MAVEN_CENTRAL_USERNAME)"
  password="$(secret MAVEN_CENTRAL_PASSWORD)"
  authorization="Authorization: Bearer $(printf '%s:%s' "$username" "$password" | base64 -w 0)"
  post() {
    curl -sS --fail-with-body -X POST -H @<(echo "$authorization") "$@"
  }
  deployment="$(post -F "bundle=@$1" "$central/upload?name=emailauthn-$version&publishingType=USER_MANAGED")"
  echo "uploaded as deployment $deployment"
  while true; do
    status="$(post "$central/status?id=$deployment")"
    case "$(jq -r .deploymentState <<<"$status")" in
      PENDING | VALIDATING) sleep 5 ;;
      VALIDATED) return ;;
      *) fail "the Central Portal answered: $(jq . <<<"$status")" ;;
    esac
  done
}

case "$package" in
  web | react)
    cd "$clients/$package"
    repository=emailauthn
    ;;
  *)
    cd "$(repo_of "$package")"
    repository="$(basename "$PWD")"
    ;;
esac
check_checkout "$repository"

published=false
case "$package" in
  go)
    version="$(version_in README.md 'go get github.com/MicahParks/emailauthn-go@v(.*)')"
    ! has_tag "v$version" || published=true
    ;;
  swift)
    version="$(version_in README.md '.*emailauthn-swift\.git", from: "([^"]*)"')"
    ! has_tag "$version" || published=true
    ;;
  typescript | web | react)
    version="$(version_in package.json '  "version": "([^"]*)"')"
    ! on_npm "$(node -p 'require("./package.json").name')" "$version" || published=true
    ;;
  python)
    version="$(version_in pyproject.toml 'version = "([^"]*)"')"
    ! exists "https://pypi.org/pypi/emailauthn/$version/json" || published=true
    ;;
  rust)
    version="$(version_in Cargo.toml 'version = "([^"]*)"')"
    ! exists "https://crates.io/api/v1/crates/emailauthn/$version" || published=true
    ;;
  dart)
    version="$(version_in pubspec.yaml 'version: (.*)')"
    ! exists "https://pub.dev/api/packages/emailauthn/versions/$version" || published=true
    ;;
  kotlin)
    version="$(version_in build.gradle.kts 'version = "([^"]*)"')"
    grep -q "com.emailauthn:emailauthn:$version\"" README.md || refuse "README.md installs another version than $version"
    ! exists "https://repo1.maven.org/maven2/com/emailauthn/emailauthn/$version/emailauthn-$version.pom" || published=true
    ;;
esac
! $published || refuse "$package $version is already published"
if [ "$package" = react ]; then
  web="$(version_in ../web/package.json '  "version": "([^"]*)"')"
  on_npm @micahparks/emailauthn-web "$web" || refuse "@micahparks/emailauthn-web $web, its peer, is not on npm yet: publish web first"
fi

"test_$package"
case "$package" in
  typescript | web | react) publish_npm ;;
  swift) publish_tag "$version" ;;
  *) "publish_$package" ;;
esac
if $dry_run; then
  echo "$package $version: checked, not published"
elif [ "$package" = kotlin ]; then
  echo "$package $version: uploaded and valid, on Maven Central once Publish is pressed at https://central.sonatype.com/publishing/deployments"
else
  echo "$package $version: published"
fi
