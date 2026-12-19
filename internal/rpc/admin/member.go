package admin

import (
	"context"
	"fmt"
	"strings"
	"time"
	"uuid"

	"connectrpc.com/connect/v2"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/emailtmpl"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/rpc/field"
	"github.com/MicahParks/emailauthn/internal/securitylog"
	"github.com/MicahParks/emailauthn/internal/wire"
)

const invitationLifetime = 7 * 24 * time.Hour

type MemberServer struct {
	adminv1connect.UnimplementedMemberServiceHandler
	Deps *Deps
}

var _ adminv1connect.MemberServiceHandler = (*MemberServer)(nil)

func memberTarget(row sqlc.ListProjectMembersRow) securitylog.Target {
	m := row.ProjectMember
	return securitylog.Target{Type: "member", ID: &m.AccountID, Label: row.Email, Resource: resource.Format(resource.Member, m.ProjectID, m.AccountID)}
}

func invitationTarget(i sqlc.Invitation) securitylog.Target {
	return securitylog.Target{Type: "invitation", ID: &i.ID, Label: i.Email, Resource: resource.Format(resource.Invitation, i.ProjectID, i.ID)}
}

func lastOwner() error {
	return apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_LAST_OWNER,
		"a project keeps at least one owner: make another member an owner first")
}

func checkRoleChange(scope Scope, from, to Role) error {
	if rank(to) == 0 {
		return apierr.InvalidArgument("role is required: owner, admin, developer, or viewer")
	}
	if (from == Owner || to == Owner) && scope.Role != Owner {
		return apierr.PermissionDenied("only an owner grants or removes the owner role")
	}
	return nil
}

func wireMember(row sqlc.ListProjectMembersRow) *adminv1.Member {
	return wire.AdminMember(row.ProjectMember, row.Email, row.DisplayName)
}

func loadMember(ctx context.Context, q *sqlc.Queries, projectID uuid.UUID, id resource.ID) (sqlc.ListProjectMembersRow, error) {
	row, err := q.GetProjectMember(ctx, sqlc.GetProjectMemberParams{ProjectID: projectID, AccountID: id.UUID})
	if postgres.IsNotFound(err) {
		return sqlc.ListProjectMembersRow{}, apierr.NotFound("member %s does not exist", id.Text)
	}
	if err != nil {
		return sqlc.ListProjectMembersRow{}, fmt.Errorf("load member: %w", err)
	}
	return sqlc.ListProjectMembersRow(row), nil
}

func (d *Deps) lockedMember(ctx context.Context, q *sqlc.Queries, scope Scope, id resource.ID, etag string) (sqlc.ListProjectMembersRow, error) {
	if _, err := d.lockProject(ctx, q, scope.Project.ID, ""); err != nil {
		return sqlc.ListProjectMembersRow{}, err
	}
	row, err := loadMember(ctx, q, scope.Project.ID, id)
	if err != nil {
		return sqlc.ListProjectMembersRow{}, err
	}
	return row, checkEtag("member", etag, row.ProjectMember.UpdatedAt)
}

func requireAnotherOwner(ctx context.Context, q *sqlc.Queries, row sqlc.ListProjectMembersRow) error {
	if row.ProjectMember.Role != wire.EnumText(Owner) {
		return nil
	}
	owners, err := q.CountProjectOwners(ctx, row.ProjectMember.ProjectID)
	if err != nil {
		return fmt.Errorf("count owners: %w", err)
	}
	if owners <= 1 {
		return lastOwner()
	}
	return nil
}

func (s *MemberServer) ListMembers(ctx context.Context, req *adminv1.ListMembersRequest) (*adminv1.ListMembersResponse, error) {
	scope, _, err := s.Deps.Named(ctx, resource.Project, "parent", req.GetParent(), Viewer, false)
	if err != nil {
		return nil, err
	}
	rows, err := s.Deps.DB.ListProjectMembers(ctx, scope.Project.ID)
	if err != nil {
		return nil, fmt.Errorf("list members: %w", err)
	}
	email := strings.TrimSpace(req.GetEmail())
	members := make([]*adminv1.Member, 0, len(rows))
	for _, row := range rows {
		if email == "" || strings.EqualFold(row.Email, email) {
			members = append(members, wireMember(row))
		}
	}
	return adminv1.ListMembersResponse_builder{Members: members}.Build(), nil
}

