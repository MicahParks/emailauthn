//go:build integration

package app_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path"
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
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/v1/emailauthnv1connect"
	"github.com/MicahParks/emailauthn/internal/credential/webauthn/webauthntest"
	"github.com/MicahParks/emailauthn/internal/postgres"
)

const passkeyOrigin = "https://app.example.com"

var passkeyAAGUID = uuid.MustParse("fbfc3007-154e-4ecc-8c0b-6e020557d7bd")

type passkeyWorld struct {
	*flowWorld
	project  uuid.UUID
	passkeys emailauthnv1connect.PasskeyServiceClient
}

func newPasskeyWorld(t *testing.T) *passkeyWorld {
	t.Helper()
	f := newFlowWorld(t)
	if _, err := f.w.owner.projects.UpdateProject(f.h.ctx, adminv1.UpdateProjectRequest_builder{
		Project:    adminv1.Project_builder{Name: proto.String(f.w.project), AllowedOrigins: []string{passkeyOrigin}}.Build(),
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"allowed_origins"}},
	}.Build()); err != nil {
		t.Fatal(err)
	}
	p := &passkeyWorld{flowWorld: f, project: mustID(t, f.w.project)}
	p.policy("passkey_enabled = TRUE, passkey_rp_id = 'example.com'")
	p.passkeys = p.passkeyClient(f.w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET))
	return p
}

func (p *passkeyWorld) policy(set string) {
	p.h.t.Helper()
	if err := postgres.Exec(p.h.ctx, p.h.db, "UPDATE sign_in_policy SET "+set+" WHERE project_id = $1", p.project); err != nil {
		p.h.t.Fatal(err)
	}
}

func (p *passkeyWorld) passkeyClient(token string) emailauthnv1connect.PasskeyServiceClient {
	return emailauthnv1connect.NewPasskeyServiceClient(rpcClient(&http.Client{Transport: keyTransport{key: token}}, p.h.api))
}

func (p *passkeyWorld) register(client emailauthnv1connect.PasskeyServiceClient, user string, a *webauthntest.Authenticator, origin string) (*emailauthnv1.FinishPasskeyRegistrationResponse, error) {
	begun, err := client.BeginPasskeyRegistration(p.h.ctx, emailauthnv1.BeginPasskeyRegistrationRequest_builder{Parent: proto.String(user)}.Build())
	if err != nil {
		return nil, err
	}
	credential, err := a.Register(begun.GetCreationOptions(), origin)
	if err != nil {
		p.h.t.Fatal(err)
	}
	return client.FinishPasskeyRegistration(p.h.ctx, emailauthnv1.FinishPasskeyRegistrationRequest_builder{
		Registration: proto.String(begun.GetRegistration()),
		Credential:   proto.String(credential),
	}.Build())
}

func (p *passkeyWorld) enroll(user string, a *webauthntest.Authenticator) *emailauthnv1.Passkey {
	p.h.t.Helper()
	finished, err := p.register(p.passkeys, user, a, passkeyOrigin)
	if err != nil {
		p.h.t.Fatal(err)
	}
	return finished.GetPasskey()
}

func (p *passkeyWorld) userWithPasskey(email string, setup func(a *webauthntest.Authenticator)) (*emailauthnv1.User, *webauthntest.Authenticator) {
	p.h.t.Helper()
	user := p.createUser(email, false)
	a := webauthntest.New(passkeyAAGUID)
	if setup != nil {
		setup(a)
	}
	p.enroll(user.GetName(), a)
	return user, a
}

func (p *passkeyWorld) events() []string {
	p.h.t.Helper()
	types, err := postgres.Strings(p.h.ctx, p.h.db, "SELECT type FROM security_event WHERE project_id = '"+p.project.String()+"' ORDER BY id")
	if err != nil {
		p.h.t.Fatal(err)
	}
	return types
}

func (p *passkeyWorld) list(user string) []*emailauthnv1.Passkey {
	p.h.t.Helper()
	listed, err := p.passkeys.ListPasskeys(p.h.ctx, emailauthnv1.ListPasskeysRequest_builder{Parent: proto.String(user)}.Build())
	if err != nil {
		p.h.t.Fatal(err)
	}
	return listed.GetPasskeys()
}

func passkeyAssertion(value string) *emailauthnv1.FlowInput {
	return emailauthnv1.FlowInput_builder{PasskeyAssertion: proto.String(value)}.Build()
}

func (p *passkeyWorld) assert(a *webauthntest.Authenticator, flow *emailauthnv1.Flow, origin string) string {
	p.h.t.Helper()
	options := flow.GetPasskeyRequestOptions()
	if options == "" {
		p.h.t.Fatalf("no passkey request options at %v", flow.GetStep())
	}
	assertion, err := a.Assert(options, origin)
	if err != nil {
		p.h.t.Fatal(err)
	}
	return assertion
}

func passkeyMetadata(err error) map[string]string {
	var connectErr *connect.Error
	if !errors.As(err, &connectErr) {
		return nil
	}
	for _, d := range connectErr.Details() {
		if msg, valueErr := connectproto.UnmarshalErrorDetail(d); valueErr == nil {
			if info, ok := msg.(*errdetails.ErrorInfo); ok {
				return info.GetMetadata()
			}
		}
	}
	return nil
}

