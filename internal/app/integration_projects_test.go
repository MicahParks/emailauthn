//go:build integration

package app_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	dashboardv1 "github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/wire"
)

const (
	viewerRole    = adminv1.MemberRole_MEMBER_ROLE_VIEWER
	developerRole = adminv1.MemberRole_MEMBER_ROLE_DEVELOPER
	adminRole     = adminv1.MemberRole_MEMBER_ROLE_ADMIN
	ownerRole     = adminv1.MemberRole_MEMBER_ROLE_OWNER
	noRole        = adminv1.MemberRole_MEMBER_ROLE_UNSPECIFIED
)

var (
	roleRank  = map[adminv1.MemberRole]int{viewerRole: 1, developerRole: 2, adminRole: 3, ownerRole: 4}
	roleLabel = map[adminv1.MemberRole]string{viewerRole: "a viewer", developerRole: "a developer", adminRole: "an admin", ownerRole: "an owner"}
)

func (h *harness) signedIn(email string) *browser {
	h.t.Helper()
	h.admit(email)
	b := h.browser()
	b.signIn(email)
	return b
}

func (h *harness) seat(b *browser, project string, role adminv1.MemberRole) {
	h.t.Helper()
	if err := h.db.DeleteProjectMember(h.ctx, sqlc.DeleteProjectMemberParams{ProjectID: mustID(h.t, project), AccountID: b.accountID()}); err != nil {
		h.t.Fatal(err)
	}
	h.join(b, project, role)
}

func memberName(b *browser, project string) string {
	return project + "/members/" + b.accountID().String()
}

func wantRoleOutcome(t *testing.T, err error, role, min adminv1.MemberRole) {
	t.Helper()
	switch {
	case role == noRole:
		wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	case roleRank[role] >= roleRank[min]:
		if err != nil {
			t.Fatalf("%s was refused: %v", roleLabel[role], err)
		}
	default:
		wantReason(t, err, connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_PERMISSION_DENIED)
	}
}

type actor struct {
	b      *browser
	role   adminv1.MemberRole
	member bool
}

