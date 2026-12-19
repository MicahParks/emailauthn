# Theming and languages

The [drop-in components](emailauthn://docs/integrate/components.md) start from the project's own branding: its product name, logos, brand colors, and terms, privacy, and support links, set on the dashboard's **Email design** page and shared with the emails. On top of that, a page can restyle them with CSS custom properties and parts, choose light or dark, and change their language and words.

The components render in a shadow root, so your page's CSS does not reach inside them by accident. They inherit your page's font and follow the system's color scheme.

## Custom properties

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

## Light and dark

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

## Parts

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

## Layout

`layout` sets the frame: `card` (the default) draws a card, `page` fills the viewport with the card centered and its title as an `h1`, and `bare` draws no frame for a page that has its own. `heading-level` sets each step's heading level when the element is the main content of a page with a frame of its own.

## Name, logo, and links

The product name, logos, icon, and footer links come from the project's branding, the same as in its emails, so set them once on the **Email design** page ([Email design](emailauthn://docs/manage/email-design.md)). One element can override them: `product-name`, `logo`, `logo-dark`, and `icon` attributes, a `logo` slot for your own markup, and a `footer` slot in place of the terms, privacy, and support links.

A sign-in form at most 24em wide shows the icon in place of the logo. A project with only one of the two shows that one at every width.

Nothing the components show names EmailAuthn: not their text, titles, accessible names, or default footer.

## Languages

The components speak German, English, Spanish, French, Italian, Japanese, Dutch, and Brazilian Portuguese, the languages the instance writes its emails in. Each element uses its `locale` attribute, otherwise the nearest `lang` attribute, otherwise the browser's language, and asks for the email in the language it speaks.

## Your own words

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
