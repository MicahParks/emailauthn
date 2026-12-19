#!/usr/bin/env bash
# Offline checks of every deployment file in selfhost/, and of the files
# `emailauthn setup` builds for representative drafts, each by its own tool or
# schema. Schemas are fetched once into the cache; tools that are not on PATH
# run from their official images.
set -euo pipefail
cd "$(dirname "$0")/../.."

kubernetes_versions="1.30.0 1.37.0"
helm_unittest_image="helmunittest/helm-unittest:4.3.2-1.3.0"
caddy_image="caddy:2"
nginx_image="nginx:1"
traefik_image="traefik:v3"
taplo_image="tamasfe/taplo:0.10.0"
crds='https://raw.githubusercontent.com/datreeio/CRDs-catalog/main/{{.Group}}/{{.ResourceKind}}_{{.ResourceAPIVersion}}.json'

cache="${XDG_CACHE_HOME:-$HOME/.cache}/emailauthn-deploy"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir -p "$cache/kubeconform"

need() {
	command -v "$1" >/dev/null || {
		echo "deploy-lint: $1 is not on PATH; $2" >&2
		exit 1
	}
}
need docker "install Docker"
need jq "install jq"
need openssl "install OpenSSL"
need systemd-analyze "install systemd"
need helm "go install helm.sh/helm/v4/cmd/helm@latest"
need kubeconform "go install github.com/yannh/kubeconform/cmd/kubeconform@latest"
need kustomize "go install sigs.k8s.io/kustomize/kustomize/v5@latest"
need jv "go install github.com/santhosh-tekuri/jsonschema/cmd/jv@latest"

fetch() {
	[ -s "$cache/$1" ] || curl -fsSL -o "$cache/$1" "$2"
}
fetch render.yaml.json https://render.com/schema/render.yaml.json
fetch fly.json https://www.schemastore.org/fly.json
fetch cloud-run-v1.json https://www.schemastore.org/cloud-run-v1.json

step() {
	printf '\n== %s\n' "$*"
}

kubernetes() {
	for version in $kubernetes_versions; do
		kubeconform -strict -summary -cache "$cache/kubeconform" -kubernetes-version "$version" \
			-schema-location default -schema-location "$crds" "$@"
	done
}

unit() {
	local root="$work/root-$1"
	mkdir -p "$root/usr/local/bin" "$root/usr/lib/systemd" "$root/etc/systemd/system/emailauthn.service.d"
	cp -r /usr/lib/systemd/system "$root/usr/lib/systemd/"
	cp "$2" "$root/etc/systemd/system/emailauthn.service"
	[ ! -f "${3:-}" ] || cp "$3" "$root/etc/systemd/system/emailauthn.service.d/credentials.conf"
	printf '#!/bin/sh\n' >"$root/usr/local/bin/emailauthn"
	chmod +x "$root/usr/local/bin/emailauthn"
	if ! systemd-analyze verify --man=no --root="$root" emailauthn.service >"$work/verify.log" 2>&1; then
		cat "$work/verify.log" >&2
		exit 1
	fi
	grep -i emailauthn "$work/verify.log" >&2 && exit 1
	systemd-analyze security --offline=true --threshold=20 --root="$root" emailauthn.service | tail -n 1
}

caddyfile() {
	if ! docker run --rm -v "$1:/etc/caddy/Caddyfile:ro" "$caddy_image" \
		caddy validate --adapter caddyfile --config /etc/caddy/Caddyfile >"$work/caddy.log" 2>&1; then
		cat "$work/caddy.log" >&2
		exit 1
	fi
	echo "Caddyfile: valid"
}

cloud_run() {
	kubeconform -strict -summary -cache "$cache/kubeconform" -schema-location "$crds" "$1"
	jv "$cache/cloud-run-v1.json" "$1" | tail -n 1
}

