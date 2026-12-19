//go:build integration

package app_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
)

func adminMembers(c *connect.Client) adminv1connect.MemberServiceClient {
	return adminv1connect.NewMemberServiceClient(c)
}

func TestAdminMembers(t *testing.T) {
	h := newHarness(t, bootstrapped)
	w := h.workspace()
	callers := h.adminCallersFor(w)
	target := h.signedIn("target@example.com")
	targetName := memberName(target, w.project)
	invite := func(c *connect.Client, email string, role adminv1.MemberRole, requestID string) (*adminv1.CreateInvitationResponse, error) {
		return adminMembers(c).CreateInvitation(h.ctx, adminv1.CreateInvitationRequest_builder{
			Parent:     proto.String(w.project),
			Invitation: adminv1.Invitation_builder{Email: proto.String(email), Role: role.Enum()}.Build(),
			RequestId:  proto.String(requestID),
		}.Build())
	}
	update := func(c *connect.Client, name string, role adminv1.MemberRole) error {
		_, err := adminMembers(c).UpdateMember(h.ctx, adminv1.UpdateMemberRequest_builder{
			Member:     adminv1.Member_builder{Name: proto.String(name), Role: role.Enum()}.Build(),
			UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"role"}},
		}.Build())
		return err
	}
	remove := func(c *connect.Client, name string) error {
		_, err := adminMembers(c).DeleteMember(h.ctx, adminv1.DeleteMemberRequest_builder{Name: proto.String(name)}.Build())
		return err
	}
	runGates(t, callers, map[string]gate{
		"list members": {min: viewerRole, call: func(c *connect.Client, _ string) error {
			_, err := adminMembers(c).ListMembers(h.ctx, adminv1.ListMembersRequest_builder{Parent: proto.String(w.project)}.Build())
			return err
		}},
		"list invitations": {min: viewerRole, call: func(c *connect.Client, _ string) error {
			_, err := adminMembers(c).ListInvitations(h.ctx, adminv1.ListInvitationsRequest_builder{Parent: proto.String(w.project)}.Build())
			return err
		}},
		"invite a developer": {min: adminRole, write: true, call: func(c *connect.Client, label string) error {
			_, err := invite(c, label+"-invitee@example.com", adminv1.MemberRole_MEMBER_ROLE_DEVELOPER, "")
			return err
		}},
		"invite an owner": {min: ownerRole, write: true, call: func(c *connect.Client, label string) error {
			_, err := invite(c, label+"-owner@example.com", adminv1.MemberRole_MEMBER_ROLE_OWNER, "")
			return err
		}},
		"change a developer to a viewer": {min: adminRole, write: true, call: func(c *connect.Client, _ string) error {
			h.seat(target, w.project, developerRole)
			return update(c, targetName, adminv1.MemberRole_MEMBER_ROLE_VIEWER)
		}},
		"remove a developer": {min: adminRole, write: true, call: func(c *connect.Client, _ string) error {
			h.seat(target, w.project, developerRole)
			return remove(c, targetName)
		}},
		"revoke an invitation": {min: adminRole, write: true, call: func(c *connect.Client, label string) error {
			created, err := invite(callers.bootstrap, label+"-revoked@example.com", adminv1.MemberRole_MEMBER_ROLE_VIEWER, "")
			if err != nil {
				t.Fatal(err)
			}
			_, err = adminMembers(c).DeleteInvitation(h.ctx, adminv1.DeleteInvitationRequest_builder{Name: proto.String(created.GetInvitation().GetName())}.Build())
			return err
		}},
	})
	for _, eventType := range []string{"invitation.created", "member.updated", "member.removed", "invitation.deleted"} {
		h.wantActors(eventType, callers, adminRole)
	}

	t.Run("request_id", func(t *testing.T) {
		before := len(h.outbox.to("retry@example.com"))
		first, err := invite(callers.bootstrap, "retry@example.com", adminv1.MemberRole_MEMBER_ROLE_VIEWER, "invite-retry")
		if err != nil {
			t.Fatal(err)
		}
		again, err := invite(callers.bootstrap, "retry@example.com", adminv1.MemberRole_MEMBER_ROLE_VIEWER, "invite-retry")
		if err != nil || !proto.Equal(first, again) {
			t.Fatalf("a retry got %v (%v), want the first response", again, err)
		}
		sent := h.outbox.to("retry@example.com")
		if len(sent)-before != 1 {
			t.Fatalf("%d invitation emails, want 1", len(sent)-before)
		}
		if !strings.HasPrefix(sent[len(sent)-1].Subject, "An administrator invited you") {
			t.Fatalf("the bootstrap token's invitation reads %q", sent[len(sent)-1].Subject)
		}
		_, err = invite(callers.bootstrap, "retry@example.com", adminv1.MemberRole_MEMBER_ROLE_ADMIN, "invite-retry")
		wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
	})

	t.Run("the last owner", func(t *testing.T) {
		project := w.owner.createProject("Solo")
		solo := h.signedIn("solo@example.com")
		h.join(solo, project, ownerRole)
		soloName := memberName(solo, project)
		err := update(callers.bootstrap, soloName, adminv1.MemberRole_MEMBER_ROLE_ADMIN)
		wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_LAST_OWNER)
		wantReason(t, remove(callers.bootstrap, soloName), connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_LAST_OWNER)
		wantReason(t, remove(solo.rpc(), soloName), connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_LAST_OWNER)
		second := h.signedIn("second-owner@example.com")
		h.join(second, project, ownerRole)
		if err := update(solo.rpc(), soloName, adminv1.MemberRole_MEMBER_ROLE_ADMIN); err != nil {
			t.Fatal(err)
		}
		wantReason(t, remove(callers.bootstrap, memberName(second, project)), connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_LAST_OWNER)
		if err := remove(solo.rpc(), soloName); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("decline", func(t *testing.T) {
		created, err := invite(callers.bootstrap, "decliner@example.com", adminv1.MemberRole_MEMBER_ROLE_VIEWER, "")
		if err != nil {
			t.Fatal(err)
		}
		decliner := h.signedIn("decliner@example.com")
		name := created.GetInvitation().GetName()
		_, err = adminMembers(h.bearer(decliner.token("read-only", true))).DeleteInvitation(h.ctx, adminv1.DeleteInvitationRequest_builder{Name: proto.String(name)}.Build())
		wantReason(t, err, connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_TOKEN_READ_ONLY)
		if _, err := adminMembers(h.bearer(decliner.token("decline", false))).DeleteInvitation(h.ctx, adminv1.DeleteInvitationRequest_builder{Name: proto.String(name)}.Build()); err != nil {
			t.Fatal(err)
		}
		listed, err := adminMembers(callers.bootstrap).ListInvitations(h.ctx, adminv1.ListInvitationsRequest_builder{Parent: proto.String(w.project)}.Build())
		if err != nil {
			t.Fatal(err)
		}
		for _, i := range listed.GetInvitations() {
			if i.GetName() == name {
				t.Fatal("the declined invitation is still listed")
			}
		}
	})

	t.Run("dashboard", func(t *testing.T) {
		listed, err := w.owner.members.ListMembers(h.ctx, adminv1.ListMembersRequest_builder{Parent: proto.String(w.project)}.Build())
		if err != nil || len(listed.GetMembers()) == 0 {
			t.Fatalf("the dashboard listed %v (%v)", listed.GetMembers(), err)
		}
		email := listed.GetMembers()[0].GetEmail()
		one, err := w.owner.members.ListMembers(h.ctx, adminv1.ListMembersRequest_builder{Parent: proto.String(w.project), Email: proto.String(" " + strings.ToUpper(email) + " ")}.Build())
		if err != nil || len(one.GetMembers()) != 1 || one.GetMembers()[0].GetEmail() != email {
			t.Fatalf("filtered by %s, listed %v (%v)", email, one.GetMembers(), err)
		}
		none, err := w.owner.members.ListMembers(h.ctx, adminv1.ListMembersRequest_builder{Parent: proto.String(w.project), Email: proto.String("nobody@example.com")}.Build())
		if err != nil || len(none.GetMembers()) != 0 {
			t.Fatalf("filtered by an address with no member, listed %v (%v)", none.GetMembers(), err)
		}
	})
}

