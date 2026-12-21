package flow

import (
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/wire"
)

type Result struct {
	Flow            sqlc.Flow
	Project         sqlc.Project
	Challenge       *sqlc.Challenge
	Factors         []emailauthnv1.AuthFactor
	CaptchaRequired bool
	Skippable       bool
	EndedByBlock    bool
	Token           string
	Code            string
	Link            string
	SignIn          *SignIn
	TotpEnrollment  *emailauthnv1.TotpEnrollment
	RecoveryCodes   []string

	PasskeyRequestOptions  string
	PasskeyCreationOptions string

	AuthorizationURI string
}

type SignIn struct {
	User        sqlc.EndUser
	UserCreated bool
	Session     *sqlc.Session
	Tokens      identity.Tokens
	Secret      bool
}

type Approval struct {
	Flow       sqlc.Flow
	Approvable bool
}

type LinkResult struct {
	Own      *Result
	Approval *Approval
	Decided  bool
}

func (e *Engine) result(s *State) Result {
	r := Result{
		Flow:      s.Flow,
		Project:   s.Project,
		Challenge: s.Challenge,
		Factors:   e.offered(s),
		Skippable: (s.Flow.Step == StepNewPassword && s.passwordSkippable()) || (s.Flow.Step == StepEnroll && s.Flow.Aal >= s.Flow.RequiredAal),
		Code:      s.code,
		Link:      s.link,

		EndedByBlock: s.endedByBlock(),

		TotpEnrollment: s.TotpEnrollment,
		RecoveryCodes:  s.RecoveryCodes,

		AuthorizationURI: s.authorizationURI,
	}
	r.PasskeyRequestOptions, r.PasskeyCreationOptions = e.passkeyOptions(s)
	r.CaptchaRequired = s.Publishable() && s.Rules.CaptchaProvider != "none" && s.Flow.CaptchaPassedAt == nil
	if s.Flow.Surface == string(SurfaceAPI) {
		r.Token = e.Token(s.Flow.ID)
	}
	return r
}

func (e *Engine) offered(s *State) []emailauthnv1.AuthFactor {
	if s.Flow.State != StateActive {
		return nil
	}
	var out []emailauthnv1.AuthFactor
	for _, f := range e.factors {
		if f.Offered(s) {
			out = append(out, f.Kinds(s)...)
		}
	}
	return out
}

func (r Result) Proto(now time.Time) *emailauthnv1.Flow {
	return wire.Flow(wire.FlowView{
		Flow:            r.Flow,
		Challenge:       r.Challenge,
		CodeLength:      r.Project.CodeLength,
		Factors:         r.Factors,
		CaptchaRequired: r.CaptchaRequired,
		Skippable:       r.Skippable,
		Now:             now,

		PasskeyRequestOptions:  r.PasskeyRequestOptions,
		PasskeyCreationOptions: r.PasskeyCreationOptions,
	})
}

func (s *SignIn) Proto(user *emailauthnv1.User) *emailauthnv1.SignInResult {
	if s == nil {
		return nil
	}
	if !s.Secret {
		user.ClearMetadata()
	}
	out := emailauthnv1.SignInResult_builder{
		User:        user,
		UserCreated: proto.Bool(s.UserCreated),
	}.Build()
	if s.Session != nil {
		out.SetSession(wire.Session(*s.Session))
		out.SetAccessToken(s.Tokens.AccessToken)
		out.SetAccessTokenExpireTime(timestamppb.New(s.Tokens.AccessExpires))
		out.SetRefreshToken(s.Tokens.RefreshToken)
	}
	return out
}
