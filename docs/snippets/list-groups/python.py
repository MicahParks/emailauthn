from emailauthn.v1.group_service_pb import ListGroupsRequest

response = client.groups.list_groups(ListGroupsRequest(page_size=50))
for group in response.groups:
    print(group.display_name, group.member_count)
