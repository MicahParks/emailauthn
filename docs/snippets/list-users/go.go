request := emailauthnv1.ListUsersRequest_builder{
	PageSize:      proto.Int32(50),
	EmailContains: proto.String("@example.com"),
}.Build()
page, err := client.Users.ListUsers(ctx, request)
if err != nil {
	return err
}
users, nextPageToken := page.GetUsers(), page.GetNextPageToken()
