# Roles and members

Every member of a project has one role in it: owner, admin, developer, or viewer. A person can belong to several projects with a different role in each. Each role may do everything the role below it may, and the same rules hold in the dashboard, the [management API](emailauthn://docs/manage/management-api.md), and the [MCP server](emailauthn://docs/manage/mcp.md), because all three run the same checks.

## The four roles

| Role      | In short                                                                                                                                                                                                     |
| --------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Owner     | Everything, including granting the owner role and deleting the project.                                                                                                                                      |
| Admin     | The project's settings: sign-in methods, social providers, the email provider, email design, abuse rules, suppressions, signing keys, and members other than owners.                                         |
| Developer | The project's data and integration: users and their sessions, groups, API keys, redirect URIs, allowed origins, webhooks, OpenID Connect clients, the sending-domain check, and what a captured email holds. |
| Viewer    | Reads the project. A viewer does not see a captured email's body, code, or link, or any secret.                                                                                                              |

## What each role may do

|                                                                                                                                                                                                                   | Viewer | Developer | Admin | Owner |
| ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------ | --------- | ----- | ----- |
| Read the project, its users, groups, sessions, security log, email log, API keys, webhooks, OpenID Connect clients, signing keys, email provider, email design, abuse rules, sign-in policy, and social providers | yes    | yes       | yes   | yes   |
| Read the team and its invitations; leave the project                                                                                                                                                              | yes    | yes       | yes   | yes   |
| Export users and security events; preview emails; read analytics                                                                                                                                                  | yes    | yes       | yes   | yes   |
| Read a captured email's body, code, and link                                                                                                                                                                      |        | yes       | yes   | yes   |
| Users: create, update, block, delete, import, reset credentials, revoke sessions                                                                                                                                  |        | yes       | yes   | yes   |
| Groups: create, update, delete, add and remove group members                                                                                                                                                      |        | yes       | yes   | yes   |
| API keys: create, rename, revoke                                                                                                                                                                                  |        | yes       | yes   | yes   |
| Redirect URIs and allowed origins                                                                                                                                                                                 |        | yes       | yes   | yes   |
| Webhook endpoints: create, update, delete, rotate the secret, send a test, retry a delivery                                                                                                                       |        | yes       | yes   | yes   |
| OpenID Connect clients: create, update, delete, secrets, logo                                                                                                                                                     |        | yes       | yes   | yes   |
| Run the sending-domain check                                                                                                                                                                                      |        | yes       | yes   | yes   |
| The project's name, lifetimes, code length, and wrong codes allowed                                                                                                                                               |        |           | yes   | yes   |
| Sign-in policy: methods, multi-factor authentication, sign-ups, notices, the default email preset                                                                                                                 |        |           | yes   | yes   |
| Social providers: add, change, test, delete                                                                                                                                                                       |        |           | yes   | yes   |
| Email provider: set, remove, send a test email                                                                                                                                                                    |        |           | yes   | yes   |
| Email design: branding, logos, copy                                                                                                                                                                               |        |           | yes   | yes   |
| Abuse rules                                                                                                                                                                                                       |        |           | yes   | yes   |
| Suppressions: add, remove                                                                                                                                                                                         |        |           | yes   | yes   |
| Rotate the signing key                                                                                                                                                                                            |        |           | yes   | yes   |
| Change members' roles, add, invite, and remove members, all other than owners; revoke invitations                                                                                                                 |        |           | yes   | yes   |
| Grant or remove the owner role, add or invite an owner, remove an owner                                                                                                                                           |        |           |       | yes   |
| Delete the project                                                                                                                                                                                                |        |           |       | yes   |

Reading an email as a developer or above writes an `email_message.viewed` event, so the security log shows who read a code. A viewer's read shows the recipient, subject, and status, and writes nothing.

## Instance admins

An instance admin is not a role in a project. It is an account whose address is listed in `EMAILAUTHN_ADMINS`, and it acts as an owner of every project on the instance without being a member, so it does not appear on a project's **Team** page. The variable is the only way to grant or remove it, and it is applied each time the server starts. See [The dashboard](emailauthn://docs/manage/dashboard.md#instance-admins).

Only an instance admin may:

- create projects, which they do not become a member of,
- see every project,
- read the instance's own security events: dashboard sign-ins and instance changes,
- read the dashboard's own email log,
- list and delete accounts, and list and revoke any account's personal access tokens, through the management API.

Deleting an account through the management API is refused for the last instance admin and for a project's only owner, with `LAST_OWNER`, and for an address `EMAILAUTHN_ADMINS` names, with `PERMISSION_DENIED`. The [bootstrap token](emailauthn://docs/self-hosting/bootstrap-token.md) acts as an instance admin too.

## Adding members and invitations

An admin or an owner adds a person by email address, with a role, with **Add member** on the project's **Team** page. Only an owner can add or invite an owner.

- An address that already has an account on the instance joins at once, with no email. Through the management API this is `MemberService.CreateMember`, which answers `NOT_FOUND` with `missing: account` in the error's metadata for an address with no account.
- Any other address is invited, with `MemberService.CreateInvitation` through the API. The invitation lasts 7 days. The instance emails the address a link to the dashboard's sign-in page, through the system email.
- The invitation lets that address sign in to the dashboard, which no other address outside `EMAILAUTHN_ADMINS` can do without an account.
- The person signs in with that address and accepts or declines the invitation on **Projects**. Accepting makes them a member with the invited role.
- Inviting an address again replaces its invitation, with the new role and 7 more days. Adding or inviting an address that is already a member fails with `ALREADY_EXISTS`.
- An admin or an owner can revoke a pending invitation. An expired one is kept for 30 days and shown under **Show expired**, with **Invite again** and **Delete**.

Each step writes a security event: `member.added` for an account added at once, `invitation.created`, `invitation.accepted`, and `invitation.deleted`, whose `detail.cause` is `revoked`, `declined`, or `member_added` when adding the account replaced its pending invitation.

## Changing and removing members

An admin changes a member's role and removes a member, as long as neither the member nor the new role is an owner; that takes an owner. A call your role does not allow fails with `PERMISSION_DENIED`, and the message names the role it needs and yours. Each change writes `member.updated`, with the old and new role, or `member.removed`.

### The last owner

Demoting or removing a project's last owner, the last owner leaving, and deleting their account all fail with `LAST_OWNER`. Make another member an owner first. For a deleted account, the error's `projects` metadata names each project it is the only owner of; you can also delete the project.

A project an instance admin creates starts with no members. The instance admin acts as its owner and can add or invite its first owner.

## Leaving a project

Any member may leave a project, whatever their role, with **Leave project** on the project's **Team** page or with `MemberService.DeleteMember` on their own membership. The `member.removed` event records `detail.left`. The last owner cannot leave until another member is an owner.

## Projects you are not in

A project you are not a member of, a project that does not exist, and the dashboard's own project all answer `NOT_FOUND`, never `PERMISSION_DENIED`. A caller cannot learn that a project exists without belonging to it. An instance admin sees every project.

## Tokens and agents act with your roles

A [personal access token](emailauthn://docs/manage/management-api.md#personal-access-tokens) and an [MCP connection](emailauthn://docs/manage/mcp.md) act as the account that made them, with that account's roles at the moment of each call. Neither carries roles of its own:

- Changing a member's role, or removing them, takes effect on their tokens and agents at the next call.
- Deleting an account ends its tokens and connections.
- A read-only token refuses every change with `TOKEN_READ_ONLY`, even where the account's role allows it.
- An MCP connection without the write scope can only read.

What a token or an agent changes is recorded in the security log as the account's change, with the token or the agent named beside it.
