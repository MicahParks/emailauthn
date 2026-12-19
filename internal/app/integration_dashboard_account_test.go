//go:build integration

package app_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	dashboardv1 "github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/internal/captcha"
	"github.com/MicahParks/emailauthn/internal/config"
	"github.com/MicahParks/emailauthn/internal/credential/totp"
)

func TestDashboardDeleteOwnAccount(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	departed := h.signedIn("departed@example.com")
	h.join(departed, w.project, developerRole)
	departed.key(w.project, adminv1.ApiKeyKind_API_KEY_KIND_PUBLISHABLE)

	for _, e := range []string{"owner@example.com", "departed@example.com"} {
		found := false
		for _, got := range h.events("account.created") {
			if got.actorKind == "account" && got.actorLabel == e && got.source == "dashboard" && got.project == "" {
				found = true
			}
		}
		if !found {
			t.Fatalf("no instance-wide account.created by %s: %v", e, h.events("account.created"))
		}
	}

	if _, err := departed.accounts.DeleteAccount(h.ctx, &dashboardv1.DeleteAccountRequest{}); err != nil {
		t.Fatal(err)
	}
	_, err := departed.accounts.GetAccount(h.ctx, &dashboardv1.GetAccountRequest{})
	wantReason(t, err, connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_UNAUTHENTICATED)
	deleted := h.events("account.deleted")
	if len(deleted) != 1 || deleted[0] != (recorded{actorKind: "account", actorLabel: "departed@example.com", source: "dashboard"}) {
		t.Fatalf("account.deleted events: %v", deleted)
	}
	for _, e := range h.events("user.deleted") {
		if e.project == "" {
			t.Fatalf("the self-delete also wrote user.deleted: %v", e)
		}
	}
	keys, err := listEvents(t, w.owner, w.project, adminv1.SecurityEventFilter_builder{Types: []emailauthnv1.EventType{emailauthnv1.EventType_EVENT_TYPE_API_KEY_CREATED}}.Build())
	if err != nil || len(keys) != 1 || keys[0].GetActor().GetLabel() != "departed@example.com" {
		t.Fatalf("after its actor's account was deleted the key's event reads %v (%v)", describeEvents(keys), err)
	}

	_, err = w.owner.accounts.DeleteAccount(h.ctx, &dashboardv1.DeleteAccountRequest{})
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_LAST_OWNER)

	h.restart(func(cfg *config.Config) {
		cfg.Admins = append(cfg.Admins, "second-admin@example.com")
	})
	second := h.signedIn("second-admin@example.com")
	for name, b := range map[string]*browser{"second-admin@example.com": second, "owner@example.com": w.owner} {
		_, err := b.accounts.DeleteAccount(h.ctx, &dashboardv1.DeleteAccountRequest{})
		wantReason(t, err, connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_PERMISSION_DENIED)
		if !strings.Contains(err.Error(), "EMAILAUTHN_ADMINS") {
			t.Fatalf("the refusal of %s, %q, does not name the variable", name, err)
		}
	}
	if _, err := w.owner.accounts.GetAccount(h.ctx, &dashboardv1.GetAccountRequest{}); err != nil {
		t.Fatalf("a refused self-delete signed the account out: %v", err)
	}
}

type fakeCaptcha struct {
	server *httptest.Server
	calls  atomic.Int32
}

func newFakeCaptcha(t *testing.T) *fakeCaptcha {
	f := &fakeCaptcha{}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.calls.Add(1)
		if err := r.ParseForm(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if r.PostFormValue("secret") == "captcha-secret" && r.PostFormValue("response") == "good" {
			_, _ = w.Write([]byte(`{"success":true}`))
			return
		}
		_, _ = w.Write([]byte(`{"success":false}`))
	}))
	t.Cleanup(f.server.Close)
	return f
}

