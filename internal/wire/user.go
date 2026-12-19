package wire

import (
	"uuid"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/resource"
)

type CredentialSummary struct {
	sqlc.ListUserCredentialsRow
	MFAEnrolled bool
}

func User(u sqlc.EndUser) *emailauthnv1.User {
	externalID := ""
	if u.ExternalID != nil {
		externalID = *u.ExternalID
	}
	return emailauthnv1.User_builder{
		Name:            proto.String(resource.Format(resource.User, u.ProjectID, u.ID)),
		Email:           proto.String(u.Email),
		EmailVerifyTime: Time(u.EmailVerifiedAt),
		ExternalId:      proto.String(externalID),
		Metadata:        Struct(u.Metadata),
		CustomClaims:    Struct(u.CustomClaims),
		Blocked:         proto.Bool(u.BlockedAt != nil),
		CreateTime:      timestamppb.New(u.CreatedAt),
		UpdateTime:      timestamppb.New(u.UpdatedAt),
		LastSignInTime:  Time(u.LastSignInAt),
		DisplayName:     proto.String(u.DisplayName),
	}.Build()
}

func UserCredentials(c CredentialSummary) *emailauthnv1.UserCredentials {
	return emailauthnv1.UserCredentials_builder{
		PasswordSet:            proto.Bool(c.PasswordSet),
		PasswordChangeRequired: proto.Bool(c.PasswordChangeRequired),
		TotpEnrolled:           proto.Bool(c.TotpEnrolled),
		PasskeyCount:           proto.Int32(c.PasskeyCount),
		RecoveryCodesRemaining: proto.Int32(c.RecoveryCodesRemaining),
		SocialProviders:        c.SocialProviders,
		MfaEnrolled:            proto.Bool(c.MFAEnrolled),
	}.Build()
}

func UserWithCredentials(u sqlc.EndUser, c CredentialSummary) *emailauthnv1.User {
	out := User(u)
	out.SetCredentials(UserCredentials(c))
	return out
}

func FullUser(u sqlc.EndUser, emails []sqlc.UserEmail, groups []uuid.UUID, c CredentialSummary) *emailauthnv1.User {
	out := UserWithCredentials(u, c)
	wired := make([]*emailauthnv1.UserEmail, len(emails))
	for i, e := range emails {
		wired[i] = UserEmail(e)
	}
	out.SetEmails(wired)
	out.SetGroups(GroupNames(u.ProjectID, groups))
	return out
}

func UserEmail(e sqlc.UserEmail) *emailauthnv1.UserEmail {
	return emailauthnv1.UserEmail_builder{
		Name:       proto.String(resource.Format(resource.UserEmail, e.ProjectID, e.UserID, e.ID)),
		Address:    proto.String(e.Address),
		VerifyTime: Time(e.VerifiedAt),
		Primary:    proto.Bool(e.IsPrimary),
		CreateTime: timestamppb.New(e.CreatedAt),
		Source:     EnumOf[emailauthnv1.UserEmailSource](e.Source).Enum(),
	}.Build()
}
