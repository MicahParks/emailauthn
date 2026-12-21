# EmailAuthn, the app: local dev tasks (tmux sessions, logs under .dev/).

backend_session  := "emailauthn-backend"
frontend_session := "emailauthn-frontend"
site := "https://emailauthn.com/api"
log_dir          := justfile_directory() / ".dev"

# The version the image, the binaries, and the chart carry, from its one source.
version := trim(read("VERSION"))
image_repository := "micahparks/emailauthn"
chart_registry := "registry-1.docker.io/micahparks"
helm_push_flags := ""
build_args := '--secret "id=npmrc,src=$HOME/.npmrc" --build-arg "VERSION=' + version + '" --build-arg "COMMIT=$(git rev-parse --short HEAD)" --build-arg "RELEASED=$(git log -1 --format=%cI)"'

# List available recipes.
default:
    @just --list

# Install every npm project: the frontend, the emails, and the UI SDK's two packages.
install:
    cd frontend && npm ci
    cd emails && npm ci
    cd clients/web && npm ci
    cd clients/react && npm ci

# Start Postgres, the backend, and the frontend.
dev: db backend frontend status

# Build the SPA into internal/web/dist, which the binary embeds, and restart the backend, which then serves it on :8083.
build:
    cd frontend && npm run build
    find internal/web/dist -mindepth 1 ! -name .gitkeep -delete
    cp -r frontend/build/client/. internal/web/dist/
    @just restart-backend

# Start Postgres in Docker on :5436; the backend loads the schema into an empty database itself.
db:
    @docker compose up -d --wait postgres

# Stop Postgres; the data volume stays.
stop-db:
    @docker compose stop postgres

# Drop the Postgres volume and start empty.
reset-db:
    @docker compose down -v postgres
    @just db

# Open psql on the dev database; arguments pass through, such as `just psql -c "SELECT 1"`.
[positional-arguments]
psql *ARGS:
    @docker compose exec {{ if ARGS == "" { "" } else { "-T" } }} postgres psql -U postgres emailauthn "$@"

# Raise the dev database's system project's hourly limits to 10000, the most the API allows a project, so the suites that sign in to the dashboard never reach them; nothing in the product changes the system project's.
lift-system-limits:
    @just psql -q -v ON_ERROR_STOP=1 -c "UPDATE abuse_rules SET challenges_per_email_per_hour = 10000, challenges_per_ip_per_hour = 10000, failed_sign_ins_per_ip_per_hour = 10000, updated_at = NOW() FROM project WHERE project.id = abuse_rules.project_id AND project.system AND (challenges_per_email_per_hour, challenges_per_ip_per_hour, failed_sign_ins_per_ip_per_hour) <> (10000, 10000, 10000)"

# Start the Go backend in a tmux session on :8083 with the settings in dev.env, then .env's EMAILAUTHN_ lines if there is one (no-op if running).
backend:
    @mkdir -p "{{log_dir}}"
    @if tmux has-session -t {{backend_session}} 2>/dev/null; then \
        echo "{{backend_session}} already running — use 'just restart-backend'"; \
    else \
        tmux new-session -d -s {{backend_session}} -c "{{justfile_directory()}}" \
            "bash -c 'set -a; . ./dev.env; if [ -f .env ]; then . <(grep ^EMAILAUTHN_ .env); fi; set +a; go run ./cmd/emailauthn 2>&1 | tee -i \"{{log_dir}}/backend.log\"'"; \
        echo "started {{backend_session}} (backend on :8083)"; \
    fi

# Start the Vite frontend in a tmux session on :5176 (no-op if running).
frontend:
    @mkdir -p "{{log_dir}}"
    @if tmux has-session -t {{frontend_session}} 2>/dev/null; then \
        echo "{{frontend_session}} already running — use 'just restart-frontend'"; \
    else \
        tmux new-session -d -s {{frontend_session}} -c "{{justfile_directory()}}/frontend" \
            "npm run dev 2>&1 | tee '{{log_dir}}/frontend.log'"; \
        echo "started {{frontend_session}} (frontend on :5176)"; \
    fi

# Stop the backend session.
stop-backend:
    @tmux kill-session -t {{backend_session}} 2>/dev/null || true

# Stop the frontend session.
stop-frontend:
    @tmux kill-session -t {{frontend_session}} 2>/dev/null || true

# Stop the backend and the frontend.
stop: stop-backend stop-frontend

