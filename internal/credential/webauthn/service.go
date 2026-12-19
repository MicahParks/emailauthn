package webauthn

import (
	"context"
	"fmt"
	"uuid"

	"connectrpc.com/connect/v2"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/credential/totp"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/securitylog"
)

type Service struct {
	id *identity.Service
	db *postgres.DB
}

func New(id *identity.Service) *Service {
	return &Service{id: id, db: id.DB()}
}

func notEnabled() error {
	return apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FACTOR_NOT_ENABLED, "passkeys are not enabled for this project")
}

func passkeyNotFound(id uuid.UUID) error {
	return apierr.NotFound("passkey %s does not exist", id)
}

type account struct {
	policy sqlc.SignInPolicy
	user   sqlc.EndUser
}

func (s *Service) account(ctx context.Context, q *sqlc.Queries, c identity.Caller, userID uuid.UUID, lock bool) (account, error) {
	load := identity.LoadUser
	if lock {
		load = identity.LockUser
	}
	user, err := load(ctx, q, c, userID)
	if err != nil {
		return account{}, err
	}
	policy, err := s.id.Policy(ctx, q, c.Project.ID)
	if err != nil {
		return account{}, err
	}
	return account{policy: policy, user: user}, nil
}

func (s *Service) relyingParty(ctx context.Context, q *sqlc.Queries, c identity.Caller, policy sqlc.SignInPolicy) (RelyingParty, error) {
	branding, err := q.GetBranding(ctx, c.Project.ID)
	if err != nil && !postgres.IsNotFound(err) {
		return RelyingParty{}, fmt.Errorf("load branding: %w", err)
	}
	return ForProject(s.id.Issuer(c.Project.ID), c.Project, policy, branding.ProductName), nil
}

func (s *Service) BeginRegistration(ctx context.Context, c identity.Caller, userID uuid.UUID) (sqlc.PasskeyRegistration, string, error) {
	var reg sqlc.PasskeyRegistration
	var options string
	err := s.db.Tx(ctx, func(q *sqlc.Queries) error {
		a, err := s.account(ctx, q, c, userID, false)
		if err != nil {
			return err
		}
		if !a.policy.PasskeyEnabled || !ValidRPID(a.policy.PasskeyRpID) {
			return notEnabled()
		}
		if a.user.BlockedAt != nil {
			return apierr.New(connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_USER_BLOCKED, "this user is blocked")
		}
		if err := s.id.RequireRecent(ctx, q, c); err != nil {
			return err
		}
		owned, err := q.ListUserPasskeys(ctx, sqlc.ListUserPasskeysParams{ProjectID: c.Project.ID, UserID: userID})
		if err != nil {
			return fmt.Errorf("list passkeys: %w", err)
		}
		if len(owned) >= MaxPerUser {
			return LimitReached()
		}
		rp, err := s.relyingParty(ctx, q, c, a.policy)
		if err != nil {
			return err
		}
		now := s.id.Now()
		reg, err = q.CreatePasskeyRegistration(ctx, sqlc.CreatePasskeyRegistrationParams{
			ID:        uuid.NewV7(),
			ProjectID: c.Project.ID,
			UserID:    userID,
			Challenge: NewChallenge(),
			CreatedAt: now,
			ExpiresAt: now.Add(CeremonyLifetime),
		})
		if err != nil {
			return fmt.Errorf("store passkey registration: %w", err)
		}
		options = rp.CreationOptions(reg.Challenge, UserOf(a.user), owned)
		return nil
	})
	return reg, options, err
}

func (s *Service) FinishRegistration(ctx context.Context, c identity.Caller, userID, registrationID uuid.UUID, credential, displayName string) (sqlc.Passkey, []string, error) {
	var p sqlc.Passkey
	var codes []string
	var notice *identity.Outbound
	var refused error
	expired := apierr.New(connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND,
		"this passkey registration does not exist or expired; begin a new one")
	err := s.db.Tx(ctx, func(q *sqlc.Queries) error {
		a, err := s.account(ctx, q, c, userID, true)
		if err != nil {
			return err
		}
		if !a.policy.PasskeyEnabled || !ValidRPID(a.policy.PasskeyRpID) {
			return notEnabled()
		}
		reg, err := q.TakePasskeyRegistration(ctx, sqlc.TakePasskeyRegistrationParams{ProjectID: c.Project.ID, UserID: userID, ID: registrationID})
		if postgres.IsNotFound(err) {
			return expired
		}
		if err != nil {
			return fmt.Errorf("take passkey registration: %w", err)
		}
		if !s.id.Now().Before(reg.ExpiresAt) {
			refused = expired
			return nil
		}
		rp, err := s.relyingParty(ctx, q, c, a.policy)
		if err != nil {
			return err
		}
		r, err := ParseRegistration(credential)
		if err != nil {
			refused = err
			return nil
		}
		cred, err := rp.VerifyRegistration(reg.Challenge, r, UserOf(a.user))
		if err != nil {
			refused = err
			return nil
		}
		p, err = Register(ctx, q, c, a.user, rp.ID, cred, displayName, s.id.Now())
		if apierr.ReasonOf(err) != emailauthnv1.ErrorReason_ERROR_REASON_UNSPECIFIED {
			refused = err
			return nil
		}
		if err != nil {
			return err
		}
		if Counts(a.policy) {
			if codes, err = totp.New(s.id).FirstRecoveryCodes(ctx, q, c, a.user, s.id.Now()); err != nil {
				return err
			}
		}
		notice, err = QueueAddedNotice(ctx, s.id, q, c, a.user, "", p)
		return err
	})
	if err != nil {
		return sqlc.Passkey{}, nil, err
	}
	if refused != nil {
		return sqlc.Passkey{}, nil, refused
	}
	s.id.SendNotices(ctx, notice)
	return p, codes, nil
}

