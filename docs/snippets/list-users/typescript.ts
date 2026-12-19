const { users, nextPageToken } = await client.users.listUsers({
  pageSize: 50,
  emailContains: "@example.com",
});
console.log(users.map((user) => user.email));
