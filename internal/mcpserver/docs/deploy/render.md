# Deploy to Render

Deploy EmailAuthn to Render from a Blueprint: one `render.yaml` that creates the web service from the image and a Render Postgres 18 database, wires the database URL in, and generates the encryption key.

## Files

Render reads a Blueprint from a Git repository. Put `render.yaml` at the root of a repository of your own on GitHub, GitLab, or Bitbucket:

```bash
curl -fsSLO https://emailauthn.com/selfhost/render/render.yaml
```

**The Blueprint**

```yaml
services:
  - type: web
    name: emailauthn
    runtime: image
    image:
      url: docker.io/micahparks/emailauthn:latest
    plan: 0.5c-512mb
    region: oregon
    numInstances: 1
    healthCheckPath: /api/readyz
    envVars:
      - key: EMAILAUTHN_PUBLIC_URL
        sync: false
      - key: EMAILAUTHN_ADMINS
        sync: false
      - key: EMAILAUTHN_LICENSE_FREE
        sync: false
      - key: EMAILAUTHN_DATABASE_URL
        fromDatabase:
          name: emailauthn-postgres
          property: connectionString
      - key: EMAILAUTHN_ENCRYPTION_KEYS
        generateValue: true
      - key: EMAILAUTHN_CLIENT_IP_HEADER
        value: CF-Connecting-IP
      - key: EMAILAUTHN_SYSTEM_EMAIL_KIND
        value: smtp
      - key: EMAILAUTHN_SYSTEM_EMAIL_FROM_ADDRESS
        value: auth@example.com
      - key: EMAILAUTHN_SYSTEM_EMAIL_SMTP_HOST
        value: smtp.example.com
      - key: EMAILAUTHN_SYSTEM_EMAIL_SMTP_PORT
        value: "587"
      - key: EMAILAUTHN_SYSTEM_EMAIL_SMTP_USERNAME
        value: auth@example.com
      - key: EMAILAUTHN_SYSTEM_EMAIL_SMTP_PASSWORD
        sync: false
      - key: GOMEMLIMIT
        value: 400MiB
databases:
  - name: emailauthn-postgres
    databaseName: emailauthn
    user: emailauthn
    plan: 0.5c-1g
    diskSizeGB: 5
    postgresMajorVersion: "18"
    region: oregon
    ipAllowList: []
```

Change the region, the plans, and the SMTP settings to yours. The service runs one instance; raise `numInstances` on a plan that allows more, since every instance shares the database. `GOMEMLIMIT` keeps the server within the plan's 512 MB; on a larger plan, raise it to about 80% of the plan's memory, such as `1600MiB` for 2 GB.

## Database

The Blueprint creates `emailauthn-postgres` on PostgreSQL 18 and sets `EMAILAUTHN_DATABASE_URL` to its internal connection string, which only services in the same region reach. `ipAllowList: []` refuses connections from outside Render. Render's docs describe the backups and point-in-time recovery each database plan includes.

## Secrets

Render keeps environment variables encrypted and shows them to members of your workspace. The Blueprint fills in two secrets on its own and asks you for the rest:

| Variable                                                                                                         | Source                                                                                                |
| ---------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------- |
| `EMAILAUTHN_DATABASE_URL`                                                                                        | The database, through `fromDatabase`.                                                                 |
| `EMAILAUTHN_ENCRYPTION_KEYS`                                                                                     | `generateValue`: a random 256-bit key, base64-encoded, made once when the Blueprint is first applied. |
| `EMAILAUTHN_PUBLIC_URL`, `EMAILAUTHN_ADMINS`, `EMAILAUTHN_LICENSE_FREE`, `EMAILAUTHN_SYSTEM_EMAIL_SMTP_PASSWORD` | You, when you create the Blueprint (`sync: false`).                                                   |

Add any other setting on the service's **Environment** page, such as `EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_URL` and `EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_SECRET` for a SIEM, `EMAILAUTHN_SECURITY_EVENTS_STDOUT=true` to send security events to the service's logs, or `EMAILAUTHN_BOOTSTRAP_TOKEN_SHA256` while a script provisions the instance. [Deploy](emailauthn://docs/deploy.md#what-a-deployment-may-add) lists them.

> **Warning:** Copy `EMAILAUTHN_ENCRYPTION_KEYS` from the service's Environment page into
> your password manager after the first deploy. It encrypts the secrets in the
> database, and a backup of the database is useless without it.

## Deploy

In the Render Dashboard, choose **New**, then **Blueprint**, and connect the repository. Name the Blueprint `emailauthn`, and fill in the values it asks for:

| Variable                                | Value                                                                                       |
| --------------------------------------- | ------------------------------------------------------------------------------------------- |
| `EMAILAUTHN_PUBLIC_URL`                 | Your own domain, such as `https://auth.example.com`.                                        |
| `EMAILAUTHN_ADMINS`                     | Your email address.                                                                         |
| `EMAILAUTHN_LICENSE_FREE`               | `community`, or `free-trial` with `EMAILAUTHN_LICENSE_TRIAL_START` added under Environment. |
| `EMAILAUTHN_SYSTEM_EMAIL_SMTP_PASSWORD` | Your SMTP password.                                                                         |

Then choose **Deploy Blueprint**. Render creates the database first, then the service.

## Check it

Render routes traffic to a new deploy only once `/api/readyz` answers `200`, so a deploy that goes live is connected to its database. A server without a valid configuration exits, and the service's Logs page names every problem.

Open your `onrender.com` address at `/api/readyz`: it answers `ready`.

## TLS and client IP

Under the service's **Settings**, add your domain as a custom domain and create the DNS record Render shows. Render issues and renews its certificate.

Render does not document which header carries the client's address. The Blueprint names `CF-Connecting-IP`, which Render's edge is reported to set; after the first sign-in, check the address as in [Reverse proxy](emailauthn://docs/self-hosting/reverse-proxy.md#checking-it).

## Upgrades

Pin a version in `image.url` instead of `latest`. To upgrade, change it, push the repository, and sync the Blueprint. Back up the database first: the new server migrates the schema at start, and an older one refuses a database a newer one has migrated.
