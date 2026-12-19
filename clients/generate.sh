#!/usr/bin/env bash
set -euo pipefail

# shellcheck source-path=SCRIPTDIR
source "$(dirname "${BASH_SOURCE[0]}")/common.sh"
languages=(go typescript python kotlin swift dart rust)
swift_image=swift:6.4.3

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
protos="$work/protos"
protos_2023="$work/protos-2023"

prepare_protos() {
  mkdir -p "$protos/emailauthn" "$protos_2023/emailauthn/v1"
  cp -R "$root/proto/emailauthn/v1" "$protos/emailauthn/v1"
  cp -R "$clients/third_party/googleapis/google" "$protos/google"
  local file
  for file in "$protos"/emailauthn/v1/*.proto; do
    sed 's/^edition = "2024";$/edition = "2023";/' "$file" >"$protos_2023/emailauthn/v1/$(basename "$file")"
    grep -q '^edition = "2023";$' "$protos_2023/emailauthn/v1/$(basename "$file")"
  done
}

remove_tracked_files() {
  local repo="$1"
  if [ -d "$repo/.git" ]; then
    git -C "$repo" ls-files -z | (cd "$repo" && xargs -0 -r rm -f --)
  fi
}

buf_generate() {
  local template="$1" out="$2" input="$3" path
  shift 3
  local paths=()
  for path in "$@"; do
    paths+=(--path "$input/$path")
  done
  buf generate "$input" --template "$clients/buf/$template.gen.yaml" -o "$out" "${paths[@]}"
}

generate_go() {
  (cd "$root" && buf_generate go "$1/gen" "$protos" emailauthn)
}

generate_typescript() {
  local bin="$root/frontend/node_modules/.bin"
  if [ ! -x "$bin/protoc-gen-es" ]; then
    echo "protoc-gen-es is missing: run npm install in $root/frontend" >&2
    exit 1
  fi
  PATH="$bin:$PATH" buf_generate typescript "$1/src/gen" "$protos" emailauthn google/rpc
}

generate_python() {
  buf_generate python "$1/src" "$protos" emailauthn
  buf_generate python "$1/src/emailauthn" "$protos" google/rpc
}

fetch() {
  local url="$1" sha256="$2" dest="$3"
  curl -fsSL "$url" -o "$dest"
  echo "$sha256  $dest" | sha256sum --check --quiet -
}

in_docker() {
  local image="$1" dir="$2"
  shift 2
  docker run --rm --user "$(id -u):$(id -g)" -e HOME=/w -v "$dir:/w" -w /w "$image" sh -c "$*"
}

keep_bin() {
  local build="$1" tools="$2"
  mkdir -p "$tools"
  mv "$build/bin" "$tools/bin"
  rm -rf "$build"
}

kotlin_tools() {
  local protoc=37.0 connect=0.10.0
  local tools="$cache/plugins-kotlin-protoc-$protoc-connect-$connect-${jvm_image#gradle:}"
  if [ ! -d "$tools" ]; then
    local build="$tools.build"
    rm -rf "$build" && mkdir -p "$build/bin"
    fetch "https://github.com/protocolbuffers/protobuf/releases/download/v$protoc/protoc-$protoc-linux-x86_64.zip" \
      afa8f4004b4c8f446c03359258f6819d57bf061e6a92d5d52b42949a28c6ba88 "$build/protoc.zip"
    unzip -q -j "$build/protoc.zip" bin/protoc -d "$build/bin"
    fetch "https://github.com/connectrpc/connect-kotlin/releases/download/v$connect/protoc-gen-connect-kotlin-$connect.jar" \
      30d166ba87b6c9a4dfa501a2241f23b0c6523960828a798bce45294988ccc65b "$build/bin/protoc-gen-connect-kotlin.jar"
    printf '#!/bin/sh\nexec docker run --rm -i -v "%s:/plugin.jar:ro" %s java -jar /plugin.jar\n' \
      "$tools/bin/protoc-gen-connect-kotlin.jar" "$jvm_image" >"$build/bin/protoc-gen-connect-kotlin"
    chmod +x "$build/bin/protoc-gen-connect-kotlin"
    keep_bin "$build" "$tools"
  fi
  echo "$tools/bin"
}

swift_tools() {
  local protobuf=1.43.0 connect=1.2.3
  local tools="$cache/plugins-swift-protobuf-$protobuf-connect-$connect-${swift_image#swift:}"
  if [ ! -d "$tools" ]; then
    local build="$tools.build"
    rm -rf "$build" && mkdir -p "$build/bin"
    git clone -q -c advice.detachedHead=false --depth 1 --branch "$protobuf" https://github.com/apple/swift-protobuf "$build/swift-protobuf"
    git clone -q -c advice.detachedHead=false --depth 1 --branch "$connect" https://github.com/connectrpc/connect-swift "$build/connect-swift"
    in_docker "$swift_image" "$build" \
      'cd swift-protobuf && swift build -c release --static-swift-stdlib --product protoc-gen-swift &&
       cd ../connect-swift && swift build -c release --static-swift-stdlib --product protoc-gen-connect-swift' >&2
    cp "$build/swift-protobuf/.build/release/protoc-gen-swift" "$build/connect-swift/.build/release/protoc-gen-connect-swift" "$build/bin/"
    keep_bin "$build" "$tools"
  fi
  echo "$tools/bin"
}

dart_tools() {
  local protoc=25.1.0 connect=2.0.1
  local tools="$cache/plugins-dart-protoc-$protoc-connect-$connect-${dart_image#dart:}"
  if [ ! -d "$tools" ]; then
    local build="$tools.build"
    rm -rf "$build" && mkdir -p "$build/bin" "$build/src"
    printf 'name: plugins\nenvironment:\n  sdk: ^3.7.0\ndependencies:\n  protoc_plugin: %s\n  connectrpc: %s\n' \
      "$protoc" "$connect" >"$build/src/pubspec.yaml"
    in_docker "$dart_image" "$build" \
      "export PUB_CACHE=/w/pub && cd src && dart pub get && p=/w/pub/hosted/pub.dev &&
       dart compile exe --packages=.dart_tool/package_config.json -o /w/bin/protoc-gen-dart \$p/protoc_plugin-$protoc/bin/protoc_plugin.dart &&
       dart compile exe --packages=.dart_tool/package_config.json -o /w/bin/protoc-gen-connect-dart \$p/connectrpc-$connect/bin/protoc-gen-connect-dart.dart" >&2
    keep_bin "$build" "$tools"
  fi
  echo "$tools/bin"
}

generate_kotlin() {
  local bin
  bin="$(kotlin_tools)"
  PATH="$bin:$PATH" buf_generate kotlin "$1/src/gen" "$protos" emailauthn
}

generate_swift() {
  local bin
  bin="$(swift_tools)"
  PATH="$bin:$PATH" buf_generate swift "$1/Sources/EmailAuthn/Gen" "$protos" emailauthn google/rpc
  PATH="$bin:$PATH" buf_generate swift.connect "$1/Sources/EmailAuthn/Gen" "$protos_2023" emailauthn
}

generate_dart() {
  local bin
  bin="$(dart_tools)"
  PATH="$bin:$PATH" buf_generate dart "$1/lib/src/gen" "$protos" emailauthn google/rpc
}

generate_rust() {
  local buffa=0.9.2 connect=0.10.0
  local tools="$cache/rust-buffa-$buffa-connect-$connect"
  if [ ! -x "$tools/bin/protoc-gen-buffa" ] || [ ! -x "$tools/bin/protoc-gen-connect-rust" ]; then
    cargo install --locked --root "$tools" "protoc-gen-buffa@$buffa" "connectrpc-codegen@$connect"
  fi
  PATH="$tools/bin:$PATH" buf_generate rust "$1/src/gen" "$protos" emailauthn google/rpc
  PATH="$tools/bin:$PATH" buf_generate rust.connect "$1/src/gen" "$protos" emailauthn
}

snippet_names() {
  local dir
  for dir in "$root"/docs/snippets/*/; do
    if [ -f "$dir$1" ]; then
      basename "$dir"
    fi
  done
}

