# Bootstrap token

The bootstrap token lets a script set up a new instance before anyone has signed in: create the first projects, connect their email providers, and invite their owners, from CI or [Terraform](emailauthn://docs/manage/terraform.md). It acts as an instance admin through the [management API](emailauthn://docs/manage/management-api.md), and you retire it once a person has signed in to the dashboard.

You do not need it to start an instance. An address in `EMAILAUTHN_ADMINS` signs in to the dashboard without it; see [First sign-in](emailauthn://docs/self-hosting/first-sign-in.md).

## Generate it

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

[Setup](emailauthn://docs/self-hosting/quickstart.md#build-your-files-with-setup) can make one for you: with its bootstrap token switch on, the files it builds set `EMAILAUTHN_BOOTSTRAP_TOKEN_SHA256`, and `terraform/provider.env` holds the token beside a starter `terraform/main.tf` that creates the first project. Each build makes a new token.

## Configure the instance

Set the digest, the 64 hexadecimal characters on the `sha256` line, and restart the server:

```text
EMAILAUTHN_BOOTSTRAP_TOKEN_SHA256=3f1c…
```

The digest is not a secret. It is the hash of 256 random bits, so it reveals nothing about the token, and it is safe in a `.env` file, a Compose file, or a Kubernetes ConfigMap. A value that is not 64 hexadecimal characters stops the server at start with an error. [Configuration](emailauthn://docs/self-hosting/configuration.md#every-setting) lists it with the rest.

While the variable is unset, every `ea_bt_…` token is refused with `TOKEN_INVALID`.

## What it may do

Send the token as `Authorization: Bearer ea_bt_…` to the management API. It acts as an instance admin, so it may do everything an instance admin may: create projects, act as an owner of every project, list and delete accounts, and read the instance's security events.

It works only on the management API:

- The dashboard does not accept it. Nobody can sign in with it.
- The [MCP server](emailauthn://docs/manage/mcp.md) does not accept it.
- It cannot create personal access tokens. Only a person signed in to the dashboard creates one.
- It has no address of its own, so a test email sent with it must name a recipient in `to`.

## What it leaves behind

Every call the token makes, a read or a change, writes a `bootstrap token used` line to the server's log at the info level, with the method it called as `procedure` and the caller's address as `ip`:

```json
{"time":"2026-12-12T15:04:05.123Z","level":"INFO","msg":"bootstrap token used","procedure":"/emailauthn.admin.v1.ProjectService/CreateProject","ip":"203.0.113.7"}
```

Every change it makes is a security event with the actor kind `bootstrap_token`, the label `bootstrap`, and the source `admin_api`, in the project's security log or, for an instance change, the instance's own. An API key it creates names `bootstrap` as its creator, and an invitation it sends reads "An administrator invited you".

## A first script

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

The invitation is sent through the system email, so the instance needs its system email configured to deliver it. [Management API](emailauthn://docs/manage/management-api.md#examples) has more examples.

## With Terraform

The [Terraform provider](emailauthn://docs/manage/terraform.md#install), once you have built it, takes the token from the environment:

```bash
export EMAILAUTHN_ENDPOINT=https://auth.example.com/api
export EMAILAUTHN_TOKEN=ea_bt_…
terraform apply
```

After you retire the token, switch `EMAILAUTHN_TOKEN` to a personal access token of an account that is an instance admin, or an owner of the projects the configuration manages.

## Retire it

Once an instance admin has signed in to the dashboard, unset `EMAILAUTHN_BOOTSTRAP_TOKEN_SHA256` and restart the server. The token stops working at once, and everything it created stays.

While the variable is set, the dashboard asks every instance admin to unset it. From then on, use [personal access tokens](emailauthn://docs/manage/management-api.md#personal-access-tokens): each acts as one person, can be read-only, can expire, and can be revoked on its own.

To replace a token that may have leaked without retiring it, generate a new one, set its digest, and restart. The old token stops working.
