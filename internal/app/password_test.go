//go:build integration

package app_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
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
	"github.com/MicahParks/emailauthn/internal/config"
	"github.com/MicahParks/emailauthn/internal/credential/password"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/wire"
)

const (
	goodPassword  = "tangerine orbit ladder"
	otherPassword = "violet harbor compass"
)

type passwordWorld struct {
	*flowWorld
	project   uuid.UUID
	passwords emailauthnv1connect.PasswordServiceClient
}

func newPasswordWorld(t *testing.T) *passwordWorld {
	t.Helper()
	f := newFlowWorld(t)
	p := &passwordWorld{flowWorld: f, project: mustID(t, f.w.project)}
	p.passwords = p.passwordClient(f.w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET))
	p.policy("password_enabled = true")
	return p
}

func (p *passwordWorld) passwordClient(key string) emailauthnv1connect.PasswordServiceClient {
	client := &http.Client{Transport: keyTransport{key: key}}
	return emailauthnv1connect.NewPasswordServiceClient(rpcClient(client, p.h.api))
}

func (p *passwordWorld) policy(set string) {
	p.h.t.Helper()
	if err := postgres.Exec(p.h.ctx, p.h.db, "UPDATE sign_in_policy SET "+set+" WHERE project_id = $1", p.project); err != nil {
		p.h.t.Fatal(err)
	}
}

func (p *passwordWorld) withPassword(email, value string) *emailauthnv1.User {
	p.h.t.Helper()
	return p.setPassword(p.createUser(email, false), value)
}

func (p *passwordWorld) setPassword(user *emailauthnv1.User, value string) *emailauthnv1.User {
	p.h.t.Helper()
	if _, err := p.passwords.SetUserPassword(p.h.ctx, emailauthnv1.SetUserPasswordRequest_builder{
		User:     proto.String(user.GetName()),
		Password: proto.String(value),
	}.Build()); err != nil {
		p.h.t.Fatal(err)
	}
	return user
}

func (p *passwordWorld) signIn(caller sdk, email string) *emailauthnv1.CreateFlowResponse {
	p.h.t.Helper()
	return p.start(caller, emailauthnv1.CreateFlowRequest_builder{Intent: emailauthnv1.FlowIntent_FLOW_INTENT_SIGN_IN.Enum(), Email: proto.String(email)})
}

func (p *passwordWorld) emailCode(caller sdk, created *emailauthnv1.CreateFlowResponse, email string) string {
	p.h.t.Helper()
	if _, err := p.advance(caller, created, emailauthnv1.FlowInput_builder{SendEmail: &emailauthnv1.SendEmailInput{}}.Build()); err != nil {
		p.h.t.Fatal(err)
	}
	return p.lastProjectCode(email)
}

func (p *passwordWorld) lastProjectCode(email string) string {
	p.h.t.Helper()
	logged := p.h.emailLog(p.project, email)
	if len(logged) == 0 || logged[0].TextBody == nil {
		p.h.t.Fatalf("no email for %s", email)
	}
	found := codePattern.FindString(*logged[0].TextBody)
	if found == "" {
		p.h.t.Fatalf("no code in the email to %s", email)
	}
	return found
}

func (p *passwordWorld) credential(user *emailauthnv1.User) *sqlc.PasswordCredential {
	p.h.t.Helper()
	cred, err := p.h.db.GetPasswordCredential(p.h.ctx, sqlc.GetPasswordCredentialParams{ProjectID: p.project, UserID: mustID(p.h.t, user.GetName())})
	if postgres.IsNotFound(err) {
		return nil
	}
	if err != nil {
		p.h.t.Fatal(err)
	}
	return &cred
}

func (p *passwordWorld) events(kind string) int {
	p.h.t.Helper()
	rows, err := postgres.Strings(p.h.ctx, p.h.db, fmt.Sprintf("SELECT id::TEXT FROM security_event WHERE project_id = '%s' AND type = '%s'", p.project, kind))
	if err != nil {
		p.h.t.Fatal(err)
	}
	return len(rows)
}

func pwInput(value string) *emailauthnv1.FlowInput {
	return emailauthnv1.FlowInput_builder{Password: proto.String(value)}.Build()
}

func newPasswordInput(value string) *emailauthnv1.FlowInput {
	return emailauthnv1.FlowInput_builder{NewPassword: proto.String(value)}.Build()
}

func retryInfo(err error) (time.Duration, bool) {
	var connectErr *connect.Error
	if !errors.As(err, &connectErr) {
		return 0, false
	}
	for _, d := range connectErr.Details() {
		message, valueErr := connectproto.UnmarshalErrorDetail(d)
		if valueErr != nil {
			continue
		}
		if info, ok := message.(*errdetails.RetryInfo); ok {
			return info.GetRetryDelay().AsDuration(), true
		}
	}
	return 0, false
}

func completed(t *testing.T) func(*emailauthnv1.AdvanceFlowResponse, error) *emailauthnv1.SignInResult {
	return func(advanced *emailauthnv1.AdvanceFlowResponse, err error) *emailauthnv1.SignInResult {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		if advanced.GetFlow().GetState() != emailauthnv1.FlowState_FLOW_STATE_COMPLETED || !advanced.HasResult() {
			t.Fatalf("flow did not complete: %v", advanced.GetFlow())
		}
		return advanced.GetResult()
	}
}

