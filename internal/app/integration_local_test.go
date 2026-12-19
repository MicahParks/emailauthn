//go:build integration

package app_test

import (
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	dashboardv1 "github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/internal/resource"
)

const loggedNotSent = "local mode: email logged, not sent"

func TestLocalModeLogsEveryEmail(t *testing.T) {
	h := newHarness(t, localMode)
	instance, err := h.browser().instance.GetInstance(h.ctx, &dashboardv1.GetInstanceRequest{})
	if err != nil || instance.GetInstance().GetLocalMode().GetAdminEmail() != "owner@example.com" {
		t.Fatalf("GetInstance: %v (%v), want local mode naming the first admin", instance, err)
	}
	if got := instance.GetInstance().GetLicense().GetState(); got != dashboardv1.LicenseState_LICENSE_STATE_UNLICENSED {
		t.Fatalf("got license %v, want none chosen", got)
	}
	logged := func(to string) []map[string]any {
		t.Helper()
		var found []map[string]any
		for _, line := range h.log.lines(loggedNotSent) {
			if line["to"] == to {
				found = append(found, line)
			}
		}
		return found
	}

	w := h.workspace()
	signIn := logged("owner@example.com")
	if len(signIn) != 1 || len(signIn[0]["code"].(string)) != 6 || !strings.Contains(signIn[0]["text"].(string), signIn[0]["code"].(string)) || !strings.HasPrefix(signIn[0]["link"].(string), h.server.URL+"/login") {
		t.Fatalf("the dashboard's sign-in email in the log: %v", signIn)
	}

	name := w.project + "/emailProvider"
	if _, err := w.console.providers.UpdateEmailProvider(h.ctx, adminv1.UpdateEmailProviderRequest_builder{EmailProvider: postmarkProvider(name, "pm-server-token")}.Build()); err != nil {
		t.Fatal(err)
	}
	if _, err := w.console.providers.SendTestEmail(h.ctx, adminv1.SendTestEmailRequest_builder{Name: proto.String(name), To: proto.String("tester@example.com")}.Build()); err != nil {
		t.Fatal(err)
	}
	provider, err := w.console.providers.GetEmailProvider(h.ctx, adminv1.GetEmailProviderRequest_builder{Name: proto.String(name)}.Build())
	if err != nil || provider.GetEmailProvider().HasVerifyTime() {
		t.Fatalf("a test email that was not sent verified the provider: %v (%v)", provider, err)
	}
	if test := logged("tester@example.com"); len(test) != 1 || !strings.HasPrefix(test[0]["subject"].(string), "[Test] ") {
		t.Fatalf("the test email in the log: %v", test)
	}

	backend := h.sdk(w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET), "")
	if _, err := backend.flows.CreateFlow(h.ctx, signInFlowRequest("user@example.com")); err != nil {
		t.Fatal(err)
	}
	challenge := logged("user@example.com")
	if len(challenge) != 1 || len(challenge[0]["code"].(string)) != 6 {
		t.Fatalf("a project's sign-in email in the log: %v", challenge)
	}
	listed, err := w.console.emails.ListEmailMessages(h.ctx, adminv1.ListEmailMessagesRequest_builder{Parent: proto.String(w.project)}.Build())
	if err != nil || len(listed.GetEmailMessages()) != 2 {
		t.Fatalf("the project's email log: %v (%v), want the test email and the sign-in email", listed, err)
	}
	for _, message := range listed.GetEmailMessages() {
		got, err := w.console.emails.GetEmailMessage(h.ctx, adminv1.GetEmailMessageRequest_builder{Name: proto.String(message.GetName())}.Build())
		if err != nil || got.GetEmailMessage().GetStatus() != adminv1.EmailStatus_EMAIL_STATUS_CAPTURED || got.GetEmailMessage().GetHtml() == "" || got.GetEmailMessage().GetCode() == "" {
			t.Fatalf("an email of a project with a provider was not captured whole: %v (%v)", got, err)
		}
	}

	w.owner.invite(w.project, "teammate@example.com", adminv1.MemberRole_MEMBER_ROLE_VIEWER)
	if invitation := logged("teammate@example.com"); len(invitation) != 1 || invitation[0]["link"] != h.server.URL+"/login" {
		t.Fatalf("the invitation in the log: %v", invitation)
	}
	system, err := w.console.systemEmails.ListSystemEmailMessages(h.ctx, &dashboardv1.ListSystemEmailMessagesRequest{})
	if err != nil || len(system.GetEmailMessages()) != 2 || system.GetEmailMessages()[0].GetTo() != "teammate@example.com" || system.GetEmailMessages()[1].GetTo() != "owner@example.com" {
		t.Fatalf("the dashboard's own email log: %v (%v), want the invitation, then the sign-in email", system, err)
	}
	invitation, err := w.console.systemEmails.GetSystemEmailMessage(h.ctx, dashboardv1.GetSystemEmailMessageRequest_builder{Name: proto.String(system.GetEmailMessages()[0].GetName())}.Build())
	if err != nil || invitation.GetEmailMessage().GetStatus() != dashboardv1.EmailStatus_EMAIL_STATUS_CAPTURED || invitation.GetEmailMessage().GetLink() != h.server.URL+"/login" || !strings.Contains(invitation.GetEmailMessage().GetText(), "Storefront") {
		t.Fatalf("the invitation in the dashboard's own email log: %v (%v)", invitation, err)
	}
	filtered, err := w.console.systemEmails.ListSystemEmailMessages(h.ctx, dashboardv1.ListSystemEmailMessagesRequest_builder{ToContains: proto.String("OWNER")}.Build())
	if err != nil || len(filtered.GetEmailMessages()) != 1 {
		t.Fatalf("the dashboard's own email log, filtered: %v (%v)", filtered, err)
	}

	teammate := h.browser()
	teammate.signIn("teammate@example.com")
	_, err = teammate.console().systemEmails.ListSystemEmailMessages(h.ctx, &dashboardv1.ListSystemEmailMessagesRequest{})
	wantReason(t, err, connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_PERMISSION_DENIED)
	_, err = teammate.console().systemEmails.GetSystemEmailMessage(h.ctx, dashboardv1.GetSystemEmailMessageRequest_builder{Name: proto.String(system.GetEmailMessages()[0].GetName())}.Build())
	wantReason(t, err, connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_PERMISSION_DENIED)
	_, err = w.console.systemEmails.GetSystemEmailMessage(h.ctx, dashboardv1.GetSystemEmailMessageRequest_builder{Name: proto.String(listed.GetEmailMessages()[0].GetName())}.Build())
	wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	_, err = w.console.emails.GetEmailMessage(h.ctx, adminv1.GetEmailMessageRequest_builder{Name: proto.String(system.GetEmailMessages()[0].GetName())}.Build())
	wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)

	if sent, provider := len(h.outbox.to("owner@example.com"))+len(h.outbox.to("teammate@example.com")), len(h.postmark.messages()); sent != 0 || provider != 0 {
		t.Fatalf("local mode sent %d emails through the system sender and %d through the project's provider", sent, provider)
	}
}

