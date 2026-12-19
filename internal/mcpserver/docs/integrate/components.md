# Drop-in components

The drop-in components are EmailAuthn's sign-in UI for your own pages: a sign-in form, a user button, and an account profile. They are custom elements, so they work in any framework or none, and React components that wrap them. They offer exactly what the project's [sign-in policy](emailauthn://docs/sign-in/policy.md) has on, keep the session for you, and show your product's name, logo, and colors, never ours.

| Element                     | React           | What it is                                                                                                                                                                              |
| --------------------------- | --------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `<emailauthn-sign-in>`      | `<SignIn>`      | Every way the project lets people sign in: emailed codes and magic links, passwords, passkeys, social providers, and a second factor, with setting one up where the project requires it |
| `<emailauthn-user-button>`  | `<UserButton>`  | The signed-in user's avatar, with a menu that signs out                                                                                                                                 |
| `<emailauthn-user-profile>` | `<UserProfile>` | The signed-in user's account: addresses, password, passkeys, authenticator app and recovery codes, connected social accounts, and devices                                               |

## Before you start

The components call the [product API](emailauthn://docs/reference.md) with a [publishable key](emailauthn://docs/concepts/api-keys.md), which works only from the project's allowed origins. On the project's **API keys** page in the dashboard:

1. Create a publishable key, `ea_pk_…`. Never put a secret key in a page.
2. Under **Allowed origins**, add each origin a page runs on, such as `https://app.example.com` and `http://localhost:5173`. A call from any other origin fails with `ORIGIN_NOT_ALLOWED`.
3. Under **Redirect URIs**, add the URL of the page that renders the sign-in form, if the project sends magic links or has social providers. A magic link lands there, and a provider sends the user back there.

## Install and configure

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

### React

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

## The sign-in form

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

### Magic links and social returns

A magic link opens the page that renders `<emailauthn-sign-in>` with a `token` in its URL, and a social provider returns to it with a `flow_result`. The element takes either out of the address bar and finishes the sign-in. That page must be one of the project's redirect URIs, exactly as the browser sees it, and named in `redirect-uri` when it is not the first one. [Email codes and links](emailauthn://docs/sign-in/email.md) and [Social sign-in](emailauthn://docs/sign-in/social.md) cover both from the project's side.

## The user button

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

## The profile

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
| `email`    | The address: change it, with a code emailed to the new one. Where the project allows [several](emailauthn://docs/concepts/users.md#one-address-or-several): add one, make one primary, remove one |
| `password` | Set, change, or remove the password. Shown when the project takes passwords                                                                                                                                 |
| `passkeys` | Add, rename, or remove passkeys. Shown when the project has passkeys on                                                                                                                                     |
| `two-step` | The authenticator app (set up, remove) and recovery codes (get new ones). Shown when the project offers them                                                                                                |
| `social`   | Connect and disconnect each provider the project enables                                                                                                                                                    |
| `sessions` | Every device signed in: sign one out, or every other one                                                                                                                                                    |
| `session`  | This device alone, with its sign-out, for a profile that lists no others                                                                                                                                    |

A section the project has no use for is not shown, whatever `sections` says.

## Events

| Event                 | From             | `detail`                                                                                                                                                                                                |
| --------------------- | ---------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `emailauthn-sign-in`  | sign-in          | `{ user, userCreated }`: a sign-in finished in this tab, or another tab signed in                                                                                                                       |
| `emailauthn-step`     | sign-in          | `{ step }`: the step the form shows, such as `email`, `code`, `password`, `second-factor`, `enroll`, or `done`                                                                                          |
| `emailauthn-error`    | sign-in, profile | `{ reason, code, message, detail }`: a failure the element showed. `reason` is the API's [error reason](emailauthn://docs/reference/errors.md); `detail` is for your logs, never for the user |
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

## Slots

| Slot         | On                   |                                                                                               |
| ------------ | -------------------- | --------------------------------------------------------------------------------------------- |
| `logo`       | sign-in              | In place of the project's logo and icon                                                       |
| `footer`     | sign-in              | In place of the project's terms, privacy, and support links                                   |
| `captcha`    | sign-in, profile     | An element of yours for the CAPTCHA widget to render into; the element adds its own otherwise |
| `menu`       | user button          | Items above **Sign out**                                                                      |
| `signed-out` | user button, profile | What shows while nobody is signed in                                                          |

In React, pass slotted elements as children with their `slot` attribute.

## The session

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

Your backend verifies the token: see [Verify tokens in your backend](emailauthn://docs/integrate/verify-tokens.md). To keep the refresh token out of the browser, or to use the components with endpoints of your own, see [Components with your backend](emailauthn://docs/integrate/custom-backend.md). To make the components look like your product, see [Theming and languages](emailauthn://docs/integrate/theming.md).

## Errors you may see

| Reason                     | What to do                                                                                                                                                                                                                    |
| -------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `ORIGIN_NOT_ALLOWED`       | Add the page's origin to the project's allowed origins                                                                                                                                                                        |
| `API_KEY_INVALID`          | The publishable key is wrong, revoked, or expired                                                                                                                                                                             |
| `REDIRECT_URI_NOT_ALLOWED` | Add the page to the project's redirect URIs exactly as the browser sees it, or set `redirect-uri` to one that is there                                                                                                        |
| `CAPTCHA_REQUIRED`         | The project requires a CAPTCHA and none was solved. The element loads the provider's script (from `challenges.cloudflare.com`, `js.hcaptcha.com`, or `www.google.com`) into the page; a Content Security Policy must allow it |

The element shows the user its own words for each reason and fires `emailauthn-error` with the details.
