#!/usr/bin/env bash
# Installs the Helm chart (local values: local mode, bundled PostgreSQL) and the
# Kustomize local overlay into a kind cluster against the image DEPLOY_E2E_IMAGE,
# then runs `helm test` and the same readiness check for the Kustomize install.
# KEEP_CLUSTER=1 leaves the cluster for a look; otherwise it is deleted. The
# node must run in a private cgroup namespace, or the script deletes it and
# stops: a node sharing the host's cgroups can stop the host's session. Images
# are loaded with docker save --platform, since `kind load` fails on an image
# from Docker's containerd store that lists platforms it does not hold.
set -euo pipefail
cd "$(dirname "$0")/../.."

image="${DEPLOY_E2E_IMAGE:-micahparks/emailauthn:deploy-e2e}"
cluster=emailauthn-deploy-e2e
node="$cluster-control-plane"
timeout="${DEPLOY_E2E_TIMEOUT:-3m}"
work="$(mktemp -d)"
export KUBECONFIG="$work/kubeconfig"

for tool in docker kind helm kustomize; do
	command -v "$tool" >/dev/null || {
		echo "deploy-e2e-k8s: $tool is not on PATH" >&2
		exit 1
	}
done

cleanup() {
	if [ "${KEEP_CLUSTER:-}" = "1" ]; then
		echo "kept the cluster: kind get kubeconfig --name $cluster"
	else
		kind delete cluster --name "$cluster" >/dev/null 2>&1 || true
	fi
	rm -rf "$work"
}
trap cleanup EXIT
kubectl() {
	docker exec -i "$node" kubectl --kubeconfig /etc/kubernetes/admin.conf "$@"
}
fail() {
	echo "deploy-e2e-k8s: $*" >&2
	kubectl get pods -A -o wide >&2 || true
	for namespace in helm-e2e kustomize-e2e; do
		for pod in $(kubectl -n "$namespace" get pods -o name 2>/dev/null); do
			echo "--- $namespace $pod" >&2
			kubectl -n "$namespace" logs --all-containers --tail 30 "$pod" >&2 || true
			kubectl -n "$namespace" logs --all-containers --tail 30 --previous "$pod" >&2 2>/dev/null || true
		done
	done
	exit 1
}
key() {
	head -c 32 /dev/urandom | base64
}

echo "== cluster"
kind get clusters 2>/dev/null | grep -qx "$cluster" || kind create cluster --name "$cluster" --wait 120s
cgroupns="$(docker inspect "$node" --format '{{.HostConfig.CgroupnsMode}}')"
if [ "$cgroupns" != "private" ]; then
	kind delete cluster --name "$cluster" >/dev/null 2>&1 || true
	echo "deploy-e2e-k8s: the kind node's cgroup namespace is \"$cgroupns\", not private; deleted the cluster" >&2
	exit 1
fi
kind get kubeconfig --name "$cluster" >"$KUBECONFIG"
platform="$(docker version --format '{{.Server.Os}}/{{.Server.Arch}}')"
docker image inspect postgres:18 >/dev/null 2>&1 || docker pull -q postgres:18
for loaded in "$image" postgres:18; do
	docker save --platform "$platform" "$loaded" |
		docker exec -i "$node" ctr --namespace=k8s.io images import --digests --snapshotter=overlayfs - >/dev/null
done

echo "== helm install: selfhost/helm/emailauthn with ci/local-values.yaml"
chart=selfhost/helm/emailauthn
helm install e2e "$chart" -n helm-e2e --create-namespace -f "$chart/ci/local-values.yaml" \
	--set image.repository="${image%:*}" --set image.tag="${image##*:}" --set image.pullPolicy=Never \
	--set-string "secret.data.encryption-keys=$(key)" \
	--wait --timeout "$timeout" || fail "helm install did not become ready"
helm test e2e -n helm-e2e --logs || fail "helm test failed"

echo "== kustomize: selfhost/kubernetes/overlays/local"
cp -r selfhost/kubernetes "$work/kubernetes"
overlay="$work/kubernetes/overlays/local"
key >"$overlay/encryption-keys"
sed -i -e 's|^EMAILAUTHN_ADMINS=.*|EMAILAUTHN_ADMINS=admin@example.com|' \
	-e 's|^EMAILAUTHN_LICENSE_FREE=.*|EMAILAUTHN_LICENSE_FREE=community|' "$overlay/emailauthn.env"
(cd "$overlay" && kustomize edit set image "micahparks/emailauthn=$image")
kubectl create namespace kustomize-e2e >/dev/null
kustomize build "$overlay" | kubectl -n kustomize-e2e apply -f - >/dev/null
kubectl -n kustomize-e2e rollout status statefulset/emailauthn-postgres --timeout "$timeout" ||
	fail "the local overlay's PostgreSQL did not become ready"
kubectl -n kustomize-e2e rollout status deployment/emailauthn --timeout "$timeout" ||
	fail "the local overlay's server did not become ready"
kubectl -n kustomize-e2e run readyz --image "$image" --image-pull-policy Never --restart Never \
	-- healthcheck -url http://emailauthn:8080/api/readyz >/dev/null
for _ in $(seq 60); do
	phase="$(kubectl -n kustomize-e2e get pod readyz -o 'jsonpath={.status.phase}')"
	case "$phase" in
	Succeeded) break ;;
	Failed) fail "the local overlay's Service is not ready: $(kubectl -n kustomize-e2e logs readyz)" ;;
	esac
	sleep 1
done
[ "$phase" = "Succeeded" ] || fail "the readiness check through the local overlay's Service did not finish"
echo "deploy-e2e-k8s: passed"
