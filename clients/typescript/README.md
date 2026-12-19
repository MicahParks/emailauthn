# emailauthn-js

The TypeScript and JavaScript SDK for [EmailAuthn](https://emailauthn.com): sign-in by email code and link, password, passkey, social provider, and authenticator app; users, sessions, and groups. One ESM package, types included, for Node 22+ and browsers.

## Install

```sh
npm install emailauthn
```

Node.js 22 or later, or a browser. The package is ES modules only.

## Client

```ts
import { createClient } from "emailauthn";

const client = createClient({
  apiKey: process.env.EMAILAUTHN_API_KEY!,
  baseUrl: process.env.EMAILAUTHN_BASE_URL!,
});
```

`baseUrl` is your instance's public URL plus `/api`, such as `https://auth.example.com/api`. The client holds one [Connect](https://connectrpc.com) client per service over `fetch`, so the same code runs on a server and in a browser: `client.flows`, `client.users`, `client.userEmails`, `client.sessions`, `client.passwords`, `client.totp`, `client.passkeys`, `client.socialIdentities`, `client.groups`, and `client.projectConfig`. The key is sent as `Authorization: Bearer <key>`. A secret key (`ea_sk_…`) stays on your server; a browser or an app gets a publishable key (`ea_pk_…`), and a user's access token in its place calls the self-service methods as that user. `fetch` in the options replaces the global one.

A call refused with `RATE_LIMITED` whose `google.rpc.RetryInfo` asks for at most 2 seconds is retried after that delay plus up to 100 ms of jitter, at most twice; the wait ends with the call's `signal`. An hourly limit asks for the time to the next clock hour, so it rejects at once unless the hour is under 2 seconds away. `maxRetries` (default 2; `0` turns retries off) and `maxRetryDelayMs` (default 2000) in the options change both.

Requests are plain objects. Enum values drop their prefix (`FlowIntent.SIGN_IN`), a oneof is `{ case, value }`, and a resource a response did not set is `undefined`.

## Sign in

Every sign-in is a flow. Create one for the address; EmailAuthn emails a code and a link. Keep the flow's name and its flow token: every later call for the flow needs them.

```ts
import { FlowIntent } from "emailauthn";

const created = await client.flows.createFlow({ intent: FlowIntent.SIGN_IN, email: "ada@example.com" });
const name = created.flow!.name;
const flowToken = created.flowToken;
```

Submit the code the user typed. When the flow is done, the result holds the user and the session's tokens.

```ts
const advanced = await client.flows.advanceFlow({
  name,
  flowToken,
  action: { case: "input", value: { input: { case: "emailCode", value: code } } },
});
if (advanced.result) {
  const { user, accessToken, refreshToken } = advanced.result;
}
```

Until then, `advanced.flow?.step` says what to ask for next: a code, a password, a passkey, a second factor, an enrollment. Passwords, passkeys, social sign-in, and authenticator apps are inputs to the same flow (`FlowInput`); the project's sign-in policy decides which it offers. `client.flows.getFlow({ name, flowToken })` reads the flow's state and step again. In a browser, the drop-in sign-in elements of `@micahparks/emailauthn-web` drive the whole flow.

The email's link is one of the project's redirect URIs with a `token` query parameter. The handler at that URI exchanges it, naming the flow this browser started: a secret key sends `flow`, the name the backend kept; a publishable key in the browser sends `flowToken` instead, and a secret key's `flowToken` is ignored.

```ts
const linkToken = new URL(request.url).searchParams.get("token") ?? "";

const verified = await client.flows.verifyEmailLink({ linkToken, flow: name });
const tokens = verified.result;
```

A link opened in another browser returns `approval` instead: the person there approves or denies. Once approved, the flow's `approvedElsewhere` is true: in the browser that started the flow, ask the person to continue as the flow's `email`, then take the result, once, with `advanceFlow` and `action: { case: "collect", value: { confirmed: true } }`; without the confirmation the call fails with `CONFIRMATION_REQUIRED`. A code and a link from one email share one challenge: using either spends both.

## Sessions

The access token is a short-lived JWT. The refresh token is single use: each refresh returns its replacement, and presenting a spent one revokes the session.

```ts
const refreshed = await client.sessions.refreshSession({ refreshToken });

await client.sessions.revokeSession({
  target: { case: "refreshToken", value: refreshed.refreshToken },
});
```

A secret key may also revoke by name (`target: { case: "name", value: "projects/…/users/…/sessions/…" }`) and call `revokeUserSessions`, `authenticateSession`, `getSession`, and `listSessions`.

## Publishable keys

A publishable key may call only the four `flows` methods, `sessions.refreshSession`, `sessions.revokeSession` by refresh token, and `projectConfig.getProjectConfig`. Every other method, `EmailDelivery.RETURNED`, and `skipSession` need a secret key and fail with `SECRET_KEY_REQUIRED`. A browser's origin must be one of the project's allowed origins, or the call fails with `ORIGIN_NOT_ALLOWED`.

## Errors

Every failure is a `ConnectError` carrying a reason. Branch on the reason, not the message.

```ts
import { ErrorReason, reasonOf } from "emailauthn";

try {
  await client.flows.advanceFlow(request);
} catch (error) {
  switch (reasonOf(error)) {
    case ErrorReason.CODE_INCORRECT:
      return "That code is not right.";
    case ErrorReason.CHALLENGE_EXPIRED:
    case ErrorReason.CHALLENGE_FAILED:
      return "Ask for a new code.";
    case ErrorReason.FLOW_EXPIRED:
    case ErrorReason.FLOW_FAILED:
      return "Start again.";
    default:
      throw error;
  }
}
```

`reasonOf` returns `ErrorReason.UNSPECIFIED` for anything that is not an EmailAuthn error and for a reason newer than this version of the SDK. `ConnectError.from(error).code` gives the Connect `Code`; both are exported.

## Access tokens

Verify an access token locally against the project's published keys. The issuer, `{baseUrl}/projects/{project}`, is the "Token issuer" on the project's API keys page. Create the verifier once.

```ts
import { createTokenVerifier, sessionName, userName } from "emailauthn";

const verifier = createTokenVerifier({ issuer: "https://auth.example.com/api/projects/<project>" });

const claims = await verifier.verify(accessToken);
const user = userName(verifier.project, claims.sub);
const session = sessionName(verifier.project, claims.sub, claims.sid);
```

The verifier uses [jose](https://github.com/panva/jose). It accepts RS256, ES256, and EdDSA and nothing else, and checks the signature against the key the token's `kid` names (an RSA key of at least 2048 bits, and one whose `use`, if given, is `sig`), `typ` `at+jwt` (so an ID token is refused), `iss`, `exp`, and that `aud` is the project ID or, for an OpenID Connect session, an array that contains it. It fetches `{issuer}/.well-known/jwks.json` on first use, caches it for ten minutes, and refetches when a token names an unknown key (at most once every 30 seconds); a failed refetch keeps the keys it has. `createTokenVerifier` throws a `TypeError` for an issuer that is not an http or https URL ending in `/projects/{project}`; `verify` rejects with jose's error when any check fails.

`claims` has `iss`, `sub`, `aud` (always an array), `exp`, `iat`, `jti`, `sid`, `client_id`, `auth_time`, `acr` (`aal1` or `aal2`), `amr`, `scope` (OpenID Connect sessions only), `email`, `email_verified`, `groups` (group IDs), `external_id`, and `claims` (the user's custom claims).

Local verification does not see a revoked session until its access token expires. `client.sessions.authenticateSession` asks the server and does.

## Names

`sub` and `sid` are bare IDs; the API takes `projects/{project}/users/{user}` and `projects/{project}/users/{user}/sessions/{session}`. `userName(project, user)` and `sessionName(project, user, session)` build them; `parseUserName(name)` returns `{ project, user }` and `parseSessionName(name)` returns `{ project, user, session }`, each throwing a `TypeError` for a name the server would refuse.

## Webhooks

Verify the signature over the raw request body before trusting it: read the body as text or bytes, not as parsed JSON.

```ts
import { EventType, WebhookSignatureError, verifyWebhook, webhookSignatureHeader } from "emailauthn";

export async function POST(request: Request): Promise<Response> {
  try {
    const event = await verifyWebhook({
      secret: process.env.EMAILAUTHN_WEBHOOK_SECRET!,
      signature: request.headers.get(webhookSignatureHeader),
      body: await request.text(),
    });
    if (event.type === EventType.USER_CREATED) {
      await welcome(event.user);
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

`verifyWebhook` checks `EmailAuthn-Signature` (`t=…,v1=…`, HMAC-SHA256 of `{t}.{body}` with the endpoint's secret) in constant time and refuses a timestamp further than `toleranceSeconds` from now (default 300). Of several `v1` values, one match is enough. A failed check rejects with `WebhookSignatureError`, and an empty secret with a `TypeError`. The `EmailAuthn-Event-Id` header (`webhookEventIdHeader`) is the same on every retry of one event: use it to deduplicate.

## Development

`src/gen/` is generated from the EmailAuthn Protobuf API (Edition 2024) by `protoc-gen-es`; everything else is copied from `clients/typescript/` in the [EmailAuthn repository](https://github.com/MicahParks/emailauthn). `clients/generate.sh typescript` does both. Change it there, not here. `npm run build` builds `dist/`, which the npm package carries and the repository does not.

```sh
npm install
npm run typecheck
npm run format:check
npm test
EMAILAUTHN_API_KEY=ea_sk_… EMAILAUTHN_BASE_URL=https://auth.example.com/api EMAILAUTHN_ISSUER=https://auth.example.com/api/projects/<project> npm test
```

## License

Apache-2.0, copyright Hypoxia, LLC. See [LICENSE](LICENSE).
