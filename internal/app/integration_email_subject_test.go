//go:build integration

package app_test

import (
	"regexp"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
)

func TestStoredSubjectHidesTheCode(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	if _, err := w.console.providers.UpdateEmailProvider(h.ctx, adminv1.UpdateEmailProviderRequest_builder{EmailProvider: postmarkProvider(w.project+"/emailProvider", "pm-server-token")}.Build()); err != nil {
		t.Fatal(err)
	}
	custom := adminv1.TemplateCopy_builder{Name: proto.String(w.project + "/templateCopies/en.sign_in"), Subject: proto.String("{code} is your {product} code")}.Build()
	if _, err := w.console.branding.UpdateTemplateCopy(h.ctx, adminv1.UpdateTemplateCopyRequest_builder{TemplateCopy: custom}.Build()); err != nil {
		t.Fatal(err)
	}
	backend := h.sdk(w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET), "")
	if _, err := backend.users.CreateUser(h.ctx, emailauthnv1.CreateUserRequest_builder{User: &emailauthnv1.User{}, Email: proto.String("user@example.com")}.Build()); err != nil {
		t.Fatal(err)
	}
	if _, err := backend.flows.CreateFlow(h.ctx, signInFlowRequest("user@example.com")); err != nil {
		t.Fatal(err)
	}

	sent := h.postmark.messages()
	if len(sent) != 1 {
		t.Fatalf("the provider got %d emails, want 1", len(sent))
	}
	subject, _ := sent[0]["Subject"].(string)
	code := regexp.MustCompile(`^(\d{6}) is your Storefront code$`).FindStringSubmatch(subject)
	if code == nil {
		t.Fatalf("the provider got subject %q, want the code in it", subject)
	}
	if text, _ := sent[0]["TextBody"].(string); !strings.Contains(text, code[1]) {
		t.Fatal("the email's body does not carry the subject's code")
	}

	listed, err := w.console.emails.ListEmailMessages(h.ctx, adminv1.ListEmailMessagesRequest_builder{Parent: proto.String(w.project)}.Build())
	if err != nil || len(listed.GetEmailMessages()) != 1 {
		t.Fatalf("%d email messages (%v)", len(listed.GetEmailMessages()), err)
	}
	got, err := w.console.emails.GetEmailMessage(h.ctx, adminv1.GetEmailMessageRequest_builder{Name: proto.String(listed.GetEmailMessages()[0].GetName())}.Build())
	if err != nil {
		t.Fatal(err)
	}
	for _, stored := range []string{listed.GetEmailMessages()[0].GetSubject(), got.GetEmailMessage().GetSubject()} {
		if stored != "•••••• is your Storefront code" || strings.Contains(stored, code[1]) {
			t.Fatalf("the email log's subject is %q, want the code masked", stored)
		}
	}
}
