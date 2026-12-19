//go:build integration

package app_test

import (
	"encoding/base32"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	dashboardv1 "github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/v1/emailauthnv1connect"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/credential/totp"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/postgres"
)

type totpWorld struct {
	*flowWorld
	project uuid.UUID
	totps   emailauthnv1connect.TotpServiceClient
}

func newTotpWorld(t *testing.T, mfa string) *totpWorld {
	t.Helper()
	f := newFlowWorld(t)
	w := &totpWorld{flowWorld: f, project: mustID(t, f.w.project), totps: totpClient(f.h, f.w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET))}
	w.policy(mfa, false)
	if _, err := f.h.db.UpdateAbuseRules(f.h.ctx, sqlc.UpdateAbuseRulesParams{ChallengesPerEmailPerHour: new(int32(1000)), ChallengesPerIpPerHour: new(int32(1000)), ProjectID: w.project}); err != nil {
		t.Fatal(err)
	}
	return w
}

func totpClient(h *harness, key string) emailauthnv1connect.TotpServiceClient {
	return emailauthnv1connect.NewTotpServiceClient(rpcClient(&http.Client{Transport: keyTransport{key: key}}, h.api))
}

func (w *totpWorld) policy(mfa string, password bool) {
	w.h.t.Helper()
	setPolicy(w.h, w.project, mfa, password)
}

func setPolicy(h *harness, project uuid.UUID, mfa string, password bool) {
	h.t.Helper()
	if err := postgres.Exec(h.ctx, h.db, `UPDATE sign_in_policy SET mfa = $2, mfa_totp = TRUE, password_enabled = $3 WHERE project_id = $1`, project, mfa, password); err != nil {
		h.t.Fatal(err)
	}
}

func authenticatorCode(h *harness, key []byte, offset int64) string {
	return totp.Code(key, totp.Step(h.clock.Now())+offset)
}

func decodeTotpSecret(t *testing.T, e *emailauthnv1.TotpEnrollment) []byte {
	t.Helper()
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(e.GetSecret())
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(e.GetOtpauthUri())
	if err != nil || u.Query().Get("secret") != e.GetSecret() || !e.HasExpireTime() {
		t.Fatalf("enrollment %v", e)
	}
	return key
}

func issuer(t *testing.T, e *emailauthnv1.TotpEnrollment) string {
	t.Helper()
	u, err := url.Parse(e.GetOtpauthUri())
	if err != nil {
		t.Fatal(err)
	}
	return u.Query().Get("issuer")
}

func (w *totpWorld) enroll(client emailauthnv1connect.TotpServiceClient, user string) ([]byte, []string) {
	w.h.t.Helper()
	begun, err := client.BeginTotpEnrollment(w.h.ctx, emailauthnv1.BeginTotpEnrollmentRequest_builder{Parent: proto.String(user)}.Build())
	if err != nil {
		w.h.t.Fatal(err)
	}
	key := decodeTotpSecret(w.h.t, begun.GetEnrollment())
	confirmed, err := client.ConfirmTotpEnrollment(w.h.ctx, emailauthnv1.ConfirmTotpEnrollmentRequest_builder{
		Parent: proto.String(user),
		Code:   proto.String(authenticatorCode(w.h, key, 0)),
	}.Build())
	if err != nil {
		w.h.t.Fatal(err)
	}
	if confirmed.GetTotpFactor().GetName() != user+"/totpFactor" || !confirmed.GetTotpFactor().HasConfirmTime() {
		w.h.t.Fatalf("confirmed %v", confirmed.GetTotpFactor())
	}
	w.h.clock.Advance(totp.Period)
	return key, confirmed.GetRecoveryCodes()
}

func (w *totpWorld) firstFactor(caller sdk, email string) (*emailauthnv1.CreateFlowResponse, *emailauthnv1.AdvanceFlowResponse) {
	w.h.t.Helper()
	created := w.start(caller, emailauthnv1.CreateFlowRequest_builder{
		Intent:    emailauthnv1.FlowIntent_FLOW_INTENT_SIGN_IN.Enum(),
		Email:     proto.String(email),
		SendEmail: returned(),
	})
	advanced, err := w.advance(caller, created, code(created.GetCode()))
	if err != nil {
		w.h.t.Fatal(err)
	}
	return created, advanced
}

