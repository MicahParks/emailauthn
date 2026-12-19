# Threat model

This page is for whoever decides whether an instance is safe to run: what it protects, from whom, how, and what stays your job.

## What is protected, and from whom

An instance holds your users and the means to sign in as them: their addresses, password hashes, authenticator app secrets, passkeys, sessions, and the keys that sign their tokens. It also holds the secrets of your integrations: email provider credentials, social provider secrets, webhook secrets, and API keys.

It is built to hold against:

- **Anyone on the internet**, who can read your publishable key from your page and call the product API with it, and who can open the hosted sign-in page.
- **Automated abuse**: scripts that send sign-in email to strangers, guess codes and passwords, or try one password on many accounts. See [Abuse protection](emailauthn://docs/security/abuse-protection.md).
- **A thief of a token**: a refresh token, an access token, a sign-in link, or an authorization code taken from a browser, a log, or a mailbox.
- **A member or an agent who goes too far**: every member has a role, every agent acts as a member, and every change they make is in the [security log](emailauthn://docs/security/security-log.md).
- **A copy of the database**, such as a stolen backup: no credential in it can be used. Hashed ones cannot be reversed, and sealed ones cannot be opened without the encryption keys, which are not in the database. Addresses and other user data in it are readable. So are the captured emails of a project with no email provider, with any code or link that has not expired.

It cannot protect a user whose mailbox is taken over: an email code or link is proof of the mailbox. Passwords, authenticator apps, and passkeys as a second factor narrow that; see [Multi-factor authentication](emailauthn://docs/sign-in/mfa.md).

## How each secret is stored

Outside [local mode](emailauthn://docs/self-hosting/quickstart.md#local-mode), nothing secret is written to the server's log, and nothing secret is ever written to the security log. In the database, every secret is either hashed, so it can be checked but not read, or sealed, encrypted with the instance's [encryption keys](emailauthn://docs/self-hosting/encryption-keys.md) because the instance must use it again. The one exception is a captured email: a project with no email provider keeps each email whole, with its code and link, in its [email log](emailauthn://docs/manage/email-log.md).

| Secret                                                                                       | Stored as                                                                                                                                                |
| -------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Secret API key `ea_sk_`                                                                      | SHA-256 hash. Shown once.                                                                                                                                |
| Publishable API key `ea_pk_`                                                                 | SHA-256 hash for lookup, and the key itself, so the dashboard can show it again. It is meant to be public.                                               |
| Personal access token `ea_pat_`                                                              | SHA-256 hash. Shown once.                                                                                                                                |
| Bootstrap token `ea_bt_`                                                                     | Not stored. The instance is configured with only its SHA-256 hash, `EMAILAUTHN_BOOTSTRAP_TOKEN_SHA256`.                                                  |
| OpenID Connect client secret                                                                 | SHA-256 hash. Shown once.                                                                                                                                |
| Email code                                                                                   | A keyed HMAC-SHA256 of the challenge and the digits.                                                                                                     |
| Email link token `ea_lt_`                                                                    | SHA-256 hash.                                                                                                                                            |
| Flow token `ea_ft_`                                                                          | Not stored. It is a MAC of the flow's ID, checked on each use.                                                                                           |
| Refresh token `ea_rt_`                                                                       | Not stored. It is derived from a per-session seed, which is sealed, and a counter.                                                                       |
| Browser session cookie                                                                       | SHA-256 hash.                                                                                                                                            |
| Password                                                                                     | argon2id (19 MiB of memory, 2 passes, a 16-byte salt), and the hash then sealed. An imported hash is replaced with argon2id at the user's first sign-in. |
| Recovery code                                                                                | SHA-256 hash of the user's ID and the code.                                                                                                              |
| Authenticator app secret                                                                     | Sealed.                                                                                                                                                  |
| Signing private key                                                                          | Sealed. Only the public key is published, in the project's JWKS.                                                                                         |
| Email provider credentials, social provider secrets, CAPTCHA secret, webhook signing secrets | Sealed. No API returns them after the call that set them.                                                                                                |

Sealing is AES-256-GCM, and each kind of value is bound to its purpose, so a sealed value copied into another column does not open. Every sealed value names the key that sealed it, so a new key can be added in front of the old ones: new values use it, and values sealed before stay readable with their key. See [Encryption keys](emailauthn://docs/self-hosting/encryption-keys.md).

## What a publishable caller can learn

A publishable key is public, so anything it can do, anyone can. It can start and advance sign-in flows, read the project's public configuration, and, once a user has signed in, act as that user with their own access token. It cannot list users, read another user, or change any setting.

Until the first factor passes, a publishable caller learns nothing about an address:

- **An address that cannot sign in looks like any other.** A flow for a blocked user, a suppressed address, or an address with no account while sign-ups are off is created inert. It is answered exactly like any other flow and sends no email. Only a secret key is told the reason.
- **A wrong password takes as long.** A password checked against an address with no password does the same argon2id work as a real check, and every failed check answers no sooner than one second after it was sent, so timing does not tell them apart, nor show which users still have an imported hash.
- **Lockouts count the address entered**, whether or not it has an account.
- **A user's second factors stay hidden.** An authenticator app code or a recovery code sent before a first factor passes is refused as the wrong step, the same answer for every address.
- **Email goes out after the answer.** For a browser caller, the email is sent once the call has answered, so the call takes as long whether an email went or not. A browser caller is never told that the provider refused an email.

The [abuse rules](emailauthn://docs/security/abuse-protection.md) run the same way for every address, so a refusal tells nothing about the address either.

A project's allowed origins limit which web pages a browser lets call the product API. A script outside a browser ignores them, so they are not a defense against abuse; the abuse rules are.

## Binding a sign-in to its browser

A code or link alone does not sign anyone in. It completes a flow, and only the browser or backend that started the flow can take the result.

- **The flow is bound.** A product API caller holds a flow token, returned when the flow is created. The hosted sign-in page and the dashboard hold an `HttpOnly` `__Host-flow` cookie. A wrong or missing token is answered as a flow that does not exist. A secret key may omit the flow token, because it is already trusted.
- **A link opened elsewhere asks first.** A magic link opened in a browser that does not hold its flow spends nothing until that browser chooses to approve or deny it. Approving completes the original flow, and the original browser collects the result once, only after the person there confirms the address, so nobody is signed in unseen to an account someone else approved. Denying cancels it and writes `sign_in.failed` with the reason `link_denied`.
- **A native app's sign-in is confirmed.** An OpenID Connect public client that returns to a loopback address or a custom scheme is never signed in silently by a browser that is already signed in: the person confirms first, and `prompt=none` fails with `interaction_required`.
- **Results are single use.** A completed flow's tokens are handed out once. An OpenID Connect authorization code is valid for 1 minute and works once; presenting it again revokes the session it created.
- **PKCE.** The OpenID Connect provider requires PKCE with S256 from public clients, and accepts it from confidential clients, which also authenticate with their secret. The MCP server requires PKCE with S256 from every client.

## Accounts set up before their address is proven

A backend may create or import a user with an address nobody has proven, and give them a password. If a stranger asked for that account, they hold a way in before the address's owner arrives. So the first emailed proof of an address [removes everything registered before it](emailauthn://docs/concepts/users.md#until-the-address-is-proven), a second factor included, unless the person proving it is signed in as the user. An account that already has a verified address is left as it is: in a project that allows several addresses per user, set `emailVerified` only for an address you verified, and give no credentials to an account before its address is proven.

## Stolen sessions

A session is a refresh token and the short-lived access tokens it issues. See [Sessions](emailauthn://docs/concepts/sessions.md).

- **Refresh tokens rotate.** Each refresh returns a new refresh token, and the old one stops working after a 10-second grace that absorbs a retried request.
- **Reuse ends the session.** A spent refresh token presented after the grace means two parties hold it. The session is revoked, for the thief and the user alike, and `session.reuse_detected` is written.
- **Access tokens are short.** They last 10 minutes by default, from 1 minute to 24 hours as **Access token lifetime** in the project's **Settings**. A backend that verifies an access token locally, against the JWKS, cannot see a revocation until the token expires. One that calls `SessionService.AuthenticateSession` sees it at once. See [Verify tokens in your backend](emailauthn://docs/integrate/verify-tokens.md).
- **Revocation is yours to trigger.** Your backend can revoke one session or all of a user's, and a password reset revokes all of them. Revoking them all, blocking the user, or changing, resetting, or removing the password also cancels the flows the user left open, so nothing proven before it completes after it.

Signing keys rotate without breaking sessions. A new key is published at once and begins signing 5 minutes later, so verifiers that cache the JWKS pick it up first. The old key keeps verifying for one access-token lifetime plus 10 minutes. A rotation is therefore not an instant cutoff for tokens already issued; revoking sessions is.

## What leaves the instance

An instance needs nothing but its PostgreSQL database and your email provider. It makes no call to emailauthn.com or to any service you did not configure, and it verifies its license offline. These are every outbound connection it makes:

| Destination                                | When                                                                                  | What is sent                                                                                                                                                           |
| ------------------------------------------ | ------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Your email provider                        | Every email                                                                           | The message, the recipient, and the provider credentials.                                                                                                              |
| Your CAPTCHA provider                      | A browser caller passes a CAPTCHA, if a project or the dashboard requires one         | The token, the CAPTCHA secret, and the user's IP address.                                                                                                              |
| `api.pwnedpasswords.com`                   | A password is set or checked, if a project turns on the breach check (off by default) | The first 5 hex characters of the password's SHA-1 hash, with response padding on. Never the password or its whole hash.                                               |
| Your social providers                      | A social sign-in, and discovery for OpenID Connect and GitLab providers               | The code exchange and user info requests, with the provider's client credentials. Private addresses are refused unless `EMAILAUTHN_SOCIAL_ALLOW_PRIVATE_ISSUERS=true`. |
| An MCP client's metadata document and keys | An agent connects, only if `EMAILAUTHN_MCP_ENABLED=true`                              | A GET of the URLs the client names. `https` and public addresses only, unless `EMAILAUTHN_MCP_ALLOW_PRIVATE_CLIENTS=true`.                                             |
| Your webhook endpoints                     | Every event an endpoint subscribes to                                                 | The signed event. Private addresses are allowed.                                                                                                                       |
| Amazon SNS                                 | Delivery events from Amazon SES, if you set an SNS topic                              | A GET of the topic's signing certificate and, once, of its subscription confirmation URL.                                                                              |
| Your DNS resolver                          | A check of a sending domain                                                           | Lookups of the domain's SPF, DKIM, DMARC, and MX records.                                                                                                              |

The dashboard links to emailauthn.com's support page from its account menu. Only a person's click opens it, in their own browser.

## What each principal can do

| Principal                    | Can do                                                                                                                                                                                                                                                                                                                                            |
| ---------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Secret key** `ea_sk_`      | Everything the product API offers in its project: create and change users, set passwords, revoke sessions, read the reasons a flow cannot sign in. It belongs on your server only.                                                                                                                                                                |
| **Publishable key** `ea_pk_` | Run sign-in flows and read the public configuration. See [above](#what-a-publishable-caller-can-learn).                                                                                                                                                                                                                                           |
| **A user's access token**    | Act as that one user: their own addresses, credentials, and sessions.                                                                                                                                                                                                                                                                             |
| **Viewer**                   | Read the project: users, sessions, the security log, the email log without codes or links, and most settings. Export the project's users and its security log.                                                                                                                                                                                    |
| **Developer**                | Also manage users, API keys, webhooks, groups, and OpenID Connect clients, open stored emails with their codes and links, and change redirect URIs and allowed origins.                                                                                                                                                                           |
| **Admin**                    | Also change the project's settings, sign-in policy, abuse rules, email provider, social providers, branding, and suppressions, rotate signing keys, and manage members and invitations other than owners.                                                                                                                                         |
| **Owner**                    | Also make and remove owners, and delete the project.                                                                                                                                                                                                                                                                                              |
| **Instance admin**           | Every account listed in `EMAILAUTHN_ADMINS`, and only those. Acts as owner in every project, creates projects, and reads the instance's own security log and every project's.                                                                                                                                                                     |
| **Personal access token**    | The management API as its account, with the account's roles at the time of each call. Created only in the dashboard, after a recent sign-in; at most 20 an account. An expiry is optional, at most 366 days ahead. A read-only token is refused every change with `TOKEN_READ_ONLY`. A removed member's or deleted account's tokens stop at once. |
| **Bootstrap token**          | The management API as an instance admin, to set up an instance before anyone signs in. Not accepted by the dashboard or the MCP server, and cannot create personal access tokens. Every call it makes is logged. Unset `EMAILAUTHN_BOOTSTRAP_TOKEN_SHA256` when setup is done.                                                                    |
| **MCP connection**           | Off unless `EMAILAUTHN_MCP_ENABLED=true`. Acts as the account that approved it, with that account's roles: always reading, and changing only if the account granted write when connecting. It cannot create personal access tokens. Its changes are logged with the account as actor, the agent's name, and the source `mcp`.                     |

[Roles and members](emailauthn://docs/manage/roles.md) lists each role's permissions in full.

## What is left to you

- **TLS.** The instance serves plain HTTP. Put it behind a reverse proxy that terminates TLS, and set `EMAILAUTHN_CLIENT_IP_HEADER` so limits see real client addresses. See [Reverse proxy](emailauthn://docs/self-hosting/reverse-proxy.md).
- **The database and the keys, apart.** Restrict access to PostgreSQL and its backups. Keep `EMAILAUTHN_ENCRYPTION_KEYS` out of the database's backups, and back them up yourself: without them, nothing sealed can be opened. See [Upgrades and backups](emailauthn://docs/self-hosting/upgrades-and-backups.md).
- **The instance's environment.** It holds the encryption keys, the database URL, and any webhook URL with a token in it. Use the `_FILE` form of each secret where your platform offers secret files.
- **Your secret keys.** Keep them on your server, revoke one that leaks, and forward `endUserIpAddress` and `endUserAgent` so limits and notices see your users, not your server.
- **Verifying tokens.** Check the signature, issuer, audience, and expiry of every access token your backend accepts, and call `AuthenticateSession` where a revoked session must stop at once.
- **Who has access.** Choose instance admins, give members the least role they need, revoke personal access tokens you no longer use, and remove the bootstrap token after setup. Set `EMAILAUTHN_ADMIN_MFA=required` to make every dashboard account use a second factor.
- **Your email.** Your email provider account and your sending domain's SPF, DKIM, and DMARC decide whether sign-in email can be forged or intercepted. See [Sending domain](emailauthn://docs/manage/sending-domain.md).
- **Tuning the defaults.** Turn on CAPTCHA if publishable-key abuse appears, block disposable addresses if fake sign-ups do, and consider [new-device notices](emailauthn://docs/security/notices.md#new-device-notices).
- **Watching.** Events are kept for 365 days by default. Stream them to the tools you already watch, and alert on `session.reuse_detected`, `sign_in.locked`, and `passkey.sign_count_regressed`. See [Export and stream events](emailauthn://docs/security/export-and-streaming.md).
- **Upgrading.** Run a current version. See [Upgrades and backups](emailauthn://docs/self-hosting/upgrades-and-backups.md).
