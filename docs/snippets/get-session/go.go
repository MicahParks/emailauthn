request := emailauthnv1.GetSessionRequest_builder{
	Name: proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e/sessions/01a1be04-8116-7166-bfd2-b8a8f80b6405"),
}.Build()
response, err := client.Sessions.GetSession(ctx, request)
if err != nil {
	return err
}
session := response.GetSession()
