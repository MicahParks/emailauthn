# clients

The seven SDK repositories are built from here. Each is a sibling directory of this repository's clone and its own git repository; nothing in them is edited by hand.

`web/` and `react/` are not among them: they are the drop-in sign-in UI, `@micahparks/emailauthn-web` and `@micahparks/emailauthn-react`, written by hand and built and tested in place (`just test`, `just test-ui-sdk-e2e`). `generate.sh` does not touch them; `publish.sh` publishes them too. Each has its own README.

| Language | Repository | `clients/` source | Generated into |
| --- | --- | --- | --- |
| Go | `../emailauthn-go` | `go/` | `gen/` |
| TypeScript | `../emailauthn-js` | `typescript/` | `src/gen/` |
| Python | `../emailauthn-python` | `python/` | `src/emailauthn/v1/`, `src/emailauthn/google/rpc/` |
| Kotlin | `../emailauthn-kotlin` | `kotlin/` | `src/gen/java/`, `src/gen/kotlin/` |
| Swift | `../emailauthn-swift` | `swift/` | `Sources/EmailAuthn/Gen/` |
| Dart | `../emailauthn-dart` | `dart/` | `lib/src/gen/` |
| Rust | `../emailauthn-rust` | `rust/` | `src/gen/buffa/`, `src/gen/connect/` |

- **Generated**: the messages and Connect clients of `emailauthn.v1`, plus `google.rpc.ErrorInfo` and `RetryInfo` where the language has no standard package for them (TypeScript, Python, Swift, Dart, Rust; Go uses `genproto`, Kotlin uses `proto-google-common-protos`). Committed in the SDK repositories, never here.
- **Hand-written**: everything in `clients/<language>/`: the entry point, the package manifest and lockfile, the README, the tests, `.gitignore`. Every SDK ships the client for the ten services, the rate-limit retry, the access-token verifier, webhook verification, the error-reason helper, and the name helpers. Python, Kotlin, Swift, Dart, and Rust keep the README's use of the token verifier as a file of its own (`readme/`, or the `ReadmeChecks` package in Swift), which its tests compile and run against the vectors.
- **Templates**: `clients/buf/<language>*.gen.yaml` pin every plugin.

## Regenerate

```sh
clients/generate.sh              # all seven
clients/generate.sh go python    # some
```

For each language the script:

