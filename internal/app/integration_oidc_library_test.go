//go:build integration

package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
	"google.golang.org/protobuf/proto"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/signing"
)

type libraryMetadata struct {
	EndSession     string   `json:"end_session_endpoint"`
	Revocation     string   `json:"revocation_endpoint"`
	Introspection  string   `json:"introspection_endpoint"`
	Algorithms     []string `json:"id_token_signing_alg_values_supported"`
	CodeChallenge  []string `json:"code_challenge_methods_supported"`
	IssParameter   bool     `json:"authorization_response_iss_parameter_supported"`
	ResponseModes  []string `json:"response_modes_supported"`
	ScopesOffered  []string `json:"scopes_supported"`
	AuthMethods    []string `json:"token_endpoint_auth_methods_supported"`
	ClaimsOffered  []string `json:"claims_supported"`
	UserinfoTarget string   `json:"userinfo_endpoint"`
}

type libraryClaims struct {
	Email         string   `json:"email"`
	EmailVerified bool     `json:"email_verified"`
	Name          string   `json:"name"`
	Groups        []string `json:"groups"`
	Sid           string   `json:"sid"`
	AuthTime      int64    `json:"auth_time"`
	Acr           string   `json:"acr"`
	Amr           []string `json:"amr"`
}

type libraryRP struct {
	h        *harness
	w        workspace
	issuer   string
	provider *oidc.Provider
	config   oauth2.Config
	verifier *oidc.IDTokenVerifier
	meta     libraryMetadata
}

type librarySignIn struct {
	token  *oauth2.Token
	raw    string
	id     *oidc.IDToken
	claims libraryClaims
	via    string
}

const (
	viaSilent    = "silent"
	viaHosted    = "hosted"
	viaConfirmed = "confirmed"
)

func libraryContext(h *harness) context.Context {
	return oidc.ClientContext(h.ctx, &http.Client{Timeout: 10 * time.Second})
}

func newLibraryRP(t *testing.T, h *harness, w workspace, c *rp, style oauth2.AuthStyle, scopes ...string) *libraryRP {
	t.Helper()
	ctx := libraryContext(h)
	provider, err := oidc.NewProvider(ctx, c.issuer)
	if err != nil {
		t.Fatalf("go-oidc discovery: %v", err)
	}
	l := &libraryRP{h: h, w: w, issuer: c.issuer, provider: provider}
	if err := provider.Claims(&l.meta); err != nil {
		t.Fatal(err)
	}
	endpoint := provider.Endpoint()
	endpoint.AuthStyle = style
	l.config = oauth2.Config{ClientID: c.client.GetClientId(), ClientSecret: c.secret, Endpoint: endpoint, RedirectURL: c.redirect, Scopes: append([]string{oidc.ScopeOpenID}, scopes...)}
	l.verifier = provider.Verifier(&oidc.Config{ClientID: c.client.GetClientId(), Now: h.clock.Now})
	return l
}

func (l *libraryRP) signIn(t *testing.T, v *visitor, extra ...oauth2.AuthCodeOption) librarySignIn {
	t.Helper()
	ctx := libraryContext(l.h)
	state, nonce, pkce := oauth2.GenerateVerifier()[:16], oauth2.GenerateVerifier()[:16], oauth2.GenerateVerifier()
	options := append([]oauth2.AuthCodeOption{oauth2.S256ChallengeOption(pkce), oidc.Nonce(nonce)}, extra...)
	callback, via := l.authorize(t, v, l.config.AuthCodeURL(state, options...))
	if callback.Get("error") != "" {
		t.Fatalf("the authorization request was refused: %v", callback)
	}
	if callback.Get("state") != state || callback.Get("iss") != l.issuer || callback.Get("code") == "" {
		t.Fatalf("unexpected authorization response %v", callback)
	}
	token, err := l.config.Exchange(ctx, callback.Get("code"), oauth2.VerifierOption(pkce))
	if err != nil {
		t.Fatalf("x/oauth2 code exchange: %v", err)
	}
	raw, _ := token.Extra("id_token").(string)
	id, err := l.verifier.Verify(ctx, raw)
	if err != nil {
		t.Fatalf("go-oidc refused the ID token: %v", err)
	}
	if id.Nonce != nonce || id.Issuer != l.issuer || !slices.Equal(id.Audience, []string{l.config.ClientID}) {
		t.Fatalf("unexpected ID token nonce %q issuer %q audience %v", id.Nonce, id.Issuer, id.Audience)
	}
	out := librarySignIn{token: token, raw: raw, id: id, via: via}
	if err := id.Claims(&out.claims); err != nil {
		t.Fatal(err)
	}
	return out
}

