# Components with your backend

The [drop-in components](emailauthn://docs/integrate/components.md) talk to your EmailAuthn instance from the browser and keep the session there. This page covers the three ways they meet your own backend: sending the user's access token to your API, keeping the refresh token in your backend's cookie instead of the browser, and running the sign-in form on endpoints of your own.

## Call your API with the access token

`auth.session.fetch(url, init)` is `fetch` with `Authorization: Bearer <access token>` added. It refreshes the token first when it is about to expire, and once more after a 401. In React, `useSession().fetch` is the same function.

```ts
import { configure } from "@micahparks/emailauthn-web";

const auth = configure({
  baseUrl: "https://auth.example.com/api",
  publishableKey: "ea_pk_...",
});

const response = await auth.session.fetch("/api/orders");
```

For another HTTP client, ask for the token on each request: `await auth.session.getAccessToken()` returns one that is still valid, refreshing first when it needs to. Prefer it to keeping the token in your own state.

Your backend checks the token on every request: [Verify tokens in your backend](emailauthn://docs/integrate/verify-tokens.md).

## Keep the refresh token in your backend

By default the refresh token is in `localStorage`, where any script on the page can read it. To keep it out of the browser, give the client an `exchange`: after each sign-in the client hands the new tokens to your backend, which keeps the refresh token in an `HttpOnly` cookie and refreshes the session itself.

```ts
import { backendExchange, configure } from "@micahparks/emailauthn-web";

configure({
  baseUrl: "https://auth.example.com/api",
  publishableKey: "ea_pk_...",
  exchange: backendExchange("/session"),
});
```

In React, pass the same `exchange` to `<EmailauthnProvider>`, from a client component.

`backendExchange("/session")` makes three POST requests to your backend, with the page's cookies:

| Request                  | Body                                                                         | Your backend answers                                                                                                                       |
| ------------------------ | ---------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------ |
| `POST /session`          | `{ accessToken, accessTokenExpireTime, refreshToken }`, the time in RFC 3339 | Keeps the refresh token in a cookie. Answers `{ accessToken, accessTokenExpireTime }`, or `{}`                                             |
| `POST /session/refresh`  | none                                                                         | Refreshes the session from the cookie and answers `{ accessToken, accessTokenExpireTime }`; `401` when there is no session or it has ended |
| `POST /session/sign-out` | none                                                                         | Revokes the session and clears the cookie; any `2xx`                                                                                       |

The client calls `/session/refresh` when a page loads and before each access token expires. An answer other than `401` that is not `2xx` keeps the session and is retried with backoff, so answer `401` only when the session has really ended. A backend that answers `{}` keeps the whole session in its own cookie: the page then has no access token, and the profile shows only the address and this device's sign-out.

This Go server implements the three endpoints with the [Go SDK](emailauthn://docs/sdks.md). It reads the secret key, the instance's base URL, and the project's token issuer from the environment:

```go
package main

import (
	"context"
	"encoding/json"
	"log"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/MicahParks/emailauthn-go"
	emailauthnv1 "github.com/MicahParks/emailauthn-go/gen/emailauthn/v1"
	"google.golang.org/protobuf/proto"
)

const refreshCookie = "refresh_token"

type session struct {
	AccessToken           string    `json:"accessToken"`
	AccessTokenExpireTime time.Time `json:"accessTokenExpireTime"`
}

func main() {
	ctx := context.Background()
	client := emailauthn.NewClient(os.Getenv("EMAILAUTHN_API_KEY"), os.Getenv("EMAILAUTHN_BASE_URL"))
	verifier, err := emailauthn.NewTokenVerifier(ctx, os.Getenv("EMAILAUTHN_ISSUER"))
	if err != nil {
		log.Fatal(err)
	}

	http.HandleFunc("POST /session", func(w http.ResponseWriter, r *http.Request) {
		var tokens struct {
			AccessToken           string    `json:"accessToken"`
			AccessTokenExpireTime time.Time `json:"accessTokenExpireTime"`
			RefreshToken          string    `json:"refreshToken"`
		}
		if err := json.NewDecoder(r.Body).Decode(&tokens); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if _, err := verifier.Verify(r.Context(), tokens.AccessToken); err != nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		setRefreshCookie(w, tokens.RefreshToken)
		writeSession(w, session{AccessToken: tokens.AccessToken, AccessTokenExpireTime: tokens.AccessTokenExpireTime})
	})

	http.HandleFunc("POST /session/refresh", func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(refreshCookie)
		if err != nil {
			http.Error(w, "signed out", http.StatusUnauthorized)
			return
		}
		refreshed, err := client.Sessions.RefreshSession(r.Context(), emailauthnv1.RefreshSessionRequest_builder{
			RefreshToken:     proto.String(cookie.Value),
			EndUserIpAddress: proto.String(endUserIP(r)),
			EndUserAgent:     proto.String(r.UserAgent()),
		}.Build())
		switch emailauthn.ReasonOf(err) {
		case emailauthnv1.ErrorReason_ERROR_REASON_REFRESH_TOKEN_INVALID,
			emailauthnv1.ErrorReason_ERROR_REASON_REFRESH_TOKEN_REUSED,
			emailauthnv1.ErrorReason_ERROR_REASON_SESSION_REVOKED,
			emailauthnv1.ErrorReason_ERROR_REASON_SESSION_EXPIRED,
			emailauthnv1.ErrorReason_ERROR_REASON_USER_BLOCKED:
			clearRefreshCookie(w)
			http.Error(w, "signed out", http.StatusUnauthorized)
			return
		}
		if err != nil {
			http.Error(w, "try again", http.StatusBadGateway)
			return
		}
		setRefreshCookie(w, refreshed.GetRefreshToken())
		writeSession(w, session{
			AccessToken:           refreshed.GetAccessToken(),
			AccessTokenExpireTime: refreshed.GetAccessTokenExpireTime().AsTime(),
		})
	})

	http.HandleFunc("POST /session/sign-out", func(w http.ResponseWriter, r *http.Request) {
		if cookie, err := r.Cookie(refreshCookie); err == nil {
			_, _ = client.Sessions.RevokeSession(r.Context(), emailauthnv1.RevokeSessionRequest_builder{
				RefreshToken: proto.String(cookie.Value),
			}.Build())
		}
		clearRefreshCookie(w)
		w.WriteHeader(http.StatusNoContent)
	})

	log.Fatal(http.ListenAndServe(":3000", nil))
}

func setRefreshCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookie,
		Value:    token,
		Path:     "/session",
		MaxAge:   30 * 24 * 60 * 60,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
	})
}

func clearRefreshCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: refreshCookie, Path: "/session", MaxAge: -1, HttpOnly: true, Secure: true})
}

func writeSession(w http.ResponseWriter, s session) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(s)
}

func endUserIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
```

- The page and these endpoints must share an origin, so the browser sends the cookie; serve both behind one host, or proxy `/session` to this server in development.
- Set the cookie's `MaxAge` to the project's session lifetime, 30 days unless you changed it on the project's **Settings** page.
- Behind a proxy, `endUserIP` should read the address your proxy forwards instead of `RemoteAddr`. The instance uses it for its abuse rules and security log.
- Refresh tokens rotate, and the instance revokes a session whose spent refresh token is used again. A second refresh with the previous token within 10 seconds gets the current one back, so two tabs that load at once do not end the session.

## Run the sign-in form on your own endpoints

`<emailauthn-sign-in>` normally runs its flow against the product API with the publishable key. Set its `backend` property and it calls your object instead, so your server can run the flow with a secret key, add checks of its own, or keep the flow's token in its own cookie. The element signs nobody in on a custom backend and follows no session: it fires `emailauthn-sign-in` when your backend says the flow finished, and the page goes where `after-sign-in-url` or your listener sends it.

The object has these methods. Each mirrors a product API call your server makes; [Sign in with the product API](emailauthn://docs/integrate/product-api.md) covers the server's side.

| Method                               | Answers                                                                                                                                                                                                                                                                    | Your server calls                                                                                                                                                                              |
| ------------------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `config()`                           | The project's public configuration (`projectConfigFromWire` on the API's message)                                                                                                                                                                                          | `GetProjectConfig`                                                                                                                                                                             |
| `create(request)`                    | A `FlowUpdate`                                                                                                                                                                                                                                                             | `CreateFlow`; `request` has `intent`, `locale`, and optionally `email`, `sendEmail`, `offerEnrollment`, `captchaToken`                                                                         |
| `advance(flow, input, captchaToken)` | A `FlowUpdate`                                                                                                                                                                                                                                                             | `AdvanceFlow` with the one input field the user gave                                                                                                                                           |
| `get(flow)`                          | A `FlowUpdate`                                                                                                                                                                                                                                                             | `GetFlow`; also the poll of a step that waits for a link                                                                                                                                       |
| `confirm(flow)`                      | A `FlowUpdate`                                                                                                                                                                                                                                                             | The user said yes to "Continue as …?", asked when a flow's `confirmApproval` is true: remember it, then `GetFlow`, and `AdvanceFlow` with `collect` and `confirmed` once the flow is completed |
| `verifyLink(token, decision)`        | `{ kind: "flow", update }`, a `FlowUpdate`; `{ kind: "approval", approval }`, where `approval` is `{ intent, ipAddress, userAgent, createTime, approvable }` and `createTime` is epoch milliseconds or `null`; or `{ kind: "decided", decision }`, `"approve"` or `"deny"` | `VerifyEmailLink`                                                                                                                                                                              |
| `current()`                          | The name of the flow this browser left for a social provider                                                                                                                                                                                                               | Needed only with social providers: without it, a provider's return is not picked up                                                                                                            |
| `resume()`                           | A flow already under way, or `null` while it still waits for an address                                                                                                                                                                                                    | Needed when the flow outlives the page, so a reload opens on its step                                                                                                                          |

A `FlowUpdate` is `{ flow, completion, extras }`: `flow` is `flowView` applied to the API's `Flow`, with `true` as its second argument after `confirm`; `completion`, once the flow finished here, is `{ user, userCreated }`; `extras` carries `totpEnrollment`, `recoveryCodes`, or `authorizationUri` when the API's answer did. An answer that finishes the flow and carries recovery codes has no `completion`: the element shows the codes, then calls `get(flow)`, which answers it. `flowView` and `projectConfigFromWire` are exported by `@micahparks/emailauthn-web`.

Assign the same object on every render: replacing it restarts the form.

## Build your own UI

`@micahparks/emailauthn-web/core` is the same client without the elements, for a UI of your own. `createSignInFlow` is the state machine the sign-in form runs, with every step exported with its actions:

```ts
import { codeStep, createEmailauthn, createSignInFlow, emailStep } from "@micahparks/emailauthn-web/core";

const auth = createEmailauthn({
  baseUrl: "https://auth.example.com/api",
  publishableKey: "ea_pk_...",
});

const flow = createSignInFlow({
  backend: auth.flowBackend,
  config: await auth.config(),
  options: { locale: "en" },
});
flow.subscribe(() => console.log(flow.getState()));

await flow.send(emailStep, "submit", { email: "ada@example.com" });
await flow.send(codeStep, "submit", { code: "123456" });
```

The state is `{ step, data, busy, error }`. The other steps (`passwordStep`, `secondFactorStep`, `enrollStep`, and the rest) are exported the same way, and so are the pieces the elements use: `browserPasskeys()` for WebAuthn, `qrCode(text)` for an authenticator app's QR code, and `createAccount(client)` for what the profile does (`user()`, `setPassword()`, `addPasskey()`, `confirmTotp()`, `sessions()`, and more).

A change the project guards with a recent sign-in fails with `REAUTHENTICATION_REQUIRED`. `stepUpFor(error)` reads what it asks for; run a `FLOW_INTENT_REAUTHENTICATE` flow on `auth.userFlowBackend` to prove it, then make the call again.

The session is `auth.session`: `subscribe`, `getState()` (`status` is `loading`, `signed-in`, or `signed-out`), `getAccessToken()`, `fetch`, and `signOut()`. `storage: "memory"` ends the session with the page, and a `storageKey` each keeps two projects on one origin apart.
