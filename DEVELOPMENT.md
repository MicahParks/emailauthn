# Development

How to build EmailAuthn from source, run it while you change it, and test it. To run EmailAuthn, use the Docker image
as the [quickstart](https://emailauthn.com/docs/self-hosting/quickstart) says. [`CONTRIBUTING.md`](CONTRIBUTING.md)
says how to send a change.

## Requirements

- Go, Node.js, [just](https://github.com/casey/just), Docker, and tmux, and for `just gen`
  [buf](https://buf.build/) and [sqlc](https://sqlc.dev/).
- Your own **Font Awesome Pro** and **Web Awesome Pro** subscriptions. The dashboard, the hosted sign-in page, and the
  docs are built from both, and Fonticons' terms keep their files out of this repository: put the registries' tokens in
  `~/.npmrc` (`frontend/.npmrc` maps the `@awesome.me` scope). Without them only the backend builds, and `go install`
  gives no working copy.

## Build

```sh
just install   # npm ci in every npm project
just image     # the Docker image, for amd64 and arm64, tagged micahparks/emailauthn
```

The binary alone, with the web UI embedded:

```sh
just install
(cd frontend && npm run build) && cp -r frontend/build/client/. internal/web/dist/
go build -o emailauthn ./cmd/emailauthn
```

It needs PostgreSQL 18 and is configured by environment variables alone. In local mode it writes each email to its log
instead of sending it, and `admin@example.com` signs in at `http://localhost:8080`:

```sh
export EMAILAUTHN_MODE=local
export EMAILAUTHN_PUBLIC_URL=http://localhost:8080
export EMAILAUTHN_DATABASE_URL=postgres://emailauthn:<password>@localhost:5432/emailauthn
./emailauthn
```

[Configuration](https://emailauthn.com/docs/self-hosting/configuration) has every setting, and `./emailauthn check`
reports each problem with yours.

## Run in development

```sh
just dev               # PostgreSQL, the backend, and Vite, in tmux: http://localhost:5176; `just stop` stops them
just restart-backend   # after a Go change; Vite reloads the frontend itself
just logs-backend      # the tail of the backend's log, which holds the sign-in codes
just gen               # after a change to proto/, queries/, schema.sql, or docs/; commit what it writes
just emails            # after a change to emails/
```

The backend runs in local mode with the settings in `dev.env`; sign in as `owner@example.com`.

The API is `proto/emailauthn/v1/`, and the management API is `proto/emailauthn/admin/v1/`. The seven SDKs are generated
from the first by [`clients/`](clients/README.md), which also holds the drop-in components
([`clients/web/`](clients/web/README.md), [`clients/react/`](clients/react/README.md)).

## Testing

```sh
just test                # Go and frontend unit tests
just lint                # every linter, the docs' links, and the deployment files
just test-integration    # the Go tests that need PostgreSQL (`just db`)
just test-containers     # email, breached-password, and social sign-in tests against servers in Docker
just test-e2e            # Playwright on the dashboard, the sign-in page, and the docs
just test-e2e-setup      # Playwright on `emailauthn setup`
just test-ui-sdk-e2e     # Playwright on the drop-in components
just test-all            # every suite above but the linters
```