func (w *totpWorld) atSecondFactor(email string) *emailauthnv1.CreateFlowResponse {
	w.h.t.Helper()
	created, advanced := w.firstFactor(w.secret, email)
	if advanced.HasResult() || advanced.GetFlow().GetStep() != emailauthnv1.FlowStep_FLOW_STEP_SECOND_FACTOR {
		w.h.t.Fatalf("after the email code: %v", advanced.GetFlow())
	}
	return created
}

func totpInput(value string) *emailauthnv1.FlowInput {
	return emailauthnv1.FlowInput_builder{TotpCode: proto.String(value)}.Build()
}

func recoveryInput(value string) *emailauthnv1.FlowInput {
	return emailauthnv1.FlowInput_builder{RecoveryCode: proto.String(value)}.Build()
}

func wantAssurance(t *testing.T, r *emailauthnv1.SignInResult, aal int32, amr ...string) {
	t.Helper()
	if r == nil || r.GetSession().GetAal() != aal || !slices.Equal(r.GetSession().GetAmr(), amr) {
		t.Fatalf("session %v, want aal %d amr %v", r.GetSession(), aal, amr)
	}
	claims := tokenClaims(t, r.GetAccessToken())
	var gotAMR []string
	for _, v := range claims["amr"].([]any) {
		gotAMR = append(gotAMR, v.(string))
	}
	if want := identity.ACR(int16(aal)); claims["acr"] != want || !slices.Equal(gotAMR, amr) {
		t.Fatalf("access token acr %v amr %v, want %q %v", claims["acr"], gotAMR, want, amr)
	}
}

func errorDetail[T proto.Message](t *testing.T, err error) T {
	t.Helper()
	var zero T
	var connectErr *connect.Error
	if !errors.As(err, &connectErr) {
		t.Fatalf("%v is not a Connect error", err)
	}
	for _, d := range connectErr.Details() {
		message, err := connectproto.UnmarshalErrorDetail(d)
		if err != nil {
			t.Fatal(err)
		}
		if m, ok := message.(T); ok {
			return m
		}
	}
	return zero
}

func TestTotpSecondFactor(t *testing.T) {
	w := newTotpWorld(t, "optional")
	const email = "ada@example.com"
	user := w.createUser(email, false)

	_, plain := w.firstFactor(w.secret, email)
	wantAssurance(t, plain.GetResult(), 1, identity.AMREmail)

	key, codes := w.enroll(w.totps, user.GetName())
	if len(codes) != totp.RecoveryCodeCount {
		t.Fatalf("%d recovery codes, want %d", len(codes), totp.RecoveryCodeCount)
	}

	created, first := w.firstFactor(w.secret, email)
	if got := first.GetFlow(); first.HasResult() || got.GetStep() != emailauthnv1.FlowStep_FLOW_STEP_SECOND_FACTOR || got.GetRequiredAal() != 2 ||
		!slices.Equal(got.GetFactors(), []emailauthnv1.AuthFactor{emailauthnv1.AuthFactor_AUTH_FACTOR_TOTP, emailauthnv1.AuthFactor_AUTH_FACTOR_RECOVERY_CODE}) {
		t.Fatalf("after the email code: %v", got)
	}
	wrong, err := w.advance(w.secret, created, totpInput(authenticatorCode(w.h, key, 2)))
	wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_TOTP_INCORRECT)
	if wrong != nil {
		t.Fatal("a wrong code answered a flow")
	}
	shown, err := w.flows().GetFlow(w.h.ctx, emailauthnv1.GetFlowRequest_builder{Name: proto.String(created.GetFlow().GetName()), FlowToken: proto.String(created.GetFlowToken())}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if shown.GetFlow().GetRemainingAttempts() != first.GetFlow().GetRemainingAttempts()-1 {
		t.Fatalf("remaining attempts %d after a wrong code, from %d", shown.GetFlow().GetRemainingAttempts(), first.GetFlow().GetRemainingAttempts())
	}
	signedIn, err := w.advance(w.secret, created, totpInput(authenticatorCode(w.h, key, 0)))
	if err != nil {
		t.Fatal(err)
	}
	wantAssurance(t, signedIn.GetResult(), 2, identity.AMREmail, identity.AMROTP, identity.AMRMFA)

	t.Run("a spent step is refused in another flow", func(t *testing.T) {
		_, err := w.advance(w.secret, w.atSecondFactor(email), totpInput(authenticatorCode(w.h, key, 0)))
		wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_TOTP_INCORRECT)
	})

	t.Run("one step of skew either way", func(t *testing.T) {
		w.h.clock.Advance(3 * totp.Period)
		tests := []struct {
			offset int64
			ok     bool
		}{{offset: -2}, {offset: -1, ok: true}, {offset: 1, ok: true}, {offset: 2}}
		for _, tc := range tests {
			_, err := w.advance(w.secret, w.atSecondFactor(email), totpInput(authenticatorCode(w.h, key, tc.offset)))
			if tc.ok != (err == nil) {
				t.Fatalf("offset %d: %v", tc.offset, err)
			}
		}
	})

	t.Run("recovery codes are single use", func(t *testing.T) {
		done, err := w.advance(w.secret, w.atSecondFactor(email), recoveryInput(codes[0]))
		if err != nil {
			t.Fatal(err)
		}
		wantAssurance(t, done.GetResult(), 2, identity.AMREmail, identity.AMRRecovery, identity.AMRMFA)
		_, err = w.advance(w.secret, w.atSecondFactor(email), recoveryInput(codes[0]))
		wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_RECOVERY_CODE_INCORRECT)
		typed := strings.ToUpper(strings.ReplaceAll(codes[1], "-", " "))
		if _, err := w.advance(w.secret, w.atSecondFactor(email), recoveryInput(typed)); err != nil {
			t.Fatalf("a code typed in upper case with spaces: %v", err)
		}
	})

	types, err := postgres.Strings(w.h.ctx, w.h.db, `SELECT type FROM security_event WHERE project_id = $1 AND user_id = $2 ORDER BY id`, w.project, mustID(t, user.GetName()))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"mfa.totp_enrolled", "mfa.recovery_codes_generated", "sign_in.failed", "mfa.recovery_code_used"} {
		if !slices.Contains(types, want) {
			t.Fatalf("no %s among %v", want, types)
		}
	}
}

