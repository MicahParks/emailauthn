package product

import (
	"connectrpc.com/connect/v2"

	"github.com/MicahParks/emailauthn/gen/emailauthn/v1/emailauthnv1connect"
	"github.com/MicahParks/emailauthn/internal/credential/webauthn"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/identity/flow"
)

func Register(server *connect.Server, identities *identity.Service) {
	engine := flow.New(identities, flow.Hooks{})
	emailauthnv1connect.RegisterFlowServiceHandler(server, &FlowServer{Identities: identities, Engine: engine})
	emailauthnv1connect.RegisterSessionServiceHandler(server, &SessionServer{Identities: identities})
	emailauthnv1connect.RegisterUserServiceHandler(server, &UserServer{Identities: identities})
	emailauthnv1connect.RegisterUserEmailServiceHandler(server, &UserEmailServer{Identities: identities})
	emailauthnv1connect.RegisterPasswordServiceHandler(server, &PasswordServer{Identities: identities})
	emailauthnv1connect.RegisterTotpServiceHandler(server, NewTotpServer(identities))
	emailauthnv1connect.RegisterPasskeyServiceHandler(server, &PasskeyServer{Passkeys: webauthn.New(identities)})
	emailauthnv1connect.RegisterSocialIdentityServiceHandler(server, &SocialIdentityServer{Identities: identities})
	emailauthnv1connect.RegisterGroupServiceHandler(server, &GroupServer{Identities: identities})
	emailauthnv1connect.RegisterProjectConfigServiceHandler(server, &ProjectConfigServer{Identities: identities})
}
