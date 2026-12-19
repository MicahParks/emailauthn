final updated = await client.users.updateUser(
  UpdateUserRequest(
    user: User(
      name: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb',
      customClaims: Struct(
        fields: {'role': Value(stringValue: 'owner')}.entries,
      ),
      blocked: true,
    ),
    updateMask: FieldMask(paths: ['custom_claims', 'blocked']),
  ),
);
print(updated.user.blocked);
