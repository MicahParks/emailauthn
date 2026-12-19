request := emailauthnv1.AuthenticateSessionRequest_builder{
	AccessToken: proto.String("eyJhbGciOiJSUzI1NiIsImtpZCI6IjAxYTFiZTA0LTU4OTEtNzE5Ny05OWQ5LTE0MDgyMDdlZDI5YyIsInR5cCI6ImF0K2p3dCJ9..."),
}.Build()
authenticated, err := client.Sessions.AuthenticateSession(ctx, request)
if err != nil {
	return err
}
user, session := authenticated.GetUser(), authenticated.GetSession()
