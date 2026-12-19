package product

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"connectrpc.com/connect/v2"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/v1/emailauthnv1connect"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/apikey"
	"github.com/MicahParks/emailauthn/internal/clientip"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/secret"
	"github.com/MicahParks/emailauthn/internal/securitylog"
)

var publishableProcedures = []string{
	emailauthnv1connect.FlowServiceCreateFlowProcedure,
	emailauthnv1connect.FlowServiceGetFlowProcedure,
	emailauthnv1connect.FlowServiceAdvanceFlowProcedure,
	emailauthnv1connect.FlowServiceVerifyEmailLinkProcedure,
	emailauthnv1connect.SessionServiceRefreshSessionProcedure,
	emailauthnv1connect.SessionServiceRevokeSessionProcedure,
	emailauthnv1connect.ProjectConfigServiceGetProjectConfigProcedure,
}

var userProcedures = []string{
	emailauthnv1connect.FlowServiceCreateFlowProcedure,
	emailauthnv1connect.FlowServiceGetFlowProcedure,
	emailauthnv1connect.FlowServiceAdvanceFlowProcedure,
	emailauthnv1connect.FlowServiceVerifyEmailLinkProcedure,
	emailauthnv1connect.UserServiceGetUserProcedure,
	emailauthnv1connect.UserServiceUpdateUserProcedure,
	emailauthnv1connect.UserEmailServiceListUserEmailsProcedure,
	emailauthnv1connect.UserEmailServiceDeleteUserEmailProcedure,
	emailauthnv1connect.UserEmailServiceSetPrimaryUserEmailProcedure,
	emailauthnv1connect.SessionServiceGetSessionProcedure,
	emailauthnv1connect.SessionServiceListSessionsProcedure,
	emailauthnv1connect.SessionServiceRevokeSessionProcedure,
	emailauthnv1connect.SessionServiceRevokeUserSessionsProcedure,
	emailauthnv1connect.ProjectConfigServiceGetProjectConfigProcedure,
}

var userServices = []string{
	"/" + emailauthnv1connect.PasswordServiceName + "/",
	"/" + emailauthnv1connect.TotpServiceName + "/",
	"/" + emailauthnv1connect.PasskeyServiceName + "/",
	"/" + emailauthnv1connect.SocialIdentityServiceName + "/",
}

func userMay(procedure string) bool {
	return slices.Contains(userProcedures, procedure) || slices.ContainsFunc(userServices, func(prefix string) bool {
		return strings.HasPrefix(procedure, prefix)
	})
}

type callerKey struct{}

func callerFrom(ctx context.Context) identity.Caller {
	return ctx.Value(callerKey{}).(identity.Caller)
}

type Authenticator struct {
	DB             *postgres.DB
	Identities     *identity.Service
	ClientIPHeader string
}

func (a *Authenticator) Interceptor() connect.ServerInterceptor {
	return func(next connect.ServerFunc) connect.ServerFunc {
		return func(ctx context.Context, spec connect.Spec, stream connect.ServerStream) error {
			caller, err := a.authenticate(ctx, spec.Procedure)
			if err != nil {
				return err
			}
			return next(context.WithValue(ctx, callerKey{}, caller), spec, stream)
		}
	}
}

func originAllowed(header *connect.Header, allowed []string) error {
	if origin := header.Get("Origin"); origin != "" && !slices.Contains(allowed, origin) {
		return apierr.New(connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_ORIGIN_NOT_ALLOWED,
			"%s is not an allowed origin for this project; add it in the dashboard", origin)
	}
	return nil
}

func (a *Authenticator) authenticate(ctx context.Context, procedure string) (identity.Caller, error) {
	info, ok := connect.CallInfoForServerContext(ctx)
	if !ok {
		return identity.Caller{}, errors.New("no call info on the context")
	}
	header := info.RequestHeader()
	origin := securitylog.Origin{
		IP:        clientip.From(header, info.PeerAddr, a.ClientIPHeader),
		UserAgent: header.Get("User-Agent"),
		Source:    securitylog.SourceAPI,
	}
	invalid := apierr.New(connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_API_KEY_INVALID,
		"send an API key as `Authorization: Bearer ea_sk_…` or `ea_pk_…`, or a user's access token; this one is missing, revoked, or expired")
	key, found := strings.CutPrefix(header.Get("Authorization"), "Bearer ")
	key = strings.TrimSpace(key)
	if !found {
		return identity.Caller{}, invalid
	}
	if !apikey.LooksLikeKey(key) {
		return a.authenticateUser(ctx, procedure, header, origin, key)
	}
	row, err := a.DB.AuthenticateApiKey(ctx, secret.Hash(key))
	if postgres.IsNotFound(err) {
		return identity.Caller{}, invalid
	}
	if err != nil {
		return identity.Caller{}, fmt.Errorf("look up API key: %w", err)
	}
	trusted := row.Kind == apikey.Secret
	if trusted {
		origin.IP, origin.UserAgent = nil, ""
	} else {
		if !slices.Contains(publishableProcedures, procedure) {
			return identity.Caller{}, apierr.New(connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_SECRET_KEY_REQUIRED,
				"%s needs a secret key; call it from your backend", strings.TrimPrefix(procedure, "/"))
		}
		if err := originAllowed(header, row.Project.AllowedOrigins); err != nil {
			return identity.Caller{}, err
		}
	}
	if row.LastUsedAt == nil || time.Since(*row.LastUsedAt) > time.Hour {
		if err := a.DB.TouchApiKey(ctx, row.ApiKeyID); err != nil {
			return identity.Caller{}, fmt.Errorf("record API key use: %w", err)
		}
	}
	origin.APIKeyID = &row.ApiKeyID
	origin.Actor = securitylog.Actor{Kind: securitylog.ActorAPIKey, ID: &row.ApiKeyID, Label: row.ApiKeyDisplayName + " (" + row.ApiKeyPrefix + "…)"}
	return identity.Caller{Project: row.Project, Trusted: trusted, Origin: origin}, nil
}

