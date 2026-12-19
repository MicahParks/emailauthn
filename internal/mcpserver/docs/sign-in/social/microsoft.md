# Sign in with Microsoft

Sign in with Microsoft uses an app registration in Microsoft Entra ID. One registration can admit work and school accounts, personal Microsoft accounts, or both, depending on its supported account types and the tenant you enter in EmailAuthn.

## Get the callback URL

On the project's **Social providers** page, choose **Add provider** and pick **Microsoft**. Keep the ID `microsoft`, or enter another. The dialog shows the callback URL before you save; copy it, and leave the dialog open while you work at the provider:

```text
https://auth.example.com/api/projects/01a1be04-5890-7fe1-9d57-c81c4dada859/social/microsoft/callback
```

From the management API, `CreateSocialProvider` returns the same value as `callbackUri`. See [Social sign-in](emailauthn://docs/sign-in/social.md#add-a-provider).

## Register the app at Microsoft

In the Microsoft Entra admin center, open App registrations and add a new registration.

1. **Name and account types.** Enter the name users will see, and choose the supported account types: your organization only, any organization, any organization and personal accounts, or personal accounts only. The choice decides the tenant below.
2. **Redirect URI.** Add the callback URL as a redirect URI on the Web platform. Register.
3. **IDs.** The app's overview shows its Application (client) ID and its Directory (tenant) ID. Copy the client ID, and the tenant ID if you admit one organization.
4. **A client secret.** Under certificates and secrets, add a client secret with a description and an expiry, such as `emailauthn sign-in`, 24 months. Copy its value, not its secret ID, at once: Microsoft does not show it again.
5. **The `xms_edov` claim.** Under token configuration, add the optional claim `xms_edov` to the ID token. It tells EmailAuthn whether a work or school address is on a domain its organization verified; without it, those addresses are confirmed with an emailed code. See [below](#what-microsoft-vouches-for).

A client secret expires. Before it does, add a new one at Microsoft and update `clientSecret` with `UpdateSocialProvider`, or with **Edit** on the provider's row of the **Social providers** page.

## Enter it in EmailAuthn

In the dialog, fill in the **Application (client) ID**, the **Client secret**, and the **Tenant**, choose **Add provider**, then choose **Test** on its row. Once the test shows the account and address you expect, turn on its switch in the list.

| Field              | Value                                  |
| ------------------ | -------------------------------------- |
| `clientId`         | The Application (client) ID.           |
| `clientSecret`     | The client secret's value.             |
| `microsoft.tenant` | Who may sign in; defaults to `common`. |

| `tenant`                                       | Admits                                                               | Account types at Microsoft              |
| ---------------------------------------------- | -------------------------------------------------------------------- | --------------------------------------- |
| `common`                                       | Work and school accounts of any organization, and personal accounts. | Any organization and personal accounts. |
| `organizations`                                | Work and school accounts of any organization.                        | Any organization.                       |
| `consumers`                                    | Personal accounts only.                                              | Personal accounts only.                 |
| A tenant ID, or a domain such as `contoso.com` | One organization's accounts, and its guests.                         | Your organization only.                 |

EmailAuthn checks each sign-in against the tenant: a tenant ID admits only tokens from that organization, `consumers` only personal accounts, and `organizations` no personal accounts.

```json
{
  "parent": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859",
  "socialProvider": {
    "id": "microsoft",
    "kind": "SOCIAL_PROVIDER_KIND_MICROSOFT",
    "clientId": "6f1e8b2a-3c4d-4e5f-8a9b-0c1d2e3f4a5b",
    "clientSecret": "your-client-secret-value",
    "microsoft": {
      "tenant": "organizations"
    }
  }
}
```

To admit two organizations, and not every one, add two Microsoft providers, each with its own ID and tenant.

## What Microsoft vouches for

EmailAuthn reads Microsoft's ID token, checked against Microsoft's keys, the issuer of the account's own tenant, your client ID, and a one-time nonce. It asks for the `openid`, `email`, and `profile` scopes.

- **The account** is the tenant ID and the user's object ID together, so the same person in two organizations is two accounts.
- **The address** is the token's `email`.

Microsoft does not promise that address belongs to the person. An organization's admin can set any address on a user, and Microsoft warns that the claim is not verified. So EmailAuthn counts it as verified only when:

- the account is a personal Microsoft account, whose address Microsoft verified, or
- the token's `xms_edov` is true: the address is on a domain the account's organization has verified.

Any other address is confirmed with an emailed code before it links or creates a user. Without that, an admin of any organization could set your user's address on an account of theirs and sign in as your user. Adding `xms_edov` to the ID token spares most work and school users the code. See [how a social account finds its user](emailauthn://docs/sign-in/social.md#how-a-social-account-finds-its-user).
