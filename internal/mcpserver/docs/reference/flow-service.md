# FlowService

Signs users in, steps them up, verifies addresses, resets passwords, and links identities, one step at a time. Every sign-in method is a factor of this one flow.

Each method is a `POST` to `{base}/emailauthn.v1.FlowService/{Method}` with a JSON body; `{base}` is your instance's public URL plus `/api`, such as `https://auth.example.com/api`. Fields are listed by their JSON names. [API overview](emailauthn://docs/reference.md) covers authentication, types, and pagination; [Errors](emailauthn://docs/reference/errors.md) lists every reason a call can fail with.

---

## CreateFlow

`POST /emailauthn.v1.FlowService/CreateFlow`

Starts a flow. Secret or publishable key; a user's access token for REAUTHENTICATE, VERIFY_EMAIL, CHANGE_EMAIL, and LINK_IDENTITY. With a publishable key the response is the same whatever the address. [AIP-133](https://google.aip.dev/133).

Accepts a secret key, a publishable key, or a user's access token.

### Request

- `intent` (FlowIntent · required): See [FlowIntent](emailauthn://docs/reference/flow-service.md#flow-intent).
- `email` (string): Identifies at once, as `identify` would. Required for VERIFY_EMAIL, CHANGE_EMAIL (the new address), and RESET_PASSWORD; refused for REAUTHENTICATE and LINK_IDENTITY.
- `sendEmail` (SendEmailInput): Sends the email at once with these options. Without it an email goes at once only when email is the only first factor the policy enables, and always for VERIFY_EMAIL, CHANGE_EMAIL, and RESET_PASSWORD. See [SendEmailInput](emailauthn://docs/reference/flow-service.md#send-email-input).
- `user` (string): `projects/{project}/users/{user}` for REAUTHENTICATE, VERIFY_EMAIL, CHANGE_EMAIL, and LINK_IDENTITY. Secret key only; an access token implies its own.
- `session` (string): `projects/{project}/users/{user}/sessions/{session}` that REAUTHENTICATE refreshes. Secret key only; an access token implies its own.
- `minAal` (int32): REAUTHENTICATE: 1 or 2. Defaults to the user's highest: 2 when they have a second factor.
- `locale` (string): BCP 47 for emails. Defaults to `en`.
- `captchaToken` (string): The CAPTCHA response when the project requires one. May instead ride on the first AdvanceFlow that sends an email or checks a password.
- `skipSession` (bool): Complete without a session; the result carries only the user. Secret key only.
- `endUserIpAddress` (string): The end user's IP address (a port, as in Go's `r.RemoteAddr`, is ignored) and agent. Secret key only; other callers use the connection's. Without them nothing is recorded or counted per IP.
- `endUserAgent` (string)
- `requestId` (string): A repeated ID returns the first call's flow and token and sends nothing. Secret key only. [AIP-155](https://google.aip.dev/155).
- `offerEnrollment` (bool): The client can render an optional ENROLL offer (a passkey after an email sign-in). The components set it; without it the flow offers nothing optional, though a required enrollment still comes.

### Response

- `flow` (Flow): See [Flow](emailauthn://docs/reference/flow-service.md#flow).
- `flowToken` (string): Present on every later call for this flow.
- `code` (string): Set only for EMAIL_DELIVERY_RETURNED.
- `link` (string)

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

---

## GetFlow

`POST /emailauthn.v1.FlowService/GetFlow`

Needs the flow token unless the caller has the secret key; never returns tokens. Not NO_SIDE_EFFECTS because the request carries the token. [AIP-131](https://google.aip.dev/131).

Accepts a secret key, a publishable key, or a user's access token.

### Request

- `name` (string · required): `projects/{project}/flows/{flow}`.
- `flowToken` (string)

### Response

- `flow` (Flow): See [Flow](emailauthn://docs/reference/flow-service.md#flow).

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

---

## AdvanceFlow

`POST /emailauthn.v1.FlowService/AdvanceFlow`

Submits one input for the current step. [AIP-136](https://google.aip.dev/136).

Accepts a secret key, a publishable key, or a user's access token.

### Request

- `name` (string · required): `projects/{project}/flows/{flow}`.
- `flowToken` (string): Required unless the caller has the secret key.
- `input` (FlowInput · one of action): See [FlowInput](emailauthn://docs/reference/flow-service.md#flow-input).
- `collect` (CollectInput · one of action): See [CollectInput](emailauthn://docs/reference/flow-service.md#collect-input).
- `captchaToken` (string)
- `endUserIpAddress` (string): Secret key only.
- `endUserAgent` (string)

Set exactly one of `input` or `collect`. Required: one input to the current step, or `collect` on a DONE flow.

### Response

- `flow` (Flow): See [Flow](emailauthn://docs/reference/flow-service.md#flow).
- `result` (SignInResult): Set when the flow reaches DONE, and on `collect`. Returned once. See [SignInResult](emailauthn://docs/reference/flow-service.md#sign-in-result).
- `totpEnrollment` (TotpEnrollment): Set after `begin_totp_enrollment`. See [TotpEnrollment](emailauthn://docs/reference/totp-service.md#totp-enrollment).
- `recoveryCodes` (list of string): Set once, when the user's first second factor is confirmed. Show them now; they are never returned again.
- `authorizationUri` (string): Set after `start_social`: send the browser here.
- `code` (string): Set only for EMAIL_DELIVERY_RETURNED.
- `link` (string)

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

---

## VerifyEmailLink

`POST /emailauthn.v1.FlowService/VerifyEmailLink`

Verifies a magic link's token. In the browser that started the flow it completes the email factor. In another it spends nothing and returns `approval`, which a second call decides; an approved flow's own browser then takes its result with `collect`. [AIP-136](https://google.aip.dev/136).

Accepts a secret key, a publishable key, or a user's access token.

### Request

- `linkToken` (string · required): The `token` query parameter of the magic link.
- `flowToken` (string): The token of a flow this browser holds, when it holds one. Publishable key.
- `flow` (string): `projects/{project}/flows/{flow}` the backend tracks for this browser. Secret key, instead of `flow_token`.
- `decision` (LinkDecision): See [LinkDecision](emailauthn://docs/reference/flow-service.md#link-decision).
- `endUserIpAddress` (string): Secret key only.
- `endUserAgent` (string)

### Response

- `flow` (Flow): This browser's flow, when the link was its own. See [Flow](emailauthn://docs/reference/flow-service.md#flow).
- `result` (SignInResult): Set when this browser's flow reached DONE. See [SignInResult](emailauthn://docs/reference/flow-service.md#sign-in-result).
- `approval` (LinkApproval): Set when the link belongs to another browser's flow and no decision was given. See [LinkApproval](emailauthn://docs/reference/flow-service.md#link-approval).
- `decided` (bool): The decision was applied to the other browser's flow.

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

---

## Flow

One sign-in, step-up, address verification, password reset, or identity link in progress. 30 minutes.

- `name` (string · output only): `projects/{project}/flows/{flow}`.
- `intent` (FlowIntent · output only): SIGN_IN becomes RESET_PASSWORD after `forgot_password`. See [FlowIntent](emailauthn://docs/reference/flow-service.md#flow-intent).
- `state` (FlowState · output only): See [FlowState](emailauthn://docs/reference/flow-service.md#flow-state).
- `step` (FlowStep · output only): See [FlowStep](emailauthn://docs/reference/flow-service.md#flow-step).
- `createTime` (Timestamp · output only)
- `expireTime` (Timestamp · output only)
- `email` (string · output only): The address entered at IDENTIFY or being verified, echoed. Never says whether it has a user.
- `factors` (list of AuthFactor · output only): What the client may submit now. Before a first factor this follows the project's policy alone, never the user. See [AuthFactor](emailauthn://docs/reference/flow-service.md#auth-factor).
- `emailChallenge` (FlowEmailChallenge · output only): The current emailed code or link, once one was sent. See [FlowEmailChallenge](emailauthn://docs/reference/flow-service.md#flow-email-challenge).
- `passkeyRequestOptions` (string · output only): `PublicKeyCredentialRequestOptionsJSON` for `navigator.credentials.get()`, with conditional mediation at IDENTIFY. Set when PASSKEY is in `factors`.
- `passkeyCreationOptions` (string · output only): `PublicKeyCredentialCreationOptionsJSON`, after `begin_passkey_registration` at ENROLL.
- `enrollment` (FlowEnrollment · output only): At ENROLL: whether enrolling is required and which factors may be enrolled. See [FlowEnrollment](emailauthn://docs/reference/flow-service.md#flow-enrollment).
- `requiredAal` (int32 · output only): The assurance the flow must reach: 2 means a second factor.
- `amr` (list of string · output only): RFC 8176 method references satisfied so far.
- `remainingAttempts` (int32 · output only): Failed submissions left before the flow fails.
- `pendingSocialProvider` (string · output only): At CONFIRM_EMAIL: the social provider whose identity waits.
- `passwordChangeReason` (PasswordChangeReason · output only): At NEW_PASSWORD: why. See [PasswordChangeReason](emailauthn://docs/reference/flow-service.md#password-change-reason).
- `skippable` (bool · output only): At NEW_PASSWORD or ENROLL: true when `skip` is accepted.
- `captchaRequired` (bool · output only): True when the project requires a CAPTCHA and this flow has not passed one.
- `approvedElsewhere` (bool · output only): Another browser approved the emailed link. Ask the person here to continue as `email` before anything else: the flow's result comes only from a confirmed `collect`.

---

## FlowEmailChallenge

- `preset` (EmailPreset): See [EmailPreset](emailauthn://docs/reference/flow-service.md#email-preset).
- `codeLength` (int32)
- `expireTime` (Timestamp)
- `remainingAttempts` (int32): Wrong codes left for this email.
- `resendTime` (Timestamp): The earliest a `send_email` may resend.

---

## FlowEnrollment

- `required` (bool)
- `factors` (list of AuthFactor): See [AuthFactor](emailauthn://docs/reference/flow-service.md#auth-factor).

---

## FlowInput

One submission to a flow. Each member's comment names the steps that accept it.

- `identify` (IdentifyInput · one of input): IDENTIFY. See [IdentifyInput](emailauthn://docs/reference/flow-service.md#identify-input).
- `sendEmail` (SendEmailInput · one of input): FIRST_FACTOR, CONFIRM_EMAIL: send or resend the email. See [SendEmailInput](emailauthn://docs/reference/flow-service.md#send-email-input).
- `emailCode` (string · one of input): FIRST_FACTOR, CONFIRM_EMAIL.
- `password` (string · one of input): FIRST_FACTOR.
- `passkeyAssertion` (string · one of input): IDENTIFY (discoverable sign-in), FIRST_FACTOR, SECOND_FACTOR: `PublicKeyCredential.toJSON()`.
- `startSocial` (StartSocialInput · one of input): IDENTIFY and FIRST_FACTOR of SIGN_IN; FIRST_FACTOR of LINK_IDENTITY. The response carries `authorization_uri`. See [StartSocialInput](emailauthn://docs/reference/flow-service.md#start-social-input).
- `socialResult` (string · one of input): Any step after `start_social`: the `flow_result` query parameter the return URI received.
- `totpCode` (string · one of input): SECOND_FACTOR.
- `recoveryCode` (string · one of input): SECOND_FACTOR.
- `newPassword` (string · one of input): NEW_PASSWORD.
- `beginTotpEnrollment` (Empty · one of input): ENROLL. The response carries `totp_enrollment`.
- `confirmTotpEnrollment` (string · one of input): ENROLL: a code from the authenticator app.
- `beginPasskeyRegistration` (Empty · one of input): ENROLL. The flow then carries `passkey_creation_options`.
- `passkeyRegistration` (PasskeyRegistrationInput · one of input): ENROLL. See [PasskeyRegistrationInput](emailauthn://docs/reference/flow-service.md#passkey-registration-input).
- `skip` (Empty · one of input): NEW_PASSWORD or ENROLL when `skippable`.
- `restart` (Empty · one of input): IDENTIFY or FIRST_FACTOR before any proof: back to IDENTIFY with another address.
- `cancel` (Empty · one of input): Any step before DONE.
- `forgotPassword` (Empty · one of input): FIRST_FACTOR of SIGN_IN when PASSWORD is a factor: the flow becomes RESET_PASSWORD in place, keeping its token, and emails the identified address (nothing for an unknown one).

Set exactly one of `identify` or `sendEmail` or `emailCode` or `password` or `passkeyAssertion` or `startSocial` or `socialResult` or `totpCode` or `recoveryCode` or `newPassword` or `beginTotpEnrollment` or `confirmTotpEnrollment` or `beginPasskeyRegistration` or `passkeyRegistration` or `skip` or `restart` or `cancel` or `forgotPassword`; one is required.

---

## CollectInput

Takes a DONE flow's result in the browser that started it, when the flow is `approved_elsewhere`. Returned once; a second collect is FAILED_PRECONDITION FLOW_COMPLETED.

- `confirmed` (bool · required): The person confirmed in this browser that the flow's `email` is theirs. Without it, FAILED_PRECONDITION CONFIRMATION_REQUIRED.

---

## IdentifyInput

- `email` (string · required)

---

## SendEmailInput

- `preset` (EmailPreset): See [EmailPreset](emailauthn://docs/reference/flow-service.md#email-preset).
- `delivery` (EmailDelivery): See [EmailDelivery](emailauthn://docs/reference/flow-service.md#email-delivery).
- `redirectUri` (string): Where the magic link points: a registered redirect URI, defaulting to the project's first. The link is this URI with a `token` query parameter. Ignored by the hosted page and dashboard.
- `locale` (string): BCP 47. Defaults to the flow's locale.

---

## StartSocialInput

- `provider` (string · required): The provider's ID, such as `google`.
- `returnUri` (string): Where the instance returns the browser, with `flow_result` added: a registered redirect URI. Required for the product API; ignored by the hosted page.

---

## PasskeyRegistrationInput

- `credential` (string · required): `PublicKeyCredential.toJSON()` from `navigator.credentials.create()`.
- `displayName` (string): Defaults to the authenticator's provider name, such as "iCloud Keychain".

---

## SignInResult

A completed sign-in: the user, the session, and its tokens.

- `user` (User): See [User](emailauthn://docs/reference/user-service.md#user).
- `userCreated` (bool): True when this flow created the user.
- `session` (Session): See [Session](emailauthn://docs/reference/session-service.md#session).
- `accessToken` (string): A signed JWT, RFC 9068.
- `accessTokenExpireTime` (Timestamp)
- `refreshToken` (string): Opaque and single use. Empty after REAUTHENTICATE, which keeps the session's refresh token.

---

## LinkApproval

A flow another browser started, shown to the person who opened its link.

- `intent` (FlowIntent): See [FlowIntent](emailauthn://docs/reference/flow-service.md#flow-intent).
- `ipAddress` (string): The browser that started the flow.
- `userAgent` (string)
- `createTime` (Timestamp)
- `approvable` (bool): False for REAUTHENTICATE, VERIFY_EMAIL, and CHANGE_EMAIL, which complete only where they started: say to open the link there or type the code.

---

## EmailPreset

Which credentials a sign-in email carries.

| Value                        | Meaning                               |
| ---------------------------- | ------------------------------------- |
| `EMAIL_PRESET_UNSPECIFIED`   | The project's default preset.         |
| `EMAIL_PRESET_CODE_AND_LINK` | A code first, with a link beneath it. |
| `EMAIL_PRESET_CODE_ONLY`     |                                       |
| `EMAIL_PRESET_LINK_ONLY`     |                                       |

---

## EmailDelivery

Who delivers an email's code and link to the user.

| Value                        | Meaning                                                                   |
| ---------------------------- | ------------------------------------------------------------------------- |
| `EMAIL_DELIVERY_UNSPECIFIED` | Same as `EMAIL_DELIVERY_EMAIL`.                                           |
| `EMAIL_DELIVERY_EMAIL`       | The instance sends the email through the project's provider.              |
| `EMAIL_DELIVERY_RETURNED`    | Nothing is sent; the response carries the code and link. Secret key only. |

---

## CaptchaProvider

The CAPTCHA a project asks of browser callers: a publishable key, a user's access token, or the hosted page.

| Value                          | Meaning |
| ------------------------------ | ------- |
| `CAPTCHA_PROVIDER_UNSPECIFIED` |         |
| `CAPTCHA_PROVIDER_NONE`        |         |
| `CAPTCHA_PROVIDER_TURNSTILE`   |         |
| `CAPTCHA_PROVIDER_RECAPTCHA`   |         |
| `CAPTCHA_PROVIDER_HCAPTCHA`    |         |

---

## FlowIntent

Why a flow exists.

| Value                        | Meaning                                                                                                         |
| ---------------------------- | --------------------------------------------------------------------------------------------------------------- |
| `FLOW_INTENT_UNSPECIFIED`    |                                                                                                                 |
| `FLOW_INTENT_SIGN_IN`        | Sign in, creating the user when the address is new and sign-ups are on.                                         |
| `FLOW_INTENT_REAUTHENTICATE` | Prove again who a signed-in user is; refreshes the session's `auth_time` and assurance.                         |
| `FLOW_INTENT_VERIFY_EMAIL`   | Prove control of an address to add it to an existing user, or to verify one the user has. Never creates a user. |
| `FLOW_INTENT_RESET_PASSWORD` | Prove control of an address, then choose a new password. Never creates a user.                                  |
| `FLOW_INTENT_LINK_IDENTITY`  | Link a social identity to a signed-in user.                                                                     |
| `FLOW_INTENT_CHANGE_EMAIL`   | Prove control of an address, which then replaces the user's primary address. A user has one open at a time.     |

---

## FlowState

[AIP-216](https://google.aip.dev/216).

| Value                    | Meaning                                        |
| ------------------------ | ---------------------------------------------- |
| `FLOW_STATE_UNSPECIFIED` |                                                |
| `FLOW_STATE_ACTIVE`      |                                                |
| `FLOW_STATE_COMPLETED`   |                                                |
| `FLOW_STATE_FAILED`      | Too many failed submissions; start a new flow. |
| `FLOW_STATE_EXPIRED`     |                                                |
| `FLOW_STATE_CANCELLED`   |                                                |

---

## FlowStep

What the flow waits for.

| Value                     | Meaning                                                                                                  |
| ------------------------- | -------------------------------------------------------------------------------------------------------- |
| `FLOW_STEP_UNSPECIFIED`   |                                                                                                          |
| `FLOW_STEP_IDENTIFY`      | An address, a passkey, or a social provider.                                                             |
| `FLOW_STEP_FIRST_FACTOR`  | Proof for the identified address: an emailed code or link, a password, or a passkey.                     |
| `FLOW_STEP_CONFIRM_EMAIL` | A social identity waits for a code emailed to its address before it links or creates a user.             |
| `FLOW_STEP_SECOND_FACTOR` | A second factor: an authenticator code, a recovery code, or a passkey.                                   |
| `FLOW_STEP_ENROLL`        | Enroll a factor. Required when MFA is required and none is enrolled; otherwise an offer `skip` declines. |
| `FLOW_STEP_NEW_PASSWORD`  | A new password: for a reset, at sign-up when the policy asks, or when the stored one must change.        |
| `FLOW_STEP_DONE`          |                                                                                                          |

---

## AuthFactor

One way to prove identity.

| Value                       | Meaning |
| --------------------------- | ------- |
| `AUTH_FACTOR_UNSPECIFIED`   |         |
| `AUTH_FACTOR_EMAIL_CODE`    |         |
| `AUTH_FACTOR_EMAIL_LINK`    |         |
| `AUTH_FACTOR_PASSWORD`      |         |
| `AUTH_FACTOR_PASSKEY`       |         |
| `AUTH_FACTOR_SOCIAL`        |         |
| `AUTH_FACTOR_TOTP`          |         |
| `AUTH_FACTOR_RECOVERY_CODE` |         |

---

## PasswordChangeReason

Why the flow asks for a new password.

| Value                                | Meaning                                                                                                                          |
| ------------------------------------ | -------------------------------------------------------------------------------------------------------------------------------- |
| `PASSWORD_CHANGE_REASON_UNSPECIFIED` |                                                                                                                                  |
| `PASSWORD_CHANGE_REASON_RESET`       |                                                                                                                                  |
| `PASSWORD_CHANGE_REASON_SIGN_UP`     | The policy collects a password at sign-up. Also asked of a user whose earlier password the first proof of their address removed. |
| `PASSWORD_CHANGE_REASON_REQUIRED`    | A secret-key caller or an admin required a change.                                                                               |
| `PASSWORD_CHANGE_REASON_BREACHED`    | The stored password appeared in a known breach.                                                                                  |

---

## LinkDecision

What the person holding a link decides about a flow another browser started.

| Value                       | Meaning                                                 |
| --------------------------- | ------------------------------------------------------- |
| `LINK_DECISION_UNSPECIFIED` | Show the approval first.                                |
| `LINK_DECISION_APPROVE`     | Complete the email factor for the other browser's flow. |
| `LINK_DECISION_DENY`        | Cancel the other browser's flow.                        |
