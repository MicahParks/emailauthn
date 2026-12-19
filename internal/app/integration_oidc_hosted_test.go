//go:build integration

package app_test

import (
	"html"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	hostedv1 "github.com/MicahParks/emailauthn/gen/emailauthn/hosted/v1"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/internal/credential/totp"
	"github.com/MicahParks/emailauthn/internal/postgres"
)

func (v *visitor) firstFactor(t *testing.T, w workspace, login, email string) *hostedv1.AdvanceLoginResponse {
	t.Helper()
	identified, err := v.advance(login, identifyInput(email))
	if err != nil {
		t.Fatal(err)
	}
	if !identified.GetLogin().GetFlow().HasEmailChallenge() {
		if _, err := v.advance(login, emailauthnv1.FlowInput_builder{SendEmail: &emailauthnv1.SendEmailInput{}}.Build()); err != nil {
			t.Fatal(err)
		}
	}
	done, err := v.advance(login, codeInput(w.latestEmail(w.project).GetCode()))
	if err != nil {
		t.Fatal(err)
	}
	return done
}

func TestOIDCHostedRecoveryCodesHoldTheCode(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	setPolicy(h, mustID(t, w.project), "required", false)
	app := newRP(t, w, clientSpec("Storefront", confidentialKind, "https://app.example.com/callback"))
	showCodes := func(v *visitor, email string) string {
		t.Helper()
		login := v.begin(app.issuer, app.params("openid email"))
		enroll := v.firstFactor(t, w, login, email)
		if enroll.GetLogin().GetFlow().GetStep() != emailauthnv1.FlowStep_FLOW_STEP_ENROLL || enroll.HasCompletion() {
			t.Fatalf("a required second factor did not ask for enrollment: %v", enroll)
		}
		begun, err := v.advance(login, emailauthnv1.FlowInput_builder{BeginTotpEnrollment: &emptypb.Empty{}}.Build())
		if err != nil {
			t.Fatal(err)
		}
		key := decodeTotpSecret(t, begun.GetTotpEnrollment())
		saved, err := v.advance(login, emailauthnv1.FlowInput_builder{ConfirmTotpEnrollment: proto.String(authenticatorCode(h, key, 0))}.Build())
		if err != nil {
			t.Fatal(err)
		}
		if len(saved.GetRecoveryCodes()) != totp.RecoveryCodeCount || saved.GetLogin().GetFlow().GetState() != emailauthnv1.FlowState_FLOW_STATE_COMPLETED ||
			saved.HasCompletion() || saved.GetAuthorizationUri() != "" {
			t.Fatalf("the response carrying recovery codes also claimed the redirect: %v", saved)
		}
		if v.ssoCookie(t) == nil {
			t.Fatal("the completed sign-in did not sign the browser in before the codes were saved")
		}
		return login
	}

	v := h.visitor()
	login := showCodes(v, "user@example.com")
	h.clock.Advance(3 * time.Minute)
	continued, err := v.logins.ContinueLogin(h.ctx, hostedv1.ContinueLoginRequest_builder{Name: proto.String(login)}.Build())
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(continued.GetCompletion().GetRedirectUri())
	if err != nil || !strings.HasPrefix(u.String(), app.redirect+"?") || u.Query().Get("code") == "" {
		t.Fatalf("ContinueLogin did not hand over the code: %v", continued)
	}
	tokens := app.exchange(t, u.Query().Get("code"))
	if claims := verifyIDToken(t, h, app.issuer, tokens["id_token"].(string)); claims["acr"] != "aal2" {
		t.Fatalf("the ID token after enrollment is %v", claims)
	}
	_, err = v.logins.ContinueLogin(h.ctx, hostedv1.ContinueLoginRequest_builder{Name: proto.String(login)}.Build())
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_COMPLETED)

	late := h.visitor()
	login = showCodes(late, "late@example.com")
	h.clock.Advance(10*time.Minute + time.Second)
	_, err = late.logins.ContinueLogin(h.ctx, hostedv1.ContinueLoginRequest_builder{Name: proto.String(login)}.Build())
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_EXPIRED)
}

func TestOIDCHostedOffersPasskeyEnrollment(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	if err := postgres.Exec(h.ctx, h.db, "UPDATE sign_in_policy SET passkey_enabled = TRUE, passkey_rp_id = 'example.com' WHERE project_id = $1", mustID(t, w.project)); err != nil {
		t.Fatal(err)
	}
	app := newRP(t, w, clientSpec("Storefront", confidentialKind, "https://app.example.com/callback"))
	v := h.visitor()
	login := v.begin(app.issuer, app.params("openid"))
	offered := v.firstFactor(t, w, login, "user@example.com")
	f := offered.GetLogin().GetFlow()
	if f.GetStep() != emailauthnv1.FlowStep_FLOW_STEP_ENROLL || !f.GetSkippable() || !slices.Equal(f.GetFactors(), []emailauthnv1.AuthFactor{emailauthnv1.AuthFactor_AUTH_FACTOR_PASSKEY}) {
		t.Fatalf("the hosted sign-in did not offer a passkey: %v", f)
	}
	skipped, err := v.advance(login, emailauthnv1.FlowInput_builder{Skip: &emptypb.Empty{}}.Build())
	if err != nil || !skipped.HasCompletion() || skipped.GetCompletion().GetRedirectUri() == "" {
		t.Fatalf("skipping the offer did not complete the login: %v (%v)", skipped, err)
	}
}