func (w *totpWorld) flows() emailauthnv1connect.FlowServiceClient {
	return w.secret.flows
}

func TestTotpEnrollAtSignIn(t *testing.T) {
	w := newTotpWorld(t, "required")
	const email = "new@example.com"
	created, first := w.firstFactor(w.secret, email)
	got := first.GetFlow()
	if first.HasResult() || got.GetStep() != emailauthnv1.FlowStep_FLOW_STEP_ENROLL || !got.GetEnrollment().GetRequired() || got.GetSkippable() ||
		!slices.Equal(got.GetEnrollment().GetFactors(), []emailauthnv1.AuthFactor{emailauthnv1.AuthFactor_AUTH_FACTOR_TOTP}) {
		t.Fatalf("a new user under required MFA: %v", got)
	}
	_, err := w.advance(w.secret, created, emailauthnv1.FlowInput_builder{Skip: &emptypb.Empty{}}.Build())
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_STEP_INVALID)
	_, err = w.advance(w.secret, created, totpInput("123456"))
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_STEP_INVALID)
	_, err = w.advance(w.secret, created, emailauthnv1.FlowInput_builder{ConfirmTotpEnrollment: proto.String("123456")}.Build())
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_TOTP_ENROLLMENT_EXPIRED)

	begun, err := w.advance(w.secret, created, emailauthnv1.FlowInput_builder{BeginTotpEnrollment: &emptypb.Empty{}}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if begun.GetFlow().GetStep() != emailauthnv1.FlowStep_FLOW_STEP_ENROLL || !begun.HasTotpEnrollment() {
		t.Fatalf("after beginning: %v", begun)
	}
	if got := issuer(t, begun.GetTotpEnrollment()); got != "Storefront" {
		t.Fatalf("issuer %q, want the project's product name", got)
	}
	key := decodeTotpSecret(t, begun.GetTotpEnrollment())
	_, err = w.advance(w.secret, created, emailauthnv1.FlowInput_builder{ConfirmTotpEnrollment: proto.String(authenticatorCode(w.h, key, 3))}.Build())
	wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_TOTP_INCORRECT)
	done, err := w.advance(w.secret, created, emailauthnv1.FlowInput_builder{ConfirmTotpEnrollment: proto.String(authenticatorCode(w.h, key, 0))}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if len(done.GetRecoveryCodes()) != totp.RecoveryCodeCount || !done.GetResult().GetUserCreated() {
		t.Fatalf("enrollment at sign-in: %d recovery codes, result %v", len(done.GetRecoveryCodes()), done.GetResult())
	}
	wantAssurance(t, done.GetResult(), 2, identity.AMREmail, identity.AMROTP, identity.AMRMFA)

	w.h.clock.Advance(totp.Period)
	next := w.atSecondFactor(email)
	again, err := w.advance(w.secret, next, totpInput(authenticatorCode(w.h, key, 0)))
	if err != nil {
		t.Fatal(err)
	}
	if len(again.GetRecoveryCodes()) != 0 || again.HasTotpEnrollment() {
		t.Fatal("a later sign-in returned enrollment material")
	}
}

