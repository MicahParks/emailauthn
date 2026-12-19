package admin

import (
	"connectrpc.com/connect/v2"

	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
)

func (s *Servers) Register(server *connect.Server) {
	adminv1connect.RegisterProjectServiceHandler(server, s.Projects)
	adminv1connect.RegisterMemberServiceHandler(server, s.Members)
	adminv1connect.RegisterAccountServiceHandler(server, s.Accounts)
	adminv1connect.RegisterPersonalAccessTokenServiceHandler(server, s.PersonalAccessTokens)
	adminv1connect.RegisterApiKeyServiceHandler(server, s.ApiKeys)
	adminv1connect.RegisterEmailProviderServiceHandler(server, s.EmailProviders)
	adminv1connect.RegisterDomainCheckServiceHandler(server, s.DomainChecks)
	adminv1connect.RegisterEmailMessageServiceHandler(server, s.EmailMessages)
	adminv1connect.RegisterBrandingServiceHandler(server, s.Branding)
	adminv1connect.RegisterSignInPolicyServiceHandler(server, s.SignInPolicies)
	adminv1connect.RegisterAbuseRulesServiceHandler(server, s.AbuseRules)
	adminv1connect.RegisterSocialProviderServiceHandler(server, s.SocialProviders)
	adminv1connect.RegisterOidcClientServiceHandler(server, s.OidcClients)
	adminv1connect.RegisterWebhookServiceHandler(server, s.Webhooks)
	adminv1connect.RegisterSigningKeyServiceHandler(server, s.SigningKeys)
	adminv1connect.RegisterProjectUserServiceHandler(server, s.ProjectUsers)
	adminv1connect.RegisterProjectGroupServiceHandler(server, s.ProjectGroups)
	adminv1connect.RegisterSecurityEventServiceHandler(server, s.SecurityEvents)
}
