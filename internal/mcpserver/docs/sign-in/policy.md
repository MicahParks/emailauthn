# Sign-in policy

Each project has one sign-in policy. It decides which methods a sign-in page offers, whether a second factor is asked, who may create an account, how recent a sign-in must be for sensitive changes, and which security emails go out. Every step of every [flow](emailauthn://docs/concepts/flows.md) reads it as it runs, so a change applies to the next step of a sign-in already in progress.

A new project starts with email codes and links on and everything else off: no passwords, no passkeys, no multi-factor authentication, sign-ups open, and one email address per user.

## The settings

The fields are listed by their JSON names, as the management API takes them. The dashboard shows the same settings on the project's **Sign-in methods** page.

### Email

| Field          | Default                      | Meaning                                                                                                                                                                                                                    |
| -------------- | ---------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `emailEnabled` | `true`                       | Users can sign in with an emailed code or link.                                                                                                                                                                            |
| `emailPreset`  | `EMAIL_PRESET_CODE_AND_LINK` | What a sign-in email carries when the caller does not choose: a code and a link, `EMAIL_PRESET_CODE_ONLY`, or `EMAIL_PRESET_LINK_ONLY`. See [Email codes and links](emailauthn://docs/sign-in/email.md#presets). |

The code length, the wrong codes allowed per email, and how long an email stays valid are project settings, on the project's **Settings** page, not part of the policy.

### Passwords

| Field                 | Default                   | Meaning                                                                                                                                                                                                                                    |
| --------------------- | ------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `passwordEnabled`     | `false`                   | Users can sign in with a password and reset a forgotten one.                                                                                                                                                                               |
| `passwordMinLength`   | `15`                      | 8 to 64 characters. A user with an authenticator app or a passkey needs only 8.                                                                                                                                                            |
| `passwordBreachCheck` | `false`                   | Refuse passwords found in known breaches. It sends a 5-character hash prefix to a third party; see [the breach check](emailauthn://docs/sign-in/passwords.md#the-breach-check).                                                  |
| `passwordAtSignUp`    | `PASSWORD_AT_SIGN_UP_OFF` | Whether a new user is asked for a password after proving their address: `PASSWORD_AT_SIGN_UP_OFF`, `PASSWORD_AT_SIGN_UP_OPTIONAL`, or `PASSWORD_AT_SIGN_UP_REQUIRED`. You may set it while passwords are off; it applies once they are on. |

[Passwords](emailauthn://docs/sign-in/passwords.md) covers the rules, resets, and imports.

### Passkeys

| Field                     | Default                                       | Meaning                                                                                                                                                        |
| ------------------------- | --------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `passkeyEnabled`          | `false`                                       | Users can sign in with a passkey and add one.                                                                                                                  |
| `passkeyRpId`             | The registrable domain of the instance's host | The relying party ID passkeys are bound to. For an instance at `auth.example.com` it is `example.com`. It is the host itself for `localhost` or an IP address. |
| `passkeySatisfiesMfa`     | `true`                                        | A passkey that verified the user (a PIN or biometric) passes multi-factor authentication on its own.                                                           |
| `passkeyEnrollmentPrompt` | `true`                                        | Offer a passkey to a user who signed in another way and has none.                                                                                              |

[Passkeys](emailauthn://docs/sign-in/passkeys.md) covers the relying party ID, the domains it reaches, and related origins.

### Multi-factor authentication

| Field        | Default        | Meaning                                                                                                                                                                                 |
| ------------ | -------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `mfa`        | `MFA_MODE_OFF` | `MFA_MODE_OFF` never asks a second factor. `MFA_MODE_OPTIONAL` asks it of users who enrolled one. `MFA_MODE_REQUIRED` asks it of everyone, and a user with none enrolls one at sign-in. |
| `mfaTotp`    | `true`         | An authenticator app counts as a second factor.                                                                                                                                         |
| `mfaPasskey` | `true`         | A passkey counts as a second factor, when passkeys are on.                                                                                                                              |

Recovery codes back up the factors that count; they never count on their own. [Multi-factor authentication](emailauthn://docs/sign-in/mfa.md) covers enrollment, step-up, and assurance levels.

### Sign-ups and accounts

| Field                    | Default             | Meaning                                                                                                                                                                                                                                                                                                         |
| ------------------------ | ------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `signUpsEnabled`         | `true`              | An address no user has creates a user when its sign-in completes. Off, only existing users sign in. See [Sign-ups](emailauthn://docs/sign-in/sign-ups.md).                                                                                                                                            |
| `autoLinkSocial`         | `true`              | A social account whose address the provider verified links to the user who already holds that verified address, without asking. Off, the user confirms the address with an emailed code first. See [Social sign-in](emailauthn://docs/sign-in/social.md#how-a-social-account-finds-its-user).         |
| `oneEmailPerUser`        | `true`              | A user has exactly one address, and changing it replaces the old one. Off, a user may verify up to 10 and sign in with any of them. Turning it on fails with `ONE_EMAIL_PER_USER` while a user has several. See [One address or several](emailauthn://docs/concepts/users.md#one-address-or-several). |
| `reauthenticationWindow` | `600s` (10 minutes) | 1 minute to 24 hours. How recent a sign-in must be before a user changes their own credentials with their access token. See [the reauthentication window](#the-reauthentication-window).                                                                                                                        |

### Notices

| Field              | Default | Meaning                                                                                                       |
| ------------------ | ------- | ------------------------------------------------------------------------------------------------------------- |
| `securityNotices`  | `true`  | Email a user when their password, an address, a second factor, a passkey, or a linked social account changes. |
| `newDeviceNotices` | `false` | Email a user when they sign in from a device not seen in 90 days.                                             |

[Security notices](emailauthn://docs/security/notices.md) lists every notice and what it says.

### Read-only fields

| Field            | Meaning                                                                                                                                                                                                                                                                                                                                                              |
| ---------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `name`           | `projects/{project}/signInPolicy`.                                                                                                                                                                                                                                                                                                                                   |
| `updateTime`     | When the policy last changed.                                                                                                                                                                                                                                                                                                                                        |
| `passkeyOrigins` | The instance's own origin, then each allowed origin of the project, each with `sameSite`: whether it is on the relying party ID's domain. An origin that is not needs a related origins file; see [Passkeys](emailauthn://docs/sign-in/passkeys.md#related-origins). `pastLabelLimit` marks one browsers ignore, past the file's fifth registrable domain. |

## One method stays on

A project always keeps at least one first factor: email, passwords, passkeys, or an enabled social provider. A change that would turn off the last one fails with `FACTOR_NOT_ENABLED`, and so does disabling or deleting the project's only enabled social provider while the other three are off. Nobody can lock every user out of a project by accident.

Multi-factor authentication needs a factor a user can enroll. `mfa` other than `MFA_MODE_OFF` fails with `FACTOR_NOT_ENABLED` unless `mfaTotp` is on, or `mfaPasskey` is on with passkeys on.

## The reauthentication window

A user's own access token may change or remove their password, add or remove a passkey, an authenticator app, or a social account, change, add, or remove an address, and replace their recovery codes. Each of those needs a recent sign-in, except a password change that sends the current password: the session's sign-in time must be within the window, and its assurance level must be the highest the user can reach, which is 2 when they hold a second factor that counts.

When it is not, the call fails with `REAUTHENTICATION_REQUIRED`, and the error's metadata carries `required_aal` and `max_age_seconds`. Run a `FLOW_INTENT_REAUTHENTICATE` flow for the user, then retry. [Multi-factor authentication](emailauthn://docs/sign-in/mfa.md#step-up) shows the round trip.

A secret key is never asked for a recent sign-in: your backend decides for itself.

## Change the policy

In the dashboard, a project's owners and admins change it on the **Sign-in methods** page. Every change is recorded in the [security log](emailauthn://docs/security/security-log.md) as `sign_in_policy.updated`, with the values that changed.

From a script, call `SignInPolicyService.UpdateSignInPolicy` in the [management API](emailauthn://docs/manage/management-api.md) with a personal access token of a project admin or owner, or the bootstrap token. The `updateMask` is required and names every field the call writes; fields it leaves out keep their values. In JSON it is one string of field names in lowerCamelCase, separated by commas.

This call turns on passwords and asks a second factor of users who enrolled one:

```bash
curl https://auth.example.com/api/emailauthn.admin.v1.SignInPolicyService/UpdateSignInPolicy \
  -H "Authorization: Bearer $EMAILAUTHN_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "signInPolicy": {
      "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/signInPolicy",
      "passwordEnabled": true,
      "passwordAtSignUp": "PASSWORD_AT_SIGN_UP_OPTIONAL",
      "mfa": "MFA_MODE_OPTIONAL"
    },
    "updateMask": "passwordEnabled,passwordAtSignUp,mfa"
  }'
```

`EMAILAUTHN_TOKEN` holds the token (`ea_pat_…` or `ea_bt_…`). The response is the whole policy after the change. A call that changes no value writes nothing and records no event.

`GetSignInPolicy` reads the policy, with the same `name`, for any member of the project. The policy carries an `etag`: send it back on `UpdateSignInPolicy` and the call fails with `ETAG_MISMATCH` if someone changed the policy since you read it, instead of overwriting their change.

`ResetSignInPolicy`, with the `name` and an optional `etag`, puts every setting back to a new project's default, as **Reset to defaults** under **Reset sign-in methods** does on the dashboard page. Users keep the passwords, passkeys, and authenticator apps they set up, but cannot use a method that is now off. It is recorded as `sign_in_policy.updated` with `detail.change` `reset`, and fails with `PASSKEY_RP_ID_IN_USE` when passkeys are registered under a relying party ID other than the default, and with `ONE_EMAIL_PER_USER` while a user has more than one address.

| Reason                  | Cause                                                                                                                                             |
| ----------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------- |
| `FACTOR_NOT_ENABLED`    | The change would leave no first factor, or turns on multi-factor authentication with no factor that counts.                                       |
| `PASSKEY_RP_ID_INVALID` | `passkeyRpId` is not a host name, or is not the instance's host, an allowed origin's host, or a parent domain of one that is not a public suffix. |
| `PASSKEY_RP_ID_IN_USE`  | Passkeys are registered under the current relying party ID. Changing it would stop them working; remove them first.                               |
| `ONE_EMAIL_PER_USER`    | `oneEmailPerUser` would turn on while users have more than one address. The metadata `users` counts them.                                         |
| `ETAG_MISMATCH`         | The `etag` sent is not the policy's current one. Read it again and retry.                                                                         |
| `INVALID_ARGUMENT`      | No `updateMask`, a path that cannot be written, or a value out of range.                                                                          |
| `TOKEN_READ_ONLY`       | The personal access token is read-only.                                                                                                           |

## What sign-in pages see

`GetProjectConfig` in the product API returns the public part of the policy to anything that renders a sign-in page: the [drop-in components](emailauthn://docs/integrate/components.md), the hosted sign-in page, or your own. Any key may call it, and a publishable key gets the same answer as a secret key.

**Get the project's sign-in configuration** `POST /emailauthn.v1.ProjectConfigService/GetProjectConfig`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.ProjectConfigService/GetProjectConfig \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{}'
```

Go:

```go
response, err := client.ProjectConfig.GetProjectConfig(ctx, &emailauthnv1.GetProjectConfigRequest{})
if err != nil {
	return err
}
config := response.GetProjectConfig()
```

TypeScript:

```typescript
const { projectConfig } = await client.projectConfig.getProjectConfig({});
console.log(projectConfig?.productName);
```

Python:

```python
from emailauthn.v1.project_config_service_pb import GetProjectConfigRequest

response = client.project_config.get_project_config(GetProjectConfigRequest())
print(response.project_config.product_name)
```

Kotlin:

```kotlin
import com.emailauthn.v1.getProjectConfigRequest

val response = emailAuthn.projectConfig.getProjectConfig(
    getProjectConfigRequest {},
).getOrThrow()
println(response.projectConfig.productName)
```

Swift:

```swift
let config = try await emailauthn.projectConfig.getProjectConfig(
    request: .init()
).result.get().projectConfig
print(config.productName)
```

Dart:

```dart
final response = await client.projectConfig.getProjectConfig(
  GetProjectConfigRequest(),
);
print(response.projectConfig.productName);
```

Rust:

```rust
let response = client
    .project_config
    .get_project_config(v1::GetProjectConfigRequest::default())
    .await?
    .into_owned();
let config = response.project_config;
```

**Response**

```json
{
  "projectConfig": {
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/projectConfig",
    "productName": "Example",
    "brandColor": "#4f46e5",
    "brandTextColor": "#ffffff",
    "logoUri": "https://auth.example.com/api/logos/01a1be04-5890-7fe1-9d57-c81c4dada859/light.png",
    "logoDarkUri": "",
    "iconUri": "",
    "firstFactors": [
      "AUTH_FACTOR_EMAIL_CODE",
      "AUTH_FACTOR_EMAIL_LINK"
    ],
    "emailPreset": "EMAIL_PRESET_CODE_AND_LINK",
    "password": {
      "minLength": 15,
      "maxLength": 128
    },
    "passkeys": {
      "enabled": false,
      "rpId": ""
    },
    "mfa": "MFA_MODE_OFF",
    "signUpsEnabled": true,
    "captcha": {
      "provider": "CAPTCHA_PROVIDER_NONE"
    },
    "links": {
      "termsUri": "https://example.com/terms",
      "privacyUri": "https://example.com/privacy",
      "supportUri": ""
    },
    "locales": [
      "en",
      "de",
      "es",
      "fr",
      "it",
      "ja",
      "nl",
      "pt-BR"
    ],
    "reauthenticationWindow": "300s",
    "oneEmailPerUser": true
  }
}
```

| Field                    | From the policy                                                                                                                                                                        |
| ------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `firstFactors`           | `AUTH_FACTOR_EMAIL_CODE` and `AUTH_FACTOR_EMAIL_LINK` as the preset allows, `AUTH_FACTOR_PASSWORD`, `AUTH_FACTOR_PASSKEY`, and `AUTH_FACTOR_SOCIAL` when a social provider is enabled. |
| `emailPreset`            | The default preset.                                                                                                                                                                    |
| `password`               | `minLength`, the policy's minimum, and `maxLength`, 128.                                                                                                                               |
| `passkeys`               | Whether passkeys are on, and the relying party ID.                                                                                                                                     |
| `socialProviders`        | Each enabled provider's ID, kind, and button label.                                                                                                                                    |
| `mfa`, `secondFactors`   | The mode, and the factors that count: `AUTH_FACTOR_TOTP`, `AUTH_FACTOR_PASSKEY`, then `AUTH_FACTOR_RECOVERY_CODE` beside them.                                                         |
| `signUpsEnabled`         | Whether unknown addresses may sign up.                                                                                                                                                 |
| `reauthenticationWindow` | The window.                                                                                                                                                                            |
| `oneEmailPerUser`        | Whether a user has exactly one address, changed with a `CHANGE_EMAIL` flow.                                                                                                            |

It also carries the branding, the CAPTCHA provider and site key, the project's links, and its locales. It never says anything about a user: what one user can sign in with appears only in a flow, after a first factor passes.

## The dashboard's own sign-in

The dashboard signs its accounts in through the same flow, against a policy no project page or API reaches. Two settings of the instance write it at every start: `EMAILAUTHN_ADMIN_MFA` (`off`, `optional`, or `required`; `optional` by default) and `EMAILAUTHN_ADMIN_PASSWORD` (`false` by default). See [Configuration](emailauthn://docs/self-hosting/configuration.md).
