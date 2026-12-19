//go:build integration

package janitor

import (
	"context"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/postgres/postgrestest"
)

func TestSweepPrunesOauthAuthorizations(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	tests := map[string]struct {
		expires     time.Duration
		codeExpires time.Duration
		kept        bool
	}{
		"pending":                          {expires: 5 * time.Minute, kept: true},
		"undecided and just expired":       {expires: -time.Second},
		"undecided a day after it expired": {expires: -24 * time.Hour},
		"approved with a live code":        {expires: -time.Second, codeExpires: 30 * time.Second, kept: true},
		"approved with an expired code":    {expires: -time.Minute, codeExpires: -time.Second},
		"approved before it expired":       {expires: time.Minute, codeExpires: -time.Second, kept: true},
	}
	ctx := context.Background()
	db := postgrestest.New(t)
	for name, tc := range tests {
		var codeExpires *time.Time
		if tc.codeExpires != 0 {
			codeExpires = new(now.Add(tc.codeExpires))
		}
		if err := postgres.Exec(ctx, db, `
INSERT INTO oauth_authorization (client_id, client_name, redirect_uri, scope, code_challenge, auth_method, code_expires_at, created_at, expires_at)
VALUES ($1, 'Agent', 'https://agent.example/callback', 'read', 'challenge', 'none', $2, $3, $4)`,
			name, codeExpires, now.Add(tc.expires-10*time.Minute), now.Add(tc.expires)); err != nil {
			t.Fatal(err)
		}
	}
	l := slog.New(slog.DiscardHandler)
	clock := func() time.Time { return now }
	j := &Janitor{Logger: l, DB: db, Identities: identity.New(identity.Options{Logger: l, DB: db, Now: clock}), Now: clock}
	j.Sweep(ctx)
	left, err := postgres.Strings(ctx, db, `SELECT client_id FROM oauth_authorization`)
	if err != nil {
		t.Fatal(err)
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if slices.Contains(left, name) != tc.kept {
				t.Fatalf("kept %v, want %v", !tc.kept, tc.kept)
			}
		})
	}
}