func TestPasswordSignIn(t *testing.T) {
	p := newPasswordWorld(t)
	p.withPassword("pat@example.com", goodPassword)
	if p.events("password.set") != 1 {
		t.Fatal("SetUserPassword wrote no password.set")
	}
	if cause := lastDetail(t, p.h, "password.set")["cause"]; cause != "secret_key" {
		t.Fatalf("a secret key's SetUserPassword has the cause %v", cause)
	}

	created := p.signIn(p.publishable, "pat@example.com")
	flow := created.GetFlow()
	if flow.GetStep() != emailauthnv1.FlowStep_FLOW_STEP_FIRST_FACTOR ||
		!slices.Contains(flow.GetFactors(), emailauthnv1.AuthFactor_AUTH_FACTOR_PASSWORD) ||
		!slices.Contains(flow.GetFactors(), emailauthnv1.AuthFactor_AUTH_FACTOR_EMAIL_CODE) {
		t.Fatalf("unexpected flow %v", flow)
	}
	if n := len(p.captured("pat@example.com")); n != 0 {
		t.Fatalf("%d emails sent before the user chose a factor", n)
	}
	_, err := p.advance(p.publishable, created, pwInput(otherPassword))
	wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_PASSWORD_INCORRECT)
	_, err = p.advance(p.publishable, created, newPasswordInput(otherPassword))
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_STEP_INVALID)
	result := completed(t)(p.advance(p.publishable, created, pwInput(goodPassword)))
	if result.GetAccessToken() == "" || result.GetUserCreated() {
		t.Fatalf("unexpected result %v", result)
	}
	got, err := p.secret.flows.GetFlow(p.h.ctx, emailauthnv1.GetFlowRequest_builder{Name: proto.String(flow.GetName())}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.GetFlow().GetAmr(), []string{identity.AMRPassword}) {
		t.Fatalf("amr %v", got.GetFlow().GetAmr())
	}
	if p.events("sign_in.failed") != 1 {
		t.Fatalf("%d sign_in.failed events, want 1", p.events("sign_in.failed"))
	}

	t.Run("reauthenticate", func(t *testing.T) {
		user := p.h.sdk(result.GetAccessToken(), "")
		reauth := p.start(user, emailauthnv1.CreateFlowRequest_builder{Intent: emailauthnv1.FlowIntent_FLOW_INTENT_REAUTHENTICATE.Enum()})
		if !slices.Contains(reauth.GetFlow().GetFactors(), emailauthnv1.AuthFactor_AUTH_FACTOR_PASSWORD) {
			t.Fatalf("REAUTHENTICATE does not offer a password: %v", reauth.GetFlow())
		}
		completed(t)(p.advance(user, reauth, pwInput(goodPassword)))
	})

	t.Run("off", func(t *testing.T) {
		p.policy("password_enabled = false")
		defer p.policy("password_enabled = true")
		off := p.signIn(p.publishable, "pat@example.com")
		if slices.Contains(off.GetFlow().GetFactors(), emailauthnv1.AuthFactor_AUTH_FACTOR_PASSWORD) {
			t.Fatalf("a password is offered while passwords are off: %v", off.GetFlow())
		}
		_, err := p.advance(p.publishable, off, pwInput(goodPassword))
		wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FACTOR_NOT_ENABLED)
	})
}

func TestPasswordInertParity(t *testing.T) {
	p := newPasswordWorld(t)
	p.setSignUps(false)
	p.withPassword("has@example.com", goodPassword)
	p.createUser("none@example.com", false)
	p.setPassword(p.createUser("blocked@example.com", true), goodPassword)
	reference := p.signIn(p.publishable, "has@example.com").GetFlow()
	tests := map[string]string{
		"password set":    "has@example.com",
		"no password":     "none@example.com",
		"unknown address": "nobody@example.com",
		"blocked":         "blocked@example.com",
	}
	for name, email := range tests {
		t.Run(name, func(t *testing.T) {
			created := p.signIn(p.publishable, email)
			got := created.GetFlow()
			if got.GetStep() != reference.GetStep() || got.GetState() != reference.GetState() || !slices.Equal(got.GetFactors(), reference.GetFactors()) ||
				got.GetRemainingAttempts() != reference.GetRemainingAttempts() || got.HasPasswordChangeReason() {
				t.Fatalf("flow for %s differs:\n%v\n%v", email, got, reference)
			}
			wrong := otherPassword
			if email != "has@example.com" {
				wrong = goodPassword
			}
			advanced, err := p.advance(p.publishable, created, pwInput(wrong))
			wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_PASSWORD_INCORRECT)
			if advanced != nil {
				t.Fatal("a refused password returned a flow")
			}
			again, err := p.publishable.flows.GetFlow(p.h.ctx, emailauthnv1.GetFlowRequest_builder{Name: proto.String(got.GetName()), FlowToken: proto.String(created.GetFlowToken())}.Build())
			if err != nil {
				t.Fatal(err)
			}
			if again.GetFlow().GetRemainingAttempts() != reference.GetRemainingAttempts()-1 || again.GetFlow().GetStep() != emailauthnv1.FlowStep_FLOW_STEP_FIRST_FACTOR {
				t.Fatalf("after a wrong password: %v", again.GetFlow())
			}
			if n := len(p.captured(email)); n != 0 {
				t.Fatalf("%d emails sent", n)
			}
		})
	}
}

