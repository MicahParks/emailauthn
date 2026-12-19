request := emailauthnv1.RevokeSessionRequest_builder{
	RefreshToken: proto.String("ea_rt_AaG-BIEWcWa_0rio-AAAAAEq9v..."),
}.Build()
revoked, err := client.Sessions.RevokeSession(ctx, request)
if err != nil {
	return err
}
revokeTime := revoked.GetSession().GetRevokeTime().AsTime()
