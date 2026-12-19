# Sessions

A session is one user signed in on one device. It comes with a short-lived access token that your backend verifies, and a refresh token that keeps the session alive.

## What a sign-in returns

A `SIGN_IN` or `RESET_PASSWORD` [flow](emailauthn://docs/concepts/flows.md) that completes creates the session and returns three things in its `result`, unless it was started with `skipSession`.

|                | What it is                                                                               | Lifetime                                                                                                 |
| -------------- | ---------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------- |
| `session`      | The record, named `projects/{project}/users/{user}/sessions/{session}`.                  | The project's session lifetime, 30 days by default.                                                      |
| `accessToken`  | A signed JWT naming the user and the session. Send it to your backend with each request. | The project's access token lifetime, 10 minutes by default. `accessTokenExpireTime` is the exact moment. |
| `refreshToken` | An opaque string starting with `ea_rt_`. It buys the next access token.                  | Until it is used once, or the session ends.                                                              |

[Access tokens](emailauthn://docs/concepts/access-tokens.md) covers the JWT, and [Verify tokens in your backend](emailauthn://docs/integrate/verify-tokens.md) how to check it. This page covers everything else.

## The session

| Field                                         | Meaning                                                                                                                              |
| --------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------ |
| `name`                                        | `projects/{project}/users/{user}/sessions/{session}`. The session ID is the `sid` claim.                                             |
| `createTime`, `lastRefreshTime`, `expireTime` | When it began, last refreshed, and ends.                                                                                             |
| `revokeTime`, `revokeCause`                   | When and why it was revoked. See [Revoking](#revoking).                                                                              |
| `ipAddress`, `userAgent`                      | Where the sign-in came from: the values your backend forwarded, or the connection's own.                                             |
| `amr`                                         | How the user last authenticated on this session, as [RFC 8176](https://www.rfc-editor.org/rfc/rfc8176) method references. See below. |
| `aal`                                         | The assurance of that authentication: 1, or 2 with a second factor.                                                                  |
| `authTime`                                    | When the user last authenticated on this session: at sign-in, or at a later reauthentication.                                        |
| `oidcClientId`                                | The OpenID Connect client that created the session, if one did.                                                                      |
| `current`                                     | True for the session of the access token that made the request.                                                                      |

`amr`, `aal`, and `authTime` describe the last authentication, not the first. A [`REAUTHENTICATE` flow](emailauthn://docs/concepts/flows.md#intents) updates all three on the same session and returns a new access token that carries them.

| `amr` value | Method                                                   |
| ----------- | -------------------------------------------------------- |
| `email`     | An emailed code or link.                                 |
| `pwd`       | A password.                                              |
| `otp`       | An authenticator app code.                               |
| `rec`       | A recovery code.                                         |
| `hwk`       | A passkey bound to one device.                           |
| `swk`       | A passkey that syncs between devices.                    |
| `user`      | The passkey verified the user, with a PIN or biometric.  |
| `fed`       | A social provider.                                       |
| `mfa`       | A second factor raised the sign-in to assurance level 2. |

## Refreshing

Call `RefreshSession` with the refresh token when the access token has expired or is about to. It works with a secret key or a publishable key.

**Refresh a session** `POST /emailauthn.v1.SessionService/RefreshSession`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.SessionService/RefreshSession \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "refreshToken": "ea_rt_AaG-BIEWcWa_0rio-AAAAAAx3k...",
    "endUserIpAddress": "203.0.113.7",
    "endUserAgent": "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)"
  }'
```

Go:

```go
request := emailauthnv1.RefreshSessionRequest_builder{
	RefreshToken:     proto.String("ea_rt_AaG-BIEWcWa_0rio-AAAAAAx3k..."),
	EndUserIpAddress: proto.String("203.0.113.7"),
	EndUserAgent:     proto.String("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)"),
}.Build()
refreshed, err := client.Sessions.RefreshSession(ctx, request)
if err != nil {
	return err
}
accessToken, refreshToken := refreshed.GetAccessToken(), refreshed.GetRefreshToken()
```

TypeScript:

```typescript
const refreshed = await client.sessions.refreshSession({
  refreshToken: "ea_rt_AaG-BIEWcWa_0rio-AAAAAAx3k...",
  endUserIpAddress: "203.0.113.7",
  endUserAgent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)",
});
const { accessToken, refreshToken } = refreshed;
```

Python:

```python
from emailauthn.v1.session_service_pb import RefreshSessionRequest

refreshed = client.sessions.refresh_session(
    RefreshSessionRequest(
        refresh_token="ea_rt_AaG-BIEWcWa_0rio-AAAAAAx3k...",
        end_user_ip_address="203.0.113.7",
        end_user_agent="Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)",
    )
)
access_token, refresh_token = refreshed.access_token, refreshed.refresh_token
```

Kotlin:

```kotlin
import com.emailauthn.v1.refreshSessionRequest

val refreshed = emailAuthn.sessions.refreshSession(
    refreshSessionRequest {
        refreshToken = "ea_rt_AaG-BIEWcWa_0rio-AAAAAAx3k..."
        endUserIpAddress = "203.0.113.7"
        endUserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)"
    },
).getOrThrow()
val accessToken = refreshed.accessToken
val refreshToken = refreshed.refreshToken
```

Swift:

```swift
let refreshed = try await emailauthn.sessions.refreshSession(
    request: .with {
        $0.refreshToken = "ea_rt_AaG-BIEWcWa_0rio-AAAAAAx3k..."
        $0.endUserIpAddress = "203.0.113.7"
        $0.endUserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)"
    }
).result.get()
let accessToken = refreshed.accessToken
let refreshToken = refreshed.refreshToken
```

Dart:

```dart
final refreshed = await client.sessions.refreshSession(
  RefreshSessionRequest(
    refreshToken: 'ea_rt_AaG-BIEWcWa_0rio-AAAAAAx3k...',
    endUserIpAddress: '203.0.113.7',
    endUserAgent: 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)',
  ),
);
final accessToken = refreshed.accessToken;
final refreshToken = refreshed.refreshToken;
```

Rust:

```rust
let refreshed = client
    .sessions
    .refresh_session(
        v1::RefreshSessionRequest::default()
            .with_refresh_token("ea_rt_AaG-BIEWcWa_0rio-AAAAAAx3k...")
            .with_end_user_ip_address("203.0.113.7")
            .with_end_user_agent("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)"),
    )
    .await?
    .into_owned();
