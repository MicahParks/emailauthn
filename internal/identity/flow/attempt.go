package flow

import (
	"context"
	"errors"

	"connectrpc.com/connect/v2"

	"github.com/MicahParks/emailauthn/internal/credential/password"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/postgres"
)

const maxAttempts = 3

var (
	// errCaptchaDue asks run to verify the CAPTCHA with no transaction open, then try again.
	errCaptchaDue = errors.New("a CAPTCHA must be verified before this transaction")
	// errMoved says the flow's address or user changed while the transaction waited for them.
	errMoved = connect.NewError(connect.CodeUnavailable, "this account changed during this attempt; try again")
)

// work is an input's slow half, done with no transaction open, so no pooled connection or row lock waits
// on the CAPTCHA provider, a hashing slot, or the breach range API. A CAPTCHA verdict carries over from one
// attempt to the next, since a token is spent once.
type work struct {
	captchaChecked bool
	captcha        error
	checked        *password.Checked
	prepared       *password.Prepared
}

func (e *Engine) verifyCaptcha(ctx context.Context, c identity.Caller, s *State, token string, w *work) {
	w.captchaChecked, w.captcha = true, e.id.CheckCaptcha(ctx, c, s.Rules, token)
}

func captchaDue(s *State) bool {
	return s.Publishable() && s.Flow.CaptchaPassedAt == nil && s.Rules.CaptchaProvider != "none"
}

// passCaptcha applies the verdict on this input's CAPTCHA, where the flow still owes one.
func passCaptcha(s *State) error {
	if !captchaDue(s) {
		return nil
	}
	if !s.work.captchaChecked {
		return errCaptchaDue
	}
	if s.work.captcha == nil {
		s.Flow.CaptchaPassedAt = &s.Now
	}
	return s.work.captcha
}

// outdated says a concurrent request changed what the transaction read, so another attempt answers from
// what is there now: a password, the flow's user or address, or a row both wanted to create.
func outdated(err error) bool {
	return errors.Is(err, password.ErrChanged) || errors.Is(err, errMoved) || postgres.IsUniqueViolation(err)
}

// run makes attempts until one holds. attempt answers the state its transaction reached.
func (e *Engine) run(ctx context.Context, c identity.Caller, token string, w *work, attempt func() (*State, error)) (*State, error) {
	for tries := 1; ; {
		s, err := attempt()
		switch {
		case errors.Is(err, errCaptchaDue):
			e.verifyCaptcha(ctx, c, s, token, w)
		case outdated(err) && tries < maxAttempts:
			tries++
		default:
			return s, err
		}
	}
}
