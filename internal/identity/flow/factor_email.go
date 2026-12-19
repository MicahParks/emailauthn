package flow

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"
	"uuid"

	"connectrpc.com/connect/v2"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/emailtmpl"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/secret"
	"github.com/MicahParks/emailauthn/internal/securitylog"
)

const (
	linkPrefix     = "ea_lt_"
	linkSecretSize = 32
)

type emailFactor struct{}

func (emailFactor) preset(s *State) emailtmpl.Preset {
	if s.Challenge != nil {
		return emailtmpl.Preset(s.Challenge.Preset)
	}
	return emailtmpl.Preset(s.Policy.EmailPreset)
}

func (f emailFactor) Kinds(s *State) []emailauthnv1.AuthFactor {
	if s.Flow.Step == StepConfirmEmail {
		return []emailauthnv1.AuthFactor{emailauthnv1.AuthFactor_AUTH_FACTOR_EMAIL_CODE}
	}
	switch f.preset(s) {
	case emailtmpl.CodeOnly:
		return []emailauthnv1.AuthFactor{emailauthnv1.AuthFactor_AUTH_FACTOR_EMAIL_CODE}
	case emailtmpl.LinkOnly:
		return []emailauthnv1.AuthFactor{emailauthnv1.AuthFactor_AUTH_FACTOR_EMAIL_LINK}
	}
	return []emailauthnv1.AuthFactor{emailauthnv1.AuthFactor_AUTH_FACTOR_EMAIL_CODE, emailauthnv1.AuthFactor_AUTH_FACTOR_EMAIL_LINK}
}

func (emailFactor) Offered(s *State) bool {
	switch s.Flow.Step {
	case StepConfirmEmail:
		return len(s.Flow.UpstreamIdentity) > 0
	case StepIdentify, StepFirstFactor:
		if s.Flow.Intent == IntentLinkIdentity {
			return false
		}
		return !s.emailOff()
	}
	return false
}

func (f emailFactor) Accepts(s *State, in Input) bool {
	if !f.Offered(s) || s.Flow.Step == StepIdentify {
		return false
	}
	switch in.Kind {
	case InputSendEmail:
		return true
	case InputEmailCode:
		// At CONFIRM_EMAIL the code belongs to the social factor's confirmation.
		return s.Flow.Step != StepConfirmEmail
	}
	return false
}

func (emailFactor) Apply(ctx context.Context, e *Engine, q *sqlc.Queries, s *State, in Input) (*Proof, error) {
	if in.Kind == InputSendEmail {
		return nil, e.sendEmail(ctx, q, s, in.SendEmail)
	}
	return e.checkCode(ctx, q, s, strings.TrimSpace(in.Value))
}

func purpose(s *State) string {
	switch s.Flow.Intent {
	case IntentVerifyEmail, IntentChangeEmail:
		return "verify_email"
	case IntentResetPassword:
		return "reset_password"
	case IntentReauthenticate:
		return "reauthenticate"
	}
	if s.Flow.Step == StepConfirmEmail {
		return "confirm_link"
	}
	if s.User == nil {
		return "sign_up"
	}
	return "sign_in"
}

func (e *Engine) linkURL(s *State, opts SendEmail, preset emailtmpl.Preset) (string, emailtmpl.Preset, error) {
	if preset == emailtmpl.CodeOnly {
		return "", preset, nil
	}
	if s.Surface != SurfaceAPI && s.Flow.RedirectUri != "" {
		return s.Flow.RedirectUri, preset, nil
	}
	if opts.RedirectURI != "" {
		if !slices.Contains(s.Project.RedirectUris, opts.RedirectURI) {
			return "", preset, apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_REDIRECT_URI_NOT_ALLOWED,
				"redirect_uri is not registered on this project; add it in the dashboard exactly as sent")
		}
		return opts.RedirectURI, preset, nil
	}
	if s.Flow.RedirectUri != "" {
		return s.Flow.RedirectUri, preset, nil
	}
	if len(s.Project.RedirectUris) > 0 {
		return s.Project.RedirectUris[0], preset, nil
	}
	if preset == emailtmpl.LinkOnly {
		return "", preset, apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_REDIRECT_URI_NOT_ALLOWED,
			"a link-only email needs a redirect URI; register one on this project in the dashboard")
	}
	return "", emailtmpl.CodeOnly, nil
}

