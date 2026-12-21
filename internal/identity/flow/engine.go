package flow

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
	"github.com/MicahParks/emailauthn/internal/secret"
	"github.com/MicahParks/emailauthn/internal/securitylog"
)

type Hooks struct {
	SignUpAllowed func(ctx context.Context, q *sqlc.Queries, project sqlc.Project, email string) (bool, error)
}

type Factor interface {
	Kinds(s *State) []emailauthnv1.AuthFactor
	Offered(s *State) bool
	Accepts(s *State, in Input) bool
	Apply(ctx context.Context, e *Engine, q *sqlc.Queries, s *State, in Input) (*Proof, error)
}

type Proof struct {
	FirstFactor  string
	SecondFactor string
	AMR          []string
	AAL          int16
}

type Engine struct {
	id      *identity.Service
	db      *postgres.DB
	keys    *secret.Keyring
	hooks   Hooks
	factors []Factor
}

func New(identities *identity.Service, hooks Hooks) *Engine {
	return &Engine{id: identities, db: identities.DB(), keys: identities.Keys(), hooks: hooks, factors: factors()}
}

func tokenInvalid() error {
	return apierr.New(connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_TOKEN_INVALID,
		"this flow does not exist or the flow token is missing or wrong")
}

func stepInvalid(step string) error {
	return apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_STEP_INVALID,
		"that input does not fit the flow's current step, %s", step)
}

func flowExpired() error {
	return apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_EXPIRED, "this flow expired; start a new one")
}

func factorNotEnabled(what string) error {
	return apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FACTOR_NOT_ENABLED, "%s is not enabled for this project", what)
}

func emailNotEnabled() error {
	return factorNotEnabled("email sign-in")
}

func emailSuppressed(email string) error {
	return apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_EMAIL_SUPPRESSED,
		"%s is on this project's suppression list after a bounce or a complaint", email)
}

func signUpsDisabled(scope string) error {
	return apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_SIGN_UPS_DISABLED,
		"no user has this address and sign-ups are disabled for %s", scope)
}

func secretKeyRequired(what string) error {
	return apierr.New(connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_SECRET_KEY_REQUIRED, "%s needs a secret key", what)
}

func (e *Engine) state(ctx context.Context, q *sqlc.Queries, c identity.Caller, surface Surface, f sqlc.Flow) (*State, error) {
	policy, err := e.id.Policy(ctx, q, c.Project.ID)
	if err != nil {
		return nil, err
	}
	rules, err := q.GetAbuseRules(ctx, c.Project.ID)
	if err != nil {
		return nil, fmt.Errorf("load abuse rules: %w", err)
	}
	s := &State{Caller: c, Surface: surface, Project: c.Project, Policy: policy, Rules: rules, Flow: f, Now: e.id.Now(), creator: fixedUser(f), work: &work{}}
	if s.User, err = flowUser(ctx, q, f); err != nil {
		return nil, err
	}
	if s.creator == (uuid.UUID{}) {
		s.Flow.UserID = userID(s.User)
	}
	if f.ID != (uuid.UUID{}) {
		challenge, err := q.GetCurrentChallenge(ctx, f.ID)
		if err != nil && !postgres.IsNotFound(err) {
			return nil, fmt.Errorf("load flow challenge: %w", err)
		}
		if err == nil {
			s.Challenge = &challenge
		}
	}
	if err := loadSocialProviders(ctx, q, s); err != nil {
		return nil, err
	}
	if err := e.load(ctx, q, s); err != nil {
		return nil, err
	}
	return s, nil
}

// flowUser answers whose flow this is. Until its first factor passes, a sign-in or a reset is the flow of
// whoever holds its address now, which may not be who held it when it was identified.
func flowUser(ctx context.Context, q *sqlc.Queries, f sqlc.Flow) (*sqlc.EndUser, error) {
	if f.UserID == nil {
		return nil, nil
	}
	var user sqlc.EndUser
	var err error
	if f.Aal == 0 && fixedUser(f) == (uuid.UUID{}) {
		user, err = q.GetEndUserByAddress(ctx, sqlc.GetEndUserByAddressParams{ProjectID: f.ProjectID, Address: f.Email})
	} else {
		user, err = q.GetEndUser(ctx, sqlc.GetEndUserParams{ProjectID: f.ProjectID, ID: *f.UserID})
	}
	if postgres.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load flow user: %w", err)
	}
	return &user, nil
}

