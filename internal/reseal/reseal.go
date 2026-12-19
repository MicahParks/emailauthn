package reseal

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"uuid"

	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/abuse"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/oauth"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/secret"
	"github.com/MicahParks/emailauthn/internal/webhook"
)

const (
	batchSize  = 200
	localKeyID = "local"
)

type row struct {
	id     uuid.UUID
	sealed []byte
}

type column struct {
	place   string
	purpose string
	list    func(ctx context.Context, db *postgres.DB, keyID string) ([]row, error)
	update  func(ctx context.Context, db *postgres.DB, id uuid.UUID, sealed, previous []byte) (int64, error)
}

func rows[T any](found []T, err error, split func(T) row) ([]row, error) {
	out := make([]row, len(found))
	for i, f := range found {
		out[i] = split(f)
	}
	return out, err
}

var columns = []column{
	{
		place: "signing_key.private_key_encrypted", purpose: identity.SigningKeyPurpose,
		list: func(ctx context.Context, db *postgres.DB, keyID string) ([]row, error) {
			found, err := db.ListSigningKeysSealedWithout(ctx, sqlc.ListSigningKeysSealedWithoutParams{KeyID: keyID, RowLimit: batchSize})
			return rows(found, err, func(r sqlc.ListSigningKeysSealedWithoutRow) row { return row{r.ID, r.Sealed} })
		},
		update: func(ctx context.Context, db *postgres.DB, id uuid.UUID, sealed, previous []byte) (int64, error) {
			return db.ResealSigningKey(ctx, sqlc.ResealSigningKeyParams{ID: id, Sealed: sealed, Previous: previous})
		},
	},
	{
		place: "email_provider.config_encrypted", purpose: identity.ProviderPurpose,
		list: func(ctx context.Context, db *postgres.DB, keyID string) ([]row, error) {
			found, err := db.ListEmailProvidersSealedWithout(ctx, sqlc.ListEmailProvidersSealedWithoutParams{KeyID: keyID, RowLimit: batchSize})
			return rows(found, err, func(r sqlc.ListEmailProvidersSealedWithoutRow) row { return row{r.ID, r.Sealed} })
		},
		update: func(ctx context.Context, db *postgres.DB, id uuid.UUID, sealed, previous []byte) (int64, error) {
			return db.ResealEmailProvider(ctx, sqlc.ResealEmailProviderParams{ID: id, Sealed: sealed, Previous: previous})
		},
	},
	{
		place: "abuse_rules.captcha_secret_encrypted", purpose: abuse.CaptchaPurpose,
		list: func(ctx context.Context, db *postgres.DB, keyID string) ([]row, error) {
			found, err := db.ListCaptchaSecretsSealedWithout(ctx, sqlc.ListCaptchaSecretsSealedWithoutParams{KeyID: keyID, RowLimit: batchSize})
			return rows(found, err, func(r sqlc.ListCaptchaSecretsSealedWithoutRow) row { return row{r.ID, r.Sealed} })
		},
		update: func(ctx context.Context, db *postgres.DB, id uuid.UUID, sealed, previous []byte) (int64, error) {
			return db.ResealCaptchaSecret(ctx, sqlc.ResealCaptchaSecretParams{ID: id, Sealed: sealed, Previous: previous})
		},
	},
	{
		place: "session.refresh_seed_encrypted", purpose: identity.RefreshSeedPurpose,
		list: func(ctx context.Context, db *postgres.DB, keyID string) ([]row, error) {
			found, err := db.ListRefreshSeedsSealedWithout(ctx, sqlc.ListRefreshSeedsSealedWithoutParams{KeyID: keyID, RowLimit: batchSize})
			return rows(found, err, func(r sqlc.ListRefreshSeedsSealedWithoutRow) row { return row{r.ID, r.Sealed} })
		},
		update: func(ctx context.Context, db *postgres.DB, id uuid.UUID, sealed, previous []byte) (int64, error) {
			return db.ResealRefreshSeed(ctx, sqlc.ResealRefreshSeedParams{ID: id, Sealed: sealed, Previous: previous})
		},
	},
	{
		place: "webhook_endpoint.secret_encrypted", purpose: webhook.SecretPurpose,
		list: func(ctx context.Context, db *postgres.DB, keyID string) ([]row, error) {
			found, err := db.ListWebhookSecretsSealedWithout(ctx, sqlc.ListWebhookSecretsSealedWithoutParams{KeyID: keyID, RowLimit: batchSize})
			return rows(found, err, func(r sqlc.ListWebhookSecretsSealedWithoutRow) row { return row{r.ID, r.Sealed} })
		},
		update: func(ctx context.Context, db *postgres.DB, id uuid.UUID, sealed, previous []byte) (int64, error) {
			return db.ResealWebhookSecret(ctx, sqlc.ResealWebhookSecretParams{ID: id, Sealed: sealed, Previous: previous})
		},
	},
	{
		place: "oauth_connection.seed_encrypted", purpose: oauth.SeedPurpose,
		list: func(ctx context.Context, db *postgres.DB, keyID string) ([]row, error) {
			found, err := db.ListOauthSeedsSealedWithout(ctx, sqlc.ListOauthSeedsSealedWithoutParams{KeyID: keyID, RowLimit: batchSize})
			return rows(found, err, func(r sqlc.ListOauthSeedsSealedWithoutRow) row { return row{r.ID, r.Sealed} })
		},
		update: func(ctx context.Context, db *postgres.DB, id uuid.UUID, sealed, previous []byte) (int64, error) {
			return db.ResealOauthSeed(ctx, sqlc.ResealOauthSeedParams{ID: id, Sealed: sealed, Previous: previous})
		},
	},
	{
		place: "password_credential.hash_sealed", purpose: secret.PurposePasswordHash,
		list: func(ctx context.Context, db *postgres.DB, keyID string) ([]row, error) {
			found, err := db.ListPasswordHashesSealedWithout(ctx, sqlc.ListPasswordHashesSealedWithoutParams{KeyID: keyID, RowLimit: batchSize})
			return rows(found, err, func(r sqlc.ListPasswordHashesSealedWithoutRow) row { return row{r.ID, r.Sealed} })
		},
		update: func(ctx context.Context, db *postgres.DB, id uuid.UUID, sealed, previous []byte) (int64, error) {
			return db.ResealPasswordHash(ctx, sqlc.ResealPasswordHashParams{ID: id, Sealed: sealed, Previous: previous})
		},
	},
	{
		place: "totp_factor.secret_sealed", purpose: secret.PurposeTotpSecret,
		list: func(ctx context.Context, db *postgres.DB, keyID string) ([]row, error) {
			found, err := db.ListTotpSecretsSealedWithout(ctx, sqlc.ListTotpSecretsSealedWithoutParams{KeyID: keyID, RowLimit: batchSize})
			return rows(found, err, func(r sqlc.ListTotpSecretsSealedWithoutRow) row { return row{r.ID, r.Sealed} })
		},
		update: func(ctx context.Context, db *postgres.DB, id uuid.UUID, sealed, previous []byte) (int64, error) {
			return db.ResealTotpSecret(ctx, sqlc.ResealTotpSecretParams{ID: id, Sealed: sealed, Previous: previous})
		},
	},
	{
		place: "social_provider.secret_sealed", purpose: secret.PurposeSocialProviderSecret,
		list: func(ctx context.Context, db *postgres.DB, keyID string) ([]row, error) {
			found, err := db.ListSocialProviderSecretsSealedWithout(ctx, sqlc.ListSocialProviderSecretsSealedWithoutParams{KeyID: keyID, RowLimit: batchSize})
			return rows(found, err, func(r sqlc.ListSocialProviderSecretsSealedWithoutRow) row { return row{r.ID, r.Sealed} })
		},
		update: func(ctx context.Context, db *postgres.DB, id uuid.UUID, sealed, previous []byte) (int64, error) {
			return db.ResealSocialProviderSecret(ctx, sqlc.ResealSocialProviderSecretParams{ID: id, Sealed: sealed, Previous: previous})
		},
	},
}

