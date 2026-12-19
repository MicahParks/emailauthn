//go:build integration

package app_test

import (
	"slices"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"

	dashboardv1 "github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/internal/credential/totp"
	"github.com/MicahParks/emailauthn/internal/postgres"
)

func TestDashboardAccountAuthenticatorApp(t *testing.T) {
	const email = "owner@example.com"
	h := newHarness(t, nil)
	system, err := h.db.GetSystemProject(h.ctx)
	if err != nil {
		t.Fatal(err)
	}
	advance := func(b *browser, name string, in *emailauthnv1.FlowInput) (*dashboardv1.AdvanceSignInResponse, error) {
		return b.signIns.AdvanceSignIn(h.ctx, dashboardv1.AdvanceSignInRequest_builder{Name: proto.String(name), Input: in}.Build())
	}
	emailProof := func() (*browser, string) {
		t.Helper()
		b := h.browser()
		before := h.mark(email)
		started := b.startSignIn(email)
		proved, err := advance(b, started.GetName(), code(h.lastCode(email, before)))
		if err != nil {
			t.Fatal(err)
		}
		if got := proved.GetSignIn().GetFlow(); got.GetStep() != emailauthnv1.FlowStep_FLOW_STEP_SECOND_FACTOR {
			t.Fatalf("an enrolled account's sign-in: %v", got)
		}
		return b, started.GetName()
	}
	secondFactor := func(in *emailauthnv1.FlowInput) *browser {
		t.Helper()
		b, name := emailProof()
		signedIn, err := advance(b, name, in)
		if err != nil {
			t.Fatal(err)
		}
		if got := signedIn.GetSignIn().GetFlow(); got.GetState() != emailauthnv1.FlowState_FLOW_STATE_COMPLETED {
			t.Fatalf("after the second factor: %v", got)
		}
		return b
	}
	begin := func(b *browser) (*dashboardv1.BeginTotpEnrollmentResponse, error) {
		return b.accounts.BeginTotpEnrollment(h.ctx, &dashboardv1.BeginTotpEnrollmentRequest{})
	}
	confirm := func(b *browser, code string) (*dashboardv1.ConfirmTotpEnrollmentResponse, error) {
		return b.accounts.ConfirmTotpEnrollment(h.ctx, dashboardv1.ConfirmTotpEnrollmentRequest_builder{Code: proto.String(code)}.Build())
	}
	regenerate := func(b *browser) (*dashboardv1.RegenerateRecoveryCodesResponse, error) {
		return b.accounts.RegenerateRecoveryCodes(h.ctx, &dashboardv1.RegenerateRecoveryCodesRequest{})
	}
	enroll := func(b *browser) ([]byte, []string) {
		t.Helper()
		begun, err := begin(b)
		if err != nil {
			t.Fatal(err)
		}
		key := decodeTotpSecret(t, begun.GetEnrollment())
		confirmed, err := confirm(b, authenticatorCode(h, key, 0))
		if err != nil {
			t.Fatal(err)
		}
		h.clock.Advance(totp.Period)
		return key, confirmed.GetRecoveryCodes()
	}
	credentials := func(b *browser) *emailauthnv1.UserCredentials {
		t.Helper()
		account, err := b.accounts.GetAccount(h.ctx, &dashboardv1.GetAccountRequest{})
		if err != nil {
			t.Fatal(err)
		}
		return account.GetCredentials()
	}
	wantEvents := func(eventType string, count int) {
		t.Helper()
		got := h.events(eventType)
		want := slices.Repeat([]recorded{{actorKind: "user", actorLabel: email, source: "dashboard"}}, count)
		if !slices.Equal(got, want) {
			t.Fatalf("%s events: %v", eventType, got)
		}
	}
	wantReauthentication := func(b *browser) {
		t.Helper()
		_, err := begin(b)
		wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_REAUTHENTICATION_REQUIRED)
		_, err = confirm(b, "123456")
		wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_REAUTHENTICATION_REQUIRED)
		_, err = regenerate(b)
		wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_REAUTHENTICATION_REQUIRED)
	}

	stale := h.signedIn(email)
	if got := credentials(stale); got.GetTotpEnrolled() || got.GetMfaEnrolled() || got.GetRecoveryCodesRemaining() != 0 {
		t.Fatalf("a new account's credentials: %v", got)
	}
	_, err = regenerate(stale)
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_TOTP_NOT_ENROLLED)
	_, err = confirm(stale, "")
	wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
	_, err = confirm(stale, "123456")
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_TOTP_ENROLLMENT_EXPIRED)
	begun, err := begin(stale)
	if err != nil {
		t.Fatal(err)
	}
	abandoned := decodeTotpSecret(t, begun.GetEnrollment())
	_, err = confirm(stale, authenticatorCode(h, abandoned, 3))
	wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_TOTP_INCORRECT)

	h.clock.Advance(time.Hour)
	wantReauthentication(stale)

	first := h.signedIn(email)
	elsewhere := h.signedIn(email)
	_, err = confirm(first, authenticatorCode(h, abandoned, 0))
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_TOTP_ENROLLMENT_EXPIRED)
	key, issued := enroll(first)
	if len(issued) != totp.RecoveryCodeCount {
		t.Fatalf("the first enrollment returned %d recovery codes", len(issued))
	}
	if got := credentials(first); !got.GetTotpEnrolled() || !got.GetMfaEnrolled() || got.GetRecoveryCodesRemaining() != totp.RecoveryCodeCount {
		t.Fatalf("an enrolled account's credentials: %v", got)
	}
	wantEvents("mfa.totp_enrolled", 1)
	wantEvents("mfa.recovery_codes_generated", 1)
	wantEvents("session.reauthenticated", 1)
	raised, err := postgres.Strings(h.ctx, h.db, `SELECT s.aal || ' ' || array_to_string(s.amr, ' ') FROM security_event e JOIN session s ON s.id = e.session_id WHERE e.type = 'session.reauthenticated'`)
	if err != nil || !slices.Equal(raised, []string{"2 email otp mfa"}) {
		t.Fatalf("the session that set up the app: %v (%v)", raised, err)
	}
	regenerated, err := regenerate(first)
	if err != nil {
		t.Fatalf("new recovery codes right after setup: %v", err)
	}
	if got := regenerated.GetRecoveryCodes(); len(got) != totp.RecoveryCodeCount || slices.Contains(got, issued[0]) {
		t.Fatalf("regenerating returned %v", got)
	}
	wantEvents("mfa.recovery_codes_generated", 2)
	wantReauthentication(elsewhere)
	h.clock.Advance(time.Hour)
	wantReauthentication(first)

	second := secondFactor(totpInput(authenticatorCode(h, key, 0)))
	regenerated, err = regenerate(second)
	if err != nil {
		t.Fatal(err)
	}
	replaced := regenerated.GetRecoveryCodes()
	if len(replaced) != totp.RecoveryCodeCount || slices.Contains(replaced, issued[0]) {
		t.Fatalf("regenerating returned %v", replaced)
	}
	wantEvents("mfa.recovery_codes_generated", 3)
	recovered, name := emailProof()
	_, err = advance(recovered, name, recoveryInput(issued[0]))
	wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_RECOVERY_CODE_INCORRECT)
	if signedIn, err := advance(recovered, name, recoveryInput(replaced[0])); err != nil || signedIn.GetSignIn().GetFlow().GetState() != emailauthnv1.FlowState_FLOW_STATE_COMPLETED {
		t.Fatalf("a sign-in with a current recovery code: %v (%v)", signedIn.GetSignIn().GetFlow(), err)
	}

	if _, again := enroll(recovered); len(again) != 0 {
		t.Fatalf("replacing the app returned %d recovery codes", len(again))
	}
	wantEvents("mfa.totp_enrolled", 2)
	wantEvents("session.reauthenticated", 1)
	if got := credentials(recovered); !got.GetTotpEnrolled() || got.GetRecoveryCodesRemaining() != totp.RecoveryCodeCount-1 {
		t.Fatalf("after replacing the app: %v", got)
	}

	setPolicy(h, system.ID, "off", false)
	_, err = begin(recovered)
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FACTOR_NOT_ENABLED)
}
