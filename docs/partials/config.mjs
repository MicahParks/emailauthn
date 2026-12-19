export const configNotes = {
  EMAILAUTHN_PUBLIC_URL: {
    description:
      'Where browsers and SDKs reach the instance, as `https://host` with no path. The API is this plus `/api`, and it is part of every project\'s token issuer and OpenID Connect endpoints, the dashboard\'s sign-in links, and logo URLs. Every replica must use the same value, or one replica refuses the tokens another signed.',
  },
  EMAILAUTHN_ADMINS: {
    description:
      'The instance admins: email addresses, separated by commas. Each may always sign in to the dashboard, and only this list makes an account an instance admin; it is applied at every start. In local mode, unset is `admin@example.com`. See [First sign-in](/docs/self-hosting/first-sign-in).',
  },
  EMAILAUTHN_DATABASE_URL: {
    description:
      'A PostgreSQL connection URL: `postgres://user:password@host:5432/database`.',
  },
  EMAILAUTHN_ENCRYPTION_KEYS: {
    description:
      'The keys that encrypt the secrets in the database, separated by commas, the current one first. A key is 32 bytes of base64, such as `openssl rand -base64 32` prints, alone or as `id:key`. In local mode, unset is a built-in key that protects nothing. See [Encryption keys](/docs/self-hosting/encryption-keys).',
  },
  EMAILAUTHN_MODE: {
    description:
      '`local` runs [local mode](/docs/self-hosting/quickstart#local-mode): every email is written to the log and none is sent, for trying EmailAuthn on your own machine. It needs a public URL on `localhost`, a `*.localhost` name, or a loopback address. Leave it unset for an instance that sends email.',
  },
  EMAILAUTHN_LICENSE_FREE: {
    description:
      'A free license: `community` or `free-trial`, for whoever it covers. Outside local mode, this or a license key is required. See [Licenses](/docs/self-hosting/licenses#who-needs-a-license).',
  },
  EMAILAUTHN_LICENSE_TRIAL_START: {
    description:
      'The date Free Trial started, in UTC, such as `2026-11-19`. Required with `free-trial`, which covers 31 days from it.',
  },
  EMAILAUTHN_LICENSE_KEY: {
    description:
      'A license key bought at emailauthn.com, which grants the Hypoxia Commercial License. It wins over a free license. A key that does not verify stops the server at start. See [Licenses](/docs/self-hosting/licenses).',
  },
  EMAILAUTHN_SYSTEM_EMAIL_KIND: {
    description:
      'How the dashboard sends its own email (sign-in codes, invitations): `smtp`, `resend`, `ses`, `mailgun`, `sendgrid`, or `postmark`. Required outside local mode.',
  },
  EMAILAUTHN_SYSTEM_EMAIL_FROM_ADDRESS: {
    description: "The from address of the dashboard's email. Required with a kind.",
  },
  EMAILAUTHN_SYSTEM_EMAIL_FROM_NAME: { description: 'The from name.' },
  EMAILAUTHN_SYSTEM_EMAIL_REPLY_TO: { description: 'A reply-to address.' },
  EMAILAUTHN_SYSTEM_EMAIL_SMTP_HOST: { description: 'For `smtp`.' },
  EMAILAUTHN_SYSTEM_EMAIL_SMTP_PORT: { description: 'For `smtp`: 1 to 65535.' },
  EMAILAUTHN_SYSTEM_EMAIL_SMTP_USERNAME: { description: 'For `smtp`. Optional.' },
  EMAILAUTHN_SYSTEM_EMAIL_SMTP_PASSWORD: { description: 'For `smtp`. Optional.' },
  EMAILAUTHN_SYSTEM_EMAIL_SMTP_SECURITY: {
    description: 'For `smtp`: `starttls`, `tls`, or `none`.',
  },
  EMAILAUTHN_SYSTEM_EMAIL_RESEND_API_KEY: { description: 'For `resend`.' },
  EMAILAUTHN_SYSTEM_EMAIL_SES_REGION: { description: 'For `ses`.' },
  EMAILAUTHN_SYSTEM_EMAIL_SES_ACCESS_KEY_ID: {
    description:
      "For `ses`. Leave both keys unset to use the default AWS credential chain (environment, shared config, instance role). Only the system email can: a project's own SES provider needs its own keys.",
  },
  EMAILAUTHN_SYSTEM_EMAIL_SES_SECRET_ACCESS_KEY: { description: 'For `ses`.' },
  EMAILAUTHN_SYSTEM_EMAIL_SES_CONFIGURATION_SET: { description: 'For `ses`. Optional.' },
  EMAILAUTHN_SYSTEM_EMAIL_MAILGUN_API_KEY: { description: 'For `mailgun`.' },
  EMAILAUTHN_SYSTEM_EMAIL_MAILGUN_DOMAIN: { description: 'For `mailgun`.' },
  EMAILAUTHN_SYSTEM_EMAIL_MAILGUN_REGION: { description: 'For `mailgun`: `us` or `eu`.' },
  EMAILAUTHN_SYSTEM_EMAIL_SENDGRID_API_KEY: { description: 'For `sendgrid`.' },
  EMAILAUTHN_SYSTEM_EMAIL_POSTMARK_SERVER_TOKEN: { description: 'For `postmark`.' },
  EMAILAUTHN_SYSTEM_EMAIL_POSTMARK_MESSAGE_STREAM: { description: 'For `postmark`.' },
  EMAILAUTHN_CAPTCHA_PROVIDER: {
    description:
      "A CAPTCHA on the dashboard's own sign-in page: `turnstile`, `recaptcha`, or `hcaptcha`. This is not the per-project CAPTCHA for your users, which is set in the dashboard.",
  },
  EMAILAUTHN_CAPTCHA_SITE_KEY: { description: 'The site key for that provider.' },
  EMAILAUTHN_CAPTCHA_SECRET: { description: 'The secret key for that provider.' },
  EMAILAUTHN_CLIENT_IP_HEADER: {
    description:
      "The header your reverse proxy sets with the client's address, such as `X-Forwarded-For`. The rightmost address in it is used. Unset uses the connection's address.",
  },
  EMAILAUTHN_METRICS_TOKEN: {
    description:
      'A bearer token that unlocks [`/api/metrics`](/docs/self-hosting/metrics#prometheus-metrics). Unset disables the endpoint.',
  },
  EMAILAUTHN_BOOTSTRAP_TOKEN_SHA256: {
    description:
      "The SHA-256, in hex, of a [bootstrap token](/docs/self-hosting/bootstrap-token), as `emailauthn token generate` prints it beside the token. Not a secret. While it is set, the token acts as an instance admin through the management API only, so a script or Terraform can create the first projects, keys, and invitations before anyone signs in. Unset it once an instance admin has signed in.",
  },
  EMAILAUTHN_MCP_ENABLED: {
    description:
      "`true` serves the [MCP server](/docs/manage/mcp) at `/mcp`, so coding agents can connect as a dashboard account. The dashboard's Instance page shows whether it is on.",
  },
  EMAILAUTHN_MCP_ALLOW_PRIVATE_CLIENTS: {
    description:
      "Lets the [MCP server](/docs/manage/mcp) fetch an agent's metadata document and keys from a private address, for an agent platform inside your network. Anyone who can reach the server can make it fetch a URL they name, so leave it off unless you need it.",
  },
  EMAILAUTHN_ADMIN_MFA: {
    description:
      "A second factor at dashboard sign-in: `off`; `optional`, where an account that has an authenticator app is asked for a code from it; or `required`, where every account sets up an authenticator app at its next sign-in and is given recovery codes. Applied at every start. See [First sign-in](/docs/self-hosting/first-sign-in#passwords-and-a-second-factor).",
  },
  EMAILAUTHN_ADMIN_PASSWORD: {
    description:
      '`true` lets dashboard accounts sign in with a password as well as an emailed code. An account gets a password by resetting it from the sign-in page. Applied at every start.',
  },
  EMAILAUTHN_SOCIAL_ALLOW_PRIVATE_ISSUERS: {
    description:
      'Lets a [generic OpenID Connect](/docs/sign-in/social/oidc) or self-managed GitLab sign-in provider live at an address that is not public (private, loopback, link-local, shared, or another special-purpose range), and over `http://`. Off, its discovery document, token endpoint, keys, and issuer must be public and `https`. Anyone who can add a sign-in provider to a project can make the server fetch a URL they name, so leave it off unless your identity provider is inside your network.',
  },
  EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_URL: {
    description:
      'Sends every security event of every project, and of the instance, to this URL as a signed POST, for a SIEM or log pipeline. A failed delivery is retried on the same schedule as a project\'s webhooks, so events can arrive out of order. See [Export and stream events](/docs/security/export-and-streaming).',
  },
  EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_SECRET: {
    description:
      'The secret that signs each delivery to the security event webhook, at least 32 characters, such as `openssl rand -hex 32` prints. Required with the webhook URL, and refused without it.',
  },
  EMAILAUTHN_SECURITY_EVENTS_STDOUT: {
    description:
      '`true` writes every security event to standard output as one JSON line with the message `security_event`, beside the server log, for a log collector to pick up. Each replica writes the events it recorded.',
  },
  EMAILAUTHN_SECURITY_EVENT_RETENTION_DAYS: {
    description:
      'How many days security events are kept, from 30 to 36500. Older events are deleted as they pass it; export or stream them first if you keep them longer.',
  },
  EMAILAUTHN_LISTEN: {
    description: 'The address the server listens on, such as `127.0.0.1:8080`. `emailauthn healthcheck` reads it too.',
  },
  EMAILAUTHN_LOG_LEVEL: {
    description: '`debug`, `info`, `warn`, or `error`.',
  },
  EMAILAUTHN_LOG_FORMAT: {
    description: '`json`, or `text` for reading in a terminal.',
  },
  EMAILAUTHN_DATABASE_MAX_CONNS: {
    description: 'The most connections the server opens to PostgreSQL.',
  },
  EMAILAUTHN_SHUTDOWN_GRACE: {
    description:
      'How long requests in flight, then the sign-in emails they left to send, get to finish on shutdown, as a duration such as `30s`.',
  },
}