func appendToken(target, token string) (string, error) {
	u, err := url.Parse(target)
	if err != nil {
		return "", fmt.Errorf("parse redirect URI: %w", err)
	}
	query := u.Query()
	query.Set("token", token)
	u.RawQuery = query.Encode()
	return u.String(), nil
}

func (e *Engine) sendEmail(ctx context.Context, q *sqlc.Queries, s *State, opts SendEmail) error {
	if s.Challenge != nil && s.Challenge.SupersededAt == nil && s.Now.Before(s.Challenge.CreatedAt.Add(resendAfter)) {
		s.failed = apierr.WithRetryDelay(apierr.New(connect.CodeResourceExhausted, emailauthnv1.ErrorReason_ERROR_REASON_RATE_LIMITED,
			"an email was just sent; wait before sending another"), s.Challenge.CreatedAt.Add(resendAfter).Sub(s.Now))
		return nil
	}
	if opts.Returned && !s.Caller.Trusted {
		return secretKeyRequired("EMAIL_DELIVERY_RETURNED, which returns the credentials,")
	}
	preset := emailtmpl.Preset(opts.Preset)
	if preset == "" {
		preset = emailtmpl.Preset(s.Policy.EmailPreset)
	}
	if s.Flow.Step == StepConfirmEmail {
		preset = emailtmpl.CodeOnly
	}
	link, preset, err := e.linkURL(s, opts, preset)
	if err != nil {
		return err
	}
	if err := e.mayEmail(ctx, q, s); err != nil {
		return e.block(ctx, q, s, "email", err)
	}
	inert := s.Flow.Inert
	if !opts.Returned {
		suppressed, err := s.suppressed(ctx, q)
		if err != nil {
			return err
		}
		if suppressed && s.Caller.Trusted {
			return emailSuppressed(s.Flow.Email)
		}
		inert = inert || suppressed
	}
	if err := q.SupersedeChallenges(ctx, sqlc.SupersedeChallengesParams{FlowID: s.Flow.ID, SupersededAt: &s.Now}); err != nil {
		return fmt.Errorf("supersede challenges: %w", err)
	}
	if opts.Locale != "" {
		s.Flow.Locale = e.id.ResolveLocale(opts.Locale)
	}
	id := uuid.NewV7()
	delivery := "email"
	if opts.Returned {
		delivery = "returned"
	}
	row := sqlc.CreateChallengeParams{
		ID:          id,
		ProjectID:   s.Project.ID,
		FlowID:      s.Flow.ID,
		Email:       s.Flow.Email,
		Purpose:     purpose(s),
		Preset:      string(preset),
		Delivery:    delivery,
		RedirectUri: link,
		Locale:      s.Flow.Locale,
		MaxAttempts: s.Project.MaxAttempts,
		Inert:       inert,
		CreatedAt:   s.Now,
		ExpiresAt:   earliest(s.Now.Add(s.Project.ChallengeLifetime), s.Flow.ExpiresAt),
	}
	var code, linkURL string
	if !inert {
		if preset != emailtmpl.LinkOnly {
			code = secret.Digits(int(s.Project.CodeLength))
			row.CodeHash = e.keys.MAC(secret.PurposeChallengeCode, id[:], []byte(code))
		}
		if preset != emailtmpl.CodeOnly {
			token := linkPrefix + secret.Token(linkSecretSize)
			row.LinkTokenHash = secret.Hash(token)
			linkURL, err = appendToken(link, token)
			if err != nil {
				return err
			}
		}
	}
	challenge, err := q.CreateChallenge(ctx, row)
	if err != nil {
		return fmt.Errorf("store challenge: %w", err)
	}
	s.Challenge = &challenge
	if err := securitylog.Write(ctx, q, s.Caller.Event(securitylog.Event{
		Type:   emailauthnv1.EventType_EVENT_TYPE_CHALLENGE_CREATED,
		User:   s.User,
		Email:  s.Flow.Email,
		FlowID: &s.Flow.ID,
		Target: securitylog.Target{Type: "challenge", ID: &challenge.ID},
		Detail: map[string]any{"preset": string(preset), "purpose": challenge.Purpose},
	})); err != nil {
		return err
	}
	switch {
	case inert:
		return nil
	case opts.Returned:
		s.code, s.link = code, linkURL
		return nil
	}
	s.outbound, err = e.id.QueueChallengeEmail(ctx, q, s.Caller, identity.ChallengeEmail{Challenge: challenge, User: s.User, Code: code, Link: linkURL})
	return err
}

