package dashboard

import (
	"context"
	"fmt"
	"slices"
	"uuid"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"

	dashboardv1 "github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1/dashboardv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/captcha"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/identity/flow"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/securitylog"
	"github.com/MicahParks/emailauthn/internal/wire"
)

type SignInServer struct {
	*Deps
	engine *flow.Engine
}

var _ dashboardv1connect.SignInServiceHandler = (*SignInServer)(nil)

func NewSignInServer(d *Deps) *SignInServer {
	s := &SignInServer{Deps: d}
	s.engine = flow.New(d.Identities, flow.Hooks{SignUpAllowed: s.maySignIn})
	return s
}

func (s *SignInServer) maySignIn(ctx context.Context, q *sqlc.Queries, _ sqlc.Project, email string) (bool, error) {
	if slices.Contains(s.Config.Admins, email) {
		return true, nil
	}
	invited, err := q.HasInvitation(ctx, email)
	if err != nil {
		return false, fmt.Errorf("look up invitations: %w", err)
	}
	return invited, nil
}

func (s *SignInServer) ensureAccount(ctx context.Context, r *request, user sqlc.EndUser) error {
	return s.DB.Tx(ctx, func(q *sqlc.Queries) error {
		if _, err := q.GetAccountByEndUser(ctx, user.ID); err == nil {
			return nil
		} else if !postgres.IsNotFound(err) {
			return fmt.Errorf("load account: %w", err)
		}
		account, err := q.CreateAccount(ctx, sqlc.CreateAccountParams{EndUserID: user.ID, InstanceAdmin: slices.Contains(s.Config.Admins, user.Email)})
		if err != nil {
			return fmt.Errorf("create account: %w", err)
		}
		principal := Principal{Account: account, Email: user.Email, IP: r.ip, UserAgent: r.userAgent}
		return securitylog.Write(ctx, q, securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_ACCOUNT_CREATED,
			Origin: principal.Origin(),
			Email:  user.Email,
			Target: AccountTarget(account, user.Email),
			Detail: map[string]any{"instance_admin": account.InstanceAdmin},
		})
	})
}

func (s *SignInServer) captchaOn() bool {
	return captcha.Provider(s.Config.Captcha.Provider) != captcha.None
}

func (s *SignInServer) checkCaptcha(ctx context.Context, r *request, token string) error {
	if token == "" {
		return apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_CAPTCHA_REQUIRED, "this instance requires a %s token to sign in", s.Config.Captcha.Provider)
	}
	ok, err := s.Captcha.Verify(ctx, captcha.Provider(s.Config.Captcha.Provider), s.Config.Captcha.Secret, token, r.ip)
	if err != nil {
		return err
	}
	if !ok {
		return apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_CAPTCHA_FAILED, "the CAPTCHA was not accepted; try again")
	}
	return nil
}

func (s *SignInServer) recordBlocked(ctx context.Context, caller identity.Caller, email string, flowID *uuid.UUID, err error) {
	normalized, normErr := identity.NormalizeEmail(email)
	if normErr != nil {
		normalized = ""
	}
	if writeErr := s.DB.Tx(ctx, func(q *sqlc.Queries) error {
		return securitylog.Write(ctx, q, caller.Event(securitylog.Event{
			Type:    emailauthnv1.EventType_EVENT_TYPE_SIGN_IN_BLOCKED,
			Failure: true,
			Reason:  apierr.ReasonOf(err),
			Email:   normalized,
			FlowID:  flowID,
		}))
	}); writeErr != nil {
		s.Logger.ErrorContext(ctx, "could not record a blocked dashboard sign-in",
			"error", writeErr,
		)
	}
}

func emailsAtOnce(config *emailauthnv1.ProjectConfig, intent emailauthnv1.FlowIntent) bool {
	if intent == emailauthnv1.FlowIntent_FLOW_INTENT_RESET_PASSWORD {
		return true
	}
	factors := config.GetFirstFactors()
	return len(factors) > 0 && !slices.ContainsFunc(factors, func(f emailauthnv1.AuthFactor) bool {
		return f != emailauthnv1.AuthFactor_AUTH_FACTOR_EMAIL_CODE && f != emailauthnv1.AuthFactor_AUTH_FACTOR_EMAIL_LINK
	})
}

func captchaGated(config *emailauthnv1.ProjectConfig, f sqlc.Flow, kind flow.InputKind) bool {
	switch kind {
	case flow.InputSendEmail, flow.InputForgotPassword, flow.InputPassword:
		return true
	case flow.InputIdentify:
		return emailsAtOnce(config, wire.EnumOf[emailauthnv1.FlowIntent](f.Intent))
	default:
		return false
	}
}