func (s *MemberServer) GetMember(ctx context.Context, req *adminv1.GetMemberRequest) (*adminv1.GetMemberResponse, error) {
	scope, ids, err := s.Deps.Named(ctx, resource.Member, "name", req.GetName(), Viewer, false)
	if err != nil {
		return nil, err
	}
	row, err := loadMember(ctx, s.Deps.DB.Queries, scope.Project.ID, ids[1])
	if err != nil {
		return nil, err
	}
	return adminv1.GetMemberResponse_builder{Member: wireMember(row)}.Build(), nil
}

func noAccount(email string) error {
	return apierr.NewWithMetadata(connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND, map[string]string{"missing": "account"},
		"no account signs in with %s: invite the address with CreateInvitation instead", email)
}

func (s *MemberServer) CreateMember(ctx context.Context, req *adminv1.CreateMemberRequest) (*adminv1.CreateMemberResponse, error) {
	scope, _, err := s.Deps.Named(ctx, resource.Project, "parent", req.GetParent(), Admin, true)
	if err != nil {
		return nil, err
	}
	email, err := identity.NormalizeEmail(req.GetMember().GetEmail())
	if err != nil {
		return nil, err
	}
	role := req.GetMember().GetRole()
	if err := checkRoleChange(scope, Viewer, role); err != nil {
		return nil, err
	}
	resp, _, err := create(ctx, s.Deps, scope.Caller, req, func(q *sqlc.Queries) (*adminv1.CreateMemberResponse, error) {
		if _, err := s.Deps.lockProject(ctx, q, scope.Project.ID, ""); err != nil {
			return nil, err
		}
		account, err := q.GetAccountByEmail(ctx, email)
		if postgres.IsNotFound(err) {
			return nil, noAccount(email)
		}
		if err != nil {
			return nil, fmt.Errorf("look up account: %w", err)
		}
		id := resource.ID{UUID: account.Account.ID, Text: account.Account.ID.String()}
		if _, err := loadMember(ctx, q, scope.Project.ID, id); err == nil {
			return nil, apierr.AlreadyExists("%s is already a member", email)
		} else if apierr.ReasonOf(err) != emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND {
			return nil, err
		}
		if err := q.CreateProjectMember(ctx, sqlc.CreateProjectMemberParams{
			ProjectID: scope.Project.ID,
			AccountID: account.Account.ID,
			Role:      wire.EnumText(role),
		}); err != nil {
			return nil, fmt.Errorf("add member: %w", err)
		}
		invitations, err := q.DeleteProjectInvitationsByEmail(ctx, sqlc.DeleteProjectInvitationsByEmailParams{ProjectID: scope.Project.ID, Email: email})
		if err != nil {
			return nil, fmt.Errorf("delete invitations: %w", err)
		}
		for _, invitation := range invitations {
			if err := s.Deps.Record(ctx, q, scope, securitylog.Event{
				Type:   emailauthnv1.EventType_EVENT_TYPE_INVITATION_DELETED,
				Email:  email,
				Target: invitationTarget(invitation),
				Detail: map[string]any{"role": invitation.Role, "cause": "member_added"},
			}); err != nil {
				return nil, err
			}
		}
		row, err := loadMember(ctx, q, scope.Project.ID, id)
		if err != nil {
			return nil, err
		}
		if err := s.Deps.Record(ctx, q, scope, securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_MEMBER_ADDED,
			Email:  email,
			Target: memberTarget(row),
			Detail: map[string]any{"role": row.ProjectMember.Role},
		}); err != nil {
			return nil, err
		}
		return adminv1.CreateMemberResponse_builder{Member: wireMember(row)}.Build(), nil
	})
	return resp, err
}

