import com.emailauthn.v1.verifyEmailLinkRequest

val verified = emailAuthn.flows.verifyEmailLink(
    verifyEmailLinkRequest {
        this.linkToken = linkToken
        this.flowToken = flowToken
    },
).getOrThrow()
val accessToken = verified.result.accessToken
val refreshToken = verified.result.refreshToken
