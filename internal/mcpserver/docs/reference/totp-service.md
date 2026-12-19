# TotpService

Authenticator apps and recovery codes. A user's access token acts on its own user after a recent sign-in.

Each method is a `POST` to `{base}/emailauthn.v1.TotpService/{Method}` with a JSON body; `{base}` is your instance's public URL plus `/api`, such as `https://auth.example.com/api`. Fields are listed by their JSON names. [API overview](emailauthn://docs/reference.md) covers authentication, types, and pagination; [Errors](emailauthn://docs/reference/errors.md) lists every reason a call can fail with.

---

## BeginTotpEnrollment

`POST /emailauthn.v1.TotpService/BeginTotpEnrollment`

Replaces any pending enrollment. Secret key or user. [AIP-136](https://google.aip.dev/136).

Accepts a secret key or a user's access token.

### Request

- `parent` (string · required): `projects/{project}/users/{user}`.

### Response

- `enrollment` (TotpEnrollment): See [TotpEnrollment](emailauthn://docs/reference/totp-service.md#totp-enrollment).

**Begin an authenticator enrollment** `POST /emailauthn.v1.TotpService/BeginTotpEnrollment`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.TotpService/BeginTotpEnrollment \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "parent": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
  }'
```

Go:

```go
request := emailauthnv1.BeginTotpEnrollmentRequest_builder{
	Parent: proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"),
}.Build()
begun, err := client.Totp.BeginTotpEnrollment(ctx, request)
if err != nil {
	return err
}
secret, otpauthUri := begun.GetEnrollment().GetSecret(), begun.GetEnrollment().GetOtpauthUri()
```

TypeScript:

```typescript
const { enrollment } = await client.totp.beginTotpEnrollment({
  parent: "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
});
const { secret, otpauthUri } = enrollment ?? {};
```

Python:

```python
from emailauthn.v1.totp_service_pb import BeginTotpEnrollmentRequest

begun = client.totp.begin_totp_enrollment(
    BeginTotpEnrollmentRequest(
        parent="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
    )
)
secret, otpauth_uri = begun.enrollment.secret, begun.enrollment.otpauth_uri
```

Kotlin:

```kotlin
import com.emailauthn.v1.beginTotpEnrollmentRequest

val begun = emailAuthn.totp.beginTotpEnrollment(
    beginTotpEnrollmentRequest { parent = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e" },
).getOrThrow()
val secret = begun.enrollment.secret
val otpauthUri = begun.enrollment.otpauthUri
```

Swift:

```swift
let begun = try await emailauthn.totp.beginTotpEnrollment(
    request: .with {
        $0.parent = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
    }
).result.get()
let secret = begun.enrollment.secret
let otpauthUri = begun.enrollment.otpauthUri
```

Dart:

```dart
final begun = await client.totp.beginTotpEnrollment(
  BeginTotpEnrollmentRequest(
    parent: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e',
  ),
);
final secret = begun.enrollment.secret;
final otpauthUri = begun.enrollment.otpauthUri;
```

Rust:

```rust
let begun = client
    .totp
    .begin_totp_enrollment(
        v1::BeginTotpEnrollmentRequest::default()
            .with_parent("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"),
    )
    .await?
    .into_owned();
let secret = begun.enrollment.secret.clone().unwrap_or_default();
let otpauth_uri = begun.enrollment.otpauth_uri.clone().unwrap_or_default();
```

**Response**

```json
{
  "enrollment": {
    "secret": "JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP",
    "otpauthUri": "otpauth://totp/Example:ada%40example.com?secret=JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP&issuer=Example&algorithm=SHA1&digits=6&period=30",
    "expireTime": "2026-11-10T09:22:03.118204Z"
  }
}
```

---

## ConfirmTotpEnrollment

`POST /emailauthn.v1.TotpService/ConfirmTotpEnrollment`

Confirms with a code; replaces a confirmed factor. Secret key or user. [AIP-136](https://google.aip.dev/136).

Accepts a secret key or a user's access token.

### Request

- `parent` (string · required): `projects/{project}/users/{user}`.
- `code` (string · required)

### Response

- `totpFactor` (TotpFactor): See [TotpFactor](emailauthn://docs/reference/totp-service.md#totp-factor).
- `recoveryCodes` (list of string): Set when this is the user's first second factor. Shown once.

**Confirm an authenticator enrollment** `POST /emailauthn.v1.TotpService/ConfirmTotpEnrollment`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.TotpService/ConfirmTotpEnrollment \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "parent": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
    "code": "492039"
  }'
```

Go:

```go
request := emailauthnv1.ConfirmTotpEnrollmentRequest_builder{
	Parent: proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"),
	Code:   proto.String("492039"),
}.Build()
confirmed, err := client.Totp.ConfirmTotpEnrollment(ctx, request)
if err != nil {
	return err
}
recoveryCodes := confirmed.GetRecoveryCodes()
```

TypeScript:

```typescript
const { recoveryCodes } = await client.totp.confirmTotpEnrollment({
  parent: "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
  code: "492039",
});
```

Python:

```python
from emailauthn.v1.totp_service_pb import ConfirmTotpEnrollmentRequest

confirmed = client.totp.confirm_totp_enrollment(
    ConfirmTotpEnrollmentRequest(
        parent="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
        code="492039",
    )
)
recovery_codes = confirmed.recovery_codes
```

Kotlin:

```kotlin
import com.emailauthn.v1.confirmTotpEnrollmentRequest

val confirmed = emailAuthn.totp.confirmTotpEnrollment(
    confirmTotpEnrollmentRequest {
        parent = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
        code = "492039"
    },
).getOrThrow()
val recoveryCodes = confirmed.recoveryCodesList
```

Swift:

```swift
let recoveryCodes = try await emailauthn.totp.confirmTotpEnrollment(
    request: .with {
        $0.parent = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
        $0.code = "492039"
    }
).result.get().recoveryCodes
```

Dart:

```dart
final confirmed = await client.totp.confirmTotpEnrollment(
  ConfirmTotpEnrollmentRequest(
    parent: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e',
    code: '492039',
  ),
);
final recoveryCodes = confirmed.recoveryCodes;
```

Rust:

```rust
let confirmed = client
    .totp
    .confirm_totp_enrollment(
        v1::ConfirmTotpEnrollmentRequest::default()
            .with_parent("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e")
            .with_code("492039"),
    )
    .await?
    .into_owned();
let recovery_codes = confirmed.recovery_codes;
```

**Response**

```json
{
  "totpFactor": {
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/totpFactor",
    "confirmTime": "2026-11-10T09:13:41.552018Z"
  },
  "recoveryCodes": [
    "7k2m-9qwx-4hpt-c8vn",
    "m3fd-2rjz-8yke-q5wa",
    "c9tp-6vhn-1xbs-k4mr",
    "w5qa-3zke-7dcv-p2jh",
    "h8ny-4bsk-9ftm-r6xe",
    "t1jc-5wpd-2mqv-z7ga",
    "q6rv-8kxh-3nye-d9sb",
    "f2vz-7cma-5htw-j1pk",
    "b4ex-1qgj-6rvs-n8fd",
    "z7hw-9dpr-4kca-v3mt"
  ]
}
```

---

## DeleteTotpFactor

`POST /emailauthn.v1.TotpService/DeleteTotpFactor`

Secret key or user (assurance 2). [AIP-135](https://google.aip.dev/135).

Accepts a secret key or a user's access token.

### Request

- `name` (string · required): `projects/{project}/users/{user}/totpFactor`.

### Response

No fields.

**Remove an authenticator** `POST /emailauthn.v1.TotpService/DeleteTotpFactor`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.TotpService/DeleteTotpFactor \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/totpFactor"
  }'
```

Go:

```go
request := emailauthnv1.DeleteTotpFactorRequest_builder{
	Name: proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/totpFactor"),
}.Build()
if _, err := client.Totp.DeleteTotpFactor(ctx, request); err != nil {
	return err
}
```

TypeScript:

```typescript
await client.totp.deleteTotpFactor({
  name: "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/totpFactor",
});
```

Python:

```python
from emailauthn.v1.totp_service_pb import DeleteTotpFactorRequest

client.totp.delete_totp_factor(
    DeleteTotpFactorRequest(
        name="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/totpFactor"
    )
)
```

Kotlin:

```kotlin
import com.emailauthn.v1.deleteTotpFactorRequest

emailAuthn.totp.deleteTotpFactor(
    deleteTotpFactorRequest { name = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/totpFactor" },
).getOrThrow()
```

Swift:

```swift
_ = try await emailauthn.totp.deleteTotpFactor(
    request: .with {
        $0.name = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/totpFactor"
    }
).result.get()
```

Dart:

```dart
await client.totp.deleteTotpFactor(
  DeleteTotpFactorRequest(
    name: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/totpFactor',
  ),
);
```

Rust:

```rust
client
    .totp
    .delete_totp_factor(
        v1::DeleteTotpFactorRequest::default()
            .with_name("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/totpFactor"),
    )
    .await?;
```

**Response**

```json
{}
```

---

## RegenerateRecoveryCodes

`POST /emailauthn.v1.TotpService/RegenerateRecoveryCodes`

Replaces all ten codes. Secret key or user (assurance 2). [AIP-136](https://google.aip.dev/136).

Accepts a secret key or a user's access token.

### Request

- `parent` (string · required): `projects/{project}/users/{user}`.

### Response

- `recoveryCodes` (list of string): Ten codes, `xxxx-xxxx-xxxx-xxxx`. Shown once.

**Replace the recovery codes** `POST /emailauthn.v1.TotpService/RegenerateRecoveryCodes`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.TotpService/RegenerateRecoveryCodes \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "parent": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
  }'
```

Go:

```go
request := emailauthnv1.RegenerateRecoveryCodesRequest_builder{
	Parent: proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"),
}.Build()
regenerated, err := client.Totp.RegenerateRecoveryCodes(ctx, request)
if err != nil {
	return err
}
recoveryCodes := regenerated.GetRecoveryCodes()
```

TypeScript:

```typescript
const { recoveryCodes } = await client.totp.regenerateRecoveryCodes({
  parent: "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
});
```

Python:

```python
from emailauthn.v1.totp_service_pb import RegenerateRecoveryCodesRequest

regenerated = client.totp.regenerate_recovery_codes(
    RegenerateRecoveryCodesRequest(
        parent="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
    )
)
recovery_codes = regenerated.recovery_codes
```

Kotlin:

```kotlin
import com.emailauthn.v1.regenerateRecoveryCodesRequest

val regenerated = emailAuthn.totp.regenerateRecoveryCodes(
    regenerateRecoveryCodesRequest { parent = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e" },
).getOrThrow()
val recoveryCodes = regenerated.recoveryCodesList
```

Swift:

```swift
let recoveryCodes = try await emailauthn.totp.regenerateRecoveryCodes(
    request: .with {
        $0.parent = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
    }
).result.get().recoveryCodes
```

Dart:

```dart
final regenerated = await client.totp.regenerateRecoveryCodes(
  RegenerateRecoveryCodesRequest(
    parent: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e',
  ),
);
final recoveryCodes = regenerated.recoveryCodes;
```

Rust:

```rust
let regenerated = client
    .totp
    .regenerate_recovery_codes(
        v1::RegenerateRecoveryCodesRequest::default()
            .with_parent("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"),
    )
    .await?
    .into_owned();
let recovery_codes = regenerated.recovery_codes;
```

**Response**

```json
{
  "recoveryCodes": [
    "7k2m-9qwx-4hpt-c8vn",
    "m3fd-2rjz-8yke-q5wa",
    "c9tp-6vhn-1xbs-k4mr",
    "w5qa-3zke-7dcv-p2jh",
    "h8ny-4bsk-9ftm-r6xe",
    "t1jc-5wpd-2mqv-z7ga",
    "q6rv-8kxh-3nye-d9sb",
    "f2vz-7cma-5htw-j1pk",
    "b4ex-1qgj-6rvs-n8fd",
    "z7hw-9dpr-4kca-v3mt"
  ]
}
```

---

## TotpFactor

A user's confirmed authenticator app. One per user.

- `name` (string · output only): `projects/{project}/users/{user}/totpFactor`.
- `confirmTime` (Timestamp · output only)
- `lastUseTime` (Timestamp · output only)

---

## TotpEnrollment

An enrollment awaiting its first code. Ten minutes.

- `secret` (string): Base32 without padding, for manual entry.
- `otpauthUri` (string): `otpauth://totp/{issuer}:{email}?secret=…&issuer={issuer}&algorithm=SHA1&digits=6&period=30`, the issuer being the project's product name. Render as a QR code.
- `expireTime` (Timestamp)
