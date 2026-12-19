package dashboard

import (
	"context"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"

	dashboardv1 "github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1/dashboardv1connect"
	"github.com/MicahParks/emailauthn/internal/wire"
)

type InstanceServer struct {
	*Deps
}

var _ dashboardv1connect.InstanceServiceHandler = (*InstanceServer)(nil)

func (s *InstanceServer) GetInstance(ctx context.Context, _ *dashboardv1.GetInstanceRequest) (*dashboardv1.GetInstanceResponse, error) {
	system, err := s.System(ctx)
	if err != nil {
		return nil, err
	}
	config, err := s.signInConfig(ctx, system)
	if err != nil {
		return nil, err
	}
	instance := dashboardv1.Instance_builder{
		Version: proto.String(s.Version),
		ApiUri:  proto.String(s.Config.APIURL()),
		License: wire.LicenseStatus(s.Licenses.Status()),
		Locales: s.Renderer.Locales(),
		Mcp:     dashboardv1.McpStatus_builder{Enabled: proto.Bool(s.OAuth.Enabled)}.Build(),

		SignInConfig:           config,
		SecurityEventRetention: durationpb.New(time.Duration(s.Config.SecurityEvents.RetentionDays) * 24 * time.Hour),
	}
	if principal, ok := PrincipalFrom(ctx); ok && principal.Account.InstanceAdmin && len(s.Config.BootstrapToken) > 0 {
		instance.BootstrapTokenSet = proto.Bool(true)
	}
	if s.Config.Local {
		instance.LocalMode = dashboardv1.LocalMode_builder{AdminEmail: proto.String(s.Config.Admins[0])}.Build()
	}
	return dashboardv1.GetInstanceResponse_builder{Instance: instance.Build()}.Build(), nil
}
