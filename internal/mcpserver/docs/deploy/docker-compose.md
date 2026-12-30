# Deploy with Docker Compose

Run EmailAuthn and PostgreSQL 18 on one host with Docker Compose, behind a reverse proxy that terminates TLS. This is the shortest way to an instance you keep. To try EmailAuthn on your own machine first, see the [Self-hosting quickstart](emailauthn://docs/self-hosting/quickstart.md).

## Files

You need a host with Docker and the Compose plugin, and a domain name for the instance, such as `auth.example.com`. In an empty directory, save the Compose file and the example settings as `.env`:

```bash
mkdir emailauthn && cd emailauthn
curl -fsSLO https://emailauthn.com/selfhost/compose.yaml
curl -fsSL https://emailauthn.com/selfhost/env.example -o .env
chmod 600 .env
```

**The two files**

compose.yaml:

```yaml
services:
  emailauthn:
    image: "micahparks/emailauthn:latest"
    restart: "unless-stopped"
    depends_on:
      postgres:
        condition: "service_healthy"
    env_file:
      - path: ".env"
        required: false
    environment:
      EMAILAUTHN_MODE: "${EMAILAUTHN_MODE-local}"
      EMAILAUTHN_PUBLIC_URL: "${EMAILAUTHN_PUBLIC_URL:-http://localhost:8080}"
      EMAILAUTHN_DATABASE_URL: "postgres://emailauthn:${POSTGRES_PASSWORD:-emailauthn}@postgres:5432/emailauthn"
    ports:
      - "127.0.0.1:8080:8080"
    read_only: true
    cap_drop:
      - "ALL"
    security_opt:
      - "no-new-privileges:true"
  postgres:
    image: "postgres:18"
    restart: "unless-stopped"
    attach: false
    environment:
      POSTGRES_USER: "emailauthn"
      POSTGRES_PASSWORD: "${POSTGRES_PASSWORD:-${POSTGRES_PASSWORD+${POSTGRES_PASSWORD:?it is set and empty; give it a value, or remove it for the default}}emailauthn}"
      POSTGRES_DB: "emailauthn"
    volumes:
      - "postgres:/var/lib/postgresql"
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -h 127.0.0.1 -U emailauthn -d emailauthn"]
      interval: "2s"
      timeout: "3s"
      retries: 30
volumes:
  postgres:
```

.env.example:

```dotenv
# The configuration of a self-hosted EmailAuthn instance, read once at start.
# Without this file, compose.yaml runs local mode on http://localhost:8080.
# After a change, run `docker compose up -d`. To see every problem at once:
# `docker compose run --rm emailauthn check`.

# Empty for an instance you keep. Unset, as with no .env, it is local mode, for
# trying EmailAuthn on your own machine: every email is written to the log and
# never sent, and the public URL must be on localhost.
EMAILAUTHN_MODE=

# Required. Where browsers and SDKs reach this instance: a TLS-terminating
# reverse proxy in front of 127.0.0.1:8080. Unset, it is http://localhost:8080.
EMAILAUTHN_PUBLIC_URL=https://auth.example.com

# Required. The instance admins' addresses, comma-separated. Only this list
# makes an account an instance admin.
EMAILAUTHN_ADMINS=you@example.com

# Required. A key from `openssl rand -base64 32`. It encrypts the secrets in
# the database, and a backup is useless without it: keep a copy off this
# server. To rotate, put the new key first and keep the old one after it:
# <new key>,<old key>.
EMAILAUTHN_ENCRYPTION_KEYS=

# Required. A password from `openssl rand -hex 24`: Compose refuses an empty
# one. Without this line it is emailauthn. PostgreSQL publishes no port, and
# keeps the password it was created with.
POSTGRES_PASSWORD=

# Required: a license. A free license is community, or free-trial with the
# date it started; or a license key bought at https://emailauthn.com.
EMAILAUTHN_LICENSE_FREE=
#EMAILAUTHN_LICENSE_TRIAL_START=2026-12-12
#EMAILAUTHN_LICENSE_KEY=

# Required outside local mode: how the dashboard sends its own email, such
# as sign-in codes and invitations. smtp, resend, ses, mailgun, sendgrid, or
# postmark; the Configuration page lists the variables of each.
EMAILAUTHN_SYSTEM_EMAIL_KIND=smtp
EMAILAUTHN_SYSTEM_EMAIL_FROM_ADDRESS=auth@example.com
EMAILAUTHN_SYSTEM_EMAIL_FROM_NAME=Example
EMAILAUTHN_SYSTEM_EMAIL_SMTP_HOST=smtp.example.com
EMAILAUTHN_SYSTEM_EMAIL_SMTP_PORT=587
EMAILAUTHN_SYSTEM_EMAIL_SMTP_USERNAME=
EMAILAUTHN_SYSTEM_EMAIL_SMTP_PASSWORD=

# The header your reverse proxy writes the client's address into; the server
# takes the rightmost address in it. Port 8080 is bound to 127.0.0.1, so only
# a proxy on this host can reach the server and set it.
EMAILAUTHN_CLIENT_IP_HEADER=X-Forwarded-For
```

[Setup](emailauthn://docs/self-hosting/quickstart.md#build-your-files-with-setup) builds the same two files for you on its manual path with Docker Compose: `.env` complete, with the encryption key and `POSTGRES_PASSWORD` generated, and a `compose.yaml` that adds Caddy when you choose it to terminate TLS, or drops PostgreSQL when you name your own database.

The server's port is published on `127.0.0.1:8080` only, for a reverse proxy on the same host. Its root filesystem is read-only and it runs without Linux capabilities.

If you tried EmailAuthn in local mode with the same Compose file first, run `docker compose down -v` in that directory before you go on. Local mode's database was created with the password `emailauthn` and keeps it, whatever `.env` says later, and an instance that sends email refuses what local mode's [built-in key](emailauthn://docs/self-hosting/encryption-keys.md#local-modes-key) encrypted.

## Database

The Compose file runs PostgreSQL 18 beside the server, with its data in the `postgres` volume, and builds `EMAILAUTHN_DATABASE_URL` from `POSTGRES_PASSWORD`. PostgreSQL publishes no port, so only the server's container reaches it.

To use a PostgreSQL you run elsewhere, delete the `postgres` service, its `depends_on`, the `postgres` volume, and the `EMAILAUTHN_DATABASE_URL` line under `environment`, which would win over `.env`, then set `EMAILAUTHN_DATABASE_URL` in `.env`.

## Secrets

Fill in `.env` before the first start. Every value marked required must be set. The server exits and names what is missing, and Compose itself refuses an empty `POSTGRES_PASSWORD`. Leave `EMAILAUTHN_MODE` empty: the Compose file runs [local mode](emailauthn://docs/self-hosting/quickstart.md#local-mode) only when `.env` does not set it.

```bash
openssl rand -base64 32   # EMAILAUTHN_ENCRYPTION_KEYS
openssl rand -hex 24      # POSTGRES_PASSWORD
```

| Variable                     | Set it to                                                                                                                                     |
| ---------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------- |
| `EMAILAUTHN_PUBLIC_URL`      | The URL people will use, such as `https://auth.example.com`.                                                                                  |
| `EMAILAUTHN_ADMINS`          | Your email address, and any other instance admin's, comma-separated.                                                                          |
| `EMAILAUTHN_ENCRYPTION_KEYS` | The key from `openssl rand -base64 32`.                                                                                                       |
| `POSTGRES_PASSWORD`          | The password from `openssl rand -hex 24`. PostgreSQL keeps the password it was created with.                                                  |
| `EMAILAUTHN_LICENSE_FREE`    | `community`, or `free-trial` with `EMAILAUTHN_LICENSE_TRIAL_START`; or set `EMAILAUTHN_LICENSE_KEY` instead.                                  |
| `EMAILAUTHN_SYSTEM_EMAIL_*`  | Your SMTP server, or another provider: [Configuration](emailauthn://docs/self-hosting/configuration.md) lists each one's variables. |

> **Warning:** Keep a copy of the encryption key somewhere other than this host. It
> encrypts the secrets in the database, and a backup of the database is
> useless without it.

`.env` holds every secret in one file readable only by you. To keep a secret out of `docker inspect` as well, mount it with Compose `secrets` and set its `_FILE` variable to `/run/secrets/<name>` instead.

Every other setting goes in `.env` too, and the Compose file passes it to the server. For example, `EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_URL` and `EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_SECRET` send security events to a SIEM, `EMAILAUTHN_SECURITY_EVENTS_STDOUT=true` writes them to the output `docker compose logs` reads, and `EMAILAUTHN_BOOTSTRAP_TOKEN_SHA256` lets a script provision the instance before anyone signs in. [Deploy](emailauthn://docs/deploy.md#what-a-deployment-may-add) lists them.

## Deploy

```bash
docker compose up -d
docker compose ps
```

The server creates its schema in the empty database at its first start. `docker compose ps` shows it `healthy` once it can reach PostgreSQL.

## Check it

```bash
curl http://127.0.0.1:8080/api/readyz
docker compose run --rm emailauthn check
```

The first answers `ready`. The second loads the configuration from `.env` as a start would, and reports every problem it finds: a missing or malformed variable, a database it cannot reach, a key that cannot open what it sealed, a license that does not verify.

Then open the public URL and sign in with an address from `EMAILAUTHN_ADMINS`; [First sign-in](emailauthn://docs/self-hosting/first-sign-in.md) covers what comes next.

## TLS and client IP

Point a reverse proxy on the same host at `127.0.0.1:8080`. [Reverse proxy](emailauthn://docs/self-hosting/reverse-proxy.md) has a Caddyfile and an nginx configuration. With Traefik, add the overlay below, set `PUBLIC_HOST` (the public URL's host) and `ACME_EMAIL` (for Let's Encrypt) in `.env`, and start both files: Traefik takes ports 80 and 443 and the server's port is no longer published.

**The Traefik overlay**

```yaml
services:
  traefik:
    image: "traefik:v3"
    restart: "unless-stopped"
    command:
      - "--providers.docker=true"
      - "--providers.docker.exposedbydefault=false"
      - "--entrypoints.web.address=:80"
      - "--entrypoints.web.http.redirections.entrypoint.to=websecure"
      - "--entrypoints.websecure.address=:443"
      - "--certificatesresolvers.letsencrypt.acme.tlschallenge=true"
      - "--certificatesresolvers.letsencrypt.acme.email=${ACME_EMAIL:?set ACME_EMAIL in .env}"
      - "--certificatesresolvers.letsencrypt.acme.storage=/letsencrypt/acme.json"
    ports:
      - "80:80"
      - "443:443"
    volumes:
      - "/var/run/docker.sock:/var/run/docker.sock:ro"
      - "letsencrypt:/letsencrypt"
  emailauthn:
    ports: !reset []
    labels:
      traefik.enable: "true"
      traefik.http.routers.emailauthn.rule: "Host(`${PUBLIC_HOST:?set PUBLIC_HOST in .env}`)"
      traefik.http.routers.emailauthn.entrypoints: "websecure"
      traefik.http.routers.emailauthn.tls.certresolver: "letsencrypt"
      traefik.http.services.emailauthn.loadbalancer.server.port: "8080"
volumes:
  letsencrypt:
```

```bash
curl -fsSLO https://emailauthn.com/selfhost/proxy/compose.traefik.yaml
docker compose -f compose.yaml -f compose.traefik.yaml up -d
```

Caddy, nginx as configured there, and Traefik each write the client's address into `X-Forwarded-For`, which `.env` already names in `EMAILAUTHN_CLIENT_IP_HEADER`.

## Upgrades

```bash
docker compose exec -T postgres pg_dump -U emailauthn -Fc emailauthn > emailauthn-$(date +%F).dump
docker compose pull
docker compose up -d
```

Back up first: a newer server migrates the schema at start, and an older one refuses a database a newer one has migrated. Pin the image tag in `compose.yaml` instead of `latest` to upgrade when you choose. [Upgrades and backups](emailauthn://docs/self-hosting/upgrades-and-backups.md) covers restoring.
