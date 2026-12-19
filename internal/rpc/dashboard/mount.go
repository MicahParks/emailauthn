package dashboard

import (
	"connectrpc.com/connect/v2"

	"github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1/dashboardv1connect"
)

func (d *Deps) Register(server *connect.Server) {
	dashboardv1connect.RegisterInstanceServiceHandler(server, &InstanceServer{d})
	dashboardv1connect.RegisterAccountServiceHandler(server, &AccountServer{d})
	dashboardv1connect.RegisterSignInServiceHandler(server, NewSignInServer(d))
	dashboardv1connect.RegisterInvitationServiceHandler(server, &InvitationServer{d})
	dashboardv1connect.RegisterPreviewServiceHandler(server, &PreviewServer{d})
	dashboardv1connect.RegisterPersonalAccessTokenServiceHandler(server, &PersonalAccessTokenServer{d})
	dashboardv1connect.RegisterSocialProviderTestServiceHandler(server, &SocialProviderTestServer{Deps: d, Upstream: d.Upstream})
	dashboardv1connect.RegisterProjectServiceHandler(server, &ProjectServer{d})
	dashboardv1connect.RegisterEmailMessageServiceHandler(server, &EmailMessageServer{d})
	dashboardv1connect.RegisterAnalyticsServiceHandler(server, &AnalyticsServer{d})
	dashboardv1connect.RegisterConnectionServiceHandler(server, &ConnectionServer{d})
}
