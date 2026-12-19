import com.emailauthn.v1.PasswordHashAlgorithm
import com.emailauthn.v1.importUsersRequest
import com.emailauthn.v1.importedEmail
import com.emailauthn.v1.importedUser
import com.emailauthn.v1.passwordHash

val imported = emailAuthn.users.importUsers(
    importUsersRequest {
        users += importedUser {
            emails += importedEmail {
                address = "grace@example.com"
                verified = true
                primary = true
            }
            externalId = "auth0|64f1c2a9e1b2"
            displayName = "Grace Hopper"
            passwordHash = passwordHash {
                algorithm = PasswordHashAlgorithm.PASSWORD_HASH_ALGORITHM_BCRYPT
                encoded = "\$2b\$10\$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"
            }
        }
    },
).getOrThrow()
imported.resultsList.forEach { println("${it.skipped} ${it.message}") }
