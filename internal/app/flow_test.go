//go:build integration

package app_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	dashboardv1 "github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/captcha"
	"github.com/MicahParks/emailauthn/internal/postgres"
)

type flowWorld struct {
	h           *harness
	w           workspace
	secret      sdk
	publishable sdk
}

func newFlowWorld(t *testing.T) *flowWorld {
	t.Helper()
	h := newHarness(t, nil)
	w := h.workspace()
	if _, err := w.owner.projects.UpdateProject(h.ctx, adminv1.UpdateProjectRequest_builder{
		Project:    adminv1.Project_builder{Name: proto.String(w.project), RedirectUris: []string{"https://app.example.com/auth/callback"}}.Build(),
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"redirect_uris"}},
	}.Build()); err != nil {
		t.Fatal(err)
	}
	return &flowWorld{
		h:           h,
		w:           w,
		secret:      h.sdk(w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET), ""),
		publishable: h.sdk(w.key(adminv1.ApiKeyKind_API_KEY_KIND_PUBLISHABLE), ""),
	}
}

func (f *flowWorld) setSignUps(enabled bool) {
	f.h.t.Helper()
	if _, err := updatePolicy(f.w.owner, f.w.project, adminv1.SignInPolicy_builder{SignUpsEnabled: proto.Bool(enabled)}.Build(), "sign_ups_enabled"); err != nil {
		f.h.t.Fatal(err)
	}
}

func (f *flowWorld) createUser(email string, blocked bool) *emailauthnv1.User {
	f.h.t.Helper()
	created, err := f.secret.users.CreateUser(f.h.ctx, emailauthnv1.CreateUserRequest_builder{
		User:          emailauthnv1.User_builder{Blocked: proto.Bool(blocked)}.Build(),
		Email:         proto.String(email),
		EmailVerified: proto.Bool(true),
	}.Build())
	if err != nil {
		f.h.t.Fatal(err)
	}
	return created.GetUser()
}

func (f *flowWorld) userCount() int {
	f.h.t.Helper()
	listed, err := f.secret.users.ListUsers(f.h.ctx, emailauthnv1.ListUsersRequest_builder{PageSize: proto.Int32(200)}.Build())
	if err != nil {
		f.h.t.Fatal(err)
	}
	return len(listed.GetUsers())
}

func (f *flowWorld) captured(email string) []sqlc.ListEmailMessagesRow {
	f.h.t.Helper()
	rows, err := f.h.db.ListEmailMessages(f.h.ctx, sqlc.ListEmailMessagesParams{ProjectID: mustID(f.h.t, f.w.project), ToContains: email, Statuses: []string{}, RowLimit: 50})
	if err != nil {
		f.h.t.Fatal(err)
	}
	return rows
}

func returned() *emailauthnv1.SendEmailInput {
	return emailauthnv1.SendEmailInput_builder{Delivery: emailauthnv1.EmailDelivery_EMAIL_DELIVERY_RETURNED.Enum()}.Build()
}

func (f *flowWorld) start(caller sdk, b emailauthnv1.CreateFlowRequest_builder) *emailauthnv1.CreateFlowResponse {
	f.h.t.Helper()
	created, err := caller.flows.CreateFlow(f.h.ctx, b.Build())
	if err != nil {
		f.h.t.Fatal(err)
	}
	return created
}

func (f *flowWorld) advance(caller sdk, created *emailauthnv1.CreateFlowResponse, input *emailauthnv1.FlowInput) (*emailauthnv1.AdvanceFlowResponse, error) {
	return caller.flows.AdvanceFlow(f.h.ctx, emailauthnv1.AdvanceFlowRequest_builder{
		Name:      proto.String(created.GetFlow().GetName()),
		FlowToken: proto.String(created.GetFlowToken()),
		Input:     input,
	}.Build())
}

func (f *flowWorld) collect(caller sdk, created *emailauthnv1.CreateFlowResponse, confirmed bool) (*emailauthnv1.AdvanceFlowResponse, error) {
	return caller.flows.AdvanceFlow(f.h.ctx, emailauthnv1.AdvanceFlowRequest_builder{
		Name:      proto.String(created.GetFlow().GetName()),
		FlowToken: proto.String(created.GetFlowToken()),
		Collect:   emailauthnv1.CollectInput_builder{Confirmed: proto.Bool(confirmed)}.Build(),
	}.Build())
}

func code(value string) *emailauthnv1.FlowInput {
	return emailauthnv1.FlowInput_builder{EmailCode: proto.String(value)}.Build()
}

func linkToken(t *testing.T, link string) string {
	t.Helper()
	u, err := url.Parse(link)
	if err != nil || u.Query().Get("token") == "" {
		t.Fatalf("no token in link %q", link)
	}
	return u.Query().Get("token")
}

