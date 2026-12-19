request := emailauthnv1.RefreshSessionRequest_builder{
	RefreshToken:     proto.String("ea_rt_AaG-BIEWcWa_0rio-AAAAAAx3k..."),
	EndUserIpAddress: proto.String("203.0.113.7"),
	EndUserAgent:     proto.String("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)"),
}.Build()
refreshed, err := client.Sessions.RefreshSession(ctx, request)
if err != nil {
	return err
}
accessToken, refreshToken := refreshed.GetAccessToken(), refreshed.GetRefreshToken()
