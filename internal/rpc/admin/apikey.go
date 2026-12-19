package admin

import (
	"context"
	"fmt"
	"time"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/apikey"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/rpc/field"
	"github.com/MicahParks/emailauthn/internal/secret"
	"github.com/MicahParks/emailauthn/internal/securitylog"
	"github.com/MicahParks/emailauthn/internal/wire"
)

type ApiKeyServer struct {
	adminv1connect.UnimplementedApiKeyServiceHandler
	Deps *Deps
}

var _ adminv1connect.ApiKeyServiceHandler = (*ApiKeyServer)(nil)

type newKey struct {
	kind        string
	displayName string
	expires     *time.Time
}

func (d *Deps) createApiKey(ctx context.Context, q *sqlc.Queries, scope Scope, k newKey) (sqlc.ApiKey, string, error) {
	key, prefix := apikey.Generate(k.kind)
	params := sqlc.CreateApiKeyParams{
		ProjectID:        scope.Project.ID,
		Kind:             k.kind,
		DisplayName:      k.displayName,
		Prefix:           prefix,
		SecretHash:       secret.Hash(key),
		CreatorAccountID: scope.Caller.AccountID(),
		Creator:          scope.Caller.Creator(),
		ExpiresAt:        k.expires,
	}
	if k.kind == apikey.Publishable {
		params.PublishableSecret = &key
	}
	created, err := q.CreateApiKey(ctx, params)
	if err != nil {
		return sqlc.ApiKey{}, "", fmt.Errorf("create API key: %w", err)
	}
	err = d.Record(ctx, q, scope, securitylog.Event{
		Type:   emailauthnv1.EventType_EVENT_TYPE_API_KEY_CREATED,
		Target: apiKeyTarget(created),
		Detail: map[string]any{"kind": k.kind, "prefix": created.Prefix},
	})
	return created, key, err
}

func (s *ApiKeyServer) CreateApiKey(ctx context.Context, req *adminv1.CreateApiKeyRequest) (*adminv1.CreateApiKeyResponse, error) {
	scope, _, err := s.Deps.Named(ctx, resource.Project, "parent", req.GetParent(), Developer, true)
	if err != nil {
		return nil, err
	}
	name, err := field.RequiredDisplayName(req.GetApiKey().GetDisplayName(), "api_key.display_name")
	if err != nil {
		return nil, err
	}
	k := newKey{kind: wire.EnumText(req.GetApiKey().GetKind()), displayName: name}
	if k.kind != apikey.Secret && k.kind != apikey.Publishable {
		return nil, apierr.InvalidArgument("api_key.kind is required: secret or publishable")
	}
	if req.GetApiKey().HasExpireTime() {
		expires := req.GetApiKey().GetExpireTime().AsTime()
		if !expires.After(s.Deps.Identities.Now()) {
			return nil, apierr.InvalidArgument("the expiry is in the past")
		}
		k.expires = &expires
	}
	resp, _, err := create(ctx, s.Deps, scope.Caller, req, func(q *sqlc.Queries) (*adminv1.CreateApiKeyResponse, error) {
		created, key, err := s.Deps.createApiKey(ctx, q, scope, k)
		if err != nil {
			return nil, err
		}
		return adminv1.CreateApiKeyResponse_builder{ApiKey: wire.AdminApiKey(created, key)}.Build(), nil
	})
	return resp, err
}

func (s *ApiKeyServer) GetApiKey(ctx context.Context, req *adminv1.GetApiKeyRequest) (*adminv1.GetApiKeyResponse, error) {
	scope, ids, err := s.Deps.Named(ctx, resource.ApiKey, "name", req.GetName(), Viewer, false)
	if err != nil {
		return nil, err
	}
	row, err := s.Deps.DB.GetApiKey(ctx, sqlc.GetApiKeyParams{ID: ids[1].UUID, ProjectID: scope.Project.ID})
	if postgres.IsNotFound(err) {
		return nil, apierr.NotFound("API key %s does not exist", ids[1].Text)
	}
	if err != nil {
		return nil, fmt.Errorf("load API key: %w", err)
	}
	return adminv1.GetApiKeyResponse_builder{ApiKey: wire.AdminApiKey(row, "")}.Build(), nil
}

