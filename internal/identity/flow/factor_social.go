package flow

import (
	"context"
	"crypto/subtle"
	"fmt"
	"slices"
	"strings"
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
	"github.com/MicahParks/emailauthn/internal/upstream"
)

const (
	factorSocial = "social"
	sourceSocial = "social"
	hostedLogin  = "/auth/login"
)

type socialFactor struct{}

func loadSocialProviders(ctx context.Context, q *sqlc.Queries, s *State) error {
	providers, err := q.ListEnabledSocialProviders(ctx, s.Project.ID)
	if err != nil {
		return fmt.Errorf("load social providers: %w", err)
	}
	s.SocialProviders = providers
	return nil
}

func socialProvider(s *State, match func(sqlc.SocialProvider) bool) (sqlc.SocialProvider, bool) {
	i := slices.IndexFunc(s.SocialProviders, match)
	if i < 0 {
		return sqlc.SocialProvider{}, false
	}
	return s.SocialProviders[i], true
}

func socialDetail(s *State, detail map[string]any) {
	if s.Flow.FirstFactor == nil || *s.Flow.FirstFactor != factorSocial || s.Flow.SocialProviderID == nil {
		return
	}
	if p, ok := socialProvider(s, func(p sqlc.SocialProvider) bool { return p.ID == *s.Flow.SocialProviderID }); ok {
		detail["provider"] = p.Slug
	}
}

func (socialFactor) Kinds(*State) []emailauthnv1.AuthFactor {
	return []emailauthnv1.AuthFactor{emailauthnv1.AuthFactor_AUTH_FACTOR_SOCIAL}
}

func (socialFactor) Offered(s *State) bool {
	return len(s.SocialProviders) > 0 && socialStep(s)
}

func socialStep(s *State) bool {
	if s.proven() {
		return false
	}
	switch s.Flow.Intent {
	case IntentSignIn:
		return s.Flow.Step == StepIdentify || s.Flow.Step == StepFirstFactor
	case IntentLinkIdentity:
		return s.Flow.Step == StepFirstFactor
	}
	return false
}

func (socialFactor) Accepts(s *State, in Input) bool {
	switch in.Kind {
	case InputStartSocial, InputSocialResult:
		return true
	case InputEmailCode:
		return s.Flow.Step == StepConfirmEmail && len(s.Flow.UpstreamIdentity) > 0
	}
	return false
}

func (f socialFactor) Apply(ctx context.Context, e *Engine, q *sqlc.Queries, s *State, in Input) (*Proof, error) {
	switch in.Kind {
	case InputStartSocial:
		return nil, f.start(ctx, e, q, s, in)
	case InputSocialResult:
		return e.socialResult(ctx, q, s, strings.TrimSpace(in.Value))
	}
	return e.confirmSocial(ctx, q, s, strings.TrimSpace(in.Value))
}

func (f socialFactor) start(ctx context.Context, e *Engine, q *sqlc.Queries, s *State, in Input) error {
	if !f.Offered(s) {
		if len(s.SocialProviders) == 0 {
			return factorNotEnabled("social sign-in")
		}
		return stepInvalid(s.Flow.Step)
	}
	row, ok := socialProvider(s, func(p sqlc.SocialProvider) bool { return p.Slug == in.Provider })
	if !ok {
		return apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FACTOR_NOT_ENABLED,
			"social provider %q is not enabled for this project", in.Provider)
	}
	returnURI, err := e.socialReturnURI(ctx, q, s, in.ReturnURI)
	if err != nil {
		return err
	}
	p, err := upstream.Public(row)
	if err != nil {
		return err
	}
	start, err := upstream.Begin(p, upstream.CallbackURI(e.id.Issuer(s.Project.ID), row.Slug))
	if err != nil {
		return fmt.Errorf("start social sign-in with %s: %w", row.Slug, err)
	}
	sealed, err := e.keys.Seal(secret.PurposeUpstreamFlow, start.Secrets.JSON())
	if err != nil {
		return fmt.Errorf("seal the upstream secrets: %w", err)
	}
	if err := q.StartFlowUpstream(ctx, sqlc.StartFlowUpstreamParams{
		ID:                   s.Flow.ID,
		SocialProviderID:     &row.ID,
		UpstreamStateHash:    secret.Hash(start.State),
		UpstreamSecretSealed: sealed,
		UpstreamReturnUri:    returnURI,
	}); err != nil {
		return fmt.Errorf("store the upstream state: %w", err)
	}
	s.authorizationURI = start.URL
	return nil
}

