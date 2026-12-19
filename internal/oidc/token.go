package oidc

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"

	"connectrpc.com/connect/v2"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/secret"
	"github.com/MicahParks/emailauthn/internal/signing"
)

const realm = `Basic realm="OpenID Connect"`

var reservedClaims = []string{
	"iss", "sub", "aud", "exp", "iat", "nbf", "jti", "auth_time", "nonce", "acr", "amr", "azp", "sid",
	"at_hash", "c_hash", "email", "email_verified", "name", "updated_at", "groups", "typ",
}

type tokenError struct {
	status      int
	code        string
	description string
	reason      emailauthnv1.ErrorReason
}

func (e *tokenError) Error() string {
	return e.code + ": " + e.description
}

func invalidGrant(description string, reason emailauthnv1.ErrorReason) *tokenError {
	return &tokenError{status: http.StatusBadRequest, code: "invalid_grant", description: description, reason: reason}
}

func invalidRequest(description string) *tokenError {
	return &tokenError{status: http.StatusBadRequest, code: "invalid_request", description: description, reason: emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT}
}

func (p *Provider) writeTokenError(w http.ResponseWriter, r *http.Request, err error) {
	var failure *tokenError
	if !errors.As(err, &failure) {
		p.Logger.ErrorContext(r.Context(), "OpenID Connect token request failed",
			"error", err,
		)
		failure = &tokenError{status: http.StatusInternalServerError, code: "server_error", description: "internal error"}
	}
	if failure.status == http.StatusUnauthorized {
		w.Header().Set("WWW-Authenticate", realm)
	}
	body := map[string]string{"error": failure.code, "error_description": failure.description}
	if text := reasonText(failure.reason); text != "" {
		body["error_reason"] = text
	}
	writeJSON(w, failure.status, body)
}

type authenticated struct {
	client sqlc.OidcClient
	known  bool
}

func (p *Provider) authenticateClient(r *http.Request, project sqlc.Project) (authenticated, error) {
	invalid := &tokenError{status: http.StatusUnauthorized, code: "invalid_client", description: "client authentication failed", reason: emailauthnv1.ErrorReason_ERROR_REASON_OIDC_CLIENT_AUTH_FAILED}
	id, clientSecret := r.PostFormValue("client_id"), r.PostFormValue("client_secret")
	basicID, basicSecret, basic := r.BasicAuth()
	if basic {
		var errID, errSecret error
		basicID, errID = url.QueryUnescape(basicID)
		basicSecret, errSecret = url.QueryUnescape(basicSecret)
		if errID != nil || errSecret != nil || (id != "" && id != basicID) || clientSecret != "" {
			return authenticated{}, invalid
		}
		id, clientSecret = basicID, basicSecret
	}
	client, ok := p.client(r.Context(), project, id)
	if !ok {
		return authenticated{}, invalid
	}
	if client.Kind != KindConfidential {
		if clientSecret != "" {
			return authenticated{client: client, known: true}, invalid
		}
		return authenticated{client: client, known: true}, nil
	}
	if clientSecret == "" {
		return authenticated{client: client, known: true}, invalid
	}
	stored, err := p.DB.GetOidcClientSecretByHash(r.Context(), sqlc.GetOidcClientSecretByHashParams{OidcClientID: client.ID, SecretHash: secret.Hash(clientSecret)})
	if postgres.IsNotFound(err) {
		return authenticated{client: client, known: true}, invalid
	}
	if err != nil {
		return authenticated{}, fmt.Errorf("look up client secret: %w", err)
	}
	now := p.Identities.Now()
	if stored.LastUsedAt == nil || now.Sub(*stored.LastUsedAt) > time.Hour {
		if err := p.DB.TouchOidcClientSecret(r.Context(), sqlc.TouchOidcClientSecretParams{ID: stored.ID, UsedAt: &now}); err != nil {
			return authenticated{}, fmt.Errorf("record client secret use: %w", err)
		}
	}
	return authenticated{client: client, known: true}, nil
}

