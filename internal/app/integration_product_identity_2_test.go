//go:build integration

package app_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/v1/emailauthnv1connect"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/captcha"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/postgres"
)

func addresses(u *emailauthnv1.User) []string {
	out := make([]string, len(u.GetEmails()))
	for i, e := range u.GetEmails() {
		out[i] = e.GetAddress()
	}
	return out
}

func userNames(users []*emailauthnv1.User) []string {
	out := make([]string, len(users))
	for i, u := range users {
		out[i] = u.GetName()
	}
	slices.Sort(out)
	return out
}

func detailOf(t *testing.T, e sqlc.SecurityEvent) map[string]any {
	t.Helper()
	var detail map[string]any
	if err := json.Unmarshal(e.Detail, &detail); err != nil {
		t.Fatal(err)
	}
	return detail
}

func TestProductImportUsers(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	w.allowSeveralEmails()
	project := mustID(t, w.project)
	secret := w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET)
	backend := h.sdk(secret, "")
	staff, err := h.groups(secret).CreateGroup(h.ctx, emailauthnv1.CreateGroupRequest_builder{Group: emailauthnv1.Group_builder{DisplayName: proto.String("Staff")}.Build()}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := backend.users.CreateUser(h.ctx, emailauthnv1.CreateUserRequest_builder{User: &emailauthnv1.User{}, Email: proto.String("taken@example.com")}.Build()); err != nil {
		t.Fatal(err)
	}
	hashed := bcryptImport(importedEmail("ada@example.com", true))
	hashed.SetGroups([]string{staff.GetGroup().GetName()})
	hashed.SetExternalId("legacy-ada")
	imported, err := backend.users.ImportUsers(h.ctx, emailauthnv1.ImportUsersRequest_builder{Users: []*emailauthnv1.ImportedUser{
		hashed,
		emailauthnv1.ImportedUser_builder{Emails: []*emailauthnv1.ImportedEmail{importedEmail("bob@example.com", true), importedEmail("bob@work.example.com", false)}}.Build(),
		bcryptImport(importedEmail("taken@example.com", true)),
		emailauthnv1.ImportedUser_builder{Emails: []*emailauthnv1.ImportedEmail{importedEmail("one@example.com", true), importedEmail("two@example.com", true)}}.Build(),
	}}.Build())
	if err != nil {
		t.Fatal(err)
	}
	results := imported.GetResults()
	if len(results) != 4 {
		t.Fatalf("%d results, want 4", len(results))
	}
	ada := results[0].GetUser()
	if !slices.Equal(addresses(ada), []string{"ada@example.com"}) || !slices.Equal(ada.GetGroups(), []string{staff.GetGroup().GetName()}) ||
		!ada.GetCredentials().GetPasswordSet() || ada.GetExternalId() != "legacy-ada" {
		t.Fatalf("the hashed import = %v, want its address, group, password, and external ID", results[0])
	}
	bob := results[1].GetUser()
	if !slices.Equal(addresses(bob), []string{"bob@example.com", "bob@work.example.com"}) || bob.GetEmails()[1].GetPrimary() || !bob.HasCredentials() || bob.GetCredentials().GetPasswordSet() {
		t.Fatalf("the two-address import = %v, want both addresses, the second not primary, and credentials without a password", results[1])
	}
	if !results[2].GetSkipped() || results[2].HasUser() {
		t.Fatalf("the held address's import = %v, want skipped", results[2])
	}
	if results[3].GetReason() != emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT || results[3].HasUser() {
		t.Fatalf("two primaries = %v, want INVALID_ARGUMENT", results[3])
	}

	adaID, bobID := mustID(t, ada.GetName()), mustID(t, bob.GetName())
	var created, emailAdded, passwordSet int
	for _, e := range h.projectEvents(project) {
		switch {
		case e.Type == "user.created" && e.TargetID != nil && (*e.TargetID == adaID || *e.TargetID == bobID):
			created++
			if detailOf(t, e)["source"] != "import" || e.ActorKind != "api_key" {
				t.Fatalf("user.created %+v detail %s, want source import by the API key", e, e.Detail)
			}
		case e.Type == "user.email_added" && e.UserID != nil && *e.UserID == bobID:
			emailAdded++
			if e.TargetLabel != "bob@work.example.com" || detailOf(t, e)["source"] != "import" {
				t.Fatalf("user.email_added %+v detail %s", e, e.Detail)
			}
		case e.Type == "password.set" && e.UserID != nil && *e.UserID == adaID:
			passwordSet++
			if detailOf(t, e)["cause"] != "import" {
				t.Fatalf("password.set detail %s, want cause import", e.Detail)
			}
		}
	}
	if created != 2 || emailAdded != 1 || passwordSet != 1 {
		t.Fatalf("%d user.created, %d user.email_added, %d password.set; want 2, 1, 1", created, emailAdded, passwordSet)
	}

	tooMany := make([]*emailauthnv1.ImportedUser, 501)
	for i := range tooMany {
		tooMany[i] = bcryptImport(importedEmail(fmt.Sprintf("bulk-%d@example.com", i), true))
	}
	refusals := map[string]struct {
		key    string
		users  []*emailauthnv1.ImportedUser
		code   connect.Code
		reason emailauthnv1.ErrorReason
	}{
		"no users":          {key: secret, code: connect.CodeInvalidArgument, reason: emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT},
		"501 users":         {key: secret, users: tooMany, code: connect.CodeInvalidArgument, reason: emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT},
		"a publishable key": {key: w.key(adminv1.ApiKeyKind_API_KEY_KIND_PUBLISHABLE), users: tooMany[:1], code: connect.CodePermissionDenied, reason: emailauthnv1.ErrorReason_ERROR_REASON_SECRET_KEY_REQUIRED},
	}
	for name, tc := range refusals {
		t.Run(name, func(t *testing.T) {
			_, err := h.sdk(tc.key, "").users.ImportUsers(h.ctx, emailauthnv1.ImportUsersRequest_builder{Users: tc.users}.Build())
			wantReason(t, err, tc.code, tc.reason)
		})
	}
	listed, err := backend.users.ListUsers(h.ctx, emailauthnv1.ListUsersRequest_builder{EmailContains: proto.String("bulk-")}.Build())
	if err != nil || len(listed.GetUsers()) != 0 {
		t.Fatalf("a refused batch created %d users (%v)", len(listed.GetUsers()), err)
	}
}

