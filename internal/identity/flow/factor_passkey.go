package flow

import (
	"context"
	"fmt"

	"connectrpc.com/connect/v2"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/credential/totp"
	"github.com/MicahParks/emailauthn/internal/credential/webauthn"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/securitylog"
)

const (
	ceremonyGet    = "get"
	ceremonyCreate = "create"
)

type passkeyFactor struct{}

type passkeyState struct {
	owned  []sqlc.Passkey
	rpName string
}

func passkeyInvalid(format string, args ...any) error {
	return apierr.New(connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_PASSKEY_INVALID, format, args...)
}

func passkeyAMR(backupEligible, userVerified bool) []string {
	amr := []string{identity.AMRHardware}
	if backupEligible {
		amr = []string{identity.AMRSoftware}
	}
	if userVerified {
		amr = append(amr, identity.AMRUser)
	}
	return amr
}

func (passkeyFactor) Kinds(*State) []emailauthnv1.AuthFactor {
	return []emailauthnv1.AuthFactor{emailauthnv1.AuthFactor_AUTH_FACTOR_PASSKEY}
}

func (passkeyFactor) Offered(s *State) bool {
	p := s.Policy
	if !p.PasskeyEnabled || !webauthn.ValidRPID(p.PasskeyRpID) {
		return false
	}
	passkeys := s.Enrolled.Passkeys
	switch s.Flow.Step {
	case StepIdentify:
		return s.Flow.Intent == IntentSignIn
	case StepFirstFactor:
		switch s.Flow.Intent {
		case IntentSignIn:
			return true
		case IntentReauthenticate:
			return passkeys > 0
		}
	case StepSecondFactor:
		firstWasPasskey := s.Flow.FirstFactor != nil && *s.Flow.FirstFactor == "passkey"
		return secondFactorAsked(s) && p.MfaPasskey && passkeys > 0 && !firstWasPasskey
	case StepEnroll:
		if s.Flow.Aal < s.Flow.RequiredAal {
			return p.MfaPasskey && passkeys < webauthn.MaxPerUser
		}
		return passkeyOffer(s)
	}
	return false
}

func passkeyOffer(s *State) bool {
	return s.Policy.PasskeyEnabled && s.Policy.PasskeyEnrollmentPrompt && s.Flow.OfferEnrollment &&
		(s.Flow.Intent == IntentSignIn || s.Flow.Intent == IntentResetPassword) &&
		s.User != nil && s.User.EnrollPromptDismissedAt == nil && s.Enrolled.Passkeys == 0 && webauthn.ValidRPID(s.Policy.PasskeyRpID)
}

func (passkeyFactor) Accepts(s *State, in Input) bool {
	switch in.Kind {
	case InputPasskeyAssertion, InputBeginPasskey, InputPasskeyRegistration:
		return s.Policy.PasskeyEnabled
	}
	return false
}

func (passkeyFactor) Load(ctx context.Context, e *Engine, q *sqlc.Queries, s *State) error {
	if !s.Policy.PasskeyEnabled {
		return nil
	}
	owned, err := q.ListUserPasskeys(ctx, sqlc.ListUserPasskeysParams{ProjectID: s.Project.ID, UserID: s.User.ID})
	if err != nil {
		return fmt.Errorf("list passkeys: %w", err)
	}
	s.passkey.owned = owned
	if s.Flow.Step == StepEnroll && s.passkey.rpName == "" {
		branding, err := q.GetBranding(ctx, s.Project.ID)
		if err != nil && !postgres.IsNotFound(err) {
			return fmt.Errorf("load branding: %w", err)
		}
		s.passkey.rpName = branding.ProductName
	}
	return nil
}

func (f passkeyFactor) Apply(ctx context.Context, e *Engine, q *sqlc.Queries, s *State, in Input) (*Proof, error) {
	switch in.Kind {
	case InputBeginPasskey:
		return nil, f.begin(s)
	case InputPasskeyRegistration:
		return f.register(ctx, e, q, s, in)
	}
	return f.assert(ctx, e, q, s, in.Value)
}

func (e *Engine) relyingParty(s *State) webauthn.RelyingParty {
	return webauthn.ForProject(e.id.Issuer(s.Project.ID), s.Project, s.Policy, s.passkey.rpName)
}

func spendPasskeyChallenge(s *State, ceremony string) ([]byte, bool) {
	f := &s.Flow
	challenge, open := f.PasskeyChallenge, f.PasskeyCeremony
	f.PasskeyChallenge, f.PasskeyCeremony = nil, nil
	if challenge == nil || open == nil || *open != ceremony {
		return nil, false
	}
	return challenge, true
}