func sealedBy(c sqlc.CountSealedValuesByKeyRow) string {
	return fmt.Sprintf("%d in %s by key %q", c.Total, c.Place, c.KeyID)
}

func Check(ctx context.Context, db *postgres.DB, keys *secret.Keyring) (map[string]int64, error) {
	counts, err := db.CountSealedValuesByKey(ctx)
	if err != nil {
		return nil, fmt.Errorf("count sealed values: %w", err)
	}
	byKey := map[string]int64{}
	var missing []string
	local := false
	for _, c := range counts {
		byKey[c.KeyID] += c.Total
		if !keys.Holds(c.KeyID) {
			missing = append(missing, sealedBy(c))
			local = local || c.KeyID == localKeyID
		}
	}
	if len(missing) == 0 {
		return byKey, nil
	}
	advice := "list those keys in EMAILAUTHN_ENCRYPTION_KEYS again, after the current key, and restart; this instance re-seals them under the current key, and logs when the old keys can go"
	if local {
		advice = fmt.Sprintf("key %q is local mode's own, so this database was used in local mode: start on a new database, or drop what local mode sealed with `emailauthn forget-key %s`", localKeyID, localKeyID)
	}
	return nil, fmt.Errorf("values are sealed by encryption keys this instance does not hold (%s): %s", strings.Join(missing, "; "), advice)
}