camel_case() {
  sed -E 's/-([a-z0-9])/\U\1/g' <<<"$1"
}

snippet_header() {
  printf '%s Generated by clients/generate.sh from docs/snippets/%s/%s: compiled by the checks, never run.\n' "$1" "$2" "$3"
}

snippet_imports() {
  local pattern="$1" file
  shift
  for file in "$@"; do
    awk -v pattern="$pattern" '$0 ~ pattern { print; next } /^[[:space:]]*$/ { next } { exit }' "$file"
  done | sort -u
}

snippet_body() {
  awk -v pattern="$1" -v indent="$3" '
    !body && ($0 ~ pattern || $0 ~ /^[[:space:]]*$/) { next }
    { body = 1; print ($0 == "" ? "" : indent $0) }
  ' "$2"
}

snippets_go() {
  (cd "$root" && go run ./clients/gosnippets docs/snippets "$1/snippets")
}

snippets_python() {
  local dir="$1/tests/snippets" name
  mkdir -p "$dir"
  for name in $(snippet_names python.py); do
    {
      snippet_header '#' "$name" python.py
      cat "$root/docs/snippets/$name/python.py"
    } >"$dir/${name//-/_}.py"
  done
}

snippets_typescript() {
  local dir="$1/test/snippets" name file
  mkdir -p "$dir"
  for name in $(snippet_names typescript.ts); do
    file="$root/docs/snippets/$name/typescript.ts"
    {
      snippet_header // "$name" typescript.ts
      cat "$file"
      if ! grep -qE '^(import|export) ' "$file"; then
        printf '\nexport {};\n'
      fi
    } >"$dir/$name.ts"
  done
}