func (f passkeyFactor) assert(ctx context.Context, e *Engine, q *sqlc.Queries, s *State, raw string) (*Proof, error) {
	step := s.Flow.Step
	if (step != StepIdentify && step != StepFirstFactor && step != StepSecondFactor) || !f.Offered(s) {
		return nil, stepInvalid(step)
	}
	challenge, ok := spendPasskeyChallenge(s, ceremonyGet)
	if !ok {
		s.Fail(passkeyInvalid("no passkey request is open; use the flow's passkey_request_options"))
		return nil, nil
	}
	a, err := webauthn.ParseAssertion(raw)
	if err != nil {
		return nil, e.fail(ctx, q, s, "passkey", err)
	}
	unknown := passkeyInvalid("this passkey is not registered for this sign-in")
	if s.Flow.Inert {
		return nil, e.fail(ctx, q, s, "passkey", unknown)
	}
	found, err := q.GetPasskeyByCredentialID(ctx, sqlc.GetPasskeyByCredentialIDParams{ProjectID: s.Project.ID, CredentialID: a.CredentialID})
	if postgres.IsNotFound(err) || (err == nil && step != StepIdentify && (s.User == nil || s.User.ID != found.UserID)) {
		return nil, e.fail(ctx, q, s, "passkey", unknown)
	}
	if err != nil {
		return nil, fmt.Errorf("look up passkey: %w", err)
	}
	owner, err := e.lockUser(ctx, q, s, found.UserID)
	if err != nil {
		return nil, err
	}
	p, err := q.GetPasskeyByCredentialIDForUpdate(ctx, sqlc.GetPasskeyByCredentialIDForUpdateParams{ProjectID: s.Project.ID, CredentialID: a.CredentialID})
	if postgres.IsNotFound(err) || (err == nil && p.UserID != owner.ID) {
		return nil, errMoved
	}
	if err != nil {
		return nil, fmt.Errorf("lock passkey: %w", err)
	}
	var allow []sqlc.Passkey
	if step == StepSecondFactor || s.Flow.Intent == IntentReauthenticate {
		allow = s.passkey.owned
	}
	use, err := e.relyingParty(s).VerifyAssertion(challenge, a, webauthn.UserOf(owner), p, allow)
	if err != nil {
		return nil, e.fail(ctx, q, s, "passkey", err)
	}
	if use.Regressed {
		if !p.BackupEligible {
			if err := securitylog.Write(ctx, q, s.Caller.Event(securitylog.Event{
				Type:    emailauthnv1.EventType_EVENT_TYPE_PASSKEY_SIGN_COUNT_REGRESSED,
				Failure: true,
				Reason:  emailauthnv1.ErrorReason_ERROR_REASON_PASSKEY_INVALID,
				User:    &owner,
				FlowID:  &s.Flow.ID,
				Target:  webauthn.Target(p),
				Detail:  map[string]any{"stored": p.SignCount, "presented": use.Presented},
			})); err != nil {
				return nil, err
			}
			return nil, e.fail(ctx, q, s, "passkey", passkeyInvalid("this passkey's signature counter went backwards, the mark of a cloned authenticator"))
		}
		e.id.Logger().WarnContext(ctx, "a synced passkey's signature counter did not advance",
			"passkey", p.ID,
		)
	}
	if owner.BlockedAt != nil {
		return nil, identity.UserBlocked()
	}
	if _, err := q.RecordPasskeyUse(ctx, sqlc.RecordPasskeyUseParams{ID: p.ID, SignCount: int64(use.SignCount), BackedUp: use.BackedUp, UsedAt: &s.Now}); err != nil {
		return nil, fmt.Errorf("record passkey use: %w", err)
	}
	amr := passkeyAMR(p.BackupEligible, use.UserVerified)
	if step == StepSecondFactor {
		return &Proof{SecondFactor: "passkey", AMR: amr, AAL: 2}, nil
	}
	if step == StepIdentify {
		s.User, s.Flow.UserID, s.Flow.Email = &owner, &owner.ID, owner.Email
	}
	aal := int16(1)
	if use.UserVerified && s.Policy.PasskeySatisfiesMfa {
		aal = 2
	}
	return &Proof{FirstFactor: "passkey", AMR: amr, AAL: aal}, nil
}

