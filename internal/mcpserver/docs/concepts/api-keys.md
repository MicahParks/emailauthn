# API keys

Every call to the product API carries a credential as `Authorization: Bearer <credential>`. It names one project, and its kind decides what the call may do. There are three kinds: a secret key, a publishable key, and a user's own access token.

## Three credentials

|                                      | Secret key       | Publishable key     | A user's access token         |
| ------------------------------------ | ---------------- | ------------------- | ----------------------------- |
| Looks like                           | `ea_sk_…`        | `ea_pk_…`           | a JWT                         |
| Where it lives                       | your server only | a browser or an app | the app the user signed in to |
| May call                             | every method     | seven methods       | the user's own account        |
| Acts for                             | the project      | anyone, untrusted   | one user                      |
| Learns why an address cannot sign in | yes              | no                  | no                            |

Keys are made on the project's **API keys** page, in its **Keys** section, with **New key**: a name and a kind (**Secret** or **Publishable**). EmailAuthn stores a secret key as a hash and shows it once, when it is created, so a lost one cannot be recovered: create a new key and revoke the old one. A publishable key can be shown again at any time.

> **Warning:** Never put a secret key in a web page, a mobile app, or a public repository.
> Anyone who holds it can read and delete every user in the project.

A user's access token is the `accessToken` a sign-in returned (see [Access tokens](emailauthn://docs/concepts/access-tokens.md)). Sent as the credential, it lets your app call the API as that user, from the browser or the device, with no key of yours. EmailAuthn checks it as `AuthenticateSession` does, so a revoked session or a blocked user is refused at once. An access token an [OpenID Connect](emailauthn://docs/integrate/openid-connect.md) client received is not one: as the credential it fails with `ACCESS_TOKEN_INVALID`.

## What each credential may call

| Method                                                                           | Secret                      | Publishable            | User's token                                                           |
| -------------------------------------------------------------------------------- | --------------------------- | ---------------------- | ---------------------------------------------------------------------- |
| `FlowService.CreateFlow`, `GetFlow`, `AdvanceFlow`, `VerifyEmailLink`            | yes                         | yes                    | yes                                                                    |
| `ProjectConfigService.GetProjectConfig`                                          | yes                         | yes                    | yes                                                                    |
| `SessionService.RefreshSession`                                                  | yes                         | yes                    |                                                                        |
| `SessionService.RevokeSession`                                                   | by `refreshToken` or `name` | by `refreshToken` only | by `refreshToken`, or by `name` for its own user                       |
| `SessionService.GetSession`, `ListSessions`, `RevokeUserSessions`                | yes                         |                        | its own user                                                           |
| `SessionService.AuthenticateSession`                                             | yes                         |                        |                                                                        |
| `UserService.GetUser`                                                            | yes                         |                        | itself, without `metadata`                                             |
| `UserService.UpdateUser`                                                         | yes                         |                        | itself, `displayName` only                                             |
| `UserService.CreateUser`, `ImportUsers`, `LookupUser`, `ListUsers`, `DeleteUser` | yes                         |                        |                                                                        |
| `UserEmailService.ListUserEmails`, `DeleteUserEmail`, `SetPrimaryUserEmail`      | yes                         |                        | its own user                                                           |
| `UserEmailService.CreateUserEmail`, `ChangeUserEmail`                            | yes                         |                        |                                                                        |
| `PasswordService`, `TotpService`, `PasskeyService`, `SocialIdentityService`      | yes                         |                        | its own user, except `SetUserPassword` and `RequireUserPasswordChange` |
| `GroupService`                                                                   | yes                         |                        |                                                                        |

