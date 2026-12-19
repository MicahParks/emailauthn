import com.emailauthn.v1.listUsersRequest

val page = emailAuthn.users.listUsers(
    listUsersRequest {
        pageSize = 50
        emailContains = "@example.com"
    },
).getOrThrow()
page.usersList.forEach { println(it.email) }
val nextPageToken = page.nextPageToken