func TestDashboardSignInCaptchaOncePerFlow(t *testing.T) {
	h := newHarness(t, func(cfg *config.Config) {
		cfg.Captcha = config.Captcha{Provider: string(captcha.Turnstile), SiteKey: "0x4AAA", Secret: "captcha-secret"}
		cfg.SecurityEvents.RetentionDays = 90
	})
	verifier := newFakeCaptcha(t)
	h.app.Dashboard.Captcha.Endpoints = map[captcha.Provider]string{captcha.Turnstile: verifier.server.URL}
	b := h.browser()

	got, err := b.instance.GetInstance(h.ctx, &dashboardv1.GetInstanceRequest{})
	if err != nil {
		t.Fatal(err)
	}
	instance := got.GetInstance()
	signInConfig := instance.GetSignInConfig()
	if signInConfig.GetCaptcha().GetProvider() != emailauthnv1.CaptchaProvider_CAPTCHA_PROVIDER_TURNSTILE || signInConfig.GetCaptcha().GetSiteKey() != "0x4AAA" ||
		len(signInConfig.GetFirstFactors()) == 0 || instance.GetSecurityEventRetention().AsDuration() != 90*24*time.Hour {
		t.Fatalf("the instance reports %v, retention %v", signInConfig, instance.GetSecurityEventRetention().AsDuration())
	}

	create := func(email, token string) (*dashboardv1.SignIn, error) {
		resp, err := b.signIns.CreateSignIn(h.ctx, dashboardv1.CreateSignInRequest_builder{Email: proto.String(email), CaptchaToken: proto.String(token)}.Build())
		return resp.GetSignIn(), err
	}
	advance := func(name, token string, in *emailauthnv1.FlowInput) (*dashboardv1.SignIn, error) {
		resp, err := b.signIns.AdvanceSignIn(h.ctx, dashboardv1.AdvanceSignInRequest_builder{Name: proto.String(name), Input: in, CaptchaToken: proto.String(token)}.Build())
		return resp.GetSignIn(), err
	}
	resend := emailauthnv1.FlowInput_builder{SendEmail: &emailauthnv1.SendEmailInput{}}.Build()

	_, err = create("owner@example.com", "")
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_CAPTCHA_REQUIRED)
	_, err = create("owner@example.com", "bad")
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_CAPTCHA_FAILED)
	if blocked := h.events("sign_in.blocked"); len(blocked) != 2 || blocked[0].project != "" {
		t.Fatalf("sign_in.blocked events: %v", blocked)
	}

	before := h.mark("owner@example.com")
	emailed, err := create("owner@example.com", "good")
	if err != nil {
		t.Fatal(err)
	}
	if emailed.GetFlow().GetCaptchaRequired() || emailed.GetProjectConfig().GetCaptcha().GetSiteKey() != "0x4AAA" {
		t.Fatalf("after its CAPTCHA the flow reads %v", emailed)
	}
	h.lastCode("owner@example.com", before)
	h.clock.Advance(time.Minute)
	before = h.mark("owner@example.com")
	if _, err := advance(emailed.GetName(), "", resend); err != nil {
		t.Fatalf("a resend asked for a second CAPTCHA: %v", err)
	}
	if _, err := advance(emailed.GetName(), "", code(h.lastCode("owner@example.com", before))); err != nil {
		t.Fatal(err)
	}
	if calls := verifier.calls.Load(); calls != 2 {
		t.Fatalf("%d verifications, want 2: the bad token and the good one", calls)
	}

	bare, err := create("", "")
	if err != nil {
		t.Fatalf("a create without an address asked for a CAPTCHA: %v", err)
	}
	if !bare.GetFlow().GetCaptchaRequired() {
		t.Fatalf("a flow that has not passed the CAPTCHA reads %v", bare.GetFlow())
	}
	identify := emailauthnv1.FlowInput_builder{Identify: emailauthnv1.IdentifyInput_builder{Email: proto.String("owner@example.com")}.Build()}.Build()
	_, err = advance(bare.GetName(), "", identify)
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_CAPTCHA_REQUIRED)
	identified, err := advance(bare.GetName(), "good", identify)
	if err != nil || identified.GetFlow().GetCaptchaRequired() {
		t.Fatalf("identified %v (%v)", identified.GetFlow(), err)
	}
	if calls := verifier.calls.Load(); calls != 3 {
		t.Fatalf("%d verifications, want 3", calls)
	}
}

