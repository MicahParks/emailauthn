This directory is a small {{.Title}} web app, a page and a one-endpoint API (README.md). Add email sign-in to it with EmailAuthn, replacing the TODO in `{{.TODO}}`.

Work on your own: nobody will answer questions, and the EmailAuthn dashboard is not available to you. Decide from the EmailAuthn skill and from what follows, then finish the work.

## What is set up

- An EmailAuthn server runs on this machine. `EMAILAUTHN_BASE_URL` is its API base URL, `EMAILAUTHN_ISSUER` the token issuer of one project on it, and `EMAILAUTHN_API_KEY` a secret key of that project. All three are set in your environment. The app reads them, and `PORT`, from its environment.
- The project has no redirect URI, so sign-in emails carry a code and no link. It has no email provider: it sends no email, and each message is captured in the project's email log in the dashboard.
- Use the checkout of the {{.Title}} SDK's repository at `../{{.SDK}}`, not the published package: depend on it by path, and do not edit it.
- `./build.sh` builds the app and `./start.sh` runs it{{.Toolchain}}. Keep both working: they are how the app is built and started.

## The app's contract

Keep these paths and JSON fields exactly.

- `POST /auth/start` with `{"email": "…"}` answers `{"challenge": "…"}`, which names the sign-in it began.
- `POST /auth/verify` with `{"challenge": "…", "code": "…"}` answers `{"accessToken": "…"}` and puts the refresh token in a cookie.
- `POST /auth/refresh`, with that cookie, answers `{"accessToken": "…"}`.
- `POST /auth/sign-out`, with that cookie, answers 2xx.
- `GET /api/me` with `Authorization: Bearer <access token>` answers `{"user": "projects/…/users/…", "email": "…"}` (the user's resource name), or 401.
- A failure the person can act on answers 4xx with `{"error": "…"}`.
- The page at `/` signs a person in with their email and the code, then shows who they are, through these endpoints.

When you finish, the app builds with `./build.sh`, starts with `./start.sh`, and signs a person in end to end.
