package flow

import (
	"slices"
	"time"
	"uuid"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/wire"
)

const (
	IntentSignIn         = "sign_in"
	IntentReauthenticate = "reauthenticate"
	IntentVerifyEmail    = "verify_email"
	IntentResetPassword  = "reset_password"
	IntentLinkIdentity   = "link_identity"
	IntentChangeEmail    = "change_email"

	StepIdentify     = "identify"
	StepFirstFactor  = "first_factor"
	StepConfirmEmail = "confirm_email"
	StepSecondFactor = "second_factor"
	StepEnroll       = "enroll"
	StepNewPassword  = "new_password"
	StepDone         = "done"

	StateActive    = "active"
	StateCompleted = "completed"
	StateFailed    = "failed"
	StateExpired   = "expired"
	StateCancelled = "cancelled"

	Lifetime    = 30 * time.Minute
	resendAfter = wire.ResendAfter
)

type Enrolled struct {
	TOTP          bool
	RecoveryCodes int64
	Passkeys      int64
}

type State struct {
	Caller         identity.Caller
	Surface        Surface
	Bound          bool
	Project        sqlc.Project
	Policy         sqlc.SignInPolicy
	Rules          sqlc.AbuseRule
	Flow           sqlc.Flow
	User           *sqlc.EndUser
	Challenge      *sqlc.Challenge
	Now            time.Time
	Enrolled       Enrolled
	TotpEnrollment *emailauthnv1.TotpEnrollment
	RecoveryCodes  []string

	SocialProviders []sqlc.SocialProvider

	binding  Binding
	creator  uuid.UUID
	failed   error
	outbound *identity.Outbound
	notices  []*identity.Outbound
	passkey  passkeyState
	work     *work
	code     string
	link     string
	signIn   *pending
	verified string

	passwordRemoved  bool
	authorizationURI string
}

type pending struct {
	user    sqlc.EndUser
	created bool
	session *sqlc.Session
	seed    []byte
	stored  bool
	reauth  bool
}

func (s *State) Fail(err error) {
	s.failed = err
}

func (s *State) Notify(o *identity.Outbound) {
	if o != nil {
		s.notices = append(s.notices, o)
	}
}

func (s *State) Untrusted() bool {
	return !s.Caller.Trusted
}

func (s *State) Publishable() bool {
	return !s.Caller.Trusted && s.Surface != SurfaceDashboard && !s.Project.System
}

func (s *State) proven() bool {
	return s.Flow.Aal > 0
}

// endedByBlock says the user was blocked after the flow passed a first factor, so its holder may be told.
func (s *State) endedByBlock() bool {
	return s.Flow.State == StateCancelled && s.proven() && s.User != nil && s.User.BlockedAt != nil
}

// accountOnly says the flow changes a user's account and signs no one in.
func (s *State) accountOnly() bool {
	return s.Flow.Intent == IntentVerifyEmail || s.Flow.Intent == IntentChangeEmail || s.Flow.Intent == IntentLinkIdentity
}

// provedByEmail says an emailed code or link was the first factor.
func (s *State) provedByEmail() bool {
	return s.Flow.FirstFactor != nil && (*s.Flow.FirstFactor == "email_code" || *s.Flow.FirstFactor == "email_link")
}

func (s *State) emailOff() bool {
	return s.Flow.Intent == IntentSignIn && !s.Policy.EmailEnabled
}

func (s *State) proveAddress(a identity.ProvenAddress, err error) error {
	if err != nil {
		return err
	}
	s.User = &a.User
	s.Notify(a.Notice)
	return nil
}

func fixedUser(f sqlc.Flow) uuid.UUID {
	if f.UserID == nil || f.Intent == IntentSignIn || f.Intent == IntentResetPassword {
		return uuid.UUID{}
	}
	return *f.UserID
}

func upstreamPending(f sqlc.Flow) bool {
	return f.UpstreamStateHash != nil || f.UpstreamSecretSealed != nil || f.UpstreamResultHash != nil || len(f.UpstreamIdentity) > 0
}

func (s *State) addAMR(values ...string) {
	for _, v := range values {
		if !slices.Contains(s.Flow.Amr, v) {
			s.Flow.Amr = append(s.Flow.Amr, v)
		}
	}
}

func (s *State) passwordSkippable() bool {
	return s.Flow.PasswordChangeReason != nil && *s.Flow.PasswordChangeReason == "sign_up" && s.Policy.PasswordAtSignUp == "optional"
}
