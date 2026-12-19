# Build with AI

A coding agent can write an EmailAuthn integration well if it has the right context. Give it the EmailAuthn **skill**: a small set of instructions and references that the agent loads when your task is about EmailAuthn. For an agent that should also see and set up your project, connect it to the instance's [MCP server](emailauthn://docs/manage/mcp.md).

## Install the skill

One command, run in your project's directory:

```bash
npx skills add https://auth.example.com
```

Use your instance's URL in place of `https://auth.example.com`, here and in every command below. The instance serves the skill for the version it runs.

The command reads the instance's skill index, asks which of your agents to install for, and copies the skill into the directory each one reads. It works with Claude Code, Cursor, Codex, and the other agents the [`skills`](https://github.com/vercel-labs/skills) tool supports. It needs Node.js.

Then ask for what you want:

```text
Add sign-in to this app with emailauthn: the drop-in sign-in component on the
web side, and access token checks in the backend. Use a project with no email
provider while developing, and read the skill before writing code.
```

Run the same command again to update the skill.

With no instance at hand, install the skill from EmailAuthn's GitHub repository, which holds its latest version:

```bash
npx skills add MicahParks/emailauthn
```

## Claude Code

```bash
npx skills add https://auth.example.com -a claude-code
```

Without Node.js, download the skill straight into Claude Code's project skills directory:

```bash
mkdir -p .claude/skills/emailauthn
curl -fsSL https://auth.example.com/emailauthn-skill.tar.gz | tar -xz -C .claude/skills/emailauthn
```

Start a new session. Claude Code loads the skill on its own when a task mentions EmailAuthn; you can also ask for it by name.

## Cursor

```bash
npx skills add https://auth.example.com -a cursor
```

Or by hand, into the shared agent skills directory Cursor reads:

```bash
mkdir -p .agents/skills/emailauthn
curl -fsSL https://auth.example.com/emailauthn-skill.tar.gz | tar -xz -C .agents/skills/emailauthn
```

## Codex

```bash
npx skills add https://auth.example.com -a codex
```

Or by hand:

```bash
mkdir -p .agents/skills/emailauthn
curl -fsSL https://auth.example.com/emailauthn-skill.tar.gz | tar -xz -C .agents/skills/emailauthn
```

## Any other agent

If your agent supports Agent Skills, extract the archive into whichever directory it reads skills from. The archive holds `SKILL.md` and a `references/` folder.

If it does not, give it the docs directly. Paste this prompt:

```text
You are integrating EmailAuthn, a self-hosted identity provider: sign-in by
email code or link, password, passkey, social provider, and a second factor,
chosen by each project's sign-in policy. Before writing code, read
https://auth.example.com/llms.txt and then the pages it links that match the
task. Rules:
- For sign-in UI on the web, use the drop-in components (@micahparks/emailauthn-web, or
  @micahparks/emailauthn-react). Do not build a sign-in form by hand unless asked.
- On a server, use the official SDK for the language (Go, TypeScript, Python,
  Kotlin, Swift, Dart, Rust). Call the HTTP API directly only when there is
  none.
- A secret key (ea_sk_...) is used only on a server. Browsers and apps use a
  publishable key (ea_pk_...), from an origin listed in the project's
  allowed origins.
- Develop against a project with no email provider: it sends nothing and
  captures each email, with its code and link, in the dashboard's email log.
- From a backend, forward the end user's IP address and user agent.
- Verify access tokens with the SDK's verifier, or against the project's
  JWKS: algorithm (RS256, ES256, or EdDSA), typ at+jwt, issuer, audience
  (the project ID, alone or in an array), and expiry.
- Branch on the error reason, not the message.
```

## MCP server

The skill teaches an agent to write the integration; the [MCP server](emailauthn://docs/manage/mcp.md) lets it see and set up the project it is integrating with. An agent connected to it works in your dashboard as you: it creates an API key in a project that has no email provider yet, reads that project's captured emails to finish a sign-in, and looks at users, sessions, security events, and webhook deliveries when something does not work. It is off on a new instance until whoever runs it sets `EMAILAUTHN_MCP_ENABLED=true`. Use both.

In Claude Code, once it is on:

```bash
claude mcp add --transport http emailauthn https://auth.example.com/mcp
```

[MCP server](emailauthn://docs/manage/mcp.md) covers connecting an agent, what it may do, and every tool.

## Docs for machines

Every docs page is also plain Markdown, served by your instance for the version it runs.

|            | URL                                                            | Use it for                                                                                                                                                                                                                       |
| ---------- | -------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Index      | [`/llms.txt`](https://emailauthn.com/llms.txt)                 | A short map of the docs with a one-line description of each page. Follows [llmstxt.org](https://llmstxt.org).                                                                                                                    |
| Everything | [`/llms-full.txt`](https://emailauthn.com/llms-full.txt)       | Every page in one file, for tools that take a single document.                                                                                                                                                                   |
| One page   | the page's URL with `.md` added                                | `https://auth.example.com/docs/quickstart.md`. The docs home is `/docs.md`.                                                                                                                                                      |
| API        | [`/api/openapi.json`](https://emailauthn.com/api/openapi.json) | The product API and the webhook request as OpenAPI 3.1, for tools that import OpenAPI. An agent writing code should still use the SDK where the language has one. See [API reference](emailauthn://docs/reference.md). |

`/robots.txt` asks every crawler to stay out of an instance. Each page also has **Copy as Markdown** and **View as Markdown** at the top, for pasting one page into a chat.

## What is in the skill

| File                                                                                                      |                                                                                                                       |
| --------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------- |
| [`SKILL.md`](https://emailauthn.com/skills/emailauthn/SKILL.md)                                           | What EmailAuthn is, the decisions to make before writing code, and the rules agents most often get wrong.             |
| `references/quickstart-*.md`                                                                              | The server side in one language: cURL, Go, TypeScript, Python, Kotlin, Swift, Dart, Rust.                             |
| [`references/components.md`](https://emailauthn.com/skills/emailauthn/references/components.md)           | The drop-in components: attributes, events, theming, and keeping the session with your backend.                       |
| [`references/sign-in-methods.md`](https://emailauthn.com/skills/emailauthn/references/sign-in-methods.md) | The sign-in policy and each method: email, passwords, passkeys, each social provider's setup, multi-factor, sign-ups. |
| [`references/api.md`](https://emailauthn.com/skills/emailauthn/references/api.md)                         | Every product API method, field, and enum.                                                                            |
| [`references/errors.md`](https://emailauthn.com/skills/emailauthn/references/errors.md)                   | Every error reason, its code, and its cause.                                                                          |
| [`references/webhooks.md`](https://emailauthn.com/skills/emailauthn/references/webhooks.md)               | Event types, the payload, and signature verification.                                                                 |
| [`references/openid-connect.md`](https://emailauthn.com/skills/emailauthn/references/openid-connect.md)   | The OpenID Connect provider, for software that takes a generic provider.                                              |
| [`references/management.md`](https://emailauthn.com/skills/emailauthn/references/management.md)           | The management API, Terraform, and the bootstrap token.                                                               |
| [`references/self-hosting.md`](https://emailauthn.com/skills/emailauthn/references/self-hosting.md)       | Running the Docker image: configuration, keys, licenses, operations.                                                  |

The agent reads `SKILL.md` first and opens a reference only when the task needs it. The references are generated from these docs, so they say the same thing.

## What does not exist yet

The skill is not in the Claude Code plugin marketplace. Install it with one of the commands above.
