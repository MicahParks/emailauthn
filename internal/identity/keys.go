package identity

import (
	"context"
	"crypto"
	"encoding/json"
	"fmt"
	"time"
	"uuid"

	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/secret"
	"github.com/MicahParks/emailauthn/internal/signing"
)

const (
	SigningKeyPurpose = secret.PurposeSigningKey
	DefaultAlgorithm  = signing.RS256
	signingKeyLead    = 5 * time.Minute
	retireMargin      = 10 * time.Minute
)

type cachedKeys struct {
	active    signing.Key
	published map[string]crypto.PublicKey
	activates time.Time
	fetched   time.Time
}

func (s *Service) CreateSigningKey(ctx context.Context, q *sqlc.Queries, projectID uuid.UUID, alg signing.Algorithm) (sqlc.SigningKey, error) {
	return s.createSigningKey(ctx, q, projectID, alg, "active", s.now())
}

func (s *Service) RotateSigningKey(ctx context.Context, q *sqlc.Queries, projectID uuid.UUID, alg signing.Algorithm, tokenLifetime time.Duration) (sqlc.SigningKey, error) {
	now := s.now()
	if _, err := promoteSigningKey(ctx, q, projectID, now); err != nil {
		return sqlc.SigningKey{}, err
	}
	if err := q.DiscardPendingSigningKey(ctx, sqlc.DiscardPendingSigningKeyParams{ProjectID: projectID, RetireAt: &now}); err != nil {
		return sqlc.SigningKey{}, fmt.Errorf("discard pending signing key: %w", err)
	}
	activateAt := now.Add(signingKeyLead)
	retireAt := activateAt.Add(tokenLifetime + retireMargin)
	if err := q.ScheduleActiveSigningKeyRetirement(ctx, sqlc.ScheduleActiveSigningKeyRetirementParams{ProjectID: projectID, RetireAt: &retireAt}); err != nil {
		return sqlc.SigningKey{}, fmt.Errorf("schedule signing key retirement: %w", err)
	}
	return s.createSigningKey(ctx, q, projectID, alg, "pending", activateAt)
}

func (s *Service) PromoteSigningKey(ctx context.Context, projectID uuid.UUID) error {
	var promoted bool
	err := s.db.Tx(ctx, func(q *sqlc.Queries) error {
		var err error
		promoted, err = promoteSigningKey(ctx, q, projectID, s.now())
		return err
	})
	if err != nil {
		return err
	}
	if promoted {
		s.ForgetKeys(projectID)
	}
	return nil
}

func (s *Service) PromoteDueSigningKeys(ctx context.Context) (int64, error) {
	projects, err := s.db.ListProjectsWithDueSigningKeys(ctx, s.now())
	if err != nil {
		return 0, fmt.Errorf("list due signing keys: %w", err)
	}
	for _, projectID := range projects {
		if err := s.PromoteSigningKey(ctx, projectID); err != nil {
			return 0, err
		}
	}
	return int64(len(projects)), nil
}

func promoteSigningKey(ctx context.Context, q *sqlc.Queries, projectID uuid.UUID, now time.Time) (bool, error) {
	keys, err := q.LockCurrentSigningKeys(ctx, projectID)
	if err != nil {
		return false, fmt.Errorf("lock signing keys: %w", err)
	}
	var active, pending *sqlc.SigningKey
	for i := range keys {
		switch keys[i].State {
		case "active":
			active = &keys[i]
		case "pending":
			pending = &keys[i]
		}
	}
	if pending == nil || pending.ActivateAt.After(now) {
		return false, nil
	}
	if active != nil {
		if err := q.SetSigningKeyState(ctx, sqlc.SetSigningKeyStateParams{ID: active.ID, ProjectID: projectID, State: "retiring"}); err != nil {
			return false, fmt.Errorf("retire signing key: %w", err)
		}
	}
	if err := q.SetSigningKeyState(ctx, sqlc.SetSigningKeyStateParams{ID: pending.ID, ProjectID: projectID, State: "active"}); err != nil {
		return false, fmt.Errorf("activate signing key: %w", err)
	}
	return true, nil
}

func due(rows []sqlc.SigningKey, now time.Time) bool {
	for _, row := range rows {
		if row.State == "pending" && !row.ActivateAt.After(now) {
			return true
		}
	}
	return false
}

func (s *Service) createSigningKey(ctx context.Context, q *sqlc.Queries, projectID uuid.UUID, alg signing.Algorithm, state string, activateAt time.Time) (sqlc.SigningKey, error) {
	return CreateSigningKeyRow(ctx, q, s.keys, projectID, alg, state, activateAt)
}

