package totp

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"connectrpc.com/connect/v2"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/secret"
	"github.com/MicahParks/emailauthn/internal/securitylog"
)

const (
	FactorTOTP         = "totp"
	FactorRecoveryCode = "recovery_code"
)

func Throttled(user sqlc.EndUser, factor string, flowID *uuid.UUID) identity.Throttled {
	return identity.Throttled{Subject: identity.UserSubject(user.ID), Factor: factor, User: &user, FlowID: flowID}
}

type Service struct {
	id      *identity.Service
	db      *postgres.DB
	keys    *secret.Keyring
	notices Notices
}

func New(id *identity.Service) *Service {
	return &Service{id: id, db: id.DB(), keys: id.Keys(), notices: id}
}

type Enrollment struct {
	Secret    string
	URI       string
	ExpiresAt time.Time
}

func Incorrect() *connect.Error {
	return apierr.New(connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_TOTP_INCORRECT, "that authenticator code is not correct")
}

func RecoveryCodeIncorrect() *connect.Error {
	return apierr.New(connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_RECOVERY_CODE_INCORRECT, "that recovery code is not correct")
}

func NotEnrolled() *connect.Error {
	return apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_TOTP_NOT_ENROLLED, "this user has no authenticator app")
}

func noSecondFactor() *connect.Error {
	return apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_TOTP_NOT_ENROLLED,
		"this user has no second factor, so there are no recovery codes to replace")
}

func enrollmentExpired() *connect.Error {
	return apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_TOTP_ENROLLMENT_EXPIRED,
		"no enrollment is waiting for a code: it expired or was never begun, so begin a new one")
}

func notEnabled() *connect.Error {
	return apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FACTOR_NOT_ENABLED,
		"authenticator apps are not enabled for this project")
}

func Enabled(p sqlc.SignInPolicy) bool {
	return p.Mfa != "off" && p.MfaTotp
}

func HasSecondFactor(f sqlc.GetUserSecondFactorsRow) bool {
	return f.Totp || f.Passkeys > 0
}

func target(projectID, userID uuid.UUID, id *uuid.UUID) securitylog.Target {
	return securitylog.Target{Type: "totp_factor", ID: id, Resource: resource.Format(resource.UserTotpFactor, projectID, userID)}
}

func SecondFactors(ctx context.Context, q *sqlc.Queries, projectID, userID uuid.UUID) (sqlc.GetUserSecondFactorsRow, error) {
	f, err := q.GetUserSecondFactors(ctx, sqlc.GetUserSecondFactorsParams{ProjectID: projectID, UserID: userID})
	if err != nil {
		return sqlc.GetUserSecondFactorsRow{}, fmt.Errorf("load second factors: %w", err)
	}
	return f, nil
}

func (s *Service) issuer(ctx context.Context, q *sqlc.Queries, project sqlc.Project) (string, error) {
	branding, err := q.GetBranding(ctx, project.ID)
	if err != nil && !postgres.IsNotFound(err) {
		return "", fmt.Errorf("load branding: %w", err)
	}
	if branding.ProductName != "" {
		return branding.ProductName, nil
	}
	return project.DisplayName, nil
}

func (s *Service) Begin(ctx context.Context, q *sqlc.Queries, project sqlc.Project, user sqlc.EndUser, now time.Time) (Enrollment, error) {
	key := NewSecret()
	sealed, err := s.keys.Seal(secret.PurposeTotpSecret, key)
	if err != nil {
		return Enrollment{}, err
	}
	if err := q.DeletePendingTotpFactor(ctx, sqlc.DeletePendingTotpFactorParams{ProjectID: project.ID, UserID: user.ID}); err != nil {
		return Enrollment{}, fmt.Errorf("replace pending enrollment: %w", err)
	}
	row, err := q.CreatePendingTotpFactor(ctx, sqlc.CreatePendingTotpFactorParams{
		ProjectID:    project.ID,
		UserID:       user.ID,
		SecretSealed: sealed,
		CreatedAt:    now,
		ExpiresAt:    now.Add(EnrollmentLifetime),
	})
	if err != nil {
		return Enrollment{}, fmt.Errorf("store pending enrollment: %w", err)
	}
	issuer, err := s.issuer(ctx, q, project)
	if err != nil {
		return Enrollment{}, err
	}
	return Enrollment{Secret: EncodeSecret(key), URI: URI(issuer, user.Email, key), ExpiresAt: *row.ExpiresAt}, nil
}

