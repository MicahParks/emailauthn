# UserService

Manages users.

Each method is a `POST` to `{base}/emailauthn.v1.UserService/{Method}` with a JSON body; `{base}` is your instance's public URL plus `/api`, such as `https://auth.example.com/api`. Fields are listed by their JSON names. [API overview](emailauthn://docs/reference.md) covers authentication, types, and pagination; [Errors](emailauthn://docs/reference/errors.md) lists every reason a call can fail with.

---

## GetUser

`POST /emailauthn.v1.UserService/GetUser`

Secret key, or a user's access token for its own (without `metadata`). [AIP-131](https://google.aip.dev/131).

Accepts a secret key or a user's access token.

### Request

- `name` (string · required): `projects/{project}/users/{user}`.

### Response

- `user` (User): See [User](emailauthn://docs/reference/user-service.md#user).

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

---

## LookupUser

`POST /emailauthn.v1.UserService/LookupUser`

Finds one user by any of their addresses or by external ID. Secret key only; POST only, the request carries an address. [AIP-136](https://google.aip.dev/136).

Accepts a secret key only.

### Request

- `email` (string · one of key)
- `externalId` (string · one of key)

Set exactly one of `email` or `externalId`; one is required.

### Response

- `user` (User): See [User](emailauthn://docs/reference/user-service.md#user).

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

---

## ListUsers

`POST /emailauthn.v1.UserService/ListUsers`

Newest first. Secret key only; POST only, the filter may carry an address. [AIP-132](https://google.aip.dev/132).

Accepts a secret key only.

### Request

- `pageSize` (int32): At most 200. Defaults to 50.
- `pageToken` (string)
- `emailContains` (string): Case-insensitive substring of any address.
- `group` (string): `projects/{project}/groups/{group}`: only its group members.

### Response

- `users` (list of User): See [User](emailauthn://docs/reference/user-service.md#user).
- `nextPageToken` (string)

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

---

## CreateUser

`POST /emailauthn.v1.UserService/CreateUser`

Creates a user without a flow. Secret key only. [AIP-133](https://google.aip.dev/133).

Accepts a secret key only.

### Request

- `user` (User · required): `name`, `email`, and output-only fields are ignored. See [User](emailauthn://docs/reference/user-service.md#user).
- `email` (string · required): The primary address.
- `emailVerified` (bool): Marks it verified now. Use when the caller already verified it.
- `sendInvitation` (bool): Emails the user an invitation linking to `invitation_uri`.
- `invitationUri` (string): Must share an origin with a redirect URI or allowed origin of the project.
- `groups` (list of string): `projects/{project}/groups/{group}`, beside the auto-join groups.
- `requestId` (string): [AIP-155](https://google.aip.dev/155).

### Response

- `user` (User): See [User](emailauthn://docs/reference/user-service.md#user).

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

---

## UpdateUser

`POST /emailauthn.v1.UserService/UpdateUser`

Secret key; a user's access token may change only its own `display_name`. [AIP-134](https://google.aip.dev/134).

Accepts a secret key or a user's access token.

### Request

- `user` (User · required): `name` selects the user. See [User](emailauthn://docs/reference/user-service.md#user).
- `updateMask` (FieldMask · required): Paths among `display_name`, `external_id`, `metadata`, `custom_claims`, `blocked`.

### Response

- `user` (User): See [User](emailauthn://docs/reference/user-service.md#user).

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

---

## DeleteUser

`POST /emailauthn.v1.UserService/DeleteUser`

Deletes the user and every credential and session. Secret key only. [AIP-135](https://google.aip.dev/135).

Accepts a secret key only.

### Request

- `name` (string · required): `projects/{project}/users/{user}`.
- `redactEvents` (bool): Also redact the user from the security log: their addresses and labels become `[redacted]`, and `detail`, IP addresses, and user agents are cleared on their events (a staff member's own IP address and user agent are kept).

### Response

No fields.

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

---

## ImportUsers

`POST /emailauthn.v1.UserService/ImportUsers`

Creates up to 500 users, with password hashes from another system. Each succeeds or fails alone. Secret key only. [AIP-136](https://google.aip.dev/136).

Accepts a secret key only.

### Request

- `users` (list of ImportedUser · required): 1 to 500. See [ImportedUser](emailauthn://docs/reference/user-service.md#imported-user).

### Response

- `results` (list of ImportUserResult): One per request entry, in order. See [ImportUserResult](emailauthn://docs/reference/user-service.md#import-user-result).

**Import users** `POST /emailauthn.v1.UserService/ImportUsers`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.UserService/ImportUsers \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "users": [
      {
        "emails": [
          {
            "address": "grace@example.com",
            "verified": true,
            "primary": true
          }
        ],
        "externalId": "auth0|64f1c2a9e1b2",
        "displayName": "Grace Hopper",
        "passwordHash": {
          "algorithm": "PASSWORD_HASH_ALGORITHM_BCRYPT",
          "encoded": "$2b$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"
        }
      }
    ]
  }'
```

Go:

```go
request := emailauthnv1.ImportUsersRequest_builder{
	Users: []*emailauthnv1.ImportedUser{
		emailauthnv1.ImportedUser_builder{
			Emails: []*emailauthnv1.ImportedEmail{
				emailauthnv1.ImportedEmail_builder{
					Address:  proto.String("grace@example.com"),
					Verified: proto.Bool(true),
					Primary:  proto.Bool(true),
				}.Build(),
			},
			ExternalId:  proto.String("auth0|64f1c2a9e1b2"),
			DisplayName: proto.String("Grace Hopper"),
			PasswordHash: emailauthnv1.PasswordHash_builder{
				Algorithm: emailauthnv1.PasswordHashAlgorithm_PASSWORD_HASH_ALGORITHM_BCRYPT.Enum(),
				Encoded:   proto.String("$2b$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"),
			}.Build(),
		}.Build(),
	},
}.Build()
imported, err := client.Users.ImportUsers(ctx, request)
if err != nil {
	return err
}
results := imported.GetResults()
```

TypeScript:

```typescript
import { PasswordHashAlgorithm } from "emailauthn";

const { results } = await client.users.importUsers({
  users: [
    {
      emails: [
        {
          address: "grace@example.com",
          verified: true,
          primary: true,
        },
      ],
      externalId: "auth0|64f1c2a9e1b2",
      displayName: "Grace Hopper",
      passwordHash: {
        algorithm: PasswordHashAlgorithm.BCRYPT,
        encoded: "$2b$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy",
      },
    },
  ],
});
for (const result of results) {
  console.log(result.skipped, result.message);
}
```

Python:

```python
from emailauthn.v1.password_pb import PasswordHash, PasswordHashAlgorithm
from emailauthn.v1.user_service_pb import (
    ImportedEmail,
    ImportedUser,
    ImportUsersRequest,
)

imported = client.users.import_users(
    ImportUsersRequest(
        users=[
            ImportedUser(
                emails=[
                    ImportedEmail(
                        address="grace@example.com", verified=True, primary=True
                    )
                ],
                external_id="auth0|64f1c2a9e1b2",
                display_name="Grace Hopper",
                password_hash=PasswordHash(
                    algorithm=PasswordHashAlgorithm.BCRYPT,
                    encoded="$2b$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy",
                ),
            )
        ]
    )
)
for result in imported.results:
    print(result.skipped, result.message)
```

Kotlin:

```kotlin
import com.emailauthn.v1.PasswordHashAlgorithm
import com.emailauthn.v1.importUsersRequest
import com.emailauthn.v1.importedEmail
import com.emailauthn.v1.importedUser
import com.emailauthn.v1.passwordHash

val imported = emailAuthn.users.importUsers(
    importUsersRequest {
        users += importedUser {
            emails += importedEmail {
                address = "grace@example.com"
                verified = true
                primary = true
            }
            externalId = "auth0|64f1c2a9e1b2"
            displayName = "Grace Hopper"
            passwordHash = passwordHash {
                algorithm = PasswordHashAlgorithm.PASSWORD_HASH_ALGORITHM_BCRYPT
                encoded = "\$2b\$10\$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"
            }
        }
    },
).getOrThrow()
imported.resultsList.forEach { println("${it.skipped} ${it.message}") }
```

Swift:

```swift
let imported = try await emailauthn.users.importUsers(
    request: .with {
        $0.users = [
            .with {
                $0.emails = [
                    .with {
                        $0.address = "grace@example.com"
                        $0.verified = true
                        $0.primary = true
                    }
                ]
                $0.externalID = "auth0|64f1c2a9e1b2"
                $0.displayName = "Grace Hopper"
                $0.passwordHash = .with {
                    $0.algorithm = .bcrypt
                    $0.encoded = "$2b$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"
                }
            }
        ]
    }
).result.get()
for result in imported.results {
    print(result.skipped, result.message)
}
```

Dart:

```dart
final imported = await client.users.importUsers(
  ImportUsersRequest(
    users: [
      ImportedUser(
        emails: [
          ImportedEmail(
            address: 'grace@example.com',
            verified: true,
            primary: true,
          ),
        ],
        externalId: 'auth0|64f1c2a9e1b2',
        displayName: 'Grace Hopper',
        passwordHash: PasswordHash(
          algorithm: PasswordHashAlgorithm.PASSWORD_HASH_ALGORITHM_BCRYPT,
          encoded:
              r'$2b$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy',
        ),
      ),
    ],
  ),
);
for (final result in imported.results) {
  print('${result.skipped} ${result.message}');
}
```

Rust:

```rust
let imported = client
    .users
    .import_users(v1::ImportUsersRequest {
        users: vec![v1::ImportedUser {
            emails: vec![v1::ImportedEmail {
                address: Some("grace@example.com".into()),
                verified: Some(true),
                primary: Some(true),
                ..Default::default()
            }],
            external_id: Some("auth0|64f1c2a9e1b2".into()),
            display_name: Some("Grace Hopper".into()),
            password_hash: v1::PasswordHash {
                algorithm: Some(v1::PasswordHashAlgorithm::Bcrypt.into()),
                encoded: Some("$2b$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy".into()),
                ..Default::default()
            }
            .into(),
            ..Default::default()
        }],
        ..Default::default()
    })
    .await?
    .into_owned();
let results = imported.results;
```

**Response**

```json
{
  "results": [
    {
      "user": {
        "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-3a41-7c62-9d0e-1f2a3b4c5d6e",
        "email": "grace@example.com",
        "emailVerifyTime": "2026-11-09T01:55:41.660963Z",
        "externalId": "auth0|64f1c2a9e1b2",
        "metadata": {},
        "customClaims": {},
        "blocked": false,
        "createTime": "2026-11-09T01:55:41.660963Z",
        "updateTime": "2026-11-09T01:55:41.660963Z",
        "displayName": "Grace Hopper",
        "emails": [
          {
            "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-3a41-7c62-9d0e-1f2a3b4c5d6e/emails/01a1be05-3a41-7c62-9d0e-1f2a3b4c5d6f",
            "address": "grace@example.com",
            "verifyTime": "2026-11-09T01:55:41.660963Z",
            "primary": true,
            "createTime": "2026-11-09T01:55:41.660963Z",
            "source": "USER_EMAIL_SOURCE_IMPORT"
          }
        ],
        "groups": [
          "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c"
        ],
        "credentials": {
          "passwordSet": true,
          "passwordChangeRequired": false,
          "totpEnrolled": false,
          "passkeyCount": 0,
          "recoveryCodesRemaining": 0,
          "mfaEnrolled": false
        }
      },
      "skipped": false
    }
  ]
}
```

---

## User

A person in a project, reached by any of their verified addresses.

- `name` (string · output only): `projects/{project}/users/{user}`.
- `email` (string): The primary address, the `email` claim. Output only; change it with UserEmailService.
- `emailVerifyTime` (Timestamp · output only): When the primary address was last proven.
- `externalId` (string): The caller's own identifier. Unique within the project when set.
- `metadata` (Struct): Free-form data returned to secret-key callers only. At most 8 KiB as JSON.
- `customClaims` (Struct): Claims in every access token under `claims`, and top level in ID tokens. At most 2 KiB; reserved keys refused.
- `blocked` (bool): A blocked user cannot complete a flow or refresh a session.
- `createTime` (Timestamp · output only)
- `updateTime` (Timestamp · output only)
- `lastSignInTime` (Timestamp · output only)
- `displayName` (string): The `name` claim of the `profile` scope. At most 200 characters. Never asked for by the hosted page.
- `emails` (list of UserEmail · output only): Every address, the primary first. See [UserEmail](emailauthn://docs/reference/user-email-service.md#user-email).
- `groups` (list of string): `projects/{project}/groups/{group}`. Output only; change with GroupService.
- `credentials` (UserCredentials · output only): See [UserCredentials](emailauthn://docs/reference/user-service.md#user-credentials).

---

## UserCredentials

What a user can sign in with. Never a secret.

- `passwordSet` (bool)
- `passwordChangeRequired` (bool): The password must change at the next sign-in.
- `totpEnrolled` (bool)
- `passkeyCount` (int32)
- `recoveryCodesRemaining` (int32)
- `socialProviders` (list of string): IDs of the linked social providers, such as `google`.
- `mfaEnrolled` (bool): True when the user holds a second factor the sign-in policy counts now: TOTP or a passkey, with MFA on.

---

## ImportedUser

- `emails` (list of ImportedEmail · required): At least one, exactly one primary. See [ImportedEmail](emailauthn://docs/reference/user-service.md#imported-email).
- `externalId` (string)
- `displayName` (string)
- `metadata` (Struct)
- `customClaims` (Struct)
- `passwordHash` (PasswordHash): See [PasswordHash](emailauthn://docs/reference/password-service.md#password-hash).
- `passwordChangeRequired` (bool)
- `groups` (list of string): `projects/{project}/groups/{group}`.
- `blocked` (bool)

---

## ImportedEmail

- `address` (string · required)
- `verified` (bool)
- `primary` (bool)

---

## ImportUserResult

- `user` (User): Set on success. See [User](emailauthn://docs/reference/user-service.md#user).
- `skipped` (bool): True when a user already held one of the addresses or the external ID; nothing changed.
- `reason` (ErrorReason): Set on failure, as an error's reason would be. See [ErrorReason](emailauthn://docs/reference/errors.md#reasons).
- `message` (string)
