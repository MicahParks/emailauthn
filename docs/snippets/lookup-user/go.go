request := emailauthnv1.LookupUserRequest_builder{
	Email: proto.String("ada@example.com"),
}.Build()
response, err := client.Users.LookupUser(ctx, request)
if err != nil {
	return err
}
user := response.GetUser()