func (e *Engine) socialReturnURI(ctx context.Context, q *sqlc.Queries, s *State, requested string) (string, error) {
	switch s.Surface {
	case SurfaceAPI:
		if requested == "" {
			return "", apierr.InvalidArgument("start_social.return_uri is required")
		}
		if !slices.Contains(s.Project.RedirectUris, requested) {
			return "", apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_REDIRECT_URI_NOT_ALLOWED,
				"return_uri is not registered on this project; add it in the dashboard exactly as sent")
		}
		return requested, nil
	case SurfaceHosted:
		login, err := q.GetOidcLoginByFlow(ctx, &s.Flow.ID)
		if err != nil {
			return "", fmt.Errorf("load the hosted login: %w", err)
		}
		return e.publicURL(s.Project.ID) + hostedLogin + "?login=" + login.ID.String(), nil
	}
	return "", factorNotEnabled("social sign-in on the dashboard")
}

func (e *Engine) publicURL(projectID uuid.UUID) string {
	api := strings.TrimSuffix(e.id.Issuer(projectID), "/projects/"+projectID.String())
	return strings.TrimSuffix(api, "/api")
}

func socialResultInvalid() error {
	return apierr.New(connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_SOCIAL_RESULT_INVALID,
		"this flow_result is not this flow's, or it was already used")
}

func socialIdentityInUse(format string, args ...any) error {
	return apierr.New(connect.CodeAlreadyExists, emailauthnv1.ErrorReason_ERROR_REASON_SOCIAL_IDENTITY_IN_USE, format, args...)
}

func (e *Engine) socialResult(ctx context.Context, q *sqlc.Queries, s *State, value string) (*Proof, error) {
	if !socialStep(s) {
		return nil, stepInvalid(s.Flow.Step)
	}
	if value == "" {
		return nil, apierr.InvalidArgument("social_result is required")
	}
	if len(s.Flow.UpstreamResultHash) == 0 || subtle.ConstantTimeCompare(secret.Hash(value), s.Flow.UpstreamResultHash) != 1 {
		return nil, socialResultInvalid()
	}
	if err := q.SpendFlowUpstreamResult(ctx, s.Flow.ID); err != nil {
		return nil, fmt.Errorf("spend the flow result: %w", err)
	}
	o, err := upstream.ParseOutcome(s.Flow.UpstreamIdentity)
	if err != nil {
		return nil, err
	}
	if o.Error != "" {
		return e.socialDenied(ctx, q, s, o.Provider, apierr.NewWithMetadata(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_SOCIAL_PROVIDER_ERROR,
			map[string]string{"provider": o.Provider, "provider_error": o.Error}, "%s answered %s; try again or choose another way to sign in", o.Provider, o.Error))
	}
	row, ok := socialProvider(s, func(p sqlc.SocialProvider) bool { return p.ID == o.ProviderID })
	if !ok {
		return e.socialDenied(ctx, q, s, o.Provider, factorNotEnabled("social provider "+o.Provider))
	}
	if s.Flow.Intent == IntentLinkIdentity {
		return e.linkIdentity(ctx, q, s, row, o)
	}
	return e.resolveSocial(ctx, q, s, row, o)
}

func (e *Engine) socialDenied(ctx context.Context, q *sqlc.Queries, s *State, provider string, err error) (*Proof, error) {
	if clearErr := q.ClearFlowUpstream(ctx, s.Flow.ID); clearErr != nil {
		return nil, fmt.Errorf("clear the upstream state: %w", clearErr)
	}
	s.failed = err
	return nil, securitylog.Write(ctx, q, s.Caller.Event(securitylog.Event{
		Type:    emailauthnv1.EventType_EVENT_TYPE_SIGN_IN_FAILED,
		Failure: true,
		Reason:  apierr.ReasonOf(err),
		User:    s.User,
		Email:   s.Flow.Email,
		FlowID:  &s.Flow.ID,
		Detail:  map[string]any{"factor": factorSocial, "intent": s.Flow.Intent, "provider": provider},
	}))
}

func (e *Engine) socialSignedIn(ctx context.Context, q *sqlc.Queries, s *State, user sqlc.EndUser, amr ...string) (*Proof, error) {
	if err := q.ClearFlowUpstream(ctx, s.Flow.ID); err != nil {
		return nil, fmt.Errorf("clear the upstream state: %w", err)
	}
	s.User, s.Flow.UserID = &user, &user.ID
	s.Flow.Email, s.Flow.Inert = user.Email, false
	return &Proof{FirstFactor: factorSocial, AMR: append([]string{identity.AMRFederated}, amr...), AAL: 1}, nil
}

