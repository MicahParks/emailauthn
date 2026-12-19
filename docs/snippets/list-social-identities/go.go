request := emailauthnv1.ListSocialIdentitiesRequest_builder{
	Parent: proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"),
}.Build()
response, err := client.SocialIdentities.ListSocialIdentities(ctx, request)
if err != nil {
	return err
}
socialIdentities := response.GetSocialIdentities()
