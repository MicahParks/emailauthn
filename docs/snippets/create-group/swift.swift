let group = try await emailauthn.groups.createGroup(
    request: .with {
        $0.group = .with {
            $0.displayName = "Staff"
            $0.description_p = "Everyone at Example."
            $0.autoJoin = .domains
            $0.autoJoinDomains = ["example.com"]
        }
    }
).result.get().group
print(group.name)
