request := emailauthnv1.ListGroupsRequest_builder{
	PageSize: proto.Int32(50),
}.Build()
page, err := client.Groups.ListGroups(ctx, request)
if err != nil {
	return err
}
groups, nextPageToken := page.GetGroups(), page.GetNextPageToken()
