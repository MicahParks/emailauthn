package wire

import (
	"strconv"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/resource"
)

func Etag(updated time.Time) string {
	return `"` + strconv.FormatInt(updated.UnixMicro(), 36) + `"`
}

var AbsentEtag = Etag(time.Time{})

func AdminProject(p sqlc.Project, issuer string, role adminv1.MemberRole, capturesEmail bool) *adminv1.Project {
	return adminv1.Project_builder{
		Name:                proto.String(resource.Format(resource.Project, p.ID)),
		DisplayName:         proto.String(p.DisplayName),
		CreateTime:          timestamppb.New(p.CreatedAt),
		UpdateTime:          timestamppb.New(p.UpdatedAt),
		RedirectUris:        p.RedirectUris,
		AllowedOrigins:      p.AllowedOrigins,
		ChallengeLifetime:   durationpb.New(p.ChallengeLifetime),
		CodeLength:          proto.Int32(p.CodeLength),
		MaxAttempts:         proto.Int32(p.MaxAttempts),
		AccessTokenLifetime: durationpb.New(p.AccessTokenLifetime),
		SessionLifetime:     durationpb.New(p.SessionLifetime),
		SessionIdleLifetime: durationpb.New(p.SessionIdleLifetime),
		Issuer:              proto.String(issuer),
		JwksUri:             proto.String(issuer + "/.well-known/jwks.json"),
		Role:                role.Enum(),
		CapturesEmail:       proto.Bool(capturesEmail),
		Etag:                proto.String(Etag(p.UpdatedAt)),
	}.Build()
}

func AdminMember(m sqlc.ProjectMember, email, displayName string) *adminv1.Member {
	return adminv1.Member_builder{
		Name:        proto.String(resource.Format(resource.Member, m.ProjectID, m.AccountID)),
		Email:       proto.String(email),
		DisplayName: proto.String(displayName),
		Role:        EnumOf[adminv1.MemberRole](m.Role).Enum(),
		CreateTime:  timestamppb.New(m.CreatedAt),
		UpdateTime:  timestamppb.New(m.UpdatedAt),
		Etag:        proto.String(Etag(m.UpdatedAt)),
	}.Build()
}

func AdminInvitation(i sqlc.Invitation, projectDisplayName, inviterEmail string) *adminv1.Invitation {
	return adminv1.Invitation_builder{
		Name:               proto.String(resource.Format(resource.Invitation, i.ProjectID, i.ID)),
		Email:              proto.String(i.Email),
		Role:               EnumOf[adminv1.MemberRole](i.Role).Enum(),
		ProjectDisplayName: proto.String(projectDisplayName),
		InviterEmail:       proto.String(inviterEmail),
		CreateTime:         timestamppb.New(i.CreatedAt),
		ExpireTime:         timestamppb.New(i.ExpiresAt),
	}.Build()
}

func AdminAccount(a sqlc.Account, email string, lastSignIn *time.Time, mfaEnrolled bool) *adminv1.Account {
	return adminv1.Account_builder{
		Name:           proto.String(resource.Format(resource.Account, a.ID)),
		Email:          proto.String(email),
		DisplayName:    proto.String(a.DisplayName),
		InstanceAdmin:  proto.Bool(a.InstanceAdmin),
		MfaEnrolled:    proto.Bool(mfaEnrolled),
		CreateTime:     timestamppb.New(a.CreatedAt),
		LastSignInTime: Time(lastSignIn),
	}.Build()
}
