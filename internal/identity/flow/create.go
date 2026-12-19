package flow

import (
	"context"
	"fmt"
	"strings"
	"uuid"

	"connectrpc.com/connect/v2"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/securitylog"
)

type CreateParams struct {
	Intent       string
	Email        string
	SendEmail    *SendEmail
	UserID       *uuid.UUID
	SessionID    *uuid.UUID
	MinAAL       int32
	Locale       string
	CaptchaToken string
	SkipSession  bool
	RequestID    string
	LinkURL      string

	OfferEnrollment bool
}

func (e *Engine) checkCreate(c identity.Caller, p *CreateParams) error {
	if !c.Trusted {
		switch {
		case p.SkipSession:
			return secretKeyRequired("skip_session")
		case p.RequestID != "":
			return secretKeyRequired("request_id")
		case p.SendEmail != nil && p.SendEmail.Returned:
			return secretKeyRequired("EMAIL_DELIVERY_RETURNED, which returns the credentials,")
		case c.User == nil && (p.UserID != nil || p.SessionID != nil):
			return secretKeyRequired("naming a user or session")
		}
	}
	if len(p.RequestID) > 128 {
		return apierr.InvalidArgument("request_id is longer than 128 characters")
	}
	if c.User != nil {
		p.UserID = &c.User.ID
		if c.Session != nil {
			p.SessionID = &c.Session.ID
		}
	}
	switch p.Intent {
	case IntentSignIn, IntentResetPassword:
		if c.User != nil {
			return apierr.PermissionDenied("a user's access token starts only REAUTHENTICATE, VERIFY_EMAIL, CHANGE_EMAIL, and LINK_IDENTITY flows")
		}
		if p.Intent == IntentResetPassword && p.Email == "" {
			return apierr.InvalidArgument("email is required for RESET_PASSWORD")
		}
	case IntentReauthenticate:
		if p.UserID == nil || p.SessionID == nil {
			return apierr.InvalidArgument("REAUTHENTICATE needs a user's access token, or the secret key with user and session")
		}
		if p.Email != "" {
			return apierr.InvalidArgument("REAUTHENTICATE takes no email: its code goes to the user's primary address")
		}
	case IntentVerifyEmail, IntentChangeEmail:
		if p.UserID == nil {
			return apierr.InvalidArgument("%s needs a user's access token, or the secret key with user", strings.ToUpper(p.Intent))
		}
		if p.Email == "" {
			return apierr.InvalidArgument("email is required for %s", strings.ToUpper(p.Intent))
		}
	case IntentLinkIdentity:
		if p.UserID == nil {
			return apierr.InvalidArgument("LINK_IDENTITY needs a user's access token, or the secret key with user")
		}
		if p.Email != "" {
			return apierr.InvalidArgument("LINK_IDENTITY takes no email: it links to the flow's own user")
		}
		if p.SendEmail != nil {
			return apierr.InvalidArgument("LINK_IDENTITY sends no email: the social provider is its proof")
		}
	default:
		return apierr.InvalidArgument("intent is required")
	}
	if p.MinAAL < 0 || p.MinAAL > 2 {
		return apierr.InvalidArgument("min_aal is 1 or 2")
	}
	return nil
}

func (e *Engine) Create(ctx context.Context, c identity.Caller, surface Surface, b Binding, p CreateParams) (Result, error) {
	if err := e.checkCreate(c, &p); err != nil {
		return Result{}, err
	}
	if surface != SurfaceAPI && len(b.CookieHash) == 0 {
		return Result{}, tokenInvalid()
	}
	var res Result
	w := &work{}
	s, err := e.run(ctx, c, p.CaptchaToken, w, func() (s *State, err error) {
		if p.RequestID != "" {
			var made bool
			if res, made, err = e.byRequestID(ctx, c, surface, p.RequestID); made || err != nil {
				return nil, err
			}
		}
		err = e.db.Tx(ctx, func(q *sqlc.Queries) error {
			var err error
			if s, err = e.state(ctx, q, c, surface, sqlc.Flow{}); err != nil {
				return err
			}
			s.Bound, s.work = true, w
			if err := e.open(ctx, q, s, b, p); err != nil {
				return err
			}
			res = e.result(s)
			return nil
		})
		return s, err
	})
	if err != nil {
		e.recordBlocked(ctx, c, p.Email, err)
		return Result{}, err
	}
	if s == nil {
		return res, nil
	}
	e.id.SendNotices(ctx, s.notices...)
	if err := e.id.Send(ctx, c, s.outbound); err != nil {
		return Result{}, err
	}
	return res, nil
}

func (e *Engine) open(ctx context.Context, q *sqlc.Queries, s *State, b Binding, p CreateParams) error {
	switch {
	case p.Intent == IntentResetPassword && !s.Policy.PasswordEnabled:
		return factorNotEnabled("password sign-in")
	case p.Intent == IntentLinkIdentity && len(s.SocialProviders) == 0:
		return factorNotEnabled("social sign-in")
	case p.Intent == IntentSignIn && p.SendEmail != nil && !s.Policy.EmailEnabled:
		return emailNotEnabled()
	}
	if err := e.insert(ctx, q, s, b, p); err != nil {
		return err
	}
	if err := e.load(ctx, q, s); err != nil {
		return err
	}
	if p.Email != "" {
		if err := e.identify(ctx, q, s, p.Email); err != nil {
			return err
		}
	}
	if s.Flow.Step == StepFirstFactor && (p.SendEmail != nil || e.emailAtOnce(s)) {
		opts := SendEmail{Locale: p.Locale}
		if p.SendEmail != nil {
			opts = *p.SendEmail
		}
		if err := e.sendEmail(ctx, q, s, opts); err != nil {
			return err
		}
		if s.failed != nil {
			return s.failed
		}
	}
	return e.save(ctx, q, s)
}

