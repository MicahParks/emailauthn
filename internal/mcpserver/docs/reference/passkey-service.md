# PasskeyService

Registers and manages passkeys outside a sign-in. Secret key, or a user's access token for its own.

Each method is a `POST` to `{base}/emailauthn.v1.PasskeyService/{Method}` with a JSON body; `{base}` is your instance's public URL plus `/api`, such as `https://auth.example.com/api`. Fields are listed by their JSON names. [API overview](emailauthn://docs/reference.md) covers authentication, types, and pagination; [Errors](emailauthn://docs/reference/errors.md) lists every reason a call can fail with.

---

## BeginPasskeyRegistration

`POST /emailauthn.v1.PasskeyService/BeginPasskeyRegistration`

Creation options for `navigator.credentials.create()`. Registering needs a recent sign-in. [AIP-136](https://google.aip.dev/136).

Accepts a secret key or a user's access token.

### Request

- `parent` (string · required): `projects/{project}/users/{user}`.

### Response

- `registration` (string): `projects/{project}/users/{user}/passkeyRegistrations/{passkey_registration}`, five minutes.
- `creationOptions` (string): `PublicKeyCredentialCreationOptionsJSON`.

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

---

## FinishPasskeyRegistration

`POST /emailauthn.v1.PasskeyService/FinishPasskeyRegistration`

[AIP-136](https://google.aip.dev/136).

Accepts a secret key or a user's access token.

### Request

- `registration` (string · required)
- `credential` (string · required): `PublicKeyCredential.toJSON()`.
- `displayName` (string)

### Response

- `passkey` (Passkey): See [Passkey](emailauthn://docs/reference/passkey-service.md#passkey).
- `recoveryCodes` (list of string): Set when this passkey is the user's first second factor. Shown once.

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

**Response**

```json
{
  "passkey": {
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeys/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c1d",
    "displayName": "iCloud Keychain",
    "credentialId": "x3J2bQ8yR0mW1pKcT5vH9A",
    "aaguid": "fbfc3007-154e-4ecc-8c0b-6e020557d7bd",
    "transports": [
      "internal",
      "hybrid"
    ],
    "backupEligible": true,
    "backedUp": true,
    "createTime": "2026-11-10T09:12:03.118204Z",
    "lastUseTime": "2026-11-10T09:12:03.118204Z",
    "rpId": "app.example.com"
  }
}
```

---

## ListPasskeys

`POST /emailauthn.v1.PasskeyService/ListPasskeys`

[AIP-132](https://google.aip.dev/132).

Accepts a secret key or a user's access token.

### Request

- `parent` (string · required): `projects/{project}/users/{user}`.

### Response

- `passkeys` (list of Passkey): See [Passkey](emailauthn://docs/reference/passkey-service.md#passkey).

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

**Response**

```json
{
  "passkeys": [
    {
      "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeys/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c1d",
      "displayName": "iCloud Keychain",
      "credentialId": "x3J2bQ8yR0mW1pKcT5vH9A",
      "aaguid": "fbfc3007-154e-4ecc-8c0b-6e020557d7bd",
      "transports": [
        "internal",
        "hybrid"
      ],
      "backupEligible": true,
      "backedUp": true,
      "createTime": "2026-11-10T09:12:03.118204Z",
      "lastUseTime": "2026-11-10T09:12:03.118204Z",
      "rpId": "app.example.com"
    }
  ]
}
```

---

## UpdatePasskey

`POST /emailauthn.v1.PasskeyService/UpdatePasskey`

[AIP-134](https://google.aip.dev/134).

Accepts a secret key or a user's access token.

### Request

- `passkey` (Passkey · required): See [Passkey](emailauthn://docs/reference/passkey-service.md#passkey).
- `updateMask` (FieldMask · required): Paths: `display_name`.

### Response

- `passkey` (Passkey): See [Passkey](emailauthn://docs/reference/passkey-service.md#passkey).

**Rename a passkey** `POST /emailauthn.v1.PasskeyService/UpdatePasskey`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.PasskeyService/UpdatePasskey \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "passkey": {
      "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeys/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c1d",
      "displayName": "Work laptop"
    },
    "updateMask": "displayName"
  }'
```

Go:

```go
import "google.golang.org/protobuf/types/known/fieldmaskpb"

request := emailauthnv1.UpdatePasskeyRequest_builder{
	Passkey: emailauthnv1.Passkey_builder{
		Name:        proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeys/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c1d"),
		DisplayName: proto.String("Work laptop"),
	}.Build(),
	UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"display_name"}},
}.Build()
updated, err := client.Passkeys.UpdatePasskey(ctx, request)
if err != nil {
	return err
}
passkey := updated.GetPasskey()
```

TypeScript:

```typescript
const { passkey } = await client.passkeys.updatePasskey({
  passkey: {
    name: "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeys/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c1d",
    displayName: "Work laptop",
  },
  // Mask paths are the proto field names: display_name, not displayName.
  updateMask: { paths: ["display_name"] },
});
console.log(passkey?.displayName);
```

Python:

```python
from emailauthn.v1.passkey_pb import Passkey
from emailauthn.v1.passkey_service_pb import UpdatePasskeyRequest
from protobuf.wkt import FieldMask

updated = client.passkeys.update_passkey(
    UpdatePasskeyRequest(
        passkey=Passkey(
            name="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeys/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c1d",
            display_name="Work laptop",
        ),
        update_mask=FieldMask(paths=["display_name"]),
    )
)
print(updated.passkey.display_name)
```

Kotlin:

```kotlin
import com.emailauthn.v1.passkey
import com.emailauthn.v1.updatePasskeyRequest
import com.google.protobuf.fieldMask

val updated = emailAuthn.passkeys.updatePasskey(
    updatePasskeyRequest {
        passkey = passkey {
            name = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeys/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c1d"
            displayName = "Work laptop"
        }
        updateMask = fieldMask { paths += "display_name" }
    },
).getOrThrow()
println(updated.passkey.displayName)
```

Swift:

```swift
let passkey = try await emailauthn.passkeys.updatePasskey(
    request: .with {
        $0.passkey = .with {
            $0.name = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeys/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c1d"
            $0.displayName = "Work laptop"
        }
        $0.updateMask = .init(protoPaths: ["display_name"])
    }
).result.get().passkey
print(passkey.displayName)
```

Dart:

```dart
final updated = await client.passkeys.updatePasskey(
  UpdatePasskeyRequest(
    passkey: Passkey(
      name: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeys/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c1d',
      displayName: 'Work laptop',
    ),
    updateMask: FieldMask(paths: ['display_name']),
  ),
);
print(updated.passkey.displayName);
```

Rust:

```rust
use emailauthn::buffa_types::FieldMask;

let updated = client
    .passkeys
    .update_passkey(v1::UpdatePasskeyRequest {
        passkey: v1::Passkey {
            name: Some("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeys/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c1d".into()),
            display_name: Some("Work laptop".into()),
            ..Default::default()
        }
        .into(),
        update_mask: FieldMask::from_paths(["display_name"]).into(),
        ..Default::default()
    })
    .await?
    .into_owned();
let passkey = updated.passkey;
```

**Response**

```json
{
  "passkey": {
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/passkeys/01a1be07-4d2e-7c3f-9a5b-6e7f8a9b0c1d",
    "displayName": "Work laptop",
    "credentialId": "x3J2bQ8yR0mW1pKcT5vH9A",
    "aaguid": "fbfc3007-154e-4ecc-8c0b-6e020557d7bd",
    "transports": [
      "internal",
      "hybrid"
    ],
    "backupEligible": true,
    "backedUp": true,
    "createTime": "2026-11-10T09:12:03.118204Z",
    "lastUseTime": "2026-11-10T09:12:03.118204Z",
    "rpId": "app.example.com"
  }
}
```

---

## DeletePasskey

`POST /emailauthn.v1.PasskeyService/DeletePasskey`

Needs a recent sign-in (assurance 2). [AIP-135](https://google.aip.dev/135).

Accepts a secret key or a user's access token.

### Request

- `name` (string · required): `projects/{project}/users/{user}/passkeys/{passkey}`.
- `force` (bool): Remove it even when it is the user's last way in. Secret key only.

### Response

No fields.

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

**Response**

```json
{}
```

---

## Passkey

A WebAuthn credential: a first factor, and a second factor when the policy says so.

- `name` (string · output only): `projects/{project}/users/{user}/passkeys/{passkey}`.
- `displayName` (string): 1 to 64 characters. Defaults to the authenticator's provider name.
- `credentialId` (string · output only): Base64url.
- `aaguid` (string · output only)
- `transports` (list of string · output only)
- `backupEligible` (bool · output only): A synced passkey (BE flag).
- `backedUp` (bool · output only): Backed up at its last use (BS flag).
- `createTime` (Timestamp · output only)
- `lastUseTime` (Timestamp · output only)
- `rpId` (string · output only): The relying party it is bound to.
