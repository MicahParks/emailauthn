request := emailauthnv1.SetUserPasswordRequest_builder{
	User:           proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"),
	Password:       proto.String("correct horse battery staple"),
	RevokeSessions: proto.Bool(true),
}.Build()
if _, err := client.Passwords.SetUserPassword(ctx, request); err != nil {
	return err
}
