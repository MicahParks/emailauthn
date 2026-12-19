# Sign in with GitHub

Sign in with GitHub uses an OAuth app owned by your GitHub account or organization.

## Get the callback URL

On the project's **Social providers** page, choose **Add provider** and pick **GitHub**. Keep the ID `github`, or enter another. The dialog shows the callback URL before you save; copy it, and leave the dialog open while you work at the provider:

```text
https://auth.example.com/api/projects/01a1be04-5890-7fe1-9d57-c81c4dada859/social/github/callback
```

From the management API, `CreateSocialProvider` returns the same value as `callbackUri`. See [Social sign-in](emailauthn://docs/sign-in/social.md#add-a-provider).

## Create the OAuth app at GitHub

1. In GitHub's settings, open the developer settings and register a new OAuth app. For an app your organization owns, do this from the organization's settings instead.
2. Enter the application name and homepage URL users will see when they authorize it, and the callback URL as the authorization callback URL. Register it.
3. On the app's page, copy the client ID, then generate a client secret and copy it at once. GitHub does not show it again.

These steps make an OAuth app, not a GitHub App. EmailAuthn asks for the `read:user` and `user:email` scopes, which an OAuth app grants.

## Enter it in EmailAuthn

In the dialog, paste the **Client ID** and **Client secret**, choose **Add provider**, then choose **Test** on its row. Once the test shows the account and address you expect, turn on its switch in the list.

| Field          | Value              |
| -------------- | ------------------ |
| `clientId`     | The client ID.     |
| `clientSecret` | The client secret. |

```json
{
  "parent": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859",
  "socialProvider": {
    "id": "github",
    "kind": "SOCIAL_PROVIDER_KIND_GITHUB",
    "clientId": "Ov23liAbCdEf123456",
    "clientSecret": "your-client-secret"
  }
}
```

## What GitHub vouches for

GitHub has no ID token. EmailAuthn reads the account and its addresses from GitHub's API with the token the sign-in grants.

- **The account** is the user's numeric GitHub ID. Renaming a GitHub login does not break the link.
- **The address** is the account's primary address, and it counts as verified when GitHub marks it verified. The `user:email` scope reads it even when the user keeps their addresses private on their profile.

A primary address GitHub has not verified is confirmed with an emailed code before it links or creates a user. See [how a social account finds its user](emailauthn://docs/sign-in/social.md#how-a-social-account-finds-its-user).