// linkedUser answers the social identity and its user, locked, when the provider's account is linked.
func (e *Engine) linkedUser(ctx context.Context, q *sqlc.Queries, s *State, row sqlc.SocialProvider, o upstream.Outcome) (sqlc.SocialIdentity, *sqlc.EndUser, error) {
	find := func() (sqlc.SocialIdentity, bool, error) {
		linked, err := q.GetSocialIdentityBySubject(ctx, sqlc.GetSocialIdentityBySubjectParams{SocialProviderID: row.ID, Subject: o.Subject})
		if postgres.IsNotFound(err) {
			return linked, false, nil
		}
		if err != nil {
			return linked, false, fmt.Errorf("look up the social identity: %w", err)
		}
		return linked, true, nil
	}
	found, ok, err := find()
	if err != nil || !ok {
		return sqlc.SocialIdentity{}, nil, err
	}
	user, err := e.lockUser(ctx, q, s, found.UserID)
	if err != nil {
		return sqlc.SocialIdentity{}, nil, err
	}
	linked, ok, err := find()
	if err != nil {
		return sqlc.SocialIdentity{}, nil, err
	}
	if !ok || linked.UserID != user.ID {
		return sqlc.SocialIdentity{}, nil, errMoved
	}
	return linked, &user, nil
}

func (e *Engine) resolveSocial(ctx context.Context, q *sqlc.Queries, s *State, row sqlc.SocialProvider, o upstream.Outcome) (*Proof, error) {
	linked, user, err := e.linkedUser(ctx, q, s, row, o)
	if err != nil {
		return nil, err
	}
	if user != nil {
		if err := touchSocial(ctx, q, s, linked, o); err != nil {
			return nil, err
		}
		return e.socialSignedIn(ctx, q, s, *user)
	}
	email, err := identity.NormalizeEmail(o.Email)
	if err != nil {
		return e.socialDenied(ctx, q, s, row.Slug, apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_SOCIAL_EMAIL_MISSING,
			"%s gave no email address for this account", row.DisplayName))
	}
	holder, err := e.lockHolder(ctx, q, s, email)
	if err != nil {
		return nil, err
	}
	if holder != nil {
		held, err := q.GetUserEmailByAddress(ctx, sqlc.GetUserEmailByAddressParams{ProjectID: s.Project.ID, Address: email})
		if err != nil {
			return nil, fmt.Errorf("look up the address: %w", err)
		}
		if o.EmailVerified && held.VerifiedAt != nil && s.Policy.AutoLinkSocial {
			if denied, err := e.linkSocial(ctx, q, s, *holder, row, o, true); denied || err != nil {
				return nil, err
			}
			return e.socialSignedIn(ctx, q, s, *holder)
		}
	} else {
		allowed, err := e.socialSignUpAllowed(ctx, q, s, row, email)
		if err != nil {
			return nil, err
		}
		if !allowed {
			return e.socialDenied(ctx, q, s, row.Slug, signUpsDisabled("this project or this provider"))
		}
		if o.EmailVerified {
			err := e.id.CheckDomain(s.Rules, email)
			if err == nil {
				err = e.id.CountChallenge(ctx, q, s.Caller, s.Rules, email)
			}
			if err != nil {
				if apierr.ReasonOf(err) == emailauthnv1.ErrorReason_ERROR_REASON_UNSPECIFIED {
					return nil, err
				}
				return e.socialDenied(ctx, q, s, row.Slug, err)
			}
			user, err := e.createSocialUser(ctx, q, s, email)
			if err != nil {
				return nil, err
			}
			if denied, err := e.linkSocial(ctx, q, s, user, row, o, false); denied || err != nil {
				return nil, err
			}
			return e.socialSignedIn(ctx, q, s, user)
		}
	}
	if err := q.SupersedeChallenges(ctx, sqlc.SupersedeChallengesParams{FlowID: s.Flow.ID, SupersededAt: &s.Now}); err != nil {
		return nil, fmt.Errorf("supersede challenges: %w", err)
	}
	s.Flow.Step, s.Flow.Email, s.Flow.Inert, s.Flow.UserID, s.User, s.Challenge = StepConfirmEmail, email, false, nil, nil, nil
	if s.Flow.CaptchaPassedAt == nil {
		s.Flow.CaptchaPassedAt = &s.Now
	}
	return nil, e.sendEmail(ctx, q, s, SendEmail{})
}

