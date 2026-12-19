//go:build integration

package app_test

import (
	"testing"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
)

func TestAdminEmailMessages(t *testing.T) {
	h := newHarness(t, bootstrapped)
	w := h.workspace()
	callers := h.adminCallersFor(w)
	s := h.sdk(w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET), "")
	for _, address := range []string{"ada@example.com", "grace@example.com", "linus@example.com"} {
		if _, err := s.users.CreateUser(h.ctx, emailauthnv1.CreateUserRequest_builder{User: &emailauthnv1.User{}, Email: proto.String(address)}.Build()); err != nil {
			t.Fatal(err)
		}
		if _, err := s.flows.CreateFlow(h.ctx, signInFlowRequest(address)); err != nil {
			t.Fatal(err)
		}
	}
	emails := func(c *connect.Client) adminv1connect.EmailMessageServiceClient {
		return adminv1connect.NewEmailMessageServiceClient(c)
	}
	owner := emails(callers.bootstrap)
	listed, err := owner.ListEmailMessages(h.ctx, adminv1.ListEmailMessagesRequest_builder{Parent: proto.String(w.project), PageSize: proto.Int32(2)}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if len(listed.GetEmailMessages()) != 2 || listed.GetNextPageToken() == "" || listed.GetEmailMessages()[0].GetHtml() != "" {
		t.Fatalf("listed %d messages, next %q, want a page of 2 without bodies", len(listed.GetEmailMessages()), listed.GetNextPageToken())
	}
	rest, err := owner.ListEmailMessages(h.ctx, adminv1.ListEmailMessagesRequest_builder{Parent: proto.String(w.project), PageSize: proto.Int32(2), PageToken: proto.String(listed.GetNextPageToken())}.Build())
	if err != nil || len(rest.GetEmailMessages()) != 1 || rest.GetNextPageToken() != "" {
		t.Fatalf("the second page held %d (%v), want the last one", len(rest.GetEmailMessages()), err)
	}
	filtered, err := owner.ListEmailMessages(h.ctx, adminv1.ListEmailMessagesRequest_builder{
		Parent:     proto.String(w.project),
		ToContains: proto.String("GRACE"),
		Statuses:   []adminv1.EmailStatus{adminv1.EmailStatus_EMAIL_STATUS_CAPTURED},
	}.Build())
	if err != nil || len(filtered.GetEmailMessages()) != 1 || filtered.GetEmailMessages()[0].GetTo() != "grace@example.com" {
		t.Fatalf("filtered %v (%v), want grace's captured email", filtered.GetEmailMessages(), err)
	}
	message := filtered.GetEmailMessages()[0].GetName()

	viewer := emails(callers.named("viewer").client)
	seen, err := viewer.GetEmailMessage(h.ctx, adminv1.GetEmailMessageRequest_builder{Name: proto.String(message)}.Build())
	if err != nil || seen.GetEmailMessage().GetHtml() != "" || seen.GetEmailMessage().GetCode() != "" {
		t.Fatalf("a viewer got %v (%v), want the message without its body", seen.GetEmailMessage(), err)
	}
	opened, err := emails(callers.named("developer").client).GetEmailMessage(h.ctx, adminv1.GetEmailMessageRequest_builder{Name: proto.String(message)}.Build())
	if err != nil || opened.GetEmailMessage().GetHtml() == "" || opened.GetEmailMessage().GetCode() == "" {
		t.Fatalf("a developer got %v (%v), want the body and code", opened.GetEmailMessage(), err)
	}
	for _, e := range h.events("email_message.viewed") {
		if e.actorLabel == "viewer@example.com" {
			t.Fatal("a viewer's bodiless read was logged as a view")
		}
	}

	runGates(t, callers, map[string]gate{
		"list": {min: viewerRole, call: func(c *connect.Client, _ string) error {
			_, err := emails(c).ListEmailMessages(h.ctx, adminv1.ListEmailMessagesRequest_builder{Parent: proto.String(w.project)}.Build())
			return err
		}},
		"get": {min: viewerRole, call: func(c *connect.Client, _ string) error {
			_, err := emails(c).GetEmailMessage(h.ctx, adminv1.GetEmailMessageRequest_builder{Name: proto.String(message)}.Build())
			return err
		}},
		"list suppressions": {min: viewerRole, call: func(c *connect.Client, _ string) error {
			_, err := emails(c).ListSuppressions(h.ctx, adminv1.ListSuppressionsRequest_builder{Parent: proto.String(w.project)}.Build())
			return err
		}},
		"create suppression": {min: adminRole, write: true, call: func(c *connect.Client, label string) error {
			_, err := emails(c).CreateSuppression(h.ctx, adminv1.CreateSuppressionRequest_builder{
				Parent:      proto.String(w.project),
				Suppression: adminv1.Suppression_builder{Email: proto.String(label + "@blocked.example.com")}.Build(),
			}.Build())
			return err
		}},
		"delete suppression": {min: adminRole, write: true, call: func(c *connect.Client, label string) error {
			created, err := owner.CreateSuppression(h.ctx, adminv1.CreateSuppressionRequest_builder{
				Parent:      proto.String(w.project),
				Suppression: adminv1.Suppression_builder{Email: proto.String(label + "@gone.example.com")}.Build(),
			}.Build())
			if err != nil {
				t.Fatal(err)
			}
			_, err = emails(c).DeleteSuppression(h.ctx, adminv1.DeleteSuppressionRequest_builder{Name: proto.String(created.GetSuppression().GetName())}.Build())
			return err
		}},
	})
	h.wantActors("email_message.viewed", callers, developerRole)
	h.wantActors("suppression.created", callers, adminRole)
	h.wantActors("suppression.deleted", callers, adminRole)

	create := func(id, email string) (*adminv1.CreateSuppressionResponse, error) {
		return owner.CreateSuppression(h.ctx, adminv1.CreateSuppressionRequest_builder{
			Parent:      proto.String(w.project),
			RequestId:   proto.String(id),
			Suppression: adminv1.Suppression_builder{Email: proto.String(email)}.Build(),
		}.Build())
	}
	first, err := create("3d0f4f6e-8f43-4d1c-9a55-1b6c0b2f7e10", "Retry@Example.com")
	if err != nil || first.GetSuppression().GetEmail() != "retry@example.com" || first.GetSuppression().GetReason() != adminv1.SuppressionReason_SUPPRESSION_REASON_MANUAL {
		t.Fatalf("created %v (%v)", first.GetSuppression(), err)
	}
	second, err := create("3d0f4f6e-8f43-4d1c-9a55-1b6c0b2f7e10", "Retry@Example.com")
	if err != nil || !proto.Equal(first, second) {
		t.Fatalf("a retry got %v (%v), want the first response", second, err)
	}
	_, err = create("3d0f4f6e-8f43-4d1c-9a55-1b6c0b2f7e10", "other@example.com")
	wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
	_, err = create("", "not an address")
	wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_EMAIL_INVALID)

	page, err := owner.ListSuppressions(h.ctx, adminv1.ListSuppressionsRequest_builder{Parent: proto.String(w.project), PageSize: proto.Int32(1), EmailContains: proto.String("blocked.example")}.Build())
	if err != nil || len(page.GetSuppressions()) != 1 || page.GetNextPageToken() == "" {
		t.Fatalf("a page of 1 held %v (next %q, %v)", page.GetSuppressions(), page.GetNextPageToken(), err)
	}
	retried, err := owner.ListSuppressions(h.ctx, adminv1.ListSuppressionsRequest_builder{Parent: proto.String(w.project), EmailContains: proto.String("retry@")}.Build())
	if err != nil || len(retried.GetSuppressions()) != 1 {
		t.Fatalf("filtered %v (%v), want the one retried suppression", retried.GetSuppressions(), err)
	}
}
