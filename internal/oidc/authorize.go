package oidc

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/identity/flow"
	"github.com/MicahParks/emailauthn/internal/secret"
	"github.com/MicahParks/emailauthn/internal/securitylog"
	"github.com/MicahParks/emailauthn/internal/signing"
)

const (
	promptNone          = "none"
	promptLogin         = "login"
	promptConsent       = "consent"
	promptSelectAccount = "select_account"

	acrAAL1 = "aal1"
	acrAAL2 = "aal2"
)

type authorization struct {
	project     sqlc.Project
	client      sqlc.OidcClient
	issuer      string
	redirectURI string
	mode        string
	state       string
	nonce       string
	challenge   string
	scopes      []string
	prompts     []string
	maxAge      *int32
	acrValues   string
	minAAL      int16
	loginHint   string
	idTokenHint string
	uiLocales   string
}

func (a *authorization) fail(code, description string, reason emailauthnv1.ErrorReason) authorizationResponse {
	return failure(a.redirectURI, a.mode, code, description, reason, a.state, a.issuer)
}

func (p *Provider) authorize(w http.ResponseWriter, r *http.Request) {
	project, ok := p.project(w, r)
	if !ok {
		return
	}
	values, ok := formValues(w, r)
	uiLocales := single(values, "ui_locales")
	if !ok {
		p.errorPage(w, r, &project, uiLocales, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT, textSignInUnreadable, "")
		return
	}
	for _, name := range []string{"client_id", "redirect_uri", "response_mode"} {
		if len(values[name]) > 1 {
			p.errorPage(w, r, &project, uiLocales, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT, textSignInRepeated, name)
			return
		}
	}
	client, ok := p.client(r.Context(), project, single(values, "client_id"))
	if !ok {
		p.errorPage(w, r, &project, uiLocales, emailauthnv1.ErrorReason_ERROR_REASON_OIDC_CLIENT_UNKNOWN, textClientUnknown, "")
		return
	}
	caller := identity.Caller{Project: project, Origin: p.origin(r)}
	a := &authorization{project: project, client: client, issuer: p.Identities.Issuer(project.ID), redirectURI: single(values, "redirect_uri"), uiLocales: uiLocales}
	if !slices.Contains(client.RedirectUris, a.redirectURI) {
		p.record(r.Context(), caller, clientEvent(emailauthnv1.EventType_EVENT_TYPE_OIDC_AUTHORIZE_FAILED, client, emailauthnv1.ErrorReason_ERROR_REASON_OIDC_REDIRECT_URI_MISMATCH, nil))
		p.errorPage(w, r, &project, uiLocales, emailauthnv1.ErrorReason_ERROR_REASON_OIDC_REDIRECT_URI_MISMATCH, textRedirectMismatch, "")
		return
	}
	a.mode = modeQuery
	a.state = single(values, "state")
	mode := single(values, "response_mode")
	if object := unverifiedRequestObject(single(values, "request")); object != nil {
		if mode == "" {
			mode, _ = object["response_mode"].(string)
		}
		if a.state == "" {
			a.state, _ = object["state"].(string)
		}
	}
	modeErr := false
	switch mode {
	case "", modeQuery:
	case modeFormPost:
		a.mode = modeFormPost
	default:
		modeErr = true
	}
	response, failed := p.parse(a, values, modeErr)
	if failed {
		p.record(r.Context(), caller, clientEvent(emailauthnv1.EventType_EVENT_TYPE_OIDC_AUTHORIZE_FAILED, client, reasonOf(response), nil))
		p.respond(w, r, response, uiLocales)
		return
	}
	response, err := p.decide(w, r, caller, a)
	if err != nil {
		p.Logger.ErrorContext(r.Context(), "OpenID Connect authorization failed",
			"error", err,
		)
		response = a.fail("server_error", "the sign-in could not be started", emailauthnv1.ErrorReason_ERROR_REASON_UNSPECIFIED)
	}
	if response.redirectURI == "" {
		return
	}
	p.respond(w, r, response, uiLocales)
}

func unverifiedRequestObject(raw string) map[string]any {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 || len(raw) > maxParamLength {
		return nil
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil
	}
	var claims map[string]any
	if json.Unmarshal(payload, &claims) != nil {
		return nil
	}
	return claims
}

