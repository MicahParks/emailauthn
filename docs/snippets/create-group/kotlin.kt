import com.emailauthn.v1.GroupAutoJoin
import com.emailauthn.v1.createGroupRequest
import com.emailauthn.v1.group

val created = emailAuthn.groups.createGroup(
    createGroupRequest {
        group = group {
            displayName = "Staff"
            description = "Everyone at Example."
            autoJoin = GroupAutoJoin.GROUP_AUTO_JOIN_DOMAINS
            autoJoinDomains += "example.com"
        }
    },
).getOrThrow()
println(created.group.name)
