# Access tokens

An access token is a JWT signed by the project's signing key, in the format of [RFC 9068](https://www.rfc-editor.org/rfc/rfc9068). It names the user and the session, and lives for the project's access token lifetime, 10 minutes by default. Your backend can verify it without calling EmailAuthn, using the public keys the project publishes.

## The token

The header names the algorithm, the key, and the token type:

```json
{
  "alg": "RS256",
  "kid": "01a1be04-5891-7197-99d9-1408207ed29c",
  "typ": "at+jwt"
}
```

`typ` is always `at+jwt`. An ID token's is `JWT`, so a verifier that checks `typ` never takes one for the other.

The payload:

```json
{
  "iss": "https://auth.example.com/api/projects/01a1be04-5890-7fe1-9d57-c81c4dada859",
  "sub": "01a1be04-8115-74e4-ba7b-cc8079db2e6e",
  "aud": "01a1be04-5890-7fe1-9d57-c81c4dada859",
  "client_id": "01a1be04-5890-7fe1-9d57-c81c4dada859",
  "sid": "01a1be04-8116-7166-bfd2-b8a8f80b6405",
  "jti": "01a1be04-8117-7c2e-9a4b-5f0d6c3e8a21",
  "auth_time": 1794189328,
  "acr": "aal1",
  "amr": ["email"],
  "email": "ada@example.com",
  "email_verified": true,
  "groups": ["01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c"],
  "iat": 1794189328,
  "exp": 1794189928,
  "claims": {
    "role": "admin"
  }
}
```

