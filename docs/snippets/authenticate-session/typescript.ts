const { session, user } = await client.sessions.authenticateSession({
  accessToken:
    "eyJhbGciOiJSUzI1NiIsImtpZCI6IjAxYTFiZTA0LTU4OTEtNzE5Ny05OWQ5LTE0MDgyMDdlZDI5YyIsInR5cCI6ImF0K2p3dCJ9...",
});
console.log(user?.email, session?.name);
