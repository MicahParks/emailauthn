//go:build integration

package app_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"google.golang.org/protobuf/types/known/structpb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/v1/emailauthnv1connect"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/credential/webauthn/webauthntest"
	"github.com/MicahParks/emailauthn/internal/postgres"
)

type creds struct {
	password, change, totp bool
	passkeys, codes        int32
	social                 string
	mfa                    bool
}

func credsOf(t *testing.T, u *emailauthnv1.User) creds {
	t.Helper()
	if !u.HasCredentials() {
		t.Fatalf("%s has no credentials", u.GetName())
	}
	c := u.GetCredentials()
	return creds{
		password: c.GetPasswordSet(),
		change:   c.GetPasswordChangeRequired(),
		totp:     c.GetTotpEnrolled(),
		passkeys: c.GetPasskeyCount(),
		codes:    c.GetRecoveryCodesRemaining(),
		social:   strings.Join(c.GetSocialProviders(), ","),
		mfa:      c.GetMfaEnrolled(),
	}
}

type credentialsWorld struct {
	*socialWorld
	passwords emailauthnv1connect.PasswordServiceClient
	totps     emailauthnv1connect.TotpServiceClient
	passkeys  emailauthnv1connect.PasskeyServiceClient
}

func newCredentialsWorld(t *testing.T) *credentialsWorld {
	t.Helper()
	s := newSocialWorld(t)
	if _, err := s.w.owner.projects.UpdateProject(s.h.ctx, adminv1.UpdateProjectRequest_builder{
		Project:    adminv1.Project_builder{Name: proto.String(s.project), AllowedOrigins: []string{passkeyOrigin}}.Build(),
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"allowed_origins"}},
	}.Build()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.h.db.UpdateAbuseRules(s.h.ctx, sqlc.UpdateAbuseRulesParams{ChallengesPerEmailPerHour: new(int32(1000)), ChallengesPerIpPerHour: new(int32(1000)), ProjectID: mustID(t, s.project)}); err != nil {
		t.Fatal(err)
	}
	secret := &http.Client{Transport: s.secretTransport()}
	w := &credentialsWorld{
		socialWorld: s,
		passwords:   emailauthnv1connect.NewPasswordServiceClient(rpcClient(secret, s.h.api)),
		totps:       emailauthnv1connect.NewTotpServiceClient(rpcClient(secret, s.h.api)),
		passkeys:    emailauthnv1connect.NewPasskeyServiceClient(rpcClient(secret, s.h.api)),
	}
	w.policy("mfa = 'optional', mfa_totp = TRUE, mfa_passkey = TRUE, passkey_enabled = TRUE, passkey_rp_id = 'example.com', password_enabled = TRUE")
	s.createProvider("acme")
	return w
}

func (w *credentialsWorld) policy(set string) {
	w.h.t.Helper()
	if err := postgres.Exec(w.h.ctx, w.h.db, "UPDATE sign_in_policy SET "+set+" WHERE project_id = $1", mustID(w.h.t, w.project)); err != nil {
		w.h.t.Fatal(err)
	}
}

func (w *credentialsWorld) get(caller sdk, name string) *emailauthnv1.User {
	w.h.t.Helper()
	got, err := caller.users.GetUser(w.h.ctx, emailauthnv1.GetUserRequest_builder{Name: proto.String(name)}.Build())
	if err != nil {
		w.h.t.Fatal(err)
	}
	return got.GetUser()
}

func (w *credentialsWorld) enrollTotp(user string) []string {
	w.h.t.Helper()
	begun, err := w.totps.BeginTotpEnrollment(w.h.ctx, emailauthnv1.BeginTotpEnrollmentRequest_builder{Parent: proto.String(user)}.Build())
	if err != nil {
		w.h.t.Fatal(err)
	}
	key := decodeTotpSecret(w.h.t, begun.GetEnrollment())
	confirmed, err := w.totps.ConfirmTotpEnrollment(w.h.ctx, emailauthnv1.ConfirmTotpEnrollmentRequest_builder{
		Parent: proto.String(user),
		Code:   proto.String(authenticatorCode(w.h, key, 0)),
	}.Build())
	if err != nil {
		w.h.t.Fatal(err)
	}
	w.h.clock.Advance(30 * time.Second)
	return confirmed.GetRecoveryCodes()
}

func (w *credentialsWorld) registerPasskey(user string, a *webauthntest.Authenticator) {
	w.h.t.Helper()
	begun, err := w.passkeys.BeginPasskeyRegistration(w.h.ctx, emailauthnv1.BeginPasskeyRegistrationRequest_builder{Parent: proto.String(user)}.Build())
	if err != nil {
		w.h.t.Fatal(err)
	}
	credential, err := a.Register(begun.GetCreationOptions(), passkeyOrigin)
	if err != nil {
		w.h.t.Fatal(err)
	}
	if _, err := w.passkeys.FinishPasskeyRegistration(w.h.ctx, emailauthnv1.FinishPasskeyRegistrationRequest_builder{
		Registration: proto.String(begun.GetRegistration()),
		Credential:   proto.String(credential),
	}.Build()); err != nil {
		w.h.t.Fatal(err)
	}
}

