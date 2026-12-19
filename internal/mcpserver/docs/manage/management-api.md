# Management API

The management API, `emailauthn.admin.v1`, does from a script everything the dashboard does: create projects, configure sign-in and email, manage users and members, and read the logs. The dashboard is built on it, the [MCP server](emailauthn://docs/manage/mcp.md) calls it, and the [Terraform provider](emailauthn://docs/manage/terraform.md) is a client of it.

It is a different API from the [product API](emailauthn://docs/integrate/product-api.md), `emailauthn.v1`, that your application calls with a project's API key. The management API authenticates people and their tokens, not projects, and an API key cannot call it.

> **Note:** There is no generated reference for the management API. Its Protobuf
> definitions, the
> [`emailauthn.admin.v1`](https://github.com/MicahParks/emailauthn/tree/main/proto/emailauthn/admin/v1)
> package, are the reference: each method, message, and field that needs it
> carries a comment.

## Making a call

Every method is an HTTP `POST` with a JSON body, using the Connect protocol:

```text
POST https://auth.example.com/api/emailauthn.admin.v1.ProjectService/ListProjects
Content-Type: application/json
Authorization: Bearer ea_pat_…
```

The base URL is your instance's public URL followed by `/api`. Field names in JSON are lowerCamelCase, enums are their full names (`MEMBER_ROLE_DEVELOPER`), durations are seconds with an `s` suffix (`"600s"`), timestamps are RFC 3339, and bytes are base64. A request body may be up to 1 MiB.

A resource is named by its path, as in the dashboard's URLs: `projects/{project}`, `projects/{project}/users/{user}`, `projects/{project}/apiKeys/{apiKey}`. A list returns `nextPageToken` while there are more pages; pass it back as `pageToken`.

## Services

| Service                      | What it manages                                                                                                                           |
| ---------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------- |
| `ProjectService`             | Projects and their settings. Creating one takes an instance admin.                                                                        |
| `MemberService`              | A project's members, their roles, and invitations: add an account that already exists, or invite an address.                              |
| `AccountService`             | Dashboard accounts. Listing and deleting accounts takes an instance admin.                                                                |
| `PersonalAccessTokenService` | Listing and revoking personal access tokens. Tokens are created only in the dashboard.                                                    |
| `ApiKeyService`              | A project's secret and publishable keys: create, rename, revoke.                                                                          |
| `SignInPolicyService`        | The sign-in policy: methods, multi-factor authentication, sign-ups, notices, the default email preset; reset to a new project's defaults. |
| `SocialProviderService`      | Social sign-in providers.                                                                                                                 |
| `AbuseRulesService`          | Email domain rules, CAPTCHA, and hourly limits; reset to a new project's defaults.                                                        |
| `EmailProviderService`       | The project's email provider, and test emails.                                                                                            |
| `DomainCheckService`         | The sending-domain check.                                                                                                                 |
| `BrandingService`            | Branding, logos, and email copy; reset branding to a new project's defaults.                                                              |
| `EmailMessageService`        | The email log and the suppression list.                                                                                                   |
| `ProjectUserService`         | A project's users: create, update, delete, import, export, change or remove an address, reset credentials, and sessions.                  |
| `ProjectGroupService`        | Groups and the users in them.                                                                                                             |
| `OidcClientService`          | OpenID Connect clients, their secrets, and their logos.                                                                                   |
| `WebhookService`             | Webhook endpoints, test events, and deliveries.                                                                                           |
| `SigningKeyService`          | Signing keys and rotation.                                                                                                                |
| `SecurityEventService`       | The security log: list, read one, and export; and the list of event types.                                                                |

## Authentication

Send one of three credentials.

| Credential            | Looks like   | Use it for                                                 |
| --------------------- | ------------ | ---------------------------------------------------------- |
| Personal access token | `ea_pat_…`   | Scripts, CI, and Terraform, acting as your account.        |
| Bootstrap token       | `ea_bt_…`    | Setting up a new instance before anyone has signed in.     |
| Dashboard cookie      | none to send | The dashboard's own calls, from a browser signed in to it. |

A request with no credential fails with `UNAUTHENTICATED`. A token that is unknown, revoked, or expired fails with `TOKEN_INVALID`.

### Personal access tokens

A personal access token acts as the account that created it, with that account's [roles](emailauthn://docs/manage/roles.md). Create one on your account page, with **New token** under **Access tokens**:

- Creating a token needs a sign-in within the last 10 minutes, with your authenticator app's code or a recovery code once you have set up an app. Otherwise the dashboard asks you to **Sign in again**.
- Give it a **Name** that says where it is used, such as `ci`. The name appears in the security log beside every change the token makes.
- Choose when it expires under **Expires after**: 30, 90 (the default), or 180 days, 1 year, or never. Through the API, an expiry is at most 366 days ahead.
- Set **Access** to **Read only** to allow only reads, or **Read and change** for everything your roles allow. A read-only token is refused every change with `TOKEN_READ_ONLY`, even where your role allows it, after the role check.
- The secret is shown once, when the token is created. EmailAuthn keeps only its hash. The list shows its first characters, such as `ea_pat_AbC1`, and when it was last used, to the hour.
- An account may hold up to 20 tokens that are neither revoked nor expired. Creating another fails with `LIMIT_REACHED`.

Only a person signed in to the dashboard creates a token: no API call does, and a token or an agent cannot mint another. Revoke a token on the same page, or with `PersonalAccessTokenService.DeletePersonalAccessToken`. An instance admin can list and revoke any account's tokens. Deleting an account deletes its tokens with it.

### The bootstrap token

The bootstrap token lets a script set up an instance before any account exists, such as provisioning the first project from CI. It acts as an instance admin, works only on the management API, and is meant to be retired once a person has signed in. See [Bootstrap token](emailauthn://docs/self-hosting/bootstrap-token.md).

### The dashboard cookie

A browser signed in to the dashboard calls the management API with its session cookie, and the call carries no `Authorization` header. The request's `Origin` must be the instance's public URL.

## Authorization

Every call checks the caller's role in the project at that moment, so changing a member's role changes what their tokens and agents can do at their next call. [Roles and members](emailauthn://docs/manage/roles.md#what-each-role-may-do) lists what each role may do.

- A project you are not a member of answers `NOT_FOUND`, exactly as one that does not exist, so a caller learns nothing about projects outside their own.
- A call your role does not allow fails with `PERMISSION_DENIED`, and its message names the role it needs and yours: `this needs the admin role; yours is developer`.
- An instance admin, and the bootstrap token, act as an owner of every project. A call only an instance admin may make fails for anyone else with `only an instance admin may do this`.

## Creating safely

Every create method takes a `requestId` (AIP-155), such as a UUID you generate once per intended create. Send the same `requestId` again, with the same request, within 24 hours, and you get the first call's response back instead of a second resource. A network failure or a timeout is then safe to retry.

- The response returned again is the original one, secret included, so a lost `CreateApiKey` response can be recovered by retrying.
- The same `requestId` with a different request fails with `INVALID_ARGUMENT`.
- A request ID belongs to the caller: every token of one account shares one set, and the bootstrap token has its own.
- A failed create is not remembered. Retrying it runs it again.
- A `requestId` is at most 128 characters.

The methods that take one: `CreateProject`, `CreateApiKey`, `CreateMember`, `CreateInvitation`, `CreateSuppression`, `CreateProjectGroup`, `CreateOidcClient`, `CreateOidcClientSecret`, `CreateSocialProvider`, `CreateWebhookEndpoint`, `RotateEmailProviderWebhookToken`, and `CreateProjectUser`, where it is `request.requestId`.

## Etags

A project carries an `etag`, as do its sign-in policy, branding, abuse rules, email provider, webhook endpoints, social providers, groups, OIDC clients, and members. Send it back on an update or delete, such as `UpdateProject` or `DeleteProject`, and the call fails with `ETAG_MISMATCH` if the resource changed since you read it, instead of overwriting another change. Read it again and retry. Leave `etag` out to skip the check.

A project with no email provider yet has an etag for the absent provider: `GetEmailProvider` answers `NOT_FOUND` with it as the `etag` in the error's metadata. An `UpdateEmailProvider` that sends it creates the provider only if there still is none, so of two first saves one fails with `ETAG_MISMATCH` instead of overwriting the other.

## Errors

The management API answers in the same error shape as the product API: a Connect error whose `google.rpc.ErrorInfo` detail carries a reason. Branch on the reason, not the message. See [Errors](emailauthn://docs/reference/errors.md#error-shape).

| Reason                          | Code                  | When                                                                                                                                                                                           |
| ------------------------------- | --------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `UNAUTHENTICATED`               | `unauthenticated`     | No token and no dashboard session.                                                                                                                                                             |
| `TOKEN_INVALID`                 | `unauthenticated`     | The token is unknown, revoked, or expired, or the bootstrap token is not configured.                                                                                                           |
| `TOKEN_READ_ONLY`               | `permission_denied`   | A read-only token tried to change something.                                                                                                                                                   |
| `PERMISSION_DENIED`             | `permission_denied`   | Your role does not allow the call. The message names the role it needs.                                                                                                                        |
| `NOT_FOUND`                     | `not_found`           | The resource does not exist, or its project is not one of yours. `CreateMember` for an address with no account answers it with `missing: account` in the metadata; invite the address instead. |
| `ALREADY_EXISTS`                | `already_exists`      | The resource exists already, such as an invitation to an address that is already a member.                                                                                                     |
| `INVALID_ARGUMENT`              | `invalid_argument`    | A field is missing or out of range. The message names it.                                                                                                                                      |
| `LAST_OWNER`                    | `failed_precondition` | The change would leave a project without an owner, or the instance without an instance admin.                                                                                                  |
| `ETAG_MISMATCH`                 | `aborted`             | The resource changed since its `etag` was read.                                                                                                                                                |
| `LIMIT_REACHED`                 | `resource_exhausted`  | A fixed limit, such as 20 personal access tokens. The metadata names the limit and its maximum.                                                                                                |
| `EMAIL_PROVIDER_NOT_CONFIGURED` | `failed_precondition` | The call needs an email provider, such as the sending-domain check.                                                                                                                            |
| `EMAIL_SEND_FAILED`             | varies                | A test email failed. See [Email providers](emailauthn://docs/manage/email-providers.md#test-email-failures).                                                                         |

## Security events

Every change made through the management API writes a security event, in the same transaction as the change, with the source `admin_api`:

| Caller                | Actor kind        | Actor label                                                                                                            |
| --------------------- | ----------------- | ---------------------------------------------------------------------------------------------------------------------- |
| Personal access token | `personal_token`  | The account, the token's name, and its prefix: `owner@example.com via ci (ea_pat_AbC1…)`. The actor ID is the token's. |
| Bootstrap token       | `bootstrap_token` | `bootstrap`                                                                                                            |
| Dashboard cookie      | `account`         | The account's address, with the source `dashboard`.                                                                    |

Reads write nothing, with three exceptions: reading one email with the developer role or above writes `email_message.viewed`, and exporting users or security events writes `users.exported` or `security_events.exported`. Filter the [security log](emailauthn://docs/security/security-log.md) by actor kind to see everything a token did. A create returned again from its `requestId` writes no second event.

## Examples

These use two environment variables:

```bash
export EMAILAUTHN_ENDPOINT=https://auth.example.com/api
export EMAILAUTHN_TOKEN=ea_pat_…
```

### Create a project

Creating a project takes an instance admin or the bootstrap token. The response carries the project, its first secret key with its secret, and its first publishable key. The secret is returned only here, so store it now; the `requestId` makes a retry return the same response.

```bash
curl -sS "$EMAILAUTHN_ENDPOINT/emailauthn.admin.v1.ProjectService/CreateProject" \
  -H "Authorization: Bearer $EMAILAUTHN_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{
    "project": {
      "displayName": "Acme",
      "redirectUris": ["https://app.example.com/auth/callback"],
      "allowedOrigins": ["https://app.example.com"]
    },
    "requestId": "7f8f2c4e-1b9a-4d55-9c2e-0a6c1d3e5b71"
  }'
```

```json
{
  "project": {
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859",
    "displayName": "Acme",
    "redirectUris": ["https://app.example.com/auth/callback"],
    "allowedOrigins": ["https://app.example.com"],
    "challengeLifetime": "600s",
    "codeLength": 6,
    "maxAttempts": 5,
    "accessTokenLifetime": "600s",
    "sessionLifetime": "2592000s",
    "issuer": "https://auth.example.com/api/projects/01a1be04-5890-7fe1-9d57-c81c4dada859",
    "role": "MEMBER_ROLE_OWNER",
    "capturesEmail": true,
    "etag": "\"6g2u8a1xk0\""
  },
  "secretKey": {
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/apiKeys/01a1be04-5891-7a2b-8c3d-4e5f60718293",
    "displayName": "Default secret key",
    "kind": "API_KEY_KIND_SECRET",
    "prefix": "ea_sk_Xy7q",
    "secret": "ea_sk_…"
  },
  "publishableKey": {
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/apiKeys/01a1be04-5891-7c4d-9e5f-6a7b8c9d0e1f",
    "displayName": "Default publishable key",
    "kind": "API_KEY_KIND_PUBLISHABLE",
    "prefix": "ea_pk_Lm3n",
    "secret": "ea_pk_…"
  }
}
```

The response is shortened. A new project captures its email until you [connect an email provider](emailauthn://docs/manage/email-providers.md).

### List projects

```bash
curl -sS "$EMAILAUTHN_ENDPOINT/emailauthn.admin.v1.ProjectService/ListProjects" \
  -H "Authorization: Bearer $EMAILAUTHN_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"pageSize": 100}'
```

A personal access token lists the projects its account belongs to, or every project for an instance admin. The bootstrap token lists every project. Each carries `role`, the caller's role in it. A page holds 50 projects unless `pageSize` asks for up to 200.

### Update the sign-in policy

An update changes only the fields its `updateMask` names, as a comma-separated list. This one turns on passwords and turns off sign-ups, and takes the admin role:

```bash
curl -sS "$EMAILAUTHN_ENDPOINT/emailauthn.admin.v1.SignInPolicyService/UpdateSignInPolicy" \
  -H "Authorization: Bearer $EMAILAUTHN_TOKEN" \
  -H 'Content-Type: application/json' \
  -d @policy.json
```

```json
{
  "signInPolicy": {
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/signInPolicy",
    "passwordEnabled": true,
    "signUpsEnabled": false
  },
  "updateMask": "passwordEnabled,signUpsEnabled"
}
```

The response is the whole policy after the change. [Sign-in policy](emailauthn://docs/sign-in/policy.md) describes every field.
