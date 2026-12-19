---
name: emailauthn
description: Integrate EmailAuthn, a self-hosted identity provider (sign-in by email code or magic link, password, passkey, social provider, and authenticator app or recovery code; users, groups, sessions, JWT access tokens), into a web app, backend, or mobile app; set it up as an OpenID Connect provider; manage it with its management API or Terraform; or run it self-hosted. Use when the task mentions EmailAuthn, an `ea_sk_`, `ea_pk_`, or `ea_pat_` key, the `emailauthn` SDKs, `@micahparks/emailauthn-web` or `@micahparks/emailauthn-react`, `<emailauthn-sign-in>`, verifying EmailAuthn access tokens or webhooks, or the `micahparks/emailauthn` Docker image.
---

# EmailAuthn

EmailAuthn is an identity provider the customer runs: one Docker image beside PostgreSQL. It signs users in, keeps users, credentials, and sessions in the customer's database, and signs the access tokens a backend verifies. Each project has a sign-in policy that decides the methods: email codes and links (on by default), passwords, passkeys, social providers, and a second factor. The API is the instance's public URL plus `/api`, such as `https://auth.example.com/api`; every SDK and component takes that base URL.

Read this file first, then open only the reference you need:

| Need | Read |
| --- | --- |
| Sign-in UI in a web app (the default for any web frontend) | `references/components.md` |
| Server code in one language, start to finish; read it before writing any | `references/quickstart-{go,typescript,python,kotlin,swift,dart,rust}.md`; `references/quickstart-curl.md` only for a language with no SDK |
| Turning on passwords, passkeys, a social provider (each provider's console steps), MFA, or sign-ups | `references/sign-in-methods.md` |
| Every product API method and field | `references/api.md` |
| Every error reason and what to do | `references/errors.md` |
| Receiving and verifying webhooks, every event type | `references/webhooks.md` |
| Software that accepts a generic OpenID Connect provider | `references/openid-connect.md` |
| Creating projects, keys, policies from code or Terraform | `references/management.md` |
| Running the Docker image, building its files with `emailauthn setup` or its MCP server, configuration, licenses | `references/self-hosting.md` |
| Anything else | `/llms.txt` on the instance (every page has a `.md` twin) |

## Decide before writing code

Ask the user if the codebase does not already answer these.

1. **Which integration?**
   - **A web frontend** (any framework): the drop-in components. `npm install @micahparks/emailauthn-web` (or `@micahparks/emailauthn-react` with it), `configure({ baseUrl, publishableKey })`, then `<emailauthn-sign-in>`, `<emailauthn-user-button>`, `<emailauthn-user-profile>` (React: `<EmailauthnProvider>`, `<SignIn>`, `<UserButton>`, `<UserProfile>`, `<SignedIn>`, `<SignedOut>`, `useSession`). They run every method the policy has on, including MFA enrollment and step-up; do not hand-build a sign-in form unless asked. The backend only verifies the access token the page sends (`auth.session.fetch` adds `Authorization: Bearer`).
   - **A backend that runs sign-in itself** (server-rendered pages, its own cookie): the product API's flows with a **secret key**, through the SDK.
   - **A native app**: the product API with a **publishable key**, or through the app's backend.
   - **Software you did not write**, or an app that already speaks OpenID Connect: a project is an OIDC provider (authorization code with PKCE, hosted sign-in page). No SDK.
2. **Which SDK?** Use the official SDK whenever the language has one: Go, TypeScript, Python, Kotlin, Swift, Dart, Rust. Do not write your own HTTP client or generate one for those languages. If one cannot be installed, tell the user, and only then call the HTTP API directly (`references/quickstart-curl.md`).
3. **Whose sessions?** EmailAuthn's: keep the access token (a JWT, 10 minutes by default) and the rotating refresh token. Or the app's own: `"skipSession": true` on `CreateFlow` (secret key only), and the result is just the user. With the components, `backendExchange("/session")` keeps the refresh token in the backend's `HttpOnly` cookie instead of `localStorage`.
4. **Which instance and project?** The base URL is the instance's `/api` URL; the token issuer is `{base}/projects/{project id}` ("Token issuer" on the project's API keys page). Staging and production are separate projects: only the keys and the issuer change.

## How a sign-in works

Every sign-in is a flow; the policy decides its steps. `POST {base}/emailauthn.v1.FlowService/{Method}`, JSON, `Authorization: Bearer <key>`:

