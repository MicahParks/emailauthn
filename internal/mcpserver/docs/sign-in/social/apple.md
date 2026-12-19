# Sign in with Apple

Sign in with Apple uses a Services ID and a private key from your Apple Developer account. You need a membership in the Apple Developer Program, and an instance reachable at a public `https` URL: Apple accepts no `localhost`, IP address, or `http` return URL, so test against a deployed instance.

## Get the callback URL

On the project's **Social providers** page, choose **Add provider** and pick **Apple**. Keep the ID `apple`, or enter another. The dialog shows the callback URL before you save; copy it, and leave the dialog open while you work at the provider:

```text
https://auth.example.com/api/projects/01a1be04-5890-7fe1-9d57-c81c4dada859/social/apple/callback
```

From the management API, `CreateSocialProvider` returns the same value as `callbackUri`. See [Social sign-in](emailauthn://docs/sign-in/social.md#add-a-provider).

## Create the identifiers at Apple

In your Apple Developer account, open Certificates, Identifiers & Profiles.

1. **An App ID.** Sign in with Apple hangs off a primary App ID. If you have an app on Apple's platforms, use its App ID and turn on the Sign in with Apple capability. Otherwise register an App ID for your product and turn it on there.
2. **A Services ID.** Register a new identifier of the Services ID type, with a description users may see and an identifier such as `com.example.signin`. This identifier is the client ID.
3. **Configure the Services ID.** Turn on Sign in with Apple for it and configure it: choose the primary App ID from step 1, enter your instance's host, such as `auth.example.com`, as a domain, and the callback URL as a return URL. Save.
4. **A private key.** Under Keys, register a new key with Sign in with Apple turned on, configured for the same primary App ID. Download the `.p8` file. Apple lets you download it once; keep it somewhere safe.
5. **Two IDs.** Note the key's Key ID, shown with the key, and your Team ID, shown in your account's membership details. Both are 10 characters.

## Enter it in EmailAuthn

In the dialog, fill in the **Services ID**, the **Private key (.p8)**, the **Team ID**, and the **Key ID**, choose **Add provider**, then choose **Test** on its row. Once the test shows the account and address you expect, turn on its switch in the list.

| Field          | Value                                                                                    |
| -------------- | ---------------------------------------------------------------------------------------- |
| `clientId`     | The Services ID's identifier, such as `com.example.signin`. Not the App ID.              |
| `clientSecret` | The whole `.p8` file, from `-----BEGIN PRIVATE KEY-----` to `-----END PRIVATE KEY-----`. |
| `apple.teamId` | Your Team ID.                                                                            |
| `apple.keyId`  | The key's Key ID.                                                                        |

```json
{
  "parent": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859",
  "socialProvider": {
    "id": "apple",
    "kind": "SOCIAL_PROVIDER_KIND_APPLE",
    "clientId": "com.example.signin",
    "clientSecret": "-----BEGIN PRIVATE KEY-----\nMIGTAgEAMBMGByqGSM49AgEGCCqGSM49AwEHBHkwdwIBAQQg...\n-----END PRIVATE KEY-----",
    "apple": {
      "teamId": "A1B2C3D4E5",
      "keyId": "F6G7H8J9K0"
    }
  }
}
```

The key must be the P-256 key Apple issues for Sign in with Apple; anything else is refused when you save. Apple's client secret is a short-lived token signed with that key. EmailAuthn signs a new one, valid for 5 minutes, for each sign-in, so there is no secret to renew. If you revoke the key at Apple, register a new one and update `clientSecret` and `apple.keyId`.

Apple returns to the callback URL with a form post rather than a redirect. That is expected: the callback accepts both.

## What Apple vouches for

EmailAuthn reads Apple's ID token, checked against Apple's keys, issuer, your Services ID, and a one-time nonce.

- **The account** is the token's `sub`, the same for every sign-in to apps of your team.
- **The address** is the token's `email`. It counts as verified when `email_verified` is true, and always when it is a private relay address.

Apple sends the user's name only on their first sign-in, and EmailAuthn does not keep it. Ask for a name in your own app if you need one.

### Hide My Email

A user may choose to hide their address. Apple then gives you a relay address at `privaterelay.appleid.com`, unique to your team, that forwards to their real mailbox. EmailAuthn treats it as verified, since Apple created it, and it becomes the user's address like any other.

Apple delivers mail to relay addresses only from senders you register. Under Sign in with Apple for Email Communication in your Apple Developer account, add the domain your project's emails come from, the one set on the project's **Email provider** page. Apple checks that each message passes SPF or DKIM for that domain. Without this, codes, links, and security notices to relay addresses bounce. See [Sending domain](emailauthn://docs/manage/sending-domain.md) for SPF and DKIM.
