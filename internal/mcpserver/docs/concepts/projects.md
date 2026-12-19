# Projects

A project is the isolation boundary for one product. It has its own users, sessions, keys, sign-in policy, email, and logs. Nothing is shared between projects: a user in one does not exist in another, and a key of one cannot reach another.

## Projects

An instance admin creates projects in the dashboard, on **Projects**, with **New project**, or with the [management API](emailauthn://docs/manage/management-api.md)'s `ProjectService.CreateProject`. A new project starts with the default sign-in policy and no email provider. One made in the dashboard has no API keys until you create them on its **API keys** page; `CreateProject` also creates a secret key and a publishable key and returns them once, in its response. There is no limit on projects, members, or webhook endpoints.

Each project has its own:

|             |                                                                                                                                                                                                                                                  |
| ----------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Users       | [Users](emailauthn://docs/concepts/users.md), their addresses and credentials, their [sessions](emailauthn://docs/concepts/sessions.md), and [groups](emailauthn://docs/concepts/groups.md).                       |
| Keys        | [API keys](emailauthn://docs/concepts/api-keys.md), redirect URIs, and allowed origins.                                                                                                                                                |
| Tokens      | Signing keys, a token issuer, and a JWKS URL. See [Access tokens](emailauthn://docs/concepts/access-tokens.md).                                                                                                                        |
| Sign-in     | The [sign-in policy](emailauthn://docs/sign-in/policy.md) and [social providers](emailauthn://docs/sign-in/social.md).                                                                                                       |
| Email       | The [email provider](emailauthn://docs/manage/email-providers.md), the [email design](emailauthn://docs/manage/email-design.md), the suppression list, and the [email log](emailauthn://docs/manage/email-log.md). |
| Protection  | [Abuse rules](emailauthn://docs/security/abuse-protection.md).                                                                                                                                                                         |
| Integration | [Webhook endpoints](emailauthn://docs/integrate/webhooks.md) and [OpenID Connect clients](emailauthn://docs/integrate/openid-connect.md).                                                                                    |
| Records     | The project's part of the [security log](emailauthn://docs/security/security-log.md).                                                                                                                                                  |
| Team        | Members and their [roles](emailauthn://docs/manage/roles.md).                                                                                                                                                                          |

Deleting a project takes the owner role and deletes every user, session, key, setting, and email record in it. It cannot be undone. Its [security events](emailauthn://docs/security/security-log.md) stay until they age out, and only instance admins and the bootstrap token can still read them.

## Settings

These settings are on the project's **Settings** page, and in `ProjectService.UpdateProject` under the field names shown. Changing them takes the admin role.

| Setting                | API field             | Default    | Range                  |
| ---------------------- | --------------------- | ---------- | ---------------------- |
| Project name           | `displayName`         | none       | 1 to 100 characters    |
| Code and link lifetime | `challengeLifetime`   | 10 minutes | 1 to 60 minutes        |
| Code length            | `codeLength`          | 6 digits   | 6 to 10                |
| Wrong codes allowed    | `maxAttempts`         | 5          | 3 to 10                |
| Access token lifetime  | `accessTokenLifetime` | 10 minutes | 1 minute to 24 hours   |
| Session lifetime       | `sessionLifetime`     | 30 days    | 1 hour to 400 days     |
| Idle session lifetime  | `sessionIdleLifetime` | off        | off, or up to 400 days |

- **Code and link lifetime** is how long an emailed code or link works. The email says so, through the `{minutes}` placeholder.
- **Wrong codes allowed** counts per email. Once they are spent, that email's code and link stop working, and the user asks for a new one.
- **Session lifetime** is the most a session lasts from sign-in, refreshed or not. **Idle session lifetime** ends a session sooner when it goes unrefreshed that long. See [Sessions](emailauthn://docs/concepts/sessions.md).

The project name is what the dashboard shows. The name in emails and on the hosted sign-in page is the product name, set in the [email design](emailauthn://docs/manage/email-design.md), which defaults to the project name.

Sign-ups, the sign-in methods, multi-factor authentication, and the default email preset are part of the [sign-in policy](emailauthn://docs/sign-in/policy.md), on the **Sign-in methods** page.

## Redirect URIs and allowed origins

Both lists are on the project's **API keys** page, and changing them takes the developer role. Each holds up to 50 entries.

**Redirect URIs** are the exact addresses a magic link or a social sign-in's return may point at. The first is a magic link's default when a request names none. An invitation's link needs only to share an origin with one of them.

- Each is an absolute `https` URI, or `http` on `localhost`, `127.0.0.1`, `[::1]`, or a `.localhost` name.
- No fragment and no user name or password. At most 2000 characters.
- A request's redirect URI must match one exactly.

**Allowed origins** are the browser origins whose pages may call the product API with a publishable key or a user's access token, such as `https://app.example.com`. A browser request from any other origin fails with `ORIGIN_NOT_ALLOWED`. A server request, which sends no `Origin`, is not checked. They are also the origins where [passkeys](emailauthn://docs/sign-in/passkeys.md) may be used.

- Each is `scheme://host` with an optional port, and no path.
- `https`, or `http` on the same local hosts as redirect URIs.

## Developing before you connect an email provider

A project with no email provider sends nothing. Each email it would send is captured instead: stored whole, with its code and link, in the project's [email log](emailauthn://docs/manage/email-log.md). Everything else works as it will in production, abuse rules included, so you can build and test the whole sign-in flow before you connect a provider.

- Read a captured email's code and link on the **Email log** page, which takes the developer role.
- A coding agent connected to the [MCP server](emailauthn://docs/manage/mcp.md) can create an API key and read captured emails on its own, while the project has no provider.
- On an instance in [local mode](emailauthn://docs/self-hosting/quickstart.md), every project captures its email, provider or not.

Once you connect an [email provider](emailauthn://docs/manage/email-providers.md), the project sends through it, and the email log keeps each email's delivery status but not its content.

## Staging

For a staging copy of your product, create a second project, or run a second instance. Each project has its own keys, users, and issuer, so the same code runs against either one with a different key and issuer. A staging project that has no email provider captures its email, so test addresses never receive anything.

## Identifiers

A project has a UUID, and its resource name is `projects/{project}`. The UUID appears in the token issuer, `{public URL}/api/projects/{project}`, and is the `aud` claim of every access token. The dashboard shows the issuer and the JWKS URL on the project's **API keys** page.

The product API's resource names start with the project: `projects/{project}/users/{user}`, `projects/{project}/users/{user}/sessions/{session}`, `projects/{project}/flows/{flow}`. The key selects the project, and a name in any other project is answered as not found. A request that creates something, such as `CreateFlow`, takes no project.