func (s *SignInServer) passCaptcha(ctx context.Context, project sqlc.Project, id uuid.UUID) error {
	now := s.Identities.Now()
	if err := s.DB.MarkFlowCaptchaPassed(ctx, sqlc.MarkFlowCaptchaPassedParams{Now: &now, ProjectID: project.ID, ID: id}); err != nil {
		return fmt.Errorf("record the CAPTCHA: %w", err)
	}
	return nil
}

func signInID(name string) (resource.ID, error) {
	ids, err := resource.Parse(resource.SignIn, name)
	if err != nil {
		return resource.ID{}, apierr.InvalidArgument("name: %v", err)
	}
	return ids[0], nil
}

func (d *Deps) signInConfig(ctx context.Context, project sqlc.Project) (*emailauthnv1.ProjectConfig, error) {
	config, err := d.Identities.ProjectConfig(ctx, project)
	if err != nil {
		return nil, err
	}
	provider := captcha.Provider(d.Config.Captcha.Provider)
	instance := emailauthnv1.CaptchaConfig_builder{Provider: wire.EnumOf[emailauthnv1.CaptchaProvider](string(provider)).Enum()}.Build()
	if provider != captcha.None {
		instance.SetSiteKey(d.Config.Captcha.SiteKey)
	}
	config.SetCaptcha(instance)
	return config, nil
}

func (s *SignInServer) signIn(config *emailauthnv1.ProjectConfig, r flow.Result) *dashboardv1.SignIn {
	f := r.Proto(s.Identities.Now())
	f.SetCaptchaRequired(s.captchaOn() && r.Flow.CaptchaPassedAt == nil)
	return dashboardv1.SignIn_builder{
		Name:          proto.String(resource.Format(resource.SignIn, r.Flow.ID)),
		Flow:          f,
		ProjectConfig: config,
	}.Build()
}

func (s *SignInServer) signedIn(ctx context.Context, r *request, in *flow.SignIn) error {
	if in == nil || in.Session == nil {
		return nil
	}
	if err := s.ensureAccount(ctx, r, in.User); err != nil {
		return err
	}
	s.Sessions.setCookies(r.writer, in.Tokens, in.Session.ExpiresAt)
	return nil
}

func (s *SignInServer) CreateSignIn(ctx context.Context, req *dashboardv1.CreateSignInRequest) (*dashboardv1.CreateSignInResponse, error) {
	r := requestFrom(ctx)
	caller, err := s.Sessions.systemCaller(ctx, r)
	if err != nil {
		return nil, err
	}
	intent := req.GetIntent()
	if intent == emailauthnv1.FlowIntent_FLOW_INTENT_UNSPECIFIED {
		intent = emailauthnv1.FlowIntent_FLOW_INTENT_SIGN_IN
	}
	if intent != emailauthnv1.FlowIntent_FLOW_INTENT_SIGN_IN && intent != emailauthnv1.FlowIntent_FLOW_INTENT_RESET_PASSWORD {
		return nil, apierr.InvalidArgument("the dashboard starts SIGN_IN and RESET_PASSWORD flows")
	}
	config, err := s.signInConfig(ctx, caller.Project)
	if err != nil {
		return nil, err
	}
	gated := s.captchaOn() && req.GetEmail() != "" && emailsAtOnce(config, intent)
	if gated {
		if err := s.checkCaptcha(ctx, r, req.GetCaptchaToken()); err != nil {
			s.recordBlocked(ctx, caller, req.GetEmail(), nil, err)
			return nil, err
		}
	}
	result, err := s.engine.Create(ctx, caller, flow.SurfaceDashboard, flow.Binding{CookieHash: s.Sessions.binding(r)}, flow.CreateParams{
		Intent:          wire.EnumText(intent),
		Email:           req.GetEmail(),
		Locale:          req.GetLocale(),
		LinkURL:         s.Config.PublicURL + "/login",
		OfferEnrollment: true,
	})
	if err != nil {
		return nil, err
	}
	if gated {
		if err := s.passCaptcha(ctx, caller.Project, result.Flow.ID); err != nil {
			return nil, err
		}
		now := s.Identities.Now()
		result.Flow.CaptchaPassedAt = &now
	}
	return dashboardv1.CreateSignInResponse_builder{SignIn: s.signIn(config, result)}.Build(), nil
}