func (s *Service) Confirm(ctx context.Context, q *sqlc.Queries, c identity.Caller, user sqlc.EndUser, code string, now time.Time, replace bool) (sqlc.TotpFactor, error) {
	pending, err := q.GetPendingTotpFactorForUpdate(ctx, sqlc.GetPendingTotpFactorForUpdateParams{ProjectID: c.Project.ID, UserID: user.ID})
	if postgres.IsNotFound(err) {
		return sqlc.TotpFactor{}, enrollmentExpired()
	}
	if err != nil {
		return sqlc.TotpFactor{}, fmt.Errorf("load pending enrollment: %w", err)
	}
	if pending.ExpiresAt == nil || !now.Before(*pending.ExpiresAt) {
		return sqlc.TotpFactor{}, enrollmentExpired()
	}
	key, err := s.keys.Open(secret.PurposeTotpSecret, pending.SecretSealed)
	if err != nil {
		return sqlc.TotpFactor{}, err
	}
	step, ok := Verify(key, code, now, 0)
	if !ok {
		return sqlc.TotpFactor{}, Incorrect()
	}
	if replace {
		if _, err := q.DeleteConfirmedTotpFactor(ctx, sqlc.DeleteConfirmedTotpFactorParams{ProjectID: c.Project.ID, UserID: user.ID}); err != nil {
			return sqlc.TotpFactor{}, fmt.Errorf("replace authenticator app: %w", err)
		}
	} else if _, err := q.GetConfirmedTotpFactor(ctx, sqlc.GetConfirmedTotpFactorParams{ProjectID: c.Project.ID, UserID: user.ID}); err == nil {
		return sqlc.TotpFactor{}, apierr.AlreadyExists("this user already has an authenticator app")
	} else if !postgres.IsNotFound(err) {
		return sqlc.TotpFactor{}, fmt.Errorf("load authenticator app: %w", err)
	}
	confirmed, err := q.ConfirmTotpFactor(ctx, sqlc.ConfirmTotpFactorParams{Now: now, Step: step, ID: pending.ID})
	if err != nil {
		return sqlc.TotpFactor{}, fmt.Errorf("confirm authenticator app: %w", err)
	}
	if err := s.id.ClearThrottle(ctx, q, c, Throttled(user, FactorTOTP, nil)); err != nil {
		return sqlc.TotpFactor{}, err
	}
	return confirmed, securitylog.Write(ctx, q, c.Event(securitylog.Event{
		Type:   emailauthnv1.EventType_EVENT_TYPE_MFA_TOTP_ENROLLED,
		User:   &user,
		Target: target(c.Project.ID, user.ID, &confirmed.ID),
		Detail: map[string]any{"replaced": replace},
	}))
}

func (s *Service) FirstRecoveryCodes(ctx context.Context, q *sqlc.Queries, c identity.Caller, user sqlc.EndUser, now time.Time) ([]string, error) {
	f, err := SecondFactors(ctx, q, c.Project.ID, user.ID)
	if err != nil {
		return nil, err
	}
	if f.RecoveryCodesIssued > 0 {
		return nil, nil
	}
	return s.issueRecoveryCodes(ctx, q, c, user, now)
}

func (s *Service) issueRecoveryCodes(ctx context.Context, q *sqlc.Queries, c identity.Caller, user sqlc.EndUser, now time.Time) ([]string, error) {
	codes := NewRecoveryCodes()
	hashes := make([][]byte, len(codes))
	for i, code := range codes {
		normalized, _ := NormalizeRecoveryCode(code)
		hashes[i] = HashRecoveryCode(user.ID, normalized)
	}
	if _, err := q.DeleteRecoveryCodes(ctx, sqlc.DeleteRecoveryCodesParams{ProjectID: c.Project.ID, UserID: user.ID}); err != nil {
		return nil, fmt.Errorf("replace recovery codes: %w", err)
	}
	if err := q.CreateRecoveryCodes(ctx, sqlc.CreateRecoveryCodesParams{ProjectID: c.Project.ID, UserID: user.ID, CreatedAt: now, CodeHashes: hashes}); err != nil {
		return nil, fmt.Errorf("store recovery codes: %w", err)
	}
	if err := s.id.ClearThrottle(ctx, q, c, Throttled(user, FactorRecoveryCode, nil)); err != nil {
		return nil, err
	}
	return codes, securitylog.Write(ctx, q, c.Event(securitylog.Event{
		Type:   emailauthnv1.EventType_EVENT_TYPE_MFA_RECOVERY_CODES_GENERATED,
		User:   &user,
		Target: securitylog.Target{Type: "user", ID: &user.ID, Resource: resource.Format(resource.User, c.Project.ID, user.ID)},
		Detail: map[string]any{"count": len(codes)},
	}))
}