| Claim                     | Value                                                                                                                                                                                                              |
| ------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `iss`                     | The project's issuer: `{base}/projects/{project}`.                                                                                                                                                                 |
| `sub`                     | The user's ID. The user's resource name is `projects/{project}/users/{sub}`.                                                                                                                                       |
| `aud`                     | The project's ID, the same UUID that ends the issuer. For a session an [OpenID Connect](emailauthn://docs/integrate/openid-connect.md) client created, an array of the project's ID and the client's ID. |
| `client_id`               | The project's ID, or the OpenID Connect client's ID for a session it created.                                                                                                                                      |
| `sid`                     | The session's ID. The session's resource name is `projects/{project}/users/{sub}/sessions/{sid}`.                                                                                                                  |
| `jti`                     | This token's own ID.                                                                                                                                                                                               |
| `auth_time`               | When the user last authenticated on this session, in Unix seconds: at sign-in, or at a later reauthentication.                                                                                                     |
| `acr`                     | `aal1` for one factor, `aal2` for two.                                                                                                                                                                             |
| `amr`                     | The methods of that authentication, such as `email`, `pwd`, or `otp`. [Sessions](emailauthn://docs/concepts/sessions.md) lists every value.                                                              |
| `email`, `email_verified` | The user's primary address, and whether it has been proven.                                                                                                                                                        |
| `iat`, `exp`              | Issued at and expires at, in Unix seconds.                                                                                                                                                                         |
| `scope`                   | The scopes an OpenID Connect client was granted. Left out otherwise.                                                                                                                                               |
| `external_id`             | The user's [`externalId`](emailauthn://docs/concepts/users.md). Left out when it is not set.                                                                                                             |
| `groups`                  | The IDs of the user's [groups](emailauthn://docs/concepts/groups.md). Left out when they have none.                                                                                                      |
| `claims`                  | The user's [`customClaims`](emailauthn://docs/concepts/users.md). Left out when the user has none.                                                                                                       |

The claims describe the user when the token was issued. A change to the user's address, groups, or custom claims shows in the next token, at the session's next refresh.

## Where the keys are

Each project has its own issuer and its own keys. The dashboard shows both under **Endpoints** on the project's **API keys** page, as **Token issuer** and **JWKS**.

|        | URL                                               |
| ------ | ------------------------------------------------- |
| Issuer | `{base}/projects/{project}`                       |
| JWKS   | `{base}/projects/{project}/.well-known/jwks.json` |

`{base}` is your instance's public URL followed by `/api`, such as `https://auth.example.com/api`. Every project has a different issuer, so a token from one project never verifies against another's keys.

The JWKS is a standard JSON Web Key Set. It may be cached for five minutes (`Cache-Control: public, max-age=300`) and can be fetched from a browser. It lists every key that may sign now or may have signed a token still alive: pending, active, and retiring keys.

```json
{
  "keys": [
    {
      "kty": "RSA",
      "kid": "01a1be04-5891-7197-99d9-1408207ed29c",
      "use": "sig",
      "alg": "RS256",
      "n": "0Im_eqTMIZutcA2v8iZQi6BJVTKodTU1b4Am7aRVKmAXb7c0piim2cAkBW0eLOjn...",
      "e": "AQAB"
    }
  ]
}
```

An `ES256` key has `kty` `EC`, `crv` `P-256`, `x`, and `y`. An `EdDSA` key has `kty` `OKP`, `crv` `Ed25519`, and `x`. Every key carries `kid`, `use` `sig`, and `alg`.

## Verify it yourself

Each SDK has a verifier that fetches and caches the key set for you:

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

With any other JWT library, check all of the following. Skipping one is how token verification goes wrong.

1. **Algorithm.** Accept `RS256`, `ES256`, and `EdDSA` and nothing else, and require the one that fits the key: RSA, EC P-256, or Ed25519. Never let the token's header pick from a wider list, and never accept `none` or an HMAC algorithm.
2. **Type.** `typ` is `at+jwt` (or `application/at+jwt`). This refuses an ID token.
3. **Signature.** Use the key in the JWKS whose `kid` matches the token's header.
4. **Issuer.** `iss` equals your project's issuer exactly.
5. **Audience.** `aud` equals your project's ID, or is an array that contains it.
6. **Expiry.** `exp` is present and in the future.
7. **Subject and session.** `sub` and `sid` are present.

When a token names a `kid` you have not seen, fetch the JWKS again before rejecting it, but not more than about once a minute. That is how a verifier picks up a rotated key. [Verify tokens in your backend](emailauthn://docs/integrate/verify-tokens.md) covers each language and a middleware.

## Or ask EmailAuthn

`AuthenticateSession` verifies the token on the server and returns the session and the user. It needs a secret key.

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

|                                 | Local verification          | `AuthenticateSession`                                                                         |
| ------------------------------- | --------------------------- | --------------------------------------------------------------------------------------------- |
| Network call per request        | no                          | yes                                                                                           |
| Sees a revoked session          | not until the token expires | at once                                                                                       |
| Sees a blocked user             | not until the token expires | at once                                                                                       |
| Returns the current user record | no, only the claims         | yes, with the [credential summary](emailauthn://docs/concepts/users.md#credentials) |

A common split is local verification everywhere, and `AuthenticateSession` on the few requests that change something sensitive.

## Algorithms

A project signs with one algorithm at a time.

| Algorithm | Key      | Use it when                                                                                       |
| --------- | -------- | ------------------------------------------------------------------------------------------------- |
| `RS256`   | RSA 2048 | The default. Every JWT and OpenID Connect library verifies it.                                    |
| `ES256`   | EC P-256 | You need ECDSA, for a compliance rule or a verifier that prefers it.                              |
| `EdDSA`   | Ed25519  | You want smaller tokens and faster signing, and everything that verifies your tokens supports it. |

You choose the algorithm when you rotate the signing key. The **Signing keys** page offers all three, and so does the management API's `SigningKeyService.RotateSigningKey` through its `algorithm`. A rotation that names no algorithm keeps the current one.

Before you switch, make sure every verifier of your tokens accepts the new algorithm. A verifier pinned to the old one rejects every token signed after the new key activates.

## Rotating the signing key

A project admin rotates the key on the project's **Signing keys** page, or with `RotateSigningKey` in the [management API](emailauthn://docs/manage/management-api.md). Rotation is safe to do at any time:

1. A new key joins the JWKS as **pending**. It signs nothing yet.
2. Five minutes later, the time the JWKS may be cached, it becomes **active** and signs every token from then on. A verifier that caches the JWKS already has it.
3. The old key becomes **retiring**. It signs nothing, but stays in the JWKS so that tokens it already signed keep verifying.
4. Once every token the old key signed has expired, one access token lifetime plus a ten-minute margin after the new key activated, it is **retired** and leaves the JWKS.

Rotating again while a key is pending retires that key and starts over with a new one. Nobody is signed out, and no token is signed by a key the JWKS has not published for five minutes. A verifier should still refetch the JWKS when it meets an unknown `kid`, as above.

## ID tokens

When you use EmailAuthn as an [OpenID Connect provider](emailauthn://docs/integrate/openid-connect.md), the issuer and the keys are the same ones. An ID token is for the client, not for your API:

|               | Access token                                        | ID token                                                                    |
| ------------- | --------------------------------------------------- | --------------------------------------------------------------------------- |
| `typ`         | `at+jwt`                                            | `JWT`                                                                       |
| `aud`         | The project's ID, or the project's and the client's | The client's ID                                                             |
| Address       | `email`, `email_verified` always                    | Only with the `email` scope                                                 |
| Name          | Not carried                                         | `name` and `updated_at` with the `profile` scope                            |
| Groups        | `groups` always, when the user has any              | Only with the `groups` scope                                                |
| Custom claims | Under `claims`                                      | At the top level, except reserved names such as `iss`, `email`, or `groups` |
| Other         | `client_id`, `jti`, `scope`                         | `nonce` when the client sent one                                            |

Both carry `iss`, `sub`, `sid`, `auth_time`, `acr`, `amr`, `iat`, and `exp`. Verify access tokens as access tokens and ID tokens as ID tokens; do not accept one in place of the other.
