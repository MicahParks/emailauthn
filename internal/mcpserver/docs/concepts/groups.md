# Groups

A group is a named set of a project's users, such as "Staff" or "Beta testers". Each group member's access tokens list their groups, so your backend can decide what a user may do without a call. An [OpenID Connect](emailauthn://docs/integrate/openid-connect.md) client can admit only the users in some groups. Groups carry no permissions of their own: what a group means is up to your app.

There are three ways to manage them:

- **The product API.** `GroupService`, with a secret key. A publishable key or a user's access token gets `SECRET_KEY_REQUIRED`.
- **The dashboard.** The project's **Groups** page. A user's page shows their groups in its **Groups** section.
- **The management API.** `ProjectGroupService`, for scripts, with a personal access token. A viewer may read; a developer or above may change. See [Management API](emailauthn://docs/manage/management-api.md).

All three change the same groups and answer the same `Group`.

## The group

**Create a group** `POST /emailauthn.v1.GroupService/CreateGroup`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.GroupService/CreateGroup \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "group": {
      "displayName": "Staff",
      "description": "Everyone at Example.",
      "autoJoin": "GROUP_AUTO_JOIN_DOMAINS",
      "autoJoinDomains": [
        "example.com"
      ]
    }
  }'
```

Go:

```go
request := emailauthnv1.CreateGroupRequest_builder{
	Group: emailauthnv1.Group_builder{
		DisplayName:     proto.String("Staff"),
		Description:     proto.String("Everyone at Example."),
		AutoJoin:        emailauthnv1.GroupAutoJoin_GROUP_AUTO_JOIN_DOMAINS.Enum(),
		AutoJoinDomains: []string{"example.com"},
	}.Build(),
}.Build()
created, err := client.Groups.CreateGroup(ctx, request)
if err != nil {
	return err
}
group := created.GetGroup()
```

TypeScript:

```typescript
import { GroupAutoJoin } from "emailauthn";

const { group } = await client.groups.createGroup({
  group: {
    displayName: "Staff",
    description: "Everyone at Example.",
    autoJoin: GroupAutoJoin.DOMAINS,
    autoJoinDomains: ["example.com"],
  },
});
console.log(group?.name);
```

Python:

```python
from emailauthn.v1.group_pb import Group, GroupAutoJoin
from emailauthn.v1.group_service_pb import CreateGroupRequest

created = client.groups.create_group(
    CreateGroupRequest(
        group=Group(
            display_name="Staff",
            description="Everyone at Example.",
            auto_join=GroupAutoJoin.DOMAINS,
            auto_join_domains=["example.com"],
        )
    )
)
print(created.group.name)
```

Kotlin:

```kotlin
import com.emailauthn.v1.GroupAutoJoin
import com.emailauthn.v1.createGroupRequest
import com.emailauthn.v1.group

val created = emailAuthn.groups.createGroup(
    createGroupRequest {
        group = group {
            displayName = "Staff"
            description = "Everyone at Example."
            autoJoin = GroupAutoJoin.GROUP_AUTO_JOIN_DOMAINS
            autoJoinDomains += "example.com"
        }
    },
).getOrThrow()
println(created.group.name)
```

Swift:

```swift
let group = try await emailauthn.groups.createGroup(
    request: .with {
        $0.group = .with {
            $0.displayName = "Staff"
            $0.description_p = "Everyone at Example."
            $0.autoJoin = .domains
            $0.autoJoinDomains = ["example.com"]
        }
    }
).result.get().group
print(group.name)
```

Dart:

```dart
final created = await client.groups.createGroup(
  CreateGroupRequest(
    group: Group(
      displayName: 'Staff',
      description: 'Everyone at Example.',
      autoJoin: GroupAutoJoin.GROUP_AUTO_JOIN_DOMAINS,
      autoJoinDomains: ['example.com'],
    ),
  ),
);
print(created.group.name);
```

Rust:

```rust
let created = client
    .groups
    .create_group(v1::CreateGroupRequest {
        group: v1::Group {
            display_name: Some("Staff".into()),
            description: Some("Everyone at Example.".into()),
            auto_join: Some(v1::GroupAutoJoin::Domains.into()),
            auto_join_domains: vec!["example.com".into()],
            ..Default::default()
        }
        .into(),
        ..Default::default()
    })
    .await?
    .into_owned();
let group = created.group;
```

**Response**

```json
{
  "group": {
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c",
    "displayName": "Staff",
    "description": "Everyone at Example.",
    "autoJoin": "GROUP_AUTO_JOIN_DOMAINS",
    "autoJoinDomains": [
      "example.com"
    ],
    "memberCount": 0,
    "createTime": "2026-11-10T09:12:03.118204Z",
    "updateTime": "2026-11-10T09:12:03.118204Z"
  }
}
```

| Field                      | Meaning                                                                                                                     |
| -------------------------- | --------------------------------------------------------------------------------------------------------------------------- |
| `name`                     | `projects/{project}/groups/{group}`. The group ID is a UUID that never changes.                                             |
| `displayName`              | Required. 1 to 100 characters, trimmed. Unique in the project, ignoring case: a second "staff" fails with `ALREADY_EXISTS`. |
| `description`              | Up to 500 characters.                                                                                                       |
| `autoJoin`                 | Which new users join on their own. See [Auto-join](#auto-join).                                                             |
| `autoJoinDomains`          | The domains for `GROUP_AUTO_JOIN_DOMAINS`.                                                                                  |
| `memberCount`              | How many users are in the group. Output only.                                                                               |
| `createTime`, `updateTime` | Output only.                                                                                                                |

`UpdateGroup` changes the paths named in `updateMask`, which is required: `displayName`, `description`, `autoJoin`, `autoJoinDomains`.

**Update a group** `POST /emailauthn.v1.GroupService/UpdateGroup`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.GroupService/UpdateGroup \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "group": {
      "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c",
      "description": "Everyone employed by Example."
    },
    "updateMask": "description"
  }'
```

Go:

```go
import "google.golang.org/protobuf/types/known/fieldmaskpb"

request := emailauthnv1.UpdateGroupRequest_builder{
	Group: emailauthnv1.Group_builder{
		Name:        proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c"),
		Description: proto.String("Everyone employed by Example."),
	}.Build(),
	UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"description"}},
}.Build()
updated, err := client.Groups.UpdateGroup(ctx, request)
if err != nil {
	return err
}
group := updated.GetGroup()
```

TypeScript:

```typescript
const { group } = await client.groups.updateGroup({
  group: {
    name: "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c",
    description: "Everyone employed by Example.",
  },
  updateMask: { paths: ["description"] },
});
console.log(group?.description);
```

Python:

```python
from emailauthn.v1.group_pb import Group
from emailauthn.v1.group_service_pb import UpdateGroupRequest
from protobuf.wkt import FieldMask

updated = client.groups.update_group(
    UpdateGroupRequest(
        group=Group(
            name="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c",
            description="Everyone employed by Example.",
        ),
        update_mask=FieldMask(paths=["description"]),
    )
)
print(updated.group.description)
```

Kotlin:

```kotlin
import com.emailauthn.v1.group
import com.emailauthn.v1.updateGroupRequest
import com.google.protobuf.fieldMask

val updated = emailAuthn.groups.updateGroup(
    updateGroupRequest {
        group = group {
            name = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c"
            description = "Everyone employed by Example."
        }
        updateMask = fieldMask { paths += "description" }
    },
).getOrThrow()
println(updated.group.description)
```

Swift:

```swift
let group = try await emailauthn.groups.updateGroup(
    request: .with {
        $0.group = .with {
            $0.name = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c"
            $0.description_p = "Everyone employed by Example."
        }
        $0.updateMask = .init(protoPaths: ["description"])
    }
).result.get().group
print(group.description_p)
```

Dart:

```dart
final updated = await client.groups.updateGroup(
  UpdateGroupRequest(
    group: Group(
      name: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c',
      description: 'Everyone employed by Example.',
    ),
    updateMask: FieldMask(paths: ['description']),
  ),
);
print(updated.group.description);
```

Rust:

```rust
use emailauthn::buffa_types::FieldMask;

let updated = client
    .groups
    .update_group(v1::UpdateGroupRequest {
        group: v1::Group {
            name: Some("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c".into()),
            description: Some("Everyone employed by Example.".into()),
            ..Default::default()
        }
        .into(),
        update_mask: FieldMask::from_paths(["description"]).into(),
        ..Default::default()
    })
    .await?
    .into_owned();
let group = updated.group;
```

**Response**

```json
{
  "group": {
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c",
    "displayName": "Staff",
    "description": "Everyone employed by Example.",
    "autoJoin": "GROUP_AUTO_JOIN_DOMAINS",
    "autoJoinDomains": [
      "example.com"
    ],
    "memberCount": 12,
    "createTime": "2026-11-10T09:12:03.118204Z",
    "updateTime": "2026-11-11T14:30:19.004512Z"
  }
}
```

`GetGroup` reads one group. `ListGroups` lists them by display name, ignoring case.

**List groups** `POST /emailauthn.v1.GroupService/ListGroups`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.GroupService/ListGroups \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "pageSize": 50
  }'
