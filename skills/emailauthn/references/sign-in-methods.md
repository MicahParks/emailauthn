<!-- Generated from the EmailAuthn docs by frontend/scripts/docs/assets.mjs. Do not edit. -->

# EmailAuthn sign-in methods

## Sign-in policy

Each project has one sign-in policy. It decides which methods a sign-in page offers, whether a second factor is asked, who may create an account, how recent a sign-in must be for sensitive changes, and which security emails go out. Every step of every [flow](https://emailauthn.com/docs/concepts/flows.md) reads it as it runs, so a change applies to the next step of a sign-in already in progress.

A new project starts with email codes and links on and everything else off: no passwords, no passkeys, no multi-factor authentication, sign-ups open, and one email address per user.

### The settings

The fields are listed by their JSON names, as the management API takes them. The dashboard shows the same settings on the project's **Sign-in methods** page.

#### Email

| Field          | Default                      | Meaning                                                                                                                                                                                                                    |
| -------------- | ---------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `emailEnabled` | `true`                       | Users can sign in with an emailed code or link.                                                                                                                                                                            |
| `emailPreset`  | `EMAIL_PRESET_CODE_AND_LINK` | What a sign-in email carries when the caller does not choose: a code and a link, `EMAIL_PRESET_CODE_ONLY`, or `EMAIL_PRESET_LINK_ONLY`. See [Email codes and links](https://emailauthn.com/docs/sign-in/email.md#presets). |

The code length, the wrong codes allowed per email, and how long an email stays valid are project settings, on the project's **Settings** page, not part of the policy.

#### Passwords

| Field                 | Default                   | Meaning                                                                                                                                                                                                                                    |
| --------------------- | ------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `passwordEnabled`     | `false`                   | Users can sign in with a password and reset a forgotten one.                                                                                                                                                                               |
| `passwordMinLength`   | `15`                      | 8 to 64 characters. A user with an authenticator app or a passkey needs only 8.                                                                                                                                                            |
| `passwordBreachCheck` | `false`                   | Refuse passwords found in known breaches. It sends a 5-character hash prefix to a third party; see [the breach check](https://emailauthn.com/docs/sign-in/passwords.md#the-breach-check).                                                  |
| `passwordAtSignUp`    | `PASSWORD_AT_SIGN_UP_OFF` | Whether a new user is asked for a password after proving their address: `PASSWORD_AT_SIGN_UP_OFF`, `PASSWORD_AT_SIGN_UP_OPTIONAL`, or `PASSWORD_AT_SIGN_UP_REQUIRED`. You may set it while passwords are off; it applies once they are on. |

[Passwords](https://emailauthn.com/docs/sign-in/passwords.md) covers the rules, resets, and imports.

#### Passkeys

| Field                     | Default                                       | Meaning                                                                                                                                                        |
| ------------------------- | --------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `passkeyEnabled`          | `false`                                       | Users can sign in with a passkey and add one.                                                                                                                  |
| `passkeyRpId`             | The registrable domain of the instance's host | The relying party ID passkeys are bound to. For an instance at `auth.example.com` it is `example.com`. It is the host itself for `localhost` or an IP address. |
| `passkeySatisfiesMfa`     | `true`                                        | A passkey that verified the user (a PIN or biometric) passes multi-factor authentication on its own.                                                           |
| `passkeyEnrollmentPrompt` | `true`                                        | Offer a passkey to a user who signed in another way and has none.                                                                                              |

[Passkeys](https://emailauthn.com/docs/sign-in/passkeys.md) covers the relying party ID, the domains it reaches, and related origins.

#### Multi-factor authentication

| Field        | Default        | Meaning                                                                                                                                                                                 |
| ------------ | -------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `mfa`        | `MFA_MODE_OFF` | `MFA_MODE_OFF` never asks a second factor. `MFA_MODE_OPTIONAL` asks it of users who enrolled one. `MFA_MODE_REQUIRED` asks it of everyone, and a user with none enrolls one at sign-in. |
| `mfaTotp`    | `true`         | An authenticator app counts as a second factor.                                                                                                                                         |
| `mfaPasskey` | `true`         | A passkey counts as a second factor, when passkeys are on.                                                                                                                              |

Recovery codes back up the factors that count; they never count on their own. [Multi-factor authentication](https://emailauthn.com/docs/sign-in/mfa.md) covers enrollment, step-up, and assurance levels.

#### Sign-ups and accounts

| Field                    | Default             | Meaning                                                                                                                                                                                                                                                                                                         |
| ------------------------ | ------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `signUpsEnabled`         | `true`              | An address no user has creates a user when its sign-in completes. Off, only existing users sign in. See [Sign-ups](https://emailauthn.com/docs/sign-in/sign-ups.md).                                                                                                                                            |
| `autoLinkSocial`         | `true`              | A social account whose address the provider verified links to the user who already holds that verified address, without asking. Off, the user confirms the address with an emailed code first. See [Social sign-in](https://emailauthn.com/docs/sign-in/social.md#how-a-social-account-finds-its-user).         |
| `oneEmailPerUser`        | `true`              | A user has exactly one address, and changing it replaces the old one. Off, a user may verify up to 10 and sign in with any of them. Turning it on fails with `ONE_EMAIL_PER_USER` while a user has several. See [One address or several](https://emailauthn.com/docs/concepts/users.md#one-address-or-several). |
| `reauthenticationWindow` | `600s` (10 minutes) | 1 minute to 24 hours. How recent a sign-in must be before a user changes their own credentials with their access token. See [the reauthentication window](#the-reauthentication-window).                                                                                                                        |

#### Notices

| Field              | Default | Meaning                                                                                                       |
| ------------------ | ------- | ------------------------------------------------------------------------------------------------------------- |
| `securityNotices`  | `true`  | Email a user when their password, an address, a second factor, a passkey, or a linked social account changes. |
| `newDeviceNotices` | `false` | Email a user when they sign in from a device not seen in 90 days.                                             |

[Security notices](https://emailauthn.com/docs/security/notices.md) lists every notice and what it says.

#### Read-only fields

| Field            | Meaning                                                                                                                                                                                                                                                                                                                                                              |
| ---------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `name`           | `projects/{project}/signInPolicy`.                                                                                                                                                                                                                                                                                                                                   |
| `updateTime`     | When the policy last changed.                                                                                                                                                                                                                                                                                                                                        |
| `passkeyOrigins` | The instance's own origin, then each allowed origin of the project, each with `sameSite`: whether it is on the relying party ID's domain. An origin that is not needs a related origins file; see [Passkeys](https://emailauthn.com/docs/sign-in/passkeys.md#related-origins). `pastLabelLimit` marks one browsers ignore, past the file's fifth registrable domain. |

### One method stays on

A project always keeps at least one first factor: email, passwords, passkeys, or an enabled social provider. A change that would turn off the last one fails with `FACTOR_NOT_ENABLED`, and so does disabling or deleting the project's only enabled social provider while the other three are off. Nobody can lock every user out of a project by accident.

Multi-factor authentication needs a factor a user can enroll. `mfa` other than `MFA_MODE_OFF` fails with `FACTOR_NOT_ENABLED` unless `mfaTotp` is on, or `mfaPasskey` is on with passkeys on.

### The reauthentication window

A user's own access token may change or remove their password, add or remove a passkey, an authenticator app, or a social account, change, add, or remove an address, and replace their recovery codes. Each of those needs a recent sign-in, except a password change that sends the current password: the session's sign-in time must be within the window, and its assurance level must be the highest the user can reach, which is 2 when they hold a second factor that counts.

When it is not, the call fails with `REAUTHENTICATION_REQUIRED`, and the error's metadata carries `required_aal` and `max_age_seconds`. Run a `FLOW_INTENT_REAUTHENTICATE` flow for the user, then retry. [Multi-factor authentication](https://emailauthn.com/docs/sign-in/mfa.md#step-up) shows the round trip.

A secret key is never asked for a recent sign-in: your backend decides for itself.

### Change the policy

In the dashboard, a project's owners and admins change it on the **Sign-in methods** page. Every change is recorded in the [security log](https://emailauthn.com/docs/security/security-log.md) as `sign_in_policy.updated`, with the values that changed.

From a script, call `SignInPolicyService.UpdateSignInPolicy` in the [management API](https://emailauthn.com/docs/manage/management-api.md) with a personal access token of a project admin or owner, or the bootstrap token. The `updateMask` is required and names every field the call writes; fields it leaves out keep their values. In JSON it is one string of field names in lowerCamelCase, separated by commas.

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

### What sign-in pages see

`GetProjectConfig` in the product API returns the public part of the policy to anything that renders a sign-in page: the [drop-in components](https://emailauthn.com/docs/integrate/components.md), the hosted sign-in page, or your own. Any key may call it, and a publishable key gets the same answer as a secret key.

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

### The dashboard's own sign-in

The dashboard signs its accounts in through the same flow, against a policy no project page or API reaches. Two settings of the instance write it at every start: `EMAILAUTHN_ADMIN_MFA` (`off`, `optional`, or `required`; `optional` by default) and `EMAILAUTHN_ADMIN_PASSWORD` (`false` by default). See [Configuration](https://emailauthn.com/docs/self-hosting/configuration.md).

## Email codes and links

With email sign-in, EmailAuthn emails the user a one-time code, a magic link, or both, and proving control of the mailbox signs them in. It is on in every new project, needs nothing from the user but an address, and is the method we recommend you keep: every other method can fall back to it, and a forgotten password or a lost passkey never locks a user out.

Each email belongs to a [flow](https://emailauthn.com/docs/concepts/flows.md). You start the flow with the user's address, EmailAuthn sends the email, and the user's code or link completes the flow with the user, a session, and its tokens.

### Presets

A preset decides what an email carries.

| Preset                       | The email holds                       | The user                                                     |
| ---------------------------- | ------------------------------------- | ------------------------------------------------------------ |
| `EMAIL_PRESET_CODE_AND_LINK` | A code first, with a link beneath it. | Types the code, or opens the link. Using either spends both. |
| `EMAIL_PRESET_CODE_ONLY`     | A code.                               | Reads it on any device and types it where they started.      |
| `EMAIL_PRESET_LINK_ONLY`     | A link.                               | Opens it.                                                    |

The project's default preset is `emailPreset` in the [sign-in policy](https://emailauthn.com/docs/sign-in/policy.md), on the **Sign-in methods** page: code and link unless you change it. A caller may choose another for one email with `sendEmail.preset`; `EMAIL_PRESET_UNSPECIFIED` means the project's default.

A code works wherever the user reads their mail. A link is one tap, but it signs in the browser that started the flow, so a user who reads mail on their phone and signs in on a laptop is asked to [approve](#opened-in-another-browser) instead. The default carries both, so either works.

A link needs a [redirect URI](#register-a-redirect-uri). Until the project has one, a code-and-link email goes out with the code only, and a link-only email fails with `REDIRECT_URI_NOT_ALLOWED`.

The flow's `factors` lists `AUTH_FACTOR_EMAIL_CODE`, `AUTH_FACTOR_EMAIL_LINK`, or both, from the preset of the email it sent, or of the project's default before it sends one.

### Send the email

`CreateFlow` with an `email` sends the email at once when email is the only method the project offers:

**Start a sign-in** `POST /emailauthn.v1.FlowService/CreateFlow`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.FlowService/CreateFlow \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "intent": "FLOW_INTENT_SIGN_IN",
    "email": "ada@example.com",
    "endUserIpAddress": "203.0.113.7",
    "endUserAgent": "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)"
  }'
```

Go:

```go
request := emailauthnv1.CreateFlowRequest_builder{
	Intent:           emailauthnv1.FlowIntent_FLOW_INTENT_SIGN_IN.Enum(),
	Email:            proto.String("ada@example.com"),
	EndUserIpAddress: proto.String("203.0.113.7"),
	EndUserAgent:     proto.String("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)"),
}.Build()
created, err := client.Flows.CreateFlow(ctx, request)
if err != nil {
	return err
}
flowName, flowToken := created.GetFlow().GetName(), created.GetFlowToken()
```

TypeScript:

```typescript
import { FlowIntent } from "emailauthn";

const { flow, flowToken } = await client.flows.createFlow({
  intent: FlowIntent.SIGN_IN,
  email: "ada@example.com",
  endUserIpAddress: "203.0.113.7",
  endUserAgent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)",
});
console.log(flow?.name, flowToken);
```

Python:

```python
from emailauthn.v1.flow_pb import FlowIntent
from emailauthn.v1.flow_service_pb import CreateFlowRequest

created = client.flows.create_flow(
    CreateFlowRequest(
        intent=FlowIntent.SIGN_IN,
        email="ada@example.com",
        end_user_ip_address="203.0.113.7",
        end_user_agent="Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)",
    )
)
flow_name, flow_token = created.flow.name, created.flow_token
```

Kotlin:

```kotlin
import com.emailauthn.v1.FlowIntent
import com.emailauthn.v1.createFlowRequest

val created = emailAuthn.flows.createFlow(
    createFlowRequest {
        intent = FlowIntent.FLOW_INTENT_SIGN_IN
        email = "ada@example.com"
        endUserIpAddress = "203.0.113.7"
        endUserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)"
    },
).getOrThrow()
val flowName = created.flow.name
val flowToken = created.flowToken
```

Swift:

```swift
let created = try await emailauthn.flows.createFlow(
    request: .with {
        $0.intent = .signIn
        $0.email = "ada@example.com"
        $0.endUserIpAddress = "203.0.113.7"
        $0.endUserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)"
    }
).result.get()
let flowName = created.flow.name
let flowToken = created.flowToken
```

Dart:

```dart
final created = await client.flows.createFlow(
  CreateFlowRequest(
    intent: FlowIntent.FLOW_INTENT_SIGN_IN,
    email: 'ada@example.com',
    endUserIpAddress: '203.0.113.7',
    endUserAgent: 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)',
  ),
);
final flowName = created.flow.name;
final flowToken = created.flowToken;
```

Rust:

```rust
let created = client
    .flows
    .create_flow(
        v1::CreateFlowRequest::default()
            .with_intent(v1::FlowIntent::SignIn)
            .with_email("ada@example.com")
            .with_end_user_ip_address("203.0.113.7")
            .with_end_user_agent("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)"),
    )
    .await?
    .into_owned();
let flow_name = created.flow.name.clone().unwrap_or_default();
let flow_token = created.flow_token.clone().unwrap_or_default();
```

**Response**

```json
{
  "flow": {
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
    "intent": "FLOW_INTENT_SIGN_IN",
    "state": "FLOW_STATE_ACTIVE",
    "step": "FLOW_STEP_FIRST_FACTOR",
    "createTime": "2026-11-09T01:55:28.585907Z",
    "expireTime": "2026-11-09T02:25:28.585907Z",
    "email": "ada@example.com",
    "factors": [
      "AUTH_FACTOR_EMAIL_CODE",
      "AUTH_FACTOR_EMAIL_LINK"
    ],
    "emailChallenge": {
      "preset": "EMAIL_PRESET_CODE_AND_LINK",
      "codeLength": 6,
      "expireTime": "2026-11-09T02:05:28.585907Z",
      "remainingAttempts": 5,
      "resendTime": "2026-11-09T01:55:58.585907Z"
    },
    "requiredAal": 1,
    "remainingAttempts": 10,
    "skippable": false,
    "captchaRequired": false,
    "approvedElsewhere": false
  },
  "flowToken": "ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0..."
}
```

The response's `flow.emailChallenge` describes the email: its `preset`, the `codeLength`, when it expires, the wrong codes it still allows, and the earliest moment a resend is accepted.

When the project also offers passwords, passkeys, or social sign-in, the flow waits at `FLOW_STEP_FIRST_FACTOR` for the user to choose. Send the email then with a `sendEmail` input:

```json
{
  "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
  "flowToken": "ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0...",
  "input": {
    "sendEmail": {
      "preset": "EMAIL_PRESET_CODE_ONLY"
    }
  }
}
```

To send it at once whatever else the project offers, put the same options in `CreateFlow`'s `sendEmail`.

| `sendEmail` field | Effect                                                                                                                         |
| ----------------- | ------------------------------------------------------------------------------------------------------------------------------ |
| `preset`          | The preset for this email. Defaults to the project's.                                                                          |
| `delivery`        | `EMAIL_DELIVERY_EMAIL`, the default, or `EMAIL_DELIVERY_RETURNED` to [deliver it yourself](#deliver-the-credentials-yourself). |
| `redirectUri`     | Where the link points: a registered redirect URI. Defaults to the project's first.                                             |
| `locale`          | The email's language, as a BCP 47 tag. Defaults to the flow's `locale`, which defaults to `en`.                                |

The [abuse rules](https://emailauthn.com/docs/security/abuse-protection.md) run before every email: email domain rules, CAPTCHA for every caller but a secret key, and hourly limits per address and per IP address. A refusal is the same whether or not the address has a user.

### Submit the code

Send what the user typed as `emailCode`:

**Submit the emailed code** `POST /emailauthn.v1.FlowService/AdvanceFlow`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.FlowService/AdvanceFlow \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
    "flowToken": "ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0...",
    "input": {
      "emailCode": "687020"
    },
    "endUserIpAddress": "203.0.113.7",
    "endUserAgent": "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)"
  }'
```

Go:

```go
request := emailauthnv1.AdvanceFlowRequest_builder{
	Name:      proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9"),
	FlowToken: proto.String("ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0..."),
	Input: emailauthnv1.FlowInput_builder{
		EmailCode: proto.String("687020"),
	}.Build(),
	EndUserIpAddress: proto.String("203.0.113.7"),
	EndUserAgent:     proto.String("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)"),
}.Build()
advanced, err := client.Flows.AdvanceFlow(ctx, request)
if err != nil {
	return err
}
result := advanced.GetResult()
user := result.GetUser()
accessToken, refreshToken := result.GetAccessToken(), result.GetRefreshToken()
```

TypeScript:

```typescript
const { result } = await client.flows.advanceFlow({
  name: "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
  flowToken: "ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0...",
  action: {
    case: "input",
    value: { input: { case: "emailCode", value: "687020" } },
  },
  endUserIpAddress: "203.0.113.7",
  endUserAgent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)",
});
const { user, accessToken, refreshToken } = result ?? {};
```

Python:

```python
from emailauthn.v1.flow_pb import FlowInput
from emailauthn.v1.flow_service_pb import AdvanceFlowRequest
from protobuf import Oneof

advanced = client.flows.advance_flow(
    AdvanceFlowRequest(
        name="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
        flow_token="ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0...",
        action=Oneof("input", FlowInput(input=Oneof("email_code", "687020"))),
        end_user_ip_address="203.0.113.7",
        end_user_agent="Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)",
    )
)
user = advanced.result.user
access_token, refresh_token = advanced.result.access_token, advanced.result.refresh_token
```

Kotlin:

```kotlin
import com.emailauthn.v1.advanceFlowRequest
import com.emailauthn.v1.flowInput

val advanced = emailAuthn.flows.advanceFlow(
    advanceFlowRequest {
        name = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9"
        flowToken = "ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0..."
        input = flowInput { emailCode = "687020" }
        endUserIpAddress = "203.0.113.7"
        endUserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)"
    },
).getOrThrow()
val accessToken = advanced.result.accessToken
val refreshToken = advanced.result.refreshToken
```

Swift:

```swift
let advanced = try await emailauthn.flows.advanceFlow(
    request: .with {
        $0.name = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9"
        $0.flowToken = "ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0..."
        $0.input = .with { $0.emailCode = "687020" }
        $0.endUserIpAddress = "203.0.113.7"
        $0.endUserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)"
    }
).result.get()
let accessToken = advanced.result.accessToken
let refreshToken = advanced.result.refreshToken
```

Dart:

```dart
final advanced = await client.flows.advanceFlow(
  AdvanceFlowRequest(
    name: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9',
    flowToken: 'ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0...',
    input: FlowInput(emailCode: '687020'),
    endUserIpAddress: '203.0.113.7',
    endUserAgent: 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)',
  ),
);
final accessToken = advanced.result.accessToken;
final refreshToken = advanced.result.refreshToken;
```

Rust:

```rust
let advanced = client
    .flows
    .advance_flow(v1::AdvanceFlowRequest {
        name: Some("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9".into()),
        flow_token: Some("ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0...".into()),
        action: v1::FlowInput {
            input: Some(v1::flow_input::Input::EmailCode("687020".into())),
            ..Default::default()
        }
        .into(),
        end_user_ip_address: Some("203.0.113.7".into()),
        end_user_agent: Some("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)".into()),
        ..Default::default()
    })
    .await?
    .into_owned();
let access_token = advanced.result.access_token.clone().unwrap_or_default();
let refresh_token = advanced.result.refresh_token.clone().unwrap_or_default();
```

**Response**

```json
{
  "flow": {
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
    "intent": "FLOW_INTENT_SIGN_IN",
    "state": "FLOW_STATE_COMPLETED",
    "step": "FLOW_STEP_DONE",
    "createTime": "2026-11-09T01:55:28.585907Z",
    "expireTime": "2026-11-09T02:25:28.585907Z",
    "email": "ada@example.com",
    "requiredAal": 1,
    "amr": [
      "email"
    ],
    "remainingAttempts": 10,
    "skippable": false,
    "captchaRequired": false,
    "approvedElsewhere": false
  },
  "result": {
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
    },
    "userCreated": true,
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
      "oidcClientId": ""
    },
    "accessToken": "eyJhbGciOiJSUzI1NiIsImtpZCI6IjAxYTFiZTA0LTU4OTEtNzE5Ny05OWQ5LTE0MDgyMDdlZDI5YyIsInR5cCI6ImF0K2p3dCJ9...",
    "accessTokenExpireTime": "2026-11-09T02:05:41.663519581Z",
    "refreshToken": "ea_rt_AaG-BIEWcWa_0rio-AAAAAAx3k..."
  }
}
```

When nothing else is asked of the user, the response has the flow at `FLOW_STEP_DONE` and, in `result`, the user, a session, and its tokens. A sign-in that proves an address also marks it verified.

### Magic links

#### Register a redirect URI

A link may only point at a URI you have registered on the project. Add them under **Redirect URIs** on the project's **API keys** page, or in the project's `redirectUris` through the management API.

- The URI is matched exactly, character for character.
- It must be `https`. `http` is accepted for `localhost`, `127.0.0.1`, `[::1]`, and `*.localhost`.
- It may carry a path and a query string. It may not carry a fragment or credentials.
- A project holds up to 50. The first is the default.

Each project has its own list. Register `http://localhost:3000/auth/callback` on the project you develop in, and your production URL on the project production uses. The same list holds the return URIs of [social sign-in](https://emailauthn.com/docs/sign-in/social.md).

#### What a link looks like

The link is your redirect URI with a `token` query parameter:

```text
https://app.example.com/auth/callback?token=ea_lt_KCiyHX-vi0jbIy2O9-xFJqojCugZl7IcQlcJFwkRxd4
```

It goes straight to your page; EmailAuthn does not sit in between. Query parameters already on the redirect URI are kept. A `redirectUri` that is not registered fails with `REDIRECT_URI_NOT_ALLOWED`.

#### Exchange the token

The page at the redirect URI reads `token` and sends it as `linkToken`, with the flow this browser started: its `flowToken`, or, from a backend with the secret key, the flow's name as `flow`.

**Verify a magic link** `POST /emailauthn.v1.FlowService/VerifyEmailLink`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.FlowService/VerifyEmailLink \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "linkToken": "ea_lt_KCiyHX-vi0jbIy2O9-xFJqojCugZl7IcQlcJFwkRxd4",
    "flow": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
    "endUserIpAddress": "203.0.113.7",
    "endUserAgent": "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)"
  }'
```

Go:

```go
request := emailauthnv1.VerifyEmailLinkRequest_builder{
	LinkToken:        proto.String("ea_lt_KCiyHX-vi0jbIy2O9-xFJqojCugZl7IcQlcJFwkRxd4"),
	Flow:             proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9"),
	EndUserIpAddress: proto.String("203.0.113.7"),
	EndUserAgent:     proto.String("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)"),
}.Build()
verified, err := client.Flows.VerifyEmailLink(ctx, request)
if err != nil {
	return err
}
result := verified.GetResult()
accessToken, refreshToken := result.GetAccessToken(), result.GetRefreshToken()
```

TypeScript:

```typescript
const { result, approval } = await client.flows.verifyEmailLink({
  linkToken: "ea_lt_KCiyHX-vi0jbIy2O9-xFJqojCugZl7IcQlcJFwkRxd4",
  flow: "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
  endUserIpAddress: "203.0.113.7",
  endUserAgent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)",
});
const { user, accessToken, refreshToken } = result ?? {};
```

Python:

```python
from emailauthn.v1.flow_service_pb import VerifyEmailLinkRequest

verified = client.flows.verify_email_link(
    VerifyEmailLinkRequest(
        link_token="ea_lt_KCiyHX-vi0jbIy2O9-xFJqojCugZl7IcQlcJFwkRxd4",
        flow="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
        end_user_ip_address="203.0.113.7",
        end_user_agent="Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)",
    )
)
access_token, refresh_token = verified.result.access_token, verified.result.refresh_token
```

Kotlin:

```kotlin
import com.emailauthn.v1.verifyEmailLinkRequest

val verified = emailAuthn.flows.verifyEmailLink(
    verifyEmailLinkRequest {
        linkToken = "ea_lt_KCiyHX-vi0jbIy2O9-xFJqojCugZl7IcQlcJFwkRxd4"
        flow = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9"
        endUserIpAddress = "203.0.113.7"
        endUserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)"
    },
).getOrThrow()
val accessToken = verified.result.accessToken
val refreshToken = verified.result.refreshToken
```

Swift:

```swift
let verified = try await emailauthn.flows.verifyEmailLink(
    request: .with {
        $0.linkToken = "ea_lt_KCiyHX-vi0jbIy2O9-xFJqojCugZl7IcQlcJFwkRxd4"
        $0.flow = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9"
        $0.endUserIpAddress = "203.0.113.7"
        $0.endUserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)"
    }
).result.get()
let accessToken = verified.result.accessToken
let refreshToken = verified.result.refreshToken
```

Dart:

```dart
final verified = await client.flows.verifyEmailLink(
  VerifyEmailLinkRequest(
    linkToken: 'ea_lt_KCiyHX-vi0jbIy2O9-xFJqojCugZl7IcQlcJFwkRxd4',
    flow: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9',
    endUserIpAddress: '203.0.113.7',
    endUserAgent: 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)',
  ),
);
final accessToken = verified.result.accessToken;
final refreshToken = verified.result.refreshToken;
```

Rust:

```rust
let verified = client
    .flows
    .verify_email_link(
        v1::VerifyEmailLinkRequest::default()
            .with_link_token("ea_lt_KCiyHX-vi0jbIy2O9-xFJqojCugZl7IcQlcJFwkRxd4")
            .with_flow("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9")
            .with_end_user_ip_address("203.0.113.7")
            .with_end_user_agent("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)"),
    )
    .await?
    .into_owned();
let access_token = verified.result.access_token.clone().unwrap_or_default();
let refresh_token = verified.result.refresh_token.clone().unwrap_or_default();
```

**Response**

```json
{
  "flow": {
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
    "intent": "FLOW_INTENT_SIGN_IN",
    "state": "FLOW_STATE_COMPLETED",
    "step": "FLOW_STEP_DONE",
    "createTime": "2026-11-09T01:55:28.585907Z",
    "expireTime": "2026-11-09T02:25:28.585907Z",
    "email": "ada@example.com",
    "requiredAal": 1,
    "amr": [
      "email"
    ],
    "remainingAttempts": 10,
    "skippable": false,
    "captchaRequired": false,
    "approvedElsewhere": false
  },
  "result": {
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
    },
    "userCreated": true,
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
      "oidcClientId": ""
    },
    "accessToken": "eyJhbGciOiJSUzI1NiIsImtpZCI6IjAxYTFiZTA0LTU4OTEtNzE5Ny05OWQ5LTE0MDgyMDdlZDI5YyIsInR5cCI6ImF0K2p3dCJ9...",
    "accessTokenExpireTime": "2026-11-09T02:05:41.663519581Z",
    "refreshToken": "ea_rt_AaG-BIEWcWa_0rio-AAAAAAx3k..."
  },
  "decided": false
}
```

The response is the same as for a code: the flow, and, when nothing else is asked of the user, the result with the user, a session, and its tokens.

You can make the exchange in two places:

- **On your backend**, with a secret key. Your callback page posts the token to your server, which looks up the flow it started for this browser, calls `VerifyEmailLink` with the flow's name in `flow`, and sets its own cookie. A secret key's `flowToken` is ignored here. Forward the user's IP address and user agent, as [below](#forward-the-end-user). A secret-key call that names no flow is treated as another browser.
- **In the page or the app**, with a publishable key and the `flowToken` it kept. See [Browser and mobile apps](https://emailauthn.com/docs/integrate/browser-and-mobile.md).

The [sign-in component](https://emailauthn.com/docs/integrate/components.md) does this for you: placed on the page a link opens, it reads `token` from the address bar.

#### Opened in another browser

A link opened where its flow did not start, such as on a phone after asking on a laptop, completes nothing on its own. `VerifyEmailLink` without that browser's flow spends nothing and returns `approval`: who is asking, from where, and when.

```json
{
  "approval": {
    "intent": "FLOW_INTENT_SIGN_IN",
    "ipAddress": "203.0.113.7",
    "userAgent": "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)",
    "createTime": "2026-12-12T15:04:05Z",
    "approvable": true
  },
  "decided": false
}
```

The [sign-in component](https://emailauthn.com/docs/integrate/components.md) shows it as a question:

Show the person what is asking and let them decide. Call `VerifyEmailLink` again with the same `linkToken` and a `decision`:

```json
{
  "linkToken": "ea_lt_KCiyHX-vi0jbIy2O9-xFJqojCugZl7IcQlcJFwkRxd4",
  "decision": "LINK_DECISION_APPROVE"
}
```

The response then has `decided` set. `LINK_DECISION_DENY` cancels the other browser's flow. `LINK_DECISION_APPROVE` proves its email factor, and the browser that started the flow carries on: poll `GetFlow` there until the step moves past `FLOW_STEP_FIRST_FACTOR`. The flow then carries `approvedElsewhere`: whoever opened the link chose the account, so ask the person here, "Continue as <ada@example.com>?" with the flow's `email`, before anything else. When they agree, go on with the step the flow shows, such as a second factor or a new password. Once it is `FLOW_STATE_COMPLETED`, send `AdvanceFlow` with `collect` in place of `input` to take the result.

```json
{
  "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
  "flowToken": "ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0...",
  "collect": { "confirmed": true }
}
```

`confirmed` says the person agreed. Without it, `collect` fails with `CONFIRMATION_REQUIRED`, whichever key or token sends it, and no other response of a flow approved elsewhere carries the result. The question stops a stranger who starts a sign-in to their own account in someone's browser, then approves the link from their own mailbox. The [drop-in components](https://emailauthn.com/docs/integrate/components.md) ask it for you.

The result comes back once; a second `collect` fails with `FLOW_COMPLETED`. `GetFlow` never returns tokens.

`approval.approvable` is false for `FLOW_INTENT_REAUTHENTICATE`, `FLOW_INTENT_VERIFY_EMAIL`, and `FLOW_INTENT_CHANGE_EMAIL`, which complete only where they started: tell the person to open the link there or type the code. Approving one fails with `LINK_TOKEN_INVALID`.

### Resends, attempts, and expiry

|                             | Default    | Range           | Where it is set                  |
| --------------------------- | ---------- | --------------- | -------------------------------- |
| Code length                 | 6 digits   | 6 to 10         | The project's **Settings** page. |
| Wrong codes per email       | 5          | 3 to 10         | The project's **Settings** page. |
| Email lifetime              | 10 minutes | 1 to 60 minutes | The project's **Settings** page. |
| Wait between emails         | 30 seconds | Fixed           |                                  |
| Failed submissions per flow | 10         | Fixed           |                                  |
| Flow lifetime               | 30 minutes | Fixed           |                                  |

- **Resends.** Send `sendEmail` again to resend. A resend within 30 seconds of the last email fails with `RATE_LIMITED`, with a `RetryInfo` detail that gives the wait; `emailChallenge.resendTime` says when it is accepted. A resend replaces the earlier email: its link then fails with `CHALLENGE_EXPIRED`, and its code counts as a wrong code. A preset chosen for one email applies to that email only.
- **Wrong codes.** A wrong code fails with `CODE_INCORRECT` and spends one of the email's attempts and one of the flow's. `emailChallenge.remainingAttempts` counts the email's, `remainingAttempts` the flow's. The email's last wrong code fails with `CHALLENGE_FAILED`: send a new one. The flow's tenth failed submission, of any method, fails the flow with `FLOW_FAILED`: start a new flow.
- **Expiry.** An email expires at the end of its lifetime or of its flow's 30 minutes, whichever comes first, and then fails with `CHALLENGE_EXPIRED`. An expired flow fails with `FLOW_EXPIRED`.
- **One use.** A code or link works once. Sent again, it fails with `FLOW_COMPLETED` once the flow is done. While the flow still waits for a later step, a link fails with `CHALLENGE_ALREADY_VERIFIED` and a code with `FLOW_STEP_INVALID`. An unknown or mistyped link token fails with `LINK_TOKEN_INVALID`.

### Which email each intent sends

Each email has a purpose, which picks its wording. You can change each purpose's copy and translations; see [Email design](https://emailauthn.com/docs/manage/email-design.md).

| Purpose          | Sent by                                                                                                          | Shape              |
| ---------------- | ---------------------------------------------------------------------------------------------------------------- | ------------------ |
| `sign_in`        | `FLOW_INTENT_SIGN_IN` for an address a user holds.                                                               | The preset.        |
| `sign_up`        | `FLOW_INTENT_SIGN_IN` for an address no user holds.                                                              | The preset.        |
| `reauthenticate` | `FLOW_INTENT_REAUTHENTICATE`, to the user's primary address.                                                     | The preset.        |
| `verify_email`   | `FLOW_INTENT_VERIFY_EMAIL` and `FLOW_INTENT_CHANGE_EMAIL`, to the new address.                                   | The preset.        |
| `reset_password` | `FLOW_INTENT_RESET_PASSWORD`, and a sign-in switched to a reset with `forgotPassword`.                           | The preset.        |
| `confirm_link`   | A [social sign-in](https://emailauthn.com/docs/sign-in/social.md) whose address the provider did not verify.     | Code only, always. |
| `invitation`     | `CreateUser` with `sendInvitation`. See [Sign-ups](https://emailauthn.com/docs/sign-in/sign-ups.md#invitations). | Link only, always. |

Two purposes have a fixed shape whatever the preset. `confirm_link` never carries a link, because a link would connect a sign-in method from whichever browser opened it. `invitation` carries a link to your own page and no code.

`FLOW_INTENT_VERIFY_EMAIL`, `FLOW_INTENT_CHANGE_EMAIL`, and `FLOW_INTENT_RESET_PASSWORD` always send their email at once. `FLOW_INTENT_SIGN_IN` and `FLOW_INTENT_REAUTHENTICATE` send it at once only when no other method is offered.

[Security notices](https://emailauthn.com/docs/security/notices.md) are separate emails, sent when an account changes.

### Deliver the credentials yourself

With a secret key, `delivery` set to `EMAIL_DELIVERY_RETURNED` sends nothing and returns the code and link in the response, for you to deliver another way, such as by text message or your own mail system:

**Start a sign-in and have its code and link returned** `POST /emailauthn.v1.FlowService/CreateFlow`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.FlowService/CreateFlow \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "intent": "FLOW_INTENT_SIGN_IN",
    "email": "ada@example.com",
    "sendEmail": {
      "delivery": "EMAIL_DELIVERY_RETURNED"
    }
  }'
```

Go:

```go
request := emailauthnv1.CreateFlowRequest_builder{
	Intent: emailauthnv1.FlowIntent_FLOW_INTENT_SIGN_IN.Enum(),
	Email:  proto.String("ada@example.com"),
	SendEmail: emailauthnv1.SendEmailInput_builder{
		Delivery: emailauthnv1.EmailDelivery_EMAIL_DELIVERY_RETURNED.Enum(),
	}.Build(),
}.Build()
created, err := client.Flows.CreateFlow(ctx, request)
if err != nil {
	return err
}
code, link := created.GetCode(), created.GetLink()
```

TypeScript:

```typescript
import { EmailDelivery, FlowIntent } from "emailauthn";

const { flow, flowToken, code, link } = await client.flows.createFlow({
  intent: FlowIntent.SIGN_IN,
  email: "ada@example.com",
  sendEmail: { delivery: EmailDelivery.RETURNED },
});
```

Python:

```python
from emailauthn.v1.email_pb import EmailDelivery
from emailauthn.v1.flow_pb import FlowIntent, SendEmailInput
from emailauthn.v1.flow_service_pb import CreateFlowRequest

created = client.flows.create_flow(
    CreateFlowRequest(
        intent=FlowIntent.SIGN_IN,
        email="ada@example.com",
        send_email=SendEmailInput(delivery=EmailDelivery.RETURNED),
    )
)
code = created.code
link = created.link
```

Kotlin:

```kotlin
import com.emailauthn.v1.EmailDelivery
import com.emailauthn.v1.FlowIntent
import com.emailauthn.v1.createFlowRequest
import com.emailauthn.v1.sendEmailInput

val created = emailAuthn.flows.createFlow(
    createFlowRequest {
        intent = FlowIntent.FLOW_INTENT_SIGN_IN
        email = "ada@example.com"
        sendEmail = sendEmailInput { delivery = EmailDelivery.EMAIL_DELIVERY_RETURNED }
    },
).getOrThrow()
val code = created.code
val link = created.link
```

Swift:

```swift
let created = try await emailauthn.flows.createFlow(
    request: .with {
        $0.intent = .signIn
        $0.email = "ada@example.com"
        $0.sendEmail = .with { $0.delivery = .returned }
    }
).result.get()
let code = created.code
let link = created.link
```

Dart:

```dart
final created = await client.flows.createFlow(
  CreateFlowRequest(
    intent: FlowIntent.FLOW_INTENT_SIGN_IN,
    email: 'ada@example.com',
    sendEmail: SendEmailInput(
      delivery: EmailDelivery.EMAIL_DELIVERY_RETURNED,
    ),
  ),
);
final code = created.code;
final link = created.link;
```

Rust:

```rust
let created = client
    .flows
    .create_flow(
        v1::CreateFlowRequest {
            send_email: v1::SendEmailInput::default()
                .with_delivery(v1::EmailDelivery::Returned)
                .into(),
            ..Default::default()
        }
        .with_intent(v1::FlowIntent::SignIn)
        .with_email("ada@example.com"),
    )
    .await?
    .into_owned();
let code = created.code.unwrap_or_default();
let link = created.link.unwrap_or_default();
```

**Response**

```json
{
  "flow": {
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
    "intent": "FLOW_INTENT_SIGN_IN",
    "state": "FLOW_STATE_ACTIVE",
    "step": "FLOW_STEP_FIRST_FACTOR",
    "createTime": "2026-11-09T01:55:28.585907Z",
    "expireTime": "2026-11-09T02:25:28.585907Z",
    "email": "ada@example.com",
    "factors": [
      "AUTH_FACTOR_EMAIL_CODE",
      "AUTH_FACTOR_EMAIL_LINK"
    ],
    "emailChallenge": {
      "preset": "EMAIL_PRESET_CODE_AND_LINK",
      "codeLength": 6,
      "expireTime": "2026-11-09T02:05:28.585907Z",
      "remainingAttempts": 5,
      "resendTime": "2026-11-09T01:55:58.585907Z"
    },
    "requiredAal": 1,
    "remainingAttempts": 10,
    "skippable": false,
    "captchaRequired": false,
    "approvedElsewhere": false
  },
  "flowToken": "ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0...",
  "code": "687020",
  "link": "https://app.example.com/auth/callback?token=ea_lt_KCiyHX-vi0jbIy2O9-xFJqojCugZl7IcQlcJFwkRxd4"
}
```

The abuse rules still run, and the link still points at a registered redirect URI. Nothing is sent and nothing is kept in the email log. A publishable key asking for it fails with `SECRET_KEY_REQUIRED`.

### Mail scanners and click tracking

- **Mail scanners open links.** Some email security products request every URL in a message. A request for your callback page spends nothing, and neither does an exchange without the flow's token. Make the exchange from the page once it has loaded, not from the bare request for the page.
- **Do not let your provider rewrite links.** EmailAuthn turns click and open tracking off for each message it sends through SendGrid, Mailgun, and Postmark. With Resend and Amazon SES, tracking is a setting on your domain or configuration set; leave click tracking off there. A rewritten link is a broken one.

### Forward the end user

When your backend calls `CreateFlow`, `AdvanceFlow`, or `VerifyEmailLink`, the connection EmailAuthn sees is your server's. Send the person's own address and agent in `endUserIpAddress` and `endUserAgent`. They feed the per-IP rate limits and are recorded on the session and in the security log, where you and the user can later tell one device from another, and they are what a link approval shows.

If you leave both out, a secret-key call records no address or agent, and the per-IP limits do not count it, so they cannot slow down an attacker who signs in through your server. A publishable-key call ignores both fields and records the connection's own.

### The hosted sign-in page

The hosted sign-in page, which a project serves as an [OpenID Connect](https://emailauthn.com/docs/integrate/openid-connect.md) provider, sends its links to a page of the instance itself, `{public URL}/auth/verify?token=…`. It needs no redirect URI, and `sendEmail.redirectUri` does not apply to it.

When one of its links is approved from another browser, the page asks the same question before it goes on:

## Passwords

Passwords are off in a new project. Turned on, a user signs in with their address and a password, and resets a forgotten one through their mailbox. EmailAuthn checks each new password against length and common-password rules, can check it against known breaches, slows down repeated wrong guesses, and accepts password hashes exported from another system.

A password never creates a user: someone signing up proves their address with an emailed code or link first, so nobody can claim an address they do not control.

### Turn passwords on

Turn on `passwordEnabled` in the [sign-in policy](https://emailauthn.com/docs/sign-in/policy.md), on the project's **Sign-in methods** page or through `UpdateSignInPolicy`. Three more settings shape them:

| Field                 | Default                   | Meaning                                                                                                                |
| --------------------- | ------------------------- | ---------------------------------------------------------------------------------------------------------------------- |
| `passwordMinLength`   | `15`                      | 8 to 64 characters. A user with an authenticator app or a passkey needs only 8.                                        |
| `passwordBreachCheck` | `false`                   | Refuse passwords found in known breaches. See [the breach check](#the-breach-check).                                   |
| `passwordAtSignUp`    | `PASSWORD_AT_SIGN_UP_OFF` | Ask a new user for a password after they prove their address. See [Sign-up with a password](#sign-up-with-a-password). |

With passwords on, a sign-in flow lists `AUTH_FACTOR_PASSWORD` in its `factors`, and `CreateFlow` with an address no longer sends the email at once: the flow waits at `FLOW_STEP_FIRST_FACTOR` for the user to type a password or ask for the email. The list depends on the policy alone, never on whether this user has a password.

`SetUserPassword` works while passwords are off, so you can import passwords before you turn them on.

### Sign in with a password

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

The password proves the first factor. If the user holds a second factor that counts, the flow moves on to it; see [Multi-factor authentication](https://emailauthn.com/docs/sign-in/mfa.md).

### The rules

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

### The breach check

With `passwordBreachCheck` on, EmailAuthn checks passwords against the Have I Been Pwned range API:

- **Every new password**, at sign-up, a reset, a required change, `SetUserPassword`, and `ChangePassword`. A breached one fails with `PASSWORD_BREACHED`.
- **A stored password at sign-in**, when its last check is 30 days old or it was never checked. A breached one lets the sign-in proceed only as far as choosing a new password; see [Required changes](#required-changes).

Only the first 5 hexadecimal characters of the SHA-1 hash of the normalized password leave the instance, sent to `https://api.pwnedpasswords.com/range/{prefix}` with response padding on. The password and its full hash never leave. The call waits at most 3 seconds and refuses private addresses. If it fails for any reason, the password is accepted, the instance logs a warning, and the password is checked again at its next use.

It is off by default because it is the one call to a third party that passwords make. Leave it off on an instance with no internet access.

### Sign-up with a password

A new user always proves their address first, with an emailed code or link or a social account. `passwordAtSignUp` decides what follows, for them and for an existing user whose password [the first proof of their address removed](https://emailauthn.com/docs/concepts/users.md#until-the-address-is-proven):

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

A password that breaks a rule fails without spending an attempt; ask again. [Sign-ups](https://emailauthn.com/docs/sign-in/sign-ups.md) covers who may create an account.

### Resets

A user who forgot their password resets it through their mailbox. It needs passwords on; otherwise the flow fails with `FACTOR_NOT_ENABLED`.

- **From a sign-in.** At `FLOW_STEP_FIRST_FACTOR`, send `forgotPassword`. The flow becomes `FLOW_INTENT_RESET_PASSWORD` in place, keeping its token, and emails the address a `reset_password` email. An address no user holds gets no email and an answer that looks the same.
- **On its own.** `CreateFlow` with `FLOW_INTENT_RESET_PASSWORD` and the `email` sends the email at once. For an address no user holds, a publishable key gets a flow that sends nothing, and a secret key gets `NOT_FOUND`.

After the code or link, the flow asks for the user's second factor if they hold one, whatever the MFA mode, and only then waits at `FLOW_STEP_NEW_PASSWORD` with `passwordChangeReason` `PASSWORD_CHANGE_REASON_RESET`. The mailbox alone never sets a new password for a user who protected their account with a second factor, unless the account has never proven an address: then the code or link first [removes what was registered before it](https://emailauthn.com/docs/concepts/users.md#until-the-address-is-proven), that factor included.

The new password revokes every session the user has and cancels the flows they left open, then the reset completes with a new session for this browser. It clears the [throttle](#wrong-guesses), and sends the user a password-changed [security notice](https://emailauthn.com/docs/security/notices.md).

### Required changes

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

### Import hashes

Bring users from another system without asking them to choose new passwords. Import an address as verified when your old system verified it: a user whose address is unproven keeps the imported password only until their first emailed code or link, which [removes it](https://emailauthn.com/docs/concepts/users.md#until-the-address-is-proven). Send each hash as `passwordHash`:

- **One user at a time**, with `SetUserPassword` and a secret key.
- **In bulk**, with `UserService.ImportUsers` and a secret key, or `ImportProjectUsers` in the [management API](https://emailauthn.com/docs/manage/management-api.md): up to 500 users a call, each with its addresses and `passwordHash`. See [Sign-ups](https://emailauthn.com/docs/sign-in/sign-ups.md#imports).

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

### Wrong guesses

#### The throttle

EmailAuthn counts consecutive wrong passwords for each address typed, whether or not a user holds it, so a lock never reveals which addresses have accounts.

- The first 5 wrong passwords cost nothing more than a flow attempt.
- Each one after that locks password sign-in for that address: 30 seconds after the 6th, then twice as long after each, up to 15 minutes.
- At 100 in a row, the lock holds until it is cleared.

A locked attempt fails with `TOO_MANY_ATTEMPTS` and checks nothing. Its `RetryInfo` detail says when the lock ends; at 100 there is none, and the message says to use another way. The lock is password sign-in for that address only: email codes and links, passkeys, and social sign-in still work. A right password clears the count. Each failure that sets a lock writes `sign_in.locked` to the [security log](https://emailauthn.com/docs/security/security-log.md). Wrong passwords sent at once, from many flows, lock the address as they would one after another.

What clears a lock at 100:

- a sign-in with an emailed code or link to that address,
- a password reset or a new password set for the user, which clears every address of theirs,
- a credential reset of the password through the management API's `ResetProjectUserCredentials`.

#### The per-IP limit

Failed proofs of every method from one IP address, an IPv6 address by its /64, are also counted per clock hour: wrong email codes, passwords, authenticator and recovery codes, and refused passkeys. At the project's `failedSignInsPerIpPerHour` abuse rule, 100 by default and off at 0, every code, password, or passkey sent from that address fails with `RATE_LIMITED` until the next hour, with a `RetryInfo` detail. Change it on the project's **Abuse rules** page; see [Abuse protection](https://emailauthn.com/docs/security/abuse-protection.md).

#### Forward the user's address

A backend that signs users in with a secret key must send each user's address as `endUserIpAddress` (and their agent as `endUserAgent`) on `CreateFlow` and `AdvanceFlow`. Without it, the call carries no address: the per-IP limit counts nothing for it, and an attacker guessing through your sign-in form meets only the per-address throttle.

### PasswordService

[PasswordService](https://emailauthn.com/docs/reference/password-service.md) manages passwords outside a flow. A publishable key reaches none of it.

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

For `ChangePassword`, the user either sends `currentPassword` or has signed in within the [reauthentication window](https://emailauthn.com/docs/sign-in/policy.md#the-reauthentication-window). With `currentPassword`, the throttle and the per-IP limit apply: a wrong one fails with `PASSWORD_INCORRECT`, and a user with no password set gets `PASSWORD_NOT_SET`, each no sooner than one second after the call, as at sign-in. Without it, an old sign-in fails with `REAUTHENTICATION_REQUIRED`. `revokeOtherSessions` signs the user out everywhere else; we recommend it.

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

Every change writes a security event (`password.set`, `password.changed`, `password.reset`, `password.removed`, `password.change_required`), and a change or removal of an existing password sends the user a [security notice](https://emailauthn.com/docs/security/notices.md). Changing or removing a password also cancels the user's open flows, but for those of the session that made the change.

### Errors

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

## Passkeys

A passkey is a key pair the user's device or password manager keeps, unlocked with a fingerprint, a face, or the device PIN. It cannot be phished: the browser offers it only on the site it was made for. EmailAuthn signs users in with a passkey as a first factor, counts one as a second factor, and offers to add one after a sign-in.

Passkeys are off in a new project. They work in browsers. EmailAuthn checks each ceremony against the origins you allow, so the page that runs it must be the hosted sign-in page or one of the project's allowed origins.

### Turn passkeys on

Turn on `passkeyEnabled` in the [sign-in policy](https://emailauthn.com/docs/sign-in/policy.md), on the project's **Sign-in methods** page or through `UpdateSignInPolicy`. Before you do, check the relying party ID, since it is hard to change once users have passkeys.

| Field                     | Default                                       | Meaning                                                                         |
| ------------------------- | --------------------------------------------- | ------------------------------------------------------------------------------- |
| `passkeyEnabled`          | `false`                                       | Sign in with a passkey, and add one.                                            |
| `passkeyRpId`             | The registrable domain of the instance's host | The domain passkeys are bound to.                                               |
| `passkeySatisfiesMfa`     | `true`                                        | A passkey that verified the user passes multi-factor authentication on its own. |
| `passkeyEnrollmentPrompt` | `true`                                        | Offer a passkey after a sign-in to users who have none.                         |
| `mfaPasskey`              | `true`                                        | A passkey counts as a second factor.                                            |

### The relying party ID

Every passkey is bound to one domain, its relying party ID. A browser offers it on that domain and its subdomains, and nowhere else unless the domain vouches for another site.

A new project's ID is the registrable domain of the instance's host: an instance at `auth.example.com` gives `example.com`, so passkeys work on `example.com`, `app.example.com`, and `auth.example.com` alike. On `localhost` or an IP address it is the host itself.

You may set another, within limits. `passkeyRpId` must be the instance's host or an allowed origin's host, or a domain they belong to that is not a public suffix: for `app.example.com`, `example.com` is allowed, and `com` is not. Any other value fails with `PASSKEY_RP_ID_INVALID`.

A passkey made under one ID never works under another. While any passkey is registered under the current ID, changing it fails with `PASSKEY_RP_ID_IN_USE`: remove those passkeys first, or keep the ID.

### Where passkeys work

A ceremony may run on the instance's own origin, where the hosted sign-in page lives, or on any of the project's allowed origins, set under **Allowed origins** on the project's **API keys** page. The browser reports where the ceremony ran, and anywhere else fails with `PASSKEY_ORIGIN_NOT_ALLOWED`.

The **Sign-in methods** page lists each of those origins and whether it is on the relying party ID's own site. The policy's `passkeyOrigins` field says the same, each with `sameSite`.

#### Related origins

An origin on another site, such as `https://example.co.uk` with a relying party ID of `example.com`, needs the relying party ID's domain to vouch for it. The browser fetches `https://{relying party ID}/.well-known/webauthn` and looks for the origin there.

`GetPasskeyRelatedOrigins` in the [management API](https://emailauthn.com/docs/manage/management-api.md) returns the file to serve: every allowed origin not on the relying party ID's site.

```json
{
  "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/signInPolicy"
}
```

```json
{
  "content": "{\"origins\":[\"https://example.co.uk\"]}"
}
```

Serve `content` as `application/json` at `https://{relying party ID}/.well-known/webauthn`. The **Sign-in methods** page shows the same file when you need it.

When the relying party ID is the instance's own host, the instance serves the file itself, for every project that uses that host as its ID and has passkeys on. With the default ID, the registrable domain, the file belongs on that domain's own site, so you serve it there.

Browsers read the file's origins only as far as the fifth registrable domain name: `example.com` and `example.co.uk` count once, as `example`. An origin past the fifth is ignored, and a passkey fails there. The **Sign-in methods** page marks it, and so does `pastLabelLimit` in the policy's `passkeyOrigins`; on the instance's own host, the count runs across every project that uses it.

### Sign in with a passkey

With passkeys on, a sign-in flow lists `AUTH_FACTOR_PASSKEY` in `factors` and carries `passkeyRequestOptions`, ready for the browser:

1. Parse `passkeyRequestOptions` with `PublicKeyCredential.parseRequestOptionsFromJSON()` and pass it to `navigator.credentials.get()`.
2. Send the credential, as `JSON.stringify(credential.toJSON())`, as `passkeyAssertion`.

```json
{
  "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
  "flowToken": "ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0...",
  "input": {
    "passkeyAssertion": "{\"id\":\"x3J2bQ8yR0mW1pKcT5vH9A\",\"rawId\":\"x3J2bQ8yR0mW1pKcT5vH9A\",\"type\":\"public-key\",\"response\":{\"clientDataJSON\":\"eyJ0eXBlIjoid2ViYXV0aG4uZ2V0Ii...\",\"authenticatorData\":\"SZYN5YgOjGh0NBcPZHZgW4_krrmihjLHmVzzuoMdl2MdAAAAAA\",\"signature\":\"MEUCIQDX...\",\"userHandle\":\"AaG-BIEVdOS6e8yAedsubg\"}}"
  }
}
```

A passkey can sign in at two steps:

- **Before an address**, at `FLOW_STEP_IDENTIFY`. Passkeys are discoverable, so the user need not type anything: the passkey says who they are. Create the flow with no `email`, start `navigator.credentials.get()` with `mediation: "conditional"`, and mark the address field `autocomplete="username webauthn"`. The browser then offers the user's passkeys in the field's autofill, beside typing an address.
- **After an address**, at `FLOW_STEP_FIRST_FACTOR`, as one choice beside the emailed code and the password.

A passkey that is not registered in this project, or not the identified user's, fails with `PASSKEY_INVALID` and spends one of the flow's attempts, like a wrong code.

A `FLOW_INTENT_REAUTHENTICATE` flow offers a passkey when the user has one.

#### Assurance

A passkey proves possession. When the device also verified the user, with a biometric or the device PIN, it proves two factors at once. With `passkeySatisfiesMfa` on, such a sign-in reaches assurance level 2 and asks no second factor. With it off, or when the device did not verify the user, it reaches level 1, and a user with an authenticator app is asked for a code.

The session's `amr` says what happened: `hwk` for a passkey bound to one device, `swk` for one a password manager syncs, and `user` when the device verified the user.

#### As a second factor

With multi-factor authentication on and `mfaPasskey` on, a passkey also counts as a second factor, after an emailed code or a password. A sign-in that began with a passkey is never asked for a passkey again. See [Multi-factor authentication](https://emailauthn.com/docs/sign-in/mfa.md).

### Offer a passkey after sign-in

A user who signed in another way can be offered a passkey before the flow completes. Pass `offerEnrollment` on `CreateFlow`:

```json
{
  "intent": "FLOW_INTENT_SIGN_IN",
  "email": "ada@example.com",
  "offerEnrollment": true
}
```

The flow stops at `FLOW_STEP_ENROLL` with `skippable` true when all of these hold: passkeys are on, `passkeyEnrollmentPrompt` is on, the flow is a sign-in or a password reset, the user has no passkey, and they have not declined before. Otherwise it completes as usual.

At the offer, send `beginPasskeyRegistration`. The flow then carries `passkeyCreationOptions`: parse them with `PublicKeyCredential.parseCreationOptionsFromJSON()`, pass them to `navigator.credentials.create()`, and send the credential as `passkeyRegistration.credential`. The flow completes with the new passkey.

`skip` declines. A declined offer is remembered for that user and never shown again. Ask only where a user can act on it, such as the browser they use every day; leave `offerEnrollment` off on a shared or borrowed computer.

When multi-factor authentication is required and the user has no second factor, the same step is not an offer: `skippable` is false, and a passkey is one of the factors in `enrollment.factors` when passkeys and `mfaPasskey` are on.

### PasskeyService

[PasskeyService](https://emailauthn.com/docs/reference/passkey-service.md) manages a user's passkeys outside a flow, from your account settings page. Each method takes the secret key, or the user's own access token. A publishable key reaches none of it.

#### Add a passkey

Registration takes two calls with the browser in between:

1. `BeginPasskeyRegistration` returns `creationOptions` and a `registration` name. The registration lasts 5 minutes.
2. Pass the options to `navigator.credentials.create()` in the browser.
3. `FinishPasskeyRegistration` with the `registration`, the browser's `credential` as JSON, and an optional `displayName`.

**Begin a passkey registration** `POST /emailauthn.v1.PasskeyService/BeginPasskeyRegistration`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.PasskeyService/BeginPasskeyRegistration \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "parent": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
  }'
```

Go:

```go
request := emailauthnv1.BeginPasskeyRegistrationRequest_builder{
	Parent: proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"),
}.Build()
begun, err := client.Passkeys.BeginPasskeyRegistration(ctx, request)
if err != nil {
	return err
}
registration, creationOptions := begun.GetRegistration(), begun.GetCreationOptions()
```

TypeScript:

```typescript
const { registration, creationOptions } = await client.passkeys.beginPasskeyRegistration({
  parent: "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
});
```

Python:

```python
from emailauthn.v1.passkey_service_pb import BeginPasskeyRegistrationRequest

begun = client.passkeys.begin_passkey_registration(
    BeginPasskeyRegistrationRequest(
        parent="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
    )
)
registration, creation_options = begun.registration, begun.creation_options
```

Kotlin:

```kotlin
import com.emailauthn.v1.beginPasskeyRegistrationRequest

val begun = emailAuthn.passkeys.beginPasskeyRegistration(
    beginPasskeyRegistrationRequest { parent = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e" },
).getOrThrow()
val registration = begun.registration
val creationOptions = begun.creationOptions
```

Swift:

```swift
let begun = try await emailauthn.passkeys.beginPasskeyRegistration(
    request: .with {
        $0.parent = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
    }
).result.get()
let registration = begun.registration
let creationOptions = begun.creationOptions
```

Dart:

```dart
final begun = await client.passkeys.beginPasskeyRegistration(
  BeginPasskeyRegistrationRequest(
    parent: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e',
  ),
);
final registration = begun.registration;
final creationOptions = begun.creationOptions;
```

Rust:

```rust
let begun = client
    .passkeys
    .begin_passkey_registration(
        v1::BeginPasskeyRegistrationRequest::default()
            .with_parent("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"),
    )
    .await?
    .into_owned();
let registration = begun.registration.unwrap_or_default();
let creation_options = begun.creation_options.unwrap_or_default();
```

**Response**

```json
{
  "registration": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeyRegistrations/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c20",
  "creationOptions": "{\"rp\":{\"id\":\"app.example.com\",\"name\":\"Example\"},\"user\":{\"id\":\"AaG-BIEVdOS6p8yAec22bg\",\"name\":\"ada@example.com\",\"displayName\":\"ada@example.com\"},\"challenge\":\"q2Vh1mZb8wX3...\",\"pubKeyCredParams\":[{\"type\":\"public-key\",\"alg\":-7},{\"type\":\"public-key\",\"alg\":-8},{\"type\":\"public-key\",\"alg\":-257}],\"authenticatorSelection\":{\"residentKey\":\"required\",\"userVerification\":\"preferred\"}}"
}
```

**Finish a passkey registration** `POST /emailauthn.v1.PasskeyService/FinishPasskeyRegistration`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.PasskeyService/FinishPasskeyRegistration \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "registration": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeyRegistrations/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c20",
    "credential": "{\"id\":\"x3J2bQ8yR0mW1pKcT5vH9A\",\"rawId\":\"x3J2bQ8yR0mW1pKcT5vH9A\",\"type\":\"public-key\",\"response\":{\"clientDataJSON\":\"eyJ0eXBlIjoid2ViYXV0aG4uY3JlYXRlIi...\",\"attestationObject\":\"o2NmbXRkbm9uZWdhdHRTdG10oGhhdXRoRGF0YV...\"}}"
  }'
```

Go:

```go
request := emailauthnv1.FinishPasskeyRegistrationRequest_builder{
	Registration: proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeyRegistrations/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c20"),
	Credential:   proto.String(credentialJSON),
}.Build()
finished, err := client.Passkeys.FinishPasskeyRegistration(ctx, request)
if err != nil {
	return err
}
passkey := finished.GetPasskey()
```

TypeScript:

```typescript
const { passkey } = await client.passkeys.finishPasskeyRegistration({
  registration:
    "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeyRegistrations/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c20",
  credential: credentialJson,
});
console.log(passkey?.displayName);
```

Python:

```python
from emailauthn.v1.passkey_service_pb import FinishPasskeyRegistrationRequest

finished = client.passkeys.finish_passkey_registration(
    FinishPasskeyRegistrationRequest(
        registration="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeyRegistrations/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c20",
        credential=credential_json,
    )
)
print(finished.passkey.display_name)
```

Kotlin:

```kotlin
import com.emailauthn.v1.finishPasskeyRegistrationRequest

val finished = emailAuthn.passkeys.finishPasskeyRegistration(
    finishPasskeyRegistrationRequest {
        registration = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeyRegistrations/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c20"
        credential = credentialJson
    },
).getOrThrow()
println(finished.passkey.displayName)
```

Swift:

```swift
let passkey = try await emailauthn.passkeys.finishPasskeyRegistration(
    request: .with {
        $0.registration = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeyRegistrations/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c20"
        $0.credential = credentialJSON
    }
).result.get().passkey
print(passkey.displayName)
```

Dart:

```dart
final finished = await client.passkeys.finishPasskeyRegistration(
  FinishPasskeyRegistrationRequest(
    registration: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeyRegistrations/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c20',
    credential: credentialJson,
  ),
);
print(finished.passkey.displayName);
```

Rust:

```rust
let finished = client
    .passkeys
    .finish_passkey_registration(
        v1::FinishPasskeyRegistrationRequest::default()
            .with_registration("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeyRegistrations/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c20")
            .with_credential(credential_json),
    )
    .await?
    .into_owned();
let passkey = finished.passkey;
```

The user's own token needs a recent sign-in, within the [reauthentication window](https://emailauthn.com/docs/sign-in/policy.md#the-reauthentication-window); otherwise `BeginPasskeyRegistration` fails with `REAUTHENTICATION_REQUIRED`. A passkey already registered to anyone in the project fails with `PASSKEY_ALREADY_REGISTERED`. A user holds at most 20 passkeys; a 21st fails with `LIMIT_REACHED`. A `registration` that expired or was already finished fails with `NOT_FOUND`: begin again.

When the new passkey is the user's first second factor that counts, the response carries ten `recoveryCodes`. Show them once; they are not shown again. See [Multi-factor authentication](https://emailauthn.com/docs/sign-in/mfa.md#recovery-codes).

#### List, rename, and remove

`ListPasskeys` returns each passkey with its `displayName`, when it was made and last used, and whether it syncs (`backupEligible`). `UpdatePasskey` changes the `displayName`, the only field it writes.

**List a user's passkeys** `POST /emailauthn.v1.PasskeyService/ListPasskeys`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.PasskeyService/ListPasskeys \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "parent": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
  }'
```

Go:

```go
request := emailauthnv1.ListPasskeysRequest_builder{
	Parent: proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"),
}.Build()
response, err := client.Passkeys.ListPasskeys(ctx, request)
if err != nil {
	return err
}
passkeys := response.GetPasskeys()
```

TypeScript:

```typescript
const { passkeys } = await client.passkeys.listPasskeys({
  parent: "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
});
for (const passkey of passkeys) {
  console.log(passkey.name, passkey.displayName);
}
```

Python:

```python
from emailauthn.v1.passkey_service_pb import ListPasskeysRequest

response = client.passkeys.list_passkeys(
    ListPasskeysRequest(
        parent="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
    )
)
for passkey in response.passkeys:
    print(passkey.name, passkey.display_name)
```

Kotlin:

```kotlin
import com.emailauthn.v1.listPasskeysRequest

val response = emailAuthn.passkeys.listPasskeys(
    listPasskeysRequest { parent = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e" },
).getOrThrow()
response.passkeysList.forEach { println("${it.name} ${it.displayName}") }
```

Swift:

```swift
let response = try await emailauthn.passkeys.listPasskeys(
    request: .with {
        $0.parent = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
    }
).result.get()
for passkey in response.passkeys {
    print(passkey.name, passkey.displayName)
}
```

Dart:

```dart
final response = await client.passkeys.listPasskeys(
  ListPasskeysRequest(
    parent: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e',
  ),
);
for (final passkey in response.passkeys) {
  print('${passkey.name} ${passkey.displayName}');
}
```

Rust:

```rust
let response = client
    .passkeys
    .list_passkeys(
        v1::ListPasskeysRequest::default()
            .with_parent("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"),
    )
    .await?
    .into_owned();
let passkeys = response.passkeys;
```

`DeletePasskey` removes one. The user's own token needs a recent sign-in. Removing a user's last way in fails with `LAST_SIGN_IN_METHOD`: while email sign-in is off, a user needs a password (with passwords on) or a linked account at an enabled social provider before their last passkey goes. `force` skips that check, with a secret key only. Removing the last passkey of a user with no authenticator app also removes their recovery codes.

**Remove a passkey** `POST /emailauthn.v1.PasskeyService/DeletePasskey`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.PasskeyService/DeletePasskey \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeys/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c1d"
  }'
```

Go:

```go
request := emailauthnv1.DeletePasskeyRequest_builder{
	Name: proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeys/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c1d"),
}.Build()
if _, err := client.Passkeys.DeletePasskey(ctx, request); err != nil {
	return err
}
```

TypeScript:

```typescript
await client.passkeys.deletePasskey({
  name: "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeys/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c1d",
});
```

Python:

```python
from emailauthn.v1.passkey_service_pb import DeletePasskeyRequest

client.passkeys.delete_passkey(
    DeletePasskeyRequest(
        name="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeys/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c1d"
    )
)
```

Kotlin:

```kotlin
import com.emailauthn.v1.deletePasskeyRequest

emailAuthn.passkeys.deletePasskey(
    deletePasskeyRequest { name = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeys/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c1d" },
).getOrThrow()
```

Swift:

```swift
_ = try await emailauthn.passkeys.deletePasskey(
    request: .with {
        $0.name = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeys/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c1d"
    }
).result.get()
```

Dart:

```dart
await client.passkeys.deletePasskey(
  DeletePasskeyRequest(
    name: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeys/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c1d',
  ),
);
```

Rust:

```rust
client
    .passkeys
    .delete_passkey(
        v1::DeletePasskeyRequest::default()
            .with_name("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeys/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c1d"),
    )
    .await?;
```

Each registration and removal writes `passkey.registered` or `passkey.removed` to the [security log](https://emailauthn.com/docs/security/security-log.md) and sends the user a [security notice](https://emailauthn.com/docs/security/notices.md).

### Cloned authenticators

A passkey bound to one device counts its uses. If a sign-in presents a count no higher than the last one seen, a count that drops to 0 included, the device may have been copied: the sign-in fails with `PASSKEY_INVALID`, and `passkey.sign_count_regressed` goes to the security log. Synced passkeys do not keep a reliable count, so for them it is only logged by the instance.

### Errors

| Reason                         | Cause                                                                                                       |
| ------------------------------ | ----------------------------------------------------------------------------------------------------------- |
| `PASSKEY_INVALID`              | The passkey is not registered here or not this user's, its signature failed, or its counter went backwards. |
| `PASSKEY_ORIGIN_NOT_ALLOWED`   | The ceremony ran on an origin that is not the instance's or an allowed origin.                              |
| `PASSKEY_REGISTRATION_INVALID` | The new credential failed to verify, or, in a flow, no registration was open.                               |
| `PASSKEY_ALREADY_REGISTERED`   | The credential is already registered in this project.                                                       |
| `LIMIT_REACHED`                | The user already has 20 passkeys.                                                                           |
| `FACTOR_NOT_ENABLED`           | Passkeys are off in the project's policy.                                                                   |
| `LAST_SIGN_IN_METHOD`          | Removing the passkey would leave the user no way in.                                                        |
| `PASSKEY_RP_ID_INVALID`        | The relying party ID is not a domain the instance or an allowed origin can use.                             |
| `PASSKEY_RP_ID_IN_USE`         | Passkeys are registered under the current relying party ID.                                                 |

## Social sign-in

Social sign-in lets a user sign in with an account they already have at Google, Apple, GitHub, Microsoft, GitLab, Discord, or any OpenID Connect provider. You register an app at the provider, enter its credentials in EmailAuthn, and a sign-in page shows a button for it. EmailAuthn runs the OAuth round trip, checks what the provider sent back, and finds or creates the user by their address.

Every provider is your own app at that provider, under your name and on your terms. EmailAuthn holds its client secret encrypted, and nothing passes through a third party.

### Add a provider

Each provider has its own page with the console steps:

- [Google](https://emailauthn.com/docs/sign-in/social/google.md):&#x20;
- [Apple](https://emailauthn.com/docs/sign-in/social/apple.md):&#x20;
- [GitHub](https://emailauthn.com/docs/sign-in/social/github.md):&#x20;
- [Microsoft](https://emailauthn.com/docs/sign-in/social/microsoft.md):&#x20;
- [GitLab](https://emailauthn.com/docs/sign-in/social/gitlab.md):&#x20;
- [Discord](https://emailauthn.com/docs/sign-in/social/discord.md):&#x20;
- [Any OpenID Connect provider](https://emailauthn.com/docs/sign-in/social/oidc.md):&#x20;

The steps are the same for each:

1. On the project's **Social providers** page, choose **Add provider**, pick the **Provider**, and give it an **ID**, such as `google`. The ID becomes part of its callback URL, so it cannot change later.

2. Copy the **Callback URL** the dialog shows as soon as the ID is filled in. It is `{public URL}/api/projects/{project}/social/{id}/callback`.

3. At the provider, create an app and register that callback URL as its redirect URI.

4. Paste the app's client ID and client secret into the dialog, with any settings the kind needs, and choose **Add provider**.

5. Choose **Test** on the provider's row. It signs you in at the provider and shows what came back, without linking or creating anyone. The result is kept for 5 minutes.

6. Turn the provider's switch on in the list. The dashboard adds a provider turned off, so you can test it before its button appears, unless you turned on **Show its button as soon as it is added**.

The test is the quickest way to find a wrong secret, a callback URL the provider does not know, or an address the provider does not send.

#### From the management API

`SocialProviderService.CreateSocialProvider` in the [management API](https://emailauthn.com/docs/manage/management-api.md) does the same, with the token of a project admin or owner:

```bash
curl https://auth.example.com/api/emailauthn.admin.v1.SocialProviderService/CreateSocialProvider \
  -H "Authorization: Bearer $EMAILAUTHN_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "parent": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859",
    "socialProvider": {
      "id": "google",
      "kind": "SOCIAL_PROVIDER_KIND_GOOGLE",
      "clientId": "1234567890-abc123def456.apps.googleusercontent.com",
      "clientSecret": "GOCSPX-your-client-secret"
    }
  }'
```

`EMAILAUTHN_TOKEN` holds a personal access token (`ea_pat_…`) or the bootstrap token (`ea_bt_…`). The response includes `callbackUri`, the value to register at the provider. The callback URL depends only on the project and the ID, so you can register it at the provider before you create the provider here. `clientId` and `clientSecret` are required on create, and EmailAuthn checks the settings when you save: an Apple key must parse, and an OpenID Connect or GitLab issuer must answer discovery.

| Field                                  | Meaning                                                                                                                       |
| -------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------- |
| `id`                                   | 1 to 32 lowercase letters, digits, and hyphens, starting with a letter and ending with a letter or digit. Fixed once created. |
| `kind`                                 | `SOCIAL_PROVIDER_KIND_GOOGLE`, `_APPLE`, `_GITHUB`, `_MICROSOFT`, `_GITLAB`, `_DISCORD`, or `_OIDC`. Fixed once created.      |
| `displayName`                          | The button's label, up to 64 characters. Defaults to the provider's name, or to the ID for an OpenID Connect provider.        |
| `clientId`                             | The app's client ID. For Apple, the Services ID.                                                                              |
| `clientSecret`                         | The app's client secret. For Apple, the private key. Write-only: reads return `clientSecretSet` instead.                      |
| `enabled`                              | Whether sign-in pages show it. On by default through the API; the dashboard adds a provider turned off.                       |
| `allowSignUp`                          | Whether it may create users. On by default. See [below](#allow-sign-up).                                                      |
| `apple`, `microsoft`, `gitlab`, `oidc` | The settings of that kind, on its own page.                                                                                   |

A project may hold several providers of one kind, each with its own ID, such as two Microsoft tenants. `UpdateSocialProvider` changes any field but `id` and `kind`, with an `updateMask` among `displayName`, `enabled`, `allowSignUp`, `clientId`, `clientSecret`, `apple`, `microsoft`, `gitlab`, and `oidc`.

### The round trip

With a provider enabled, a sign-in flow lists `AUTH_FACTOR_SOCIAL` in `factors`, and `GetProjectConfig` lists the provider in `socialProviders` with its ID, kind, and label.

1. **Start.** When the user picks the provider, at `FLOW_STEP_IDENTIFY` or `FLOW_STEP_FIRST_FACTOR`, send `startSocial` with the provider's ID and a `returnUri`:

   ```json
   {
     "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
     "flowToken": "ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0...",
     "input": {
       "startSocial": {
         "provider": "google",
         "returnUri": "https://app.example.com/auth/callback"
       }
     }
   }
   ```

   The response carries `authorizationUri`. Send the browser there. Keep the flow's name and token where the return page can find them, such as session storage or your server's session.

2. **At the provider.** The user signs in and agrees. The provider sends the browser to EmailAuthn's callback URL, which exchanges the code, checks the answer, and stores it on the flow.

3. **Back to you.** EmailAuthn redirects the browser to your `returnUri` with a `flow_result` query parameter:

   ```text
   https://app.example.com/auth/callback?flow_result=Xq3kV9…
   ```

4. **Finish.** Send that value as `socialResult` to the same flow:

   ```json
   {
     "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
     "flowToken": "ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0...",
     "input": {
       "socialResult": "Xq3kV9…"
     }
   }
   ```

   The flow goes on like any first factor: a second factor if the user has one, then the result with the user, a session, and its tokens.

`returnUri` must be one of the project's redirect URIs, listed under **Redirect URIs** on the project's **API keys** page, the same list magic links use. It is required, and an unregistered one fails with `REDIRECT_URI_NOT_ALLOWED`. The callback URL is EmailAuthn's own and never changes with your pages.

The `flow_result` only works with the flow that started the round trip, only once, and only while no other first factor has passed: a password, an emailed code or link, or a passkey that passes first ends the round trip, and a `socialResult` after it fails with `FLOW_STEP_INVALID`. A callback whose state is missing, used, or expired shows a plain error page, because nothing safe is left to redirect to.

The hosted sign-in page runs the same round trip with its own return page; you only register the callback URL.

### How a social account finds its user

The provider sends back a stable account ID and an address, with whether it verified the address. EmailAuthn resolves them in this order:

1. **A linked account.** The account was linked to a user before: that user signs in.
2. **No address.** The provider sent none: `SOCIAL_EMAIL_MISSING`. Check the scopes and the account's settings at the provider.
3. **A known address the provider verified.** A user holds the address, verified, and `autoLinkSocial` is on: the account links to them and they sign in.
4. **A new address the provider verified.** No user holds it: EmailAuthn creates one, if sign-ups allow it, and links the account.
5. **Anything else.** The provider did not verify the address, or `autoLinkSocial` is off: the flow moves to `FLOW_STEP_CONFIRM_EMAIL` and emails the address a code. Once the user types it, the account links to the user who holds the address, or a new user is created.

At `FLOW_STEP_CONFIRM_EMAIL`, `pendingSocialProvider` names the provider waiting, and the input is `emailCode`, as for any emailed code. The email is the `confirm_link` purpose and carries a code, never a link, so an account cannot be linked from whichever browser opens the mail. When the link is refused after the code, for example with `SOCIAL_IDENTITY_IN_USE`, the flow offers nothing more and the user starts again.

Each provider's page says what it vouches for. Apple, Google, GitLab, and Discord report whether the address is verified, and GitHub sends the account's primary address with its verified flag. Microsoft personal accounts are verified, and work and school accounts only when their domain is verified; the [Microsoft page](https://emailauthn.com/docs/sign-in/social/microsoft.md) explains.

A social sign-in proves one factor. Its `amr` includes `fed`, and the session starts at assurance level 1; a user with a second factor that counts is asked for it next.

#### Allow sign-up

A new user from a social account needs both the project's `signUpsEnabled` and the provider's `allowSignUp`. With either off, an unknown account fails with `SIGN_UPS_DISABLED` after the round trip, and a known one still signs in and links. A sign-up whose address the provider verified passes the project's email domain rules and hourly limits, but no CAPTCHA, since no email is sent. See [Sign-ups](https://emailauthn.com/docs/sign-in/sign-ups.md).

### Link an account

A signed-in user can link a provider from their account settings with a `FLOW_INTENT_LINK_IDENTITY` flow. Create it with the user's own access token after a recent sign-in, or with a secret key and `user`. Then run the [round trip](#the-round-trip) from `FLOW_STEP_FIRST_FACTOR`. The flow completes with the account linked and no new session.

- An account already linked to another user fails with `SOCIAL_IDENTITY_IN_USE`.
- A user links at most one account per provider; a second also fails with `SOCIAL_IDENTITY_IN_USE`. Unlink the first.
- When the provider verified an address no user has, and the project allows [several addresses per user](https://emailauthn.com/docs/concepts/users.md#one-address-or-several), it is added to the user as a non-primary address. With one address per user, the account is linked and the address is not added.
- With no provider enabled, creating the flow fails with `FACTOR_NOT_ENABLED`.
- The flow always links to the user it was created for, so `email` is refused with `INVALID_ARGUMENT`.

Linking sends the user a [security notice](https://emailauthn.com/docs/security/notices.md) and writes `social.linked`.

### Unlink an account

[SocialIdentityService](https://emailauthn.com/docs/reference/social-identity-service.md) lists a user's linked accounts and unlinks them, with the secret key or the user's own access token.

**List a user's social identities** `POST /emailauthn.v1.SocialIdentityService/ListSocialIdentities`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.SocialIdentityService/ListSocialIdentities \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "parent": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
  }'
```

Go:

```go
request := emailauthnv1.ListSocialIdentitiesRequest_builder{
	Parent: proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"),
}.Build()
response, err := client.SocialIdentities.ListSocialIdentities(ctx, request)
if err != nil {
	return err
}
socialIdentities := response.GetSocialIdentities()
```

TypeScript:

```typescript
const { socialIdentities } = await client.socialIdentities.listSocialIdentities({
  parent: "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
});
for (const identity of socialIdentities) {
  console.log(identity.provider, identity.email);
}
```

Python:

```python
from emailauthn.v1.social_identity_service_pb import ListSocialIdentitiesRequest

response = client.social_identities.list_social_identities(
    ListSocialIdentitiesRequest(
        parent="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
    )
)
for identity in response.social_identities:
    print(identity.provider, identity.email)
```

Kotlin:

```kotlin
import com.emailauthn.v1.listSocialIdentitiesRequest

val response = emailAuthn.socialIdentities.listSocialIdentities(
    listSocialIdentitiesRequest { parent = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e" },
).getOrThrow()
response.socialIdentitiesList.forEach { println("${it.provider} ${it.email}") }
```

Swift:

```swift
let response = try await emailauthn.socialIdentities.listSocialIdentities(
    request: .with {
        $0.parent = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
    }
).result.get()
for identity in response.socialIdentities {
    print(identity.provider, identity.email)
}
```

Dart:

```dart
final response = await client.socialIdentities.listSocialIdentities(
  ListSocialIdentitiesRequest(
    parent: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e',
  ),
);
for (final identity in response.socialIdentities) {
  print('${identity.provider} ${identity.email}');
}
```

Rust:

```rust
let response = client
    .social_identities
    .list_social_identities(
        v1::ListSocialIdentitiesRequest::default()
            .with_parent("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"),
    )
    .await?
    .into_owned();
let social_identities = response.social_identities;
```

**Unlink a social identity** `POST /emailauthn.v1.SocialIdentityService/DeleteSocialIdentity`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.SocialIdentityService/DeleteSocialIdentity \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/socialIdentities/01a1be08-5e3f-7d4a-8b6c-7f8a9b0c1d2e"
  }'
```

Go:

```go
request := emailauthnv1.DeleteSocialIdentityRequest_builder{
	Name: proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/socialIdentities/01a1be08-5e3f-7d4a-8b6c-7f8a9b0c1d2e"),
}.Build()
if _, err := client.SocialIdentities.DeleteSocialIdentity(ctx, request); err != nil {
	return err
}
```

TypeScript:

```typescript
await client.socialIdentities.deleteSocialIdentity({
  name: "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/socialIdentities/01a1be08-5e3f-7d4a-8b6c-7f8a9b0c1d2e",
});
```

Python:

```python
from emailauthn.v1.social_identity_service_pb import DeleteSocialIdentityRequest

client.social_identities.delete_social_identity(
    DeleteSocialIdentityRequest(
        name="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/socialIdentities/01a1be08-5e3f-7d4a-8b6c-7f8a9b0c1d2e"
    )
)
```

Kotlin:

```kotlin
import com.emailauthn.v1.deleteSocialIdentityRequest

emailAuthn.socialIdentities.deleteSocialIdentity(
    deleteSocialIdentityRequest { name = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/socialIdentities/01a1be08-5e3f-7d4a-8b6c-7f8a9b0c1d2e" },
).getOrThrow()
```

Swift:

```swift
_ = try await emailauthn.socialIdentities.deleteSocialIdentity(
    request: .with {
        $0.name = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/socialIdentities/01a1be08-5e3f-7d4a-8b6c-7f8a9b0c1d2e"
    }
).result.get()
```

Dart:

```dart
await client.socialIdentities.deleteSocialIdentity(
  DeleteSocialIdentityRequest(
    name: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/socialIdentities/01a1be08-5e3f-7d4a-8b6c-7f8a9b0c1d2e',
  ),
);
```

Rust:

```rust
client
    .social_identities
    .delete_social_identity(
        v1::DeleteSocialIdentityRequest::default()
            .with_name("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/socialIdentities/01a1be08-5e3f-7d4a-8b6c-7f8a9b0c1d2e"),
    )
    .await?;
```

The user's own token needs a recent sign-in to unlink. Unlinking a user's last way in fails with `LAST_SIGN_IN_METHOD`: they need email sign-in on, a password while passwords are on, a passkey while passkeys are on, or another linked account at an enabled provider. `force` skips that check, with a secret key only. Unlinking writes `social.unlinked` and sends a security notice.

### Disable or delete a provider

Turn `enabled` off to hide a provider from sign-in pages and refuse its round trips; linked accounts stay, ready for when you turn it back on. A flow already at the provider when you disable it fails with `FACTOR_NOT_ENABLED` on return.

Deleting a provider deletes the links to it. When any user has linked an account, `DeleteSocialProvider` fails with `SOCIAL_IDENTITY_IN_USE`, with `linked_identity_count` in its metadata, until you pass `force`. The response then says how many links it removed, in `deletedIdentityCount`. Users who signed in only through that provider can still sign in by email, while email sign-in is on.

A project always keeps one first factor. Disabling or deleting its only enabled provider, while email, passwords, and passkeys are off, fails with `FACTOR_NOT_ENABLED`.

Changing `clientId` or `clientSecret` takes effect on the next round trip. Changing the app at the provider, or moving to another app, keeps every link only if the provider keeps giving the same account IDs.

### Errors

| Reason                     | Cause                                                                                                                                                                                                  | What to do                                                                             |
| -------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | -------------------------------------------------------------------------------------- |
| `SOCIAL_PROVIDER_ERROR`    | The provider refused or failed. Metadata `provider` names it and `provider_error` carries its code, such as `access_denied` when the user cancelled, `temporarily_unavailable`, or `invalid_response`. | Offer another way, or try again. Run the provider's test for the details.              |
| `SOCIAL_EMAIL_MISSING`     | The provider sent no address.                                                                                                                                                                          | Check the scopes, and the account's address settings at the provider.                  |
| `SOCIAL_RESULT_INVALID`    | `socialResult` is not this flow's, or was used.                                                                                                                                                        | Start again.                                                                           |
| `SOCIAL_STATE_INVALID`     | The callback's state was missing, used, or expired. Shown as a page, not returned to an API call.                                                                                                      | Start again.                                                                           |
| `SOCIAL_IDENTITY_IN_USE`   | The account is linked to another user, the user already has one at this provider, or a provider with links is deleted without `force`.                                                                 |                                                                                        |
| `SOCIAL_ISSUER_INVALID`    | An OpenID Connect or GitLab issuer failed discovery, or is on a private address.                                                                                                                       | See [Any OpenID Connect provider](https://emailauthn.com/docs/sign-in/social/oidc.md). |
| `SIGN_UPS_DISABLED`        | The account is new, and the project or the provider does not allow sign-ups.                                                                                                                           |                                                                                        |
| `REDIRECT_URI_NOT_ALLOWED` | `returnUri` is not one of the project's redirect URIs.                                                                                                                                                 | Register it.                                                                           |
| `FACTOR_NOT_ENABLED`       | The provider is disabled, deleted, or unknown.                                                                                                                                                         |                                                                                        |

## Sign in with Google

Sign in with Google uses an OAuth client in your own Google Cloud project. You need a Google account with access to the Google Cloud console, and your instance's callback URL for the provider.

### Get the callback URL

On the project's **Social providers** page, choose **Add provider** and pick **Google**. Keep the ID `google`, or enter another. The dialog shows the callback URL before you save; copy it, and leave the dialog open while you work at the provider:

```text
https://auth.example.com/api/projects/01a1be04-5890-7fe1-9d57-c81c4dada859/social/google/callback
```

From the management API, `CreateSocialProvider` returns the same value as `callbackUri`. See [Social sign-in](https://emailauthn.com/docs/sign-in/social.md#add-a-provider).

### Create the client at Google

In the Google Cloud console, choose or create a project, then open Google Auth Platform.

1. **Branding.** Enter the app name and support email users will see on Google's consent screen. Add the registrable domain of your instance's public URL, such as `example.com`, to the authorized domains. Google asks for a home page, a privacy policy, and terms of service before the app goes to production.
2. **Audience.** Choose External to let any Google account sign in, or Internal to admit only the accounts of your Google Workspace organization.
3. **Data access.** EmailAuthn asks for `openid` and `email` only. Both are basic scopes that need no review from Google.
4. **Clients.** Create a client of the web application type. Under its authorized redirect URIs, add the callback URL exactly. Create it.
5. **Copy the client ID and the client secret.** Google shows the full secret only when it is created; download it or copy it now. If you lose it, add a new secret to the client.

Google requires `https` for the redirect URI, except for `localhost`, and may take a few minutes to apply a change to it.

While the app's publishing status is Testing, Google may limit who can sign in. Publish it to production before you launch.

### Enter it in EmailAuthn

In the dialog, paste the **Client ID** and **Client secret**, choose **Add provider**, then choose **Test** on its row. Once the test shows the account and address you expect, turn on its switch in the list.

| Field          | Value                                                   |
| -------------- | ------------------------------------------------------- |
| `clientId`     | The client ID, ending in `.apps.googleusercontent.com`. |
| `clientSecret` | The client secret.                                      |

```json
{
  "parent": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859",
  "socialProvider": {
    "id": "google",
    "kind": "SOCIAL_PROVIDER_KIND_GOOGLE",
    "clientId": "1234567890-abc123def456.apps.googleusercontent.com",
    "clientSecret": "GOCSPX-your-client-secret"
  }
}
```

### What Google vouches for

EmailAuthn reads Google's ID token, checked against Google's keys, issuer, your client ID, and a one-time nonce.

- **The account** is the token's `sub`, which stays the same when the user changes their address.
- **The address** is the token's `email`, and it counts as verified when `email_verified` is true. Gmail addresses always are; another address on a Google account is verified once Google has confirmed it.

An address Google did not verify is confirmed with an emailed code before it links or creates a user. See [how a social account finds its user](https://emailauthn.com/docs/sign-in/social.md#how-a-social-account-finds-its-user).

EmailAuthn does not check the Workspace domain of the account. To admit only your organization, choose the Internal audience at Google. Allowing only your domain in the project's [abuse rules](https://emailauthn.com/docs/security/abuse-protection.md) also keeps other domains from signing up.

## Sign in with Apple

Sign in with Apple uses a Services ID and a private key from your Apple Developer account. You need a membership in the Apple Developer Program, and an instance reachable at a public `https` URL: Apple accepts no `localhost`, IP address, or `http` return URL, so test against a deployed instance.

### Get the callback URL

On the project's **Social providers** page, choose **Add provider** and pick **Apple**. Keep the ID `apple`, or enter another. The dialog shows the callback URL before you save; copy it, and leave the dialog open while you work at the provider:

```text
https://auth.example.com/api/projects/01a1be04-5890-7fe1-9d57-c81c4dada859/social/apple/callback
```

From the management API, `CreateSocialProvider` returns the same value as `callbackUri`. See [Social sign-in](https://emailauthn.com/docs/sign-in/social.md#add-a-provider).

### Create the identifiers at Apple

In your Apple Developer account, open Certificates, Identifiers & Profiles.

1. **An App ID.** Sign in with Apple hangs off a primary App ID. If you have an app on Apple's platforms, use its App ID and turn on the Sign in with Apple capability. Otherwise register an App ID for your product and turn it on there.
2. **A Services ID.** Register a new identifier of the Services ID type, with a description users may see and an identifier such as `com.example.signin`. This identifier is the client ID.
3. **Configure the Services ID.** Turn on Sign in with Apple for it and configure it: choose the primary App ID from step 1, enter your instance's host, such as `auth.example.com`, as a domain, and the callback URL as a return URL. Save.
4. **A private key.** Under Keys, register a new key with Sign in with Apple turned on, configured for the same primary App ID. Download the `.p8` file. Apple lets you download it once; keep it somewhere safe.
5. **Two IDs.** Note the key's Key ID, shown with the key, and your Team ID, shown in your account's membership details. Both are 10 characters.

### Enter it in EmailAuthn

In the dialog, fill in the **Services ID**, the **Private key (.p8)**, the **Team ID**, and the **Key ID**, choose **Add provider**, then choose **Test** on its row. Once the test shows the account and address you expect, turn on its switch in the list.

| Field          | Value                                                                                    |
| -------------- | ---------------------------------------------------------------------------------------- |
| `clientId`     | The Services ID's identifier, such as `com.example.signin`. Not the App ID.              |
| `clientSecret` | The whole `.p8` file, from `-----BEGIN PRIVATE KEY-----` to `-----END PRIVATE KEY-----`. |
| `apple.teamId` | Your Team ID.                                                                            |
| `apple.keyId`  | The key's Key ID.                                                                        |

```json
{
  "parent": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859",
  "socialProvider": {
    "id": "apple",
    "kind": "SOCIAL_PROVIDER_KIND_APPLE",
    "clientId": "com.example.signin",
    "clientSecret": "-----BEGIN PRIVATE KEY-----\nMIGTAgEAMBMGByqGSM49AgEGCCqGSM49AwEHBHkwdwIBAQQg...\n-----END PRIVATE KEY-----",
    "apple": {
      "teamId": "A1B2C3D4E5",
      "keyId": "F6G7H8J9K0"
    }
  }
}
```

The key must be the P-256 key Apple issues for Sign in with Apple; anything else is refused when you save. Apple's client secret is a short-lived token signed with that key. EmailAuthn signs a new one, valid for 5 minutes, for each sign-in, so there is no secret to renew. If you revoke the key at Apple, register a new one and update `clientSecret` and `apple.keyId`.

Apple returns to the callback URL with a form post rather than a redirect. That is expected: the callback accepts both.

### What Apple vouches for

EmailAuthn reads Apple's ID token, checked against Apple's keys, issuer, your Services ID, and a one-time nonce.

- **The account** is the token's `sub`, the same for every sign-in to apps of your team.
- **The address** is the token's `email`. It counts as verified when `email_verified` is true, and always when it is a private relay address.

Apple sends the user's name only on their first sign-in, and EmailAuthn does not keep it. Ask for a name in your own app if you need one.

#### Hide My Email

A user may choose to hide their address. Apple then gives you a relay address at `privaterelay.appleid.com`, unique to your team, that forwards to their real mailbox. EmailAuthn treats it as verified, since Apple created it, and it becomes the user's address like any other.

Apple delivers mail to relay addresses only from senders you register. Under Sign in with Apple for Email Communication in your Apple Developer account, add the domain your project's emails come from, the one set on the project's **Email provider** page. Apple checks that each message passes SPF or DKIM for that domain. Without this, codes, links, and security notices to relay addresses bounce. See [Sending domain](https://emailauthn.com/docs/manage/sending-domain.md) for SPF and DKIM.

## Sign in with GitHub

Sign in with GitHub uses an OAuth app owned by your GitHub account or organization.

### Get the callback URL

On the project's **Social providers** page, choose **Add provider** and pick **GitHub**. Keep the ID `github`, or enter another. The dialog shows the callback URL before you save; copy it, and leave the dialog open while you work at the provider:

```text
https://auth.example.com/api/projects/01a1be04-5890-7fe1-9d57-c81c4dada859/social/github/callback
```

From the management API, `CreateSocialProvider` returns the same value as `callbackUri`. See [Social sign-in](https://emailauthn.com/docs/sign-in/social.md#add-a-provider).

### Create the OAuth app at GitHub

1. In GitHub's settings, open the developer settings and register a new OAuth app. For an app your organization owns, do this from the organization's settings instead.
2. Enter the application name and homepage URL users will see when they authorize it, and the callback URL as the authorization callback URL. Register it.
3. On the app's page, copy the client ID, then generate a client secret and copy it at once. GitHub does not show it again.

These steps make an OAuth app, not a GitHub App. EmailAuthn asks for the `read:user` and `user:email` scopes, which an OAuth app grants.

### Enter it in EmailAuthn

In the dialog, paste the **Client ID** and **Client secret**, choose **Add provider**, then choose **Test** on its row. Once the test shows the account and address you expect, turn on its switch in the list.

| Field          | Value              |
| -------------- | ------------------ |
| `clientId`     | The client ID.     |
| `clientSecret` | The client secret. |

```json
{
  "parent": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859",
  "socialProvider": {
    "id": "github",
    "kind": "SOCIAL_PROVIDER_KIND_GITHUB",
    "clientId": "Ov23liAbCdEf123456",
    "clientSecret": "your-client-secret"
  }
}
```

### What GitHub vouches for

GitHub has no ID token. EmailAuthn reads the account and its addresses from GitHub's API with the token the sign-in grants.

- **The account** is the user's numeric GitHub ID. Renaming a GitHub login does not break the link.
- **The address** is the account's primary address, and it counts as verified when GitHub marks it verified. The `user:email` scope reads it even when the user keeps their addresses private on their profile.

A primary address GitHub has not verified is confirmed with an emailed code before it links or creates a user. See [how a social account finds its user](https://emailauthn.com/docs/sign-in/social.md#how-a-social-account-finds-its-user).

## Sign in with Microsoft

Sign in with Microsoft uses an app registration in Microsoft Entra ID. One registration can admit work and school accounts, personal Microsoft accounts, or both, depending on its supported account types and the tenant you enter in EmailAuthn.

### Get the callback URL

On the project's **Social providers** page, choose **Add provider** and pick **Microsoft**. Keep the ID `microsoft`, or enter another. The dialog shows the callback URL before you save; copy it, and leave the dialog open while you work at the provider:

```text
https://auth.example.com/api/projects/01a1be04-5890-7fe1-9d57-c81c4dada859/social/microsoft/callback
```

From the management API, `CreateSocialProvider` returns the same value as `callbackUri`. See [Social sign-in](https://emailauthn.com/docs/sign-in/social.md#add-a-provider).

### Register the app at Microsoft

In the Microsoft Entra admin center, open App registrations and add a new registration.

1. **Name and account types.** Enter the name users will see, and choose the supported account types: your organization only, any organization, any organization and personal accounts, or personal accounts only. The choice decides the tenant below.
2. **Redirect URI.** Add the callback URL as a redirect URI on the Web platform. Register.
3. **IDs.** The app's overview shows its Application (client) ID and its Directory (tenant) ID. Copy the client ID, and the tenant ID if you admit one organization.
4. **A client secret.** Under certificates and secrets, add a client secret with a description and an expiry, such as `emailauthn sign-in`, 24 months. Copy its value, not its secret ID, at once: Microsoft does not show it again.
5. **The `xms_edov` claim.** Under token configuration, add the optional claim `xms_edov` to the ID token. It tells EmailAuthn whether a work or school address is on a domain its organization verified; without it, those addresses are confirmed with an emailed code. See [below](#what-microsoft-vouches-for).

A client secret expires. Before it does, add a new one at Microsoft and update `clientSecret` with `UpdateSocialProvider`, or with **Edit** on the provider's row of the **Social providers** page.

### Enter it in EmailAuthn

In the dialog, fill in the **Application (client) ID**, the **Client secret**, and the **Tenant**, choose **Add provider**, then choose **Test** on its row. Once the test shows the account and address you expect, turn on its switch in the list.

| Field              | Value                                  |
| ------------------ | -------------------------------------- |
| `clientId`         | The Application (client) ID.           |
| `clientSecret`     | The client secret's value.             |
| `microsoft.tenant` | Who may sign in; defaults to `common`. |

| `tenant`                                       | Admits                                                               | Account types at Microsoft              |
| ---------------------------------------------- | -------------------------------------------------------------------- | --------------------------------------- |
| `common`                                       | Work and school accounts of any organization, and personal accounts. | Any organization and personal accounts. |
| `organizations`                                | Work and school accounts of any organization.                        | Any organization.                       |
| `consumers`                                    | Personal accounts only.                                              | Personal accounts only.                 |
| A tenant ID, or a domain such as `contoso.com` | One organization's accounts, and its guests.                         | Your organization only.                 |

EmailAuthn checks each sign-in against the tenant: a tenant ID admits only tokens from that organization, `consumers` only personal accounts, and `organizations` no personal accounts.

```json
{
  "parent": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859",
  "socialProvider": {
    "id": "microsoft",
    "kind": "SOCIAL_PROVIDER_KIND_MICROSOFT",
    "clientId": "6f1e8b2a-3c4d-4e5f-8a9b-0c1d2e3f4a5b",
    "clientSecret": "your-client-secret-value",
    "microsoft": {
      "tenant": "organizations"
    }
  }
}
```

To admit two organizations, and not every one, add two Microsoft providers, each with its own ID and tenant.

### What Microsoft vouches for

EmailAuthn reads Microsoft's ID token, checked against Microsoft's keys, the issuer of the account's own tenant, your client ID, and a one-time nonce. It asks for the `openid`, `email`, and `profile` scopes.

- **The account** is the tenant ID and the user's object ID together, so the same person in two organizations is two accounts.
- **The address** is the token's `email`.

Microsoft does not promise that address belongs to the person. An organization's admin can set any address on a user, and Microsoft warns that the claim is not verified. So EmailAuthn counts it as verified only when:

- the account is a personal Microsoft account, whose address Microsoft verified, or
- the token's `xms_edov` is true: the address is on a domain the account's organization has verified.

Any other address is confirmed with an emailed code before it links or creates a user. Without that, an admin of any organization could set your user's address on an account of theirs and sign in as your user. Adding `xms_edov` to the ID token spares most work and school users the code. See [how a social account finds its user](https://emailauthn.com/docs/sign-in/social.md#how-a-social-account-finds-its-user).

## Sign in with GitLab

Sign in with GitLab uses an OAuth application on GitLab.com or on your own GitLab instance. EmailAuthn speaks OpenID Connect to it.

### Get the callback URL

On the project's **Social providers** page, choose **Add provider** and pick **GitLab**. Keep the ID `gitlab`, or enter another. The dialog shows the callback URL before you save; copy it, and leave the dialog open while you work at the provider:

```text
https://auth.example.com/api/projects/01a1be04-5890-7fe1-9d57-c81c4dada859/social/gitlab/callback
```

From the management API, `CreateSocialProvider` returns the same value as `callbackUri`. See [Social sign-in](https://emailauthn.com/docs/sign-in/social.md#add-a-provider).

### Create the application at GitLab

An application can belong to your user, to a group, or, on your own instance, to the whole instance from the admin area. Choose the owner who should keep it.

1. Open the owner's applications settings and add a new application.
2. Enter a name users will see, the callback URL as the redirect URI, and keep the application confidential.
3. Select the `openid` and `email` scopes. Save.
4. Copy the application ID and the secret. GitLab shows the secret only now; renewing it later breaks sign-in until you paste the new one into EmailAuthn.

### Enter it in EmailAuthn

In the dialog, fill in the **Application ID**, the **Secret**, and, for your own instance, the **GitLab URL**, choose **Add provider**, then choose **Test** on its row. Once the test shows the account and address you expect, turn on its switch in the list.

| Field            | Value                                                                                         |
| ---------------- | --------------------------------------------------------------------------------------------- |
| `clientId`       | The application ID.                                                                           |
| `clientSecret`   | The secret.                                                                                   |
| `gitlab.baseUri` | Your own instance's URL, such as `https://gitlab.example.com`. Leave it empty for GitLab.com. |

```json
{
  "parent": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859",
  "socialProvider": {
    "id": "gitlab",
    "kind": "SOCIAL_PROVIDER_KIND_GITLAB",
    "clientId": "a1b2c3d4e5f60718293a4b5c6d7e8f90a1b2c3d4e5f60718293a4b5c6d7e8f9",
    "clientSecret": "gloas-your-application-secret",
    "gitlab": {
      "baseUri": "https://gitlab.example.com"
    }
  }
}
```

#### Your own instance

EmailAuthn reads `{baseUri}/.well-known/openid-configuration` when you save the provider, when you change its connection, and on each test. Saving fails with `SOCIAL_ISSUER_INVALID` when that fails.

- The URL must be `https`, with no query; anything else fails with `INVALID_ARGUMENT`. A trailing slash is dropped.
- The discovery document must name `baseUri` as its issuer, character for character. Use the external URL your GitLab instance is configured with.
- Changing the base URI of a saved provider needs the client secret again, in the same save (`clientSecret`, with `client_secret` in the update mask through the API); without it the change fails with `INVALID_ARGUMENT`. The stored secret is never sent to an instance it was not entered for.
- A GitLab instance that is not on a public address (a private, loopback, link-local, shared, or other special-purpose one) is refused, so a project admin cannot point the server at your internal network. To allow one, and `http` with it, set `EMAILAUTHN_SOCIAL_ALLOW_PRIVATE_ISSUERS=true` on the instance. See [Configuration](https://emailauthn.com/docs/self-hosting/configuration.md).

### What GitLab vouches for

EmailAuthn reads GitLab's ID token, checked against the instance's keys, its issuer, your application ID, and a one-time nonce. It reads nothing from GitLab's user info endpoint.

- **The account** is the token's `sub`, the user's GitLab ID.
- **The address** is the token's `email`, and it counts as verified when `email_verified` is true.

GitLab puts the address in the ID token only when the application has the `email` scope, and its documentation also ties the address to the user's profile settings. A user whose sign-in fails with `SOCIAL_EMAIL_MISSING` should check the email settings of their GitLab profile. An address GitLab did not verify is confirmed with an emailed code. See [how a social account finds its user](https://emailauthn.com/docs/sign-in/social.md#how-a-social-account-finds-its-user).

## Sign in with Discord

Sign in with Discord uses an application in the Discord Developer Portal.

### Get the callback URL

On the project's **Social providers** page, choose **Add provider** and pick **Discord**. Keep the ID `discord`, or enter another. The dialog shows the callback URL before you save; copy it, and leave the dialog open while you work at the provider:

```text
https://auth.example.com/api/projects/01a1be04-5890-7fe1-9d57-c81c4dada859/social/discord/callback
```

From the management API, `CreateSocialProvider` returns the same value as `callbackUri`. See [Social sign-in](https://emailauthn.com/docs/sign-in/social.md#add-a-provider).

### Create the application at Discord

1. In the Discord Developer Portal, create a new application with the name users will see when they authorize it.
2. Open the application's OAuth2 settings and add the callback URL as a redirect. Save.
3. Copy the client ID, and reset the client secret to reveal a new one. Copy it at once.

EmailAuthn asks for the `identify` and `email` scopes. You do not need a bot or any other part of the application.

### Enter it in EmailAuthn

In the dialog, paste the **Client ID** and **Client secret**, choose **Add provider**, then choose **Test** on its row. Once the test shows the account and address you expect, turn on its switch in the list.

| Field          | Value                                   |
| -------------- | --------------------------------------- |
| `clientId`     | The client ID, also the application ID. |
| `clientSecret` | The client secret.                      |

```json
{
  "parent": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859",
  "socialProvider": {
    "id": "discord",
    "kind": "SOCIAL_PROVIDER_KIND_DISCORD",
    "clientId": "1234567890123456789",
    "clientSecret": "your-client-secret"
  }
}
```

### What Discord vouches for

Discord has no ID token. EmailAuthn reads the user from Discord's API with the token the sign-in grants.

- **The account** is the user's Discord ID. Changing a Discord username does not break the link.
- **The address** is the account's address, and it counts as verified when Discord marks the account verified.

A Discord account may have no address at all; its sign-in fails with `SOCIAL_EMAIL_MISSING`. An address Discord has not verified is confirmed with an emailed code before it links or creates a user. See [how a social account finds its user](https://emailauthn.com/docs/sign-in/social.md#how-a-social-account-finds-its-user).

## Any OpenID Connect provider

Any identity provider that speaks OpenID Connect can be a social provider: a company's single sign-on, a self-hosted identity server, or a provider without a kind of its own here. You need its issuer URL and a confidential client registered with it.

### Get the callback URL

On the project's **Social providers** page, choose **Add provider**, pick **OpenID Connect**, and give it an ID, such as `okta` or `corp-sso`. The dialog shows the callback URL before you save; copy it, and leave the dialog open while you register the client:

```text
https://auth.example.com/api/projects/01a1be04-5890-7fe1-9d57-c81c4dada859/social/corp-sso/callback
```

From the management API, `CreateSocialProvider` returns the same value as `callbackUri`. See [Social sign-in](https://emailauthn.com/docs/sign-in/social.md#add-a-provider).

### Register a client with the provider

At your identity provider, register a web application client:

- **Grant type:** authorization code.
- **Redirect URI:** the callback URL, exactly.
- **Client authentication:** a client secret.
- **Scopes:** `openid` and `email`, plus any you add below.
- **Claims:** the ID token must carry `email`, and `email_verified` for the address to count as verified.

EmailAuthn always sends a PKCE challenge (S256) and a nonce. The provider must accept them, as current providers do.

### Enter it in EmailAuthn

In the dialog, fill in the **Client ID**, the **Client secret**, the **Issuer**, any **Extra scopes**, and the **Button label**, choose **Add provider**, then choose **Test** on its row. Once the test shows the account and address you expect, turn on its switch in the list.

| Field                       | Value                                                                                                                      |
| --------------------------- | -------------------------------------------------------------------------------------------------------------------------- |
| `clientId`                  | The client ID.                                                                                                             |
| `clientSecret`              | The client secret.                                                                                                         |
| `displayName`               | The button's label, such as `Acme SSO`. Defaults to the provider's ID.                                                     |
| `oidc.issuer`               | The provider's issuer URL.                                                                                                 |
| `oidc.scopes`               | Scopes to ask for beyond `openid` and `email`; up to 20.                                                                   |
| `oidc.trustUnverifiedEmail` | Count every address as verified. Off by default. In the dashboard, **Trust addresses the issuer has not marked verified**. |

```json
{
  "parent": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859",
  "socialProvider": {
    "id": "corp-sso",
    "kind": "SOCIAL_PROVIDER_KIND_OIDC",
    "displayName": "Acme SSO",
    "clientId": "emailauthn",
    "clientSecret": "your-client-secret",
    "oidc": {
      "issuer": "https://sso.acme.example",
      "scopes": ["profile"]
    }
  }
}
```

#### The issuer

The issuer must be an `https` URL with no query; anything else fails with `INVALID_ARGUMENT` when you save.

EmailAuthn reads `{issuer}/.well-known/openid-configuration` when you save the provider, when you change its connection, and on each test, and at most once an hour while it signs users in. Saving fails with `SOCIAL_ISSUER_INVALID` when:

- the discovery document cannot be fetched or read,
- the document's `issuer` is not the URL you entered, character for character, a trailing slash included,
- its authorization, token, or keys endpoint is not `https`.

The token endpoint is called with HTTP Basic authentication (`client_secret_basic`), unless the document lists only `client_secret_post`.

Changing the issuer of a saved provider needs the client secret again, in the same save (`clientSecret`, with `client_secret` in the update mask through the API); without it the change fails with `INVALID_ARGUMENT`. The stored secret is never sent to an issuer it was not entered for.

An issuer that is not on a public address (a private, loopback, link-local, shared, or other special-purpose one) is refused, so a project admin cannot point the server at your internal network. For an identity provider inside your network, set `EMAILAUTHN_SOCIAL_ALLOW_PRIVATE_ISSUERS=true` on the instance, which also allows `http`. See [Configuration](https://emailauthn.com/docs/self-hosting/configuration.md).

#### Extra scopes

Each scope is up to 128 printable characters with no spaces, quotes, or backslashes. `openid` and `email` are always sent and need not be listed, and repeats are dropped. EmailAuthn reads only the address from the ID token, so extra scopes matter only when the provider needs one, such as `profile`, before it puts `email` in the ID token. The provider's test shows every claim the ID token carried.

### What the provider vouches for

EmailAuthn reads the provider's ID token, checked against the provider's keys, its issuer, your client ID, and a one-time nonce. It reads nothing from the user info endpoint, so the ID token itself must carry the address.

- **The account** is the token's `sub`.
- **The address** is the token's `email`, and it counts as verified when `email_verified` is true.

An address the provider did not verify is confirmed with an emailed code before it links or creates a user. See [how a social account finds its user](https://emailauthn.com/docs/sign-in/social.md#how-a-social-account-finds-its-user).

> **Warning:** Turn on `trustUnverifiedEmail` only for a provider that verifies every address it issues and leaves out `email_verified`, such as a company directory where an admin assigns each address. Turned on for a provider that lets anyone choose an address, it lets a stranger claim the address of one of your users and, with `autoLinkSocial` on, sign in as them.

## Multi-factor authentication

Multi-factor authentication asks for a second proof after the first: a code from an authenticator app, a passkey, or a recovery code. It is off in a new project. Turned on, a stolen password or a reading of someone's inbox is no longer enough to get into their account.

### Modes

Set `mfa` in the [sign-in policy](https://emailauthn.com/docs/sign-in/policy.md), on the project's **Sign-in methods** page or through `UpdateSignInPolicy`.

| Mode                | Who is asked for a second factor                                                            |
| ------------------- | ------------------------------------------------------------------------------------------- |
| `MFA_MODE_OFF`      | Nobody. Second factors are not asked, and users cannot enroll an authenticator app.         |
| `MFA_MODE_OPTIONAL` | Users who enrolled a second factor that counts. Others sign in with one factor.             |
| `MFA_MODE_REQUIRED` | Everyone. A user with no second factor enrolls one during the sign-in, before it completes. |

A password reset asks for the user's second factor whatever the mode, if they have one: the mailbox alone never sets a new password for an account that has one. The one exception is an account that has never proven an address, whose first emailed code or link [removes the factors registered before it](https://emailauthn.com/docs/concepts/users.md#until-the-address-is-proven). See [Passwords](https://emailauthn.com/docs/sign-in/passwords.md#resets).

### Which factors count

Two settings choose the second factors, and at least one must be available while `mfa` is not off:

| Field        | Default | Counts                            |
| ------------ | ------- | --------------------------------- |
| `mfaTotp`    | `true`  | An authenticator app.             |
| `mfaPasskey` | `true`  | A passkey, while passkeys are on. |

Recovery codes back up the factors that count. A flow offers them only beside an authenticator app or a passkey, and never as the only second factor.

A passkey that verified the user at first factor, with `passkeySatisfiesMfa` on, already reaches assurance level 2, so no second factor is asked after it. See [Passkeys](https://emailauthn.com/docs/sign-in/passkeys.md#assurance).

`GetProjectConfig` lists the factors that count as `secondFactors`. What one user has enrolled shows only inside a flow, after their first factor passes.

### The second-factor step

After the first factor, a user with a counting factor is taken to `FLOW_STEP_SECOND_FACTOR`, with their own factors in `factors`, and the flow's `requiredAal` set to 2. Send one of:

| Input              | Factor                                                                                                                                      |
| ------------------ | ------------------------------------------------------------------------------------------------------------------------------------------- |
| `totpCode`         | The 6-digit code from the authenticator app.                                                                                                |
| `passkeyAssertion` | A passkey, from the flow's `passkeyRequestOptions`. See [Passkeys](https://emailauthn.com/docs/sign-in/passkeys.md#sign-in-with-a-passkey). |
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

### Authenticator apps

Authenticator apps use time-based one-time passwords (TOTP, RFC 6238): SHA-1, 6 digits, a new code every 30 seconds. One step either side of the current one is accepted, for clocks that drift, and each code works once. A user has at most one authenticator app.

Enrolling takes two calls. The first returns a `TotpEnrollment`:

| Field        | Use                                                                                                    |
| ------------ | ------------------------------------------------------------------------------------------------------ |
| `otpauthUri` | Render it as a QR code for the app to scan. The issuer shown in the app is the project's product name. |
| `secret`     | The same secret in base32, for typing in by hand.                                                      |
| `expireTime` | The enrollment waits 10 minutes for its first code.                                                    |

The second sends a code from the app to prove it was set up. A wrong one fails with `TOTP_INCORRECT`; a late one with `TOTP_ENROLLMENT_EXPIRED`, and you begin again.

#### Enroll during sign-in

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

The enrollment proves the second factor, the flow completes at assurance level 2, and the response carries the user's ten `recoveryCodes`. The step accepts a passkey instead, when `mfaPasskey` and passkeys are on: see [Passkeys](https://emailauthn.com/docs/sign-in/passkeys.md#offer-a-passkey-after-sign-in).

#### Enroll from account settings

[TotpService](https://emailauthn.com/docs/reference/totp-service.md) enrolls outside a flow, from the user's account settings. Call it with the user's own access token after a recent sign-in, or with the secret key for any user.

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

### Recovery codes

Recovery codes get a user in when their phone or passkey is lost.

- **Ten codes**, each 16 characters shown as `xxxx-xxxx-xxxx-xxxx`, from the digits and the letters but I, L, O, and U.
- **Issued once**, the first time a user gains a second factor: on confirming an authenticator app, or on registering a passkey that counts, when none were issued to them before. The response that issues them is the only place they appear. Show them, ask the user to keep them somewhere safe, and do not store them yourself.
- **Single use.** Each works once at `FLOW_STEP_SECOND_FACTOR`, and each use sends the user a [security notice](https://emailauthn.com/docs/security/notices.md) saying how many remain. A user who has used all ten gets new ones from `RegenerateRecoveryCodes`.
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

### Step-up

Some changes need a fresh, strong sign-in: a user's own access token changing a password without the current one, adding or removing a passkey or an authenticator app, replacing recovery codes, changing addresses, or unlinking a social account. Each checks that the session signed in within the [reauthentication window](https://emailauthn.com/docs/sign-in/policy.md#the-reauthentication-window), 10 minutes by default, and at assurance level 2 if the user has a second factor that counts.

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

### Assurance in tokens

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

### Lockouts

Wrong authenticator codes and wrong recovery codes are each counted per user, apart from the flow's attempts. The first 5 in a row cost nothing more. Each after that locks that factor for the user: 30 seconds, doubling, up to 15 minutes, with `TOO_MANY_ATTEMPTS` and a `RetryInfo` detail. At 100 in a row the lock holds until it is cleared. A locked authenticator app leaves recovery codes working, and the reverse.

What clears a lock:

- the right code,
- enrolling or removing an authenticator app, which clears its count, and new recovery codes, which clear theirs,
- `ResetProjectUserCredentials` in the [management API](https://emailauthn.com/docs/manage/management-api.md), by a project developer or above.

The per-IP limit on failed sign-ins counts these codes too; see [Passwords](https://emailauthn.com/docs/sign-in/passwords.md#the-per-ip-limit).

### A user who lost their second factor

A user with recovery codes uses one, then enrolls again. A user without them cannot pass the second factor alone, by design. After you have confirmed who they are by your own means, clear the lost factor with `ResetProjectUserCredentials`, with `resets` such as `CREDENTIAL_RESET_TOTP`, `CREDENTIAL_RESET_PASSKEYS`, or `CREDENTIAL_RESET_RECOVERY_CODES`. Under `MFA_MODE_REQUIRED`, their next sign-in asks them to enroll a new one.

### The dashboard's own accounts

The dashboard signs its accounts in with the same flow and its own policy. `EMAILAUTHN_ADMIN_MFA` sets its mode, `off`, `optional`, or `required`, and is `optional` by default: dashboard accounts may add an authenticator app, and must once it is `required`. See [Configuration](https://emailauthn.com/docs/self-hosting/configuration.md).

An account manages its own app under **Two-step verification** on its **Account** page, from the account menu: **Set up an authenticator app**, **Replace** or **Remove** it, and **Get new codes** for its recovery codes. Each needs a recent sign-in, at assurance level 2 once the account has an app. Setting the app up raises that session to level 2, so it can replace the app or get new codes without signing in again until the reauthentication window, 10 minutes by default, passes. An authenticator app is the only second factor a dashboard account can add.

## Sign-ups

A sign-up is a sign-in for an address no user holds yet. There is no separate sign-up form or call: the same `FLOW_INTENT_SIGN_IN` flow proves the address, and when it completes, EmailAuthn creates the [user](https://emailauthn.com/docs/concepts/users.md) and signs them in. The result's `userCreated` is true.

Sign-ups are open in a new project. You can close them, invite users one at a time, or bring them from another system.

### Open sign-ups

With `signUpsEnabled` on in the [sign-in policy](https://emailauthn.com/docs/sign-in/policy.md), anyone who proves control of an address gets an account:

- **By email**, with an emailed code or link. The email uses the `sign_up` wording instead of `sign_in`. See [Email codes and links](https://emailauthn.com/docs/sign-in/email.md#which-email-each-intent-sends).
- **With a social account**, when the provider allows it. See [Social sign-in](https://emailauthn.com/docs/sign-in/social.md#allow-sign-up).

The new user's address is verified, since they proved it to sign up.

#### Passwords at sign-up

A password never creates a user. Typed for an address no user holds, it fails with `PASSWORD_INCORRECT`, like any wrong password, so nobody can claim an address they cannot read.

To give new users a password, set `passwordAtSignUp`. After the address is proven, the flow waits at `FLOW_STEP_NEW_PASSWORD`, optional or required. See [Passwords](https://emailauthn.com/docs/sign-in/passwords.md#sign-up-with-a-password).

#### Abuse rules

Every sign-up email passes the project's [abuse rules](https://emailauthn.com/docs/security/abuse-protection.md) before it is sent: the email domain rules (an allow list, a block list, and disposable addresses), CAPTCHA for publishable keys and the hosted sign-in page, and the hourly limits per address and per IP address. A sign-up through a social provider that verified the address sends no email, and still passes the domain rules and the hourly limits.

### Close sign-ups

Turn `signUpsEnabled` off on the project's **Sign-in methods** page, or through `UpdateSignInPolicy`. Existing users still sign in, and you still create users yourself with `CreateUser` or an import. A sign-in for an unknown address then goes nowhere, and what the caller learns depends on its key:

- **A secret key** gets `SIGN_UPS_DISABLED` (`FAILED_PRECONDITION`) when the flow is created with that address, or when it is identified.
- **A publishable key, or the hosted sign-in page**, gets a flow that looks like any other. It sends no email and refuses every proof. A page in the browser never learns which addresses have accounts.

A social sign-in for an address no user holds fails with `SIGN_UPS_DISABLED` for every caller, after the provider's round trip.

The switch is checked again when a flow completes, so a sign-up already under way when you close sign-ups fails at its last step.

Each social provider also has `allowSignUp`, on by default. With it off, that provider signs in existing users and links to them, and never creates one, even while sign-ups are open. See [Social sign-in](https://emailauthn.com/docs/sign-in/social.md#allow-sign-up).

### Invitations

`CreateUser` with a secret key creates a user whatever the sign-ups switch says. With `sendInvitation`, it also emails them an invitation:

```json
{
  "user": {
    "displayName": "Grace Hopper"
  },
  "email": "grace@example.com",
  "sendInvitation": true,
  "invitationUri": "https://app.example.com/welcome",
  "groups": [
    "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be05-2b3c-7d4e-8f90-a1b2c3d4e5f6"
  ]
}
```

The invitation carries one link, to `invitationUri` with a `login_hint` query parameter holding the address:

```text
https://app.example.com/welcome?login_hint=grace%40example.com
```

The link does not sign the user in. It is your page: start a sign-in there with the address from `login_hint`, and the user proves it with a code or link as usual. The invitation's wording is yours to change, as the `invitation` purpose; see [Email design](https://emailauthn.com/docs/manage/email-design.md).

`invitationUri` must share an origin with one of the project's redirect URIs or allowed origins, or with a redirect URI of one of its [OpenID Connect](https://emailauthn.com/docs/integrate/openid-connect.md) clients. Otherwise the call fails with `INVITATION_URI_NOT_ALLOWED` and creates no user. Leave `emailVerified` off for an invited user: their first sign-in verifies the address.

Without `sendInvitation`, `CreateUser` sends nothing. Set `emailVerified` when you have already verified the address yourself. Until the address is proven, the first emailed code or link [removes a password set before it](https://emailauthn.com/docs/concepts/users.md#until-the-address-is-proven).

**Create a user** `POST /emailauthn.v1.UserService/CreateUser`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.UserService/CreateUser \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "user": {
      "externalId": "usr_1042",
      "metadata": {
        "plan": "pro"
      },
      "customClaims": {
        "role": "admin"
      }
    },
    "email": "linus@example.com",
    "emailVerified": true
  }'
```

Go:

```go
import "google.golang.org/protobuf/types/known/structpb"

request := emailauthnv1.CreateUserRequest_builder{
	User: emailauthnv1.User_builder{
		ExternalId: proto.String("usr_1042"),
		Metadata: &structpb.Struct{Fields: map[string]*structpb.Value{
			"plan": structpb.NewStringValue("pro"),
		}},
		CustomClaims: &structpb.Struct{Fields: map[string]*structpb.Value{
			"role": structpb.NewStringValue("admin"),
		}},
	}.Build(),
	Email:         proto.String("linus@example.com"),
	EmailVerified: proto.Bool(true),
}.Build()
created, err := client.Users.CreateUser(ctx, request)
if err != nil {
	return err
}
user := created.GetUser()
```

TypeScript:

```typescript
const { user } = await client.users.createUser({
  user: {
    externalId: "usr_1042",
    metadata: { plan: "pro" },
    customClaims: { role: "admin" },
  },
  email: "linus@example.com",
  emailVerified: true,
});
console.log(user?.name);
```

Python:

```python
from emailauthn.v1.user_pb import User
from emailauthn.v1.user_service_pb import CreateUserRequest
from protobuf.wkt import Struct

response = client.users.create_user(
    CreateUserRequest(
        user=User(
            external_id="usr_1042",
            metadata=Struct.from_python({"plan": "pro"}),
            custom_claims=Struct.from_python({"role": "admin"}),
        ),
        email="linus@example.com",
        email_verified=True,
    )
)
user = response.user
```

Kotlin:

```kotlin
import com.emailauthn.v1.createUserRequest
import com.emailauthn.v1.user
import com.google.protobuf.struct
import com.google.protobuf.value

val created = emailAuthn.users.createUser(
    createUserRequest {
        user = user {
            externalId = "usr_1042"
            metadata = struct { fields["plan"] = value { stringValue = "pro" } }
            customClaims = struct { fields["role"] = value { stringValue = "admin" } }
        }
        email = "linus@example.com"
        emailVerified = true
    },
).getOrThrow()
println(created.user.name)
```

Swift:

```swift
let user = try await emailauthn.users.createUser(
    request: .with {
        $0.user = .with {
            $0.externalID = "usr_1042"
            $0.metadata = ["plan": "pro"]
            $0.customClaims = ["role": "admin"]
        }
        $0.email = "linus@example.com"
        $0.emailVerified = true
    }
).result.get().user
print(user.name)
```

Dart:

```dart
final created = await client.users.createUser(
  CreateUserRequest(
    user: User(
      externalId: 'usr_1042',
      metadata: Struct(fields: {'plan': Value(stringValue: 'pro')}.entries),
      customClaims: Struct(
        fields: {'role': Value(stringValue: 'admin')}.entries,
      ),
    ),
    email: 'linus@example.com',
    emailVerified: true,
  ),
);
print(created.user.name);
```

Rust:

```rust
use emailauthn::buffa_types::Struct;

let created = client
    .users
    .create_user(v1::CreateUserRequest {
        user: v1::User {
            external_id: Some("usr_1042".into()),
            metadata: Struct::from_fields([("plan", "pro")]).into(),
            custom_claims: Struct::from_fields([("role", "admin")]).into(),
            ..Default::default()
        }
        .into(),
        email: Some("linus@example.com".into()),
        email_verified: Some(true),
        ..Default::default()
    })
    .await?
    .into_owned();
let user = created.user;
```

### Imports

To bring users from another system, use `UserService.ImportUsers` with a secret key, or `ProjectUserService.ImportProjectUsers` in the [management API](https://emailauthn.com/docs/manage/management-api.md) with the token of a project developer or above. Each call takes 1 to 500 users. Each user has its address, or several where the project allows them: exactly one primary, and every other one verified. It may carry a password hash, a display name, an external ID, metadata, custom claims, groups, and whether it is blocked.

```bash
curl https://auth.example.com/api/emailauthn.admin.v1.ProjectUserService/ImportProjectUsers \
  -H "Authorization: Bearer $EMAILAUTHN_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "parent": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859",
    "users": [
      {
        "emails": [
          { "address": "ada@example.com", "verified": true, "primary": true }
        ],
        "externalId": "usr_1001",
        "displayName": "Ada Lovelace",
        "passwordHash": {
          "algorithm": "PASSWORD_HASH_ALGORITHM_BCRYPT",
          "encoded": "$2b$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"
        }
      }
    ]
  }'
```

`EMAILAUTHN_TOKEN` holds a personal access token (`ea_pat_…`) or the bootstrap token (`ea_bt_…`).

Each user is imported on its own. The response has one result per entry, in order:

| Result                 | Meaning                                                                                                              |
| ---------------------- | -------------------------------------------------------------------------------------------------------------------- |
| `user`                 | The user was created.                                                                                                |
| `skipped`              | A user already holds one of the addresses or the external ID. Nothing changed, so a retry of the same batch is safe. |
| `reason` and `message` | The entry was refused, such as for an unsupported hash, and the others went on.                                      |

Imports ignore the sign-ups switch and send no email. Each created user writes `user.created` with source `import`. [Passwords](https://emailauthn.com/docs/sign-in/passwords.md#import-hashes) lists the hash formats, and `passwordChangeRequired`, with a hash, makes the user choose a new password at their first sign-in.

For one user at a time, `CreateUser` then `SetUserPassword` with `passwordHash` does the same. Until the address is proven, the first emailed code or link [removes a password set before it](https://emailauthn.com/docs/concepts/users.md#until-the-address-is-proven).

### Groups at sign-up

A [group](https://emailauthn.com/docs/concepts/groups.md) with auto-join takes in every new user it matches, however they were created: a sign-up, `CreateUser`, an import, or a social sign-in.

| `autoJoin`                 | Joins                                                                                  |
| -------------------------- | -------------------------------------------------------------------------------------- |
| `GROUP_AUTO_JOIN_OFF`      | Nobody.                                                                                |
| `GROUP_AUTO_JOIN_EVERYONE` | Every new user.                                                                        |
| `GROUP_AUTO_JOIN_DOMAINS`  | New users whose primary address is on one of `autoJoinDomains`, or a subdomain of one. |

Auto-join applies once, when the user is created; it never moves existing users. A user belongs to at most 25 groups, and auto-join past that is skipped.

### Know when a user signs up

- **In the flow.** `result.userCreated` is true on the flow that created the user.
- **By webhook or the security log.** `user.created` carries `detail.source`: `sign_in` for a sign-up by email, `social` for one through a social provider, `api` for `CreateUser`, and `import` for an import. See [Webhooks](https://emailauthn.com/docs/integrate/webhooks.md).
