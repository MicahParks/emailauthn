import com.emailauthn.v1.lookupUserRequest

val user = emailAuthn.users.lookupUser(
    lookupUserRequest { email = "ada@example.com" },
).getOrThrow().user
println(user.name)
