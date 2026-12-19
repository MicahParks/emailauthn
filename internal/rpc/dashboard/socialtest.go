package dashboard

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/url"
	"uuid"

	"connectrpc.com/connect/v2"

	dashboardv1 "github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1/dashboardv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/identity/flow"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/secret"
	"github.com/MicahParks/emailauthn/internal/upstream"
	"github.com/MicahParks/emailauthn/internal/wire"
)

const unboundSize = 32

type SocialProviderTestServer struct {
	Deps     *Deps
	Upstream *upstream.Service
}

var _ dashboardv1connect.SocialProviderTestServiceHandler = (*SocialProviderTestServer)(nil)

func (s *SocialProviderTestServer) provider(ctx context.Context, pattern, name string) (Scope, []resource.ID, sqlc.SocialProvider, error) {
	scope, ids, err := s.Deps.projectNamed(ctx, pattern, name, Admin)
	if err != nil {
		return Scope{}, nil, sqlc.SocialProvider{}, err
	}
	row, err := s.Deps.DB.GetSocialProvider(ctx, sqlc.GetSocialProviderParams{ProjectID: scope.Project.ID, Slug: ids[1].Text})
	if postgres.IsNotFound(err) {
		return Scope{}, nil, sqlc.SocialProvider{}, apierr.NotFound("social provider %s does not exist", ids[1].Text)
	}
	if err != nil {
		return Scope{}, nil, sqlc.SocialProvider{}, fmt.Errorf("load social provider: %w", err)
	}
	return scope, ids, row, nil
}

func (s *SocialProviderTestServer) StartSocialProviderTest(ctx context.Context, req *dashboardv1.StartSocialProviderTestRequest) (*dashboardv1.StartSocialProviderTestResponse, error) {
	scope, _, row, err := s.provider(ctx, resource.SocialProvider, req.GetName())
	if err != nil {
		return nil, err
	}
	keys := s.Deps.Identities.Keys()
	p, err := upstream.Open(keys, row)
	if err != nil {
		return nil, err
	}
	if p.Settings, err = s.Upstream.Prepare(ctx, p); err != nil {
		if ie, ok := errors.AsType[*upstream.IssuerError](err); ok {
			return nil, apierr.New(connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_SOCIAL_ISSUER_INVALID, "%s", ie.Error())
		}
		if se, ok := errors.AsType[*upstream.SettingsError](err); ok {
			return nil, apierr.InvalidArgument("the provider's saved settings are not valid: %s", se.Error())
		}
		return nil, err
	}
	start, err := upstream.Begin(p, upstream.CallbackURI(s.Deps.Identities.Issuer(row.ProjectID), row.Slug))
	if err != nil {
		return nil, err
	}
	sealed, err := keys.Seal(secret.PurposeUpstreamFlow, start.Secrets.JSON())
	if err != nil {
		return nil, fmt.Errorf("seal the upstream secrets: %w", err)
	}
	id := uuid.NewV7()
	name := resource.Format(resource.SocialProviderTest, row.ProjectID, row.Slug, id)
	returnURI := s.Deps.Config.PublicURL + "/dashboard/projects/" + row.ProjectID.String() + "/social-providers?" + url.Values{"test": {name}}.Encode()
	now := s.Deps.Identities.Now()
	err = s.Deps.DB.Tx(ctx, func(q *sqlc.Queries) error {
		if settings := p.Settings.JSON(); !bytes.Equal(settings, row.Settings) {
			if _, err := q.RefreshSocialProviderSettings(ctx, sqlc.RefreshSocialProviderSettingsParams{
				ID:            row.ID,
				Settings:      settings,
				ReadUpdatedAt: row.UpdatedAt,
			}); err != nil {
				return fmt.Errorf("refresh the provider's discovery: %w", err)
			}
		}
		_, err := q.CreateSocialProviderTest(ctx, sqlc.CreateSocialProviderTestParams{
			ID:                   id,
			ProjectID:            scope.Project.ID,
			BrowserHash:          secret.Hash(secret.Token(unboundSize)),
			SocialProviderID:     &row.ID,
			UpstreamStateHash:    secret.Hash(start.State),
			UpstreamSecretSealed: sealed,
			UpstreamReturnUri:    returnURI,
			CreatedAt:            now,
			ExpiresAt:            now.Add(flow.Lifetime),
		})
		if err != nil {
			return fmt.Errorf("store the provider test: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return dashboardv1.StartSocialProviderTestResponse_builder{Test: &name, AuthorizationUri: &start.URL}.Build(), nil
}

func (s *SocialProviderTestServer) GetSocialProviderTestResult(ctx context.Context, req *dashboardv1.GetSocialProviderTestResultRequest) (*dashboardv1.GetSocialProviderTestResultResponse, error) {
	scope, ids, row, err := s.provider(ctx, resource.SocialProviderTest, req.GetName())
	if err != nil {
		return nil, err
	}
	test, err := s.Deps.DB.GetSocialProviderTest(ctx, sqlc.GetSocialProviderTestParams{ProjectID: scope.Project.ID, ID: ids[2].UUID, SocialProviderID: &row.ID})
	if postgres.IsNotFound(err) || (err == nil && !s.Deps.Identities.Now().Before(test.ExpiresAt)) {
		return nil, apierr.NotFound("%s does not exist or expired", req.GetName())
	}
	if err != nil {
		return nil, fmt.Errorf("load the provider test: %w", err)
	}
	return dashboardv1.GetSocialProviderTestResultResponse_builder{Test: wire.SocialProviderTest(req.GetName(), test)}.Build(), nil
}
