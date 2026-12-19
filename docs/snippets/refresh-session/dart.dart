final refreshed = await client.sessions.refreshSession(
  RefreshSessionRequest(
    refreshToken: 'ea_rt_AaG-BIEWcWa_0rio-AAAAAAx3k...',
    endUserIpAddress: '203.0.113.7',
    endUserAgent: 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)',
  ),
);
final accessToken = refreshed.accessToken;
final refreshToken = refreshed.refreshToken;