func (s *MemberServer) UpdateMember(ctx context.Context, req *adminv1.UpdateMemberRequest) (*adminv1.UpdateMemberResponse, error) {
	scope, ids, err := s.Deps.Named(ctx, resource.Member, "member.name", req.GetMember().GetName(), Admin, true)
	if err != nil {
		return nil, err
	}
	if err := field.RequireMask(req.GetUpdateMask().GetPaths(), "role"); err != nil {
		return nil, err
	}
	to := req.GetMember().GetRole()
	var row sqlc.ListProjectMembersRow
	err = s.Deps.DB.Tx(ctx, func(q *sqlc.Queries) error {
		var err error
		row, err = s.Deps.lockedMember(ctx, q, scope, ids[1], req.GetMember().GetEtag())
		if err != nil {
			return err
		}
		from := row.ProjectMember.Role
		if err := checkRoleChange(scope, wire.EnumOf[Role](from), to); err != nil {
			return err
		}
		if to != Owner {
			if err := requireAnotherOwner(ctx, q, row); err != nil {
				return err
			}
		}
		row.ProjectMember, err = q.UpdateProjectMemberRole(ctx, sqlc.UpdateProjectMemberRoleParams{
			ProjectID: scope.Project.ID,
			AccountID: row.ProjectMember.AccountID,
			Role:      wire.EnumText(to),
		})
		if err != nil {
			return fmt.Errorf("update member: %w", err)
		}
		return s.Deps.Record(ctx, q, scope, securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_MEMBER_UPDATED,
			Target: memberTarget(row),
			Detail: map[string]any{"from": from, "role": row.ProjectMember.Role},
		})
	})
	if err != nil {
		return nil, err
	}
	return adminv1.UpdateMemberResponse_builder{Member: wireMember(row)}.Build(), nil
}

func (s *MemberServer) DeleteMember(ctx context.Context, req *adminv1.DeleteMemberRequest) (*adminv1.DeleteMemberResponse, error) {
	scope, ids, err := s.Deps.Named(ctx, resource.Member, "name", req.GetName(), Viewer, true)
	if err != nil {
		return nil, err
	}
	err = s.Deps.DB.Tx(ctx, func(q *sqlc.Queries) error {
		row, err := s.Deps.lockedMember(ctx, q, scope, ids[1], req.GetEtag())
		if err != nil {
			return err
		}
		left := scope.Caller.Kind != securitylog.ActorBootstrapToken && row.ProjectMember.AccountID == scope.Caller.Account.ID
		if !left {
			if err := scope.Require(Admin); err != nil {
				return err
			}
			if row.ProjectMember.Role == wire.EnumText(Owner) && scope.Role != Owner {
				return apierr.PermissionDenied("only an owner removes an owner")
			}
		}
		if err := requireAnotherOwner(ctx, q, row); err != nil {
			return err
		}
		if err := q.DeleteProjectMember(ctx, sqlc.DeleteProjectMemberParams{ProjectID: scope.Project.ID, AccountID: row.ProjectMember.AccountID}); err != nil {
			return fmt.Errorf("delete member: %w", err)
		}
		return s.Deps.Record(ctx, q, scope, securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_MEMBER_REMOVED,
			Target: memberTarget(row),
			Detail: map[string]any{"role": row.ProjectMember.Role, "left": left},
		})
	})
	if err != nil {
		return nil, err
	}
	return &adminv1.DeleteMemberResponse{}, nil
}

