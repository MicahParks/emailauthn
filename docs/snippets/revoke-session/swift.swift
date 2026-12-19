let revoked = try await emailauthn.sessions.revokeSession(
    request: .with {
        $0.refreshToken = "ea_rt_AaG-BIEWcWa_0rio-AAAAAEq9v..."
    }
).result.get()
print(revoked.session.revokeTime.date)
