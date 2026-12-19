//go:build integration

package app_test

import (
	"crypto"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync"
	"testing"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	hostedv1 "github.com/MicahParks/emailauthn/gen/emailauthn/hosted/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/hosted/v1/hostedv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/internal/signing"
)

type visitor struct {
	h      *harness
	client *http.Client
	logins hostedv1connect.LoginServiceClient
}

func (h *harness) visitor() *visitor {
	jar, err := cookiejar.New(nil)
	if err != nil {
		h.t.Fatal(err)
	}
	client := &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return &visitor{h: h, client: client, logins: hostedv1connect.NewLoginServiceClient(rpcClient(client, h.api))}
}

func (v *visitor) authorize(issuer string, params url.Values) (*http.Response, string) {
	v.h.t.Helper()
	resp, err := v.client.Get(issuer + "/authorize?" + params.Encode())
	if err != nil {
		v.h.t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	return resp, string(body)
}

func (v *visitor) begin(issuer string, params url.Values) string {
	v.h.t.Helper()
	resp, body := v.authorize(issuer, params)
	location, err := url.Parse(resp.Header.Get("Location"))
	if resp.StatusCode != http.StatusFound || err != nil || location.Path != "/auth/login" || location.Query().Get("login") == "" {
		v.h.t.Fatalf("authorize answered %d %q: %s", resp.StatusCode, resp.Header.Get("Location"), body)
	}
	return "logins/" + location.Query().Get("login")
}

func identifyInput(email string) *emailauthnv1.FlowInput {
	return emailauthnv1.FlowInput_builder{Identify: emailauthnv1.IdentifyInput_builder{Email: proto.String(email)}.Build()}.Build()
}

func codeInput(code string) *emailauthnv1.FlowInput {
	return emailauthnv1.FlowInput_builder{EmailCode: proto.String(code)}.Build()
}

func (v *visitor) advance(login string, in *emailauthnv1.FlowInput) (*hostedv1.AdvanceLoginResponse, error) {
	return v.logins.AdvanceLogin(v.h.ctx, hostedv1.AdvanceLoginRequest_builder{Name: proto.String(login), Input: in}.Build())
}

func (h *harness) tokenRequest(issuer string, form url.Values, basicID, basicSecret string) (int, map[string]any) {
	h.t.Helper()
	req, err := http.NewRequest(http.MethodPost, issuer+"/token", strings.NewReader(form.Encode()))
	if err != nil {
		h.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if basicID != "" {
		req.SetBasicAuth(url.QueryEscape(basicID), url.QueryEscape(basicSecret))
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer resp.Body.Close()
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		h.t.Fatalf("the token endpoint did not answer JSON (%d): %v", resp.StatusCode, err)
	}
	return resp.StatusCode, body
}

func (w workspace) latestEmail(env string) *adminv1.EmailMessage {
	h := w.owner.h
	h.t.Helper()
	messages, err := w.console.emails.ListEmailMessages(h.ctx, adminv1.ListEmailMessagesRequest_builder{Parent: proto.String(env), PageSize: proto.Int32(1)}.Build())
	if err != nil || len(messages.GetEmailMessages()) != 1 {
		h.t.Fatalf("no captured email (%v)", err)
	}
	full, err := w.console.emails.GetEmailMessage(h.ctx, adminv1.GetEmailMessageRequest_builder{Name: proto.String(messages.GetEmailMessages()[0].GetName())}.Build())
	if err != nil {
		h.t.Fatal(err)
	}
	return full.GetEmailMessage()
}

func (h *harness) userinfo(endpoint, accessToken string) (int, map[string]any) {
	h.t.Helper()
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		h.t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer resp.Body.Close()
	var body map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&body)
	return resp.StatusCode, body
}

func TestOIDC(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	const appRedirect = "https://app.example.com/oidc/callback"
	newClient := func(kind adminv1.OidcClientKind, redirect string) (*adminv1.OidcClient, string) {
		t.Helper()
		resp, err := w.console.oidcClients.CreateOidcClient(h.ctx, adminv1.CreateOidcClientRequest_builder{
			Parent:     proto.String(w.project),
			OidcClient: adminv1.OidcClient_builder{DisplayName: proto.String("Storefront web"), Kind: kind.Enum(), RedirectUris: []string{redirect}}.Build(),
		}.Build())
		if err != nil {
			t.Fatal(err)
		}
		return resp.GetOidcClient(), resp.GetSecret().GetSecret()
	}
	public, publicSecret := newClient(adminv1.OidcClientKind_OIDC_CLIENT_KIND_PUBLIC, "com.example.app:/callback")
	confidential, confidentialSecret := newClient(adminv1.OidcClientKind_OIDC_CLIENT_KIND_CONFIDENTIAL, appRedirect)
	if publicSecret != "" || !strings.HasPrefix(confidentialSecret, "ea_cs_") {
		t.Fatalf("unexpected client secrets %q %q", publicSecret, confidentialSecret)
	}
	_, err := w.console.oidcClients.CreateOidcClient(h.ctx, adminv1.CreateOidcClientRequest_builder{
		Parent: proto.String(w.project),
		OidcClient: adminv1.OidcClient_builder{
			DisplayName: proto.String("x"), Kind: adminv1.OidcClientKind_OIDC_CLIENT_KIND_CONFIDENTIAL.Enum(), RedirectUris: []string{"com.example.app:/callback"},
		}.Build(),
	}.Build())
	wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)

	listed, err := w.console.oidcClients.ListOidcClients(h.ctx, adminv1.ListOidcClientsRequest_builder{Parent: proto.String(w.project)}.Build())
	if err != nil {
		t.Fatal(err)
	}
	var discovery struct {
		Issuer                string   `json:"issuer"`
		AuthorizationEndpoint string   `json:"authorization_endpoint"`
		TokenEndpoint         string   `json:"token_endpoint"`
		UserinfoEndpoint      string   `json:"userinfo_endpoint"`
		JWKSURI               string   `json:"jwks_uri"`
		ResponseTypes         []string `json:"response_types_supported"`
	}
	if err := json.Unmarshal(h.get(listed.GetDiscoveryUri()), &discovery); err != nil {
		t.Fatal(err)
	}
	issuer := discovery.Issuer
	if !strings.HasPrefix(listed.GetDiscoveryUri(), issuer+"/") || discovery.TokenEndpoint != issuer+"/token" || discovery.AuthorizationEndpoint != issuer+"/authorize" ||
		len(discovery.ResponseTypes) != 1 || discovery.ResponseTypes[0] != "code" {
		t.Fatalf("unexpected discovery document %+v", discovery)
	}

	verifier := "a-high-entropy-code-verifier-of-enough-length-0123456789"
	sum := sha256.Sum256([]byte(verifier))
	base := func(client *adminv1.OidcClient, redirect string) url.Values {
		return url.Values{
			"response_type": {"code"}, "client_id": {client.GetClientId()}, "redirect_uri": {redirect},
			"scope": {"openid email offline_access profile"}, "state": {"st4te"}, "nonce": {"n0nce"},
		}
	}
	pkce := base(public, "com.example.app:/callback")
	pkce.Set("code_challenge", base64.RawURLEncoding.EncodeToString(sum[:]))
	pkce.Set("code_challenge_method", "S256")

	visitor := h.visitor()
	unregistered := base(confidential, "https://evil.example/cb")
	if resp, _ := visitor.authorize(issuer, unregistered); resp.StatusCode != http.StatusBadRequest || resp.Header.Get("Location") != "" {
		t.Fatalf("an unregistered redirect_uri got %d and a redirect to %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	for name, tc := range map[string]struct {
		params    url.Values
		wantError string
	}{
		"implicit flow":       {params: with(base(confidential, appRedirect), "response_type", "token"), wantError: "unsupported_response_type"},
		"no openid scope":     {params: with(base(confidential, appRedirect), "scope", "email"), wantError: "invalid_scope"},
		"prompt none":         {params: with(base(confidential, appRedirect), "prompt", "none"), wantError: "login_required"},
		"public without PKCE": {params: base(public, "com.example.app:/callback"), wantError: "invalid_request"},
		"plain PKCE":          {params: with(with(base(confidential, appRedirect), "code_challenge", "abc"), "code_challenge_method", "plain"), wantError: "invalid_request"},
	} {
		resp, _ := visitor.authorize(issuer, tc.params)
		location, _ := url.Parse(resp.Header.Get("Location"))
		if resp.StatusCode != http.StatusFound || location.Query().Get("error") != tc.wantError || location.Query().Get("state") != "st4te" {
			t.Fatalf("%s: got %d %q, want error=%s", name, resp.StatusCode, resp.Header.Get("Location"), tc.wantError)
		}
	}

	login := visitor.begin(issuer, pkce)
	got, err := visitor.logins.GetLogin(h.ctx, hostedv1.GetLoginRequest_builder{Name: proto.String(login)}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if flow := got.GetLogin().GetFlow(); flow.GetState() != emailauthnv1.FlowState_FLOW_STATE_ACTIVE || flow.GetStep() != emailauthnv1.FlowStep_FLOW_STEP_IDENTIFY ||
		got.GetLogin().GetClientName() != "Storefront web" || got.GetLogin().GetProjectConfig().GetProductName() != "Storefront" {
		t.Fatalf("unexpected login %v", got.GetLogin())
	}
	stranger := h.visitor()
	_, err = stranger.logins.GetLogin(h.ctx, hostedv1.GetLoginRequest_builder{Name: proto.String(login)}.Build())
	wantReason(t, err, connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_TOKEN_INVALID)
	_, err = stranger.advance(login, identifyInput("user@example.com"))
	wantReason(t, err, connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_TOKEN_INVALID)

	submitted, err := visitor.advance(login, identifyInput("User@Example.com"))
	if err != nil {
		t.Fatal(err)
	}
	if flow := submitted.GetLogin().GetFlow(); flow.GetStep() != emailauthnv1.FlowStep_FLOW_STEP_FIRST_FACTOR || flow.GetEmail() != "user@example.com" || !flow.HasEmailChallenge() {
		t.Fatalf("unexpected login after the email %v", submitted.GetLogin())
	}
	inbox := func() *adminv1.EmailMessage { return w.latestEmail(w.project) }
	email := inbox()
	if !strings.HasPrefix(email.GetLink(), h.server.URL+"/auth/verify?token=ea_lt_") {
		t.Fatalf("the hosted email's link points at %q", email.GetLink())
	}
	_, err = visitor.advance(login, codeInput(wrongCode(email.GetCode())))
	wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_CODE_INCORRECT)
	done, err := visitor.advance(login, codeInput(" "+email.GetCode()+" "))
	if err != nil {
		t.Fatal(err)
	}
	redirect, err := url.Parse(done.GetAuthorizationUri())
	if err != nil || done.GetLogin().GetFlow().GetState() != emailauthnv1.FlowState_FLOW_STATE_COMPLETED || redirect.Scheme != "com.example.app" ||
		redirect.Query().Get("state") != "st4te" || !strings.HasPrefix(redirect.Query().Get("code"), "ea_ac_") {
		t.Fatalf("unexpected completion %v, %q", done.GetLogin(), done.GetAuthorizationUri())
	}
	code := redirect.Query().Get("code")
	_, err = visitor.logins.ContinueLogin(h.ctx, hostedv1.ContinueLoginRequest_builder{Name: proto.String(login)}.Build())
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_COMPLETED)

	exchange := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {"com.example.app:/callback"}, "client_id": {public.GetClientId()}}
	if status, body := h.tokenRequest(issuer, with(exchange, "code_verifier", "the-wrong-verifier"), "", ""); status != http.StatusBadRequest || body["error"] != "invalid_grant" {
		t.Fatalf("a wrong code_verifier got %d %v", status, body)
	}
	if status, body := h.tokenRequest(issuer, with(exchange, "code_verifier", verifier), "", ""); status != http.StatusBadRequest || body["error"] != "invalid_grant" {
		t.Fatalf("a code spent by a failed exchange was accepted: %d %v", status, body)
	}

	visitor = h.visitor()
	login = visitor.begin(issuer, pkce)
	if _, err := visitor.advance(login, identifyInput("user@example.com")); err != nil {
		t.Fatal(err)
	}
	token := strings.TrimPrefix(inbox().GetLink(), h.server.URL+"/auth/verify?token=")
	elsewhere, err := stranger.logins.VerifyLoginLink(h.ctx, hostedv1.VerifyLoginLinkRequest_builder{LinkToken: proto.String(token)}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if elsewhere.HasLogin() || elsewhere.GetDecided() || !elsewhere.GetApproval().GetApprovable() || elsewhere.GetProjectConfig().GetProductName() != "Storefront" {
		t.Fatalf("another browser was handed the login, or no approval: %v", elsewhere)
	}
	approved, err := stranger.logins.VerifyLoginLink(h.ctx, hostedv1.VerifyLoginLinkRequest_builder{
		LinkToken: proto.String(token), Decision: emailauthnv1.LinkDecision_LINK_DECISION_APPROVE.Enum(),
	}.Build())
	if err != nil || !approved.GetDecided() || approved.HasLogin() {
		t.Fatalf("approving from another browser answered %v (%v)", approved, err)
	}
	_, err = stranger.proceed(login, true)
	wantReason(t, err, connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_TOKEN_INVALID)
	continued, err := visitor.proceed(login, true)
	if err != nil || continued.GetCompletion().GetRedirectUri() == "" {
		t.Fatalf("the browser that began the login was not handed its redirect (%v)", err)
	}
	redirect, _ = url.Parse(continued.GetCompletion().GetRedirectUri())
	exchange.Set("code", redirect.Query().Get("code"))
	status, tokens := h.tokenRequest(issuer, with(exchange, "code_verifier", verifier), "", "")
	if status != http.StatusOK || tokens["token_type"] != "Bearer" || tokens["refresh_token"] == nil || tokens["scope"] != "openid email offline_access profile" {
		t.Fatalf("token exchange got %d %v", status, tokens)
	}

	var set struct {
		Keys []json.RawMessage `json:"keys"`
	}
	if err := json.Unmarshal(h.get(discovery.JWKSURI), &set); err != nil || len(set.Keys) != 1 {
		t.Fatalf("unexpected JWKS (%v)", err)
	}
	public1, err := signing.ParsePublicJWK(set.Keys[0])
	if err != nil {
		t.Fatal(err)
	}
	claims, err := signing.Verify(tokens["id_token"].(string), issuer, signing.TypeIDToken, h.clock.Now(), func(string) (crypto.PublicKey, bool) { return public1, true })
	if err != nil {
		t.Fatalf("the ID token does not verify against the published key: %v", err)
	}
	if claims["aud"] != public.GetClientId() || claims["nonce"] != "n0nce" || claims["email"] != "user@example.com" || claims["email_verified"] != true || claims["sub"] == "" {
		t.Fatalf("unexpected ID token claims %v", claims)
	}

	if status, userinfo := h.userinfo(discovery.UserinfoEndpoint, tokens["access_token"].(string)); status != http.StatusOK || userinfo["sub"] != claims["sub"] || userinfo["email"] != "user@example.com" {
		t.Fatalf("userinfo got %d %v", status, userinfo)
	}
	if status, _ := h.userinfo(discovery.UserinfoEndpoint, "not-a-token"); status != http.StatusUnauthorized {
		t.Fatalf("userinfo accepted a bad token: %d", status)
	}

	refresh := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {tokens["refresh_token"].(string)}, "client_id": {public.GetClientId()}}
	if status, refreshed := h.tokenRequest(issuer, refresh, "", ""); status != http.StatusOK || refreshed["id_token"] == nil || refreshed["refresh_token"] == tokens["refresh_token"] {
		t.Fatalf("refresh grant got %d %v", status, refreshed)
	}

	visitor = h.visitor()
	login = visitor.begin(issuer, base(confidential, appRedirect))
	if _, err := visitor.advance(login, identifyInput("user@example.com")); err != nil {
		t.Fatal(err)
	}
	done, err = visitor.advance(login, codeInput(inbox().GetCode()))
	if err != nil {
		t.Fatal(err)
	}
	redirect, _ = url.Parse(done.GetAuthorizationUri())
	form := url.Values{"grant_type": {"authorization_code"}, "code": {redirect.Query().Get("code")}, "redirect_uri": {appRedirect}}
	if status, body := h.tokenRequest(issuer, form, confidential.GetClientId(), "ea_cs_wrong"); status != http.StatusUnauthorized || body["error"] != "invalid_client" {
		t.Fatalf("a wrong client secret got %d %v", status, body)
	}
	if status, body := h.tokenRequest(issuer, form, public.GetClientId(), ""); status != http.StatusBadRequest || body["error"] != "invalid_grant" {
		t.Fatalf("another client redeemed the code: %d %v", status, body)
	}
}

