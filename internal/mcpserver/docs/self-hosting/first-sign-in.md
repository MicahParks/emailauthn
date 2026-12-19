# First sign-in

The dashboard signs you in the same way EmailAuthn signs in your users: it runs EmailAuthn's own sign-in, in a project of the instance's own that no API can reach. By default that is a code or a link sent to your email address; two variables add a password and a second factor. Who may sign in, and who administers the instance, comes from one more.

## Who may sign in

An address may sign in to the dashboard when it is:

- an instance admin, listed in `EMAILAUTHN_ADMINS`,
- an account that already exists, or
- an address a member has invited to a project.

Any other address is shown the same "check your email" screen and is sent nothing. There is no open sign-up to the dashboard.

## Instance admins

`EMAILAUTHN_ADMINS` lists the instance admins by email address, separated by commas:

```dotenv
EMAILAUTHN_ADMINS=you@example.com,colleague@example.com
```

An **instance admin** creates projects, acts as an owner of every project, reads the security log of the instance and of every project on **Instance** > **Security**, and reads the dashboard's own email log on **System email**. The list is the only way to make one: nothing in the dashboard grants or removes it, and no account becomes one by signing in first.

The list is applied each time the server starts. An address you add becomes an instance admin at the next start; one you remove stops being an instance admin and keeps its account and its projects. An instance that sends email does not start without at least one.

## Sign in

1. Open your public URL. It redirects to the dashboard's sign-in page.
2. Enter an address from `EMAILAUTHN_ADMINS`.
3. Enter the code from the email, or follow its link.

The email is sent by the **system email**: the settings the dashboard uses for its own sign-in codes and invitations. It is separate from the email providers your projects use for their own users, and an instance that sends email does not start without it.

```dotenv
EMAILAUTHN_SYSTEM_EMAIL_KIND=smtp
EMAILAUTHN_SYSTEM_EMAIL_FROM_ADDRESS=auth@example.com
EMAILAUTHN_SYSTEM_EMAIL_FROM_NAME=Example
EMAILAUTHN_SYSTEM_EMAIL_SMTP_HOST=smtp.example.com
EMAILAUTHN_SYSTEM_EMAIL_SMTP_PORT=587
EMAILAUTHN_SYSTEM_EMAIL_SMTP_USERNAME=auth@example.com
EMAILAUTHN_SYSTEM_EMAIL_SMTP_PASSWORD=...
EMAILAUTHN_SYSTEM_EMAIL_SMTP_SECURITY=starttls
```

`KIND` can also be `resend`, `ses`, `mailgun`, `sendgrid`, or `postmark`, each with its own variables; [Configuration](emailauthn://docs/self-hosting/configuration.md#every-setting) lists them.

To find out whether the settings work before anyone needs a code, send yourself one email with them:

```bash
docker compose run --rm emailauthn check --send-test you@example.com
```

If a code never arrives, an instance admin can see each email the dashboard sent, and whether the provider accepted it, on the dashboard's **System email** page.

If the page refuses your requests, check that `EMAILAUTHN_PUBLIC_URL` is exactly the address in your browser's address bar, scheme included. The dashboard only accepts requests that come from its own public URL.

### In local mode

[Local mode](emailauthn://docs/self-hosting/quickstart.md#local-mode) sends no email, so it needs no system email. The sign-in page has the instance admin's address filled in, `admin@example.com` unless you set `EMAILAUTHN_ADMINS`, and the code is written to the server's log:

```bash
docker compose logs emailauthn | grep 'email logged'
```

The log line carries the recipient, the subject, the code, the link, and the message text.

## Passwords and a second factor

Two variables set how dashboard accounts sign in. The server applies them at every start, and logs `dashboard sign-in policy changed to match EMAILAUTHN_ADMIN_MFA and EMAILAUTHN_ADMIN_PASSWORD` when they change something.

| Variable                    | Default    | What it does                                                                                                                                                                                                                                                                                                                                                                                     |
| --------------------------- | ---------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `EMAILAUTHN_ADMIN_PASSWORD` | `false`    | `true` lets an account sign in with a password instead of an emailed code. An account gets its password by resetting it from the sign-in page, which proves the address first.                                                                                                                                                                                                                   |
| `EMAILAUTHN_ADMIN_MFA`      | `optional` | `off` never asks for a second factor. `optional` asks an account for a code from its authenticator app when it has one, which it sets up on its [account page](emailauthn://docs/manage/dashboard.md#the-account-page). `required` asks every account, and one without an authenticator app sets one up at its next sign-in, scanning a QR code, and is shown ten recovery codes once. |

The dashboard has no passkeys. An emailed code is never a second factor, so with `required`, a stolen mailbox alone does not open the dashboard. An account that loses both its authenticator app and its recovery codes can sign in only while `EMAILAUTHN_ADMIN_MFA` is `off`.

## Without signing in

To create the first projects, keys, and invitations from a script or Terraform before anyone signs in, use a [bootstrap token](emailauthn://docs/self-hosting/bootstrap-token.md). It acts as an instance admin through the management API only, never in the dashboard.

## Then

1. On **Projects**, create a project with **New project**. Only an instance admin can.
2. Invite your team from the project's **Team** page, each with a role: owner, admin, developer, or viewer. Each invitation is emailed by the system email, and lets its address sign in. See [Roles and members](emailauthn://docs/manage/roles.md).
3. Follow the [Quickstart](emailauthn://docs/quickstart.md), using your instance's `/api` as the base URL. Until the project has an email provider, its email is captured in the project's **Email log** and nothing is sent.
4. Connect an [email provider](emailauthn://docs/manage/email-providers.md) to the project before real users sign in.

`EMAILAUTHN_CAPTCHA_PROVIDER` can put a CAPTCHA on the dashboard's sign-in page.