```

Go:

```go
request := emailauthnv1.ListGroupsRequest_builder{
	PageSize: proto.Int32(50),
}.Build()
page, err := client.Groups.ListGroups(ctx, request)
if err != nil {
	return err
}
groups, nextPageToken := page.GetGroups(), page.GetNextPageToken()
```

TypeScript:

```typescript
const { groups, nextPageToken } = await client.groups.listGroups({
  pageSize: 50,
});
for (const group of groups) {
  console.log(group.displayName, group.memberCount);
}
```

Python:

```python
from emailauthn.v1.group_service_pb import ListGroupsRequest

response = client.groups.list_groups(ListGroupsRequest(page_size=50))
for group in response.groups:
    print(group.display_name, group.member_count)
```

Kotlin:

```kotlin
import com.emailauthn.v1.listGroupsRequest

val page = emailAuthn.groups.listGroups(
    listGroupsRequest { pageSize = 50 },
).getOrThrow()
page.groupsList.forEach { println("${it.displayName} ${it.memberCount}") }
val nextPageToken = page.nextPageToken
```

Swift:

```swift
let page = try await emailauthn.groups.listGroups(
    request: .with {
        $0.pageSize = 50
    }
).result.get()
for group in page.groups {
    print(group.displayName, group.memberCount)
}
let nextPageToken = page.nextPageToken
```

Dart:

```dart
final response = await client.groups.listGroups(
  ListGroupsRequest(pageSize: 50),
);
for (final group in response.groups) {
  print('${group.displayName} ${group.memberCount}');
}
final nextPageToken = response.nextPageToken;
```

Rust:

```rust
let response = client
    .groups
    .list_groups(
        v1::ListGroupsRequest::default()
            .with_page_size(50),
    )
    .await?
    .into_owned();
