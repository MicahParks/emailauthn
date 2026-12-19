package identity

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"time"
	"uuid"

	"connectrpc.com/connect/v2"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/clientip"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/securitylog"
)

const (
	ThrottlePassword = "password"

	ThrottleFreeFailures = 5
	ThrottleHardLimit    = 100
	throttleBase         = 30 * time.Second
	throttleCap          = 15 * time.Minute
	throttleIdle         = 24 * time.Hour
)

type Throttled struct {
	Subject string
	Factor  string
	User    *sqlc.EndUser
	Email   string
	FlowID  *uuid.UUID
}

func EmailSubject(address string) string {
	return "email:" + address
}

func UserSubject(id uuid.UUID) string {
	return "user:" + id.String()
}

func ThrottleDelay(failures int32) time.Duration {
	if failures <= ThrottleFreeFailures {
		return 0
	}
	shift := failures - ThrottleFreeFailures - 1
	if shift >= 5 {
		return throttleCap
	}
	return min(throttleBase<<shift, throttleCap)
}

var throttleLockSeconds = func() []int32 {
	seconds := make([]int32, ThrottleHardLimit)
	for i := range seconds {
		seconds[i] = int32(ThrottleDelay(int32(i+1)) / time.Second)
	}
	return seconds
}()

func throttleLocked(row sqlc.CredentialThrottle, now time.Time) bool {
	return row.Failures >= ThrottleHardLimit || (row.LockedUntil != nil && now.Before(*row.LockedUntil))
}

func tooManyAttempts(row sqlc.CredentialThrottle, now time.Time) error {
	err := apierr.New(connect.CodeResourceExhausted, emailauthnv1.ErrorReason_ERROR_REASON_TOO_MANY_ATTEMPTS,
		"too many wrong attempts; this method is locked for now, and the others still work")
	if row.Failures >= ThrottleHardLimit {
		return apierr.New(connect.CodeResourceExhausted, emailauthnv1.ErrorReason_ERROR_REASON_TOO_MANY_ATTEMPTS,
			"too many wrong attempts; this method stays locked until it is reset, so use another way")
	}
	return apierr.WithRetryDelay(err, row.LockedUntil.Sub(now))
}

func (s *Service) CheckThrottle(ctx context.Context, q *sqlc.Queries, c Caller, t Throttled) error {
	row, err := q.GetCredentialThrottle(ctx, sqlc.GetCredentialThrottleParams{ProjectID: c.Project.ID, Subject: t.Subject, Factor: t.Factor})
	if postgres.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("load throttle: %w", err)
	}
	now := s.now()
	if throttleLocked(row, now) {
		return tooManyAttempts(row, now)
	}
	return nil
}

func (s *Service) RecordThrottleFailure(ctx context.Context, q *sqlc.Queries, c Caller, t Throttled) error {
	now := s.now()
	row, err := q.RecordCredentialFailure(ctx, sqlc.RecordCredentialFailureParams{
		ProjectID:   c.Project.ID,
		Subject:     t.Subject,
		Factor:      t.Factor,
		Now:         now,
		LockSeconds: throttleLockSeconds,
		HardLimit:   ThrottleHardLimit,
	})
	if postgres.IsNotFound(err) {
		return s.lockedSinceCheck(ctx, q, c, t, now)
	}
	if err != nil {
		return fmt.Errorf("record failure: %w", err)
	}
	if row.LockedUntil == nil {
		return nil
	}
	detail := map[string]any{"factor": t.Factor, "failures": row.Failures, "locked_until": row.LockedUntil.UTC().Format(time.RFC3339)}
	if row.Failures >= ThrottleHardLimit {
		detail["locked_until"] = ""
	}
	return securitylog.Write(ctx, q, c.Event(securitylog.Event{
		Type:    emailauthnv1.EventType_EVENT_TYPE_SIGN_IN_LOCKED,
		Failure: true,
		Reason:  emailauthnv1.ErrorReason_ERROR_REASON_TOO_MANY_ATTEMPTS,
		User:    t.User,
		Email:   t.Email,
		FlowID:  t.FlowID,
		Detail:  detail,
	}))
}

func (s *Service) RecordThrottleSuccess(ctx context.Context, q *sqlc.Queries, c Caller, t Throttled) error {
	now := s.now()
	cleared, err := q.DeleteUnlockedCredentialThrottle(ctx, sqlc.DeleteUnlockedCredentialThrottleParams{
		ProjectID: c.Project.ID,
		Subject:   t.Subject,
		Factor:    t.Factor,
		HardLimit: ThrottleHardLimit,
		Now:       now,
	})
	if err != nil {
		return fmt.Errorf("clear throttle: %w", err)
	}
	if cleared > 0 {
		return nil
	}
	row, err := q.GetCredentialThrottle(ctx, sqlc.GetCredentialThrottleParams{ProjectID: c.Project.ID, Subject: t.Subject, Factor: t.Factor})
	if postgres.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("load throttle: %w", err)
	}
	if throttleLocked(row, now) {
		return tooManyAttempts(row, now)
	}
	return nil
}