func (s *Service) VerifyCode(ctx context.Context, q *sqlc.Queries, projectID uuid.UUID, user sqlc.EndUser, code string, now time.Time) error {
	factor, err := q.GetConfirmedTotpFactor(ctx, sqlc.GetConfirmedTotpFactorParams{ProjectID: projectID, UserID: user.ID})
	if postgres.IsNotFound(err) {
		return NotEnrolled()
	}
	if err != nil {
		return fmt.Errorf("load authenticator app: %w", err)
	}
	key, err := s.keys.Open(secret.PurposeTotpSecret, factor.SecretSealed)
	if err != nil {
		return err
	}
	step, ok := Verify(key, code, now, factor.LastUsedStep)
	if !ok {
		return Incorrect()
	}
	used, err := q.UseTotpStep(ctx, sqlc.UseTotpStepParams{Step: step, Now: now, ID: factor.ID})
	if err != nil {
		return fmt.Errorf("spend authenticator code: %w", err)
	}
	if used == 0 {
		return Incorrect()
	}
	return nil
}

func (s *Service) UseRecoveryCode(ctx context.Context, q *sqlc.Queries, c identity.Caller, user sqlc.EndUser, raw string, now time.Time) (int64, error) {
	normalized, ok := NormalizeRecoveryCode(raw)
	if !ok {
		return 0, RecoveryCodeIncorrect()
	}
	used, err := q.UseRecoveryCode(ctx, sqlc.UseRecoveryCodeParams{Now: now, ProjectID: c.Project.ID, UserID: user.ID, CodeHash: HashRecoveryCode(user.ID, normalized)})
	if err != nil {
		return 0, fmt.Errorf("spend recovery code: %w", err)
	}
	if used == 0 {
		return 0, RecoveryCodeIncorrect()
	}
	f, err := SecondFactors(ctx, q, c.Project.ID, user.ID)
	if err != nil {
		return 0, err
	}
	return f.RecoveryCodes, securitylog.Write(ctx, q, c.Event(securitylog.Event{
		Type:   emailauthnv1.EventType_EVENT_TYPE_MFA_RECOVERY_CODE_USED,
		User:   &user,
		Target: securitylog.Target{Type: "user", ID: &user.ID, Resource: resource.Format(resource.User, c.Project.ID, user.ID)},
		Detail: map[string]any{"remaining": f.RecoveryCodes},
	}))
}

type change struct {
	user    sqlc.EndUser
	policy  sqlc.SignInPolicy
	factors sqlc.GetUserSecondFactorsRow
}

func (s *Service) prepare(ctx context.Context, q *sqlc.Queries, c identity.Caller, userID uuid.UUID) (change, error) {
	user, err := identity.LockUser(ctx, q, c, userID)
	if err != nil {
		return change{}, err
	}
	policy, err := s.id.Policy(ctx, q, c.Project.ID)
	if err != nil {
		return change{}, err
	}
	f, err := SecondFactors(ctx, q, c.Project.ID, user.ID)
	if err != nil {
		return change{}, err
	}
	if err := s.id.RequireRecent(ctx, q, c); err != nil {
		return change{}, err
	}
	return change{user: user, policy: policy, factors: f}, nil
}

func (s *Service) BeginEnrollment(ctx context.Context, c identity.Caller, userID uuid.UUID) (Enrollment, error) {
	var out Enrollment
	err := s.db.Tx(ctx, func(q *sqlc.Queries) error {
		ch, err := s.prepare(ctx, q, c, userID)
		if err != nil {
			return err
		}
		if !Enabled(ch.policy) {
			return notEnabled()
		}
		out, err = s.Begin(ctx, q, c.Project, ch.user, s.id.Now())
		return err
	})
	return out, err
}

func (s *Service) ConfirmEnrollment(ctx context.Context, c identity.Caller, userID uuid.UUID, code string) (sqlc.TotpFactor, []string, error) {
	var factor sqlc.TotpFactor
	var codes []string
	var notice *identity.Outbound
	err := s.db.Tx(ctx, func(q *sqlc.Queries) error {
		ch, err := s.prepare(ctx, q, c, userID)
		if err != nil {
			return err
		}
		if !Enabled(ch.policy) {
			return notEnabled()
		}
		now := s.id.Now()
		factor, err = s.Confirm(ctx, q, c, ch.user, code, now, true)
		if err != nil {
			return err
		}
		if err := s.id.RaiseSession(ctx, q, c, ch.user, identity.AMROTP); err != nil {
			return err
		}
		codes, err = s.FirstRecoveryCodes(ctx, q, c, ch.user, now)
		if err != nil {
			return err
		}
		notice, err = s.QueueNotice(ctx, q, c, ch.user, "", NoticeTOTPEnrolled, 0)
		return err
	})
	if err != nil {
		return sqlc.TotpFactor{}, nil, err
	}
	s.sendNotice(ctx, notice)
	return factor, codes, nil
}

func (s *Service) Remove(ctx context.Context, c identity.Caller, userID uuid.UUID) error {
	var notice *identity.Outbound
	err := s.db.Tx(ctx, func(q *sqlc.Queries) error {
		ch, err := s.prepare(ctx, q, c, userID)
		if err != nil {
			return err
		}
		if !ch.factors.Totp {
			return NotEnrolled()
		}
		notice, err = s.remove(ctx, q, c, ch.factors, identity.Removal{User: ch.user})
		return err
	})
	if err != nil {
		return err
	}
	s.sendNotice(ctx, notice)
	return nil
}

