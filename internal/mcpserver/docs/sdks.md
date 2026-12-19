# SDKs

There are seven SDKs for the [product API](emailauthn://docs/reference.md): Go, TypeScript, Python, Kotlin, Swift, Dart, and Rust. Each is generated from the same Protobuf definitions as the API, so it has every service and method the API has, and each adds what the generated code cannot: a local access-token verifier, webhook verification, retries when the API asks you to wait, and helpers for error reasons and resource names. Every SDK, and the API's Protobuf definitions, are under the Apache License 2.0, whatever license your instance runs under.

The SDKs are for code that calls the API: your backend, or a native or browser app that drives sign-in itself. For a sign-in form in a web page, use the [drop-in components](emailauthn://docs/integrate/components.md) instead; to check a user's token in your backend, see [Verify tokens in your backend](emailauthn://docs/integrate/verify-tokens.md).

| Language                   | Package                               | Needs                      |
| -------------------------- | ------------------------------------- | -------------------------- |
| [Go](#go)                  | `github.com/MicahParks/emailauthn-go` | Go 1.26                    |
| [TypeScript](#type-script) | `emailauthn`                          | Node 22, or a browser      |
| [Python](#python)          | `emailauthn`                          | Python 3.11                |
| [Kotlin](#kotlin)          | `com.emailauthn:emailauthn`           | JVM 11                     |
| [Swift](#swift)            | `EmailAuthn`                          | Swift 6.2, Apple platforms |
| [Dart](#dart)              | `emailauthn`                          | Dart 3.11                  |
| [Rust](#rust)              | `emailauthn`                          | Rust 1.88, Tokio           |

Three of them have not been run on every platform they are written for:

- **Kotlin** is tested on the JVM and has not been run on Android.
- **Swift** is built and tested on Linux, against a patched connect-swift, and has not been run on an Apple platform.
- **Dart** is tested on the Dart VM and has not been run in Flutter or a browser.

Each language's section below installs the SDK, creates a client, and makes a first call: `CreateFlow`, which starts a sign-in for an address and needs a secret key. An app makes the same call with a publishable key.

## What every SDK has

- **A client per service.** One object holds a client for each service of `emailauthn.v1`: `flows`, `users`, `userEmails`, `sessions`, `passwords`, `totp`, `passkeys`, `socialIdentities`, `groups`, and `projectConfig`. Go capitalizes them (`client.Flows`); Python and Rust use snake case (`client.user_emails`). Each method takes the request message and returns the response message of the [reference](emailauthn://docs/reference.md).
- **One credential.** The client takes an API key and sends it as `Authorization: Bearer`. A secret key (`ea_sk_…`) stays on your server; a browser or an app gets a publishable key (`ea_pk_…`). A user's access token in place of the key calls the self-service methods as that user. The [API overview](emailauthn://docs/reference.md#credentials) lists what each may call.
- **A base URL you give it.** Your instance's public URL plus `/api`, such as `https://auth.example.com/api`. There is no default.
- **Retries when the API says to wait.** A call refused with `RATE_LIMITED` whose `retryDelay` is 2 seconds or less is retried after that delay plus up to 100 milliseconds, at most twice. Anything else, a longer wait included, returns the error at once. Each client takes options to change both numbers, or to turn retries off.
- **Errors you branch on by reason.** `reasonOf(error)` returns the `ErrorReason` an error carries, or unspecified when it carries none. [Errors](emailauthn://docs/reference/errors.md#handling-errors) shows it in use and lists every reason.
- **An access-token verifier.** It checks a user's access token locally against the project's published keys, which it fetches and caches: the signature (RS256, ES256, or EdDSA, nothing else), `typ` `at+jwt`, the issuer, the expiry, and that `aud` is the project ID or a list that contains it. Create it once, with the issuer `{base URL}/projects/{project}`. Local verification cannot see a revoked session until its token expires; the `AuthenticateSession` method asks the instance and does. [Verify tokens in your backend](emailauthn://docs/integrate/verify-tokens.md) shows it in each language.
- **Webhook verification.** `verifyWebhook` checks a delivery's signature and timestamp against the endpoint's signing secret and returns the event. [Verify the signature](emailauthn://docs/integrate/webhooks.md#verify-the-signature) shows it in each language.
- **Name helpers.** A token's `sub` and `sid` are bare IDs; the API takes `projects/{project}/users/{user}` and `projects/{project}/users/{user}/sessions/{session}`. `userName(project, user)` and `sessionName(project, user, session)` build them, and the parse helpers take them apart, project included, refusing a name the API would refuse.
- **Room for a newer server.** An enum value or an error reason newer than the SDK reads as unspecified, and unknown fields are ignored, so an SDK keeps working against a newer instance.

## Go

```bash
go get github.com/MicahParks/emailauthn-go
```

Go 1.26 or later. The generated clients are [Connect](https://connectrpc.com) v2 clients: to branch on a Connect code, import `connectrpc.com/connect/v2`, not v1. Messages use the Protobuf Opaque API: build with `X_builder{…}.Build()`, read with `GetX()` and `HasX()`. Every field tracks presence, so builders take pointers: `proto.String`, `proto.Bool`, `SomeEnum_VALUE.Enum()`.

The client's fields are `Flows`, `Users`, `UserEmails`, `Sessions`, `Passwords`, `Totp`, `Passkeys`, `SocialIdentities`, `Groups`, and `ProjectConfig`. `emailauthn.WithHTTPClient` replaces `http.DefaultClient`, and `emailauthn.WithRetries(maxRetries, maxRetryDelay)` changes the retries; `WithRetries(0, 0)` turns them off. The helpers are `emailauthn.NewTokenVerifier`, `emailauthn.VerifyWebhook`, `emailauthn.ReasonOf`, and `emailauthn.UserName` and `emailauthn.SessionName`.

**Create a client**

```go
import (
	"os"

	"github.com/MicahParks/emailauthn-go"
	emailauthnv1 "github.com/MicahParks/emailauthn-go/gen/emailauthn/v1"
	"google.golang.org/protobuf/proto"
)

client := emailauthn.NewClient(os.Getenv("EMAILAUTHN_API_KEY"), os.Getenv("EMAILAUTHN_BASE_URL"))
```

**First call** `POST /emailauthn.v1.FlowService/CreateFlow`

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

## TypeScript

```bash
npm install emailauthn
```

Node 22 or later, and browsers. One ESM package with types included; import it as `emailauthn`. The clients run over `fetch`, so the same code runs on a server and in a browser; `fetch` in the options replaces the global one, and `maxRetries` and `maxRetryDelayMs` change the retries.

Requests are plain objects. Enum values drop their prefix (`FlowIntent.SIGN_IN`), a oneof is `{ case, value }`, and a message a response did not set is `undefined`. The client's properties are `flows`, `users`, `userEmails`, `sessions`, `passwords`, `totp`, `passkeys`, `socialIdentities`, `groups`, and `projectConfig`. The helpers are `createTokenVerifier`, `verifyWebhook`, `reasonOf`, and `userName` and `sessionName`.

**Create a client**

```typescript
import { createClient } from "emailauthn";

const client = createClient({
  apiKey: process.env.EMAILAUTHN_API_KEY!,
  baseUrl: process.env.EMAILAUTHN_BASE_URL!,
});
```

**First call** `POST /emailauthn.v1.FlowService/CreateFlow`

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

## Python

```bash
pip install emailauthn
```

Python 3.11 or later. With uv: `uv add emailauthn`. The SDK is built on Connect for Python (`connectrpc`) and `protobuf-py`.

`emailauthn.Client` is synchronous and `emailauthn.AsyncClient` has the same shape with awaitable methods; both are context managers and take `timeout_ms`, `http_client`, `interceptors`, `max_retries`, and `max_retry_delay_ms`. The client's attributes are `flows`, `users`, `user_emails`, `sessions`, `passwords`, `totp`, `passkeys`, `social_identities`, `groups`, and `project_config`. Requests and responses are the generated messages in `emailauthn.v1`, such as `emailauthn.v1.flow_service_pb`; a message field that is unset reads as `None`. The token verifier is `emailauthn.TokenVerifier`, or `emailauthn.AsyncTokenVerifier` for async code.

**Create a client**

```python
import os

import emailauthn

client = emailauthn.Client(
    api_key=os.environ["EMAILAUTHN_API_KEY"],
    base_url=os.environ["EMAILAUTHN_BASE_URL"],
)
```

**First call** `POST /emailauthn.v1.FlowService/CreateFlow`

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

## Kotlin

Add it from Maven Central in `build.gradle.kts`:

```kotlin
repositories {
    mavenCentral()
}

dependencies {
    implementation("com.emailauthn:emailauthn:0.1.0")
}
```

Compiled for JVM 11, for server JVMs and Android; it is tested on the JVM and has not been run on Android. Verifying an access token signed with EdDSA needs Java 15 or later. Messages are `protobuf-java` classes with the `protobuf-kotlin` DSL (`createFlowRequest { }`), and calls go over the Connect protocol on OkHttp. Every method is a `suspend` function that returns a `ResponseMessage`: a `Success` with `message`, or a `Failure` with the `ConnectException` as `cause`; `getOrThrow()` unwraps it. The client's properties are `flows`, `users`, `userEmails`, `sessions`, `passwords`, `totp`, `passkeys`, `socialIdentities`, `groups`, and `projectConfig`. A third constructor argument takes your own `OkHttpClient`, and `maxRetries` and `maxRetryDelay` change the retries. The token verifier is `com.emailauthn.TokenVerifier`.

**Create a client**

```kotlin
import com.connectrpc.getOrThrow
import com.emailauthn.EmailAuthn

val emailAuthn = EmailAuthn(
    System.getenv("EMAILAUTHN_API_KEY"),
    System.getenv("EMAILAUTHN_BASE_URL"),
)
```

**First call** `POST /emailauthn.v1.FlowService/CreateFlow`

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

## Swift

Add the package with Swift Package Manager:

```swift
dependencies: [
    .package(url: "https://github.com/MicahParks/emailauthn-swift", from: "0.1.0"),
],
targets: [
    .target(
        name: "App",
        dependencies: [
            .product(name: "EmailAuthn", package: "emailauthn-swift"),
        ]
    ),
]
```

Swift 6.2 or later, for iOS 13, macOS 10.15, tvOS 13, and watchOS 6 or later. Apple platforms only: the package is built on connect-swift, which does not compile on Linux without a patch, so the SDK's tests run there against a patched one. It has not been run on an Apple platform.

Every method is `async` and returns a `ResponseMessage` instead of throwing: read `message` and `error`, or call `result.get()`. `import EmailAuthn` also re-exports `Connect` and `SwiftProtobuf`. The client's properties are `flows`, `users`, `userEmails`, `sessions`, `passwords`, `totp`, `passkeys`, `socialIdentities`, `groups`, and `projectConfig`; `maxRetries` and `maxRetryDelay`, in seconds, change the retries. An app ships a publishable key; a secret key stays on a server. The token verifier is the actor `TokenVerifier`.

**Create a client**

```swift
import EmailAuthn
import Foundation

let environment = ProcessInfo.processInfo.environment
let emailauthn = EmailAuthnClient(
    apiKey: environment["EMAILAUTHN_API_KEY"] ?? "",
    baseURL: URL(string: environment["EMAILAUTHN_BASE_URL"] ?? "")!
)
```

**First call** `POST /emailauthn.v1.FlowService/CreateFlow`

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

## Dart

```bash
dart pub add emailauthn
```

Dart 3.11 or later, written for the Dart VM, Flutter, and the web; it is tested on the Dart VM and has not been run in Flutter or a browser. Calls speak the Connect protocol with binary Protobuf, over `dart:io` on the VM and in Flutter apps and over `fetch` on the web. Each method also takes `headers` and an abort `signal`, and `client.close()` releases idle connections.

Enum values keep their Protobuf names, such as `FlowIntent.FLOW_INTENT_SIGN_IN`. Timestamp fields have `toDateTime()`. If `User`, `Session`, or `Event` collide with another import, import the package with a prefix. The client's properties are `flows`, `users`, `userEmails`, `sessions`, `passwords`, `totp`, `passkeys`, `socialIdentities`, `groups`, and `projectConfig`; `maxRetries` and `maxRetryDelay` change the retries. The token verifier is `TokenVerifier`.

**Create a client**

```dart
import 'dart:io';

import 'package:emailauthn/emailauthn.dart';

final client = EmailAuthn(
  apiKey: Platform.environment['EMAILAUTHN_API_KEY']!,
  baseUrl: Platform.environment['EMAILAUTHN_BASE_URL']!,
);
```

**First call** `POST /emailauthn.v1.FlowService/CreateFlow`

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

## Rust

```toml
[dependencies]
emailauthn = "0.1.0"
tokio = { version = "1", features = ["macros", "rt-multi-thread"] }
```

Rust 1.88 or later. The clients are async and run on Tokio. The generated code is committed, so a build needs neither `buf` nor `protoc`.

`Client::new(api_key, base_url)` returns a `Result`: it fails if the base URL is not an `http` or `https` URL, the key cannot be sent as a header, or the platform's TLS roots cannot be loaded. `Client::builder(api_key, base_url)` takes `max_retries` and `max_retry_delay`. The client's fields are `flows`, `users`, `user_emails`, `sessions`, `passwords`, `totp`, `passkeys`, `social_identities`, `groups`, and `project_config`. The messages and enums are in `emailauthn::v1`: build a request with its `with_…` setters, and read a response with `.into_owned()`, or borrow it with `.view()`. Scalar and enum fields are `Option`s. The token verifier is `emailauthn::TokenVerifier`.

**Create a client**

```rust
use emailauthn::{Client, v1};

let client = Client::new(
    std::env::var("EMAILAUTHN_API_KEY")?,
    std::env::var("EMAILAUTHN_BASE_URL")?,
)?;
```

**First call** `POST /emailauthn.v1.FlowService/CreateFlow`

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

## Without an SDK

Every method is a `POST` with a JSON body, so any HTTP client can call the API. The [API overview](emailauthn://docs/reference.md) covers the protocol, and the instance's [OpenAPI document](https://emailauthn.com/api/openapi.json) describes every method for tools that generate code from one.

**Start a sign-in** `POST /emailauthn.v1.FlowService/CreateFlow`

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