1. `CreateFlow` `{"intent": "FLOW_INTENT_SIGN_IN", "email": "ada@example.com", "endUserIpAddress": "…", "endUserAgent": "…"}` returns `flow` and a `flowToken` (`ea_ft_…`). With only email on, it has already sent the email.
2. Read `flow.step` (`FLOW_STEP_FIRST_FACTOR`, `FLOW_STEP_SECOND_FACTOR`, `FLOW_STEP_ENROLL`, `FLOW_STEP_NEW_PASSWORD`, `FLOW_STEP_CONFIRM_EMAIL`, `FLOW_STEP_DONE`) and `flow.factors`, which lists what may be submitted now. Never assume a step from the project's settings.
3. `AdvanceFlow` `{"name": flow.name, "flowToken": "…", "input": {"emailCode": "123456"}}`. Other inputs: `password`, `totpCode`, `recoveryCode`, `passkeyAssertion`, `startSocial`, `socialResult`, `newPassword`, `sendEmail`, `forgotPassword`, `skip`, `restart`, `cancel`, the enrollment inputs. A magic link's `?token=ea_lt_…` goes to `VerifyEmailLink` as `linkToken`: from a backend with the secret key, with `"flow": flow.name` (a secret key's `flowToken` is ignored there, so the link is treated as opened in another browser); from a browser, with the same `flowToken`.
4. At `FLOW_STEP_DONE` the response's `result` holds `user`, `userCreated`, `session`, `accessToken`, and `refreshToken`. When the flow just set up a second factor, the response also carries `recoveryCodes`: show them once.
5. `SessionService.RefreshSession` `{"refreshToken": "ea_rt_…"}` returns a new pair; `RevokeSession` signs out.

JSON field names are lowerCamelCase, enum values are their full names, timestamps are RFC 3339 strings, and resources are names: `projects/{project}/users/{user}`, `projects/{project}/users/{user}/sessions/{session}`, `projects/{project}/flows/{flow}`.

## Rules that are easy to get wrong