func (f passkeyFactor) begin(s *State) error {
	if s.Flow.Step != StepEnroll || s.User == nil || !f.Offered(s) {
		return stepInvalid(s.Flow.Step)
	}
	if len(s.passkey.owned) >= webauthn.MaxPerUser {
		return webauthn.LimitReached()
	}
	ceremony := ceremonyCreate
	s.Flow.PasskeyChallenge, s.Flow.PasskeyCeremony = webauthn.NewChallenge(), &ceremony
	return nil
}

func (f passkeyFactor) register(ctx context.Context, e *Engine, q *sqlc.Queries, s *State, in Input) (*Proof, error) {
	if s.Flow.Step != StepEnroll || s.User == nil || !f.Offered(s) {
		return nil, stepInvalid(s.Flow.Step)
	}
	challenge, ok := spendPasskeyChallenge(s, ceremonyCreate)
	if !ok {
		s.Fail(apierr.New(connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_PASSKEY_REGISTRATION_INVALID,
			"no passkey registration is open; send begin_passkey_registration first"))
		return nil, nil
	}
	rp := e.relyingParty(s)
	r, err := webauthn.ParseRegistration(in.Value)
	if err != nil {
		s.Fail(err)
		return nil, nil
	}
	cred, err := rp.VerifyRegistration(challenge, r, webauthn.UserOf(*s.User))
	if err != nil {
		s.Fail(err)
		return nil, nil
	}
	p, err := webauthn.Register(ctx, q, s.Caller, *s.User, rp.ID, cred, in.DisplayName, s.Now)
	if apierr.ReasonOf(err) != emailauthnv1.ErrorReason_ERROR_REASON_UNSPECIFIED {
		s.Fail(err)
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	s.passkey.owned = append(s.passkey.owned, p)
	s.Enrolled.Passkeys++
	if webauthn.Counts(s.Policy) {
		if s.RecoveryCodes, err = totp.New(e.id).FirstRecoveryCodes(ctx, q, s.Caller, *s.User, s.Now); err != nil {
			return nil, err
		}
	}
	notice, err := webauthn.QueueAddedNotice(ctx, e.id, q, s.Caller, *s.User, s.Flow.Locale, p)
	if err != nil {
		return nil, err
	}
	s.Notify(notice)
	if s.Flow.Aal < s.Flow.RequiredAal {
		return &Proof{SecondFactor: "passkey", AMR: passkeyAMR(cred.BackupEligible, cred.UserVerified), AAL: 2}, nil
	}
	return nil, e.complete(ctx, q, s)
}

func preparePasskey(s *State) {
	f := &s.Flow
	want := ""
	if f.State == StateActive && (passkeyFactor{}).Offered(s) {
		switch f.Step {
		case StepIdentify, StepFirstFactor, StepSecondFactor:
			want = ceremonyGet
		case StepEnroll:
			if f.PasskeyCeremony != nil && *f.PasskeyCeremony == ceremonyCreate {
				want = ceremonyCreate
			}
		}
	}
	switch {
	case want == "":
		f.PasskeyChallenge, f.PasskeyCeremony = nil, nil
	case f.PasskeyChallenge == nil || f.PasskeyCeremony == nil || *f.PasskeyCeremony != want:
		f.PasskeyChallenge, f.PasskeyCeremony = webauthn.NewChallenge(), &want
	}
}

func (e *Engine) passkeyOptions(s *State) (request, creation string) {
	f := s.Flow
	if f.State != StateActive || f.PasskeyChallenge == nil || f.PasskeyCeremony == nil || !webauthn.ValidRPID(s.Policy.PasskeyRpID) {
		return "", ""
	}
	rp := e.relyingParty(s)
	switch {
	case *f.PasskeyCeremony == ceremonyGet:
		var allow []sqlc.Passkey
		if f.Step == StepSecondFactor || f.Intent == IntentReauthenticate {
			allow = s.passkey.owned
		}
		return rp.RequestOptions(f.PasskeyChallenge, allow), ""
	case *f.PasskeyCeremony == ceremonyCreate && s.User != nil:
		return "", rp.CreationOptions(f.PasskeyChallenge, webauthn.UserOf(*s.User), s.passkey.owned)
	}
	return "", ""
}

func dismissPasskeyOffer(ctx context.Context, q *sqlc.Queries, s *State) error {
	if !passkeyOffer(s) {
		return nil
	}
	if err := q.DismissPasskeyPrompt(ctx, sqlc.DismissPasskeyPromptParams{ProjectID: s.Project.ID, ID: s.User.ID, EnrollPromptDismissedAt: &s.Now}); err != nil {
		return fmt.Errorf("dismiss passkey prompt: %w", err)
	}
	s.User.EnrollPromptDismissedAt = &s.Now
	return nil
}