func userID(user *sqlc.EndUser) *uuid.UUID {
	if user == nil {
		return nil
	}
	return &user.ID
}

func sameUser(a, b *sqlc.EndUser) bool {
	return (a == nil) == (b == nil) && (a == nil || a.ID == b.ID)
}

type Loader interface {
	Load(ctx context.Context, e *Engine, q *sqlc.Queries, s *State) error
}

func (e *Engine) load(ctx context.Context, q *sqlc.Queries, s *State) error {
	if s.User == nil || (!s.proven() && s.Flow.Intent != IntentReauthenticate) {
		return nil
	}
	for _, f := range e.factors {
		if l, ok := f.(Loader); ok {
			if err := l.Load(ctx, e, q, s); err != nil {
				return err
			}
		}
	}
	return nil
}

func (e *Engine) save(ctx context.Context, q *sqlc.Queries, s *State) error {
	preparePasskey(s)
	f := s.Flow
	if fixedUser(f) != s.creator {
		return fmt.Errorf("save flow %s: the user of a %s flow changed", f.ID, f.Intent)
	}
	if f.Amr == nil {
		f.Amr = []string{}
	}
	saved, err := q.UpdateFlow(ctx, sqlc.UpdateFlowParams{
		ID:                   f.ID,
		Intent:               f.Intent,
		State:                f.State,
		Step:                 f.Step,
		Email:                f.Email,
		UserID:               f.UserID,
		SessionID:            f.SessionID,
		Inert:                f.Inert,
		UserCreated:          f.UserCreated,
		RequiredAal:          f.RequiredAal,
		Amr:                  f.Amr,
		Aal:                  f.Aal,
		FirstFactor:          f.FirstFactor,
		SecondFactor:         f.SecondFactor,
		PasswordChangeReason: f.PasswordChangeReason,
		CaptchaPassedAt:      f.CaptchaPassedAt,
		FailedAttempts:       f.FailedAttempts,
		CompletedAt:          f.CompletedAt,
		CollectedAt:          f.CollectedAt,
		PasskeyChallenge:     f.PasskeyChallenge,
		PasskeyCeremony:      f.PasskeyCeremony,
	})
	if err != nil {
		return fmt.Errorf("save flow: %w", err)
	}
	s.Flow = saved
	return nil
}

func (e *Engine) identify(ctx context.Context, q *sqlc.Queries, s *State, raw string) error {
	switch s.Flow.Intent {
	case IntentSignIn, IntentResetPassword, IntentVerifyEmail, IntentChangeEmail:
	default:
		return fmt.Errorf("identify: a %s flow is not identified by an address", s.Flow.Intent)
	}
	email, err := identity.NormalizeEmail(raw)
	if err != nil {
		return err
	}
	s.Flow.Email = email
	s.Flow.Step = StepFirstFactor
	refuse := func(err error) error {
		if s.Caller.Trusted {
			return err
		}
		s.Flow.Inert = true
		return nil
	}
	if s.Flow.Intent == IntentVerifyEmail || s.Flow.Intent == IntentChangeEmail {
		held, err := q.GetUserEmailByAddress(ctx, sqlc.GetUserEmailByAddressParams{ProjectID: s.Project.ID, Address: email})
		if err != nil && !postgres.IsNotFound(err) {
			return fmt.Errorf("look up address: %w", err)
		}
		own := err == nil && held.UserID == *s.Flow.UserID
		switch {
		case own && held.IsPrimary && s.Flow.Intent == IntentChangeEmail:
			return identity.AddressHeld()
		case own:
			return nil
		// Before the address's own state, or the answer would tell a user which addresses others have.
		case s.Flow.Intent == IntentVerifyEmail && s.Policy.OneEmailPerUser:
			return identity.OneEmailPerUser()
		case err == nil:
			return refuse(identity.EmailInUse())
		}
		return nil
	}
	suppressed, err := s.suppressed(ctx, q)
	if err != nil {
		return err
	}
	if suppressed {
		return refuse(emailSuppressed(email))
	}
	user, err := q.GetEndUserByAddress(ctx, sqlc.GetEndUserByAddressParams{ProjectID: s.Project.ID, Address: email})
	switch {
	case postgres.IsNotFound(err):
		if s.Flow.Intent == IntentResetPassword {
			return refuse(apierr.New(connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND, "no user has this address"))
		}
		allowed, err := e.signUpAllowed(ctx, q, s, email)
		if err != nil {
			return err
		}
		if !allowed {
			return refuse(signUpsDisabled("this project"))
		}
		return nil
	case err != nil:
		return fmt.Errorf("look up user by email: %w", err)
	case user.BlockedAt != nil:
		return refuse(identity.UserBlocked())
	}
	s.User = &user
	s.Flow.UserID = &user.ID
	return nil
}