func TestPasswordThrottle(t *testing.T) {
	p := newPasswordWorld(t)
	p.withPassword("lock@example.com", goodPassword)
	fail := func(email string, n int) error {
		t.Helper()
		var err error
		for range n {
			_, err = p.advance(p.publishable, p.signIn(p.publishable, email), pwInput(otherPassword))
		}
		return err
	}
	for _, email := range []string{"lock@example.com", "nobody-locked@example.com"} {
		t.Run(email, func(t *testing.T) {
			err := fail(email, 6)
			wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_PASSWORD_INCORRECT)
			created := p.signIn(p.publishable, email)
			_, err = p.advance(p.publishable, created, pwInput(goodPassword))
			wantReason(t, err, connect.CodeResourceExhausted, emailauthnv1.ErrorReason_ERROR_REASON_TOO_MANY_ATTEMPTS)
			if delay, ok := retryInfo(err); !ok || delay <= 0 || delay > 30*time.Second {
				t.Fatalf("retry delay %s %v, want up to 30s", delay, ok)
			}
		})
	}
	if n := p.events("sign_in.locked"); n != 2 {
		t.Fatalf("%d sign_in.locked events, want one per lock", n)
	}

	p.h.clock.Advance(31 * time.Second)
	result := completed(t)(p.advance(p.publishable, p.signIn(p.publishable, "lock@example.com"), pwInput(goodPassword)))
	if result.GetAccessToken() == "" {
		t.Fatal("no session after the lock passed")
	}
	if _, err := p.h.db.GetCredentialThrottle(p.h.ctx, sqlc.GetCredentialThrottleParams{ProjectID: p.project, Subject: "email:lock@example.com", Factor: "password"}); !postgres.IsNotFound(err) {
		t.Fatalf("a passing password left its throttle row: %v", err)
	}

	t.Run("hard limit cleared by an email proof", func(t *testing.T) {
		if err := postgres.Exec(p.h.ctx, p.h.db, "INSERT INTO credential_throttle (project_id, subject, factor, failures, updated_at) VALUES ($1, 'email:lock@example.com', 'password', 100, NOW())", p.project); err != nil {
			t.Fatal(err)
		}
		_, err := p.advance(p.publishable, p.signIn(p.publishable, "lock@example.com"), pwInput(goodPassword))
		wantReason(t, err, connect.CodeResourceExhausted, emailauthnv1.ErrorReason_ERROR_REASON_TOO_MANY_ATTEMPTS)
		if _, ok := retryInfo(err); ok {
			t.Fatal("the hard limit carries RetryInfo")
		}
		created := p.signIn(p.publishable, "lock@example.com")
		completed(t)(p.advance(p.publishable, created, code(p.emailCode(p.publishable, created, "lock@example.com"))))
		completed(t)(p.advance(p.publishable, p.signIn(p.publishable, "lock@example.com"), pwInput(goodPassword)))
	})

	t.Run("per IP", func(t *testing.T) {
		if err := postgres.Exec(p.h.ctx, p.h.db, "UPDATE abuse_rules SET failed_sign_ins_per_ip_per_hour = 2 WHERE project_id = $1", p.project); err != nil {
			t.Fatal(err)
		}
		p.h.clock.Advance(time.Hour)
		for _, email := range []string{"ip-a@example.com", "ip-b@example.com"} {
			_, err := p.advance(p.publishable, p.signIn(p.publishable, email), pwInput(otherPassword))
			wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_PASSWORD_INCORRECT)
		}
		_, err := p.advance(p.publishable, p.signIn(p.publishable, "lock@example.com"), pwInput(goodPassword))
		wantReason(t, err, connect.CodeResourceExhausted, emailauthnv1.ErrorReason_ERROR_REASON_RATE_LIMITED)
		if delay, ok := retryInfo(err); !ok || delay <= 0 || delay > time.Hour {
			t.Fatalf("retry delay %s %v", delay, ok)
		}
		created := p.signIn(p.publishable, "lock@example.com")
		_, err = p.advance(p.publishable, created, code("000000"))
		wantReason(t, err, connect.CodeResourceExhausted, emailauthnv1.ErrorReason_ERROR_REASON_RATE_LIMITED)
		p.h.clock.Advance(time.Hour)
		completed(t)(p.advance(p.publishable, p.signIn(p.publishable, "lock@example.com"), pwInput(goodPassword)))
	})
}

func TestPasswordSignUp(t *testing.T) {
	p := newPasswordWorld(t)
	p.policy("password_at_sign_up = 'required'")

	squat := p.signIn(p.publishable, "squat@example.com")
	_, err := p.advance(p.publishable, squat, pwInput(goodPassword))
	wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_PASSWORD_INCORRECT)

	created := p.signIn(p.publishable, "new@example.com")
	advanced, err := p.advance(p.publishable, created, code(p.emailCode(p.publishable, created, "new@example.com")))
	if err != nil {
		t.Fatal(err)
	}
	flow := advanced.GetFlow()
	if flow.GetStep() != emailauthnv1.FlowStep_FLOW_STEP_NEW_PASSWORD || flow.GetPasswordChangeReason() != emailauthnv1.PasswordChangeReason_PASSWORD_CHANGE_REASON_SIGN_UP || flow.GetSkippable() {
		t.Fatalf("after the email proof: %v", flow)
	}
	_, err = p.advance(p.publishable, created, &emailauthnv1.FlowInput{})
	if err == nil {
		t.Fatal("an empty input passed")
	}
	_, err = p.advance(p.publishable, created, emailauthnv1.FlowInput_builder{Skip: &emptypb.Empty{}}.Build())
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_STEP_INVALID)
	for value, rule := range map[string]string{"short one": password.RuleMinLength, "PasswordPassword": password.RuleCommon, "new@example.com!!": password.RuleContext} {
		_, err = p.advance(p.publishable, created, newPasswordInput(value))
		wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_PASSWORD_TOO_WEAK)
		if got := password.RuleOf(err); got != rule {
			t.Fatalf("%q broke rule %q, want %q", value, got, rule)
		}
	}
	result := completed(t)(p.advance(p.publishable, created, newPasswordInput(goodPassword)))
	if !result.GetUserCreated() || p.credential(result.GetUser()) == nil {
		t.Fatalf("sign-up stored no password: %v", result)
	}
	completed(t)(p.advance(p.publishable, p.signIn(p.publishable, "new@example.com"), pwInput(goodPassword)))

	t.Run("optional", func(t *testing.T) {
		p.policy("password_at_sign_up = 'optional'")
		created := p.signIn(p.publishable, "skip@example.com")
		advanced, err := p.advance(p.publishable, created, code(p.emailCode(p.publishable, created, "skip@example.com")))
		if err != nil {
			t.Fatal(err)
		}
		if !advanced.GetFlow().GetSkippable() {
			t.Fatalf("an optional sign-up password is not skippable: %v", advanced.GetFlow())
		}
		result := completed(t)(p.advance(p.publishable, created, emailauthnv1.FlowInput_builder{Skip: &emptypb.Empty{}}.Build()))
		if p.credential(result.GetUser()) != nil {
			t.Fatal("a skipped sign-up stored a password")
		}
	})
}

