# Sign in with the product API

In this integration your server makes every EmailAuthn call with a secret key, and the browser or app talks only to your server. Your server starts a [sign-in flow](emailauthn://docs/concepts/flows.md), reads what it asks for next, and submits what the person enters, until the flow returns the user and a session. Use it whenever you have a backend and want to draw your own sign-in screens.

If you would rather not draw them, the [drop-in components](emailauthn://docs/integrate/components.md) render every step in the browser with a publishable key.

The examples are in curl and in the language of each [SDK](emailauthn://docs/sdks.md): every call on this page also works as plain HTTP.

## Set up

Create a secret key on the project's **API keys** page and give it to your server as `EMAILAUTHN_API_KEY`. Until the project has an email provider, nothing is sent: each email is captured in the project's **Email log**, with its code and link.

**Create a client**

Go:

```go
import (
	"os"

	"github.com/MicahParks/emailauthn-go"
	emailauthnv1 "github.com/MicahParks/emailauthn-go/gen/emailauthn/v1"
	"google.golang.org/protobuf/proto"
)

client := emailauthn.NewClient(os.Getenv("EMAILAUTHN_API_KEY"), os.Getenv("EMAILAUTHN_BASE_URL"))
```

TypeScript:

```typescript
import { createClient } from "emailauthn";

const client = createClient({
  apiKey: process.env.EMAILAUTHN_API_KEY!,
  baseUrl: process.env.EMAILAUTHN_BASE_URL!,
});
```

Python:

```python
import os

import emailauthn

client = emailauthn.Client(
    api_key=os.environ["EMAILAUTHN_API_KEY"],
    base_url=os.environ["EMAILAUTHN_BASE_URL"],
)
```

Kotlin:

```kotlin
import com.connectrpc.getOrThrow
import com.emailauthn.EmailAuthn

val emailAuthn = EmailAuthn(
    System.getenv("EMAILAUTHN_API_KEY"),
    System.getenv("EMAILAUTHN_BASE_URL"),
)
```

Swift:

```swift
import EmailAuthn
import Foundation

let environment = ProcessInfo.processInfo.environment
let emailauthn = EmailAuthnClient(
    apiKey: environment["EMAILAUTHN_API_KEY"] ?? "",
    baseURL: URL(string: environment["EMAILAUTHN_BASE_URL"] ?? "")!
)
```

Dart:

```dart
import 'dart:io';

import 'package:emailauthn/emailauthn.dart';

final client = EmailAuthn(
  apiKey: Platform.environment['EMAILAUTHN_API_KEY']!,
  baseUrl: Platform.environment['EMAILAUTHN_BASE_URL']!,
);
```

Rust:

```rust
use emailauthn::{Client, v1};

let client = Client::new(
    std::env::var("EMAILAUTHN_API_KEY")?,
    std::env::var("EMAILAUTHN_BASE_URL")?,
)?;
```

Create the client once and reuse it. The base URL is your instance's public URL followed by `/api`.

## Start the sign-in

Your sign-in form posts an email address to your server, and your server starts a flow:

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

- **Forward the visitor.** Send the visitor's IP address and user agent in `endUserIpAddress` and `endUserAgent` on every call you make for them. The per-IP limits count that address, and the [security log](emailauthn://docs/security/security-log.md) and the session record it. Without them, a secret-key call records no address or user agent, and nothing about it is counted or limited per IP: the instance never uses your server's own address for your visitors. The visitor's address is the connection's peer address or, behind your own reverse proxy, the rightmost `X-Forwarded-For` entry, the one that proxy appended; never the leftmost, which the client writes.
- **Keep the flow.** Store the flow's `name` and `flowToken` in server-side state for this visitor, such as their session cookie's record. A secret key may leave the token out of later calls, but your server still needs the name: it is what ties a magic link to the browser that asked for it.
- **Retry safely.** Set `requestId` to a value generated once per attempt, so a retried request does not send a second email. See [Retrying safely](emailauthn://docs/concepts/flows.md#retrying-safely).

You may also start without `email`, at `FLOW_STEP_IDENTIFY`, when the first screen offers a passkey or a social provider beside the address field. Then submit the address with the `identify` input.

> **Warning:** A secret key is told why an address cannot sign in: `SIGN_UPS_DISABLED`,
> `USER_BLOCKED`, `EMAIL_SUPPRESSED`. Do not pass that on to an anonymous
> visitor, or your sign-in form will reveal which addresses have accounts. Show
> the same screen either way.

## Read the step and the factors

Every response carries the `flow`. After each call, look at `flow.step` and `flow.factors` and draw the matching screen. `GetFlow` reads the flow again at any time, without changing it.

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
      "remainingAttempts": 4,
      "resendTime": "2026-11-09T01:55:58.585907Z"
    },
    "requiredAal": 1,
    "remainingAttempts": 10,
    "skippable": false,
    "captchaRequired": false,
    "approvedElsewhere": false
  }
}
```

| `step`                    | Show                                                                                                                                                                                                         | Submit                                                                                                    |
| ------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | --------------------------------------------------------------------------------------------------------- |
| `FLOW_STEP_IDENTIFY`      | An address field, and a passkey or social buttons when `factors` lists them.                                                                                                                                 | `identify`, `passkeyAssertion`, or `startSocial`                                                          |
| `FLOW_STEP_FIRST_FACTOR`  | What `factors` lists: a code field and "check your email" for `AUTH_FACTOR_EMAIL_CODE` or `AUTH_FACTOR_EMAIL_LINK`, a password field for `AUTH_FACTOR_PASSWORD`, a passkey button for `AUTH_FACTOR_PASSKEY`. | `emailCode`, `sendEmail`, `password`, `passkeyAssertion`, `startSocial`, `forgotPassword`                 |
| `FLOW_STEP_CONFIRM_EMAIL` | A code field: a social account's address must be confirmed.                                                                                                                                                  | `emailCode`                                                                                               |
| `FLOW_STEP_SECOND_FACTOR` | An authenticator code field, a recovery code link, and a passkey button, as `factors` lists them.                                                                                                            | `totpCode`, `recoveryCode`, `passkeyAssertion`                                                            |
| `FLOW_STEP_ENROLL`        | The factors in `enrollment.factors` to set up, and "Not now" when `skippable`.                                                                                                                               | `beginTotpEnrollment`, `confirmTotpEnrollment`, `beginPasskeyRegistration`, `passkeyRegistration`, `skip` |
| `FLOW_STEP_NEW_PASSWORD`  | A new password field, and "Skip" when `skippable`.                                                                                                                                                           | `newPassword`, `skip`                                                                                     |
| `FLOW_STEP_DONE`          | Nothing: the response carries `result`. When the flow has `approvedElsewhere`, ask "Continue as …?" first.                                                                                                   | `collect`, only when `approvedElsewhere`                                                                  |

Whether the email was sent at once is in `flow.emailChallenge`: when it is set, the email went. When it is not and the step is `FIRST_FACTOR`, the person chooses between the methods in `factors`, and your server sends the email with `sendEmail` when they choose it. [Sign-in flows](emailauthn://docs/concepts/flows.md) explains how the engine moves between steps.

## Submit each factor

Each submission is an `AdvanceFlow` call with one input.

### Email code or link

**A code.** The person types the code into your page, your page posts it to your server, and your server submits it:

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

**A link.** The link lands on your redirect URI with a `token` query parameter. Your callback page posts the token to your server, and your server verifies it with the name of the flow it kept for this visitor, in `flow`. With a secret key the instance ignores `flowToken`, so a call without `flow` is answered as a link opened in another browser:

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

The response carries the `flow`, and `result` when the flow is done. A link opened in a browser that does not hold the flow returns an `approval` instead: show it, and send the person's decision. When they approve, the browser that started the flow carries on: poll `GetFlow`, and once the flow has `approvedElsewhere`, ask the person there to continue as the flow's `email`. After any remaining step, at `FLOW_STEP_DONE`, call `AdvanceFlow` with `"collect": { "confirmed": true }` as its input: no other response of that flow carries the result. See [Collect](emailauthn://docs/concepts/flows.md#collect) and [Email codes and links](emailauthn://docs/sign-in/email.md).

To send the email again, or for the first time, submit `sendEmail`. A resend within 30 seconds fails with `RATE_LIMITED`, and `emailChallenge.resendTime` says when the next is allowed.

### Password

```json
{
  "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
  "input": {
    "password": "correct horse battery staple"
  },
  "endUserIpAddress": "203.0.113.7",
  "endUserAgent": "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)"
}
```

A wrong password fails with `PASSWORD_INCORRECT`. For a "Forgot password?" link, submit `forgotPassword` (`{ "forgotPassword": {} }` as the input): the flow becomes a reset in place, emails the address, and continues with the code or link. See [Passwords](emailauthn://docs/sign-in/passwords.md).

### Second factor

At `FLOW_STEP_SECOND_FACTOR`, submit `totpCode` with the code from the authenticator app, `recoveryCode` with one of the user's recovery codes, or `passkeyAssertion`:

```json
{
  "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
  "input": {
    "totpCode": "492039"
  }
}
```

See [Multi-factor authentication](emailauthn://docs/sign-in/mfa.md).

### Required enrollment

When the policy requires a second factor and the user has none, the flow stops at `FLOW_STEP_ENROLL` with `enrollment.required` true. `enrollment.factors` lists what they may set up.

**An authenticator app.** Submit `beginTotpEnrollment` (`{}`). The response carries `totpEnrollment`: show its `otpauthUri` as a QR code and its `secret` for typing, then submit the code the app shows as `confirmTotpEnrollment`. When these are the user's first second factor, the response carries `recoveryCodes`: show them now, because they are never returned again.

```json
{
  "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
  "input": {
    "confirmTotpEnrollment": "492039"
  }
}
```

**A passkey.** Submit `beginPasskeyRegistration` (`{}`), then run the ceremony below with `flow.passkeyCreationOptions`, and submit `passkeyRegistration`.

The same step, with `skippable` true, is the optional offer of a passkey at the end of a sign-in, when you started the flow with `offerEnrollment`. Submit `skip` to decline it.

### New password

At `FLOW_STEP_NEW_PASSWORD`, submit `newPassword`. `flow.passwordChangeReason` says why it is asked: a reset, a sign-up that asks for a password, a password that must change, or one found in a breach. A password the policy refuses fails with `PASSWORD_TOO_WEAK` or `PASSWORD_BREACHED`, and the step stays. When `skippable` is true, `skip` goes on without one.

```json
{
  "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
  "input": {
    "newPassword": "a long new passphrase of my own"
  }
}
```

## Passkeys

A passkey ceremony runs in the browser, because only the browser can reach the authenticator. Your server passes the options out and the credential back in:

1. Your server reads `flow.passkeyRequestOptions` (to sign in or answer a second factor) or `flow.passkeyCreationOptions` (to add one at `ENROLL`). Each is a JSON string.
2. Your page parses it with `PublicKeyCredential.parseRequestOptionsFromJSON` or `parseCreationOptionsFromJSON`, and calls `navigator.credentials.get()` or `navigator.credentials.create()`.
3. Your page posts `JSON.stringify(credential.toJSON())` to your server.
4. Your server submits that string as `passkeyAssertion`, or as `passkeyRegistration.credential`.

```json
{
  "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
  "input": {
    "passkeyRegistration": {
      "credential": "{\"id\":\"…\",\"rawId\":\"…\",\"type\":\"public-key\",\"response\":{…}}",
      "displayName": "Work laptop"
    }
  }
}
```

At `FLOW_STEP_IDENTIFY` the request options name no credentials, so the person picks any passkey they hold for the project, without typing an address.

The page that runs the ceremony must be on the instance's own origin or one of the project's [allowed origins](emailauthn://docs/concepts/api-keys.md#allowed-origins), and within the project's relying party ID; otherwise the assertion fails with `PASSKEY_ORIGIN_NOT_ALLOWED`. A failed ceremony spends one of the flow's attempts with `PASSKEY_INVALID`. See [Passkeys](emailauthn://docs/sign-in/passkeys.md).

## Social sign-in

A social sign-in leaves your site and comes back:

1. Register the page the person returns to, such as `https://app.example.com/auth/return`, as a redirect URI on the project's **API keys** page.

2. Submit `startSocial` with the provider's ID and that `returnUri`:

   ```json
   {
     "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
     "input": {
       "startSocial": {
         "provider": "google",
         "returnUri": "https://app.example.com/auth/return"
       }
     }
   }
   ```

3. Send the browser to the `authorizationUri` in the response. The person signs in at the provider, which returns them to EmailAuthn, which sends them on to `returnUri` with a `flow_result` query parameter.

4. Your return page posts `flow_result` to your server, which submits it as `socialResult` to the flow it kept for this visitor.

The flow then goes on like any other: to `DONE`, to a second factor, or to `FLOW_STEP_CONFIRM_EMAIL` when the provider's address must be confirmed with an emailed code first. A `returnUri` that is not registered fails with `REDIRECT_URI_NOT_ALLOWED`. See [Social sign-in](emailauthn://docs/sign-in/social.md).

## Keep the session

The flow's `result` carries the `user`, a `session`, an `accessToken`, and a `refreshToken`. When `userCreated` is true, this is the person's first sign-in: create whatever your own database needs for them now. The user's `name` (`projects/{project}/users/{user}`) never changes, so store it as your foreign key, or set your own key on the user as [`externalId`](emailauthn://docs/concepts/users.md).

You have two choices.

**Use EmailAuthn's session.** Keep the refresh token on your server or in an `HttpOnly`, `Secure` cookie, and the access token wherever your requests need it. On each request, verify the access token as [Verify tokens in your backend](emailauthn://docs/integrate/verify-tokens.md) shows. When it expires, refresh, and store the new refresh token in place of the old one. Send `endUserIpAddress` and `endUserAgent` here too.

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

**Use your own session.** If you already have session cookies, start the flow with `skipSession`. Its result is only the user, no EmailAuthn session is created, and you set your own cookie. See [Complete without a session](emailauthn://docs/concepts/flows.md#complete-without-a-session).

## Sign out

Revoke the session so its refresh token stops working, then clear your cookies.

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

To sign a user out everywhere, call `RevokeUserSessions`. Both calls take `endUserIpAddress` and `endUserAgent`. [Sessions](emailauthn://docs/concepts/sessions.md#revoking) explains what revocation stops and when.

## Handle errors

Every failure carries a reason. Branch on it, not on the message.

**Branch on the reason**

cURL:

```bash
curl -s https://auth.example.com/api/emailauthn.v1.FlowService/AdvanceFlow \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
    "flowToken": "ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0...",
    "input": { "emailCode": "000000" }
  }' | jq -r '.details[0].debug.reason'
# CODE_INCORRECT
```

Go:

```go
request := emailauthnv1.AdvanceFlowRequest_builder{
	Name:      proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9"),
	FlowToken: proto.String("ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0..."),
	Input: emailauthnv1.FlowInput_builder{
		EmailCode: proto.String("000000"),
	}.Build(),
}.Build()
_, err := client.Flows.AdvanceFlow(ctx, request)
switch emailauthn.ReasonOf(err) {
case emailauthnv1.ErrorReason_ERROR_REASON_CODE_INCORRECT:
	return errors.New("that code is not right")
case emailauthnv1.ErrorReason_ERROR_REASON_CHALLENGE_EXPIRED,
	emailauthnv1.ErrorReason_ERROR_REASON_CHALLENGE_FAILED:
	return errors.New("ask for a new code")
case emailauthnv1.ErrorReason_ERROR_REASON_FLOW_EXPIRED,
	emailauthnv1.ErrorReason_ERROR_REASON_FLOW_FAILED:
	return errors.New("start again")
}
if err != nil {
	return err
}
```

TypeScript:

```typescript
import { ErrorReason, reasonOf } from "emailauthn";

try {
  await client.flows.advanceFlow({
    name: "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
    flowToken: "ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0...",
    action: {
      case: "input",
      value: { input: { case: "emailCode", value: "000000" } },
    },
  });
} catch (error) {
  switch (reasonOf(error)) {
    case ErrorReason.CODE_INCORRECT:
      console.log("That code is not right.");
      break;
    case ErrorReason.CHALLENGE_EXPIRED:
    case ErrorReason.CHALLENGE_FAILED:
      console.log("Ask for a new code.");
      break;
    case ErrorReason.FLOW_EXPIRED:
    case ErrorReason.FLOW_FAILED:
      console.log("Start again.");
      break;
    default:
      throw error;
  }
}
```

Python:

```python
from connectrpc.errors import ConnectError
from emailauthn import reason_of
from emailauthn.v1.error_reason_pb import ErrorReason
from emailauthn.v1.flow_pb import FlowInput
from emailauthn.v1.flow_service_pb import AdvanceFlowRequest
from protobuf import Oneof

try:
    client.flows.advance_flow(
        AdvanceFlowRequest(
            name="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
            flow_token="ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0...",
            action=Oneof("input", FlowInput(input=Oneof("email_code", "000000"))),
        )
    )
except ConnectError as error:
    reason = reason_of(error)
    if reason is ErrorReason.CODE_INCORRECT:
        print("wrong code, try again")
    elif reason in (ErrorReason.CHALLENGE_EXPIRED, ErrorReason.CHALLENGE_FAILED):
        print("ask for a new code")
    elif reason in (ErrorReason.FLOW_EXPIRED, ErrorReason.FLOW_FAILED):
        print("start again")
    else:
        raise
```

Kotlin:

```kotlin
import com.connectrpc.ResponseMessage
import com.emailauthn.reasonOf
import com.emailauthn.v1.ErrorReason
import com.emailauthn.v1.advanceFlowRequest
import com.emailauthn.v1.flowInput

val request = advanceFlowRequest {
    name = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9"
    flowToken = "ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0..."
    input = flowInput { emailCode = "000000" }
}
when (val response = emailAuthn.flows.advanceFlow(request)) {
    is ResponseMessage.Success -> println(response.message.result.user.name)

    is ResponseMessage.Failure -> when (reasonOf(response.cause)) {
        ErrorReason.ERROR_REASON_CODE_INCORRECT -> println("Wrong code, try again.")

        ErrorReason.ERROR_REASON_CHALLENGE_EXPIRED,
        ErrorReason.ERROR_REASON_CHALLENGE_FAILED,
        -> println("Ask for a new code.")

        ErrorReason.ERROR_REASON_FLOW_EXPIRED,
        ErrorReason.ERROR_REASON_FLOW_FAILED,
        -> println("Start again.")

        else -> throw response.cause
    }
}
```

Swift:

```swift
let response = await emailauthn.flows.advanceFlow(
    request: .with {
        $0.name = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9"
        $0.flowToken = "ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0..."
        $0.input = .with { $0.emailCode = "000000" }
    })
if let error = response.error {
    switch reasonOf(error) {
    case .codeIncorrect:
        print("wrong code, try again")
    case .challengeExpired, .challengeFailed:
        print("ask for a new code")
    case .flowExpired, .flowFailed:
        print("start again")
    default:
        print(error.code, error.message ?? "")
    }
}
```

Dart:

```dart
try {
  await client.flows.advanceFlow(
    AdvanceFlowRequest(
      name: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9',
      flowToken: 'ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0...',
      input: FlowInput(emailCode: '000000'),
    ),
  );
} on ConnectException catch (error) {
  switch (reasonOf(error)) {
    case ErrorReason.ERROR_REASON_CODE_INCORRECT:
      print('wrong code, try again');
    case ErrorReason.ERROR_REASON_CHALLENGE_EXPIRED ||
        ErrorReason.ERROR_REASON_CHALLENGE_FAILED:
      print('ask for a new code');
    case ErrorReason.ERROR_REASON_FLOW_EXPIRED ||
        ErrorReason.ERROR_REASON_FLOW_FAILED:
      print('start again');
    default:
      rethrow;
  }
}
```

Rust:

```rust
use emailauthn::{ErrorReason, reason_of};

let request = v1::AdvanceFlowRequest {
    name: Some("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9".into()),
    flow_token: Some("ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0...".into()),
    action: v1::FlowInput {
        input: Some(v1::flow_input::Input::EmailCode("000000".into())),
        ..Default::default()
    }
    .into(),
    ..Default::default()
};
match client.flows.advance_flow(request).await {
    Ok(advanced) => println!("{:?}", advanced.view().result.user.email),
    Err(err) => match reason_of(&err) {
        ErrorReason::CodeIncorrect => println!("ask again"),
        ErrorReason::ChallengeExpired | ErrorReason::ChallengeFailed => {
            println!("send a new code")
        }
        ErrorReason::FlowExpired | ErrorReason::FlowFailed => println!("start over"),
        _ => return Err(err.into()),
    },
}
```

| Reason                                                                              | Show the person                                                                       |
| ----------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------- |
| `CODE_INCORRECT`, `PASSWORD_INCORRECT`, `TOTP_INCORRECT`, `RECOVERY_CODE_INCORRECT` | "That is not right." They may try again while `flow.remainingAttempts` lasts.         |
| `PASSKEY_INVALID`                                                                   | "That passkey did not work." Offer another method.                                    |
| `CHALLENGE_EXPIRED`, `CHALLENGE_FAILED`                                             | "Ask for a new code." Send one with `sendEmail`.                                      |
| `CHALLENGE_ALREADY_VERIFIED`, `LINK_TOKEN_INVALID`                                  | "This link is no longer valid." Offer to send another.                                |
| `FLOW_EXPIRED`, `FLOW_FAILED`                                                       | "Start again." Start a new flow.                                                      |
| `FLOW_STEP_INVALID`                                                                 | Nothing: your screens are behind the flow. Read it with `GetFlow` and draw its step.  |
| `CONFIRMATION_REQUIRED`                                                             | "Continue as …?" with the flow's `email`, then send `collect` with `confirmed`.       |
| `FLOW_COMPLETED`                                                                    | Nothing: the result was already taken. Start a new flow if you did not keep it.       |
| `TOO_MANY_ATTEMPTS`, `RATE_LIMITED`                                                 | "Too many attempts. Try again later." `retryDelay` says how long, when it is known.   |
| `PASSWORD_TOO_WEAK`, `PASSWORD_BREACHED`                                            | The policy's rule, and ask for another password.                                      |
| `EMAIL_INVALID`                                                                     | "Enter a valid email address."                                                        |
| `EMAIL_NOT_ALLOWED`                                                                 | "This email address cannot be used here."                                             |
| `SIGN_UPS_DISABLED`, `USER_BLOCKED`, `EMAIL_SUPPRESSED`, from `CreateFlow`          | The same "check your email" screen as for any address.                                |
| `USER_BLOCKED`, from `AdvanceFlow`                                                  | "This account cannot sign in. Contact support." The person had passed a first factor. |
| `SOCIAL_PROVIDER_ERROR`, `SOCIAL_EMAIL_MISSING`, `SOCIAL_IDENTITY_IN_USE`           | "Sign-in with that provider did not work." Offer another method.                      |
| `EMAIL_SEND_FAILED`                                                                 | "We could not send the email." Alert yourself: the provider needs attention.          |
| `REDIRECT_URI_NOT_ALLOWED`, `PASSKEY_ORIGIN_NOT_ALLOWED`                            | A setup error: register the URI or the origin on the project.                         |

[Errors](emailauthn://docs/reference/errors.md) lists them all.

## Before you go live

In the project your production system will use, which may be a new one so that your development data stays apart:

- Connect an [email provider](emailauthn://docs/manage/email-providers.md) and send a test email.
- Run the [sending domain check](emailauthn://docs/manage/sending-domain.md).
- Register the production redirect URIs for magic links and social returns ([Email codes and links](emailauthn://docs/sign-in/email.md)).
- Add the origin of every page that runs a passkey ceremony to the allowed origins.
- Create a secret key and store it as a secret, not in your repository.
- Forward `endUserIpAddress` and `endUserAgent` on every call.
- Point your token verifier at the project's issuer.
- Review the [abuse rules](emailauthn://docs/security/abuse-protection.md).
- Add a [webhook endpoint](emailauthn://docs/integrate/webhooks.md) if your system needs to hear about new users or bounces.