func TestTotpHiddenBeforeFirstFactor(t *testing.T) {
	w := newTotpWorld(t, "optional")
	enrolled := w.createUser("enrolled@example.com", false)
	w.createUser("plain@example.com", false)
	w.enroll(w.totps, enrolled.GetName())
	w.setSignUps(false)

	type answer struct {
		step    emailauthnv1.FlowStep
		factors []emailauthnv1.AuthFactor
		aal     int32
		errs    []string
	}
	inputs := []*emailauthnv1.FlowInput{
		totpInput("123456"),
		recoveryInput("abcd-efgh-jkmn-pqrs"),
		emailauthnv1.FlowInput_builder{BeginTotpEnrollment: &emptypb.Empty{}}.Build(),
		emailauthnv1.FlowInput_builder{ConfirmTotpEnrollment: proto.String("123456")}.Build(),
	}
	ask := func(email string) answer {
		t.Helper()
		created := w.start(w.publishable, emailauthnv1.CreateFlowRequest_builder{Intent: emailauthnv1.FlowIntent_FLOW_INTENT_SIGN_IN.Enum(), Email: proto.String(email)})
		a := answer{step: created.GetFlow().GetStep(), factors: created.GetFlow().GetFactors(), aal: created.GetFlow().GetRequiredAal()}
		for _, in := range inputs {
			_, err := w.advance(w.publishable, created, in)
			a.errs = append(a.errs, connect.CodeOf(err).String()+" "+apierr.ReasonOf(err).String())
		}
		return a
	}
	reference := ask("plain@example.com")
	stepInvalid := connect.CodeFailedPrecondition.String() + " " + emailauthnv1.ErrorReason_ERROR_REASON_FLOW_STEP_INVALID.String()
	if slices.ContainsFunc(reference.errs, func(e string) bool { return e != stepInvalid }) {
		t.Fatalf("second-factor input before the first factor: %v", reference.errs)
	}
	for name, email := range map[string]string{"enrolled": "enrolled@example.com", "unknown": "nobody@example.com"} {
		t.Run(name, func(t *testing.T) {
			got := ask(email)
			if got.step != reference.step || got.aal != reference.aal || !slices.Equal(got.factors, reference.factors) || !slices.Equal(got.errs, reference.errs) {
				t.Fatalf("a publishable caller told %s apart:\n%v\n%v", email, got, reference)
			}
		})
	}
	_, err := w.publishableTotp().BeginTotpEnrollment(w.h.ctx, emailauthnv1.BeginTotpEnrollmentRequest_builder{Parent: proto.String(enrolled.GetName())}.Build())
	wantReason(t, err, connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_SECRET_KEY_REQUIRED)
}

func (w *totpWorld) publishableTotp() emailauthnv1connect.TotpServiceClient {
	return totpClient(w.h, w.w.key(adminv1.ApiKeyKind_API_KEY_KIND_PUBLISHABLE))
}

