# @micahparks/emailauthn-web

Drop-in sign-in UI for an [EmailAuthn](https://emailauthn.com) project, as three custom elements with a headless core under them. It works in any framework or none, has no runtime dependencies, and shows your product's name, never ours.

- `<emailauthn-sign-in>`: every way your project lets people sign in. Emailed codes and magic links (with approval from another device, resend, and your project's CAPTCHA), passwords (reset, a required change, a breached one), passkeys (from the address field's autofill, a button, as a second step, and the offer to add one), social providers, an authenticator app and recovery codes as the second step, and setting one up where the project requires it.
- `<emailauthn-user-button>`: the signed-in user's avatar, with a menu that signs out.
- `<emailauthn-user-profile>`: the signed-in user's account: addresses, password, passkeys, authenticator app and recovery codes, connected social accounts, and devices.
- The session: the access token in memory, the refresh token in `localStorage` or with your backend, rotated before it expires and kept in step across tabs.

For React, use [`@micahparks/emailauthn-react`](https://www.npmjs.com/package/@micahparks/emailauthn-react).

## Quickstart

1. Install it.

   ```sh
   npm install @micahparks/emailauthn-web
   ```

2. Tell it where your instance is. `baseUrl` is the instance's public URL plus `/api`; the key is a publishable key (`ea_pk_…`), never a secret key.

   ```ts
   import { configure } from "@micahparks/emailauthn-web";

   const auth = configure({
     baseUrl: "https://auth.example.com/api",
     publishableKey: "ea_pk_…",
   });
   ```

3. Place the elements, and send the access token to your backend.

   ```html
   <emailauthn-user-button></emailauthn-user-button> <emailauthn-sign-in after-sign-in-url="/app"></emailauthn-sign-in>
   ```

   ```ts
   const response = await auth.session.fetch("/api/me"); // Authorization: Bearer <access token>
   ```

Your backend verifies the access token as the SDKs show (`emailauthn.NewTokenVerifier` in Go, `createTokenVerifier` in TypeScript). With no bundler, load `dist/emailauthn.min.js` as a module and set `base-url` and `publishable-key` on each element instead of calling `configure()`.

A magic link lands on the page that renders `<emailauthn-sign-in>`, and a social provider sends people back to it: add that page's URL to the project's redirect URIs and name it in `redirect-uri`. The element takes the `token` or `flow_result` out of the address bar and finishes the sign-in.

## `<emailauthn-sign-in>`

The project decides which methods the element offers, what its emails carry, whether a CAPTCHA is required, and its name, colors, logos, icon, and links (`GetProjectConfig`). Attributes change how this one element looks and where it sends people.

| Attribute                                   |                                                                                                                                                       |
| ------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------- |
| `base-url`, `publishable-key`               | A client for this element alone, in place of `configure()`'s                                                                                          |
| `layout`                                    | `card` (the default), `page` (fills the viewport, the card centered, its title an `h1`), or `bare` (no frame)                                         |
| `heading-level`                             | `1` to `6`: the level of each step's heading, in place of the layout's; `1` where the element is the main content of a page with a frame of its own   |
| `preset`                                    | `code`, `link`, or `code-and-link`: what the email carries, in place of the project's preset                                                          |
| `redirect-uri`                              | Where a magic link lands and a social provider returns; for a link, the project's first redirect URI when unset; for a provider, this page when unset |
| `after-sign-in-url`                         | Where the page goes once signed in                                                                                                                    |
| `email`                                     | An address to start with                                                                                                                              |
| `autofocus`                                 | Focus the first field when the element appears                                                                                                        |
| `no-link-landing`                           | Leave a `token` or a provider's `flow_result` in the URL alone                                                                                        |
| `product-name`, `logo`, `logo-dark`, `icon` | In place of the project's own                                                                                                                         |
| `locale`                                    | A BCP 47 tag; otherwise the nearest `lang` attribute, then the browser's language                                                                     |
| `color-scheme`                              | `light` or `dark`; otherwise the system's                                                                                                             |

The element shows the project's logo above its steps. In its compact view, where the element is at most 24em wide (384 px at the default font size), it shows the project's icon instead: a square mark, 3em on a side. With an icon and no logo it shows the icon at every width, and with a logo and no icon the logo.

| Property  |                                                                   |
| --------- | ----------------------------------------------------------------- |
| `client`  | The client to act for, from `createEmailauthn()`                  |
| `strings` | Strings that replace the locale's own, by key                     |
| `backend` | A `FlowBackend` that runs the flow in place of the client (below) |
| `flow`    | The flow in progress, read-only                                   |

| Event                | `detail`                                                                                                                                                                                                  |
| -------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `emailauthn-sign-in` | `{ user, userCreated }`: a sign-in finished in this tab, or another tab signed in                                                                                                                         |
| `emailauthn-error`   | `{ reason, code, message, detail }`: a failure the element showed. `reason` is the API's error reason; `detail` is for your logs, never for the user                                                      |
| `emailauthn-step`    | `{ step }`: `email`, `code`, `link`, `landing`, `approval`, `decided`, `password`, `choose`, `new-password`, `confirm-email`, `second-factor`, `enroll`, `recovery-codes`, `social`, `stopped`, or `done` |

Events bubble and cross shadow roots.

| Slot      |                                                                                               |
| --------- | --------------------------------------------------------------------------------------------- |
| `logo`    | In place of the project's logo and icon                                                       |
| `footer`  | In place of the project's terms, privacy, and support links                                   |
| `captcha` | An element of yours for the CAPTCHA widget to render into; the element adds its own otherwise |

A publishable caller learns nothing about whether an address has an account: the element says "If ada@example.com can sign in, a code is on its way" either way, and asks any address for its password where the project takes passwords.

What the element does with each method:

- **Password.** With passwords on, the address step sends no email: the next step asks for the password and offers "Email me a code instead" and "Forgot your password?". A new password is asked for after a reset, when the project requires a change, and when the password was found in a breach; refusals say which rule the password broke.
- **Passkeys.** Where the browser offers passkeys in autofill, the address field is the way in (`autocomplete="username webauthn"`); elsewhere a "Sign in with a passkey" button is. After a sign-in the element shows the project's offer to add one, with "Not now". A browser without WebAuthn shows none of it.
- **Social providers.** One button per provider your project enables, with its brand's icon, or a sign-in arrow for a generic OpenID Connect provider. The element leaves for the provider and finishes when the provider sends the user back to `redirect-uri`.
- **A second step.** An authenticator app's code, a recovery code, or a passkey, with a switch between the ones the account has. Where the project requires a second step the element sets one up: a QR code drawn in the page (no request leaves it), the key to type, then recovery codes with Copy and Download. The page is signed in only once the user says the codes are saved; a page reloaded before that signs in again.

## `<emailauthn-user-button>`

Shows nothing but its `signed-out` slot until someone is signed in.

| Attribute                                               |                                                                                          |
| ------------------------------------------------------- | ---------------------------------------------------------------------------------------- |
| `show-email`                                            | The address beside the avatar                                                            |
| `placement`                                             | Where the menu opens: `bottom-end` (the default), `bottom-start`, `top-end`, `top-start` |
| `after-sign-out-url`                                    | Where the page goes once signed out                                                      |
| `base-url`, `publishable-key`, `locale`, `color-scheme` | As above                                                                                 |

Elements in its `menu` slot become menu items above "Sign out". It fires `emailauthn-sign-out` once the session is revoked.

```html
<emailauthn-user-button show-email>
  <a slot="menu" href="/account">Account</a>
  <a slot="signed-out" href="/sign-in">Sign in</a>
</emailauthn-user-button>
```

## `<emailauthn-user-profile>`

Shows nothing but its `signed-out` slot until someone is signed in. Every change is a call with the user's access token; one the project guards with a recent sign-in opens a dialog that asks for the password, a code, or a passkey again (and the second step, when the account has one), then makes the change.

A link from a verification email opens the page that renders the element with a `token` in its URL. The element takes the token out of the address bar and finishes what the link is for over the account, once someone is signed in. On a page that renders `<emailauthn-sign-in>` too, the sign-in form takes the link, unless it has `no-link-landing`.

| Attribute                                               |                                                                                                            |
| ------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------- |
| `sections`                                              | Which sections to show, in order, separated by spaces (below). The default is every one but `session`      |
| `redirect-uri`                                          | Where a link in a verification email lands and a social provider returns: a page that renders this element |
| `no-link-landing`                                       | Leave a `token` in the URL alone                                                                           |
| `layout`                                                | `card`, `page`, or `bare`                                                                                  |
| `base-url`, `publishable-key`, `locale`, `color-scheme` | As above                                                                                                   |

| Section    |                                                                                                                         |
| ---------- | ----------------------------------------------------------------------------------------------------------------------- |
| `email`    | The address: change it, with a code emailed to the new one; where the project allows several, add, make primary, remove |
| `password` | Set, change, remove. Shown when the project takes passwords                                                             |
| `passkeys` | Add, rename, remove. Shown when the project has passkeys on                                                             |
| `two-step` | The authenticator app (set up, remove) and recovery codes (get new ones). Shown when the project has it                 |
| `social`   | Connect and disconnect each provider the project enables                                                                |
| `sessions` | Every device signed in: sign one out, or every other one                                                                |
| `session`  | This device alone, with its sign-out, for a profile that lists no others                                                |

| Event               | `detail`                                                                   |
| ------------------- | -------------------------------------------------------------------------- |
| `emailauthn-change` | `{ section }`: the user changed something in that section                  |
| `emailauthn-error`  | `{ reason, code, message, detail }`: a change the element said was refused |

It takes the `captcha` slot as the sign-in element does: adding an address emails a code, which a project with a CAPTCHA guards. With a backend exchange that keeps the access token off the page, the profile shows the address and this device's sign-out and nothing else: it has no token to make the other calls with.

## Theming

The elements inherit your page's font and follow the system's color scheme. Set custom properties on an element, or on any ancestor:

```css
emailauthn-sign-in {
  --ea-color-brand: #4f46e5;
  --ea-color-on-brand: #fff;
  --ea-radius: 0.75rem;
}
```

| Property                                                                                             |                                                                          |
| ---------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------ |
| `--ea-color-brand`, `--ea-color-on-brand`                                                            | The primary button and the avatar; the project's brand colors when unset |
| `--ea-color-surface`, `--ea-color-page`                                                              | The card, and the page behind it in the `page` layout                    |
| `--ea-color-text`, `--ea-color-text-quiet`, `--ea-color-border`                                      |                                                                          |
| `--ea-color-input`, `--ea-color-input-border`, `--ea-color-focus`                                    |                                                                          |
| `--ea-color-danger`, `--ea-color-danger-surface`, `--ea-color-success`, `--ea-color-success-surface` | Errors and confirmations                                                 |
| `--ea-font-family`, `--ea-font-size`                                                                 | Every size inside is in `em`, so one value scales the element            |
| `--ea-radius`, `--ea-border-width`, `--ea-shadow`                                                    |                                                                          |
| `--ea-width`, `--ea-padding`                                                                         | The card: 25em wide at most, 2em of padding                              |
| `--ea-z-index`                                                                                       | The user button's menu                                                   |

A color set this way applies in both schemes; give each scheme its own inside `@media (prefers-color-scheme: dark)` or under `[color-scheme="dark"]`.

For anything else, style a part: `frame`, `card`, `brand`, `logo`, `brand-icon` (the project's icon), `step`, `title`, `text`, `form`, `field`, `label`, `input`, `hint`, `reveal` (the password's show and hide), `code`, `code-slot`, `code-input`, `button` (with `button-primary`, `button-outline`, `button-link`), `actions`, `ways` (the other ways to sign in), `divider`, `mark` (a provider's icon), `qr`, `key`, `codes`, `facts`, `captcha`, `footer`, `links`, `link`, `icon`, `working`, `error`, `notice`; on the user button `trigger`, `avatar`, `email`, `menu`, `menu-header`, `menu-item`, `sign-out`; on the profile `section`, `section-<id>` (`section-email`, `section-password`, …), `section-title`, `list`, `entry`, `badge`, `dialog`, `dialog-card`.

```css
emailauthn-sign-in::part(title) {
  font-family: "Your Display Font", serif;
}
```

## Languages

German, English, Spanish, French, Italian, Japanese, Dutch, and Brazilian Portuguese: the languages the instance writes its emails in. The element asks for the email in the language it speaks. Replace any string through the `strings` property; `locales.en` lists every key.

```ts
document.querySelector("emailauthn-sign-in").strings = { titleProduct: "Welcome back to {product}" };
```

## The session

```ts
import { createEmailauthn } from "@micahparks/emailauthn-web/core";

const auth = createEmailauthn({ baseUrl: "https://auth.example.com/api", publishableKey: "ea_pk_…" });

auth.session.subscribe(() => render(auth.session.getState())); // status: "loading" | "signed-in" | "signed-out"
const token = await auth.session.getAccessToken(); // refreshed first when it is about to expire
await auth.session.signOut(); // every tab, and RevokeSession
```

`@micahparks/emailauthn-web/core` is the same client without the elements, for a UI of your own. Two calls with the same `baseUrl` and `publishableKey` answer one client, so every element and every part of your code shares one session.

- The access token lives in memory only. `session.fetch` sends it and, on a 401, refreshes once and tries again.
- Refresh tokens rotate, and presenting a spent one revokes the session, so tabs take turns: one tab refreshes while the others wait, then use what it got.
- `storage: "memory"` ends the session with the page. `storage` also takes a `TokenStorage` of your own (`get`, `set`, `remove`, and `shared`: whether every tab reads the same value).
- Two projects on one origin need a `storageKey` each.

### Keeping the refresh token out of the browser

Give the client an `exchange`, and new sessions go to your backend, which keeps the refresh token in an `HttpOnly` cookie:

```ts
import { backendExchange, configure } from "@micahparks/emailauthn-web";

configure({ baseUrl, publishableKey, exchange: backendExchange("/session") });
```

`backendExchange("/session")` makes three POSTs with the page's cookies: `/session` with `{ accessToken, accessTokenExpireTime, refreshToken }` after a sign-in, `/session/refresh` for the current session (answer 401 when there is none), and `/session/sign-out`. Each may answer `{ accessToken, accessTokenExpireTime, user }`, or nothing when your backend keeps the whole session in its cookie.

## A UI of your own

The flow is a state machine you can drive without the elements:

```ts
import { codeStep, createSignInFlow, emailStep } from "@micahparks/emailauthn-web/core";

const flow = createSignInFlow({ backend: auth.flowBackend, config: await auth.config(), options: { locale: "en" } });
flow.subscribe(() => render(flow.getState())); // { step, data, busy, error }
await flow.send(emailStep, "submit", { email });
await flow.send(codeStep, "submit", { code });
```

Every step is exported with its actions (`passwordStep`, `secondFactorStep`, `enrollStep`, …), and so are the pieces the elements stand on: `browserPasskeys()` (WebAuthn with the API's JSON in and out), `qrCode(text)` (the modules of a QR code), and `createAccount(client)` (what the profile calls: `user()`, `setPassword()`, `addPasskey()`, `confirmTotp()`, `sessions()`, …). A call the project guards fails with `REAUTHENTICATION_REQUIRED`; `stepUpFor(error)` reads what it asks, a `FLOW_INTENT_REAUTHENTICATE` flow on `client.userFlowBackend` proves it, and the call is made again.

`<emailauthn-sign-in>` itself takes a `backend`: an object with `config`, `create`, `advance`, `get`, `confirm`, and `verifyLink` that answers in place of the product API, `current` when it has social providers, and `resume` when its flow outlives the page. A page that signs users in for someone else, as an OIDC provider's page does, runs the same element on its own endpoints.

- `create` and `advance` answer a `FlowUpdate`: `flow` (use `flowView` on the API's `Flow`), `completion` once the flow finished here, and `extras` (`totpEnrollment`, `recoveryCodes`, `authorizationUri`) as the answer carried them.
- An answer that finishes the flow and carries recovery codes has no `completion`: the element shows the codes, then calls `get(flow)`, which answers the completion.
- `current()` answers the name of the flow the browser left for a social provider, so the element can finish it on the way back; without it the return is not picked up.
- `resume()` answers a flow already under way, and the element opens on its step in place of the address: what a page whose flow lives on its server needs after a reload. Answer `null` while the flow still waits for an address.

## Server rendering

Importing the package on a server touches no `window` or `document` and registers nothing; the elements upgrade in the browser.

## Development

```sh
npm install
npm test             # typecheck is `npm run typecheck`; this is the unit suite, with the bundle budgets
npm run playground   # http://localhost:5196, every state reachable by query parameter
npm run test:e2e     # Playwright against the playground, the API answered by a fake instance
```

## License

Apache-2.0, copyright Hypoxia, LLC. See [LICENSE](LICENSE), and [NOTICE](NOTICE) for the icons.