func TestAdminMemberLookupsAndAdds(t *testing.T) {
	h := newHarness(t, bootstrapped)
	w := h.workspace()
	callers := h.adminCallersFor(w)
	add := func(c *connect.Client, email string, role adminv1.MemberRole, requestID string) (*adminv1.CreateMemberResponse, error) {
		return adminMembers(c).CreateMember(h.ctx, adminv1.CreateMemberRequest_builder{
			Parent:    proto.String(w.project),
			Member:    adminv1.Member_builder{Email: proto.String(email), Role: role.Enum()}.Build(),
			RequestId: proto.String(requestID),
		}.Build())
	}
	invite := func(email string) *adminv1.Invitation {
		t.Helper()
		created, err := adminMembers(callers.bootstrap).CreateInvitation(h.ctx, adminv1.CreateInvitationRequest_builder{
			Parent:     proto.String(w.project),
			Invitation: adminv1.Invitation_builder{Email: proto.String(email), Role: adminv1.MemberRole_MEMBER_ROLE_VIEWER.Enum()}.Build(),
		}.Build())
		if err != nil {
			t.Fatal(err)
		}
		return created.GetInvitation()
	}
	listed := func(showExpired bool) []string {
		t.Helper()
		got, err := adminMembers(callers.bootstrap).ListInvitations(h.ctx, adminv1.ListInvitationsRequest_builder{Parent: proto.String(w.project), ShowExpired: proto.Bool(showExpired)}.Build())
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, i := range got.GetInvitations() {
			names = append(names, i.GetName())
		}
		return names
	}
	target := h.signedIn("target@example.com")
	h.join(target, w.project, developerRole)
	targetName := memberName(target, w.project)
	pending := invite("pending@example.com")
	added, addedOwner := h.signedIn("added@example.com"), h.signedIn("added-owner@example.com")
	unseat := func(b *browser) {
		if err := h.db.DeleteProjectMember(h.ctx, sqlc.DeleteProjectMemberParams{ProjectID: mustID(t, w.project), AccountID: b.accountID()}); err != nil {
			t.Fatal(err)
		}
	}

	runGates(t, callers, map[string]gate{
		"get a member": {min: viewerRole, call: func(c *connect.Client, _ string) error {
			_, err := adminMembers(c).GetMember(h.ctx, adminv1.GetMemberRequest_builder{Name: proto.String(targetName)}.Build())
			return err
		}},
		"get an invitation": {min: viewerRole, call: func(c *connect.Client, _ string) error {
			_, err := adminMembers(c).GetInvitation(h.ctx, adminv1.GetInvitationRequest_builder{Name: proto.String(pending.GetName())}.Build())
			return err
		}},
		"add a developer": {min: adminRole, write: true, call: func(c *connect.Client, _ string) error {
			unseat(added)
			_, err := add(c, "added@example.com", adminv1.MemberRole_MEMBER_ROLE_DEVELOPER, "")
			return err
		}},
		"add an owner": {min: ownerRole, write: true, call: func(c *connect.Client, _ string) error {
			unseat(addedOwner)
			_, err := add(c, "added-owner@example.com", adminv1.MemberRole_MEMBER_ROLE_OWNER, "")
			return err
		}},
	})
	h.wantActors("member.added", callers, adminRole)

	got, err := adminMembers(callers.bootstrap).GetMember(h.ctx, adminv1.GetMemberRequest_builder{Name: proto.String(targetName)}.Build())
	if err != nil || got.GetMember().GetEmail() != "target@example.com" || got.GetMember().GetRole() != adminv1.MemberRole_MEMBER_ROLE_DEVELOPER || !got.GetMember().HasUpdateTime() {
		t.Fatalf("got %v (%v)", got.GetMember(), err)
	}
	_, err = adminMembers(callers.bootstrap).GetMember(h.ctx, adminv1.GetMemberRequest_builder{Name: proto.String(memberName(callers.owner, w.owner.createProject("Elsewhere")))}.Build())
	wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)

	t.Run("an address with no account", func(t *testing.T) {
		_, err := add(callers.bootstrap, "nobody@example.com", adminv1.MemberRole_MEMBER_ROLE_VIEWER, "")
		wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
		if !strings.Contains(err.Error(), "CreateInvitation") || errorMetadata(err)["missing"] != "account" {
			t.Fatalf("the refusal %v (%v) does not say to invite", err, errorMetadata(err))
		}
	})

	t.Run("a member already", func(t *testing.T) {
		_, err := add(callers.bootstrap, "target@example.com", adminv1.MemberRole_MEMBER_ROLE_VIEWER, "")
		wantReason(t, err, connect.CodeAlreadyExists, emailauthnv1.ErrorReason_ERROR_REASON_ALREADY_EXISTS)
	})

	t.Run("no role", func(t *testing.T) {
		h.signedIn("roleless@example.com")
		_, err := add(callers.bootstrap, "roleless@example.com", adminv1.MemberRole_MEMBER_ROLE_UNSPECIFIED, "")
		wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
	})

	t.Run("adding replaces a pending invitation", func(t *testing.T) {
		h.signedIn("invited@example.com")
		invitation := invite("invited@example.com")
		first, err := add(callers.bootstrap, " Invited@Example.com ", adminv1.MemberRole_MEMBER_ROLE_VIEWER, "add-retry")
		if err != nil {
			t.Fatal(err)
		}
		again, err := add(callers.bootstrap, " Invited@Example.com ", adminv1.MemberRole_MEMBER_ROLE_VIEWER, "add-retry")
		if err != nil || !proto.Equal(first, again) {
			t.Fatalf("a retry got %v (%v), want the first response", again, err)
		}
		if first.GetMember().GetEmail() != "invited@example.com" || first.GetMember().GetEtag() == "" {
			t.Fatalf("added %v", first.GetMember())
		}
		_, err = adminMembers(callers.bootstrap).GetInvitation(h.ctx, adminv1.GetInvitationRequest_builder{Name: proto.String(invitation.GetName())}.Build())
		wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
		if detail := lastDetail(t, h, "invitation.deleted"); detail["cause"] != "member_added" {
			t.Fatalf("the invitation's deletion has detail %v", detail)
		}
	})

	t.Run("expired invitations", func(t *testing.T) {
		h.clock.Advance(8 * 24 * time.Hour)
		defer h.clock.Advance(-8 * 24 * time.Hour)
		if slices.Contains(listed(false), pending.GetName()) {
			t.Fatal("an expired invitation is listed without show_expired")
		}
		if !slices.Contains(listed(true), pending.GetName()) {
			t.Fatal("show_expired does not list the expired invitation")
		}
		got, err := adminMembers(callers.bootstrap).GetInvitation(h.ctx, adminv1.GetInvitationRequest_builder{Name: proto.String(pending.GetName())}.Build())
		if err != nil || !got.GetInvitation().GetExpireTime().AsTime().Before(h.clock.Now()) {
			t.Fatalf("got %v (%v), want the expired invitation with expire_time past", got.GetInvitation(), err)
		}
	})
}
