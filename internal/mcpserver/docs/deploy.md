# Deploy EmailAuthn

EmailAuthn is one stateless server beside PostgreSQL 18. Every way to run it below reads the same environment variables, takes its secrets from files where the platform can mount them, and answers the same health checks. Pick the one that matches how you already run services, and let `emailauthn setup` build its files.

> **Note:** The Linux binaries are not published yet; get them from EmailAuthn directly
> until they are.

## Start with setup

`emailauthn setup` builds the files for every way to run it below: each setting checked as the server reads it, the secrets generated, and the steps that start it. On a machine with Docker:

```bash
docker run --rm -p 127.0.0.1:8080:8080 micahparks/emailauthn setup
```

Then open the link it prints, choose your license and **Production or staging**, and pick a path:

- **Manual**, for one server set up by hand: a complete `.env` with generated secrets, `compose.yaml` or a systemd unit with its credentials, and a `Caddyfile` when Caddy terminates TLS. Not sure which way to run it? This one, with Docker Compose, runs everything on one server.
- **Infrastructure as code**, for your own pipeline and secrets manager: `variables.env`, `secrets.env` with each secret marked, and only the deployment files you pick.
- **AI-assisted**, where a coding agent asks the same questions and writes the same files: [Setup MCP server](emailauthn://docs/self-hosting/setup-mcp.md).

Setup keeps nothing, so the download is the only copy of the secrets it generated. [Self-hosting quickstart](emailauthn://docs/self-hosting/quickstart.md#build-your-files-with-setup) covers running setup on a server and starting from a `.env` you already have. The pages below explain the files of each way to run it, and how to write them by hand.

## One server

- [Docker Compose](emailauthn://docs/deploy/docker-compose.md): The server and PostgreSQL 18 on one host with Docker. The shortest way to an instance you keep.
- [Linux with systemd](emailauthn://docs/deploy/linux.md): The binary as a hardened systemd service, beside a PostgreSQL 18 you already run. No containers.

## Kubernetes

- [Helm](emailauthn://docs/deploy/helm.md): A chart with a values schema, secrets mounted as files, two replicas, an Ingress or Gateway API route, and `helm test`.
- [Kustomize](emailauthn://docs/deploy/kustomize.md): Plain manifests for GitOps: a base, a production overlay, and a local overlay with its own PostgreSQL.

## Managed platforms

- [Render](emailauthn://docs/deploy/render.md): A Blueprint that creates the server and a Render Postgres 18 database together.
- [Fly.io](emailauthn://docs/deploy/fly.md): A `fly.toml` and a Fly Managed Postgres 18 cluster, attached with one command.
- [Google Cloud Run](emailauthn://docs/deploy/cloud-run.md): A service file with Cloud SQL for PostgreSQL 18 and secrets from Secret Manager mounted as files.

DigitalOcean App Platform, Amazon ECS, Azure Container Apps, and Railway have no ready files yet. The image runs on each of them with the variables below.

## What every deployment sets

| Variable                                              | Set it to                                                                                                                                                   |
| ----------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `EMAILAUTHN_PUBLIC_URL`                               | Where browsers and SDKs reach the instance, such as `https://auth.example.com`. Every replica uses the same one: every token's issuer is built from it.     |
| `EMAILAUTHN_ADMINS`                                   | The instance admins' email addresses, comma-separated. Only this list makes an account an instance admin.                                                   |
| `EMAILAUTHN_DATABASE_URL`                             | A PostgreSQL connection URL. A secret.                                                                                                                      |
| `EMAILAUTHN_ENCRYPTION_KEYS`                          | A key from `openssl rand -base64 32`. A secret: see [Encryption keys](emailauthn://docs/self-hosting/encryption-keys.md).                         |
| `EMAILAUTHN_LICENSE_FREE` or `EMAILAUTHN_LICENSE_KEY` | `community`, or `free-trial` with `EMAILAUTHN_LICENSE_TRIAL_START`; or a license key. See [Licenses](emailauthn://docs/self-hosting/licenses.md). |
| `EMAILAUTHN_SYSTEM_EMAIL_KIND` and its settings       | How the dashboard sends its own email. On your own machine, `EMAILAUTHN_MODE=local` instead writes every email to the log.                                  |

### What a deployment may add

| Variable                                                                                 | When                                                                                                                                                                                                                                                                  |
| ---------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `EMAILAUTHN_CLIENT_IP_HEADER`                                                            | Always, behind a proxy or a platform's edge: see [below](#the-client-ip-header).                                                                                                                                                                                      |
| `EMAILAUTHN_BOOTSTRAP_TOKEN_SHA256`                                                      | To provision the instance from a script or Terraform before anyone signs in. The digest is not a secret; the token it matches is, and stays with the script. Unset it afterwards. See [Bootstrap token](emailauthn://docs/self-hosting/bootstrap-token.md). |
| `EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_URL` and `EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_SECRET` | To send every security event to a SIEM. Both are secrets, delivered like the others, since a URL can carry a token. See [Export and stream events](emailauthn://docs/security/export-and-streaming.md).                                                     |
| `EMAILAUTHN_SECURITY_EVENTS_STDOUT`                                                      | `true`, where a log collector already reads the containers' output.                                                                                                                                                                                                   |
| `EMAILAUTHN_ADMIN_MFA`, `EMAILAUTHN_ADMIN_PASSWORD`                                      | To change how dashboard accounts sign in. See [First sign-in](emailauthn://docs/self-hosting/first-sign-in.md).                                                                                                                                             |
| `EMAILAUTHN_METRICS_TOKEN`                                                               | To scrape Prometheus metrics. A secret.                                                                                                                                                                                                                               |
| `EMAILAUTHN_MCP_ENABLED`                                                                 | To let coding agents connect to the [MCP server](emailauthn://docs/manage/mcp.md).                                                                                                                                                                          |

Every secret can also come from a file: set `<NAME>_FILE` to the file's path instead of `<NAME>`, never both. Kubernetes and Docker secrets, systemd credentials, Vault Agent, and Cloud Run's Secret Manager volumes all deliver secrets this way. The server reads its configuration once at start, and without a valid one it exits and names every problem. `emailauthn check` reports the same problems without starting. [Configuration](emailauthn://docs/self-hosting/configuration.md) lists every variable.

### PostgreSQL 18

Give EmailAuthn a database of its own on PostgreSQL 18. The server creates its schema in an empty database at its first start and migrates it at each upgrade, inside one transaction and under a lock, so several replicas can start at once.

### Health checks

| Endpoint           | Use it for                                                                     |
| ------------------ | ------------------------------------------------------------------------------ |
| `GET /api/healthz` | Liveness: the process is serving.                                              |
| `GET /api/readyz`  | Readiness and startup: `200` once PostgreSQL answers, `503` while it does not. |

The image has no shell and no `curl`. `/emailauthn healthcheck` calls the readiness endpoint of the server in the same container, and `/emailauthn healthcheck -url http://emailauthn:8080/api/readyz` calls another one, which is what the Helm chart's test does.

### Replicas

Any number of replicas can serve one database: abuse limits, sign-ins in progress, browser sessions, migrations, and the webhook queue are kept in PostgreSQL, so no load balancer needs sticky sessions. Every replica sets the same public URL and the same encryption keys. The server answers `SIGTERM` by finishing requests in flight, then the sign-in emails they left to send, for up to 20 seconds.

### The client IP header

Behind a proxy or a platform's edge, every connection comes from the proxy. Each page below names the header that platform writes the client's address into, for `EMAILAUTHN_CLIENT_IP_HEADER`; [Reverse proxy](emailauthn://docs/self-hosting/reverse-proxy.md) explains why it matters.