# Restart the backend; Go does not hot-reload. Waits for :8083 to free.
restart-backend: stop-backend
    @for i in $(seq 1 60); do ss -ltn 2>/dev/null | grep -q ':8083 ' || break; sleep 0.5; done
    @just backend

# Restart the frontend.
restart-frontend: stop-frontend frontend

# Restart both.
restart: restart-backend restart-frontend

# Show the last 100 lines of the backend log.
logs-backend:
    @tail -n 100 "{{log_dir}}/backend.log" 2>/dev/null || echo "no backend log yet (just backend)"

# Show the last 100 lines of the frontend log.
logs-frontend:
    @tail -n 100 "{{log_dir}}/frontend.log" 2>/dev/null || echo "no frontend log yet (just frontend)"

# Show which sessions are running.
status:
    @tmux ls 2>/dev/null | grep '^emailauthn-' || echo "no emailauthn sessions running"

# Lint proto/ and prove it against the released tag.
check-proto:
    @proto/check.sh

# Prove the released schema plus the migrations is schema.sql; silent before the first release and when the schema is unchanged.
check-schema: db
    @bash check-schema.sh

# Regenerate everything generated: Protobuf (Go, TypeScript), sqlc, email templates, the docs' reference, the skill's references, the docs the server embeds.
gen: check-proto
    rm -rf gen/emailauthn gen/sqlc && buf generate && sqlc generate
    go run ./cmd/catalog docs/variables.json
    @if [ -d frontend/node_modules ]; then cd frontend && npm run buf:generate; fi
    @if [ -d emails/node_modules ]; then cd emails && npm run build; fi
    @if [ -d frontend/node_modules ]; then cd frontend && npm run gen:docs; fi

# Regenerate the SDK repositories beside this one from proto/emailauthn/v1.
gen-clients *LANGUAGES:
    clients/generate.sh {{LANGUAGES}}

# Rebuild the email templates into internal/emailtmpl/templates.
emails:
    cd emails && npm run build

# Build, vet, and unit-test both sides and the UI SDK.
test: test-backend test-frontend test-evals test-ui-sdk

# Build, vet, and unit-test the backend.
test-backend:
    go build ./... && go vet ./... && go test ./...

# Vet and unit-test the agent skill's eval harness.
test-evals:
    cd skills/evals && go vet ./... && go test ./...

# Typecheck, format-check, and unit-test the frontend; skipped without its node_modules.
test-frontend:
    @if [ -d frontend/node_modules ]; then cd frontend && npm run typecheck && npm run format:check && npm test; fi

# Typecheck, format-check, and unit-test the UI SDK: clients/web, then clients/react against its build; skipped without their node_modules.
test-ui-sdk:
    @if [ -d clients/web/node_modules ]; then cd clients/web && npm run typecheck && npm run format:check && npm test && npm run build; fi
    @if [ -d clients/react/node_modules ]; then cd clients/react && npm run typecheck && npm run format:check && npm test; fi

# Run the UI SDK's Playwright tests: each package's playground in turn on :5196, the API answered by a fake instance.
test-ui-sdk-e2e:
    cd clients/web && npm run build && npm run test:e2e
    cd clients/react && npm run test:e2e

# Screenshot every state of the UI SDK's elements, in both color schemes, into DIR.
ui-sdk-shots DIR:
    cd clients/web && SHOTS_DIR="{{DIR}}" npm run shots

# Run the Postgres-backed tests (needs `just db`).
test-integration: check-schema
    go vet -tags integration ./... && go test -count=1 -tags integration ./...

# Run the email tests against Mailpit, smtp4dev, Toxiproxy, moto, and LocalStack, the breached-password check against a range stub, and the social provider tests against mock-oauth2-server, in Docker, then stop them.
test-containers:
    #!/usr/bin/env bash
    set -euo pipefail
    certs=.dev/containers
    if [ ! -f "$certs/cert.pem" ]; then
        mkdir -p "$certs"
        openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 3650 -subj /CN=localhost -addext subjectAltName=DNS:localhost -keyout "$certs/key.pem" -out "$certs/cert.pem" 2>/dev/null
        chmod 644 "$certs/key.pem" "$certs/cert.pem"
    fi
    trap 'docker compose -f compose.containers.yaml down -v >/dev/null 2>&1' EXIT
    docker compose -f compose.containers.yaml up -d --wait
    for url in http://127.0.0.1:3828/api/messages http://127.0.0.1:3500/moto-api/data.json http://127.0.0.1:3474/version http://127.0.0.1:3613/healthz http://127.0.0.1:3620/verified/.well-known/openid-configuration; do
        for i in $(seq 1 120); do curl -sf -o /dev/null "$url" && break; sleep 0.5; done
    done
    go vet -tags containers ./internal/mail/ ./internal/delivery/ ./internal/credential/password/ ./internal/upstream/
    go test -count=1 -tags containers ./internal/mail/ ./internal/delivery/ ./internal/credential/password/ ./internal/upstream/

