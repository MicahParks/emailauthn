import (
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"google.golang.org/protobuf/types/known/structpb"
)

request := emailauthnv1.UpdateUserRequest_builder{
	User: emailauthnv1.User_builder{
		Name: proto.String("projects/01a1be04-5890-7fe1-9d57-c81c4dada859/users/01a1be05-2298-765a-a7ce-4262890a73bb"),
		CustomClaims: &structpb.Struct{Fields: map[string]*structpb.Value{
			"role": structpb.NewStringValue("owner"),
		}},
		Blocked: proto.Bool(true),
	}.Build(),
	UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"custom_claims", "blocked"}},
}.Build()
updated, err := client.Users.UpdateUser(ctx, request)
if err != nil {
	return err
}
user := updated.GetUser()
