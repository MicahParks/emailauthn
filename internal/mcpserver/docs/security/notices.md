# Security notices

A security notice is an email that tells a user their account changed: a password, an address, an authenticator app, recovery codes, a passkey, or a linked social account. Someone who takes over an account usually changes one of these first, so a change the user did not make does not go unseen. A new-device notice tells a user about a sign-in from a browser they have not used recently.

A notice carries no code and no link to sign in, so it cannot be used to get into the account.

## The fifteen kinds

Every notice goes to the user's primary address, except a change of address, which goes to the old one. A masked address shows its first character and its domain, such as `a•••@example.com`.

| Kind                         | Sent when                                                                                                                                                                                                                                                                                          | To              | English subject                                               |
| ---------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------- | ------------------------------------------------------------- |
| `password_changed`           | A password replaced another: changed by the user, set by a secret key or an admin, reset through a password reset flow, or changed at sign-in because a change was required or the old one was found breached. Setting a first password at sign-up, by a secret key, or by an admin sends nothing. | Primary         | Your {product} password was changed                           |
| `password_removed`           | The user's password was removed, by the user, a secret key, or an admin.                                                                                                                                                                                                                           | Primary         | Your {product} password was removed                           |
| `email_added`                | Another address joined the account without becoming the primary. The body shows it masked.                                                                                                                                                                                                         | Primary         | An email address was added to your {product} account          |
| `email_removed`              | An address other than the primary was removed. The body shows it masked.                                                                                                                                                                                                                           | Primary         | An email address was removed from your {product} account      |
| `email_changed`              | A new address replaced the primary, which was removed and can no longer sign in. The body shows the new one masked.                                                                                                                                                                                | The old address | The email for your {product} account was changed              |
| `primary_email_changed`      | Another of the user's addresses became the primary, and the old one still signs in. The body shows the new one masked.                                                                                                                                                                             | The old primary | The primary email for your {product} account was changed      |
| `totp_enrolled`              | An authenticator app was confirmed, through `TotpService` or during sign-in.                                                                                                                                                                                                                       | Primary         | An authenticator app was added to your {product} account      |
| `totp_removed`               | The authenticator app was removed, by the user, a secret key, or an admin.                                                                                                                                                                                                                         | Primary         | The authenticator app was removed from your {product} account |
| `recovery_code_used`         | A recovery code passed the second factor at sign-in. The email shows how many are left.                                                                                                                                                                                                            | Primary         | A recovery code was used on your {product} account            |
| `recovery_codes_regenerated` | A new set of recovery codes replaced the old one.                                                                                                                                                                                                                                                  | Primary         | New recovery codes were created for your {product} account    |
| `passkey_added`              | A passkey was registered, through `PasskeyService` or during sign-in. The email names it.                                                                                                                                                                                                          | Primary         | A passkey was added to your {product} account                 |
| `passkey_removed`            | A passkey was removed, by the user, a secret key, or an admin. The email names it.                                                                                                                                                                                                                 | Primary         | A passkey was removed from your {product} account             |
| `social_linked`              | An account at a social provider was linked to an existing user. A user created by that same sign-in gets nothing.                                                                                                                                                                                  | Primary         | {provider} was connected to your {product} account            |
| `social_unlinked`            | A social account was unlinked, by the user, a secret key, or an admin.                                                                                                                                                                                                                             | Primary         | {provider} was disconnected from your {product} account       |
| `new_device`                 | A sign-in or a password reset completed from a browser the user has not signed in with in 90 days. See [New-device notices](#new-device-notices).                                                                                                                                                  | Primary         | New sign-in to your {product} account                         |

`{product}` is the product name from the project's branding, and `{provider}` the social provider's display name.

The first emailed proof of a user's address [removes what was registered before it](emailauthn://docs/concepts/users.md#until-the-address-is-proven), and sends `password_removed`, `totp_removed`, `passkey_removed`, and `social_unlinked` for what it removed.

## Turning notices off

Two switches in the project's [sign-in policy](emailauthn://docs/sign-in/policy.md) decide which notices are sent. In the dashboard they are under **Notices** on the **Sign-in methods** page.

| Switch                 | Policy field       | Default | Covers                       |
| ---------------------- | ------------------ | ------- | ---------------------------- |
| **Security notices**   | `securityNotices`  | On      | Every kind but `new_device`. |
| **New-device notices** | `newDeviceNotices` | Off     | `new_device`.                |

Through the management API, set them with `SignInPolicyService.UpdateSignInPolicy`, naming `securityNotices` or `newDeviceNotices` in its `updateMask`.

Turning a switch off stops the emails, not the record: every change still writes its [security event](emailauthn://docs/security/security-log.md), so you can send your own message from a [webhook](emailauthn://docs/integrate/webhooks.md) instead.

## What a notice shows

A notice has a heading, one sentence that says what changed, and a table of details. Each row appears only when its value is known:

| Row                     | Shows                                                          |
| ----------------------- | -------------------------------------------------------------- |
| **Passkey**             | The passkey's name, on `passkey_added` and `passkey_removed`.  |
| **Recovery codes left** | The count, on `recovery_code_used`.                            |
| **When**                | The time of the change in UTC, such as `2026-12-12 09:30 UTC`. |
| **Device**              | The browser and operating system, such as `Safari on macOS`.   |
| **IP address**          | The address the change came from.                              |

Below the details, "If this was you, there's nothing more to do." Then a warning: "If this wasn't you, someone else may be able to get into your account. Sign in to {product} and review your sign-in methods right away." With a [support link](#the-support-link) set, the warning tells the user to contact support instead, and a **Contact support** button follows it.

A change a member made in the dashboard, or a call to the management API, reads differently, since the user did not make it: "An administrator of {product} made this change." in place of "If this was you", then "If you didn't expect it, sign in to {product} and review your sign-in methods." or, with a support link, "If you didn't expect it, contact {product} support." It shows no **Device** or **IP address** row.

### Device and IP address

The **Device** and **IP address** rows come from the request that made the change, and they are shown only when they describe the user:

- **From a browser**: a publishable key, a user's access token, or the hosted sign-in page. Both rows show. An unrecognized browser shows only its operating system.
- **From a secret key**: only when the user agent is a browser's. A secret-key call that forwards the user's `endUserAgent` and `endUserIpAddress` gets both rows; one that forwards nothing shows neither, because the request came from your server.
- **From the dashboard or the management API**: neither row, since the browser and address are the administrator's.

`sign_in.succeeded` and `new_device` use the browser and address the sign-in started from. To give a notice the user's real device, forward `endUserAgent` and `endUserIpAddress` on every flow call your backend makes; see [What a secret-key call records](emailauthn://docs/security/security-log.md#what-a-secret-key-call-records).

Edge, Opera, Samsung Internet, Firefox, Chrome, and Safari are recognized by name, on iOS, iPadOS, Android, ChromeOS, Windows, macOS, and Linux.

## New-device notices

A device is a user agent string. Each completed sign-in or password reset records the user agent it started from for that user, and a sign-in from one the user has not signed in with in 90 days is new.

- **Off by default.** A browser update changes the user agent string, so it reads as a new device. Expect a notice after each major browser update.
- **Not for a new user.** The sign-in that creates a user sends nothing.
- **Recorded either way.** Devices are recorded whether or not the switch is on, so turning it on does not flag every user's next sign-in.
- **Needs the real user agent.** A backend that forwards no `endUserAgent` records an empty one for every sign-in, so every user has one device and no notice is ever sent. Forward it on `CreateFlow`.

The device is stored as a SHA-256 hash of the project and the user agent, never the string itself. A device not seen in 180 days is forgotten.

## The support link

A project's branding has a support link, `supportUri`. When it is set, every notice points the user to it: the warning says "Contact {product} support right away" and a **Contact support** button opens the link. In the dashboard it is **Support**, under **Links** in the **Branding** section of the project's **Email design** page. Through the management API, set it with `BrandingService.UpdateBranding`, naming `supportUri` in the `updateMask`. It must be an `https` URL.

```json
{
  "branding": {
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/branding",
    "supportUri": "https://example.com/support"
  },
  "updateMask": "supportUri"
}
```

## Branding, copy, and language

A notice uses the project's branding: the logo, brand color, product name, and footer from **Email design**. Its words are fixed: unlike sign-in emails, a notice's copy cannot be edited, so it always says plainly what changed. To see a notice as a user would, choose **Security notice** under **Email** on the **Email design** page: it previews each kind in each language with your branding and sample details.

Notices are written in English, German, Spanish, French, Italian, Japanese, Dutch, and Brazilian Portuguese. A notice sent during a flow uses the flow's locale. One sent from a call outside a flow, such as `UserEmailService` or an admin's reset, is in English.

## Delivery

- **A notice never undoes the change.** It is queued in the same transaction as the change and sent after it commits. If the email provider refuses it, the change stands and the failure is logged.
- **Suppressed addresses get nothing.** An address on the project's suppression list, after a bounce or a complaint, is skipped.
- **Each notice is in the email log**, with the purpose `security_notice`. A project with no email provider captures notices there instead of sending them. See [Email log](emailauthn://docs/manage/email-log.md).
- **Notices go through the project's email provider**, from its sending address, like every other email of the project.
