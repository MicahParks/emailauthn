# Browser and mobile apps

A publishable key lets a web page or a mobile app call the product API directly, with no backend of yours in the sign-in. This page is for drawing your own screens on that path. The [drop-in components](emailauthn://docs/integrate/components.md) do the same work in a browser with screens already built. Either way, your backend still verifies the access token on its own API.

> **Note:** If you have a backend that can make the calls, prefer [signing in with the
> product API](emailauthn://docs/integrate/product-api.md) from your server. It keeps the
> refresh token out of the browser and lets your server see why a sign-in was
> refused.

## Set up

1. Create a **publishable** key on the project's **API keys** page. It starts with `ea_pk_` and is safe to ship in your code.
2. For a web app, add the page's origin, such as `https://app.example.com`, under **Allowed origins** on the same page. A browser call from an origin that is not listed fails with `ORIGIN_NOT_ALLOWED`. Native apps send no `Origin` header and need no entry for the API, though passkeys still check one; see [Passkeys](#passkeys).
3. Under **Redirect URIs**, register the page or app link that magic links and social sign-ins return to.

A publishable key may call seven methods: `CreateFlow`, `GetFlow`, `AdvanceFlow`, `VerifyEmailLink`, `RefreshSession`, `RevokeSession` with a refresh token, and `GetProjectConfig`. Anything else fails with `SECRET_KEY_REQUIRED`. So do `skipSession`, `requestId`, `EMAIL_DELIVERY_RETURNED`, and a named `user` or `session` on a flow. [API keys](emailauthn://docs/concepts/api-keys.md) has the whole table.

## Draw the first screen

`GetProjectConfig` returns what a sign-in screen needs: the first factors to offer, the social providers and their button labels, whether passkeys are on, the password length rules, the CAPTCHA provider and site key, and the project's name and branding. It says nothing about any user.

**Get the project's sign-in configuration** `POST /emailauthn.v1.ProjectConfigService/GetProjectConfig`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.ProjectConfigService/GetProjectConfig \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{}'
```

TypeScript:

```typescript
const { projectConfig } = await client.projectConfig.getProjectConfig({});
console.log(projectConfig?.productName);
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

See [Sign-in policy](emailauthn://docs/sign-in/policy.md) for each field.

## Start the sign-in

**Start a sign-in from a browser or app** `POST /emailauthn.v1.FlowService/CreateFlow`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.FlowService/CreateFlow \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "intent": "FLOW_INTENT_SIGN_IN",
    "email": "ada@example.com",
    "captchaToken": "0.zrSnRHO7h0HwSjSCU8oyzbjEtD8p..."
  }'
```

TypeScript:

```typescript
import { createClient, FlowIntent } from "emailauthn";

const client = createClient({
  apiKey: "ea_pk_...",
  baseUrl: "https://auth.example.com/api",
});

const { flow, flowToken } = await client.flows.createFlow({
  intent: FlowIntent.SIGN_IN,
  email: "ada@example.com",
  captchaToken,
});
console.log(flow?.name, flowToken);
```

Kotlin:

```kotlin
import com.emailauthn.v1.FlowIntent
import com.emailauthn.v1.createFlowRequest

val emailAuthn = EmailAuthn("ea_pk_...", "https://auth.example.com/api")

val created = emailAuthn.flows.createFlow(
    createFlowRequest {
        intent = FlowIntent.FLOW_INTENT_SIGN_IN
        email = "ada@example.com"
        this.captchaToken = captchaToken
    },
).getOrThrow()
val flowName = created.flow.name
val flowToken = created.flowToken
```

Swift:

```swift
let emailauthn = EmailAuthnClient(
    apiKey: "ea_pk_...",
    baseURL: URL(string: "https://auth.example.com/api")!
)

let created = try await emailauthn.flows.createFlow(
    request: .with {
        $0.intent = .signIn
        $0.email = "ada@example.com"
        $0.captchaToken = captchaToken
    }
).result.get()
let flowName = created.flow.name
let flowToken = created.flowToken
```

Dart:

```dart
final client = EmailAuthn(
  apiKey: 'ea_pk_...',
  baseUrl: 'https://auth.example.com/api',
);

final created = await client.flows.createFlow(
  CreateFlowRequest(
    intent: FlowIntent.FLOW_INTENT_SIGN_IN,
    email: 'ada@example.com',
    captchaToken: captchaToken,
  ),
);
final flowName = created.flow.name;
final flowToken = created.flowToken;
```

`captchaToken` is needed only when the project requires a CAPTCHA; see [CAPTCHA](#captcha). Leave it out otherwise.

Keep the flow's `name` and `flowToken` in the page or the app: every later call for the flow sends both, and a publishable key cannot leave the token out. The IP address and user agent recorded for the flow are the connection's own; `endUserIpAddress` and `endUserAgent` are ignored with a publishable key.

> **Warning:** A successful response does not mean an email was sent. For an address that
> cannot sign in, a publishable key receives an [inert
> flow](emailauthn://docs/concepts/flows.md#addresses-that-cannot-sign-in) that looks the
> same. Always show the same "check your email" screen.

## Finish the sign-in

From here the flow runs as it does from a server: after each call, read `flow.step` and `flow.factors`, draw that screen, and submit what the person enters with `AdvanceFlow`. [Sign in with the product API](emailauthn://docs/integrate/product-api.md) shows each step's input; [Sign-in flows](emailauthn://docs/concepts/flows.md) explains them.

With a code, send the flow's name, its token, and what the person typed. Leave out `endUserIpAddress` and `endUserAgent`, which the examples show for a secret key:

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

With a magic link, the page or screen that the link opens reads the `token` query parameter and sends it with the flow token it kept:

**Verify a magic link from a browser or app** `POST /emailauthn.v1.FlowService/VerifyEmailLink`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.FlowService/VerifyEmailLink \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "linkToken": "ea_lt_KCiyHX-vi0jbIy2O9-xFJqojCugZl7IcQlcJFwkRxd4",
    "flowToken": "ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0..."
  }'
```

TypeScript:

```typescript
const { result, approval } = await client.flows.verifyEmailLink({
  linkToken: new URLSearchParams(location.search).get("token") ?? "",
  flowToken,
});
const { user, accessToken, refreshToken } = result ?? {};
```

Kotlin:

```kotlin
import com.emailauthn.v1.verifyEmailLinkRequest

val verified = emailAuthn.flows.verifyEmailLink(
    verifyEmailLinkRequest {
        this.linkToken = linkToken
        this.flowToken = flowToken
    },
).getOrThrow()
val accessToken = verified.result.accessToken
val refreshToken = verified.result.refreshToken
```

Swift:

```swift
let verified = try await emailauthn.flows.verifyEmailLink(
    request: .with {
        $0.linkToken = linkToken
        $0.flowToken = flowToken
    }
).result.get()
let accessToken = verified.result.accessToken
let refreshToken = verified.result.refreshToken
```

Dart:

```dart
final verified = await client.flows.verifyEmailLink(
  VerifyEmailLinkRequest(
    linkToken: linkToken,
    flowToken: flowToken,
  ),
);
final accessToken = verified.result.accessToken;
final refreshToken = verified.result.refreshToken;
```

When the flow reaches `FLOW_STEP_DONE`, the response carries `result`: the user, the session, an `accessToken`, and a `refreshToken`. A link opened where the flow did not start, such as the person's phone when they began on a laptop, returns an `approval` instead: show it, and send their decision. The laptop then sees `approvedElsewhere` on the flow, asks the person to continue as its `email`, and takes the result of the completed flow with `collect` and `confirmed`. See [Email codes and links](emailauthn://docs/sign-in/email.md) and [Sign-in flows](emailauthn://docs/concepts/flows.md#collect).

## Mobile apps

### Magic links and social returns

A redirect URI must be an `https` URL; `http` is accepted only for `localhost`. A custom scheme such as `myapp://` cannot be registered. To bring the person back into your app:

- Register an `https` URL your app claims: a universal link on iOS, an app link on Android.
- **Magic link.** When the app opens from that link, read `token` and call `VerifyEmailLink` with the flow token the app kept. If you would rather not set up app links, use the code-only preset: the person types the code into the app.
- **Social sign-in.** Submit `startSocial` with that URL as `returnUri`, open the `authorizationUri` in the system browser or the platform's web authentication session, and when your URL opens the app, submit its `flow_result` parameter as `socialResult`. See [Social sign-in](emailauthn://docs/sign-in/social.md).

A link opened in a browser rather than the app, because the app is not installed or the link was opened on another device, lands on the web page at that URL. Serve a page there that finishes the sign-in on the web or tells the person to open the app.

### Passkeys

A passkey ceremony checks the origin the platform reports. It must be the instance's own origin or one of the project's allowed origins, and within the project's relying party ID; otherwise the assertion fails with `PASSKEY_ORIGIN_NOT_ALLOWED`.

- **In a browser**, the origin is the page's.
- **On iOS**, a native app reports `https://` followed by the relying party ID, once the app has an associated domain for it. Add that origin to the allowed origins if it is not the instance's.
- **On Android**, a native app reports an `android:apk-key-hash:` origin, which cannot be added to the allowed origins. A native Android passkey ceremony fails; offer passkeys on Android in a web page on an allowed origin, or offer the other methods in the app.

Pass `flow.passkeyRequestOptions` or `flow.passkeyCreationOptions`, which are JSON strings, to the platform's passkey API, and send the credential back as JSON in `passkeyAssertion` or `passkeyRegistration.credential`, as [Sign in with the product API](emailauthn://docs/integrate/product-api.md) shows. See [Passkeys](emailauthn://docs/sign-in/passkeys.md) for the relying party ID.

## CAPTCHA

A project can require a CAPTCHA of every flow started with a publishable key or a user's access token. It is set on the project's **Abuse rules** page with your own Cloudflare Turnstile, Google reCAPTCHA, or hCaptcha keys, and `GetProjectConfig` returns the provider and site key as `captcha`.

1. Render that provider's widget in your page or app with the site key.
2. When the widget hands you a response token, pass it as `captchaToken` on the call that sends the first email or checks the first password: `CreateFlow` when it sends the email at once, otherwise that `AdvanceFlow`. The flow's `captchaRequired` says whether it still needs one.
3. Ask the widget for a new token for each flow. Providers accept a token once.

| Reason             | Meaning                                                                |
| ------------------ | ---------------------------------------------------------------------- |
| `CAPTCHA_REQUIRED` | The project requires a token and the call had none.                    |
| `CAPTCHA_FAILED`   | The provider did not accept the token. Reset the widget and try again. |

Secret-key calls are never asked for a CAPTCHA, and a flow that passed one is not asked again. See [Abuse protection](emailauthn://docs/security/abuse-protection.md).

## Call your backend

Send the access token to your own API as a bearer token. Your backend verifies it against the project's keys, as [Verify tokens in your backend](emailauthn://docs/integrate/verify-tokens.md) shows. The publishable key plays no part in that.

The same access token can call the product API as the user, for self-service: read their account, list and revoke their sessions, manage their addresses and credentials. See [API keys](emailauthn://docs/concepts/api-keys.md) and [Users and addresses](emailauthn://docs/concepts/users.md#self-service).

## Refresh and sign out

Refresh before the access token expires, and replace the stored refresh token with the new one every time:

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

TypeScript:

```typescript
const refreshed = await client.sessions.refreshSession({
  refreshToken: "ea_rt_AaG-BIEWcWa_0rio-AAAAAAx3k...",
  endUserIpAddress: "203.0.113.7",
  endUserAgent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)",
});
const { accessToken, refreshToken } = refreshed;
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

Sign out by revoking the session with its refresh token:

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

Two tabs that refresh at the same moment are safe; see [the 10-second grace](emailauthn://docs/concepts/sessions.md#refreshing).

## Storing tokens

- **Mobile.** Keep the refresh token in the Keychain on iOS or in Keystore-backed storage on Android. Keep the access token in memory.
- **Browser.** Any storage a script can read can be read by an injected script. Keep the access token in memory. If you must persist the refresh token in the browser, accept that risk knowingly, keep the session lifetime short, and consider moving the sign-in calls to your backend so the refresh token can live in an `HttpOnly` cookie.
- **Flow token.** It is only good for one flow, for 30 minutes. Keep it in memory, or in session storage when a magic link may reopen the page in the same browser.

## Errors you will see

Handle these in the client. [Errors](emailauthn://docs/reference/errors.md) lists every reason.

| Reason                                                                          | Meaning                                                                                                           |
| ------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------- |
| `ORIGIN_NOT_ALLOWED`                                                            | The page's origin is not in the project's allowed origins.                                                        |
| `SECRET_KEY_REQUIRED`                                                           | The call, or one of its fields, needs a secret key. Make it from your backend.                                    |
| `CAPTCHA_REQUIRED`, `CAPTCHA_FAILED`                                            | See [CAPTCHA](#captcha).                                                                                          |
| `RATE_LIMITED`                                                                  | Too many emails for this address or this IP address in the hour, or a resend within 30 seconds of the last email. |
| `CODE_INCORRECT`, `PASSWORD_INCORRECT`, `CHALLENGE_EXPIRED`, `CHALLENGE_FAILED` | The code or password was wrong, or the email is late or out of attempts.                                          |
| `FLOW_TOKEN_INVALID`, `FLOW_EXPIRED`, `FLOW_FAILED`                             | The flow is lost, too old, or out of attempts. Start a new one.                                                   |
| `REDIRECT_URI_NOT_ALLOWED`                                                      | The redirect or return URI is not registered on the project.                                                      |
| `PASSKEY_ORIGIN_NOT_ALLOWED`                                                    | The page or app's origin cannot use passkeys for this project.                                                    |
| `REFRESH_TOKEN_REUSED`, `SESSION_EXPIRED`, `SESSION_REVOKED`                    | The session is over. Send the person to sign in.                                                                  |
