import com.emailauthn.v1.authenticateSessionRequest

val authenticated = emailAuthn.sessions.authenticateSession(
    authenticateSessionRequest {
        accessToken = "eyJhbGciOiJSUzI1NiIsImtpZCI6IjAxYTFiZTA0LTU4OTEtNzE5Ny05OWQ5LTE0MDgyMDdlZDI5YyIsInR5cCI6ImF0K2p3dCJ9..."
    },
).getOrThrow()
println(authenticated.user.name)
println(authenticated.session.name)
