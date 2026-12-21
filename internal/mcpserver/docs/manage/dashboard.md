# The dashboard

Every instance serves a dashboard at `/dashboard` on its public URL, such as `https://auth.example.com/dashboard`. Instance admins create projects there, and each project's members manage its users, keys, sign-in methods, email, and team. The dashboard signs people in with EmailAuthn itself, and everything it changes is also available through the [management API](emailauthn://docs/manage/management-api.md).

## Who can sign in

An address may sign in to the dashboard when it is one of these:

- an instance admin, listed in `EMAILAUTHN_ADMINS`,
- an account that already exists, or
- an address with an unexpired [invitation](emailauthn://docs/manage/roles.md#adding-members-and-invitations) to a project.

Anyone else sees the same answer as everyone else and is sent nothing, so the sign-in page does not reveal who has an account. There is no open sign-up to the dashboard. A project's own sign-ups setting is about that project's users and has no effect here.

An account is created the first time its address signs in.

## Signing in

The dashboard runs the product's own sign-in, in a project of its own that is never listed and that no API call can name. An account signs in with a code or a link sent to its address, as your users do. A link opened in a different browser asks that browser to approve the sign-in, and the original browser then asks you to continue as that address.

| Variable                      | Default    |                                                                                                                                                                                                                  |
| ----------------------------- | ---------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `EMAILAUTHN_ADMIN_MFA`        | `optional` | `off`, `optional` (an account that sets up an authenticator app on its [account page](#the-account-page) is asked for its code at every sign-in), or `required` (every account sets one up at its next sign-in). |
| `EMAILAUTHN_ADMIN_PASSWORD`   | `false`    | `true` lets accounts sign in with a password as well as an emailed code.                                                                                                                                         |
| `EMAILAUTHN_CAPTCHA_PROVIDER` | `none`     | A CAPTCHA on the dashboard's sign-in page.                                                                                                                                                                       |

Both sign-in variables are applied each time the server starts, so the dashboard's sign-in rules are the instance's configuration and cannot be changed from the dashboard or the API. [Configuration](emailauthn://docs/self-hosting/configuration.md#every-setting) lists them with the rest.

The dashboard's emails, its sign-in codes and invitations, are sent by the system email, not by a project's email provider. [First sign-in](emailauthn://docs/self-hosting/first-sign-in.md) sets it up.

The dashboard keeps its session in two `HttpOnly`, `SameSite=Lax` cookies, which are also `Secure` and carry the `__Host-` prefix over `https`, and refreshes it on its own. It refuses any request whose `Origin` is not the instance's public URL, so `EMAILAUTHN_PUBLIC_URL` must match the address in the browser exactly, scheme included.

## Instance admins

An instance admin is an account whose address is in `EMAILAUTHN_ADMINS`. The list is the only way to make one: nothing in the dashboard grants or removes it. It is applied at every start, so an address added to the list becomes an instance admin at the next start, and one removed stops being one and keeps its account and its memberships. In local mode the default instance admin is `admin@example.com`.

An instance admin:

- acts as an owner of every project without being a member of it,
- creates projects, and does not become a member of the projects they create,
- sees every project on **Projects**,
- reads the instance's own security events and the dashboard's own email.

[Roles and members](emailauthn://docs/manage/roles.md#instance-admins) lists everything only an instance admin may do.

## Light and dark

The dashboard, its sign-in page, and the docs your instance serves follow your device's light or dark mode. The moon or sun button at the top right of each switches to the other one, and that browser keeps your choice until you switch back. The [hosted sign-in page](emailauthn://docs/integrate/openid-connect.md) your users see always follows their device.

## The instance's pages

| Page             | Who sees it     | What it holds                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| ---------------- | --------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| **Projects**     | everyone        | The projects you belong to, every project for an instance admin, with your role in each. Your pending invitations, to accept or decline. **New project**, for an instance admin.                                                                                                                                                                                                                                                                                                                             |
| **Instance**     | instance admins | Opened from the account menu. The version and the API URL, the [license](emailauthn://docs/self-hosting/licenses.md), the system email, and whether the [MCP server](emailauthn://docs/manage/mcp.md) is on and its URL. Each is set by an environment variable and shown read-only. While `EMAILAUTHN_BOOTSTRAP_TOKEN_SHA256` is set, this page and **Projects** ask an instance admin to unset it; see [Bootstrap token](emailauthn://docs/self-hosting/bootstrap-token.md). |
| **System email** | instance admins | The dashboard's own emails: its sign-in codes and invitations. See [The system email log](emailauthn://docs/manage/email-log.md#the-system-email-log).                                                                                                                                                                                                                                                                                                                                             |
| **Security**     | instance admins | The security log across the instance: **Dashboard** shows dashboard sign-ins and instance changes, and **Projects** shows the events of every project in one list. See [Security log](emailauthn://docs/security/security-log.md).                                                                                                                                                                                                                                                                 |

## A project's pages

A project's sidebar has three groups.

### Data

| Page          | What it holds                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| ------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Overview**  | The project's [analytics](#analytics), what is left to set it up, and, while the MCP server is on, how to connect a coding agent.                                                                                                                                                                                                                                                                                                                                                                                                   |
| **Users**     | The project's users, searchable by address. The list finds a user by any of their addresses. Where the project allows several, the **More than one address** switch shows only the users with more than one. A developer or above changes or removes an address on the user's page, which has the sections **Details**, **Email addresses**, **Credentials**, **Groups**, **Profile and app data**, **Sessions**, **Recent events**, and **Delete user**. See [Users and addresses](emailauthn://docs/concepts/users.md). |
| **Groups**    | Named sets of users. See [Groups](emailauthn://docs/concepts/groups.md).                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| **Security**  | The project's security log, with the filters **Event**, **Outcome**, **Address**, **Time**, and **More filters**, and **Export** as CSV or JSON lines. See [Security log](emailauthn://docs/security/security-log.md).                                                                                                                                                                                                                                                                                                    |
| **Email log** | Every email the project sent or captured. See [Email log](emailauthn://docs/manage/email-log.md).                                                                                                                                                                                                                                                                                                                                                                                                                         |

### Integrate

| Page               | What it holds                                                                                                                                                                      |
| ------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **API keys**       | Secret and publishable keys, the project's redirect URIs and allowed origins, and its token issuer and JWKS URL. See [API keys](emailauthn://docs/concepts/api-keys.md). |
| **Webhooks**       | Endpoints that receive the project's events, and each delivery. See [Webhooks](emailauthn://docs/integrate/webhooks.md).                                                 |
| **OpenID Connect** | The project's OpenID Connect clients, with a page for each. See [OpenID Connect](emailauthn://docs/integrate/openid-connect.md).                                         |
| **Signing keys**   | The keys that sign the project's tokens, and rotation. See [Access tokens](emailauthn://docs/concepts/access-tokens.md).                                                 |

### Project

| Page                 | What it holds                                                                                                                                                                                                                  |
| -------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| **Sign-in methods**  | The sign-in policy: which methods are on, multi-factor authentication, sign-ups, notices, and the default email preset. See [Sign-in policy](emailauthn://docs/sign-in/policy.md).                                   |
| **Social providers** | Sign-in with Google, Apple, GitHub, and other providers. See [Social sign-in](emailauthn://docs/sign-in/social.md).                                                                                                  |
| **Email provider**   | The account the project sends through, a test email, the delivery webhook, the sending-domain check, and the suppression list. See [Email providers](emailauthn://docs/manage/email-providers.md).                   |
| **Email design**     | Branding, logos, and the text of each email, with a preview. See [Email design](emailauthn://docs/manage/email-design.md).                                                                                           |
| **Abuse rules**      | Email domain rules, CAPTCHA, and hourly limits. See [Abuse protection](emailauthn://docs/security/abuse-protection.md).                                                                                              |
| **Settings**         | The project's name, code and link lifetime, code length, wrong codes allowed, and token and session lifetimes, and **Delete project** for an owner. See [Projects](emailauthn://docs/concepts/projects.md#settings). |
| **Team**             | Members, their roles, and invitations, with **Add member**. See [Roles and members](emailauthn://docs/manage/roles.md).                                                                                              |

What each page lets you change depends on your role in the project. A page you may read but not change shows its values without the controls.

## The account page

Every account has an account page of its own, under **Account** in the account menu:

- **Profile**: your address and display name.
- **Two-step verification**: your authenticator app and recovery codes. With `EMAILAUTHN_ADMIN_MFA` set to `off`, no app can be set up or replaced here, though one set up earlier can still be removed. Choose **Set up an authenticator app**, scan the QR code or enter the setup key, and type the code the app shows; the first app comes with ten recovery codes, shown once, to download or copy. **Replace** the app, **Remove** it, or **Get new codes** here too.
- **Projects**: the projects you belong to, with your role in each.
- **Access tokens**: your [personal access tokens](emailauthn://docs/manage/management-api.md#personal-access-tokens) for the management API, with **New token**. This is the only place a token can be created.
- **Connections**: the coding agents connected to your account through the [MCP server](emailauthn://docs/manage/mcp.md#disconnecting), and a way to disconnect each.
- **Delete account**: deletes your account and removes you from every project. The projects stay, with their other members. A project's only owner makes another member an owner, or deletes the project, first. An instance admin cannot delete their account: take the address out of `EMAILAUTHN_ADMINS` and restart the instance first.

Creating an access token, changing two-step verification, and connecting an agent need a recent sign-in: within the last 10 minutes, and with your authenticator app's code or a recovery code once an app is set up. Otherwise the page asks you to **Sign in again**. Setting an app up counts as using it: until 10 minutes after you signed in, the same browser can replace or remove that app, or get new codes, without signing in again.

## Analytics

The project's **Overview** charts its activity by hour or by day, in UTC, with empty intervals shown as zero.

| Count                              | Counts these security events                                                  |
| ---------------------------------- | ----------------------------------------------------------------------------- |
| Challenges created                 | `challenge.created`: an email with a code or link was created for an address. |
| Verified by code, verified by link | `challenge.verified`, split by which credential the user used.                |
| Challenges failed                  | `challenge.failed`: every attempt was spent.                                  |
| Challenges blocked                 | `sign_in.blocked`: an abuse rule or CAPTCHA refused the sign-in.              |
| Users created                      | `user.created`.                                                               |
| Sessions created                   | `session.created`.                                                            |
| Emails sent                        | `email.sent`. A captured email counts too.                                    |
| Emails bounced                     | `email.bounced`.                                                              |

It also summarizes the selected range:

- **Total users** in the project.
- **Active users**: distinct users with a successful sign-in in the range, sign-ups included.
- **Verification rate**: verified challenges over created challenges.
- **Median time to verify**: from an email being created to its code or link being used.

Analytics are computed from the [security log](emailauthn://docs/security/security-log.md) when you open the page. Nothing is counted separately, so they reach back only as far as the log is kept: 365 days unless `EMAILAUTHN_SECURITY_EVENT_RETENTION_DAYS` says otherwise.

## Local mode

In [local mode](emailauthn://docs/self-hosting/quickstart.md), every dashboard page carries a banner: "Local mode: emails are logged, not sent". The sign-in page has the instance admin's address filled in, every email is kept whole in the email log and written to the server's log, and no project sends email, even one with an email provider connected.