let access_token = refreshed.access_token.unwrap_or_default();
let refresh_token = refreshed.refresh_token.unwrap_or_default();
```

**Response**

```json
{
  "session": {
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/sessions/01a1be04-8116-7166-bfd2-b8a8f80b6405",
    "createTime": "2026-11-09T01:55:41.660963Z",
    "lastRefreshTime": "2026-11-09T02:04:12.614210Z",
    "expireTime": "2026-12-09T01:55:41.662087Z",
    "ipAddress": "203.0.113.7",
    "userAgent": "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)",
    "amr": [
      "email"
    ],
    "aal": 1,
    "authTime": "2026-11-09T01:55:41.660963Z",
    "oidcClientId": "",
    "revokeCause": "SESSION_REVOKE_CAUSE_UNSPECIFIED"
  },
  "accessToken": "eyJhbGciOiJSUzI1NiIsImtpZCI6IjAxYTFiZTA0LTU4OTEtNzE5Ny05OWQ5LTE0MDgyMDdlZDI5YyIsInR5cCI6ImF0K2p3dCJ9...",
  "accessTokenExpireTime": "2026-11-09T02:14:12.616520378Z",
  "refreshToken": "ea_rt_AaG-BIEWcWa_0rio-AAAAAEq9v..."
}
```

Each refresh returns a **new** refresh token and retires the one you sent. Store the new one in place of the old one every time. The new access token is built from the user as they are now: their primary address, groups, and custom claims.

A backend that refreshes with a secret key can send `endUserIpAddress` and `endUserAgent`, as it does when it starts a flow. They are recorded on the event a refresh writes when it detects reuse. Any other caller is recorded with the connection's own.

### Reuse detection

Because each refresh token works once, a token that turns up a second time means two parties hold it. EmailAuthn then revokes the session, ends the hosted-page sign-in it came from if there is one, writes a `session.reuse_detected` event, and fails the call with `REFRESH_TOKEN_REUSED`. The user signs in again.

### The 10-second grace

Two tabs, or a retried request, can send the same refresh token at nearly the same moment. To keep that from ending the session, the token that was just replaced stays acceptable for 10 seconds. A call that presents it in that window gets a fresh access token and the **current** refresh token, the same one the first call received. Nothing rotates a second time, so both callers end up holding the same token.

After 10 seconds the replaced token is reuse. A token older than the one just replaced is always reuse.

### When a refresh fails

| Reason                  | Meaning                                                               | What to do     |
| ----------------------- | --------------------------------------------------------------------- | -------------- |
| `REFRESH_TOKEN_INVALID` | The token is malformed, from another project, or its session is gone. | Sign in again. |
| `REFRESH_TOKEN_REUSED`  | A spent token was presented. The session is now revoked.              | Sign in again. |
| `SESSION_EXPIRED`       | The session passed its lifetime or its idle lifetime.                 | Sign in again. |
| `SESSION_REVOKED`       | The session was revoked, as blocking its user does.                   | Sign in again. |

## Lifetimes

A session ends at the first of these:

- **The session lifetime** after it was created: 30 days by default, 1 hour to 400 days. Refreshing does not extend it.
- **The idle lifetime** without a refresh, when the project sets one: up to 400 days. It is off by default.
- **Revocation.**

The access token lifetime is 1 minute to 24 hours, 10 minutes by default. All three lifetimes are on the project's **Settings** page; see [Projects](emailauthn://docs/concepts/projects.md). A new session lifetime applies to sessions created after the change. A new idle lifetime applies to every session, the existing ones included. A new access token lifetime applies to each token issued after the change. A session's record is deleted 30 days after it expires.

## Revoking

Sign a user out by revoking the session. With the refresh token, any key may do it:

**Revoke a session** `POST /emailauthn.v1.SessionService/RevokeSession`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.SessionService/RevokeSession \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "refreshToken": "ea_rt_AaG-BIEWcWa_0rio-AAAAAEq9v..."
  }'
```

