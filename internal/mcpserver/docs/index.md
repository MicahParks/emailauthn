# EmailAuthn

EmailAuthn is a self-hosted identity provider. No MAU pricing. Data in your PostgreSQL. Users sign in with an email code, a magic link, a password, a passkey, or a social provider. Full 2FA support for passkeys, TOTP, and recovery codes. Add it to a web page with drop-in components, to a mobile app or backend with seven SDKs, or use it as an OpenID Connect provider.

[Quickstart](emailauthn://docs/quickstart.md)
[Build with AI](emailauthn://docs/build-with-ai.md)

## What it does

- **OpenID Connect provider (optional).** A hosted sign-in page with single sign-on across a project's apps ([OpenID Connect](emailauthn://docs/integrate/openid-connect.md)).
- **Sign-in.** [Email](emailauthn://docs/sign-in/email.md), [passwords](emailauthn://docs/sign-in/passwords.md), [passkeys](emailauthn://docs/sign-in/passkeys.md), [social providers](emailauthn://docs/sign-in/social.md), and [MFA](emailauthn://docs/sign-in/mfa.md), chosen by each project's [sign-in policy](emailauthn://docs/sign-in/policy.md).
- **Users.** One address each or several, [groups](emailauthn://docs/concepts/groups.md), custom claims, and imports with password hashes ([Users](emailauthn://docs/concepts/users.md)).
- **Sessions.** A short-lived JWT access token and a rotating refresh token ([Sessions](emailauthn://docs/concepts/sessions.md)).
- **Drop-in components.** A sign-in form, user button, and account profile for any framework or React ([Components](emailauthn://docs/integrate/components.md)).
- **API and SDKs.** Everything the components do, from Go, TypeScript, Python, Kotlin, Swift, Dart, or Rust ([SDKs](emailauthn://docs/sdks.md)).
- **Management as code.** A dashboard, a [management API](emailauthn://docs/manage/management-api.md), a [Terraform provider](emailauthn://docs/manage/terraform.md), and an [MCP server](emailauthn://docs/manage/mcp.md).
- **Security log.** Every sign-in and change, exported or streamed to your SIEM ([Security log](emailauthn://docs/security/security-log.md)).

## Who it is for

Products, web or mobile, where every user has an email address. The address anchors the account: it is the default way in, the way back after a lost password, and where security notices go.

## What it is not

- **Not an authorization system.** It says who a user is, which groups they are in, and how they signed in. What that user may do is your code's decision.
- **Not a workforce identity system.** There is no SAML, no SCIM, and no directory sync ([not supported](emailauthn://docs/integrate/openid-connect.md#not-supported)).
- **Not phone-based.** It sends no SMS and makes no calls: codes and links go by email, through your own provider and sending domain.

## How a sign-in works

Every sign-in is a [flow](emailauthn://docs/concepts/flows.md), which the project's policy steers from step to step.

1. **Start.** Your page, the sign-in component, or your server sends an address to `CreateFlow`, or the user picks a passkey or a social provider.
2. **Prove.** Each answer is an `AdvanceFlow` call: the emailed code or link, a password, a passkey, the provider's return, and a second factor if the project asks for one.
3. **Complete.** The flow ends with the user, a session, a short-lived access token, and a refresh token.
4. **Verify.** Your backend checks the access token on each request, locally against the project's public keys or with `AuthenticateSession`, and renews it with `RefreshSession`.

Until you connect an email provider, a project sends nothing and keeps each message, with its code and link, in the dashboard's [email log](emailauthn://docs/manage/email-log.md).

## Self-hosting

EmailAuthn runs as one Docker image or Linux binary beside PostgreSQL, which holds the users, their credentials, and their sessions. You run the instance, its database, and its backups: [Deploy](emailauthn://docs/deploy.md) covers Docker Compose, Linux, Kubernetes, and three hosting platforms. An instance makes no call to emailauthn.com, has no request rate limit, and runs every feature.

Self-hosting is free for personal use, for nonprofits and the public sector at any size, for small businesses, and for evaluating it for less than 32 days; anyone else buys a [license key](emailauthn://docs/self-hosting/licenses.md), valid forever with a year of updates. Start with the [self-hosting quickstart](emailauthn://docs/self-hosting/quickstart.md).

## Where to go next

- [Drop-in components](emailauthn://docs/integrate/components.md): A sign-in form, user button, and account profile for any framework or
  React.
- [Browser and mobile apps](emailauthn://docs/integrate/browser-and-mobile.md): Draw your own sign-in screens on the product API with a publishable key.
- [Verify tokens](emailauthn://docs/integrate/verify-tokens.md): Check the access token on each request to your backend.
- [OpenID Connect](emailauthn://docs/integrate/openid-connect.md): Sign users in to software you did not write, with a hosted page and no SDK.
- [Sign-in policy](emailauthn://docs/sign-in/policy.md): Choose a project's sign-in methods, second factors, and sign-ups.
- [Security](emailauthn://docs/security/security-log.md): The security log, exports and streaming, notices to users, and the threat
  model.
