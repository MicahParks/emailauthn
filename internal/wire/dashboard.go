package wire

import (
	"strings"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	dashboardv1 "github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/emailtmpl"
	"github.com/MicahParks/emailauthn/internal/resource"
)

func Account(a sqlc.Account, email string) *dashboardv1.Account {
	return dashboardv1.Account_builder{
		Name:          proto.String(resource.Format(resource.Account, a.ID)),
		Email:         proto.String(email),
		DisplayName:   proto.String(a.DisplayName),
		CreateTime:    timestamppb.New(a.CreatedAt),
		InstanceAdmin: proto.Bool(a.InstanceAdmin),
	}.Build()
}

func Invitation(i sqlc.Invitation, projectDisplayName, inviterEmail string) *dashboardv1.Invitation {
	return dashboardv1.Invitation_builder{
		Name:               proto.String(resource.Format(resource.Invitation, i.ProjectID, i.ID)),
		Email:              proto.String(i.Email),
		Role:               EnumOf[dashboardv1.MemberRole](i.Role).Enum(),
		ProjectDisplayName: proto.String(projectDisplayName),
		InviterEmail:       proto.String(inviterEmail),
		CreateTime:         timestamppb.New(i.CreatedAt),
		ExpireTime:         timestamppb.New(i.ExpiresAt),
	}.Build()
}

func Project(p sqlc.Project, issuer string, role dashboardv1.MemberRole, capturesEmail bool) *dashboardv1.Project {
	return dashboardv1.Project_builder{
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
	}.Build()
}

func SecurityNoticeCopy(kind, locale string, c emailtmpl.Copy) *dashboardv1.SecurityNoticeCopy {
	return dashboardv1.SecurityNoticeCopy_builder{
		Kind:    EnumOf[dashboardv1.SecurityNoticeKind](kind).Enum(),
		Locale:  proto.String(locale),
		Subject: proto.String(c.Subject),
		Heading: proto.String(c.Heading),
		Body:    proto.String(c.Body),
	}.Build()
}

func connectionScopes(scope string) []dashboardv1.ConnectionScope {
	fields := strings.Fields(scope)
	scopes := make([]dashboardv1.ConnectionScope, len(fields))
	for i, field := range fields {
		scopes[i] = EnumOf[dashboardv1.ConnectionScope](field)
	}
	return scopes
}

func Connection(c sqlc.OauthConnection) *dashboardv1.Connection {
	out := dashboardv1.Connection_builder{
		Name:       proto.String(resource.Format(resource.Connection, c.ID)),
		ClientId:   proto.String(c.ClientID),
		ClientName: proto.String(c.ClientName),
		Scopes:     connectionScopes(c.Scope),
		CreateTime: timestamppb.New(c.CreatedAt),
		ExpireTime: timestamppb.New(c.ExpiresAt),
	}.Build()
	if c.LastUsedAt != nil {
		out.SetLastUseTime(timestamppb.New(*c.LastUsedAt))
	}
	return out
}

func Authorization(a sqlc.OauthAuthorization) *dashboardv1.Authorization {
	return dashboardv1.Authorization_builder{
		Name:        proto.String(resource.Format(resource.Authorization, a.ID)),
		ClientId:    proto.String(a.ClientID),
		ClientName:  proto.String(a.ClientName),
		RedirectUri: proto.String(a.RedirectUri),
		Scopes:      connectionScopes(a.Scope),
		ExpireTime:  timestamppb.New(a.ExpiresAt),
	}.Build()
}