Go:

```go
request := emailauthnv1.RevokeSessionRequest_builder{
	RefreshToken: proto.String("ea_rt_AaG-BIEWcWa_0rio-AAAAAEq9v..."),
}.Build()
revoked, err := client.Sessions.RevokeSession(ctx, request)
if err != nil {
	return err
}
revokeTime := revoked.GetSession().GetRevokeTime().AsTime()
```

TypeScript:

```typescript
const { session } = await client.sessions.revokeSession({
  target: {
    case: "refreshToken",
    value: "ea_rt_AaG-BIEWcWa_0rio-AAAAAEq9v...",
  },
});
console.log(session?.name);
```

Python:

```python
from emailauthn.v1.session_service_pb import RevokeSessionRequest
from protobuf import Oneof

revoked = client.sessions.revoke_session(
    RevokeSessionRequest(
        target=Oneof("refresh_token", "ea_rt_AaG-BIEWcWa_0rio-AAAAAEq9v...")
    )
)
session = revoked.session
```

Kotlin:

```kotlin
import com.emailauthn.v1.revokeSessionRequest

val revoked = emailAuthn.sessions.revokeSession(
    revokeSessionRequest { refreshToken = "ea_rt_AaG-BIEWcWa_0rio-AAAAAEq9v..." },
).getOrThrow()
println(revoked.session.name)
```

Swift:

```swift
let revoked = try await emailauthn.sessions.revokeSession(
    request: .with {
        $0.refreshToken = "ea_rt_AaG-BIEWcWa_0rio-AAAAAEq9v..."
    }
).result.get()
print(revoked.session.revokeTime.date)
```

Dart:

```dart
final revoked = await client.sessions.revokeSession(
  RevokeSessionRequest(refreshToken: 'ea_rt_AaG-BIEWcWa_0rio-AAAAAEq9v...'),
);
print(revoked.session.revokeTime.toDateTime());
```

