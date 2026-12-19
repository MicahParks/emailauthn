final response = await client.users.listUsers(
  ListUsersRequest(pageSize: 50, emailContains: '@example.com'),
);
for (final user in response.users) {
  print(user.email);
}
