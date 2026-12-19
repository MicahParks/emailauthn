import com.emailauthn.v1.createUserRequest
import com.emailauthn.v1.user
import com.google.protobuf.struct
import com.google.protobuf.value

val created = emailAuthn.users.createUser(
    createUserRequest {
        user = user {
            externalId = "usr_1042"
            metadata = struct { fields["plan"] = value { stringValue = "pro" } }
            customClaims = struct { fields["role"] = value { stringValue = "admin" } }
        }
        email = "linus@example.com"
        emailVerified = true
    },
).getOrThrow()
println(created.user.name)