Rust:

```rust
let revoked = client
    .sessions
    .revoke_session(v1::RevokeSessionRequest {
        target: Some(v1::revoke_session_request::Target::RefreshToken(
            "ea_rt_AaG-BIEWcWa_0rio-AAAAAEq9v...".into(),
        )),
        ..Default::default()
    })
    .await?
    .into_owned();
let session = revoked.session;
```

**Response**

```json
{
  "session": {
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/sessions/01a1be04-8116-7166-bfd2-b8a8f80b6405",
    "createTime": "2026-11-09T01:55:41.660963Z",
    "lastRefreshTime": "2026-11-09T02:04:12.614210Z",
    "expireTime": "2026-12-09T01:55:41.662087Z",
    "revokeTime": "2026-11-09T03:10:10.253558Z",
    "ipAddress": "203.0.113.7",
    "userAgent": "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)",
    "amr": [
      "email"
    ],
    "aal": 1,
    "authTime": "2026-11-09T01:55:41.660963Z",
    "oidcClientId": "",
    "revokeCause": "SESSION_REVOKE_CAUSE_SIGN_OUT"
  }
}
```

A secret key may also revoke by name, without holding the refresh token, and so may the user's own access token for one of the user's sessions:

```json
{
  "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/sessions/01a1be04-8116-7166-bfd2-b8a8f80b6405"
}
```

`RevokeUserSessions` ends every session a user has, with a secret key or the user's own token. It also ends the user's sign-ins on the hosted page, so each [OpenID Connect](emailauthn://docs/integrate/openid-connect.md) client asks them to sign in again. Flows the user left open are cancelled too, except a sign-in or reset that has proven nothing yet. It returns `revokedCount`.

**Revoke every session of a user** `POST /emailauthn.v1.SessionService/RevokeUserSessions`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.SessionService/RevokeUserSessions \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "user": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
  }'
```

Go:

```go
request := emailauthnv1.RevokeUserSessionsRequest_builder{
	User: proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"),
}.Build()
revoked, err := client.Sessions.RevokeUserSessions(ctx, request)
if err != nil {
	return err
}
revokedCount := revoked.GetRevokedCount()
```

TypeScript:

```typescript
const { revokedCount } = await client.sessions.revokeUserSessions({
  user: "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
});
console.log(revokedCount);
```

Python:

```python
from emailauthn.v1.session_service_pb import RevokeUserSessionsRequest

response = client.sessions.revoke_user_sessions(
    RevokeUserSessionsRequest(user="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e")
)
print(response.revoked_count)
```

Kotlin:

```kotlin
import com.emailauthn.v1.revokeUserSessionsRequest

