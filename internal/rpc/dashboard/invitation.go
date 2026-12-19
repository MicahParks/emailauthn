package dashboard

import (
	"context"
	"fmt"

	dashboardv1 "github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1/dashboardv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/securitylog"
	"github.com/MicahParks/emailauthn/internal/wire"
)

type InvitationServer struct {
	*Deps
}

var _ dashboardv1connect.InvitationServiceHandler = (*InvitationServer)(nil)

func (s *InvitationServer) AcceptInvitation(ctx context.Context, req *dashboardv1.AcceptInvitationRequest) (*dashboardv1.AcceptInvitationResponse, error) {
	invitation, project, err := s.invitationForInvitee(ctx, req.GetName())
	if err != nil {
		return nil, err
	}
	scope := Scope{Principal: principalFrom(ctx), Project: project, Role: wire.EnumOf[Role](invitation.Role)}
	err = s.DB.Tx(ctx, func(q *sqlc.Queries) error {
		if err := q.CreateProjectMember(ctx, sqlc.CreateProjectMemberParams{
			ProjectID: project.ID,
			AccountID: scope.Principal.Account.ID,
			Role:      invitation.Role,
		}); err != nil {
			if postgres.IsUniqueViolation(err) {
				return apierr.AlreadyExists("you are already a member of %s", project.DisplayName)
			}
			return fmt.Errorf("create member: %w", err)
		}
		_, err := q.DeleteInvitation(ctx, sqlc.DeleteInvitationParams{ProjectID: project.ID, ID: invitation.ID})
		if postgres.IsNotFound(err) {
			return apierr.NotFound("invitation %s does not exist", invitation.ID)
		}
		if err != nil {
			return fmt.Errorf("delete invitation: %w", err)
		}
		return s.record(ctx, q, scope, securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_INVITATION_ACCEPTED,
			Email:  invitation.Email,
			Target: invitationTarget(invitation),
			Detail: map[string]any{"role": invitation.Role},
		})
	})
	if err != nil {
		return nil, err
	}
	if scope.Principal.Account.InstanceAdmin {
		scope.Role = Owner
	}
	joined, err := s.wireProject(ctx, project, scope.Role)
	if err != nil {
		return nil, err
	}
	return dashboardv1.AcceptInvitationResponse_builder{Project: joined}.Build(), nil
}

func (s *Deps) invitations(ctx context.Context, params sqlc.ListInvitationsParams) ([]*dashboardv1.Invitation, error) {
	rows, err := s.DB.ListInvitations(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("list invitations: %w", err)
	}
	invitations := make([]*dashboardv1.Invitation, len(rows))
	for i, row := range rows {
		invitations[i] = wire.Invitation(row.Invitation, row.ProjectDisplayName, row.InviterEmail)
	}
	return invitations, nil
}

func (s *Deps) invitationForInvitee(ctx context.Context, name string) (sqlc.Invitation, sqlc.Project, error) {
	principal := principalFrom(ctx)
	ids, err := resource.Parse(resource.Invitation, name)
	if err != nil {
		return sqlc.Invitation{}, sqlc.Project{}, apierr.InvalidArgument("%v", err)
	}
	notFound := apierr.NotFound("invitation %s does not exist", ids[1].Text)
	invitation, err := s.DB.GetInvitation(ctx, sqlc.GetInvitationParams{ProjectID: ids[0].UUID, ID: ids[1].UUID})
	if postgres.IsNotFound(err) || (err == nil && (invitation.Email != principal.Email || !invitation.ExpiresAt.After(s.Identities.Now()))) {
		return sqlc.Invitation{}, sqlc.Project{}, notFound
	}
	if err != nil {
		return sqlc.Invitation{}, sqlc.Project{}, fmt.Errorf("load invitation: %w", err)
	}
	project, err := s.DB.GetProject(ctx, invitation.ProjectID)
	if err != nil {
		return sqlc.Invitation{}, sqlc.Project{}, fmt.Errorf("load project: %w", err)
	}
	return invitation, project, nil
}

func invitationTarget(i sqlc.Invitation) securitylog.Target {
	return securitylog.Target{Type: "invitation", ID: &i.ID, Label: i.Email, Resource: resource.Format(resource.Invitation, i.ProjectID, i.ID)}
}
