import com.emailauthn.v1.listSessionsRequest

val page = emailAuthn.sessions.listSessions(
    listSessionsRequest {
        parent = "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"
        pageSize = 50
    },
).getOrThrow()
page.sessionsList.forEach { println(it.name) }
val nextPageToken = page.nextPageToken
