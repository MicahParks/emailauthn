<!-- Generated from the EmailAuthn docs by frontend/scripts/docs/assets.mjs. Do not edit. -->

# Managing EmailAuthn from code

## Management API

The management API, `emailauthn.admin.v1`, does from a script everything the dashboard does: create projects, configure sign-in and email, manage users and members, and read the logs. The dashboard is built on it, the [MCP server](https://emailauthn.com/docs/manage/mcp.md) calls it, and the [Terraform provider](https://emailauthn.com/docs/manage/terraform.md) is a client of it.

It is a different API from the [product API](https://emailauthn.com/docs/integrate/product-api.md), `emailauthn.v1`, that your application calls with a project's API key. The management API authenticates people and their tokens, not projects, and an API key cannot call it.

> **Note:** There is no generated reference for the management API. Its Protobuf
> definitions, the
> [`emailauthn.admin.v1`](https://github.com/MicahParks/emailauthn/tree/main/proto/emailauthn/admin/v1)
> package, are the reference: each method, message, and field that needs it
> carries a comment.

### Making a call

Every method is an HTTP `POST` with a JSON body, using the Connect protocol:

```text
POST https://auth.example.com/api/emailauthn.admin.v1.ProjectService/ListProjects
Content-Type: application/json
Authorization: Bearer ea_pat_…
```

The base URL is your instance's public URL followed by `/api`. Field names in JSON are lowerCamelCase, enums are their full names (`MEMBER_ROLE_DEVELOPER`), durations are seconds with an `s` suffix (`"600s"`), timestamps are RFC 3339, and bytes are base64. A request body may be up to 1 MiB.

A resource is named by its path, as in the dashboard's URLs: `projects/{project}`, `projects/{project}/users/{user}`, `projects/{project}/apiKeys/{apiKey}`. A list returns `nextPageToken` while there are more pages; pass it back as `pageToken`.

### Services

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

### Authentication

Send one of three credentials.

| Credential            | Looks like   | Use it for                                                 |
| --------------------- | ------------ | ---------------------------------------------------------- |
| Personal access token | `ea_pat_…`   | Scripts, CI, and Terraform, acting as your account.        |
| Bootstrap token       | `ea_bt_…`    | Setting up a new instance before anyone has signed in.     |
| Dashboard cookie      | none to send | The dashboard's own calls, from a browser signed in to it. |

A request with no credential fails with `UNAUTHENTICATED`. A token that is unknown, revoked, or expired fails with `TOKEN_INVALID`.

#### Personal access tokens

A personal access token acts as the account that created it, with that account's [roles](https://emailauthn.com/docs/manage/roles.md). Create one on your account page, with **New token** under **Access tokens**:

- Creating a token needs a sign-in within the last 10 minutes, with your authenticator app's code or a recovery code once you have set up an app. Otherwise the dashboard asks you to **Sign in again**.
- Give it a **Name** that says where it is used, such as `ci`. The name appears in the security log beside every change the token makes.
- Choose when it expires under **Expires after**: 30, 90 (the default), or 180 days, 1 year, or never. Through the API, an expiry is at most 366 days ahead.
- Set **Access** to **Read only** to allow only reads, or **Read and change** for everything your roles allow. A read-only token is refused every change with `TOKEN_READ_ONLY`, even where your role allows it, after the role check.
- The secret is shown once, when the token is created. EmailAuthn keeps only its hash. The list shows its first characters, such as `ea_pat_AbC1`, and when it was last used, to the hour.
- An account may hold up to 20 tokens that are neither revoked nor expired. Creating another fails with `LIMIT_REACHED`.

Only a person signed in to the dashboard creates a token: no API call does, and a token or an agent cannot mint another. Revoke a token on the same page, or with `PersonalAccessTokenService.DeletePersonalAccessToken`. An instance admin can list and revoke any account's tokens. Deleting an account deletes its tokens with it.

#### The bootstrap token

The bootstrap token lets a script set up an instance before any account exists, such as provisioning the first project from CI. It acts as an instance admin, works only on the management API, and is meant to be retired once a person has signed in. See [Bootstrap token](https://emailauthn.com/docs/self-hosting/bootstrap-token.md).

#### The dashboard cookie

A browser signed in to the dashboard calls the management API with its session cookie, and the call carries no `Authorization` header. The request's `Origin` must be the instance's public URL.

### Authorization

Every call checks the caller's role in the project at that moment, so changing a member's role changes what their tokens and agents can do at their next call. [Roles and members](https://emailauthn.com/docs/manage/roles.md#what-each-role-may-do) lists what each role may do.

- A project you are not a member of answers `NOT_FOUND`, exactly as one that does not exist, so a caller learns nothing about projects outside their own.
- A call your role does not allow fails with `PERMISSION_DENIED`, and its message names the role it needs and yours: `this needs the admin role; yours is developer`.
- An instance admin, and the bootstrap token, act as an owner of every project. A call only an instance admin may make fails for anyone else with `only an instance admin may do this`.

### Creating safely

Every create method takes a `requestId` (AIP-155), such as a UUID you generate once per intended create. Send the same `requestId` again, with the same request, within 24 hours, and you get the first call's response back instead of a second resource. A network failure or a timeout is then safe to retry.

- The response returned again is the original one, secret included, so a lost `CreateApiKey` response can be recovered by retrying.
- The same `requestId` with a different request fails with `INVALID_ARGUMENT`.
- A request ID belongs to the caller: every token of one account shares one set, and the bootstrap token has its own.
- A failed create is not remembered. Retrying it runs it again.
- A `requestId` is at most 128 characters.

The methods that take one: `CreateProject`, `CreateApiKey`, `CreateMember`, `CreateInvitation`, `CreateSuppression`, `CreateProjectGroup`, `CreateOidcClient`, `CreateOidcClientSecret`, `CreateSocialProvider`, `CreateWebhookEndpoint`, `RotateEmailProviderWebhookToken`, and `CreateProjectUser`, where it is `request.requestId`.

### Etags

A project carries an `etag`, as do its sign-in policy, branding, abuse rules, email provider, webhook endpoints, social providers, groups, OIDC clients, and members. Send it back on an update or delete, such as `UpdateProject` or `DeleteProject`, and the call fails with `ETAG_MISMATCH` if the resource changed since you read it, instead of overwriting another change. Read it again and retry. Leave `etag` out to skip the check.

A project with no email provider yet has an etag for the absent provider: `GetEmailProvider` answers `NOT_FOUND` with it as the `etag` in the error's metadata. An `UpdateEmailProvider` that sends it creates the provider only if there still is none, so of two first saves one fails with `ETAG_MISMATCH` instead of overwriting the other.

### Errors

The management API answers in the same error shape as the product API: a Connect error whose `google.rpc.ErrorInfo` detail carries a reason. Branch on the reason, not the message. See [Errors](https://emailauthn.com/docs/reference/errors.md#error-shape).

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
| `EMAIL_SEND_FAILED`             | varies                | A test email failed. See [Email providers](https://emailauthn.com/docs/manage/email-providers.md#test-email-failures).                                                                         |

### Security events

Every change made through the management API writes a security event, in the same transaction as the change, with the source `admin_api`:

| Caller                | Actor kind        | Actor label                                                                                                            |
| --------------------- | ----------------- | ---------------------------------------------------------------------------------------------------------------------- |
| Personal access token | `personal_token`  | The account, the token's name, and its prefix: `owner@example.com via ci (ea_pat_AbC1…)`. The actor ID is the token's. |
| Bootstrap token       | `bootstrap_token` | `bootstrap`                                                                                                            |
| Dashboard cookie      | `account`         | The account's address, with the source `dashboard`.                                                                    |

Reads write nothing, with three exceptions: reading one email with the developer role or above writes `email_message.viewed`, and exporting users or security events writes `users.exported` or `security_events.exported`. Filter the [security log](https://emailauthn.com/docs/security/security-log.md) by actor kind to see everything a token did. A create returned again from its `requestId` writes no second event.

### Examples

These use two environment variables:

```bash
export EMAILAUTHN_ENDPOINT=https://auth.example.com/api
export EMAILAUTHN_TOKEN=ea_pat_…
```

#### Create a project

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

The response is shortened. A new project captures its email until you [connect an email provider](https://emailauthn.com/docs/manage/email-providers.md).

#### List projects

```bash
curl -sS "$EMAILAUTHN_ENDPOINT/emailauthn.admin.v1.ProjectService/ListProjects" \
  -H "Authorization: Bearer $EMAILAUTHN_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"pageSize": 100}'
```

A personal access token lists the projects its account belongs to, or every project for an instance admin. The bootstrap token lists every project. Each carries `role`, the caller's role in it. A page holds 50 projects unless `pageSize` asks for up to 200.

#### Update the sign-in policy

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

The response is the whole policy after the change. [Sign-in policy](https://emailauthn.com/docs/sign-in/policy.md) describes every field.

## Terraform and OpenTofu

The EmailAuthn provider for Terraform and OpenTofu manages an instance's projects and everything in them through the [management API](https://emailauthn.com/docs/manage/management-api.md): the sign-in policy, API keys, the email provider, branding, abuse rules, webhooks, social sign-in providers, groups, members and invitations, and OpenID Connect clients. One `apply` can take a fresh instance to a working project.

> **Note:** The provider is not on the Terraform or OpenTofu registry. Its source is
> public, at
> [github.com/MicahParks/terraform-provider-emailauthn](https://github.com/MicahParks/terraform-provider-emailauthn):
> build it from there once, as below, and `terraform init` finds your build.

### Install

Build the provider from its source, with Go 1.27 or later, into the directory where Terraform [looks for providers](https://developer.hashicorp.com/terraform/cli/config/config-file#implied-local-mirror-directories) on this machine:

```bash
git clone https://github.com/MicahParks/terraform-provider-emailauthn.git
cd terraform-provider-emailauthn
go build -o ~/.terraform.d/plugins/registry.terraform.io/micahparks/emailauthn/0.0.1/$(go env GOOS)_$(go env GOARCH)/terraform-provider-emailauthn .
```

For OpenTofu, write `registry.opentofu.org` in place of `registry.terraform.io`. The version, `0.0.1`, is yours to choose. Give a later build a higher one and run `terraform init -upgrade`: the lock file holds the checksum of the build it chose.

Then add the provider to your configuration and run `terraform init`, or `tofu init`:

```hcl
terraform {
  required_providers {
    emailauthn = {
      source = "MicahParks/emailauthn"
    }
  }
}

provider "emailauthn" {}
```

### Authenticate

The provider needs your instance's API base URL, its public URL followed by `/api`, and a token. Set both in the environment rather than in the configuration:

```bash
export EMAILAUTHN_ENDPOINT=https://auth.example.com/api
export EMAILAUTHN_TOKEN=ea_bt_…
```

The provider block also takes them as `endpoint` and `token`.

| Token                             | Acts as                                                              | Use it for                                         |
| --------------------------------- | -------------------------------------------------------------------- | -------------------------------------------------- |
| Bootstrap token, `ea_bt_…`        | An instance admin, owner of every project                            | Provisioning a new instance before anyone signs in |
| Personal access token, `ea_pat_…` | The dashboard account that created it, with its role in each project | Everything after that                              |

To use the bootstrap token, generate it, give the instance its SHA-256 digest, and restart; [Bootstrap token](https://emailauthn.com/docs/self-hosting/bootstrap-token.md) has the steps. Once an instance admin has signed in, retire it and create a [personal access token](https://emailauthn.com/docs/manage/management-api.md#personal-access-tokens) in the dashboard. Creating a project takes an instance admin or the bootstrap token; everything inside a project takes the [role](https://emailauthn.com/docs/manage/roles.md#what-each-role-may-do) that change needs.

A read-only token can plan but not apply. Every change the provider makes is in the [security log](https://emailauthn.com/docs/security/security-log.md), with the token as its actor.

### Resources

| Resource                      | Manages                                                                                                                             |
| ----------------------------- | ----------------------------------------------------------------------------------------------------------------------------------- |
| `emailauthn_project`          | A project and its settings. Destroying it deletes every user and log in it; protect it with `lifecycle { prevent_destroy = true }`. |
| `emailauthn_sign_in_policy`   | The project's sign-in policy.                                                                                                       |
| `emailauthn_api_key`          | A secret or publishable key. A new `display_name` renames it in place; any other change replaces it, and destroying it revokes it.  |
| `emailauthn_email_provider`   | The project's email provider. Destroying it makes the project capture email again.                                                  |
| `emailauthn_branding`         | Branding, and the logos and icon, uploaded from local files named by `logo_path`, `logo_dark_path`, and `icon_path`.                |
| `emailauthn_abuse_rules`      | Hourly limits, domain rules, disposable addresses, and CAPTCHA.                                                                     |
| `emailauthn_webhook_endpoint` | A webhook endpoint and its signing secret.                                                                                          |
| `emailauthn_social_provider`  | A social sign-in provider.                                                                                                          |
| `emailauthn_group`            | A group. Which users are in it is not Terraform's to manage.                                                                        |
| `emailauthn_invitation`       | An invitation to the project's dashboard.                                                                                           |
| `emailauthn_member`           | The role of a member who has already joined.                                                                                        |
| `emailauthn_oidc_client`      | An OpenID Connect client, its secret, its settings, and its logo, uploaded from a local file named by `logo_path`.                  |

| Data source           | Reads                                                  |
| --------------------- | ------------------------------------------------------ |
| `emailauthn_project`  | One project, by its resource name or its display name. |
| `emailauthn_projects` | Every project the token can see.                       |

```hcl
data "emailauthn_project" "acme" {
  display_name = "Acme"
}

output "acme_issuer" {
  value = data.emailauthn_project.acme.issuer
}
```

### Provision a project

This configuration creates a project, its sign-in policy, an email provider, a secret key, an OpenID Connect client, and a webhook:

```hcl
variable "resend_api_key" {
  type      = string
  sensitive = true
}

resource "emailauthn_project" "app" {
  display_name    = "My app"
  redirect_uris   = ["https://app.example.com/auth/callback"]
  allowed_origins = ["https://app.example.com"]
}

resource "emailauthn_sign_in_policy" "app" {
  project         = emailauthn_project.app.id
  passkey_enabled = true
  mfa             = "optional"
  mfa_totp        = true
}

resource "emailauthn_email_provider" "app" {
  project      = emailauthn_project.app.id
  from_address = "auth@example.com"
  resend = {
    api_key = var.resend_api_key
  }
}

resource "emailauthn_api_key" "backend" {
  project      = emailauthn_project.app.id
  display_name = "Backend"
  kind         = "secret"
}

resource "emailauthn_oidc_client" "web" {
  project       = emailauthn_project.app.id
  display_name  = "My app"
  kind          = "confidential"
  redirect_uris = ["https://app.example.com/oauth/callback"]
}

resource "emailauthn_webhook_endpoint" "app" {
  project     = emailauthn_project.app.id
  uri         = "https://app.example.com/webhooks/emailauthn"
  event_types = ["user.created", "user.deleted"]
}
```

The provider's repository has a fuller version, with outputs, as [`examples/starter/main.tf`](https://github.com/MicahParks/terraform-provider-emailauthn/blob/main/examples/starter/main.tf).

- The secret key, the OpenID Connect client's secret, and the webhook's signing secret are returned only when they are created, so the provider keeps them in state, marked sensitive. Store state where only the people who may read those secrets can. A new project's own first keys are in state too, as `default_secret_key` and `default_publishable_key`.
- Enumerated values are written in lowercase: `kind = "secret"`, `mfa = "optional"`, `role = "developer"`.
- The sign-in policy, branding, and abuse rules always exist. Their resources change only the attributes you set. Destroying one resets it to a new project's defaults, settings Terraform never managed included. The instance refuses to reset a sign-in policy while a user has several addresses (`ONE_EMAIL_PER_USER`), or while passkeys are registered under a relying party ID the reset would change (`PASSKEY_RP_ID_IN_USE`). To stop managing one without a reset, use `terraform state rm`. Resetting branding deletes its logos and keeps custom email copy.
- An email provider's secrets are write-only. Terraform keeps the value it sent and notices a change made outside it by the secret's hint, or, for a secret with no hint, only when it was cleared. Removing an optional secret from the configuration clears it at the instance.
- Change an OpenID Connect client's `secret_version` to rotate its secret without changing its client ID.
- The provider adds no member directly. Create an `emailauthn_invitation`, and once they accept, manage their role with `emailauthn_member`. The last owner cannot be removed.

### Import

Every resource's ID is its name in the management API, and every resource imports by it:

```bash
terraform import emailauthn_project.app projects/01a1be04-5890-7fe1-9d57-c81c4dada859
terraform import emailauthn_sign_in_policy.app projects/01a1be04-5890-7fe1-9d57-c81c4dada859/signInPolicy
terraform import emailauthn_oidc_client.web projects/01a1be04-5890-7fe1-9d57-c81c4dada859/oidcClients/01a1be0c-77c0-7a52-b1f3-0d2f6c1e8a90
```

A secret shown only at creation is empty after an import. Secrets you supply, such as an email provider's API key, are never read back: put them in the configuration and apply after importing.

### Pulumi

Pulumi uses the provider through its Terraform bridge, from the path of the binary you [built](#install):

```bash
pulumi package add terraform-provider /path/to/terraform-provider-emailauthn
```

This generates an SDK for your Pulumi project's language. Set `EMAILAUTHN_ENDPOINT` and `EMAILAUTHN_TOKEN`, or pass `endpoint` and `token` to the provider, as above.

## Bootstrap token

The bootstrap token lets a script set up a new instance before anyone has signed in: create the first projects, connect their email providers, and invite their owners, from CI or [Terraform](https://emailauthn.com/docs/manage/terraform.md). It acts as an instance admin through the [management API](https://emailauthn.com/docs/manage/management-api.md), and you retire it once a person has signed in to the dashboard.

You do not need it to start an instance. An address in `EMAILAUTHN_ADMINS` signs in to the dashboard without it; see [First sign-in](https://emailauthn.com/docs/self-hosting/first-sign-in.md).

### Generate it

The binary prints a new token and its SHA-256 digest. It needs no configuration and no database:

```bash
emailauthn token generate
```

With Docker Compose, from the directory that holds your `compose.yaml`:

```bash
docker compose run --rm --no-deps emailauthn token generate
```

```text
token:  ea_bt_…
sha256: 3f1c…

Set EMAILAUTHN_BOOTSTRAP_TOKEN_SHA256=3f1c… and send the token as `Authorization: Bearer` to the management API. Unset it once an instance admin has signed in.
```

The token is a secret: give it to the script that needs it, through your CI's secret store, and nowhere else. EmailAuthn never stores it.

[Setup](https://emailauthn.com/docs/self-hosting/quickstart.md#build-your-files-with-setup) can make one for you: with its bootstrap token switch on, the files it builds set `EMAILAUTHN_BOOTSTRAP_TOKEN_SHA256`, and `terraform/provider.env` holds the token beside a starter `terraform/main.tf` that creates the first project. Each build makes a new token.

### Configure the instance

Set the digest, the 64 hexadecimal characters on the `sha256` line, and restart the server:

```text
EMAILAUTHN_BOOTSTRAP_TOKEN_SHA256=3f1c…
```

The digest is not a secret. It is the hash of 256 random bits, so it reveals nothing about the token, and it is safe in a `.env` file, a Compose file, or a Kubernetes ConfigMap. A value that is not 64 hexadecimal characters stops the server at start with an error. [Configuration](https://emailauthn.com/docs/self-hosting/configuration.md#every-setting) lists it with the rest.

While the variable is unset, every `ea_bt_…` token is refused with `TOKEN_INVALID`.

### What it may do

Send the token as `Authorization: Bearer ea_bt_…` to the management API. It acts as an instance admin, so it may do everything an instance admin may: create projects, act as an owner of every project, list and delete accounts, and read the instance's security events.

It works only on the management API:

- The dashboard does not accept it. Nobody can sign in with it.
- The [MCP server](https://emailauthn.com/docs/manage/mcp.md) does not accept it.
- It cannot create personal access tokens. Only a person signed in to the dashboard creates one.
- It has no address of its own, so a test email sent with it must name a recipient in `to`.

### What it leaves behind

Every call the token makes, a read or a change, writes a `bootstrap token used` line to the server's log at the info level, with the method it called as `procedure` and the caller's address as `ip`:

```json
{"time":"2026-12-12T15:04:05.123Z","level":"INFO","msg":"bootstrap token used","procedure":"/emailauthn.admin.v1.ProjectService/CreateProject","ip":"203.0.113.7"}
```

Every change it makes is a security event with the actor kind `bootstrap_token`, the label `bootstrap`, and the source `admin_api`, in the project's security log or, for an instance change, the instance's own. An API key it creates names `bootstrap` as its creator, and an invitation it sends reads "An administrator invited you".

### A first script

Creating a project returns the project with its first secret key and its first publishable key. The secret is returned only in this response, so store it as the script runs. A `requestId` makes a retry return the same response instead of creating a second project.

```bash
export EMAILAUTHN_ENDPOINT=https://auth.example.com/api
export EMAILAUTHN_TOKEN=ea_bt_…

curl -sS "$EMAILAUTHN_ENDPOINT/emailauthn.admin.v1.ProjectService/CreateProject" \
  -H "Authorization: Bearer $EMAILAUTHN_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{
    "project": {
      "displayName": "Acme",
      "redirectUris": ["https://app.example.com/auth/callback"]
    },
    "requestId": "acme-initial-project"
  }'
```

The response's `project.name` names the project for every later call, and `secretKey.secret` is the key your backend uses. Then invite the person who will own it, who signs in to the dashboard with that address:

```bash
curl -sS "$EMAILAUTHN_ENDPOINT/emailauthn.admin.v1.MemberService/CreateInvitation" \
  -H "Authorization: Bearer $EMAILAUTHN_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{
    "parent": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859",
    "invitation": {
      "email": "owner@example.com",
      "role": "MEMBER_ROLE_OWNER"
    },
    "requestId": "acme-initial-owner"
  }'
```

The invitation is sent through the system email, so the instance needs its system email configured to deliver it. [Management API](https://emailauthn.com/docs/manage/management-api.md#examples) has more examples.

### With Terraform

The [Terraform provider](https://emailauthn.com/docs/manage/terraform.md#install), once you have built it, takes the token from the environment:

```bash
export EMAILAUTHN_ENDPOINT=https://auth.example.com/api
export EMAILAUTHN_TOKEN=ea_bt_…
terraform apply
```

After you retire the token, switch `EMAILAUTHN_TOKEN` to a personal access token of an account that is an instance admin, or an owner of the projects the configuration manages.

### Retire it

Once an instance admin has signed in to the dashboard, unset `EMAILAUTHN_BOOTSTRAP_TOKEN_SHA256` and restart the server. The token stops working at once, and everything it created stays.

While the variable is set, the dashboard asks every instance admin to unset it. From then on, use [personal access tokens](https://emailauthn.com/docs/manage/management-api.md#personal-access-tokens): each acts as one person, can be read-only, can expire, and can be revoked on its own.

To replace a token that may have leaked without retiring it, generate a new one, set its digest, and restart. The old token stops working.
