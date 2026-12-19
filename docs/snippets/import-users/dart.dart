final imported = await client.users.importUsers(
  ImportUsersRequest(
    users: [
      ImportedUser(
        emails: [
          ImportedEmail(
            address: 'grace@example.com',
            verified: true,
            primary: true,
          ),
        ],
        externalId: 'auth0|64f1c2a9e1b2',
        displayName: 'Grace Hopper',
        passwordHash: PasswordHash(
          algorithm: PasswordHashAlgorithm.PASSWORD_HASH_ALGORITHM_BCRYPT,
          encoded:
              r'$2b$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy',
        ),
      ),
    ],
  ),
);
for (final result in imported.results) {
  print('${result.skipped} ${result.message}');
}
