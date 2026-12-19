# Quickstart

This page runs EmailAuthn on your machine, puts its sign-in form on a page of yours, and verifies the signed-in user's access token in your backend. It takes about five minutes and needs no email provider: the instance runs in local mode, where every email is written to its log instead of sent.

You need Docker with the Compose plugin, and Node.js for the page.

> **Note:** Working with a coding agent? Install the EmailAuthn skill and let the agent
> do these steps: see [Build with AI](emailauthn://docs/build-with-ai.md).

## 1. Start an instance

`emailauthn setup` builds the two files that run it:

```bash
docker run --rm -p 127.0.0.1:8080:8080 micahparks/emailauthn setup
```

1. Open the link it prints, choose the license you run under, then **Local mode**, and download the files.
2. Stop setup with Ctrl+C, since the instance uses the same port.
3. Put `compose.yaml` and `.env` from the download in an empty directory, and start them there:

```bash
docker compose up
```

This starts EmailAuthn and PostgreSQL in local mode and prints the server's log. When the log says `server listening`, open `http://localhost:8080`.

1. The sign-in page has the instance admin's address filled in, `admin@example.com`. Select **Get a code**.
2. Read the code in the terminal, where the server wrote the email, and enter it.

To skip setup, save the Compose file alone with `curl -O https://emailauthn.com/selfhost/compose.yaml`: with no `.env` beside it, `docker compose up` starts the same local mode. [Self-hosting quickstart](emailauthn://docs/self-hosting/quickstart.md) explains local mode and what setup builds for an instance you keep.

## 2. Create a project

On the dashboard's first page, select **Create the Example project**. It creates a project named Example with two keys:

- a **secret key**, `ea_sk_…`, shown once, for your server;
- a **publishable key**, `ea_pk_…`, for the page.

Copy both, then select **Open the project** and go to **API keys**:

1. Under **Allowed origins**, add `http://localhost:5173`, where your page will run. A publishable key works only from the origins listed here.
2. Copy the **Token issuer**, `http://localhost:8080/api/projects/<project>`. Your backend checks tokens against it.

A new project offers email codes and links and lets anyone sign up. [Sign-in policy](emailauthn://docs/sign-in/policy.md) turns on passwords, passkeys, social providers, and a second factor; the form below follows it with no change to your code.

## 3. Add the sign-in form to a page

Pick plain HTML or React. Both use Vite's dev server on port 5173.

### Plain HTML

```bash
mkdir my-app && cd my-app
npm init -y
npm install vite @micahparks/emailauthn-web
```

Create two files, putting your publishable key in `main.js`:

```html
<!doctype html>
<html lang="en">
  <head>
    <meta charset="utf-8" />
    <title>My app</title>
    <script type="module" src="/main.js"></script>
  </head>
  <body>
    <emailauthn-user-button show-email></emailauthn-user-button>
    <emailauthn-sign-in></emailauthn-sign-in>
  </body>
</html>
```

```js
import { configure } from "@micahparks/emailauthn-web";

const auth = configure({
  baseUrl: "http://localhost:8080/api",
  publishableKey: "ea_pk_...",
});

document.addEventListener("emailauthn-sign-in", async () => {
  const response = await auth.session.fetch("/api/me");
  console.log(response.status);
});
```

Then run `npx vite`.

### React

```bash
npm create vite@latest my-app -- --template react-ts
cd my-app
npm install @micahparks/emailauthn-react @micahparks/emailauthn-web
```

Replace `src/App.tsx`, putting your publishable key in it:

```tsx
import { EmailauthnProvider, SignIn, SignedIn, SignedOut, UserButton } from "@micahparks/emailauthn-react";

export default function App() {
  return (
    <EmailauthnProvider baseUrl="http://localhost:8080/api" publishableKey="ea_pk_...">
      <SignedIn>
        <UserButton showEmail />
      </SignedIn>
      <SignedOut>
        <SignIn />
      </SignedOut>
    </EmailauthnProvider>
  );
}
```

Then run `npm run dev`.

## 4. Sign in

Open `http://localhost:5173` and enter any address, such as `ada@example.com`. The form says a code is on its way. Read it in the instance's terminal, or on the Example project's **Email log** page in the dashboard, and type it in. The address has no user yet, so this sign-in creates one.

The email carries only a code until the project has a redirect URI for magic links to land on: [Email codes and links](emailauthn://docs/sign-in/email.md) covers adding one.

Once signed in, the user button shows the address and a menu that signs out. The session lasts across reloads: the access token lives in memory and the refresh token in `localStorage`, and the component refreshes them before they expire.

## 5. Verify the token in your backend

`auth.session.fetch` sends the user's access token in the `Authorization: Bearer` header; in React, `useSession().fetch` does the same. The plain HTML page above calls `/api/me` after a sign-in. Your backend verifies the token on every request. The SDKs check its signature against the project's public keys, its issuer, and its expiry, with no call to the instance per request. Use the **Token issuer** you copied:

**Verify an access token**

cURL:

```bash
# The public keys an access token is verified against
curl https://auth.example.com/api/projects/01a1be04-5890-7fe1-9d57-c81c4dada859/.well-known/jwks.json
```

Go:

```go
// Create the verifier once: it keeps the key set fresh until ctx ends.
issuer := "https://auth.example.com/api/projects/<project>"
verifier, err := emailauthn.NewTokenVerifier(ctx, issuer)
if err != nil {
	return err
}

claims, err := verifier.Verify(ctx, accessToken)
if err != nil {
	return err
}
userName := emailauthn.UserName(verifier.Project(), claims.Subject)
sessionName := emailauthn.SessionName(verifier.Project(), claims.Subject, claims.SessionID)
```

TypeScript:

```typescript
import { createTokenVerifier, sessionName, userName } from "emailauthn";

const verifier = createTokenVerifier({
  issuer: "https://auth.example.com/api/projects/<project>",
});

const claims = await verifier.verify(accessToken);
const user = userName(verifier.project, claims.sub);
const session = sessionName(verifier.project, claims.sub, claims.sid);
```

Python:

```python
import os

import emailauthn

verifier = emailauthn.TokenVerifier(os.environ["EMAILAUTHN_ISSUER"])


def verify_access_token(access_token: str) -> tuple[emailauthn.AccessTokenClaims, str, str]:
    claims = verifier.verify(access_token)
    user = emailauthn.user_name(verifier.project, claims.sub)
    session = emailauthn.session_name(verifier.project, claims.sub, claims.sid)
    return claims, user, session


claims, user, session = verify_access_token(access_token)
```

Kotlin:

```kotlin
import com.emailauthn.AccessTokenClaims
import com.emailauthn.TokenVerifier
import com.emailauthn.sessionName
import com.emailauthn.userName

data class SignedIn(val user: String, val session: String, val claims: AccessTokenClaims)

class Authenticator(issuer: String = System.getenv("EMAILAUTHN_ISSUER")) {
    private val verifier = TokenVerifier(issuer)

    fun authenticate(accessToken: String): SignedIn {
        val claims = verifier.verify(accessToken)
        return SignedIn(
            user = userName(verifier.project, claims.subject),
            session = sessionName(verifier.project, claims.subject, claims.sessionId),
            claims = claims,
        )
    }
}

val authenticator = Authenticator("https://auth.example.com/api/projects/<project>")
val signedIn = authenticator.authenticate(accessToken)
```

Swift:

```swift
import EmailAuthn
import Foundation

struct SignedInUser {
    let claims: AccessTokenClaims
    let userName: String
    let sessionName: String
}

struct Authenticator {
    let verifier: TokenVerifier

    init(issuer: String = ProcessInfo.processInfo.environment["EMAILAUTHN_ISSUER"] ?? "") throws {
        self.verifier = try TokenVerifier(issuer: issuer)
    }

    func authenticate(_ accessToken: String) async throws -> SignedInUser {
        let claims = try await self.verifier.verify(accessToken)
        return SignedInUser(
            claims: claims,
            userName: userName(project: self.verifier.project, user: claims.subject),
            sessionName: sessionName(project: self.verifier.project, user: claims.subject, session: claims.sessionID)
        )
    }
}

let authenticator = try Authenticator()
let signedIn = try await authenticator.authenticate(accessToken)
```

Dart:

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

Rust:

```rust
use emailauthn::{AccessTokenClaims, InvalidTokenError, TokenVerifier, session_name, user_name};

struct SignedIn {
    user: String,
    session: String,
    claims: AccessTokenClaims,
}

async fn authenticate(
    verifier: &TokenVerifier,
    access_token: &str,
) -> Result<SignedIn, InvalidTokenError> {
    let claims = verifier.verify(access_token).await?;
    Ok(SignedIn {
        user: user_name(verifier.project(), &claims.sub),
        session: session_name(verifier.project(), &claims.sub, &claims.sid),
        claims,
    })
}

let verifier = TokenVerifier::new(std::env::var("EMAILAUTHN_ISSUER")?)?;
let signed_in = authenticate(&verifier, &access_token).await?;
```

`sub` is the user's ID and `sid` the session's. A token verified this way stays valid until it expires, even if the session was revoked. Where that matters, ask the instance instead, with your secret key:

**Authenticate an access token** `POST /emailauthn.v1.SessionService/AuthenticateSession`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.SessionService/AuthenticateSession \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "accessToken": "eyJhbGciOiJSUzI1NiIsImtpZCI6IjAxYTFiZTA0LTU4OTEtNzE5Ny05OWQ5LTE0MDgyMDdlZDI5YyIsInR5cCI6ImF0K2p3dCJ9..."
  }'
```

Go:

```go
request := emailauthnv1.AuthenticateSessionRequest_builder{
	AccessToken: proto.String("eyJhbGciOiJSUzI1NiIsImtpZCI6IjAxYTFiZTA0LTU4OTEtNzE5Ny05OWQ5LTE0MDgyMDdlZDI5YyIsInR5cCI6ImF0K2p3dCJ9..."),
}.Build()
authenticated, err := client.Sessions.AuthenticateSession(ctx, request)
if err != nil {
	return err
}
user, session := authenticated.GetUser(), authenticated.GetSession()
```

TypeScript:

```typescript
const { session, user } = await client.sessions.authenticateSession({
  accessToken:
    "eyJhbGciOiJSUzI1NiIsImtpZCI6IjAxYTFiZTA0LTU4OTEtNzE5Ny05OWQ5LTE0MDgyMDdlZDI5YyIsInR5cCI6ImF0K2p3dCJ9...",
});
console.log(user?.email, session?.name);
```

Python:

```python
from emailauthn.v1.session_service_pb import AuthenticateSessionRequest

authenticated = client.sessions.authenticate_session(
    AuthenticateSessionRequest(
        access_token="eyJhbGciOiJSUzI1NiIsImtpZCI6IjAxYTFiZTA0LTU4OTEtNzE5Ny05OWQ5LTE0MDgyMDdlZDI5YyIsInR5cCI6ImF0K2p3dCJ9..."
    )
)
user, session = authenticated.user, authenticated.session
```

Kotlin:

```kotlin
import com.emailauthn.v1.authenticateSessionRequest

val authenticated = emailAuthn.sessions.authenticateSession(
    authenticateSessionRequest {
        accessToken = "eyJhbGciOiJSUzI1NiIsImtpZCI6IjAxYTFiZTA0LTU4OTEtNzE5Ny05OWQ5LTE0MDgyMDdlZDI5YyIsInR5cCI6ImF0K2p3dCJ9..."
    },
).getOrThrow()
println(authenticated.user.name)
println(authenticated.session.name)
```

Swift:

```swift
let authenticated = try await emailauthn.sessions.authenticateSession(
    request: .with {
        $0.accessToken = "eyJhbGciOiJSUzI1NiIsImtpZCI6IjAxYTFiZTA0LTU4OTEtNzE5Ny05OWQ5LTE0MDgyMDdlZDI5YyIsInR5cCI6ImF0K2p3dCJ9..."
    }
).result.get()
print(authenticated.user.name, authenticated.session.name)
```

Dart:

```dart
final authenticated = await client.sessions.authenticateSession(
  AuthenticateSessionRequest(
    accessToken: 'eyJhbGciOiJSUzI1NiIsImtpZCI6IjAxYTFiZTA0LTU4OTEtNzE5Ny05OWQ5LTE0MDgyMDdlZDI5YyIsInR5cCI6ImF0K2p3dCJ9...',
  ),
);
print(authenticated.user.name);
print(authenticated.session.name);
```

Rust:

```rust
let authenticated = client
    .sessions
    .authenticate_session(v1::AuthenticateSessionRequest::default().with_access_token(
        "eyJhbGciOiJSUzI1NiIsImtpZCI6IjAxYTFiZTA0LTU4OTEtNzE5Ny05OWQ5LTE0MDgyMDdlZDI5YyIsInR5cCI6ImF0K2p3dCJ9...",
    ))
    .await?
    .into_owned();
let user = authenticated.user;
let session = authenticated.session;
```

**Response**

```json
{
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
      },
      {
        "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/emails/01a1be09-6f4a-7e5b-9c7d-8a9b0c1d2e3f",
        "address": "ada@work.example",
        "verifyTime": "2026-11-09T01:55:41.660963Z",
        "primary": false,
        "createTime": "2026-11-09T01:55:41.660963Z",
        "source": "USER_EMAIL_SOURCE_SELF"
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
  }
}
```

[Verify tokens in your backend](emailauthn://docs/integrate/verify-tokens.md) covers both ways and every claim.

## Next

- [Drop-in components](emailauthn://docs/integrate/components.md): the profile, events, redirect URIs, and keeping the refresh token in your backend's cookie.
- [Sign-in policy](emailauthn://docs/sign-in/policy.md): passwords, passkeys, social sign-in, and multi-factor authentication.
- [Sign in with the product API](emailauthn://docs/integrate/product-api.md) to run sign-in from your own server, or [OpenID Connect](emailauthn://docs/integrate/openid-connect.md) for software you did not write.
- Before you go live: connect an [email provider](emailauthn://docs/manage/email-providers.md), check your [sending domain](emailauthn://docs/manage/sending-domain.md), and [deploy](emailauthn://docs/deploy.md) an instance you keep.
