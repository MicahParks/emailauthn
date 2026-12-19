package securitylog

import (
	"context"
	"fmt"

	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/secret"
)

func ConfigureInstanceWebhook(ctx context.Context, q *sqlc.Queries, keys *secret.Keyring, uri, signingSecret string) error {
	if uri == "" {
		if _, err := q.DeleteInstanceWebhookEndpoint(ctx); err != nil {
			return fmt.Errorf("remove the instance security event webhook: %w", err)
		}
		return nil
	}
	sealed, err := keys.Seal(secret.PurposeWebhookSecret, []byte(signingSecret))
	if err != nil {
		return fmt.Errorf("seal the instance security event webhook's secret: %w", err)
	}
	if err := q.UpsertInstanceWebhookEndpoint(ctx, sqlc.UpsertInstanceWebhookEndpointParams{Uri: uri, SecretEncrypted: sealed}); err != nil {
		return fmt.Errorf("store the instance security event webhook: %w", err)
	}
	return nil
}