func TestRoleGates(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	admin := w.owner
	if _, err := admin.projects.UpdateProject(h.ctx, adminv1.UpdateProjectRequest_builder{
		Project:    adminv1.Project_builder{Name: proto.String(w.project), RedirectUris: []string{"https://app.example.com/callback"}}.Build(),
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"redirect_uris"}},
	}.Build()); err != nil {
		t.Fatal(err)
	}
	backend := h.sdk(w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET), "")
	if _, err := backend.flows.CreateFlow(h.ctx, signInFlowRequest("user@example.com")); err != nil {
		t.Fatal(err)
	}
	captured, err := w.console.emails.ListEmailMessages(h.ctx, adminv1.ListEmailMessagesRequest_builder{Parent: proto.String(w.project)}.Build())
	if err != nil || len(captured.GetEmailMessages()) != 1 {
		t.Fatalf("%d captured emails (%v)", len(captured.GetEmailMessages()), err)
	}
	emailName := captured.GetEmailMessages()[0].GetName()
	user, err := backend.users.CreateUser(h.ctx, emailauthnv1.CreateUserRequest_builder{User: &emailauthnv1.User{}, Email: proto.String("someone@example.com")}.Build())
	if err != nil {
		t.Fatal(err)
	}
	endUser := user.GetUser().GetName()

	actors := map[string]actor{"the instance admin": {b: admin, role: ownerRole}, "a non-member": {b: h.signedIn("outsider@example.com"), role: noRole}}
	for _, role := range []adminv1.MemberRole{viewerRole, developerRole, adminRole, ownerRole} {
		b := h.signedIn(wire.EnumText(role) + "@example.com")
		h.join(b, w.project, role)
		actors[roleLabel[role]] = actor{b: b, role: role, member: true}
	}
	target := h.signedIn("target@example.com")
	targetName := memberName(target, w.project)
	setProject := func(a actor, project *adminv1.Project, paths ...string) error {
		project.SetName(w.project)
		_, err := a.b.projects.UpdateProject(h.ctx, adminv1.UpdateProjectRequest_builder{Project: project, UpdateMask: &fieldmaskpb.FieldMask{Paths: paths}}.Build())
		return err
	}
	changeTarget := func(a actor, from, to adminv1.MemberRole) error {
		h.seat(target, w.project, from)
		_, err := a.b.members.UpdateMember(h.ctx, adminv1.UpdateMemberRequest_builder{
			Member:     adminv1.Member_builder{Name: proto.String(targetName), Role: to.Enum()}.Build(),
			UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"role"}},
		}.Build())
		return err
	}
	removeTarget := func(a actor, role adminv1.MemberRole) error {
		h.seat(target, w.project, role)
		_, err := a.b.members.DeleteMember(h.ctx, adminv1.DeleteMemberRequest_builder{Name: proto.String(targetName)}.Build())
		return err
	}
	invite := func(a actor, role adminv1.MemberRole) error {
		_, err := a.b.members.CreateInvitation(h.ctx, adminv1.CreateInvitationRequest_builder{
			Parent:     proto.String(w.project),
			Invitation: adminv1.Invitation_builder{Email: proto.String("invitee@example.com"), Role: role.Enum()}.Build(),
		}.Build())
		return err
	}

	tests := map[string]struct {
		min  adminv1.MemberRole
		call func(a actor) error
	}{
		"GetProject": {min: viewerRole, call: func(a actor) error {
			_, err := a.b.projects.GetProject(h.ctx, adminv1.GetProjectRequest_builder{Name: proto.String(w.project)}.Build())
			return err
		}},
		"ListApiKeys": {min: viewerRole, call: func(a actor) error {
			_, err := a.b.apiKeys.ListApiKeys(h.ctx, adminv1.ListApiKeysRequest_builder{Parent: proto.String(w.project)}.Build())
			return err
		}},
		"ListMembers": {min: viewerRole, call: func(a actor) error {
			_, err := a.b.members.ListMembers(h.ctx, adminv1.ListMembersRequest_builder{Parent: proto.String(w.project)}.Build())
			return err
		}},
		"ListInvitations": {min: viewerRole, call: func(a actor) error {
			_, err := a.b.members.ListInvitations(h.ctx, adminv1.ListInvitationsRequest_builder{Parent: proto.String(w.project)}.Build())
			return err
		}},
		"ListSecurityEvents of the project": {min: viewerRole, call: func(a actor) error {
			_, err := listEvents(t, a.b, w.project, nil)
			return err
		}},
		"ExportProjectUsers": {min: viewerRole, call: func(a actor) error {
			_, err := a.b.console().users.ExportProjectUsers(h.ctx, adminv1.ExportProjectUsersRequest_builder{Parent: proto.String(w.project), Format: adminv1.ExportFormat_EXPORT_FORMAT_CSV.Enum()}.Build())
			return err
		}},
		"GetEmailMessage of a captured email": {min: viewerRole, call: func(a actor) error {
			resp, err := a.b.console().emails.GetEmailMessage(h.ctx, adminv1.GetEmailMessageRequest_builder{Name: proto.String(emailName)}.Build())
			if err != nil {
				return err
			}
			m := resp.GetEmailMessage()
			full := m.GetHtml() != "" && m.GetText() != "" && m.GetCode() != "" && m.GetLink() != ""
			blank := m.GetHtml() == "" && m.GetText() == "" && m.GetCode() == "" && m.GetLink() == ""
			if roleRank[a.role] >= roleRank[developerRole] && !full || roleRank[a.role] < roleRank[developerRole] && !blank {
				return fmt.Errorf("%s read the captured email with html %t, text %t, code %t, link %t",
					roleLabel[a.role], m.GetHtml() != "", m.GetText() != "", m.GetCode() != "", m.GetLink() != "")
			}
			return nil
		}},
		"CreateApiKey": {min: developerRole, call: func(a actor) error {
			_, err := a.b.apiKeys.CreateApiKey(h.ctx, adminv1.CreateApiKeyRequest_builder{
				Parent: proto.String(w.project),
				ApiKey: adminv1.ApiKey_builder{DisplayName: proto.String("gate"), Kind: adminv1.ApiKeyKind_API_KEY_KIND_SECRET.Enum()}.Build(),
			}.Build())
			return err
		}},
		"RevokeApiKey": {min: developerRole, call: func(a actor) error {
			listed, err := admin.apiKeys.CreateApiKey(h.ctx, adminv1.CreateApiKeyRequest_builder{
				Parent: proto.String(w.project),
				ApiKey: adminv1.ApiKey_builder{DisplayName: proto.String("doomed"), Kind: adminv1.ApiKeyKind_API_KEY_KIND_PUBLISHABLE.Enum()}.Build(),
			}.Build())
			if err != nil {
				return fmt.Errorf("creating the key to revoke: %w", err)
			}
			_, err = a.b.apiKeys.RevokeApiKey(h.ctx, adminv1.RevokeApiKeyRequest_builder{Name: proto.String(listed.GetApiKey().GetName())}.Build())
			return err
		}},
		"UpdateProject redirect_uris and allowed_origins": {min: developerRole, call: func(a actor) error {
			return setProject(a, adminv1.Project_builder{
				RedirectUris: []string{"https://app.example.com/callback"}, AllowedOrigins: []string{"https://app.example.com"},
			}.Build(), "redirect_uris", "allowed_origins")
		}},
		"CreateWebhookEndpoint": {min: developerRole, call: func(a actor) error {
			_, err := a.b.console().webhooks.CreateWebhookEndpoint(h.ctx, adminv1.CreateWebhookEndpointRequest_builder{
				Parent:          proto.String(w.project),
				WebhookEndpoint: adminv1.WebhookEndpoint_builder{Uri: proto.String("https://hooks.example.com/gate")}.Build(),
			}.Build())
			return err
		}},
		"UpdateProjectUser": {min: developerRole, call: func(a actor) error {
			_, err := a.b.console().users.UpdateProjectUser(h.ctx, adminv1.UpdateProjectUserRequest_builder{
				User:       emailauthnv1.User_builder{Name: proto.String(endUser), Blocked: proto.Bool(false)}.Build(),
				UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"blocked"}},
			}.Build())
			return err
		}},
		"UpdateProject display_name": {min: adminRole, call: func(a actor) error {
			return setProject(a, adminv1.Project_builder{DisplayName: proto.String("Storefront")}.Build(), "display_name")
		}},
		"UpdateProject redirect_uris": {min: developerRole, call: func(a actor) error {
			return setProject(a, adminv1.Project_builder{
				RedirectUris: []string{"https://app.example.com/callback"},
			}.Build(), "redirect_uris")
		}},
		"UpdateAbuseRules": {min: adminRole, call: func(a actor) error {
			_, err := a.b.console().abuse.UpdateAbuseRules(h.ctx, adminv1.UpdateAbuseRulesRequest_builder{
				AbuseRules: adminv1.AbuseRules_builder{Name: proto.String(w.project + "/abuseRules"), BlockedEmailDomains: []string{"blocked.test"}}.Build(),
				UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"blocked_email_domains"}},
			}.Build())
			return err
		}},
		"CreateSuppression": {min: adminRole, call: func(a actor) error {
			_, err := a.b.console().emails.CreateSuppression(h.ctx, adminv1.CreateSuppressionRequest_builder{
				Parent:      proto.String(w.project),
				Suppression: adminv1.Suppression_builder{Email: proto.String("bounced@example.com")}.Build(),
			}.Build())
			return err
		}},
		"RotateSigningKey": {min: adminRole, call: func(a actor) error {
			_, err := a.b.signingKeys.RotateSigningKey(h.ctx, adminv1.RotateSigningKeyRequest_builder{Parent: proto.String(w.project)}.Build())
			return err
		}},
		"CreateInvitation as a viewer": {min: adminRole, call: func(a actor) error { return invite(a, viewerRole) }},
		"UpdateMember from developer to viewer": {min: adminRole, call: func(a actor) error {
			return changeTarget(a, developerRole, viewerRole)
		}},
		"DeleteMember of a developer":  {min: adminRole, call: func(a actor) error { return removeTarget(a, developerRole) }},
		"CreateInvitation as an owner": {min: ownerRole, call: func(a actor) error { return invite(a, ownerRole) }},
		"UpdateMember granting owner": {min: ownerRole, call: func(a actor) error {
			return changeTarget(a, developerRole, ownerRole)
		}},
		"UpdateMember removing owner": {min: ownerRole, call: func(a actor) error {
			return changeTarget(a, ownerRole, adminRole)
		}},
		"DeleteMember of an owner": {min: ownerRole, call: func(a actor) error { return removeTarget(a, ownerRole) }},
		"DeleteProject": {min: ownerRole, call: func(a actor) error {
			doomed := admin.createProject("Doomed")
			if a.member {
				h.join(a.b, doomed, a.role)
			}
			_, err := a.b.projects.DeleteProject(h.ctx, adminv1.DeleteProjectRequest_builder{Name: proto.String(doomed)}.Build())
			return err
		}},
	}
	for name, tc := range tests {
		for who, a := range actors {
			t.Run(name+"/"+who, func(t *testing.T) {
				wantRoleOutcome(t, tc.call(a), a.role, tc.min)
			})
		}
	}

	for who, a := range actors {
		if !a.member {
			continue
		}
		t.Run(who+" leaves", func(t *testing.T) {
			leave := func() error {
				_, err := a.b.members.DeleteMember(h.ctx, adminv1.DeleteMemberRequest_builder{Name: proto.String(memberName(a.b, w.project))}.Build())
				return err
			}
			if a.role == ownerRole {
				h.seat(target, w.project, viewerRole)
				wantReason(t, leave(), connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_LAST_OWNER)
				h.seat(target, w.project, ownerRole)
			}
			if err := leave(); err != nil {
				t.Fatalf("%s could not leave: %v", who, err)
			}
		})
	}
}