func TestDashboardRemoveLostAuthenticatorApp(t *testing.T) {
	h := newHarness(t, nil)
	system, err := h.db.GetSystemProject(h.ctx)
	if err != nil {
		t.Fatal(err)
	}
	setPolicy(h, system.ID, "required", false)
	advance := func(b *browser, name string, in *emailauthnv1.FlowInput) *dashboardv1.AdvanceSignInResponse {
		t.Helper()
		out, err := b.signIns.AdvanceSignIn(h.ctx, dashboardv1.AdvanceSignInRequest_builder{Name: proto.String(name), Input: in}.Build())
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	emailProof := func(b *browser) (string, *dashboardv1.AdvanceSignInResponse) {
		t.Helper()
		before := h.mark("owner@example.com")
		started := b.startSignIn("owner@example.com")
		return started.GetName(), advance(b, started.GetName(), code(h.lastCode("owner@example.com", before)))
	}

	enrolled := h.browser()
	name, _ := emailProof(enrolled)
	begun := advance(enrolled, name, emailauthnv1.FlowInput_builder{BeginTotpEnrollment: &emptypb.Empty{}}.Build())
	key := decodeTotpSecret(t, begun.GetTotpEnrollment())
	done := advance(enrolled, name, emailauthnv1.FlowInput_builder{ConfirmTotpEnrollment: proto.String(authenticatorCode(h, key, 0))}.Build())
	recovery := done.GetRecoveryCodes()
	if len(recovery) != totp.RecoveryCodeCount {
		t.Fatalf("enrolling returned %d recovery codes", len(recovery))
	}
	setPolicy(h, system.ID, "optional", false)

	lost := h.browser()
	name, proved := emailProof(lost)
	if proved.GetSignIn().GetFlow().GetStep() != emailauthnv1.FlowStep_FLOW_STEP_SECOND_FACTOR {
		t.Fatalf("an enrolled account's sign-in: %v", proved.GetSignIn().GetFlow())
	}
	if signedIn := advance(lost, name, recoveryInput(recovery[0])); signedIn.GetSignIn().GetFlow().GetState() != emailauthnv1.FlowState_FLOW_STATE_COMPLETED {
		t.Fatalf("after a recovery code: %v", signedIn.GetSignIn().GetFlow())
	}

	h.clock.Advance(time.Hour)
	_, err = lost.accounts.DeleteTotpFactor(h.ctx, &dashboardv1.DeleteTotpFactorRequest{})
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_REAUTHENTICATION_REQUIRED)

	fresh := h.browser()
	name, _ = emailProof(fresh)
	advance(fresh, name, recoveryInput(recovery[1]))
	if _, err := fresh.accounts.DeleteTotpFactor(h.ctx, &dashboardv1.DeleteTotpFactorRequest{}); err != nil {
		t.Fatalf("a fresh sign-in could not remove the app: %v", err)
	}
	removed := h.events("mfa.totp_removed")
	if len(removed) != 1 || removed[0] != (recorded{actorKind: "user", actorLabel: "owner@example.com", source: "dashboard"}) {
		t.Fatalf("mfa.totp_removed events: %v", removed)
	}
	_, err = fresh.accounts.DeleteTotpFactor(h.ctx, &dashboardv1.DeleteTotpFactorRequest{})
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_TOTP_NOT_ENROLLED)

	again := h.browser()
	_, proved = emailProof(again)
	if proved.GetSignIn().GetFlow().GetState() != emailauthnv1.FlowState_FLOW_STATE_COMPLETED {
		t.Fatalf("after removing the app the email code did not sign in: %v", proved.GetSignIn().GetFlow())
	}
}

func TestDashboardConnectionEvents(t *testing.T) {
	h := newHarness(t, mcpOn)
	w := h.workspace()
	connections := w.console.connections
	a := h.agent()

	pending := a.begin(a.params())
	if _, err := connections.DenyAuthorization(h.ctx, dashboardv1.DenyAuthorizationRequest_builder{Name: proto.String(pending)}.Build()); err != nil {
		t.Fatal(err)
	}
	if denied := h.events("mcp_connection.approved"); len(denied) != 0 {
		t.Fatalf("a denial wrote %v", denied)
	}
	a.connect(w.owner, read)
	listed, err := connections.ListConnections(h.ctx, &dashboardv1.ListConnectionsRequest{})
	if err != nil || len(listed.GetConnections()) != 1 {
		t.Fatalf("%d connections (%v)", len(listed.GetConnections()), err)
	}
	connection := listed.GetConnections()[0].GetName()
	if _, err := connections.DeleteConnection(h.ctx, dashboardv1.DeleteConnectionRequest_builder{Name: proto.String(connection)}.Build()); err != nil {
		t.Fatal(err)
	}
	_, err = connections.DeleteConnection(h.ctx, dashboardv1.DeleteConnectionRequest_builder{Name: proto.String(connection)}.Build())
	wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)

	want := recorded{actorKind: "account", actorLabel: "owner@example.com", source: "dashboard"}
	for _, eventType := range []string{"mcp_connection.approved", "mcp_connection.deleted"} {
		if got := h.events(eventType); len(got) != 1 || got[0] != want {
			t.Fatalf("%s events: %v", eventType, got)
		}
	}
	events, err := listEvents(t, w.owner, "instance", adminv1.SecurityEventFilter_builder{
		Types: []emailauthnv1.EventType{emailauthnv1.EventType_EVENT_TYPE_MCP_CONNECTION_APPROVED, emailauthnv1.EventType_EVENT_TYPE_MCP_CONNECTION_DELETED},
	}.Build())
	if err != nil || len(events) != 2 {
		t.Fatalf("%d connection events in the instance (%v)", len(events), err)
	}
	for _, e := range events {
		if e.GetTarget().GetLabel() != agentName || e.GetTarget().GetType() != "mcp_connection" {
			t.Fatalf("the event's target is %v", e.GetTarget())
		}
	}
	if events[0].GetTarget().GetResource() != connection {
		t.Fatalf("the delete's target is %s, want %s", events[0].GetTarget().GetResource(), connection)
	}
}
