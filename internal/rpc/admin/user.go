package admin

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"uuid"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/page"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/rpc/field"
	"github.com/MicahParks/emailauthn/internal/securitylog"
	"github.com/MicahParks/emailauthn/internal/userexport"
	"github.com/MicahParks/emailauthn/internal/wire"
)

const defaultExportPage = 1000

type ProjectUserServer struct {
	adminv1connect.UnimplementedProjectUserServiceHandler
	Deps *Deps
}

var _ adminv1connect.ProjectUserServiceHandler = (*ProjectUserServer)(nil)

func (s *ProjectUserServer) named(ctx context.Context, field, name string, min Role, write bool) (Scope, uuid.UUID, error) {
	scope, ids, err := s.Deps.Named(ctx, resource.User, field, name, min, write)
	if err != nil {
		return Scope{}, uuid.UUID{}, err
	}
	return scope, ids[1].UUID, nil
}

func (s *ProjectUserServer) groups(scope Scope, name string, names []string) ([]uuid.UUID, error) {
	return field.GroupIDs(scope.Project.ID, name, names)
}

func (s *ProjectUserServer) view(ctx context.Context, user sqlc.EndUser) (*emailauthnv1.User, error) {
	return s.Deps.Identities.UserView(ctx, user)
}

func (s *ProjectUserServer) page(ctx context.Context, projectID uuid.UUID, rows []sqlc.EndUser) ([]*emailauthnv1.User, error) {
	return s.Deps.Identities.UserViews(ctx, projectID, rows...)
}

func (s *ProjectUserServer) reload(ctx context.Context, scope Scope, id uuid.UUID) (*emailauthnv1.User, error) {
	user, err := s.Deps.Identities.GetUser(ctx, scope.Identity(), id)
	if err != nil {
		return nil, err
	}
	return s.view(ctx, user)
}

func (s *ProjectUserServer) GetProjectUser(ctx context.Context, req *adminv1.GetProjectUserRequest) (*adminv1.GetProjectUserResponse, error) {
	scope, id, err := s.named(ctx, "name", req.GetName(), Viewer, false)
	if err != nil {
		return nil, err
	}
	out, err := s.reload(ctx, scope, id)
	if err != nil {
		return nil, err
	}
	return adminv1.GetProjectUserResponse_builder{User: out}.Build(), nil
}

func (s *ProjectUserServer) ListProjectUsers(ctx context.Context, req *adminv1.ListProjectUsersRequest) (*adminv1.ListProjectUsersResponse, error) {
	scope, _, err := s.Deps.Named(ctx, resource.Project, "parent", req.GetParent(), Viewer, false)
	if err != nil {
		return nil, err
	}
	filter := identity.UserFilter{EmailContains: req.GetEmailContains(), MultipleEmails: req.GetMultipleEmails()}
	var rows []sqlc.EndUser
	var next string
	if req.GetGroup() != "" {
		group, groupErr := s.groups(scope, "group", []string{req.GetGroup()})
		if groupErr != nil {
			return nil, groupErr
		}
		rows, next, err = s.Deps.Identities.ListGroupMembers(ctx, scope.Identity(), group[0], req.GetPageSize(), req.GetPageToken(), filter)
	} else {
		rows, next, err = s.Deps.Identities.ListUsers(ctx, scope.Identity(), req.GetPageSize(), req.GetPageToken(), filter)
	}
	if err != nil {
		return nil, err
	}
	users, err := s.page(ctx, scope.Project.ID, rows)
	if err != nil {
		return nil, err
	}
	return adminv1.ListProjectUsersResponse_builder{Users: users, NextPageToken: proto.String(next)}.Build(), nil
}

func (s *ProjectUserServer) CreateProjectUser(ctx context.Context, req *adminv1.CreateProjectUserRequest) (*adminv1.CreateProjectUserResponse, error) {
	scope, _, err := s.Deps.Named(ctx, resource.Project, "parent", req.GetParent(), Developer, true)
	if err != nil {
		return nil, err
	}
	in := req.GetRequest()
	if !in.HasUser() {
		return nil, apierr.InvalidArgument("request.user is required")
	}
	fields, err := field.NewUser(in.GetUser())
	if err != nil {
		return nil, err
	}
	groups, err := s.groups(scope, "request.groups", in.GetGroups())
	if err != nil {
		return nil, err
	}
	resp, _, err := createOutside(ctx, s.Deps, scope.Caller, createUserRequest{req}, func() (*adminv1.CreateProjectUserResponse, error) {
		user, err := field.CreateUser(ctx, s.Deps.Identities, scope.Identity(), in, fields, groups)
		if err != nil {
			return nil, err
		}
		out, err := s.view(ctx, user)
		if err != nil {
			return nil, err
		}
		return adminv1.CreateProjectUserResponse_builder{User: out}.Build(), nil
	})
	return resp, err
}