# Run the Playwright tests against the dev stack on :5176 and the build the backend serves on :8083.
test-e2e: dev build
    @for i in $(seq 1 120); do curl -sf -o /dev/null http://localhost:8083/api/healthz && break; sleep 0.5; done
    cd frontend && npm run test:e2e

# Run the setup UI's Playwright tests on 127.0.0.1:3650: a build of the SPA served by a setup server that needs no database and trusts a test license key.
test-e2e-setup:
    cd frontend && npm run build && npm run test:e2e:setup

# Capture the public docs' screenshots from the dev stack on :5176 into docs/, beside their pages, in both color schemes; ARGS filters the shot files.
docs-shots *ARGS: dev
    @for i in $(seq 1 120); do curl -sf -o /dev/null http://localhost:5176/api/healthz && break; sleep 0.5; done
    cd frontend && npx playwright test --config playwright.shots.config.ts {{ARGS}}

# Screenshot every step of the setup UI at 1280, 768, and 375 px, in both color schemes, into DIR.
setup-shots DIR:
    cd frontend && npm run build && SHOTS_DIR="{{DIR}}" npm run test:e2e:setup

# Every suite: Go unit, Go integration, the email containers, Vitest, Playwright, the setup UI's Playwright, the UI SDK's Playwright.
test-all: test test-integration test-containers test-e2e test-e2e-setup test-ui-sdk-e2e

# Run the agent skill's evals: headless Claude Code adds sign-in to each sample app, then the grader checks the result. Spends tokens.
eval-skill *ARGS:
    cd skills/evals && go run . {{ARGS}}

# Lint and find dead code: lint-public; lint-version; golangci-lint and deadcode on the backend; knip, jscpd, Redocly, and the docs check on the frontend; knip and jscpd on the UI SDK; the deployment files.
lint: lint-public lint-version lint-backend lint-frontend lint-evals lint-ui-sdk deploy-lint

# Fail on what a public repository must not hold: a path or file of the maintainer's private notes, a work item. The three files named install the agent skill under that path.
lint-public:
    @! git grep -nIE "[.]claude/|C[L]AUDE(\.local)?\.md|a[i]work|\bthe [o]perator(, [0-9]{4}|'s )|(^|[( ])(emailauthn(\.com)?:)?[WDUI][0-9]{1,3}([),.:;]| |$)" -- . ':!go.sum' ':!*package-lock.json' ':!gen/' ':!frontend/app/gen/' ':!docs/build-with-ai.mdx' ':!internal/mcpserver/docs/build-with-ai.md' ':!skills/evals/agent.go'

