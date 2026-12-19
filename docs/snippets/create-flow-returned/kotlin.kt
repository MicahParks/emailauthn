import com.emailauthn.v1.EmailDelivery
import com.emailauthn.v1.FlowIntent
import com.emailauthn.v1.createFlowRequest
import com.emailauthn.v1.sendEmailInput

val created = emailAuthn.flows.createFlow(
    createFlowRequest {
        intent = FlowIntent.FLOW_INTENT_SIGN_IN
        email = "ada@example.com"
        sendEmail = sendEmailInput { delivery = EmailDelivery.EMAIL_DELIVERY_RETURNED }
    },
).getOrThrow()
val code = created.code
val link = created.link