fly_toml() {
	if ! docker run --rm -v "$1:/work:ro" -v "$cache:/schemas:ro" -w /work "$taplo_image" \
		lint --no-auto-config --schema file:///schemas/fly.json fly.toml >"$work/taplo.log" 2>&1; then
		grep -v ' INFO ' "$work/taplo.log" >&2
		exit 1
	fi
	echo "valid"
}

step "Docker Compose: compose.yaml, .env.example, the Traefik and Caddy overlays"
cp selfhost/compose.yaml selfhost/proxy/compose.traefik.yaml selfhost/proxy/compose.caddy.yaml "$work/"
cp selfhost/.env.example "$work/.env"
printf 'POSTGRES_PASSWORD=lint\nACME_EMAIL=lint@example.com\nPUBLIC_HOST=auth.example.com\n' >>"$work/.env"
docker compose --project-directory "$work" -f "$work/compose.yaml" config -q
docker compose --project-directory "$work" -f "$work/compose.yaml" -f "$work/compose.traefik.yaml" config -q
docker compose --project-directory "$work" -f "$work/compose.yaml" -f "$work/compose.caddy.yaml" config -q
echo "valid"

step "Docker Compose: the database's password unset is the default, and set and empty is refused"
quickstart="$work/quickstart"
mkdir "$quickstart"
cp selfhost/compose.yaml "$quickstart/"
passwords() {
	env -u POSTGRES_PASSWORD docker compose --project-directory "$quickstart" config --format json |
		jq -r '.services.postgres.environment.POSTGRES_PASSWORD, (.services.emailauthn.environment.EMAILAUTHN_DATABASE_URL | capture(":(?<p>[^:@]*)@").p)' | sort -u
}
[ "$(passwords)" = emailauthn ]
printf 'POSTGRES_PASSWORD=lint\n' >"$quickstart/.env"
[ "$(passwords)" = lint ]
cp selfhost/.env.example "$quickstart/.env"
if passwords >/dev/null 2>"$work/empty.log" || ! grep -q 'POSTGRES_PASSWORD is missing a value: it is set and empty' "$work/empty.log"; then
	cat "$work/empty.log" >&2
	echo "deploy-lint: compose.yaml takes the empty POSTGRES_PASSWORD of .env.example" >&2
	exit 1
fi
echo "valid"

step "Traefik: the overlay's flags start Traefik"
mapfile -t flags < <(docker compose --project-directory "$work" -f "$work/compose.yaml" -f "$work/compose.traefik.yaml" config --format json |
	jq -r '.services.traefik.command[]' | sed 's/^--providers.docker=true$/--providers.docker=false/')
traefik="$(docker run -d "$traefik_image" "${flags[@]}")"
sleep 3
if [ "$(docker inspect -f '{{.State.Running}}' "$traefik")" != "true" ]; then
	docker logs "$traefik" >&2
	docker rm -f "$traefik" >/dev/null
	echo "deploy-lint: Traefik exited on the overlay's flags" >&2
	exit 1
fi
docker rm -f "$traefik" >/dev/null
echo "running"

step "Caddy: Caddyfile"
caddyfile "$PWD/selfhost/proxy/Caddyfile"

step "nginx: nginx.conf"
mkdir -p "$work/letsencrypt/live/auth.example.com"
openssl req -x509 -newkey rsa:2048 -nodes -subj /CN=auth.example.com -days 1 \
	-keyout "$work/letsencrypt/live/auth.example.com/privkey.pem" \
	-out "$work/letsencrypt/live/auth.example.com/fullchain.pem" 2>/dev/null
chmod -R a+rX "$work/letsencrypt"
docker run --rm -v "$PWD/selfhost/proxy/nginx.conf:/etc/nginx/conf.d/default.conf:ro" \
	-v "$work/letsencrypt:/etc/letsencrypt:ro" "$nginx_image" nginx -t 2>&1 | tail -n 1

