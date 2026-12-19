# Troubleshoot OpenID Connect

Every error a project's OpenID Connect provider returns has a code. Find the code below for its cause and its fix. When something is wrong and there is no code, see [Problems with no error code](#problems-with-no-error-code).

## Find the code

| Where it fails                                                                                      | Where the code is                                                                                                                                                                                                                                                                                                                             |
| --------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| A page on the instance says "This sign-in link does not work" or "This sign-out link does not work" | On the page, under the message.                                                                                                                                                                                                                                                                                                               |
| Your app, when the browser returns to it                                                            | `error` and `error_reason`, in the redirect URI's query string or the posted form.                                                                                                                                                                                                                                                            |
| Your server's call to the token, revocation, or introspection endpoint                              | `error` and `error_reason`, in the JSON body. Your app's log may be the only place it shows.                                                                                                                                                                                                                                                  |
| You cannot see the response                                                                         | The project's **Security** page: the `oidc.authorize_failed`, `oidc.token_failed`, and `oidc.access_denied` events carry the client and the reason. A request whose `client_id` names no client of the project writes no event, and neither does a failed sign-out. See [Security log](emailauthn://docs/security/security-log.md). |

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

## Signing in

### OIDC_CLIENT_UNKNOWN

`client_id` names no client of the project. Signing out with an unknown `client_id` fails the same way.

**Fix:** Copy the client ID from the project's **OpenID Connect** page. If it already matches, check that the issuer URL holds the ID of the same project.

### OIDC_REDIRECT_URI_MISMATCH

`redirect_uri` is not one of the client's redirect URIs. The two must be identical: scheme, host, port, path, and trailing slash.

**Fix:** Read the `redirect_uri` that was sent from the error page's address, and add it to the client's redirect URIs. If it is not the address your users visit, such as `http` in place of `https` or an internal host, your app is building it from the request it receives behind a reverse proxy. Set the app's public URL, or have it trust the proxy's forwarded headers.

From the token endpoint, the code exchange sent a different `redirect_uri` than the authorization request. Send the same one in both.

### OIDC_PKCE_REQUIRED

A public client sent no `code_challenge`, or `code_challenge_method` is not `S256`.

**Fix:** Turn on PKCE with `S256` in your library. If the app runs on a server that can keep a secret, register a confidential client instead, for which PKCE is optional.

### OIDC_SCOPE_INVALID

`scope` does not include `openid`.

**Fix:** Ask for `openid email profile`, plus `groups` and `offline_access` if you need them.

### OIDC_LOGIN_REQUIRED

