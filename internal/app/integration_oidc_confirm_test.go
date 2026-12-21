//go:build integration

package app_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	hostedv1 "github.com/MicahParks/emailauthn/gen/emailauthn/hosted/v1"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/postgres/postgrestest"
)

func (v *visitor) login(t *testing.T, name string) *hostedv1.Login {
	t.Helper()
	got, err := v.logins.GetLogin(v.h.ctx, hostedv1.GetLoginRequest_builder{Name: proto.String(name)}.Build())
	if err != nil {
		t.Fatal(err)
	}
	return got.GetLogin()
}

func (v *visitor) confirm(name string) (*hostedv1.ConfirmLoginResponse, error) {
	return v.logins.ConfirmLogin(v.h.ctx, hostedv1.ConfirmLoginRequest_builder{Name: proto.String(name)}.Build())
}

func (v *visitor) proceed(name string, confirmed bool) (*hostedv1.ContinueLoginResponse, error) {
	return v.logins.ContinueLogin(v.h.ctx, hostedv1.ContinueLoginRequest_builder{Name: proto.String(name), Confirmed: proto.Bool(confirmed)}.Build())
}

func redirected(t *testing.T, c *hostedv1.LoginCompletion, redirect string) url.Values {
	t.Helper()
	u, err := url.Parse(c.GetRedirectUri())
	if err != nil || !strings.HasPrefix(c.GetRedirectUri(), redirect+"?") {
		t.Fatalf("the completion goes to %q, want %q (%v)", c.GetRedirectUri(), redirect, err)
	}
	return u.Query()
}

func (v *visitor) refused(issuer string, params url.Values) url.Values {
	v.h.t.Helper()
	resp, body := v.authorize(issuer, params)
	location, err := url.Parse(resp.Header.Get("Location"))
	if resp.StatusCode != http.StatusFound || err != nil || location.Path == "/auth/login" || location.Query().Get("error") == "" {
		v.h.t.Fatalf("authorize did not refuse: %d %q %s", resp.StatusCode, resp.Header.Get("Location"), body)
	}
	return location.Query()
}

