//go:build integration

package app_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/v1/emailauthnv1connect"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/config"
	"github.com/MicahParks/emailauthn/internal/postgres"
)

func (b *browser) policies() adminv1connect.SignInPolicyServiceClient {
	return adminv1connect.NewSignInPolicyServiceClient(rpcClient(b.client, b.h.api))
}

func (b *browser) projectGroups() adminv1connect.ProjectGroupServiceClient {
	return adminv1connect.NewProjectGroupServiceClient(rpcClient(b.client, b.h.api))
}

func (h *harness) groups(key string) emailauthnv1connect.GroupServiceClient {
	return emailauthnv1connect.NewGroupServiceClient(rpcClient(&http.Client{Transport: keyTransport{key: key}}, h.api))
}

func updatePolicy(b *browser, project string, p *adminv1.SignInPolicy, paths ...string) (*adminv1.SignInPolicy, error) {
	p.SetName(project + "/signInPolicy")
	resp, err := b.policies().UpdateSignInPolicy(b.h.ctx, adminv1.UpdateSignInPolicyRequest_builder{
		SignInPolicy: p,
		UpdateMask:   &fieldmaskpb.FieldMask{Paths: paths},
	}.Build())
	return resp.GetSignInPolicy(), err
}

func metadataOf(t *testing.T, err error) map[string]string {
	t.Helper()
	var connectErr *connect.Error
	if !errors.As(err, &connectErr) {
		t.Fatalf("%v is not a Connect error", err)
	}
	for _, detail := range connectErr.Details() {
		if value, valueErr := connectproto.UnmarshalErrorDetail(detail); valueErr == nil {
			if info, ok := value.(*errdetails.ErrorInfo); ok {
				return info.GetMetadata()
			}
		}
	}
	return nil
}