type createUserRequest struct {
	*adminv1.CreateProjectUserRequest
}

func (r createUserRequest) GetRequestId() string {
	return r.GetRequest().GetRequestId()
}

func (s *ProjectUserServer) UpdateProjectUser(ctx context.Context, req *adminv1.UpdateProjectUserRequest) (*adminv1.UpdateProjectUserResponse, error) {
	scope, id, err := s.named(ctx, "user.name", req.GetUser().GetName(), Developer, true)
	if err != nil {
		return nil, err
	}
	fields, err := identity.FieldsFromUser(req.GetUser(), req.GetUpdateMask())
	if err != nil {
		return nil, err
	}
	user, err := s.Deps.Identities.UpdateUser(ctx, scope.Identity(), id, fields)
	if err != nil {
		return nil, err
	}
	out, err := s.view(ctx, user)
	if err != nil {
		return nil, err
	}
	return adminv1.UpdateProjectUserResponse_builder{User: out}.Build(), nil
}

func (s *ProjectUserServer) DeleteProjectUser(ctx context.Context, req *adminv1.DeleteProjectUserRequest) (*adminv1.DeleteProjectUserResponse, error) {
	scope, id, err := s.named(ctx, "name", req.GetName(), Developer, true)
	if err != nil {
		return nil, err
	}
	deleteUser := s.Deps.Identities.DeleteUser
	if req.GetRedactEvents() {
		deleteUser = s.Deps.Identities.DeleteUserRedacting
	}
	if err := deleteUser(ctx, scope.Identity(), id); err != nil {
		return nil, err
	}
	return &adminv1.DeleteProjectUserResponse{}, nil
}

func (s *ProjectUserServer) ChangeProjectUserEmail(ctx context.Context, req *adminv1.ChangeProjectUserEmailRequest) (*adminv1.ChangeProjectUserEmailResponse, error) {
	scope, id, err := s.named(ctx, "user", req.GetUser(), Developer, true)
	if err != nil {
		return nil, err
	}
	if _, err := s.Deps.Identities.ChangeUserEmail(ctx, scope.Identity(), id, req.GetAddress()); err != nil {
		return nil, err
	}
	out, err := s.reload(ctx, scope, id)
	if err != nil {
		return nil, err
	}
	return adminv1.ChangeProjectUserEmailResponse_builder{User: out}.Build(), nil
}

func (s *ProjectUserServer) DeleteProjectUserEmail(ctx context.Context, req *adminv1.DeleteProjectUserEmailRequest) (*adminv1.DeleteProjectUserEmailResponse, error) {
	scope, ids, err := s.Deps.Named(ctx, resource.UserEmail, "name", req.GetName(), Developer, true)
	if err != nil {
		return nil, err
	}
	if err := s.Deps.Identities.DeleteUserEmail(ctx, scope.Identity(), ids[1].UUID, ids[2].UUID); err != nil {
		return nil, err
	}
	out, err := s.reload(ctx, scope, ids[1].UUID)
	if err != nil {
		return nil, err
	}
	return adminv1.DeleteProjectUserEmailResponse_builder{User: out}.Build(), nil
}

func (s *ProjectUserServer) ImportProjectUsers(ctx context.Context, req *adminv1.ImportProjectUsersRequest) (*adminv1.ImportProjectUsersResponse, error) {
	scope, _, err := s.Deps.Named(ctx, resource.Project, "parent", req.GetParent(), Developer, true)
	if err != nil {
		return nil, err
	}
	results, err := field.ImportUsers(ctx, s.Deps.Identities, scope.Identity(), req.GetUsers())
	if err != nil {
		return nil, err
	}
	return adminv1.ImportProjectUsersResponse_builder{Results: results}.Build(), nil
}

