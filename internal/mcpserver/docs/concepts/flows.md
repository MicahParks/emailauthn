# Sign-in flows

A flow is one sign-in in progress. It has an intent (why it exists), a step (what it waits for), and a list of factors (what the client may submit now). The client submits one input at a time until the flow reaches `FLOW_STEP_DONE`, and the call that gets it there returns the result: the user, and for a sign-in a session with its tokens. A flow lives for 30 minutes.

Every way into a project drives the same flow: the product API's `FlowService`, the hosted sign-in page behind [OpenID Connect](emailauthn://docs/integrate/openid-connect.md), the [drop-in components](emailauthn://docs/integrate/components.md), and the dashboard's own sign-in. Every sign-in method is a factor of this one flow, so the rules on this page hold everywhere. [Sign in with the product API](emailauthn://docs/integrate/product-api.md) walks through driving one from your server.

## Start a flow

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

The response carries the `flow` and a `flowToken`. Send both on every later call for this flow; see [Binding](#binding).

| Field                              | Meaning                                                                                                                                                                                                                                                                                                                                                                                                        |
| ---------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `intent`                           | Required. Why the flow exists. See [Intents](#intents).                                                                                                                                                                                                                                                                                                                                                        |
| `email`                            | Identifies the address at once, as the `identify` input would. Required for `FLOW_INTENT_VERIFY_EMAIL`, `FLOW_INTENT_CHANGE_EMAIL`, and `FLOW_INTENT_RESET_PASSWORD`, and refused with `INVALID_ARGUMENT` for `REAUTHENTICATE`, whose email goes to the user's primary address, and `LINK_IDENTITY`. Lowercased; anything that is not one well-formed address with a dotted domain fails with `EMAIL_INVALID`. |
| `sendEmail`                        | Sends the email at once, with its `preset`, `delivery`, `redirectUri`, and `locale`. Without it, an email goes at once only when email is the only first factor offered, and always for `VERIFY_EMAIL`, `CHANGE_EMAIL`, and `RESET_PASSWORD`. A `SIGN_IN` that sends it while email sign-in is off fails with `FACTOR_NOT_ENABLED`, and a `LINK_IDENTITY` with `INVALID_ARGUMENT`.                             |
| `user`, `session`                  | The user and the session the flow acts on. `REAUTHENTICATE` needs both. On `VERIFY_EMAIL` and `CHANGE_EMAIL`, `session` says the user is signed in, which matters for [an account that has never proven an address](emailauthn://docs/concepts/users.md#until-the-address-is-proven). Secret key only; a user's access token implies its own.                                                        |
| `minAal`                           | `REAUTHENTICATE` only: 1 or 2. See [Intents](#intents).                                                                                                                                                                                                                                                                                                                                                        |
| `locale`                           | The language of the flow's emails, a BCP 47 tag such as `fr` or `pt-BR`. Defaults to `en`.                                                                                                                                                                                                                                                                                                                     |
| `captchaToken`                     | The CAPTCHA response, when the project requires one of untrusted callers. It may instead ride on the first `AdvanceFlow` that sends an email or checks a password.                                                                                                                                                                                                                                             |
| `skipSession`                      | Complete without a session. Secret key only. See [Complete without a session](#complete-without-a-session).                                                                                                                                                                                                                                                                                                    |
| `endUserIpAddress`, `endUserAgent` | The person signing in, forwarded by your server. Secret key only; every other caller is recorded with the connection's own.                                                                                                                                                                                                                                                                                    |
| `requestId`                        | Makes a retried call safe. Secret key only. See [Retrying safely](#retrying-safely).                                                                                                                                                                                                                                                                                                                           |
| `offerEnrollment`                  | The client can show the optional offer to add a passkey at the end of a sign-in. The components set it. Without it the flow offers nothing optional, though a required enrollment still comes.                                                                                                                                                                                                                 |

## Intents

| Intent                       | Who may start it                                                                                                                          | What it does                                                                                                                                                                                                                                                                                                                                                                                    |
| ---------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `FLOW_INTENT_SIGN_IN`        | A secret or publishable key.                                                                                                              | Signs a user in by any of their addresses, a passkey, or a social account. Creates the user when the address is new and sign-ups are on. Ends with a session.                                                                                                                                                                                                                                   |
| `FLOW_INTENT_RESET_PASSWORD` | A secret or publishable key. Needs passwords on, else `FACTOR_NOT_ENABLED`.                                                               | Proves control of `email`, asks the user's second factor when they hold one, then takes a new password. Ends with a session. Never creates a user.                                                                                                                                                                                                                                              |
| `FLOW_INTENT_REAUTHENTICATE` | The user's access token, or a secret key with `user` and `session`.                                                                       | Proves again who a signed-in user is. Updates the session's `authTime`, `amr`, and `aal`, and returns a new access token. It keeps the session and its refresh token.                                                                                                                                                                                                                           |
| `FLOW_INTENT_VERIFY_EMAIL`   | The user's access token after a recent sign-in, or a secret key with `user`.                                                              | Emails `email` at once and, once proven, adds it to the user, or marks it verified if they have it. Adding one fails with `ONE_EMAIL_PER_USER` in a project that allows [one address per user](emailauthn://docs/concepts/users.md#one-address-or-several). Never creates a user or a session. A user holds at most 3 open `VERIFY_EMAIL` flows; a fourth fails with `LIMIT_REACHED`. |
| `FLOW_INTENT_CHANGE_EMAIL`   | The user's access token after a recent sign-in, or a secret key with `user`.                                                              | Emails `email` at once and, once proven, puts it in place of the user's primary address, which is removed, and told when the project sends [security notices](emailauthn://docs/security/notices.md). Never creates a user or a session. A user has one open at a time; starting another cancels it.                                                                                  |
| `FLOW_INTENT_LINK_IDENTITY`  | The user's access token after a recent sign-in, or a secret key with `user`. Needs an enabled social provider, else `FACTOR_NOT_ENABLED`. | Links an account at a social provider to the user. Never creates a user or a session. See [Social sign-in](emailauthn://docs/sign-in/social.md).                                                                                                                                                                                                                                      |

A sign-in becomes a reset in place when the user sends `forgotPassword`: the flow's `intent` changes to `FLOW_INTENT_RESET_PASSWORD` and keeps its name and token.

A user's access token that asks for a `SIGN_IN` flow fails with `PERMISSION_DENIED`, and one that is not recent enough for `VERIFY_EMAIL`, `CHANGE_EMAIL`, or `LINK_IDENTITY` fails with `REAUTHENTICATION_REQUIRED`. See [Multi-factor authentication](emailauthn://docs/sign-in/mfa.md) for the step-up round trip.

`REAUTHENTICATE` asks for the user's highest assurance level: a second factor whenever the user holds one the project's policy counts. `minAal: 2` asks for the user's second factor even while the policy's `mfa` is off; a user with no second factor still completes at level 1, so when an action needs level 2, check `aal` on the session the result returns.

## Steps

`SIGN_IN` and `RESET_PASSWORD` start at `FLOW_STEP_IDENTIFY`; the others start at `FLOW_STEP_FIRST_FACTOR`, already holding their address. `CreateFlow` with `email` moves a flow past `IDENTIFY` at once.

| Step                      | The flow waits for                                                                                                                                                                                                    |
| ------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `FLOW_STEP_IDENTIFY`      | An address (`identify`), a passkey (`passkeyAssertion`, a discoverable sign-in that needs no address), or a social provider (`startSocial`).                                                                          |
| `FLOW_STEP_FIRST_FACTOR`  | Proof for the identified address: the emailed code or link, a password, or a passkey. A social provider may still be chosen here.                                                                                     |
| `FLOW_STEP_CONFIRM_EMAIL` | A code emailed to a social account's address, before that account links to a user or creates one. `pendingSocialProvider` names the provider. When the link is refused, the flow takes nothing more: start a new one. |
| `FLOW_STEP_NEW_PASSWORD`  | A new password. `passwordChangeReason` says why: `RESET`, `SIGN_UP`, `REQUIRED`, or `BREACHED`.                                                                                                                       |
| `FLOW_STEP_SECOND_FACTOR` | An authenticator code, a recovery code, or a passkey.                                                                                                                                                                 |
| `FLOW_STEP_ENROLL`        | A factor to enroll. `enrollment.required` says whether it is required; `enrollment.factors` lists what may be enrolled.                                                                                               |
| `FLOW_STEP_DONE`          | Nothing. The flow completed.                                                                                                                                                                                          |

### How a flow moves

After the first factor passes, the flow takes these steps in order, skipping any that do not apply:

1. **A password at sign-up.** A new user goes to `NEW_PASSWORD` when the policy asks for a password at sign-up. `skippable` is true when the policy makes it optional.
2. **The second factor.** The flow needs assurance level 2 when the policy requires multi-factor authentication, or when the user holds a second factor that counts and the policy makes it optional. A reset asks for a held second factor whatever the mode. The flow goes to `SECOND_FACTOR` when the user holds one, or to `ENROLL` when the policy requires one and the user has none.
3. **A password that must change.** `NEW_PASSWORD` for a reset, or when the user's stored password was marked to change or found in a breach.
4. **The passkey offer.** An optional `ENROLL` that offers a passkey, when the flow was started with `offerEnrollment`, passkeys and the policy's enrollment prompt are on, the intent is `SIGN_IN` or `RESET_PASSWORD`, and the user has no passkey and never declined the offer. `skip` declines it for good.
5. **`DONE`.**

So a reset asks for the second factor before the new password: control of a mailbox alone never sets a password for an account that has one, unless the account has [never proven an address](emailauthn://docs/concepts/users.md#until-the-address-is-proven). A passkey that verified the user can pass the second factor on its own, when the policy allows it. `VERIFY_EMAIL`, `CHANGE_EMAIL`, and `LINK_IDENTITY` go straight to `DONE` once their proof passes. With passwords, passkeys, and authenticator apps all off, every flow goes from the email proof to `DONE`.

## The flow

Every response carries the flow. Read `step` and `factors` to decide what to show.

| Field                      | Meaning                                                                                                                                                                                                                                                                    |
| -------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `name`                     | `projects/{project}/flows/{flow}`.                                                                                                                                                                                                                                         |
| `intent`, `state`, `step`  | Why it exists, whether it is still active, and what it waits for.                                                                                                                                                                                                          |
| `createTime`, `expireTime` | `expireTime` is 30 minutes after `createTime`.                                                                                                                                                                                                                             |
| `email`                    | The address entered at `IDENTIFY` or being verified, echoed. It never says whether the address has a user.                                                                                                                                                                 |
| `factors`                  | What the client may submit now, as `AuthFactor` values: `AUTH_FACTOR_EMAIL_CODE`, `AUTH_FACTOR_EMAIL_LINK`, `AUTH_FACTOR_PASSWORD`, `AUTH_FACTOR_PASSKEY`, `AUTH_FACTOR_SOCIAL`, `AUTH_FACTOR_TOTP`, `AUTH_FACTOR_RECOVERY_CODE`. Empty once the flow is no longer active. |
| `emailChallenge`           | The current email, once one was sent: its `preset`, `codeLength`, `expireTime`, `remainingAttempts`, and the earliest `resendTime`.                                                                                                                                        |
| `passkeyRequestOptions`    | JSON for `navigator.credentials.get()`, set when `AUTH_FACTOR_PASSKEY` is in `factors`. At `IDENTIFY` it suits conditional mediation (passkey autofill).                                                                                                                   |
| `passkeyCreationOptions`   | JSON for `navigator.credentials.create()`, after `beginPasskeyRegistration` at `ENROLL`.                                                                                                                                                                                   |
| `enrollment`               | At `ENROLL`: `required`, and the `factors` that may be enrolled.                                                                                                                                                                                                           |
| `requiredAal`, `amr`       | The assurance level the flow must reach (2 means a second factor), and the methods satisfied so far.                                                                                                                                                                       |
| `remainingAttempts`        | Failed submissions left before the flow fails.                                                                                                                                                                                                                             |
| `pendingSocialProvider`    | At `CONFIRM_EMAIL`: the provider whose account waits.                                                                                                                                                                                                                      |
| `passwordChangeReason`     | At `NEW_PASSWORD`: why.                                                                                                                                                                                                                                                    |
| `skippable`                | At `NEW_PASSWORD` or `ENROLL`: whether `skip` is accepted.                                                                                                                                                                                                                 |
| `captchaRequired`          | The project requires a CAPTCHA of this caller and the flow has not passed one.                                                                                                                                                                                             |
| `approvedElsewhere`        | Another browser approved the emailed link. Ask the person here to continue as `email` before anything else: the result comes only from a confirmed [`collect`](#collect).                                                                                                  |

Until a first factor passes, `factors` follows the project's sign-in policy and the step alone, never the user: it shows what the sign-in page should offer, not what this person has. At `IDENTIFY`, the email and password factors need an `identify` input first, while a passkey or a social provider can start right there.

## Inputs

`AdvanceFlow` submits one input to the current step:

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

| Input                      | Accepted at                                                               | What it does                                                                                                                                                          |
| -------------------------- | ------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `identify`                 | `IDENTIFY`                                                                | `{ "email": "…" }`. Identifies the address and moves to `FIRST_FACTOR`, sending the email when email is the only first factor offered.                                |
| `sendEmail`                | `FIRST_FACTOR`, `CONFIRM_EMAIL` until the account is confirmed or refused | Sends or resends the email, with the options `CreateFlow` takes. See [Email codes and links](emailauthn://docs/sign-in/email.md).                           |
| `emailCode`                | `FIRST_FACTOR`, `CONFIRM_EMAIL` until the account is confirmed or refused | The code from the email. A magic link goes to `VerifyEmailLink` instead.                                                                                              |
| `password`                 | `FIRST_FACTOR`                                                            | The user's password. See [Passwords](emailauthn://docs/sign-in/passwords.md).                                                                               |
| `passkeyAssertion`         | `IDENTIFY`, `FIRST_FACTOR`, `SECOND_FACTOR`                               | `PublicKeyCredential.toJSON()` from `navigator.credentials.get()`, as a JSON string. See [Passkeys](emailauthn://docs/sign-in/passkeys.md).                 |
| `startSocial`              | `IDENTIFY`, `FIRST_FACTOR`                                                | `{ "provider": "google", "returnUri": "…" }`. The response carries `authorizationUri`; send the browser there.                                                        |
| `socialResult`             | `IDENTIFY`, `FIRST_FACTOR`, after `startSocial`                           | The `flow_result` query parameter the return URI received. Another first factor that passes first ends the round trip.                                                |
| `totpCode`                 | `SECOND_FACTOR`                                                           | A code from the user's authenticator app.                                                                                                                             |
| `recoveryCode`             | `SECOND_FACTOR`                                                           | One of the user's recovery codes.                                                                                                                                     |
| `newPassword`              | `NEW_PASSWORD`                                                            | The new password.                                                                                                                                                     |
| `beginTotpEnrollment`      | `ENROLL`                                                                  | `{}`. The response carries `totpEnrollment`: the secret, the `otpauthUri` to show as a QR code, and its `expireTime`.                                                 |
| `confirmTotpEnrollment`    | `ENROLL`                                                                  | A code from the newly added authenticator app. The response carries `recoveryCodes` when these are the user's first.                                                  |
| `beginPasskeyRegistration` | `ENROLL`                                                                  | `{}`. The flow then carries `passkeyCreationOptions`.                                                                                                                 |
| `passkeyRegistration`      | `ENROLL`                                                                  | `{ "credential": "…", "displayName": "…" }`: `PublicKeyCredential.toJSON()` from `navigator.credentials.create()` as a JSON string, and an optional name.             |
| `skip`                     | `NEW_PASSWORD`, `ENROLL`                                                  | `{}`. Declines a step whose `skippable` is true.                                                                                                                      |
| `forgotPassword`           | `FIRST_FACTOR` of `SIGN_IN`                                               | `{}`. Turns the flow into a reset and emails the identified address. For an address with no user, nothing is sent. Needs passwords on.                                |
| `restart`                  | `IDENTIFY`, `FIRST_FACTOR` of `SIGN_IN`                                   | `{}`. Back to `IDENTIFY` to enter another address, accepted until something is proven. The earlier email stops working, and a CAPTCHA the flow passed is asked again. |
| `cancel`                   | Any step before `DONE`                                                    | `{}`. Ends the flow as `FLOW_STATE_CANCELLED`.                                                                                                                        |

`collect` sits beside `input` rather than inside it; see [The result](#the-result). An input that does not fit the current step fails with `FLOW_STEP_INVALID`, and one for a method the policy does not enable with `FACTOR_NOT_ENABLED`.

A request that answers a second factor with an authenticator code:

```json
{
  "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
  "flowToken": "ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0...",
  "input": {
    "totpCode": "492039"
  }
}
```

The response carries the updated `flow`, and as the input calls for it: `result`, `totpEnrollment`, `recoveryCodes` (shown once, never again), `authorizationUri`, or the `code` and `link` of an email you [deliver yourself](#deliver-the-credentials-yourself).

## Emails

A flow has one live email at a time. Each `sendEmail` replaces the one before, whose code and link stop working, and a resend within 30 seconds of the last fails with `RATE_LIMITED`. A code and a link from one email are spent together. `RESET_PASSWORD`, `REAUTHENTICATE`, `VERIFY_EMAIL`, and `CHANGE_EMAIL` always offer email, even when email sign-in is off in the policy. Turning email sign-in off also stops the codes and links already sent for a `SIGN_IN`. [Email codes and links](emailauthn://docs/sign-in/email.md) covers links, a link opened in another browser, and the email's lifetime and attempts.

### Presets

| Preset                       | The email carries               | `factors`                                          |
| ---------------------------- | ------------------------------- | -------------------------------------------------- |
| `EMAIL_PRESET_CODE_AND_LINK` | A code, with a link beneath it. | `AUTH_FACTOR_EMAIL_CODE`, `AUTH_FACTOR_EMAIL_LINK` |
| `EMAIL_PRESET_CODE_ONLY`     | A code.                         | `AUTH_FACTOR_EMAIL_CODE`                           |
| `EMAIL_PRESET_LINK_ONLY`     | A link.                         | `AUTH_FACTOR_EMAIL_LINK`                           |

`sendEmail.preset` chooses; without it, the project's default preset applies. A link needs a redirect URI: `sendEmail.redirectUri`, which must be registered on the project exactly as sent, else the project's first registered redirect URI. Send it again on a resend. With none at all, a code-and-link email goes out with the code only, and a link-only email fails with `REDIRECT_URI_NOT_ALLOWED`. The email at `CONFIRM_EMAIL` always carries a code only.

### Purposes

Each email has a purpose, and each purpose has its own text, which a project can change on its **Email design** page ([Email design](emailauthn://docs/manage/email-design.md)).

| Purpose                        | Sent by                                                                                                                                            |
| ------------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------- |
| `EMAIL_PURPOSE_SIGN_IN`        | A `SIGN_IN` flow, to an address a user has.                                                                                                        |
| `EMAIL_PURPOSE_SIGN_UP`        | A `SIGN_IN` flow, to an address no user has.                                                                                                       |
| `EMAIL_PURPOSE_RESET_PASSWORD` | A `RESET_PASSWORD` flow, including one that began as a sign-in and took `forgotPassword`.                                                          |
| `EMAIL_PURPOSE_REAUTHENTICATE` | A `REAUTHENTICATE` flow.                                                                                                                           |
| `EMAIL_PURPOSE_VERIFY_EMAIL`   | A `VERIFY_EMAIL` or `CHANGE_EMAIL` flow, to the new address.                                                                                       |
| `EMAIL_PURPOSE_CONFIRM_LINK`   | `CONFIRM_EMAIL`, before a social account links. Code only.                                                                                         |
| `EMAIL_PURPOSE_INVITATION`     | `CreateUser` with `sendInvitation`, not a flow. Link only. See [Users and addresses](emailauthn://docs/concepts/users.md#create-a-user). |

## Binding

A flow belongs to the backend or browser that started it, and nobody else can advance it.

- **The flow token.** `CreateFlow` returns a `flowToken` that starts with `ea_ft_`. Send it with every `GetFlow`, `AdvanceFlow`, and `VerifyEmailLink` for the flow. A missing or wrong token fails with `FLOW_TOKEN_INVALID`, the same answer as a flow that does not exist, so a guessed name learns nothing. The instance stores no copy of the token, and a [retried](#retrying-safely) `CreateFlow` returns it again.
- **A secret key may leave it out.** On `GetFlow` and `AdvanceFlow` the secret key alone is enough. On `VerifyEmailLink` your server names the flow it kept for this browser in `flow` instead. A secret key's `flowToken` is ignored there, so a link verified without `flow` is treated as opened in another browser.
- **The binding cookie.** The hosted sign-in page and the dashboard bind their flows to the browser with an `HttpOnly`, `SameSite=Lax` cookie instead of a token: `__Host-flow` on an instance served over HTTPS, `flow` on plain HTTP.
- **One front door.** A flow answers only where it started: a flow started with the product API cannot be continued on the hosted page, and the reverse.

Each `AdvanceFlow` locks the flow while it runs, so two tabs cannot both spend one step. A magic link opened in a browser that does not hold the flow spends nothing until that person approves or denies it; see [Email codes and links](emailauthn://docs/sign-in/email.md).

## The result

The call that moves a flow to `DONE` returns `result`, once, unless its link was approved from another browser; then only [`collect`](#collect) returns it:

| Intent                                          | `result` holds                                                                                                                                         |
| ----------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `SIGN_IN`, `RESET_PASSWORD`                     | `user`, `userCreated` (true when this flow created the user), and a new `session` with its `accessToken`, `accessTokenExpireTime`, and `refreshToken`. |
| `REAUTHENTICATE`                                | `user`, the updated `session`, and a new `accessToken`. `refreshToken` is empty: the session keeps the one it has.                                     |
| `VERIFY_EMAIL`, `CHANGE_EMAIL`, `LINK_IDENTITY` | `user`.                                                                                                                                                |
| Any, with `skipSession`                         | `user` and `userCreated`.                                                                                                                              |

The user in a result carries its [credential summary](emailauthn://docs/concepts/users.md#credentials) and never `metadata` unless the caller holds the secret key. [Sessions](emailauthn://docs/concepts/sessions.md) covers the tokens. `GetFlow` never returns a result or tokens.

### Collect

When a magic link is approved from another browser, the result waits for the browser that started the flow. That browser's next `GetFlow` shows the step the approval reached, with `approvedElsewhere` set. It asks the person to continue as the flow's `email`, goes on with any step left, such as a second factor, and once the flow is `FLOW_STATE_COMPLETED`, sends `collect` with `confirmed` to take the result:

```json
{
  "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
  "flowToken": "ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0...",
  "collect": { "confirmed": true }
}
```

A result is taken once. A second `collect`, or one on a flow whose result was returned already, fails with `FLOW_COMPLETED`; one without `confirmed` fails with `CONFIRMATION_REQUIRED`; one on a flow that is not done fails with `FLOW_STEP_INVALID`. It also fails once the flow's 30 minutes have passed or the flow was cancelled (`FLOW_EXPIRED`), or when the session it made was revoked (`SESSION_REVOKED`).

## States, expiry, and attempts

| State                  | Meaning                                                                                                                                                                                                                                               |
| ---------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `FLOW_STATE_ACTIVE`    | Waiting for the step in `step`.                                                                                                                                                                                                                       |
| `FLOW_STATE_COMPLETED` | Done. It accepts nothing but `collect`.                                                                                                                                                                                                               |
| `FLOW_STATE_FAILED`    | It ran out of failed submissions.                                                                                                                                                                                                                     |
| `FLOW_STATE_EXPIRED`   | Its 30 minutes passed before it completed.                                                                                                                                                                                                            |
| `FLOW_STATE_CANCELLED` | It was cancelled, its magic link was denied from another browser, or the user's access ended first: every session revoked, the user blocked, or the password changed, reset, or removed. A sign-in or reset that has proven nothing yet stays active. |

**Get a flow** `POST /emailauthn.v1.FlowService/GetFlow`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.FlowService/GetFlow \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
    "flowToken": "ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0..."
  }'
```

Go:

```go
request := emailauthnv1.GetFlowRequest_builder{
	Name:      proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9"),
	FlowToken: proto.String("ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0..."),
}.Build()
response, err := client.Flows.GetFlow(ctx, request)
if err != nil {
	return err
}
state, step := response.GetFlow().GetState(), response.GetFlow().GetStep()
```

TypeScript:

```typescript
const { flow } = await client.flows.getFlow({
  name: "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
  flowToken: "ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0...",
});
console.log(flow?.state, flow?.step);
```

Python:

```python
from emailauthn.v1.flow_service_pb import GetFlowRequest

response = client.flows.get_flow(
    GetFlowRequest(
        name="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
        flow_token="ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0...",
    )
)
state, step = response.flow.state, response.flow.step
```

Kotlin:

```kotlin
import com.emailauthn.v1.getFlowRequest

val flow = emailAuthn.flows.getFlow(
    getFlowRequest {
        name = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9"
        flowToken = "ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0..."
    },
).getOrThrow().flow
println(flow.state)
```

Swift:

```swift
let flow = try await emailauthn.flows.getFlow(
    request: .with {
        $0.name = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9"
        $0.flowToken = "ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0..."
    }
).result.get().flow
print(flow.state, flow.step)
```

Dart:

```dart
final response = await client.flows.getFlow(
  GetFlowRequest(
    name: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9',
    flowToken: 'ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0...',
  ),
);
print(response.flow.state);
```

Rust:

```rust
let response = client
    .flows
    .get_flow(
        v1::GetFlowRequest::default()
            .with_name("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9")
            .with_flow_token("ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0..."),
    )
    .await?
    .into_owned();
let flow = response.flow;
```

- **Expiry.** A flow expires 30 minutes after `CreateFlow`. Its emails expire with it at the latest; their own lifetime is a project setting, 10 minutes by default.
- **Failed submissions.** 10 per flow. A wrong email code, password, authenticator code, recovery code, or passkey spends one, and `remainingAttempts` counts down. The submission that spends the last fails the flow with `FLOW_FAILED`. Each email also allows a number of wrong codes of its own, 5 by default.
- **Throttles.** Failed submissions also count toward per-factor lockouts and an hourly limit per IP address, which outlast any one flow. See [Abuse protection](emailauthn://docs/security/abuse-protection.md).

A flow is deleted a day after it expires.

## Retrying safely

Set `requestId` on `CreateFlow` to a value you generate once per sign-in attempt, such as a UUID, up to 128 characters. If a call with the same ID reaches the same project again, the instance returns the first call's flow and token and sends no second email. It needs a secret key.

The repeat does not carry `code` or `link` again, because the instance does not keep them in readable form. If you deliver credentials yourself and lose the first response, start a new flow with a new ID.

## Complete without a session

Set `skipSession` on `CreateFlow` to prove the user without creating a session. The `result` then holds `user` and `userCreated`, and no session or tokens. It needs a secret key. Use it when your backend keeps its own sessions.

```json
{
  "intent": "FLOW_INTENT_SIGN_IN",
  "email": "ada@example.com",
  "skipSession": true
}
```

## Trusted and untrusted callers

What a caller may ask for, and what it is told, depends on its credential.

|                                                       | Secret key                                      | A user's access token                                             | Publishable key, hosted page                                      |
| ----------------------------------------------------- | ----------------------------------------------- | ----------------------------------------------------------------- | ----------------------------------------------------------------- |
| Intents                                               | all                                             | `REAUTHENTICATE`, `VERIFY_EMAIL`, `CHANGE_EMAIL`, `LINK_IDENTITY` | `SIGN_IN`, `RESET_PASSWORD`                                       |
| An address that cannot sign in                        | the reason                                      | an inert flow                                                     | an [inert flow](#addresses-that-cannot-sign-in)                   |
| `user`, `session`                                     | may name any                                    | its own, implied                                                  | `SECRET_KEY_REQUIRED`                                             |
| `skipSession`, `requestId`, `EMAIL_DELIVERY_RETURNED` | allowed                                         | `SECRET_KEY_REQUIRED`                                             | `SECRET_KEY_REQUIRED`                                             |
| Flow token                                            | may leave it out                                | required                                                          | required (the cookie on the hosted page)                          |
| IP address and user agent                             | forwarded in `endUserIpAddress`, `endUserAgent` | the connection's                                                  | the connection's                                                  |
| CAPTCHA                                               | never asked                                     | before the first email or password, when the project requires one | before the first email or password, when the project requires one |
| An email provider failure                             | `EMAIL_SEND_FAILED` with the provider's words   | answered as sent                                                  | answered as sent                                                  |

[API keys](emailauthn://docs/concepts/api-keys.md) lists the methods each credential may call.

### Deliver the credentials yourself

With `sendEmail.delivery` set to `EMAIL_DELIVERY_RETURNED`, the instance sends nothing and the response carries the email's `code` and full `link`. You deliver them yourself: in your own email, by SMS, or into an automated test. It needs a secret key, on `CreateFlow` or on an `AdvanceFlow` that sends an email.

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

## Addresses that cannot sign in

An address cannot sign in when its user is blocked, when no user has it and sign-ups are off, or when it is on the project's [suppression list](emailauthn://docs/manage/email-providers.md). A reset for an address no user has is the same. The suppression list is read again at each email.

**A secret key gets the reason**: `USER_BLOCKED`, `SIGN_UPS_DISABLED`, `EMAIL_SUPPRESSED`, or `NOT_FOUND` for a reset. Your backend decides what to tell the person.

**Every other caller gets an inert flow.** It looks like any other: a name, a token, the same step and factors, an email challenge with a full count of attempts. No email is sent, and every proof is wrong: each code fails with `CODE_INCORRECT`, each password with `PASSWORD_INCORRECT`, and each passkey with `PASSKEY_INVALID`, with the same countdown as a real flow. Its magic link would be `LINK_TOKEN_INVALID`, but none is sent.

This is deliberate. A publishable key is public, so anyone can call `CreateFlow` with it. If the answer differed for an address that has an account, is blocked, or bounced, the API would tell a stranger which is which.

What a publishable caller can learn:

- Before a first factor passes, the flow depends only on the project's policy and what the caller typed. `factors` never reflects the user, and a second-factor input fails the same way for every address.
- After a first factor passes, the caller has proven control of the address or knowledge of the password, so the flow shows that user's next steps: which second factors they hold, and whether a password must change.
- A completed sign-in returns the user without `metadata`.

Show the same "check your email" screen whether or not a message was sent, and never treat a successful `CreateFlow` from a publishable key as proof that the address can sign in. [Threat model](emailauthn://docs/security/threat-model.md) covers the rest of what an untrusted caller can and cannot see.

## Errors

| Reason                                                                                                 | Meaning                                                                                                      | What to do                                                                       |
| ------------------------------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------ | -------------------------------------------------------------------------------- |
| `FLOW_TOKEN_INVALID`                                                                                   | `flowToken` is missing or another flow's, or no flow has that name in this project.                          | Send the token `CreateFlow` returned, or start again.                            |
| `FLOW_STEP_INVALID`                                                                                    | The input does not fit the current step.                                                                     | Read `step` and `factors` with `GetFlow`.                                        |
| `FACTOR_NOT_ENABLED`                                                                                   | The policy does not enable the method.                                                                       | Offer only what `factors` lists.                                                 |
| `FLOW_EXPIRED`                                                                                         | Past its 30 minutes, or cancelled, as revoking every session does.                                           | Start a new flow.                                                                |
| `USER_BLOCKED`                                                                                         | The user was blocked after the flow passed its first factor.                                                 | Tell the person to contact you; a new flow would not help.                       |
| `FLOW_FAILED`                                                                                          | Out of failed submissions.                                                                                   | Start a new flow.                                                                |
| `FLOW_COMPLETED`                                                                                       | Already done, or its result already taken.                                                                   | Nothing to redo.                                                                 |
| `CONFIRMATION_REQUIRED`                                                                                | A `collect` without `confirmed`.                                                                             | Ask the person to continue as the flow's `email`, then send it with `confirmed`. |
| `CODE_INCORRECT`, `PASSWORD_INCORRECT`, `TOTP_INCORRECT`, `RECOVERY_CODE_INCORRECT`, `PASSKEY_INVALID` | The proof was wrong. One attempt is spent.                                                                   | Let the person try again while `remainingAttempts` lasts.                        |
| `CHALLENGE_EXPIRED`, `CHALLENGE_FAILED`                                                                | The email expired, was replaced, or ran out of wrong codes.                                                  | Send a new one with `sendEmail`.                                                 |
| `TOO_MANY_ATTEMPTS`                                                                                    | A lockout holds this factor.                                                                                 | Wait the `retryDelay`, or use another method.                                    |
| `RATE_LIMITED`                                                                                         | A resend within 30 seconds, an hourly email limit, or the hourly limit of failed proofs from one IP address. | Wait the `retryDelay`.                                                           |
| `LIMIT_REACHED`                                                                                        | A fourth open `VERIFY_EMAIL` flow, or an 11th address.                                                       | Finish or let the open flows expire.                                             |
| `ONE_EMAIL_PER_USER`                                                                                   | A `VERIFY_EMAIL` flow for a second address, in a project that allows one per user.                           | Start a `CHANGE_EMAIL` flow.                                                     |
| `REAUTHENTICATION_REQUIRED`                                                                            | A user's access token is not recent enough.                                                                  | Run `REAUTHENTICATE`, then retry.                                                |

[Errors](emailauthn://docs/reference/errors.md) lists every reason.
