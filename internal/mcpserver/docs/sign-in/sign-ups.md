# Sign-ups

A sign-up is a sign-in for an address no user holds yet. There is no separate sign-up form or call: the same `FLOW_INTENT_SIGN_IN` flow proves the address, and when it completes, EmailAuthn creates the [user](emailauthn://docs/concepts/users.md) and signs them in. The result's `userCreated` is true.

Sign-ups are open in a new project. You can close them, invite users one at a time, or bring them from another system.

## Open sign-ups

With `signUpsEnabled` on in the [sign-in policy](emailauthn://docs/sign-in/policy.md), anyone who proves control of an address gets an account:

- **By email**, with an emailed code or link. The email uses the `sign_up` wording instead of `sign_in`. See [Email codes and links](emailauthn://docs/sign-in/email.md#which-email-each-intent-sends).
- **With a social account**, when the provider allows it. See [Social sign-in](emailauthn://docs/sign-in/social.md#allow-sign-up).

The new user's address is verified, since they proved it to sign up.

### Passwords at sign-up

A password never creates a user. Typed for an address no user holds, it fails with `PASSWORD_INCORRECT`, like any wrong password, so nobody can claim an address they cannot read.

To give new users a password, set `passwordAtSignUp`. After the address is proven, the flow waits at `FLOW_STEP_NEW_PASSWORD`, optional or required. See [Passwords](emailauthn://docs/sign-in/passwords.md#sign-up-with-a-password).

### Abuse rules

Every sign-up email passes the project's [abuse rules](emailauthn://docs/security/abuse-protection.md) before it is sent: the email domain rules (an allow list, a block list, and disposable addresses), CAPTCHA for publishable keys and the hosted sign-in page, and the hourly limits per address and per IP address. A sign-up through a social provider that verified the address sends no email, and still passes the domain rules and the hourly limits.

## Close sign-ups

Turn `signUpsEnabled` off on the project's **Sign-in methods** page, or through `UpdateSignInPolicy`. Existing users still sign in, and you still create users yourself with `CreateUser` or an import. A sign-in for an unknown address then goes nowhere, and what the caller learns depends on its key:

- **A secret key** gets `SIGN_UPS_DISABLED` (`FAILED_PRECONDITION`) when the flow is created with that address, or when it is identified.
- **A publishable key, or the hosted sign-in page**, gets a flow that looks like any other. It sends no email and refuses every proof. A page in the browser never learns which addresses have accounts.

A social sign-in for an address no user holds fails with `SIGN_UPS_DISABLED` for every caller, after the provider's round trip.

The switch is checked again when a flow completes, so a sign-up already under way when you close sign-ups fails at its last step.

Each social provider also has `allowSignUp`, on by default. With it off, that provider signs in existing users and links to them, and never creates one, even while sign-ups are open. See [Social sign-in](emailauthn://docs/sign-in/social.md#allow-sign-up).

## Invitations

`CreateUser` with a secret key creates a user whatever the sign-ups switch says. With `sendInvitation`, it also emails them an invitation:

```json
{
  "user": {
    "displayName": "Grace Hopper"
  },
  "email": "grace@example.com",
  "sendInvitation": true,
  "invitationUri": "https://app.example.com/welcome",
  "groups": [
    "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be05-2b3c-7d4e-8f90-a1b2c3d4e5f6"
  ]
}
```

The invitation carries one link, to `invitationUri` with a `login_hint` query parameter holding the address:

```text
https://app.example.com/welcome?login_hint=grace%40example.com
```

The link does not sign the user in. It is your page: start a sign-in there with the address from `login_hint`, and the user proves it with a code or link as usual. The invitation's wording is yours to change, as the `invitation` purpose; see [Email design](emailauthn://docs/manage/email-design.md).

`invitationUri` must share an origin with one of the project's redirect URIs or allowed origins, or with a redirect URI of one of its [OpenID Connect](emailauthn://docs/integrate/openid-connect.md) clients. Otherwise the call fails with `INVITATION_URI_NOT_ALLOWED` and creates no user. Leave `emailVerified` off for an invited user: their first sign-in verifies the address.

Without `sendInvitation`, `CreateUser` sends nothing. Set `emailVerified` when you have already verified the address yourself. Until the address is proven, the first emailed code or link [removes a password set before it](emailauthn://docs/concepts/users.md#until-the-address-is-proven).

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

## Imports

To bring users from another system, use `UserService.ImportUsers` with a secret key, or `ProjectUserService.ImportProjectUsers` in the [management API](emailauthn://docs/manage/management-api.md) with the token of a project developer or above. Each call takes 1 to 500 users. Each user has its address, or several where the project allows them: exactly one primary, and every other one verified. It may carry a password hash, a display name, an external ID, metadata, custom claims, groups, and whether it is blocked.

```bash
curl https://auth.example.com/api/emailauthn.admin.v1.ProjectUserService/ImportProjectUsers \
  -H "Authorization: Bearer $EMAILAUTHN_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "parent": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859",
    "users": [
      {
        "emails": [
          { "address": "ada@example.com", "verified": true, "primary": true }
        ],
        "externalId": "usr_1001",
        "displayName": "Ada Lovelace",
        "passwordHash": {
          "algorithm": "PASSWORD_HASH_ALGORITHM_BCRYPT",
          "encoded": "$2b$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"
        }
      }
    ]
  }'
```

`EMAILAUTHN_TOKEN` holds a personal access token (`ea_pat_…`) or the bootstrap token (`ea_bt_…`).

Each user is imported on its own. The response has one result per entry, in order:

| Result                 | Meaning                                                                                                              |
| ---------------------- | -------------------------------------------------------------------------------------------------------------------- |
| `user`                 | The user was created.                                                                                                |
| `skipped`              | A user already holds one of the addresses or the external ID. Nothing changed, so a retry of the same batch is safe. |
| `reason` and `message` | The entry was refused, such as for an unsupported hash, and the others went on.                                      |

Imports ignore the sign-ups switch and send no email. Each created user writes `user.created` with source `import`. [Passwords](emailauthn://docs/sign-in/passwords.md#import-hashes) lists the hash formats, and `passwordChangeRequired`, with a hash, makes the user choose a new password at their first sign-in.

For one user at a time, `CreateUser` then `SetUserPassword` with `passwordHash` does the same. Until the address is proven, the first emailed code or link [removes a password set before it](emailauthn://docs/concepts/users.md#until-the-address-is-proven).

## Groups at sign-up

A [group](emailauthn://docs/concepts/groups.md) with auto-join takes in every new user it matches, however they were created: a sign-up, `CreateUser`, an import, or a social sign-in.

| `autoJoin`                 | Joins                                                                                  |
| -------------------------- | -------------------------------------------------------------------------------------- |
| `GROUP_AUTO_JOIN_OFF`      | Nobody.                                                                                |
| `GROUP_AUTO_JOIN_EVERYONE` | Every new user.                                                                        |
| `GROUP_AUTO_JOIN_DOMAINS`  | New users whose primary address is on one of `autoJoinDomains`, or a subdomain of one. |

Auto-join applies once, when the user is created; it never moves existing users. A user belongs to at most 25 groups, and auto-join past that is skipped.

## Know when a user signs up

- **In the flow.** `result.userCreated` is true on the flow that created the user.
- **By webhook or the security log.** `user.created` carries `detail.source`: `sign_in` for a sign-up by email, `social` for one through a social provider, `api` for `CreateUser`, and `import` for an import. See [Webhooks](emailauthn://docs/integrate/webhooks.md).
