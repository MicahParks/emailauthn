# Passkeys

A passkey is a key pair the user's device or password manager keeps, unlocked with a fingerprint, a face, or the device PIN. It cannot be phished: the browser offers it only on the site it was made for. EmailAuthn signs users in with a passkey as a first factor, counts one as a second factor, and offers to add one after a sign-in.

Passkeys are off in a new project. They work in browsers. EmailAuthn checks each ceremony against the origins you allow, so the page that runs it must be the hosted sign-in page or one of the project's allowed origins.

## Turn passkeys on

Turn on `passkeyEnabled` in the [sign-in policy](emailauthn://docs/sign-in/policy.md), on the project's **Sign-in methods** page or through `UpdateSignInPolicy`. Before you do, check the relying party ID, since it is hard to change once users have passkeys.

| Field                     | Default                                       | Meaning                                                                         |
| ------------------------- | --------------------------------------------- | ------------------------------------------------------------------------------- |
| `passkeyEnabled`          | `false`                                       | Sign in with a passkey, and add one.                                            |
| `passkeyRpId`             | The registrable domain of the instance's host | The domain passkeys are bound to.                                               |
| `passkeySatisfiesMfa`     | `true`                                        | A passkey that verified the user passes multi-factor authentication on its own. |
| `passkeyEnrollmentPrompt` | `true`                                        | Offer a passkey after a sign-in to users who have none.                         |
| `mfaPasskey`              | `true`                                        | A passkey counts as a second factor.                                            |

## The relying party ID

Every passkey is bound to one domain, its relying party ID. A browser offers it on that domain and its subdomains, and nowhere else unless the domain vouches for another site.

A new project's ID is the registrable domain of the instance's host: an instance at `auth.example.com` gives `example.com`, so passkeys work on `example.com`, `app.example.com`, and `auth.example.com` alike. On `localhost` or an IP address it is the host itself.

You may set another, within limits. `passkeyRpId` must be the instance's host or an allowed origin's host, or a domain they belong to that is not a public suffix: for `app.example.com`, `example.com` is allowed, and `com` is not. Any other value fails with `PASSKEY_RP_ID_INVALID`.

A passkey made under one ID never works under another. While any passkey is registered under the current ID, changing it fails with `PASSKEY_RP_ID_IN_USE`: remove those passkeys first, or keep the ID.

## Where passkeys work

A ceremony may run on the instance's own origin, where the hosted sign-in page lives, or on any of the project's allowed origins, set under **Allowed origins** on the project's **API keys** page. The browser reports where the ceremony ran, and anywhere else fails with `PASSKEY_ORIGIN_NOT_ALLOWED`.

The **Sign-in methods** page lists each of those origins and whether it is on the relying party ID's own site. The policy's `passkeyOrigins` field says the same, each with `sameSite`.

### Related origins

An origin on another site, such as `https://example.co.uk` with a relying party ID of `example.com`, needs the relying party ID's domain to vouch for it. The browser fetches `https://{relying party ID}/.well-known/webauthn` and looks for the origin there.

`GetPasskeyRelatedOrigins` in the [management API](emailauthn://docs/manage/management-api.md) returns the file to serve: every allowed origin not on the relying party ID's site.

```json
{
  "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/signInPolicy"
}
```

```json
{
  "content": "{\"origins\":[\"https://example.co.uk\"]}"
}
```

Serve `content` as `application/json` at `https://{relying party ID}/.well-known/webauthn`. The **Sign-in methods** page shows the same file when you need it.

When the relying party ID is the instance's own host, the instance serves the file itself, for every project that uses that host as its ID and has passkeys on. With the default ID, the registrable domain, the file belongs on that domain's own site, so you serve it there.

Browsers read the file's origins only as far as the fifth registrable domain name: `example.com` and `example.co.uk` count once, as `example`. An origin past the fifth is ignored, and a passkey fails there. The **Sign-in methods** page marks it, and so does `pastLabelLimit` in the policy's `passkeyOrigins`; on the instance's own host, the count runs across every project that uses it.

## Sign in with a passkey

With passkeys on, a sign-in flow lists `AUTH_FACTOR_PASSKEY` in `factors` and carries `passkeyRequestOptions`, ready for the browser:

1. Parse `passkeyRequestOptions` with `PublicKeyCredential.parseRequestOptionsFromJSON()` and pass it to `navigator.credentials.get()`.
2. Send the credential, as `JSON.stringify(credential.toJSON())`, as `passkeyAssertion`.

```json
{
  "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9",
  "flowToken": "ea_ft_AaG-BIDJfey7tPUl82cQ-WQ3sTx0...",
  "input": {
    "passkeyAssertion": "{\"id\":\"x3J2bQ8yR0mW1pKcT5vH9A\",\"rawId\":\"x3J2bQ8yR0mW1pKcT5vH9A\",\"type\":\"public-key\",\"response\":{\"clientDataJSON\":\"eyJ0eXBlIjoid2ViYXV0aG4uZ2V0Ii...\",\"authenticatorData\":\"SZYN5YgOjGh0NBcPZHZgW4_krrmihjLHmVzzuoMdl2MdAAAAAA\",\"signature\":\"MEUCIQDX...\",\"userHandle\":\"AaG-BIEVdOS6e8yAedsubg\"}}"
  }
}
```

A passkey can sign in at two steps:

- **Before an address**, at `FLOW_STEP_IDENTIFY`. Passkeys are discoverable, so the user need not type anything: the passkey says who they are. Create the flow with no `email`, start `navigator.credentials.get()` with `mediation: "conditional"`, and mark the address field `autocomplete="username webauthn"`. The browser then offers the user's passkeys in the field's autofill, beside typing an address.
- **After an address**, at `FLOW_STEP_FIRST_FACTOR`, as one choice beside the emailed code and the password.

A passkey that is not registered in this project, or not the identified user's, fails with `PASSKEY_INVALID` and spends one of the flow's attempts, like a wrong code.

A `FLOW_INTENT_REAUTHENTICATE` flow offers a passkey when the user has one.

### Assurance

A passkey proves possession. When the device also verified the user, with a biometric or the device PIN, it proves two factors at once. With `passkeySatisfiesMfa` on, such a sign-in reaches assurance level 2 and asks no second factor. With it off, or when the device did not verify the user, it reaches level 1, and a user with an authenticator app is asked for a code.

The session's `amr` says what happened: `hwk` for a passkey bound to one device, `swk` for one a password manager syncs, and `user` when the device verified the user.

### As a second factor

With multi-factor authentication on and `mfaPasskey` on, a passkey also counts as a second factor, after an emailed code or a password. A sign-in that began with a passkey is never asked for a passkey again. See [Multi-factor authentication](emailauthn://docs/sign-in/mfa.md).

## Offer a passkey after sign-in

A user who signed in another way can be offered a passkey before the flow completes. Pass `offerEnrollment` on `CreateFlow`:

```json
{
  "intent": "FLOW_INTENT_SIGN_IN",
  "email": "ada@example.com",
  "offerEnrollment": true
}
```

The flow stops at `FLOW_STEP_ENROLL` with `skippable` true when all of these hold: passkeys are on, `passkeyEnrollmentPrompt` is on, the flow is a sign-in or a password reset, the user has no passkey, and they have not declined before. Otherwise it completes as usual.

At the offer, send `beginPasskeyRegistration`. The flow then carries `passkeyCreationOptions`: parse them with `PublicKeyCredential.parseCreationOptionsFromJSON()`, pass them to `navigator.credentials.create()`, and send the credential as `passkeyRegistration.credential`. The flow completes with the new passkey.

`skip` declines. A declined offer is remembered for that user and never shown again. Ask only where a user can act on it, such as the browser they use every day; leave `offerEnrollment` off on a shared or borrowed computer.

When multi-factor authentication is required and the user has no second factor, the same step is not an offer: `skippable` is false, and a passkey is one of the factors in `enrollment.factors` when passkeys and `mfaPasskey` are on.

## PasskeyService

[PasskeyService](emailauthn://docs/reference/passkey-service.md) manages a user's passkeys outside a flow, from your account settings page. Each method takes the secret key, or the user's own access token. A publishable key reaches none of it.

### Add a passkey

Registration takes two calls with the browser in between:

1. `BeginPasskeyRegistration` returns `creationOptions` and a `registration` name. The registration lasts 5 minutes.
2. Pass the options to `navigator.credentials.create()` in the browser.
3. `FinishPasskeyRegistration` with the `registration`, the browser's `credential` as JSON, and an optional `displayName`.

**Begin a passkey registration** `POST /emailauthn.v1.PasskeyService/BeginPasskeyRegistration`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.PasskeyService/BeginPasskeyRegistration \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "parent": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
  }'
```

Go:

```go
request := emailauthnv1.BeginPasskeyRegistrationRequest_builder{
	Parent: proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"),
}.Build()
begun, err := client.Passkeys.BeginPasskeyRegistration(ctx, request)
if err != nil {
	return err
}
registration, creationOptions := begun.GetRegistration(), begun.GetCreationOptions()
```

TypeScript:

```typescript
const { registration, creationOptions } = await client.passkeys.beginPasskeyRegistration({
  parent: "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
});
```

Python:

```python
from emailauthn.v1.passkey_service_pb import BeginPasskeyRegistrationRequest

begun = client.passkeys.begin_passkey_registration(
    BeginPasskeyRegistrationRequest(
        parent="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
    )
)
registration, creation_options = begun.registration, begun.creation_options
```

Kotlin:

```kotlin
import com.emailauthn.v1.beginPasskeyRegistrationRequest

val begun = emailAuthn.passkeys.beginPasskeyRegistration(
    beginPasskeyRegistrationRequest { parent = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e" },
).getOrThrow()
val registration = begun.registration
val creationOptions = begun.creationOptions
```

Swift:

```swift
let begun = try await emailauthn.passkeys.beginPasskeyRegistration(
    request: .with {
        $0.parent = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
    }
).result.get()
let registration = begun.registration
let creationOptions = begun.creationOptions
```

Dart:

```dart
final begun = await client.passkeys.beginPasskeyRegistration(
  BeginPasskeyRegistrationRequest(
    parent: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e',
  ),
);
final registration = begun.registration;
final creationOptions = begun.creationOptions;
```

Rust:

```rust
let begun = client
    .passkeys
    .begin_passkey_registration(
        v1::BeginPasskeyRegistrationRequest::default()
            .with_parent("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"),
    )
    .await?
    .into_owned();
let registration = begun.registration.unwrap_or_default();
let creation_options = begun.creation_options.unwrap_or_default();
```

**Response**

```json
{
  "registration": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeyRegistrations/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c20",
  "creationOptions": "{\"rp\":{\"id\":\"app.example.com\",\"name\":\"Example\"},\"user\":{\"id\":\"AaG-BIEVdOS6p8yAec22bg\",\"name\":\"ada@example.com\",\"displayName\":\"ada@example.com\"},\"challenge\":\"q2Vh1mZb8wX3...\",\"pubKeyCredParams\":[{\"type\":\"public-key\",\"alg\":-7},{\"type\":\"public-key\",\"alg\":-8},{\"type\":\"public-key\",\"alg\":-257}],\"authenticatorSelection\":{\"residentKey\":\"required\",\"userVerification\":\"preferred\"}}"
}
```

**Finish a passkey registration** `POST /emailauthn.v1.PasskeyService/FinishPasskeyRegistration`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.PasskeyService/FinishPasskeyRegistration \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "registration": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeyRegistrations/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c20",
    "credential": "{\"id\":\"x3J2bQ8yR0mW1pKcT5vH9A\",\"rawId\":\"x3J2bQ8yR0mW1pKcT5vH9A\",\"type\":\"public-key\",\"response\":{\"clientDataJSON\":\"eyJ0eXBlIjoid2ViYXV0aG4uY3JlYXRlIi...\",\"attestationObject\":\"o2NmbXRkbm9uZWdhdHRTdG10oGhhdXRoRGF0YV...\"}}"
  }'
```

Go:

```go
request := emailauthnv1.FinishPasskeyRegistrationRequest_builder{
	Registration: proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeyRegistrations/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c20"),
	Credential:   proto.String(credentialJSON),
}.Build()
finished, err := client.Passkeys.FinishPasskeyRegistration(ctx, request)
if err != nil {
	return err
}
passkey := finished.GetPasskey()
```

TypeScript:

```typescript
const { passkey } = await client.passkeys.finishPasskeyRegistration({
  registration:
    "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeyRegistrations/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c20",
  credential: credentialJson,
});
console.log(passkey?.displayName);
```

Python:

```python
from emailauthn.v1.passkey_service_pb import FinishPasskeyRegistrationRequest

finished = client.passkeys.finish_passkey_registration(
    FinishPasskeyRegistrationRequest(
        registration="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeyRegistrations/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c20",
        credential=credential_json,
    )
)
print(finished.passkey.display_name)
```

Kotlin:

```kotlin
import com.emailauthn.v1.finishPasskeyRegistrationRequest

val finished = emailAuthn.passkeys.finishPasskeyRegistration(
    finishPasskeyRegistrationRequest {
        registration = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeyRegistrations/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c20"
        credential = credentialJson
    },
).getOrThrow()
println(finished.passkey.displayName)
```

Swift:

```swift
let passkey = try await emailauthn.passkeys.finishPasskeyRegistration(
    request: .with {
        $0.registration = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeyRegistrations/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c20"
        $0.credential = credentialJSON
    }
).result.get().passkey
print(passkey.displayName)
```

Dart:

```dart
final finished = await client.passkeys.finishPasskeyRegistration(
  FinishPasskeyRegistrationRequest(
    registration: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeyRegistrations/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c20',
    credential: credentialJson,
  ),
);
print(finished.passkey.displayName);
```

Rust:

```rust
let finished = client
    .passkeys
    .finish_passkey_registration(
        v1::FinishPasskeyRegistrationRequest::default()
            .with_registration("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeyRegistrations/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c20")
            .with_credential(credential_json),
    )
    .await?
    .into_owned();
let passkey = finished.passkey;
```

The user's own token needs a recent sign-in, within the [reauthentication window](emailauthn://docs/sign-in/policy.md#the-reauthentication-window); otherwise `BeginPasskeyRegistration` fails with `REAUTHENTICATION_REQUIRED`. A passkey already registered to anyone in the project fails with `PASSKEY_ALREADY_REGISTERED`. A user holds at most 20 passkeys; a 21st fails with `LIMIT_REACHED`. A `registration` that expired or was already finished fails with `NOT_FOUND`: begin again.

When the new passkey is the user's first second factor that counts, the response carries ten `recoveryCodes`. Show them once; they are not shown again. See [Multi-factor authentication](emailauthn://docs/sign-in/mfa.md#recovery-codes).

### List, rename, and remove

`ListPasskeys` returns each passkey with its `displayName`, when it was made and last used, and whether it syncs (`backupEligible`). `UpdatePasskey` changes the `displayName`, the only field it writes.

**List a user's passkeys** `POST /emailauthn.v1.PasskeyService/ListPasskeys`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.PasskeyService/ListPasskeys \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "parent": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
  }'
```

Go:

```go
request := emailauthnv1.ListPasskeysRequest_builder{
	Parent: proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"),
}.Build()
response, err := client.Passkeys.ListPasskeys(ctx, request)
if err != nil {
	return err
}
passkeys := response.GetPasskeys()
```

TypeScript:

```typescript
const { passkeys } = await client.passkeys.listPasskeys({
  parent: "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
});
for (const passkey of passkeys) {
  console.log(passkey.name, passkey.displayName);
}
```

Python:

```python
from emailauthn.v1.passkey_service_pb import ListPasskeysRequest

response = client.passkeys.list_passkeys(
    ListPasskeysRequest(
        parent="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
    )
)
for passkey in response.passkeys:
    print(passkey.name, passkey.display_name)
```

Kotlin:

```kotlin
import com.emailauthn.v1.listPasskeysRequest

val response = emailAuthn.passkeys.listPasskeys(
    listPasskeysRequest { parent = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e" },
).getOrThrow()
response.passkeysList.forEach { println("${it.name} ${it.displayName}") }
```

Swift:

```swift
let response = try await emailauthn.passkeys.listPasskeys(
    request: .with {
        $0.parent = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
    }
).result.get()
for passkey in response.passkeys {
    print(passkey.name, passkey.displayName)
}
```

Dart:

```dart
final response = await client.passkeys.listPasskeys(
  ListPasskeysRequest(
    parent: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e',
  ),
);
for (final passkey in response.passkeys) {
  print('${passkey.name} ${passkey.displayName}');
}
```

Rust:

```rust
let response = client
    .passkeys
    .list_passkeys(
        v1::ListPasskeysRequest::default()
            .with_parent("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"),
    )
    .await?
    .into_owned();
let passkeys = response.passkeys;
```

`DeletePasskey` removes one. The user's own token needs a recent sign-in. Removing a user's last way in fails with `LAST_SIGN_IN_METHOD`: while email sign-in is off, a user needs a password (with passwords on) or a linked account at an enabled social provider before their last passkey goes. `force` skips that check, with a secret key only. Removing the last passkey of a user with no authenticator app also removes their recovery codes.

**Remove a passkey** `POST /emailauthn.v1.PasskeyService/DeletePasskey`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.PasskeyService/DeletePasskey \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeys/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c1d"
  }'
```

Go:

```go
request := emailauthnv1.DeletePasskeyRequest_builder{
	Name: proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeys/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c1d"),
}.Build()
if _, err := client.Passkeys.DeletePasskey(ctx, request); err != nil {
	return err
}
```

TypeScript:

```typescript
await client.passkeys.deletePasskey({
  name: "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeys/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c1d",
});
```

Python:

```python
from emailauthn.v1.passkey_service_pb import DeletePasskeyRequest

client.passkeys.delete_passkey(
    DeletePasskeyRequest(
        name="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeys/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c1d"
    )
)
```

Kotlin:

```kotlin
import com.emailauthn.v1.deletePasskeyRequest

emailAuthn.passkeys.deletePasskey(
    deletePasskeyRequest { name = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeys/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c1d" },
).getOrThrow()
```

Swift:

```swift
_ = try await emailauthn.passkeys.deletePasskey(
    request: .with {
        $0.name = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeys/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c1d"
    }
).result.get()
```

Dart:

```dart
await client.passkeys.deletePasskey(
  DeletePasskeyRequest(
    name: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeys/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c1d',
  ),
);
```

Rust:

```rust
client
    .passkeys
    .delete_passkey(
        v1::DeletePasskeyRequest::default()
            .with_name("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeys/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c1d"),
    )
    .await?;
```

Each registration and removal writes `passkey.registered` or `passkey.removed` to the [security log](emailauthn://docs/security/security-log.md) and sends the user a [security notice](emailauthn://docs/security/notices.md).

## Cloned authenticators

A passkey bound to one device counts its uses. If a sign-in presents a count no higher than the last one seen, a count that drops to 0 included, the device may have been copied: the sign-in fails with `PASSKEY_INVALID`, and `passkey.sign_count_regressed` goes to the security log. Synced passkeys do not keep a reliable count, so for them it is only logged by the instance.

## Errors

| Reason                         | Cause                                                                                                       |
| ------------------------------ | ----------------------------------------------------------------------------------------------------------- |
| `PASSKEY_INVALID`              | The passkey is not registered here or not this user's, its signature failed, or its counter went backwards. |
| `PASSKEY_ORIGIN_NOT_ALLOWED`   | The ceremony ran on an origin that is not the instance's or an allowed origin.                              |
| `PASSKEY_REGISTRATION_INVALID` | The new credential failed to verify, or, in a flow, no registration was open.                               |
| `PASSKEY_ALREADY_REGISTERED`   | The credential is already registered in this project.                                                       |
| `LIMIT_REACHED`                | The user already has 20 passkeys.                                                                           |
| `FACTOR_NOT_ENABLED`           | Passkeys are off in the project's policy.                                                                   |
| `LAST_SIGN_IN_METHOD`          | Removing the passkey would leave the user no way in.                                                        |
| `PASSKEY_RP_ID_INVALID`        | The relying party ID is not a domain the instance or an allowed origin can use.                             |
| `PASSKEY_RP_ID_IN_USE`         | Passkeys are registered under the current relying party ID.                                                 |
