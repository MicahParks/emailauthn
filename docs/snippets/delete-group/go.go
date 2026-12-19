request := emailauthnv1.DeleteGroupRequest_builder{
	Name: proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/groups/01a1be06-3c1d-7b2e-8f4a-5d6e7f8a9b0c"),
}.Build()
if _, err := client.Groups.DeleteGroup(ctx, request); err != nil {
	return err
}
