const { groups, nextPageToken } = await client.groups.listGroups({
  pageSize: 50,
});
for (const group of groups) {
  console.log(group.displayName, group.memberCount);
}
