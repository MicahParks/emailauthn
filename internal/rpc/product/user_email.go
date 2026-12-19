package product

import (
	"context"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/v1/emailauthnv1connect"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/wire"
)

type UserEmailServer struct {
	Identities *identity.Service
}

var _ emailauthnv1connect.UserEmailServiceHandler = (*UserEmailServer)(nil)

func (s *UserEmailServer) ListUserEmails(ctx context.Context, req *emailauthnv1.ListUserEmailsRequest) (*emailauthnv1.ListUserEmailsResponse, error) {
	caller := callerFrom(ctx)
	ids, err := named(caller, resource.User, "parent", req.GetParent())
	if err != nil {
		return nil, err
	}
	rows, err := s.Identities.ListUserEmails(ctx, caller, ids[0].UUID)
	if err != nil {
		return nil, err
	}
	out := make([]*emailauthnv1.UserEmail, len(rows))
	for i, row := range rows {
		out[i] = wire.UserEmail(row)
	}
	return emailauthnv1.ListUserEmailsResponse_builder{UserEmails: out}.Build(), nil
}

func (s *UserEmailServer) CreateUserEmail(ctx context.Context, req *emailauthnv1.CreateUserEmailRequest) (*emailauthnv1.CreateUserEmailResponse, error) {
	caller := callerFrom(ctx)
	ids, err := named(caller, resource.User, "parent", req.GetParent())
	if err != nil {
		return nil, err
	}
	row, err := s.Identities.CreateUserEmail(ctx, caller, ids[0].UUID, req.GetAddress(), req.GetPrimary())
	if err != nil {
		return nil, err
	}
	return emailauthnv1.CreateUserEmailResponse_builder{UserEmail: wire.UserEmail(row)}.Build(), nil
}

func (s *UserEmailServer) ChangeUserEmail(ctx context.Context, req *emailauthnv1.ChangeUserEmailRequest) (*emailauthnv1.ChangeUserEmailResponse, error) {
	caller := callerFrom(ctx)
	ids, err := named(caller, resource.User, "user", req.GetUser())
	if err != nil {
		return nil, err
	}
	row, err := s.Identities.ChangeUserEmail(ctx, caller, ids[0].UUID, req.GetAddress())
	if err != nil {
		return nil, err
	}
	return emailauthnv1.ChangeUserEmailResponse_builder{UserEmail: wire.UserEmail(row)}.Build(), nil
}

func (s *UserEmailServer) DeleteUserEmail(ctx context.Context, req *emailauthnv1.DeleteUserEmailRequest) (*emailauthnv1.DeleteUserEmailResponse, error) {
	caller := callerFrom(ctx)
	ids, err := named(caller, resource.UserEmail, "name", req.GetName())
	if err != nil {
		return nil, err
	}
	if err := s.Identities.RequireRecent(ctx, s.Identities.DB().Queries, caller); err != nil {
		return nil, err
	}
	if err := s.Identities.DeleteUserEmail(ctx, caller, ids[0].UUID, ids[1].UUID); err != nil {
		return nil, err
	}
	return &emailauthnv1.DeleteUserEmailResponse{}, nil
}

func (s *UserEmailServer) SetPrimaryUserEmail(ctx context.Context, req *emailauthnv1.SetPrimaryUserEmailRequest) (*emailauthnv1.SetPrimaryUserEmailResponse, error) {
	caller := callerFrom(ctx)
	ids, err := named(caller, resource.UserEmail, "name", req.GetName())
	if err != nil {
		return nil, err
	}
	if err := s.Identities.RequireRecent(ctx, s.Identities.DB().Queries, caller); err != nil {
		return nil, err
	}
	row, err := s.Identities.SetPrimaryUserEmail(ctx, caller, ids[0].UUID, ids[1].UUID)
	if err != nil {
		return nil, err
	}
	return emailauthnv1.SetPrimaryUserEmailResponse_builder{UserEmail: wire.UserEmail(row)}.Build(), nil
}
