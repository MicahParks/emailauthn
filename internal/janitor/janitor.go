package janitor

import (
	"context"
	"log/slog"
	"time"

	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/postgres"
)

const (
	interval          = 10 * time.Minute
	challengeKeep     = 24 * time.Hour
	sessionKeep       = 30 * 24 * time.Hour
	rateWindowKeep    = 2 * time.Hour
	webhookEventKeep  = 30 * 24 * time.Hour
	createRequestKeep = 24 * time.Hour
	invitationKeep    = 30 * 24 * time.Hour
	systemLogKeepDays = 90
	LogKeepDays       = 365
)

type Janitor struct {
	Logger                     *slog.Logger
	DB                         *postgres.DB
	Identities                 *identity.Service
	Now                        func() time.Time
	SecurityEventRetentionDays int
}

func (j *Janitor) Run(ctx context.Context) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		j.Sweep(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (j *Janitor) Sweep(ctx context.Context) {
	now := j.Now()
	system := now.AddDate(0, 0, -systemLogKeepDays)
	before := now.AddDate(0, 0, -LogKeepDays)
	steps := map[string]func() (int64, error){
		"flows":                     func() (int64, error) { return j.DB.DeleteExpiredFlows(ctx, now.Add(-challengeKeep)) },
		"challenges":                func() (int64, error) { return j.DB.DeleteExpiredChallenges(ctx, now.Add(-challengeKeep)) },
		"sessions":                  func() (int64, error) { return j.DB.DeleteExpiredSessions(ctx, now.Add(-sessionKeep)) },
		"known devices":             func() (int64, error) { return j.pruneKnownDevices(ctx, now) },
		"signing keys":              func() (int64, error) { return j.DB.RetireDueSigningKeys(ctx, &now) },
		"pending keys":              func() (int64, error) { return j.Identities.PromoteDueSigningKeys(ctx) },
		"rate windows":              func() (int64, error) { return j.DB.DeleteRateWindowsBefore(ctx, now.Add(-rateWindowKeep)) },
		"throttles":                 func() (int64, error) { return j.Identities.PruneThrottles(ctx, now) },
		"invitations":               func() (int64, error) { return j.DB.DeleteExpiredInvitations(ctx, now.Add(-invitationKeep)) },
		"create requests":           func() (int64, error) { return j.DB.DeleteCreateRequestsBefore(ctx, now.Add(-createRequestKeep)) },
		"OIDC logins":               func() (int64, error) { return j.DB.DeleteExpiredOidcLogins(ctx, now.Add(-challengeKeep)) },
		"OIDC logouts":              func() (int64, error) { return j.DB.DeleteExpiredOidcLogouts(ctx, now.Add(-challengeKeep)) },
		"browser sessions":          func() (int64, error) { return j.DB.DeleteExpiredBrowserSessions(ctx, now.Add(-sessionKeep)) },
		"OAuth requests":            func() (int64, error) { return j.DB.DeleteExpiredOauthAuthorizations(ctx, now) },
		"connections":               func() (int64, error) { return j.DB.DeleteExpiredOauthConnections(ctx, now) },
		"client assertions":         func() (int64, error) { return j.DB.DeleteExpiredOauthAssertions(ctx, now) },
		"webhook events":            func() (int64, error) { return j.DB.DeleteWebhookEventsBefore(ctx, now.Add(-webhookEventKeep)) },
		"authenticator enrollments": func() (int64, error) { return j.DB.DeleteExpiredPendingTotpFactors(ctx, now) },
		"passkey registrations":     func() (int64, error) { return j.DB.DeleteExpiredPasskeyRegistrations(ctx, now) },
		"system email log": func() (int64, error) {
			return j.DB.DeleteEmailMessagesBefore(ctx, sqlc.DeleteEmailMessagesBeforeParams{System: true, Before: system})
		},
		"security events": func() (int64, error) { return j.pruneSecurityEvents(ctx, now) },
		"email log": func() (int64, error) {
			return j.DB.DeleteEmailMessagesBefore(ctx, sqlc.DeleteEmailMessagesBeforeParams{Before: before})
		},
	}
	for what, step := range steps {
		j.report(ctx, what, step)
	}
}

func (j *Janitor) report(ctx context.Context, what string, step func() (int64, error)) {
	removed, err := step()
	switch {
	case err != nil && ctx.Err() == nil:
		j.Logger.ErrorContext(ctx, "janitor step failed",
			"step", what,
			"rows", removed,
			"error", err,
		)
	case removed > 0:
		j.Logger.DebugContext(ctx, "janitor pruned rows",
			"step", what,
			"rows", removed,
		)
	}
}
