final revoked = await client.sessions.revokeSession(
  RevokeSessionRequest(refreshToken: 'ea_rt_AaG-BIEWcWa_0rio-AAAAAEq9v...'),
);
print(revoked.session.revokeTime.toDateTime());
