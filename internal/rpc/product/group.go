package product

import (
	"context"
	"uuid"

	"google.golang.org/protobuf/proto"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/v1/emailauthnv1connect"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/createrequest"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/securitylog"
	"github.com/MicahParks/emailauthn/internal/wire"
)

type GroupServer struct {
	Identities *identity.Service
}

var _ emailauthnv1connect.GroupServiceHandler = (*GroupServer)(nil)

func wireGroup(g identity.Group) *emailauthnv1.Group {
	return wire.Group(g.Row, g.MemberCount)
}

func groupUsers(c identity.Caller, names []string) ([]uuid.UUID, error) {
	users := make([]uuid.UUID, len(names))
	for i, name := range names {
		ids, err := named(c, resource.User, "users", name)
		if err != nil {
			return nil, err
		}
		users[i] = ids[0].UUID
	}
	return users, nil
}

func (s *GroupServer) CreateGroup(ctx context.Context, req *emailauthnv1.CreateGroupRequest) (*emailauthnv1.CreateGroupResponse, error) {
	if !req.HasGroup() {
		return nil, apierr.InvalidArgument("group is required")
	}
	caller := callerFrom(ctx)
	resp, _, err := createrequest.CreateOutside(ctx, s.Identities, requestCaller(caller), req, func() (*emailauthnv1.CreateGroupResponse, error) {
		g, err := s.Identities.CreateGroup(ctx, caller, securitylog.Actor{}, identity.NewGroupFields(req.GetGroup()))
		if err != nil {
			return nil, err
		}
		return emailauthnv1.CreateGroupResponse_builder{Group: wireGroup(g)}.Build(), nil
	})
	return resp, err
}

func (s *GroupServer) GetGroup(ctx context.Context, req *emailauthnv1.GetGroupRequest) (*emailauthnv1.GetGroupResponse, error) {
	caller := callerFrom(ctx)
	ids, err := named(caller, resource.Group, "name", req.GetName())
	if err != nil {
		return nil, err
	}
	g, err := s.Identities.GetGroup(ctx, caller, ids[0].UUID)
	if err != nil {
		return nil, err
	}
	return emailauthnv1.GetGroupResponse_builder{Group: wireGroup(g)}.Build(), nil
}

func (s *GroupServer) ListGroups(ctx context.Context, req *emailauthnv1.ListGroupsRequest) (*emailauthnv1.ListGroupsResponse, error) {
	groups, next, err := s.Identities.ListGroups(ctx, callerFrom(ctx), req.GetPageSize(), req.GetPageToken())
	if err != nil {
		return nil, err
	}
	wired := make([]*emailauthnv1.Group, len(groups))
	for i, g := range groups {
		wired[i] = wireGroup(g)
	}
	return emailauthnv1.ListGroupsResponse_builder{Groups: wired, NextPageToken: proto.String(next)}.Build(), nil
}

func (s *GroupServer) UpdateGroup(ctx context.Context, req *emailauthnv1.UpdateGroupRequest) (*emailauthnv1.UpdateGroupResponse, error) {
	caller := callerFrom(ctx)
	ids, err := named(caller, resource.Group, "group.name", req.GetGroup().GetName())
	if err != nil {
		return nil, err
	}
	fields, err := identity.GroupFieldsFromProto(req.GetGroup(), req.GetUpdateMask())
	if err != nil {
		return nil, err
	}
	g, err := s.Identities.UpdateGroup(ctx, caller, securitylog.Actor{}, ids[0].UUID, fields)
	if err != nil {
		return nil, err
	}
	return emailauthnv1.UpdateGroupResponse_builder{Group: wireGroup(g)}.Build(), nil
}

func (s *GroupServer) DeleteGroup(ctx context.Context, req *emailauthnv1.DeleteGroupRequest) (*emailauthnv1.DeleteGroupResponse, error) {
	caller := callerFrom(ctx)
	ids, err := named(caller, resource.Group, "name", req.GetName())
	if err != nil {
		return nil, err
	}
	if err := s.Identities.DeleteGroup(ctx, caller, securitylog.Actor{}, ids[0].UUID); err != nil {
		return nil, err
	}
	return &emailauthnv1.DeleteGroupResponse{}, nil
}

func (s *GroupServer) AddGroupMembers(ctx context.Context, req *emailauthnv1.AddGroupMembersRequest) (*emailauthnv1.AddGroupMembersResponse, error) {
	caller := callerFrom(ctx)
	ids, err := named(caller, resource.Group, "group", req.GetGroup())
	if err != nil {
		return nil, err
	}
	users, err := groupUsers(caller, req.GetUsers())
	if err != nil {
		return nil, err
	}
	g, err := s.Identities.AddGroupMembers(ctx, caller, securitylog.Actor{}, ids[0].UUID, users)
	if err != nil {
		return nil, err
	}
	return emailauthnv1.AddGroupMembersResponse_builder{Group: wireGroup(g)}.Build(), nil
}

func (s *GroupServer) RemoveGroupMembers(ctx context.Context, req *emailauthnv1.RemoveGroupMembersRequest) (*emailauthnv1.RemoveGroupMembersResponse, error) {
	caller := callerFrom(ctx)
	ids, err := named(caller, resource.Group, "group", req.GetGroup())
	if err != nil {
		return nil, err
	}
	users, err := groupUsers(caller, req.GetUsers())
	if err != nil {
		return nil, err
	}
	g, err := s.Identities.RemoveGroupMembers(ctx, caller, securitylog.Actor{}, ids[0].UUID, users)
	if err != nil {
		return nil, err
	}
	return emailauthnv1.RemoveGroupMembersResponse_builder{Group: wireGroup(g)}.Build(), nil
}
