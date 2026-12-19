import com.emailauthn.v1.changeUserEmailRequest

val changed = emailAuthn.userEmails.changeUserEmail(
    changeUserEmailRequest {
        user = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
        address = "ada@work.example"
    },
).getOrThrow()
println(changed.userEmail.address)