func TestPasswordReset(t *testing.T) {
	p := newPasswordWorld(t)
	user := p.withPassword("reset@example.com", goodPassword)
	old := completed(t)(p.advance(p.publishable, p.signIn(p.publishable, "reset@example.com"), pwInput(goodPassword)))
	for range 6 {
		_, _ = p.advance(p.publishable, p.signIn(p.publishable, "reset@example.com"), pwInput(otherPassword))
	}

	created := p.signIn(p.publishable, "reset@example.com")
	forgot, err := p.advance(p.publishable, created, emailauthnv1.FlowInput_builder{ForgotPassword: &emptypb.Empty{}}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if forgot.GetFlow().GetIntent() != emailauthnv1.FlowIntent_FLOW_INTENT_RESET_PASSWORD {
		t.Fatalf("forgot_password: %v", forgot.GetFlow())
	}
	_, err = p.advance(p.publishable, created, pwInput(goodPassword))
	if err == nil {
		t.Fatal("a password passed a reset's first factor")
	}
	advanced, err := p.advance(p.publishable, created, code(p.lastProjectCode("reset@example.com")))
	if err != nil {
		t.Fatal(err)
	}
	if advanced.GetFlow().GetStep() != emailauthnv1.FlowStep_FLOW_STEP_NEW_PASSWORD || advanced.GetFlow().GetPasswordChangeReason() != emailauthnv1.PasswordChangeReason_PASSWORD_CHANGE_REASON_RESET || advanced.GetFlow().GetSkippable() {
		t.Fatalf("after the reset's email proof: %v", advanced.GetFlow())
	}
	result := completed(t)(p.advance(p.publishable, created, newPasswordInput(otherPassword)))
	if result.GetAccessToken() == "" {
		t.Fatal("a reset started no session")
	}
	_, err = p.secret.sessions.AuthenticateSession(p.h.ctx, emailauthnv1.AuthenticateSessionRequest_builder{AccessToken: proto.String(old.GetAccessToken())}.Build())
	wantReason(t, err, connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_SESSION_REVOKED)
	if _, err := p.secret.sessions.AuthenticateSession(p.h.ctx, emailauthnv1.AuthenticateSessionRequest_builder{AccessToken: proto.String(result.GetAccessToken())}.Build()); err != nil {
		t.Fatalf("the reset's own session: %v", err)
	}
	if p.events("password.reset") != 1 {
		t.Fatal("no password.reset event")
	}
	_, err = p.advance(p.publishable, p.signIn(p.publishable, "reset@example.com"), pwInput(goodPassword))
	wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_PASSWORD_INCORRECT)
	completed(t)(p.advance(p.publishable, p.signIn(p.publishable, "reset@example.com"), pwInput(otherPassword)))
	if cred := p.credential(user); cred == nil || cred.Algorithm != "argon2id" {
		t.Fatalf("stored %v", cred)
	}

	t.Run("unknown address", func(t *testing.T) {
		created := p.signIn(p.publishable, "nobody-reset@example.com")
		if _, err := p.advance(p.publishable, created, emailauthnv1.FlowInput_builder{ForgotPassword: &emptypb.Empty{}}.Build()); err != nil {
			t.Fatal(err)
		}
		if n := len(p.captured("nobody-reset@example.com")); n != 0 {
			t.Fatalf("%d emails sent for an unknown address", n)
		}
	})

	forgotTooSoon := func(t *testing.T, email string) (*emailauthnv1.CreateFlowResponse, string) {
		t.Helper()
		created := p.signIn(p.publishable, email)
		emailed := p.emailCode(p.publishable, created, email)
		_, err := p.advance(p.publishable, created, emailauthnv1.FlowInput_builder{ForgotPassword: &emptypb.Empty{}}.Build())
		wantReason(t, err, connect.CodeResourceExhausted, emailauthnv1.ErrorReason_ERROR_REASON_RATE_LIMITED)
		return created, emailed
	}
	t.Run("a refused reset leaves the sign-in to its password", func(t *testing.T) {
		p.withPassword("refused@example.com", goodPassword)
		created, _ := forgotTooSoon(t, "refused@example.com")
		completed(t)(p.advance(p.publishable, created, pwInput(goodPassword)))
	})
	t.Run("a refused reset leaves a new address its sign-up", func(t *testing.T) {
		created, emailed := forgotTooSoon(t, "refused-new@example.com")
		if got := completed(t)(p.advance(p.publishable, created, code(emailed))); !got.GetUserCreated() {
			t.Fatalf("the emailed code signed up %v", got)
		}
	})
	t.Run("a refused reset can be asked for again", func(t *testing.T) {
		p.withPassword("again@example.com", goodPassword)
		created, _ := forgotTooSoon(t, "again@example.com")
		p.h.clock.Advance(wire.ResendAfter)
		if _, err := p.advance(p.publishable, created, emailauthnv1.FlowInput_builder{ForgotPassword: &emptypb.Empty{}}.Build()); err != nil {
			t.Fatal(err)
		}
		if _, err := p.advance(p.publishable, created, code(p.lastProjectCode("again@example.com"))); err != nil {
			t.Fatal(err)
		}
		completed(t)(p.advance(p.publishable, created, newPasswordInput(otherPassword)))
	})
}

func TestPasswordRequiredChange(t *testing.T) {
	p := newPasswordWorld(t)
	user := p.withPassword("must@example.com", goodPassword)
	required, err := p.passwords.RequireUserPasswordChange(p.h.ctx, emailauthnv1.RequireUserPasswordChangeRequest_builder{User: proto.String(user.GetName())}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if creds := required.GetUser().GetCredentials(); !creds.GetPasswordSet() || !creds.GetPasswordChangeRequired() {
		t.Fatalf("credentials %v", creds)
	}
	created := p.signIn(p.publishable, "must@example.com")
	advanced, err := p.advance(p.publishable, created, code(p.emailCode(p.publishable, created, "must@example.com")))
	if err != nil {
		t.Fatal(err)
	}
	if advanced.GetFlow().GetStep() != emailauthnv1.FlowStep_FLOW_STEP_NEW_PASSWORD || advanced.GetFlow().GetPasswordChangeReason() != emailauthnv1.PasswordChangeReason_PASSWORD_CHANGE_REASON_REQUIRED || advanced.GetFlow().GetSkippable() {
		t.Fatalf("a required change: %v", advanced.GetFlow())
	}
	completed(t)(p.advance(p.publishable, created, newPasswordInput(goodPassword+" again")))
	if cred := p.credential(user); cred == nil || cred.ChangeRequired {
		t.Fatalf("stored %v", cred)
	}
	if p.events("password.change_required") != 1 || p.events("password.changed") != 1 {
		t.Fatal("events missing")
	}
	bare := p.createUser("bare@example.com", false)
	_, err = p.passwords.RequireUserPasswordChange(p.h.ctx, emailauthnv1.RequireUserPasswordChangeRequest_builder{User: proto.String(bare.GetName())}.Build())
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_PASSWORD_NOT_SET)
}

