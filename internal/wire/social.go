package wire

import (
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	dashboardv1 "github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/upstream"
)

func PendingSocialProvider(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	o, err := upstream.ParseOutcome(raw)
	if err != nil {
		return ""
	}
	return o.Provider
}

func SocialIdentity(i sqlc.SocialIdentity, provider, kind string) *emailauthnv1.SocialIdentity {
	b := emailauthnv1.SocialIdentity_builder{
		Name:       proto.String(resource.Format(resource.SocialIdentity, i.ProjectID, i.UserID, i.ID)),
		Provider:   proto.String(provider),
		Kind:       EnumOf[emailauthnv1.SocialProviderKind](kind).Enum(),
		Subject:    proto.String(i.Subject),
		Email:      proto.String(i.Email),
		CreateTime: timestamppb.New(i.CreatedAt),
	}
	if i.LastUsedAt != nil {
		b.LastUseTime = timestamppb.New(*i.LastUsedAt)
	}
	return b.Build()
}

func SocialProvider(p sqlc.SocialProvider, settings upstream.Settings, callbackURI, clientSecret string) *adminv1.SocialProvider {
	b := adminv1.SocialProvider_builder{
		Name:             proto.String(resource.Format(resource.SocialProvider, p.ProjectID, p.Slug)),
		Id:               proto.String(p.Slug),
		Kind:             EnumOf[emailauthnv1.SocialProviderKind](p.Kind).Enum(),
		DisplayName:      proto.String(p.DisplayName),
		Enabled:          proto.Bool(p.Enabled),
		AllowSignUp:      proto.Bool(p.AllowSignUp),
		ClientId:         proto.String(p.ClientID),
		ClientSecretSet:  proto.Bool(len(p.SecretSealed) > 0),
		CallbackUri:      proto.String(callbackURI),
		CreateTime:       timestamppb.New(p.CreatedAt),
		UpdateTime:       timestamppb.New(p.UpdatedAt),
		ClientSecretHint: secretHint(clientSecret),
		Etag:             proto.String(Etag(p.UpdatedAt)),
	}
	switch upstream.Kind(p.Kind) {
	case upstream.KindApple:
		b.Apple = adminv1.AppleSettings_builder{TeamId: proto.String(settings.TeamID), KeyId: proto.String(settings.KeyID)}.Build()
	case upstream.KindMicrosoft:
		b.Microsoft = adminv1.MicrosoftSettings_builder{Tenant: proto.String(settings.Tenant)}.Build()
	case upstream.KindGitLab:
		b.Gitlab = adminv1.GitlabSettings_builder{BaseUri: proto.String(settings.BaseURI)}.Build()
	case upstream.KindOIDC:
		b.Oidc = adminv1.OidcSettings_builder{
			Issuer:               proto.String(settings.Issuer),
			Scopes:               settings.Scopes,
			TrustUnverifiedEmail: proto.Bool(settings.TrustUnverifiedEmail),
		}.Build()
	}
	return b.Build()
}

func SocialSettings(p *adminv1.SocialProvider) upstream.Settings {
	var s upstream.Settings
	switch {
	case p.HasApple():
		s.TeamID, s.KeyID = p.GetApple().GetTeamId(), p.GetApple().GetKeyId()
	case p.HasMicrosoft():
		s.Tenant = p.GetMicrosoft().GetTenant()
	case p.HasGitlab():
		s.BaseURI = p.GetGitlab().GetBaseUri()
	case p.HasOidc():
		s.Issuer, s.Scopes, s.TrustUnverifiedEmail = p.GetOidc().GetIssuer(), p.GetOidc().GetScopes(), p.GetOidc().GetTrustUnverifiedEmail()
	}
	return s
}

func SocialProviderTest(name string, f sqlc.Flow) *dashboardv1.SocialProviderTest {
	b := dashboardv1.SocialProviderTest_builder{Name: proto.String(name)}
	if f.CompletedAt == nil || len(f.UpstreamIdentity) == 0 {
		return b.Build()
	}
	o, err := upstream.ParseOutcome(f.UpstreamIdentity)
	if err != nil {
		return b.Build()
	}
	b.CompleteTime = timestamppb.New(*f.CompletedAt)
	b.Subject = proto.String(o.Subject)
	b.Email = proto.String(o.Email)
	b.EmailVerified = proto.Bool(o.EmailVerified)
	if o.Error != "" {
		providerError := o.Error
		if o.ErrorDescription != "" {
			providerError += ": " + o.ErrorDescription
		}
		b.ProviderError = proto.String(providerError)
	}
	if claims, err := structpb.NewStruct(o.Claims); err == nil && len(o.Claims) > 0 {
		b.Claims = claims
	}
	return b.Build()
}