func CreateSigningKeyRow(ctx context.Context, q *sqlc.Queries, keys *secret.Keyring, projectID uuid.UUID, alg signing.Algorithm, state string, activateAt time.Time) (sqlc.SigningKey, error) {
	id := uuid.NewV7()
	privateDER, publicJWK, err := signing.Generate(alg, id.String())
	if err != nil {
		return sqlc.SigningKey{}, err
	}
	sealed, err := keys.Seal(SigningKeyPurpose, privateDER)
	if err != nil {
		return sqlc.SigningKey{}, err
	}
	key, err := q.CreateSigningKey(ctx, sqlc.CreateSigningKeyParams{
		ID:                  id,
		ProjectID:           projectID,
		Algorithm:           string(alg),
		PublicJwk:           publicJWK,
		PrivateKeyEncrypted: sealed,
		State:               state,
		ActivateAt:          activateAt,
	})
	if err != nil {
		return sqlc.SigningKey{}, fmt.Errorf("store signing key: %w", err)
	}
	return key, nil
}

func (s *Service) ForgetKeys(projectID uuid.UUID) {
	s.keyMu.Lock()
	defer s.keyMu.Unlock()
	delete(s.keyCache, projectID)
}

func (s *Service) signingKeys(ctx context.Context, projectID uuid.UUID) (cachedKeys, error) {
	now := s.now()
	s.keyMu.Lock()
	cached, ok := s.keyCache[projectID]
	s.keyMu.Unlock()
	if ok && now.Sub(cached.fetched) < keyCacheTTL && (cached.activates.IsZero() || now.Before(cached.activates)) {
		return cached, nil
	}
	rows, err := s.db.ListPublishedSigningKeys(ctx, projectID)
	if err != nil {
		return cachedKeys{}, fmt.Errorf("list signing keys: %w", err)
	}
	if due(rows, now) {
		if err := s.PromoteSigningKey(ctx, projectID); err != nil {
			return cachedKeys{}, err
		}
		if rows, err = s.db.ListPublishedSigningKeys(ctx, projectID); err != nil {
			return cachedKeys{}, fmt.Errorf("list signing keys: %w", err)
		}
	}
	fresh := cachedKeys{published: map[string]crypto.PublicKey{}, fetched: now}
	for _, row := range rows {
		public, err := signing.ParsePublicJWK(row.PublicJwk)
		if err != nil {
			return cachedKeys{}, fmt.Errorf("signing key %s: %w", row.ID, err)
		}
		fresh.published[row.ID.String()] = public
		if row.State == "pending" {
			fresh.activates = row.ActivateAt
		}
		if row.State != "active" {
			continue
		}
		privateDER, err := s.keys.Open(SigningKeyPurpose, row.PrivateKeyEncrypted)
		if err != nil {
			return cachedKeys{}, fmt.Errorf("signing key %s: %w", row.ID, err)
		}
		fresh.active, err = signing.ParsePrivate(row.ID.String(), signing.Algorithm(row.Algorithm), privateDER)
		if err != nil {
			return cachedKeys{}, err
		}
	}
	if fresh.active.Signer == nil {
		return cachedKeys{}, fmt.Errorf("project %s has no active signing key", projectID)
	}
	s.keyMu.Lock()
	s.keyCache[projectID] = fresh
	s.keyMu.Unlock()
	return fresh, nil
}

func (s *Service) Sign(ctx context.Context, projectID uuid.UUID, typ string, claims map[string]any) (string, error) {
	keys, err := s.signingKeys(ctx, projectID)
	if err != nil {
		return "", err
	}
	return signing.Sign(keys.active, typ, claims)
}

func (s *Service) ActiveAlgorithm(ctx context.Context, projectID uuid.UUID) (signing.Algorithm, error) {
	keys, err := s.signingKeys(ctx, projectID)
	if err != nil {
		return "", err
	}
	return keys.active.Algorithm, nil
}

func (s *Service) JWKS(ctx context.Context, projectID uuid.UUID) ([]byte, error) {
	rows, err := s.db.ListPublishedSigningKeys(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("list signing keys: %w", err)
	}
	if len(rows) == 0 {
		if _, err := s.db.GetProject(ctx, projectID); postgres.IsNotFound(err) {
			return nil, err
		}
	}
	keys := make([]json.RawMessage, len(rows))
	for i, row := range rows {
		keys[i] = row.PublicJwk
	}
	return json.Marshal(struct {
		Keys []json.RawMessage `json:"keys"`
	}{Keys: keys})
}
