package oidc

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"uuid"

	"connectrpc.com/connect/v2"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/identity/flow"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/secret"
	"github.com/MicahParks/emailauthn/internal/securitylog"
)

const (
	loginLifetime  = 15 * time.Minute
	claimLifetime  = 10 * time.Minute
	codeLifetime   = time.Minute
	codePrefix     = "ea_ac_"
	SecretPrefix   = "ea_cs_"
	tokenBytes     = 32
	hostedLogin    = "/auth/login"
	hostedVerify   = "/auth/verify"
	hostedLogout   = "/auth/logout"
	maxParamLength = 2000

	deniedGroups = "access_denied"
)

type Provider struct {
	Logger         *slog.Logger
	DB             *postgres.DB
	Identities     *identity.Service
	Engine         *flow.Engine
	PublicURL      string
	ClientIPHeader string
}

type LoginView struct {
	Login           sqlc.OidcLogin
	Client          sqlc.OidcClient
	ClientLogoURI   string
	Project         sqlc.Project
	Config          *emailauthnv1.ProjectConfig
	Flow            flow.Result
	StepUp          bool
	ErrorMessage    string
	ConfirmAddress  string
	ConfirmApproval bool
}

var errLoginTaken = errors.New("login already completed")

func NewSecret() string {
	return SecretPrefix + secret.Token(tokenBytes)
}

func (p *Provider) Secure() bool {
	return strings.HasPrefix(p.PublicURL, "https://")
}

func expired() error {
	return apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_EXPIRED, "this sign-in expired; go back to the application and start again")
}

func taken() error {
	return apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_COMPLETED, "this sign-in already returned to the application")
}

func notBound() error {
	return apierr.New(connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_TOKEN_INVALID,
		"this sign-in does not exist in this browser; go back to the application and start again")
}

func (p *Provider) caller(project sqlc.Project, origin securitylog.Origin) identity.Caller {
	origin.Source = securitylog.SourceHosted
	return identity.Caller{Project: project, Origin: origin}
}

func (p *Provider) load(ctx context.Context, id uuid.UUID, cookieHash []byte) (sqlc.GetOidcLoginRow, sqlc.Project, error) {
	row, err := p.DB.GetOidcLogin(ctx, id)
	if postgres.IsNotFound(err) {
		return sqlc.GetOidcLoginRow{}, sqlc.Project{}, notBound()
	}
	if err != nil {
		return sqlc.GetOidcLoginRow{}, sqlc.Project{}, fmt.Errorf("load login: %w", err)
	}
	if len(cookieHash) == 0 || string(cookieHash) != string(row.OidcLogin.BrowserHash) || row.OidcLogin.FlowID == nil {
		return sqlc.GetOidcLoginRow{}, sqlc.Project{}, notBound()
	}
	project, err := p.Identities.Project(ctx, row.OidcLogin.ProjectID)
	if err != nil {
		return sqlc.GetOidcLoginRow{}, sqlc.Project{}, err
	}
	return row, project, nil
}

func (p *Provider) awaited(ctx context.Context, b Browser, row sqlc.GetOidcLoginRow, project sqlc.Project, f sqlc.Flow) (*liveSession, error) {
	login := row.OidcLogin
	if login.CompletedAt != nil || login.BrowserSessionID == nil || f.State != flow.StateActive || row.OidcClient.AlwaysReauthenticate {
		return nil, nil
	}
	live, err := p.browserSession(ctx, b.Request, project)
	if err != nil || live == nil || live.row.ID != *login.BrowserSessionID || p.stale(login.MaxAge, live) {
		return nil, err
	}
	admitted, err := p.DB.OidcClientAdmitsUser(ctx, sqlc.OidcClientAdmitsUserParams{OidcClientID: login.OidcClientID, UserID: live.user.ID})
	if err != nil {
		return nil, fmt.Errorf("check allowed groups: %w", err)
	}
	if !admitted {
		return nil, nil
	}
	return live, nil
}