func (s *Service) List(ctx context.Context, c identity.Caller, userID uuid.UUID) ([]sqlc.Passkey, error) {
	if _, err := identity.LoadUser(ctx, s.db.Queries, c, userID); err != nil {
		return nil, err
	}
	rows, err := s.db.ListUserPasskeys(ctx, sqlc.ListUserPasskeysParams{ProjectID: c.Project.ID, UserID: userID})
	if err != nil {
		return nil, fmt.Errorf("list passkeys: %w", err)
	}
	return rows, nil
}

func (s *Service) Rename(ctx context.Context, c identity.Caller, userID, passkeyID uuid.UUID, displayName string) (sqlc.Passkey, error) {
	if !c.MayName(userID) {
		return sqlc.Passkey{}, passkeyNotFound(passkeyID)
	}
	name, err := DisplayName(displayName, nil)
	if err != nil || name != displayName {
		return sqlc.Passkey{}, apierr.InvalidArgument("display_name is 1 to 64 characters, without leading or trailing spaces")
	}
	p, err := s.db.RenamePasskey(ctx, sqlc.RenamePasskeyParams{ProjectID: c.Project.ID, UserID: userID, ID: passkeyID, DisplayName: name})
	if postgres.IsNotFound(err) {
		return sqlc.Passkey{}, passkeyNotFound(passkeyID)
	}
	if err != nil {
		return sqlc.Passkey{}, fmt.Errorf("rename passkey: %w", err)
	}
	return p, nil
}

func (s *Service) Delete(ctx context.Context, c identity.Caller, userID, passkeyID uuid.UUID, force bool) error {
	if force && !c.Trusted {
		return apierr.New(connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_SECRET_KEY_REQUIRED, "force needs a secret key")
	}
	var notice *identity.Outbound
	if !c.MayName(userID) {
		return passkeyNotFound(passkeyID)
	}
	err := s.db.Tx(ctx, func(q *sqlc.Queries) error {
		a, err := s.account(ctx, q, c, userID, true)
		if err != nil {
			return err
		}
		if err := s.id.RequireRecent(ctx, q, c); err != nil {
			return err
		}
		if !force {
			if err := identity.RequireWayIn(ctx, q, a.policy, userID, identity.Removing{Passkey: passkeyID}); err != nil {
				return err
			}
		}
		notice, err = s.remove(ctx, q, c, passkeyID, identity.Removal{User: a.user, Force: force})
		return err
	})
	if err != nil {
		return err
	}
	s.id.SendNotices(ctx, notice)
	return nil
}

func (s *Service) remove(ctx context.Context, q *sqlc.Queries, c identity.Caller, passkeyID uuid.UUID, r identity.Removal) (*identity.Outbound, error) {
	p, err := q.DeletePasskey(ctx, sqlc.DeletePasskeyParams{ProjectID: c.Project.ID, UserID: r.User.ID, ID: passkeyID})
	if postgres.IsNotFound(err) {
		return nil, passkeyNotFound(passkeyID)
	}
	if err != nil {
		return nil, fmt.Errorf("delete passkey: %w", err)
	}
	methods, err := q.GetUserSignInMethods(ctx, r.User.ID)
	if err != nil {
		return nil, fmt.Errorf("load sign-in methods: %w", err)
	}
	codesDeleted := int64(0)
	if methods.Passkeys == 0 && !methods.Totp {
		if codesDeleted, err = q.DeleteRecoveryCodes(ctx, sqlc.DeleteRecoveryCodesParams{ProjectID: c.Project.ID, UserID: r.User.ID}); err != nil {
			return nil, fmt.Errorf("delete recovery codes: %w", err)
		}
		if err := s.id.ClearThrottle(ctx, q, c, totp.Throttled(r.User, totp.FactorRecoveryCode, nil)); err != nil {
			return nil, err
		}
	}
	if err := securitylog.Write(ctx, q, r.Event(c, emailauthnv1.EventType_EVENT_TYPE_PASSKEY_REMOVED, Target(p),
		map[string]any{"force": r.Force, "recovery_codes_deleted": codesDeleted})); err != nil {
		return nil, err
	}
	return s.id.QueuePasskeyRemovedNotice(ctx, q, c, r.User, r.Locale, p.DisplayName)
}

// RemoveAll removes the user's passkeys and any registration they left open. The caller holds the user's row.
func (s *Service) RemoveAll(ctx context.Context, q *sqlc.Queries, c identity.Caller, r identity.Removal) ([]*identity.Outbound, error) {
	if err := q.DeleteUserPasskeyRegistrations(ctx, sqlc.DeleteUserPasskeyRegistrationsParams{ProjectID: c.Project.ID, UserID: r.User.ID}); err != nil {
		return nil, fmt.Errorf("delete open passkey registrations: %w", err)
	}
	owned, err := q.ListUserPasskeys(ctx, sqlc.ListUserPasskeysParams{ProjectID: c.Project.ID, UserID: r.User.ID})
	if err != nil {
		return nil, fmt.Errorf("list passkeys: %w", err)
	}
	var notices []*identity.Outbound
	for _, p := range owned {
		notice, err := s.remove(ctx, q, c, p.ID, r)
		if err != nil {
			return nil, err
		}
		notices = append(notices, notice)
	}
	return notices, nil
}