func allowCredentials(t *testing.T, options string) []string {
	t.Helper()
	var parsed struct {
		Allow []struct {
			ID string `json:"id"`
		} `json:"allowCredentials"`
	}
	if err := json.Unmarshal([]byte(options), &parsed); err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for _, c := range parsed.Allow {
		ids = append(ids, c.ID)
	}
	return ids
}

func signInStart() emailauthnv1.CreateFlowRequest_builder {
	return emailauthnv1.CreateFlowRequest_builder{Intent: emailauthnv1.FlowIntent_FLOW_INTENT_SIGN_IN.Enum()}
}

func TestPasskeyService(t *testing.T) {
	p := newPasskeyWorld(t)
	user := p.createUser("ada@example.com", false)
	a := webauthntest.New(passkeyAAGUID)

	finished, err := p.register(p.passkeys, user.GetName(), a, passkeyOrigin)
	if err != nil || len(finished.GetRecoveryCodes()) != 0 {
		t.Fatalf("finished %v, %v", finished, err)
	}
	created := finished.GetPasskey()
	if created.GetDisplayName() != "Apple Passwords" || created.GetRpId() != "example.com" || created.GetAaguid() != passkeyAAGUID.String() ||
		!slices.Equal(created.GetTransports(), []string{"internal", "hybrid"}) || created.HasLastUseTime() {
		t.Fatalf("created %v", created)
	}
	if listed := p.list(user.GetName()); len(listed) != 1 || listed[0].GetName() != created.GetName() {
		t.Fatalf("listed %v", listed)
	}
	if !slices.Contains(p.events(), "passkey.registered") {
		t.Fatalf("events %v", p.events())
	}

	t.Run("the same credential again", func(t *testing.T) {
		_, err := p.register(p.passkeys, user.GetName(), a, passkeyOrigin)
		wantReason(t, err, connect.CodeAlreadyExists, emailauthnv1.ErrorReason_ERROR_REASON_PASSKEY_ALREADY_REGISTERED)
	})
	t.Run("an origin the project does not allow", func(t *testing.T) {
		_, err := p.register(p.passkeys, user.GetName(), webauthntest.New(passkeyAAGUID), "https://evil.example.net")
		wantReason(t, err, connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_PASSKEY_ORIGIN_NOT_ALLOWED)
	})
	t.Run("a registration is single use and expires", func(t *testing.T) {
		begun, err := p.passkeys.BeginPasskeyRegistration(p.h.ctx, emailauthnv1.BeginPasskeyRegistrationRequest_builder{Parent: proto.String(user.GetName())}.Build())
		if err != nil {
			t.Fatal(err)
		}
		other := webauthntest.New(passkeyAAGUID)
		wrong, err := other.Register(begun.GetCreationOptions(), "https://evil.example.net")
		if err != nil {
			t.Fatal(err)
		}
		finish := func(credential string) error {
			_, err := p.passkeys.FinishPasskeyRegistration(p.h.ctx, emailauthnv1.FinishPasskeyRegistrationRequest_builder{
				Registration: proto.String(begun.GetRegistration()),
				Credential:   proto.String(credential),
			}.Build())
			return err
		}
		wantReason(t, finish(wrong), connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_PASSKEY_ORIGIN_NOT_ALLOWED)
		right, err := other.Register(begun.GetCreationOptions(), passkeyOrigin)
		if err != nil {
			t.Fatal(err)
		}
		wantReason(t, finish(right), connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)

		begun, err = p.passkeys.BeginPasskeyRegistration(p.h.ctx, emailauthnv1.BeginPasskeyRegistrationRequest_builder{Parent: proto.String(user.GetName())}.Build())
		if err != nil {
			t.Fatal(err)
		}
		late, err := other.Register(begun.GetCreationOptions(), passkeyOrigin)
		if err != nil {
			t.Fatal(err)
		}
		p.h.clock.Advance(6 * time.Minute)
		wantReason(t, finish(late), connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	})
	t.Run("rename", func(t *testing.T) {
		rename := func(name string, paths ...string) (*emailauthnv1.UpdatePasskeyResponse, error) {
			return p.passkeys.UpdatePasskey(p.h.ctx, emailauthnv1.UpdatePasskeyRequest_builder{
				Passkey:    emailauthnv1.Passkey_builder{Name: proto.String(created.GetName()), DisplayName: proto.String(name)}.Build(),
				UpdateMask: &fieldmaskpb.FieldMask{Paths: paths},
			}.Build())
		}
		renamed, err := rename("Work phone", "display_name")
		if err != nil || renamed.GetPasskey().GetDisplayName() != "Work phone" {
			t.Fatalf("renamed %v, %v", renamed, err)
		}
		_, err = rename("x", "rp_id")
		wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
		_, err = rename(strings.Repeat("a", 65), "display_name")
		wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
		_, err = rename("", "display_name")
		wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
	})
	t.Run("the last way in", func(t *testing.T) {
		p.policy("email_enabled = FALSE")
		defer p.policy("email_enabled = TRUE")
		_, err := p.passkeys.DeletePasskey(p.h.ctx, emailauthnv1.DeletePasskeyRequest_builder{Name: proto.String(created.GetName())}.Build())
		wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_LAST_SIGN_IN_METHOD)
		if _, err := p.passkeys.DeletePasskey(p.h.ctx, emailauthnv1.DeletePasskeyRequest_builder{Name: proto.String(created.GetName()), Force: proto.Bool(true)}.Build()); err != nil {
			t.Fatal(err)
		}
		if listed := p.list(user.GetName()); len(listed) != 0 {
			t.Fatalf("listed %v", listed)
		}
		if !slices.Contains(p.events(), "passkey.removed") {
			t.Fatalf("events %v", p.events())
		}
		_, err = p.passkeys.DeletePasskey(p.h.ctx, emailauthnv1.DeletePasskeyRequest_builder{Name: proto.String(created.GetName())}.Build())
		wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	})
	t.Run("twenty per user", func(t *testing.T) {
		capped := p.createUser("capped@example.com", false)
		for range 20 {
			p.enroll(capped.GetName(), webauthntest.New(passkeyAAGUID))
		}
		_, err := p.passkeys.BeginPasskeyRegistration(p.h.ctx, emailauthnv1.BeginPasskeyRegistrationRequest_builder{Parent: proto.String(capped.GetName())}.Build())
		wantReason(t, err, connect.CodeResourceExhausted, emailauthnv1.ErrorReason_ERROR_REASON_LIMIT_REACHED)
		if md := passkeyMetadata(err); md["limit"] != "passkeys" || md["max"] != "20" {
			t.Fatalf("metadata %v", md)
		}
	})
	t.Run("passkeys off", func(t *testing.T) {
		p.policy("passkey_enabled = FALSE")
		defer p.policy("passkey_enabled = TRUE")
		_, err := p.passkeys.BeginPasskeyRegistration(p.h.ctx, emailauthnv1.BeginPasskeyRegistrationRequest_builder{Parent: proto.String(user.GetName())}.Build())
		wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FACTOR_NOT_ENABLED)
	})
}