let groups = response.groups;
let next_page_token = response.next_page_token.unwrap_or_default();
```

## Group members

`AddGroupMembers` and `RemoveGroupMembers` take 1 to 100 user names per call. Adding a user who is already in the group, or removing one who is not, is not an error. When `AddGroupMembers` names a user the project does not have, the whole call fails with `NOT_FOUND` and nothing changes; `RemoveGroupMembers` ignores such a name. Each answers the group with its new `memberCount`.

**Add members to a group** `POST /emailauthn.v1.GroupService/AddGroupMembers`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.GroupService/AddGroupMembers \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "group": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c",
    "users": [
      "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
      "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb"
    ]
  }'
```

Go:

```go
request := emailauthnv1.AddGroupMembersRequest_builder{
	Group: proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c"),
	Users: []string{
		"projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
		"projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb",
	},
}.Build()
added, err := client.Groups.AddGroupMembers(ctx, request)
if err != nil {
	return err
}
group := added.GetGroup()
```

TypeScript:

```typescript
const { group } = await client.groups.addGroupMembers({
  group: "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c",
  users: [
    "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
    "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb",
  ],
});
console.log(group?.memberCount);
```

Python:

```python
from emailauthn.v1.group_service_pb import AddGroupMembersRequest

added = client.groups.add_group_members(
    AddGroupMembersRequest(
        group="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c",
        users=[
            "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
            "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb",
        ],
    )
)
print(added.group.member_count)
```

Kotlin:

```kotlin
import com.emailauthn.v1.addGroupMembersRequest

val added = emailAuthn.groups.addGroupMembers(
    addGroupMembersRequest {
        group = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c"
        users += listOf(
            "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
            "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb",
        )
    },
).getOrThrow()
println(added.group.memberCount)
```

Swift:

```swift
let group = try await emailauthn.groups.addGroupMembers(
    request: .with {
        $0.group = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c"
        $0.users = [
            "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e",
            "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb",
        ]
    }
).result.get().group
print(group.memberCount)
```

Dart:

```dart
final added = await client.groups.addGroupMembers(
  AddGroupMembersRequest(
    group: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c',
    users: [
      'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e',
      'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb',
    ],
  ),
);
print(added.group.memberCount);
```

Rust:

```rust
let added = client
    .groups
    .add_group_members(v1::AddGroupMembersRequest {
        group: Some("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c".into()),
        users: vec![
            "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e".into(),
            "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb".into(),
        ],
        ..Default::default()
    })
    .await?
    .into_owned();
let group = added.group;
```

**Response**

```json
{
  "group": {
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c",
    "displayName": "Staff",
    "description": "Everyone at Example.",
    "autoJoin": "GROUP_AUTO_JOIN_DOMAINS",
    "autoJoinDomains": [
      "example.com"
    ],
    "memberCount": 14,
    "createTime": "2026-11-10T09:12:03.118204Z",
    "updateTime": "2026-11-10T09:12:03.118204Z"
  }
}
```

**Remove members from a group** `POST /emailauthn.v1.GroupService/RemoveGroupMembers`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.GroupService/RemoveGroupMembers \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "group": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c",
    "users": [
      "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb"
    ]
  }'
```

Go:

```go
request := emailauthnv1.RemoveGroupMembersRequest_builder{
	Group: proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c"),
	Users: []string{
		"projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb",
	},
}.Build()
removed, err := client.Groups.RemoveGroupMembers(ctx, request)
if err != nil {
	return err
}
group := removed.GetGroup()
```

TypeScript:

```typescript
const { group } = await client.groups.removeGroupMembers({
  group: "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c",
  users: ["projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb"],
});
console.log(group?.memberCount);
```

Python:

```python
from emailauthn.v1.group_service_pb import RemoveGroupMembersRequest

removed = client.groups.remove_group_members(
    RemoveGroupMembersRequest(
        group="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c",
        users=[
            "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb"
        ],
    )
)
print(removed.group.member_count)
```

Kotlin:

```kotlin
import com.emailauthn.v1.removeGroupMembersRequest

val removed = emailAuthn.groups.removeGroupMembers(
    removeGroupMembersRequest {
        group = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c"
        users += "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb"
    },
).getOrThrow()
println(removed.group.memberCount)
```

Swift:

```swift
let group = try await emailauthn.groups.removeGroupMembers(
    request: .with {
        $0.group = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c"
        $0.users = ["projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb"]
    }
).result.get().group
print(group.memberCount)
```

Dart:

```dart
final removed = await client.groups.removeGroupMembers(
  RemoveGroupMembersRequest(
    group: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c',
    users: [
      'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb',
    ],
  ),
);
print(removed.group.memberCount);
```

Rust:

```rust
let removed = client
    .groups
    .remove_group_members(v1::RemoveGroupMembersRequest {
        group: Some("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c".into()),
        users: vec!["projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb".into()],
        ..Default::default()
    })
    .await?
    .into_owned();