func (s *SignInServer) GetSignIn(ctx context.Context, req *dashboardv1.GetSignInRequest) (*dashboardv1.GetSignInResponse, error) {
	r := requestFrom(ctx)
	id, err := signInID(req.GetName())
	if err != nil {
		return nil, err
	}
	caller, err := s.Sessions.systemCaller(ctx, r)
	if err != nil {
		return nil, err
	}
	result, err := s.engine.Get(ctx, caller, flow.SurfaceDashboard, id.UUID, flow.Binding{CookieHash: r.flowCookie})
	if err != nil {
		return nil, err
	}
	config, err := s.signInConfig(ctx, caller.Project)
	if err != nil {
		return nil, err
	}
	return dashboardv1.GetSignInResponse_builder{SignIn: s.signIn(config, result)}.Build(), nil
}

func (s *SignInServer) AdvanceSignIn(ctx context.Context, req *dashboardv1.AdvanceSignInRequest) (*dashboardv1.AdvanceSignInResponse, error) {
	r := requestFrom(ctx)
	id, err := signInID(req.GetName())
	if err != nil {
		return nil, err
	}
	in, err := flow.ActionFrom(req)
	if err != nil {
		return nil, err
	}
	if in.Kind == flow.InputSendEmail {
		in.SendEmail = flow.SendEmail{Preset: in.SendEmail.Preset, Locale: in.SendEmail.Locale}
	}
	caller, err := s.Sessions.systemCaller(ctx, r)
	if err != nil {
		return nil, err
	}
	config, err := s.signInConfig(ctx, caller.Project)
	if err != nil {
		return nil, err
	}
	if s.captchaOn() {
		if err := s.captchaOnce(ctx, r, caller, config, id.UUID, in.Kind, req.GetCaptchaToken()); err != nil {
			return nil, err
		}
	}
	result, err := s.engine.Advance(ctx, caller, flow.SurfaceDashboard, id.UUID, flow.Binding{CookieHash: r.flowCookie}, in)
	if err != nil {
		return nil, err
	}
	if err := s.signedIn(ctx, r, result.SignIn); err != nil {
		return nil, err
	}
	return dashboardv1.AdvanceSignInResponse_builder{
		SignIn:         s.signIn(config, result),
		TotpEnrollment: result.TotpEnrollment,
		RecoveryCodes:  result.RecoveryCodes,
	}.Build(), nil
}

func (s *SignInServer) captchaOnce(ctx context.Context, r *request, caller identity.Caller, config *emailauthnv1.ProjectConfig, id uuid.UUID, kind flow.InputKind, token string) error {
	f, err := s.DB.GetFlow(ctx, sqlc.GetFlowParams{ProjectID: caller.Project.ID, ID: id})
	if postgres.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("load flow: %w", err)
	}
	if f.CaptchaPassedAt != nil || f.State != flow.StateActive || !captchaGated(config, f, kind) {
		return nil
	}
	if err := s.checkCaptcha(ctx, r, token); err != nil {
		s.recordBlocked(ctx, caller, f.Email, &f.ID, err)
		return err
	}
	return s.passCaptcha(ctx, caller.Project, f.ID)
}

func (s *SignInServer) VerifySignInLink(ctx context.Context, req *dashboardv1.VerifySignInLinkRequest) (*dashboardv1.VerifySignInLinkResponse, error) {
	r := requestFrom(ctx)
	caller, err := s.Sessions.systemCaller(ctx, r)
	if err != nil {
		return nil, err
	}
	result, err := s.engine.VerifyLink(ctx, caller, flow.SurfaceDashboard, req.GetLinkToken(), flow.Binding{CookieHash: r.flowCookie}, req.GetDecision())
	if err != nil {
		return nil, err
	}
	out := dashboardv1.VerifySignInLinkResponse_builder{Decided: proto.Bool(result.Decided)}.Build()
	if result.Own != nil {
		if err := s.signedIn(ctx, r, result.Own.SignIn); err != nil {
			return nil, err
		}
		config, err := s.signInConfig(ctx, caller.Project)
		if err != nil {
			return nil, err
		}
		out.SetSignIn(s.signIn(config, *result.Own))
	}
	if result.Approval != nil {
		out.SetApproval(wire.LinkApproval(result.Approval.Flow, result.Approval.Approvable))
	}
	return out, nil
}

func (s *SignInServer) SignOut(ctx context.Context, _ *dashboardv1.SignOutRequest) (*dashboardv1.SignOutResponse, error) {
	r := requestFrom(ctx)
	s.Sessions.clearCookies(r.writer)
	if r.refresh == "" {
		return &dashboardv1.SignOutResponse{}, nil
	}
	caller, err := s.Sessions.systemCaller(ctx, r)
	if err != nil {
		return nil, err
	}
	if _, err := s.Identities.RevokeSessionByRefreshToken(ctx, caller, r.refresh); err != nil && apierr.ReasonOf(err) == emailauthnv1.ErrorReason_ERROR_REASON_UNSPECIFIED {
		return nil, err
	}
	return &dashboardv1.SignOutResponse{}, nil
}
