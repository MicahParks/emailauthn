import com.connectrpc.getOrThrow
import com.emailauthn.EmailAuthn

val emailAuthn = EmailAuthn(
    System.getenv("EMAILAUTHN_API_KEY"),
    System.getenv("EMAILAUTHN_BASE_URL"),
)
