//go:build integration

package app_test

import (
	"crypto"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	hostedv1 "github.com/MicahParks/emailauthn/gen/emailauthn/hosted/v1"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/signing"
)

const ssoVerifier = "a-high-entropy-code-verifier-of-enough-length-0123456789"

type rp struct {
	h        *harness
	w        workspace
	issuer   string
	client   *adminv1.OidcClient
	secret   string
	redirect string
}

func oidcIssuer(w workspace) string {
	return w.owner.h.api + "/projects/" + mustID(w.owner.h.t, w.project).String()
}

func newRP(t *testing.T, w workspace, c *adminv1.OidcClient) *rp {
	t.Helper()
	created, err := createAdminClient(w.owner, w.project, c)
	if err != nil {
		t.Fatal(err)
	}
	return &rp{h: w.owner.h, w: w, issuer: oidcIssuer(w), client: created.GetOidcClient(), secret: created.GetSecret().GetSecret(), redirect: c.GetRedirectUris()[0]}
}

func clientSpec(name string, kind adminv1.OidcClientKind, redirect string) *adminv1.OidcClient {
	return adminv1.OidcClient_builder{DisplayName: proto.String(name), Kind: kind.Enum(), RedirectUris: []string{redirect}}.Build()
}

func (c *rp) params(scope string) url.Values {
	sum := sha256.Sum256([]byte(ssoVerifier))
	return url.Values{
		"response_type": {"code"}, "client_id": {c.client.GetClientId()}, "redirect_uri": {c.redirect}, "scope": {scope},
		"state": {"st4te"}, "nonce": {"n0nce"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"},
	}
}

func (c *rp) exchange(t *testing.T, code string) map[string]any {
	t.Helper()
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {c.redirect}, "code_verifier": {ssoVerifier}}
	id, secret := "", ""
	if c.secret != "" {
		id, secret = c.client.GetClientId(), c.secret
	} else {
		form.Set("client_id", c.client.GetClientId())
	}
	status, tokens := c.h.tokenRequest(c.issuer, form, id, secret)
	if status != http.StatusOK {
		t.Fatalf("token exchange got %d %v", status, tokens)
	}
	return tokens
}

