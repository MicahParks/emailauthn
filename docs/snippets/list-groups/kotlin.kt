import com.emailauthn.v1.listGroupsRequest

val page = emailAuthn.groups.listGroups(
    listGroupsRequest { pageSize = 50 },
).getOrThrow()
page.groupsList.forEach { println("${it.displayName} ${it.memberCount}") }
val nextPageToken = page.nextPageToken