1. generates into a temporary directory from a copy of `proto/emailauthn/v1` plus `google/rpc/{error_details,status}.proto` from `third_party/googleapis/`, so a failed generation leaves the repository as it was;
2. removes the repository's git-tracked files, so a file deleted here disappears there (`.git` and ignored build output stay);
3. copies the generated code, then `clients/<language>/`, into the repository, with the docs' API samples (`docs/snippets/*/`) written as files each language's checks compile and never run (Go's through `gosnippets/`).

No build output is committed: the npm package's `dist/` is built when it is packed.

Then run that SDK's checks and commit in its repository. `EMAILAUTHN_SDKS_DIR` replaces the destination, by default the parent of the repository's clone, from a worktree too.

Rules:

- Change an SDK here, then regenerate. A direct edit in an SDK repository is deleted by the next run.
- Run formatters, linters, and builds in the SDK repository, not in `clients/<language>/`: the copy is verbatim, so a cache left here lands there.
- A lockfile counts as hand-written: after changing dependencies, regenerate it in the SDK repository and copy it back (`go.sum`, `package-lock.json`, `Cargo.lock`).
- Every SDK is Apache-2.0: `generate.sh` copies `LICENSES/Apache-2.0.txt` into each repository as `LICENSE`.

## Toolchain

| Language | Generators | Where they run | Proto edition |
| --- | --- | --- | --- |
| Go | `protoc-gen-go`, `protoc-gen-connect-go` (connect-go v2) | `go tool` from the root `go.mod` | 2024, Opaque API |
| TypeScript | `protoc-gen-es` | `frontend/node_modules/.bin` (run `npm install` in `frontend/` first) | 2024 |
| Python | `protoc-gen-py`, `protoc-gen-connectrpc` | `uvx`, pinned in the template | 2024 |
| Rust | `protoc-gen-buffa`, `protoc-gen-connect-rust` | `cargo install` into `~/.cache/emailauthn-clients/` on first use, pinned in `generate_rust` | 2024 |
| Kotlin | `protoc` builtins `java` and `kotlin`, `protoc-gen-connect-kotlin` | `protoc` from its GitHub release; the connect-kotlin jar run in `gradle:9.9.4-jdk21`; both sha256-pinned in `kotlin_tools`. Managed mode for `com.emailauthn.v1` | 2024 |
| Swift | `protoc-gen-swift`; `protoc-gen-connect-swift` | built from their Git tags in `swift:6.4.3` with a static Swift runtime, run on the host; pinned in `swift_tools` | 2024 for messages; **2023 view** for the Connect stubs |
| Dart | `protoc-gen-dart` (`protoc_plugin`), `protoc-gen-connect-dart` (`connectrpc`) | compiled with `dart compile exe` in `dart:3.14.3`, run on the host; pinned in `dart_tools` | 2024 |

The **2023 view** is the same files with the edition line rewritten to `edition = "2023";` in the temporary directory. `connectrpc/swift` v1.2.3 rejects Edition 2024; its stubs name only messages and methods, and `apple/swift` produces byte-identical messages from either edition. When a release accepts Edition 2024, point the second call in `generate_swift` at `$protos`.

Kotlin, Swift, and Dart plugins are fetched or built once (about a minute) into `~/.cache/emailauthn-clients/plugins-<language>-<versions>-<image tag>/bin`; a new version set or image is a new directory. No remote plugin is used.

`third_party/googleapis/google/rpc/status.proto` and `error_details.proto` are `buf.build/googleapis/googleapis` at commit `8ac61b9e502343289c8c42b17aa5b245` (2026-10-15), unchanged, Apache-2.0 headers included, so generation reaches no registry and needs no Buf login. To move them, re-export at a newer commit and regenerate: `buf export buf.build/googleapis/googleapis:<commit> --path google/rpc/error_details.proto --path google/rpc/status.proto -o clients/third_party/googleapis`, then name the commit here.

To move a version: Python's in `clients/buf/python.gen.yaml`, Rust's in `generate_rust`, Kotlin's, Swift's, and Dart's in `kotlin_tools`, `swift_tools`, `dart_tools` (a download also needs its new sha256), Go's in the root `go.mod`, TypeScript's in `frontend/package.json`; the images in `jvm_image` and `dart_image` (`common.sh`) and `swift_image` (Swift's also in `swift-linux-check/check.sh`, Kotlin's also in the check below); runtimes in each `clients/<language>/` manifest; the Gradle wrapper with `./gradlew wrapper --gradle-version <v> --gradle-distribution-sha256-sum <sha>` in the SDK repository, its `gradle/wrapper/` copied back. Generated code must not be newer than its runtime.

## Checks

Run in the SDK repository. Each suite also runs a round trip against a real server when `EMAILAUTHN_API_KEY` (the secret key of a project kept for testing: the round trip creates users) and `EMAILAUTHN_BASE_URL` (the instance's API base URL) are set; `EMAILAUTHN_ISSUER` and `EMAILAUTHN_PUBLISHABLE_KEY` complete it. In Docker, pass them with `-e`.

```sh
# Go
go vet ./... && go test ./... && go test -tags integration ./...
# TypeScript
npm run typecheck && npm run format:check && npm test
# Python
uv run pytest && uv run ruff check && uv run ruff format --check
# Rust
cargo fmt --check && cargo clippy --all-targets -- -D warnings && cargo test && cargo run --example roundtrip
# Kotlin
docker run --rm --user "$(id -u):$(id -g)" --network host -e HOME=/cache/home -e GRADLE_USER_HOME=/cache/gradle-home \
  -v ~/.cache/emailauthn-clients/kotlin:/cache -v "$PWD:$PWD" -w "$PWD" gradle:9.9.4-jdk21 ./gradlew --no-daemon build
# Dart
docker run --rm --user "$(id -u):$(id -g)" --network host -e HOME=/cache -e PUB_CACHE=/cache/pub \
  -v ~/.cache/emailauthn-clients/dart:/cache -v "$PWD:/work" -w /work dart:stable \
  sh -c 'dart pub get && dart analyze && dart test && dart run example/roundtrip.dart'
# Swift
../emailauthn/clients/swift-linux-check/check.sh .
```

`--network host` lets a round trip reach a server on the host. Without one, leave it out: Kotlin's and Dart's suites then run beside another's, since the key set's port is the container's own.

Go, Node, uv, and cargo are on the development machine; Kotlin, Swift, and Dart are not, hence Docker.

`swift-linux-check/` exists because connect-swift 1.2.3 does not compile on Linux (`no such module 'os.log'`), so neither does the Swift SDK. The script builds and tests the unmodified SDK in `swift:6.4.3` against a copy of connect-swift with `connect-swift-1.2.3-linux.patch` applied, after `swift package update`, so it tests the newest versions the manifest allows rather than its cache's old resolution. It then tests `ReadmeChecks/` the same way. The patch is for verification only and ships nowhere.

## Publish

```sh
just publish-sdk go --dry-run    # everything short of the registry
just publish-sdk go
```

`publish.sh` publishes one package: an SDK from its repository's checkout, `web` and `react` from this one. It refuses a checkout that is dirty or whose commit is not on `origin/main`, a GitHub repository that is not public, and a version that is already published, then runs the package's own tests. The version is the manifest's; Go and Swift have none, so theirs is the one their README installs. Publish `web` before `react`, whose peer it is.

| Package | Registry | How | Needs |
| --- | --- | --- | --- |
| `go`, `swift` | their Git repositories | an annotated tag, `v<version>` for Go and `<version>` for Swift, pushed to `origin` | push access |
| `typescript`, `web`, `react` | npm | `npm pack`, then `npm publish` of that tarball | `NPM_TOKEN` |
| `python` | PyPI | `uv build`, `twine check`, `uv publish` | `UV_PUBLISH_TOKEN` |
| `rust` | crates.io | `cargo publish`, verified first without the token | `CARGO_REGISTRY_TOKEN` |
| `dart` | pub.dev | `dart pub publish` in the `dart` image | a `dart pub login` in `~/.config/dart` |
| `kotlin` | Maven Central | a signed bundle built in the `gradle` image, checked, and uploaded to the [Central Portal](https://central.sonatype.org/publish/publish-portal-api/); a person presses Publish there | `MAVEN_CENTRAL_USERNAME`, `MAVEN_CENTRAL_PASSWORD`, and the signing key: `MAVEN_SIGNING_KEY_FILE`, ASCII-armored, and `MAVEN_SIGNING_KEY_PASSPHRASE` |

The tokens are in the git-ignored `.env` at the main checkout's root; the signing key's two variables may come from the environment instead. Each reaches only the process that needs it, through its environment or standard input, never a command line. Maven Central accepts a signature only once the signing key's public half is on a public keyserver.

`--dry-run` reads no token. It reports what would be refused and goes on, and for Kotlin signs with a key made for the run.

## CI

`<language>/.github/workflows/ci.yml` is copied with the rest, so each SDK repository runs the checks above on GitHub Actions, natively on the runner, on a push or pull request to `main` and by hand.

| Language | Runner | Legs |
| --- | --- | --- |
| Go | Ubuntu | `go.mod`'s version (with `GOTOOLCHAIN=local`) and `stable` |
| TypeScript | Ubuntu | Node 22 (`engines`) and `lts/*`; on `lts/*`, `npm pack --dry-run` builds the package |
| Python | Ubuntu | 3.11, 3.12, 3.13, 3.14 through uv |
| Rust | Ubuntu | `rust-version` and stable, both `--locked`; fmt and clippy on stable only |
| Kotlin | Ubuntu | Temurin 17, the oldest JDK Gradle 9 runs on, and 25; `setup-gradle` with its MIT `basic` cache, not the proprietary default |
| Dart | Ubuntu | 3.11, `pubspec.yaml`'s floor, which `test` 1.34 needs, and stable; the round trip on stable |
| Swift | `macos-latest` | `swift build`, `swift test`, `swift test --package-path ReadmeChecks`, and an unsigned iOS build (`xcodebuild -destination generic/platform=iOS`). No Linux leg: the patch above is not in the SDK repository. macOS minutes bill at 10x on a private repository |

The live round trip runs on one leg, the newest, and only when the repository secret `EMAILAUTHN_API_KEY` and the repository variable `EMAILAUTHN_BASE_URL` are set; the secret `EMAILAUTHN_PUBLISHABLE_KEY` and the variable `EMAILAUTHN_ISSUER` complete it. Each is exported only when non-empty: Swift, Kotlin, and Rust treat an empty variable as set. The other steps run with none of them, so the suites skip their live tests.

Edit a workflow here, then `actionlint clients/*/.github/workflows/ci.yml` (`go install github.com/rhysd/actionlint/cmd/actionlint@latest`); actions are pinned to their release's commit SHA, the tag in a trailing comment.

## Test vectors

Every SDK holds one file, `vectors.json` (`go/testdata/`, `typescript/test/`, `python/tests/`, `kotlin/src/test/resources/`, `swift/ReadmeChecks/Tests/ReadmeChecksTests/`, `dart/test/`, `rust/tests/`), written by `clients/vectors/generate.sh`, which runs `clients/vectors/sdk_vectors_test.go` inside `internal/signing` through `go test -overlay`, without adding a file to `internal/signing`. The keys are new on every run and only the public half is kept.

- `jwks` (RS256, ES256, EdDSA keys) and `rotatedJwks` (plus a second RS256 key); `project` is the tokens' `aud`, `client` an OpenID Connect client's ID, `groups` the IDs in `customClaims`.
- `tokens`, issued by `https://auth.example.com/api/projects/{project}` and expiring 15 minutes after they are issued, for verifier tests that set the clock (`now`) and the transport: accepted `rs256`, `es256`, `eddsa`, `customClaims`, `arrayAudience` (`aud` `[project, client]`), `applicationAtJwt` (`typ` `application/at+jwt`); refused `expired`, `noExpiry`, `wrongIssuer`, `wrongAudience`, `wrongArrayAudience`, `forgedSignature`, `hs256` (signed with the RSA JWK's text as the secret), `rotatedKey` (until the key set is refetched), `unknownKey`, `wrongType` (an access token's claims with `typ` `JWT`), `noType`, `idToken` (an ID token: `typ` `JWT`, `aud` the client).
- `local.tokens`: the same tokens issued by `local.issuer`, `http://127.0.0.1:18473/api/projects/{project}`, expiring in 2100, for code that reads the real clock and fetches `{issuer}/.well-known/jwks.json` itself: the README code, and the verifier tests that serve the key set. A suite serving it on that port excludes any other on one machine.
- `names`: a project, user, and session ID, the `userName` and `sessionName` built from them, and `invalidUserNames` and `invalidSessionNames`, each checked against the server's `resource.Parse` by the generator.
- `webhook`: a `session.created` event signed with `secret` at `timestamp`, and the same body signed with another secret.

## Known gaps

- **Swift is Apple-only and was never built on an Apple platform.** It compiles and passes its tests on Linux only against the patched connect-swift above.
- **Kotlin and Dart ran only on the JVM and the Dart VM**: no Android or Flutter build has been tried. The Dart web transport ran under Node's `fetch`, not in a browser.
- **connect-go v2.** The Go SDK uses `connectrpc.com/connect/v2`, as the backend does. A caller who branches on codes imports that module, not v1.
- **Python 3.11+.** `connectrpc` 0.14 and `protobuf-py` 0.7 require 3.11; both are 0.x and pinned with `~=`.
- **Server code is generated too.** The Go and Rust Connect plugins have no client-only mode, so handler interfaces are exported from those SDKs.
- **Explicit presence.** Edition 2024 gives every scalar field presence, so Go builders take pointers and Rust fields are `Option`s. Changing that in `proto/` changes every SDK's generated API.
- **An SDK is older than the server it talks to.** A reason or event type added later reads as `UNSPECIFIED`, and webhook bodies are parsed ignoring unknown fields and enum values. Keep that true in every helper and README snippet.
- **A binary lives here**: `kotlin/gradle/wrapper/gradle-wrapper.jar`, the Gradle 9.9.4 wrapper.
