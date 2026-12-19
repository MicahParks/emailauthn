import EmailAuthn
import Foundation

let environment = ProcessInfo.processInfo.environment
let emailauthn = EmailAuthnClient(
    apiKey: environment["EMAILAUTHN_API_KEY"] ?? "",
    baseURL: URL(string: environment["EMAILAUTHN_BASE_URL"] ?? "")!
)
