# emailauthn-dart

Dart client for [EmailAuthn](https://emailauthn.com): email codes and links, passwords, passkeys, social sign-in, authenticator apps, users, sessions, and groups.

## Install

```sh
dart pub add emailauthn
```

In a Flutter app, `flutter pub add emailauthn`. Dart 3.11 or later.

It is written for the Dart VM, Flutter, and the web, and has been tested on the Dart VM only: not yet in a Flutter app or a browser.

## Client

```dart
import 'dart:io';

import 'package:emailauthn/emailauthn.dart';

final client = EmailAuthn(
  apiKey: Platform.environment['EMAILAUTHN_API_KEY']!,
  baseUrl: Platform.environment['EMAILAUTHN_BASE_URL']!,
);
```

`baseUrl` is your instance's public URL plus `/api`, such as `https://auth.example.com/api`. A backend reads a secret key (`ea_sk_…`) from an environment variable; an app passes a publishable key (`ea_pk_…`). The key is sent as `Authorization: Bearer <key>`; a user's access token in its place calls the self-service methods as that user.

The client holds one generated [Connect](https://connectrpc.com) client per service: `client.flows`, `client.users`, `client.userEmails`, `client.sessions`, `client.passwords`, `client.totp`, `client.passkeys`, `client.socialIdentities`, `client.groups`, and `client.projectConfig`. Calls speak the Connect protocol with binary Protobuf, over `dart:io` on the VM and in Flutter apps and over `fetch` on the web. Each method also takes `headers` and an abort `signal`. `client.close()` releases idle connections.

A call refused with `RATE_LIMITED` whose `google.rpc.RetryInfo` asks for at most `maxRetryDelay` (default 2 seconds) is retried after that delay plus up to 100 ms of jitter, at most `maxRetries` times (default 2; `0` turns retries off); the call's `signal` ends the wait. An hourly limit asks for the time to the next clock hour, so it throws at once unless the hour is under 2 seconds away.

```dart
final patient = EmailAuthn(
  apiKey: apiKey,
  baseUrl: baseUrl,
  maxRetries: 4,
  maxRetryDelay: const Duration(seconds: 5),
);
```

Enum values keep their Protobuf names, such as `FlowIntent.FLOW_INTENT_SIGN_IN`. Timestamp fields have `toDateTime()`. Members of a `oneof`, such as `FlowInput`'s, are set by naming one: `FlowInput(emailCode: code)`, `FlowInput(skip: Empty())`. If `User`, `Session`, `Flow`, `Group`, or `Event` collide with another import, import this package with a prefix.

## Sign in

Every sign-in is a flow. Create one for the address; EmailAuthn emails a code and a link. Keep the flow's name and its flow token: every later call for the flow needs them.

```dart
final created = await client.flows.createFlow(
  CreateFlowRequest(
    intent: FlowIntent.FLOW_INTENT_SIGN_IN,
    email: 'ada@example.com',
  ),
);
final flowName = created.flow.name;
final flowToken = created.flowToken;
```

A backend calling with a secret key passes the visitor's `endUserIpAddress` and `endUserAgent` on each flow call; they are recorded on the session. With a secret key, `sendEmail: SendEmailInput(delivery: EmailDelivery.EMAIL_DELIVERY_RETURNED)` sends nothing and returns `created.code` and `created.link` for you to deliver.

Submit the code the user typed. When the flow is done, the result holds the user and the session's tokens.

```dart
final advanced = await client.flows.advanceFlow(
  AdvanceFlowRequest(
    name: flowName,
    flowToken: flowToken,
    input: FlowInput(emailCode: code),
  ),
);
if (advanced.hasResult()) {
  final user = advanced.result.user;
  final accessToken = advanced.result.accessToken;
  final refreshToken = advanced.result.refreshToken;
}
```

Until then, `advanced.flow.step` says what to ask for next: a code, a password, a passkey, a second factor, an enrollment. Passwords, passkeys, social sign-in, and authenticator apps are inputs to the same flow (`FlowInput`); the project's sign-in policy decides which it offers. `getFlow` reads the flow's state and step again:

```dart
final current = await client.flows.getFlow(
  GetFlowRequest(name: flowName, flowToken: flowToken),
);
print(current.flow.state);
print(current.flow.step);
```

The email's link is one of the project's redirect URIs with a `token` query parameter. The page or deep-link handler behind that URI exchanges it, with the flow token this browser or app holds. A server with a secret key sends `flow: flowName` instead: a secret key's flow token is ignored.

```dart
final verified = await client.flows.verifyEmailLink(
  VerifyEmailLinkRequest(
    linkToken: callbackUri.queryParameters['token']!,
    flowToken: flowToken,
  ),
);
if (verified.hasResult()) {
  final accessToken = verified.result.accessToken;
  final refreshToken = verified.result.refreshToken;
}
```

A link opened in another browser returns `verified.approval` instead: the person there approves or denies with a second `verifyEmailLink` carrying `decision`. Once approved, `getFlow` shows the flow completed with `approvedElsewhere` true: in the browser that started the flow, ask the person to continue as the flow's `email`, then take the result, once, with `AdvanceFlowRequest(name: flowName, flowToken: flowToken, collect: CollectInput(confirmed: true))`; without the confirmation the call fails with `CONFIRMATION_REQUIRED`.

## Sessions

The access token is a short-lived JWT. The refresh token is single use: each refresh returns its replacement, and presenting a spent one revokes the session.

```dart
final refreshed = await client.sessions.refreshSession(
  RefreshSessionRequest(refreshToken: refreshToken),
);
print(refreshed.accessToken);
print(refreshed.refreshToken);

await client.sessions.revokeSession(
  RevokeSessionRequest(refreshToken: refreshed.refreshToken),
);
```

A secret key may also revoke by name, `RevokeSessionRequest(name: 'projects/…/users/…/sessions/…')`, and call `revokeUserSessions`, `authenticateSession`, `getSession`, and `listSessions`.

## Publishable keys

A publishable key may call only:

- the four `client.flows` methods: `createFlow`, `getFlow`, `advanceFlow`, `verifyEmailLink`
- `client.sessions.refreshSession`
- `client.sessions.revokeSession`, by refresh token
- `client.projectConfig.getProjectConfig`

Every other method fails with `SECRET_KEY_REQUIRED`, and so do `EMAIL_DELIVERY_RETURNED`, `skipSession`, `requestId`, and naming a `user` or `session` on `createFlow`. From a browser the page's origin must be one of the project's allowed origins, or the call fails with `ORIGIN_NOT_ALLOWED`; a native app sends no `Origin` and is not restricted. Ship a publishable key in an app, never a secret key.

## Errors

A failed call throws `ConnectException` with a Connect `code`. `reasonOf` returns its reason, an `ErrorReason`. Branch on the reason, not the message:

```dart
try {
  await client.flows.advanceFlow(
    AdvanceFlowRequest(
      name: flowName,
      flowToken: flowToken,
      input: FlowInput(emailCode: code),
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

`reasonOf` returns `ERROR_REASON_UNSPECIFIED` for `null`, for an error that is not from EmailAuthn, and for a reason newer than this version of the SDK. The reason comes from the error's `google.rpc.ErrorInfo` detail, whose domain is `errorDomain`.

## Access tokens

This and webhooks belong on a server; an app holds only a publishable key and its own tokens.

`TokenVerifier` verifies an access token locally against the project's published keys. Its issuer, `{base URL}/projects/{project}`, is the "Token issuer" on the project's API keys page, and `verifier.project` is the project ID in it. Create one verifier when your server starts and share it:

```dart
import 'dart:io';

import 'package:emailauthn/emailauthn.dart';

final tokenVerifier = TokenVerifier(Platform.environment['EMAILAUTHN_ISSUER']!);

Future<({AccessTokenClaims claims, String user, String session})?> authenticate(
  TokenVerifier verifier,
  String authorization,
) async {
  if (!authorization.startsWith('Bearer ')) {
    return null;
  }
  final AccessTokenClaims claims;
  try {
    claims = await verifier.verify(authorization.substring(7));
  } on InvalidTokenException {
    return null;
  }
  return (
    claims: claims,
    user: userName(verifier.project, claims.subject),
    session: sessionName(verifier.project, claims.subject, claims.sessionId),
  );
}
```

`authenticate(tokenVerifier, authorizationHeader)` returns `null` for a missing or invalid token (answer 401), or the claims with the user's and the session's names.

The verifier accepts RS256, ES256, and EdDSA and nothing else. It checks `typ` `at+jwt` (so an ID token is refused), the signature against the key the token's `kid` names, `iss`, that `aud` is the project ID or, for an OpenID Connect session, an array that contains it, `exp` (and `nbf` when present), and that `sub` and `sid` are present. A failure throws `InvalidTokenException`, whose `reason` says which check failed and whose `cause` holds the underlying error, if any. An issuer that is not an http or https URL ending in `/projects/{project}` throws `ArgumentError`.

`verify` returns `AccessTokenClaims`: `issuer`, `subject` (the user ID), `audience` (always a list), `expiresAt`, `issuedAt`, `tokenId`, `sessionId`, `clientId` (the project, or the OpenID Connect client), `authTime`, `acr` (`aal1` or `aal2`), `amr`, `scope` (`null` outside OpenID Connect sessions), `email`, `emailVerified`, `groups` (group IDs), `externalId` (or `null`), and `claims` (the user's custom claims, a JSON object). Times are UTC `DateTime`s; `issuedAt` and `authTime` are `null` when absent. Claims it does not know are ignored.

The verifier fetches `{issuer}/.well-known/jwks.json` on its first verification, not when it is created, and again when its copy is older than 10 minutes or a token names a key it lacks, at most once every 30 seconds. Concurrent verifications wait on one fetch. A failed refresh keeps the keys it has; with none, verification fails. A fetch times out after 10 seconds. It fetches with a new `http.Client` each time, closed after; pass `httpClient` to use your own. It uses no `dart:io`, so it also runs on the web.

Local verification does not see a revoked session until its access token expires. `client.sessions.authenticateSession` asks the server, and does.

## Names

`sub` and `sid` are bare IDs; the API takes `projects/{project}/users/{user}` and `projects/{project}/users/{user}/sessions/{session}`. `userName(project, user)` and `sessionName(project, user, session)` build them. `parseUserName(name)` returns `(project:, user:)` and `parseSessionName(name)` returns `(project:, user:, session:)`, each throwing a `FormatException` for a name the server would refuse.

## Webhooks

Verify the signature over the raw request body before trusting it:

```dart
import 'dart:io';

import 'package:emailauthn/emailauthn.dart';

int handleWebhook(String? signatureHeader, List<int> body) {
  try {
    final event = verifyWebhook(
      secret: Platform.environment['EMAILAUTHN_WEBHOOK_SECRET']!,
      signatureHeader: signatureHeader,
      body: body,
    );
    if (event.type == EventType.EVENT_TYPE_USER_CREATED) {
      print('${event.endUser} ${event.email}');
    }
    return 204;
  } on WebhookSignatureException {
    return 400;
  }
}
```

`secret` is the endpoint's signing secret (`whsec_…`), `signatureHeader` the value of the `EmailAuthn-Signature` header (`webhookSignatureHeader`), and `body` the bytes as received. `verifyWebhook` checks the header (`t=…,v1=…`, HMAC-SHA256 of `{t}.{body}` with the secret) in constant time and refuses a timestamp further than `tolerance` from now (`defaultWebhookTolerance`, five minutes). Of several `v1` values, one match is enough. A failed check, a missing header included, throws `WebhookSignatureException`, whose `reason` says which; an empty secret throws `ArgumentError`; a body that is signed but is not JSON throws `FormatException`.

`event.type` is an `EventType` such as `EventType.EVENT_TYPE_USER_CREATED`; an event type newer than this SDK reads as `EVENT_TYPE_UNSPECIFIED`. `event.endUser` names the user the event concerns, `event.user` is that user as it was when the event was written, and `event.session` is set for session events. The `EmailAuthn-Event-Id` header (`webhookEventIdHeader`) is the same on every retry of one event: use it to deduplicate.

## Development

`lib/src/gen/` is generated from `proto/emailauthn/v1` in the [EmailAuthn repository](https://github.com/MicahParks/emailauthn) by `clients/generate.sh dart` (protoc_plugin 25.1.0, connect-dart 2.0.1). Everything else is copied from `clients/dart/` in that repository. Change it there and regenerate; do not edit this repository by hand.

Using the package and working on it both need Dart 3.11 or later; CI runs the suite on 3.11 and on stable.

`test/token_test.dart` tests the verifier against tokens and keys the server made. `test/readme/` holds the README's token code; `test/readme_test.dart` runs it against the same tokens, serving their key set on 127.0.0.1:18473. `test/webhook_test.dart` checks `verifyWebhook` against a webhook the server signed. `example/roundtrip.dart` signs in against a real instance with that code when `EMAILAUTHN_API_KEY` is set.

```sh
dart pub get
dart analyze
dart test
EMAILAUTHN_API_KEY=ea_sk_… EMAILAUTHN_BASE_URL=http://localhost:8080/api EMAILAUTHN_ISSUER=http://localhost:8080/api/projects/<project> dart run example/roundtrip.dart
```

## License

Apache-2.0, copyright Hypoxia, LLC. See [LICENSE](LICENSE).