func TestOIDCNativeClientConfirmsSingleSignOn(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	web := newRP(t, w, clientSpec("Storefront", confidentialKind, "https://app.example.com/callback"))
	v := h.visitor()
	_, done := v.hostedSignIn(t, w, web.issuer, web.params("openid email"))
	first := verifyIDToken(t, h, web.issuer, web.exchange(t, authResponse(t, done).Get("code"))["id_token"].(string))
	stranger := h.visitor()

	for name, tc := range map[string]struct {
		kind     adminv1.OidcClientKind
		redirect string
		confirms bool
	}{
		"public with a custom scheme":    {kind: publicKind, redirect: "com.example.app:/callback", confirms: true},
		"public on 127.0.0.1":            {kind: publicKind, redirect: "http://127.0.0.1:8765/callback", confirms: true},
		"public on [::1]":                {kind: publicKind, redirect: "http://[::1]:8765/callback", confirms: true},
		"public on localhost":            {kind: publicKind, redirect: "http://localhost:8765/callback", confirms: true},
		"public on https":                {kind: publicKind, redirect: "https://spa.example.com/callback"},
		"confidential on localhost":      {kind: confidentialKind, redirect: "http://localhost:3000/callback"},
		"confidential on https loopback": {kind: confidentialKind, redirect: "https://localhost:3000/callback"},
	} {
		c := newRP(t, w, clientSpec(name, tc.kind, tc.redirect))
		if !tc.confirms {
			for _, params := range []url.Values{c.params("openid"), with(c.params("openid"), "prompt", "none")} {
				claims := verifyIDToken(t, h, c.issuer, c.exchange(t, v.silent(t, c, params).Get("code"))["id_token"].(string))
				if claims["sub"] != first["sub"] {
					t.Fatalf("%s: the silent login is for %v, want %v", name, claims["sub"], first["sub"])
				}
			}
			continue
		}

		since := h.newestEvent()
		q := v.refused(c.issuer, with(c.params("openid"), "prompt", "none"))
		if q.Get("error") != "interaction_required" || q.Get("error_reason") != "OIDC_LOGIN_REQUIRED" || q.Get("code") != "" || q.Get("state") != "st4te" || q.Get("iss") != c.issuer {
			t.Fatalf("%s: prompt=none answered %v, want interaction_required", name, q)
		}
		if events := eventsOf(h, since, "oidc.authorize_failed"); len(events) != 1 || events[0].OidcClientID != c.client.GetClientId() {
			t.Fatalf("%s: unexpected oidc.authorize_failed events %v", name, events)
		}

		login := v.hosted(t, c.issuer, c.params("openid email"))
		l := v.login(t, login)
		if l.GetConfirmAddress() != "user@example.com" || l.GetConfirmApproval() || l.GetLoginHint() != "" || l.GetClientName() != name ||
			l.GetFlow().GetState() != emailauthnv1.FlowState_FLOW_STATE_ACTIVE || l.GetFlow().GetStep() != emailauthnv1.FlowStep_FLOW_STEP_IDENTIFY {
			t.Fatalf("%s: the login does not ask to confirm the signed-in address: %v", name, l)
		}
		_, err := stranger.confirm(login)
		wantReason(t, err, connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_TOKEN_INVALID)
		_, err = v.proceed(login, true)
		wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_STEP_INVALID)

		confirmed, err := v.confirm(login)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got := redirected(t, confirmed.GetCompletion(), tc.redirect)
		if got.Get("state") != "st4te" || got.Get("iss") != c.issuer || !strings.HasPrefix(got.Get("code"), "ea_ac_") {
			t.Fatalf("%s: unexpected confirmed response %v", name, got)
		}
		claims := verifyIDToken(t, h, c.issuer, c.exchange(t, got.Get("code"))["id_token"].(string))
		if claims["sub"] != first["sub"] || claims["auth_time"] != first["auth_time"] || claims["aud"] != c.client.GetClientId() || claims["email"] != "user@example.com" {
			t.Fatalf("%s: the confirmed login's ID token %v does not carry the first sign-in %v", name, claims, first)
		}
		a, b := h.sessionRow(t, w.project, first["sid"].(string)), h.sessionRow(t, w.project, claims["sid"].(string))
		if b.BrowserSessionID == nil || *a.BrowserSessionID != *b.BrowserSessionID {
			t.Fatalf("%s: the confirmed session is not the browser session's: %v, want %v", name, b.BrowserSessionID, a.BrowserSessionID)
		}

		_, err = v.confirm(login)
		wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_COMPLETED)
		_, err = v.logins.GetLogin(h.ctx, hostedv1.GetLoginRequest_builder{Name: proto.String(login)}.Build())
		wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_COMPLETED)
		_, err = v.advance(login, identifyInput("other@example.com"))
		wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_COMPLETED)
		_, err = v.proceed(login, false)
		wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_COMPLETED)
	}

	native := newRP(t, w, clientSpec("Mobile", publicKind, "com.example.mobile:/callback"))
	fresh := h.visitor()
	if q := fresh.refused(native.issuer, with(native.params("openid"), "prompt", "none")); q.Get("error") != "login_required" {
		t.Fatalf("prompt=none with no browser session answered %v, want login_required", q)
	}
	login := fresh.hosted(t, native.issuer, native.params("openid"))
	if l := fresh.login(t, login); l.GetConfirmAddress() != "" {
		t.Fatalf("a browser with no session is asked to confirm %q", l.GetConfirmAddress())
	}
	_, err := fresh.confirm(login)
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_STEP_INVALID)

	secret := w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET)
	staff, err := h.groups(secret).CreateGroup(h.ctx, emailauthnv1.CreateGroupRequest_builder{Group: emailauthnv1.Group_builder{DisplayName: proto.String("staff")}.Build()}.Build())
	if err != nil {
		t.Fatal(err)
	}
	guarded := newRP(t, w, adminv1.OidcClient_builder{
		DisplayName: proto.String("Staff app"), Kind: publicKind.Enum(), RedirectUris: []string{"com.example.staff:/callback"},
		AllowedGroups: []string{staff.GetGroup().GetName()},
	}.Build())
	since := h.newestEvent()
	if q := v.refused(guarded.issuer, guarded.params("openid")); q.Get("error") != "access_denied" || q.Get("error_reason") != "OIDC_ACCESS_DENIED" {
		t.Fatalf("a user outside the native client's groups was answered %v", q)
	}
	if events := eventsOf(h, since, "oidc.access_denied"); len(events) != 1 || events[0].OidcClientID != guarded.client.GetClientId() {
		t.Fatalf("unexpected oidc.access_denied events %v", events)
	}
}