Each method in the [API reference](emailauthn://docs/reference.md) says which credentials it accepts. A publishable key or a user's token that calls a method it may not fails with `SECRET_KEY_REQUIRED`. So does a publishable key that asks `CreateFlow` or `AdvanceFlow` for `EMAIL_DELIVERY_RETURNED`, `skipSession`, `requestId`, or a named `user` or `session`. A user's token that names another user fails with `NOT_FOUND`; `CreateFlow` ignores the name and uses the token's own user.

### What a user's token may start

With a user's token, `CreateFlow` starts `FLOW_INTENT_REAUTHENTICATE`, `FLOW_INTENT_VERIFY_EMAIL`, `FLOW_INTENT_CHANGE_EMAIL`, or `FLOW_INTENT_LINK_IDENTITY`, always for that user. A `SIGN_IN` flow fails with `PERMISSION_DENIED`: the user is signed in already. See [Sign-in flows](emailauthn://docs/concepts/flows.md#intents).

### The reauthentication window

A user's token changes a credential or an address only after a recent sign-in. The session's `authTime` must be within the project's reauthentication window, 10 minutes by default, and its assurance level must be 2 when the user holds a second factor that counts. These calls are checked:

- `DeleteUserEmail` and `SetPrimaryUserEmail`;
- `CreateFlow` for `VERIFY_EMAIL`, `CHANGE_EMAIL`, or `LINK_IDENTITY`;
- `ChangePassword` without the current password, and `DeleteUserPassword`;
- adding, confirming, or removing an authenticator app, and replacing recovery codes;
- adding or removing a passkey (listing and renaming are not checked);
- unlinking a social account.

When the session is not recent enough, the call fails with `REAUTHENTICATION_REQUIRED`, and the error's metadata carries `required_aal` and `max_age_seconds`. Run a `REAUTHENTICATE` flow with the same token, then retry. A secret key is never checked: your backend decides for itself. The window is set on the project's **Sign-in methods** page; see [Sign-in policy](emailauthn://docs/sign-in/policy.md).

## Trusted and untrusted callers

Only a secret key is trusted. A publishable key and a user's token are treated as untrusted:

- The end user's IP address and user agent are taken from the connection. `endUserIpAddress` and `endUserAgent` need a secret key.
- When an address cannot sign in, the response does not say so. See [the inert flow](emailauthn://docs/concepts/flows.md#addresses-that-cannot-sign-in).
- When the project requires a CAPTCHA, a flow started with a publishable key or a user's token must pass one before its first email or password. See [Abuse protection](emailauthn://docs/security/abuse-protection.md).

## Allowed origins

A browser sends an `Origin` header with every cross-origin request. When a request made with a publishable key or a user's token has one, it must match one of the project's allowed origins exactly, or the call fails with `ORIGIN_NOT_ALLOWED`. A secret key is not checked.

- An origin is `scheme://host[:port]` with no path: `https://app.example.com`.
- It must be `https`. `http` is accepted for `localhost`, `127.0.0.1`, `[::1]`, and `*.localhost`.
- A project holds up to 50.
- A request with no `Origin` header passes. Native apps send none, so this list does not restrict them.

Set them in the **Allowed origins** section of the project's **API keys** page. A browser cannot use a publishable key until its origin is listed. Allowed origins also decide where passkeys may be used; see [Passkeys](emailauthn://docs/sign-in/passkeys.md).

The API answers CORS preflights from any origin, because a preflight carries no credential. The allowlist is enforced on the request itself.

## Expiry and revocation

- A key made with the [management API](emailauthn://docs/manage/management-api.md)'s `ApiKeyService.CreateApiKey` may carry an `expireTime`. It stops working at that time, and the time cannot be changed afterwards. A key made in the dashboard does not expire.
- **Revoke** stops a key at once. It stays in the list, marked revoked, and shows when **Show revoked** is on.
- The **Last used** column shows when each key was last used, to the hour.

A missing, malformed, revoked, or expired key fails with `API_KEY_INVALID`. An access token that cannot be verified, has expired, or belongs to another project fails with `ACCESS_TOKEN_INVALID`.

## Rotating a key

1. Create a second key of the same kind in the same project.
2. Deploy it.
3. Watch the old key's last-used time stop moving, then revoke it.

Both keys work in between, so nothing has to happen at the same moment.

## Request rate limit

There is none: an instance answers as many requests as it can serve. The email rate limits are per address and per IP address, to protect your users' inboxes; see [Abuse protection](emailauthn://docs/security/abuse-protection.md).
