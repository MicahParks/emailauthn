package dashboard

import (
	"context"

	dashboardv1 "github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1/dashboardv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/project"
	"github.com/MicahParks/emailauthn/internal/securitylog"
)

type ProjectServer struct {
	*Deps
}

var _ dashboardv1connect.ProjectServiceHandler = (*ProjectServer)(nil)

func (s *ProjectServer) CreateProject(ctx context.Context, req *dashboardv1.CreateProjectRequest) (*dashboardv1.CreateProjectResponse, error) {
	principal := principalFrom(ctx)
	if !principal.Account.InstanceAdmin {
		return nil, apierr.PermissionDenied("only an instance admin creates projects")
	}
	name, err := requiredDisplayName(req.GetProject().GetDisplayName(), "project.display_name")
	if err != nil {
		return nil, err
	}
	scope := Scope{Principal: principal, Role: Owner}
	err = s.DB.Tx(ctx, func(q *sqlc.Queries) error {
		var err error
		scope.Project, err = project.Provision(ctx, q, s.Identities, name, false)
		if err != nil {
			return err
		}
		return s.record(ctx, q, scope, securitylog.Event{Type: emailauthnv1.EventType_EVENT_TYPE_PROJECT_CREATED, Target: scope.target()})
	})
	if err != nil {
		return nil, err
	}
	created, err := s.wireProject(ctx, scope.Project, scope.Role)
	if err != nil {
		return nil, err
	}
	return dashboardv1.CreateProjectResponse_builder{Project: created}.Build(), nil
}