func TestReturnedUsersCarryAddressesAndGroups(t *testing.T) {
	f := newFlowWorld(t)
	f.w.allowSeveralEmails()
	staff, err := f.h.groups(f.w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET)).CreateGroup(f.h.ctx, emailauthnv1.CreateGroupRequest_builder{
		Group: emailauthnv1.Group_builder{DisplayName: proto.String("Staff")}.Build(),
	}.Build())
	if err != nil {
		t.Fatal(err)
	}
	created, err := f.secret.users.CreateUser(f.h.ctx, emailauthnv1.CreateUserRequest_builder{
		User: &emailauthnv1.User{}, Email: proto.String("ada@example.com"), EmailVerified: proto.Bool(true), Groups: []string{staff.GetGroup().GetName()},
	}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.secret.userEmails.CreateUserEmail(f.h.ctx, emailauthnv1.CreateUserEmailRequest_builder{
		Parent: proto.String(created.GetUser().GetName()), Address: proto.String("ada@work.example.com"),
	}.Build()); err != nil {
		t.Fatal(err)
	}
	bob := f.createUser("bob@example.com", false)
	full := func(t *testing.T, where string, u *emailauthnv1.User) {
		t.Helper()
		if u.GetName() != created.GetUser().GetName() || !slices.Equal(addresses(u), []string{"ada@example.com", "ada@work.example.com"}) ||
			!slices.Equal(u.GetGroups(), []string{staff.GetGroup().GetName()}) || !u.HasCredentials() {
			t.Fatalf("%s's user = %v, want both addresses, the group, and credentials", where, u)
		}
	}

	listed, err := f.secret.users.ListUsers(f.h.ctx, &emailauthnv1.ListUsersRequest{})
	if err != nil || len(listed.GetUsers()) != 2 {
		t.Fatalf("ListUsers = %v (%v), want two users", listed.GetUsers(), err)
	}
	for _, u := range listed.GetUsers() {
		if u.GetName() == bob.GetName() {
			if !slices.Equal(addresses(u), []string{"bob@example.com"}) || len(u.GetGroups()) != 0 || !u.HasCredentials() {
				t.Fatalf("ListUsers gave bob %v, want only his own address and no group", u)
			}
			continue
		}
		full(t, "ListUsers", u)
	}

	result := f.h.flowSignIn(f.secret, "ada@example.com")
	full(t, "AdvanceFlow", result.GetUser())
	authenticated, err := f.secret.sessions.AuthenticateSession(f.h.ctx, emailauthnv1.AuthenticateSessionRequest_builder{AccessToken: proto.String(result.GetAccessToken())}.Build())
	if err != nil {
		t.Fatal(err)
	}
	full(t, "AuthenticateSession", authenticated.GetUser())
}