func TestFlowInertParity(t *testing.T) {
	f := newFlowWorld(t)
	f.setSignUps(false)
	f.createUser("known@example.com", false)
	f.createUser("blocked@example.com", true)
	if _, err := f.h.db.UpsertSuppression(f.h.ctx, sqlc.UpsertSuppressionParams{ProjectID: mustID(t, f.w.project), Email: "bounced@example.com", Reason: "bounce"}); err != nil {
		t.Fatal(err)
	}
	reference := f.start(f.publishable, emailauthnv1.CreateFlowRequest_builder{
		Intent: emailauthnv1.FlowIntent_FLOW_INTENT_SIGN_IN.Enum(),
		Email:  proto.String("known@example.com"),
	}).GetFlow()

	tests := map[string]struct {
		email      string
		inert      bool
		secretCode connect.Code
		secretWhy  emailauthnv1.ErrorReason
	}{
		"known":      {email: "known2@example.com"},
		"unknown":    {email: "nobody@example.com", inert: true, secretCode: connect.CodeFailedPrecondition, secretWhy: emailauthnv1.ErrorReason_ERROR_REASON_SIGN_UPS_DISABLED},
		"blocked":    {email: "blocked@example.com", inert: true, secretCode: connect.CodePermissionDenied, secretWhy: emailauthnv1.ErrorReason_ERROR_REASON_USER_BLOCKED},
		"suppressed": {email: "bounced@example.com", inert: true, secretCode: connect.CodeFailedPrecondition, secretWhy: emailauthnv1.ErrorReason_ERROR_REASON_EMAIL_SUPPRESSED},
	}
	f.createUser("known2@example.com", false)
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			users := f.userCount()
			created := f.start(f.publishable, emailauthnv1.CreateFlowRequest_builder{
				Intent: emailauthnv1.FlowIntent_FLOW_INTENT_SIGN_IN.Enum(),
				Email:  proto.String(tc.email),
			})
			got := created.GetFlow()
			if got.GetStep() != reference.GetStep() || got.GetState() != reference.GetState() || !slices.Equal(got.GetFactors(), reference.GetFactors()) ||
				got.GetEmailChallenge().GetCodeLength() != reference.GetEmailChallenge().GetCodeLength() ||
				got.GetEmailChallenge().GetPreset() != reference.GetEmailChallenge().GetPreset() ||
				got.GetRemainingAttempts() != reference.GetRemainingAttempts() || created.GetFlowToken() == "" || created.HasCode() || created.HasLink() {
				t.Fatalf("flow for %s differs from a known address's:\n%v\n%v", tc.email, got, reference)
			}
			emails := f.captured(tc.email)
			if want := 1; tc.inert {
				if len(emails) != 0 {
					t.Fatalf("%d emails captured for an inert flow", len(emails))
				}
			} else if len(emails) != want {
				t.Fatalf("%d emails captured, want %d", len(emails), want)
			}
			_, err := f.advance(f.publishable, created, code("00000000"[:got.GetEmailChallenge().GetCodeLength()]))
			wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_CODE_INCORRECT)
			if tc.inert {
				_, err = f.secret.flows.CreateFlow(f.h.ctx, emailauthnv1.CreateFlowRequest_builder{
					Intent: emailauthnv1.FlowIntent_FLOW_INTENT_SIGN_IN.Enum(),
					Email:  proto.String(tc.email),
				}.Build())
				wantReason(t, err, tc.secretCode, tc.secretWhy)
			}
			if f.userCount() != users {
				t.Fatal("a refused sign-in created a user")
			}
		})
	}
}

func TestFlowBinding(t *testing.T) {
	f := newFlowWorld(t)
	first := f.start(f.publishable, emailauthnv1.CreateFlowRequest_builder{Intent: emailauthnv1.FlowIntent_FLOW_INTENT_SIGN_IN.Enum(), Email: proto.String("a@example.com")})
	second := f.start(f.publishable, emailauthnv1.CreateFlowRequest_builder{Intent: emailauthnv1.FlowIntent_FLOW_INTENT_SIGN_IN.Enum(), Email: proto.String("b@example.com")})
	token := first.GetFlowToken()
	swap := byte('A')
	if token[len(token)-10] == swap {
		swap = 'B'
	}
	tampered := token[:len(token)-10] + string(swap) + token[len(token)-9:]
	other := newFlowWorldProject(f)

	tests := map[string]struct {
		caller sdk
		token  string
		code   connect.Code
		reason emailauthnv1.ErrorReason
	}{
		"publishable without token": {caller: f.publishable, code: connect.CodeUnauthenticated, reason: emailauthnv1.ErrorReason_ERROR_REASON_FLOW_TOKEN_INVALID},
		"another flow's token":      {caller: f.publishable, token: second.GetFlowToken(), code: connect.CodeUnauthenticated, reason: emailauthnv1.ErrorReason_ERROR_REASON_FLOW_TOKEN_INVALID},
		"tampered token":            {caller: f.publishable, token: tampered, code: connect.CodeUnauthenticated, reason: emailauthnv1.ErrorReason_ERROR_REASON_FLOW_TOKEN_INVALID},
		"another project's key":     {caller: other, token: first.GetFlowToken(), code: connect.CodeNotFound, reason: emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND},
		"own token":                 {caller: f.publishable, token: first.GetFlowToken()},
		"secret key without token":  {caller: f.secret},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := tc.caller.flows.GetFlow(f.h.ctx, emailauthnv1.GetFlowRequest_builder{Name: proto.String(first.GetFlow().GetName()), FlowToken: proto.String(tc.token)}.Build())
			if tc.reason != emailauthnv1.ErrorReason_ERROR_REASON_UNSPECIFIED {
				wantReason(t, err, tc.code, tc.reason)
				_, err = tc.caller.flows.AdvanceFlow(f.h.ctx, emailauthnv1.AdvanceFlowRequest_builder{
					Name:      proto.String(first.GetFlow().GetName()),
					FlowToken: proto.String(tc.token),
					Input:     code("123456"),
				}.Build())
				wantReason(t, err, tc.code, tc.reason)
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.GetFlow().GetName() != first.GetFlow().GetName() || got.GetFlow().GetEmail() != "a@example.com" {
				t.Fatalf("unexpected flow %v", got.GetFlow())
			}
		})
	}
}