func TestPasswordImport(t *testing.T) {
	p := newPasswordWorld(t)
	tests := map[string]struct {
		hash     *emailauthnv1.PasswordHash
		password string
	}{
		"bcrypt": {
			hash:     passwordHash(emailauthnv1.PasswordHashAlgorithm_PASSWORD_HASH_ALGORITHM_BCRYPT, "$2a$05$CCCCCCCCCCCCCCCCCCCCC.E5YPO9kmyuRGyh0XouQYb4YMJKvyOeW", nil),
			password: "U*U",
		},
		"argon2id": {
			hash:     passwordHash(emailauthnv1.PasswordHashAlgorithm_PASSWORD_HASH_ALGORITHM_ARGON2ID, "$argon2id$v=19$m=65536,t=2,p=1$c29tZXNhbHQ$CTFhFdXPJO1aFaMaO6Mm5c8y7cJHAph8ArZWb2GRPPc", nil),
			password: "password",
		},
		"argon2i": {
			hash:     passwordHash(emailauthnv1.PasswordHashAlgorithm_PASSWORD_HASH_ALGORITHM_ARGON2I, "$argon2i$v=19$m=65536,t=2,p=1$c29tZXNhbHQ$wWKIMhR9lyDFvRz9YTZweHKfbftvj+qf+YFY4NeBbtA", nil),
			password: "password",
		},
		"scrypt": {
			hash:     passwordHash(emailauthnv1.PasswordHashAlgorithm_PASSWORD_HASH_ALGORITHM_SCRYPT, "$scrypt$ln=16,r=8,p=1$aM15713r3Xsvxbi31lqr1Q$nFNh2CVHVjNldFVKDHDlm4CbdRSCdEBsjjJxD+iCs5E", nil),
			password: "password",
		},
		"pbkdf2-sha256": {
			hash:     passwordHash(emailauthnv1.PasswordHashAlgorithm_PASSWORD_HASH_ALGORITHM_PBKDF2_SHA256, "$pbkdf2-sha256$6400$0ZrzXitFSGltTQnBWOsdAw$Y11AchqV4b0sUisdZd0Xr97KWoymNE0LNNrnEgY4H9M", nil),
			password: "password",
		},
		"pbkdf2-sha512": {
			hash:     passwordHash(emailauthnv1.PasswordHashAlgorithm_PASSWORD_HASH_ALGORITHM_PBKDF2_SHA512, "$pbkdf2-sha512$25000$TmFDbC1zYWx0LTUxMg$CN7iwu5EUXKQ9fnQllp8/6CAmJn.kN.iZ0nZD64ikYSjr054LRUhkbtp8lZuBEkghqWh/LUjM3afwro53R7MDg", nil),
			password: "password",
		},
		"django": {
			hash:     passwordHash(emailauthnv1.PasswordHashAlgorithm_PASSWORD_HASH_ALGORITHM_PBKDF2_SHA256, "pbkdf2_sha256$870000$seasalt$wJSpLMQRQz0Dhj/pFpbyjMj71B2gUYp6HJS5AU+32Ac=", nil),
			password: "lètmein",
		},
		"firebase scrypt": {
			hash: passwordHash(emailauthnv1.PasswordHashAlgorithm_PASSWORD_HASH_ALGORITHM_FIREBASE_SCRYPT, "lSrfV15cpx95/sZS2W9c9Kp6i/LVgQNDNC/qzrCnh1SAyZvqmZqAjTdn3aoItz+VHjoZilo78198JAdRuid5lQ==$42xEC+ixf3L2lw==",
				emailauthnv1.FirebaseScryptParameters_builder{
					SignerKey:     proto.String("jxspr8Ki0RYycVU8zykbdLGjFQ3McFUH0uiiTvC8pVMXAn210wjLNmdZJzxUECKbm0QsEmYUSDzZvpjeJ9WmXA=="),
					SaltSeparator: proto.String("Bw=="),
					Rounds:        proto.Int32(8),
					MemoryCost:    proto.Int32(14),
				}.Build()),
			password: "user1password",
		},
	}
	i := 0
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			i++
			email := fmt.Sprintf("imported-%d@example.com", i)
			user := p.createUser(email, false)
			if _, err := p.passwords.SetUserPassword(p.h.ctx, emailauthnv1.SetUserPasswordRequest_builder{User: proto.String(user.GetName()), PasswordHash: tc.hash}.Build()); err != nil {
				t.Fatal(err)
			}
			before := p.credential(user)
			if before == nil || before.Algorithm == "argon2id" && name != "argon2id" {
				t.Fatalf("stored %v", before)
			}
			_, err := p.advance(p.publishable, p.signIn(p.publishable, email), pwInput(tc.password+"!"))
			wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_PASSWORD_INCORRECT)
			completed(t)(p.advance(p.publishable, p.signIn(p.publishable, email), pwInput(tc.password)))
			after := p.credential(user)
			if after.Algorithm != "argon2id" || slices.Equal(after.HashSealed, before.HashSealed) {
				t.Fatalf("not rehashed: %s", after.Algorithm)
			}
			completed(t)(p.advance(p.publishable, p.signIn(p.publishable, email), pwInput(tc.password)))
			if again := p.credential(user); !slices.Equal(again.HashSealed, after.HashSealed) {
				t.Fatal("a current hash was rehashed again")
			}
		})
	}
	user := p.createUser("md5@example.com", false)
	_, err := p.passwords.SetUserPassword(p.h.ctx, emailauthnv1.SetUserPasswordRequest_builder{
		User:         proto.String(user.GetName()),
		PasswordHash: passwordHash(emailauthnv1.PasswordHashAlgorithm_PASSWORD_HASH_ALGORITHM_BCRYPT, "5f4dcc3b5aa765d61d8327deb882cf99", nil),
	}.Build())
	wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_PASSWORD_HASH_UNSUPPORTED)
}

func passwordHash(algorithm emailauthnv1.PasswordHashAlgorithm, encoded string, firebase *emailauthnv1.FirebaseScryptParameters) *emailauthnv1.PasswordHash {
	return emailauthnv1.PasswordHash_builder{Algorithm: algorithm.Enum(), Encoded: proto.String(encoded), Firebase: firebase}.Build()
}

