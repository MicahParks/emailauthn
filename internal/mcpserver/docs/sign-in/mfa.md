# Multi-factor authentication

Multi-factor authentication asks for a second proof after the first: a code from an authenticator app, a passkey, or a recovery code. It is off in a new project. Turned on, a stolen password or a reading of someone's inbox is no longer enough to get into their account.

## Modes

Set `mfa` in the [sign-in policy](emailauthn://docs/sign-in/policy.md), on the project's **Sign-in methods** page or through `UpdateSignInPolicy`.

| Mode                | Who is asked for a second factor                                                            |
| ------------------- | ------------------------------------------------------------------------------------------- |
| `MFA_MODE_OFF`      | Nobody. Second factors are not asked, and users cannot enroll an authenticator app.         |
| `MFA_MODE_OPTIONAL` | Users who enrolled a second factor that counts. Others sign in with one factor.             |
| `MFA_MODE_REQUIRED` | Everyone. A user with no second factor enrolls one during the sign-in, before it completes. |

A password reset asks for the user's second factor whatever the mode, if they have one: the mailbox alone never sets a new password for an account that has one. The one exception is an account that has never proven an address, whose first emailed code or link [removes the factors registered before it](emailauthn://docs/concepts/users.md#until-the-address-is-proven). See [Passwords](emailauthn://docs/sign-in/passwords.md#resets).

## Which factors count

Two settings choose the second factors, and at least one must be available while `mfa` is not off:

| Field        | Default | Counts                            |
| ------------ | ------- | --------------------------------- |
| `mfaTotp`    | `true`  | An authenticator app.             |
| `mfaPasskey` | `true`  | A passkey, while passkeys are on. |

Recovery codes back up the factors that count. A flow offers them only beside an authenticator app or a passkey, and never as the only second factor.

A passkey that verified the user at first factor, with `passkeySatisfiesMfa` on, already reaches assurance level 2, so no second factor is asked after it. See [Passkeys](emailauthn://docs/sign-in/passkeys.md#assurance).

`GetProjectConfig` lists the factors that count as `secondFactors`. What one user has enrolled shows only inside a flow, after their first factor passes.

## The second-factor step

After the first factor, a user with a counting factor is taken to `FLOW_STEP_SECOND_FACTOR`, with their own factors in `factors`, and the flow's `requiredAal` set to 2. Send one of:

| Input              | Factor                                                                                                                                      |
| ------------------ | ------------------------------------------------------------------------------------------------------------------------------------------- |
| `totpCode`         | The 6-digit code from the authenticator app.                                                                                                |
| `passkeyAssertion` | A passkey, from the flow's `passkeyRequestOptions`. See [Passkeys](emailauthn://docs/sign-in/passkeys.md#sign-in-with-a-passkey). |
| `recoveryCode`     | One of the user's recovery codes.                                                                                                           |

```json
{
  "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
  "flowToken": "ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0...",
  "input": {
    "totpCode": "492039"
  }
}
```

A wrong code fails with `TOTP_INCORRECT` or `RECOVERY_CODE_INCORRECT` and spends one of the flow's attempts. The session that results has assurance level 2.

## Authenticator apps

Authenticator apps use time-based one-time passwords (TOTP, RFC 6238): SHA-1, 6 digits, a new code every 30 seconds. One step either side of the current one is accepted, for clocks that drift, and each code works once. A user has at most one authenticator app.

Enrolling takes two calls. The first returns a `TotpEnrollment`:

| Field        | Use                                                                                                    |
| ------------ | ------------------------------------------------------------------------------------------------------ |
| `otpauthUri` | Render it as a QR code for the app to scan. The issuer shown in the app is the project's product name. |
| `secret`     | The same secret in base32, for typing in by hand.                                                      |
| `expireTime` | The enrollment waits 10 minutes for its first code.                                                    |

The second sends a code from the app to prove it was set up. A wrong one fails with `TOTP_INCORRECT`; a late one with `TOTP_ENROLLMENT_EXPIRED`, and you begin again.

### Enroll during sign-in

With `MFA_MODE_REQUIRED`, a user with no second factor reaches `FLOW_STEP_ENROLL` after their first factor, with `enrollment.required` true and the factors they may enroll in `enrollment.factors`. Send `beginTotpEnrollment`, and the response carries `totpEnrollment`. Then send the app's code as `confirmTotpEnrollment`:

```json
{
  "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
  "flowToken": "ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0...",
  "input": {
    "confirmTotpEnrollment": "492039"
  }
}
```

The enrollment proves the second factor, the flow completes at assurance level 2, and the response carries the user's ten `recoveryCodes`. The step accepts a passkey instead, when `mfaPasskey` and passkeys are on: see [Passkeys](emailauthn://docs/sign-in/passkeys.md#offer-a-passkey-after-sign-in).

### Enroll from account settings

[TotpService](emailauthn://docs/reference/totp-service.md) enrolls outside a flow, from the user's account settings. Call it with the user's own access token after a recent sign-in, or with the secret key for any user.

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

`BeginTotpEnrollment` replaces any enrollment still waiting. `ConfirmTotpEnrollment` replaces the user's authenticator app if they had one, so the same two calls move a user to a new phone. Both fail with `FACTOR_NOT_ENABLED` while `mfa` is off or `mfaTotp` is off.

The app's code proves the second factor, so a confirm with the user's own access token raises that session to assurance level 2, as `session.reauthenticated` records. Right after setup the user can replace or remove the app, or replace their recovery codes, without a [step-up](#step-up). The session keeps its sign-in time, so the reauthentication window still runs from the sign-in, and the access token in hand keeps its `acr` and `amr` until the next refresh. The user's other sessions stay as they were.

`DeleteTotpFactor` removes the app. A user with no passkey left loses their recovery codes with it. Under `MFA_MODE_REQUIRED`, their next sign-in asks them to enroll again.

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

## Recovery codes

Recovery codes get a user in when their phone or passkey is lost.

- **Ten codes**, each 16 characters shown as `xxxx-xxxx-xxxx-xxxx`, from the digits and the letters but I, L, O, and U.
- **Issued once**, the first time a user gains a second factor: on confirming an authenticator app, or on registering a passkey that counts, when none were issued to them before. The response that issues them is the only place they appear. Show them, ask the user to keep them somewhere safe, and do not store them yourself.
- **Single use.** Each works once at `FLOW_STEP_SECOND_FACTOR`, and each use sends the user a [security notice](emailauthn://docs/security/notices.md) saying how many remain. A user who has used all ten gets new ones from `RegenerateRecoveryCodes`.
- **Forgiving.** Case, dashes, and spaces do not matter, and `I` and `L` read as `1`, `O` as `0`.

`RegenerateRecoveryCodes` replaces all ten with new ones and returns them. It needs an authenticator app or a passkey; without one it fails with `TOTP_NOT_ENROLLED`.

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

## Step-up

Some changes need a fresh, strong sign-in: a user's own access token changing a password without the current one, adding or removing a passkey or an authenticator app, replacing recovery codes, changing addresses, or unlinking a social account. Each checks that the session signed in within the [reauthentication window](emailauthn://docs/sign-in/policy.md#the-reauthentication-window), 10 minutes by default, and at assurance level 2 if the user has a second factor that counts.

When it did not, the call fails with `REAUTHENTICATION_REQUIRED`, and the error's `ErrorInfo` metadata says what is needed:

| Metadata          | Meaning                                  |
| ----------------- | ---------------------------------------- |
| `required_aal`    | `1` or `2`.                              |
| `max_age_seconds` | The reauthentication window, in seconds. |

Run a `FLOW_INTENT_REAUTHENTICATE` flow with the user's access token, which names the user and session itself. A secret key passes `user` and `session` instead. `minAal` asks for assurance 1 or 2; it defaults to the highest the user can reach.

```json
{
  "intent": "FLOW_INTENT_REAUTHENTICATE",
  "minAal": 2
}
```

The flow emails nothing at once if the user has another way to prove themselves. It asks for the first factor, then the second, like a sign-in. On completion it updates the same session's sign-in time and assurance, and returns a new access token. The `refreshToken` comes back empty: the session keeps the one it has. Then retry the call that failed.

A secret key is never asked for a recent sign-in.

## Assurance in tokens

Every access token and ID token says how its session signed in:

- `acr` is `aal1` for one factor and `aal2` for two.
- `amr` lists the methods used, from RFC 8176:

| Value   | Method                                                   |
| ------- | -------------------------------------------------------- |
| `email` | An emailed code or link.                                 |
| `pwd`   | A password.                                              |
| `otp`   | An authenticator app code.                               |
| `rec`   | A recovery code.                                         |
| `hwk`   | A passkey bound to one device.                           |
| `swk`   | A passkey a password manager syncs.                      |
| `user`  | The device verified the user, with a biometric or PIN.   |
| `fed`   | A social account.                                        |
| `mfa`   | A second factor raised the sign-in to assurance level 2. |

A password then an authenticator code gives `"amr": ["pwd", "otp", "mfa"]` and `"acr": "aal2"`. Check `acr` in your backend before an action that needs two factors, and send the user through step-up when it is `aal1`.

## Lockouts

Wrong authenticator codes and wrong recovery codes are each counted per user, apart from the flow's attempts. The first 5 in a row cost nothing more. Each after that locks that factor for the user: 30 seconds, doubling, up to 15 minutes, with `TOO_MANY_ATTEMPTS` and a `RetryInfo` detail. At 100 in a row the lock holds until it is cleared. A locked authenticator app leaves recovery codes working, and the reverse.

What clears a lock:

- the right code,
- enrolling or removing an authenticator app, which clears its count, and new recovery codes, which clear theirs,
- `ResetProjectUserCredentials` in the [management API](emailauthn://docs/manage/management-api.md), by a project developer or above.

The per-IP limit on failed sign-ins counts these codes too; see [Passwords](emailauthn://docs/sign-in/passwords.md#the-per-ip-limit).

## A user who lost their second factor

A user with recovery codes uses one, then enrolls again. A user without them cannot pass the second factor alone, by design. After you have confirmed who they are by your own means, clear the lost factor with `ResetProjectUserCredentials`, with `resets` such as `CREDENTIAL_RESET_TOTP`, `CREDENTIAL_RESET_PASSKEYS`, or `CREDENTIAL_RESET_RECOVERY_CODES`. Under `MFA_MODE_REQUIRED`, their next sign-in asks them to enroll a new one.

## The dashboard's own accounts

The dashboard signs its accounts in with the same flow and its own policy. `EMAILAUTHN_ADMIN_MFA` sets its mode, `off`, `optional`, or `required`, and is `optional` by default: dashboard accounts may add an authenticator app, and must once it is `required`. See [Configuration](emailauthn://docs/self-hosting/configuration.md).

An account manages its own app under **Two-step verification** on its **Account** page, from the account menu: **Set up an authenticator app**, **Replace** or **Remove** it, and **Get new codes** for its recovery codes. Each needs a recent sign-in, at assurance level 2 once the account has an app. Setting the app up raises that session to level 2, so it can replace the app or get new codes without signing in again until the reauthentication window, 10 minutes by default, passes. An authenticator app is the only second factor a dashboard account can add.