func newFlowWorldProject(f *flowWorld) sdk {
	f.h.t.Helper()
	project := f.w.owner.createProject("Other")
	return f.h.sdk(f.w.owner.key(project, adminv1.ApiKeyKind_API_KEY_KIND_SECRET), "")
}

func TestFlowLinkApprovalAndCollect(t *testing.T) {
	f := newFlowWorld(t)
	other := f.publishable
	startReturned := func(email string) *emailauthnv1.CreateFlowResponse {
		t.Helper()
		created := f.start(f.secret, emailauthnv1.CreateFlowRequest_builder{
			Intent:    emailauthnv1.FlowIntent_FLOW_INTENT_SIGN_IN.Enum(),
			Email:     proto.String(email),
			SendEmail: returned(),
		})
		if created.GetLink() == "" || created.GetCode() == "" {
			t.Fatalf("RETURNED delivery gave code %q link %q", created.GetCode(), created.GetLink())
		}
		return created
	}
	verify := func(token string, decision emailauthnv1.LinkDecision) (*emailauthnv1.VerifyEmailLinkResponse, error) {
		return other.flows.VerifyEmailLink(f.h.ctx, emailauthnv1.VerifyEmailLinkRequest_builder{LinkToken: proto.String(token), Decision: decision.Enum()}.Build())
	}
	get := func(created *emailauthnv1.CreateFlowResponse) *emailauthnv1.Flow {
		t.Helper()
		got, err := f.publishable.flows.GetFlow(f.h.ctx, emailauthnv1.GetFlowRequest_builder{Name: proto.String(created.GetFlow().GetName()), FlowToken: proto.String(created.GetFlowToken())}.Build())
		if err != nil {
			t.Fatal(err)
		}
		return got.GetFlow()
	}

	t.Run("approve then collect once", func(t *testing.T) {
		created := startReturned("approve@example.com")
		token := linkToken(t, created.GetLink())
		_, err := f.collect(f.publishable, created, true)
		wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_STEP_INVALID)

		shown, err := verify(token, emailauthnv1.LinkDecision_LINK_DECISION_UNSPECIFIED)
		if err != nil {
			t.Fatal(err)
		}
		if !shown.GetApproval().GetApprovable() || shown.GetDecided() || shown.HasFlow() || shown.HasResult() ||
			shown.GetApproval().GetIntent() != emailauthnv1.FlowIntent_FLOW_INTENT_SIGN_IN {
			t.Fatalf("unexpected approval %v", shown)
		}
		if state := get(created).GetState(); state != emailauthnv1.FlowState_FLOW_STATE_ACTIVE {
			t.Fatalf("showing the approval changed the flow to %v", state)
		}
		approved, err := verify(token, emailauthnv1.LinkDecision_LINK_DECISION_APPROVE)
		if err != nil {
			t.Fatal(err)
		}
		if !approved.GetDecided() || approved.HasResult() || approved.HasFlow() {
			t.Fatalf("the approving browser got %v", approved)
		}
		if state := get(created).GetState(); state != emailauthnv1.FlowState_FLOW_STATE_COMPLETED {
			t.Fatalf("flow state after approval = %v, want COMPLETED", state)
		}
		if !get(created).GetApprovedElsewhere() {
			t.Fatal("the flow does not say another browser approved it")
		}
		for name, caller := range map[string]sdk{"publishable key": f.publishable, "secret key": f.secret} {
			unconfirmed, err := f.collect(caller, created, false)
			if unconfirmed.HasResult() {
				t.Fatalf("%s: an unconfirmed collect handed out %v", name, unconfirmed.GetResult())
			}
			wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_CONFIRMATION_REQUIRED)
		}
		collected, err := f.collect(f.publishable, created, true)
		if err != nil {
			t.Fatal(err)
		}
		result := collected.GetResult()
		if result.GetAccessToken() == "" || result.GetRefreshToken() == "" || !result.GetUserCreated() || result.GetUser().GetEmail() != "approve@example.com" {
			t.Fatalf("unexpected collected result %v", result)
		}
		if collected.GetFlow().GetState() != emailauthnv1.FlowState_FLOW_STATE_COMPLETED {
			t.Fatalf("collect answered flow %v", collected.GetFlow())
		}
		if _, err := f.publishable.sessions.RefreshSession(f.h.ctx, emailauthnv1.RefreshSessionRequest_builder{RefreshToken: proto.String(result.GetRefreshToken())}.Build()); err != nil {
			t.Fatalf("the collected refresh token does not refresh: %v", err)
		}
		_, err = f.collect(f.publishable, created, true)
		wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_COMPLETED)
		_, err = verify(token, emailauthnv1.LinkDecision_LINK_DECISION_APPROVE)
		wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_COMPLETED)
	})

	t.Run("deny cancels", func(t *testing.T) {
		created := startReturned("deny@example.com")
		denied, err := verify(linkToken(t, created.GetLink()), emailauthnv1.LinkDecision_LINK_DECISION_DENY)
		if err != nil {
			t.Fatal(err)
		}
		if !denied.GetDecided() {
			t.Fatalf("unexpected denial %v", denied)
		}
		if state := get(created).GetState(); state != emailauthnv1.FlowState_FLOW_STATE_CANCELLED {
			t.Fatalf("flow state after denial = %v, want CANCELLED", state)
		}
		_, err = f.advance(f.publishable, created, code(created.GetCode()))
		wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_EXPIRED)
	})

	t.Run("same browser completes directly", func(t *testing.T) {
		created := startReturned("same@example.com")
		verified, err := f.publishable.flows.VerifyEmailLink(f.h.ctx, emailauthnv1.VerifyEmailLinkRequest_builder{
			LinkToken: proto.String(linkToken(t, created.GetLink())),
			FlowToken: proto.String(created.GetFlowToken()),
		}.Build())
		if err != nil {
			t.Fatal(err)
		}
		if verified.HasApproval() || verified.GetResult().GetAccessToken() == "" || verified.GetFlow().GetState() != emailauthnv1.FlowState_FLOW_STATE_COMPLETED {
			t.Fatalf("unexpected same-browser verification %v", verified)
		}
		_, err = f.collect(f.publishable, created, true)
		wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_COMPLETED)
	})

	t.Run("GetFlow never returns tokens", func(t *testing.T) {
		created := startReturned("pure@example.com")
		if _, err := f.advance(f.publishable, created, code(created.GetCode())); err != nil {
			t.Fatal(err)
		}
		got, err := f.publishable.flows.GetFlow(f.h.ctx, emailauthnv1.GetFlowRequest_builder{Name: proto.String(created.GetFlow().GetName()), FlowToken: proto.String(created.GetFlowToken())}.Build())
		if err != nil {
			t.Fatal(err)
		}
		if got.GetFlow().GetState() != emailauthnv1.FlowState_FLOW_STATE_COMPLETED {
			t.Fatalf("unexpected flow %v", got.GetFlow())
		}
	})
}

