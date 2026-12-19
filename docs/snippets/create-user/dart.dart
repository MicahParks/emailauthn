final created = await client.users.createUser(
  CreateUserRequest(
    user: User(
      externalId: 'usr_1042',
      metadata: Struct(fields: {'plan': Value(stringValue: 'pro')}.entries),
      customClaims: Struct(
        fields: {'role': Value(stringValue: 'admin')}.entries,
      ),
    ),
    email: 'linus@example.com',
    emailVerified: true,
  ),
);
print(created.user.name);
