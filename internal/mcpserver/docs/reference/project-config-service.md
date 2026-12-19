# ProjectConfigService

What a sign-in page renders for a project: its factors, branding, and CAPTCHA. Publishable key, secret key, or a user's access token.

Each method is a `POST` to `{base}/emailauthn.v1.ProjectConfigService/{Method}` with a JSON body; `{base}` is your instance's public URL plus `/api`, such as `https://auth.example.com/api`. Fields are listed by their JSON names. [API overview](emailauthn://docs/reference.md) covers authentication, types, and pagination; [Errors](emailauthn://docs/reference/errors.md) lists every reason a call can fail with.

---

## GetProjectConfig

`POST /emailauthn.v1.ProjectConfigService/GetProjectConfig`

Secret or publishable key, or a user's access token. [AIP-131](https://google.aip.dev/131).

Accepts a secret key, a publishable key, or a user's access token.

### Request

No fields.

### Response

- `projectConfig` (ProjectConfig): See [ProjectConfig](emailauthn://docs/reference/project-config-service.md#project-config).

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

---

## ProjectConfig

What a sign-in page needs to render: methods, branding, CAPTCHA. Public; never about a user.

- `name` (string · output only): `projects/{project}/projectConfig`.
- `productName` (string)
- `brandColor` (string): `#rrggbb`.
- `brandTextColor` (string): The text color that reads on `brand_color`.
- `logoUri` (string)
- `logoDarkUri` (string)
- `iconUri` (string): A square icon for favicons; empty when none was uploaded.
- `firstFactors` (list of AuthFactor): Enabled first factors: EMAIL_CODE and EMAIL_LINK per the preset, PASSWORD, PASSKEY, SOCIAL. See [AuthFactor](emailauthn://docs/reference/flow-service.md#auth-factor).
- `emailPreset` (EmailPreset): See [EmailPreset](emailauthn://docs/reference/flow-service.md#email-preset).
- `password` (PasswordRules): See [PasswordRules](emailauthn://docs/reference/project-config-service.md#password-rules).
- `passkeys` (PasskeyConfig): See [PasskeyConfig](emailauthn://docs/reference/project-config-service.md#passkey-config).
- `socialProviders` (list of SocialProviderSummary): See [SocialProviderSummary](emailauthn://docs/reference/project-config-service.md#social-provider-summary).
- `mfa` (MfaMode): See [MfaMode](emailauthn://docs/reference/project-config-service.md#mfa-mode).
- `secondFactors` (list of AuthFactor): Factors that may be a second factor: TOTP, PASSKEY, and RECOVERY_CODE. See [AuthFactor](emailauthn://docs/reference/flow-service.md#auth-factor).
- `signUpsEnabled` (bool)
- `captcha` (CaptchaConfig): See [CaptchaConfig](emailauthn://docs/reference/project-config-service.md#captcha-config).
- `links` (ProjectLinks): See [ProjectLinks](emailauthn://docs/reference/project-config-service.md#project-links).
- `locales` (list of string): BCP 47 tags the hosted page and emails are written in.
- `reauthenticationWindow` (Duration): How recent a sign-in sensitive self-service needs.
- `oneEmailPerUser` (bool): A user has exactly one address, changed with a CHANGE_EMAIL flow.

---

## PasswordRules

- `minLength` (int32)
- `maxLength` (int32)

---

## PasskeyConfig

- `enabled` (bool)
- `rpId` (string)

---

## SocialProviderSummary

- `id` (string): Such as `google`.
- `kind` (SocialProviderKind): See [SocialProviderKind](emailauthn://docs/reference/social-identity-service.md#social-provider-kind).
- `displayName` (string): The button's label.

---

## CaptchaConfig

- `provider` (CaptchaProvider): See [CaptchaProvider](emailauthn://docs/reference/flow-service.md#captcha-provider).
- `siteKey` (string)

---

## ProjectLinks

- `termsUri` (string)
- `privacyUri` (string)
- `supportUri` (string)

---

## MfaMode

| Value                  | Meaning                                                          |
| ---------------------- | ---------------------------------------------------------------- |
| `MFA_MODE_UNSPECIFIED` |                                                                  |
| `MFA_MODE_OFF`         |                                                                  |
| `MFA_MODE_OPTIONAL`    | Users who enrolled a second factor must use it.                  |
| `MFA_MODE_REQUIRED`    | Every user must, and enrolls one at sign-in when they have none. |
