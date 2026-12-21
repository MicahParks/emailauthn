# Passwords

Passwords are off in a new project. Turned on, a user signs in with their address and a password, and resets a forgotten one through their mailbox. EmailAuthn checks each new password against length and common-password rules, can check it against known breaches, slows down repeated wrong guesses, and accepts password hashes exported from another system.

A password never creates a user: someone signing up proves their address with an emailed code or link first, so nobody can claim an address they do not control.

## Turn passwords on

Turn on `passwordEnabled` in the [sign-in policy](emailauthn://docs/sign-in/policy.md), on the project's **Sign-in methods** page or through `UpdateSignInPolicy`. Three more settings shape them:

| Field                 | Default                   | Meaning                                                                                                                |
| --------------------- | ------------------------- | ---------------------------------------------------------------------------------------------------------------------- |
| `passwordMinLength`   | `15`                      | 8 to 64 characters. A user with an authenticator app or a passkey needs only 8.                                        |
| `passwordBreachCheck` | `false`                   | Refuse passwords found in known breaches. See [the breach check](#the-breach-check).                                   |
| `passwordAtSignUp`    | `PASSWORD_AT_SIGN_UP_OFF` | Ask a new user for a password after they prove their address. See [Sign-up with a password](#sign-up-with-a-password). |

With passwords on, a sign-in flow lists `AUTH_FACTOR_PASSWORD` in its `factors`, and `CreateFlow` with an address no longer sends the email at once: the flow waits at `FLOW_STEP_FIRST_FACTOR` for the user to type a password or ask for the email. The list depends on the policy alone, never on whether this user has a password.

`SetUserPassword` works while passwords are off, so you can import passwords before you turn them on.

## Sign in with a password

At `FLOW_STEP_FIRST_FACTOR`, send what the user typed as `password`:

```json
{
  "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
  "flowToken": "ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0...",
  "input": {
    "password": "correct horse battery staple"
  },
  "endUserIpAddress": "203.0.113.7",
  "endUserAgent": "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)"
}
```

A wrong password fails with `PASSWORD_INCORRECT` and spends one of the flow's 10 attempts. So does an address no user holds and a user with no password: each costs the instance the same work and gets the same answer, no sooner than one second after the password was sent, so a sign-in form never reveals which addresses have accounts or passwords. A right password answers as soon as it is checked. A publishable key gets that answer for a blocked user too. A secret key learns earlier, when the address is identified: `USER_BLOCKED` for a blocked user, and `SIGN_UPS_DISABLED` for an unknown address while sign-ups are off.

When the project uses CAPTCHA, every caller but a secret key passes it once per flow, before the first password is checked, and again after a `restart`. Send the token as `captchaToken`.

The password proves the first factor. If the user holds a second factor that counts, the flow moves on to it; see [Multi-factor authentication](emailauthn://docs/sign-in/mfa.md).

## The rules

Every new password is checked against these rules, after Unicode NFKC normalization, so the same password typed on two keyboards is one password. A refusal is `PASSWORD_TOO_WEAK`, and its `ErrorInfo` metadata `rule` says which rule refused it:

| `rule`       | Refuses                                                                                                                                                                                                                                                             |
| ------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `min_length` | Fewer characters than `passwordMinLength`, or than 8 for a user who has an authenticator app or a passkey.                                                                                                                                                          |
| `max_length` | More than 128 characters.                                                                                                                                                                                                                                           |
| `character`  | A control character, such as a tab or a line break. Every printable character and space is allowed.                                                                                                                                                                 |
| `common`     | One of about 38,000 of the most common passwords of 8 or more characters, matched without regard to case.                                                                                                                                                           |
| `repetitive` | Fewer than 4 different characters.                                                                                                                                                                                                                                  |
| `context`    | A password that falls below the minimum length once the words it leans on are removed: the project's product name and display name, the local part of each of the user's addresses, and each label of their domains but the last, each word 4 characters or longer. |

There are no composition rules, no hints, and no expiry. `GetProjectConfig` returns the minimum and maximum lengths as `password.minLength` and `password.maxLength`, for your form to show.

Imported hashes skip the rules: they are not passwords EmailAuthn has seen.

## The breach check

With `passwordBreachCheck` on, EmailAuthn checks passwords against the Have I Been Pwned range API:

- **Every new password**, at sign-up, a reset, a required change, `SetUserPassword`, and `ChangePassword`. A breached one fails with `PASSWORD_BREACHED`.
- **A stored password at sign-in**, when its last check is 30 days old or it was never checked. A breached one lets the sign-in proceed only as far as choosing a new password; see [Required changes](#required-changes).

Only the first 5 hexadecimal characters of the SHA-1 hash of the normalized password leave the instance, sent to `https://api.pwnedpasswords.com/range/{prefix}` with response padding on. The password and its full hash never leave. The call waits at most 3 seconds and refuses private addresses. If it fails for any reason, the password is accepted, the instance logs a warning, and the password is checked again at its next use.

It is off by default because it is the one call to a third party that passwords make. Leave it off on an instance with no internet access.

## Sign-up with a password

A new user always proves their address first, with an emailed code or link or a social account. `passwordAtSignUp` decides what follows, for them and for an existing user whose password [the first proof of their address removed](emailauthn://docs/concepts/users.md#until-the-address-is-proven):

| Value                          | After the address is proven                                                                                                                                                       |
| ------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `PASSWORD_AT_SIGN_UP_OFF`      | The user is signed in. They may set a password later with `ChangePassword`.                                                                                                       |
| `PASSWORD_AT_SIGN_UP_OPTIONAL` | The flow waits at `FLOW_STEP_NEW_PASSWORD` with `passwordChangeReason` `PASSWORD_CHANGE_REASON_SIGN_UP` and `skippable` true. Send `newPassword`, or `skip` to go on without one. |
| `PASSWORD_AT_SIGN_UP_REQUIRED` | The same step, with `skippable` false.                                                                                                                                            |

```json
{
  "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
  "flowToken": "ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0...",
  "input": {
    "newPassword": "tr0ubador and three more words"
  }
}
```

A password that breaks a rule fails without spending an attempt; ask again. [Sign-ups](emailauthn://docs/sign-in/sign-ups.md) covers who may create an account.

## Resets

A user who forgot their password resets it through their mailbox. It needs passwords on; otherwise the flow fails with `FACTOR_NOT_ENABLED`.

- **From a sign-in.** At `FLOW_STEP_FIRST_FACTOR`, send `forgotPassword`. The flow becomes `FLOW_INTENT_RESET_PASSWORD` in place, keeping its token, and emails the address a `reset_password` email. An address no user holds gets no email and an answer that looks the same.
- **On its own.** `CreateFlow` with `FLOW_INTENT_RESET_PASSWORD` and the `email` sends the email at once. For an address no user holds, a publishable key gets a flow that sends nothing, and a secret key gets `NOT_FOUND`.

After the code or link, the flow asks for the user's second factor if they hold one, whatever the MFA mode, and only then waits at `FLOW_STEP_NEW_PASSWORD` with `passwordChangeReason` `PASSWORD_CHANGE_REASON_RESET`. The mailbox alone never sets a new password for a user who protected their account with a second factor, unless the account has never proven an address: then the code or link first [removes what was registered before it](emailauthn://docs/concepts/users.md#until-the-address-is-proven), that factor included.

The new password revokes every session the user has and cancels the flows they left open, then the reset completes with a new session for this browser. It clears the [throttle](#wrong-guesses), and sends the user a password-changed [security notice](emailauthn://docs/security/notices.md).

## Required changes

A stored password can be marked to change at the user's next sign-in:

- **By you.** `RequireUserPasswordChange` with a secret key, `requireChange` on `SetUserPassword`, or a credential reset in the management API.
- **By the breach check**, when a stored password turns up in a breach.

The next sign-in, by any method, proves its factors and then waits at `FLOW_STEP_NEW_PASSWORD` with `passwordChangeReason` `PASSWORD_CHANGE_REASON_REQUIRED` or `PASSWORD_CHANGE_REASON_BREACHED`. It cannot be skipped. The new password revokes the user's sessions and sends a password-changed notice, then the sign-in completes with a new session. While passwords are off, a stored change waits.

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

`User.credentials.passwordChangeRequired` is true while a change is pending. `RequireUserPasswordChange` for a user with no password fails with `PASSWORD_NOT_SET`.

## Import hashes

Bring users from another system without asking them to choose new passwords. Import an address as verified when your old system verified it: a user whose address is unproven keeps the imported password only until their first emailed code or link, which [removes it](emailauthn://docs/concepts/users.md#until-the-address-is-proven). Send each hash as `passwordHash`:

- **One user at a time**, with `SetUserPassword` and a secret key.
- **In bulk**, with `UserService.ImportUsers` and a secret key, or `ImportProjectUsers` in the [management API](emailauthn://docs/manage/management-api.md): up to 500 users a call, each with its addresses and `passwordHash`. See [Sign-ups](emailauthn://docs/sign-in/sign-ups.md#imports).

```json
{
  "user": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
  "passwordHash": {
    "algorithm": "PASSWORD_HASH_ALGORITHM_BCRYPT",
    "encoded": "$2b$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"
  }
}
```

The hash is checked and stored as given. At the user's first password sign-in, EmailAuthn verifies the password with the hash's own algorithm and then replaces it with its own argon2id hash. Until then, a sign-in costs what the imported hash's parameters cost; the bounds below keep that to about a quarter of a second on one modern CPU core, well inside the second a wrong password waits, so timing does not show which users still have an imported hash. They admit the defaults of current frameworks: Django's PBKDF2 (1,800,000 iterations) and Argon2, passlib's scrypt, bcrypt at cost 12 as Laravel and Rails use, and every Firebase project.

An imported hash is checked against the password exactly as the user types it. EmailAuthn's own hashes are of the password after Unicode NFKC normalization, but an imported one is not, so if your old system normalized passwords before hashing them, a user whose password normalization changes (one typed with full-width or other compatibility characters) must reset it.

| `algorithm`                               | `encoded`                                                                                                                         | Bounds                                                                                                                                                             |
| ----------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `PASSWORD_HASH_ALGORITHM_ARGON2ID`        | PHC: `$argon2id$v=19$m=…,t=…,p=…$salt$hash`                                                                                       | Version 19; memory at most 128 MiB, memory × iterations at most 256 MiB, iterations at most 16, parallelism at most 8                                              |
| `PASSWORD_HASH_ALGORITHM_ARGON2I`         | PHC: `$argon2i$v=19$m=…,t=…,p=…$salt$hash`                                                                                        | The same                                                                                                                                                           |
| `PASSWORD_HASH_ALGORITHM_BCRYPT`          | `$2a$`, `$2b$`, or `$2y$`                                                                                                         | Cost 4 to 12. Passwords longer than 72 bytes compare on their first 72, as bcrypt does                                                                             |
| `PASSWORD_HASH_ALGORITHM_SCRYPT`          | PHC: `$scrypt$ln=…,r=…,p=…$salt$hash`                                                                                             | Memory (128 × r × 2^ln bytes) at most 64 MiB, memory × p at most 128 MiB, `r` at most 32, `p` at most 16                                                           |
| `PASSWORD_HASH_ALGORITHM_PBKDF2_SHA256`   | PHC `$pbkdf2-sha256$i=…$salt$hash`, passlib `$pbkdf2-sha256$<iterations>$…`, or Django `pbkdf2_sha256$<iterations>$<salt>$<hash>` | At least 1,000 iterations, and at most 2,000,000 for a hash of 32 bytes or less. A longer hash costs a round of iterations per 32 bytes, so 1,000,000 for 64 bytes |
| `PASSWORD_HASH_ALGORITHM_PBKDF2_SHA512`   | PHC `$pbkdf2-sha512$i=…$salt$hash` or passlib `$pbkdf2-sha512$<iterations>$…`                                                     | 1,000 to 600,000 iterations                                                                                                                                        |
| `PASSWORD_HASH_ALGORITHM_FIREBASE_SCRYPT` | `<base64 hash>$<base64 salt>`, with `firebase` set                                                                                | Rounds 1 to 8, memory cost 1 to 14, the ranges Firebase allows                                                                                                     |

For Firebase, copy the project's hash parameters from the Firebase console into `firebase`: `signerKey` and `saltSeparator` in base64, `rounds`, and `memoryCost`.

Anything else fails with `PASSWORD_HASH_UNSUPPORTED`: a bare digest such as unsalted SHA-256, DES or MD5 crypt, `$2x$`, argon2 version 16, an unknown parameter, a salt shorter than 4 bytes, or a hash shorter than 16 or longer than 64 bytes. Imported hashes skip the password rules and the breach check.

## Wrong guesses

### The throttle

EmailAuthn counts consecutive wrong passwords for each address typed, whether or not a user holds it, so a lock never reveals which addresses have accounts.

- The first 5 wrong passwords cost nothing more than a flow attempt.
- Each one after that locks password sign-in for that address: 30 seconds after the 6th, then twice as long after each, up to 15 minutes.
- At 100 in a row, the lock holds until it is cleared.

A locked attempt fails with `TOO_MANY_ATTEMPTS` and checks nothing. Its `RetryInfo` detail says when the lock ends; at 100 there is none, and the message says to use another way. The lock is password sign-in for that address only: email codes and links, passkeys, and social sign-in still work. A right password clears the count. Each failure that sets a lock writes `sign_in.locked` to the [security log](emailauthn://docs/security/security-log.md). Wrong passwords sent at once, from many flows, lock the address as they would one after another.

What clears a lock at 100:

- a sign-in with an emailed code or link to that address,
- a password reset or a new password set for the user, which clears every address of theirs,
- a credential reset of the password through the management API's `ResetProjectUserCredentials`.

### The per-IP limit

Failed proofs of every method from one IP address, an IPv6 address by its /64, are also counted per clock hour: wrong email codes, passwords, authenticator and recovery codes, and refused passkeys. At the project's `failedSignInsPerIpPerHour` abuse rule, 100 by default and off at 0, every code, password, or passkey sent from that address fails with `RATE_LIMITED` until the next hour, with a `RetryInfo` detail. Change it on the project's **Abuse rules** page; see [Abuse protection](emailauthn://docs/security/abuse-protection.md).

### Forward the user's address

A backend that signs users in with a secret key must send each user's address as `endUserIpAddress` (and their agent as `endUserAgent`) on `CreateFlow` and `AdvanceFlow`. Without it, the call carries no address: the per-IP limit counts nothing for it, and an attacker guessing through your sign-in form meets only the per-address throttle.

## PasswordService

[PasswordService](emailauthn://docs/reference/password-service.md) manages passwords outside a flow. A publishable key reaches none of it.

| Method                      | Caller                                                            | What it does                                                                                                                                                                                    |
| --------------------------- | ----------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `SetUserPassword`           | Secret key                                                        | Sets a `password`, checked against the rules and the breach check, or imports a `passwordHash`. `requireChange` marks it to change at the next sign-in; `revokeSessions` revokes every session. |
| `ChangePassword`            | The user's own access token                                       | Changes the user's password, or sets their first. Fails with `FACTOR_NOT_ENABLED` while passwords are off.                                                                                      |
| `DeleteUserPassword`        | Secret key, or the user's own access token after a recent sign-in | Removes the password.                                                                                                                                                                           |
| `RequireUserPasswordChange` | Secret key                                                        | Marks the password to change at the next sign-in.                                                                                                                                               |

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

For `ChangePassword`, the user either sends `currentPassword` or has signed in within the [reauthentication window](emailauthn://docs/sign-in/policy.md#the-reauthentication-window). With `currentPassword`, the throttle and the per-IP limit apply: a wrong one fails with `PASSWORD_INCORRECT`, and a user with no password set gets `PASSWORD_NOT_SET`, each no sooner than one second after the call, as at sign-in. Without it, an old sign-in fails with `REAUTHENTICATION_REQUIRED`. `revokeOtherSessions` signs the user out everywhere else; we recommend it.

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

`DeleteUserPassword` refuses to remove a user's last way in with `LAST_SIGN_IN_METHOD`: while email sign-in is off, a user needs a passkey (with passkeys on) or an account at an enabled social provider before their password can go. `force` skips that check, with a secret key only.

Every change writes a security event (`password.set`, `password.changed`, `password.reset`, `password.removed`, `password.change_required`), and a change or removal of an existing password sends the user a [security notice](emailauthn://docs/security/notices.md). Changing or removing a password also cancels the user's open flows, but for those of the session that made the change.

## Errors

| Reason                      | Cause                                                             | What to do                                         |
| --------------------------- | ----------------------------------------------------------------- | -------------------------------------------------- |
| `PASSWORD_INCORRECT`        | The password is wrong, or the address has no user or no password. | Let the user try again, or offer the emailed code. |
| `PASSWORD_TOO_WEAK`         | A new password breaks a rule; metadata `rule` names it.           | Show the rule and ask again.                       |
| `PASSWORD_BREACHED`         | A new password appears in a known breach.                         | Ask for another.                                   |
| `PASSWORD_NOT_SET`          | The user has no password.                                         |                                                    |
| `PASSWORD_HASH_UNSUPPORTED` | An imported hash is in no accepted format or outside the bounds.  | Check the table above.                             |
| `TOO_MANY_ATTEMPTS`         | Password sign-in for this address is locked.                      | Wait for `RetryInfo`, or sign in by email.         |
| `RATE_LIMITED`              | Too many failed proofs from this IP address this hour.            | Wait for `RetryInfo`.                              |
| `FACTOR_NOT_ENABLED`        | Passwords are off in the project's policy.                        | Turn them on, or use another method.               |
| `LAST_SIGN_IN_METHOD`       | Removing the password would leave the user no way in.             | Add another method first, or pass `force`.         |