func (s *ApiKeyServer) ListApiKeys(ctx context.Context, req *adminv1.ListApiKeysRequest) (*adminv1.ListApiKeysResponse, error) {
	scope, _, err := s.Deps.Named(ctx, resource.Project, "parent", req.GetParent(), Viewer, false)
	if err != nil {
		return nil, err
	}
	rows, err := s.Deps.DB.ListApiKeys(ctx, sqlc.ListApiKeysParams{ProjectID: scope.Project.ID, ShowRevoked: req.GetShowRevoked()})
	if err != nil {
		return nil, fmt.Errorf("list API keys: %w", err)
	}
	keys := make([]*adminv1.ApiKey, len(rows))
	for i, row := range rows {
		keys[i] = wire.AdminApiKey(row, "")
	}
	return adminv1.ListApiKeysResponse_builder{ApiKeys: keys}.Build(), nil
}

func (s *ApiKeyServer) UpdateApiKey(ctx context.Context, req *adminv1.UpdateApiKeyRequest) (*adminv1.UpdateApiKeyResponse, error) {
	scope, ids, err := s.Deps.Named(ctx, resource.ApiKey, "api_key.name", req.GetApiKey().GetName(), Developer, true)
	if err != nil {
		return nil, err
	}
	paths := req.GetUpdateMask().GetPaths()
	if err := field.RequireMask(paths, "display_name"); err != nil {
		return nil, err
	}
	name, err := field.RequiredDisplayName(req.GetApiKey().GetDisplayName(), "api_key.display_name")
	if err != nil {
		return nil, err
	}
	var updated sqlc.ApiKey
	err = s.Deps.DB.Tx(ctx, func(q *sqlc.Queries) error {
		var err error
		updated, err = q.UpdateApiKeyDisplayName(ctx, sqlc.UpdateApiKeyDisplayNameParams{ID: ids[1].UUID, ProjectID: scope.Project.ID, DisplayName: name})
		if postgres.IsNotFound(err) {
			return apierr.NotFound("API key %s does not exist", ids[1].Text)
		}
		if err != nil {
			return fmt.Errorf("update API key: %w", err)
		}
		return s.Deps.Record(ctx, q, scope, securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_API_KEY_UPDATED,
			Target: apiKeyTarget(updated),
			Detail: map[string]any{"fields": paths, "prefix": updated.Prefix},
		})
	})
	if err != nil {
		return nil, err
	}
	return adminv1.UpdateApiKeyResponse_builder{ApiKey: wire.AdminApiKey(updated, "")}.Build(), nil
}

func (s *ApiKeyServer) RevokeApiKey(ctx context.Context, req *adminv1.RevokeApiKeyRequest) (*adminv1.RevokeApiKeyResponse, error) {
	scope, ids, err := s.Deps.Named(ctx, resource.ApiKey, "name", req.GetName(), Developer, true)
	if err != nil {
		return nil, err
	}
	var revoked sqlc.ApiKey
	err = s.Deps.DB.Tx(ctx, func(q *sqlc.Queries) error {
		var err error
		revoked, err = q.RevokeApiKey(ctx, sqlc.RevokeApiKeyParams{ID: ids[1].UUID, ProjectID: scope.Project.ID})
		if postgres.IsNotFound(err) {
			return apierr.NotFound("API key %s does not exist", ids[1].Text)
		}
		if err != nil {
			return fmt.Errorf("revoke API key: %w", err)
		}
		return s.Deps.Record(ctx, q, scope, securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_API_KEY_REVOKED,
			Target: apiKeyTarget(revoked),
			Detail: map[string]any{"kind": revoked.Kind, "prefix": revoked.Prefix},
		})
	})
	if err != nil {
		return nil, err
	}
	return adminv1.RevokeApiKeyResponse_builder{ApiKey: wire.AdminApiKey(revoked, "")}.Build(), nil
}

func apiKeyTarget(k sqlc.ApiKey) securitylog.Target {
	return securitylog.Target{Type: "api_key", ID: &k.ID, Label: k.DisplayName, Resource: resource.Format(resource.ApiKey, k.ProjectID, k.ID)}
}
