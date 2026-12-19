package dashboard

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"connectrpc.com/connect/v2"

	dashboardv1 "github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1/dashboardv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/apikey"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/rpc/field"
	"github.com/MicahParks/emailauthn/internal/secret"
	"github.com/MicahParks/emailauthn/internal/securitylog"
	"github.com/MicahParks/emailauthn/internal/wire"
)

const (
	maxPersonalAccessTokens = 20
	maxTokenLifetime        = 366 * 24 * time.Hour
)

type PersonalAccessTokenServer struct {
	*Deps
}

var _ dashboardv1connect.PersonalAccessTokenServiceHandler = (*PersonalAccessTokenServer)(nil)

func (s *PersonalAccessTokenServer) CreatePersonalAccessToken(ctx context.Context, req *dashboardv1.CreatePersonalAccessTokenRequest) (*dashboardv1.CreatePersonalAccessTokenResponse, error) {
	principal := principalFrom(ctx)
	if principal.Agent != "" {
		return nil, apierr.PermissionDenied("a token cannot mint tokens: create a personal access token in the dashboard")
	}
	ids, err := resource.Parse(resource.Account, req.GetParent())
	if err != nil {
		return nil, apierr.InvalidArgument("parent: %v", err)
	}
	if ids[0].UUID != principal.Account.ID {
		return nil, apierr.PermissionDenied("a personal access token is created only for the signed-in account")
	}
	if err := s.requireRecent(ctx, principal); err != nil {
		return nil, err
	}
	t := req.GetPersonalAccessToken()
	name, err := field.RequiredDisplayName(t.GetDisplayName(), "personal_access_token.display_name")
	if err != nil {
		return nil, err
	}
	now := s.Identities.Now()
	params := sqlc.CreatePersonalAccessTokenParams{AccountID: principal.Account.ID, DisplayName: name, ReadOnly: t.GetReadOnly(), CreatedAt: now}
	if t.HasExpireTime() {
		expires := t.GetExpireTime().AsTime()
		if !expires.After(now) || expires.Sub(now) > maxTokenLifetime {
			return nil, apierr.InvalidArgument("the expiry must be in the future and at most a year ahead")
		}
		params.ExpiresAt = &expires
	}
	token, prefix := apikey.GeneratePersonalAccessToken()
	params.Prefix, params.SecretHash = prefix, secret.Hash(token)
	var created sqlc.PersonalAccessToken
	err = s.DB.Tx(ctx, func(q *sqlc.Queries) error {
		live, err := q.CountLivePersonalAccessTokens(ctx, sqlc.CountLivePersonalAccessTokensParams{AccountID: principal.Account.ID, Now: now})
		if err != nil {
			return fmt.Errorf("count personal access tokens: %w", err)
		}
		if live >= maxPersonalAccessTokens {
			return apierr.NewWithMetadata(connect.CodeResourceExhausted, emailauthnv1.ErrorReason_ERROR_REASON_LIMIT_REACHED,
				map[string]string{"limit": "personal_access_tokens", "max": strconv.Itoa(maxPersonalAccessTokens)},
				"at most %d personal access tokens: delete one first", maxPersonalAccessTokens)
		}
		created, err = q.CreatePersonalAccessToken(ctx, params)
		if err != nil {
			return fmt.Errorf("create personal access token: %w", err)
		}
		return securitylog.Write(ctx, q, securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_PERSONAL_TOKEN_CREATED,
			Origin: principal.Origin(),
			Target: PersonalAccessTokenTarget(created),
			Detail: map[string]any{"prefix": created.Prefix, "read_only": created.ReadOnly},
		})
	})
	if err != nil {
		return nil, err
	}
	return dashboardv1.CreatePersonalAccessTokenResponse_builder{PersonalAccessToken: wire.AdminPersonalAccessToken(created, token)}.Build(), nil
}

func (s *PersonalAccessTokenServer) requireRecent(ctx context.Context, principal Principal) error {
	caller, err := s.accountCaller(ctx, principal)
	if err != nil {
		return err
	}
	return s.Identities.RequireRecent(ctx, s.DB.Queries, caller)
}

func PersonalAccessTokenTarget(t sqlc.PersonalAccessToken) securitylog.Target {
	return securitylog.Target{Type: "personal_access_token", ID: &t.ID, Label: t.DisplayName, Resource: resource.Format(resource.PersonalAccessToken, t.AccountID, t.ID)}
}
