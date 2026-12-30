# Deploy to Fly.io

Deploy EmailAuthn to Fly.io: the image on Fly Machines from one `fly.toml`, and a Fly Managed Postgres 18 cluster attached to it with one command.

## Files

You need `flyctl`, signed in with `fly auth login`. In an empty directory, save the app's configuration:

```bash
mkdir emailauthn && cd emailauthn
curl -fsSLO https://emailauthn.com/selfhost/fly/fly.toml
```

**The app's configuration**

```toml
app = "emailauthn-example"
primary_region = "iad"

[build]
  image = "docker.io/micahparks/emailauthn:latest"

[env]
  EMAILAUTHN_PUBLIC_URL = "https://emailauthn-example.fly.dev"
  EMAILAUTHN_ADMINS = "you@example.com"
  EMAILAUTHN_LICENSE_FREE = ""
  EMAILAUTHN_CLIENT_IP_HEADER = "Fly-Client-IP"
  EMAILAUTHN_SYSTEM_EMAIL_KIND = "smtp"
  EMAILAUTHN_SYSTEM_EMAIL_FROM_ADDRESS = "auth@example.com"
  EMAILAUTHN_SYSTEM_EMAIL_SMTP_HOST = "smtp.example.com"
  EMAILAUTHN_SYSTEM_EMAIL_SMTP_PORT = "587"
  EMAILAUTHN_SYSTEM_EMAIL_SMTP_USERNAME = "auth@example.com"
  GOMEMLIMIT = "400MiB"

[http_service]
  internal_port = 8080
  force_https = true
  auto_stop_machines = "off"
  auto_start_machines = true
  min_machines_running = 1

  [http_service.concurrency]
    type = "requests"
    soft_limit = 200
    hard_limit = 250

  [[http_service.checks]]
    grace_period = "10s"
    interval = "15s"
    method = "GET"
    path = "/api/readyz"
    timeout = "5s"

[[vm]]
  size = "shared-cpu-1x"
  memory = "512mb"
```

Change `app` to a name of your own, `primary_region` to the region nearest your users, and the settings under `[env]` to yours; `EMAILAUTHN_PUBLIC_URL` is your app's `fly.dev` address or your own domain. `fly deploy` creates two Machines for availability, and both run at all times: `auto_stop_machines` is off, since a stopped Machine would stall a sign-in until it starts. For one Machine, deploy with `fly deploy --ha=false`. `GOMEMLIMIT` keeps the server within the Machine's 512 MB; when you raise `memory`, raise it too, to about 80% of the new size, such as `800MiB` for 1 GB.

## Database

Create the app, then a Managed Postgres cluster on PostgreSQL 18 in the same region and organization, and attach it. Attaching stores the cluster's connection string as the app's `EMAILAUTHN_DATABASE_URL` secret.

```bash
fly apps create emailauthn-example
fly mpg create --name emailauthn-db --region iad --pg-major-version 18
fly mpg attach CLUSTER_ID --app emailauthn-example --variable-name EMAILAUTHN_DATABASE_URL
```

`fly mpg create` prints the cluster's ID when it is ready, and `fly mpg list` shows it again. The connection string reaches the cluster over Fly's private network only.

## Secrets

Fly passes secrets to the Machine as environment variables, encrypted at rest and never shown again by `flyctl`:

```bash
fly secrets set --stage --app emailauthn-example \
  EMAILAUTHN_ENCRYPTION_KEYS="$(openssl rand -base64 32 | tee /dev/stderr)" \
  EMAILAUTHN_SYSTEM_EMAIL_SMTP_PASSWORD='SMTP PASSWORD'
```

The command prints the encryption key once. Keep a copy in your password manager: it encrypts the secrets in the database, a backup of the database is useless without it, and Fly will not show it to you again. For a license key, set `EMAILAUTHN_LICENSE_KEY` the same way and clear `EMAILAUTHN_LICENSE_FREE` in `fly.toml`. So too `EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_URL` and `EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_SECRET`, to send security events to a SIEM.

Settings that are not secret go under `[env]`, such as `EMAILAUTHN_SECURITY_EVENTS_STDOUT = "true"`, which sends security events to `fly logs`, or `EMAILAUTHN_BOOTSTRAP_TOKEN_SHA256` while a script provisions the instance. [Deploy](emailauthn://docs/deploy.md#what-a-deployment-may-add) lists them.

## Deploy

```bash
fly deploy
```

## Check it

```bash
fly status
fly logs
curl https://emailauthn-example.fly.dev/api/readyz
```

Fly's check calls `/api/readyz` on the Machine, so `fly status` shows it passing once the server reaches the database. A server without a valid configuration exits, and `fly logs` names every problem.

## TLS and client IP

Fly terminates TLS for the `fly.dev` address. For your own domain, `fly certs add auth.example.com` prints the DNS records to create, then issues and renews the certificate.

Fly's proxy writes the client's address into `Fly-Client-IP`, which `fly.toml` names in `EMAILAUTHN_CLIENT_IP_HEADER`. The rightmost entry of `X-Forwarded-For` is Fly's own address, so do not use that header here.

## Upgrades

Pin a version in `[build] image` instead of `latest`. To upgrade, back up the database, change it, and run `fly deploy`: the new server migrates the schema at start, and an older one refuses a database a newer one has migrated.
