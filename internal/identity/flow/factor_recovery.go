package flow

import (
	"context"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/credential/totp"
	"github.com/MicahParks/emailauthn/internal/identity"
)

type recoveryFactor struct{}

func (recoveryFactor) Kinds(*State) []emailauthnv1.AuthFactor {
	return []emailauthnv1.AuthFactor{emailauthnv1.AuthFactor_AUTH_FACTOR_RECOVERY_CODE}
}

func (recoveryFactor) Offered(s *State) bool {
	return s.Flow.Step == StepSecondFactor && secondFactorAsked(s) && s.Enrolled.RecoveryCodes > 0 &&
		(totpFactor{}.Offered(s) || passkeyFactor{}.Offered(s))
}

func (recoveryFactor) Accepts(_ *State, in Input) bool {
	return in.Kind == InputRecoveryCode
}

func (recoveryFactor) Apply(ctx context.Context, e *Engine, q *sqlc.Queries, s *State, in Input) (*Proof, error) {
	if s.Flow.Step != StepSecondFactor {
		return nil, stepInvalid(s.Flow.Step)
	}
	if !secondFactorAsked(s) {
		return nil, factorNotEnabled("a second factor")
	}
	svc := totp.New(e.id)
	var remaining int64
	passed, err := e.throttledCode(ctx, q, s, totp.FactorRecoveryCode, emailauthnv1.ErrorReason_ERROR_REASON_RECOVERY_CODE_INCORRECT, func() error {
		var err error
		remaining, err = svc.UseRecoveryCode(ctx, q, s.Caller, *s.User, in.Value, s.Now)
		return err
	})
	if !passed || err != nil {
		return nil, err
	}
	s.Enrolled.RecoveryCodes = remaining
	notice, err := svc.QueueNotice(ctx, q, s.Caller, *s.User, s.Flow.Locale, totp.NoticeRecoveryCodeUsed, int(remaining))
	if err != nil {
		return nil, err
	}
	s.Notify(notice)
	return &Proof{SecondFactor: totp.FactorRecoveryCode, AMR: []string{identity.AMRRecovery}, AAL: 2}, nil
}