1. **Never put a secret key in client code**, a mobile binary, a public repo, or a `NEXT_PUBLIC_`/`VITE_` variable. Read it from a server-side environment variable (`EMAILAUTHN_API_KEY`). Only `ea_pk_…` keys ship to clients, and only from origins in the project's allowed origins (`ORIGIN_NOT_ALLOWED` otherwise). A publishable key calls only `CreateFlow`, `GetFlow`, `AdvanceFlow`, `VerifyEmailLink`, `RefreshSession`, `RevokeSession`, and `GetProjectConfig`; a user's own access token as the bearer calls the self-service methods (their profile, addresses, sessions, password, TOTP, passkeys, social accounts).
2. **Develop in a project with no email provider.** It sends nothing and captures every email, with its code and link, in the project's Email log in the dashboard; in local mode the server also writes it to its log. In automated tests, a secret key can set `"sendEmail": {"delivery": "EMAIL_DELIVERY_RETURNED"}` on `CreateFlow`: nothing is sent and the response returns the code and link. Tests count toward the hourly email limits (5 per address, 30 per IP by default, `RATE_LIMITED`): give every try a new address, such as `ada+{random}@example.com`.
3. **Forward the end user from a backend.** Send the visitor's IP and user agent as `endUserIpAddress` and `endUserAgent` on every flow and session call. The IP is a bare address (`203.0.113.7`, not `203.0.113.7:51234`): the connection's peer address or, behind your own proxy, the rightmost `X-Forwarded-For` entry. Without them the per-IP limits do not apply, and the session, the security log, and new-device notices have no address or device.
4. **Bind the flow to whoever started it.** Keep the `flowToken` with the browser or session that created the flow (a secret key may omit it, but keeps the flow's `name` per visitor and sends it as `flow` to `VerifyEmailLink`). A magic link opened in another browser asks there for approval. The first browser polls `GetFlow` until the flow has `approvedElsewhere`, asks the person to continue as the flow's `email`, and, once the step is `FLOW_STEP_DONE`, takes the result with `AdvanceFlow` `{"collect": {"confirmed": true}}`. Without `confirmed` it fails with `CONFIRMATION_REQUIRED`, and no other response carries the result.
5. **Verify the access token on every request to the app's API** with the SDK's verifier, created once with the issuer. By hand: JWKS at `{issuer}/.well-known/jwks.json`, allow only `RS256`, `ES256`, and `EdDSA`, require `typ` `at+jwt` (an ID token is `JWT`), and check `iss`, `aud` (the project id, alone or in an array), and `exp`; refetch the JWKS on an unknown `kid`. The user is `projects/{project}/users/{sub}`, the session `…/sessions/{sid}`: build them with the SDK's helpers, which take the project first (`UserName(project, sub)`, `userName(verifier.project, claims.sub)`).
6. **Local verification cannot see revocation.** Call `SessionService.AuthenticateSession` (secret key) where a revoked session must stop at once.
7. **Refresh tokens rotate.** Store the new refresh token every time. Reusing an old one revokes the session (`REFRESH_TOKEN_REUSED`), except within a 10-second grace for concurrent refreshes.
8. **Branch on the error reason, never the message.** Every SDK's `reasonOf(error)` (`reason_of` in Python and Rust) returns it; in JSON it is at `details[0].debug.reason`. `REAUTHENTICATION_REQUIRED` (metadata `required_aal`, `max_age_seconds`) means run a `FLOW_INTENT_REAUTHENTICATE` flow with the user's access token, then retry. Do not wrap SDK calls in your own retry loop for `RATE_LIMITED`: the SDKs already retry a short `retryDelay`.
9. **Do not leak whether an address has an account.** A publishable key gets an inert flow for an address that cannot sign in, answered like any other; a secret key gets `SIGN_UPS_DISABLED`, `USER_BLOCKED`, or `EMAIL_SUPPRESSED`. Show the visitor the same screen either way.
10. **Magic links and social returns land on a redirect URI** registered on the project exactly as sent (`REDIRECT_URI_NOT_ALLOWED`). Without one, an email carries only a code. A social provider's own console registers the callback the provider page shows, `{base}/projects/{project}/social/{id}/callback`, not the app's URL.
11. **Verify webhooks over the raw body**, before parsing JSON, with the SDK's `verifyWebhook` (`verify_webhook` in Python and Rust), which returns the event. By hand: `EmailAuthn-Signature: t={unix},v1={hex HMAC-SHA256(secret, "{t}.{body}")}`. Deduplicate on `EmailAuthn-Event-Id`. See `references/webhooks.md`.
12. **Do not hand-roll what the API returns.** Never generate codes, links, or JWTs, never store codes or passwords yourself, and never hash a password before sending it. Store the user's `name` or set your own key as `externalId`. Import users from another system with their password hashes (`SetUserPassword.passwordHash`); do not reset everyone.
13. **Update masks.** `UpdateUser` and every management API update need `updateMask`: in JSON a comma-separated lowerCamelCase string (`"customClaims,blocked"`), in an SDK a list of proto field names.

## Minimal shapes

**Web app with the components:** the page calls `configure()` and renders `<emailauthn-sign-in after-sign-in-url="/app">` (its URL a redirect URI if links or social are on), the header renders `<emailauthn-user-button>`, an account page renders `<emailauthn-user-profile>`; API calls go through `auth.session.fetch`; the backend's middleware verifies the bearer token and reads `sub`, `sid`, `email`, `groups`, and `claims`. If `userCreated` matters, listen for `emailauthn-sign-in` (React: `onSignIn`), or subscribe a webhook to `user.created`.

**Backend that runs the flow:** `POST /auth/start` calls `CreateFlow` and keeps `name` and `flowToken` in the visitor's session; `POST /auth/step` calls `AdvanceFlow` with what the visitor submitted and renders the next `flow.step` from `flow.factors`; the magic link's redirect URI page posts `token` to a route that calls `VerifyEmailLink` with it and the kept `flow` name; at `DONE` put the refresh token in an `HttpOnly`, `Secure` cookie (or use `skipSession`); refresh with `RefreshSession`; sign out with `RevokeSession`.

## If the EmailAuthn MCP server is connected

Tools named `list_projects`, `create_api_key`, `list_emails`, and the like come from the instance's MCP server (`/mcp` on the instance). Use them for part of the setup instead of asking:

- `list_projects`, then `get_project` for a project's redirect URIs, allowed origins, and token issuer.
- `create_api_key` for a key while the project has no email provider. Put a secret key in the server's environment, never in a committed file.
- `list_emails` and `get_email` to read a captured email's code or link, and so finish a sign-in end to end.
- `list_events`, `list_users`, `list_user_sessions` when a sign-in does not work.

It cannot set redirect URIs, allowed origins, the sign-in policy, social providers, an email provider, or webhooks.

## What the dashboard must have before code can work

Apart from an API key through the MCP server, tell the user to set these, or use the management API with their personal access token (`references/management.md`):

- A project and its keys. An instance admin creates projects.
- Allowed origins for every page that uses a publishable key or the components; redirect URIs for magic links and social returns.
- The sign-in policy's methods (Sign-in methods page); each social provider's client ID and secret (Social providers page).
- To send real email: an email provider (Resend, Amazon SES, Mailgun, SendGrid, Postmark, or SMTP).
- For webhooks: an endpoint and its signing secret.

## Before you finish

- Web UI uses the components; server calls go through the official SDK where the language has one.
- No secret key in client code or committed files.
- Works end to end against a project with no email provider, reading the code from a captured email or an `EMAIL_DELIVERY_RETURNED` response.
- The visitor's IP and user agent reach EmailAuthn: the `session` in the result shows them as `ipAddress` and `userAgent`, not empty, and the visitor's rather than your proxy's.
- Token verification checks signature, algorithm, `typ`, issuer, audience, and expiry, through the SDK's verifier.
- Error handling branches on reasons and shows the same screen for unknown addresses; a wrong code (`CODE_INCORRECT`), an expired flow (`FLOW_EXPIRED`), and a blocked user (`USER_BLOCKED`) have each run once.
- The refresh token is replaced on every refresh.