func TestOIDCHostedLocale(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	app := newRP(t, w, clientSpec("Storefront", confidentialKind, "https://app.example.com/callback"))
	for name, tc := range map[string]struct {
		uiLocales      string
		acceptLanguage string
		want           string
	}{
		"nothing":                           {want: "en"},
		"one supported tag":                 {uiLocales: "fr", want: "fr"},
		"a region of a supported tag":       {uiLocales: "de-AT", want: "de"},
		"an exact regional tag":             {uiLocales: "pt-BR", want: "pt-BR"},
		"the first supported of several":    {uiLocales: "xx-YY nl ja", want: "nl"},
		"English before a supported tag":    {uiLocales: "en-GB fr", want: "en"},
		"Accept-Language alone":             {acceptLanguage: "es-MX,es;q=0.9,en;q=0.5", want: "es"},
		"Accept-Language by quality":        {acceptLanguage: "xx;q=1, it;q=0.4, ja;q=0.8", want: "ja"},
		"ui_locales before Accept-Language": {uiLocales: "it", acceptLanguage: "fr", want: "it"},
		"unsupported ui_locales falls back": {uiLocales: "xx", acceptLanguage: "de", want: "de"},
		"nothing supported":                 {uiLocales: "xx", acceptLanguage: "yy", want: "en"},
	} {
		v := h.visitor()
		params := app.params("openid")
		if tc.uiLocales != "" {
			params.Set("ui_locales", tc.uiLocales)
		}
		req, err := http.NewRequest(http.MethodGet, app.issuer+"/authorize?"+params.Encode(), nil)
		if err != nil {
			t.Fatal(err)
		}
		if tc.acceptLanguage != "" {
			req.Header.Set("Accept-Language", tc.acceptLanguage)
		}
		resp, err := v.client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		location, err := url.Parse(resp.Header.Get("Location"))
		if err != nil || location.Path != "/auth/login" {
			t.Fatalf("%s: authorize answered %d %q", name, resp.StatusCode, resp.Header.Get("Location"))
		}
		got, err := v.logins.GetLogin(h.ctx, hostedv1.GetLoginRequest_builder{Name: proto.String("logins/" + location.Query().Get("login"))}.Build())
		if err != nil {
			t.Fatal(err)
		}
		if got.GetLogin().GetLocale() != tc.want {
			t.Errorf("%s: the login's locale is %q, want %q", name, got.GetLogin().GetLocale(), tc.want)
		}
	}
}

type acceptLanguage string

func (a acceptLanguage) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("Accept-Language", string(a))
	return http.DefaultTransport.RoundTrip(req)
}