func (s *MemberServer) CreateInvitation(ctx context.Context, req *adminv1.CreateInvitationRequest) (*adminv1.CreateInvitationResponse, error) {
	scope, _, err := s.Deps.Named(ctx, resource.Project, "parent", req.GetParent(), Admin, true)
	if err != nil {
		return nil, err
	}
	email, err := identity.NormalizeEmail(req.GetInvitation().GetEmail())
	if err != nil {
		return nil, err
	}
	role := req.GetInvitation().GetRole()
	if err := checkRoleChange(scope, Viewer, role); err != nil {
		return nil, err
	}
	resp, fresh, err := create(ctx, s.Deps, scope.Caller, req, func(q *sqlc.Queries) (*adminv1.CreateInvitationResponse, error) {
		isMember, err := q.IsProjectMemberEmail(ctx, sqlc.IsProjectMemberEmailParams{ProjectID: scope.Project.ID, Email: email})
		if err != nil {
			return nil, fmt.Errorf("look up member: %w", err)
		}
		if isMember {
			return nil, apierr.AlreadyExists("%s is already a member", email)
		}
		invitation, err := q.CreateInvitation(ctx, sqlc.CreateInvitationParams{
			ProjectID:        scope.Project.ID,
			Email:            email,
			Role:             wire.EnumText(role),
			InviterAccountID: scope.Caller.AccountID(),
			ExpiresAt:        s.Deps.Identities.Now().Add(invitationLifetime),
		})
		if err != nil {
			return nil, fmt.Errorf("create invitation: %w", err)
		}
		if err := s.Deps.Record(ctx, q, scope, securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_INVITATION_CREATED,
			Email:  email,
			Target: invitationTarget(invitation),
			Detail: map[string]any{"role": invitation.Role},
		}); err != nil {
			return nil, err
		}
		return adminv1.CreateInvitationResponse_builder{
			Invitation: wire.AdminInvitation(invitation, scope.Project.DisplayName, scope.Caller.Email),
		}.Build(), nil
	})
	if err != nil {
		return nil, err
	}
	if fresh {
		s.sendInvitation(ctx, scope, email, wire.EnumText(role))
	}
	return resp, nil
}

func (s *MemberServer) sendInvitation(ctx context.Context, scope Scope, email, role string) {
	system, err := s.Deps.System(ctx)
	if err != nil {
		s.Deps.Logger.WarnContext(ctx, "invitation email was not sent",
			"error", err,
		)
		return
	}
	inviter := scope.Caller.Email
	if inviter == "" {
		inviter = "An administrator"
	}
	if err := s.Deps.Identities.SendNotice(ctx, system, email, identity.PurposeInvitation, emailtmpl.Notice{
		Subject:     fmt.Sprintf("%s invited you to %s", inviter, scope.Project.DisplayName),
		Heading:     "Join " + scope.Project.DisplayName,
		Body:        fmt.Sprintf("%s invited you to the %s project as %s. Sign in with this address to accept.", inviter, scope.Project.DisplayName, role),
		ButtonLabel: "Accept invitation",
		Link:        s.Deps.Config.PublicURL + "/login",
		Note:        "This invitation expires in 7 days. If you weren't expecting it, you can ignore this email.",
	}); err != nil {
		s.Deps.Logger.WarnContext(ctx, "invitation email was not sent",
			"error", err,
		)
	}
}

func (s *MemberServer) ListInvitations(ctx context.Context, req *adminv1.ListInvitationsRequest) (*adminv1.ListInvitationsResponse, error) {
	scope, _, err := s.Deps.Named(ctx, resource.Project, "parent", req.GetParent(), Viewer, false)
	if err != nil {
		return nil, err
	}
	rows, err := s.Deps.DB.ListInvitations(ctx, sqlc.ListInvitationsParams{
		ProjectID:   &scope.Project.ID,
		ShowExpired: req.GetShowExpired(),
		Now:         s.Deps.Identities.Now(),
	})
	if err != nil {
		return nil, fmt.Errorf("list invitations: %w", err)
	}
	invitations := make([]*adminv1.Invitation, len(rows))
	for i, row := range rows {
		invitations[i] = wire.AdminInvitation(row.Invitation, row.ProjectDisplayName, row.InviterEmail)
	}
	return adminv1.ListInvitationsResponse_builder{Invitations: invitations}.Build(), nil
}

func (s *MemberServer) GetInvitation(ctx context.Context, req *adminv1.GetInvitationRequest) (*adminv1.GetInvitationResponse, error) {
	scope, ids, err := s.Deps.Named(ctx, resource.Invitation, "name", req.GetName(), Viewer, false)
	if err != nil {
		return nil, err
	}
	rows, err := s.Deps.DB.ListInvitations(ctx, sqlc.ListInvitationsParams{
		ProjectID:   &scope.Project.ID,
		ID:          &ids[1].UUID,
		ShowExpired: true,
		Now:         s.Deps.Identities.Now(),
	})
	if err != nil {
		return nil, fmt.Errorf("load invitation: %w", err)
	}
	if len(rows) == 0 {
		return nil, apierr.NotFound("invitation %s does not exist", ids[1].Text)
	}
	return adminv1.GetInvitationResponse_builder{
		Invitation: wire.AdminInvitation(rows[0].Invitation, rows[0].ProjectDisplayName, rows[0].InviterEmail),
	}.Build(), nil
}

