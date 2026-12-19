# Contributing

Pull requests are welcome. To report a bug or request a feature, open an issue or write to
[emailauthn.com/support](https://emailauthn.com/support). Report a vulnerability privately, as
[`SECURITY.md`](SECURITY.md) says.

## The Contributor License Agreement

EmailAuthn's source is offered under the Hypoxia Community License and the PolyForm Free Trial License, and also sold
under the Hypoxia Commercial License, so Hypoxia needs the right to license what you contribute under all of them.
Before your first pull request is merged, sign the [Hypoxia Contributor License Agreement 1.0.0](CLA.md) through
[CLA Assistant](https://cla-assistant.io/MicahParks/emailauthn), which also asks in the pull request; you sign with
your GitHub account.

- You keep the copyright in your work.
- One signature covers every contribution to every Hypoxia project.
- If your employer has rights in your work, get its permission before you sign.

## Pull requests

- One change per pull request, saying what it changes and why.
- Run `just test` and `just lint`, and `just test-e2e` for a change to a page
  ([`DEVELOPMENT.md`](DEVELOPMENT.md#testing)). Building the web UI needs your own Font Awesome Pro and Web Awesome Pro
  subscriptions ([`DEVELOPMENT.md`](DEVELOPMENT.md#requirements)).
- Commit what `just gen` writes, and never edit generated code by hand.
- `emailauthn.v1` and `emailauthn.admin.v1` only grow: add beside a field or method, never remove or retype one.
- A change to what EmailAuthn does updates its page under [`docs/`](docs/index.mdx) in the same pull request.
- The SDK repositories are generated from `clients/` and `proto/` here; open the pull request here.
- Never commit a file of Font Awesome Pro or Web Awesome Pro, the built frontend (`internal/web/dist/`), or a binary.
