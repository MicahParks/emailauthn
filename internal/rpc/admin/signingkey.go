package admin

import (
	"context"
	"fmt"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/securitylog"
	"github.com/MicahParks/emailauthn/internal/signing"
	"github.com/MicahParks/emailauthn/internal/wire"
)

type SigningKeyServer struct {
	adminv1connect.UnimplementedSigningKeyServiceHandler
	Deps *Deps
}

var _ adminv1connect.SigningKeyServiceHandler = (*SigningKeyServer)(nil)

func (s *SigningKeyServer) ListSigningKeys(ctx context.Context, req *adminv1.ListSigningKeysRequest) (*adminv1.ListSigningKeysResponse, error) {
	scope, _, err := s.Deps.Named(ctx, resource.Project, "parent", req.GetParent(), Viewer, false)
	if err != nil {
		return nil, err
	}
	if err := s.Deps.Identities.PromoteSigningKey(ctx, scope.Project.ID); err != nil {
		return nil, err
	}
	rows, err := s.Deps.DB.ListSigningKeys(ctx, scope.Project.ID)
	if err != nil {
		return nil, fmt.Errorf("list signing keys: %w", err)
	}
	keys := make([]*adminv1.SigningKey, len(rows))
	for i, row := range rows {
		keys[i] = wire.AdminSigningKey(row)
	}
	return adminv1.ListSigningKeysResponse_builder{SigningKeys: keys}.Build(), nil
}

func (s *SigningKeyServer) RotateSigningKey(ctx context.Context, req *adminv1.RotateSigningKeyRequest) (*adminv1.RotateSigningKeyResponse, error) {
	scope, _, err := s.Deps.Named(ctx, resource.Project, "parent", req.GetParent(), Admin, true)
	if err != nil {
		return nil, err
	}
	var algorithm signing.Algorithm
	switch req.GetAlgorithm() {
	case adminv1.SigningKeyAlgorithm_SIGNING_KEY_ALGORITHM_RS256:
		algorithm = signing.RS256
	case adminv1.SigningKeyAlgorithm_SIGNING_KEY_ALGORITHM_ES256:
		algorithm = signing.ES256
	case adminv1.SigningKeyAlgorithm_SIGNING_KEY_ALGORITHM_EDDSA:
		algorithm = signing.EdDSA
	case adminv1.SigningKeyAlgorithm_SIGNING_KEY_ALGORITHM_UNSPECIFIED:
		algorithm, err = s.Deps.Identities.ActiveAlgorithm(ctx, scope.Project.ID)
		if err != nil {
			return nil, err
		}
	default:
		return nil, apierr.InvalidArgument("algorithm must be RS256, ES256, or EDDSA")
	}
	var created sqlc.SigningKey
	err = s.Deps.DB.Tx(ctx, func(q *sqlc.Queries) error {
		var err error
		created, err = s.Deps.Identities.RotateSigningKey(ctx, q, scope.Project.ID, algorithm, scope.Project.AccessTokenLifetime)
		if err != nil {
			return err
		}
		return s.Deps.Record(ctx, q, scope, securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_SIGNING_KEY_ROTATED,
			Target: securitylog.Target{Type: "signing_key", ID: &created.ID, Resource: resource.Format(resource.SigningKey, scope.Project.ID, created.ID)},
			Detail: map[string]any{"algorithm": string(algorithm)},
		})
	})
	if err != nil {
		return nil, err
	}
	s.Deps.Identities.ForgetKeys(scope.Project.ID)
	return adminv1.RotateSigningKeyResponse_builder{SigningKey: wire.AdminSigningKey(created)}.Build(), nil
}
