#!/usr/bin/env bash
# Runs selfhost/compose.yaml against the image DEPLOY_E2E_IMAGE twice, each from
# an empty directory and checked from outside (healthy, ready, the dashboard
# served, `check` passing): local mode with no .env; then with a
# .env filled in from selfhost/.env.example the way the docs say, still in local
# mode so nothing is sent. Both run and are reported; either failing fails.
set -euo pipefail
cd "$(dirname "$0")/../.."

image="${DEPLOY_E2E_IMAGE:-micahparks/emailauthn:deploy-e2e}"
port="${DEPLOY_E2E_PORT:-18480}"
project=emailauthn-deploy-e2e
work=""
compose() {
	docker compose -p "$project" --project-directory "$work" "$@"
}
down() {
	if [ -n "$work" ]; then
		compose down -v --remove-orphans >/dev/null 2>&1 || true
		rm -rf "$work"
		work=""
	fi
}
trap down EXIT
failed=()
fail() {
	echo "deploy-e2e-compose: $phase: $*" >&2
	compose ps -a >&2 || true
	compose logs --no-color --tail 40 emailauthn >&2 || true
	failed+=("$phase")
	return 1
}

start() {
	work="$(mktemp -d)"
	cp selfhost/compose.yaml "$work/"
	cat >"$work/compose.override.yaml" <<YAML
services:
  emailauthn:
    image: "$image"
    pull_policy: never
    ports: !override
      - "127.0.0.1:$port:8080"
YAML
}

check() {
	local url="$1"
	echo "== $phase: up on 127.0.0.1:$port"
	compose up -d --wait --wait-timeout 120 >/dev/null 2>&1 || {
		fail "the stack did not become healthy"
		return
	}
	local base="http://127.0.0.1:$port"
	[ "$(curl -fsS "$base/api/readyz")" = "ready" ] || {
		fail "/api/readyz is not ready"
		return
	}
	grep -q '^ok ' <<<"$(curl -fsS "$base/api/healthz")" || {
		fail "/api/healthz is not ok"
		return
	}
	grep -qi '<!doctype html>' <<<"$(curl -fsS "$base/")" || {
		fail "/ does not serve the dashboard"
		return
	}
	grep -q '"msg":"server listening".*"url":"'"$url"'"' <<<"$(compose logs --no-color emailauthn)" || {
		fail "the log has no server listening line with the public URL $url"
		return
	}
	[ "$(docker inspect -f '{{.RestartCount}}' "$(compose ps -q emailauthn)")" = "0" ] || {
		fail "the server restarted"
		return
	}
	timeout 60 docker compose -p "$project" --project-directory "$work" run --rm --no-deps emailauthn check >/dev/null || {
		fail "emailauthn check did not pass"
		return
	}
	echo "== $phase: passed"
}

phase="local mode, no .env"
start
check "http://localhost:8080" || true
down

phase=".env from .env.example"
start
sed -e "s|^EMAILAUTHN_MODE=$|EMAILAUTHN_MODE=local|" \
	-e "s|^EMAILAUTHN_PUBLIC_URL=.*|EMAILAUTHN_PUBLIC_URL=http://localhost:$port|" \
	-e "s|^EMAILAUTHN_ADMINS=.*|EMAILAUTHN_ADMINS=admin@example.com|" \
	-e "s|^EMAILAUTHN_ENCRYPTION_KEYS=.*|EMAILAUTHN_ENCRYPTION_KEYS=$(head -c 32 /dev/urandom | base64)|" \
	-e "s|^POSTGRES_PASSWORD=.*|POSTGRES_PASSWORD=$(head -c 24 /dev/urandom | od -An -tx1 | tr -d ' \n')|" \
	-e "s|^EMAILAUTHN_LICENSE_FREE=.*|EMAILAUTHN_LICENSE_FREE=community|" \
	-e "s|^EMAILAUTHN_SYSTEM_EMAIL_|#&|" \
	selfhost/.env.example >"$work/.env"
missing=""
for line in "EMAILAUTHN_MODE=local" "EMAILAUTHN_PUBLIC_URL=http://localhost:$port" "EMAILAUTHN_ADMINS=admin@example.com" \
	"EMAILAUTHN_LICENSE_FREE=community"; do
	grep -qxF "$line" "$work/.env" || missing+=" ${line%%=*}"
done
if [ -n "$missing" ]; then
	fail ".env.example no longer has the lines the docs fill in for$missing" || true
else
	check "http://localhost:$port" || true
fi
down

if [ "${#failed[@]}" -gt 0 ]; then
	echo "deploy-e2e-compose: failed: ${failed[*]}" >&2
	exit 1
fi
echo "deploy-e2e-compose: passed"
