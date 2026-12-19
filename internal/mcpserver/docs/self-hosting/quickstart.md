# Self-hosting quickstart

EmailAuthn runs as one container beside PostgreSQL. It needs nothing else: no connection to emailauthn.com and no other service. `emailauthn setup` builds the files that configure and run it, for your own machine or for production. This page starts there, then runs an instance on your own machine in local mode, where every email is written to the server's log instead of sent, so you can try the dashboard and build against the API before you choose where to deploy it.

## Build your files with setup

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
| AI-assisted                        | Either path, with a coding agent.                               | The same files, which the agent writes for you: [Setup MCP server](emailauthn://docs/self-hosting/setup-mcp.md).                                                     |

Any path can add a [bootstrap token](emailauthn://docs/self-hosting/bootstrap-token.md) and a starter Terraform file that creates the first project. Setup checks every setting as the server reads it, so the server accepts the files it builds.

Setup writes nothing and keeps nothing: download the files before you stop it with Ctrl+C. Each build generates new secrets, such as the encryption key, and the download is the only copy. Stop setup before you start the instance, since both use port 8080.

- **On a server**, run setup there and forward its port from your machine with `ssh -L 8080:127.0.0.1:8080 <server>`, then open the link it printed on your machine. Setup answers only requests addressed to `localhost` or a loopback address, and only with its token.
- **With a `.env` you already have**, start from it: `docker run --rm -i -p 127.0.0.1:8080:8080 micahparks/emailauthn setup --from - < .env`.

## Try it without setup

On a machine with Docker and the Compose plugin, in an empty directory:

```bash
curl -O https://emailauthn.com/selfhost/compose.yaml
docker compose up
```

The first command saves one Compose file. The second pulls the image and PostgreSQL 18, starts both, and prints the server's log. When the log says `server listening`, open `http://localhost:8080`.

1. The sign-in page has the instance admin's address filled in: `admin@example.com`. Select **Get a code**.
2. Read the sign-in code in the terminal: the server wrote the email to its log instead of sending it.
3. Enter the code.

The dashboard's first card creates an **Example** project with its API keys and a `curl` command that works as it is. [First sign-in](emailauthn://docs/self-hosting/first-sign-in.md) lists what comes after: your own project, your team, and the [Quickstart](emailauthn://docs/quickstart.md), with `http://localhost:8080/api` as the base URL.

Press Ctrl+C to stop it. Nothing is lost: the database is in the `postgres` volume, and `docker compose up` starts the same instance again. `docker compose down -v` deletes it.

## Local mode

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

## Run an instance you keep

An instance other people use needs a public URL on your own domain with TLS, a way to send the dashboard's email, a key you keep a copy of, and a [license](emailauthn://docs/self-hosting/licenses.md): a free one if it covers you, or a license key. [Setup](#build-your-files-with-setup) builds its files, and [Deploy](emailauthn://docs/deploy.md) explains every way to run one: [Docker Compose](emailauthn://docs/deploy/docker-compose.md) on one server, starting from the same Compose file, the Linux binary with systemd, Helm or Kustomize on Kubernetes, and Render, Fly.io, or Google Cloud Run.

Start the kept instance with a new database rather than local mode's: run `docker compose down -v` here when you are done with it. Local mode's database was created with the password `emailauthn` and keeps it, whatever `.env` says later, and what it encrypted was encrypted with the [built-in key](emailauthn://docs/self-hosting/encryption-keys.md#local-modes-key), which an instance that sends email refuses.

## What you have now

- The dashboard at `http://localhost:8080`, and the API at `http://localhost:8080/api`. Pass it to an SDK as its base URL.
- Every feature. See [Licenses](emailauthn://docs/self-hosting/licenses.md) for who needs a license key.
- Projects that capture their email until you connect an [email provider](emailauthn://docs/manage/email-providers.md) in the dashboard, so you can build right away, and that send through it once you do.

Next: [Configuration](emailauthn://docs/self-hosting/configuration.md) lists every setting, and [Upgrades and backups](emailauthn://docs/self-hosting/upgrades-and-backups.md) covers keeping an instance healthy.