func TestPasskeyServiceUserCaller(t *testing.T) {
	p := newPasskeyWorld(t)
	p.policy("mfa = 'optional'")
	user := p.createUser("ada@example.com", false)
	other := p.createUser("grace@example.com", false)
	signedIn := p.h.flowSignIn(p.secret, "ada@example.com")
	own := p.passkeyClient(signedIn.GetAccessToken())

	_, err := own.ListPasskeys(p.h.ctx, emailauthnv1.ListPasskeysRequest_builder{Parent: proto.String(other.GetName())}.Build())
	wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	_, err = p.register(own, other.GetName(), webauthntest.New(passkeyAAGUID), passkeyOrigin)
	wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)

	a := webauthntest.New(passkeyAAGUID)
	finished, err := p.register(own, user.GetName(), a, passkeyOrigin)
	if err != nil || len(finished.GetRecoveryCodes()) != 10 {
		t.Fatalf("finished %v, %v", finished, err)
	}
	recoveryCodes := func() string {
		count, err := postgres.Strings(p.h.ctx, p.h.db, "SELECT count(*)::text FROM recovery_code WHERE user_id = '"+path.Base(user.GetName())+"'")
		if err != nil {
			t.Fatal(err)
		}
		return count[0]
	}
	if recoveryCodes() != "10" {
		t.Fatalf("recovery codes %s", recoveryCodes())
	}
	remove := func(client emailauthnv1connect.PasskeyServiceClient, force bool) error {
		_, err := client.DeletePasskey(p.h.ctx, emailauthnv1.DeletePasskeyRequest_builder{Name: proto.String(finished.GetPasskey().GetName()), Force: proto.Bool(force)}.Build())
		return err
	}
	err = remove(own, false)
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_REAUTHENTICATION_REQUIRED)
	if md := passkeyMetadata(err); md["required_aal"] != "2" || md["max_age_seconds"] != "600" {
		t.Fatalf("metadata %v", md)
	}
	wantReason(t, remove(own, true), connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_SECRET_KEY_REQUIRED)

	created := p.start(p.publishable, signInStart())
	done, err := p.advance(p.publishable, created, passkeyAssertion(p.assert(a, created.GetFlow(), passkeyOrigin)))
	if err != nil || done.GetResult().GetSession().GetAal() != 2 {
		t.Fatalf("passkey sign-in %v, %v", done, err)
	}
	stepped := p.passkeyClient(done.GetResult().GetAccessToken())

	p.policy("reauthentication_window = INTERVAL '1 minute'")
	p.h.clock.Advance(2 * time.Minute)
	err = remove(stepped, false)
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_REAUTHENTICATION_REQUIRED)
	_, err = stepped.BeginPasskeyRegistration(p.h.ctx, emailauthnv1.BeginPasskeyRegistrationRequest_builder{Parent: proto.String(user.GetName())}.Build())
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_REAUTHENTICATION_REQUIRED)

	again := p.start(p.publishable, signInStart())
	fresh, err := p.advance(p.publishable, again, passkeyAssertion(p.assert(a, again.GetFlow(), passkeyOrigin)))
	if err != nil {
		t.Fatal(err)
	}
	if err := remove(p.passkeyClient(fresh.GetResult().GetAccessToken()), false); err != nil {
		t.Fatal(err)
	}
	if recoveryCodes() != "0" {
		t.Fatalf("recovery codes %s after the last second factor went", recoveryCodes())
	}
}

