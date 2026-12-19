# Deploy with Helm

Install EmailAuthn on Kubernetes 1.30 or later with its Helm chart: two replicas by default, secrets mounted as files, probes on the health endpoints, a values schema that refuses a mistake before anything starts, and a `helm test` that checks readiness through the Service.

The chart's version is the version of the image it runs.

## Files

Write your values in one file. The example serves `auth.example.com` through an Ingress, takes its secrets from a Secret you create, and sends the dashboard's email over SMTP.

**Your values**

```yaml
publicUrl: https://auth.example.com
admins:
  - you@example.com

# community, or free-trial with trialStart; or a license key in the Secret,
# with EMAILAUTHN_LICENSE_KEY: license-key under secret.files.
license:
  free: ""

# The header your ingress controller or gateway writes the client's address
# into; the server takes the rightmost address in it.
clientIpHeader: X-Forwarded-For

env:
  EMAILAUTHN_SYSTEM_EMAIL_KIND: smtp
  EMAILAUTHN_SYSTEM_EMAIL_FROM_ADDRESS: auth@example.com
  EMAILAUTHN_SYSTEM_EMAIL_FROM_NAME: Example
  EMAILAUTHN_SYSTEM_EMAIL_SMTP_HOST: smtp.example.com
  EMAILAUTHN_SYSTEM_EMAIL_SMTP_PORT: "587"
  EMAILAUTHN_SYSTEM_EMAIL_SMTP_USERNAME: auth@example.com

secret:
  existingSecret: emailauthn
  files:
    EMAILAUTHN_SYSTEM_EMAIL_SMTP_PASSWORD: smtp-password

ingress:
  enabled: true
  className: nginx
  tlsSecretName: auth-example-com-tls
```

```bash
curl -fsSLO https://emailauthn.com/selfhost/helm/production-values.yaml
helm show values oci://registry-1.docker.io/micahparks/emailauthn-chart --version 1.0.0
```

`helm show values` prints every setting with its comment. The chart validates your values against its schema, so a misspelled key, a public URL with a path, or a secret given as a plain variable fails `helm install` before any pod starts.

## Database

Point the server at PostgreSQL 18 outside the release: a managed service (Amazon RDS, Cloud SQL, Azure Database for PostgreSQL), or an operator such as CloudNativePG. Give EmailAuthn a database of its own; its URL goes in the Secret below.

To try the chart, `postgresql.enabled: true` with a `postgresql.password` runs a single PostgreSQL 18 pod in the release and writes the database URL into the chart's Secret for you. It has no backups and no upgrades; do not keep data in it.

## Secrets

Create the Secret before you install. Each key becomes a file under `/run/secrets/emailauthn`, and the chart sets the matching `_FILE` variable for every entry of `secret.files`.

```bash
kubectl create namespace emailauthn
kubectl -n emailauthn create secret generic emailauthn \
  --from-literal=database-url='postgres://emailauthn:PASSWORD@db.example.internal:5432/emailauthn' \
  --from-literal=encryption-keys="$(openssl rand -base64 32)" \
  --from-literal=smtp-password='SMTP PASSWORD'
```

Keep a copy of the encryption key outside the cluster: a backup of the database is useless without it. External Secrets, Sealed Secrets, or the Secrets Store CSI driver can create the same Secret from your secrets manager; name it in `secret.existingSecret`.

| Key               | Variable                          | Needed                                                                                                                                        |
| ----------------- | --------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------- |
| `database-url`    | `EMAILAUTHN_DATABASE_URL_FILE`    | Always.                                                                                                                                       |
| `encryption-keys` | `EMAILAUTHN_ENCRYPTION_KEYS_FILE` | Always.                                                                                                                                       |
| your choice       | any other secret                  | Add `EMAILAUTHN_<NAME>: <key>` to `secret.files`, such as `EMAILAUTHN_LICENSE_KEY: license-key` or `EMAILAUTHN_METRICS_TOKEN: metrics-token`. |

Settings that are not secret go under `env`, such as `EMAILAUTHN_SECURITY_EVENTS_STDOUT: "true"` or `EMAILAUTHN_BOOTSTRAP_TOKEN_SHA256` while a job provisions the instance. The schema refuses a secret there: the security event webhook's URL and secret, for two, go in the Secret, with `EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_URL: security-events-webhook-url` and `EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_SECRET: security-events-webhook-secret` under `secret.files`. [Deploy](emailauthn://docs/deploy.md#what-a-deployment-may-add) lists the settings a deployment may add.

Leave `secret.existingSecret` empty and the chart creates the Secret from `secret.data` instead. That puts the values in the release's history, which suits trying the chart, not production.

## Deploy

```bash
helm install emailauthn oci://registry-1.docker.io/micahparks/emailauthn-chart \
  --version 1.0.0 -n emailauthn -f production-values.yaml --wait
```

Two replicas start, spread across nodes when the cluster has more than one, with a PodDisruptionBudget and a rolling update that never drops below two. Pods run as a non-root user on a read-only root filesystem with no capabilities, and `GOMEMLIMIT` follows the memory limit.

## Check it

```bash
helm test -n emailauthn emailauthn
kubectl -n emailauthn logs deployment/emailauthn
```

The test runs `/emailauthn healthcheck -url` against the Service's readiness endpoint. A pod without a valid configuration exits, and its log names every problem.

## TLS and client IP

`ingress.enabled` creates an Ingress for the public URL's host, with the certificate in `ingress.tlsSecretName`; `httpRoute.enabled` with `httpRoute.parentRefs` attaches a Gateway API HTTPRoute to your Gateway instead.

Set `clientIpHeader` to the header your ingress controller or gateway writes the client's address into. The server takes its rightmost address, so `X-Forwarded-For` is right when that proxy appends the address it saw and sees the client's own address. A cloud load balancer in front of the controller must pass the client's address through (PROXY protocol, or `externalTrafficPolicy: Local`), or every request appears to come from the load balancer.

For Prometheus, add the metrics token to the Secret and `secret.files`, and set `metrics.serviceMonitor.enabled`; the ServiceMonitor scrapes `/api/metrics` with the token from the same Secret.

## Upgrades

```bash
helm upgrade emailauthn oci://registry-1.docker.io/micahparks/emailauthn-chart \
  --version 1.0.0 -n emailauthn -f production-values.yaml --wait
```

Back up the database first. The first new pod migrates the schema at start while the old ones keep serving, and a server refuses a database a newer one has migrated, so rolling back means restoring the backup. A change to the Secret needs `kubectl -n emailauthn rollout restart deployment/emailauthn`, since the server reads its configuration once.
