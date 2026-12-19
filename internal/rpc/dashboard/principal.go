package dashboard

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"time"
	"uuid"

	"connectrpc.com/connect/v2"

	"github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1/dashboardv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/clientip"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/identity/flow"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/securitylog"
)

const (
	accessCookie  = "ea_access"
	refreshCookie = "ea_refresh"
	hostPrefix    = "__Host-"
)

var publicProcedures = []string{
	dashboardv1connect.InstanceServiceGetInstanceProcedure,
	dashboardv1connect.SignInServiceCreateSignInProcedure,
	dashboardv1connect.SignInServiceGetSignInProcedure,
	dashboardv1connect.SignInServiceAdvanceSignInProcedure,
	dashboardv1connect.SignInServiceVerifySignInLinkProcedure,
	dashboardv1connect.SignInServiceSignOutProcedure,
}

type Principal struct {
	Account   sqlc.Account
	Email     string
	SessionID uuid.UUID
	Agent     string
	IP        *netip.Addr
	UserAgent string
}

func (p Principal) Actor() securitylog.Actor {
	id := p.Account.ID
	return securitylog.Actor{Kind: securitylog.ActorAccount, ID: &id, Label: p.Email, Agent: p.Agent}
}

func (p Principal) Origin() securitylog.Origin {
	source := securitylog.SourceDashboard
	if p.Agent != "" {
		source = securitylog.SourceMCP
	}
	return securitylog.Origin{IP: p.IP, UserAgent: p.UserAgent, Source: source, Actor: p.Actor()}
}

type requestKey struct{}

type request struct {
	principal  *Principal
	writer     http.ResponseWriter
	ip         *netip.Addr
	userAgent  string
	refresh    string
	flowCookie []byte
}

func requestFrom(ctx context.Context) *request {
	r, _ := ctx.Value(requestKey{}).(*request)
	return r
}

func principalFrom(ctx context.Context) Principal {
	return *requestFrom(ctx).principal
}

func PrincipalFrom(ctx context.Context) (Principal, bool) {
	r := requestFrom(ctx)
	if r == nil || r.principal == nil {
		return Principal{}, false
	}
	return *r.principal, true
}

func WithPrincipal(ctx context.Context, principal Principal) context.Context {
	return context.WithValue(ctx, requestKey{}, &request{principal: &principal, ip: principal.IP})
}

type Sessions struct {
	Identities     *identity.Service
	DB             *postgres.DB
	System         func(ctx context.Context) (sqlc.Project, error)
	PublicURL      string
	ClientIPHeader string
}

func (s *Sessions) secure() bool {
	return strings.HasPrefix(s.PublicURL, "https://")
}

func (s *Sessions) cookieName(name string) string {
	if s.secure() {
		return hostPrefix + name
	}
	return name
}

func (s *Sessions) cookie(name, value string) *http.Cookie {
	c := &http.Cookie{Name: s.cookieName(name), Value: value, Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode}
	if !s.secure() {
		c.Path, c.Secure = "/api", false
	}
	return c
}

func (s *Sessions) setCookies(w http.ResponseWriter, tokens identity.Tokens, sessionExpires time.Time) {
	access := s.cookie(accessCookie, tokens.AccessToken)
	access.Expires = tokens.AccessExpires
	http.SetCookie(w, access)
	refresh := s.cookie(refreshCookie, tokens.RefreshToken)
	refresh.Expires = sessionExpires
	http.SetCookie(w, refresh)
}

func (s *Sessions) clearCookies(w http.ResponseWriter) {
	for _, name := range []string{accessCookie, refreshCookie} {
		cleared := s.cookie(name, "")
		cleared.MaxAge = -1
		http.SetCookie(w, cleared)
	}
}

func (s *Sessions) readCookies(r *http.Request) (access, refresh string) {
	if cookie, err := r.Cookie(s.cookieName(accessCookie)); err == nil {
		access = cookie.Value
	}
	if cookie, err := r.Cookie(s.cookieName(refreshCookie)); err == nil {
		refresh = cookie.Value
	}
	return access, refresh
}

func (s *Sessions) binding(req *request) []byte {
	if len(req.flowCookie) == 0 {
		value := flow.NewCookieValue()
		http.SetCookie(req.writer, flow.Cookie(s.secure(), value))
		req.flowCookie = flow.CookieHash(value)
	}
	return req.flowCookie
}

func (s *Sessions) systemCaller(ctx context.Context, req *request) (identity.Caller, error) {
	project, err := s.System(ctx)
	if err != nil {
		return identity.Caller{}, err
	}
	return identity.Caller{Project: project, Origin: securitylog.Origin{IP: req.ip, UserAgent: req.userAgent, Source: securitylog.SourceDashboard}}, nil
}

func (s *Sessions) Middleware(next http.Handler) http.Handler {
	publicOrigin := ""
	if u, err := url.Parse(s.PublicURL); err == nil {
		publicOrigin = u.Scheme + "://" + u.Host
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if origin := r.Header.Get("Origin"); origin != "" && origin != publicOrigin {
			http.Error(w, "cross-origin requests to the dashboard API are refused", http.StatusForbidden)
			return
		}
		req := &request{
			writer:    w,
			ip:        clientip.From(r.Header, r.RemoteAddr, s.ClientIPHeader),
			userAgent: r.UserAgent(),
		}
		ctx := context.WithValue(r.Context(), requestKey{}, req)
		access, refresh := s.readCookies(r)
		req.refresh = refresh
		req.flowCookie = flow.CookieHash(flow.CookieValue(r, s.secure()))
		if access != "" || req.refresh != "" {
			principal, err := s.authenticate(ctx, req, access)
			switch {
			case err == nil:
				req.principal = principal
			case apierr.ReasonOf(err) != emailauthnv1.ErrorReason_ERROR_REASON_UNSPECIFIED:
				s.clearCookies(w)
			default:
				http.Error(w, "internal error", http.StatusInternalServerError)
				return
			}
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Sessions) authenticate(ctx context.Context, req *request, access string) (*Principal, error) {
	caller, err := s.systemCaller(ctx, req)
	if err != nil {
		return nil, err
	}
	var session sqlc.Session
	var user sqlc.EndUser
	err = errors.New("no access token")
	if access != "" {
		session, user, err = s.Identities.AuthenticateSession(ctx, caller, access)
	}
	if err != nil {
		if req.refresh == "" {
			return nil, apierr.Unauthenticated("sign in to continue")
		}
		var tokens identity.Tokens
		session, tokens, err = s.Identities.RefreshSession(ctx, caller, req.refresh, nil)
		if err != nil {
			return nil, err
		}
		user, err = s.Identities.GetUser(ctx, caller, session.EndUserID)
		if err != nil {
			return nil, err
		}
		s.setCookies(req.writer, tokens, session.ExpiresAt)
	}
	account, err := s.DB.GetAccountByEndUser(ctx, user.ID)
	if postgres.IsNotFound(err) {
		return nil, apierr.Unauthenticated("sign in to continue")
	}
	if err != nil {
		return nil, err
	}
	return &Principal{Account: account.Account, Email: account.Email, SessionID: session.ID, IP: req.ip, UserAgent: req.userAgent}, nil
}

func RequireAccount() connect.ServerInterceptor {
	return func(next connect.ServerFunc) connect.ServerFunc {
		return func(ctx context.Context, spec connect.Spec, stream connect.ServerStream) error {
			if requestFrom(ctx).principal == nil && !slices.Contains(publicProcedures, spec.Procedure) {
				return apierr.Unauthenticated("sign in to continue")
			}
			return next(ctx, spec, stream)
		}
	}
}
