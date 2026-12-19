const { user } = await client.users.createUser({
  user: {
    externalId: "usr_1042",
    metadata: { plan: "pro" },
    customClaims: { role: "admin" },
  },
  email: "linus@example.com",
  emailVerified: true,
});
console.log(user?.name);