func TestOIDCNativeClientConfirmationEnds(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	web := newRP(t, w, clientSpec("Storefront", confidentialKind, "https://app.example.com/callback"))
	native := newRP(t, w, clientSpec("Mobile", publicKind, "com.example.mobile:/callback"))
	strict := newRP(t, w, clientSpec("Vault", publicKind, "com.example.vault:/callback"))
	project := mustID(t, w.project)
	signIn := func(v *visitor, email string) map[string]any {
		t.Helper()
		done := v.firstFactor(t, w, v.begin(web.issuer, web.params("openid")), email)
		return verifyIDToken(t, h, web.issuer, web.exchange(t, authResponse(t, done).Get("code"))["id_token"].(string))
	}

	for name, tc := range map[string]struct {
		email  string
		client *rp
		params url.Values
		spoil  func(t *testing.T, v *visitor)
		want   emailauthnv1.ErrorReason
	}{
		"the browser session ended": {
			email:  "ended@example.com",
			client: native, params: native.params("openid"),
			spoil: func(t *testing.T, _ *visitor) {
				if err := postgres.Exec(h.ctx, h.db, "UPDATE browser_session SET revoked_at = $2 WHERE project_id = $1 AND revoked_at IS NULL", project, h.clock.Now()); err != nil {
					t.Fatal(err)
				}
			},
			want: emailauthnv1.ErrorReason_ERROR_REASON_FLOW_STEP_INVALID,
		},
		"the browser signed in as someone else": {
			email:  "swapped@example.com",
			client: native, params: native.params("openid"),
			spoil: func(t *testing.T, v *visitor) {
				again := v.hosted(t, web.issuer, with(web.params("openid"), "prompt", "login"))
				if swapped := v.firstFactor(t, w, again, "other@example.com"); !swapped.HasCompletion() {
					t.Fatalf("the second account did not sign in: %v", swapped)
				}
			},
			want: emailauthnv1.ErrorReason_ERROR_REASON_FLOW_STEP_INVALID,
		},
		"max_age passed": {
			email:  "aged@example.com",
			client: native, params: with(native.params("openid"), "max_age", "600"),
			spoil: func(*testing.T, *visitor) { h.clock.Advance(11 * time.Minute) },
			want:  emailauthnv1.ErrorReason_ERROR_REASON_FLOW_STEP_INVALID,
		},
		"the client now always reauthenticates": {
			email:  "strict@example.com",
			client: strict, params: strict.params("openid"),
			spoil: func(t *testing.T, _ *visitor) {
				if _, err := updateAdminClient(w.owner, adminv1.OidcClient_builder{Name: proto.String(strict.client.GetName()), AlwaysReauthenticate: proto.Bool(true)}.Build(), "always_reauthenticate"); err != nil {
					t.Fatal(err)
				}
			},
			want: emailauthnv1.ErrorReason_ERROR_REASON_FLOW_STEP_INVALID,
		},
		"the login expired": {
			email:  "expired@example.com",
			client: native, params: native.params("openid"),
			spoil: func(*testing.T, *visitor) { h.clock.Advance(15*time.Minute + time.Second) },
			want:  emailauthnv1.ErrorReason_ERROR_REASON_FLOW_EXPIRED,
		},
	} {
		v := h.visitor()
		signIn(v, tc.email)
		login := v.hosted(t, tc.client.issuer, tc.params)
		if l := v.login(t, login); l.GetConfirmAddress() != tc.email {
			t.Fatalf("%s: the login does not ask to confirm: %v", name, l)
		}
		tc.spoil(t, v)
		if l := v.login(t, login); tc.want == emailauthnv1.ErrorReason_ERROR_REASON_FLOW_STEP_INVALID && l.GetConfirmAddress() != "" {
			t.Fatalf("%s: the login still asks to confirm %q", name, l.GetConfirmAddress())
		}
		_, err := v.confirm(login)
		if connect.CodeOf(err) != connect.CodeFailedPrecondition || apierr.ReasonOf(err) != tc.want {
			t.Fatalf("%s: ConfirmLogin answered %v, want %v", name, err, tc.want)
		}
	}

	v := h.visitor()
	first := signIn(v, "user@example.com")
	login := v.hosted(t, native.issuer, native.params("openid email"))
	if l := v.login(t, login); l.GetConfirmAddress() != "user@example.com" {
		t.Fatalf("the login does not ask to confirm: %v", l)
	}
	another := v.firstFactor(t, w, login, "another@example.com")
	got := redirected(t, another.GetCompletion(), native.redirect)
	claims := verifyIDToken(t, h, native.issuer, native.exchange(t, got.Get("code"))["id_token"].(string))
	if claims["email"] != "another@example.com" || claims["sub"] == first["sub"] {
		t.Fatalf("another account signed in as %v", claims)
	}
	if l := v.login(t, login); l.GetConfirmAddress() != "" {
		t.Fatalf("a login that signed another account in still asks to confirm %q", l.GetConfirmAddress())
	}
	_, err := v.confirm(login)
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_COMPLETED)
	swapped := verifyIDToken(t, h, web.issuer, web.exchange(t, v.silent(t, web, web.params("openid")).Get("code"))["id_token"].(string))
	if swapped["sub"] != claims["sub"] {
		t.Fatalf("the browser session is %v after another account signed in, want %v", swapped["sub"], claims["sub"])
	}
}