let group = removed.group;
```

To list the users in a group, call `ListUsers` with `group` set to the group's name; see [Users and addresses](emailauthn://docs/concepts/users.md#find-users). A user's `groups` field lists the groups they are in.

`CreateUser` takes `groups` to add the new user at once.

## Auto-join

`autoJoin` decides which users join the group when they are created.

| Value                      | New users who join                                                                                                                                              |
| -------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `GROUP_AUTO_JOIN_OFF`      | None. Users are added by hand or by the API. The default.                                                                                                       |
| `GROUP_AUTO_JOIN_EVERYONE` | Every new user.                                                                                                                                                 |
| `GROUP_AUTO_JOIN_DOMAINS`  | Each new user whose primary address is at one of `autoJoinDomains`, or at a subdomain of one: `example.com` matches `ada@example.com` and `ada@eu.example.com`. |

`autoJoinDomains` holds up to 50 host names, each with a dot, such as `example.com`; no wildcards or addresses. They are lowercased, a leading `@` or trailing dot is dropped, and an internationalized name is stored in its ASCII form, so `bücher.de` becomes `xn--bcher-kva.de` and matches addresses written either way. `GROUP_AUTO_JOIN_DOMAINS` needs at least one domain, and the other values take none. Changing `autoJoin` without also naming `autoJoinDomains` in the mask clears the domains.

Auto-join applies once, when the user is created, however that happens: a sign-up, `CreateUser`, or a social sign-in. It never adds existing users, and a user who leaves an auto-join group stays out. Auto-join groups that would take a new user past 25 groups are skipped, so a sign-up never fails because of them.

## Limits

| Limit                        | Value |
| ---------------------------- | ----- |
| Groups per user              | 25    |
| Groups per project           | 1,000 |
| Users per add or remove call | 100   |
| Auto-join domains per group  | 50    |

A call that would pass a limit of 25 or 1,000 fails with `LIMIT_REACHED`; the error's metadata carries `limit` (`groups_per_user` or `groups_per_project`) and `max`. The cap on a user's groups keeps an access token small enough for a request header.

## The groups claim

A group member's access tokens carry `groups`: the IDs of their groups, without the `projects/…/groups/` prefix. A user in no groups has no `groups` claim.

```json
{
  "sub": "01a1be04-8115-74e4-ba7b-cc8079db2e6e",
  "groups": ["01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c"]
}
```

A change in group membership shows in the next access token, when the session next refreshes, so an access token can be one lifetime behind (10 minutes by default). An OpenID Connect client's ID token carries `groups` only when the client asked for the `groups` scope. See [Access tokens](emailauthn://docs/concepts/access-tokens.md).

## OpenID Connect clients

An OpenID Connect client can list up to 100 allowed groups. Only users in them may sign in to that client; anyone else is refused with `OIDC_ACCESS_DENIED`. A client with none admits every user. See [OpenID Connect](emailauthn://docs/integrate/openid-connect.md).

A group a client lists cannot be deleted: `DeleteGroup` fails with `GROUP_IN_USE`, and the error's metadata `oidc_clients` names the clients. Remove the group from them first.

**Delete a group** `POST /emailauthn.v1.GroupService/DeleteGroup`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.GroupService/DeleteGroup \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c"
  }'
```

Go:

```go
request := emailauthnv1.DeleteGroupRequest_builder{
	Name: proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c"),
}.Build()
if _, err := client.Groups.DeleteGroup(ctx, request); err != nil {
	return err
}
```

TypeScript:

```typescript
await client.groups.deleteGroup({
  name: "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c",
});
```

Python:

```python
from emailauthn.v1.group_service_pb import DeleteGroupRequest

client.groups.delete_group(
    DeleteGroupRequest(
        name="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c"
    )
)
```

Kotlin:

```kotlin
import com.emailauthn.v1.deleteGroupRequest

emailAuthn.groups.deleteGroup(
    deleteGroupRequest { name = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c" },
).getOrThrow()
```

Swift:

```swift
_ = try await emailauthn.groups.deleteGroup(
    request: .with {
        $0.name = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c"
    }
).result.get()
```

Dart:

```dart
await client.groups.deleteGroup(
  DeleteGroupRequest(
    name: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c',
  ),
);
```

Rust:

```rust
client
    .groups
    .delete_group(
        v1::DeleteGroupRequest::default()
            .with_name("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c"),
    )
    .await?;
```

Deleting a group removes its memberships. Its group members' tokens drop it at their next refresh.

## Events

Each change writes an event to the [security log](emailauthn://docs/security/security-log.md) and to [webhooks](emailauthn://docs/integrate/webhooks.md):

| Event                  | When                                                                                            |
| ---------------------- | ----------------------------------------------------------------------------------------------- |
| `group.created`        | A group was created.                                                                            |
| `group.updated`        | A group changed. Its detail lists the `fields` that changed.                                    |
| `group.deleted`        | A group was deleted.                                                                            |
| `group.member_added`   | Users joined. Its detail lists the `users` that were added; no event is written when none were. |
| `group.member_removed` | Users left. Its detail lists the `users` that were removed.                                     |

A user who joins at creation, by `groups` or auto-join, writes no `group.member_added`: the `user.created` event covers it.

## Errors

| Reason                | Cause                                                                                |
| --------------------- | ------------------------------------------------------------------------------------ |
| `ALREADY_EXISTS`      | Another group has the display name, ignoring case.                                   |
| `LIMIT_REACHED`       | A user would be in more than 25 groups, or the project would have more than 1,000.   |
| `GROUP_IN_USE`        | An OpenID Connect client lists the group.                                            |
| `NOT_FOUND`           | No such group, or `AddGroupMembers` names a user the project does not have.          |
| `INVALID_ARGUMENT`    | A name or description too long, a bad domain, or domains that do not fit `autoJoin`. |
| `SECRET_KEY_REQUIRED` | `GroupService` was called with a publishable key or a user's token.                  |
