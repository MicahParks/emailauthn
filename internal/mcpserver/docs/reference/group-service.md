# GroupService

Groups and their group members. Secret key only. Group members are listed with `ListUsers(group)`.

Each method is a `POST` to `{base}/emailauthn.v1.GroupService/{Method}` with a JSON body; `{base}` is your instance's public URL plus `/api`, such as `https://auth.example.com/api`. Fields are listed by their JSON names. [API overview](emailauthn://docs/reference.md) covers authentication, types, and pagination; [Errors](emailauthn://docs/reference/errors.md) lists every reason a call can fail with.

---

## CreateGroup

`POST /emailauthn.v1.GroupService/CreateGroup`

[AIP-133](https://google.aip.dev/133).

Accepts a secret key only.

### Request

- `group` (Group · required): See [Group](emailauthn://docs/reference/group-service.md#group).
- `requestId` (string): [AIP-155](https://google.aip.dev/155).

### Response

- `group` (Group): See [Group](emailauthn://docs/reference/group-service.md#group).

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

---

## GetGroup

`POST /emailauthn.v1.GroupService/GetGroup`

[AIP-131](https://google.aip.dev/131).

Accepts a secret key only.

### Request

- `name` (string · required): `projects/{project}/groups/{group}`.

### Response

- `group` (Group): See [Group](emailauthn://docs/reference/group-service.md#group).

**Get a group** `POST /emailauthn.v1.GroupService/GetGroup`

cURL:

```bash
curl https://auth.example.com/api/emailauthn.v1.GroupService/GetGroup \
  -H "Authorization: Bearer $EMAILAUTHN_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c"
  }'
```

Go:

```go
request := emailauthnv1.GetGroupRequest_builder{
	Name: proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c"),
}.Build()
response, err := client.Groups.GetGroup(ctx, request)
if err != nil {
	return err
}
group := response.GetGroup()
```

TypeScript:

```typescript
const { group } = await client.groups.getGroup({
  name: "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c",
});
console.log(group?.displayName);
```

Python:

```python
from emailauthn.v1.group_service_pb import GetGroupRequest

response = client.groups.get_group(
    GetGroupRequest(
        name="projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c"
    )
)
print(response.group.display_name)
```

Kotlin:

```kotlin
import com.emailauthn.v1.getGroupRequest

val response = emailAuthn.groups.getGroup(
    getGroupRequest { name = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c" },
).getOrThrow()
println(response.group.displayName)
```

Swift:

```swift
let group = try await emailauthn.groups.getGroup(
    request: .with {
        $0.name = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c"
    }
).result.get().group
print(group.displayName)
```

Dart:

```dart
final response = await client.groups.getGroup(
  GetGroupRequest(
    name: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c',
  ),
);
print(response.group.displayName);
```

Rust:

```rust
let response = client
    .groups
    .get_group(
        v1::GetGroupRequest::default()
            .with_name("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c"),
    )
    .await?
    .into_owned();
let group = response.group;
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
    "memberCount": 12,
    "createTime": "2026-11-10T09:12:03.118204Z",
    "updateTime": "2026-11-10T09:12:03.118204Z"
  }
}
```

---

## ListGroups

`POST /emailauthn.v1.GroupService/ListGroups`

Ordered by display name. [AIP-132](https://google.aip.dev/132).

Accepts a secret key only.

### Request

- `pageSize` (int32): At most 200. Defaults to 50.
- `pageToken` (string)

### Response

- `groups` (list of Group): See [Group](emailauthn://docs/reference/group-service.md#group).
- `nextPageToken` (string)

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

**Response**

```json
{
  "groups": [
    {
      "name": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c",
      "displayName": "Staff",
      "description": "Everyone at Example.",
      "autoJoin": "GROUP_AUTO_JOIN_DOMAINS",
      "autoJoinDomains": [
        "example.com"
      ],
      "memberCount": 12,
      "createTime": "2026-11-10T09:12:03.118204Z",
      "updateTime": "2026-11-10T09:12:03.118204Z"
    }
  ],
  "nextPageToken": ""
}
```

---

## UpdateGroup

`POST /emailauthn.v1.GroupService/UpdateGroup`

[AIP-134](https://google.aip.dev/134).

Accepts a secret key only.

### Request

- `group` (Group · required): See [Group](emailauthn://docs/reference/group-service.md#group).
- `updateMask` (FieldMask · required): Paths among `display_name`, `description`, `auto_join`, `auto_join_domains`.

### Response

- `group` (Group): See [Group](emailauthn://docs/reference/group-service.md#group).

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

---

## DeleteGroup

`POST /emailauthn.v1.GroupService/DeleteGroup`

Refused while an OIDC client admits only listed groups and this is one of them. [AIP-135](https://google.aip.dev/135).

Accepts a secret key only.

### Request

- `name` (string · required): `projects/{project}/groups/{group}`.

### Response

No fields.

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

**Response**

```json
{}
```

---

## AddGroupMembers

`POST /emailauthn.v1.GroupService/AddGroupMembers`

Adds up to 100 users; already a group member is not an error. [AIP-136](https://google.aip.dev/136).

Accepts a secret key only.

### Request

- `group` (string · required): `projects/{project}/groups/{group}`.
- `users` (list of string · required): `projects/{project}/users/{user}`, 1 to 100.

### Response

- `group` (Group): See [Group](emailauthn://docs/reference/group-service.md#group).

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

---

## RemoveGroupMembers

`POST /emailauthn.v1.GroupService/RemoveGroupMembers`

Removes up to 100 users; not a group member is not an error. [AIP-136](https://google.aip.dev/136).

Accepts a secret key only.

### Request

- `group` (string · required): `projects/{project}/groups/{group}`.
- `users` (list of string · required): `projects/{project}/users/{user}`, 1 to 100.

### Response

- `group` (Group): See [Group](emailauthn://docs/reference/group-service.md#group).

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
    "memberCount": 11,
    "createTime": "2026-11-10T09:12:03.118204Z",
    "updateTime": "2026-11-10T09:12:03.118204Z"
  }
}
```

---

## Group

A set of users, carried as the `groups` claim by UUID so a rename breaks nothing.

- `name` (string · output only): `projects/{project}/groups/{group}`.
- `displayName` (string · required): Unique in the project, case-insensitively. 1 to 100 characters.
- `description` (string): At most 500 characters.
- `autoJoin` (GroupAutoJoin): Applied once, when a user is created; a change leaves existing users alone. See [GroupAutoJoin](emailauthn://docs/reference/group-service.md#group-auto-join).
- `autoJoinDomains` (list of string): Required for GROUP_AUTO_JOIN_DOMAINS. Subdomains match.
- `memberCount` (int32 · output only)
- `createTime` (Timestamp · output only)
- `updateTime` (Timestamp · output only)
- `etag` (string): [AIP-154](https://google.aip.dev/154). The management API refuses a stale one on update and delete.

---

## GroupAutoJoin

| Value                         | Meaning                                                |
| ----------------------------- | ------------------------------------------------------ |
| `GROUP_AUTO_JOIN_UNSPECIFIED` | Same as OFF.                                           |
| `GROUP_AUTO_JOIN_OFF`         |                                                        |
| `GROUP_AUTO_JOIN_EVERYONE`    |                                                        |
| `GROUP_AUTO_JOIN_DOMAINS`     | Users whose primary address is in `auto_join_domains`. |