func (s *Service) lockedSinceCheck(ctx context.Context, q *sqlc.Queries, c Caller, t Throttled, now time.Time) error {
	row, err := q.GetCredentialThrottle(ctx, sqlc.GetCredentialThrottleParams{ProjectID: c.Project.ID, Subject: t.Subject, Factor: t.Factor})
	if err != nil {
		return fmt.Errorf("load the throttle that refused a failure: %w", err)
	}
	if !throttleLocked(row, now) {
		return errors.New("the throttle refused a failure while unlocked")
	}
	return tooManyAttempts(row, now)
}

func (s *Service) ClearThrottle(ctx context.Context, q *sqlc.Queries, c Caller, t Throttled) error {
	if err := q.DeleteCredentialThrottle(ctx, sqlc.DeleteCredentialThrottleParams{ProjectID: c.Project.ID, Subject: t.Subject, Factor: t.Factor}); err != nil {
		return fmt.Errorf("clear throttle: %w", err)
	}
	return nil
}

func (s *Service) ClearPasswordThrottles(ctx context.Context, q *sqlc.Queries, projectID, userID uuid.UUID) error {
	if err := q.DeleteUserPasswordThrottles(ctx, sqlc.DeleteUserPasswordThrottlesParams{ProjectID: projectID, UserID: userID}); err != nil {
		return fmt.Errorf("clear password throttles: %w", err)
	}
	return nil
}

func (s *Service) PruneThrottles(ctx context.Context, now time.Time) (int64, error) {
	return s.db.DeleteStaleCredentialThrottles(ctx, sqlc.DeleteStaleCredentialThrottlesParams{
		UntouchedSince: now.Add(-throttleIdle),
		HardLimit:      ThrottleHardLimit,
		Now:            &now,
	})
}

func failedProofKey(ip netip.Addr) string {
	return "failed_proof:ip:" + clientip.Key(ip)
}

func failedProofsExhausted(rules sqlc.AbuseRule, now, window time.Time) error {
	return apierr.WithRetryDelay(apierr.New(connect.CodeResourceExhausted, emailauthnv1.ErrorReason_ERROR_REASON_RATE_LIMITED,
		"too many failed sign-in attempts from this IP address this hour; the limit is %d", rules.FailedSignInsPerIpPerHour), window.Add(time.Hour).Sub(now))
}

func (s *Service) CheckFailedProofs(ctx context.Context, q *sqlc.Queries, rules sqlc.AbuseRule, ip *netip.Addr) error {
	if ip == nil || rules.FailedSignInsPerIpPerHour == 0 {
		return nil
	}
	now := s.now().UTC()
	window := now.Truncate(time.Hour)
	count, err := q.GetRateWindowCount(ctx, sqlc.GetRateWindowCountParams{ProjectID: rules.ProjectID, Key: failedProofKey(*ip), WindowStart: window})
	if err != nil {
		return fmt.Errorf("count failed proofs: %w", err)
	}
	if count < rules.FailedSignInsPerIpPerHour {
		return nil
	}
	return failedProofsExhausted(rules, now, window)
}

func (s *Service) CountFailedProof(ctx context.Context, q *sqlc.Queries, rules sqlc.AbuseRule, ip *netip.Addr) error {
	if ip == nil || rules.FailedSignInsPerIpPerHour == 0 {
		return nil
	}
	now := s.now().UTC()
	window := now.Truncate(time.Hour)
	counted, err := q.ReserveRateWindow(ctx, sqlc.ReserveRateWindowParams{
		ProjectID:   rules.ProjectID,
		Key:         failedProofKey(*ip),
		WindowStart: window,
		MaxCount:    rules.FailedSignInsPerIpPerHour,
	})
	if err != nil {
		return fmt.Errorf("count failed proof: %w", err)
	}
	if counted == 0 {
		return failedProofsExhausted(rules, now, window)
	}
	return nil
}

func (s *Service) RecheckFailedProofs(ctx context.Context, q *sqlc.Queries, rules sqlc.AbuseRule, ip *netip.Addr) error {
	if ip == nil || rules.FailedSignInsPerIpPerHour == 0 {
		return nil
	}
	now := s.now().UTC()
	window := now.Truncate(time.Hour)
	count, err := q.GetRateWindowCountForShare(ctx, sqlc.GetRateWindowCountForShareParams{ProjectID: rules.ProjectID, Key: failedProofKey(*ip), WindowStart: window})
	if postgres.IsNotFound(err) || (err == nil && count < rules.FailedSignInsPerIpPerHour) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("recount failed proofs: %w", err)
	}
	return failedProofsExhausted(rules, now, window)
}