func TestPasskeyDiscoverableSignIn(t *testing.T) {
	tests := map[string]struct {
		policy  string
		setup   func(a *webauthntest.Authenticator)
		wantAAL int32
		wantAMR []string
	}{
		"a synced passkey with user verification": {
			setup:   func(a *webauthntest.Authenticator) { a.BE, a.BS = true, true },
			wantAAL: 2,
			wantAMR: []string{"swk", "user", "mfa"},
		},
		"a hardware key without user verification": {
			setup:   func(a *webauthntest.Authenticator) { a.UV = false },
			wantAAL: 1,
			wantAMR: []string{"hwk"},
		},
		"user verification that does not satisfy MFA": {
			policy:  "passkey_satisfies_mfa = FALSE",
			wantAAL: 1,
			wantAMR: []string{"hwk", "user"},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			p := newPasskeyWorld(t)
			if tc.policy != "" {
				p.policy(tc.policy)
			}
			user, a := p.userWithPasskey("ada@example.com", tc.setup)
			created := p.start(p.publishable, signInStart())
			flow := created.GetFlow()
			if flow.GetStep() != emailauthnv1.FlowStep_FLOW_STEP_IDENTIFY || !slices.Contains(flow.GetFactors(), emailauthnv1.AuthFactor_AUTH_FACTOR_PASSKEY) {
				t.Fatalf("flow %v", flow)
			}
			if allow := allowCredentials(t, flow.GetPasskeyRequestOptions()); len(allow) != 0 {
				t.Fatalf("allowCredentials before the user is known: %v", allow)
			}
			assertion := p.assert(a, flow, passkeyOrigin)
			done, err := p.advance(p.publishable, created, passkeyAssertion(assertion))
			if err != nil {
				t.Fatal(err)
			}
			result := done.GetResult()
			if done.GetFlow().GetState() != emailauthnv1.FlowState_FLOW_STATE_COMPLETED || result.GetUser().GetName() != user.GetName() || result.GetAccessToken() == "" {
				t.Fatalf("done %v", done)
			}
			if result.GetSession().GetAal() != tc.wantAAL || !slices.Equal(result.GetSession().GetAmr(), tc.wantAMR) {
				t.Fatalf("session aal %d amr %v, want %d %v", result.GetSession().GetAal(), result.GetSession().GetAmr(), tc.wantAAL, tc.wantAMR)
			}
			if listed := p.list(user.GetName()); !listed[0].HasLastUseTime() {
				t.Fatalf("last use not recorded: %v", listed[0])
			}

			replay := p.start(p.publishable, signInStart())
			_, err = p.advance(p.publishable, replay, passkeyAssertion(assertion))
			wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_PASSKEY_INVALID)
		})
	}
}

