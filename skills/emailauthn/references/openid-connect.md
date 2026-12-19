<!-- Generated from the EmailAuthn docs by frontend/scripts/docs/assets.mjs. Do not edit. -->

# EmailAuthn as an OpenID Connect provider

## OpenID Connect

Every project is also an OpenID Connect provider. Your own apps can sign users in through it with any OpenID Connect library, and so can software you did not write that has a "generic OpenID Connect" or "generic OAuth" setting. Users sign in on the project's hosted sign-in page, with no SDK and no sign-in screens of your own. They sign in once per browser and are signed in to every client of the project.

The provider is tested against openid-client, Auth.js, Spring Security, ASP.NET Core, oauth2-proxy, Grafana, and Gitea. [Troubleshoot OpenID Connect](https://emailauthn.com/docs/integrate/openid-connect/troubleshooting.md) gives the cause of each error code and its fix.

### What is supported

The provider is deliberately narrow: it does what a relying party needs to sign people in, and nothing else.

- The authorization code flow, with PKCE (`S256`), answered in the query string or as a `form_post`.
- Confidential clients (with a secret) and public clients (PKCE alone), registered by you.
- A hosted sign-in page that runs the project's [sign-in policy](https://emailauthn.com/docs/sign-in/policy.md): every method the project turns on.
- Single sign-on across a project's clients, silent logins, and `prompt`, `max_age`, `acr_values`, `login_hint`, and `id_token_hint`.
- ID tokens, access tokens (RFC 9068), and rotating refresh tokens, signed with RS256, ES256, or EdDSA.
- The `openid`, `email`, `profile`, `groups`, and `offline_access` scopes.
- Discovery, the JWKS, userinfo, revocation (RFC 7009), introspection (RFC 7662), RP-initiated logout, and the `iss` authorization response parameter (RFC 9207).
- Limiting a client to users in some [groups](https://emailauthn.com/docs/concepts/groups.md).

#### Not supported

| Not supported                         | What happens                                                                                                                                                  |
| ------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Implicit and hybrid flows             | Any `response_type` but `code` is refused with `unsupported_response_type`.                                                                                   |
| Client credentials                    | Refused with `unsupported_grant_type`. Call the [management API](https://emailauthn.com/docs/manage/management-api.md) or the product API with a key instead. |
| Device flow                           | No device authorization endpoint.                                                                                                                             |
| Dynamic client registration           | No registration endpoint. You register every client.                                                                                                          |
| Consent screens                       | None. Every client is one you registered, so users are not asked to approve it. `prompt=consent` is accepted and changes nothing.                             |
| Custom scopes                         | Scopes other than the five above are dropped from the grant.                                                                                                  |
| Request objects and `request_uri`     | Refused with `request_not_supported` and `request_uri_not_supported`. The `claims` parameter is ignored.                                                      |
| Front-channel and back-channel logout | Not sent. Clients learn of a sign-out when their refresh fails.                                                                                               |
| SAML                                  | Not offered.                                                                                                                                                  |
| The `address` and `phone` scopes      | Dropped from the grant; no such claims exist.                                                                                                                 |

### Clients

Register each application as a client, on the project's **OpenID Connect** page in the dashboard or with `OidcClientService` in the [management API](https://emailauthn.com/docs/manage/management-api.md). A developer, admin, or owner of the project may create and change clients; a viewer may read them. See [Roles and members](https://emailauthn.com/docs/manage/roles.md).

|                               | Confidential client                                                           | Public client                      |
| ----------------------------- | ----------------------------------------------------------------------------- | ---------------------------------- |
| For                           | A server that can keep a secret: most self-hosted software, your own backend. | A single-page app or a native app. |
| Client secret                 | One or two, starting with `ea_cs_`. Shown once, when created.                 | None.                              |
| Token endpoint authentication | `client_secret_basic` or `client_secret_post`                                 | `none`                             |
| PKCE                          | Optional. Checked when the request sends a challenge.                         | Required.                          |
| Introspection                 | When `introspection_allowed` is on.                                           | Never.                             |

The client ID is a UUID. A client's kind cannot change; create a new client instead.

| Setting                     | Limits                                                  | What it does                                                                                                                                                                                                                                                 |
| --------------------------- | ------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `display_name`              | Required, 100 characters.                               | Shown on the hosted sign-in page and the sign-out confirmation.                                                                                                                                                                                              |
| Logo                        | A PNG or JPEG, 512 KB, at most 4000 pixels a side.      | Shown on the hosted sign-in page. Uploaded with `UploadOidcClientLogo` or on the client's page.                                                                                                                                                              |
| `redirect_uris`             | Up to 50.                                               | Where the provider may send the browser back. Matched exactly. Each is `https`, or `http` on `localhost` or a loopback address. A public client may also register a custom scheme in reverse-DNS form for a native app, such as `com.example.app:/callback`. |
| `post_logout_redirect_uris` | Up to 50.                                               | Where [sign-out](#sign-out) may send the browser back. Matched exactly, with the same rules.                                                                                                                                                                 |
| `always_reauthenticate`     | Off by default.                                         | Ignores the browser session: every authorization request runs the hosted page. See [Single sign-on](#single-sign-on).                                                                                                                                        |
| `introspection_allowed`     | Off by default. Confidential clients only.              | Lets the client call the [introspection endpoint](#introspection).                                                                                                                                                                                           |
| `allowed_groups`            | Up to 100 groups of the project. Empty admits everyone. | Only users in one of them may sign in to this client. See [Limit a client to groups](#limit-a-client-to-groups).                                                                                                                                             |

With the management API, a confidential client's first secret is in the create response, and only there:

```bash
curl https://auth.example.com/api/emailauthn.admin.v1.OidcClientService/CreateOidcClient \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "parent": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859",
    "oidcClient": {
      "displayName": "Grafana",
      "kind": "OIDC_CLIENT_KIND_CONFIDENTIAL",
      "redirectUris": ["https://grafana.example.com/login/generic_oauth"],
      "postLogoutRedirectUris": ["https://grafana.example.com/login"]
    },
    "requestId": "create-grafana-client"
  }'
```

```json
{
  "oidcClient": {
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/oidcClients/01a1be06-3c1d-7b52-9a40-6f2f0a6f1b0e",
    "displayName": "Grafana",
    "kind": "OIDC_CLIENT_KIND_CONFIDENTIAL",
    "clientId": "01a1be06-3c1d-7b52-9a40-6f2f0a6f1b0e",
    "redirectUris": ["https://grafana.example.com/login/generic_oauth"],
    "postLogoutRedirectUris": ["https://grafana.example.com/login"],
    "alwaysReauthenticate": false,
    "introspectionAllowed": false,
    "logoUri": "",
    "secrets": [
      {
        "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/oidcClients/01a1be06-3c1d-7b52-9a40-6f2f0a6f1b0e/secrets/01a1be06-3c1e-7d40-8b21-0f3e9c7a5d12",
        "hint": "Qx7w",
        "createTime": "2026-12-12T15:04:05Z"
      }
    ],
    "createTime": "2026-12-12T15:04:05Z",
    "updateTime": "2026-12-12T15:04:05Z",
    "logoSha256": "",
    "etag": "\"hp0irbh9vk\""
  },
  "secret": {
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/oidcClients/01a1be06-3c1d-7b52-9a40-6f2f0a6f1b0e/secrets/01a1be06-3c1e-7d40-8b21-0f3e9c7a5d12",
    "secret": "ea_cs_V3cR9k2mYbN0pT4sL8aZqH6uJ1eW5xD7fG2iK0oQx7w",
    "hint": "Qx7w",
    "createTime": "2026-12-12T15:04:05Z"
  }
}
```

A retry with the same `requestId` returns the same response and creates nothing. Every change to a client is a security event: `oidc_client.created`, `oidc_client.updated`, `oidc_client.deleted`, `oidc_client.secret_created`, and `oidc_client.secret_deleted`.

#### What to enter in the other software

| The software asks for         | Enter                                                                                                                                                                                                                                                             |
| ----------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Issuer, or discovery URL      | `https://auth.example.com/api/projects/{project}`, or the same with `/.well-known/openid-configuration` added. The client list page shows the discovery URL.                                                                                                      |
| Client ID                     | The client's UUID.                                                                                                                                                                                                                                                |
| Client secret                 | The `ea_cs_…` secret, for a confidential client.                                                                                                                                                                                                                  |
| Scopes                        | `openid email profile`, plus `groups` for the groups claim and `offline_access` for a refresh token.                                                                                                                                                              |
| Redirect or callback URI      | Nothing here: copy the URI the software documents into the client's `redirect_uris`. A URI that differs in any way fails with [`OIDC_REDIRECT_URI_MISMATCH`](https://emailauthn.com/docs/integrate/openid-connect/troubleshooting.md#oidc-redirect-uri-mismatch). |
| Token endpoint authentication | `client_secret_basic` or `client_secret_post`. Either works.                                                                                                                                                                                                      |

#### Rotate a client secret

A confidential client holds at most two secrets, so you can replace one without downtime:

1. Create a second secret (`CreateOidcClientSecret`, or on the client's page). It is shown once.
2. Give it to the application. Both secrets work meanwhile.
3. Delete the old secret (`DeleteOidcClientSecret`). Each secret's `lastUseTime`, updated at most hourly, shows whether the old one is still in use.

A third secret is refused with `LIMIT_REACHED`, and deleting a confidential client's last secret with `LAST_SIGN_IN_METHOD`. Only a hash of each secret is stored, with its last four characters as a hint; a lost secret cannot be shown again.

### Discovery

The issuer is the project's, the same one its product API access tokens carry: `{public URL}/api/projects/{project}`. Every endpoint is under it.

| Endpoint        | Path under the issuer               |
| --------------- | ----------------------------------- |
| Discovery       | `/.well-known/openid-configuration` |
| JWKS            | `/.well-known/jwks.json`            |
| Authorization   | `/authorize` (GET or POST)          |
| Token           | `/token`                            |
| Userinfo        | `/userinfo` (GET or POST)           |
| Revocation      | `/revoke`                           |
| Introspection   | `/introspect`                       |
| End session     | `/logout` (GET or POST)             |
| A client's logo | `/clients/{client}/logo`            |

```bash
curl https://auth.example.com/api/projects/01a1be04-5890-7fe1-9d57-c81c4dada859/.well-known/openid-configuration
```

```json
{
  "acr_values_supported": ["aal1", "aal2"],
  "authorization_endpoint": "https://auth.example.com/api/projects/01a1be04-5890-7fe1-9d57-c81c4dada859/authorize",
  "authorization_response_iss_parameter_supported": true,
  "claims_parameter_supported": false,
  "claims_supported": [
    "iss", "sub", "aud", "exp", "iat", "auth_time", "nonce", "sid", "acr", "amr",
    "email", "email_verified", "name", "updated_at", "groups"
  ],
  "code_challenge_methods_supported": ["S256"],
  "end_session_endpoint": "https://auth.example.com/api/projects/01a1be04-5890-7fe1-9d57-c81c4dada859/logout",
  "grant_types_supported": ["authorization_code", "refresh_token"],
  "id_token_signing_alg_values_supported": ["RS256", "ES256", "EdDSA"],
  "introspection_endpoint": "https://auth.example.com/api/projects/01a1be04-5890-7fe1-9d57-c81c4dada859/introspect",
  "introspection_endpoint_auth_methods_supported": ["client_secret_basic", "client_secret_post"],
  "issuer": "https://auth.example.com/api/projects/01a1be04-5890-7fe1-9d57-c81c4dada859",
  "jwks_uri": "https://auth.example.com/api/projects/01a1be04-5890-7fe1-9d57-c81c4dada859/.well-known/jwks.json",
  "prompt_values_supported": ["none", "login", "consent", "select_account"],
  "request_parameter_supported": false,
  "request_uri_parameter_supported": false,
  "response_modes_supported": ["query", "form_post"],
  "response_types_supported": ["code"],
  "revocation_endpoint": "https://auth.example.com/api/projects/01a1be04-5890-7fe1-9d57-c81c4dada859/revoke",
  "revocation_endpoint_auth_methods_supported": ["client_secret_basic", "client_secret_post", "none"],
  "scopes_supported": ["openid", "email", "profile", "groups", "offline_access"],
  "subject_types_supported": ["public"],
  "token_endpoint": "https://auth.example.com/api/projects/01a1be04-5890-7fe1-9d57-c81c4dada859/token",
  "token_endpoint_auth_methods_supported": ["client_secret_basic", "client_secret_post", "none"],
  "userinfo_endpoint": "https://auth.example.com/api/projects/01a1be04-5890-7fe1-9d57-c81c4dada859/userinfo"
}
```

- `id_token_signing_alg_values_supported` always lists RS256, ES256, and EdDSA, whatever the project signs with now, so a relying party that reads the list once keeps working when the project rotates to another algorithm. A project signs with RS256 until you rotate to another algorithm on its **Signing keys** page; check that your software [verifies the new algorithm](https://emailauthn.com/docs/integrate/openid-connect/troubleshooting.md#id-tokens-fail-verification-after-a-key-rotation) first. See [Access tokens](https://emailauthn.com/docs/concepts/access-tokens.md).
- The discovery document and the JWKS may be cached for 5 minutes (`Cache-Control: public, max-age=300`). A new signing key is published 5 minutes before it signs.
- The token, userinfo, and revocation endpoints answer CORS preflights from any origin, for a public client in a browser. Introspection does not: it is a server's call.

### Sign a user in

#### 1. Send the browser to the authorization endpoint

```text
https://auth.example.com/api/projects/01a1be04-5890-7fe1-9d57-c81c4dada859/authorize
  ?response_type=code
  &client_id=01a1be06-3c1d-7b52-9a40-6f2f0a6f1b0e
  &redirect_uri=https%3A%2F%2Fgrafana.example.com%2Flogin%2Fgeneric_oauth
  &scope=openid%20email%20profile%20offline_access
  &state=af0ifjsldkj
  &nonce=n-0S6_WzA2Mj
  &code_challenge=E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM
  &code_challenge_method=S256
```

| Parameter                                 |                                                                                                                                                                                                                                                                                                                                                                                |
| ----------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `response_type`                           | Required. Must be `code`.                                                                                                                                                                                                                                                                                                                                                      |
| `client_id`                               | Required. A client of this project.                                                                                                                                                                                                                                                                                                                                            |
| `redirect_uri`                            | Required. One of the client's redirect URIs, exactly.                                                                                                                                                                                                                                                                                                                          |
| `scope`                                   | Required. Must include `openid`. `email`, `profile`, and `groups` add claims to the ID token and userinfo; `offline_access` adds a refresh token. Other scopes are dropped.                                                                                                                                                                                                    |
| `state`                                   | Returned unchanged with the response.                                                                                                                                                                                                                                                                                                                                          |
| `nonce`                                   | Put in the ID token the code exchange returns.                                                                                                                                                                                                                                                                                                                                 |
| `code_challenge`, `code_challenge_method` | PKCE. The method must be sent, and must be `S256`. Required for a public client.                                                                                                                                                                                                                                                                                               |
| `response_mode`                           | `query` (the default) or `form_post`.                                                                                                                                                                                                                                                                                                                                          |
| `prompt`                                  | `login` or `select_account` always shows the hosted page; `select_account` also leaves the address field empty. `none` never shows it: the request succeeds silently or fails with `login_required`, or with `interaction_required` for a client that must [ask first](#single-sign-on). `none` cannot be combined with another value. `consent` is accepted and does nothing. |
| `max_age`                                 | Seconds. A browser session that signed in longer ago than this signs in again. `0` always does.                                                                                                                                                                                                                                                                                |
| `acr_values`                              | `aal2` (without `aal1`) asks for a second factor: a browser session that signed in with one factor signs in again, and the sign-in requires two. The ID token's `acr` says which level was reached.                                                                                                                                                                            |
| `login_hint`                              | An email address. Filled in on the hosted page; a browser session for another address does not satisfy the request.                                                                                                                                                                                                                                                            |
| `id_token_hint`                           | An ID token this project issued, even an expired one. A browser session for another user does not satisfy the request.                                                                                                                                                                                                                                                         |
| `ui_locales`                              | One or more language tags, separated by spaces, such as `fr de`: the language of the hosted page, of the sign-in's emails, and of an error page. The first tag the instance has a translation for, or a nearest language for, wins; with none, the browser's `Accept-Language`, then English.                                                                                  |

No parameter may be repeated or exceed 2000 characters. The `claims` parameter is ignored; `request` and `request_uri` are refused.

#### 2. The hosted sign-in page

Unless the browser already has a session that satisfies the request (see [Single sign-on](#single-sign-on)), the browser goes to the instance's hosted page at `/auth/login`. It runs the project's [sign-in policy](https://emailauthn.com/docs/sign-in/policy.md), the same one the product API and the drop-in components run: email codes and links, passwords, passkeys, social providers, and a second factor such as an authenticator app, whichever the project turns on, and sign-up when the project allows it. The page shows the project's name, logo, and colors, and the client's display name and logo. Nothing on the page, in its title, its icon, its cookies, or its emails names EmailAuthn.

The hosted page is treated like a publishable key: the project's abuse rules and its CAPTCHA, when it has one, apply, and an address that cannot sign in gets the same screens as one that can, with no email sent. See [Abuse protection](https://emailauthn.com/docs/security/abuse-protection.md).

The sign-in is bound to the browser that started it. If the user opens an emailed link in another browser, they approve it there, and the page tells them to return to the first browser. The first browser then names the address and asks the user to continue as it, and only after they do is it signed in and sent back to your application, so an approval given by someone else signs nobody in unseen. A sign-in left unfinished expires after 15 minutes. One finished but not yet sent back, such as a user still saving new recovery codes, returns to your application within 10 minutes of finishing or not at all.

#### 3. The response

When the sign-in completes, the browser returns to your redirect URI:

```text
https://grafana.example.com/login/generic_oauth?code=ea_ac_J0mNnVQ0…&state=af0ifjsldkj&iss=https%3A%2F%2Fauth.example.com%2Fapi%2Fprojects%2F01a1be04-5890-7fe1-9d57-c81c4dada859
```

- Check that `state` is the value you sent, and that `iss` is the issuer you expect (RFC 9207).
- The code starts with `ea_ac_`, works once, and expires after one minute.
- With `response_mode=form_post`, the same fields arrive as an HTML form POSTed to your redirect URI.

#### Errors

What the provider does with a bad request depends on whether it can trust the redirect URI yet.

- **Before the redirect URI is trusted** (an unknown `client_id`, a `redirect_uri` the client has not registered, a repeated `client_id`, `redirect_uri`, or `response_mode`, or a request that cannot be read), the browser sees an error page with the reason code and the project's support link, and is never redirected. Fix the client's registration or the request.

- **After**, every failure redirects to your redirect URI, in the requested response mode, with `error`, `error_description`, `error_reason`, `state`, and `iss`. `error` is the standard OAuth code; `error_reason` is EmailAuthn's own reason, left out when there is none. [Troubleshoot OpenID Connect](https://emailauthn.com/docs/integrate/openid-connect/troubleshooting.md) has the fix for each.

```text
https://grafana.example.com/login/generic_oauth?error=login_required&error_description=the+user+must+sign+in&error_reason=OIDC_LOGIN_REQUIRED&state=af0ifjsldkj&iss=https%3A%2F%2Fauth.example.com%2Fapi%2Fprojects%2F01a1be04-5890-7fe1-9d57-c81c4dada859
```

#### 4. Exchange the code

```bash
curl https://auth.example.com/api/projects/01a1be04-5890-7fe1-9d57-c81c4dada859/token \
  -u "01a1be06-3c1d-7b52-9a40-6f2f0a6f1b0e:$CLIENT_SECRET" \
  -d grant_type=authorization_code \
  -d code=ea_ac_J0mNnVQ0... \
  -d redirect_uri=https://grafana.example.com/login/generic_oauth \
  -d code_verifier=dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk
```

- A confidential client authenticates with HTTP Basic (`client_secret_basic`) or with `client_id` and `client_secret` in the form (`client_secret_post`), never both.
- A public client sends `client_id` in the form and no secret (`none`).
- `redirect_uri` must equal the one in the authorization request. `code_verifier` must match the challenge, and must be left out when the request had none.
- A code presented a second time fails, and also revokes the session the first exchange created (RFC 6749 §4.1.2): someone else had the code.
- The exchange fails if the user was blocked or signed this browser out since the code was issued.

```json
{
  "access_token": "eyJhbGciOiJFUzI1NiIsImtpZCI6IjAxYTFiZTA0...",
  "token_type": "Bearer",
  "expires_in": 600,
  "id_token": "eyJhbGciOiJFUzI1NiIsImtpZCI6IjAxYTFiZTA0...",
  "scope": "openid email profile offline_access",
  "refresh_token": "ea_rt_AaG-BIEWcWa_0rio-AAAAAAx3k..."
}
```

`expires_in` is the project's access token lifetime, 10 minutes by default. `scope` is what was granted: the requested scopes the provider supports. `refresh_token` is present only when `offline_access` was granted. A failure answers with a JSON body carrying `error`, `error_description`, and `error_reason`; a failed client authentication is `401` with `WWW-Authenticate: Basic realm="OpenID Connect"`.

### Single sign-on

When the hosted page signs a user in, it also signs in the browser: a **browser session** for the project, kept in an HttpOnly cookie on the instance's domain. A later authorization request from any client of the same project, in the same browser, reuses it: the provider answers with a code at once and the user sees nothing. That is a **silent login**.

A browser session lasts the project's session lifetime, at most 30 days. Each browser holds at most one per project: signing in as another user replaces it.

The browser session does **not** satisfy a request, and the hosted page runs, when:

- the client has `always_reauthenticate` on,
- `prompt` is `login` or `select_account`,
- `max_age` has passed since the browser session signed in, or is `0`,
- `acr_values` asks for `aal2` and the browser session signed in with one factor,
- `login_hint` names an address other than the signed-in user's, or `id_token_hint` names another user.

A sign-in on the hosted page for the same user renews the browser session's authentication time, methods, and level. With `prompt=none`, a request the browser session cannot satisfy fails with `login_required` instead.

#### Native and loopback clients ask first

A public client whose redirect URI in the request is a custom scheme, or `http` on `localhost` or a loopback address, never gets a silent login. Any app on the device can register the same scheme or listen on the same port, and a public client has no secret to tell them apart, so a code sent there unseen could go to an app the user never opened. When the browser session satisfies such a request, the hosted page shows the client's name and the signed-in address instead, with two choices:

- **Continue** sends the browser back with a code for the browser session's user. The ID token carries the browser session's `auth_time`, `amr`, and `acr`, as a silent login's would.
- **Use another account** shows the sign-in page. Signing in there replaces the browser session.

With `prompt=none`, where no page may show, the request fails with `interaction_required`. Send the request again without `prompt=none`.

Confidential clients, and public clients redirecting to an `https` address, are not asked.

A browser session ends, with every session it created, when the user signs out through [sign-out](#sign-out), is blocked, is signed out everywhere (`RevokeUserSessions`), changes their password with sessions revoked, or when a refresh token of one of its sessions is reused.

### Tokens

#### ID token

A JWT with `typ` `JWT`, signed by the project's active signing key. It comes with every code exchange and every refresh.

| Claim                     | When                      | Value                                                                                                                                    |
| ------------------------- | ------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------- |
| `iss`, `sub`, `aud`       | Always                    | The issuer, the user's ID, and the client ID.                                                                                            |
| `iat`, `exp`              | Always                    | Issued at, and expires one access token lifetime later.                                                                                  |
| `auth_time`               | Always                    | When the user last proved themselves in this browser, in Unix seconds.                                                                   |
| `sid`                     | Always                    | The session's ID.                                                                                                                        |
| `acr`, `amr`              | Always                    | `aal1` or `aal2`, and the methods used, such as `email`, `pwd`, or `otp`.                                                                |
| `nonce`                   | When the request sent one | The `nonce`, on the code exchange only.                                                                                                  |
| `email`, `email_verified` | `email` scope             | The user's primary address, and whether it is verified.                                                                                  |
| `name`, `updated_at`      | `profile` scope           | The user's display name, when they have one, and when the user last changed, in Unix seconds.                                            |
| `groups`                  | `groups` scope            | The IDs of the user's [groups](https://emailauthn.com/docs/concepts/groups.md), as UUIDs. Left out when the user is in none.             |
| The user's custom claims  | Always                    | At the top level, each one whose name is not a standard claim. See [Users and addresses](https://emailauthn.com/docs/concepts/users.md). |

#### Access token

The same kind of [access token](https://emailauthn.com/docs/concepts/access-tokens.md) the product API issues, with a few differences for a client's session:

- The header's `typ` is `at+jwt` (RFC 9068), as on every access token. An ID token is never accepted as an access token, nor the reverse.
- `aud` is an array: `[project ID, client ID]`. `client_id` is the client's ID, and `scope` the granted scopes.
- It carries every claim a product API access token does, whatever scopes were granted: the address, the groups, and custom claims under `claims`.

Verify it like any access token: every SDK's verifier requires `at+jwt` and accepts an `aud` that is the project's ID or an array containing it, and `AuthenticateSession` with a secret key checks its session too. See [Verify tokens in your backend](https://emailauthn.com/docs/integrate/verify-tokens.md).

It is for your application and its own APIs. Sent to the product API as the credential, it is refused with `ACCESS_TOKEN_INVALID`: a client's token cannot read or change the user's account, as a [user's access token](https://emailauthn.com/docs/concepts/api-keys.md) from a product API sign-in can.

#### Refresh token

Trade it at the token endpoint, authenticating the client as for the code exchange:

```bash
curl https://auth.example.com/api/projects/01a1be04-5890-7fe1-9d57-c81c4dada859/token \
  -u "01a1be06-3c1d-7b52-9a40-6f2f0a6f1b0e:$CLIENT_SECRET" \
  -d grant_type=refresh_token \
  -d refresh_token=ea_rt_AaG-BIEWcWa_0rio-AAAAAAx3k...
```

- It rotates like any [session's](https://emailauthn.com/docs/concepts/sessions.md) refresh token: each response carries a new one, a spent one presented again ends the session, and the one just replaced stays acceptable for 10 seconds.
- It works only for the client it was issued to. Another client's refresh token is refused before anything rotates, and so is the product API's `RefreshSession`, with `REFRESH_TOKEN_INVALID`.
- Each response carries the scopes granted at sign-in, never more, and a new ID token without `nonce`.
- Each refresh checks the client's [access rule](#limit-a-client-to-groups) again.

### Userinfo

```bash
curl https://auth.example.com/api/projects/01a1be04-5890-7fe1-9d57-c81c4dada859/userinfo \
  -H "Authorization: Bearer $ACCESS_TOKEN"
```

```json
{
  "sub": "01a1be04-8115-74e4-ba7b-cc8079db2e6e",
  "email": "ada@example.com",
  "email_verified": true,
  "name": "Ada Lovelace",
  "updated_at": 1794189328
}
```

The access token goes in the `Authorization` header, or as `access_token` in a POST form. The answer is `sub` plus the claims the session's scopes grant, as in the ID token, and the user's custom claims. The endpoint checks the session as well as the token, so it answers `401` with `invalid_token` once the session is revoked, even before the token expires.

### Revocation

```bash
curl https://auth.example.com/api/projects/01a1be04-5890-7fe1-9d57-c81c4dada859/revoke \
  -u "01a1be06-3c1d-7b52-9a40-6f2f0a6f1b0e:$CLIENT_SECRET" \
  -d token=ea_rt_AaG-BIEWcWa_0rio-AAAAAAx3k...
```

The client authenticates as at the token endpoint; a public client sends its `client_id`. A refresh token of one of the client's own sessions revokes that session. Anything else, such as another client's token or an access token, is ignored, and the answer is `200` either way (RFC 7009). An access token cannot be revoked: it expires within the access token lifetime, and revoking its session stops userinfo and introspection from accepting it at once.

Revocation ends one session. To end the browser session too, use [sign-out](#sign-out).

### Introspection

A confidential client with `introspection_allowed` may ask whether a token is active. Any other client is refused with `403` and `unauthorized_client`.

```bash
curl https://auth.example.com/api/projects/01a1be04-5890-7fe1-9d57-c81c4dada859/introspect \
  -u "01a1be06-3c1d-7b52-9a40-6f2f0a6f1b0e:$CLIENT_SECRET" \
  -d token=eyJhbGciOiJFUzI1NiIsImtpZCI6IjAxYTFiZTA0...
```

- **An access token** is active while its signature and expiry hold and its session is live: any access token of the project, a client's or the product API's. The answer is its claims, with `active` and `token_type` `Bearer`.
- **A refresh token** is active only when it belongs to the calling client's own session and is the current one, or the one replaced within the last 10 seconds. The answer has `active`, `token_type` `refresh_token`, `iss`, `sub`, `client_id`, `scope`, `sid`, `iat` and `exp` (the session's), and `auth_time`.
- Anything else is `{"active": false}`.

Introspection is read-only: a refresh token it inspects does not rotate.

```json
{
  "active": true,
  "token_type": "Bearer",
  "iss": "https://auth.example.com/api/projects/01a1be04-5890-7fe1-9d57-c81c4dada859",
  "sub": "01a1be04-8115-74e4-ba7b-cc8079db2e6e",
  "aud": ["01a1be04-5890-7fe1-9d57-c81c4dada859", "01a1be06-3c1d-7b52-9a40-6f2f0a6f1b0e"],
  "client_id": "01a1be06-3c1d-7b52-9a40-6f2f0a6f1b0e",
  "scope": "openid email profile offline_access",
  "sid": "01a1be04-8116-7166-bfd2-b8a8f80b6405",
  "jti": "01a1be04-8117-7c2e-9a4b-5f0d6c3e8a21",
  "auth_time": 1794189328,
  "acr": "aal1",
  "amr": ["email"],
  "email": "ada@example.com",
  "email_verified": true,
  "iat": 1794189328,
  "exp": 1794189928
}
```

### Sign-out

RP-initiated logout: send the browser to the end session endpoint, by GET or POST.

```text
https://auth.example.com/api/projects/01a1be04-5890-7fe1-9d57-c81c4dada859/logout
  ?id_token_hint=eyJhbGciOiJFUzI1NiIsInR5cCI6IkpXVCJ9...
  &post_logout_redirect_uri=https%3A%2F%2Fgrafana.example.com%2Flogin
  &state=xyz
```

| Parameter                  |                                                                                                                   |
| -------------------------- | ----------------------------------------------------------------------------------------------------------------- |
| `id_token_hint`            | An ID token this project issued to the client. Its expiry is ignored.                                             |
| `client_id`                | The client. Optional with a hint, which names it; it must name the same client.                                   |
| `post_logout_redirect_uri` | One of the client's post-logout redirect URIs, exactly. Needs a hint or `client_id`.                              |
| `state`                    | Returned with the redirect.                                                                                       |
| `ui_locales`               | The language of the confirmation page, the signed-out page, and an error page, chosen as `/authorize` chooses it. |

A parameter of the table that is repeated, or longer than 4000 characters, shows an error page. Any other parameter is ignored.

- **With a valid `id_token_hint`**, the sign-out happens at once. The browser session the hinted session belongs to ends, and so does this browser's, when it is the same user's, each with every session it created. The browser goes to `post_logout_redirect_uri` with `state`, or, without one, to a page that says the user is signed out.
- **Without one**, or with one that does not verify, the browser goes to a confirmation page on the instance, `/auth/logout`, which names the client and asks the user to confirm. Confirming ends this browser's session and returns to `post_logout_redirect_uri` with `state`, when there is one. Declining ends nothing. The confirmation is bound to this browser and expires after 10 minutes.

A `post_logout_redirect_uri` the client has not registered or that comes with nothing to name the client, an unknown `client_id`, or a hint issued to another client than `client_id` shows an error page and never redirects. Every sign-out writes an `oidc.logout` [security event](https://emailauthn.com/docs/security/security-log.md).

Other clients of the project are not told. Their access tokens stay valid until they expire, and their next refresh fails because the session was revoked.

### Limit a client to groups

A client with `allowed_groups` admits only users in at least one of those groups. Anyone else is refused at three points:

- **A silent login** fails with `access_denied`, and so does a request that would otherwise [ask first](#native-and-loopback-clients-ask-first).
- **After the hosted page**, the sign-in itself succeeds, so the browser session exists, but the page tells the user their account may not sign in to the client, and the redirect carries `error=access_denied`.
- **A refresh** fails with `invalid_grant`, so removing a user from the group signs them out of the client at its next refresh. Access tokens already issued stay valid until they expire.

Each refusal has `error_reason` `OIDC_ACCESS_DENIED` and writes an `oidc.access_denied` event. A group a client lists cannot be deleted (`GROUP_IN_USE`). See [Groups](https://emailauthn.com/docs/concepts/groups.md).

### Invite users

To bring someone to a client before they have an account, create the user with an invitation. `invitationUri` is the page of your application that starts its authorization request, and its origin must be one of a project redirect URI, an allowed origin, or a redirect URI of one of the project's OpenID Connect clients:

```json
{
  "user": {
    "displayName": "Ada Lovelace"
  },
  "email": "ada@example.com",
  "sendInvitation": true,
  "invitationUri": "https://grafana.example.com/login"
}
```

The invitation email links to `invitationUri` with `login_hint` set to the address. Pass `login_hint` on to the authorization request, and the hosted page fills it in. An `invitationUri` with any other origin is refused with `INVITATION_URI_NOT_ALLOWED`, and no user is created. See [Sign-ups](https://emailauthn.com/docs/sign-in/sign-ups.md).

### Conformance

The OpenID Foundation's conformance suite passes its basic, config, form_post, and RP-initiated logout certification test plans, with no failures. Its warnings are deliberate:

- Error redirects, `login_required` among them, carry `error_reason` beside the standard fields. It is an addition the specification does not define.
- The ID token carries `email` for `scope=email`, where the suite expects it only from userinfo, because most generic relying parties read it from the ID token.
- With `scope=profile`, the ID token has no `name` when the user has no display name, as with the suite's test user.

The suite skips the address and phone scopes, which are not offered, and request objects, which are refused as the specification allows. A few tests ask a person to judge a screenshot of a page, such as the error page, the sign-out confirmation, or a forced sign-in; those are not counted.

EmailAuthn is not certified by the OpenID Foundation.

## Troubleshoot OpenID Connect

Every error a project's OpenID Connect provider returns has a code. Find the code below for its cause and its fix. When something is wrong and there is no code, see [Problems with no error code](#problems-with-no-error-code).

### Find the code

| Where it fails                                                                                      | Where the code is                                                                                                                                                                                                                                                                                                                             |
| --------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| A page on the instance says "This sign-in link does not work" or "This sign-out link does not work" | On the page, under the message.                                                                                                                                                                                                                                                                                                               |
| Your app, when the browser returns to it                                                            | `error` and `error_reason`, in the redirect URI's query string or the posted form.                                                                                                                                                                                                                                                            |
| Your server's call to the token, revocation, or introspection endpoint                              | `error` and `error_reason`, in the JSON body. Your app's log may be the only place it shows.                                                                                                                                                                                                                                                  |
| You cannot see the response                                                                         | The project's **Security** page: the `oidc.authorize_failed`, `oidc.token_failed`, and `oidc.access_denied` events carry the client and the reason. A request whose `client_id` names no client of the project writes no event, and neither does a failed sign-out. See [Security log](https://emailauthn.com/docs/security/security-log.md). |

`error_reason` is EmailAuthn's own code and names the cause. `error` is the standard OAuth code, which several causes can share. `error_description` says what was wrong in words. When your app shows only `error`, start here:

| `error`                                                                        | `error_reason`                                                                                                                                                                                                                                                         |
| ------------------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `access_denied`                                                                | [`OIDC_ACCESS_DENIED`](#oidc-access-denied)                                                                                                                                                                                                                            |
| `interaction_required`, `login_required`                                       | [`OIDC_LOGIN_REQUIRED`](#oidc-login-required)                                                                                                                                                                                                                          |
| `invalid_client`                                                               | [`OIDC_CLIENT_AUTH_FAILED`](#oidc-client-auth-failed)                                                                                                                                                                                                                  |
| `invalid_grant`, exchanging a code                                             | [`OIDC_CODE_INVALID`](#oidc-code-invalid), [`OIDC_GRANT_CLIENT_MISMATCH`](#oidc-grant-client-mismatch), [`OIDC_PKCE_VERIFIER_MISMATCH`](#oidc-pkce-verifier-mismatch), [`OIDC_REDIRECT_URI_MISMATCH`](#oidc-redirect-uri-mismatch), or [`USER_BLOCKED`](#user-blocked) |
| `invalid_grant`, refreshing                                                    | [`REFRESH_TOKEN_INVALID`](#refresh-token-invalid), [`REFRESH_TOKEN_REUSED`](#refresh-token-reused), [`SESSION_EXPIRED` or `SESSION_REVOKED`](#session-expired-or-session-revoked), or [`OIDC_ACCESS_DENIED`](#oidc-access-denied)                                      |
| `invalid_request`                                                              | [`INVALID_ARGUMENT`](#invalid-argument), [`OIDC_PKCE_REQUIRED`](#oidc-pkce-required), [`OIDC_RESPONSE_MODE_UNSUPPORTED`](#oidc-response-mode-unsupported), or [`OIDC_RESPONSE_TYPE_UNSUPPORTED`](#oidc-response-type-unsupported)                                      |
| `invalid_scope`                                                                | [`OIDC_SCOPE_INVALID`](#oidc-scope-invalid)                                                                                                                                                                                                                            |
| `invalid_token`, from userinfo                                                 | None. The access token is missing, invalid, or expired, or its session was revoked. Refresh, or sign the user in again.                                                                                                                                                |
| `request_not_supported`, `request_uri_not_supported`, `unsupported_grant_type` | [`INVALID_ARGUMENT`](#invalid-argument)                                                                                                                                                                                                                                |
| `server_error`                                                                 | None. The instance failed. Try again, then read the instance's log.                                                                                                                                                                                                    |
| `unauthorized_client`                                                          | [`OIDC_INTROSPECTION_NOT_ALLOWED`](#oidc-introspection-not-allowed)                                                                                                                                                                                                    |
| `unsupported_response_type`                                                    | [`OIDC_RESPONSE_TYPE_UNSUPPORTED`](#oidc-response-type-unsupported)                                                                                                                                                                                                    |

### Signing in

#### OIDC_CLIENT_UNKNOWN

`client_id` names no client of the project. Signing out with an unknown `client_id` fails the same way.

**Fix:** Copy the client ID from the project's **OpenID Connect** page. If it already matches, check that the issuer URL holds the ID of the same project.

#### OIDC_REDIRECT_URI_MISMATCH

`redirect_uri` is not one of the client's redirect URIs. The two must be identical: scheme, host, port, path, and trailing slash.

**Fix:** Read the `redirect_uri` that was sent from the error page's address, and add it to the client's redirect URIs. If it is not the address your users visit, such as `http` in place of `https` or an internal host, your app is building it from the request it receives behind a reverse proxy. Set the app's public URL, or have it trust the proxy's forwarded headers.

From the token endpoint, the code exchange sent a different `redirect_uri` than the authorization request. Send the same one in both.

#### OIDC_PKCE_REQUIRED

A public client sent no `code_challenge`, or `code_challenge_method` is not `S256`.

**Fix:** Turn on PKCE with `S256` in your library. If the app runs on a server that can keep a secret, register a confidential client instead, for which PKCE is optional.

#### OIDC_SCOPE_INVALID

`scope` does not include `openid`.

**Fix:** Ask for `openid email profile`, plus `groups` and `offline_access` if you need them.

#### OIDC_LOGIN_REQUIRED

The request sent `prompt=none`, and the user has to see a page first. With `login_required`, they have to sign in. With `interaction_required`, they have to [confirm the sign-in](https://emailauthn.com/docs/integrate/openid-connect.md#native-and-loopback-clients-ask-first).

**Fix:** This is the normal answer to a silent check. Send the request again without `prompt=none`.

#### OIDC_ACCESS_DENIED

The client has **Allowed groups**, and the user is in none of them. At a refresh, the user has left them since signing in.

**Fix:** Add the user to one of the groups, or one of the user's groups to the client. See [Limit a client to groups](https://emailauthn.com/docs/integrate/openid-connect.md#limit-a-client-to-groups).

#### OIDC_RESPONSE_TYPE_UNSUPPORTED

`response_type` is missing or is not `code`.

**Fix:** Set your library to the authorization code flow. The implicit and hybrid flows are not supported.

#### OIDC_RESPONSE_MODE_UNSUPPORTED

`response_mode` is not `query` or `form_post`.

**Fix:** Use one of the two, or leave it out for `query`.

### Getting and using tokens

#### OIDC_CLIENT_AUTH_FAILED

The client is unknown, or its credentials are wrong: the secret does not match, a confidential client sent none, a public client sent one, or the request sent the secret both in a Basic header and in the form. A body that is not a URL-encoded form, such as JSON, fails this way too, since the credentials in it are not read.

**Fix:** Create a new secret on the client's page and give it to your app. Remove the secret if the client is public. After [rotating a secret](https://emailauthn.com/docs/integrate/openid-connect.md#rotate-a-client-secret), delete the old one only once your app uses the new one.

#### OIDC_CODE_INVALID

The authorization code is unknown, already used, or more than a minute old. It also fails if the user was deleted or signed out before the exchange.

**Fix:** Exchange the code once, as soon as the callback receives it. If the code was already used, look for a callback that runs twice, such as a page reload or a retry. Using a code again also ends the session it created.

#### OIDC_GRANT_CLIENT_MISMATCH

The code was issued to another client.

**Fix:** Use the same client ID for the authorization request and the code exchange.

#### OIDC_PKCE_VERIFIER_MISMATCH

`code_verifier` does not match the request's `code_challenge`, or was sent when the request had no challenge.

**Fix:** Keep the verifier with the `state` it was made for, so that a second sign-in in another tab does not replace it. If your app runs on several servers, keep both where every server can read them.

#### REFRESH_TOKEN_REUSED

A refresh token that had already been replaced was sent again, so the session was ended.

**Fix:** Store the new refresh token from every response. The old one works for 10 more seconds. If several processes refresh the same session, let only one do it at a time. The user has to sign in again.

#### REFRESH_TOKEN_INVALID

The refresh token is malformed, unknown, or another client's.

**Fix:** Send the token exactly as it was issued, with the client it was issued to. Otherwise, sign the user in again.

#### SESSION_EXPIRED or SESSION_REVOKED

The session reached the end of its lifetime, or of the project's idle lifetime without a refresh. Or the user signed out, was signed out, or was blocked.

**Fix:** Sign the user in again. Unblock a blocked user first, if they should have access.

#### USER_BLOCKED

The user is blocked.

**Fix:** Unblock the user on their page in the dashboard, if they should have access.

#### OIDC_INTROSPECTION_NOT_ALLOWED

The client may not call the introspection endpoint.

**Fix:** Turn on **May introspect tokens** on the client's page. A public client can never introspect.

### Signing out

#### OIDC_POST_LOGOUT_URI_MISMATCH

`post_logout_redirect_uri` is not one of the client's post-logout redirect URIs, or the request does not say which client it is for.

**Fix:** Add the URI to the client's post-logout redirect URIs, exactly as it was sent. They are a separate list from the redirect URIs. Send `id_token_hint` or `client_id` with it.

#### OIDC_ID_TOKEN_HINT_INVALID

`id_token_hint` was issued to another client than `client_id`. Or it is not an ID token this project issued, and the request has a `post_logout_redirect_uri` but no `client_id`.

**Fix:** Send the ID token from this client's own sign-in, unchanged. It may be expired. Do not send an access token.

### Any endpoint

#### INVALID_ARGUMENT

The request is malformed, or asks for something the provider does not support. `error_description`, or the message on the error page, names the parameter.

**Fix:** Correct that parameter. The usual ones are:

- A parameter sent twice, or one that is too long.
- `prompt=none` together with another `prompt`, or a `prompt` the provider does not know.
- A `max_age` that is not a whole number of seconds.
- `request` or `request_uri`. Turn off request objects in your library.
- A token request that lacks `grant_type`, `code`, `refresh_token`, or `token`, or whose form cannot be read. With HTTP Basic, a JSON body ends here too.
- A `grant_type` other than `authorization_code` and `refresh_token`.

### Problems with no error code

#### Users are signed back in without being asked

Your app ended its own session, but the browser is still signed in to the project, so the next request [succeeds silently](https://emailauthn.com/docs/integrate/openid-connect.md#single-sign-on).

**Fix:** When a user signs out, also send the browser to the [end session endpoint](https://emailauthn.com/docs/integrate/openid-connect.md#sign-out), with the ID token as `id_token_hint`.

#### Sign-out asks the user to confirm

The request had no `id_token_hint`, or one that does not verify. The instance asks so that another site cannot sign your users out with a link.

**Fix:** Keep the ID token from the sign-in, and send it as `id_token_hint`.

#### Groups are missing, or a role is not applied

**Fix:** Check these in order:

1. Your app asks for the `groups` scope.
2. The user is in a group. If they are in none, there is no `groups` claim at all.
3. Your app compares group IDs. The claim never holds names. Copy the ID from the group's page.
4. The user has signed in or refreshed since the group changed.

#### The app says a username is missing

The provider sends no `preferred_username` or `nickname` claim.

**Fix:** Set the app's username claim to `email`.

#### The library refuses an `http` issuer

Many libraries accept only `https`, and fail before they reach an instance on `http://localhost`.

**Fix:** Turn on your library's option for insecure requests, in development only.

#### ID tokens fail verification after a key rotation

The project now signs with an algorithm your library does not accept. Projects sign with RS256 until you [rotate the key](https://emailauthn.com/docs/concepts/access-tokens.md) to ES256 or EdDSA. Some libraries accept only RS256 until you configure them (Spring Security), and some cannot verify EdDSA at all (Spring Security, ASP.NET Core).

**Fix:** Allow the new algorithm in your library. If it does not support it, rotate the key back to RS256.
