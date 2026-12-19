final response = await client.users.lookupUser(
  LookupUserRequest(email: 'ada@example.com'),
);
print(response.user.name);
