let created = try await emailauthn.flows.createFlow(
    request: .with {
        $0.intent = .signIn
        $0.email = "ada@example.com"
        $0.sendEmail = .with { $0.delivery = .returned }
    }
).result.get()
let code = created.code
let link = created.link
