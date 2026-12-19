import com.emailauthn.v1.updateUserRequest
import com.emailauthn.v1.user
import com.google.protobuf.fieldMask
import com.google.protobuf.struct
import com.google.protobuf.value

val updated = emailAuthn.users.updateUser(
    updateUserRequest {
        user = user {
            name = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb"
            customClaims = struct { fields["role"] = value { stringValue = "owner" } }
            blocked = true
        }
        updateMask = fieldMask { paths += listOf("custom_claims", "blocked") }
    },
).getOrThrow()
println(updated.user.blocked)