func (s *ProjectUserServer) ExportProjectUsers(ctx context.Context, req *adminv1.ExportProjectUsersRequest) (*adminv1.ExportProjectUsersResponse, error) {
	scope, _, err := s.Deps.Named(ctx, resource.Project, "parent", req.GetParent(), Viewer, false)
	if err != nil {
		return nil, err
	}
	format := req.GetFormat()
	if format != adminv1.ExportFormat_EXPORT_FORMAT_CSV && format != adminv1.ExportFormat_EXPORT_FORMAT_JSONL {
		return nil, apierr.InvalidArgument("format is required: CSV or JSONL")
	}
	size := req.GetPageSize()
	if size <= 0 || size > defaultExportPage {
		size = defaultExportPage
	}
	before, err := page.Decode(req.GetPageToken())
	if err != nil {
		return nil, err
	}
	rows, err := s.Deps.DB.ListEndUsers(ctx, sqlc.ListEndUsersParams{ProjectID: scope.Project.ID, Before: before, RowLimit: size + 1})
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	rows, next := page.Next(rows, size, func(u sqlc.EndUser) uuid.UUID { return u.ID })
	var content []byte
	if format == adminv1.ExportFormat_EXPORT_FORMAT_CSV {
		content, err = exportCSV(rows, before == nil)
	} else {
		content, err = s.exportJSONL(ctx, scope.Project.ID, rows)
	}
	if err != nil {
		return nil, err
	}
	if err := s.Deps.Record(ctx, s.Deps.DB.Queries, scope, securitylog.Event{
		Type:   emailauthnv1.EventType_EVENT_TYPE_USERS_EXPORTED,
		Target: securitylog.Target{Type: "project", ID: &scope.Project.ID, Label: scope.Project.DisplayName, Resource: scope.Name()},
		Detail: map[string]any{"format": wire.EnumText(format), "rows": len(rows)},
	}); err != nil {
		return nil, err
	}
	return adminv1.ExportProjectUsersResponse_builder{Content: content, NextPageToken: proto.String(next)}.Build(), nil
}

func exportCSV(rows []sqlc.EndUser, header bool) ([]byte, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	if header {
		if err := w.Write(userexport.Columns); err != nil {
			return nil, fmt.Errorf("write CSV header: %w", err)
		}
	}
	for _, u := range rows {
		if err := w.Write(userexport.Row(u)); err != nil {
			return nil, fmt.Errorf("write CSV row: %w", err)
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, fmt.Errorf("write CSV: %w", err)
	}
	return buf.Bytes(), nil
}

func (s *ProjectUserServer) exportJSONL(ctx context.Context, projectID uuid.UUID, rows []sqlc.EndUser) ([]byte, error) {
	users, err := s.page(ctx, projectID, rows)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	for _, u := range users {
		line, err := protojson.Marshal(u)
		if err != nil {
			return nil, fmt.Errorf("encode user: %w", err)
		}
		buf.Write(line)
		buf.WriteByte('\n')
	}
	return buf.Bytes(), nil
}

func (s *ProjectUserServer) ListProjectUserSessions(ctx context.Context, req *adminv1.ListProjectUserSessionsRequest) (*adminv1.ListProjectUserSessionsResponse, error) {
	scope, id, err := s.named(ctx, "parent", req.GetParent(), Viewer, false)
	if err != nil {
		return nil, err
	}
	rows, next, err := s.Deps.Identities.ListSessions(ctx, scope.Identity(), id, req.GetPageSize(), req.GetPageToken(), req.GetShowInactive())
	if err != nil {
		return nil, err
	}
	sessions := make([]*emailauthnv1.Session, len(rows))
	for i, row := range rows {
		sessions[i] = wire.Session(row)
	}
	return adminv1.ListProjectUserSessionsResponse_builder{Sessions: sessions, NextPageToken: proto.String(next)}.Build(), nil
}

func (s *ProjectUserServer) RevokeProjectUserSessions(ctx context.Context, req *adminv1.RevokeProjectUserSessionsRequest) (*adminv1.RevokeProjectUserSessionsResponse, error) {
	if _, err := resource.Parse(resource.UserSession, req.GetName()); err == nil {
		scope, ids, err := s.Deps.Named(ctx, resource.UserSession, "name", req.GetName(), Developer, true)
		if err != nil {
			return nil, err
		}
		if _, err := s.Deps.Identities.RevokeSession(ctx, scope.Identity(), ids[1].UUID, ids[2].UUID); err != nil {
			return nil, err
		}
		return adminv1.RevokeProjectUserSessionsResponse_builder{RevokedCount: proto.Int32(1)}.Build(), nil
	}
	scope, id, err := s.named(ctx, "name", req.GetName(), Developer, true)
	if err != nil {
		return nil, err
	}
	revoked, err := s.Deps.Identities.RevokeUserSessions(ctx, scope.Identity(), id, false)
	if err != nil {
		return nil, err
	}
	return adminv1.RevokeProjectUserSessionsResponse_builder{RevokedCount: proto.Int32(int32(revoked))}.Build(), nil
}
