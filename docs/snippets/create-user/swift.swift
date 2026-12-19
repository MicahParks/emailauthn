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