val revoked = emailAuthn.sessions.revokeUserSessions(
    revokeUserSessionsRequest { user = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e" },
).getOrThrow()
println(revoked.revokedCount)
```

Swift:

```swift
let revoked = try await emailauthn.sessions.revokeUserSessions(
    request: .with {
        $0.user = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
    }
).result.get()
print(revoked.revokedCount)
```

Dart:

```dart
final response = await client.sessions.revokeUserSessions(
  RevokeUserSessionsRequest(
    user: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e',
  ),
);
print(response.revokedCount);
```

Rust:

```rust
let revoked = client
    .sessions
    .revoke_user_sessions(
        v1::RevokeUserSessionsRequest::default()
            .with_user("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"),
    )
    .await?
    .into_owned();
let revoked_count = revoked.revoked_count.unwrap_or_default();
```

**Response**

```json
{
  "revokedCount": 2
}
```

With the user's own token, `keepCurrent` keeps the session that made the call: a "sign out other devices" button. A secret key that sends it fails with `INVALID_ARGUMENT`.

A backend that revokes with a secret key can send `endUserIpAddress` and `endUserAgent` on `RevokeSession` and `RevokeUserSessions`, as it can on a refresh. They are recorded with the `session.revoked` event. Any other caller is recorded with the connection's own.

Revoking a session that is already revoked succeeds and changes nothing.

| `revokeCause`                           | What ended the session                                                                                                                                                                                                                                                             |
| --------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `SESSION_REVOKE_CAUSE_SIGN_OUT`         | `RevokeSession` with the refresh token, or an OpenID Connect client revoking it.                                                                                                                                                                                                   |
| `SESSION_REVOKE_CAUSE_USER`             | The user, with their own access token.                                                                                                                                                                                                                                             |
| `SESSION_REVOKE_CAUSE_ADMIN`            | A project member, in the dashboard or the management API.                                                                                                                                                                                                                          |
| `SESSION_REVOKE_CAUSE_PASSWORD_CHANGED` | A password change or reset that ends other sessions, or the first emailed proof of the user's address, which [ends those before it](emailauthn://docs/concepts/users.md#until-the-address-is-proven). See [Passwords](emailauthn://docs/sign-in/passwords.md). |
| `SESSION_REVOKE_CAUSE_USER_BLOCKED`     | The user was [blocked](emailauthn://docs/concepts/users.md#blocking).                                                                                                                                                                                                    |
| `SESSION_REVOKE_CAUSE_LOGOUT`           | An OpenID Connect client's logout ended the hosted-page sign-in it came from.                                                                                                                                                                                                      |
| `SESSION_REVOKE_CAUSE_REUSE_DETECTED`   | A spent refresh token, or a spent authorization code, was presented.                                                                                                                                                                                                               |
| `SESSION_REVOKE_CAUSE_SECRET_KEY`       | `RevokeSession` or `RevokeUserSessions` with a secret key.                                                                                                                                                                                                                         |

### What revocation stops, and when

- `RefreshSession` fails at once with `SESSION_REVOKED`.
- `AuthenticateSession`, and every call made with the session's access token as the credential, fail at once with `SESSION_REVOKED`.
- An access token already issued still passes **local** verification until it expires, at most one access token lifetime later. Local verification checks a signature and cannot see the session.

Choose a short access token lifetime, or call `AuthenticateSession` on the requests where a revoked session must not get through.

## Sessions from OpenID Connect

A session created by the OpenID Connect token endpoint records its client in `oidcClientId`, and its access token's `aud` names both the project and the client. Only the client refreshes it, at the token endpoint, where the client authenticates and its access rule is checked again. `RefreshSession` in the product API refuses its refresh token with `REFRESH_TOKEN_INVALID`, and spends nothing. Its access token does not act as the user on the product API either, though `AuthenticateSession` with a secret key verifies it. See [OpenID Connect](emailauthn://docs/integrate/openid-connect.md).

## Listing sessions

A secret key, or the user's own access token, can read one session or list a user's sessions, newest first, 50 to a page by default and up to 200. `showInactive` adds revoked and expired ones. A user's token can only name its own user; any other is `NOT_FOUND`.

**List a user's sessions** `POST /emailauthn.v1.SessionService/ListSessions`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.SessionService/ListSessions \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "parent": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
    "pageSize": 50
  }'
```

Go:

```go
request := emailauthnv1.ListSessionsRequest_builder{
	Parent:   proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"),
	PageSize: proto.Int32(50),
}.Build()
page, err := client.Sessions.ListSessions(ctx, request)
if err != nil {
	return err
}
sessions, nextPageToken := page.GetSessions(), page.GetNextPageToken()
```

TypeScript:

```typescript
const { sessions, nextPageToken } = await client.sessions.listSessions({
  parent: "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
  pageSize: 50,
});
console.log(sessions.map((session) => session.name));
```

Python:

```python
from emailauthn.v1.session_service_pb import ListSessionsRequest

response = client.sessions.list_sessions(
    ListSessionsRequest(
        parent="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
        page_size=50,
    )
)
for session in response.sessions:
    print(session.name)
```

Kotlin:

```kotlin
import com.emailauthn.v1.listSessionsRequest

val page = emailAuthn.sessions.listSessions(
    listSessionsRequest {
        parent = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
        pageSize = 50
    },
).getOrThrow()
page.sessionsList.forEach { println(it.name) }
val nextPageToken = page.nextPageToken
```

Swift:

```swift
let page = try await emailauthn.sessions.listSessions(
    request: .with {
        $0.parent = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
        $0.pageSize = 50
    }
).result.get()
print(page.sessions.map(\.name), page.nextPageToken)
```

Dart:

```dart
final response = await client.sessions.listSessions(
  ListSessionsRequest(
    parent: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e',
    pageSize: 50,
  ),
);
for (final session in response.sessions) {
  print(session.name);
}
```

Rust:

```rust
let response = client
    .sessions
    .list_sessions(
        v1::ListSessionsRequest::default()
            .with_parent("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e")
            .with_page_size(50),
    )
    .await?
    .into_owned();
let sessions = response.sessions;
```

**Response**

```json
{
  "sessions": [
    {
      "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/sessions/01a1be04-8116-7166-bfd2-b8a8f80b6405",
      "createTime": "2026-11-09T01:55:41.660963Z",
      "lastRefreshTime": "2026-11-09T01:55:41.660963Z",
      "expireTime": "2026-12-09T01:55:41.662087Z",
      "ipAddress": "203.0.113.7",
      "userAgent": "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)",
      "amr": [
        "email"
      ],
      "aal": 1,
      "authTime": "2026-11-09T01:55:41.660963Z",
      "oidcClientId": "",
      "current": false,
      "revokeCause": "SESSION_REVOKE_CAUSE_UNSPECIFIED"
    }
  ],
  "nextPageToken": ""
}
```

**Get a session** `POST /emailauthn.v1.SessionService/GetSession`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.SessionService/GetSession \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/sessions/01a1be04-8116-7166-bfd2-b8a8f80b6405"
  }'
