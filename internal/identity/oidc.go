package identity

import (
	"context"
	"crypto"
	"fmt"
	"uuid"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/postgres"
)

type RefreshTokenInfo struct {
	Session sqlc.Session
	User    sqlc.EndUser
	Active  bool
}

func (s *Service) VerificationKeys(ctx context.Context, projectID uuid.UUID) (func(kid string) (crypto.PublicKey, bool), error) {
	keys, err := s.signingKeys(ctx, projectID)
	if err != nil {
		return nil, err
	}
	return func(kid string) (crypto.PublicKey, bool) {
		key, ok := keys.published[kid]
		return key, ok
	}, nil
}

func (s *Service) RevokeClientRefreshToken(ctx context.Context, c Caller, token string, clientID uuid.UUID) (bool, error) {
	revoked := false
	err := s.db.Tx(ctx, func(q *sqlc.Queries) error {
		session, _, _, err := s.lockSessionByRefreshToken(ctx, q, c.Project, token)
		if apierr.ReasonOf(err) != emailauthnv1.ErrorReason_ERROR_REASON_UNSPECIFIED {
			return nil
		}
		if err != nil {
			return err
		}
		if session.OidcClientID == nil || *session.OidcClientID != clientID || session.RevokedAt != nil {
			return nil
		}
		_, err = s.Revoke(ctx, q, c, session, CauseSignOut)
		revoked = err == nil
		return err
	})
	return revoked, err
}

func (s *Service) RevokeCodeSession(ctx context.Context, c Caller, sessionID uuid.UUID) error {
	return s.db.Tx(ctx, func(q *sqlc.Queries) error {
		session, err := q.GetSessionForUpdate(ctx, sessionID)
		if postgres.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("load session: %w", err)
		}
		if session.ProjectID != c.Project.ID {
			return nil
		}
		_, err = s.Revoke(ctx, q, c, session, CauseReuse)
		return err
	})
}

func (s *Service) InspectRefreshToken(ctx context.Context, c Caller, token string, clientID uuid.UUID) (RefreshTokenInfo, bool, error) {
	session, _, counter, err := s.sessionByRefreshToken(ctx, c.Project, token, func(ctx context.Context, id uuid.UUID) (sqlc.Session, error) {
		return s.db.GetSession(ctx, sqlc.GetSessionParams{ProjectID: c.Project.ID, ID: id})
	})
	if err != nil || session.OidcClientID == nil || *session.OidcClientID != clientID {
		return RefreshTokenInfo{}, false, nil
	}
	user, err := s.db.GetEndUser(ctx, sqlc.GetEndUserParams{ProjectID: c.Project.ID, ID: session.EndUserID})
	if err != nil {
		return RefreshTokenInfo{}, false, fmt.Errorf("load session user: %w", err)
	}
	current := uint32(session.RefreshCounter)
	fresh := counter == current || (counter+1 == current && s.now().Sub(session.RefreshedAt) <= refreshGrace)
	active := fresh && user.BlockedAt == nil && s.sessionActive(c.Project, session) == nil
	return RefreshTokenInfo{Session: session, User: user, Active: active}, true, nil
}
