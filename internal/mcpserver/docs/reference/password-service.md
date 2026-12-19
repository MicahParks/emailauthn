# PasswordService

Sets, changes, and removes passwords. A forgotten password is reset with a RESET_PASSWORD flow.

Each method is a `POST` to `{base}/emailauthn.v1.PasswordService/{Method}` with a JSON body; `{base}` is your instance's public URL plus `/api`, such as `https://auth.example.com/api`. Fields are listed by their JSON names. [API overview](emailauthn://docs/reference.md) covers authentication, types, and pagination; [Errors](emailauthn://docs/reference/errors.md) lists every reason a call can fail with.

---

## SetUserPassword

`POST /emailauthn.v1.PasswordService/SetUserPassword`

Sets a password or imports a hash. Secret key only. [AIP-136](https://google.aip.dev/136).

Accepts a secret key only.

### Request

- `user` (string · required): `projects/{project}/users/{user}`.
- `password` (string · one of secret): Checked against the project's password rules.
- `passwordHash` (PasswordHash · one of secret): Accepted as is: imported hashes skip the rules. See [PasswordHash](emailauthn://docs/reference/password-service.md#password-hash).
- `requireChange` (bool)
- `revokeSessions` (bool): Revoke every session of the user.

Set exactly one of `password` or `passwordHash`; one is required.

### Response

- `user` (User): See [User](emailauthn://docs/reference/user-service.md#user).

**Set a user's password** `POST /emailauthn.v1.PasswordService/SetUserPassword`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.PasswordService/SetUserPassword \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "user": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
    "password": "correct horse battery staple",
    "revokeSessions": true
  }'
```

Go:

```go
request := emailauthnv1.SetUserPasswordRequest_builder{
	User:           proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"),
	Password:       proto.String("correct horse battery staple"),
	RevokeSessions: proto.Bool(true),
}.Build()
if _, err := client.Passwords.SetUserPassword(ctx, request); err != nil {
	return err
}
```

TypeScript:

```typescript
await client.passwords.setUserPassword({
  user: "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
  secret: { case: "password", value: "correct horse battery staple" },
  revokeSessions: true,
});
```

Python:

```python
from emailauthn.v1.password_service_pb import SetUserPasswordRequest
from protobuf import Oneof

client.passwords.set_user_password(
    SetUserPasswordRequest(
        user="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
        secret=Oneof("password", "correct horse battery staple"),
        revoke_sessions=True,
    )
)
```

Kotlin:

```kotlin
import com.emailauthn.v1.setUserPasswordRequest

emailAuthn.passwords.setUserPassword(
    setUserPasswordRequest {
        user = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
        password = "correct horse battery staple"
        revokeSessions = true
    },
).getOrThrow()
```

Swift:

```swift
_ = try await emailauthn.passwords.setUserPassword(
    request: .with {
        $0.user = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
        $0.password = "correct horse battery staple"
        $0.revokeSessions = true
    }
).result.get()
```

Dart:

```dart
await client.passwords.setUserPassword(
  SetUserPasswordRequest(
    user: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e',
    password: 'correct horse battery staple',
    revokeSessions: true,
  ),
);
```

Rust:

```rust
client
    .passwords
    .set_user_password(v1::SetUserPasswordRequest {
        user: Some("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e".into()),
        secret: Some(v1::set_user_password_request::Secret::Password(
            "correct horse battery staple".into(),
        )),
        revoke_sessions: Some(true),
        ..Default::default()
    })
    .await?;
```

**Response**

```json
{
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
      "passwordSet": true,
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

## ChangePassword

`POST /emailauthn.v1.PasswordService/ChangePassword`

A user changes their own password. A user's access token only. [AIP-136](https://google.aip.dev/136).

Accepts a user's access token only.

### Request

- `user` (string · required): `projects/{project}/users/{user}`: the token's own.
- `currentPassword` (string): Required when a password is set, unless the session authenticated within the reauthentication window.
- `newPassword` (string · required)
- `revokeOtherSessions` (bool): Revoke the user's other sessions. Recommended.

### Response

- `user` (User): See [User](emailauthn://docs/reference/user-service.md#user).

**Change your own password** `POST /emailauthn.v1.PasswordService/ChangePassword`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.PasswordService/ChangePassword \
  -H "Authorization: Bearer $EMAILAUTHN_ACCESS_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "user": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
    "currentPassword": "correct horse battery staple",
    "newPassword": "tr0ubador and three more words",
    "revokeOtherSessions": true
  }'
```

Go:

```go
userClient := emailauthn.NewClient(accessToken, os.Getenv("EMAILAUTHN_BASE_URL"))
request := emailauthnv1.ChangePasswordRequest_builder{
	User:                proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"),
	CurrentPassword:     proto.String("correct horse battery staple"),
	NewPassword:         proto.String("tr0ubador and three more words"),
	RevokeOtherSessions: proto.Bool(true),
}.Build()
if _, err := userClient.Passwords.ChangePassword(ctx, request); err != nil {
	return err
}
```

TypeScript:

```typescript
import { createClient } from "emailauthn";

const userClient = createClient({
  apiKey: accessToken,
  baseUrl: process.env.EMAILAUTHN_BASE_URL!,
});
await userClient.passwords.changePassword({
  user: "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
  currentPassword: "correct horse battery staple",
  newPassword: "tr0ubador and three more words",
  revokeOtherSessions: true,
});
```

Python:

```python
import os

import emailauthn
from emailauthn.v1.password_service_pb import ChangePasswordRequest

user_client = emailauthn.Client(
    api_key=access_token,
    base_url=os.environ["EMAILAUTHN_BASE_URL"],
)
user_client.passwords.change_password(
    ChangePasswordRequest(
        user="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
        current_password="correct horse battery staple",
        new_password="tr0ubador and three more words",
        revoke_other_sessions=True,
    )
)
```

Kotlin:

```kotlin
import com.emailauthn.v1.changePasswordRequest

val userClient = EmailAuthn(accessToken, System.getenv("EMAILAUTHN_BASE_URL"))
userClient.passwords.changePassword(
    changePasswordRequest {
        user = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
        currentPassword = "correct horse battery staple"
        newPassword = "tr0ubador and three more words"
        revokeOtherSessions = true
    },
).getOrThrow()
```

Swift:

```swift
let userClient = EmailAuthnClient(
    apiKey: accessToken,
    baseURL: URL(string: ProcessInfo.processInfo.environment["EMAILAUTHN_BASE_URL"] ?? "")!
)
_ = try await userClient.passwords.changePassword(
    request: .with {
        $0.user = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
        $0.currentPassword = "correct horse battery staple"
        $0.newPassword = "tr0ubador and three more words"
        $0.revokeOtherSessions = true
    }
).result.get()
```

Dart:

```dart
final userClient = EmailAuthn(
  apiKey: accessToken,
  baseUrl: Platform.environment['EMAILAUTHN_BASE_URL']!,
);
await userClient.passwords.changePassword(
  ChangePasswordRequest(
    user: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e',
    currentPassword: 'correct horse battery staple',
    newPassword: 'tr0ubador and three more words',
    revokeOtherSessions: true,
  ),
);
```

Rust:

```rust
let user_client = Client::new(access_token, std::env::var("EMAILAUTHN_BASE_URL")?)?;
user_client
    .passwords
    .change_password(
        v1::ChangePasswordRequest::default()
            .with_user("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e")
            .with_current_password("correct horse battery staple")
            .with_new_password("tr0ubador and three more words")
            .with_revoke_other_sessions(true),
    )
    .await?;
```

**Response**

```json
{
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
      "passwordSet": true,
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

## DeleteUserPassword

`POST /emailauthn.v1.PasswordService/DeleteUserPassword`

Secret key, or a user's own after a recent sign-in. [AIP-136](https://google.aip.dev/136).

Accepts a secret key or a user's access token.

### Request

- `user` (string · required): `projects/{project}/users/{user}`.
- `force` (bool): Remove it even when it is the user's last way in. Secret key only.

### Response

- `user` (User): See [User](emailauthn://docs/reference/user-service.md#user).

**Remove a user's password** `POST /emailauthn.v1.PasswordService/DeleteUserPassword`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.PasswordService/DeleteUserPassword \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "user": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
  }'
```

Go:

```go
request := emailauthnv1.DeleteUserPasswordRequest_builder{
	User: proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"),
}.Build()
if _, err := client.Passwords.DeleteUserPassword(ctx, request); err != nil {
	return err
}
```

TypeScript:

```typescript
await client.passwords.deleteUserPassword({
  user: "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
});
```

Python:

```python
from emailauthn.v1.password_service_pb import DeleteUserPasswordRequest

client.passwords.delete_user_password(
    DeleteUserPasswordRequest(
        user="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
    )
)
```

Kotlin:

```kotlin
import com.emailauthn.v1.deleteUserPasswordRequest

emailAuthn.passwords.deleteUserPassword(
    deleteUserPasswordRequest { user = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e" },
).getOrThrow()
```

Swift:

```swift
_ = try await emailauthn.passwords.deleteUserPassword(
    request: .with {
        $0.user = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
    }
).result.get()
```

Dart:

```dart
await client.passwords.deleteUserPassword(
  DeleteUserPasswordRequest(
    user: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e',
  ),
);
```

Rust:

```rust
client
    .passwords
    .delete_user_password(
        v1::DeleteUserPasswordRequest::default()
            .with_user("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"),
    )
    .await?;
```

**Response**

```json
{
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

## RequireUserPasswordChange

`POST /emailauthn.v1.PasswordService/RequireUserPasswordChange`

The next sign-in asks for a new password before it completes. Secret key only. [AIP-136](https://google.aip.dev/136).

Accepts a secret key only.

### Request

- `user` (string · required): `projects/{project}/users/{user}`.

### Response

- `user` (User): See [User](emailauthn://docs/reference/user-service.md#user).

**Require a new password at the next sign-in** `POST /emailauthn.v1.PasswordService/RequireUserPasswordChange`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.PasswordService/RequireUserPasswordChange \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "user": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
  }'
```

Go:

```go
request := emailauthnv1.RequireUserPasswordChangeRequest_builder{
	User: proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"),
}.Build()
if _, err := client.Passwords.RequireUserPasswordChange(ctx, request); err != nil {
	return err
}
```

TypeScript:

```typescript
await client.passwords.requireUserPasswordChange({
  user: "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
});
```

Python:

```python
from emailauthn.v1.password_service_pb import RequireUserPasswordChangeRequest

client.passwords.require_user_password_change(
    RequireUserPasswordChangeRequest(
        user="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
    )
)
```

Kotlin:

```kotlin
import com.emailauthn.v1.requireUserPasswordChangeRequest

emailAuthn.passwords.requireUserPasswordChange(
    requireUserPasswordChangeRequest { user = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e" },
).getOrThrow()
```

Swift:

```swift
_ = try await emailauthn.passwords.requireUserPasswordChange(
    request: .with {
        $0.user = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
    }
).result.get()
```

Dart:

```dart
await client.passwords.requireUserPasswordChange(
  RequireUserPasswordChangeRequest(
    user: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e',
  ),
);
```

Rust:

```rust
client
    .passwords
    .require_user_password_change(
        v1::RequireUserPasswordChangeRequest::default()
            .with_user("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"),
    )
    .await?;
```

**Response**

```json
{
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
      "passwordSet": true,
      "passwordChangeRequired": true,
      "totpEnrolled": false,
      "passkeyCount": 0,
      "recoveryCodesRemaining": 0,
      "mfaEnrolled": false
    }
  }
}
```

---

## PasswordHash

A password hash from another system. Verified with its own algorithm at the user's first sign-in, then replaced by argon2id.

- `algorithm` (PasswordHashAlgorithm · required): See [PasswordHashAlgorithm](emailauthn://docs/reference/password-service.md#password-hash-algorithm).
- `encoded` (string · required): The hash in its usual encoding, per algorithm.
- `firebase` (FirebaseScryptParameters): FIREBASE_SCRYPT only: the project's hash parameters from the Firebase console. See [FirebaseScryptParameters](emailauthn://docs/reference/password-service.md#firebase-scrypt-parameters).

---

## FirebaseScryptParameters

- `signerKey` (string · required): Base64.
- `saltSeparator` (string · required): Base64.
- `rounds` (int32 · required)
- `memoryCost` (int32 · required)

---

## PasswordHashAlgorithm

| Value                                     | Meaning                                                                                      |
| ----------------------------------------- | -------------------------------------------------------------------------------------------- |
| `PASSWORD_HASH_ALGORITHM_UNSPECIFIED`     |                                                                                              |
| `PASSWORD_HASH_ALGORITHM_ARGON2ID`        | PHC: `$argon2id$v=19$m=…,t=…,p=…$salt$hash`.                                                 |
| `PASSWORD_HASH_ALGORITHM_ARGON2I`         | PHC: `$argon2i$…`.                                                                           |
| `PASSWORD_HASH_ALGORITHM_BCRYPT`          | Modular crypt: `$2a$`, `$2b$`, or `$2y$`. Auth0, Supabase, and Clerk exports.                |
| `PASSWORD_HASH_ALGORITHM_SCRYPT`          | PHC: `$scrypt$ln=…,r=…,p=…$salt$hash`.                                                       |
| `PASSWORD_HASH_ALGORITHM_PBKDF2_SHA256`   | PHC `$pbkdf2-sha256$i=…$salt$hash`, or Django `pbkdf2_sha256$<iterations>$<salt>$<hash>`.    |
| `PASSWORD_HASH_ALGORITHM_PBKDF2_SHA512`   |                                                                                              |
| `PASSWORD_HASH_ALGORITHM_FIREBASE_SCRYPT` | Firebase's modified scrypt: `encoded` is `<base64 hash>$<base64 salt>`, with `firebase` set. |
