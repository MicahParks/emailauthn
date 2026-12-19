package flow

import (
	"context"
	"uuid"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/credential/password"
	"github.com/MicahParks/emailauthn/internal/identity"
)

func passwordAttempt(s *State, in Input) password.Attempt {
	a := password.Attempt{Address: s.Flow.Email, Password: in.Value, FlowID: &s.Flow.ID}
	if !s.Flow.Inert {
		a.User = s.User
	}
	return a
}

// workAhead reads the flow as Advance's transaction will find it and, when the input would reach the hash
// there, does the work ahead: a password's CAPTCHA, verification, rehash, and breach recheck; a new
// password's policy, breach check, and hash. Anything that refuses the input first is left to the
// transaction, which answers it without the work.
func (e *Engine) workAhead(ctx context.Context, c identity.Caller, surface Surface, id uuid.UUID, b Binding, in Input, w *work) error {
	w.checked, w.prepared = nil, nil
	if in.Kind != InputPassword && in.Kind != InputNewPassword {
		return nil
	}
	var s *State
	if err := e.db.Tx(ctx, func(q *sqlc.Queries) error {
		var err error
		s, err = e.findAndLock(ctx, q, c, surface, id, b)
		return err
	}); err != nil || e.usable(s) != nil || s.failed != nil {
		return nil
	}
	svc := password.New(e.id)
	if in.Kind == InputNewPassword {
		if s.Flow.Step != StepNewPassword || s.Flow.PasswordChangeReason == nil || s.User == nil {
			return nil
		}
		var err error
		w.prepared, err = svc.Prepare(ctx, c, s.Policy, *s.User, in.Value)
		return err
	}
	if !(passwordFactor{}).Accepts(s, in) || s.Flow.Step != StepFirstFactor {
		return nil
	}
	if err := e.id.CheckFailedProofs(ctx, e.db.Queries, s.Rules, c.Origin.IP); err != nil {
		return nil
	}
	if captchaDue(s) {
		if !w.captchaChecked {
			e.verifyCaptcha(ctx, c, s, in.CaptchaToken, w)
		}
		if w.captcha != nil {
			return nil
		}
	}
	checked, err := svc.Check(ctx, c, &s.Policy, passwordAttempt(s, in))
	if apierr.ReasonOf(err) == emailauthnv1.ErrorReason_ERROR_REASON_TOO_MANY_ATTEMPTS {
		return nil
	}
	if err != nil {
		return err
	}
	w.checked = checked
	return nil
}

type passwordFactor struct{}

func (passwordFactor) Kinds(*State) []emailauthnv1.AuthFactor {
	return []emailauthnv1.AuthFactor{emailauthnv1.AuthFactor_AUTH_FACTOR_PASSWORD}
}

func (passwordFactor) Offered(s *State) bool {
	if !s.Policy.PasswordEnabled || (s.Flow.Intent != IntentSignIn && s.Flow.Intent != IntentReauthenticate) {
		return false
	}
	return s.Flow.Step == StepIdentify || s.Flow.Step == StepFirstFactor
}

func (passwordFactor) Accepts(s *State, in Input) bool {
	switch in.Kind {
	case InputPassword:
		return s.Policy.PasswordEnabled && (s.Flow.Intent == IntentSignIn || s.Flow.Intent == IntentReauthenticate)
	case InputNewPassword:
		return true
	}
	return false
}

func (f passwordFactor) Apply(ctx context.Context, e *Engine, q *sqlc.Queries, s *State, in Input) (*Proof, error) {
	if in.Kind == InputNewPassword {
		return nil, f.newPassword(ctx, e, q, s)
	}
	if s.Flow.Step != StepFirstFactor {
		return nil, stepInvalid(s.Flow.Step)
	}
	if err := passCaptcha(s); err != nil {
		return nil, e.block(ctx, q, s, "password", err)
	}
	cred, err := password.New(e.id).Record(ctx, q, s.Caller, passwordAttempt(s, in), s.work.checked)
	if err != nil {
		return nil, err
	}
	if cred == nil {
		return nil, e.fail(ctx, q, s, "password", password.Incorrect())
	}
	return &Proof{FirstFactor: "password", AMR: []string{identity.AMRPassword}, AAL: 1}, nil
}

func (passwordFactor) newPassword(ctx context.Context, e *Engine, q *sqlc.Queries, s *State) error {
	if s.Flow.Step != StepNewPassword || s.Flow.PasswordChangeReason == nil || s.User == nil {
		return stepInvalid(s.Flow.Step)
	}
	if s.work.prepared == nil {
		return password.ErrChanged
	}
	reason := *s.Flow.PasswordChangeReason
	change := password.Change{User: *s.User, New: s.work.prepared, Locale: s.Flow.Locale, FlowID: &s.Flow.ID, Cause: reason}
	switch reason {
	case "sign_up":
		change.Event = emailauthnv1.EventType_EVENT_TYPE_PASSWORD_SET
	case "reset":
		change.Event, change.Revoke, change.Notify = emailauthnv1.EventType_EVENT_TYPE_PASSWORD_RESET, true, true
	default:
		change.Event, change.Revoke, change.Notify = emailauthnv1.EventType_EVENT_TYPE_PASSWORD_CHANGED, true, true
	}
	_, notice, err := password.New(e.id).Set(ctx, q, s.Caller, s.Policy, change)
	if password.Recorded(err) {
		s.failed = err
		return nil
	}
	if err != nil {
		return err
	}
	s.Notify(notice)
	s.Flow.PasswordChangeReason = nil
	return e.afterPassword(ctx, q, s)
}

func (e *Engine) storedPasswordChange(ctx context.Context, q *sqlc.Queries, s *State) (string, error) {
	if s.User == nil {
		return "", nil
	}
	if s.provedByEmail() {
		throttled := identity.Throttled{Subject: identity.EmailSubject(s.Flow.Email), Factor: identity.ThrottlePassword}
		if err := e.id.ClearThrottle(ctx, q, s.Caller, throttled); err != nil {
			return "", err
		}
	}
	if s.Flow.Intent != IntentSignIn || s.Flow.UserCreated || !s.Policy.PasswordEnabled {
		return "", nil
	}
	cred, err := password.New(e.id).Credential(ctx, q, s.Project.ID, s.User.ID)
	if err != nil {
		return "", err
	}
	return password.StoredChange(cred), nil
}

var proofFactors = map[InputKind]string{
	InputEmailCode:        "email_code",
	InputPassword:         "password",
	InputTotpCode:         "totp",
	InputRecoveryCode:     "recovery_code",
	InputPasskeyAssertion: "passkey",
}
