//go:build integration

package reseal_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"reflect"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/abuse"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/oauth"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/postgres/postgrestest"
	"github.com/MicahParks/emailauthn/internal/reseal"
	"github.com/MicahParks/emailauthn/internal/secret"
	"github.com/MicahParks/emailauthn/internal/signing"
	"github.com/MicahParks/emailauthn/internal/webhook"
)

func ring(t *testing.T, id string) *secret.Keyring {
	t.Helper()
	keys, err := secret.NewKeyring([]secret.Key{{ID: id, Bytes: secret.Hash(id + " key")}})
	if err != nil {
		t.Fatal(err)
	}
	return keys
}

func TestForgetRecordsOneEvent(t *testing.T) {
	ctx := context.Background()
	db := postgrestest.New(t)
	lost, current := ring(t, "lost"), ring(t, "current")
	quiet := slog.New(slog.DiscardHandler)
	now := time.Now()
	exec := func(t *testing.T, sql string, args ...any) {
		t.Helper()
		if err := postgres.Exec(ctx, db, sql, args...); err != nil {
			t.Fatalf("%s: %v", strings.Fields(sql)[0:3], err)
		}
	}
	seal := func(t *testing.T, keys *secret.Keyring, purpose, plaintext string) []byte {
		t.Helper()
		sealed, err := keys.Seal(purpose, []byte(plaintext))
		if err != nil {
			t.Fatal(err)
		}
		return sealed
	}
	count := func(t *testing.T, sql string, args ...any) string {
		t.Helper()
		rows, err := postgres.Strings(ctx, db, sql, args...)
		if err != nil || len(rows) != 1 {
			t.Fatalf("%s: %v (%v)", sql, rows, err)
		}
		return rows[0]
	}

	acme, err := db.CreateProject(ctx, sqlc.CreateProjectParams{DisplayName: "Acme"})
	if err != nil {
		t.Fatal(err)
	}
	other, err := db.CreateProject(ctx, sqlc.CreateProjectParams{DisplayName: "Other"})
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []struct {
		keys    *secret.Keyring
		project uuid.UUID
		state   string
	}{{lost, acme.ID, "active"}, {lost, acme.ID, "retired"}, {current, other.ID, "active"}} {
		if _, err := identity.CreateSigningKeyRow(ctx, db.Queries, k.keys, k.project, signing.EdDSA, k.state, now); err != nil {
			t.Fatal(err)
		}
	}
	userID := uuid.NewV7()
	exec(t, "INSERT INTO end_user (id, project_id) VALUES ($1, $2)", userID, acme.ID)
	exec(t, "INSERT INTO password_credential (user_id, project_id, hash_sealed, algorithm, normalized, created_at, updated_at) VALUES ($1, $2, $3, 'argon2id', TRUE, $4, $4)",
		userID, acme.ID, seal(t, lost, secret.PurposePasswordHash, "$argon2id$v=19$m=65536,t=3,p=4$c2FsdA$aGFzaA"), now)
	for _, keys := range []*secret.Keyring{lost, current} {
		exec(t, "INSERT INTO session (project_id, end_user_id, auth_time, refresh_seed_encrypted, expires_at) VALUES ($1, $2, $3, $4, $5)",
			acme.ID, userID, now, seal(t, keys, identity.RefreshSeedPurpose, "seed"), now.Add(time.Hour))
	}
	exec(t, "INSERT INTO totp_factor (project_id, user_id, secret_sealed, confirmed_at, created_at) VALUES ($1, $2, $3, $4, $4)",
		acme.ID, userID, seal(t, lost, secret.PurposeTotpSecret, "JBSWY3DPEHPK3PXP"), now)
	exec(t, "INSERT INTO email_provider (project_id, kind, from_address, config_encrypted, webhook_token) VALUES ($1, 'postmark', 'auth@acme.example', $2, 'tok-forget')",
		acme.ID, seal(t, lost, identity.ProviderPurpose, `{"server_token":"pm"}`))
	exec(t, "INSERT INTO abuse_rules (project_id, captcha_provider, captcha_secret_encrypted, captcha_site_key) VALUES ($1, 'turnstile', $2, 'site')",
		acme.ID, seal(t, lost, abuse.CaptchaPurpose, "captcha-secret"))
	endpointID := uuid.NewV7()
	exec(t, "INSERT INTO webhook_endpoint (id, project_id, uri, secret_encrypted) VALUES ($1, $2, 'https://hooks.acme.example/in', $3)",
		endpointID, acme.ID, seal(t, lost, webhook.SecretPurpose, "whsec_old"))
	exec(t, "INSERT INTO social_provider (project_id, slug, kind, display_name, client_id, secret_sealed) VALUES ($1, 'google', 'google', 'Google', 'client', $2)",
		acme.ID, seal(t, lost, secret.PurposeSocialProviderSecret, "social-secret"))
	accountID := uuid.NewV7()
	exec(t, "INSERT INTO account (id, end_user_id) VALUES ($1, $2)", accountID, userID)
	exec(t, "INSERT INTO oauth_connection (account_id, client_id, client_name, auth_method, scope, seed_encrypted, created_at, refreshed_at, expires_at) VALUES ($1, 'https://agent.example/client.json', 'Agent', 'none', 'read', $2, $3, $3, $4)",
		accountID, seal(t, lost, oauth.SeedPurpose, "seed"), now, now.Add(time.Hour))

	forgotten := func(t *testing.T) []sqlc.SecurityEvent {
		t.Helper()
		events, err := db.ListSecurityEvents(ctx, sqlc.ListSecurityEventsParams{Instance: true, EveryProject: true, Types: []string{"encryption_key.forgotten"}, RowLimit: 10})
		if err != nil {
			t.Fatal(err)
		}
		return events
	}
	sealedUnderLost := func(t *testing.T) string {
		t.Helper()
		return count(t, `SELECT (SELECT count(*) FROM password_credential) || ' ' || (SELECT count(*) FROM session) || ' ' ||
			(SELECT count(*) FROM signing_key WHERE project_id = $1) || ' ' || (SELECT count(*) FROM email_provider)`, acme.ID)
	}

	t.Run("a held key writes nothing", func(t *testing.T) {
		if err := reseal.Forget(ctx, quiet, db, lost, "lost"); err == nil {
			t.Fatal("forgot a key the keyring holds")
		}
		if events := forgotten(t); len(events) != 0 {
			t.Fatalf("%d events", len(events))
		}
	})

	t.Run("the event fails with the deletions", func(t *testing.T) {
		before := sealedUnderLost(t)
		exec(t, `CREATE FUNCTION refuse_forgotten() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF NEW.type = 'encryption_key.forgotten' THEN
		RAISE EXCEPTION 'refused by the test';
	END IF;
	RETURN NEW;
END $$`)
		exec(t, "CREATE TRIGGER refuse_forgotten BEFORE INSERT ON security_event FOR EACH ROW EXECUTE FUNCTION refuse_forgotten()")
		err := reseal.Forget(ctx, quiet, db, current, "lost")
		exec(t, "DROP TRIGGER refuse_forgotten ON security_event")
		exec(t, "DROP FUNCTION refuse_forgotten")
		if err == nil || !strings.Contains(err.Error(), "refused by the test") {
			t.Fatalf("got %v", err)
		}
		if after := sealedUnderLost(t); after != before {
			t.Fatalf("rows %q after the event failed, want %q: the deletions are not in the event's transaction", after, before)
		}
	})

	t.Run("forget", func(t *testing.T) {
		if err := reseal.Forget(ctx, quiet, db, current, "lost"); err != nil {
			t.Fatal(err)
		}
		events := forgotten(t)
		if len(events) != 1 {
			t.Fatalf("%d encryption_key.forgotten events, want 1", len(events))
		}
		e := events[0]
		if e.ProjectID != nil || e.ActorKind != "system" || e.ActorID != nil || e.Source != "system" || e.Outcome != "success" || e.TargetType != "" {
			t.Fatalf("project %v, actor %s %v, source %s, outcome %s, target %q", e.ProjectID, e.ActorKind, e.ActorID, e.Source, e.Outcome, e.TargetType)
		}
		var got map[string]any
		if err := json.Unmarshal(e.Detail, &got); err != nil {
			t.Fatal(err)
		}
		want := map[string]any{
			"key_id":                          "lost",
			"sessions_deleted":                float64(1),
			"agent_connections_deleted":       float64(1),
			"email_providers_deleted":         float64(1),
			"captcha_secrets_cleared":         float64(1),
			"webhook_secrets_replaced":        float64(1),
			"signing_keys_deleted":            float64(2),
			"signing_keys_replaced":           float64(1),
			"passwords_deleted":               float64(1),
			"totp_factors_deleted":            float64(1),
			"social_provider_secrets_cleared": float64(1),
		}
		for key, value := range want {
			if !reflect.DeepEqual(got[key], value) {
				t.Errorf("detail.%s = %v (%T), want %v", key, got[key], got[key], value)
			}
		}
		for key := range got {
			if _, ok := want[key]; !ok {
				t.Errorf("unexpected detail.%s = %v", key, got[key])
			}
		}

		if rows := count(t, `SELECT (SELECT count(*) FROM password_credential) || ' ' || (SELECT count(*) FROM session) || ' ' ||
			(SELECT count(*) FROM totp_factor) || ' ' || (SELECT count(*) FROM email_provider) || ' ' || (SELECT count(*) FROM oauth_connection)`); rows != "0 1 0 0 0" {
			t.Fatalf("passwords, sessions, TOTP factors, providers, connections left: %s, want 0 1 0 0 0", rows)
		}
		if rows := count(t, "SELECT count(*)::text FROM signing_key WHERE convert_from(substring(private_key_encrypted FROM 2 FOR get_byte(private_key_encrypted, 0)), 'UTF8') = 'current'"); rows != "2" {
			t.Fatalf("%s signing keys under the current key, want Acme's replacement and Other's", rows)
		}
		if after, err := reseal.Check(ctx, db, current); err != nil || after["lost"] != 0 {
			t.Fatalf("after forgetting: %v (%v)", after, err)
		}
	})
}
