const { user } = await client.users.updateUser({
  user: {
    name: "projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb",
    customClaims: { role: "owner" },
    blocked: true,
  },
  // Mask paths are the proto field names: custom_claims, not customClaims.
  updateMask: { paths: ["custom_claims", "blocked"] },
});
console.log(user?.blocked);