func accessDenied(client sqlc.OidcClient, user sqlc.EndUser) securitylog.Event {
	e := clientEvent(emailauthnv1.EventType_EVENT_TYPE_OIDC_ACCESS_DENIED, client, emailauthnv1.ErrorReason_ERROR_REASON_OIDC_ACCESS_DENIED, nil)
	e.User = &user
	return e
}

func reasonOf(a authorizationResponse) emailauthnv1.ErrorReason {
	for _, f := range a.fields {
		if f.Name == "error_reason" {
			return emailauthnv1.ErrorReason(emailauthnv1.ErrorReason_value["ERROR_REASON_"+f.Value])
		}
	}
	return emailauthnv1.ErrorReason_ERROR_REASON_UNSPECIFIED
}

func (p *Provider) parse(a *authorization, values map[string][]string, modeErr bool) (authorizationResponse, bool) {
	invalid := func(description string, reason emailauthnv1.ErrorReason) (authorizationResponse, bool) {
		return a.fail("invalid_request", description, reason), true
	}
	if modeErr {
		return invalid("response_mode must be query or form_post", emailauthnv1.ErrorReason_ERROR_REASON_OIDC_RESPONSE_MODE_UNSUPPORTED)
	}
	for name, v := range values {
		if len(v) > 1 || len(v[0]) > maxParamLength {
			return invalid(name+" is repeated or longer than "+strconv.Itoa(maxParamLength)+" characters", emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
		}
	}
	a.scopes = strings.Fields(single(values, "scope"))
	a.challenge = single(values, "code_challenge")
	a.prompts = strings.Fields(single(values, "prompt"))
	responseType := single(values, "response_type")
	switch {
	case responseType == "":
		return invalid("response_type is required", emailauthnv1.ErrorReason_ERROR_REASON_OIDC_RESPONSE_TYPE_UNSUPPORTED)
	case responseType != "code":
		return a.fail("unsupported_response_type", "only response_type=code is supported", emailauthnv1.ErrorReason_ERROR_REASON_OIDC_RESPONSE_TYPE_UNSUPPORTED), true
	case !slices.Contains(a.scopes, scopeOpenID):
		return a.fail("invalid_scope", "scope must include openid", emailauthnv1.ErrorReason_ERROR_REASON_OIDC_SCOPE_INVALID), true
	case single(values, "request") != "":
		return a.fail("request_not_supported", "request objects are not supported", emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT), true
	case single(values, "request_uri") != "":
		return a.fail("request_uri_not_supported", "request_uri is not supported", emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT), true
	case a.challenge != "" && single(values, "code_challenge_method") != "S256":
		return invalid("code_challenge_method must be S256", emailauthnv1.ErrorReason_ERROR_REASON_OIDC_PKCE_REQUIRED)
	case a.challenge == "" && a.client.Kind == KindPublic:
		return invalid("a public client must send a PKCE code_challenge", emailauthnv1.ErrorReason_ERROR_REASON_OIDC_PKCE_REQUIRED)
	case slices.Contains(a.prompts, promptNone) && len(a.prompts) > 1:
		return invalid("prompt=none cannot be combined with another prompt", emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
	}
	for _, prompt := range a.prompts {
		if !slices.Contains([]string{promptNone, promptLogin, promptConsent, promptSelectAccount}, prompt) {
			return invalid("prompt "+prompt+" is not supported", emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
		}
	}
	if raw := single(values, "max_age"); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 32)
		if err != nil || n < 0 {
			return invalid("max_age must be a number of seconds", emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
		}
		a.maxAge = new(int32(n))
	}
	a.acrValues = single(values, "acr_values")
	a.minAAL = 1
	if acr := strings.Fields(a.acrValues); slices.Contains(acr, acrAAL2) && !slices.Contains(acr, acrAAL1) {
		a.minAAL = 2
	}
	granted := make([]string, 0, len(a.scopes))
	for _, scope := range a.scopes {
		if slices.Contains(supportedScopes, scope) && !slices.Contains(granted, scope) {
			granted = append(granted, scope)
		}
	}
	a.scopes = granted
	a.nonce = single(values, "nonce")
	a.loginHint = single(values, "login_hint")
	a.idTokenHint = single(values, "id_token_hint")
	return authorizationResponse{}, false
}

func (p *Provider) satisfies(ctx context.Context, a *authorization, live *liveSession) bool {
	if live == nil || a.client.AlwaysReauthenticate || slices.Contains(a.prompts, promptLogin) || slices.Contains(a.prompts, promptSelectAccount) {
		return false
	}
	if p.stale(a.maxAge, live) {
		return false
	}
	if live.row.Aal < a.minAAL {
		return false
	}
	if a.loginHint != "" && !strings.EqualFold(a.loginHint, live.user.Email) {
		return false
	}
	if a.idTokenHint != "" {
		keys, err := p.Identities.VerificationKeys(ctx, a.project.ID)
		if err != nil {
			p.Logger.ErrorContext(ctx, "load the keys to check an id_token_hint failed",
				"error", err,
			)
			return false
		}
		claims, err := signing.VerifyIgnoringExpiry(a.idTokenHint, a.issuer, signing.TypeIDToken, keys)
		if err != nil || claims["sub"] != live.user.ID.String() {
			return false
		}
	}
	return true
}

func (p *Provider) stale(maxAge *int32, live *liveSession) bool {
	return maxAge != nil && (*maxAge == 0 || p.Identities.Now().Sub(live.row.AuthTime) > time.Duration(*maxAge)*time.Second)
}

func (a *authorization) native() bool {
	if a.client.Kind != KindPublic {
		return false
	}
	u, err := url.Parse(a.redirectURI)
	return err != nil || u.Scheme != "https"
}

func (a *authorization) denied() authorizationResponse {
	return a.fail("access_denied", "this user may not sign in to this application", emailauthnv1.ErrorReason_ERROR_REASON_OIDC_ACCESS_DENIED)
}

func (p *Provider) admits(ctx context.Context, caller identity.Caller, a *authorization, live *liveSession) (bool, error) {
	admitted, err := p.DB.OidcClientAdmitsUser(ctx, sqlc.OidcClientAdmitsUserParams{OidcClientID: a.client.ID, UserID: live.user.ID})
	if err != nil {
		return false, fmt.Errorf("check allowed groups: %w", err)
	}
	if !admitted {
		caller.User = &live.user
		p.record(ctx, caller, accessDenied(a.client, live.user))
	}
	return admitted, nil
}

func (p *Provider) decide(w http.ResponseWriter, r *http.Request, caller identity.Caller, a *authorization) (authorizationResponse, error) {
	ctx := r.Context()
	live, err := p.browserSession(ctx, r, a.project)
	if err != nil {
		return authorizationResponse{}, err
	}
	satisfied := p.satisfies(ctx, a, live)
	if satisfied && !a.native() {
		return p.silent(ctx, r, caller, a, live)
	}
	if slices.Contains(a.prompts, promptNone) {
		p.record(ctx, caller, clientEvent(emailauthnv1.EventType_EVENT_TYPE_OIDC_AUTHORIZE_FAILED, a.client, emailauthnv1.ErrorReason_ERROR_REASON_OIDC_LOGIN_REQUIRED, nil))
		if satisfied {
			return a.fail("interaction_required", "the user must confirm the sign-in", emailauthnv1.ErrorReason_ERROR_REASON_OIDC_LOGIN_REQUIRED), nil
		}
		return a.fail("login_required", "the user must sign in", emailauthnv1.ErrorReason_ERROR_REASON_OIDC_LOGIN_REQUIRED), nil
	}
	params := sqlc.CreateOidcLoginParams{LoginHint: a.loginHint}
	switch {
	case satisfied:
		admitted, err := p.admits(ctx, caller, a, live)
		if err != nil {
			return authorizationResponse{}, err
		}
		if !admitted {
			return a.denied(), nil
		}
		params.BrowserSessionID = &live.row.ID
	case live != nil && params.LoginHint == "" && !slices.Contains(a.prompts, promptSelectAccount):
		params.LoginHint = live.user.Email
	}
	cookie := flow.EnsureCookie(w, r, p.Secure())
	cookieHash := flow.CookieHash(cookie)
	started, err := p.Engine.Create(ctx, p.caller(a.project, caller.Origin), flow.SurfaceHosted, flow.Binding{CookieHash: cookieHash}, flow.CreateParams{
		Intent:          flow.IntentSignIn,
		MinAAL:          int32(a.minAAL),
		Locale:          p.locale(r, a.uiLocales),
		LinkURL:         p.PublicURL + hostedVerify,
		OfferEnrollment: true,
	})
	if err != nil {
		return authorizationResponse{}, fmt.Errorf("start hosted sign-in flow: %w", err)
	}
	id := uuid.NewV7()
	params.FlowID = &started.Flow.ID
	if _, err := p.DB.CreateOidcLogin(ctx, a.login(id, cookieHash, p.Identities.Now(), params)); err != nil {
		return authorizationResponse{}, fmt.Errorf("create login: %w", err)
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, p.PublicURL+hostedLogin+"?"+url.Values{"login": {id.String()}}.Encode(), http.StatusFound)
	return authorizationResponse{}, nil
}

func (p *Provider) locale(r *http.Request, uiLocales string) string {
	tags := append(strings.Fields(uiLocales), acceptedLanguages(r.Header.Get("Accept-Language"))...)
	fallback := p.Identities.ResolveLocale("")
	fallbackLanguage, _, _ := strings.Cut(fallback, "-")
	for _, tag := range tags {
		resolved := p.Identities.ResolveLocale(tag)
		tagLanguage, _, _ := strings.Cut(strings.ReplaceAll(tag, "_", "-"), "-")
		if resolved != fallback || strings.EqualFold(tagLanguage, fallbackLanguage) {
			return resolved
		}
	}
	return fallback
}

func acceptedLanguages(header string) []string {
	type weighted struct {
		tag     string
		quality float64
	}
	var all []weighted
	for _, part := range strings.Split(header, ",") {
		tag, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		quality := 1.0
		if q, ok := strings.CutPrefix(strings.TrimSpace(params), "q="); ok {
			parsed, err := strconv.ParseFloat(q, 64)
			if err != nil {
				continue
			}
			quality = parsed
		}
		if tag = strings.TrimSpace(tag); tag != "" && tag != "*" && quality > 0 {
			all = append(all, weighted{tag: tag, quality: quality})
		}
	}
	slices.SortStableFunc(all, func(a, b weighted) int { return cmp.Compare(b.quality, a.quality) })
	tags := make([]string, len(all))
	for i, w := range all {
		tags[i] = w.tag
	}
	return tags
}

func (a *authorization) login(id uuid.UUID, cookieHash []byte, now time.Time, params sqlc.CreateOidcLoginParams) sqlc.CreateOidcLoginParams {
	params.ID = id
	params.ProjectID = a.project.ID
	params.OidcClientID = a.client.ID
	params.RedirectUri = a.redirectURI
	params.Scope = strings.Join(a.scopes, " ")
	params.State = a.state
	params.Nonce = a.nonce
	params.CodeChallenge = a.challenge
	params.ResponseMode = a.mode
	params.Prompt = strings.Join(a.prompts, " ")
	params.MaxAge = a.maxAge
	params.AcrValues = a.acrValues
	params.UiLocales = a.uiLocales
	params.BrowserHash = cookieHash
	params.CreatedAt = now
	params.ExpiresAt = now.Add(loginLifetime)
	return params
}

func (p *Provider) silent(ctx context.Context, r *http.Request, caller identity.Caller, a *authorization, live *liveSession) (authorizationResponse, error) {
	admitted, err := p.admits(ctx, caller, a, live)
	if err != nil {
		return authorizationResponse{}, err
	}
	if !admitted {
		return a.denied(), nil
	}
	now := p.Identities.Now()
	code := codePrefix + secret.Token(tokenBytes)
	if _, err := p.DB.CreateOidcLogin(ctx, a.login(uuid.NewV7(), p.sessionHash(r, a.project.ID), now, sqlc.CreateOidcLoginParams{
		LoginHint:        live.user.Email,
		BrowserSessionID: &live.row.ID,
		EndUserID:        &live.user.ID,
		CodeHash:         secret.Hash(code),
		CodeExpiresAt:    new(now.Add(codeLifetime)),
		CompletedAt:      &now,
	})); err != nil {
		return authorizationResponse{}, fmt.Errorf("create login: %w", err)
	}
	if err := p.DB.TouchBrowserSession(ctx, sqlc.TouchBrowserSessionParams{ID: live.row.ID, LastSeenAt: now}); err != nil {
		return authorizationResponse{}, fmt.Errorf("touch browser session: %w", err)
	}
	return success(a.redirectURI, a.mode, code, a.state, a.issuer), nil
}