func TestSignInPolicy(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	owner := w.owner
	name := w.project + "/signInPolicy"

	got, err := owner.policies().GetSignInPolicy(h.ctx, adminv1.GetSignInPolicyRequest_builder{Name: proto.String(name)}.Build())
	if err != nil {
		t.Fatal(err)
	}
	instance, err := url.Parse(h.server.URL)
	if err != nil {
		t.Fatal(err)
	}
	p := got.GetSignInPolicy()
	switch {
	case p.GetName() != name:
		t.Fatalf("name = %q", p.GetName())
	case !p.GetEmailEnabled() || p.GetEmailPreset() != emailauthnv1.EmailPreset_EMAIL_PRESET_CODE_AND_LINK:
		t.Fatalf("a new project's email factor = %v %v", p.GetEmailEnabled(), p.GetEmailPreset())
	case p.GetPasswordEnabled() || p.GetPasskeyEnabled() || p.GetMfa() != emailauthnv1.MfaMode_MFA_MODE_OFF || !p.GetSignUpsEnabled():
		t.Fatalf("a new project's policy = %v", p)
	case p.GetPasskeyRpId() != instance.Hostname():
		t.Fatalf("a new project's RP ID = %q, want the instance's IP %q", p.GetPasskeyRpId(), instance.Hostname())
	case len(p.GetPasskeyOrigins()) != 1 || p.GetPasskeyOrigins()[0].GetOrigin() != h.server.URL || !p.GetPasskeyOrigins()[0].GetSameSite():
		t.Fatalf("passkey origins = %v", p.GetPasskeyOrigins())
	}

	t.Run("role gates", func(t *testing.T) {
		tests := map[string]struct {
			role adminv1.MemberRole
		}{
			"non-member": {role: noRole},
			"viewer":     {role: viewerRole},
			"developer":  {role: developerRole},
			"admin":      {role: adminRole},
			"owner":      {role: ownerRole},
		}
		for label, tc := range tests {
			t.Run(label, func(t *testing.T) {
				b := h.signedIn(strings.ReplaceAll(label, "-", "") + "@example.com")
				if tc.role != noRole {
					h.join(b, w.project, tc.role)
				}
				_, err := b.policies().GetSignInPolicy(h.ctx, adminv1.GetSignInPolicyRequest_builder{Name: proto.String(name)}.Build())
				wantRoleOutcome(t, err, tc.role, viewerRole)
				_, err = b.policies().GetPasskeyRelatedOrigins(h.ctx, adminv1.GetPasskeyRelatedOriginsRequest_builder{Name: proto.String(name)}.Build())
				wantRoleOutcome(t, err, tc.role, viewerRole)
				_, err = updatePolicy(b, w.project, adminv1.SignInPolicy_builder{SecurityNotices: proto.Bool(true)}.Build(), "security_notices")
				wantRoleOutcome(t, err, tc.role, adminRole)
			})
		}
	})

	t.Run("the system project is out of reach", func(t *testing.T) {
		system, err := h.db.GetSystemProject(h.ctx)
		if err != nil {
			t.Fatal(err)
		}
		systemName := "projects/" + system.ID.String() + "/signInPolicy"
		_, err = owner.policies().GetSignInPolicy(h.ctx, adminv1.GetSignInPolicyRequest_builder{Name: proto.String(systemName)}.Build())
		wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
		_, err = updatePolicy(owner, "projects/"+system.ID.String(), adminv1.SignInPolicy_builder{SignUpsEnabled: proto.Bool(true)}.Build(), "sign_ups_enabled")
		wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	})

	t.Run("refused updates", func(t *testing.T) {
		tests := map[string]struct {
			policy *adminv1.SignInPolicy
			paths  []string
			code   connect.Code
			reason emailauthnv1.ErrorReason
		}{
			"no mask": {
				policy: adminv1.SignInPolicy_builder{SignUpsEnabled: proto.Bool(false)}.Build(),
				code:   connect.CodeInvalidArgument,
				reason: emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT,
			},
			"a short minimum length": {
				policy: adminv1.SignInPolicy_builder{PasswordMinLength: proto.Int32(6)}.Build(),
				paths:  []string{"password_min_length"},
				code:   connect.CodeInvalidArgument,
				reason: emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT,
			},
			"a window of two days": {
				policy: adminv1.SignInPolicy_builder{ReauthenticationWindow: durationpb.New(48 * time.Hour)}.Build(),
				paths:  []string{"reauthentication_window"},
				code:   connect.CodeInvalidArgument,
				reason: emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT,
			},
			"MFA required with nothing to enroll": {
				policy: adminv1.SignInPolicy_builder{Mfa: emailauthnv1.MfaMode_MFA_MODE_REQUIRED.Enum(), MfaTotp: proto.Bool(false)}.Build(),
				paths:  []string{"mfa", "mfa_totp"},
				code:   connect.CodeFailedPrecondition,
				reason: emailauthnv1.ErrorReason_ERROR_REASON_FACTOR_NOT_ENABLED,
			},
			"no first factor": {
				policy: adminv1.SignInPolicy_builder{EmailEnabled: proto.Bool(false)}.Build(),
				paths:  []string{"email_enabled"},
				code:   connect.CodeFailedPrecondition,
				reason: emailauthnv1.ErrorReason_ERROR_REASON_FACTOR_NOT_ENABLED,
			},
			"an RP ID of another site": {
				policy: adminv1.SignInPolicy_builder{PasskeyRpId: proto.String("example.org")}.Build(),
				paths:  []string{"passkey_rp_id"},
				code:   connect.CodeInvalidArgument,
				reason: emailauthnv1.ErrorReason_ERROR_REASON_PASSKEY_RP_ID_INVALID,
			},
			"an RP ID with a scheme": {
				policy: adminv1.SignInPolicy_builder{PasskeyRpId: proto.String("https://127.0.0.1")}.Build(),
				paths:  []string{"passkey_rp_id"},
				code:   connect.CodeInvalidArgument,
				reason: emailauthnv1.ErrorReason_ERROR_REASON_PASSKEY_RP_ID_INVALID,
			},
		}
		for label, tc := range tests {
			t.Run(label, func(t *testing.T) {
				_, err := updatePolicy(owner, w.project, tc.policy, tc.paths...)
				wantReason(t, err, tc.code, tc.reason)
			})
		}
		if events := policyEvents(t, h); len(events) != 0 {
			t.Fatalf("refused updates wrote events: %v", events)
		}
	})

	secret := w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET)
	publishable := w.key(adminv1.ApiKeyKind_API_KEY_KIND_PUBLISHABLE)
	config := func(key string) *emailauthnv1.ProjectConfig {
		t.Helper()
		resp, err := h.sdk(key, "").config.GetProjectConfig(h.ctx, &emailauthnv1.GetProjectConfigRequest{})
		if err != nil {
			t.Fatal(err)
		}
		return resp.GetProjectConfig()
	}

	t.Run("project config follows the policy", func(t *testing.T) {
		factors := func(c *emailauthnv1.ProjectConfig) (first, second []emailauthnv1.AuthFactor) {
			return c.GetFirstFactors(), c.GetSecondFactors()
		}
		first, second := factors(config(publishable))
		if !slices.Equal(first, []emailauthnv1.AuthFactor{emailauthnv1.AuthFactor_AUTH_FACTOR_EMAIL_CODE, emailauthnv1.AuthFactor_AUTH_FACTOR_EMAIL_LINK}) || len(second) != 0 {
			t.Fatalf("a new project's factors = %v, %v", first, second)
		}
		steps := []struct {
			policy *adminv1.SignInPolicy
			paths  []string
			first  []emailauthnv1.AuthFactor
			second []emailauthnv1.AuthFactor
		}{
			{
				policy: adminv1.SignInPolicy_builder{EmailPreset: emailauthnv1.EmailPreset_EMAIL_PRESET_LINK_ONLY.Enum(), PasswordEnabled: proto.Bool(true), PasswordMinLength: proto.Int32(12)}.Build(),
				paths:  []string{"email_preset", "password_enabled", "password_min_length"},
				first:  []emailauthnv1.AuthFactor{emailauthnv1.AuthFactor_AUTH_FACTOR_EMAIL_LINK, emailauthnv1.AuthFactor_AUTH_FACTOR_PASSWORD},
			},
			{
				policy: adminv1.SignInPolicy_builder{Mfa: emailauthnv1.MfaMode_MFA_MODE_OPTIONAL.Enum(), EmailEnabled: proto.Bool(false)}.Build(),
				paths:  []string{"mfa", "email_enabled"},
				first:  []emailauthnv1.AuthFactor{emailauthnv1.AuthFactor_AUTH_FACTOR_PASSWORD},
				second: []emailauthnv1.AuthFactor{emailauthnv1.AuthFactor_AUTH_FACTOR_TOTP, emailauthnv1.AuthFactor_AUTH_FACTOR_RECOVERY_CODE},
			},
			{
				policy: adminv1.SignInPolicy_builder{EmailEnabled: proto.Bool(true), PasskeyEnabled: proto.Bool(true), MfaTotp: proto.Bool(false), SignUpsEnabled: proto.Bool(false)}.Build(),
				paths:  []string{"email_enabled", "passkey_enabled", "mfa_totp", "sign_ups_enabled"},
				first: []emailauthnv1.AuthFactor{
					emailauthnv1.AuthFactor_AUTH_FACTOR_EMAIL_LINK, emailauthnv1.AuthFactor_AUTH_FACTOR_PASSWORD, emailauthnv1.AuthFactor_AUTH_FACTOR_PASSKEY,
				},
				second: []emailauthnv1.AuthFactor{emailauthnv1.AuthFactor_AUTH_FACTOR_PASSKEY, emailauthnv1.AuthFactor_AUTH_FACTOR_RECOVERY_CODE},
			},
		}
		for i, step := range steps {
			if _, err := updatePolicy(owner, w.project, step.policy, step.paths...); err != nil {
				t.Fatalf("step %d: %v", i, err)
			}
			fromPublishable, fromSecret := config(publishable), config(secret)
			if !proto.Equal(fromPublishable, fromSecret) {
				t.Fatalf("step %d: the config differs by key:\n%v\n%v", i, fromPublishable, fromSecret)
			}
			first, second := factors(fromPublishable)
			if !slices.Equal(first, step.first) || !slices.Equal(second, step.second) {
				t.Fatalf("step %d: factors = %v, %v; want %v, %v", i, first, second, step.first, step.second)
			}
		}
		c := config(publishable)
		if c.GetPassword().GetMinLength() != 12 || c.GetSignUpsEnabled() || !c.GetPasskeys().GetEnabled() || c.GetPasskeys().GetRpId() != instance.Hostname() ||
			c.GetMfa() != emailauthnv1.MfaMode_MFA_MODE_OPTIONAL {
			t.Fatalf("config = %v", c)
		}
		encoded, err := protojson.Marshal(c)
		if err != nil {
			t.Fatal(err)
		}
		for _, leak := range []string{secret, publishable, "ea_sk_", "secret", "signInPolicy", "breach", "autoLink", "notices"} {
			if strings.Contains(string(encoded), leak) {
				t.Fatalf("the config carries %q: %s", leak, encoded)
			}
		}
	})

	t.Run("the flow engine reads it", func(t *testing.T) {
		created, err := h.sdk(secret, "").flows.CreateFlow(h.ctx, returnedFlowRequest("stranger@example.com"))
		if err == nil {
			_, err = h.sdk(secret, "").flows.AdvanceFlow(h.ctx, emailCodeRequest(created, created.GetCode()))
		}
		wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_SIGN_UPS_DISABLED)
	})

	t.Run("updates are recorded", func(t *testing.T) {
		events := policyEvents(t, h)
		if len(events) != 3 {
			t.Fatalf("%d sign_in_policy.updated events, want 3: %v", len(events), events)
		}
		last := events[len(events)-1]
		if last["mfa_totp"] != false || last["sign_ups_enabled"] != false || last["passkey_enabled"] != true || last["email_enabled"] != true || len(last) != 4 {
			t.Fatalf("the last event's detail = %v", last)
		}
		before := len(events)
		if _, err := updatePolicy(owner, w.project, adminv1.SignInPolicy_builder{SignUpsEnabled: proto.Bool(false)}.Build(), "sign_ups_enabled"); err != nil {
			t.Fatal(err)
		}
		if len(policyEvents(t, h)) != before {
			t.Fatal("an update that changed nothing wrote an event")
		}
	})

	t.Run("RP ID", func(t *testing.T) {
		if _, err := owner.projects.UpdateProject(h.ctx, adminv1.UpdateProjectRequest_builder{
			Project:    adminv1.Project_builder{Name: proto.String(w.project), AllowedOrigins: []string{"https://app.example.com", "https://login.example.com"}}.Build(),
			UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"allowed_origins"}},
		}.Build()); err != nil {
			t.Fatal(err)
		}
		_, err := updatePolicy(owner, w.project, adminv1.SignInPolicy_builder{PasskeyRpId: proto.String("com")}.Build(), "passkey_rp_id")
		wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_PASSKEY_RP_ID_INVALID)

		user, err := h.sdk(secret, "").users.CreateUser(h.ctx, emailauthnv1.CreateUserRequest_builder{User: &emailauthnv1.User{}, Email: proto.String("keyholder@example.com")}.Build())
		if err != nil {
			t.Fatal(err)
		}
		if err := postgres.Exec(h.ctx, h.db, `INSERT INTO passkey (project_id, user_id, rp_id, credential_id, public_key, algorithm, backup_eligible, backed_up, display_name, created_at)
			VALUES ($1, $2, $3, $4, '\x00', -7, FALSE, FALSE, 'Laptop', NOW())`, mustID(t, w.project), mustID(t, user.GetUser().GetName()), instance.Hostname(), make([]byte, 16)); err != nil {
			t.Fatal(err)
		}
		_, err = updatePolicy(owner, w.project, adminv1.SignInPolicy_builder{PasskeyRpId: proto.String("Example.COM.")}.Build(), "passkey_rp_id")
		wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_PASSKEY_RP_ID_IN_USE)
		if err := postgres.Exec(h.ctx, h.db, `DELETE FROM passkey WHERE project_id = $1`, mustID(t, w.project)); err != nil {
			t.Fatal(err)
		}

		updated, err := updatePolicy(owner, w.project, adminv1.SignInPolicy_builder{PasskeyRpId: proto.String("Example.COM.")}.Build(), "passkey_rp_id")
		if err != nil {
			t.Fatal(err)
		}
		origins := updated.GetPasskeyOrigins()
		if updated.GetPasskeyRpId() != "example.com" || len(origins) != 3 || origins[0].GetSameSite() || !origins[1].GetSameSite() || !origins[2].GetSameSite() {
			t.Fatalf("RP ID %q, origins %v", updated.GetPasskeyRpId(), origins)
		}
		related, err := owner.policies().GetPasskeyRelatedOrigins(h.ctx, adminv1.GetPasskeyRelatedOriginsRequest_builder{Name: proto.String(name)}.Build())
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Origins []string `json:"origins"`
		}
		if err := json.Unmarshal([]byte(related.GetContent()), &doc); err != nil || !slices.Equal(doc.Origins, []string{h.server.URL}) {
			t.Fatalf("related origins = %s (%v)", related.GetContent(), err)
		}
		_, err = updatePolicy(owner, w.project, adminv1.SignInPolicy_builder{PasskeyRpId: proto.String("app.example.com")}.Build(), "passkey_rp_id")
		if err != nil {
			t.Fatal(err)
		}
		_, err = updatePolicy(owner, w.project, adminv1.SignInPolicy_builder{PasskeyRpId: proto.String("other.example.com")}.Build(), "passkey_rp_id")
		wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_PASSKEY_RP_ID_INVALID)
	})

	t.Run("turning factors off keeps a first factor", func(t *testing.T) {
		_, err := updatePolicy(owner, w.project, adminv1.SignInPolicy_builder{PasskeyEnabled: proto.Bool(false)}.Build(), "passkey_enabled")
		wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FACTOR_NOT_ENABLED)
		if _, err := updatePolicy(owner, w.project, adminv1.SignInPolicy_builder{
			PasswordEnabled: proto.Bool(false),
			PasskeyEnabled:  proto.Bool(false),
			Mfa:             emailauthnv1.MfaMode_MFA_MODE_OFF.Enum(),
		}.Build(), "password_enabled", "passkey_enabled", "mfa"); err != nil {
			t.Fatal(err)
		}
	})
}