func (w *credentialsWorld) setPassword(user string) *emailauthnv1.User {
	w.h.t.Helper()
	set, err := w.passwords.SetUserPassword(w.h.ctx, emailauthnv1.SetUserPasswordRequest_builder{User: proto.String(user), Password: proto.String(goodPassword)}.Build())
	if err != nil {
		w.h.t.Fatal(err)
	}
	return set.GetUser()
}

func TestUserCredentials(t *testing.T) {
	w := newCredentialsWorld(t)
	ctx := w.h.ctx

	plain := w.createUser("plain@example.com", false)
	if got := credsOf(t, plain); got != (creds{}) {
		t.Fatalf("CreateUser: %+v", got)
	}

	withPassword := w.createUser("password@example.com", false)
	if got := credsOf(t, w.setPassword(withPassword.GetName())); got != (creds{password: true}) {
		t.Fatalf("SetUserPassword: %+v", got)
	}
	required, err := w.passwords.RequireUserPasswordChange(ctx, emailauthnv1.RequireUserPasswordChangeRequest_builder{User: proto.String(withPassword.GetName())}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if got := credsOf(t, required.GetUser()); got != (creds{password: true, change: true}) {
		t.Fatalf("RequireUserPasswordChange: %+v", got)
	}

	breached := w.createUser("breached@example.com", false)
	w.setPassword(breached.GetName())
	if err := postgres.Exec(ctx, w.h.db, `UPDATE password_credential SET breached_at = NOW() WHERE user_id = $1`, mustID(t, breached.GetName())); err != nil {
		t.Fatal(err)
	}

	withTotp := w.createUser("totp@example.com", false)
	codes := w.enrollTotp(withTotp.GetName())
	if len(codes) != 10 {
		t.Fatalf("%d recovery codes", len(codes))
	}
	atSecond := w.atSecondFactor(withTotp.GetEmail())
	recovered, err := w.advance(w.secret, atSecond, recoveryInput(codes[0]))
	if err != nil {
		t.Fatal(err)
	}
	totpCreds := creds{totp: true, codes: 9, mfa: true}
	if got := credsOf(t, recovered.GetResult().GetUser()); got != totpCreds {
		t.Fatalf("SignInResult after a recovery code: %+v", got)
	}

	withPasskeys := w.createUser("passkey@example.com", false)
	w.registerPasskey(withPasskeys.GetName(), webauthntest.New(passkeyAAGUID))
	w.registerPasskey(withPasskeys.GetName(), webauthntest.New(passkeyAAGUID))
	passkeyCreds := creds{passkeys: 2, codes: 10, mfa: true}

	linked := w.createUser("social@example.com", false)
	_, signedIn, err := w.signIn(issuerAccount{subject: "social-1", email: "social@example.com", verified: true})
	if err != nil {
		t.Fatal(err)
	}
	if signedIn.GetResult().GetUser().GetName() != linked.GetName() {
		t.Fatalf("the social sign-in signed in %s", signedIn.GetResult().GetUser().GetName())
	}
	if got := credsOf(t, signedIn.GetResult().GetUser()); got != (creds{social: "acme"}) {
		t.Fatalf("SignInResult after a social sign-in: %+v", got)
	}

	want := map[string]creds{
		plain.GetName():        {},
		withPassword.GetName(): {password: true, change: true},
		breached.GetName():     {password: true, change: true},
		withTotp.GetName():     totpCreds,
		withPasskeys.GetName(): passkeyCreds,
		linked.GetName():       {social: "acme"},
	}
	emails := map[string]string{}
	for _, u := range []*emailauthnv1.User{plain, withPassword, breached, withTotp, withPasskeys, linked} {
		emails[u.GetName()] = u.GetEmail()
	}

	t.Run("GetUser and LookupUser", func(t *testing.T) {
		for name, c := range want {
			if got := credsOf(t, w.get(w.secret, name)); got != c {
				t.Errorf("GetUser %s: %+v, want %+v", emails[name], got, c)
			}
			looked, err := w.secret.users.LookupUser(ctx, emailauthnv1.LookupUserRequest_builder{Email: proto.String(emails[name])}.Build())
			if err != nil {
				t.Fatal(err)
			}
			if got := credsOf(t, looked.GetUser()); got != c || len(looked.GetUser().GetEmails()) != 1 {
				t.Errorf("LookupUser %s: %+v with %d addresses, want %+v", emails[name], got, len(looked.GetUser().GetEmails()), c)
			}
		}
	})

	t.Run("ListUsers pages", func(t *testing.T) {
		seen := map[string]creds{}
		token := ""
		for pages := 0; ; pages++ {
			listed, err := w.secret.users.ListUsers(ctx, emailauthnv1.ListUsersRequest_builder{PageSize: proto.Int32(4), PageToken: proto.String(token)}.Build())
			if err != nil {
				t.Fatal(err)
			}
			for _, u := range listed.GetUsers() {
				seen[u.GetName()] = credsOf(t, u)
			}
			if token = listed.GetNextPageToken(); token == "" {
				if pages != 1 {
					t.Fatalf("%d pages of 4 for %d users", pages+1, len(want))
				}
				break
			}
		}
		if len(seen) != len(want) {
			t.Fatalf("listed %d users, want %d", len(seen), len(want))
		}
		for name, c := range want {
			if seen[name] != c {
				t.Errorf("ListUsers %s: %+v, want %+v", emails[name], seen[name], c)
			}
		}
	})

	t.Run("management API", func(t *testing.T) {
		listed, err := w.w.console.users.ListProjectUsers(ctx, adminv1.ListProjectUsersRequest_builder{Parent: proto.String(w.project), PageSize: proto.Int32(50)}.Build())
		if err != nil {
			t.Fatal(err)
		}
		if len(listed.GetUsers()) != len(want) {
			t.Fatalf("listed %d project users", len(listed.GetUsers()))
		}
		for _, u := range listed.GetUsers() {
			if got := credsOf(t, u); got != want[u.GetName()] {
				t.Errorf("ListProjectUsers %s: %+v, want %+v", emails[u.GetName()], got, want[u.GetName()])
			}
		}
		got, err := w.w.console.users.GetProjectUser(ctx, adminv1.GetProjectUserRequest_builder{Name: proto.String(withPasskeys.GetName())}.Build())
		if err != nil {
			t.Fatal(err)
		}
		if c := credsOf(t, got.GetUser()); c != passkeyCreds {
			t.Errorf("GetProjectUser: %+v", c)
		}
	})

	t.Run("UpdateUser, AuthenticateSession, and the user's own token", func(t *testing.T) {
		metadata, err := structpb.NewStruct(map[string]any{"plan": "pro"})
		if err != nil {
			t.Fatal(err)
		}
		updated, err := w.secret.users.UpdateUser(ctx, emailauthnv1.UpdateUserRequest_builder{
			User:       emailauthnv1.User_builder{Name: proto.String(withTotp.GetName()), DisplayName: proto.String("Ada"), Metadata: metadata}.Build(),
			UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"display_name", "metadata"}},
		}.Build())
		if err != nil {
			t.Fatal(err)
		}
		if got := credsOf(t, updated.GetUser()); got != totpCreds {
			t.Errorf("UpdateUser: %+v", got)
		}
		token := recovered.GetResult().GetAccessToken()
		authenticated, err := w.secret.sessions.AuthenticateSession(ctx, emailauthnv1.AuthenticateSessionRequest_builder{AccessToken: proto.String(token)}.Build())
		if err != nil {
			t.Fatal(err)
		}
		if got := credsOf(t, authenticated.GetUser()); got != totpCreds {
			t.Errorf("AuthenticateSession: %+v", got)
		}
		self := w.h.sdk(token, "")
		own := w.get(self, withTotp.GetName())
		if got := credsOf(t, own); got != totpCreds || own.HasMetadata() {
			t.Errorf("GetUser as the user: %+v, metadata %v", got, own.GetMetadata())
		}

		withBoth := w.setPassword(withTotp.GetName())
		if got := credsOf(t, withBoth); got != (creds{password: true, totp: true, codes: 9, mfa: true}) || !withBoth.HasMetadata() || len(withBoth.GetEmails()) != 1 {
			t.Errorf("SetUserPassword on a TOTP user: %+v, metadata %v, %d addresses", got, withBoth.GetMetadata(), len(withBoth.GetEmails()))
		}
		ownPasswords := emailauthnv1connect.NewPasswordServiceClient(rpcClient(&http.Client{Transport: keyTransport{key: token}}, w.h.api))
		removed, err := ownPasswords.DeleteUserPassword(ctx, emailauthnv1.DeleteUserPasswordRequest_builder{User: proto.String(withTotp.GetName())}.Build())
		if err != nil {
			t.Fatal(err)
		}
		if got := credsOf(t, removed.GetUser()); got != totpCreds || removed.GetUser().HasMetadata() {
			t.Errorf("DeleteUserPassword as the user: %+v, metadata %v", got, removed.GetUser().GetMetadata())
		}
	})

	t.Run("publishable callers get no user", func(t *testing.T) {
		_, err := w.publishable.users.GetUser(ctx, emailauthnv1.GetUserRequest_builder{Name: proto.String(withTotp.GetName())}.Build())
		wantReason(t, err, connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_SECRET_KEY_REQUIRED)
		_, err = w.publishable.users.LookupUser(ctx, emailauthnv1.LookupUserRequest_builder{Email: proto.String(withTotp.GetEmail())}.Build())
		wantReason(t, err, connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_SECRET_KEY_REQUIRED)
		_, err = w.publishable.users.ListUsers(ctx, &emailauthnv1.ListUsersRequest{})
		wantReason(t, err, connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_SECRET_KEY_REQUIRED)
		_, err = w.publishable.sessions.AuthenticateSession(ctx, emailauthnv1.AuthenticateSessionRequest_builder{AccessToken: proto.String(recovered.GetResult().GetAccessToken())}.Build())
		wantReason(t, err, connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_SECRET_KEY_REQUIRED)
		created := w.start(w.publishable, emailauthnv1.CreateFlowRequest_builder{
			Intent: emailauthnv1.FlowIntent_FLOW_INTENT_SIGN_IN.Enum(),
			Email:  proto.String(withTotp.GetEmail()),
		})
		advanced, err := w.advance(w.publishable, created, emailauthnv1.FlowInput_builder{SendEmail: &emailauthnv1.SendEmailInput{}}.Build())
		if err != nil {
			t.Fatal(err)
		}
		if advanced.HasResult() {
			t.Fatal("a publishable flow returned a user before its first factor")
		}
		proved, err := w.advance(w.publishable, created, code(w.lastProjectCode(withTotp.GetEmail())))
		if err != nil {
			t.Fatal(err)
		}
		if proved.HasResult() || proved.GetFlow().GetStep() != emailauthnv1.FlowStep_FLOW_STEP_SECOND_FACTOR {
			t.Fatalf("a publishable flow returned a user before its second factor: %v", proved.GetFlow())
		}
	})

	tests := map[string]struct {
		mfa                           string
		mfaTotp, mfaPasskey, passkeys bool
		totp, passkey                 bool
	}{
		"MFA off":                     {mfa: "off", mfaTotp: true, mfaPasskey: true, passkeys: true},
		"passkeys do not count":       {mfa: "optional", mfaTotp: true, passkeys: true, totp: true},
		"TOTP does not count":         {mfa: "required", mfaPasskey: true, passkeys: true, passkey: true},
		"passkeys off":                {mfa: "optional", mfaTotp: true, mfaPasskey: true, totp: true},
		"both count":                  {mfa: "optional", mfaTotp: true, mfaPasskey: true, passkeys: true, totp: true, passkey: true},
		"required with both counting": {mfa: "required", mfaTotp: true, mfaPasskey: true, passkeys: true, totp: true, passkey: true},
	}
	for name, tc := range tests {
		t.Run("mfa_enrolled: "+name, func(t *testing.T) {
			if err := postgres.Exec(ctx, w.h.db, `UPDATE sign_in_policy SET mfa = $2, mfa_totp = $3, mfa_passkey = $4, passkey_enabled = $5 WHERE project_id = $1`,
				mustID(t, w.project), tc.mfa, tc.mfaTotp, tc.mfaPasskey, tc.passkeys); err != nil {
				t.Fatal(err)
			}
			totpUser := credsOf(t, w.get(w.secret, withTotp.GetName()))
			passkeyUser := credsOf(t, w.get(w.secret, withPasskeys.GetName()))
			if totpUser.mfa != tc.totp || !totpUser.totp {
				t.Errorf("TOTP user %+v, want mfa_enrolled %v", totpUser, tc.totp)
			}
			if passkeyUser.mfa != tc.passkey || passkeyUser.passkeys != 2 {
				t.Errorf("passkey user %+v, want mfa_enrolled %v", passkeyUser, tc.passkey)
			}
			if got := credsOf(t, w.get(w.secret, plain.GetName())); got.mfa {
				t.Errorf("a user without a second factor: %+v", got)
			}
		})
	}
}

func (w *credentialsWorld) atSecondFactor(email string) *emailauthnv1.CreateFlowResponse {
	w.h.t.Helper()
	created := w.start(w.secret, emailauthnv1.CreateFlowRequest_builder{
		Intent:    emailauthnv1.FlowIntent_FLOW_INTENT_SIGN_IN.Enum(),
		Email:     proto.String(email),
		SendEmail: returned(),
	})
	advanced, err := w.advance(w.secret, created, code(created.GetCode()))
	if err != nil {
		w.h.t.Fatal(err)
	}
	if advanced.HasResult() || advanced.GetFlow().GetStep() != emailauthnv1.FlowStep_FLOW_STEP_SECOND_FACTOR {
		w.h.t.Fatalf("after the email code: %v", advanced.GetFlow())
	}
	return created
}