func (e *Engine) recordBlocked(ctx context.Context, c identity.Caller, email string, err error) {
	reason := apierr.ReasonOf(err)
	switch reason {
	case emailauthnv1.ErrorReason_ERROR_REASON_RATE_LIMITED, emailauthnv1.ErrorReason_ERROR_REASON_CAPTCHA_REQUIRED,
		emailauthnv1.ErrorReason_ERROR_REASON_CAPTCHA_FAILED, emailauthnv1.ErrorReason_ERROR_REASON_EMAIL_NOT_ALLOWED:
	default:
		return
	}
	normalized, normErr := identity.NormalizeEmail(email)
	if normErr != nil {
		normalized = ""
	}
	if writeErr := e.db.Tx(ctx, func(q *sqlc.Queries) error {
		return securitylog.Write(ctx, q, c.Event(securitylog.Event{
			Type:    emailauthnv1.EventType_EVENT_TYPE_SIGN_IN_BLOCKED,
			Failure: true,
			Reason:  reason,
			Email:   normalized,
		}))
	}); writeErr != nil {
		e.id.Logger().ErrorContext(ctx, "could not record a blocked sign-in",
			"error", writeErr,
		)
	}
}

func (e *Engine) byRequestID(ctx context.Context, c identity.Caller, surface Surface, requestID string) (Result, bool, error) {
	f, err := e.db.GetFlowByRequestID(ctx, sqlc.GetFlowByRequestIDParams{ProjectID: c.Project.ID, RequestID: &requestID})
	if postgres.IsNotFound(err) {
		return Result{}, false, nil
	}
	if err != nil {
		return Result{}, false, fmt.Errorf("look up flow by request ID: %w", err)
	}
	s, err := e.state(ctx, e.db.Queries, c, surface, f)
	if err != nil {
		return Result{}, false, err
	}
	return e.result(s), true, nil
}

func (e *Engine) insert(ctx context.Context, q *sqlc.Queries, s *State, b Binding, p CreateParams) error {
	c := s.Caller
	step := StepIdentify
	if p.Intent != IntentSignIn && p.Intent != IntentResetPassword {
		step = StepFirstFactor
	}
	required := int16(1)
	if p.MinAAL == 2 {
		required = 2
	}
	params := sqlc.CreateFlowParams{
		ID:          uuid.NewV7(),
		ProjectID:   c.Project.ID,
		Intent:      p.Intent,
		Surface:     string(s.Surface),
		Step:        step,
		ApiKeyID:    c.Origin.APIKeyID,
		UserID:      p.UserID,
		SessionID:   p.SessionID,
		RequiredAal: required,
		SkipSession: p.SkipSession,
		RedirectUri: p.LinkURL,
		Locale:      e.id.ResolveLocale(p.Locale),
		IpAddress:   c.Origin.IP,
		UserAgent:   c.Origin.UserAgent,
		CreatedAt:   s.Now,
		ExpiresAt:   s.Now.Add(Lifetime),

		OfferEnrollment: p.OfferEnrollment,
	}
	if s.Surface != SurfaceAPI {
		params.BrowserHash = b.CookieHash
	}
	if p.RequestID != "" {
		params.RequestID = &p.RequestID
	}
	if p.UserID != nil {
		user, err := identity.LockUser(ctx, q, c, *p.UserID)
		if err != nil {
			return err
		}
		if user.BlockedAt != nil {
			return identity.UserBlocked()
		}
		s.User = &user
		if p.Intent == IntentReauthenticate {
			params.Email = user.Email
		}
		if p.SessionID != nil {
			session, err := q.GetSession(ctx, sqlc.GetSessionParams{ProjectID: c.Project.ID, ID: *p.SessionID})
			if postgres.IsNotFound(err) || (err == nil && session.EndUserID != user.ID) {
				return apierr.NotFound("session %s does not exist", *p.SessionID)
			}
			if err != nil {
				return fmt.Errorf("load session: %w", err)
			}
		}
	}
	if p.Intent == IntentVerifyEmail {
		open, err := q.CountOpenVerifyEmailFlows(ctx, sqlc.CountOpenVerifyEmailFlowsParams{UserID: p.UserID, ExpiresAt: s.Now})
		if err != nil {
			return fmt.Errorf("count open flows: %w", err)
		}
		if open >= 3 {
			return apierr.New(connect.CodeResourceExhausted, emailauthnv1.ErrorReason_ERROR_REASON_LIMIT_REACHED, "at most 3 open VERIFY_EMAIL flows per user")
		}
	}
	if p.Intent == IntentChangeEmail {
		if err := q.CancelChangeEmailFlows(ctx, p.UserID); err != nil {
			return fmt.Errorf("cancel the user's open change of address: %w", err)
		}
	}
	f, err := q.CreateFlow(ctx, params)
	if err != nil {
		return fmt.Errorf("store flow: %w", err)
	}
	s.Flow, s.creator = f, fixedUser(f)
	return nil
}

func (e *Engine) emailAtOnce(s *State) bool {
	switch s.Flow.Intent {
	case IntentLinkIdentity:
		return false
	case IntentVerifyEmail, IntentChangeEmail, IntentResetPassword:
		return true
	case IntentSignIn:
		if !s.Policy.EmailEnabled {
			return false
		}
	}
	for _, f := range e.factors {
		if _, isEmail := f.(emailFactor); !isEmail && f.Offered(s) {
			return false
		}
	}
	return true
}
