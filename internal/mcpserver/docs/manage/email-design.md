# Email design

Every email a project sends comes from one built-in template, tested in the mail clients people use. You give it your name, logo, and color, and you may rewrite its text for each kind of email in each of eight languages. The layout itself is fixed.

Branding and copy are set on the project's **Email design** page, which previews each email in light and dark, or with the management API's `BrandingService`. Every member can read them and preview emails; changing them takes the admin role. The same branding appears on the hosted sign-in page used by [OpenID Connect](emailauthn://docs/integrate/openid-connect.md).

An email never mentions EmailAuthn. With nothing set, it carries the project's name as a wordmark and the default color.

## Presets

A preset decides which credentials an email carries.

| Preset        | The email shows                                                          |
| ------------- | ------------------------------------------------------------------------ |
| Code and link | The code first, with a sign-in link beneath it. The default.             |
| Code only     | The code.                                                                |
| Link only     | A button, and the bare link beneath it in case the button does not work. |

The project's default preset is part of its sign-in policy, on the **Sign-in methods** page, as `emailPreset`. A flow's `sendEmail.preset` overrides it for one email. [Email codes and links](emailauthn://docs/sign-in/email.md) covers presets and redirect URIs.

Two kinds of email have one fixed shape whatever is asked:

- `confirm_link`, the email that confirms an address before a social account is linked to it, is **code only**. A link would connect the account from whichever browser opened it.
- `invitation` is **link only**.

## Branding

| Setting          | API field     |                                                                                                                                                                                                                                                            |
| ---------------- | ------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Product name     | `productName` | Replaces `{product}` in the text: "Sign in to Acme". Also the issuer an authenticator app shows and the name a passkey is saved under. Defaults to the project's name. Up to 100 characters.                                                               |
| Brand color      | `brandColor`  | The button and accents, as `#rrggbb`. Defaults to `#4f46e5`.                                                                                                                                                                                               |
| Logo link        | `logoLinkUri` | Where the logo links, as an `https` URL. Leave empty for an unlinked logo.                                                                                                                                                                                 |
| Footer text      | `footerText`  | One line beneath the email's card and the hosted page's card, such as a company name and postal address. Up to 300 characters.                                                                                                                             |
| Terms of service | `termsUri`    | An `https` URL, linked beneath the hosted page's card and in the [drop-in components](emailauthn://docs/integrate/components.md).                                                                                                                |
| Privacy policy   | `privacyUri`  | An `https` URL, linked in the same places.                                                                                                                                                                                                                 |
| Support          | `supportUri`  | An `https` URL, linked in the same places. A [security notice](emailauthn://docs/security/notices.md) with a support link tells the user to contact support, above a button to it, instead of only telling them to review their sign-in methods. |

None of the links may carry a username or password (`https://user:pass@…`).

Set them on this page, or through the management API:

```bash
curl -sS "$EMAILAUTHN_ENDPOINT/emailauthn.admin.v1.BrandingService/UpdateBranding" \
  -H "Authorization: Bearer $EMAILAUTHN_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{
    "branding": {
      "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/branding",
      "termsUri": "https://example.com/terms",
      "privacyUri": "https://example.com/privacy",
      "supportUri": "https://example.com/support"
    },
    "updateMask": "termsUri,privacyUri,supportUri"
  }'
```

`EMAILAUTHN_ENDPOINT` is your instance's public URL followed by `/api`, and `EMAILAUTHN_TOKEN` a [personal access token](emailauthn://docs/manage/management-api.md#personal-access-tokens). Only the fields named in `updateMask` change, and a link or the footer sent empty is cleared.

An admin can start over with **Reset to defaults** under **Reset branding**, or `BrandingService.ResetBranding`: the product name goes back to the project's name, the color to its default, the logo link, footer, and three links are cleared, and every logo and the icon are deleted. Custom copy stays; restore it per purpose under [Copy](#copy).

### Brand color

The color must be six hex digits: `#4f46e5`, not `#44e` or a color name.

The email's card is white, so a color too close to white is refused: its contrast ratio against white must be at least 1.2 to 1. `#ffffff` and `#f5f5f5` are refused; `#e5e5e5` is accepted.

You do not choose the button's text color. EmailAuthn uses near-black or white, whichever contrasts more with your brand color.

## Logo

Upload a light logo, a dark logo, or both.

| Requirement      | Value                            |
| ---------------- | -------------------------------- |
| Format           | PNG or JPEG                      |
| File size        | at most 512 KiB (524,288 bytes)  |
| Pixel dimensions | at most 4000 pixels on each side |
| Displayed at     | up to 200 × 48 CSS pixels        |
| Recommended      | 400 × 96 pixels                  |

- The logo is scaled down to fit inside 200 × 48 with its proportions kept. It is never scaled up. A 400 × 96 image is shown at 200 × 48 and stays sharp on high-density screens.
- SVG and WebP are refused, because many email clients do not render them.
- The **dark** logo is shown where the mail client renders the email in dark mode. If you upload only one variant, it is used for both.
- Use a transparent PNG when you can. The light logo sits on a white card.

EmailAuthn hosts the logo, and the email loads it from your instance's public URL. That URL must be reachable from your recipients' mail clients for the logo to appear.

### Icon

A project can also have an icon: a square PNG of 32 to 512 pixels. It is the hosted sign-in page's favicon, where a project without one shows its logo, and the [sign-in component](emailauthn://docs/integrate/components.md) shows it in place of the logo where the form is at most 24em wide. The product API's project config returns it as `iconUri`. Upload it on this page beside the logos, or through the management API with `BrandingService.UploadLogo` and the variant `LOGO_VARIANT_ICON`, the image in `content` as base64:

```bash
curl -sS "$EMAILAUTHN_ENDPOINT/emailauthn.admin.v1.BrandingService/UploadLogo" \
  -H "Authorization: Bearer $EMAILAUTHN_TOKEN" \
  -H 'Content-Type: application/json' \
  -d "{
    \"name\": \"projects/01a1be04-5890-7fe1-9d57-c81c4dada859/branding\",
    \"variant\": \"LOGO_VARIANT_ICON\",
    \"content\": \"$(base64 < icon.png | tr -d '\n')\"
  }"
```

`DeleteLogo` with the same `name` and `variant` removes it.

## Locales

`CreateFlow` takes a `locale`, a BCP 47 tag, and a later `sendEmail` may set its own. The built-in text exists in eight:

| Locale  | Language              |
| ------- | --------------------- |
| `en`    | English (the default) |
| `de`    | German                |
| `es`    | Spanish               |
| `fr`    | French                |
| `it`    | Italian               |
| `ja`    | Japanese              |
| `nl`    | Dutch                 |
| `pt-BR` | Portuguese (Brazil)   |

A tag is matched in this order:

1. exactly, ignoring case: `pt-br` is `pt-BR`,
2. by dropping subtags from the end: `de-AT` is `de`,
3. by language: `pt` and `pt-PT` are `pt-BR`,
4. otherwise `en`.

Pass the user's browser or device language and let this resolution choose. Custom copy is kept per locale, so a project that rewrites its English text and serves German users should rewrite the German text too.

## Copy

Each kind of email, its purpose, has its own text in each locale.

| Purpose          | Sent for                                                                                        |
| ---------------- | ----------------------------------------------------------------------------------------------- |
| `sign_in`        | A sign-in.                                                                                      |
| `sign_up`        | A sign-in's first email to an address no user has yet.                                          |
| `verify_email`   | Verifying an address a user adds.                                                               |
| `reset_password` | Resetting a forgotten password.                                                                 |
| `reauthenticate` | Proving a recent sign-in before a sensitive change.                                             |
| `confirm_link`   | Confirming an address before a social account is linked to it. Code only.                       |
| `invitation`     | An invitation your backend sends a new user, with `CreateUser` and `sendInvitation`. Link only. |

A purpose has up to eleven strings:

| String         | Where it appears                                                               |
| -------------- | ------------------------------------------------------------------------------ |
| `subject`      | The subject line. Up to 150 characters.                                        |
| `preheader`    | The preview text an inbox shows after the subject.                             |
| `heading`      | The headline in the card.                                                      |
| `body`         | The sentence under the headline.                                               |
| `linkBody`     | Replaces `body` in a link-only email.                                          |
| `codeCaption`  | The label above the code.                                                      |
| `buttonLabel`  | The button's text.                                                             |
| `linkCaption`  | The line that introduces the link beneath a code.                              |
| `linkFallback` | In a link-only email, the line that introduces the bare link under the button. |
| `expiryNote`   | How long the code or link lasts.                                               |
| `safetyNote`   | What to do if the reader did not ask for the email.                            |

The two fixed shapes have only the strings their email shows. `confirm_link` has no `linkBody`, `buttonLabel`, `linkCaption`, or `linkFallback`, and `invitation` has no `body`, `codeCaption`, `linkCaption`, or `expiryNote`. A value you send for a string a purpose does not have is ignored, so custom copy cannot give `confirm_link` a button or `invitation` a code.

Three placeholders are filled in when the email is rendered:

| Placeholder | Becomes                                                                                                                                                                        |
| ----------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `{product}` | the product name                                                                                                                                                               |
| `{minutes}` | the project's code and link lifetime in minutes                                                                                                                                |
| `{code}`    | the code, in the subject only; empty in a link-only email. The [email log](emailauthn://docs/manage/email-log.md) keeps the subject with the code masked as `••••••` |

Each string except the subject may be up to 600 characters. Only the strings you change are stored. A string you leave empty, or leave equal to the built-in text, keeps following the built-in text as it improves, so you can change one sentence and keep the rest. Restoring the built-in text for a purpose deletes its custom copy.

When you write your own:

- Keep `preheader` and `safetyNote` free of the word "code". The link-only email shares them and has no code.
- Keep the safety note. It is what tells a reader who did not ask for the email that they can ignore it and should not forward it.
- Do not put an article before `{product}`: write "an account with `{product}`", not "a `{product}` account", since the name may start with any sound.

### Copy through the API

`BrandingService.ListTemplateCopies` returns, for one locale, the copy in effect for all seven purposes beside the built-in copy. A copy is named `projects/{project}/templateCopies/{locale}.{purpose}`, such as `en.sign_in`, and its locale must be one of the eight exactly. `UpdateTemplateCopy` replaces the purpose's custom copy with the strings you send: a string you leave out follows the built-in text, so send every string you want to keep. `DeleteTemplateCopy` restores the built-in text.

```bash
curl -sS "$EMAILAUTHN_ENDPOINT/emailauthn.admin.v1.BrandingService/UpdateTemplateCopy" \
  -H "Authorization: Bearer $EMAILAUTHN_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{
    "templateCopy": {
      "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/templateCopies/en.sign_in",
      "heading": "Welcome back to {product}"
    }
  }'
```

## Security notices

[Security notices](emailauthn://docs/security/notices.md), the emails that tell a user their password, addresses, or sign-in methods changed, use the same branding: name, color, logo, and footer. Their text is built in and cannot be customized. A support link in `supportUri` changes what they tell the user to do.

To preview one, choose **Security notice** under **Email** on the **Email design** page, then the kind under **Notice**. The preview fills in a sample device and IP address, and **Copy** shows the notice's text read-only.

## What you cannot change

The template's layout is fixed. It is built and tested once for the mail clients people use, Outlook included, in light and dark, and it carries an HTML part and a plain-text part. If you need a wholly different email, start the flow with `EMAIL_DELIVERY_RETURNED` from your backend and send your own message with the code and link the response returns; see [Email codes and links](emailauthn://docs/sign-in/email.md).

Every change to branding, a logo, or copy writes a `branding.updated` event.