func TestCreateUserDuplicateReasons(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	w.allowSeveralEmails()
	backend := h.sdk(w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET), "")
	create := func(email, externalID string) (*emailauthnv1.CreateUserResponse, error) {
		return backend.users.CreateUser(h.ctx, emailauthnv1.CreateUserRequest_builder{
			User: emailauthnv1.User_builder{ExternalId: proto.String(externalID)}.Build(), Email: proto.String(email), EmailVerified: proto.Bool(true),
		}.Build())
	}
	first, err := create("ada@example.com", "ext-ada")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := backend.userEmails.CreateUserEmail(h.ctx, emailauthnv1.CreateUserEmailRequest_builder{
		Parent: proto.String(first.GetUser().GetName()), Address: proto.String("ada@work.example.com"),
	}.Build()); err != nil {
		t.Fatal(err)
	}
	tests := map[string]struct {
		email      string
		externalID string
		reason     emailauthnv1.ErrorReason
	}{
		"external_id":       {email: "bob@example.com", externalID: "ext-ada", reason: emailauthnv1.ErrorReason_ERROR_REASON_ALREADY_EXISTS},
		"primary address":   {email: "ada@example.com", externalID: "ext-other", reason: emailauthnv1.ErrorReason_ERROR_REASON_EMAIL_ALREADY_IN_USE},
		"secondary address": {email: "ada@work.example.com", externalID: "ext-work", reason: emailauthnv1.ErrorReason_ERROR_REASON_EMAIL_ALREADY_IN_USE},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := create(tc.email, tc.externalID)
			wantReason(t, err, connect.CodeAlreadyExists, tc.reason)
		})
	}
	bob, err := create("bob@example.com", "ext-bob")
	if err != nil {
		t.Fatalf("the refused creates left bob@example.com taken: %v", err)
	}
	_, err = backend.users.UpdateUser(h.ctx, emailauthnv1.UpdateUserRequest_builder{
		User:       emailauthnv1.User_builder{Name: proto.String(bob.GetUser().GetName()), ExternalId: proto.String("ext-ada")}.Build(),
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"external_id"}},
	}.Build())
	wantReason(t, err, connect.CodeAlreadyExists, emailauthnv1.ErrorReason_ERROR_REASON_ALREADY_EXISTS)
}

func TestListUsersMatchesAnyAddress(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	w.allowSeveralEmails()
	secret := w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET)
	backend := h.sdk(secret, "")
	staff, err := h.groups(secret).CreateGroup(h.ctx, emailauthnv1.CreateGroupRequest_builder{Group: emailauthnv1.Group_builder{DisplayName: proto.String("Staff")}.Build()}.Build())
	if err != nil {
		t.Fatal(err)
	}
	user := func(primary, secondary string, groups ...string) string {
		t.Helper()
		created, err := backend.users.CreateUser(h.ctx, emailauthnv1.CreateUserRequest_builder{
			User: &emailauthnv1.User{}, Email: proto.String(primary), EmailVerified: proto.Bool(true), Groups: groups,
		}.Build())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := backend.userEmails.CreateUserEmail(h.ctx, emailauthnv1.CreateUserEmailRequest_builder{
			Parent: proto.String(created.GetUser().GetName()), Address: proto.String(secondary),
		}.Build()); err != nil {
			t.Fatal(err)
		}
		return created.GetUser().GetName()
	}
	ada := user("ada@example.com", "ada@work.example.org")
	bob := user("bob@example.com", "bob@side.example.net", staff.GetGroup().GetName())
	tests := map[string]struct {
		contains string
		group    string
		want     []string
	}{
		"a secondary address":            {contains: "work.example.org", want: []string{ada}},
		"case-insensitively":             {contains: "ADA@WORK", want: []string{ada}},
		"both addresses match once":      {contains: "ada@", want: []string{ada}},
		"every user":                     {contains: "example", want: []string{ada, bob}},
		"a member's secondary address":   {contains: "side.example", group: staff.GetGroup().GetName(), want: []string{bob}},
		"a non-member's secondary match": {contains: "work.example", group: staff.GetGroup().GetName(), want: []string{}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			listed, err := backend.users.ListUsers(h.ctx, emailauthnv1.ListUsersRequest_builder{EmailContains: proto.String(tc.contains), Group: proto.String(tc.group)}.Build())
			if err != nil {
				t.Fatal(err)
			}
			want := slices.Clone(tc.want)
			slices.Sort(want)
			if got := userNames(listed.GetUsers()); !slices.Equal(got, want) {
				t.Fatalf("email_contains %q group %q = %v, want %v", tc.contains, tc.group, got, want)
			}
		})
	}
}