```

Go:

```go
request := emailauthnv1.GetSessionRequest_builder{
	Name: proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/sessions/01a1be04-8116-7166-bfd2-b8a8f80b6405"),
}.Build()
response, err := client.Sessions.GetSession(ctx, request)
if err != nil {
	return err
}
session := response.GetSession()
```

TypeScript:

```typescript
const { session } = await client.sessions.getSession({
  name: "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/sessions/01a1be04-8116-7166-bfd2-b8a8f80b6405",
});
console.log(session?.ipAddress, session?.userAgent);
```

Python:

```python
from emailauthn.v1.session_service_pb import GetSessionRequest

response = client.sessions.get_session(
    GetSessionRequest(
        name="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/sessions/01a1be04-8116-7166-bfd2-b8a8f80b6405"
    )
)
session = response.session
```

Kotlin:

```kotlin
import com.emailauthn.v1.getSessionRequest

val session = emailAuthn.sessions.getSession(
    getSessionRequest {
        name = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/sessions/01a1be04-8116-7166-bfd2-b8a8f80b6405"
    },
).getOrThrow().session
println(session.userAgent)
```

Swift:

```swift
let session = try await emailauthn.sessions.getSession(
    request: .with {
        $0.name = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/sessions/01a1be04-8116-7166-bfd2-b8a8f80b6405"
    }
).result.get().session
print(session.expireTime.date)
```

Dart:

```dart
final response = await client.sessions.getSession(
  GetSessionRequest(
    name: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/sessions/01a1be04-8116-7166-bfd2-b8a8f80b6405',
  ),
);
print(response.session.expireTime.toDateTime());
```

Rust:

```rust
let response = client
    .sessions
    .get_session(v1::GetSessionRequest::default().with_name(
        "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/sessions/01a1be04-8116-7166-bfd2-b8a8f80b6405",
    ))
    .await?
    .into_owned();
let session = response.session;
```

The dashboard shows the same list in the **Sessions** section of a user's page.

## Storing the tokens

- Keep the refresh token where scripts and other apps cannot read it: an `HttpOnly`, `Secure` cookie set by your backend, or the platform's keychain or keystore in a mobile app. See [Browser and mobile apps](emailauthn://docs/integrate/browser-and-mobile.md).
- Treat the access token as a bearer credential. It is short-lived so that a leaked one stops working soon.
- If your backend runs the flows and keeps its own session cookie, you can complete them [without an EmailAuthn session](emailauthn://docs/concepts/flows.md#complete-without-a-session) and skip the tokens.
