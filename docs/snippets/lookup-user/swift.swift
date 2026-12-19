let user = try await emailauthn.users.lookupUser(
    request: .with {
        $0.email = "ada@example.com"
    }
).result.get().user
print(user.name)