func (s *MemberServer) declinable(ctx context.Context, name string) (Caller, sqlc.Invitation, sqlc.Project, bool, error) {
	caller, err := s.Deps.Caller(ctx)
	if err != nil {
		return Caller{}, sqlc.Invitation{}, sqlc.Project{}, false, err
	}
	ids, err := resource.Parse(resource.Invitation, name)
	if err != nil {
		return Caller{}, sqlc.Invitation{}, sqlc.Project{}, false, apierr.InvalidArgument("name: %v", err)
	}
	if caller.Email == "" {
		return caller, sqlc.Invitation{}, sqlc.Project{}, false, nil
	}
	invitation, err := s.Deps.DB.GetInvitation(ctx, sqlc.GetInvitationParams{ProjectID: ids[0].UUID, ID: ids[1].UUID})
	if postgres.IsNotFound(err) || (err == nil && (invitation.Email != caller.Email || !invitation.ExpiresAt.After(s.Deps.Identities.Now()))) {
		return caller, sqlc.Invitation{}, sqlc.Project{}, false, nil
	}
	if err != nil {
		return Caller{}, sqlc.Invitation{}, sqlc.Project{}, false, fmt.Errorf("load invitation: %w", err)
	}
	project, err := s.Deps.DB.GetProject(ctx, invitation.ProjectID)
	if err != nil {
		return Caller{}, sqlc.Invitation{}, sqlc.Project{}, false, fmt.Errorf("load project: %w", err)
	}
	return caller, invitation, project, true, nil
}

func (s *MemberServer) DeleteInvitation(ctx context.Context, req *adminv1.DeleteInvitationRequest) (*adminv1.DeleteInvitationResponse, error) {
	caller, invitation, project, decline, err := s.declinable(ctx, req.GetName())
	if err != nil {
		return nil, err
	}
	if decline {
		if err := caller.writable(); err != nil {
			return nil, err
		}
		scope := Scope{Caller: caller, Project: project, Role: wire.EnumOf[Role](invitation.Role)}
		err := s.Deps.DB.Tx(ctx, func(q *sqlc.Queries) error {
			deleted, err := q.DeleteInvitation(ctx, sqlc.DeleteInvitationParams{ProjectID: project.ID, ID: invitation.ID})
			if postgres.IsNotFound(err) {
				return apierr.NotFound("invitation %s does not exist", invitation.ID)
			}
			if err != nil {
				return fmt.Errorf("decline invitation: %w", err)
			}
			return s.Deps.Record(ctx, q, scope, securitylog.Event{
				Type:   emailauthnv1.EventType_EVENT_TYPE_INVITATION_DELETED,
				Email:  deleted.Email,
				Target: invitationTarget(deleted),
				Detail: map[string]any{"role": deleted.Role, "cause": "declined"},
			})
		})
		if err != nil {
			return nil, err
		}
		return &adminv1.DeleteInvitationResponse{}, nil
	}
	scope, ids, err := s.Deps.Named(ctx, resource.Invitation, "name", req.GetName(), Admin, true)
	if err != nil {
		return nil, err
	}
	err = s.Deps.DB.Tx(ctx, func(q *sqlc.Queries) error {
		deleted, err := q.DeleteInvitation(ctx, sqlc.DeleteInvitationParams{ProjectID: scope.Project.ID, ID: ids[1].UUID})
		if postgres.IsNotFound(err) {
			return apierr.NotFound("invitation %s does not exist", ids[1].Text)
		}
		if err != nil {
			return fmt.Errorf("delete invitation: %w", err)
		}
		return s.Deps.Record(ctx, q, scope, securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_INVITATION_DELETED,
			Email:  deleted.Email,
			Target: invitationTarget(deleted),
			Detail: map[string]any{"role": deleted.Role, "cause": "revoked"},
		})
	})
	if err != nil {
		return nil, err
	}
	return &adminv1.DeleteInvitationResponse{}, nil
}