func TestTotpResetAsksSecondFactor(t *testing.T) {
	for _, mfa := range []string{"optional", "off"} {
		t.Run(mfa, func(t *testing.T) {
			w := newTotpWorld(t, "optional")
			const email = "reset@example.com"
			user := w.createUser(email, false)
			key, _ := w.enroll(w.totps, user.GetName())
			w.policy(mfa, true)

			created := w.start(w.secret, emailauthnv1.CreateFlowRequest_builder{
				Intent:    emailauthnv1.FlowIntent_FLOW_INTENT_RESET_PASSWORD.Enum(),
				Email:     proto.String(email),
				SendEmail: returned(),
			})
			proved, err := w.advance(w.secret, created, code(created.GetCode()))
			if err != nil {
				t.Fatal(err)
			}
			if got := proved.GetFlow(); got.GetStep() != emailauthnv1.FlowStep_FLOW_STEP_SECOND_FACTOR || got.GetRequiredAal() != 2 ||
				!slices.Contains(got.GetFactors(), emailauthnv1.AuthFactor_AUTH_FACTOR_TOTP) {
				t.Fatalf("a reset after the email proof: %v", got)
			}
			_, err = w.advance(w.secret, created, emailauthnv1.FlowInput_builder{NewPassword: proto.String("correct horse battery staple")}.Build())
			if err == nil {
				t.Fatal("the mailbox alone set a new password")
			}
			second, err := w.advance(w.secret, created, totpInput(authenticatorCode(w.h, key, 0)))
			if err != nil {
				t.Fatal(err)
			}
			if got := second.GetFlow(); got.GetStep() != emailauthnv1.FlowStep_FLOW_STEP_NEW_PASSWORD || second.HasResult() ||
				got.GetPasswordChangeReason() != emailauthnv1.PasswordChangeReason_PASSWORD_CHANGE_REASON_RESET {
				t.Fatalf("a reset after the authenticator code: %v", got)
			}
		})
	}
}

func TestTotpSelfServiceStepUp(t *testing.T) {
	w := newTotpWorld(t, "optional")
	const email = "self@example.com"
	user := w.createUser(email, false)
	other := w.createUser("other@example.com", false)
	_, signedIn := w.firstFactor(w.secret, email)
	own := totpClient(w.h, signedIn.GetResult().GetAccessToken())
	_, enrolling := w.firstFactor(w.secret, email)
	setup := totpClient(w.h, enrolling.GetResult().GetAccessToken())

	_, err := own.BeginTotpEnrollment(w.h.ctx, emailauthnv1.BeginTotpEnrollmentRequest_builder{Parent: proto.String(other.GetName())}.Build())
	wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	key, _ := w.enroll(setup, user.GetName())

	regenerate := func(c emailauthnv1connect.TotpServiceClient) error {
		_, err := c.RegenerateRecoveryCodes(w.h.ctx, emailauthnv1.RegenerateRecoveryCodesRequest_builder{Parent: proto.String(user.GetName())}.Build())
		return err
	}
	if err := regenerate(setup); err != nil {
		t.Fatalf("regenerating with the session that just set up the app: %v", err)
	}
	err = regenerate(own)
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_REAUTHENTICATION_REQUIRED)
	if info := errorDetail[*errdetails.ErrorInfo](t, err); info.GetMetadata()["required_aal"] != "2" || info.GetMetadata()["max_age_seconds"] != "600" {
		t.Fatalf("metadata %v", info.GetMetadata())
	}

	created := w.start(w.secret, emailauthnv1.CreateFlowRequest_builder{
		Intent:    emailauthnv1.FlowIntent_FLOW_INTENT_REAUTHENTICATE.Enum(),
		Session:   proto.String(signedIn.GetResult().GetSession().GetName()),
		SendEmail: returned(),
	})
	proved, err := w.advance(w.secret, created, code(created.GetCode()))
	if err != nil {
		t.Fatal(err)
	}
	if proved.GetFlow().GetStep() != emailauthnv1.FlowStep_FLOW_STEP_SECOND_FACTOR {
		t.Fatalf("a step-up after the email code: %v", proved.GetFlow())
	}
	stepped, err := w.advance(w.secret, created, totpInput(authenticatorCode(w.h, key, 0)))
	if err != nil {
		t.Fatal(err)
	}
	if stepped.GetResult().GetSession().GetName() != signedIn.GetResult().GetSession().GetName() {
		t.Fatal("the step-up made a new session")
	}
	wantAssurance(t, stepped.GetResult(), 2, identity.AMREmail, identity.AMROTP, identity.AMRMFA)
	strong := totpClient(w.h, stepped.GetResult().GetAccessToken())
	if err := regenerate(strong); err != nil {
		t.Fatalf("regenerating at aal2: %v", err)
	}
	if _, err := strong.DeleteTotpFactor(w.h.ctx, emailauthnv1.DeleteTotpFactorRequest_builder{Name: proto.String(user.GetName() + "/totpFactor")}.Build()); err != nil {
		t.Fatalf("removing at aal2: %v", err)
	}
	_, err = strong.DeleteTotpFactor(w.h.ctx, emailauthnv1.DeleteTotpFactorRequest_builder{Name: proto.String(user.GetName() + "/totpFactor")}.Build())
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_TOTP_NOT_ENROLLED)
	_, after := w.firstFactor(w.secret, email)
	wantAssurance(t, after.GetResult(), 1, identity.AMREmail)
}

