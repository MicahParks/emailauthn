userClient := emailauthn.NewClient(accessToken, os.Getenv("EMAILAUTHN_BASE_URL"))
request := emailauthnv1.ChangePasswordRequest_builder{
	User:                proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"),
	CurrentPassword:     proto.String("correct horse battery staple"),
	NewPassword:         proto.String("tr0ubador and three more words"),
	RevokeOtherSessions: proto.Bool(true),
}.Build()
if _, err := userClient.Passwords.ChangePassword(ctx, request); err != nil {
	return err
}
