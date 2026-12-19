package admin

import (
	"context"
	"fmt"
	"uuid"

	"connectrpc.com/connect/v2"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/credential/password"
	"github.com/MicahParks/emailauthn/internal/credential/totp"
	"github.com/MicahParks/emailauthn/internal/credential/webauthn"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/identity/flow"
	"github.com/MicahParks/emailauthn/internal/rpc/field"
	"github.com/MicahParks/emailauthn/internal/wire"
)

type reset struct {
	kinds map[adminv1.CredentialReset]bool
	hash  *password.Stored
	force bool
}

func (r reset) has(kind adminv1.CredentialReset) bool {
	return r.kinds[kind]
}

func resetOf(req *adminv1.ResetProjectUserCredentialsRequest) (reset, error) {
	r := reset{kinds: map[adminv1.CredentialReset]bool{}, force: req.GetForce()}
	if len(req.GetResets()) == 0 {
		return r, apierr.InvalidArgument("resets needs at least one credential")
	}
	for _, kind := range req.GetResets() {
		if kind == adminv1.CredentialReset_CREDENTIAL_RESET_UNSPECIFIED || wire.EnumText(kind) == "" {
			return r, apierr.InvalidArgument("resets holds an unknown CredentialReset")
		}
		r.kinds[kind] = true
	}
	if req.HasPasswordHash() {
		if !r.has(adminv1.CredentialReset_CREDENTIAL_RESET_PASSWORD) {
			return r, apierr.InvalidArgument("password_hash goes with CREDENTIAL_RESET_PASSWORD")
		}
		stored, err := field.PasswordHash(req.GetPasswordHash())
		if err != nil {
			return r, err
		}
		r.hash = &stored
	}
	return r, nil
}

func lastSignInMethod(format string) error {
	return apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_LAST_SIGN_IN_METHOD, "%s", format)
}

func (r reset) check(policy sqlc.SignInPolicy, user sqlc.EndUser, c wire.CredentialSummary) error {
	hasPassword := c.PasswordSet
	if r.has(adminv1.CredentialReset_CREDENTIAL_RESET_PASSWORD) {
		hasPassword = r.hash != nil
	}
	if r.has(adminv1.CredentialReset_CREDENTIAL_RESET_REQUIRE_PASSWORD_CHANGE) && !hasPassword {
		return password.NotSet()
	}
	passkeys := c.PasskeyCount
	if r.has(adminv1.CredentialReset_CREDENTIAL_RESET_PASSKEYS) {
		passkeys = 0
	}
	social := len(c.SocialProviders)
	if r.has(adminv1.CredentialReset_CREDENTIAL_RESET_SOCIAL_IDENTITIES) {
		social = 0
	}
	email := policy.EmailEnabled && user.Email != ""
	other := (policy.PasswordEnabled && hasPassword) || (policy.PasskeyEnabled && passkeys > 0) || social > 0
	if !email && !other {
		return lastSignInMethod("the reset would leave the user no way to sign in")
	}
	removed := (c.PasswordSet && !hasPassword) || (c.PasskeyCount > 0 && passkeys == 0) || (len(c.SocialProviders) > 0 && social == 0)
	if removed && !other && !r.force {
		return lastSignInMethod("the reset would leave the user only email to sign in with; pass force to proceed")
	}
	return nil
}