func TestTotpMinAAL(t *testing.T) {
	w := newTotpWorld(t, "optional")
	const email = "minaal@example.com"
	user := w.createUser(email, false)
	w.createUser("plain@example.com", false)
	key, _ := w.enroll(w.totps, user.GetName())
	w.policy("off", false)

	reauthenticate := func(email string, minAAL int32) (*emailauthnv1.CreateFlowResponse, *emailauthnv1.AdvanceFlowResponse) {
		t.Helper()
		_, signedIn := w.firstFactor(w.secret, email)
		wantAssurance(t, signedIn.GetResult(), 1, identity.AMREmail)
		request := emailauthnv1.CreateFlowRequest_builder{
			Intent:    emailauthnv1.FlowIntent_FLOW_INTENT_REAUTHENTICATE.Enum(),
			Session:   proto.String(signedIn.GetResult().GetSession().GetName()),
			SendEmail: returned(),
		}
		if minAAL > 0 {
			request.MinAal = proto.Int32(minAAL)
		}
		created := w.start(w.secret, request)
		proved, err := w.advance(w.secret, created, code(created.GetCode()))
		if err != nil {
			t.Fatal(err)
		}
		return created, proved
	}

	_, plain := reauthenticate(email, 0)
	wantAssurance(t, plain.GetResult(), 1, identity.AMREmail)

	created, asked := reauthenticate(email, 2)
	if asked.HasResult() || asked.GetFlow().GetStep() != emailauthnv1.FlowStep_FLOW_STEP_SECOND_FACTOR ||
		!slices.Contains(asked.GetFlow().GetFactors(), emailauthnv1.AuthFactor_AUTH_FACTOR_TOTP) {
		t.Fatalf("min_aal 2 with MFA off: %v", asked.GetFlow())
	}
	stepped, err := w.advance(w.secret, created, totpInput(authenticatorCode(w.h, key, 0)))
	if err != nil {
		t.Fatal(err)
	}
	wantAssurance(t, stepped.GetResult(), 2, identity.AMREmail, identity.AMROTP, identity.AMRMFA)

	_, unreachable := reauthenticate("plain@example.com", 2)
	wantAssurance(t, unreachable.GetResult(), 1, identity.AMREmail)

	_, signedIn := w.firstFactor(w.secret, email)
	_, err = w.h.sdk(signedIn.GetResult().GetAccessToken(), "").flows.CreateFlow(w.h.ctx, emailauthnv1.CreateFlowRequest_builder{
		Intent: emailauthnv1.FlowIntent_FLOW_INTENT_RESET_PASSWORD.Enum(),
		Email:  proto.String(email),
	}.Build())
	wantReason(t, err, connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_PERMISSION_DENIED)
}

func TestTotpLockout(t *testing.T) {
	w := newTotpWorld(t, "optional")
	const email = "locked@example.com"
	user := w.createUser(email, false)
	key, codes := w.enroll(w.totps, user.GetName())

	flow := w.atSecondFactor(email)
	for range 6 {
		_, err := w.advance(w.secret, flow, totpInput(authenticatorCode(w.h, key, 5)))
		wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_TOTP_INCORRECT)
	}
	_, err := w.advance(w.secret, flow, totpInput(authenticatorCode(w.h, key, 0)))
	wantReason(t, err, connect.CodeResourceExhausted, emailauthnv1.ErrorReason_ERROR_REASON_TOO_MANY_ATTEMPTS)
	if retry := errorDetail[*errdetails.RetryInfo](t, err).GetRetryDelay().AsDuration(); retry <= 29*time.Second || retry > 30*time.Second {
		t.Fatalf("retry after %v, want 30s", retry)
	}
	if _, err := w.advance(w.secret, w.atSecondFactor(email), totpInput(authenticatorCode(w.h, key, 0))); apierr.ReasonOf(err) != emailauthnv1.ErrorReason_ERROR_REASON_TOO_MANY_ATTEMPTS {
		t.Fatalf("a new flow during the lock: %v", err)
	}
	if _, err := w.advance(w.secret, flow, recoveryInput(codes[0])); err != nil {
		t.Fatalf("a recovery code while the app is locked: %v", err)
	}
	w.h.clock.Advance(totp.Period)
	if _, err := w.advance(w.secret, w.atSecondFactor(email), totpInput(authenticatorCode(w.h, key, 0))); err != nil {
		t.Fatalf("after the lock: %v", err)
	}
	types, err := postgres.Strings(w.h.ctx, w.h.db, `SELECT type FROM security_event WHERE project_id = $1 AND user_id = $2 ORDER BY id`, w.project, mustID(t, user.GetName()))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(types, "sign_in.locked") {
		t.Fatalf("no sign_in.locked among %v", types)
	}
}