func TestOIDCApprovalElsewhereAsksTheOriginalBrowser(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	app := newRP(t, w, clientSpec("Storefront", confidentialKind, "https://app.example.com/callback"))
	project := mustID(t, w.project)
	elsewhere := h.visitor()
	emailed := func(v *visitor) (string, string) {
		t.Helper()
		login := v.begin(app.issuer, app.params("openid email"))
		identified, err := v.advance(login, identifyInput("user@example.com"))
		if err != nil {
			t.Fatal(err)
		}
		if !identified.GetLogin().GetFlow().HasEmailChallenge() {
			if _, err := v.advance(login, emailauthnv1.FlowInput_builder{SendEmail: &emailauthnv1.SendEmailInput{}}.Build()); err != nil {
				t.Fatal(err)
			}
		}
		return login, strings.TrimPrefix(w.latestEmail(w.project).GetLink(), h.server.URL+"/auth/verify?token=")
	}
	verify := func(v *visitor, token string, decision emailauthnv1.LinkDecision) *hostedv1.VerifyLoginLinkResponse {
		t.Helper()
		got, err := v.logins.VerifyLoginLink(h.ctx, hostedv1.VerifyLoginLinkRequest_builder{LinkToken: proto.String(token), Decision: decision.Enum()}.Build())
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	approvedElsewhere := func(l *hostedv1.Login) bool {
		t.Helper()
		f, err := h.db.GetFlow(h.ctx, sqlc.GetFlowParams{ProjectID: project, ID: mustID(t, l.GetFlow().GetName())})
		if err != nil {
			t.Fatal(err)
		}
		return f.ApprovedElsewhere
	}

	v := h.visitor()
	login, token := emailed(v)
	if got := verify(elsewhere, token, emailauthnv1.LinkDecision_LINK_DECISION_APPROVE); !got.GetDecided() || got.HasLogin() {
		t.Fatalf("approving elsewhere answered %v", got)
	}
	l := v.login(t, login)
	if l.GetFlow().GetState() != emailauthnv1.FlowState_FLOW_STATE_COMPLETED || !l.GetConfirmApproval() || l.GetConfirmAddress() != "" || l.GetFlow().GetEmail() != "user@example.com" || !approvedElsewhere(l) {
		t.Fatalf("a login approved elsewhere does not wait for a confirmation: %v", l)
	}
	_, err := v.proceed(login, false)
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_CONFIRMATION_REQUIRED)
	if v.ssoCookie(t) != nil || !v.login(t, login).GetConfirmApproval() {
		t.Fatal("the browser was signed in before the person confirmed")
	}
	if q := v.refused(app.issuer, with(app.params("openid"), "prompt", "none")); q.Get("error") != "login_required" {
		t.Fatalf("an unconfirmed approval left a browser session: %v", q)
	}
	_, err = elsewhere.proceed(login, true)
	wantReason(t, err, connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_TOKEN_INVALID)
	continued, err := v.proceed(login, true)
	if err != nil {
		t.Fatal(err)
	}
	code := redirected(t, continued.GetCompletion(), app.redirect).Get("code")
	if claims := verifyIDToken(t, h, app.issuer, app.exchange(t, code)["id_token"].(string)); claims["email"] != "user@example.com" || v.ssoCookie(t) == nil {
		t.Fatalf("the confirmed login did not sign the browser in: %v", claims)
	}
	if v.login(t, login).GetConfirmApproval() {
		t.Fatal("a confirmed login still waits for a confirmation")
	}
	for _, confirmed := range []bool{false, true} {
		_, err = v.proceed(login, confirmed)
		wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_COMPLETED)
	}

	here := h.visitor()
	login, token = emailed(here)
	own := verify(here, token, emailauthnv1.LinkDecision_LINK_DECISION_UNSPECIFIED)
	if !own.HasLogin() || own.GetLogin().GetFlow().GetState() != emailauthnv1.FlowState_FLOW_STATE_COMPLETED || own.GetLogin().GetConfirmApproval() || approvedElsewhere(own.GetLogin()) {
		t.Fatalf("a link opened in the browser that asked for it waits for a confirmation: %v", own)
	}
	if continued, err = here.proceed(login, false); err != nil || redirected(t, continued.GetCompletion(), app.redirect).Get("code") == "" {
		t.Fatalf("the same browser's link did not complete the login: %v (%v)", continued, err)
	}

	late := h.visitor()
	login, token = emailed(late)
	verify(elsewhere, token, emailauthnv1.LinkDecision_LINK_DECISION_APPROVE)
	h.clock.Advance(15*time.Minute + time.Second)
	_, err = late.proceed(login, true)
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_EXPIRED)
	if late.ssoCookie(t) != nil {
		t.Fatal("an expired login signed the browser in")
	}

	if err := postgres.Exec(h.ctx, h.db, "UPDATE sign_in_policy SET passkey_enabled = TRUE, passkey_rp_id = 'example.com' WHERE project_id = $1", project); err != nil {
		t.Fatal(err)
	}
	offered := h.visitor()
	login, token = emailed(offered)
	verify(elsewhere, token, emailauthnv1.LinkDecision_LINK_DECISION_APPROVE)
	if l := offered.login(t, login); l.GetFlow().GetStep() != emailauthnv1.FlowStep_FLOW_STEP_ENROLL || l.GetConfirmApproval() {
		t.Fatalf("an approved login with a step left is not at that step: %v", l)
	}
	skipped, err := offered.advance(login, emailauthnv1.FlowInput_builder{Skip: &emptypb.Empty{}}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if skipped.GetLogin().GetFlow().GetState() != emailauthnv1.FlowState_FLOW_STATE_COMPLETED || !skipped.GetLogin().GetConfirmApproval() ||
		skipped.HasCompletion() || skipped.GetAuthorizationUri() != "" || offered.ssoCookie(t) != nil {
		t.Fatalf("a step taken after an approval elsewhere completed the login unconfirmed: %v", skipped)
	}
	_, err = offered.proceed(login, false)
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_CONFIRMATION_REQUIRED)
	if continued, err = offered.proceed(login, true); err != nil || redirected(t, continued.GetCompletion(), app.redirect).Get("code") == "" || offered.ssoCookie(t) == nil {
		t.Fatalf("the confirmed login did not complete: %v (%v)", continued, err)
	}
}

