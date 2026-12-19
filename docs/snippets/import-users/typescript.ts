import { PasswordHashAlgorithm } from "emailauthn";

const { results } = await client.users.importUsers({
  users: [
    {
      emails: [
        {
          address: "grace@example.com",
          verified: true,
          primary: true,
        },
      ],
      externalId: "auth0|64f1c2a9e1b2",
      displayName: "Grace Hopper",
      passwordHash: {
        algorithm: PasswordHashAlgorithm.BCRYPT,
        encoded: "$2b$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy",
      },
    },
  ],
});
for (const result of results) {
  console.log(result.skipped, result.message);
}