func TestOIDCSessionBinding(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	newClient := func(redirect string) *adminv1.OidcClient {
		t.Helper()
		resp, err := w.console.oidcClients.CreateOidcClient(h.ctx, adminv1.CreateOidcClientRequest_builder{
			Parent:     proto.String(w.project),
			OidcClient: adminv1.OidcClient_builder{DisplayName: proto.String("Storefront"), Kind: adminv1.OidcClientKind_OIDC_CLIENT_KIND_PUBLIC.Enum(), RedirectUris: []string{redirect}}.Build(),
		}.Build())
		if err != nil {
			t.Fatal(err)
		}
		return resp.GetOidcClient()
	}
	first, second := newClient("com.example.first:/callback"), newClient("com.example.second:/callback")
	listed, err := w.console.oidcClients.ListOidcClients(h.ctx, adminv1.ListOidcClientsRequest_builder{Parent: proto.String(w.project)}.Build())
	if err != nil {
		t.Fatal(err)
	}
	var discovery struct {
		Issuer           string `json:"issuer"`
		UserinfoEndpoint string `json:"userinfo_endpoint"`
		JWKSURI          string `json:"jwks_uri"`
	}
	if err := json.Unmarshal(h.get(listed.GetDiscoveryUri()), &discovery); err != nil {
		t.Fatal(err)
	}
	issuer := discovery.Issuer
	var set struct {
		Keys []json.RawMessage `json:"keys"`
	}
	if err := json.Unmarshal(h.get(discovery.JWKSURI), &set); err != nil || len(set.Keys) != 1 {
		t.Fatalf("unexpected JWKS (%v)", err)
	}
	key, err := signing.ParsePublicJWK(set.Keys[0])
	if err != nil {
		t.Fatal(err)
	}
	idClaims := func(tokens map[string]any) map[string]any {
		t.Helper()
		claims, err := signing.Verify(tokens["id_token"].(string), issuer, signing.TypeIDToken, h.clock.Now(), func(string) (crypto.PublicKey, bool) { return key, true })
		if err != nil {
			t.Fatalf("the ID token does not verify: %v", err)
		}
		return claims
	}

	verifier := "a-high-entropy-code-verifier-of-enough-length-0123456789"
	sum := sha256.Sum256([]byte(verifier))
	signIn := func(client *adminv1.OidcClient, scope string) map[string]any {
		t.Helper()
		visitor := h.visitor()
		redirectURI := client.GetRedirectUris()[0]
		login := visitor.begin(issuer, url.Values{
			"response_type": {"code"}, "client_id": {client.GetClientId()}, "redirect_uri": {redirectURI}, "scope": {scope},
			"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"},
		})
		if _, err := visitor.advance(login, identifyInput("user@example.com")); err != nil {
			t.Fatal(err)
		}
		done, err := visitor.advance(login, codeInput(w.latestEmail(w.project).GetCode()))
		if err != nil {
			t.Fatal(err)
		}
		redirect, _ := url.Parse(done.GetAuthorizationUri())
		status, tokens := h.tokenRequest(issuer, url.Values{
			"grant_type": {"authorization_code"}, "code": {redirect.Query().Get("code")}, "redirect_uri": {redirectURI},
			"client_id": {client.GetClientId()}, "code_verifier": {verifier},
		}, "", "")
		if status != http.StatusOK || tokens["scope"] != scope {
			t.Fatalf("token exchange for %q got %d %v", scope, status, tokens)
		}
		return tokens
	}
	refresh := func(client *adminv1.OidcClient, refreshToken string) (int, map[string]any) {
		t.Helper()
		return h.tokenRequest(issuer, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refreshToken}, "client_id": {client.GetClientId()}}, "", "")
	}

	full := signIn(first, "openid email offline_access")
	backend := h.sdk(w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET), "")
	product := h.flowSignIn(backend, "user@example.com")
	for name, tc := range map[string]struct {
		client       *adminv1.OidcClient
		refreshToken string
	}{
		"another client's refresh token": {client: second, refreshToken: full["refresh_token"].(string)},
		"a product API refresh token":    {client: first, refreshToken: product.GetRefreshToken()},
	} {
		if status, body := refresh(tc.client, tc.refreshToken); status != http.StatusBadRequest || body["error"] != "invalid_grant" {
			t.Errorf("%s: got %d %v, want invalid_grant", name, status, body)
		}
	}
	for name, caller := range map[string]sdk{
		"a secret key":      backend,
		"a publishable key": h.sdk(w.key(adminv1.ApiKeyKind_API_KEY_KIND_PUBLISHABLE), ""),
	} {
		t.Run("RefreshSession with "+name, func(t *testing.T) {
			_, err := caller.sessions.RefreshSession(h.ctx, emailauthnv1.RefreshSessionRequest_builder{RefreshToken: proto.String(full["refresh_token"].(string))}.Build())
			wantReason(t, err, connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_REFRESH_TOKEN_INVALID)
		})
	}
	accessToken := full["access_token"].(string)
	user := w.project + "/users/" + jwtPart(t, accessToken, 1)["sub"].(string)
	_, err = h.sdk(accessToken, "").users.GetUser(h.ctx, emailauthnv1.GetUserRequest_builder{Name: proto.String(user)}.Build())
	wantReason(t, err, connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_ACCESS_TOKEN_INVALID)
	authenticated, err := backend.sessions.AuthenticateSession(h.ctx, emailauthnv1.AuthenticateSessionRequest_builder{AccessToken: proto.String(accessToken)}.Build())
	if err != nil || authenticated.GetUser().GetName() != user || authenticated.GetSession().GetOidcClientId() != first.GetClientId() {
		t.Fatalf("a secret key could not verify a client's access token: %v (%v)", authenticated, err)
	}
	status, refreshed := refresh(first, full["refresh_token"].(string))
	if status != http.StatusOK || refreshed["scope"] != "openid email offline_access" || idClaims(refreshed)["email"] != "user@example.com" {
		t.Fatalf("the refused presentations spent the client's own refresh token, or its refresh lost the email scope: %d %v", status, refreshed)
	}
	if _, err := backend.sessions.RefreshSession(h.ctx, emailauthnv1.RefreshSessionRequest_builder{RefreshToken: proto.String(product.GetRefreshToken())}.Build()); err != nil {
		t.Fatalf("the product API stopped refreshing its own session: %v", err)
	}

	narrow := signIn(first, "openid offline_access")
	if claims := idClaims(narrow); claims["email"] != nil || claims["email_verified"] != nil {
		t.Fatalf("an ID token granted only openid carried email claims: %v", claims)
	}
	status, refreshed = refresh(first, narrow["refresh_token"].(string))
	if status != http.StatusOK || refreshed["scope"] != "openid offline_access" || idClaims(refreshed)["email"] != nil {
		t.Fatalf("a refresh granted only openid widened its scope: %d %v", status, refreshed)
	}
	for name, tc := range map[string]struct {
		accessToken string
		wantEmail   any
	}{
		"granted email":        {accessToken: full["access_token"].(string), wantEmail: "user@example.com"},
		"granted openid alone": {accessToken: narrow["access_token"].(string), wantEmail: nil},
	} {
		status, body := h.userinfo(discovery.UserinfoEndpoint, tc.accessToken)
		if status != http.StatusOK || body["sub"] == nil || body["email"] != tc.wantEmail {
			t.Errorf("%s: userinfo got %d %v", name, status, body)
		}
	}
}

