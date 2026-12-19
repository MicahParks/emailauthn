package product

import (
	"context"

	"google.golang.org/protobuf/proto"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/v1/emailauthnv1connect"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/createrequest"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/rpc/field"
)

type UserServer struct {
	Identities *identity.Service
}

var _ emailauthnv1connect.UserServiceHandler = (*UserServer)(nil)

func (s *UserServer) GetUser(ctx context.Context, req *emailauthnv1.GetUserRequest) (*emailauthnv1.GetUserResponse, error) {
	caller := callerFrom(ctx)
	ids, err := named(caller, resource.User, "name", req.GetName())
	if err != nil {
		return nil, err
	}
	user, err := s.Identities.GetUser(ctx, caller, ids[0].UUID)
	if err != nil {
		return nil, err
	}
	out, err := userView(ctx, s.Identities, caller, user)
	if err != nil {
		return nil, err
	}
	return emailauthnv1.GetUserResponse_builder{User: out}.Build(), nil
}

func (s *UserServer) LookupUser(ctx context.Context, req *emailauthnv1.LookupUserRequest) (*emailauthnv1.LookupUserResponse, error) {
	if !req.HasKey() || (req.GetEmail() == "" && req.GetExternalId() == "") {
		return nil, apierr.InvalidArgument("key is required: an email or an external_id")
	}
	caller := callerFrom(ctx)
	user, err := s.Identities.LookupUser(ctx, caller, req.GetEmail(), req.GetExternalId())
	if err != nil {
		return nil, err
	}
	out, err := userView(ctx, s.Identities, caller, user)
	if err != nil {
		return nil, err
	}
	return emailauthnv1.LookupUserResponse_builder{User: out}.Build(), nil
}

func (s *UserServer) ListUsers(ctx context.Context, req *emailauthnv1.ListUsersRequest) (*emailauthnv1.ListUsersResponse, error) {
	caller := callerFrom(ctx)
	filter := identity.UserFilter{EmailContains: req.GetEmailContains()}
	var rows []sqlc.EndUser
	var next string
	var err error
	if req.GetGroup() != "" {
		ids, nameErr := named(caller, resource.Group, "group", req.GetGroup())
		if nameErr != nil {
			return nil, nameErr
		}
		rows, next, err = s.Identities.ListGroupMembers(ctx, caller, ids[0].UUID, req.GetPageSize(), req.GetPageToken(), filter)
	} else {
		rows, next, err = s.Identities.ListUsers(ctx, caller, req.GetPageSize(), req.GetPageToken(), filter)
	}
	if err != nil {
		return nil, err
	}
	users, err := s.Identities.UserViews(ctx, caller.Project.ID, rows...)
	if err != nil {
		return nil, err
	}
	return emailauthnv1.ListUsersResponse_builder{Users: users, NextPageToken: proto.String(next)}.Build(), nil
}

func (s *UserServer) CreateUser(ctx context.Context, req *emailauthnv1.CreateUserRequest) (*emailauthnv1.CreateUserResponse, error) {
	if !req.HasUser() {
		return nil, apierr.InvalidArgument("user is required")
	}
	fields, err := field.NewUser(req.GetUser())
	if err != nil {
		return nil, err
	}
	caller := callerFrom(ctx)
	groups, err := field.GroupIDs(caller.Project.ID, "groups", req.GetGroups())
	if err != nil {
		return nil, err
	}
	resp, _, err := createrequest.CreateOutside(ctx, s.Identities, requestCaller(caller), req, func() (*emailauthnv1.CreateUserResponse, error) {
		user, err := field.CreateUser(ctx, s.Identities, caller, req, fields, groups)
		if err != nil {
			return nil, err
		}
		out, err := userView(ctx, s.Identities, caller, user)
		if err != nil {
			return nil, err
		}
		return emailauthnv1.CreateUserResponse_builder{User: out}.Build(), nil
	})
	return resp, err
}

func (s *UserServer) UpdateUser(ctx context.Context, req *emailauthnv1.UpdateUserRequest) (*emailauthnv1.UpdateUserResponse, error) {
	caller := callerFrom(ctx)
	ids, err := named(caller, resource.User, "user.name", req.GetUser().GetName())
	if err != nil {
		return nil, err
	}
	fields, err := identity.FieldsFromUser(req.GetUser(), req.GetUpdateMask())
	if err != nil {
		return nil, err
	}
	user, err := s.Identities.UpdateUser(ctx, caller, ids[0].UUID, fields)
	if err != nil {
		return nil, err
	}
	out, err := userView(ctx, s.Identities, caller, user)
	if err != nil {
		return nil, err
	}
	return emailauthnv1.UpdateUserResponse_builder{User: out}.Build(), nil
}

func (s *UserServer) DeleteUser(ctx context.Context, req *emailauthnv1.DeleteUserRequest) (*emailauthnv1.DeleteUserResponse, error) {
	caller := callerFrom(ctx)
	ids, err := named(caller, resource.User, "name", req.GetName())
	if err != nil {
		return nil, err
	}
	deleteUser := s.Identities.DeleteUser
	if req.GetRedactEvents() {
		deleteUser = s.Identities.DeleteUserRedacting
	}
	if err := deleteUser(ctx, caller, ids[0].UUID); err != nil {
		return nil, err
	}
	return &emailauthnv1.DeleteUserResponse{}, nil
}

func userView(ctx context.Context, ids *identity.Service, c identity.Caller, user sqlc.EndUser) (*emailauthnv1.User, error) {
	out, err := ids.UserView(ctx, user)
	if err != nil {
		return nil, err
	}
	if c.User != nil {
		out.ClearMetadata()
	}
	return out, nil
}

func (s *UserServer) ImportUsers(ctx context.Context, req *emailauthnv1.ImportUsersRequest) (*emailauthnv1.ImportUsersResponse, error) {
	results, err := field.ImportUsers(ctx, s.Identities, callerFrom(ctx), req.GetUsers())
	if err != nil {
		return nil, err
	}
	return emailauthnv1.ImportUsersResponse_builder{Results: results}.Build(), nil
}