const maxAccessTokenBytes = 64 << 10

type audience []string

func (a *audience) UnmarshalJSON(b []byte) error {
	var one string
	if err := json.Unmarshal(b, &one); err == nil {
		if one != "" {
			*a = audience{one}
		}
		return nil
	}
	var many []string
	if err := json.Unmarshal(b, &many); err != nil {
		return err
	}
	*a = many
	return nil
}

func tokenAudience(token string) (string, bool) {
	if len(token) > maxAccessTokenBytes {
		return "", false
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return "", false
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", false
	}
	var claims struct {
		Aud audience `json:"aud"`
	}
	if err := json.Unmarshal(raw, &claims); err != nil || len(claims.Aud) == 0 {
		return "", false
	}
	return claims.Aud[0], true
}

func (a *Authenticator) tokenProject(ctx context.Context, aud string) (sqlc.Project, bool, error) {
	projectID, err := resource.ParseID(aud)
	if err != nil {
		return sqlc.Project{}, false, nil
	}
	project, err := a.DB.GetProject(ctx, projectID)
	if postgres.IsNotFound(err) {
		return sqlc.Project{}, false, nil
	}
	if err != nil {
		return sqlc.Project{}, false, fmt.Errorf("load project: %w", err)
	}
	return project, true, nil
}

func (a *Authenticator) authenticateUser(ctx context.Context, procedure string, header *connect.Header, origin securitylog.Origin, token string) (identity.Caller, error) {
	invalid := apierr.New(connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_ACCESS_TOKEN_INVALID, "this access token is not valid")
	aud, ok := tokenAudience(token)
	if !ok {
		return identity.Caller{}, invalid
	}
	project, found, err := a.tokenProject(ctx, aud)
	if err != nil {
		return identity.Caller{}, err
	}
	if !found {
		return identity.Caller{}, invalid
	}
	if !userMay(procedure) {
		return identity.Caller{}, apierr.New(connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_SECRET_KEY_REQUIRED,
			"%s needs a secret key; call it from your backend", strings.TrimPrefix(procedure, "/"))
	}
	if err := originAllowed(header, project.AllowedOrigins); err != nil {
		return identity.Caller{}, err
	}
	caller := identity.Caller{Project: project, Origin: origin}
	session, user, err := a.Identities.AuthenticateSession(ctx, caller, token)
	if err != nil {
		return identity.Caller{}, err
	}
	if session.OidcClientID != nil {
		return identity.Caller{}, apierr.New(connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_ACCESS_TOKEN_INVALID,
			"this access token was issued to an OpenID Connect client; it does not act as the user on the product API")
	}
	caller.User, caller.Session = &user, &session
	return caller, nil
}

type endUserContext interface {
	GetEndUserIpAddress() string
	GetEndUserAgent() string
}

func endUserCaller(ctx context.Context, req endUserContext) (identity.Caller, error) {
	caller := callerFrom(ctx)
	if !caller.Trusted {
		return caller, nil
	}
	if req.GetEndUserIpAddress() == "" && req.GetEndUserAgent() == "" {
		return caller, nil
	}
	caller.Origin.IP, caller.Origin.UserAgent = nil, securitylog.UserAgent(req.GetEndUserAgent())
	if raw := req.GetEndUserIpAddress(); raw != "" {
		addr, ok := clientip.Parse(raw)
		if !ok {
			return identity.Caller{}, apierr.InvalidArgument("end_user_ip_address is not an IP address, or an IP address and port")
		}
		caller.Origin.IP = &addr
	}
	return caller, nil
}

func requestCaller(c identity.Caller) string {
	return resource.Format(resource.Project, c.Project.ID)
}

func named(c identity.Caller, pattern, field, name string) ([]resource.ID, error) {
	ids, err := resource.Parse(pattern, name)
	if err != nil {
		return nil, apierr.InvalidArgument("%s: %v", field, err)
	}
	if ids[0].UUID != c.Project.ID {
		return nil, apierr.NotFound("%s does not exist", name)
	}
	return ids[1:], nil
}
