let begun = try await emailauthn.totp.beginTotpEnrollment(
    request: .with {
        $0.parent = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
    }
).result.get()
let secret = begun.enrollment.secret
let otpauthUri = begun.enrollment.otpauthUri