func TestPasskeySignInRefusals(t *testing.T) {
	p := newPasskeyWorld(t)
	_, a := p.userWithPasskey("ada@example.com", nil)
	_, b := p.userWithPasskey("grace@example.com", nil)
	blockedUser, blocked := p.userWithPasskey("blocked@example.com", nil)
	if _, err := p.secret.users.UpdateUser(p.h.ctx, emailauthnv1.UpdateUserRequest_builder{
		User:       emailauthnv1.User_builder{Name: proto.String(blockedUser.GetName()), Blocked: proto.Bool(true)}.Build(),
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"blocked"}},
	}.Build()); err != nil {
		t.Fatal(err)
	}

	tests := map[string]struct {
		email      string
		auth       *webauthntest.Authenticator
		origin     string
		code       connect.Code
		wantReason emailauthnv1.ErrorReason
		attempt    bool
	}{
		"an origin the project does not allow": {
			auth: a, origin: "https://evil.example.net",
			code: connect.CodePermissionDenied, wantReason: emailauthnv1.ErrorReason_ERROR_REASON_PASSKEY_ORIGIN_NOT_ALLOWED, attempt: true,
		},
		"another user's passkey after identifying": {
			email: "ada@example.com", auth: b,
			code: connect.CodeInvalidArgument, wantReason: emailauthnv1.ErrorReason_ERROR_REASON_PASSKEY_INVALID, attempt: true,
		},
		"a passkey for an address with no user": {
			email: "nobody@example.com", auth: a,
			code: connect.CodeInvalidArgument, wantReason: emailauthnv1.ErrorReason_ERROR_REASON_PASSKEY_INVALID, attempt: true,
		},
		"an unregistered passkey": {
			auth: webauthntest.New(passkeyAAGUID),
			code: connect.CodeInvalidArgument, wantReason: emailauthnv1.ErrorReason_ERROR_REASON_PASSKEY_INVALID, attempt: true,
		},
		"a blocked user": {
			auth: blocked,
			code: connect.CodePermissionDenied, wantReason: emailauthnv1.ErrorReason_ERROR_REASON_USER_BLOCKED,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			b := signInStart()
			if tc.email != "" {
				b.Email = proto.String(tc.email)
			}
			created := p.start(p.publishable, b)
			origin := passkeyOrigin
			if tc.origin != "" {
				origin = tc.origin
			}
			assertion := p.assert(tc.auth, created.GetFlow(), origin)
			_, err := p.advance(p.publishable, created, passkeyAssertion(assertion))
			wantReason(t, err, tc.code, tc.wantReason)
			got, err := p.publishable.flows.GetFlow(p.h.ctx, emailauthnv1.GetFlowRequest_builder{Name: proto.String(created.GetFlow().GetName()), FlowToken: proto.String(created.GetFlowToken())}.Build())
			if err != nil {
				t.Fatal(err)
			}
			wantRemaining := int32(10)
			if tc.attempt {
				wantRemaining = 9
			}
			if got.GetFlow().GetRemainingAttempts() != wantRemaining || got.GetFlow().GetState() != emailauthnv1.FlowState_FLOW_STATE_ACTIVE {
				t.Fatalf("flow %v", got.GetFlow())
			}
			if tc.attempt && got.GetFlow().GetPasskeyRequestOptions() == created.GetFlow().GetPasskeyRequestOptions() {
				t.Fatal("a checked challenge was offered again")
			}
		})
	}

	t.Run("passkeys off", func(t *testing.T) {
		p.policy("passkey_enabled = FALSE")
		defer p.policy("passkey_enabled = TRUE")
		created := p.start(p.publishable, signInStart())
		if created.GetFlow().GetPasskeyRequestOptions() != "" || slices.Contains(created.GetFlow().GetFactors(), emailauthnv1.AuthFactor_AUTH_FACTOR_PASSKEY) {
			t.Fatalf("flow %v", created.GetFlow())
		}
		_, err := p.advance(p.publishable, created, passkeyAssertion("{}"))
		wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FACTOR_NOT_ENABLED)
	})
}

func TestPasskeyFirstFactor(t *testing.T) {
	p := newPasskeyWorld(t)
	user, a := p.userWithPasskey("ada@example.com", nil)
	b := signInStart()
	b.Email = proto.String("ada@example.com")
	created := p.start(p.publishable, b)
	flow := created.GetFlow()
	if flow.GetStep() != emailauthnv1.FlowStep_FLOW_STEP_FIRST_FACTOR || flow.HasEmailChallenge() {
		t.Fatalf("an email went out although a passkey is offered: %v", flow)
	}
	done, err := p.advance(p.publishable, created, passkeyAssertion(p.assert(a, flow, passkeyOrigin)))
	if err != nil || done.GetResult().GetUser().GetName() != user.GetName() {
		t.Fatalf("done %v, %v", done, err)
	}
}

func TestPasskeySecondFactor(t *testing.T) {
	p := newPasskeyWorld(t)
	p.policy("mfa = 'optional'")
	user, a := p.userWithPasskey("ada@example.com", nil)
	second := webauthntest.New(passkeyAAGUID)
	second.BE, second.BS = true, true
	p.enroll(user.GetName(), second)

	created := p.h.returnedFlow(p.secret, "ada@example.com")
	advanced, err := p.secret.flows.AdvanceFlow(p.h.ctx, emailCodeRequest(created, created.GetCode()))
	if err != nil {
		t.Fatal(err)
	}
	flow := advanced.GetFlow()
	if flow.GetStep() != emailauthnv1.FlowStep_FLOW_STEP_SECOND_FACTOR || flow.GetRequiredAal() != 2 || !slices.Contains(flow.GetFactors(), emailauthnv1.AuthFactor_AUTH_FACTOR_PASSKEY) {
		t.Fatalf("flow %v", flow)
	}
	if allow := allowCredentials(t, flow.GetPasskeyRequestOptions()); len(allow) != 2 {
		t.Fatalf("allowCredentials %v", allow)
	}
	done, err := p.advance(p.secret, created, passkeyAssertion(p.assert(a, flow, passkeyOrigin)))
	if err != nil {
		t.Fatal(err)
	}
	session := done.GetResult().GetSession()
	if session.GetAal() != 2 || !slices.Equal(session.GetAmr(), []string{"email", "hwk", "user", "mfa"}) {
		t.Fatalf("session %v", session)
	}

	t.Run("not when the first factor was a passkey", func(t *testing.T) {
		p.policy("passkey_satisfies_mfa = FALSE")
		defer p.policy("passkey_satisfies_mfa = TRUE")
		created := p.start(p.publishable, signInStart())
		done, err := p.advance(p.publishable, created, passkeyAssertion(p.assert(a, created.GetFlow(), passkeyOrigin)))
		if err != nil {
			t.Fatal(err)
		}
		if slices.Contains(done.GetFlow().GetFactors(), emailauthnv1.AuthFactor_AUTH_FACTOR_PASSKEY) || done.GetResult().GetSession().GetAal() == 2 {
			t.Fatalf("done %v", done.GetFlow())
		}
	})
}

