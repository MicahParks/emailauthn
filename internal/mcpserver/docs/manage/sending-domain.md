# Sending domain

A sign-in email that lands in spam is a failed sign-in. The sending-domain check looks up the DNS records of the domain in your project's from address, says what each one means for delivery, and tells you what to change.

## Run the check

Open the project's **Email provider** page and select **Check DNS** under **Sending-domain health**. Through the management API, call `DomainCheckService.RunDomainCheck`; `GetDomainCheck` reads the last result. Running it takes the developer role, and every member can read the result.

The check needs an email provider, whose from address names the domain. Without one it fails with `EMAIL_PROVIDER_NOT_CONFIGURED`.

EmailAuthn looks up four records and reports a finding for each:

| Status  | Meaning                                                    |
| ------- | ---------------------------------------------------------- |
| Pass    | The record is in place and sound.                          |
| Warn    | Mail will flow, but the setup is weaker than it should be. |
| Fail    | Receivers are likely to reject or distrust your mail.      |
| Unknown | The DNS lookup itself failed. Run the check again.         |

Each finding shows the name that was queried, the record that was found, what the status means, and what to change. The last result is kept with the project. When you change the from address to another domain, or switch providers, the page asks you to check again, since the old result expected other records. DNS changes can take a while to be visible.

The check reads public DNS. It sends no email and does not contact your provider.

## DKIM

DKIM signs each message with a key published in DNS, at `{selector}._domainkey.{your domain}`.

EmailAuthn looks for a key at the selectors your provider usually uses:

| Provider             | Selectors tried                                     |
| -------------------- | --------------------------------------------------- |
| Resend               | `resend`                                            |
| Mailgun              | `k1`, `mx`, `smtp`, `pic`, `mailo`                  |
| SendGrid             | `s1`, `s2`                                          |
| SMTP                 | `default`, `selector1`, `selector2`, `google`, `k1` |
| Amazon SES, Postmark | none; their selectors are unique to your account    |

If your key is under another selector, which is always the case for SES and Postmark, enter it under **Extra DKIM selectors** and check again. Your provider's domain settings show the selector. You can add up to 10, each one DNS label such as `s1`, at most 63 characters. Through the API, they are `dkimSelectors`.

| Result | Meaning                                                                                                        |
| ------ | -------------------------------------------------------------------------------------------------------------- |
| Pass   | A key is published at one of the selectors.                                                                    |
| Warn   | No key was found at the selectors tried. Add the DKIM records your provider gives you, or enter your selector. |
| Fail   | A key is published with an empty `p=` value, which means it was revoked. Publish the current key.              |

## SPF

SPF lists the servers allowed to send for a domain, in one TXT record that starts with `v=spf1`. EmailAuthn reads it at your domain, or at `send.{your domain}` for Resend, which sends with a return path on that subdomain.

To pass, the record must name your provider:

| Provider   | The record names                                                                                                                       |
| ---------- | -------------------------------------------------------------------------------------------------------------------------------------- |
| Resend     | `amazonses.com`. A `send.` host that is a CNAME to Resend's `rmta.net` passes whatever it lists, because Resend publishes that record. |
| Amazon SES | `amazonses.com`                                                                                                                        |
| Mailgun    | `mailgun.org`                                                                                                                          |
| SendGrid   | `sendgrid.net`                                                                                                                         |
| Postmark   | `mtasv.net`                                                                                                                            |
| SMTP       | anything; one sound record passes                                                                                                      |

| Result | Meaning                                                                                                                                             |
| ------ | --------------------------------------------------------------------------------------------------------------------------------------------------- |
| Pass   | One SPF record, and it names your provider.                                                                                                         |
| Warn   | No SPF record. Mail can still pass DMARC on DKIM alone, but add the record your provider gives you.                                                 |
| Warn   | The record does not mention your provider. This is fine if the provider sends with a return path on its own subdomain; otherwise add its `include`. |
| Fail   | More than one SPF record. Receivers treat that as a permanent error. Merge them into one.                                                           |
| Fail   | The record ends in `+all`, which authorizes every server on the internet. End it with `~all` or `-all`.                                             |

## DMARC

DMARC tells receivers what to do with mail that fails SPF and DKIM. It is a TXT record at `_dmarc.{your domain}`; when a subdomain has none, EmailAuthn looks at its parent domains, as receivers do.

| Result | Meaning                                                                                                                                                |
| ------ | ------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Pass   | A policy of `p=quarantine` or `p=reject`.                                                                                                              |
| Warn   | `p=none`: receivers report failures but still deliver spoofed mail. Move to `quarantine`, then `reject`, once the reports show your real mail passing. |
| Fail   | No DMARC record. Gmail and Yahoo require one from bulk senders, and without it anyone can spoof the domain.                                            |
| Fail   | More than one DMARC record, which makes receivers ignore DMARC entirely, or a record with no valid `p=` policy.                                        |

A record to start from, which only asks for reports:

```text
_dmarc.example.com.  TXT  "v=DMARC1; p=none; rua=mailto:dmarc@example.com"
```

## MX

| Result | Meaning                                                                                                                                                 |
| ------ | ------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Pass   | The domain has an MX record and can receive mail.                                                                                                       |
| Warn   | No MX record. The domain cannot receive replies, and some receivers distrust a sender that cannot receive. Add one, or send from a domain that has one. |

## A sound setup

Aim for a pass on DKIM and DMARC, and a pass or an explained warning on SPF. Then send a [test email](emailauthn://docs/manage/email-providers.md#how-it-fits-together) from the same page and look at the message's headers in your own inbox: the receiver records its own SPF, DKIM, and DMARC verdicts there.

A coding agent connected to the [MCP server](emailauthn://docs/manage/mcp.md) can read the last check with `get_domain_check` and run a new one with `run_domain_check`.
