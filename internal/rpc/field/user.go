package field

import (
	"context"
	"uuid"

	"google.golang.org/protobuf/types/known/fieldmaskpb"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/identity"
)

var newUserPaths = []string{"display_name", "external_id", "metadata", "custom_claims", "blocked"}

func NewUser(user *emailauthnv1.User) (identity.UserFields, error) {
	return identity.FieldsFromUser(user, &fieldmaskpb.FieldMask{Paths: newUserPaths})
}

func CreateUser(ctx context.Context, ids *identity.Service, c identity.Caller, in *emailauthnv1.CreateUserRequest, f identity.UserFields, groups []uuid.UUID) (sqlc.EndUser, error) {
	if in.GetSendInvitation() {
		return ids.InviteUser(ctx, c, f, in.GetEmail(), in.GetEmailVerified(), in.GetInvitationUri(), groups...)
	}
	return ids.CreateUser(ctx, c, f, in.GetEmail(), in.GetEmailVerified(), groups...)
}