func TestPasswordRPCs(t *testing.T) {
	p := newPasswordWorld(t)
	user := p.withPassword("rpc@example.com", goodPassword)
	other := p.withPassword("rpc-other@example.com", goodPassword)
	first := completed(t)(p.advance(p.publishable, p.signIn(p.publishable, "rpc@example.com"), pwInput(goodPassword)))
	second := completed(t)(p.advance(p.publishable, p.signIn(p.publishable, "rpc@example.com"), pwInput(goodPassword)))
	asUser := p.passwordClient(second.GetAccessToken())
	publishable := p.passwordClient(p.w.key(adminv1.ApiKeyKind_API_KEY_KIND_PUBLISHABLE))

	t.Run("authorization", func(t *testing.T) {
		_, err := publishable.RequireUserPasswordChange(p.h.ctx, emailauthnv1.RequireUserPasswordChangeRequest_builder{User: proto.String(user.GetName())}.Build())
		wantReason(t, err, connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_SECRET_KEY_REQUIRED)
		_, err = asUser.SetUserPassword(p.h.ctx, emailauthnv1.SetUserPasswordRequest_builder{User: proto.String(user.GetName()), Password: proto.String(otherPassword)}.Build())
		wantReason(t, err, connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_SECRET_KEY_REQUIRED)
		_, err = asUser.RequireUserPasswordChange(p.h.ctx, emailauthnv1.RequireUserPasswordChangeRequest_builder{User: proto.String(user.GetName())}.Build())
		wantReason(t, err, connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_SECRET_KEY_REQUIRED)
		_, err = p.passwords.ChangePassword(p.h.ctx, emailauthnv1.ChangePasswordRequest_builder{User: proto.String(user.GetName()), NewPassword: proto.String(otherPassword)}.Build())
		wantReason(t, err, connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_PERMISSION_DENIED)
		_, err = asUser.ChangePassword(p.h.ctx, emailauthnv1.ChangePasswordRequest_builder{User: proto.String(other.GetName()), CurrentPassword: proto.String(goodPassword), NewPassword: proto.String(otherPassword)}.Build())
		wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
		_, err = asUser.DeleteUserPassword(p.h.ctx, emailauthnv1.DeleteUserPasswordRequest_builder{User: proto.String(user.GetName()), Force: proto.Bool(true)}.Build())
		wantReason(t, err, connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_SECRET_KEY_REQUIRED)
		_, err = p.passwords.SetUserPassword(p.h.ctx, emailauthnv1.SetUserPasswordRequest_builder{User: proto.String(user.GetName()), Password: proto.String("PasswordPassword")}.Build())
		wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_PASSWORD_TOO_WEAK)
	})

	t.Run("change", func(t *testing.T) {
		for _, current := range []string{otherPassword, goodPassword} {
			_, err := asUser.ChangePassword(p.h.ctx, emailauthnv1.ChangePasswordRequest_builder{User: proto.String(user.GetName()), CurrentPassword: proto.String(current), NewPassword: proto.String("short")}.Build())
			wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_PASSWORD_TOO_WEAK)
		}
		_, err := asUser.ChangePassword(p.h.ctx, emailauthnv1.ChangePasswordRequest_builder{User: proto.String(user.GetName()), CurrentPassword: proto.String(otherPassword), NewPassword: proto.String(otherPassword)}.Build())
		wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_PASSWORD_INCORRECT)
		if _, err := p.h.db.GetCredentialThrottle(p.h.ctx, sqlc.GetCredentialThrottleParams{ProjectID: p.project, Subject: "email:rpc@example.com", Factor: "password"}); err != nil {
			t.Fatalf("a wrong current password was not counted: %v", err)
		}
		changed, err := asUser.ChangePassword(p.h.ctx, emailauthnv1.ChangePasswordRequest_builder{
			User:                proto.String(user.GetName()),
			CurrentPassword:     proto.String(goodPassword),
			NewPassword:         proto.String(otherPassword),
			RevokeOtherSessions: proto.Bool(true),
		}.Build())
		if err != nil {
			t.Fatal(err)
		}
		if !changed.GetUser().GetCredentials().GetPasswordSet() {
			t.Fatalf("credentials %v", changed.GetUser().GetCredentials())
		}
		_, err = p.secret.sessions.AuthenticateSession(p.h.ctx, emailauthnv1.AuthenticateSessionRequest_builder{AccessToken: proto.String(first.GetAccessToken())}.Build())
		wantReason(t, err, connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_SESSION_REVOKED)
		if _, err := p.secret.sessions.AuthenticateSession(p.h.ctx, emailauthnv1.AuthenticateSessionRequest_builder{AccessToken: proto.String(second.GetAccessToken())}.Build()); err != nil {
			t.Fatalf("the caller's own session was revoked: %v", err)
		}
		if _, err := asUser.ChangePassword(p.h.ctx, emailauthnv1.ChangePasswordRequest_builder{User: proto.String(user.GetName()), NewPassword: proto.String(goodPassword)}.Build()); err != nil {
			t.Fatalf("a recent session without the current password: %v", err)
		}
		p.policy("reauthentication_window = INTERVAL '1 minute'")
		p.h.clock.Advance(2 * time.Minute)
		_, err = asUser.ChangePassword(p.h.ctx, emailauthnv1.ChangePasswordRequest_builder{User: proto.String(user.GetName()), NewPassword: proto.String(otherPassword)}.Build())
		wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_REAUTHENTICATION_REQUIRED)
		if p.events("password.changed") != 2 {
			t.Fatalf("%d password.changed events", p.events("password.changed"))
		}
	})

	t.Run("delete", func(t *testing.T) {
		p.policy("email_enabled = false")
		_, err := p.passwords.DeleteUserPassword(p.h.ctx, emailauthnv1.DeleteUserPasswordRequest_builder{User: proto.String(other.GetName())}.Build())
		wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_LAST_SIGN_IN_METHOD)
		deleted, err := p.passwords.DeleteUserPassword(p.h.ctx, emailauthnv1.DeleteUserPasswordRequest_builder{User: proto.String(other.GetName()), Force: proto.Bool(true)}.Build())
		if err != nil {
			t.Fatal(err)
		}
		if deleted.GetUser().GetCredentials().GetPasswordSet() || p.credential(other) != nil {
			t.Fatal("the password survived")
		}
		p.policy("email_enabled = true")
		if _, err := p.passwords.DeleteUserPassword(p.h.ctx, emailauthnv1.DeleteUserPasswordRequest_builder{User: proto.String(other.GetName())}.Build()); err != nil {
			t.Fatalf("deleting no password: %v", err)
		}
		_, err = asUser.DeleteUserPassword(p.h.ctx, emailauthnv1.DeleteUserPasswordRequest_builder{User: proto.String(user.GetName())}.Build())
		wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_REAUTHENTICATION_REQUIRED)
		p.policy("reauthentication_window = INTERVAL '10 minutes'")
		if _, err := asUser.DeleteUserPassword(p.h.ctx, emailauthnv1.DeleteUserPasswordRequest_builder{User: proto.String(user.GetName())}.Build()); err != nil {
			t.Fatal(err)
		}
		if p.events("password.removed") != 2 {
			t.Fatalf("%d password.removed events", p.events("password.removed"))
		}
	})
}