// A login approved in another browser waits for its own to continue, and a code for its client to spend it.
func TestOIDCLoginEndsWithAccess(t *testing.T) {
	const email = "user@example.com"
	ends := map[string]struct {
		end  func(f *flowWorld, user string)
		code connect.Code
		want emailauthnv1.ErrorReason
	}{
		"every session is revoked": {end: (*flowWorld).revokeAll, code: connect.CodeFailedPrecondition, want: emailauthnv1.ErrorReason_ERROR_REASON_FLOW_EXPIRED},
		"the user is blocked":      {end: (*flowWorld).block, code: connect.CodePermissionDenied, want: emailauthnv1.ErrorReason_ERROR_REASON_USER_BLOCKED},
	}
	for name, tc := range ends {
		t.Run(name, func(t *testing.T) {
			f := newFlowWorld(t)
			h, w := f.h, f.w
			app := newRP(t, w, clientSpec("Storefront", confidentialKind, "https://app.example.com/callback"))
			user := f.createUser(email, false).GetName()

			v := h.visitor()
			login := v.begin(app.issuer, app.params("openid"))
			if _, err := v.advance(login, identifyInput(email)); err != nil {
				t.Fatal(err)
			}
			if _, err := h.visitor().logins.VerifyLoginLink(h.ctx, hostedv1.VerifyLoginLinkRequest_builder{
				LinkToken: proto.String(strings.TrimPrefix(w.latestEmail(w.project).GetLink(), h.server.URL+"/auth/verify?token=")),
				Decision:  emailauthnv1.LinkDecision_LINK_DECISION_APPROVE.Enum(),
			}.Build()); err != nil {
				t.Fatal(err)
			}
			if got := v.login(t, login); !got.GetConfirmApproval() {
				t.Fatalf("the approved login does not wait for its browser: %v", got)
			}
			tc.end(f, user)
			_, err := v.proceed(login, true)
			wantReason(t, err, tc.code, tc.want)
			if v.ssoCookie(t) != nil {
				t.Fatal("the ended login signed the browser in")
			}
		})
	}
}