func parseForm(w http.ResponseWriter, r *http.Request) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	if err := r.ParseForm(); err != nil {
		return invalidRequest("the body must be a URL-encoded form")
	}
	for name, values := range r.PostForm {
		if len(values) > 1 {
			return invalidRequest(name + " is repeated")
		}
	}
	return nil
}

func (p *Provider) token(w http.ResponseWriter, r *http.Request) {
	project, ok := p.project(w, r)
	if !ok {
		return
	}
	if err := parseForm(w, r); err != nil {
		p.writeTokenError(w, r, err)
		return
	}
	caller := identity.Caller{Project: project, Trusted: true, Origin: p.origin(r)}
	auth, err := p.authenticateClient(r, project)
	if err == nil {
		var response map[string]any
		response, err = p.exchange(r, caller, auth.client)
		if err == nil {
			writeJSON(w, http.StatusOK, response)
			return
		}
	}
	p.failToken(w, r, caller, auth, err)
}

func (p *Provider) failToken(w http.ResponseWriter, r *http.Request, caller identity.Caller, auth authenticated, err error) {
	var failure *tokenError
	if auth.known && errors.As(err, &failure) {
		detail := map[string]any{"error": failure.code, "endpoint": path.Base(r.URL.Path)}
		if grant := r.PostFormValue("grant_type"); grant != "" && len(grant) < 64 {
			detail["grant_type"] = grant
		}
		p.record(r.Context(), caller, clientEvent(emailauthnv1.EventType_EVENT_TYPE_OIDC_TOKEN_FAILED, auth.client, failure.reason, detail))
	}
	p.writeTokenError(w, r, err)
}

func (p *Provider) exchange(r *http.Request, caller identity.Caller, client sqlc.OidcClient) (map[string]any, error) {
	switch r.PostFormValue("grant_type") {
	case "authorization_code":
		return p.exchangeCode(r, caller, client)
	case "refresh_token":
		return p.exchangeRefresh(r, caller, client)
	case "":
		return nil, invalidRequest("grant_type is required")
	}
	return nil, &tokenError{status: http.StatusBadRequest, code: "unsupported_grant_type", description: "grant_type must be authorization_code or refresh_token", reason: emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT}
}

