# SessionService

Refreshes, inspects, and revokes sessions.

Each method is a `POST` to `{base}/emailauthn.v1.SessionService/{Method}` with a JSON body; `{base}` is your instance's public URL plus `/api`, such as `https://auth.example.com/api`. Fields are listed by their JSON names. [API overview](emailauthn://docs/reference.md) covers authentication, types, and pagination; [Errors](emailauthn://docs/reference/errors.md) lists every reason a call can fail with.

---

## RefreshSession

`POST /emailauthn.v1.SessionService/RefreshSession`

Trades a refresh token for new tokens; a spent refresh token revokes the session. Secret or publishable key. [AIP-136](https://google.aip.dev/136).

Accepts a secret key or a publishable key.

### Request

- `refreshToken` (string · required)
- `endUserIpAddress` (string): Secret key only.
- `endUserAgent` (string)

### Response

- `session` (Session): See [Session](emailauthn://docs/reference/session-service.md#session).
- `accessToken` (string)
- `accessTokenExpireTime` (Timestamp)
- `refreshToken` (string)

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

---

## RevokeSession

`POST /emailauthn.v1.SessionService/RevokeSession`

Publishable key by refresh token; secret key by name; a user's access token for its own sessions. [AIP-136](https://google.aip.dev/136).

Accepts a secret key, a publishable key, or a user's access token.

### Request

- `name` (string · one of target): `projects/{project}/users/{user}/sessions/{session}`.
- `refreshToken` (string · one of target)
- `endUserIpAddress` (string): Secret key only.
- `endUserAgent` (string)

Set exactly one of `name` or `refreshToken`; one is required.

### Response

- `session` (Session): See [Session](emailauthn://docs/reference/session-service.md#session).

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

---

## AuthenticateSession

`POST /emailauthn.v1.SessionService/AuthenticateSession`

Verifies an access token and that its session is live. Secret key only; not NO_SIDE_EFFECTS because the request carries the token. [AIP-136](https://google.aip.dev/136).

Accepts a secret key only.

### Request

- `accessToken` (string · required)

### Response

- `session` (Session): See [Session](emailauthn://docs/reference/session-service.md#session).
- `user` (User): See [User](emailauthn://docs/reference/user-service.md#user).

**Authenticate an access token** `POST /emailauthn.v1.SessionService/AuthenticateSession`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.SessionService/AuthenticateSession \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "accessToken": "eyJhbGciOiJSUzI1NiIsImtpZCI6IjAxYTFiZTA0LTU4OTEtNzE5Ny05OWQ5LTE0MDgyMDdlZDI5YyIsInR5cCI6ImF0K2p3dCJ9..."
  }'
```

Go:

```go
request := emailauthnv1.AuthenticateSessionRequest_builder{
	AccessToken: proto.String("eyJhbGciOiJSUzI1NiIsImtpZCI6IjAxYTFiZTA0LTU4OTEtNzE5Ny05OWQ5LTE0MDgyMDdlZDI5YyIsInR5cCI6ImF0K2p3dCJ9..."),
}.Build()
authenticated, err := client.Sessions.AuthenticateSession(ctx, request)
if err != nil {
	return err
}
user, session := authenticated.GetUser(), authenticated.GetSession()
```

TypeScript:

```typescript
const { session, user } = await client.sessions.authenticateSession({
  accessToken:
    "eyJhbGciOiJSUzI1NiIsImtpZCI6IjAxYTFiZTA0LTU4OTEtNzE5Ny05OWQ5LTE0MDgyMDdlZDI5YyIsInR5cCI6ImF0K2p3dCJ9...",
});
console.log(user?.email, session?.name);
```

Python:

```python
from emailauthn.v1.session_service_pb import AuthenticateSessionRequest

authenticated = client.sessions.authenticate_session(
    AuthenticateSessionRequest(
        access_token="eyJhbGciOiJSUzI1NiIsImtpZCI6IjAxYTFiZTA0LTU4OTEtNzE5Ny05OWQ5LTE0MDgyMDdlZDI5YyIsInR5cCI6ImF0K2p3dCJ9..."
    )
)
user, session = authenticated.user, authenticated.session
```

Kotlin:

```kotlin
import com.emailauthn.v1.authenticateSessionRequest

val authenticated = emailAuthn.sessions.authenticateSession(
    authenticateSessionRequest {
        accessToken = "eyJhbGciOiJSUzI1NiIsImtpZCI6IjAxYTFiZTA0LTU4OTEtNzE5Ny05OWQ5LTE0MDgyMDdlZDI5YyIsInR5cCI6ImF0K2p3dCJ9..."
    },
).getOrThrow()
println(authenticated.user.name)
println(authenticated.session.name)
```

Swift:

```swift
let authenticated = try await emailauthn.sessions.authenticateSession(
    request: .with {
        $0.accessToken = "eyJhbGciOiJSUzI1NiIsImtpZCI6IjAxYTFiZTA0LTU4OTEtNzE5Ny05OWQ5LTE0MDgyMDdlZDI5YyIsInR5cCI6ImF0K2p3dCJ9..."
    }
).result.get()
print(authenticated.user.name, authenticated.session.name)
```

Dart:

```dart
final authenticated = await client.sessions.authenticateSession(
  AuthenticateSessionRequest(
    accessToken: 'eyJhbGciOiJSUzI1NiIsImtpZCI6IjAxYTFiZTA0LTU4OTEtNzE5Ny05OWQ5LTE0MDgyMDdlZDI5YyIsInR5cCI6ImF0K2p3dCJ9...',
  ),
);
print(authenticated.user.name);
print(authenticated.session.name);
```

Rust:

```rust
let authenticated = client
    .sessions
    .authenticate_session(v1::AuthenticateSessionRequest::default().with_access_token(
        "eyJhbGciOiJSUzI1NiIsImtpZCI6IjAxYTFiZTA0LTU4OTEtNzE5Ny05OWQ5LTE0MDgyMDdlZDI5YyIsInR5cCI6ImF0K2p3dCJ9...",
    ))
    .await?
    .into_owned();
let user = authenticated.user;
let session = authenticated.session;
```

**Response**

```json
{
  "session": {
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
    "revokeCause": "SESSION_REVOKE_CAUSE_UNSPECIFIED"
  },
  "user": {
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
    "email": "ada@example.com",
    "emailVerifyTime": "2026-11-09T01:55:41.660963Z",
    "externalId": "",
    "metadata": {},
    "customClaims": {},
    "blocked": false,
    "createTime": "2026-11-09T01:55:41.660963Z",
    "updateTime": "2026-11-09T01:55:41.660963Z",
    "lastSignInTime": "2026-11-09T01:55:41.660963Z",
    "displayName": "",
    "emails": [
      {
        "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/emails/01a1be04-8115-74e4-ba7b-cc8079db2e6f",
        "address": "ada@example.com",
        "verifyTime": "2026-11-09T01:55:41.660963Z",
        "primary": true,
        "createTime": "2026-11-09T01:55:41.660963Z",
        "source": "USER_EMAIL_SOURCE_SIGN_IN"
      },
      {
        "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/emails/01a1be09-6f4a-7e5b-9c7d-8a9b0c1d2e3f",
        "address": "ada@work.example",
        "verifyTime": "2026-11-09T01:55:41.660963Z",
        "primary": false,
        "createTime": "2026-11-09T01:55:41.660963Z",
        "source": "USER_EMAIL_SOURCE_SELF"
      }
    ],
    "groups": [
      "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c"
    ],
    "credentials": {
      "passwordSet": false,
      "passwordChangeRequired": false,
      "totpEnrolled": false,
      "passkeyCount": 0,
      "recoveryCodesRemaining": 0,
      "mfaEnrolled": false
    }
  }
}
```

---

## GetSession

`POST /emailauthn.v1.SessionService/GetSession`

Secret key, or a user's access token for its own. [AIP-131](https://google.aip.dev/131).

Accepts a secret key or a user's access token.

### Request

- `name` (string · required): `projects/{project}/users/{user}/sessions/{session}`.

### Response

- `session` (Session): See [Session](emailauthn://docs/reference/session-service.md#session).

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

**Response**

```json
{
  "session": {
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
}
```

---

## ListSessions

`POST /emailauthn.v1.SessionService/ListSessions`

Newest first. Secret key, or a user's access token for its own. [AIP-132](https://google.aip.dev/132).

Accepts a secret key or a user's access token.

### Request

- `parent` (string · required): `projects/{project}/users/{user}`.
- `pageSize` (int32): At most 200. Defaults to 50.
- `pageToken` (string)
- `showInactive` (bool): Include revoked and expired sessions.

### Response

- `sessions` (list of Session): See [Session](emailauthn://docs/reference/session-service.md#session).
- `nextPageToken` (string)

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

---

## RevokeUserSessions

`POST /emailauthn.v1.SessionService/RevokeUserSessions`

Revokes every session and browser session of one user. Secret key, or a user's access token for its own. [AIP-136](https://google.aip.dev/136).

Accepts a secret key or a user's access token.

### Request

- `user` (string · required): `projects/{project}/users/{user}`.
- `keepCurrent` (bool): Keep the session of the access token that made the request ("sign out other devices"). User callers only.
- `endUserIpAddress` (string): Secret key only.
- `endUserAgent` (string)

### Response

- `revokedCount` (int32)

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

---

## Session

A signed-in user on one device, kept alive by refreshing.

- `name` (string · output only): `projects/{project}/users/{user}/sessions/{session}`.
- `createTime` (Timestamp · output only)
- `lastRefreshTime` (Timestamp · output only)
- `expireTime` (Timestamp · output only)
- `revokeTime` (Timestamp · output only)
- `ipAddress` (string · output only)
- `userAgent` (string · output only)
- `amr` (list of string · output only): RFC 8176 method references of the last authentication: `email`, `pwd`, `otp`, `rec`, `hwk`, `swk`, `user`, `fed`, `mfa`.
- `aal` (int32 · output only): Assurance of the last authentication, 1 or 2.
- `authTime` (Timestamp · output only): When the user last authenticated on this session, at sign-in or step-up.
- `oidcClientId` (string · output only): The OIDC client's ID when the token endpoint created it.
- `current` (bool · output only): True for the session of the access token that made the request.
- `revokeCause` (SessionRevokeCause · output only): See [SessionRevokeCause](emailauthn://docs/reference/session-service.md#session-revoke-cause).

---

## SessionRevokeCause

| Value                                   | Meaning                                                                   |
| --------------------------------------- | ------------------------------------------------------------------------- |
| `SESSION_REVOKE_CAUSE_UNSPECIFIED`      |                                                                           |
| `SESSION_REVOKE_CAUSE_SIGN_OUT`         |                                                                           |
| `SESSION_REVOKE_CAUSE_USER`             | The user ended it from another session.                                   |
| `SESSION_REVOKE_CAUSE_ADMIN`            | A project member, in the dashboard or the management API.                 |
| `SESSION_REVOKE_CAUSE_PASSWORD_CHANGED` |                                                                           |
| `SESSION_REVOKE_CAUSE_USER_BLOCKED`     |                                                                           |
| `SESSION_REVOKE_CAUSE_LOGOUT`           | RP-initiated logout ended its browser session.                            |
| `SESSION_REVOKE_CAUSE_REUSE_DETECTED`   |                                                                           |
| `SESSION_REVOKE_CAUSE_KEY_FORGOTTEN`    | Not written: forgetting an encryption key deletes the sessions it sealed. |
| `SESSION_REVOKE_CAUSE_SECRET_KEY`       | A secret key.                                                             |