func TestFlowIntentRules(t *testing.T) {
	f := newFlowWorld(t)
	f.w.allowSeveralEmails()
	signedIn := f.start(f.secret, emailauthnv1.CreateFlowRequest_builder{
		Intent:    emailauthnv1.FlowIntent_FLOW_INTENT_SIGN_IN.Enum(),
		Email:     proto.String("member@example.com"),
		SendEmail: returned(),
	})
	completed, err := f.advance(f.secret, signedIn, code(signedIn.GetCode()))
	if err != nil {
		t.Fatal(err)
	}
	user := f.h.sdk(completed.GetResult().GetAccessToken(), "")
	userName := completed.GetResult().GetUser().GetName()

	tests := map[string]struct {
		caller  sdk
		request emailauthnv1.CreateFlowRequest_builder
		code    connect.Code
		reason  emailauthnv1.ErrorReason
	}{
		"no intent": {caller: f.secret, request: emailauthnv1.CreateFlowRequest_builder{Email: proto.String("x@example.com")},
			code: connect.CodeInvalidArgument, reason: emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT},
		"reauthenticate without a user": {caller: f.publishable, request: emailauthnv1.CreateFlowRequest_builder{Intent: emailauthnv1.FlowIntent_FLOW_INTENT_REAUTHENTICATE.Enum()},
			code: connect.CodeInvalidArgument, reason: emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT},
		"publishable names a user": {caller: f.publishable, request: emailauthnv1.CreateFlowRequest_builder{Intent: emailauthnv1.FlowIntent_FLOW_INTENT_VERIFY_EMAIL.Enum(), User: proto.String(userName), Email: proto.String("y@example.com")},
			code: connect.CodePermissionDenied, reason: emailauthnv1.ErrorReason_ERROR_REASON_SECRET_KEY_REQUIRED},
		"publishable skips the session": {caller: f.publishable, request: emailauthnv1.CreateFlowRequest_builder{Intent: emailauthnv1.FlowIntent_FLOW_INTENT_SIGN_IN.Enum(), SkipSession: proto.Bool(true)},
			code: connect.CodePermissionDenied, reason: emailauthnv1.ErrorReason_ERROR_REASON_SECRET_KEY_REQUIRED},
		"publishable request ID": {caller: f.publishable, request: emailauthnv1.CreateFlowRequest_builder{Intent: emailauthnv1.FlowIntent_FLOW_INTENT_SIGN_IN.Enum(), RequestId: proto.String("r1")},
			code: connect.CodePermissionDenied, reason: emailauthnv1.ErrorReason_ERROR_REASON_SECRET_KEY_REQUIRED},
		"publishable returned delivery": {caller: f.publishable, request: emailauthnv1.CreateFlowRequest_builder{Intent: emailauthnv1.FlowIntent_FLOW_INTENT_SIGN_IN.Enum(), Email: proto.String("z@example.com"), SendEmail: returned()},
			code: connect.CodePermissionDenied, reason: emailauthnv1.ErrorReason_ERROR_REASON_SECRET_KEY_REQUIRED},
		"link identity": {caller: f.secret, request: emailauthnv1.CreateFlowRequest_builder{Intent: emailauthnv1.FlowIntent_FLOW_INTENT_LINK_IDENTITY.Enum(), User: proto.String(userName)},
			code: connect.CodeFailedPrecondition, reason: emailauthnv1.ErrorReason_ERROR_REASON_FACTOR_NOT_ENABLED},
		"reset without passwords": {caller: f.secret, request: emailauthnv1.CreateFlowRequest_builder{Intent: emailauthnv1.FlowIntent_FLOW_INTENT_RESET_PASSWORD.Enum(), Email: proto.String("member@example.com")},
			code: connect.CodeFailedPrecondition, reason: emailauthnv1.ErrorReason_ERROR_REASON_FACTOR_NOT_ENABLED},
		"user signs in": {caller: user, request: emailauthnv1.CreateFlowRequest_builder{Intent: emailauthnv1.FlowIntent_FLOW_INTENT_SIGN_IN.Enum(), Email: proto.String("member@example.com")},
			code: connect.CodePermissionDenied, reason: emailauthnv1.ErrorReason_ERROR_REASON_PERMISSION_DENIED},
		"user reauthenticates at another address": {caller: user, request: emailauthnv1.CreateFlowRequest_builder{Intent: emailauthnv1.FlowIntent_FLOW_INTENT_REAUTHENTICATE.Enum(), Email: proto.String("attacker@example.com")},
			code: connect.CodeInvalidArgument, reason: emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT},
		"user reauthenticates":     {caller: user, request: emailauthnv1.CreateFlowRequest_builder{Intent: emailauthnv1.FlowIntent_FLOW_INTENT_REAUTHENTICATE.Enum()}},
		"user verifies an address": {caller: user, request: emailauthnv1.CreateFlowRequest_builder{Intent: emailauthnv1.FlowIntent_FLOW_INTENT_VERIFY_EMAIL.Enum(), Email: proto.String("second@example.com")}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			created, err := tc.caller.flows.CreateFlow(f.h.ctx, tc.request.Build())
			if tc.reason == emailauthnv1.ErrorReason_ERROR_REASON_UNSPECIFIED {
				if err != nil {
					t.Fatal(err)
				}
				if created.GetFlow().GetStep() != emailauthnv1.FlowStep_FLOW_STEP_FIRST_FACTOR || created.GetFlowToken() == "" {
					t.Fatalf("unexpected flow %v", created.GetFlow())
				}
				return
			}
			wantReason(t, err, tc.code, tc.reason)
		})
	}
	if got := f.captured("attacker@example.com"); len(got) != 0 {
		t.Fatalf("%d emails went to an address the reauthenticating user named", len(got))
	}
}

