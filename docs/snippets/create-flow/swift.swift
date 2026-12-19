let created = try await emailauthn.flows.createFlow(
    request: .with {
        $0.intent = .signIn
        $0.email = "ada@example.com"
        $0.endUserIpAddress = "203.0.113.7"
        $0.endUserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)"
    }
).result.get()
let flowName = created.flow.name
let flowToken = created.flowToken
