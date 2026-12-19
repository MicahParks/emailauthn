final verified = await client.flows.verifyEmailLink(
  VerifyEmailLinkRequest(
    linkToken: 'ea_lt_KCiyHX-vi0jbIy2O9-xFJqojCugZl7IcQlcJFwkRxd4',
    flow: 'projects/01a1be04-5890-7fe1-9d57-c81c4dada859/flows/01a1be04-80c9-7dec-8bb4-f525f36710f9',
    endUserIpAddress: '203.0.113.7',
    endUserAgent: 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)',
  ),
);
final accessToken = verified.result.accessToken;
final refreshToken = verified.result.refreshToken;