// TestPasswordOneConnection runs password sign-ins and changes side by side on a pool of one connection: a
// request that asks the pool for a second connection while its transaction holds the first never finishes.
func TestPasswordOneConnection(t *testing.T) {
	p := newPasswordWorld(t)
	const n = 6
	users := make([]*emailauthnv1.User, n)
	for i := range users {
		users[i] = p.withPassword(fmt.Sprintf("pool-%d@example.com", i), goodPassword)
	}
	one, err := postgres.Open(p.h.ctx, p.h.dbURL, 1)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(one.Close)
	p.h.db = one
	p.h.restart(nil)
	ctx, cancel := context.WithTimeout(p.h.ctx, 30*time.Second)
	defer cancel()
	run := func(user *emailauthnv1.User) error {
		created, err := p.publishable.flows.CreateFlow(ctx, emailauthnv1.CreateFlowRequest_builder{Intent: emailauthnv1.FlowIntent_FLOW_INTENT_SIGN_IN.Enum(), Email: proto.String(user.GetEmail())}.Build())
		if err != nil {
			return fmt.Errorf("create flow: %w", err)
		}
		advanced, err := p.publishable.flows.AdvanceFlow(ctx, emailauthnv1.AdvanceFlowRequest_builder{Name: proto.String(created.GetFlow().GetName()), FlowToken: proto.String(created.GetFlowToken()), Input: pwInput(goodPassword)}.Build())
		if err != nil {
			return fmt.Errorf("sign in: %w", err)
		}
		asUser := p.passwordClient(advanced.GetResult().GetAccessToken())
		if _, err := asUser.ChangePassword(ctx, emailauthnv1.ChangePasswordRequest_builder{User: proto.String(user.GetName()), NewPassword: proto.String(otherPassword)}.Build()); err != nil {
			return fmt.Errorf("change in a recent session: %w", err)
		}
		if _, err := asUser.ChangePassword(ctx, emailauthnv1.ChangePasswordRequest_builder{User: proto.String(user.GetName()), CurrentPassword: proto.String(otherPassword), NewPassword: proto.String(goodPassword)}.Build()); err != nil {
			return fmt.Errorf("change with the current password: %w", err)
		}
		if _, err := p.passwords.SetUserPassword(ctx, emailauthnv1.SetUserPasswordRequest_builder{User: proto.String(user.GetName()), Password: proto.String(otherPassword)}.Build()); err != nil {
			return fmt.Errorf("set: %w", err)
		}
		return nil
	}
	errs := make(chan error, n)
	for _, user := range users {
		go func() { errs <- run(user) }()
	}
	for range n {
		if err := <-errs; err != nil {
			t.Error(err)
		}
	}
}