type browserAgent struct {
	agent  string
	bearer string
}

func (b browserAgent) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("User-Agent", b.agent)
	if b.bearer != "" {
		r.Header.Set("Authorization", "Bearer "+b.bearer)
	}
	return http.DefaultTransport.RoundTrip(r)
}

const chromeAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36"

func TestStaffChangeNotice(t *testing.T) {
	h := newHarness(t, bootstrapped)
	w := h.workspace()
	project := mustID(t, w.project)
	if err := postgres.Exec(h.ctx, h.db, `UPDATE sign_in_policy SET password_enabled = true WHERE project_id = $1`, project); err != nil {
		t.Fatal(err)
	}
	secret := w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET)
	backend := h.sdk(secret, "")
	passwords := emailauthnv1connect.NewPasswordServiceClient(rpcClient(&http.Client{Transport: keyTransport{key: secret}}, h.api))
	withPassword := func(t *testing.T, email string) *emailauthnv1.User {
		t.Helper()
		created, err := backend.users.CreateUser(h.ctx, emailauthnv1.CreateUserRequest_builder{User: &emailauthnv1.User{}, Email: proto.String(email), EmailVerified: proto.Bool(true)}.Build())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := passwords.SetUserPassword(h.ctx, emailauthnv1.SetUserPasswordRequest_builder{User: proto.String(created.GetUser().GetName()), Password: proto.String(goodPassword)}.Build()); err != nil {
			t.Fatal(err)
		}
		return created.GetUser()
	}
	notice := func(t *testing.T, email, subject string) string {
		t.Helper()
		var found []string
		for _, m := range h.emailLog(project, email) {
			if m.Purpose == identity.PurposeSecurityNotice && strings.Contains(m.Subject, subject) && m.TextBody != nil && m.Html != nil {
				found = append(found, *m.TextBody+"\n"+*m.Html)
			}
		}
		if len(found) != 1 {
			t.Fatalf("%d security notices %q to %s, want 1", len(found), subject, email)
		}
		return found[0]
	}
	staffCallers := map[string]func() *connect.Client{
		"the bootstrap token": func() *connect.Client {
			return rpcClient(&http.Client{Transport: browserAgent{agent: chromeAgent, bearer: bootstrapToken}}, h.api)
		},
		"a personal access token": func() *connect.Client {
			return rpcClient(&http.Client{Transport: browserAgent{agent: chromeAgent, bearer: w.owner.token("ops", false)}}, h.api)
		},
		"a dashboard session": func() *connect.Client {
			return rpcClient(&http.Client{Jar: w.owner.client.Jar, Transport: browserAgent{agent: chromeAgent}}, h.api)
		},
	}
	for name, caller := range staffCallers {
		t.Run(name, func(t *testing.T) {
			email := strings.ReplaceAll(name, " ", "-") + "@example.com"
			user := withPassword(t, email)
			if _, err := projectUsers(caller()).ResetProjectUserCredentials(h.ctx, adminv1.ResetProjectUserCredentialsRequest_builder{
				Name:   proto.String(user.GetName()),
				Resets: []adminv1.CredentialReset{adminv1.CredentialReset_CREDENTIAL_RESET_PASSWORD},
				Force:  proto.Bool(true),
			}.Build()); err != nil {
				t.Fatal(err)
			}
			body := notice(t, email, "password was removed")
			for _, want := range []string{"An administrator of Storefront made this change.", "If you didn't expect it"} {
				if !strings.Contains(body, want) {
					t.Fatalf("the staff notice lacks %q:\n%s", want, body)
				}
			}
			for _, unwanted := range []string{"If this wasn't you", "IP address", "Device", "127.0.0.1", "Chrome"} {
				if strings.Contains(body, unwanted) {
					t.Fatalf("the staff notice holds %q:\n%s", unwanted, body)
				}
			}
		})
	}

	t.Run("the user's own change", func(t *testing.T) {
		user := withPassword(t, "self@example.com")
		token := h.flowSignIn(backend, "self@example.com").GetAccessToken()
		asUser := emailauthnv1connect.NewPasswordServiceClient(rpcClient(&http.Client{Transport: browserAgent{agent: chromeAgent, bearer: token}}, h.api))
		if _, err := asUser.ChangePassword(h.ctx, emailauthnv1.ChangePasswordRequest_builder{User: proto.String(user.GetName()), NewPassword: proto.String(otherPassword)}.Build()); err != nil {
			t.Fatal(err)
		}
		body := notice(t, "self@example.com", "password was changed")
		for _, want := range []string{"If this wasn't you", "Device", "Chrome on Windows", "IP address", "127.0.0.1"} {
			if !strings.Contains(body, want) {
				t.Fatalf("the user's own notice lacks %q:\n%s", want, body)
			}
		}
		if strings.Contains(body, "An administrator") {
			t.Fatalf("the user's own change reads as an administrator's:\n%s", body)
		}
	})

	t.Run("the customer's backend", func(t *testing.T) {
		user := withPassword(t, "backend@example.com")
		if _, err := passwords.DeleteUserPassword(h.ctx, emailauthnv1.DeleteUserPasswordRequest_builder{User: proto.String(user.GetName()), Force: proto.Bool(true)}.Build()); err != nil {
			t.Fatal(err)
		}
		body := notice(t, "backend@example.com", "password was removed")
		if !strings.Contains(body, "If this wasn't you") || strings.Contains(body, "An administrator") || strings.Contains(body, "IP address") {
			t.Fatalf("a secret key's change reads wrong:\n%s", body)
		}
	})
}

