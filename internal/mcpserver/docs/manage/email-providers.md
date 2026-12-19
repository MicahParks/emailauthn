# Email providers

A project sends its email through your own email account, from your own domain: Resend, Amazon SES, Mailgun, SendGrid, Postmark, or any SMTP server. You connect one provider per project, and every email the project sends goes through it.

## How it fits together

- **One provider per project.** Set it on the project's **Email provider** page, or with `EmailProviderService.UpdateEmailProvider`. It takes a from address, an optional from name and reply-to address, and the provider's credentials. Setting or removing it takes the admin role.
- **No provider, no sending.** A project with no provider sends nothing. It captures each email whole, with its code and link, in the project's [email log](emailauthn://docs/manage/email-log.md), so you can build every flow before a provider is connected. Once a provider is connected, every email goes through it.
- **Credentials are write-only.** They are encrypted when you save them. A read returns only a hint, the last four characters (none for a secret shorter than 12; for an SMTP password or Postmark's webhook password, only whether one is set), and saving with a secret left empty keeps the stored one. Through the API, that holds for an update without an `updateMask`; an update whose mask names a secret sent empty clears it. A stored SMTP password is never sent to a server it was not entered for: a change to the SMTP host, port, or security needs the password in the same save (`smtp.password` in the mask through the API), or it is refused.
- **Send a test email.** The **Test email** section sends the project's English sign-in email, in its default preset and with a sample code and link, to your own address or one you enter. A successful test marks the provider as verified. Changing how the project sends clears the mark, so test again; changing only the delivery webhook's settings keeps it.
- **Delivery webhook.** The page's **Delivery tracking** section shows a webhook URL unique to the project, also returned as `webhookUri` to the admin role and above (empty for a viewer or developer). Give it to your provider so deliveries, bounces, and complaints come back to EmailAuthn. EmailAuthn accepts an event only once it can prove the provider sent it, with a secret or setting you enter per provider below; until then every event is refused. See [Delivery events](#delivery-events).

An email is written to the email log as **Sending** before it goes to the provider, then settled with the provider's answer. If the provider refuses it or cannot be reached, the log marks it **Failed** with the provider's own words and an `email.failed` event is written. A secret key's `CreateFlow` or `AdvanceFlow` waits for the provider's answer and fails with `EMAIL_SEND_FAILED` when it refuses. A publishable key's call and the hosted sign-in page answer without waiting: their email is sent just after, so the answer takes as long whether an email went or not, and a refusal is never shown to the visitor. If the server stops before such an email is sent, it stays **Sending**, and the person asks for another.

### Test email failures

A test that fails answers `EMAIL_SEND_FAILED` with a code that says what kind of failure it was, so an outage is not mistaken for a wrong setting:

| Code                  | Meaning                                                                |
| --------------------- | ---------------------------------------------------------------------- |
| `failed_precondition` | The provider refused the message or the credentials. Fix the settings. |
| `resource_exhausted`  | The provider is throttling you. Try again later.                       |
| `unavailable`         | The provider could not be reached or had an outage. Try again later.   |

A test sent through a provider is not recorded in the email log. It writes an `email_provider.tested` event. Through the management API, `to` defaults to your own address; the [bootstrap token](emailauthn://docs/self-hosting/bootstrap-token.md) has none, so it must name one.

### Link tracking

A rewritten magic link is a broken one: a tracker can open it before the user does. EmailAuthn turns click and open tracking off for every message it sends through Mailgun, SendGrid, and Postmark, and SendGrid's subscription tracking and Google Analytics settings too. Resend and Amazon SES set tracking on the domain or the configuration set instead. Leave it off there.

## Resend

| Field                  | API field              | Value                                                                                          |
| ---------------------- | ---------------------- | ---------------------------------------------------------------------------------------------- |
| API key                | `resend.apiKey`        | A Resend API key that may send from your domain.                                               |
| Webhook signing secret | `resend.webhookSecret` | Required for delivery events. The signing secret of the webhook below, starting with `whsec_`. |

**Delivery webhook.** In Resend, add a webhook with EmailAuthn's webhook URL and subscribe it to `email.delivered`, `email.bounced`, `email.complained`, and `email.suppressed`. Copy the webhook's signing secret into **Webhook signing secret**: EmailAuthn refuses every event without it, and every event whose signature does not verify.

## Amazon SES

| Field                            | API field                                | Value                                                                                                                                                                                                                                                                                                                      |
| -------------------------------- | ---------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Region                           | `ses.region`                             | The SES region you send from, such as `us-east-1`.                                                                                                                                                                                                                                                                         |
| Access key ID, secret access key | `ses.accessKeyId`, `ses.secretAccessKey` | Required. An IAM user's access key, allowed to call `ses:SendEmail`. A project always sends with its own keys, never with the server's AWS credentials, such as an instance role: those are only for the dashboard's own email ([Configuration](emailauthn://docs/self-hosting/configuration.md#every-setting)). |
| Configuration set                | `ses.configurationSet`                   | Optional. The configuration set that publishes events for the webhook below.                                                                                                                                                                                                                                               |
| SNS topic ARN                    | `ses.snsTopicArn`                        | Required for delivery events. The ARN of the SNS topic below, such as `arn:aws:sns:us-east-1:123456789012:emailauthn`.                                                                                                                                                                                                     |

**Delivery webhook.** SES reports through Amazon SNS.

1. Create an SNS topic, and enter its ARN in EmailAuthn as **SNS topic ARN**. Save.
2. Add an HTTPS subscription to the topic pointing at EmailAuthn's webhook URL. EmailAuthn confirms the subscription on its own, and only for the topic you entered.
3. Create a configuration set with an event destination that publishes **Delivery**, **Bounce**, and **Complaint** events to that topic.
4. Enter the configuration set's name in EmailAuthn.

EmailAuthn accepts a message only from the topic you entered, and verifies its SNS signature. Without a topic ARN, every message is refused, a subscription confirmation included.

## Mailgun

| Field               | API field                   | Value                                                                  |
| ------------------- | --------------------------- | ---------------------------------------------------------------------- |
| API key             | `mailgun.apiKey`            | A Mailgun sending key.                                                 |
| Sending domain      | `mailgun.domain`            | The Mailgun sending domain, such as `mg.example.com`.                  |
| Region              | `mailgun.region`            | `US` or `EU`, matching where the domain was created. Defaults to `US`. |
| Webhook signing key | `mailgun.webhookSigningKey` | Required for delivery events. The account's HTTP webhook signing key.  |

**Delivery webhook.** In Mailgun, add EmailAuthn's webhook URL for the **delivered**, **permanent failure**, and **spam complaint** events. A temporary failure changes nothing, so it needs no webhook. Copy the HTTP webhook signing key into **Webhook signing key**: EmailAuthn refuses every event without it, and every event whose signature does not verify.

## SendGrid

| Field                    | API field                   | Value                                                                                 |
| ------------------------ | --------------------------- | ------------------------------------------------------------------------------------- |
| API key                  | `sendgrid.apiKey`           | A SendGrid API key with permission to send mail.                                      |
| Webhook verification key | `sendgrid.webhookPublicKey` | Required for delivery events. The verification key of the signed event webhook below. |

**Delivery webhook.** In SendGrid, add an Event Webhook with EmailAuthn's webhook URL and select **Delivered**, **Bounced**, **Dropped**, and **Spam Reports**. Turn on the signed event webhook and copy its verification key into **Webhook verification key**: EmailAuthn refuses every event without it, and every event whose signature does not verify.

## Postmark

| Field                              | API field                                              | Value                                                                                                                                                                                                                                                                                               |
| ---------------------------------- | ------------------------------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Server API token                   | `postmark.serverToken`                                 | The Server API token of the Postmark server you send from.                                                                                                                                                                                                                                          |
| Message stream                     | `postmark.messageStream`                               | Optional. Defaults to `outbound`.                                                                                                                                                                                                                                                                   |
| Webhook username, webhook password | `postmark.webhookUsername`, `postmark.webhookPassword` | Required for delivery events. HTTP Basic credentials you make up for the webhook below: a username without a colon, and a password of at least 16 characters, such as `openssl rand -hex 16` prints. The password is write-only like the other secrets; saving with the username empty clears both. |

**Delivery webhook.** Postmark does not sign its webhooks, so EmailAuthn checks HTTP Basic credentials instead.

1. Enter a **Webhook username** and **Webhook password** in EmailAuthn. Save.
2. In Postmark, add a webhook on that message stream with EmailAuthn's webhook URL, and select **Delivery**, **Bounce**, and **Spam Complaint**.
3. Turn on the webhook's basic authentication and enter the same username and password.

EmailAuthn refuses every event without matching credentials, and every event when none are saved.

## SMTP

| Field              | API field                        | Value                                                                                                                                              |
| ------------------ | -------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------- |
| Host, port         | `smtp.host`, `smtp.port`         | Your SMTP server, such as port `587`.                                                                                                              |
| Username, password | `smtp.username`, `smtp.password` | Optional. Leave both empty for a relay that needs none. A password needs a username, and saving with the username empty removes a stored password. |
| Security           | `smtp.security`                  | STARTTLS (the default), TLS, or none.                                                                                                              |

With a username and password and security set to none, a server that offers only the PLAIN or LOGIN sign-in methods gets an error asking you to choose STARTTLS or TLS: EmailAuthn never sends a password in the clear. Each send gives up after 15 seconds.

Changing the host, the port, or the security needs the password again, entered in the same save: the stored one is never sent to a different server.

SMTP has no delivery events. EmailAuthn knows whether your server accepted the message and nothing after that, so bounces are not recorded and no address is suppressed automatically. Use one of the API providers when you want that.

## Delivery events

With the webhook connected, each email's status in the email log moves forward as the provider reports: **Sent**, then **Delivered**, **Bounced**, or **Complained**. A status never moves back. Each report also becomes an event, `email.delivered`, `email.bounced`, or `email.complained`, which a [webhook endpoint](emailauthn://docs/integrate/webhooks.md) can subscribe to.

Each message carries its own reference, the `X-Message-Ref` header and `message_ref` in the provider's metadata, so a report finds its email even when it arrives before the provider's answer to the send.

The webhook URL carries a random token that identifies the project. It routes an event and proves nothing: EmailAuthn accepts an event only when the provider's own proof checks out, and answers anything else `403` without applying it. A provider with nothing entered for its webhook still sends; it just records no delivery events.

| Provider   | An event is accepted when                                                   | With nothing entered                                        |
| ---------- | --------------------------------------------------------------------------- | ----------------------------------------------------------- |
| Resend     | its signature verifies with the webhook signing secret                      | every event is refused                                      |
| Amazon SES | it comes from the SNS topic ARN you entered, and its SNS signature verifies | every event is refused, subscription confirmations included |
| Mailgun    | its signature verifies with the webhook signing key                         | every event is refused                                      |
| SendGrid   | its signature verifies with the webhook verification key                    | every event is refused                                      |
| Postmark   | its HTTP Basic credentials match the webhook username and password          | every event is refused                                      |
| SMTP       | no events                                                                   |                                                             |

**Rotating the webhook URL.** An admin can replace the URL's token, in the **Delivery tracking** section or with `EmailProviderService.RotateEmailProviderWebhookToken`. The old URL stops working at once, so paste the new one into your provider straight away; events sent to the old URL in between are lost. Rotating keeps every other setting, writes an `email_provider.updated` event, and changes the provider's `etag`. Through the API, pass the provider's `etag` to rotate only the version you read, and a `requestId` to make a retry safe.

## Suppressions

A project keeps a suppression list: addresses it will not email again. EmailAuthn adds an address when the provider reports a permanent bounce or a spam complaint:

| Provider   | Counted as permanent                                                                                                                         |
| ---------- | -------------------------------------------------------------------------------------------------------------------------------------------- |
| Resend     | A bounce of type `Permanent`, a complaint, and `email.suppressed`.                                                                           |
| Amazon SES | A `Permanent` bounce, and a complaint other than `not-spam` feedback.                                                                        |
| Mailgun    | A permanent failure caused by a bounce, a hard bounce, or a Mailgun suppression, and a complaint.                                            |
| SendGrid   | A bounce other than a block (type `blocked`), and a spam report. A dropped message is recorded as bounced and does not suppress the address. |
| Postmark   | A hard bounce, a bad address, a deactivated address, any bounce that left the address inactive, and a spam complaint.                        |

The **Suppression list** is on the **Email provider** page. Every member can read it; an admin can add an address by hand or remove one. Through the management API, `EmailMessageService` lists, creates, and deletes suppressions.

When a flow would email a suppressed address:

- a secret key gets `EMAIL_SUPPRESSED`,
- a publishable key or a user's access token gets an [inert flow](emailauthn://docs/concepts/flows.md): the same answer as any other, with nothing sent.

[Security notices](emailauthn://docs/security/notices.md) skip a suppressed address too. Sending again to an address that hard-bounced damages your domain's reputation, which is why the list exists. Remove an address once you know the mailbox works again.

## In local mode

In [local mode](emailauthn://docs/self-hosting/quickstart.md) nothing is sent, even from a project with a provider. You can still save a provider and its settings are still checked, but every email is captured in the email log. A test email is captured there as `[Test] …` and does not mark the provider as verified, since nothing proved it sends.

## Events

| Change                      | Event                                                           |
| --------------------------- | --------------------------------------------------------------- |
| Set or replace the provider | `email_provider.updated`                                        |
| Rotate the webhook URL      | `email_provider.updated`, with `change` `webhook_token_rotated` |
| Remove the provider         | `email_provider.deleted`                                        |
| Send a test email           | `email_provider.tested`                                         |
| Add or remove a suppression | `suppression.created`, `suppression.deleted`                    |

Once the provider is connected, the [sending-domain check](emailauthn://docs/manage/sending-domain.md) on the same page reports whether your domain's DNS records are in order.
