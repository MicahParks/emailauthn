import com.emailauthn.v1.FlowIntent
import com.emailauthn.v1.createFlowRequest

val emailAuthn = EmailAuthn("ea_pk_...", "https://auth.example.com/api")

val created = emailAuthn.flows.createFlow(
    createFlowRequest {
        intent = FlowIntent.FLOW_INTENT_SIGN_IN
        email = "ada@example.com"
        this.captchaToken = captchaToken
    },
).getOrThrow()
val flowName = created.flow.name
val flowToken = created.flowToken