func TestPasswordDashboard(t *testing.T) {
	h := newHarness(t, nil)
	h.admit("admin@example.com")
	system, err := h.db.GetSystemProject(h.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := postgres.Exec(h.ctx, h.db, "UPDATE sign_in_policy SET password_enabled = true WHERE project_id = $1", system.ID); err != nil {
		t.Fatal(err)
	}
	caller := identity.Caller{Project: system, Trusted: true}
	account, err := h.db.GetEndUserByAddress(h.ctx, sqlc.GetEndUserByAddressParams{ProjectID: system.ID, Address: "admin@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	policy, err := h.app.Identities.Policy(h.ctx, h.db.Queries, system.ID)
	if err != nil {
		t.Fatal(err)
	}
	passwords := password.New(h.app.Identities)
	prepared, err := passwords.Prepare(h.ctx, caller, policy, account, goodPassword)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.db.Tx(h.ctx, func(q *sqlc.Queries) error {
		_, _, err := passwords.Set(h.ctx, q, caller, policy, password.Change{User: account, New: prepared, Event: emailauthnv1.EventType_EVENT_TYPE_PASSWORD_SET})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	b := h.browser()
	started := b.startSignIn("admin@example.com")
	if !slices.Contains(started.GetFlow().GetFactors(), emailauthnv1.AuthFactor_AUTH_FACTOR_PASSWORD) {
		t.Fatalf("the dashboard does not offer a password: %v", started.GetFlow())
	}
	advance := func(value string) (*dashboardv1.AdvanceSignInResponse, error) {
		return b.signIns.AdvanceSignIn(h.ctx, dashboardv1.AdvanceSignInRequest_builder{Name: proto.String(started.GetName()), Input: pwInput(value)}.Build())
	}
	_, err = advance(otherPassword)
	wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_PASSWORD_INCORRECT)
	advanced, err := advance(goodPassword)
	if err != nil {
		t.Fatal(err)
	}
	if advanced.GetSignIn().GetFlow().GetState() != emailauthnv1.FlowState_FLOW_STATE_COMPLETED {
		t.Fatalf("dashboard sign-in: %v", advanced.GetSignIn().GetFlow())
	}
	if _, err := b.accounts.GetAccount(h.ctx, &dashboardv1.GetAccountRequest{}); err != nil {
		t.Fatal(err)
	}
}

func TestPasswordFloor(t *testing.T) {
	p := newPasswordWorld(t)
	adminPassword := func(cfg *config.Config) { cfg.AdminPassword = true }
	p.h.restart(adminPassword)
	p.h.admit("admin@example.com")
	system, err := p.h.db.GetSystemProject(p.h.ctx)
	if err != nil {
		t.Fatal(err)
	}
	account, err := p.h.db.GetEndUserByAddress(p.h.ctx, sqlc.GetEndUserByAddressParams{ProjectID: system.ID, Address: "admin@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	trusted := identity.Caller{Project: system, Trusted: true}
	policy, err := p.h.app.Identities.Policy(p.h.ctx, p.h.db.Queries, system.ID)
	if err != nil {
		t.Fatal(err)
	}
	passwords := password.New(p.h.app.Identities)
	prepared, err := passwords.Prepare(p.h.ctx, trusted, policy, account, goodPassword)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.h.db.Tx(p.h.ctx, func(q *sqlc.Queries) error {
		_, _, err := passwords.Set(p.h.ctx, q, trusted, policy, password.Change{User: account, New: prepared, Event: emailauthnv1.EventType_EVENT_TYPE_PASSWORD_SET})
		return err
	}); err != nil {
		t.Fatal(err)
	}

	p.withPassword("has@example.com", goodPassword)
	unset := p.createUser("none@example.com", false)
	p.setPassword(p.createUser("blocked@example.com", true), goodPassword)
	changer := p.withPassword("changer@example.com", goodPassword)
	p.withPassword("right@example.com", goodPassword)
	p.withPassword("locked@example.com", goodPassword)
	asChanger := p.passwordClient(completed(t)(p.advance(p.publishable, p.signIn(p.publishable, "changer@example.com"), pwInput(goodPassword))).GetAccessToken())
	asUnset := p.passwordClient(p.h.flowSignIn(p.secret, "none@example.com").GetAccessToken())
	flows := map[string]*emailauthnv1.CreateFlowResponse{}
	for _, email := range []string{"has@example.com", "nobody@example.com", "blocked@example.com", "none@example.com", "right@example.com", "locked@example.com"} {
		flows[email] = p.signIn(p.publishable, email)
	}
	rp := newRP(t, p.w, clientSpec("Storefront", confidentialKind, "https://app.example.com/callback"))
	visitor := p.h.visitor()
	login := visitor.begin(rp.issuer, rp.params("openid email"))
	if _, err := visitor.advance(login, identifyInput("has@example.com")); err != nil {
		t.Fatal(err)
	}
	b := p.h.browser()
	started := b.startSignIn("admin@example.com")
	advance := func(ctx context.Context, email, value string) error {
		_, err := p.publishable.flows.AdvanceFlow(ctx, emailauthnv1.AdvanceFlowRequest_builder{
			Name:      proto.String(flows[email].GetFlow().GetName()),
			FlowToken: proto.String(flows[email].GetFlowToken()),
			Input:     pwInput(value),
		}.Build())
		return err
	}
	change := func(ctx context.Context, as emailauthnv1connect.PasswordServiceClient, user *emailauthnv1.User, current, next string) error {
		_, err := as.ChangePassword(ctx, emailauthnv1.ChangePasswordRequest_builder{User: proto.String(user.GetName()), CurrentPassword: proto.String(current), NewPassword: proto.String(next)}.Build())
		return err
	}
	type outcome struct {
		code   connect.Code
		reason emailauthnv1.ErrorReason
	}
	incorrect := outcome{connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_PASSWORD_INCORRECT}

	one, err := postgres.Open(p.h.ctx, p.h.dbURL, 1)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(one.Close)

	t.Run("failures wait out the floor on one connection", func(t *testing.T) {
		p.h.db, p.h.floor = one, identity.PasswordFloor
		p.h.restart(adminPassword)
		ctx := p.h.ctx
		tests := map[string]struct {
			want outcome
			run  func() error
		}{
			"wrong password":  {incorrect, func() error { return advance(ctx, "has@example.com", otherPassword) }},
			"unknown address": {incorrect, func() error { return advance(ctx, "nobody@example.com", goodPassword) }},
			"inert flow":      {incorrect, func() error { return advance(ctx, "blocked@example.com", goodPassword) }},
			"no password":     {incorrect, func() error { return advance(ctx, "none@example.com", goodPassword) }},
			"hosted page":     {incorrect, func() error { _, err := visitor.advance(login, pwInput(otherPassword)); return err }},
			"dashboard": {incorrect, func() error {
				_, err := b.signIns.AdvanceSignIn(ctx, dashboardv1.AdvanceSignInRequest_builder{Name: proto.String(started.GetName()), Input: pwInput(otherPassword)}.Build())
				return err
			}},
			"wrong current password":  {incorrect, func() error { return change(ctx, asChanger, changer, otherPassword, otherPassword) }},
			"no current password set": {outcome{connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_PASSWORD_NOT_SET}, func() error { return change(ctx, asUnset, unset, goodPassword, otherPassword) }},
		}
		type answer struct {
			name string
			err  error
			took time.Duration
		}
		answers := make(chan answer, len(tests))
		began := time.Now()
		for name, tc := range tests {
			go func() {
				start := time.Now()
				err := tc.run()
				answers <- answer{name: name, err: err, took: time.Since(start)}
			}()
		}
		<-time.After(identity.PasswordFloor / 2)
		if _, err := p.publishable.config.GetProjectConfig(ctx, &emailauthnv1.GetProjectConfigRequest{}); err != nil {
			t.Error(err)
		}
		if probed := time.Since(began); probed >= identity.PasswordFloor {
			t.Errorf("a request on the one connection answered after %s, once the floors ended: a wait held the connection", probed)
		}
		for range tests {
			a := <-answers
			want := tests[a.name].want
			if connect.CodeOf(a.err) != want.code || apierr.ReasonOf(a.err) != want.reason {
				t.Errorf("%s: %v, want %v %v", a.name, a.err, want.code, want.reason)
			}
			if a.took < identity.PasswordFloor {
				t.Errorf("%s answered after %s, before the %s floor", a.name, a.took, identity.PasswordFloor)
			}
		}
	})

	t.Run("successes and refusals before the hash do not wait", func(t *testing.T) {
		p.h.floor = time.Minute
		p.h.restart(adminPassword)
		ctx, cancel := context.WithTimeout(p.h.ctx, 20*time.Second)
		defer cancel()
		if err := advance(ctx, "right@example.com", goodPassword); err != nil {
			t.Fatalf("a right password: %v", err)
		}
		if err := postgres.Exec(ctx, p.h.db, "INSERT INTO credential_throttle (project_id, subject, factor, failures, updated_at) VALUES ($1, 'email:locked@example.com', 'password', 100, NOW())", p.project); err != nil {
			t.Fatal(err)
		}
		wantReason(t, advance(ctx, "locked@example.com", goodPassword), connect.CodeResourceExhausted, emailauthnv1.ErrorReason_ERROR_REASON_TOO_MANY_ATTEMPTS)
		if err := change(ctx, asChanger, changer, goodPassword, otherPassword); err != nil {
			t.Fatalf("a right current password: %v", err)
		}
		wantReason(t, change(ctx, asChanger, changer, otherPassword, "short"), connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_PASSWORD_TOO_WEAK)
		if err := postgres.Exec(ctx, p.h.db, "UPDATE abuse_rules SET failed_sign_ins_per_ip_per_hour = 1 WHERE project_id = $1", p.project); err != nil {
			t.Fatal(err)
		}
		wantReason(t, advance(ctx, "has@example.com", otherPassword), connect.CodeResourceExhausted, emailauthnv1.ErrorReason_ERROR_REASON_RATE_LIMITED)
	})
}