func blockedEvents(t *testing.T, h *harness, flow string) []sqlc.SecurityEvent {
	t.Helper()
	var found []sqlc.SecurityEvent
	for _, e := range h.flowEvents(flow) {
		if e.Type == "sign_in.blocked" {
			found = append(found, e)
		}
	}
	return found
}

func TestSignInBlockedByFailedProofs(t *testing.T) {
	p := newPasswordWorld(t)
	user := p.withPassword("pat@example.com", goodPassword)
	if err := postgres.Exec(p.h.ctx, p.h.db, `UPDATE abuse_rules SET failed_sign_ins_per_ip_per_hour = 1 WHERE project_id = $1`, p.project); err != nil {
		t.Fatal(err)
	}
	_, err := p.advance(p.publishable, p.signIn(p.publishable, "pat@example.com"), pwInput(otherPassword))
	wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_PASSWORD_INCORRECT)

	tests := map[string]struct {
		input  *emailauthnv1.FlowInput
		factor string
	}{
		"password":      {input: pwInput(goodPassword), factor: "password"},
		"email code":    {input: code("000000"), factor: "email_code"},
		"totp code":     {input: totpInput("000000"), factor: "totp"},
		"recovery code": {input: recoveryInput("aaaaa-bbbbb"), factor: "recovery_code"},
		"passkey":       {input: passkeyAssertion("{}"), factor: "passkey"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			created := p.signIn(p.publishable, "pat@example.com")
			_, err := p.advance(p.publishable, created, tc.input)
			wantReason(t, err, connect.CodeResourceExhausted, emailauthnv1.ErrorReason_ERROR_REASON_RATE_LIMITED)
			if _, ok := retryInfo(err); !ok {
				t.Fatalf("%v carries no RetryInfo", err)
			}
			blocked := blockedEvents(t, p.h, created.GetFlow().GetName())
			if len(blocked) != 1 {
				t.Fatalf("%d sign_in.blocked events, want 1", len(blocked))
			}
			e := blocked[0]
			if e.Reason != "rate_limited" || e.Outcome != "failure" || detailOf(t, e)["factor"] != tc.factor || e.Email != "pat@example.com" ||
				e.UserID == nil || *e.UserID != mustID(t, user.GetName()) || eventIP(e) != "127.0.0.1" {
				t.Fatalf("sign_in.blocked = %+v detail %s, want rate_limited for %s from 127.0.0.1", e, e.Detail, tc.factor)
			}
		})
	}

	t.Run("a backend without a forwarded address", func(t *testing.T) {
		completed(t)(p.advance(p.secret, p.signIn(p.secret, "pat@example.com"), pwInput(goodPassword)))
	})
}

