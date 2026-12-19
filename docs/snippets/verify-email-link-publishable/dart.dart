final verified = await client.flows.verifyEmailLink(
  VerifyEmailLinkRequest(
    linkToken: linkToken,
    flowToken: flowToken,
  ),
);
final accessToken = verified.result.accessToken;
final refreshToken = verified.result.refreshToken;
