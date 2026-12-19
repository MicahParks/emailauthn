# Verify tokens in your backend

Your frontend sends the user's access token to your API as `Authorization: Bearer <token>`. Your backend verifies it on each request before trusting who the user is. Verification is local: your backend checks the token's signature against the project's published keys, and makes no call to EmailAuthn per request. [Access tokens](emailauthn://docs/concepts/access-tokens.md) describes the token and its claims.

You need one value: the project's issuer, `{base}/projects/{project}`, shown as **Token issuer** under **Endpoints** on the project's **API keys** page. The keys are at `{issuer}/.well-known/jwks.json`.

## Verify with an SDK

Every SDK has a token verifier. Create it once, when your server starts, and reuse it: it fetches the project's key set and keeps it fresh.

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

| Language   | Verifier                                                                                                                                    |
| ---------- | ------------------------------------------------------------------------------------------------------------------------------------------- |
| Go         | `emailauthn.NewTokenVerifier(ctx, issuer)`, then `Verify(ctx, token)`. It fetches the key set at once and stops refreshing when `ctx` ends. |
| TypeScript | `createTokenVerifier({ issuer })`, then `await verify(token)`.                                                                              |
| Python     | `emailauthn.TokenVerifier(issuer)`, or `AsyncTokenVerifier` for asyncio, then `verify(token)`.                                              |
| Kotlin     | `TokenVerifier(issuer)`, then `verify(token)`.                                                                                              |
| Swift      | `try TokenVerifier(issuer:)`, an actor, then `try await verify(_:)`.                                                                        |
| Dart       | `TokenVerifier(issuer)`, then `await verify(token)`.                                                                                        |
| Rust       | `emailauthn::TokenVerifier::new(issuer)?`, then `verify(token).await`.                                                                      |

Each one accepts a token only if all of these hold:

- `alg` is `RS256`, `ES256`, or `EdDSA`, and fits the key the token's `kid` names: RSA, EC P-256, or Ed25519.
- The signature verifies with that key.
- `typ` is `at+jwt` or `application/at+jwt`, so an ID token is refused.
- `iss` equals the issuer.
- `aud` is the project's ID, or an array that contains it, as for a session an OpenID Connect client created.
- `exp` is present and in the future, with no leeway.
- `sub` and `sid` are present.

Anything else fails: in Go with an error that wraps `emailauthn.ErrInvalidToken`, in TypeScript with the error of the `jose` library the SDK uses, and in the other languages with the SDK's invalid-token error. Answer it with `401`. The claims come back typed, with every claim the token carries: the user, the session, the address, `acr` and `amr`, the groups, the external ID, and the custom claims.

The verifier caches the key set and refreshes it on its own. When a token names a key it has not seen, it fetches the set again, at most once every 5 minutes in Go and once every 30 seconds in the others, so a rotated signing key is picked up without a restart.

## Verify with any JWT library

Any JWT library that can fetch a JSON Web Key Set will do. Configure it to check all of the following; skipping one is how token verification goes wrong.

1. **Algorithm.** Accept `RS256`, `ES256`, and `EdDSA` and nothing else, and require the algorithm to fit the key's type. Never let the token's header choose from a wider list, and never accept `none` or an HMAC algorithm such as `HS256`.
2. **Key.** Use the key in the JWKS whose `kid` matches the token's header.
3. **Type.** The header's `typ` is `at+jwt` or `application/at+jwt`, ignoring case.
4. **Issuer.** `iss` equals your project's issuer exactly.
5. **Audience.** `aud` equals your project's ID, or is an array that contains it.
6. **Expiry.** `exp` is present and in the future.
7. **Subject and session.** `sub` and `sid` are present.

Fetch the JWKS once and cache it. The instance marks it cacheable for five minutes. When a token names a `kid` you do not have, fetch the set again before rejecting the token, but not more than about once a minute, so a stream of forged tokens cannot make you hammer the instance. A new signing key is published five minutes before it signs anything, so a cache that follows these rules always has it in time.

Your project signs with one algorithm at a time, `RS256` unless an admin chose another. Accepting all three costs nothing and keeps working after a rotation to another algorithm.

