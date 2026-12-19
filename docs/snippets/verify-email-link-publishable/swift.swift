let verified = try await emailauthn.flows.verifyEmailLink(
    request: .with {
        $0.linkToken = linkToken
        $0.flowToken = flowToken
    }
).result.get()
let accessToken = verified.result.accessToken
let refreshToken = verified.result.refreshToken
