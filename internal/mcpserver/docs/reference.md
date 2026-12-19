# API overview

The product API is the Protobuf package `emailauthn.v1`: the calls your backend, your web pages, and your apps make to sign users in and to manage users, their sessions, and their credentials. It is [Connect](https://connectrpc.com/docs/protocol) over HTTP, so every method is one `POST` with a JSON body and a JSON answer, and any HTTP client can call it. The pages after this one are generated from the Protobuf definitions: each method there has its fields, the credentials it accepts, and an example call. The [SDKs](emailauthn://docs/sdks.md) wrap the same methods in seven languages.

## Services

| Service                                                                                   | Does                                                                                                                         | Credentials                                                                                  |
| ----------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------- |
| [FlowService](emailauthn://docs/reference/flow-service.md)                      | Signs a user in or up, steps them up, verifies an address, resets a password, or links a social account, one step at a time. | secret key, publishable key, or access token                                                 |
| [UserService](emailauthn://docs/reference/user-service.md)                      | Creates, reads, lists, updates, and deletes users.                                                                           | secret key; `GetUser` and `UpdateUser` also access token                                     |
| [UserEmailService](emailauthn://docs/reference/user-email-service.md)           | Lists, adds, replaces, removes, and promotes a user's addresses.                                                             | secret key; `ListUserEmails`, `DeleteUserEmail`, and `SetPrimaryUserEmail` also access token |
| [SessionService](emailauthn://docs/reference/session-service.md)                | Refreshes, inspects, and revokes sessions.                                                                                   | secret key; some methods also publishable key or access token                                |
| [PasswordService](emailauthn://docs/reference/password-service.md)              | Sets, changes, and removes passwords.                                                                                        | secret key or access token, by method                                                        |
| [TotpService](emailauthn://docs/reference/totp-service.md)                      | Enrolls and removes authenticator apps, and regenerates recovery codes.                                                      | secret key or access token                                                                   |
| [PasskeyService](emailauthn://docs/reference/passkey-service.md)                | Registers, lists, renames, and deletes passkeys outside a sign-in.                                                           | secret key or access token                                                                   |
| [SocialIdentityService](emailauthn://docs/reference/social-identity-service.md) | Lists and unlinks a user's social accounts.                                                                                  | secret key or access token                                                                   |
| [GroupService](emailauthn://docs/reference/group-service.md)                    | Manages groups and the users in them.                                                                                        | secret key                                                                                   |
| [ProjectConfigService](emailauthn://docs/reference/project-config-service.md)   | Reads what a sign-in page needs to render: the project's methods, branding, and CAPTCHA.                                     | secret key, publishable key, or access token                                                 |

## Making a call

```http
POST {base}/emailauthn.v1.{Service}/{Method}
Authorization: Bearer <credential>
Content-Type: application/json
```

`{base}` is your instance's public URL plus `/api`, such as `https://auth.example.com/api`, or `http://localhost:8080/api` for an instance on your machine.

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

- **Method.** `POST`, to the method's path.
- **Credential.** A secret key, a publishable key, or a user's access token, as a bearer token. The credential selects the project; see [Credentials](#credentials).
- **Body.** A JSON object, at most 1 MiB. Send `{}` for a request with no fields.
- **Success.** HTTP `200` with the response message as JSON.
- **Failure.** Another status with an error object. See [Errors](#errors).

This is the Connect protocol's unary form. The same paths accept binary Protobuf with `Content-Type: application/proto`, which some of the SDKs send.

## Credentials

Every call carries one of three credentials. The first two are a project's [API keys](emailauthn://docs/concepts/api-keys.md), made on the project's **API keys** page; the third comes from a user's sign-in.

| Credential      | Looks like | Belongs                                           | May call                                                                                                                                                                                                                                                                                                                                                                                      |
| --------------- | ---------- | ------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Secret key      | `ea_sk_…`  | On your servers only.                             | Every method.                                                                                                                                                                                                                                                                                                                                                                                 |
| Publishable key | `ea_pk_…`  | In a web page or an app.                          | `CreateFlow`, `GetFlow`, `AdvanceFlow`, `VerifyEmailLink`; `RefreshSession`; `RevokeSession` with a refresh token; `GetProjectConfig`.                                                                                                                                                                                                                                                        |
| Access token    | a JWT      | With the signed-in user, in their browser or app. | The same four `FlowService` methods and `GetProjectConfig`; and, for its own user only, `GetUser`, `UpdateUser` (the display name), `ListUserEmails`, `DeleteUserEmail`, `SetPrimaryUserEmail`, `GetSession`, `ListSessions`, `RevokeSession`, `RevokeUserSessions`, `ChangePassword`, `DeleteUserPassword`, and the methods of `TotpService`, `PasskeyService`, and `SocialIdentityService`. |

- A user's access token selects its project by its audience. The instance checks its signature and that its session is still live on every call, so a token whose session was revoked or has expired is refused at once, even before the token itself expires. Some methods also ask for a recent sign-in; their reference says so.
- A few fields are for a secret key alone: `skipSession`, `requestId`, and returning a flow's email to you instead of sending it are refused from the other two credentials, and `endUserIpAddress` and `endUserAgent` are ignored, since the instance records the connection's own. Each credential may start only some kinds of flow; see [Sign-in flows](emailauthn://docs/concepts/flows.md) for the intents.
- A call with a publishable key or an access token that carries an `Origin` header must come from one of the project's allowed origins.

| Reason                               | Code                | Meaning                                                                                     |
| ------------------------------------ | ------------------- | ------------------------------------------------------------------------------------------- |
| `API_KEY_INVALID`                    | `unauthenticated`   | No credential, or a key that is malformed, revoked, or expired.                             |
| `ACCESS_TOKEN_INVALID`               | `unauthenticated`   | The access token is malformed or expired, or its signature or session does not check out.   |
| `SESSION_REVOKED`, `SESSION_EXPIRED` | `unauthenticated`   | The access token's session has ended, as it does when its user is blocked. Sign in again.   |
| `SECRET_KEY_REQUIRED`                | `permission_denied` | The method, or a field you set, needs a secret key. Call it from your backend.              |
| `ORIGIN_NOT_ALLOWED`                 | `permission_denied` | The page's origin is not in the project's allowed origins. Add it on the **API keys** page. |

## Errors

A failed call answers with a Connect error: an HTTP status, a `code`, a `message` written for a developer, and a `google.rpc.ErrorInfo` detail whose `reason` names what went wrong. Branch on the reason, never on the message. [Errors](emailauthn://docs/reference/errors.md) shows the shape, how to handle it in each language, and every reason with its code and HTTP status.

## Events

What happens in a project is written to its security log as events: sign-ins, credential changes, sessions revoked, and changes to the project itself. An app receives them as signed [webhooks](emailauthn://docs/integrate/webhooks.md). [Events](emailauthn://docs/reference/events.md) is the reference for the `Event` message and every event type.

## OpenAPI

Every instance serves the product API as an OpenAPI 3.1 document at `{base}/openapi.json`, with its own base URL as the server: [`/api/openapi.json`](https://emailauthn.com/api/openapi.json) on the instance serving these docs. It is generated from the same Protobuf definitions as these pages and has one `POST` path per method, the JSON request and response schemas, which key each method accepts, the error body, and the webhook request with its headers. Import it into a tool that reads OpenAPI, such as an HTTP client or a code generator for a language with no SDK. Where your language has an [SDK](emailauthn://docs/sdks.md), use the SDK instead.

## JSON

The JSON follows the standard Protobuf mapping.

| Protobuf               | JSON                                               | Example                         |
| ---------------------- | -------------------------------------------------- | ------------------------------- |
| field `end_user_agent` | lowerCamelCase name                                | `"endUserAgent"`                |
| enum                   | the value's full name                              | `"FLOW_INTENT_SIGN_IN"`         |
| `Timestamp`            | RFC 3339 string in UTC                             | `"2026-11-09T01:55:28.585907Z"` |
| `Struct`               | any JSON object                                    | `{"plan": "pro"}`               |
| `FieldMask`            | one string of comma-separated lowerCamelCase paths | `"displayName,customClaims"`    |
| `Duration`             | seconds with an `s` suffix                         | `"300s"`                        |
| `Empty`                | an empty object                                    | `{}`                            |
| `int32`                | number                                             | `50`                            |
| `bool`                 | `true` or `false`                                  | `true`                          |

- Requests may also use the Protobuf field names, such as `end_user_agent`. Responses always use lowerCamelCase.
- Fields the instance does not know in a request are ignored, so a client written against a newer version still works. Ignore fields you do not know in a response.
- Treat a missing field and an empty value the same way. A response may carry `"reason": ""` or leave `reason` out; both mean there is none.
- A `oneof` is written as whichever member you set, never two.

In an SDK, a field mask is a list of the Protobuf field names: `custom_claims`, not `customClaims`.

## Resource names

Resources are addressed by name, not by bare ID. A name starts with its project.

| Resource              | Name                                                                 |
| --------------------- | -------------------------------------------------------------------- |
| Flow                  | `projects/{project}/flows/{flow}`                                    |
| User                  | `projects/{project}/users/{user}`                                    |
| Address               | `projects/{project}/users/{user}/emails/{user_email}`                |
| Session               | `projects/{project}/users/{user}/sessions/{session}`                 |
| Passkey               | `projects/{project}/users/{user}/passkeys/{passkey}`                 |
| Authenticator app     | `projects/{project}/users/{user}/totpFactor`                         |
| Social account        | `projects/{project}/users/{user}/socialIdentities/{social_identity}` |
| Group                 | `projects/{project}/groups/{group}`                                  |
| Project configuration | `projects/{project}/projectConfig`                                   |
| Event                 | `events/{event}`                                                     |

The IDs are UUIDs, written in lowercase with hyphens (`01a1be04-8115-74e4-ba7b-cc8079db2e6e`). No other spelling is accepted. Pass a name back exactly as you received it. A malformed name fails with `INVALID_ARGUMENT`, and one that matches nothing in the caller's project, or names another project, fails with `NOT_FOUND`.

## Pagination

`ListUsers` and `ListSessions` return pages newest first, and `ListGroups` in order of name.

| Field           |                                                                              |
| --------------- | ---------------------------------------------------------------------------- |
| `pageSize`      | How many to return. Defaults to 50; values above 200 are treated as 200.     |
| `pageToken`     | The `nextPageToken` of the previous page. Leave it empty for the first page. |
| `nextPageToken` | In the response. Empty when there are no more pages.                         |

Keep the other request fields the same while you page. A token the API did not issue fails with `INVALID_ARGUMENT`.

## Update masks

`UpdateUser`, `UpdateGroup`, and `UpdatePasskey` change only the fields named in `updateMask`, and take the new values from the resource in the request. Fields not named are left alone, even if the request carries values for them. A path that cannot be written fails with `INVALID_ARGUMENT`.

## Retries

- `CreateFlow` takes a `requestId` of up to 128 characters, with a secret key. A second call with the same ID returns the first call's flow and flow token and sends no second email. Use it when a timeout leaves you unsure whether the call went through. `CreateUser` and `CreateGroup` accept a `requestId` too, but do not act on it yet.
- Reads are safe to repeat, and so are `RevokeSession` and `RevokeUserSessions`: revoking what is already revoked succeeds and changes nothing. A repeated `DeleteUser` fails with `NOT_FOUND` and changes nothing.
- `RefreshSession` is safe to repeat within 10 seconds; see [Sessions](emailauthn://docs/concepts/sessions.md).
- `AdvanceFlow` and `VerifyEmailLink` are not: a second call for a completed flow fails with `FLOW_COMPLETED`, and a spent link with `CHALLENGE_ALREADY_VERIFIED`.

Retry `unavailable` with a backoff. A `resource_exhausted` error with the reason `RATE_LIMITED` carries a `google.rpc.RetryInfo`: wait its `retryDelay` before trying again. The SDKs do this themselves when the wait is 2 seconds or less. Other errors will repeat.

## Calling from a browser

The API answers CORS preflights from any origin. A page may call the methods a publishable key or a user's access token may call, and each call is checked against the project's allowed origins. Never put a secret key in a page or an app. For a sign-in form, the [drop-in components](emailauthn://docs/integrate/components.md) make these calls for you.

## Versioning

`emailauthn.v1` only grows. Methods, fields, and enum values are added; none is removed, renamed, or given a new type, and a replaced one is marked deprecated and keeps working. An SDK or an integration written today keeps working against newer instances, and a newer SDK works against an older instance for everything that instance has.

Write clients to match: ignore fields you do not recognize, and handle an enum value or an error reason you have not seen before as "other".

## Other surfaces

Two more APIs serve other callers, and have no generated reference here:

- **The management API**, `emailauthn.admin.v1`, manages projects and everything in them from scripts and tools, with a personal access token or the bootstrap token. See [Management API](emailauthn://docs/manage/management-api.md).
- **OpenID Connect** makes a project a provider for software you did not write, with discovery, the authorization code flow, and ID tokens. See [OpenID Connect](emailauthn://docs/integrate/openid-connect.md).

A few plain HTTP endpoints sit beside the services, under the same `{base}`:

| Endpoint                                                         |                                                                                                                                             |
| ---------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------- |
| `GET {base}/projects/{project}/.well-known/jwks.json`            | The project's public signing keys, for verifying access tokens. See [Access tokens](emailauthn://docs/concepts/access-tokens.md). |
| `GET {base}/projects/{project}/.well-known/openid-configuration` | The OpenID Connect discovery document.                                                                                                      |
| `GET {base}/openapi.json`                                        | The OpenAPI document above.                                                                                                                 |
| `GET {base}/healthz`, `GET {base}/readyz`                        | Liveness and readiness. See [Metrics and health](emailauthn://docs/self-hosting/metrics.md).                                      |
