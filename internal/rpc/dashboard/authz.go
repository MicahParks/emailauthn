package dashboard

import (
	"context"
	"fmt"
	"slices"
	"uuid"

	dashboardv1 "github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/securitylog"
	"github.com/MicahParks/emailauthn/internal/wire"
)

type Role = dashboardv1.MemberRole

const (
	Owner     = dashboardv1.MemberRole_MEMBER_ROLE_OWNER
	Admin     = dashboardv1.MemberRole_MEMBER_ROLE_ADMIN
	Developer = dashboardv1.MemberRole_MEMBER_ROLE_DEVELOPER
	Viewer    = dashboardv1.MemberRole_MEMBER_ROLE_VIEWER
)

func roleRank(r Role) int {
	switch r {
	case Owner:
		return 4
	case Admin:
		return 3
	case Developer:
		return 2
	case Viewer:
		return 1
	default:
		return 0
	}
}

type Scope struct {
	Principal Principal
	Project   sqlc.Project
	Role      Role
}

func (s Scope) Caller() identity.Caller {
	return identity.Caller{Project: s.Project, Trusted: true, Origin: s.Principal.Origin()}
}

func (s Scope) Name() string {
	return resource.Format(resource.Project, s.Project.ID)
}

func (s Scope) require(min Role) error {
	if roleRank(s.Role) < roleRank(min) {
		return apierr.PermissionDenied("this needs the %s role; yours is %s", wire.EnumText(min), wire.EnumText(s.Role))
	}
	return nil
}

func (d *Deps) project(ctx context.Context, id uuid.UUID, min Role) (Scope, error) {
	principal := principalFrom(ctx)
	notFound := apierr.NotFound("project %s does not exist", id)
	project, err := d.DB.GetProject(ctx, id)
	if postgres.IsNotFound(err) || (err == nil && project.System) {
		return Scope{}, notFound
	}
	if err != nil {
		return Scope{}, fmt.Errorf("load project: %w", err)
	}
	scope := Scope{Principal: principal, Project: project, Role: Owner}
	if !principal.Account.InstanceAdmin {
		role, err := d.DB.GetProjectMemberRole(ctx, sqlc.GetProjectMemberRoleParams{ProjectID: id, AccountID: principal.Account.ID})
		if postgres.IsNotFound(err) {
			return Scope{}, notFound
		}
		if err != nil {
			return Scope{}, fmt.Errorf("load membership: %w", err)
		}
		scope.Role = wire.EnumOf[Role](role)
	}
	return scope, scope.require(min)
}

func (d *Deps) projectNamed(ctx context.Context, pattern, name string, min Role) (Scope, []resource.ID, error) {
	ids, err := resource.Parse(pattern, name)
	if err != nil {
		return Scope{}, nil, apierr.InvalidArgument("%v", err)
	}
	scope, err := d.project(ctx, ids[0].UUID, min)
	return scope, ids, err
}

func (d *Deps) record(ctx context.Context, q *sqlc.Queries, scope Scope, e securitylog.Event) error {
	e.Project = scope.Project
	e.Origin = scope.Principal.Origin()
	return securitylog.Write(ctx, q, e)
}

func (s Scope) target() securitylog.Target {
	return securitylog.Target{Type: "project", ID: &s.Project.ID, Label: s.Project.DisplayName, Resource: s.Name()}
}

func (d *Deps) wireProject(ctx context.Context, project sqlc.Project, role Role) (*dashboardv1.Project, error) {
	sending, err := d.DB.ListProjectsWithEmailProvider(ctx, []uuid.UUID{project.ID})
	if err != nil {
		return nil, fmt.Errorf("list email providers: %w", err)
	}
	return wire.Project(project, d.Identities.Issuer(project.ID), role, !slices.Contains(sending, project.ID)), nil
}
