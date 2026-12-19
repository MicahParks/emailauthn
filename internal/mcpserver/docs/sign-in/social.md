# Social sign-in

Social sign-in lets a user sign in with an account they already have at Google, Apple, GitHub, Microsoft, GitLab, Discord, or any OpenID Connect provider. You register an app at the provider, enter its credentials in EmailAuthn, and a sign-in page shows a button for it. EmailAuthn runs the OAuth round trip, checks what the provider sent back, and finds or creates the user by their address.

Every provider is your own app at that provider, under your name and on your terms. EmailAuthn holds its client secret encrypted, and nothing passes through a third party.

## Add a provider

Each provider has its own page with the console steps:

- [Google](emailauthn://docs/sign-in/social/google.md):&#x20;
- [Apple](emailauthn://docs/sign-in/social/apple.md):&#x20;
- [GitHub](emailauthn://docs/sign-in/social/github.md):&#x20;
- [Microsoft](emailauthn://docs/sign-in/social/microsoft.md):&#x20;
- [GitLab](emailauthn://docs/sign-in/social/gitlab.md):&#x20;
- [Discord](emailauthn://docs/sign-in/social/discord.md):&#x20;
- [Any OpenID Connect provider](emailauthn://docs/sign-in/social/oidc.md):&#x20;

The steps are the same for each:

1. On the project's **Social providers** page, choose **Add provider**, pick the **Provider**, and give it an **ID**, such as `google`. The ID becomes part of its callback URL, so it cannot change later.

2. Copy the **Callback URL** the dialog shows as soon as the ID is filled in. It is `{public URL}/api/projects/{project}/social/{id}/callback`.

3. At the provider, create an app and register that callback URL as its redirect URI.

4. Paste the app's client ID and client secret into the dialog, with any settings the kind needs, and choose **Add provider**.

5. Choose **Test** on the provider's row. It signs you in at the provider and shows what came back, without linking or creating anyone. The result is kept for 5 minutes.

6. Turn the provider's switch on in the list. The dashboard adds a provider turned off, so you can test it before its button appears, unless you turned on **Show its button as soon as it is added**.

The test is the quickest way to find a wrong secret, a callback URL the provider does not know, or an address the provider does not send.

### From the management API

`SocialProviderService.CreateSocialProvider` in the [management API](emailauthn://docs/manage/management-api.md) does the same, with the token of a project admin or owner:

```bash
curl https://auth.example.com/api/emailauthn.admin.v1.SocialProviderService/CreateSocialProvider \
  -H "Authorization: Bearer $EMAILAUTHN_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "parent": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859",
    "socialProvider": {
      "id": "google",
      "kind": "SOCIAL_PROVIDER_KIND_GOOGLE",
      "clientId": "1234567890-abc123def456.apps.googleusercontent.com",
      "clientSecret": "GOCSPX-your-client-secret"
    }
  }'
```

`EMAILAUTHN_TOKEN` holds a personal access token (`ea_pat_…`) or the bootstrap token (`ea_bt_…`). The response includes `callbackUri`, the value to register at the provider. The callback URL depends only on the project and the ID, so you can register it at the provider before you create the provider here. `clientId` and `clientSecret` are required on create, and EmailAuthn checks the settings when you save: an Apple key must parse, and an OpenID Connect or GitLab issuer must answer discovery.

| Field                                  | Meaning                                                                                                                       |
| -------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------- |
| `id`                                   | 1 to 32 lowercase letters, digits, and hyphens, starting with a letter and ending with a letter or digit. Fixed once created. |
| `kind`                                 | `SOCIAL_PROVIDER_KIND_GOOGLE`, `_APPLE`, `_GITHUB`, `_MICROSOFT`, `_GITLAB`, `_DISCORD`, or `_OIDC`. Fixed once created.      |
| `displayName`                          | The button's label, up to 64 characters. Defaults to the provider's name, or to the ID for an OpenID Connect provider.        |
| `clientId`                             | The app's client ID. For Apple, the Services ID.                                                                              |
| `clientSecret`                         | The app's client secret. For Apple, the private key. Write-only: reads return `clientSecretSet` instead.                      |
| `enabled`                              | Whether sign-in pages show it. On by default through the API; the dashboard adds a provider turned off.                       |
| `allowSignUp`                          | Whether it may create users. On by default. See [below](#allow-sign-up).                                                      |
| `apple`, `microsoft`, `gitlab`, `oidc` | The settings of that kind, on its own page.                                                                                   |

A project may hold several providers of one kind, each with its own ID, such as two Microsoft tenants. `UpdateSocialProvider` changes any field but `id` and `kind`, with an `updateMask` among `displayName`, `enabled`, `allowSignUp`, `clientId`, `clientSecret`, `apple`, `microsoft`, `gitlab`, and `oidc`.

## The round trip

With a provider enabled, a sign-in flow lists `AUTH_FACTOR_SOCIAL` in `factors`, and `GetProjectConfig` lists the provider in `socialProviders` with its ID, kind, and label.

1. **Start.** When the user picks the provider, at `FLOW_STEP_IDENTIFY` or `FLOW_STEP_FIRST_FACTOR`, send `startSocial` with the provider's ID and a `returnUri`:

   ```json
   {
     "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
     "flowToken": "ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0...",
     "input": {
       "startSocial": {
         "provider": "google",
         "returnUri": "https://app.example.com/auth/callback"
       }
     }
   }
   ```

   The response carries `authorizationUri`. Send the browser there. Keep the flow's name and token where the return page can find them, such as session storage or your server's session.

2. **At the provider.** The user signs in and agrees. The provider sends the browser to EmailAuthn's callback URL, which exchanges the code, checks the answer, and stores it on the flow.

3. **Back to you.** EmailAuthn redirects the browser to your `returnUri` with a `flow_result` query parameter:

   ```text
   https://app.example.com/auth/callback?flow_result=Xq3kV9…
   ```

4. **Finish.** Send that value as `socialResult` to the same flow:

   ```json
   {
     "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
     "flowToken": "ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0...",
     "input": {
       "socialResult": "Xq3kV9…"
     }
   }
   ```

   The flow goes on like any first factor: a second factor if the user has one, then the result with the user, a session, and its tokens.

`returnUri` must be one of the project's redirect URIs, listed under **Redirect URIs** on the project's **API keys** page, the same list magic links use. It is required, and an unregistered one fails with `REDIRECT_URI_NOT_ALLOWED`. The callback URL is EmailAuthn's own and never changes with your pages.

The `flow_result` only works with the flow that started the round trip, only once, and only while no other first factor has passed: a password, an emailed code or link, or a passkey that passes first ends the round trip, and a `socialResult` after it fails with `FLOW_STEP_INVALID`. A callback whose state is missing, used, or expired shows a plain error page, because nothing safe is left to redirect to.

The hosted sign-in page runs the same round trip with its own return page; you only register the callback URL.

## How a social account finds its user

The provider sends back a stable account ID and an address, with whether it verified the address. EmailAuthn resolves them in this order:

1. **A linked account.** The account was linked to a user before: that user signs in.
2. **No address.** The provider sent none: `SOCIAL_EMAIL_MISSING`. Check the scopes and the account's settings at the provider.
3. **A known address the provider verified.** A user holds the address, verified, and `autoLinkSocial` is on: the account links to them and they sign in.
4. **A new address the provider verified.** No user holds it: EmailAuthn creates one, if sign-ups allow it, and links the account.
5. **Anything else.** The provider did not verify the address, or `autoLinkSocial` is off: the flow moves to `FLOW_STEP_CONFIRM_EMAIL` and emails the address a code. Once the user types it, the account links to the user who holds the address, or a new user is created.

At `FLOW_STEP_CONFIRM_EMAIL`, `pendingSocialProvider` names the provider waiting, and the input is `emailCode`, as for any emailed code. The email is the `confirm_link` purpose and carries a code, never a link, so an account cannot be linked from whichever browser opens the mail. When the link is refused after the code, for example with `SOCIAL_IDENTITY_IN_USE`, the flow offers nothing more and the user starts again.

Each provider's page says what it vouches for. Apple, Google, GitLab, and Discord report whether the address is verified, and GitHub sends the account's primary address with its verified flag. Microsoft personal accounts are verified, and work and school accounts only when their domain is verified; the [Microsoft page](emailauthn://docs/sign-in/social/microsoft.md) explains.

A social sign-in proves one factor. Its `amr` includes `fed`, and the session starts at assurance level 1; a user with a second factor that counts is asked for it next.

### Allow sign-up

A new user from a social account needs both the project's `signUpsEnabled` and the provider's `allowSignUp`. With either off, an unknown account fails with `SIGN_UPS_DISABLED` after the round trip, and a known one still signs in and links. A sign-up whose address the provider verified passes the project's email domain rules and hourly limits, but no CAPTCHA, since no email is sent. See [Sign-ups](emailauthn://docs/sign-in/sign-ups.md).

## Link an account

A signed-in user can link a provider from their account settings with a `FLOW_INTENT_LINK_IDENTITY` flow. Create it with the user's own access token after a recent sign-in, or with a secret key and `user`. Then run the [round trip](#the-round-trip) from `FLOW_STEP_FIRST_FACTOR`. The flow completes with the account linked and no new session.

- An account already linked to another user fails with `SOCIAL_IDENTITY_IN_USE`.
- A user links at most one account per provider; a second also fails with `SOCIAL_IDENTITY_IN_USE`. Unlink the first.
- When the provider verified an address no user has, and the project allows [several addresses per user](emailauthn://docs/concepts/users.md#one-address-or-several), it is added to the user as a non-primary address. With one address per user, the account is linked and the address is not added.
- With no provider enabled, creating the flow fails with `FACTOR_NOT_ENABLED`.
- The flow always links to the user it was created for, so `email` is refused with `INVALID_ARGUMENT`.

Linking sends the user a [security notice](emailauthn://docs/security/notices.md) and writes `social.linked`.

## Unlink an account

[SocialIdentityService](emailauthn://docs/reference/social-identity-service.md) lists a user's linked accounts and unlinks them, with the secret key or the user's own access token.

**List a user's social identities** `POST /emailauthn.v1.SocialIdentityService/ListSocialIdentities`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.SocialIdentityService/ListSocialIdentities \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "parent": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
  }'
```

Go:

```go
request := emailauthnv1.ListSocialIdentitiesRequest_builder{
	Parent: proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"),
}.Build()
response, err := client.SocialIdentities.ListSocialIdentities(ctx, request)
if err != nil {
	return err
}
socialIdentities := response.GetSocialIdentities()
```

TypeScript:

```typescript
const { socialIdentities } = await client.socialIdentities.listSocialIdentities({
  parent: "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
});
for (const identity of socialIdentities) {
  console.log(identity.provider, identity.email);
}
```

Python:

```python
from emailauthn.v1.social_identity_service_pb import ListSocialIdentitiesRequest

response = client.social_identities.list_social_identities(
    ListSocialIdentitiesRequest(
        parent="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
    )
)
for identity in response.social_identities:
    print(identity.provider, identity.email)
```

Kotlin:

```kotlin
import com.emailauthn.v1.listSocialIdentitiesRequest

val response = emailAuthn.socialIdentities.listSocialIdentities(
    listSocialIdentitiesRequest { parent = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e" },
).getOrThrow()
response.socialIdentitiesList.forEach { println("${it.provider} ${it.email}") }
```

Swift:

```swift
let response = try await emailauthn.socialIdentities.listSocialIdentities(
    request: .with {
        $0.parent = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
    }
).result.get()
for identity in response.socialIdentities {
    print(identity.provider, identity.email)
}
```

Dart:

```dart
final response = await client.socialIdentities.listSocialIdentities(
  ListSocialIdentitiesRequest(
    parent: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e',
  ),
);
for (final identity in response.socialIdentities) {
  print('${identity.provider} ${identity.email}');
}
```

Rust:

```rust
let response = client
    .social_identities
    .list_social_identities(
        v1::ListSocialIdentitiesRequest::default()
            .with_parent("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"),
    )
    .await?
    .into_owned();
let social_identities = response.social_identities;
```

**Unlink a social identity** `POST /emailauthn.v1.SocialIdentityService/DeleteSocialIdentity`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.SocialIdentityService/DeleteSocialIdentity \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/socialIdentities/01a1be08-5e3f-7d4a-8b6c-7f8a9b0c1d2e"
  }'
```

Go:

```go
request := emailauthnv1.DeleteSocialIdentityRequest_builder{
	Name: proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/socialIdentities/01a1be08-5e3f-7d4a-8b6c-7f8a9b0c1d2e"),
}.Build()
if _, err := client.SocialIdentities.DeleteSocialIdentity(ctx, request); err != nil {
	return err
}
```

TypeScript:

```typescript
await client.socialIdentities.deleteSocialIdentity({
  name: "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/socialIdentities/01a1be08-5e3f-7d4a-8b6c-7f8a9b0c1d2e",
});
```

Python:

```python
from emailauthn.v1.social_identity_service_pb import DeleteSocialIdentityRequest

client.social_identities.delete_social_identity(
    DeleteSocialIdentityRequest(
        name="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/socialIdentities/01a1be08-5e3f-7d4a-8b6c-7f8a9b0c1d2e"
    )
)
```

Kotlin:

```kotlin
import com.emailauthn.v1.deleteSocialIdentityRequest

emailAuthn.socialIdentities.deleteSocialIdentity(
    deleteSocialIdentityRequest { name = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/socialIdentities/01a1be08-5e3f-7d4a-8b6c-7f8a9b0c1d2e" },
).getOrThrow()
```

Swift:

```swift
_ = try await emailauthn.socialIdentities.deleteSocialIdentity(
    request: .with {
        $0.name = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/socialIdentities/01a1be08-5e3f-7d4a-8b6c-7f8a9b0c1d2e"
    }
).result.get()
```

Dart:

```dart
await client.socialIdentities.deleteSocialIdentity(
  DeleteSocialIdentityRequest(
    name: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/socialIdentities/01a1be08-5e3f-7d4a-8b6c-7f8a9b0c1d2e',
  ),
);
```

Rust:

```rust
client
    .social_identities
    .delete_social_identity(
        v1::DeleteSocialIdentityRequest::default()
            .with_name("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/socialIdentities/01a1be08-5e3f-7d4a-8b6c-7f8a9b0c1d2e"),
    )
    .await?;
```

The user's own token needs a recent sign-in to unlink. Unlinking a user's last way in fails with `LAST_SIGN_IN_METHOD`: they need email sign-in on, a password while passwords are on, a passkey while passkeys are on, or another linked account at an enabled provider. `force` skips that check, with a secret key only. Unlinking writes `social.unlinked` and sends a security notice.

## Disable or delete a provider

Turn `enabled` off to hide a provider from sign-in pages and refuse its round trips; linked accounts stay, ready for when you turn it back on. A flow already at the provider when you disable it fails with `FACTOR_NOT_ENABLED` on return.

Deleting a provider deletes the links to it. When any user has linked an account, `DeleteSocialProvider` fails with `SOCIAL_IDENTITY_IN_USE`, with `linked_identity_count` in its metadata, until you pass `force`. The response then says how many links it removed, in `deletedIdentityCount`. Users who signed in only through that provider can still sign in by email, while email sign-in is on.

A project always keeps one first factor. Disabling or deleting its only enabled provider, while email, passwords, and passkeys are off, fails with `FACTOR_NOT_ENABLED`.

Changing `clientId` or `clientSecret` takes effect on the next round trip. Changing the app at the provider, or moving to another app, keeps every link only if the provider keeps giving the same account IDs.

## Errors

| Reason                     | Cause                                                                                                                                                                                                  | What to do                                                                             |
| -------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | -------------------------------------------------------------------------------------- |
| `SOCIAL_PROVIDER_ERROR`    | The provider refused or failed. Metadata `provider` names it and `provider_error` carries its code, such as `access_denied` when the user cancelled, `temporarily_unavailable`, or `invalid_response`. | Offer another way, or try again. Run the provider's test for the details.              |
| `SOCIAL_EMAIL_MISSING`     | The provider sent no address.                                                                                                                                                                          | Check the scopes, and the account's address settings at the provider.                  |
| `SOCIAL_RESULT_INVALID`    | `socialResult` is not this flow's, or was used.                                                                                                                                                        | Start again.                                                                           |
| `SOCIAL_STATE_INVALID`     | The callback's state was missing, used, or expired. Shown as a page, not returned to an API call.                                                                                                      | Start again.                                                                           |
| `SOCIAL_IDENTITY_IN_USE`   | The account is linked to another user, the user already has one at this provider, or a provider with links is deleted without `force`.                                                                 |                                                                                        |
| `SOCIAL_ISSUER_INVALID`    | An OpenID Connect or GitLab issuer failed discovery, or is on a private address.                                                                                                                       | See [Any OpenID Connect provider](emailauthn://docs/sign-in/social/oidc.md). |
| `SIGN_UPS_DISABLED`        | The account is new, and the project or the provider does not allow sign-ups.                                                                                                                           |                                                                                        |
| `REDIRECT_URI_NOT_ALLOWED` | `returnUri` is not one of the project's redirect URIs.                                                                                                                                                 | Register it.                                                                           |
| `FACTOR_NOT_ENABLED`       | The provider is disabled, deleted, or unknown.                                                                                                                                                         |                                                                                        |
