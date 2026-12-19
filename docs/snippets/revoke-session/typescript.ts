const { session } = await client.sessions.revokeSession({
  target: {
    case: "refreshToken",
    value: "ea_rt_AaG-BIEWcWa_0rio-AAAAAEq9v...",
  },
});
console.log(session?.name);
