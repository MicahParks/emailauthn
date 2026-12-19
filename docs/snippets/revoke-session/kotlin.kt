import com.emailauthn.v1.revokeSessionRequest

val revoked = emailAuthn.sessions.revokeSession(
    revokeSessionRequest { refreshToken = "ea_rt_AaG-BIEWcWa_0rio-AAAAAEq9v..." },
).getOrThrow()
println(revoked.session.name)
