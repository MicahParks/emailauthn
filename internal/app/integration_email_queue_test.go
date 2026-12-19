//go:build integration

package app_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
)

func TestNoticeIsSentAfterTheAnswer(t *testing.T) {
	p := newPasswordWorld(t)
	user := p.withPassword("held@example.com", goodPassword)
	if _, err := p.w.console.providers.UpdateEmailProvider(p.h.ctx, adminv1.UpdateEmailProviderRequest_builder{EmailProvider: postmarkProvider(p.w.project+"/emailProvider", "pm-server-token")}.Build()); err != nil {
		t.Fatal(err)
	}
	held, release := make(chan struct{}), make(chan struct{})
	p.h.postmark.onAccept(func(map[string]any, string) {
		close(held)
		<-release
	})
	ctx, cancel := context.WithTimeout(p.h.ctx, 10*time.Second)
	defer cancel()
	if _, err := p.passwords.SetUserPassword(ctx, emailauthnv1.SetUserPasswordRequest_builder{User: proto.String(user.GetName()), Password: proto.String(otherPassword)}.Build()); err != nil {
		close(release)
		t.Fatalf("a new password waited on its notice's provider: %v", err)
	}
	<-held
	if got := p.captured("held@example.com"); len(got) != 1 || got[0].Status != "pending" {
		t.Fatalf("while the provider held the notice the log held %v", got)
	}
	close(release)
	if got := p.h.emailLog(p.project, "held@example.com"); len(got) != 1 || got[0].Status != "sent" {
		t.Fatalf("after the provider answered the log held %v", got)
	}
}

func TestUntrustedEmailIsSentAfterTheAnswer(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	if _, err := w.console.providers.UpdateEmailProvider(h.ctx, adminv1.UpdateEmailProviderRequest_builder{EmailProvider: postmarkProvider(w.project+"/emailProvider", "pm-server-token")}.Build()); err != nil {
		t.Fatal(err)
	}
	visitor := h.sdk(w.key(adminv1.ApiKeyKind_API_KEY_KIND_PUBLISHABLE), "")
	latest := func() *adminv1.EmailMessage {
		t.Helper()
		listed, err := w.console.emails.ListEmailMessages(h.ctx, adminv1.ListEmailMessagesRequest_builder{Parent: proto.String(w.project), PageSize: proto.Int32(1)}.Build())
		if err != nil || len(listed.GetEmailMessages()) != 1 {
			t.Fatalf("the email log: %v (%v)", listed.GetEmailMessages(), err)
		}
		return listed.GetEmailMessages()[0]
	}
	events := func(kind emailauthnv1.EventType) []*emailauthnv1.Event {
		t.Helper()
		found, err := listEvents(t, w.owner, w.project, adminv1.SecurityEventFilter_builder{Types: []emailauthnv1.EventType{kind}}.Build())
		if err != nil {
			t.Fatal(err)
		}
		return found
	}

	held, release := make(chan struct{}), make(chan struct{})
	h.postmark.onAccept(func(map[string]any, string) {
		close(held)
		<-release
	})
	ctx, cancel := context.WithTimeout(h.ctx, 10*time.Second)
	defer cancel()
	if _, err := visitor.flows.CreateFlow(ctx, signInFlowRequest("held@example.com")); err != nil {
		close(release)
		t.Fatalf("a publishable key's flow waited on the provider: %v", err)
	}
	<-held
	if got := latest(); got.GetStatus() != adminv1.EmailStatus_EMAIL_STATUS_PENDING || got.GetTo() != "held@example.com" {
		t.Fatalf("while the provider held the email the log held %v", got)
	}
	close(release)
	h.settle()
	h.postmark.onAccept(nil)
	if got := latest(); got.GetStatus() != adminv1.EmailStatus_EMAIL_STATUS_SENT || got.GetProviderMessageId() != "pm-1" {
		t.Fatalf("after the provider answered the log held %v", got)
	}
	if sent := events(emailauthnv1.EventType_EVENT_TYPE_EMAIL_SENT); len(sent) != 1 || sent[0].GetEmail() != "held@example.com" {
		t.Fatalf("email.sent events: %v", sent)
	}

	h.postmark.refuse(http.StatusUnprocessableEntity, unconfirmedSender)
	if _, err := visitor.flows.CreateFlow(h.ctx, signInFlowRequest("refused@example.com")); err != nil {
		t.Fatalf("a publishable key was told the provider refused: %v", err)
	}
	h.settle()
	if got := latest(); got.GetStatus() != adminv1.EmailStatus_EMAIL_STATUS_FAILED || !strings.Contains(got.GetStatusDetail(), "Sender Signature") {
		t.Fatalf("a refused email was settled as %v", got)
	}
	if failed := events(emailauthnv1.EventType_EVENT_TYPE_EMAIL_FAILED); len(failed) != 1 || failed[0].GetEmail() != "refused@example.com" {
		t.Fatalf("email.failed events: %v", failed)
	}
}

func TestRefusedEmailIsSettledWithAnyDetail(t *testing.T) {
	tests := map[string]struct{ answer, want string }{
		"a NUL":                       {answer: `{"ErrorCode":400,"Message":"Sender\u0000 refused"}`, want: "Sender refused"},
		"a page that JSON escapes":    {answer: strings.Repeat("\x01", 10<<10), want: strings.Repeat("\x01", 64)},
		"a page that is not in UTF-8": {answer: "refus\xe9", want: "refus\uFFFD"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, nil)
			w := h.workspace()
			if _, err := w.console.providers.UpdateEmailProvider(h.ctx, adminv1.UpdateEmailProviderRequest_builder{EmailProvider: postmarkProvider(w.project+"/emailProvider", "pm-server-token")}.Build()); err != nil {
				t.Fatal(err)
			}
			backend := h.sdk(w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET), "")
			h.postmark.refuse(http.StatusUnprocessableEntity, tc.answer)
			_, err := backend.flows.CreateFlow(h.ctx, signInFlowRequest("refused@example.com"))
			wantReason(t, err, connect.CodeUnavailable, emailauthnv1.ErrorReason_ERROR_REASON_EMAIL_SEND_FAILED)
			listed, err := w.console.emails.ListEmailMessages(h.ctx, adminv1.ListEmailMessagesRequest_builder{Parent: proto.String(w.project)}.Build())
			if err != nil || len(listed.GetEmailMessages()) != 1 {
				t.Fatalf("the log holds %v (%v), want one email", listed.GetEmailMessages(), err)
			}
			got := listed.GetEmailMessages()[0]
			if got.GetStatus() != adminv1.EmailStatus_EMAIL_STATUS_FAILED || !strings.Contains(got.GetStatusDetail(), tc.want) || len(got.GetStatusDetail()) > 1<<10 {
				t.Fatalf("the refused email was settled as %v", got)
			}
		})
	}
}