# Fail when the Helm chart, its docs, the Linux binaries' docs, or the README name another version than VERSION.
lint-version:
    #!/usr/bin/env bash
    set -euo pipefail
    named="$(sed -nE 's/^(version|appVersion): "?([^"]+)"?$/Chart.yaml \2/p' selfhost/helm/emailauthn/Chart.yaml; grep -oE -- '--version [^ ]+' docs/deploy/helm.mdx | sed 's/--version/docs\/deploy\/helm.mdx/'; grep -oE 'emailauthn:[0-9][^`]*' README.md | sed 's/emailauthn:/README.md /'; grep -oE 'releases/download/v[^/]+' docs/deploy/linux.mdx | sed 's/releases\/download\/v/docs\/deploy\/linux.mdx /')"
    test "$(wc -l <<<"$named")" -ge 7
    ! grep -vxE '.* {{replace(version, ".", "[.]")}}' <<<"$named" || { echo "lint-version: VERSION is {{version}}" >&2; exit 1; }

# golangci-lint, then deadcode, which exits 0 on findings, so any output fails.
lint-backend:
    golangci-lint run --build-tags integration,containers ./...
    dead="$(deadcode -test -tags integration,containers ./...)" && test -z "$dead" || { echo "$dead"; exit 1; }

# knip, jscpd, Redocly on the OpenAPI document, and the docs check; skipped without node_modules.
lint-frontend:
    @if [ -d frontend/node_modules ]; then cd frontend && npm run lint; fi

# knip and jscpd on the UI SDK's two packages; clients/react is read against clients/web's build; skipped without their node_modules.
lint-ui-sdk:
    @if [ -d clients/web/node_modules ]; then cd clients/web && npm run lint && npm run build; fi
    @if [ -d clients/react/node_modules ]; then cd clients/react && npm run lint; fi

# golangci-lint and deadcode on the agent skill's eval harness.
lint-evals:
    cd skills/evals && golangci-lint run ./...
    cd skills/evals && dead="$(deadcode -test ./...)" && test -z "$dead" || { echo "$dead"; exit 1; }

# Format Go and the frontend.
fmt:
    gofmt -w cmd internal embed.go
    @if [ -d frontend/node_modules ]; then cd frontend && npm run format; fi
    @if [ -d clients/web/node_modules ]; then cd clients/web && npm run format; fi
    @if [ -d clients/react/node_modules ]; then cd clients/react && npm run format; fi

# Copy the store's revoked license IDs into internal/license/revoked.txt, refusing a list with a line that is not a UUIDv7 or without an ID the file already holds.
sync-revoked:
    @internal/license/revoked.sh sync "{{site}}"

# Refuse to publish a build whose revoked license IDs are not exactly the store's, or when the store does not answer; PUBLISH_WITHOUT_STORE=1 allows the latter, for a release before the store is deployed.
[private]
check-revoked:
    @internal/license/revoked.sh check "{{site}}"

# Build the image locally for linux/amd64 and linux/arm64.
image:
    docker buildx build --pull --platform linux/amd64,linux/arm64 --load {{build_args}} --tag micahparks/emailauthn .

# Refuse to publish from a dirty tree, from a commit that is not on origin/main, or over a version the registry holds.
[private]
publishable ref:
    #!/usr/bin/env bash
    set -euo pipefail
    refuse() { echo "publish: $*" >&2; exit 1; }
    test -z "$(git status --porcelain)" || refuse "the tree has uncommitted changes"
    git fetch --quiet origin main
    git merge-base --is-ancestor HEAD origin/main || refuse "this commit is not on origin/main"
    if answer="$(docker buildx imagetools inspect "{{ref}}" 2>&1)"; then refuse "{{ref}} is already published"; fi
    grep -qE 'not found|repository does not exist|insufficient_scope' <<<"$answer" || refuse "the registry did not say whether {{ref}} exists: $answer"

# Build the image for linux/amd64 and linux/arm64 and push it, tagged with the version and, until a stable release exists or when this is one, latest.
publish-image: (publishable image_repository + ":" + version) check-revoked
    #!/usr/bin/env bash
    set -euo pipefail
    tags=(--tag "{{image_repository}}:{{version}}")
    released="$(git ls-remote --tags origin 'v*')"
    if [[ "{{version}}" != *-* ]] || ! grep -qE '/v[0-9.]+$' <<<"$released"; then
        tags+=(--tag "{{image_repository}}:latest")
    fi
    docker buildx build --pull --platform linux/amd64,linux/arm64 --push {{build_args}} "${tags[@]}" .

# Package the Helm chart and push it as an OCI artifact, after the image it runs.
publish-chart: (publishable chart_registry + "/emailauthn-chart:" + version)
    #!/usr/bin/env bash
    set -euo pipefail
    work="$(mktemp -d)"
    trap 'rm -rf "$work"' EXIT
    helm package selfhost/helm/emailauthn --destination "$work"
    helm push {{helm_push_flags}} "$work/emailauthn-chart-{{version}}.tgz" "oci://{{chart_registry}}"

# Publish an SDK (go, typescript, python, kotlin, swift, dart, rust), web, or react at its manifest's version; --dry-run stops short of the registry.
publish-sdk language *flags:
    clients/publish.sh {{language}} {{flags}}

# Build the Linux binaries for amd64 and arm64, the SPA embedded, into dist/: a tarball each with the systemd files and the licenses, and SHA256SUMS.
binaries:
    #!/usr/bin/env bash
    set -euo pipefail
    rm -rf dist
    docker buildx build --pull --platform linux/amd64,linux/arm64 --target binary {{build_args}} --output type=local,dest=dist .
    cd dist
    for platform in linux_amd64 linux_arm64; do
        mkdir "emailauthn_$platform"
        mv "$platform/emailauthn" "emailauthn_$platform/"
        cp -r ../LICENSE.md ../LICENSES ../selfhost/systemd/emailauthn.service ../selfhost/systemd/emailauthn.env ../selfhost/systemd/credentials.conf "emailauthn_$platform/"
        tar --sort=name --owner=0 --group=0 --numeric-owner -czf "emailauthn_$platform.tar.gz" "emailauthn_$platform"
        rm -r "$platform" "emailauthn_$platform"
    done
    sha256sum emailauthn_*.tar.gz > SHA256SUMS

# Refuse a dirty tree, a commit that is not the version's pushed tag, and a version whose GitHub release exists.
releasable:
    #!/usr/bin/env bash
    set -euo pipefail
    refuse() { echo "publish: $*" >&2; exit 1; }
    test -z "$(git status --porcelain)" || refuse "the tree has uncommitted changes"
    tagged="$(git ls-remote origin 'refs/tags/v{{version}}^{}' | cut -f1)"
    test "$tagged" = "$(git rev-parse HEAD)" || refuse "this commit is not v{{version}} on origin"
    if answer="$(gh release view 'v{{version}}' 2>&1)"; then refuse "v{{version}} is already released"; fi
    grep -q 'release not found' <<<"$answer" || refuse "GitHub did not say whether v{{version}} is released: $answer"

# Build the Linux binaries and publish them as the version's GitHub release, on its tag.
publish-binaries: releasable binaries
    #!/usr/bin/env bash
    set -euo pipefail
    prerelease=()
    if [[ "{{version}}" == *-* ]]; then prerelease=(--prerelease); fi
    gh release create 'v{{version}}' --verify-tag "${prerelease[@]}" --title 'EmailAuthn {{version}}' --notes-file - \
        dist/emailauthn_linux_amd64.tar.gz dist/emailauthn_linux_arm64.tar.gz dist/SHA256SUMS <<'NOTES'
    The Linux binaries for amd64 and arm64, each with a systemd unit and its settings. [Linux with systemd](https://emailauthn.com/docs/deploy/linux) covers installing one, and [Deploy](https://emailauthn.com/docs/deploy) every other way to run EmailAuthn. The Docker image is [`micahparks/emailauthn:{{version}}`](https://hub.docker.com/r/micahparks/emailauthn).

    These builds are licensed under the [Hypoxia Builds License 1.0.0](https://github.com/MicahParks/emailauthn/blob/v{{version}}/LICENSES/LicenseRef-Hypoxia-Builds-1.0.0.md), on top of [the license you use](https://emailauthn.com/docs/self-hosting/licenses).
    NOTES

# Check every deployment file in selfhost/, and the files `emailauthn setup` builds for representative drafts, offline, each by its own tool or schema: Compose, Helm, Kustomize, Cloud Run, Render, Fly.io, systemd, Caddy, nginx, Traefik, and the variable names.
deploy-lint:
    selfhost/test/lint.sh

# Build the image for linux/amd64 alone as micahparks/emailauthn:deploy-e2e, the image the deploy e2e recipes run.
deploy-e2e-image:
    docker buildx build --platform linux/amd64 --load {{build_args}} --tag micahparks/emailauthn:deploy-e2e .

# Run selfhost/compose.yaml as the docs say, in local mode, on 127.0.0.1:18480, and check it from outside.
deploy-e2e-compose: deploy-e2e-image
    selfhost/test/e2e-compose.sh

# Install the Helm chart and the Kustomize local overlay into a kind cluster, then `helm test` and the same readiness check.
deploy-e2e-k8s: deploy-e2e-image
    selfhost/test/e2e-k8s.sh

# Run the OpenID Foundation conformance suite's OP plans (basic, config, and RP-initiated logout; CONFORMANCE_PLANS and CONFORMANCE_MODULES narrow or widen them) against a fresh local-mode instance behind TLS on https://localhost:3631, then stop it and the containers; results in .dev/conformance/.
conformance:
    #!/usr/bin/env bash
    set -euo pipefail
    dir=.dev/conformance
    compose=(docker compose -f internal/oidc/conformance/compose.yaml)
    mkdir -p "$dir/certs"
    if [ ! -f "$dir/certs/cert.pem" ]; then
        openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 3650 -subj /CN=localhost -addext subjectAltName=DNS:localhost,IP:127.0.0.1 -keyout "$dir/certs/key.pem" -out "$dir/certs/cert.pem" 2>/dev/null
        chmod 644 "$dir/certs/key.pem" "$dir/certs/cert.pem"
    fi
    instance=""
    cleanup() {
        if [ -n "$instance" ]; then kill "$instance" 2>/dev/null || true; wait "$instance" 2>/dev/null || true; fi
        "${compose[@]}" down -v >/dev/null 2>&1 || true
    }
    trap cleanup EXIT
    "${compose[@]}" down -v >/dev/null 2>&1 || true
    "${compose[@]}" up -d --wait
    go build -o "$dir/emailauthn" ./cmd/emailauthn
    env -i PATH="$PATH" \
        EMAILAUTHN_MODE=local \
        EMAILAUTHN_PUBLIC_URL=https://localhost:3631 \
        EMAILAUTHN_LISTEN=127.0.0.1:3633 \
        EMAILAUTHN_DATABASE_URL=postgres://postgres:password@127.0.0.1:3630/emailauthn \
        EMAILAUTHN_ENCRYPTION_KEYS=conformance:Y29uZm9ybWFuY2Uta2V5LWlzLW5vdC1hLXNlY3JldCE= \
        EMAILAUTHN_ADMINS=owner@example.com \
        EMAILAUTHN_LICENSE_FREE=community \
        EMAILAUTHN_LOG_FORMAT=json \
        "$dir/emailauthn" > "$dir/instance.log" 2>&1 &
    instance=$!
    for i in $(seq 1 120); do curl -sf -o /dev/null http://127.0.0.1:3633/api/healthz && break; sleep 0.5; done
    curl -sf -o /dev/null http://127.0.0.1:3633/api/healthz || { tail -n 20 "$dir/instance.log"; exit 1; }
    go test -count=1 -tags conformance -timeout 90m -v ./internal/oidc/conformance/

# Run real relying parties (Grafana, Gitea, oauth2-proxy, an openid-client app, an Auth.js app, a Spring Security app, an ASP.NET Core app) in Docker, one at a time, against a fresh local-mode instance on http://localhost:3660, each signed in and out over HTTP, then stop them; REALSOFTWARE_PRODUCTS narrows them; REALSOFTWARE_ALGORITHMS=RS256,ES256,EdDSA repeats the run on a project per signing algorithm (about seven minutes); results in .dev/realsoftware/.
oidc-rp:
    #!/usr/bin/env bash
    set -euo pipefail
    dir=.dev/realsoftware
    compose=(docker compose -f internal/oidc/realsoftware/compose.yaml --profile "*")
    mkdir -p "$dir"
    instance=""
    cleanup() {
        if [ -n "$instance" ]; then kill "$instance" 2>/dev/null || true; wait "$instance" 2>/dev/null || true; fi
        "${compose[@]}" down -v --remove-orphans >/dev/null 2>&1 || true
    }
    trap cleanup EXIT
    "${compose[@]}" down -v --remove-orphans >/dev/null 2>&1 || true
    "${compose[@]}" up -d --wait postgres
    go build -o "$dir/emailauthn" ./cmd/emailauthn
    env -i PATH="$PATH" \
        EMAILAUTHN_MODE=local \
        EMAILAUTHN_PUBLIC_URL=http://localhost:3660 \
        EMAILAUTHN_LISTEN=127.0.0.1:3660 \
        EMAILAUTHN_DATABASE_URL=postgres://postgres:password@127.0.0.1:3669/emailauthn \
        EMAILAUTHN_ENCRYPTION_KEYS=realsoftware:cmVhbHNvZnR3YXJlLWtleS1pcy1ub3QtYS1zZWNyZXQ= \
        EMAILAUTHN_ADMINS=owner@example.com \
        EMAILAUTHN_LICENSE_FREE=community \
        EMAILAUTHN_LOG_FORMAT=json \
        "$dir/emailauthn" > "$dir/instance.log" 2>&1 &
    instance=$!
    for i in $(seq 1 120); do curl -sf -o /dev/null http://127.0.0.1:3660/api/healthz && break; sleep 0.5; done
    curl -sf -o /dev/null http://127.0.0.1:3660/api/healthz || { tail -n 20 "$dir/instance.log"; exit 1; }
    go test -count=1 -tags realsoftware -timeout 60m -v ./internal/oidc/realsoftware/
