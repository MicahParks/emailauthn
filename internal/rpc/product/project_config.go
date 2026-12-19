package product

import (
	"context"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/v1/emailauthnv1connect"
	"github.com/MicahParks/emailauthn/internal/identity"
)

type ProjectConfigServer struct {
	Identities *identity.Service
}

var _ emailauthnv1connect.ProjectConfigServiceHandler = (*ProjectConfigServer)(nil)

func (s *ProjectConfigServer) GetProjectConfig(ctx context.Context, _ *emailauthnv1.GetProjectConfigRequest) (*emailauthnv1.GetProjectConfigResponse, error) {
	config, err := s.Identities.ProjectConfig(ctx, callerFrom(ctx).Project)
	if err != nil {
		return nil, err
	}
	return emailauthnv1.GetProjectConfigResponse_builder{ProjectConfig: config}.Build(), nil
}
