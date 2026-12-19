request := emailauthnv1.BeginPasskeyRegistrationRequest_builder{
	Parent: proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be04-8115-74e4-ba7b-cc8079db2e6e"),
}.Build()
begun, err := client.Passkeys.BeginPasskeyRegistration(ctx, request)
if err != nil {
	return err
}
registration, creationOptions := begun.GetRegistration(), begun.GetCreationOptions()