func (c *rp) post(t *testing.T, endpoint string, form url.Values, authenticate bool) (int, http.Header, map[string]any) {
	t.Helper()
	if !authenticate || c.secret == "" {
		form = with(form, "client_id", c.client.GetClientId())
	}
	req, err := http.NewRequest(http.MethodPost, c.issuer+"/"+endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if authenticate && c.secret != "" {
		req.SetBasicAuth(url.QueryEscape(c.client.GetClientId()), url.QueryEscape(c.secret))
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var body map[string]any
	_ = json.Unmarshal(raw, &body)
	return resp.StatusCode, resp.Header, body
}

func (c *rp) refresh(t *testing.T, token string) (int, map[string]any) {
	t.Helper()
	status, _, body := c.post(t, "token", url.Values{"grant_type": {"refresh_token"}, "refresh_token": {token}}, true)
	return status, body
}

func (v *visitor) hostedSignIn(t *testing.T, w workspace, issuer string, params url.Values) (string, *hostedv1.AdvanceLoginResponse) {
	t.Helper()
	login := v.begin(issuer, params)
	return login, v.finish(t, w, login)
}

func (v *visitor) finish(t *testing.T, w workspace, login string) *hostedv1.AdvanceLoginResponse {
	t.Helper()
	got, err := v.logins.GetLogin(v.h.ctx, hostedv1.GetLoginRequest_builder{Name: proto.String(login)}.Build())
	if err != nil {
		t.Fatal(err)
	}
	f := got.GetLogin().GetFlow()
	if f.GetStep() == emailauthnv1.FlowStep_FLOW_STEP_IDENTIFY {
		advanced, err := v.advance(login, identifyInput("user@example.com"))
		if err != nil {
			t.Fatal(err)
		}
		f = advanced.GetLogin().GetFlow()
	}
	if !f.HasEmailChallenge() {
		if _, err := v.advance(login, emailauthnv1.FlowInput_builder{SendEmail: &emailauthnv1.SendEmailInput{}}.Build()); err != nil {
			t.Fatal(err)
		}
	}
	done, err := v.advance(login, codeInput(w.latestEmail(w.project).GetCode()))
	if err != nil {
		t.Fatal(err)
	}
	if done.GetLogin().GetFlow().GetState() != emailauthnv1.FlowState_FLOW_STATE_COMPLETED || !done.HasCompletion() {
		t.Fatalf("the login did not complete: %v", done)
	}
	return done
}

func authResponse(t *testing.T, done *hostedv1.AdvanceLoginResponse) url.Values {
	t.Helper()
	c := done.GetCompletion()
	if c.GetRedirectUri() != "" {
		u, err := url.Parse(c.GetRedirectUri())
		if err != nil || done.GetAuthorizationUri() != c.GetRedirectUri() {
			t.Fatalf("unexpected completion %v", done)
		}
		return u.Query()
	}
	out := url.Values{}
	for _, f := range c.GetFormFields() {
		out.Set(f.GetName(), f.GetValue())
	}
	return out
}

func (v *visitor) silent(t *testing.T, c *rp, params url.Values) url.Values {
	t.Helper()
	resp, body := v.authorize(c.issuer, params)
	location, err := url.Parse(resp.Header.Get("Location"))
	if resp.StatusCode != http.StatusFound || err != nil || !strings.HasPrefix(resp.Header.Get("Location"), c.redirect+"?") {
		t.Fatalf("authorize did not answer at once: %d %q %s", resp.StatusCode, resp.Header.Get("Location"), body)
	}
	return location.Query()
}

func (v *visitor) hosted(t *testing.T, issuer string, params url.Values) string {
	t.Helper()
	resp, body := v.authorize(issuer, params)
	location, err := url.Parse(resp.Header.Get("Location"))
	if resp.StatusCode != http.StatusFound || err != nil || location.Path != "/auth/login" {
		t.Fatalf("authorize did not send the browser to the hosted page: %d %q %s", resp.StatusCode, resp.Header.Get("Location"), body)
	}
	return "logins/" + location.Query().Get("login")
}

func verifyIDToken(t *testing.T, h *harness, issuer, token string) map[string]any {
	t.Helper()
	keys := jwks(t, h, issuer)
	claims, err := signing.Verify(token, issuer, signing.TypeIDToken, h.clock.Now(), func(kid string) (crypto.PublicKey, bool) {
		key, ok := keys[kid]
		return key, ok
	})
	if err != nil {
		t.Fatalf("the ID token does not verify against the JWKS: %v", err)
	}
	return claims
}

func jwks(t *testing.T, h *harness, issuer string) map[string]crypto.PublicKey {
	t.Helper()
	var set struct {
		Keys []json.RawMessage `json:"keys"`
	}
	if err := json.Unmarshal(h.get(issuer+"/.well-known/jwks.json"), &set); err != nil {
		t.Fatal(err)
	}
	out := map[string]crypto.PublicKey{}
	for _, raw := range set.Keys {
		var meta struct {
			Kid string `json:"kid"`
		}
		if err := json.Unmarshal(raw, &meta); err != nil {
			t.Fatal(err)
		}
		key, err := signing.ParsePublicJWK(raw)
		if err != nil {
			t.Fatal(err)
		}
		out[meta.Kid] = key
	}
	return out
}

func jwtPart(t *testing.T, token string, part int) map[string]any {
	t.Helper()
	raw, err := base64.RawURLEncoding.DecodeString(strings.Split(token, ".")[part])
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]any{}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func (h *harness) sessionRow(t *testing.T, project, sid string) sqlc.Session {
	t.Helper()
	id, err := uuid.Parse(sid)
	if err != nil {
		t.Fatal(err)
	}
	session, err := h.db.GetSession(h.ctx, sqlc.GetSessionParams{ProjectID: mustID(t, project), ID: id})
	if err != nil {
		t.Fatal(err)
	}
	return session
}

func eventsOf(h *harness, since uuid.UUID, eventType string) []sqlc.SecurityEvent {
	var out []sqlc.SecurityEvent
	for _, e := range h.eventsSince(since) {
		if e.Type == eventType {
			out = append(out, e)
		}
	}
	return out
}

func (v *visitor) ssoCookie(t *testing.T) *http.Cookie {
	t.Helper()
	api, _ := url.Parse(v.h.api + "/")
	for _, c := range v.client.Jar.Cookies(api) {
		if strings.HasPrefix(c.Name, "sso-") {
			return c
		}
	}
	return nil
}

func TestOIDCSingleSignOn(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	store := newRP(t, w, clientSpec("Storefront", confidentialKind, "https://app.example.com/callback"))
	forum := newRP(t, w, clientSpec("Forum", publicKind, "https://forum.example.com/callback"))
	strict := newRP(t, w, adminv1.OidcClient_builder{
		DisplayName: proto.String("Billing"), Kind: publicKind.Enum(), RedirectUris: []string{"https://billing.example.com/callback"}, AlwaysReauthenticate: proto.Bool(true),
	}.Build())
	v := h.visitor()

	_, done := v.hostedSignIn(t, w, store.issuer, store.params("openid email"))
	response := authResponse(t, done)
	if response.Get("state") != "st4te" || response.Get("iss") != store.issuer || !strings.HasPrefix(response.Get("code"), "ea_ac_") {
		t.Fatalf("unexpected authorization response %v", response)
	}
	cookie := v.ssoCookie(t)
	if cookie == nil || cookie.Name != "sso-"+strings.ReplaceAll(mustID(t, w.project).String(), "-", "") {
		t.Fatalf("no browser session cookie: %v", cookie)
	}
	first := verifyIDToken(t, h, store.issuer, store.exchange(t, response.Get("code"))["id_token"].(string))
	if first["acr"] != "aal1" || first["nonce"] != "n0nce" || first["email"] != "user@example.com" || first["sid"] == nil || first["auth_time"] == nil {
		t.Fatalf("unexpected ID token claims %v", first)
	}
	if amr, _ := first["amr"].([]any); len(amr) != 1 || amr[0] != "email" {
		t.Fatalf("unexpected amr %v", first["amr"])
	}

	h.clock.Advance(2 * time.Minute)
	got := v.silent(t, forum, forum.params("openid"))
	if got.Get("state") != "st4te" || got.Get("iss") != forum.issuer {
		t.Fatalf("unexpected silent response %v", got)
	}
	second := verifyIDToken(t, h, forum.issuer, forum.exchange(t, got.Get("code"))["id_token"].(string))
	if second["sub"] != first["sub"] || second["auth_time"] != first["auth_time"] || second["sid"] == first["sid"] || second["aud"] != forum.client.GetClientId() {
		t.Fatalf("the second client's ID token %v does not carry the first sign-in %v", second, first)
	}
	a, b := h.sessionRow(t, w.project, first["sid"].(string)), h.sessionRow(t, w.project, second["sid"].(string))
	if a.BrowserSessionID == nil || b.BrowserSessionID == nil || *a.BrowserSessionID != *b.BrowserSessionID {
		t.Fatalf("the sessions do not record one browser session: %v %v", a.BrowserSessionID, b.BrowserSessionID)
	}
	v.silent(t, forum, with(forum.params("openid"), "prompt", "none"))
	v.silent(t, forum, with(forum.params("openid"), "max_age", "3600"))

	for name, tc := range map[string]struct {
		visitor *visitor
		params  url.Values
	}{
		"another browser":       {visitor: h.visitor(), params: with(forum.params("openid"), "prompt", "none")},
		"always reauthenticate": {visitor: v, params: with(strict.params("openid"), "prompt", "none")},
		"max_age not met":       {visitor: v, params: with(with(forum.params("openid"), "prompt", "none"), "max_age", "60")},
	} {
		resp, _ := tc.visitor.authorize(forum.issuer, tc.params)
		location, _ := url.Parse(resp.Header.Get("Location"))
		q := location.Query()
		if resp.StatusCode != http.StatusFound || q.Get("error") != "login_required" || q.Get("error_reason") != "OIDC_LOGIN_REQUIRED" || q.Get("iss") != forum.issuer || q.Get("state") != "st4te" {
			t.Errorf("%s: got %d %q, want login_required", name, resp.StatusCode, resp.Header.Get("Location"))
		}
	}

	for name, params := range map[string]url.Values{
		"prompt=login":          with(forum.params("openid"), "prompt", "login"),
		"max_age not met":       with(forum.params("openid"), "max_age", "60"),
		"acr_values=aal2":       with(forum.params("openid"), "acr_values", "aal2"),
		"always reauthenticate": strict.params("openid"),
	} {
		login := v.hosted(t, forum.issuer, params)
		got, err := v.logins.GetLogin(h.ctx, hostedv1.GetLoginRequest_builder{Name: proto.String(login)}.Build())
		if err != nil {
			t.Fatal(err)
		}
		l := got.GetLogin()
		wantStepUp := name == "acr_values=aal2" || name == "always reauthenticate"
		if l.GetLoginHint() != "user@example.com" || l.GetFlow().GetStep() != emailauthnv1.FlowStep_FLOW_STEP_IDENTIFY || l.GetStepUp() != wantStepUp {
			t.Errorf("%s: the reauthentication login is not prefilled with the signed-in user: %v", name, l)
		}
	}
	login := v.hosted(t, forum.issuer, with(forum.params("openid"), "prompt", "login"))
	h.clock.Advance(time.Minute)
	again := verifyIDToken(t, h, forum.issuer, forum.exchange(t, authResponse(t, v.finish(t, w, login)).Get("code"))["id_token"].(string))
	if again["sub"] != first["sub"] || again["auth_time"].(float64) <= first["auth_time"].(float64) {
		t.Fatalf("prompt=login did not refresh auth_time: %v then %v", first["auth_time"], again["auth_time"])
	}
	refreshed := verifyIDToken(t, h, store.issuer, store.exchange(t, v.silent(t, store, store.params("openid")).Get("code"))["id_token"].(string))
	if refreshed["auth_time"] != again["auth_time"] {
		t.Fatalf("the browser session kept the old auth_time: %v, want %v", refreshed["auth_time"], again["auth_time"])
	}

	login = v.hosted(t, forum.issuer, with(forum.params("openid"), "login_hint", "other@example.com"))
	got2, err := v.logins.GetLogin(h.ctx, hostedv1.GetLoginRequest_builder{Name: proto.String(login)}.Build())
	if err != nil || got2.GetLogin().GetLoginHint() != "other@example.com" || got2.GetLogin().GetFlow().GetStep() != emailauthnv1.FlowStep_FLOW_STEP_IDENTIFY {
		t.Fatalf("a login_hint naming another address was not left to the user: %v (%v)", got2.GetLogin(), err)
	}
}

func TestOIDCAccessRule(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	secret := w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET)
	groups := h.groups(secret)
	admins, err := groups.CreateGroup(h.ctx, emailauthnv1.CreateGroupRequest_builder{Group: emailauthnv1.Group_builder{DisplayName: proto.String("admins")}.Build()}.Build())
	if err != nil {
		t.Fatal(err)
	}
	user, err := h.sdk(secret, "").users.CreateUser(h.ctx, emailauthnv1.CreateUserRequest_builder{
		User: &emailauthnv1.User{}, Email: proto.String("user@example.com"), EmailVerified: proto.Bool(true),
	}.Build())
	if err != nil {
		t.Fatal(err)
	}
	console := newRP(t, w, adminv1.OidcClient_builder{
		DisplayName: proto.String("Console"), Kind: confidentialKind.Enum(), RedirectUris: []string{"https://console.example.com/callback"},
		AllowedGroups: []string{admins.GetGroup().GetName()},
	}.Build())
	open := newRP(t, w, clientSpec("Storefront", publicKind, "https://app.example.com/callback"))

	since := h.newestEvent()
	v := h.visitor()
	_, done := v.hostedSignIn(t, w, console.issuer, console.params("openid offline_access"))
	denied := authResponse(t, done)
	if denied.Get("error") != "access_denied" || denied.Get("error_reason") != "OIDC_ACCESS_DENIED" || denied.Get("code") != "" || done.GetLogin().GetErrorMessage() == "" {
		t.Fatalf("a user outside the allowed groups was not refused: %v %v", denied, done.GetLogin())
	}
	if events := eventsOf(h, since, "oidc.access_denied"); len(events) != 1 || events[0].OidcClientID != console.client.GetClientId() || events[0].UserID == nil {
		t.Fatalf("unexpected oidc.access_denied events %v", events)
	}
	v.silent(t, open, open.params("openid"))
	resp, _ := v.authorize(console.issuer, console.params("openid"))
	if location, _ := url.Parse(resp.Header.Get("Location")); location == nil || location.Query().Get("error") != "access_denied" {
		t.Fatalf("the browser session admitted a refused user: %q", resp.Header.Get("Location"))
	}

	if _, err := groups.AddGroupMembers(h.ctx, emailauthnv1.AddGroupMembersRequest_builder{Group: proto.String(admins.GetGroup().GetName()), Users: []string{user.GetUser().GetName()}}.Build()); err != nil {
		t.Fatal(err)
	}
	tokens := console.exchange(t, v.silent(t, console, console.params("openid offline_access")).Get("code"))
	if status, body := console.refresh(t, tokens["refresh_token"].(string)); status != http.StatusOK {
		t.Fatalf("a member's refresh got %d %v", status, body)
	} else {
		tokens = body
	}
	if _, err := groups.RemoveGroupMembers(h.ctx, emailauthnv1.RemoveGroupMembersRequest_builder{Group: proto.String(admins.GetGroup().GetName()), Users: []string{user.GetUser().GetName()}}.Build()); err != nil {
		t.Fatal(err)
	}
	if status, body := console.refresh(t, tokens["refresh_token"].(string)); status != http.StatusBadRequest || body["error"] != "invalid_grant" || body["error_reason"] != "OIDC_ACCESS_DENIED" {
		t.Fatalf("a removed member's refresh got %d %v", status, body)
	}
}

var hiddenField = regexp.MustCompile(`<input type="hidden" name="([^"]+)" value="([^"]*)">`)

func formPost(t *testing.T, resp *http.Response, body, action string) url.Values {
	t.Helper()
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/html") || !strings.Contains(resp.Header.Get("Content-Security-Policy"), "script-src 'sha256-") ||
		!strings.Contains(body, `action="`+action+`"`) {
		t.Fatalf("not a form_post page: %d %v %s", resp.StatusCode, resp.Header, body)
	}
	out := url.Values{}
	for _, m := range hiddenField.FindAllStringSubmatch(body, -1) {
		out.Set(m[1], html.UnescapeString(m[2]))
	}
	return out
}

func TestOIDCFormPost(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	app := newRP(t, w, clientSpec("Storefront", publicKind, "https://app.example.com/callback"))
	v := h.visitor()
	params := with(app.params("openid"), "response_mode", "form_post")

	_, done := v.hostedSignIn(t, w, app.issuer, params)
	c := done.GetCompletion()
	if c.GetFormAction() != app.redirect || c.GetRedirectUri() != "" || done.GetAuthorizationUri() != "" {
		t.Fatalf("unexpected form_post completion %v", done)
	}
	fields := authResponse(t, done)
	if fields.Get("state") != "st4te" || fields.Get("iss") != app.issuer || fields.Get("code") == "" || len(c.GetFormFields()) != 3 {
		t.Fatalf("unexpected form fields %v", c.GetFormFields())
	}
	app.exchange(t, fields.Get("code"))

	resp, body := v.authorize(app.issuer, params)
	silent := formPost(t, resp, body, app.redirect)
	if silent.Get("state") != "st4te" || silent.Get("iss") != app.issuer || silent.Get("code") == "" {
		t.Fatalf("unexpected silent form_post fields %v", silent)
	}
	app.exchange(t, silent.Get("code"))

	resp, body = h.visitor().authorize(app.issuer, with(params, "prompt", "none"))
	if failed := formPost(t, resp, body, app.redirect); failed.Get("error") != "login_required" || failed.Get("error_reason") != "OIDC_LOGIN_REQUIRED" || failed.Get("state") != "st4te" {
		t.Fatalf("unexpected form_post error fields %v", failed)
	}

	object := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none"}`)) + "." + base64.RawURLEncoding.EncodeToString([]byte(`{"response_mode":"form_post","state":"inside"}`)) + "."
	request := app.params("openid")
	request.Del("state")
	request.Set("request", object)
	resp, body = h.visitor().authorize(app.issuer, request)
	if failed := formPost(t, resp, body, app.redirect); failed.Get("error") != "request_not_supported" || failed.Get("state") != "inside" || failed.Get("iss") != app.issuer {
		t.Fatalf("a refused request object did not answer in its own response mode: %v", failed)
	}
}

func TestOIDCLogout(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	app := newRP(t, w, adminv1.OidcClient_builder{
		DisplayName: proto.String("Storefront"), Kind: confidentialKind.Enum(), RedirectUris: []string{"https://app.example.com/callback"},
		PostLogoutRedirectUris: []string{"https://app.example.com/signed-out"},
	}.Build())
	other := newRP(t, w, clientSpec("Forum", publicKind, "https://forum.example.com/callback"))
	const signedOut = "https://app.example.com/signed-out"
	logout := func(v *visitor, params url.Values) (*http.Response, string) {
		t.Helper()
		resp, err := v.client.Get(app.issuer + "/logout?" + params.Encode())
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		return resp, string(body)
	}
	signIn := func(v *visitor) map[string]any {
		t.Helper()
		_, done := v.hostedSignIn(t, w, app.issuer, app.params("openid offline_access"))
		return app.exchange(t, authResponse(t, done).Get("code"))
	}
	signedIn := func(v *visitor) bool {
		t.Helper()
		resp, _ := v.authorize(other.issuer, with(other.params("openid"), "prompt", "none"))
		location, _ := url.Parse(resp.Header.Get("Location"))
		return location != nil && location.Query().Get("code") != ""
	}

	v := h.visitor()
	tokens := signIn(v)
	idToken := tokens["id_token"].(string)
	h.clock.Advance(2 * time.Hour)
	since := h.newestEvent()
	resp, body := logout(v, url.Values{"id_token_hint": {idToken}, "post_logout_redirect_uri": {signedOut}, "state": {"bye"}})
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != signedOut+"?state=bye" {
		t.Fatalf("logout with a hint got %d %q %s", resp.StatusCode, resp.Header.Get("Location"), body)
	}
	if v.ssoCookie(t) != nil || signedIn(v) {
		t.Fatal("the browser session outlived the logout")
	}
	sid := jwtPart(t, idToken, 1)["sid"].(string)
	if session := h.sessionRow(t, w.project, sid); session.RevokedAt == nil || session.RevokeCause == nil || *session.RevokeCause != "logout" {
		t.Fatalf("the client's session was not revoked by the logout: %+v", session)
	}
	if status, body := app.refresh(t, tokens["refresh_token"].(string)); status != http.StatusBadRequest {
		t.Fatalf("a logged-out refresh token got %d %v", status, body)
	}
	if events := eventsOf(h, since, "oidc.logout"); len(events) != 1 || events[0].OidcClientID != app.client.GetClientId() || events[0].UserID == nil {
		t.Fatalf("unexpected oidc.logout events %v", events)
	}

	v = h.visitor()
	signIn(v)
	resp, _ = logout(v, url.Values{"client_id": {app.client.GetClientId()}, "post_logout_redirect_uri": {signedOut}, "state": {"s2"}})
	location, _ := url.Parse(resp.Header.Get("Location"))
	if resp.StatusCode != http.StatusFound || location.Path != "/auth/logout" || location.Query().Get("logout") == "" {
		t.Fatalf("a logout without a hint was not sent to confirmation: %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	name := "logouts/" + location.Query().Get("logout")
	got, err := v.logins.GetLogout(h.ctx, hostedv1.GetLogoutRequest_builder{Name: proto.String(name)}.Build())
	if err != nil || got.GetLogout().GetClientName() != "Storefront" || got.GetLogout().GetProjectConfig().GetProductName() != "Storefront" || got.GetLogout().GetName() != name {
		t.Fatalf("unexpected logout %v (%v)", got, err)
	}
	stranger := h.visitor()
	_, err = stranger.logins.GetLogout(h.ctx, hostedv1.GetLogoutRequest_builder{Name: proto.String(name)}.Build())
	wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	_, err = stranger.logins.ConfirmLogout(h.ctx, hostedv1.ConfirmLogoutRequest_builder{Name: proto.String(name), Confirm: proto.Bool(true)}.Build())
	wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	declined, err := v.logins.ConfirmLogout(h.ctx, hostedv1.ConfirmLogoutRequest_builder{Name: proto.String(name), Confirm: proto.Bool(false)}.Build())
	if err != nil || declined.GetRedirectUri() != "" || !signedIn(v) {
		t.Fatalf("declining ended the browser session or returned %v (%v)", declined, err)
	}
	_, err = v.logins.ConfirmLogout(h.ctx, hostedv1.ConfirmLogoutRequest_builder{Name: proto.String(name), Confirm: proto.Bool(true)}.Build())
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_COMPLETED)
	resp, _ = logout(v, url.Values{"client_id": {app.client.GetClientId()}, "post_logout_redirect_uri": {signedOut}, "state": {"s3"}})
	location, _ = url.Parse(resp.Header.Get("Location"))
	confirmed, err := v.logins.ConfirmLogout(h.ctx, hostedv1.ConfirmLogoutRequest_builder{Name: proto.String("logouts/" + location.Query().Get("logout")), Confirm: proto.Bool(true)}.Build())
	if err != nil || confirmed.GetRedirectUri() != signedOut+"?state=s3" || signedIn(v) || v.ssoCookie(t) != nil {
		t.Fatalf("confirming did not end the browser session: %v (%v)", confirmed, err)
	}

	v = h.visitor()
	tokens = signIn(v)
	for name, tc := range map[string]struct {
		params url.Values
		reason string
	}{
		"unregistered return":        {params: url.Values{"id_token_hint": {tokens["id_token"].(string)}, "post_logout_redirect_uri": {"https://evil.example/out"}}, reason: "OIDC_POST_LOGOUT_URI_MISMATCH"},
		"return without a client":    {params: url.Values{"post_logout_redirect_uri": {signedOut}}, reason: "OIDC_POST_LOGOUT_URI_MISMATCH"},
		"hint for another client":    {params: url.Values{"id_token_hint": {tokens["id_token"].(string)}, "client_id": {other.client.GetClientId()}}, reason: "OIDC_ID_TOKEN_HINT_INVALID"},
		"changed hint with a return": {params: url.Values{"id_token_hint": {tokens["id_token"].(string) + "x"}, "post_logout_redirect_uri": {signedOut}}, reason: "OIDC_ID_TOKEN_HINT_INVALID"},
		"a repeated state":           {params: url.Values{"client_id": {app.client.GetClientId()}, "state": {"a", "b"}}, reason: "state is repeated"},
	} {
		resp, body := logout(v, tc.params)
		if resp.StatusCode != http.StatusBadRequest || resp.Header.Get("Location") != "" || !strings.Contains(body, tc.reason) || !strings.Contains(body, "This sign-out link does not work") ||
			strings.Contains(strings.ToLower(body), "emailauthn") {
			t.Errorf("%s: got %d %q %s", name, resp.StatusCode, resp.Header.Get("Location"), body)
		}
	}
	if !signedIn(v) {
		t.Fatal("a refused logout ended the browser session")
	}
	resp, body = logout(v, url.Values{"id_token_hint": {tokens["id_token"].(string)}})
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "You are signed out") || signedIn(v) {
		t.Fatalf("a hinted logout without a return got %d %s", resp.StatusCode, body)
	}
	resp, _ = logout(h.visitor(), url.Values{"id_token_hint": {"not.a.token"}})
	if location, _ := url.Parse(resp.Header.Get("Location")); resp.StatusCode != http.StatusFound || location.Path != "/auth/logout" {
		t.Fatalf("an invalid hint was not sent to confirmation: %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	lure := "Your account was suspended. Call +1-555-0100. Ref"
	resp, body = logout(h.visitor(), url.Values{lure: {"1", strings.Repeat("x", 5000)}})
	if location, _ := url.Parse(resp.Header.Get("Location")); resp.StatusCode != http.StatusFound || location.Path != "/auth/logout" || strings.Contains(body, "555-0100") {
		t.Fatalf("an unknown parameter was not ignored: %d %q %s", resp.StatusCode, resp.Header.Get("Location"), body)
	}
}

func TestOIDCRevocationAndIntrospection(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	resource := newRP(t, w, adminv1.OidcClient_builder{
		DisplayName: proto.String("API"), Kind: confidentialKind.Enum(), RedirectUris: []string{"https://api.example.com/callback"}, IntrospectionAllowed: proto.Bool(true),
	}.Build())
	store := newRP(t, w, clientSpec("Storefront", confidentialKind, "https://app.example.com/callback"))
	mobile := newRP(t, w, clientSpec("Mobile", publicKind, "https://m.example.com/callback"))
	v := h.visitor()
	_, done := v.hostedSignIn(t, w, store.issuer, store.params("openid email offline_access"))
	storeTokens := store.exchange(t, authResponse(t, done).Get("code"))
	mobileTokens := mobile.exchange(t, v.silent(t, mobile, mobile.params("openid offline_access")).Get("code"))

	if status, header, body := store.post(t, "introspect", url.Values{"token": {storeTokens["access_token"].(string)}}, true); status != http.StatusForbidden ||
		body["error"] != "unauthorized_client" || body["error_reason"] != "OIDC_INTROSPECTION_NOT_ALLOWED" || header.Get("WWW-Authenticate") != "" {
		t.Fatalf("a client without introspection got %d %v", status, body)
	}
	if status, header, body := (&rp{h: h, issuer: resource.issuer, client: resource.client, secret: "ea_cs_wrong"}).post(t, "introspect", url.Values{"token": {"x"}}, true); status != http.StatusUnauthorized ||
		header.Get("WWW-Authenticate") != `Basic realm="OpenID Connect"` || body["error"] != "invalid_client" {
		t.Fatalf("a wrong secret at introspection got %d %v %v", status, header, body)
	}
	introspect := func(token string) map[string]any {
		t.Helper()
		status, _, body := resource.post(t, "introspect", url.Values{"token": {token}}, true)
		if status != http.StatusOK {
			t.Fatalf("introspection got %d %v", status, body)
		}
		return body
	}
	access := introspect(storeTokens["access_token"].(string))
	if access["active"] != true || access["client_id"] != store.client.GetClientId() || access["scope"] != "openid email offline_access" || access["token_type"] != "Bearer" || access["sub"] == nil {
		t.Fatalf("unexpected access token introspection %v", access)
	}
	if aud, _ := access["aud"].([]any); len(aud) != 2 || aud[1] != store.client.GetClientId() {
		t.Fatalf("an OIDC access token's audience is %v, want the project and the client", access["aud"])
	}
	for name, tc := range map[string]struct {
		token  string
		active bool
	}{
		"another client's refresh token": {token: storeTokens["refresh_token"].(string)},
		"garbage":                        {token: "ea_rt_garbage"},
		"an ID token":                    {token: storeTokens["id_token"].(string)},
	} {
		if got := introspect(tc.token); got["active"] != tc.active {
			t.Errorf("%s: introspection answered %v", name, got)
		}
	}
	resourceTokens := resource.exchange(t, v.silent(t, resource, resource.params("openid offline_access")).Get("code"))
	own := introspect(resourceTokens["refresh_token"].(string))
	if own["active"] != true || own["token_type"] != "refresh_token" || own["client_id"] != resource.client.GetClientId() {
		t.Fatalf("unexpected refresh token introspection %v", own)
	}
	if status, _ := resource.refresh(t, resourceTokens["refresh_token"].(string)); status != http.StatusOK {
		t.Fatal("introspection spent the refresh token")
	}

	revoke := func(c *rp, token string) {
		t.Helper()
		if status, _, body := c.post(t, "revoke", url.Values{"token": {token}}, true); status != http.StatusOK {
			t.Fatalf("revocation got %d %v", status, body)
		}
	}
	revoke(resource, storeTokens["refresh_token"].(string))
	if status, body := store.refresh(t, storeTokens["refresh_token"].(string)); status != http.StatusOK {
		t.Fatalf("another client revoked the store's refresh token: %d %v", status, body)
	} else {
		storeTokens = body
	}
	revoke(store, storeTokens["access_token"].(string))
	if status, _ := h.userinfo(store.issuer+"/userinfo", storeTokens["access_token"].(string)); status != http.StatusOK {
		t.Fatal("revoking an access token had an effect")
	}
	revoke(store, storeTokens["refresh_token"].(string))
	if status, body := store.refresh(t, storeTokens["refresh_token"].(string)); status != http.StatusBadRequest || body["error"] != "invalid_grant" {
		t.Fatalf("a revoked refresh token got %d %v", status, body)
	}
	if got := introspect(storeTokens["access_token"].(string)); got["active"] != false {
		t.Fatalf("an access token of a revoked session introspected as %v", got)
	}
	revoke(mobile, mobileTokens["refresh_token"].(string))
	if status, _ := mobile.refresh(t, mobileTokens["refresh_token"].(string)); status != http.StatusBadRequest {
		t.Fatal("a public client could not revoke its own refresh token")
	}
}

func TestOIDCES256(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	project := mustID(t, w.project)
	if err := h.db.Tx(h.ctx, func(q *sqlc.Queries) error {
		_, err := h.app.Identities.RotateSigningKey(h.ctx, q, project, signing.ES256, 10*time.Minute)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	h.app.Identities.ForgetKeys(project)
	h.clock.Advance(6 * time.Minute)
	app := newRP(t, w, clientSpec("Storefront", publicKind, "https://app.example.com/callback"))
	var discovery struct {
		Algorithms []string `json:"id_token_signing_alg_values_supported"`
	}
	if err := json.Unmarshal(h.get(app.issuer+"/.well-known/openid-configuration"), &discovery); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(discovery.Algorithms, []string{"RS256", "ES256", "EdDSA"}) {
		t.Fatalf("discovery lists %v, want every algorithm a project can sign with", discovery.Algorithms)
	}
	_, done := h.visitor().hostedSignIn(t, w, app.issuer, app.params("openid email"))
	tokens := app.exchange(t, authResponse(t, done).Get("code"))
	idHeader, accessHeader := jwtPart(t, tokens["id_token"].(string), 0), jwtPart(t, tokens["access_token"].(string), 0)
	if idHeader["alg"] != "ES256" || idHeader["typ"] != "JWT" || accessHeader["alg"] != "ES256" || accessHeader["typ"] != "at+jwt" {
		t.Fatalf("unexpected headers %v %v", idHeader, accessHeader)
	}
	verifyIDToken(t, h, app.issuer, tokens["id_token"].(string))
	if status, _ := h.userinfo(app.issuer+"/userinfo", tokens["access_token"].(string)); status != http.StatusOK {
		t.Fatal("userinfo refused the ES256 access token")
	}
	if status, _ := h.userinfo(app.issuer+"/userinfo", tokens["id_token"].(string)); status != http.StatusUnauthorized {
		t.Fatal("userinfo accepted an ID token as an access token")
	}
}

func TestOIDCFailures(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	app := newRP(t, w, clientSpec("Storefront", confidentialKind, "https://app.example.com/callback"))
	var discovery map[string]any
	if err := json.Unmarshal(h.get(app.issuer+"/.well-known/openid-configuration"), &discovery); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"end_session_endpoint", "revocation_endpoint", "introspection_endpoint"} {
		if !strings.HasPrefix(discovery[key].(string), app.issuer+"/") {
			t.Errorf("discovery's %s is %v", key, discovery[key])
		}
	}
	if discovery["authorization_response_iss_parameter_supported"] != true || !strings.Contains(string(mustJSON(t, discovery["response_modes_supported"])), "form_post") {
		t.Errorf("unexpected discovery document %v", discovery)
	}

	v := h.visitor()
	since := h.newestEvent()
	resp, body := v.authorize(app.issuer, with(app.params("openid"), "client_id", uuid.NewV7().String()))
	if resp.StatusCode != http.StatusBadRequest || resp.Header.Get("Location") != "" || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/html") ||
		!strings.Contains(body, "OIDC_CLIENT_UNKNOWN") || !strings.Contains(body, "Storefront") || !strings.Contains(resp.Header.Get("Content-Security-Policy"), "default-src 'none'") ||
		strings.Contains(strings.ToLower(body), "emailauthn") {
		t.Fatalf("an unknown client got %d %v %s", resp.StatusCode, resp.Header, body)
	}
	if events := eventsOf(h, since, "oidc.authorize_failed"); len(events) != 0 {
		t.Fatalf("an unknown client was logged: %v", events)
	}
	resp, body = v.authorize(app.issuer, with(app.params("openid"), "redirect_uri", "https://evil.example/cb"))
	if resp.StatusCode != http.StatusBadRequest || resp.Header.Get("Location") != "" || !strings.Contains(body, "OIDC_REDIRECT_URI_MISMATCH") {
		t.Fatalf("an unregistered redirect_uri got %d %s", resp.StatusCode, body)
	}
	if events := eventsOf(h, since, "oidc.authorize_failed"); len(events) != 1 || events[0].Reason != "oidc_redirect_uri_mismatch" || events[0].OidcClientID != app.client.GetClientId() || events[0].Outcome != "failure" {
		t.Fatalf("unexpected oidc.authorize_failed events %v", events)
	}
	for name, tc := range map[string]struct {
		params    url.Values
		wantError string
		reason    string
	}{
		"implicit flow":         {params: with(app.params("openid"), "response_type", "token"), wantError: "unsupported_response_type", reason: "OIDC_RESPONSE_TYPE_UNSUPPORTED"},
		"fragment mode":         {params: with(app.params("openid"), "response_mode", "fragment"), wantError: "invalid_request", reason: "OIDC_RESPONSE_MODE_UNSUPPORTED"},
		"no openid":             {params: with(app.params("openid"), "scope", "email"), wantError: "invalid_scope", reason: "OIDC_SCOPE_INVALID"},
		"plain PKCE":            {params: with(app.params("openid"), "code_challenge_method", "plain"), wantError: "invalid_request", reason: "OIDC_PKCE_REQUIRED"},
		"prompt none and login": {params: with(app.params("openid"), "prompt", "none login"), wantError: "invalid_request", reason: "INVALID_ARGUMENT"},
		"negative max_age":      {params: with(app.params("openid"), "max_age", "-1"), wantError: "invalid_request", reason: "INVALID_ARGUMENT"},
		"request object":        {params: with(app.params("openid"), "request", "eyJ"), wantError: "request_not_supported", reason: "INVALID_ARGUMENT"},
	} {
		resp, _ := v.authorize(app.issuer, tc.params)
		location, _ := url.Parse(resp.Header.Get("Location"))
		q := location.Query()
		if resp.StatusCode != http.StatusFound || q.Get("error") != tc.wantError || q.Get("error_reason") != tc.reason || q.Get("iss") != app.issuer || q.Get("state") != "st4te" {
			t.Errorf("%s: got %d %q", name, resp.StatusCode, resp.Header.Get("Location"))
		}
	}

	posted, err := v.client.PostForm(app.issuer+"/authorize", app.params("openid"))
	if err != nil {
		t.Fatal(err)
	}
	posted.Body.Close()
	if location, _ := url.Parse(posted.Header.Get("Location")); posted.StatusCode != http.StatusFound || location.Path != "/auth/login" {
		t.Fatalf("a POSTed authorization request got %d %q", posted.StatusCode, posted.Header.Get("Location"))
	}

	since = h.newestEvent()
	status, _, failed := (&rp{h: h, issuer: app.issuer, client: app.client, secret: "ea_cs_wrong"}).post(t, "token", url.Values{"grant_type": {"authorization_code"}, "code": {"x"}}, true)
	if status != http.StatusUnauthorized || failed["error_reason"] != "OIDC_CLIENT_AUTH_FAILED" {
		t.Fatalf("a wrong secret got %d %v", status, failed)
	}
	status, _, failed = app.post(t, "token", url.Values{"grant_type": {"authorization_code"}, "code": {"ea_ac_unknown"}, "redirect_uri": {app.redirect}}, true)
	if status != http.StatusBadRequest || failed["error"] != "invalid_grant" || failed["error_reason"] != "OIDC_CODE_INVALID" {
		t.Fatalf("an unknown code got %d %v", status, failed)
	}
	h.tokenRequest(app.issuer, url.Values{"grant_type": {"authorization_code"}, "code": {"x"}, "client_id": {uuid.NewV7().String()}}, "", "")
	events := eventsOf(h, since, "oidc.token_failed")
	if len(events) != 2 || events[0].Reason == events[1].Reason {
		t.Fatalf("unexpected oidc.token_failed events %v", events)
	}
	for _, e := range events {
		if e.OidcClientID != app.client.GetClientId() || e.Outcome != "failure" {
			t.Fatalf("unexpected oidc.token_failed event %+v", e)
		}
	}

	_, done := v.hostedSignIn(t, w, app.issuer, app.params("openid offline_access"))
	code := authResponse(t, done).Get("code")
	tokens := app.exchange(t, code)
	status, _, failed = app.post(t, "token", url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {app.redirect}, "code_verifier": {ssoVerifier}}, true)
	if status != http.StatusBadRequest || failed["error_reason"] != "OIDC_CODE_INVALID" {
		t.Fatalf("a replayed code got %d %v", status, failed)
	}
	if status, _ := h.userinfo(app.issuer+"/userinfo", tokens["access_token"].(string)); status != http.StatusUnauthorized {
		t.Fatalf("the first exchange's access token outlived the code's replay: %d", status)
	}
	if status, _ := app.refresh(t, tokens["refresh_token"].(string)); status != http.StatusBadRequest {
		t.Fatalf("the first exchange's refresh token outlived the code's replay: %d", status)
	}
	if session := h.sessionRow(t, w.project, jwtPart(t, tokens["id_token"].(string), 1)["sid"].(string)); session.RevokeCause == nil || *session.RevokeCause != "reuse_detected" {
		t.Fatalf("the replay revoked with %v", session.RevokeCause)
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestCreateUserInvitation(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	newRP(t, w, clientSpec("Storefront", confidentialKind, "https://app.example.com/callback"))
	users := h.sdk(w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET), "").users
	create := func(email string, invite bool, uri string) (*emailauthnv1.CreateUserResponse, error) {
		return users.CreateUser(h.ctx, emailauthnv1.CreateUserRequest_builder{
			User: &emailauthnv1.User{}, Email: proto.String(email), SendInvitation: proto.Bool(invite), InvitationUri: proto.String(uri),
		}.Build())
	}
	if _, err := create("ada@example.com", true, "https://app.example.com/welcome?from=invite"); err != nil {
		t.Fatal(err)
	}
	email := w.latestEmail(w.project)
	link, err := url.Parse(email.GetLink())
	if err != nil || link.Host != "app.example.com" || link.Path != "/welcome" || link.Query().Get("login_hint") != "ada@example.com" || link.Query().Get("from") != "invite" ||
		email.GetTo() != "ada@example.com" {
		t.Fatalf("the invitation links to %q for %v", email.GetLink(), email.GetTo())
	}
	for _, uri := range []string{"https://evil.example/welcome", "https://app.example.com:8443/welcome", "http://app.example.com/welcome"} {
		_, err := create("bob@example.com", true, uri)
		wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVITATION_URI_NOT_ALLOWED)
	}
	_, err = create("bob@example.com", true, "")
	wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
	if _, err := create("bob@example.com", false, ""); err != nil {
		t.Fatalf("a refused invitation created the user: %v", err)
	}
	if _, err := projectUsers(w.owner.rpc()).CreateProjectUser(h.ctx, adminv1.CreateProjectUserRequest_builder{
		Parent: proto.String(w.project),
		Request: emailauthnv1.CreateUserRequest_builder{
			User: &emailauthnv1.User{}, Email: proto.String("cy@example.com"), SendInvitation: proto.Bool(true), InvitationUri: proto.String("https://app.example.com/welcome"),
		}.Build(),
	}.Build()); err != nil {
		t.Fatal(err)
	}
	if email := w.latestEmail(w.project); email.GetTo() != "cy@example.com" || !strings.HasPrefix(email.GetLink(), "https://app.example.com/welcome?") {
		t.Fatalf("the management API's invitation went to %v, linking %q", email.GetTo(), email.GetLink())
	}
}
