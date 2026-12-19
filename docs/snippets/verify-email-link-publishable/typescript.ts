const { result, approval } = await client.flows.verifyEmailLink({
  linkToken: new URLSearchParams(location.search).get("token") ?? "",
  flowToken,
});
const { user, accessToken, refreshToken } = result ?? {};
