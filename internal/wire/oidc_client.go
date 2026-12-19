package wire

import (
	"slices"
	"uuid"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/resource"
)

func OidcClient(c sqlc.OidcClient, allowedGroups []uuid.UUID, secrets []sqlc.OidcClientSecret, logoURI string, logoSHA256 []byte) *adminv1.OidcClient {
	wired := make([]*adminv1.OidcClientSecret, len(secrets))
	for i, s := range secrets {
		wired[i] = OidcClientSecret(c.ProjectID, s, "")
	}
	return adminv1.OidcClient_builder{
		Name:                   proto.String(resource.Format(resource.OidcClient, c.ProjectID, c.ID)),
		DisplayName:            proto.String(c.DisplayName),
		Kind:                   EnumOf[adminv1.OidcClientKind](c.Kind).Enum(),
		ClientId:               proto.String(c.ID.String()),
		RedirectUris:           slices.Clone(c.RedirectUris),
		PostLogoutRedirectUris: slices.Clone(c.PostLogoutRedirectUris),
		AllowedGroups:          GroupNames(c.ProjectID, allowedGroups),
		AlwaysReauthenticate:   proto.Bool(c.AlwaysReauthenticate),
		IntrospectionAllowed:   proto.Bool(c.IntrospectionAllowed),
		LogoUri:                proto.String(logoURI),
		Secrets:                wired,
		CreateTime:             timestamppb.New(c.CreatedAt),
		UpdateTime:             timestamppb.New(c.UpdatedAt),
		LogoSha256:             proto.String(LogoSHA256(logoSHA256)),
		Etag:                   proto.String(Etag(c.UpdatedAt)),
	}.Build()
}

func OidcClientSecret(projectID uuid.UUID, s sqlc.OidcClientSecret, plaintext string) *adminv1.OidcClientSecret {
	b := adminv1.OidcClientSecret_builder{
		Name:       proto.String(resource.Format(resource.OidcClientSecret, projectID, s.OidcClientID, s.ID)),
		Hint:       proto.String(s.Hint),
		CreateTime: timestamppb.New(s.CreatedAt),
	}
	if plaintext != "" {
		b.Secret = proto.String(plaintext)
	}
	if s.LastUsedAt != nil {
		b.LastUseTime = timestamppb.New(*s.LastUsedAt)
	}
	return b.Build()
}