func (s *ProjectUserServer) ResetProjectUserCredentials(ctx context.Context, req *adminv1.ResetProjectUserCredentialsRequest) (*adminv1.ResetProjectUserCredentialsResponse, error) {
	scope, id, err := s.named(ctx, "name", req.GetName(), Developer, true)
	if err != nil {
		return nil, err
	}
	r, err := resetOf(req)
	if err != nil {
		return nil, err
	}
	c := scope.Identity()
	user, err := s.Deps.Identities.GetUser(ctx, c, id)
	if err != nil {
		return nil, err
	}
	summary, err := s.Deps.Identities.CredentialSummary(ctx, scope.Project.ID, id)
	if err != nil {
		return nil, err
	}
	policy, err := s.Deps.Identities.Policy(ctx, s.Deps.DB.Queries, scope.Project.ID)
	if err != nil {
		return nil, err
	}
	if err := r.check(policy, user, summary); err != nil {
		return nil, err
	}
	if r.has(adminv1.CredentialReset_CREDENTIAL_RESET_SOCIAL_IDENTITIES) {
		if err := s.unlinkSocial(ctx, c, id); err != nil {
			return nil, err
		}
	}
	if r.has(adminv1.CredentialReset_CREDENTIAL_RESET_PASSKEYS) && summary.PasskeyCount > 0 {
		passkeys := webauthn.New(s.Deps.Identities)
		listed, err := passkeys.List(ctx, c, id)
		if err != nil {
			return nil, err
		}
		for _, p := range listed {
			if err := passkeys.Delete(ctx, c, id, p.ID, true); err != nil {
				return nil, err
			}
		}
	}
	if r.has(adminv1.CredentialReset_CREDENTIAL_RESET_TOTP) && summary.TotpEnrolled {
		if err := totp.New(s.Deps.Identities).Remove(ctx, c, id); err != nil {
			return nil, err
		}
	}
	if r.has(adminv1.CredentialReset_CREDENTIAL_RESET_RECOVERY_CODES) {
		if err := s.deleteRecoveryCodes(ctx, c, id); err != nil {
			return nil, err
		}
	}
	if err := s.resetPassword(ctx, c, policy, id, summary, r); err != nil {
		return nil, err
	}
	if req.GetRevokeSessions() {
		if _, err := s.Deps.Identities.RevokeUserSessions(ctx, c, id, false); err != nil {
			return nil, err
		}
	}
	out, err := s.reload(ctx, scope, id)
	if err != nil {
		return nil, err
	}
	return adminv1.ResetProjectUserCredentialsResponse_builder{User: out}.Build(), nil
}

func (s *ProjectUserServer) unlinkSocial(ctx context.Context, c identity.Caller, userID uuid.UUID) error {
	var notices []*identity.Outbound
	err := s.Deps.DB.Tx(ctx, func(q *sqlc.Queries) error {
		user, err := identity.LockUser(ctx, q, c, userID)
		if err != nil {
			return err
		}
		rows, err := q.ListUserSocialIdentities(ctx, sqlc.ListUserSocialIdentitiesParams{ProjectID: c.Project.ID, UserID: userID})
		if err != nil {
			return fmt.Errorf("list social identities: %w", err)
		}
		for _, row := range rows {
			notice, err := flow.UnlinkSocial(ctx, s.Deps.Identities, q, c, row, identity.Removal{User: user, Force: true})
			if err != nil {
				return err
			}
			notices = append(notices, notice)
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.Deps.Identities.SendNotices(ctx, notices...)
	return nil
}

func (s *ProjectUserServer) deleteRecoveryCodes(ctx context.Context, c identity.Caller, userID uuid.UUID) error {
	return s.Deps.DB.Tx(ctx, func(q *sqlc.Queries) error {
		user, err := identity.LockUser(ctx, q, c, userID)
		if err != nil {
			return err
		}
		return totp.New(s.Deps.Identities).DeleteRecoveryCodes(ctx, q, c, identity.Removal{User: user})
	})
}

func (s *ProjectUserServer) resetPassword(ctx context.Context, c identity.Caller, policy sqlc.SignInPolicy, userID uuid.UUID, summary wire.CredentialSummary, r reset) error {
	clear := r.has(adminv1.CredentialReset_CREDENTIAL_RESET_PASSWORD)
	require := r.has(adminv1.CredentialReset_CREDENTIAL_RESET_REQUIRE_PASSWORD_CHANGE)
	if !clear && !require {
		return nil
	}
	svc := password.New(s.Deps.Identities)
	var notice *identity.Outbound
	err := s.Deps.DB.Tx(ctx, func(q *sqlc.Queries) error {
		user, err := identity.LockUser(ctx, q, c, userID)
		if err != nil {
			return err
		}
		switch {
		case r.hash != nil:
			event := emailauthnv1.EventType_EVENT_TYPE_PASSWORD_SET
			if summary.PasswordSet {
				event = emailauthnv1.EventType_EVENT_TYPE_PASSWORD_CHANGED
			}
			_, notice, err = svc.Set(ctx, q, c, policy, password.Change{User: user, Hash: r.hash, RequireChange: require, Event: event, Cause: "admin", Notify: summary.PasswordSet})
			return err
		case clear:
			if !summary.PasswordSet {
				return s.Deps.Identities.ClearPasswordThrottles(ctx, q, c.Project.ID, user.ID)
			}
			if notice, err = svc.Delete(ctx, q, c, policy, identity.Removal{User: user, Force: true}); err != nil {
				return err
			}
			return s.Deps.Identities.ClearPasswordThrottles(ctx, q, c.Project.ID, user.ID)
		default:
			_, err = svc.RequireChange(ctx, q, c, user)
			return err
		}
	})
	if err != nil {
		return err
	}
	s.Deps.Identities.SendNotices(ctx, notice)
	return nil
}