func (p *Provider) exchangeCode(r *http.Request, caller identity.Caller, client sqlc.OidcClient) (map[string]any, error) {
	ctx := r.Context()
	project := caller.Project
	code := r.PostFormValue("code")
	if code == "" {
		return nil, invalidRequest("code is required")
	}
	login, err := p.DB.ConsumeOidcCode(ctx, sqlc.ConsumeOidcCodeParams{CodeHash: secret.Hash(code), Now: new(p.Identities.Now())})
	if postgres.IsNotFound(err) {
		if err := p.revokeReplayed(ctx, caller, client, code); err != nil {
			return nil, err
		}
		return nil, invalidGrant("the authorization code is invalid, expired, or already used", emailauthnv1.ErrorReason_ERROR_REASON_OIDC_CODE_INVALID)
	}
	if err != nil {
		return nil, fmt.Errorf("consume authorization code: %w", err)
	}
	if login.ProjectID != project.ID || login.OidcClientID != client.ID {
		return nil, invalidGrant("the authorization code was issued to another client", emailauthnv1.ErrorReason_ERROR_REASON_OIDC_GRANT_CLIENT_MISMATCH)
	}
	if login.RedirectUri != r.PostFormValue("redirect_uri") {
		return nil, invalidGrant("redirect_uri does not match the authorization request", emailauthnv1.ErrorReason_ERROR_REASON_OIDC_REDIRECT_URI_MISMATCH)
	}
	verifier := r.PostFormValue("code_verifier")
	switch {
	case login.CodeChallenge != "":
		sum := sha256.Sum256([]byte(verifier))
		if subtle.ConstantTimeCompare([]byte(base64.RawURLEncoding.EncodeToString(sum[:])), []byte(login.CodeChallenge)) != 1 {
			return nil, invalidGrant("code_verifier does not match the code_challenge", emailauthnv1.ErrorReason_ERROR_REASON_OIDC_PKCE_VERIFIER_MISMATCH)
		}
	case verifier != "":
		return nil, invalidGrant("code_verifier was sent but the authorization request had no code_challenge", emailauthnv1.ErrorReason_ERROR_REASON_OIDC_PKCE_VERIFIER_MISMATCH)
	}
	if login.EndUserID == nil || login.BrowserSessionID == nil {
		return nil, invalidGrant("the authorization code is invalid, expired, or already used", emailauthnv1.ErrorReason_ERROR_REASON_OIDC_CODE_INVALID)
	}
	scopes := strings.Fields(login.Scope)
	var user sqlc.EndUser
	var session sqlc.Session
	var seed []byte
	// Under the user's lock, so a block or a revocation lands before the session or ends it.
	err = p.DB.Tx(ctx, func(q *sqlc.Queries) error {
		var err error
		user, err = identity.LockUser(ctx, q, caller, *login.EndUserID)
		if connect.CodeOf(err) == connect.CodeNotFound {
			return invalidGrant("the user no longer exists", emailauthnv1.ErrorReason_ERROR_REASON_OIDC_CODE_INVALID)
		}
		if err != nil {
			return err
		}
		if user.BlockedAt != nil {
			return invalidGrant("the user is blocked", emailauthnv1.ErrorReason_ERROR_REASON_USER_BLOCKED)
		}
		browser, err := q.GetBrowserSession(ctx, sqlc.GetBrowserSessionParams{ProjectID: project.ID, ID: *login.BrowserSessionID})
		if postgres.IsNotFound(err) || (err == nil && (browser.RevokedAt != nil || !p.Identities.Now().Before(browser.ExpiresAt))) {
			return invalidGrant("the user's sign-in ended before the code was exchanged", emailauthnv1.ErrorReason_ERROR_REASON_OIDC_CODE_INVALID)
		}
		if err != nil {
			return fmt.Errorf("load browser session: %w", err)
		}
		session, seed, err = p.Identities.InsertSession(ctx, q, caller, user, &identity.SessionClient{ID: client.ID, Scope: scopes, BrowserSessionID: &browser.ID},
			identity.Auth{AMR: browser.Amr, AAL: browser.Aal, Time: browser.AuthTime})
		if err != nil {
			return err
		}
		if err := q.SetOidcLoginSession(ctx, sqlc.SetOidcLoginSessionParams{ID: login.ID, SessionID: &session.ID}); err != nil {
			return fmt.Errorf("record the code's session: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	tokens, err := p.Identities.IssueTokens(ctx, project, user, session, seed)
	if err != nil {
		return nil, err
	}
	return p.tokenResponse(ctx, project, client, user, session, tokens, scopes, login.Nonce)
}

func (p *Provider) revokeReplayed(ctx context.Context, caller identity.Caller, client sqlc.OidcClient, code string) error {
	spent, err := p.DB.GetSpentOidcCode(ctx, secret.Hash(code))
	if postgres.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("load spent code: %w", err)
	}
	if spent.ProjectID != caller.Project.ID || spent.OidcClientID != client.ID || spent.SessionID == nil {
		return nil
	}
	return p.Identities.RevokeCodeSession(ctx, caller, *spent.SessionID)
}

func (p *Provider) exchangeRefresh(r *http.Request, caller identity.Caller, client sqlc.OidcClient) (map[string]any, error) {
	ctx := r.Context()
	token := r.PostFormValue("refresh_token")
	if token == "" {
		return nil, invalidRequest("refresh_token is required")
	}
	session, tokens, err := p.Identities.RefreshSession(ctx, caller, token, &client.ID)
	if err != nil {
		if reason := apierr.ReasonOf(err); reason != emailauthnv1.ErrorReason_ERROR_REASON_UNSPECIFIED {
			return nil, invalidGrant("the refresh token is invalid, expired, or revoked", reason)
		}
		return nil, err
	}
	user, err := p.Identities.GetUser(ctx, caller, session.EndUserID)
	if err != nil {
		return nil, err
	}
	admitted, err := p.DB.OidcClientAdmitsUser(ctx, sqlc.OidcClientAdmitsUserParams{OidcClientID: client.ID, UserID: user.ID})
	if err != nil {
		return nil, fmt.Errorf("check allowed groups: %w", err)
	}
	if !admitted {
		c := caller
		c.User = &user
		p.record(ctx, c, accessDenied(client, user))
		return nil, invalidGrant("this user may no longer sign in to this application", emailauthnv1.ErrorReason_ERROR_REASON_OIDC_ACCESS_DENIED)
	}
	return p.tokenResponse(ctx, caller.Project, client, user, session, tokens, strings.Fields(session.Scope), "")
}

func (p *Provider) idClaims(ctx context.Context, project sqlc.Project, user sqlc.EndUser, scopes []string) (map[string]any, error) {
	claims := map[string]any{}
	custom := map[string]any{}
	if err := json.Unmarshal(user.CustomClaims, &custom); err == nil {
		for name, value := range custom {
			if !slices.Contains(reservedClaims, name) {
				claims[name] = value
			}
		}
	}
	if slices.Contains(scopes, scopeEmail) {
		claims["email"] = user.Email
		claims["email_verified"] = user.EmailVerifiedAt != nil
	}
	if slices.Contains(scopes, scopeProfile) {
		if user.DisplayName != "" {
			claims["name"] = user.DisplayName
		}
		claims["updated_at"] = user.UpdatedAt.Unix()
	}
	if slices.Contains(scopes, scopeGroups) {
		groups, err := p.Identities.GroupsFor(ctx, p.DB.Queries, user.ID)
		if err != nil {
			return nil, fmt.Errorf("load groups: %w", err)
		}
		if len(groups) > 0 {
			ids := make([]string, len(groups))
			for i, id := range groups {
				ids[i] = id.String()
			}
			claims["groups"] = ids
		}
	}
	claims["sub"] = user.ID.String()
	return claims, nil
}

func (p *Provider) tokenResponse(ctx context.Context, project sqlc.Project, client sqlc.OidcClient, user sqlc.EndUser, session sqlc.Session, tokens identity.Tokens, scopes []string, nonce string) (map[string]any, error) {
	now := p.Identities.Now()
	claims, err := p.idClaims(ctx, project, user, scopes)
	if err != nil {
		return nil, err
	}
	amr := session.Amr
	if amr == nil {
		amr = []string{}
	}
	claims["iss"] = p.Identities.Issuer(project.ID)
	claims["aud"] = client.ID.String()
	claims["iat"] = now.Unix()
	claims["exp"] = now.Add(project.AccessTokenLifetime).Unix()
	claims["auth_time"] = session.AuthTime.Unix()
	claims["sid"] = session.ID.String()
	claims["acr"] = identity.ACR(session.Aal)
	claims["amr"] = amr
	if nonce != "" {
		claims["nonce"] = nonce
	}
	idToken, err := p.Identities.Sign(ctx, project.ID, signing.TypeIDToken, claims)
	if err != nil {
		return nil, err
	}
	response := map[string]any{
		"access_token": tokens.AccessToken,
		"token_type":   "Bearer",
		"expires_in":   int(tokens.AccessExpires.Sub(now).Seconds()),
		"id_token":     idToken,
		"scope":        strings.Join(scopes, " "),
	}
	if slices.Contains(scopes, scopeOffline) {
		response["refresh_token"] = tokens.RefreshToken
	}
	return response, nil
}

func (p *Provider) userinfo(w http.ResponseWriter, r *http.Request) {
	project, ok := p.project(w, r)
	if !ok {
		return
	}
	token, found := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !found && r.Method == http.MethodPost && parseForm(w, r) == nil {
		token, found = r.PostFormValue("access_token"), r.PostFormValue("access_token") != ""
	}
	if !found || strings.TrimSpace(token) == "" {
		w.Header().Set("WWW-Authenticate", "Bearer")
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_token", "error_description": "send the access token as a Bearer token"})
		return
	}
	session, user, err := p.Identities.AuthenticateSession(r.Context(), identity.Caller{Project: project, Trusted: true, Origin: p.origin(r)}, strings.TrimSpace(token))
	if err != nil {
		w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_token", "error_description": "the access token is invalid, expired, or revoked"})
		return
	}
	claims, err := p.idClaims(r.Context(), project, user, strings.Fields(session.Scope))
	if err != nil {
		p.writeTokenError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, claims)
}
