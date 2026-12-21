//go:build integration

package app_test

import (
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	dashboardv1 "github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/internal/config"
	"github.com/MicahParks/emailauthn/internal/resource"
)

func adminAccounts(c *connect.Client) adminv1connect.AccountServiceClient {
	return adminv1connect.NewAccountServiceClient(c)
}

func accountName(b *browser) string {
	return resource.Format(resource.Account, b.accountID())
}

func TestAdminAccounts(t *testing.T) {
	h := newHarness(t, bootstrapped)
	w := h.workspace()
	callers := h.adminCallersFor(w)
	bystander := h.signedIn("bystander@example.com")
	runGates(t, callers, map[string]gate{
		"get another": {min: instanceRole, call: func(c *connect.Client, _ string) error {
			_, err := adminAccounts(c).GetAccount(h.ctx, adminv1.GetAccountRequest_builder{Name: proto.String(accountName(bystander))}.Build())
			return err
		}},
		"list": {min: instanceRole, call: func(c *connect.Client, _ string) error {
			_, err := adminAccounts(c).ListAccounts(h.ctx, &adminv1.ListAccountsRequest{})
			return err
		}},
		"delete": {min: instanceRole, write: true, call: func(c *connect.Client, label string) error {
			doomed := h.signedIn(label + "-doomed@example.com")
			_, err := adminAccounts(c).DeleteAccount(h.ctx, adminv1.DeleteAccountRequest_builder{Name: proto.String(accountName(doomed))}.Build())
			return err
		}},
	})
	h.wantActors("account.deleted", callers, instanceRole)
	for _, e := range h.events("account.deleted") {
		if e.project != "" {
			t.Fatalf("account.deleted in project %s, want instance-wide", e.project)
		}
	}

	t.Run("self", func(t *testing.T) {
		viewer := h.signedIn("self@example.com")
		got, err := adminAccounts(h.bearer(viewer.token("self", true))).GetAccount(h.ctx, adminv1.GetAccountRequest_builder{Name: proto.String(accountName(viewer))}.Build())
		if err != nil {
			t.Fatal(err)
		}
		a := got.GetAccount()
		if a.GetEmail() != "self@example.com" || a.GetInstanceAdmin() || a.GetMfaEnrolled() || !a.HasLastSignInTime() || !a.HasCreateTime() {
			t.Fatalf("read %v", a)
		}
		_, err = adminAccounts(viewer.rpc()).GetAccount(h.ctx, adminv1.GetAccountRequest_builder{Name: proto.String(accountName(w.owner))}.Build())
		wantReason(t, err, connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_PERMISSION_DENIED)
		admin, err := adminAccounts(callers.bootstrap).GetAccount(h.ctx, adminv1.GetAccountRequest_builder{Name: proto.String(accountName(w.owner))}.Build())
		if err != nil || !admin.GetAccount().GetInstanceAdmin() {
			t.Fatalf("the instance admin read %v (%v)", admin.GetAccount(), err)
		}
	})

	t.Run("list pages", func(t *testing.T) {
		seen := map[string]bool{}
		token := ""
		for range 50 {
			listed, err := adminAccounts(callers.bootstrap).ListAccounts(h.ctx, adminv1.ListAccountsRequest_builder{PageSize: proto.Int32(3), PageToken: proto.String(token)}.Build())
			if err != nil {
				t.Fatal(err)
			}
			for _, a := range listed.GetAccounts() {
				if seen[a.GetName()] {
					t.Fatalf("%s listed twice", a.GetName())
				}
				seen[a.GetName()] = true
			}
			if token = listed.GetNextPageToken(); token == "" {
				break
			}
		}
		if !seen[accountName(w.owner)] || !seen[accountName(bystander)] || !seen[accountName(callers.owner)] {
			t.Fatalf("listed %d accounts, want every one", len(seen))
		}
	})

	t.Run("deleting ends its tokens and memberships", func(t *testing.T) {
		doomed := h.signedIn("leaver@example.com")
		h.join(doomed, w.project, adminRole)
		name := accountName(doomed)
		token := h.bearer(doomed.token("ci", false))
		if _, err := adminProjects(token).GetProject(h.ctx, adminv1.GetProjectRequest_builder{Name: proto.String(w.project)}.Build()); err != nil {
			t.Fatal(err)
		}
		if _, err := adminAccounts(callers.bootstrap).DeleteAccount(h.ctx, adminv1.DeleteAccountRequest_builder{Name: proto.String(name)}.Build()); err != nil {
			t.Fatal(err)
		}
		_, err := adminProjects(token).GetProject(h.ctx, adminv1.GetProjectRequest_builder{Name: proto.String(w.project)}.Build())
		wantReason(t, err, connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_TOKEN_INVALID)
		members, err := adminMembers(callers.bootstrap).ListMembers(h.ctx, adminv1.ListMembersRequest_builder{Parent: proto.String(w.project)}.Build())
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range members.GetMembers() {
			if m.GetEmail() == "leaver@example.com" {
				t.Fatal("the deleted account is still a member")
			}
		}
		_, err = adminAccounts(callers.bootstrap).GetAccount(h.ctx, adminv1.GetAccountRequest_builder{Name: proto.String(name)}.Build())
		wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	})

	t.Run("a project's only owner", func(t *testing.T) {
		first, second, shared := w.owner.createProject("First"), w.owner.createProject("Second"), w.owner.createProject("Shared")
		solo, partner := h.signedIn("only-owner@example.com"), h.signedIn("partner@example.com")
		for _, project := range []string{first, second, shared} {
			h.join(solo, project, ownerRole)
		}
		h.join(partner, shared, ownerRole)
		h.join(partner, first, adminRole)
		deletions := map[string]func() error{
			"itself": func() error {
				_, err := solo.accounts.DeleteAccount(h.ctx, &dashboardv1.DeleteAccountRequest{})
				return err
			},
			"an instance admin": func() error {
				_, err := adminAccounts(callers.bootstrap).DeleteAccount(h.ctx, adminv1.DeleteAccountRequest_builder{Name: proto.String(accountName(solo))}.Build())
				return err
			},
		}
		for by, remove := range deletions {
			err := remove()
			wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_LAST_OWNER)
			if got := metadataOf(t, err)["projects"]; got != first+","+second {
				t.Errorf("deleted by %s, the refusal names %q", by, got)
			}
			if !strings.Contains(err.Error(), `"First", "Second"`) {
				t.Errorf("deleted by %s, the refusal reads %q", by, err)
			}
		}
		h.join(partner, second, ownerRole)
		h.seat(partner, first, ownerRole)
		if err := deletions["itself"](); err != nil {
			t.Fatal(err)
		}
		members, err := adminMembers(callers.bootstrap).ListMembers(h.ctx, adminv1.ListMembersRequest_builder{Parent: proto.String(first)}.Build())
		if err != nil || len(members.GetMembers()) != 1 || members.GetMembers()[0].GetEmail() != "partner@example.com" {
			t.Fatalf("the project is left with %v (%v)", members.GetMembers(), err)
		}
	})

	t.Run("the last instance admin", func(t *testing.T) {
		_, err := adminAccounts(callers.bootstrap).DeleteAccount(h.ctx, adminv1.DeleteAccountRequest_builder{Name: proto.String(accountName(w.owner))}.Build())
		wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_LAST_OWNER)
	})

	t.Run("an address EMAILAUTHN_ADMINS names", func(t *testing.T) {
		h.restart(func(cfg *config.Config) {
			bootstrapped(cfg)
			cfg.Admins = append(cfg.Admins, "second-admin@example.com")
		})
		second := h.signedIn("second-admin@example.com")
		got, err := adminAccounts(callers.bootstrap).GetAccount(h.ctx, adminv1.GetAccountRequest_builder{Name: proto.String(accountName(second))}.Build())
		if err != nil || !got.GetAccount().GetInstanceAdmin() {
			t.Fatalf("read %v (%v), want an instance admin", got.GetAccount(), err)
		}
		_, err = adminAccounts(callers.bootstrap).DeleteAccount(h.ctx, adminv1.DeleteAccountRequest_builder{Name: proto.String(accountName(second))}.Build())
		wantReason(t, err, connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_PERMISSION_DENIED)
		if !strings.Contains(err.Error(), "EMAILAUTHN_ADMINS") {
			t.Fatalf("the refusal %q does not name the variable", err)
		}
	})
}
