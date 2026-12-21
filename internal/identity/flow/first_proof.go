package flow

import (
	"context"
	"fmt"
	"slices"

	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/credential/password"
	"github.com/MicahParks/emailauthn/internal/credential/totp"
	"github.com/MicahParks/emailauthn/internal/credential/webauthn"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/postgres"
)

// firstProof runs before an emailed proof of an address is recorded. While none of the user's addresses was
// ever verified, nothing shows that whoever set up the account reads its mail, so the first proof ends what
// they left there, unless the one proving it is signed in as the user. The caller holds the user's row.
func (e *Engine) firstProof(ctx context.Context, q *sqlc.Queries, s *State, user sqlc.EndUser) error {
	addresses, err := q.ListUserEmails(ctx, user.ID)
	if err != nil {
		return fmt.Errorf("list addresses: %w", err)
	}
	if slices.ContainsFunc(addresses, func(a sqlc.UserEmail) bool { return a.VerifiedAt != nil }) {
		return nil
	}
	signedIn, err := e.signedInAs(ctx, q, s, user)
	if err != nil || signedIn {
		return err
	}
	return e.removeAccess(ctx, q, s, identity.Removal{User: user, Force: true, Cause: identity.CauseAddressProven, Locale: s.Flow.Locale, FlowID: &s.Flow.ID})
}

// signedInAs says the prover holds a live session of the user: the one the flow was started from or, on the
// hosted page, the browser's.
func (e *Engine) signedInAs(ctx context.Context, q *sqlc.Queries, s *State, user sqlc.EndUser) (bool, error) {
	switch {
	case !s.Bound:
		return false, nil
	case s.accountOnly():
		// changeAccount has already refused a session that ended.
		return s.Flow.SessionID != nil, nil
	case len(s.binding.SessionHash) == 0:
		return false, nil
	}
	browser, err := q.GetBrowserSessionByToken(ctx, sqlc.GetBrowserSessionByTokenParams{ProjectID: s.Project.ID, TokenHash: s.binding.SessionHash})
	if postgres.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("load the browser session: %w", err)
	}
	return browser.EndUserID == user.ID && browser.RevokedAt == nil && s.Now.Before(browser.ExpiresAt), nil
}

func (e *Engine) removeAccess(ctx context.Context, q *sqlc.Queries, s *State, r identity.Removal) error {
	passwords := password.New(e.id)
	held, err := passwords.Credential(ctx, q, s.Project.ID, r.User.ID)
	if err != nil {
		return err
	}
	s.passwordRemoved = held != nil
	removed, err := passwords.Delete(ctx, q, s.Caller, s.Policy, r)
	if err != nil {
		return err
	}
	s.Notify(removed)
	passkeys, err := webauthn.New(e.id).RemoveAll(ctx, q, s.Caller, r)
	if err != nil {
		return err
	}
	for _, notice := range passkeys {
		s.Notify(notice)
	}
	authenticator, err := totp.New(e.id).RemoveAll(ctx, q, s.Caller, r)
	if err != nil {
		return err
	}
	s.Notify(authenticator)
	identities, err := q.ListUserSocialIdentities(ctx, sqlc.ListUserSocialIdentitiesParams{ProjectID: s.Project.ID, UserID: r.User.ID})
	if err != nil {
		return fmt.Errorf("list social identities: %w", err)
	}
	for _, row := range identities {
		notice, err := UnlinkSocial(ctx, e.id, q, s.Caller, row, r)
		if err != nil {
			return err
		}
		s.Notify(notice)
	}
	_, err = e.id.EndSessions(ctx, q, s.Caller, r.User, r.Cause, identity.Kept{Flow: r.FlowID})
	return err
}