func TestPasskeySignCount(t *testing.T) {
	tests := map[string]struct {
		synced  bool
		counter uint32
		refused bool
	}{
		"a cloned hardware key is refused":                      {counter: 1, refused: true},
		"a hardware key whose counter drops to zero is refused": {counter: 0, refused: true},
		"a synced passkey is only logged":                       {synced: true, counter: 1},
		"a synced passkey that drops to zero is only logged":    {synced: true, counter: 0},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			p := newPasskeyWorld(t)
			_, a := p.userWithPasskey("ada@example.com", func(a *webauthntest.Authenticator) {
				a.Counting, a.BE, a.BS = true, tc.synced, tc.synced
			})
			created := p.start(p.publishable, signInStart())
			if _, err := p.advance(p.publishable, created, passkeyAssertion(p.assert(a, created.GetFlow(), passkeyOrigin))); err != nil {
				t.Fatal(err)
			}
			a.Counter, a.Counting = tc.counter, false
			again := p.start(p.publishable, signInStart())
			_, err := p.advance(p.publishable, again, passkeyAssertion(p.assert(a, again.GetFlow(), passkeyOrigin)))
			regressed := slices.Contains(p.events(), "passkey.sign_count_regressed")
			if tc.refused {
				wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_PASSKEY_INVALID)
				if !regressed {
					t.Fatalf("events %v", p.events())
				}
				return
			}
			if err != nil || regressed {
				t.Fatalf("err %v, events %v", err, p.events())
			}
		})
	}
}

func TestPasskeyEnrollRequired(t *testing.T) {
	p := newPasskeyWorld(t)
	p.policy("mfa = 'required', mfa_totp = FALSE")
	p.createUser("ada@example.com", false)
	created := p.h.returnedFlow(p.secret, "ada@example.com")
	advanced, err := p.secret.flows.AdvanceFlow(p.h.ctx, emailCodeRequest(created, created.GetCode()))
	if err != nil {
		t.Fatal(err)
	}
	flow := advanced.GetFlow()
	if flow.GetStep() != emailauthnv1.FlowStep_FLOW_STEP_ENROLL || !flow.GetEnrollment().GetRequired() || flow.GetSkippable() || flow.GetPasskeyCreationOptions() != "" {
		t.Fatalf("flow %v", flow)
	}
	a := webauthntest.New(passkeyAAGUID)
	registration := func(credential string) *emailauthnv1.FlowInput {
		return emailauthnv1.FlowInput_builder{PasskeyRegistration: emailauthnv1.PasskeyRegistrationInput_builder{Credential: proto.String(credential), DisplayName: proto.String("Laptop")}.Build()}.Build()
	}
	_, err = p.advance(p.secret, created, registration("{}"))
	wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_PASSKEY_REGISTRATION_INVALID)

	begin := emailauthnv1.FlowInput_builder{BeginPasskeyRegistration: &emptypb.Empty{}}.Build()
	begun, err := p.advance(p.secret, created, begin)
	if err != nil || begun.GetFlow().GetPasskeyCreationOptions() == "" {
		t.Fatalf("begun %v, %v", begun, err)
	}
	wrong, err := a.Register(begun.GetFlow().GetPasskeyCreationOptions(), "https://evil.example.net")
	if err != nil {
		t.Fatal(err)
	}
	_, err = p.advance(p.secret, created, registration(wrong))
	wantReason(t, err, connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_PASSKEY_ORIGIN_NOT_ALLOWED)

	begun, err = p.advance(p.secret, created, begin)
	if err != nil {
		t.Fatal(err)
	}
	var options struct {
		RP   struct{ Name string }
		User struct{ Name string }
	}
	if err := json.Unmarshal([]byte(begun.GetFlow().GetPasskeyCreationOptions()), &options); err != nil {
		t.Fatal(err)
	}
	if options.User.Name != "ada@example.com" || options.RP.Name == "" || strings.Contains(strings.ToLower(options.RP.Name), "emailauthn") {
		t.Fatalf("creation options %+v", options)
	}
	right, err := a.Register(begun.GetFlow().GetPasskeyCreationOptions(), passkeyOrigin)
	if err != nil {
		t.Fatal(err)
	}
	done, err := p.advance(p.secret, created, registration(right))
	if err != nil {
		t.Fatal(err)
	}
	if done.GetResult().GetSession().GetAal() != 2 || !slices.Equal(done.GetResult().GetSession().GetAmr(), []string{"email", "hwk", "user", "mfa"}) {
		t.Fatalf("done %v", done)
	}
	if len(done.GetRecoveryCodes()) != 10 {
		t.Fatalf("recovery codes %v", done.GetRecoveryCodes())
	}
	listed := p.list(done.GetResult().GetUser().GetName())
	if len(listed) != 1 || listed[0].GetDisplayName() != "Laptop" {
		t.Fatalf("listed %v", listed)
	}
}

