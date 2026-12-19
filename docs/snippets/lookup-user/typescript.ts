const { user } = await client.users.lookupUser({
  key: { case: "email", value: "ada@example.com" },
});
console.log(user?.name);