func TestFlowRestartAsksCaptchaAgain(t *testing.T) {
	f := newFlowWorld(t)
	verifier := newFakeCaptcha(t)
	f.h.app.Dashboard.Captcha.Endpoints = map[captcha.Provider]string{captcha.Turnstile: verifier.server.URL}
	if _, err := f.w.console.abuse.UpdateAbuseRules(f.h.ctx, adminv1.UpdateAbuseRulesRequest_builder{
		AbuseRules: adminv1.AbuseRules_builder{
			Name:            proto.String(f.w.project + "/abuseRules"),
			CaptchaProvider: emailauthnv1.CaptchaProvider_CAPTCHA_PROVIDER_TURNSTILE.Enum(),
			CaptchaSecret:   proto.String("captcha-secret"),
			CaptchaSiteKey:  proto.String("0x4AAAAAAA-site"),
		}.Build(),
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"captcha_provider", "captcha_secret", "captcha_site_key"}},
	}.Build()); err != nil {
		t.Fatal(err)
	}
	created := f.start(f.publishable, emailauthnv1.CreateFlowRequest_builder{Intent: emailauthnv1.FlowIntent_FLOW_INTENT_SIGN_IN.Enum()})
	advance := func(input *emailauthnv1.FlowInput, token string) (*emailauthnv1.AdvanceFlowResponse, error) {
		return f.publishable.flows.AdvanceFlow(f.h.ctx, emailauthnv1.AdvanceFlowRequest_builder{
			Name:         proto.String(created.GetFlow().GetName()),
			FlowToken:    proto.String(created.GetFlowToken()),
			Input:        input,
			CaptchaToken: proto.String(token),
		}.Build())
	}
	identify := func(email, token string) (*emailauthnv1.AdvanceFlowResponse, error) {
		return advance(emailauthnv1.FlowInput_builder{Identify: emailauthnv1.IdentifyInput_builder{Email: proto.String(email)}.Build()}.Build(), token)
	}

	identified, err := identify("first@example.com", "good")
	if err != nil {
		t.Fatal(err)
	}
	if identified.GetFlow().GetCaptchaRequired() || len(f.captured("first@example.com")) != 1 {
		t.Fatalf("after its CAPTCHA: flow %v, %d emails", identified.GetFlow(), len(f.captured("first@example.com")))
	}
	restarted, err := f.advance(f.publishable, created, emailauthnv1.FlowInput_builder{Restart: &emptypb.Empty{}}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if !restarted.GetFlow().GetCaptchaRequired() {
		t.Fatalf("a restarted flow reads %v", restarted.GetFlow())
	}
	_, err = identify("second@example.com", "")
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_CAPTCHA_REQUIRED)
	if got := f.captured("second@example.com"); len(got) != 0 {
		t.Fatalf("one CAPTCHA sent %d emails to a second address", len(got))
	}
	if _, err := advance(emailauthnv1.FlowInput_builder{SendEmail: &emailauthnv1.SendEmailInput{}}.Build(), "good"); err != nil {
		t.Fatal(err)
	}
	if got := f.captured("second@example.com"); len(got) != 1 {
		t.Fatalf("%d emails to the second address after its own CAPTCHA, want 1", len(got))
	}
}