snippets_kotlin() {
  local dir="$1/src/test/kotlin/com/emailauthn/snippets" name file function
  mkdir -p "$dir"
  for name in $(snippet_names kotlin.kt); do
    file="$root/docs/snippets/$name/kotlin.kt"
    function="$(camel_case "$name")Snippet"
    {
      snippet_header // "$name" kotlin.kt
      printf 'package com.emailauthn.snippets\n\n'
      snippet_imports '^import ' "$root/docs/snippets/client/kotlin.kt" "$file"
      printf '\nsuspend fun %s() {\n' "$function"
      snippet_body '^import ' "$file" '    '
      printf '}\n'
    } >"$dir/${function^}.kt"
  done
}

snippets_swift() {
  local dir="$1/ReadmeChecks/Sources/ReadmeChecks/Snippets" name file function
  mkdir -p "$dir"
  for name in $(snippet_names swift.swift); do
    file="$root/docs/snippets/$name/swift.swift"
    function="$(camel_case "$name")Snippet"
    {
      snippet_header // "$name" swift.swift
      snippet_imports '^import ' "$root/docs/snippets/client/swift.swift" "$file"
      printf '\nfunc %s() async throws {\n' "$function"
      snippet_body '^import ' "$file" '    '
      printf '}\n'
    } >"$dir/${function^}.swift"
  done
}

snippets_dart() {
  local dir="$1/test/snippets" name file
  mkdir -p "$dir"
  for name in $(snippet_names dart.dart); do
    file="$root/docs/snippets/$name/dart.dart"
    {
      snippet_header // "$name" dart.dart
      printf '// ignore_for_file: unused_import, unused_local_variable, unused_element\n\n'
      { snippet_imports '^import ' "$root/docs/snippets/client/dart.dart" "$file"; echo "import 'context.dart';"; } | sort -u
      printf '\nFuture<void> %sSnippet() async {\n' "$(camel_case "$name")"
      snippet_body '^import ' "$file" '  '
      printf '}\n'
    } >"$dir/${name//-/_}.dart"
  done
}

snippets_rust() {
  local name
  mkdir -p "$1/tests"
  {
    snippet_header // '*' rust.rs
    printf '#![allow(unused)]\n\nuse emailauthn::{Client, v1};\n\ntype SnippetResult = Result<(), Box<dyn std::error::Error + Send + Sync>>;\n'
    for name in $(snippet_names rust.rs); do
      printf '\n#[rustfmt::skip]\nmod %s {\n    use super::*;\n\n' "${name//-/_}"
      printf '    pub async fn run(\n'
      printf '        client: &Client,\n        access_token: String,\n        credential_json: &str,\n        secret: &str,\n        signature_header: &str,\n        body: &[u8],\n    ) -> SnippetResult {\n'
      snippet_body '^$' "$root/docs/snippets/$name/rust.rs" '        '
      printf '        Ok(())\n    }\n}\n'
    done
  } >"$1/tests/snippets.rs"
}

generate() {
  local language="$1" repo stage="$work/stage/$1"
  repo="$(repo_of "$language")"
  echo "$language -> $repo"
  mkdir -p "$stage" "$repo"
  "generate_$language" "$stage"
  if declare -F "snippets_$language" >/dev/null; then
    "snippets_$language" "$stage"
  fi
  remove_tracked_files "$repo"
  cp -R "$stage/." "$repo/"
  cp -R "$clients/$language/." "$repo/"
  cp "$root/LICENSES/Apache-2.0.txt" "$repo/LICENSE"
}

if [ "$#" -eq 0 ]; then
  set -- "${languages[@]}"
fi
for language in "$@"; do
  if [[ " ${languages[*]} " != *" $language "* ]]; then
    echo "unknown language: $language (one of: ${languages[*]})" >&2
    exit 1
  fi
done
prepare_protos
for language in "$@"; do
  generate "$language"
done
