# SocialIdentityService

Lists and unlinks social identities; a LINK_IDENTITY flow links one. Secret key, or a user's access token for its own.

Each method is a `POST` to `{base}/emailauthn.v1.SocialIdentityService/{Method}` with a JSON body; `{base}` is your instance's public URL plus `/api`, such as `https://auth.example.com/api`. Fields are listed by their JSON names. [API overview](emailauthn://docs/reference.md) covers authentication, types, and pagination; [Errors](emailauthn://docs/reference/errors.md) lists every reason a call can fail with.

---

## ListSocialIdentities

`POST /emailauthn.v1.SocialIdentityService/ListSocialIdentities`

[AIP-132](https://google.aip.dev/132).

Accepts a secret key or a user's access token.

### Request

- `parent` (string · required): `projects/{project}/users/{user}`.

### Response

- `socialIdentities` (list of SocialIdentity): See [SocialIdentity](emailauthn://docs/reference/social-identity-service.md#social-identity).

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

**Response**

```json
{
  "socialIdentities": [
    {
      "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/socialIdentities/01a1be08-5e3f-7d4a-8b6c-7f8a9b0c1d2e",
      "provider": "google",
      "kind": "SOCIAL_PROVIDER_KIND_GOOGLE",
      "subject": "104398571234567890123",
      "email": "ada@example.com",
      "createTime": "2026-11-10T09:12:03.118204Z",
      "lastUseTime": "2026-11-10T09:12:03.118204Z"
    }
  ]
}
```

---

## DeleteSocialIdentity

`POST /emailauthn.v1.SocialIdentityService/DeleteSocialIdentity`

Refused when it is the user's last way in. Needs a recent sign-in. [AIP-135](https://google.aip.dev/135).

Accepts a secret key or a user's access token.

### Request

- `name` (string · required): `projects/{project}/users/{user}/socialIdentities/{social_identity}`.
- `force` (bool): Secret key only.

### Response

No fields.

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

**Response**

```json
{}
```

---

## SocialIdentity

A user's account at a social provider, linked as a way to sign in.

- `name` (string · output only): `projects/{project}/users/{user}/socialIdentities/{social_identity}`.
- `provider` (string · output only): The provider's ID, such as `google`.
- `kind` (SocialProviderKind · output only): See [SocialProviderKind](emailauthn://docs/reference/social-identity-service.md#social-provider-kind).
- `subject` (string · output only): The provider's stable ID for the account.
- `email` (string · output only): The address the provider gave at the last sign-in.
- `createTime` (Timestamp · output only)
- `lastUseTime` (Timestamp · output only)

---

## SocialProviderKind

| Value                              | Meaning                                |
| ---------------------------------- | -------------------------------------- |
| `SOCIAL_PROVIDER_KIND_UNSPECIFIED` |                                        |
| `SOCIAL_PROVIDER_KIND_GOOGLE`      |                                        |
| `SOCIAL_PROVIDER_KIND_APPLE`       |                                        |
| `SOCIAL_PROVIDER_KIND_GITHUB`      |                                        |
| `SOCIAL_PROVIDER_KIND_MICROSOFT`   |                                        |
| `SOCIAL_PROVIDER_KIND_GITLAB`      |                                        |
| `SOCIAL_PROVIDER_KIND_DISCORD`     |                                        |
| `SOCIAL_PROVIDER_KIND_OIDC`        | Any OpenID Connect provider by issuer. |