func policyEvents(t *testing.T, h *harness) []map[string]any {
	t.Helper()
	rows, err := postgres.Strings(h.ctx, h.db, `SELECT detail::TEXT FROM security_event WHERE type = 'sign_in_policy.updated' ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	events := make([]map[string]any, len(rows))
	for i, row := range rows {
		if err := json.Unmarshal([]byte(row), &events[i]); err != nil {
			t.Fatal(err)
		}
	}
	return events
}

func TestSystemSignInPolicy(t *testing.T) {
	h := newHarness(t, nil)
	system := func() sqlc.SignInPolicy {
		t.Helper()
		project, err := h.db.GetSystemProject(h.ctx)
		if err != nil {
			t.Fatal(err)
		}
		p, err := h.db.GetSignInPolicy(h.ctx, project.ID)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	instance, err := url.Parse(h.server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if p := system(); p.Mfa != "optional" || p.PasswordEnabled || p.PasskeyRpID != instance.Hostname() {
		t.Fatalf("the system policy at first start: mfa %q, passwords %v, RP ID %q", p.Mfa, p.PasswordEnabled, p.PasskeyRpID)
	}
	h.restart(func(c *config.Config) {
		c.AdminMFA = "required"
		c.AdminPassword = true
	})
	if p := system(); p.Mfa != "required" || !p.PasswordEnabled {
		t.Fatalf("after a restart with new settings: mfa %q, passwords %v", p.Mfa, p.PasswordEnabled)
	}
	if lines := h.log.lines("dashboard sign-in policy changed"); len(lines) != 2 {
		t.Fatalf("%d log lines for the change, want 2 (first start, restart)", len(lines))
	}
	h.restart(func(c *config.Config) {
		c.AdminMFA = "required"
		c.AdminPassword = true
	})
	if lines := h.log.lines("dashboard sign-in policy changed"); len(lines) != 2 {
		t.Fatal("a restart that changed nothing logged a change")
	}
	h.restart(nil)
	if p := system(); p.Mfa != "optional" || p.PasswordEnabled {
		t.Fatalf("after a restart with no settings: mfa %q, passwords %v", p.Mfa, p.PasswordEnabled)
	}
}

func TestGroups(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	secret := w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET)
	groups := h.groups(secret)
	users := h.sdk(secret, "").users
	projectID := mustID(t, w.project)

	create := func(g emailauthnv1.Group_builder) *emailauthnv1.Group {
		t.Helper()
		resp, err := groups.CreateGroup(h.ctx, emailauthnv1.CreateGroupRequest_builder{Group: g.Build()}.Build())
		if err != nil {
			t.Fatal(err)
		}
		return resp.GetGroup()
	}
	createUser := func(email string, groupNames ...string) *emailauthnv1.User {
		t.Helper()
		resp, err := users.CreateUser(h.ctx, emailauthnv1.CreateUserRequest_builder{User: &emailauthnv1.User{}, Email: proto.String(email), Groups: groupNames}.Build())
		if err != nil {
			t.Fatal(err)
		}
		return resp.GetUser()
	}

	staff := create(emailauthnv1.Group_builder{
		DisplayName:     proto.String("Staff"),
		Description:     proto.String("Everyone at Example"),
		AutoJoin:        emailauthnv1.GroupAutoJoin_GROUP_AUTO_JOIN_DOMAINS.Enum(),
		AutoJoinDomains: []string{"Example.com"},
	})
	admins := create(emailauthnv1.Group_builder{DisplayName: proto.String("Admins")})
	if !strings.HasPrefix(staff.GetName(), w.project+"/groups/") || !slices.Equal(staff.GetAutoJoinDomains(), []string{"example.com"}) || staff.GetMemberCount() != 0 {
		t.Fatalf("created %v", staff)
	}

	t.Run("a publishable key is refused", func(t *testing.T) {
		_, err := h.groups(w.key(adminv1.ApiKeyKind_API_KEY_KIND_PUBLISHABLE)).ListGroups(h.ctx, &emailauthnv1.ListGroupsRequest{})
		wantReason(t, err, connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_SECRET_KEY_REQUIRED)
	})

	t.Run("names are unique per project", func(t *testing.T) {
		_, err := groups.CreateGroup(h.ctx, emailauthnv1.CreateGroupRequest_builder{Group: emailauthnv1.Group_builder{DisplayName: proto.String("admins")}.Build()}.Build())
		wantReason(t, err, connect.CodeAlreadyExists, emailauthnv1.ErrorReason_ERROR_REASON_ALREADY_EXISTS)
	})

	alice := createUser("alice@eu.example.com", admins.GetName())
	bob := createUser("bob@other.test")
	t.Run("auto-join and named groups at creation", func(t *testing.T) {
		if !sameNames(alice.GetGroups(), staff.GetName(), admins.GetName()) {
			t.Fatalf("alice's groups = %v", alice.GetGroups())
		}
		if len(bob.GetGroups()) != 0 {
			t.Fatalf("bob's groups = %v", bob.GetGroups())
		}
		got, err := groups.GetGroup(h.ctx, emailauthnv1.GetGroupRequest_builder{Name: proto.String(staff.GetName())}.Build())
		if err != nil || got.GetGroup().GetMemberCount() != 1 {
			t.Fatalf("staff after alice: %v, %v", got.GetGroup(), err)
		}
		_, err = users.CreateUser(h.ctx, emailauthnv1.CreateUserRequest_builder{
			User: &emailauthnv1.User{}, Email: proto.String("carol@other.test"), Groups: []string{w.project + "/groups/" + projectID.String()},
		}.Build())
		wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	})

	t.Run("members", func(t *testing.T) {
		added, err := groups.AddGroupMembers(h.ctx, emailauthnv1.AddGroupMembersRequest_builder{
			Group: proto.String(admins.GetName()),
			Users: []string{bob.GetName(), bob.GetName(), alice.GetName()},
		}.Build())
		if err != nil || added.GetGroup().GetMemberCount() != 2 {
			t.Fatalf("after adding: %v, %v", added.GetGroup(), err)
		}
		listed, err := users.ListUsers(h.ctx, emailauthnv1.ListUsersRequest_builder{Group: proto.String(admins.GetName())}.Build())
		if err != nil || len(listed.GetUsers()) != 2 {
			t.Fatalf("admins listed %v, %v", listed.GetUsers(), err)
		}
		removed, err := groups.RemoveGroupMembers(h.ctx, emailauthnv1.RemoveGroupMembersRequest_builder{Group: proto.String(admins.GetName()), Users: []string{bob.GetName()}}.Build())
		if err != nil || removed.GetGroup().GetMemberCount() != 1 {
			t.Fatalf("after removing: %v, %v", removed.GetGroup(), err)
		}
		got, err := users.GetUser(h.ctx, emailauthnv1.GetUserRequest_builder{Name: proto.String(bob.GetName())}.Build())
		if err != nil || len(got.GetUser().GetGroups()) != 0 {
			t.Fatalf("bob = %v, %v", got.GetUser(), err)
		}
		_, err = groups.AddGroupMembers(h.ctx, emailauthnv1.AddGroupMembersRequest_builder{
			Group: proto.String(admins.GetName()),
			Users: []string{w.project + "/users/" + projectID.String()},
		}.Build())
		wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
		_, err = groups.AddGroupMembers(h.ctx, emailauthnv1.AddGroupMembersRequest_builder{Group: proto.String(admins.GetName())}.Build())
		wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
	})

	t.Run("update", func(t *testing.T) {
		updated, err := groups.UpdateGroup(h.ctx, emailauthnv1.UpdateGroupRequest_builder{
			Group:      emailauthnv1.Group_builder{Name: proto.String(staff.GetName()), DisplayName: proto.String("Employees"), AutoJoin: emailauthnv1.GroupAutoJoin_GROUP_AUTO_JOIN_OFF.Enum()}.Build(),
			UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"display_name", "auto_join"}},
		}.Build())
		if err != nil {
			t.Fatal(err)
		}
		if g := updated.GetGroup(); g.GetDisplayName() != "Employees" || g.GetDescription() != "Everyone at Example" || len(g.GetAutoJoinDomains()) != 0 || g.GetMemberCount() != 1 {
			t.Fatalf("updated %v", g)
		}
		if dave := createUser("dave@example.com"); len(dave.GetGroups()) != 0 {
			t.Fatalf("an off group still took dave: %v", dave.GetGroups())
		}
	})

	t.Run("the claim", func(t *testing.T) {
		result := h.flowSignIn(h.sdk(secret, ""), "alice@eu.example.com")
		claimed, _ := tokenClaims(t, result.GetAccessToken())["groups"].([]any)
		want := []string{mustID(t, staff.GetName()).String(), mustID(t, admins.GetName()).String()}
		var got []string
		for _, id := range claimed {
			got = append(got, fmt.Sprint(id))
		}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Fatalf("groups claim = %v, want %v", got, want)
		}
		if _, ok := tokenClaims(t, h.flowSignIn(h.sdk(secret, ""), "bob@other.test").GetAccessToken())["groups"]; ok {
			t.Fatal("a user in no group got a groups claim")
		}
	})

	t.Run("a user's cap", func(t *testing.T) {
		names := []string{}
		for i := range 24 {
			names = append(names, create(emailauthnv1.Group_builder{DisplayName: proto.String(fmt.Sprintf("Team %02d", i))}).GetName())
		}
		for _, name := range names {
			if _, err := groups.AddGroupMembers(h.ctx, emailauthnv1.AddGroupMembersRequest_builder{Group: proto.String(name), Users: []string{bob.GetName()}}.Build()); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := groups.AddGroupMembers(h.ctx, emailauthnv1.AddGroupMembersRequest_builder{Group: proto.String(admins.GetName()), Users: []string{bob.GetName()}}.Build()); err != nil {
			t.Fatalf("the 25th group: %v", err)
		}
		_, err := groups.AddGroupMembers(h.ctx, emailauthnv1.AddGroupMembersRequest_builder{Group: proto.String(staff.GetName()), Users: []string{bob.GetName()}}.Build())
		wantReason(t, err, connect.CodeResourceExhausted, emailauthnv1.ErrorReason_ERROR_REASON_LIMIT_REACHED)
		if m := metadataOf(t, err); m["limit"] != "groups_per_user" || m["max"] != "25" {
			t.Fatalf("metadata = %v", m)
		}
		got, err := groups.GetGroup(h.ctx, emailauthnv1.GetGroupRequest_builder{Name: proto.String(staff.GetName())}.Build())
		if err != nil || got.GetGroup().GetMemberCount() != 1 {
			t.Fatalf("a refused add changed staff: %v, %v", got.GetGroup(), err)
		}
		_, err = users.CreateUser(h.ctx, emailauthnv1.CreateUserRequest_builder{
			User: &emailauthnv1.User{}, Email: proto.String("erin@other.test"), Groups: append(slices.Clone(names), admins.GetName(), staff.GetName()),
		}.Build())
		wantReason(t, err, connect.CodeResourceExhausted, emailauthnv1.ErrorReason_ERROR_REASON_LIMIT_REACHED)

		listed, err := groups.ListGroups(h.ctx, emailauthnv1.ListGroupsRequest_builder{PageSize: proto.Int32(10)}.Build())
		if err != nil {
			t.Fatal(err)
		}
		seen := len(listed.GetGroups())
		for token := listed.GetNextPageToken(); token != ""; {
			next, err := groups.ListGroups(h.ctx, emailauthnv1.ListGroupsRequest_builder{PageSize: proto.Int32(10), PageToken: proto.String(token)}.Build())
			if err != nil {
				t.Fatal(err)
			}
			seen += len(next.GetGroups())
			token = next.GetNextPageToken()
		}
		if seen != 26 || listed.GetGroups()[0].GetDisplayName() != "Admins" {
			t.Fatalf("listed %d groups, first %q", seen, listed.GetGroups()[0].GetDisplayName())
		}
	})

	t.Run("a group an OIDC client admits stays", func(t *testing.T) {
		client, err := h.db.CreateOidcClient(h.ctx, sqlc.CreateOidcClientParams{ProjectID: projectID, DisplayName: "Portal", Kind: "public", RedirectUris: []string{}})
		if err != nil {
			t.Fatal(err)
		}
		if err := postgres.Exec(h.ctx, h.db, `INSERT INTO oidc_client_allowed_group (oidc_client_id, group_id) VALUES ($1, $2)`, client.ID, mustID(t, admins.GetName())); err != nil {
			t.Fatal(err)
		}
		_, err = groups.DeleteGroup(h.ctx, emailauthnv1.DeleteGroupRequest_builder{Name: proto.String(admins.GetName())}.Build())
		wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_GROUP_IN_USE)
		if m := metadataOf(t, err); m["oidc_clients"] != w.project+"/oidcClients/"+client.ID.String() {
			t.Fatalf("metadata = %v", m)
		}
		if _, err := groups.DeleteGroup(h.ctx, emailauthnv1.DeleteGroupRequest_builder{Name: proto.String(staff.GetName())}.Build()); err != nil {
			t.Fatal(err)
		}
		_, err = groups.GetGroup(h.ctx, emailauthnv1.GetGroupRequest_builder{Name: proto.String(staff.GetName())}.Build())
		wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	})

	t.Run("another project's key", func(t *testing.T) {
		other := w.owner.createProject("Other")
		otherGroups := h.groups(w.owner.key(other, adminv1.ApiKeyKind_API_KEY_KIND_SECRET))
		_, err := otherGroups.GetGroup(h.ctx, emailauthnv1.GetGroupRequest_builder{Name: proto.String(admins.GetName())}.Build())
		wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
		_, err = otherGroups.AddGroupMembers(h.ctx, emailauthnv1.AddGroupMembersRequest_builder{
			Group: proto.String(other + "/groups/" + mustID(t, admins.GetName()).String()),
			Users: []string{alice.GetName()},
		}.Build())
		wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	})

	t.Run("events", func(t *testing.T) {
		rows, err := postgres.Strings(h.ctx, h.db, `SELECT type FROM security_event WHERE type LIKE 'group.%' ORDER BY id`)
		if err != nil {
			t.Fatal(err)
		}
		counts := map[string]int{}
		for _, row := range rows {
			counts[row]++
		}
		if counts["group.created"] != 26 || counts["group.updated"] != 1 || counts["group.deleted"] != 1 || counts["group.member_added"] != 26 || counts["group.member_removed"] != 1 {
			t.Fatalf("group events = %v", counts)
		}
	})
}

func sameNames(got []string, want ...string) bool {
	return len(got) == len(want) && !slices.ContainsFunc(want, func(name string) bool { return !slices.Contains(got, name) })
}

func TestProjectGroupRoleGates(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	users := h.sdk(w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET), "").users
	user, err := users.CreateUser(h.ctx, emailauthnv1.CreateUserRequest_builder{User: &emailauthnv1.User{}, Email: proto.String("member@example.com")}.Build())
	if err != nil {
		t.Fatal(err)
	}
	other := w.owner.createProject("Other")
	otherUser, err := h.sdk(w.owner.key(other, adminv1.ApiKeyKind_API_KEY_KIND_SECRET), "").users.CreateUser(h.ctx,
		emailauthnv1.CreateUserRequest_builder{User: &emailauthnv1.User{}, Email: proto.String("member@example.com")}.Build())
	if err != nil {
		t.Fatal(err)
	}
	created, err := w.owner.projectGroups().CreateProjectGroup(h.ctx, adminv1.CreateProjectGroupRequest_builder{
		Parent: proto.String(w.project),
		Group:  emailauthnv1.Group_builder{DisplayName: proto.String("Support")}.Build(),
	}.Build())
	if err != nil {
		t.Fatal(err)
	}
	group := created.GetGroup().GetName()

	tests := map[string]adminv1.MemberRole{
		"non-member": noRole,
		"viewer":     viewerRole,
		"developer":  developerRole,
		"admin":      adminRole,
	}
	for label, role := range tests {
		t.Run(label, func(t *testing.T) {
			b := h.signedIn(strings.ReplaceAll(label, "-", "") + "@example.com")
			if role != noRole {
				h.join(b, w.project, role)
			}
			client := b.projectGroups()
			_, err := client.ListProjectGroups(h.ctx, adminv1.ListProjectGroupsRequest_builder{Parent: proto.String(w.project)}.Build())
			wantRoleOutcome(t, err, role, viewerRole)
			_, err = client.GetProjectGroup(h.ctx, adminv1.GetProjectGroupRequest_builder{Name: proto.String(group)}.Build())
			wantRoleOutcome(t, err, role, viewerRole)
			_, err = client.CreateProjectGroup(h.ctx, adminv1.CreateProjectGroupRequest_builder{
				Parent: proto.String(w.project),
				Group:  emailauthnv1.Group_builder{DisplayName: proto.String("By " + label)}.Build(),
			}.Build())
			wantRoleOutcome(t, err, role, developerRole)
			_, err = client.UpdateProjectGroup(h.ctx, adminv1.UpdateProjectGroupRequest_builder{
				Group:      emailauthnv1.Group_builder{Name: proto.String(group), Description: proto.String(label)}.Build(),
				UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"description"}},
			}.Build())
			wantRoleOutcome(t, err, role, developerRole)
			_, err = client.AddProjectGroupMembers(h.ctx, adminv1.AddProjectGroupMembersRequest_builder{Group: proto.String(group), Users: []string{user.GetUser().GetName()}}.Build())
			wantRoleOutcome(t, err, role, developerRole)
			_, err = client.RemoveProjectGroupMembers(h.ctx, adminv1.RemoveProjectGroupMembersRequest_builder{Group: proto.String(group), Users: []string{user.GetUser().GetName()}}.Build())
			wantRoleOutcome(t, err, role, developerRole)
		})
	}

	_, err = w.owner.projectGroups().AddProjectGroupMembers(h.ctx, adminv1.AddProjectGroupMembersRequest_builder{Group: proto.String(group), Users: []string{otherUser.GetUser().GetName()}}.Build())
	wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)

	if _, err := w.owner.projectGroups().DeleteProjectGroup(h.ctx, adminv1.DeleteProjectGroupRequest_builder{Name: proto.String(group)}.Build()); err != nil {
		t.Fatal(err)
	}
	actors, err := postgres.Strings(h.ctx, h.db, `SELECT actor_kind || ' ' || actor_label FROM security_event WHERE type = 'group.deleted'`)
	if err != nil {
		t.Fatal(err)
	}
	if len(actors) != 1 || !strings.HasSuffix(actors[0], " owner@example.com") {
		t.Fatalf("the deletion's actor = %v", actors)
	}
}
