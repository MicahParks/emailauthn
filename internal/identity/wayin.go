package identity

import (
	"context"
	"fmt"
	"uuid"

	"connectrpc.com/connect/v2"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/securitylog"
)

// Removal is one credential's removal. Force skips the check that the user keeps another way in. Cause is the
// events' when no one asked for this removal itself.
type Removal struct {
	User   sqlc.EndUser
	Force  bool
	Cause  string
	Locale string
	FlowID *uuid.UUID
}

func (r Removal) Event(c Caller, kind emailauthnv1.EventType, target securitylog.Target, detail map[string]any) securitylog.Event {
	if r.Cause != "" {
		detail["cause"] = r.Cause
	}
	return c.Event(securitylog.Event{Type: kind, User: &r.User, Target: target, FlowID: r.FlowID, Detail: detail})
}

type Removing struct {
	Password bool
	Passkey  uuid.UUID
	Identity uuid.UUID
}

func RequireWayIn(ctx context.Context, q *sqlc.Queries, policy sqlc.SignInPolicy, userID uuid.UUID, removing Removing) error {
	ways, err := q.GetUserWaysIn(ctx, sqlc.GetUserWaysInParams{UserID: userID, RemovingPasskey: removing.Passkey, RemovingIdentity: removing.Identity})
	if err != nil {
		return fmt.Errorf("count the user's ways in: %w", err)
	}
	hasWay := func(password bool, passkeys, identities int32) bool {
		return policy.EmailEnabled || (policy.PasswordEnabled && password) || (policy.PasskeyEnabled && passkeys > 0) || identities > 0
	}
	before := hasWay(ways.HasPassword, ways.Passkeys, ways.SocialIdentities)
	after := hasWay(ways.HasPassword && !removing.Password, ways.Passkeys-ways.RemovingPasskeys, ways.SocialIdentities-ways.RemovingIdentities)
	if !before || after {
		return nil
	}
	return apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_LAST_SIGN_IN_METHOD,
		"this is the user's last way to sign in; add another first, or pass force with the secret key")
}