func (e *Engine) confirmSocial(ctx context.Context, q *sqlc.Queries, s *State, code string) (*Proof, error) {
	if s.Challenge == nil || s.Challenge.Email != s.Flow.Email || s.Challenge.Purpose != "confirm_link" {
		return nil, stepInvalid(s.Flow.Step)
	}
	proof, err := e.checkCode(ctx, q, s, code)
	if err != nil || proof == nil {
		return nil, err
	}
	o, err := upstream.ParseOutcome(s.Flow.UpstreamIdentity)
	if err != nil {
		return nil, err
	}
	row, ok := socialProvider(s, func(p sqlc.SocialProvider) bool { return p.ID == o.ProviderID })
	if !ok {
		return e.socialDenied(ctx, q, s, o.Provider, factorNotEnabled("social provider "+o.Provider))
	}
	_, linked, err := e.linkedUser(ctx, q, s, row, o)
	if err != nil {
		return nil, err
	}
	if linked != nil {
		return e.socialSignedIn(ctx, q, s, *linked, identity.AMREmail)
	}
	holder, err := e.lockHolder(ctx, q, s, s.Flow.Email)
	if err != nil {
		return nil, err
	}
	var user sqlc.EndUser
	if holder != nil {
		if user, err = e.proveHeld(ctx, q, s, *holder); err != nil {
			return nil, err
		}
	} else {
		allowed, err := e.socialSignUpAllowed(ctx, q, s, row, s.Flow.Email)
		if err != nil {
			return nil, err
		}
		if !allowed {
			return e.socialDenied(ctx, q, s, row.Slug, signUpsDisabled("this project or this provider"))
		}
		user, err = e.createSocialUser(ctx, q, s, s.Flow.Email)
		if err != nil {
			return nil, err
		}
	}
	if denied, err := e.linkSocial(ctx, q, s, user, row, o, false); denied || err != nil {
		return nil, err
	}
	return e.socialSignedIn(ctx, q, s, user, identity.AMREmail)
}

func (e *Engine) linkIdentity(ctx context.Context, q *sqlc.Queries, s *State, row sqlc.SocialProvider, o upstream.Outcome) (*Proof, error) {
	if s.User == nil || s.creator == (uuid.UUID{}) || s.User.ID != s.creator {
		return nil, fmt.Errorf("link an identity on flow %s: the flow's user is not the one it was created for", s.Flow.ID)
	}
	user := *s.User
	linked, err := q.GetSocialIdentityBySubject(ctx, sqlc.GetSocialIdentityBySubjectParams{SocialProviderID: row.ID, Subject: o.Subject})
	switch {
	case err == nil && linked.UserID != user.ID:
		return e.socialDenied(ctx, q, s, row.Slug, socialIdentityInUse("this %s account is linked to another user", row.DisplayName))
	case err == nil:
		if err := touchSocial(ctx, q, s, linked, o); err != nil {
			return nil, err
		}
	case postgres.IsNotFound(err):
		if denied, err := e.linkSocial(ctx, q, s, user, row, o, false); denied || err != nil {
			return nil, err
		}
		if err := e.addSocialAddress(ctx, q, s, user, o); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("look up the social identity: %w", err)
	}
	if err := q.ClearFlowUpstream(ctx, s.Flow.ID); err != nil {
		return nil, fmt.Errorf("clear the upstream state: %w", err)
	}
	return &Proof{FirstFactor: factorSocial, AMR: []string{identity.AMRFederated}, AAL: 1}, nil
}

func (e *Engine) socialSignUpAllowed(ctx context.Context, q *sqlc.Queries, s *State, row sqlc.SocialProvider, email string) (bool, error) {
	if !row.AllowSignUp {
		return false, nil
	}
	return e.signUpAllowed(ctx, q, s, email)
}

func (e *Engine) createSocialUser(ctx context.Context, q *sqlc.Queries, s *State, email string) (sqlc.EndUser, error) {
	user, err := e.id.InsertUser(ctx, q, s.Caller, identity.NewUser{Email: email, EmailVerified: true, Source: sourceSocial})
	if err != nil {
		return sqlc.EndUser{}, fmt.Errorf("create user: %w", err)
	}
	s.Flow.UserCreated = true
	return user, nil
}

