let refreshed = try await emailauthn.sessions.refreshSession(
    request: .with {
        $0.refreshToken = "ea_rt_AaG-BIEWcWa_0rio-AAAAAAx3k..."
        $0.endUserIpAddress = "203.0.113.7"
        $0.endUserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)"
    }
).result.get()
let accessToken = refreshed.accessToken
let refreshToken = refreshed.refreshToken
