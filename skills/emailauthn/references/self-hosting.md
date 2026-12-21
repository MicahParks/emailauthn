<!-- Generated from the EmailAuthn docs by frontend/scripts/docs/assets.mjs. Do not edit. -->

# Self-hosting EmailAuthn

## Self-hosting quickstart

EmailAuthn runs as one container beside PostgreSQL. It needs nothing else: no connection to emailauthn.com and no other service. `emailauthn setup` builds the files that configure and run it, for your own machine or for production. This page starts there, then runs an instance on your own machine in local mode, where every email is written to the server's log instead of sent, so you can try the dashboard and build against the API before you choose where to deploy it.

### Build your files with setup

On a machine with Docker:

```bash
docker run --rm -p 127.0.0.1:8080:8080 micahparks/emailauthn setup
```

Then open the link it prints, `http://127.0.0.1:8080/setup?token=…`. The token in it is made when setup starts, and setup answers only requests that carry it, so the link is yours alone: opening `/setup` without it asks for the link. Setup asks which license you run under, then builds the files for one of these paths, with the steps that run them:

| Path                               | For                                                             | Files                                                                                                                                                                          |
| ---------------------------------- | --------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Local                              | Trying EmailAuthn on this machine in [local mode](#local-mode). | `compose.yaml` and `.env`.                                                                                                                                                     |
| Production, manual                 | One server, set up by hand.                                     | A complete `.env` with generated secrets, `compose.yaml` or a systemd unit with its credentials, and a `Caddyfile` when Caddy terminates TLS.                                  |
| Production, infrastructure as code | Your own pipeline and secrets manager.                          | `variables.env`, `secrets.env` with each secret marked, and only the deployment files you pick: Docker Compose, systemd, Helm, Kustomize, Render, Fly.io, or Google Cloud Run. |
| AI-assisted                        | Either path, with a coding agent.                               | The same files, which the agent writes for you: [Setup MCP server](https://emailauthn.com/docs/self-hosting/setup-mcp.md).                                                     |

Any path can add a [bootstrap token](https://emailauthn.com/docs/self-hosting/bootstrap-token.md) and a starter Terraform file that creates the first project. Setup checks every setting as the server reads it, so the server accepts the files it builds.

Setup writes nothing and keeps nothing: download the files before you stop it with Ctrl+C. Each build generates new secrets, such as the encryption key, and the download is the only copy. Stop setup before you start the instance, since both use port 8080.

- **On a server**, run setup there and forward its port from your machine with `ssh -L 8080:127.0.0.1:8080 <server>`, then open the link it printed on your machine. Setup answers only requests addressed to `localhost` or a loopback address, and only with its token.
- **With a `.env` you already have**, start from it: `docker run --rm -i -p 127.0.0.1:8080:8080 micahparks/emailauthn setup --from - < .env`.

### Try it without setup

On a machine with Docker and the Compose plugin, in an empty directory:

```bash
curl -O https://emailauthn.com/selfhost/compose.yaml
docker compose up
```

The first command saves one Compose file. The second pulls the image and PostgreSQL 18, starts both, and prints the server's log. When the log says `server listening`, open `http://localhost:8080`.

1. The sign-in page has the instance admin's address filled in: `admin@example.com`. Select **Get a code**.
2. Read the sign-in code in the terminal: the server wrote the email to its log instead of sending it.
3. Enter the code.

The dashboard's first card creates an **Example** project with its API keys and a `curl` command that works as it is. [First sign-in](https://emailauthn.com/docs/self-hosting/first-sign-in.md) lists what comes after: your own project, your team, and the [Quickstart](https://emailauthn.com/docs/quickstart.md), with `http://localhost:8080/api` as the base URL.

Press Ctrl+C to stop it. Nothing is lost: the database is in the `postgres` volume, and `docker compose up` starts the same instance again. `docker compose down -v` deletes it.

### Local mode

With no `.env` beside it, the Compose file sets `EMAILAUTHN_MODE=local`. Local mode is for trying EmailAuthn and building against it on your own machine:

- **No email is ever sent**, not even from a project with an email provider connected. Every email, the dashboard's own sign-in codes and invitations and every project's, is written to the server's log as text and kept in the dashboard's email log, where you can read it and copy its code or link.
- **It runs only on your machine.** The server refuses local mode unless the public URL is on `localhost`, a `*.localhost` name, or a loopback address such as `127.0.0.1`.
- **It needs nothing from you.** The instance admin is `admin@example.com` unless `EMAILAUTHN_ADMINS` names another, secrets are encrypted with a key built into the server that protects nothing, and no license has to be set.
- **It says so.** The log says it at start, and every dashboard page carries a banner: "Local mode: emails are logged, not sent".

Everything else works as it will on an instance you keep: projects, API keys, users, sessions, groups, webhooks, the management API, the hosted sign-in page, and OpenID Connect.

| Variable                | With no `.env`                                                                         |
| ----------------------- | -------------------------------------------------------------------------------------- |
| `EMAILAUTHN_MODE`       | `local`.                                                                               |
| `EMAILAUTHN_PUBLIC_URL` | `http://localhost:8080`. The Compose file publishes the port on `127.0.0.1` only.      |
| `POSTGRES_PASSWORD`     | `emailauthn`. PostgreSQL publishes no port, so only the server's container reaches it. |

`docker compose run --rm emailauthn check` loads the same configuration and reports every problem it finds without starting the server.

### Run an instance you keep

An instance other people use needs a public URL on your own domain with TLS, a way to send the dashboard's email, a key you keep a copy of, and a [license](https://emailauthn.com/docs/self-hosting/licenses.md): a free one if it covers you, or a license key. [Setup](#build-your-files-with-setup) builds its files, and [Deploy](https://emailauthn.com/docs/deploy.md) explains every way to run one: [Docker Compose](https://emailauthn.com/docs/deploy/docker-compose.md) on one server, starting from the same Compose file, the Linux binary with systemd, Helm or Kustomize on Kubernetes, and Render, Fly.io, or Google Cloud Run.

Start the kept instance with a new database rather than local mode's: run `docker compose down -v` here when you are done with it. Local mode's database was created with the password `emailauthn` and keeps it, whatever `.env` says later, and what it encrypted was encrypted with the [built-in key](https://emailauthn.com/docs/self-hosting/encryption-keys.md#local-modes-key), which an instance that sends email refuses.

### What you have now

- The dashboard at `http://localhost:8080`, and the API at `http://localhost:8080/api`. Pass it to an SDK as its base URL.
- Every feature. See [Licenses](https://emailauthn.com/docs/self-hosting/licenses.md) for who needs a license key.
- Projects that capture their email until you connect an [email provider](https://emailauthn.com/docs/manage/email-providers.md) in the dashboard, so you can build right away, and that send through it once you do.

Next: [Configuration](https://emailauthn.com/docs/self-hosting/configuration.md) lists every setting, and [Upgrades and backups](https://emailauthn.com/docs/self-hosting/upgrades-and-backups.md) covers keeping an instance healthy.

## Setup MCP server

`emailauthn setup` serves an MCP server for as long as it runs, so a coding agent can build your instance's files with you. The agent asks you each choice the setup page would, checks the draft against the settings of the version setup runs, builds the files, and writes them where you tell it. The files are the same ones the setup page builds: [Self-hosting quickstart](https://emailauthn.com/docs/self-hosting/quickstart.md) lists them.

This is not the [MCP server](https://emailauthn.com/docs/manage/mcp.md) an instance serves once it runs. That one works on your projects; this one only builds configuration, and it is gone when setup stops.

### Adding it to an agent

Start setup on the machine your agent runs on:

```bash
docker run --rm -p 127.0.0.1:8080:8080 micahparks/emailauthn setup
```

It prints the command that adds its MCP server to Claude Code. Run it as printed:

```bash
claude mcp add --transport http emailauthn-setup http://127.0.0.1:8080/mcp --header "Authorization: Bearer <token>"
```

In another client, add a remote MCP server over HTTP at the same URL, with the same `Authorization` header.

The token is made when setup starts, and setup answers only requests that carry it: what setup is given, and every file it builds, can hold your secrets. Give it to your agent and to no one else. A restart makes a new token: remove the server from your agent (`claude mcp remove emailauthn-setup`) and add it again with the command the new run prints. Setup also answers only requests addressed to `localhost` or a loopback address.

Then ask the agent to set up EmailAuthn, such as "Set up EmailAuthn for production with the emailauthn-setup MCP server." It starts by calling `get_setup` and asks you about the license first.

Setup runs elsewhere too:

- **With an existing configuration.** `--from` loads a `.env` so the agent starts from it: `docker run --rm -i -p 127.0.0.1:8080:8080 micahparks/emailauthn setup --from - < .env`. Names that are not settings of this version are left out, and setup prints them.
- **On a server.** Start setup there and forward its port to your machine: `ssh -L 8080:127.0.0.1:8080 <server>`. The agent on your machine then uses the command setup printed, as above.
- **On another port.** `-p 127.0.0.1:9090:8080` with `docker run`, or `--listen 127.0.0.1:9090` with the binary; the URL changes with it. In the image, setup still prints port 8080, the port inside the container: use the one you published.
- **Under another name.** A request whose `Host` is not on your machine is refused. `--allow-host setup.internal` lets one more name through, for a proxy you run in front of setup. Whoever reaches that name still needs the token to build files or read what `--from` loaded.

### What the agent does

1. Reads the version, every setting and what it means at this version, the three licenses, and the deployment targets.
2. Shows you the three licenses and lets you choose. It never chooses for you. For the Commercial license it needs your license key, which setup verifies on your machine and reads back: the licensee, and the date its updates end. Without a key yet, start on the Free Trial.
3. Asks whether this is local mode on your machine or an instance that sends email. For an instance that sends email: manual or infrastructure as code, and for infrastructure as code which deployment files you want; the public URL and TLS; the database; how the dashboard sends its own email; the instance admins; and the security log.
4. Validates the draft as the server would read it, and asks you for what only you know until nothing is left.
5. Builds the files and writes each one in the directory you choose. A file that holds a secret gets mode 0600.
6. Tells you the next steps, in order.

Setup writes nothing and keeps nothing. Each build generates new secrets, such as the encryption key, and the build is the only copy of them: keep the files the agent wrote.

> **Warning:** Through the agent, the secrets setup generates and the ones you give it,
> such as your email provider's API key, pass through the agent and its model
> provider. When they must not, use the setup page instead, at the link setup
> prints: it builds the same files in your browser.

### Tools

| Tool             | Does                                                                                                                                                                                                                                                                         |
| ---------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `get_setup`      | The version, its image, every setting with its meaning, options, default, and whether it is a secret, the three licenses, the deployment targets, today's date, and the draft to start from: empty, or what `--from` loaded.                                                 |
| `choose_license` | Records the license you chose and returns the settings it sets. It verifies a license key offline and returns its licensee and update end date, and refuses a key that does not verify or a Free Trial that has ended.                                                       |
| `read_license`   | The full text of a license: `commercial`, `community`, or `free-trial`.                                                                                                                                                                                                      |
| `validate_draft` | Every problem with a draft, each naming the setting or choice it is about. Its input describes each setting at this version.                                                                                                                                                 |
| `build_files`    | The files, every value they set with the secrets and generated values marked, and the next steps. With `bootstrap_token`, also a [bootstrap token](https://emailauthn.com/docs/self-hosting/bootstrap-token.md) and a starter Terraform file that creates the first project. |

Every tool only reads: none changes anything on your machine or keeps what it was given.

## Configuration

A self-hosted instance is configured with environment variables, and with nothing else: every setting is an `EMAILAUTHN_*` variable, read once when the server starts. There is no config file, and the server never writes a setting. With the Compose setup the variables are in `.env`.

### What an instance needs

An instance that sends email does not start without these. Everything else has a default.

| Setting                               | Variable                                                                                                                                         |
| ------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------ |
| Where it is reached                   | `EMAILAUTHN_PUBLIC_URL`, such as `https://auth.example.com`                                                                                      |
| Who administers it                    | `EMAILAUTHN_ADMINS`, your address: see [First sign-in](https://emailauthn.com/docs/self-hosting/first-sign-in.md)                                |
| Its database                          | `EMAILAUTHN_DATABASE_URL`, which the Compose file sets from `POSTGRES_PASSWORD`                                                                  |
| Its encryption key                    | `EMAILAUTHN_ENCRYPTION_KEYS`, from `openssl rand -base64 32`: see [Encryption keys](https://emailauthn.com/docs/self-hosting/encryption-keys.md) |
| A license                             | `EMAILAUTHN_LICENSE_FREE`, or `EMAILAUTHN_LICENSE_KEY`: see [Licenses](https://emailauthn.com/docs/self-hosting/licenses.md)                     |
| How the dashboard sends its own email | `EMAILAUTHN_SYSTEM_EMAIL_KIND` and that provider's settings                                                                                      |

[Local mode](https://emailauthn.com/docs/self-hosting/quickstart.md#local-mode), `EMAILAUTHN_MODE=local`, needs only the first and the third: it is for trying EmailAuthn on your own machine, and it sends no email.

`emailauthn setup` asks for each of these, generates the encryption key, checks every value as the server reads it, and writes the files that run the instance: see [Build your files with setup](https://emailauthn.com/docs/self-hosting/quickstart.md#build-your-files-with-setup).

### How settings are read

- **Once, at start.** To change a setting, change the variable and restart the server. The dashboard shows the license and whether the MCP server is on, and changes neither.
- **An empty variable is unset.** A line such as `EMAILAUTHN_LICENSE_KEY=` in `.env` is the same as leaving it out.
- **A setting that does not read stops the server at start,** with one line that names every problem, `emailauthn check`, and the command that starts setup. Nothing is guessed, and the server generates nothing for you.
- **A name the server does not know is ignored with a warning** in the log, so a misspelled variable does not go unnoticed. The names Kubernetes adds for a Service called `emailauthn`, such as `EMAILAUTHN_SERVICE_HOST` and `EMAILAUTHN_PORT_8080_TCP`, are skipped without one.

#### Secrets from files

Each secret can come from a file instead: set `<NAME>_FILE` to a path, and the server reads the value from that file, as the official PostgreSQL image does with `POSTGRES_PASSWORD_FILE`. This is how Docker and Kubernetes secrets, Vault Agent, and the Secrets Store CSI driver deliver a value, and it keeps the secret out of `docker inspect`.

```sh
EMAILAUTHN_DATABASE_URL_FILE=/run/secrets/database_url
EMAILAUTHN_ENCRYPTION_KEYS_FILE=/run/secrets/encryption_keys
```

The file holds exactly what the variable would, and a trailing newline is ignored. Setting both the variable and its `_FILE` stops the server at start. The table below marks each secret.

#### Checking a configuration

`emailauthn check` reports every problem at once and changes nothing: the variables, whether the database is reachable and which schema version it holds, whether the encryption keys open what the database holds, whether the license verifies, and whether the system email settings are complete. It exits with a non-zero status if it finds any problem.

```sh
docker compose run --rm emailauthn check
```

```text
ok       configuration: every setting reads, for https://auth.example.com
ok       database: reachable, at schema version 0, this build's
ok       encryption keys: 14 sealed values open; new values are sealed by key "3a9f1c2e"
ok       license: the Hypoxia Community License
ok       system email: the smtp settings are complete; nothing was sent (--send-test <address> sends one email)
no problems
```

It sends no email unless you ask: `emailauthn check --send-test you@example.com` sends one test email with the system email settings.

### Every setting

| Variable                                          | Default                     |                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| ------------------------------------------------- | --------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `EMAILAUTHN_PUBLIC_URL`                           | required                    | Where browsers and SDKs reach the instance, as `https://host` with no path. The API is this plus `/api`, and it is part of every project's token issuer and OpenID Connect endpoints, the dashboard's sign-in links, and logo URLs. Every replica must use the same value, or one replica refuses the tokens another signed.                                                                                                                                                                                                   |
| `EMAILAUTHN_ADMINS`                               | required outside local mode | The instance admins: email addresses, separated by commas. Each may always sign in to the dashboard, and only this list makes an account an instance admin; it is applied at every start. In local mode, unset is `admin@example.com`. See [First sign-in](https://emailauthn.com/docs/self-hosting/first-sign-in.md).                                                                                                                                                                                                         |
| `EMAILAUTHN_DATABASE_URL`                         | required                    | A PostgreSQL connection URL: `postgres://user:password@host:5432/database`. A secret: `EMAILAUTHN_DATABASE_URL_FILE` reads it from a file.                                                                                                                                                                                                                                                                                                                                                                                     |
| `EMAILAUTHN_ENCRYPTION_KEYS`                      | required outside local mode | The keys that encrypt the secrets in the database, separated by commas, the current one first. A key is 32 bytes of base64, such as `openssl rand -base64 32` prints, alone or as `id:key`. In local mode, unset is a built-in key that protects nothing. See [Encryption keys](https://emailauthn.com/docs/self-hosting/encryption-keys.md). A secret: `EMAILAUTHN_ENCRYPTION_KEYS_FILE` reads it from a file.                                                                                                                |
| `EMAILAUTHN_MODE`                                 |                             | `local` runs [local mode](https://emailauthn.com/docs/self-hosting/quickstart.md#local-mode): every email is written to the log and none is sent, for trying EmailAuthn on your own machine. It needs a public URL on `localhost`, a `*.localhost` name, or a loopback address. Leave it unset for an instance that sends email.                                                                                                                                                                                               |
| `EMAILAUTHN_LICENSE_FREE`                         |                             | A free license: `community` or `free-trial`, for whoever it covers. Outside local mode, this or a license key is required. See [Licenses](https://emailauthn.com/docs/self-hosting/licenses.md#who-needs-a-license).                                                                                                                                                                                                                                                                                                           |
| `EMAILAUTHN_LICENSE_TRIAL_START`                  |                             | The date Free Trial started, in UTC, such as `2026-11-19`. Required with `free-trial`, which covers 31 days from it.                                                                                                                                                                                                                                                                                                                                                                                                           |
| `EMAILAUTHN_LICENSE_KEY`                          |                             | A license key bought at emailauthn.com, which grants the Hypoxia Commercial License. It wins over a free license. A key that does not verify stops the server at start. See [Licenses](https://emailauthn.com/docs/self-hosting/licenses.md). A secret: `EMAILAUTHN_LICENSE_KEY_FILE` reads it from a file.                                                                                                                                                                                                                    |
| `EMAILAUTHN_SYSTEM_EMAIL_KIND`                    |                             | How the dashboard sends its own email (sign-in codes, invitations): `smtp`, `resend`, `ses`, `mailgun`, `sendgrid`, or `postmark`. Required outside local mode.                                                                                                                                                                                                                                                                                                                                                                |
| `EMAILAUTHN_SYSTEM_EMAIL_FROM_ADDRESS`            |                             | The from address of the dashboard's email. Required with a kind.                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| `EMAILAUTHN_SYSTEM_EMAIL_FROM_NAME`               |                             | The from name.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| `EMAILAUTHN_SYSTEM_EMAIL_REPLY_TO`                |                             | A reply-to address.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| `EMAILAUTHN_SYSTEM_EMAIL_SMTP_HOST`               |                             | For `smtp`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| `EMAILAUTHN_SYSTEM_EMAIL_SMTP_PORT`               |                             | For `smtp`: 1 to 65535.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| `EMAILAUTHN_SYSTEM_EMAIL_SMTP_USERNAME`           |                             | For `smtp`. Optional.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| `EMAILAUTHN_SYSTEM_EMAIL_SMTP_PASSWORD`           |                             | For `smtp`. Optional. A secret: `EMAILAUTHN_SYSTEM_EMAIL_SMTP_PASSWORD_FILE` reads it from a file.                                                                                                                                                                                                                                                                                                                                                                                                                             |
| `EMAILAUTHN_SYSTEM_EMAIL_SMTP_SECURITY`           | `starttls`                  | For `smtp`: `starttls`, `tls`, or `none`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| `EMAILAUTHN_SYSTEM_EMAIL_RESEND_API_KEY`          |                             | For `resend`. A secret: `EMAILAUTHN_SYSTEM_EMAIL_RESEND_API_KEY_FILE` reads it from a file.                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| `EMAILAUTHN_SYSTEM_EMAIL_SES_REGION`              |                             | For `ses`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| `EMAILAUTHN_SYSTEM_EMAIL_SES_ACCESS_KEY_ID`       |                             | For `ses`. Leave both keys unset to use the default AWS credential chain (environment, shared config, instance role). Only the system email can: a project's own SES provider needs its own keys.                                                                                                                                                                                                                                                                                                                              |
| `EMAILAUTHN_SYSTEM_EMAIL_SES_SECRET_ACCESS_KEY`   |                             | For `ses`. A secret: `EMAILAUTHN_SYSTEM_EMAIL_SES_SECRET_ACCESS_KEY_FILE` reads it from a file.                                                                                                                                                                                                                                                                                                                                                                                                                                |
| `EMAILAUTHN_SYSTEM_EMAIL_SES_CONFIGURATION_SET`   |                             | For `ses`. Optional.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| `EMAILAUTHN_SYSTEM_EMAIL_MAILGUN_API_KEY`         |                             | For `mailgun`. A secret: `EMAILAUTHN_SYSTEM_EMAIL_MAILGUN_API_KEY_FILE` reads it from a file.                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| `EMAILAUTHN_SYSTEM_EMAIL_MAILGUN_DOMAIN`          |                             | For `mailgun`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| `EMAILAUTHN_SYSTEM_EMAIL_MAILGUN_REGION`          | `us`                        | For `mailgun`: `us` or `eu`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| `EMAILAUTHN_SYSTEM_EMAIL_SENDGRID_API_KEY`        |                             | For `sendgrid`. A secret: `EMAILAUTHN_SYSTEM_EMAIL_SENDGRID_API_KEY_FILE` reads it from a file.                                                                                                                                                                                                                                                                                                                                                                                                                                |
| `EMAILAUTHN_SYSTEM_EMAIL_POSTMARK_SERVER_TOKEN`   |                             | For `postmark`. A secret: `EMAILAUTHN_SYSTEM_EMAIL_POSTMARK_SERVER_TOKEN_FILE` reads it from a file.                                                                                                                                                                                                                                                                                                                                                                                                                           |
| `EMAILAUTHN_SYSTEM_EMAIL_POSTMARK_MESSAGE_STREAM` | `outbound`                  | For `postmark`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| `EMAILAUTHN_CAPTCHA_PROVIDER`                     | `none`                      | A CAPTCHA on the dashboard's own sign-in page: `turnstile`, `recaptcha`, or `hcaptcha`. This is not the per-project CAPTCHA for your users, which is set in the dashboard.                                                                                                                                                                                                                                                                                                                                                     |
| `EMAILAUTHN_CAPTCHA_SITE_KEY`                     |                             | The site key for that provider.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| `EMAILAUTHN_CAPTCHA_SECRET`                       |                             | The secret key for that provider. A secret: `EMAILAUTHN_CAPTCHA_SECRET_FILE` reads it from a file.                                                                                                                                                                                                                                                                                                                                                                                                                             |
| `EMAILAUTHN_CLIENT_IP_HEADER`                     |                             | The header your reverse proxy sets with the client's address, such as `X-Forwarded-For`. The rightmost address in it is used. Unset uses the connection's address.                                                                                                                                                                                                                                                                                                                                                             |
| `EMAILAUTHN_METRICS_TOKEN`                        |                             | A bearer token that unlocks [`/api/metrics`](https://emailauthn.com/docs/self-hosting/metrics.md#prometheus-metrics). Unset disables the endpoint. A secret: `EMAILAUTHN_METRICS_TOKEN_FILE` reads it from a file.                                                                                                                                                                                                                                                                                                             |
| `EMAILAUTHN_BOOTSTRAP_TOKEN_SHA256`               |                             | The SHA-256, in hex, of a [bootstrap token](https://emailauthn.com/docs/self-hosting/bootstrap-token.md), as `emailauthn token generate` prints it beside the token. Not a secret. While it is set, the token acts as an instance admin through the management API only, so a script or Terraform can create the first projects, keys, and invitations before anyone signs in. Unset it once an instance admin has signed in.                                                                                                  |
| `EMAILAUTHN_MCP_ENABLED`                          | `false`                     | `true` serves the [MCP server](https://emailauthn.com/docs/manage/mcp.md) at `/mcp`, so coding agents can connect as a dashboard account. The dashboard's Instance page shows whether it is on.                                                                                                                                                                                                                                                                                                                                |
| `EMAILAUTHN_MCP_ALLOW_PRIVATE_CLIENTS`            | `false`                     | Lets the [MCP server](https://emailauthn.com/docs/manage/mcp.md) fetch an agent's metadata document and keys from a private address, for an agent platform inside your network. Anyone who can reach the server can make it fetch a URL they name, so leave it off unless you need it.                                                                                                                                                                                                                                         |
| `EMAILAUTHN_ADMIN_MFA`                            | `optional`                  | A second factor at dashboard sign-in: `off`; `optional`, where an account that has an authenticator app is asked for a code from it; or `required`, where every account sets up an authenticator app at its next sign-in and is given recovery codes. Applied at every start. See [First sign-in](https://emailauthn.com/docs/self-hosting/first-sign-in.md#passwords-and-a-second-factor).                                                                                                                                    |
| `EMAILAUTHN_ADMIN_PASSWORD`                       | `false`                     | `true` lets dashboard accounts sign in with a password as well as an emailed code. An account gets a password by resetting it from the sign-in page. Applied at every start.                                                                                                                                                                                                                                                                                                                                                   |
| `EMAILAUTHN_SOCIAL_ALLOW_PRIVATE_ISSUERS`         | `false`                     | Lets a [generic OpenID Connect](https://emailauthn.com/docs/sign-in/social/oidc.md) or self-managed GitLab sign-in provider live at an address that is not public (private, loopback, link-local, shared, or another special-purpose range), and over `http://`. Off, its discovery document, token endpoint, keys, and issuer must be public and `https`. Anyone who can add a sign-in provider to a project can make the server fetch a URL they name, so leave it off unless your identity provider is inside your network. |
| `EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_URL`          |                             | Sends every security event of every project, and of the instance, to this URL as a signed POST, for a SIEM or log pipeline. A failed delivery is retried on the same schedule as a project's webhooks, so events can arrive out of order. See [Export and stream events](https://emailauthn.com/docs/security/export-and-streaming.md). A secret: `EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_URL_FILE` reads it from a file.                                                                                                          |
| `EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_SECRET`       |                             | The secret that signs each delivery to the security event webhook, at least 32 characters, such as `openssl rand -hex 32` prints. Required with the webhook URL, and refused without it. A secret: `EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_SECRET_FILE` reads it from a file.                                                                                                                                                                                                                                                      |
| `EMAILAUTHN_SECURITY_EVENTS_STDOUT`               | `false`                     | `true` writes every security event to standard output as one JSON line with the message `security_event`, beside the server log, for a log collector to pick up. Each replica writes the events it recorded.                                                                                                                                                                                                                                                                                                                   |
| `EMAILAUTHN_SECURITY_EVENT_RETENTION_DAYS`        | `365`                       | How many days security events are kept, from 30 to 36500. Older events are deleted as they pass it; export or stream them first if you keep them longer.                                                                                                                                                                                                                                                                                                                                                                       |
| `EMAILAUTHN_LISTEN`                               | `:8080`                     | The address the server listens on, such as `127.0.0.1:8080`. `emailauthn healthcheck` reads it too.                                                                                                                                                                                                                                                                                                                                                                                                                            |
| `EMAILAUTHN_LOG_LEVEL`                            | `info`                      | `debug`, `info`, `warn`, or `error`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| `EMAILAUTHN_LOG_FORMAT`                           | `json`                      | `json`, or `text` for reading in a terminal.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| `EMAILAUTHN_DATABASE_MAX_CONNS`                   | `20`                        | The most connections the server opens to PostgreSQL.                                                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| `EMAILAUTHN_SHUTDOWN_GRACE`                       | `20s`                       | How long requests in flight, then the sign-in emails they left to send, get to finish on shutdown, as a duration such as `30s`.                                                                                                                                                                                                                                                                                                                                                                                                |

`EMAILAUTHN_ENCRYPTION_KEYS` and `EMAILAUTHN_ADMINS` are lists, separated by commas. Each provider of the dashboard's own email reads only its own `EMAILAUTHN_SYSTEM_EMAIL_*` variables.

### Optional features

| To                                                                       | Set                                                                                                                              | See                                                                                      |
| ------------------------------------------------------------------------ | -------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------- |
| Provision the instance from a script or Terraform before anyone signs in | `EMAILAUTHN_BOOTSTRAP_TOKEN_SHA256`                                                                                              | [Bootstrap token](https://emailauthn.com/docs/self-hosting/bootstrap-token.md)           |
| Send every security event to a SIEM or log pipeline                      | `EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_URL` and `EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_SECRET`, or `EMAILAUTHN_SECURITY_EVENTS_STDOUT` | [Export and stream events](https://emailauthn.com/docs/security/export-and-streaming.md) |
| Keep security events longer or shorter than a year                       | `EMAILAUTHN_SECURITY_EVENT_RETENTION_DAYS`                                                                                       | [Security log](https://emailauthn.com/docs/security/security-log.md)                     |
| Ask dashboard accounts for a second factor, or let them use a password   | `EMAILAUTHN_ADMIN_MFA`, `EMAILAUTHN_ADMIN_PASSWORD`                                                                              | [First sign-in](https://emailauthn.com/docs/self-hosting/first-sign-in.md)               |
| Let coding agents work in the dashboard                                  | `EMAILAUTHN_MCP_ENABLED`                                                                                                         | [MCP server](https://emailauthn.com/docs/manage/mcp.md)                                  |
| Scrape Prometheus metrics                                                | `EMAILAUTHN_METRICS_TOKEN`                                                                                                       | [Metrics and health](https://emailauthn.com/docs/self-hosting/metrics.md)                |
| See real client addresses behind a proxy                                 | `EMAILAUTHN_CLIENT_IP_HEADER`                                                                                                    | [Reverse proxy](https://emailauthn.com/docs/self-hosting/reverse-proxy.md)               |

### What is not configured here

Everything about a project is set in the dashboard or through the management API, and stored in the database: the sign-in policy (including the password breach check), social providers, email providers, email design, abuse rules and CAPTCHA, API keys, redirect URIs, webhooks, groups, signing keys, and OpenID Connect clients. Moving an instance means moving the database and these variables.

## Encryption keys

A self-hosted instance encrypts the secrets it stores with keys you supply: signing keys, provider credentials, password hashes, authenticator secrets, and more. The database alone is not enough to read them, and it is not enough to restore them either. The server never generates a key and never writes one down: an instance that sends email does not start without `EMAILAUTHN_ENCRYPTION_KEYS`.

### What the keys protect

| Stored in the database                                                                                      | Protection             |
| ----------------------------------------------------------------------------------------------------------- | ---------------------- |
| Signing keys (the private keys that sign access tokens and ID tokens)                                       | encrypted              |
| Each session's refresh secret                                                                               | encrypted              |
| Password hashes: each argon2id hash, or an imported hash until the user's next password sign-in replaces it | hashed, then encrypted |
| Authenticator app (TOTP) secrets                                                                            | encrypted              |
| Social providers' client secrets, and Apple's private key                                                   | encrypted              |
| Email provider credentials                                                                                  | encrypted              |
| CAPTCHA secrets                                                                                             | encrypted              |
| Webhook signing secrets, the instance's security event webhook included                                     | encrypted              |
| Each connected agent's token secret (the MCP server)                                                        | encrypted              |
| The first response of a management API create sent with a `request_id`, kept 24 hours                       | encrypted              |
| A social sign-in in progress, for the sign-in's 30 minutes                                                  | encrypted              |
| One-time codes and sign-in flow tokens                                                                      | stored as a keyed hash |

Encryption is AES-256-GCM. Each value is bound to its purpose, so a value encrypted as one kind of secret cannot be decrypted as another.

API keys, personal access tokens, link tokens, recovery codes, the hosted page's single sign-on cookies, and OpenID Connect client secrets are not encrypted. They are stored as one-way hashes and cannot be recovered by anyone. The bootstrap token is not stored at all: the server holds only the digest you configure.

### The keyring

`EMAILAUTHN_ENCRYPTION_KEYS` is one key, or a comma-separated list of them.

```bash
openssl rand -base64 32
```

```dotenv
EMAILAUTHN_ENCRYPTION_KEYS=q83vEjRWeJCrze8SNFZ4kKvN7xI0VniQq83vEjRWeJA=
```

- A **key** is 32 random bytes, base64-encoded, as the command above prints. A value from a platform's secret generator works as long as it is 32 bytes of base64.
- Each key has an **ID**, stored beside everything the key encrypts. A key written alone gets an ID derived from the key itself, eight hexadecimal digits such as `35939753`. To choose the ID, write `id:key`, such as `2026-11:q83v…`. An ID cannot contain a colon or a comma, cannot be `local`, and must never be reused for a different key.
- The **first** key is the current one: it encrypts everything written from now on. Every key in the list can decrypt.

The server refuses to start with a key that is not 32 bytes or an ID listed twice.

[Setup](https://emailauthn.com/docs/self-hosting/quickstart.md#build-your-files-with-setup) generates a key when it builds your files, unless you give it one.

To keep the keys out of the environment, set `EMAILAUTHN_ENCRYPTION_KEYS_FILE` to the path of a file that holds the same value: see [Secrets from files](https://emailauthn.com/docs/self-hosting/configuration.md#secrets-from-files).

> **Warning:** Store the keys outside the server and outside the database backup: in a
> password manager or a secrets manager. If you lose a key, everything it
> encrypted is gone.

### Local mode's key

[Local mode](https://emailauthn.com/docs/self-hosting/quickstart.md#local-mode) starts with no key set. It then encrypts with a key built into the server, with the ID `local`. That key is the same in every copy of EmailAuthn, so it protects nothing, which is why it is only ever used in local mode.

An instance that sends email refuses to start on a database local mode encrypted, and its error names the key `local`. Start an instance you keep on a new database. To keep the database instead, stop the server and drop what local mode encrypted, with your own key set:

```bash
docker compose run --rm emailauthn forget-key local
```

[Dropping an old key](#dropping-an-old-key) says what that deletes and replaces.

### Rotating

1. Generate a new key.

2. Put it **first** in the list and keep the old keys after it, each written exactly as before, so that it keeps its ID.

   ```dotenv
   EMAILAUTHN_ENCRYPTION_KEYS=Zm9yLWRvY3Mtb25seS1ub3QtYS1yZWFsLWtleS0wMDE=,q83vEjRWeJCrze8SNFZ4kKvN7xI0VniQq83vEjRWeJA=
   ```

3. Restart the server.

When it starts, the server encrypts everything stored under an older key again with the new one, in the background, then logs which older keys nothing needs anymore, by ID. It covers every kind in the table above but the stored create responses, the social sign-ins in progress, and the keyed hashes, none of which lives longer than a day:

```json
{"level":"INFO","msg":"re-sealed values under the current encryption key","current":"631eb471","resealed":42}
{"level":"INFO","msg":"older encryption keys","unused":["35939753"],"still_used":null}
```

### Dropping an old key

1. Wait for `older encryption keys` to list the key under `unused`. It is logged at every start while the list holds more than one key.
2. Wait 30 minutes more, or your longest challenge lifetime if you raised it past that. A sign-in in progress, and the one-time code it sent, are protected by the key that was current when it started, so a sign-in started before the rotation and finished after you drop the key fails, and the user starts again. A management API create retried with the same `request_id` within 24 hours of the drop is asked for a new ID.
3. Remove the key from the list and restart.

The server refuses to start while anything is encrypted with a key that is not in the list, and its error names the key. That happens when a key is dropped before step 1, or when an older backup is restored. Put the key back in the list after the current one, restart, and drop it once it is `unused`.

If the key is lost, what it encrypted is lost with it. Tell the server to forget it, with the instance stopped:

```bash
docker compose run --rm emailauthn forget-key 35939753
```

It deletes or replaces everything the key encrypted, in one transaction, and logs each project and endpoint it touched:

- Sessions and connected agents are deleted. Users sign in again; agents connect again.
- Passwords are deleted. Their users sign in another way, such as an emailed code, and set a new password with a reset.
- Authenticator apps (TOTP) are deleted. Their users set one up again; where multi-factor authentication is required, they do so at their next sign-in.
- Social providers' secrets are cleared, which turns those providers off. Enter each secret again in the dashboard.
- Email provider credentials are deleted, and CAPTCHA is turned off where its secret was lost. Enter them again in the dashboard.
- Webhook signing secrets are replaced with new ones that nobody has seen. Rotate each endpoint's secret in the dashboard and give the new one to its receiver. The instance's security event webhook takes its secret from `EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_SECRET` again at the next start.
- Signing keys are deleted, and a project whose active key was lost gets a new one at once. Tokens the old keys signed stop verifying, so signed-in users refresh or sign in again.

Then start the instance.

If a key leaks, rotate at once, wait for `unused`, and drop the leaked key.

### More than one replica

Every replica must have the same list, in the same order. Roll a new key out to all of them before any replica uses it as the current key: first add it at the end of the list everywhere, then move it to the front everywhere.

## First sign-in

The dashboard signs you in the same way EmailAuthn signs in your users: it runs EmailAuthn's own sign-in, in a project of the instance's own that no API can reach. By default that is a code or a link sent to your email address; two variables add a password and a second factor. Who may sign in, and who administers the instance, comes from one more.

### Who may sign in

An address may sign in to the dashboard when it is:

- an instance admin, listed in `EMAILAUTHN_ADMINS`,
- an account that already exists, or
- an address a member has invited to a project.

Any other address is shown the same "check your email" screen and is sent nothing. There is no open sign-up to the dashboard.

### Instance admins

`EMAILAUTHN_ADMINS` lists the instance admins by email address, separated by commas:

```dotenv
EMAILAUTHN_ADMINS=you@example.com,colleague@example.com
```

An **instance admin** creates projects, acts as an owner of every project, reads the security log of the instance and of every project on **Instance** > **Security**, and reads the dashboard's own email log on **System email**. The list is the only way to make one: nothing in the dashboard grants or removes it, and no account becomes one by signing in first.

The list is applied each time the server starts. An address you add becomes an instance admin at the next start; one you remove stops being an instance admin and keeps its account and its projects. An instance that sends email does not start without at least one.

### Sign in

1. Open your public URL. It redirects to the dashboard's sign-in page.
2. Enter an address from `EMAILAUTHN_ADMINS`.
3. Enter the code from the email, or follow its link.

The email is sent by the **system email**: the settings the dashboard uses for its own sign-in codes and invitations. It is separate from the email providers your projects use for their own users, and an instance that sends email does not start without it.

```dotenv
EMAILAUTHN_SYSTEM_EMAIL_KIND=smtp
EMAILAUTHN_SYSTEM_EMAIL_FROM_ADDRESS=auth@example.com
EMAILAUTHN_SYSTEM_EMAIL_FROM_NAME=Example
EMAILAUTHN_SYSTEM_EMAIL_SMTP_HOST=smtp.example.com
EMAILAUTHN_SYSTEM_EMAIL_SMTP_PORT=587
EMAILAUTHN_SYSTEM_EMAIL_SMTP_USERNAME=auth@example.com
EMAILAUTHN_SYSTEM_EMAIL_SMTP_PASSWORD=...
EMAILAUTHN_SYSTEM_EMAIL_SMTP_SECURITY=starttls
```

`KIND` can also be `resend`, `ses`, `mailgun`, `sendgrid`, or `postmark`, each with its own variables; [Configuration](https://emailauthn.com/docs/self-hosting/configuration.md#every-setting) lists them.

To find out whether the settings work before anyone needs a code, send yourself one email with them:

```bash
docker compose run --rm emailauthn check --send-test you@example.com
```

If a code never arrives, an instance admin can see each email the dashboard sent, and whether the provider accepted it, on the dashboard's **System email** page.

If the page refuses your requests, check that `EMAILAUTHN_PUBLIC_URL` is exactly the address in your browser's address bar, scheme included. The dashboard only accepts requests that come from its own public URL.

#### In local mode

[Local mode](https://emailauthn.com/docs/self-hosting/quickstart.md#local-mode) sends no email, so it needs no system email. The sign-in page has the instance admin's address filled in, `admin@example.com` unless you set `EMAILAUTHN_ADMINS`, and the code is written to the server's log:

```bash
docker compose logs emailauthn | grep 'email logged'
```

The log line carries the recipient, the subject, the code, the link, and the message text.

### Passwords and a second factor

Two variables set how dashboard accounts sign in. The server applies them at every start, and logs `dashboard sign-in policy changed to match EMAILAUTHN_ADMIN_MFA and EMAILAUTHN_ADMIN_PASSWORD` when they change something.

| Variable                    | Default    | What it does                                                                                                                                                                                                                                                                                                                                                                                     |
| --------------------------- | ---------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `EMAILAUTHN_ADMIN_PASSWORD` | `false`    | `true` lets an account sign in with a password instead of an emailed code. An account gets its password by resetting it from the sign-in page, which proves the address first.                                                                                                                                                                                                                   |
| `EMAILAUTHN_ADMIN_MFA`      | `optional` | `off` never asks for a second factor. `optional` asks an account for a code from its authenticator app when it has one, which it sets up on its [account page](https://emailauthn.com/docs/manage/dashboard.md#the-account-page). `required` asks every account, and one without an authenticator app sets one up at its next sign-in, scanning a QR code, and is shown ten recovery codes once. |

The dashboard has no passkeys. An emailed code is never a second factor, so with `required`, a stolen mailbox alone does not open the dashboard. An account that loses both its authenticator app and its recovery codes can sign in only while `EMAILAUTHN_ADMIN_MFA` is `off`.

### Without signing in

To create the first projects, keys, and invitations from a script or Terraform before anyone signs in, use a [bootstrap token](https://emailauthn.com/docs/self-hosting/bootstrap-token.md). It acts as an instance admin through the management API only, never in the dashboard.

### Then

1. On **Projects**, create a project with **New project**. Only an instance admin can.
2. Invite your team from the project's **Team** page, each with a role: owner, admin, developer, or viewer. Each invitation is emailed by the system email, and lets its address sign in. See [Roles and members](https://emailauthn.com/docs/manage/roles.md).
3. Follow the [Quickstart](https://emailauthn.com/docs/quickstart.md), using your instance's `/api` as the base URL. Until the project has an email provider, its email is captured in the project's **Email log** and nothing is sent.
4. Connect an [email provider](https://emailauthn.com/docs/manage/email-providers.md) to the project before real users sign in.

`EMAILAUTHN_CAPTCHA_PROVIDER` can put a CAPTCHA on the dashboard's sign-in page.

## Bootstrap token

The bootstrap token lets a script set up a new instance before anyone has signed in: create the first projects, connect their email providers, and invite their owners, from CI or [Terraform](https://emailauthn.com/docs/manage/terraform.md). It acts as an instance admin through the [management API](https://emailauthn.com/docs/manage/management-api.md), and you retire it once a person has signed in to the dashboard.

You do not need it to start an instance. An address in `EMAILAUTHN_ADMINS` signs in to the dashboard without it; see [First sign-in](https://emailauthn.com/docs/self-hosting/first-sign-in.md).

### Generate it

The binary prints a new token and its SHA-256 digest. It needs no configuration and no database:

```bash
emailauthn token generate
```

With Docker Compose, from the directory that holds your `compose.yaml`:

```bash
docker compose run --rm --no-deps emailauthn token generate
```

```text
token:  ea_bt_…
sha256: 3f1c…

Set EMAILAUTHN_BOOTSTRAP_TOKEN_SHA256=3f1c… and send the token as `Authorization: Bearer` to the management API. Unset it once an instance admin has signed in.
```

The token is a secret: give it to the script that needs it, through your CI's secret store, and nowhere else. EmailAuthn never stores it.

[Setup](https://emailauthn.com/docs/self-hosting/quickstart.md#build-your-files-with-setup) can make one for you: with its bootstrap token switch on, the files it builds set `EMAILAUTHN_BOOTSTRAP_TOKEN_SHA256`, and `terraform/provider.env` holds the token beside a starter `terraform/main.tf` that creates the first project. Each build makes a new token.

### Configure the instance

Set the digest, the 64 hexadecimal characters on the `sha256` line, and restart the server:

```text
EMAILAUTHN_BOOTSTRAP_TOKEN_SHA256=3f1c…
```

The digest is not a secret. It is the hash of 256 random bits, so it reveals nothing about the token, and it is safe in a `.env` file, a Compose file, or a Kubernetes ConfigMap. A value that is not 64 hexadecimal characters stops the server at start with an error. [Configuration](https://emailauthn.com/docs/self-hosting/configuration.md#every-setting) lists it with the rest.

While the variable is unset, every `ea_bt_…` token is refused with `TOKEN_INVALID`.

### What it may do

Send the token as `Authorization: Bearer ea_bt_…` to the management API. It acts as an instance admin, so it may do everything an instance admin may: create projects, act as an owner of every project, list and delete accounts, and read the instance's security events.

It works only on the management API:

- The dashboard does not accept it. Nobody can sign in with it.
- The [MCP server](https://emailauthn.com/docs/manage/mcp.md) does not accept it.
- It cannot create personal access tokens. Only a person signed in to the dashboard creates one.
- It has no address of its own, so a test email sent with it must name a recipient in `to`.

### What it leaves behind

Every call the token makes, a read or a change, writes a `bootstrap token used` line to the server's log at the info level, with the method it called as `procedure` and the caller's address as `ip`:

```json
{"time":"2026-12-12T15:04:05.123Z","level":"INFO","msg":"bootstrap token used","procedure":"/emailauthn.admin.v1.ProjectService/CreateProject","ip":"203.0.113.7"}
```

Every change it makes is a security event with the actor kind `bootstrap_token`, the label `bootstrap`, and the source `admin_api`, in the project's security log or, for an instance change, the instance's own. An API key it creates names `bootstrap` as its creator, and an invitation it sends reads "An administrator invited you".

### A first script

Creating a project returns the project with its first secret key and its first publishable key. The secret is returned only in this response, so store it as the script runs. A `requestId` makes a retry return the same response instead of creating a second project.

```bash
export EMAILAUTHN_ENDPOINT=https://auth.example.com/api
export EMAILAUTHN_TOKEN=ea_bt_…

curl -sS "$EMAILAUTHN_ENDPOINT/emailauthn.admin.v1.ProjectService/CreateProject" \
  -H "Authorization: Bearer $EMAILAUTHN_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{
    "project": {
      "displayName": "Acme",
      "redirectUris": ["https://app.example.com/auth/callback"]
    },
    "requestId": "acme-initial-project"
  }'
```

The response's `project.name` names the project for every later call, and `secretKey.secret` is the key your backend uses. Then invite the person who will own it, who signs in to the dashboard with that address:

```bash
curl -sS "$EMAILAUTHN_ENDPOINT/emailauthn.admin.v1.MemberService/CreateInvitation" \
  -H "Authorization: Bearer $EMAILAUTHN_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{
    "parent": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859",
    "invitation": {
      "email": "owner@example.com",
      "role": "MEMBER_ROLE_OWNER"
    },
    "requestId": "acme-initial-owner"
  }'
```

The invitation is sent through the system email, so the instance needs its system email configured to deliver it. [Management API](https://emailauthn.com/docs/manage/management-api.md#examples) has more examples.

### With Terraform

The [Terraform provider](https://emailauthn.com/docs/manage/terraform.md#install), once you have built it, takes the token from the environment:

```bash
export EMAILAUTHN_ENDPOINT=https://auth.example.com/api
export EMAILAUTHN_TOKEN=ea_bt_…
terraform apply
```

After you retire the token, switch `EMAILAUTHN_TOKEN` to a personal access token of an account that is an instance admin, or an owner of the projects the configuration manages.

### Retire it

Once an instance admin has signed in to the dashboard, unset `EMAILAUTHN_BOOTSTRAP_TOKEN_SHA256` and restart the server. The token stops working at once, and everything it created stays.

While the variable is set, the dashboard asks every instance admin to unset it. From then on, use [personal access tokens](https://emailauthn.com/docs/manage/management-api.md#personal-access-tokens): each acts as one person, can be read-only, can expire, and can be revoked on its own.

To replace a token that may have leaked without retiring it, generate a new one, set its digest, and restart. The old token stops working.

## Licenses

A self-hosted instance has every feature under any license. It runs under one of two free licenses if one covers you, or under the commercial license a license key grants. You choose with an environment variable, and the dashboard shows the choice.

### Who needs a license

EmailAuthn's source is available under two licenses, and you may use it under whichever covers you:

- **[Hypoxia Community License 1.0.0](https://github.com/MicahParks/emailauthn/blob/main/LICENSES/LicenseRef-Hypoxia-Community-1.0.0.md)**: any noncommercial purpose, such as personal use with no anticipated commercial application (a hobby project, study, or research), and use by a charity, school, public research organization, public safety or health organization, environmental protection organization, or government institution of any size. It also covers use for the benefit of a company with fewer than 100 individuals working as employees and independent contractors, and less than 1,000,000 USD (2019) in total revenue in the prior tax year, adjusted for inflation by the US consumer price index. A company counts every organization it controls, is controlled by, or shares control with. You may change EmailAuthn, but not give copies to others, or provide others any product that competes with it: one marketed as a substitute for EmailAuthn, even for free.
- **[PolyForm Free Trial 1.0.0](https://polyformproject.org/licenses/free-trial/1.0.0)**: evaluating whether EmailAuthn suits a particular application, for less than 32 consecutive calendar days, without giving copies to others.

Anyone neither covers buys a license key. The license texts govern: the repository's `LICENSE.md` and `LICENSES/` have them, and the dashboard shows each one in full.

#### The APIs' schemas and the SDKs

The schemas of both APIs are licensed under the [Apache License 2.0](https://www.apache.org/licenses/LICENSE-2.0) instead: `proto/emailauthn/v1/`, the product API's, and `proto/emailauthn/admin/v1/`, the management API's. So are `clients/`, which generates the SDKs, the SDKs themselves, the OpenAPI document an instance serves, and code you generate from these schemas. Your application can use an SDK, or a client you generate, under Apache-2.0; the instance it calls is licensed as on the rest of this page.

#### Builds

The Docker image and the Linux binaries of each [release](https://github.com/MicahParks/emailauthn/releases) come only under the [Hypoxia Builds License 1.0.0](https://github.com/MicahParks/emailauthn/blob/main/LICENSES/LicenseRef-Hypoxia-Builds-1.0.0.md), on top of the license you use. You may install, run, and copy them for anything your license permits, and give unchanged copies to anyone it lets you give copies to. You may not change a build or take any part out of one: to change EmailAuthn, change its source code and build it yourself, with your own Font Awesome Pro and Web Awesome Pro subscriptions.

### Choose a license

The license is a setting like any other: an environment variable, read when the server starts. A free license is one line:

```dotenv
EMAILAUTHN_LICENSE_FREE=community
```

The values are `community` and `free-trial`. To change the license, change the variable and restart the server. An instance that sends email does not start until it has a free license or a license key; [local mode](https://emailauthn.com/docs/self-hosting/quickstart.md#local-mode) runs without one, so that trying EmailAuthn asks nothing of you first.

A badge at the top of every dashboard page names the free license: "Community" or "Free Trial until Dec 19". It opens the license's summary and full text, and says which variable sets it. In local mode with no license set it reads "Local mode: no license set". It then opens both free licenses, and says that the instance needs a license once it leaves local mode and which variables choose one. The dashboard does not change the license. A key that covers the version you run removes the badge.

#### Free Trial

Free Trial covers 31 calendar days from the day you start evaluating, counted in UTC: started on November 19, it covers through December 19. Set the start beside the license, and leave it as it is for as long as you use Free Trial:

```dotenv
EMAILAUTHN_LICENSE_FREE=free-trial
EMAILAUTHN_LICENSE_TRIAL_START=2026-11-19
```

The server does not start with `free-trial` and no start date. When Free Trial ends, nothing stops: the badge reads "Free Trial ended", and the server logs a warning at each start until you set another license.

### Buy a license key

A license key costs $500 at [emailauthn.com/buy](https://emailauthn.com/buy) and grants the [Hypoxia Commercial License 1.0.0](https://github.com/MicahParks/emailauthn/blob/main/LICENSES/LicenseRef-Hypoxia-Commercial-1.0.0.md). It names a **licensee**: the organization or person it is for. In short, and the license text governs:

- **Forever, with a year of updates.** The license never expires. It covers every version of EmailAuthn released before the key's **update end date**, one year after purchase.
- **Every instance the licensee runs**: production, staging, and each replica. There are no seats.
- **Your own purposes.** You may use EmailAuthn and change its source code, including as the sign-in for your own product: your users signing in to it is your use. The builds emailauthn.com provides stay unchanged, under the Builds License above.
- **Not for others.** You may not give or sell a copy to anyone the license does not cover, host EmailAuthn for another organization, resell it or offer it as a service, or use it to build a product that competes with it.
- **Who it covers.** A key naming an organization covers the legal entity it names, with its employees and contractors, but not its parent, subsidiaries, or sister companies. A key naming a person covers that person alone.
- **Transfer.** Only with the business: to a successor that takes over all or most of it, or the part that uses EmailAuthn.
- **Payment.** The license exists only if the price was paid and not refunded or reversed. If the payment fails, or is refunded or reversed, there is no license, even though the key still verifies.

#### Renewing

A renewal is a new key, also $500, whose updates end one year after it is bought. Set it as below; it replaces the old one.

Without a renewal, the versions you have stay licensed forever. A version released on or after your update end date shows the badge "Updates ended Nov 19, 2027": a reminder to renew, or to run a version released before that date. Nothing stops.

### The license key

A license key is one line of text:

```text
EMAILAUTHN-1.<payload>.<signature>
```

The payload names the license's ID, the licensee, the time it was issued, and the update end date. The signature is Ed25519. A key without an update end date is not valid.

### Install it

Set the key, and restart the server:

```dotenv
EMAILAUTHN_LICENSE_KEY=EMAILAUTHN-1.<payload>.<signature>
```

A key wins over a free license, so you can leave `EMAILAUTHN_LICENSE_FREE` set or remove it. The key is a secret setting: `EMAILAUTHN_LICENSE_KEY_FILE` reads it from a file instead.

A key that does not verify stops the server at start, with a message naming the variable: a mistyped key is caught on the day it is installed. `docker compose run --rm emailauthn check` verifies the key without starting the server.

Once installed, the badge is gone, and the **License** section of the dashboard's **Instance** page shows the licensee, the update end date, the issue date, and the license ID.

### Offline verification

EmailAuthn signs each key, and every build of the server carries the public key that verifies it, the date that version was released, and the list of [revoked keys](#revoked-keys). The check happens inside your server:

- No request is made to emailauthn.com, when the server starts or afterwards.
- No setting changes which public key is trusted.
- An [air-gapped](https://emailauthn.com/docs/self-hosting/air-gapped.md) instance is licensed the same way as any other.

### Revoked keys

emailauthn.com revokes a key whose payment failed or was reversed, such as a bank debit that did not clear, a refund, or a lost dispute. Each later version of EmailAuthn carries the list of revoked keys, so the server never has to ask emailauthn.com. On a version that knows the key was revoked, the badge reads "License key revoked" and the server logs a warning at each start, unless `EMAILAUTHN_LICENSE_FREE` is also set, which then applies; the dashboard, the API, the hosted sign-in page, and the OpenID Connect endpoints keep answering, so an upgrade never takes an instance down over its license. Versions released before the revocation still accept the key, but the license is gone all the same: the license text's Payment clause says so.

### Several replicas

Each replica reads its own variables when it starts. Give every replica the same license variables.

### In the log

```bash
docker compose logs emailauthn | grep -i licens
```

| When                                                      | Level | Message                                                                                                                         | Attributes                               |
| --------------------------------------------------------- | ----- | ------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------- |
| Start, with a key that covers this version                | info  | `licensed`                                                                                                                      | `licensee`                               |
| Start, with a free license                                | info  | `free license`                                                                                                                  | `license`, and `trialEnd` for Free Trial |
| Start in local mode, with none                            | info  | `no license set, which local mode allows: an instance that sends email needs EMAILAUTHN_LICENSE_FREE or EMAILAUTHN_LICENSE_KEY` |                                          |
| Start, after Free Trial ended                             | warn  | `Free Trial has ended: set another license`                                                                                     | `trialEnd`                               |
| Start, with a key whose updates ended before this version | warn  | `this build was released after the license key's updates ended: renew, or run an earlier version`                               | `updateEnd`                              |
| Start, when the key was revoked                           | warn  | `the license key was revoked: set another license`                                                                              | `licensee`, `id`                         |

A key that does not verify is not in this table: the server does not start, and says so on one line.

## Upgrades and backups

All of an instance's state is in PostgreSQL, plus a handful of environment variables. An upgrade is a new image, and a backup is a database dump and those variables.

### Upgrading

```bash
docker compose pull
docker compose up -d
```

There is no migration command to run. When the new server starts, it brings the database schema up to its own version before it serves anything.

- Migrations run inside one transaction, under a lock. If one fails, nothing is changed and the server exits with the error.
- Several replicas started together are safe: one migrates and the others wait.
- A server refuses to start against a database that a **newer** version has already migrated. To go back to an older image, restore the backup you took before upgrading.
- A server refuses to start against a database that already holds tables it did not create. Give EmailAuthn a database of its own.
- When an upgrade's migration removes or rewrites data, its release notes say what changes.

So, before every upgrade: back up the database. `emailauthn check` against the new image says what the next start will do, such as `database: reachable, at schema version 3; the next start migrates it to 4`, without changing anything:

```bash
docker compose run --rm emailauthn check
```

To stay on a known version, pin the image tag in `compose.yaml` instead of using `latest`, and change the tag when you choose to upgrade. The dashboard's instance page shows the version that is running, and `emailauthn version` prints it for an image:

```bash
docker run --rm micahparks/emailauthn version
```

#### API compatibility

The product API, `emailauthn.v1`, and the management API, `emailauthn.admin.v1`, only grow: nothing in them is removed or changed. SDKs, scripts, and integrations built against an older server keep working after an upgrade, and you do not have to upgrade your SDKs at the same time. The OpenID Connect endpoints follow their specifications and change only by adding what they allow.

### What to back up

| What                | Where                                                           | Why                                                                                                         |
| ------------------- | --------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------- |
| The database        | PostgreSQL                                                      | Everything: users and their credentials, sessions, keys, settings, OpenID Connect clients, logos, and logs. |
| The encryption keys | your `.env` or secrets manager, as `EMAILAUTHN_ENCRYPTION_KEYS` | The database's secrets cannot be read without them.                                                         |
| The rest of `.env`  | your host                                                       | Public URL, instance admins, system email, and the license. Easy to recreate, quicker to restore.           |

The server keeps nothing else: it writes no file, and every setting is a variable.

Keep the encryption keys apart from the database dump. Together they are everything; apart, a leaked dump does not expose signing keys, password hashes, authenticator secrets, or provider credentials. See [Encryption keys](https://emailauthn.com/docs/self-hosting/encryption-keys.md).

#### Dump the database

```bash
docker compose exec -T postgres pg_dump -U emailauthn -Fc emailauthn > emailauthn-$(date +%F).dump
```

Run it on a schedule, copy the file off the host, and test a restore now and then. If you run PostgreSQL yourself or use a managed service, use its own backups and point-in-time recovery instead.

### Restoring

1. Start PostgreSQL with an empty `emailauthn` database, and keep the server stopped.

   ```bash
   docker compose up -d postgres
   ```

2. Load the dump.

   ```bash
   docker compose exec -T postgres pg_restore -U emailauthn -d emailauthn --no-owner < emailauthn-2026-11-09.dump
   ```

3. Put back `.env` with the **same encryption keys** the dump was made under.

4. Start the server with an image at least as new as the one that made the dump.

   ```bash
   docker compose up -d
   ```

What users notice after a restore depends on how old the dump is. Users, sessions, and API keys created after it do not exist; people who signed in since then sign in again.

### Moving to another host

Do a backup and a restore. Keep the same public URL when you can. If it changes:

- Tokens issued under the old URL stop verifying, because the URL is part of every token's issuer. Point your applications at the new issuer and JWKS URL; signed-in users sign in again.
- Every OpenID Connect client must be given the new issuer, and every social provider the new callback URL.
- A passkey works only under the domain it was registered for. Check each project's passkey domain on its **Sign-in methods** page against the new URL: see [Passkeys](https://emailauthn.com/docs/sign-in/passkeys.md).

## Reverse proxy

The server speaks plain HTTP on port 8080 and expects a reverse proxy in front of it to terminate TLS. The proxy also has to tell the server each client's real address.

### What the proxy must do

- Serve your public URL over HTTPS and forward **every path** to `127.0.0.1:8080`, unchanged. Do not route only some of them:

  | Path            | What lives there                                                                                                                                                                                                                                                                                                                                                                                                                                  |
  | --------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
  | `/api/`         | The product API, the management API, the dashboard's API, the health and metrics endpoints, each project's JWKS and [OpenID Connect](https://emailauthn.com/docs/integrate/openid-connect.md) endpoints (`/api/projects/{project}/.well-known/openid-configuration` and the rest), and the callbacks [social providers](https://emailauthn.com/docs/sign-in/social.md) send users back to (`/api/projects/{project}/social/{provider}/callback`). |
  | `/auth/`        | The hosted sign-in page OpenID Connect clients send users to.                                                                                                                                                                                                                                                                                                                                                                                     |
  | `/.well-known/` | The [MCP server](https://emailauthn.com/docs/manage/mcp.md)'s discovery documents, the passkey related-origins document, `/.well-known/webauthn`, and the agent skill's index, `/.well-known/agent-skills/`.                                                                                                                                                                                                                                      |
  | `/mcp`          | The MCP server.                                                                                                                                                                                                                                                                                                                                                                                                                                   |
  | `/`             | The dashboard and these docs.                                                                                                                                                                                                                                                                                                                                                                                                                     |

- Allow request bodies up to 1 MiB.

- Pass the client's address in a header, and overwrite whatever the client sent in that header.

- Leave the `Authorization` header and cookies as the client sent them.

The server builds its own URLs from `EMAILAUTHN_PUBLIC_URL`, not from the `Host` header, so that setting must be exactly the address your users type.

### Caddy

**Caddy**

```text
auth.example.com {
	reverse_proxy 127.0.0.1:8080
}
```

Caddy obtains the certificate, redirects HTTP to HTTPS, and sets `X-Forwarded-For` to the address it saw, ignoring what the client sent.

### nginx

**nginx**

```nginx
server {
    listen 80;
    listen [::]:80;
    server_name auth.example.com;
    return 301 https://$host$request_uri;
}

server {
    listen 443 ssl;
    listen [::]:443 ssl;
    http2 on;
    server_name auth.example.com;

    ssl_certificate     /etc/letsencrypt/live/auth.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/auth.example.com/privkey.pem;

    client_max_body_size 1m;

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $remote_addr;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_buffering off;
    }
}
```

Bring the certificate yourself, such as with Certbot. The configuration overwrites `X-Forwarded-For` with the address nginx saw, and turns off response buffering so the MCP server's event streams reach clients as they are written.

### Traefik

With Docker Compose, the Traefik overlay on the [Docker Compose](https://emailauthn.com/docs/deploy/docker-compose.md#tls-and-client-ip) page runs Traefik beside the server, obtains the certificate from Let's Encrypt, and routes to the server by its labels. Traefik replaces `X-Forwarded-For` from clients it does not trust with the address it saw.

### The client IP header

Behind a proxy, every connection the server sees comes from the proxy. Tell it which header carries the real address:

```dotenv
EMAILAUTHN_CLIENT_IP_HEADER=X-Forwarded-For
```

> **Warning:** Without this setting, every browser and app appears to come from the
> proxy's address. The per-IP limits of [abuse protection](https://emailauthn.com/docs/security/abuse-protection.md)
> then count all of them together, and with the default limit the 31st
> publishable-key or hosted sign-in in an hour is refused for everyone.

The server takes the **rightmost** address in the header. That is the one your own proxy appended, which a client cannot forge. Two consequences:

- **One proxy.** `X-Forwarded-For` works as shown: the rightmost entry is the address your proxy saw.
- **A CDN or load balancer in front of your proxy.** The rightmost entry is then the CDN's address. Have your proxy write the true client address, taken from the header your CDN documents, into a header of its own, and name that header here.

#### Platforms

| In front of the server                                             | Header                                                                                                                   |
| ------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------ |
| Caddy, nginx as above, Traefik                                     | `X-Forwarded-For`                                                                                                        |
| ingress-nginx and most Kubernetes ingress controllers and gateways | `X-Forwarded-For`, when the controller sees the client's own address                                                     |
| Fly.io                                                             | `Fly-Client-IP`. The rightmost `X-Forwarded-For` entry is Fly's own.                                                     |
| Google Cloud Run                                                   | `X-Forwarded-For`, without a load balancer in front                                                                      |
| Render                                                             | Not documented by Render. The [Render](https://emailauthn.com/docs/deploy/render.md) Blueprint names `CF-Connecting-IP`. |

Check the result as below whichever you use.

Only set this when the server can be reached through the proxy alone. If clients could connect to port 8080 directly, they could send the header themselves. The Compose file binds the port to `127.0.0.1` for this reason.

The address is used for the per-IP limits, for CAPTCHA verification, and in the [security log](https://emailauthn.com/docs/security/security-log.md). For calls made with a secret key, the address counted and logged is the one your backend forwards in `endUserIpAddress`, not this one.

### Checking it

Sign in to the dashboard through the proxy, then open **Instance** > **Security** as an instance admin, or a project's **Security** page. The newest event should show your own address, not the proxy's.

## Metrics and health

A self-hosted instance reports whether it is up, whether it can do its work, and how its API is being used.

### Health endpoints

| Endpoint           | Answers                                                        | Use it for                                         |
| ------------------ | -------------------------------------------------------------- | -------------------------------------------------- |
| `GET /api/healthz` | `200` with `ok`, the version, and the commit it was built from | Liveness: the process is serving.                  |
| `GET /api/readyz`  | `200` with `ready`, or `503` when PostgreSQL cannot be reached | Readiness: route traffic only while this is `200`. |

```bash
curl http://127.0.0.1:8080/api/healthz
curl http://127.0.0.1:8080/api/readyz
```

Neither needs authentication, and neither reflects the license: no license stops the API.

#### The container health check

The image has a health check built in, so `docker compose ps` and an orchestrator see `healthy` or `unhealthy` without extra configuration. It runs `/emailauthn healthcheck`, which calls the readiness endpoint from inside the container. The image has no shell and no `curl`; use that command if you write a health check of your own.

```yaml
healthcheck:
  test: ["CMD", "/emailauthn", "healthcheck"]
```

### Prometheus metrics

Metrics are off until you set a token:

```dotenv
EMAILAUTHN_METRICS_TOKEN=a-long-random-string
```

After a restart, `GET /api/metrics` serves the Prometheus text format to requests that carry the token. Any other request gets `404`, as if the endpoint were not there.

```bash
curl -H "Authorization: Bearer $EMAILAUTHN_METRICS_TOKEN" http://127.0.0.1:8080/api/metrics
```

```yaml
scrape_configs:
  - job_name: emailauthn
    metrics_path: /api/metrics
    authorization:
      credentials: a-long-random-string
    static_configs:
      - targets: ["127.0.0.1:8080"]
```

| Metric                                 | Type      | Labels              |                                                                                                                                                                                                                                                                   |
| -------------------------------------- | --------- | ------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `emailauthn_rpc_requests_total`        | counter   | `procedure`, `code` | API calls handled. `code` is `ok` or the error code, such as `invalid_argument`.                                                                                                                                                                                  |
| `emailauthn_rpc_duration_seconds`      | histogram | `procedure`         | How long each call took.                                                                                                                                                                                                                                          |
| `emailauthn_http_requests_total`       | counter   | `route`, `status`   | Every other request under `/api`, `/mcp`, and `/.well-known/`: the OpenID Connect and OAuth endpoints, the JWKS, logos, inbound webhooks, health checks. `route` is the route's pattern, such as `GET /projects/{project}/.well-known/jwks.json`, or `unmatched`. |
| `emailauthn_http_duration_seconds`     | histogram | `route`             | How long each of those took.                                                                                                                                                                                                                                      |
| `emailauthn_mcp_tool_calls_total`      | counter   | `tool`, `code`      | [MCP](https://emailauthn.com/docs/manage/mcp.md) tool calls. `code` is `ok` or the error code.                                                                                                                                                                    |
| `emailauthn_mcp_tool_duration_seconds` | histogram | `tool`              | How long each tool call took.                                                                                                                                                                                                                                     |
| `emailauthn_build_info`                | gauge     | `version`, `commit` | Always 1; the labels are the running version and the commit it was built from.                                                                                                                                                                                    |

The standard Go runtime and process metrics (`go_*`, `process_*`) are exported as well. `procedure` is the method's full name, such as `emailauthn.v1.FlowService/CreateFlow`, and covers the management API, the dashboard's own API, and the hosted sign-in page's too.

Useful starting points:

- the rate of `emailauthn_rpc_requests_total` where `code` is `internal` or `unavailable`: these are the server's or the email provider's failures, not the caller's,
- the rate where `code` is `resource_exhausted` on `CreateFlow` and `AdvanceFlow`: [abuse rules](https://emailauthn.com/docs/security/abuse-protection.md) refusing sign-ins,
- the 95th percentile of `emailauthn_rpc_duration_seconds` for `AdvanceFlow`.

### Logs

The server writes structured logs to standard output, one JSON object per line.

| Variable                |                                                            |
| ----------------------- | ---------------------------------------------------------- |
| `EMAILAUTHN_LOG_LEVEL`  | `debug`, `info` (the default), `warn`, or `error`.         |
| `EMAILAUTHN_LOG_FORMAT` | `json` (the default), or `text` for reading in a terminal. |

Secrets are not logged, with one exception you choose: in [local mode](https://emailauthn.com/docs/self-hosting/quickstart.md#local-mode), every email is written to the log, sign-in codes and links included.

For what your users, accounts, and API keys did, use the [security log](https://emailauthn.com/docs/security/security-log.md); it is far more detailed than the server log.

#### Security events on standard output

```dotenv
EMAILAUTHN_SECURITY_EVENTS_STDOUT=true
```

With this set, every security event is also written to standard output as one JSON line with the message `security_event`, whatever `EMAILAUTHN_LOG_FORMAT` says, so a log collector can pick events out of the stream and ship them to a SIEM. Each replica writes the events it recorded. To send them over HTTP instead, set the security event webhook. See [Export and stream events](https://emailauthn.com/docs/security/export-and-streaming.md).

### Shutdown

On `SIGTERM` the server stops accepting connections and gives requests in flight, then the sign-in emails they left to send, 20 seconds to finish, or the time in `EMAILAUTHN_SHUTDOWN_GRACE`. An email still unsent when the time is up stays **Sending** in the email log, and its person asks for another. A webhook delivery that was interrupted is attempted again after the server is back.

## Air-gapped

A self-hosted instance needs PostgreSQL and a way to send email. It needs nothing else, and it never contacts emailauthn.com.

### What the server never does

- It does not call emailauthn.com: not to start, not to check a license, not to report usage.
- It does not load anything from a CDN. The dashboard, the hosted sign-in page, and these docs are served whole from the image, fonts and icons included.
- It does not fetch lists at run time. The disposable-domain list, the email templates, and the names of passkey authenticators are inside the image.
- Passkeys, passwords, authenticator apps, and recovery codes are checked inside the server, with no outside call. So are tokens: signing and verifying need only the project's own keys.

### What reaches outside, and only if you turn it on

| Feature                                                                             | Connects to                                                                                                                                                                                                                                                                                                         | Without it                                                                                                                                                                                |
| ----------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| A project's [email provider](https://emailauthn.com/docs/manage/email-providers.md) | Your provider's API, or your SMTP server                                                                                                                                                                                                                                                                            | A project with a provider it cannot reach fails to send. Use an SMTP relay inside your network.                                                                                           |
| The system email                                                                    | The provider or SMTP server you configure                                                                                                                                                                                                                                                                           | Required outside local mode. Use an SMTP relay inside your network.                                                                                                                       |
| A project's [webhook endpoints](https://emailauthn.com/docs/integrate/webhooks.md)  | The URLs you register, which may be internal                                                                                                                                                                                                                                                                        | No events are pushed.                                                                                                                                                                     |
| The instance's security event webhook                                               | `EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_URL`, which may be internal                                                                                                                                                                                                                                                     | Events stay in the security log; `EMAILAUTHN_SECURITY_EVENTS_STDOUT` writes them to standard output.                                                                                      |
| CAPTCHA, for a project or the dashboard                                             | Cloudflare (`challenges.cloudflare.com`), Google (`www.google.com`), or hCaptcha (`api.hcaptcha.com`)                                                                                                                                                                                                               | Leave it off. The other abuse rules still apply.                                                                                                                                          |
| A project's password breach check                                                   | `api.pwnedpasswords.com`, sending the first five characters of the password's SHA-1 hash, never the password                                                                                                                                                                                                        | Off by default, on the project's **Sign-in methods** page. If the service cannot be reached, the password is accepted. See [Passwords](https://emailauthn.com/docs/sign-in/passwords.md). |
| A project's [social providers](https://emailauthn.com/docs/sign-in/social.md)       | Each provider's own servers, such as `accounts.google.com` and `oauth2.googleapis.com`, `github.com` and `api.github.com`, or `appleid.apple.com`. For self-managed GitLab or a generic OpenID Connect provider, the issuer you enter, which must be public unless `EMAILAUTHN_SOCIAL_ALLOW_PRIVATE_ISSUERS` is set | Users sign in with the project's other methods. An identity provider inside your network works with `EMAILAUTHN_SOCIAL_ALLOW_PRIVATE_ISSUERS`.                                            |
| Sending-domain check                                                                | Your DNS resolver                                                                                                                                                                                                                                                                                                   | The check reports its lookups as unknown.                                                                                                                                                 |
| Amazon SES delivery events                                                          | Amazon's signing certificate, over HTTPS                                                                                                                                                                                                                                                                            | SES bounces are not recorded.                                                                                                                                                             |
| Connecting an agent to the [MCP server](https://emailauthn.com/docs/manage/mcp.md)  | The agent's metadata document at its vendor, and the keys it names, over HTTPS: for Claude Code, `claude.ai`                                                                                                                                                                                                        | No agent can connect. The skill and the docs still work offline.                                                                                                                          |

With SMTP for both kinds of email and none of the optional features, the server makes no connection to the internet at all. The MCP server is one of them: it is off until `EMAILAUTHN_MCP_ENABLED` is set, and then it makes a connection only when someone connects an agent.

### A private certificate authority

The image trusts the public certificate authorities only. If an SMTP server, a webhook endpoint, or an agent platform inside your network presents a certificate from your own CA, mount a directory holding the CA's certificate and point `SSL_CERT_DIR` at it:

```yaml
services:
  emailauthn:
    volumes:
      - "./ca:/etc/emailauthn/ca:ro"
```

```bash
SSL_CERT_DIR=/etc/emailauthn/ca
```

Put each CA certificate in `./ca` as a PEM file readable by the container's user (UID 65532), and restart the container after adding one. The public authorities stay trusted: `SSL_CERT_DIR` adds to the image's bundle. `SSL_CERT_FILE` replaces the bundle, so leave it unset unless your file holds every authority you need.

### What your users' devices need

The server being offline does not put your users offline, and a few things are loaded by them, not by the server:

- **Email clients** fetch your logo from the instance's public URL. The URL must be reachable from wherever your users read their email.
- **Browsers and apps** call the API at the public URL, and OpenID Connect clients send them to the hosted sign-in page there.
- **Your backends** fetch the JWKS from the public URL to verify tokens.
- **Browsers** load the CAPTCHA provider's widget, when CAPTCHA is on, and visit each social provider's sign-in page.

### Bring in the image

On a machine with internet access:

```bash
docker pull micahparks/emailauthn:latest
docker pull postgres:18
docker save micahparks/emailauthn:latest postgres:18 -o emailauthn-images.tar
```

Carry the file across, then on the air-gapped host:

```bash
docker load -i emailauthn-images.tar
docker compose up -d
```

Upgrade the same way: load a newer image and start it. The schema migrates when the server starts.

### License

A license key is verified inside your server against a public key the image carries, with no network call. Get the key from any machine, carry it across (it is one line of text), and set it as `EMAILAUTHN_LICENSE_KEY`. A free license needs nothing carried across. See [Licenses](https://emailauthn.com/docs/self-hosting/licenses.md).

### Agents and docs offline

The instance serves these docs itself at `/docs`, for the version it runs, with nothing fetched from outside. [`llms-full.txt`](https://emailauthn.com/llms-full.txt) is every page in one Markdown file, and the [agent skill](https://emailauthn.com/docs/build-with-ai.md) is a small archive at `/emailauthn-skill.tar.gz`, both on the instance.