step "Helm: lint, values schema, unit tests, and each CI render and the docs' values against Kubernetes $kubernetes_versions"
chart=selfhost/helm/emailauthn
for values in "$chart"/ci/*-values.yaml; do
	helm lint --strict --quiet "$chart" -f "$values"
	helm template lint "$chart" -f "$values" >"$work/helm-$(basename "$values" .yaml).yaml"
done
helm template lint "$chart" -f selfhost/helm/production-values.yaml --set license.free=community >"$work/helm-docs.yaml"
kubernetes "$work"/helm-*.yaml
docker run --rm -v "$PWD/$chart:/apps" "$helm_unittest_image" . | grep -E '^(Charts|Test Suites|Tests):'

step "Kustomize: both overlays against Kubernetes $kubernetes_versions"
kustomize build selfhost/kubernetes/overlays/production >"$work/kustomize-production.yaml"
cp -r selfhost/kubernetes "$work/kubernetes"
head -c 32 /dev/urandom | base64 >"$work/kubernetes/overlays/local/encryption-keys"
kustomize build "$work/kubernetes/overlays/local" >"$work/kustomize-local.yaml"
kubernetes "$work"/kustomize-*.yaml selfhost/kubernetes/overlays/production/httproute.yaml

step "Cloud Run: service.yaml against Knative Serving and Cloud Run's schema"
cloud_run selfhost/cloudrun/service.yaml

step "Render: render.yaml against Render's Blueprint schema"
jv "$cache/render.yaml.json" selfhost/render/render.yaml | tail -n 1

step "Fly.io: fly.toml against its schema"
fly_toml "$PWD/selfhost/fly"

step "systemd: verify and the exposure score of emailauthn.service with its drop-in"
unit selfhost selfhost/systemd/emailauthn.service selfhost/systemd/credentials.conf

step "Setup: the files emailauthn setup builds for representative drafts, each by its tool"
built="$work/setup"
go run ./selfhost/test/setupfiles "$built"
for dir in "$built"/*/; do
	dir="${dir%/}"
	draft="$(basename "$dir")"
	echo "-- $draft"
	if [ -f "$dir/compose.yaml" ]; then
		docker compose --project-directory "$dir" -f "$dir/compose.yaml" config -q
		echo "compose.yaml: valid"
	fi
	if [ -f "$dir/compose/compose.yaml" ]; then
		cat "$dir/variables.env" "$dir/secrets.env" >"$dir/compose/.env"
		docker compose --project-directory "$dir/compose" -f "$dir/compose/compose.yaml" config -q
		echo "compose/compose.yaml: valid"
	fi
	for file in "$dir/Caddyfile" "$dir/compose/Caddyfile"; do
		[ ! -f "$file" ] || caddyfile "$file"
	done
	for service in "$dir/emailauthn.service" "$dir/systemd/emailauthn.service"; do
		[ ! -f "$service" ] || unit "$draft" "$service" "$(dirname "$service")/credentials.conf"
	done
	if [ -d "$dir/helm" ]; then
		helm lint --strict --quiet "$dir/helm/emailauthn" -f "$dir/helm/values.yaml"
		helm template lint "$dir/helm/emailauthn" -f "$dir/helm/values.yaml" >"$work/setup-$draft-helm.yaml"
		kubernetes "$work/setup-$draft-helm.yaml"
	fi
	if [ -d "$dir/kubernetes" ]; then
		kustomize build "$dir/kubernetes/overlays/production" >"$work/setup-$draft-kustomize.yaml"
		kubernetes "$work/setup-$draft-kustomize.yaml" "$dir/kubernetes/overlays/production/httproute.yaml"
	fi
	[ ! -f "$dir/cloudrun/service.yaml" ] || cloud_run "$dir/cloudrun/service.yaml"
	[ ! -f "$dir/render/render.yaml" ] || jv "$cache/render.yaml.json" "$dir/render/render.yaml" | tail -n 1
	[ ! -f "$dir/fly/fly.toml" ] || fly_toml "$dir/fly"
done

step "Variables: every EMAILAUTHN_ name in selfhost/ against internal/config"
go test -count=1 ./selfhost/