func TestSystemEmailLogOutsideLocalMode(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	w.owner.invite(w.project, "teammate@example.com", adminv1.MemberRole_MEMBER_ROLE_VIEWER)
	if len(h.outbox.to("teammate@example.com")) != 1 || len(h.log.lines(loggedNotSent)) != 0 {
		t.Fatalf("outside local mode the invitation was sent %d times and %d emails were logged", len(h.outbox.to("teammate@example.com")), len(h.log.lines(loggedNotSent)))
	}
	system, err := w.console.systemEmails.ListSystemEmailMessages(h.ctx, &dashboardv1.ListSystemEmailMessagesRequest{})
	if err != nil || len(system.GetEmailMessages()) != 2 {
		t.Fatalf("the dashboard's own email log: %v (%v)", system, err)
	}
	for _, listed := range system.GetEmailMessages() {
		got, err := w.console.systemEmails.GetSystemEmailMessage(h.ctx, dashboardv1.GetSystemEmailMessageRequest_builder{Name: proto.String(listed.GetName())}.Build())
		message := got.GetEmailMessage()
		if err != nil || message.GetStatus() != dashboardv1.EmailStatus_EMAIL_STATUS_SENT || message.GetHtml() != "" || message.GetCode() != "" || message.GetLink() != "" {
			t.Fatalf("a sent email kept more than its status: %v (%v)", got, err)
		}
		ids, err := resource.Parse(resource.EmailMessage, message.GetName())
		if err != nil || len(h.outbox.to(message.GetTo())) != 1 || h.outbox.to(message.GetTo())[0].ID != ids[1].UUID.String() {
			t.Fatalf("the email log's %s is not the email that was sent (%v)", message.GetName(), err)
		}
	}
}