func TestCaptchaHoldsNoTransaction(t *testing.T) {
	f := newFlowWorld(t)
	asked, answer := make(chan struct{}), make(chan struct{})
	verifier := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(asked)
		<-answer
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	t.Cleanup(verifier.Close)
	if _, err := f.w.console.abuse.UpdateAbuseRules(f.h.ctx, adminv1.UpdateAbuseRulesRequest_builder{
		AbuseRules: adminv1.AbuseRules_builder{
			Name:            proto.String(f.w.project + "/abuseRules"),
			CaptchaProvider: emailauthnv1.CaptchaProvider_CAPTCHA_PROVIDER_TURNSTILE.Enum(),
			CaptchaSecret:   proto.String("captcha-secret"),
			CaptchaSiteKey:  proto.String("0x4AAAAAAA-site"),
		}.Build(),
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"captcha_provider", "captcha_secret", "captcha_site_key"}},
	}.Build()); err != nil {
		t.Fatal(err)
	}
	one, err := postgres.Open(f.h.ctx, f.h.dbURL, 1)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(one.Close)
	f.h.db = one
	f.h.restart(nil)
	f.h.app.Dashboard.Captcha.Endpoints = map[captcha.Provider]string{captcha.Turnstile: verifier.URL}

	release := sync.OnceFunc(func() { close(answer) })
	t.Cleanup(release)
	emailed := make(chan error, 1)
	go func() {
		req := signInFlowRequest("ada@example.com")
		req.SetCaptchaToken("good")
		_, err := f.publishable.flows.CreateFlow(f.h.ctx, req)
		emailed <- err
	}()
	select {
	case <-asked:
	case err := <-emailed:
		t.Fatalf("the flow answered %v before its CAPTCHA was verified", err)
	}
	ctx, cancel := context.WithTimeout(f.h.ctx, 5*time.Second)
	defer cancel()
	if _, err := f.publishable.config.GetProjectConfig(ctx, &emailauthnv1.GetProjectConfigRequest{}); err != nil {
		t.Errorf("another request while the CAPTCHA provider answers: %v", err)
	}
	release()
	if err := <-emailed; err != nil {
		t.Fatal(err)
	}
	if got := f.captured("ada@example.com"); len(got) != 1 {
		t.Fatalf("%d emails after the CAPTCHA, want 1", len(got))
	}
}

func TestSuppressedAddressIsNotEmailed(t *testing.T) {
	const suppressed = "bounced@example.com"
	f := newFlowWorld(t)
	f.w.allowSeveralEmails()
	in := f.h.flowSignIn(f.secret, "ada@example.com")
	user := f.h.sdk(in.GetAccessToken(), "")
	bounced := f.h.flowSignIn(f.secret, suppressed)
	if _, err := f.h.db.UpsertSuppression(f.h.ctx, sqlc.UpsertSuppressionParams{ProjectID: mustID(t, f.w.project), Email: suppressed, Reason: "bounce"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.h.db.UpsertSuppression(f.h.ctx, sqlc.UpsertSuppressionParams{ProjectID: mustID(t, f.w.project), Email: "dead@example.com", Reason: "bounce"}); err != nil {
		t.Fatal(err)
	}
	backend := func(intent emailauthnv1.FlowIntent) emailauthnv1.CreateFlowRequest_builder {
		b := addressFlow(intent, "dead@example.com")
		b.User = proto.String(in.GetUser().GetName())
		return b
	}
	byHand := backend(verifyEmail)
	byHand.SendEmail = returned()
	tests := map[string]struct {
		caller  sdk
		request emailauthnv1.CreateFlowRequest_builder
		refused bool
		usable  bool
	}{
		"a user verifies it":                       {caller: user, request: addressFlow(verifyEmail, "dead@example.com")},
		"a user changes to it":                     {caller: user, request: addressFlow(changeEmail, "dead@example.com")},
		"a backend verifies it":                    {caller: f.secret, request: backend(verifyEmail), refused: true},
		"a backend changes to it":                  {caller: f.secret, request: backend(changeEmail), refused: true},
		"a backend verifies it and sends the code": {caller: f.secret, request: byHand, usable: true},
		"its own user reauthenticates":             {caller: f.h.sdk(bounced.GetAccessToken(), ""), request: emailauthnv1.CreateFlowRequest_builder{Intent: emailauthnv1.FlowIntent_FLOW_INTENT_REAUTHENTICATE.Enum(), SendEmail: &emailauthnv1.SendEmailInput{}}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			before := len(f.captured(suppressed)) + len(f.captured("dead@example.com"))
			created, err := tc.caller.flows.CreateFlow(f.h.ctx, tc.request.Build())
			if after := len(f.captured(suppressed)) + len(f.captured("dead@example.com")); after != before {
				t.Errorf("%d emails went to a suppressed address", after-before)
			}
			if tc.refused {
				wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_EMAIL_SUPPRESSED)
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if tc.usable {
				if _, err := f.advance(tc.caller, created, code(created.GetCode())); err != nil {
					t.Fatalf("the returned code: %v", err)
				}
				return
			}
			if !created.GetFlow().HasEmailChallenge() {
				t.Fatalf("the flow shows the address is suppressed: %v", created.GetFlow())
			}
			_, err = f.advance(tc.caller, created, code("000000"))
			wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_CODE_INCORRECT)
		})
	}
}

