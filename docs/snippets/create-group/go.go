request := emailauthnv1.CreateGroupRequest_builder{
	Group: emailauthnv1.Group_builder{
		DisplayName:     proto.String("Staff"),
		Description:     proto.String("Everyone at Example."),
		AutoJoin:        emailauthnv1.GroupAutoJoin_GROUP_AUTO_JOIN_DOMAINS.Enum(),
		AutoJoinDomains: []string{"example.com"},
	}.Build(),
}.Build()
created, err := client.Groups.CreateGroup(ctx, request)
if err != nil {
	return err
}
group := created.GetGroup()
