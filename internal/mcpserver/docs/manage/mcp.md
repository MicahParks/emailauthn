# MCP server

Every instance can serve an MCP server, so a coding agent can see and set up the project it is integrating with. A connected agent works in your dashboard as you: it creates an API key in a project that has no email provider yet, reads that project's captured emails to finish a sign-in, and looks at users, sessions, security events, and webhook deliveries when something does not work.

The [agent skill](emailauthn://docs/build-with-ai.md) teaches an agent to write the integration; the MCP server lets it check its work against the real project. Use both.

## Turning it on

The MCP server is off on a new instance. To turn it on, set `EMAILAUTHN_MCP_ENABLED=true` ([Configuration](emailauthn://docs/self-hosting/configuration.md#every-setting)) and restart the server. Nothing in the dashboard or the API turns it on or off; the **Instance** page shows whether it is on.

Once it is on, the server is at `/mcp` on your instance's public URL, such as `https://auth.example.com/mcp`. The **Instance** page shows the URL, each project's **Overview** shows it beside a starter prompt under **Set up a coding agent**, and your account page shows it while no agent is connected.

While it is off, `/mcp`, its discovery documents, and its OAuth endpoints answer 404, as on an instance that never had it, and connected agents cannot act. Their connections are kept, so turning it back on restores them.

## Adding it to an agent

In Claude Code:

```bash
claude mcp add --transport http emailauthn https://auth.example.com/mcp
```

Then run `/mcp` inside Claude Code and authenticate.

In another client, add a remote MCP server, over HTTP, with the same URL. There is no key to paste: the client finds the instance's authorization server on its own and opens your browser to connect.

## Connecting

The agent opens your browser on the dashboard's consent page, headed **Connect** and the agent's name. Sign in if you are not signed in. The page shows which agent is asking and where its vendor publishes it, the address it will return to, under **It will return to**, and what it may do:

- **Read** is always granted: projects, users, sessions, events, emails, and webhooks.
- **Make changes** is yours to tick, when the agent asks for it: creating API keys for a project that captures its email, running the domain check, and sending test emails.

Choose **Allow** or **Deny**. When the address the agent returns to is on your own machine, such as `http://localhost`, the page warns that any program on your machine can claim the agent's name. Allow it only when you started the agent yourself a moment ago.

**Allow** needs a recent sign-in, as creating an access token does: within the last 10 minutes, and with your authenticator app's code or a recovery code once an app is set up. Otherwise the page asks you to **Sign in again**, and brings you back to the same request afterward. A request stays open for ten minutes; when it has run out, start again from the agent.

Without **Make changes**, a tool that changes something is refused, and the agent can ask you to connect again with it.

## What a connection can do

A connected agent acts as your account, with your [role](emailauthn://docs/manage/roles.md) in each project and nothing beyond it. Every call goes through the same checks as the dashboard and the [management API](emailauthn://docs/manage/management-api.md), so a project you are not in does not exist for the agent, and a change your role does not allow is refused.

- Changing your role, or removing you from a project, changes what the agent can do at its next call.
- A connection cannot create personal access tokens. A token is created only by a person in the dashboard.
- The connection works only on `/mcp`. Its tokens are not accepted by the management API, and an API key, a personal access token, or the dashboard's cookie is not accepted on `/mcp`.

What an agent changes is recorded in the project's [security log](emailauthn://docs/security/security-log.md) under your name, with the source `mcp` and the agent's name beside yours. Filter the log by source to see everything agents did.

## Tools

| Tool                                                | Does                                                                                                                                                                 | Needs        |
| --------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------ |
| `list_projects`, `get_project`                      | Finds your projects and your role in each, and a project's redirect URIs, allowed origins, token issuer, JWKS URL, and whether it captures its email.                | Read         |
| `list_users`, `get_user`, `list_user_sessions`      | Users, with their addresses, groups, and sign-in methods, and their sessions.                                                                                        | Read         |
| `list_events`                                       | The project's security log, newest first, by event type, exact address, user, or time.                                                                               | Read         |
| `list_emails`, `get_email`                          | The project's email log. A captured email's code, link, and plain text come back for the developer role and above; the HTML is left out.                             | Read         |
| `list_webhook_endpoints`, `list_webhook_deliveries` | Webhook endpoints, and what each delivery got back.                                                                                                                  | Read         |
| `get_domain_check`                                  | The last [sending-domain check](emailauthn://docs/manage/sending-domain.md).                                                                               | Read         |
| `create_api_key`                                    | Creates a secret or publishable key, in a project that has no email provider yet, or in any project while the instance runs in local mode. Needs the developer role. | Make changes |
| `run_domain_check`                                  | Runs the sending-domain check again. Needs the developer role.                                                                                                       | Make changes |
| `send_test_email`                                   | Sends one real email through the project's provider. In local mode the email is captured instead. Needs the admin role.                                              | Make changes |
| `search_docs`, `read_doc`                           | Finds and reads pages of these docs, in the version the instance runs.                                                                                               | Read         |

`create_api_key` is refused once the project has an email provider, except in [local mode](emailauthn://docs/self-hosting/quickstart.md#local-mode), where no project sends email. A key's secret lands in the agent's conversation, which is acceptable only while the project captures its email and no real address can receive a working code. Create keys for a project that sends real email in the dashboard.

Each tool tells the agent whether it only reads, so a client can ask you before a tool that changes something.

## Docs as resources

Every page of these docs is also an MCP resource, such as `emailauthn://docs/quickstart.md`, for agents that read resources. `search_docs` and `read_doc` reach the same pages for agents that do not. Both serve the docs built into the instance, so they match the version it runs.

## Disconnecting

Your account page lists your connected agents under **Connections**, with what each may do and when it was last used. **Disconnect** ends a connection at once: its tokens stop working on the next call. An agent that revokes its own token disconnects itself the same way.

A connection you stop using ends on its own 30 days after the agent last refreshed it. Deleting your account ends all of them.

## On a self-hosted instance

- **The agent's metadata document.** An agent identifies itself by a Client ID Metadata Document, a JSON file at an HTTPS URL its vendor publishes. To connect an agent, the instance fetches that document: for Claude Code, from `claude.ai`. An instance with no route to the agent's vendor cannot connect it; see [Air-gapped](emailauthn://docs/self-hosting/air-gapped.md). The fetch goes to public addresses only and follows no redirect. For an agent platform inside your own network, set `EMAILAUTHN_MCP_ALLOW_PRIVATE_CLIENTS=true`. It is off by default because starting a connection needs no sign-in, so anyone could aim the fetch at your network.
- **No dynamic registration.** The MCP specification has deprecated dynamic client registration, and the server does not support it: an agent that can only register itself that way cannot connect. An agent platform that authenticates with `private_key_jwt`, naming `jwks` or `jwks_uri` in its metadata document, can.
- **Your reverse proxy** must forward `/mcp` and `/.well-known/` to the server, as it does every other path. See [Reverse proxy](emailauthn://docs/self-hosting/reverse-proxy.md).