func TestEmailSignInOff(t *testing.T) {
	p := newPasswordWorld(t)
	p.w.allowSeveralEmails()
	const ada = "ada@example.com"
	p.withPassword(ada, goodPassword)
	open := p.h.returnedFlow(p.secret, ada)
	in := completed(t)(p.advance(p.publishable, p.signIn(p.publishable, ada), pwInput(goodPassword)))
	user := p.h.sdk(in.GetAccessToken(), "")
	p.policy("email_enabled = FALSE")

	sending := addressFlow(emailauthnv1.FlowIntent_FLOW_INTENT_SIGN_IN, ada)
	off := emailauthnv1.ErrorReason_ERROR_REASON_FACTOR_NOT_ENABLED
	t.Run("a sign-in that asks for an email", func(t *testing.T) {
		for name, caller := range map[string]sdk{"secret": p.secret, "publishable": p.publishable} {
			before := len(p.captured(ada))
			_, err := caller.flows.CreateFlow(p.h.ctx, sending.Build())
			wantReason(t, err, connect.CodeFailedPrecondition, off)
			if len(p.captured(ada)) != before {
				t.Fatalf("a %s key's sign-in emailed %s", name, ada)
			}
		}
		_, err := p.advance(p.publishable, p.signIn(p.publishable, ada), emailauthnv1.FlowInput_builder{SendEmail: &emailauthnv1.SendEmailInput{}}.Build())
		wantReason(t, err, connect.CodeFailedPrecondition, off)
	})
	t.Run("a sign-in emailed before it was turned off", func(t *testing.T) {
		wantReason(t, p.approve(open), connect.CodeFailedPrecondition, off)
		_, err := p.advance(p.secret, open, code(open.GetCode()))
		wantReason(t, err, connect.CodeFailedPrecondition, off)
	})
	t.Run("a password sign-in", func(t *testing.T) {
		completed(t)(p.advance(p.publishable, p.signIn(p.publishable, ada), pwInput(goodPassword)))
	})

	emails := map[string]struct {
		caller  sdk
		request emailauthnv1.CreateFlowRequest_builder
		address string
		then    *emailauthnv1.FlowInput
	}{
		"verify an address":  {caller: user, request: addressFlow(verifyEmail, "second@example.com"), address: "second@example.com"},
		"change the address": {caller: user, request: addressFlow(changeEmail, "next@example.com"), address: "next@example.com"},
		"reset the password": {caller: p.publishable, request: addressFlow(emailauthnv1.FlowIntent_FLOW_INTENT_RESET_PASSWORD, "reset@example.com"), address: "reset@example.com", then: newPasswordInput(otherPassword)},
	}
	p.withPassword("reset@example.com", goodPassword)
	for name, tc := range emails {
		t.Run(name, func(t *testing.T) {
			created := p.start(tc.caller, tc.request)
			advanced, err := p.advance(tc.caller, created, code(p.lastProjectCode(tc.address)))
			if err == nil && tc.then != nil {
				advanced, err = p.advance(tc.caller, created, tc.then)
			}
			if err != nil {
				t.Fatal(err)
			}
			if advanced.GetFlow().GetState() != emailauthnv1.FlowState_FLOW_STATE_COMPLETED {
				t.Fatalf("the emailed code left %v", advanced.GetFlow())
			}
		})
	}
}

func TestFlowCreatesUsersOnlyOnSignIn(t *testing.T) {
	f := newFlowWorld(t)
	member := f.createUser("member@example.com", false)
	signIn := func(caller sdk, email string) (*emailauthnv1.AdvanceFlowResponse, error) {
		t.Helper()
		created, err := caller.flows.CreateFlow(f.h.ctx, emailauthnv1.CreateFlowRequest_builder{
			Intent:    emailauthnv1.FlowIntent_FLOW_INTENT_SIGN_IN.Enum(),
			Email:     proto.String(email),
			SendEmail: returned(),
		}.Build())
		if err != nil {
			return nil, err
		}
		return f.advance(caller, created, code(created.GetCode()))
	}

	t.Run("sign-in of a new address with sign-ups allowed creates one user", func(t *testing.T) {
		before := f.userCount()
		done, err := signIn(f.secret, "new@example.com")
		if err != nil {
			t.Fatal(err)
		}
		if !done.GetResult().GetUserCreated() || f.userCount() != before+1 {
			t.Fatalf("user_created %v, users %d → %d", done.GetResult().GetUserCreated(), before, f.userCount())
		}
	})

	t.Run("sign-in of a known address creates none", func(t *testing.T) {
		before := f.userCount()
		done, err := signIn(f.secret, "member@example.com")
		if err != nil {
			t.Fatal(err)
		}
		if done.GetResult().GetUserCreated() || done.GetResult().GetUser().GetName() != member.GetName() || f.userCount() != before {
			t.Fatalf("unexpected result %v", done.GetResult())
		}
	})

	t.Run("verifying an address adds it to the user", func(t *testing.T) {
		f.w.allowSeveralEmails()
		before := f.userCount()
		created := f.start(f.secret, emailauthnv1.CreateFlowRequest_builder{
			Intent:    emailauthnv1.FlowIntent_FLOW_INTENT_VERIFY_EMAIL.Enum(),
			User:      proto.String(member.GetName()),
			Email:     proto.String("member.work@example.com"),
			SendEmail: returned(),
		})
		done, err := f.advance(f.secret, created, code(created.GetCode()))
		if err != nil {
			t.Fatal(err)
		}
		if done.GetResult().GetUserCreated() || done.GetResult().GetUser().GetName() != member.GetName() || done.GetResult().HasSession() || f.userCount() != before {
			t.Fatalf("unexpected result %v", done.GetResult())
		}
		emails, err := f.secret.userEmails.ListUserEmails(f.h.ctx, emailauthnv1.ListUserEmailsRequest_builder{Parent: proto.String(member.GetName())}.Build())
		if err != nil {
			t.Fatal(err)
		}
		found := slices.ContainsFunc(emails.GetUserEmails(), func(e *emailauthnv1.UserEmail) bool {
			return e.GetAddress() == "member.work@example.com" && e.HasVerifyTime()
		})
		if !found {
			t.Fatalf("verified address missing from %v", emails.GetUserEmails())
		}
		done, err = signIn(f.secret, "member.work@example.com")
		if err != nil {
			t.Fatal(err)
		}
		if done.GetResult().GetUser().GetName() != member.GetName() || done.GetResult().GetUser().GetEmail() != "member@example.com" {
			t.Fatalf("a sign-in by the secondary address answered %v", done.GetResult().GetUser())
		}
	})

	t.Run("reauthentication creates none", func(t *testing.T) {
		done, err := signIn(f.secret, "member@example.com")
		if err != nil {
			t.Fatal(err)
		}
		before := f.userCount()
		created := f.start(f.secret, emailauthnv1.CreateFlowRequest_builder{
			Intent:    emailauthnv1.FlowIntent_FLOW_INTENT_REAUTHENTICATE.Enum(),
			Session:   proto.String(done.GetResult().GetSession().GetName()),
			SendEmail: returned(),
		})
		again, err := f.advance(f.secret, created, code(created.GetCode()))
		if err != nil {
			t.Fatal(err)
		}
		if again.GetResult().GetUserCreated() || again.GetResult().GetSession().GetName() != done.GetResult().GetSession().GetName() || again.GetResult().GetAccessToken() == "" || f.userCount() != before {
			t.Fatalf("unexpected reauthentication %v", again.GetResult())
		}
	})

	t.Run("sign-ups disabled creates none", func(t *testing.T) {
		f.setSignUps(false)
		defer f.setSignUps(true)
		before := f.userCount()
		_, err := signIn(f.secret, "late@example.com")
		wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_SIGN_UPS_DISABLED)
		created := f.start(f.publishable, emailauthnv1.CreateFlowRequest_builder{Intent: emailauthnv1.FlowIntent_FLOW_INTENT_SIGN_IN.Enum(), Email: proto.String("late@example.com")})
		_, err = f.advance(f.publishable, created, code("000000"))
		wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_CODE_INCORRECT)
		if f.userCount() != before {
			t.Fatal("a refused sign-in created a user")
		}
	})
}