func (e *Engine) signUpAllowed(ctx context.Context, q *sqlc.Queries, s *State, email string) (bool, error) {
	if e.hooks.SignUpAllowed != nil {
		return e.hooks.SignUpAllowed(ctx, q, s.Project, email)
	}
	return s.Policy.SignUpsEnabled, nil
}

func (s *State) suppressed(ctx context.Context, q *sqlc.Queries) (bool, error) {
	if s.Project.System {
		return false, nil
	}
	suppressed, err := q.IsSuppressed(ctx, sqlc.IsSuppressedParams{ProjectID: s.Project.ID, Email: s.Flow.Email})
	if err != nil {
		return false, fmt.Errorf("check suppression list: %w", err)
	}
	return suppressed, nil
}

// find reads a flow the caller holds, without locking it.
func (e *Engine) find(ctx context.Context, q *sqlc.Queries, c identity.Caller, surface Surface, id uuid.UUID, b Binding) (sqlc.Flow, error) {
	f, err := q.GetFlow(ctx, sqlc.GetFlowParams{ProjectID: c.Project.ID, ID: id})
	if err != nil && !postgres.IsNotFound(err) {
		return sqlc.Flow{}, fmt.Errorf("load flow: %w", err)
	}
	if err != nil || f.Surface != string(surface) || !e.bound(f, c, b) {
		return sqlc.Flow{}, tokenInvalid()
	}
	return f, nil
}

// lock takes the flow's user, then the flow found, and reads both again. Every transaction that changes a
// user takes their row first, so one that cancels a user's flows never waits for a flow that waits for it.
func (e *Engine) lock(ctx context.Context, q *sqlc.Queries, c identity.Caller, surface Surface, found sqlc.Flow) (*State, error) {
	user, err := flowUser(ctx, q, found)
	if err != nil {
		return nil, err
	}
	if user != nil {
		if _, err := q.GetEndUserForUpdate(ctx, sqlc.GetEndUserForUpdateParams{ProjectID: found.ProjectID, ID: user.ID}); err != nil && !postgres.IsNotFound(err) {
			return nil, fmt.Errorf("lock the flow's user: %w", err)
		}
	}
	f, err := q.GetFlowForUpdate(ctx, sqlc.GetFlowForUpdateParams{ProjectID: found.ProjectID, ID: found.ID})
	if postgres.IsNotFound(err) {
		return nil, tokenInvalid()
	}
	if err != nil {
		return nil, fmt.Errorf("lock flow: %w", err)
	}
	s, err := e.state(ctx, q, c, surface, f)
	if err != nil {
		return nil, err
	}
	if !sameUser(s.User, user) {
		return nil, errMoved
	}
	return s, nil
}

func (e *Engine) findAndLock(ctx context.Context, q *sqlc.Queries, c identity.Caller, surface Surface, id uuid.UUID, b Binding) (*State, error) {
	f, err := e.find(ctx, q, c, surface, id, b)
	if err != nil {
		return nil, err
	}
	s, err := e.lock(ctx, q, c, surface, f)
	if err != nil {
		return nil, err
	}
	s.Bound, s.binding = true, b
	return s, nil
}