func TestTotpDashboardAdminMFA(t *testing.T) {
	h := newHarness(t, nil)
	system, err := h.db.GetSystemProject(h.ctx)
	if err != nil {
		t.Fatal(err)
	}
	setPolicy(h, system.ID, "required", false)
	owner := h.browser()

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

	name, proved := emailProof(owner)
	if got := proved.GetSignIn().GetFlow(); got.GetStep() != emailauthnv1.FlowStep_FLOW_STEP_ENROLL || !got.GetEnrollment().GetRequired() {
		t.Fatalf("an account without an app under required admin MFA: %v", got)
	}
	_, err = owner.accounts.GetAccount(h.ctx, &dashboardv1.GetAccountRequest{})
	wantReason(t, err, connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_UNAUTHENTICATED)
	begun := advance(owner, name, emailauthnv1.FlowInput_builder{BeginTotpEnrollment: &emptypb.Empty{}}.Build())
	if got := issuer(t, begun.GetTotpEnrollment()); got != system.DisplayName {
		t.Fatalf("dashboard issuer %q, want %q", got, system.DisplayName)
	}
	key := decodeTotpSecret(t, begun.GetTotpEnrollment())
	done := advance(owner, name, emailauthnv1.FlowInput_builder{ConfirmTotpEnrollment: proto.String(authenticatorCode(h, key, 0))}.Build())
	if done.GetSignIn().GetFlow().GetState() != emailauthnv1.FlowState_FLOW_STATE_COMPLETED || len(done.GetRecoveryCodes()) != totp.RecoveryCodeCount {
		t.Fatalf("after confirming: %v", done)
	}
	if _, err := owner.accounts.GetAccount(h.ctx, &dashboardv1.GetAccountRequest{}); err != nil {
		t.Fatal(err)
	}

	h.clock.Advance(totp.Period)
	elsewhere := h.browser()
	name, proved = emailProof(elsewhere)
	if got := proved.GetSignIn().GetFlow(); got.GetStep() != emailauthnv1.FlowStep_FLOW_STEP_SECOND_FACTOR {
		t.Fatalf("an enrolled account's next sign-in: %v", got)
	}
	signedIn := advance(elsewhere, name, totpInput(authenticatorCode(h, key, 0)))
	if signedIn.GetSignIn().GetFlow().GetState() != emailauthnv1.FlowState_FLOW_STATE_COMPLETED {
		t.Fatalf("after the code: %v", signedIn.GetSignIn().GetFlow())
	}
	if _, err := elsewhere.accounts.GetAccount(h.ctx, &dashboardv1.GetAccountRequest{}); err != nil {
		t.Fatal(err)
	}
}

func TestTotpSecurityNotices(t *testing.T) {
	w := newTotpWorld(t, "optional")
	const email = "notified@example.com"
	user := w.createUser(email, false)
	subjects := func() []string {
		t.Helper()
		var out []string
		for _, m := range w.captured(email) {
			out = append(out, m.Subject)
		}
		return out
	}
	_, codes := w.enroll(w.totps, user.GetName())
	if _, err := w.advance(w.secret, w.atSecondFactor(email), recoveryInput(codes[0])); err != nil {
		t.Fatal(err)
	}
	if _, err := w.totps.RegenerateRecoveryCodes(w.h.ctx, emailauthnv1.RegenerateRecoveryCodesRequest_builder{Parent: proto.String(user.GetName())}.Build()); err != nil {
		t.Fatal(err)
	}
	if _, err := w.totps.DeleteTotpFactor(w.h.ctx, emailauthnv1.DeleteTotpFactorRequest_builder{Name: proto.String(user.GetName() + "/totpFactor")}.Build()); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"An authenticator app was added to your Storefront account",
		"A recovery code was used on your Storefront account",
		"New recovery codes were created for your Storefront account",
		"The authenticator app was removed from your Storefront account",
	} {
		if !slices.Contains(subjects(), want) {
			t.Fatalf("no notice %q among %v", want, subjects())
		}
	}
}
