_ = try await emailauthn.passwords.setUserPassword(
    request: .with {
        $0.user = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
        $0.password = "correct horse battery staple"
        $0.revokeSessions = true
    }
).result.get()
