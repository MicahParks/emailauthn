final authenticated = await client.sessions.authenticateSession(
  AuthenticateSessionRequest(
    accessToken: 'eyJhbGciOiJSUzI1NiIsImtpZCI6IjAxYTFiZTA0LTU4OTEtNzE5Ny05OWQ5LTE0MDgyMDdlZDI5YyIsInR5cCI6ImF0K2p3dCJ9...',
  ),
);
print(authenticated.user.name);
print(authenticated.session.name);
