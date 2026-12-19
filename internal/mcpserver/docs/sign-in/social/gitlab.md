# Sign in with GitLab

Sign in with GitLab uses an OAuth application on GitLab.com or on your own GitLab instance. EmailAuthn speaks OpenID Connect to it.

## Get the callback URL

On the project's **Social providers** page, choose **Add provider** and pick **GitLab**. Keep the ID `gitlab`, or enter another. The dialog shows the callback URL before you save; copy it, and leave the dialog open while you work at the provider:

```text
https://auth.example.com/api/projects/01a1be04-5890-7fe1-9d57-c81c4dada859/social/gitlab/callback
```

From the management API, `CreateSocialProvider` returns the same value as `callbackUri`. See [Social sign-in](emailauthn://docs/sign-in/social.md#add-a-provider).

## Create the application at GitLab

An application can belong to your user, to a group, or, on your own instance, to the whole instance from the admin area. Choose the owner who should keep it.

1. Open the owner's applications settings and add a new application.
2. Enter a name users will see, the callback URL as the redirect URI, and keep the application confidential.
3. Select the `openid` and `email` scopes. Save.
4. Copy the application ID and the secret. GitLab shows the secret only now; renewing it later breaks sign-in until you paste the new one into EmailAuthn.

## Enter it in EmailAuthn

In the dialog, fill in the **Application ID**, the **Secret**, and, for your own instance, the **GitLab URL**, choose **Add provider**, then choose **Test** on its row. Once the test shows the account and address you expect, turn on its switch in the list.

| Field            | Value                                                                                         |
| ---------------- | --------------------------------------------------------------------------------------------- |
| `clientId`       | The application ID.                                                                           |
| `clientSecret`   | The secret.                                                                                   |
| `gitlab.baseUri` | Your own instance's URL, such as `https://gitlab.example.com`. Leave it empty for GitLab.com. |

```json
{
  "parent": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859",
  "socialProvider": {
    "id": "gitlab",
    "kind": "SOCIAL_PROVIDER_KIND_GITLAB",
    "clientId": "a1b2c3d4e5f60718293a4b5c6d7e8f90a1b2c3d4e5f60718293a4b5c6d7e8f9",
    "clientSecret": "gloas-your-application-secret",
    "gitlab": {
      "baseUri": "https://gitlab.example.com"
    }
  }
}
```

### Your own instance

EmailAuthn reads `{baseUri}/.well-known/openid-configuration` when you save the provider, when you change its connection, and on each test. Saving fails with `SOCIAL_ISSUER_INVALID` when that fails.

- The URL must be `https`, with no query; anything else fails with `INVALID_ARGUMENT`. A trailing slash is dropped.
- The discovery document must name `baseUri` as its issuer, character for character. Use the external URL your GitLab instance is configured with.
- Changing the base URI of a saved provider needs the client secret again, in the same save (`clientSecret`, with `client_secret` in the update mask through the API); without it the change fails with `INVALID_ARGUMENT`. The stored secret is never sent to an instance it was not entered for.
- A GitLab instance that is not on a public address (a private, loopback, link-local, shared, or other special-purpose one) is refused, so a project admin cannot point the server at your internal network. To allow one, and `http` with it, set `EMAILAUTHN_SOCIAL_ALLOW_PRIVATE_ISSUERS=true` on the instance. See [Configuration](emailauthn://docs/self-hosting/configuration.md).

## What GitLab vouches for

EmailAuthn reads GitLab's ID token, checked against the instance's keys, its issuer, your application ID, and a one-time nonce. It reads nothing from GitLab's user info endpoint.

- **The account** is the token's `sub`, the user's GitLab ID.
- **The address** is the token's `email`, and it counts as verified when `email_verified` is true.

GitLab puts the address in the ID token only when the application has the `email` scope, and its documentation also ties the address to the user's profile settings. A user whose sign-in fails with `SOCIAL_EMAIL_MISSING` should check the email settings of their GitLab profile. An address GitLab did not verify is confirmed with an emailed code. See [how a social account finds its user](emailauthn://docs/sign-in/social.md#how-a-social-account-finds-its-user).