func (p *Provider) view(ctx context.Context, b Browser, row sqlc.GetOidcLoginRow, project sqlc.Project, r flow.Result) (LoginView, error) {
	config, err := p.Identities.ProjectConfig(ctx, project)
	if err != nil {
		return LoginView{}, err
	}
	confirm, err := p.awaited(ctx, b, row, project, r.Flow)
	if err != nil {
		return LoginView{}, err
	}
	logo := ""
	versions, err := p.DB.ListOidcClientLogoVersions(ctx, []uuid.UUID{row.OidcClient.ID})
	if err != nil {
		return LoginView{}, fmt.Errorf("load client logo: %w", err)
	}
	if len(versions) > 0 {
		logo = ClientLogoURI(p.Identities.Issuer(project.ID), row.OidcClient.ID, versions[0].Version)
	}
	v := LoginView{
		Login:         row.OidcLogin,
		Client:        row.OidcClient,
		ClientLogoURI: logo,
		Project:       project,
		Config:        config,
		Flow:          r,
		StepUp:        row.OidcClient.AlwaysReauthenticate || strings.Contains(" "+row.OidcLogin.AcrValues+" ", " "+acrAAL2+" "),

		ConfirmApproval: row.OidcLogin.CompletedAt == nil && r.Flow.ApprovedElsewhere && r.Flow.State == flow.StateCompleted,
	}
	if confirm != nil {
		v.ConfirmAddress = confirm.user.Email
	}
	if row.OidcLogin.DeniedReason != "" {
		v.ErrorMessage = deniedMessage(row.OidcClient, r.Flow.Locale)
	}
	return v, nil
}

func deniedMessage(client sqlc.OidcClient, locale string) string {
	return textsFor(locale).fill(textAccessDenied, "client", client.DisplayName)
}

func (p *Provider) Login(ctx context.Context, id uuid.UUID, b Browser) (LoginView, error) {
	cookieHash := p.bindingHash(b.Request)
	row, project, err := p.load(ctx, id, cookieHash)
	if err != nil {
		return LoginView{}, err
	}
	r, err := p.Engine.Get(ctx, p.caller(project, b.Origin), flow.SurfaceHosted, *row.OidcLogin.FlowID, flow.Binding{CookieHash: cookieHash})
	if err != nil {
		return LoginView{}, err
	}
	if row.OidcLogin.CompletedAt != nil && r.Flow.State != flow.StateCompleted {
		return LoginView{}, taken()
	}
	return p.view(ctx, b, row, project, r)
}

func (p *Provider) Advance(ctx context.Context, id uuid.UUID, b Browser, in flow.Input) (LoginView, error) {
	cookieHash := p.bindingHash(b.Request)
	row, project, err := p.load(ctx, id, cookieHash)
	if err != nil {
		return LoginView{}, err
	}
	if row.OidcLogin.CompletedAt != nil {
		return LoginView{}, taken()
	}
	if !p.Identities.Now().Before(row.OidcLogin.ExpiresAt) {
		return LoginView{}, expired()
	}
	switch in.Kind {
	case flow.InputCollect:
		return LoginView{}, apierr.InvalidArgument("the hosted page continues a completed sign-in with ContinueLogin")
	case flow.InputSendEmail:
		in.SendEmail = flow.SendEmail{Preset: in.SendEmail.Preset, Locale: in.SendEmail.Locale}
	}
	r, err := p.Engine.Advance(ctx, p.caller(project, b.Origin), flow.SurfaceHosted, *row.OidcLogin.FlowID, flow.Binding{CookieHash: cookieHash, SessionHash: p.sessionHash(b.Request, project.ID)}, in)
	if err != nil {
		return LoginView{}, err
	}
	return p.view(ctx, b, row, project, r)
}

func (p *Provider) VerifyLink(ctx context.Context, b Browser, linkToken string, decision emailauthnv1.LinkDecision) (*LoginView, flow.LinkResult, *emailauthnv1.ProjectConfig, error) {
	invalid := apierr.New(connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_LINK_TOKEN_INVALID, "this link is not valid")
	if linkToken == "" {
		return nil, flow.LinkResult{}, nil, apierr.InvalidArgument("link_token is required")
	}
	projectID, err := p.DB.GetChallengeProjectByLinkHash(ctx, secret.Hash(linkToken))
	if postgres.IsNotFound(err) {
		return nil, flow.LinkResult{}, nil, invalid
	}
	if err != nil {
		return nil, flow.LinkResult{}, nil, fmt.Errorf("look up link: %w", err)
	}
	project, err := p.Identities.Project(ctx, projectID)
	if err != nil {
		return nil, flow.LinkResult{}, nil, err
	}
	cookieHash := p.bindingHash(b.Request)
	result, err := p.Engine.VerifyLink(ctx, p.caller(project, b.Origin), flow.SurfaceHosted, linkToken, flow.Binding{CookieHash: cookieHash, SessionHash: p.sessionHash(b.Request, project.ID)}, decision)
	if err != nil {
		return nil, flow.LinkResult{}, nil, err
	}
	config, err := p.Identities.ProjectConfig(ctx, project)
	if err != nil {
		return nil, flow.LinkResult{}, nil, err
	}
	if result.Own == nil {
		return nil, result, config, nil
	}
	login, err := p.DB.GetOidcLoginByFlow(ctx, &result.Own.Flow.ID)
	if postgres.IsNotFound(err) {
		return nil, flow.LinkResult{}, nil, invalid
	}
	if err != nil {
		return nil, flow.LinkResult{}, nil, fmt.Errorf("load login by flow: %w", err)
	}
	row, project, err := p.load(ctx, login.ID, cookieHash)
	if err != nil {
		return nil, flow.LinkResult{}, nil, err
	}
	view, err := p.view(ctx, b, row, project, *result.Own)
	if err != nil {
		return nil, flow.LinkResult{}, nil, err
	}
	return &view, result, config, nil
}