func TestPasskeyEnrollOffer(t *testing.T) {
	p := newPasskeyWorld(t)
	p.createUser("ada@example.com", false)
	p.createUser("grace@example.com", false)
	offered := func(email string) (*emailauthnv1.CreateFlowResponse, *emailauthnv1.AdvanceFlowResponse) {
		t.Helper()
		req := returnedFlowRequest(email)
		req.SetOfferEnrollment(true)
		created, err := p.secret.flows.CreateFlow(p.h.ctx, req)
		if err != nil {
			t.Fatal(err)
		}
		advanced, err := p.secret.flows.AdvanceFlow(p.h.ctx, emailCodeRequest(created, created.GetCode()))
		if err != nil {
			t.Fatal(err)
		}
		return created, advanced
	}

	created, advanced := offered("ada@example.com")
	flow := advanced.GetFlow()
	if flow.GetStep() != emailauthnv1.FlowStep_FLOW_STEP_ENROLL || flow.GetEnrollment().GetRequired() || !flow.GetSkippable() ||
		!slices.Equal(flow.GetFactors(), []emailauthnv1.AuthFactor{emailauthnv1.AuthFactor_AUTH_FACTOR_PASSKEY}) {
		t.Fatalf("flow %v", flow)
	}
	skipped, err := p.advance(p.secret, created, emailauthnv1.FlowInput_builder{Skip: &emptypb.Empty{}}.Build())
	if err != nil || skipped.GetFlow().GetState() != emailauthnv1.FlowState_FLOW_STATE_COMPLETED {
		t.Fatalf("skipped %v, %v", skipped, err)
	}
	if _, again := offered("ada@example.com"); again.GetFlow().GetState() != emailauthnv1.FlowState_FLOW_STATE_COMPLETED {
		t.Fatalf("a dismissed offer came back: %v", again.GetFlow())
	}

	created, _ = offered("grace@example.com")
	begun, err := p.advance(p.secret, created, emailauthnv1.FlowInput_builder{BeginPasskeyRegistration: &emptypb.Empty{}}.Build())
	if err != nil {
		t.Fatal(err)
	}
	credential, err := webauthntest.New(passkeyAAGUID).Register(begun.GetFlow().GetPasskeyCreationOptions(), passkeyOrigin)
	if err != nil {
		t.Fatal(err)
	}
	done, err := p.advance(p.secret, created, emailauthnv1.FlowInput_builder{PasskeyRegistration: emailauthnv1.PasskeyRegistrationInput_builder{Credential: proto.String(credential)}.Build()}.Build())
	if err != nil || done.GetFlow().GetState() != emailauthnv1.FlowState_FLOW_STATE_COMPLETED || done.GetResult().GetSession().GetAal() != 1 {
		t.Fatalf("done %v, %v", done, err)
	}
	if listed := p.list(done.GetResult().GetUser().GetName()); len(listed) != 1 {
		t.Fatalf("listed %v", listed)
	}
	if _, again := offered("grace@example.com"); again.GetFlow().GetState() != emailauthnv1.FlowState_FLOW_STATE_COMPLETED {
		t.Fatalf("offered to a user who has a passkey: %v", again.GetFlow())
	}

	t.Run("a sign-in approved elsewhere is not handed over where the offer ends", func(t *testing.T) {
		p.createUser("eve@example.com", false)
		created := p.start(p.secret, emailauthnv1.CreateFlowRequest_builder{
			Intent:          emailauthnv1.FlowIntent_FLOW_INTENT_SIGN_IN.Enum(),
			Email:           proto.String("eve@example.com"),
			OfferEnrollment: proto.Bool(true),
			SendEmail:       returned(),
		})
		if _, err := p.publishable.flows.VerifyEmailLink(p.h.ctx, emailauthnv1.VerifyEmailLinkRequest_builder{
			LinkToken: proto.String(linkToken(t, created.GetLink())),
			Decision:  emailauthnv1.LinkDecision_LINK_DECISION_APPROVE.Enum(),
		}.Build()); err != nil {
			t.Fatal(err)
		}
		skipped, err := p.advance(p.publishable, created, emailauthnv1.FlowInput_builder{Skip: &emptypb.Empty{}}.Build())
		if err != nil {
			t.Fatal(err)
		}
		if flow := skipped.GetFlow(); flow.GetState() != emailauthnv1.FlowState_FLOW_STATE_COMPLETED || !flow.GetApprovedElsewhere() || skipped.HasResult() {
			t.Fatalf("the original browser got %v without confirming", skipped)
		}
		_, err = p.collect(p.publishable, created, false)
		wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_CONFIRMATION_REQUIRED)
		collected, err := p.collect(p.publishable, created, true)
		if err != nil || collected.GetResult().GetAccessToken() == "" {
			t.Fatalf("collected %v, %v", collected, err)
		}
	})
	t.Run("not without offer_enrollment", func(t *testing.T) {
		p.createUser("lin@example.com", false)
		if result := p.h.flowSignIn(p.secret, "lin@example.com"); result.GetAccessToken() == "" {
			t.Fatal("no session")
		}
	})
}