func TestOIDCPagesFollowTheLocale(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	const signedOut = "https://app.example.com/signed-out"
	app := newRP(t, w, adminv1.OidcClient_builder{
		DisplayName: proto.String("Storefront"), Kind: confidentialKind.Enum(), RedirectUris: []string{"https://app.example.com/callback"},
		PostLogoutRedirectUris: []string{signedOut},
	}.Build())
	staff, err := h.groups(w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET)).CreateGroup(h.ctx, emailauthnv1.CreateGroupRequest_builder{Group: emailauthnv1.Group_builder{DisplayName: proto.String("staff")}.Build()}.Build())
	if err != nil {
		t.Fatal(err)
	}
	console := newRP(t, w, adminv1.OidcClient_builder{
		DisplayName: proto.String("Console"), Kind: confidentialKind.Enum(), RedirectUris: []string{"https://console.example.com/callback"},
		AllowedGroups: []string{staff.GetGroup().GetName()},
	}.Build())
	get := func(v *visitor, endpoint string, params url.Values, acceptLanguage string) (*http.Response, string) {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, app.issuer+endpoint+"?"+params.Encode(), nil)
		if err != nil {
			t.Fatal(err)
		}
		if acceptLanguage != "" {
			req.Header.Set("Accept-Language", acceptLanguage)
		}
		resp, err := v.client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		return resp, html.UnescapeString(string(body))
	}

	v := h.visitor()
	_, done := v.hostedSignIn(t, w, app.issuer, with(app.params("openid"), "ui_locales", "fr"))
	idToken := app.exchange(t, authResponse(t, done).Get("code"))["id_token"].(string)
	unknown := with(app.params("openid"), "client_id", "no-such-client")
	for name, tc := range map[string]struct {
		endpoint       string
		params         url.Values
		acceptLanguage string
		status         int
		lang           string
		title          string
	}{
		"an authorize error by ui_locales": {
			endpoint: "/authorize", params: with(unknown, "ui_locales", "de"), acceptLanguage: "fr",
			status: http.StatusBadRequest, lang: "de", title: "Dieser Anmeldelink funktioniert nicht",
		},
		"an authorize error by Accept-Language": {
			endpoint: "/authorize", params: unknown, acceptLanguage: "ja, en;q=0.5",
			status: http.StatusBadRequest, lang: "ja", title: "このログイン用リンクは機能しません",
		},
		"an authorize error in English": {
			endpoint: "/authorize", params: with(unknown, "ui_locales", "xx"),
			status: http.StatusBadRequest, lang: "en", title: "This sign-in link does not work",
		},
		"a silent form_post answer": {
			endpoint: "/authorize", params: with(with(app.params("openid"), "response_mode", "form_post"), "ui_locales", "es"),
			status: http.StatusOK, lang: "es", title: "Continuar",
		},
		"a logout error": {
			endpoint: "/logout", params: url.Values{"post_logout_redirect_uri": {signedOut}, "ui_locales": {"it"}},
			status: http.StatusBadRequest, lang: "it", title: "Questo link di uscita non funziona",
		},
	} {
		resp, body := get(v, tc.endpoint, tc.params, tc.acceptLanguage)
		if resp.StatusCode != tc.status || !strings.Contains(body, `<html lang="`+tc.lang+`">`) || !strings.Contains(body, "<title>"+tc.title+"</title>") ||
			strings.Contains(strings.ToLower(body), "emailauthn") {
			t.Errorf("%s: got %d %s", name, resp.StatusCode, body)
		}
	}
	resp, body := get(v, "/logout", url.Values{"id_token_hint": {idToken}, "ui_locales": {"nl"}}, "de")
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, `<html lang="nl">`) || !strings.Contains(body, "<h1>U bent uitgelogd</h1>") || !strings.Contains(body, "U kunt dit venster sluiten.") {
		t.Errorf("the signed-out page in Dutch: got %d %s", resp.StatusCode, body)
	}

	italian := h.visitor()
	italian.client.Transport = acceptLanguage("it, en;q=0.5")
	for name, tc := range map[string]struct {
		visitor   *visitor
		uiLocales string
		want      string
	}{
		"a logout's ui_locales":                    {visitor: v, uiLocales: "xx pt", want: "pt-BR"},
		"a logout with no language":                {visitor: v, want: "en"},
		"a logout by the browser's language":       {visitor: italian, want: "it"},
		"ui_locales before the browser's language": {visitor: italian, uiLocales: "nl", want: "nl"},
	} {
		params := url.Values{"client_id": {app.client.GetClientId()}}
		if tc.uiLocales != "" {
			params.Set("ui_locales", tc.uiLocales)
		}
		resp, body := get(tc.visitor, "/logout", params, "")
		location, _ := url.Parse(resp.Header.Get("Location"))
		if resp.StatusCode != http.StatusFound || location.Path != "/auth/logout" {
			t.Fatalf("%s: logout answered %d %q %s", name, resp.StatusCode, resp.Header.Get("Location"), body)
		}
		got, err := tc.visitor.logins.GetLogout(h.ctx, hostedv1.GetLogoutRequest_builder{Name: proto.String("logouts/" + location.Query().Get("logout"))}.Build())
		if err != nil || got.GetLogout().GetLocale() != tc.want {
			t.Errorf("%s: the logout's locale is %q, want %q (%v)", name, got.GetLogout().GetLocale(), tc.want, err)
		}
	}

	v = h.visitor()
	_, refused := v.hostedSignIn(t, w, console.issuer, with(console.params("openid"), "ui_locales", "fr"))
	const denied = "Votre compte ne peut pas se connecter à Console. Demandez l'accès à son administrateur."
	if got := refused.GetLogin(); got.GetLocale() != "fr" || got.GetErrorMessage() != denied {
		t.Errorf("a refused login in French says %q in %q", got.GetErrorMessage(), got.GetLocale())
	}

	v = h.visitor()
	login := v.begin(app.issuer, with(app.params("openid"), "ui_locales", "ja"))
	if _, err := v.advance(login, identifyInput("user@example.com")); err != nil {
		t.Fatal(err)
	}
	token := strings.TrimPrefix(w.latestEmail(w.project).GetLink(), h.server.URL+"/auth/verify?token=")
	elsewhere, err := h.visitor().logins.VerifyLoginLink(h.ctx, hostedv1.VerifyLoginLinkRequest_builder{LinkToken: proto.String(token)}.Build())
	if err != nil || !elsewhere.HasApproval() || elsewhere.GetLocale() != "ja" {
		t.Errorf("a link's approval page speaks %q, want ja: %v (%v)", elsewhere.GetLocale(), elsewhere, err)
	}
	own, err := v.logins.VerifyLoginLink(h.ctx, hostedv1.VerifyLoginLinkRequest_builder{LinkToken: proto.String(token)}.Build())
	if err != nil || !own.HasLogin() || own.GetLocale() != "ja" {
		t.Errorf("a link's own browser speaks %q, want ja: %v (%v)", own.GetLocale(), own, err)
	}
}