type settled struct {
	row     sqlc.GetOidcLoginRow
	login   sqlc.OidcLogin
	project sqlc.Project
	locale  string
}

func (p *Provider) settle(ctx context.Context, id uuid.UUID, b Browser, confirmed bool) (settled, error) {
	cookieHash := p.bindingHash(b.Request)
	row, project, err := p.load(ctx, id, cookieHash)
	if err != nil {
		return settled{}, err
	}
	login := row.OidcLogin
	c := p.caller(project, b.Origin)
	r, err := p.Engine.Get(ctx, c, flow.SurfaceHosted, *login.FlowID, flow.Binding{CookieHash: cookieHash})
	if err != nil {
		return settled{}, err
	}
	if r.Flow.State != flow.StateCompleted || r.Flow.UserID == nil || r.Flow.CompletedAt == nil {
		if login.CompletedAt != nil {
			return settled{}, taken()
		}
		if r.EndedByBlock {
			return settled{}, identity.UserBlocked()
		}
		if r.Flow.State != flow.StateActive {
			return settled{}, expired()
		}
		return settled{}, apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_STEP_INVALID, "finish signing in first")
	}
	if login.CompletedAt == nil {
		if !p.Identities.Now().Before(login.ExpiresAt) {
			return settled{}, expired()
		}
		if r.Flow.ApprovedElsewhere && !confirmed {
			return settled{}, apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_CONFIRMATION_REQUIRED,
				"this sign-in was approved from another browser; confirm the account to continue")
		}
		login, err = p.complete(ctx, b, c, row, project, r.Flow)
		if err != nil {
			return settled{}, err
		}
	}
	return settled{row: row, login: login, project: project, locale: r.Flow.Locale}, nil
}

func (p *Provider) Complete(ctx context.Context, id uuid.UUID, b Browser) (string, error) {
	s, err := p.settle(ctx, id, b, false)
	if err != nil || s.login.DeniedReason == "" {
		return "", err
	}
	return deniedMessage(s.row.OidcClient, s.locale), nil
}

func (p *Provider) Confirm(ctx context.Context, id uuid.UUID, b Browser) (Completion, error) {
	cookieHash := p.bindingHash(b.Request)
	row, project, err := p.load(ctx, id, cookieHash)
	if err != nil {
		return Completion{}, err
	}
	login := row.OidcLogin
	if login.CompletedAt != nil {
		return Completion{}, taken()
	}
	now := p.Identities.Now()
	if !now.Before(login.ExpiresAt) {
		return Completion{}, expired()
	}
	r, err := p.Engine.Get(ctx, p.caller(project, b.Origin), flow.SurfaceHosted, *login.FlowID, flow.Binding{CookieHash: cookieHash})
	if err != nil {
		return Completion{}, err
	}
	live, err := p.awaited(ctx, b, row, project, r.Flow)
	if err != nil {
		return Completion{}, err
	}
	if live == nil {
		return Completion{}, apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_STEP_INVALID, "this sign-in has nothing to confirm; sign in instead")
	}
	code := codePrefix + secret.Token(tokenBytes)
	err = p.DB.Tx(ctx, func(q *sqlc.Queries) error {
		done, err := q.CompleteOidcLogin(ctx, sqlc.CompleteOidcLoginParams{ID: id, EndUserID: &live.user.ID, BrowserSessionID: &live.row.ID, CompletedAt: &now})
		if err != nil {
			return fmt.Errorf("complete login: %w", err)
		}
		claimed, err := q.ClaimOidcLoginRedirect(ctx, sqlc.ClaimOidcLoginRedirectParams{ID: id, CodeHash: secret.Hash(code), CodeExpiresAt: new(now.Add(codeLifetime))})
		if err != nil {
			return fmt.Errorf("claim login redirect: %w", err)
		}
		if done == 0 || claimed == 0 {
			return errLoginTaken
		}
		if err := q.TouchBrowserSession(ctx, sqlc.TouchBrowserSessionParams{ID: live.row.ID, LastSeenAt: now}); err != nil {
			return fmt.Errorf("touch browser session: %w", err)
		}
		return nil
	})
	if errors.Is(err, errLoginTaken) {
		return Completion{}, taken()
	}
	if err != nil {
		return Completion{}, err
	}
	return success(login.RedirectUri, login.ResponseMode, code, login.State, p.Identities.Issuer(project.ID)).completion()
}

