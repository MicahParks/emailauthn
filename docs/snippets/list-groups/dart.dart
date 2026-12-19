final response = await client.groups.listGroups(
  ListGroupsRequest(pageSize: 50),
);
for (final group in response.groups) {
  print('${group.displayName} ${group.memberCount}');
}
final nextPageToken = response.nextPageToken;
