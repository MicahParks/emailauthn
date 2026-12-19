import com.emailauthn.WEBHOOK_SIGNATURE_HEADER
import com.emailauthn.WebhookSignatureException
import com.emailauthn.v1.EventType
import com.emailauthn.verifyWebhook
import com.sun.net.httpserver.HttpHandler

val webhook = HttpHandler { exchange ->
    val status = try {
        val event = verifyWebhook(
            secret = System.getenv("EMAILAUTHN_WEBHOOK_SECRET"),
            signatureHeader = exchange.requestHeaders.getFirst(WEBHOOK_SIGNATURE_HEADER),
            body = exchange.requestBody.readBytes(),
        )
        if (event.type == EventType.EVENT_TYPE_USER_CREATED) {
            println("${event.endUser} ${event.email}")
        }
        204
    } catch (e: WebhookSignatureException) {
        400
    }
    exchange.sendResponseHeaders(status, -1)
    exchange.close()
}