func (l *libraryRP) authorize(t *testing.T, v *visitor, target string) (url.Values, string) {
	t.Helper()
	resp, err := v.client.Get(target)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	location, err := url.Parse(resp.Header.Get("Location"))
	if resp.StatusCode != http.StatusFound || err != nil {
		t.Fatalf("authorize answered %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	if location.Path == "/auth/login" {
		login := "logins/" + location.Query().Get("login")
		if v.login(t, login).GetConfirmAddress() == "" {
			return authResponse(t, v.finish(t, l.w, login)), viaHosted
		}
		confirmed, err := v.confirm(login)
		if err != nil {
			t.Fatal(err)
		}
		return redirected(t, confirmed.GetCompletion(), l.config.RedirectURL), viaConfirmed
	}
	if !strings.HasPrefix(location.String(), l.config.RedirectURL+"?") {
		t.Fatalf("authorize sent the browser to %q", location)
	}
	return location.Query(), viaSilent
}

func (l *libraryRP) form(t *testing.T, endpoint string, form url.Values) (int, map[string]any) {
	t.Helper()
	req, err := http.NewRequestWithContext(l.h.ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(url.QueryEscape(l.config.ClientID), url.QueryEscape(l.config.ClientSecret))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body := map[string]any{}
	_ = json.NewDecoder(resp.Body).Decode(&body)
	return resp.StatusCode, body
}

func (l *libraryRP) refresh(refreshToken string) (*oauth2.Token, error) {
	expired := &oauth2.Token{RefreshToken: refreshToken, Expiry: time.Now().Add(-time.Minute)}
	return l.config.TokenSource(libraryContext(l.h), expired).Token()
}

func wantRetrieveError(t *testing.T, err error, code, reason string) {
	t.Helper()
	var re *oauth2.RetrieveError
	if !errors.As(err, &re) || re.ErrorCode != code || !strings.Contains(string(re.Body), `"error_reason":"`+reason+`"`) {
		t.Fatalf("want x/oauth2 to surface %s (%s), got %v", code, reason, err)
	}
}

func libraryWorkspace(t *testing.T) (*harness, workspace, string) {
	t.Helper()
	h := newHarness(t, nil)
	w := h.workspace()
	secret := w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET)
	staff, err := h.groups(secret).CreateGroup(h.ctx, emailauthnv1.CreateGroupRequest_builder{Group: emailauthnv1.Group_builder{DisplayName: proto.String("staff")}.Build()}.Build())
	if err != nil {
		t.Fatal(err)
	}
	user, err := h.sdk(secret, "").users.CreateUser(h.ctx, emailauthnv1.CreateUserRequest_builder{
		User: emailauthnv1.User_builder{DisplayName: proto.String("Library User")}.Build(), Email: proto.String("user@example.com"), EmailVerified: proto.Bool(true),
	}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.groups(secret).AddGroupMembers(h.ctx, emailauthnv1.AddGroupMembersRequest_builder{Group: proto.String(staff.GetGroup().GetName()), Users: []string{user.GetUser().GetName()}}.Build()); err != nil {
		t.Fatal(err)
	}
	return h, w, mustID(t, staff.GetGroup().GetName()).String()
}

func TestOIDCLibraryCodeFlow(t *testing.T) {
	h, w, staff := libraryWorkspace(t)
	app := newRP(t, w, adminv1.OidcClient_builder{
		DisplayName: proto.String("Library app"), Kind: confidentialKind.Enum(), RedirectUris: []string{"https://rp.example.com/callback"},
		PostLogoutRedirectUris: []string{"https://rp.example.com/signed-out"}, IntrospectionAllowed: proto.Bool(true),
	}.Build())
	native := newRP(t, w, clientSpec("Library native", publicKind, "http://127.0.0.1:8765/callback"))

	l := newLibraryRP(t, h, w, app, oauth2.AuthStyleInHeader, "email", "profile", "groups", oidc.ScopeOfflineAccess)
	m := l.meta
	if m.EndSession != app.issuer+"/logout" || m.Revocation != app.issuer+"/revoke" || m.Introspection != app.issuer+"/introspect" || m.UserinfoTarget != app.issuer+"/userinfo" ||
		!slices.Equal(m.CodeChallenge, []string{"S256"}) || !m.IssParameter || !slices.Contains(m.ResponseModes, "form_post") ||
		!slices.Contains(m.ScopesOffered, "groups") || !slices.Contains(m.ScopesOffered, "offline_access") || !slices.Contains(m.AuthMethods, "client_secret_basic") ||
		!slices.Contains(m.AuthMethods, "client_secret_post") || !slices.Contains(m.AuthMethods, "none") || !slices.Contains(m.ClaimsOffered, "groups") {
		t.Fatalf("unexpected discovery metadata %+v", m)
	}
	if got := l.provider.Endpoint(); got.AuthURL != app.issuer+"/authorize" || got.TokenURL != app.issuer+"/token" {
		t.Fatalf("unexpected endpoints %+v", got)
	}

	v := h.visitor()
	first := l.signIn(t, v)
	c := first.claims
	if first.via != viaHosted || first.id.Subject == "" || c.Email != "user@example.com" || !c.EmailVerified || c.Name != "Library User" || !slices.Equal(c.Groups, []string{staff}) ||
		c.Sid == "" || c.AuthTime == 0 || c.Acr != "aal1" || !slices.Equal(c.Amr, []string{"email"}) {
		t.Fatalf("unexpected ID token claims %+v (subject %q)", c, first.id.Subject)
	}
	if first.token.TokenType != "Bearer" || first.token.RefreshToken == "" || !strings.HasPrefix(first.token.RefreshToken, "ea_rt_") || first.token.Expiry.IsZero() {
		t.Fatalf("unexpected token response %+v", first.token)
	}
	if err := first.id.VerifyAccessToken(first.token.AccessToken); err == nil || !strings.Contains(err.Error(), "access token hash") {
		t.Fatalf("an ID token without at_hash was not reported as such by go-oidc: %v", err)
	}

	info, err := l.provider.UserInfo(libraryContext(h), oauth2.StaticTokenSource(first.token))
	if err != nil {
		t.Fatalf("go-oidc userinfo: %v", err)
	}
	var infoClaims libraryClaims
	if err := info.Claims(&infoClaims); err != nil {
		t.Fatal(err)
	}
	if info.Subject != first.id.Subject || info.Email != "user@example.com" || !info.EmailVerified || infoClaims.Name != "Library User" || !slices.Equal(infoClaims.Groups, []string{staff}) {
		t.Fatalf("unexpected userinfo %+v %+v", info, infoClaims)
	}

	for name, tc := range map[string]struct {
		style  oauth2.AuthStyle
		target *rp
		via    string
	}{
		"client_secret_basic":            {style: oauth2.AuthStyleInHeader, target: app, via: viaSilent},
		"client_secret_post":             {style: oauth2.AuthStyleInParams, target: app, via: viaSilent},
		"confidential with auto-detect":  {style: oauth2.AuthStyleAutoDetect, target: app, via: viaSilent},
		"public client in the body":      {style: oauth2.AuthStyleInParams, target: native, via: viaConfirmed},
		"public client with auto-detect": {style: oauth2.AuthStyleAutoDetect, target: native, via: viaConfirmed},
	} {
		rp := newLibraryRP(t, h, w, tc.target, tc.style, "email")
		sso := rp.signIn(t, v)
		if sso.via != tc.via || sso.id.Subject != first.id.Subject || sso.claims.Email != "user@example.com" || sso.claims.AuthTime != c.AuthTime {
			t.Errorf("%s: the SSO login for the same user came %s, want %s: %+v", name, sso.via, tc.via, sso.claims)
		}
	}

	h.clock.Advance(11 * time.Second)
	refreshed, err := l.refresh(first.token.RefreshToken)
	if err != nil {
		t.Fatalf("x/oauth2 refresh: %v", err)
	}
	if refreshed.RefreshToken == first.token.RefreshToken || refreshed.AccessToken == first.token.AccessToken {
		t.Fatal("the refresh did not rotate the tokens")
	}
	again, err := l.verifier.Verify(libraryContext(h), refreshed.Extra("id_token").(string))
	if err != nil {
		t.Fatalf("go-oidc refused the refreshed ID token: %v", err)
	}
	var againClaims libraryClaims
	if err := again.Claims(&againClaims); err != nil {
		t.Fatal(err)
	}
	if again.Subject != first.id.Subject || again.Nonce != "" || againClaims.Sid != c.Sid || againClaims.AuthTime != c.AuthTime || refreshed.Extra("scope") != "openid email profile groups offline_access" {
		t.Fatalf("unexpected refreshed ID token %+v %+v scope %v", again, againClaims, refreshed.Extra("scope"))
	}

	introspect := func(token string) map[string]any {
		t.Helper()
		status, body := l.form(t, m.Introspection, url.Values{"token": {token}})
		if status != http.StatusOK {
			t.Fatalf("introspection got %d %v", status, body)
		}
		return body
	}
	if got := introspect(refreshed.AccessToken); got["active"] != true || got["sub"] != first.id.Subject || got["client_id"] != app.client.GetClientId() || got["token_type"] != "Bearer" {
		t.Fatalf("unexpected access token introspection %v", got)
	}
	if got := introspect(refreshed.RefreshToken); got["active"] != true || got["token_type"] != "refresh_token" || got["sid"] != c.Sid {
		t.Fatalf("unexpected refresh token introspection %v", got)
	}
	if status, body := l.form(t, m.Revocation, url.Values{"token": {refreshed.RefreshToken}, "token_type_hint": {"refresh_token"}}); status != http.StatusOK {
		t.Fatalf("revocation got %d %v", status, body)
	}
	_, err = l.refresh(refreshed.RefreshToken)
	wantRetrieveError(t, err, "invalid_grant", "SESSION_REVOKED")
	if got := introspect(refreshed.AccessToken); got["active"] != false {
		t.Fatalf("an access token of a revoked session introspected as %v", got)
	}
	if _, err := l.provider.UserInfo(libraryContext(h), oauth2.StaticTokenSource(refreshed)); err == nil {
		t.Fatal("userinfo accepted an access token of a revoked session")
	}

	reuse := l.signIn(t, v)
	if _, err := l.refresh(reuse.token.RefreshToken); err != nil {
		t.Fatal(err)
	}
	h.clock.Advance(11 * time.Second)
	_, err = l.refresh(reuse.token.RefreshToken)
	wantRetrieveError(t, err, "invalid_grant", "REFRESH_TOKEN_REUSED")

	out := h.visitor()
	signedIn := l.signIn(t, out)
	logout := m.EndSession + "?" + url.Values{
		"id_token_hint": {signedIn.raw}, "client_id": {l.config.ClientID}, "post_logout_redirect_uri": {"https://rp.example.com/signed-out"}, "state": {"bye"},
	}.Encode()
	resp, err := out.client.Get(logout)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "https://rp.example.com/signed-out?state=bye" {
		t.Fatalf("RP-initiated logout got %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	callback, via := l.authorize(t, out, l.config.AuthCodeURL("after", oauth2.S256ChallengeOption(oauth2.GenerateVerifier()), oauth2.SetAuthURLParam("prompt", "none")))
	if via != viaSilent || callback.Get("error") != "login_required" || callback.Get("state") != "after" || callback.Get("iss") != app.issuer {
		t.Fatalf("prompt=none after logout answered %v", callback)
	}
	_, err = l.refresh(signedIn.token.RefreshToken)
	wantRetrieveError(t, err, "invalid_grant", "SESSION_REVOKED")
}

func TestOIDCLibrarySigningAlgorithms(t *testing.T) {
	h, w, _ := libraryWorkspace(t)
	app := newRP(t, w, clientSpec("Library app", confidentialKind, "https://rp.example.com/callback"))
	project := mustID(t, w.project)
	longLived := newLibraryRP(t, h, w, app, oauth2.AuthStyleInHeader, "email")
	if !slices.Equal(longLived.meta.Algorithms, []string{"RS256", "ES256", "EdDSA"}) {
		t.Fatalf("discovery lists %v, want every algorithm a project can rotate to", longLived.meta.Algorithms)
	}
	v := h.visitor()
	longLived.signIn(t, v)
	for name, tc := range map[string]struct {
		alg signing.Algorithm
	}{
		"RS256": {alg: signing.RS256},
		"ES256": {alg: signing.ES256},
		"EdDSA": {alg: signing.EdDSA},
	} {
		if err := h.db.Tx(h.ctx, func(q *sqlc.Queries) error {
			_, err := h.app.Identities.RotateSigningKey(h.ctx, q, project, tc.alg, 10*time.Minute)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		h.app.Identities.ForgetKeys(project)
		h.clock.Advance(6 * time.Minute)
		fresh := newLibraryRP(t, h, w, app, oauth2.AuthStyleInHeader, "email")
		got := fresh.signIn(t, v)
		if header := jwtPart(t, got.raw, 0); header["alg"] != string(tc.alg) || header["typ"] != "JWT" {
			t.Errorf("%s: the ID token's header is %v", name, header)
		}
		if header := jwtPart(t, got.token.AccessToken, 0); header["alg"] != string(tc.alg) || header["typ"] != "at+jwt" {
			t.Errorf("%s: the access token's header is %v", name, header)
		}
		if _, err := longLived.verifier.Verify(libraryContext(h), got.raw); err != nil {
			t.Errorf("%s: a relying party that read discovery before the rotation refused the new key's ID token: %v", name, err)
		}
		if _, err := fresh.provider.UserInfo(libraryContext(h), oauth2.StaticTokenSource(got.token)); err != nil {
			t.Errorf("%s: userinfo refused the access token: %v", name, err)
		}
	}
}
