# UserEmailService

A user's addresses. A user proves one with a VERIFY_EMAIL or CHANGE_EMAIL flow; this service lists, asserts, replaces, removes, and promotes.

Each method is a `POST` to `{base}/emailauthn.v1.UserEmailService/{Method}` with a JSON body; `{base}` is your instance's public URL plus `/api`, such as `https://auth.example.com/api`. Fields are listed by their JSON names. [API overview](emailauthn://docs/reference.md) covers authentication, types, and pagination; [Errors](emailauthn://docs/reference/errors.md) lists every reason a call can fail with.

---

## ListUserEmails

`POST /emailauthn.v1.UserEmailService/ListUserEmails`

Primary first. Secret key, or a user's access token for its own. [AIP-132](https://google.aip.dev/132).

Accepts a secret key or a user's access token.

### Request

- `parent` (string · required): `projects/{project}/users/{user}`.

### Response

- `userEmails` (list of UserEmail): See [UserEmail](emailauthn://docs/reference/user-email-service.md#user-email).

**List a user's addresses** `POST /emailauthn.v1.UserEmailService/ListUserEmails`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.UserEmailService/ListUserEmails \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "parent": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
  }'
```

Go:

```go
request := emailauthnv1.ListUserEmailsRequest_builder{
	Parent: proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"),
}.Build()
response, err := client.UserEmails.ListUserEmails(ctx, request)
if err != nil {
	return err
}
userEmails := response.GetUserEmails()
```

TypeScript:

```typescript
const { userEmails } = await client.userEmails.listUserEmails({
  parent: "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
});
for (const userEmail of userEmails) {
  console.log(userEmail.address, userEmail.primary);
}
```

Python:

```python
from emailauthn.v1.user_email_service_pb import ListUserEmailsRequest

response = client.user_emails.list_user_emails(
    ListUserEmailsRequest(
        parent="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
    )
)
for user_email in response.user_emails:
    print(user_email.address, user_email.primary)
```

Kotlin:

```kotlin
import com.emailauthn.v1.listUserEmailsRequest