func wrongCode(code string) string {
	if strings.HasPrefix(code, "0") {
		return "1" + code[1:]
	}
	return "0" + code[1:]
}

func with(values url.Values, key, value string) url.Values {
	out := url.Values{}
	for k, v := range values {
		out[k] = v
	}
	out.Set(key, value)
	return out
}

type responseHeaders struct {
	next http.RoundTripper
	mu   sync.Mutex
	seen []http.Header
}

func (r *responseHeaders) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := r.next.RoundTrip(req)
	if err == nil {
		r.mu.Lock()
		r.seen = append(r.seen, resp.Header.Clone())
		r.mu.Unlock()
	}
	return resp, err
}

func TestEndUserSurfacesAreNeutral(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	if _, err := w.console.providers.UpdateEmailProvider(h.ctx, adminv1.UpdateEmailProviderRequest_builder{EmailProvider: postmarkProvider(w.project+"/emailProvider", "pm-server-token")}.Build()); err != nil {
		t.Fatal(err)
	}
	created, err := w.console.oidcClients.CreateOidcClient(h.ctx, adminv1.CreateOidcClientRequest_builder{
		Parent: proto.String(w.project),
		OidcClient: adminv1.OidcClient_builder{
			DisplayName: proto.String("Storefront"), Kind: adminv1.OidcClientKind_OIDC_CLIENT_KIND_CONFIDENTIAL.Enum(), RedirectUris: []string{"https://app.example.com/callback"},
		}.Build(),
	}.Build())
	if err != nil {
		t.Fatal(err)
	}
	client := created.GetOidcClient()
	listed, err := w.console.oidcClients.ListOidcClients(h.ctx, adminv1.ListOidcClientsRequest_builder{Parent: proto.String(w.project)}.Build())
	if err != nil {
		t.Fatal(err)
	}
	issuer := strings.TrimSuffix(listed.GetDiscoveryUri(), "/.well-known/openid-configuration")
	neutral := func(surface, content string) {
		t.Helper()
		if strings.Contains(strings.ToLower(content), "emailauthn") {
			t.Errorf("%s names EmailAuthn: %s", surface, content)
		}
	}

	visitor := h.visitor()
	headers := &responseHeaders{next: http.DefaultTransport}
	visitor.client.Transport = headers
	sum := sha256.Sum256([]byte("a-high-entropy-code-verifier-of-enough-length-0123456789"))
	login := visitor.begin(issuer, url.Values{
		"response_type": {"code"}, "client_id": {client.GetClientId()}, "redirect_uri": {client.GetRedirectUris()[0]}, "scope": {"openid email"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"},
	})
	api, _ := url.Parse(h.api + "/")
	cookies := visitor.client.Jar.Cookies(api)
	if len(cookies) != 1 || cookies[0].Name != "flow" {
		t.Fatalf("unexpected cookies %v", cookies)
	}
	got, err := visitor.logins.GetLogin(h.ctx, hostedv1.GetLoginRequest_builder{Name: proto.String(login)}.Build())
	if err != nil {
		t.Fatal(err)
	}
	neutral("the login", protojson.Format(got.GetLogin()))
	advanced, err := visitor.advance(login, identifyInput("user@example.com"))
	if err != nil {
		t.Fatal(err)
	}
	neutral("the advanced login", protojson.Format(advanced))
	sent := h.postmark.messages()
	if len(sent) != 1 {
		t.Fatalf("%d emails reached the provider", len(sent))
	}
	email, err := json.Marshal(sent[0])
	if err != nil {
		t.Fatal(err)
	}
	neutral("the email", string(email))
	if !strings.Contains(string(email), `"Name":"X-Message-Ref"`) || !strings.Contains(string(email), `"message_ref"`) {
		t.Errorf("the email does not carry its reference: %s", email)
	}

	req, err := http.NewRequest(http.MethodPost, issuer+"/token", strings.NewReader(url.Values{"grant_type": {"authorization_code"}, "code": {"x"}}.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(client.GetClientId(), "ea_cs_wrong")
	resp, err := visitor.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized || resp.Header.Get("WWW-Authenticate") != `Basic realm="OpenID Connect"` {
		t.Fatalf("a wrong client secret got %d %q", resp.StatusCode, resp.Header.Get("WWW-Authenticate"))
	}

	if len(headers.seen) != 4 {
		t.Fatalf("%d responses were recorded", len(headers.seen))
	}
	for _, header := range headers.seen {
		for name, values := range header {
			neutral("the response header "+name, name+": "+strings.Join(values, ", "))
		}
	}
}
