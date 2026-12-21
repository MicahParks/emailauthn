package flow

import (
	"context"
	"fmt"
	"uuid"

	"connectrpc.com/connect/v2"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/securitylog"
)

func (e *Engine) proved(ctx context.Context, q *sqlc.Queries, s *State, p Proof) error {
	if p.SecondFactor == "" && s.proven() {
		// A second first factor could resolve another user, who would inherit this flow's assurance.
		s.Flow.State = StateFailed
		s.failed = apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_FAILED,
			"this flow already passed a first factor; start a new one")
		return securitylog.Write(ctx, q, s.Caller.Event(securitylog.Event{
			Type:    emailauthnv1.EventType_EVENT_TYPE_SIGN_IN_FAILED,
			Failure: true,
			Reason:  emailauthnv1.ErrorReason_ERROR_REASON_FLOW_FAILED,
			User:    s.User,
			Email:   s.Flow.Email,
			FlowID:  &s.Flow.ID,
			Detail:  map[string]any{"factor": p.FirstFactor, "intent": s.Flow.Intent},
		}))
	}
	s.addAMR(p.AMR...)
	if p.AAL > s.Flow.Aal {
		s.Flow.Aal = p.AAL
	}
	if p.SecondFactor != "" {
		s.Flow.SecondFactor = &p.SecondFactor
		return e.afterPassword(ctx, q, s)
	}
	if p.FirstFactor != "" {
		s.Flow.FirstFactor = &p.FirstFactor
	}
	if p.FirstFactor != factorSocial && upstreamPending(s.Flow) {
		if err := q.ClearFlowUpstream(ctx, s.Flow.ID); err != nil {
			return fmt.Errorf("clear the upstream state: %w", err)
		}
	}
	return e.afterFirstFactor(ctx, q, s)
}

func (e *Engine) afterFirstFactor(ctx context.Context, q *sqlc.Queries, s *State) error {
	if err := e.resolveUser(ctx, q, s); err != nil {
		return err
	}
	if err := e.recordVerified(ctx, q, s); err != nil {
		return err
	}
	if s.accountOnly() {
		return e.complete(ctx, q, s)
	}
	stored, err := e.storedPasswordChange(ctx, q, s)
	if err != nil {
		return err
	}
	reason := ""
	switch {
	case s.Flow.Intent == IntentResetPassword:
		reason = "reset"
	case s.Flow.Intent == IntentSignIn && (s.Flow.UserCreated || s.passwordRemoved) && s.Policy.PasswordEnabled && s.Policy.PasswordAtSignUp != "off" &&
		(s.Flow.FirstFactor == nil || *s.Flow.FirstFactor != "password"):
		reason = "sign_up"
	case stored != "":
		reason = stored
	}
	if reason == "" {
		return e.afterPassword(ctx, q, s)
	}
	s.Flow.PasswordChangeReason = &reason
	if reason == "sign_up" {
		s.Flow.Step = StepNewPassword
		return nil
	}
	return e.afterPassword(ctx, q, s)
}

func (e *Engine) resolveUser(ctx context.Context, q *sqlc.Queries, s *State) error {
	if s.accountOnly() {
		return e.changeAccount(ctx, q, s)
	}
	if s.Flow.Intent == IntentReauthenticate {
		return nil
	}
	if s.provedByEmail() {
		if err := e.resolveProvenAddress(ctx, q, s); err != nil {
			return err
		}
	}
	if s.User == nil {
		return fmt.Errorf("resolve the user of flow %s: a %s proof names no user", s.Flow.ID, *s.Flow.FirstFactor)
	}
	if s.User.BlockedAt != nil {
		return identity.UserBlocked()
	}
	return nil
}

// changeAccount applies what the flow was started for, which a session that has ended can no longer do.
func (e *Engine) changeAccount(ctx context.Context, q *sqlc.Queries, s *State) error {
	if s.Flow.SessionID != nil {
		if _, err := e.id.LockSession(ctx, q, s.Project, *s.Flow.UserID, *s.Flow.SessionID); err != nil {
			return err
		}
	}
	if s.Flow.Intent == IntentLinkIdentity {
		return nil
	}
	if err := e.firstProof(ctx, q, s, *s.User); err != nil {
		return err
	}
	prove := e.id.VerifyAddress
	if s.Flow.Intent == IntentChangeEmail {
		prove = e.id.ReplaceAddress
	}
	return s.proveAddress(prove(ctx, q, s.Caller, s.User.ID, s.Flow.Email, s.Flow.Locale))
}

