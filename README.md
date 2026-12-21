# EmailAuthn

A self-hosted identity provider for apps that require user emails. Users sign in with an email code, a magic link, a
password, a passkey, or a social provider, and your own PostgreSQL holds them.

[Website](https://emailauthn.com) · [Quickstart](https://emailauthn.com/docs/self-hosting/quickstart) ·
[Docs](https://emailauthn.com/docs) · [Pricing](https://emailauthn.com/pricing) ·
[Support](https://emailauthn.com/support) · [License](LICENSE.md)

## What it is

- **Self-hosted**: one Docker image, [`micahparks/emailauthn:1.0.0`](https://hub.docker.com/r/micahparks/emailauthn),
  or one [Linux binary](https://github.com/MicahParks/emailauthn/releases), beside your PostgreSQL 18. The
  [quickstart](https://emailauthn.com/docs/self-hosting/quickstart) runs it on your machine, and
  [Deploy](https://emailauthn.com/docs/deploy) covers Docker Compose, Linux with systemd, Helm, Kustomize, and more.
- **Sign-in**: [email codes and magic links](https://emailauthn.com/docs/sign-in/email), and
  [passwords](https://emailauthn.com/docs/sign-in/passwords), [passkeys](https://emailauthn.com/docs/sign-in/passkeys),
  [social providers](https://emailauthn.com/docs/sign-in/social), and [MFA](https://emailauthn.com/docs/sign-in/mfa)
  when you turn them on. Email goes out through your own provider and sending domain.
- **Integration**: [drop-in components](https://emailauthn.com/docs/integrate/components) for a web page,
  [seven SDKs](https://emailauthn.com/docs/sdks) for a backend or mobile app, or
  [OpenID Connect](https://emailauthn.com/docs/integrate/openid-connect).
- **Management**: a [dashboard](https://emailauthn.com/docs/manage/dashboard), a
  [management API](https://emailauthn.com/docs/manage/management-api), and an
  [MCP server](https://emailauthn.com/docs/manage/mcp) for your AI agent.
- **Network**: it sends no telemetry and never calls emailauthn.com. It works
  [air-gapped](https://emailauthn.com/docs/self-hosting/air-gapped): a license key is verified on your server.

## License

EmailAuthn is source-available, not open source. It's free if you are covered by one of these licenses:

- **[Hypoxia Community License 1.0.0](LICENSES/LicenseRef-Hypoxia-Community-1.0.0.md)**: personal use with no
  commercial purpose; charities, schools, public research, public safety and health organizations, environmental
  groups, and government, at any size; and companies with fewer than 100 employees and contractors and less than
  1,000,000 USD (2019, adjusted for inflation) in revenue in the prior tax year, counting the organizations they
  control, are controlled by, or share control with.
- **[PolyForm Free Trial License 1.0.0](LICENSES/LicenseRef-PolyForm-Free-Trial-1.0.0.md)**: evaluating it, for up to
  31 days.

Any other use needs a [license key from emailauthn.com](https://emailauthn.com/pricing). A key never expires and
includes a year of updates, and grants the
[Hypoxia Commercial License 1.0.0](LICENSES/LicenseRef-Hypoxia-Commercial-1.0.0.md).

The builds Hypoxia distributes, the Docker image and the Linux binaries, are also covered by the
[Hypoxia Builds License 1.0.0](LICENSES/LicenseRef-Hypoxia-Builds-1.0.0.md). It lets you install, run, and copy them,
but not modify them. To make changes, modify the source code and build EmailAuthn yourself. The SDKs and the API
schemas are Apache-2.0. See [`LICENSE.md`](LICENSE.md) for details; the license texts themselves are what govern.

## Contributing

- **Bugs and ideas**: open an issue or write to [emailauthn.com/support](https://emailauthn.com/support).
- **Pull requests** are welcome. Before your first is merged, sign the Hypoxia Contributor License Agreement
  ([`CLA.md`](CLA.md)) through [CLA Assistant](https://cla-assistant.io/MicahParks/emailauthn), which also asks in the
  pull request: you keep the copyright in your work, and Hypoxia may ship it under EmailAuthn's licenses, free and
  paid.
- **Building from source** needs your own **Font Awesome Pro** and **Web Awesome Pro** subscriptions: their license
  keeps their files out of this repository.

[`CONTRIBUTING.md`](CONTRIBUTING.md) has the steps for a pull request, and [`DEVELOPMENT.md`](DEVELOPMENT.md) covers
building, running, and testing EmailAuthn.

## Security

Report a vulnerability privately, through
[private vulnerability reporting](https://github.com/MicahParks/emailauthn/security/advisories/new) or to
support@hypoxia.dev, never in a public issue ([`SECURITY.md`](SECURITY.md)).
