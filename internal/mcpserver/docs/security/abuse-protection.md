# Abuse protection

A sign-in form sends email to whatever address is typed into it, and checks whatever password or code is typed into it. Each project has rules that refuse abuse of both: rules on the emails a flow sends, and limits on wrong guesses. Every one has a default, so a new project is protected before you change anything.

| Protection                                                                  | Default                                                       | Refusal                              |
| --------------------------------------------------------------------------- | ------------------------------------------------------------- | ------------------------------------ |
| [Allowed email domains](#email-domains)                                     | None, so any domain may sign in.                              | `EMAIL_NOT_ALLOWED`                  |
| [Blocked email domains](#email-domains)                                     | None.                                                         | `EMAIL_NOT_ALLOWED`                  |
| [Block disposable addresses](#email-domains)                                | Off.                                                          | `EMAIL_NOT_ALLOWED`                  |
| [CAPTCHA](#captcha) for browser callers                                     | None.                                                         | `CAPTCHA_REQUIRED`, `CAPTCHA_FAILED` |
| [Emails per address, per hour](#hourly-email-limits)                        | 5                                                             | `RATE_LIMITED`                       |
| [Emails per IP address, per hour](#hourly-email-limits)                     | 30                                                            | `RATE_LIMITED`                       |
| [Lockout after wrong guesses](#lockouts-after-wrong-guesses), per method    | 5 free failures, then growing waits, and a hard limit at 100. | `TOO_MANY_ATTEMPTS`                  |
| [Failed sign-ins per IP address, per hour](#failed-attempts-per-ip-address) | 100                                                           | `RATE_LIMITED`                       |

The rules are on the project's **Abuse rules** page. Every member can read them; an admin or owner can change them. Through the management API they are `AbuseRulesService.GetAbuseRules`, `UpdateAbuseRules`, and `ResetAbuseRules`, which puts every rule back to its default, as **Reset abuse rules** at the bottom of the page does. Each change and each reset writes `abuse_rules.updated`.

## The rules on sign-in emails

The email rules run before every email a flow sends: for secret keys, publishable keys, and the hosted sign-in page, whether the project sends its email or captures it. They run in this order and stop at the first refusal:

1. [Email domains](#email-domains).
2. [CAPTCHA](#captcha), for browser callers, once per flow and address.
3. [Hourly email limits](#hourly-email-limits), per IP address, then per address.

A refusal writes `sign_in.blocked` with its reason. The rules run the same way for an address with no account, so a refusal says nothing about whether the address has one.

### Email domains

- **Allowed domains.** When the list has any entry, only addresses at those domains are emailed. Use it for an internal tool: allow `example.com` and nothing else can sign in.
- **Blocked domains.** Addresses at these domains are refused.
- **Block disposable addresses.** Refuses addresses at about 10,000 known throwaway-mailbox domains. The list ships inside EmailAuthn; nothing is looked up over the network.

A rule for a domain covers its subdomains: `example.com` also matches `mail.example.com`. Each list holds up to 200 domains. Domains are lowercased, a leading `@` or trailing dot is dropped, and an internationalized name is stored in its ASCII form, so `bücher.de` becomes `xn--bcher-kva.de` and matches addresses written either way. A group's auto-join domains are read the same way.

### CAPTCHA

A publishable key is public, so a script can start flows with it. A CAPTCHA makes each of those flows prove that a person is present. It applies to **browser callers**: flows started with a publishable key or a user's access token, or on the hosted sign-in page. A secret key is never asked for one.

1. Create a site with Cloudflare Turnstile, Google reCAPTCHA, or hCaptcha.
2. On the **Abuse rules** page, choose the **Provider** and enter its **Site key** and **Secret key**. The secret is stored encrypted and never shown again. Changing the provider needs the new provider's secret in the same save (`captcha_secret` in the mask through the API), or it is refused: the stored secret is never sent to another provider. Choosing no provider deletes the secret.
3. Render the provider's widget in your sign-in page with the site key, which [`GetProjectConfig`](emailauthn://docs/reference/project-config-service.md) returns. Send the widget's response as `captchaToken`. The hosted sign-in page and the [drop-in components](emailauthn://docs/integrate/components.md) show the widget themselves.

The instance checks the token with the provider once per flow: on the first step that sends an email or checks a password. After that the flow does not ask again, unless a `restart` moves it to another address. A flow's `captchaRequired` says whether it still needs one. A missing token fails with `CAPTCHA_REQUIRED` and a rejected one with `CAPTCHA_FAILED`.

- A social sign-in counts as passed, because the provider stands for the person.
- A passkey needs no CAPTCHA.
- A refused CAPTCHA writes `sign_in.blocked`. On `AdvanceFlow`, its `detail.factor` is `email` or `password`.

The token check is the one request a project's abuse rules make outside the instance: to the provider's verification endpoint, with the secret, the token, and the user's IP address.

### The dashboard's own CAPTCHA

The dashboard's sign-in is configured by the instance, not by a project. To require a CAPTCHA there, set all three:

```bash
EMAILAUTHN_CAPTCHA_PROVIDER=turnstile
EMAILAUTHN_CAPTCHA_SITE_KEY=0x4AAAAAAAexample
EMAILAUTHN_CAPTCHA_SECRET=0x4AAAAAAAexample-secret
```

`EMAILAUTHN_CAPTCHA_PROVIDER` is `turnstile`, `recaptcha`, or `hcaptcha`, and the server refuses to start with a provider but no site key or secret. `EMAILAUTHN_CAPTCHA_SECRET` is a secret: `EMAILAUTHN_CAPTCHA_SECRET_FILE` reads it from a file. The dashboard asks for the CAPTCHA once per sign-in: when it starts with an email, or on the first step that sends an email or checks a password, and again after the sign-in restarts with another address. See [Configuration](emailauthn://docs/self-hosting/configuration.md#every-setting).

### Hourly email limits

Two counters bound how many sign-in emails a project sends in an hour.

- **Per address**, 5 by default. Counts emails to one address. It limits how many emails a stranger can make you send to someone, and how many codes can be guessed: with the defaults, 5 emails of 5 attempts each.
- **Per IP address**, 30 by default. Counts emails requested from one IP address, across every address. It keeps one client from requesting codes for many addresses. An IPv6 address counts by its /64 network, the block one host or home connection is usually given, so rotating through addresses in it does not get past the limit.

On the **Abuse rules** page they are **Challenges per address, per hour** and **Challenges per IP address, per hour**; in the API, `challengesPerEmailPerHour` and `challengesPerIpPerHour`. Each is 1 to 10,000, or 0 to turn it off: that limit then counts nothing and refuses nothing. The page asks you to confirm before it saves a limit of 0, and marks it **Disabled**. The window is the clock hour in UTC, not a sliding sixty minutes: counters start again at the top of each hour. The email that would go over either limit fails with `RATE_LIMITED`, and its `RetryInfo` gives the time until the top of the hour. A refused email counts toward neither limit, so requests refused for their IP address never use up an address's limit.

The IP address is the connection's for a browser caller. For a secret key it is the `endUserIpAddress` you forward, and **none if you forward none**: the per-IP limit then does not apply to that call, and only the per-address limit protects the inbox. Forward `endUserIpAddress` on every flow call your backend makes for a user.

## Lockouts after wrong guesses

Every method a user proves with a secret they type has its own counter of wrong guesses:

| Method                 | Counted for                                            |
| ---------------------- | ------------------------------------------------------ |
| Password               | The address entered, whether or not it has an account. |
| Authenticator app code | The user.                                              |
| Recovery code          | The user.                                              |

The first 5 wrong guesses cost nothing. Each wrong guess after that locks the method for a while: 30 seconds after the sixth, then 1, 2, 4, and 8 minutes, and 15 minutes after each one from the eleventh on. Each lock writes `sign_in.locked` with the count and when it ends.

While a method is locked, an attempt fails with `TOO_MANY_ATTEMPTS` and a `RetryInfo` that gives the wait. It is not checked and not counted, so guessing during a lock gains nothing. Guesses sent at the same time, from many flows, are answered as if sent one after another: a guess that another one locked out while it was being checked also fails with `TOO_MANY_ATTEMPTS`, right or wrong. The other methods still work: a user locked out of their password can still sign in with an email code or a passkey. A right guess clears the counter, and a counter below the hard limit is forgotten after a day with no wrong guess.

**The hard limit is 100 wrong guesses.** At 100, the method stays locked until it is reset, and `TOO_MANY_ATTEMPTS` comes with no `RetryInfo`. It is reset by:

- **Password**: a sign-in with an email code or link for that address, a new password through a password reset, a new password set by a secret key or an admin, or an admin's credential reset of the password.
- **Authenticator app**: confirming a new authenticator app, or removing it.
- **Recovery codes**: a new set of codes, or deleting them: by an admin's credential reset, or when the user's last authenticator app or passkey is removed.

Email codes are bounded differently: each email allows 5 wrong codes by default, set from 3 to 10 as **Wrong codes allowed** in the project's **Settings**, and a flow allows 10 failed submissions in all. A passkey cannot be guessed, so it has no counter.

## Failed attempts per IP address

The lockouts count guesses at one account. An attacker who tries one common password on many accounts makes one guess at each, so a second counter adds up every failed proof from one IP address across the whole project: wrong passwords, email codes, authenticator app codes, recovery codes, and refused passkeys, in flows and in `PasswordService.ChangePassword`.

When an IP address reaches the limit, 100 by default and 1 to 10,000, or 0 to turn it off, every proof it submits fails with `RATE_LIMITED` until the top of the hour, and its `RetryInfo` gives the wait. An IPv6 address counts by its /64, as for the [hourly email limits](#hourly-email-limits). Proofs sent at the same time count as if sent one after another, so a burst cannot pass the limit: a proof being checked when others reach it fails with `RATE_LIMITED` too. The limit is **Failed sign-ins per IP address, per hour** on the **Abuse rules** page and `failedSignInsPerIpPerHour` in the API.

Proofs are refused without being checked, right guesses included.

The address is found the same way as for the [hourly email limits](#hourly-email-limits): a secret-key call that forwards no `endUserIpAddress` is neither counted nor limited here, and only the [lockouts](#lockouts-after-wrong-guesses) slow guessing. Forward `endUserIpAddress` so a guesser is limited across every address they try.

In a flow, each proof refused at the limit writes `sign_in.blocked` with `reason` `rate_limited` and the refused step in `detail.factor`, and the failed proofs before it each wrote `sign_in.failed`. A proof of the same burst as the ones that reached the limit is refused without an event of its own. `ChangePassword` refuses and counts the same way, but writes neither event.

## Every rate limit gives a wait

A `RATE_LIMITED` error always carries a `google.rpc.RetryInfo` detail whose `retryDelay` is how long to wait. It comes from three places:

| Source                                                                | Wait                        |
| --------------------------------------------------------------------- | --------------------------- |
| An [hourly email limit](#hourly-email-limits)                         | Until the top of the hour.  |
| The [failed attempts per IP address](#failed-attempts-per-ip-address) | Until the top of the hour.  |
| A flow's 30-second wait between emails                                | The rest of the 30 seconds. |

The SDKs retry a short wait on their own, and return a long one to your code. Tell the person to try again later rather than retrying in a loop. [Errors](emailauthn://docs/reference/errors.md#handling-errors) shows the shape.

## Other protections

These are not abuse rules, but they work alongside them.

- **Inert flows.** A browser caller cannot learn whether an address has an account, is blocked, or has bounced: a flow for such an address is created inert, answered like any other, and sends no email. See [Sign-in flows](emailauthn://docs/concepts/flows.md).
- **Expiry.** An email's code and link last 10 minutes by default, from 1 to 60 as **Code and link lifetime** in the project's **Settings**, and a flow lasts 30 minutes.
- **Code length.** 6 digits by default, up to 10, as **Code length** in the project's **Settings**.
- **Resend wait.** A flow sends a new email at most once every 30 seconds.
- **Suppressions.** An address that bounced permanently or complained gets no email at all from the project. See [Email providers](emailauthn://docs/manage/email-providers.md).
- **Breached passwords.** With the sign-in policy's breach check on, a password found in known breaches is refused when it is set, and one found breached at sign-in must be replaced. See [Passwords](emailauthn://docs/sign-in/passwords.md).

## Behind a proxy

Every IP-based limit needs the client's real address. Behind a reverse proxy or a load balancer, every connection comes from the proxy, so every user would share one count. Set `EMAILAUTHN_CLIENT_IP_HEADER` to the header your proxy puts the client's address in:

```bash
EMAILAUTHN_CLIENT_IP_HEADER=X-Forwarded-For
```

- The instance takes the **rightmost** address in the header, the one your proxy added. With two proxies in a row, that is the first proxy's address; name a header the outer proxy sets alone instead, such as `CF-Connecting-IP` behind Cloudflare.
- A header missing or holding no address falls back to the connection's address.
- Set it only when every request reaches the instance through the proxy. A client that can reach the instance directly can put any address in the header.

See [Reverse proxy](emailauthn://docs/self-hosting/reverse-proxy.md) for each proxy's header.

## Watching for abuse

Every refusal and lockout is in the [security log](emailauthn://docs/security/security-log.md). On the project's **Security** page, set **Event** to:

- **Sign-in blocked** (`sign_in.blocked`) for emails the rules refused, CAPTCHAs refused at the password step, and proofs refused for an IP address over its limit, with the reason, the address, and the IP address.
- **Sign-in locked** (`sign_in.locked`) for methods locked by wrong guesses, with the count.
- **Sign-in failed** (`sign_in.failed`) for every wrong guess, with the method.

Then use **More filters** and its **IP address** to narrow to one IP address, or **Address** to one account. Many failures from one IP address across many addresses is password spraying; many failures at one address from many IP addresses is a targeted guess.

To be told as it happens, subscribe a [webhook](emailauthn://docs/integrate/webhooks.md) to those types, or stream every event to your own tools; see [Export and stream events](emailauthn://docs/security/export-and-streaming.md).
