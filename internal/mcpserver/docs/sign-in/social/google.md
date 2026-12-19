# Sign in with Google

Sign in with Google uses an OAuth client in your own Google Cloud project. You need a Google account with access to the Google Cloud console, and your instance's callback URL for the provider.

## Get the callback URL

On the project's **Social providers** page, choose **Add provider** and pick **Google**. Keep the ID `google`, or enter another. The dialog shows the callback URL before you save; copy it, and leave the dialog open while you work at the provider:

```text
https://auth.example.com/api/projects/01a1be04-5890-7fe1-9d57-c81c4dada859/social/google/callback
```

From the management API, `CreateSocialProvider` returns the same value as `callbackUri`. See [Social sign-in](emailauthn://docs/sign-in/social.md#add-a-provider).

## Create the client at Google

In the Google Cloud console, choose or create a project, then open Google Auth Platform.

1. **Branding.** Enter the app name and support email users will see on Google's consent screen. Add the registrable domain of your instance's public URL, such as `example.com`, to the authorized domains. Google asks for a home page, a privacy policy, and terms of service before the app goes to production.
2. **Audience.** Choose External to let any Google account sign in, or Internal to admit only the accounts of your Google Workspace organization.
3. **Data access.** EmailAuthn asks for `openid` and `email` only. Both are basic scopes that need no review from Google.
4. **Clients.** Create a client of the web application type. Under its authorized redirect URIs, add the callback URL exactly. Create it.
5. **Copy the client ID and the client secret.** Google shows the full secret only when it is created; download it or copy it now. If you lose it, add a new secret to the client.

Google requires `https` for the redirect URI, except for `localhost`, and may take a few minutes to apply a change to it.

While the app's publishing status is Testing, Google may limit who can sign in. Publish it to production before you launch.

## Enter it in EmailAuthn

In the dialog, paste the **Client ID** and **Client secret**, choose **Add provider**, then choose **Test** on its row. Once the test shows the account and address you expect, turn on its switch in the list.

| Field          | Value                                                   |
| -------------- | ------------------------------------------------------- |
| `clientId`     | The client ID, ending in `.apps.googleusercontent.com`. |
| `clientSecret` | The client secret.                                      |

```json
{
  "parent": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859",
  "socialProvider": {
    "id": "google",
    "kind": "SOCIAL_PROVIDER_KIND_GOOGLE",
    "clientId": "1234567890-abc123def456.apps.googleusercontent.com",
    "clientSecret": "GOCSPX-your-client-secret"
  }
}
```

## What Google vouches for

EmailAuthn reads Google's ID token, checked against Google's keys, issuer, your client ID, and a one-time nonce.

- **The account** is the token's `sub`, which stays the same when the user changes their address.
- **The address** is the token's `email`, and it counts as verified when `email_verified` is true. Gmail addresses always are; another address on a Google account is verified once Google has confirmed it.

An address Google did not verify is confirmed with an emailed code before it links or creates a user. See [how a social account finds its user](emailauthn://docs/sign-in/social.md#how-a-social-account-finds-its-user).

EmailAuthn does not check the Workspace domain of the account. To admit only your organization, choose the Internal audience at Google. Allowing only your domain in the project's [abuse rules](emailauthn://docs/security/abuse-protection.md) also keeps other domains from signing up.