## Read the user and the session

The verified claims name the user and the session. Build their resource names from the project's ID, the last segment of the issuer:

| Resource    | Name                                            |
| ----------- | ----------------------------------------------- |
| The user    | `projects/{project}/users/{sub}`                |
| The session | `projects/{project}/users/{sub}/sessions/{sid}` |

Every SDK builds them for you from the verifier's project: `userName(project, user)` and `sessionName(project, user, session)`, in each language's casing, as the example above shows. `parseUserName` and `parseSessionName` take them apart again. Use the user's name, or your own `externalId` from the `external_id` claim, as the key to your own records.

Other claims your API may use:

- `email` and `email_verified`: the primary address, and whether it was proven.
- `acr`: `aal2` when the user passed a second factor. Require it for actions that need one.
- `auth_time`: when the user last authenticated. Require a recent one for sensitive actions, and run a reauthentication when it is too old.
- `groups`: the IDs of the user's [groups](emailauthn://docs/concepts/groups.md).
- `claims`: the user's custom claims, such as a role your backend set.

## When to ask EmailAuthn

Local verification cannot see a session revoked, or a user blocked, after the token was issued. The token keeps verifying until it expires, at most one access token lifetime later, 10 minutes by default. Where that window matters, ask the instance with `AuthenticateSession`. It needs a secret key.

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

It verifies the token, then checks the session and the user, and returns both: the session's `amr`, `aal`, and `authTime`, and the user with their [credential summary](emailauthn://docs/concepts/users.md#credentials).

| Reason                 | Meaning                                                                                                       |
| ---------------------- | ------------------------------------------------------------------------------------------------------------- |
| `ACCESS_TOKEN_INVALID` | Malformed, expired, signed by an unpublished key, from another project, or for a session that does not exist. |
| `SESSION_REVOKED`      | The session was revoked, as blocking its user does.                                                           |
| `SESSION_EXPIRED`      | The session passed its lifetime.                                                                              |

|                                          | Local verification          | `AuthenticateSession` |
| ---------------------------------------- | --------------------------- | --------------------- |
| Network call per request                 | no                          | yes                   |
| Sees a revoked session or a blocked user | not until the token expires | at once               |
| Returns the current user record          | no, only the claims         | yes                   |

A common split is local verification on every request, and `AuthenticateSession` on the few that change something sensitive, such as a payment or an account deletion.

## A middleware

Verify once, at the edge of your API, and hand the result to your handlers. In Go, with `net/http`:

```go
type signedIn struct {
	User    string
	Session string
	Claims  *emailauthn.AccessTokenClaims
}

type signedInKey struct{}

func requireUser(verifier *emailauthn.TokenVerifier, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "sign in first", http.StatusUnauthorized)
			return
		}
		claims, err := verifier.Verify(r.Context(), token)
		if err != nil {
			w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
			http.Error(w, "sign in again", http.StatusUnauthorized)
			return
		}
		project := verifier.Project()
		ctx := context.WithValue(r.Context(), signedInKey{}, signedIn{
			User:    emailauthn.UserName(project, claims.Subject),
			Session: emailauthn.SessionName(project, claims.Subject, claims.SessionID),
			Claims:  claims,
		})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
```

In TypeScript, for any server that hands you a `Request`:

```ts
import { createTokenVerifier, sessionName, userName } from "emailauthn";

const verifier = createTokenVerifier({ issuer: process.env.EMAILAUTHN_ISSUER! });

export async function authenticate(request: Request) {
  const header = request.headers.get("Authorization") ?? "";
  if (!header.startsWith("Bearer ")) {
    return null;
  }
  try {
    const claims = await verifier.verify(header.slice("Bearer ".length));
    return {
      claims,
      user: userName(verifier.project, claims.sub),
      session: sessionName(verifier.project, claims.sub, claims.sid),
    };
  } catch {
    return null;
  }
}
```

Answer `null` with `401`. When your frontend gets a `401`, it refreshes the session and retries once; if the refresh fails too, it sends the person to sign in. See [Sessions](emailauthn://docs/concepts/sessions.md#refreshing).
