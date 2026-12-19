# Email codes and links

With email sign-in, EmailAuthn emails the user a one-time code, a magic link, or both, and proving control of the mailbox signs them in. It is on in every new project, needs nothing from the user but an address, and is the method we recommend you keep: every other method can fall back to it, and a forgotten password or a lost passkey never locks a user out.

Each email belongs to a [flow](emailauthn://docs/concepts/flows.md). You start the flow with the user's address, EmailAuthn sends the email, and the user's code or link completes the flow with the user, a session, and its tokens.

## Presets

A preset decides what an email carries.

| Preset                       | The email holds                       | The user                                                     |
| ---------------------------- | ------------------------------------- | ------------------------------------------------------------ |
| `EMAIL_PRESET_CODE_AND_LINK` | A code first, with a link beneath it. | Types the code, or opens the link. Using either spends both. |
| `EMAIL_PRESET_CODE_ONLY`     | A code.                               | Reads it on any device and types it where they started.      |
| `EMAIL_PRESET_LINK_ONLY`     | A link.                               | Opens it.                                                    |

The project's default preset is `emailPreset` in the [sign-in policy](emailauthn://docs/sign-in/policy.md), on the **Sign-in methods** page: code and link unless you change it. A caller may choose another for one email with `sendEmail.preset`; `EMAIL_PRESET_UNSPECIFIED` means the project's default.

A code works wherever the user reads their mail. A link is one tap, but it signs in the browser that started the flow, so a user who reads mail on their phone and signs in on a laptop is asked to [approve](#opened-in-another-browser) instead. The default carries both, so either works.

A link needs a [redirect URI](#register-a-redirect-uri). Until the project has one, a code-and-link email goes out with the code only, and a link-only email fails with `REDIRECT_URI_NOT_ALLOWED`.

The flow's `factors` lists `AUTH_FACTOR_EMAIL_CODE`, `AUTH_FACTOR_EMAIL_LINK`, or both, from the preset of the email it sent, or of the project's default before it sends one.

## Send the email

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

The [abuse rules](emailauthn://docs/security/abuse-protection.md) run before every email: email domain rules, CAPTCHA for every caller but a secret key, and hourly limits per address and per IP address. A refusal is the same whether or not the address has a user.

## Submit the code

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

## Magic links

### Register a redirect URI

A link may only point at a URI you have registered on the project. Add them under **Redirect URIs** on the project's **API keys** page, or in the project's `redirectUris` through the management API.

- The URI is matched exactly, character for character.
- It must be `https`. `http` is accepted for `localhost`, `127.0.0.1`, `[::1]`, and `*.localhost`.
- It may carry a path and a query string. It may not carry a fragment or credentials.
- A project holds up to 50. The first is the default.

Each project has its own list. Register `http://localhost:3000/auth/callback` on the project you develop in, and your production URL on the project production uses. The same list holds the return URIs of [social sign-in](emailauthn://docs/sign-in/social.md).

### What a link looks like

The link is your redirect URI with a `token` query parameter:

```text
https://app.example.com/auth/callback?token=ea_lt_KCiyHX-vi0jbIy2O9-xFJqojCugZl7IcQlcJFwkRxd4
```

It goes straight to your page; EmailAuthn does not sit in between. Query parameters already on the redirect URI are kept. A `redirectUri` that is not registered fails with `REDIRECT_URI_NOT_ALLOWED`.

### Exchange the token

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
- **In the page or the app**, with a publishable key and the `flowToken` it kept. See [Browser and mobile apps](emailauthn://docs/integrate/browser-and-mobile.md).

The [sign-in component](emailauthn://docs/integrate/components.md) does this for you: placed on the page a link opens, it reads `token` from the address bar.

### Opened in another browser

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

The [sign-in component](emailauthn://docs/integrate/components.md) shows it as a question:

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

`confirmed` says the person agreed. Without it, `collect` fails with `CONFIRMATION_REQUIRED`, whichever key or token sends it, and no other response of a flow approved elsewhere carries the result. The question stops a stranger who starts a sign-in to their own account in someone's browser, then approves the link from their own mailbox. The [drop-in components](emailauthn://docs/integrate/components.md) ask it for you.

The result comes back once; a second `collect` fails with `FLOW_COMPLETED`. `GetFlow` never returns tokens.

`approval.approvable` is false for `FLOW_INTENT_REAUTHENTICATE`, `FLOW_INTENT_VERIFY_EMAIL`, and `FLOW_INTENT_CHANGE_EMAIL`, which complete only where they started: tell the person to open the link there or type the code. Approving one fails with `LINK_TOKEN_INVALID`.

## Resends, attempts, and expiry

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

## Which email each intent sends

Each email has a purpose, which picks its wording. You can change each purpose's copy and translations; see [Email design](emailauthn://docs/manage/email-design.md).

| Purpose          | Sent by                                                                                                          | Shape              |
| ---------------- | ---------------------------------------------------------------------------------------------------------------- | ------------------ |
| `sign_in`        | `FLOW_INTENT_SIGN_IN` for an address a user holds.                                                               | The preset.        |
| `sign_up`        | `FLOW_INTENT_SIGN_IN` for an address no user holds.                                                              | The preset.        |
| `reauthenticate` | `FLOW_INTENT_REAUTHENTICATE`, to the user's primary address.                                                     | The preset.        |
| `verify_email`   | `FLOW_INTENT_VERIFY_EMAIL` and `FLOW_INTENT_CHANGE_EMAIL`, to the new address.                                   | The preset.        |
| `reset_password` | `FLOW_INTENT_RESET_PASSWORD`, and a sign-in switched to a reset with `forgotPassword`.                           | The preset.        |
| `confirm_link`   | A [social sign-in](emailauthn://docs/sign-in/social.md) whose address the provider did not verify.     | Code only, always. |
| `invitation`     | `CreateUser` with `sendInvitation`. See [Sign-ups](emailauthn://docs/sign-in/sign-ups.md#invitations). | Link only, always. |

Two purposes have a fixed shape whatever the preset. `confirm_link` never carries a link, because a link would connect a sign-in method from whichever browser opened it. `invitation` carries a link to your own page and no code.

`FLOW_INTENT_VERIFY_EMAIL`, `FLOW_INTENT_CHANGE_EMAIL`, and `FLOW_INTENT_RESET_PASSWORD` always send their email at once. `FLOW_INTENT_SIGN_IN` and `FLOW_INTENT_REAUTHENTICATE` send it at once only when no other method is offered.

[Security notices](emailauthn://docs/security/notices.md) are separate emails, sent when an account changes.

## Deliver the credentials yourself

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

## Mail scanners and click tracking

- **Mail scanners open links.** Some email security products request every URL in a message. A request for your callback page spends nothing, and neither does an exchange without the flow's token. Make the exchange from the page once it has loaded, not from the bare request for the page.
- **Do not let your provider rewrite links.** EmailAuthn turns click and open tracking off for each message it sends through SendGrid, Mailgun, and Postmark. With Resend and Amazon SES, tracking is a setting on your domain or configuration set; leave click tracking off there. A rewritten link is a broken one.

## Forward the end user

When your backend calls `CreateFlow`, `AdvanceFlow`, or `VerifyEmailLink`, the connection EmailAuthn sees is your server's. Send the person's own address and agent in `endUserIpAddress` and `endUserAgent`. They feed the per-IP rate limits and are recorded on the session and in the security log, where you and the user can later tell one device from another, and they are what a link approval shows.

If you leave both out, a secret-key call records no address or agent, and the per-IP limits do not count it, so they cannot slow down an attacker who signs in through your server. A publishable-key call ignores both fields and records the connection's own.

## The hosted sign-in page

The hosted sign-in page, which a project serves as an [OpenID Connect](emailauthn://docs/integrate/openid-connect.md) provider, sends its links to a page of the instance itself, `{public URL}/auth/verify?token=…`. It needs no redirect URI, and `sendEmail.redirectUri` does not apply to it.

When one of its links is approved from another browser, the page asks the same question before it goes on:
