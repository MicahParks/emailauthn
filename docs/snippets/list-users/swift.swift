let page = try await emailauthn.users.listUsers(
    request: .with {
        $0.pageSize = 50
        $0.emailContains = "@example.com"
    }
).result.get()
print(page.users.map(\.email), page.nextPageToken)
