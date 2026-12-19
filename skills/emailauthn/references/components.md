<!-- Generated from the EmailAuthn docs by frontend/scripts/docs/assets.mjs. Do not edit. -->

# EmailAuthn drop-in components

## Drop-in components

The drop-in components are EmailAuthn's sign-in UI for your own pages: a sign-in form, a user button, and an account profile. They are custom elements, so they work in any framework or none, and React components that wrap them. They offer exactly what the project's [sign-in policy](https://emailauthn.com/docs/sign-in/policy.md) has on, keep the session for you, and show your product's name, logo, and colors, never ours.

| Element                     | React           | What it is                                                                                                                                                                              |
| --------------------------- | --------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `<emailauthn-sign-in>`      | `<SignIn>`      | Every way the project lets people sign in: emailed codes and magic links, passwords, passkeys, social providers, and a second factor, with setting one up where the project requires it |
| `<emailauthn-user-button>`  | `<UserButton>`  | The signed-in user's avatar, with a menu that signs out                                                                                                                                 |
| `<emailauthn-user-profile>` | `<UserProfile>` | The signed-in user's account: addresses, password, passkeys, authenticator app and recovery codes, connected social accounts, and devices                                               |

### Before you start

The components call the [product API](https://emailauthn.com/docs/reference.md) with a [publishable key](https://emailauthn.com/docs/concepts/api-keys.md), which works only from the project's allowed origins. On the project's **API keys** page in the dashboard:

1. Create a publishable key, `ea_pk_…`. Never put a secret key in a page.
2. Under **Allowed origins**, add each origin a page runs on, such as `https://app.example.com` and `http://localhost:5173`. A call from any other origin fails with `ORIGIN_NOT_ALLOWED`.
3. Under **Redirect URIs**, add the URL of the page that renders the sign-in form, if the project sends magic links or has social providers. A magic link lands there, and a provider sends the user back there.

### Install and configure

```bash
npm install @micahparks/emailauthn-web
```

Importing the package registers the three elements. `configure` names the instance and the key every element uses; `baseUrl` is the instance's public URL plus `/api`.

```ts
import { configure } from "@micahparks/emailauthn-web";

const auth = configure({
  baseUrl: "https://auth.example.com/api",
  publishableKey: "ea_pk_...",
});
```

```html
<emailauthn-user-button></emailauthn-user-button>
<emailauthn-sign-in after-sign-in-url="/app"></emailauthn-sign-in>
```

With no bundler, load the package's `dist/emailauthn.min.js` as a module and give each element `base-url` and `publishable-key` attributes instead of calling `configure`.

#### React

```bash
npm install @micahparks/emailauthn-react @micahparks/emailauthn-web
```

```tsx
import { EmailauthnProvider, SignIn, SignedIn, SignedOut, UserButton } from "@micahparks/emailauthn-react";

export function App() {
  return (
    <EmailauthnProvider baseUrl="https://auth.example.com/api" publishableKey="ea_pk_...">
      <SignedIn>
        <UserButton showEmail />
      </SignedIn>
      <SignedOut>
        <SignIn afterSignInUrl="/app" />
      </SignedOut>
    </EmailauthnProvider>
  );
}
```

`<SignedIn>` and `<SignedOut>` render their children once the session is known; neither renders on a server or while the stored session is still being read. React 18 and 19 are supported, and every file is a client module (`"use client"`), so the components go straight into a Next.js server component's tree. A prop that is a function or an object (`exchange`, `client`, `onSignIn`) cannot cross from a server component: put the provider in a client component of your own.

Importing either package on a server touches no `window` or `document` and registers nothing; the elements upgrade in the browser.

### The sign-in form

`<emailauthn-sign-in>` reads the project's configuration and offers what it allows. The project decides the methods, what its emails carry, whether a CAPTCHA is required, the code's length, the password rules, and its name, colors, logos, icon, and links. Attributes change how this one element looks and where it sends people.

| Attribute                                   | React prop                                |                                                                                                                                            |
| ------------------------------------------- | ----------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------ |
| `after-sign-in-url`                         | `afterSignInUrl`                          | Where the page goes once signed in                                                                                                         |
| `redirect-uri`                              | `redirectUri`                             | Where a magic link lands and a social provider returns. For a link, the project's first redirect URI when unset; for a provider, this page |
| `layout`                                    | `layout`                                  | `card` (the default), `page` (fills the viewport with the card centered, its title an `h1`), or `bare` (no frame)                          |
| `heading-level`                             | `headingLevel`                            | `1` to `6`: the level of each step's heading, in place of the layout's                                                                     |
| `preset`                                    | `preset`                                  | `code`, `link`, or `code-and-link`: what the email carries, in place of the project's default                                              |
| `email`                                     | `email`                                   | An address to start with                                                                                                                   |
| `autofocus`                                 | `autoFocus`                               | Focus the first field when the element appears                                                                                             |
| `no-link-landing`                           | `noLinkLanding`                           | Leave a `token` or a provider's `flow_result` in the URL alone                                                                             |
| `product-name`, `logo`, `logo-dark`, `icon` | `productName`, `logo`, `logoDark`, `icon` | In place of the project's own                                                                                                              |
| `locale`                                    | `locale`                                  | A BCP 47 tag; otherwise the nearest `lang` attribute, then the browser's language                                                          |
| `color-scheme`                              | `colorScheme`                             | `light` or `dark`; otherwise the system's                                                                                                  |
| `base-url`, `publishable-key`               | `baseUrl`, `publishableKey`               | A client for this element alone                                                                                                            |

The form shows the project's logo above its steps. Where the form is at most 24em wide (384 px at the default font size), it shows the project's icon instead. A project with only one of the two shows that one at every width.

What it does with each method:

- **Email codes and links.** It sends the email, then asks for the code, or waits while the user opens the link. A link opened in another browser asks there for approval, and this page then asks the person to continue as that address before it signs them in. It shows the resend timer and the project's CAPTCHA.

- **Passwords.** With passwords on, the address step sends no email: the next step asks for the password and offers to email a code instead or to reset it. It asks for a new password after a reset, when the project requires a change, and when the password was found in a breach, and says which rule a refused password broke.

- **Passkeys.** Where the browser offers passkeys in autofill, the address field is the way in; elsewhere a button is. After a sign-in it shows the project's offer to add a passkey. A browser without WebAuthn shows none of it.

- **Social providers.** One button per provider the project enables. The element leaves for the provider and finishes the sign-in when the provider sends the user back to `redirect-uri`.

- **A second factor.** An authenticator app's code, a recovery code, or a passkey, with a switch between the ones the account has. Where the project requires a second factor, it sets one up: a QR code drawn in the page, the key to type, then recovery codes with Copy and Download. The page is signed in only once the user says the codes are saved.

The form never says whether an address has an account: it answers "If <ada@example.com> can sign in, a code is on its way" either way, and asks any address for its password where the project takes passwords.

#### Magic links and social returns

A magic link opens the page that renders `<emailauthn-sign-in>` with a `token` in its URL, and a social provider returns to it with a `flow_result`. The element takes either out of the address bar and finishes the sign-in. That page must be one of the project's redirect URIs, exactly as the browser sees it, and named in `redirect-uri` when it is not the first one. [Email codes and links](https://emailauthn.com/docs/sign-in/email.md) and [Social sign-in](https://emailauthn.com/docs/sign-in/social.md) cover both from the project's side.

### The user button

`<emailauthn-user-button>` shows nothing but its `signed-out` slot until someone is signed in, then the user's avatar and a menu that signs out.

| Attribute            | React prop        |                                                                                          |
| -------------------- | ----------------- | ---------------------------------------------------------------------------------------- |
| `show-email`         | `showEmail`       | Show the address beside the avatar                                                       |
| `placement`          | `placement`       | Where the menu opens: `bottom-end` (the default), `bottom-start`, `top-end`, `top-start` |
| `after-sign-out-url` | `afterSignOutUrl` | Where the page goes once signed out                                                      |

Elements in the `menu` slot become menu items above **Sign out**:

```html
<emailauthn-user-button show-email>
  <a slot="menu" href="/account">Account</a>
  <a slot="signed-out" href="/sign-in">Sign in</a>
</emailauthn-user-button>
```

### The profile

`<emailauthn-user-profile>` is the signed-in user's account page. Every change is a call with the user's own access token. A change the project guards with a recent sign-in, such as removing a passkey, opens a dialog that asks for the password, a code, or a passkey again (and the second factor, when the account has one), then makes the change. The project's reauthentication window decides how recent is recent enough.

| Attribute         | React prop      |                                                                                                                                                     |
| ----------------- | --------------- | --------------------------------------------------------------------------------------------------------------------------------------------------- |
| `sections`        | `sections`      | The sections to show, in order, separated by spaces (an array in React). The default is every one but `session`                                     |
| `redirect-uri`    | `redirectUri`   | Where a link in a verification email lands, and where a social provider returns when the user connects an account: a page that renders this element |
| `no-link-landing` | `noLinkLanding` | Leave a `token` in the URL alone                                                                                                                    |
| `layout`          | `layout`        | `card`, `page`, or `bare`                                                                                                                           |

A link from a verification email opens the page that renders the element with a `token` in its URL. The element takes the token out of the address bar and finishes what the link is for over the account, once someone is signed in. On a page that renders `<emailauthn-sign-in>` too, the sign-in form takes the link, unless it has `no-link-landing`.

| Section    |                                                                                                                                                                                                             |
| ---------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `email`    | The address: change it, with a code emailed to the new one. Where the project allows [several](https://emailauthn.com/docs/concepts/users.md#one-address-or-several): add one, make one primary, remove one |
| `password` | Set, change, or remove the password. Shown when the project takes passwords                                                                                                                                 |
| `passkeys` | Add, rename, or remove passkeys. Shown when the project has passkeys on                                                                                                                                     |
| `two-step` | The authenticator app (set up, remove) and recovery codes (get new ones). Shown when the project offers them                                                                                                |
| `social`   | Connect and disconnect each provider the project enables                                                                                                                                                    |
| `sessions` | Every device signed in: sign one out, or every other one                                                                                                                                                    |
| `session`  | This device alone, with its sign-out, for a profile that lists no others                                                                                                                                    |

A section the project has no use for is not shown, whatever `sections` says.

### Events

| Event                 | From             | `detail`                                                                                                                                                                                                |
| --------------------- | ---------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `emailauthn-sign-in`  | sign-in          | `{ user, userCreated }`: a sign-in finished in this tab, or another tab signed in                                                                                                                       |
| `emailauthn-step`     | sign-in          | `{ step }`: the step the form shows, such as `email`, `code`, `password`, `second-factor`, `enroll`, or `done`                                                                                          |
| `emailauthn-error`    | sign-in, profile | `{ reason, code, message, detail }`: a failure the element showed. `reason` is the API's [error reason](https://emailauthn.com/docs/reference/errors.md); `detail` is for your logs, never for the user |
| `emailauthn-sign-out` | user button      | Fired once the session is revoked                                                                                                                                                                       |
| `emailauthn-change`   | profile          | `{ section }`: the user changed something in that section                                                                                                                                               |

Events bubble and cross shadow roots, so one listener on `document` hears them all. In React they are props: `onSignIn`, `onError`, and `onStep` on `<SignIn>`; `onSignOut` on `<UserButton>`; `onChange` and `onError` on `<UserProfile>`.

```ts
import type { Completion } from "@micahparks/emailauthn-web";

document.addEventListener("emailauthn-sign-in", (event) => {
  const { user, userCreated } = (event as CustomEvent<Completion>).detail;
  if (userCreated) {
    console.log("welcome", user.email);
  }
});
```

### Slots

| Slot         | On                   |                                                                                               |
| ------------ | -------------------- | --------------------------------------------------------------------------------------------- |
| `logo`       | sign-in              | In place of the project's logo and icon                                                       |
| `footer`     | sign-in              | In place of the project's terms, privacy, and support links                                   |
| `captcha`    | sign-in, profile     | An element of yours for the CAPTCHA widget to render into; the element adds its own otherwise |
| `menu`       | user button          | Items above **Sign out**                                                                      |
| `signed-out` | user button, profile | What shows while nobody is signed in                                                          |

In React, pass slotted elements as children with their `slot` attribute.

### The session

Every element and every part of your code that uses the same `baseUrl` and `publishableKey` shares one client and one session.

- The access token lives in memory only. The refresh token is kept in `localStorage` by default, and the client refreshes before the access token expires, on wake, and when a call is refused.
- Refresh tokens rotate, and presenting a spent one revokes the session, so the tabs of one origin take turns: one refreshes, and the others use what it got.
- Signing out in one tab signs out every tab and revokes the session.

Send the user's access token to your own API with `auth.session.fetch`, which adds `Authorization: Bearer <access token>`, refreshes once on a 401, and tries again. In React, `useSession()` returns the same `fetch`, `getAccessToken`, `signOut`, `status`, and `user`, and `useUser()` returns the user or `null`.

```tsx
import { useSession } from "@micahparks/emailauthn-react";

export function Orders() {
  const { fetch } = useSession();
  return <button onClick={() => fetch("/api/orders")}>Load orders</button>;
}
```

Your backend verifies the token: see [Verify tokens in your backend](https://emailauthn.com/docs/integrate/verify-tokens.md). To keep the refresh token out of the browser, or to use the components with endpoints of your own, see [Components with your backend](https://emailauthn.com/docs/integrate/custom-backend.md). To make the components look like your product, see [Theming and languages](https://emailauthn.com/docs/integrate/theming.md).

### Errors you may see

| Reason                     | What to do                                                                                                                                                                                                                    |
| -------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `ORIGIN_NOT_ALLOWED`       | Add the page's origin to the project's allowed origins                                                                                                                                                                        |
| `API_KEY_INVALID`          | The publishable key is wrong, revoked, or expired                                                                                                                                                                             |
| `REDIRECT_URI_NOT_ALLOWED` | Add the page to the project's redirect URIs exactly as the browser sees it, or set `redirect-uri` to one that is there                                                                                                        |
| `CAPTCHA_REQUIRED`         | The project requires a CAPTCHA and none was solved. The element loads the provider's script (from `challenges.cloudflare.com`, `js.hcaptcha.com`, or `www.google.com`) into the page; a Content Security Policy must allow it |

The element shows the user its own words for each reason and fires `emailauthn-error` with the details.

## Theming and languages

The [drop-in components](https://emailauthn.com/docs/integrate/components.md) start from the project's own branding: its product name, logos, brand colors, and terms, privacy, and support links, set on the dashboard's **Email design** page and shared with the emails. On top of that, a page can restyle them with CSS custom properties and parts, choose light or dark, and change their language and words.

The components render in a shadow root, so your page's CSS does not reach inside them by accident. They inherit your page's font and follow the system's color scheme.

### Custom properties

Set them on an element or on any ancestor:

```css
emailauthn-sign-in,
emailauthn-user-button,
emailauthn-user-profile {
  --ea-color-brand: #4f46e5;
  --ea-color-on-brand: #ffffff;
  --ea-radius: 0.75rem;
}
```

| Property                                                                                             |                                                                                                |
| ---------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------- |
| `--ea-color-brand`, `--ea-color-on-brand`                                                            | The primary button and the avatar, and the text on them; the project's brand colors when unset |
| `--ea-color-surface`, `--ea-color-page`                                                              | The card, and the page behind it in the `page` layout                                          |
| `--ea-color-text`, `--ea-color-text-quiet`, `--ea-color-border`                                      | Text, secondary text, and borders                                                              |
| `--ea-color-input`, `--ea-color-input-border`, `--ea-color-focus`                                    | Fields and the focus ring                                                                      |
| `--ea-color-danger`, `--ea-color-danger-surface`, `--ea-color-success`, `--ea-color-success-surface` | Errors and confirmations                                                                       |
| `--ea-font-family`, `--ea-font-size`                                                                 | Every size inside is in `em`, so one font size scales the whole element                        |
| `--ea-radius`, `--ea-border-width`, `--ea-shadow`                                                    | Corners, borders, and the card's shadow                                                        |
| `--ea-width`, `--ea-padding`                                                                         | The card: 25em wide at most, with 2em of padding                                               |
| `--ea-z-index`                                                                                       | The user button's menu                                                                         |

### Light and dark

The components follow `prefers-color-scheme` unless `color-scheme="light"` or `color-scheme="dark"` fixes one. A color you set applies in both schemes; give each scheme its own:

```css
emailauthn-sign-in {
  --ea-color-surface: #ffffff;
}

@media (prefers-color-scheme: dark) {
  emailauthn-sign-in {
    --ea-color-surface: #18181b;
  }
}

emailauthn-sign-in[color-scheme="dark"] {
  --ea-color-surface: #18181b;
}
```

The sign-in form shows the project's dark logo in the dark scheme when the project has one. The `logo-dark` attribute replaces it.

### Parts

For anything the custom properties do not cover, style a part with `::part()`:

```css
emailauthn-sign-in::part(title) {
  font-family: "Your Display Font", serif;
  letter-spacing: -0.01em;
}

emailauthn-sign-in::part(button-primary) {
  text-transform: uppercase;
}
```

| Element                                 | Parts                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| --------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Sign-in form, and the profile's dialogs | `frame`, `card`, `brand`, `logo`, `brand-icon` (the project's icon, in place of the logo in a narrow form), `step`, `title`, `text`, `form`, `field`, `label`, `input`, `hint`, `reveal` (the password's show and hide), `code`, `code-slot`, `code-input`, `button`, `button-primary`, `button-outline`, `button-link`, `actions`, `ways` (the other ways to sign in), `divider`, `mark` (a provider's icon), `qr`, `key`, `codes`, `facts`, `captcha`, `footer`, `links`, `link`, `icon`, `working`, `error`, `notice` |
| User button                             | `trigger`, `avatar`, `email`, `menu`, `menu-header`, `menu-item`, `sign-out`                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| Profile                                 | `section`, `section-<id>` (`section-email`, `section-password`, and so on), `section-title`, `list`, `entry`, `badge`, `dialog`, `dialog-card`                                                                                                                                                                                                                                                                                                                                                                           |

A social provider's button carries the provider's brand icon in the button's text color, and a generic OpenID Connect provider's carries a sign-in arrow. Style `mark` to change their color or size, or to hide them. Every other icon is an `icon` part. All of them are from [Font Awesome Free](https://fontawesome.com/license/free).

### Layout

`layout` sets the frame: `card` (the default) draws a card, `page` fills the viewport with the card centered and its title as an `h1`, and `bare` draws no frame for a page that has its own. `heading-level` sets each step's heading level when the element is the main content of a page with a frame of its own.

### Name, logo, and links

The product name, logos, icon, and footer links come from the project's branding, the same as in its emails, so set them once on the **Email design** page ([Email design](https://emailauthn.com/docs/manage/email-design.md)). One element can override them: `product-name`, `logo`, `logo-dark`, and `icon` attributes, a `logo` slot for your own markup, and a `footer` slot in place of the terms, privacy, and support links.

A sign-in form at most 24em wide shows the icon in place of the logo. A project with only one of the two shows that one at every width.

Nothing the components show names EmailAuthn: not their text, titles, accessible names, or default footer.

### Languages

The components speak German, English, Spanish, French, Italian, Japanese, Dutch, and Brazilian Portuguese, the languages the instance writes its emails in. Each element uses its `locale` attribute, otherwise the nearest `lang` attribute, otherwise the browser's language, and asks for the email in the language it speaks.

### Your own words

Replace any string through the `strings` property, by key. `locales.en`, exported from `@micahparks/emailauthn-web`, lists every key.

```ts
const signIn = document.querySelector("emailauthn-sign-in")!;
signIn.strings = { titleProduct: "Welcome back to {product}" };
```

In React, pass `strings` as a prop:

```tsx
<SignIn strings={{ titleProduct: "Welcome back to {product}" }} />
```

A replacement keeps the original's placeholders, such as `{email}`. Keep the conditional wording of anything shown after the address step: the form must never say whether an address has an account.

## Components with your backend

The [drop-in components](https://emailauthn.com/docs/integrate/components.md) talk to your EmailAuthn instance from the browser and keep the session there. This page covers the three ways they meet your own backend: sending the user's access token to your API, keeping the refresh token in your backend's cookie instead of the browser, and running the sign-in form on endpoints of your own.

### Call your API with the access token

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

Your backend checks the token on every request: [Verify tokens in your backend](https://emailauthn.com/docs/integrate/verify-tokens.md).

### Keep the refresh token in your backend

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

This Go server implements the three endpoints with the [Go SDK](https://emailauthn.com/docs/sdks.md). It reads the secret key, the instance's base URL, and the project's token issuer from the environment:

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

### Run the sign-in form on your own endpoints

`<emailauthn-sign-in>` normally runs its flow against the product API with the publishable key. Set its `backend` property and it calls your object instead, so your server can run the flow with a secret key, add checks of its own, or keep the flow's token in its own cookie. The element signs nobody in on a custom backend and follows no session: it fires `emailauthn-sign-in` when your backend says the flow finished, and the page goes where `after-sign-in-url` or your listener sends it.

The object has these methods. Each mirrors a product API call your server makes; [Sign in with the product API](https://emailauthn.com/docs/integrate/product-api.md) covers the server's side.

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

### Build your own UI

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
