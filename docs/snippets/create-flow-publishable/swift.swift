let emailauthn = EmailAuthnClient(
    apiKey: "ea_pk_...",
    baseURL: URL(string: "https://auth.example.com/api")!
)

let created = try await emailauthn.flows.createFlow(
    request: .with {
        $0.intent = .signIn
        $0.email = "ada@example.com"
        $0.captchaToken = captchaToken
    }
).result.get()
let flowName = created.flow.name
let flowToken = created.flowToken
