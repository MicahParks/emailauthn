# Webhooks

A webhook endpoint is a URL of yours that receives a project's security events as signed `POST` requests. Use one to keep your app in step with EmailAuthn: create a row when a user signs up, clean up when one is deleted, or raise an alert when a spent refresh token turns up again. Every event a project writes to its [security log](emailauthn://docs/security/security-log.md) can go to its endpoints, within seconds of the change.

## Add an endpoint

Open the project's **Webhooks** page and add your URL. A project's developers, admins, and owners can add, change, and delete endpoints; any member can see them ([Roles and members](emailauthn://docs/manage/roles.md)).

- **The URL** is an absolute `https` or `http` URL with a host, at most 2,000 characters, with no user name or password in it. It may resolve to a private or loopback address, so an instance can deliver to a service inside your network.
- **The event types** are the ones the endpoint receives. Choose none to receive every type, the project's configuration changes included: an endpoint that receives everything also receives its own `webhook_endpoint.created`.
- **The signing secret** starts with `whsec_`. It is shown once, when you create the endpoint and each time you rotate it. Store it as a secret on the server that receives the events; the samples on this page read it from `EMAILAUTHN_WEBHOOK_SECRET`.

Each project has its own endpoints, and an endpoint receives only its own project's events. A project with no email provider delivers its events too, so you can build your handler before you send real email.

### From the management API

The same endpoints are `WebhookService` in the [management API](emailauthn://docs/manage/management-api.md). This call creates one that receives two types:

```bash
curl https://auth.example.com/api/emailauthn.admin.v1.WebhookService/CreateWebhookEndpoint \
  -H "Authorization: Bearer $EMAILAUTHN_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "parent": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859",
    "webhookEndpoint": {
      "uri": "https://app.example.com/webhooks/emailauthn",
      "eventTypes": ["EVENT_TYPE_USER_CREATED", "EVENT_TYPE_USER_DELETED"]
    }
  }'
```

`EMAILAUTHN_TOKEN` holds a personal access token (`ea_pat_…`) or the bootstrap token (`ea_bt_…`). The response's `webhookEndpoint` has the endpoint's `name`, `projects/{project}/webhookEndpoints/{webhook_endpoint}`, and its `secret`, which no later read returns. In the API, an event type is its enum name, such as `EVENT_TYPE_USER_CREATED`; an empty `eventTypes` receives every type.

| Method                                          | Does                                                                                                                                                                                         |
| ----------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `CreateWebhookEndpoint`                         | Adds an endpoint and returns its secret. With a `requestId`, a retry from the same caller with the same ID within 24 hours returns the first response, secret included, and creates nothing. |
| `GetWebhookEndpoint`, `ListWebhookEndpoints`    | Read endpoints, without their secrets.                                                                                                                                                       |
| `UpdateWebhookEndpoint`                         | Changes the fields its `updateMask` names: `uri`, `eventTypes`, `disabled`.                                                                                                                  |
| `DeleteWebhookEndpoint`                         | Deletes the endpoint and its delivery history.                                                                                                                                               |
| `RotateWebhookEndpointSecret`                   | Replaces the secret and returns the new one.                                                                                                                                                 |
| `SendTestWebhook`                               | Queues a sample event for the endpoint.                                                                                                                                                      |
| `ListWebhookDeliveries`, `RetryWebhookDelivery` | Read the endpoint's deliveries, newest first, and send one again.                                                                                                                            |

A URL that breaks the rules above, or an event type the instance does not know, fails with `INVALID_ARGUMENT`.

## Events to subscribe to

Most apps need a handful of types. These are the ones an app commonly acts on:

| Type                                      | Sent when                                                                         | Read                                                                                                                                                                                                  |
| ----------------------------------------- | --------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `user.created`                            | A user was created: at sign-up, by the API, by an import, or by a social sign-in. | `user`; `detail.source` says which (`sign_in`, `api`, `import`, `social`).                                                                                                                            |
| `user.updated`                            | A user's fields changed.                                                          | `user`; `detail.fields` names what changed.                                                                                                                                                           |
| `user.deleted`                            | A user was deleted.                                                               | `target.resource`, the deleted user's name, and `email`. There is no `user`: it no longer exists.                                                                                                     |
| `user.blocked`, `user.unblocked`          | A user was blocked or unblocked.                                                  | `user`.                                                                                                                                                                                               |
| `user.email_verified`                     | A user proved control of an address.                                              | `email`, `user`.                                                                                                                                                                                      |
| `user.primary_email_changed`              | A user's primary address changed.                                                 | `user.email`.                                                                                                                                                                                         |
| `sign_in.succeeded`                       | A sign-in completed.                                                              | `user`, `session`; `detail.factors` lists the factors used.                                                                                                                                           |
| `session.revoked`                         | A session, or every session of a user, was revoked.                               | `detail.cause` says why, such as `sign_out`, `secret_key`, `admin`, `password_changed`, `address_proven`, or `reuse_detected`; `session` when one session ended, `detail.count` when all of them did. |
| `session.reuse_detected`                  | A spent refresh token was presented, and its session was revoked.                 | `user`, `session`.                                                                                                                                                                                    |
| `password.changed`, `password.reset`      | A user changed their password, or reset a forgotten one.                          | `user`.                                                                                                                                                                                               |
| `mfa.totp_enrolled`, `passkey.registered` | A user added an authenticator app or a passkey.                                   | `user`.                                                                                                                                                                                               |

The [security log](emailauthn://docs/security/security-log.md) lists every type and says when each is written. [Events](emailauthn://docs/reference/events.md) is the reference for the payload and every type's enum name.

One action can write several events. A first sign-in writes `user.created`, `challenge.verified`, `session.created`, and `sign_in.succeeded`, among others; subscribe to the one that means what you need.

## The request

Each delivery is one `POST` to your URL.

| Header                   | Value                                                                                                                     |
| ------------------------ | ------------------------------------------------------------------------------------------------------------------------- |
| `Content-Type`           | `application/json`                                                                                                        |
| `User-Agent`             | `emailauthn-webhooks/1`                                                                                                   |
| `EmailAuthn-Event`       | The event type in its dotted form, such as `sign_in.succeeded`.                                                           |
| `EmailAuthn-Event-Id`    | Identifies the event: the same on every retry and redelivery, and for every endpoint that receives it. Deduplicate on it. |
| `EmailAuthn-Delivery-Id` | This endpoint's delivery of the event. The same on every attempt.                                                         |
| `EmailAuthn-Signature`   | `t={unix seconds},v1={hex HMAC-SHA256}`. See [Verify the signature](#verify-the-signature).                               |

The body is the event's [`Event`](emailauthn://docs/reference/events.md) message as JSON, in the standard Protobuf JSON form: lowerCamelCase field names, enum values by name, timestamps as RFC 3339 strings. Inside the body, `type` is the enum name, such as `EVENT_TYPE_SIGN_IN_SUCCEEDED`.

**sign_in.succeeded**

```json
{
  "name": "events/01a1be05-6406-7b10-a96f-a56e970718a1",
  "type": "EVENT_TYPE_SIGN_IN_SUCCEEDED",
  "createTime": "2026-11-09T01:55:41.758692980Z",
  "project": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859",
  "outcome": "EVENT_OUTCOME_SUCCESS",
  "reason": "",
  "actor": {
    "kind": "EVENT_ACTOR_KIND_API_KEY",
    "id": "01a1be04-5891-7c3a-8e2f-6b4d9a1c7e05",
    "label": "Server (ea_sk_AbCd…)",
    "agent": ""
  },
  "email": "ada@example.com",
  "endUser": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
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
    "displayName": ""
  },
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
    "oidcClientId": "",
    "revokeCause": "SESSION_REVOKE_CAUSE_UNSPECIFIED"
  },
  "ipAddress": "203.0.113.7",
  "userAgent": "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)",
  "requestId": "01a1be05-63f0-7a52-8d11-4c0e9b7a2f36",
  "source": "EVENT_SOURCE_API",
  "oidcClientId": "",
  "detail": {
    "aal": 1,
    "amr": [
      "email"
    ],
    "factors": [
      "email_code"
    ],
    "intent": "sign_in",
    "new_device": false,
    "user_created": true
  }
}
```

| Field                      | Holds                                                                                                                                                              |
| -------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `name`                     | `events/{event}`: the event in the project's security log. The same on every retry.                                                                                |
| `type`, `createTime`       | What happened, and when.                                                                                                                                           |
| `project`                  | `projects/{project}`.                                                                                                                                              |
| `outcome`, `reason`        | Whether the action succeeded, and on a failure why, as the error reason in lowercase (`code_incorrect`).                                                           |
| `actor`                    | Who acted: a user, a dashboard account, an API key, a token, or the instance itself, with a `label` such as an address.                                            |
| `target`                   | What was acted on, such as the session of `session.revoked`, with its `resource` name.                                                                             |
| `email`, `endUser`, `user` | The address the event concerns, the user's name, and the user as it was when the event was written.                                                                |
| `session`                  | The session, for sign-ins and session events.                                                                                                                      |
| `ipAddress`, `userAgent`   | Where the request came from. For a secret-key call, the `endUserIpAddress` and `endUserAgent` your backend forwarded, when it forwarded them.                      |
| `source`                   | Through which surface: the product API, the hosted sign-in page, the dashboard, the management API, the MCP server, the OpenID Connect endpoints, or the instance. |
| `detail`                   | What is particular to the type.                                                                                                                                    |

Read the fields you know and ignore the rest: new fields and new event types are added over time.

### What a payload never holds

A payload never carries a secret, a sign-in code or link, a token of any kind, or a password: not in `detail`, and not in the `user` or `session` it includes. It never carries the endpoint's signing secret. `user` is the product API's `User` without `emails`, `groups`, and `credentials`. `metadata` and `customClaims` are included, so treat a payload as you treat your user records.

## Verify the signature

Anyone can post to your URL, so verify every request before you act on it. The signature is an HMAC-SHA256, keyed with the endpoint's signing secret, over the timestamp, a dot, and the raw request body. Every SDK verifies it for you and returns the event.

**Verify a webhook**

Go:

```go
func webhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		http.Error(w, "unreadable body", http.StatusBadRequest)
		return
	}
	event, err := emailauthn.VerifyWebhook(
		os.Getenv("EMAILAUTHN_WEBHOOK_SECRET"),
		r.Header.Get(emailauthn.WebhookSignatureHeader),
		body,
		emailauthn.DefaultWebhookTolerance,
	)
	if err != nil {
		http.Error(w, "invalid signature", http.StatusBadRequest)
		return
	}
	switch event.GetType() {
	case emailauthnv1.EventType_EVENT_TYPE_USER_CREATED:
		welcome(event.GetUser())
	}
	w.WriteHeader(http.StatusNoContent)
}
```

TypeScript:

```typescript
import {
  EventType,
  WebhookSignatureError,
  verifyWebhook,
  webhookSignatureHeader,
} from "emailauthn";

export async function POST(request: Request): Promise<Response> {
  try {
    const event = await verifyWebhook({
      secret: process.env.EMAILAUTHN_WEBHOOK_SECRET!,
      signature: request.headers.get(webhookSignatureHeader),
      body: await request.text(),
    });
    if (event.type === EventType.USER_CREATED) {
      console.log("user created:", event.user?.name);
    }
    return new Response(null, { status: 204 });
  } catch (error) {
    if (error instanceof WebhookSignatureError) {
      return new Response("invalid signature", { status: 400 });
    }
    throw error;
  }
}
```

Python:

```python
import os
from http.server import BaseHTTPRequestHandler

from emailauthn import WEBHOOK_SIGNATURE_HEADER, WebhookSignatureError, verify_webhook
from emailauthn.v1.event_pb import EventType


class WebhookHandler(BaseHTTPRequestHandler):
    def do_POST(self) -> None:
        body = self.rfile.read(int(self.headers.get("Content-Length", "0")))
        try:
            event = verify_webhook(
                os.environ["EMAILAUTHN_WEBHOOK_SECRET"],
                self.headers[WEBHOOK_SIGNATURE_HEADER],
                body,
            )
        except WebhookSignatureError:
            self.send_error(400)
            return
        if event.type is EventType.USER_CREATED:
            print(event.end_user, event.email)
        self.send_response(204)
        self.end_headers()
```

Kotlin:

```kotlin
import com.emailauthn.WEBHOOK_SIGNATURE_HEADER
import com.emailauthn.WebhookSignatureException
import com.emailauthn.v1.EventType
import com.emailauthn.verifyWebhook
import com.sun.net.httpserver.HttpHandler

val webhook = HttpHandler { exchange ->
    val status = try {
        val event = verifyWebhook(
            secret = System.getenv("EMAILAUTHN_WEBHOOK_SECRET"),
            signatureHeader = exchange.requestHeaders.getFirst(WEBHOOK_SIGNATURE_HEADER),
            body = exchange.requestBody.readBytes(),
        )
        if (event.type == EventType.EVENT_TYPE_USER_CREATED) {
            println("${event.endUser} ${event.email}")
        }
        204
    } catch (e: WebhookSignatureException) {
        400
    }
    exchange.sendResponseHeaders(status, -1)
    exchange.close()
}
```

Swift:

```swift
import EmailAuthn
import Foundation

func webhookStatus(signatureHeader: String?, body: Data) throws -> Int {
    do {
        let event = try verifyWebhook(
            secret: ProcessInfo.processInfo.environment["EMAILAUTHN_WEBHOOK_SECRET"] ?? "",
            signatureHeader: signatureHeader,
            body: body
        )
        if event.type == .userCreated {
            print(event.endUser, event.email)
        }
        return 204
    } catch is WebhookSignatureError {
        return 400
    }
}
```

Dart:

```dart
import 'dart:io';

import 'package:emailauthn/emailauthn.dart';

Future<void> webhook(HttpRequest request) async {
  final body = [for (final chunk in await request.toList()) ...chunk];
  try {
    final event = verifyWebhook(
      secret: Platform.environment['EMAILAUTHN_WEBHOOK_SECRET']!,
      signatureHeader: request.headers.value(webhookSignatureHeader),
      body: body,
    );
    if (event.type == EventType.EVENT_TYPE_USER_CREATED) {
      print('${event.endUser} ${event.email}');
    }
    request.response.statusCode = HttpStatus.noContent;
  } on WebhookSignatureException {
    request.response.statusCode = HttpStatus.badRequest;
  }
  await request.response.close();
}
```

Rust:

```rust
use emailauthn::{DEFAULT_WEBHOOK_TOLERANCE, EventType, WebhookError, verify_webhook};

let status = match verify_webhook(secret, signature_header, body, DEFAULT_WEBHOOK_TOLERANCE) {
    Ok(event) => {
        if event.r#type == Some(EventType::UserCreated.into()) {
            println!("{:?} {:?}", event.end_user, event.email);
        }
        204
    }
    Err(WebhookError::InvalidSignature(_)) => 400,
    Err(err) => return Err(err.into()),
};
```

To verify without an SDK:

1. Split the `EmailAuthn-Signature` header on commas, and read the value after `t=` and the value after `v1=`.
2. Compute HMAC-SHA256 over the bytes `{t}.{body}`: the timestamp exactly as it appears in the header, a period, and the request body exactly as you received it. The key is the whole secret string, `whsec_` included, as UTF-8 bytes.
3. Hex-encode the result in lowercase and compare it with `v1` in constant time.
4. Reject the request when `t` is more than five minutes before or after your server's clock.

`t` is the time of this attempt, not of the event: EmailAuthn signs every attempt afresh, so a retry a day later carries a new timestamp and passes the check. The five minutes are the SDKs' default tolerance, and yours to change; keep your server's clock in sync so a valid request is not refused.

> **Warning:** Verify against the raw body, before any JSON parsing. Parsing and
> re-serializing changes whitespace and key order, and the signature will no
> longer match.

### Replays and duplicates

The timestamp check refuses a captured request replayed after five minutes. Within those five minutes, and for retries EmailAuthn sends itself, deduplicate on `EmailAuthn-Event-Id`: record each ID you have processed, and answer `2xx` without acting again when an ID comes back. Keep the IDs for at least as long as the retry schedule below runs, about two days, or for 30 days to also cover redeliveries from the dashboard.

## Respond

Answer with any `2xx` status within 10 seconds. EmailAuthn sends one endpoint's deliveries one after another, so answer quickly and do slow work after you respond. A slow endpoint can delay the other endpoints of its project, never another project's or the instance's security-event webhook.

Anything else is a failure and is retried: another status, a timeout, or a connection or TLS error. Redirects are not followed, so a `3xx` is a failure too. Your response's status and the first 500 bytes of its body are kept with the delivery, where the dashboard shows them.

## Retries

A failed delivery is retried up to seven more times, waiting longer each time.

| After attempt | Wait before the next |
| ------------- | -------------------- |
| 1             | 1 minute             |
| 2             | 5 minutes            |
| 3             | 30 minutes           |
| 4             | 2 hours              |
| 5             | 6 hours              |
| 6             | 12 hours             |
| 7             | 24 hours             |

After the eighth attempt fails, about 45 hours after the first, the delivery is marked failed and is not tried again on its own. Two failures are not retried at all: a delivery to an endpoint that has been disabled, and one whose signing secret the instance can no longer decrypt because the [encryption key](emailauthn://docs/self-hosting/encryption-keys.md) that sealed it was removed. Rotate the secret to fix the second.

Every attempt sends the same body; only `t` and the signature change.

### At least once, in no set order

Delivery is at least once. A retry can repeat an event you already processed: you may have acted and then answered too late, or your `2xx` may have been lost on the way back. Deduplicate on `EmailAuthn-Event-Id`.

Do not rely on order. A retried event arrives after events written later, and an instance with several replicas can send two batches at once. Use `createTime` to order events, or read the current state from the [product API](emailauthn://docs/reference.md), such as `GetUser`, when it matters.

## Delivery history

The project's **Webhooks** page lists each endpoint's deliveries, newest first: the event, its state, the number of attempts, your response, and when the last attempt was made and the next is due. A delivery shows the body that was posted, your response, and its event ID and delivery ID. Deliveries and their bodies are kept for 30 days.

From there you can:

- **Send a test event.** It queues a sample `user.created` for the endpoint, with the address `test@example.com` and a user that does not exist. The sample is delivered and signed like any event, but it is not written to the security log.
- **Retry a delivery now**, one that failed or is waiting for its next attempt. It goes out within a few seconds with the same body, event ID, and delivery ID. If that attempt fails, the delivery picks up its schedule where it was, or is marked failed again when its eight attempts are spent.

`ListWebhookDeliveries`, `SendTestWebhook`, and `RetryWebhookDelivery` do the same from the management API, where `RetryWebhookDelivery` also sends a delivery that succeeded again. A delivery's state there is `PENDING` before its first attempt, then `SUCCEEDED`, `RETRYING` while another attempt is scheduled, or `FAILED`.

## Rotate the secret

Rotating replaces the secret at once: every attempt from then on, retries of earlier events included, is signed with the new secret, and the old one stops working. Deploy the new secret to your handler right after you rotate; deliveries that fail in between are retried on the schedule above.

To rotate with no failed attempts, add a second endpoint for the same URL, make your handler accept a signature from either secret, then delete the old endpoint. Both endpoints receive each event with the same `EmailAuthn-Event-Id`, so deduplication absorbs the doubles.

## Disable or delete an endpoint

A disabled endpoint receives nothing. Events written while it is disabled are not queued for it, and its deliveries still waiting for an attempt are marked failed. Enabling it again resumes delivery from new events on.

Deleting an endpoint deletes its delivery history with it.

## Every project at once

An instance can also send every event of every project, and of the instance itself, to one URL of its own: `EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_URL`, signed with `EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_SECRET`. It is set in the instance's configuration rather than in a project, for a log pipeline that collects every project's events. Its requests, signatures, and retries are the ones on this page. [Export and stream events](emailauthn://docs/security/export-and-streaming.md) covers it.
