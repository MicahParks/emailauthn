package admin

import (
	"context"
	"uuid"

	"google.golang.org/protobuf/proto"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/wire"
)

type ProjectGroupServer struct {
	Deps *Deps
}

var _ adminv1connect.ProjectGroupServiceHandler = (*ProjectGroupServer)(nil)

func (s *ProjectGroupServer) group(ctx context.Context, field, name string, min Role, write bool) (Scope, uuid.UUID, error) {
	scope, ids, err := s.Deps.Named(ctx, resource.Group, field, name, min, write)
	if err != nil {
		return Scope{}, uuid.UUID{}, err
	}
	return scope, ids[1].UUID, nil
}

func (s *ProjectGroupServer) users(scope Scope, names []string) ([]uuid.UUID, error) {
	users := make([]uuid.UUID, len(names))
	for i, name := range names {
		ids, err := resource.Parse(resource.User, name)
		if err != nil {
			return nil, apierr.InvalidArgument("users: %v", err)
		}
		if ids[0].UUID != scope.Project.ID {
			return nil, apierr.NotFound("%s does not exist", name)
		}
		users[i] = ids[1].UUID
	}
	return users, nil
}

func wireGroup(g identity.Group) *emailauthnv1.Group {
	return wire.Group(g.Row, g.MemberCount)
}

func (s *ProjectGroupServer) CreateProjectGroup(ctx context.Context, req *adminv1.CreateProjectGroupRequest) (*adminv1.CreateProjectGroupResponse, error) {
	scope, _, err := s.Deps.Named(ctx, resource.Project, "parent", req.GetParent(), Developer, true)
	if err != nil {
		return nil, err
	}
	if !req.HasGroup() {
		return nil, apierr.InvalidArgument("group is required")
	}
	resp, _, err := createOutside(ctx, s.Deps, scope.Caller, req, func() (*adminv1.CreateProjectGroupResponse, error) {
		g, err := s.Deps.Identities.CreateGroup(ctx, scope.Identity(), scope.Actor(), identity.NewGroupFields(req.GetGroup()))
		if err != nil {
			return nil, err
		}
		return adminv1.CreateProjectGroupResponse_builder{Group: wireGroup(g)}.Build(), nil
	})
	return resp, err
}

func (s *ProjectGroupServer) GetProjectGroup(ctx context.Context, req *adminv1.GetProjectGroupRequest) (*adminv1.GetProjectGroupResponse, error) {
	scope, id, err := s.group(ctx, "name", req.GetName(), Viewer, false)
	if err != nil {
		return nil, err
	}
	g, err := s.Deps.Identities.GetGroup(ctx, scope.Identity(), id)
	if err != nil {
		return nil, err
	}
	return adminv1.GetProjectGroupResponse_builder{Group: wireGroup(g)}.Build(), nil
}

func (s *ProjectGroupServer) ListProjectGroups(ctx context.Context, req *adminv1.ListProjectGroupsRequest) (*adminv1.ListProjectGroupsResponse, error) {
	scope, _, err := s.Deps.Named(ctx, resource.Project, "parent", req.GetParent(), Viewer, false)
	if err != nil {
		return nil, err
	}
	groups, next, err := s.Deps.Identities.ListGroups(ctx, scope.Identity(), req.GetPageSize(), req.GetPageToken())
	if err != nil {
		return nil, err
	}
	wired := make([]*emailauthnv1.Group, len(groups))
	for i, g := range groups {
		wired[i] = wireGroup(g)
	}
	return adminv1.ListProjectGroupsResponse_builder{Groups: wired, NextPageToken: proto.String(next)}.Build(), nil
}

func (s *ProjectGroupServer) UpdateProjectGroup(ctx context.Context, req *adminv1.UpdateProjectGroupRequest) (*adminv1.UpdateProjectGroupResponse, error) {
	scope, id, err := s.group(ctx, "group.name", req.GetGroup().GetName(), Developer, true)
	if err != nil {
		return nil, err
	}
	fields, err := identity.GroupFieldsFromProto(req.GetGroup(), req.GetUpdateMask())
	if err != nil {
		return nil, err
	}
	fields.Check = etagCheck("group", req.GetGroup().GetEtag())
	g, err := s.Deps.Identities.UpdateGroup(ctx, scope.Identity(), scope.Actor(), id, fields)
	if err != nil {
		return nil, err
	}
	return adminv1.UpdateProjectGroupResponse_builder{Group: wireGroup(g)}.Build(), nil
}

func (s *ProjectGroupServer) DeleteProjectGroup(ctx context.Context, req *adminv1.DeleteProjectGroupRequest) (*adminv1.DeleteProjectGroupResponse, error) {
	scope, id, err := s.group(ctx, "name", req.GetName(), Developer, true)
	if err != nil {
		return nil, err
	}
	if err := s.Deps.Identities.DeleteGroupIf(ctx, scope.Identity(), scope.Actor(), id, etagCheck("group", req.GetEtag())); err != nil {
		return nil, err
	}
	return &adminv1.DeleteProjectGroupResponse{}, nil
}

func (s *ProjectGroupServer) AddProjectGroupMembers(ctx context.Context, req *adminv1.AddProjectGroupMembersRequest) (*adminv1.AddProjectGroupMembersResponse, error) {
	scope, id, err := s.group(ctx, "group", req.GetGroup(), Developer, true)
	if err != nil {
		return nil, err
	}
	users, err := s.users(scope, req.GetUsers())
	if err != nil {
		return nil, err
	}
	g, err := s.Deps.Identities.AddGroupMembers(ctx, scope.Identity(), scope.Actor(), id, users)
	if err != nil {
		return nil, err
	}
	return adminv1.AddProjectGroupMembersResponse_builder{Group: wireGroup(g)}.Build(), nil
}

func (s *ProjectGroupServer) RemoveProjectGroupMembers(ctx context.Context, req *adminv1.RemoveProjectGroupMembersRequest) (*adminv1.RemoveProjectGroupMembersResponse, error) {
	scope, id, err := s.group(ctx, "group", req.GetGroup(), Developer, true)
	if err != nil {
		return nil, err
	}
	users, err := s.users(scope, req.GetUsers())
	if err != nil {
		return nil, err
	}
	g, err := s.Deps.Identities.RemoveGroupMembers(ctx, scope.Identity(), scope.Actor(), id, users)
	if err != nil {
		return nil, err
	}
	return adminv1.RemoveProjectGroupMembersResponse_builder{Group: wireGroup(g)}.Build(), nil
}
