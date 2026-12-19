import "google.golang.org/protobuf/types/known/structpb"

request := emailauthnv1.CreateUserRequest_builder{
	User: emailauthnv1.User_builder{
		ExternalId: proto.String("usr_1042"),
		Metadata: &structpb.Struct{Fields: map[string]*structpb.Value{
			"plan": structpb.NewStringValue("pro"),
		}},
		CustomClaims: &structpb.Struct{Fields: map[string]*structpb.Value{
			"role": structpb.NewStringValue("admin"),
		}},
	}.Build(),
	Email:         proto.String("linus@example.com"),
	EmailVerified: proto.Bool(true),
}.Build()
created, err := client.Users.CreateUser(ctx, request)
if err != nil {
	return err
}
user := created.GetUser()
