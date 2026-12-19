# Terraform and OpenTofu

The EmailAuthn provider for Terraform and OpenTofu manages an instance's projects and everything in them through the [management API](emailauthn://docs/manage/management-api.md): the sign-in policy, API keys, the email provider, branding, abuse rules, webhooks, social sign-in providers, groups, members and invitations, and OpenID Connect clients. One `apply` can take a fresh instance to a working project.

> **Note:** The provider is not on the Terraform or OpenTofu registry. Its source is
> public, at
> [github.com/MicahParks/terraform-provider-emailauthn](https://github.com/MicahParks/terraform-provider-emailauthn):
> build it from there once, as below, and `terraform init` finds your build.

## Install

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

## Authenticate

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

To use the bootstrap token, generate it, give the instance its SHA-256 digest, and restart; [Bootstrap token](emailauthn://docs/self-hosting/bootstrap-token.md) has the steps. Once an instance admin has signed in, retire it and create a [personal access token](emailauthn://docs/manage/management-api.md#personal-access-tokens) in the dashboard. Creating a project takes an instance admin or the bootstrap token; everything inside a project takes the [role](emailauthn://docs/manage/roles.md#what-each-role-may-do) that change needs.

A read-only token can plan but not apply. Every change the provider makes is in the [security log](emailauthn://docs/security/security-log.md), with the token as its actor.

## Resources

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

## Provision a project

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

## Import

Every resource's ID is its name in the management API, and every resource imports by it:

```bash
terraform import emailauthn_project.app projects/01a1be04-5890-7fe1-9d57-c81c4dada859
terraform import emailauthn_sign_in_policy.app projects/01a1be04-5890-7fe1-9d57-c81c4dada859/signInPolicy
terraform import emailauthn_oidc_client.web projects/01a1be04-5890-7fe1-9d57-c81c4dada859/oidcClients/01a1be0c-77c0-7a52-b1f3-0d2f6c1e8a90
```

A secret shown only at creation is empty after an import. Secrets you supply, such as an email provider's API key, are never read back: put them in the configuration and apply after importing.

## Pulumi

Pulumi uses the provider through its Terraform bridge, from the path of the binary you [built](#install):

```bash
pulumi package add terraform-provider /path/to/terraform-provider-emailauthn
```

This generates an SDK for your Pulumi project's language. Set `EMAILAUTHN_ENDPOINT` and `EMAILAUTHN_TOKEN`, or pass `endpoint` and `token` to the provider, as above.