func Verify(ctx context.Context, db *postgres.DB, keys *secret.Keyring) (int, error) {
	opened := 0
	for _, c := range columns {
		found, err := c.list(ctx, db, "")
		if err != nil {
			return opened, fmt.Errorf("list %s: %w", c.place, err)
		}
		for _, r := range found {
			if _, err := keys.Open(c.purpose, r.sealed); err != nil {
				return opened, fmt.Errorf("%s of %s does not open: %w", c.place, r.id, err)
			}
			opened++
		}
	}
	return opened, nil
}

func Run(ctx context.Context, l *slog.Logger, db *postgres.DB, keys *secret.Keyring, before map[string]int64) error {
	current := keys.CurrentID()
	after := before
	if slices.ContainsFunc(slices.Collect(maps.Keys(before)), func(id string) bool { return id != current }) {
		total := 0
		for _, c := range columns {
			resealed, err := resealColumn(ctx, db, keys, c)
			total += resealed
			if err != nil {
				return fmt.Errorf("re-seal %s: %w", c.place, err)
			}
		}
		var err error
		if after, err = Check(ctx, db, keys); err != nil {
			return err
		}
		l.InfoContext(ctx, "re-sealed values under the current encryption key",
			"current", current,
			"resealed", total,
		)
	}
	var unused, used []string
	for _, id := range keys.IDs()[1:] {
		if after[id] > 0 {
			used = append(used, id)
		} else {
			unused = append(unused, id)
		}
	}
	if len(unused) > 0 || len(used) > 0 {
		l.InfoContext(ctx, "older encryption keys",
			"unused", unused,
			"still_used", used,
		)
	}
	return nil
}

func resealColumn(ctx context.Context, db *postgres.DB, keys *secret.Keyring, c column) (int, error) {
	total := 0
	for {
		found, err := c.list(ctx, db, keys.CurrentID())
		if err != nil {
			return total, err
		}
		progress := 0
		for _, r := range found {
			plaintext, err := keys.Open(c.purpose, r.sealed)
			if err != nil {
				return total, err
			}
			sealed, err := keys.Seal(c.purpose, plaintext)
			if err != nil {
				return total, err
			}
			updated, err := c.update(ctx, db, r.id, sealed, r.sealed)
			if err != nil {
				return total, err
			}
			progress += int(updated)
		}
		total += progress
		if len(found) < batchSize || progress == 0 {
			return total, nil
		}
	}
}