func (p *Provider) Continue(ctx context.Context, id uuid.UUID, b Browser, confirmed bool) (Completion, error) {
	s, err := p.settle(ctx, id, b, confirmed)
	if err != nil {
		return Completion{}, err
	}
	login := s.login
	if !p.Identities.Now().Before(login.CompletedAt.Add(claimLifetime)) {
		return Completion{}, expired()
	}
	issuer := p.Identities.Issuer(s.project.ID)
	if login.DeniedReason != "" {
		done, err := failure(login.RedirectUri, login.ResponseMode, "access_denied", "this user may not sign in to this application",
			emailauthnv1.ErrorReason_ERROR_REASON_OIDC_ACCESS_DENIED, login.State, issuer).completion()
		done.ErrorMessage = deniedMessage(s.row.OidcClient, s.locale)
		return done, err
	}
	code := codePrefix + secret.Token(tokenBytes)
	claimed, err := p.DB.ClaimOidcLoginRedirect(ctx, sqlc.ClaimOidcLoginRedirectParams{
		ID:            id,
		CodeHash:      secret.Hash(code),
		CodeExpiresAt: new(p.Identities.Now().Add(codeLifetime)),
	})
	if err != nil {
		return Completion{}, fmt.Errorf("claim login redirect: %w", err)
	}
	if claimed == 0 {
		return Completion{}, taken()
	}
	return success(login.RedirectUri, login.ResponseMode, code, login.State, issuer).completion()
}

func (p *Provider) complete(ctx context.Context, b Browser, c identity.Caller, row sqlc.GetOidcLoginRow, project sqlc.Project, f sqlc.Flow) (sqlc.OidcLogin, error) {
	login := row.OidcLogin
	live, err := p.browserSession(ctx, b.Request, project)
	if err != nil {
		return sqlc.OidcLogin{}, err
	}
	auth := identity.Auth{AMR: f.Amr, AAL: max(f.Aal, 1), Time: *f.CompletedAt}
	if auth.AMR == nil {
		auth.AMR = []string{}
	}
	var cookie *http.Cookie
	var user sqlc.EndUser
	denied := ""
	err = p.DB.Tx(ctx, func(q *sqlc.Queries) error {
		var err error
		user, err = identity.LockUser(ctx, q, identity.Caller{Project: project}, *f.UserID)
		if err != nil {
			return err
		}
		if user.BlockedAt != nil {
			return identity.UserBlocked()
		}
		now, err := q.GetFlow(ctx, sqlc.GetFlowParams{ProjectID: project.ID, ID: f.ID})
		if err != nil {
			return fmt.Errorf("load the login's flow: %w", err)
		}
		if now.State != flow.StateCompleted {
			return expired()
		}
		admitted, err := q.OidcClientAdmitsUser(ctx, sqlc.OidcClientAdmitsUserParams{OidcClientID: login.OidcClientID, UserID: user.ID})
		if err != nil {
			return fmt.Errorf("check allowed groups: %w", err)
		}
		if !admitted {
			denied = deniedGroups
		}
		var session sqlc.BrowserSession
		session, cookie, err = p.signInBrowser(ctx, q, b, project, live, user.ID, auth)
		if err != nil {
			return err
		}
		done, err := q.CompleteOidcLogin(ctx, sqlc.CompleteOidcLoginParams{ID: login.ID, EndUserID: &user.ID, BrowserSessionID: &session.ID, DeniedReason: denied, CompletedAt: new(p.Identities.Now())})
		if err != nil {
			return fmt.Errorf("complete login: %w", err)
		}
		if done == 0 {
			return errLoginTaken
		}
		if denied != "" {
			c.User = &user
			return securitylog.Write(ctx, q, c.Event(accessDenied(row.OidcClient, user)))
		}
		return nil
	})
	if err != nil && !errors.Is(err, errLoginTaken) {
		return sqlc.OidcLogin{}, err
	}
	if err == nil && cookie != nil && b.Writer != nil {
		http.SetCookie(b.Writer, cookie)
	}
	fresh, err := p.DB.GetOidcLogin(ctx, login.ID)
	if err != nil {
		return sqlc.OidcLogin{}, fmt.Errorf("reload login: %w", err)
	}
	return fresh.OidcLogin, nil
}
