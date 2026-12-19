package reseal

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/secret"
	"github.com/MicahParks/emailauthn/internal/securitylog"
	"github.com/MicahParks/emailauthn/internal/signing"
	"github.com/MicahParks/emailauthn/internal/webhook"
)

func Forget(ctx context.Context, l *slog.Logger, db *postgres.DB, keys *secret.Keyring, keyID string) error {
	if keys.Holds(keyID) {
		return fmt.Errorf("encryption key %q is in EMAILAUTHN_ENCRYPTION_KEYS, so nothing it sealed is lost: restart, and the server re-seals it under the current key", keyID)
	}
	return db.Tx(ctx, func(q *sqlc.Queries) error {
		sessions, err := q.DeleteSessionsSealedWith(ctx, keyID)
		if err != nil {
			return fmt.Errorf("delete sessions: %w", err)
		}
		connections, err := q.DeleteOauthConnectionsSealedWith(ctx, keyID)
		if err != nil {
			return fmt.Errorf("delete agent connections: %w", err)
		}
		providers, err := q.DeleteEmailProvidersSealedWith(ctx, keyID)
		if err != nil {
			return fmt.Errorf("delete email providers: %w", err)
		}
		captchas, err := q.ClearCaptchaSecretsSealedWith(ctx, keyID)
		if err != nil {
			return fmt.Errorf("clear CAPTCHA secrets: %w", err)
		}
		endpoints, err := q.ListWebhookSecretsSealedWith(ctx, keyID)
		if err != nil {
			return fmt.Errorf("list webhook endpoints: %w", err)
		}
		for _, endpoint := range endpoints {
			sealed, err := keys.Seal(webhook.SecretPurpose, []byte(webhook.NewSecret()))
			if err != nil {
				return err
			}
			if _, err := q.ResealWebhookSecret(ctx, sqlc.ResealWebhookSecretParams{ID: endpoint.ID, Sealed: sealed, Previous: endpoint.SecretEncrypted}); err != nil {
				return fmt.Errorf("replace webhook secret: %w", err)
			}
		}
		passwords, err := q.DeletePasswordsSealedWith(ctx, keyID)
		if err != nil {
			return fmt.Errorf("delete passwords: %w", err)
		}
		totpFactors, err := q.DeleteTotpFactorsSealedWith(ctx, keyID)
		if err != nil {
			return fmt.Errorf("delete TOTP factors: %w", err)
		}
		socialProviders, err := q.ClearSocialProviderSecretsSealedWith(ctx, keyID)
		if err != nil {
			return fmt.Errorf("clear social provider secrets: %w", err)
		}
		signingKeys, err := q.DeleteSigningKeysSealedWith(ctx, keyID)
		if err != nil {
			return fmt.Errorf("delete signing keys: %w", err)
		}
		replaced := 0
		for _, key := range signingKeys {
			if key.State != "active" {
				continue
			}
			if _, err := identity.CreateSigningKeyRow(ctx, q, keys, key.ProjectID, signing.Algorithm(key.Algorithm), "active", time.Now()); err != nil {
				return fmt.Errorf("replace signing key: %w", err)
			}
			replaced++
		}
		if err := securitylog.Write(ctx, q, securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_ENCRYPTION_KEY_FORGOTTEN,
			Origin: securitylog.Origin{Source: securitylog.SourceSystem},
			Actor:  securitylog.Actor{Kind: securitylog.ActorSystem},
			Detail: map[string]any{
				"key_id":                          keyID,
				"sessions_deleted":                sessions,
				"agent_connections_deleted":       connections,
				"email_providers_deleted":         len(providers),
				"captcha_secrets_cleared":         len(captchas),
				"webhook_secrets_replaced":        len(endpoints),
				"signing_keys_deleted":            len(signingKeys),
				"signing_keys_replaced":           replaced,
				"passwords_deleted":               passwords,
				"totp_factors_deleted":            totpFactors,
				"social_provider_secrets_cleared": len(socialProviders),
			},
		}); err != nil {
			return err
		}
		l.WarnContext(ctx, "forgot an encryption key: what it sealed is deleted or replaced",
			"key", keyID,
			"sessions_deleted", sessions,
			"agent_connections_deleted", connections,
			"email_providers_deleted_in_projects", providers,
			"captcha_turned_off_in_projects", captchas,
			"webhook_secrets_replaced", endpointIDs(endpoints),
			"signing_keys_deleted", len(signingKeys),
			"signing_keys_replaced", replaced,
			"passwords_deleted", passwords,
			"totp_factors_deleted", totpFactors,
			"social_providers_disabled", len(socialProviders),
		)
		return nil
	})
}

func endpointIDs(endpoints []sqlc.ListWebhookSecretsSealedWithRow) []string {
	ids := make([]string, len(endpoints))
	for i, endpoint := range endpoints {
		ids[i] = endpoint.ID.String()
	}
	return ids
}