func (s *Service) remove(ctx context.Context, q *sqlc.Queries, c identity.Caller, f sqlc.GetUserSecondFactorsRow, r identity.Removal) (*identity.Outbound, error) {
	if _, err := q.DeleteConfirmedTotpFactor(ctx, sqlc.DeleteConfirmedTotpFactorParams{ProjectID: c.Project.ID, UserID: r.User.ID}); err != nil {
		return nil, fmt.Errorf("delete authenticator app: %w", err)
	}
	if err := q.DeletePendingTotpFactor(ctx, sqlc.DeletePendingTotpFactorParams{ProjectID: c.Project.ID, UserID: r.User.ID}); err != nil {
		return nil, fmt.Errorf("delete pending enrollment: %w", err)
	}
	if err := s.id.ClearThrottle(ctx, q, c, Throttled(r.User, FactorTOTP, nil)); err != nil {
		return nil, err
	}
	codesDeleted := int64(0)
	if f.Passkeys == 0 {
		var err error
		if codesDeleted, err = s.deleteRecoveryCodes(ctx, q, c, r.User); err != nil {
			return nil, err
		}
	}
	if err := securitylog.Write(ctx, q, r.Event(c, emailauthnv1.EventType_EVENT_TYPE_MFA_TOTP_REMOVED, target(c.Project.ID, r.User.ID, nil),
		map[string]any{"recovery_codes_deleted": codesDeleted})); err != nil {
		return nil, err
	}
	return s.QueueNotice(ctx, q, c, r.User, r.Locale, NoticeTOTPRemoved, 0)
}

func (s *Service) deleteRecoveryCodes(ctx context.Context, q *sqlc.Queries, c identity.Caller, user sqlc.EndUser) (int64, error) {
	deleted, err := q.DeleteRecoveryCodes(ctx, sqlc.DeleteRecoveryCodesParams{ProjectID: c.Project.ID, UserID: user.ID})
	if err != nil {
		return 0, fmt.Errorf("delete recovery codes: %w", err)
	}
	return deleted, s.id.ClearThrottle(ctx, q, c, Throttled(user, FactorRecoveryCode, nil))
}

// DeleteRecoveryCodes removes the user's recovery codes alone. The caller holds the user's row.
func (s *Service) DeleteRecoveryCodes(ctx context.Context, q *sqlc.Queries, c identity.Caller, r identity.Removal) error {
	deleted, err := s.deleteRecoveryCodes(ctx, q, c, r.User)
	if err != nil || deleted == 0 {
		return err
	}
	return securitylog.Write(ctx, q, r.Event(c, emailauthnv1.EventType_EVENT_TYPE_MFA_RECOVERY_CODES_REMOVED,
		securitylog.Target{Type: "user", ID: &r.User.ID, Label: r.User.Email, Resource: resource.Format(resource.User, c.Project.ID, r.User.ID)}, map[string]any{"count": deleted}))
}

// RemoveAll removes the user's authenticator app, confirmed or not, and their recovery codes. Their passkeys go
// first, since one they still hold keeps the codes. The caller holds the user's row.
func (s *Service) RemoveAll(ctx context.Context, q *sqlc.Queries, c identity.Caller, r identity.Removal) (*identity.Outbound, error) {
	f, err := SecondFactors(ctx, q, c.Project.ID, r.User.ID)
	if err != nil {
		return nil, err
	}
	if f.Totp {
		return s.remove(ctx, q, c, f, r)
	}
	if err := q.DeletePendingTotpFactor(ctx, sqlc.DeletePendingTotpFactorParams{ProjectID: c.Project.ID, UserID: r.User.ID}); err != nil {
		return nil, fmt.Errorf("delete pending enrollment: %w", err)
	}
	return nil, s.DeleteRecoveryCodes(ctx, q, c, r)
}

func (s *Service) Regenerate(ctx context.Context, c identity.Caller, userID uuid.UUID) ([]string, error) {
	var codes []string
	var notice *identity.Outbound
	err := s.db.Tx(ctx, func(q *sqlc.Queries) error {
		ch, err := s.prepare(ctx, q, c, userID)
		if err != nil {
			return err
		}
		if !HasSecondFactor(ch.factors) {
			return noSecondFactor()
		}
		codes, err = s.issueRecoveryCodes(ctx, q, c, ch.user, s.id.Now())
		if err != nil {
			return err
		}
		notice, err = s.QueueNotice(ctx, q, c, ch.user, "", NoticeRecoveryCodesRegenerated, 0)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.sendNotice(ctx, notice)
	return codes, nil
}