val response = emailAuthn.userEmails.listUserEmails(
    listUserEmailsRequest { parent = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e" },
).getOrThrow()
response.userEmailsList.forEach { println("${it.address} ${it.primary}") }
```

Swift:

```swift
let response = try await emailauthn.userEmails.listUserEmails(
    request: .with {
        $0.parent = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
    }
).result.get()
for userEmail in response.userEmails {
    print(userEmail.address, userEmail.primary)
}
```

Dart:

```dart
final response = await client.userEmails.listUserEmails(
  ListUserEmailsRequest(
    parent: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e',
  ),
);
for (final userEmail in response.userEmails) {
  print('${userEmail.address} ${userEmail.primary}');
}
```

Rust:

```rust
let response = client
    .user_emails
    .list_user_emails(
        v1::ListUserEmailsRequest::default()
            .with_parent("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"),
    )
    .await?
    .into_owned();
let user_emails = response.user_emails;
```

**Response**

```json
{
  "userEmails": [
    {
      "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/emails/01a1be04-8115-74e4-ba7b-cc8079db2e6f",
      "address": "ada@example.com",
      "verifyTime": "2026-11-09T01:55:41.660963Z",
      "primary": true,
      "createTime": "2026-11-09T01:55:41.660963Z",
      "source": "USER_EMAIL_SOURCE_SIGN_IN"
    },
    {
      "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/emails/01a1be09-6f4a-7e5b-9c7d-8a9b0c1d2e3f",
      "address": "ada@work.example",
      "verifyTime": "2026-11-09T01:55:41.660963Z",
      "primary": false,
      "createTime": "2026-11-09T01:55:41.660963Z",
      "source": "USER_EMAIL_SOURCE_SELF"
    }
  ]
}
```

---

## CreateUserEmail

`POST /emailauthn.v1.UserEmailService/CreateUserEmail`

Adds an address the caller already proved, optionally as the primary. Refused when the project allows one per user. Secret key only. [AIP-133](https://google.aip.dev/133).

Accepts a secret key only.

### Request

- `parent` (string · required): `projects/{project}/users/{user}`.
- `address` (string · required): Added as verified: send only an address you proved yourself.
- `primary` (bool): Make it primary; the old primary stays as another address.

### Response

- `userEmail` (UserEmail): See [UserEmail](emailauthn://docs/reference/user-email-service.md#user-email).

**Add an address** `POST /emailauthn.v1.UserEmailService/CreateUserEmail`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.UserEmailService/CreateUserEmail \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "parent": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
    "address": "ada@work.example"
  }'
```

Go:

```go
request := emailauthnv1.CreateUserEmailRequest_builder{
	Parent:  proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"),
	Address: proto.String("ada@work.example"),
}.Build()
created, err := client.UserEmails.CreateUserEmail(ctx, request)
if err != nil {
	return err
}
userEmail := created.GetUserEmail()
```

TypeScript:

```typescript
const { userEmail } = await client.userEmails.createUserEmail({
  parent: "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
  address: "ada@work.example",
});
console.log(userEmail?.name);
```

Python:

```python
from emailauthn.v1.user_email_service_pb import CreateUserEmailRequest

created = client.user_emails.create_user_email(
    CreateUserEmailRequest(
        parent="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
        address="ada@work.example",
    )
)
print(created.user_email.name)
```

Kotlin:

```kotlin
import com.emailauthn.v1.createUserEmailRequest

val created = emailAuthn.userEmails.createUserEmail(
    createUserEmailRequest {
        parent = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
        address = "ada@work.example"
    },
).getOrThrow()
println(created.userEmail.name)
```

Swift:

```swift
let userEmail = try await emailauthn.userEmails.createUserEmail(
    request: .with {
        $0.parent = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
        $0.address = "ada@work.example"
    }
).result.get().userEmail
print(userEmail.name)
```

Dart:

```dart
final created = await client.userEmails.createUserEmail(
  CreateUserEmailRequest(
    parent: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e',
    address: 'ada@work.example',
  ),
);
print(created.userEmail.name);
```

Rust:

```rust
let created = client
    .user_emails
    .create_user_email(
        v1::CreateUserEmailRequest::default()
            .with_parent("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e")
            .with_address("ada@work.example"),
    )
    .await?
    .into_owned();
let user_email = created.user_email;
```

**Response**

```json
{
  "userEmail": {
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/emails/01a1be09-6f4a-7e5b-9c7d-8a9b0c1d2e3f",
    "address": "ada@work.example",
    "verifyTime": "2026-11-09T01:55:41.660963Z",
    "primary": false,
    "createTime": "2026-11-09T01:55:41.660963Z",
    "source": "USER_EMAIL_SOURCE_API"
  }
}
```

---

## ChangeUserEmail

`POST /emailauthn.v1.UserEmailService/ChangeUserEmail`

Replaces the primary address, which is removed, with one the caller already proved, and notifies the old one. Secret key only. [AIP-136](https://google.aip.dev/136).

Accepts a secret key only.

### Request

- `user` (string · required): `projects/{project}/users/{user}`.
- `address` (string · required): Stored as verified: send only an address you proved yourself.

### Response

- `userEmail` (UserEmail): See [UserEmail](emailauthn://docs/reference/user-email-service.md#user-email).

**Change a user's address** `POST /emailauthn.v1.UserEmailService/ChangeUserEmail`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.UserEmailService/ChangeUserEmail \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "user": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
    "address": "ada@work.example"
  }'
```

Go:

```go
request := emailauthnv1.ChangeUserEmailRequest_builder{
	User:    proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"),
	Address: proto.String("ada@work.example"),
}.Build()
changed, err := client.UserEmails.ChangeUserEmail(ctx, request)
if err != nil {
	return err
}
userEmail := changed.GetUserEmail()
```

TypeScript:

```typescript
const { userEmail } = await client.userEmails.changeUserEmail({
  user: "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
  address: "ada@work.example",
});
console.log(userEmail?.address);
```

Python:

```python
from emailauthn.v1.user_email_service_pb import ChangeUserEmailRequest

changed = client.user_emails.change_user_email(
    ChangeUserEmailRequest(
        user="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
        address="ada@work.example",
    )
)
print(changed.user_email.address)
```

Kotlin:

```kotlin
import com.emailauthn.v1.changeUserEmailRequest

val changed = emailAuthn.userEmails.changeUserEmail(
    changeUserEmailRequest {
        user = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
        address = "ada@work.example"
    },
).getOrThrow()
println(changed.userEmail.address)
```

Swift:

```swift
let userEmail = try await emailauthn.userEmails.changeUserEmail(
    request: .with {
        $0.user = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
        $0.address = "ada@work.example"
    }
).result.get().userEmail
print(userEmail.address)
```

Dart:

```dart
final changed = await client.userEmails.changeUserEmail(
  ChangeUserEmailRequest(
    user: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e',
    address: 'ada@work.example',
  ),
);
print(changed.userEmail.address);
```

Rust:

```rust
let changed = client
    .user_emails
    .change_user_email(
        v1::ChangeUserEmailRequest::default()
            .with_user("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e")
            .with_address("ada@work.example"),
    )
    .await?
    .into_owned();
let user_email = changed.user_email;
```

**Response**

```json
{
  "userEmail": {
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/emails/01a1be09-6f4a-7e5b-9c7d-8a9b0c1d2e3f",
    "address": "ada@work.example",
    "verifyTime": "2026-11-09T01:55:41.660963Z",
    "primary": true,
    "createTime": "2026-11-09T01:55:41.660963Z",
    "source": "USER_EMAIL_SOURCE_API"
  }
}
```

---

## DeleteUserEmail

`POST /emailauthn.v1.UserEmailService/DeleteUserEmail`

Never the primary. Secret key, or a user's own after a recent sign-in. [AIP-135](https://google.aip.dev/135).

Accepts a secret key or a user's access token.

### Request

- `name` (string · required): `projects/{project}/users/{user}/emails/{user_email}`.

### Response

No fields.

**Remove an address** `POST /emailauthn.v1.UserEmailService/DeleteUserEmail`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.UserEmailService/DeleteUserEmail \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/emails/01a1be09-6f4a-7e5b-9c7d-8a9b0c1d2e3f"
  }'
```

Go:

```go
request := emailauthnv1.DeleteUserEmailRequest_builder{
	Name: proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/emails/01a1be09-6f4a-7e5b-9c7d-8a9b0c1d2e3f"),
}.Build()
if _, err := client.UserEmails.DeleteUserEmail(ctx, request); err != nil {
	return err
}
```

TypeScript:

```typescript
await client.userEmails.deleteUserEmail({
  name: "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/emails/01a1be09-6f4a-7e5b-9c7d-8a9b0c1d2e3f",
});
```

Python:

```python
from emailauthn.v1.user_email_service_pb import DeleteUserEmailRequest

client.user_emails.delete_user_email(
    DeleteUserEmailRequest(
        name="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/emails/01a1be09-6f4a-7e5b-9c7d-8a9b0c1d2e3f"
    )
)
```

Kotlin:

```kotlin
import com.emailauthn.v1.deleteUserEmailRequest

emailAuthn.userEmails.deleteUserEmail(
    deleteUserEmailRequest { name = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/emails/01a1be09-6f4a-7e5b-9c7d-8a9b0c1d2e3f" },
).getOrThrow()
```

Swift:

```swift
_ = try await emailauthn.userEmails.deleteUserEmail(
    request: .with {
        $0.name = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/emails/01a1be09-6f4a-7e5b-9c7d-8a9b0c1d2e3f"
    }
).result.get()
```

Dart:

```dart
await client.userEmails.deleteUserEmail(
  DeleteUserEmailRequest(
    name: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/emails/01a1be09-6f4a-7e5b-9c7d-8a9b0c1d2e3f',
  ),
);
```

Rust:

```rust
client
    .user_emails
    .delete_user_email(
        v1::DeleteUserEmailRequest::default()
            .with_name("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/emails/01a1be09-6f4a-7e5b-9c7d-8a9b0c1d2e3f"),
    )
    .await?;
```

**Response**

```json
{}
```

---

## SetPrimaryUserEmail

`POST /emailauthn.v1.UserEmailService/SetPrimaryUserEmail`

Makes a verified address primary and notifies the old one. Secret key, or a user's own after a recent sign-in. [AIP-136](https://google.aip.dev/136).

Accepts a secret key or a user's access token.

### Request

- `name` (string · required): `projects/{project}/users/{user}/emails/{user_email}`.

### Response

- `userEmail` (UserEmail): See [UserEmail](emailauthn://docs/reference/user-email-service.md#user-email).

**Make an address primary** `POST /emailauthn.v1.UserEmailService/SetPrimaryUserEmail`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.UserEmailService/SetPrimaryUserEmail \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/emails/01a1be09-6f4a-7e5b-9c7d-8a9b0c1d2e3f"
  }'
```

Go:

```go
request := emailauthnv1.SetPrimaryUserEmailRequest_builder{
	Name: proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/emails/01a1be09-6f4a-7e5b-9c7d-8a9b0c1d2e3f"),
}.Build()
updated, err := client.UserEmails.SetPrimaryUserEmail(ctx, request)
if err != nil {
	return err
}
userEmail := updated.GetUserEmail()
```

TypeScript:

```typescript
const { userEmail } = await client.userEmails.setPrimaryUserEmail({
  name: "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/emails/01a1be09-6f4a-7e5b-9c7d-8a9b0c1d2e3f",
});
console.log(userEmail?.address);
```

Python:

```python
from emailauthn.v1.user_email_service_pb import SetPrimaryUserEmailRequest

updated = client.user_emails.set_primary_user_email(
    SetPrimaryUserEmailRequest(
        name="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/emails/01a1be09-6f4a-7e5b-9c7d-8a9b0c1d2e3f"
    )
)
print(updated.user_email.address)
```

Kotlin:

```kotlin
import com.emailauthn.v1.setPrimaryUserEmailRequest

val updated = emailAuthn.userEmails.setPrimaryUserEmail(
    setPrimaryUserEmailRequest { name = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/emails/01a1be09-6f4a-7e5b-9c7d-8a9b0c1d2e3f" },
).getOrThrow()
println(updated.userEmail.address)
```

Swift:

```swift
let userEmail = try await emailauthn.userEmails.setPrimaryUserEmail(
    request: .with {
        $0.name = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/emails/01a1be09-6f4a-7e5b-9c7d-8a9b0c1d2e3f"
    }
).result.get().userEmail
print(userEmail.address)
```

Dart:

```dart
final updated = await client.userEmails.setPrimaryUserEmail(
  SetPrimaryUserEmailRequest(
    name: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/emails/01a1be09-6f4a-7e5b-9c7d-8a9b0c1d2e3f',
  ),
);
print(updated.userEmail.address);
```

Rust:

```rust
let updated = client
    .user_emails
    .set_primary_user_email(
        v1::SetPrimaryUserEmailRequest::default()
            .with_name("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/emails/01a1be09-6f4a-7e5b-9c7d-8a9b0c1d2e3f"),
    )
    .await?
    .into_owned();
let user_email = updated.user_email;
```

**Response**

```json
{
  "userEmail": {
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/emails/01a1be09-6f4a-7e5b-9c7d-8a9b0c1d2e3f",
    "address": "ada@work.example",
    "verifyTime": "2026-11-09T01:55:41.660963Z",
    "primary": true,
    "createTime": "2026-11-09T01:55:41.660963Z",
    "source": "USER_EMAIL_SOURCE_SELF"
  }
}
```

---

## UserEmail

One address of a user, the primary or a verified other. The user signs in with any of them.

- `name` (string · output only): `projects/{project}/users/{user}/emails/{user_email}`.
- `address` (string): Lowercased; immutable.
- `verifyTime` (Timestamp · output only): When it was proven. Unset only on a primary address the user has not proven yet.
- `primary` (bool): Output only; change with SetPrimaryUserEmail or ChangeUserEmail.
- `createTime` (Timestamp · output only)
- `source` (UserEmailSource · output only): See [UserEmailSource](emailauthn://docs/reference/user-email-service.md#user-email-source).

---

## UserEmailSource

| Value                           | Meaning                                                         |
| ------------------------------- | --------------------------------------------------------------- |
| `USER_EMAIL_SOURCE_UNSPECIFIED` |                                                                 |
| `USER_EMAIL_SOURCE_SIGN_IN`     | Proven by the flow that created the user.                       |
| `USER_EMAIL_SOURCE_API`         |                                                                 |
| `USER_EMAIL_SOURCE_IMPORT`      |                                                                 |
| `USER_EMAIL_SOURCE_SELF`        | Proven by the user through a VERIFY_EMAIL or CHANGE_EMAIL flow. |
| `USER_EMAIL_SOURCE_SOCIAL`      | Asserted verified by a social provider.                         |
