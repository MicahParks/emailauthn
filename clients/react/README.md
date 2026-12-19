# @micahparks/emailauthn-react

React components and hooks for the drop-in sign-in UI of an [EmailAuthn](https://emailauthn.com) project. They wrap the custom elements of [`@micahparks/emailauthn-web`](https://www.npmjs.com/package/@micahparks/emailauthn-web) and share its session. React 18 and 19; safe to render on a server.

## Quickstart

1. Install it with the elements it wraps.

   ```sh
   npm install @micahparks/emailauthn-react @micahparks/emailauthn-web
   ```

2. Wrap your app in the provider. `baseUrl` is your instance's public URL plus `/api`; the key is a publishable key (`ea_pk_…`), never a secret key.

   ```tsx
   import { EmailauthnProvider } from "@micahparks/emailauthn-react";

   export function Providers({ children }: { children: React.ReactNode }) {
     return (
       <EmailauthnProvider baseUrl="https://auth.example.com/api" publishableKey="ea_pk_…">
         {children}
       </EmailauthnProvider>
     );
   }
   ```

3. Render the components, and send the access token to your backend.

   ```tsx
   import { SignIn, SignedIn, SignedOut, UserButton, useSession } from "@micahparks/emailauthn-react";

   export function Header() {
     return (
       <>
         <SignedIn>
           <UserButton showEmail />
         </SignedIn>
         <SignedOut>
           <SignIn afterSignInUrl="/app" />
         </SignedOut>
       </>
     );
   }

   export function useMe() {
     const { fetch } = useSession();
     return () => fetch("/api/me"); // Authorization: Bearer <access token>
   }
   ```

Every file of the package is a client module (`"use client"`), so in the Next.js App Router the components go straight into a server component's tree. A prop that is a function or an object made by this package (`exchange`, `client`, `onSignIn`) cannot cross from a server component: put the provider in a client component of your own, as above.

## Components

|                             |                                                                                                                                                                                                                                                    |
| --------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `<EmailauthnProvider>`      | `baseUrl` and `publishableKey`, with the other options of `createEmailauthn` (`storage`, `exchange`, `storageKey`, `config`, `fetch`); or `client`, one you made yourself                                                                          |
| `<SignIn>`                  | `<emailauthn-sign-in>`. `layout`, `headingLevel`, `preset`, `redirectUri`, `afterSignInUrl`, `email`, `autoFocus`, `noLinkLanding`, `productName`, `logo`, `logoDark`, `icon`, `backend`; `onSignIn(completion)`, `onError(error)`, `onStep(step)` |
| `<UserButton>`              | `<emailauthn-user-button>`. `showEmail`, `placement`, `afterSignOutUrl`; `onSignOut()`                                                                                                                                                             |
| `<UserProfile>`             | `<emailauthn-user-profile>`. `sections` (an array of `"email"`, `"password"`, `"passkeys"`, `"two-step"`, `"social"`, `"sessions"`, `"session"`), `redirectUri`, `noLinkLanding`, `layout`; `onChange(section)`, `onError(error)`                  |
| `<SignedIn>`, `<SignedOut>` | Their children while a user is signed in, or once it is known that none is. Neither renders on a server or while the session is loading                                                                                                            |

The three element components also take `locale`, `colorScheme`, `strings`, `id`, `className`, `style`, a `ref` to the element, `client` or `baseUrl` and `publishableKey` in place of the provider's, and children for the element's slots:

```tsx
<UserButton>
  <a slot="menu" href="/account">
    Account
  </a>
</UserButton>
```

`<SignIn>` renders every way the project lets people sign in (emailed codes and links, passwords, passkeys, social providers, the second step), and `<UserProfile>` every part of the account the project has a use for; neither takes a prop per method. A page that renders `<SignIn>` or `<UserProfile>` with social providers is where the provider sends people back: name it in `redirectUri` when it is not the page's own URL.

Theme them as the elements are themed: `--ea-*` custom properties and `::part()` ([@micahparks/emailauthn-web](https://github.com/MicahParks/emailauthn/blob/main/clients/web/README.md#theming)).

## Hooks

|                   |                                                                                                                                                                                                                     |
| ----------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `useSession()`    | `{ status, user, sessionName, accessToken, accessTokenExpireTime, getAccessToken, fetch, signOut }`. `status` is `"loading"` on a server and until the stored session is read, then `"signed-in"` or `"signed-out"` |
| `useUser()`       | `{ name, id, email, emailVerified, claims }`, or `null`                                                                                                                                                             |
| `useEmailauthn()` | The client: `session`, `config()`, `flowBackend`, `userFlowBackend`, `asUser()`                                                                                                                                     |

`getAccessToken()` answers a token that is still valid, refreshing first when it is about to expire. Prefer it, or `fetch`, to reading `accessToken` from a render.

## Development

```sh
(cd ../web && npm install && npm run build)   # this package reads the elements' build
npm install
npm test             # the server render, and the size budget
npm run test:e2e     # Playwright: rendered in the browser, and hydrated from a server render
```

## License

Apache-2.0, copyright Hypoxia, LLC. See [LICENSE](LICENSE).
