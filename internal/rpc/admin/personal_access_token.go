package admin

import (
	"context"
	"fmt"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/rpc/dashboard"
	"github.com/MicahParks/emailauthn/internal/securitylog"
	"github.com/MicahParks/emailauthn/internal/wire"
)

type PersonalAccessTokenServer struct {
	adminv1connect.UnimplementedPersonalAccessTokenServiceHandler
	Deps *Deps
}

var _ adminv1connect.PersonalAccessTokenServiceHandler = (*PersonalAccessTokenServer)(nil)

func (d *Deps) account(ctx context.Context, pattern, field, name string, write bool) (Caller, []resource.ID, error) {
	ids, err := resource.Parse(pattern, name)
	if err != nil {
		return Caller{}, nil, apierr.InvalidArgument("%s: %v", field, err)
	}
	caller, err := d.Caller(ctx)
	if err != nil {
		return Caller{}, nil, err
	}
	if caller.Kind == securitylog.ActorBootstrapToken || caller.Account.ID != ids[0].UUID {
		if !caller.InstanceAdmin() {
			return Caller{}, nil, apierr.NotFound("account %s does not exist", ids[0].Text)
		}
		if _, err := d.DB.GetAccount(ctx, ids[0].UUID); postgres.IsNotFound(err) {
			return Caller{}, nil, apierr.NotFound("account %s does not exist", ids[0].Text)
		} else if err != nil {
			return Caller{}, nil, fmt.Errorf("load account: %w", err)
		}
	}
	if write {
		if err := caller.writable(); err != nil {
			return Caller{}, nil, err
		}
	}
	return caller, ids, nil
}

func (s *PersonalAccessTokenServer) ListPersonalAccessTokens(ctx context.Context, req *adminv1.ListPersonalAccessTokensRequest) (*adminv1.ListPersonalAccessTokensResponse, error) {
	_, ids, err := s.Deps.account(ctx, resource.Account, "parent", req.GetParent(), false)
	if err != nil {
		return nil, err
	}
	rows, err := s.Deps.DB.ListPersonalAccessTokens(ctx, ids[0].UUID)
	if err != nil {
		return nil, fmt.Errorf("list personal access tokens: %w", err)
	}
	tokens := make([]*adminv1.PersonalAccessToken, len(rows))
	for i, row := range rows {
		tokens[i] = wire.AdminPersonalAccessToken(row, "")
	}
	return adminv1.ListPersonalAccessTokensResponse_builder{PersonalAccessTokens: tokens}.Build(), nil
}

func (s *PersonalAccessTokenServer) DeletePersonalAccessToken(ctx context.Context, req *adminv1.DeletePersonalAccessTokenRequest) (*adminv1.DeletePersonalAccessTokenResponse, error) {
	caller, ids, err := s.Deps.account(ctx, resource.PersonalAccessToken, "name", req.GetName(), true)
	if err != nil {
		return nil, err
	}
	err = s.Deps.DB.Tx(ctx, func(q *sqlc.Queries) error {
		revoked, err := q.RevokePersonalAccessToken(ctx, sqlc.RevokePersonalAccessTokenParams{ID: ids[1].UUID, AccountID: ids[0].UUID, Now: s.Deps.Identities.Now()})
		if postgres.IsNotFound(err) {
			return apierr.NotFound("personal access token %s does not exist", ids[1].Text)
		}
		if err != nil {
			return fmt.Errorf("revoke personal access token: %w", err)
		}
		return s.Deps.RecordInstance(ctx, q, caller, securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_PERSONAL_TOKEN_REVOKED,
			Target: dashboard.PersonalAccessTokenTarget(revoked),
			Detail: map[string]any{"prefix": revoked.Prefix},
		})
	})
	if err != nil {
		return nil, err
	}
	return &adminv1.DeletePersonalAccessTokenResponse{}, nil
}
