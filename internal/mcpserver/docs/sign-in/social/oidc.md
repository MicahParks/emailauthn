# Any OpenID Connect provider

Any identity provider that speaks OpenID Connect can be a social provider: a company's single sign-on, a self-hosted identity server, or a provider without a kind of its own here. You need its issuer URL and a confidential client registered with it.

## Get the callback URL

On the project's **Social providers** page, choose **Add provider**, pick **OpenID Connect**, and give it an ID, such as `okta` or `corp-sso`. The dialog shows the callback URL before you save; copy it, and leave the dialog open while you register the client:

```text
https://auth.example.com/api/projects/01a1be04-5890-7fe1-9d57-c81c4dada859/social/corp-sso/callback
```

From the management API, `CreateSocialProvider` returns the same value as `callbackUri`. See [Social sign-in](emailauthn://docs/sign-in/social.md#add-a-provider).

## Register a client with the provider

At your identity provider, register a web application client:

- **Grant type:** authorization code.
- **Redirect URI:** the callback URL, exactly.
- **Client authentication:** a client secret.
- **Scopes:** `openid` and `email`, plus any you add below.
- **Claims:** the ID token must carry `email`, and `email_verified` for the address to count as verified.

EmailAuthn always sends a PKCE challenge (S256) and a nonce. The provider must accept them, as current providers do.

## Enter it in EmailAuthn

In the dialog, fill in the **Client ID**, the **Client secret**, the **Issuer**, any **Extra scopes**, and the **Button label**, choose **Add provider**, then choose **Test** on its row. Once the test shows the account and address you expect, turn on its switch in the list.

| Field                       | Value                                                                                                                      |
| --------------------------- | -------------------------------------------------------------------------------------------------------------------------- |
| `clientId`                  | The client ID.                                                                                                             |
| `clientSecret`              | The client secret.                                                                                                         |
| `displayName`               | The button's label, such as `Acme SSO`. Defaults to the provider's ID.                                                     |
| `oidc.issuer`               | The provider's issuer URL.                                                                                                 |
| `oidc.scopes`               | Scopes to ask for beyond `openid` and `email`; up to 20.                                                                   |
| `oidc.trustUnverifiedEmail` | Count every address as verified. Off by default. In the dashboard, **Trust addresses the issuer has not marked verified**. |

```json
{
  "parent": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859",
  "socialProvider": {
    "id": "corp-sso",
    "kind": "SOCIAL_PROVIDER_KIND_OIDC",
    "displayName": "Acme SSO",
    "clientId": "emailauthn",
    "clientSecret": "your-client-secret",
    "oidc": {
      "issuer": "https://sso.acme.example",
      "scopes": ["profile"]
    }
  }
}
```

### The issuer

The issuer must be an `https` URL with no query; anything else fails with `INVALID_ARGUMENT` when you save.

EmailAuthn reads `{issuer}/.well-known/openid-configuration` when you save the provider, when you change its connection, and on each test, and at most once an hour while it signs users in. Saving fails with `SOCIAL_ISSUER_INVALID` when:

- the discovery document cannot be fetched or read,
- the document's `issuer` is not the URL you entered, character for character, a trailing slash included,
- its authorization, token, or keys endpoint is not `https`.

The token endpoint is called with HTTP Basic authentication (`client_secret_basic`), unless the document lists only `client_secret_post`.

Changing the issuer of a saved provider needs the client secret again, in the same save (`clientSecret`, with `client_secret` in the update mask through the API); without it the change fails with `INVALID_ARGUMENT`. The stored secret is never sent to an issuer it was not entered for.

An issuer that is not on a public address (a private, loopback, link-local, shared, or other special-purpose one) is refused, so a project admin cannot point the server at your internal network. For an identity provider inside your network, set `EMAILAUTHN_SOCIAL_ALLOW_PRIVATE_ISSUERS=true` on the instance, which also allows `http`. See [Configuration](emailauthn://docs/self-hosting/configuration.md).

### Extra scopes

Each scope is up to 128 printable characters with no spaces, quotes, or backslashes. `openid` and `email` are always sent and need not be listed, and repeats are dropped. EmailAuthn reads only the address from the ID token, so extra scopes matter only when the provider needs one, such as `profile`, before it puts `email` in the ID token. The provider's test shows every claim the ID token carried.

## What the provider vouches for

EmailAuthn reads the provider's ID token, checked against the provider's keys, its issuer, your client ID, and a one-time nonce. It reads nothing from the user info endpoint, so the ID token itself must carry the address.

- **The account** is the token's `sub`.
- **The address** is the token's `email`, and it counts as verified when `email_verified` is true.

An address the provider did not verify is confirmed with an emailed code before it links or creates a user. See [how a social account finds its user](emailauthn://docs/sign-in/social.md#how-a-social-account-finds-its-user).

> **Warning:** Turn on `trustUnverifiedEmail` only for a provider that verifies every address it issues and leaves out `email_verified`, such as a company directory where an admin assigns each address. Turned on for a provider that lets anyone choose an address, it lets a stranger claim the address of one of your users and, with `autoLinkSocial` on, sign in as them.