func (e *Engine) Get(ctx context.Context, c identity.Caller, surface Surface, id uuid.UUID, b Binding) (Result, error) {
	f, err := e.find(ctx, e.db.Queries, c, surface, id, b)
	if err != nil {
		return Result{}, err
	}
	s, err := e.state(ctx, e.db.Queries, c, surface, f)
	if err != nil {
		return Result{}, err
	}
	if s.Flow.State == StateActive && !s.Now.Before(s.Flow.ExpiresAt) {
		s.Flow.State = StateExpired
	}
	return e.result(s), nil
}

func (e *Engine) usable(s *State) error {
	switch s.Flow.State {
	case StateCompleted:
		return apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_COMPLETED, "this flow already completed")
	case StateFailed:
		return apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_FAILED, "this flow failed after too many attempts; start a new one")
	case StateExpired, StateCancelled:
		if s.endedByBlock() {
			return identity.UserBlocked()
		}
		return apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_EXPIRED, "this flow expired or was cancelled; start a new one")
	}
	if !s.Now.Before(s.Flow.ExpiresAt) {
		s.Flow.State = StateExpired
		s.failed = flowExpired()
	}
	return nil
}

func (e *Engine) Advance(ctx context.Context, c identity.Caller, surface Surface, id uuid.UUID, b Binding, in Input) (_ Result, err error) {
	began := time.Now()
	checked := false
	defer func() {
		if checked && err != nil {
			e.id.AwaitPasswordFloor(ctx, began)
		}
	}()
	var res Result
	w := &work{}
	s, err := e.run(ctx, c, in.CaptchaToken, w, func() (s *State, err error) {
		if err := e.workAhead(ctx, c, surface, id, b, in, w); err != nil {
			return nil, err
		}
		checked = checked || w.checked != nil
		err = e.db.Tx(ctx, func(q *sqlc.Queries) error {
			var err error
			if s, err = e.findAndLock(ctx, q, c, surface, id, b); err != nil {
				return err
			}
			s.work = w
			if in.Kind == InputCollect {
				if err := e.collect(ctx, q, s, in.Confirmed); err != nil {
					return err
				}
				res = e.result(s)
				return nil
			}
			if err := e.usable(s); err != nil {
				return err
			}
			if s.failed == nil {
				if err := e.dispatch(ctx, q, s, in); err != nil {
					return err
				}
			}
			if err := e.save(ctx, q, s); err != nil {
				return err
			}
			res = e.result(s)
			return nil
		})
		return s, err
	})
	if err != nil {
		return Result{}, err
	}
	e.id.SendNotices(ctx, s.notices...)
	if err := e.id.Send(ctx, c, s.outbound); err != nil {
		return Result{}, err
	}
	if s.failed != nil {
		return Result{}, s.failed
	}
	if s.signIn != nil {
		res.SignIn, err = e.finish(ctx, s)
		if err != nil {
			return Result{}, err
		}
	}
	return res, nil
}