// resolveProvenAddress answers an emailed proof: the address's user, or a new one.
func (e *Engine) resolveProvenAddress(ctx context.Context, q *sqlc.Queries, s *State) error {
	holder, err := e.lockHolder(ctx, q, s, s.Flow.Email)
	if err != nil {
		return err
	}
	var user sqlc.EndUser
	if holder != nil {
		if user, err = e.proveHeld(ctx, q, s, *holder); err != nil {
			return err
		}
	} else {
		if s.Flow.Intent != IntentSignIn {
			return apierr.NotFound("no user has this address")
		}
		allowed, err := e.signUpAllowed(ctx, q, s, s.Flow.Email)
		if err != nil {
			return err
		}
		if !allowed {
			return signUpsDisabled("this project")
		}
		user, err = e.id.InsertUser(ctx, q, s.Caller, identity.NewUser{Email: s.Flow.Email, EmailVerified: true, Source: identity.SourceSignIn})
		if err != nil {
			return fmt.Errorf("create user: %w", err)
		}
		s.Flow.UserCreated = true
	}
	s.User, s.Flow.UserID = &user, &user.ID
	return nil
}

// proveHeld records an emailed proof of an address the user holds.
func (e *Engine) proveHeld(ctx context.Context, q *sqlc.Queries, s *State, user sqlc.EndUser) (sqlc.EndUser, error) {
	if user.BlockedAt != nil {
		return sqlc.EndUser{}, identity.UserBlocked()
	}
	if err := e.firstProof(ctx, q, s, user); err != nil {
		return sqlc.EndUser{}, err
	}
	verified, err := e.id.VerifyAddress(ctx, q, identity.Caller{Project: s.Project, Origin: s.Caller.Origin}, user.ID, s.Flow.Email, s.Flow.Locale)
	if err != nil {
		return sqlc.EndUser{}, err
	}
	s.Notify(verified.Notice)
	return verified.User, nil
}

// lockUser locks a user a proof names, who may not be the one lock took.
func (e *Engine) lockUser(ctx context.Context, q *sqlc.Queries, s *State, id uuid.UUID) (sqlc.EndUser, error) {
	if s.User != nil && s.User.ID == id {
		return *s.User, nil
	}
	user, err := identity.LockUser(ctx, q, identity.Caller{Project: s.Project}, id)
	if connect.CodeOf(err) == connect.CodeNotFound {
		return sqlc.EndUser{}, errMoved
	}
	return user, err
}

// lockHolder answers the user an address belongs to, locked, or nil when no one has it.
func (e *Engine) lockHolder(ctx context.Context, q *sqlc.Queries, s *State, address string) (*sqlc.EndUser, error) {
	held := sqlc.GetUserEmailByAddressParams{ProjectID: s.Project.ID, Address: address}
	found, err := q.GetUserEmailByAddress(ctx, held)
	if postgres.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("look up the address: %w", err)
	}
	user, err := e.lockUser(ctx, q, s, found.UserID)
	if err != nil {
		return nil, err
	}
	now, err := q.GetUserEmailByAddress(ctx, held)
	if postgres.IsNotFound(err) || (err == nil && now.UserID != user.ID) {
		return nil, errMoved
	}
	if err != nil {
		return nil, fmt.Errorf("look up the address again: %w", err)
	}
	return &user, nil
}

func (e *Engine) afterPassword(ctx context.Context, q *sqlc.Queries, s *State) error {
	if err := e.load(ctx, q, s); err != nil {
		return err
	}
	step := s.Flow.Step
	s.Flow.Step = StepSecondFactor
	hasSecond := len(e.offered(s)) > 0
	s.Flow.Step = step
	required := s.Flow.RequiredAal
	if s.Policy.Mfa == "required" || (hasSecond && (s.Policy.Mfa == "optional" || s.Flow.Intent == IntentResetPassword)) {
		required = 2
	}
	s.Flow.RequiredAal = required
	if s.Flow.Aal >= required {
		return e.passwordOrComplete(ctx, q, s)
	}
	if hasSecond {
		s.Flow.Step = StepSecondFactor
		return nil
	}
	if s.Policy.Mfa == "required" {
		s.Flow.Step = StepEnroll
		return nil
	}
	s.Flow.RequiredAal = s.Flow.Aal
	return e.passwordOrComplete(ctx, q, s)
}

func (e *Engine) passwordOrComplete(ctx context.Context, q *sqlc.Queries, s *State) error {
	if s.Flow.PasswordChangeReason != nil {
		s.Flow.Step = StepNewPassword
		return nil
	}
	if s.Flow.Step != StepEnroll && passkeyOffer(s) {
		s.Flow.Step = StepEnroll
		return nil
	}
	return e.complete(ctx, q, s)
}