func (e *Engine) mayEmail(ctx context.Context, q *sqlc.Queries, s *State) error {
	if err := e.id.CheckDomain(s.Rules, s.Flow.Email); err != nil {
		return err
	}
	if err := passCaptcha(s); err != nil {
		return err
	}
	return e.id.CountChallenge(ctx, q, s.Caller, s.Rules, s.Flow.Email)
}

func (e *Engine) checkCode(ctx context.Context, q *sqlc.Queries, s *State, code string) (*Proof, error) {
	if code == "" {
		return nil, apierr.InvalidArgument("email_code is required")
	}
	ch := s.Challenge
	if ch == nil {
		return nil, stepInvalid(s.Flow.Step)
	}
	if err := challengeUsable(s, *ch); err != nil {
		s.failed = err
		return nil, nil
	}
	if !ch.Inert && e.keys.VerifyMAC(secret.PurposeChallengeCode, ch.CodeHash, ch.ID[:], []byte(code)) {
		if err := e.verifyChallenge(ctx, q, s, "code"); err != nil {
			return nil, err
		}
		return &Proof{FirstFactor: "email_code", AMR: []string{identity.AMREmail}, AAL: 1}, nil
	}
	updated, err := q.RecordChallengeAttempt(ctx, sqlc.RecordChallengeAttemptParams{ID: ch.ID, Now: &s.Now})
	if err != nil {
		return nil, fmt.Errorf("record attempt: %w", err)
	}
	s.Challenge = &updated
	denied := apierr.New(connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_CODE_INCORRECT,
		"that code is not right; %d attempts left", max(updated.MaxAttempts-updated.Attempts, 0))
	if updated.FailedAt != nil {
		if err := securitylog.Write(ctx, q, s.Caller.Event(securitylog.Event{
			Type:    emailauthnv1.EventType_EVENT_TYPE_CHALLENGE_FAILED,
			Failure: true,
			User:    s.User,
			Email:   s.Flow.Email,
			FlowID:  &s.Flow.ID,
			Target:  securitylog.Target{Type: "challenge", ID: &updated.ID},
		})); err != nil {
			return nil, err
		}
		denied = apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_CHALLENGE_FAILED,
			"that code is not right and this email ran out of attempts; send a new one")
	}
	return nil, e.fail(ctx, q, s, "email_code", denied)
}

func (e *Engine) verifyChallenge(ctx context.Context, q *sqlc.Queries, s *State, by string) error {
	ch, err := q.MarkChallengeVerified(ctx, sqlc.MarkChallengeVerifiedParams{ID: s.Challenge.ID, VerifiedAt: &s.Now, VerifiedBy: &by})
	if err != nil {
		return fmt.Errorf("mark challenge verified: %w", err)
	}
	s.Challenge = &ch
	s.verified = by
	return nil
}

func (e *Engine) recordVerified(ctx context.Context, q *sqlc.Queries, s *State) error {
	if s.verified == "" {
		return nil
	}
	by, ch := s.verified, s.Challenge
	s.verified = ""
	timeToVerify := s.Now.Sub(ch.CreatedAt)
	return securitylog.Write(ctx, q, s.Caller.Event(securitylog.Event{
		Type:         emailauthnv1.EventType_EVENT_TYPE_CHALLENGE_VERIFIED,
		User:         s.User,
		Email:        s.Flow.Email,
		FlowID:       &s.Flow.ID,
		Target:       securitylog.Target{Type: "challenge", ID: &ch.ID},
		Detail:       map[string]any{"by": by},
		TimeToVerify: &timeToVerify,
	}))
}

func earliest(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

func challengeUsable(s *State, ch sqlc.Challenge) error {
	switch {
	case ch.VerifiedAt != nil:
		return apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_CHALLENGE_ALREADY_VERIFIED, "this email was already used")
	case ch.SupersededAt != nil:
		return apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_CHALLENGE_EXPIRED, "a newer email replaced this one; use the newest")
	case ch.FailedAt != nil:
		return apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_CHALLENGE_FAILED, "this email ran out of attempts; send a new one")
	case !s.Now.Before(ch.ExpiresAt):
		return apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_CHALLENGE_EXPIRED, "this email expired; send a new one")
	}
	return nil
}
