final created = await client.groups.createGroup(
  CreateGroupRequest(
    group: Group(
      displayName: 'Staff',
      description: 'Everyone at Example.',
      autoJoin: GroupAutoJoin.GROUP_AUTO_JOIN_DOMAINS,
      autoJoinDomains: ['example.com'],
    ),
  ),
);
print(created.group.name);
