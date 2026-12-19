# Sign in with Discord

Sign in with Discord uses an application in the Discord Developer Portal.

## Get the callback URL

On the project's **Social providers** page, choose **Add provider** and pick **Discord**. Keep the ID `discord`, or enter another. The dialog shows the callback URL before you save; copy it, and leave the dialog open while you work at the provider:

```text
https://auth.example.com/api/projects/01a1be04-5890-7fe1-9d57-c81c4dada859/social/discord/callback
```

From the management API, `CreateSocialProvider` returns the same value as `callbackUri`. See [Social sign-in](emailauthn://docs/sign-in/social.md#add-a-provider).

## Create the application at Discord

1. In the Discord Developer Portal, create a new application with the name users will see when they authorize it.
2. Open the application's OAuth2 settings and add the callback URL as a redirect. Save.
3. Copy the client ID, and reset the client secret to reveal a new one. Copy it at once.

EmailAuthn asks for the `identify` and `email` scopes. You do not need a bot or any other part of the application.

## Enter it in EmailAuthn

In the dialog, paste the **Client ID** and **Client secret**, choose **Add provider**, then choose **Test** on its row. Once the test shows the account and address you expect, turn on its switch in the list.

| Field          | Value                                   |
| -------------- | --------------------------------------- |
| `clientId`     | The client ID, also the application ID. |
| `clientSecret` | The client secret.                      |

```json
{
  "parent": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859",
  "socialProvider": {
    "id": "discord",
    "kind": "SOCIAL_PROVIDER_KIND_DISCORD",
    "clientId": "1234567890123456789",
    "clientSecret": "your-client-secret"
  }
}
```

## What Discord vouches for

Discord has no ID token. EmailAuthn reads the user from Discord's API with the token the sign-in grants.

- **The account** is the user's Discord ID. Changing a Discord username does not break the link.
- **The address** is the account's address, and it counts as verified when Discord marks the account verified.

A Discord account may have no address at all; its sign-in fails with `SOCIAL_EMAIL_MISSING`. An address Discord has not verified is confirmed with an emailed code before it links or creates a user. See [how a social account finds its user](emailauthn://docs/sign-in/social.md#how-a-social-account-finds-its-user).
