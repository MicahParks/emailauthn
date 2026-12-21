# Users and addresses

A user is one person in one project. A user has a primary email address, up to nine more, and the credentials they sign in with. EmailAuthn creates a user the first time a sign-in proves an address no user has, or when your backend calls `CreateUser`. The same address in two projects is two unrelated users.

In the dashboard, a project's users are on its **Users** page. Each user's page has the sections **Details**, **Email addresses**, **Credentials**, **Groups**, **Profile and app data**, **Sessions**, **Recent events**, and **Delete user**.

## The user

**Get a user** `POST /emailauthn.v1.UserService/GetUser`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.UserService/GetUser \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
  }'
```

Go:

```go
request := emailauthnv1.GetUserRequest_builder{
	Name: proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"),
}.Build()
response, err := client.Users.GetUser(ctx, request)
if err != nil {
	return err
}
user := response.GetUser()
```

TypeScript:

```typescript
const { user } = await client.users.getUser({
  name: "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
});
console.log(user?.email);
```

Python:

```python
from emailauthn.v1.user_service_pb import GetUserRequest

response = client.users.get_user(
    GetUserRequest(name="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e")
)
user = response.user
```

Kotlin:

```kotlin
import com.emailauthn.v1.getUserRequest

val user = emailAuthn.users.getUser(
    getUserRequest { name = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e" },
).getOrThrow().user
println(user.email)
```

Swift:

```swift
let user = try await emailauthn.users.getUser(
    request: .with {
        $0.name = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
    }
).result.get().user
print(user.email)
```

Dart:

```dart
final response = await client.users.getUser(
  GetUserRequest(name: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e'),
);
print(response.user.email);
```

Rust:

```rust
let response = client
    .users
    .get_user(
        v1::GetUserRequest::default().with_name("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"),
    )
    .await?
    .into_owned();
let user = response.user;
```

| Field                                        | Meaning                                                                                                                               |
| -------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------- |
| `name`                                       | `projects/{project}/users/{user}`. The user ID is a UUID that never changes. It is the `sub` claim of the user's tokens.              |
| `email`                                      | The primary address, lowercased: the `email` claim. Change it with `UserEmailService`.                                                |
| `emailVerifyTime`                            | When the primary address was last proven. Empty until it has been.                                                                    |
| `emails`                                     | Every address, the primary first. See [Addresses](#addresses).                                                                        |
| `displayName`                                | The person's name, up to 200 characters. The `name` claim of an ID token with the `profile` scope.                                    |
| `externalId`                                 | Your own identifier for the user, up to 255 characters, unique in the project when set. The `external_id` claim.                      |
| `metadata`                                   | Free-form JSON for your backend, up to 8 KiB. Returned to a secret key only.                                                          |
| `customClaims`                               | JSON copied into every access token under `claims`, and to the top level of an ID token. Up to 2 KiB.                                 |
| `blocked`                                    | A blocked user cannot complete a flow or refresh a session. See [Blocking](#blocking).                                                |
| `groups`                                     | The user's groups, as `projects/{project}/groups/{group}`. Change them with [groups](emailauthn://docs/concepts/groups.md). |
| `credentials`                                | What the user can sign in with. See [Credentials](#credentials).                                                                      |
| `createTime`, `updateTime`, `lastSignInTime` | Set by EmailAuthn. `lastSignInTime` moves when a sign-in or a reset completes.                                                        |

> **Note:** `metadata` never reaches a publishable key or a user's own access token. A
> flow that completes in a browser or an app returns the user without it, and
> so does `GetUser` called with the user's token. `customClaims` are visible to
> the user, since they travel inside the access token.

### Credentials

`credentials` summarizes how the user can sign in. It never holds a secret.

| Field                    | Meaning                                                                                                                                      |
| ------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------- |
| `passwordSet`            | The user has a password.                                                                                                                     |
| `passwordChangeRequired` | The password must change at the next sign-in.                                                                                                |
| `totpEnrolled`           | The user has an authenticator app.                                                                                                           |
| `passkeyCount`           | How many passkeys the user has.                                                                                                              |
| `recoveryCodesRemaining` | Recovery codes not yet used.                                                                                                                 |
| `socialProviders`        | The IDs of the linked social providers, such as `google`.                                                                                    |
| `mfaEnrolled`            | The user holds a second factor that the project's policy counts now: an authenticator app or a passkey, with multi-factor authentication on. |

Every response that returns a user carries their addresses, groups, and credentials. Only the user in a [webhook](emailauthn://docs/integrate/webhooks.md) event carries none of the three.

## Addresses

A user signs in with any address they have, and the primary one is the address their tokens carry.

- **One per project.** An address belongs to at most one user in the project.
- **Primary.** Exactly one per user. It is the `email` claim and `User.email`.
- **Proven before it is stored.** Only a primary address may be unproven, on a user your backend created or imported without `emailVerified`. Any other address joins the user once someone has proved it, so a change nobody finished leaves nothing behind. The first emailed proof of such a user [removes what was registered before it](#until-the-address-is-proven).

### One address or several

A new project holds each user to one address. `oneEmailPerUser` in the [sign-in policy](emailauthn://docs/sign-in/policy.md#sign-ups-and-accounts) decides, shown as **One email per user** on the **Sign-in methods** page.

|                                          | On (the default)                          | Off                                                     |
| ---------------------------------------- | ----------------------------------------- | ------------------------------------------------------- |
| Addresses per user                       | 1                                         | Up to 10; an 11th fails with `LIMIT_REACHED`            |
| [Change the address](#change-an-address) | Yes                                       | Yes, for the primary                                    |
| [Add another](#add-an-address)           | `ONE_EMAIL_PER_USER`                      | Yes                                                     |
| A linked social account's address        | Never added                               | Added, when the provider verified it and no user has it |
| An imported user with several            | That user fails with `ONE_EMAIL_PER_USER` | Yes                                                     |

Turning it on while a user has several addresses fails with `ONE_EMAIL_PER_USER`, and the error's `users` metadata counts them. No address is removed for you: list those users with **More than one address** on the dashboard's **Users** page, or with `multipleEmails` on the management API's `ListProjectUsers`, and remove the extra ones on each user's page, or with `DeleteProjectUserEmail` or `DeleteUserEmail`.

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

| Field        | Meaning                                                                                                                                                                                                                                                                                                                  |
| ------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `name`       | `projects/{project}/users/{user}/emails/{email}`.                                                                                                                                                                                                                                                                        |
| `address`    | Lowercased. It never changes; a change of address is a new one in its place.                                                                                                                                                                                                                                             |
| `verifyTime` | When it was proven. Empty only on a primary address the user has not proven yet.                                                                                                                                                                                                                                         |
| `primary`    | Whether it is the primary address.                                                                                                                                                                                                                                                                                       |
| `createTime` | When it was added.                                                                                                                                                                                                                                                                                                       |
| `source`     | How it was added: `USER_EMAIL_SOURCE_SIGN_IN` (the sign-in that created the user), `USER_EMAIL_SOURCE_API` (your backend or your team), `USER_EMAIL_SOURCE_IMPORT`, `USER_EMAIL_SOURCE_SELF` (the user, through a `VERIFY_EMAIL` or `CHANGE_EMAIL` flow), or `USER_EMAIL_SOURCE_SOCIAL` (verified by a social provider). |

### Change an address

A change replaces the user's primary address: the new one takes its place, and the old one is removed and free for someone else. It works whether the project allows one address or several.

**The user proves the new address.** Start a [`FLOW_INTENT_CHANGE_EMAIL` flow](emailauthn://docs/concepts/flows.md#intents) with `email`, with the user's own access token after a recent sign-in, or with a secret key and `user`. EmailAuthn emails a code or link to the new address, and the user keeps the old one until it is proven. A user has one change open at a time: starting another cancels the first, so a mistyped address is fixed by asking again.

**Your backend already knows it is theirs.** `ChangeUserEmail` makes the change at once, with a secret key. Send only an address you proved yourself.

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

**A member of your team makes the change.** **Change**, on the user's page in the dashboard, or `ChangeProjectUserEmail` in the [management API](emailauthn://docs/manage/management-api.md), for a user who lost their mailbox. It takes a project developer or above. The user is not asked to prove the new address, so confirm who they are first.

In each case, when the project sends [security notices](emailauthn://docs/security/notices.md), the old address gets one that says what it was replaced with, masked. Sessions stay signed in, and tokens carry the new address from the next refresh.

### Add an address

With `oneEmailPerUser` off, a user may have more than one. To have them prove it, start a [`FLOW_INTENT_VERIFY_EMAIL` flow](emailauthn://docs/concepts/flows.md#intents) with `email`, the way a change starts. A user holds at most 3 open `VERIFY_EMAIL` flows.

From your backend, `CreateUserEmail` adds an address you proved yourself, with a secret key. `primary` also makes it the primary address.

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

### An address another user has

A change or an addition fails with `EMAIL_ALREADY_IN_USE` for a secret key. For a user's own token, the flow is [inert](emailauthn://docs/concepts/flows.md#addresses-that-cannot-sign-in): it looks the same, but sends nothing and never completes, so a user cannot learn which addresses other users have.

### Make an address primary

`SetPrimaryUserEmail` makes one of a user's other addresses primary. The old primary stays with the user, unless they never proved it: then it is removed. New tokens carry the new address from the next sign-in or refresh. When the project sends security notices, the old address is told.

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

### Remove an address

`DeleteUserEmail`, or **Remove** on the user's page in the dashboard, removes any address but the primary, which fails with `PRIMARY_EMAIL_REQUIRED`: [change it](#change-an-address), or make another address primary first. The user is told at their primary address, when the project sends security notices.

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

## Create a user

**By signing in.** A `SIGN_IN` flow that proves an address no user has creates the user and sets `userCreated` in the result. The proven address is the primary, verified. With sign-ups off on the project's **Sign-in methods** page, only existing users sign in; see [Sign-ups](emailauthn://docs/sign-in/sign-ups.md).

**From your backend.** `CreateUser` adds a user without a sign-in, with a secret key. Use it to create an account before the person's first visit. The new user signs in with `email` like any other. To give them a password too, read [Until the address is proven](#until-the-address-is-proven) first.

**Create a user** `POST /emailauthn.v1.UserService/CreateUser`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.UserService/CreateUser \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "user": {
      "externalId": "usr_1042",
      "metadata": {
        "plan": "pro"
      },
      "customClaims": {
        "role": "admin"
      }
    },
    "email": "linus@example.com",
    "emailVerified": true
  }'
```

Go:

```go
import "google.golang.org/protobuf/types/known/structpb"

request := emailauthnv1.CreateUserRequest_builder{
	User: emailauthnv1.User_builder{
		ExternalId: proto.String("usr_1042"),
		Metadata: &structpb.Struct{Fields: map[string]*structpb.Value{
			"plan": structpb.NewStringValue("pro"),
		}},
		CustomClaims: &structpb.Struct{Fields: map[string]*structpb.Value{
			"role": structpb.NewStringValue("admin"),
		}},
	}.Build(),
	Email:         proto.String("linus@example.com"),
	EmailVerified: proto.Bool(true),
}.Build()
created, err := client.Users.CreateUser(ctx, request)
if err != nil {
	return err
}
user := created.GetUser()
```

TypeScript:

```typescript
const { user } = await client.users.createUser({
  user: {
    externalId: "usr_1042",
    metadata: { plan: "pro" },
    customClaims: { role: "admin" },
  },
  email: "linus@example.com",
  emailVerified: true,
});
console.log(user?.name);
```

Python:

```python
from emailauthn.v1.user_pb import User
from emailauthn.v1.user_service_pb import CreateUserRequest
from protobuf.wkt import Struct

response = client.users.create_user(
    CreateUserRequest(
        user=User(
            external_id="usr_1042",
            metadata=Struct.from_python({"plan": "pro"}),
            custom_claims=Struct.from_python({"role": "admin"}),
        ),
        email="linus@example.com",
        email_verified=True,
    )
)
user = response.user
```

Kotlin:

```kotlin
import com.emailauthn.v1.createUserRequest
import com.emailauthn.v1.user
import com.google.protobuf.struct
import com.google.protobuf.value

val created = emailAuthn.users.createUser(
    createUserRequest {
        user = user {
            externalId = "usr_1042"
            metadata = struct { fields["plan"] = value { stringValue = "pro" } }
            customClaims = struct { fields["role"] = value { stringValue = "admin" } }
        }
        email = "linus@example.com"
        emailVerified = true
    },
).getOrThrow()
println(created.user.name)
```

Swift:

```swift
let user = try await emailauthn.users.createUser(
    request: .with {
        $0.user = .with {
            $0.externalID = "usr_1042"
            $0.metadata = ["plan": "pro"]
            $0.customClaims = ["role": "admin"]
        }
        $0.email = "linus@example.com"
        $0.emailVerified = true
    }
).result.get().user
print(user.name)
```

Dart:

```dart
final created = await client.users.createUser(
  CreateUserRequest(
    user: User(
      externalId: 'usr_1042',
      metadata: Struct(fields: {'plan': Value(stringValue: 'pro')}.entries),
      customClaims: Struct(
        fields: {'role': Value(stringValue: 'admin')}.entries,
      ),
    ),
    email: 'linus@example.com',
    emailVerified: true,
  ),
);
print(created.user.name);
```

Rust:

```rust
use emailauthn::buffa_types::Struct;

let created = client
    .users
    .create_user(v1::CreateUserRequest {
        user: v1::User {
            external_id: Some("usr_1042".into()),
            metadata: Struct::from_fields([("plan", "pro")]).into(),
            custom_claims: Struct::from_fields([("role", "admin")]).into(),
            ..Default::default()
        }
        .into(),
        email: Some("linus@example.com".into()),
        email_verified: Some(true),
        ..Default::default()
    })
    .await?
    .into_owned();
let user = created.user;
```

**Response**

```json
{
  "user": {
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb",
    "email": "linus@example.com",
    "emailVerifyTime": "2026-11-09T01:56:10.008280Z",
    "externalId": "usr_1042",
    "metadata": {
      "plan": "pro"
    },
    "customClaims": {
      "role": "admin"
    },
    "blocked": false,
    "createTime": "2026-11-09T01:56:10.008305Z",
    "updateTime": "2026-11-09T01:56:10.008305Z",
    "displayName": "",
    "emails": [
      {
        "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb/emails/01a1be05-2298-765a-a7ce-4262890a73bc",
        "address": "linus@example.com",
        "verifyTime": "2026-11-09T01:56:10.008280Z",
        "primary": true,
        "createTime": "2026-11-09T01:56:10.008305Z",
        "source": "USER_EMAIL_SOURCE_API"
      }
    ],
    "groups": [
      "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c"
    ],
    "credentials": {
      "passwordSet": false,
      "passwordChangeRequired": false,
      "totpEnrolled": false,
      "passkeyCount": 0,
      "recoveryCodesRemaining": 0,
      "mfaEnrolled": false
    }
  }
}
```

| Field                             | Meaning                                                                                                                                                                                                                                                             |
| --------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `user`                            | `displayName`, `externalId`, `metadata`, `customClaims`, and `blocked`. Other fields are ignored.                                                                                                                                                                   |
| `email`                           | Required. The primary address.                                                                                                                                                                                                                                      |
| `emailVerified`                   | Marks the address verified now. Set it only when you verified it yourself. Without it the address is primary but unproven until the user signs in with an emailed code or link. That first proof [removes credentials set before it](#until-the-address-is-proven). |
| `groups`                          | Groups to add the user to, beside the groups that [auto-join](emailauthn://docs/concepts/groups.md#auto-join) adds.                                                                                                                                       |
| `sendInvitation`, `invitationUri` | Emails the user an invitation that links to `invitationUri`.                                                                                                                                                                                                        |

An address another user already has fails with `EMAIL_ALREADY_IN_USE`, and an `externalId` another user has with `ALREADY_EXISTS`.

### Until the address is proven

Until someone proves an address of the user, nothing shows that whoever set the account up reads its mail. So the first emailed code or link that proves one removes everything registered before it: the password, the sessions and hosted-page sign-ins, the authenticator app and its recovery codes, the passkeys, the linked social accounts, and the flows left open. What the proving flow itself sets stays, such as the new password of a reset or the social account it links.

Nothing is removed when:

- the user already has a verified address,
- the flow that proves the address also created the user, so a password chosen at sign-up stays,
- the person proving it is signed in as the user: the flow was started from their session, or they are on the hosted page in a browser signed in as them.

A `VERIFY_EMAIL` or `CHANGE_EMAIL` flow started with a secret key counts as signed in only when it names the user's `session`. If your backend sets a password for a user it creates, set it after the address is proven, or pass `emailVerified` when you verified the address yourself.

Each removal writes its usual event, with `address_proven` as `detail.cause`, and sends its usual [security notice](emailauthn://docs/security/notices.md).

When a sign-in's proof removed a password, the same flow asks for a new one if the project [collects passwords at sign-up](emailauthn://docs/sign-in/passwords.md#sign-up-with-a-password). Otherwise the user signs in without one from then on, and can set one with a reset or `ChangePassword`.

### Invitations

With `sendInvitation`, EmailAuthn emails the new user a link to `invitationUri`, with `login_hint` set to their address. The link does not sign them in: it opens your app, which starts its own sign-in for that address. `invitationUri` is required, and its origin must be the origin of one of the project's redirect URIs or allowed origins, or of an OpenID Connect client's redirect URI; otherwise the call fails with `INVITATION_URI_NOT_ALLOWED` and creates no user.

An address on the project's [suppression list](emailauthn://docs/manage/email-providers.md) fails with `EMAIL_SUPPRESSED` and creates no user. If the email provider refuses the invitation, the call fails with `EMAIL_SEND_FAILED`, and the user has been created.

## Find users

Look one up by any of their addresses, or by your own ID:

**Look up a user** `POST /emailauthn.v1.UserService/LookupUser`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.UserService/LookupUser \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "email": "ada@example.com"
  }'
```

Go:

```go
request := emailauthnv1.LookupUserRequest_builder{
	Email: proto.String("ada@example.com"),
}.Build()
response, err := client.Users.LookupUser(ctx, request)
if err != nil {
	return err
}
user := response.GetUser()
```

TypeScript:

```typescript
const { user } = await client.users.lookupUser({
  key: { case: "email", value: "ada@example.com" },
});
console.log(user?.name);
```

Python:

```python
from emailauthn.v1.user_service_pb import LookupUserRequest
from protobuf import Oneof

response = client.users.lookup_user(
    LookupUserRequest(key=Oneof("email", "ada@example.com"))
)
user = response.user
```

Kotlin:

```kotlin
import com.emailauthn.v1.lookupUserRequest

val user = emailAuthn.users.lookupUser(
    lookupUserRequest { email = "ada@example.com" },
).getOrThrow().user
println(user.name)
```

Swift:

```swift
let user = try await emailauthn.users.lookupUser(
    request: .with {
        $0.email = "ada@example.com"
    }
).result.get().user
print(user.name)
```

Dart:

```dart
final response = await client.users.lookupUser(
  LookupUserRequest(email: 'ada@example.com'),
);
print(response.user.name);
```

Rust:

```rust
let response = client
    .users
    .lookup_user(v1::LookupUserRequest {
        key: Some(v1::lookup_user_request::Key::Email(
            "ada@example.com".into(),
        )),
        ..Default::default()
    })
    .await?
    .into_owned();
let user = response.user;
```

**Response**

```json
{
  "user": {
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
    "email": "ada@example.com",
    "emailVerifyTime": "2026-11-09T01:55:41.660963Z",
    "externalId": "",
    "metadata": {},
    "customClaims": {},
    "blocked": false,
    "createTime": "2026-11-09T01:55:41.660963Z",
    "updateTime": "2026-11-09T01:55:41.660963Z",
    "lastSignInTime": "2026-11-09T01:55:41.660963Z",
    "displayName": "",
    "emails": [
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
    ],
    "groups": [
      "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c"
    ],
    "credentials": {
      "passwordSet": false,
      "passwordChangeRequired": false,
      "totpEnrolled": false,
      "passkeyCount": 0,
      "recoveryCodesRemaining": 0,
      "mfaEnrolled": false
    }
  }
}
```

`ListUsers` lists users newest first, 50 to a page by default and up to 200 with `pageSize`. `emailContains` keeps users with an address that contains the text, ignoring case. `group` keeps the users in one group. Pass `nextPageToken` back as `pageToken` for the next page; an empty token means there are no more.

**List users** `POST /emailauthn.v1.UserService/ListUsers`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.UserService/ListUsers \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "pageSize": 50,
    "emailContains": "@example.com"
  }'
```

Go:

```go
request := emailauthnv1.ListUsersRequest_builder{
	PageSize:      proto.Int32(50),
	EmailContains: proto.String("@example.com"),
}.Build()
page, err := client.Users.ListUsers(ctx, request)
if err != nil {
	return err
}
users, nextPageToken := page.GetUsers(), page.GetNextPageToken()
```

TypeScript:

```typescript
const { users, nextPageToken } = await client.users.listUsers({
  pageSize: 50,
  emailContains: "@example.com",
});
console.log(users.map((user) => user.email));
```

Python:

```python
from emailauthn.v1.user_service_pb import ListUsersRequest

response = client.users.list_users(
    ListUsersRequest(page_size=50, email_contains="@example.com")
)
for user in response.users:
    print(user.name, user.email)
```

Kotlin:

```kotlin
import com.emailauthn.v1.listUsersRequest

val page = emailAuthn.users.listUsers(
    listUsersRequest {
        pageSize = 50
        emailContains = "@example.com"
    },
).getOrThrow()
page.usersList.forEach { println(it.email) }
val nextPageToken = page.nextPageToken
```

Swift:

```swift
let page = try await emailauthn.users.listUsers(
    request: .with {
        $0.pageSize = 50
        $0.emailContains = "@example.com"
    }
).result.get()
print(page.users.map(\.email), page.nextPageToken)
```

Dart:

```dart
final response = await client.users.listUsers(
  ListUsersRequest(pageSize: 50, emailContains: '@example.com'),
);
for (final user in response.users) {
  print(user.email);
}
```

Rust:

```rust
let response = client
    .users
    .list_users(
        v1::ListUsersRequest::default()
            .with_page_size(50)
            .with_email_contains("@example.com"),
    )
    .await?
    .into_owned();
let users = response.users;
let next_page_token = response.next_page_token.unwrap_or_default();
```

**Response**

```json
{
  "users": [
    {
      "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb",
      "email": "linus@example.com",
      "emailVerifyTime": "2026-11-09T01:56:10.008280Z",
      "externalId": "usr_1042",
      "metadata": {
        "plan": "pro"
      },
      "customClaims": {
        "role": "admin"
      },
      "blocked": false,
      "createTime": "2026-11-09T01:56:10.008305Z",
      "updateTime": "2026-11-09T01:56:10.008305Z",
      "displayName": "",
      "emails": [
        {
          "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb/emails/01a1be05-2298-765a-a7ce-4262890a73bc",
          "address": "linus@example.com",
          "verifyTime": "2026-11-09T01:56:10.008280Z",
          "primary": true,
          "createTime": "2026-11-09T01:56:10.008305Z",
          "source": "USER_EMAIL_SOURCE_API"
        }
      ],
      "groups": [
        "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c"
      ],
      "credentials": {
        "passwordSet": false,
        "passwordChangeRequired": false,
        "totpEnrolled": false,
        "passkeyCount": 0,
        "recoveryCodesRemaining": 0,
        "mfaEnrolled": false
      }
    },
    {
      "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
      "email": "ada@example.com",
      "emailVerifyTime": "2026-11-09T01:55:41.660963Z",
      "externalId": "",
      "metadata": {},
      "customClaims": {},
      "blocked": false,
      "createTime": "2026-11-09T01:55:41.660963Z",
      "updateTime": "2026-11-09T01:55:41.660963Z",
      "lastSignInTime": "2026-11-09T01:55:41.660963Z",
      "displayName": "",
      "emails": [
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
      ],
      "groups": [
        "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c"
      ],
      "credentials": {
        "passwordSet": false,
        "passwordChangeRequired": false,
        "totpEnrolled": false,
        "passkeyCount": 0,
        "recoveryCodesRemaining": 0,
        "mfaEnrolled": false
      }
    }
  ],
  "nextPageToken": "AaG-BIEVdOS6e8yAedsubg"
}
```

## Update a user

`UpdateUser` changes only the paths named in `updateMask`: `displayName`, `externalId`, `metadata`, `customClaims`, `blocked`. It needs a secret key, except that a user's own access token may change its own `displayName`; any other path from that token fails with `SECRET_KEY_REQUIRED`.

**Update a user** `POST /emailauthn.v1.UserService/UpdateUser`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.UserService/UpdateUser \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "user": {
      "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb",
      "customClaims": {
        "role": "owner"
      },
      "blocked": true
    },
    "updateMask": "customClaims,blocked"
  }'
```

Go:

```go
import (
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"google.golang.org/protobuf/types/known/structpb"
)

request := emailauthnv1.UpdateUserRequest_builder{
	User: emailauthnv1.User_builder{
		Name: proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb"),
		CustomClaims: &structpb.Struct{Fields: map[string]*structpb.Value{
			"role": structpb.NewStringValue("owner"),
		}},
		Blocked: proto.Bool(true),
	}.Build(),
	UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"custom_claims", "blocked"}},
}.Build()
updated, err := client.Users.UpdateUser(ctx, request)
if err != nil {
	return err
}
user := updated.GetUser()
```

TypeScript:

```typescript
const { user } = await client.users.updateUser({
  user: {
    name: "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb",
    customClaims: { role: "owner" },
    blocked: true,
  },
  // Mask paths are the proto field names: custom_claims, not customClaims.
  updateMask: { paths: ["custom_claims", "blocked"] },
});
console.log(user?.blocked);
```

Python:

```python
from emailauthn.v1.user_pb import User
from emailauthn.v1.user_service_pb import UpdateUserRequest
from protobuf.wkt import FieldMask, Struct

response = client.users.update_user(
    UpdateUserRequest(
        user=User(
            name="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb",
            custom_claims=Struct.from_python({"role": "owner"}),
            blocked=True,
        ),
        update_mask=FieldMask(paths=["custom_claims", "blocked"]),
    )
)
user = response.user
```

Kotlin:

```kotlin
import com.emailauthn.v1.updateUserRequest
import com.emailauthn.v1.user
import com.google.protobuf.fieldMask
import com.google.protobuf.struct
import com.google.protobuf.value

val updated = emailAuthn.users.updateUser(
    updateUserRequest {
        user = user {
            name = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb"
            customClaims = struct { fields["role"] = value { stringValue = "owner" } }
            blocked = true
        }
        updateMask = fieldMask { paths += listOf("custom_claims", "blocked") }
    },
).getOrThrow()
println(updated.user.blocked)
```

Swift:

```swift
let user = try await emailauthn.users.updateUser(
    request: .with {
        $0.user = .with {
            $0.name = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb"
            $0.customClaims = ["role": "owner"]
            $0.blocked = true
        }
        $0.updateMask = .init(protoPaths: ["custom_claims", "blocked"])
    }
).result.get().user
print(user.blocked)
```

Dart:

```dart
final updated = await client.users.updateUser(
  UpdateUserRequest(
    user: User(
      name: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb',
      customClaims: Struct(
        fields: {'role': Value(stringValue: 'owner')}.entries,
      ),
      blocked: true,
    ),
    updateMask: FieldMask(paths: ['custom_claims', 'blocked']),
  ),
);
print(updated.user.blocked);
```

Rust:

```rust
use emailauthn::buffa_types::{FieldMask, Struct};

let updated = client
    .users
    .update_user(v1::UpdateUserRequest {
        user: v1::User {
            name: Some("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb".into()),
            custom_claims: Struct::from_fields([("role", "owner")]).into(),
            blocked: Some(true),
            ..Default::default()
        }
        .into(),
        update_mask: FieldMask::from_paths(["custom_claims", "blocked"]).into(),
        ..Default::default()
    })
    .await?
    .into_owned();
let user = updated.user;
```

**Response**

```json
{
  "user": {
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb",
    "email": "linus@example.com",
    "emailVerifyTime": "2026-11-09T01:56:10.008280Z",
    "externalId": "usr_1042",
    "metadata": {
      "plan": "pro"
    },
    "customClaims": {
      "role": "owner"
    },
    "blocked": true,
    "createTime": "2026-11-09T01:56:10.008305Z",
    "updateTime": "2026-11-09T01:58:02.046170Z",
    "displayName": "",
    "emails": [
      {
        "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb/emails/01a1be05-2298-765a-a7ce-4262890a73bc",
        "address": "linus@example.com",
        "verifyTime": "2026-11-09T01:56:10.008280Z",
        "primary": true,
        "createTime": "2026-11-09T01:56:10.008305Z",
        "source": "USER_EMAIL_SOURCE_API"
      }
    ],
    "groups": [
      "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c"
    ],
    "credentials": {
      "passwordSet": false,
      "passwordChangeRequired": false,
      "totpEnrolled": false,
      "passkeyCount": 0,
      "recoveryCodesRemaining": 0,
      "mfaEnrolled": false
    }
  }
}
```

- `metadata` and `customClaims` are replaced whole, not merged.
- An `externalId` another user has fails with `ALREADY_EXISTS`.
- New `customClaims` appear in the next access token the session is issued, at its next refresh.
- The address is not a field here; see [Addresses](#addresses).

## Blocking

Set `blocked` to lock a user out. Blocking revokes every session the user has and every sign-in they hold on the hosted page, and cancels the flows they left open. While blocked:

- No flow completes for them. A secret key's `CreateFlow` fails with `USER_BLOCKED`; any other caller gets an [inert flow](emailauthn://docs/concepts/flows.md#addresses-that-cannot-sign-in), so it cannot tell. A sign-in that had passed its first factor when you blocked them fails with `USER_BLOCKED` for every caller, since the person had shown the account is theirs.
- `RefreshSession`, `AuthenticateSession`, and every call made with one of their access tokens fail with `SESSION_REVOKED`.

An access token issued before the block still verifies in your backend until it expires, 10 minutes by default. Call `AuthenticateSession` where that window matters; see [Verify tokens in your backend](emailauthn://docs/integrate/verify-tokens.md). Setting `blocked` back to false lets the user sign in again; their old sessions stay revoked.

## Delete a user

`DeleteUser` removes the user with their addresses, credentials, sessions, flows, and email records. It cannot be undone. If the address signs in again, it becomes a new user with a new ID. The project's [security log](emailauthn://docs/security/security-log.md) keeps the user's events, and records `user.deleted`. With `redactEvents`, the user's addresses, IP addresses, and user agents are taken out of those events.

**Delete a user** `POST /emailauthn.v1.UserService/DeleteUser`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.UserService/DeleteUser \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb"
  }'
```

Go:

```go
request := emailauthnv1.DeleteUserRequest_builder{
	Name: proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb"),
}.Build()
if _, err := client.Users.DeleteUser(ctx, request); err != nil {
	return err
}
```

TypeScript:

```typescript
await client.users.deleteUser({
  name: "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb",
});
```

Python:

```python
from emailauthn.v1.user_service_pb import DeleteUserRequest

client.users.delete_user(
    DeleteUserRequest(name="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb")
)
```

Kotlin:

```kotlin
import com.emailauthn.v1.deleteUserRequest

emailAuthn.users.deleteUser(
    deleteUserRequest { name = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb" },
).getOrThrow()
```

Swift:

```swift
_ = try await emailauthn.users.deleteUser(
    request: .with {
        $0.name = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb"
    }
).result.get()
```

Dart:

```dart
await client.users.deleteUser(
  DeleteUserRequest(name: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb'),
);
```

Rust:

```rust
client
    .users
    .delete_user(
        v1::DeleteUserRequest::default()
            .with_name("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb"),
    )
    .await?;
```

**Response**

```json
{}
```

## Self-service

A user's own access token, sent as the bearer credential from your app, may read and change some of the user's own account. It reaches only that user: a name of another user fails with `NOT_FOUND`.

| The user may                                                            | With                                                                                                                                                                                                                                                                       |
| ----------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Read their account, without `metadata`                                  | `GetUser`                                                                                                                                                                                                                                                                  |
| Change their display name                                               | `UpdateUser` with `displayName`                                                                                                                                                                                                                                            |
| List their addresses                                                    | `ListUserEmails`                                                                                                                                                                                                                                                           |
| Change their address                                                    | A `CHANGE_EMAIL` flow, after a recent sign-in                                                                                                                                                                                                                              |
| Add an address, where the project allows several                        | A `VERIFY_EMAIL` flow, after a recent sign-in                                                                                                                                                                                                                              |
| Make an address primary, or remove one                                  | `SetPrimaryUserEmail`, `DeleteUserEmail`, after a recent sign-in                                                                                                                                                                                                           |
| See and sign out their sessions                                         | `ListSessions`, `RevokeSession`, `RevokeUserSessions`; see [Sessions](emailauthn://docs/concepts/sessions.md)                                                                                                                                                    |
| Manage their password, authenticator app, passkeys, and social accounts | See [Passwords](emailauthn://docs/sign-in/passwords.md), [Multi-factor authentication](emailauthn://docs/sign-in/mfa.md), [Passkeys](emailauthn://docs/sign-in/passkeys.md), [Social sign-in](emailauthn://docs/sign-in/social.md) |

"After a recent sign-in" means within the project's reauthentication window, 10 minutes by default, and with a second factor when the user holds one. Otherwise the call fails with `REAUTHENTICATION_REQUIRED`: run a `REAUTHENTICATE` flow and retry. See [Sign-in policy](emailauthn://docs/sign-in/policy.md). [API keys](emailauthn://docs/concepts/api-keys.md) lists everything a user's token may call.

## Events

Each change writes an event to the [security log](emailauthn://docs/security/security-log.md) and to [webhooks](emailauthn://docs/integrate/webhooks.md): `user.created`, `user.updated`, `user.blocked`, `user.unblocked`, `user.deleted`, `user.email_added`, `user.email_removed`, `user.email_verified`, and `user.primary_email_changed`.

## Errors

| Reason                       | Cause                                                                                                                               |
| ---------------------------- | ----------------------------------------------------------------------------------------------------------------------------------- |
| `EMAIL_ALREADY_IN_USE`       | An address another user has, adding one the user already has, or changing to the one they have.                                     |
| `ONE_EMAIL_PER_USER`         | A second address in a project that allows one per user, or turning that on while users have several.                                |
| `ALREADY_EXISTS`             | An `externalId` another user has.                                                                                                   |
| `PRIMARY_EMAIL_REQUIRED`     | Removing the primary address.                                                                                                       |
| `LIMIT_REACHED`              | An 11th address, or a fourth open `VERIFY_EMAIL` flow.                                                                              |
| `INVITATION_URI_NOT_ALLOWED` | `invitationUri` shares no origin with the project's redirect URIs or allowed origins, or its OpenID Connect clients' redirect URIs. |
| `SECRET_KEY_REQUIRED`        | A user's token called a secret-key method, or changed a field other than `displayName`.                                             |
| `REAUTHENTICATION_REQUIRED`  | A user's token is not recent enough for the change.                                                                                 |
| `NOT_FOUND`                  | No such user or address in the project.                                                                                             |