func (e *Engine) linkSocial(ctx context.Context, q *sqlc.Queries, s *State, user sqlc.EndUser, row sqlc.SocialProvider, o upstream.Outcome, auto bool) (bool, error) {
	_, err := q.GetSocialIdentityByUser(ctx, sqlc.GetSocialIdentityByUserParams{SocialProviderID: row.ID, UserID: user.ID})
	switch {
	case err == nil:
		_, err := e.socialDenied(ctx, q, s, row.Slug, socialIdentityInUse("this user already has another %s account linked; unlink it first", row.DisplayName))
		return true, err
	case !postgres.IsNotFound(err):
		return false, fmt.Errorf("look up the user's social identity: %w", err)
	}
	linked, err := q.CreateSocialIdentity(ctx, sqlc.CreateSocialIdentityParams{
		ProjectID:        s.Project.ID,
		UserID:           user.ID,
		SocialProviderID: row.ID,
		Subject:          o.Subject,
		Email:            o.Email,
		EmailVerified:    o.EmailVerified,
		CreatedAt:        s.Now,
	})
	if err != nil {
		return false, fmt.Errorf("link the social identity: %w", err)
	}
	if err := securitylog.Write(ctx, q, s.Caller.Event(securitylog.Event{
		Type:   emailauthnv1.EventType_EVENT_TYPE_SOCIAL_LINKED,
		User:   &user,
		FlowID: &s.Flow.ID,
		Target: SocialTarget(linked, row.Slug),
		Detail: map[string]any{"auto": auto, "provider": row.Slug},
	})); err != nil {
		return false, err
	}
	if s.Flow.UserCreated {
		return false, nil
	}
	notice, err := e.id.QueueSocialLinkedNotice(ctx, q, s.Caller, user, s.Flow.Locale, row.DisplayName)
	if err != nil {
		return false, err
	}
	s.Notify(notice)
	return false, nil
}

// UnlinkSocial removes one of the user's social identities. The caller holds the user's row.
func UnlinkSocial(ctx context.Context, identities *identity.Service, q *sqlc.Queries, c identity.Caller, row sqlc.ListUserSocialIdentitiesRow, r identity.Removal) (*identity.Outbound, error) {
	if err := q.DeleteSocialIdentity(ctx, sqlc.DeleteSocialIdentityParams{ID: row.SocialIdentity.ID, UserID: r.User.ID}); err != nil {
		return nil, fmt.Errorf("delete social identity: %w", err)
	}
	if err := securitylog.Write(ctx, q, r.Event(c, emailauthnv1.EventType_EVENT_TYPE_SOCIAL_UNLINKED, SocialTarget(row.SocialIdentity, row.Slug),
		map[string]any{"provider": row.Slug, "force": r.Force})); err != nil {
		return nil, err
	}
	return identities.QueueSocialUnlinkedNotice(ctx, q, c, r.User, r.Locale, row.DisplayName)
}

func SocialTarget(i sqlc.SocialIdentity, provider string) securitylog.Target {
	return securitylog.Target{
		Type:     "social_identity",
		ID:       &i.ID,
		Label:    provider,
		Resource: resource.Format(resource.SocialIdentity, i.ProjectID, i.UserID, i.ID),
	}
}

func touchSocial(ctx context.Context, q *sqlc.Queries, s *State, linked sqlc.SocialIdentity, o upstream.Outcome) error {
	if err := q.TouchSocialIdentity(ctx, sqlc.TouchSocialIdentityParams{ID: linked.ID, Email: o.Email, EmailVerified: o.EmailVerified, LastUsedAt: &s.Now}); err != nil {
		return fmt.Errorf("record the social identity's use: %w", err)
	}
	return nil
}

// addSocialAddress adds the provider's verified address to the user it was linked to, where the project and
// the user have room for another.
func (e *Engine) addSocialAddress(ctx context.Context, q *sqlc.Queries, s *State, user sqlc.EndUser, o upstream.Outcome) error {
	if !o.EmailVerified {
		return nil
	}
	email, err := identity.NormalizeEmail(o.Email)
	if err != nil {
		return nil
	}
	if _, err := q.GetUserEmailByAddress(ctx, sqlc.GetUserEmailByAddressParams{ProjectID: s.Project.ID, Address: email}); err == nil {
		return nil
	} else if !postgres.IsNotFound(err) {
		return fmt.Errorf("look up the address: %w", err)
	}
	c := identity.Caller{Project: s.Project, Origin: s.Caller.Origin}
	if _, err := e.id.AddAddress(ctx, q, c, user, email, sourceSocial); err != nil {
		switch apierr.ReasonOf(err) {
		case emailauthnv1.ErrorReason_ERROR_REASON_ONE_EMAIL_PER_USER, emailauthnv1.ErrorReason_ERROR_REASON_LIMIT_REACHED:
			return nil
		}
		return err
	}
	notice, err := e.id.QueueEmailAddedNotice(ctx, q, c, user, s.Flow.Locale, email)
	s.Notify(notice)
	return err
}
