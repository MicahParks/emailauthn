package flow

import (
	"context"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/credential/totp"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/wire"
)

type totpFactor struct{}

func secondFactorAsked(s *State) bool {
	return s.Policy.Mfa != "off" || s.Flow.Intent == IntentResetPassword || s.Flow.RequiredAal >= 2
}

func (e *Engine) throttledCode(ctx context.Context, q *sqlc.Queries, s *State, factor string, incorrect emailauthnv1.ErrorReason, check func() error) (bool, error) {
	throttled := totp.Throttled(*s.User, factor, &s.Flow.ID)
	if err := e.id.CheckThrottle(ctx, q, s.Caller, throttled); err != nil {
		if apierr.ReasonOf(err) == emailauthnv1.ErrorReason_ERROR_REASON_TOO_MANY_ATTEMPTS {
			s.Fail(err)
			return false, nil
		}
		return false, err
	}
	err := check()
	if apierr.ReasonOf(err) == incorrect {
		if err := e.id.RecordThrottleFailure(ctx, q, s.Caller, throttled); err != nil {
			return false, err
		}
		return false, e.fail(ctx, q, s, factor, err)
	}
	if err != nil {
		return false, err
	}
	return true, e.id.RecordThrottleSuccess(ctx, q, s.Caller, throttled)
}

func (totpFactor) Load(ctx context.Context, _ *Engine, q *sqlc.Queries, s *State) error {
	f, err := totp.SecondFactors(ctx, q, s.Project.ID, s.User.ID)
	if err != nil {
		return err
	}
	s.Enrolled = Enrolled{TOTP: f.Totp, RecoveryCodes: f.RecoveryCodes, Passkeys: f.Passkeys}
	return nil
}

func (totpFactor) Kinds(*State) []emailauthnv1.AuthFactor {
	return []emailauthnv1.AuthFactor{emailauthnv1.AuthFactor_AUTH_FACTOR_TOTP}
}

func (totpFactor) Offered(s *State) bool {
	switch s.Flow.Step {
	case StepSecondFactor:
		return s.Policy.MfaTotp && secondFactorAsked(s) && s.Enrolled.TOTP
	case StepEnroll:
		return totp.Enabled(s.Policy) && !s.Enrolled.TOTP
	}
	return false
}

func (totpFactor) Accepts(_ *State, in Input) bool {
	switch in.Kind {
	case InputTotpCode, InputBeginTotp, InputConfirmTotp:
		return true
	}
	return false
}

func (f totpFactor) Apply(ctx context.Context, e *Engine, q *sqlc.Queries, s *State, in Input) (*Proof, error) {
	want := StepSecondFactor
	if in.Kind != InputTotpCode {
		want = StepEnroll
	}
	if s.Flow.Step != want {
		return nil, stepInvalid(s.Flow.Step)
	}
	if !f.Offered(s) {
		if !s.Policy.MfaTotp || !secondFactorAsked(s) || (want == StepEnroll && !totp.Enabled(s.Policy)) {
			return nil, factorNotEnabled("an authenticator app")
		}
		if want == StepSecondFactor {
			return nil, totp.NotEnrolled()
		}
		return nil, apierr.AlreadyExists("this user already has an authenticator app")
	}
	svc := totp.New(e.id)
	switch in.Kind {
	case InputBeginTotp:
		enrollment, err := svc.Begin(ctx, q, s.Project, *s.User, s.Now)
		if err != nil {
			return nil, err
		}
		s.TotpEnrollment = wire.TotpEnrollment(enrollment.Secret, enrollment.URI, enrollment.ExpiresAt)
		return nil, nil
	case InputConfirmTotp:
		return f.confirm(ctx, svc, q, s, in.Value)
	}
	return f.verify(ctx, e, svc, q, s, in.Value)
}

func (totpFactor) confirm(ctx context.Context, svc *totp.Service, q *sqlc.Queries, s *State, code string) (*Proof, error) {
	if _, err := svc.Confirm(ctx, q, s.Caller, *s.User, code, s.Now, false); err != nil {
		return nil, err
	}
	codes, err := svc.FirstRecoveryCodes(ctx, q, s.Caller, *s.User, s.Now)
	if err != nil {
		return nil, err
	}
	s.RecoveryCodes = codes
	notice, err := svc.QueueNotice(ctx, q, s.Caller, *s.User, s.Flow.Locale, totp.NoticeTOTPEnrolled, 0)
	if err != nil {
		return nil, err
	}
	s.Notify(notice)
	return &Proof{SecondFactor: totp.FactorTOTP, AMR: []string{identity.AMROTP}, AAL: 2}, nil
}

func (totpFactor) verify(ctx context.Context, e *Engine, svc *totp.Service, q *sqlc.Queries, s *State, code string) (*Proof, error) {
	passed, err := e.throttledCode(ctx, q, s, totp.FactorTOTP, emailauthnv1.ErrorReason_ERROR_REASON_TOTP_INCORRECT, func() error {
		return svc.VerifyCode(ctx, q, s.Project.ID, *s.User, code, s.Now)
	})
	if !passed || err != nil {
		return nil, err
	}
	return &Proof{SecondFactor: totp.FactorTOTP, AMR: []string{identity.AMROTP}, AAL: 2}, nil
}