func TestOIDCCodeWaitsForARevocation(t *testing.T) {
	const email = "user@example.com"
	h := newHarness(t, nil)
	w := h.workspace()
	app := newRP(t, w, clientSpec("Storefront", confidentialKind, "https://app.example.com/callback"))
	project := mustID(t, w.project)
	v := h.visitor()
	issued := authResponse(t, v.firstFactor(t, w, v.begin(app.issuer, app.params("openid")), email)).Get("code")
	user, err := h.db.GetEndUserByAddress(h.ctx, sqlc.GetEndUserByAddressParams{ProjectID: project, Address: email})
	if err != nil {
		t.Fatal(err)
	}
	commit := postgrestest.Hold(t, h.db, func(q *sqlc.Queries) error {
		if _, err := q.GetEndUserForUpdate(h.ctx, sqlc.GetEndUserForUpdateParams{ProjectID: project, ID: user.ID}); err != nil {
			return err
		}
		_, err := q.RevokeUserBrowserSessions(h.ctx, sqlc.RevokeUserBrowserSessionsParams{Now: new(h.clock.Now()), EndUserID: user.ID})
		return err
	})
	var status int
	var answer map[string]any
	exchanged := postgrestest.Blocked(t, h.db, func() error {
		status, _, answer = app.post(t, "token", url.Values{"grant_type": {"authorization_code"}, "code": {issued}, "redirect_uri": {app.redirect}, "code_verifier": {ssoVerifier}}, true)
		return nil
	})
	commit()
	_ = exchanged()
	if status != http.StatusBadRequest || answer["error"] != "invalid_grant" {
		t.Fatalf("a code spent while every session was being revoked got %d %v", status, answer)
	}
}

func TestOIDCFirstProofInASignedInBrowser(t *testing.T) {
	tests := map[string]struct {
		browser func(p *passwordWorld, signedIn *visitor) *visitor
		kept    bool
	}{
		"the browser signed in as the user": {browser: func(_ *passwordWorld, signedIn *visitor) *visitor { return signedIn }, kept: true},
		"another browser":                   {browser: func(p *passwordWorld, _ *visitor) *visitor { return p.h.visitor() }},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			p := newPasswordWorld(t)
			app := newRP(t, p.w, clientSpec("Storefront", confidentialKind, "https://app.example.com/callback"))
			user := p.setPassword(p.unverified(unprovenAddress), goodPassword)
			signedIn := p.h.visitor()
			login := signedIn.begin(app.issuer, app.params("openid"))
			if _, err := signedIn.advance(login, identifyInput(unprovenAddress)); err != nil {
				t.Fatal(err)
			}
			if done, err := signedIn.advance(login, pwInput(goodPassword)); err != nil || !done.HasCompletion() {
				t.Fatalf("the password did not complete the login: %v (%v)", done, err)
			}
			v := tc.browser(p, signedIn)
			again := v.begin(app.issuer, with(app.params("openid"), "prompt", "login"))
			if done := v.firstFactor(t, p.w, again, unprovenAddress); !done.HasCompletion() {
				t.Fatalf("the emailed code did not complete the login: %v", done)
			}
			if got := p.credential(user) != nil; got != tc.kept {
				t.Fatalf("the password from before the proof is kept: %v, want %v", got, tc.kept)
			}
		})
	}
}
