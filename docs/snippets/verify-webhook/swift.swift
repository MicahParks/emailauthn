import EmailAuthn
import Foundation

func webhookStatus(signatureHeader: String?, body: Data) throws -> Int {
    do {
        let event = try verifyWebhook(
            secret: ProcessInfo.processInfo.environment["EMAILAUTHN_WEBHOOK_SECRET"] ?? "",
            signatureHeader: signatureHeader,
            body: body
        )
        if event.type == .userCreated {
            print(event.endUser, event.email)
        }
        return 204
    } catch is WebhookSignatureError {
        return 400
    }
}