var dashboardLink = regexp.MustCompile(`token=(ea_lt_[A-Za-z0-9_-]+)`)

func TestDashboardSignInApprovedElsewhere(t *testing.T) {
	h := newHarness(t, nil)
	original := h.browser()
	before := len(h.outbox.to("owner@example.com"))
	started := original.startSignIn("owner@example.com")
	messages := h.outbox.to("owner@example.com")
	if len(messages) != before+1 {
		t.Fatalf("%d sign-in emails, want 1", len(messages)-before)
	}
	match := dashboardLink.FindStringSubmatch(messages[len(messages)-1].Text)
	if match == nil {
		t.Fatalf("no link in the sign-in email:\n%s", messages[len(messages)-1].Text)
	}
	elsewhere := h.browser()
	_, err := elsewhere.signIns.GetSignIn(h.ctx, dashboardv1.GetSignInRequest_builder{Name: proto.String(started.GetName())}.Build())
	wantReason(t, err, connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_TOKEN_INVALID)

	shown, err := elsewhere.signIns.VerifySignInLink(h.ctx, dashboardv1.VerifySignInLinkRequest_builder{LinkToken: proto.String(match[1])}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if !shown.GetApproval().GetApprovable() || shown.GetDecided() || shown.HasSignIn() {
		t.Fatalf("unexpected approval %v", shown)
	}
	approved, err := elsewhere.signIns.VerifySignInLink(h.ctx, dashboardv1.VerifySignInLinkRequest_builder{
		LinkToken: proto.String(match[1]),
		Decision:  emailauthnv1.LinkDecision_LINK_DECISION_APPROVE.Enum(),
	}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if !approved.GetDecided() || approved.HasSignIn() {
		t.Fatalf("unexpected approval answer %v", approved)
	}
	_, err = elsewhere.accounts.GetAccount(h.ctx, &dashboardv1.GetAccountRequest{})
	wantReason(t, err, connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_UNAUTHENTICATED)

	polled, err := original.signIns.GetSignIn(h.ctx, dashboardv1.GetSignInRequest_builder{Name: proto.String(started.GetName())}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if polled.GetSignIn().GetFlow().GetState() != emailauthnv1.FlowState_FLOW_STATE_COMPLETED {
		t.Fatalf("the original browser sees %v", polled.GetSignIn().GetFlow().GetState())
	}
	_, err = original.accounts.GetAccount(h.ctx, &dashboardv1.GetAccountRequest{})
	wantReason(t, err, connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_UNAUTHENTICATED)
	collect := func(confirmed bool) error {
		_, err := original.signIns.AdvanceSignIn(h.ctx, dashboardv1.AdvanceSignInRequest_builder{
			Name:    proto.String(started.GetName()),
			Collect: emailauthnv1.CollectInput_builder{Confirmed: proto.Bool(confirmed)}.Build(),
		}.Build())
		return err
	}
	wantReason(t, collect(false), connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_CONFIRMATION_REQUIRED)
	_, err = original.accounts.GetAccount(h.ctx, &dashboardv1.GetAccountRequest{})
	wantReason(t, err, connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_UNAUTHENTICATED)
	if err := collect(true); err != nil {
		t.Fatal(err)
	}
	account, err := original.accounts.GetAccount(h.ctx, &dashboardv1.GetAccountRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if !account.GetAccount().GetInstanceAdmin() || account.GetAccount().GetEmail() != "owner@example.com" {
		t.Fatalf("unexpected account %v", account.GetAccount())
	}
	wantReason(t, collect(true), connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_COMPLETED)
}
