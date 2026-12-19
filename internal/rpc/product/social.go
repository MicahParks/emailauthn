package product

import (
	"context"
	"fmt"

	"connectrpc.com/connect/v2"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/v1/emailauthnv1connect"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/identity/flow"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/wire"
)

type SocialIdentityServer struct {
	Identities *identity.Service
}

var _ emailauthnv1connect.SocialIdentityServiceHandler = (*SocialIdentityServer)(nil)

func (s *SocialIdentityServer) ListSocialIdentities(ctx context.Context, req *emailauthnv1.ListSocialIdentitiesRequest) (*emailauthnv1.ListSocialIdentitiesResponse, error) {
	caller := callerFrom(ctx)
	ids, err := named(caller, resource.User, "parent", req.GetParent())
	if err != nil {
		return nil, err
	}
	user, err := s.Identities.GetUser(ctx, caller, ids[0].UUID)
	if err != nil {
		return nil, err
	}
	rows, err := s.Identities.DB().ListUserSocialIdentities(ctx, sqlc.ListUserSocialIdentitiesParams{ProjectID: caller.Project.ID, UserID: user.ID})
	if err != nil {
		return nil, fmt.Errorf("list social identities: %w", err)
	}
	out := make([]*emailauthnv1.SocialIdentity, len(rows))
	for i, row := range rows {
		out[i] = wire.SocialIdentity(row.SocialIdentity, row.Slug, row.Kind)
	}
	return emailauthnv1.ListSocialIdentitiesResponse_builder{SocialIdentities: out}.Build(), nil
}

func (s *SocialIdentityServer) DeleteSocialIdentity(ctx context.Context, req *emailauthnv1.DeleteSocialIdentityRequest) (*emailauthnv1.DeleteSocialIdentityResponse, error) {
	caller := callerFrom(ctx)
	ids, err := named(caller, resource.SocialIdentity, "name", req.GetName())
	if err != nil {
		return nil, err
	}
	userID, identityID := ids[0].UUID, ids[1].UUID
	if !caller.MayName(userID) {
		return nil, apierr.NotFound("%s does not exist", req.GetName())
	}
	if req.GetForce() && !caller.Trusted {
		return nil, apierr.New(connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_SECRET_KEY_REQUIRED, "force needs a secret key")
	}
	if err := s.Identities.RequireRecent(ctx, s.Identities.DB().Queries, caller); err != nil {
		return nil, err
	}
	var notice *identity.Outbound
	err = s.Identities.DB().Tx(ctx, func(q *sqlc.Queries) error {
		user, err := identity.LockUser(ctx, q, caller, userID)
		if connect.CodeOf(err) == connect.CodeNotFound {
			return apierr.NotFound("%s does not exist", req.GetName())
		}
		if err != nil {
			return err
		}
		row, err := q.GetUserSocialIdentity(ctx, sqlc.GetUserSocialIdentityParams{ProjectID: caller.Project.ID, UserID: userID, ID: identityID})
		if postgres.IsNotFound(err) {
			return apierr.NotFound("%s does not exist", req.GetName())
		}
		if err != nil {
			return fmt.Errorf("load social identity: %w", err)
		}
		if !req.GetForce() {
			policy, err := s.Identities.Policy(ctx, q, caller.Project.ID)
			if err != nil {
				return err
			}
			if err := identity.RequireWayIn(ctx, q, policy, userID, identity.Removing{Identity: identityID}); err != nil {
				return err
			}
		}
		notice, err = flow.UnlinkSocial(ctx, s.Identities, q, caller, sqlc.ListUserSocialIdentitiesRow(row), identity.Removal{User: user, Force: req.GetForce()})
		return err
	})
	if err != nil {
		return nil, err
	}
	s.Identities.SendNotices(ctx, notice)
	return &emailauthnv1.DeleteSocialIdentityResponse{}, nil
}