The request sent `prompt=none`, and the user has to see a page first. With `login_required`, they have to sign in. With `interaction_required`, they have to [confirm the sign-in](emailauthn://docs/integrate/openid-connect.md#native-and-loopback-clients-ask-first).

**Fix:** This is the normal answer to a silent check. Send the request again without `prompt=none`.

### OIDC_ACCESS_DENIED

The client has **Allowed groups**, and the user is in none of them. At a refresh, the user has left them since signing in.

**Fix:** Add the user to one of the groups, or one of the user's groups to the client. See [Limit a client to groups](emailauthn://docs/integrate/openid-connect.md#limit-a-client-to-groups).

### OIDC_RESPONSE_TYPE_UNSUPPORTED

`response_type` is missing or is not `code`.

**Fix:** Set your library to the authorization code flow. The implicit and hybrid flows are not supported.

### OIDC_RESPONSE_MODE_UNSUPPORTED

`response_mode` is not `query` or `form_post`.

**Fix:** Use one of the two, or leave it out for `query`.

## Getting and using tokens

### OIDC_CLIENT_AUTH_FAILED

The client is unknown, or its credentials are wrong: the secret does not match, a confidential client sent none, a public client sent one, or the request sent the secret both in a Basic header and in the form. A body that is not a URL-encoded form, such as JSON, fails this way too, since the credentials in it are not read.

**Fix:** Create a new secret on the client's page and give it to your app. Remove the secret if the client is public. After [rotating a secret](emailauthn://docs/integrate/openid-connect.md#rotate-a-client-secret), delete the old one only once your app uses the new one.

### OIDC_CODE_INVALID

The authorization code is unknown, already used, or more than a minute old. It also fails if the user was deleted or signed out before the exchange.

**Fix:** Exchange the code once, as soon as the callback receives it. If the code was already used, look for a callback that runs twice, such as a page reload or a retry. Using a code again also ends the session it created.

### OIDC_GRANT_CLIENT_MISMATCH

The code was issued to another client.

**Fix:** Use the same client ID for the authorization request and the code exchange.

### OIDC_PKCE_VERIFIER_MISMATCH

`code_verifier` does not match the request's `code_challenge`, or was sent when the request had no challenge.

**Fix:** Keep the verifier with the `state` it was made for, so that a second sign-in in another tab does not replace it. If your app runs on several servers, keep both where every server can read them.

### REFRESH_TOKEN_REUSED

A refresh token that had already been replaced was sent again, so the session was ended.

**Fix:** Store the new refresh token from every response. The old one works for 10 more seconds. If several processes refresh the same session, let only one do it at a time. The user has to sign in again.

### REFRESH_TOKEN_INVALID

The refresh token is malformed, unknown, or another client's.

**Fix:** Send the token exactly as it was issued, with the client it was issued to. Otherwise, sign the user in again.

### SESSION_EXPIRED or SESSION_REVOKED

The session reached the end of its lifetime, or of the project's idle lifetime without a refresh. Or the user signed out, was signed out, or was blocked.

**Fix:** Sign the user in again. Unblock a blocked user first, if they should have access.

### USER_BLOCKED

The user is blocked.

**Fix:** Unblock the user on their page in the dashboard, if they should have access.

### OIDC_INTROSPECTION_NOT_ALLOWED

The client may not call the introspection endpoint.

**Fix:** Turn on **May introspect tokens** on the client's page. A public client can never introspect.

## Signing out

### OIDC_POST_LOGOUT_URI_MISMATCH

`post_logout_redirect_uri` is not one of the client's post-logout redirect URIs, or the request does not say which client it is for.

**Fix:** Add the URI to the client's post-logout redirect URIs, exactly as it was sent. They are a separate list from the redirect URIs. Send `id_token_hint` or `client_id` with it.

### OIDC_ID_TOKEN_HINT_INVALID

`id_token_hint` was issued to another client than `client_id`. Or it is not an ID token this project issued, and the request has a `post_logout_redirect_uri` but no `client_id`.

**Fix:** Send the ID token from this client's own sign-in, unchanged. It may be expired. Do not send an access token.

## Any endpoint

### INVALID_ARGUMENT

The request is malformed, or asks for something the provider does not support. `error_description`, or the message on the error page, names the parameter.

**Fix:** Correct that parameter. The usual ones are:

- A parameter sent twice, or one that is too long.
- `prompt=none` together with another `prompt`, or a `prompt` the provider does not know.
- A `max_age` that is not a whole number of seconds.
- `request` or `request_uri`. Turn off request objects in your library.
- A token request that lacks `grant_type`, `code`, `refresh_token`, or `token`, or whose form cannot be read. With HTTP Basic, a JSON body ends here too.
- A `grant_type` other than `authorization_code` and `refresh_token`.

## Problems with no error code

### Users are signed back in without being asked

Your app ended its own session, but the browser is still signed in to the project, so the next request [succeeds silently](emailauthn://docs/integrate/openid-connect.md#single-sign-on).

**Fix:** When a user signs out, also send the browser to the [end session endpoint](emailauthn://docs/integrate/openid-connect.md#sign-out), with the ID token as `id_token_hint`.

### Sign-out asks the user to confirm

The request had no `id_token_hint`, or one that does not verify. The instance asks so that another site cannot sign your users out with a link.

**Fix:** Keep the ID token from the sign-in, and send it as `id_token_hint`.

### Groups are missing, or a role is not applied

**Fix:** Check these in order:

1. Your app asks for the `groups` scope.
2. The user is in a group. If they are in none, there is no `groups` claim at all.
3. Your app compares group IDs. The claim never holds names. Copy the ID from the group's page.
4. The user has signed in or refreshed since the group changed.

### The app says a username is missing

The provider sends no `preferred_username` or `nickname` claim.

**Fix:** Set the app's username claim to `email`.

### The library refuses an `http` issuer

Many libraries accept only `https`, and fail before they reach an instance on `http://localhost`.

**Fix:** Turn on your library's option for insecure requests, in development only.

### ID tokens fail verification after a key rotation

The project now signs with an algorithm your library does not accept. Projects sign with RS256 until you [rotate the key](emailauthn://docs/concepts/access-tokens.md) to ES256 or EdDSA. Some libraries accept only RS256 until you configure them (Spring Security), and some cannot verify EdDSA at all (Spring Security, ASP.NET Core).

**Fix:** Allow the new algorithm in your library. If it does not support it, rotate the key back to RS256.