func projectRoles(t *testing.T, b *browser) map[string]adminv1.MemberRole {
	t.Helper()
	resp, err := b.projects.ListProjects(b.h.ctx, &adminv1.ListProjectsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	roles := map[string]adminv1.MemberRole{}
	for _, project := range resp.GetProjects() {
		roles[project.GetDisplayName()] = project.GetRole()
	}
	return roles
}

func TestProjects(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	backOffice := w.owner.createProject("Back office")
	member := h.signedIn("member@example.com")
	h.join(member, w.project, viewerRole)
	h.join(member, backOffice, adminRole)
	stranger := h.signedIn("stranger@example.com")
	h.join(stranger, backOffice, developerRole)
	if _, err := stranger.members.DeleteMember(h.ctx, adminv1.DeleteMemberRequest_builder{Name: proto.String(memberName(stranger, backOffice))}.Build()); err != nil {
		t.Fatal(err)
	}

	for name, b := range map[string]*browser{"a project admin": member, "an account with no project": stranger} {
		t.Run("CreateProject by "+name, func(t *testing.T) {
			_, err := b.creates.CreateProject(h.ctx, dashboardv1.CreateProjectRequest_builder{
				Project: dashboardv1.Project_builder{DisplayName: proto.String("Mine")}.Build(),
			}.Build())
			wantReason(t, err, connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_PERMISSION_DENIED)
		})
	}

	for name, tc := range map[string]struct {
		b    *browser
		want map[string]adminv1.MemberRole
	}{
		"the instance admin": {b: w.owner, want: map[string]adminv1.MemberRole{"Storefront": ownerRole, "Back office": ownerRole}},
		"a member":           {b: member, want: map[string]adminv1.MemberRole{"Storefront": viewerRole, "Back office": adminRole}},
		"a former member":    {b: stranger, want: map[string]adminv1.MemberRole{}},
	} {
		t.Run("ListProjects for "+name, func(t *testing.T) {
			if got := projectRoles(t, tc.b); fmt.Sprint(got) != fmt.Sprint(tc.want) {
				t.Fatalf("ListProjects = %v, want %v", got, tc.want)
			}
		})
	}

	system, err := h.db.GetSystemProject(h.ctx)
	if err != nil {
		t.Fatal(err)
	}
	systemName := resource.Format(resource.Project, system.ID)
	for name, call := range map[string]func() error{
		"GetProject": func() error {
			_, err := w.owner.projects.GetProject(h.ctx, adminv1.GetProjectRequest_builder{Name: proto.String(systemName)}.Build())
			return err
		},
		"UpdateProject": func() error {
			_, err := w.owner.projects.UpdateProject(h.ctx, adminv1.UpdateProjectRequest_builder{
				Project:    adminv1.Project_builder{Name: proto.String(systemName), DisplayName: proto.String("Mine")}.Build(),
				UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"display_name"}},
			}.Build())
			return err
		},
		"DeleteProject": func() error {
			_, err := w.owner.projects.DeleteProject(h.ctx, adminv1.DeleteProjectRequest_builder{Name: proto.String(systemName)}.Build())
			return err
		},
		"ListProjectUsers": func() error {
			_, err := w.console.users.ListProjectUsers(h.ctx, adminv1.ListProjectUsersRequest_builder{Parent: proto.String(systemName)}.Build())
			return err
		},
		"CreateApiKey": func() error {
			_, err := w.owner.apiKeys.CreateApiKey(h.ctx, adminv1.CreateApiKeyRequest_builder{
				Parent: proto.String(systemName),
				ApiKey: adminv1.ApiKey_builder{DisplayName: proto.String("x"), Kind: adminv1.ApiKeyKind_API_KEY_KIND_SECRET.Enum()}.Build(),
			}.Build())
			return err
		},
		"ListSecurityEvents": func() error {
			_, err := listEvents(t, w.owner, systemName, nil)
			return err
		},
	} {
		t.Run("the system project by "+name, func(t *testing.T) {
			wantReason(t, call(), connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
		})
	}
	listed, err := w.owner.projects.ListProjects(h.ctx, &adminv1.ListProjectsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(listed.GetProjects(), func(p *adminv1.Project) bool { return p.GetName() == systemName }) {
		t.Fatal("the instance admin listed the system project")
	}

	if _, err := w.owner.projects.DeleteProject(h.ctx, adminv1.DeleteProjectRequest_builder{Name: proto.String(backOffice)}.Build()); err != nil {
		t.Fatal(err)
	}
	if got := projectRoles(t, member); fmt.Sprint(got) != fmt.Sprint(map[string]adminv1.MemberRole{"Storefront": viewerRole}) {
		t.Fatalf("after the delete the member lists %v", got)
	}
	_, err = member.projects.GetProject(h.ctx, adminv1.GetProjectRequest_builder{Name: proto.String(backOffice)}.Build())
	wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
}

func TestEmailCapture(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	for name, tc := range map[string]struct {
		provider   bool
		wantStatus adminv1.EmailStatus
		wantSent   int
	}{
		"no provider": {wantStatus: adminv1.EmailStatus_EMAIL_STATUS_CAPTURED},
		"a provider":  {provider: true, wantStatus: adminv1.EmailStatus_EMAIL_STATUS_SENT, wantSent: 1},
	} {
		t.Run(name, func(t *testing.T) {
			project := w.owner.createProject(name)
			if tc.provider {
				if _, err := w.console.providers.UpdateEmailProvider(h.ctx, adminv1.UpdateEmailProviderRequest_builder{EmailProvider: postmarkProvider(project+"/emailProvider", "pm-server-token")}.Build()); err != nil {
					t.Fatal(err)
				}
			}
			got, err := w.owner.projects.GetProject(h.ctx, adminv1.GetProjectRequest_builder{Name: proto.String(project)}.Build())
			if err != nil || got.GetProject().GetCapturesEmail() == tc.provider {
				t.Fatalf("the project says it captures its email: %t (%v)", got.GetProject().GetCapturesEmail(), err)
			}
			to := strings.ReplaceAll(name, " ", "-") + "@example.com"
			before := len(h.postmark.messages())
			backend := h.sdk(w.owner.key(project, adminv1.ApiKeyKind_API_KEY_KIND_SECRET), "")
			created, err := backend.flows.CreateFlow(h.ctx, signInFlowRequest(to))
			if err != nil {
				t.Fatal(err)
			}
			if created.HasCode() || created.HasLink() {
				t.Fatal("an emailed flow returned its credentials")
			}
			if sent := h.postmark.messages()[before:]; len(sent) != tc.wantSent || len(h.outbox.to(to)) != 0 {
				t.Fatalf("%d emails reached the provider and %d the system sender", len(sent), len(h.outbox.to(to)))
			}
			listed, err := w.console.emails.ListEmailMessages(h.ctx, adminv1.ListEmailMessagesRequest_builder{Parent: proto.String(project)}.Build())
			if err != nil || len(listed.GetEmailMessages()) != 1 {
				t.Fatalf("%d emails in the email log (%v)", len(listed.GetEmailMessages()), err)
			}
			message := w.latestEmail(project)
			stored := message.GetHtml() != "" && message.GetText() != "" && len(message.GetCode()) == 6
			if message.GetStatus() != tc.wantStatus || message.GetTo() != to || stored != !tc.provider {
				t.Fatalf("the email log holds %v, stored body %t", message.GetStatus(), stored)
			}
			if !tc.provider {
				if _, err := backend.flows.AdvanceFlow(h.ctx, emailCodeRequest(created, message.GetCode())); err != nil {
					t.Fatalf("the captured code did not verify: %v", err)
				}
			}
			events, err := listEvents(t, w.owner, project, adminv1.SecurityEventFilter_builder{Types: []emailauthnv1.EventType{emailauthnv1.EventType_EVENT_TYPE_EMAIL_SENT}}.Build())
			if err != nil || len(events) != 1 || events[0].GetEmail() != to {
				t.Fatalf("email.sent events: %v (%v)", events, err)
			}
		})
	}
}

func TestTenantIsolation(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	mine := h.sdk(w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET), "")
	theirs := h.sdk(w.owner.key(w.owner.createProject("Elsewhere"), adminv1.ApiKeyKind_API_KEY_KIND_SECRET), "")

	verified := h.flowSignIn(mine, "a@example.com")
	pending := h.returnedFlow(mine, "b@example.com")

	for name, call := range map[string]func(s sdk) error{
		"GetUser": func(s sdk) error {
			_, err := s.users.GetUser(h.ctx, emailauthnv1.GetUserRequest_builder{Name: proto.String(verified.GetUser().GetName())}.Build())
			return err
		},
		"GetSession": func(s sdk) error {
			_, err := s.sessions.GetSession(h.ctx, emailauthnv1.GetSessionRequest_builder{Name: proto.String(verified.GetSession().GetName())}.Build())
			return err
		},
		"ListSessions": func(s sdk) error {
			_, err := s.sessions.ListSessions(h.ctx, emailauthnv1.ListSessionsRequest_builder{Parent: proto.String(verified.GetUser().GetName())}.Build())
			return err
		},
		"GetFlow": func(s sdk) error {
			_, err := s.flows.GetFlow(h.ctx, emailauthnv1.GetFlowRequest_builder{Name: proto.String(pending.GetFlow().GetName()), FlowToken: proto.String(pending.GetFlowToken())}.Build())
			return err
		},
		"AdvanceFlow": func(s sdk) error {
			_, err := s.flows.AdvanceFlow(h.ctx, emailCodeRequest(pending, pending.GetCode()))
			return err
		},
		"RevokeSession": func(s sdk) error {
			_, err := s.sessions.RevokeSession(h.ctx, emailauthnv1.RevokeSessionRequest_builder{Name: proto.String(verified.GetSession().GetName())}.Build())
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			wantReason(t, call(theirs), connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
		})
	}
	_, err := theirs.sessions.AuthenticateSession(h.ctx, emailauthnv1.AuthenticateSessionRequest_builder{AccessToken: proto.String(verified.GetAccessToken())}.Build())
	wantReason(t, err, connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_ACCESS_TOKEN_INVALID)
	if users, err := theirs.users.ListUsers(h.ctx, &emailauthnv1.ListUsersRequest{}); err != nil || len(users.GetUsers()) != 0 {
		t.Fatalf("another project's key listed %d users (%v)", len(users.GetUsers()), err)
	}
	if _, err := mine.sessions.GetSession(h.ctx, emailauthnv1.GetSessionRequest_builder{Name: proto.String(verified.GetSession().GetName())}.Build()); err != nil {
		t.Fatalf("the session's own project could not read it after the other's attempts: %v", err)
	}
	if _, err := mine.flows.AdvanceFlow(h.ctx, emailCodeRequest(pending, pending.GetCode())); err != nil {
		t.Fatalf("the flow's own project could not complete it after the other's attempts: %v", err)
	}
}