func TestSignInBlockedByCaptcha(t *testing.T) {
	p := newPasswordWorld(t)
	p.withPassword("cap@example.com", goodPassword)
	verifier := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Errorf("the CAPTCHA verification is not a form: %v", err)
		}
		fmt.Fprintf(rw, `{"success":%t}`, r.PostForm.Get("secret") == "turnstile-secret" && r.PostForm.Get("response") == "accepted-token")
	}))
	defer verifier.Close()
	p.h.app.Dashboard.Captcha.Endpoints = map[captcha.Provider]string{captcha.Turnstile: verifier.URL}
	if _, err := p.w.console.abuse.UpdateAbuseRules(p.h.ctx, adminv1.UpdateAbuseRulesRequest_builder{
		AbuseRules: adminv1.AbuseRules_builder{
			Name:            proto.String(p.w.project + "/abuseRules"),
			CaptchaProvider: emailauthnv1.CaptchaProvider_CAPTCHA_PROVIDER_TURNSTILE.Enum(),
			CaptchaSecret:   proto.String("turnstile-secret"),
			CaptchaSiteKey:  proto.String("0x4AAAAAAA-site"),
		}.Build(),
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"captcha_provider", "captcha_secret", "captcha_site_key"}},
	}.Build()); err != nil {
		t.Fatal(err)
	}
	advance := func(created *emailauthnv1.CreateFlowResponse, token string) (*emailauthnv1.AdvanceFlowResponse, error) {
		return p.publishable.flows.AdvanceFlow(p.h.ctx, emailauthnv1.AdvanceFlowRequest_builder{
			Name:         proto.String(created.GetFlow().GetName()),
			FlowToken:    proto.String(created.GetFlowToken()),
			Input:        pwInput(goodPassword),
			CaptchaToken: proto.String(token),
		}.Build())
	}
	tests := map[string]struct {
		token  string
		reason emailauthnv1.ErrorReason
		text   string
	}{
		"no token":        {reason: emailauthnv1.ErrorReason_ERROR_REASON_CAPTCHA_REQUIRED, text: "captcha_required"},
		"a refused token": {token: "refused-token", reason: emailauthnv1.ErrorReason_ERROR_REASON_CAPTCHA_FAILED, text: "captcha_failed"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			created := p.signIn(p.publishable, "cap@example.com")
			_, err := advance(created, tc.token)
			wantReason(t, err, connect.CodeFailedPrecondition, tc.reason)
			blocked := blockedEvents(t, p.h, created.GetFlow().GetName())
			if len(blocked) != 1 || blocked[0].Reason != tc.text || detailOf(t, blocked[0])["factor"] != "password" {
				t.Fatalf("sign_in.blocked events %+v, want one %s for password", blocked, tc.text)
			}
		})
	}
	t.Run("an accepted token", func(t *testing.T) {
		completed(t)(advance(p.signIn(p.publishable, "cap@example.com"), "accepted-token"))
	})
}

func TestRemovingThePasswordNeedsAnotherWayIn(t *testing.T) {
	p := newPasswordWorld(t)
	tests := map[string]struct {
		policy string
		force  bool
		reason emailauthnv1.ErrorReason
	}{
		"email sign-in on":    {policy: "email_enabled = true, password_enabled = true"},
		"the last way in":     {policy: "email_enabled = false, password_enabled = true", reason: emailauthnv1.ErrorReason_ERROR_REASON_LAST_SIGN_IN_METHOD},
		"forced":              {policy: "email_enabled = false, password_enabled = true", force: true},
		"passwords not a way": {policy: "email_enabled = false, password_enabled = false"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			p.policy("email_enabled = true, password_enabled = true")
			user := p.withPassword(strings.ReplaceAll(name, " ", "-")+"@example.com", goodPassword)
			p.policy(tc.policy)
			defer p.policy("email_enabled = true, password_enabled = true")
			deleted, err := p.passwords.DeleteUserPassword(p.h.ctx, emailauthnv1.DeleteUserPasswordRequest_builder{User: proto.String(user.GetName()), Force: proto.Bool(tc.force)}.Build())
			if tc.reason != emailauthnv1.ErrorReason_ERROR_REASON_UNSPECIFIED {
				wantReason(t, err, connect.CodeFailedPrecondition, tc.reason)
				if p.credential(user) == nil {
					t.Fatal("a refused removal removed the password")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if deleted.GetUser().GetCredentials().GetPasswordSet() || p.credential(user) != nil {
				t.Fatal("the password survived")
			}
		})
	}
}
