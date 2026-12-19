# Email log

Every email a project sends or captures is recorded in its email log: sign-in codes and links, address verifications, password resets, invitations, and [security notices](emailauthn://docs/security/notices.md). Open it from **Email log** in the project's sidebar, or list it with `EmailMessageService` in the [management API](emailauthn://docs/manage/management-api.md). Every member of the project can read it.

The email log records emails. What happened around them, a code verified, a sign-in refused, a setting changed, is in the [security log](emailauthn://docs/security/security-log.md).

## What each email records

Each entry records the recipient, the subject (with any code in it masked), the kind of email (its purpose), the preset, the locale, the provider, and the status. A sent email also records the provider's message ID and, for a failure or a bounce, the provider's own words.

Search the log by recipient, which matches any address that contains what you type, and filter it by status. Newest come first. Through the API, these are `toContains` and `statuses` on `ListEmailMessages`, which returns 50 entries a page unless `pageSize` asks for up to 200.

## Statuses

| Status     | API value                 | Meaning                                                                                                   |
| ---------- | ------------------------- | --------------------------------------------------------------------------------------------------------- |
| Captured   | `EMAIL_STATUS_CAPTURED`   | Not sent. The project has no email provider, or the instance runs in local mode. The email is kept whole. |
| Sending    | `EMAIL_STATUS_PENDING`    | On its way to the provider, or handed to it and not answered yet.                                         |
| Sent       | `EMAIL_STATUS_SENT`       | The provider accepted it.                                                                                 |
| Delivered  | `EMAIL_STATUS_DELIVERED`  | The provider reported it delivered to the recipient's server.                                             |
| Bounced    | `EMAIL_STATUS_BOUNCED`    | The recipient's server refused it.                                                                        |
| Complained | `EMAIL_STATUS_COMPLAINED` | The recipient marked it as spam.                                                                          |
| Failed     | `EMAIL_STATUS_FAILED`     | The provider refused it or could not be reached. Nothing was sent.                                        |

**Delivered**, **Bounced**, and **Complained** come from your provider's [delivery events](emailauthn://docs/manage/email-providers.md#delivery-events), so they appear only once its webhook is connected. Without the webhook, a sent email stays **Sent**. A status only moves forward: a late report never turns a bounce back into a delivery.

## Captured emails

A project with no email provider sends nothing. Instead it captures every email whole: its HTML, its plain text, and the code and link it carries. Open a captured email to see it rendered as the recipient would have, and to copy its code or open its link. This is how you build and test sign-in before you connect a provider; see [Projects](emailauthn://docs/concepts/projects.md#developing-before-you-connect-an-email-provider).

A captured email holds a working credential, so reading it takes the developer role:

- A developer, an admin, or an owner sees the whole email. Each read writes an `email_message.viewed` event to the security log, naming the email and who read it.
- A viewer sees the recipient, subject, and status, without the body, code, or link. A viewer's read writes nothing.

A [coding agent](emailauthn://docs/manage/mcp.md) connected to the MCP server reads captured emails with `get_email`, under the same rules, and gets the plain text, code, and link without the HTML.

## Sent emails

Once a provider is connected, the log keeps only what an email was and what happened to it. Its body, code, and link are never stored, so nobody can read a sent email's code from the log.

## The system email log

The dashboard sends emails of its own: sign-in codes for accounts and invitations to join a project. These go through the system email, not a project's provider, and are recorded in a separate log on the **System email** page, which only an instance admin can read.

Outside local mode the system email log keeps only each email's kind, recipient, subject, and status, never its contents. In local mode it keeps each email whole, and every time an instance admin opens one, an `email_message.viewed` event is written to the instance's own security log.

## Local mode

In [local mode](emailauthn://docs/self-hosting/quickstart.md) no email is sent, from any project or from the dashboard, even where a provider is connected. Every email is captured whole in its log and also written to the server's log as `local mode: email logged, not sent`, with its recipient, subject, code, link, and plain text. The dashboard's banner says so on every page.

## Retention

A project's email log keeps each email for 365 days. The system email log keeps 90. Older entries are deleted automatically, and neither period is configurable.

Deleting a user deletes the emails linked to that user. Deleting a project deletes its whole email log.

## Through the API

| Call                                    | Least role                                      |
| --------------------------------------- | ----------------------------------------------- |
| `EmailMessageService.ListEmailMessages` | viewer                                          |
| `EmailMessageService.GetEmailMessage`   | viewer; the body, code, and link need developer |

An email is named `projects/{project}/emailMessages/{email}`. [Suppressions](emailauthn://docs/manage/email-providers.md#suppressions) are in the same service.

```bash
curl -sS "$EMAILAUTHN_ENDPOINT/emailauthn.admin.v1.EmailMessageService/ListEmailMessages" \
  -H "Authorization: Bearer $EMAILAUTHN_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{
    "parent": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859",
    "toContains": "@example.com",
    "statuses": ["EMAIL_STATUS_BOUNCED", "EMAIL_STATUS_FAILED"]
  }'
```

`EMAILAUTHN_ENDPOINT` is your instance's public URL followed by `/api`, and `EMAILAUTHN_TOKEN` a [personal access token](emailauthn://docs/manage/management-api.md#personal-access-tokens).
