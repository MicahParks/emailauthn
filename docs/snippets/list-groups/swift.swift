let page = try await emailauthn.groups.listGroups(
    request: .with {
        $0.pageSize = 50
    }
).result.get()
for group in page.groups {
    print(group.displayName, group.memberCount)
}
let nextPageToken = page.nextPageToken