func (e *Engine) dispatch(ctx context.Context, q *sqlc.Queries, s *State, in Input) error {
	switch in.Kind {
	case InputCancel:
		s.Flow.State = StateCancelled
		return nil
	case InputIdentify:
		if s.Flow.Step != StepIdentify {
			return stepInvalid(s.Flow.Step)
		}
		if err := e.identify(ctx, q, s, in.Email); err != nil {
			return err
		}
		if e.emailAtOnce(s) {
			return e.sendEmail(ctx, q, s, SendEmail{})
		}
		return nil
	case InputRestart:
		if s.Flow.Intent != IntentSignIn || s.proven() || (s.Flow.Step != StepIdentify && s.Flow.Step != StepFirstFactor) {
			return stepInvalid(s.Flow.Step)
		}
		if err := q.SupersedeChallenges(ctx, sqlc.SupersedeChallengesParams{FlowID: s.Flow.ID, SupersededAt: &s.Now}); err != nil {
			return fmt.Errorf("supersede challenges: %w", err)
		}
		s.Flow.Step, s.Flow.Email, s.Flow.Inert, s.Flow.UserID, s.Flow.CaptchaPassedAt = StepIdentify, "", false, nil, nil
		s.User, s.Challenge = nil, nil
		return nil
	case InputForgotPassword:
		if s.Flow.Intent != IntentSignIn || s.Flow.Step != StepFirstFactor || s.proven() {
			return stepInvalid(s.Flow.Step)
		}
		if !s.Policy.PasswordEnabled {
			return factorNotEnabled("password sign-in")
		}
		intent, inert := s.Flow.Intent, s.Flow.Inert
		s.Flow.Intent = IntentResetPassword
		if s.User == nil {
			s.Flow.Inert = true
		}
		if err := e.sendEmail(ctx, q, s, SendEmail{}); err != nil {
			return err
		}
		if s.failed != nil {
			s.Flow.Intent, s.Flow.Inert = intent, inert
		}
		return nil
	case InputSkip:
		switch {
		case s.Flow.Step == StepNewPassword && s.passwordSkippable():
			s.Flow.PasswordChangeReason = nil
			return e.afterPassword(ctx, q, s)
		case s.Flow.Step == StepEnroll && s.Flow.Aal >= s.Flow.RequiredAal:
			if err := dismissPasskeyOffer(ctx, q, s); err != nil {
				return err
			}
			return e.passwordOrComplete(ctx, q, s)
		}
		return stepInvalid(s.Flow.Step)
	}
	factor, proofInput := proofFactors[in.Kind]
	if proofInput {
		if err := e.id.CheckFailedProofs(ctx, q, s.Rules, s.Caller.Origin.IP); err != nil {
			return e.block(ctx, q, s, factor, err)
		}
	}
	for _, f := range e.factors {
		if !f.Accepts(s, in) {
			continue
		}
		proof, err := f.Apply(ctx, e, q, s, in)
		if err != nil || proof == nil {
			return err
		}
		if err := e.proved(ctx, q, s, *proof); err != nil || !proofInput {
			return err
		}
		return e.id.RecheckFailedProofs(ctx, q, s.Rules, s.Caller.Origin.IP)
	}
	switch in.Kind {
	case InputSendEmail, InputEmailCode:
		if s.Flow.Step == StepFirstFactor && s.emailOff() {
			return emailNotEnabled()
		}
		return stepInvalid(s.Flow.Step)
	}
	return factorNotEnabled(string(in.Kind))
}

func (e *Engine) block(ctx context.Context, q *sqlc.Queries, s *State, factor string, err error) error {
	reason := apierr.ReasonOf(err)
	if reason == emailauthnv1.ErrorReason_ERROR_REASON_UNSPECIFIED {
		return err
	}
	s.failed = err
	return securitylog.Write(ctx, q, s.Caller.Event(securitylog.Event{
		Type:    emailauthnv1.EventType_EVENT_TYPE_SIGN_IN_BLOCKED,
		Failure: true,
		Reason:  reason,
		User:    s.User,
		Email:   s.Flow.Email,
		FlowID:  &s.Flow.ID,
		Detail:  map[string]any{"factor": factor},
	}))
}

func (e *Engine) fail(ctx context.Context, q *sqlc.Queries, s *State, factor string, err error) error {
	s.Flow.FailedAttempts++
	if countErr := e.id.CountFailedProof(ctx, q, s.Rules, s.Caller.Origin.IP); countErr != nil {
		return countErr
	}
	reason := apierr.ReasonOf(err)
	if writeErr := securitylog.Write(ctx, q, s.Caller.Event(securitylog.Event{
		Type:    emailauthnv1.EventType_EVENT_TYPE_SIGN_IN_FAILED,
		Failure: true,
		Reason:  reason,
		User:    s.User,
		Email:   s.Flow.Email,
		FlowID:  &s.Flow.ID,
		Detail:  map[string]any{"factor": factor, "intent": s.Flow.Intent},
	})); writeErr != nil {
		return writeErr
	}
	if s.Flow.FailedAttempts >= s.Flow.MaxFailedAttempts {
		s.Flow.State = StateFailed
		s.failed = apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_FAILED,
			"too many failed attempts; this flow failed, so start a new one")
		return nil
	}
	s.failed = err
	return nil
}