func (e *Engine) complete(ctx context.Context, q *sqlc.Queries, s *State) error {
	c := s.Caller
	user := *s.User
	if user.BlockedAt != nil {
		return identity.UserBlocked()
	}
	if s.Flow.Aal >= 2 {
		s.addAMR(identity.AMRMFA)
	}
	s.Flow.State, s.Flow.Step, s.Flow.CompletedAt = StateCompleted, StepDone, &s.Now
	handOver := s.Bound && !s.Flow.ApprovedElsewhere
	if handOver {
		s.Flow.CollectedAt = &s.Now
	}
	origin := c.Origin
	origin.IP, origin.UserAgent = s.Flow.IpAddress, s.Flow.UserAgent
	owner := c
	owner.Origin = origin
	p := &pending{user: user, created: s.Flow.UserCreated}
	auth := identity.Auth{AMR: s.Flow.Amr, AAL: max(s.Flow.Aal, 1), Time: s.Now}
	newDevice := false
	switch s.Flow.Intent {
	case IntentVerifyEmail, IntentChangeEmail, IntentLinkIdentity:
		if handOver {
			s.signIn = p
		}
		return nil
	case IntentReauthenticate:
		session, err := e.id.Reauthenticate(ctx, q, owner, user, *s.Flow.SessionID, auth)
		if err != nil {
			return err
		}
		p.session, p.reauth = &session, true
	default:
		if err := e.id.MarkSignedIn(ctx, q, user.ID, s.Now); err != nil {
			return err
		}
		known, err := e.id.SeeDevice(ctx, q, owner, user, s.Now)
		if err != nil {
			return err
		}
		newDevice = !known && !s.Flow.UserCreated
		if s.Surface != SurfaceHosted && !s.Flow.SkipSession {
			session, seed, err := e.id.InsertSession(ctx, q, owner, user, nil, auth)
			if err != nil {
				return err
			}
			s.Flow.SessionID = &session.ID
			p.session, p.seed = &session, seed
		}
	}
	factors := []string{}
	if s.Flow.FirstFactor != nil {
		factors = append(factors, *s.Flow.FirstFactor)
	}
	if s.Flow.SecondFactor != nil {
		factors = append(factors, *s.Flow.SecondFactor)
	}
	detail := map[string]any{
		"factors":      factors,
		"amr":          s.Flow.Amr,
		"aal":          auth.AAL,
		"intent":       s.Flow.Intent,
		"user_created": s.Flow.UserCreated,
		"new_device":   newDevice,
	}
	socialDetail(s, detail)
	if err := securitylog.Write(ctx, q, owner.Event(securitylog.Event{
		Type:    emailauthnv1.EventType_EVENT_TYPE_SIGN_IN_SUCCEEDED,
		User:    &user,
		Session: p.session,
		FlowID:  &s.Flow.ID,
		Detail:  detail,
	})); err != nil {
		return err
	}
	if newDevice {
		notice, err := e.id.QueueNewDeviceNotice(ctx, q, owner, user, s.Flow.Locale)
		if err != nil {
			return err
		}
		s.Notify(notice)
	}
	if handOver {
		s.signIn = p
	}
	return nil
}

func (e *Engine) collect(ctx context.Context, q *sqlc.Queries, s *State, confirmed bool) error {
	if s.Flow.State != StateCompleted {
		if err := e.usable(s); err != nil {
			return err
		}
		if s.failed != nil {
			return e.save(ctx, q, s)
		}
		return stepInvalid(s.Flow.Step)
	}
	switch {
	case s.Flow.CollectedAt != nil || s.User == nil:
		return apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_COMPLETED, "this flow's result was already taken")
	case !s.Now.Before(s.Flow.ExpiresAt):
		return flowExpired()
	case s.User.BlockedAt != nil:
		return identity.UserBlocked()
	}
	if !confirmed {
		return apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_CONFIRMATION_REQUIRED,
			"this flow was approved from another browser; ask the person to continue as its email, then collect with confirmed")
	}
	s.Flow.CollectedAt = &s.Now
	p := &pending{user: *s.User, created: s.Flow.UserCreated, reauth: s.Flow.Intent == IntentReauthenticate}
	if s.Flow.SessionID != nil && !s.accountOnly() {
		session, err := e.id.LockSession(ctx, q, s.Project, s.User.ID, *s.Flow.SessionID)
		if err != nil {
			return err
		}
		p.session, p.stored = &session, true
	}
	s.signIn = p
	return e.save(ctx, q, s)
}

func (e *Engine) finish(ctx context.Context, s *State) (*SignIn, error) {
	p := s.signIn
	out := &SignIn{User: p.user, UserCreated: p.created, Session: p.session, Secret: s.Caller.Trusted && s.Surface == SurfaceAPI}
	if p.session == nil {
		return out, nil
	}
	var err error
	switch {
	case p.reauth:
		out.Tokens, err = e.id.AccessToken(ctx, s.Project, p.user, *p.session)
	case p.stored:
		out.Tokens, err = e.id.SessionTokens(ctx, s.Project, p.user, *p.session)
	default:
		out.Tokens, err = e.id.IssueTokens(ctx, s.Project, p.user, *p.session, p.seed)
	}
	if err != nil {
		return nil, err
	}
	return out, nil
}