func TestPasskeyReauthenticate(t *testing.T) {
	p := newPasskeyWorld(t)
	user, a := p.userWithPasskey("ada@example.com", nil)
	signedIn := p.h.flowSignIn(p.secret, "ada@example.com")
	own := p.h.sdk(signedIn.GetAccessToken(), "")
	before := len(p.captured("ada@example.com"))
	created, err := own.flows.CreateFlow(p.h.ctx, emailauthnv1.CreateFlowRequest_builder{Intent: emailauthnv1.FlowIntent_FLOW_INTENT_REAUTHENTICATE.Enum()}.Build())
	if err != nil {
		t.Fatal(err)
	}
	flow := created.GetFlow()
	if !slices.Contains(flow.GetFactors(), emailauthnv1.AuthFactor_AUTH_FACTOR_PASSKEY) || flow.HasEmailChallenge() || len(p.captured("ada@example.com")) != before {
		t.Fatalf("flow %v", flow)
	}
	listed := p.list(user.GetName())
	if allow := allowCredentials(t, flow.GetPasskeyRequestOptions()); !slices.Equal(allow, []string{listed[0].GetCredentialId()}) {
		t.Fatalf("allowCredentials %v", allow)
	}
	done, err := p.advance(own, created, passkeyAssertion(p.assert(a, flow, passkeyOrigin)))
	if err != nil || done.GetResult().GetAccessToken() == "" || done.GetResult().GetSession().GetAal() != 2 {
		t.Fatalf("done %v, %v", done, err)
	}

	t.Run("a user without passkeys gets the email at once", func(t *testing.T) {
		p.createUser("grace@example.com", false)
		grace := p.h.sdk(p.h.flowSignIn(p.secret, "grace@example.com").GetAccessToken(), "")
		created, err := grace.flows.CreateFlow(p.h.ctx, emailauthnv1.CreateFlowRequest_builder{Intent: emailauthnv1.FlowIntent_FLOW_INTENT_REAUTHENTICATE.Enum()}.Build())
		if err != nil {
			t.Fatal(err)
		}
		if slices.Contains(created.GetFlow().GetFactors(), emailauthnv1.AuthFactor_AUTH_FACTOR_PASSKEY) || !created.GetFlow().HasEmailChallenge() {
			t.Fatalf("flow %v", created.GetFlow())
		}
	})
}

func TestPasskeyRelatedOrigins(t *testing.T) {
	p := newPasskeyWorld(t)
	get := func() (int, string) {
		t.Helper()
		res, err := http.Get(p.h.server.URL + "/.well-known/webauthn")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		return res.StatusCode, strings.TrimSpace(string(body))
	}
	if status, _ := get(); status != http.StatusNotFound {
		t.Fatalf("status %d with no project on the instance host", status)
	}
	host := strings.TrimPrefix(p.h.server.URL, "http://")
	host = host[:strings.LastIndex(host, ":")]
	p.policy("passkey_rp_id = '" + host + "'")
	if _, err := p.w.owner.projects.UpdateProject(p.h.ctx, adminv1.UpdateProjectRequest_builder{
		Project:    adminv1.Project_builder{Name: proto.String(p.w.project), AllowedOrigins: []string{passkeyOrigin, "https://shop.example.org"}}.Build(),
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"allowed_origins"}},
	}.Build()); err != nil {
		t.Fatal(err)
	}
	status, body := get()
	if status != http.StatusOK || body != `{"origins":["https://app.example.com","https://shop.example.org"]}` {
		t.Fatalf("status %d body %s", status, body)
	}
	sites := []string{passkeyOrigin, "https://a.example.org", "https://b.test", "https://c.test", "https://d.test", "https://e.test", "https://f.test"}
	if _, err := p.w.owner.projects.UpdateProject(p.h.ctx, adminv1.UpdateProjectRequest_builder{
		Project:    adminv1.Project_builder{Name: proto.String(p.w.project), AllowedOrigins: sites}.Build(),
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"allowed_origins"}},
	}.Build()); err != nil {
		t.Fatal(err)
	}
	got, err := adminv1connect.NewSignInPolicyServiceClient(rpcClient(p.w.owner.client, p.h.api)).GetSignInPolicy(p.h.ctx, adminv1.GetSignInPolicyRequest_builder{Name: proto.String(p.w.project + "/signInPolicy")}.Build())
	if err != nil {
		t.Fatal(err)
	}
	var past []string
	for _, o := range got.GetSignInPolicy().GetPasskeyOrigins() {
		if o.GetPastLabelLimit() {
			past = append(past, o.GetOrigin())
		}
	}
	if !slices.Equal(past, []string{"https://f.test"}) {
		t.Fatalf("past the label limit: %v", past)
	}
	p.policy("passkey_enabled = FALSE")
	if status, _ := get(); status != http.StatusNotFound {
		t.Fatalf("status %d with passkeys off", status)
	}
}
